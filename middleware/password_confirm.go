package middleware

import (
	"net/http"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/web"
)

// PasswordConfirmedAtSessionKey stores the Unix timestamp of the user's last password confirmation.
const PasswordConfirmedAtSessionKey = "auth.password_confirmed_at"

// DefaultPasswordConfirmTimeout matches Laravel's default auth.password_timeout (3 hours).
const DefaultPasswordConfirmTimeout = 3 * time.Hour

// RequirePasswordConfirmation mirrors Laravel's RequirePassword middleware.
type RequirePasswordConfirmation struct {
	Timeout time.Duration
}

func (m RequirePasswordConfirmation) Handle(r *web.Request, next web.Next) *web.Response {
	timeout := m.Timeout
	if timeout <= 0 {
		timeout = DefaultPasswordConfirmTimeout
	}

	if IsPasswordConfirmed(r, timeout) {
		return next(r)
	}

	if r.ExpectsJSON() {
		return web.JSON(map[string]any{
			"message": "Password confirmation required.",
		}).WithStatus(http.StatusLocked)
	}

	if r.HasSession() && r.Method == http.MethodGet {
		r.Session().Put("url.intended", r.FullURL())
	}

	return web.RedirectRoute("password.confirm")
}

// MarkPasswordConfirmed records the current timestamp as password-confirmed in the session.
func MarkPasswordConfirmed(r *web.Request) {
	if r.HasSession() {
		r.Session().Put(PasswordConfirmedAtSessionKey, date.Now(r).Unix())
	}
}

// IsPasswordConfirmed reports whether the session confirmed its password within timeout.
func IsPasswordConfirmed(r *web.Request, timeout time.Duration) bool {
	if !r.HasSession() {
		return false
	}

	confirmedAt, ok := r.Session().Value[int64](PasswordConfirmedAtSessionKey)
	if !ok || confirmedAt <= 0 {
		return false
	}

	return date.Now(r).Unix()-confirmedAt < int64(timeout.Seconds())
}
