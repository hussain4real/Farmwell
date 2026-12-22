package middleware

import (
	"context"

	"go.laravel.com/view"
	"go.laravel.com/web"
)

// HandleAppearance shares the user's theme cookie ("system" by default) with views and context.
type HandleAppearance struct{}

func (HandleAppearance) Handle(r *web.Request, next web.Next) *web.Response {
	appearance := r.CookieValue("appearance")
	if appearance == "" {
		appearance = "system"
	}

	view.Share(r, "appearance", appearance)

	return next(r.WithContext(context.WithValue(r.Context(), appearanceKey{}, appearance)))
}
