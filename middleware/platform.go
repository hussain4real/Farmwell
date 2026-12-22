package middleware

import (
	"go.laravel.com/auth"
	"go.laravel.com/web"

	"app/policies"
)

// RequireManagePlatform restricts a route or group to Super Admin users.
type RequireManagePlatform struct{}

func (RequireManagePlatform) Handle(r *web.Request, next web.Next) *web.Response {
	if err := auth.Authorize(r, policies.ManagePlatform()); err != nil {
		return web.Fail(err)
	}

	return next(r)
}
