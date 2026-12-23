package routes

import (
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/routing"

	"app/handlers/health"
	"app/handlers/inventory"
	appmiddleware "app/middleware"
)

// RegisterInventoryHealth registers all team-scoped inventory, health event, and health preset
// routes beneath middleware.TeamRoutePrefix to avoid ServeMux conflicts.
func RegisterInventoryHealth(route *routing.Router, _ *config.Config) {
	route.Prefix(appmiddleware.TeamRoutePrefix).
		Middleware(
			auth.Authenticate{},
			appmiddleware.EnsureContactIsVerified{},
			appmiddleware.EnsureTeamMembership{},
		).
		Group(func(route *routing.Router) {
			route.Get("/inventory", inventory.Index).Name("inventory.index")
			route.Post("/inventory", inventory.Store).Name("inventory.store")
			route.Patch("/inventory/{inventory_item}", inventory.Update).
				Where("inventory_item", routing.Number).
				Name("inventory.update")
			route.Post("/inventory/{inventory_item}/movements", inventory.StoreMovement).
				Where("inventory_item", routing.Number).
				Name("inventory.movements.store")

			route.Get("/health", health.Index).Name("health.index")
			route.Post("/health", health.Store).Name("health.store")
			route.Patch("/health/{health_event}", health.Update).
				Where("health_event", routing.Number).
				Name("health.update")

			route.Post("/farms/{farm}/production-cycles/{production_cycle}/health-presets", health.StorePreset).
				Where("farm", routing.Number).
				Where("production_cycle", routing.Number).
				Name("farms.production-cycles.health-presets.store")
		})
}
