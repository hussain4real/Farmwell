package farmops

import (
	"context"
	"net/http"
	"strconv"
	"time"

	medialibrary "github.com/spatie/laravel-medialibrary-go"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/pagination"

	"app/enums"
	"app/models"
	"app/policies"
	"app/support"
)

var closedTaskStatuses = []string{
	enums.FarmTaskStatusCompleted.String(),
	enums.FarmTaskStatusCancelled.String(),
}

// BuildDashboardPageData builds the Inertia props for GET /{team}/dashboard.
func BuildDashboardPageData(ctx context.Context, team models.Team, user models.User) (inertia.Props, error) {
	canViewFinance, err := policies.HasTeamPermission(ctx, &user, &team, enums.TeamPermissionViewFinance)
	if err != nil {
		return nil, err
	}

	var financeSummary any
	var harvestSummary any
	if canViewFinance {
		financeSummary = inertia.Defer(func(dCtx context.Context) (map[string]any, error) {
			if DashboardFinanceSummaryHook != nil {
				return DashboardFinanceSummaryHook(dCtx, team)
			}
			return fallbackFinanceSummary(dCtx, team)
		}, "dashboard-finance")
		harvestSummary = inertia.Defer(func(dCtx context.Context) (map[string]any, error) {
			if DashboardHarvestSummaryHook != nil {
				return DashboardHarvestSummaryHook(dCtx, team)
			}
			return fallbackHarvestSummary(dCtx, team)
		}, "dashboard-finance")
	}

	perms, err := policies.UserTeamPermissions(ctx, &user, &team)
	if err != nil {
		return nil, err
	}
	stats, err := dashboardStats(ctx, team.ID)
	if err != nil {
		return nil, err
	}
	highlights, err := dashboardFarmHighlights(ctx, team.ID)
	if err != nil {
		return nil, err
	}

	return inertia.Props{
		"permissions":    perms,
		"stats":          stats,
		"farmHighlights": highlights,
		"alerts": inertia.Defer(func(dCtx context.Context) (map[string]any, error) {
			return dashboardAlerts(dCtx, team)
		}, "dashboard-operations"),
		"quickLogInventory": inertia.Defer(func(dCtx context.Context) ([]map[string]any, error) {
			items, err := loadActiveInventory(dCtx, team.ID)
			if err != nil {
				return nil, err
			}
			out := make([]map[string]any, 0, len(items))
			for _, item := range items {
				out = append(out, map[string]any{
					"id":              item.ID,
					"farmId":          item.FarmID,
					"name":            item.Name,
					"category":        item.Category,
					"unit":            item.Unit,
					"currentQuantity": item.CurrentQuantity.String(),
				})
			}
			return out, nil
		}, "dashboard-operations"),
		"quickLogOptions": map[string]any{
			"cropGrowthStages": enums.CropGrowthStageOptions(),
			"pestPressures":    enums.PestPressureOptions(),
		},
		"latestActivities": inertia.Optional(func(oCtx context.Context) ([]map[string]any, error) {
			return loadLatestActivityPayloads(oCtx, team, 4)
		}),
		"upcomingTasks": inertia.Optional(func(oCtx context.Context) ([]map[string]any, error) {
			return loadUpcomingTaskPayloads(oCtx, team.ID, 5)
		}),
		"financeSummary": financeSummary,
		"harvestSummary": harvestSummary,
	}, nil
}

// BuildFarmOperationsPageData builds the Inertia props for GET /{team}/farms.
func BuildFarmOperationsPageData(ctx context.Context, team models.Team, user models.User) (inertia.Props, error) {
	perms, err := policies.UserTeamPermissions(ctx, &user, &team)
	if err != nil {
		return nil, err
	}
	farms, err := loadFarmsWithUnitsAndCycles(ctx, team.ID)
	if err != nil {
		return nil, err
	}
	commodities, err := model.Query[models.Commodity]().WhereEq("team_id", team.ID).OrderBy("name").Get(ctx)
	if err != nil {
		return nil, err
	}
	agreements, err := model.Query[models.InvestorAgreement]().
		With("investor").
		WhereEq("team_id", team.ID).
		WhereIn("status", []string{
			enums.InvestorAgreementStatusDraft.String(),
			enums.InvestorAgreementStatusActive.String(),
		}).
		OrderByDesc("id").
		Get(ctx)
	if err != nil {
		return nil, err
	}
	planChanges, err := model.Query[models.ProductionPlanChange]().
		With("production_cycle.farm", "actor", "investor_agreement").
		WhereEq("team_id", team.ID).
		OrderByDesc("id").
		Limit(5).
		Get(ctx)
	if err != nil {
		return nil, err
	}

	activitiesCount, err := model.Query[models.FarmActivity]().WhereEq("team_id", team.ID).Count(ctx)
	if err != nil {
		return nil, err
	}
	openTasksCount, err := model.Query[models.FarmTask]().WhereEq("team_id", team.ID).WhereNotIn("status", closedTaskStatuses).Count(ctx)
	if err != nil {
		return nil, err
	}
	pendingIntakesCount, err := model.Query[models.WhatsappIntake]().WhereEq("team_id", team.ID).WhereEq("review_status", enums.WhatsappIntakeStatusPending.String()).Count(ctx)
	if err != nil {
		return nil, err
	}

	totalUnits := 0
	totalCycles := 0
	farmPayloads := make([]map[string]any, 0, len(farms))
	for _, f := range farms {
		totalUnits += len(f.ProductionUnits)
		totalCycles += len(f.ProductionCycles)
		farmPayloads = append(farmPayloads, farmPayload(f))
	}

	commodityPayloads := make([]map[string]any, 0, len(commodities))
	for _, c := range commodities {
		commodityPayloads = append(commodityPayloads, commodityPayload(c))
	}

	agreementPayloads := make([]map[string]any, 0, len(agreements))
	for _, a := range agreements {
		investorName := ""
		if a.Investor != nil {
			investorName = a.Investor.Name
		}
		agreementPayloads = append(agreementPayloads, map[string]any{
			"id":                a.ID,
			"title":             a.Title,
			"investorName":      investorName,
			"farmId":            a.FarmID,
			"productionCycleId": a.ProductionCycleID,
		})
	}

	planChangePayloads := make([]map[string]any, 0, len(planChanges))
	for _, pc := range planChanges {
		cycleName := ""
		farmName := ""
		if pc.ProductionCycle != nil {
			cycleName = pc.ProductionCycle.Name
			if pc.ProductionCycle.Farm != nil {
				farmName = pc.ProductionCycle.Farm.Name
			}
		}
		var agrTitle *string
		if pc.InvestorAgreement != nil {
			t := pc.InvestorAgreement.Title
			agrTitle = &t
		}
		var actorName *string
		if pc.Actor != nil {
			n := pc.Actor.Name
			actorName = &n
		}
		planChangePayloads = append(planChangePayloads, map[string]any{
			"id":                            pc.ID,
			"cycleId":                       pc.ProductionCycleID,
			"cycleName":                     cycleName,
			"farmName":                      farmName,
			"changeType":                    pc.ChangeType,
			"changeTypeLabel":               enums.ProductionPlanChangeType(pc.ChangeType).Label(),
			"reason":                        pc.Reason,
			"impact":                        pc.Impact,
			"investorAgreementId":           pc.InvestorAgreementID,
			"investorAgreementTitle":        agrTitle,
			"investorVisibilityStatus":      pc.InvestorVisibilityStatus,
			"investorVisibilityStatusLabel": enums.InvestorVisibilityStatus(pc.InvestorVisibilityStatus).Label(),
			"recordedBy":                    actorName,
			"createdAt":                     pc.CreatedAt.UTC().Format(time.RFC3339),
		})
	}

	return inertia.Props{
		"permissions": perms,
		"stats": map[string]int{
			"farms":            len(farms),
			"productionUnits":  totalUnits,
			"productionCycles": totalCycles,
			"commodities":      len(commodities),
			"activities":       activitiesCount,
			"openTasks":        openTasksCount,
			"pendingIntakes":   pendingIntakesCount,
		},
		"farms":              farmPayloads,
		"commodities":        commodityPayloads,
		"investorAgreements": agreementPayloads,
		"latestPlanChanges":  planChangePayloads,
		"options": map[string]any{
			"farmTypes":                  enums.FarmTypeOptions(),
			"enterpriseSubtypes":         enums.EnterpriseSubtypeOptions(),
			"cropGrowthStages":           enums.CropGrowthStageOptions(),
			"productionUnitTypes":        enums.ProductionUnitTypeOptions(),
			"productionCycleStatuses":    enums.ProductionCycleStatusOptions(),
			"commodityRoles":             enums.CommodityRoleOptions(),
			"planChangeTypes":            enums.ProductionPlanChangeTypeOptions(),
			"investorVisibilityStatuses": enums.InvestorVisibilityStatusOptions(),
		},
	}, nil
}

// BuildFieldDiaryPageData builds the Inertia props for GET /{team}/field-diary.
func BuildFieldDiaryPageData(ctx context.Context, team models.Team, user models.User) (inertia.Props, error) {
	perms, err := policies.UserTeamPermissions(ctx, &user, &team)
	if err != nil {
		return nil, err
	}
	currency, err := ResolveTeamCurrency(ctx, team)
	if err != nil {
		return nil, err
	}
	farmFilters, err := loadFarmFilterOptions(ctx, team.ID)
	if err != nil {
		return nil, err
	}
	latestActivities, err := loadLatestActivityPayloads(ctx, team, 12)
	if err != nil {
		return nil, err
	}

	return inertia.Props{
		"currency":    currency,
		"permissions": perms,
		"farmFilters": farmFilters,
		"farms": inertia.Defer(func(dCtx context.Context) ([]map[string]any, error) {
			farms, err := model.Query[models.Farm]().
				With("production_units", "production_cycles").
				WhereEq("team_id", team.ID).
				OrderBy("name").
				Get(dCtx)
			if err != nil {
				return nil, err
			}
			out := make([]map[string]any, 0, len(farms))
			for _, f := range farms {
				units := make([]map[string]any, 0, len(f.ProductionUnits))
				for _, u := range f.ProductionUnits {
					units = append(units, map[string]any{"id": u.ID, "name": u.Name})
				}
				cycles := make([]map[string]any, 0, len(f.ProductionCycles))
				for _, c := range f.ProductionCycles {
					cycles = append(cycles, map[string]any{"id": c.ID, "name": c.Name})
				}
				out = append(out, map[string]any{
					"id":               f.ID,
					"name":             f.Name,
					"productionUnits":  units,
					"productionCycles": cycles,
				})
			}
			return out, nil
		}, "field-diary-form"),
		"commodities": inertia.Defer(func(dCtx context.Context) ([]map[string]any, error) {
			commodities, err := model.Query[models.Commodity]().
				WhereEq("team_id", team.ID).
				OrderBy("name").
				Get(dCtx)
			if err != nil {
				return nil, err
			}
			out := make([]map[string]any, 0, len(commodities))
			for _, c := range commodities {
				out = append(out, map[string]any{"id": c.ID, "name": c.Name})
			}
			return out, nil
		}, "field-diary-form"),
		"latestActivities": latestActivities,
		"options": map[string]any{
			"activityStatuses": enums.FarmActivityStatusOptions(),
			"evidenceVisibilities": []map[string]string{
				{"value": "private", "label": "Private"},
				{"value": "investor_visible", "label": "Investor visible"},
			},
		},
	}, nil
}

// BuildTaskCalendarPageData builds the Inertia props for GET /{team}/farm-tasks.
func BuildTaskCalendarPageData(ctx context.Context, team models.Team, user models.User, req *http.Request) (inertia.Props, error) {
	perms, err := policies.UserTeamPermissions(ctx, &user, &team)
	if err != nil {
		return nil, err
	}

	q := req.URL.Query()
	linkedTaskID, _ := strconv.ParseInt(q.Get("task"), 10, 64)
	farmID, _ := strconv.ParseInt(q.Get("farm"), 10, 64)
	if farmID < 0 {
		farmID = 0
	}

	rawStatus := q.Get("status")
	parsedStatus := enums.FarmTaskStatus(rawStatus)
	var statusFilter *enums.FarmTaskStatus
	filter := "open"
	if parsedStatus.Valid() {
		statusFilter = &parsedStatus
		filter = parsedStatus.String()
	} else if rawStatus == "overdue" {
		filter = "overdue"
	}

	pageNum := 1
	if p, err := strconv.Atoi(q.Get("page")); err == nil && p > 0 {
		pageNum = p
	}

	today := date.Today(ctx)
	todayStr := today.String()

	farms, err := loadFarmsWithUnitsAndCycles(ctx, team.ID)
	if err != nil {
		return nil, err
	}
	farmPayloads := make([]map[string]any, 0, len(farms))
	for _, f := range farms {
		farmPayloads = append(farmPayloads, farmPayload(f))
	}

	taskQuery := model.Query[models.FarmTask]().
		With("farm", "production_unit", "production_cycle", "assigned_to").
		WhereEq("team_id", team.ID)

	if statusFilter != nil {
		taskQuery = taskQuery.WhereEq("status", statusFilter.String())
	} else {
		taskQuery = taskQuery.WhereNotIn("status", closedTaskStatuses)
	}
	if farmID > 0 {
		taskQuery = taskQuery.WhereEq("farm_id", farmID)
	}
	if filter == "overdue" {
		taskQuery = taskQuery.WhereDate("due_on", "<", todayStr)
	}
	if statusFilter != nil && *statusFilter == enums.FarmTaskStatusCompleted {
		taskQuery = taskQuery.OrderByDesc("completed_at")
	} else {
		taskQuery = taskQuery.OrderBy("due_on")
	}
	taskQuery = taskQuery.OrderByDesc("id")

	paginator, err := taskQuery.Paginate(ctx, pagination.Page{Number: pageNum, Size: 25})
	if err != nil {
		return nil, err
	}
	items := paginator.Items()
	if linkedTaskID > 0 && farmID == 0 && filter == "open" {
		found := false
		for _, t := range items {
			if t.ID == linkedTaskID {
				found = true
				break
			}
		}
		if !found {
			linked, err := model.Query[models.FarmTask]().
				With("farm", "production_unit", "production_cycle", "assigned_to").
				WhereEq("team_id", team.ID).
				WhereEq("id", linkedTaskID).
				First(ctx)
			if err == nil {
				items = append([]models.FarmTask{linked}, items...)
			}
		}
	}

	taskPayloads := make([]map[string]any, 0, len(items))
	for _, t := range items {
		taskPayloads = append(taskPayloads, taskPayload(t))
	}

	allOpen, err := model.Query[models.FarmTask]().
		WhereEq("team_id", team.ID).
		WhereNotIn("status", closedTaskStatuses).
		Get(ctx)
	if err != nil {
		return nil, err
	}
	overdueCount := 0
	delayedCount := 0
	for _, t := range allOpen {
		if t.DueOn.Before(today) {
			overdueCount++
		}
		if t.Status == enums.FarmTaskStatusDelayed.String() {
			delayedCount++
		}
	}

	assignees := []map[string]any{}
	canManageField, err := policies.HasTeamPermission(ctx, &user, &team, enums.TeamPermissionManageFieldWork)
	if err == nil && !canManageField {
		canManageField, err = policies.HasTeamPermission(ctx, &user, &team, enums.TeamPermissionManageFarmOperations)
	}
	if err != nil {
		return nil, err
	}
	if canManageField {
		memberships, err := model.Query[models.Membership]().
			With("user").
			WhereEq("team_id", team.ID).
			Get(ctx)
		if err != nil {
			return nil, err
		}
		for _, m := range memberships {
			if m.User == nil {
				continue
			}
			role := enums.TeamRole(m.Role)
			if role.HasPermission(enums.TeamPermissionViewFarmOperations) || role.HasPermission(enums.TeamPermissionManageFieldWork) {
				assignees = append(assignees, map[string]any{
					"id":   m.User.ID,
					"name": m.User.Name,
				})
			}
		}
	}

	return inertia.Props{
		"permissions": perms,
		"farms":       farmPayloads,
		"upcomingTasks": inertia.Optional(func(oCtx context.Context) ([]map[string]any, error) {
			return loadUpcomingTaskPayloads(oCtx, team.ID, 10)
		}),
		"tasks": map[string]any{
			"data":         taskPayloads,
			"current_page": paginator.CurrentPage(),
			"per_page":     paginator.PerPage(),
			"total":        paginator.Total(),
		},
		"filters": map[string]any{
			"farm":   farmID,
			"status": filter,
		},
		"taskCounts": map[string]int{
			"open":    len(allOpen),
			"overdue": overdueCount,
			"delayed": delayedCount,
		},
		"today":     todayStr,
		"assignees": assignees,
		"options": map[string]any{
			"taskStatuses": enums.FarmTaskStatusOptions(),
		},
	}, nil
}

// BuildWhatsappIntakePageData builds the Inertia props for GET /{team}/whatsapp-intakes.
func BuildWhatsappIntakePageData(ctx context.Context, team models.Team, user models.User) (inertia.Props, error) {
	perms, err := policies.UserTeamPermissions(ctx, &user, &team)
	if err != nil {
		return nil, err
	}
	farms, err := loadFarmsWithUnitsAndCycles(ctx, team.ID)
	if err != nil {
		return nil, err
	}
	farmPayloads := make([]map[string]any, 0, len(farms))
	for _, f := range farms {
		farmPayloads = append(farmPayloads, farmPayload(f))
	}

	commodities, err := model.Query[models.Commodity]().WhereEq("team_id", team.ID).OrderBy("name").Get(ctx)
	if err != nil {
		return nil, err
	}
	commodityPayloads := make([]map[string]any, 0, len(commodities))
	for _, c := range commodities {
		commodityPayloads = append(commodityPayloads, commodityPayload(c))
	}

	intakes, err := model.Query[models.WhatsappIntake]().
		With("farm", "production_unit", "production_cycle", "commodity", "imported_by").
		WhereEq("team_id", team.ID).
		WhereEq("review_status", enums.WhatsappIntakeStatusPending.String()).
		OrderByDesc("id").
		Limit(20).
		Get(ctx)
	if err != nil {
		return nil, err
	}

	lib := medialibrary.From(ctx)
	intakePayloads := make([]map[string]any, 0, len(intakes))
	for i := range intakes {
		intake := intakes[i]
		evidence := []map[string]any{}
		if lib != nil {
			if owner, err := medialibrary.OwnerOf(&intake); err == nil {
				if items, err := lib.GetMedia(ctx, owner, models.WhatsappIntakeEvidenceCollection); err == nil {
					for _, m := range items {
						evidence = append(evidence, MediaPayload(team.Slug, m))
					}
				}
			}
		}
		var farmName *string
		if intake.Farm != nil {
			n := intake.Farm.Name
			farmName = &n
		}
		var importedBy *string
		if intake.ImportedBy != nil {
			n := intake.ImportedBy.Name
			importedBy = &n
		}
		var aiTriage any
		if intake.AiTriage != nil {
			aiTriage = intake.AiTriage.V
		}
		intakePayloads = append(intakePayloads, map[string]any{
			"id":                            intake.ID,
			"farmId":                        intake.FarmID,
			"farmName":                      farmName,
			"productionUnitId":              intake.ProductionUnitID,
			"productionCycleId":             intake.ProductionCycleID,
			"commodityId":                   intake.CommodityID,
			"sourceMessage":                 intake.SourceMessage,
			"sourceSender":                  intake.SourceSender,
			"sourceDate":                    datePtrString(intake.SourceDate),
			"normalizedActivityDate":        datePtrString(intake.NormalizedActivityDate),
			"normalizedActivityType":        intake.NormalizedActivityType,
			"normalizedDescription":         intake.NormalizedDescription,
			"normalizedCost":                decimalStringPtr(intake.NormalizedCost),
			"normalizedNextActivity":        intake.NormalizedNextActivity,
			"normalizedInvestorSafeSummary": intake.NormalizedInvestorSafeSummary,
			"reviewStatus":                  intake.ReviewStatus,
			"reviewStatusLabel":             enums.WhatsappIntakeStatus(intake.ReviewStatus).Label(),
			"aiTriage":                      aiTriage,
			"importedBy":                    importedBy,
			"evidence":                      evidence,
		})
	}

	return inertia.Props{
		"permissions":    perms,
		"farms":          farmPayloads,
		"commodities":    commodityPayloads,
		"pendingIntakes": intakePayloads,
		"options": map[string]any{
			"whatsappIntakeStatuses": enums.WhatsappIntakeStatusOptions(),
		},
	}, nil
}

func dashboardStats(ctx context.Context, teamID int64) (map[string]int, error) {
	farms, err := db.Table("farms").Where("team_id", "=", teamID).Count(ctx)
	if err != nil {
		return nil, err
	}
	units, err := db.Table("production_units").Where("team_id", "=", teamID).Count(ctx)
	if err != nil {
		return nil, err
	}
	cycles, err := db.Table("production_cycles").Where("team_id", "=", teamID).Count(ctx)
	if err != nil {
		return nil, err
	}
	commodities, err := db.Table("commodities").Where("team_id", "=", teamID).Count(ctx)
	if err != nil {
		return nil, err
	}
	activities, err := db.Table("farm_activities").Where("team_id", "=", teamID).Count(ctx)
	if err != nil {
		return nil, err
	}
	openTasks, err := model.Query[models.FarmTask]().WhereEq("team_id", teamID).WhereNotIn("status", closedTaskStatuses).Count(ctx)
	if err != nil {
		return nil, err
	}
	pendingIntakes, err := model.Query[models.WhatsappIntake]().WhereEq("team_id", teamID).WhereEq("review_status", enums.WhatsappIntakeStatusPending.String()).Count(ctx)
	if err != nil {
		return nil, err
	}

	return map[string]int{
		"farms":            farms,
		"productionUnits":  units,
		"productionCycles": cycles,
		"commodities":      commodities,
		"activities":       activities,
		"openTasks":        openTasks,
		"pendingIntakes":   pendingIntakes,
	}, nil
}

func dashboardFarmHighlights(ctx context.Context, teamID int64) ([]map[string]any, error) {
	farms, err := model.Query[models.Farm]().
		With("production_units", "production_cycles").
		WhereEq("team_id", teamID).
		OrderBy("name").
		Limit(6).
		Get(ctx)
	if err != nil {
		return nil, err
	}

	out := make([]map[string]any, 0, len(farms))
	for _, f := range farms {
		units := make([]map[string]any, 0, len(f.ProductionUnits))
		for _, u := range f.ProductionUnits {
			units = append(units, map[string]any{"id": u.ID, "name": u.Name})
		}

		activeCycles := make([]map[string]any, 0)
		var liveStock int64
		for _, c := range f.ProductionCycles {
			if c.Status != enums.ProductionCycleStatusActive.String() && c.Status != enums.ProductionCycleStatusPlanned.String() {
				continue
			}
			if c.CurrentStockCount != nil {
				liveStock += *c.CurrentStockCount
			}
			var stageLabel *string
			if c.CurrentGrowthStage != nil && *c.CurrentGrowthStage != "" {
				l := enums.CropGrowthStage(*c.CurrentGrowthStage).Label()
				stageLabel = &l
			}
			activeCycles = append(activeCycles, map[string]any{
				"id":                      c.ID,
				"name":                    c.Name,
				"status":                  c.Status,
				"statusLabel":             enums.ProductionCycleStatus(c.Status).Label(),
				"currentStockCount":       c.CurrentStockCount,
				"currentGrowthStage":      c.CurrentGrowthStage,
				"currentGrowthStageLabel": stageLabel,
			})
		}

		ft := enums.FarmType(f.FarmType)
		out = append(out, map[string]any{
			"id":                    f.ID,
			"name":                  f.Name,
			"farmType":              f.FarmType,
			"farmTypeLabel":         ft.Label(),
			"domain":                enums.ProductionLogDomainFromFarmType(ft).String(),
			"location":              f.Location,
			"status":                f.Status,
			"productionUnitsCount":  len(f.ProductionUnits),
			"productionCyclesCount": len(f.ProductionCycles),
			"liveStockTotal":        liveStock,
			"productionUnits":       units,
			"activeCycles":          activeCycles,
		})
	}
	return out, nil
}

func dashboardAlerts(ctx context.Context, team models.Team) (map[string]any, error) {
	items, err := loadActiveInventory(ctx, team.ID)
	if err != nil {
		return nil, err
	}
	lowStock := make([]map[string]any, 0)
	lowStockCount := 0
	for _, item := range items {
		if item.CurrentQuantity.Cmp(item.ReorderLevel) <= 0 {
			lowStockCount++
			if len(lowStock) < 4 {
				lowStock = append(lowStock, map[string]any{
					"id":              item.ID,
					"name":            item.Name,
					"currentQuantity": item.CurrentQuantity.String(),
					"unit":            item.Unit,
				})
			}
		}
	}

	horizon := date.Today(ctx).AddDays(7).String()
	dueHealthCount, err := model.Query[models.HealthEvent]().
		WhereEq("team_id", team.ID).
		WhereEq("status", enums.HealthEventStatusScheduled.String()).
		WhereDate("scheduled_on", "<=", horizon).
		Count(ctx)
	if err != nil {
		return nil, err
	}

	reminders, err := BuildDailyOperationalReminders(ctx, team)
	if err != nil {
		return nil, err
	}

	var digestText *string
	if reminders.HasAlerts {
		txt := reminders.WhatsappText
		digestText = &txt
	}

	return map[string]any{
		"overdueTasks":           reminders.OverdueTasksCount,
		"lowStockCount":          lowStockCount,
		"lowStockNames":          lowStock,
		"upcomingHealthCount":    min(dueHealthCount, 6),
		"activeWithdrawals":      len(reminders.ActiveWithdrawals),
		"waterQualityAlertCount": len(reminders.WaterQualityAlerts),
		"whatsappDigestText":     digestText,
	}, nil
}

func loadActiveInventory(ctx context.Context, teamID int64) ([]models.InventoryItem, error) {
	return model.Query[models.InventoryItem]().
		WhereEq("team_id", teamID).
		WhereEq("is_active", true).
		OrderBy("name").
		Get(ctx)
}

func loadFarmsWithUnitsAndCycles(ctx context.Context, teamID int64) ([]models.Farm, error) {
	return model.Query[models.Farm]().
		With("production_units", "production_cycles.production_units", "production_cycles.commodities").
		WhereEq("team_id", teamID).
		OrderBy("name").
		Get(ctx)
}

func loadFarmFilterOptions(ctx context.Context, teamID int64) ([]map[string]any, error) {
	farms, err := model.Query[models.Farm]().WhereEq("team_id", teamID).OrderBy("name").Get(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(farms))
	for _, f := range farms {
		out = append(out, map[string]any{"id": f.ID, "name": f.Name})
	}
	return out, nil
}

func loadLatestActivityPayloads(ctx context.Context, team models.Team, limit int) ([]map[string]any, error) {
	activities, err := model.Query[models.FarmActivity]().
		With("farm", "production_unit", "production_cycle", "commodity", "recorded_by").
		WhereEq("team_id", team.ID).
		OrderByDesc("activity_date").
		OrderByDesc("id").
		Limit(limit).
		Get(ctx)
	if err != nil {
		return nil, err
	}

	lib := medialibrary.From(ctx)
	out := make([]map[string]any, 0, len(activities))
	for i := range activities {
		a := activities[i]
		evidence := []map[string]any{}
		if lib != nil {
			if owner, err := medialibrary.OwnerOf(&a); err == nil {
				if items, err := lib.GetMedia(ctx, owner, models.FarmActivityEvidenceCollection); err == nil {
					for _, m := range items {
						evidence = append(evidence, MediaPayload(team.Slug, m))
					}
				}
			}
		}
		var farmName, unitName, cycleName, commodityName, recordedBy *string
		if a.Farm != nil {
			s := a.Farm.Name
			farmName = &s
		}
		if a.ProductionUnit != nil {
			s := a.ProductionUnit.Name
			unitName = &s
		}
		if a.ProductionCycle != nil {
			s := a.ProductionCycle.Name
			cycleName = &s
		}
		if a.Commodity != nil {
			s := a.Commodity.Name
			commodityName = &s
		}
		if a.RecordedBy != nil {
			s := a.RecordedBy.Name
			recordedBy = &s
		}
		out = append(out, map[string]any{
			"id":                  a.ID,
			"farmId":              a.FarmID,
			"farmName":            farmName,
			"productionUnitId":    a.ProductionUnitID,
			"productionUnitName":  unitName,
			"productionCycleId":   a.ProductionCycleID,
			"productionCycleName": cycleName,
			"commodityId":         a.CommodityID,
			"commodityName":       commodityName,
			"activityDate":        a.ActivityDate.String(),
			"activityType":        a.ActivityType,
			"description":         a.Description,
			"inputsUsed":          a.InputsUsed,
			"labourUsed":          a.LabourUsed,
			"cost":                decimalStringPtr(a.Cost),
			"remarks":             a.Remarks,
			"nextActivity":        a.NextActivity,
			"status":              a.Status,
			"statusLabel":         enums.FarmActivityStatus(a.Status).Label(),
			"investorSafeSummary": a.InvestorSafeSummary,
			"recordedBy":          recordedBy,
			"evidence":            evidence,
		})
	}
	return out, nil
}

func loadUpcomingTaskPayloads(ctx context.Context, teamID int64, limit int) ([]map[string]any, error) {
	tasks, err := model.Query[models.FarmTask]().
		With("farm", "production_unit", "production_cycle", "assigned_to").
		WhereEq("team_id", teamID).
		WhereNotIn("status", closedTaskStatuses).
		OrderBy("due_on").
		OrderByDesc("id").
		Limit(limit).
		Get(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(tasks))
	for _, t := range tasks {
		out = append(out, taskPayload(t))
	}
	return out, nil
}

func commodityPayload(c models.Commodity) map[string]any {
	return map[string]any{
		"id":              c.ID,
		"name":            c.Name,
		"farmType":        c.FarmType,
		"farmTypeLabel":   enums.FarmType(c.FarmType).Label(),
		"measurementUnit": c.MeasurementUnit,
	}
}

func farmPayload(f models.Farm) map[string]any {
	units := make([]map[string]any, 0, len(f.ProductionUnits))
	for _, u := range f.ProductionUnits {
		units = append(units, map[string]any{
			"id":            u.ID,
			"name":          u.Name,
			"unitType":      u.UnitType,
			"unitTypeLabel": enums.ProductionUnitType(u.UnitType).Label(),
			"size":          decimalStringPtr(u.Size),
			"sizeUnit":      u.SizeUnit,
			"status":        u.Status,
		})
	}

	cycles := make([]map[string]any, 0, len(f.ProductionCycles))
	for _, c := range f.ProductionCycles {
		cycleUnits := make([]map[string]any, 0, len(c.ProductionUnits))
		for _, u := range c.ProductionUnits {
			cycleUnits = append(cycleUnits, map[string]any{"id": u.ID, "name": u.Name})
		}
		commodities := make([]map[string]any, 0, len(c.Commodities))
		for _, cm := range c.Commodities {
			role := cm.Join.Role
			roleLabel := enums.CommodityRole(role).Label()
			if roleLabel == "" {
				roleLabel = titleCase(role)
			}
			commodities = append(commodities, map[string]any{
				"id":                     cm.ID,
				"name":                   cm.Name,
				"role":                   role,
				"roleLabel":              roleLabel,
				"expectedOutputQuantity": decimalStringPtr(cm.Join.ExpectedOutputQuantity),
				"expectedOutputUnit":     cm.Join.ExpectedOutputUnit,
			})
		}
		var subLabel *string
		if c.EnterpriseSubtype != nil && *c.EnterpriseSubtype != "" {
			l := enums.EnterpriseSubtype(*c.EnterpriseSubtype).Label()
			subLabel = &l
		}
		var stageLabel *string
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
			"currentStockCount":       c.CurrentStockCount,
			"currentGrowthStageLabel": stageLabel,
			"productionMethod":        c.ProductionMethod,
			"plannedStartOn":          c.PlannedStartOn.String(),
			"plannedEndOn":            datePtrString(c.PlannedEndOn),
			"expectedOutputQuantity":  decimalStringPtr(c.ExpectedOutputQuantity),
			"expectedOutputUnit":      c.ExpectedOutputUnit,
			"status":                  c.Status,
			"statusLabel":             enums.ProductionCycleStatus(c.Status).Label(),
			"planVersion":             c.PlanVersion,
			"planSummary":             c.PlanSummary,
			"productionUnits":         cycleUnits,
			"commodities":             commodities,
		})
	}

	return map[string]any{
		"id":                    f.ID,
		"name":                  f.Name,
		"farmType":              f.FarmType,
		"farmTypeLabel":         enums.FarmType(f.FarmType).Label(),
		"location":              f.Location,
		"status":                f.Status,
		"productionUnitsCount":  len(f.ProductionUnits),
		"productionCyclesCount": len(f.ProductionCycles),
		"productionUnits":       units,
		"productionCycles":      cycles,
	}
}

func taskPayload(t models.FarmTask) map[string]any {
	farmName := ""
	if t.Farm != nil {
		farmName = t.Farm.Name
	}
	var unitName, cycleName, assignedTo, reminderAt *string
	if t.ProductionUnit != nil {
		s := t.ProductionUnit.Name
		unitName = &s
	}
	if t.ProductionCycle != nil {
		s := t.ProductionCycle.Name
		cycleName = &s
	}
	if t.AssignedTo != nil {
		s := t.AssignedTo.Name
		assignedTo = &s
	}
	if t.ReminderAt != nil {
		s := t.ReminderAt.UTC().Format(time.RFC3339)
		reminderAt = &s
	}

	return map[string]any{
		"id":                  t.ID,
		"farmId":              t.FarmID,
		"farmName":            farmName,
		"productionUnitName":  unitName,
		"productionCycleName": cycleName,
		"assignedTo":          assignedTo,
		"title":               t.Title,
		"activityType":        t.ActivityType,
		"description":         t.Description,
		"plannedFor":          datePtrString(t.PlannedFor),
		"dueOn":               t.DueOn.String(),
		"reminderAt":          reminderAt,
		"status":              t.Status,
		"statusLabel":         enums.FarmTaskStatus(t.Status).Label(),
		"statusReason":        t.StatusReason,
		"investorVisible":     t.InvestorVisible,
	}
}

func fallbackFinanceSummary(ctx context.Context, team models.Team) (map[string]any, error) {
	currency, err := ResolveTeamCurrency(ctx, team)
	if err != nil {
		return nil, err
	}
	expenses, err := model.Query[models.Expense]().
		WhereEq("team_id", team.ID).
		WhereEq("currency", currency).
		WhereIn("status", enums.ExpenseStatusSpendableValues()).
		Get(ctx)
	if err != nil {
		return nil, err
	}
	var totalSpent int64
	for _, e := range expenses {
		totalSpent += e.AmountMinor
	}
	return map[string]any{
		"currency":   currency,
		"totalSpent": support.ToDecimal(totalSpent),
	}, nil
}

func fallbackHarvestSummary(ctx context.Context, team models.Team) (map[string]any, error) {
	currency, err := ResolveTeamCurrency(ctx, team)
	if err != nil {
		return nil, err
	}
	sales, err := model.Query[models.SaleRecord]().
		WhereEq("team_id", team.ID).
		WhereEq("currency", currency).
		Get(ctx)
	if err != nil {
		return nil, err
	}
	var netSales int64
	for _, s := range sales {
		netSales += s.NetAmountMinor
	}
	return map[string]any{
		"currency": currency,
		"netSales": support.ToDecimal(netSales),
	}, nil
}
