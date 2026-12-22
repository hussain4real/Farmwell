package teams

import (
	"net/http"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/mail"
	"go.laravel.com/model"
	"go.laravel.com/notification"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	teamactions "app/actions/teams"
	"app/enums"
	"app/middleware"
	"app/models"
	"app/notifications"
	"app/policies"
	"app/services"
	"app/support"
)

// CreateInvitationForm holds validated input for email or phone team invitations.
type CreateInvitationForm struct {
	Email *string `json:"email" transform:"lowercase"`
	Phone *string `json:"phone"`
	Role  string  `json:"role"`
}

func assignableRoleStrings() []string {
	opts := enums.TeamRoleAssignable()
	out := make([]string, len(opts))
	for i, opt := range opts {
		out[i] = opt.Value
	}
	return out
}

// StoreInvitation creates an email or phone invitation and dispatches TeamInvitation mail for email invites.
func StoreInvitation(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	team := middleware.CurrentTeam(r)
	if err := auth.Authorize(r, policies.InviteMember(team)); err != nil {
		return web.Fail(err)
	}

	var form CreateInvitationForm
	if err := r.BindInto(&form); err != nil {
		return web.Fail(err)
	}

	hasPhone := form.Phone != nil && strings.TrimSpace(*form.Phone) != ""
	hasEmail := form.Email != nil && strings.TrimSpace(*form.Email) != ""
	svc := services.From(r)
	phoneEnabled := svc.Infobip.Enabled()

	phoneRules := []validation.Rule{
		rule.When(!phoneEnabled, rule.Prohibited),
	}
	if phoneEnabled {
		if svc.PhoneLogin.PilotHost != "" {
			phoneRules = append(phoneRules, rule.Regex(support.PilotPhoneNumberPattern))
		} else {
			phoneRules = append(phoneRules, rule.In(svc.PhoneLogin.AllowedNumber))
		}
		phoneRules = append(phoneRules, teamactions.UniqueTeamInvitationRule(team, "phone"))
	}

	emailRules := []validation.Rule{
		rule.Bail,
		rule.When(!hasPhone, rule.Required),
		rule.When(hasPhone, rule.Prohibited),
		rule.Email,
		rule.Max(255),
		teamactions.UniqueTeamInvitationRule(team, "email"),
	}

	roleRules := []validation.Rule{
		rule.Required,
		rule.In(assignableRoleStrings()...),
	}

	if err := r.ValidateInto(
		&form,
		rule.Field(&form.Email, emailRules...),
		rule.Field(&form.Phone, phoneRules...),
		rule.Field(&form.Role, roleRules...),
	); err != nil {
		return web.Fail(err)
	}

	plan, err := teamactions.ResolveWorkspacePlan(r, team)
	if err != nil {
		return web.Fail(err)
	}

	if hasPhone && !plan.AllowsPhoneInvitations() {
		return web.Invalid("phone", "SMS phone invitations require the Pro Farm or Investor plan.")
	}

	if form.Role == enums.TeamRoleInvestor.String() && !plan.AllowsInvestorMode() {
		return web.Invalid("role", "Inviting investors requires the Investor / Pilot plan.")
	}

	canAdd, err := teamactions.CanAddMember(r, team)
	if err != nil {
		return web.Fail(err)
	}
	if !canAdd {
		field := "email"
		if hasPhone {
			field = "phone"
		}
		return web.Invalid(field, "Your Starter plan includes up to 2 team members. Upgrade to Pro Farm to invite more workers.")
	}

	var emailPtr, phonePtr *string
	if hasEmail {
		e := strings.ToLower(strings.TrimSpace(*form.Email))
		emailPtr = &e
	}
	if hasPhone {
		p := strings.TrimSpace(*form.Phone)
		phonePtr = &p
	}

	expiresAt := date.Now(r).UTC().Add(72 * time.Hour)
	invitation := models.TeamInvitation{
		TeamID:    team.ID,
		Email:     emailPtr,
		Phone:     phonePtr,
		Role:      form.Role,
		InvitedBy: user.ID,
		ExpiresAt: &expiresAt,
	}
	if err := model.Create(r, &invitation); err != nil {
		return web.Fail(err)
	}

	if invitation.Email != nil {
		if err := notification.Send(
			r,
			notifications.TeamInvitation{
				Invitation:  invitation,
				TeamName:    team.Name,
				InviterName: user.Name,
			},
			notification.Routes{"mail": mail.Addr(*invitation.Email)},
		); err != nil {
			return web.Fail(err)
		}
		middleware.SignalQueuedWorkAfterCommit(r)
	}

	if hasPhone {
		support.SuccessToast("Phone invitation created. Share the invitation link with the recipient.").Flash(r)
	} else {
		support.SuccessToast("Invitation sent.").Flash(r)
	}

	return web.RedirectRoute("teams.edit", team)
}

// DestroyInvitation cancels a pending invitation belonging to the route team.
func DestroyInvitation(r *web.Request) *web.Response {
	team := middleware.CurrentTeam(r)
	invitation, err := model.FromRoute[models.TeamInvitation](r, "invitation")
	if err != nil {
		return web.Fail(err)
	}

	if invitation.TeamID != team.ID {
		return web.Abort(http.StatusNotFound)
	}

	if err := auth.Authorize(r, policies.CancelInvitation(team)); err != nil {
		return web.Fail(err)
	}

	if err := model.Delete(r, &invitation); err != nil {
		return web.Fail(err)
	}

	support.SuccessToast("Invitation cancelled.").Flash(r)
	return web.RedirectRoute("teams.edit", team)
}

// AcceptInvitation validates and accepts a team invitation for the authenticated user.
func AcceptInvitation(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	invitation, err := model.FromRoute[models.TeamInvitation](r, "invitation")
	if err != nil {
		return web.Fail(err)
	}

	if msg := teamactions.ValidateTeamInvitation(&invitation, user, date.Now(r)); msg != "" {
		return web.Invalid("invitation", msg)
	}

	if err := teamactions.AcceptTeamInvitation(r, &invitation, user); err != nil {
		return web.Fail(err)
	}

	team := invitation.Team
	if team == nil {
		loaded, err := model.Find[models.Team](r, invitation.TeamID)
		if err != nil {
			return web.Fail(err)
		}
		team = &loaded
	}

	role, err := policies.TeamRole(r, user, team.ID)
	if err != nil {
		return web.Fail(err)
	}

	suffix := "dashboard"
	if role != nil && *role == enums.TeamRoleInvestor {
		suffix = "investor-portal"
	}

	return web.Redirect(middleware.TeamPath(team.Slug, suffix))
}
