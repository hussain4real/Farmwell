package investors

import (
	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	invact "app/actions/investors"
	"app/policies"
)

// Index renders investors/Index mirroring InvestorController.
func Index(r *web.Request) *web.Response {
	user, team, errResp := requireUserAndTeam(r)
	if errResp != nil {
		return errResp
	}
	if err := auth.Authorize(r, policies.ViewInvestorAgreements(team)); err != nil {
		return web.Fail(err)
	}

	props, err := invact.BuildInvestorsPageData(r, *team, *user)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("investors/Index", props)
}

// ApprovalsIndex renders investors/Approvals mirroring InvestorApprovalController.
func ApprovalsIndex(r *web.Request) *web.Response {
	user, team, errResp := requireUserAndTeam(r)
	if errResp != nil {
		return errResp
	}
	if err := auth.Authorize(r, policies.ViewApprovalRequests(team)); err != nil {
		return web.Fail(err)
	}

	props, err := invact.BuildApprovalsPageData(r, *team, *user)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("investors/Approvals", props)
}

// Portal renders investor-portal/Index mirroring InvestorPortalController.
func Portal(r *web.Request) *web.Response {
	user, team, errResp := requireUserAndTeam(r)
	if errResp != nil {
		return errResp
	}
	if err := auth.Authorize(r, policies.ViewInvestorPortal(team)); err != nil {
		return web.Fail(err)
	}

	props, err := invact.BuildPortalPageData(r, *team, *user)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("investor-portal/Index", props)
}

// Portfolio renders investor-portal/Portfolio across all workspaces mirroring InvestorPortfolioController.
// This route is NOT team-scoped (mounted at GET /my-investments).
func Portfolio(r *web.Request) *web.Response {
	user, errResp := requireUser(r)
	if errResp != nil {
		return errResp
	}

	props, err := invact.BuildPortfolioPageData(r, *user)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("investor-portal/Portfolio", props)
}
