package listeners

import (
	"context"
	"crypto/rand"
	"fmt"
	"log/slog"
	"strings"

	"go.laravel.com/ai"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	aiactions "app/actions/ai"
	"app/classifiers"
	"app/enums"
	"app/middleware"
	"app/models"
	"app/services"
)

// RecordPromptedUsage persists token and cost telemetry after an AI agent turn completes or pauses for approval.
func RecordPromptedUsage(ctx context.Context, ev ai.Prompted) error {
	safelyRecordAI(ctx, func() error {
		uc, _ := classifiers.UsageContextFrom(ctx)
		feature := uc.Feature
		if !feature.Valid() {
			feature = enums.AiUsageFeatureOther
		}

		agentClass := uc.ClassifierClass
		if agentClass == "" {
			agentClass = ev.Agent
		}

		provider := aiactions.NormalizeProvider(ev.Provider)
		if provider == "" {
			provider = "openai"
		}
		modelName := strings.TrimSpace(ev.Model)
		if modelName == "" {
			modelName = "unknown"
		}

		inTokens := max(int64(0), int64(ev.Usage.InputTokens))
		outTokens := max(int64(0), int64(ev.Usage.OutputTokens))
		cacheRead := max(int64(0), int64(ev.Usage.CacheReadTokens))
		cacheWrite := max(int64(0), int64(ev.Usage.CacheWriteTokens))
		reasoning := max(int64(0), int64(ev.Usage.ReasoningTokens))

		cost, _, err := aiactions.CalculateUsageCost(ctx, services.AIUsageCostInput{
			Provider:         provider,
			Model:            modelName,
			InputTokens:      inTokens,
			OutputTokens:     outTokens,
			CacheReadTokens:  cacheRead,
			CacheWriteTokens: cacheWrite,
			ReasoningTokens:  reasoning,
		}, nil)
		if err != nil {
			return err
		}

		status := "completed"
		if ev.AwaitingApproval {
			status = "paused"
		}

		steps := max(int64(1), int64(ev.Steps))
		durationMs := max(int64(0), ev.Duration.Milliseconds())
		invID := truncateString(ev.InvocationID, 128)
		if invID == "" {
			invID = "agent:" + randomUUID()
		}

		return insertUsageEventIfAbsent(ctx, models.AiUsageEvent{
			InvocationID:           invID,
			TeamID:                 uc.TeamID,
			UserID:                 uc.UserID,
			ImpersonatorID:         impersonatorIDFromContext(ctx),
			Feature:                feature.String(),
			AgentClass:             truncateString(agentClass, 192),
			Provider:               truncateString(provider, 64),
			ModelName:              truncateString(modelName, 128),
			ConversationID:         uc.ConversationID,
			Status:                 status,
			IsStreamed:             false,
			StepsCount:             steps,
			ToolCallsCount:         0,
			InputTokens:            inTokens,
			UncachedInputTokens:    cost.UncachedInputTokens,
			CacheReadTokens:        cacheRead,
			CacheWriteTokens:       cacheWrite,
			OutputTokens:           outTokens,
			ReasoningTokens:        reasoning,
			TotalTokens:            inTokens + outTokens,
			InputCostMicrodollars:  cost.InputCostMicrodollars,
			OutputCostMicrodollars: cost.OutputCostMicrodollars,
			CacheCostMicrodollars:  cost.CacheCostMicrodollars,
			CostMicrodollars:       cost.CostMicrodollars,
			PricingStatus:          cost.PricingStatus,
			DurationMs:             &durationMs,
			Metadata:               optionalJSONMetadata(uc.Metadata),
			OccurredAt:             date.Now(ctx).UTC(),
		})
	})

	return nil
}

// RecordPromptFailedUsage records failed AI agent invocations without failing the caller.
func RecordPromptFailedUsage(ctx context.Context, ev ai.PromptFailed) error {
	safelyRecordAI(ctx, func() error {
		uc, _ := classifiers.UsageContextFrom(ctx)
		feature := uc.Feature
		if !feature.Valid() {
			feature = enums.AiUsageFeatureOther
		}

		agentClass := uc.ClassifierClass
		if agentClass == "" {
			agentClass = ev.Agent
		}

		provider := aiactions.NormalizeProvider(ev.Provider)
		if provider == "" {
			provider = "openai"
		}
		modelName := strings.TrimSpace(ev.Model)
		if modelName == "" {
			modelName = "unknown"
		}

		durationMs := max(int64(0), ev.Duration.Milliseconds())
		invID := truncateString(ev.InvocationID, 128)
		if invID == "" {
			invID = "agent:" + randomUUID()
		}

		var errMsg *string
		if ev.Err != nil {
			msg := truncateString(strings.TrimSpace(ev.Err.Error()), 255)
			if msg != "" {
				errMsg = &msg
			}
		}

		return insertUsageEventIfAbsent(ctx, models.AiUsageEvent{
			InvocationID:   invID,
			TeamID:         uc.TeamID,
			UserID:         uc.UserID,
			ImpersonatorID: impersonatorIDFromContext(ctx),
			Feature:        feature.String(),
			AgentClass:     truncateString(agentClass, 192),
			Provider:       truncateString(provider, 64),
			ModelName:      truncateString(modelName, 128),
			ConversationID: uc.ConversationID,
			Status:         "failed",
			IsStreamed:     false,
			StepsCount:     max(int64(1), int64(ev.Steps)),
			PricingStatus:  "priced",
			DurationMs:     &durationMs,
			ErrorMessage:   errMsg,
			Metadata:       optionalJSONMetadata(uc.Metadata),
			OccurredAt:     date.Now(ctx).UTC(),
		})
	})

	return nil
}

// RecordClassifiedUsage persists token and cost telemetry for completed AI classification calls.
func RecordClassifiedUsage(ctx context.Context, ev ai.Classified) error {
	safelyRecordAI(ctx, func() error {
		uc, _ := classifiers.UsageContextFrom(ctx)
		feature := uc.Feature
		if !feature.Valid() {
			feature = enums.AiUsageFeatureOther
		}

		classifierClass := uc.ClassifierClass
		if classifierClass == "" {
			classifierClass = "classification"
		}

		provider := aiactions.NormalizeProvider(ev.Provider)
		if provider == "" {
			provider = "gemini"
		}
		modelName := strings.TrimSpace(ev.Model)
		if modelName == "" {
			modelName = "gemini-decision-1"
		}

		inTokens := max(int64(0), int64(ev.Usage.InputTokens))
		outTokens := max(int64(0), int64(ev.Usage.OutputTokens))
		cacheRead := max(int64(0), int64(ev.Usage.CacheReadTokens))
		cacheWrite := max(int64(0), int64(ev.Usage.CacheWriteTokens))
		reasoning := max(int64(0), int64(ev.Usage.ReasoningTokens))

		cost, _, err := aiactions.CalculateUsageCost(ctx, services.AIUsageCostInput{
			Provider:         provider,
			Model:            modelName,
			InputTokens:      inTokens,
			OutputTokens:     outTokens,
			CacheReadTokens:  cacheRead,
			CacheWriteTokens: cacheWrite,
			ReasoningTokens:  reasoning,
		}, nil)
		if err != nil {
			return err
		}

		meta := cloneMetadata(uc.Metadata)
		meta["question_count"] = ev.QuestionCount

		durationMs := max(int64(0), ev.Duration.Milliseconds())
		invID := truncateString(uc.InvocationID, 128)
		if invID == "" {
			invID = "classify:" + randomUUID()
		}

		return insertUsageEventIfAbsent(ctx, models.AiUsageEvent{
			InvocationID:           invID,
			TeamID:                 uc.TeamID,
			UserID:                 uc.UserID,
			ImpersonatorID:         impersonatorIDFromContext(ctx),
			Feature:                feature.String(),
			AgentClass:             truncateString(classifierClass, 192),
			Provider:               truncateString(provider, 64),
			ModelName:              truncateString(modelName, 128),
			Status:                 "completed",
			IsStreamed:             false,
			StepsCount:             1,
			ToolCallsCount:         0,
			InputTokens:            inTokens,
			UncachedInputTokens:    cost.UncachedInputTokens,
			CacheReadTokens:        cacheRead,
			CacheWriteTokens:       cacheWrite,
			OutputTokens:           outTokens,
			ReasoningTokens:        reasoning,
			TotalTokens:            inTokens + outTokens,
			InputCostMicrodollars:  cost.InputCostMicrodollars,
			OutputCostMicrodollars: cost.OutputCostMicrodollars,
			CacheCostMicrodollars:  cost.CacheCostMicrodollars,
			CostMicrodollars:       cost.CostMicrodollars,
			PricingStatus:          cost.PricingStatus,
			DurationMs:             &durationMs,
			Metadata:               optionalJSONMetadata(meta),
			OccurredAt:             date.Now(ctx).UTC(),
		})
	})

	return nil
}

// RecordClassificationFailedUsage persists failed AI classification calls without disrupting fail-open handling.
func RecordClassificationFailedUsage(ctx context.Context, ev ai.ClassificationFailed) error {
	safelyRecordAI(ctx, func() error {
		uc, _ := classifiers.UsageContextFrom(ctx)
		feature := uc.Feature
		if !feature.Valid() {
			feature = enums.AiUsageFeatureOther
		}

		classifierClass := uc.ClassifierClass
		if classifierClass == "" {
			classifierClass = "classification"
		}

		provider := aiactions.NormalizeProvider(ev.Provider)
		if provider == "" {
			provider = "gemini"
		}
		modelName := strings.TrimSpace(ev.Model)
		if modelName == "" {
			modelName = "gemini-decision-1"
		}

		durationMs := max(int64(0), ev.Duration.Milliseconds())
		invID := truncateString(uc.InvocationID, 128)
		if invID == "" {
			invID = "classify:" + randomUUID()
		}

		var errMsg *string
		if ev.Err != nil {
			msg := truncateString(strings.TrimSpace(ev.Err.Error()), 255)
			if msg != "" {
				errMsg = &msg
			}
		}

		return insertUsageEventIfAbsent(ctx, models.AiUsageEvent{
			InvocationID:   invID,
			TeamID:         uc.TeamID,
			UserID:         uc.UserID,
			ImpersonatorID: impersonatorIDFromContext(ctx),
			Feature:        feature.String(),
			AgentClass:     truncateString(classifierClass, 192),
			Provider:       truncateString(provider, 64),
			ModelName:      truncateString(modelName, 128),
			Status:         "failed",
			IsStreamed:     false,
			StepsCount:     1,
			PricingStatus:  "priced",
			DurationMs:     &durationMs,
			ErrorMessage:   errMsg,
			Metadata:       optionalJSONMetadata(uc.Metadata),
			OccurredAt:     date.Now(ctx).UTC(),
		})
	})

	return nil
}

// RecordAudioUsage persists token, cost, and payload metadata telemetry for completed AI audio synthesis calls.
func RecordAudioUsage(ctx context.Context, ev ai.AudioGenerated) error {
	safelyRecordAI(ctx, func() error {
		uc, _ := classifiers.UsageContextFrom(ctx)
		feature := uc.Feature
		if !feature.Valid() {
			feature = enums.AiUsageFeatureOther
		}

		agentClass := uc.ClassifierClass
		if agentClass == "" {
			agentClass = "audio_synthesis"
		}

		provider := aiactions.NormalizeProvider(ev.Provider)
		if provider == "" {
			provider = "openai"
		}
		modelName := strings.TrimSpace(ev.Model)
		if modelName == "" {
			modelName = "unknown"
		}

		inTokens := max(int64(0), int64(ev.Usage.InputTokens))
		outTokens := max(int64(0), int64(ev.Usage.OutputTokens))
		cacheRead := max(int64(0), int64(ev.Usage.CacheReadTokens))
		cacheWrite := max(int64(0), int64(ev.Usage.CacheWriteTokens))
		reasoning := max(int64(0), int64(ev.Usage.ReasoningTokens))

		cost, _, err := aiactions.CalculateUsageCost(ctx, services.AIUsageCostInput{
			Provider:         provider,
			Model:            modelName,
			InputTokens:      inTokens,
			OutputTokens:     outTokens,
			CacheReadTokens:  cacheRead,
			CacheWriteTokens: cacheWrite,
			ReasoningTokens:  reasoning,
		}, nil)
		if err != nil {
			return err
		}

		meta := cloneMetadata(uc.Metadata)
		meta["byte_len"] = ev.ByteLen
		if ev.MimeType != "" {
			meta["mime_type"] = ev.MimeType
		}

		durationMs := max(int64(0), ev.Duration.Milliseconds())
		invID := truncateString(uc.InvocationID, 128)
		if invID == "" {
			invID = "audio:" + randomUUID()
		}

		return insertUsageEventIfAbsent(ctx, models.AiUsageEvent{
			InvocationID:           invID,
			TeamID:                 uc.TeamID,
			UserID:                 uc.UserID,
			ImpersonatorID:         impersonatorIDFromContext(ctx),
			Feature:                feature.String(),
			AgentClass:             truncateString(agentClass, 192),
			Provider:               truncateString(provider, 64),
			ModelName:              truncateString(modelName, 128),
			ConversationID:         uc.ConversationID,
			Status:                 "completed",
			IsStreamed:             false,
			StepsCount:             1,
			ToolCallsCount:         0,
			InputTokens:            inTokens,
			UncachedInputTokens:    cost.UncachedInputTokens,
			CacheReadTokens:        cacheRead,
			CacheWriteTokens:       cacheWrite,
			OutputTokens:           outTokens,
			ReasoningTokens:        reasoning,
			TotalTokens:            inTokens + outTokens,
			InputCostMicrodollars:  cost.InputCostMicrodollars,
			OutputCostMicrodollars: cost.OutputCostMicrodollars,
			CacheCostMicrodollars:  cost.CacheCostMicrodollars,
			CostMicrodollars:       cost.CostMicrodollars,
			PricingStatus:          cost.PricingStatus,
			DurationMs:             &durationMs,
			Metadata:               optionalJSONMetadata(meta),
			OccurredAt:             date.Now(ctx).UTC(),
		})
	})

	return nil
}

// RecordAudioFailedUsage persists failed AI audio synthesis calls without disrupting callers.
func RecordAudioFailedUsage(ctx context.Context, ev ai.AudioFailed) error {
	safelyRecordAI(ctx, func() error {
		uc, _ := classifiers.UsageContextFrom(ctx)
		feature := uc.Feature
		if !feature.Valid() {
			feature = enums.AiUsageFeatureOther
		}

		agentClass := uc.ClassifierClass
		if agentClass == "" {
			agentClass = "audio_synthesis"
		}

		provider := aiactions.NormalizeProvider(ev.Provider)
		if provider == "" {
			provider = "openai"
		}
		modelName := strings.TrimSpace(ev.Model)
		if modelName == "" {
			modelName = "unknown"
		}

		durationMs := max(int64(0), ev.Duration.Milliseconds())
		invID := truncateString(uc.InvocationID, 128)
		if invID == "" {
			invID = "audio:" + randomUUID()
		}

		var errMsg *string
		if ev.Err != nil {
			msg := truncateString(strings.TrimSpace(ev.Err.Error()), 255)
			if msg != "" {
				errMsg = &msg
			}
		}

		return insertUsageEventIfAbsent(ctx, models.AiUsageEvent{
			InvocationID:   invID,
			TeamID:         uc.TeamID,
			UserID:         uc.UserID,
			ImpersonatorID: impersonatorIDFromContext(ctx),
			Feature:        feature.String(),
			AgentClass:     truncateString(agentClass, 192),
			Provider:       truncateString(provider, 64),
			ModelName:      truncateString(modelName, 128),
			ConversationID: uc.ConversationID,
			Status:         "failed",
			IsStreamed:     false,
			StepsCount:     1,
			PricingStatus:  "priced",
			DurationMs:     &durationMs,
			ErrorMessage:   errMsg,
			Metadata:       optionalJSONMetadata(uc.Metadata),
			OccurredAt:     date.Now(ctx).UTC(),
		})
	})

	return nil
}

// RecordTranscriptionUsage persists token, cost, and audio duration telemetry for completed AI transcription calls.
func RecordTranscriptionUsage(ctx context.Context, ev ai.TranscriptionGenerated) error {
	safelyRecordAI(ctx, func() error {
		uc, _ := classifiers.UsageContextFrom(ctx)
		feature := uc.Feature
		if !feature.Valid() {
			feature = enums.AiUsageFeatureOther
		}

		agentClass := uc.ClassifierClass
		if agentClass == "" {
			agentClass = "transcription"
		}

		provider := aiactions.NormalizeProvider(ev.Provider)
		if provider == "" {
			provider = "openai"
		}
		modelName := strings.TrimSpace(ev.Model)
		if modelName == "" {
			modelName = "unknown"
		}

		inTokens := max(int64(0), int64(ev.Usage.InputTokens))
		outTokens := max(int64(0), int64(ev.Usage.OutputTokens))
		cacheRead := max(int64(0), int64(ev.Usage.CacheReadTokens))
		cacheWrite := max(int64(0), int64(ev.Usage.CacheWriteTokens))
		reasoning := max(int64(0), int64(ev.Usage.ReasoningTokens))

		cost, _, err := aiactions.CalculateUsageCost(ctx, services.AIUsageCostInput{
			Provider:         provider,
			Model:            modelName,
			InputTokens:      inTokens,
			OutputTokens:     outTokens,
			CacheReadTokens:  cacheRead,
			CacheWriteTokens: cacheWrite,
			ReasoningTokens:  reasoning,
		}, nil)
		if err != nil {
			return err
		}

		meta := cloneMetadata(uc.Metadata)
		meta["segment_count"] = ev.SegmentCount
		if ev.Usage.AudioSeconds != nil {
			meta["audio_seconds"] = *ev.Usage.AudioSeconds
		}

		durationMs := max(int64(0), ev.Duration.Milliseconds())
		invID := truncateString(uc.InvocationID, 128)
		if invID == "" {
			invID = "transcription:" + randomUUID()
		}

		return insertUsageEventIfAbsent(ctx, models.AiUsageEvent{
			InvocationID:           invID,
			TeamID:                 uc.TeamID,
			UserID:                 uc.UserID,
			ImpersonatorID:         impersonatorIDFromContext(ctx),
			Feature:                feature.String(),
			AgentClass:             truncateString(agentClass, 192),
			Provider:               truncateString(provider, 64),
			ModelName:              truncateString(modelName, 128),
			ConversationID:         uc.ConversationID,
			Status:                 "completed",
			IsStreamed:             false,
			StepsCount:             1,
			ToolCallsCount:         0,
			InputTokens:            inTokens,
			UncachedInputTokens:    cost.UncachedInputTokens,
			CacheReadTokens:        cacheRead,
			CacheWriteTokens:       cacheWrite,
			OutputTokens:           outTokens,
			ReasoningTokens:        reasoning,
			TotalTokens:            inTokens + outTokens,
			InputCostMicrodollars:  cost.InputCostMicrodollars,
			OutputCostMicrodollars: cost.OutputCostMicrodollars,
			CacheCostMicrodollars:  cost.CacheCostMicrodollars,
			CostMicrodollars:       cost.CostMicrodollars,
			PricingStatus:          cost.PricingStatus,
			DurationMs:             &durationMs,
			Metadata:               optionalJSONMetadata(meta),
			OccurredAt:             date.Now(ctx).UTC(),
		})
	})

	return nil
}

// RecordTranscriptionFailedUsage persists failed AI transcription calls without disrupting callers.
func RecordTranscriptionFailedUsage(ctx context.Context, ev ai.TranscriptionFailed) error {
	safelyRecordAI(ctx, func() error {
		uc, _ := classifiers.UsageContextFrom(ctx)
		feature := uc.Feature
		if !feature.Valid() {
			feature = enums.AiUsageFeatureOther
		}

		agentClass := uc.ClassifierClass
		if agentClass == "" {
			agentClass = "transcription"
		}

		provider := aiactions.NormalizeProvider(ev.Provider)
		if provider == "" {
			provider = "openai"
		}
		modelName := strings.TrimSpace(ev.Model)
		if modelName == "" {
			modelName = "unknown"
		}

		durationMs := max(int64(0), ev.Duration.Milliseconds())
		invID := truncateString(uc.InvocationID, 128)
		if invID == "" {
			invID = "transcription:" + randomUUID()
		}

		var errMsg *string
		if ev.Err != nil {
			msg := truncateString(strings.TrimSpace(ev.Err.Error()), 255)
			if msg != "" {
				errMsg = &msg
			}
		}

		return insertUsageEventIfAbsent(ctx, models.AiUsageEvent{
			InvocationID:   invID,
			TeamID:         uc.TeamID,
			UserID:         uc.UserID,
			ImpersonatorID: impersonatorIDFromContext(ctx),
			Feature:        feature.String(),
			AgentClass:     truncateString(agentClass, 192),
			Provider:       truncateString(provider, 64),
			ModelName:      truncateString(modelName, 128),
			ConversationID: uc.ConversationID,
			Status:         "failed",
			IsStreamed:     false,
			StepsCount:     1,
			PricingStatus:  "priced",
			DurationMs:     &durationMs,
			ErrorMessage:   errMsg,
			Metadata:       optionalJSONMetadata(uc.Metadata),
			OccurredAt:     date.Now(ctx).UTC(),
		})
	})

	return nil
}

// LogFailedAiTool logs structured warning telemetry when an agent tool fails or panics.
func LogFailedAiTool(ctx context.Context, ev ai.ToolFailed) error {
	errType := ""
	if ev.Err != nil {
		errType = fmt.Sprintf("%T", ev.Err)
	}
	slog.WarnContext(ctx, "AI tool execution failed.",
		"agent", ev.Agent,
		"tool", ev.Tool,
		"error_type", errType,
		"duration_ms", float64(ev.Duration.Microseconds())/1000.0,
		"invocation_id", ev.InvocationID,
		"tool_invocation_id", ev.CallID,
		"step_number", ev.StepNumber,
	)
	return nil
}

func insertUsageEventIfAbsent(ctx context.Context, ev models.AiUsageEvent) error {
	exists, err := db.Table("ai_usage_events").
		WhereEq("invocation_id", ev.InvocationID).
		Exists(ctx)
	if err != nil {
		return err
	}
	if exists {
		return nil
	}
	return model.Create(ctx, &ev)
}

func safelyRecordAI(ctx context.Context, fn func() error) {
	if err := fn(); err != nil {
		slog.WarnContext(ctx, "Failed to record AI usage telemetry", "error", err)
	}
}

func impersonatorIDFromContext(ctx context.Context) *int64 {
	imp := middleware.ImpersonationContext(ctx)
	if imp == nil || imp.ImpersonatorID <= 0 {
		return nil
	}
	id := imp.ImpersonatorID
	return &id
}

func cloneMetadata(in map[string]any) map[string]any {
	out := make(map[string]any, len(in)+1)
	for k, v := range in {
		out[k] = v
	}
	return out
}

func optionalJSONMetadata(meta map[string]any) *db.JSON[map[string]any] {
	if len(meta) == 0 {
		return nil
	}
	return &db.JSON[map[string]any]{V: meta}
}

func truncateString(s string, maxLen int) string {
	if maxLen <= 0 || len(s) <= maxLen {
		return s
	}
	return s[:maxLen]
}

func randomUUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
