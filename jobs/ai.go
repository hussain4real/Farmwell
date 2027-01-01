package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"slices"
	"strings"
	"time"

	medialibrary "github.com/spatie/laravel-medialibrary-go"
	"go.laravel.com/ai"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	aiactions "app/actions/ai"
	"app/agents"
	"app/classifiers"
	"app/enums"
	"app/models"
)

const aiSummaryProviderTimeout = 45 * time.Second

var retryableProviderStatuses = []int{408, 500, 502, 503, 504, 520, 522, 524}

// GenerateAiSummary generates a queued AI summary draft, runs compliance guardrails,
// and transitions status to draft (or failed on terminal failure).
type GenerateAiSummary struct {
	SummaryID int64 `json:"summary_id"`
}

func (GenerateAiSummary) JobOptions() queue.Options {
	return queue.Options{
		Tries:   3,
		Timeout: 110 * time.Second,
		Backoff: []time.Duration{10 * time.Second, 30 * time.Second},
	}
}

func (j GenerateAiSummary) Handle(ctx context.Context) error {
	if err := j.generate(ctx); err != nil {
		if !isRetryableSummaryError(err) {
			return queue.Fail(err)
		}
		return err
	}
	return nil
}

func (j GenerateAiSummary) Failed(ctx context.Context, _ error) error {
	_, err := db.Table("ai_summaries").
		WhereEq("id", j.SummaryID).
		WhereEq("status", "queued").
		Update(ctx, db.Values{
			"status":     "failed",
			"updated_at": date.Now(ctx).UTC(),
		})
	return err
}

func (j GenerateAiSummary) generate(ctx context.Context) error {
	summary, err := model.Query[models.AiSummary]().
		WhereEq("id", j.SummaryID).
		WhereEq("status", "queued").
		First(ctx)
	if err != nil {
		if _, missing := errors.AsType[*db.NotFoundError](err); missing {
			return nil
		}
		return err
	}

	summaryType := summary.Type
	if !slices.Contains([]string{"investor_progress", "weekly", "risk_decision", "intake_cleanup"}, summaryType) {
		return errors.New("The summary type is not supported.")
	}

	var agreement *models.InvestorAgreement
	var farmID int64
	var cycleID *int64

	if summaryType == "investor_progress" {
		if summary.InvestorAgreementID == nil {
			return errors.New("The agreement is no longer eligible for a summary.")
		}
		row, err := model.Query[models.InvestorAgreement]().
			WhereEq("id", *summary.InvestorAgreementID).
			WhereEq("team_id", summary.TeamID).
			WhereIn("status", []string{
				enums.InvestorAgreementStatusActive.String(),
				enums.InvestorAgreementStatusCompleted.String(),
			}).
			First(ctx)
		if err != nil {
			if _, missing := errors.AsType[*db.NotFoundError](err); missing {
				return errors.New("The agreement is no longer eligible for a summary.")
			}
			return err
		}
		agreement = &row
		farmID = row.FarmID
		cycleID = row.ProductionCycleID
	} else {
		if summary.FarmID == nil || *summary.FarmID <= 0 {
			return errors.New("The farm is not eligible for a summary.")
		}
		farmID = *summary.FarmID
		cycleID = summary.ProductionCycleID

		farmExists, err := model.Query[models.Farm]().
			WhereEq("id", farmID).
			WhereEq("team_id", summary.TeamID).
			Exists(ctx)
		if err != nil {
			return err
		}
		if !farmExists {
			return errors.New("The farm is not eligible for a summary.")
		}

		if cycleID != nil && *cycleID > 0 {
			cycleExists, err := model.Query[models.ProductionCycle]().
				WhereEq("id", *cycleID).
				WhereEq("team_id", summary.TeamID).
				WhereEq("farm_id", farmID).
				Exists(ctx)
			if err != nil {
				return err
			}
			if !cycleExists {
				return errors.New("The production cycle is not eligible for a summary.")
			}
		}
	}

	today := date.Today(ctx)
	weekAgo := today.AddDays(-6)

	var activities []models.FarmActivity
	if summaryType != "intake_cleanup" {
		q := model.Query[models.FarmActivity]().
			WhereEq("team_id", summary.TeamID).
			WhereEq("farm_id", farmID).
			WhereNotNull("investor_safe_summary").
			OrderByDesc("activity_date").
			OrderByDesc("id").
			Limit(20)
		if cycleID != nil && *cycleID > 0 {
			q = q.WhereEq("production_cycle_id", *cycleID)
		}
		if summaryType == "weekly" {
			q = q.Where("activity_date", ">=", weekAgo.String()).
				Where("activity_date", "<=", today.String())
		}
		activities, err = q.Get(ctx)
		if err != nil {
			return err
		}
	}

	var tasks []models.FarmTask
	if summaryType == "weekly" || summaryType == "risk_decision" {
		q := model.Query[models.FarmTask]().
			WhereEq("team_id", summary.TeamID).
			WhereEq("farm_id", farmID).
			WhereEq("investor_visible", true).
			OrderByDesc("due_on").
			OrderByDesc("id").
			Limit(20)
		if cycleID != nil && *cycleID > 0 {
			q = q.WhereEq("production_cycle_id", *cycleID)
		}
		if summaryType == "weekly" {
			q = q.Where("due_on", ">=", weekAgo.String()).
				Where("due_on", "<=", today.String())
		} else {
			q = q.WhereIn("status", []string{
				enums.FarmTaskStatusBlocked.String(),
				enums.FarmTaskStatusDelayed.String(),
			})
		}
		tasks, err = q.Get(ctx)
		if err != nil {
			return err
		}
	}

	var intake *models.WhatsappIntake
	if summaryType == "intake_cleanup" && summary.WhatsappIntakeID != nil && *summary.WhatsappIntakeID > 0 {
		q := model.Query[models.WhatsappIntake]().
			WhereEq("id", *summary.WhatsappIntakeID).
			WhereEq("team_id", summary.TeamID).
			WhereEq("farm_id", farmID).
			WhereEq("review_status", enums.WhatsappIntakeStatusPending.String())
		if cycleID != nil && *cycleID > 0 {
			q = q.WhereEq("production_cycle_id", *cycleID)
		}
		row, findErr := q.First(ctx)
		if findErr != nil {
			if _, missing := errors.AsType[*db.NotFoundError](findErr); !missing {
				return findErr
			}
		} else {
			if summary.InputText == nil || strings.TrimSpace(*summary.InputText) == "" {
				return errors.New("A sanitized intake excerpt is required.")
			}
			intake = &row
		}
	}

	if len(activities) == 0 && len(tasks) == 0 && intake == nil {
		return errors.New("No eligible records are available for a summary.")
	}

	activityIDs := make([]int64, 0, len(activities))
	activityRecords := make([]map[string]any, 0, len(activities))
	for _, a := range activities {
		activityIDs = append(activityIDs, a.ID)
		safeSummary := ""
		if a.InvestorSafeSummary != nil {
			safeSummary = *a.InvestorSafeSummary
		}
		activityRecords = append(activityRecords, map[string]any{
			"id":      a.ID,
			"date":    a.ActivityDate.String(),
			"type":    a.ActivityType,
			"status":  a.Status,
			"summary": safeSummary,
		})
	}

	taskIDs := make([]int64, 0, len(tasks))
	taskRecords := make([]map[string]any, 0, len(tasks))
	for _, t := range tasks {
		taskIDs = append(taskIDs, t.ID)
		var dueOn any
		if !t.DueOn.IsZero() {
			dueOn = t.DueOn.String()
		}
		taskRecords = append(taskRecords, map[string]any{
			"id":     t.ID,
			"title":  t.Title,
			"type":   t.ActivityType,
			"status": t.Status,
			"due_on": dueOn,
		})
	}

	var intakeRecord any
	intakeIDs := make([]int64, 0, 1)
	if intake != nil {
		intakeIDs = append(intakeIDs, intake.ID)
		var srcDate any
		if intake.SourceDate != nil {
			srcDate = intake.SourceDate.String()
		}
		intakeRecord = map[string]any{
			"id":      intake.ID,
			"date":    srcDate,
			"message": summary.InputText,
		}
	}

	var instruction string
	switch summaryType {
	case "investor_progress":
		instruction = "Summarize these investor-safe farm activities for review:"
	case "weekly":
		instruction = "Draft a weekly farm progress summary from these records for internal review:"
	case "risk_decision":
		instruction = "Identify risks, uncertainties, and decisions needing human attention from these records for internal review:"
	case "intake_cleanup":
		instruction = "Suggest a clear activity record from this intake message for internal review. Do not execute or convert it:"
	}

	var records any
	if summaryType == "investor_progress" {
		records = activityRecords
	} else {
		records = map[string]any{
			"activities": activityRecords,
			"tasks":      taskRecords,
			"intake":     intakeRecord,
		}
	}

	encodedRecords, err := json.Marshal(records)
	if err != nil {
		return err
	}
	prompt := instruction + "\n" + string(encodedRecords)

	var investorID any
	if agreement != nil {
		investorID = agreement.InvestorID
	}
	generationContext := map[string]any{
		"team_id":             summary.TeamID,
		"investor_id":         investorID,
		"farm_id":             farmID,
		"production_cycle_id": cycleID,
	}
	sourceRecords := map[string]any{
		"activities":       activityIDs,
		"tasks":            taskIDs,
		"whatsapp_intakes": intakeIDs,
	}

	aiCfg := aiactions.ResolveAIConfig(ctx)
	configuredProvider := strings.TrimSpace(aiCfg.DefaultProvider)
	configuredModel := strings.TrimSpace(aiCfg.SummaryModel)

	teamID := summary.TeamID
	summaryID := summary.ID

	var pending ai.Pending[string]
	var runCtx context.Context
	if summaryType == "investor_progress" {
		pending = agents.InvestorProgressSummary().Prompt(prompt)
		runCtx = agents.WithInvestorProgressSummaryContext(ctx, &teamID, summary.RequestedByID, &summaryID)
	} else {
		pending = agents.InternalFarmSummary().Prompt(prompt)
		runCtx = agents.WithInternalFarmSummaryContext(ctx, &teamID, summary.RequestedByID, enums.AiUsageFeatureFromSummaryType(summaryType), &summaryID)
	}

	if configuredProvider != "" {
		pending = pending.Provider(ai.Provider(configuredProvider))
	}
	if configuredModel != "" {
		pending = pending.Model(ai.ModelID(configuredModel))
	}
	pending = pending.Timeout(aiSummaryProviderTimeout)

	res, err := pending.Run(runCtx)
	if err != nil {
		return err
	}

	guardrailReport, err := classifiers.CheckAiSummaryGuardrails(ctx, summary, records, res.Text)
	if err != nil {
		return err
	}

	actIDsJSON, _ := json.Marshal(activityIDs)
	srcRecsJSON, _ := json.Marshal(sourceRecords)
	snapJSON, _ := json.Marshal(activityRecords)
	genCtxJSON, _ := json.Marshal(generationContext)

	var guardrailVal any
	if guardrailReport != nil {
		if raw, marshalErr := json.Marshal(guardrailReport); marshalErr == nil {
			guardrailVal = string(raw)
		}
	}

	_, err = db.Table("ai_summaries").
		WhereEq("id", summary.ID).
		WhereEq("status", "queued").
		Update(ctx, db.Values{
			"prompt":              prompt,
			"source_activity_ids": string(actIDsJSON),
			"source_records":      string(srcRecsJSON),
			"source_snapshot":     string(snapJSON),
			"generation_context":  string(genCtxJSON),
			"guardrail_report":    guardrailVal,
			"generated_text":      res.Text,
			"status":              "draft",
			"updated_at":          date.Now(ctx).UTC(),
		})
	return err
}

func isRetryableSummaryError(err error) bool {
	if err == nil {
		return false
	}

	if _, insufficient := errors.AsType[*ai.InsufficientCreditsError](err); insufficient {
		return false
	}
	if rl, ok := errors.AsType[*ai.RateLimitedError](err); ok {
		return !rl.Permanent
	}
	if _, ok := errors.AsType[*ai.OverloadedError](err); ok {
		return true
	}
	if pe, ok := errors.AsType[*ai.ProviderError](err); ok {
		if pe.Code == "insufficient_quota" || pe.Code == "billing_hard_limit_reached" {
			return false
		}
		if pe.Retryable || slices.Contains(retryableProviderStatuses, pe.Status) {
			return true
		}
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var netErr net.Error
	return errors.As(err, &netErr) && netErr.Timeout()
}

// AssessApprovalRiskJob runs AI risk assessment for a newly created approval request.
type AssessApprovalRiskJob struct {
	ApprovalRequestID int64 `json:"approval_request_id"`
}

func (AssessApprovalRiskJob) JobOptions() queue.Options {
	return queue.Options{Tries: 1, Timeout: 30 * time.Second}
}

func (j AssessApprovalRiskJob) Handle(ctx context.Context) error {
	req, err := model.Find[models.ApprovalRequest](ctx, j.ApprovalRequestID)
	if err != nil {
		if _, missing := errors.AsType[*db.NotFoundError](err); missing {
			return nil
		}
		return err
	}
	return classifiers.AssessApprovalRisk(ctx, &req)
}

// AssessHealthEventJob runs AI urgency and risk assessment for a health event.
type AssessHealthEventJob struct {
	HealthEventID int64 `json:"health_event_id"`
}

func (AssessHealthEventJob) JobOptions() queue.Options {
	return queue.Options{Tries: 1, Timeout: 30 * time.Second}
}

func (j AssessHealthEventJob) Handle(ctx context.Context) error {
	event, err := model.Find[models.HealthEvent](ctx, j.HealthEventID)
	if err != nil {
		if _, missing := errors.AsType[*db.NotFoundError](err); missing {
			return nil
		}
		return err
	}
	return classifiers.AssessHealthEvent(ctx, &event)
}

// TriageWhatsappIntakeJob runs AI triage classification for a WhatsApp intake.
type TriageWhatsappIntakeJob struct {
	WhatsappIntakeID int64 `json:"whatsapp_intake_id"`
}

func (TriageWhatsappIntakeJob) JobOptions() queue.Options {
	return queue.Options{Tries: 1, Timeout: 30 * time.Second}
}

func (j TriageWhatsappIntakeJob) Handle(ctx context.Context) error {
	intake, err := model.Find[models.WhatsappIntake](ctx, j.WhatsappIntakeID)
	if err != nil {
		if _, missing := errors.AsType[*db.NotFoundError](err); missing {
			return nil
		}
		return err
	}
	return classifiers.TriageWhatsappIntake(ctx, &intake)
}

// VerifyEvidenceMediaJob runs multimodal AI verification on an uploaded evidence media item.
type VerifyEvidenceMediaJob struct {
	MediaID int64 `json:"media_id"`
}

func (VerifyEvidenceMediaJob) JobOptions() queue.Options {
	return queue.Options{Tries: 1, Timeout: 30 * time.Second}
}

func (j VerifyEvidenceMediaJob) Handle(ctx context.Context) error {
	lib := medialibrary.From(ctx)
	if lib == nil {
		return nil
	}
	media, err := lib.Find(ctx, j.MediaID)
	if err != nil {
		if _, missing := errors.AsType[*db.NotFoundError](err); missing {
			return nil
		}
		return err
	}
	return classifiers.VerifyEvidenceMedia(ctx, &media)
}
