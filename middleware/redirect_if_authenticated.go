package middleware

import (
	"net/http"

	"go.laravel.com/web"

	"app/models"
	"app/policies"
	"app/services"
	"app/support"
)

// RedirectIfAuthenticated forwards guests to next and redirects signed-in users
// to their team-scoped home path instead of calling web.RedirectRoute("dashboard")
// without the required current_team parameter.
type RedirectIfAuthenticated struct{}

func (RedirectIfAuthenticated) Handle(r *web.Request, next web.Next) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return next(r)
	}

	return RedirectAuthenticatedHome(r, user)
}

// RedirectAuthenticatedHome redirects an authenticated user to their appropriate
// external home path (never using unparameterized dashboard route lookups or /_t/).
func RedirectAuthenticatedHome(r *web.Request, user *models.User) *web.Response {
	target, err := resolveAuthenticatedHomePath(r, user)
	if err != nil {
		return web.Fail(err)
	}

	return web.Redirect(target)
}

func resolveAuthenticatedHomePath(r *web.Request, user *models.User) (string, error) {
	svc := services.From(r)
	if svc != nil && support.IsPilotHost(r.Hostname(), svc.PhoneLogin.PilotHost) && !svc.PhoneLogin.FullWorkspace {
		if user.PhoneVerifiedAt == nil || !r.HasSession() {
			return "", web.Errorf(http.StatusForbidden, "This account does not have access to this workspace.")
		}
		pilotUserID, ok := r.Session().Value[int64](PilotPhoneUserSessionKey)
		if !ok || pilotUserID != user.ID {
			return "", web.Errorf(http.StatusForbidden, "This account does not have access to this workspace.")
		}

		invited, err := policies.PhoneInvitedTeams(r, user)
		if err != nil {
			return "", err
		}
		if len(invited) == 0 {
			return "", web.Errorf(http.StatusForbidden, "This account does not have access to this workspace.")
		}

		preferred := CurrentTeam(r)
		if preferred == nil {
			preferred, err = policies.CurrentOrPersonalTeam(r, user)
			if err != nil {
				return "", err
			}
		}

		team := &invited[0]
		if preferred != nil {
			for i := range invited {
				if invited[i].ID == preferred.ID {
					team = &invited[i]
					break
				}
			}
		}

		return policies.RedirectPathForCurrentTeam(r, user, team, "/dashboard")
	}

	team := CurrentTeam(r)
	var err error
	if team == nil {
		team, err = policies.CurrentOrPersonalTeam(r, user)
		if err != nil {
			return "", err
		}
	}
	if team == nil {
		team, err = policies.FallbackTeam(r, user, 0)
		if err != nil {
			return "", err
		}
	}
	if team != nil {
		return policies.RedirectPathForCurrentTeam(r, user, team, "/dashboard")
	}

	if policies.IsSuperAdmin(user) {
		return "/platform", nil
	}

	return "/settings/teams", nil
}
