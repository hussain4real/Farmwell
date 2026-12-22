package models

import (
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
)

// AiModelPrice stores synchronized per-million-token pricing for an AI provider model.
type AiModelPrice struct {
	model.Model

	ID                       int64                      `json:"id"`
	Provider                 string                     `json:"provider"`
	ModelID                  string                     `json:"model_id"`
	CanonicalID              *string                    `json:"canonical_id"`
	DisplayName              string                     `json:"display_name"`
	InputCostPerMillion      numeric.Decimal            `json:"input_cost_per_million"`
	OutputCostPerMillion     numeric.Decimal            `json:"output_cost_per_million"`
	CacheReadCostPerMillion  *numeric.Decimal           `json:"cache_read_cost_per_million"`
	CacheWriteCostPerMillion *numeric.Decimal           `json:"cache_write_cost_per_million"`
	ReasoningCostPerMillion  *numeric.Decimal           `json:"reasoning_cost_per_million"`
	ContextLimit             *int64                     `json:"context_limit"`
	OutputLimit              *int64                     `json:"output_limit"`
	Tiers                    *db.JSON[[]map[string]any] `json:"tiers"`
	Source                   string                     `json:"source" db:",default"`
	SyncedAt                 time.Time                  `json:"synced_at"`
	CreatedAt                time.Time                  `json:"created_at"`
	UpdatedAt                time.Time                  `json:"updated_at"`
}
