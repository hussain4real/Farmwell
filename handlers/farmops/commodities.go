package farmops

import (
	"go.laravel.com/db"
	"go.laravel.com/web"

	farmopsact "app/actions/farmops"
	"app/enums"
	"app/support"
)

// CommodityStore serves POST /{current_team}/commodities.
func CommodityStore(r *web.Request) *web.Response {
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
		dup, err := db.Table("commodities").Where("team_id", "=", team.ID).Where("name", "=", name).Exists(r)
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
	validateLength(errs, "measurement_unit", mapString(data, "measurement_unit"), 50)
	validateLength(errs, "notes", mapString(data, "notes"), 2000)

	if len(errs) > 0 {
		return invalidMap(errs)
	}

	if _, err := farmopsact.CreateCommodity(r, *team, *user, farmopsact.CreateCommodityInput{
		Name:            name,
		FarmType:        farmType,
		MeasurementUnit: mapStringPtr(data, "measurement_unit"),
		Notes:           mapStringPtr(data, "notes"),
	}); err != nil {
		return handleActionError(err)
	}

	support.SuccessToast("Commodity created.").Flash(r)
	return teamRedirect(team.Slug, "farms")
}
