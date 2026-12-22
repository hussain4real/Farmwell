package investors

import (
	"net/http"
	"slices"

	"go.laravel.com/auth"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	invact "app/actions/investors"
	"app/enums"
	"app/middleware"
	"app/models"
	"app/policies"
	"app/support"
)

// UpdateApprovalSettings updates threshold and required categories mirroring InvestorApprovalSettingController::update.
func UpdateApprovalSettings(r *web.Request) *web.Response {
	user, team, errResp := requireUserAndTeam(r)
	if errResp != nil {
		return errResp
	}
	if err := auth.Authorize(r, policies.ManageApprovalRequests(team)); err != nil {
		return web.Fail(err)
	}

	in, err := readInput(r)
	if err != nil {
		return web.Fail(err)
	}

	var errs validation.Errors
	defaultCurr, err := resolveTeamCurrency(r, *team)
	if err != nil {
		return web.Fail(err)
	}
	currency := defaultCurr
	if raw := in.str("currency"); raw != "" {
		norm, cErr := support.NormalizeCurrency(raw, defaultCurr)
		if cErr != nil {
			errs.Add("currency", "The currency must be a 3-letter ISO code.")
		} else {
			currency = norm
		}
	}

	var thresholdMinor int64
	if raw := in.str("threshold_amount"); raw == "" || !decimalAmountPattern.MatchString(raw) {
		errs.Add("threshold_amount", "The threshold amount must be a valid non-negative decimal.")
	} else if m, mErr := support.ToMinorUnit(raw); mErr != nil {
		errs.Add("threshold_amount", mErr.Error())
	} else {
		thresholdMinor = m
	}

	requiredCatIDs, catOK := in.int64Slice("required_expense_category_ids")
	if !catOK {
		errs.Add("required_expense_category_ids", "The required expense categories must be valid IDs.")
	} else if len(requiredCatIDs) > 0 {
		for _, cid := range requiredCatIDs {
			exists, qErr := existsInTeam(r, "expense_categories", team.ID, cid)
			if qErr != nil {
				return web.Fail(qErr)
			}
			if !exists {
				errs.Add("required_expense_category_ids", "One or more selected expense categories are invalid.")
				break
			}
		}
	}

	validateOptionalText(in, "reason", 500, &errs)

	if len(errs) > 0 {
		return web.InvalidErrors(errs)
	}

	reason := in.optStr("reason")
	if _, err := invact.UpdateApprovalSettings(r, *team, *user, currency, thresholdMinor, reason); err != nil {
		return handleActionError(err)
	}

	categories, err := model.Query[models.ExpenseCategory]().WhereEq("team_id", team.ID).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	for _, cat := range categories {
		requires := slices.Contains(requiredCatIDs, cat.ID)
		if _, err := invact.UpdateExpenseCategoryInvestorApproval(r, *team, cat, *user, requires, reason); err != nil {
			return handleActionError(err)
		}
	}

	support.SuccessToast("Investor approval settings updated.").Flash(r)
	return web.Redirect(middleware.TeamPath(team.Slug, "investors")).WithStatus(http.StatusSeeOther)
}

// StoreApprovalDecision records an approval decision mirroring InvestorApprovalDecisionController::store.
func StoreApprovalDecision(r *web.Request) *web.Response {
	user, team, errResp := requireUserAndTeam(r)
	if errResp != nil {
		return errResp
	}

	reqID, err := r.PathInt("approval_request")
	if err != nil || reqID <= 0 {
		return web.Abort(http.StatusNotFound)
	}

	req, err := model.Query[models.ApprovalRequest]().
		With("investor_agreement").
		WhereEq("team_id", team.ID).
		WhereEq("id", reqID).
		First(r)
	if err != nil {
		return handleActionError(err)
	}

	canManage, err := policies.HasTeamPermission(r, user, team, enums.TeamPermissionManageApprovalRequests)
	if err != nil {
		return web.Fail(err)
	}

	authorized := req.RequestType != enums.ApprovalRequestTypeFundingRelease.String() && canManage
	if !authorized && req.InvestorAgreement != nil {
		st := enums.InvestorAgreementStatus(req.InvestorAgreement.Status)
		canPortal, pErr := policies.HasTeamPermission(r, user, team, enums.TeamPermissionViewInvestorPortal)
		if pErr != nil {
			return web.Fail(pErr)
		}
		if req.InvestorAgreement.InvestorID == user.ID &&
			(st == enums.InvestorAgreementStatusActive || st == enums.InvestorAgreementStatusCompleted) &&
			canPortal {
			authorized = true
		}
	}
	if !authorized {
		return web.Abort(http.StatusForbidden)
	}

	in, err := readInput(r)
	if err != nil {
		return web.Fail(err)
	}

	var errs validation.Errors
	status := enums.ApprovalRequestStatus(in.str("status"))
	if status != enums.ApprovalRequestStatusApproved &&
		status != enums.ApprovalRequestStatusRejected &&
		status != enums.ApprovalRequestStatusClarificationRequested {
		errs.Add("status", "The selected status is invalid.")
	}

	var approvedAmountMinor *int64
	if raw := in.str("approved_amount"); raw != "" {
		if !decimalAmountPattern.MatchString(raw) {
			errs.Add("approved_amount", "The approved amount must be a valid decimal.")
		} else if m, mErr := support.ToMinorUnit(raw); mErr != nil {
			errs.Add("approved_amount", mErr.Error())
		} else {
			approvedAmountMinor = &m
		}
	}

	reviewToken := in.optStr("review_token")
	if reviewToken != nil && len(*reviewToken) != 64 {
		errs.Add("review_token", "The review token must be 64 characters.")
	}
	validateOptionalText(in, "decision_comment", 2000, &errs)

	if len(errs) > 0 {
		return web.InvalidErrors(errs)
	}

	if _, err := invact.DecideApprovalRequest(r, *team, req.ID, *user, status, approvedAmountMinor, in.optStr("decision_comment"), reviewToken); err != nil {
		return handleActionError(err)
	}

	support.SuccessToast("Approval request updated.").Flash(r)
	if !canManage {
		return web.Redirect(middleware.TeamPath(team.Slug, "investor-portal")).WithStatus(http.StatusSeeOther)
	}
	return web.Redirect(middleware.TeamPath(team.Slug, "investors/approvals")).WithStatus(http.StatusSeeOther)
}
