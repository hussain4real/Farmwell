package factories

import (
	"go.laravel.com/factory"

	"app/models"
)

// AiSummary creates a queued investor progress AI summary.
var AiSummary = factory.New(func(_ *factory.Faker) models.AiSummary {
	return models.AiSummary{
		Type:   "investor_progress",
		Status: "queued",
	}
}).For(Team, "team").For(User, "requested_by")
