package middleware

import (
	"net/http"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/web"

	"app/models"
)

// DefaultAuthenticatedSessionLifetime is used when extending database session cookies for signed-in users.
const DefaultAuthenticatedSessionLifetime = 30 * 24 * time.Hour

// StartFarmwellSession extends the session and XSRF-TOKEN cookie expiry for authenticated
// users running on the database session driver when cookies are not configured to expire on close.
type StartFarmwellSession struct {
	AuthenticatedLifetime time.Duration
}

func (m StartFarmwellSession) Handle(r *web.Request, next web.Next) *web.Response {
	res := next(r)
	if res == nil || !r.HasSession() {
		return res
	}

	cfg := config.From(r)
	if cfg == nil || cfg.Session.Driver != "database" || cfg.Session.ExpireOnClose || models.CurrentUser(r) == nil {
		return res
	}

	lifetime := m.AuthenticatedLifetime
	if lifetime <= 0 {
		lifetime = DefaultAuthenticatedSessionLifetime
	}

	expires := date.Now(r).Add(lifetime)
	sessionCookie := cfg.Session.Cookie
	for _, c := range res.Cookies() {
		if c.Name == sessionCookie || c.Name == "XSRF-TOKEN" {
			updated := *c
			updated.Expires = expires
			updated.MaxAge = int(lifetime.Seconds())
			res.WithCookie(&updated)
		}
	}
	if _, err := r.Cookie(sessionCookie); err == nil && res.Header.Get("Set-Cookie") == "" {
		// Nothing to update when framework did not reissue cookies.
		_ = http.Cookie{}
	}

	return res
}
