package farmops

import (
	"slices"

	"go.laravel.com/db"
	"go.laravel.com/web"

	farmopsact "app/actions/farmops"
	"app/enums"
	"app/support"
)

var allowedUnitStatuses = []string{"available", "in_use", "resting", "maintenance", "retired"}

// ProductionUnitStore serves POST /{current_team}/farms/{farm}/production-units.
func ProductionUnitStore(r *web.Request) *web.Response {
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
		dup, err := db.Table("production_units").Where("farm_id", "=", farm.ID).Where("name", "=", name).Exists(r)
		if err != nil {
			return web.Fail(err)
		}
		if dup {
			errs["name"] = "The name has already been taken for this farm."
		}
	}

	unitType := mapString(data, "unit_type")
	if !enums.ProductionUnitType(unitType).Valid() {
		errs["unit_type"] = "The selected unit type is invalid."
	}

	size, ok := mapDecimalPtr(data, "size")
	if !ok || (size != nil && size.Sign() < 0) {
		errs["size"] = "Size must be a non-negative number."
	}

	status := mapString(data, "status")
	if mapHas(data, "status") && status == "" {
		errs["status"] = "The status field must not be empty."
	}
	validateLength(errs, "status", status, 50)
	validateLength(errs, "size_unit", mapString(data, "size_unit"), 50)
	validateLength(errs, "capacity", mapString(data, "capacity"), 255)
	validateLength(errs, "gps_coordinates", mapString(data, "gps_coordinates"), 255)
	validateLength(errs, "water_source", mapString(data, "water_source"), 100)
	validateLength(errs, "housing_system", mapString(data, "housing_system"), 100)
	validateLength(errs, "suitability_notes", mapString(data, "suitability_notes"), 2000)
	validateLength(errs, "history_notes", mapString(data, "history_notes"), 2000)

	if len(errs) > 0 {
		return invalidMap(errs)
	}

	if _, err := farmopsact.CreateProductionUnit(r, *team, farm, *user, farmopsact.ProductionUnitInput{
		Name:             name,
		UnitType:         unitType,
		Size:             size,
		SizeUnit:         mapStringPtr(data, "size_unit"),
		Capacity:         mapStringPtr(data, "capacity"),
		Status:           status,
		GPSCoordinates:   mapStringPtr(data, "gps_coordinates"),
		WaterSource:      mapStringPtr(data, "water_source"),
		HousingSystem:    mapStringPtr(data, "housing_system"),
		SuitabilityNotes: mapStringPtr(data, "suitability_notes"),
		HistoryNotes:     mapStringPtr(data, "history_notes"),
	}); err != nil {
		return handleActionError(err)
	}

	support.SuccessToast("Production unit created.").Flash(r)
	if mapString(data, "return_to") == "farm" {
		return teamRedirect(team.Slug, "farms/"+itoa64(farm.ID))
	}
	return teamRedirect(team.Slug, "farms")
}

// ProductionUnitUpdate serves PATCH /{current_team}/farms/{farm}/production-units/{production_unit}.
func ProductionUnitUpdate(r *web.Request) *web.Response {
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
	unit, errResp := resolveUnit(r, team.ID, farm.ID, "production_unit")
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
		dup, err := db.Table("production_units").
			Where("farm_id", "=", farm.ID).
			Where("name", "=", name).
			Where("id", "!=", unit.ID).
			Exists(r)
		if err != nil {
			return web.Fail(err)
		}
		if dup {
			errs["name"] = "The name has already been taken for this farm."
		}
	}

	unitType := mapString(data, "unit_type")
	if !enums.ProductionUnitType(unitType).Valid() {
		errs["unit_type"] = "The selected unit type is invalid."
	}
	size, ok := mapDecimalPtr(data, "size")
	if !ok || (size != nil && size.Sign() < 0) {
		errs["size"] = "Size must be a non-negative number."
	}
	status := mapString(data, "status")
	if !slices.Contains(allowedUnitStatuses, status) {
		errs["status"] = "The selected status is invalid."
	}

	if len(errs) > 0 {
		return invalidMap(errs)
	}

	if _, err := farmopsact.UpdateProductionUnit(r, *team, unit, *user, farmopsact.ProductionUnitInput{
		Name:             name,
		UnitType:         unitType,
		Size:             size,
		SizeUnit:         mapStringPtr(data, "size_unit"),
		Capacity:         mapStringPtr(data, "capacity"),
		Status:           status,
		GPSCoordinates:   mapStringPtr(data, "gps_coordinates"),
		WaterSource:      mapStringPtr(data, "water_source"),
		HousingSystem:    mapStringPtr(data, "housing_system"),
		SuitabilityNotes: mapStringPtr(data, "suitability_notes"),
		HistoryNotes:     mapStringPtr(data, "history_notes"),
	}); err != nil {
		return handleActionError(err)
	}

	support.SuccessToast("Production unit updated.").Flash(r)
	return teamRedirect(team.Slug, "farms/"+itoa64(farm.ID))
}
