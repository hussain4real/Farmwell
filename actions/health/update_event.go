package health

import (
	"context"
	"errors"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
	"go.laravel.com/validation"

	"app/actions/audit"
	"app/actions/inventory"
	"app/enums"
	"app/models"
)

// UpdateEventInput holds partial update fields mirroring UpdateHealthEventRequest.
type UpdateEventInput struct {
	Status                validation.Sometimes[string]
	CompletedOn           validation.Sometimes[*date.Date]
	AffectedCount         validation.Sometimes[*int64]
	CostMinor             validation.Sometimes[int64]
	OutcomeNotes          validation.Sometimes[*string]
	InventoryQuantityUsed *numeric.Decimal
}

// UpdateEvent mirrors App\Actions\Health\UpdateHealthEvent inside a transaction,
// optionally deducting linked inventory stock atomically when completing an event.
func UpdateEvent(ctx context.Context, team *models.Team, event *models.HealthEvent, actor *models.User, input UpdateEventInput) (models.HealthEvent, error) {
	if team == nil || event == nil || actor == nil {
		return models.HealthEvent{}, errors.New("team, event, and actor are required")
	}

	var updated models.HealthEvent
	err := db.Transaction(ctx, func(tx context.Context) error {
		locked, err := model.Query[models.HealthEvent]().
			WhereEq("team_id", team.ID).
			WhereEq("id", event.ID).
			LockForUpdate().
			First(tx)
		if err != nil {
			return err
		}

		oldStatus := locked.Status
		nextStatus := enums.HealthEventStatus(locked.Status)

		values := db.Values{}
		if input.Status.Present {
			candidate := enums.HealthEventStatus(input.Status.Value)
			if !candidate.Valid() {
				return &inventory.ValidationError{
					Field:   "status",
					Message: "The selected status is invalid.",
				}
			}
			nextStatus = candidate
			values["status"] = candidate.String()
		}

		completedOnProvided := input.CompletedOn.Present && input.CompletedOn.Value != nil && !input.CompletedOn.Value.IsZero()
		if input.CompletedOn.Present {
			values["completed_on"] = input.CompletedOn.Value
		}
		if nextStatus == enums.HealthEventStatusCompleted && !completedOnProvided && locked.CompletedOn == nil {
			today := date.Today(tx)
			values["completed_on"] = &today
		}

		if input.AffectedCount.Present {
			values["affected_count"] = input.AffectedCount.Value
		}
		if input.CostMinor.Present {
			values["cost_minor"] = input.CostMinor.Value
		}
		if input.OutcomeNotes.Present {
			values["outcome_notes"] = input.OutcomeNotes.Value
		}

		if len(values) > 0 {
			if err := model.Update(tx, &locked, values); err != nil {
				return err
			}
		}

		locked, err = model.Query[models.HealthEvent]().
			WhereEq("team_id", team.ID).
			WhereEq("id", event.ID).
			First(tx)
		if err != nil {
			return err
		}

		if nextStatus == enums.HealthEventStatusCompleted &&
			locked.InventoryItemID != nil &&
			input.InventoryQuantityUsed != nil &&
			input.InventoryQuantityUsed.Sign() > 0 {
			item, err := model.Query[models.InventoryItem]().
				WhereEq("team_id", team.ID).
				WhereEq("id", *locked.InventoryItemID).
				First(tx)
			if err != nil {
				if _, missing := errors.AsType[*db.NotFoundError](err); !missing {
					return err
				}
			} else {
				movementDate := date.Today(tx)
				if locked.CompletedOn != nil && !locked.CompletedOn.IsZero() {
					movementDate = *locked.CompletedOn
				}
				notes := "Health event: " + locked.Title
				farmID := locked.FarmID
				if _, err := inventory.RecordMovement(tx, team, &item, actor, inventory.RecordMovementInput{
					FarmID:            &farmID,
					ProductionCycleID: locked.ProductionCycleID,
					MovementType:      enums.InventoryMovementTypeUsage,
					Quantity:          *input.InventoryQuantityUsed,
					MovementDate:      &movementDate,
					Notes:             &notes,
				}); err != nil {
					return err
				}
			}
		}

		var completedOnStr *string
		if locked.CompletedOn != nil {
			s := locked.CompletedOn.String()
			completedOnStr = &s
		}

		subjectType, subjectID := audit.SubjectRef("health_event", locked.ID)
		if _, err := audit.Record(tx, audit.Input{
			TeamID:      &team.ID,
			ActorID:     &actor.ID,
			Action:      "health_event.updated",
			SubjectType: subjectType,
			SubjectID:   subjectID,
			OldValues:   map[string]any{"status": oldStatus},
			NewValues: map[string]any{
				"status":       locked.Status,
				"completed_on": completedOnStr,
			},
		}); err != nil {
			return err
		}

		updated = locked
		return nil
	})
	if err != nil {
		return models.HealthEvent{}, err
	}

	return updated, nil
}
