package routes

import (
	"net/http"

	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/welcome"
)

func Web(route *routing.Router, cfg *config.Config) {
	route.Get("/", welcome.Show).Name("home")
	route.Get("/privacy", welcome.Privacy).Name("privacy")

	RegisterAuth(route, cfg)
	RegisterSettings(route, cfg)
	RegisterPlatform(route, cfg)
	RegisterNotifications(route, cfg)
	RegisterFarmOps(route, cfg)
	RegisterInventoryHealth(route, cfg)
	RegisterFinance(route, cfg)
	RegisterHarvestsInvestors(route, cfg)
	RegisterAI(route, cfg)

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}
