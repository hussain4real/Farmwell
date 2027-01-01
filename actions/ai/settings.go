package ai

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"go.laravel.com/ai"
	"go.laravel.com/cache"
	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/services"
)

const (
	platformAISettingsKey      = "default"
	platformAISettingsCacheKey = "platform:ai_settings:default:v1"
	platformAISettingsCacheTTL = 60 * time.Second

	// ModelVerificationTokenTTL defines how long a live connectivity probe proof remains valid.
	ModelVerificationTokenTTL = 15 * time.Minute
)

var modelIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/-]{0,127}$`)

var nonTextModelMarkers = []string{
	"embedding",
	"embed",
	"imagen",
	"veo",
	"-tts",
	"tts-",
	"transcribe",
	"whisper",
	"dall-e",
	"moderation",
	"lyria",
	"nano-banana",
	"decision",
	"aqa",
	"realtime",
	"audio-preview",
	"image-gen",
}

// EffectiveAIConfig holds the active AI provider and model settings after applying
// any platform-level database overrides onto environment defaults.
type EffectiveAIConfig struct {
	DefaultProvider        string     `json:"defaultProvider"`
	AssistantModel         string     `json:"assistantModel"`
	AssistantFastModel     string     `json:"assistantFastModel"`
	SummaryModel           string     `json:"summaryModel"`
	ClassificationEnabled  bool       `json:"classificationEnabled"`
	ClassificationProvider string     `json:"classificationProvider"`
	ClassificationModel    string     `json:"classificationModel"`
	ClassificationTimeout  int        `json:"classificationTimeout"`
	HasOverrides           bool       `json:"hasOverrides"`
	UpdatedAt              *time.Time `json:"updatedAt"`
	UpdatedByName          *string    `json:"updatedByName"`
}

// EnvDefaultAIConfig holds the editable AI configuration values sourced purely from environment variables.
type EnvDefaultAIConfig struct {
	DefaultProvider        string `json:"defaultProvider"`
	AssistantModel         string `json:"assistantModel"`
	AssistantFastModel     string `json:"assistantFastModel"`
	SummaryModel           string `json:"summaryModel"`
	ClassificationEnabled  bool   `json:"classificationEnabled"`
	ClassificationProvider string `json:"classificationProvider"`
	ClassificationModel    string `json:"classificationModel"`
}

// AIModelOption represents a selectable model inside a provider catalog.
type AIModelOption struct {
	ID               string   `json:"id"`
	DisplayName      string   `json:"displayName"`
	InputPerMillion  *float64 `json:"inputPerMillion"`
	OutputPerMillion *float64 `json:"outputPerMillion"`
	ContextLimit     *int64   `json:"contextLimit"`
	Curated          bool     `json:"curated"`
}

// AIProviderOption describes a selectable text or classification provider and its models.
type AIProviderOption struct {
	ID               string          `json:"id"`
	Label            string          `json:"label"`
	EnvKeyName       string          `json:"envKeyName"`
	Configured       bool            `json:"configured"`
	DefaultModel     string          `json:"defaultModel"`
	FastDefaultModel string          `json:"fastDefaultModel"`
	Models           []AIModelOption `json:"models"`
}

// AIProviderCatalog groups selectable text and classification providers for platform admins.
type AIProviderCatalog struct {
	TextProviders           []AIProviderOption `json:"textProviders"`
	ClassificationProviders []AIProviderOption `json:"classificationProviders"`
}

// SavePlatformAISettingsInput holds validated values persisted into platform_ai_settings.
type SavePlatformAISettingsInput struct {
	DefaultProvider        string
	AssistantModel         string
	AssistantFastModel     string
	SummaryModel           string
	ClassificationEnabled  bool
	ClassificationProvider string
	ClassificationModel    string
}

type cachedPlatformAISetting struct {
	Found                  bool       `json:"found"`
	DefaultProvider        *string    `json:"default_provider,omitempty"`
	AssistantModel         *string    `json:"assistant_model,omitempty"`
	AssistantFastModel     *string    `json:"assistant_fast_model,omitempty"`
	SummaryModel           *string    `json:"summary_model,omitempty"`
	ClassificationEnabled  *bool      `json:"classification_enabled,omitempty"`
	ClassificationProvider *string    `json:"classification_provider,omitempty"`
	ClassificationModel    *string    `json:"classification_model,omitempty"`
	UpdatedAt              *time.Time `json:"updated_at,omitempty"`
	UpdatedByName          *string    `json:"updated_by_name,omitempty"`
}

type modelVerificationPayload struct {
	ActorID   int64  `json:"actor_id"`
	Target    string `json:"target"`
	Provider  string `json:"provider"`
	Model     string `json:"model"`
	ExpiresAt int64  `json:"expires_at"`
}

type providerPresetSpec struct {
	id               string
	label            string
	envKeyName       string
	defaultModel     string
	fastDefaultModel string
	curatedModels    []string
}

var textProviderPresets = []providerPresetSpec{
	{
		id:               "gemini",
		label:            "Google Gemini",
		envKeyName:       "GEMINI_API_KEY",
		defaultModel:     "gemini-4-helium",
		fastDefaultModel: "gemini-3.8-flash",
		curatedModels: []string{
			"gemini-4-helium",
			"gemini-4-hydrogen",
			"gemini-4-carbon",
			"gemini-3.8-flash",
			"gemini-3.5-flash-lite",
		},
	},
	{
		id:               "openai",
		label:            "OpenAI",
		envKeyName:       "OPENAI_API_KEY",
		defaultModel:     "gpt-6.2-sol",
		fastDefaultModel: "gpt-6-luna",
		curatedModels: []string{
			"gpt-6.2-sol",
			"gpt-6-luna",
			"gpt-6.3-astra",
			"gpt-4o",
			"gpt-4o-mini",
		},
	},
	{
		id:               "anthropic",
		label:            "Anthropic",
		envKeyName:       "ANTHROPIC_API_KEY",
		defaultModel:     "claude-sonnet-5-5",
		fastDefaultModel: "claude-haiku-5-5",
		curatedModels: []string{
			"claude-sonnet-5-5",
			"claude-haiku-5-5",
			"claude-fable-5-2",
		},
	},
	{
		id:               "xai",
		label:            "xAI (Grok)",
		envKeyName:       "XAI_API_KEY",
		defaultModel:     "grok-4.7",
		fastDefaultModel: "grok-4.20-non-reasoning",
		curatedModels: []string{
			"grok-4.7",
			"grok-4.20-non-reasoning",
		},
	},
	{
		id:               "laravel-cloud",
		label:            "Laravel Cloud Gateway",
		envKeyName:       "LARAVEL_CLOUD_MODEL_GATEWAY_API_KEY",
		defaultModel:     "anthropic/claude-sonnet-5-5",
		fastDefaultModel: "anthropic/claude-haiku-5-5",
		curatedModels: []string{
			"anthropic/claude-sonnet-5-5",
			"anthropic/claude-haiku-5-5",
			"anthropic/claude-fable-5-2",
		},
	},
	{
		id:               "ollama",
		label:            "Ollama",
		envKeyName:       "OLLAMA_URL",
		defaultModel:     "llama3.2",
		fastDefaultModel: "llama3.2",
		curatedModels:    []string{"llama3.2"},
	},
}

var classificationProviderPresets = []providerPresetSpec{
	{
		id:               "gemini",
		label:            "Google Gemini Decisions",
		envKeyName:       "GEMINI_API_KEY",
		defaultModel:     "gemini-decision-2",
		fastDefaultModel: "gemini-decision-2",
		curatedModels: []string{
			"gemini-decision-2",
			"gemini-decision-1",
		},
	},
	{
		id:               "openai",
		label:            "OpenAI Decisions",
		envKeyName:       "OPENAI_API_KEY",
		defaultModel:     "gpt-6-luna",
		fastDefaultModel: "gpt-6-luna",
		curatedModels: []string{
			"gpt-6-luna",
		},
	},
	{
		id:               "laravel-cloud",
		label:            "Laravel Cloud Gateway",
		envKeyName:       "LARAVEL_CLOUD_MODEL_GATEWAY_API_KEY",
		defaultModel:     "cloudflare/clef-2",
		fastDefaultModel: "cloudflare/clef-2",
		curatedModels: []string{
			"cloudflare/clef-2",
		},
	},
	{
		id:               "typesafe",
		label:            "TypeSafe Jev",
		envKeyName:       "TYPESAFE_API_KEY",
		defaultModel:     "jev-1.14",
		fastDefaultModel: "jev-1.14",
		curatedModels: []string{
			"jev-1.14",
		},
	},
}

// IsSupportedTextProvider reports whether provider is a valid text generation provider ID.
func IsSupportedTextProvider(provider string) bool {
	p := strings.ToLower(strings.TrimSpace(provider))
	for _, spec := range textProviderPresets {
		if spec.id == p {
			return true
		}
	}
	return false
}

// IsSupportedClassificationProvider reports whether provider is a valid classification provider ID.
func IsSupportedClassificationProvider(provider string) bool {
	p := strings.ToLower(strings.TrimSpace(provider))
	for _, spec := range classificationProviderPresets {
		if spec.id == p {
			return true
		}
	}
	return false
}

// IsValidModelID reports whether id conforms to allowed provider model identifier syntax.
func IsValidModelID(id string) bool {
	return modelIDPattern.MatchString(strings.TrimSpace(id))
}

// ProviderConfigStatus reports whether provider credentials/endpoint are configured in environment
// without returning any secret value.
func ProviderConfigStatus(ctx context.Context, provider string) (configured bool, envKey string) {
	p := strings.ToLower(strings.TrimSpace(provider))
	reg := ai.From(ctx)
	if reg == nil {
		return false, ""
	}
	cfg := reg.Config()
	switch p {
	case "gemini":
		return strings.TrimSpace(cfg.Gemini.APIKey) != "", "GEMINI_API_KEY"
	case "openai":
		return strings.TrimSpace(cfg.OpenAI.APIKey) != "", "OPENAI_API_KEY"
	case "anthropic":
		return strings.TrimSpace(cfg.Anthropic.APIKey) != "", "ANTHROPIC_API_KEY"
	case "xai":
		return strings.TrimSpace(cfg.XAI.APIKey) != "", "XAI_API_KEY"
	case "laravel-cloud":
		return strings.TrimSpace(cfg.LaravelCloud.APIKey) != "", "LARAVEL_CLOUD_MODEL_GATEWAY_API_KEY"
	case "typesafe":
		return strings.TrimSpace(cfg.TypeSafe.APIKey) != "", "TYPESAFE_API_KEY"
	case "ollama":
		base := strings.TrimRight(strings.TrimSpace(cfg.Ollama.BaseURL), "/")
		return strings.TrimSpace(cfg.Ollama.APIKey) != "" || base != "", "OLLAMA_URL"
	default:
		return false, ""
	}
}

// ResolveEnvAIConfig returns the editable AI settings derived strictly from environment config.
func ResolveEnvAIConfig(ctx context.Context) EnvDefaultAIConfig {
	out := EnvDefaultAIConfig{
		DefaultProvider:        "gemini",
		AssistantModel:         "gemini-4-hydrogen",
		AssistantFastModel:     "gemini-3.8-flash",
		SummaryModel:           "gemini-4-hydrogen",
		ClassificationEnabled:  true,
		ClassificationProvider: "gemini",
		ClassificationModel:    "gemini-decision-1",
	}
	if svc := services.From(ctx); svc != nil {
		c := svc.AIConfig
		out.DefaultProvider = strings.ToLower(cmp.Or(strings.TrimSpace(c.DefaultProvider), out.DefaultProvider))
		out.AssistantModel = cmp.Or(strings.TrimSpace(c.AssistantModel), out.AssistantModel)
		out.AssistantFastModel = cmp.Or(strings.TrimSpace(c.AssistantFastModel), out.AssistantFastModel)
		out.SummaryModel = cmp.Or(strings.TrimSpace(c.SummaryModel), out.SummaryModel)
		out.ClassificationEnabled = c.ClassificationEnabled
		out.ClassificationProvider = strings.ToLower(cmp.Or(strings.TrimSpace(c.ClassificationProvider), out.ClassificationProvider))
		out.ClassificationModel = cmp.Or(strings.TrimSpace(c.ClassificationModel), out.ClassificationModel)
	}
	return out
}

// ResolveAIConfig returns the effective AI configuration by overlaying any cached
// platform_ai_settings row on top of environment defaults.
func ResolveAIConfig(ctx context.Context) EffectiveAIConfig {
	env := ResolveEnvAIConfig(ctx)
	timeout := 10
	if svc := services.From(ctx); svc != nil && svc.AIConfig.ClassificationTimeout > 0 {
		timeout = svc.AIConfig.ClassificationTimeout
	}

	eff := EffectiveAIConfig{
		DefaultProvider:        env.DefaultProvider,
		AssistantModel:         env.AssistantModel,
		AssistantFastModel:     env.AssistantFastModel,
		SummaryModel:           env.SummaryModel,
		ClassificationEnabled:  env.ClassificationEnabled,
		ClassificationProvider: env.ClassificationProvider,
		ClassificationModel:    env.ClassificationModel,
		ClassificationTimeout:  timeout,
	}

	if cached, found, err := cache.Get[cachedPlatformAISetting](ctx, platformAISettingsCacheKey); err == nil && found {
		return applyCachedPlatformAISetting(eff, cached)
	}

	row, err := db.Table("platform_ai_settings").
		WhereEq("setting_key", platformAISettingsKey).
		First[models.PlatformAiSetting](ctx)
	if err != nil {
		if _, notFound := errors.AsType[*db.NotFoundError](err); notFound {
			_ = cache.Put(ctx, platformAISettingsCacheKey, cachedPlatformAISetting{Found: false}, platformAISettingsCacheTTL)
		}
		return eff
	}

	var updatedByName *string
	if row.UpdatedByID != nil && *row.UpdatedByID > 0 {
		if u, uErr := model.Query[models.User]().WhereEq("id", *row.UpdatedByID).First(ctx); uErr == nil {
			name := strings.TrimSpace(u.Name)
			if name != "" {
				updatedByName = &name
			}
		}
	}
	updatedAt := row.UpdatedAt.UTC()
	cached := cachedPlatformAISetting{
		Found:                  true,
		DefaultProvider:        row.DefaultProvider,
		AssistantModel:         row.AssistantModel,
		AssistantFastModel:     row.AssistantFastModel,
		SummaryModel:           row.SummaryModel,
		ClassificationEnabled:  row.ClassificationEnabled,
		ClassificationProvider: row.ClassificationProvider,
		ClassificationModel:    row.ClassificationModel,
		UpdatedAt:              &updatedAt,
		UpdatedByName:          updatedByName,
	}
	_ = cache.Put(ctx, platformAISettingsCacheKey, cached, platformAISettingsCacheTTL)

	return applyCachedPlatformAISetting(eff, cached)
}

func applyCachedPlatformAISetting(eff EffectiveAIConfig, cached cachedPlatformAISetting) EffectiveAIConfig {
	if !cached.Found {
		return eff
	}
	eff.HasOverrides = true
	eff.UpdatedAt = cached.UpdatedAt
	eff.UpdatedByName = cached.UpdatedByName
	if cached.DefaultProvider != nil && strings.TrimSpace(*cached.DefaultProvider) != "" {
		eff.DefaultProvider = strings.ToLower(strings.TrimSpace(*cached.DefaultProvider))
	}
	if cached.AssistantModel != nil && strings.TrimSpace(*cached.AssistantModel) != "" {
		eff.AssistantModel = strings.TrimSpace(*cached.AssistantModel)
	}
	if cached.AssistantFastModel != nil && strings.TrimSpace(*cached.AssistantFastModel) != "" {
		eff.AssistantFastModel = strings.TrimSpace(*cached.AssistantFastModel)
	}
	if cached.SummaryModel != nil && strings.TrimSpace(*cached.SummaryModel) != "" {
		eff.SummaryModel = strings.TrimSpace(*cached.SummaryModel)
	}
	if cached.ClassificationEnabled != nil {
		eff.ClassificationEnabled = *cached.ClassificationEnabled
	}
	if cached.ClassificationProvider != nil && strings.TrimSpace(*cached.ClassificationProvider) != "" {
		eff.ClassificationProvider = strings.ToLower(strings.TrimSpace(*cached.ClassificationProvider))
	}
	if cached.ClassificationModel != nil && strings.TrimSpace(*cached.ClassificationModel) != "" {
		eff.ClassificationModel = strings.TrimSpace(*cached.ClassificationModel)
	}
	return eff
}

// SavePlatformAISettings upserts the platform-wide AI override row and invalidates cache.
func SavePlatformAISettings(ctx context.Context, input SavePlatformAISettingsInput, actorID *int64) (EffectiveAIConfig, error) {
	now := date.Now(ctx).UTC()
	var updatedBy any
	if actorID != nil && *actorID > 0 {
		updatedBy = *actorID
	}

	values := db.Values{
		"setting_key":             platformAISettingsKey,
		"default_provider":        strings.ToLower(strings.TrimSpace(input.DefaultProvider)),
		"assistant_model":         strings.TrimSpace(input.AssistantModel),
		"assistant_fast_model":    strings.TrimSpace(input.AssistantFastModel),
		"summary_model":           strings.TrimSpace(input.SummaryModel),
		"classification_enabled":  input.ClassificationEnabled,
		"classification_provider": strings.ToLower(strings.TrimSpace(input.ClassificationProvider)),
		"classification_model":    strings.TrimSpace(input.ClassificationModel),
		"updated_by_id":           updatedBy,
		"created_at":              now,
		"updated_at":              now,
	}
	updateCols := []string{
		"default_provider",
		"assistant_model",
		"assistant_fast_model",
		"summary_model",
		"classification_enabled",
		"classification_provider",
		"classification_model",
		"updated_by_id",
		"updated_at",
	}
	if _, err := db.Table("platform_ai_settings").Upsert(ctx, []db.Values{values}, []string{"setting_key"}, updateCols); err != nil {
		return EffectiveAIConfig{}, err
	}
	_ = cache.Forget(ctx, platformAISettingsCacheKey)
	return ResolveAIConfig(ctx), nil
}

// ResetPlatformAISettings deletes platform overrides so the application reverts to environment defaults.
func ResetPlatformAISettings(ctx context.Context) (EffectiveAIConfig, error) {
	if _, err := db.Table("platform_ai_settings").WhereEq("setting_key", platformAISettingsKey).Delete(ctx); err != nil {
		return EffectiveAIConfig{}, err
	}
	_ = cache.Forget(ctx, platformAISettingsCacheKey)
	return ResolveAIConfig(ctx), nil
}

// BuildProviderCatalog builds the text and classification provider/model catalog enriched with models.dev pricing.
func BuildProviderCatalog(
	ctx context.Context,
	effective EffectiveAIConfig,
	envDefaults EnvDefaultAIConfig,
	prices []models.AiModelPrice,
) AIProviderCatalog {
	pricesByProvider := make(map[string]map[string]models.AiModelPrice)
	for _, p := range prices {
		prov := NormalizeProvider(p.Provider)
		if pricesByProvider[prov] == nil {
			pricesByProvider[prov] = make(map[string]models.AiModelPrice)
		}
		pricesByProvider[prov][p.ModelID] = p
	}

	ollamaDefault := "llama3.2"
	if reg := ai.From(ctx); reg != nil {
		if m := strings.TrimSpace(reg.Config().Ollama.DefaultModel); m != "" {
			ollamaDefault = m
		}
	}

	textOpts := make([]AIProviderOption, 0, len(textProviderPresets))
	for _, spec := range textProviderPresets {
		s := spec
		if s.id == "ollama" {
			s.defaultModel = ollamaDefault
			s.fastDefaultModel = ollamaDefault
			s.curatedModels = []string{ollamaDefault}
		}
		configured, envKey := ProviderConfigStatus(ctx, s.id)
		extra := collectActiveModelsForProvider(s.id, effective, envDefaults, false)
		modelOpts := buildModelOptions(s, pricesByProvider[s.id], extra, false)
		textOpts = append(textOpts, AIProviderOption{
			ID:               s.id,
			Label:            s.label,
			EnvKeyName:       envKey,
			Configured:       configured,
			DefaultModel:     s.defaultModel,
			FastDefaultModel: s.fastDefaultModel,
			Models:           modelOpts,
		})
	}

	clsOpts := make([]AIProviderOption, 0, len(classificationProviderPresets))
	for _, spec := range classificationProviderPresets {
		configured, envKey := ProviderConfigStatus(ctx, spec.id)
		extra := collectActiveModelsForProvider(spec.id, effective, envDefaults, true)
		modelOpts := buildModelOptions(spec, pricesByProvider[spec.id], extra, true)
		clsOpts = append(clsOpts, AIProviderOption{
			ID:               spec.id,
			Label:            spec.label,
			EnvKeyName:       envKey,
			Configured:       configured,
			DefaultModel:     spec.defaultModel,
			FastDefaultModel: spec.fastDefaultModel,
			Models:           modelOpts,
		})
	}

	return AIProviderCatalog{
		TextProviders:           textOpts,
		ClassificationProviders: clsOpts,
	}
}

func collectActiveModelsForProvider(provider string, eff EffectiveAIConfig, env EnvDefaultAIConfig, classification bool) []string {
	var out []string
	if classification {
		if eff.ClassificationProvider == provider && eff.ClassificationModel != "" {
			out = append(out, eff.ClassificationModel)
		}
		if env.ClassificationProvider == provider && env.ClassificationModel != "" {
			out = append(out, env.ClassificationModel)
		}
		return out
	}
	if eff.DefaultProvider == provider {
		for _, m := range []string{eff.AssistantModel, eff.AssistantFastModel, eff.SummaryModel} {
			if m != "" {
				out = append(out, m)
			}
		}
	}
	if env.DefaultProvider == provider {
		for _, m := range []string{env.AssistantModel, env.AssistantFastModel, env.SummaryModel} {
			if m != "" {
				out = append(out, m)
			}
		}
	}
	return out
}

func buildModelOptions(
	spec providerPresetSpec,
	providerPrices map[string]models.AiModelPrice,
	extraIDs []string,
	classification bool,
) []AIModelOption {
	seen := make(map[string]bool)
	out := make([]AIModelOption, 0, len(spec.curatedModels)+len(extraIDs))

	addOption := func(id, displayName string, price *models.AiModelPrice, curated bool) {
		cleanID := strings.TrimSpace(id)
		if cleanID == "" || seen[cleanID] {
			return
		}
		seen[cleanID] = true
		opt := AIModelOption{
			ID:          cleanID,
			DisplayName: cmp.Or(strings.TrimSpace(displayName), cleanID),
			Curated:     curated,
		}
		if price != nil {
			inRate := price.InputCostPerMillion.Float64()
			outRate := price.OutputCostPerMillion.Float64()
			if classification && spec.id == "openai" {
				// OpenAI Decisions bills $0/1M output tokens even though gpt-6-luna chat generation bills output tokens.
				outRate = 0.0
			}
			opt.InputPerMillion = &inRate
			opt.OutputPerMillion = &outRate
			opt.ContextLimit = price.ContextLimit
		}
		out = append(out, opt)
	}

	lookupPrice := func(id string) *models.AiModelPrice {
		if providerPrices == nil {
			return nil
		}
		if p, ok := providerPrices[id]; ok {
			return &p
		}
		return nil
	}

	for _, id := range spec.curatedModels {
		var name string
		p := lookupPrice(id)
		if p != nil {
			name = p.DisplayName
		}
		addOption(id, name, p, true)
	}

	for _, id := range extraIDs {
		var name string
		p := lookupPrice(id)
		if p != nil {
			name = p.DisplayName
		}
		addOption(id, name, p, false)
	}

	if providerPrices != nil {
		var synced []models.AiModelPrice
		for _, p := range providerPrices {
			if seen[p.ModelID] {
				continue
			}
			low := strings.ToLower(p.ModelID)
			if classification {
				if spec.id == "openai" && strings.Contains(low, "decision") {
					continue
				}
				if !strings.Contains(low, "decision") && !strings.Contains(low, "clef") && !strings.Contains(low, "jev") {
					continue
				}
			} else if isNonTextModel(low) {
				continue
			}
			synced = append(synced, p)
		}
		sort.Slice(synced, func(i, j int) bool {
			return synced[i].ModelID < synced[j].ModelID
		})
		for i := range synced {
			p := synced[i]
			addOption(p.ModelID, p.DisplayName, &p, false)
		}
	}

	return out
}

func isNonTextModel(lowerID string) bool {
	for _, marker := range nonTextModelMarkers {
		if strings.Contains(lowerID, marker) {
			return true
		}
	}
	return false
}

// SealModelVerificationToken encrypts a short-lived proof that actorID successfully probed (target, provider, model).
func SealModelVerificationToken(ctx context.Context, actorID int64, target, provider, modelID string, now time.Time) (string, error) {
	if actorID <= 0 {
		return "", errors.New("valid actor ID is required to seal verification token")
	}
	payload := modelVerificationPayload{
		ActorID:   actorID,
		Target:    strings.ToLower(strings.TrimSpace(target)),
		Provider:  strings.ToLower(strings.TrimSpace(provider)),
		Model:     strings.TrimSpace(modelID),
		ExpiresAt: now.UTC().Add(ModelVerificationTokenTTL).Unix(),
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	return crypt.EncryptString(ctx, string(raw))
}

// VerifyModelVerificationToken validates that token was issued to actorID for the exact (target, provider, model) within TTL.
func VerifyModelVerificationToken(ctx context.Context, token string, actorID int64, target, provider, modelID string, now time.Time) error {
	clean := strings.TrimSpace(token)
	if clean == "" {
		return errors.New("verification token is required")
	}
	plain, err := crypt.DecryptString(ctx, clean)
	if err != nil {
		return errors.New("invalid verification token")
	}
	var payload modelVerificationPayload
	if err := json.Unmarshal([]byte(plain), &payload); err != nil {
		return errors.New("invalid verification token payload")
	}
	if payload.ActorID != actorID {
		return errors.New("verification token does not match the current administrator")
	}
	if payload.Target != strings.ToLower(strings.TrimSpace(target)) ||
		payload.Provider != strings.ToLower(strings.TrimSpace(provider)) ||
		payload.Model != strings.TrimSpace(modelID) {
		return errors.New("verification token does not match the selected provider and model")
	}
	if now.UTC().Unix() > payload.ExpiresAt {
		return fmt.Errorf("verification token expired; please test %s again", strings.TrimSpace(modelID))
	}
	return nil
}
