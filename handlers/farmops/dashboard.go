package farmops

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	farmopsact "app/actions/farmops"
)

// Dashboard serves GET /{current_team}/dashboard.
func Dashboard(r *web.Request) *web.Response {
	user, team, errResp := resolveTeamContext(r)
	if errResp != nil {
		return errResp
	}
	if resp := canViewFieldWork(r, user, team); resp != nil {
		return resp
	}

	props, err := farmopsact.BuildDashboardPageData(r, *team, *user)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Dashboard", props)
}
