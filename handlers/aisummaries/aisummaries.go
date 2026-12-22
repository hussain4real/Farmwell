package aisummaries

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/actions/aisummaries"
	"app/actions/audit"
	"app/actions/teams"
	"app/enums"
	"app/jobs"
	"app/middleware"
	"app/models"
	"app/policies"
	"app/support"
)

var allowedSummaryTypes = map[string]bool{
	"investor_progress": true,
	"weekly":            true,
	"risk_decision":     true,
	"intake_cleanup":    true,
}

// Index serves GET /{current_team}/ai-summaries.
func Index(r *web.Request) *web.Response {
	user, team, errResp := resolveTeamContext(r)
	if errResp != nil {
		return errResp
	}

	canManageInvestors, err := policies.HasTeamPermission(r, user, team, enums.TeamPermissionManageInvestorAgreements)
	if err != nil {
		return web.Fail(err)
	}
	canManageOperations, err := policies.HasTeamPermission(r, user, team, enums.TeamPermissionManageFarmOperations)
	if err != nil {
		return web.Fail(err)
	}
	if !canManageInvestors && !canManageOperations {
		return web.Abort(http.StatusForbidden)
	}

	plan, err := teams.ResolveWorkspacePlan(r, team)
	if err != nil {
		return web.Fail(err)
	}

	agreementsPayload := []map[string]any{}
	if canManageInvestors {
		agreements, err := model.Query[models.InvestorAgreement]().
			WhereEq("team_id", team.ID).
			WhereIn("status", []string{
				enums.InvestorAgreementStatusActive.String(),
				enums.InvestorAgreementStatusCompleted.String(),
			}).
			OrderBy("title").
			Get(r)
		if err != nil {
			return web.Fail(err)
		}
		for _, ag := range agreements {
			agreementsPayload = append(agreementsPayload, map[string]any{
				"id":       ag.ID,
				"label":    ag.Title,
				"farm_id":  ag.FarmID,
				"cycle_id": ag.ProductionCycleID,
			})
		}
	}

	farmsPayload := []map[string]any{}
	intakesPayload := []map[string]any{}
	if canManageOperations {
		farms, err := model.Query[models.Farm]().
			With("production_cycles").
			WhereEq("team_id", team.ID).
			OrderBy("name").
			Get(r)
		if err != nil {
			return web.Fail(err)
		}
		for _, farm := range farms {
			cycles := make([]map[string]any, 0, len(farm.ProductionCycles))
			for _, cycle := range farm.ProductionCycles {
				cycles = append(cycles, map[string]any{
					"id":    cycle.ID,
					"label": cycle.Name,
				})
			}
			farmsPayload = append(farmsPayload, map[string]any{
				"id":     farm.ID,
				"label":  farm.Name,
				"cycles": cycles,
			})
		}

		intakes, err := model.Query[models.WhatsappIntake]().
			WhereEq("team_id", team.ID).
			WhereEq("review_status", enums.WhatsappIntakeStatusPending.String()).
			OrderByDesc("created_at").
			OrderByDesc("id").
			Get(r)
		if err != nil {
			return web.Fail(err)
		}
		for _, intake := range intakes {
			var dateStr *string
			if intake.SourceDate != nil {
				d := intake.SourceDate.String()
				dateStr = &d
			}
			intakesPayload = append(intakesPayload, map[string]any{
				"id":       intake.ID,
				"farm_id":  intake.FarmID,
				"cycle_id": intake.ProductionCycleID,
				"date":     dateStr,
			})
		}
	}

	summariesQuery := model.Query[models.AiSummary]().
		With("investor_agreement", "farm").
		WhereEq("team_id", team.ID)
	if !canManageOperations {
		summariesQuery = summariesQuery.WhereEq("type", "investor_progress")
	}
	if !canManageInvestors {
		summariesQuery = summariesQuery.WhereNe("type", "investor_progress")
	}
	summaries, err := summariesQuery.OrderByDesc("created_at").OrderByDesc("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	summariesPayload := make([]map[string]any, 0, len(summaries))
	for _, summary := range summaries {
		publicationCurrent := false
		if summary.Status == "published" && summary.InvestorAgreement != nil {
			if current, err := aisummaries.IsCurrent(r, summary, *summary.InvestorAgreement, false); err == nil {
				publicationCurrent = current
			}
		}

		var sourceSnapshot any
		if summary.SourceSnapshot != nil {
			sourceSnapshot = summary.SourceSnapshot.V
		}
		var guardrailReport any
		if summary.GuardrailReport != nil {
			guardrailReport = summary.GuardrailReport.V
		}

		agreementLabel := "Unavailable farm"
		if summary.InvestorAgreement != nil && summary.InvestorAgreement.Title != "" {
			agreementLabel = summary.InvestorAgreement.Title
		} else if summary.Farm != nil && summary.Farm.Name != "" {
			agreementLabel = summary.Farm.Name
		}

		summariesPayload = append(summariesPayload, map[string]any{
			"id":                  summary.ID,
			"status":              summary.Status,
			"type":                summary.Type,
			"source_snapshot":     sourceSnapshot,
			"guardrail_report":    guardrailReport,
			"publication_current": publicationCurrent,
			"generated_text":      summary.GeneratedText,
			"final_text":          summary.FinalText,
			"generated_html":      support.RenderSummaryMarkdown(summary.GeneratedText),
			"final_html":          support.RenderSummaryMarkdown(summary.FinalText),
			"created_at":          summary.CreatedAt.Format("2006-01-02 15:04:05"),
			"agreement_label":     agreementLabel,
		})
	}

	return inertia.Render("ai-summaries/Index", inertia.Props{
		"aiSummariesEnabled":  plan.AllowsAiSummaries(),
		"canManageOperations": canManageOperations,
		"canManage":           true,
		"canManageInvestors":  canManageInvestors,
		"agreements":          agreementsPayload,
		"farms":               farmsPayload,
		"intakes":             intakesPayload,
		"summaries":           summariesPayload,
	})
}

// Store serves POST /{current_team}/ai-summaries.
func Store(r *web.Request) *web.Response {
	user, team, errResp := resolveTeamContext(r)
	if errResp != nil {
		return errResp
	}

	plan, err := teams.ResolveWorkspacePlan(r, team)
	if err != nil {
		return web.Fail(err)
	}
	if !plan.AllowsAiSummaries() {
		return web.Abort(http.StatusForbidden)
	}

	data, err := parseInputMap(r)
	if err != nil {
		return web.Invalid("type", "Invalid request body.")
	}

	summaryType := mapString(data, "type")
	if summaryType == "" {
		summaryType = "investor_progress"
	}
	isInvestorProgress := summaryType == "investor_progress"

	requiredPerm := enums.TeamPermissionManageFarmOperations
	if isInvestorProgress {
		requiredPerm = enums.TeamPermissionManageInvestorAgreements
	}
	allowed, err := policies.HasTeamPermission(r, user, team, requiredPerm)
	if err != nil {
		return web.Fail(err)
	}
	if !allowed {
		return web.Abort(http.StatusForbidden)
	}

	errs := validation.Errors{}
	if !allowedSummaryTypes[summaryType] {
		errs.Add("type", "The selected type is invalid.")
	}

	agreementID, ok := mapInt64Ptr(data, "agreement_id")
	if !ok {
		errs.Add("agreement_id", "The agreement ID must be an integer.")
	}
	farmID, ok := mapInt64Ptr(data, "farm_id")
	if !ok {
		errs.Add("farm_id", "The farm ID must be an integer.")
	}
	cycleID, ok := mapInt64Ptr(data, "production_cycle_id")
	if !ok {
		errs.Add("production_cycle_id", "The production cycle ID must be an integer.")
	}
	intakeID, ok := mapInt64Ptr(data, "whatsapp_intake_id")
	if !ok {
		errs.Add("whatsapp_intake_id", "The WhatsApp intake ID must be an integer.")
	}
	inputText := mapStringPtr(data, "input_text")

	if isInvestorProgress {
		if agreementID == nil || *agreementID <= 0 {
			errs.Add("agreement_id", "The agreement field is required.")
		} else {
			exists, err := db.Table("investor_agreements").
				WhereEq("id", *agreementID).
				WhereEq("team_id", team.ID).
				WhereIn("status", []string{
					enums.InvestorAgreementStatusActive.String(),
					enums.InvestorAgreementStatusCompleted.String(),
				}).
				Exists(r)
			if err != nil {
				return web.Fail(err)
			}
			if !exists {
				errs.Add("agreement_id", "The selected agreement is invalid.")
			}
		}
		if farmID != nil {
			errs.Add("farm_id", "The farm field is prohibited for investor progress summaries.")
		}
		if cycleID != nil {
			errs.Add("production_cycle_id", "The production cycle field is prohibited for investor progress summaries.")
		}
	} else {
		if agreementID != nil {
			errs.Add("agreement_id", "The agreement field is prohibited for internal summaries.")
		}
		if farmID == nil || *farmID <= 0 {
			errs.Add("farm_id", "The farm field is required.")
		} else {
			exists, err := db.Table("farms").
				WhereEq("id", *farmID).
				WhereEq("team_id", team.ID).
				Exists(r)
			if err != nil {
				return web.Fail(err)
			}
			if !exists {
				errs.Add("farm_id", "The selected farm is invalid.")
			}
		}
		if cycleID != nil && *cycleID > 0 && farmID != nil && *farmID > 0 {
			exists, err := db.Table("production_cycles").
				WhereEq("id", *cycleID).
				WhereEq("team_id", team.ID).
				WhereEq("farm_id", *farmID).
				Exists(r)
			if err != nil {
				return web.Fail(err)
			}
			if !exists {
				errs.Add("production_cycle_id", "The selected production cycle is invalid.")
			}
		}
	}

	if summaryType == "intake_cleanup" {
		if intakeID == nil || *intakeID <= 0 {
			errs.Add("whatsapp_intake_id", "The WhatsApp intake field is required.")
		} else if farmID != nil && *farmID > 0 {
			q := db.Table("whatsapp_intakes").
				WhereEq("id", *intakeID).
				WhereEq("team_id", team.ID).
				WhereEq("review_status", enums.WhatsappIntakeStatusPending.String()).
				WhereEq("farm_id", *farmID)
			if cycleID != nil && *cycleID > 0 {
				q = q.WhereEq("production_cycle_id", *cycleID)
			}
			exists, err := q.Exists(r)
			if err != nil {
				return web.Fail(err)
			}
			if !exists {
				errs.Add("whatsapp_intake_id", "The selected WhatsApp intake is invalid.")
			}
		}

		if inputText == nil || strings.TrimSpace(*inputText) == "" {
			errs.Add("input_text", "The input text field is required.")
		} else if len([]rune(*inputText)) > 5000 {
			errs.Add("input_text", "The input text field must not be greater than 5000 characters.")
		}
	} else {
		if intakeID != nil {
			errs.Add("whatsapp_intake_id", "The WhatsApp intake field is prohibited unless type is intake_cleanup.")
		}
		if inputText != nil {
			errs.Add("input_text", "The input text field is prohibited unless type is intake_cleanup.")
		}
	}

	if len(errs) > 0 {
		return web.InvalidErrors(errs)
	}

	if err := db.Transaction(r, func(txCtx context.Context) error {
		summary := models.AiSummary{
			TeamID:              team.ID,
			InvestorAgreementID: agreementID,
			FarmID:              farmID,
			ProductionCycleID:   cycleID,
			WhatsappIntakeID:    intakeID,
			RequestedByID:       &user.ID,
			Status:              "queued",
			Type:                summaryType,
			InputText:           inputText,
		}
		if err := model.Create(txCtx, &summary); err != nil {
			return err
		}

		teamID := team.ID
		actorID := user.ID
		subjectType, subjectID := audit.SubjectRef(model.MorphName[models.AiSummary](), summary.ID)
		if _, err := audit.Record(txCtx, audit.Input{
			TeamID:      &teamID,
			ActorID:     &actorID,
			Action:      "ai_summary.requested",
			SubjectType: subjectType,
			SubjectID:   subjectID,
		}); err != nil {
			return err
		}

		if _, err := queue.Dispatch(txCtx, jobs.GenerateAiSummary{SummaryID: summary.ID}); err != nil {
			return err
		}
		middleware.SignalQueuedWorkAfterCommit(txCtx)
		return nil
	}); err != nil {
		return web.Fail(err)
	}

	support.SuccessToast("Summary generation queued.").Flash(r)
	return web.Redirect(middleware.TeamPath(team.Slug, "ai-summaries"))
}

// Review serves PATCH /{current_team}/ai-summaries/{ai_summary}.
func Review(r *web.Request) *web.Response {
	user, team, errResp := resolveTeamContext(r)
	if errResp != nil {
		return errResp
	}

	canManageInvestors, err := policies.HasTeamPermission(r, user, team, enums.TeamPermissionManageInvestorAgreements)
	if err != nil {
		return web.Fail(err)
	}
	canManageOperations, err := policies.HasTeamPermission(r, user, team, enums.TeamPermissionManageFarmOperations)
	if err != nil {
		return web.Fail(err)
	}
	if !canManageInvestors && !canManageOperations {
		return web.Abort(http.StatusForbidden)
	}

	summaryID, err := r.PathInt("ai_summary")
	if err != nil || summaryID <= 0 {
		return web.Abort(http.StatusNotFound)
	}

	data, err := parseInputMap(r)
	if err != nil {
		return web.Invalid("action", "Invalid request body.")
	}

	action := mapString(data, "action")
	finalText := mapStringPtr(data, "final_text")

	errs := validation.Errors{}
	if action != "approve" && action != "reject" {
		errs.Add("action", "The selected action is invalid.")
	}
	if action == "approve" {
		if finalText == nil || strings.TrimSpace(*finalText) == "" {
			errs.Add("final_text", "The final text field is required when approving a summary.")
		} else if len([]rune(*finalText)) > 20000 {
			errs.Add("final_text", "The final text field must not be greater than 20000 characters.")
		}
	}
	if len(errs) > 0 {
		return web.InvalidErrors(errs)
	}

	var statusErr *validation.Errors
	err = db.Transaction(r, func(txCtx context.Context) error {
		summary, err := model.Query[models.AiSummary]().
			WhereEq("team_id", team.ID).
			WhereEq("id", summaryID).
			LockForUpdate().
			First(txCtx)
		if err != nil {
			return err
		}

		requiredPerm := enums.TeamPermissionManageFarmOperations
		if summary.Type == "investor_progress" {
			requiredPerm = enums.TeamPermissionManageInvestorAgreements
		}
		allowed, err := policies.HasTeamPermission(txCtx, user, team, requiredPerm)
		if err != nil {
			return err
		}
		if !allowed {
			return errForbidden
		}

		if summary.Status != "draft" {
			ve := validation.Errors{}
			ve.Add("action", "Only drafts can be reviewed.")
			statusErr = &ve
			return errValidation
		}

		approved := action == "approve"
		newStatus := "rejected"
		var savedFinalText any
		if approved {
			newStatus = "approved"
			savedFinalText = *finalText
		}
		now := date.Now(txCtx).UTC()
		if err := model.Update(txCtx, &summary, db.Values{
			"status":         newStatus,
			"final_text":     savedFinalText,
			"reviewed_by_id": user.ID,
			"reviewed_at":    now,
		}); err != nil {
			return err
		}

		teamID := team.ID
		actorID := user.ID
		subjectType, subjectID := audit.SubjectRef(model.MorphName[models.AiSummary](), summary.ID)
		_, err = audit.Record(txCtx, audit.Input{
			TeamID:      &teamID,
			ActorID:     &actorID,
			Action:      "ai_summary.reviewed",
			SubjectType: subjectType,
			SubjectID:   subjectID,
			NewValues:   map[string]any{"status": newStatus},
		})
		return err
	})
	if err != nil {
		return mapTxError(err, statusErr)
	}

	support.SuccessToast("Summary reviewed.").Flash(r)
	return web.Redirect(middleware.TeamPath(team.Slug, "ai-summaries"))
}

// Publish serves PATCH /{current_team}/ai-summaries/{ai_summary}/publish.
func Publish(r *web.Request) *web.Response {
	user, team, errResp := resolveTeamContext(r)
	if errResp != nil {
		return errResp
	}

	allowed, err := policies.HasTeamPermission(r, user, team, enums.TeamPermissionManageInvestorAgreements)
	if err != nil {
		return web.Fail(err)
	}
	if !allowed {
		return web.Abort(http.StatusForbidden)
	}

	summaryID, err := r.PathInt("ai_summary")
	if err != nil || summaryID <= 0 {
		return web.Abort(http.StatusNotFound)
	}

	var statusErr *validation.Errors
	err = db.Transaction(r, func(txCtx context.Context) error {
		summary, err := model.Query[models.AiSummary]().
			WhereEq("team_id", team.ID).
			WhereEq("id", summaryID).
			LockForUpdate().
			First(txCtx)
		if err != nil {
			return err
		}
		if summary.InvestorAgreementID == nil {
			return &db.NotFoundError{}
		}

		agreement, err := model.Query[models.InvestorAgreement]().
			WhereEq("team_id", team.ID).
			WhereEq("id", *summary.InvestorAgreementID).
			LockForUpdate().
			First(txCtx)
		if err != nil {
			return err
		}

		current, err := aisummaries.IsCurrent(txCtx, summary, agreement, true)
		if err != nil {
			return err
		}
		if summary.Status != "approved" || summary.FinalText == nil || strings.TrimSpace(*summary.FinalText) == "" || !current {
			ve := validation.Errors{}
			ve.Add("publication", "Only a reviewed progress summary with current, eligible sources can be published. Generate a new draft if its sources or agreement changed.")
			statusErr = &ve
			return errValidation
		}

		now := date.Now(txCtx).UTC()
		if err := model.Update(txCtx, &summary, db.Values{
			"status":          "published",
			"published_by_id": user.ID,
			"published_at":    now,
		}); err != nil {
			return err
		}

		teamID := team.ID
		actorID := user.ID
		subjectType, subjectID := audit.SubjectRef(model.MorphName[models.AiSummary](), summary.ID)
		_, err = audit.Record(txCtx, audit.Input{
			TeamID:      &teamID,
			ActorID:     &actorID,
			Action:      "ai_summary.published",
			SubjectType: subjectType,
			SubjectID:   subjectID,
		})
		return err
	})
	if err != nil {
		return mapTxError(err, statusErr)
	}

	support.SuccessToast("Summary published to the assigned investor.").Flash(r)
	return web.Redirect(middleware.TeamPath(team.Slug, "ai-summaries"))
}

// Withdraw serves PATCH /{current_team}/ai-summaries/{ai_summary}/withdraw.
func Withdraw(r *web.Request) *web.Response {
	user, team, errResp := resolveTeamContext(r)
	if errResp != nil {
		return errResp
	}

	allowed, err := policies.HasTeamPermission(r, user, team, enums.TeamPermissionManageInvestorAgreements)
	if err != nil {
		return web.Fail(err)
	}
	if !allowed {
		return web.Abort(http.StatusForbidden)
	}

	summaryID, err := r.PathInt("ai_summary")
	if err != nil || summaryID <= 0 {
		return web.Abort(http.StatusNotFound)
	}

	var statusErr *validation.Errors
	err = db.Transaction(r, func(txCtx context.Context) error {
		summary, err := model.Query[models.AiSummary]().
			WhereEq("team_id", team.ID).
			WhereEq("id", summaryID).
			LockForUpdate().
			First(txCtx)
		if err != nil {
			return err
		}
		if summary.Status != "published" {
			ve := validation.Errors{}
			ve.Add("publication", "Only published summaries can be withdrawn.")
			statusErr = &ve
			return errValidation
		}

		if err := model.Update(txCtx, &summary, db.Values{
			"status":          "approved",
			"published_by_id": nil,
			"published_at":    nil,
		}); err != nil {
			return err
		}

		teamID := team.ID
		actorID := user.ID
		subjectType, subjectID := audit.SubjectRef(model.MorphName[models.AiSummary](), summary.ID)
		_, err = audit.Record(txCtx, audit.Input{
			TeamID:      &teamID,
			ActorID:     &actorID,
			Action:      "ai_summary.withdrawn",
			SubjectType: subjectType,
			SubjectID:   subjectID,
		})
		return err
	})
	if err != nil {
		return mapTxError(err, statusErr)
	}

	support.SuccessToast("Summary withdrawn from the investor portal.").Flash(r)
	return web.Redirect(middleware.TeamPath(team.Slug, "ai-summaries"))
}

var (
	errForbidden  = errors.New("forbidden")
	errValidation = errors.New("validation failed")
)

func mapTxError(err error, statusErr *validation.Errors) *web.Response {
	if errors.Is(err, errForbidden) {
		return web.Abort(http.StatusForbidden)
	}
	if errors.Is(err, errValidation) && statusErr != nil {
		return web.InvalidErrors(*statusErr)
	}
	if _, missing := errors.AsType[*db.NotFoundError](err); missing {
		return web.Abort(http.StatusNotFound)
	}
	return web.Fail(err)
}

func resolveTeamContext(r *web.Request) (*models.User, *models.Team, *web.Response) {
	user := models.CurrentUser(r)
	if user == nil {
		return nil, nil, web.Abort(http.StatusUnauthorized)
	}
	team := middleware.CurrentTeam(r)
	if team == nil {
		return nil, nil, web.Abort(http.StatusNotFound)
	}
	return user, team, nil
}

func parseInputMap(r *web.Request) (map[string]any, error) {
	ct := strings.ToLower(r.Header.Get("Content-Type"))
	if strings.Contains(ct, "application/json") {
		out := map[string]any{}
		if r.Body == nil {
			return out, nil
		}
		body, err := io.ReadAll(io.LimitReader(r.Body, 2<<20))
		if err != nil {
			return nil, err
		}
		if strings.TrimSpace(string(body)) == "" {
			return out, nil
		}
		if err := json.Unmarshal(body, &out); err != nil {
			return nil, err
		}
		return out, nil
	}

	if err := r.ParseForm(); err != nil {
		return nil, err
	}
	out := map[string]any{}
	for k, vals := range r.PostForm {
		if len(vals) == 1 {
			out[k] = vals[0]
		} else if len(vals) > 1 {
			out[k] = vals
		}
	}
	return out, nil
}

func mapString(m map[string]any, key string) string {
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	case float64:
		return strings.TrimSpace(strconv.FormatFloat(t, 'f', -1, 64))
	case int64:
		return strconv.FormatInt(t, 10)
	case int:
		return strconv.Itoa(t)
	case json.Number:
		return strings.TrimSpace(t.String())
	default:
		return ""
	}
}

func mapStringPtr(m map[string]any, key string) *string {
	s := mapString(m, key)
	if s == "" {
		return nil
	}
	return &s
}

func mapInt64Ptr(m map[string]any, key string) (*int64, bool) {
	v, exists := m[key]
	if !exists || v == nil {
		return nil, true
	}
	if s, ok := v.(string); ok && strings.TrimSpace(s) == "" {
		return nil, true
	}
	n, ok := toInt64(v)
	if !ok {
		return nil, false
	}
	return &n, true
}

func toInt64(v any) (int64, bool) {
	switch t := v.(type) {
	case int64:
		return t, true
	case int:
		return int64(t), true
	case float64:
		if t != float64(int64(t)) {
			return 0, false
		}
		return int64(t), true
	case json.Number:
		n, err := t.Int64()
		return n, err == nil
	case string:
		n, err := strconv.ParseInt(strings.TrimSpace(t), 10, 64)
		return n, err == nil
	default:
		return 0, false
	}
}
