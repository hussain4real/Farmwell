package auth

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/event"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/rate"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/enums"
	"app/middleware"
	"app/models"
	"app/policies"
	"app/services"
)

type LoginForm struct {
	Email    string `json:"email" transform:"lowercase"`
	Password string `json:"password"`
	Remember bool   `json:"remember"`
}

func (f *LoginForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email, rule.Required, rule.Email),
		rule.Field(&f.Password, rule.Required),
	)
}

type RegisterForm struct {
	Name     string `json:"name"`
	Email    string `json:"email" transform:"lowercase"`
	Password string `json:"password"`
}

func (f *RegisterForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(255), model.Unique[models.User]()),
		rule.Field(&f.Password, rule.Required, rule.Min(8), hash.Password, rule.Confirmed),
	)
}

type ConfirmPasswordForm struct {
	Password string `json:"password"`
}

func (f *ConfirmPasswordForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Password, rule.Required, auth.CurrentPassword),
	)
}

func ShowLogin(r *web.Request) *web.Response {
	svc := services.From(r)
	phoneLoginEnabled := svc != nil && svc.Infobip != nil && svc.Infobip.Enabled()
	if phoneLoginEnabled && r.URL.Query().Get("method") != "email" {
		return web.RedirectRoute("phone-login.show")
	}

	var status any
	if r.HasSession() {
		status = r.Session().Get("status")
	}

	return inertia.Render("auth/Login", inertia.Props{
		"phoneLoginEnabled": phoneLoginEnabled,
		"canResetPassword":  true,
		"status":            status,
	})
}

func Login(r *web.Request) *web.Response {
	form, err := r.Validate[LoginForm]()
	if err != nil {
		// Malformed login submissions still consume an IP-scoped attempt so attackers cannot bypass throttling.
		if _, limitErr := rate.Attempt(r, "login-invalid|"+r.IPNetwork(), rate.PerMinute(5)); limitErr != nil {
			if _, ok := errors.AsType[*rate.TooManyAttemptsError](limitErr); ok {
				return web.Fail(limitErr)
			}
		}
		return web.Fail(err)
	}

	throttleKey := "login:" + strings.ToLower(strings.TrimSpace(form.Email)) + "|" + r.IPNetwork()
	if _, err := rate.Attempt(r, throttleKey, rate.PerMinute(5)); err != nil {
		return web.Fail(err)
	}

	user, err := auth.Validate[models.User](r, form.Email, form.Password)
	if err != nil {
		return web.Fail(err)
	}
	if user == nil {
		return web.Invalid("email", "These credentials do not match our records.")
	}

	if err := rate.Clear(r, throttleKey); err != nil {
		return web.Fail(err)
	}

	if user.TwoFactorConfirmedAt != nil && user.TwoFactorSecret != nil && *user.TwoFactorSecret != "" {
		r.Session().Put(middleware.TwoFactorLoginIDSessionKey, user.ID)
		r.Session().Put(twoFactorRememberSessionKey, form.Remember)
		if r.ExpectsJSON() {
			return web.JSON(map[string]any{"two_factor": true})
		}

		return web.RedirectRoute("two-factor.login")
	}

	if err := auth.Login(r, user, form.Remember); err != nil {
		return web.Fail(err)
	}

	return redirectAfterAuth(r, user, "/dashboard", http.StatusOK)
}

func Logout(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	forgetDevice := false
	if deviceRaw := r.CookieValue(deviceCookieName); deviceRaw != "" && user != nil {
		forgetDevice = true
		if deviceID, err := strconv.ParseInt(deviceRaw, 10, 64); err == nil && deviceID > 0 {
			_, _ = db.Table("push_subscriptions").
				Where("user_id", "=", user.ID).
				Where("id", "=", deviceID).
				Delete(r)
		}
	}

	if err := auth.Logout(r); err != nil {
		return web.Fail(err)
	}

	inertia.ClearHistory(r)

	res := web.RedirectRoute("home")
	if forgetDevice {
		res.WithoutCookie(deviceCookieName)
	}

	return res
}

func ShowRegister(*web.Request) *web.Response {
	return inertia.Render("auth/Register")
}

func Register(r *web.Request) *web.Response {
	form, err := r.Validate[RegisterForm]()
	if err != nil {
		return web.Fail(err)
	}

	hashed, err := hash.Make(r, form.Password)
	if err != nil {
		return web.Fail(err)
	}

	var user models.User
	err = db.Transaction(r, func(tx context.Context) error {
		email := form.Email
		user = models.User{
			Name:     form.Name,
			Email:    &email,
			Password: hashed,
		}
		if err := model.Create(tx, &user); err != nil {
			return err
		}

		team := models.Team{
			Name:       user.Name + "'s Team",
			IsPersonal: true,
		}
		if err := model.Create(tx, &team); err != nil {
			return err
		}

		membership := models.Membership{
			TeamID: team.ID,
			UserID: user.ID,
			Role:   enums.TeamRoleOwner.String(),
		}
		if err := model.Create(tx, &membership); err != nil {
			return err
		}

		if err := policies.SyncMembershipRole(tx, &user, team.ID, enums.TeamRoleOwner.String()); err != nil {
			return err
		}

		if err := model.Update(tx, &user, db.Values{"current_team_id": team.ID}); err != nil {
			return err
		}
		teamID := team.ID
		user.CurrentTeamID = &teamID

		return nil
	})
	if err != nil {
		return web.Fail(err)
	}

	if err := event.Dispatch(r, auth.Registered[models.User]{User: user}); err != nil {
		return web.Fail(err)
	}

	if err := sendVerificationEmail(r, &user); err != nil {
		return web.Fail(err)
	}

	if err := auth.Login(r, &user, false); err != nil {
		return web.Fail(err)
	}

	return redirectAfterAuth(r, &user, "/dashboard", http.StatusCreated)
}

func ShowConfirmPassword(*web.Request) *web.Response {
	return inertia.Render("auth/ConfirmPassword")
}

func ConfirmPassword(r *web.Request) *web.Response {
	if _, err := r.Validate[ConfirmPasswordForm](); err != nil {
		return web.Fail(err)
	}

	middleware.MarkPasswordConfirmed(r)

	user := models.CurrentUser(r)
	if r.ExpectsJSON() {
		return web.JSON(map[string]any{"confirmed": true}).WithStatus(http.StatusCreated)
	}

	return redirectAfterAuth(r, user, "/dashboard", http.StatusCreated)
}

func ConfirmedPasswordStatus(r *web.Request) *web.Response {
	return web.JSON(map[string]any{
		"confirmed": middleware.IsPasswordConfirmed(r, middleware.DefaultPasswordConfirmTimeout),
	})
}
