package routes

import (
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"

	"app/handlers/platform"
	appmiddleware "app/middleware"
)

// RegisterPlatform registers /app-version, impersonation exit, and the /platform admin routes.
func RegisterPlatform(route *routing.Router, _ *config.Config) {
	route.Get("/app-version", platform.AppVersion).Name("app-version")

	route.Delete("/platform/impersonate", platform.StopImpersonation).
		Middleware(auth.Authenticate{}).
		Name("platform.impersonate.destroy")

	route.Prefix("/platform").
		Name("platform.").
		Middleware(auth.Authenticate{}, appmiddleware.EnsureContactIsVerified{}, appmiddleware.RequireManagePlatform{}).
		Group(func(route *routing.Router) {
			route.Get("/", platform.Index).Name("index")
			route.Get("/ai-usage", platform.AiUsageIndex).Name("ai-usage.index")
			route.Get("/ai-usage/export", platform.AiUsageExport).Name("ai-usage.export")
			route.Delete("/access", platform.DestroyAccess).Name("access.destroy")

			route.Middleware(middleware.ThrottlePerMinute(20).WithBucket("platform-admin")).Group(func(route *routing.Router) {
				route.Post("/ai-usage/sync-pricing", platform.AiUsageSyncPricing).Name("ai-usage.sync-pricing")
				route.Post("/ai-usage/backfill", platform.AiUsageBackfill).Name("ai-usage.backfill")
				route.Post("/ai-settings/test", platform.AiSettingsTest).Name("ai-settings.test")
				route.Put("/ai-settings", platform.AiSettingsUpdate).Name("ai-settings.update")
				route.Delete("/ai-settings", platform.AiSettingsReset).Name("ai-settings.reset")
				route.Post("/access", platform.StoreAccess).Name("access.store")
				route.Post("/impersonate", platform.StoreImpersonation).Name("impersonate.store")
				route.Post("/farms", platform.StoreFarm).Name("farms.store")
				route.Patch("/farms/{farm}", platform.UpdateFarm).Name("farms.update")
				route.Patch("/farms/{farm}/status", platform.UpdateFarmStatus).Name("farms.status.update")
				route.Delete("/farms/{farm}", platform.DestroyFarm).Name("farms.destroy")
				route.Patch("/users/{user}", platform.UpdateUser).Name("users.update")
				route.Put("/users/{user}/membership", platform.UpdateMembership).Name("memberships.update")
				route.Patch("/workspaces/{team}/plan", platform.UpdateWorkspacePlan).Name("workspaces.plan.update")
			})
		})
}
