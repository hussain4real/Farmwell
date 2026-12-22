package routes

import (
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/routing"

	"app/handlers/notifications"
	appmiddleware "app/middleware"
)

// RegisterNotifications registers all workspace notification routes under /{current_team}/notifications
// (internally mounted beneath middleware.TeamRoutePrefix to avoid ServeMux conflicts).
func RegisterNotifications(route *routing.Router, _ *config.Config) {
	route.Prefix(appmiddleware.TeamRoutePrefix+"/notifications").
		Name("notifications.").
		Middleware(
			auth.Authenticate{},
			appmiddleware.EnsureContactIsVerified{},
			appmiddleware.EnsureTeamMembership{},
		).
		Group(func(route *routing.Router) {
			route.Get("/", notifications.Index).Name("index")
			route.Get("/count", notifications.Count).Name("count")
			route.Get("/recent", notifications.Recent).Name("recent")
			route.Post("/read-all", notifications.ReadAll).Name("read-all")

			route.Get("/{notification}/open", notifications.Open).Where("notification", routing.Number).Name("open")
			route.Post("/{notification}/read", notifications.Read).Where("notification", routing.Number).Name("read")
			route.Post("/{notification}/toggle-read", notifications.ToggleRead).Where("notification", routing.Number).Name("toggle-read")
			route.Post("/{notification}/archive", notifications.Archive).Where("notification", routing.Number).Name("archive")
			route.Post("/{notification}/unarchive", notifications.Unarchive).Where("notification", routing.Number).Name("unarchive")
			route.Post("/{notification}/snooze", notifications.Snooze).Where("notification", routing.Number).Name("snooze")
			route.Post("/{notification}/unsnooze", notifications.Unsnooze).Where("notification", routing.Number).Name("unsnooze")
		})
}
