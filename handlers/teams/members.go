package teams

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions/audit"
	teamactions "app/actions/teams"
	"app/enums"
	"app/middleware"
	"app/models"
	"app/policies"
	"app/support"
)

// UpdateMemberForm validates team member role update requests.
type UpdateMemberForm struct {
	Role   string  `json:"role"`
	Reason *string `json:"reason"`
}

func (f *UpdateMemberForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Role, rule.Required, rule.In(assignableRoleStrings()...)),
		rule.Field(&f.Reason, rule.Max(500)),
	)
}

// UpdateMember changes a non-owner member's role, syncs Spatie permissions, and records an audit event.
func UpdateMember(r *web.Request) *web.Response {
	actor := models.CurrentUser(r)
	team := middleware.CurrentTeam(r)
	if err := auth.Authorize(r, policies.UpdateMember(team)); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[UpdateMemberForm]()
	if err != nil {
		return web.Fail(err)
	}

	targetUser, err := model.FromRoute[models.User](r, "user")
	if err != nil {
		return web.Fail(err)
	}

	membership, err := model.Query[models.Membership]().
		WhereEq("team_id", team.ID).
		WhereEq("user_id", targetUser.ID).
		First(r)
	if err != nil {
		return web.Fail(err)
	}

	if membership.Role == enums.TeamRoleOwner.String() {
		return web.Abortf(http.StatusForbidden, "The team owner role cannot be changed.")
	}

	oldRole := membership.Role
	newRole := enums.TeamRole(form.Role)
	if newRole == enums.TeamRoleInvestor && oldRole != enums.TeamRoleInvestor.String() {
		plan, err := teamactions.ResolveWorkspacePlan(r, &models.Team{ID: team.ID})
		if err != nil {
			return web.Fail(err)
		}
		if !plan.AllowsInvestorMode() {
			return web.Invalid("role", "Assigning the investor role requires the Investor / Pilot plan.")
		}
	}

	if err := model.Update(r, &membership, db.Values{"role": newRole.String()}); err != nil {
		return web.Fail(err)
	}

	if err := teamactions.SyncMembership(r, &targetUser, team, newRole); err != nil {
		return web.Fail(err)
	}

	if oldRole != newRole.String() {
		teamID := team.ID
		var actorID *int64
		if actor != nil {
			id := actor.ID
			actorID = &id
		}
		subjectType, subjectID := audit.SubjectRef("membership", membership.ID)
		if _, err := audit.Record(r, audit.Input{
			TeamID:      &teamID,
			ActorID:     actorID,
			Action:      "team_member.role_updated",
			SubjectType: subjectType,
			SubjectID:   subjectID,
			OldValues: map[string]any{
				"role": oldRole,
			},
			NewValues: map[string]any{
				"role":    newRole.String(),
				"user_id": targetUser.ID,
			},
			Reason: form.Reason,
			Metadata: map[string]any{
				"member_id": targetUser.ID,
			},
		}); err != nil {
			return web.Fail(err)
		}
	}

	support.SuccessToast("Member role updated.").Flash(r)
	return web.RedirectRoute("teams.edit", team)
}

// DestroyMember removes a non-owner member from the team and clears their team-scoped Spatie roles.
func DestroyMember(r *web.Request) *web.Response {
	team := middleware.CurrentTeam(r)
	if err := auth.Authorize(r, policies.RemoveMember(team)); err != nil {
		return web.Fail(err)
	}

	targetUser, err := model.FromRoute[models.User](r, "user")
	if err != nil {
		return web.Fail(err)
	}

	owner, err := teamactions.TeamOwner(r, team)
	if err != nil {
		return web.Fail(err)
	}
	if owner != nil && owner.ID == targetUser.ID {
		return web.Abortf(http.StatusForbidden, "The team owner cannot be removed.")
	}

	if err := teamactions.RemoveMembership(r, &targetUser, team); err != nil {
		return web.Fail(err)
	}

	if _, err := db.Table("team_members").
		Where("team_id", "=", team.ID).
		Where("user_id", "=", targetUser.ID).
		Delete(r); err != nil {
		return web.Fail(err)
	}

	if teamactions.IsCurrentTeam(&targetUser, team) {
		if err := teamactions.SwitchAfterLeaving(r, &targetUser, team); err != nil {
			return web.Fail(err)
		}
	}

	support.SuccessToast("Member removed.").Flash(r)
	return web.RedirectRoute("teams.edit", team)
}
