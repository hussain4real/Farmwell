package farmops

import (
	"strconv"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	farmopsact "app/actions/farmops"
	"app/enums"
	"app/support"
)

// ProductionCycleShow serves GET /{current_team}/farms/{farm}/production-cycles/{production_cycle}.
func ProductionCycleShow(r *web.Request) *web.Response {
	user, team, errResp := resolveTeamContext(r)
	if errResp != nil {
		return errResp
	}
	if resp := canViewFieldWork(r, user, team); resp != nil {
		return resp
	}
	farm, errResp := resolveFarm(r, team.ID, "farm")
	if errResp != nil {
		return errResp
	}
	cycle, errResp := resolveCycle(r, team.ID, farm.ID, "production_cycle")
	if errResp != nil {
		return errResp
	}

	props, err := farmopsact.BuildCycleDetailPageData(r, *team, farm, cycle, *user)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("cycles/Show", props)
}

// ProductionCycleStore serves POST /{current_team}/farms/{farm}/production-cycles.
func ProductionCycleStore(r *web.Request) *web.Response {
	user, team, errResp := resolveTeamContext(r)
	if errResp != nil {
		return errResp
	}
	if resp := canManageFarmOps(r, user, team); resp != nil {
		return resp
	}
	farm, errResp := resolveFarm(r, team.ID, "farm")
	if errResp != nil {
		return errResp
	}

	data, _, err := parseInputMap(r)
	if err != nil {
		return web.Invalid("name", "Invalid request body.")
	}

	errs := map[string]string{}
	name := mapString(data, "name")
	if name == "" {
		errs["name"] = "The name field is required."
	} else {
		validateLength(errs, "name", name, 255)
		dup, err := db.Table("production_cycles").Where("farm_id", "=", farm.ID).Where("name", "=", name).Exists(r)
		if err != nil {
			return web.Fail(err)
		}
		if dup {
			errs["name"] = "The name has already been taken for this farm."
		}
	}

	farmType := mapString(data, "farm_type")
	if !enums.FarmType(farmType).Valid() {
		errs["farm_type"] = "The selected farm type is invalid."
	}
	subtype := mapStringPtr(data, "enterprise_subtype")
	if subtype != nil && !enums.EnterpriseSubtype(*subtype).Valid() {
		errs["enterprise_subtype"] = "The selected enterprise subtype is invalid."
	}
	growthStage := mapStringPtr(data, "current_growth_stage")
	if growthStage != nil && !enums.CropGrowthStage(*growthStage).Valid() {
		errs["current_growth_stage"] = "The selected growth stage is invalid."
	}
	status := mapString(data, "status")
	if mapHas(data, "status") && !enums.ProductionCycleStatus(status).Valid() {
		errs["status"] = "The selected status is invalid."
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

	expectedQty, ok := mapDecimalPtr(data, "expected_output_quantity")
	if !ok || (expectedQty != nil && expectedQty.Sign() < 0) {
		errs["expected_output_quantity"] = "Expected output quantity must be non-negative."
	}
	initialStock, ok := mapInt64Ptr(data, "initial_stock_count")
	if !ok || (initialStock != nil && *initialStock < 0) {
		errs["initial_stock_count"] = "Initial stock count must be a non-negative integer."
	}
	initialWeight, ok := mapDecimalPtr(data, "initial_average_weight_g")
	if !ok || (initialWeight != nil && initialWeight.Sign() < 0) {
		errs["initial_average_weight_g"] = "Initial average weight must be non-negative."
	}
	targetWeight, ok := mapDecimalPtr(data, "target_weight_g")
	if !ok || (targetWeight != nil && targetWeight.Sign() < 0) {
		errs["target_weight_g"] = "Target weight must be non-negative."
	}

	unitIDs, ok := mapInt64Slice(data, "production_unit_ids")
	if !ok || len(unitIDs) == 0 {
		errs["production_unit_ids"] = "At least one production unit is required."
	} else {
		seen := map[int64]bool{}
		for _, uid := range unitIDs {
			if seen[uid] {
				errs["production_unit_ids"] = "Production units must be distinct."
				break
			}
			seen[uid] = true
			exists, err := recordExistsForTeam(r, "production_units", team.ID, uid, [2]any{"farm_id", farm.ID})
			if err != nil {
				return web.Fail(err)
			}
			if !exists {
				errs["production_unit_ids"] = "One or more selected production units do not belong to this farm."
				break
			}
		}
	}

	commodities := parseCycleCommodities(data, errs)
	if len(commodities) == 0 {
		if _, hasErr := errs["commodities"]; !hasErr {
			errs["commodities"] = "At least one commodity is required."
		}
	} else {
		seen := map[int64]bool{}
		for i, c := range commodities {
			if seen[c.ID] {
				errs["commodities"] = "Commodities must be distinct."
				break
			}
			seen[c.ID] = true
			if !enums.CommodityRole(c.Role).Valid() {
				errs["commodities."+strconv.Itoa(i)+".role"] = "Invalid commodity role."
			}
			exists, err := recordExistsForTeam(r, "commodities", team.ID, c.ID)
			if err != nil {
				return web.Fail(err)
			}
			if !exists {
				errs["commodities."+strconv.Itoa(i)+".id"] = "Commodity does not belong to this team."
			}
		}
	}

	if len(errs) > 0 {
		return invalidMap(errs)
	}

	if _, err := farmopsact.CreateProductionCycle(r, *team, farm, *user, farmopsact.CreateProductionCycleInput{
		Name:                   name,
		Season:                 mapStringPtr(data, "season"),
		FarmType:               farmType,
		EnterpriseSubtype:      subtype,
		BreedOrVariety:         mapStringPtr(data, "breed_or_variety"),
		ProductionMethod:       mapStringPtr(data, "production_method"),
		PlannedStartOn:         *plannedStart,
		PlannedEndOn:           plannedEnd,
		ExpectedOutputQuantity: expectedQty,
		ExpectedOutputUnit:     mapStringPtr(data, "expected_output_unit"),
		InitialStockCount:      initialStock,
		InitialAverageWeightG:  initialWeight,
		TargetWeightG:          targetWeight,
		CurrentGrowthStage:     growthStage,
		Status:                 status,
		PlanSummary:            mapStringPtr(data, "plan_summary"),
		ProductionUnitIDs:      unitIDs,
		Commodities:            commodities,
	}); err != nil {
		return handleActionError(err)
	}

	support.SuccessToast("Production cycle created.").Flash(r)
	if mapString(data, "return_to") == "farm" {
		return teamRedirect(team.Slug, "farms/"+itoa64(farm.ID))
	}
	return teamRedirect(team.Slug, "farms")
}

// ProductionCycleUpdate serves PATCH /{current_team}/farms/{farm}/production-cycles/{production_cycle}.
func ProductionCycleUpdate(r *web.Request) *web.Response {
	user, team, errResp := resolveTeamContext(r)
	if errResp != nil {
		return errResp
	}
	if resp := canManageFarmOps(r, user, team); resp != nil {
		return resp
	}
	farm, errResp := resolveFarm(r, team.ID, "farm")
	if errResp != nil {
		return errResp
	}
	cycle, errResp := resolveCycle(r, team.ID, farm.ID, "production_cycle")
	if errResp != nil {
		return errResp
	}

	data, _, err := parseInputMap(r)
	if err != nil {
		return web.Invalid("name", "Invalid request body.")
	}

	errs := map[string]string{}
	input := farmopsact.UpdateProductionCycleInput{}

	if mapHas(data, "name") {
		name := mapString(data, "name")
		if name == "" {
			errs["name"] = "The name field is required."
		} else {
			validateLength(errs, "name", name, 255)
			dup, err := db.Table("production_cycles").
				Where("farm_id", "=", farm.ID).
				Where("name", "=", name).
				Where("id", "!=", cycle.ID).
				Exists(r)
			if err != nil {
				return web.Fail(err)
			}
			if dup {
				errs["name"] = "The name has already been taken for this farm."
			}
			input.Name = &name
		}
	}

	if mapHas(data, "season") {
		input.HasSeason = true
		input.Season = mapStringPtr(data, "season")
	}
	if mapHas(data, "enterprise_subtype") {
		input.HasEnterpriseSubtype = true
		sub := mapStringPtr(data, "enterprise_subtype")
		if sub != nil && !enums.EnterpriseSubtype(*sub).Valid() {
			errs["enterprise_subtype"] = "The selected enterprise subtype is invalid."
		}
		input.EnterpriseSubtype = sub
	}
	if mapHas(data, "breed_or_variety") {
		input.HasBreedOrVariety = true
		input.BreedOrVariety = mapStringPtr(data, "breed_or_variety")
	}
	if mapHas(data, "production_method") {
		input.HasProductionMethod = true
		input.ProductionMethod = mapStringPtr(data, "production_method")
	}
	if mapHas(data, "planned_start_on") {
		d, ok := mapDatePtr(data, "planned_start_on")
		if !ok || d == nil {
			errs["planned_start_on"] = "The planned start date is required."
		}
		input.PlannedStartOn = d
	}
	if mapHas(data, "planned_end_on") {
		d, ok := mapDatePtr(data, "planned_end_on")
		if !ok {
			errs["planned_end_on"] = "Invalid planned end date."
		}
		input.HasPlannedEndOn = true
		input.PlannedEndOn = d
	}
	if mapHas(data, "actual_start_on") {
		d, ok := mapDatePtr(data, "actual_start_on")
		if !ok {
			errs["actual_start_on"] = "Invalid actual start date."
		}
		input.HasActualStartOn = true
		input.ActualStartOn = d
	}
	if mapHas(data, "actual_end_on") {
		d, ok := mapDatePtr(data, "actual_end_on")
		if !ok {
			errs["actual_end_on"] = "Invalid actual end date."
		}
		input.HasActualEndOn = true
		input.ActualEndOn = d
	}
	if mapHas(data, "expected_output_quantity") {
		d, ok := mapDecimalPtr(data, "expected_output_quantity")
		if !ok || (d != nil && d.Sign() < 0) {
			errs["expected_output_quantity"] = "Expected output quantity must be non-negative."
		}
		input.HasExpectedOutputQty = true
		input.ExpectedOutputQuantity = d
	}
	if mapHas(data, "expected_output_unit") {
		input.HasExpectedOutputUnit = true
		input.ExpectedOutputUnit = mapStringPtr(data, "expected_output_unit")
	}
	if mapHas(data, "initial_stock_count") {
		n, ok := mapInt64Ptr(data, "initial_stock_count")
		if !ok || (n != nil && *n < 0) {
			errs["initial_stock_count"] = "Initial stock count must be non-negative."
		}
		input.HasInitialStockCount = true
		input.InitialStockCount = n
	}
	if mapHas(data, "initial_average_weight_g") {
		d, ok := mapDecimalPtr(data, "initial_average_weight_g")
		if !ok || (d != nil && d.Sign() < 0) {
			errs["initial_average_weight_g"] = "Initial average weight must be non-negative."
		}
		input.HasInitialAvgWeightG = true
		input.InitialAverageWeightG = d
	}
	if mapHas(data, "target_weight_g") {
		d, ok := mapDecimalPtr(data, "target_weight_g")
		if !ok || (d != nil && d.Sign() < 0) {
			errs["target_weight_g"] = "Target weight must be non-negative."
		}
		input.HasTargetWeightG = true
		input.TargetWeightG = d
	}
	if mapHas(data, "current_growth_stage") {
		gs := mapStringPtr(data, "current_growth_stage")
		if gs != nil && !enums.CropGrowthStage(*gs).Valid() {
			errs["current_growth_stage"] = "The selected growth stage is invalid."
		}
		input.HasCurrentGrowthStage = true
		input.CurrentGrowthStage = gs
	}
	if mapHas(data, "status") {
		st := mapString(data, "status")
		if !enums.ProductionCycleStatus(st).Valid() {
			errs["status"] = "The selected status is invalid."
		}
		input.Status = &st
	}
	if mapHas(data, "plan_summary") {
		input.HasPlanSummary = true
		input.PlanSummary = mapStringPtr(data, "plan_summary")
	}
	if mapHas(data, "production_unit_ids") {
		unitIDs, ok := mapInt64Slice(data, "production_unit_ids")
		if !ok || len(unitIDs) == 0 {
			errs["production_unit_ids"] = "At least one production unit is required."
		} else {
			seen := map[int64]bool{}
			for _, uid := range unitIDs {
				if seen[uid] {
					errs["production_unit_ids"] = "Production units must be distinct."
					break
				}
				seen[uid] = true
				exists, err := recordExistsForTeam(r, "production_units", team.ID, uid, [2]any{"farm_id", farm.ID})
				if err != nil {
					return web.Fail(err)
				}
				if !exists {
					errs["production_unit_ids"] = "One or more selected production units do not belong to this farm."
					break
				}
			}
			input.SyncUnits = true
			input.ProductionUnitIDs = unitIDs
		}
	}

	if len(errs) > 0 {
		return invalidMap(errs)
	}

	updated, err := farmopsact.UpdateProductionCycle(r, *team, cycle, *user, input)
	if err != nil {
		return handleActionError(err)
	}

	support.SuccessToast("Production cycle updated.").Flash(r)
	return teamRedirect(team.Slug, "farms/"+itoa64(farm.ID)+"/production-cycles/"+itoa64(updated.ID))
}

func parseCycleCommodities(data map[string]any, errs map[string]string) []farmopsact.CycleCommodityInput {
	if rawList, ok := data["commodities"].([]any); ok {
		out := make([]farmopsact.CycleCommodityInput, 0, len(rawList))
		for i, item := range rawList {
			cm, ok := item.(map[string]any)
			if !ok {
				errs["commodities."+strconv.Itoa(i)] = "Invalid commodity payload."
				continue
			}
			id, ok := mapInt64Ptr(cm, "id")
			if !ok || id == nil || *id <= 0 {
				errs["commodities."+strconv.Itoa(i)+".id"] = "Commodity ID is required."
				continue
			}
			qty, ok := mapDecimalPtr(cm, "expected_output_quantity")
			if !ok || (qty != nil && qty.Sign() < 0) {
				errs["commodities."+strconv.Itoa(i)+".expected_output_quantity"] = "Expected output quantity must be non-negative."
			}
			out = append(out, farmopsact.CycleCommodityInput{
				ID:                     *id,
				Role:                   mapString(cm, "role"),
				ExpectedOutputQuantity: qty,
				ExpectedOutputUnit:     mapStringPtr(cm, "expected_output_unit"),
				Notes:                  mapStringPtr(cm, "notes"),
			})
		}
		return out
	}

	primaryID, ok := mapInt64Ptr(data, "primary_commodity_id")
	if !ok || primaryID == nil || *primaryID <= 0 {
		return nil
	}
	out := []farmopsact.CycleCommodityInput{
		{ID: *primaryID, Role: enums.CommodityRolePrimary.String()},
	}
	if secID, ok := mapInt64Ptr(data, "secondary_commodity_id"); ok && secID != nil && *secID > 0 {
		if *secID == *primaryID {
			errs["secondary_commodity_id"] = "Secondary commodity must differ from primary commodity."
		} else {
			out = append(out, farmopsact.CycleCommodityInput{
				ID:   *secID,
				Role: enums.CommodityRoleIntercrop.String(),
			})
		}
	}
	return out
}
