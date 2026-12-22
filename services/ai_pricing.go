package services

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"time"

	"go.laravel.com/httpclient"
)

const (
	DefaultModelsDevURL            = "https://models.dev/api.json"
	DefaultModelsDevTimeoutSeconds = 15
)

// ModelsDevProviderMap mirrors SyncModelsDevPricing::ProviderMap.
var ModelsDevProviderMap = map[string]string{
	"openai":         "openai",
	"anthropic":      "anthropic",
	"google":         "gemini",
	"deepseek":       "deepseek",
	"mistral":        "mistral",
	"groq":           "groq",
	"xai":            "xai",
	"cohere":         "cohere",
	"openrouter":     "openrouter",
	"azure":          "azure",
	"amazon-bedrock": "bedrock",
}

// AIProviderAliases mirrors CalculateAiUsageCost::ProviderAliases.
var AIProviderAliases = map[string]string{
	"google":         "gemini",
	"amazon-bedrock": "bedrock",
}

var modelDateSuffixPattern = regexp.MustCompile(`-(?:20\d{2}-?\d{2}-?\d{2})$`)

type AIModelTierMeta struct {
	Type string `json:"type"`
	Size int64  `json:"size"`
}

type AIModelPriceTier struct {
	Tier       AIModelTierMeta `json:"tier"`
	Input      *float64        `json:"input,omitempty"`
	Output     *float64        `json:"output,omitempty"`
	CacheRead  *float64        `json:"cache_read,omitempty"`
	CacheWrite *float64        `json:"cache_write,omitempty"`
	Reasoning  *float64        `json:"reasoning,omitempty"`
}

// AIModelPriceRecord is a plain struct parsed from models.dev (independent of models/).
type AIModelPriceRecord struct {
	Provider                 string
	ModelID                  string
	CanonicalID              string
	DisplayName              string
	InputCostPerMillion      float64
	OutputCostPerMillion     float64
	CacheReadCostPerMillion  *float64
	CacheWriteCostPerMillion *float64
	ReasoningCostPerMillion  *float64
	ContextLimit             *int64
	OutputLimit              *int64
	Tiers                    []AIModelPriceTier
	Source                   string
}

type AIUsageCostInput struct {
	Provider         string
	Model            string
	InputTokens      int64
	OutputTokens     int64
	CacheReadTokens  int64
	CacheWriteTokens int64
	ReasoningTokens  int64
}

type AIUsageCostResult struct {
	PricingStatus                     string
	InputCostMicrodollars             int64
	OutputCostMicrodollars            int64
	CacheCostMicrodollars             int64
	CostMicrodollars                  int64
	EstimatedCacheSavingsMicrodollars int64
	UncachedInputTokens               int64
	Price                             *AIModelPriceRecord
}

type AIPricingClient struct {
	url     string
	timeout time.Duration
}

func NewAIPricingClient(modelsDevURL string, timeoutSeconds int) *AIPricingClient {
	if timeoutSeconds <= 0 {
		timeoutSeconds = DefaultModelsDevTimeoutSeconds
	}
	if timeoutSeconds < 3 {
		timeoutSeconds = 3
	}
	return &AIPricingClient{
		url:     cmp.Or(modelsDevURL, DefaultModelsDevURL),
		timeout: time.Duration(timeoutSeconds) * time.Second,
	}
}

// FetchCatalog downloads and parses model pricing entries from models.dev.
func (c *AIPricingClient) FetchCatalog(ctx context.Context) ([]AIModelPriceRecord, error) {
	res, err := httpclient.Timeout(c.timeout).
		AcceptJSON().
		EnsureSuccessful().
		Get(ctx, c.url)
	if err != nil {
		return nil, fmt.Errorf("ai pricing: fetch models.dev catalog: %w", err)
	}

	var catalog map[string]struct {
		Models map[string]struct {
			ID               string `json:"id"`
			CanonicalModelID string `json:"canonical_model_id"`
			Name             string `json:"name"`
			Cost             *struct {
				Input      *float64           `json:"input"`
				Output     *float64           `json:"output"`
				CacheRead  *float64           `json:"cache_read"`
				CacheWrite *float64           `json:"cache_write"`
				Reasoning  *float64           `json:"reasoning"`
				Tiers      []AIModelPriceTier `json:"tiers"`
			} `json:"cost"`
			Limit *struct {
				Context *int64 `json:"context"`
				Output  *int64 `json:"output"`
			} `json:"limit"`
		} `json:"models"`
	}
	if err := json.Unmarshal(res.Body, &catalog); err != nil || catalog == nil {
		return nil, errors.New("Invalid models.dev catalog payload.")
	}

	records := make([]AIModelPriceRecord, 0)
	for catalogProvider, farmwellProvider := range ModelsDevProviderMap {
		entry, ok := catalog[catalogProvider]
		if !ok || entry.Models == nil {
			continue
		}

		for modelKey, modelData := range entry.Models {
			if modelData.Cost == nil || modelData.Cost.Input == nil || modelData.Cost.Output == nil {
				continue
			}

			modelID := cmp.Or(modelData.ID, modelKey)
			canonicalID := cmp.Or(modelData.CanonicalModelID, farmwellProvider+"/"+modelID)
			displayName := cmp.Or(modelData.Name, modelID)

			var contextLimit, outputLimit *int64
			if modelData.Limit != nil {
				if modelData.Limit.Context != nil && *modelData.Limit.Context > 0 {
					v := *modelData.Limit.Context
					contextLimit = &v
				}
				if modelData.Limit.Output != nil && *modelData.Limit.Output > 0 {
					v := *modelData.Limit.Output
					outputLimit = &v
				}
			}

			records = append(records, AIModelPriceRecord{
				Provider:                 farmwellProvider,
				ModelID:                  modelID,
				CanonicalID:              canonicalID,
				DisplayName:              displayName,
				InputCostPerMillion:      *modelData.Cost.Input,
				OutputCostPerMillion:     *modelData.Cost.Output,
				CacheReadCostPerMillion:  cloneFloatPtr(modelData.Cost.CacheRead),
				CacheWriteCostPerMillion: cloneFloatPtr(modelData.Cost.CacheWrite),
				ReasoningCostPerMillion:  cloneFloatPtr(modelData.Cost.Reasoning),
				ContextLimit:             contextLimit,
				OutputLimit:              outputLimit,
				Tiers:                    modelData.Cost.Tiers,
				Source:                   "models.dev",
			})
		}
	}

	sort.Slice(records, func(i, j int) bool {
		if records[i].Provider != records[j].Provider {
			return records[i].Provider < records[j].Provider
		}
		return records[i].ModelID < records[j].ModelID
	})

	return records, nil
}

// NormalizeAIProvider lowercases and maps provider aliases to Farmwell canonical names.
func NormalizeAIProvider(provider string) string {
	normalized := strings.ToLower(strings.TrimSpace(provider))
	if alias, ok := AIProviderAliases[normalized]; ok {
		return alias
	}
	return normalized
}

// StripModelDateSuffix removes trailing date snapshots (e.g. -2026-10-01 or -20261001).
func StripModelDateSuffix(model string) string {
	return modelDateSuffixPattern.ReplaceAllString(strings.TrimSpace(model), "")
}

// ResolveModelPrice mirrors CalculateAiUsageCost::resolvePrice lookup order:
// exact model_id, date-stripped model_id, then canonical_id (provider/model).
func ResolveModelPrice(
	provider string,
	model string,
	lookup func(normalizedProvider, modelID, canonicalID string) *AIModelPriceRecord,
) *AIModelPriceRecord {
	cleanModel := strings.TrimSpace(model)
	if cleanModel == "" || lookup == nil {
		return nil
	}
	normProvider := NormalizeAIProvider(provider)

	if exact := lookup(normProvider, cleanModel, ""); exact != nil {
		return exact
	}
	if stripped := StripModelDateSuffix(cleanModel); stripped != cleanModel {
		if match := lookup(normProvider, stripped, ""); match != nil {
			return match
		}
	}
	return lookup(normProvider, "", normProvider+"/"+cleanModel)
}

type effectiveModelRates struct {
	input      float64
	output     float64
	cacheRead  *float64
	cacheWrite *float64
	reasoning  *float64
}

// CalculateAIUsageCost calculates exact USD microdollar cost components for one invocation.
func CalculateAIUsageCost(input AIUsageCostInput, resolvedPrice *AIModelPriceRecord) AIUsageCostResult {
	uncachedInput := max(0, input.InputTokens-input.CacheReadTokens-input.CacheWriteTokens)

	var rates effectiveModelRates
	if resolvedPrice == nil {
		fallback, ok := fallbackModelRates(input.Provider, input.Model)
		if !ok {
			return AIUsageCostResult{
				PricingStatus:       "unpriced",
				UncachedInputTokens: uncachedInput,
			}
		}
		rates = fallback
	} else {
		rates = effectiveRatesFor(resolvedPrice, input.InputTokens)
	}

	inputRate := rates.input
	outputRate := rates.output
	cacheReadRate := inputRate
	if rates.cacheRead != nil {
		cacheReadRate = *rates.cacheRead
	}
	cacheWriteRate := inputRate
	if rates.cacheWrite != nil {
		cacheWriteRate = *rates.cacheWrite
	}

	// Rates are USD per 1M tokens, so (tokens * rate) equals microdollars ($1e-6).
	inputMicro := int64(math.Round(float64(uncachedInput) * inputRate))
	cacheMicro := int64(math.Round(float64(input.CacheReadTokens)*cacheReadRate + float64(input.CacheWriteTokens)*cacheWriteRate))

	var outputMicro int64
	if rates.reasoning != nil && input.ReasoningTokens > 0 {
		nonReasoning := max(0, input.OutputTokens-input.ReasoningTokens)
		outputMicro = int64(math.Round(float64(nonReasoning)*outputRate + float64(input.ReasoningTokens)*(*rates.reasoning)))
	} else {
		outputMicro = int64(math.Round(float64(input.OutputTokens) * outputRate))
	}

	cacheSavings := int64(math.Round(float64(input.CacheReadTokens) * math.Max(0, inputRate-cacheReadRate)))

	return AIUsageCostResult{
		PricingStatus:                     "priced",
		InputCostMicrodollars:             inputMicro,
		OutputCostMicrodollars:            outputMicro,
		CacheCostMicrodollars:             cacheMicro,
		CostMicrodollars:                  inputMicro + cacheMicro + outputMicro,
		EstimatedCacheSavingsMicrodollars: cacheSavings,
		UncachedInputTokens:               uncachedInput,
		Price:                             resolvedPrice,
	}
}

func effectiveRatesFor(price *AIModelPriceRecord, inputTokens int64) effectiveModelRates {
	rates := effectiveModelRates{
		input:      price.InputCostPerMillion,
		output:     price.OutputCostPerMillion,
		cacheRead:  cloneFloatPtr(price.CacheReadCostPerMillion),
		cacheWrite: cloneFloatPtr(price.CacheWriteCostPerMillion),
		reasoning:  cloneFloatPtr(price.ReasoningCostPerMillion),
	}

	var matchedThreshold int64
	for _, tier := range price.Tiers {
		if tier.Tier.Type != "context" {
			continue
		}
		threshold := tier.Tier.Size
		if threshold <= 0 || inputTokens <= threshold || threshold < matchedThreshold {
			continue
		}
		matchedThreshold = threshold
		if tier.Input != nil {
			rates.input = *tier.Input
		}
		if tier.Output != nil {
			rates.output = *tier.Output
		}
		if tier.CacheRead != nil {
			rates.cacheRead = cloneFloatPtr(tier.CacheRead)
		}
		if tier.CacheWrite != nil {
			rates.cacheWrite = cloneFloatPtr(tier.CacheWrite)
		}
		if tier.Reasoning != nil {
			rates.reasoning = cloneFloatPtr(tier.Reasoning)
		}
	}

	return rates
}

func fallbackModelRates(provider, model string) (effectiveModelRates, bool) {
	if NormalizeAIProvider(provider) == "gemini" && strings.ToLower(strings.TrimSpace(model)) == "gemini-decision-1" {
		return effectiveModelRates{
			input:  0.10,
			output: 0.0,
		}, true
	}
	return effectiveModelRates{}, false
}

func cloneFloatPtr(v *float64) *float64 {
	if v == nil {
		return nil
	}
	c := *v
	return &c
}
