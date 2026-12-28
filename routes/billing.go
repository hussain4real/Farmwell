package routes

import (
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/routing"

	"app/handlers/billing"
	appmiddleware "app/middleware"
)

// RegisterBilling registers team-scoped billing and trial management routes beneath middleware.TeamRoutePrefix.
func RegisterBilling(route *routing.Router, _ *config.Config) {
	route.Prefix(appmiddleware.TeamRoutePrefix).
		Middleware(
			auth.Authenticate{},
			appmiddleware.EnsureContactIsVerified{},
			appmiddleware.EnsureTeamMembership{},
		).
		Group(func(route *routing.Router) {
			route.Prefix("/billing").
				Name("billing.").
				Group(func(route *routing.Router) {
					route.Get("/", billing.Show).Name("show")
					route.Post("/trial", billing.StartTrial).Name("trial.store")
					route.Post("/checkout", billing.Checkout).Name("checkout")
					route.Get("/callback", billing.Callback).Name("callback")
					route.Post("/manage-link", billing.ManageLink).Name("manage-link")
					route.Post("/cancel", billing.Cancel).Name("cancel")
				})
		})
}
