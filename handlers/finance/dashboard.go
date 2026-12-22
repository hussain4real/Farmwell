package finance

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	finactions "app/actions/finance"
	"app/enums"
)

// Dashboard renders the workspace finance overview.
// Mirrors App\Http\Controllers\Finance\FinanceDashboardController.
func Dashboard(r *web.Request) *web.Response {
	user, team, errResp := resolveFinanceContext(r)
	if errResp != nil {
		return errResp
	}
	if errResp := requireFinancePermission(r, user, team, enums.TeamPermissionViewFinance); errResp != nil {
		return errResp
	}

	props, err := finactions.DashboardPageData(r, *team, user)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("finance/Index", props)
}
