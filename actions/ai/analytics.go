package ai

import (
	"context"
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

	"app/actions/teams"
	"app/enums"
	"app/models"
	"app/services"
)

// UsageFilters mirrors App\Actions\Ai\BuildAiUsageAnalytics filter inputs.
type UsageFilters struct {
	Range   string `json:"range"`
	TeamID  *int64 `json:"team_id"`
	UserID  *int64 `json:"user_id"`
	Feature string `json:"feature"`
	Model   string `json:"model"`
	Status  string `json:"status"`
}

var rangeDays = map[string]int{
	"7d":  7,
	"30d": 30,
	"90d": 90,
}

// NormalizeUsageFilters validates range and trims string filters.
func NormalizeUsageFilters(raw UsageFilters) UsageFilters {
	r := strings.TrimSpace(raw.Range)
	if r != "7d" && r != "30d" && r != "90d" && r != "all" {
		r = "30d"
	}
	return UsageFilters{
		Range:   r,
		TeamID:  raw.TeamID,
		UserID:  raw.UserID,
		Feature: strings.TrimSpace(raw.Feature),
		Model:   strings.TrimSpace(raw.Model),
		Status:  strings.TrimSpace(raw.Status),
	}
}

// BuildAiUsageAnalytics computes KPIs, daily charts, breakdowns, model routing stats, catalog metadata, and recent calls.
func BuildAiUsageAnalytics(ctx context.Context, raw UsageFilters, page int) (map[string]any, error) {
	filters := NormalizeUsageFilters(raw)
	windowStart, windowEnd, prevStart, prevEnd := resolveWindow(ctx, filters.Range)

	events, err := filteredUsageQuery(filters, windowStart, windowEnd).
		OrderBy("occurred_at").
		Get(ctx)
	if err != nil {
		return nil, err
	}

	prices, err := model.Query[models.AiModelPrice]().Get(ctx)
	if err != nil {
		return nil, err
	}
	priceMap := make(map[string]models.AiModelPrice, len(prices))
	var lastSyncedAt *time.Time
	for _, p := range prices {
		priceMap[p.Provider+"|"+p.ModelID] = p
		if lastSyncedAt == nil || p.SyncedAt.After(*lastSyncedAt) {
			t := p.SyncedAt
			lastSyncedAt = &t
		}
	}

	var previousCost *int64
	var costDeltaPercent *float64
	if prevStart != nil && prevEnd != nil {
		prevEvents, err := filteredUsageQuery(filters, prevStart, *prevEnd).Get(ctx)
		if err != nil {
			return nil, err
		}
		var prevSum int64
		for _, ev := range prevEvents {
			prevSum += ev.CostMicrodollars
		}
		previousCost = &prevSum
		if prevSum > 0 {
			var currSum int64
			for _, ev := range events {
				currSum += ev.CostMicrodollars
			}
			delta := round1(float64(currSum-prevSum) / float64(prevSum) * 100)
			costDeltaPercent = &delta
		}
	}

	if page < 1 {
		page = 1
	}
	paginated, err := filteredUsageQuery(filters, windowStart, windowEnd).
		With("team", "user", "impersonator").
		OrderByDesc("occurred_at").
		OrderByDesc("id").
		Paginate(ctx, pagination.Page{Number: page, Size: 20})
	if err != nil {
		return nil, err
	}

	paginatedItems := paginated.Items()
	recentData := make([]map[string]any, 0, len(paginatedItems))
	for _, ev := range paginatedItems {
		feat := enums.AiUsageFeature(ev.Feature)
		var userObj, impObj, teamObj any
		if ev.User != nil {
			userObj = map[string]any{
				"id":    ev.User.ID,
				"name":  ev.User.Name,
				"email": ev.User.Email,
			}
		}
		if ev.Impersonator != nil {
			impObj = map[string]any{
				"id":   ev.Impersonator.ID,
				"name": ev.Impersonator.Name,
			}
		}
		if ev.Team != nil {
			teamObj = map[string]any{
				"id":   ev.Team.ID,
				"name": ev.Team.Name,
				"slug": ev.Team.Slug,
			}
		}

		recentData = append(recentData, map[string]any{
			"id":                  ev.ID,
			"feature":             ev.Feature,
			"featureLabel":        feat.Label(),
			"provider":            ev.Provider,
			"model":               ev.ModelName,
			"status":              ev.Status,
			"isStreamed":          ev.IsStreamed,
			"stepsCount":          ev.StepsCount,
			"toolCallsCount":      ev.ToolCallsCount,
			"inputTokens":         ev.InputTokens,
			"cacheReadTokens":     ev.CacheReadTokens,
			"outputTokens":        ev.OutputTokens,
			"totalTokens":         ev.TotalTokens,
			"costMicrodollars":    ev.CostMicrodollars,
			"pricingStatus":       ev.PricingStatus,
			"durationMs":          ev.DurationMs,
			"errorMessage":        ev.ErrorMessage,
			"occurredAt":          ev.OccurredAt.UTC().Format(time.RFC3339),
			"occurredAtFormatted": ev.OccurredAt.UTC().Format("Jan 2, 15:04"),
			"user":                userObj,
			"impersonator":        impObj,
			"team":                teamObj,
		})
	}

	unpricedRows, err := db.Table("ai_usage_events").
		Select("provider", "model").
		WhereEq("pricing_status", "unpriced").
		Distinct().
		OrderBy("model").
		Get[struct {
		Provider string `db:"provider"`
		Model    string `db:"model"`
	}](ctx)
	if err != nil {
		return nil, err
	}
	unpricedModels := make([]map[string]string, 0, len(unpricedRows))
	for _, r := range unpricedRows {
		unpricedModels = append(unpricedModels, map[string]string{
			"provider": r.Provider,
			"model":    r.Model,
		})
	}

	distinctModels, err := db.Table("ai_usage_events").
		Select("model").
		Distinct().
		OrderBy("model").
		Pluck[string](ctx, "model")
	if err != nil {
		return nil, err
	}

	allTeams, err := model.Query[models.Team]().OrderBy("name").Get(ctx)
	if err != nil {
		return nil, err
	}
	workspaceOpts := make([]map[string]any, 0, len(allTeams))
	for _, t := range allTeams {
		workspaceOpts = append(workspaceOpts, map[string]any{
			"id":   t.ID,
			"name": t.Name,
			"slug": t.Slug,
		})
	}

	byUser, err := buildByUser(ctx, events)
	if err != nil {
		return nil, err
	}
	byWorkspace, err := buildByWorkspace(ctx, events)
	if err != nil {
		return nil, err
	}

	assistantModel := "gemini-4-hydrogen"
	assistantFastModel := "gemini-3.8-flash"
	classificationModel := "gemini-decision-1"
	summaryModel := "gemini-4-hydrogen"
	if svc := services.From(ctx); svc != nil {
		if svc.AIConfig.AssistantModel != "" {
			assistantModel = svc.AIConfig.AssistantModel
		}
		if svc.AIConfig.AssistantFastModel != "" {
			assistantFastModel = svc.AIConfig.AssistantFastModel
		}
		if svc.AIConfig.ClassificationModel != "" {
			classificationModel = svc.AIConfig.ClassificationModel
		}
		if svc.AIConfig.SummaryModel != "" {
			summaryModel = svc.AIConfig.SummaryModel
		}
	}

	var lastSyncedStr *string
	if lastSyncedAt != nil {
		s := lastSyncedAt.UTC().Format(time.RFC3339)
		lastSyncedStr = &s
	}

	return map[string]any{
		"filters": map[string]any{
			"range":   filters.Range,
			"team_id": filters.TeamID,
			"user_id": filters.UserID,
			"feature": emptyToNil(filters.Feature),
			"model":   emptyToNil(filters.Model),
			"status":  emptyToNil(filters.Status),
		},
		"summary":      buildSummary(events, priceMap, previousCost, costDeltaPercent),
		"daily":        buildDailySeries(events, windowStart, windowEnd),
		"byFeature":    buildByFeature(events),
		"byModel":      buildByModel(events, priceMap),
		"byUser":       byUser,
		"byWorkspace":  byWorkspace,
		"modelRouting": buildModelRouting(events, assistantFastModel, assistantModel, classificationModel),
		"recentCalls": map[string]any{
			"data":         recentData,
			"current_page": paginated.CurrentPage(),
			"per_page":     paginated.PerPage(),
			"total":        paginated.Total(),
			"last_page":    paginated.LastPage(),
		},
		"filterOptions": map[string]any{
			"workspaces": workspaceOpts,
			"features":   enums.AiUsageFeatureOptions(),
			"models":     distinctModels,
			"statuses": []map[string]string{
				{"value": "completed", "label": "Completed"},
				{"value": "paused", "label": "Paused (approval)"},
				{"value": "failed", "label": "Failed"},
			},
		},
		"catalog": map[string]any{
			"syncedModelsCount": len(prices),
			"lastSyncedAt":      lastSyncedStr,
			"unpricedModels":    unpricedModels,
			"activeModels": map[string]string{
				"assistant":      assistantModel,
				"assistantFast":  assistantFastModel,
				"classification": classificationModel,
				"summary":        summaryModel,
			},
		},
	}, nil
}

// ExportAiUsageRows builds sanitized CSV rows matching BuildAiUsageAnalytics::exportRows.
func ExportAiUsageRows(ctx context.Context, raw UsageFilters) ([][]string, error) {
	filters := NormalizeUsageFilters(raw)
	windowStart, windowEnd, _, _ := resolveWindow(ctx, filters.Range)

	events, err := filteredUsageQuery(filters, windowStart, windowEnd).
		With("team", "user", "impersonator").
		OrderByDesc("occurred_at").
		OrderByDesc("id").
		Get(ctx)
	if err != nil {
		return nil, err
	}

	rows := make([][]string, 0, len(events)+1)
	rows = append(rows, []string{
		"Timestamp (UTC)",
		"Feature",
		"Workspace",
		"User",
		"Impersonated By",
		"Provider",
		"Model",
		"Status",
		"Steps",
		"Tool Calls",
		"Input Tokens",
		"Cache Read Tokens",
		"Output Tokens",
		"Total Tokens",
		"Cost (USD)",
		"Pricing Status",
		"Latency (ms)",
	})

	for _, ev := range events {
		teamName := "Unassigned"
		if ev.Team != nil && ev.Team.Name != "" {
			teamName = ev.Team.Name
		}
		userName := "System"
		if ev.User != nil && ev.User.Name != "" {
			userName = ev.User.Name
		}
		impName := ""
		if ev.Impersonator != nil {
			impName = ev.Impersonator.Name
		}
		latency := ""
		if ev.DurationMs != nil {
			latency = strconv.FormatInt(*ev.DurationMs, 10)
		}

		rows = append(rows, []string{
			ev.OccurredAt.UTC().Format(time.RFC3339),
			sanitizeCSVCell(enums.AiUsageFeature(ev.Feature).Label()),
			sanitizeCSVCell(teamName),
			sanitizeCSVCell(userName),
			sanitizeCSVCell(impName),
			sanitizeCSVCell(ev.Provider),
			sanitizeCSVCell(ev.ModelName),
			sanitizeCSVCell(ev.Status),
			strconv.FormatInt(ev.StepsCount, 10),
			strconv.FormatInt(ev.ToolCallsCount, 10),
			strconv.FormatInt(ev.InputTokens, 10),
			strconv.FormatInt(ev.CacheReadTokens, 10),
			strconv.FormatInt(ev.OutputTokens, 10),
			strconv.FormatInt(ev.TotalTokens, 10),
			fmt.Sprintf("%.6f", float64(ev.CostMicrodollars)/1_000_000.0),
			ev.PricingStatus,
			latency,
		})
	}

	return rows, nil
}

func resolveWindow(ctx context.Context, r string) (*time.Time, time.Time, *time.Time, *time.Time) {
	now := date.Now(ctx).UTC()
	end := time.Date(now.Year(), now.Month(), now.Day(), 23, 59, 59, 999999999, time.UTC)
	if r == "all" {
		return nil, end, nil, nil
	}
	days := rangeDays[r]
	if days <= 0 {
		days = 30
	}
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC).AddDate(0, 0, -(days - 1))
	prevEnd := start.Add(-time.Second)
	prevStart := start.AddDate(0, 0, -days)
	return &start, end, &prevStart, &prevEnd
}

func filteredUsageQuery(filters UsageFilters, start *time.Time, end time.Time) *model.Builder[models.AiUsageEvent] {
	q := model.Query[models.AiUsageEvent]()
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
	if filters.Feature != "" {
		q = q.WhereEq("feature", filters.Feature)
	}
	if filters.Model != "" {
		q = q.WhereEq("model", filters.Model)
	}
	if filters.Status != "" {
		q = q.WhereEq("status", filters.Status)
	}
	return q
}

func matchPrice(provider, modelName string, priceMap map[string]models.AiModelPrice) (models.AiModelPrice, bool) {
	norm := NormalizeProvider(provider)
	if p, ok := priceMap[norm+"|"+modelName]; ok {
		return p, true
	}
	if stripped := services.StripModelDateSuffix(modelName); stripped != modelName {
		if p, ok := priceMap[norm+"|"+stripped]; ok {
			return p, true
		}
	}
	canonical := norm + "/" + modelName
	for _, p := range priceMap {
		if p.Provider == norm && p.CanonicalID != nil && *p.CanonicalID == canonical {
			return p, true
		}
	}
	return models.AiModelPrice{}, false
}

func buildSummary(events []models.AiUsageEvent, priceMap map[string]models.AiModelPrice, previousCost *int64, costDeltaPercent *float64) map[string]any {
	totalCalls := len(events)
	var completed, paused, failed int
	var totalCost, inputCost, outputCost, cacheCost, cacheSavings int64
	var totalInput, uncachedInput, cacheRead, cacheWrite, totalOutput, reasoning, totalTokens, totalToolCalls, totalSteps int64
	var latencySum, latencyCount int64
	activeUsers := map[int64]struct{}{}
	activeWorkspaces := map[int64]struct{}{}
	unpricedCalls := 0

	for _, ev := range events {
		switch ev.Status {
		case "completed":
			completed++
		case "paused":
			paused++
		case "failed":
			failed++
		}
		if ev.PricingStatus == "unpriced" {
			unpricedCalls++
		}
		totalCost += ev.CostMicrodollars
		inputCost += ev.InputCostMicrodollars
		outputCost += ev.OutputCostMicrodollars
		cacheCost += ev.CacheCostMicrodollars
		totalInput += ev.InputTokens
		uncachedInput += ev.UncachedInputTokens
		cacheRead += ev.CacheReadTokens
		cacheWrite += ev.CacheWriteTokens
		totalOutput += ev.OutputTokens
		reasoning += ev.ReasoningTokens
		totalTokens += ev.TotalTokens
		totalToolCalls += ev.ToolCallsCount
		totalSteps += ev.StepsCount

		if ev.CacheReadTokens > 0 && ev.PricingStatus == "priced" {
			if p, ok := matchPrice(ev.Provider, ev.ModelName, priceMap); ok && p.CacheReadCostPerMillion != nil {
				savedRate := math.Max(0, p.InputCostPerMillion.Float64()-p.CacheReadCostPerMillion.Float64())
				cacheSavings += int64(math.Round(float64(ev.CacheReadTokens) * savedRate))
			}
		}

		if ev.DurationMs != nil {
			latencySum += *ev.DurationMs
			latencyCount++
		}
		if ev.UserID != nil {
			activeUsers[*ev.UserID] = struct{}{}
		}
		if ev.TeamID != nil {
			activeWorkspaces[*ev.TeamID] = struct{}{}
		}
	}

	successRate := 100.0
	avgCost := int64(0)
	avgSteps := 0.0
	if totalCalls > 0 {
		successRate = round1(float64(completed+paused) / float64(totalCalls) * 100)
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

	return map[string]any{
		"totalCostMicrodollars":             totalCost,
		"previousCostMicrodollars":          previousCost,
		"costDeltaPercent":                  costDeltaPercent,
		"inputCostMicrodollars":             inputCost,
		"outputCostMicrodollars":            outputCost,
		"cacheCostMicrodollars":             cacheCost,
		"estimatedCacheSavingsMicrodollars": cacheSavings,
		"totalCalls":                        totalCalls,
		"completedCalls":                    completed,
		"pausedCalls":                       paused,
		"failedCalls":                       failed,
		"successRatePercent":                successRate,
		"totalInputTokens":                  totalInput,
		"uncachedInputTokens":               uncachedInput,
		"cacheReadTokens":                   cacheRead,
		"cacheWriteTokens":                  cacheWrite,
		"totalOutputTokens":                 totalOutput,
		"reasoningTokens":                   reasoning,
		"totalTokens":                       totalTokens,
		"cacheHitRatePercent":               cacheHitRate,
		"avgCostMicrodollars":               avgCost,
		"avgDurationMs":                     avgDuration,
		"avgStepsPerCall":                   avgSteps,
		"totalToolCalls":                    totalToolCalls,
		"activeUsers":                       len(activeUsers),
		"activeWorkspaces":                  len(activeWorkspaces),
		"unpricedCalls":                     unpricedCalls,
	}
}

func buildDailySeries(events []models.AiUsageEvent, windowStart *time.Time, windowEnd time.Time) []map[string]any {
	if len(events) == 0 && windowStart == nil {
		return []map[string]any{}
	}

	grouped := map[string][]models.AiUsageEvent{}
	var minDay time.Time
	for _, ev := range events {
		day := ev.OccurredAt.UTC().Format("2006-01-02")
		grouped[day] = append(grouped[day], ev)
		d := time.Date(ev.OccurredAt.UTC().Year(), ev.OccurredAt.UTC().Month(), ev.OccurredAt.UTC().Day(), 0, 0, 0, 0, time.UTC)
		if minDay.IsZero() || d.Before(minDay) {
			minDay = d
		}
	}

	startDay := minDay
	if windowStart != nil {
		startDay = *windowStart
	}
	endDay := time.Date(windowEnd.Year(), windowEnd.Month(), windowEnd.Day(), 0, 0, 0, 0, time.UTC)

	series := make([]map[string]any, 0)
	for cursor := startDay; !cursor.After(endDay); cursor = cursor.AddDate(0, 0, 1) {
		key := cursor.Format("2006-01-02")
		dayEvents := grouped[key]
		var cost, inCost, outCost, cacheCost, inTok, outTok, cacheReadTok, totalTok int64
		var failed int
		for _, ev := range dayEvents {
			cost += ev.CostMicrodollars
			inCost += ev.InputCostMicrodollars
			outCost += ev.OutputCostMicrodollars
			cacheCost += ev.CacheCostMicrodollars
			inTok += ev.InputTokens
			outTok += ev.OutputTokens
			cacheReadTok += ev.CacheReadTokens
			totalTok += ev.TotalTokens
			if ev.Status == "failed" {
				failed++
			}
		}
		series = append(series, map[string]any{
			"date":                   key,
			"label":                  cursor.Format("2 Jan"),
			"costMicrodollars":       cost,
			"inputCostMicrodollars":  inCost,
			"outputCostMicrodollars": outCost,
			"cacheCostMicrodollars":  cacheCost,
			"calls":                  len(dayEvents),
			"failedCalls":            failed,
			"inputTokens":            inTok,
			"outputTokens":           outTok,
			"cacheReadTokens":        cacheReadTok,
			"totalTokens":            totalTok,
		})
	}
	return series
}

func buildByFeature(events []models.AiUsageEvent) []map[string]any {
	var totalCost int64
	grouped := map[string][]models.AiUsageEvent{}
	for _, ev := range events {
		totalCost += ev.CostMicrodollars
		grouped[ev.Feature] = append(grouped[ev.Feature], ev)
	}
	denom := float64(max(int64(1), totalCost))

	out := make([]map[string]any, 0, len(grouped))
	for featKey, group := range grouped {
		feat := enums.AiUsageFeature(featKey)
		if !feat.Valid() {
			feat = enums.AiUsageFeatureOther
		}
		var cost, toolCalls, inTok, outTok, totalTok int64
		failed := 0
		for _, ev := range group {
			cost += ev.CostMicrodollars
			toolCalls += ev.ToolCallsCount
			inTok += ev.InputTokens
			outTok += ev.OutputTokens
			totalTok += ev.TotalTokens
			if ev.Status == "failed" {
				failed++
			}
		}
		out = append(out, map[string]any{
			"feature":          feat.String(),
			"label":            feat.Label(),
			"calls":            len(group),
			"failedCalls":      failed,
			"toolCalls":        toolCalls,
			"inputTokens":      inTok,
			"outputTokens":     outTok,
			"totalTokens":      totalTok,
			"costMicrodollars": cost,
			"sharePercent":     round1(float64(cost) / denom * 100),
		})
	}

	sortBreakdown(out)
	return out
}

func buildByModel(events []models.AiUsageEvent, priceMap map[string]models.AiModelPrice) []map[string]any {
	var totalCost int64
	grouped := map[string][]models.AiUsageEvent{}
	for _, ev := range events {
		totalCost += ev.CostMicrodollars
		k := ev.Provider + "|" + ev.ModelName
		grouped[k] = append(grouped[k], ev)
	}
	denom := float64(max(int64(1), totalCost))

	out := make([]map[string]any, 0, len(grouped))
	for _, group := range grouped {
		first := group[0]
		p, hasPrice := matchPrice(first.Provider, first.ModelName, priceMap)
		displayName := first.ModelName
		var inPerM, outPerM *float64
		if hasPrice {
			displayName = p.DisplayName
			iv := p.InputCostPerMillion.Float64()
			ov := p.OutputCostPerMillion.Float64()
			inPerM = &iv
			outPerM = &ov
		}
		var cost, inTok, outTok, cacheReadTok, totalTok int64
		for _, ev := range group {
			cost += ev.CostMicrodollars
			inTok += ev.InputTokens
			outTok += ev.OutputTokens
			cacheReadTok += ev.CacheReadTokens
			totalTok += ev.TotalTokens
		}
		out = append(out, map[string]any{
			"provider":         first.Provider,
			"model":            first.ModelName,
			"displayName":      displayName,
			"calls":            len(group),
			"inputTokens":      inTok,
			"outputTokens":     outTok,
			"cacheReadTokens":  cacheReadTok,
			"totalTokens":      totalTok,
			"costMicrodollars": cost,
			"sharePercent":     round1(float64(cost) / denom * 100),
			"inputPerMillion":  inPerM,
			"outputPerMillion": outPerM,
		})
	}

	sortBreakdown(out)
	return out
}

func buildByUser(ctx context.Context, events []models.AiUsageEvent) ([]map[string]any, error) {
	var totalCost int64
	userIDSet := map[int64]struct{}{}
	grouped := map[string][]models.AiUsageEvent{}
	for _, ev := range events {
		totalCost += ev.CostMicrodollars
		key := "system"
		if ev.UserID != nil {
			key = strconv.FormatInt(*ev.UserID, 10)
			userIDSet[*ev.UserID] = struct{}{}
		}
		grouped[key] = append(grouped[key], ev)
	}

	usersByID := map[int64]models.User{}
	if len(userIDSet) > 0 {
		ids := make([]int64, 0, len(userIDSet))
		for id := range userIDSet {
			ids = append(ids, id)
		}
		users, err := model.Query[models.User]().WhereIn("id", ids).Get(ctx)
		if err != nil {
			return nil, err
		}
		for _, u := range users {
			usersByID[u.ID] = u
		}
	}

	denom := float64(max(int64(1), totalCost))
	out := make([]map[string]any, 0, len(grouped))
	for key, group := range grouped {
		var cost, inTok, outTok, totalTok int64
		for _, ev := range group {
			cost += ev.CostMicrodollars
			inTok += ev.InputTokens
			outTok += ev.OutputTokens
			totalTok += ev.TotalTokens
		}
		calls := len(group)
		var userID *int64
		name := "System / Unattributed"
		var email *string
		if key != "system" {
			if id, err := strconv.ParseInt(key, 10, 64); err == nil {
				if u, ok := usersByID[id]; ok {
					uid := u.ID
					userID = &uid
					name = u.Name
					if u.Email != nil {
						em := *u.Email
						email = &em
					}
				}
			}
		}
		out = append(out, map[string]any{
			"userId":              userID,
			"name":                name,
			"email":               email,
			"calls":               calls,
			"inputTokens":         inTok,
			"outputTokens":        outTok,
			"totalTokens":         totalTok,
			"avgCostMicrodollars": int64(math.Round(float64(cost) / float64(max(1, calls)))),
			"costMicrodollars":    cost,
			"sharePercent":        round1(float64(cost) / denom * 100),
		})
	}

	sortBreakdown(out)
	return out, nil
}

func buildByWorkspace(ctx context.Context, events []models.AiUsageEvent) ([]map[string]any, error) {
	var totalCost int64
	teamIDSet := map[int64]struct{}{}
	grouped := map[string][]models.AiUsageEvent{}
	for _, ev := range events {
		totalCost += ev.CostMicrodollars
		key := "unassigned"
		if ev.TeamID != nil {
			key = strconv.FormatInt(*ev.TeamID, 10)
			teamIDSet[*ev.TeamID] = struct{}{}
		}
		grouped[key] = append(grouped[key], ev)
	}

	teamsByID := map[int64]models.Team{}
	if len(teamIDSet) > 0 {
		ids := make([]int64, 0, len(teamIDSet))
		for id := range teamIDSet {
			ids = append(ids, id)
		}
		list, err := model.Query[models.Team]().With("settings").WhereIn("id", ids).Get(ctx)
		if err != nil {
			return nil, err
		}
		for _, t := range list {
			teamsByID[t.ID] = t
		}
	}

	denom := float64(max(int64(1), totalCost))
	out := make([]map[string]any, 0, len(grouped))
	for key, group := range grouped {
		var cost, totalTok int64
		activeUsers := map[int64]struct{}{}
		for _, ev := range group {
			cost += ev.CostMicrodollars
			totalTok += ev.TotalTokens
			if ev.UserID != nil {
				activeUsers[*ev.UserID] = struct{}{}
			}
		}

		var teamID *int64
		name := "Unassigned Workspace"
		var slug *string
		var planLabel *string
		if key != "unassigned" {
			if id, err := strconv.ParseInt(key, 10, 64); err == nil {
				if t, ok := teamsByID[id]; ok {
					tid := t.ID
					teamID = &tid
					name = t.Name
					sl := t.Slug
					slug = &sl
					if plan, planErr := teams.ResolveWorkspacePlan(ctx, &t); planErr == nil {
						pl := plan.Label()
						planLabel = &pl
					}
				}
			}
		}

		out = append(out, map[string]any{
			"teamId":           teamID,
			"name":             name,
			"slug":             slug,
			"planLabel":        planLabel,
			"activeUsers":      len(activeUsers),
			"calls":            len(group),
			"totalTokens":      totalTok,
			"costMicrodollars": cost,
			"sharePercent":     round1(float64(cost) / denom * 100),
		})
	}

	sortBreakdown(out)
	return out, nil
}

func buildModelRouting(events []models.AiUsageEvent, fastModel, flagshipModel, classifierModel string) map[string]any {
	var routed, fastGroup, flagshipGroup, routerGroup []models.AiUsageEvent
	readOnlyScoped := 0
	domainScoped := 0

	for _, ev := range events {
		if ev.Feature == enums.AiUsageFeatureAssistantRouting.String() {
			routerGroup = append(routerGroup, ev)
		}
		if ev.Feature != enums.AiUsageFeatureAssistant.String() && ev.Feature != enums.AiUsageFeatureWhatsappAssistant.String() {
			continue
		}
		if ev.Metadata == nil {
			continue
		}
		tier, ok := ev.Metadata.V["routing_tier"].(string)
		if !ok || tier == "" {
			continue
		}
		routed = append(routed, ev)
		if tier == "fast" {
			fastGroup = append(fastGroup, ev)
		} else if tier == "flagship" {
			flagshipGroup = append(flagshipGroup, ev)
		}
		if ro, ok := ev.Metadata.V["read_only"].(bool); ok && ro {
			readOnlyScoped++
		}
		if domains, ok := ev.Metadata.V["routed_domains"].([]any); ok && len(domains) > 0 {
			if !(len(domains) == 1 && domains[0] == "all") {
				domainScoped++
			}
		}
	}

	avgLatency := func(group []models.AiUsageEvent) *int64 {
		var sum, count int64
		for _, ev := range group {
			if ev.DurationMs != nil {
				sum += *ev.DurationMs
				count++
			}
		}
		if count == 0 {
			return nil
		}
		v := int64(math.Round(float64(sum) / float64(count)))
		return &v
	}

	sumCost := func(group []models.AiUsageEvent) int64 {
		var s int64
		for _, ev := range group {
			s += ev.CostMicrodollars
		}
		return s
	}

	avgTokens := func(group []models.AiUsageEvent) int64 {
		if len(group) == 0 {
			return 0
		}
		var s int64
		for _, ev := range group {
			s += ev.TotalTokens
		}
		return int64(math.Round(float64(s) / float64(len(group))))
	}

	routedCalls := len(routed)
	fastShare := 0.0
	flagshipShare := 0.0
	if routedCalls > 0 {
		fastShare = round1(float64(len(fastGroup)) / float64(routedCalls) * 100)
		flagshipShare = round1(float64(len(flagshipGroup)) / float64(routedCalls) * 100)
	}

	return map[string]any{
		"routedCalls":              routedCalls,
		"fastCalls":                len(fastGroup),
		"fastSharePercent":         fastShare,
		"fastAvgDurationMs":        avgLatency(fastGroup),
		"fastAvgTokens":            avgTokens(fastGroup),
		"fastCostMicrodollars":     sumCost(fastGroup),
		"flagshipCalls":            len(flagshipGroup),
		"flagshipSharePercent":     flagshipShare,
		"flagshipAvgDurationMs":    avgLatency(flagshipGroup),
		"flagshipAvgTokens":        avgTokens(flagshipGroup),
		"flagshipCostMicrodollars": sumCost(flagshipGroup),
		"readOnlyScopedCalls":      readOnlyScoped,
		"domainScopedCalls":        domainScoped,
		"routerCalls":              len(routerGroup),
		"routerAvgDurationMs":      avgLatency(routerGroup),
		"routerCostMicrodollars":   sumCost(routerGroup),
		"models": map[string]string{
			"fast":       fastModel,
			"flagship":   flagshipModel,
			"classifier": classifierModel,
		},
	}
}

func sortBreakdown(rows []map[string]any) {
	sort.Slice(rows, func(i, j int) bool {
		ci, _ := rows[i]["costMicrodollars"].(int64)
		cj, _ := rows[j]["costMicrodollars"].(int64)
		if ci != cj {
			return ci > cj
		}
		ki, _ := rows[i]["calls"].(int)
		kj, _ := rows[j]["calls"].(int)
		return ki > kj
	})
}

func sanitizeCSVCell(value string) string {
	if value != "" && strings.ContainsRune("=+-@\t\r", rune(value[0])) {
		return "'" + value
	}
	return value
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}

func emptyToNil(s string) any {
	if s == "" {
		return nil
	}
	return s
}
