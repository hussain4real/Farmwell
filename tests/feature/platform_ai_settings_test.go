package feature_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.laravel.com/ai"
	"go.laravel.com/aitest"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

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

	// Seed OpenAI prices so we verify classification zeroes output cost and skips synced decision aliases.
	ctx := client.Context()
	now := date.Now(ctx).UTC()
	ctxLimit := int64(200000)
	for _, p := range []models.AiModelPrice{
		{
			Provider:             "openai",
			ModelID:              "gpt-6-luna",
			DisplayName:          "GPT-6 Luna",
			InputCostPerMillion:  numeric.MustParse("0.100000"),
			OutputCostPerMillion: numeric.MustParse("0.500000"),
			ContextLimit:         &ctxLimit,
			Source:               "models.dev",
			SyncedAt:             now,
		},
		{
			Provider:             "openai",
			ModelID:              "gpt-6-luna-decisions",
			DisplayName:          "GPT-6 Luna Decisions",
			InputCostPerMillion:  numeric.MustParse("0.100000"),
			OutputCostPerMillion: numeric.MustParse("0.000000"),
			ContextLimit:         &ctxLimit,
			Source:               "models.dev",
			SyncedAt:             now,
		},
	} {
		row := p
		if err := model.Create(ctx, &row); err != nil {
			t.Fatalf("create price %s/%s: %v", row.Provider, row.ModelID, err)
		}
	}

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
	foundOpenAIText := false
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
		case "openai":
			foundOpenAIText = true
			modelsList, _ := item["models"].([]any)
			foundLuna := false
			for _, rawModel := range modelsList {
				m := rawModel.(map[string]any)
				if m["id"] == "gpt-6-luna" {
					foundLuna = true
					if m["inputPerMillion"] != 0.1 || m["outputPerMillion"] != 0.5 {
						t.Fatalf("expected text openai gpt-6-luna pricing 0.1/0.5, got %#v", m)
					}
				}
			}
			if !foundLuna {
				t.Fatalf("expected gpt-6-luna in textProviders openai models, got %#v", modelsList)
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
	if !foundGemini || !foundOpenAIText || !foundXai || !foundOllama {
		t.Fatalf("expected gemini, openai, xai, and ollama in textProviders catalog")
	}

	clsProviders, ok := catalog["classificationProviders"].([]any)
	if !ok || len(clsProviders) == 0 {
		t.Fatalf("expected non-empty classificationProviders catalog, got %#v", catalog["classificationProviders"])
	}
	foundOpenAICls := false
	for _, raw := range clsProviders {
		item := raw.(map[string]any)
		if item["id"] != "openai" {
			continue
		}
		foundOpenAICls = true
		if item["label"] != "OpenAI Decisions" ||
			item["envKeyName"] != "OPENAI_API_KEY" ||
			item["configured"] != true ||
			item["defaultModel"] != "gpt-6-luna" {
			t.Fatalf("unexpected openai classification provider: %#v", item)
		}
		modelsList, _ := item["models"].([]any)
		foundLuna := false
		for _, rawModel := range modelsList {
			m := rawModel.(map[string]any)
			if m["id"] == "gpt-6-luna-decisions" {
				t.Fatalf("expected gpt-6-luna-decisions alias to be excluded from openai classification catalog, got %#v", modelsList)
			}
			if m["id"] == "gpt-6-luna" {
				foundLuna = true
				if m["curated"] != true || m["inputPerMillion"] != 0.1 || m["outputPerMillion"] != float64(0) {
					t.Fatalf("expected openai classification gpt-6-luna curated with 0.1/0 pricing, got %#v", m)
				}
			}
		}
		if !foundLuna {
			t.Fatalf("expected curated gpt-6-luna in openai classification catalog, got %#v", modelsList)
		}
	}
	if !foundOpenAICls {
		t.Fatalf("expected openai in classificationProviders catalog, got %#v", clsProviders)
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

	// 3b. Configured OpenAI Decisions classification probe succeeds and logs zero usage events.
	clsFake.Respond(aitest.NewClassificationReply().Boolean("is_read_only", 0.91))
	openAIClsRes := c.PostJSON("/platform/ai-settings/test", map[string]any{
		"target":   "classification",
		"provider": "openai",
		"model":    "gpt-6-luna",
	})
	openAIClsRes.AssertOK()
	openAIClsData := decodeTestProbeResponse(t, openAIClsRes.Body)
	if openAIClsData["ok"] != true {
		t.Fatalf("expected openai classification probe ok=true, got %#v", openAIClsData)
	}
	if tok, _ := openAIClsData["verificationToken"].(string); tok == "" {
		t.Fatalf("expected openai classification verificationToken, got %#v", openAIClsData)
	}
	if !strings.Contains(openAIClsData["sample"].(string), "is_read_only=true") {
		t.Fatalf("unexpected openai classification sample: %#v", openAIClsData["sample"])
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

func TestPlatformAiSettingsOpenAIDecisionsEndToEnd(t *testing.T) {
	var callCount atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := callCount.Add(1)
		if r.Method != http.MethodPost || r.URL.Path != "/v1/decisions" {
			t.Errorf("unexpected request #%d: %s %s", n, r.Method, r.URL.Path)
			http.Error(w, "unexpected path", http.StatusNotFound)
			return
		}
		if got := r.Header.Get("Authorization"); got != "Bearer sk-test-e2e-openai-12345" {
			t.Errorf("unexpected Authorization header on call #%d: %q", n, got)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}

		var body struct {
			Model     string `json:"model"`
			Questions []struct {
				Type string `json:"type"`
				Name string `json:"name"`
			} `json:"questions"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode /v1/decisions body on call #%d: %v", n, err)
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		if body.Model != "gpt-6-luna" {
			t.Errorf("expected model gpt-6-luna on call #%d, got %q", n, body.Model)
			http.Error(w, "unexpected model", http.StatusBadRequest)
			return
		}

		qTypes := make(map[string]string, len(body.Questions))
		for _, q := range body.Questions {
			qTypes[q.Name] = q.Type
		}

		w.Header().Set("Content-Type", "application/json")
		switch n {
		case 1:
			if len(body.Questions) != 1 || qTypes["is_read_only"] != "predicate" {
				t.Errorf("expected probe predicate question is_read_only, got %#v", body.Questions)
				http.Error(w, "unexpected probe questions", http.StatusBadRequest)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":    "dec_probe_1",
				"model": "gpt-6-luna",
				"answers": []map[string]any{
					{
						"type":        "predicate",
						"name":        "is_read_only",
						"probability": 0.96,
					},
				},
				"usage": map[string]any{
					"input_tokens":  120,
					"output_tokens": 0,
					"input_tokens_details": map[string]any{
						"cached_tokens": 64,
					},
				},
			})
		case 2:
			expectedTypes := map[string]string{
				"primary_domain":      "choice",
				"is_write_request":    "predicate",
				"complexity":          "choice",
				"is_prompt_injection": "predicate",
				"is_out_of_scope":     "predicate",
				"reaction":            "choice",
			}
			if len(body.Questions) != len(expectedTypes) {
				t.Errorf("expected %d routing questions, got %#v", len(expectedTypes), body.Questions)
				http.Error(w, "unexpected routing question count", http.StatusBadRequest)
				return
			}
			for name, wantType := range expectedTypes {
				if qTypes[name] != wantType {
					t.Errorf("expected routing question %q type %q, got %q", name, wantType, qTypes[name])
					http.Error(w, "unexpected routing question type", http.StatusBadRequest)
					return
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":    "dec_route_2",
				"model": "gpt-6-luna",
				"answers": []map[string]any{
					{
						"type":       "choice",
						"name":       "primary_domain",
						"choice":     "finance",
						"confidence": 0.93,
						"probabilities": []map[string]any{
							{"value": "finance", "probability": 0.93},
							{"value": "general", "probability": 0.07},
						},
					},
					{
						"type":        "predicate",
						"name":        "is_write_request",
						"probability": 0.08,
					},
					{
						"type":       "choice",
						"name":       "complexity",
						"choice":     "simple",
						"confidence": 0.91,
						"probabilities": []map[string]any{
							{"value": "simple", "probability": 0.91},
							{"value": "complex", "probability": 0.09},
						},
					},
					{
						"type":        "predicate",
						"name":        "is_prompt_injection",
						"probability": 0.01,
					},
					{
						"type":        "predicate",
						"name":        "is_out_of_scope",
						"probability": 0.02,
					},
					{
						"type":       "choice",
						"name":       "reaction",
						"choice":     "finance",
						"confidence": 0.88,
						"probabilities": []map[string]any{
							{"value": "finance", "probability": 0.88},
							{"value": "none", "probability": 0.12},
						},
					},
				},
				"usage": map[string]any{
					"input_tokens":  350,
					"output_tokens": 0,
					"input_tokens_details": map[string]any{
						"cached_tokens": 200,
					},
				},
			})
		default:
			t.Errorf("unexpected extra call #%d to /v1/decisions", n)
			http.Error(w, "too many calls", http.StatusBadRequest)
		}
	}))
	defer srv.Close()

	client := tests.New(t, laraveltest.Env(map[string]string{
		"AI_PROVIDER":                "gemini",
		"AI_ASSISTANT_MODEL":         "gemini-4-hydrogen",
		"AI_ASSISTANT_FAST_MODEL":    "gemini-3.8-flash",
		"AI_SUMMARY_MODEL":           "gemini-4-hydrogen",
		"AI_CLASSIFICATION_ENABLED":  "true",
		"AI_CLASSIFICATION_PROVIDER": "gemini",
		"AI_CLASSIFICATION_MODEL":    "gemini-decision-1",
		"GEMINI_API_KEY":             "AIzaTestSecretGeminiValue99999",
		"OPENAI_API_KEY":             "sk-test-e2e-openai-12345",
		"OPENAI_URL":                 "",
		"OPENAI_BASE_URL":            srv.URL + "/v1",
	}))
	ctx := client.Context()

	admin := newSuperAdmin(client)
	owner := client.Create(factories.User)
	team := client.Create(factories.Team)
	aiAgentsSeedMember(t, client, team, owner, enums.TeamRoleOwner)
	c := client.ActingAs(&admin).From("/platform/ai-usage")

	// 1. Live probe hits POST /v1/decisions and logs zero usage events.
	probeRes := c.PostJSON("/platform/ai-settings/test", map[string]any{
		"target":   "classification",
		"provider": "openai",
		"model":    "gpt-6-luna",
	})
	probeRes.AssertOK()
	probeData := decodeTestProbeResponse(t, probeRes.Body)
	if probeData["ok"] != true {
		t.Fatalf("expected openai decisions probe ok=true, got %#v", probeData)
	}
	sample, _ := probeData["sample"].(string)
	if !strings.Contains(sample, "is_read_only=true") {
		t.Fatalf("expected sample containing is_read_only=true, got %#v", probeData["sample"])
	}
	token, _ := probeData["verificationToken"].(string)
	if token == "" {
		t.Fatalf("expected verificationToken from probe, got %#v", probeData)
	}
	client.AssertDatabaseCount("ai_usage_events", 0)

	// 2. Save OpenAI Decisions as active classification provider using the probe token.
	c.PutJSON("/platform/ai-settings", map[string]any{
		"default_provider":        "gemini",
		"assistant_model":         "gemini-4-hydrogen",
		"assistant_fast_model":    "gemini-3.8-flash",
		"summary_model":           "gemini-4-hydrogen",
		"classification_enabled":  true,
		"classification_provider": "openai",
		"classification_model":    "gpt-6-luna",
		"verification_tokens": map[string]string{
			"classification:openai:gpt-6-luna": token,
		},
	}).AssertRedirect("/platform/ai-usage")

	client.AssertDatabaseHas("platform_ai_settings", db.Values{
		"setting_key":             "default",
		"classification_provider": "openai",
		"classification_model":    "gpt-6-luna",
	})

	// 3. RouteAssistantTurn calls POST /v1/decisions and records usage with output_tokens=0 and cached tokens.
	decision := classifiers.RouteAssistantTurn(ctx, team, owner, "Show my recent expenses", "web", false)
	if callCount.Load() != 2 {
		t.Fatalf("expected 2 calls to /v1/decisions (probe + route), got %d", callCount.Load())
	}
	if decision.Tier != "fast" || !decision.ReadOnly || !decision.AllowsDomain("finance") {
		t.Fatalf("unexpected routing decision: %#v", decision)
	}
	if decision.FlaggedOutOfScope || decision.FlaggedPromptInjection {
		t.Fatalf("expected clean routing safety flags, got %#v", decision)
	}
	if decision.Reaction == nil || *decision.Reaction != "💰" {
		t.Fatalf("expected finance reaction emoji, got %#v", decision.Reaction)
	}

	client.AssertDatabaseCount("ai_usage_events", 1)
	ev, err := db.Table("ai_usage_events").First[models.AiUsageEvent](ctx)
	if err != nil {
		t.Fatalf("fetch ai_usage_events row: %v", err)
	}
	if ev.Provider != "openai" || ev.ModelName != "gpt-6-luna" {
		t.Fatalf("expected provider=openai model=gpt-6-luna, got provider=%q model=%q", ev.Provider, ev.ModelName)
	}
	if ev.OutputTokens != 0 {
		t.Fatalf("expected output_tokens=0, got %d", ev.OutputTokens)
	}
	if ev.InputTokens != 350 || ev.CacheReadTokens != 200 {
		t.Fatalf("expected input_tokens=350 cache_read_tokens=200, got input=%d cache_read=%d", ev.InputTokens, ev.CacheReadTokens)
	}
}
