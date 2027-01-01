package platform

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/pagination"

	aiactions "app/actions/ai"
	"app/enums"
	"app/models"
	"app/services"
)

var aiUsageRangeDays = map[string]int{
	"7d":  7,
	"30d": 30,
	"90d": 90,
}

const (
	aiUsagePageSize   = 20
	aiUsageExportStep = 500
)

type aiUsageFilters struct {
	Range   string  `json:"range"`
	TeamID  *int64  `json:"team_id"`
	UserID  *int64  `json:"user_id"`
	Feature *string `json:"feature"`
	Model   *string `json:"model"`
	Status  *string `json:"status"`
}

type aiUsageSummary struct {
	TotalCostMicrodollars             int64    `json:"totalCostMicrodollars"`
	PreviousCostMicrodollars          *int64   `json:"previousCostMicrodollars"`
	CostDeltaPercent                  *float64 `json:"costDeltaPercent"`
	InputCostMicrodollars             int64    `json:"inputCostMicrodollars"`
	OutputCostMicrodollars            int64    `json:"outputCostMicrodollars"`
	CacheCostMicrodollars             int64    `json:"cacheCostMicrodollars"`
	EstimatedCacheSavingsMicrodollars int64    `json:"estimatedCacheSavingsMicrodollars"`
	TotalCalls                        int      `json:"totalCalls"`
	CompletedCalls                    int      `json:"completedCalls"`
	PausedCalls                       int      `json:"pausedCalls"`
	FailedCalls                       int      `json:"failedCalls"`
	SuccessRatePercent                float64  `json:"successRatePercent"`
	TotalInputTokens                  int64    `json:"totalInputTokens"`
	UncachedInputTokens               int64    `json:"uncachedInputTokens"`
	CacheReadTokens                   int64    `json:"cacheReadTokens"`
	CacheWriteTokens                  int64    `json:"cacheWriteTokens"`
	TotalOutputTokens                 int64    `json:"totalOutputTokens"`
	ReasoningTokens                   int64    `json:"reasoningTokens"`
	TotalTokens                       int64    `json:"totalTokens"`
	CacheHitRatePercent               float64  `json:"cacheHitRatePercent"`
	AvgCostMicrodollars               int64    `json:"avgCostMicrodollars"`
	AvgDurationMs                     *int64   `json:"avgDurationMs"`
	AvgStepsPerCall                   float64  `json:"avgStepsPerCall"`
	TotalToolCalls                    int64    `json:"totalToolCalls"`
	ActiveUsers                       int      `json:"activeUsers"`
	ActiveWorkspaces                  int      `json:"activeWorkspaces"`
	UnpricedCalls                     int      `json:"unpricedCalls"`
}

type aiDailyPoint struct {
	Date                   string `json:"date"`
	Label                  string `json:"label"`
	CostMicrodollars       int64  `json:"costMicrodollars"`
	InputCostMicrodollars  int64  `json:"inputCostMicrodollars"`
	OutputCostMicrodollars int64  `json:"outputCostMicrodollars"`
	CacheCostMicrodollars  int64  `json:"cacheCostMicrodollars"`
	Calls                  int    `json:"calls"`
	FailedCalls            int    `json:"failedCalls"`
	InputTokens            int64  `json:"inputTokens"`
	OutputTokens           int64  `json:"outputTokens"`
	CacheReadTokens        int64  `json:"cacheReadTokens"`
	TotalTokens            int64  `json:"totalTokens"`
}

type aiFeatureBreakdown struct {
	Feature          string  `json:"feature"`
	Label            string  `json:"label"`
	Calls            int     `json:"calls"`
	FailedCalls      int     `json:"failedCalls"`
	ToolCalls        int64   `json:"toolCalls"`
	InputTokens      int64   `json:"inputTokens"`
	OutputTokens     int64   `json:"outputTokens"`
	TotalTokens      int64   `json:"totalTokens"`
	CostMicrodollars int64   `json:"costMicrodollars"`
	SharePercent     float64 `json:"sharePercent"`
}

type aiModelBreakdown struct {
	Provider         string   `json:"provider"`
	Model            string   `json:"model"`
	DisplayName      string   `json:"displayName"`
	Calls            int      `json:"calls"`
	InputTokens      int64    `json:"inputTokens"`
	OutputTokens     int64    `json:"outputTokens"`
	CacheReadTokens  int64    `json:"cacheReadTokens"`
	TotalTokens      int64    `json:"totalTokens"`
	CostMicrodollars int64    `json:"costMicrodollars"`
	SharePercent     float64  `json:"sharePercent"`
	InputPerMillion  *float64 `json:"inputPerMillion"`
	OutputPerMillion *float64 `json:"outputPerMillion"`
}

type aiUserBreakdown struct {
	UserID              *int64  `json:"userId"`
	Name                string  `json:"name"`
	Email               *string `json:"email"`
	Calls               int     `json:"calls"`
	InputTokens         int64   `json:"inputTokens"`
	OutputTokens        int64   `json:"outputTokens"`
	TotalTokens         int64   `json:"totalTokens"`
	AvgCostMicrodollars int64   `json:"avgCostMicrodollars"`
	CostMicrodollars    int64   `json:"costMicrodollars"`
	SharePercent        float64 `json:"sharePercent"`
}

type aiWorkspaceBreakdown struct {
	TeamID           *int64  `json:"teamId"`
	Name             string  `json:"name"`
	Slug             *string `json:"slug"`
	PlanLabel        *string `json:"planLabel"`
	ActiveUsers      int     `json:"activeUsers"`
	Calls            int     `json:"calls"`
	TotalTokens      int64   `json:"totalTokens"`
	CostMicrodollars int64   `json:"costMicrodollars"`
	SharePercent     float64 `json:"sharePercent"`
}

type aiRecentCallUser struct {
	ID    int64   `json:"id"`
	Name  string  `json:"name"`
	Email *string `json:"email"`
}

type aiRecentCallImpersonator struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type aiRecentCallTeam struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Slug string `json:"slug"`
}

type aiRecentCall struct {
	ID                  int64                     `json:"id"`
	Feature             string                    `json:"feature"`
	FeatureLabel        string                    `json:"featureLabel"`
	Provider            string                    `json:"provider"`
	Model               string                    `json:"model"`
	Status              string                    `json:"status"`
	IsStreamed          bool                      `json:"isStreamed"`
	StepsCount          int64                     `json:"stepsCount"`
	ToolCallsCount      int64                     `json:"toolCallsCount"`
	InputTokens         int64                     `json:"inputTokens"`
	CacheReadTokens     int64                     `json:"cacheReadTokens"`
	OutputTokens        int64                     `json:"outputTokens"`
	TotalTokens         int64                     `json:"totalTokens"`
	CostMicrodollars    int64                     `json:"costMicrodollars"`
	PricingStatus       string                    `json:"pricingStatus"`
	DurationMs          *int64                    `json:"durationMs"`
	ErrorMessage        *string                   `json:"errorMessage"`
	OccurredAt          string                    `json:"occurredAt"`
	OccurredAtFormatted string                    `json:"occurredAtFormatted"`
	User                *aiRecentCallUser         `json:"user"`
	Impersonator        *aiRecentCallImpersonator `json:"impersonator"`
	Team                *aiRecentCallTeam         `json:"team"`
}

type aiModelRouting struct {
	RoutedCalls              int               `json:"routedCalls"`
	FastCalls                int               `json:"fastCalls"`
	FastSharePercent         float64           `json:"fastSharePercent"`
	FastAvgDurationMs        *int64            `json:"fastAvgDurationMs"`
	FastAvgTokens            int64             `json:"fastAvgTokens"`
	FastCostMicrodollars     int64             `json:"fastCostMicrodollars"`
	FlagshipCalls            int               `json:"flagshipCalls"`
	FlagshipSharePercent     float64           `json:"flagshipSharePercent"`
	FlagshipAvgDurationMs    *int64            `json:"flagshipAvgDurationMs"`
	FlagshipAvgTokens        int64             `json:"flagshipAvgTokens"`
	FlagshipCostMicrodollars int64             `json:"flagshipCostMicrodollars"`
	ReadOnlyScopedCalls      int               `json:"readOnlyScopedCalls"`
	DomainScopedCalls        int               `json:"domainScopedCalls"`
	RouterCalls              int               `json:"routerCalls"`
	RouterAvgDurationMs      *int64            `json:"routerAvgDurationMs"`
	RouterCostMicrodollars   int64             `json:"routerCostMicrodollars"`
	Models                   map[string]string `json:"models"`
}

type aiUsageAnalyticsPayload struct {
	Filters       aiUsageFilters                      `json:"filters"`
	Summary       aiUsageSummary                      `json:"summary"`
	Daily         []aiDailyPoint                      `json:"daily"`
	ByFeature     []aiFeatureBreakdown                `json:"byFeature"`
	ByModel       []aiModelBreakdown                  `json:"byModel"`
	ByUser        []aiUserBreakdown                   `json:"byUser"`
	ByWorkspace   []aiWorkspaceBreakdown              `json:"byWorkspace"`
	ModelRouting  aiModelRouting                      `json:"modelRouting"`
	RecentCalls   *pagination.Paginator[aiRecentCall] `json:"recentCalls"`
	FilterOptions map[string]any                      `json:"filterOptions"`
	Catalog       map[string]any                      `json:"catalog"`
	Prices        []models.AiModelPrice               `json:"-"`
}

func normalizeAIUsageFilters(raw aiUsageFiltersQuery) aiUsageFilters {
	rangeVal := "30d"
	if raw.Range != nil {
		if _, ok := aiUsageRangeDays[*raw.Range]; ok || *raw.Range == "all" {
			rangeVal = *raw.Range
		}
	}

	var feature, modelName, status *string
	if raw.Feature != nil && strings.TrimSpace(*raw.Feature) != "" {
		v := strings.TrimSpace(*raw.Feature)
		feature = &v
	}
	if raw.Model != nil && strings.TrimSpace(*raw.Model) != "" {
		v := strings.TrimSpace(*raw.Model)
		modelName = &v
	}
	if raw.Status != nil && strings.TrimSpace(*raw.Status) != "" {
		v := strings.TrimSpace(*raw.Status)
		status = &v
	}

	return aiUsageFilters{
		Range:   rangeVal,
		TeamID:  raw.TeamID,
		UserID:  raw.UserID,
		Feature: feature,
		Model:   modelName,
		Status:  status,
	}
}

func resolveAIUsageWindow(now time.Time, rangeVal string) (*time.Time, time.Time, *time.Time, *time.Time) {
	utc := now.UTC()
	end := time.Date(utc.Year(), utc.Month(), utc.Day(), 23, 59, 59, 999999999, time.UTC)

	if rangeVal == "all" {
		return nil, end, nil, nil
	}

	days := aiUsageRangeDays[rangeVal]
	if days <= 0 {
		days = 30
	}

	startDay := time.Date(utc.Year(), utc.Month(), utc.Day(), 0, 0, 0, 0, time.UTC).AddDate(0, 0, -(days - 1))
	prevEnd := startDay.Add(-time.Second)
	prevStart := startDay.AddDate(0, 0, -days)

	return &startDay, end, &prevStart, &prevEnd
}

func applyAIUsageFilters(q *model.Builder[models.AiUsageEvent], filters aiUsageFilters, start *time.Time, end time.Time) *model.Builder[models.AiUsageEvent] {
	if start != nil {
		q = q.Where("occurred_at", ">=", *start).Where("occurred_at", "<=", end)
	} else {
		q = q.Where("occurred_at", "<=", end)
	}
	if filters.TeamID != nil {
		q = q.WhereEq("team_id", *filters.TeamID)
	}
	if filters.UserID != nil {
		q = q.WhereEq("user_id", *filters.UserID)
	}
	if filters.Feature != nil {
		q = q.WhereEq("feature", *filters.Feature)
	}
	if filters.Model != nil {
		q = q.WhereEq("model", *filters.Model)
	}
	if filters.Status != nil {
		q = q.WhereEq("status", *filters.Status)
	}

	return q
}

func buildAIUsageAnalytics(ctx context.Context, page pagination.Page, raw aiUsageFiltersQuery) (aiUsageAnalyticsPayload, error) {
	filters := normalizeAIUsageFilters(raw)
	windowStart, windowEnd, prevStart, prevEnd := resolveAIUsageWindow(date.Now(ctx), filters.Range)

	events, err := applyAIUsageFilters(model.Query[models.AiUsageEvent](), filters, windowStart, windowEnd).
		OrderBy("occurred_at").
		Get(ctx)
	if err != nil {
		return aiUsageAnalyticsPayload{}, err
	}

	prices, err := model.Query[models.AiModelPrice]().Get(ctx)
	if err != nil {
		return aiUsageAnalyticsPayload{}, err
	}
	priceByKey, priceByCanonical, lastSyncedAt := indexModelPrices(prices)

	var previousCost *int64
	var costDeltaPercent *float64
	if prevStart != nil && prevEnd != nil {
		prevEvents, err := applyAIUsageFilters(model.Query[models.AiUsageEvent](), filters, prevStart, *prevEnd).Get(ctx)
		if err != nil {
			return aiUsageAnalyticsPayload{}, err
		}
		var prevSum int64
		for _, event := range prevEvents {
			prevSum += event.CostMicrodollars
		}
		previousCost = &prevSum
		if prevSum > 0 {
			var currSum int64
			for _, event := range events {
				currSum += event.CostMicrodollars
			}
			delta := round1(float64(currSum-prevSum) / float64(prevSum) * 100)
			costDeltaPercent = &delta
		}
	}

	recentPage, err := applyAIUsageFilters(model.Query[models.AiUsageEvent](), filters, windowStart, windowEnd).
		OrderByDesc("occurred_at").
		OrderByDesc("id").
		Paginate(ctx, page)
	if err != nil {
		return aiUsageAnalyticsPayload{}, err
	}
	recentPage = recentPage.WithQueryString()

	mappedRecent, err := mapRecentCalls(ctx, recentPage)
	if err != nil {
		return aiUsageAnalyticsPayload{}, err
	}

	unpricedModels, err := loadUnpricedModels(ctx)
	if err != nil {
		return aiUsageAnalyticsPayload{}, err
	}

	distinctModels, err := db.Table("ai_usage_events").
		Select("model").
		Distinct().
		OrderBy("model").
		Pluck[string](ctx, "model")
	if err != nil {
		return aiUsageAnalyticsPayload{}, err
	}

	workspaceOptions, err := loadAIWorkspaceOptions(ctx)
	if err != nil {
		return aiUsageAnalyticsPayload{}, err
	}

	byUser, err := buildAIByUser(ctx, events)
	if err != nil {
		return aiUsageAnalyticsPayload{}, err
	}

	byWorkspace, err := buildAIByWorkspace(ctx, events)
	if err != nil {
		return aiUsageAnalyticsPayload{}, err
	}

	aiCfg := aiactions.ResolveAIConfig(ctx)
	assistantModel := cmp.Or(aiCfg.AssistantModel, "gemini-4-hydrogen")
	assistantFastModel := cmp.Or(aiCfg.AssistantFastModel, "gemini-3.8-flash")
	classificationModel := cmp.Or(aiCfg.ClassificationModel, "gemini-decision-1")
	summaryModel := cmp.Or(aiCfg.SummaryModel, "gemini-4-hydrogen")

	var lastSyncedISO *string
	if lastSyncedAt != nil {
		s := lastSyncedAt.UTC().Format(time.RFC3339)
		lastSyncedISO = &s
	}

	return aiUsageAnalyticsPayload{
		Filters:      filters,
		Summary:      buildAISummary(events, priceByKey, priceByCanonical, previousCost, costDeltaPercent),
		Daily:        buildAIDailySeries(events, windowStart, windowEnd),
		ByFeature:    buildAIByFeature(events),
		ByModel:      buildAIByModel(events, priceByKey, priceByCanonical),
		ByUser:       byUser,
		ByWorkspace:  byWorkspace,
		ModelRouting: buildAIModelRouting(events, assistantFastModel, assistantModel, classificationModel),
		RecentCalls:  mappedRecent,
		FilterOptions: map[string]any{
			"workspaces": workspaceOptions,
			"features":   enums.AiUsageFeatureOptions(),
			"models":     distinctModels,
			"statuses": []map[string]string{
				{"value": "completed", "label": "Completed"},
				{"value": "paused", "label": "Paused (approval)"},
				{"value": "failed", "label": "Failed"},
			},
		},
		Catalog: map[string]any{
			"syncedModelsCount": len(prices),
			"lastSyncedAt":      lastSyncedISO,
			"unpricedModels":    unpricedModels,
			"activeModels": map[string]string{
				"assistant":      assistantModel,
				"assistantFast":  assistantFastModel,
				"classification": classificationModel,
				"summary":        summaryModel,
			},
		},
		Prices: prices,
	}, nil
}

func indexModelPrices(prices []models.AiModelPrice) (map[string]*services.AIModelPriceRecord, map[string]*services.AIModelPriceRecord, *time.Time) {
	byKey := make(map[string]*services.AIModelPriceRecord, len(prices))
	byCanonical := make(map[string]*services.AIModelPriceRecord, len(prices))
	var maxSynced *time.Time

	for _, price := range prices {
		rec := modelPriceToRecord(price)
		byKey[rec.Provider+"|"+rec.ModelID] = rec
		if rec.CanonicalID != "" {
			byCanonical[rec.Provider+"|"+rec.CanonicalID] = rec
		}
		if maxSynced == nil || price.SyncedAt.After(*maxSynced) {
			t := price.SyncedAt
			maxSynced = &t
		}
	}

	return byKey, byCanonical, maxSynced
}

func modelPriceToRecord(price models.AiModelPrice) *services.AIModelPriceRecord {
	var cacheRead, cacheWrite, reasoning *float64
	if price.CacheReadCostPerMillion != nil {
		v := price.CacheReadCostPerMillion.Float64()
		cacheRead = &v
	}
	if price.CacheWriteCostPerMillion != nil {
		v := price.CacheWriteCostPerMillion.Float64()
		cacheWrite = &v
	}
	if price.ReasoningCostPerMillion != nil {
		v := price.ReasoningCostPerMillion.Float64()
		reasoning = &v
	}

	canonicalID := ""
	if price.CanonicalID != nil {
		canonicalID = *price.CanonicalID
	}

	var tiers []services.AIModelPriceTier
	if price.Tiers != nil && len(price.Tiers.V) > 0 {
		if encoded, err := json.Marshal(price.Tiers.V); err == nil {
			_ = json.Unmarshal(encoded, &tiers)
		}
	}

	return &services.AIModelPriceRecord{
		Provider:                 price.Provider,
		ModelID:                  price.ModelID,
		CanonicalID:              canonicalID,
		DisplayName:              price.DisplayName,
		InputCostPerMillion:      price.InputCostPerMillion.Float64(),
		OutputCostPerMillion:     price.OutputCostPerMillion.Float64(),
		CacheReadCostPerMillion:  cacheRead,
		CacheWriteCostPerMillion: cacheWrite,
		ReasoningCostPerMillion:  reasoning,
		ContextLimit:             price.ContextLimit,
		OutputLimit:              price.OutputLimit,
		Tiers:                    tiers,
		Source:                   price.Source,
	}
}

func matchModelPrice(provider, modelName string, byKey, byCanonical map[string]*services.AIModelPriceRecord) *services.AIModelPriceRecord {
	return services.ResolveModelPrice(provider, modelName, func(normProvider, modelID, canonicalID string) *services.AIModelPriceRecord {
		if modelID != "" {
			return byKey[normProvider+"|"+modelID]
		}
		if canonicalID != "" {
			return byCanonical[normProvider+"|"+canonicalID]
		}
		return nil
	})
}

func buildAISummary(
	events []models.AiUsageEvent,
	byKey, byCanonical map[string]*services.AIModelPriceRecord,
	previousCost *int64,
	costDeltaPercent *float64,
) aiUsageSummary {
	var (
		totalCalls, completedCalls, pausedCalls, failedCalls, unpricedCalls int
		totalCost, inputCost, outputCost, cacheCost                         int64
		totalInput, uncachedInput, cacheRead, cacheWrite                    int64
		totalOutput, reasoningTokens, totalTokens                           int64
		totalSteps, totalToolCalls, cacheSavings                            int64
		latencySum, latencyCount                                            int64
	)
	activeUsers := map[int64]bool{}
	activeWorkspaces := map[int64]bool{}

	for _, event := range events {
		totalCalls++
		switch event.Status {
		case "completed":
			completedCalls++
		case "paused":
			pausedCalls++
		case "failed":
			failedCalls++
		}
		if event.PricingStatus == "unpriced" {
			unpricedCalls++
		}
		totalCost += event.CostMicrodollars
		inputCost += event.InputCostMicrodollars
		outputCost += event.OutputCostMicrodollars
		cacheCost += event.CacheCostMicrodollars
		totalInput += event.InputTokens
		uncachedInput += event.UncachedInputTokens
		cacheRead += event.CacheReadTokens
		cacheWrite += event.CacheWriteTokens
		totalOutput += event.OutputTokens
		reasoningTokens += event.ReasoningTokens
		totalTokens += event.TotalTokens
		totalSteps += event.StepsCount
		totalToolCalls += event.ToolCallsCount

		if event.UserID != nil {
			activeUsers[*event.UserID] = true
		}
		if event.TeamID != nil {
			activeWorkspaces[*event.TeamID] = true
		}
		if event.DurationMs != nil {
			latencySum += *event.DurationMs
			latencyCount++
		}
		if event.CacheReadTokens > 0 && event.PricingStatus == "priced" {
			price := matchModelPrice(event.Provider, event.ModelName, byKey, byCanonical)
			if price != nil && price.CacheReadCostPerMillion != nil {
				savedRate := math.Max(0, price.InputCostPerMillion-*price.CacheReadCostPerMillion)
				cacheSavings += int64(math.Round(float64(event.CacheReadTokens) * savedRate))
			}
		}
	}

	successRate := 100.0
	var avgCost int64
	avgSteps := 0.0
	if totalCalls > 0 {
		successRate = round1(float64(completedCalls+pausedCalls) / float64(totalCalls) * 100)
		avgCost = int64(math.Round(float64(totalCost) / float64(totalCalls)))
		avgSteps = round1(float64(totalSteps) / float64(totalCalls))
	}

	cacheHitRate := 0.0
	if totalInput > 0 {
		cacheHitRate = round1(float64(cacheRead) / float64(totalInput) * 100)
	}

	var avgDuration *int64
	if latencyCount > 0 {
		v := int64(math.Round(float64(latencySum) / float64(latencyCount)))
		avgDuration = &v
	}

	return aiUsageSummary{
		TotalCostMicrodollars:             totalCost,
		PreviousCostMicrodollars:          previousCost,
		CostDeltaPercent:                  costDeltaPercent,
		InputCostMicrodollars:             inputCost,
		OutputCostMicrodollars:            outputCost,
		CacheCostMicrodollars:             cacheCost,
		EstimatedCacheSavingsMicrodollars: cacheSavings,
		TotalCalls:                        totalCalls,
		CompletedCalls:                    completedCalls,
		PausedCalls:                       pausedCalls,
		FailedCalls:                       failedCalls,
		SuccessRatePercent:                successRate,
		TotalInputTokens:                  totalInput,
		UncachedInputTokens:               uncachedInput,
		CacheReadTokens:                   cacheRead,
		CacheWriteTokens:                  cacheWrite,
		TotalOutputTokens:                 totalOutput,
		ReasoningTokens:                   reasoningTokens,
		TotalTokens:                       totalTokens,
		CacheHitRatePercent:               cacheHitRate,
		AvgCostMicrodollars:               avgCost,
		AvgDurationMs:                     avgDuration,
		AvgStepsPerCall:                   avgSteps,
		TotalToolCalls:                    totalToolCalls,
		ActiveUsers:                       len(activeUsers),
		ActiveWorkspaces:                  len(activeWorkspaces),
		UnpricedCalls:                     unpricedCalls,
	}
}

func buildAIDailySeries(events []models.AiUsageEvent, windowStart *time.Time, windowEnd time.Time) []aiDailyPoint {
	if len(events) == 0 && windowStart == nil {
		return []aiDailyPoint{}
	}

	grouped := make(map[string][]models.AiUsageEvent)
	var minDate string
	for _, event := range events {
		dateKey := event.OccurredAt.UTC().Format("2006-01-02")
		grouped[dateKey] = append(grouped[dateKey], event)
		if minDate == "" || dateKey < minDate {
			minDate = dateKey
		}
	}

	var startDay time.Time
	if windowStart != nil {
		s := windowStart.UTC()
		startDay = time.Date(s.Year(), s.Month(), s.Day(), 0, 0, 0, 0, time.UTC)
	} else {
		parsed, err := time.Parse("2006-01-02", minDate)
		if err != nil {
			return []aiDailyPoint{}
		}
		startDay = parsed
	}
	e := windowEnd.UTC()
	endDay := time.Date(e.Year(), e.Month(), e.Day(), 0, 0, 0, 0, time.UTC)

	series := make([]aiDailyPoint, 0)
	for cursor := startDay; !cursor.After(endDay); cursor = cursor.AddDate(0, 0, 1) {
		key := cursor.Format("2006-01-02")
		point := aiDailyPoint{
			Date:  key,
			Label: cursor.Format("2 Jan"),
		}
		for _, event := range grouped[key] {
			point.Calls++
			if event.Status == "failed" {
				point.FailedCalls++
			}
			point.CostMicrodollars += event.CostMicrodollars
			point.InputCostMicrodollars += event.InputCostMicrodollars
			point.OutputCostMicrodollars += event.OutputCostMicrodollars
			point.CacheCostMicrodollars += event.CacheCostMicrodollars
			point.InputTokens += event.InputTokens
			point.OutputTokens += event.OutputTokens
			point.CacheReadTokens += event.CacheReadTokens
			point.TotalTokens += event.TotalTokens
		}
		series = append(series, point)
	}

	return series
}

func buildAIByFeature(events []models.AiUsageEvent) []aiFeatureBreakdown {
	totalCost := max(int64(1), sumCost(events))
	groups := map[string]*aiFeatureBreakdown{}

	for _, event := range events {
		feature := enums.AiUsageFeature(event.Feature)
		if !feature.Valid() {
			feature = enums.AiUsageFeatureOther
		}
		entry, ok := groups[feature.String()]
		if !ok {
			entry = &aiFeatureBreakdown{
				Feature: feature.String(),
				Label:   feature.Label(),
			}
			groups[feature.String()] = entry
		}
		entry.Calls++
		if event.Status == "failed" {
			entry.FailedCalls++
		}
		entry.ToolCalls += event.ToolCallsCount
		entry.InputTokens += event.InputTokens
		entry.OutputTokens += event.OutputTokens
		entry.TotalTokens += event.TotalTokens
		entry.CostMicrodollars += event.CostMicrodollars
	}

	out := make([]aiFeatureBreakdown, 0, len(groups))
	for _, entry := range groups {
		entry.SharePercent = round1(float64(entry.CostMicrodollars) / float64(totalCost) * 100)
		out = append(out, *entry)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CostMicrodollars != out[j].CostMicrodollars {
			return out[i].CostMicrodollars > out[j].CostMicrodollars
		}
		return out[i].Calls > out[j].Calls
	})
	return out
}

func buildAIByModel(events []models.AiUsageEvent, byKey, byCanonical map[string]*services.AIModelPriceRecord) []aiModelBreakdown {
	totalCost := max(int64(1), sumCost(events))
	groups := map[string]*aiModelBreakdown{}

	for _, event := range events {
		key := event.Provider + "|" + event.ModelName
		entry, ok := groups[key]
		if !ok {
			price := matchModelPrice(event.Provider, event.ModelName, byKey, byCanonical)
			displayName := event.ModelName
			var inputPerMillion, outputPerMillion *float64
			if price != nil {
				displayName = cmp.Or(price.DisplayName, event.ModelName)
				inRate := price.InputCostPerMillion
				outRate := price.OutputCostPerMillion
				inputPerMillion = &inRate
				outputPerMillion = &outRate
			}
			entry = &aiModelBreakdown{
				Provider:         event.Provider,
				Model:            event.ModelName,
				DisplayName:      displayName,
				InputPerMillion:  inputPerMillion,
				OutputPerMillion: outputPerMillion,
			}
			groups[key] = entry
		}
		entry.Calls++
		entry.InputTokens += event.InputTokens
		entry.OutputTokens += event.OutputTokens
		entry.CacheReadTokens += event.CacheReadTokens
		entry.TotalTokens += event.TotalTokens
		entry.CostMicrodollars += event.CostMicrodollars
	}

	out := make([]aiModelBreakdown, 0, len(groups))
	for _, entry := range groups {
		entry.SharePercent = round1(float64(entry.CostMicrodollars) / float64(totalCost) * 100)
		out = append(out, *entry)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CostMicrodollars != out[j].CostMicrodollars {
			return out[i].CostMicrodollars > out[j].CostMicrodollars
		}
		return out[i].Calls > out[j].Calls
	})
	return out
}

func buildAIByUser(ctx context.Context, events []models.AiUsageEvent) ([]aiUserBreakdown, error) {
	totalCost := max(int64(1), sumCost(events))
	userIDSet := map[int64]bool{}
	userIDs := make([]int64, 0)
	for _, event := range events {
		if event.UserID != nil && !userIDSet[*event.UserID] {
			userIDSet[*event.UserID] = true
			userIDs = append(userIDs, *event.UserID)
		}
	}

	usersByID := map[int64]models.User{}
	if len(userIDs) > 0 {
		users, err := model.Query[models.User]().WhereIn("id", userIDs).Get(ctx)
		if err != nil {
			return nil, err
		}
		for _, user := range users {
			usersByID[user.ID] = user
		}
	}

	groups := map[string]*aiUserBreakdown{}
	for _, event := range events {
		key := "system"
		var uid *int64
		name := "System / Unattributed"
		var email *string
		if event.UserID != nil {
			key = strconv.FormatInt(*event.UserID, 10)
			if user, ok := usersByID[*event.UserID]; ok {
				id := user.ID
				uid = &id
				name = user.Name
				email = user.Email
			}
		}
		entry, ok := groups[key]
		if !ok {
			entry = &aiUserBreakdown{UserID: uid, Name: name, Email: email}
			groups[key] = entry
		}
		entry.Calls++
		entry.InputTokens += event.InputTokens
		entry.OutputTokens += event.OutputTokens
		entry.TotalTokens += event.TotalTokens
		entry.CostMicrodollars += event.CostMicrodollars
	}

	out := make([]aiUserBreakdown, 0, len(groups))
	for _, entry := range groups {
		entry.AvgCostMicrodollars = int64(math.Round(float64(entry.CostMicrodollars) / float64(max(1, entry.Calls))))
		entry.SharePercent = round1(float64(entry.CostMicrodollars) / float64(totalCost) * 100)
		out = append(out, *entry)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CostMicrodollars != out[j].CostMicrodollars {
			return out[i].CostMicrodollars > out[j].CostMicrodollars
		}
		return out[i].Calls > out[j].Calls
	})
	return out, nil
}

func buildAIByWorkspace(ctx context.Context, events []models.AiUsageEvent) ([]aiWorkspaceBreakdown, error) {
	totalCost := max(int64(1), sumCost(events))
	teamIDSet := map[int64]bool{}
	teamIDs := make([]int64, 0)
	for _, event := range events {
		if event.TeamID != nil && !teamIDSet[*event.TeamID] {
			teamIDSet[*event.TeamID] = true
			teamIDs = append(teamIDs, *event.TeamID)
		}
	}

	teamsByID := map[int64]models.Team{}
	planByID := map[int64]enums.WorkspacePlan{}
	if len(teamIDs) > 0 {
		teamRows, err := model.Query[models.Team]().WhereIn("id", teamIDs).Get(ctx)
		if err != nil {
			return nil, err
		}
		for _, team := range teamRows {
			teamsByID[team.ID] = team
		}
		planByID, err = loadWorkspacePlans(ctx, teamIDs)
		if err != nil {
			return nil, err
		}
	}

	type wsAccum struct {
		item  aiWorkspaceBreakdown
		users map[int64]bool
	}
	groups := map[string]*wsAccum{}

	for _, event := range events {
		key := "unassigned"
		var tid *int64
		name := "Unassigned Workspace"
		var slug, planLabel *string
		if event.TeamID != nil {
			key = strconv.FormatInt(*event.TeamID, 10)
			if team, ok := teamsByID[*event.TeamID]; ok {
				id := team.ID
				tid = &id
				name = team.Name
				s := team.Slug
				slug = &s
				plan := planByID[team.ID]
				if !plan.Valid() {
					plan = enums.WorkspacePlanInvestor
				}
				label := plan.Label()
				planLabel = &label
			}
		}
		acc, ok := groups[key]
		if !ok {
			acc = &wsAccum{
				item:  aiWorkspaceBreakdown{TeamID: tid, Name: name, Slug: slug, PlanLabel: planLabel},
				users: map[int64]bool{},
			}
			groups[key] = acc
		}
		acc.item.Calls++
		acc.item.TotalTokens += event.TotalTokens
		acc.item.CostMicrodollars += event.CostMicrodollars
		if event.UserID != nil {
			acc.users[*event.UserID] = true
		}
	}

	out := make([]aiWorkspaceBreakdown, 0, len(groups))
	for _, acc := range groups {
		acc.item.ActiveUsers = len(acc.users)
		acc.item.SharePercent = round1(float64(acc.item.CostMicrodollars) / float64(totalCost) * 100)
		out = append(out, acc.item)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CostMicrodollars != out[j].CostMicrodollars {
			return out[i].CostMicrodollars > out[j].CostMicrodollars
		}
		return out[i].Calls > out[j].Calls
	})
	return out, nil
}

func buildAIModelRouting(events []models.AiUsageEvent, fastModel, flagshipModel, classifierModel string) aiModelRouting {
	var (
		routedCalls, fastCalls, flagshipCalls          int
		readOnlyScopedCalls, domainScopedCalls         int
		fastTokens, flagshipTokens                     int64
		fastCost, flagshipCost, routerCost             int64
		fastLatSum, fastLatCnt, flagLatSum, flagLatCnt int64
		routerCalls, routerLatSum, routerLatCnt        int64
	)

	for _, event := range events {
		if event.Feature == enums.AiUsageFeatureAssistantRouting.String() {
			routerCalls++
			routerCost += event.CostMicrodollars
			if event.DurationMs != nil {
				routerLatSum += *event.DurationMs
				routerLatCnt++
			}
			continue
		}

		if event.Feature != enums.AiUsageFeatureAssistant.String() && event.Feature != enums.AiUsageFeatureWhatsappAssistant.String() {
			continue
		}
		if event.Metadata == nil {
			continue
		}
		tier, ok := event.Metadata.V["routing_tier"].(string)
		if !ok || tier == "" {
			continue
		}

		routedCalls++
		switch tier {
		case "fast":
			fastCalls++
			fastTokens += event.TotalTokens
			fastCost += event.CostMicrodollars
			if event.DurationMs != nil {
				fastLatSum += *event.DurationMs
				fastLatCnt++
			}
		case "flagship":
			flagshipCalls++
			flagshipTokens += event.TotalTokens
			flagshipCost += event.CostMicrodollars
			if event.DurationMs != nil {
				flagLatSum += *event.DurationMs
				flagLatCnt++
			}
		}

		if ro, ok := event.Metadata.V["read_only"].(bool); ok && ro {
			readOnlyScopedCalls++
		}
		if domains, ok := event.Metadata.V["routed_domains"].([]any); ok && len(domains) > 0 {
			if !(len(domains) == 1 && domains[0] == "all") {
				domainScopedCalls++
			}
		}
	}

	var fastShare, flagshipShare float64
	if routedCalls > 0 {
		fastShare = round1(float64(fastCalls) / float64(routedCalls) * 100)
		flagshipShare = round1(float64(flagshipCalls) / float64(routedCalls) * 100)
	}

	return aiModelRouting{
		RoutedCalls:              routedCalls,
		FastCalls:                fastCalls,
		FastSharePercent:         fastShare,
		FastAvgDurationMs:        avgLatency(fastLatSum, fastLatCnt),
		FastAvgTokens:            avgInt(fastTokens, int64(fastCalls)),
		FastCostMicrodollars:     fastCost,
		FlagshipCalls:            flagshipCalls,
		FlagshipSharePercent:     flagshipShare,
		FlagshipAvgDurationMs:    avgLatency(flagLatSum, flagLatCnt),
		FlagshipAvgTokens:        avgInt(flagshipTokens, int64(flagshipCalls)),
		FlagshipCostMicrodollars: flagshipCost,
		ReadOnlyScopedCalls:      readOnlyScopedCalls,
		DomainScopedCalls:        domainScopedCalls,
		RouterCalls:              int(routerCalls),
		RouterAvgDurationMs:      avgLatency(routerLatSum, routerLatCnt),
		RouterCostMicrodollars:   routerCost,
		Models: map[string]string{
			"fast":       fastModel,
			"flagship":   flagshipModel,
			"classifier": classifierModel,
		},
	}
}

func mapRecentCalls(ctx context.Context, page *pagination.Paginator[models.AiUsageEvent]) (*pagination.Paginator[aiRecentCall], error) {
	teamsByID, usersByID, err := loadEventRelations(ctx, page.Items())
	if err != nil {
		return nil, err
	}

	mapped := page.Map(func(event models.AiUsageEvent) aiRecentCall {
		feature := enums.AiUsageFeature(event.Feature)
		featureLabel := feature.Label()
		if featureLabel == "" {
			featureLabel = event.Feature
		}

		var u *aiRecentCallUser
		if event.UserID != nil {
			if user, ok := usersByID[*event.UserID]; ok {
				u = &aiRecentCallUser{ID: user.ID, Name: user.Name, Email: user.Email}
			}
		}
		var imp *aiRecentCallImpersonator
		if event.ImpersonatorID != nil {
			if user, ok := usersByID[*event.ImpersonatorID]; ok {
				imp = &aiRecentCallImpersonator{ID: user.ID, Name: user.Name}
			}
		}
		var t *aiRecentCallTeam
		if event.TeamID != nil {
			if team, ok := teamsByID[*event.TeamID]; ok {
				t = &aiRecentCallTeam{ID: team.ID, Name: team.Name, Slug: team.Slug}
			}
		}

		utc := event.OccurredAt.UTC()
		return aiRecentCall{
			ID:                  event.ID,
			Feature:             event.Feature,
			FeatureLabel:        featureLabel,
			Provider:            event.Provider,
			Model:               event.ModelName,
			Status:              event.Status,
			IsStreamed:          event.IsStreamed,
			StepsCount:          event.StepsCount,
			ToolCallsCount:      event.ToolCallsCount,
			InputTokens:         event.InputTokens,
			CacheReadTokens:     event.CacheReadTokens,
			OutputTokens:        event.OutputTokens,
			TotalTokens:         event.TotalTokens,
			CostMicrodollars:    event.CostMicrodollars,
			PricingStatus:       event.PricingStatus,
			DurationMs:          event.DurationMs,
			ErrorMessage:        event.ErrorMessage,
			OccurredAt:          utc.Format(time.RFC3339),
			OccurredAtFormatted: utc.Format("Jan 2, 15:04"),
			User:                u,
			Impersonator:        imp,
			Team:                t,
		}
	})

	return mapped, nil
}

func loadEventRelations(ctx context.Context, events []models.AiUsageEvent) (map[int64]models.Team, map[int64]models.User, error) {
	teamIDs := make([]int64, 0)
	userIDs := make([]int64, 0)
	seenTeams := map[int64]bool{}
	seenUsers := map[int64]bool{}
	for _, event := range events {
		if event.TeamID != nil && !seenTeams[*event.TeamID] {
			seenTeams[*event.TeamID] = true
			teamIDs = append(teamIDs, *event.TeamID)
		}
		if event.UserID != nil && !seenUsers[*event.UserID] {
			seenUsers[*event.UserID] = true
			userIDs = append(userIDs, *event.UserID)
		}
		if event.ImpersonatorID != nil && !seenUsers[*event.ImpersonatorID] {
			seenUsers[*event.ImpersonatorID] = true
			userIDs = append(userIDs, *event.ImpersonatorID)
		}
	}

	teamsByID := map[int64]models.Team{}
	if len(teamIDs) > 0 {
		teamRows, err := model.Query[models.Team]().WhereIn("id", teamIDs).Get(ctx)
		if err != nil {
			return nil, nil, err
		}
		for _, team := range teamRows {
			teamsByID[team.ID] = team
		}
	}

	usersByID := map[int64]models.User{}
	if len(userIDs) > 0 {
		userRows, err := model.Query[models.User]().WhereIn("id", userIDs).Get(ctx)
		if err != nil {
			return nil, nil, err
		}
		for _, user := range userRows {
			usersByID[user.ID] = user
		}
	}

	return teamsByID, usersByID, nil
}

func loadUnpricedModels(ctx context.Context) ([]map[string]string, error) {
	var rows []struct {
		Provider string `db:"provider"`
		Model    string `db:"model"`
	}
	err := db.Table("ai_usage_events").
		Select("provider", "model").
		Distinct().
		Where("pricing_status", "=", "unpriced").
		OrderBy("model").
		GetInto(ctx, &rows)
	if err != nil {
		return nil, err
	}

	out := make([]map[string]string, 0, len(rows))
	for _, row := range rows {
		out = append(out, map[string]string{
			"provider": row.Provider,
			"model":    row.Model,
		})
	}

	return out, nil
}

func loadAIWorkspaceOptions(ctx context.Context) ([]map[string]any, error) {
	teamRows, err := model.Query[models.Team]().WhereNull("deleted_at").OrderBy("name").Get(ctx)
	if err != nil {
		return nil, err
	}

	out := make([]map[string]any, 0, len(teamRows))
	for _, team := range teamRows {
		out = append(out, map[string]any{
			"id":   team.ID,
			"name": team.Name,
			"slug": team.Slug,
		})
	}

	return out, nil
}

func exportAIUsageCSVRow(event models.AiUsageEvent, teamsByID map[int64]models.Team, usersByID map[int64]models.User) []string {
	feature := enums.AiUsageFeature(event.Feature)
	featureLabel := feature.Label()
	if featureLabel == "" {
		featureLabel = event.Feature
	}

	workspaceName := "Unassigned"
	if event.TeamID != nil {
		if team, ok := teamsByID[*event.TeamID]; ok {
			workspaceName = team.Name
		}
	}

	userName := "System"
	if event.UserID != nil {
		if user, ok := usersByID[*event.UserID]; ok {
			userName = user.Name
		}
	}

	impersonatorName := ""
	if event.ImpersonatorID != nil {
		if user, ok := usersByID[*event.ImpersonatorID]; ok {
			impersonatorName = user.Name
		}
	}

	latency := ""
	if event.DurationMs != nil {
		latency = strconv.FormatInt(*event.DurationMs, 10)
	}

	return []string{
		event.OccurredAt.UTC().Format(time.RFC3339),
		sanitizeCSVCell(featureLabel),
		sanitizeCSVCell(workspaceName),
		sanitizeCSVCell(userName),
		sanitizeCSVCell(impersonatorName),
		sanitizeCSVCell(event.Provider),
		sanitizeCSVCell(event.ModelName),
		sanitizeCSVCell(event.Status),
		strconv.FormatInt(event.StepsCount, 10),
		strconv.FormatInt(event.ToolCallsCount, 10),
		strconv.FormatInt(event.InputTokens, 10),
		strconv.FormatInt(event.CacheReadTokens, 10),
		strconv.FormatInt(event.OutputTokens, 10),
		strconv.FormatInt(event.TotalTokens, 10),
		fmt.Sprintf("%.6f", float64(event.CostMicrodollars)/1_000_000),
		event.PricingStatus,
		latency,
	}
}

func sanitizeCSVCell(value string) string {
	if value != "" && strings.ContainsRune("=+-@\t\r", rune(value[0])) {
		return "'" + value
	}

	return value
}

func sumCost(events []models.AiUsageEvent) int64 {
	var total int64
	for _, event := range events {
		total += event.CostMicrodollars
	}
	return total
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}

func avgLatency(sum, count int64) *int64 {
	if count <= 0 {
		return nil
	}
	v := int64(math.Round(float64(sum) / float64(count)))
	return &v
}

func avgInt(sum, count int64) int64 {
	if count <= 0 {
		return 0
	}
	return int64(math.Round(float64(sum) / float64(count)))
}
