package farmops

import (
	"context"
	"strconv"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"app/actions/audit"
	"app/actions/teams"
	"app/enums"
	"app/models"
	"app/support"
)

// OnboardingUnitInput describes one production unit submitted during farm onboarding.
type OnboardingUnitInput struct {
	Name          string
	UnitType      string
	Size          *numeric.Decimal
	SizeUnit      *string
	Capacity      *string
	WaterSource   *string
	HousingSystem *string
}

// CompleteFarmOnboardingInput holds validated inputs for CompleteFarmOnboarding.
type CompleteFarmOnboardingInput struct {
	TemplateKey            *string
	Currency               *string
	HasInvestorMode        bool
	InvestorMode           bool
	FarmName               string
	FarmType               string
	Location               *string
	ContactName            *string
	ContactPhone           *string
	Description            *string
	Units                  []OnboardingUnitInput
	CommodityName          string
	CommodityUnit          *string
	CycleName              string
	Season                 *string
	EnterpriseSubtype      *string
	BreedOrVariety         *string
	PlannedStartOn         date.Date
	PlannedEndOn           *date.Date
	ExpectedOutputQuantity *numeric.Decimal
	ExpectedOutputUnit     *string
	InitialStockCount      *int64
	InitialAverageWeightG  *numeric.Decimal
	TargetWeightG          *numeric.Decimal
	CurrentGrowthStage     *string
	CycleStatus            string
	PlanSummary            *string
	CreateStarterTasks     bool
	CreateStarterInventory bool
	CreateHealthSchedule   bool
}

// CompleteFarmOnboarding creates a farm, units, commodity, initial cycle, optional starter tasks,
// starter inventory items, and health schedule preset in one transaction.
func CompleteFarmOnboarding(ctx context.Context, team models.Team, actor models.User, input CompleteFarmOnboardingInput) (models.Farm, error) {
	var farm models.Farm

	err := db.Transaction(ctx, func(txCtx context.Context) error {
		if err := EnsureDefaultExpenseCategories(txCtx, team); err != nil {
			return err
		}

		if cur := strPtrOrNil(input.Currency); cur != nil {
			normalized, err := support.NormalizeCurrency(*cur, "NGN")
			if err != nil {
				return newValidationError("currency", err.Error())
			}
			_, _, err = model.UpdateOrCreate[models.TeamSetting](
				txCtx,
				db.Values{
					"team_id":       team.ID,
					"setting_group": "finance",
					"setting_key":   "default_currency",
				},
				db.Values{
					"value":      db.NewJSON(map[string]any{"currency": normalized}),
					"updated_by": actor.ID,
				},
			)
			if err != nil {
				return err
			}
		}

		if input.HasInvestorMode {
			_, _, err := model.UpdateOrCreate[models.TeamSetting](
				txCtx,
				db.Values{
					"team_id":       team.ID,
					"setting_group": teams.InvestorModeSettingGroup,
					"setting_key":   teams.InvestorModeSettingKey,
				},
				db.Values{
					"value":      db.NewJSON(map[string]any{"enabled": input.InvestorMode}),
					"updated_by": actor.ID,
				},
			)
			if err != nil {
				return err
			}
		}

		var tmpl *support.FarmTemplate
		if key := strPtrOrNil(input.TemplateKey); key != nil {
			if found, ok := support.FindFarmTemplate(*key); ok {
				tmpl = &found
			}
		}

		farm = models.Farm{
			TeamID:       team.ID,
			Name:         strings.TrimSpace(input.FarmName),
			FarmType:     input.FarmType,
			Location:     strPtrOrNil(input.Location),
			ContactName:  strPtrOrNil(input.ContactName),
			ContactPhone: strPtrOrNil(input.ContactPhone),
			Description:  strPtrOrNil(input.Description),
			Status:       "active",
		}
		if err := model.Create(txCtx, &farm); err != nil {
			return err
		}

		unitIDs := make([]int64, 0, len(input.Units))
		for _, u := range input.Units {
			unit := models.ProductionUnit{
				TeamID:        team.ID,
				FarmID:        farm.ID,
				Name:          strings.TrimSpace(u.Name),
				UnitType:      u.UnitType,
				Size:          u.Size,
				SizeUnit:      strPtrOrNil(u.SizeUnit),
				Capacity:      strPtrOrNil(u.Capacity),
				WaterSource:   strPtrOrNil(u.WaterSource),
				HousingSystem: strPtrOrNil(u.HousingSystem),
				Status:        "in_use",
			}
			if err := model.Create(txCtx, &unit); err != nil {
				return err
			}
			unitIDs = append(unitIDs, unit.ID)
		}

		commodity, _, err := model.FirstOrCreate[models.Commodity](
			txCtx,
			db.Values{
				"team_id": team.ID,
				"name":    strings.TrimSpace(input.CommodityName),
			},
			db.Values{
				"farm_type":        input.FarmType,
				"measurement_unit": strPtrOrNil(input.CommodityUnit),
			},
		)
		if err != nil {
			return err
		}

		season := strPtrOrNil(input.Season)
		if season == nil {
			yr := strconv.Itoa(input.PlannedStartOn.Year)
			season = &yr
		}

		cycleStatus := strings.TrimSpace(input.CycleStatus)
		if cycleStatus == "" {
			cycleStatus = enums.ProductionCycleStatusActive.String()
		}

		var actualStart *date.Date
		if cycleStatus == enums.ProductionCycleStatusActive.String() {
			s := input.PlannedStartOn
			actualStart = &s
		}

		expectedUnit := strPtrOrNil(input.ExpectedOutputUnit)
		if expectedUnit == nil {
			expectedUnit = strPtrOrNil(input.CommodityUnit)
		}

		cycle := models.ProductionCycle{
			TeamID:                 team.ID,
			FarmID:                 farm.ID,
			Name:                   strings.TrimSpace(input.CycleName),
			Season:                 season,
			FarmType:               input.FarmType,
			EnterpriseSubtype:      strPtrOrNil(input.EnterpriseSubtype),
			BreedOrVariety:         strPtrOrNil(input.BreedOrVariety),
			PlannedStartOn:         input.PlannedStartOn,
			PlannedEndOn:           input.PlannedEndOn,
			ActualStartOn:          actualStart,
			ExpectedOutputQuantity: input.ExpectedOutputQuantity,
			ExpectedOutputUnit:     expectedUnit,
			InitialStockCount:      int64PtrVal(input.InitialStockCount),
			CurrentStockCount:      int64PtrVal(input.InitialStockCount),
			InitialAverageWeightG:  input.InitialAverageWeightG,
			TargetWeightG:          input.TargetWeightG,
			CurrentGrowthStage:     strPtrOrNil(input.CurrentGrowthStage),
			Status:                 cycleStatus,
			PlanVersion:            1,
			PlanSummary:            strPtrOrNil(input.PlanSummary),
		}
		if err := model.Create(txCtx, &cycle); err != nil {
			return err
		}

		if _, err := model.Sync(txCtx, &cycle, "production_units", unitIDs); err != nil {
			return err
		}
		if _, err := model.SyncWith(txCtx, &cycle, "commodities", map[int64]db.Values{
			commodity.ID: {
				"role":                     enums.CommodityRolePrimary.String(),
				"expected_output_quantity": input.ExpectedOutputQuantity,
				"expected_output_unit":     expectedUnit,
			},
		}); err != nil {
			return err
		}

		var firstUnitID *int64
		if len(unitIDs) > 0 {
			id := unitIDs[0]
			firstUnitID = &id
		}

		if input.CreateStarterTasks && tmpl != nil {
			for _, st := range tmpl.StarterTasks {
				due := input.PlannedStartOn.AddDays(st.DayOffset)
				activityType := st.ActivityType
				task := models.FarmTask{
					TeamID:            team.ID,
					FarmID:            farm.ID,
					ProductionUnitID:  firstUnitID,
					ProductionCycleID: &cycle.ID,
					CreatedByID:       &actor.ID,
					Title:             st.Title,
					ActivityType:      &activityType,
					PlannedFor:        &due,
					DueOn:             due,
					Status:            enums.FarmTaskStatusPlanned.String(),
					InvestorVisible:   false,
				}
				if err := model.Create(txCtx, &task); err != nil {
					return err
				}
			}
		}

		if input.CreateStarterInventory && tmpl != nil {
			currency, err := ResolveTeamCurrency(txCtx, team)
			if err != nil {
				return err
			}
			for _, inv := range tmpl.StarterInventory {
				exists, err := model.Query[models.InventoryItem]().
					WhereEq("team_id", team.ID).
					WhereEq("farm_id", farm.ID).
					WhereEq("name", inv.Name).
					Exists(txCtx)
				if err != nil {
					return err
				}
				if exists {
					continue
				}

				weight := decimalPtrFromFloat(inv.UnitWeightKg, 2)
				reorder := numeric.FromInt(int64(inv.ReorderLevel))

				if CreateStarterInventoryItemHook != nil {
					if err := CreateStarterInventoryItemHook(txCtx, team, actor, StarterInventoryInput{
						FarmID:       farm.ID,
						Name:         inv.Name,
						Category:     inv.Category,
						Unit:         inv.Unit,
						UnitWeightKg: weight,
						ReorderLevel: reorder,
					}); err != nil {
						return err
					}
					continue
				}

				isActive := true
				item := models.InventoryItem{
					TeamID:          team.ID,
					FarmID:          &farm.ID,
					Name:            inv.Name,
					Category:        inv.Category,
					Unit:            inv.Unit,
					UnitWeightKg:    weight,
					CurrentQuantity: numeric.FromInt(0),
					ReorderLevel:    reorder,
					UnitCostMinor:   0,
					Currency:        currency,
					IsActive:        &isActive,
				}
				if err := model.Create(txCtx, &item); err != nil {
					return err
				}

				subjectType, subjectID := audit.SubjectRef("inventory_item", item.ID)
				if _, err := audit.Record(txCtx, audit.Input{
					TeamID:      &team.ID,
					ActorID:     &actor.ID,
					Action:      "inventory_item.created",
					SubjectType: subjectType,
					SubjectID:   subjectID,
					NewValues: map[string]any{
						"name":             item.Name,
						"category":         item.Category,
						"unit":             item.Unit,
						"current_quantity": item.CurrentQuantity.String(),
					},
				}); err != nil {
					return err
				}
			}
		}

		if input.CreateHealthSchedule && tmpl != nil && tmpl.HealthPreset != nil && *tmpl.HealthPreset != "" {
			if ApplyHealthSchedulePresetHook != nil {
				if err := ApplyHealthSchedulePresetHook(txCtx, team, cycle, actor, *tmpl.HealthPreset); err != nil {
					return err
				}
			} else if err := applyHealthScheduleFallback(txCtx, team, cycle, actor, *tmpl.HealthPreset); err != nil {
				return err
			}
		}

		subjectType, subjectID := audit.SubjectRef("farm", farm.ID)
		_, err = audit.Record(txCtx, audit.Input{
			TeamID:      &team.ID,
			ActorID:     &actor.ID,
			Action:      "farm.onboarded",
			SubjectType: subjectType,
			SubjectID:   subjectID,
			NewValues: map[string]any{
				"template_key": strPtrOrNil(input.TemplateKey),
				"farm_type":    farm.FarmType,
				"unit_count":   len(unitIDs),
				"cycle_id":     cycle.ID,
			},
		})
		return err
	})
	if err != nil {
		return models.Farm{}, err
	}

	return farm, nil
}

func applyHealthScheduleFallback(ctx context.Context, team models.Team, cycle models.ProductionCycle, actor models.User, presetKey string) error {
	preset, ok := support.FindHealthScheduleTemplate(presetKey)
	if !ok {
		return nil
	}

	currency, err := ResolveTeamCurrency(ctx, team)
	if err != nil {
		return err
	}

	baseDate := cycle.PlannedStartOn
	if cycle.ActualStartOn != nil && !cycle.ActualStartOn.IsZero() {
		baseDate = *cycle.ActualStartOn
	}

	for _, ev := range preset.Events {
		product := ev.ProductName
		notes := ev.Notes
		var withdrawal *int64
		if ev.WithdrawalDays != nil {
			w := int64(*ev.WithdrawalDays)
			withdrawal = &w
		}
		record := models.HealthEvent{
			TeamID:              team.ID,
			FarmID:              cycle.FarmID,
			ProductionCycleID:   &cycle.ID,
			RecordedByID:        &actor.ID,
			EventType:           ev.EventType,
			Title:               ev.Title,
			ProductName:         trimStrPtr(product),
			AdministrationRoute: strPtrOrNil(ev.AdministrationRoute),
			ScheduledOn:         baseDate.AddDays(ev.DayOffset),
			WithdrawalDays:      withdrawal,
			Status:              enums.HealthEventStatusScheduled.String(),
			CostMinor:           0,
			Currency:            currency,
			Notes:               trimStrPtr(notes),
		}
		if err := model.Create(ctx, &record); err != nil {
			return err
		}
	}

	subjectType, subjectID := audit.SubjectRef("production_cycle", cycle.ID)
	_, err = audit.Record(ctx, audit.Input{
		TeamID:      &team.ID,
		ActorID:     &actor.ID,
		Action:      "health_preset.applied",
		SubjectType: subjectType,
		SubjectID:   subjectID,
		NewValues: map[string]any{
			"preset_key": presetKey,
			"count":      len(preset.Events),
		},
	})
	return err
}
