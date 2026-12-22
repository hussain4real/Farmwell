package classifiers

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	medialibrary "github.com/spatie/laravel-medialibrary-go"
	"go.laravel.com/ai"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/enums"
	"app/models"
)

var intakeRecordTypeOptions = []ai.ChoiceOption{
	ai.Option("farm_activity", "General field diary work, planting, weeding, feeding, maintenance, or observation."),
	ai.Option("daily_log", "Routine daily metrics such as mortality count, feed kg, egg count, or water quality readings."),
	ai.Option("expense", "Purchase, receipt, payment, labour wage, fuel, feed, or input cost."),
	ai.Option("health_event", "Disease symptoms, mortality spike, pest issue, vaccination, or veterinary treatment."),
	ai.Option("harvest_sale", "Harvest output weight/crates, crop yield, or produce sale to a buyer."),
	ai.Option("other", "General message, greeting, or unclear note that does not fit the categories above."),
}

// TriageWhatsappIntake classifies an incoming WhatsApp field intake and persists ai_triage metadata,
// optionally auto-filling farm_id or production_cycle_id when confidence >= 0.80.
func TriageWhatsappIntake(ctx context.Context, intake *models.WhatsappIntake) error {
	if intake == nil {
		return nil
	}

	team, err := model.Find[models.Team](ctx, intake.TeamID)
	if err != nil {
		return err
	}

	farms, err := model.Query[models.Farm]().
		WhereEq("team_id", team.ID).
		OrderBy("name").
		Get(ctx)
	if err != nil {
		return err
	}

	cycles, err := model.Query[models.ProductionCycle]().
		WhereEq("team_id", team.ID).
		WhereIn("status", []string{
			enums.ProductionCycleStatusActive.String(),
			enums.ProductionCycleStatusPlanned.String(),
			enums.ProductionCycleStatusDelayed.String(),
		}).
		OrderBy("name").
		Get(ctx)
	if err != nil {
		return err
	}

	var attachments []ai.Attachment
	if lib := medialibrary.From(ctx); lib != nil {
		owner := medialibrary.Owner{
			Type: intake.MorphName(),
			ID:   strconv.FormatInt(intake.ID, 10),
		}
		if items, mediaErr := lib.GetMedia(ctx, owner, models.WhatsappIntakeEvidenceCollection); mediaErr == nil {
			for _, m := range items {
				if len(attachments) >= 3 {
					break
				}
				if att, attErr := ImageAttachmentFor(ctx, m); attErr == nil && att != nil {
					attachments = append(attachments, *att)
				}
			}
		}
	}

	var sourceDate any
	if intake.SourceDate != nil {
		sourceDate = intake.SourceDate.String()
	}

	pending := ai.ClassifyJSON(map[string]any{
		"workspace":                   team.Name,
		"source_sender":               intake.SourceSender,
		"source_date":                 sourceDate,
		"source_message":              intake.SourceMessage,
		"current_farm_id":             intake.FarmID,
		"current_production_cycle_id": intake.ProductionCycleID,
		"attachment_count":            len(attachments),
	}).
		Choice("record_type", "What Farmwell operational record type does this WhatsApp intake describe?", intakeRecordTypeOptions...).
		Boolean("is_urgent", "Does this intake report an urgent operational issue such as a mortality spike, disease/pest outbreak, or critical equipment failure?").
		Boolean("needs_follow_up", "Is key information missing (such as unclear farm, missing quantity/amount, or ambiguous description) that requires follow-up before conversion?")

	for _, att := range attachments {
		pending = pending.Attach(att)
	}

	farmByID := make(map[int64]models.Farm, len(farms))
	farmOpts := make([]ai.ChoiceOption, 0, len(farms))
	for _, f := range farms {
		farmByID[f.ID] = f
		farmOpts = append(farmOpts, ai.Option(
			fmt.Sprintf("farm_%d", f.ID),
			fmt.Sprintf("%s (%s)", f.Name, f.FarmType),
		))
	}
	askFarm := len(farmOpts) >= 2
	if askFarm {
		pending = pending.Choice("farm_id", "Which workspace farm does this WhatsApp intake belong to?", farmOpts...)
	}

	cycleByID := make(map[int64]models.ProductionCycle, len(cycles))
	cycleOpts := make([]ai.ChoiceOption, 0, len(cycles))
	for _, c := range cycles {
		cycleByID[c.ID] = c
		cycleOpts = append(cycleOpts, ai.Option(
			fmt.Sprintf("cycle_%d", c.ID),
			fmt.Sprintf("%s (farm_id: %d, status: %s)", c.Name, c.FarmID, c.Status),
		))
	}
	askCycle := len(cycleOpts) >= 2
	if askCycle {
		pending = pending.Choice("production_cycle_id", "Which active production cycle does this WhatsApp intake belong to?", cycleOpts...)
	}

	teamID := team.ID
	resp, err := Run(
		ctx,
		pending,
		enums.AiUsageFeatureWhatsappIntakeTriage,
		&teamID,
		intake.ImportedByID,
		"App\\Ai\\Classifiers\\TriageWhatsappIntake",
		map[string]any{
			"whatsapp_intake_id": intake.ID,
		},
		0,
	)
	if err != nil || resp == nil {
		return err
	}

	recordType := "other"
	var recordTypeConfidence any
	if ans, err := resp.Result.Choice("record_type"); err == nil && ans.Choice != "" {
		recordType = ans.Choice
		prob := ans.Probability
		if p, ok := ans.ProbabilityOf(recordType); ok {
			prob = p
		}
		recordTypeConfidence = roundTo(prob, 4)
	}

	var suggestedFarmID *int64
	var suggestedFarmConfidence float64
	var suggestedFarmConfidenceOut any
	if askFarm {
		if ans, err := resp.Result.Choice("farm_id"); err == nil {
			prob := ans.Probability
			if p, ok := ans.ProbabilityOf(ans.Choice); ok {
				prob = p
			}
			if parsed, ok := parsePrefixedID(ans.Choice, "farm_"); ok {
				if _, exists := farmByID[parsed]; exists {
					suggestedFarmID = &parsed
					suggestedFarmConfidence = roundTo(prob, 4)
					suggestedFarmConfidenceOut = suggestedFarmConfidence
				}
			}
		}
	}

	var suggestedCycleID *int64
	var suggestedCycleConfidence float64
	var suggestedCycleConfidenceOut any
	if askCycle {
		if ans, err := resp.Result.Choice("production_cycle_id"); err == nil {
			prob := ans.Probability
			if p, ok := ans.ProbabilityOf(ans.Choice); ok {
				prob = p
			}
			if parsed, ok := parsePrefixedID(ans.Choice, "cycle_"); ok {
				if _, exists := cycleByID[parsed]; exists {
					suggestedCycleID = &parsed
					suggestedCycleConfidence = roundTo(prob, 4)
					suggestedCycleConfidenceOut = suggestedCycleConfidence
				}
			}
		}
	}

	isUrgent := false
	var urgentProb any
	if ans, err := resp.Result.Boolean("is_urgent"); err == nil {
		isUrgent = ans.IsTrueAbove(0.60)
		urgentProb = roundTo(ans.Probability, 4)
	}

	needsFollowUp := false
	var followUpProb any
	if ans, err := resp.Result.Boolean("needs_follow_up"); err == nil {
		needsFollowUp = ans.IsTrueAbove(0.60)
		followUpProb = roundTo(ans.Probability, 4)
	}

	triage := map[string]any{
		"record_type":                recordType,
		"record_type_confidence":     recordTypeConfidence,
		"suggested_farm_id":          suggestedFarmID,
		"suggested_farm_confidence":  suggestedFarmConfidenceOut,
		"suggested_cycle_id":         suggestedCycleID,
		"suggested_cycle_confidence": suggestedCycleConfidenceOut,
		"is_urgent":                  isUrgent,
		"urgent_probability":         urgentProb,
		"needs_follow_up":            needsFollowUp,
		"follow_up_probability":      followUpProb,
		"triaged_at":                 date.Now(ctx).UTC().Format(time.RFC3339),
	}

	updates := db.Values{
		"ai_triage": db.JSON[map[string]any]{V: triage},
	}

	targetFarmID := intake.FarmID
	var newFarmID *int64
	if intake.FarmID == nil && suggestedFarmID != nil && suggestedFarmConfidence >= 0.80 {
		updates["farm_id"] = *suggestedFarmID
		targetFarmID = suggestedFarmID
		newFarmID = suggestedFarmID
	}

	var newCycleID *int64
	if intake.ProductionCycleID == nil && suggestedCycleID != nil && suggestedCycleConfidence >= 0.80 {
		cycle := cycleByID[*suggestedCycleID]
		if targetFarmID == nil || cycle.FarmID == *targetFarmID {
			updates["production_cycle_id"] = *suggestedCycleID
			newCycleID = suggestedCycleID
		}
	}

	if err := model.Update(ctx, intake, updates); err != nil {
		return err
	}
	if newFarmID != nil {
		intake.FarmID = newFarmID
	}
	if newCycleID != nil {
		intake.ProductionCycleID = newCycleID
	}
	intake.AiTriage = &db.JSON[map[string]any]{V: triage}
	return nil
}

func parsePrefixedID(value, prefix string) (int64, bool) {
	if !strings.HasPrefix(value, prefix) {
		return 0, false
	}
	id, err := strconv.ParseInt(strings.TrimPrefix(value, prefix), 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}
