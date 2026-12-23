package models

import (
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

// AiUsageEvent records token usage and microdollar cost telemetry for one AI invocation.
type AiUsageEvent struct {
	model.Model

	ID                     int64                    `json:"id"`
	InvocationID           string                   `json:"invocation_id"`
	TeamID                 *int64                   `json:"team_id"`
	UserID                 *int64                   `json:"user_id"`
	ImpersonatorID         *int64                   `json:"impersonator_id"`
	Feature                string                   `json:"feature"`
	AgentClass             string                   `json:"agent_class"`
	Provider               string                   `json:"provider"`
	ModelName              string                   `json:"model" db:"model"`
	ConversationID         *string                  `json:"conversation_id"`
	Status                 string                   `json:"status" db:",default"`
	IsStreamed             bool                     `json:"is_streamed" db:",default"`
	StepsCount             int64                    `json:"steps_count" db:",default"`
	ToolCallsCount         int64                    `json:"tool_calls_count" db:",default"`
	InputTokens            int64                    `json:"input_tokens" db:",default"`
	UncachedInputTokens    int64                    `json:"uncached_input_tokens" db:",default"`
	CacheReadTokens        int64                    `json:"cache_read_tokens" db:",default"`
	CacheWriteTokens       int64                    `json:"cache_write_tokens" db:",default"`
	OutputTokens           int64                    `json:"output_tokens" db:",default"`
	ReasoningTokens        int64                    `json:"reasoning_tokens" db:",default"`
	TotalTokens            int64                    `json:"total_tokens" db:",default"`
	InputCostMicrodollars  int64                    `json:"input_cost_microdollars" db:",default"`
	OutputCostMicrodollars int64                    `json:"output_cost_microdollars" db:",default"`
	CacheCostMicrodollars  int64                    `json:"cache_cost_microdollars" db:",default"`
	CostMicrodollars       int64                    `json:"cost_microdollars" db:",default"`
	PricingStatus          string                   `json:"pricing_status" db:",default"`
	DurationMs             *int64                   `json:"duration_ms"`
	ErrorMessage           *string                  `json:"error_message"`
	Metadata               *db.JSON[map[string]any] `json:"metadata"`
	OccurredAt             time.Time                `json:"occurred_at"`
	CreatedAt              time.Time                `json:"created_at"`
	UpdatedAt              time.Time                `json:"updated_at"`

	Team         *Team `json:"team,omitzero" model:"belongs_to"`
	User         *User `json:"user,omitzero" model:"belongs_to"`
	Impersonator *User `json:"impersonator,omitzero" model:"belongs_to,foreign_key=impersonator_id"`
}
