package farmops

import (
	"strconv"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	farmopsact "app/actions/farmops"
	"app/actions/teams"
	"app/enums"
	"app/support"
)

// OnboardingIndex serves GET /{current_team}/onboarding.
func OnboardingIndex(r *web.Request) *web.Response {
	user, team, errResp := resolveTeamContext(r)
	if errResp != nil {
		return errResp
	}
	if resp := canManageFarmOps(r, user, team); resp != nil {
		return resp
	}

	currency, err := farmopsact.ResolveTeamCurrency(r, *team)
	if err != nil {
		return web.Fail(err)
	}
	investorMode, err := teams.ResolveInvestorMode(r, team)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("onboarding/Index", inertia.Props{
		"currency":     currency,
		"investorMode": investorMode,
		"templates":    support.AllFarmTemplates(),
		"options": map[string]any{
			"farmTypes":           enums.FarmTypeOptions(),
			"productionUnitTypes": enums.ProductionUnitTypeOptions(),
			"enterpriseSubtypes":  enums.EnterpriseSubtypeOptions(),
			"cropGrowthStages":    enums.CropGrowthStageOptions(),
		},
	})
}

// OnboardingStore serves POST /{current_team}/onboarding.
func OnboardingStore(r *web.Request) *web.Response {
	user, team, errResp := resolveTeamContext(r)
	if errResp != nil {
		return errResp
	}
	if resp := canManageFarmOps(r, user, team); resp != nil {
		return resp
	}

	data, _, err := parseInputMap(r)
	if err != nil {
		return web.Invalid("farm_name", "Invalid request body.")
	}

	errs := map[string]string{}
	templateKey := mapStringPtr(data, "template_key")
	if templateKey != nil {
		if _, ok := support.FindFarmTemplate(*templateKey); !ok {
			errs["template_key"] = "The selected template key is invalid."
		}
	}

	currency := mapStringPtr(data, "currency")
	if currency != nil && len(*currency) != 3 {
		errs["currency"] = "Currency must be a 3-letter ISO code."
	}

	hasInvestorMode := mapHas(data, "investor_mode")
	investorMode := mapBool(data, "investor_mode")

	farmName := mapString(data, "farm_name")
	if farmName == "" {
		errs["farm_name"] = "The farm name field is required."
	} else {
		validateLength(errs, "farm_name", farmName, 255)
		dup, err := db.Table("farms").Where("team_id", "=", team.ID).Where("name", "=", farmName).Exists(r)
		if err != nil {
			return web.Fail(err)
		}
		if dup {
			errs["farm_name"] = "A farm with this name already exists in this workspace."
		}
	}

	farmType := mapString(data, "farm_type")
	if !enums.FarmType(farmType).Valid() {
		errs["farm_type"] = "The selected farm type is invalid."
	}

	commodityName := mapString(data, "commodity_name")
	if commodityName == "" {
		errs["commodity_name"] = "The commodity name field is required."
	} else {
		validateLength(errs, "commodity_name", commodityName, 255)
	}

	cycleName := mapString(data, "cycle_name")
	if cycleName == "" {
		errs["cycle_name"] = "The cycle name field is required."
	} else {
		validateLength(errs, "cycle_name", cycleName, 255)
	}

	plannedStart, ok := mapDatePtr(data, "planned_start_on")
	if !ok || plannedStart == nil {
		errs["planned_start_on"] = "The planned start date is required."
	}
	plannedEnd, ok := mapDatePtr(data, "planned_end_on")
	if !ok {
		errs["planned_end_on"] = "The planned end date must be a valid date."
	} else if plannedStart != nil && plannedEnd != nil && plannedEnd.Before(*plannedStart) {
		errs["planned_end_on"] = "The planned end date must be on or after the planned start date."
	}

	subtype := mapStringPtr(data, "enterprise_subtype")
	if subtype != nil && !enums.EnterpriseSubtype(*subtype).Valid() {
		errs["enterprise_subtype"] = "The selected enterprise subtype is invalid."
	}
	growthStage := mapStringPtr(data, "current_growth_stage")
	if growthStage != nil && !enums.CropGrowthStage(*growthStage).Valid() {
		errs["current_growth_stage"] = "The selected growth stage is invalid."
	}
	cycleStatus := mapString(data, "cycle_status")
	if cycleStatus != "" && !enums.ProductionCycleStatus(cycleStatus).Valid() {
		errs["cycle_status"] = "The selected cycle status is invalid."
	}

	expectedQty, ok := mapDecimalPtr(data, "expected_output_quantity")
	if !ok || (expectedQty != nil && expectedQty.Sign() < 0) {
		errs["expected_output_quantity"] = "Expected output quantity must be a non-negative number."
	}
	initialStock, ok := mapInt64Ptr(data, "initial_stock_count")
	if !ok || (initialStock != nil && *initialStock < 0) {
		errs["initial_stock_count"] = "Initial stock count must be a non-negative integer."
	}
	initialWeight, ok := mapDecimalPtr(data, "initial_average_weight_g")
	if !ok || (initialWeight != nil && initialWeight.Sign() < 0) {
		errs["initial_average_weight_g"] = "Initial average weight must be a non-negative number."
	}
	targetWeight, ok := mapDecimalPtr(data, "target_weight_g")
	if !ok || (targetWeight != nil && targetWeight.Sign() < 0) {
		errs["target_weight_g"] = "Target weight must be a non-negative number."
	}

	rawUnits, _ := data["units"].([]any)
	units := make([]farmopsact.OnboardingUnitInput, 0, len(rawUnits))
	if len(rawUnits) == 0 || len(rawUnits) > 10 {
		errs["units"] = "Provide between 1 and 10 production units."
	} else {
		seenNames := map[string]bool{}
		for i, ru := range rawUnits {
			um, ok := ru.(map[string]any)
			if !ok {
				errs["units."+strconv.Itoa(i)] = "Invalid production unit payload."
				continue
			}
			uName := mapString(um, "name")
			if uName == "" {
				errs["units."+strconv.Itoa(i)+".name"] = "Unit name is required."
			} else if seenNames[uName] {
				errs["units."+strconv.Itoa(i)+".name"] = "Unit names must be unique."
			}
			seenNames[uName] = true

			uType := mapString(um, "unit_type")
			if !enums.ProductionUnitType(uType).Valid() {
				errs["units."+strconv.Itoa(i)+".unit_type"] = "Invalid unit type."
			}
			uSize, ok := mapDecimalPtr(um, "size")
			if !ok || (uSize != nil && uSize.Sign() < 0) {
				errs["units."+strconv.Itoa(i)+".size"] = "Unit size must be non-negative."
			}
			units = append(units, farmopsact.OnboardingUnitInput{
				Name:          uName,
				UnitType:      uType,
				Size:          uSize,
				SizeUnit:      mapStringPtr(um, "size_unit"),
				Capacity:      mapStringPtr(um, "capacity"),
				WaterSource:   mapStringPtr(um, "water_source"),
				HousingSystem: mapStringPtr(um, "housing_system"),
			})
		}
	}

	canAddFarm, err := teams.CanAddFarm(r, team)
	if err != nil {
		return web.Fail(err)
	}
	if !canAddFarm {
		errs["farm_name"] = "Your Starter plan includes 1 farm. Upgrade to Pro Farm to add more farms."
	}

	if hasInvestorMode && investorMode {
		plan, err := teams.ResolveWorkspacePlan(r, team)
		if err != nil {
			return web.Fail(err)
		}
		if !plan.AllowsInvestorMode() {
			errs["investor_mode"] = "Investor Transparency Mode requires the Investor / Pilot plan."
		}
	}

	if len(errs) > 0 {
		return invalidMap(errs)
	}

	farm, err := farmopsact.CompleteFarmOnboarding(r, *team, *user, farmopsact.CompleteFarmOnboardingInput{
		TemplateKey:            templateKey,
		Currency:               currency,
		HasInvestorMode:        hasInvestorMode,
		InvestorMode:           investorMode,
		FarmName:               farmName,
		FarmType:               farmType,
		Location:               mapStringPtr(data, "location"),
		ContactName:            mapStringPtr(data, "contact_name"),
		ContactPhone:           mapStringPtr(data, "contact_phone"),
		Description:            mapStringPtr(data, "description"),
		Units:                  units,
		CommodityName:          commodityName,
		CommodityUnit:          mapStringPtr(data, "commodity_unit"),
		CycleName:              cycleName,
		Season:                 mapStringPtr(data, "season"),
		EnterpriseSubtype:      subtype,
		BreedOrVariety:         mapStringPtr(data, "breed_or_variety"),
		PlannedStartOn:         *plannedStart,
		PlannedEndOn:           plannedEnd,
		ExpectedOutputQuantity: expectedQty,
		ExpectedOutputUnit:     mapStringPtr(data, "expected_output_unit"),
		InitialStockCount:      initialStock,
		InitialAverageWeightG:  initialWeight,
		TargetWeightG:          targetWeight,
		CurrentGrowthStage:     growthStage,
		CycleStatus:            cycleStatus,
		PlanSummary:            mapStringPtr(data, "plan_summary"),
		CreateStarterTasks:     mapBool(data, "create_starter_tasks"),
		CreateStarterInventory: mapBool(data, "create_starter_inventory"),
		CreateHealthSchedule:   mapBool(data, "create_health_schedule"),
	})
	if err != nil {
		return handleActionError(err)
	}

	support.SuccessToast("Farm onboarded and ready for operations.").Flash(r)
	return teamRedirect(team.Slug, "farms/"+itoa64(farm.ID))
}
