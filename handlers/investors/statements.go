package investors

import (
	"fmt"
	"net/http"
	"strconv"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	invact "app/actions/investors"
	"app/enums"
	"app/jobs"
	"app/middleware"
	"app/models"
	"app/policies"
)

func loadStatementAgreementAndQuery(r *web.Request) (*models.Team, *models.InvestorAgreement, *model.Builder[models.ReportArtifact], *web.Response) {
	user, team, errResp := requireUserAndTeam(r)
	if errResp != nil {
		return nil, nil, nil, errResp
	}
	if err := auth.Authorize(r, policies.ViewInvestorPortal(team)); err != nil {
		return nil, nil, nil, web.Fail(err)
	}

	agreementID, err := r.PathInt("investor_agreement")
	if err != nil || agreementID <= 0 {
		return nil, nil, nil, web.Abort(http.StatusNotFound)
	}

	agreement, err := model.Query[models.InvestorAgreement]().
		With("farm", "production_cycle").
		WhereEq("id", agreementID).
		WhereEq("team_id", team.ID).
		WhereEq("investor_id", user.ID).
		WhereIn("status", []string{
			enums.InvestorAgreementStatusActive.String(),
			enums.InvestorAgreementStatusCompleted.String(),
		}).
		First(r)
	if err != nil {
		return nil, nil, nil, handleActionError(err)
	}

	q := model.Query[models.ReportArtifact]().
		WhereEq("investor_agreement_id", agreement.ID).
		WhereEq("team_id", team.ID).
		WhereEq("generated_by_id", agreement.InvestorID).
		WhereEq("farm_id", agreement.FarmID).
		WhereEq("type", "investor_statement")
	if agreement.ProductionCycleID != nil {
		q = q.WhereEq("production_cycle_id", *agreement.ProductionCycleID)
	} else {
		q = q.WhereNull("production_cycle_id")
	}

	return team, &agreement, q, nil
}

// StatementsIndex renders investor-portal/Statements mirroring InvestorStatementController::index.
func StatementsIndex(r *web.Request) *web.Response {
	_, agreement, q, errResp := loadStatementAgreementAndQuery(r)
	if errResp != nil {
		return errResp
	}

	paginator, err := q.OrderByDesc("id").Paginate(r, r.Page(20))
	if err != nil {
		return web.Fail(err)
	}
	statements := paginator.WithQueryString().Map(func(a models.ReportArtifact) map[string]any {
		created := a.CreatedAt.UTC().Format("2006-01-02T15:04:05.000000Z")
		return map[string]any{
			"id":              a.ID,
			"status":          a.Status,
			"failure_message": a.FailureMessage,
			"period_start":    a.PeriodStart.String(),
			"period_end":      a.PeriodEnd.String(),
			"created_at":      created,
		}
	})

	farmName := ""
	if agreement.Farm != nil {
		farmName = agreement.Farm.Name
	}
	var cycleName, startsOn, endsOn *string
	if agreement.ProductionCycle != nil {
		n := agreement.ProductionCycle.Name
		cycleName = &n
	}
	if agreement.StartsOn != nil {
		s := agreement.StartsOn.String()
		startsOn = &s
	}
	if agreement.EndsOn != nil {
		s := agreement.EndsOn.String()
		endsOn = &s
	}

	return inertia.Render("investor-portal/Statements", inertia.Props{
		"agreement": map[string]any{
			"id":                  agreement.ID,
			"title":               agreement.Title,
			"currency":            agreement.Currency,
			"farmName":            farmName,
			"productionCycleName": cycleName,
			"startsOn":            startsOn,
			"endsOn":              endsOn,
		},
		"statements": statements,
	})
}

// StatementsStore enqueues an investor_statement PDF report mirroring InvestorStatementController::store.
func StatementsStore(r *web.Request) *web.Response {
	team, agreement, _, errResp := loadStatementAgreementAndQuery(r)
	if errResp != nil {
		return errResp
	}

	in, err := readInput(r)
	if err != nil {
		return web.Fail(err)
	}

	var errs validation.Errors
	startDate, okStart := parseDateField(in, "period_start", true, &errs)
	endDate, okEnd := parseDateField(in, "period_end", true, &errs)
	if okStart && okEnd && endDate.Before(*startDate) {
		errs.Add("period_end", "The period end date must be on or after the period start date.")
	}
	if len(errs) > 0 {
		return web.InvalidErrors(errs)
	}

	agrID := agreement.ID
	if _, err := jobs.EnqueueReport(r, jobs.ReportArtifactInput{
		TeamID:              team.ID,
		InvestorAgreementID: &agrID,
		GeneratedByID:       agreement.InvestorID,
		FarmID:              agreement.FarmID,
		ProductionCycleID:   agreement.ProductionCycleID,
		Type:                "investor_statement",
		PeriodStart:         *startDate,
		PeriodEnd:           *endDate,
		Filters: map[string]any{
			"include_summary": in.boolVal("include_summary"),
		},
	}); err != nil {
		return web.Fail(err)
	}

	return web.Redirect(middleware.TeamPath(team.Slug, "investor-portal/"+strconv.FormatInt(agreement.ID, 10)+"/statements")).WithStatus(http.StatusSeeOther)
}

// StatementsDownload streams a ready investor statement PDF mirroring InvestorStatementController::download.
func StatementsDownload(r *web.Request) *web.Response {
	_, agreement, q, errResp := loadStatementAgreementAndQuery(r)
	if errResp != nil {
		return errResp
	}

	artifactID, err := r.PathInt("report_artifact")
	if err != nil || artifactID <= 0 {
		return web.Abort(http.StatusNotFound)
	}

	artifact, err := q.WhereEq("status", jobs.ReportStatusReady).WhereEq("id", artifactID).First(r)
	if err != nil {
		return handleActionError(err)
	}

	if artifact.Filters != nil {
		if rawID, ok := artifact.Filters.V["summary_id"]; ok && rawID != nil {
			summaryID, okInt := toInt64(rawID)
			expectedHash, _ := artifact.Filters.V["summary_hash"].(string)
			if !okInt || expectedHash == "" {
				return web.Abort(http.StatusNotFound)
			}
			summary, sErr := invact.FindEligibleStatementSummary(r, *agreement, artifact.PeriodStart.String(), artifact.PeriodEnd.String(), &summaryID)
			if sErr != nil {
				return web.Fail(sErr)
			}
			if summary == nil || invact.SummaryTextHash(summary.FinalText) != expectedHash {
				return web.Abort(http.StatusNotFound)
			}
		}
	}

	data, err := jobs.ReadReportDocument(r, artifact)
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	return streamPDF(data, fmt.Sprintf("investor-statement-%d.pdf", artifact.ID))
}
