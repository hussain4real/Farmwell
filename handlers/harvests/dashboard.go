package harvests

import (
	"net/http"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	harvestact "app/actions/harvests"
	"app/enums"
	"app/policies"
)

// Dashboard renders the harvests/Index Inertia page mirroring HarvestDashboardController.
func Dashboard(r *web.Request) *web.Response {
	user, team, errResp := requireUserAndTeam(r)
	if errResp != nil {
		return errResp
	}

	canOps, err := policies.HasTeamPermission(r, user, team, enums.TeamPermissionViewFarmOperations)
	if err != nil {
		return web.Fail(err)
	}
	canFin, err := policies.HasTeamPermission(r, user, team, enums.TeamPermissionViewFinance)
	if err != nil {
		return web.Fail(err)
	}
	if !canOps && !canFin {
		return web.Abort(http.StatusForbidden)
	}

	props, err := harvestact.BuildDashboardPageData(r, *team, *user)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("harvests/Index", props)
}
