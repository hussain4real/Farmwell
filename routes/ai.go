package routes

import (
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"

	"app/handlers/aisummaries"
	"app/handlers/assistant"
	appmiddleware "app/middleware"
)

// RegisterAI registers team-scoped assistant and AI summary routes beneath middleware.TeamRoutePrefix.
func RegisterAI(route *routing.Router, _ *config.Config) {
	aiAssistant := middleware.ThrottlePerMinute(20).WithBucket("ai-assistant")
	aiGeneration := middleware.ThrottlePerMinute(10).WithBucket("ai-generation")
	attachmentThrottle := middleware.ThrottlePerMinute(120).WithBucket("assistant-attachments")
	conversationsThrottle := middleware.ThrottlePerMinute(60).WithBucket("assistant-conversations")

	route.Prefix(appmiddleware.TeamRoutePrefix).
		Middleware(
			auth.Authenticate{},
			appmiddleware.EnsureContactIsVerified{},
			appmiddleware.EnsureTeamMembership{},
		).
		Group(func(route *routing.Router) {
			route.Get("/assistant/messages/{message}/attachments/{index}", assistant.Attachment).
				Where("index", routing.Number).
				Middleware(attachmentThrottle).
				Name("assistant.attachments.show")

			route.Prefix("/assistant/conversations").
				Name("assistant.conversations.").
				Middleware(conversationsThrottle).
				Group(func(route *routing.Router) {
					route.Get("/", assistant.Conversations).Name("index")
					route.Patch("/{conversation}", assistant.Update).Name("update")
				})

			route.Prefix("/assistant").
				Name("assistant.").
				Middleware(aiAssistant).
				Group(func(route *routing.Router) {
					route.Get("/", assistant.Index).Name("index")
					route.Post("/messages", assistant.Send).Name("messages.store")
					route.Get("/conversations/{conversation}/suggestions", assistant.Suggestions).Name("suggestions.index")
					route.Post("/conversations/{conversation}/approvals", assistant.ResolveApprovals).Name("approvals.store")
					route.Delete("/conversations/{conversation}", assistant.Destroy).Name("conversations.destroy")
				})

			route.Prefix("/ai-summaries").
				Name("ai-summaries.").
				Group(func(route *routing.Router) {
					route.Get("/", aisummaries.Index).Name("index")
					route.Post("/", aisummaries.Store).Middleware(aiGeneration).Name("store")
					route.Patch("/{ai_summary}", aisummaries.Review).Where("ai_summary", routing.Number).Name("review")
					route.Patch("/{ai_summary}/publish", aisummaries.Publish).Where("ai_summary", routing.Number).Name("publish")
					route.Patch("/{ai_summary}/withdraw", aisummaries.Withdraw).Where("ai_summary", routing.Number).Name("withdraw")
				})
		})
}
