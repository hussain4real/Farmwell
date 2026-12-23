package commands

import (
	"cmp"
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/console"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	aiactions "app/actions/ai"
	"app/enums"
	"app/models"
	"app/services"
)

// BackfillResult reports how many historical assistant messages were imported or skipped.
type BackfillResult struct {
	Imported int `json:"imported"`
	Skipped  int `json:"skipped"`
}

// BackfillAiUsage imports historical AI usage events from stored assistant conversation messages.
type BackfillAiUsage struct{}

func (*BackfillAiUsage) Name() string { return "ai:backfill-usage" }
func (*BackfillAiUsage) Description() string {
	return "Backfill AI usage events from stored assistant conversation messages"
}

func (*BackfillAiUsage) Run(ctx context.Context, c *console.Console) error {
	result, err := BackfillAiUsageEvents(ctx)
	if err != nil {
		return err
	}

	c.Successf("Imported %d historical AI usage events (%d skipped).", result.Imported, result.Skipped)
	return nil
}

type storedConversationMessage struct {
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

// BackfillAiUsageEvents mirrors App\Actions\Ai\BackfillAiUsageEvents against agent_conversation_messages.
func BackfillAiUsageEvents(ctx context.Context) (BackfillResult, error) {
	result := BackfillResult{}
	aiCfg := aiactions.ResolveAIConfig(ctx)
	defaultProvider := cmp.Or(aiCfg.DefaultProvider, "openai")
	defaultModel := cmp.Or(aiCfg.AssistantModel, "unknown")

	sessions, err := model.Query[models.WhatsappAssistantSession]().
		WhereNotNull("conversation_id").
		Get(ctx)
	if err != nil {
		return result, err
	}

	whatsappConvIDs := make([]string, 0, len(sessions))
	whatsappConvMap := make(map[string]models.WhatsappAssistantSession, len(sessions))
	for _, s := range sessions {
		if s.ConversationID != nil && *s.ConversationID != "" {
			whatsappConvIDs = append(whatsappConvIDs, *s.ConversationID)
			whatsappConvMap[*s.ConversationID] = s
		}
	}

	if len(whatsappConvIDs) > 0 {
		if _, err := db.Table("ai_usage_events").
			WhereEq("feature", enums.AiUsageFeatureAssistant.String()).
			WhereIn("conversation_id", whatsappConvIDs).
			Update(ctx, db.Values{"feature": enums.AiUsageFeatureWhatsappAssistant.String()}); err != nil {
			return result, err
		}
	}

	const batchSize = 100
	lastID := ""
	now := date.Now(ctx).UTC()

	for {
		q := db.Table("agent_conversation_messages").
			Select("id", "conversation_id", "user_id", "agent", "status", "tool_calls", "usage", "meta", "created_at").
			WhereEq("role", "assistant").
			OrderBy("id").
			Limit(batchSize)
		if lastID != "" {
			q = q.Where("id", ">", lastID)
		}

		messages, err := q.Get[storedConversationMessage](ctx)
		if err != nil {
			return result, err
		}
		if len(messages) == 0 {
			break
		}

		invocationIDs := make([]string, 0, len(messages))
		for _, msg := range messages {
			invocationIDs = append(invocationIDs, "backfill:msg:"+msg.ID)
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
			invocationID := "backfill:msg:" + msg.ID
			if _, exists := existingMap[invocationID]; exists {
				result.Skipped++
				continue
			}

			usage := decodeJSONMap(msg.Usage)
			meta := decodeJSONMap(msg.Meta)
			toolCalls := decodeJSONSlice(msg.ToolCalls)

			var teamID *int64
			var userID *int64
			if parsedTeam := int64FromAny(meta["team_id"]); parsedTeam != nil && *parsedTeam > 0 {
				teamID = parsedTeam
			}
			if msg.UserID != nil {
				if parsedUser, err := strconv.ParseInt(strings.TrimSpace(*msg.UserID), 10, 64); err == nil && parsedUser > 0 {
					userID = &parsedUser
				}
			}

			waSession, isWhatsApp := whatsappConvMap[msg.ConversationID]
			if isWhatsApp {
				if teamID == nil && waSession.TeamID != nil {
					teamID = waSession.TeamID
				}
				if userID == nil && waSession.UserID > 0 {
					u := waSession.UserID
					userID = &u
				}
			}

			rawProvider := stringFromAny(meta["provider"])
			if rawProvider == "" {
				rawProvider = defaultProvider
			}
			provider := services.NormalizeAIProvider(rawProvider)
			if provider == "" {
				provider = "openai"
			}

			modelName := stringFromAny(meta["model"])
			if modelName == "" {
				modelName = defaultModel
			}

			inputTokens := max(int64(0), int64Value(usage["input_tokens"]))
			outputTokens := max(int64(0), int64Value(usage["output_tokens"]))
			cacheReadTokens := max(int64(0), int64Value(usage["cache_read_input_tokens"]))
			cacheWriteTokens := max(int64(0), int64Value(usage["cache_write_input_tokens"]))
			reasoningTokens := max(int64(0), int64Value(usage["reasoning_tokens"]))

			price := lookupAIModelPrice(ctx, provider, modelName)
			cost := services.CalculateAIUsageCost(services.AIUsageCostInput{
				Provider:         provider,
				Model:            modelName,
				InputTokens:      inputTokens,
				OutputTokens:     outputTokens,
				CacheReadTokens:  cacheReadTokens,
				CacheWriteTokens: cacheWriteTokens,
				ReasoningTokens:  reasoningTokens,
			}, price)

			toolNames := extractToolNames(toolCalls)
			agentName := cmp.Or(msg.Agent, "farmwell-assistant")
			feature := enums.AiUsageFeatureAssistant
			if !strings.Contains(strings.ToLower(agentName), "farmwellassistant") &&
				!strings.Contains(strings.ToLower(agentName), "farmwell-assistant") &&
				agentName != "App\\Ai\\Agents\\FarmwellAssistant" {
				feature = enums.AiUsageFeatureOther
			} else if isWhatsApp {
				feature = enums.AiUsageFeatureWhatsappAssistant
			}

			var errMsg *string
			if rawErr := stringFromAny(meta["error"]); rawErr != "" {
				if len(rawErr) > 255 {
					rawErr = rawErr[:255]
				}
				errMsg = &rawErr
			}

			metadata := map[string]any{"backfilled": true}
			if len(toolNames) > 0 {
				metadata["tools"] = toolNames
			}
			metaJSON := db.NewJSON(metadata)

			convID := msg.ConversationID
			var convPtr *string
			if convID != "" {
				convPtr = &convID
			}

			occurredAt := now
			if msg.CreatedAt != nil && !msg.CreatedAt.IsZero() {
				occurredAt = msg.CreatedAt.UTC()
			}

			status := cmp.Or(msg.Status, "completed")
			event := models.AiUsageEvent{
				InvocationID:           invocationID,
				TeamID:                 teamID,
				UserID:                 userID,
				Feature:                feature.String(),
				AgentClass:             agentName,
				Provider:               provider,
				ModelName:              modelName,
				ConversationID:         convPtr,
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
				Metadata:               &metaJSON,
				OccurredAt:             occurredAt,
			}
			if err := model.Create(ctx, &event); err != nil {
				return result, err
			}

			result.Imported++
		}

		if len(messages) < batchSize {
			break
		}
	}

	return result, nil
}

func decodeJSONMap(raw *string) map[string]any {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return map[string]any{}
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(*raw), &out); err != nil || out == nil {
		return map[string]any{}
	}
	return out
}

func decodeJSONSlice(raw *string) []map[string]any {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return nil
	}
	var out []map[string]any
	if err := json.Unmarshal([]byte(*raw), &out); err != nil {
		return nil
	}
	return out
}

func extractToolNames(calls []map[string]any) []string {
	seen := make(map[string]struct{}, len(calls))
	names := make([]string, 0, len(calls))
	for _, call := range calls {
		name := stringFromAny(call["name"])
		if name == "" {
			continue
		}
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		names = append(names, name)
	}
	return names
}

func stringFromAny(v any) string {
	s, ok := v.(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(s)
}

func int64Value(v any) int64 {
	ptr := int64FromAny(v)
	if ptr == nil {
		return 0
	}
	return *ptr
}

func int64FromAny(v any) *int64 {
	switch val := v.(type) {
	case float64:
		n := int64(val)
		return &n
	case int64:
		n := val
		return &n
	case int:
		n := int64(val)
		return &n
	case json.Number:
		n, err := val.Int64()
		if err != nil {
			return nil
		}
		return &n
	case string:
		n, err := strconv.ParseInt(strings.TrimSpace(val), 10, 64)
		if err != nil {
			return nil
		}
		return &n
	default:
		return nil
	}
}
