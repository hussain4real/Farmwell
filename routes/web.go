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
	route.Get("/pricing", welcome.Pricing).Name("pricing")
	route.Get("/privacy", welcome.Privacy).Name("privacy")
	route.Get("/terms", welcome.Terms).Name("terms")
	route.Get("/sitemap.xml", welcome.Sitemap).Name("sitemap")

	RegisterAuth(route, cfg)
	RegisterSettings(route, cfg)
	RegisterPlatform(route, cfg)
	RegisterNotifications(route, cfg)
	RegisterFarmOps(route, cfg)
	RegisterInventoryHealth(route, cfg)
	RegisterFinance(route, cfg)
	RegisterHarvestsInvestors(route, cfg)
	RegisterAI(route, cfg)
	RegisterBilling(route, cfg)

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}
