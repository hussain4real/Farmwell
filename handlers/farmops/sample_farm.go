package farmops

import (
	"go.laravel.com/web"

	farmopsact "app/actions/farmops"
	"app/support"
)

// SampleFarmStore serves POST /{current_team}/sample-farm.
func SampleFarmStore(r *web.Request) *web.Response {
	user, team, errResp := resolveTeamContext(r)
	if errResp != nil {
		return errResp
	}
	if resp := canManageFarmOps(r, user, team); resp != nil {
		return resp
	}

	farm, err := farmopsact.CreateSampleFarm(r, *team, *user)
	if err != nil {
		return handleActionError(err)
	}

	support.SuccessToast("Sample farm ready to explore.").Flash(r)
	return teamRedirect(team.Slug, "farms/"+itoa64(farm.ID))
}

// SampleFarmDestroy serves DELETE /{current_team}/sample-farm.
func SampleFarmDestroy(r *web.Request) *web.Response {
	user, team, errResp := resolveTeamContext(r)
	if errResp != nil {
		return errResp
	}
	if resp := canManageFarmOps(r, user, team); resp != nil {
		return resp
	}

	if _, err := farmopsact.ClearSampleFarms(r, *team, *user); err != nil {
		return handleActionError(err)
	}

	support.SuccessToast("Sample farm data cleared.").Flash(r)
	return teamRedirect(team.Slug, "dashboard")
}
