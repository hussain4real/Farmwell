package classifiers

import (
	"context"
	"time"

	"go.laravel.com/ai"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/enums"
	"app/models"
)

var healthUrgencyLevels = []string{
	"Routine: preventive schedule, routine vaccination, or normal biosecurity check.",
	"Monitor: mild symptom or follow-up check requiring routine observation.",
	"Urgent: active illness, elevated mortality, or treatment needing prompt attention.",
	"Critical: severe outbreak risk, mass mortality, or immediate biosecurity containment needed.",
}

var healthUrgencyLabels = []string{"Routine", "Monitor", "Urgent", "Critical"}

// AssessHealthEvent classifies urgency, outbreak risk, withdrawal risk, and suggested event type.
func AssessHealthEvent(ctx context.Context, event *models.HealthEvent) error {
	if event == nil {
		return nil
	}

	typeOptions := make([]ai.ChoiceOption, 0, len(enums.HealthEventTypeValues()))
	for _, t := range enums.HealthEventTypeValues() {
		typeOptions = append(typeOptions, ai.Option(t.String(), t.Label()))
	}

	var completedOn any
	if event.CompletedOn != nil {
		completedOn = event.CompletedOn.String()
	}

	pending := ai.ClassifyJSON(map[string]any{
		"event_type":           event.EventType,
		"title":                event.Title,
		"product_name":         event.ProductName,
		"dosage":               event.Dosage,
		"administration_route": event.AdministrationRoute,
		"scheduled_on":         event.ScheduledOn.String(),
		"completed_on":         completedOn,
		"withdrawal_days":      event.WithdrawalDays,
		"status":               event.Status,
		"affected_count":       event.AffectedCount,
		"notes":                event.Notes,
	}).
		Score("urgency", "Rate the operational and veterinary urgency of this farm health event.", healthUrgencyLevels...).
		Boolean("outbreak_risk", "Do the notes or affected count indicate potential infectious outbreak, contagious disease, or acute mortality risk?").
		Boolean("withdrawal_risk", "Does this event involve medication, antibiotics, chemical sprays, or treatment where withdrawal days are missing or harvest safety needs attention?").
		Choice("suggested_event_type", "Which Farmwell health event type best matches the event title and notes?", typeOptions...)

	teamID := event.TeamID
	resp, err := Run(
		ctx,
		pending,
		enums.AiUsageFeatureHealthEventAssessment,
		&teamID,
		event.RecordedByID,
		"App\\Ai\\Classifiers\\AssessHealthEvent",
		map[string]any{
			"health_event_id": event.ID,
		},
		0,
	)
	if err != nil || resp == nil {
		return err
	}

	urgencyLevel := 0
	var urgencyScore any
	if ans, err := resp.Result.Score("urgency"); err == nil {
		urgencyLevel = scoreLevel(ans, len(healthUrgencyLabels)-1)
		urgencyScore = roundTo(ans.Score, 3)
	}
	urgencyLabel := "Routine"
	if urgencyLevel >= 0 && urgencyLevel < len(healthUrgencyLabels) {
		urgencyLabel = healthUrgencyLabels[urgencyLevel]
	}

	outbreakRisk := false
	if ans, err := resp.Result.Boolean("outbreak_risk"); err == nil {
		outbreakRisk = ans.IsTrueAbove(0.60)
	}

	withdrawalRisk := false
	if ans, err := resp.Result.Boolean("withdrawal_risk"); err == nil {
		withdrawalRisk = ans.IsTrueAbove(0.60)
	}

	suggestedType := event.EventType
	if ans, err := resp.Result.Choice("suggested_event_type"); err == nil && ans.Choice != "" {
		suggestedType = ans.Choice
	}

	assessment := map[string]any{
		"urgency_level":        urgencyLevel,
		"urgency_label":        urgencyLabel,
		"urgency_score":        urgencyScore,
		"outbreak_risk":        outbreakRisk,
		"withdrawal_risk":      withdrawalRisk,
		"suggested_event_type": suggestedType,
		"assessed_at":          date.Now(ctx).UTC().Format(time.RFC3339),
	}

	if err := model.Update(ctx, event, db.Values{
		"ai_assessment": db.JSON[map[string]any]{V: assessment},
	}); err != nil {
		return err
	}
	event.AIAssessment = &db.JSON[map[string]any]{V: assessment}
	return nil
}
