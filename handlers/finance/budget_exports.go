package finance

import (
	"bytes"
	"fmt"
	"net/http"
	"strconv"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/enums"
	"app/jobs"
	"app/models"
)

const budgetExportContentType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"

// BudgetExportIndex lists queued/ready/failed budget variance exports for the current user and budget.
// Mirrors App\Http\Controllers\Finance\BudgetExportController::index.
func BudgetExportIndex(r *web.Request) *web.Response {
	user, team, errResp := resolveFinanceContext(r)
	if errResp != nil {
		return errResp
	}
	if errResp := requireFinancePermission(r, user, team, enums.TeamPermissionManageFinance); errResp != nil {
		return errResp
	}

	budgetID, err := r.PathInt("budget")
	if err != nil || budgetID <= 0 {
		return web.Abort(http.StatusNotFound)
	}
	budget, err := model.Query[models.Budget]().WhereEq("team_id", team.ID).WhereEq("id", budgetID).First(r)
	if err != nil {
		return handleFinanceError(err)
	}

	artifacts, err := model.Query[models.ReportArtifact]().
		WhereEq("type", "budget_variance").
		WhereEq("team_id", team.ID).
		WhereEq("generated_by_id", user.ID).
		OrderByDesc("id").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	filtered := make([]map[string]any, 0)
	for _, art := range artifacts {
		if !artifactMatchesBudget(art, budget.ID) {
			continue
		}
		filtered = append(filtered, map[string]any{
			"id":              art.ID,
			"status":          art.Status,
			"failure_message": art.FailureMessage,
			"period_start":    art.PeriodStart.String(),
			"period_end":      art.PeriodEnd.String(),
			"created_at":      art.CreatedAt,
		})
	}

	var startStr *string
	if budget.PeriodStartOn != nil && !budget.PeriodStartOn.IsZero() {
		s := budget.PeriodStartOn.String()
		startStr = &s
	}
	var endStr *string
	if budget.PeriodEndOn != nil && !budget.PeriodEndOn.IsZero() {
		s := budget.PeriodEndOn.String()
		endStr = &s
	}

	perPage := 20
	page := r.Page(perPage)
	currentPage := max(1, page.Number)
	total := len(filtered)
	offset := (currentPage - 1) * perPage
	pageItems := []map[string]any{}
	if offset < total {
		end := min(total, offset+perPage)
		pageItems = filtered[offset:end]
	}
	lastPage := max(1, (total+perPage-1)/perPage)

	return inertia.Render("finance/BudgetExports", inertia.Props{
		"budget": map[string]any{
			"id":       budget.ID,
			"name":     budget.Name,
			"currency": budget.Currency,
			"start":    startStr,
			"end":      endStr,
		},
		"exports": map[string]any{
			"data":         pageItems,
			"current_page": currentPage,
			"per_page":     perPage,
			"total":        total,
			"last_page":    lastPage,
		},
	})
}

// BudgetExportStore enqueues a budget variance XLSX report artifact and dispatches jobs.GenerateReport.
// Mirrors App\Http\Controllers\Finance\BudgetExportController::store.
func BudgetExportStore(r *web.Request) *web.Response {
	user, team, errResp := resolveFinanceContext(r)
	if errResp != nil {
		return errResp
	}
	if errResp := requireFinancePermission(r, user, team, enums.TeamPermissionManageFinance); errResp != nil {
		return errResp
	}

	budgetID, err := r.PathInt("budget")
	if err != nil || budgetID <= 0 {
		return web.Abort(http.StatusNotFound)
	}
	budget, err := model.Query[models.Budget]().WhereEq("team_id", team.ID).WhereEq("id", budgetID).First(r)
	if err != nil {
		return handleFinanceError(err)
	}

	in, err := parseRequestInput(r)
	if err != nil {
		return handleFinanceError(err)
	}

	errs := make(map[string]string)
	start, err := parseStrictDate(in.string("period_start"))
	if err != nil {
		errs["period_start"] = "The period start date must be in YYYY-MM-DD format."
	}
	end, err := parseStrictDate(in.string("period_end"))
	if err != nil {
		errs["period_end"] = "The period end date must be in YYYY-MM-DD format."
	} else if errs["period_start"] == "" && end.Before(start) {
		errs["period_end"] = "The period end date must be on or after the period start date."
	}

	if len(errs) > 0 {
		return invalidMap(errs)
	}

	if _, err := jobs.EnqueueReport(r, jobs.ReportArtifactInput{
		TeamID:            team.ID,
		FarmID:            budget.FarmID,
		ProductionCycleID: budget.ProductionCycleID,
		GeneratedByID:     user.ID,
		Type:              "budget_variance",
		PeriodStart:       start,
		PeriodEnd:         end,
		Filters: map[string]any{
			"budget_id": budget.ID,
			"currency":  budget.Currency,
		},
	}); err != nil {
		return handleFinanceError(err)
	}

	return redirectFinance(team.Slug, "finance/budgets/"+strconv.FormatInt(budget.ID, 10)+"/exports")
}

// BudgetExportDownload streams a ready budget variance XLSX report artifact.
// Mirrors App\Http\Controllers\Finance\BudgetExportController::download.
func BudgetExportDownload(r *web.Request) *web.Response {
	user, team, errResp := resolveFinanceContext(r)
	if errResp != nil {
		return errResp
	}
	if errResp := requireFinancePermission(r, user, team, enums.TeamPermissionManageFinance); errResp != nil {
		return errResp
	}

	budgetID, err := r.PathInt("budget")
	if err != nil || budgetID <= 0 {
		return web.Abort(http.StatusNotFound)
	}
	artifactID, err := r.PathInt("report_artifact")
	if err != nil || artifactID <= 0 {
		return web.Abort(http.StatusNotFound)
	}

	budget, err := model.Query[models.Budget]().WhereEq("team_id", team.ID).WhereEq("id", budgetID).First(r)
	if err != nil {
		return handleFinanceError(err)
	}

	artifact, err := model.Query[models.ReportArtifact]().
		WhereEq("id", artifactID).
		WhereEq("type", "budget_variance").
		WhereEq("team_id", team.ID).
		WhereEq("generated_by_id", user.ID).
		WhereEq("status", jobs.ReportStatusReady).
		First(r)
	if err != nil {
		return handleFinanceError(err)
	}

	if !artifactMatchesBudget(artifact, budget.ID) {
		return web.Abort(http.StatusNotFound)
	}

	decoded, err := jobs.ReadReportDocument(r, artifact)
	if err != nil {
		return web.Fail(fmt.Errorf("budget export: read document %d: %w", artifact.ID, err))
	}

	filename := fmt.Sprintf("budget-variance-%d.xlsx", artifact.ID)
	return web.Attachment(filename, bytes.NewReader(decoded)).
		WithHeader("Content-Type", budgetExportContentType).
		WithHeader("Cache-Control", "private, no-store")
}

func artifactMatchesBudget(art models.ReportArtifact, budgetID int64) bool {
	if art.Filters == nil {
		return false
	}
	raw, ok := art.Filters.V["budget_id"]
	if !ok {
		return false
	}
	switch v := raw.(type) {
	case int64:
		return v == budgetID
	case int:
		return int64(v) == budgetID
	case float64:
		return int64(v) == budgetID
	case string:
		parsed, err := strconv.ParseInt(v, 10, 64)
		return err == nil && parsed == budgetID
	default:
		return false
	}
}
