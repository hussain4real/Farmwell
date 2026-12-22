package investors

import (
	"net/http"
	"slices"

	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	invact "app/actions/investors"
	"app/enums"
	"app/models"
	"app/policies"
	"app/support"
)

var allowedCommentSubjectTypes = []string{
	"expense",
	"funding_phase",
	"external_transfer",
	"harvest",
	"sale",
	"distribution",
	"activity",
	"task",
	"plan_change",
	"approval_request",
}

// StoreComment records an investor or manager comment mirroring InvestorCommentController::store.
func StoreComment(r *web.Request) *web.Response {
	user, team, errResp := requireUserAndTeam(r)
	if errResp != nil {
		return errResp
	}

	agreementID, err := r.PathInt("investor_agreement")
	if err != nil || agreementID <= 0 {
		return web.Abort(http.StatusNotFound)
	}

	agreement, err := model.Query[models.InvestorAgreement]().
		WhereEq("team_id", team.ID).
		WhereEq("id", agreementID).
		First(r)
	if err != nil {
		return handleActionError(err)
	}

	canManage, err := policies.HasTeamPermission(r, user, team, enums.TeamPermissionManageInvestorAgreements)
	if err != nil {
		return web.Fail(err)
	}
	if !canManage {
		canPortal, pErr := policies.HasTeamPermission(r, user, team, enums.TeamPermissionViewInvestorPortal)
		if pErr != nil {
			return web.Fail(pErr)
		}
		st := enums.InvestorAgreementStatus(agreement.Status)
		if agreement.InvestorID != user.ID ||
			(st != enums.InvestorAgreementStatusActive && st != enums.InvestorAgreementStatusCompleted) ||
			!canPortal {
			return web.Abort(http.StatusForbidden)
		}
	}

	in, err := readInput(r)
	if err != nil {
		return web.Fail(err)
	}

	var errs validation.Errors
	body := in.str("body")
	if body == "" || len(body) > 2000 {
		errs.Add("body", "The comment body field is required (max 2000 characters).")
	}

	subjectType := in.optStr("subject_type")
	if subjectType != nil && !slices.Contains(allowedCommentSubjectTypes, *subjectType) {
		errs.Add("subject_type", "The selected subject type is invalid.")
	}

	subjectID, sidOK := in.optInt64("subject_id")
	if !sidOK {
		errs.Add("subject_id", "The selected subject ID is invalid.")
	}

	if len(errs) > 0 {
		return web.InvalidErrors(errs)
	}

	subject, err := invact.FindCommentSubject(r, *team, agreement, *user, subjectType, subjectID)
	if err != nil {
		return handleActionError(err)
	}

	if subject != nil && subject.ApprovalRequest != nil &&
		subject.ApprovalRequest.Status == enums.ApprovalRequestStatusClarificationRequested.String() &&
		agreement.InvestorID != user.ID {
		canReply, rErr := invact.CanReplyToClarification(r, user, team)
		if rErr != nil {
			return web.Fail(rErr)
		}
		if canReply {
			if _, err := invact.ReplyToClarification(r, *team, *user, subject.ApprovalRequest.ID, body); err != nil {
				return handleActionError(err)
			}
			support.SuccessToast("Comment recorded.").Flash(r)
			return web.Back()
		}
	}

	if _, err := invact.RecordInvestorComment(r, *team, agreement, *user, body, subject); err != nil {
		return handleActionError(err)
	}

	support.SuccessToast("Comment recorded.").Flash(r)
	return web.Back()
}

// ReplyClarification posts a manager reply to a clarification_requested approval mirroring InvestorCommentController::reply.
func ReplyClarification(r *web.Request) *web.Response {
	user, team, errResp := requireUserAndTeam(r)
	if errResp != nil {
		return errResp
	}

	reqID, err := r.PathInt("approval_request")
	if err != nil || reqID <= 0 {
		return web.Abort(http.StatusNotFound)
	}

	canReply, err := invact.CanReplyToClarification(r, user, team)
	if err != nil {
		return web.Fail(err)
	}
	if !canReply {
		return web.Abort(http.StatusForbidden)
	}

	in, err := readInput(r)
	if err != nil {
		return web.Fail(err)
	}

	var errs validation.Errors
	body := in.str("body")
	if body == "" || len(body) > 2000 {
		errs.Add("body", "The reply body field is required (max 2000 characters).")
	}
	if len(errs) > 0 {
		return web.InvalidErrors(errs)
	}

	if _, err := invact.ReplyToClarification(r, *team, *user, reqID, body); err != nil {
		return handleActionError(err)
	}

	support.SuccessToast("Clarification reply sent.").Flash(r)
	return web.Back()
}
