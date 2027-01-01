package notifications

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/urls"

	"app/enums"
	"app/middleware"
	"app/models"
	"app/services"
	"app/support"
)

var (
	investorEvents  = []string{"approval.created", "approval.updated", "approval.replied"}
	requesterEvents = []string{"approval.clarification", "approval.approved", "approval.rejected"}
	taskEvents      = []string{"task.assigned", "task.reminder"}
)

type subjectGroup struct {
	kinds      []string
	subjectIDs []int64
}

// Title mirrors NotificationAccess::title() for all workspace notification kinds.
func Title(kind string) string {
	return services.NotificationTitle(kind)
}

// UserTeamRole returns the user's membership role in the given team, if present.
func UserTeamRole(ctx context.Context, teamID, userID int64) (enums.TeamRole, bool, error) {
	roleStr, err := db.Table("team_members").
		WhereEq("team_id", teamID).
		WhereEq("user_id", userID).
		Value[string](ctx, "role")
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", false, nil
		}
		return "", false, err
	}

	role := enums.TeamRole(roleStr)
	if !role.Valid() {
		return "", false, nil
	}

	return role, true, nil
}

// TeamOwner returns the first owner user of the given team, or nil if none exists.
func TeamOwner(ctx context.Context, teamID int64) (*models.User, error) {
	membership, err := model.Query[models.Membership]().
		WhereEq("team_id", teamID).
		WhereEq("role", enums.TeamRoleOwner.String()).
		OrderBy("id").
		First(ctx)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}

	user, err := model.Find[models.User](ctx, membership.UserID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}

	return &user, nil
}

// ReceivingNotificationTeams returns non-deleted teams not excluded by frozen-team settings.
func ReceivingNotificationTeams(ctx context.Context, teamSlug string) ([]models.Team, error) {
	query := model.Query[models.Team]().WhereNull("deleted_at")
	if teamSlug != "" {
		query = query.WhereEq("slug", teamSlug)
	}
	if frozenID := FrozenTeamID(); frozenID != "" {
		if parsed, err := strconv.ParseInt(frozenID, 10, 64); err == nil {
			query = query.Where("id", "!=", parsed)
		}
	}
	if frozenSlug := FrozenTeamSlug(); frozenSlug != "" {
		query = query.Where("slug", "!=", frozenSlug)
	}

	return query.OrderBy("id").Get(ctx)
}

func subjectGroups(ctx context.Context, team models.Team, user models.User) ([]subjectGroup, error) {
	if IsTeamFrozen(team) {
		return nil, nil
	}

	role, ok, err := UserTeamRole(ctx, team.ID, user.ID)
	if err != nil || !ok {
		return nil, err
	}

	groups := make([]subjectGroup, 0, 4)

	if role.HasPermission(enums.TeamPermissionViewInvestorPortal) {
		agreementIDs, err := db.Table("investor_agreements").
			WhereEq("team_id", team.ID).
			WhereEq("investor_id", user.ID).
			WhereIn("status", []string{
				enums.InvestorAgreementStatusActive.String(),
				enums.InvestorAgreementStatusCompleted.String(),
			}).
			Pluck[int64](ctx, "id")
		if err != nil {
			return nil, err
		}
		if len(agreementIDs) > 0 {
			approvalIDs, err := db.Table("approval_requests").
				WhereEq("team_id", team.ID).
				WhereIn("investor_agreement_id", agreementIDs).
				Pluck[int64](ctx, "id")
			if err != nil {
				return nil, err
			}
			if len(approvalIDs) > 0 {
				groups = append(groups, subjectGroup{kinds: investorEvents, subjectIDs: approvalIDs})
			}
		}
	}

	if role.HasPermission(enums.TeamPermissionViewApprovalRequests) {
		approvalIDs, err := db.Table("approval_requests").
			WhereEq("team_id", team.ID).
			Pluck[int64](ctx, "id")
		if err != nil {
			return nil, err
		}
		if len(approvalIDs) > 0 {
			groups = append(groups, subjectGroup{kinds: requesterEvents, subjectIDs: approvalIDs})
		}
	}

	canViewFieldWork := role.HasPermission(enums.TeamPermissionViewFarmOperations) ||
		role.HasPermission(enums.TeamPermissionManageFieldWork)
	if canViewFieldWork {
		taskIDs, err := db.Table("farm_tasks").
			WhereEq("team_id", team.ID).
			Pluck[int64](ctx, "id")
		if err != nil {
			return nil, err
		}
		if len(taskIDs) > 0 {
			groups = append(groups, subjectGroup{kinds: taskEvents, subjectIDs: taskIDs})
		}

		if role == enums.TeamRoleOwner || role == enums.TeamRoleAdmin || role == enums.TeamRoleOperator {
			groups = append(groups, subjectGroup{
				kinds:      []string{"operations.digest"},
				subjectIDs: []int64{team.ID},
			})
		}
	}

	if role == enums.TeamRoleOwner || role == enums.TeamRoleAdmin {
		groups = append(groups, subjectGroup{
			kinds:      []string{"billing.trial_reminder", "billing.trial_expired", "billing.past_due"},
			subjectIDs: []int64{team.ID},
		})
	}

	return groups, nil
}

// Allows mirrors NotificationAccess::allows().
func Allows(ctx context.Context, team models.Team, user models.User, kind string, subjectID int64) (bool, error) {
	groups, err := subjectGroups(ctx, team, user)
	if err != nil {
		return false, err
	}

	for _, group := range groups {
		if slices.Contains(group.kinds, kind) {
			return slices.Contains(group.subjectIDs, subjectID), nil
		}
	}

	return false, nil
}

// Inbox returns a model builder scoped strictly to notifications the user is authorized to view in the team.
func Inbox(ctx context.Context, team models.Team, user models.User) (*model.Builder[models.WorkspaceNotification], error) {
	groups, err := subjectGroups(ctx, team, user)
	if err != nil {
		return nil, err
	}

	query := model.Query[models.WorkspaceNotification]().
		WhereEq("team_id", team.ID).
		WhereEq("user_id", user.ID)

	if len(groups) == 0 {
		return query.WhereRaw("1 = 0"), nil
	}

	return query.WhereGroup(func(b *model.Builder[models.WorkspaceNotification]) *model.Builder[models.WorkspaceNotification] {
		b = b.WhereRaw("1 = 0")
		for _, g := range groups {
			group := g
			b = b.OrWhereGroup(func(inner *model.Builder[models.WorkspaceNotification]) *model.Builder[models.WorkspaceNotification] {
				return inner.WhereIn("kind", group.kinds).WhereIn("subject_id", group.subjectIDs)
			})
		}
		return b
	}), nil
}

// ActiveInbox returns non-archived notifications that are not currently snoozed.
func ActiveInbox(ctx context.Context, team models.Team, user models.User) (*model.Builder[models.WorkspaceNotification], error) {
	base, err := Inbox(ctx, team, user)
	if err != nil {
		return nil, err
	}

	now := date.Now(ctx).UTC()
	return base.WhereNull("archived_at").
		WhereGroup(func(b *model.Builder[models.WorkspaceNotification]) *model.Builder[models.WorkspaceNotification] {
			return b.WhereNull("snoozed_until").OrWhere("snoozed_until", "<=", now)
		}), nil
}

// SnoozedInbox returns non-archived notifications currently snoozed into the future.
func SnoozedInbox(ctx context.Context, team models.Team, user models.User) (*model.Builder[models.WorkspaceNotification], error) {
	base, err := Inbox(ctx, team, user)
	if err != nil {
		return nil, err
	}

	now := date.Now(ctx).UTC()
	return base.WhereNull("archived_at").
		WhereNotNull("snoozed_until").
		Where("snoozed_until", ">", now), nil
}

// ArchivedInbox returns archived notifications for the user in the team.
func ArchivedInbox(ctx context.Context, team models.Team, user models.User) (*model.Builder[models.WorkspaceNotification], error) {
	base, err := Inbox(ctx, team, user)
	if err != nil {
		return nil, err
	}

	return base.WhereNotNull("archived_at"), nil
}

// FilterCategory applies finance/operations category filtering to a notification query.
func FilterCategory(query *model.Builder[models.WorkspaceNotification], category string) *model.Builder[models.WorkspaceNotification] {
	switch category {
	case support.NotificationCategoryFinance:
		return query.Where("kind", "like", "approval.%")
	case support.NotificationCategoryOperations:
		return query.Where("kind", "not like", "approval.%")
	default:
		return query
	}
}

// Destination resolves the absolute URL to open a workspace notification.
func Destination(ctx context.Context, team models.Team, notice models.WorkspaceNotification) (string, error) {
	if slices.Contains(investorEvents, notice.Kind) {
		approval, err := model.Query[models.ApprovalRequest]().
			WhereEq("team_id", team.ID).
			WhereEq("id", notice.SubjectID).
			First(ctx)
		if err != nil {
			return "", err
		}

		q := url.Values{
			"agreement": {strconv.FormatInt(approval.InvestorAgreementID, 10)},
			"request":   {strconv.FormatInt(approval.ID, 10)},
		}
		return urls.To(ctx, middleware.TeamPath(team.Slug, "investor-portal")+"?"+q.Encode()), nil
	}

	if slices.Contains(requesterEvents, notice.Kind) {
		q := url.Values{"request": {strconv.FormatInt(notice.SubjectID, 10)}}
		return urls.To(ctx, middleware.TeamPath(team.Slug, "investors/approvals")+"?"+q.Encode()), nil
	}

	if slices.Contains(taskEvents, notice.Kind) {
		q := url.Values{"task": {strconv.FormatInt(notice.SubjectID, 10)}}
		return urls.To(ctx, middleware.TeamPath(team.Slug, "farm-tasks")+"?"+q.Encode()), nil
	}

	if notice.Kind == "billing.trial_reminder" || notice.Kind == "billing.trial_expired" || notice.Kind == "billing.past_due" {
		return urls.To(ctx, middleware.TeamPath(team.Slug, "billing")), nil
	}

	return urls.To(ctx, middleware.TeamPath(team.Slug, "dashboard")), nil
}

// OpenURL builds the notification open redirect URL without leaking any internal route prefix.
func OpenURL(ctx context.Context, team models.Team, notice models.WorkspaceNotification, absolute bool) string {
	path := middleware.TeamPath(team.Slug, fmt.Sprintf("notifications/%d/open", notice.ID))
	if absolute {
		return urls.To(ctx, path)
	}
	return path
}
