package teams

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	billingactions "app/actions/billing"
	teamactions "app/actions/teams"
	"app/enums"
	"app/middleware"
	"app/models"
	"app/policies"
	"app/services"
	"app/support"
)

// SaveTeamForm validates team creation and rename requests.
type SaveTeamForm struct {
	Name string `json:"name"`
}

func (f *SaveTeamForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255), teamactions.TeamNameRule()),
	)
}

// DeleteTeamForm validates team deletion confirmation.
type DeleteTeamForm struct {
	Name string `json:"name"`
}

func (f *DeleteTeamForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required),
	)
}

type teamSummary struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Slug       string `json:"slug"`
	IsPersonal bool   `json:"isPersonal"`
}

type teamMemberProp struct {
	ID        int64   `json:"id"`
	Name      string  `json:"name"`
	Email     *string `json:"email"`
	Avatar    *string `json:"avatar"`
	Role      string  `json:"role"`
	RoleLabel string  `json:"role_label"`
}

type teamInvitationProp struct {
	Code      string  `json:"code"`
	Email     *string `json:"email"`
	Phone     *string `json:"phone"`
	PhoneURL  *string `json:"phone_url"`
	Role      string  `json:"role"`
	RoleLabel string  `json:"role_label"`
	CreatedAt string  `json:"created_at"`
}

// Index renders the list of workspaces the authenticated user belongs to.
func Index(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	userTeams, err := policies.ToUserTeams(r, user, true)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("teams/Index", inertia.Props{
		"teams": userTeams,
	})
}

// Store creates a new team on the Starter plan and redirects to its edit page.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[SaveTeamForm]()
	if err != nil {
		return web.Fail(err)
	}

	user := models.CurrentUser(r)
	team, err := teamactions.CreateTeam(r, user, form.Name, false, enums.WorkspacePlanStarter)
	if err != nil {
		return web.Fail(err)
	}

	support.SuccessToast("Team created.").Flash(r)
	return web.RedirectRoute("teams.edit", &team)
}

// Edit renders the workspace management page for the team resolved by EnsureTeamMembership.
func Edit(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	team := middleware.CurrentTeam(r)
	if user == nil || team == nil {
		return web.Abort(http.StatusForbidden)
	}

	role := middleware.CurrentTeamRole(r)
	if role != nil && *role == enums.TeamRoleOperator {
		return web.Abort(http.StatusForbidden)
	}

	permissions, err := policies.UserTeamPermissions(r, user, team)
	if err != nil {
		return web.Fail(err)
	}

	plan, err := teamactions.ResolveWorkspacePlan(r, team)
	if err != nil {
		return web.Fail(err)
	}

	dailyRemindersEnabled := true
	dailySetting, err := model.Query[models.TeamSetting]().
		WhereEq("team_id", team.ID).
		WhereEq("setting_group", "operations").
		WhereEq("setting_key", "daily_reminders").
		First(r)
	if err != nil {
		if _, missing := errors.AsType[*db.NotFoundError](err); !missing {
			return web.Fail(err)
		}
	} else if enabled, ok := dailySetting.Value.V["enabled"].(bool); ok {
		dailyRemindersEnabled = enabled
	}

	assignable := enums.TeamRoleAssignable()
	availableRoles := make([]enums.Option, 0, len(assignable))
	for _, opt := range assignable {
		if !plan.AllowsInvestorMode() && opt.Value == enums.TeamRoleInvestor.String() {
			continue
		}
		availableRoles = append(availableRoles, opt)
	}

	memberships, err := model.Query[models.Membership]().
		With("user").
		WhereEq("team_id", team.ID).
		OrderBy("id").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	members := make([]teamMemberProp, 0, len(memberships))
	for _, m := range memberships {
		if m.User == nil {
			continue
		}
		memberRole := enums.TeamRole(m.Role)
		members = append(members, teamMemberProp{
			ID:        m.User.ID,
			Name:      m.User.Name,
			Email:     m.User.Email,
			Avatar:    nil,
			Role:      m.Role,
			RoleLabel: memberRole.Label(),
		})
	}

	invQuery := model.Query[models.TeamInvitation]().
		WhereEq("team_id", team.ID).
		WhereNull("accepted_at")
	if !permissions.CanCreateInvitation && !permissions.CanCancelInvitation {
		invQuery = invQuery.WhereNull("phone")
	}

	rawInvitations, err := invQuery.OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	svc := services.From(r)
	appURL := config.From(r).App.URL

	invitations := make([]teamInvitationProp, 0, len(rawInvitations))
	for _, inv := range rawInvitations {
		var phoneURL *string
		if inv.Phone != nil && *inv.Phone != "" {
			u := support.PilotInvitationURL(svc.PhoneLogin.PilotHost, inv.Code, appURL)
			phoneURL = &u
		}
		invRole := enums.TeamRole(inv.Role)
		invitations = append(invitations, teamInvitationProp{
			Code:      inv.Code,
			Email:     inv.Email,
			Phone:     inv.Phone,
			PhoneURL:  phoneURL,
			Role:      inv.Role,
			RoleLabel: invRole.Label(),
			CreatedAt: inv.CreatedAt.UTC().Format(time.RFC3339),
		})
	}

	canAddMember, err := teamactions.CanAddMember(r, team)
	if err != nil {
		return web.Fail(err)
	}

	usedSeatCount, err := teamactions.UsedSeatCount(r, team)
	if err != nil {
		return web.Fail(err)
	}

	investorMode, err := teamactions.ResolveInvestorMode(r, team)
	if err != nil {
		return web.Fail(err)
	}

	var callingCode *string
	if code, ok := support.PhoneCallingCodeForRecipient(svc.PhoneLogin.AllowedNumber); ok {
		callingCode = &code
	}

	var phoneCountries any
	if svc.PhoneLogin.PilotHost != "" {
		phoneCountries = support.PilotPhoneCountries()
	}

	return inertia.Render("teams/Edit", inertia.Props{
		"team": teamSummary{
			ID:         team.ID,
			Name:       team.Name,
			Slug:       team.Slug,
			IsPersonal: team.IsPersonal,
		},
		"members":               members,
		"invitations":           invitations,
		"permissions":           permissions,
		"plan":                  plan.Summary(),
		"canAddMember":          canAddMember,
		"usedSeatCount":         usedSeatCount,
		"investorMode":          investorMode,
		"dailyRemindersEnabled": dailyRemindersEnabled,
		"callingCode":           callingCode,
		"phoneCountries":        phoneCountries,
		"phoneLoginEnabled":     svc.Infobip.Enabled() && plan.AllowsPhoneInvitations(),
		"availableRoles":        availableRoles,
	})
}

// Update renames the team if the current user is authorized to update it.
func Update(r *web.Request) *web.Response {
	team := middleware.CurrentTeam(r)
	if err := auth.Authorize(r, policies.UpdateTeam(team)); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[SaveTeamForm]()
	if err != nil {
		return web.Fail(err)
	}

	updated, err := teamactions.UpdateTeam(r, team, form.Name)
	if err != nil {
		return web.Fail(err)
	}

	support.SuccessToast("Team updated.").Flash(r)
	return web.RedirectRoute("teams.edit", &updated)
}

// Switch updates the authenticated user's active workspace.
func Switch(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	team := middleware.CurrentTeam(r)
	if user == nil || team == nil {
		return web.Abort(http.StatusForbidden)
	}

	belongs, err := policies.BelongsToTeam(r, user, team)
	if err != nil {
		return web.Fail(err)
	}
	if !belongs {
		return web.Abort(http.StatusForbidden)
	}

	if _, err := policies.SwitchTeam(r, user, team); err != nil {
		return web.Fail(err)
	}

	return web.Back()
}

// Destroy soft-deletes a non-personal team after verifying the owner and confirming the team name.
func Destroy(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	team := middleware.CurrentTeam(r)
	if err := auth.Authorize(r, policies.DeleteTeam(team)); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[DeleteTeamForm]()
	if err != nil {
		return web.Fail(err)
	}

	if form.Name != team.Name {
		return web.Invalid("name", "The team name does not match.")
	}

	if _, err := billingactions.ReconcilePendingSubscriptionCreateForTeam(r, team.ID); err != nil {
		slog.WarnContext(r, "Failed to correlate pending Paystack subscription.create event before workspace deletion.",
			"team_id", team.ID,
			"error", err,
		)
	}

	if err := teamactions.DeleteTeam(r, user, team); err != nil {
		if errors.Is(err, teamactions.ErrTeamHasPendingBillingSync) {
			return web.Invalid("name", err.Error())
		}
		return web.Fail(err)
	}

	if _, cleanupErr := billingactions.RetryPendingSubscriptionCleanupsForTeam(r, team.ID); cleanupErr != nil {
		slog.WarnContext(r, "Failed to disable recurring Paystack subscription immediately after workspace deletion; will retry.",
			"team_id", team.ID,
			"error", cleanupErr,
		)
	}

	support.SuccessToast("Team deleted.").Flash(r)
	return web.RedirectRoute("teams.index")
}
