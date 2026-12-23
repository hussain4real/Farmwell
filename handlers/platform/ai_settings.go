package platform

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"go.laravel.com/ai"
	"go.laravel.com/date"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	aiactions "app/actions/ai"
	"app/actions/audit"
	"app/classifiers"
	"app/models"
)

const (
	aiTextProbeTimeout           = 20 * time.Second
	aiClassificationProbeTimeout = 15 * time.Second
	aiProbeMaxOutputTokens       = 512
	aiProbeSampleMaxRunes        = 120
	aiProbeErrorMaxRunes         = 240
)

var (
	aiSecretBearerPattern = regexp.MustCompile(`(?i)\bBearer\s+[A-Za-z0-9._~+/=-]+`)
	aiSecretPrefixPattern = regexp.MustCompile(`\b(?:sk|rk|pk|AIza|xai|gsk|lcg|ts)[-_A-Za-z0-9]{10,}\b`)
	aiSecretQueryPattern  = regexp.MustCompile(`(?i)\b(api[_-]?key|access[_-]?token|key|token)=([^&\s"']+)`)
	aiWhitespacePattern   = regexp.MustCompile(`\s+`)
)

// TestPlatformAIModel represents the JSON payload for testing a single provider/model pair.
type TestPlatformAIModel struct {
	Target   string `json:"target"`
	Provider string `json:"provider"`
	Model    string `json:"model"`
}

func (f *TestPlatformAIModel) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Target, rule.Required, rule.In("text", "classification")),
		rule.Field(&f.Provider, rule.Required, rule.Max(64)),
		rule.Field(&f.Model, rule.Required, rule.Max(128)),
	)
}

// UpdatePlatformAISettings represents the JSON payload for saving verified platform AI overrides.
type UpdatePlatformAISettings struct {
	DefaultProvider        string            `json:"default_provider"`
	AssistantModel         string            `json:"assistant_model"`
	AssistantFastModel     string            `json:"assistant_fast_model"`
	SummaryModel           string            `json:"summary_model"`
	ClassificationEnabled  bool              `json:"classification_enabled"`
	ClassificationProvider string            `json:"classification_provider"`
	ClassificationModel    string            `json:"classification_model"`
	VerificationTokens     map[string]string `json:"verification_tokens"`
	Reason                 *string           `json:"reason"`
}

func (f *UpdatePlatformAISettings) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.DefaultProvider, rule.Required, rule.Max(64)),
		rule.Field(&f.AssistantModel, rule.Required, rule.Max(128)),
		rule.Field(&f.AssistantFastModel, rule.Required, rule.Max(128)),
		rule.Field(&f.SummaryModel, rule.Required, rule.Max(128)),
		rule.Field(&f.ClassificationProvider, rule.Max(64)),
		rule.Field(&f.ClassificationModel, rule.Max(128)),
		rule.Field(&f.Reason, rule.Max(maxReasonLength)),
	)
}

func buildAISettingsProp(ctx context.Context, prices []models.AiModelPrice) map[string]any {
	eff := aiactions.ResolveAIConfig(ctx)
	env := aiactions.ResolveEnvAIConfig(ctx)
	catalog := aiactions.BuildProviderCatalog(ctx, eff, env, prices)

	return map[string]any{
		"effective":   eff,
		"envDefaults": env,
		"catalog":     catalog,
	}
}

// AiSettingsTest executes a live connectivity probe for a provider/model pair without writing usage telemetry.
func AiSettingsTest(r *web.Request) *web.Response {
	actor := models.CurrentUser(r)
	if actor == nil {
		return web.Abort(http.StatusUnauthorized)
	}

	form, err := r.Validate[TestPlatformAIModel]()
	if err != nil {
		return web.Fail(err)
	}

	target := strings.ToLower(strings.TrimSpace(form.Target))
	provider := strings.ToLower(strings.TrimSpace(form.Provider))
	modelID := strings.TrimSpace(form.Model)

	errs := validation.Errors{}
	if target == "text" {
		if !aiactions.IsSupportedTextProvider(provider) {
			errs.Add("provider", "The selected text generation provider is not supported.")
		}
	} else {
		if !aiactions.IsSupportedClassificationProvider(provider) {
			errs.Add("provider", "The selected classification provider is not supported.")
		}
	}
	if !aiactions.IsValidModelID(modelID) {
		errs.Add("model", "Enter a valid model identifier (letters, numbers, ., _, :, /, -).")
	}
	if len(errs) > 0 {
		return web.InvalidErrors(errs)
	}

	configured, envKey := aiactions.ProviderConfigStatus(r, provider)
	if !configured {
		return web.JSON(map[string]any{
			"ok":       false,
			"target":   target,
			"provider": provider,
			"model":    modelID,
			"error":    fmt.Sprintf("%s is not configured in this environment. Set %s before testing or switching to %s.", envKey, envKey, provider),
		})
	}

	probeCtx := classifiers.WithUsageContext(r, classifiers.UsageContext{SkipUsage: true})
	started := time.Now()

	var (
		sample           string
		resolvedProvider string
		resolvedModel    string
	)

	if target == "text" {
		resp, probeErr := ai.Prompt("Reply with exactly: OK").
			Instructions("You are responding to an automated provider connectivity check. Reply with exactly: OK").
			Provider(ai.Provider(provider)).
			Model(ai.ModelID(modelID)).
			MaxOutputTokens(aiProbeMaxOutputTokens).
			Timeout(aiTextProbeTimeout).
			Run(probeCtx)
		latencyMs := time.Since(started).Milliseconds()
		if probeErr != nil {
			sanitized := sanitizeAIProbeError(probeErr)
			slog.WarnContext(r, "platform: AI text model test probe failed",
				"provider", provider,
				"model", modelID,
				"latency_ms", latencyMs,
				"error", sanitized,
			)
			return web.JSON(map[string]any{
				"ok":        false,
				"target":    target,
				"provider":  provider,
				"model":     modelID,
				"latencyMs": latencyMs,
				"error":     sanitized,
			})
		}

		reply := strings.TrimSpace(resp.Text)
		if reply == "" {
			return web.JSON(map[string]any{
				"ok":        false,
				"target":    target,
				"provider":  provider,
				"model":     modelID,
				"latencyMs": latencyMs,
				"error":     "The provider returned an empty response.",
			})
		}
		sample = truncateRunes(aiWhitespacePattern.ReplaceAllString(reply, " "), aiProbeSampleMaxRunes)
		resolvedProvider = cmp.Or(strings.TrimSpace(resp.Provider), provider)
		resolvedModel = cmp.Or(strings.TrimSpace(resp.Model), modelID)
	} else {
		resp, probeErr := ai.Classify("Show my recent farm expenses for this month.").
			Boolean("is_read_only", "Is this a read-only question that does not create, update, or delete records?").
			Provider(ai.Provider(provider)).
			Model(modelID).
			Timeout(aiClassificationProbeTimeout).
			Run(probeCtx)
		latencyMs := time.Since(started).Milliseconds()
		if probeErr != nil {
			sanitized := sanitizeAIProbeError(probeErr)
			slog.WarnContext(r, "platform: AI classification model test probe failed",
				"provider", provider,
				"model", modelID,
				"latency_ms", latencyMs,
				"error", sanitized,
			)
			return web.JSON(map[string]any{
				"ok":        false,
				"target":    target,
				"provider":  provider,
				"model":     modelID,
				"latencyMs": latencyMs,
				"error":     sanitized,
			})
		}

		ans, ansErr := resp.Boolean("is_read_only")
		if ansErr != nil {
			sanitized := sanitizeAIProbeError(ansErr)
			return web.JSON(map[string]any{
				"ok":        false,
				"target":    target,
				"provider":  provider,
				"model":     modelID,
				"latencyMs": latencyMs,
				"error":     sanitized,
			})
		}
		if ans.Probability > 0 {
			pct := int(math.Round(ans.Probability * 100))
			sample = fmt.Sprintf("is_read_only=%t (%d%%)", ans.IsTrue(), pct)
		} else {
			sample = fmt.Sprintf("is_read_only=%t", ans.IsTrue())
		}
		resolvedProvider = cmp.Or(strings.TrimSpace(resp.Provider), provider)
		resolvedModel = cmp.Or(strings.TrimSpace(resp.Model), modelID)
	}

	now := date.Now(r).UTC()
	latencyMs := time.Since(started).Milliseconds()
	token, err := aiactions.SealModelVerificationToken(r, actor.ID, target, provider, modelID, now)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{
		"ok":                     true,
		"target":                 target,
		"provider":               provider,
		"model":                  modelID,
		"resolvedProvider":       resolvedProvider,
		"resolvedModel":          resolvedModel,
		"latencyMs":              latencyMs,
		"sample":                 sample,
		"verificationToken":      token,
		"verificationExpiresAt":  now.Add(aiactions.ModelVerificationTokenTTL).Format(time.RFC3339),
		"verificationTtlSeconds": int(aiactions.ModelVerificationTokenTTL / time.Second),
	})
}

// AiSettingsUpdate persists platform AI provider/model overrides after verifying all changed active slots.
func AiSettingsUpdate(r *web.Request) *web.Response {
	actor := models.CurrentUser(r)
	if actor == nil {
		return web.Abort(http.StatusUnauthorized)
	}

	form, err := r.Validate[UpdatePlatformAISettings]()
	if err != nil {
		return web.Fail(err)
	}

	current := aiactions.ResolveAIConfig(r)

	defaultProvider := strings.ToLower(strings.TrimSpace(form.DefaultProvider))
	assistantModel := strings.TrimSpace(form.AssistantModel)
	assistantFastModel := strings.TrimSpace(form.AssistantFastModel)
	summaryModel := strings.TrimSpace(form.SummaryModel)
	classificationEnabled := form.ClassificationEnabled
	classificationProvider := strings.ToLower(strings.TrimSpace(form.ClassificationProvider))
	classificationModel := strings.TrimSpace(form.ClassificationModel)

	if classificationProvider == "" {
		classificationProvider = current.ClassificationProvider
	}
	if classificationModel == "" {
		classificationModel = current.ClassificationModel
	}

	errs := validation.Errors{}
	if !aiactions.IsSupportedTextProvider(defaultProvider) {
		errs.Add("default_provider", "The selected text generation provider is not supported.")
	} else if configured, envKey := aiactions.ProviderConfigStatus(r, defaultProvider); !configured {
		errs.Add("default_provider", fmt.Sprintf("%s is not configured in this environment.", envKey))
	}

	if !aiactions.IsValidModelID(assistantModel) {
		errs.Add("assistant_model", "Enter a valid model identifier for Assistant (Flagship).")
	}
	if !aiactions.IsValidModelID(assistantFastModel) {
		errs.Add("assistant_fast_model", "Enter a valid model identifier for Assistant (Fast).")
	}
	if !aiactions.IsValidModelID(summaryModel) {
		errs.Add("summary_model", "Enter a valid model identifier for Summaries.")
	}

	if classificationEnabled {
		if !aiactions.IsSupportedClassificationProvider(classificationProvider) {
			errs.Add("classification_provider", "The selected classification provider is not supported.")
		} else if configured, envKey := aiactions.ProviderConfigStatus(r, classificationProvider); !configured {
			errs.Add("classification_provider", fmt.Sprintf("%s is not configured in this environment.", envKey))
		}
		if !aiactions.IsValidModelID(classificationModel) {
			errs.Add("classification_model", "Enter a valid model identifier for Classification.")
		}
	} else {
		if classificationProvider != "" && !aiactions.IsSupportedClassificationProvider(classificationProvider) {
			errs.Add("classification_provider", "The selected classification provider is not supported.")
		}
		if classificationModel != "" && !aiactions.IsValidModelID(classificationModel) {
			errs.Add("classification_model", "Enter a valid model identifier for Classification.")
		}
	}

	if len(errs) > 0 {
		return web.InvalidErrors(errs)
	}

	now := date.Now(r)
	tokens := form.VerificationTokens

	type slotCheck struct {
		field    string
		target   string
		provider string
		model    string
		changed  bool
	}
	checks := []slotCheck{
		{
			field:    "assistant_model",
			target:   "text",
			provider: defaultProvider,
			model:    assistantModel,
			changed:  defaultProvider != current.DefaultProvider || assistantModel != current.AssistantModel,
		},
		{
			field:    "assistant_fast_model",
			target:   "text",
			provider: defaultProvider,
			model:    assistantFastModel,
			changed:  defaultProvider != current.DefaultProvider || assistantFastModel != current.AssistantFastModel,
		},
		{
			field:    "summary_model",
			target:   "text",
			provider: defaultProvider,
			model:    summaryModel,
			changed:  defaultProvider != current.DefaultProvider || summaryModel != current.SummaryModel,
		},
		{
			field:    "classification_model",
			target:   "classification",
			provider: classificationProvider,
			model:    classificationModel,
			changed: classificationEnabled && (!current.ClassificationEnabled ||
				classificationProvider != current.ClassificationProvider ||
				classificationModel != current.ClassificationModel),
		},
	}

	for _, c := range checks {
		if !c.changed {
			continue
		}
		token := lookupVerificationToken(tokens, c.field, c.target, c.provider, c.model)
		if vErr := aiactions.VerifyModelVerificationToken(r, token, actor.ID, c.target, c.provider, c.model, now); vErr != nil {
			errs.Add(c.field, vErr.Error())
		}
	}
	if len(errs) > 0 {
		return web.InvalidErrors(errs)
	}

	after, err := aiactions.SavePlatformAISettings(r, aiactions.SavePlatformAISettingsInput{
		DefaultProvider:        defaultProvider,
		AssistantModel:         assistantModel,
		AssistantFastModel:     assistantFastModel,
		SummaryModel:           summaryModel,
		ClassificationEnabled:  classificationEnabled,
		ClassificationProvider: classificationProvider,
		ClassificationModel:    classificationModel,
	}, userIDPtr(actor))
	if err != nil {
		return web.Fail(err)
	}

	reason := fmt.Sprintf("Updated AI settings to %s (%s / %s / %s).", after.DefaultProvider, after.AssistantModel, after.AssistantFastModel, after.SummaryModel)
	if form.Reason != nil && strings.TrimSpace(*form.Reason) != "" {
		reason = strings.TrimSpace(*form.Reason)
	}

	if _, err := audit.Record(r, audit.Input{
		TeamID:  nil,
		ActorID: userIDPtr(actor),
		Action:  "platform.ai_settings_updated",
		Reason:  &reason,
		Metadata: map[string]any{
			"before": aiConfigAuditSnapshot(current),
			"after":  aiConfigAuditSnapshot(after),
		},
	}); err != nil {
		return web.Fail(err)
	}

	flashToast(r, "success", "AI provider and model settings updated.")
	return web.Back()
}

// AiSettingsReset removes database AI overrides so Farmwell reverts to environment defaults.
func AiSettingsReset(r *web.Request) *web.Response {
	actor := models.CurrentUser(r)
	if actor == nil {
		return web.Abort(http.StatusUnauthorized)
	}

	before := aiactions.ResolveAIConfig(r)
	after, err := aiactions.ResetPlatformAISettings(r)
	if err != nil {
		return web.Fail(err)
	}

	reason := "Reverted platform AI provider and model settings to environment defaults."
	var body struct {
		Reason *string `json:"reason"`
	}
	if r.Request != nil && r.Body != nil {
		if decodeErr := json.NewDecoder(r.Body).Decode(&body); decodeErr == nil && body.Reason != nil {
			if trimmed := strings.TrimSpace(*body.Reason); trimmed != "" {
				reason = truncateRunes(trimmed, maxReasonLength)
			}
		}
	}

	if _, err := audit.Record(r, audit.Input{
		TeamID:  nil,
		ActorID: userIDPtr(actor),
		Action:  "platform.ai_settings_reset",
		Reason:  &reason,
		Metadata: map[string]any{
			"before": aiConfigAuditSnapshot(before),
			"after":  aiConfigAuditSnapshot(after),
		},
	}); err != nil {
		return web.Fail(err)
	}

	flashToast(r, "success", "Reverted AI provider and model settings to environment defaults.")
	return web.Back()
}

func lookupVerificationToken(tokens map[string]string, slotField, target, provider, modelID string) string {
	if len(tokens) == 0 {
		return ""
	}
	pairKey := fmt.Sprintf("%s:%s:%s", target, provider, modelID)
	if tok := strings.TrimSpace(tokens[pairKey]); tok != "" {
		return tok
	}
	return strings.TrimSpace(tokens[slotField])
}

func aiConfigAuditSnapshot(cfg aiactions.EffectiveAIConfig) map[string]any {
	return map[string]any{
		"default_provider":        cfg.DefaultProvider,
		"assistant_model":         cfg.AssistantModel,
		"assistant_fast_model":    cfg.AssistantFastModel,
		"summary_model":           cfg.SummaryModel,
		"classification_enabled":  cfg.ClassificationEnabled,
		"classification_provider": cfg.ClassificationProvider,
		"classification_model":    cfg.ClassificationModel,
		"has_overrides":           cfg.HasOverrides,
	}
}

func sanitizeAIProbeError(err error) string {
	if err == nil {
		return "Provider connectivity test failed."
	}
	msg := err.Error()
	var provErr *ai.ProviderError
	if errors.As(err, &provErr) {
		detail := strings.TrimSpace(provErr.Message)
		if detail == "" {
			detail = provErr.Error()
		}
		if provErr.Status > 0 {
			msg = fmt.Sprintf("HTTP %d: %s", provErr.Status, detail)
		} else {
			msg = detail
		}
	}
	msg = aiSecretBearerPattern.ReplaceAllString(msg, "Bearer [redacted]")
	msg = aiSecretPrefixPattern.ReplaceAllString(msg, "[redacted]")
	msg = aiSecretQueryPattern.ReplaceAllString(msg, "$1=[redacted]")
	msg = strings.TrimSpace(aiWhitespacePattern.ReplaceAllString(msg, " "))
	if msg == "" {
		return "Provider connectivity test failed."
	}
	return truncateRunes(msg, aiProbeErrorMaxRunes)
}

func truncateRunes(s string, maxRunes int) string {
	if maxRunes <= 0 || utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	runes := []rune(s)
	return string(runes[:maxRunes])
}
