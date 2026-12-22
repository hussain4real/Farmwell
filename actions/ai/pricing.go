package ai

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"app/models"
	"app/services"
)

// NormalizeProvider delegates provider alias normalization to services.NormalizeAIProvider.
func NormalizeProvider(provider string) string {
	return services.NormalizeAIProvider(provider)
}

// ResolveModelPrice looks up the best matching AiModelPrice row using PHP CalculateAiUsageCost order:
// exact model_id, date-stripped model_id, then canonical_id (provider/model).
func ResolveModelPrice(ctx context.Context, provider, modelName string) (*models.AiModelPrice, error) {
	cleanModel := strings.TrimSpace(modelName)
	if cleanModel == "" {
		return nil, nil
	}

	normProvider := services.NormalizeAIProvider(provider)

	if exact, err := findPrice(ctx, "model_id", normProvider, cleanModel); err != nil {
		return nil, err
	} else if exact != nil {
		return exact, nil
	}

	if stripped := services.StripModelDateSuffix(cleanModel); stripped != cleanModel {
		if match, err := findPrice(ctx, "model_id", normProvider, stripped); err != nil {
			return nil, err
		} else if match != nil {
			return match, nil
		}
	}

	return findPrice(ctx, "canonical_id", normProvider, normProvider+"/"+cleanModel)
}

func findPrice(ctx context.Context, column, provider, value string) (*models.AiModelPrice, error) {
	row, err := model.Query[models.AiModelPrice]().
		WhereEq("provider", provider).
		WhereEq(column, value).
		First(ctx)
	if err != nil {
		if _, missing := errors.AsType[*db.NotFoundError](err); missing {
			return nil, nil
		}
		return nil, err
	}
	return &row, nil
}

// CalculateUsageCost calculates exact USD microdollar costs for one AI invocation.
func CalculateUsageCost(
	ctx context.Context,
	input services.AIUsageCostInput,
	resolved *models.AiModelPrice,
) (services.AIUsageCostResult, *models.AiModelPrice, error) {
	price := resolved
	if price == nil {
		var err error
		price, err = ResolveModelPrice(ctx, input.Provider, input.Model)
		if err != nil {
			return services.AIUsageCostResult{}, nil, err
		}
	}

	var record *services.AIModelPriceRecord
	if price != nil {
		rec := PriceModelToRecord(*price)
		record = &rec
	}

	return services.CalculateAIUsageCost(input, record), price, nil
}

// PriceModelToRecord converts a persisted AiModelPrice model into services.AIModelPriceRecord.
func PriceModelToRecord(price models.AiModelPrice) services.AIModelPriceRecord {
	canonicalID := ""
	if price.CanonicalID != nil {
		canonicalID = *price.CanonicalID
	}

	var tiers []services.AIModelPriceTier
	if price.Tiers != nil && len(price.Tiers.V) > 0 {
		if raw, err := json.Marshal(price.Tiers.V); err == nil {
			_ = json.Unmarshal(raw, &tiers)
		}
	}

	return services.AIModelPriceRecord{
		Provider:                 price.Provider,
		ModelID:                  price.ModelID,
		CanonicalID:              canonicalID,
		DisplayName:              price.DisplayName,
		InputCostPerMillion:      price.InputCostPerMillion.Float64(),
		OutputCostPerMillion:     price.OutputCostPerMillion.Float64(),
		CacheReadCostPerMillion:  floatPtrFromDecimal(price.CacheReadCostPerMillion),
		CacheWriteCostPerMillion: floatPtrFromDecimal(price.CacheWriteCostPerMillion),
		ReasoningCostPerMillion:  floatPtrFromDecimal(price.ReasoningCostPerMillion),
		ContextLimit:             price.ContextLimit,
		OutputLimit:              price.OutputLimit,
		Tiers:                    tiers,
		Source:                   price.Source,
	}
}

func floatPtrFromDecimal(d *numeric.Decimal) *float64 {
	if d == nil {
		return nil
	}
	v := d.Float64()
	return &v
}
