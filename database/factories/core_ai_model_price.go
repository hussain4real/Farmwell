package factories

import (
	"go.laravel.com/factory"
	"go.laravel.com/numeric"

	"app/models"
)

// AiModelPrice creates a models.dev pricing record.
var AiModelPrice = factory.New(func(fake *factory.Faker) models.AiModelPrice {
	modelID := "gpt-6.2-sol-" + fake.Unique().Alphanumeric(6)
	canonicalID := "openai/" + modelID
	cacheRead := numeric.MustParse("0.100000")
	cacheWrite := numeric.MustParse("2.500000")
	contextLimit := int64(1_050_000)
	outputLimit := int64(128_000)

	return models.AiModelPrice{
		Provider:                 "openai",
		ModelID:                  modelID,
		CanonicalID:              &canonicalID,
		DisplayName:              "GPT-6.2 Sol",
		InputCostPerMillion:      numeric.MustParse("2.000000"),
		OutputCostPerMillion:     numeric.MustParse("10.000000"),
		CacheReadCostPerMillion:  &cacheRead,
		CacheWriteCostPerMillion: &cacheWrite,
		ContextLimit:             &contextLimit,
		OutputLimit:              &outputLimit,
		Source:                   "models.dev",
		SyncedAt:                 fake.Now(),
	}
})
