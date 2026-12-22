package commands

import (
	"context"
	"encoding/json"
	"strconv"
	"time"

	"go.laravel.com/console"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/services"
)

// PricingSyncResult reports the outcome of syncing models.dev rates and repricing usage events.
type PricingSyncResult struct {
	SyncedModels   int    `json:"synced_models"`
	RepricedEvents int    `json:"repriced_events"`
	SyncedAt       string `json:"synced_at"`
}

// SyncAiModelPrices fetches models.dev token pricing and re-prices unpriced AI usage events.
type SyncAiModelPrices struct{}

func (*SyncAiModelPrices) Name() string { return "ai:sync-model-prices" }
func (*SyncAiModelPrices) Description() string {
	return "Sync AI model token pricing from models.dev and re-price unpriced usage events"
}

func (*SyncAiModelPrices) Run(ctx context.Context, c *console.Console) error {
	result, err := SyncModelsDevPricing(ctx)
	if err != nil {
		return err
	}

	c.Successf("Synced %d models from models.dev and repriced %d usage events.", result.SyncedModels, result.RepricedEvents)
	return nil
}

// SyncModelsDevPricing downloads models.dev pricing via services.From(ctx).AIPricing,
// upserts ai_model_prices rows, and retroactively prices unpriced ai_usage_events.
func SyncModelsDevPricing(ctx context.Context) (PricingSyncResult, error) {
	records, err := services.From(ctx).AIPricing.FetchCatalog(ctx)
	if err != nil {
		return PricingSyncResult{}, err
	}

	syncedAt := date.Now(ctx).UTC()
	rows := make([]db.Values, 0, len(records))
	for _, rec := range records {
		var tiersVal any
		if len(rec.Tiers) > 0 {
			encoded, err := json.Marshal(rec.Tiers)
			if err != nil {
				return PricingSyncResult{}, err
			}
			tiersVal = string(encoded)
		}

		rows = append(rows, db.Values{
			"provider":                     rec.Provider,
			"model_id":                     rec.ModelID,
			"canonical_id":                 rec.CanonicalID,
			"display_name":                 rec.DisplayName,
			"input_cost_per_million":       formatDecimal6(rec.InputCostPerMillion),
			"output_cost_per_million":      formatDecimal6(rec.OutputCostPerMillion),
			"cache_read_cost_per_million":  optionalDecimal6(rec.CacheReadCostPerMillion),
			"cache_write_cost_per_million": optionalDecimal6(rec.CacheWriteCostPerMillion),
			"reasoning_cost_per_million":   optionalDecimal6(rec.ReasoningCostPerMillion),
			"context_limit":                rec.ContextLimit,
			"output_limit":                 rec.OutputLimit,
			"tiers":                        tiersVal,
			"source":                       "models.dev",
			"synced_at":                    syncedAt,
			"created_at":                   syncedAt,
			"updated_at":                   syncedAt,
		})
	}

	const chunkSize = 100
	updateCols := []string{
		"canonical_id",
		"display_name",
		"input_cost_per_million",
		"output_cost_per_million",
		"cache_read_cost_per_million",
		"cache_write_cost_per_million",
		"reasoning_cost_per_million",
		"context_limit",
		"output_limit",
		"tiers",
		"source",
		"synced_at",
		"updated_at",
	}
	for start := 0; start < len(rows); start += chunkSize {
		end := min(start+chunkSize, len(rows))
		if _, err := db.Table("ai_model_prices").Upsert(ctx, rows[start:end], []string{"provider", "model_id"}, updateCols); err != nil {
			return PricingSyncResult{}, err
		}
	}

	repriced, err := repriceUnpricedEvents(ctx)
	if err != nil {
		return PricingSyncResult{}, err
	}

	return PricingSyncResult{
		SyncedModels:   len(rows),
		RepricedEvents: repriced,
		SyncedAt:       syncedAt.Format(time.RFC3339),
	}, nil
}

func repriceUnpricedEvents(ctx context.Context) (int, error) {
	repriced := 0
	var lastID int64

	for {
		events, err := model.Query[models.AiUsageEvent]().
			WhereEq("pricing_status", "unpriced").
			Where("id", ">", lastID).
			OrderBy("id").
			Limit(100).
			Get(ctx)
		if err != nil {
			return repriced, err
		}
		if len(events) == 0 {
			break
		}

		for _, ev := range events {
			lastID = ev.ID
			price := lookupAIModelPrice(ctx, ev.Provider, ev.ModelName)
			cost := services.CalculateAIUsageCost(services.AIUsageCostInput{
				Provider:         ev.Provider,
				Model:            ev.ModelName,
				InputTokens:      ev.InputTokens,
				OutputTokens:     ev.OutputTokens,
				CacheReadTokens:  ev.CacheReadTokens,
				CacheWriteTokens: ev.CacheWriteTokens,
				ReasoningTokens:  ev.ReasoningTokens,
			}, price)
			if cost.PricingStatus != "priced" {
				continue
			}

			if err := model.Update(ctx, &ev, db.Values{
				"pricing_status":           "priced",
				"uncached_input_tokens":    cost.UncachedInputTokens,
				"input_cost_microdollars":  cost.InputCostMicrodollars,
				"output_cost_microdollars": cost.OutputCostMicrodollars,
				"cache_cost_microdollars":  cost.CacheCostMicrodollars,
				"cost_microdollars":        cost.CostMicrodollars,
			}); err != nil {
				return repriced, err
			}
			repriced++
		}

		if len(events) < 100 {
			break
		}
	}

	return repriced, nil
}

func lookupAIModelPrice(ctx context.Context, provider, modelName string) *services.AIModelPriceRecord {
	return services.ResolveModelPrice(provider, modelName, func(normProvider, modelID, canonicalID string) *services.AIModelPriceRecord {
		query := model.Query[models.AiModelPrice]().WhereEq("provider", normProvider)
		if modelID != "" {
			query = query.WhereEq("model_id", modelID)
		} else {
			query = query.WhereEq("canonical_id", canonicalID)
		}

		row, err := query.First(ctx)
		if err != nil {
			return nil
		}
		return toAIModelPriceRecord(row)
	})
}

func toAIModelPriceRecord(row models.AiModelPrice) *services.AIModelPriceRecord {
	rec := &services.AIModelPriceRecord{
		Provider:             row.Provider,
		ModelID:              row.ModelID,
		DisplayName:          row.DisplayName,
		InputCostPerMillion:  row.InputCostPerMillion.Float64(),
		OutputCostPerMillion: row.OutputCostPerMillion.Float64(),
		ContextLimit:         row.ContextLimit,
		OutputLimit:          row.OutputLimit,
		Source:               row.Source,
	}
	if row.CanonicalID != nil {
		rec.CanonicalID = *row.CanonicalID
	}
	if row.CacheReadCostPerMillion != nil {
		v := row.CacheReadCostPerMillion.Float64()
		rec.CacheReadCostPerMillion = &v
	}
	if row.CacheWriteCostPerMillion != nil {
		v := row.CacheWriteCostPerMillion.Float64()
		rec.CacheWriteCostPerMillion = &v
	}
	if row.ReasoningCostPerMillion != nil {
		v := row.ReasoningCostPerMillion.Float64()
		rec.ReasoningCostPerMillion = &v
	}
	if row.Tiers != nil && len(row.Tiers.V) > 0 {
		raw, err := json.Marshal(row.Tiers.V)
		if err == nil {
			var tiers []services.AIModelPriceTier
			if json.Unmarshal(raw, &tiers) == nil {
				rec.Tiers = tiers
			}
		}
	}
	return rec
}

func formatDecimal6(v float64) string {
	return strconv.FormatFloat(v, 'f', 6, 64)
}

func optionalDecimal6(v *float64) any {
	if v == nil {
		return nil
	}
	return formatDecimal6(*v)
}
