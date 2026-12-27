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

	teamactions "app/actions/teams"
	"app/enums"
	"app/middleware"
	"app/models"
	"app/services"
	"app/support"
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
	Name          string `json:"name"`
	Email         string `json:"email" transform:"lowercase"`
	Password      string `json:"password"`
	WorkspaceName string `json:"workspace_name"`
	Plan          string `json:"plan"`
}

func (f *RegisterForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(255), model.Unique[models.User]()),
		rule.Field(&f.Password, support.PasswordValidationRules()...),
		rule.Field(&f.WorkspaceName, rule.Max(120)),
		rule.Field(&f.Plan, rule.Max(32)),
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

func normalizeSelectedPlan(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case enums.WorkspacePlanStarter.String():
		return enums.WorkspacePlanStarter.String()
	case enums.WorkspacePlanPro.String():
		return enums.WorkspacePlanPro.String()
	case enums.WorkspacePlanInvestor.String():
		return enums.WorkspacePlanInvestor.String()
	default:
		return ""
	}
}

func billingTrialDays(r *web.Request) int {
	if svc := services.From(r); svc != nil && svc.Billing.TrialDays > 0 {
		return svc.Billing.TrialDays
	}
	return services.DefaultBillingTrialDays
}

func ShowRegister(r *web.Request) *web.Response {
	var selectedPlan any
	if plan := normalizeSelectedPlan(r.URL.Query().Get("plan")); plan != "" {
		selectedPlan = plan
	}

	return inertia.Render("auth/Register", inertia.Props{
		"passwordRules": support.PasswordRulesAttribute(r),
		"selectedPlan":  selectedPlan,
		"trialDays":     billingTrialDays(r),
	})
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

	workspaceName := strings.TrimSpace(form.WorkspaceName)
	selectedPlan := normalizeSelectedPlan(form.Plan)
	trialDays := billingTrialDays(r)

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

		teamName := workspaceName
		if teamName == "" {
			teamName = user.Name + "'s Team"
		}
		team, err := teamactions.CreateTeam(tx, &user, teamName, true, enums.WorkspacePlanStarter)
		if err != nil {
			return err
		}

		if _, _, err := teamactions.StartWorkspaceTrial(tx, &team, &user, enums.WorkspacePlanInvestor, trialDays); err != nil {
			return err
		}

		if selectedPlan == enums.WorkspacePlanInvestor.String() {
			if _, err := teamactions.UpdateTeamSetting(
				tx,
				&team,
				&user,
				teamactions.InvestorModeSettingGroup,
				teamactions.InvestorModeSettingKey,
				map[string]any{"enabled": true},
				nil,
			); err != nil {
				return err
			}
		}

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
