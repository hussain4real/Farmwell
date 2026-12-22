package investors

import (
	"context"
	"strconv"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/actions/audit"
	notifact "app/actions/notifications"
	"app/enums"
	"app/models"
	"app/policies"
)

// ResolvedCommentSubject carries the morph identity of a validated comment target.
type ResolvedCommentSubject struct {
	MorphType       string
	ID              int64
	ApprovalRequest *models.ApprovalRequest
}

// CanReplyToClarification mirrors ReplyToClarification::canReply.
func CanReplyToClarification(ctx context.Context, user *models.User, team *models.Team) (bool, error) {
	canView, err := policies.HasTeamPermission(ctx, user, team, enums.TeamPermissionViewApprovalRequests)
	if err != nil || !canView {
		return false, err
	}
	return policies.HasTeamPermission(ctx, user, team, enums.TeamPermissionManageInvestorAgreements)
}

// FindCommentSubject mirrors App\Actions\Investors\FindInvestorCommentSubject.
func FindCommentSubject(
	ctx context.Context,
	team models.Team,
	agreement models.InvestorAgreement,
	user models.User,
	subjectType *string,
	subjectID *int64,
) (*ResolvedCommentSubject, error) {
	if subjectType == nil || *subjectType == "" || subjectID == nil || *subjectID <= 0 {
		return nil, nil
	}

	canManage, err := policies.HasTeamPermission(ctx, &user, &team, enums.TeamPermissionManageInvestorAgreements)
	if err != nil {
		return nil, err
	}
	isInvestor := agreement.InvestorID == user.ID && !canManage

	switch *subjectType {
	case "expense":
		return findAgreementSubject[models.Expense](ctx, team.ID, agreement.ID, *subjectID, isInvestor)
	case "funding_phase":
		return findAgreementSubject[models.FundingPhase](ctx, team.ID, agreement.ID, *subjectID, isInvestor)
	case "external_transfer":
		return findAgreementSubject[models.ExternalTransfer](ctx, team.ID, agreement.ID, *subjectID, isInvestor)
	case "harvest":
		return findAgreementSubject[models.HarvestRecord](ctx, team.ID, agreement.ID, *subjectID, isInvestor)
	case "sale":
		return findAgreementSubject[models.SaleRecord](ctx, team.ID, agreement.ID, *subjectID, isInvestor)
	case "distribution":
		return findAgreementSubject[models.DistributionRecord](ctx, team.ID, agreement.ID, *subjectID, isInvestor)
	case "plan_change":
		return findAgreementSubject[models.ProductionPlanChange](ctx, team.ID, agreement.ID, *subjectID, isInvestor)
	case "activity":
		q := model.Query[models.FarmActivity]().
			WhereEq("team_id", team.ID).
			WhereEq("farm_id", agreement.FarmID).
			WhereNotNull("investor_safe_summary").
			WhereEq("id", *subjectID)
		if agreement.ProductionCycleID != nil {
			q = q.WhereEq("production_cycle_id", *agreement.ProductionCycleID)
		}
		act, err := q.First(ctx)
		if err != nil {
			if isNotFound(err) {
				return nil, ErrNotFound
			}
			return nil, err
		}
		return &ResolvedCommentSubject{MorphType: model.MorphName[models.FarmActivity](), ID: act.ID}, nil
	case "task":
		q := model.Query[models.FarmTask]().
			WhereEq("team_id", team.ID).
			WhereEq("farm_id", agreement.FarmID).
			WhereEq("investor_visible", true).
			WhereEq("id", *subjectID)
		if agreement.ProductionCycleID != nil {
			q = q.WhereEq("production_cycle_id", *agreement.ProductionCycleID)
		}
		task, err := q.First(ctx)
		if err != nil {
			if isNotFound(err) {
				return nil, ErrNotFound
			}
			return nil, err
		}
		return &ResolvedCommentSubject{MorphType: model.MorphName[models.FarmTask](), ID: task.ID}, nil
	case "approval_request":
		req, err := model.Query[models.ApprovalRequest]().
			WhereEq("team_id", team.ID).
			WhereEq("investor_agreement_id", agreement.ID).
			WhereEq("id", *subjectID).
			First(ctx)
		if err != nil {
			if isNotFound(err) {
				return nil, ErrNotFound
			}
			return nil, err
		}
		return &ResolvedCommentSubject{
			MorphType:       model.MorphName[models.ApprovalRequest](),
			ID:              req.ID,
			ApprovalRequest: &req,
		}, nil
	default:
		return nil, nil
	}
}

func findAgreementSubject[T any](ctx context.Context, teamID, agreementID, subjectID int64, isInvestor bool) (*ResolvedCommentSubject, error) {
	q := model.Query[T]().
		WhereEq("team_id", teamID).
		WhereEq("investor_agreement_id", agreementID).
		WhereEq("id", subjectID)
	if isInvestor {
		q = q.WhereEq("investor_visibility_status", enums.InvestorVisibilityStatusApproved.String())
	}
	if _, err := q.First(ctx); err != nil {
		if isNotFound(err) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &ResolvedCommentSubject{MorphType: model.MorphName[T](), ID: subjectID}, nil
}

// RecordInvestorComment mirrors App\Actions\Investors\RecordInvestorComment.
func RecordInvestorComment(
	ctx context.Context,
	team models.Team,
	agreement models.InvestorAgreement,
	actor models.User,
	body string,
	subject *ResolvedCommentSubject,
) (models.InvestorComment, error) {
	var subjectType *string
	var subjectID *int64
	if subject != nil {
		st := subject.MorphType
		si := subject.ID
		subjectType = &st
		subjectID = &si
	}

	comment := models.InvestorComment{
		TeamID:              team.ID,
		InvestorAgreementID: agreement.ID,
		AuthorID:            actor.ID,
		SubjectType:         subjectType,
		SubjectID:           subjectID,
		Body:                body,
	}
	if err := model.Create(ctx, &comment); err != nil {
		return models.InvestorComment{}, err
	}

	teamID := team.ID
	actorID := actor.ID
	auditType, auditID := audit.SubjectRef(model.MorphName[models.InvestorComment](), comment.ID)
	if _, err := audit.Record(ctx, audit.Input{
		TeamID:      &teamID,
		ActorID:     &actorID,
		Action:      "investor_comment.created",
		SubjectType: auditType,
		SubjectID:   auditID,
		NewValues: map[string]any{
			"investor_agreement_id": agreement.ID,
			"subject_type":          comment.SubjectType,
			"subject_id":            comment.SubjectID,
		},
	}); err != nil {
		return models.InvestorComment{}, err
	}

	return comment, nil
}

// ReplyToClarification mirrors App\Actions\Investors\ReplyToClarification.
func ReplyToClarification(
	ctx context.Context,
	team models.Team,
	actor models.User,
	requestID int64,
	body string,
) (models.InvestorComment, error) {
	allowed, err := CanReplyToClarification(ctx, &actor, &team)
	if err != nil {
		return models.InvestorComment{}, err
	}
	if !allowed {
		return models.InvestorComment{}, ErrForbidden
	}

	var result models.InvestorComment
	err = db.Transaction(ctx, func(txCtx context.Context) error {
		req, err := model.Query[models.ApprovalRequest]().
			WhereEq("team_id", team.ID).
			WhereEq("id", requestID).
			LockForUpdate().
			First(txCtx)
		if err != nil {
			if isNotFound(err) {
				return ErrNotFound
			}
			return err
		}

		if req.Status != enums.ApprovalRequestStatusClarificationRequested.String() {
			return NewValidationError("body", "This request is no longer awaiting clarification.")
		}

		agreement, err := model.Query[models.InvestorAgreement]().
			WhereEq("team_id", team.ID).
			WhereEq("id", req.InvestorAgreementID).
			First(txCtx)
		if err != nil {
			if isNotFound(err) {
				return ErrNotFound
			}
			return err
		}

		since := req.RequestedAt
		if req.DecidedAt != nil {
			since = *req.DecidedAt
		}
		existing, err := model.Query[models.InvestorComment]().
			WhereEq("team_id", team.ID).
			WhereEq("investor_agreement_id", agreement.ID).
			WhereEq("subject_type", model.MorphName[models.ApprovalRequest]()).
			WhereEq("subject_id", req.ID).
			WhereEq("author_id", actor.ID).
			WhereEq("body", body).
			Where("created_at", ">=", since).
			OrderByDesc("id").
			First(txCtx)
		if err == nil {
			result = existing
			return nil
		}
		if !isNotFound(err) {
			return err
		}

		subject := &ResolvedCommentSubject{
			MorphType:       model.MorphName[models.ApprovalRequest](),
			ID:              req.ID,
			ApprovalRequest: &req,
		}
		reply, err := RecordInvestorComment(txCtx, team, agreement, actor, body, subject)
		if err != nil {
			return err
		}

		eventKey := "approval.replied:" + strconv.FormatInt(reply.ID, 10)
		if err := notifact.NotifyApprovalInvestor(txCtx, team, req, "approval.replied", eventKey); err != nil {
			return err
		}

		result = reply
		return nil
	})
	if err != nil {
		return models.InvestorComment{}, err
	}

	return result, nil
}
