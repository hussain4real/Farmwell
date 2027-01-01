package routes

import (
	"go.laravel.com/auth"
	"go.laravel.com/config"
	mw "go.laravel.com/middleware"
	"go.laravel.com/routing"

	settingshandler "app/handlers/settings"
	teamshandler "app/handlers/teams"
	"app/middleware"
)

// RegisterSettings registers all settings, teams, and invitation acceptance routes
// mirroring routes/settings.php and the invitation accept route from routes/web.php.
func RegisterSettings(route *routing.Router, _ *config.Config) {
	route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
		route.Redirect("/settings", "/settings/profile")

		route.Get("/settings/profile", settingshandler.EditProfile).Name("profile.edit")
		route.Patch("/settings/profile", settingshandler.UpdateProfile).Name("profile.update")

		route.Get("/invitations/{invitation}/accept", teamshandler.AcceptInvitation).Name("invitations.accept")
	})

	route.Middleware(auth.Authenticate{}, middleware.EnsureContactIsVerified{}).Group(func(route *routing.Router) {
		route.Delete("/settings/profile", settingshandler.DestroyProfile).Name("profile.destroy")

		route.Post("/settings/whatsapp-assistant/link-code", settingshandler.StoreWhatsappLinkCode).
			Middleware(mw.ThrottlePerMinute(5).WithBucket("whatsapp-link-code")).
			Name("settings.whatsapp-assistant.link-code")
		route.Patch("/settings/whatsapp-assistant/preferences", settingshandler.UpdateWhatsappPreferences).
			Name("settings.whatsapp-assistant.preferences")
		route.Delete("/settings/whatsapp-assistant", settingshandler.DestroyWhatsappLink).
			Name("settings.whatsapp-assistant.destroy")

		route.Get("/settings/security", settingshandler.EditSecurity).
			Middleware(middleware.RequirePasswordConfirmation{}).
			Name("security.edit")

		route.Put("/settings/password", settingshandler.UpdatePassword).
			Middleware(mw.ThrottlePerMinute(6).WithBucket("user-password-update")).
			Name("user-password.update")

		route.Prefix("/settings/notifications").Name("settings.notifications.").Group(func(route *routing.Router) {
			route.Get("/", settingshandler.EditNotifications).Name("edit")
			route.Patch("/", settingshandler.UpdateNotifications).Name("update")
			route.Post("/pause", settingshandler.PauseNotifications).Name("pause")
			route.Delete("/pause", settingshandler.ResumeNotifications).Name("resume")
			route.Post("/device", settingshandler.SubscribeDevice).
				Middleware(mw.ThrottlePerMinute(10).WithBucket("push-device-subscribe")).
				Name("subscribe")
			route.Delete("/device", settingshandler.UnsubscribeDevice).Name("unsubscribe")
		})

		route.Inertia("/settings/appearance", "settings/Appearance").Name("appearance.edit")

		route.Get("/settings/teams", teamshandler.Index).Name("teams.index")
		route.Post("/settings/teams", teamshandler.Store).Name("teams.store")

		route.Middleware(middleware.EnsureTeamMembership{}).Group(func(route *routing.Router) {
			route.Get("/settings/teams/{team}", teamshandler.Edit).Name("teams.edit")
			route.Patch("/settings/teams/{team}", teamshandler.Update).Name("teams.update")
			route.Delete("/settings/teams/{team}", teamshandler.Destroy).Name("teams.destroy")
			route.Post("/settings/teams/{team}/switch", teamshandler.Switch).Name("teams.switch")
			route.Patch("/settings/teams/{team}/settings/{settingGroup}/{settingKey}", teamshandler.UpdateSetting).
				Where("settingGroup", routing.Matches(`[A-Za-z0-9_-]+`)).
				Where("settingKey", routing.Matches(`[A-Za-z0-9_-]+`)).
				Name("teams.settings.update")

			route.Patch("/settings/teams/{team}/members/{user}", teamshandler.UpdateMember).Name("teams.members.update")
			route.Delete("/settings/teams/{team}/members/{user}", teamshandler.DestroyMember).Name("teams.members.destroy")

			route.Post("/settings/teams/{team}/invitations", teamshandler.StoreInvitation).
				Middleware(mw.ThrottlePerMinute(10).WithBucket("invitations")).
				Name("teams.invitations.store")
			route.Delete("/settings/teams/{team}/invitations/{invitation}", teamshandler.DestroyInvitation).
				Name("teams.invitations.destroy")
		})
	})
}
