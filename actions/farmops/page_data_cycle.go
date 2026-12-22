package farmops

import (
	"context"

	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/model"

	"app/enums"
	"app/models"
	"app/policies"
	"app/support"
)

// BuildCycleDetailPageData builds the Inertia props for GET /{team}/farms/{farm}/production-cycles/{production_cycle}.
func BuildCycleDetailPageData(ctx context.Context, team models.Team, farm models.Farm, cycle models.ProductionCycle, user models.User) (inertia.Props, error) {
	loaded := cycle
	if err := model.Load(ctx, &loaded, "production_units", "commodities"); err != nil {
		return nil, err
	}

	canViewFinance, err := policies.HasTeamPermission(ctx, &user, &team, enums.TeamPermissionViewFinance)
	if err != nil {
		return nil, err
	}
	perms, err := policies.UserTeamPermissions(ctx, &user, &team)
	if err != nil {
		return nil, err
	}

	logs, err := model.Query[models.ProductionLog]().
		With("production_cycle", "production_unit", "recorded_by", "inventory_item").
		WhereEq("production_cycle_id", loaded.ID).
		OrderByDesc("log_date").
		OrderByDesc("id").
		Limit(40).
		Get(ctx)
	if err != nil {
		return nil, err
	}
	logPayloads := make([]map[string]any, 0, len(logs))
	for i := range logs {
		logPayloads = append(logPayloads, ProductionLogPayload(ctx, logs[i], team.Slug))
	}

	healthEvents, err := model.Query[models.HealthEvent]().
		With("farm", "production_cycle", "production_unit", "inventory_item").
		WhereEq("production_cycle_id", loaded.ID).
		OrderBy("scheduled_on").
		Get(ctx)
	if err != nil {
		return nil, err
	}
	today := date.Today(ctx)
	healthPayloads := make([]map[string]any, 0, len(healthEvents))
	activeWithdrawals := make([]map[string]any, 0)
	for _, ev := range healthEvents {
		p := healthEventPayload(ev, today)
		healthPayloads = append(healthPayloads, p)
		if under, _ := p["isUnderWithdrawal"].(bool); under {
			activeWithdrawals = append(activeWithdrawals, p)
		}
	}

	movements, err := model.Query[models.InventoryMovement]().
		With("inventory_item", "farm", "production_cycle", "recorded_by").
		WhereEq("production_cycle_id", loaded.ID).
		OrderByDesc("movement_date").
		OrderByDesc("id").
		Limit(30).
		Get(ctx)
	if err != nil {
		return nil, err
	}
	movementPayloads := make([]map[string]any, 0, len(movements))
	for _, m := range movements {
		var itemName, itemUnit, recordedBy *string
		if m.InventoryItem != nil {
			n := m.InventoryItem.Name
			u := m.InventoryItem.Unit
			itemName = &n
			itemUnit = &u
		}
		if m.RecordedBy != nil {
			n := m.RecordedBy.Name
			recordedBy = &n
		}
		movementPayloads = append(movementPayloads, map[string]any{
			"id":                m.ID,
			"inventoryItemId":   m.InventoryItemID,
			"inventoryItemName": itemName,
			"unit":              itemUnit,
			"movementType":      m.MovementType,
			"movementTypeLabel": enums.InventoryMovementType(m.MovementType).Label(),
			"quantity":          m.Quantity.String(),
			"totalCostMinor":    m.TotalCostMinor,
			"totalCost":         support.ToDecimal(m.TotalCostMinor),
			"currency":          m.Currency,
			"movementDate":      m.MovementDate.String(),
			"reference":         m.Reference,
			"notes":             m.Notes,
			"recordedBy":        recordedBy,
		})
	}

	planChanges, err := model.Query[models.ProductionPlanChange]().
		With("actor").
		WhereEq("production_cycle_id", loaded.ID).
		OrderByDesc("id").
		Limit(15).
		Get(ctx)
	if err != nil {
		return nil, err
	}
	planChangePayloads := make([]map[string]any, 0, len(planChanges))
	for _, pc := range planChanges {
		var actorName *string
		if pc.Actor != nil {
			n := pc.Actor.Name
			actorName = &n
		}
		planChangePayloads = append(planChangePayloads, map[string]any{
			"id":              pc.ID,
			"changeTypeLabel": enums.ProductionPlanChangeType(pc.ChangeType).Label(),
			"reason":          pc.Reason,
			"impact":          pc.Impact,
			"recordedBy":      actorName,
			"createdAt":       pc.CreatedAt.UTC().Format("2006-01-02"),
		})
	}

	farmUnits, err := model.Query[models.ProductionUnit]().WhereEq("farm_id", farm.ID).OrderBy("name").Get(ctx)
	if err != nil {
		return nil, err
	}
	farmUnitPayloads := make([]map[string]any, 0, len(farmUnits))
	for _, u := range farmUnits {
		farmUnitPayloads = append(farmUnitPayloads, map[string]any{
			"id":            u.ID,
			"name":          u.Name,
			"unitTypeLabel": enums.ProductionUnitType(u.UnitType).Label(),
		})
	}

	siblings, err := model.Query[models.ProductionCycle]().
		WhereEq("farm_id", farm.ID).
		WhereNe("id", loaded.ID).
		OrderByDesc("id").
		Get(ctx)
	if err != nil {
		return nil, err
	}
	siblingPayloads := make([]map[string]any, 0, len(siblings))
	for _, other := range siblings {
		siblingPayloads = append(siblingPayloads, map[string]any{
			"id":                other.ID,
			"name":              other.Name,
			"currentStockCount": other.CurrentStockCount,
		})
	}

	inventoryItems, err := model.Query[models.InventoryItem]().
		WhereEq("team_id", team.ID).
		WhereEq("is_active", true).
		OrderBy("name").
		Get(ctx)
	if err != nil {
		return nil, err
	}
	inventoryPayloads := make([]map[string]any, 0)
	for _, item := range inventoryItems {
		if item.FarmID == nil || *item.FarmID == farm.ID {
			inventoryPayloads = append(inventoryPayloads, inventoryItemPayload(item))
		}
	}

	telemetry, err := CalculateCycleTelemetry(ctx, loaded)
	if err != nil {
		return nil, err
	}
	var profitability *CycleProfitability
	if canViewFinance {
		p, err := BuildCycleProfitability(ctx, team, loaded)
		if err != nil {
			return nil, err
		}
		profitability = &p
	}
	calculators, err := BuildCycleCalculators(ctx, team, loaded, telemetry, profitability)
	if err != nil {
		return nil, err
	}

	whatsappText := FormatCycleSummaryWhatsApp(CycleSummaryExport{
		FarmName:      farm.Name,
		CycleName:     loaded.Name,
		FarmTypeLabel: enums.FarmType(loaded.FarmType).Label(),
		Domain:        telemetry.Domain,
		StatusLabel:   enums.ProductionCycleStatus(loaded.Status).Label(),
		Telemetry:     telemetry,
		Profitability: profitability,
	})

	cycleUnits := make([]map[string]any, 0, len(loaded.ProductionUnits))
	for _, u := range loaded.ProductionUnits {
		cycleUnits = append(cycleUnits, map[string]any{
			"id":            u.ID,
			"name":          u.Name,
			"unitTypeLabel": enums.ProductionUnitType(u.UnitType).Label(),
			"size":          decimalStringPtr(u.Size),
			"sizeUnit":      u.SizeUnit,
		})
	}
	cycleCommodities := make([]map[string]any, 0, len(loaded.Commodities))
	for _, cm := range loaded.Commodities {
		cycleCommodities = append(cycleCommodities, map[string]any{
			"id":              cm.ID,
			"name":            cm.Name,
			"measurementUnit": cm.MeasurementUnit,
		})
	}

	var subLabel, stageLabel *string
	if loaded.EnterpriseSubtype != nil && *loaded.EnterpriseSubtype != "" {
		l := enums.EnterpriseSubtype(*loaded.EnterpriseSubtype).Label()
		subLabel = &l
	}
	if loaded.CurrentGrowthStage != nil && *loaded.CurrentGrowthStage != "" {
		l := enums.CropGrowthStage(*loaded.CurrentGrowthStage).Label()
		stageLabel = &l
	}

	return inertia.Props{
		"permissions": perms,
		"farm": map[string]any{
			"id":            farm.ID,
			"name":          farm.Name,
			"farmType":      farm.FarmType,
			"farmTypeLabel": enums.FarmType(farm.FarmType).Label(),
			"units":         farmUnitPayloads,
		},
		"cycle": map[string]any{
			"id":                      loaded.ID,
			"name":                    loaded.Name,
			"season":                  loaded.Season,
			"farmType":                loaded.FarmType,
			"farmTypeLabel":           enums.FarmType(loaded.FarmType).Label(),
			"domain":                  enums.ProductionLogDomainFromFarmType(enums.FarmType(loaded.FarmType)).String(),
			"enterpriseSubtype":       loaded.EnterpriseSubtype,
			"enterpriseSubtypeLabel":  subLabel,
			"breedOrVariety":          loaded.BreedOrVariety,
			"productionMethod":        loaded.ProductionMethod,
			"plannedStartOn":          loaded.PlannedStartOn.String(),
			"plannedEndOn":            datePtrString(loaded.PlannedEndOn),
			"actualStartOn":           datePtrString(loaded.ActualStartOn),
			"actualEndOn":             datePtrString(loaded.ActualEndOn),
			"expectedOutputQuantity":  decimalStringPtr(loaded.ExpectedOutputQuantity),
			"expectedOutputUnit":      loaded.ExpectedOutputUnit,
			"initialStockCount":       loaded.InitialStockCount,
			"currentStockCount":       loaded.CurrentStockCount,
			"initialAverageWeightG":   decimalStringPtr(loaded.InitialAverageWeightG),
			"targetWeightG":           decimalStringPtr(loaded.TargetWeightG),
			"currentGrowthStage":      loaded.CurrentGrowthStage,
			"currentGrowthStageLabel": stageLabel,
			"status":                  loaded.Status,
			"statusLabel":             enums.ProductionCycleStatus(loaded.Status).Label(),
			"planVersion":             loaded.PlanVersion,
			"planSummary":             loaded.PlanSummary,
			"productionUnits":         cycleUnits,
			"commodities":             cycleCommodities,
		},
		"telemetry":           telemetry,
		"profitability":       profitability,
		"calculators":         calculators,
		"summaryWhatsappText": whatsappText,
		"logs":                logPayloads,
		"healthEvents":        healthPayloads,
		"activeWithdrawals":   activeWithdrawals,
		"inventoryMovements":  movementPayloads,
		"inventoryItems":      inventoryPayloads,
		"siblingCycles":       siblingPayloads,
		"planChanges":         planChangePayloads,
		"options": map[string]any{
			"cycleStatuses":       enums.ProductionCycleStatusOptions(),
			"enterpriseSubtypes":  enums.EnterpriseSubtypeOptions(),
			"cropGrowthStages":    enums.CropGrowthStageOptions(),
			"pestPressures":       enums.PestPressureOptions(),
			"healthEventTypes":    enums.HealthEventTypeOptions(),
			"healthEventStatuses": enums.HealthEventStatusOptions(),
			"healthPresets":       support.HealthScheduleTemplateOptions(),
			"paymentStatuses":     enums.SalePaymentStatusOptions(),
		},
	}, nil
}
