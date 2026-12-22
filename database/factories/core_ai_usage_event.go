package factories

import (
	"go.laravel.com/factory"

	"app/models"
)

// AiUsageEvent creates a completed AI assistant usage telemetry row.
var AiUsageEvent = factory.New(func(fake *factory.Faker) models.AiUsageEvent {
	conversationID := fake.UUID()
	durationMs := int64(450)

	return models.AiUsageEvent{
		InvocationID:           fake.UUID(),
		Feature:                "assistant",
		AgentClass:             "agents.FarmwellAssistant",
		Provider:               "openai",
		ModelName:              "gpt-6.2-sol",
		ConversationID:         &conversationID,
		Status:                 "completed",
		IsStreamed:             true,
		StepsCount:             1,
		ToolCallsCount:         0,
		InputTokens:            1000,
		UncachedInputTokens:    1000,
		CacheReadTokens:        0,
		CacheWriteTokens:       0,
		OutputTokens:           500,
		ReasoningTokens:        0,
		TotalTokens:            1500,
		InputCostMicrodollars:  2000,
		OutputCostMicrodollars: 5000,
		CacheCostMicrodollars:  0,
		CostMicrodollars:       7000,
		PricingStatus:          "priced",
		DurationMs:             &durationMs,
		OccurredAt:             fake.Now(),
	}
}).For(Team, "team").For(User, "user")
