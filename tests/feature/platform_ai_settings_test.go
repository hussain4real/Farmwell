package feature_test

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"go.laravel.com/ai"
	"go.laravel.com/aitest"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	aiactions "app/actions/ai"
	"app/classifiers"
	"app/database/factories"
	"app/enums"
	"app/handlers/assistant"
	"app/jobs"
	"app/models"
	"app/tests"
)

func aiSettingsBaseEnv() laraveltest.Option {
	return laraveltest.Env(map[string]string{
		"AI_PROVIDER":                "gemini",
		"AI_ASSISTANT_MODEL":         "gemini-4-hydrogen",
		"AI_ASSISTANT_FAST_MODEL":    "gemini-3.8-flash",
		"AI_SUMMARY_MODEL":           "gemini-4-hydrogen",
		"AI_CLASSIFICATION_ENABLED":  "true",
		"AI_CLASSIFICATION_PROVIDER": "gemini",
		"AI_CLASSIFICATION_MODEL":    "gemini-decision-1",
		"GEMINI_API_KEY":             "AIzaTestSecretGeminiValue99999",
		"OPENAI_API_KEY":             "sk-test-secret-openai-999999",
		"ANTHROPIC_API_KEY":          "",
		"XAI_API_KEY":                "",
	})
}

func decodeTestProbeResponse(t *testing.T, body string) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		t.Fatalf("decode probe json: %v\nbody=%s", err, body)
	}
	return out
}

func TestPlatformAiSettingsAuthorizationAndNoSecretLeakage(t *testing.T) {
	client := tests.New(t, aiSettingsBaseEnv())
	regular := client.Create(factories.User)
	admin := newSuperAdmin(client)

	// Guest redirected to login / unauthorized.
	client.PostJSON("/platform/ai-settings/test", map[string]any{
		"target":   "text",
		"provider": "gemini",
		"model":    "gemini-4-helium",
	}).AssertStatus(http.StatusUnauthorized)

	// Regular user forbidden across all endpoints.
	reg := client.ActingAs(&regular)
	reg.PostJSON("/platform/ai-settings/test", map[string]any{
		"target":   "text",
		"provider": "gemini",
		"model":    "gemini-4-helium",
	}).AssertStatus(http.StatusForbidden)
	reg.PutJSON("/platform/ai-settings", map[string]any{
		"default_provider":     "gemini",
		"assistant_model":      "gemini-4-helium",
		"assistant_fast_model": "gemini-3.8-flash",
		"summary_model":        "gemini-4-helium",
	}).AssertStatus(http.StatusForbidden)
	reg.Delete("/platform/ai-settings").AssertStatus(http.StatusForbidden)

	// Super-admin page prop includes catalog metadata but NEVER leaks API keys.
	res := platformInertiaGet(t, client.ActingAs(&admin), "/platform/ai-usage")
	res.AssertOK()
	if strings.Contains(res.Body, "AIzaTestSecretGeminiValue99999") || strings.Contains(res.Body, "sk-test-secret-openai-999999") {
		t.Fatalf("API key leaked in /platform/ai-usage response body")
	}

	env := assertInertiaComponent(t, res, "platform/AiUsage")
	aiSettings, ok := env.Props["aiSettings"].(map[string]any)
	if !ok {
		t.Fatalf("expected aiSettings prop map, got %T", env.Props["aiSettings"])
	}
	catalog, ok := aiSettings["catalog"].(map[string]any)
	if !ok {
		t.Fatalf("expected aiSettings.catalog map, got %T", aiSettings["catalog"])
	}
	textProviders, ok := catalog["textProviders"].([]any)
	if !ok || len(textProviders) == 0 {
		t.Fatalf("expected non-empty textProviders catalog, got %#v", catalog["textProviders"])
	}

	foundGemini := false
	foundXai := false
	foundOllama := false
	for _, raw := range textProviders {
		item := raw.(map[string]any)
		switch item["id"] {
		case "gemini":
			foundGemini = true
			if item["configured"] != true || item["envKeyName"] != "GEMINI_API_KEY" {
				t.Fatalf("unexpected gemini status: %#v", item)
			}
		case "xai":
			foundXai = true
			if item["configured"] != false || item["envKeyName"] != "XAI_API_KEY" {
				t.Fatalf("unexpected xai status: %#v", item)
			}
		case "ollama":
			foundOllama = true
			if item["configured"] != true || item["envKeyName"] != "OLLAMA_URL" {
				t.Fatalf("expected default localhost ollama to be probeable, got %#v", item)
			}
		}
	}
	if !foundGemini || !foundXai || !foundOllama {
		t.Fatalf("expected gemini, xai, and ollama in textProviders catalog")
	}
}

func TestPlatformAiSettingsTestProbeContractsAndZeroUsageEvents(t *testing.T) {
	client := tests.New(t, aiSettingsBaseEnv())
	admin := newSuperAdmin(client)
	c := client.ActingAs(&admin)

	aiFake := aitest.New(client).PreventStrayPrompts()
	clsFake := aitest.FakeClassification(client).PreventStray()

	// 1. Unconfigured provider returns ok: false with env key name and never calls AI.
	unconfRes := c.PostJSON("/platform/ai-settings/test", map[string]any{
		"target":   "text",
		"provider": "xai",
		"model":    "grok-4.7",
	})
	unconfRes.AssertOK()
	unconf := decodeTestProbeResponse(t, unconfRes.Body)
	if unconf["ok"] != false || !strings.Contains(unconf["error"].(string), "XAI_API_KEY") {
		t.Fatalf("expected unconfigured xai error mentioning XAI_API_KEY, got %#v", unconf)
	}
	aiFake.AssertNothingPrompted()

	// 2. Configured text probe succeeds, returns verificationToken, and logs zero usage events.
	aiFake.Respond(aitest.Text("OK"))
	textRes := c.PostJSON("/platform/ai-settings/test", map[string]any{
		"target":   "text",
		"provider": "openai",
		"model":    "gpt-6.2-sol",
	})
	textRes.AssertOK()
	textData := decodeTestProbeResponse(t, textRes.Body)
	if textData["ok"] != true {
		t.Fatalf("expected text probe ok=true, got %#v", textData)
	}
	if tok, _ := textData["verificationToken"].(string); tok == "" {
		t.Fatalf("expected verificationToken, got %#v", textData)
	}
	if exp, _ := textData["verificationExpiresAt"].(string); exp == "" {
		t.Fatalf("expected verificationExpiresAt, got %#v", textData)
	}
	if ttl, _ := textData["verificationTtlSeconds"].(float64); ttl <= 0 {
		t.Fatalf("expected positive verificationTtlSeconds, got %#v", textData)
	}
	if textData["sample"] != "OK" {
		t.Fatalf("expected sample OK, got %#v", textData["sample"])
	}

	// 3. Configured classification probe succeeds with plain boolean and logs zero usage events.
	clsFake.Respond(aitest.NewClassificationReply().Boolean("is_read_only", 0.94))
	clsRes := c.PostJSON("/platform/ai-settings/test", map[string]any{
		"target":   "classification",
		"provider": "gemini",
		"model":    "gemini-decision-2",
	})
	clsRes.AssertOK()
	clsData := decodeTestProbeResponse(t, clsRes.Body)
	if clsData["ok"] != true {
		t.Fatalf("expected classification probe ok=true, got %#v", clsData)
	}
	if tok, _ := clsData["verificationToken"].(string); tok == "" {
		t.Fatalf("expected classification verificationToken, got %#v", clsData)
	}
	if !strings.Contains(clsData["sample"].(string), "is_read_only=true") {
		t.Fatalf("unexpected classification sample: %#v", clsData["sample"])
	}

	// 4. Provider error is sanitized (redacting bearer/key patterns) and logs zero usage events.
	aiFake.RespondFunc(func(req aitest.RecordedRequest) (aitest.Reply, error) {
		return aitest.Reply{}, &ai.ProviderError{
			Status:  http.StatusUnauthorized,
			Message: "invalid key sk-test-secret-openai-999999 with Bearer topsecretvalue123",
		}
	})
	failRes := c.PostJSON("/platform/ai-settings/test", map[string]any{
		"target":   "text",
		"provider": "openai",
		"model":    "gpt-6-luna",
	})
	failRes.AssertOK()
	failData := decodeTestProbeResponse(t, failRes.Body)
	if failData["ok"] != false {
		t.Fatalf("expected ok=false on provider error, got %#v", failData)
	}
	errStr, _ := failData["error"].(string)
	if strings.Contains(errStr, "sk-test-secret-openai-999999") || strings.Contains(errStr, "topsecretvalue123") {
		t.Fatalf("expected secrets to be redacted from probe error, got %q", errStr)
	}
	if !strings.Contains(errStr, "HTTP 401") {
		t.Fatalf("expected HTTP 401 in sanitized probe error, got %q", errStr)
	}

	// 5. Empty text response returns ok: false without issuing a token.
	aiFake.Respond(aitest.Text("   "))
	emptyRes := c.PostJSON("/platform/ai-settings/test", map[string]any{
		"target":   "text",
		"provider": "gemini",
		"model":    "gemini-4-helium",
	})
	emptyRes.AssertOK()
	emptyData := decodeTestProbeResponse(t, emptyRes.Body)
	if emptyData["ok"] != false || emptyData["verificationToken"] != nil {
		t.Fatalf("expected empty response failure with no token, got %#v", emptyData)
	}

	// Zero usage rows written across all test probes.
	client.AssertDatabaseCount("ai_usage_events", 0)
}

func TestPlatformAiSettingsUpdateRequiresValidTokensAndAppliesAtRuntimeAndResets(t *testing.T) {
	client := tests.New(t, aiSettingsBaseEnv(), laraveltest.FakeDisk("farmwell_private"))
	ctx := client.Context()

	adminA := newSuperAdmin(client)
	adminB := newSuperAdmin(client)
	owner := client.Create(factories.User)
	investor := client.Create(factories.User)
	team := client.Create(factories.Team)
	aiAgentsSeedMember(t, client, team, owner, enums.TeamRoleOwner)
	farm := client.Create(factories.Farm.For(team))
	cycle := client.Create(factories.ProductionCycle.For(team).For(farm))
	_ = client.Create(factories.ExpenseCategory.For(team))

	agreement := client.Create(factories.InvestorAgreement.For(team).For(farm).For(investor, "investor").For(owner, "created_by"), func(m *models.InvestorAgreement) {
		m.ProductionCycleID = &cycle.ID
		m.Status = "active"
	})
	_ = client.Create(factories.FarmActivity.For(team).For(farm).For(cycle).For(owner, "recorded_by"), func(m *models.FarmActivity) {
		m.ActivityDate = date.Today(ctx)
		m.InvestorSafeSummary = new("Planted 5 hectares of maize cleanly.")
	})
	summary := client.Create(factories.AiSummary.For(team).For(owner, "requested_by"), func(m *models.AiSummary) {
		m.InvestorAgreementID = &agreement.ID
		m.Type = "investor_progress"
		m.Status = "queued"
	})

	aiFake := aitest.New(client).PreventStrayPrompts()
	clsFake := aitest.FakeClassification(client).PreventStray()

	cA := client.ActingAs(&adminA).From("/platform/ai-usage")
	cB := client.ActingAs(&adminB).From("/platform/ai-usage")

	// Missing token -> 422.
	cA.WithHeader("Accept", "application/json").PutJSON("/platform/ai-settings", map[string]any{
		"default_provider":        "openai",
		"assistant_model":         "gpt-6.2-sol",
		"assistant_fast_model":    "gpt-6-luna",
		"summary_model":           "gpt-6.2-sol",
		"classification_enabled":  true,
		"classification_provider": "gemini",
		"classification_model":    "gemini-decision-2",
		"verification_tokens":     map[string]string{},
	}).AssertStatus(http.StatusUnprocessableEntity)

	// Unconfigured provider -> 422 even if tokens present.
	cA.WithHeader("Accept", "application/json").PutJSON("/platform/ai-settings", map[string]any{
		"default_provider":        "xai",
		"assistant_model":         "grok-4.7",
		"assistant_fast_model":    "grok-4.20-non-reasoning",
		"summary_model":           "grok-4.7",
		"classification_enabled":  false,
		"classification_provider": "gemini",
		"classification_model":    "gemini-decision-1",
	}).AssertStatus(http.StatusUnprocessableEntity)

	// Mint valid tokens for adminA.
	aiFake.Respond(aitest.Text("OK"), aitest.Text("OK"))
	clsFake.Respond(aitest.NewClassificationReply().Boolean("is_read_only", 0.91))

	tokSol := decodeTestProbeResponse(t, cA.PostJSON("/platform/ai-settings/test", map[string]any{
		"target": "text", "provider": "openai", "model": "gpt-6.2-sol",
	}).Body)["verificationToken"].(string)

	tokLuna := decodeTestProbeResponse(t, cA.PostJSON("/platform/ai-settings/test", map[string]any{
		"target": "text", "provider": "openai", "model": "gpt-6-luna",
	}).Body)["verificationToken"].(string)

	tokCls := decodeTestProbeResponse(t, cA.PostJSON("/platform/ai-settings/test", map[string]any{
		"target": "classification", "provider": "gemini", "model": "gemini-decision-2",
	}).Body)["verificationToken"].(string)

	// Tampered token -> 422.
	cA.WithHeader("Accept", "application/json").PutJSON("/platform/ai-settings", map[string]any{
		"default_provider":        "openai",
		"assistant_model":         "gpt-6.2-sol",
		"assistant_fast_model":    "gpt-6-luna",
		"summary_model":           "gpt-6.2-sol",
		"classification_enabled":  true,
		"classification_provider": "gemini",
		"classification_model":    "gemini-decision-2",
		"verification_tokens": map[string]string{
			"text:openai:gpt-6.2-sol":                 tokSol + "x",
			"text:openai:gpt-6-luna":                  tokLuna,
			"classification:gemini:gemini-decision-2": tokCls,
		},
	}).AssertStatus(http.StatusUnprocessableEntity)

	// Mismatched model token -> 422.
	cA.WithHeader("Accept", "application/json").PutJSON("/platform/ai-settings", map[string]any{
		"default_provider":        "openai",
		"assistant_model":         "gpt-6.2-sol",
		"assistant_fast_model":    "gpt-6-luna",
		"summary_model":           "gpt-6.2-sol",
		"classification_enabled":  true,
		"classification_provider": "gemini",
		"classification_model":    "gemini-decision-2",
		"verification_tokens": map[string]string{
			"text:openai:gpt-6.2-sol":                 tokLuna,
			"text:openai:gpt-6-luna":                  tokLuna,
			"classification:gemini:gemini-decision-2": tokCls,
		},
	}).AssertStatus(http.StatusUnprocessableEntity)

	// Cross-admin token -> 422.
	cB.WithHeader("Accept", "application/json").PutJSON("/platform/ai-settings", map[string]any{
		"default_provider":        "openai",
		"assistant_model":         "gpt-6.2-sol",
		"assistant_fast_model":    "gpt-6-luna",
		"summary_model":           "gpt-6.2-sol",
		"classification_enabled":  true,
		"classification_provider": "gemini",
		"classification_model":    "gemini-decision-2",
		"verification_tokens": map[string]string{
			"text:openai:gpt-6.2-sol":                 tokSol,
			"text:openai:gpt-6-luna":                  tokLuna,
			"classification:gemini:gemini-decision-2": tokCls,
		},
	}).AssertStatus(http.StatusUnprocessableEntity)

	// Expired token -> 422.
	expiredToken, err := aiactions.SealModelVerificationToken(ctx, adminA.ID, "text", "openai", "gpt-6.2-sol", date.Now(ctx).Add(-20*time.Minute))
	if err != nil {
		t.Fatalf("seal expired token: %v", err)
	}
	cA.WithHeader("Accept", "application/json").PutJSON("/platform/ai-settings", map[string]any{
		"default_provider":        "openai",
		"assistant_model":         "gpt-6.2-sol",
		"assistant_fast_model":    "gpt-6-luna",
		"summary_model":           "gpt-6.2-sol",
		"classification_enabled":  true,
		"classification_provider": "gemini",
		"classification_model":    "gemini-decision-2",
		"verification_tokens": map[string]string{
			"text:openai:gpt-6.2-sol":                 expiredToken,
			"text:openai:gpt-6-luna":                  tokLuna,
			"classification:gemini:gemini-decision-2": tokCls,
		},
	}).AssertStatus(http.StatusUnprocessableEntity)

	// Valid save (sharing tokSol across assistant_model and summary_model) succeeds and audits.
	cA.PutJSON("/platform/ai-settings", map[string]any{
		"default_provider":        "openai",
		"assistant_model":         "gpt-6.2-sol",
		"assistant_fast_model":    "gpt-6-luna",
		"summary_model":           "gpt-6.2-sol",
		"classification_enabled":  true,
		"classification_provider": "gemini",
		"classification_model":    "gemini-decision-2",
		"verification_tokens": map[string]string{
			"text:openai:gpt-6.2-sol":                 tokSol,
			"text:openai:gpt-6-luna":                  tokLuna,
			"classification:gemini:gemini-decision-2": tokCls,
		},
		"reason": "Switch production traffic to OpenAI GPT-6.2",
	}).AssertRedirect("/platform/ai-usage")

	client.AssertDatabaseHas("platform_ai_settings", db.Values{
		"setting_key":          "default",
		"default_provider":     "openai",
		"assistant_model":      "gpt-6.2-sol",
		"assistant_fast_model": "gpt-6-luna",
		"summary_model":        "gpt-6.2-sol",
		"classification_model": "gemini-decision-2",
	})
	client.AssertDatabaseHas("audit_events", db.Values{
		"action":   "platform.ai_settings_updated",
		"actor_id": adminA.ID,
	})

	// Runtime effect: ResolveAIConfig, assistant helpers, RouteAssistantTurn, and GenerateAiSummary use overrides.
	eff := aiactions.ResolveAIConfig(ctx)
	if !eff.HasOverrides || eff.DefaultProvider != "openai" || eff.AssistantModel != "gpt-6.2-sol" || eff.ClassificationModel != "gemini-decision-2" {
		t.Fatalf("unexpected effective config: %#v", eff)
	}
	if !reflect.DeepEqual(assistant.AssistantProvider(ctx), ai.Provider("openai")) {
		t.Fatalf("expected AssistantProvider=openai, got %#v", assistant.AssistantProvider(ctx))
	}
	if assistant.AssistantModel(ctx) != ai.ModelID("gpt-6.2-sol") {
		t.Fatalf("expected AssistantModel=gpt-6.2-sol, got %#v", assistant.AssistantModel(ctx))
	}

	var seenClsModel string
	clsFake.RespondFunc(func(rec aitest.RecordedClassification) (any, error) {
		seenClsModel = rec.Model
		return aitest.NewClassificationReply().
			Choice("primary_domain", "finance", 0.92).
			Boolean("is_write_request", 0.10).
			Choice("complexity", "simple", 0.91).
			Boolean("is_prompt_injection", 0.01).
			Boolean("is_out_of_scope", 0.01).
			Choice("reaction", "none", 0.90), nil
	})
	decision := classifiers.RouteAssistantTurn(ctx, team, owner, "Show my recent expenses", "web", false)
	if seenClsModel != "gemini-decision-2" {
		t.Fatalf("expected classifier to use overridden gemini-decision-2, got %q", seenClsModel)
	}
	if decision.Model == nil || *decision.Model != "gpt-6-luna" {
		t.Fatalf("expected fast routing decision model=gpt-6-luna, got %#v", decision.Model)
	}

	var seenSummaryProvider, seenSummaryModel string
	aiFake.RespondFunc(func(req aitest.RecordedRequest) (aitest.Reply, error) {
		seenSummaryProvider = req.Provider
		seenSummaryModel = string(req.Request.Model)
		return aitest.Text("Summary generated via overridden OpenAI model."), nil
	})
	clsFake.Respond(aitest.NewClassificationReply().
		Boolean("contains_financial_promises", 0.05).
		Boolean("claims_approval_or_publication", 0.04).
		Boolean("contains_ungrounded_numbers", 0.10).
		Boolean("leaks_internal_notes", 0.02))
	client.Attempt(jobs.GenerateAiSummary{SummaryID: summary.ID}).AssertSucceeded()
	if seenSummaryProvider != "openai" || seenSummaryModel != "gpt-6.2-sol" {
		t.Fatalf("expected summary job to use openai/gpt-6.2-sol, got %s/%s", seenSummaryProvider, seenSummaryModel)
	}

	// Disabling classification does NOT require a classification token.
	cA.PutJSON("/platform/ai-settings", map[string]any{
		"default_provider":        "openai",
		"assistant_model":         "gpt-6.2-sol",
		"assistant_fast_model":    "gpt-6-luna",
		"summary_model":           "gpt-6.2-sol",
		"classification_enabled":  false,
		"classification_provider": "gemini",
		"classification_model":    "gemini-decision-2",
	}).AssertRedirect("/platform/ai-usage")
	if aiactions.ResolveAIConfig(ctx).ClassificationEnabled {
		t.Fatalf("expected classification_enabled=false after update")
	}

	// DELETE resets to .env defaults and audits.
	cA.Delete("/platform/ai-settings").AssertRedirect("/platform/ai-usage")
	client.AssertDatabaseCount("platform_ai_settings", 0)
	client.AssertDatabaseHas("audit_events", db.Values{
		"action":   "platform.ai_settings_reset",
		"actor_id": adminA.ID,
	})
	afterReset := aiactions.ResolveAIConfig(ctx)
	if afterReset.HasOverrides || afterReset.DefaultProvider != "gemini" || afterReset.AssistantModel != "gemini-4-hydrogen" || !afterReset.ClassificationEnabled {
		t.Fatalf("expected revert to env defaults after reset, got %#v", afterReset)
	}
}
