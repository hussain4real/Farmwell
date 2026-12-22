package settings

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
	"app/support"
)

// UpdatePasswordForm validates password change requests.
type UpdatePasswordForm struct {
	CurrentPassword string `json:"current_password"`
	Password        string `json:"password"`
}

type passkeyProp struct {
	ID             int64   `json:"id"`
	Name           string  `json:"name"`
	Authenticator  *string `json:"authenticator"`
	CreatedAtDiff  string  `json:"created_at_diff"`
	LastUsedAtDiff *string `json:"last_used_at_diff"`
}

// EditSecurity renders the security settings page (2FA, passkeys, and password rules).
func EditSecurity(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return web.Abort(http.StatusUnauthorized)
	}

	rows, err := model.Query[models.Passkey]().
		WhereEq("user_id", user.ID).
		OrderByDesc("id").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	passkeys := make([]passkeyProp, 0, len(rows))
	for _, pk := range rows {
		var authenticator *string
		if raw, ok := pk.Credential.V["authenticator"].(string); ok && raw != "" {
			a := raw
			authenticator = &a
		}

		var lastUsedDiff *string
		if pk.LastUsedAt != nil {
			d := date.ForHumans(r, *pk.LastUsedAt)
			lastUsedDiff = &d
		}

		passkeys = append(passkeys, passkeyProp{
			ID:             pk.ID,
			Name:           pk.Name,
			Authenticator:  authenticator,
			CreatedAtDiff:  date.ForHumans(r, pk.CreatedAt),
			LastUsedAtDiff: lastUsedDiff,
		})
	}

	passwordRules := "min:8"
	if config.From(r).App.Env == "production" {
		passwordRules = "min:12; required: lower; required: upper; required: digit; required: special;"
	}

	twoFactorEnabled := user.TwoFactorConfirmedAt != nil && user.TwoFactorSecret != nil && *user.TwoFactorSecret != ""

	return inertia.Render("settings/Security", inertia.Props{
		"canManageTwoFactor":   true,
		"canManagePasskeys":    true,
		"passkeys":             passkeys,
		"passwordRules":        passwordRules,
		"twoFactorEnabled":     twoFactorEnabled,
		"requiresConfirmation": true,
	})
}

// UpdatePassword updates the authenticated user's password and logs out other devices.
func UpdatePassword(r *web.Request) *web.Response {
	var form UpdatePasswordForm
	passwordRules := []validation.Rule{
		rule.Required,
		rule.Min(8),
		hash.Password,
		rule.Confirmed,
	}
	if config.From(r).App.Env == "production" {
		passwordRules = []validation.Rule{
			rule.Required,
			rule.Password.Min(12).MixedCase().Letters().Numbers().Symbols(),
			hash.Password,
			rule.Confirmed,
		}
	}

	if err := r.ValidateInto(
		&form,
		rule.Field(&form.CurrentPassword, rule.Required, auth.CurrentPassword),
		rule.Field(&form.Password, passwordRules...),
	); err != nil {
		return web.Fail(err)
	}

	if err := auth.UpdatePassword(r, form.Password); err != nil {
		return web.Fail(err)
	}

	support.SuccessToast("Password updated.").Flash(r)
	return web.Back()
}
