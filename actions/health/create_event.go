package health

import (
	"context"
	"errors"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/actions/audit"
	"app/actions/inventory"
	"app/enums"
	"app/models"
	"app/support"
)

// CreateEventInput holds the fields for scheduling or logging a health event.
type CreateEventInput struct {
	FarmID              int64
	ProductionCycleID   *int64
	ProductionUnitID    *int64
	InventoryItemID     *int64
	EventType           enums.HealthEventType
	Title               string
	ProductName         *string
	Dosage              *string
	AdministrationRoute *string
	ScheduledOn         date.Date
	CompletedOn         *date.Date
	WithdrawalDays      *int64
	Status              enums.HealthEventStatus
	AffectedCount       *int64
	CostMinor           int64
	Currency            string
	Notes               *string
}

// CreateEvent mirrors App\Actions\Health\CreateHealthEvent inside a transaction,
// logs health_event.created, and invokes OnHealthEventCreated after commit.
func CreateEvent(ctx context.Context, team *models.Team, actor *models.User, input CreateEventInput) (models.HealthEvent, error) {
	if team == nil || actor == nil {
		return models.HealthEvent{}, errors.New("team and actor are required")
	}
	if !input.EventType.Valid() {
		return models.HealthEvent{}, &inventory.ValidationError{
			Field:   "event_type",
			Message: "The selected event type is invalid.",
		}
	}

	status := input.Status
	if status == "" {
		status = enums.HealthEventStatusScheduled
	}
	if !status.Valid() {
		return models.HealthEvent{}, &inventory.ValidationError{
			Field:   "status",
			Message: "The selected status is invalid.",
		}
	}

	var event models.HealthEvent
	err := db.Transaction(ctx, func(tx context.Context) error {
		if input.FarmID <= 0 {
			return &inventory.ValidationError{Field: "farm_id", Message: "The selected farm is invalid."}
		}
		if ok, err := db.Table("farms").WhereEq("team_id", team.ID).WhereEq("id", input.FarmID).Exists(tx); err != nil {
			return err
		} else if !ok {
			return &inventory.ValidationError{Field: "farm_id", Message: "The selected farm is invalid."}
		}
		if input.ProductionCycleID != nil {
			if *input.ProductionCycleID <= 0 {
				return &inventory.ValidationError{Field: "production_cycle_id", Message: "The selected production cycle is invalid."}
			}
			if ok, err := db.Table("production_cycles").WhereEq("team_id", team.ID).WhereEq("farm_id", input.FarmID).WhereEq("id", *input.ProductionCycleID).Exists(tx); err != nil {
				return err
			} else if !ok {
				return &inventory.ValidationError{Field: "production_cycle_id", Message: "The selected production cycle is invalid."}
			}
		}
		if input.ProductionUnitID != nil {
			if *input.ProductionUnitID <= 0 {
				return &inventory.ValidationError{Field: "production_unit_id", Message: "The selected production unit is invalid."}
			}
			if ok, err := db.Table("production_units").WhereEq("team_id", team.ID).WhereEq("farm_id", input.FarmID).WhereEq("id", *input.ProductionUnitID).Exists(tx); err != nil {
				return err
			} else if !ok {
				return &inventory.ValidationError{Field: "production_unit_id", Message: "The selected production unit is invalid."}
			}
		}
		if input.InventoryItemID != nil {
			if *input.InventoryItemID <= 0 {
				return &inventory.ValidationError{Field: "inventory_item_id", Message: "The selected inventory item is invalid."}
			}
			if ok, err := db.Table("inventory_items").WhereEq("team_id", team.ID).WhereEq("id", *input.InventoryItemID).Exists(tx); err != nil {
				return err
			} else if !ok {
				return &inventory.ValidationError{Field: "inventory_item_id", Message: "The selected inventory item is invalid."}
			}
		}

		completedOn := input.CompletedOn
		if completedOn == nil && status == enums.HealthEventStatusCompleted {
			today := date.Today(tx)
			completedOn = &today
		}

		currency := input.Currency
		if currency == "" {
			var err error
			currency, err = resolveTeamCurrency(tx, team.ID)
			if err != nil {
				return err
			}
		} else {
			var err error
			currency, err = support.NormalizeCurrency(currency, "NGN")
			if err != nil {
				return err
			}
		}

		event = models.HealthEvent{
			TeamID:              team.ID,
			FarmID:              input.FarmID,
			ProductionCycleID:   input.ProductionCycleID,
			ProductionUnitID:    input.ProductionUnitID,
			InventoryItemID:     input.InventoryItemID,
			RecordedByID:        &actor.ID,
			EventType:           input.EventType.String(),
			Title:               input.Title,
			ProductName:         input.ProductName,
			Dosage:              input.Dosage,
			AdministrationRoute: input.AdministrationRoute,
			ScheduledOn:         input.ScheduledOn,
			CompletedOn:         completedOn,
			WithdrawalDays:      input.WithdrawalDays,
			Status:              status.String(),
			AffectedCount:       input.AffectedCount,
			CostMinor:           input.CostMinor,
			Currency:            currency,
			Notes:               input.Notes,
		}
		if err := model.Create(tx, &event); err != nil {
			return err
		}

		subjectType, subjectID := audit.SubjectRef("health_event", event.ID)
		_, err := audit.Record(tx, audit.Input{
			TeamID:      &team.ID,
			ActorID:     &actor.ID,
			Action:      "health_event.created",
			SubjectType: subjectType,
			SubjectID:   subjectID,
			NewValues: map[string]any{
				"farm_id":             event.FarmID,
				"production_cycle_id": event.ProductionCycleID,
				"event_type":          event.EventType,
				"title":               event.Title,
				"scheduled_on":        event.ScheduledOn.String(),
				"status":              event.Status,
			},
		})
		return err
	})
	if err != nil {
		return models.HealthEvent{}, err
	}

	if OnHealthEventCreated != nil {
		if err := OnHealthEventCreated(ctx, event.ID); err != nil {
			return event, err
		}
	}

	return event, nil
}
