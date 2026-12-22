package farmops

import (
	"slices"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	farmopsact "app/actions/farmops"
	"app/actions/teams"
	"app/enums"
	"app/support"
)

var allowedFarmStatuses = []string{"active", "inactive", "archived"}

// FarmsIndex serves GET /{current_team}/farms.
func FarmsIndex(r *web.Request) *web.Response {
	user, team, errResp := resolveTeamContext(r)
	if errResp != nil {
		return errResp
	}
	if resp := canViewFarmOps(r, user, team); resp != nil {
		return resp
	}

	props, err := farmopsact.BuildFarmOperationsPageData(r, *team, *user)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("farms/Index", props)
}

// FarmShow serves GET /{current_team}/farms/{farm}.
func FarmShow(r *web.Request) *web.Response {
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

	props, err := farmopsact.BuildFarmDetailPageData(r, *team, farm, *user)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("farms/Show", props)
}

// FarmStore serves POST /{current_team}/farms.
func FarmStore(r *web.Request) *web.Response {
	user, team, errResp := resolveTeamContext(r)
	if errResp != nil {
		return errResp
	}
	if resp := canManageFarmOps(r, user, team); resp != nil {
		return resp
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
		dup, err := db.Table("farms").Where("team_id", "=", team.ID).Where("name", "=", name).Exists(r)
		if err != nil {
			return web.Fail(err)
		}
		if dup {
			errs["name"] = "The name has already been taken."
		}
	}

	farmType := mapString(data, "farm_type")
	if !enums.FarmType(farmType).Valid() {
		errs["farm_type"] = "The selected farm type is invalid."
	}

	status := mapString(data, "status")
	if mapHas(data, "status") && status == "" {
		errs["status"] = "The status field must not be empty."
	}
	validateLength(errs, "status", status, 50)
	validateLength(errs, "location", mapString(data, "location"), 255)
	validateLength(errs, "registration_number", mapString(data, "registration_number"), 100)
	validateLength(errs, "contact_name", mapString(data, "contact_name"), 255)
	validateLength(errs, "contact_phone", mapString(data, "contact_phone"), 100)
	validateLength(errs, "description", mapString(data, "description"), 2000)

	canAdd, err := teams.CanAddFarm(r, team)
	if err != nil {
		return web.Fail(err)
	}
	if !canAdd {
		errs["name"] = "Your Starter plan includes 1 farm. Upgrade to Pro Farm to add more farms."
	}

	if len(errs) > 0 {
		return invalidMap(errs)
	}

	if _, err := farmopsact.CreateFarm(r, *team, *user, farmopsact.CreateFarmInput{
		Name:               name,
		FarmType:           farmType,
		Location:           mapStringPtr(data, "location"),
		Status:             status,
		RegistrationNumber: mapStringPtr(data, "registration_number"),
		ContactName:        mapStringPtr(data, "contact_name"),
		ContactPhone:       mapStringPtr(data, "contact_phone"),
		Description:        mapStringPtr(data, "description"),
	}); err != nil {
		return handleActionError(err)
	}

	support.SuccessToast("Farm created.").Flash(r)
	return teamRedirect(team.Slug, "farms")
}

// FarmUpdate serves PATCH /{current_team}/farms/{farm}.
func FarmUpdate(r *web.Request) *web.Response {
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
		dup, err := db.Table("farms").
			Where("team_id", "=", team.ID).
			Where("name", "=", name).
			Where("id", "!=", farm.ID).
			Exists(r)
		if err != nil {
			return web.Fail(err)
		}
		if dup {
			errs["name"] = "The name has already been taken."
		}
	}

	farmType := mapString(data, "farm_type")
	if !enums.FarmType(farmType).Valid() {
		errs["farm_type"] = "The selected farm type is invalid."
	}

	status := mapString(data, "status")
	if !slices.Contains(allowedFarmStatuses, status) {
		errs["status"] = "The selected status is invalid."
	}

	validateLength(errs, "location", mapString(data, "location"), 255)
	validateLength(errs, "registration_number", mapString(data, "registration_number"), 100)
	validateLength(errs, "contact_name", mapString(data, "contact_name"), 255)
	validateLength(errs, "contact_phone", mapString(data, "contact_phone"), 100)
	validateLength(errs, "description", mapString(data, "description"), 2000)

	if len(errs) > 0 {
		return invalidMap(errs)
	}

	updated, err := farmopsact.UpdateFarm(r, *team, farm, *user, farmopsact.UpdateFarmInput{
		Name:               name,
		FarmType:           farmType,
		Location:           mapStringPtr(data, "location"),
		Status:             status,
		RegistrationNumber: mapStringPtr(data, "registration_number"),
		ContactName:        mapStringPtr(data, "contact_name"),
		ContactPhone:       mapStringPtr(data, "contact_phone"),
		Description:        mapStringPtr(data, "description"),
	})
	if err != nil {
		return handleActionError(err)
	}

	support.SuccessToast("Farm updated.").Flash(r)
	return teamRedirect(team.Slug, "farms/"+itoa64(updated.ID))
}
