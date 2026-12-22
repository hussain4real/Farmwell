package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"app/models"
	"app/services"
)

// SyncPricingResult summarizes a models.dev catalog synchronization run.
type SyncPricingResult struct {
	SyncedModels   int    `json:"synced_models"`
	RepricedEvents int    `json:"repriced_events"`
	SyncedAt       string `json:"synced_at"`
}

// SyncModelsDevPricing downloads models.dev pricing, upserts ai_model_prices in chunks of 100,
// and retroactively prices previously unpriced ai_usage_events.
func SyncModelsDevPricing(ctx context.Context) (SyncPricingResult, error) {
	svc := services.From(ctx)
	if svc == nil || svc.AIPricing == nil {
		return SyncPricingResult{}, fmt.Errorf("ai pricing client is not configured")
	}

	records, err := svc.AIPricing.FetchCatalog(ctx)
	if err != nil {
		return SyncPricingResult{}, err
	}

	syncedAt := date.Now(ctx).UTC()
	rows := make([]db.Values, 0, len(records))
	for _, rec := range records {
		var tiers any
		if len(rec.Tiers) > 0 {
			if raw, marshalErr := json.Marshal(rec.Tiers); marshalErr == nil {
				tiers = string(raw)
			}
		}

		rows = append(rows, db.Values{
			"provider":                     rec.Provider,
			"model_id":                     rec.ModelID,
			"canonical_id":                 nullIfEmpty(rec.CanonicalID),
			"display_name":                 rec.DisplayName,
			"input_cost_per_million":       decimalFromFloat6(rec.InputCostPerMillion),
			"output_cost_per_million":      decimalFromFloat6(rec.OutputCostPerMillion),
			"cache_read_cost_per_million":  decimalPtrFromFloat6(rec.CacheReadCostPerMillion),
			"cache_write_cost_per_million": decimalPtrFromFloat6(rec.CacheWriteCostPerMillion),
			"reasoning_cost_per_million":   decimalPtrFromFloat6(rec.ReasoningCostPerMillion),
			"context_limit":                rec.ContextLimit,
			"output_limit":                 rec.OutputLimit,
			"tiers":                        tiers,
			"source":                       rec.Source,
			"synced_at":                    syncedAt,
			"created_at":                   syncedAt,
			"updated_at":                   syncedAt,
		})
	}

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

	const chunkSize = 100
	for start := 0; start < len(rows); start += chunkSize {
		end := min(start+chunkSize, len(rows))
		if _, err := db.Table("ai_model_prices").Upsert(ctx, rows[start:end], []string{"provider", "model_id"}, updateCols); err != nil {
			return SyncPricingResult{}, err
		}
	}

	repriced, err := repriceUnpricedEvents(ctx)
	if err != nil {
		return SyncPricingResult{}, err
	}

	return SyncPricingResult{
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

		for i := range events {
			ev := &events[i]
			lastID = ev.ID

			res, _, err := CalculateUsageCost(ctx, services.AIUsageCostInput{
				Provider:         ev.Provider,
				Model:            ev.ModelName,
				InputTokens:      ev.InputTokens,
				OutputTokens:     ev.OutputTokens,
				CacheReadTokens:  ev.CacheReadTokens,
				CacheWriteTokens: ev.CacheWriteTokens,
				ReasoningTokens:  ev.ReasoningTokens,
			}, nil)
			if err != nil {
				return repriced, err
			}
			if res.PricingStatus != "priced" {
				continue
			}

			if err := model.Update(ctx, ev, db.Values{
				"pricing_status":           "priced",
				"uncached_input_tokens":    res.UncachedInputTokens,
				"input_cost_microdollars":  res.InputCostMicrodollars,
				"output_cost_microdollars": res.OutputCostMicrodollars,
				"cache_cost_microdollars":  res.CacheCostMicrodollars,
				"cost_microdollars":        res.CostMicrodollars,
			}); err != nil {
				return repriced, err
			}
			repriced++
		}
	}

	return repriced, nil
}

func decimalFromFloat6(v float64) numeric.Decimal {
	return numeric.MustParse(fmt.Sprintf("%.6f", v))
}

func decimalPtrFromFloat6(v *float64) *numeric.Decimal {
	if v == nil {
		return nil
	}
	d := decimalFromFloat6(*v)
	return &d
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}
