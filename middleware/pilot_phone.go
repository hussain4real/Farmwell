package middleware

import (
	"net/http"

	"go.laravel.com/web"

	"app/models"
	"app/policies"
	"app/services"
	"app/support"
)

const (
	// PilotPhoneUserSessionKey stores the user ID authenticated through the pilot phone host.
	PilotPhoneUserSessionKey = "pilot_phone_user"
	// TwoFactorLoginIDSessionKey stores the pending user ID during a 2FA login challenge.
	TwoFactorLoginIDSessionKey = "login.id"
)

// EnsurePilotPhoneAccess restricts the dedicated pilot host to invited phone-login flows
// unless PHONE_PILOT_FULL_WORKSPACE is enabled.
type EnsurePilotPhoneAccess struct{}

func (EnsurePilotPhoneAccess) Handle(r *web.Request, next web.Next) *web.Response {
	svc := services.From(r)
	if svc == nil || !support.IsPilotHost(r.Hostname(), svc.PhoneLogin.PilotHost) {
		return next(r)
	}

	if svc.PhoneLogin.FullWorkspace {
		if !r.RouteIs("home") {
			return next(r)
		}

		if user := models.CurrentUser(r); user != nil {
			return RedirectAuthenticatedHome(r, user)
		}

		if svc.Infobip != nil && svc.Infobip.Enabled() {
			return web.RedirectRoute("phone-login.show")
		}

		return web.RedirectRoute("login")
	}

	if r.RouteIs("home", "login") {
		if user := models.CurrentUser(r); user != nil {
			return RedirectAuthenticatedHome(r, user)
		}

		return web.RedirectRoute("phone-login.show")
	}
	if r.RouteIs("phone-login.*", "logout") {
		return next(r)
	}

	if r.RouteIs("two-factor.login", "two-factor.login.store") {
		if !r.HasSession() {
			return web.Abort(http.StatusForbidden)
		}
		pilotUserID, hasPilot := r.Session().Value[int64](PilotPhoneUserSessionKey)
		loginID, hasLogin := r.Session().Value[int64](TwoFactorLoginIDSessionKey)
		if !hasPilot || !hasLogin || pilotUserID <= 0 || pilotUserID != loginID {
			return web.Abort(http.StatusForbidden)
		}

		return next(r)
	}

	teamSlug := r.PathValue("current_team")
	if teamSlug == "" {
		return web.Abort(http.StatusNotFound)
	}

	user := models.CurrentUser(r)
	if user == nil || user.PhoneVerifiedAt == nil || !r.HasSession() {
		return web.Abort(http.StatusForbidden)
	}

	pilotUserID, ok := r.Session().Value[int64](PilotPhoneUserSessionKey)
	if !ok || user.ID != pilotUserID {
		return web.Abort(http.StatusForbidden)
	}

	invited, err := policies.PhoneInvitedTeamExists(r, user, teamSlug)
	if err != nil {
		return web.Fail(err)
	}
	if !invited {
		return web.Abort(http.StatusForbidden)
	}

	return next(r)
}
