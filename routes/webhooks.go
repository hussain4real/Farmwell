package routes

import (
	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"

	"app/handlers/webhooks"
)

// Webhooks registers stateless webhook endpoints mounted via Routes.Bare
// so Meta webhook requests bypass browser session and CSRF middleware.
func Webhooks(route *routing.Router, _ *config.Config) {
	route.Get("/webhooks/whatsapp", webhooks.Verify).
		Name("webhooks.whatsapp.verify")

	route.Post("/webhooks/whatsapp", webhooks.Receive).
		Middleware(middleware.ThrottlePerMinute(120).WithBucket("whatsapp-webhook")).
		Name("webhooks.whatsapp.receive")

	route.Post("/webhooks/paystack", webhooks.Paystack).
		Middleware(middleware.ThrottlePerMinute(120).WithBucket("paystack-webhook")).
		Name("webhooks.paystack.receive")
}
