package ai

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/enums"
	"app/models"
	"app/services"
)

// BackfillResult reports counts from BackfillAiUsageEvents.
type BackfillResult struct {
	Imported int `json:"imported"`
	Skipped  int `json:"skipped"`
}

type conversationMessageRow struct {
	ID             string     `db:"id"`
	ConversationID string     `db:"conversation_id"`
	UserID         *string    `db:"user_id"`
	Agent          string     `db:"agent"`
	Status         string     `db:"status"`
	ToolCalls      *string    `db:"tool_calls"`
	Usage          *string    `db:"usage"`
	Meta           *string    `db:"meta"`
	CreatedAt      *time.Time `db:"created_at"`
}

// BackfillAiUsageEvents imports assistant messages stored in agent_conversation_messages
// into ai_usage_events idempotently and reclassifies WhatsApp assistant sessions.
func BackfillAiUsageEvents(ctx context.Context) (BackfillResult, error) {
	result := BackfillResult{}

	whatsappRows, err := db.Table("whatsapp_assistant_sessions").
		WhereNotNull("conversation_id").
		Pluck[string](ctx, "conversation_id")
	if err != nil {
		return result, err
	}

	waConvMap := make(map[string]struct{}, len(whatsappRows))
	for _, cid := range whatsappRows {
		if cid != "" {
			waConvMap[cid] = struct{}{}
		}
	}

	if len(whatsappRows) > 0 {
		if _, err := db.Table("ai_usage_events").
			WhereEq("feature", enums.AiUsageFeatureAssistant.String()).
			WhereIn("conversation_id", whatsappRows).
			Update(ctx, db.Values{
				"feature": enums.AiUsageFeatureWhatsappAssistant.String(),
			}); err != nil {
			return result, err
		}
	}

	defaultProvider := "gemini"
	defaultModel := "unknown"
	if svc := services.From(ctx); svc != nil {
		if strings.TrimSpace(svc.AIConfig.DefaultProvider) != "" {
			defaultProvider = strings.TrimSpace(svc.AIConfig.DefaultProvider)
		}
		if strings.TrimSpace(svc.AIConfig.AssistantModel) != "" {
			defaultModel = strings.TrimSpace(svc.AIConfig.AssistantModel)
		}
	}

	lastID := ""
	for {
		q := db.Table("agent_conversation_messages").
			Select("id", "conversation_id", "user_id", "agent", "status", "tool_calls", "usage", "meta", "created_at").
			WhereEq("role", "assistant").
			OrderBy("id").
			Limit(100)
		if lastID != "" {
			q = q.Where("id", ">", lastID)
		}

		messages, err := q.Get[conversationMessageRow](ctx)
		if err != nil {
			return result, err
		}
		if len(messages) == 0 {
			break
		}

		invocationIDs := make([]string, len(messages))
		for i, m := range messages {
			invocationIDs[i] = "backfill:msg:" + m.ID
		}

		existingIDs, err := db.Table("ai_usage_events").
			WhereIn("invocation_id", invocationIDs).
			Pluck[string](ctx, "invocation_id")
		if err != nil {
			return result, err
		}
		existingMap := make(map[string]struct{}, len(existingIDs))
		for _, id := range existingIDs {
			existingMap[id] = struct{}{}
		}

		for _, msg := range messages {
			lastID = msg.ID
			invID := "backfill:msg:" + msg.ID
			if _, exists := existingMap[invID]; exists {
				result.Skipped++
				continue
			}

			var userID *int64
			if msg.UserID != nil && *msg.UserID != "" {
				if parsed, err := strconv.ParseInt(*msg.UserID, 10, 64); err == nil && parsed > 0 {
					userID = &parsed
				}
			}

			usageMap := parseJSONMap(msg.Usage)
			metaMap := parseJSONMap(msg.Meta)
			toolCalls := parseJSONSlice(msg.ToolCalls)

			var teamID *int64
			if tid, ok := anyInt64(metaMap["team_id"]); ok && tid > 0 {
				teamID = &tid
			}

			rawProvider := defaultProvider
			if p, ok := metaMap["provider"].(string); ok && strings.TrimSpace(p) != "" {
				rawProvider = p
			}
			provider := NormalizeProvider(rawProvider)
			if provider == "" {
				provider = "openai"
			}

			modelName := defaultModel
			if m, ok := metaMap["model"].(string); ok && strings.TrimSpace(m) != "" {
				modelName = m
			}

			inputTokens := max(int64(0), jsonInt64(usageMap["input_tokens"]))
			outputTokens := max(int64(0), jsonInt64(usageMap["output_tokens"]))
			cacheReadTokens := max(int64(0), jsonInt64(usageMap["cache_read_tokens"]))
			if cacheReadTokens == 0 {
				cacheReadTokens = max(int64(0), jsonInt64(usageMap["cache_read_input_tokens"]))
			}
			cacheWriteTokens := max(int64(0), jsonInt64(usageMap["cache_write_tokens"]))
			if cacheWriteTokens == 0 {
				cacheWriteTokens = max(int64(0), jsonInt64(usageMap["cache_write_input_tokens"]))
			}
			reasoningTokens := max(int64(0), jsonInt64(usageMap["reasoning_tokens"]))

			cost, _, err := CalculateUsageCost(ctx, services.AIUsageCostInput{
				Provider:         provider,
				Model:            modelName,
				InputTokens:      inputTokens,
				OutputTokens:     outputTokens,
				CacheReadTokens:  cacheReadTokens,
				CacheWriteTokens: cacheWriteTokens,
				ReasoningTokens:  reasoningTokens,
			}, nil)
			if err != nil {
				return result, err
			}

			toolNames := uniqueToolNames(toolCalls)
			agentClass := msg.Agent
			if agentClass == "" {
				agentClass = "farmwell-assistant"
			}

			feature := enums.AiUsageFeatureOther
			if agentClass == "farmwell-assistant" || agentClass == "App\\Ai\\Agents\\FarmwellAssistant" {
				if _, isWA := waConvMap[msg.ConversationID]; isWA {
					feature = enums.AiUsageFeatureWhatsappAssistant
				} else {
					feature = enums.AiUsageFeatureAssistant
				}
			}

			var errMsg *string
			if rawErr, ok := metaMap["error"].(string); ok && rawErr != "" {
				truncated := rawErr
				if len(truncated) > 255 {
					truncated = truncated[:255]
				}
				errMsg = &truncated
			}

			metadata := map[string]any{"backfilled": true}
			if len(toolNames) > 0 {
				metadata["tools"] = toolNames
			}

			occurredAt := date.Now(ctx).UTC()
			if msg.CreatedAt != nil && !msg.CreatedAt.IsZero() {
				occurredAt = msg.CreatedAt.UTC()
			}

			status := msg.Status
			if status == "" {
				status = "completed"
			}

			var convID *string
			if msg.ConversationID != "" {
				cid := msg.ConversationID
				convID = &cid
			}

			ev := models.AiUsageEvent{
				InvocationID:           invID,
				TeamID:                 teamID,
				UserID:                 userID,
				Feature:                feature.String(),
				AgentClass:             agentClass,
				Provider:               provider,
				ModelName:              modelName,
				ConversationID:         convID,
				Status:                 status,
				IsStreamed:             true,
				StepsCount:             1,
				ToolCallsCount:         int64(len(toolCalls)),
				InputTokens:            inputTokens,
				UncachedInputTokens:    cost.UncachedInputTokens,
				CacheReadTokens:        cacheReadTokens,
				CacheWriteTokens:       cacheWriteTokens,
				OutputTokens:           outputTokens,
				ReasoningTokens:        reasoningTokens,
				TotalTokens:            inputTokens + outputTokens,
				InputCostMicrodollars:  cost.InputCostMicrodollars,
				OutputCostMicrodollars: cost.OutputCostMicrodollars,
				CacheCostMicrodollars:  cost.CacheCostMicrodollars,
				CostMicrodollars:       cost.CostMicrodollars,
				PricingStatus:          cost.PricingStatus,
				ErrorMessage:           errMsg,
				Metadata:               &db.JSON[map[string]any]{V: metadata},
				OccurredAt:             occurredAt,
			}
			if err := model.Create(ctx, &ev); err != nil {
				return result, err
			}
			result.Imported++
		}
	}

	return result, nil
}

func parseJSONMap(raw *string) map[string]any {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return map[string]any{}
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(*raw), &out); err != nil || out == nil {
		return map[string]any{}
	}
	return out
}

func parseJSONSlice(raw *string) []map[string]any {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return nil
	}
	var out []map[string]any
	if err := json.Unmarshal([]byte(*raw), &out); err != nil {
		return nil
	}
	return out
}

func uniqueToolNames(calls []map[string]any) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(calls))
	for _, c := range calls {
		name, _ := c["name"].(string)
		if name == "" {
			continue
		}
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		out = append(out, name)
	}
	return out
}

func jsonInt64(v any) int64 {
	n, _ := anyInt64(v)
	return n
}

func anyInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case int:
		return int64(n), true
	case int64:
		return n, true
	case float64:
		return int64(n), true
	case json.Number:
		parsed, err := n.Int64()
		return parsed, err == nil
	case string:
		parsed, err := strconv.ParseInt(strings.TrimSpace(n), 10, 64)
		return parsed, err == nil
	default:
		return 0, false
	}
}
