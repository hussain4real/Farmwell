package farmops

import (
	"context"

	medialibrary "github.com/spatie/laravel-medialibrary-go"
	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/model"

	"app/enums"
	"app/models"
	"app/policies"
	"app/support"
)

// BuildFarmDetailPageData builds the Inertia props for GET /{team}/farms/{farm}.
func BuildFarmDetailPageData(ctx context.Context, team models.Team, farm models.Farm, user models.User) (inertia.Props, error) {
	loaded := farm
	if err := model.Load(ctx, &loaded, "production_units", "production_cycles.production_units", "production_cycles.commodities"); err != nil {
		return nil, err
	}

	currency, err := ResolveTeamCurrency(ctx, team)
	if err != nil {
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

	cycles := make([]map[string]any, 0, len(loaded.ProductionCycles))
	for _, c := range loaded.ProductionCycles {
		telemetry, err := CalculateCycleTelemetry(ctx, c)
		if err != nil {
			return nil, err
		}
		cycleUnits := make([]map[string]any, 0, len(c.ProductionUnits))
		for _, u := range c.ProductionUnits {
			cycleUnits = append(cycleUnits, map[string]any{"id": u.ID, "name": u.Name})
		}
		cycleCommodities := make([]map[string]any, 0, len(c.Commodities))
		for _, cm := range c.Commodities {
			cycleCommodities = append(cycleCommodities, map[string]any{
				"id":   cm.ID,
				"name": cm.Name,
				"role": cm.Join.Role,
			})
		}
		var subLabel, stageLabel *string
		if c.EnterpriseSubtype != nil && *c.EnterpriseSubtype != "" {
			l := enums.EnterpriseSubtype(*c.EnterpriseSubtype).Label()
			subLabel = &l
		}
		if c.CurrentGrowthStage != nil && *c.CurrentGrowthStage != "" {
			l := enums.CropGrowthStage(*c.CurrentGrowthStage).Label()
			stageLabel = &l
		}
		cycles = append(cycles, map[string]any{
			"id":                      c.ID,
			"name":                    c.Name,
			"season":                  c.Season,
			"farmType":                c.FarmType,
			"farmTypeLabel":           enums.FarmType(c.FarmType).Label(),
			"enterpriseSubtype":       c.EnterpriseSubtype,
			"enterpriseSubtypeLabel":  subLabel,
			"breedOrVariety":          c.BreedOrVariety,
			"productionMethod":        c.ProductionMethod,
			"plannedStartOn":          c.PlannedStartOn.String(),
			"plannedEndOn":            datePtrString(c.PlannedEndOn),
			"actualStartOn":           datePtrString(c.ActualStartOn),
			"actualEndOn":             datePtrString(c.ActualEndOn),
			"expectedOutputQuantity":  decimalStringPtr(c.ExpectedOutputQuantity),
			"expectedOutputUnit":      c.ExpectedOutputUnit,
			"initialStockCount":       c.InitialStockCount,
			"currentStockCount":       c.CurrentStockCount,
			"initialAverageWeightG":   decimalStringPtr(c.InitialAverageWeightG),
			"targetWeightG":           decimalStringPtr(c.TargetWeightG),
			"currentGrowthStage":      c.CurrentGrowthStage,
			"currentGrowthStageLabel": stageLabel,
			"status":                  c.Status,
			"statusLabel":             enums.ProductionCycleStatus(c.Status).Label(),
			"planVersion":             c.PlanVersion,
			"planSummary":             c.PlanSummary,
			"productionUnits":         cycleUnits,
			"commodities":             cycleCommodities,
			"telemetry":               telemetry,
		})
	}

	recentLogs, err := model.Query[models.ProductionLog]().
		With("production_cycle", "production_unit", "recorded_by", "inventory_item").
		WhereEq("farm_id", loaded.ID).
		OrderByDesc("log_date").
		OrderByDesc("id").
		Limit(20).
		Get(ctx)
	if err != nil {
		return nil, err
	}
	logPayloads := make([]map[string]any, 0, len(recentLogs))
	for i := range recentLogs {
		logPayloads = append(logPayloads, ProductionLogPayload(ctx, recentLogs[i], team.Slug))
	}

	activities, err := model.Query[models.FarmActivity]().
		With("production_unit", "production_cycle", "commodity", "recorded_by").
		WhereEq("farm_id", loaded.ID).
		OrderByDesc("activity_date").
		OrderByDesc("id").
		Limit(10).
		Get(ctx)
	if err != nil {
		return nil, err
	}
	activityPayloads := make([]map[string]any, 0, len(activities))
	for _, a := range activities {
		var unitName, cycleName, recordedBy *string
		if a.ProductionUnit != nil {
			s := a.ProductionUnit.Name
			unitName = &s
		}
		if a.ProductionCycle != nil {
			s := a.ProductionCycle.Name
			cycleName = &s
		}
		if a.RecordedBy != nil {
			s := a.RecordedBy.Name
			recordedBy = &s
		}
		activityPayloads = append(activityPayloads, map[string]any{
			"id":           a.ID,
			"activityDate": a.ActivityDate.String(),
			"activityType": a.ActivityType,
			"description":  a.Description,
			"unitName":     unitName,
			"cycleName":    cycleName,
			"statusLabel":  enums.FarmActivityStatus(a.Status).Label(),
			"recordedBy":   recordedBy,
		})
	}

	openTasks, err := model.Query[models.FarmTask]().
		With("production_unit", "production_cycle").
		WhereEq("farm_id", loaded.ID).
		WhereNotIn("status", closedTaskStatuses).
		OrderBy("due_on").
		Limit(15).
		Get(ctx)
	if err != nil {
		return nil, err
	}
	taskPayloads := make([]map[string]any, 0, len(openTasks))
	for _, t := range openTasks {
		var unitName, cycleName *string
		if t.ProductionUnit != nil {
			s := t.ProductionUnit.Name
			unitName = &s
		}
		if t.ProductionCycle != nil {
			s := t.ProductionCycle.Name
			cycleName = &s
		}
		taskPayloads = append(taskPayloads, map[string]any{
			"id":          t.ID,
			"title":       t.Title,
			"dueOn":       t.DueOn.String(),
			"status":      t.Status,
			"statusLabel": enums.FarmTaskStatus(t.Status).Label(),
			"unitName":    unitName,
			"cycleName":   cycleName,
		})
	}

	healthEvents, err := model.Query[models.HealthEvent]().
		With("production_cycle", "production_unit", "inventory_item").
		WhereEq("farm_id", loaded.ID).
		OrderBy("scheduled_on").
		Limit(25).
		Get(ctx)
	if err != nil {
		return nil, err
	}
	healthPayloads := make([]map[string]any, 0, len(healthEvents))
	today := date.Today(ctx)
	for _, ev := range healthEvents {
		healthPayloads = append(healthPayloads, healthEventPayload(ev, today))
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
		if item.FarmID == nil || *item.FarmID == loaded.ID {
			inventoryPayloads = append(inventoryPayloads, inventoryItemPayload(item))
		}
	}

	commodities, err := model.Query[models.Commodity]().WhereEq("team_id", team.ID).OrderBy("name").Get(ctx)
	if err != nil {
		return nil, err
	}
	commodityPayloads := make([]map[string]any, 0, len(commodities))
	for _, c := range commodities {
		commodityPayloads = append(commodityPayloads, map[string]any{
			"id":              c.ID,
			"name":            c.Name,
			"farmType":        c.FarmType,
			"measurementUnit": c.MeasurementUnit,
		})
	}

	var financeSummary map[string]any
	if canViewFinance {
		expenses, err := model.Query[models.Expense]().
			WhereEq("farm_id", loaded.ID).
			WhereEq("currency", currency).
			WhereIn("status", enums.ExpenseStatusSpendableValues()).
			Get(ctx)
		if err != nil {
			return nil, err
		}
		var spentMinor int64
		for _, e := range expenses {
			spentMinor += e.AmountMinor
		}
		sales, err := model.Query[models.SaleRecord]().
			WhereEq("farm_id", loaded.ID).
			WhereEq("currency", currency).
			Get(ctx)
		if err != nil {
			return nil, err
		}
		var salesMinor int64
		for _, s := range sales {
			salesMinor += s.NetAmountMinor
		}
		harvestCount, err := model.Query[models.HarvestRecord]().WhereEq("farm_id", loaded.ID).Count(ctx)
		if err != nil {
			return nil, err
		}
		scheduledHealthCount, err := model.Query[models.HealthEvent]().
			WhereEq("farm_id", loaded.ID).
			WhereEq("status", enums.HealthEventStatusScheduled.String()).
			Count(ctx)
		if err != nil {
			return nil, err
		}
		financeSummary = map[string]any{
			"spent":                support.ToDecimal(spentMinor),
			"netSales":             support.ToDecimal(salesMinor),
			"netMargin":            support.ToDecimal(salesMinor - spentMinor),
			"harvestCount":         harvestCount,
			"scheduledHealthCount": scheduledHealthCount,
		}
	}

	units := make([]map[string]any, 0, len(loaded.ProductionUnits))
	for _, u := range loaded.ProductionUnits {
		units = append(units, map[string]any{
			"id":               u.ID,
			"name":             u.Name,
			"unitType":         u.UnitType,
			"unitTypeLabel":    enums.ProductionUnitType(u.UnitType).Label(),
			"size":             decimalStringPtr(u.Size),
			"sizeUnit":         u.SizeUnit,
			"capacity":         u.Capacity,
			"status":           u.Status,
			"waterSource":      u.WaterSource,
			"housingSystem":    u.HousingSystem,
			"suitabilityNotes": u.SuitabilityNotes,
		})
	}

	ft := enums.FarmType(loaded.FarmType)
	return inertia.Props{
		"permissions": perms,
		"currency":    currency,
		"farm": map[string]any{
			"id":                 loaded.ID,
			"name":               loaded.Name,
			"farmType":           loaded.FarmType,
			"farmTypeLabel":      ft.Label(),
			"domain":             enums.ProductionLogDomainFromFarmType(ft).String(),
			"location":           loaded.Location,
			"status":             loaded.Status,
			"registrationNumber": loaded.RegistrationNumber,
			"contactName":        loaded.ContactName,
			"contactPhone":       loaded.ContactPhone,
			"description":        loaded.Description,
			"productionUnits":    units,
		},
		"cycles":           cycles,
		"recentLogs":       logPayloads,
		"recentActivities": activityPayloads,
		"openTasks":        taskPayloads,
		"healthEvents":     healthPayloads,
		"inventoryItems":   inventoryPayloads,
		"commodities":      commodityPayloads,
		"financeSummary":   financeSummary,
		"options": map[string]any{
			"farmTypes":               enums.FarmTypeOptions(),
			"enterpriseSubtypes":      enums.EnterpriseSubtypeOptions(),
			"productionUnitTypes":     enums.ProductionUnitTypeOptions(),
			"productionCycleStatuses": enums.ProductionCycleStatusOptions(),
			"commodityRoles":          enums.CommodityRoleOptions(),
			"cropGrowthStages":        enums.CropGrowthStageOptions(),
			"pestPressures":           enums.PestPressureOptions(),
		},
	}, nil
}

// ProductionLogPayload builds the serialized payload for a production log including team-scoped media URLs.
func ProductionLogPayload(ctx context.Context, log models.ProductionLog, teamSlug string) map[string]any {
	evidence := []map[string]any{}
	if lib := medialibrary.From(ctx); lib != nil {
		if owner, err := medialibrary.OwnerOf(&log); err == nil {
			if items, err := lib.GetMedia(ctx, owner, models.ProductionLogEvidenceCollection); err == nil {
				for _, m := range items {
					evidence = append(evidence, LogMediaPayload(teamSlug, m))
				}
			}
		}
	}

	var cycleName, unitName, invName, recordedBy, growthLabel, pestLabel *string
	if log.ProductionCycle != nil {
		s := log.ProductionCycle.Name
		cycleName = &s
	}
	if log.ProductionUnit != nil {
		s := log.ProductionUnit.Name
		unitName = &s
	}
	if log.InventoryItem != nil {
		s := log.InventoryItem.Name
		invName = &s
	}
	if log.RecordedBy != nil {
		s := log.RecordedBy.Name
		recordedBy = &s
	}
	if log.GrowthStage != nil && *log.GrowthStage != "" {
		l := enums.CropGrowthStage(*log.GrowthStage).Label()
		growthLabel = &l
	}
	if log.PestPressure != nil && *log.PestPressure != "" {
		l := enums.PestPressure(*log.PestPressure).Label()
		pestLabel = &l
	}

	domain := enums.ProductionLogDomain(log.Domain)
	return map[string]any{
		"id":                   log.ID,
		"logDate":              log.LogDate.String(),
		"domain":               log.Domain,
		"domainLabel":          domain.Label(),
		"productionCycleId":    log.ProductionCycleID,
		"productionCycleName":  cycleName,
		"productionUnitId":     log.ProductionUnitID,
		"productionUnitName":   unitName,
		"mortalityCount":       log.MortalityCount,
		"cullCount":            log.CullCount,
		"gradedOutCount":       log.GradedOutCount,
		"feedUsedKg":           decimalStringPtr(log.FeedUsedKg),
		"feedType":             log.FeedType,
		"feedPelletSizeMm":     log.FeedPelletSizeMm,
		"waterUsedLiters":      decimalStringPtr(log.WaterUsedLiters),
		"averageWeightG":       decimalStringPtr(log.AverageWeightG),
		"sampleSize":           log.SampleSize,
		"eggsCollected":        log.EggsCollected,
		"eggsDamaged":          log.EggsDamaged,
		"waterPh":              decimalStringPtr(log.WaterPH),
		"waterTempC":           decimalStringPtr(log.WaterTempC),
		"dissolvedOxygenMgL":   decimalStringPtr(log.DissolvedOxygenMgL),
		"ammoniaMgL":           decimalStringPtr(log.AmmoniaMgL),
		"waterExchanged":       log.WaterExchanged,
		"growthStage":          log.GrowthStage,
		"growthStageLabel":     growthLabel,
		"rainfallMm":           decimalStringPtr(log.RainfallMm),
		"irrigationApplied":    log.IrrigationApplied,
		"pestPressure":         log.PestPressure,
		"pestPressureLabel":    pestLabel,
		"diseaseObserved":      log.DiseaseObserved,
		"inputAppliedName":     log.InputAppliedName,
		"inputAppliedQuantity": decimalStringPtr(log.InputAppliedQuantity),
		"inputAppliedUnit":     log.InputAppliedUnit,
		"inventoryItemName":    invName,
		"notes":                log.Notes,
		"recordedBy":           recordedBy,
		"evidence":             evidence,
	}
}

func healthEventPayload(ev models.HealthEvent, today date.Date) map[string]any {
	var withdrawalEnds *string
	underWithdrawal := false
	if ev.Status == enums.HealthEventStatusCompleted.String() && ev.CompletedOn != nil && ev.WithdrawalDays != nil && *ev.WithdrawalDays > 0 {
		ends := ev.CompletedOn.AddDays(int(*ev.WithdrawalDays))
		s := ends.String()
		withdrawalEnds = &s
		underWithdrawal = ends.After(today)
	}

	var cycleName, unitName, invName *string
	if ev.ProductionCycle != nil {
		s := ev.ProductionCycle.Name
		cycleName = &s
	}
	if ev.ProductionUnit != nil {
		s := ev.ProductionUnit.Name
		unitName = &s
	}
	if ev.InventoryItem != nil {
		s := ev.InventoryItem.Name
		invName = &s
	}

	return map[string]any{
		"id":                  ev.ID,
		"farmId":              ev.FarmID,
		"productionCycleId":   ev.ProductionCycleID,
		"productionCycleName": cycleName,
		"productionUnitId":    ev.ProductionUnitID,
		"productionUnitName":  unitName,
		"inventoryItemId":     ev.InventoryItemID,
		"inventoryItemName":   invName,
		"eventType":           ev.EventType,
		"eventTypeLabel":      enums.HealthEventType(ev.EventType).Label(),
		"title":               ev.Title,
		"productName":         ev.ProductName,
		"dosage":              ev.Dosage,
		"administrationRoute": ev.AdministrationRoute,
		"scheduledOn":         ev.ScheduledOn.String(),
		"completedOn":         datePtrString(ev.CompletedOn),
		"withdrawalDays":      ev.WithdrawalDays,
		"withdrawalEndsOn":    withdrawalEnds,
		"isUnderWithdrawal":   underWithdrawal,
		"status":              ev.Status,
		"statusLabel":         enums.HealthEventStatus(ev.Status).Label(),
		"affectedCount":       ev.AffectedCount,
		"costMinor":           ev.CostMinor,
		"cost":                support.ToDecimal(ev.CostMinor),
		"currency":            ev.Currency,
		"notes":               ev.Notes,
		"outcomeNotes":        ev.OutcomeNotes,
	}
}

func inventoryItemPayload(item models.InventoryItem) map[string]any {
	return map[string]any{
		"id":              item.ID,
		"farmId":          item.FarmID,
		"name":            item.Name,
		"category":        item.Category,
		"categoryLabel":   enums.InventoryCategory(item.Category).Label(),
		"sku":             item.SKU,
		"unit":            item.Unit,
		"unitWeightKg":    decimalStringPtr(item.UnitWeightKg),
		"currentQuantity": item.CurrentQuantity.String(),
		"reorderLevel":    item.ReorderLevel.String(),
		"isLowStock":      item.CurrentQuantity.Cmp(item.ReorderLevel) <= 0,
		"unitCostMinor":   item.UnitCostMinor,
		"unitCost":        support.ToDecimal(item.UnitCostMinor),
		"currency":        item.Currency,
		"supplierName":    item.SupplierName,
	}
}
