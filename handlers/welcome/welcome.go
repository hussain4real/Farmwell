package welcome

import (
	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/web"
)

func Show(r *web.Request) *web.Response {
	cfg := config.From(r)

	return inertia.Render("Welcome", inertia.Props{
		"publicAppOrigin": cfg.App.URL,
	})
}

func Privacy(r *web.Request) *web.Response {
	cfg := config.From(r)
	appName := cfg.App.Name
	if appName == "" {
		appName = "Farmwell"
	}

	return web.View("privacy", map[string]string{
		"AppName": appName,
		"Locale":  "en",
	})
}
