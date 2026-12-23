package platform

import (
	"encoding/csv"
	"fmt"
	"io"
	"log/slog"

	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions/audit"
	"app/commands"
	"app/enums"
	"app/models"
)

type aiUsageFiltersQuery struct {
	Range   *string `json:"range"`
	TeamID  *int64  `json:"team_id"`
	UserID  *int64  `json:"user_id"`
	Feature *string `json:"feature"`
	Model   *string `json:"model"`
	Status  *string `json:"status"`
}

func (q *aiUsageFiltersQuery) Rules() validation.Rules {
	return validation.For(q,
		rule.Field(&q.Range, rule.In("7d", "30d", "90d", "all")),
		rule.Field(&q.Feature, rule.In(enums.AiUsageFeatureStringValues()...)),
		rule.Field(&q.Model, rule.Max(128)),
		rule.Field(&q.Status, rule.In("completed", "paused", "failed")),
	)
}

var aiUsageCSVHeaders = []string{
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
}

// AiUsageIndex renders the platform AI usage analytics dashboard.
func AiUsageIndex(r *web.Request) *web.Response {
	rawFilters, err := r.Query[aiUsageFiltersQuery]()
	if err != nil {
		return web.Fail(err)
	}

	payload, err := buildAIUsageAnalytics(r, r.Page(aiUsagePageSize), rawFilters)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("platform/AiUsage", inertia.Props{
		"filters":       payload.Filters,
		"summary":       payload.Summary,
		"daily":         payload.Daily,
		"byFeature":     payload.ByFeature,
		"byModel":       payload.ByModel,
		"byUser":        payload.ByUser,
		"byWorkspace":   payload.ByWorkspace,
		"modelRouting":  payload.ModelRouting,
		"recentCalls":   payload.RecentCalls,
		"filterOptions": payload.FilterOptions,
		"catalog":       payload.Catalog,
		"aiSettings":    buildAISettingsProp(r, payload.Prices),
	})
}

// AiUsageExport streams a formula-safe CSV export matching the active AI usage filters.
func AiUsageExport(r *web.Request) *web.Response {
	rawFilters, err := r.Query[aiUsageFiltersQuery]()
	if err != nil {
		return web.Fail(err)
	}

	filters := normalizeAIUsageFilters(rawFilters)
	windowStart, windowEnd, _, _ := resolveAIUsageWindow(date.Now(r), filters.Range)
	filename := fmt.Sprintf("farmwell-ai-usage-%s.csv", date.Now(r).UTC().Format("2006-01-02"))

	return web.StreamDownload(filename, func(w io.Writer) error {
		writer := csv.NewWriter(w)
		if err := writer.Write(aiUsageCSVHeaders); err != nil {
			return err
		}

		for offset := 0; ; offset += aiUsageExportStep {
			events, err := applyAIUsageFilters(model.Query[models.AiUsageEvent](), filters, windowStart, windowEnd).
				OrderByDesc("occurred_at").
				OrderByDesc("id").
				Limit(aiUsageExportStep).
				Offset(offset).
				Get(r)
			if err != nil {
				return err
			}
			if len(events) == 0 {
				break
			}

			teamsByID, usersByID, err := loadEventRelations(r, events)
			if err != nil {
				return err
			}

			for _, event := range events {
				if err := writer.Write(exportAIUsageCSVRow(event, teamsByID, usersByID)); err != nil {
					return err
				}
			}
			writer.Flush()
			if err := writer.Error(); err != nil {
				return err
			}
			if len(events) < aiUsageExportStep {
				break
			}
		}

		writer.Flush()
		return writer.Error()
	}).WithHeader("Content-Type", "text/csv; charset=UTF-8")
}

// AiUsageSyncPricing syncs models.dev pricing and retroactively reprices unpriced usage events.
func AiUsageSyncPricing(r *web.Request) *web.Response {
	result, err := commands.SyncModelsDevPricing(r)
	if err != nil {
		slog.ErrorContext(r, "platform: failed to sync AI pricing from models.dev", "error", err)
		flashToast(r, "error", "Could not sync pricing from models.dev right now. Please try again.")
		return web.Back()
	}

	reason := fmt.Sprintf("Synced %d models from models.dev (%d repriced).", result.SyncedModels, result.RepricedEvents)
	if _, err := audit.Record(r, audit.Input{
		TeamID:  nil,
		ActorID: userIDPtr(models.CurrentUser(r)),
		Action:  "platform.ai_pricing_synced",
		Reason:  &reason,
		Metadata: map[string]any{
			"synced_models":   result.SyncedModels,
			"repriced_events": result.RepricedEvents,
			"synced_at":       result.SyncedAt,
		},
	}); err != nil {
		return web.Fail(err)
	}

	flashToast(r, "success", fmt.Sprintf("Synced %d models from models.dev and repriced %d calls.", result.SyncedModels, result.RepricedEvents))
	return web.Back()
}

// AiUsageBackfill imports historical assistant conversation turns into ai_usage_events.
func AiUsageBackfill(r *web.Request) *web.Response {
	result, err := commands.BackfillAiUsageEvents(r)
	if err != nil {
		return web.Fail(err)
	}

	reason := fmt.Sprintf("Backfilled %d historical AI assistant turns (%d skipped).", result.Imported, result.Skipped)
	if _, err := audit.Record(r, audit.Input{
		TeamID:  nil,
		ActorID: userIDPtr(models.CurrentUser(r)),
		Action:  "platform.ai_usage_backfilled",
		Reason:  &reason,
		Metadata: map[string]any{
			"imported": result.Imported,
			"skipped":  result.Skipped,
		},
	}); err != nil {
		return web.Fail(err)
	}

	flashToast(r, "success", fmt.Sprintf("Imported %d historical AI turns (%d already recorded).", result.Imported, result.Skipped))
	return web.Back()
}
