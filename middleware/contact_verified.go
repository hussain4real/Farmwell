package middleware

import (
	"go.laravel.com/auth"
	"go.laravel.com/web"

	"app/models"
)

// EnsureContactIsVerified allows phone-only users with a verified phone number
// and delegates all other users to auth.RequireVerifiedEmail.
type EnsureContactIsVerified struct{}

func (EnsureContactIsVerified) Handle(r *web.Request, next web.Next) *web.Response {
	user := models.CurrentUser(r)
	if user != nil && user.Email == nil && user.PhoneVerifiedAt != nil {
		return next(r)
	}

	return (auth.RequireVerifiedEmail{}).Handle(r, next)
}
