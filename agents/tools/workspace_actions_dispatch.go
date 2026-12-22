package tools

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
	"go.laravel.com/validation"

	"app/actions/farmops"
	"app/actions/finance"
	"app/actions/harvests"
	"app/actions/health"
	"app/actions/inventory"
	"app/actions/investors"
	"app/actions/notifications"
	"app/actions/teams"
	"app/enums"
	"app/middleware"
	"app/models"
	"app/support"
)

func strField(req bool, enum ...string) ActionField {
	return ActionField{Type: "string", Required: req, Enum: enum}
}
func intField(req bool) ActionField   { return ActionField{Type: "integer", Required: req} }
func numField(req bool) ActionField   { return ActionField{Type: "number", Required: req} }
func moneyField(req bool) ActionField { return ActionField{Type: "money", Required: req} }
func boolField(req bool) ActionField  { return ActionField{Type: "boolean", Required: req} }
func idsField(req bool) ActionField   { return ActionField{Type: "ids", Required: req} }
func dateField(req bool) ActionField  { return ActionField{Type: "date", Required: req} }
func dtField(req bool) ActionField    { return ActionField{Type: "datetime", Required: req} }
func objField(req bool, f map[string]ActionField) ActionField {
	return ActionField{Type: "object", Required: req, Fields: f}
}
func rowsField(req bool, f map[string]ActionField) ActionField {
	return ActionField{Type: "rows", Required: req, Fields: f}
}

func argNumericPtr(args map[string]any, key string) *numeric.Decimal {
	f := argFloatPtr(args, key)
	if f == nil {
		return nil
	}
	return numericPtrFromFloat(f)
}

func argDate(args map[string]any, key string) (date.Date, bool) {
	return parseDateString(argString(args, key))
}

func argDatePtr(args map[string]any, key string) (*date.Date, bool) {
	s := argString(args, key)
	if s == "" {
		return nil, true
	}
	d, ok := parseDateString(s)
	if !ok {
		return nil, false
	}
	return &d, true
}

func argTimePtr(args map[string]any, key string) (*time.Time, bool) {
	s := argString(args, key)
	if s == "" {
		return nil, true
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02 15:04:05"} {
		if t, err := time.Parse(layout, s); err == nil {
			return &t, true
		}
	}
	return nil, false
}

func argMoneyMinor(args map[string]any, key string, allowZero bool) (int64, bool) {
	s := argString(args, key)
	if s == "" && allowZero {
		return 0, true
	}
	if allowZero {
		return parseNonNegativeMinorAmount(s)
	}
	return parsePositiveMinorAmount(s)
}

func savedResult(id any, urlPath string) map[string]any {
	out := map[string]any{"saved": true}
	if id != nil {
		out["saved_record"] = map[string]any{"id": id}
	}
	if urlPath != "" {
		out["url"] = urlPath
	}
	return out
}

func defaultActionDefinitions() []ActionDef {
	return []ActionDef{
		{
			Name: "CreateFarmTool", Label: "Create a farm", Route: "farms.store",
			Abilities: []string{"manageFarmOperations"}, Domains: []string{"field_work"},
			Fields: map[string]ActionField{
				"name":                strField(true),
				"farm_type":           strField(true, enums.FarmTypeStringValues()...),
				"location":            strField(false),
				"status":              strField(false),
				"registration_number": strField(false),
				"contact_name":        strField(false),
				"contact_phone":       strField(false),
				"description":         strField(false),
			},
			Execute: func(ctx context.Context, tc Context, args map[string]any) (map[string]any, error) {
				farm, err := farmops.CreateFarm(ctx, tc.Team, tc.User, farmops.CreateFarmInput{
					Name:               argString(args, "name"),
					FarmType:           argString(args, "farm_type"),
					Location:           argStringPtr(args, "location"),
					Status:             argString(args, "status"),
					RegistrationNumber: argStringPtr(args, "registration_number"),
					ContactName:        argStringPtr(args, "contact_name"),
					ContactPhone:       argStringPtr(args, "contact_phone"),
					Description:        argStringPtr(args, "description"),
				})
				if err != nil {
					return safeMapError(err.Error()), nil
				}
				return savedResult(farm.ID, middleware.TeamPath(tc.Team.Slug, fmt.Sprintf("/farms/%d", farm.ID))), nil
			},
		},
		{
			Name: "UpdateFarmTool", Label: "Update a farm's details or status", Route: "farms.update",
			Abilities: []string{"manageFarmOperations"}, Domains: []string{"field_work"},
			Fields: map[string]ActionField{
				"farm_id":             intField(true),
				"name":                strField(true),
				"farm_type":           strField(true, enums.FarmTypeStringValues()...),
				"location":            strField(false),
				"status":              strField(true),
				"registration_number": strField(false),
				"contact_name":        strField(false),
				"contact_phone":       strField(false),
				"description":         strField(false),
			},
			Execute: func(ctx context.Context, tc Context, args map[string]any) (map[string]any, error) {
				farm, ok, err := teamModelByID[models.Farm](ctx, tc.Team.ID, argInt64(args, "farm_id"))
				if err != nil || !ok {
					return safeMapError("The record is unavailable or you do not have permission."), nil
				}
				updated, err := farmops.UpdateFarm(ctx, tc.Team, farm, tc.User, farmops.UpdateFarmInput{
					Name:               argString(args, "name"),
					FarmType:           argString(args, "farm_type"),
					Location:           argStringPtr(args, "location"),
					Status:             argString(args, "status"),
					RegistrationNumber: argStringPtr(args, "registration_number"),
					ContactName:        argStringPtr(args, "contact_name"),
					ContactPhone:       argStringPtr(args, "contact_phone"),
					Description:        argStringPtr(args, "description"),
				})
				if err != nil {
					return safeMapError(err.Error()), nil
				}
				return savedResult(updated.ID, middleware.TeamPath(tc.Team.Slug, fmt.Sprintf("/farms/%d", updated.ID))), nil
			},
		},
		{
			Name: "CreateCommodityTool", Label: "Add a commodity or farm product", Route: "commodities.store",
			Abilities: []string{"manageFarmOperations"}, Domains: []string{"field_work"},
			Fields: map[string]ActionField{
				"name":             strField(true),
				"farm_type":        strField(true, enums.FarmTypeStringValues()...),
				"measurement_unit": strField(false),
				"notes":            strField(false),
			},
			Execute: func(ctx context.Context, tc Context, args map[string]any) (map[string]any, error) {
				c, err := farmops.CreateCommodity(ctx, tc.Team, tc.User, farmops.CreateCommodityInput{
					Name:            argString(args, "name"),
					FarmType:        argString(args, "farm_type"),
					MeasurementUnit: argStringPtr(args, "measurement_unit"),
					Notes:           argStringPtr(args, "notes"),
				})
				if err != nil {
					return safeMapError(err.Error()), nil
				}
				return savedResult(c.ID, middleware.TeamPath(tc.Team.Slug, "/farms")), nil
			},
		},
		{
			Name: "CreateProductionUnitTool", Label: "Add a field, pond, pen or other production unit", Route: "farms.production-units.store",
			Abilities: []string{"manageFarmOperations"}, Domains: []string{"field_work"},
			Fields: map[string]ActionField{
				"farm_id":           intField(true),
				"name":              strField(true),
				"unit_type":         strField(true, enums.ProductionUnitTypeStringValues()...),
				"size":              numField(false),
				"size_unit":         strField(false),
				"capacity":          strField(false),
				"status":            strField(false),
				"gps_coordinates":   strField(false),
				"water_source":      strField(false),
				"housing_system":    strField(false),
				"suitability_notes": strField(false),
				"history_notes":     strField(false),
			},
			Execute: func(ctx context.Context, tc Context, args map[string]any) (map[string]any, error) {
				farm, ok, err := teamModelByID[models.Farm](ctx, tc.Team.ID, argInt64(args, "farm_id"))
				if err != nil || !ok {
					return safeMapError("The record is unavailable or you do not have permission."), nil
				}
				unit, err := farmops.CreateProductionUnit(ctx, tc.Team, farm, tc.User, farmops.ProductionUnitInput{
					Name:             argString(args, "name"),
					UnitType:         argString(args, "unit_type"),
					Size:             argNumericPtr(args, "size"),
					SizeUnit:         argStringPtr(args, "size_unit"),
					Capacity:         argStringPtr(args, "capacity"),
					Status:           argString(args, "status"),
					GPSCoordinates:   argStringPtr(args, "gps_coordinates"),
					WaterSource:      argStringPtr(args, "water_source"),
					HousingSystem:    argStringPtr(args, "housing_system"),
					SuitabilityNotes: argStringPtr(args, "suitability_notes"),
					HistoryNotes:     argStringPtr(args, "history_notes"),
				})
				if err != nil {
					return safeMapError(err.Error()), nil
				}
				return savedResult(unit.ID, middleware.TeamPath(tc.Team.Slug, fmt.Sprintf("/farms/%d", farm.ID))), nil
			},
		},
		{
			Name: "UpdateProductionUnitTool", Label: "Update a field, pond, pen or other production unit", Route: "farms.production-units.update",
			Abilities: []string{"manageFarmOperations"}, Domains: []string{"field_work"},
			Fields: map[string]ActionField{
				"farm_id":            intField(true),
				"production_unit_id": intField(true),
				"name":               strField(true),
				"unit_type":          strField(true, enums.ProductionUnitTypeStringValues()...),
				"size":               numField(false),
				"size_unit":          strField(false),
				"capacity":           strField(false),
				"status":             strField(true),
				"gps_coordinates":    strField(false),
				"water_source":       strField(false),
				"housing_system":     strField(false),
				"suitability_notes":  strField(false),
				"history_notes":      strField(false),
			},
			Execute: func(ctx context.Context, tc Context, args map[string]any) (map[string]any, error) {
				unit, ok, err := teamModelByID[models.ProductionUnit](ctx, tc.Team.ID, argInt64(args, "production_unit_id"))
				if err != nil || !ok || unit.FarmID != argInt64(args, "farm_id") {
					return safeMapError("The record is unavailable or you do not have permission."), nil
				}
				updated, err := farmops.UpdateProductionUnit(ctx, tc.Team, unit, tc.User, farmops.ProductionUnitInput{
					Name:             argString(args, "name"),
					UnitType:         argString(args, "unit_type"),
					Size:             argNumericPtr(args, "size"),
					SizeUnit:         argStringPtr(args, "size_unit"),
					Capacity:         argStringPtr(args, "capacity"),
					Status:           argString(args, "status"),
					GPSCoordinates:   argStringPtr(args, "gps_coordinates"),
					WaterSource:      argStringPtr(args, "water_source"),
					HousingSystem:    argStringPtr(args, "housing_system"),
					SuitabilityNotes: argStringPtr(args, "suitability_notes"),
					HistoryNotes:     argStringPtr(args, "history_notes"),
				})
				if err != nil {
					return safeMapError(err.Error()), nil
				}
				return savedResult(updated.ID, middleware.TeamPath(tc.Team.Slug, fmt.Sprintf("/farms/%d", unit.FarmID))), nil
			},
		},
		{
			Name: "SetUpFarmTool", Label: "Onboard a farm with production units and its first production cycle", Route: "onboarding.store",
			Abilities: []string{"manageFarmOperations"}, Domains: []string{"field_work", "general"},
			Fields: map[string]ActionField{
				"template_key":             strField(false),
				"currency":                 strField(false),
				"investor_mode":            boolField(false),
				"farm_name":                strField(true),
				"farm_type":                strField(true, enums.FarmTypeStringValues()...),
				"location":                 strField(false),
				"contact_name":             strField(false),
				"contact_phone":            strField(false),
				"description":              strField(false),
				"commodity_name":           strField(true),
				"commodity_unit":           strField(false),
				"cycle_name":               strField(true),
				"season":                   strField(false),
				"enterprise_subtype":       strField(false, enums.EnterpriseSubtypeStringValues()...),
				"breed_or_variety":         strField(false),
				"planned_start_on":         dateField(true),
				"planned_end_on":           dateField(false),
				"expected_output_quantity": numField(false),
				"expected_output_unit":     strField(false),
				"initial_stock_count":      intField(false),
				"initial_average_weight_g": numField(false),
				"target_weight_g":          numField(false),
				"current_growth_stage":     strField(false, enums.CropGrowthStageStringValues()...),
				"cycle_status":             strField(false, enums.ProductionCycleStatusStringValues()...),
				"plan_summary":             strField(false),
				"create_starter_tasks":     boolField(false),
				"create_starter_inventory": boolField(false),
				"create_health_schedule":   boolField(false),
				"units": rowsField(true, map[string]ActionField{
					"name":           strField(true),
					"unit_type":      strField(true, enums.ProductionUnitTypeStringValues()...),
					"size":           numField(false),
					"size_unit":      strField(false),
					"capacity":       strField(false),
					"water_source":   strField(false),
					"housing_system": strField(false),
				}),
			},
			Execute: func(ctx context.Context, tc Context, args map[string]any) (map[string]any, error) {
				start, ok := argDate(args, "planned_start_on")
				if !ok {
					return safeMapError("planned_start_on must use YYYY-MM-DD format."), nil
				}
				end, ok := argDatePtr(args, "planned_end_on")
				if !ok {
					return safeMapError("planned_end_on must use YYYY-MM-DD format."), nil
				}
				var units []farmops.OnboardingUnitInput
				if rawUnits, ok := args["units"].([]any); ok {
					for _, u := range rawUnits {
						um, ok := u.(map[string]any)
						if !ok {
							continue
						}
						units = append(units, farmops.OnboardingUnitInput{
							Name:          argString(um, "name"),
							UnitType:      argString(um, "unit_type"),
							Size:          argNumericPtr(um, "size"),
							SizeUnit:      argStringPtr(um, "size_unit"),
							Capacity:      argStringPtr(um, "capacity"),
							WaterSource:   argStringPtr(um, "water_source"),
							HousingSystem: argStringPtr(um, "housing_system"),
						})
					}
				}
				farm, err := farmops.CompleteFarmOnboarding(ctx, tc.Team, tc.User, farmops.CompleteFarmOnboardingInput{
					TemplateKey:            argStringPtr(args, "template_key"),
					Currency:               argStringPtr(args, "currency"),
					HasInvestorMode:        argHasKey(args, "investor_mode"),
					InvestorMode:           argBool(args, "investor_mode"),
					FarmName:               argString(args, "farm_name"),
					FarmType:               argString(args, "farm_type"),
					Location:               argStringPtr(args, "location"),
					ContactName:            argStringPtr(args, "contact_name"),
					ContactPhone:           argStringPtr(args, "contact_phone"),
					Description:            argStringPtr(args, "description"),
					Units:                  units,
					CommodityName:          argString(args, "commodity_name"),
					CommodityUnit:          argStringPtr(args, "commodity_unit"),
					CycleName:              argString(args, "cycle_name"),
					Season:                 argStringPtr(args, "season"),
					EnterpriseSubtype:      argStringPtr(args, "enterprise_subtype"),
					BreedOrVariety:         argStringPtr(args, "breed_or_variety"),
					PlannedStartOn:         start,
					PlannedEndOn:           end,
					ExpectedOutputQuantity: argNumericPtr(args, "expected_output_quantity"),
					ExpectedOutputUnit:     argStringPtr(args, "expected_output_unit"),
					InitialStockCount:      argInt64Ptr(args, "initial_stock_count"),
					InitialAverageWeightG:  argNumericPtr(args, "initial_average_weight_g"),
					TargetWeightG:          argNumericPtr(args, "target_weight_g"),
					CurrentGrowthStage:     argStringPtr(args, "current_growth_stage"),
					CycleStatus:            argString(args, "cycle_status"),
					PlanSummary:            argStringPtr(args, "plan_summary"),
					CreateStarterTasks:     argBool(args, "create_starter_tasks"),
					CreateStarterInventory: argBool(args, "create_starter_inventory"),
					CreateHealthSchedule:   argBool(args, "create_health_schedule"),
				})
				if err != nil {
					return safeMapError(err.Error()), nil
				}
				return savedResult(farm.ID, middleware.TeamPath(tc.Team.Slug, fmt.Sprintf("/farms/%d", farm.ID))), nil
			},
		},
		{
			Name: "CreateProductionCycleTool", Label: "Create a production cycle; supply either commodities or the primary commodity", Route: "farms.production-cycles.store",
			Abilities: []string{"manageFarmOperations"}, Domains: []string{"field_work"},
			Fields: map[string]ActionField{
				"farm_id":                  intField(true),
				"name":                     strField(true),
				"season":                   strField(false),
				"farm_type":                strField(true, enums.FarmTypeStringValues()...),
				"enterprise_subtype":       strField(false, enums.EnterpriseSubtypeStringValues()...),
				"breed_or_variety":         strField(false),
				"production_method":        strField(false),
				"planned_start_on":         dateField(true),
				"planned_end_on":           dateField(false),
				"expected_output_quantity": numField(false),
				"expected_output_unit":     strField(false),
				"initial_stock_count":      intField(false),
				"initial_average_weight_g": numField(false),
				"target_weight_g":          numField(false),
				"current_growth_stage":     strField(false, enums.CropGrowthStageStringValues()...),
				"status":                   strField(false, enums.ProductionCycleStatusStringValues()...),
				"plan_summary":             strField(false),
				"production_unit_ids":      idsField(true),
				"primary_commodity_id":     intField(false),
				"secondary_commodity_id":   intField(false),
				"commodities": rowsField(false, map[string]ActionField{
					"id":                       intField(true),
					"role":                     strField(true, enums.CommodityRoleStringValues()...),
					"expected_output_quantity": numField(false),
					"expected_output_unit":     strField(false),
					"notes":                    strField(false),
				}),
			},
			Execute: func(ctx context.Context, tc Context, args map[string]any) (map[string]any, error) {
				farm, ok, err := teamModelByID[models.Farm](ctx, tc.Team.ID, argInt64(args, "farm_id"))
				if err != nil || !ok {
					return safeMapError("The record is unavailable or you do not have permission."), nil
				}
				start, ok := argDate(args, "planned_start_on")
				if !ok {
					return safeMapError("planned_start_on must use YYYY-MM-DD format."), nil
				}
				end, ok := argDatePtr(args, "planned_end_on")
				if !ok {
					return safeMapError("planned_end_on must use YYYY-MM-DD format."), nil
				}
				var comms []farmops.CycleCommodityInput
				if rawComms, ok := args["commodities"].([]any); ok {
					for _, c := range rawComms {
						cm, ok := c.(map[string]any)
						if !ok {
							continue
						}
						comms = append(comms, farmops.CycleCommodityInput{
							ID:                     argInt64(cm, "id"),
							Role:                   argString(cm, "role"),
							ExpectedOutputQuantity: argNumericPtr(cm, "expected_output_quantity"),
							ExpectedOutputUnit:     argStringPtr(cm, "expected_output_unit"),
							Notes:                  argStringPtr(cm, "notes"),
						})
					}
				} else {
					if pid := argInt64(args, "primary_commodity_id"); pid > 0 {
						comms = append(comms, farmops.CycleCommodityInput{ID: pid, Role: enums.CommodityRolePrimary.String()})
					}
					if sid := argInt64(args, "secondary_commodity_id"); sid > 0 {
						comms = append(comms, farmops.CycleCommodityInput{ID: sid, Role: enums.CommodityRoleIntercrop.String()})
					}
				}
				cycle, err := farmops.CreateProductionCycle(ctx, tc.Team, farm, tc.User, farmops.CreateProductionCycleInput{
					Name:                   argString(args, "name"),
					Season:                 argStringPtr(args, "season"),
					FarmType:               argString(args, "farm_type"),
					EnterpriseSubtype:      argStringPtr(args, "enterprise_subtype"),
					BreedOrVariety:         argStringPtr(args, "breed_or_variety"),
					ProductionMethod:       argStringPtr(args, "production_method"),
					PlannedStartOn:         start,
					PlannedEndOn:           end,
					ExpectedOutputQuantity: argNumericPtr(args, "expected_output_quantity"),
					ExpectedOutputUnit:     argStringPtr(args, "expected_output_unit"),
					InitialStockCount:      argInt64Ptr(args, "initial_stock_count"),
					InitialAverageWeightG:  argNumericPtr(args, "initial_average_weight_g"),
					TargetWeightG:          argNumericPtr(args, "target_weight_g"),
					CurrentGrowthStage:     argStringPtr(args, "current_growth_stage"),
					Status:                 argString(args, "status"),
					PlanSummary:            argStringPtr(args, "plan_summary"),
					ProductionUnitIDs:      argIDs(args, "production_unit_ids"),
					Commodities:            comms,
				})
				if err != nil {
					return safeMapError(err.Error()), nil
				}
				return savedResult(cycle.ID, middleware.TeamPath(tc.Team.Slug, fmt.Sprintf("/farms/%d/production-cycles/%d", farm.ID, cycle.ID))), nil
			},
		},
		{
			Name: "UpdateProductionCycleTool", Label: "Update a production cycle", Route: "farms.production-cycles.update",
			Abilities: []string{"manageFarmOperations"}, Domains: []string{"field_work"},
			Fields: map[string]ActionField{
				"farm_id":                  intField(true),
				"production_cycle_id":      intField(true),
				"name":                     strField(false),
				"season":                   strField(false),
				"enterprise_subtype":       strField(false, enums.EnterpriseSubtypeStringValues()...),
				"breed_or_variety":         strField(false),
				"production_method":        strField(false),
				"planned_start_on":         dateField(false),
				"planned_end_on":           dateField(false),
				"actual_start_on":          dateField(false),
				"actual_end_on":            dateField(false),
				"expected_output_quantity": numField(false),
				"expected_output_unit":     strField(false),
				"initial_stock_count":      intField(false),
				"initial_average_weight_g": numField(false),
				"target_weight_g":          numField(false),
				"current_growth_stage":     strField(false, enums.CropGrowthStageStringValues()...),
				"status":                   strField(false, enums.ProductionCycleStatusStringValues()...),
				"plan_summary":             strField(false),
				"production_unit_ids":      idsField(false),
			},
			Execute: func(ctx context.Context, tc Context, args map[string]any) (map[string]any, error) {
				cycle, ok, err := teamModelByID[models.ProductionCycle](ctx, tc.Team.ID, argInt64(args, "production_cycle_id"))
				if err != nil || !ok || cycle.FarmID != argInt64(args, "farm_id") {
					return safeMapError("The record is unavailable or you do not have permission."), nil
				}
				ps, _ := argDatePtr(args, "planned_start_on")
				pe, _ := argDatePtr(args, "planned_end_on")
				as, _ := argDatePtr(args, "actual_start_on")
				ae, _ := argDatePtr(args, "actual_end_on")
				updated, err := farmops.UpdateProductionCycle(ctx, tc.Team, cycle, tc.User, farmops.UpdateProductionCycleInput{
					Name:                   argStringPtr(args, "name"),
					HasSeason:              argHasKey(args, "season"),
					Season:                 argStringPtr(args, "season"),
					HasEnterpriseSubtype:   argHasKey(args, "enterprise_subtype"),
					EnterpriseSubtype:      argStringPtr(args, "enterprise_subtype"),
					HasBreedOrVariety:      argHasKey(args, "breed_or_variety"),
					BreedOrVariety:         argStringPtr(args, "breed_or_variety"),
					HasProductionMethod:    argHasKey(args, "production_method"),
					ProductionMethod:       argStringPtr(args, "production_method"),
					PlannedStartOn:         ps,
					HasPlannedEndOn:        argHasKey(args, "planned_end_on"),
					PlannedEndOn:           pe,
					HasActualStartOn:       argHasKey(args, "actual_start_on"),
					ActualStartOn:          as,
					HasActualEndOn:         argHasKey(args, "actual_end_on"),
					ActualEndOn:            ae,
					HasExpectedOutputQty:   argHasKey(args, "expected_output_quantity"),
					ExpectedOutputQuantity: argNumericPtr(args, "expected_output_quantity"),
					HasExpectedOutputUnit:  argHasKey(args, "expected_output_unit"),
					ExpectedOutputUnit:     argStringPtr(args, "expected_output_unit"),
					HasInitialStockCount:   argHasKey(args, "initial_stock_count"),
					InitialStockCount:      argInt64Ptr(args, "initial_stock_count"),
					HasInitialAvgWeightG:   argHasKey(args, "initial_average_weight_g"),
					InitialAverageWeightG:  argNumericPtr(args, "initial_average_weight_g"),
					HasTargetWeightG:       argHasKey(args, "target_weight_g"),
					TargetWeightG:          argNumericPtr(args, "target_weight_g"),
					HasCurrentGrowthStage:  argHasKey(args, "current_growth_stage"),
					CurrentGrowthStage:     argStringPtr(args, "current_growth_stage"),
					Status:                 argStringPtr(args, "status"),
					HasPlanSummary:         argHasKey(args, "plan_summary"),
					PlanSummary:            argStringPtr(args, "plan_summary"),
					SyncUnits:              argHasKey(args, "production_unit_ids"),
					ProductionUnitIDs:      argIDs(args, "production_unit_ids"),
				})
				if err != nil {
					return safeMapError(err.Error()), nil
				}
				return savedResult(updated.ID, middleware.TeamPath(tc.Team.Slug, fmt.Sprintf("/farms/%d/production-cycles/%d", cycle.FarmID, updated.ID))), nil
			},
		},
		{
			Name: "RecordProductionPlanChangeTool", Label: "Record a production plan change and request investor approval when required", Route: "farms.production-cycles.plan-changes.store",
			Abilities: []string{"manageFarmOperations"}, Domains: []string{"field_work", "approvals"},
			Fields: map[string]ActionField{
				"farm_id":                    intField(true),
				"production_cycle_id":        intField(true),
				"change_type":                strField(true, enums.ProductionPlanChangeTypeStringValues()...),
				"reason":                     strField(true),
				"impact":                     strField(true),
				"investor_safe_summary":      strField(false),
				"investor_agreement_id":      intField(false),
				"investor_visibility_status": strField(false, enums.InvestorVisibilityStatusStringValues()...),
				"old_values":                 objField(false, map[string]ActionField{}),
				"new_values":                 objField(false, map[string]ActionField{}),
			},
			Execute: func(ctx context.Context, tc Context, args map[string]any) (map[string]any, error) {
				cycle, ok, err := teamModelByID[models.ProductionCycle](ctx, tc.Team.ID, argInt64(args, "production_cycle_id"))
				if err != nil || !ok || cycle.FarmID != argInt64(args, "farm_id") {
					return safeMapError("The record is unavailable or you do not have permission."), nil
				}
				oldV, _ := args["old_values"].(map[string]any)
				newV, _ := args["new_values"].(map[string]any)
				ch, err := farmops.RecordProductionPlanChange(ctx, tc.Team, cycle, tc.User, farmops.RecordProductionPlanChangeInput{
					ChangeType:               argString(args, "change_type"),
					Reason:                   argString(args, "reason"),
					Impact:                   argString(args, "impact"),
					InvestorSafeSummary:      argStringPtr(args, "investor_safe_summary"),
					InvestorAgreementID:      argInt64Ptr(args, "investor_agreement_id"),
					InvestorVisibilityStatus: argString(args, "investor_visibility_status"),
					OldValues:                oldV,
					NewValues:                newV,
				})
				if err != nil {
					return safeMapError(err.Error()), nil
				}
				return savedResult(ch.ID, middleware.TeamPath(tc.Team.Slug, fmt.Sprintf("/farms/%d/production-cycles/%d", cycle.FarmID, cycle.ID))), nil
			},
		},
		{
			Name: "RecordProductionLogTool", Label: "Record a crop, poultry, aquaculture or livestock production log for a cycle", Route: "farms.production-cycles.production-logs.store",
			Abilities: []string{"manageFieldWork"}, Domains: []string{"field_work"},
			Fields: map[string]ActionField{
				"farm_id":                intField(true),
				"production_cycle_id":    intField(true),
				"log_date":               dateField(true),
				"domain":                 strField(true, enums.ProductionLogDomainStringValues()...),
				"production_unit_id":     intField(false),
				"inventory_item_id":      intField(false),
				"mortality_count":        intField(false),
				"cull_count":             intField(false),
				"feed_used_kg":           numField(false),
				"feed_type":              strField(false),
				"feed_pellet_size_mm":    strField(false),
				"water_used_liters":      numField(false),
				"average_weight_g":       numField(false),
				"sample_size":            intField(false),
				"eggs_collected":         intField(false),
				"eggs_damaged":           intField(false),
				"water_ph":               numField(false),
				"water_temp_c":           numField(false),
				"dissolved_oxygen_mg_l":  numField(false),
				"ammonia_mg_l":           numField(false),
				"water_exchanged":        boolField(false),
				"growth_stage":           strField(false, enums.CropGrowthStageStringValues()...),
				"rainfall_mm":            numField(false),
				"irrigation_applied":     boolField(false),
				"pest_pressure":          strField(false, enums.PestPressureStringValues()...),
				"disease_observed":       strField(false),
				"input_applied_name":     strField(false),
				"input_applied_quantity": numField(false),
				"input_applied_unit":     strField(false),
				"weather_notes":          strField(false),
				"notes":                  strField(false),
			},
			Execute: func(ctx context.Context, tc Context, args map[string]any) (map[string]any, error) {
				farm, fOk, _ := teamModelByID[models.Farm](ctx, tc.Team.ID, argInt64(args, "farm_id"))
				cycle, cOk, _ := teamModelByID[models.ProductionCycle](ctx, tc.Team.ID, argInt64(args, "production_cycle_id"))
				if !fOk || !cOk || cycle.FarmID != farm.ID {
					return safeMapError("The record is unavailable or you do not have permission."), nil
				}
				d, ok := argDate(args, "log_date")
				if !ok {
					return safeMapError("log_date must use YYYY-MM-DD format."), nil
				}
				log, err := farmops.RecordProductionLog(ctx, tc.Team, farm, &cycle, tc.User, farmops.RecordProductionLogInput{
					ProductionUnitID:     argInt64Ptr(args, "production_unit_id"),
					InventoryItemID:      argInt64Ptr(args, "inventory_item_id"),
					LogDate:              d,
					Domain:               argString(args, "domain"),
					MortalityCount:       argInt64(args, "mortality_count"),
					CullCount:            argInt64(args, "cull_count"),
					FeedUsedKg:           argNumericPtr(args, "feed_used_kg"),
					FeedType:             argStringPtr(args, "feed_type"),
					FeedPelletSizeMm:     argStringPtr(args, "feed_pellet_size_mm"),
					WaterUsedLiters:      argNumericPtr(args, "water_used_liters"),
					AverageWeightG:       argNumericPtr(args, "average_weight_g"),
					SampleSize:           argInt64Ptr(args, "sample_size"),
					EggsCollected:        argInt64Ptr(args, "eggs_collected"),
					EggsDamaged:          argInt64Ptr(args, "eggs_damaged"),
					WaterPH:              argNumericPtr(args, "water_ph"),
					WaterTempC:           argNumericPtr(args, "water_temp_c"),
					DissolvedOxygenMgL:   argNumericPtr(args, "dissolved_oxygen_mg_l"),
					AmmoniaMgL:           argNumericPtr(args, "ammonia_mg_l"),
					WaterExchanged:       argBool(args, "water_exchanged"),
					GrowthStage:          argStringPtr(args, "growth_stage"),
					RainfallMm:           argNumericPtr(args, "rainfall_mm"),
					IrrigationApplied:    argBool(args, "irrigation_applied"),
					PestPressure:         argStringPtr(args, "pest_pressure"),
					DiseaseObserved:      argStringPtr(args, "disease_observed"),
					InputAppliedName:     argStringPtr(args, "input_applied_name"),
					InputAppliedQuantity: argNumericPtr(args, "input_applied_quantity"),
					InputAppliedUnit:     argStringPtr(args, "input_applied_unit"),
					WeatherNotes:         argStringPtr(args, "weather_notes"),
					Notes:                argStringPtr(args, "notes"),
				})
				if err != nil {
					return safeMapError(err.Error()), nil
				}
				return savedResult(log.ID, middleware.TeamPath(tc.Team.Slug, fmt.Sprintf("/farms/%d/production-cycles/%d", farm.ID, cycle.ID))), nil
			},
		},
		{
			Name: "RemoveProductionLogTool", Label: "Delete a production log from a production cycle", Route: "farms.production-cycles.production-logs.destroy",
			Abilities: []string{"manageFarmOperations"}, Domains: []string{"field_work"},
			Fields: map[string]ActionField{
				"farm_id":             intField(true),
				"production_cycle_id": intField(true),
				"production_log_id":   intField(true),
			},
			Execute: func(ctx context.Context, tc Context, args map[string]any) (map[string]any, error) {
				log, ok, err := teamModelByID[models.ProductionLog](ctx, tc.Team.ID, argInt64(args, "production_log_id"))
				if err != nil || !ok || log.FarmID != argInt64(args, "farm_id") {
					return safeMapError("The record is unavailable or you do not have permission."), nil
				}
				if err := farmops.DeleteProductionLog(ctx, tc.Team, log, tc.User); err != nil {
					return safeMapError(err.Error()), nil
				}
				return savedResult(log.ID, middleware.TeamPath(tc.Team.Slug, fmt.Sprintf("/farms/%d/production-cycles/%d", log.FarmID, argInt64(args, "production_cycle_id")))), nil
			},
		},
		{
			Name: "RecordEggCrateSaleTool", Label: "Record an egg crate sale on a poultry cycle", Route: "farms.production-cycles.quick-egg-sale.store",
			Abilities: []string{"manageFinance"}, Domains: []string{"harvests", "finance"},
			Fields: map[string]ActionField{
				"farm_id":             intField(true),
				"production_cycle_id": intField(true),
				"sold_on":             dateField(true),
				"crates_sold":         numField(true),
				"price_per_crate":     moneyField(true),
				"buyer_name":          strField(true),
				"payment_status":      strField(true, enums.SalePaymentStatusStringValues()...),
				"notes":               strField(false),
			},
			Execute: func(ctx context.Context, tc Context, args map[string]any) (map[string]any, error) {
				farm, fOk, _ := teamModelByID[models.Farm](ctx, tc.Team.ID, argInt64(args, "farm_id"))
				cycle, cOk, _ := teamModelByID[models.ProductionCycle](ctx, tc.Team.ID, argInt64(args, "production_cycle_id"))
				if !fOk || !cOk || cycle.FarmID != farm.ID {
					return safeMapError("The record is unavailable or you do not have permission."), nil
				}
				soldOn, ok := argDate(args, "sold_on")
				if !ok {
					return safeMapError("sold_on must use YYYY-MM-DD format."), nil
				}
				crates := argNumericPtr(args, "crates_sold")
				if crates == nil {
					return safeMapError("crates_sold must be a positive number."), nil
				}
				sale, err := harvests.RecordQuickEggSale(ctx, tc.Team, farm, cycle, tc.User, harvests.QuickEggSaleInput{
					SoldOn:        soldOn,
					CratesSold:    *crates,
					PricePerCrate: argString(args, "price_per_crate"),
					BuyerName:     argString(args, "buyer_name"),
					PaymentStatus: enums.SalePaymentStatus(argString(args, "payment_status")),
					Notes:         argStringPtr(args, "notes"),
				})
				if err != nil {
					return safeMapError(err.Error()), nil
				}
				return savedResult(sale.ID, middleware.TeamPath(tc.Team.Slug, "/harvests")), nil
			},
		},
		{
			Name: "TransferFishGradeTool", Label: "Move graded fish to another production unit and cycle", Route: "farms.production-cycles.grade-transfer.store",
			Abilities: []string{"manageFieldWork"}, Domains: []string{"field_work"},
			Fields: map[string]ActionField{
				"farm_id":             intField(true),
				"production_cycle_id": intField(true),
				"source_unit_id":      intField(false),
				"target_unit_id":      intField(true),
				"target_cycle_id":     intField(true),
				"count":               intField(true),
				"transfer_date":       dateField(true),
				"average_weight_g":    numField(false),
				"notes":               strField(false),
			},
			Execute: func(ctx context.Context, tc Context, args map[string]any) (map[string]any, error) {
				srcCycle, sOk, _ := teamModelByID[models.ProductionCycle](ctx, tc.Team.ID, argInt64(args, "production_cycle_id"))
				tgtUnit, uOk, _ := teamModelByID[models.ProductionUnit](ctx, tc.Team.ID, argInt64(args, "target_unit_id"))
				tgtCycle, tOk, _ := teamModelByID[models.ProductionCycle](ctx, tc.Team.ID, argInt64(args, "target_cycle_id"))
				if !sOk || !uOk || !tOk {
					return safeMapError("The record is unavailable or you do not have permission."), nil
				}
				d, ok := argDate(args, "transfer_date")
				if !ok {
					return safeMapError("transfer_date must use YYYY-MM-DD format."), nil
				}
				log, err := farmops.TransferGradedFish(ctx, tc.Team, srcCycle, tgtUnit, tgtCycle, tc.User, farmops.TransferGradedFishInput{
					SourceUnitID:   argInt64Ptr(args, "source_unit_id"),
					TargetUnitID:   tgtUnit.ID,
					TargetCycleID:  tgtCycle.ID,
					Count:          argInt64(args, "count"),
					TransferDate:   d,
					AverageWeightG: argNumericPtr(args, "average_weight_g"),
					Notes:          argStringPtr(args, "notes"),
				})
				if err != nil {
					return safeMapError(err.Error()), nil
				}
				return savedResult(log.ID, middleware.TeamPath(tc.Team.Slug, fmt.Sprintf("/farms/%d/production-cycles/%d", srcCycle.FarmID, srcCycle.ID))), nil
			},
		},
		{
			Name: "ApplyHealthScheduleTool", Label: "Apply a health schedule preset to a production cycle", Route: "farms.production-cycles.health-presets.store",
			Abilities: []string{"manageFarmOperations"}, Domains: []string{"health", "field_work"},
			Fields: map[string]ActionField{
				"farm_id":             intField(true),
				"production_cycle_id": intField(true),
				"preset_key":          strField(true),
			},
			Execute: func(ctx context.Context, tc Context, args map[string]any) (map[string]any, error) {
				cycle, ok, _ := teamModelByID[models.ProductionCycle](ctx, tc.Team.ID, argInt64(args, "production_cycle_id"))
				if !ok || cycle.FarmID != argInt64(args, "farm_id") {
					return safeMapError("The record is unavailable or you do not have permission."), nil
				}
				events, err := health.ApplySchedulePreset(ctx, &tc.Team, &cycle, &tc.User, argString(args, "preset_key"))
				if err != nil {
					return safeMapError(err.Error()), nil
				}
				return map[string]any{"saved": true, "created_count": len(events), "url": middleware.TeamPath(tc.Team.Slug, "/health")}, nil
			},
		},
		{
			Name: "RecordFieldDiaryActivityTool", Label: "Record a full Field Diary entry with labour, inputs, cost or next activity", Route: "farm-activities.store",
			Abilities: []string{"manageFieldWork"}, Domains: []string{"field_work"},
			Fields: map[string]ActionField{
				"farm_id":               intField(true),
				"production_unit_id":    intField(false),
				"production_cycle_id":   intField(false),
				"commodity_id":          intField(false),
				"activity_date":         dateField(true),
				"activity_type":         strField(true),
				"description":           strField(true),
				"inputs_used":           strField(false),
				"labour_used":           strField(false),
				"cost":                  moneyField(false),
				"remarks":               strField(false),
				"next_activity":         strField(false),
				"status":                strField(false, enums.FarmActivityStatusStringValues()...),
				"internal_notes":        strField(false),
				"investor_safe_summary": strField(false),
			},
			Execute: func(ctx context.Context, tc Context, args map[string]any) (map[string]any, error) {
				if _, ok, _ := teamModelByID[models.Farm](ctx, tc.Team.ID, argInt64(args, "farm_id")); !ok {
					return safeMapError("The record is unavailable or you do not have permission."), nil
				}
				d, ok := argDate(args, "activity_date")
				if !ok {
					return safeMapError("activity_date must use YYYY-MM-DD format."), nil
				}
				act, err := farmops.RecordFarmActivity(ctx, tc.Team, tc.User, farmops.RecordFarmActivityInput{
					FarmID:              argInt64(args, "farm_id"),
					ProductionUnitID:    argInt64Ptr(args, "production_unit_id"),
					ProductionCycleID:   argInt64Ptr(args, "production_cycle_id"),
					CommodityID:         argInt64Ptr(args, "commodity_id"),
					ActivityDate:        d,
					ActivityType:        argString(args, "activity_type"),
					Description:         argString(args, "description"),
					InputsUsed:          argStringPtr(args, "inputs_used"),
					LabourUsed:          argStringPtr(args, "labour_used"),
					Cost:                argNumericPtr(args, "cost"),
					Remarks:             argStringPtr(args, "remarks"),
					NextActivity:        argStringPtr(args, "next_activity"),
					Status:              argString(args, "status"),
					InternalNotes:       argStringPtr(args, "internal_notes"),
					InvestorSafeSummary: argStringPtr(args, "investor_safe_summary"),
				})
				if err != nil {
					return safeMapError(err.Error()), nil
				}
				return savedResult(act.ID, middleware.TeamPath(tc.Team.Slug, "/field-diary")), nil
			},
		},
		{
			Name: "ScheduleFarmTaskTool", Label: "Schedule a farm task with an optional assignee and reminder", Route: "farm-tasks.store",
			Abilities: []string{"manageFieldWork"}, Domains: []string{"field_work"},
			Fields: map[string]ActionField{
				"farm_id":             intField(true),
				"production_unit_id":  intField(false),
				"production_cycle_id": intField(false),
				"assigned_to_id":      intField(false),
				"title":               strField(true),
				"activity_type":       strField(false),
				"description":         strField(false),
				"planned_for":         dateField(false),
				"due_on":              dateField(true),
				"reminder_at":         dtField(false),
				"status":              strField(false, enums.FarmTaskStatusStringValues()...),
				"status_reason":       strField(false),
				"investor_visible":    boolField(false),
			},
			Execute: func(ctx context.Context, tc Context, args map[string]any) (map[string]any, error) {
				if _, ok, _ := teamModelByID[models.Farm](ctx, tc.Team.ID, argInt64(args, "farm_id")); !ok {
					return safeMapError("The record is unavailable or you do not have permission."), nil
				}
				due, ok := argDate(args, "due_on")
				if !ok {
					return safeMapError("due_on must use YYYY-MM-DD format."), nil
				}
				plannedFor, _ := argDatePtr(args, "planned_for")
				reminderAt, _ := argTimePtr(args, "reminder_at")
				task, err := farmops.CreateFarmTask(ctx, tc.Team, tc.User, farmops.CreateFarmTaskInput{
					FarmID:            argInt64(args, "farm_id"),
					ProductionUnitID:  argInt64Ptr(args, "production_unit_id"),
					ProductionCycleID: argInt64Ptr(args, "production_cycle_id"),
					AssignedToID:      argInt64Ptr(args, "assigned_to_id"),
					Title:             argString(args, "title"),
					ActivityType:      argStringPtr(args, "activity_type"),
					Description:       argStringPtr(args, "description"),
					PlannedFor:        plannedFor,
					DueOn:             due,
					ReminderAt:        reminderAt,
					Status:            argString(args, "status"),
					StatusReason:      argStringPtr(args, "status_reason"),
					InvestorVisible:   argBool(args, "investor_visible"),
				})
				if err != nil {
					return safeMapError(err.Error()), nil
				}
				return savedResult(task.ID, middleware.TeamPath(tc.Team.Slug, "/tasks")), nil
			},
		},
		{
			Name: "UpdateFarmTaskStatusTool", Label: "Complete or change the status of a farm task", Route: "farm-tasks.status.update",
			Abilities: []string{"manageFieldWork"}, Domains: []string{"field_work"},
			Fields: map[string]ActionField{
				"farm_task_id":  intField(true),
				"status":        strField(true, enums.FarmTaskStatusStringValues()...),
				"status_reason": strField(false),
			},
			Execute: func(ctx context.Context, tc Context, args map[string]any) (map[string]any, error) {
				task, ok, _ := teamModelByID[models.FarmTask](ctx, tc.Team.ID, argInt64(args, "farm_task_id"))
				if !ok {
					return safeMapError("The record is unavailable or you do not have permission."), nil
				}
				updated, err := farmops.UpdateFarmTaskStatus(ctx, tc.Team, task, tc.User, enums.FarmTaskStatus(argString(args, "status")), argStringPtr(args, "status_reason"))
				if err != nil {
					return safeMapError(err.Error()), nil
				}
				return savedResult(updated.ID, middleware.TeamPath(tc.Team.Slug, "/tasks")), nil
			},
		},
		{
			Name: "QueueWhatsAppIntakeTool", Label: "Save a WhatsApp message for Field Diary review", Route: "whatsapp-intakes.store",
			Abilities: []string{"manageFarmOperations"}, Domains: []string{"field_work"},
			Fields: map[string]ActionField{
				"farm_id":                          intField(false),
				"production_unit_id":               intField(false),
				"production_cycle_id":              intField(false),
				"commodity_id":                     intField(false),
				"source_message":                   strField(true),
				"source_sender":                    strField(false),
				"source_date":                      dateField(false),
				"normalized_activity_date":         dateField(false),
				"normalized_activity_type":         strField(false),
				"normalized_description":           strField(false),
				"normalized_cost":                  moneyField(false),
				"normalized_next_activity":         strField(false),
				"normalized_investor_safe_summary": strField(false),
			},
			Execute: func(ctx context.Context, tc Context, args map[string]any) (map[string]any, error) {
				sd, _ := argDatePtr(args, "source_date")
				nd, _ := argDatePtr(args, "normalized_activity_date")
				intake, err := farmops.CreateWhatsappIntake(ctx, tc.Team, tc.User, farmops.CreateWhatsappIntakeInput{
					FarmID:                        argInt64Ptr(args, "farm_id"),
					ProductionUnitID:              argInt64Ptr(args, "production_unit_id"),
					ProductionCycleID:             argInt64Ptr(args, "production_cycle_id"),
					CommodityID:                   argInt64Ptr(args, "commodity_id"),
					SourceMessage:                 argString(args, "source_message"),
					SourceSender:                  argStringPtr(args, "source_sender"),
					SourceDate:                    sd,
					NormalizedActivityDate:        nd,
					NormalizedActivityType:        argStringPtr(args, "normalized_activity_type"),
					NormalizedDescription:         argStringPtr(args, "normalized_description"),
					NormalizedCost:                argNumericPtr(args, "normalized_cost"),
					NormalizedNextActivity:        argStringPtr(args, "normalized_next_activity"),
					NormalizedInvestorSafeSummary: argStringPtr(args, "normalized_investor_safe_summary"),
				})
				if err != nil {
					return safeMapError(err.Error()), nil
				}
				return savedResult(intake.ID, middleware.TeamPath(tc.Team.Slug, "/whatsapp-intakes")), nil
			},
		},
		{
			Name: "ConvertWhatsAppIntakeTool", Label: "Convert a queued WhatsApp message into a Field Diary activity", Route: "whatsapp-intakes.convert",
			Abilities: []string{"manageFarmOperations"}, Domains: []string{"field_work"},
			Fields: map[string]ActionField{
				"whatsapp_intake_id":    intField(true),
				"farm_id":               intField(true),
				"production_unit_id":    intField(false),
				"production_cycle_id":   intField(false),
				"commodity_id":          intField(false),
				"activity_date":         dateField(true),
				"activity_type":         strField(true),
				"description":           strField(true),
				"cost":                  moneyField(false),
				"next_activity":         strField(false),
				"investor_safe_summary": strField(false),
				"status":                strField(false, enums.FarmActivityStatusStringValues()...),
			},
			Execute: func(ctx context.Context, tc Context, args map[string]any) (map[string]any, error) {
				intake, ok, _ := teamModelByID[models.WhatsappIntake](ctx, tc.Team.ID, argInt64(args, "whatsapp_intake_id"))
				if !ok {
					return safeMapError("The record is unavailable or you do not have permission."), nil
				}
				d, ok := argDate(args, "activity_date")
				if !ok {
					return safeMapError("activity_date must use YYYY-MM-DD format."), nil
				}
				act, err := farmops.ConvertWhatsappIntake(ctx, tc.Team, intake, tc.User, farmops.ConvertWhatsappIntakeInput{
					FarmID:              argInt64(args, "farm_id"),
					ProductionUnitID:    argInt64Ptr(args, "production_unit_id"),
					ProductionCycleID:   argInt64Ptr(args, "production_cycle_id"),
					CommodityID:         argInt64Ptr(args, "commodity_id"),
					ActivityDate:        d,
					ActivityType:        argString(args, "activity_type"),
					Description:         argString(args, "description"),
					Cost:                argNumericPtr(args, "cost"),
					NextActivity:        argStringPtr(args, "next_activity"),
					InvestorSafeSummary: argStringPtr(args, "investor_safe_summary"),
					Status:              argString(args, "status"),
				})
				if err != nil {
					return safeMapError(err.Error()), nil
				}
				return savedResult(act.ID, middleware.TeamPath(tc.Team.Slug, "/field-diary")), nil
			},
		},
		{
			Name: "RejectWhatsAppIntakeTool", Label: "Reject a queued WhatsApp message with a reason", Route: "whatsapp-intakes.reject",
			Abilities: []string{"manageFarmOperations"}, Domains: []string{"field_work"},
			Fields: map[string]ActionField{
				"whatsapp_intake_id": intField(true),
				"rejection_reason":   strField(true),
			},
			Execute: func(ctx context.Context, tc Context, args map[string]any) (map[string]any, error) {
				intake, ok, _ := teamModelByID[models.WhatsappIntake](ctx, tc.Team.ID, argInt64(args, "whatsapp_intake_id"))
				if !ok {
					return safeMapError("The record is unavailable or you do not have permission."), nil
				}
				updated, err := farmops.RejectWhatsappIntake(ctx, tc.Team, intake, tc.User, argString(args, "rejection_reason"))
				if err != nil {
					return safeMapError(err.Error()), nil
				}
				return savedResult(updated.ID, middleware.TeamPath(tc.Team.Slug, "/whatsapp-intakes")), nil
			},
		},
		{
			Name: "CreateInventoryItemTool", Label: "Add a stock or inventory item", Route: "inventory.store",
			Abilities: []string{"manageFarmOperations"}, Domains: []string{"inventory"},
			Fields: map[string]ActionField{
				"farm_id":          intField(false),
				"name":             strField(true),
				"category":         strField(true, enums.InventoryCategoryStringValues()...),
				"sku":              strField(false),
				"unit":             strField(true),
				"unit_weight_kg":   numField(false),
				"current_quantity": numField(false),
				"reorder_level":    numField(false),
				"unit_cost":        moneyField(false),
				"supplier_name":    strField(false),
				"notes":            strField(false),
			},
			Execute: func(ctx context.Context, tc Context, args map[string]any) (map[string]any, error) {
				curQty := numeric.MustParse("0")
				if q := argNumericPtr(args, "current_quantity"); q != nil {
					curQty = *q
				}
				reorder := numeric.MustParse("0")
				if r := argNumericPtr(args, "reorder_level"); r != nil {
					reorder = *r
				}
				unitCostMinor, _ := argMoneyMinor(args, "unit_cost", true)
				currency, _ := finance.ResolveTeamFinanceCurrency(ctx, tc.Team)
				item, err := inventory.CreateItem(ctx, &tc.Team, &tc.User, inventory.CreateItemInput{
					FarmID:          argInt64Ptr(args, "farm_id"),
					Name:            argString(args, "name"),
					Category:        enums.InventoryCategory(argString(args, "category")),
					SKU:             argStringPtr(args, "sku"),
					Unit:            argString(args, "unit"),
					UnitWeightKg:    argNumericPtr(args, "unit_weight_kg"),
					CurrentQuantity: curQty,
					ReorderLevel:    reorder,
					UnitCostMinor:   unitCostMinor,
					Currency:        currency,
					SupplierName:    argStringPtr(args, "supplier_name"),
					Notes:           argStringPtr(args, "notes"),
				})
				if err != nil {
					return safeMapError(err.Error()), nil
				}
				return savedResult(item.ID, middleware.TeamPath(tc.Team.Slug, "/inventory")), nil
			},
		},
		{
			Name: "UpdateInventoryItemTool", Label: "Edit an inventory item", Route: "inventory.update",
			Abilities: []string{"manageFarmOperations"}, Domains: []string{"inventory"},
			Fields: map[string]ActionField{
				"inventory_item_id": intField(true),
				"farm_id":           intField(false),
				"name":              strField(false),
				"category":          strField(false, enums.InventoryCategoryStringValues()...),
				"sku":               strField(false),
				"unit":              strField(false),
				"unit_weight_kg":    numField(false),
				"reorder_level":     numField(false),
				"unit_cost":         moneyField(false),
				"supplier_name":     strField(false),
				"notes":             strField(false),
				"is_active":         boolField(false),
			},
			Execute: func(ctx context.Context, tc Context, args map[string]any) (map[string]any, error) {
				item, ok, _ := teamModelByID[models.InventoryItem](ctx, tc.Team.ID, argInt64(args, "inventory_item_id"))
				if !ok {
					return safeMapError("The record is unavailable or you do not have permission."), nil
				}
				in := inventory.UpdateItemInput{}
				if argHasKey(args, "farm_id") {
					in.FarmID = validation.Sometimes[*int64]{Present: true, Value: argInt64Ptr(args, "farm_id")}
				}
				if argHasKey(args, "name") {
					in.Name = validation.Sometimes[string]{Present: true, Value: argString(args, "name")}
				}
				if argHasKey(args, "category") {
					in.Category = validation.Sometimes[string]{Present: true, Value: argString(args, "category")}
				}
				if argHasKey(args, "sku") {
					in.SKU = validation.Sometimes[*string]{Present: true, Value: argStringPtr(args, "sku")}
				}
				if argHasKey(args, "unit") {
					in.Unit = validation.Sometimes[string]{Present: true, Value: argString(args, "unit")}
				}
				if argHasKey(args, "unit_weight_kg") {
					in.UnitWeightKg = validation.Sometimes[*numeric.Decimal]{Present: true, Value: argNumericPtr(args, "unit_weight_kg")}
				}
				if argHasKey(args, "reorder_level") {
					if r := argNumericPtr(args, "reorder_level"); r != nil {
						in.ReorderLevel = validation.Sometimes[numeric.Decimal]{Present: true, Value: *r}
					}
				}
				if argHasKey(args, "unit_cost") {
					if m, ok := argMoneyMinor(args, "unit_cost", true); ok {
						in.UnitCostMinor = validation.Sometimes[int64]{Present: true, Value: m}
					}
				}
				if argHasKey(args, "supplier_name") {
					in.SupplierName = validation.Sometimes[*string]{Present: true, Value: argStringPtr(args, "supplier_name")}
				}
				if argHasKey(args, "notes") {
					in.Notes = validation.Sometimes[*string]{Present: true, Value: argStringPtr(args, "notes")}
				}
				if argHasKey(args, "is_active") {
					in.IsActive = validation.Sometimes[bool]{Present: true, Value: argBool(args, "is_active")}
				}
				updated, err := inventory.UpdateItem(ctx, &tc.Team, &item, &tc.User, in)
				if err != nil {
					return safeMapError(err.Error()), nil
				}
				return savedResult(updated.ID, middleware.TeamPath(tc.Team.Slug, "/inventory")), nil
			},
		},
		{
			Name: "RecordInventoryMovementTool", Label: "Record stock receipt, consumption, or adjustment and optionally record the related expense. Operators may only record usage movements; purchase, adjustment, spoilage, and transfer require manageFarmOperations", Route: "inventory.movements.store",
			Abilities: []string{"manageFieldWork", "manageFarmOperations"}, Domains: []string{"inventory", "field_work"},
			Fields: map[string]ActionField{
				"inventory_item_id":    intField(true),
				"movement_type":        strField(true, enums.InventoryMovementTypeStringValues()...),
				"adjustment_direction": strField(false),
				"quantity":             numField(true),
				"unit_cost":            moneyField(false),
				"movement_date":        dateField(true),
				"farm_id":              intField(false),
				"production_cycle_id":  intField(false),
				"reference":            strField(false),
				"notes":                strField(false),
				"record_as_expense":    boolField(false),
			},
			Execute: func(ctx context.Context, tc Context, args map[string]any) (map[string]any, error) {
				movementType := enums.InventoryMovementType(argString(args, "movement_type"))
				allowed, err := inventory.CanRecordMovementType(ctx, &tc.User, &tc.Team, movementType)
				if err != nil {
					return safeMapError("Unable to complete that action right now. Please try again."), nil
				}
				if !allowed {
					return safeMapError("You do not have permission to record that inventory movement type. Operators may only record usage movements."), nil
				}
				item, ok, _ := teamModelByID[models.InventoryItem](ctx, tc.Team.ID, argInt64(args, "inventory_item_id"))
				if !ok {
					return safeMapError("The record is unavailable or you do not have permission."), nil
				}
				qty := argNumericPtr(args, "quantity")
				if qty == nil {
					return safeMapError("A valid quantity is required."), nil
				}
				d, ok := argDate(args, "movement_date")
				if !ok {
					return safeMapError("movement_date must use YYYY-MM-DD format."), nil
				}
				var unitCost *int64
				if argHasKey(args, "unit_cost") && argString(args, "unit_cost") != "" {
					if m, ok := argMoneyMinor(args, "unit_cost", true); ok {
						unitCost = &m
					}
				}
				mv, err := inventory.RecordMovement(ctx, &tc.Team, &item, &tc.User, inventory.RecordMovementInput{
					FarmID:              argInt64Ptr(args, "farm_id"),
					ProductionCycleID:   argInt64Ptr(args, "production_cycle_id"),
					MovementType:        movementType,
					AdjustmentDirection: argString(args, "adjustment_direction"),
					Quantity:            *qty,
					UnitCostMinor:       unitCost,
					MovementDate:        &d,
					Reference:           argStringPtr(args, "reference"),
					Notes:               argStringPtr(args, "notes"),
					RecordAsExpense:     argBool(args, "record_as_expense"),
				})
				if err != nil {
					if errors.Is(err, inventory.ErrForbidden) {
						return safeMapError("You do not have permission to record that inventory movement type. Operators may only record usage movements."), nil
					}
					return safeMapError(err.Error()), nil
				}
				return savedResult(mv.ID, middleware.TeamPath(tc.Team.Slug, "/inventory")), nil
			},
		},
		{
			Name: "ScheduleHealthEventTool", Label: "Schedule or record a treatment, vaccination, or other animal health event", Route: "health.store",
			Abilities: []string{"manageFarmOperations"}, Domains: []string{"health"},
			Fields: map[string]ActionField{
				"farm_id":              intField(true),
				"production_cycle_id":  intField(false),
				"production_unit_id":   intField(false),
				"inventory_item_id":    intField(false),
				"event_type":           strField(true, enums.HealthEventTypeStringValues()...),
				"title":                strField(true),
				"product_name":         strField(false),
				"dosage":               strField(false),
				"administration_route": strField(false),
				"scheduled_on":         dateField(true),
				"completed_on":         dateField(false),
				"withdrawal_days":      intField(false),
				"status":               strField(false, enums.HealthEventStatusStringValues()...),
				"affected_count":       intField(false),
				"cost":                 moneyField(false),
				"notes":                strField(false),
			},
			Execute: func(ctx context.Context, tc Context, args map[string]any) (map[string]any, error) {
				if _, ok, _ := teamModelByID[models.Farm](ctx, tc.Team.ID, argInt64(args, "farm_id")); !ok {
					return safeMapError("The record is unavailable or you do not have permission."), nil
				}
				schedOn, ok := argDate(args, "scheduled_on")
				if !ok {
					return safeMapError("scheduled_on must use YYYY-MM-DD format."), nil
				}
				compOn, _ := argDatePtr(args, "completed_on")
				costMinor, _ := argMoneyMinor(args, "cost", true)
				currency, _ := finance.ResolveTeamFinanceCurrency(ctx, tc.Team)
				ev, err := health.CreateEvent(ctx, &tc.Team, &tc.User, health.CreateEventInput{
					FarmID:              argInt64(args, "farm_id"),
					ProductionCycleID:   argInt64Ptr(args, "production_cycle_id"),
					ProductionUnitID:    argInt64Ptr(args, "production_unit_id"),
					InventoryItemID:     argInt64Ptr(args, "inventory_item_id"),
					EventType:           enums.HealthEventType(argString(args, "event_type")),
					Title:               argString(args, "title"),
					ProductName:         argStringPtr(args, "product_name"),
					Dosage:              argStringPtr(args, "dosage"),
					AdministrationRoute: argStringPtr(args, "administration_route"),
					ScheduledOn:         schedOn,
					CompletedOn:         compOn,
					WithdrawalDays:      argInt64Ptr(args, "withdrawal_days"),
					Status:              enums.HealthEventStatus(argString(args, "status")),
					AffectedCount:       argInt64Ptr(args, "affected_count"),
					CostMinor:           costMinor,
					Currency:            currency,
					Notes:               argStringPtr(args, "notes"),
				})
				if err != nil {
					return safeMapError(err.Error()), nil
				}
				return savedResult(ev.ID, middleware.TeamPath(tc.Team.Slug, "/health")), nil
			},
		},
		{
			Name: "UpdateHealthEventTool", Label: "Complete or update a health event, including product used, cost or outcome", Route: "health.update",
			Abilities: []string{"manageFieldWork"}, Domains: []string{"health"},
			Fields: map[string]ActionField{
				"health_event_id":         intField(true),
				"status":                  strField(false, enums.HealthEventStatusStringValues()...),
				"completed_on":            dateField(false),
				"affected_count":          intField(false),
				"cost":                    moneyField(false),
				"outcome_notes":           strField(false),
				"inventory_quantity_used": numField(false),
			},
			Execute: func(ctx context.Context, tc Context, args map[string]any) (map[string]any, error) {
				ev, ok, _ := teamModelByID[models.HealthEvent](ctx, tc.Team.ID, argInt64(args, "health_event_id"))
				if !ok {
					return safeMapError("The record is unavailable or you do not have permission."), nil
				}
				in := health.UpdateEventInput{
					InventoryQuantityUsed: argNumericPtr(args, "inventory_quantity_used"),
				}
				if argHasKey(args, "status") {
					in.Status = validation.Sometimes[string]{Present: true, Value: argString(args, "status")}
				}
				if argHasKey(args, "completed_on") {
					d, _ := argDatePtr(args, "completed_on")
					in.CompletedOn = validation.Sometimes[*date.Date]{Present: true, Value: d}
				}
				if argHasKey(args, "affected_count") {
					in.AffectedCount = validation.Sometimes[*int64]{Present: true, Value: argInt64Ptr(args, "affected_count")}
				}
				if argHasKey(args, "cost") {
					if m, ok := argMoneyMinor(args, "cost", true); ok {
						in.CostMinor = validation.Sometimes[int64]{Present: true, Value: m}
					}
				}
				if argHasKey(args, "outcome_notes") {
					in.OutcomeNotes = validation.Sometimes[*string]{Present: true, Value: argStringPtr(args, "outcome_notes")}
				}
				updated, err := health.UpdateEvent(ctx, &tc.Team, &ev, &tc.User, in)
				if err != nil {
					return safeMapError(err.Error()), nil
				}
				return savedResult(updated.ID, middleware.TeamPath(tc.Team.Slug, "/health")), nil
			},
		},
		{
			Name: "CreateBudgetTool", Label: "Create a farm budget with optional budget lines", Route: "finance.budgets.store",
			Abilities: []string{"manageFinance"}, Domains: []string{"finance"},
			Fields: map[string]ActionField{
				"farm_id":             intField(true),
				"production_cycle_id": intField(false),
				"name":                strField(true),
				"status":              strField(false, enums.BudgetStatusStringValues()...),
				"period_start_on":     dateField(false),
				"period_end_on":       dateField(false),
				"notes":               strField(false),
				"lines": rowsField(false, map[string]ActionField{
					"expense_category_id": intField(false),
					"description":         strField(true),
					"planned_amount":      moneyField(true),
					"sort_order":          intField(false),
				}),
			},
			Execute: func(ctx context.Context, tc Context, args map[string]any) (map[string]any, error) {
				if _, ok, _ := teamModelByID[models.Farm](ctx, tc.Team.ID, argInt64(args, "farm_id")); !ok {
					return safeMapError("The record is unavailable or you do not have permission."), nil
				}
				ps, _ := argDatePtr(args, "period_start_on")
				pe, _ := argDatePtr(args, "period_end_on")
				var lines []finance.CreateBudgetLineInput
				if rawLines, ok := args["lines"].([]any); ok {
					for _, l := range rawLines {
						lm, ok := l.(map[string]any)
						if !ok {
							continue
						}
						amt, ok := argMoneyMinor(lm, "planned_amount", true)
						if !ok {
							return safeMapError("planned_amount must be a valid decimal amount."), nil
						}
						lines = append(lines, finance.CreateBudgetLineInput{
							ExpenseCategoryID:  argInt64Ptr(lm, "expense_category_id"),
							Description:        argString(lm, "description"),
							HasDescription:     true,
							PlannedAmountMinor: amt,
							SortOrder:          argInt64Ptr(lm, "sort_order"),
						})
					}
				}
				b, err := finance.CreateBudget(ctx, tc.Team, tc.User, finance.CreateBudgetInput{
					FarmID:            argInt64(args, "farm_id"),
					ProductionCycleID: argInt64Ptr(args, "production_cycle_id"),
					Name:              argString(args, "name"),
					Status:            argString(args, "status"),
					PeriodStartOn:     ps,
					PeriodEndOn:       pe,
					Notes:             argStringPtr(args, "notes"),
					Lines:             lines,
				})
				if err != nil {
					return safeMapError(err.Error()), nil
				}
				return savedResult(b.ID, middleware.TeamPath(tc.Team.Slug, "/finance/budgets")), nil
			},
		},
		{
			Name: "UpdateBudgetTool", Label: "Edit a budget name, status, period or notes", Route: "finance.budgets.update",
			Abilities: []string{"manageFinance"}, Domains: []string{"finance"},
			Fields: map[string]ActionField{
				"budget_id":       intField(true),
				"name":            strField(false),
				"status":          strField(false, enums.BudgetStatusStringValues()...),
				"period_start_on": dateField(false),
				"period_end_on":   dateField(false),
				"notes":           strField(false),
			},
			Execute: func(ctx context.Context, tc Context, args map[string]any) (map[string]any, error) {
				ps, _ := argDatePtr(args, "period_start_on")
				pe, _ := argDatePtr(args, "period_end_on")
				b, err := finance.UpdateBudget(ctx, tc.Team, tc.User, argInt64(args, "budget_id"), finance.UpdateBudgetInput{
					Name:             argStringPtr(args, "name"),
					Status:           argStringPtr(args, "status"),
					HasPeriodStartOn: argHasKey(args, "period_start_on"),
					PeriodStartOn:    ps,
					HasPeriodEndOn:   argHasKey(args, "period_end_on"),
					PeriodEndOn:      pe,
					HasNotes:         argHasKey(args, "notes"),
					Notes:            argStringPtr(args, "notes"),
				})
				if err != nil {
					return safeMapError(err.Error()), nil
				}
				return savedResult(b.ID, middleware.TeamPath(tc.Team.Slug, "/finance/budgets")), nil
			},
		},
		{
			Name: "AddBudgetLineTool", Label: "Add a planned expense line to a budget", Route: "finance.budget-lines.store",
			Abilities: []string{"manageFinance"}, Domains: []string{"finance"},
			Fields: map[string]ActionField{
				"budget_id":           intField(true),
				"expense_category_id": intField(false),
				"description":         strField(true),
				"planned_amount":      moneyField(true),
				"sort_order":          intField(false),
			},
			Execute: func(ctx context.Context, tc Context, args map[string]any) (map[string]any, error) {
				b, ok, _ := teamModelByID[models.Budget](ctx, tc.Team.ID, argInt64(args, "budget_id"))
				if !ok {
					return safeMapError("The record is unavailable or you do not have permission."), nil
				}
				amt, ok := argMoneyMinor(args, "planned_amount", true)
				if !ok {
					return safeMapError("planned_amount must be a valid decimal amount."), nil
				}
				line, err := finance.CreateBudgetLine(ctx, tc.Team, tc.User, b, finance.CreateBudgetLineInput{
					ExpenseCategoryID:  argInt64Ptr(args, "expense_category_id"),
					Description:        argString(args, "description"),
					HasDescription:     true,
					PlannedAmountMinor: amt,
					SortOrder:          argInt64Ptr(args, "sort_order"),
				})
				if err != nil {
					return safeMapError(err.Error()), nil
				}
				return savedResult(line.ID, middleware.TeamPath(tc.Team.Slug, "/finance/budgets")), nil
			},
		},
		{
			Name: "UpdateBudgetLineTool", Label: "Edit a budget line. Omit the description to keep its saved value", Route: "finance.budget-lines.update",
			Abilities: []string{"manageFinance"}, Domains: []string{"finance"},
			Fields: map[string]ActionField{
				"budget_id":           intField(true),
				"budget_line_id":      intField(true),
				"expense_category_id": intField(false),
				"description":         strField(false),
				"planned_amount":      moneyField(true),
				"sort_order":          intField(false),
			},
			Execute: func(ctx context.Context, tc Context, args map[string]any) (map[string]any, error) {
				b, ok, _ := teamModelByID[models.Budget](ctx, tc.Team.ID, argInt64(args, "budget_id"))
				if !ok {
					return safeMapError("The record is unavailable or you do not have permission."), nil
				}
				amt, ok := argMoneyMinor(args, "planned_amount", true)
				if !ok {
					return safeMapError("planned_amount must be a valid decimal amount."), nil
				}
				line, err := finance.UpdateBudgetLine(ctx, tc.Team, tc.User, b, argInt64(args, "budget_line_id"), finance.CreateBudgetLineInput{
					ExpenseCategoryID:  argInt64Ptr(args, "expense_category_id"),
					Description:        argString(args, "description"),
					HasDescription:     argHasKey(args, "description"),
					PlannedAmountMinor: amt,
					SortOrder:          argInt64Ptr(args, "sort_order"),
				})
				if err != nil {
					return safeMapError(err.Error()), nil
				}
				return savedResult(line.ID, middleware.TeamPath(tc.Team.Slug, "/finance/budgets")), nil
			},
		},
		{
			Name: "RecordDetailedExpenseTool", Label: "Record an expense with a budget, funding phase, Field Diary activity, payment method or other finance details", Route: "finance.expenses.store",
			Abilities: []string{"manageFinance"}, Domains: []string{"finance"},
			Fields: map[string]ActionField{
				"farm_id":                    intField(true),
				"production_cycle_id":        intField(false),
				"budget_id":                  intField(false),
				"budget_line_id":             intField(false),
				"funding_phase_id":           intField(false),
				"investor_agreement_id":      intField(false),
				"expense_category_id":        intField(true),
				"farm_activity_id":           intField(false),
				"incurred_on":                dateField(true),
				"vendor":                     strField(false),
				"payment_method":             strField(false),
				"description":                strField(true),
				"amount":                     moneyField(true),
				"status":                     strField(false, enums.ExpenseStatusStringValues()...),
				"investor_visibility_status": strField(false, enums.InvestorVisibilityStatusStringValues()...),
				"notes":                      strField(false),
			},
			Execute: func(ctx context.Context, tc Context, args map[string]any) (map[string]any, error) {
				if _, ok, _ := teamModelByID[models.Farm](ctx, tc.Team.ID, argInt64(args, "farm_id")); !ok {
					return safeMapError("The record is unavailable or you do not have permission."), nil
				}
				if _, ok, _ := teamModelByID[models.ExpenseCategory](ctx, tc.Team.ID, argInt64(args, "expense_category_id")); !ok {
					return safeMapError("The record is unavailable or you do not have permission."), nil
				}
				d, ok := argDate(args, "incurred_on")
				if !ok {
					return safeMapError("incurred_on must use YYYY-MM-DD format."), nil
				}
				amt, ok := argMoneyMinor(args, "amount", false)
				if !ok {
					return safeMapError("amount must be a positive decimal amount."), nil
				}
				exp, err := finance.RecordExpense(ctx, tc.Team, tc.User, finance.RecordExpenseInput{
					FarmID:                   argInt64(args, "farm_id"),
					ProductionCycleID:        argInt64Ptr(args, "production_cycle_id"),
					BudgetID:                 argInt64Ptr(args, "budget_id"),
					BudgetLineID:             argInt64Ptr(args, "budget_line_id"),
					FundingPhaseID:           argInt64Ptr(args, "funding_phase_id"),
					InvestorAgreementID:      argInt64Ptr(args, "investor_agreement_id"),
					ExpenseCategoryID:        argInt64(args, "expense_category_id"),
					FarmActivityID:           argInt64Ptr(args, "farm_activity_id"),
					IncurredOn:               d,
					Vendor:                   argStringPtr(args, "vendor"),
					PaymentMethod:            argStringPtr(args, "payment_method"),
					Description:              argString(args, "description"),
					AmountMinor:              amt,
					Status:                   argString(args, "status"),
					InvestorVisibilityStatus: argString(args, "investor_visibility_status"),
					Notes:                    argStringPtr(args, "notes"),
				})
				if err != nil {
					return safeMapError(err.Error()), nil
				}
				return savedResult(exp.ID, middleware.TeamPath(tc.Team.Slug, "/finance/expenses")), nil
			},
		},
		{
			Name: "SaveFundingPhaseTool", Label: "Create a funding phase. Agreement-linked phases must use status=requested with positive requested_amount and zero approved_amount or externally_released_amount", Route: "finance.funding-phases.store",
			Abilities: []string{"manageFinance"}, Domains: []string{"finance", "investors"},
			Fields: map[string]ActionField{
				"farm_id":                    intField(true),
				"production_cycle_id":        intField(false),
				"budget_id":                  intField(false),
				"investor_agreement_id":      intField(false),
				"name":                       strField(true),
				"milestone":                  strField(false),
				"status":                     strField(false, enums.FundingPhaseStatusStringValues()...),
				"investor_visibility_status": strField(false, enums.InvestorVisibilityStatusStringValues()...),
				"planned_amount":             moneyField(false),
				"requested_amount":           moneyField(false),
				"approved_amount":            moneyField(false),
				"externally_released_amount": moneyField(false),
				"expected_on":                dateField(false),
				"released_on":                dateField(false),
				"notes":                      strField(false),
			},
			Execute: func(ctx context.Context, tc Context, args map[string]any) (map[string]any, error) {
				if _, ok, _ := teamModelByID[models.Farm](ctx, tc.Team.ID, argInt64(args, "farm_id")); !ok {
					return safeMapError("The record is unavailable or you do not have permission."), nil
				}
				planned, _ := argMoneyMinor(args, "planned_amount", true)
				requested, _ := argMoneyMinor(args, "requested_amount", true)
				approved, _ := argMoneyMinor(args, "approved_amount", true)
				released, _ := argMoneyMinor(args, "externally_released_amount", true)
				expOn, _ := argDatePtr(args, "expected_on")
				relOn, _ := argDatePtr(args, "released_on")
				phase, err := finance.CreateFundingPhase(ctx, tc.Team, tc.User, finance.CreateFundingPhaseInput{
					FarmID:                        argInt64(args, "farm_id"),
					ProductionCycleID:             argInt64Ptr(args, "production_cycle_id"),
					BudgetID:                      argInt64Ptr(args, "budget_id"),
					InvestorAgreementID:           argInt64Ptr(args, "investor_agreement_id"),
					Name:                          argString(args, "name"),
					Milestone:                     argStringPtr(args, "milestone"),
					Status:                        argString(args, "status"),
					InvestorVisibilityStatus:      argString(args, "investor_visibility_status"),
					PlannedAmountMinor:            planned,
					RequestedAmountMinor:          requested,
					ApprovedAmountMinor:           approved,
					ExternallyReleasedAmountMinor: released,
					ExpectedOn:                    expOn,
					ReleasedOn:                    relOn,
					Notes:                         argStringPtr(args, "notes"),
				})
				if err != nil {
					if errors.Is(err, finance.ErrForbidden) {
						return safeMapError("You do not have permission to create funding phases."), nil
					}
					return safeMapError(err.Error()), nil
				}
				return savedResult(phase.ID, middleware.TeamPath(tc.Team.Slug, "/finance/funding-phases")), nil
			},
		},
		{
			Name: "SubmitFundingPhaseTool", Label: "Submit an existing draft funding phase for approval", Route: "finance.funding-phases.submit",
			Abilities: []string{"manageFinance"}, Domains: []string{"finance", "investors", "approvals"},
			Fields: map[string]ActionField{"funding_phase_id": intField(true)},
			Execute: func(ctx context.Context, tc Context, args map[string]any) (map[string]any, error) {
				phase, ok, _ := teamModelByID[models.FundingPhase](ctx, tc.Team.ID, argInt64(args, "funding_phase_id"))
				if !ok {
					return safeMapError("The record is unavailable or you do not have permission."), nil
				}
				if err := finance.SubmitFundingRequest(ctx, tc.Team, tc.User, phase.ID, nil); err != nil {
					return safeMapError(err.Error()), nil
				}
				return savedResult(phase.ID, middleware.TeamPath(tc.Team.Slug, "/finance/funding-phases")), nil
			},
		},
		{
			Name: "RecordExternalTransferTool", Label: "Record an external transfer for a farm", Route: "finance.external-transfers.store",
			Abilities: []string{"manageFinance"}, Domains: []string{"finance"},
			Fields: map[string]ActionField{
				"farm_id":                    intField(true),
				"production_cycle_id":        intField(false),
				"budget_id":                  intField(false),
				"funding_phase_id":           intField(false),
				"investor_agreement_id":      intField(false),
				"expense_id":                 intField(false),
				"direction":                  strField(true, enums.ExternalTransferDirectionStringValues()...),
				"transfer_type":              strField(true),
				"status":                     strField(false, enums.ExternalTransferStatusStringValues()...),
				"investor_visibility_status": strField(false, enums.InvestorVisibilityStatusStringValues()...),
				"counterparty_name":          strField(false),
				"reference":                  strField(false),
				"amount":                     moneyField(true),
				"transferred_on":             dateField(true),
				"notes":                      strField(false),
			},
			Execute: func(ctx context.Context, tc Context, args map[string]any) (map[string]any, error) {
				if _, ok, _ := teamModelByID[models.Farm](ctx, tc.Team.ID, argInt64(args, "farm_id")); !ok {
					return safeMapError("The record is unavailable or you do not have permission."), nil
				}
				amt, ok := argMoneyMinor(args, "amount", false)
				if !ok {
					return safeMapError("amount must be a positive decimal amount."), nil
				}
				d, ok := argDate(args, "transferred_on")
				if !ok {
					return safeMapError("transferred_on must use YYYY-MM-DD format."), nil
				}
				tr, err := finance.RecordExternalTransfer(ctx, tc.Team, tc.User, finance.RecordExternalTransferInput{
					FarmID:                   argInt64(args, "farm_id"),
					ProductionCycleID:        argInt64Ptr(args, "production_cycle_id"),
					BudgetID:                 argInt64Ptr(args, "budget_id"),
					FundingPhaseID:           argInt64Ptr(args, "funding_phase_id"),
					InvestorAgreementID:      argInt64Ptr(args, "investor_agreement_id"),
					ExpenseID:                argInt64Ptr(args, "expense_id"),
					Direction:                argString(args, "direction"),
					TransferType:             argString(args, "transfer_type"),
					Status:                   argString(args, "status"),
					InvestorVisibilityStatus: argString(args, "investor_visibility_status"),
					CounterpartyName:         argStringPtr(args, "counterparty_name"),
					Reference:                argStringPtr(args, "reference"),
					AmountMinor:              amt,
					TransferredOn:            d,
					Notes:                    argStringPtr(args, "notes"),
				})
				if err != nil {
					return safeMapError(err.Error()), nil
				}
				return savedResult(tr.ID, middleware.TeamPath(tc.Team.Slug, "/finance/external-transfers")), nil
			},
		},
		{
			Name: "ReconcileExternalTransferTool", Label: "Record a reconciliation for an external transfer", Route: "finance.external-transfers.reconciliations.store",
			Abilities: []string{"manageFinance"}, Domains: []string{"finance"},
			Fields: map[string]ActionField{
				"external_transfer_id": intField(true),
				"status":               strField(true, enums.TransferReconciliationStatusStringValues()...),
				"reconciled_amount":    moneyField(true),
				"reconciled_at":        dtField(false),
				"notes":                strField(false),
			},
			Execute: func(ctx context.Context, tc Context, args map[string]any) (map[string]any, error) {
				amt, ok := argMoneyMinor(args, "reconciled_amount", true)
				if !ok {
					return safeMapError("reconciled_amount must be a valid decimal amount."), nil
				}
				recAt, _ := argTimePtr(args, "reconciled_at")
				rec, err := finance.ReconcileExternalTransfer(ctx, tc.Team, tc.User, argInt64(args, "external_transfer_id"), finance.ReconcileExternalTransferInput{
					Status:                argString(args, "status"),
					ReconciledAmountMinor: amt,
					ReconciledAt:          recAt,
					Notes:                 argStringPtr(args, "notes"),
				})
				if err != nil {
					return safeMapError(err.Error()), nil
				}
				return savedResult(rec.ID, middleware.TeamPath(tc.Team.Slug, "/finance/external-transfers")), nil
			},
		},
		{
			Name: "UpdateFinanceCurrencyTool", Label: "Change the workspace default finance currency using a three-letter currency code", Route: "finance.settings.currency.update",
			Abilities: []string{"manageFinance"}, Domains: []string{"finance"},
			Fields: map[string]ActionField{"currency": strField(true)},
			Execute: func(ctx context.Context, tc Context, args map[string]any) (map[string]any, error) {
				cur, err := support.NormalizeCurrency(argString(args, "currency"), "")
				if err != nil {
					return safeMapError(err.Error()), nil
				}
				if _, err := teams.UpdateTeamSetting(ctx, &tc.Team, &tc.User, "finance", "default_currency", map[string]any{"currency": cur}, nil); err != nil {
					return safeMapError(err.Error()), nil
				}
				return savedResult(cur, middleware.TeamPath(tc.Team.Slug, "/finance")), nil
			},
		},
		{
			Name: "RecordHarvestTool", Label: "Record a crop, livestock, or aquaculture harvest", Route: "harvests.store",
			Abilities: []string{"manageHarvests"}, Domains: []string{"harvests"},
			Fields: map[string]ActionField{
				"farm_id":                    intField(true),
				"production_unit_id":         intField(false),
				"production_cycle_id":        intField(false),
				"commodity_id":               intField(true),
				"investor_agreement_id":      intField(false),
				"harvested_on":               dateField(true),
				"stage":                      strField(true, enums.HarvestStageStringValues()...),
				"sequence_number":            intField(true),
				"quantity":                   numField(true),
				"quantity_unit":              strField(true),
				"quality_notes":              strField(false),
				"labour_cost":                moneyField(false),
				"status":                     strField(false, enums.HarvestRecordStatusStringValues()...),
				"investor_visibility_status": strField(false, enums.InvestorVisibilityStatusStringValues()...),
				"notes":                      strField(false),
			},
			Execute: func(ctx context.Context, tc Context, args map[string]any) (map[string]any, error) {
				if _, ok, _ := teamModelByID[models.Farm](ctx, tc.Team.ID, argInt64(args, "farm_id")); !ok {
					return safeMapError("The record is unavailable or you do not have permission."), nil
				}
				d, ok := argDate(args, "harvested_on")
				if !ok {
					return safeMapError("harvested_on must use YYYY-MM-DD format."), nil
				}
				qty := argNumericPtr(args, "quantity")
				if qty == nil {
					return safeMapError("A valid quantity is required."), nil
				}
				labourMinor, _ := argMoneyMinor(args, "labour_cost", true)
				h, err := harvests.RecordHarvest(ctx, tc.Team, tc.User, harvests.RecordHarvestInput{
					FarmID:                   argInt64(args, "farm_id"),
					ProductionUnitID:         argInt64Ptr(args, "production_unit_id"),
					ProductionCycleID:        argInt64Ptr(args, "production_cycle_id"),
					CommodityID:              argInt64(args, "commodity_id"),
					InvestorAgreementID:      argInt64Ptr(args, "investor_agreement_id"),
					HarvestedOn:              d,
					Stage:                    enums.HarvestStage(argString(args, "stage")),
					SequenceNumber:           argInt64(args, "sequence_number"),
					Quantity:                 *qty,
					QuantityUnit:             argString(args, "quantity_unit"),
					QualityNotes:             argStringPtr(args, "quality_notes"),
					LabourCostMinor:          labourMinor,
					Status:                   enums.HarvestRecordStatus(argString(args, "status")),
					InvestorVisibilityStatus: enums.InvestorVisibilityStatus(argString(args, "investor_visibility_status")),
					Notes:                    argStringPtr(args, "notes"),
				}, nil, nil)
				if err != nil {
					return safeMapError(err.Error()), nil
				}
				return savedResult(h.ID, middleware.TeamPath(tc.Team.Slug, "/harvests")), nil
			},
		},
		{
			Name: "RecordHarvestSaleTool", Label: "Record a sale of a harvest and recalculate linked investor recovery", Route: "harvests.sales.store",
			Abilities: []string{"manageFinance"}, Domains: []string{"harvests", "finance"},
			Fields: map[string]ActionField{
				"harvest_record_id":          intField(true),
				"investor_agreement_id":      intField(false),
				"sold_on":                    dateField(true),
				"buyer_name":                 strField(true),
				"quantity":                   numField(true),
				"quantity_unit":              strField(true),
				"unit_price":                 moneyField(true),
				"gross_amount":               moneyField(true),
				"deduction_amount":           moneyField(false),
				"payment_status":             strField(true, enums.SalePaymentStatusStringValues()...),
				"reference":                  strField(false),
				"investor_visibility_status": strField(false, enums.InvestorVisibilityStatusStringValues()...),
				"notes":                      strField(false),
			},
			Execute: func(ctx context.Context, tc Context, args map[string]any) (map[string]any, error) {
				if _, ok, _ := teamModelByID[models.HarvestRecord](ctx, tc.Team.ID, argInt64(args, "harvest_record_id")); !ok {
					return safeMapError("The record is unavailable or you do not have permission."), nil
				}
				d, ok := argDate(args, "sold_on")
				if !ok {
					return safeMapError("sold_on must use YYYY-MM-DD format."), nil
				}
				qty := argNumericPtr(args, "quantity")
				if qty == nil {
					return safeMapError("A valid quantity is required."), nil
				}
				unitPrice, ok := argMoneyMinor(args, "unit_price", false)
				if !ok {
					return safeMapError("unit_price must be a positive decimal amount."), nil
				}
				gross, ok := argMoneyMinor(args, "gross_amount", false)
				if !ok {
					return safeMapError("gross_amount must be a positive decimal amount."), nil
				}
				deduction, _ := argMoneyMinor(args, "deduction_amount", true)
				net := gross - deduction
				if net < 0 {
					net = 0
				}
				sale, err := harvests.RecordSale(ctx, tc.Team, tc.User, harvests.RecordSaleInput{
					HarvestRecordID:          argInt64(args, "harvest_record_id"),
					InvestorAgreementID:      argInt64Ptr(args, "investor_agreement_id"),
					SoldOn:                   d,
					BuyerName:                argString(args, "buyer_name"),
					Quantity:                 *qty,
					QuantityUnit:             argString(args, "quantity_unit"),
					UnitPriceMinor:           unitPrice,
					GrossAmountMinor:         gross,
					DeductionAmountMinor:     deduction,
					NetAmountMinor:           net,
					PaymentStatus:            enums.SalePaymentStatus(argString(args, "payment_status")),
					Reference:                argStringPtr(args, "reference"),
					InvestorVisibilityStatus: enums.InvestorVisibilityStatus(argString(args, "investor_visibility_status")),
					Notes:                    argStringPtr(args, "notes"),
				}, nil, nil)
				if err != nil {
					return safeMapError(err.Error()), nil
				}
				return savedResult(sale.ID, middleware.TeamPath(tc.Team.Slug, "/harvests")), nil
			},
		},
		{
			Name: "CreateInvestorAgreementTool", Label: "Create a farm investment agreement for a workspace investor", Route: "investors.agreements.store",
			Abilities: []string{"manageInvestorAgreements"}, Domains: []string{"investors"},
			Fields: map[string]ActionField{
				"investor_id":                      intField(true),
				"farm_id":                          intField(true),
				"production_cycle_id":              intField(false),
				"title":                            strField(true),
				"status":                           strField(false, enums.InvestorAgreementStatusStringValues()...),
				"currency":                         strField(false),
				"amount_committed":                 moneyField(true),
				"amount_funded":                    moneyField(false),
				"capital_recovery_rule":            strField(false, enums.CapitalRecoveryRuleStringValues()...),
				"investor_profit_share_percentage": intField(true),
				"farm_profit_share_percentage":     intField(true),
				"funding_model":                    strField(false),
				"role_responsibilities":            strField(false),
				"public_notes":                     strField(false),
				"internal_notes":                   strField(false),
				"starts_on":                        dateField(false),
				"ends_on":                          dateField(false),
				"signed_at":                        dateField(false),
			},
			Execute: func(ctx context.Context, tc Context, args map[string]any) (map[string]any, error) {
				plan, err := teams.ResolveWorkspacePlan(ctx, &models.Team{ID: tc.Team.ID})
				if err != nil {
					return safeMapError("Unable to verify workspace plan right now. Please try again."), nil
				}
				if !plan.AllowsInvestorMode() {
					return safeMapError("Investor agreements require the Investor / Pilot plan."), nil
				}
				if _, ok, _ := teamModelByID[models.Farm](ctx, tc.Team.ID, argInt64(args, "farm_id")); !ok {
					return safeMapError("The record is unavailable or you do not have permission."), nil
				}
				committed, ok := argMoneyMinor(args, "amount_committed", false)
				if !ok {
					return safeMapError("amount_committed must be a positive decimal amount."), nil
				}
				funded, _ := argMoneyMinor(args, "amount_funded", true)
				cur, _ := finance.ResolveTeamFinanceCurrency(ctx, tc.Team)
				if c := argString(args, "currency"); c != "" {
					if norm, err := support.NormalizeCurrency(c, cur); err == nil {
						cur = norm
					}
				}
				starts, _ := argDatePtr(args, "starts_on")
				ends, _ := argDatePtr(args, "ends_on")
				signed, _ := argTimePtr(args, "signed_at")
				ag, err := investors.CreateInvestorAgreement(ctx, tc.Team, tc.User, investors.CreateAgreementInput{
					InvestorID:                    argInt64(args, "investor_id"),
					FarmID:                        argInt64(args, "farm_id"),
					ProductionCycleID:             argInt64Ptr(args, "production_cycle_id"),
					Title:                         argString(args, "title"),
					Status:                        enums.InvestorAgreementStatus(argString(args, "status")),
					Currency:                      cur,
					AmountCommittedMinor:          committed,
					AmountFundedMinor:             funded,
					CapitalRecoveryRule:           enums.CapitalRecoveryRule(argString(args, "capital_recovery_rule")),
					InvestorProfitSharePercentage: argInt64(args, "investor_profit_share_percentage"),
					FarmProfitSharePercentage:     argInt64(args, "farm_profit_share_percentage"),
					FundingModel:                  argStringPtr(args, "funding_model"),
					RoleResponsibilities:          argStringPtr(args, "role_responsibilities"),
					PublicNotes:                   argStringPtr(args, "public_notes"),
					InternalNotes:                 argStringPtr(args, "internal_notes"),
					StartsOn:                      starts,
					EndsOn:                        ends,
					SignedAt:                      signed,
				}, nil, nil)
				if err != nil {
					if errors.Is(err, investors.ErrForbidden) {
						return safeMapError("Investor agreements require the Investor / Pilot plan."), nil
					}
					return safeMapError(err.Error()), nil
				}
				return savedResult(ag.ID, middleware.TeamPath(tc.Team.Slug, "/investors")), nil
			},
		},
		{
			Name: "UpdateInvestorAgreementTool", Label: "Edit an investor agreement or its terms", Route: "investors.agreements.update",
			Abilities: []string{"manageInvestorAgreements"}, Domains: []string{"investors"},
			Fields: map[string]ActionField{
				"investor_agreement_id":            intField(true),
				"production_cycle_id":              intField(false),
				"title":                            strField(true),
				"status":                           strField(true, enums.InvestorAgreementStatusStringValues()...),
				"currency":                         strField(false),
				"amount_committed":                 moneyField(true),
				"amount_funded":                    moneyField(false),
				"capital_recovery_rule":            strField(true, enums.CapitalRecoveryRuleStringValues()...),
				"investor_profit_share_percentage": intField(true),
				"farm_profit_share_percentage":     intField(true),
				"funding_model":                    strField(false),
				"role_responsibilities":            strField(false),
				"public_notes":                     strField(false),
				"internal_notes":                   strField(false),
				"starts_on":                        dateField(false),
				"ends_on":                          dateField(false),
				"signed_at":                        dateField(false),
			},
			Execute: func(ctx context.Context, tc Context, args map[string]any) (map[string]any, error) {
				ag, ok, _ := teamModelByID[models.InvestorAgreement](ctx, tc.Team.ID, argInt64(args, "investor_agreement_id"))
				if !ok {
					return safeMapError("The record is unavailable or you do not have permission."), nil
				}
				committed, ok := argMoneyMinor(args, "amount_committed", false)
				if !ok {
					return safeMapError("amount_committed must be a positive decimal amount."), nil
				}
				funded, _ := argMoneyMinor(args, "amount_funded", true)
				cur := ag.Currency
				if c := argString(args, "currency"); c != "" {
					if norm, err := support.NormalizeCurrency(c, cur); err == nil {
						cur = norm
					}
				}
				starts, _ := argDatePtr(args, "starts_on")
				ends, _ := argDatePtr(args, "ends_on")
				signed, _ := argTimePtr(args, "signed_at")
				updated, err := investors.UpdateInvestorAgreement(ctx, tc.Team, ag.ID, tc.User, investors.UpdateAgreementInput{
					ProductionCycleID:             argInt64Ptr(args, "production_cycle_id"),
					Title:                         argString(args, "title"),
					Status:                        enums.InvestorAgreementStatus(argString(args, "status")),
					Currency:                      cur,
					AmountCommittedMinor:          committed,
					UpdateAmountFunded:            argHasKey(args, "amount_funded"),
					AmountFundedMinor:             funded,
					CapitalRecoveryRule:           enums.CapitalRecoveryRule(argString(args, "capital_recovery_rule")),
					InvestorProfitSharePercentage: argInt64(args, "investor_profit_share_percentage"),
					FarmProfitSharePercentage:     argInt64(args, "farm_profit_share_percentage"),
					FundingModel:                  argStringPtr(args, "funding_model"),
					RoleResponsibilities:          argStringPtr(args, "role_responsibilities"),
					PublicNotes:                   argStringPtr(args, "public_notes"),
					InternalNotes:                 argStringPtr(args, "internal_notes"),
					StartsOn:                      starts,
					EndsOn:                        ends,
					SignedAt:                      signed,
				})
				if err != nil {
					return safeMapError(err.Error()), nil
				}
				return savedResult(updated.ID, middleware.TeamPath(tc.Team.Slug, "/investors")), nil
			},
		},
		{
			Name: "PostInvestorCommentTool", Label: "Post a comment on an investor agreement or one of its records", Route: "investor-comments.store",
			Abilities: []string{"manageInvestorAgreements", "viewInvestorPortal"}, Domains: []string{"investors", "approvals"},
			Fields: map[string]ActionField{
				"investor_agreement_id": intField(true),
				"body":                  strField(true),
				"subject_type":          strField(false),
				"subject_id":            intField(false),
			},
			Execute: func(ctx context.Context, tc Context, args map[string]any) (map[string]any, error) {
				ag, ok, _ := teamModelByID[models.InvestorAgreement](ctx, tc.Team.ID, argInt64(args, "investor_agreement_id"))
				if !ok {
					return safeMapError("The record is unavailable or you do not have permission."), nil
				}
				canManage, _ := tc.allows(ctx, "manageInvestorAgreements")
				if !canManage && ag.InvestorID != tc.User.ID {
					return safeMapError("The record is unavailable or you do not have permission."), nil
				}
				subject, err := investors.FindCommentSubject(ctx, tc.Team, ag, tc.User, argStringPtr(args, "subject_type"), argInt64Ptr(args, "subject_id"))
				if err != nil {
					return safeMapError("The record is unavailable or you do not have permission."), nil
				}
				comment, err := investors.RecordInvestorComment(ctx, tc.Team, ag, tc.User, argString(args, "body"), subject)
				if err != nil {
					return safeMapError(err.Error()), nil
				}
				return savedResult(comment.ID, middleware.TeamPath(tc.Team.Slug, "/investors")), nil
			},
		},
		{
			Name: "UpdateInvestorApprovalSettingsTool", Label: "Update the approval threshold or categories requiring investor approval. Omit currency and category IDs to keep their current values. An explicit empty category list clears the category selection", Route: "investors.approval-settings.update",
			Abilities: []string{"manageApprovalRequests"}, Domains: []string{"approvals", "investors"},
			Fields: map[string]ActionField{
				"currency":                      strField(false),
				"threshold_amount":              moneyField(true),
				"required_expense_category_ids": idsField(false),
				"reason":                        strField(false),
			},
			Execute: func(ctx context.Context, tc Context, args map[string]any) (map[string]any, error) {
				amt, ok := argMoneyMinor(args, "threshold_amount", true)
				if !ok {
					return safeMapError("threshold_amount must be a valid decimal amount."), nil
				}
				cur := argString(args, "currency")
				if cur == "" {
					cur, _ = finance.ResolveTeamFinanceCurrency(ctx, tc.Team)
				}
				rule, err := investors.UpdateApprovalSettings(ctx, tc.Team, tc.User, cur, amt, argStringPtr(args, "reason"))
				if err != nil {
					return safeMapError(err.Error()), nil
				}
				if argHasKey(args, "required_expense_category_ids") {
					selected := argIDs(args, "required_expense_category_ids")
					cats, _ := model.Query[models.ExpenseCategory]().WhereEq("team_id", tc.Team.ID).Get(ctx)
					selectedSet := make(map[int64]bool, len(selected))
					for _, id := range selected {
						selectedSet[id] = true
					}
					for _, c := range cats {
						want := selectedSet[c.ID]
						if c.RequiresInvestorApproval != want {
							_, _ = investors.UpdateExpenseCategoryInvestorApproval(ctx, tc.Team, c, tc.User, want, argStringPtr(args, "reason"))
						}
					}
				}
				return savedResult(rule.ID, middleware.TeamPath(tc.Team.Slug, "/investors")), nil
			},
		},
		{
			Name: "DecideWorkspaceApprovalTool", Label: "Review an approval request as a workspace manager. Use ListPendingApprovalsTool first and copy its review token. Funding release decisions are made by the assigned investor", Route: "investors.approvals.decisions.store",
			Abilities: []string{"manageApprovalRequests"}, Domains: []string{"approvals"},
			Fields: map[string]ActionField{
				"approval_request_id": intField(true),
				"status":              strField(true),
				"review_token":        strField(true),
				"approved_amount":     strField(false),
				"decision_comment":    strField(false),
			},
			Execute: func(ctx context.Context, tc Context, args map[string]any) (map[string]any, error) {
				var approvedMinor *int64
				if s := argString(args, "approved_amount"); s != "" {
					m, ok := parsePositiveMinorAmount(s)
					if !ok {
						return safeMapError("approved_amount must be a positive decimal amount."), nil
					}
					approvedMinor = &m
				}
				dec, err := investors.DecideApprovalRequest(
					ctx, tc.Team, argInt64(args, "approval_request_id"), tc.User,
					enums.ApprovalRequestStatus(argString(args, "status")),
					approvedMinor, argStringPtr(args, "decision_comment"), argStringPtr(args, "review_token"),
				)
				if err != nil {
					if errors.Is(err, investors.ErrForbidden) {
						return safeMapError("Funding release decisions can only be made by the assigned investor, or you do not have permission to decide this approval request."), nil
					}
					return safeMapError(err.Error()), nil
				}
				return savedResult(dec.ID, middleware.TeamPath(tc.Team.Slug, "/investors/approvals")), nil
			},
		},
		exportActionDef("GenerateFieldDiaryExportTool", "Queue a Field Diary spreadsheet export", "activity-exports.store", []string{"manageFarmOperations"}, []string{"reports", "field_work"}, "activity_log_xlsx", "/field-diary/exports", map[string]ActionField{
			"period_start": dateField(true), "period_end": dateField(true), "farm_id": intField(true),
			"production_unit_id": intField(false), "commodity_id": intField(false), "funding_phase_id": intField(false), "activity_type": strField(false),
		}),
		exportActionDef("GenerateBudgetExportTool", "Queue a budget variance spreadsheet export", "finance.budget-exports.store", []string{"manageFinance"}, []string{"reports", "finance"}, "budget_variance_xlsx", "/finance/budgets", map[string]ActionField{
			"budget_id": intField(true), "period_start": dateField(true), "period_end": dateField(true),
		}),
		exportActionDef("GenerateHarvestExportTool", "Queue a harvest spreadsheet export", "harvests.exports.store", []string{"manageHarvests"}, []string{"reports", "harvests"}, "harvest_xlsx", "/harvests/exports", map[string]ActionField{
			"period_start": dateField(true), "period_end": dateField(true), "farm_id": intField(true),
			"commodity_id": intField(false), "production_cycle_id": intField(false), "production_unit_id": intField(false),
		}),
		exportActionDef("GenerateSalesExportTool", "Queue a sales spreadsheet export", "harvests.sales.exports.store", []string{"manageFinance"}, []string{"reports", "harvests", "finance"}, "sales_xlsx", "/harvests/sales/exports", map[string]ActionField{
			"period_start": dateField(true), "period_end": dateField(true), "farm_id": intField(true),
			"commodity_id": intField(false), "production_cycle_id": intField(false), "payment_status": strField(false, enums.SalePaymentStatusStringValues()...),
		}),
		exportActionDef("GenerateDistributionExportTool", "Queue an investor distribution spreadsheet export", "harvests.distributions.exports.store", []string{"manageFinance"}, []string{"reports", "harvests", "finance"}, "distribution_xlsx", "/harvests/distributions/exports", map[string]ActionField{
			"period_start": dateField(true), "period_end": dateField(true), "farm_id": intField(true),
			"production_cycle_id": intField(false), "investor_agreement_id": intField(false), "status": strField(false, enums.DistributionStatusStringValues()...),
		}),
		exportActionDef("GenerateInvestorStatementTool", "Queue a PDF investor statement for the selected period", "investor-statements.store", []string{"viewInvestorPortal"}, []string{"reports", "investors"}, "investor_statement_pdf", "/investor-portal", map[string]ActionField{
			"investor_agreement_id": intField(true), "period_start": dateField(true), "period_end": dateField(true), "include_summary": boolField(false),
		}),
		{
			Name: "GenerateFarmSummaryTool", Label: "Queue an investor progress, weekly, risk decision or WhatsApp intake summary", Route: "ai-summaries.store",
			Abilities: []string{"manageFarmOperations", "manageInvestorAgreements"}, Domains: []string{"reports", "investors", "field_work"},
			Fields: map[string]ActionField{
				"type":                strField(false),
				"agreement_id":        intField(false),
				"farm_id":             intField(false),
				"production_cycle_id": intField(false),
				"whatsapp_intake_id":  intField(false),
				"input_text":          strField(false),
			},
			Execute: func(ctx context.Context, tc Context, args map[string]any) (map[string]any, error) {
				plan, err := teams.ResolveWorkspacePlan(ctx, &models.Team{ID: tc.Team.ID})
				if err != nil {
					return safeMapError("Unable to verify workspace plan right now. Please try again."), nil
				}
				if !plan.AllowsAiSummaries() {
					return safeMapError("AI summaries require the Investor / Pilot plan."), nil
				}
				sumType := argString(args, "type")
				if sumType == "" {
					sumType = "weekly"
				}
				requiredPerm := "manageFarmOperations"
				if sumType == "investor_progress" {
					requiredPerm = "manageInvestorAgreements"
				}
				allowed, err := tc.allows(ctx, requiredPerm)
				if err != nil {
					return safeMapError("Unable to verify permissions right now. Please try again."), nil
				}
				if !allowed {
					return safeMapError("You do not have permission for this operation."), nil
				}
				agreementID := argInt64Ptr(args, "agreement_id")
				if agreementID != nil {
					if _, ok, _ := teamModelByID[models.InvestorAgreement](ctx, tc.Team.ID, *agreementID); !ok {
						return safeMapError("The record is unavailable or you do not have permission."), nil
					}
				}
				farmID := argInt64Ptr(args, "farm_id")
				if farmID != nil {
					if _, ok, _ := teamModelByID[models.Farm](ctx, tc.Team.ID, *farmID); !ok {
						return safeMapError("The record is unavailable or you do not have permission."), nil
					}
				}
				cycleID := argInt64Ptr(args, "production_cycle_id")
				if cycleID != nil {
					cycle, ok, _ := teamModelByID[models.ProductionCycle](ctx, tc.Team.ID, *cycleID)
					if !ok || (farmID != nil && cycle.FarmID != *farmID) {
						return safeMapError("The record is unavailable or you do not have permission."), nil
					}
				}
				intakeID := argInt64Ptr(args, "whatsapp_intake_id")
				if intakeID != nil {
					if _, ok, _ := teamModelByID[models.WhatsappIntake](ctx, tc.Team.ID, *intakeID); !ok {
						return safeMapError("The record is unavailable or you do not have permission."), nil
					}
				}
				summary := models.AiSummary{
					TeamID:              tc.Team.ID,
					InvestorAgreementID: agreementID,
					FarmID:              farmID,
					ProductionCycleID:   cycleID,
					WhatsappIntakeID:    intakeID,
					RequestedByID:       &tc.User.ID,
					Type:                sumType,
					Status:              "pending",
					InputText:           argStringPtr(args, "input_text"),
				}
				if err := model.Create(ctx, &summary); err != nil {
					return safeMapError(err.Error()), nil
				}
				if OnSummaryRequested != nil {
					_ = OnSummaryRequested(ctx, summary.ID)
				}
				return savedResult(summary.ID, middleware.TeamPath(tc.Team.Slug, "/ai-summaries")), nil
			},
		},
		{
			Name: "ReviewFarmSummaryTool", Label: "Save reviewed text for a generated summary", Route: "ai-summaries.review",
			Abilities: []string{"manageFarmOperations", "manageInvestorAgreements"}, Domains: []string{"reports", "investors", "field_work"},
			Fields: map[string]ActionField{
				"ai_summary_id": intField(true),
				"action":        strField(true),
				"final_text":    strField(false),
			},
			Execute: func(ctx context.Context, tc Context, args map[string]any) (map[string]any, error) {
				summary, ok, _ := teamModelByID[models.AiSummary](ctx, tc.Team.ID, argInt64(args, "ai_summary_id"))
				if !ok {
					return safeMapError("The record is unavailable or you do not have permission."), nil
				}
				now := time.Now().UTC()
				updates := map[string]any{"reviewed_by_id": tc.User.ID, "reviewed_at": now}
				if action := argString(args, "action"); action == "reject" {
					updates["status"] = "rejected"
				} else {
					updates["status"] = "reviewed"
				}
				if ft := argStringPtr(args, "final_text"); ft != nil {
					updates["final_text"] = *ft
				}
				if err := model.Update(ctx, &summary, updates); err != nil {
					return safeMapError(err.Error()), nil
				}
				return savedResult(summary.ID, middleware.TeamPath(tc.Team.Slug, "/ai-summaries")), nil
			},
		},
		{
			Name: "PublishInvestorSummaryTool", Label: "Publish a reviewed investor progress summary", Route: "ai-summaries.publish",
			Abilities: []string{"manageInvestorAgreements"}, Domains: []string{"reports", "investors"},
			Fields: map[string]ActionField{"ai_summary_id": intField(true)},
			Execute: func(ctx context.Context, tc Context, args map[string]any) (map[string]any, error) {
				summary, ok, _ := teamModelByID[models.AiSummary](ctx, tc.Team.ID, argInt64(args, "ai_summary_id"))
				if !ok || summary.Type != "investor_progress" || summary.Status != "reviewed" {
					return safeMapError("Only reviewed investor progress summaries can be published."), nil
				}
				now := time.Now().UTC()
				if err := model.Update(ctx, &summary, map[string]any{"status": "published", "published_by_id": tc.User.ID, "published_at": now}); err != nil {
					return safeMapError(err.Error()), nil
				}
				return savedResult(summary.ID, middleware.TeamPath(tc.Team.Slug, "/ai-summaries")), nil
			},
		},
		{
			Name: "WithdrawInvestorSummaryTool", Label: "Withdraw a published investor progress summary", Route: "ai-summaries.withdraw",
			Abilities: []string{"manageInvestorAgreements"}, Domains: []string{"reports", "investors"},
			Fields: map[string]ActionField{"ai_summary_id": intField(true)},
			Execute: func(ctx context.Context, tc Context, args map[string]any) (map[string]any, error) {
				summary, ok, _ := teamModelByID[models.AiSummary](ctx, tc.Team.ID, argInt64(args, "ai_summary_id"))
				if !ok || summary.Status != "published" {
					return safeMapError("Only published investor summaries can be withdrawn."), nil
				}
				if err := model.Update(ctx, &summary, map[string]any{"status": "withdrawn"}); err != nil {
					return safeMapError(err.Error()), nil
				}
				return savedResult(summary.ID, middleware.TeamPath(tc.Team.Slug, "/ai-summaries")), nil
			},
		},
		{
			Name: "RenameWorkspaceTool", Label: "Change the workspace name", Route: "teams.update",
			Abilities: []string{"update"}, Domains: []string{"general"},
			Fields: map[string]ActionField{"name": strField(true)},
			Execute: func(ctx context.Context, tc Context, args map[string]any) (map[string]any, error) {
				name := argString(args, "name")
				if teams.IsReservedTeamName(name) {
					return safeMapError("This team name is reserved and cannot be used."), nil
				}
				oldSlug := tc.Team.Slug
				updated, err := teams.UpdateTeam(ctx, &tc.Team, name)
				if err != nil {
					return safeMapError(err.Error()), nil
				}
				res := savedResult(updated.ID, "/settings/teams/"+updated.Slug)
				if updated.Slug != oldSlug {
					res["workspace_redirect"] = "/settings/teams/" + updated.Slug
				}
				return res, nil
			},
		},
		{
			Name: "InviteWorkspaceMemberTool", Label: "Invite someone by email or phone and grant a workspace role", Route: "teams.invitations.store",
			Abilities: []string{"inviteMember"}, Domains: []string{"general"},
			Fields: map[string]ActionField{"email": strField(false), "phone": strField(false), "role": strField(true)},
			Execute: func(ctx context.Context, tc Context, args map[string]any) (map[string]any, error) {
				role := enums.TeamRole(argString(args, "role"))
				if !teams.EnsureTeamRoleAssignable(role) {
					return safeMapError("Please choose a valid assignable team role."), nil
				}
				if role == enums.TeamRoleInvestor {
					plan, err := teams.ResolveWorkspacePlan(ctx, &models.Team{ID: tc.Team.ID})
					if err != nil {
						return safeMapError("Unable to verify workspace plan right now. Please try again."), nil
					}
					if !plan.AllowsInvestorMode() {
						return safeMapError("Inviting investors requires the Investor / Pilot plan."), nil
					}
				}
				email := argStringPtr(args, "email")
				phone := argStringPtr(args, "phone")
				inv, err := teams.CreateTeamInvitation(ctx, &tc.Team, &tc.User, teams.CreateInvitationInput{
					Email: email,
					Phone: phone,
					Role:  role,
				})
				if err != nil {
					var vErr *teams.ValidationError
					if errors.As(err, &vErr) {
						return safeMapError(vErr.Message), nil
					}
					return safeMapError(err.Error()), nil
				}
				return savedResult(inv.Code, "/settings/teams/"+tc.Team.Slug), nil
			},
		},
		{
			Name: "CancelWorkspaceInvitationTool", Label: "Cancel an outstanding workspace invitation", Route: "teams.invitations.destroy",
			Abilities: []string{"cancelInvitation"}, Domains: []string{"general"},
			Fields: map[string]ActionField{"invitation_code": strField(true)},
			Execute: func(ctx context.Context, tc Context, args map[string]any) (map[string]any, error) {
				inv, err := model.Query[models.TeamInvitation]().
					WhereEq("team_id", tc.Team.ID).
					WhereEq("code", argString(args, "invitation_code")).
					First(ctx)
				if err != nil {
					return safeMapError("The record is unavailable or you do not have permission."), nil
				}
				if err := model.Delete(ctx, &inv); err != nil {
					return safeMapError(err.Error()), nil
				}
				return savedResult(inv.Code, "/settings/teams/"+tc.Team.Slug), nil
			},
		},
		{
			Name: "UpdateWorkspaceMemberRoleTool", Label: "Change a workspace member's role", Route: "teams.members.update",
			Abilities: []string{"updateMember"}, Domains: []string{"general"},
			Fields: map[string]ActionField{"member_id": intField(true), "role": strField(true), "reason": strField(false)},
			Execute: func(ctx context.Context, tc Context, args map[string]any) (map[string]any, error) {
				role := enums.TeamRole(argString(args, "role"))
				if !teams.EnsureTeamRoleAssignable(role) {
					return safeMapError("Please choose a valid assignable team role."), nil
				}
				member, err := model.Query[models.Membership]().With("user").WhereEq("team_id", tc.Team.ID).WhereEq("user_id", argInt64(args, "member_id")).First(ctx)
				if err != nil {
					return safeMapError("The record is unavailable or you do not have permission."), nil
				}
				if member.Role == enums.TeamRoleOwner.String() {
					return safeMapError("The workspace owner's role cannot be changed here."), nil
				}
				if role == enums.TeamRoleInvestor && member.Role != enums.TeamRoleInvestor.String() {
					plan, err := teams.ResolveWorkspacePlan(ctx, &models.Team{ID: tc.Team.ID})
					if err != nil {
						return safeMapError("Unable to verify workspace plan right now. Please try again."), nil
					}
					if !plan.AllowsInvestorMode() {
						return safeMapError("Assigning the investor role requires the Investor / Pilot plan."), nil
					}
				}
				if err := model.Update(ctx, &member, map[string]any{"role": role.String()}); err != nil {
					return safeMapError(err.Error()), nil
				}
				if member.User != nil {
					_ = teams.SyncMembership(ctx, member.User, &tc.Team, role)
				}
				return savedResult(member.UserID, "/settings/teams/"+tc.Team.Slug), nil
			},
		},
		{
			Name: "RemoveWorkspaceMemberTool", Label: "Remove a member from this workspace", Route: "teams.members.destroy",
			Abilities: []string{"removeMember"}, Domains: []string{"general"},
			Fields: map[string]ActionField{"member_id": intField(true), "reason": strField(false)},
			Execute: func(ctx context.Context, tc Context, args map[string]any) (map[string]any, error) {
				member, err := model.Query[models.Membership]().With("user").WhereEq("team_id", tc.Team.ID).WhereEq("user_id", argInt64(args, "member_id")).First(ctx)
				if err != nil {
					return safeMapError("The record is unavailable or you do not have permission."), nil
				}
				if member.Role == enums.TeamRoleOwner.String() {
					return safeMapError("The workspace owner cannot be removed."), nil
				}
				if err := model.Delete(ctx, &member); err != nil {
					return safeMapError(err.Error()), nil
				}
				if member.User != nil {
					_ = teams.RemoveMembership(ctx, member.User, &tc.Team)
				}
				return savedResult(member.UserID, "/settings/teams/"+tc.Team.Slug), nil
			},
		},
		{
			Name: "UpdateDailyFarmDigestTool", Label: "Enable or disable daily workspace farm digests", Route: "teams.settings.update",
			Abilities: []string{"manageSettings"}, Domains: []string{"general", "field_work"},
			FixedParameters: map[string]string{"settingGroup": "operations", "settingKey": "daily_reminders"},
			Fields: map[string]ActionField{
				"value":  objField(true, map[string]ActionField{"enabled": boolField(true)}),
				"reason": strField(false),
			},
			Execute: func(ctx context.Context, tc Context, args map[string]any) (map[string]any, error) {
				val, _ := args["value"].(map[string]any)
				if _, err := teams.UpdateTeamSetting(ctx, &tc.Team, &tc.User, "operations", "daily_reminders", map[string]any{"enabled": argBool(val, "enabled")}, argStringPtr(args, "reason")); err != nil {
					return safeMapError(err.Error()), nil
				}
				return savedResult("daily_reminders", "/settings/teams/"+tc.Team.Slug), nil
			},
		},
		{
			Name: "UpdateInvestorTransparencyTool", Label: "Enable or disable Investor Transparency Mode", Route: "teams.settings.update",
			Abilities: []string{"manageSettings"}, Domains: []string{"general", "investors"},
			FixedParameters: map[string]string{"settingGroup": teams.InvestorModeSettingGroup, "settingKey": teams.InvestorModeSettingKey},
			Fields: map[string]ActionField{
				"value":  objField(true, map[string]ActionField{"enabled": boolField(true)}),
				"reason": strField(false),
			},
			Execute: func(ctx context.Context, tc Context, args map[string]any) (map[string]any, error) {
				val, _ := args["value"].(map[string]any)
				enabled := argBool(val, "enabled")
				if enabled {
					plan, err := teams.ResolveWorkspacePlan(ctx, &models.Team{ID: tc.Team.ID})
					if err != nil {
						return safeMapError("Unable to verify workspace plan right now. Please try again."), nil
					}
					if !plan.AllowsInvestorMode() {
						return safeMapError("Investor Transparency Mode requires the Investor / Pilot plan."), nil
					}
				}
				if _, err := teams.UpdateTeamSetting(ctx, &tc.Team, &tc.User, teams.InvestorModeSettingGroup, teams.InvestorModeSettingKey, map[string]any{"enabled": enabled}, argStringPtr(args, "reason")); err != nil {
					var vErr *teams.ValidationError
					if errors.As(err, &vErr) {
						return safeMapError(vErr.Message), nil
					}
					return safeMapError(err.Error()), nil
				}
				return savedResult("investor_mode", "/settings/teams/"+tc.Team.Slug), nil
			},
		},
		{
			Name: "MarkNotificationReadTool", Label: "Mark one notification in your workspace inbox as read", Route: "notifications.read",
			Abilities: []string{"view"}, Domains: []string{"general"},
			Fields: map[string]ActionField{"notification_id": intField(true)},
			Execute: func(ctx context.Context, tc Context, args map[string]any) (map[string]any, error) {
				inboxQ, err := notifications.Inbox(ctx, tc.Team, tc.User)
				if err != nil {
					return safeMapError(err.Error()), nil
				}
				notice, err := inboxQ.WhereEq("id", argInt64(args, "notification_id")).First(ctx)
				if err != nil {
					return safeMapError("The record is unavailable or you do not have permission."), nil
				}
				now := time.Now().UTC()
				if err := model.Update(ctx, &notice, map[string]any{"read_at": now}); err != nil {
					return safeMapError(err.Error()), nil
				}
				return savedResult(notice.ID, middleware.TeamPath(tc.Team.Slug, "/notifications")), nil
			},
		},
		{
			Name: "MarkAllNotificationsReadTool", Label: "Mark all notifications in your workspace inbox as read", Route: "notifications.read-all",
			Abilities: []string{"view"}, Domains: []string{"general"},
			Fields: map[string]ActionField{},
			Execute: func(ctx context.Context, tc Context, _ map[string]any) (map[string]any, error) {
				inboxQ, err := notifications.Inbox(ctx, tc.Team, tc.User)
				if err != nil {
					return safeMapError(err.Error()), nil
				}
				rows, err := inboxQ.WhereNull("read_at").Get(ctx)
				if err != nil {
					return safeMapError(err.Error()), nil
				}
				now := time.Now().UTC()
				for i := range rows {
					_ = model.Update(ctx, &rows[i], map[string]any{"read_at": now})
				}
				return map[string]any{"saved": true, "marked_count": len(rows), "url": middleware.TeamPath(tc.Team.Slug, "/notifications")}, nil
			},
		},
		{
			Name: "UpdateNotificationPreferencesTool", Label: "Update your finance and farm operations email preferences. Look up current preferences before changing just one preference", Route: "settings.notifications.update",
			Abilities: []string{"view"}, Domains: []string{"general"},
			Fields: map[string]ActionField{
				"finance_email_enabled":    boolField(true),
				"operations_email_enabled": boolField(true),
			},
			Execute: func(ctx context.Context, tc Context, args map[string]any) (map[string]any, error) {
				fin := argBool(args, "finance_email_enabled")
				ops := argBool(args, "operations_email_enabled")
				if err := model.Update(ctx, &tc.User, map[string]any{
					"finance_email_enabled":    fin,
					"operations_email_enabled": ops,
				}); err != nil {
					return safeMapError(err.Error()), nil
				}
				return savedResult(tc.User.ID, "/settings/notifications"), nil
			},
		},
	}
}

func exportActionDef(name, label, route string, abilities, domains []string, artifactType, urlSuffix string, fields map[string]ActionField) ActionDef {
	return ActionDef{
		Name: name, Label: label, Route: route, Abilities: abilities, Domains: domains, Fields: fields,
		Execute: func(ctx context.Context, tc Context, args map[string]any) (map[string]any, error) {
			start, ok := argDate(args, "period_start")
			if !ok {
				return safeMapError("period_start must use YYYY-MM-DD format."), nil
			}
			end, ok := argDate(args, "period_end")
			if !ok || start.After(end) {
				return safeMapError("period_end must be a valid YYYY-MM-DD date on or after period_start."), nil
			}

			farmID := argInt64(args, "farm_id")
			var agID *int64
			if id := argInt64(args, "investor_agreement_id"); id > 0 {
				ag, ok, _ := teamModelByID[models.InvestorAgreement](ctx, tc.Team.ID, id)
				if !ok {
					return safeMapError("The record is unavailable or you do not have permission."), nil
				}
				if artifactType == "investor_statement_pdf" {
					canManage, _ := tc.allows(ctx, "viewInvestorAgreements")
					role, _ := teamRole(ctx, &tc.User, tc.Team.ID)
					if (!canManage || role == enums.TeamRoleInvestor) && ag.InvestorID != tc.User.ID {
						return safeMapError("The record is unavailable or you do not have permission."), nil
					}
				}
				agID = &ag.ID
				if farmID <= 0 {
					farmID = ag.FarmID
				}
			}
			if bid := argInt64(args, "budget_id"); bid > 0 && farmID <= 0 {
				b, ok, _ := teamModelByID[models.Budget](ctx, tc.Team.ID, bid)
				if !ok {
					return safeMapError("The record is unavailable or you do not have permission."), nil
				}
				farmID = b.FarmID
			}
			if farmID <= 0 {
				return safeMapError("A valid farm_id is required."), nil
			}
			if _, ok, _ := teamModelByID[models.Farm](ctx, tc.Team.ID, farmID); !ok {
				return safeMapError("The record is unavailable or you do not have permission."), nil
			}
			cycleID := argInt64Ptr(args, "production_cycle_id")
			if cycleID != nil {
				cycle, ok, _ := teamModelByID[models.ProductionCycle](ctx, tc.Team.ID, *cycleID)
				if !ok || cycle.FarmID != farmID {
					return safeMapError("The record is unavailable or you do not have permission."), nil
				}
			}

			artifact := models.ReportArtifact{
				TeamID:              tc.Team.ID,
				InvestorAgreementID: agID,
				GeneratedByID:       tc.User.ID,
				FarmID:              farmID,
				ProductionCycleID:   cycleID,
				Type:                artifactType,
				PeriodStart:         start,
				PeriodEnd:           end,
				Document:            strings.ReplaceAll(artifactType, "_", "-") + "-" + start.String() + ".pending",
				Status:              "pending",
			}
			if err := model.Create(ctx, &artifact); err != nil {
				return safeMapError(err.Error()), nil
			}
			if OnReportRequested != nil {
				_ = OnReportRequested(ctx, artifact.ID)
			}
			return savedResult(artifact.ID, middleware.TeamPath(tc.Team.Slug, urlSuffix)), nil
		},
	}
}
