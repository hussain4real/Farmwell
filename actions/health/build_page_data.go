package health

import (
	"cmp"
	"context"
	"slices"

	"go.laravel.com/model"

	"app/enums"
	"app/models"
	"app/policies"
	"app/support"
)

// BuildPageData mirrors App\Actions\Health\BuildHealthPageData.
func BuildPageData(ctx context.Context, team *models.Team, user *models.User) (map[string]any, error) {
	permissions, err := policies.UserTeamPermissions(ctx, user, team)
	if err != nil {
		return nil, err
	}

	currency, err := resolveTeamCurrency(ctx, team.ID)
	if err != nil {
		return nil, err
	}

	events, err := model.Query[models.HealthEvent]().
		With("farm", "production_cycle", "production_unit", "inventory_item", "recorded_by").
		WhereEq("team_id", team.ID).
		OrderByRaw("CASE WHEN status = ? THEN 0 ELSE 1 END", enums.HealthEventStatusScheduled.String()).
		OrderBy("scheduled_on").
		Limit(60).
		Get(ctx)
	if err != nil {
		return nil, err
	}

	eventPayloads := make([]map[string]any, 0, len(events))
	activeWithdrawalPayloads := make([]map[string]any, 0)
	var overdueCount, scheduledCount, completedCount int

	for _, event := range events {
		payload := EventPayload(ctx, event)
		eventPayloads = append(eventPayloads, payload)

		if IsUnderWithdrawal(ctx, event) {
			activeWithdrawalPayloads = append(activeWithdrawalPayloads, payload)
		}
		if IsOverdue(ctx, event) {
			overdueCount++
		}
		switch event.Status {
		case enums.HealthEventStatusScheduled.String():
			scheduledCount++
		case enums.HealthEventStatusCompleted.String():
			completedCount++
		}
	}

	farms, err := model.Query[models.Farm]().
		With("production_units", "production_cycles").
		WhereEq("team_id", team.ID).
		OrderBy("name").
		Get(ctx)
	if err != nil {
		return nil, err
	}

	farmPayloads := make([]map[string]any, 0, len(farms))
	for _, farm := range farms {
		unitPayloads := make([]map[string]any, 0, len(farm.ProductionUnits))
		for _, unit := range farm.ProductionUnits {
			unitPayloads = append(unitPayloads, map[string]any{
				"id":   unit.ID,
				"name": unit.Name,
			})
		}

		cycles := slices.Clone(farm.ProductionCycles)
		slices.SortFunc(cycles, func(a, b models.ProductionCycle) int {
			if c := b.CreatedAt.Compare(a.CreatedAt); c != 0 {
				return c
			}
			return cmp.Compare(b.ID, a.ID)
		})
		cyclePayloads := make([]map[string]any, 0, len(cycles))
		for _, cycle := range cycles {
			cyclePayloads = append(cyclePayloads, map[string]any{
				"id":   cycle.ID,
				"name": cycle.Name,
			})
		}

		farmPayloads = append(farmPayloads, map[string]any{
			"id":               farm.ID,
			"name":             farm.Name,
			"farmType":         farm.FarmType,
			"productionUnits":  unitPayloads,
			"productionCycles": cyclePayloads,
		})
	}

	items, err := model.Query[models.InventoryItem]().
		WhereEq("team_id", team.ID).
		WhereEq("is_active", true).
		OrderBy("name").
		Get(ctx)
	if err != nil {
		return nil, err
	}

	itemPayloads := make([]map[string]any, 0, len(items))
	for _, item := range items {
		itemPayloads = append(itemPayloads, map[string]any{
			"id":              item.ID,
			"name":            item.Name,
			"unit":            item.Unit,
			"currentQuantity": formatDecimal2(item.CurrentQuantity),
		})
	}

	return map[string]any{
		"permissions": permissions,
		"currency":    currency,
		"summary": map[string]any{
			"scheduled":         scheduledCount,
			"overdue":           overdueCount,
			"completed":         completedCount,
			"activeWithdrawals": len(activeWithdrawalPayloads),
		},
		"events":            eventPayloads,
		"activeWithdrawals": activeWithdrawalPayloads,
		"farms":             farmPayloads,
		"inventoryItems":    itemPayloads,
		"options": map[string]any{
			"eventTypes":    enums.HealthEventTypeOptions(),
			"eventStatuses": enums.HealthEventStatusOptions(),
			"presets":       support.HealthScheduleTemplateOptions(),
		},
	}, nil
}

// EventPayload formats a HealthEvent for Inertia responses.
func EventPayload(ctx context.Context, event models.HealthEvent) map[string]any {
	eventType := enums.HealthEventType(event.EventType)
	status := enums.HealthEventStatus(event.Status)

	var farmName string
	if event.Farm != nil {
		farmName = event.Farm.Name
	}
	var cycleName *string
	if event.ProductionCycle != nil {
		cycleName = &event.ProductionCycle.Name
	}
	var unitName *string
	if event.ProductionUnit != nil {
		unitName = &event.ProductionUnit.Name
	}
	var itemName *string
	if event.InventoryItem != nil {
		itemName = &event.InventoryItem.Name
	}
	var completedOn *string
	if event.CompletedOn != nil {
		s := event.CompletedOn.String()
		completedOn = &s
	}
	var withdrawalEndsOn *string
	if ends := WithdrawalEndsOn(event); ends != nil {
		s := ends.String()
		withdrawalEndsOn = &s
	}
	var aiAssessment any
	if event.AIAssessment != nil && len(event.AIAssessment.V) > 0 {
		aiAssessment = event.AIAssessment.V
	}

	return map[string]any{
		"id":                  event.ID,
		"farmId":              event.FarmID,
		"farmName":            farmName,
		"productionCycleId":   event.ProductionCycleID,
		"productionCycleName": cycleName,
		"productionUnitId":    event.ProductionUnitID,
		"productionUnitName":  unitName,
		"inventoryItemId":     event.InventoryItemID,
		"inventoryItemName":   itemName,
		"eventType":           eventType.String(),
		"eventTypeLabel":      eventType.Label(),
		"title":               event.Title,
		"productName":         event.ProductName,
		"dosage":              event.Dosage,
		"administrationRoute": event.AdministrationRoute,
		"scheduledOn":         event.ScheduledOn.String(),
		"completedOn":         completedOn,
		"withdrawalDays":      event.WithdrawalDays,
		"withdrawalEndsOn":    withdrawalEndsOn,
		"isUnderWithdrawal":   IsUnderWithdrawal(ctx, event),
		"isOverdue":           IsOverdue(ctx, event),
		"status":              status.String(),
		"statusLabel":         status.Label(),
		"affectedCount":       event.AffectedCount,
		"costMinor":           event.CostMinor,
		"cost":                support.ToDecimal(event.CostMinor),
		"currency":            event.Currency,
		"notes":               event.Notes,
		"outcomeNotes":        event.OutcomeNotes,
		"aiAssessment":        aiAssessment,
	}
}
