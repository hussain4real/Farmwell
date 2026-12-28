package feature_test

import (
	"crypto/hmac"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"go.laravel.com/ai"
	"go.laravel.com/aitest"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/vite"

	billingactions "app/actions/billing"
	teamactions "app/actions/teams"
	"app/agents"
	"app/bootstrap"
	"app/database/factories"
	"app/enums"
	"app/handlers/assistant"
	"app/middleware"
	"app/models"
	"app/services"
	"app/support"
)

const (
	billingTestSecretKey     = "sk_test_farmwell_billing"
	billingTestWebhookSecret = "whsec_farmwell_billing"
)

func billingNewClient(t *testing.T, extraEnv map[string]string) *laraveltest.Client {
	t.Helper()
	env := map[string]string{
		"APP_ENV":                          "testing",
		"APP_DEBUG":                        "true",
		"BCRYPT_ROUNDS":                    "4",
		"BROADCAST_CONNECTION":             "discard",
		"CACHE_STORE":                      "memory",
		"DATABASE_URL":                     "sqlite::memory:",
		"FEATURE_STORE":                    "memory",
		"INERTIA_SSR":                      "false",
		"MAIL_MAILER":                      "log",
		"OTEL_SDK_DISABLED":                "true",
		"QUEUE_CONNECTION":                 "sync",
		"SEARCH_ENGINE":                    "database",
		"SESSION_DRIVER":                   "memory",
		"SMS_SENDER":                       "log",
		"WORKFLOW_STORE":                   "memory",
		"PAYSTACK_SECRET_KEY":              billingTestSecretKey,
		"PAYSTACK_WEBHOOK_SECRET":          billingTestWebhookSecret,
		"PAYSTACK_PLAN_PRO_MONTHLY":        "PLN_pro_monthly",
		"PAYSTACK_PLAN_PRO_ANNUAL":         "PLN_pro_annual",
		"PAYSTACK_PLAN_INVESTOR_MONTHLY":   "PLN_investor_monthly",
		"PAYSTACK_PLAN_INVESTOR_ANNUAL":    "PLN_investor_annual",
		"BILLING_TRIAL_DAYS":               "60",
		"BILLING_STARTER_AI_MONTHLY_LIMIT": "5",
	}
	for k, v := range extraEnv {
		env[k] = v
	}
	return laraveltest.New(t, bootstrap.Options(), laraveltest.Env(env), laraveltest.RefreshDatabase)
}

func billingSeedWorkspace(t *testing.T, client *laraveltest.Client, name, slug string, plan enums.WorkspacePlan, owner models.User) (models.Team, models.Membership) {
	t.Helper()
	team := models.Team{Name: name, Slug: slug}
	if err := model.Create(client.Context(), &team); err != nil {
		t.Fatalf("create team: %v", err)
	}
	membership := models.Membership{
		TeamID: team.ID,
		UserID: owner.ID,
		Role:   enums.TeamRoleOwner.String(),
	}
	if err := model.Create(client.Context(), &membership); err != nil {
		t.Fatalf("create owner membership: %v", err)
	}
	if err := teamactions.SetWorkspacePlan(client.Context(), &team, plan, &owner); err != nil {
		t.Fatalf("set workspace plan: %v", err)
	}
	if err := model.Update(client.Context(), &owner, db.Values{"current_team_id": team.ID}); err != nil {
		t.Fatalf("set current team: %v", err)
	}
	return team, membership
}

func billingSeedFarm(t *testing.T, client *laraveltest.Client, team models.Team, name string, isSample bool) models.Farm {
	t.Helper()
	farm := models.Farm{
		TeamID:   team.ID,
		Name:     name,
		FarmType: enums.FarmTypePoultry.String(),
		Status:   "active",
		IsSample: isSample,
	}
	if err := model.Create(client.Context(), &farm); err != nil {
		t.Fatalf("create farm: %v", err)
	}
	return farm
}

func billingInertiaClient(client *laraveltest.Client) *laraveltest.Client {
	version, _ := vite.From(client.Context()).ManifestHash()
	return client.
		WithoutRedirects().
		WithHeader("X-Inertia", "true").
		WithHeader("X-Inertia-Version", version)
}

func billingSHA512Hex(payload []byte, secret string) string {
	mac := hmac.New(sha512.New, []byte(secret))
	mac.Write(payload)
	return hex.EncodeToString(mac.Sum(nil))
}

func billingModernSignature(body []byte, secret string, ts int64) string {
	tsStr := fmt.Sprintf("%d", ts)
	sig := billingSHA512Hex([]byte(tsStr+"."+string(body)), secret)
	return fmt.Sprintf("t=%s,v1=whk_primary:%s", tsStr, sig)
}

func TestBillingTrialLifecycleAndGracefulExpiry(t *testing.T) {
	client := billingNewClient(t, nil)
	owner := client.Create(factories.User)
	member := client.Create(factories.User)
	team, _ := billingSeedWorkspace(t, client, "Trial Farm", "trial-farm", enums.WorkspacePlanStarter, owner)
	billingSeedFarm(t, client, team, "Main Broiler Unit", false)

	memberRow := models.Membership{TeamID: team.ID, UserID: member.ID, Role: enums.TeamRoleMember.String()}
	if err := model.Create(client.Context(), &memberRow); err != nil {
		t.Fatalf("create member: %v", err)
	}

	// Non-manager cannot start a trial and sees canManageBilling=false on billing/Index.
	client.ActingAs(&member).
		Post(middleware.TeamPath(team.Slug, "billing/trial"), url.Values{}).
		AssertForbidden()
	billingInertiaClient(client.ActingAs(&member)).
		Get(middleware.TeamPath(team.Slug, "billing")).
		AssertOK().
		AssertJSONPath("component", "billing/Index").
		AssertJSONPath("props.canManageBilling", false)

	// Owner starts one-click 60-day trial on Starter workspace.
	client.ActingAs(&owner).
		Post(middleware.TeamPath(team.Slug, "billing/trial"), url.Values{"plan": {"investor"}}).
		AssertRedirect(middleware.TeamPath(team.Slug, "billing"))

	ent, err := teamactions.ResolveWorkspaceEntitlement(client.Context(), &team)
	if err != nil {
		t.Fatalf("ResolveWorkspaceEntitlement: %v", err)
	}
	if ent.Status != "trialing" || !ent.IsTrialing || !ent.HasUsedTrial || ent.EffectivePlan != enums.WorkspacePlanInvestor || ent.BasePlan != enums.WorkspacePlanStarter {
		t.Fatalf("unexpected trialing entitlement: %+v", ent)
	}
	if ent.TrialDaysRemaining != 60 {
		t.Fatalf("TrialDaysRemaining = %d, want 60", ent.TrialDaysRemaining)
	}

	// Investor features unlocked even though basePlan is starter and 1 farm exists.
	canAddFarm, err := teamactions.CanAddFarm(client.Context(), &team)
	if err != nil || !canAddFarm {
		t.Fatalf("expected CanAddFarm=true during trial, got %v err=%v", canAddFarm, err)
	}
	client.AssertDatabaseHas("audit_events", db.Values{
		"team_id": team.ID,
		"action":  "billing.trial_started",
	})

	// Second trial attempt is refused idempotently without extending trial_ends_at.
	originalEndsAt := *ent.TrialEndsAt
	client.Travel(5 * 24 * time.Hour)
	client.ActingAs(&owner).
		Post(middleware.TeamPath(team.Slug, "billing/trial"), url.Values{"plan": {"pro"}}).
		AssertRedirect(middleware.TeamPath(team.Slug, "billing"))

	entAfter, err := teamactions.ResolveWorkspaceEntitlement(client.Context(), &team)
	if err != nil {
		t.Fatalf("ResolveWorkspaceEntitlement after retry: %v", err)
	}
	if entAfter.TrialEndsAt == nil || !entAfter.TrialEndsAt.Equal(originalEndsAt) {
		t.Fatalf("expected trial_ends_at unchanged (%v), got %v", originalEndsAt, entAfter.TrialEndsAt)
	}

	// Billing page renders expected props during trial.
	billingInertiaClient(client.ActingAs(&owner)).
		Get(middleware.TeamPath(team.Slug, "billing")).
		AssertOK().
		AssertJSONPath("component", "billing/Index").
		AssertJSONPath("props.canManageBilling", true).
		AssertJSONPath("props.entitlement.status", "trialing").
		AssertJSONPath("props.usage.farms", 1).
		AssertJSONPath("props.pricing.trialDays", 60)

	// After 61 days total, trial expires gracefully back to Starter with farm data intact.
	client.Travel(56 * 24 * time.Hour)
	expiredEnt, err := teamactions.ResolveWorkspaceEntitlement(client.Context(), &team)
	if err != nil {
		t.Fatalf("ResolveWorkspaceEntitlement after expiry: %v", err)
	}
	if expiredEnt.IsTrialing || expiredEnt.Status != "expired" || expiredEnt.EffectivePlan != enums.WorkspacePlanStarter || !expiredEnt.HasUsedTrial {
		t.Fatalf("unexpected expired entitlement: %+v", expiredEnt)
	}
	farmCount, err := db.Table("farms").Where("team_id", "=", team.ID).Count(client.Context())
	if err != nil || farmCount != 1 {
		t.Fatalf("expected farm data preserved after expiry, count=%d err=%v", farmCount, err)
	}
}

func TestBillingStarterAssistantMonthlyQuotaAndReset(t *testing.T) {
	client := billingNewClient(t, nil)
	owner := client.Create(factories.User)
	team, _ := billingSeedWorkspace(t, client, "Starter AI Farm", "starter-ai-farm", enums.WorkspacePlanStarter, owner)

	// Prompt 1: execute a real web assistant turn so usage attribution matches production.
	fakeAI := aitest.New(client).PreventStrayPrompts()
	assistantWAFakeClassification(client)
	aitest.ForAgent(fakeAI, ai.Agent(agents.FarmwellAssistantName),
		aitest.Text("Starter farm check looks good."),
	)
	aitest.ForAgent(fakeAI, ai.Agent(agents.SuggestAssistantFollowUpsName),
		aitest.Structured(agents.FollowUpSuggestions{
			Suggestions: []string{"Show open tasks"},
		}),
	)

	sendRes := client.ActingAs(&owner).
		PostJSON(middleware.TeamPath(team.Slug, "assistant/messages"), map[string]any{
			"message": "How is Starter AI Farm doing?",
		}).
		AssertOK()
	if !strings.Contains(sendRes.Body, "[DONE]") {
		t.Fatalf("expected SSE [DONE] sentinel, got: %s", sendRes.Body)
	}
	client.AssertDatabaseHas("ai_usage_events", db.Values{
		"team_id":     team.ID,
		"feature":     enums.AiUsageFeatureAssistant.String(),
		"agent_class": "App\\Ai\\Agents\\FarmwellAssistant",
	})

	entAfterWeb, err := teamactions.ResolveWorkspaceEntitlement(client.Context(), &team)
	if err != nil {
		t.Fatalf("ResolveWorkspaceEntitlement after web turn: %v", err)
	}
	if entAfterWeb.StarterAIPromptsUsed != 1 || entAfterWeb.StarterAIPromptsLimit != 5 || !entAfterWeb.CanUseAssistant {
		t.Fatalf("expected used=1 limit=5 canUse=true after real web turn (excluding follow-ups/routing), got used=%d limit=%d canUse=%v",
			entAfterWeb.StarterAIPromptsUsed, entAfterWeb.StarterAIPromptsLimit, entAfterWeb.CanUseAssistant)
	}

	// Prompt 2: whatsapp_assistant usage with production agent class counts toward Starter allowance too.
	waEvt := models.AiUsageEvent{
		InvocationID:  "billing-quota-wa-2",
		TeamID:        &team.ID,
		UserID:        &owner.ID,
		Feature:       enums.AiUsageFeatureWhatsappAssistant.String(),
		AgentClass:    "App\\Ai\\Agents\\FarmwellAssistant",
		Provider:      "gemini",
		ModelName:     "gemini-4-hydrogen",
		Status:        "completed",
		PricingStatus: "unpriced",
		OccurredAt:    date.Now(client.Context()).UTC(),
	}
	if err := model.Create(client.Context(), &waEvt); err != nil {
		t.Fatalf("seed whatsapp usage event: %v", err)
	}
	entAfterWA, err := teamactions.ResolveWorkspaceEntitlement(client.Context(), &team)
	if err != nil {
		t.Fatalf("ResolveWorkspaceEntitlement after whatsapp turn: %v", err)
	}
	if entAfterWA.StarterAIPromptsUsed != 2 || !entAfterWA.CanUseAssistant {
		t.Fatalf("expected used=2 canUse=true after whatsapp turn, got used=%d canUse=%v", entAfterWA.StarterAIPromptsUsed, entAfterWA.CanUseAssistant)
	}

	// Prompts 3–5 fill the remaining monthly allowance using the production agent class.
	for i := 3; i <= 5; i++ {
		client.ActingAs(&owner).
			GetJSON(middleware.TeamPath(team.Slug, "assistant")).
			AssertOK()

		evt := models.AiUsageEvent{
			InvocationID:  fmt.Sprintf("billing-quota-%d", i),
			TeamID:        &team.ID,
			UserID:        &owner.ID,
			Feature:       enums.AiUsageFeatureAssistant.String(),
			AgentClass:    "App\\Ai\\Agents\\FarmwellAssistant",
			Provider:      "gemini",
			ModelName:     "gemini-4-hydrogen",
			Status:        "completed",
			PricingStatus: "unpriced",
			OccurredAt:    date.Now(client.Context()).UTC(),
		}
		if err := model.Create(client.Context(), &evt); err != nil {
			t.Fatalf("seed usage event %d: %v", i, err)
		}
	}

	// Past conversations remain readable at 5/5, while starting a 6th prompt is blocked with 403.
	entExhausted, err := teamactions.ResolveWorkspaceEntitlement(client.Context(), &team)
	if err != nil {
		t.Fatalf("ResolveWorkspaceEntitlement exhausted: %v", err)
	}
	if entExhausted.StarterAIPromptsUsed != 5 || entExhausted.CanUseAssistant {
		t.Fatalf("expected exhausted quota, got used=%d canUse=%v", entExhausted.StarterAIPromptsUsed, entExhausted.CanUseAssistant)
	}
	client.ActingAs(&owner).
		GetJSON(middleware.TeamPath(team.Slug, "assistant")).
		AssertOK()
	client.ActingAs(&owner).
		GetJSON(middleware.TeamPath(team.Slug, "assistant/conversations")).
		AssertOK()
	blockedRes := client.ActingAs(&owner).
		PostJSON(middleware.TeamPath(team.Slug, "assistant/messages"), map[string]any{
			"message": "One more prompt",
		}).
		AssertForbidden()
	if !strings.Contains(blockedRes.Body, "monthly Starter AI prompt limit") {
		t.Fatalf("expected helpful quota message on 403 JSON response, got: %s", blockedRes.Body)
	}

	// Advancing into the next UTC month resets the Starter AI quota cleanly.
	client.Travel(32 * 24 * time.Hour)
	entReset, err := teamactions.ResolveWorkspaceEntitlement(client.Context(), &team)
	if err != nil {
		t.Fatalf("ResolveWorkspaceEntitlement reset: %v", err)
	}
	if entReset.StarterAIPromptsUsed != 0 || !entReset.CanUseAssistant {
		t.Fatalf("expected reset quota in next month, got used=%d canUse=%v", entReset.StarterAIPromptsUsed, entReset.CanUseAssistant)
	}
	aitest.ForAgent(fakeAI, ai.Agent(agents.FarmwellAssistantName),
		aitest.Text("Quota reset works for next month."),
	)
	resetSendRes := client.ActingAs(&owner).
		PostJSON(middleware.TeamPath(team.Slug, "assistant/messages"), map[string]any{
			"message": "Checking next month allowance",
		}).
		AssertOK()
	if !strings.Contains(resetSendRes.Body, "[DONE]") {
		t.Fatalf("expected SSE [DONE] after monthly reset, got: %s", resetSendRes.Body)
	}
}

func TestBillingCheckoutCallbackManageLinkAndCancel(t *testing.T) {
	var (
		mu             sync.Mutex
		disabledCalls  []string
		lastInitTeamID int64
		lastInitRef    string
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/transaction/initialize":
			var req struct {
				Reference string         `json:"reference"`
				Metadata  map[string]any `json:"metadata"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			mu.Lock()
			lastInitRef = req.Reference
			if v, ok := req.Metadata["team_id"].(float64); ok {
				lastInitTeamID = int64(v)
			}
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status":  true,
				"message": "Authorization URL created",
				"data": map[string]any{
					"authorization_url": "https://checkout.paystack.com/" + req.Reference,
					"access_code":       "acc_" + req.Reference,
					"reference":         req.Reference,
				},
			})

		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/transaction/verify/"):
			ref := strings.TrimPrefix(r.URL.Path, "/transaction/verify/")
			mu.Lock()
			teamID := lastInitTeamID
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status":  true,
				"message": "Verification successful",
				"data": map[string]any{
					"id":        123456,
					"status":    "success",
					"reference": ref,
					"amount":    1500000,
					"currency":  "NGN",
					"paid_at":   time.Now().UTC().Format(time.RFC3339),
					"plan":      "PLN_pro_monthly",
					"customer": map[string]any{
						"customer_code": "CUS_teamA",
						"email":         "owner@teama.test",
					},
					"authorization": map[string]any{
						"authorization_code": "AUTH_new",
						"reusable":           true,
					},
					"subscription": map[string]any{
						"subscription_code": "SUB_new",
						"email_token":       "tok_new",
					},
					"metadata": map[string]any{
						"team_id":          teamID,
						"plan":             "pro",
						"billing_interval": "monthly",
					},
				},
			})

		case r.Method == http.MethodPost && r.URL.Path == "/subscription/disable":
			var req struct {
				Code  string `json:"code"`
				Token string `json:"token"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			mu.Lock()
			disabledCalls = append(disabledCalls, req.Code+":"+req.Token)
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{"status": true, "message": "Disabled"})

		case r.Method == http.MethodGet && r.URL.Path == "/subscription/SUB_new/manage/link":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status":  true,
				"message": "Link generated",
				"data":    map[string]any{"link": "https://paystack.com/manage/subscriptions/tok_new"},
			})

		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := billingNewClient(t, map[string]string{
		"PAYSTACK_BASE_URL": srv.URL,
	})
	ownerA := client.Create(factories.User)
	memberA := client.Create(factories.User)
	ownerB := client.Create(factories.User)
	superAdmin := client.Create(factories.User)
	adminRole := enums.PlatformRoleSuperAdmin.String()
	if err := model.Update(client.Context(), &superAdmin, db.Values{"platform_role": adminRole}); err != nil {
		t.Fatal(err)
	}

	teamA, _ := billingSeedWorkspace(t, client, "Team A Farm", "team-a-farm", enums.WorkspacePlanStarter, ownerA)
	teamB, _ := billingSeedWorkspace(t, client, "Team B Farm", "team-b-farm", enums.WorkspacePlanStarter, ownerB)

	memberRow := models.Membership{TeamID: teamA.ID, UserID: memberA.ID, Role: enums.TeamRoleMember.String()}
	if err := model.Create(client.Context(), &memberRow); err != nil {
		t.Fatal(err)
	}

	// Non-settings member blocked.
	client.ActingAs(&memberA).
		Post(middleware.TeamPath(teamA.Slug, "billing/checkout"), url.Values{"plan": {"pro"}, "interval": {"monthly"}}).
		AssertForbidden()

	// Impersonation session blocked.
	now := date.Now(client.Context()).UTC()
	imp := support.PlatformImpersonationContext{
		ID:               "imp-1",
		ImpersonatorID:   superAdmin.ID,
		ImpersonatorName: superAdmin.Name,
		TargetUserID:     ownerA.ID,
		TargetUserName:   ownerA.Name,
		Reason:           "support check",
		StartedAt:        now.Unix(),
		ExpiresAt:        now.Add(time.Hour).Unix(),
	}
	client.ActingAs(&ownerA).
		WithSession(map[string]any{support.PlatformImpersonationSessionKey: imp}).
		Post(middleware.TeamPath(teamA.Slug, "billing/checkout"), url.Values{"plan": {"pro"}, "interval": {"monthly"}}).
		AssertForbidden()

	// Read-only platform access session blocked.
	access := support.PlatformAccessContext{
		ID:        "pa-1",
		UserID:    superAdmin.ID,
		TeamID:    teamA.ID,
		TeamName:  teamA.Name,
		TeamSlug:  teamA.Slug,
		Reason:    "audit check",
		ExpiresAt: now.Add(30 * time.Minute).Unix(),
	}
	client.ActingAs(&superAdmin).
		WithSession(map[string]any{support.PlatformAccessSessionKey: access}).
		Post(middleware.TeamPath(teamA.Slug, "billing/checkout"), url.Values{"plan": {"pro"}, "interval": {"monthly"}}).
		AssertForbidden()

	// Reset shared session cookie jar after platform-access/impersonation checks.
	client.WithSession(map[string]any{})

	// Inertia checkout returns 409 + X-Inertia-Location and writes pending billing_transactions row.
	inertiaRes := billingInertiaClient(client.ActingAs(&ownerA)).
		Post(middleware.TeamPath(teamA.Slug, "billing/checkout"), url.Values{"plan": {"pro"}, "interval": {"monthly"}, "email": {"billing@teama.test"}})
	inertiaRes.AssertStatus(http.StatusConflict)
	mu.Lock()
	refA := lastInitRef
	mu.Unlock()
	if refA == "" {
		t.Fatal("expected Paystack initialize to be called")
	}
	if loc := inertiaRes.Header.Get("X-Inertia-Location"); loc != "https://checkout.paystack.com/"+refA {
		t.Fatalf("unexpected X-Inertia-Location: %q", loc)
	}
	client.AssertDatabaseHas("billing_transactions", db.Values{
		"team_id":          teamA.ID,
		"reference":        refA,
		"status":           enums.BillingTransactionStatusPending.String(),
		"plan":             "pro",
		"billing_interval": "monthly",
	})

	// Non-Inertia checkout returns 302 redirect.
	stdRes := client.ActingAs(&ownerA).
		WithoutRedirects().
		Post(middleware.TeamPath(teamA.Slug, "billing/checkout"), url.Values{"plan": {"pro"}, "interval": {"monthly"}})
	stdRes.AssertStatus(http.StatusFound)
	mu.Lock()
	refStandard := lastInitRef
	mu.Unlock()
	if loc := stdRes.Header.Get("Location"); loc != "https://checkout.paystack.com/"+refStandard {
		t.Fatalf("unexpected 302 Location: %q", loc)
	}

	// Seed a differing prior active Paystack subscription on Team A to verify superseding disable.
	oldCode := "SUB_old"
	oldToken := "tok_old"
	oldEnd := now.Add(15 * 24 * time.Hour)
	oldSub := models.WorkspaceSubscription{
		TeamID:                   teamA.ID,
		Plan:                     enums.WorkspacePlanPro.String(),
		Status:                   enums.SubscriptionStatusActive.String(),
		PaystackSubscriptionCode: &oldCode,
		PaystackEmailToken:       &oldToken,
		CurrentPeriodEnd:         &oldEnd,
	}
	if err := model.Create(client.Context(), &oldSub); err != nil {
		t.Fatal(err)
	}

	// Cross-team replay: Team B attempting Team A's reference must be rejected without disabling SUB_old.
	client.ActingAs(&ownerB).
		Get(middleware.TeamPath(teamB.Slug, "billing/callback") + "?reference=" + url.QueryEscape(refA)).
		AssertRedirect(middleware.TeamPath(teamB.Slug, "billing"))
	entB, err := teamactions.ResolveWorkspaceEntitlement(client.Context(), &teamB)
	if err != nil || entB.EffectivePlan != enums.WorkspacePlanStarter {
		t.Fatalf("expected Team B to remain starter after replay attempt, got %+v err=%v", entB, err)
	}
	mu.Lock()
	if len(disabledCalls) != 0 {
		mu.Unlock()
		t.Fatalf("expected SUB_old not to be disabled on cross-team replay, got %v", disabledCalls)
	}
	mu.Unlock()

	// Valid Team A callback succeeds, activates SUB_new, and disables SUB_old after commit.
	client.ActingAs(&ownerA).
		Get(middleware.TeamPath(teamA.Slug, "billing/callback") + "?reference=" + url.QueryEscape(refA)).
		AssertRedirect(middleware.TeamPath(teamA.Slug, "billing"))

	client.AssertDatabaseHas("billing_transactions", db.Values{
		"team_id":   teamA.ID,
		"reference": refA,
		"status":    enums.BillingTransactionStatusSucceeded.String(),
	})
	updatedSub, err := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", teamA.ID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if updatedSub.Status != "active" || updatedSub.PaystackSubscriptionCode == nil || *updatedSub.PaystackSubscriptionCode != "SUB_new" {
		t.Fatalf("unexpected updated subscription: %+v", updatedSub)
	}
	mu.Lock()
	gotDisabled := append([]string(nil), disabledCalls...)
	mu.Unlock()
	if len(gotDisabled) != 1 || gotDisabled[0] != "SUB_old:tok_old" {
		t.Fatalf("expected prior SUB_old:tok_old disabled once, got %v", gotDisabled)
	}

	// Manage link returns inertia.Location.
	manageRes := billingInertiaClient(client.ActingAs(&ownerA)).
		Post(middleware.TeamPath(teamA.Slug, "billing/manage-link"), url.Values{})
	manageRes.AssertStatus(http.StatusConflict)
	if loc := manageRes.Header.Get("X-Inertia-Location"); loc != "https://paystack.com/manage/subscriptions/tok_new" {
		t.Fatalf("unexpected manage-link header: %q", loc)
	}

	// Cancel disables SUB_new and preserves access as non_renewing until period end.
	client.ActingAs(&ownerA).
		Post(middleware.TeamPath(teamA.Slug, "billing/cancel"), url.Values{}).
		AssertRedirect(middleware.TeamPath(teamA.Slug, "billing"))

	canceledSub, err := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", teamA.ID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if canceledSub.Status != enums.SubscriptionStatusNonRenewing.String() || canceledSub.CanceledAt == nil {
		t.Fatalf("expected non_renewing with canceled_at set, got %+v", canceledSub)
	}
	mu.Lock()
	gotDisabledAfterCancel := append([]string(nil), disabledCalls...)
	mu.Unlock()
	if len(gotDisabledAfterCancel) != 2 || gotDisabledAfterCancel[1] != "SUB_new:tok_new" {
		t.Fatalf("expected SUB_new:tok_new disabled on cancel, got %v", gotDisabledAfterCancel)
	}
}

func TestBillingPaystackWebhooksAndIdempotency(t *testing.T) {
	client := billingNewClient(t, nil)
	owner := client.Create(factories.User)
	team, _ := billingSeedWorkspace(t, client, "Webhook Farm", "webhook-farm", enums.WorkspacePlanStarter, owner)

	now := date.Now(client.Context()).UTC()
	chargeBody := []byte(fmt.Sprintf(`{
		"event": "charge.success",
		"data": {
			"id": 99001,
			"reference": "fw-wh-1",
			"amount": 1500000,
			"currency": "NGN",
			"paid_at": "%s",
			"plan": "PLN_pro_monthly",
			"customer": {"customer_code": "CUS_wh", "email": "wh@farmwell.test"},
			"authorization": {"authorization_code": "AUTH_wh"},
			"metadata": {"team_id": %d, "plan": "pro", "billing_interval": "monthly"}
		}
	}`, now.Format(time.RFC3339), team.ID))

	// Invalid signature returns 401.
	client.WithHeader("X-Paystack-Signature", "deadbeef").
		PostBody("/webhooks/paystack", "application/json", chargeBody).
		AssertUnauthorized()

	// Stale Paystack-Signature (>300s) returns 401 even when accompanied by valid legacy header.
	legacySig := billingSHA512Hex(chargeBody, billingTestSecretKey)
	staleModernSig := billingModernSignature(chargeBody, billingTestWebhookSecret, now.Unix()-301)
	client.WithHeader("Paystack-Signature", staleModernSig).
		WithHeader("X-Paystack-Signature", legacySig).
		PostBody("/webhooks/paystack", "application/json", chargeBody).
		AssertUnauthorized()

	// Valid legacy X-Paystack-Signature activates subscription.
	client.WithHeader("X-Paystack-Signature", legacySig).
		PostBody("/webhooks/paystack", "application/json", chargeBody).
		AssertOK().
		AssertJSONPath("status", "ok")

	ent, err := teamactions.ResolveWorkspaceEntitlement(client.Context(), &team)
	if err != nil || ent.EffectivePlan != enums.WorkspacePlanPro || ent.Status != "active" {
		t.Fatalf("expected active pro after charge.success, got %+v err=%v", ent, err)
	}

	// Repeated delivery is deduplicated cleanly.
	client.WithHeader("X-Paystack-Signature", legacySig).
		PostBody("/webhooks/paystack", "application/json", chargeBody).
		AssertOK().
		AssertJSONPath("status", "duplicate")
	eventCount, err := db.Table("billing_webhook_events").Count(client.Context())
	if err != nil || eventCount != 1 {
		t.Fatalf("expected 1 billing_webhook_events row after duplicate delivery, got %d err=%v", eventCount, err)
	}

	sendModern := func(body []byte) {
		t.Helper()
		sig := billingModernSignature(body, billingTestWebhookSecret, date.Now(client.Context()).UTC().Unix())
		client.WithHeader("Paystack-Signature", sig).
			PostBody("/webhooks/paystack", "application/json", body).
			AssertOK().
			AssertJSONPath("status", "ok")
	}

	// subscription.create attaches subscription_code and email_token.
	nextPayment := now.Add(30 * 24 * time.Hour).Format(time.RFC3339)
	sendModern([]byte(fmt.Sprintf(`{
		"event": "subscription.create",
		"data": {
			"subscription_code": "SUB_wh_1",
			"email_token": "tok_wh_1",
			"next_payment_date": "%s",
			"customer": {"customer_code": "CUS_wh", "email": "wh@farmwell.test"},
			"plan": {"plan_code": "PLN_pro_monthly"}
		}
	}`, nextPayment)))

	sub, err := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", team.ID).First(client.Context())
	if err != nil || sub.PaystackSubscriptionCode == nil || *sub.PaystackSubscriptionCode != "SUB_wh_1" {
		t.Fatalf("expected SUB_wh_1 stored after subscription.create, got %+v err=%v", sub, err)
	}

	// subscription.not_renew marks non_renewing.
	sendModern([]byte(`{
		"event": "subscription.not_renew",
		"data": {"subscription_code": "SUB_wh_1", "customer": {"customer_code": "CUS_wh"}}
	}`))
	sub, _ = model.Query[models.WorkspaceSubscription]().WhereEq("team_id", team.ID).First(client.Context())
	if sub.Status != enums.SubscriptionStatusNonRenewing.String() {
		t.Fatalf("expected non_renewing after subscription.not_renew, got %q", sub.Status)
	}

	// invoice.payment_failed marks past_due and notifies owner.
	sendModern([]byte(`{
		"event": "invoice.payment_failed",
		"data": {
			"invoice_code": "INV_wh_1",
			"subscription": {"subscription_code": "SUB_wh_1"},
			"customer": {"customer_code": "CUS_wh"}
		}
	}`))
	sub, _ = model.Query[models.WorkspaceSubscription]().WhereEq("team_id", team.ID).First(client.Context())
	if sub.Status != enums.SubscriptionStatusPastDue.String() {
		t.Fatalf("expected past_due after invoice.payment_failed, got %q", sub.Status)
	}
	client.AssertDatabaseHas("workspace_notifications", db.Values{
		"team_id": team.ID,
		"user_id": owner.ID,
		"kind":    "billing.past_due",
	})

	// subscription.disable after period has elapsed transitions to canceled and Starter base plan.
	client.Travel(40 * 24 * time.Hour)
	sendModern([]byte(`{
		"event": "subscription.disable",
		"data": {"subscription_code": "SUB_wh_1", "customer": {"customer_code": "CUS_wh"}}
	}`))
	sub, _ = model.Query[models.WorkspaceSubscription]().WhereEq("team_id", team.ID).First(client.Context())
	if sub.Status != enums.SubscriptionStatusCanceled.String() {
		t.Fatalf("expected canceled after post-period subscription.disable, got %q", sub.Status)
	}
	entAfter, _ := teamactions.ResolveWorkspaceEntitlement(client.Context(), &team)
	if entAfter.EffectivePlan != enums.WorkspacePlanStarter {
		t.Fatalf("expected starter fallback after disable, got %q", entAfter.EffectivePlan)
	}
}

func TestBillingReconcileSubscriptionsRemindersAndExpiry(t *testing.T) {
	client := billingNewClient(t, nil)
	now := date.Now(client.Context()).UTC()

	owner1 := client.Create(factories.User)
	team14d, _ := billingSeedWorkspace(t, client, "Team 14d", "team-14d", enums.WorkspacePlanStarter, owner1)
	trialPlan := enums.WorkspacePlanInvestor.String()
	start14 := now.Add(-50 * 24 * time.Hour)
	end14 := now.Add(10 * 24 * time.Hour)
	sub14 := models.WorkspaceSubscription{
		TeamID:         team14d.ID,
		Plan:           trialPlan,
		Status:         enums.SubscriptionStatusTrialing.String(),
		TrialPlan:      &trialPlan,
		TrialStartedAt: &start14,
		TrialEndsAt:    &end14,
	}
	if err := model.Create(client.Context(), &sub14); err != nil {
		t.Fatal(err)
	}

	owner2 := client.Create(factories.User)
	team3d, _ := billingSeedWorkspace(t, client, "Team 3d", "team-3d", enums.WorkspacePlanStarter, owner2)
	billingSeedFarm(t, client, team3d, "Preserved Trial Farm", false)
	start3 := now.Add(-58 * 24 * time.Hour)
	end3 := now.Add(2 * 24 * time.Hour)
	sub3 := models.WorkspaceSubscription{
		TeamID:         team3d.ID,
		Plan:           trialPlan,
		Status:         enums.SubscriptionStatusTrialing.String(),
		TrialPlan:      &trialPlan,
		TrialStartedAt: &start3,
		TrialEndsAt:    &end3,
	}
	if err := model.Create(client.Context(), &sub3); err != nil {
		t.Fatal(err)
	}

	owner3 := client.Create(factories.User)
	teamPastDue, _ := billingSeedWorkspace(t, client, "Team PastDue", "team-past-due", enums.WorkspacePlanPro, owner3)
	billingSeedFarm(t, client, teamPastDue, "Preserved Paid Farm", false)
	pastPeriodEnd := now.Add(-5 * 24 * time.Hour) // within 7-day grace period
	subPD := models.WorkspaceSubscription{
		TeamID:           teamPastDue.ID,
		Plan:             enums.WorkspacePlanPro.String(),
		Status:           enums.SubscriptionStatusPastDue.String(),
		CurrentPeriodEnd: &pastPeriodEnd,
	}
	if err := model.Create(client.Context(), &subPD); err != nil {
		t.Fatal(err)
	}

	// First pass sends 14d and 3d reminders; past_due within grace stays active.
	res1, err := billingactions.ReconcileSubscriptions(client.Context())
	if err != nil {
		t.Fatalf("ReconcileSubscriptions pass 1: %v", err)
	}
	if res1.Reminders14dSent != 1 || res1.Reminders3dSent != 1 || res1.ExpiredTrials != 0 || res1.ExpiredSubscriptions != 0 {
		t.Fatalf("unexpected pass 1 result: %+v", res1)
	}
	entPD, _ := teamactions.ResolveWorkspaceEntitlement(client.Context(), &teamPastDue)
	if entPD.EffectivePlan != enums.WorkspacePlanPro || !entPD.PastDue {
		t.Fatalf("expected past_due team within 7d grace to keep pro access, got %+v", entPD)
	}

	// Immediate second pass is strictly idempotent.
	res2, err := billingactions.ReconcileSubscriptions(client.Context())
	if err != nil {
		t.Fatalf("ReconcileSubscriptions pass 2: %v", err)
	}
	if res2.Reminders14dSent != 0 || res2.Reminders3dSent != 0 || res2.ExpiredTrials != 0 || res2.ExpiredSubscriptions != 0 {
		t.Fatalf("expected idempotent pass 2, got %+v", res2)
	}

	// Advance 3 days: team3d expires (0d reminder), teamPastDue is now 8d past period end and expires.
	client.Travel(3 * 24 * time.Hour)
	res3, err := billingactions.ReconcileSubscriptions(client.Context())
	if err != nil {
		t.Fatalf("ReconcileSubscriptions pass 3: %v", err)
	}
	if res3.ExpiredTrials != 1 || res3.ExpiredSubscriptions != 1 {
		t.Fatalf("unexpected pass 3 result: %+v", res3)
	}

	client.AssertDatabaseHas("workspace_notifications", db.Values{
		"team_id": team3d.ID,
		"user_id": owner2.ID,
		"kind":    "billing.trial_expired",
	})

	for _, tc := range []struct {
		name string
		team models.Team
	}{
		{"trial team", team3d},
		{"past_due team", teamPastDue},
	} {
		ent, err := teamactions.ResolveWorkspaceEntitlement(client.Context(), &tc.team)
		if err != nil || ent.EffectivePlan != enums.WorkspacePlanStarter || ent.Status != "expired" {
			t.Fatalf("%s: expected expired starter, got %+v err=%v", tc.name, ent, err)
		}
		farms, err := db.Table("farms").Where("team_id", "=", tc.team.ID).Count(client.Context())
		if err != nil || farms != 1 {
			t.Fatalf("%s: expected farm data preserved, count=%d err=%v", tc.name, farms, err)
		}
	}
}

func TestBillingPartialPlanConfigRejectsCheckout(t *testing.T) {
	var initCalls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/transaction/initialize" {
			initCalls++
		}
		http.Error(w, "unexpected paystack call", http.StatusBadRequest)
	}))
	defer srv.Close()

	client := billingNewClient(t, map[string]string{
		"PAYSTACK_BASE_URL":        srv.URL,
		"PAYSTACK_PLAN_PRO_ANNUAL": "",
	})
	owner := client.Create(factories.User)
	team, _ := billingSeedWorkspace(t, client, "Partial Plan Farm", "partial-plan-farm", enums.WorkspacePlanStarter, owner)

	_, err := billingactions.InitializeCheckout(
		client.Context(),
		&team,
		&owner,
		enums.WorkspacePlanPro,
		enums.BillingIntervalAnnual,
		"owner@farmwell.test",
		"https://app.farmwell.test/partial-plan-farm/billing/callback",
	)
	if !errors.Is(err, billingactions.ErrBillingUnavailable) {
		t.Fatalf("expected ErrBillingUnavailable for missing annual plan code, got %v", err)
	}
	if initCalls != 0 {
		t.Fatalf("expected 0 Paystack initialize calls, got %d", initCalls)
	}
}

func TestBillingCallbackIdempotentAfterCancel(t *testing.T) {
	var (
		mu            sync.Mutex
		disabledCalls []string
		refA          string
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/transaction/initialize":
			var req services.PaystackInitializeRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			mu.Lock()
			refA = req.Reference
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": true,
				"data": map[string]any{
					"authorization_url": "https://checkout.paystack.com/idem",
					"access_code":       "acc_idem",
					"reference":         req.Reference,
				},
			})
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/transaction/verify/"):
			ref := strings.TrimPrefix(r.URL.Path, "/transaction/verify/")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": true,
				"data": map[string]any{
					"id":        55501,
					"status":    "success",
					"reference": ref,
					"amount":    1500000,
					"currency":  "NGN",
					"paid_at":   "2026-12-27T09:00:00Z",
					"plan":      "PLN_pro_monthly",
					"customer": map[string]any{
						"customer_code": "CUS_idem",
						"email":         "idem@farmwell.test",
					},
					"subscription": map[string]any{
						"subscription_code": "SUB_idem",
						"email_token":       "tok_idem",
					},
					"metadata": map[string]any{
						"team_id":          teamIDFromRef(t, ref),
						"plan":             "pro",
						"billing_interval": "monthly",
					},
				},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/subscription/disable":
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			disabledCalls = append(disabledCalls, body["code"]+":"+body["token"])
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{"status": true})
		default:
			http.Error(w, "unexpected path", http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := billingNewClient(t, map[string]string{"PAYSTACK_BASE_URL": srv.URL})
	owner := client.Create(factories.User)
	team, _ := billingSeedWorkspace(t, client, "Idempotent Farm", "idempotent-farm", enums.WorkspacePlanStarter, owner)

	checkoutRes := billingInertiaClient(client.ActingAs(&owner)).
		PostJSON(middleware.TeamPath(team.Slug, "billing/checkout"), map[string]any{
			"plan":     "pro",
			"interval": "monthly",
			"email":    "idem@farmwell.test",
		})
	checkoutRes.AssertStatus(http.StatusConflict)

	client.ActingAs(&owner).
		Get(middleware.TeamPath(team.Slug, "billing/callback") + "?reference=" + url.QueryEscape(refA)).
		AssertRedirect(middleware.TeamPath(team.Slug, "billing"))

	client.ActingAs(&owner).
		Post(middleware.TeamPath(team.Slug, "billing/cancel"), url.Values{}).
		AssertRedirect(middleware.TeamPath(team.Slug, "billing"))

	// Revisiting the already-succeeded callback must not resurrect active status or clear canceled_at.
	client.ActingAs(&owner).
		Get(middleware.TeamPath(team.Slug, "billing/callback") + "?reference=" + url.QueryEscape(refA)).
		AssertRedirect(middleware.TeamPath(team.Slug, "billing"))

	sub, err := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", team.ID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if sub.Status != enums.SubscriptionStatusNonRenewing.String() || sub.CanceledAt == nil {
		t.Fatalf("expected replayed callback to keep non_renewing with canceled_at set, got %+v", sub)
	}
	mu.Lock()
	gotCalls := append([]string(nil), disabledCalls...)
	mu.Unlock()
	if len(gotCalls) != 1 || gotCalls[0] != "SUB_idem:tok_idem" {
		t.Fatalf("expected only cancel disable call, got %v", gotCalls)
	}
}

func TestBillingWebhookUpgradeCleanupAndSupersededEventsIgnored(t *testing.T) {
	var (
		mu            sync.Mutex
		disabledCalls []string
		upgradeRef    = "fw-upgrade-wh-1"
	)
	var teamID int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/subscription/disable":
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			disabledCalls = append(disabledCalls, body["code"]+":"+body["token"])
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{"status": true})
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/transaction/verify/"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": true,
				"data": map[string]any{
					"id":        77702,
					"status":    "success",
					"reference": upgradeRef,
					"amount":    4500000,
					"currency":  "NGN",
					"paid_at":   "2026-12-27T10:00:00Z",
					"plan":      "PLN_investor_monthly",
					"customer": map[string]any{
						"customer_code": "CUS_upg",
						"email":         "upg@farmwell.test",
					},
					"metadata": map[string]any{
						"team_id":          teamID,
						"plan":             "investor",
						"billing_interval": "monthly",
					},
				},
			})
		default:
			http.Error(w, "unexpected path", http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := billingNewClient(t, map[string]string{"PAYSTACK_BASE_URL": srv.URL})
	owner := client.Create(factories.User)
	team, _ := billingSeedWorkspace(t, client, "Upgrade WH Farm", "upgrade-wh-farm", enums.WorkspacePlanPro, owner)
	teamID = team.ID

	now := date.Now(client.Context()).UTC()
	oldCode := "SUB_old"
	oldToken := "tok_old"
	oldCust := "CUS_upg"
	oldPlan := "PLN_pro_monthly"
	oldEnd := now.Add(20 * 24 * time.Hour)
	oldSub := models.WorkspaceSubscription{
		TeamID:                   team.ID,
		Plan:                     enums.WorkspacePlanPro.String(),
		Status:                   enums.SubscriptionStatusActive.String(),
		PaystackCustomerCode:     &oldCust,
		PaystackSubscriptionCode: &oldCode,
		PaystackEmailToken:       &oldToken,
		PaystackPlanCode:         &oldPlan,
		CurrentPeriodEnd:         &oldEnd,
	}
	if err := model.Create(client.Context(), &oldSub); err != nil {
		t.Fatal(err)
	}

	sendModern := func(body []byte) {
		t.Helper()
		sig := billingModernSignature(body, billingTestWebhookSecret, date.Now(client.Context()).UTC().Unix())
		client.WithHeader("Paystack-Signature", sig).
			PostBody("/webhooks/paystack", "application/json", body).
			AssertOK()
	}

	// Webhook-first upgrade charge without a subscription_code clears the old link and disables SUB_old post-commit.
	sendModern([]byte(fmt.Sprintf(`{
		"event": "charge.success",
		"data": {
			"id": 77702,
			"reference": "%s",
			"amount": 4500000,
			"currency": "NGN",
			"paid_at": "%s",
			"plan": "PLN_investor_monthly",
			"customer": {"customer_code": "CUS_upg", "email": "upg@farmwell.test"},
			"metadata": {"team_id": %d, "plan": "investor", "billing_interval": "monthly"}
		}
	}`, upgradeRef, now.Format(time.RFC3339), team.ID)))

	mu.Lock()
	gotDisabled := append([]string(nil), disabledCalls...)
	mu.Unlock()
	if len(gotDisabled) != 1 || gotDisabled[0] != "SUB_old:tok_old" {
		t.Fatalf("expected webhook-first upgrade to disable SUB_old:tok_old once, got %v", gotDisabled)
	}

	// Intermediate state: subscription code is NULL awaiting subscription.create for PLN_investor_monthly.
	sub, err := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", team.ID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if sub.PaystackSubscriptionCode != nil || sub.Plan != enums.WorkspacePlanInvestor.String() || sub.Status != enums.SubscriptionStatusActive.String() {
		t.Fatalf("unexpected intermediate upgraded subscription: %+v", sub)
	}

	// Superseded lifecycle events for SUB_old must be ignored even while subscription_code is NULL.
	sendModern([]byte(`{"event":"subscription.disable","data":{"subscription_code":"SUB_old","customer":{"customer_code":"CUS_upg"}}}`))
	sendModern([]byte(`{"event":"subscription.not_renew","data":{"subscription_code":"SUB_old","customer":{"customer_code":"CUS_upg"}}}`))
	sendModern([]byte(`{"event":"invoice.payment_failed","data":{"invoice_code":"INV_old","subscription":{"subscription_code":"SUB_old"},"customer":{"customer_code":"CUS_upg"}}}`))

	// Stale subscription.create for SUB_old (PLN_pro_monthly) must not attach to PLN_investor_monthly row.
	sendModern([]byte(`{"event":"subscription.create","data":{"subscription_code":"SUB_old","email_token":"tok_old","customer":{"customer_code":"CUS_upg","email":"upg@farmwell.test"},"plan":{"plan_code":"PLN_pro_monthly"}}}`))

	sub, _ = model.Query[models.WorkspaceSubscription]().WhereEq("team_id", team.ID).First(client.Context())
	if sub.Status != enums.SubscriptionStatusActive.String() || sub.Plan != enums.WorkspacePlanInvestor.String() || sub.PaystackSubscriptionCode != nil {
		t.Fatalf("expected superseded events ignored while unlinked, got %+v", sub)
	}

	// Matching subscription.create for PLN_investor_monthly attaches SUB_new cleanly.
	sendModern([]byte(`{"event":"subscription.create","data":{"subscription_code":"SUB_new","email_token":"tok_new","customer":{"customer_code":"CUS_upg","email":"upg@farmwell.test"},"plan":{"plan_code":"PLN_investor_monthly"}}}`))
	sub, _ = model.Query[models.WorkspaceSubscription]().WhereEq("team_id", team.ID).First(client.Context())
	if sub.PaystackSubscriptionCode == nil || *sub.PaystackSubscriptionCode != "SUB_new" {
		t.Fatalf("expected SUB_new attached, got %+v", sub)
	}

	// Late browser callback for the already-succeeded upgrade ref is a safe no-op.
	client.ActingAs(&owner).
		Get(middleware.TeamPath(team.Slug, "billing/callback") + "?reference=" + url.QueryEscape(upgradeRef)).
		AssertRedirect(middleware.TeamPath(team.Slug, "billing"))

	// Superseded lifecycle events for SUB_old remain ignored after SUB_new is linked.
	sendModern([]byte(`{"event":"subscription.disable","data":{"subscription_code":"SUB_old","customer":{"customer_code":"CUS_upg"}}}`))
	sendModern([]byte(`{"event":"invoice.payment_failed","data":{"invoice_code":"INV_old_2","subscription":{"subscription_code":"SUB_old"},"customer":{"customer_code":"CUS_upg"}}}`))

	sub, _ = model.Query[models.WorkspaceSubscription]().WhereEq("team_id", team.ID).First(client.Context())
	if sub.Status != enums.SubscriptionStatusActive.String() || sub.PaystackSubscriptionCode == nil || *sub.PaystackSubscriptionCode != "SUB_new" {
		t.Fatalf("expected SUB_new to stay active after late SUB_old events, got %+v", sub)
	}
	mu.Lock()
	gotFinalDisabled := append([]string(nil), disabledCalls...)
	mu.Unlock()
	if len(gotFinalDisabled) != 1 {
		t.Fatalf("expected SUB_old disabled only once, got %v", gotFinalDisabled)
	}
}

func TestBillingRenewalWithoutSubscriptionCodePreservesLiveSubscription(t *testing.T) {
	var (
		mu            sync.Mutex
		disabledCalls []string
		lastInitRef   string
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/transaction/initialize":
			var req services.PaystackInitializeRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			mu.Lock()
			lastInitRef = req.Reference
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": true,
				"data": map[string]any{
					"authorization_url": "https://checkout.paystack.com/" + req.Reference,
					"access_code":       "acc_" + req.Reference,
					"reference":         req.Reference,
				},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/subscription/disable":
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			disabledCalls = append(disabledCalls, body["code"]+":"+body["token"])
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{"status": true})
		default:
			http.Error(w, "unexpected path", http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := billingNewClient(t, map[string]string{"PAYSTACK_BASE_URL": srv.URL})
	owner := client.Create(factories.User)
	team, _ := billingSeedWorkspace(t, client, "Renewal Farm", "renewal-farm", enums.WorkspacePlanPro, owner)

	now := date.Now(client.Context()).UTC()
	interval := enums.BillingIntervalMonthly.String()
	custCode := "CUS_live"
	subCode := "SUB_live"
	emailToken := "tok_live"
	planCode := "PLN_pro_monthly"
	start := now.Add(-30 * 24 * time.Hour)
	end := now.Add(2 * 24 * time.Hour)
	sub := models.WorkspaceSubscription{
		TeamID:                   team.ID,
		Plan:                     enums.WorkspacePlanPro.String(),
		BillingInterval:          &interval,
		Status:                   enums.SubscriptionStatusActive.String(),
		PaystackCustomerCode:     &custCode,
		PaystackSubscriptionCode: &subCode,
		PaystackEmailToken:       &emailToken,
		PaystackPlanCode:         &planCode,
		CurrentPeriodStart:       &start,
		CurrentPeriodEnd:         &end,
	}
	if err := model.Create(client.Context(), &sub); err != nil {
		t.Fatal(err)
	}

	sendModern := func(body []byte) {
		t.Helper()
		sig := billingModernSignature(body, billingTestWebhookSecret, date.Now(client.Context()).UTC().Unix())
		client.WithHeader("Paystack-Signature", sig).
			PostBody("/webhooks/paystack", "application/json", body).
			AssertOK()
	}

	// Renewal omitting subscription_code preserves SUB_live/tok_live and extends period end without disabling.
	sendModern([]byte(fmt.Sprintf(`{
		"event": "charge.success",
		"data": {
			"id": 88001,
			"reference": "fw-renewal-1",
			"amount": 1500000,
			"currency": "NGN",
			"paid_at": "%s",
			"plan": "PLN_pro_monthly",
			"customer": {"customer_code": "CUS_live", "email": "live@farmwell.test"},
			"metadata": {"team_id": %d, "plan": "pro", "billing_interval": "monthly"}
		}
	}`, now.Format(time.RFC3339), team.ID)))

	reloaded, err := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", team.ID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.PaystackSubscriptionCode == nil || *reloaded.PaystackSubscriptionCode != "SUB_live" {
		t.Fatalf("expected SUB_live preserved after renewal without subscription_code, got %+v", reloaded)
	}
	if reloaded.PaystackEmailToken == nil || *reloaded.PaystackEmailToken != "tok_live" {
		t.Fatalf("expected tok_live preserved after renewal without subscription_code, got %+v", reloaded)
	}
	if reloaded.CurrentPeriodEnd == nil || !reloaded.CurrentPeriodEnd.UTC().After(end) {
		t.Fatalf("expected current_period_end extended past %v, got %v", end, reloaded.CurrentPeriodEnd)
	}
	mu.Lock()
	if len(disabledCalls) != 0 {
		mu.Unlock()
		t.Fatalf("expected DisableSubscription not called on renewal, got %v", disabledCalls)
	}
	mu.Unlock()

	// Earlier-ending renewal (paid_at = now + 1s) must not shrink current_period_end or disable SUB_live.
	firstRenewalEnd := reloaded.CurrentPeriodEnd.UTC()
	sendModern([]byte(fmt.Sprintf(`{
		"event": "charge.success",
		"data": {
			"id": 88002,
			"reference": "fw-renewal-2",
			"amount": 1500000,
			"currency": "NGN",
			"paid_at": "%s",
			"plan": "PLN_pro_monthly",
			"customer": {"customer_code": "CUS_live", "email": "live@farmwell.test"},
			"metadata": {"team_id": %d, "plan": "pro", "billing_interval": "monthly"}
		}
	}`, now.Add(time.Second).Format(time.RFC3339), team.ID)))

	reloaded, err = model.Query[models.WorkspaceSubscription]().WhereEq("team_id", team.ID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.CurrentPeriodEnd == nil || reloaded.CurrentPeriodEnd.UTC().Before(firstRenewalEnd) {
		t.Fatalf("expected current_period_end >= %v, got %v", firstRenewalEnd, reloaded.CurrentPeriodEnd)
	}
	if reloaded.PaystackSubscriptionCode == nil || *reloaded.PaystackSubscriptionCode != "SUB_live" {
		t.Fatalf("expected SUB_live preserved after second renewal, got %+v", reloaded)
	}
	mu.Lock()
	if len(disabledCalls) != 0 {
		mu.Unlock()
		t.Fatalf("expected DisableSubscription not called on second renewal, got %v", disabledCalls)
	}
	mu.Unlock()

	// Cancel subscription (non_renewing, disables SUB_live once).
	client.ActingAs(&owner).
		Post(middleware.TeamPath(team.Slug, "billing/cancel"), url.Values{}).
		AssertRedirect(middleware.TeamPath(team.Slug, "billing"))

	mu.Lock()
	gotAfterCancel := append([]string(nil), disabledCalls...)
	mu.Unlock()
	if len(gotAfterCancel) != 1 || gotAfterCancel[0] != "SUB_live:tok_live" {
		t.Fatalf("expected SUB_live:tok_live disabled once on cancel, got %v", gotAfterCancel)
	}

	// Fresh same-plan checkout whose charge.success omits subscription_code clears the old code without disabling again.
	client.Travel(2 * time.Second)
	resubNow := date.Now(client.Context()).UTC()
	checkoutRes := billingInertiaClient(client.ActingAs(&owner)).
		Post(middleware.TeamPath(team.Slug, "billing/checkout"), url.Values{
			"plan":     {"pro"},
			"interval": {"monthly"},
			"email":    {"live@farmwell.test"},
		})
	checkoutRes.AssertStatus(http.StatusConflict)
	mu.Lock()
	resubRef := lastInitRef
	mu.Unlock()

	sendModern([]byte(fmt.Sprintf(`{
		"event": "charge.success",
		"data": {
			"id": 88003,
			"reference": "%s",
			"amount": 1500000,
			"currency": "NGN",
			"paid_at": "%s",
			"plan": "PLN_pro_monthly",
			"customer": {"customer_code": "CUS_live", "email": "live@farmwell.test"},
			"metadata": {"team_id": %d, "plan": "pro", "billing_interval": "monthly"}
		}
	}`, resubRef, resubNow.Format(time.RFC3339), team.ID)))

	reloaded, err = model.Query[models.WorkspaceSubscription]().WhereEq("team_id", team.ID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Status != enums.SubscriptionStatusActive.String() || reloaded.PaystackSubscriptionCode != nil || reloaded.PaystackEmailToken != nil {
		t.Fatalf("expected active subscription with cleared old code after resubscribe checkout, got %+v", reloaded)
	}
	mu.Lock()
	gotAfterResub := append([]string(nil), disabledCalls...)
	mu.Unlock()
	if len(gotAfterResub) != 1 {
		t.Fatalf("expected already-canceled SUB_live not disabled a second time, got %v", gotAfterResub)
	}

	// Subsequent subscription.create attaches SUB_resub cleanly.
	sendModern([]byte(`{
		"event": "subscription.create",
		"data": {
			"subscription_code": "SUB_resub",
			"email_token": "tok_resub",
			"customer": {"customer_code": "CUS_live", "email": "live@farmwell.test"},
			"plan": {"plan_code": "PLN_pro_monthly"}
		}
	}`))
	reloaded, err = model.Query[models.WorkspaceSubscription]().WhereEq("team_id", team.ID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.PaystackSubscriptionCode == nil || *reloaded.PaystackSubscriptionCode != "SUB_resub" {
		t.Fatalf("expected SUB_resub attached cleanly, got %+v", reloaded)
	}
}

func TestBillingAmbiguousCustomerOnlyWebhooksRejected(t *testing.T) {
	client := billingNewClient(t, nil)
	now := date.Now(client.Context()).UTC().Truncate(time.Second)
	monthly := enums.BillingIntervalMonthly.String()
	oldStart := now.Add(-30 * 24 * time.Hour)
	oldEnd := now.Add(2 * 24 * time.Hour)

	seedSub := func(team models.Team, plan enums.WorkspacePlan, cust, subCode, planCode, authCode string) {
		t.Helper()
		var subPtr, authPtr *string
		if subCode != "" {
			s := subCode
			subPtr = &s
		}
		if authCode != "" {
			a := authCode
			authPtr = &a
		}
		c := cust
		p := planCode
		row := models.WorkspaceSubscription{
			TeamID:                    team.ID,
			Plan:                      plan.String(),
			BillingInterval:           &monthly,
			Status:                    enums.SubscriptionStatusActive.String(),
			PaystackCustomerCode:      &c,
			PaystackSubscriptionCode:  subPtr,
			PaystackPlanCode:          &p,
			PaystackAuthorizationCode: authPtr,
			CurrentPeriodStart:        &oldStart,
			CurrentPeriodEnd:          &oldEnd,
		}
		if err := model.Create(client.Context(), &row); err != nil {
			t.Fatal(err)
		}
	}

	sendModern := func(body []byte) {
		t.Helper()
		sig := billingModernSignature(body, billingTestWebhookSecret, date.Now(client.Context()).UTC().Unix())
		client.WithHeader("Paystack-Signature", sig).
			PostBody("/webhooks/paystack", "application/json", body).
			AssertOK()
	}

	// 1. Two Pro monthly teams sharing CUS_shared and AUTH_shared.
	ownerS1 := client.Create(factories.User)
	ownerS2 := client.Create(factories.User)
	teamS1, _ := billingSeedWorkspace(t, client, "Shared 1", "shared-1", enums.WorkspacePlanPro, ownerS1)
	teamS2, _ := billingSeedWorkspace(t, client, "Shared 2", "shared-2", enums.WorkspacePlanPro, ownerS2)
	seedSub(teamS1, enums.WorkspacePlanPro, "CUS_shared", "SUB_s1", "PLN_pro_monthly", "AUTH_shared")
	seedSub(teamS2, enums.WorkspacePlanPro, "CUS_shared", "SUB_s2", "PLN_pro_monthly", "AUTH_shared")

	sendModern([]byte(fmt.Sprintf(`{
		"event": "charge.success",
		"data": {
			"id": 91001,
			"reference": "fw-ambig-shared",
			"amount": 1500000,
			"currency": "NGN",
			"paid_at": "%s",
			"plan": "PLN_pro_monthly",
			"customer": {"customer_code": "CUS_shared", "email": "shared@farmwell.test"},
			"authorization": {"authorization_code": "AUTH_shared"}
		}
	}`, now.Format(time.RFC3339))))

	txCount, err := db.Table("billing_transactions").Where("reference", "=", "fw-ambig-shared").Count(client.Context())
	if err != nil || txCount != 0 {
		t.Fatalf("expected no transaction created for ambiguous charge.success, got count=%d err=%v", txCount, err)
	}
	for _, team := range []models.Team{teamS1, teamS2} {
		sub, _ := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", team.ID).First(client.Context())
		if sub.CurrentPeriodEnd == nil || !sub.CurrentPeriodEnd.UTC().Equal(oldEnd) {
			t.Fatalf("team %d should remain untouched on ambiguous charge.success, got end=%v want=%v", team.ID, sub.CurrentPeriodEnd, oldEnd)
		}
	}

	// subscription.not_renew without subscription_code for CUS_shared leaves both active.
	sendModern([]byte(`{"event":"subscription.not_renew","data":{"customer":{"customer_code":"CUS_shared"}}}`))
	for _, team := range []models.Team{teamS1, teamS2} {
		sub, _ := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", team.ID).First(client.Context())
		if sub.Status != enums.SubscriptionStatusActive.String() {
			t.Fatalf("team %d should stay active on ambiguous subscription.not_renew, got %q", team.ID, sub.Status)
		}
	}

	// 2. Distinct authorization_code disambiguates CUS_auth_split.
	ownerA1 := client.Create(factories.User)
	ownerA2 := client.Create(factories.User)
	teamA1, _ := billingSeedWorkspace(t, client, "Auth Split 1", "auth-split-1", enums.WorkspacePlanPro, ownerA1)
	teamA2, _ := billingSeedWorkspace(t, client, "Auth Split 2", "auth-split-2", enums.WorkspacePlanPro, ownerA2)
	seedSub(teamA1, enums.WorkspacePlanPro, "CUS_auth_split", "SUB_a1", "PLN_pro_monthly", "AUTH_team1")
	seedSub(teamA2, enums.WorkspacePlanPro, "CUS_auth_split", "SUB_a2", "PLN_pro_monthly", "AUTH_team2")

	sendModern([]byte(fmt.Sprintf(`{
		"event": "charge.success",
		"data": {
			"id": 91002,
			"reference": "fw-auth-split",
			"amount": 1500000,
			"currency": "NGN",
			"paid_at": "%s",
			"plan": "PLN_pro_monthly",
			"customer": {"customer_code": "CUS_auth_split", "email": "auth@farmwell.test"},
			"authorization": {"authorization_code": "AUTH_team2"}
		}
	}`, now.Format(time.RFC3339))))

	subA1, _ := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", teamA1.ID).First(client.Context())
	subA2, _ := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", teamA2.ID).First(client.Context())
	if subA1.CurrentPeriodEnd == nil || !subA1.CurrentPeriodEnd.UTC().Equal(oldEnd) {
		t.Fatalf("expected teamA1 untouched, got end=%v", subA1.CurrentPeriodEnd)
	}
	if subA2.CurrentPeriodEnd == nil || !subA2.CurrentPeriodEnd.UTC().After(oldEnd) {
		t.Fatalf("expected teamA2 renewed via auth_code narrowing, got end=%v", subA2.CurrentPeriodEnd)
	}

	// 3. Plan code disambiguates CUS_plan_split.
	ownerP1 := client.Create(factories.User)
	ownerP2 := client.Create(factories.User)
	teamP1, _ := billingSeedWorkspace(t, client, "Plan Split 1", "plan-split-1", enums.WorkspacePlanPro, ownerP1)
	teamP2, _ := billingSeedWorkspace(t, client, "Plan Split 2", "plan-split-2", enums.WorkspacePlanInvestor, ownerP2)
	seedSub(teamP1, enums.WorkspacePlanPro, "CUS_plan_split", "SUB_p1", "PLN_pro_monthly", "AUTH_same")
	seedSub(teamP2, enums.WorkspacePlanInvestor, "CUS_plan_split", "SUB_p2", "PLN_investor_monthly", "AUTH_same")

	sendModern([]byte(fmt.Sprintf(`{
		"event": "charge.success",
		"data": {
			"id": 91003,
			"reference": "fw-plan-split",
			"amount": 4500000,
			"currency": "NGN",
			"paid_at": "%s",
			"plan": "PLN_investor_monthly",
			"customer": {"customer_code": "CUS_plan_split", "email": "plan@farmwell.test"},
			"authorization": {"authorization_code": "AUTH_same"}
		}
	}`, now.Format(time.RFC3339))))

	subP1, _ := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", teamP1.ID).First(client.Context())
	subP2, _ := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", teamP2.ID).First(client.Context())
	if subP1.CurrentPeriodEnd == nil || !subP1.CurrentPeriodEnd.UTC().Equal(oldEnd) {
		t.Fatalf("expected teamP1 untouched, got end=%v", subP1.CurrentPeriodEnd)
	}
	if subP2.CurrentPeriodEnd == nil || !subP2.CurrentPeriodEnd.UTC().After(oldEnd) {
		t.Fatalf("expected teamP2 renewed via plan_code narrowing, got end=%v", subP2.CurrentPeriodEnd)
	}

	// 4. Ambiguous subscription.create for two unlinked matching rows leaves both unlinked.
	ownerU1 := client.Create(factories.User)
	ownerU2 := client.Create(factories.User)
	teamU1, _ := billingSeedWorkspace(t, client, "Unlinked 1", "unlinked-1", enums.WorkspacePlanPro, ownerU1)
	teamU2, _ := billingSeedWorkspace(t, client, "Unlinked 2", "unlinked-2", enums.WorkspacePlanPro, ownerU2)
	seedSub(teamU1, enums.WorkspacePlanPro, "CUS_unlinked", "", "PLN_pro_monthly", "")
	seedSub(teamU2, enums.WorkspacePlanPro, "CUS_unlinked", "", "PLN_pro_monthly", "")

	sendModern([]byte(`{
		"event": "subscription.create",
		"data": {
			"subscription_code": "SUB_ambig_create",
			"email_token": "tok_ambig_create",
			"customer": {"customer_code": "CUS_unlinked", "email": "unlinked@farmwell.test"},
			"plan": {"plan_code": "PLN_pro_monthly"}
		}
	}`))
	for _, team := range []models.Team{teamU1, teamU2} {
		sub, _ := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", team.ID).First(client.Context())
		if sub.PaystackSubscriptionCode != nil {
			t.Fatalf("team %d should remain unlinked on ambiguous subscription.create, got %+v", team.ID, sub)
		}
	}
}

func TestBillingStalePendingCheckoutDoesNotOverwriteNewerSubscription(t *testing.T) {
	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	var (
		mu            sync.Mutex
		disabledCalls []string
		teamID        int64
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/transaction/verify/"):
			ref := strings.TrimPrefix(r.URL.Path, "/transaction/verify/")
			var (
				planName string
				planCode string
				amount   int64
				paidAt   time.Time
				subCode  string
				tok      string
			)
			switch ref {
			case "fw-stale-new":
				planName, planCode, amount, paidAt, subCode, tok = "investor", "PLN_investor_monthly", 4500000, now, "SUB_new", "tok_new"
			case "fw-stale-old":
				planName, planCode, amount, paidAt, subCode, tok = "pro", "PLN_pro_monthly", 1500000, now.Add(-time.Hour), "SUB_old", "tok_old"
			default:
				http.Error(w, "unknown ref", http.StatusNotFound)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": true,
				"data": map[string]any{
					"id":        66600,
					"status":    "success",
					"reference": ref,
					"amount":    amount,
					"currency":  "NGN",
					"paid_at":   paidAt.Format(time.RFC3339),
					"plan":      planCode,
					"customer":  map[string]any{"customer_code": "CUS_stale", "email": "stale@farmwell.test"},
					"subscription": map[string]any{
						"subscription_code": subCode,
						"email_token":       tok,
					},
					"metadata": map[string]any{
						"team_id":          teamID,
						"plan":             planName,
						"billing_interval": "monthly",
					},
				},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/subscription/disable":
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			disabledCalls = append(disabledCalls, body["code"]+":"+body["token"])
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{"status": true})
		default:
			http.Error(w, "unexpected path", http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := billingNewClient(t, map[string]string{"PAYSTACK_BASE_URL": srv.URL})
	owner := client.Create(factories.User)
	team, _ := billingSeedWorkspace(t, client, "Stale Farm", "stale-farm", enums.WorkspacePlanStarter, owner)
	teamID = team.ID

	seedPending := func(ref string, plan enums.WorkspacePlan, amount int64) {
		t.Helper()
		tx := models.BillingTransaction{
			TeamID:          team.ID,
			UserID:          &owner.ID,
			Reference:       ref,
			Plan:            plan.String(),
			BillingInterval: enums.BillingIntervalMonthly.String(),
			AmountMinor:     amount,
			Currency:        "NGN",
			Status:          enums.BillingTransactionStatusPending.String(),
		}
		if err := model.Create(client.Context(), &tx); err != nil {
			t.Fatal(err)
		}
	}
	seedPending("fw-stale-old", enums.WorkspacePlanPro, 1500000)
	seedPending("fw-stale-new", enums.WorkspacePlanInvestor, 4500000)
	seedPending("fw-stale-old-wh", enums.WorkspacePlanPro, 1500000)

	// Activate newer checkout first.
	client.ActingAs(&owner).
		Get(middleware.TeamPath(team.Slug, "billing/callback") + "?reference=fw-stale-new").
		AssertRedirect(middleware.TeamPath(team.Slug, "billing"))

	sub, err := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", team.ID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if sub.Plan != enums.WorkspacePlanInvestor.String() || sub.PaystackSubscriptionCode == nil || *sub.PaystackSubscriptionCode != "SUB_new" {
		t.Fatalf("expected investor/SUB_new after newer checkout, got %+v", sub)
	}

	// Delayed callback for older pending reference marks tx succeeded without overwriting SUB_new.
	client.ActingAs(&owner).
		Get(middleware.TeamPath(team.Slug, "billing/callback") + "?reference=fw-stale-old").
		AssertRedirect(middleware.TeamPath(team.Slug, "billing"))

	client.AssertDatabaseHas("billing_transactions", db.Values{
		"team_id":   team.ID,
		"reference": "fw-stale-old",
		"status":    enums.BillingTransactionStatusSucceeded.String(),
	})
	sub, _ = model.Query[models.WorkspaceSubscription]().WhereEq("team_id", team.ID).First(client.Context())
	if sub.Status != enums.SubscriptionStatusActive.String() || sub.Plan != enums.WorkspacePlanInvestor.String() || sub.PaystackSubscriptionCode == nil || *sub.PaystackSubscriptionCode != "SUB_new" {
		t.Fatalf("expected stale callback not to overwrite investor/SUB_new, got %+v", sub)
	}
	cleanupOld, err := model.Query[models.BillingSubscriptionCleanup]().WhereEq("paystack_subscription_code", "SUB_old").First(client.Context())
	if err != nil || cleanupOld.CompletedAt == nil || cleanupOld.PaystackEmailToken != "tok_old" {
		t.Fatalf("expected completed cleanup for SUB_old:tok_old, got %+v err=%v", cleanupOld, err)
	}
	mu.Lock()
	gotCalls1 := append([]string(nil), disabledCalls...)
	mu.Unlock()
	if len(gotCalls1) != 1 || gotCalls1[0] != "SUB_old:tok_old" {
		t.Fatalf("expected [SUB_old:tok_old] disabled on stale callback, got %v", gotCalls1)
	}

	// Delayed charge.success webhook for older pending reference marks tx succeeded without overwriting SUB_new.
	body := []byte(fmt.Sprintf(`{
		"event": "charge.success",
		"data": {
			"id": 66602,
			"reference": "fw-stale-old-wh",
			"amount": 1500000,
			"currency": "NGN",
			"paid_at": "%s",
			"plan": "PLN_pro_monthly",
			"customer": {"customer_code": "CUS_stale", "email": "stale@farmwell.test"},
			"subscription": {"subscription_code": "SUB_old_wh", "email_token": "tok_old_wh"},
			"metadata": {"team_id": %d, "plan": "pro", "billing_interval": "monthly"}
		}
	}`, now.Add(-2*time.Hour).Format(time.RFC3339), team.ID))
	sig := billingModernSignature(body, billingTestWebhookSecret, date.Now(client.Context()).UTC().Unix())
	client.WithHeader("Paystack-Signature", sig).
		PostBody("/webhooks/paystack", "application/json", body).
		AssertOK()

	client.AssertDatabaseHas("billing_transactions", db.Values{
		"team_id":   team.ID,
		"reference": "fw-stale-old-wh",
		"status":    enums.BillingTransactionStatusSucceeded.String(),
	})
	sub, _ = model.Query[models.WorkspaceSubscription]().WhereEq("team_id", team.ID).First(client.Context())
	if sub.Status != enums.SubscriptionStatusActive.String() || sub.Plan != enums.WorkspacePlanInvestor.String() || sub.PaystackSubscriptionCode == nil || *sub.PaystackSubscriptionCode != "SUB_new" {
		t.Fatalf("expected stale webhook not to overwrite investor/SUB_new, got %+v", sub)
	}
	cleanupOldWH, err := model.Query[models.BillingSubscriptionCleanup]().WhereEq("paystack_subscription_code", "SUB_old_wh").First(client.Context())
	if err != nil || cleanupOldWH.CompletedAt == nil || cleanupOldWH.PaystackEmailToken != "tok_old_wh" {
		t.Fatalf("expected completed cleanup for SUB_old_wh:tok_old_wh, got %+v err=%v", cleanupOldWH, err)
	}
	mu.Lock()
	gotCalls2 := append([]string(nil), disabledCalls...)
	mu.Unlock()
	if len(gotCalls2) != 2 || gotCalls2[0] != "SUB_old:tok_old" || gotCalls2[1] != "SUB_old_wh:tok_old_wh" {
		t.Fatalf("expected [SUB_old:tok_old, SUB_old_wh:tok_old_wh] disabled on stale webhook, got %v", gotCalls2)
	}

	// Delayed charge.success webhook carrying the currently linked SUB_new must not enqueue cleanup or disable SUB_new.
	sameBody := []byte(fmt.Sprintf(`{
		"event": "charge.success",
		"data": {
			"id": 66603,
			"reference": "fw-stale-same-sub",
			"amount": 4500000,
			"currency": "NGN",
			"paid_at": "%s",
			"plan": "PLN_investor_monthly",
			"customer": {"customer_code": "CUS_stale", "email": "stale@farmwell.test"},
			"subscription": {"subscription_code": "SUB_new", "email_token": "tok_new"},
			"metadata": {"team_id": %d, "plan": "investor", "billing_interval": "monthly"}
		}
	}`, now.Add(-3*time.Hour).Format(time.RFC3339), team.ID))
	sameSig := billingModernSignature(sameBody, billingTestWebhookSecret, date.Now(client.Context()).UTC().Unix())
	client.WithHeader("Paystack-Signature", sameSig).
		PostBody("/webhooks/paystack", "application/json", sameBody).
		AssertOK()

	newCleanupCount, err := db.Table("billing_subscription_cleanups").
		Where("paystack_subscription_code", "=", "SUB_new").
		Count(client.Context())
	if err != nil || newCleanupCount != 0 {
		t.Fatalf("expected no cleanup row for currently linked SUB_new, got count=%d err=%v", newCleanupCount, err)
	}
	mu.Lock()
	gotCalls3 := append([]string(nil), disabledCalls...)
	mu.Unlock()
	if len(gotCalls3) != 2 || gotCalls3[0] != "SUB_old:tok_old" || gotCalls3[1] != "SUB_old_wh:tok_old_wh" {
		t.Fatalf("expected SUB_new not disabled on stale charge for same subscription, got %v", gotCalls3)
	}
}

func TestBillingReconcileNonRenewingAndRecoveredSubscriptions(t *testing.T) {
	client := billingNewClient(t, nil)
	now := date.Now(client.Context()).UTC()
	monthly := enums.BillingIntervalMonthly.String()

	// 1. non_renewing subscription stays non_renewing before CurrentPeriodEnd and expires after.
	ownerNR := client.Create(factories.User)
	teamNR, _ := billingSeedWorkspace(t, client, "NonRenewing Farm", "non-renewing-farm", enums.WorkspacePlanPro, ownerNR)
	billingSeedFarm(t, client, teamNR, "Preserved NonRenewing Farm", false)
	nrEnd := now.Add(2 * 24 * time.Hour)
	subNR := models.WorkspaceSubscription{
		TeamID:           teamNR.ID,
		Plan:             enums.WorkspacePlanPro.String(),
		BillingInterval:  &monthly,
		Status:           enums.SubscriptionStatusNonRenewing.String(),
		CurrentPeriodEnd: &nrEnd,
	}
	if err := model.Create(client.Context(), &subNR); err != nil {
		t.Fatal(err)
	}

	// 2. active paid subscription with elapsed TrialEndsAt (converted trial) is never touched.
	ownerConv := client.Create(factories.User)
	teamConv, _ := billingSeedWorkspace(t, client, "Converted Farm", "converted-farm", enums.WorkspacePlanInvestor, ownerConv)
	oldTrialEnd := now.Add(-10 * 24 * time.Hour)
	convEnd := now.Add(20 * 24 * time.Hour)
	trialPlan := enums.WorkspacePlanPro.String()
	subConv := models.WorkspaceSubscription{
		TeamID:           teamConv.ID,
		Plan:             enums.WorkspacePlanInvestor.String(),
		BillingInterval:  &monthly,
		Status:           enums.SubscriptionStatusActive.String(),
		TrialPlan:        &trialPlan,
		TrialEndsAt:      &oldTrialEnd,
		CurrentPeriodEnd: &convEnd,
	}
	if err := model.Create(client.Context(), &subConv); err != nil {
		t.Fatal(err)
	}

	// 3. past_due subscription recovered to active by renewal webhook is not expired.
	ownerPD := client.Create(factories.User)
	teamPD, _ := billingSeedWorkspace(t, client, "Recovered Farm", "recovered-farm", enums.WorkspacePlanPro, ownerPD)
	pdEnd := now.Add(-10 * 24 * time.Hour)
	pdCust := "CUS_rec"
	pdSubCode := "SUB_rec"
	pdPlan := "PLN_pro_monthly"
	subPD := models.WorkspaceSubscription{
		TeamID:                   teamPD.ID,
		Plan:                     enums.WorkspacePlanPro.String(),
		BillingInterval:          &monthly,
		Status:                   enums.SubscriptionStatusPastDue.String(),
		PaystackCustomerCode:     &pdCust,
		PaystackSubscriptionCode: &pdSubCode,
		PaystackPlanCode:         &pdPlan,
		CurrentPeriodEnd:         &pdEnd,
	}
	if err := model.Create(client.Context(), &subPD); err != nil {
		t.Fatal(err)
	}

	// Pass 1 before non_renewing period ends leaves non_renewing and converted active intact.
	res1, err := billingactions.ReconcileSubscriptions(client.Context())
	if err != nil {
		t.Fatalf("ReconcileSubscriptions pass 1: %v", err)
	}
	if res1.ExpiredSubscriptions != 1 || res1.ExpiredTrials != 0 {
		t.Fatalf("expected only past_due team expired in pass 1, got %+v", res1)
	}
	gotNR, _ := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", teamNR.ID).First(client.Context())
	if gotNR.Status != enums.SubscriptionStatusNonRenewing.String() {
		t.Fatalf("expected non_renewing preserved before period end, got %q", gotNR.Status)
	}
	gotConv, _ := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", teamConv.ID).First(client.Context())
	if gotConv.Status != enums.SubscriptionStatusActive.String() || gotConv.Plan != enums.WorkspacePlanInvestor.String() {
		t.Fatalf("expected converted active subscription untouched, got %+v", gotConv)
	}

	// Seed a second past_due team, recover it via charge.success webhook before reconciliation runs.
	ownerRec := client.Create(factories.User)
	teamRec, _ := billingSeedWorkspace(t, client, "Webhook Recovered", "webhook-recovered", enums.WorkspacePlanPro, ownerRec)
	recEnd := now.Add(-10 * 24 * time.Hour)
	recCust := "CUS_rec_wh"
	recSubCode := "SUB_rec_wh"
	recPlan := "PLN_pro_monthly"
	subRec := models.WorkspaceSubscription{
		TeamID:                   teamRec.ID,
		Plan:                     enums.WorkspacePlanPro.String(),
		BillingInterval:          &monthly,
		Status:                   enums.SubscriptionStatusPastDue.String(),
		PaystackCustomerCode:     &recCust,
		PaystackSubscriptionCode: &recSubCode,
		PaystackPlanCode:         &recPlan,
		CurrentPeriodEnd:         &recEnd,
	}
	if err := model.Create(client.Context(), &subRec); err != nil {
		t.Fatal(err)
	}
	body := []byte(fmt.Sprintf(`{
		"event": "charge.success",
		"data": {
			"id": 92001,
			"reference": "fw-recover-pd",
			"amount": 1500000,
			"currency": "NGN",
			"paid_at": "%s",
			"plan": "PLN_pro_monthly",
			"customer": {"customer_code": "CUS_rec_wh", "email": "rec@farmwell.test"},
			"subscription": {"subscription_code": "SUB_rec_wh"},
			"metadata": {"team_id": %d, "plan": "pro", "billing_interval": "monthly"}
		}
	}`, now.Format(time.RFC3339), teamRec.ID))
	sig := billingModernSignature(body, billingTestWebhookSecret, date.Now(client.Context()).UTC().Unix())
	client.WithHeader("Paystack-Signature", sig).
		PostBody("/webhooks/paystack", "application/json", body).
		AssertOK()

	// Advance 3 days: teamNR expires to Starter with farms preserved; teamRec and teamConv stay active.
	client.Travel(3 * 24 * time.Hour)
	res2, err := billingactions.ReconcileSubscriptions(client.Context())
	if err != nil {
		t.Fatalf("ReconcileSubscriptions pass 2: %v", err)
	}
	if res2.ExpiredSubscriptions != 1 || res2.ExpiredTrials != 0 {
		t.Fatalf("expected only teamNR expired in pass 2, got %+v", res2)
	}

	entNR, err := teamactions.ResolveWorkspaceEntitlement(client.Context(), &teamNR)
	if err != nil || entNR.EffectivePlan != enums.WorkspacePlanStarter || entNR.Status != "expired" {
		t.Fatalf("expected expired starter for teamNR, got %+v err=%v", entNR, err)
	}
	farms, err := db.Table("farms").Where("team_id", "=", teamNR.ID).Count(client.Context())
	if err != nil || farms != 1 {
		t.Fatalf("expected preserved farm on teamNR, count=%d err=%v", farms, err)
	}

	for _, tc := range []struct {
		name string
		team models.Team
		plan enums.WorkspacePlan
	}{
		{"converted trial", teamConv, enums.WorkspacePlanInvestor},
		{"recovered past_due", teamRec, enums.WorkspacePlanPro},
	} {
		ent, err := teamactions.ResolveWorkspaceEntitlement(client.Context(), &tc.team)
		if err != nil || ent.Status != "active" || ent.EffectivePlan != tc.plan {
			t.Fatalf("%s: expected active %s, got %+v err=%v", tc.name, tc.plan, ent, err)
		}
	}
}

func TestBillingSubscriptionCreateBeforeCheckoutActivationPreservesNewSubscription(t *testing.T) {
	var (
		mu            sync.Mutex
		disabledCalls []string
		lastInitRef   string
		initTeamByRef = map[string]int64{}
		verifyPaidAt  time.Time
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/transaction/initialize":
			var req services.PaystackInitializeRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			var tid int64
			if v, ok := req.Metadata["team_id"].(float64); ok {
				tid = int64(v)
			}
			mu.Lock()
			lastInitRef = req.Reference
			initTeamByRef[req.Reference] = tid
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": true,
				"data": map[string]any{
					"authorization_url": "https://checkout.paystack.com/" + req.Reference,
					"access_code":       "acc_" + req.Reference,
					"reference":         req.Reference,
				},
			})
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/transaction/verify/"):
			ref := strings.TrimPrefix(r.URL.Path, "/transaction/verify/")
			mu.Lock()
			tid := initTeamByRef[ref]
			paidAt := verifyPaidAt
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": true,
				"data": map[string]any{
					"id":           71001,
					"status":       "success",
					"reference":    ref,
					"amount":       1500000,
					"currency":     "NGN",
					"paid_at":      paidAt.Format(time.RFC3339),
					"plan":         "PLN_pro_monthly",
					"customer":     map[string]any{"customer_code": "CUS_early", "email": "early-cb@farmwell.test"},
					"subscription": map[string]any{},
					"metadata": map[string]any{
						"team_id":          tid,
						"plan":             "pro",
						"billing_interval": "monthly",
					},
				},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/subscription/disable":
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			disabledCalls = append(disabledCalls, body["code"]+":"+body["token"])
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{"status": true})
		default:
			http.Error(w, "unexpected path", http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := billingNewClient(t, map[string]string{"PAYSTACK_BASE_URL": srv.URL})
	sendModern := func(body []byte) {
		t.Helper()
		sig := billingModernSignature(body, billingTestWebhookSecret, date.Now(client.Context()).UTC().Unix())
		client.WithHeader("Paystack-Signature", sig).
			PostBody("/webhooks/paystack", "application/json", body).
			AssertOK()
	}

	// Case 1: subscription.create arrives before checkout callback (verify omits subscription_code).
	owner1 := client.Create(factories.User)
	email1 := "early-cb@farmwell.test"
	if err := model.Update(client.Context(), &owner1, db.Values{"email": email1}); err != nil {
		t.Fatal(err)
	}
	owner1.Email = &email1
	team1, _ := billingSeedWorkspace(t, client, "Early CB Farm", "early-cb-farm", enums.WorkspacePlanStarter, owner1)

	client.ActingAs(&owner1).
		Post(middleware.TeamPath(team1.Slug, "billing/trial"), url.Values{"plan": {"investor"}}).
		AssertRedirect(middleware.TeamPath(team1.Slug, "billing"))

	checkout1 := billingInertiaClient(client.ActingAs(&owner1)).
		Post(middleware.TeamPath(team1.Slug, "billing/checkout"), url.Values{
			"plan":     {"pro"},
			"interval": {"monthly"},
			"email":    {email1},
		})
	checkout1.AssertStatus(http.StatusConflict)
	mu.Lock()
	ref1 := lastInitRef
	mu.Unlock()

	tx1, err := model.Query[models.BillingTransaction]().WhereEq("reference", ref1).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if tx1.Metadata == nil {
		t.Fatal("expected local checkout metadata to be recorded")
	}
	if prior, ok := tx1.Metadata.V["prior_subscription_code"]; !ok || prior != "" {
		t.Fatalf("expected prior_subscription_code=\"\" in pending tx metadata, got ok=%v val=%#v", ok, prior)
	}

	// Early subscription.create attaches SUB_early via billing_email without flipping trial to active.
	sendModern([]byte(fmt.Sprintf(`{
		"event": "subscription.create",
		"data": {
			"subscription_code": "SUB_early",
			"email_token": "tok_early",
			"next_payment_date": "%s",
			"customer": {"customer_code": "CUS_early", "email": "%s"},
			"plan": {"plan_code": "PLN_pro_monthly"}
		}
	}`, date.Now(client.Context()).UTC().Add(30*24*time.Hour).Format(time.RFC3339), email1)))

	sub1, err := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", team1.ID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if sub1.Status != enums.SubscriptionStatusTrialing.String() {
		t.Fatalf("expected subscription.create on trialing workspace to stay trialing, got %q", sub1.Status)
	}
	if sub1.PaystackSubscriptionCode == nil || *sub1.PaystackSubscriptionCode != "SUB_early" {
		t.Fatalf("expected SUB_early attached before callback, got %+v", sub1)
	}

	mu.Lock()
	verifyPaidAt = date.Now(client.Context()).UTC()
	mu.Unlock()
	client.ActingAs(&owner1).
		Get(middleware.TeamPath(team1.Slug, "billing/callback") + "?reference=" + url.QueryEscape(ref1)).
		AssertRedirect(middleware.TeamPath(team1.Slug, "billing"))

	sub1, err = model.Query[models.WorkspaceSubscription]().WhereEq("team_id", team1.ID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if sub1.Status != enums.SubscriptionStatusActive.String() ||
		sub1.Plan != enums.WorkspacePlanPro.String() ||
		sub1.BillingInterval == nil || *sub1.BillingInterval != enums.BillingIntervalMonthly.String() ||
		sub1.PaystackSubscriptionCode == nil || *sub1.PaystackSubscriptionCode != "SUB_early" ||
		sub1.PaystackEmailToken == nil || *sub1.PaystackEmailToken != "tok_early" {
		t.Fatalf("expected active pro/monthly preserving SUB_early:tok_early after callback, got %+v", sub1)
	}

	// Case 2: subscription.create arrives before charge.success webhook (omitting subscription_code).
	owner2 := client.Create(factories.User)
	email2 := "early-wh@farmwell.test"
	if err := model.Update(client.Context(), &owner2, db.Values{"email": email2}); err != nil {
		t.Fatal(err)
	}
	owner2.Email = &email2
	team2, _ := billingSeedWorkspace(t, client, "Early WH Farm", "early-wh-farm", enums.WorkspacePlanStarter, owner2)

	client.ActingAs(&owner2).
		Post(middleware.TeamPath(team2.Slug, "billing/trial"), url.Values{"plan": {"investor"}}).
		AssertRedirect(middleware.TeamPath(team2.Slug, "billing"))

	checkout2 := billingInertiaClient(client.ActingAs(&owner2)).
		Post(middleware.TeamPath(team2.Slug, "billing/checkout"), url.Values{
			"plan":     {"pro"},
			"interval": {"monthly"},
			"email":    {email2},
		})
	checkout2.AssertStatus(http.StatusConflict)
	mu.Lock()
	ref2 := lastInitRef
	mu.Unlock()

	sendModern([]byte(fmt.Sprintf(`{
		"event": "subscription.create",
		"data": {
			"subscription_code": "SUB_early_wh",
			"email_token": "tok_early_wh",
			"next_payment_date": "%s",
			"customer": {"customer_code": "CUS_early_wh", "email": "%s"},
			"plan": {"plan_code": "PLN_pro_monthly"}
		}
	}`, date.Now(client.Context()).UTC().Add(30*24*time.Hour).Format(time.RFC3339), email2)))

	sub2, err := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", team2.ID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if sub2.Status != enums.SubscriptionStatusTrialing.String() || sub2.PaystackSubscriptionCode == nil || *sub2.PaystackSubscriptionCode != "SUB_early_wh" {
		t.Fatalf("expected trialing with SUB_early_wh attached before charge.success, got %+v", sub2)
	}

	sendModern([]byte(fmt.Sprintf(`{
		"event": "charge.success",
		"data": {
			"id": 71002,
			"reference": "%s",
			"amount": 1500000,
			"currency": "NGN",
			"paid_at": "%s",
			"plan": "PLN_pro_monthly",
			"customer": {"customer_code": "CUS_early_wh", "email": "%s"},
			"metadata": {"team_id": %d, "plan": "pro", "billing_interval": "monthly"}
		}
	}`, ref2, date.Now(client.Context()).UTC().Format(time.RFC3339), email2, team2.ID)))

	sub2, err = model.Query[models.WorkspaceSubscription]().WhereEq("team_id", team2.ID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if sub2.Status != enums.SubscriptionStatusActive.String() ||
		sub2.Plan != enums.WorkspacePlanPro.String() ||
		sub2.BillingInterval == nil || *sub2.BillingInterval != enums.BillingIntervalMonthly.String() ||
		sub2.PaystackSubscriptionCode == nil || *sub2.PaystackSubscriptionCode != "SUB_early_wh" ||
		sub2.PaystackEmailToken == nil || *sub2.PaystackEmailToken != "tok_early_wh" {
		t.Fatalf("expected active pro/monthly preserving SUB_early_wh:tok_early_wh after webhook, got %+v", sub2)
	}

	mu.Lock()
	gotDisabled := append([]string(nil), disabledCalls...)
	mu.Unlock()
	if len(gotDisabled) != 0 {
		t.Fatalf("expected DisableSubscription not called for early subscription.create links, got %v", gotDisabled)
	}
}

func TestBillingEarlySubscriptionCreateDuringPlanChangeCorrelatesOnActivation(t *testing.T) {
	var (
		mu            sync.Mutex
		disabledCalls []string
		lastInitRef   string
		initTeamByRef = map[string]int64{}
		verifyPaidAt  time.Time
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/transaction/initialize":
			var req services.PaystackInitializeRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			var tid int64
			if v, ok := req.Metadata["team_id"].(float64); ok {
				tid = int64(v)
			}
			mu.Lock()
			lastInitRef = req.Reference
			initTeamByRef[req.Reference] = tid
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": true,
				"data": map[string]any{
					"authorization_url": "https://checkout.paystack.com/" + req.Reference,
					"access_code":       "acc_" + req.Reference,
					"reference":         req.Reference,
				},
			})
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/transaction/verify/"):
			ref := strings.TrimPrefix(r.URL.Path, "/transaction/verify/")
			mu.Lock()
			tid := initTeamByRef[ref]
			paidAt := verifyPaidAt
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": true,
				"data": map[string]any{
					"id":           81001,
					"status":       "success",
					"reference":    ref,
					"amount":       4500000,
					"currency":     "NGN",
					"paid_at":      paidAt.Format(time.RFC3339),
					"plan":         "PLN_investor_monthly",
					"customer":     map[string]any{"customer_code": "CUS_plan_chg", "email": "chg-cb@farmwell.test"},
					"subscription": map[string]any{},
					"metadata": map[string]any{
						"team_id":          tid,
						"plan":             "investor",
						"billing_interval": "monthly",
					},
				},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/subscription/SUB_new/manage/link":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": true,
				"data":   map[string]any{"link": "https://paystack.com/manage/subscriptions/tok_new"},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/subscription/disable":
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			disabledCalls = append(disabledCalls, body["code"]+":"+body["token"])
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{"status": true})
		default:
			http.Error(w, "unexpected path: "+r.URL.Path, http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := billingNewClient(t, map[string]string{"PAYSTACK_BASE_URL": srv.URL})
	now := date.Now(client.Context()).UTC()
	monthly := enums.BillingIntervalMonthly.String()
	oldStart := now.Add(-15 * 24 * time.Hour)
	oldEnd := now.Add(15 * 24 * time.Hour)

	sendModern := func(body []byte) {
		t.Helper()
		sig := billingModernSignature(body, billingTestWebhookSecret, date.Now(client.Context()).UTC().Unix())
		client.WithHeader("Paystack-Signature", sig).
			PostBody("/webhooks/paystack", "application/json", body).
			AssertOK()
	}

	// Case 1: callback activation after early subscription.create during plan change.
	owner1 := client.Create(factories.User)
	team1, _ := billingSeedWorkspace(t, client, "Plan Change CB", "plan-change-cb", enums.WorkspacePlanPro, owner1)
	oldCust1, oldCode1, oldTok1, oldPlan1 := "CUS_plan_chg", "SUB_old", "tok_old", "PLN_pro_monthly"
	email1 := "chg-cb@farmwell.test"
	sub1Seed := models.WorkspaceSubscription{
		TeamID:                   team1.ID,
		Plan:                     enums.WorkspacePlanPro.String(),
		BillingInterval:          &monthly,
		Status:                   enums.SubscriptionStatusActive.String(),
		PaystackCustomerCode:     &oldCust1,
		PaystackSubscriptionCode: &oldCode1,
		PaystackEmailToken:       &oldTok1,
		PaystackPlanCode:         &oldPlan1,
		BillingEmail:             &email1,
		CurrentPeriodStart:       &oldStart,
		CurrentPeriodEnd:         &oldEnd,
	}
	if err := model.Create(client.Context(), &sub1Seed); err != nil {
		t.Fatal(err)
	}

	checkout1 := billingInertiaClient(client.ActingAs(&owner1)).
		Post(middleware.TeamPath(team1.Slug, "billing/checkout"), url.Values{
			"plan":     {"investor"},
			"interval": {"monthly"},
			"email":    {email1},
		})
	checkout1.AssertStatus(http.StatusConflict)
	mu.Lock()
	ref1 := lastInitRef
	mu.Unlock()

	sendModern([]byte(fmt.Sprintf(`{
		"event": "subscription.create",
		"data": {
			"subscription_code": "SUB_new",
			"email_token": "tok_new",
			"next_payment_date": "%s",
			"customer": {"customer_code": "CUS_plan_chg", "email": "%s"},
			"plan": {"plan_code": "PLN_investor_monthly"}
		}
	}`, now.Add(30*24*time.Hour).Format(time.RFC3339), email1)))

	sub1Mid, err := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", team1.ID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if sub1Mid.PaystackSubscriptionCode == nil || *sub1Mid.PaystackSubscriptionCode != "SUB_old" {
		t.Fatalf("expected SUB_old still on workspace before activation, got %+v", sub1Mid)
	}
	ev1Mid, err := model.Query[models.BillingWebhookEvent]().WhereEq("event_type", "subscription.create").First(client.Context())
	if err != nil || ev1Mid.ProcessedAt != nil {
		t.Fatalf("expected early subscription.create preserved with processed_at=nil, got ev=%+v err=%v", ev1Mid, err)
	}

	mu.Lock()
	verifyPaidAt = now
	mu.Unlock()
	client.ActingAs(&owner1).
		Get(middleware.TeamPath(team1.Slug, "billing/callback") + "?reference=" + url.QueryEscape(ref1)).
		AssertRedirect(middleware.TeamPath(team1.Slug, "billing"))

	sub1After, err := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", team1.ID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if sub1After.Status != enums.SubscriptionStatusActive.String() ||
		sub1After.Plan != enums.WorkspacePlanInvestor.String() ||
		sub1After.PaystackSubscriptionCode == nil || *sub1After.PaystackSubscriptionCode != "SUB_new" ||
		sub1After.PaystackEmailToken == nil || *sub1After.PaystackEmailToken != "tok_new" {
		t.Fatalf("expected active investor with SUB_new:tok_new correlated, got %+v", sub1After)
	}
	ev1After, err := model.Query[models.BillingWebhookEvent]().WhereEq("id", ev1Mid.ID).First(client.Context())
	if err != nil || ev1After.ProcessedAt == nil {
		t.Fatalf("expected subscription.create event marked processed after correlation, got ev=%+v err=%v", ev1After, err)
	}
	cleanup1, err := model.Query[models.BillingSubscriptionCleanup]().WhereEq("paystack_subscription_code", "SUB_old").First(client.Context())
	if err != nil || cleanup1.CompletedAt == nil {
		t.Fatalf("expected SUB_old cleanup completed, got %+v err=%v", cleanup1, err)
	}

	// Manage link and cancel both work with correlated SUB_new.
	manageRes := billingInertiaClient(client.ActingAs(&owner1)).
		Post(middleware.TeamPath(team1.Slug, "billing/manage-link"), url.Values{})
	manageRes.AssertStatus(http.StatusConflict)
	if loc := manageRes.Header.Get("X-Inertia-Location"); loc != "https://paystack.com/manage/subscriptions/tok_new" {
		t.Fatalf("unexpected manage-link header: %q", loc)
	}
	client.ActingAs(&owner1).
		Post(middleware.TeamPath(team1.Slug, "billing/cancel"), url.Values{}).
		AssertRedirect(middleware.TeamPath(team1.Slug, "billing"))

	mu.Lock()
	gotCalls1 := append([]string(nil), disabledCalls...)
	mu.Unlock()
	if len(gotCalls1) != 2 || gotCalls1[0] != "SUB_old:tok_old" || gotCalls1[1] != "SUB_new:tok_new" {
		t.Fatalf("expected [SUB_old:tok_old, SUB_new:tok_new] disabled, got %v", gotCalls1)
	}

	// Case 2: charge.success webhook activation after early subscription.create during plan change.
	owner2 := client.Create(factories.User)
	team2, _ := billingSeedWorkspace(t, client, "Plan Change WH", "plan-change-wh", enums.WorkspacePlanPro, owner2)
	oldCust2, oldCode2, oldTok2, oldPlan2 := "CUS_plan_chg_wh", "SUB_old_2", "tok_old_2", "PLN_pro_monthly"
	email2 := "chg-wh@farmwell.test"
	sub2Seed := models.WorkspaceSubscription{
		TeamID:                   team2.ID,
		Plan:                     enums.WorkspacePlanPro.String(),
		BillingInterval:          &monthly,
		Status:                   enums.SubscriptionStatusActive.String(),
		PaystackCustomerCode:     &oldCust2,
		PaystackSubscriptionCode: &oldCode2,
		PaystackEmailToken:       &oldTok2,
		PaystackPlanCode:         &oldPlan2,
		BillingEmail:             &email2,
		CurrentPeriodStart:       &oldStart,
		CurrentPeriodEnd:         &oldEnd,
	}
	if err := model.Create(client.Context(), &sub2Seed); err != nil {
		t.Fatal(err)
	}

	checkout2 := billingInertiaClient(client.ActingAs(&owner2)).
		Post(middleware.TeamPath(team2.Slug, "billing/checkout"), url.Values{
			"plan":     {"investor"},
			"interval": {"monthly"},
			"email":    {email2},
		})
	checkout2.AssertStatus(http.StatusConflict)
	mu.Lock()
	ref2 := lastInitRef
	mu.Unlock()

	sendModern([]byte(fmt.Sprintf(`{
		"event": "subscription.create",
		"data": {
			"subscription_code": "SUB_new_2",
			"email_token": "tok_new_2",
			"next_payment_date": "%s",
			"customer": {"customer_code": "CUS_plan_chg_wh", "email": "%s"},
			"plan": {"plan_code": "PLN_investor_monthly"}
		}
	}`, now.Add(30*24*time.Hour).Format(time.RFC3339), email2)))

	sendModern([]byte(fmt.Sprintf(`{
		"event": "charge.success",
		"data": {
			"id": 81002,
			"reference": "%s",
			"amount": 4500000,
			"currency": "NGN",
			"paid_at": "%s",
			"plan": "PLN_investor_monthly",
			"customer": {"customer_code": "CUS_plan_chg_wh", "email": "%s"},
			"metadata": {"team_id": %d, "plan": "investor", "billing_interval": "monthly"}
		}
	}`, ref2, now.Format(time.RFC3339), email2, team2.ID)))

	sub2After, err := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", team2.ID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if sub2After.Status != enums.SubscriptionStatusActive.String() ||
		sub2After.Plan != enums.WorkspacePlanInvestor.String() ||
		sub2After.PaystackSubscriptionCode == nil || *sub2After.PaystackSubscriptionCode != "SUB_new_2" ||
		sub2After.PaystackEmailToken == nil || *sub2After.PaystackEmailToken != "tok_new_2" {
		t.Fatalf("expected active investor with SUB_new_2:tok_new_2 correlated on webhook, got %+v", sub2After)
	}
	cleanup2, err := model.Query[models.BillingSubscriptionCleanup]().WhereEq("paystack_subscription_code", "SUB_old_2").First(client.Context())
	if err != nil || cleanup2.CompletedAt == nil {
		t.Fatalf("expected SUB_old_2 cleanup completed, got %+v err=%v", cleanup2, err)
	}
}

func TestBillingSupersededSubscriptionCleanupPersistedAndRetried(t *testing.T) {
	var (
		mu            sync.Mutex
		disableCalls  []string
		disableStatus = http.StatusServiceUnavailable
		teamID        int64
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/subscription/disable":
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			disableCalls = append(disableCalls, body["code"]+":"+body["token"])
			status := disableStatus
			disableStatus = http.StatusOK
			mu.Unlock()
			w.WriteHeader(status)
			if status == http.StatusOK {
				_ = json.NewEncoder(w).Encode(map[string]any{"status": true})
			} else {
				_ = json.NewEncoder(w).Encode(map[string]any{"status": false, "message": "temporary outage"})
			}
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/transaction/verify/"):
			ref := strings.TrimPrefix(r.URL.Path, "/transaction/verify/")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": true,
				"data": map[string]any{
					"id":        82001,
					"status":    "success",
					"reference": ref,
					"amount":    4500000,
					"currency":  "NGN",
					"paid_at":   "2026-12-27T11:00:00Z",
					"plan":      "PLN_investor_monthly",
					"customer":  map[string]any{"customer_code": "CUS_retry", "email": "retry@farmwell.test"},
					"subscription": map[string]any{
						"subscription_code": "SUB_new_retry",
						"email_token":       "tok_new_retry",
					},
					"metadata": map[string]any{
						"team_id":          teamID,
						"plan":             "investor",
						"billing_interval": "monthly",
					},
				},
			})
		default:
			http.Error(w, "unexpected path", http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := billingNewClient(t, map[string]string{"PAYSTACK_BASE_URL": srv.URL})
	owner := client.Create(factories.User)
	team, _ := billingSeedWorkspace(t, client, "Retry Cleanup Farm", "retry-cleanup-farm", enums.WorkspacePlanPro, owner)
	teamID = team.ID

	now := date.Now(client.Context()).UTC()
	monthly := enums.BillingIntervalMonthly.String()
	oldCust, oldCode, oldTok, oldPlan := "CUS_retry", "SUB_old_retry", "tok_old_retry", "PLN_pro_monthly"
	oldStart := now.Add(-15 * 24 * time.Hour)
	oldEnd := now.Add(15 * 24 * time.Hour)
	oldSub := models.WorkspaceSubscription{
		TeamID:                   team.ID,
		Plan:                     enums.WorkspacePlanPro.String(),
		BillingInterval:          &monthly,
		Status:                   enums.SubscriptionStatusActive.String(),
		PaystackCustomerCode:     &oldCust,
		PaystackSubscriptionCode: &oldCode,
		PaystackEmailToken:       &oldTok,
		PaystackPlanCode:         &oldPlan,
		CurrentPeriodStart:       &oldStart,
		CurrentPeriodEnd:         &oldEnd,
	}
	if err := model.Create(client.Context(), &oldSub); err != nil {
		t.Fatal(err)
	}

	// Activate Investor upgrade; first DisableSubscription returns 503.
	client.ActingAs(&owner).
		Get(middleware.TeamPath(team.Slug, "billing/callback") + "?reference=fw-retry-upgrade-1").
		AssertRedirect(middleware.TeamPath(team.Slug, "billing"))

	sub, err := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", team.ID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if sub.Plan != enums.WorkspacePlanInvestor.String() || sub.PaystackSubscriptionCode == nil || *sub.PaystackSubscriptionCode != "SUB_new_retry" {
		t.Fatalf("expected upgrade to succeed on investor/SUB_new_retry, got %+v", sub)
	}

	cleanup, err := model.Query[models.BillingSubscriptionCleanup]().WhereEq("paystack_subscription_code", "SUB_old_retry").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if cleanup.CompletedAt != nil || cleanup.Attempts != 1 || cleanup.LastError == nil || *cleanup.LastError == "" {
		t.Fatalf("expected pending cleanup with attempts=1 and error recorded, got %+v", cleanup)
	}

	// Reconciliation retries and completes cleanup.
	res1, err := billingactions.ReconcileSubscriptions(client.Context())
	if err != nil {
		t.Fatalf("ReconcileSubscriptions pass 1: %v", err)
	}
	if res1.CleanedUpSubscriptions != 1 {
		t.Fatalf("expected CleanedUpSubscriptions=1, got %+v", res1)
	}
	cleanup, err = model.Query[models.BillingSubscriptionCleanup]().WhereEq("id", cleanup.ID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if cleanup.CompletedAt == nil || cleanup.Attempts != 2 || cleanup.LastError != nil {
		t.Fatalf("expected completed cleanup with attempts=2 and last_error=nil, got %+v", cleanup)
	}

	// Second reconciliation pass is a no-op.
	res2, err := billingactions.ReconcileSubscriptions(client.Context())
	if err != nil {
		t.Fatalf("ReconcileSubscriptions pass 2: %v", err)
	}
	if res2.CleanedUpSubscriptions != 0 {
		t.Fatalf("expected CleanedUpSubscriptions=0 on second pass, got %+v", res2)
	}
	mu.Lock()
	gotCalls := append([]string(nil), disableCalls...)
	mu.Unlock()
	if len(gotCalls) != 2 || gotCalls[0] != "SUB_old_retry:tok_old_retry" || gotCalls[1] != "SUB_old_retry:tok_old_retry" {
		t.Fatalf("expected exactly 2 disable calls for SUB_old_retry:tok_old_retry, got %v", gotCalls)
	}
}

func TestBillingUnfinishedWebhookEventRetriedInsteadOfSkippedAsDuplicate(t *testing.T) {
	client := billingNewClient(t, nil)
	owner := client.Create(factories.User)
	team, _ := billingSeedWorkspace(t, client, "Unfinished WH Farm", "unfinished-wh-farm", enums.WorkspacePlanStarter, owner)

	now := date.Now(client.Context()).UTC()
	body := []byte(fmt.Sprintf(`{
		"event": "charge.success",
		"data": {
			"id": 99881,
			"reference": "fw-unfinished-1",
			"amount": 1500000,
			"currency": "NGN",
			"paid_at": "%s",
			"plan": "PLN_pro_monthly",
			"customer": {"customer_code": "CUS_unfin", "email": "unfin@farmwell.test"},
			"metadata": {"team_id": %d, "plan": "pro", "billing_interval": "monthly"}
		}
	}`, now.Format(time.RFC3339), team.ID))

	// Simulate a crash after inserting billing_webhook_events with processed_at = NULL.
	if err := db.Table("billing_webhook_events").Insert(client.Context(), db.Values{
		"event_key":  "charge.success:99881:fw-unfinished-1::",
		"event_type": "charge.success",
		"reference":  "fw-unfinished-1",
		"payload":    string(body),
		"created_at": now,
		"updated_at": now,
	}); err != nil {
		t.Fatal(err)
	}

	sig := billingModernSignature(body, billingTestWebhookSecret, now.Unix())
	client.WithHeader("Paystack-Signature", sig).
		PostBody("/webhooks/paystack", "application/json", body).
		AssertOK().
		AssertJSONPath("status", "ok")

	ent, err := teamactions.ResolveWorkspaceEntitlement(client.Context(), &team)
	if err != nil || ent.Status != "active" || ent.EffectivePlan != enums.WorkspacePlanPro {
		t.Fatalf("expected active pro after retrying unfinished webhook event, got %+v err=%v", ent, err)
	}
	ev, err := model.Query[models.BillingWebhookEvent]().WhereEq("event_key", "charge.success:99881:fw-unfinished-1::").First(client.Context())
	if err != nil || ev.ProcessedAt == nil {
		t.Fatalf("expected processed_at populated after retry, got ev=%+v err=%v", ev, err)
	}

	// Subsequent redelivery is now deduplicated.
	client.WithHeader("Paystack-Signature", sig).
		PostBody("/webhooks/paystack", "application/json", body).
		AssertOK().
		AssertJSONPath("status", "duplicate")
}

func TestBillingCancelRequiresRemoteDisableForPaystackSubscriptions(t *testing.T) {
	// Case 1: missing email token fails closed without altering local subscription state.
	client := billingNewClient(t, nil)
	owner1 := client.Create(factories.User)
	team1, _ := billingSeedWorkspace(t, client, "No Token Farm", "no-token-farm", enums.WorkspacePlanPro, owner1)
	monthly := enums.BillingIntervalMonthly.String()
	now := date.Now(client.Context()).UTC()
	periodEnd := now.Add(20 * 24 * time.Hour)
	subCode1, cust1, plan1 := "SUB_no_tok", "CUS_no_tok", "PLN_pro_monthly"
	sub1 := models.WorkspaceSubscription{
		TeamID:                   team1.ID,
		Plan:                     enums.WorkspacePlanPro.String(),
		BillingInterval:          &monthly,
		Status:                   enums.SubscriptionStatusActive.String(),
		PaystackCustomerCode:     &cust1,
		PaystackSubscriptionCode: &subCode1,
		PaystackPlanCode:         &plan1,
		CurrentPeriodEnd:         &periodEnd,
	}
	if err := model.Create(client.Context(), &sub1); err != nil {
		t.Fatal(err)
	}

	if _, err := billingactions.CancelSubscription(client.Context(), &team1, &owner1); !errors.Is(err, billingactions.ErrCancellationCredentialsMissing) {
		t.Fatalf("expected ErrCancellationCredentialsMissing, got %v", err)
	}
	got1, err := model.Query[models.WorkspaceSubscription]().WhereEq("id", sub1.ID).First(client.Context())
	if err != nil || got1.Status != enums.SubscriptionStatusActive.String() || got1.CanceledAt != nil {
		t.Fatalf("expected sub1 unchanged after missing token error, got %+v err=%v", got1, err)
	}

	client.ActingAs(&owner1).
		Post(middleware.TeamPath(team1.Slug, "billing/cancel"), url.Values{}).
		AssertRedirect(middleware.TeamPath(team1.Slug, "billing"))
	got1, err = model.Query[models.WorkspaceSubscription]().WhereEq("id", sub1.ID).First(client.Context())
	if err != nil || got1.Status != enums.SubscriptionStatusActive.String() || got1.CanceledAt != nil {
		t.Fatalf("expected POST billing/cancel to keep sub1 active when token missing, got %+v err=%v", got1, err)
	}

	// Case 2: local trial without Paystack billing cancels locally cleanly.
	owner3 := client.Create(factories.User)
	team3, _ := billingSeedWorkspace(t, client, "Local Trial Farm", "local-trial-farm", enums.WorkspacePlanStarter, owner3)
	trialPlan := enums.WorkspacePlanInvestor.String()
	trialStart := now.Add(-2 * 24 * time.Hour)
	trialEnd := now.Add(58 * 24 * time.Hour)
	sub3 := models.WorkspaceSubscription{
		TeamID:         team3.ID,
		Plan:           trialPlan,
		Status:         enums.SubscriptionStatusTrialing.String(),
		TrialPlan:      &trialPlan,
		TrialStartedAt: &trialStart,
		TrialEndsAt:    &trialEnd,
	}
	if err := model.Create(client.Context(), &sub3); err != nil {
		t.Fatal(err)
	}
	client.ActingAs(&owner3).
		Post(middleware.TeamPath(team3.Slug, "billing/cancel"), url.Values{}).
		AssertRedirect(middleware.TeamPath(team3.Slug, "billing"))
	got3, err := model.Query[models.WorkspaceSubscription]().WhereEq("id", sub3.ID).First(client.Context())
	if err != nil || got3.Status != enums.SubscriptionStatusCanceled.String() || got3.CanceledAt == nil {
		t.Fatalf("expected local trial canceled cleanly, got %+v err=%v", got3, err)
	}
	ent3, err := teamactions.ResolveWorkspaceEntitlement(client.Context(), &team3)
	if err != nil || ent3.EffectivePlan != enums.WorkspacePlanStarter {
		t.Fatalf("expected starter fallback after canceling trial, got %+v err=%v", ent3, err)
	}

	// Case 3: Paystack disabled returns ErrBillingUnavailable without mutating local subscription.
	disabledClient := billingNewClient(t, map[string]string{
		"PAYSTACK_SECRET_KEY": "",
	})
	owner2 := disabledClient.Create(factories.User)
	team2, _ := billingSeedWorkspace(t, disabledClient, "Disabled Paystack Farm", "disabled-paystack-farm", enums.WorkspacePlanPro, owner2)
	subCode2, tok2, cust2, plan2 := "SUB_tok", "tok_valid", "CUS_tok", "PLN_pro_monthly"
	now2 := date.Now(disabledClient.Context()).UTC()
	periodEnd2 := now2.Add(20 * 24 * time.Hour)
	sub2 := models.WorkspaceSubscription{
		TeamID:                   team2.ID,
		Plan:                     enums.WorkspacePlanPro.String(),
		BillingInterval:          &monthly,
		Status:                   enums.SubscriptionStatusActive.String(),
		PaystackCustomerCode:     &cust2,
		PaystackSubscriptionCode: &subCode2,
		PaystackEmailToken:       &tok2,
		PaystackPlanCode:         &plan2,
		CurrentPeriodEnd:         &periodEnd2,
	}
	if err := model.Create(disabledClient.Context(), &sub2); err != nil {
		t.Fatal(err)
	}

	if _, err := billingactions.CancelSubscription(disabledClient.Context(), &team2, &owner2); !errors.Is(err, billingactions.ErrBillingUnavailable) {
		t.Fatalf("expected ErrBillingUnavailable when Paystack disabled, got %v", err)
	}
	got2, err := model.Query[models.WorkspaceSubscription]().WhereEq("id", sub2.ID).First(disabledClient.Context())
	if err != nil || got2.Status != enums.SubscriptionStatusActive.String() || got2.CanceledAt != nil {
		t.Fatalf("expected sub2 unchanged when Paystack disabled, got %+v err=%v", got2, err)
	}
}

func TestBillingStaleInvoicePaymentFailedIgnoredAfterRenewal(t *testing.T) {
	client := billingNewClient(t, nil)
	owner := client.Create(factories.User)
	team, _ := billingSeedWorkspace(t, client, "Recovered Invoice Farm", "recovered-invoice-farm", enums.WorkspacePlanPro, owner)

	now := date.Now(client.Context()).UTC().Truncate(time.Second)
	monthly := enums.BillingIntervalMonthly.String()
	cust, subCode, planCode := "CUS_rec_inv", "SUB_rec_inv", "PLN_pro_monthly"
	periodEnd := now.AddDate(0, 1, 0)
	sub := models.WorkspaceSubscription{
		TeamID:                   team.ID,
		Plan:                     enums.WorkspacePlanPro.String(),
		BillingInterval:          &monthly,
		Status:                   enums.SubscriptionStatusActive.String(),
		PaystackCustomerCode:     &cust,
		PaystackSubscriptionCode: &subCode,
		PaystackPlanCode:         &planCode,
		CurrentPeriodStart:       &now,
		CurrentPeriodEnd:         &periodEnd,
	}
	if err := model.Create(client.Context(), &sub); err != nil {
		t.Fatal(err)
	}
	renewTx := models.BillingTransaction{
		TeamID:          team.ID,
		UserID:          &owner.ID,
		Reference:       "fw-renew-ok",
		Plan:            enums.WorkspacePlanPro.String(),
		BillingInterval: monthly,
		AmountMinor:     1500000,
		Currency:        "NGN",
		Status:          enums.BillingTransactionStatusSucceeded.String(),
		PaidAt:          &now,
	}
	if err := model.Create(client.Context(), &renewTx); err != nil {
		t.Fatal(err)
	}

	sendModern := func(body []byte) {
		t.Helper()
		sig := billingModernSignature(body, billingTestWebhookSecret, date.Now(client.Context()).UTC().Unix())
		client.WithHeader("Paystack-Signature", sig).
			PostBody("/webhooks/paystack", "application/json", body).
			AssertOK()
	}

	stalePayloads := [][]byte{
		[]byte(fmt.Sprintf(`{
			"event": "invoice.payment_failed",
			"data": {
				"invoice_code": "INV_stale_time",
				"created_at": "%s",
				"period_start": "%s",
				"subscription": {"subscription_code": "SUB_rec_inv"},
				"customer": {"customer_code": "CUS_rec_inv"}
			}
		}`, now.Add(-time.Hour).Format(time.RFC3339), now.Add(-2*time.Hour).Format(time.RFC3339))),
		[]byte(fmt.Sprintf(`{
			"event": "invoice.payment_failed",
			"data": {
				"invoice_code": "INV_stale_period",
				"period_end": "%s",
				"subscription": {"subscription_code": "SUB_rec_inv"},
				"customer": {"customer_code": "CUS_rec_inv"}
			}
		}`, now.Add(20*24*time.Hour).Format(time.RFC3339))),
		[]byte(fmt.Sprintf(`{
			"event": "invoice.payment_failed",
			"data": {
				"invoice_code": "INV_stale_next",
				"subscription": {"subscription_code": "SUB_rec_inv", "next_payment_date": "%s"},
				"customer": {"customer_code": "CUS_rec_inv"}
			}
		}`, now.Add(-time.Minute).Format(time.RFC3339))),
		[]byte(`{
			"event": "invoice.payment_failed",
			"data": {
				"invoice_code": "INV_stale_ref",
				"transaction": {"reference": "fw-renew-ok"},
				"subscription": {"subscription_code": "SUB_rec_inv"},
				"customer": {"customer_code": "CUS_rec_inv"}
			}
		}`),
		[]byte(`{
			"event": "invoice.payment_failed",
			"data": {
				"invoice_code": "INV_stale_paid",
				"paid": true,
				"subscription": {"subscription_code": "SUB_rec_inv"},
				"customer": {"customer_code": "CUS_rec_inv"}
			}
		}`),
	}

	for _, payload := range stalePayloads {
		sendModern(payload)
	}

	reloaded, err := model.Query[models.WorkspaceSubscription]().WhereEq("id", sub.ID).First(client.Context())
	if err != nil || reloaded.Status != enums.SubscriptionStatusActive.String() {
		t.Fatalf("expected active subscription after stale invoice failures, got %+v err=%v", reloaded, err)
	}
	if n, err := db.Table("workspace_notifications").Where("team_id", "=", team.ID).Where("kind", "=", "billing.past_due").Count(client.Context()); err != nil || n != 0 {
		t.Fatalf("expected 0 billing.past_due notifications, got count=%d err=%v", n, err)
	}
	if n, err := db.Table("audit_events").Where("team_id", "=", team.ID).Where("action", "=", "billing.payment_failed").Count(client.Context()); err != nil || n != 0 {
		t.Fatalf("expected 0 billing.payment_failed audit events, got count=%d err=%v", n, err)
	}

	// Genuine next-cycle invoice.payment_failed transitions to past_due and notifies admins.
	sendModern([]byte(fmt.Sprintf(`{
		"event": "invoice.payment_failed",
		"data": {
			"invoice_code": "INV_genuine_next",
			"created_at": "%s",
			"period_start": "%s",
			"period_end": "%s",
			"paid": false,
			"subscription": {"subscription_code": "SUB_rec_inv"},
			"customer": {"customer_code": "CUS_rec_inv"}
		}
	}`, periodEnd.Format(time.RFC3339), periodEnd.Format(time.RFC3339), periodEnd.AddDate(0, 1, 0).Format(time.RFC3339))))

	reloaded, err = model.Query[models.WorkspaceSubscription]().WhereEq("id", sub.ID).First(client.Context())
	if err != nil || reloaded.Status != enums.SubscriptionStatusPastDue.String() {
		t.Fatalf("expected past_due after genuine next-cycle failure, got %+v err=%v", reloaded, err)
	}
	client.AssertDatabaseHas("workspace_notifications", db.Values{
		"team_id": team.ID,
		"user_id": owner.ID,
		"kind":    "billing.past_due",
	})
}

func TestBillingSupersededSubscriptionChargeIgnoredAndRetried(t *testing.T) {
	var (
		mu            sync.Mutex
		disableCalls  []string
		disableStatus = http.StatusServiceUnavailable
		teamID        int64
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/subscription/disable":
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			disableCalls = append(disableCalls, body["code"]+":"+body["token"])
			status := disableStatus
			disableStatus = http.StatusOK
			mu.Unlock()
			w.WriteHeader(status)
			if status == http.StatusOK {
				_ = json.NewEncoder(w).Encode(map[string]any{"status": true})
			} else {
				_ = json.NewEncoder(w).Encode(map[string]any{"status": false, "message": "temporary outage"})
			}
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/transaction/verify/"):
			ref := strings.TrimPrefix(r.URL.Path, "/transaction/verify/")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": true,
				"data": map[string]any{
					"id":        94001,
					"status":    "success",
					"reference": ref,
					"amount":    4500000,
					"currency":  "NGN",
					"paid_at":   "2026-12-27T11:00:00Z",
					"plan":      "PLN_investor_monthly",
					"customer":  map[string]any{"customer_code": "CUS_sup", "email": "sup@farmwell.test"},
					"subscription": map[string]any{
						"subscription_code": "SUB_new_sup",
						"email_token":       "tok_new_sup",
					},
					"metadata": map[string]any{
						"team_id":          teamID,
						"plan":             "investor",
						"billing_interval": "monthly",
					},
				},
			})
		default:
			http.Error(w, "unexpected path", http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := billingNewClient(t, map[string]string{"PAYSTACK_BASE_URL": srv.URL})
	owner := client.Create(factories.User)
	team, _ := billingSeedWorkspace(t, client, "Superseded Charge Farm", "superseded-charge-farm", enums.WorkspacePlanPro, owner)
	teamID = team.ID

	now := date.Now(client.Context()).UTC()
	monthly := enums.BillingIntervalMonthly.String()
	oldCust, oldCode, oldTok, oldPlan := "CUS_sup", "SUB_old_sup", "tok_old_sup", "PLN_pro_monthly"
	oldStart := now.Add(-15 * 24 * time.Hour)
	oldEnd := now.Add(15 * 24 * time.Hour)
	oldSub := models.WorkspaceSubscription{
		TeamID:                   team.ID,
		Plan:                     enums.WorkspacePlanPro.String(),
		BillingInterval:          &monthly,
		Status:                   enums.SubscriptionStatusActive.String(),
		PaystackCustomerCode:     &oldCust,
		PaystackSubscriptionCode: &oldCode,
		PaystackEmailToken:       &oldTok,
		PaystackPlanCode:         &oldPlan,
		CurrentPeriodStart:       &oldStart,
		CurrentPeriodEnd:         &oldEnd,
	}
	if err := model.Create(client.Context(), &oldSub); err != nil {
		t.Fatal(err)
	}

	// Upgrade to Investor monthly; first DisableSubscription returns 503.
	client.ActingAs(&owner).
		Get(middleware.TeamPath(team.Slug, "billing/callback") + "?reference=fw-sup-upgrade-1").
		AssertRedirect(middleware.TeamPath(team.Slug, "billing"))

	cleanup, err := model.Query[models.BillingSubscriptionCleanup]().WhereEq("paystack_subscription_code", "SUB_old_sup").First(client.Context())
	if err != nil || cleanup.CompletedAt != nil || cleanup.Attempts != 1 {
		t.Fatalf("expected pending cleanup for SUB_old_sup with attempts=1, got %+v err=%v", cleanup, err)
	}

	// Newer charge.success from superseded SUB_old_sup must not overwrite SUB_new_sup; it triggers retry cleanup.
	body := []byte(fmt.Sprintf(`{
		"event": "charge.success",
		"data": {
			"id": 94002,
			"reference": "fw-sup-old-charge",
			"amount": 1500000,
			"currency": "NGN",
			"paid_at": "%s",
			"plan": "PLN_pro_monthly",
			"customer": {"customer_code": "CUS_sup", "email": "sup@farmwell.test"},
			"subscription": {"subscription_code": "SUB_old_sup", "email_token": "tok_old_sup"},
			"metadata": {"team_id": %d, "plan": "pro", "billing_interval": "monthly"}
		}
	}`, now.Add(time.Hour).Format(time.RFC3339), team.ID))
	sig := billingModernSignature(body, billingTestWebhookSecret, now.Unix())
	client.WithHeader("Paystack-Signature", sig).
		PostBody("/webhooks/paystack", "application/json", body).
		AssertOK()

	sub, err := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", team.ID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if sub.Status != enums.SubscriptionStatusActive.String() ||
		sub.Plan != enums.WorkspacePlanInvestor.String() ||
		sub.PaystackSubscriptionCode == nil || *sub.PaystackSubscriptionCode != "SUB_new_sup" ||
		sub.PaystackEmailToken == nil || *sub.PaystackEmailToken != "tok_new_sup" {
		t.Fatalf("expected investor/SUB_new_sup untouched after superseded charge, got %+v", sub)
	}
	if n, err := db.Table("billing_subscription_cleanups").Where("paystack_subscription_code", "=", "SUB_new_sup").Count(client.Context()); err != nil || n != 0 {
		t.Fatalf("expected no cleanup row for active SUB_new_sup, got count=%d err=%v", n, err)
	}
	cleanup, err = model.Query[models.BillingSubscriptionCleanup]().WhereEq("id", cleanup.ID).First(client.Context())
	if err != nil || cleanup.CompletedAt == nil || cleanup.Attempts != 2 {
		t.Fatalf("expected SUB_old_sup cleanup retried and completed (attempts=2), got %+v err=%v", cleanup, err)
	}
	mu.Lock()
	gotCalls := append([]string(nil), disableCalls...)
	mu.Unlock()
	if len(gotCalls) != 2 || gotCalls[0] != "SUB_old_sup:tok_old_sup" || gotCalls[1] != "SUB_old_sup:tok_old_sup" {
		t.Fatalf("expected 2 disable calls for SUB_old_sup:tok_old_sup, got %v", gotCalls)
	}
}

func TestBillingWebhookValidatesAmountAndCurrencyBeforeActivation(t *testing.T) {
	client := billingNewClient(t, nil)
	owner := client.Create(factories.User)
	team, _ := billingSeedWorkspace(t, client, "Amount Check Farm", "amount-check-farm", enums.WorkspacePlanStarter, owner)

	pendingTx := models.BillingTransaction{
		TeamID:          team.ID,
		UserID:          &owner.ID,
		Reference:       "fw-underpay-1",
		Plan:            enums.WorkspacePlanPro.String(),
		BillingInterval: enums.BillingIntervalMonthly.String(),
		AmountMinor:     1500000,
		Currency:        "NGN",
		Status:          enums.BillingTransactionStatusPending.String(),
	}
	if err := model.Create(client.Context(), &pendingTx); err != nil {
		t.Fatal(err)
	}

	now := date.Now(client.Context()).UTC()
	sendCharge := func(id int, amount int64, currency string) {
		t.Helper()
		body := []byte(fmt.Sprintf(`{
			"event": "charge.success",
			"data": {
				"id": %d,
				"reference": "fw-underpay-1",
				"amount": %d,
				"currency": "%s",
				"paid_at": "%s",
				"plan": "PLN_pro_monthly",
				"customer": {"customer_code": "CUS_amt", "email": "amt@farmwell.test"},
				"metadata": {"team_id": %d, "plan": "pro", "billing_interval": "monthly"}
			}
		}`, id, amount, currency, now.Format(time.RFC3339), team.ID))
		sig := billingModernSignature(body, billingTestWebhookSecret, now.Unix())
		client.WithHeader("Paystack-Signature", sig).
			PostBody("/webhooks/paystack", "application/json", body).
			AssertOK()
	}

	// Underpayment is rejected without marking tx succeeded or activating Pro.
	sendCharge(95001, 500000, "NGN")
	ent, err := teamactions.ResolveWorkspaceEntitlement(client.Context(), &team)
	if err != nil || ent.EffectivePlan != enums.WorkspacePlanStarter {
		t.Fatalf("expected starter after underpayment webhook, got %+v err=%v", ent, err)
	}
	client.AssertDatabaseHas("billing_transactions", db.Values{
		"reference": "fw-underpay-1",
		"status":    enums.BillingTransactionStatusPending.String(),
	})

	// Wrong currency is rejected without marking tx succeeded or activating Pro.
	sendCharge(95002, 1500000, "USD")
	ent, err = teamactions.ResolveWorkspaceEntitlement(client.Context(), &team)
	if err != nil || ent.EffectivePlan != enums.WorkspacePlanStarter {
		t.Fatalf("expected starter after wrong-currency webhook, got %+v err=%v", ent, err)
	}
	client.AssertDatabaseHas("billing_transactions", db.Values{
		"reference": "fw-underpay-1",
		"status":    enums.BillingTransactionStatusPending.String(),
	})

	// Valid amount and currency succeeds and activates Pro monthly.
	sendCharge(95003, 1500000, "NGN")
	ent, err = teamactions.ResolveWorkspaceEntitlement(client.Context(), &team)
	if err != nil || ent.Status != "active" || ent.EffectivePlan != enums.WorkspacePlanPro {
		t.Fatalf("expected active pro after valid payment webhook, got %+v err=%v", ent, err)
	}
	client.AssertDatabaseHas("billing_transactions", db.Values{
		"reference": "fw-underpay-1",
		"status":    enums.BillingTransactionStatusSucceeded.String(),
	})
}

func TestBillingStarterPendingApprovalCompletesAtQuotaLimit(t *testing.T) {
	client := billingNewClient(t, nil)
	owner := client.Create(factories.User)
	team, membership := billingSeedWorkspace(t, client, "Pending Approval Farm", "pending-approval-farm", enums.WorkspacePlanStarter, owner)

	now := date.Now(client.Context()).UTC()
	convID := "11111111-2222-3333-4444-555555555555"
	ownerUserID := assistant.OwnerForMembership(membership).UserID
	pendingState := `{"agent":"farmwell-assistant","conversation_id":"` + convID + `","messages":[],"pending":[{"call_id":"call_5th","tool_name":"RecordExpenseTool","arguments":{"amount":"100.00"},"message":"Record expense?"}],"step_number":1}`
	if err := db.Table("agent_conversations").Insert(client.Context(), db.Values{
		"id":            convID,
		"user_id":       ownerUserID,
		"agent":         agents.FarmwellAssistantName,
		"title":         "Fifth prompt",
		"pending_state": pendingState,
		"created_at":    now,
		"updated_at":    now,
	}); err != nil {
		t.Fatalf("insert conversation: %v", err)
	}

	// Seed 4 completed + 1 paused assistant prompt so Starter quota is exhausted (5/5).
	for i := 1; i <= 5; i++ {
		status := "completed"
		if i == 5 {
			status = "paused"
		}
		evt := models.AiUsageEvent{
			InvocationID:  fmt.Sprintf("starter-appr-quota-%d", i),
			TeamID:        &team.ID,
			UserID:        &owner.ID,
			Feature:       enums.AiUsageFeatureAssistant.String(),
			AgentClass:    "App\\Ai\\Agents\\FarmwellAssistant",
			Provider:      "gemini",
			ModelName:     "gemini-4-hydrogen",
			Status:        status,
			PricingStatus: "unpriced",
			OccurredAt:    now,
		}
		if err := model.Create(client.Context(), &evt); err != nil {
			t.Fatalf("seed usage event %d: %v", i, err)
		}
	}

	ent, err := teamactions.ResolveWorkspaceEntitlement(client.Context(), &team)
	if err != nil || ent.StarterAIPromptsUsed != 5 || ent.CanUseAssistant {
		t.Fatalf("expected exhausted Starter quota (5/5), got %+v err=%v", ent, err)
	}

	// Seed a user + assistant message so follow-up suggestions exercise the quota guard once pending approvals clear.
	if err := db.Table("agent_conversation_messages").Insert(client.Context(), db.Values{
		"id":              "11111111-2222-3333-4444-555555555556",
		"conversation_id": convID,
		"user_id":         ownerUserID,
		"agent":           agents.FarmwellAssistantName,
		"role":            "user",
		"status":          "completed",
		"content":         "Record an expense for feed",
		"parts":           "[]",
		"meta":            "{}",
		"created_at":      now,
		"updated_at":      now,
	}); err != nil {
		t.Fatalf("insert user message: %v", err)
	}
	if err := db.Table("agent_conversation_messages").Insert(client.Context(), db.Values{
		"id":              "11111111-2222-3333-4444-555555555557",
		"conversation_id": convID,
		"user_id":         ownerUserID,
		"agent":           agents.FarmwellAssistantName,
		"role":            "assistant",
		"status":          "completed",
		"content":         "I prepared that expense entry for your confirmation.",
		"parts":           "[]",
		"meta":            "{}",
		"created_at":      now.Add(time.Second),
		"updated_at":      now.Add(time.Second),
	}); err != nil {
		t.Fatalf("insert assistant message: %v", err)
	}

	// Starting a new prompt is blocked with 403.
	client.ActingAs(&owner).
		PostJSON(middleware.TeamPath(team.Slug, "assistant/messages"), map[string]any{
			"message": "One more prompt",
		}).
		AssertForbidden()

	// History, pending approval cards, conversation list, and rename remain accessible at 5/5.
	assistantWAInertiaGet(client.ActingAs(&owner), middleware.TeamPath(team.Slug, "assistant")).
		AssertOK().
		AssertJSONPath("component", "assistant/Index")

	histRes := client.ActingAs(&owner).
		GetJSON(middleware.TeamPath(team.Slug, "assistant?conversation_id="+convID)).
		AssertOK()
	if !strings.Contains(histRes.Body, "Fifth prompt") || !strings.Contains(histRes.Body, "call_5th") {
		t.Fatalf("expected history JSON to include conversation title and pending approval call_5th, got: %s", histRes.Body)
	}

	listRes := client.ActingAs(&owner).
		GetJSON(middleware.TeamPath(team.Slug, "assistant/conversations")).
		AssertOK()
	if !strings.Contains(listRes.Body, convID) {
		t.Fatalf("expected conversation list to include %s, got: %s", convID, listRes.Body)
	}

	renameRes := client.ActingAs(&owner).
		PatchJSON(middleware.TeamPath(team.Slug, fmt.Sprintf("assistant/conversations/%s", convID)), map[string]any{
			"title": "Fifth prompt (renamed)",
		}).
		AssertOK()
	if !strings.Contains(renameRes.Body, "Fifth prompt (renamed)") {
		t.Fatalf("expected renamed title in response, got: %s", renameRes.Body)
	}

	// Resolving the already-pending approval on the 5th prompt succeeds cleanly.
	fakeAI := aitest.New(client).PreventStrayPrompts()
	aitest.ForAgent(fakeAI, ai.Agent(agents.FarmwellAssistantName),
		aitest.Text("Understood, I cancelled that action."),
	)
	resolveRes := client.ActingAs(&owner).
		PostJSON(middleware.TeamPath(team.Slug, fmt.Sprintf("assistant/conversations/%s/approvals", convID)), map[string]any{
			"decisions": map[string]any{
				"call_5th": map[string]any{"action": "reject", "reason": "Cancelled in test"},
			},
		}).
		AssertOK()
	if !strings.Contains(resolveRes.Body, "[DONE]") {
		t.Fatalf("expected SSE [DONE] from ResolveApprovals, got: %s", resolveRes.Body)
	}

	// Once pending_state is cleared, calling approvals again at quota limit returns 403,
	// while suggestions return an empty list without invoking any AI model.
	if _, err := db.Table("agent_conversations").WhereEq("id", convID).Update(client.Context(), db.Values{
		"pending_state": nil,
	}); err != nil {
		t.Fatalf("clear pending_state: %v", err)
	}
	sugRes := client.ActingAs(&owner).
		GetJSON(middleware.TeamPath(team.Slug, fmt.Sprintf("assistant/conversations/%s/suggestions", convID))).
		AssertOK()
	var sugBody struct {
		Suggestions []string `json:"suggestions"`
	}
	if err := json.Unmarshal([]byte(sugRes.Body), &sugBody); err != nil {
		t.Fatalf("decode suggestions: %v", err)
	}
	if len(sugBody.Suggestions) != 0 {
		t.Fatalf("expected empty suggestions without LLM call at quota limit, got: %#v", sugBody.Suggestions)
	}
	client.ActingAs(&owner).
		PostJSON(middleware.TeamPath(team.Slug, fmt.Sprintf("assistant/conversations/%s/approvals", convID)), map[string]any{
			"decisions": map[string]any{
				"call_5th": map[string]any{"action": "reject", "reason": "Retry"},
			},
		}).
		AssertForbidden()
	client.ActingAs(&owner).
		PostJSON(middleware.TeamPath(team.Slug, "assistant/messages"), map[string]any{
			"message": "Still blocked after resolving approval",
		}).
		AssertForbidden()
}

func TestBillingLocallyExpiredPastDueReplacementEnqueuesCleanup(t *testing.T) {
	var (
		mu             sync.Mutex
		disabledCalls  []string
		lastInitRef    string
		initTeamByRef  = map[string]int64{}
		verifySubByRef = map[string]map[string]any{}
		verifyPaidAt   time.Time
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/transaction/initialize":
			var req services.PaystackInitializeRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			var tid int64
			if v, ok := req.Metadata["team_id"].(float64); ok {
				tid = int64(v)
			}
			mu.Lock()
			lastInitRef = req.Reference
			initTeamByRef[req.Reference] = tid
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": true,
				"data": map[string]any{
					"authorization_url": "https://checkout.paystack.com/" + req.Reference,
					"access_code":       "acc_" + req.Reference,
					"reference":         req.Reference,
				},
			})
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/transaction/verify/"):
			ref := strings.TrimPrefix(r.URL.Path, "/transaction/verify/")
			mu.Lock()
			tid := initTeamByRef[ref]
			paidAt := verifyPaidAt
			subPayload := verifySubByRef[ref]
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": true,
				"data": map[string]any{
					"id":           82001,
					"status":       "success",
					"reference":    ref,
					"amount":       1500000,
					"currency":     "NGN",
					"paid_at":      paidAt.Format(time.RFC3339),
					"plan":         "PLN_pro_monthly",
					"customer":     map[string]any{"customer_code": "CUS_expired_rep", "email": "exp@farmwell.test"},
					"subscription": subPayload,
					"metadata": map[string]any{
						"team_id":          tid,
						"plan":             "pro",
						"billing_interval": "monthly",
					},
				},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/subscription/disable":
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			disabledCalls = append(disabledCalls, body["code"]+":"+body["token"])
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{"status": true})
		default:
			http.Error(w, "unexpected path: "+r.URL.Path, http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := billingNewClient(t, map[string]string{"PAYSTACK_BASE_URL": srv.URL})
	now := date.Now(client.Context()).UTC().Truncate(time.Second)
	monthly := enums.BillingIntervalMonthly.String()

	// Team 1: past_due subscription expired locally (canceled_at = nil) must enqueue remote cleanup on replacement.
	owner1 := client.Create(factories.User)
	team1, _ := billingSeedWorkspace(t, client, "Past Due Expired Farm", "past-due-expired-farm", enums.WorkspacePlanPro, owner1)
	oldCust1, oldCode1, oldTok1, oldPlan1 := "CUS_pd_exp", "SUB_pastdue_old", "tok_pastdue_old", "PLN_pro_monthly"
	email1 := "pd-exp@farmwell.test"
	pdStart := now.Add(-38 * 24 * time.Hour)
	pdEnd := now.Add(-8 * 24 * time.Hour)
	sub1Seed := models.WorkspaceSubscription{
		TeamID:                   team1.ID,
		Plan:                     enums.WorkspacePlanPro.String(),
		BillingInterval:          &monthly,
		Status:                   enums.SubscriptionStatusPastDue.String(),
		PaystackCustomerCode:     &oldCust1,
		PaystackSubscriptionCode: &oldCode1,
		PaystackEmailToken:       &oldTok1,
		PaystackPlanCode:         &oldPlan1,
		BillingEmail:             &email1,
		CurrentPeriodStart:       &pdStart,
		CurrentPeriodEnd:         &pdEnd,
	}
	if err := model.Create(client.Context(), &sub1Seed); err != nil {
		t.Fatal(err)
	}

	// Team 2: non_renewing subscription with confirmed remote cancellation (canceled_at != nil) must not re-disable.
	owner2 := client.Create(factories.User)
	team2, _ := billingSeedWorkspace(t, client, "Non Renewing Expired Farm", "non-renewing-expired-farm", enums.WorkspacePlanPro, owner2)
	oldCust2, oldCode2, oldTok2, oldPlan2 := "CUS_nr_exp", "SUB_nonrenew_old", "tok_nonrenew_old", "PLN_pro_monthly"
	email2 := "nr-exp@farmwell.test"
	nrStart := now.Add(-31 * 24 * time.Hour)
	nrEnd := now.Add(-1 * 24 * time.Hour)
	nrCanceled := now.Add(-10 * 24 * time.Hour)
	sub2Seed := models.WorkspaceSubscription{
		TeamID:                   team2.ID,
		Plan:                     enums.WorkspacePlanPro.String(),
		BillingInterval:          &monthly,
		Status:                   enums.SubscriptionStatusNonRenewing.String(),
		PaystackCustomerCode:     &oldCust2,
		PaystackSubscriptionCode: &oldCode2,
		PaystackEmailToken:       &oldTok2,
		PaystackPlanCode:         &oldPlan2,
		BillingEmail:             &email2,
		CurrentPeriodStart:       &nrStart,
		CurrentPeriodEnd:         &nrEnd,
		CanceledAt:               &nrCanceled,
	}
	if err := model.Create(client.Context(), &sub2Seed); err != nil {
		t.Fatal(err)
	}

	if _, err := billingactions.ReconcileSubscriptions(client.Context()); err != nil {
		t.Fatalf("ReconcileSubscriptions: %v", err)
	}

	sub1Exp, err := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", team1.ID).First(client.Context())
	if err != nil || sub1Exp.Status != enums.SubscriptionStatusExpired.String() || sub1Exp.CanceledAt != nil {
		t.Fatalf("expected team1 locally expired with canceled_at=nil, got %+v err=%v", sub1Exp, err)
	}
	sub2Exp, err := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", team2.ID).First(client.Context())
	if err != nil || sub2Exp.Status != enums.SubscriptionStatusExpired.String() || sub2Exp.CanceledAt == nil {
		t.Fatalf("expected team2 expired with canceled_at set, got %+v err=%v", sub2Exp, err)
	}

	// Replace team1 subscription via checkout callback.
	billingInertiaClient(client.ActingAs(&owner1)).
		Post(middleware.TeamPath(team1.Slug, "billing/checkout"), url.Values{
			"plan":     {"pro"},
			"interval": {"monthly"},
			"email":    {email1},
		}).AssertStatus(http.StatusConflict)
	mu.Lock()
	ref1 := lastInitRef
	verifyPaidAt = now
	verifySubByRef[ref1] = map[string]any{
		"subscription_code": "SUB_replacement",
		"email_token":       "tok_replacement",
	}
	mu.Unlock()
	client.ActingAs(&owner1).
		Get(middleware.TeamPath(team1.Slug, "billing/callback") + "?reference=" + url.QueryEscape(ref1)).
		AssertRedirect(middleware.TeamPath(team1.Slug, "billing"))

	cleanup1, err := model.Query[models.BillingSubscriptionCleanup]().WhereEq("paystack_subscription_code", oldCode1).First(client.Context())
	if err != nil || cleanup1.CompletedAt == nil || cleanup1.PaystackEmailToken != oldTok1 {
		t.Fatalf("expected completed cleanup for %s:%s, got %+v err=%v", oldCode1, oldTok1, cleanup1, err)
	}

	// Replace team2 subscription via checkout callback.
	billingInertiaClient(client.ActingAs(&owner2)).
		Post(middleware.TeamPath(team2.Slug, "billing/checkout"), url.Values{
			"plan":     {"pro"},
			"interval": {"monthly"},
			"email":    {email2},
		}).AssertStatus(http.StatusConflict)
	mu.Lock()
	ref2 := lastInitRef
	verifySubByRef[ref2] = map[string]any{
		"subscription_code": "SUB_replacement_2",
		"email_token":       "tok_replacement_2",
	}
	mu.Unlock()
	client.ActingAs(&owner2).
		Get(middleware.TeamPath(team2.Slug, "billing/callback") + "?reference=" + url.QueryEscape(ref2)).
		AssertRedirect(middleware.TeamPath(team2.Slug, "billing"))

	cleanupCount2, err := db.Table("billing_subscription_cleanups").
		Where("paystack_subscription_code", "=", oldCode2).
		Count(client.Context())
	if err != nil || cleanupCount2 != 0 {
		t.Fatalf("expected no cleanup row for remotely canceled %s, got count=%d err=%v", oldCode2, cleanupCount2, err)
	}

	mu.Lock()
	gotCalls := append([]string(nil), disabledCalls...)
	mu.Unlock()
	if len(gotCalls) != 1 || gotCalls[0] != "SUB_pastdue_old:tok_pastdue_old" {
		t.Fatalf("expected only [SUB_pastdue_old:tok_pastdue_old] disabled, got %v", gotCalls)
	}
}

func TestBillingReplacementCodeWithoutEmailTokenRecoversFromPreservedCreate(t *testing.T) {
	var (
		mu            sync.Mutex
		disabledCalls []string
		lastInitRef   string
		initTeamByRef = map[string]int64{}
		verifyPaidAt  time.Time
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/transaction/initialize":
			var req services.PaystackInitializeRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			var tid int64
			if v, ok := req.Metadata["team_id"].(float64); ok {
				tid = int64(v)
			}
			mu.Lock()
			lastInitRef = req.Reference
			initTeamByRef[req.Reference] = tid
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": true,
				"data": map[string]any{
					"authorization_url": "https://checkout.paystack.com/" + req.Reference,
					"access_code":       "acc_" + req.Reference,
					"reference":         req.Reference,
				},
			})
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/transaction/verify/"):
			ref := strings.TrimPrefix(r.URL.Path, "/transaction/verify/")
			mu.Lock()
			tid := initTeamByRef[ref]
			paidAt := verifyPaidAt
			mu.Unlock()
			// Replacement subscription_code is supplied WITHOUT email_token.
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": true,
				"data": map[string]any{
					"id":           83001,
					"status":       "success",
					"reference":    ref,
					"amount":       4500000,
					"currency":     "NGN",
					"paid_at":      paidAt.Format(time.RFC3339),
					"plan":         "PLN_investor_monthly",
					"customer":     map[string]any{"customer_code": "CUS_tok_recover", "email": "chg-tok@farmwell.test"},
					"subscription": map[string]any{"subscription_code": "SUB_new_inv"},
					"metadata": map[string]any{
						"team_id":          tid,
						"plan":             "investor",
						"billing_interval": "monthly",
					},
				},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/subscription/disable":
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			disabledCalls = append(disabledCalls, body["code"]+":"+body["token"])
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{"status": true})
		default:
			http.Error(w, "unexpected path: "+r.URL.Path, http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := billingNewClient(t, map[string]string{"PAYSTACK_BASE_URL": srv.URL})
	now := date.Now(client.Context()).UTC().Truncate(time.Second)
	monthly := enums.BillingIntervalMonthly.String()

	sendModern := func(body []byte) {
		t.Helper()
		sig := billingModernSignature(body, billingTestWebhookSecret, date.Now(client.Context()).UTC().Unix())
		client.WithHeader("Paystack-Signature", sig).
			PostBody("/webhooks/paystack", "application/json", body).
			AssertOK()
	}

	// Case 1: post-commit correlation recovers email_token for replacement subscription_code.
	owner1 := client.Create(factories.User)
	team1, _ := billingSeedWorkspace(t, client, "Token Recover Farm", "token-recover-farm", enums.WorkspacePlanPro, owner1)
	oldCust1, oldCode1, oldTok1, oldPlan1 := "CUS_tok_recover", "SUB_old_pro", "tok_old_pro", "PLN_pro_monthly"
	email1 := "chg-tok@farmwell.test"
	oldStart := now.Add(-15 * 24 * time.Hour)
	oldEnd := now.Add(15 * 24 * time.Hour)
	sub1Seed := models.WorkspaceSubscription{
		TeamID:                   team1.ID,
		Plan:                     enums.WorkspacePlanPro.String(),
		BillingInterval:          &monthly,
		Status:                   enums.SubscriptionStatusActive.String(),
		PaystackCustomerCode:     &oldCust1,
		PaystackSubscriptionCode: &oldCode1,
		PaystackEmailToken:       &oldTok1,
		PaystackPlanCode:         &oldPlan1,
		BillingEmail:             &email1,
		CurrentPeriodStart:       &oldStart,
		CurrentPeriodEnd:         &oldEnd,
	}
	if err := model.Create(client.Context(), &sub1Seed); err != nil {
		t.Fatal(err)
	}

	billingInertiaClient(client.ActingAs(&owner1)).
		Post(middleware.TeamPath(team1.Slug, "billing/checkout"), url.Values{
			"plan":     {"investor"},
			"interval": {"monthly"},
			"email":    {email1},
		}).AssertStatus(http.StatusConflict)
	mu.Lock()
	ref1 := lastInitRef
	verifyPaidAt = now
	mu.Unlock()

	sendModern([]byte(fmt.Sprintf(`{
		"event": "subscription.create",
		"data": {
			"subscription_code": "SUB_new_inv",
			"email_token": "tok_new_inv",
			"next_payment_date": "%s",
			"customer": {"customer_code": "CUS_tok_recover", "email": "%s"},
			"plan": {"plan_code": "PLN_investor_monthly"}
		}
	}`, now.Add(30*24*time.Hour).Format(time.RFC3339), email1)))

	sub1Mid, err := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", team1.ID).First(client.Context())
	if err != nil || sub1Mid.PaystackSubscriptionCode == nil || *sub1Mid.PaystackSubscriptionCode != "SUB_old_pro" {
		t.Fatalf("expected SUB_old_pro still linked before activation, got %+v err=%v", sub1Mid, err)
	}
	ev1Mid, err := model.Query[models.BillingWebhookEvent]().WhereEq("event_type", "subscription.create").First(client.Context())
	if err != nil || ev1Mid.ProcessedAt != nil {
		t.Fatalf("expected early subscription.create preserved with processed_at=nil, got %+v err=%v", ev1Mid, err)
	}

	client.ActingAs(&owner1).
		Get(middleware.TeamPath(team1.Slug, "billing/callback") + "?reference=" + url.QueryEscape(ref1)).
		AssertRedirect(middleware.TeamPath(team1.Slug, "billing"))

	sub1After, err := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", team1.ID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if sub1After.PaystackSubscriptionCode == nil || *sub1After.PaystackSubscriptionCode != "SUB_new_inv" ||
		sub1After.PaystackEmailToken == nil || *sub1After.PaystackEmailToken != "tok_new_inv" {
		t.Fatalf("expected SUB_new_inv:tok_new_inv recovered after callback, got %+v", sub1After)
	}
	ev1After, err := model.Query[models.BillingWebhookEvent]().WhereEq("id", ev1Mid.ID).First(client.Context())
	if err != nil || ev1After.ProcessedAt == nil {
		t.Fatalf("expected preserved subscription.create marked processed, got %+v err=%v", ev1After, err)
	}
	cleanup1, err := model.Query[models.BillingSubscriptionCleanup]().WhereEq("paystack_subscription_code", "SUB_old_pro").First(client.Context())
	if err != nil || cleanup1.CompletedAt == nil {
		t.Fatalf("expected SUB_old_pro cleanup completed, got %+v err=%v", cleanup1, err)
	}

	client.ActingAs(&owner1).
		Post(middleware.TeamPath(team1.Slug, "billing/cancel"), url.Values{}).
		AssertRedirect(middleware.TeamPath(team1.Slug, "billing"))

	mu.Lock()
	gotCalls := append([]string(nil), disabledCalls...)
	mu.Unlock()
	if len(gotCalls) != 2 || gotCalls[0] != "SUB_old_pro:tok_old_pro" || gotCalls[1] != "SUB_new_inv:tok_new_inv" {
		t.Fatalf("expected [SUB_old_pro:tok_old_pro, SUB_new_inv:tok_new_inv] disabled, got %v", gotCalls)
	}

	// Case 2: scheduled ReconcilePendingSubscriptionCreates recovers a missing email_token on an already-linked code.
	owner2 := client.Create(factories.User)
	team2, _ := billingSeedWorkspace(t, client, "Sched Token Recover", "sched-token-recover", enums.WorkspacePlanInvestor, owner2)
	schedCust, schedCode, schedPlan := "CUS_sched_recover", "SUB_sched_new", "PLN_investor_monthly"
	email2 := "sched-tok@farmwell.test"
	end2 := now.Add(30 * 24 * time.Hour)
	sub2Seed := models.WorkspaceSubscription{
		TeamID:                   team2.ID,
		Plan:                     enums.WorkspacePlanInvestor.String(),
		BillingInterval:          &monthly,
		Status:                   enums.SubscriptionStatusActive.String(),
		PaystackCustomerCode:     &schedCust,
		PaystackSubscriptionCode: &schedCode,
		PaystackEmailToken:       nil,
		PaystackPlanCode:         &schedPlan,
		BillingEmail:             &email2,
		CurrentPeriodStart:       &now,
		CurrentPeriodEnd:         &end2,
	}
	if err := model.Create(client.Context(), &sub2Seed); err != nil {
		t.Fatal(err)
	}

	payloadJSON := fmt.Sprintf(`{
		"event": "subscription.create",
		"data": {
			"subscription_code": "SUB_sched_new",
			"email_token": "tok_sched_new",
			"customer": {"customer_code": "CUS_sched_recover", "email": "%s"},
			"plan": {"plan_code": "PLN_investor_monthly"}
		}
	}`, email2)
	if err := db.Table("billing_webhook_events").Insert(client.Context(), db.Values{
		"event_key":  "sched-tok-recover-ev",
		"event_type": "subscription.create",
		"payload":    payloadJSON,
		"created_at": now.Add(-48 * time.Hour),
		"updated_at": now.Add(-48 * time.Hour),
	}); err != nil {
		t.Fatalf("insert preserved event: %v", err)
	}

	linked, err := billingactions.ReconcilePendingSubscriptionCreates(client.Context())
	if err != nil || linked != 1 {
		t.Fatalf("expected ReconcilePendingSubscriptionCreates linked=1 err=nil, got linked=%d err=%v", linked, err)
	}
	sub2After, err := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", team2.ID).First(client.Context())
	if err != nil || sub2After.PaystackEmailToken == nil || *sub2After.PaystackEmailToken != "tok_sched_new" {
		t.Fatalf("expected tok_sched_new recovered by scheduler, got %+v err=%v", sub2After, err)
	}
	ev2After, err := model.Query[models.BillingWebhookEvent]().WhereEq("event_key", "sched-tok-recover-ev").First(client.Context())
	if err != nil || ev2After.ProcessedAt == nil {
		t.Fatalf("expected preserved scheduler event marked processed, got %+v err=%v", ev2After, err)
	}
}

func TestBillingTokenlessSupersededCleanupRecoveredByWebhookAndFetch(t *testing.T) {
	var (
		mu             sync.Mutex
		disabledCalls  []string
		lastInitRef    string
		initTeamByRef  = map[string]int64{}
		verifySubByRef = map[string]map[string]any{}
		fetchHandlers  = map[string]func(w http.ResponseWriter){}
		verifyPaidAt   time.Time
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/transaction/initialize":
			var req services.PaystackInitializeRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			var tid int64
			if v, ok := req.Metadata["team_id"].(float64); ok {
				tid = int64(v)
			}
			mu.Lock()
			lastInitRef = req.Reference
			initTeamByRef[req.Reference] = tid
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": true,
				"data": map[string]any{
					"authorization_url": "https://checkout.paystack.com/" + req.Reference,
					"access_code":       "acc_" + req.Reference,
					"reference":         req.Reference,
				},
			})
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/transaction/verify/"):
			ref := strings.TrimPrefix(r.URL.Path, "/transaction/verify/")
			mu.Lock()
			tid := initTeamByRef[ref]
			paidAt := verifyPaidAt
			subPayload := verifySubByRef[ref]
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": true,
				"data": map[string]any{
					"id":           84001,
					"status":       "success",
					"reference":    ref,
					"amount":       4500000,
					"currency":     "NGN",
					"paid_at":      paidAt.Format(time.RFC3339),
					"plan":         "PLN_investor_monthly",
					"customer":     map[string]any{"customer_code": "CUS_tokless", "email": "tokless@farmwell.test"},
					"subscription": subPayload,
					"metadata": map[string]any{
						"team_id":          tid,
						"plan":             "investor",
						"billing_interval": "monthly",
					},
				},
			})
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/subscription/"):
			code := strings.TrimPrefix(r.URL.Path, "/subscription/")
			mu.Lock()
			fn := fetchHandlers[code]
			mu.Unlock()
			if fn == nil {
				http.Error(w, "missing fetch handler for "+code, http.StatusNotFound)
				return
			}
			fn(w)
		case r.Method == http.MethodPost && r.URL.Path == "/subscription/disable":
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			disabledCalls = append(disabledCalls, body["code"]+":"+body["token"])
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{"status": true})
		default:
			http.Error(w, "unexpected path: "+r.URL.Path, http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := billingNewClient(t, map[string]string{"PAYSTACK_BASE_URL": srv.URL})
	now := date.Now(client.Context()).UTC().Truncate(time.Second)
	monthly := enums.BillingIntervalMonthly.String()
	oldStart := now.Add(-10 * 24 * time.Hour)
	oldEnd := now.Add(20 * 24 * time.Hour)

	sendModern := func(body []byte) {
		t.Helper()
		sig := billingModernSignature(body, billingTestWebhookSecret, date.Now(client.Context()).UTC().Unix())
		client.WithHeader("Paystack-Signature", sig).
			PostBody("/webhooks/paystack", "application/json", body).
			AssertOK()
	}

	// Sub-case A: late subscription.create webhook hydrates a tokenless pending cleanup row and completes disable.
	owner1 := client.Create(factories.User)
	team1, _ := billingSeedWorkspace(t, client, "Tokenless WH Cleanup", "tokenless-wh-cleanup", enums.WorkspacePlanPro, owner1)
	oldCust1, oldCode1, oldPlan1, email1 := "CUS_tl_1", "SUB_no_tok_1", "PLN_pro_monthly", "tl1@farmwell.test"
	sub1Seed := models.WorkspaceSubscription{
		TeamID:                   team1.ID,
		Plan:                     enums.WorkspacePlanPro.String(),
		BillingInterval:          &monthly,
		Status:                   enums.SubscriptionStatusActive.String(),
		PaystackCustomerCode:     &oldCust1,
		PaystackSubscriptionCode: &oldCode1,
		PaystackEmailToken:       nil,
		PaystackPlanCode:         &oldPlan1,
		BillingEmail:             &email1,
		CurrentPeriodStart:       &oldStart,
		CurrentPeriodEnd:         &oldEnd,
	}
	if err := model.Create(client.Context(), &sub1Seed); err != nil {
		t.Fatal(err)
	}

	mu.Lock()
	fetchHandlers[oldCode1] = func(w http.ResponseWriter) {
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(map[string]any{"status": false, "message": "temporary outage"})
	}
	mu.Unlock()

	billingInertiaClient(client.ActingAs(&owner1)).
		Post(middleware.TeamPath(team1.Slug, "billing/checkout"), url.Values{
			"plan":     {"investor"},
			"interval": {"monthly"},
			"email":    {email1},
		}).AssertStatus(http.StatusConflict)
	mu.Lock()
	ref1 := lastInitRef
	verifyPaidAt = now
	verifySubByRef[ref1] = map[string]any{
		"subscription_code": "SUB_inv_2",
		"email_token":       "tok_inv_2",
	}
	mu.Unlock()

	client.ActingAs(&owner1).
		Get(middleware.TeamPath(team1.Slug, "billing/callback") + "?reference=" + url.QueryEscape(ref1)).
		AssertRedirect(middleware.TeamPath(team1.Slug, "billing"))

	cleanup1Pending, err := model.Query[models.BillingSubscriptionCleanup]().WhereEq("paystack_subscription_code", oldCode1).First(client.Context())
	if err != nil || cleanup1Pending.PaystackEmailToken != "" || cleanup1Pending.CompletedAt != nil {
		t.Fatalf("expected pending tokenless cleanup row for %s, got %+v err=%v", oldCode1, cleanup1Pending, err)
	}
	mu.Lock()
	callsBeforeWH := append([]string(nil), disabledCalls...)
	mu.Unlock()
	if len(callsBeforeWH) != 0 {
		t.Fatalf("expected no /subscription/disable call with empty token, got %v", callsBeforeWH)
	}

	sendModern([]byte(fmt.Sprintf(`{
		"event": "subscription.create",
		"data": {
			"subscription_code": "SUB_no_tok_1",
			"email_token": "tok_late_1",
			"customer": {"customer_code": "CUS_tl_1", "email": "%s"},
			"plan": {"plan_code": "PLN_pro_monthly"}
		}
	}`, email1)))

	cleanup1Done, err := model.Query[models.BillingSubscriptionCleanup]().WhereEq("paystack_subscription_code", oldCode1).First(client.Context())
	if err != nil || cleanup1Done.PaystackEmailToken != "tok_late_1" || cleanup1Done.CompletedAt == nil {
		t.Fatalf("expected cleanup row hydrated with tok_late_1 and completed, got %+v err=%v", cleanup1Done, err)
	}
	sub1After, err := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", team1.ID).First(client.Context())
	if err != nil || sub1After.PaystackSubscriptionCode == nil || *sub1After.PaystackSubscriptionCode != "SUB_inv_2" ||
		sub1After.PaystackEmailToken == nil || *sub1After.PaystackEmailToken != "tok_inv_2" {
		t.Fatalf("expected workspace subscription to keep SUB_inv_2:tok_inv_2, got %+v err=%v", sub1After, err)
	}

	// Sub-case B: cleanup retry recovers missing email_token via GET /subscription/{code}.
	owner2 := client.Create(factories.User)
	team2, _ := billingSeedWorkspace(t, client, "Tokenless Fetch Cleanup", "tokenless-fetch-cleanup", enums.WorkspacePlanPro, owner2)
	oldCust2, oldCode2, oldPlan2, email2 := "CUS_tl_2", "SUB_no_tok_2", "PLN_pro_monthly", "tl2@farmwell.test"
	sub2Seed := models.WorkspaceSubscription{
		TeamID:                   team2.ID,
		Plan:                     enums.WorkspacePlanPro.String(),
		BillingInterval:          &monthly,
		Status:                   enums.SubscriptionStatusActive.String(),
		PaystackCustomerCode:     &oldCust2,
		PaystackSubscriptionCode: &oldCode2,
		PaystackEmailToken:       nil,
		PaystackPlanCode:         &oldPlan2,
		BillingEmail:             &email2,
		CurrentPeriodStart:       &oldStart,
		CurrentPeriodEnd:         &oldEnd,
	}
	if err := model.Create(client.Context(), &sub2Seed); err != nil {
		t.Fatal(err)
	}

	mu.Lock()
	fetchHandlers[oldCode2] = func(w http.ResponseWriter) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status": true,
			"data": map[string]any{
				"subscription_code": oldCode2,
				"email_token":       "tok_fetched_2",
				"status":            "active",
			},
		})
	}
	mu.Unlock()

	billingInertiaClient(client.ActingAs(&owner2)).
		Post(middleware.TeamPath(team2.Slug, "billing/checkout"), url.Values{
			"plan":     {"investor"},
			"interval": {"monthly"},
			"email":    {email2},
		}).AssertStatus(http.StatusConflict)
	mu.Lock()
	ref2 := lastInitRef
	verifySubByRef[ref2] = map[string]any{
		"subscription_code": "SUB_inv_3",
		"email_token":       "tok_inv_3",
	}
	mu.Unlock()

	client.ActingAs(&owner2).
		Get(middleware.TeamPath(team2.Slug, "billing/callback") + "?reference=" + url.QueryEscape(ref2)).
		AssertRedirect(middleware.TeamPath(team2.Slug, "billing"))

	cleanup2Done, err := model.Query[models.BillingSubscriptionCleanup]().WhereEq("paystack_subscription_code", oldCode2).First(client.Context())
	if err != nil || cleanup2Done.PaystackEmailToken != "tok_fetched_2" || cleanup2Done.CompletedAt == nil {
		t.Fatalf("expected cleanup row hydrated via fetch with tok_fetched_2 and completed, got %+v err=%v", cleanup2Done, err)
	}

	mu.Lock()
	gotCalls := append([]string(nil), disabledCalls...)
	mu.Unlock()
	if len(gotCalls) != 2 || gotCalls[0] != "SUB_no_tok_1:tok_late_1" || gotCalls[1] != "SUB_no_tok_2:tok_fetched_2" {
		t.Fatalf("expected [SUB_no_tok_1:tok_late_1, SUB_no_tok_2:tok_fetched_2] disabled, got %v", gotCalls)
	}
}

func TestBillingElapsedNonRenewingAndPastDueResolveToStarterImmediately(t *testing.T) {
	client := billingNewClient(t, nil)
	now := date.Now(client.Context()).UTC().Truncate(time.Second)
	monthly := enums.BillingIntervalMonthly.String()

	seedElapsedTeam := func(name, slug, status string, periodEnd time.Time, canceledAt *time.Time) (models.Team, models.User) {
		t.Helper()
		owner := client.Create(factories.User)
		// Persist basePlan=pro just as successful checkout does.
		team, _ := billingSeedWorkspace(t, client, name, slug, enums.WorkspacePlanPro, owner)
		billingSeedFarm(t, client, team, name+" Main", false)

		for range 2 {
			member := client.Create(factories.User)
			m := models.Membership{
				TeamID: team.ID,
				UserID: member.ID,
				Role:   enums.TeamRoleMember.String(),
			}
			if err := model.Create(client.Context(), &m); err != nil {
				t.Fatalf("create member for %s: %v", slug, err)
			}
		}

		sub := models.WorkspaceSubscription{
			TeamID:           team.ID,
			Plan:             enums.WorkspacePlanPro.String(),
			BillingInterval:  &monthly,
			Status:           status,
			CurrentPeriodEnd: &periodEnd,
			CanceledAt:       canceledAt,
		}
		if err := model.Create(client.Context(), &sub); err != nil {
			t.Fatalf("create subscription for %s: %v", slug, err)
		}

		for i := 1; i <= 5; i++ {
			evt := models.AiUsageEvent{
				InvocationID:  fmt.Sprintf("elapsed-quota-%s-%d", slug, i),
				TeamID:        &team.ID,
				UserID:        &owner.ID,
				Feature:       enums.AiUsageFeatureAssistant.String(),
				AgentClass:    "App\\Ai\\Agents\\FarmwellAssistant",
				Provider:      "gemini",
				ModelName:     "gemini-4-hydrogen",
				Status:        "completed",
				PricingStatus: "unpriced",
				OccurredAt:    now,
			}
			if err := model.Create(client.Context(), &evt); err != nil {
				t.Fatalf("seed usage event %d for %s: %v", i, slug, err)
			}
		}
		return team, owner
	}

	nrCanceled := now.Add(-5 * 24 * time.Hour)
	teamNR, ownerNR := seedElapsedTeam("Elapsed NR", "elapsed-nr", enums.SubscriptionStatusNonRenewing.String(), now.Add(-time.Hour), &nrCanceled)
	teamPD, ownerPD := seedElapsedTeam("Elapsed PD", "elapsed-pd", enums.SubscriptionStatusPastDue.String(), now.Add(-8*24*time.Hour), nil)

	// Without running ReconcileSubscriptions, both elapsed subscriptions must enforce Starter immediately.
	for _, tc := range []struct {
		name        string
		team        models.Team
		owner       models.User
		wantPastDue bool
	}{
		{"elapsed non_renewing", teamNR, ownerNR, false},
		{"elapsed past_due", teamPD, ownerPD, true},
	} {
		ent, err := teamactions.ResolveWorkspaceEntitlement(client.Context(), &tc.team)
		if err != nil {
			t.Fatalf("%s ResolveWorkspaceEntitlement: %v", tc.name, err)
		}
		if ent.EffectivePlan != enums.WorkspacePlanStarter || ent.Status != enums.SubscriptionStatusExpired.String() ||
			ent.PastDue != tc.wantPastDue || ent.CanUseAssistant || ent.StarterAIPromptsUsed != 5 {
			t.Fatalf("%s: expected expired Starter (pastDue=%v, used=5, canUse=false), got %+v", tc.name, tc.wantPastDue, ent)
		}

		canAddFarm, err := teamactions.CanAddFarm(client.Context(), &tc.team)
		if err != nil || canAddFarm {
			t.Fatalf("%s: expected CanAddFarm=false under Starter cap, got %v err=%v", tc.name, canAddFarm, err)
		}
		canAddMember, err := teamactions.CanAddMember(client.Context(), &tc.team)
		if err != nil || canAddMember {
			t.Fatalf("%s: expected CanAddMember=false under Starter cap, got %v err=%v", tc.name, canAddMember, err)
		}
		client.ActingAs(&tc.owner).
			PostJSON(middleware.TeamPath(tc.team.Slug, "assistant/messages"), map[string]any{
				"message": "Blocked immediately after expiry",
			}).
			AssertForbidden()
	}
}

func TestBillingCancelLocallyExpiredPastDueSubscriptionDisablesRemotely(t *testing.T) {
	var (
		mu            sync.Mutex
		disabledCalls []string
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost && r.URL.Path == "/subscription/disable" {
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			disabledCalls = append(disabledCalls, body["code"]+":"+body["token"])
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{"status": true})
			return
		}
		http.Error(w, "unexpected path: "+r.URL.Path, http.StatusNotFound)
	}))
	defer srv.Close()

	client := billingNewClient(t, map[string]string{"PAYSTACK_BASE_URL": srv.URL})
	now := date.Now(client.Context()).UTC().Truncate(time.Second)
	monthly := enums.BillingIntervalMonthly.String()

	// Team 1: past_due expired locally (canceled_at = nil) must still allow remote cancellation.
	owner1 := client.Create(factories.User)
	team1, _ := billingSeedWorkspace(t, client, "Expired Cancel Farm", "expired-cancel-farm", enums.WorkspacePlanPro, owner1)
	code1, tok1, cust1, plan1 := "SUB_exp_cancel", "tok_exp_cancel", "CUS_exp_cancel", "PLN_pro_monthly"
	pdEnd := now.Add(-8 * 24 * time.Hour)
	sub1Seed := models.WorkspaceSubscription{
		TeamID:                   team1.ID,
		Plan:                     enums.WorkspacePlanPro.String(),
		BillingInterval:          &monthly,
		Status:                   enums.SubscriptionStatusPastDue.String(),
		PaystackCustomerCode:     &cust1,
		PaystackSubscriptionCode: &code1,
		PaystackEmailToken:       &tok1,
		PaystackPlanCode:         &plan1,
		CurrentPeriodEnd:         &pdEnd,
	}
	if err := model.Create(client.Context(), &sub1Seed); err != nil {
		t.Fatal(err)
	}

	// Team 2: non_renewing already remotely canceled before expiring must reject further cancellation.
	owner2 := client.Create(factories.User)
	team2, _ := billingSeedWorkspace(t, client, "Expired NR Cancel Farm", "expired-nr-cancel-farm", enums.WorkspacePlanPro, owner2)
	code2, tok2, cust2, plan2 := "SUB_exp_nr", "tok_exp_nr", "CUS_exp_nr", "PLN_pro_monthly"
	nrEnd := now.Add(-24 * time.Hour)
	nrCanceled := now.Add(-5 * 24 * time.Hour)
	sub2Seed := models.WorkspaceSubscription{
		TeamID:                   team2.ID,
		Plan:                     enums.WorkspacePlanPro.String(),
		BillingInterval:          &monthly,
		Status:                   enums.SubscriptionStatusNonRenewing.String(),
		PaystackCustomerCode:     &cust2,
		PaystackSubscriptionCode: &code2,
		PaystackEmailToken:       &tok2,
		PaystackPlanCode:         &plan2,
		CurrentPeriodEnd:         &nrEnd,
		CanceledAt:               &nrCanceled,
	}
	if err := model.Create(client.Context(), &sub2Seed); err != nil {
		t.Fatal(err)
	}

	if _, err := billingactions.ReconcileSubscriptions(client.Context()); err != nil {
		t.Fatalf("ReconcileSubscriptions: %v", err)
	}

	// Team 1 cancels via HTTP endpoint, disabling Paystack remotely and marking status=canceled.
	client.ActingAs(&owner1).
		Post(middleware.TeamPath(team1.Slug, "billing/cancel"), url.Values{}).
		AssertRedirect(middleware.TeamPath(team1.Slug, "billing"))

	sub1After, err := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", team1.ID).First(client.Context())
	if err != nil || sub1After.Status != enums.SubscriptionStatusCanceled.String() || sub1After.CanceledAt == nil {
		t.Fatalf("expected team1 status=canceled with canceled_at set, got %+v err=%v", sub1After, err)
	}

	// Second cancellation attempt on Team 1 is rejected.
	if _, err := billingactions.CancelSubscription(client.Context(), &team1, &owner1); !errors.Is(err, billingactions.ErrNoActiveSubscription) {
		t.Fatalf("expected ErrNoActiveSubscription on second cancel for team1, got %v", err)
	}

	// Team 2 (expired after remote cancellation) is rejected without calling Paystack.
	if _, err := billingactions.CancelSubscription(client.Context(), &team2, &owner2); !errors.Is(err, billingactions.ErrNoActiveSubscription) {
		t.Fatalf("expected ErrNoActiveSubscription for already canceled team2, got %v", err)
	}

	mu.Lock()
	gotCalls := append([]string(nil), disabledCalls...)
	mu.Unlock()
	if len(gotCalls) != 1 || gotCalls[0] != "SUB_exp_cancel:tok_exp_cancel" {
		t.Fatalf("expected only [SUB_exp_cancel:tok_exp_cancel] disabled, got %v", gotCalls)
	}
}

func TestBillingDelayedSubscriptionCreatePreservesPastDueStatus(t *testing.T) {
	client := billingNewClient(t, nil)
	now := date.Now(client.Context()).UTC().Truncate(time.Second)
	monthly := enums.BillingIntervalMonthly.String()
	oldStart := now.Add(-32 * 24 * time.Hour)
	oldEnd := now.Add(-2 * 24 * time.Hour)

	// Sub-case A: delayed subscription.create webhook arrives after invoice.payment_failed.
	owner1 := client.Create(factories.User)
	team1, _ := billingSeedWorkspace(t, client, "Past Due Create WH", "past-due-create-wh", enums.WorkspacePlanPro, owner1)
	cust1, code1, plan1, email1 := "CUS_pd_create", "SUB_pd_create", "PLN_pro_monthly", "pd-create@farmwell.test"
	sub1Seed := models.WorkspaceSubscription{
		TeamID:                   team1.ID,
		Plan:                     enums.WorkspacePlanPro.String(),
		BillingInterval:          &monthly,
		Status:                   enums.SubscriptionStatusPastDue.String(),
		PaystackCustomerCode:     &cust1,
		PaystackSubscriptionCode: &code1,
		PaystackEmailToken:       nil,
		PaystackPlanCode:         &plan1,
		BillingEmail:             &email1,
		CurrentPeriodStart:       &oldStart,
		CurrentPeriodEnd:         &oldEnd,
	}
	if err := model.Create(client.Context(), &sub1Seed); err != nil {
		t.Fatal(err)
	}

	body := []byte(fmt.Sprintf(`{
		"event": "subscription.create",
		"data": {
			"subscription_code": "SUB_pd_create",
			"email_token": "tok_pd_create",
			"next_payment_date": "%s",
			"customer": {"customer_code": "CUS_pd_create", "email": "%s"},
			"plan": {"plan_code": "PLN_pro_monthly"}
		}
	}`, now.Add(28*24*time.Hour).Format(time.RFC3339), email1))
	sig := billingModernSignature(body, billingTestWebhookSecret, now.Unix())
	client.WithHeader("Paystack-Signature", sig).
		PostBody("/webhooks/paystack", "application/json", body).
		AssertOK()

	sub1After, err := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", team1.ID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if sub1After.Status != enums.SubscriptionStatusPastDue.String() {
		t.Fatalf("expected status to remain past_due, got %+v", sub1After)
	}
	if sub1After.PaystackEmailToken == nil || *sub1After.PaystackEmailToken != "tok_pd_create" {
		t.Fatalf("expected tok_pd_create attached, got %+v", sub1After)
	}
	if sub1After.CurrentPeriodEnd == nil || !sub1After.CurrentPeriodEnd.UTC().Equal(oldEnd) {
		t.Fatalf("expected current_period_end unchanged (%s), got %v", oldEnd, sub1After.CurrentPeriodEnd)
	}

	// Sub-case B: preserved subscription.create event reconciled on a past_due row preserves status and period end.
	owner2 := client.Create(factories.User)
	team2, _ := billingSeedWorkspace(t, client, "Past Due Create Sched", "past-due-create-sched", enums.WorkspacePlanPro, owner2)
	cust2, code2, plan2, email2 := "CUS_pd_sched", "SUB_pd_sched", "PLN_pro_monthly", "pd-sched@farmwell.test"
	sub2Seed := models.WorkspaceSubscription{
		TeamID:                   team2.ID,
		Plan:                     enums.WorkspacePlanPro.String(),
		BillingInterval:          &monthly,
		Status:                   enums.SubscriptionStatusPastDue.String(),
		PaystackCustomerCode:     &cust2,
		PaystackSubscriptionCode: &code2,
		PaystackEmailToken:       nil,
		PaystackPlanCode:         &plan2,
		BillingEmail:             &email2,
		CurrentPeriodStart:       &oldStart,
		CurrentPeriodEnd:         &oldEnd,
	}
	if err := model.Create(client.Context(), &sub2Seed); err != nil {
		t.Fatal(err)
	}

	schedPayload := fmt.Sprintf(`{
		"event": "subscription.create",
		"data": {
			"subscription_code": "SUB_pd_sched",
			"email_token": "tok_pd_sched",
			"next_payment_date": "%s",
			"customer": {"customer_code": "CUS_pd_sched", "email": "%s"},
			"plan": {"plan_code": "PLN_pro_monthly"}
		}
	}`, now.Add(28*24*time.Hour).Format(time.RFC3339), email2)
	if err := db.Table("billing_webhook_events").Insert(client.Context(), db.Values{
		"event_key":  "pd-sched-create-ev",
		"event_type": "subscription.create",
		"payload":    schedPayload,
		"created_at": now.Add(-1 * time.Hour),
		"updated_at": now.Add(-1 * time.Hour),
	}); err != nil {
		t.Fatalf("insert preserved event: %v", err)
	}

	linked, err := billingactions.ReconcilePendingSubscriptionCreates(client.Context())
	if err != nil || linked != 1 {
		t.Fatalf("expected ReconcilePendingSubscriptionCreates linked=1 err=nil, got linked=%d err=%v", linked, err)
	}
	sub2After, err := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", team2.ID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if sub2After.Status != enums.SubscriptionStatusPastDue.String() {
		t.Fatalf("expected scheduled correlation to keep past_due, got %+v", sub2After)
	}
	if sub2After.PaystackEmailToken == nil || *sub2After.PaystackEmailToken != "tok_pd_sched" {
		t.Fatalf("expected tok_pd_sched attached, got %+v", sub2After)
	}
	if sub2After.CurrentPeriodEnd == nil || !sub2After.CurrentPeriodEnd.UTC().Equal(oldEnd) {
		t.Fatalf("expected current_period_end unchanged (%s), got %v", oldEnd, sub2After.CurrentPeriodEnd)
	}

	// Advancing past the 7-day grace window still expires both past_due subscriptions to Starter.
	client.Travel(6 * 24 * time.Hour)
	res, err := billingactions.ReconcileSubscriptions(client.Context())
	if err != nil || res.ExpiredSubscriptions != 2 {
		t.Fatalf("expected 2 expired subscriptions after grace window, got %+v err=%v", res, err)
	}
	for _, team := range []models.Team{team1, team2} {
		ent, err := teamactions.ResolveWorkspaceEntitlement(client.Context(), &team)
		if err != nil || ent.EffectivePlan != enums.WorkspacePlanStarter || ent.Status != enums.SubscriptionStatusExpired.String() {
			t.Fatalf("team %d: expected expired Starter, got %+v err=%v", team.ID, ent, err)
		}
	}
}

func TestBillingDeletingSubscribedWorkspaceQueuesAndDisablesRecurringSubscription(t *testing.T) {
	var (
		mu             sync.Mutex
		disabledCalls  []string
		failDisableFor = map[string]bool{}
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/subscription/disable":
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			key := body["code"] + ":" + body["token"]
			mu.Lock()
			shouldFail := failDisableFor[body["code"]]
			if !shouldFail {
				disabledCalls = append(disabledCalls, key)
			}
			mu.Unlock()
			if shouldFail {
				w.WriteHeader(http.StatusServiceUnavailable)
				_ = json.NewEncoder(w).Encode(map[string]any{"status": false, "message": "temporary outage"})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"status": true})
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/subscription/"):
			w.WriteHeader(http.StatusServiceUnavailable)
			_ = json.NewEncoder(w).Encode(map[string]any{"status": false, "message": "temporary outage"})
		default:
			http.Error(w, "unexpected path: "+r.URL.Path, http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := billingNewClient(t, map[string]string{"PAYSTACK_BASE_URL": srv.URL})
	now := date.Now(client.Context()).UTC().Truncate(time.Second)
	monthly := enums.BillingIntervalMonthly.String()
	start := now.Add(-10 * 24 * time.Hour)
	end := now.Add(20 * 24 * time.Hour)

	hasDisableCall := func(target string) bool {
		mu.Lock()
		defer mu.Unlock()
		for _, c := range disabledCalls {
			if c == target {
				return true
			}
		}
		return false
	}

	// Sub-case A: deleting a subscribed non-personal workspace queues and immediately disables SUB_del_1.
	owner1 := client.Create(factories.User)
	team1, _ := billingSeedWorkspace(t, client, "Delete Active Farm", "delete-active-farm", enums.WorkspacePlanPro, owner1)
	fallback1 := models.Team{Name: "Fallback Farm 1", Slug: "fallback-farm-1", IsPersonal: true}
	if err := model.Create(client.Context(), &fallback1); err != nil {
		t.Fatal(err)
	}
	if err := model.Create(client.Context(), &models.Membership{TeamID: fallback1.ID, UserID: owner1.ID, Role: enums.TeamRoleOwner.String()}); err != nil {
		t.Fatal(err)
	}
	cust1, code1, tok1, plan1, email1 := "CUS_del_1", "SUB_del_1", "tok_del_1", "PLN_pro_monthly", "del1@farmwell.test"
	sub1 := models.WorkspaceSubscription{
		TeamID:                   team1.ID,
		Plan:                     enums.WorkspacePlanPro.String(),
		BillingInterval:          &monthly,
		Status:                   enums.SubscriptionStatusActive.String(),
		PaystackCustomerCode:     &cust1,
		PaystackSubscriptionCode: &code1,
		PaystackEmailToken:       &tok1,
		PaystackPlanCode:         &plan1,
		BillingEmail:             &email1,
		CurrentPeriodStart:       &start,
		CurrentPeriodEnd:         &end,
	}
	if err := model.Create(client.Context(), &sub1); err != nil {
		t.Fatal(err)
	}

	client.ActingAs(&owner1).WithoutRedirects().
		DeleteJSON("/settings/teams/"+team1.Slug, map[string]any{"name": team1.Name}).
		AssertRedirect("/settings/teams")

	client.Refresh(&team1)
	if team1.DeletedAt == nil {
		t.Fatalf("expected team1 soft-deleted")
	}
	sub1After, err := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", team1.ID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if sub1After.Status != enums.SubscriptionStatusCanceled.String() || sub1After.CanceledAt == nil || sub1After.PaystackSubscriptionCode != nil {
		t.Fatalf("expected team1 subscription canceled and cleared, got %+v", sub1After)
	}
	cleanup1, err := model.Query[models.BillingSubscriptionCleanup]().WhereEq("paystack_subscription_code", code1).First(client.Context())
	if err != nil || cleanup1.CompletedAt == nil {
		t.Fatalf("expected completed cleanup row for %s, got %+v err=%v", code1, cleanup1, err)
	}
	if !hasDisableCall("SUB_del_1:tok_del_1") {
		t.Fatalf("expected Paystack disable call for SUB_del_1:tok_del_1, got %v", disabledCalls)
	}

	// Sub-case B: transient Paystack outage during deletion leaves cleanup pending and retries cleanly on deleted team.
	owner2 := client.Create(factories.User)
	team2, _ := billingSeedWorkspace(t, client, "Delete Outage Farm", "delete-outage-farm", enums.WorkspacePlanPro, owner2)
	fallback2 := models.Team{Name: "Fallback Farm 2", Slug: "fallback-farm-2", IsPersonal: true}
	if err := model.Create(client.Context(), &fallback2); err != nil {
		t.Fatal(err)
	}
	if err := model.Create(client.Context(), &models.Membership{TeamID: fallback2.ID, UserID: owner2.ID, Role: enums.TeamRoleOwner.String()}); err != nil {
		t.Fatal(err)
	}
	cust2, code2, tok2, plan2, email2 := "CUS_del_2", "SUB_del_2", "tok_del_2", "PLN_pro_monthly", "del2@farmwell.test"
	sub2 := models.WorkspaceSubscription{
		TeamID:                   team2.ID,
		Plan:                     enums.WorkspacePlanPro.String(),
		BillingInterval:          &monthly,
		Status:                   enums.SubscriptionStatusActive.String(),
		PaystackCustomerCode:     &cust2,
		PaystackSubscriptionCode: &code2,
		PaystackEmailToken:       &tok2,
		PaystackPlanCode:         &plan2,
		BillingEmail:             &email2,
		CurrentPeriodStart:       &start,
		CurrentPeriodEnd:         &end,
	}
	if err := model.Create(client.Context(), &sub2); err != nil {
		t.Fatal(err)
	}

	mu.Lock()
	failDisableFor[code2] = true
	mu.Unlock()

	client.ActingAs(&owner2).WithoutRedirects().
		DeleteJSON("/settings/teams/"+team2.Slug, map[string]any{"name": team2.Name}).
		AssertRedirect("/settings/teams")

	client.Refresh(&team2)
	if team2.DeletedAt == nil {
		t.Fatalf("expected team2 soft-deleted despite transient Paystack outage")
	}
	cleanup2Mid, err := model.Query[models.BillingSubscriptionCleanup]().WhereEq("paystack_subscription_code", code2).First(client.Context())
	if err != nil || cleanup2Mid.CompletedAt != nil {
		t.Fatalf("expected pending cleanup row for %s during outage, got %+v err=%v", code2, cleanup2Mid, err)
	}

	mu.Lock()
	failDisableFor[code2] = false
	mu.Unlock()

	recRes, err := billingactions.ReconcileSubscriptions(client.Context())
	if err != nil {
		t.Fatalf("ReconcileSubscriptions: %v", err)
	}
	if recRes.CleanedUpSubscriptions != 1 {
		t.Fatalf("expected 1 cleaned up subscription for soft-deleted team2, got %+v", recRes)
	}
	cleanup2After, err := model.Query[models.BillingSubscriptionCleanup]().WhereEq("paystack_subscription_code", code2).First(client.Context())
	if err != nil || cleanup2After.CompletedAt == nil {
		t.Fatalf("expected completed cleanup row for %s after retry, got %+v err=%v", code2, cleanup2After, err)
	}
	if !hasDisableCall("SUB_del_2:tok_del_2") {
		t.Fatalf("expected Paystack disable call for SUB_del_2:tok_del_2, got %v", disabledCalls)
	}

	// Sub-case C: deletion is blocked when Paystack metadata exists without a subscription_code;
	// succeeds after a preserved subscription.create webhook arrives and disables the synced subscription.
	owner3 := client.Create(factories.User)
	team3, _ := billingSeedWorkspace(t, client, "Delete Unsynced Farm", "delete-unsynced-farm", enums.WorkspacePlanPro, owner3)
	fallback3 := models.Team{Name: "Fallback Farm 3", Slug: "fallback-farm-3", IsPersonal: true}
	if err := model.Create(client.Context(), &fallback3); err != nil {
		t.Fatal(err)
	}
	if err := model.Create(client.Context(), &models.Membership{TeamID: fallback3.ID, UserID: owner3.ID, Role: enums.TeamRoleOwner.String()}); err != nil {
		t.Fatal(err)
	}
	cust3, plan3, email3 := "CUS_del_sync", "PLN_pro_monthly", "delsync@farmwell.test"
	sub3 := models.WorkspaceSubscription{
		TeamID:               team3.ID,
		Plan:                 enums.WorkspacePlanPro.String(),
		BillingInterval:      &monthly,
		Status:               enums.SubscriptionStatusActive.String(),
		PaystackCustomerCode: &cust3,
		PaystackPlanCode:     &plan3,
		BillingEmail:         &email3,
		CurrentPeriodStart:   &start,
		CurrentPeriodEnd:     &end,
	}
	if err := model.Create(client.Context(), &sub3); err != nil {
		t.Fatal(err)
	}

	client.ActingAs(&owner3).
		DeleteJSON("/settings/teams/"+team3.Slug, map[string]any{"name": team3.Name}).
		AssertInvalid("name")

	client.Refresh(&team3)
	if team3.DeletedAt != nil {
		t.Fatalf("expected team3 deletion blocked while subscription_code missing")
	}
	memberCount, err := db.Table("team_members").Where("team_id", "=", team3.ID).Count(client.Context())
	if err != nil || memberCount != 1 {
		t.Fatalf("expected team3 membership intact, got count=%d err=%v", memberCount, err)
	}

	syncPayload := fmt.Sprintf(`{
		"event": "subscription.create",
		"data": {
			"subscription_code": "SUB_del_sync",
			"email_token": "tok_del_sync",
			"customer": {"customer_code": "CUS_del_sync", "email": "%s"},
			"plan": {"plan_code": "PLN_pro_monthly"}
		}
	}`, email3)
	if err := db.Table("billing_webhook_events").Insert(client.Context(), db.Values{
		"event_key":  "del-sync-create-ev",
		"event_type": "subscription.create",
		"payload":    syncPayload,
		"created_at": now.Add(-5 * time.Minute),
		"updated_at": now.Add(-5 * time.Minute),
	}); err != nil {
		t.Fatalf("insert preserved subscription.create: %v", err)
	}

	client.ActingAs(&owner3).WithoutRedirects().
		DeleteJSON("/settings/teams/"+team3.Slug, map[string]any{"name": team3.Name}).
		AssertRedirect("/settings/teams")

	client.Refresh(&team3)
	if team3.DeletedAt == nil {
		t.Fatalf("expected team3 soft-deleted after correlating subscription.create")
	}
	if !hasDisableCall("SUB_del_sync:tok_del_sync") {
		t.Fatalf("expected Paystack disable call for SUB_del_sync:tok_del_sync, got %v", disabledCalls)
	}

	// Sub-case D: late charge.success webhook for a soft-deleted workspace does not reactivate it and disables the incoming subscription.
	lateBody := []byte(fmt.Sprintf(`{
		"event": "charge.success",
		"data": {
			"id": 991234,
			"reference": "fw-late-del-ref",
			"amount": 1500000,
			"currency": "NGN",
			"paid_at": "%s",
			"customer": {"customer_code": "CUS_del_1", "email": "%s"},
			"plan": {"plan_code": "PLN_pro_monthly"},
			"subscription": {"subscription_code": "SUB_late_del", "email_token": "tok_late_del"},
			"metadata": {"team_id": %d, "plan": "pro", "billing_interval": "monthly"}
		}
	}`, now.Format(time.RFC3339), email1, team1.ID))
	lateSig := billingModernSignature(lateBody, billingTestWebhookSecret, now.Unix())
	client.WithHeader("Paystack-Signature", lateSig).
		PostBody("/webhooks/paystack", "application/json", lateBody).
		AssertOK()

	sub1Late, err := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", team1.ID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if sub1Late.Status != enums.SubscriptionStatusCanceled.String() {
		t.Fatalf("expected deleted team1 subscription to remain canceled after late charge.success, got %+v", sub1Late)
	}
	if !hasDisableCall("SUB_late_del:tok_late_del") {
		t.Fatalf("expected Paystack disable call for SUB_late_del:tok_late_del, got %v", disabledCalls)
	}

	// Sub-case E: deleting a user account cancels/disables their personal team's subscription
	// while sparing a shared non-personal workspace that still has another admin.
	owner5 := client.Create(factories.User)
	otherAdmin := client.Create(factories.User)
	personal5 := models.Team{Name: "Owner5 Personal", Slug: "owner5-personal", IsPersonal: true}
	if owner5.CurrentTeamID != nil {
		if existing, findErr := model.Find[models.Team](client.Context(), *owner5.CurrentTeamID); findErr == nil && existing.IsPersonal {
			personal5 = existing
		} else {
			if err := model.Create(client.Context(), &personal5); err != nil {
				t.Fatal(err)
			}
			if err := model.Create(client.Context(), &models.Membership{TeamID: personal5.ID, UserID: owner5.ID, Role: enums.TeamRoleOwner.String()}); err != nil {
				t.Fatal(err)
			}
		}
	} else {
		if err := model.Create(client.Context(), &personal5); err != nil {
			t.Fatal(err)
		}
		if err := model.Create(client.Context(), &models.Membership{TeamID: personal5.ID, UserID: owner5.ID, Role: enums.TeamRoleOwner.String()}); err != nil {
			t.Fatal(err)
		}
	}
	custPers, codePers, tokPers, planPers, emailPers := "CUS_pers_del", "SUB_pers_del", "tok_pers_del", "PLN_pro_monthly", "persdel@farmwell.test"
	subPers := models.WorkspaceSubscription{
		TeamID:                   personal5.ID,
		Plan:                     enums.WorkspacePlanPro.String(),
		BillingInterval:          &monthly,
		Status:                   enums.SubscriptionStatusActive.String(),
		PaystackCustomerCode:     &custPers,
		PaystackSubscriptionCode: &codePers,
		PaystackEmailToken:       &tokPers,
		PaystackPlanCode:         &planPers,
		BillingEmail:             &emailPers,
		CurrentPeriodStart:       &start,
		CurrentPeriodEnd:         &end,
	}
	if err := model.Create(client.Context(), &subPers); err != nil {
		t.Fatal(err)
	}

	sharedTeam, _ := billingSeedWorkspace(t, client, "Shared Keep Farm", "shared-keep-farm", enums.WorkspacePlanPro, owner5)
	if err := model.Create(client.Context(), &models.Membership{TeamID: sharedTeam.ID, UserID: otherAdmin.ID, Role: enums.TeamRoleAdmin.String()}); err != nil {
		t.Fatal(err)
	}
	custShared, codeShared, tokShared, planShared, emailShared := "CUS_shared_keep", "SUB_shared_keep", "tok_shared_keep", "PLN_pro_monthly", "shared@farmwell.test"
	subShared := models.WorkspaceSubscription{
		TeamID:                   sharedTeam.ID,
		Plan:                     enums.WorkspacePlanPro.String(),
		BillingInterval:          &monthly,
		Status:                   enums.SubscriptionStatusActive.String(),
		PaystackCustomerCode:     &custShared,
		PaystackSubscriptionCode: &codeShared,
		PaystackEmailToken:       &tokShared,
		PaystackPlanCode:         &planShared,
		BillingEmail:             &emailShared,
		CurrentPeriodStart:       &start,
		CurrentPeriodEnd:         &end,
	}
	if err := model.Create(client.Context(), &subShared); err != nil {
		t.Fatal(err)
	}

	client.ActingAs(&owner5).WithoutRedirects().
		DeleteJSON("/settings/profile", map[string]any{"password": "password"}).
		AssertRedirect("/").
		AssertGuest()
	client.AssertModelMissing(&owner5)

	client.Refresh(&personal5)
	if personal5.DeletedAt == nil {
		t.Fatalf("expected personal team soft-deleted on account deletion")
	}
	if !hasDisableCall("SUB_pers_del:tok_pers_del") {
		t.Fatalf("expected Paystack disable call for SUB_pers_del:tok_pers_del, got %v", disabledCalls)
	}
	subSharedAfter, err := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", sharedTeam.ID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if subSharedAfter.Status != enums.SubscriptionStatusActive.String() || subSharedAfter.PaystackSubscriptionCode == nil || *subSharedAfter.PaystackSubscriptionCode != codeShared {
		t.Fatalf("expected shared team subscription kept active, got %+v", subSharedAfter)
	}
	if hasDisableCall("SUB_shared_keep:tok_shared_keep") {
		t.Fatalf("did not expect shared team subscription to be disabled, got %v", disabledCalls)
	}
}

func TestBillingInvitedMemberAccountDeletionSparesOwnersPersonalWorkspace(t *testing.T) {
	var (
		mu            sync.Mutex
		disabledCalls []string
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/subscription/disable":
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			disabledCalls = append(disabledCalls, body["code"]+":"+body["token"])
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{"status": true})
		default:
			http.Error(w, "unexpected path: "+r.URL.Path, http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := billingNewClient(t, map[string]string{"PAYSTACK_BASE_URL": srv.URL})
	now := date.Now(client.Context()).UTC().Truncate(time.Second)
	monthly := enums.BillingIntervalMonthly.String()
	start := now.Add(-10 * 24 * time.Hour)
	end := now.Add(20 * 24 * time.Hour)

	personalOwner := client.Create(factories.User)
	ownerPers := models.Team{Name: "Owner Personal", Slug: "owner-personal-inv", IsPersonal: true}
	if personalOwner.CurrentTeamID != nil {
		if existing, err := model.Find[models.Team](client.Context(), *personalOwner.CurrentTeamID); err == nil && existing.IsPersonal {
			ownerPers = existing
		} else {
			if err := model.Create(client.Context(), &ownerPers); err != nil {
				t.Fatal(err)
			}
			if err := model.Create(client.Context(), &models.Membership{TeamID: ownerPers.ID, UserID: personalOwner.ID, Role: enums.TeamRoleOwner.String()}); err != nil {
				t.Fatal(err)
			}
		}
	} else {
		if err := model.Create(client.Context(), &ownerPers); err != nil {
			t.Fatal(err)
		}
		if err := model.Create(client.Context(), &models.Membership{TeamID: ownerPers.ID, UserID: personalOwner.ID, Role: enums.TeamRoleOwner.String()}); err != nil {
			t.Fatal(err)
		}
	}

	cust, code, tok, plan, email := "CUS_owner_pers", "SUB_owner_pers", "tok_owner_pers", "PLN_pro_monthly", "ownerpers@farmwell.test"
	sub := models.WorkspaceSubscription{
		TeamID:                   ownerPers.ID,
		Plan:                     enums.WorkspacePlanPro.String(),
		BillingInterval:          &monthly,
		Status:                   enums.SubscriptionStatusActive.String(),
		PaystackCustomerCode:     &cust,
		PaystackSubscriptionCode: &code,
		PaystackEmailToken:       &tok,
		PaystackPlanCode:         &plan,
		BillingEmail:             &email,
		CurrentPeriodStart:       &start,
		CurrentPeriodEnd:         &end,
	}
	if err := model.Create(client.Context(), &sub); err != nil {
		t.Fatal(err)
	}

	invitedOperator := client.Create(factories.User)
	invitedAdmin := client.Create(factories.User)
	invitedMember := client.Create(factories.User)
	for _, entry := range []struct {
		user models.User
		role enums.TeamRole
	}{
		{invitedOperator, enums.TeamRoleOperator},
		{invitedAdmin, enums.TeamRoleAdmin},
		{invitedMember, enums.TeamRoleMember},
	} {
		if err := model.Create(client.Context(), &models.Membership{
			TeamID: ownerPers.ID,
			UserID: entry.user.ID,
			Role:   entry.role.String(),
		}); err != nil {
			t.Fatal(err)
		}
	}
	if err := model.Update(client.Context(), &invitedMember, db.Values{"current_team_id": ownerPers.ID}); err != nil {
		t.Fatal(err)
	}

	assertOwnerPersIntact := func(label string) {
		t.Helper()
		client.Refresh(&ownerPers)
		if ownerPers.DeletedAt != nil {
			t.Fatalf("%s: expected owner personal workspace kept alive, got deleted_at=%v", label, ownerPers.DeletedAt)
		}
		gotSub, err := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", ownerPers.ID).First(client.Context())
		if err != nil {
			t.Fatal(err)
		}
		if gotSub.Status != enums.SubscriptionStatusActive.String() || gotSub.PaystackSubscriptionCode == nil || *gotSub.PaystackSubscriptionCode != code {
			t.Fatalf("%s: expected owner personal subscription active (%s), got %+v", label, code, gotSub)
		}
		mu.Lock()
		calls := append([]string(nil), disabledCalls...)
		mu.Unlock()
		if len(calls) != 0 {
			t.Fatalf("%s: expected no Paystack disable calls, got %v", label, calls)
		}
	}

	// Deleting an invited operator leaves the owner's personal workspace and billing intact.
	client.ActingAs(&invitedOperator).WithoutRedirects().
		DeleteJSON("/settings/profile", map[string]any{"password": "password"}).
		AssertRedirect("/").
		AssertGuest()
	client.AssertModelMissing(&invitedOperator)
	assertOwnerPersIntact("after operator deletion")

	// Deleting an invited admin leaves the owner's personal workspace and billing intact.
	client.ActingAs(&invitedAdmin).WithoutRedirects().
		DeleteJSON("/settings/profile", map[string]any{"password": "password"}).
		AssertRedirect("/").
		AssertGuest()
	client.AssertModelMissing(&invitedAdmin)
	assertOwnerPersIntact("after admin deletion")

	// Deleting the personal workspace owner soft-deletes it, disables Paystack, clears memberships,
	// and switches the remaining member off the deleted personal workspace.
	client.ActingAs(&personalOwner).WithoutRedirects().
		DeleteJSON("/settings/profile", map[string]any{"password": "password"}).
		AssertRedirect("/").
		AssertGuest()
	client.AssertModelMissing(&personalOwner)

	client.Refresh(&ownerPers)
	if ownerPers.DeletedAt == nil {
		t.Fatalf("expected owner personal workspace soft-deleted after owner deletion")
	}
	remainingMembers, err := db.Table("team_members").Where("team_id", "=", ownerPers.ID).Count(client.Context())
	if err != nil || remainingMembers != 0 {
		t.Fatalf("expected owner personal workspace members cleared, got count=%d err=%v", remainingMembers, err)
	}
	client.Refresh(&invitedMember)
	if invitedMember.CurrentTeamID != nil && *invitedMember.CurrentTeamID == ownerPers.ID {
		t.Fatalf("expected remaining member switched off deleted personal workspace %d", ownerPers.ID)
	}
	mu.Lock()
	finalCalls := append([]string(nil), disabledCalls...)
	mu.Unlock()
	if len(finalCalls) != 1 || finalCalls[0] != "SUB_owner_pers:tok_owner_pers" {
		t.Fatalf("expected [SUB_owner_pers:tok_owner_pers] disabled on owner deletion, got %v", finalCalls)
	}
}

func TestBillingRenewalDeliveredAfterCancelPreservesPaidPeriod(t *testing.T) {
	var (
		mu            sync.Mutex
		disabledCalls []string
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/subscription/disable":
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			disabledCalls = append(disabledCalls, body["code"]+":"+body["token"])
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{"status": true})
		default:
			http.Error(w, "unexpected path: "+r.URL.Path, http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := billingNewClient(t, map[string]string{"PAYSTACK_BASE_URL": srv.URL})
	now := date.Now(client.Context()).UTC().Truncate(time.Second)
	monthly := enums.BillingIntervalMonthly.String()

	sendModern := func(body []byte) {
		t.Helper()
		sig := billingModernSignature(body, billingTestWebhookSecret, date.Now(client.Context()).UTC().Unix())
		client.WithHeader("Paystack-Signature", sig).
			PostBody("/webhooks/paystack", "application/json", body).
			AssertOK()
	}

	// Sub-case A: non_renewing subscription receives delayed renewal charge.success for SUB_ren_1 collected before cancel.
	owner1 := client.Create(factories.User)
	team1, _ := billingSeedWorkspace(t, client, "Renewal Cancel NR", "renewal-cancel-nr", enums.WorkspacePlanPro, owner1)
	start1 := now.Add(-30 * 24 * time.Hour)
	end1 := now.Add(2 * time.Hour)
	cust1, code1, tok1, plan1, email1 := "CUS_ren_1", "SUB_ren_1", "tok_ren_1", "PLN_pro_monthly", "ren1@farmwell.test"
	sub1 := models.WorkspaceSubscription{
		TeamID:                   team1.ID,
		Plan:                     enums.WorkspacePlanPro.String(),
		BillingInterval:          &monthly,
		Status:                   enums.SubscriptionStatusActive.String(),
		PaystackCustomerCode:     &cust1,
		PaystackSubscriptionCode: &code1,
		PaystackEmailToken:       &tok1,
		PaystackPlanCode:         &plan1,
		BillingEmail:             &email1,
		CurrentPeriodStart:       &start1,
		CurrentPeriodEnd:         &end1,
	}
	if err := model.Create(client.Context(), &sub1); err != nil {
		t.Fatal(err)
	}

	client.ActingAs(&owner1).WithoutRedirects().
		Post(middleware.TeamPath(team1.Slug, "billing/cancel"), url.Values{}).
		AssertRedirect(middleware.TeamPath(team1.Slug, "billing"))

	sub1Canceled, err := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", team1.ID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if sub1Canceled.Status != enums.SubscriptionStatusNonRenewing.String() || sub1Canceled.CanceledAt == nil {
		t.Fatalf("expected non_renewing with canceled_at set, got %+v", sub1Canceled)
	}
	canceledAt1 := sub1Canceled.CanceledAt.UTC()
	paidAt1 := canceledAt1.Add(-5 * time.Minute).Truncate(time.Second)
	expectedEnd1 := billingAddClampedMonth(paidAt1)

	sendModern([]byte(fmt.Sprintf(`{
		"event": "charge.success",
		"data": {
			"id": 771001,
			"reference": "fw-ren-1-late",
			"amount": 1500000,
			"currency": "NGN",
			"paid_at": "%s",
			"plan": "PLN_pro_monthly",
			"customer": {"customer_code": "CUS_ren_1", "email": "%s"},
			"subscription": {"subscription_code": "SUB_ren_1", "email_token": "tok_ren_1"},
			"metadata": {"team_id": %d, "plan": "pro", "billing_interval": "monthly"}
		}
	}`, paidAt1.Format(time.RFC3339), email1, team1.ID)))

	sub1After, err := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", team1.ID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if sub1After.Status != enums.SubscriptionStatusNonRenewing.String() {
		t.Fatalf("expected status to remain non_renewing, got %+v", sub1After)
	}
	if sub1After.CanceledAt == nil || !sub1After.CanceledAt.UTC().Equal(canceledAt1) {
		t.Fatalf("expected canceled_at preserved (%s), got %v", canceledAt1, sub1After.CanceledAt)
	}
	if sub1After.CurrentPeriodStart == nil || !sub1After.CurrentPeriodStart.UTC().Equal(paidAt1) {
		t.Fatalf("expected current_period_start=%s, got %v", paidAt1, sub1After.CurrentPeriodStart)
	}
	if sub1After.CurrentPeriodEnd == nil || !sub1After.CurrentPeriodEnd.UTC().Equal(expectedEnd1) {
		t.Fatalf("expected current_period_end=%s, got %v", expectedEnd1, sub1After.CurrentPeriodEnd)
	}
	ent1, err := teamactions.ResolveWorkspaceEntitlement(client.Context(), &team1)
	if err != nil || ent1.EffectivePlan != enums.WorkspacePlanPro || ent1.Status != enums.SubscriptionStatusNonRenewing.String() {
		t.Fatalf("expected non_renewing Pro entitlement, got %+v err=%v", ent1, err)
	}
	cleanupCount1, err := db.Table("billing_subscription_cleanups").Where("paystack_subscription_code", "=", code1).Count(client.Context())
	if err != nil || cleanupCount1 != 0 {
		t.Fatalf("expected no cleanup row for SUB_ren_1, got count=%d err=%v", cleanupCount1, err)
	}
	mu.Lock()
	callsAfterA := append([]string(nil), disabledCalls...)
	mu.Unlock()
	if len(callsAfterA) != 1 || callsAfterA[0] != "SUB_ren_1:tok_ren_1" {
		t.Fatalf("expected only initial cancel disable for SUB_ren_1, got %v", callsAfterA)
	}

	// Sub-case D: same-period payment collected before cancel is a no-op.
	sendModern([]byte(fmt.Sprintf(`{
		"event": "charge.success",
		"data": {
			"id": 771002,
			"reference": "fw-ren-1-same-period",
			"amount": 1500000,
			"currency": "NGN",
			"paid_at": "%s",
			"plan": "PLN_pro_monthly",
			"customer": {"customer_code": "CUS_ren_1", "email": "%s"},
			"subscription": {"subscription_code": "SUB_ren_1", "email_token": "tok_ren_1"},
			"metadata": {"team_id": %d, "plan": "pro", "billing_interval": "monthly"}
		}
	}`, start1.Format(time.RFC3339), email1, team1.ID)))

	sub1Same, err := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", team1.ID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if sub1Same.CurrentPeriodStart == nil || !sub1Same.CurrentPeriodStart.UTC().Equal(paidAt1) ||
		sub1Same.CurrentPeriodEnd == nil || !sub1Same.CurrentPeriodEnd.UTC().Equal(expectedEnd1) ||
		sub1Same.Status != enums.SubscriptionStatusNonRenewing.String() ||
		sub1Same.CanceledAt == nil || !sub1Same.CanceledAt.UTC().Equal(canceledAt1) {
		t.Fatalf("expected same-period payment to be a no-op, got %+v", sub1Same)
	}

	// Sub-case C: stale payment for a different subscription collected before cancel is rejected and disabled.
	sendModern([]byte(fmt.Sprintf(`{
		"event": "charge.success",
		"data": {
			"id": 771003,
			"reference": "fw-ren-1-other-sub",
			"amount": 1500000,
			"currency": "NGN",
			"paid_at": "%s",
			"plan": "PLN_pro_monthly",
			"customer": {"customer_code": "CUS_ren_1", "email": "%s"},
			"subscription": {"subscription_code": "SUB_other_stale", "email_token": "tok_other_stale"},
			"metadata": {"team_id": %d, "plan": "pro", "billing_interval": "monthly"}
		}
	}`, canceledAt1.Add(-10*time.Minute).Format(time.RFC3339), email1, team1.ID)))

	sub1Other, err := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", team1.ID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if sub1Other.PaystackSubscriptionCode == nil || *sub1Other.PaystackSubscriptionCode != code1 ||
		sub1Other.CurrentPeriodEnd == nil || !sub1Other.CurrentPeriodEnd.UTC().Equal(expectedEnd1) {
		t.Fatalf("expected different stale subscription not to alter SUB_ren_1, got %+v", sub1Other)
	}
	otherCleanup, err := model.Query[models.BillingSubscriptionCleanup]().WhereEq("paystack_subscription_code", "SUB_other_stale").First(client.Context())
	if err != nil || otherCleanup.CompletedAt == nil {
		t.Fatalf("expected completed cleanup for SUB_other_stale, got %+v err=%v", otherCleanup, err)
	}
	mu.Lock()
	callsAfterC := append([]string(nil), disabledCalls...)
	mu.Unlock()
	if len(callsAfterC) != 2 || callsAfterC[1] != "SUB_other_stale:tok_other_stale" {
		t.Fatalf("expected SUB_other_stale:tok_other_stale disabled, got %v", callsAfterC)
	}

	// Sub-case B: canceled subscription after period lapse receives renewal webhook omitting subscription_code.
	owner2 := client.Create(factories.User)
	team2, _ := billingSeedWorkspace(t, client, "Renewal Cancel Lapsed", "renewal-cancel-lapsed", enums.WorkspacePlanPro, owner2)
	start2 := now.Add(-30*24*time.Hour - time.Hour)
	end2 := now.Add(-1 * time.Hour)
	cust2, code2, tok2, plan2, email2 := "CUS_ren_2", "SUB_ren_2", "tok_ren_2", "PLN_pro_monthly", "ren2@farmwell.test"
	sub2 := models.WorkspaceSubscription{
		TeamID:                   team2.ID,
		Plan:                     enums.WorkspacePlanPro.String(),
		BillingInterval:          &monthly,
		Status:                   enums.SubscriptionStatusPastDue.String(),
		PaystackCustomerCode:     &cust2,
		PaystackSubscriptionCode: &code2,
		PaystackEmailToken:       &tok2,
		PaystackPlanCode:         &plan2,
		BillingEmail:             &email2,
		CurrentPeriodStart:       &start2,
		CurrentPeriodEnd:         &end2,
	}
	if err := model.Create(client.Context(), &sub2); err != nil {
		t.Fatal(err)
	}

	client.ActingAs(&owner2).WithoutRedirects().
		Post(middleware.TeamPath(team2.Slug, "billing/cancel"), url.Values{}).
		AssertRedirect(middleware.TeamPath(team2.Slug, "billing"))

	sub2Canceled, err := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", team2.ID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if sub2Canceled.Status != enums.SubscriptionStatusCanceled.String() || sub2Canceled.CanceledAt == nil {
		t.Fatalf("expected canceled status after lapsed cancel, got %+v", sub2Canceled)
	}
	canceledAt2 := sub2Canceled.CanceledAt.UTC()
	paidAt2 := canceledAt2.Add(-30 * time.Minute).Truncate(time.Second)
	expectedEnd2 := billingAddClampedMonth(paidAt2)

	sendModern([]byte(fmt.Sprintf(`{
		"event": "charge.success",
		"data": {
			"id": 771004,
			"reference": "fw-ren-2-no-subcode",
			"amount": 1500000,
			"currency": "NGN",
			"paid_at": "%s",
			"plan": "PLN_pro_monthly",
			"customer": {"customer_code": "CUS_ren_2", "email": "%s"},
			"metadata": {"team_id": %d, "plan": "pro", "billing_interval": "monthly"}
		}
	}`, paidAt2.Format(time.RFC3339), email2, team2.ID)))

	sub2After, err := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", team2.ID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if sub2After.Status != enums.SubscriptionStatusNonRenewing.String() {
		t.Fatalf("expected canceled subscription extended to non_renewing, got %+v", sub2After)
	}
	if sub2After.CanceledAt == nil || !sub2After.CanceledAt.UTC().Equal(canceledAt2) {
		t.Fatalf("expected canceled_at preserved (%s), got %v", canceledAt2, sub2After.CanceledAt)
	}
	if sub2After.CurrentPeriodEnd == nil || !sub2After.CurrentPeriodEnd.UTC().Equal(expectedEnd2) {
		t.Fatalf("expected current_period_end=%s, got %v", expectedEnd2, sub2After.CurrentPeriodEnd)
	}
	ent2, err := teamactions.ResolveWorkspaceEntitlement(client.Context(), &team2)
	if err != nil || ent2.EffectivePlan != enums.WorkspacePlanPro || ent2.Status != enums.SubscriptionStatusNonRenewing.String() {
		t.Fatalf("expected Pro non_renewing entitlement after renewal, got %+v err=%v", ent2, err)
	}

	// Traveling past the renewed period end immediately reverts entitlement to Starter.
	client.Travel(32 * 24 * time.Hour)
	ent2Elapsed, err := teamactions.ResolveWorkspaceEntitlement(client.Context(), &team2)
	if err != nil || ent2Elapsed.EffectivePlan != enums.WorkspacePlanStarter || ent2Elapsed.Status != enums.SubscriptionStatusExpired.String() {
		t.Fatalf("expected Starter expired entitlement after renewed period elapses, got %+v err=%v", ent2Elapsed, err)
	}
}

func TestBillingOpsNextQueueWakeSchedulesPendingCleanups(t *testing.T) {
	client := billingNewClient(t, nil)
	owner := client.Create(factories.User)
	team, _ := billingSeedWorkspace(t, client, "Wake Cleanup Farm", "wake-cleanup-farm", enums.WorkspacePlanStarter, owner)

	now := date.Now(client.Context()).UTC()
	expected := now.Truncate(15 * time.Minute).Add(15 * time.Minute).Unix()

	client.Command("ops:next-queue-wake").AssertSuccessful().AssertOutputContains("0")

	cleanup := models.BillingSubscriptionCleanup{
		TeamID:                   team.ID,
		PaystackSubscriptionCode: "SUB_wake_cleanup",
		PaystackEmailToken:       "tok_wake_cleanup",
		Attempts:                 0,
	}
	if err := model.Create(client.Context(), &cleanup); err != nil {
		t.Fatal(err)
	}

	out := client.Command("ops:next-queue-wake").AssertSuccessful()
	if !strings.Contains(out.Stdout, fmt.Sprintf("%d", expected)) {
		t.Fatalf("expected next queue wake %d for pending cleanup, got %q", expected, out.Stdout)
	}

	// Exhausting rapid retry attempts stops 15-minute wakes (still retried at housekeeping hours).
	if err := model.Update(client.Context(), &cleanup, db.Values{"attempts": 12}); err != nil {
		t.Fatal(err)
	}
	client.Command("ops:next-queue-wake").AssertSuccessful().AssertOutputContains("0")

	// Completed cleanups never wake the queue.
	if err := model.Update(client.Context(), &cleanup, db.Values{"attempts": 1, "completed_at": now}); err != nil {
		t.Fatal(err)
	}
	client.Command("ops:next-queue-wake").AssertSuccessful().AssertOutputContains("0")
}

func TestBillingTrialReminderMarkerRollsBackWhenNotificationQueueingFails(t *testing.T) {
	client := billingNewClient(t, nil)
	now := date.Now(client.Context()).UTC().Truncate(time.Second)
	trialPlan := enums.WorkspacePlanPro.String()

	owner := client.Create(factories.User)
	admin := client.Create(factories.User)
	team, _ := billingSeedWorkspace(t, client, "Atomic Reminder Farm", "atomic-reminder-farm", enums.WorkspacePlanStarter, owner)
	if err := model.Create(client.Context(), &models.Membership{
		TeamID: team.ID,
		UserID: admin.ID,
		Role:   enums.TeamRoleAdmin.String(),
	}); err != nil {
		t.Fatal(err)
	}

	started := now.Add(-47 * 24 * time.Hour)
	ends14d := now.Add(13 * 24 * time.Hour)
	sub := models.WorkspaceSubscription{
		TeamID:         team.ID,
		Plan:           enums.WorkspacePlanStarter.String(),
		Status:         enums.SubscriptionStatusTrialing.String(),
		TrialPlan:      &trialPlan,
		TrialStartedAt: &started,
		TrialEndsAt:    &ends14d,
	}
	if err := model.Create(client.Context(), &sub); err != nil {
		t.Fatal(err)
	}

	// Simulate a failure when inserting the second billing admin's notification row.
	if _, err := db.Exec(client.Context(), `
		CREATE TRIGGER fail_second_billing_notice
		BEFORE INSERT ON workspace_notifications
		WHEN (SELECT COUNT(*) FROM workspace_notifications WHERE event_key = NEW.event_key) >= 1
		BEGIN
			SELECT RAISE(ABORT, 'simulated notification failure');
		END;
	`); err != nil {
		t.Fatalf("create trigger: %v", err)
	}

	if _, err := billingactions.ReconcileSubscriptions(client.Context()); err == nil {
		t.Fatalf("expected ReconcileSubscriptions to fail when 2nd admin notification aborts")
	}

	subMid, err := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", team.ID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if subMid.TrialRemindersSent != nil {
		if _, sent := subMid.TrialRemindersSent.V["14d"]; sent {
			t.Fatalf("expected 14d marker rolled back on failure, got %+v", subMid.TrialRemindersSent.V)
		}
	}
	noticeCountMid, err := db.Table("workspace_notifications").Where("team_id", "=", team.ID).Count(client.Context())
	if err != nil || noticeCountMid != 0 {
		t.Fatalf("expected 0 partial notifications after rollback, got count=%d err=%v", noticeCountMid, err)
	}

	if _, err := db.Exec(client.Context(), `DROP TRIGGER fail_second_billing_notice`); err != nil {
		t.Fatalf("drop trigger: %v", err)
	}

	res, err := billingactions.ReconcileSubscriptions(client.Context())
	if err != nil || res.Reminders14dSent != 1 {
		t.Fatalf("expected retry to send 14d reminder cleanly, got res=%+v err=%v", res, err)
	}
	subAfter14d, err := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", team.ID).First(client.Context())
	if err != nil || subAfter14d.TrialRemindersSent == nil || subAfter14d.TrialRemindersSent.V["14d"] == "" {
		t.Fatalf("expected 14d marker persisted after retry, got %+v err=%v", subAfter14d, err)
	}
	noticeCount14d, err := db.Table("workspace_notifications").
		Where("team_id", "=", team.ID).
		Where("kind", "=", "billing.trial_reminder").
		Count(client.Context())
	if err != nil || noticeCount14d != 2 {
		t.Fatalf("expected both billing admins notified for 14d reminder, got count=%d err=%v", noticeCount14d, err)
	}

	// Verify 0d trial expiry also rolls back status, marker, and partial notifications on failure.
	endsExpired := now.Add(-1 * time.Hour)
	if err := model.Update(client.Context(), &subAfter14d, db.Values{"trial_ends_at": endsExpired}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(client.Context(), `
		CREATE TRIGGER fail_second_billing_notice
		BEFORE INSERT ON workspace_notifications
		WHEN (SELECT COUNT(*) FROM workspace_notifications WHERE event_key = NEW.event_key) >= 1
		BEGIN
			SELECT RAISE(ABORT, 'simulated expiry notification failure');
		END;
	`); err != nil {
		t.Fatalf("recreate trigger: %v", err)
	}

	if _, err := billingactions.ReconcileSubscriptions(client.Context()); err == nil {
		t.Fatalf("expected ReconcileSubscriptions to fail when 2nd expiry notification aborts")
	}
	subExpMid, err := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", team.ID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if subExpMid.Status != enums.SubscriptionStatusTrialing.String() {
		t.Fatalf("expected trialing status preserved after expiry notification rollback, got %+v", subExpMid)
	}
	expNoticeMid, err := db.Table("workspace_notifications").
		Where("team_id", "=", team.ID).
		Where("kind", "=", "billing.trial_expired").
		Count(client.Context())
	if err != nil || expNoticeMid != 0 {
		t.Fatalf("expected 0 expiry notifications after rollback, got count=%d err=%v", expNoticeMid, err)
	}

	if _, err := db.Exec(client.Context(), `DROP TRIGGER fail_second_billing_notice`); err != nil {
		t.Fatalf("drop trigger: %v", err)
	}

	resExp, err := billingactions.ReconcileSubscriptions(client.Context())
	if err != nil || resExp.ExpiredTrials != 1 {
		t.Fatalf("expected retry to expire trial cleanly, got res=%+v err=%v", resExp, err)
	}
	subExpAfter, err := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", team.ID).First(client.Context())
	if err != nil || subExpAfter.Status != enums.SubscriptionStatusExpired.String() || subExpAfter.TrialRemindersSent.V["0d"] == "" {
		t.Fatalf("expected expired status and 0d marker after retry, got %+v err=%v", subExpAfter, err)
	}
	expNoticeAfter, err := db.Table("workspace_notifications").
		Where("team_id", "=", team.ID).
		Where("kind", "=", "billing.trial_expired").
		Count(client.Context())
	if err != nil || expNoticeAfter != 2 {
		t.Fatalf("expected both billing admins notified on trial expiry, got count=%d err=%v", expNoticeAfter, err)
	}
}

func billingAddClampedMonth(t time.Time) time.Time {
	u := t.UTC()
	totalMonths := int(u.Month()) - 1 + 1
	targetYear := u.Year() + totalMonths/12
	targetMonth := time.Month(totalMonths%12 + 1)
	lastDay := time.Date(targetYear, targetMonth+1, 0, 0, 0, 0, 0, time.UTC).Day()
	day := u.Day()
	if day > lastDay {
		day = lastDay
	}
	return time.Date(targetYear, targetMonth, day, u.Hour(), u.Minute(), u.Second(), u.Nanosecond(), time.UTC)
}

func TestBillingMonthEndPeriodBoundaryClampingAndProviderSync(t *testing.T) {
	client := billingNewClient(t, nil)
	monthly := enums.BillingIntervalMonthly.String()

	travelTo := func(target time.Time) {
		t.Helper()
		client.Travel(target.Sub(date.Now(client.Context()).UTC()))
	}
	sendModern := func(body []byte) {
		t.Helper()
		sig := billingModernSignature(body, billingTestWebhookSecret, date.Now(client.Context()).UTC().Unix())
		client.WithHeader("Paystack-Signature", sig).
			PostBody("/webhooks/paystack", "application/json", body).
			AssertOK()
	}

	jan31 := time.Date(2027, time.January, 31, 15, 0, 0, 0, time.UTC)
	feb28Midnight := time.Date(2027, time.February, 28, 0, 0, 0, 0, time.UTC)
	feb28SameTime := time.Date(2027, time.February, 28, 15, 0, 0, 0, time.UTC)
	mar03Overflow := time.Date(2027, time.March, 3, 15, 0, 0, 0, time.UTC)
	travelTo(jan31)

	// Sub-case A: monthly charge.success on 2027-01-31 without next_payment_date clamps to 2027-02-28 (not 2027-03-03).
	ownerA := client.Create(factories.User)
	teamA, _ := billingSeedWorkspace(t, client, "Month End Clamp A", "month-end-clamp-a", enums.WorkspacePlanStarter, ownerA)
	emailA := "me-a@farmwell.test"
	sendModern([]byte(fmt.Sprintf(`{
		"event": "charge.success",
		"data": {
			"id": 910001,
			"reference": "fw-me-a",
			"amount": 1500000,
			"currency": "NGN",
			"paid_at": "%s",
			"plan": "PLN_pro_monthly",
			"customer": {"customer_code": "CUS_me_a", "email": "%s"},
			"subscription": {"subscription_code": "SUB_me_a", "email_token": "tok_me_a"},
			"metadata": {"team_id": %d, "plan": "pro", "billing_interval": "monthly"}
		}
	}`, jan31.Format(time.RFC3339), emailA, teamA.ID)))

	subA, err := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", teamA.ID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if subA.CurrentPeriodEnd == nil || !subA.CurrentPeriodEnd.UTC().Equal(feb28SameTime) {
		t.Fatalf("expected clamped period end %s, got %v", feb28SameTime, subA.CurrentPeriodEnd)
	}

	// Sub-case B1: direct subscription.create reporting 2027-02-28T00:00:00Z tightens CurrentPeriodEnd.
	sendModern([]byte(fmt.Sprintf(`{
		"event": "subscription.create",
		"data": {
			"subscription_code": "SUB_me_a",
			"email_token": "tok_me_a",
			"createdAt": "%s",
			"next_payment_date": "%s",
			"customer": {"customer_code": "CUS_me_a", "email": "%s"},
			"plan": {"plan_code": "PLN_pro_monthly"}
		}
	}`, jan31.Format(time.RFC3339), feb28Midnight.Format(time.RFC3339), emailA)))

	subAAfter, err := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", teamA.ID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if subAAfter.CurrentPeriodEnd == nil || !subAAfter.CurrentPeriodEnd.UTC().Equal(feb28Midnight) {
		t.Fatalf("expected tightened provider period end %s, got %v", feb28Midnight, subAAfter.CurrentPeriodEnd)
	}

	// Sub-case B2: existing overflowed row (2027-03-03) is tightened to 2027-02-28 by direct subscription.create.
	ownerB := client.Create(factories.User)
	teamB, _ := billingSeedWorkspace(t, client, "Month End Overflow B", "month-end-overflow-b", enums.WorkspacePlanPro, ownerB)
	custB, codeB, planB, emailB := "CUS_me_b", "SUB_me_b", "PLN_pro_monthly", "me-b@farmwell.test"
	subBSeed := models.WorkspaceSubscription{
		TeamID:                   teamB.ID,
		Plan:                     enums.WorkspacePlanPro.String(),
		BillingInterval:          &monthly,
		Status:                   enums.SubscriptionStatusActive.String(),
		PaystackCustomerCode:     &custB,
		PaystackSubscriptionCode: &codeB,
		PaystackPlanCode:         &planB,
		BillingEmail:             &emailB,
		CurrentPeriodStart:       &jan31,
		CurrentPeriodEnd:         &mar03Overflow,
	}
	if err := model.Create(client.Context(), &subBSeed); err != nil {
		t.Fatal(err)
	}
	sendModern([]byte(fmt.Sprintf(`{
		"event": "subscription.create",
		"data": {
			"subscription_code": "SUB_me_b",
			"email_token": "tok_me_b",
			"createdAt": "%s",
			"next_payment_date": "%s",
			"customer": {"customer_code": "CUS_me_b", "email": "%s"},
			"plan": {"plan_code": "PLN_pro_monthly"}
		}
	}`, jan31.Format(time.RFC3339), feb28SameTime.Format(time.RFC3339), emailB)))

	subBAfter, err := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", teamB.ID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if subBAfter.CurrentPeriodEnd == nil || !subBAfter.CurrentPeriodEnd.UTC().Equal(feb28SameTime) {
		t.Fatalf("expected overflowed row tightened to %s, got %v", feb28SameTime, subBAfter.CurrentPeriodEnd)
	}

	// Sub-case C: preserved subscription.create correlated via ReconcilePendingSubscriptionCreates tightens overflowed end.
	ownerC := client.Create(factories.User)
	teamC, _ := billingSeedWorkspace(t, client, "Month End Sched C", "month-end-sched-c", enums.WorkspacePlanPro, ownerC)
	custC, codeC, planC, emailC := "CUS_me_sched", "SUB_me_sched", "PLN_pro_monthly", "me-sched@farmwell.test"
	subCSeed := models.WorkspaceSubscription{
		TeamID:                   teamC.ID,
		Plan:                     enums.WorkspacePlanPro.String(),
		BillingInterval:          &monthly,
		Status:                   enums.SubscriptionStatusActive.String(),
		PaystackCustomerCode:     &custC,
		PaystackSubscriptionCode: &codeC,
		PaystackEmailToken:       nil,
		PaystackPlanCode:         &planC,
		BillingEmail:             &emailC,
		CurrentPeriodStart:       &jan31,
		CurrentPeriodEnd:         &mar03Overflow,
	}
	if err := model.Create(client.Context(), &subCSeed); err != nil {
		t.Fatal(err)
	}
	schedPayload := fmt.Sprintf(`{
		"event": "subscription.create",
		"data": {
			"subscription_code": "SUB_me_sched",
			"email_token": "tok_me_sched",
			"created_at": "%s",
			"next_payment_date": "%s",
			"customer": {"customer_code": "CUS_me_sched", "email": "%s"},
			"plan": {"plan_code": "PLN_pro_monthly"}
		}
	}`, jan31.Format(time.RFC3339), feb28Midnight.Format(time.RFC3339), emailC)
	if err := db.Table("billing_webhook_events").Insert(client.Context(), db.Values{
		"event_key":  "me-sched-create-ev",
		"event_type": "subscription.create",
		"payload":    schedPayload,
		"created_at": jan31,
		"updated_at": jan31,
	}); err != nil {
		t.Fatalf("insert preserved event: %v", err)
	}

	linked, err := billingactions.ReconcilePendingSubscriptionCreates(client.Context())
	if err != nil || linked != 1 {
		t.Fatalf("expected ReconcilePendingSubscriptionCreates linked=1 err=nil, got linked=%d err=%v", linked, err)
	}
	subCAfter, err := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", teamC.ID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if subCAfter.PaystackEmailToken == nil || *subCAfter.PaystackEmailToken != "tok_me_sched" {
		t.Fatalf("expected tok_me_sched attached, got %+v", subCAfter)
	}
	if subCAfter.CurrentPeriodEnd == nil || !subCAfter.CurrentPeriodEnd.UTC().Equal(feb28Midnight) {
		t.Fatalf("expected scheduled correlation tightened to %s, got %v", feb28Midnight, subCAfter.CurrentPeriodEnd)
	}

	// Sub-case D1: charge.success supplying subscription.next_payment_date uses that exact boundary immediately.
	ownerD := client.Create(factories.User)
	teamD, _ := billingSeedWorkspace(t, client, "Month End Provider D", "month-end-provider-d", enums.WorkspacePlanStarter, ownerD)
	emailD := "me-d@farmwell.test"
	sendModern([]byte(fmt.Sprintf(`{
		"event": "charge.success",
		"data": {
			"id": 910002,
			"reference": "fw-me-d",
			"amount": 1500000,
			"currency": "NGN",
			"paid_at": "%s",
			"plan": "PLN_pro_monthly",
			"customer": {"customer_code": "CUS_me_d", "email": "%s"},
			"subscription": {
				"subscription_code": "SUB_me_d",
				"email_token": "tok_me_d",
				"next_payment_date": "%s"
			},
			"metadata": {"team_id": %d, "plan": "pro", "billing_interval": "monthly"}
		}
	}`, jan31.Format(time.RFC3339), emailD, feb28Midnight.Format(time.RFC3339), teamD.ID)))

	subD, err := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", teamD.ID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if subD.CurrentPeriodEnd == nil || !subD.CurrentPeriodEnd.UTC().Equal(feb28Midnight) {
		t.Fatalf("expected provider charge.success period end %s, got %v", feb28Midnight, subD.CurrentPeriodEnd)
	}

	// Sub-case B3: stale delayed cycle-1 subscription.create does NOT shrink a renewed cycle-2 row.
	feb28Start := time.Date(2027, time.February, 28, 10, 0, 0, 0, time.UTC)
	feb28Now := time.Date(2027, time.February, 28, 11, 0, 0, 0, time.UTC)
	mar28End := time.Date(2027, time.March, 28, 10, 0, 0, 0, time.UTC)
	travelTo(feb28Now)

	ownerCyc2 := client.Create(factories.User)
	teamCyc2, _ := billingSeedWorkspace(t, client, "Cycle 2 Guard", "cycle-2-guard", enums.WorkspacePlanPro, ownerCyc2)
	custCyc2, codeCyc2, planCyc2, emailCyc2 := "CUS_me_cyc2", "SUB_me_cyc2", "PLN_pro_monthly", "me-cyc2@farmwell.test"
	subCyc2Seed := models.WorkspaceSubscription{
		TeamID:                   teamCyc2.ID,
		Plan:                     enums.WorkspacePlanPro.String(),
		BillingInterval:          &monthly,
		Status:                   enums.SubscriptionStatusActive.String(),
		PaystackCustomerCode:     &custCyc2,
		PaystackSubscriptionCode: &codeCyc2,
		PaystackPlanCode:         &planCyc2,
		BillingEmail:             &emailCyc2,
		CurrentPeriodStart:       &feb28Start,
		CurrentPeriodEnd:         &mar28End,
	}
	if err := model.Create(client.Context(), &subCyc2Seed); err != nil {
		t.Fatal(err)
	}
	sendModern([]byte(fmt.Sprintf(`{
		"event": "subscription.create",
		"data": {
			"subscription_code": "SUB_me_cyc2",
			"email_token": "tok_me_cyc2",
			"created_at": "%s",
			"next_payment_date": "%s",
			"customer": {"customer_code": "CUS_me_cyc2", "email": "%s"},
			"plan": {"plan_code": "PLN_pro_monthly"}
		}
	}`, jan31.Format(time.RFC3339), feb28SameTime.Format(time.RFC3339), emailCyc2)))

	subCyc2After, err := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", teamCyc2.ID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if subCyc2After.CurrentPeriodEnd == nil || !subCyc2After.CurrentPeriodEnd.UTC().Equal(mar28End) {
		t.Fatalf("expected cycle-2 period end preserved (%s), got %v", mar28End, subCyc2After.CurrentPeriodEnd)
	}

	// Sub-case D2: leap-year monthly on 2028-01-31 clamps to 2028-02-29.
	leapJan31 := time.Date(2028, time.January, 31, 12, 0, 0, 0, time.UTC)
	leapFeb29 := time.Date(2028, time.February, 29, 12, 0, 0, 0, time.UTC)
	travelTo(leapJan31)

	ownerLeapM := client.Create(factories.User)
	teamLeapM, _ := billingSeedWorkspace(t, client, "Leap Monthly Farm", "leap-monthly-farm", enums.WorkspacePlanStarter, ownerLeapM)
	sendModern([]byte(fmt.Sprintf(`{
		"event": "charge.success",
		"data": {
			"id": 910003,
			"reference": "fw-me-leap-m",
			"amount": 1500000,
			"currency": "NGN",
			"paid_at": "%s",
			"plan": "PLN_pro_monthly",
			"customer": {"customer_code": "CUS_me_leap_m", "email": "leap-m@farmwell.test"},
			"subscription": {"subscription_code": "SUB_me_leap_m", "email_token": "tok_me_leap_m"},
			"metadata": {"team_id": %d, "plan": "pro", "billing_interval": "monthly"}
		}
	}`, leapJan31.Format(time.RFC3339), teamLeapM.ID)))

	subLeapM, err := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", teamLeapM.ID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if subLeapM.CurrentPeriodEnd == nil || !subLeapM.CurrentPeriodEnd.UTC().Equal(leapFeb29) {
		t.Fatalf("expected leap-year monthly clamped to %s, got %v", leapFeb29, subLeapM.CurrentPeriodEnd)
	}

	// Sub-case D3: annual on 2028-02-29 clamps to 2029-02-28.
	nonLeapFeb28 := time.Date(2029, time.February, 28, 12, 0, 0, 0, time.UTC)
	travelTo(leapFeb29)

	ownerLeapA := client.Create(factories.User)
	teamLeapA, _ := billingSeedWorkspace(t, client, "Leap Annual Farm", "leap-annual-farm", enums.WorkspacePlanStarter, ownerLeapA)
	sendModern([]byte(fmt.Sprintf(`{
		"event": "charge.success",
		"data": {
			"id": 910004,
			"reference": "fw-me-leap-a",
			"amount": 15000000,
			"currency": "NGN",
			"paid_at": "%s",
			"plan": "PLN_pro_annual",
			"customer": {"customer_code": "CUS_me_leap_a", "email": "leap-a@farmwell.test"},
			"subscription": {"subscription_code": "SUB_me_leap_a", "email_token": "tok_me_leap_a"},
			"metadata": {"team_id": %d, "plan": "pro", "billing_interval": "annual"}
		}
	}`, leapFeb29.Format(time.RFC3339), teamLeapA.ID)))

	subLeapA, err := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", teamLeapA.ID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if subLeapA.CurrentPeriodEnd == nil || !subLeapA.CurrentPeriodEnd.UTC().Equal(nonLeapFeb28) {
		t.Fatalf("expected leap-year annual clamped to %s, got %v", nonLeapFeb28, subLeapA.CurrentPeriodEnd)
	}
}

func TestBillingInvoicePaymentFailedWebhookRollsBackWhenNotificationQueueingFails(t *testing.T) {
	client := billingNewClient(t, nil)
	now := date.Now(client.Context()).UTC().Truncate(time.Second)
	monthly := enums.BillingIntervalMonthly.String()

	owner := client.Create(factories.User)
	admin := client.Create(factories.User)
	team, _ := billingSeedWorkspace(t, client, "Atomic Past Due Farm", "atomic-past-due-farm", enums.WorkspacePlanPro, owner)
	if err := model.Create(client.Context(), &models.Membership{
		TeamID: team.ID,
		UserID: admin.ID,
		Role:   enums.TeamRoleAdmin.String(),
	}); err != nil {
		t.Fatal(err)
	}

	cust, subCode, planCode := "CUS_atomic_pf", "SUB_atomic_pf", "PLN_pro_monthly"
	periodStart := now.Add(-32 * 24 * time.Hour)
	periodEnd := now.Add(-1 * 24 * time.Hour)
	sub := models.WorkspaceSubscription{
		TeamID:                   team.ID,
		Plan:                     enums.WorkspacePlanPro.String(),
		BillingInterval:          &monthly,
		Status:                   enums.SubscriptionStatusActive.String(),
		PaystackCustomerCode:     &cust,
		PaystackSubscriptionCode: &subCode,
		PaystackPlanCode:         &planCode,
		CurrentPeriodStart:       &periodStart,
		CurrentPeriodEnd:         &periodEnd,
	}
	if err := model.Create(client.Context(), &sub); err != nil {
		t.Fatal(err)
	}

	if _, err := db.Exec(client.Context(), `
		CREATE TRIGGER fail_second_pf_notice
		BEFORE INSERT ON workspace_notifications
		WHEN (SELECT COUNT(*) FROM workspace_notifications WHERE event_key = NEW.event_key) >= 1
		BEGIN
			SELECT RAISE(ABORT, 'simulated past_due notification failure');
		END;
	`); err != nil {
		t.Fatalf("create trigger: %v", err)
	}

	body := []byte(fmt.Sprintf(`{
		"event": "invoice.payment_failed",
		"data": {
			"invoice_code": "INV_atomic_pf",
			"created_at": "%s",
			"period_start": "%s",
			"period_end": "%s",
			"paid": false,
			"subscription": {"subscription_code": "SUB_atomic_pf"},
			"customer": {"customer_code": "CUS_atomic_pf"}
		}
	}`, now.Format(time.RFC3339), now.Format(time.RFC3339), now.Add(30*24*time.Hour).Format(time.RFC3339)))

	sig := billingModernSignature(body, billingTestWebhookSecret, date.Now(client.Context()).UTC().Unix())
	client.WithHeader("Paystack-Signature", sig).
		PostBody("/webhooks/paystack", "application/json", body).
		AssertStatus(http.StatusInternalServerError)

	subMid, err := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", team.ID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if subMid.Status != enums.SubscriptionStatusActive.String() {
		t.Fatalf("expected status to remain active on rollback, got %+v", subMid)
	}
	evMid, err := model.Query[models.BillingWebhookEvent]().WhereEq("event_type", "invoice.payment_failed").First(client.Context())
	if err != nil || evMid.ProcessedAt != nil {
		t.Fatalf("expected processed_at=nil on rollback, got ev=%+v err=%v", evMid, err)
	}
	noticeMid, err := db.Table("workspace_notifications").Where("team_id", "=", team.ID).Count(client.Context())
	if err != nil || noticeMid != 0 {
		t.Fatalf("expected 0 notifications on rollback, got count=%d err=%v", noticeMid, err)
	}
	auditMid, err := db.Table("audit_events").
		Where("team_id", "=", team.ID).
		Where("action", "=", "billing.payment_failed").
		Count(client.Context())
	if err != nil || auditMid != 0 {
		t.Fatalf("expected 0 billing.payment_failed audit events on rollback, got count=%d err=%v", auditMid, err)
	}

	if _, err := db.Exec(client.Context(), `DROP TRIGGER fail_second_pf_notice`); err != nil {
		t.Fatalf("drop trigger: %v", err)
	}

	retrySig := billingModernSignature(body, billingTestWebhookSecret, date.Now(client.Context()).UTC().Unix())
	retryRes := client.WithHeader("Paystack-Signature", retrySig).
		PostBody("/webhooks/paystack", "application/json", body).
		AssertOK()
	if !strings.Contains(string(retryRes.Body), `"status":"ok"`) {
		t.Fatalf("expected status=ok on retry, got %s", string(retryRes.Body))
	}

	subAfter, err := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", team.ID).First(client.Context())
	if err != nil || subAfter.Status != enums.SubscriptionStatusPastDue.String() {
		t.Fatalf("expected status=past_due after retry, got %+v err=%v", subAfter, err)
	}
	evAfter, err := model.Query[models.BillingWebhookEvent]().WhereEq("id", evMid.ID).First(client.Context())
	if err != nil || evAfter.ProcessedAt == nil {
		t.Fatalf("expected processed_at set after retry, got ev=%+v err=%v", evAfter, err)
	}
	noticeAfter, err := db.Table("workspace_notifications").
		Where("team_id", "=", team.ID).
		Where("kind", "=", "billing.past_due").
		Count(client.Context())
	if err != nil || noticeAfter != 2 {
		t.Fatalf("expected 2 billing.past_due notifications after retry, got count=%d err=%v", noticeAfter, err)
	}
	auditAfter, err := db.Table("audit_events").
		Where("team_id", "=", team.ID).
		Where("action", "=", "billing.payment_failed").
		Count(client.Context())
	if err != nil || auditAfter != 1 {
		t.Fatalf("expected 1 billing.payment_failed audit event after retry, got count=%d err=%v", auditAfter, err)
	}

	dupSig := billingModernSignature(body, billingTestWebhookSecret, date.Now(client.Context()).UTC().Unix())
	dupRes := client.WithHeader("Paystack-Signature", dupSig).
		PostBody("/webhooks/paystack", "application/json", body).
		AssertOK()
	if !strings.Contains(string(dupRes.Body), `"status":"duplicate"`) {
		t.Fatalf("expected status=duplicate on third delivery, got %s", string(dupRes.Body))
	}
	noticeDup, err := db.Table("workspace_notifications").
		Where("team_id", "=", team.ID).
		Where("kind", "=", "billing.past_due").
		Count(client.Context())
	if err != nil || noticeDup != 2 {
		t.Fatalf("expected notifications to stay 2 after duplicate, got count=%d err=%v", noticeDup, err)
	}
}

func TestBillingPlatformPlanOverridePreservesSyncingAndManagedPaystackSubscriptions(t *testing.T) {
	var (
		mu            sync.Mutex
		disabledCalls []string
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost && r.URL.Path == "/subscription/disable" {
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			disabledCalls = append(disabledCalls, body["code"]+":"+body["token"])
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{"status": true, "message": "Subscription disabled"})
			return
		}
		http.Error(w, "unexpected path: "+r.URL.Path, http.StatusNotFound)
	}))
	defer srv.Close()

	client := billingNewClient(t, map[string]string{"PAYSTACK_BASE_URL": srv.URL})
	now := date.Now(client.Context()).UTC().Truncate(time.Second)
	monthly := enums.BillingIntervalMonthly.String()
	admin := newSuperAdmin(client)
	adminClient := client.ActingAs(&admin).From("/platform")

	sendModern := func(body []byte) {
		t.Helper()
		sig := billingModernSignature(body, billingTestWebhookSecret, date.Now(client.Context()).UTC().Unix())
		client.WithHeader("Paystack-Signature", sig).
			PostBody("/webhooks/paystack", "application/json", body).
			AssertOK()
	}

	// Sub-case A: Active Paystack subscription awaiting subscription.create is blocked from override,
	// stays active, correlates subsequent subscription.create, and can still be canceled cleanly.
	ownerA := client.Create(factories.User)
	teamA, _ := billingSeedWorkspace(t, client, "Plat Sync Farm", "plat-sync-farm", enums.WorkspacePlanPro, ownerA)
	custA, planA, emailA := "CUS_plat_sync", "PLN_pro_monthly", "plat-sync@farmwell.test"
	startA, endA := now.Add(-1*time.Hour), now.Add(30*24*time.Hour)
	subA := models.WorkspaceSubscription{
		TeamID:               teamA.ID,
		Plan:                 enums.WorkspacePlanPro.String(),
		BillingInterval:      &monthly,
		Status:               enums.SubscriptionStatusActive.String(),
		PaystackCustomerCode: &custA,
		PaystackPlanCode:     &planA,
		BillingEmail:         &emailA,
		CurrentPeriodStart:   &startA,
		CurrentPeriodEnd:     &endA,
	}
	if err := model.Create(client.Context(), &subA); err != nil {
		t.Fatal(err)
	}

	adminClient.Patch("/platform/workspaces/"+teamA.Slug+"/plan", url.Values{
		"plan":   {"starter"},
		"reason": {"Test override while syncing"},
	}).AssertRedirectBackWithErrors("plan")

	subAAfterBlock, err := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", teamA.ID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if subAAfterBlock.Status != enums.SubscriptionStatusActive.String() || subAAfterBlock.Plan != enums.WorkspacePlanPro.String() {
		t.Fatalf("expected subA to stay active/pro when blocked, got %+v", subAAfterBlock)
	}
	if cnt, err := db.Table("audit_events").Where("team_id", "=", teamA.ID).Where("action", "=", "platform.workspace_plan_updated").Count(client.Context()); err != nil || cnt != 0 {
		t.Fatalf("expected 0 platform.workspace_plan_updated audit events, got count=%d err=%v", cnt, err)
	}

	sendModern([]byte(fmt.Sprintf(`{
		"event": "subscription.create",
		"data": {
			"subscription_code": "SUB_plat_sync",
			"email_token": "tok_plat_sync",
			"next_payment_date": "%s",
			"customer": {"customer_code": "CUS_plat_sync", "email": "%s"},
			"plan": {"plan_code": "PLN_pro_monthly"}
		}
	}`, endA.Format(time.RFC3339), emailA)))

	subACorrelated, err := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", teamA.ID).First(client.Context())
	if err != nil || subACorrelated.PaystackSubscriptionCode == nil || *subACorrelated.PaystackSubscriptionCode != "SUB_plat_sync" ||
		subACorrelated.PaystackEmailToken == nil || *subACorrelated.PaystackEmailToken != "tok_plat_sync" {
		t.Fatalf("expected SUB_plat_sync:tok_plat_sync correlated after blocked override, got %+v err=%v", subACorrelated, err)
	}

	client.ActingAs(&ownerA).WithoutRedirects().
		Post(middleware.TeamPath(teamA.Slug, "billing/cancel"), url.Values{}).
		AssertRedirect(middleware.TeamPath(teamA.Slug, "billing"))

	mu.Lock()
	gotCalls := append([]string(nil), disabledCalls...)
	mu.Unlock()
	if len(gotCalls) != 1 || gotCalls[0] != "SUB_plat_sync:tok_plat_sync" {
		t.Fatalf("expected [SUB_plat_sync:tok_plat_sync] disabled, got %v", gotCalls)
	}

	// Sub-case B: Preserved subscription.create is correlated on override attempt, and override stays blocked while active.
	ownerB := client.Create(factories.User)
	teamB, _ := billingSeedWorkspace(t, client, "Plat Reconcile Farm", "plat-reconcile-farm", enums.WorkspacePlanPro, ownerB)
	custB, planB, emailB := "CUS_plat_rec", "PLN_pro_monthly", "plat-rec@farmwell.test"
	subB := models.WorkspaceSubscription{
		TeamID:               teamB.ID,
		Plan:                 enums.WorkspacePlanPro.String(),
		BillingInterval:      &monthly,
		Status:               enums.SubscriptionStatusActive.String(),
		PaystackCustomerCode: &custB,
		PaystackPlanCode:     &planB,
		BillingEmail:         &emailB,
		CurrentPeriodStart:   &startA,
		CurrentPeriodEnd:     &endA,
	}
	if err := model.Create(client.Context(), &subB); err != nil {
		t.Fatal(err)
	}
	recPayload := fmt.Sprintf(`{
		"event": "subscription.create",
		"data": {
			"subscription_code": "SUB_plat_reconciled",
			"email_token": "tok_plat_reconciled",
			"next_payment_date": "%s",
			"customer": {"customer_code": "CUS_plat_rec", "email": "%s"},
			"plan": {"plan_code": "PLN_pro_monthly"}
		}
	}`, endA.Format(time.RFC3339), emailB)
	if err := db.Table("billing_webhook_events").Insert(client.Context(), db.Values{
		"event_key":  "plat-reconcile-create-ev",
		"event_type": "subscription.create",
		"payload":    recPayload,
		"created_at": now.Add(-10 * time.Minute),
		"updated_at": now.Add(-10 * time.Minute),
	}); err != nil {
		t.Fatalf("insert preserved subscription.create: %v", err)
	}

	adminClient.Patch("/platform/workspaces/"+teamB.Slug+"/plan", url.Values{
		"plan":   {"starter"},
		"reason": {"Attempt override with preserved create"},
	}).AssertRedirectBackWithErrors("plan")

	subBAfter, err := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", teamB.ID).First(client.Context())
	if err != nil || subBAfter.Status != enums.SubscriptionStatusActive.String() ||
		subBAfter.PaystackSubscriptionCode == nil || *subBAfter.PaystackSubscriptionCode != "SUB_plat_reconciled" ||
		subBAfter.PaystackEmailToken == nil || *subBAfter.PaystackEmailToken != "tok_plat_reconciled" {
		t.Fatalf("expected active subscription with SUB_plat_reconciled:tok_plat_reconciled correlated, got %+v err=%v", subBAfter, err)
	}

	// Sub-case C: Locally expired remote Paystack subscription (canceled_at=nil) and active non_renewing are both blocked.
	ownerC1 := client.Create(factories.User)
	teamC1, _ := billingSeedWorkspace(t, client, "Plat Expired Remote", "plat-expired-remote", enums.WorkspacePlanStarter, ownerC1)
	authC1 := "AUTH_plat_exp"
	pastEnd := now.Add(-2 * 24 * time.Hour)
	subC1 := models.WorkspaceSubscription{
		TeamID:                    teamC1.ID,
		Plan:                      enums.WorkspacePlanPro.String(),
		BillingInterval:           &monthly,
		Status:                    enums.SubscriptionStatusExpired.String(),
		PaystackAuthorizationCode: &authC1,
		CurrentPeriodEnd:          &pastEnd,
	}
	if err := model.Create(client.Context(), &subC1); err != nil {
		t.Fatal(err)
	}
	adminClient.Patch("/platform/workspaces/"+teamC1.Slug+"/plan", url.Values{
		"plan":   {"investor"},
		"reason": {"Override locally expired remote"},
	}).AssertRedirectBackWithErrors("plan")

	ownerC2 := client.Create(factories.User)
	teamC2, _ := billingSeedWorkspace(t, client, "Plat Active NR", "plat-active-nr", enums.WorkspacePlanPro, ownerC2)
	custC2, codeC2 := "CUS_plat_nr", "SUB_plat_nr"
	canceledAt := now.Add(-1 * time.Hour)
	subC2 := models.WorkspaceSubscription{
		TeamID:                   teamC2.ID,
		Plan:                     enums.WorkspacePlanPro.String(),
		BillingInterval:          &monthly,
		Status:                   enums.SubscriptionStatusNonRenewing.String(),
		PaystackCustomerCode:     &custC2,
		PaystackSubscriptionCode: &codeC2,
		CurrentPeriodEnd:         &endA,
		CanceledAt:               &canceledAt,
	}
	if err := model.Create(client.Context(), &subC2); err != nil {
		t.Fatal(err)
	}
	adminClient.Patch("/platform/workspaces/"+teamC2.Slug+"/plan", url.Values{
		"plan":   {"starter"},
		"reason": {"Override active non_renewing"},
	}).AssertRedirectBackWithErrors("plan")

	// Sub-case D: Terminally canceled and elapsed non_renewing Paystack subscriptions can be overridden without resurrecting active status.
	ownerD1 := client.Create(factories.User)
	teamD1, _ := billingSeedWorkspace(t, client, "Plat Canceled Farm", "plat-canceled-farm", enums.WorkspacePlanStarter, ownerD1)
	custD1, codeD1 := "CUS_plat_can", "SUB_plat_can"
	subD1 := models.WorkspaceSubscription{
		TeamID:                   teamD1.ID,
		Plan:                     enums.WorkspacePlanPro.String(),
		BillingInterval:          &monthly,
		Status:                   enums.SubscriptionStatusCanceled.String(),
		PaystackCustomerCode:     &custD1,
		PaystackSubscriptionCode: &codeD1,
		CanceledAt:               &canceledAt,
	}
	if err := model.Create(client.Context(), &subD1); err != nil {
		t.Fatal(err)
	}
	adminClient.Patch("/platform/workspaces/"+teamD1.Slug+"/plan", url.Values{
		"plan":   {"investor"},
		"reason": {"Comp investor after cancel"},
	}).AssertRedirect("/platform")

	subD1After, err := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", teamD1.ID).First(client.Context())
	if err != nil || subD1After.Status != enums.SubscriptionStatusCanceled.String() || subD1After.Plan != enums.WorkspacePlanPro.String() {
		t.Fatalf("expected canceled Paystack history preserved, got %+v err=%v", subD1After, err)
	}
	planD1, err := teamactions.ResolveWorkspacePlan(client.Context(), &teamD1)
	if err != nil || planD1 != enums.WorkspacePlanInvestor {
		t.Fatalf("expected resolved plan investor for canceled override, got %q err=%v", planD1, err)
	}

	ownerD2 := client.Create(factories.User)
	teamD2, _ := billingSeedWorkspace(t, client, "Plat Elapsed NR", "plat-elapsed-nr", enums.WorkspacePlanStarter, ownerD2)
	custD2, codeD2 := "CUS_plat_el_nr", "SUB_plat_el_nr"
	subD2 := models.WorkspaceSubscription{
		TeamID:                   teamD2.ID,
		Plan:                     enums.WorkspacePlanPro.String(),
		BillingInterval:          &monthly,
		Status:                   enums.SubscriptionStatusNonRenewing.String(),
		PaystackCustomerCode:     &custD2,
		PaystackSubscriptionCode: &codeD2,
		CurrentPeriodEnd:         &pastEnd,
		CanceledAt:               &canceledAt,
	}
	if err := model.Create(client.Context(), &subD2); err != nil {
		t.Fatal(err)
	}
	adminClient.Patch("/platform/workspaces/"+teamD2.Slug+"/plan", url.Values{
		"plan":   {"investor"},
		"reason": {"Comp investor after elapsed non_renewing"},
	}).AssertRedirect("/platform")

	subD2After, err := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", teamD2.ID).First(client.Context())
	if err != nil || subD2After.Status != enums.SubscriptionStatusExpired.String() || subD2After.CanceledAt == nil {
		t.Fatalf("expected elapsed non_renewing transitioned to expired preserving canceled_at, got %+v err=%v", subD2After, err)
	}
	planD2, err := teamactions.ResolveWorkspacePlan(client.Context(), &teamD2)
	if err != nil || planD2 != enums.WorkspacePlanInvestor {
		t.Fatalf("expected resolved plan investor for elapsed non_renewing override, got %q err=%v", planD2, err)
	}

	// Sub-case E: Unmanaged local trial (no Paystack metadata) can still be overridden to starter.
	ownerE := client.Create(factories.User)
	teamE, _ := billingSeedWorkspace(t, client, "Plat Unmanaged Trial", "plat-unmanaged-trial", enums.WorkspacePlanStarter, ownerE)
	trialPlan := enums.WorkspacePlanPro.String()
	trialEnds := now.Add(30 * 24 * time.Hour)
	subE := models.WorkspaceSubscription{
		TeamID:         teamE.ID,
		Plan:           enums.WorkspacePlanStarter.String(),
		Status:         enums.SubscriptionStatusTrialing.String(),
		TrialPlan:      &trialPlan,
		TrialStartedAt: &now,
		TrialEndsAt:    &trialEnds,
	}
	if err := model.Create(client.Context(), &subE); err != nil {
		t.Fatal(err)
	}
	adminClient.Patch("/platform/workspaces/"+teamE.Slug+"/plan", url.Values{
		"plan":   {"starter"},
		"reason": {"End unmanaged trial"},
	}).AssertRedirect("/platform")

	subEAfter, err := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", teamE.ID).First(client.Context())
	if err != nil || subEAfter.Status != enums.SubscriptionStatusCanceled.String() || subEAfter.TrialEndsAt != nil || subEAfter.Plan != enums.WorkspacePlanStarter.String() {
		t.Fatalf("expected unmanaged trial canceled with trial_ends_at cleared, got %+v err=%v", subEAfter, err)
	}
}

func TestBillingReplacementCheckoutBlockedWhilePriorSubscriptionCodeSyncing(t *testing.T) {
	var (
		mu             sync.Mutex
		initCalls      int
		lastInitRef    string
		initTeamByRef  = map[string]int64{}
		initCustByRef  = map[string]string{}
		initEmailByRef = map[string]string{}
		disabledCalls  []string
		verifyPaidAt   time.Time
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/transaction/initialize":
			var req services.PaystackInitializeRequest
			_ = json.NewDecoder(r.Body).Decode(&req)
			teamID := teamIDFromRef(t, req.Reference)
			mu.Lock()
			initCalls++
			lastInitRef = req.Reference
			initTeamByRef[req.Reference] = teamID
			initEmailByRef[req.Reference] = req.Email
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": true,
				"data": map[string]any{
					"authorization_url": "https://checkout.paystack.com/" + req.Reference,
					"access_code":       "acc_" + req.Reference,
					"reference":         req.Reference,
				},
			})
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/transaction/verify/"):
			ref := strings.TrimPrefix(r.URL.Path, "/transaction/verify/")
			mu.Lock()
			teamID := initTeamByRef[ref]
			cust := initCustByRef[ref]
			email := initEmailByRef[ref]
			paid := verifyPaidAt
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": true,
				"data": map[string]any{
					"id":        880001,
					"status":    "success",
					"reference": ref,
					"amount":    4500000,
					"currency":  "NGN",
					"paid_at":   paid.Format(time.RFC3339),
					"plan":      "PLN_investor_monthly",
					"customer":  map[string]any{"customer_code": cust, "email": email},
					"metadata":  map[string]any{"team_id": teamID, "plan": "investor", "billing_interval": "monthly"},
				},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/subscription/disable":
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			disabledCalls = append(disabledCalls, body["code"]+":"+body["token"])
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{"status": true, "message": "Subscription disabled"})
		default:
			http.Error(w, "unexpected path: "+r.URL.Path, http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := billingNewClient(t, map[string]string{"PAYSTACK_BASE_URL": srv.URL})
	now := date.Now(client.Context()).UTC().Truncate(time.Second)
	verifyPaidAt = now
	monthly := enums.BillingIntervalMonthly.String()
	start := now.Add(-10 * time.Minute)
	end := now.Add(30 * 24 * time.Hour)

	sendModern := func(body []byte) {
		t.Helper()
		sig := billingModernSignature(body, billingTestWebhookSecret, date.Now(client.Context()).UTC().Unix())
		client.WithHeader("Paystack-Signature", sig).
			PostBody("/webhooks/paystack", "application/json", body).
			AssertOK()
	}

	// Sub-case A: Active Pro subscription without subscription_code blocks replacement checkout
	// until subscription.create arrives, then records prior_subscription_code and disables it on replacement.
	ownerA := client.Create(factories.User)
	teamA, _ := billingSeedWorkspace(t, client, "Sync Checkout A", "sync-checkout-a", enums.WorkspacePlanPro, ownerA)
	custA, planA, emailA := "CUS_sync_co_a", "PLN_pro_monthly", "sync-co-a@farmwell.test"
	subA := models.WorkspaceSubscription{
		TeamID:               teamA.ID,
		Plan:                 enums.WorkspacePlanPro.String(),
		BillingInterval:      &monthly,
		Status:               enums.SubscriptionStatusActive.String(),
		PaystackCustomerCode: &custA,
		PaystackPlanCode:     &planA,
		BillingEmail:         &emailA,
		CurrentPeriodStart:   &start,
		CurrentPeriodEnd:     &end,
	}
	if err := model.Create(client.Context(), &subA); err != nil {
		t.Fatal(err)
	}

	billingInertiaClient(client.ActingAs(&ownerA)).WithoutRedirects().
		Post(middleware.TeamPath(teamA.Slug, "billing/checkout"), url.Values{
			"plan":     {"investor"},
			"interval": {"monthly"},
			"email":    {emailA},
		}).AssertRedirect(middleware.TeamPath(teamA.Slug, "billing"))

	mu.Lock()
	callsAfterBlock := initCalls
	mu.Unlock()
	if callsAfterBlock != 0 {
		t.Fatalf("expected 0 Paystack initialize calls while syncing, got %d", callsAfterBlock)
	}
	if txCount, err := db.Table("billing_transactions").Where("team_id", "=", teamA.ID).Count(client.Context()); err != nil || txCount != 0 {
		t.Fatalf("expected 0 billing_transactions created while syncing, got count=%d err=%v", txCount, err)
	}
	if _, err := billingactions.InitializeCheckout(
		client.Context(),
		&teamA,
		&ownerA,
		enums.WorkspacePlanInvestor,
		enums.BillingIntervalMonthly,
		emailA,
		"https://app.farmwell.test/callback",
	); !errors.Is(err, billingactions.ErrPriorSubscriptionSyncPending) {
		t.Fatalf("expected ErrPriorSubscriptionSyncPending, got %v", err)
	}

	sendModern([]byte(fmt.Sprintf(`{
		"event": "subscription.create",
		"data": {
			"subscription_code": "SUB_pro_synced",
			"email_token": "tok_pro_synced",
			"next_payment_date": "%s",
			"customer": {"customer_code": "CUS_sync_co_a", "email": "%s"},
			"plan": {"plan_code": "PLN_pro_monthly"}
		}
	}`, end.Format(time.RFC3339), emailA)))

	billingInertiaClient(client.ActingAs(&ownerA)).
		Post(middleware.TeamPath(teamA.Slug, "billing/checkout"), url.Values{
			"plan":     {"investor"},
			"interval": {"monthly"},
			"email":    {emailA},
		}).AssertStatus(http.StatusConflict)

	mu.Lock()
	refA := lastInitRef
	initCustByRef[refA] = custA
	callsAfterSync := initCalls
	mu.Unlock()
	if callsAfterSync != 1 {
		t.Fatalf("expected 1 Paystack initialize call after sync, got %d", callsAfterSync)
	}
	txA, err := model.Query[models.BillingTransaction]().WhereEq("reference", refA).First(client.Context())
	if err != nil || txA.Metadata == nil || txA.Metadata.V["prior_subscription_code"] != "SUB_pro_synced" {
		t.Fatalf("expected prior_subscription_code=SUB_pro_synced on txA, got %+v err=%v", txA, err)
	}

	client.ActingAs(&ownerA).
		Get(middleware.TeamPath(teamA.Slug, "billing/callback") + "?reference=" + url.QueryEscape(refA)).
		AssertRedirect(middleware.TeamPath(teamA.Slug, "billing"))

	mu.Lock()
	gotCallsA := append([]string(nil), disabledCalls...)
	mu.Unlock()
	if len(gotCallsA) != 1 || gotCallsA[0] != "SUB_pro_synced:tok_pro_synced" {
		t.Fatalf("expected [SUB_pro_synced:tok_pro_synced] disabled, got %v", gotCallsA)
	}

	// Sub-case B: Preserved subscription.create correlates automatically inside InitializeCheckout.
	ownerB := client.Create(factories.User)
	teamB, _ := billingSeedWorkspace(t, client, "Sync Checkout B", "sync-checkout-b", enums.WorkspacePlanPro, ownerB)
	custB, planB, emailB := "CUS_sync_co_b", "PLN_pro_monthly", "sync-co-b@farmwell.test"
	subB := models.WorkspaceSubscription{
		TeamID:               teamB.ID,
		Plan:                 enums.WorkspacePlanPro.String(),
		BillingInterval:      &monthly,
		Status:               enums.SubscriptionStatusActive.String(),
		PaystackCustomerCode: &custB,
		PaystackPlanCode:     &planB,
		BillingEmail:         &emailB,
		CurrentPeriodStart:   &start,
		CurrentPeriodEnd:     &end,
	}
	if err := model.Create(client.Context(), &subB); err != nil {
		t.Fatal(err)
	}
	recPayload := fmt.Sprintf(`{
		"event": "subscription.create",
		"data": {
			"subscription_code": "SUB_rec_co",
			"email_token": "tok_rec_co",
			"next_payment_date": "%s",
			"customer": {"customer_code": "CUS_sync_co_b", "email": "%s"},
			"plan": {"plan_code": "PLN_pro_monthly"}
		}
	}`, end.Format(time.RFC3339), emailB)
	if err := db.Table("billing_webhook_events").Insert(client.Context(), db.Values{
		"event_key":  "sync-co-b-create-ev",
		"event_type": "subscription.create",
		"payload":    recPayload,
		"created_at": now.Add(-5 * time.Minute),
		"updated_at": now.Add(-5 * time.Minute),
	}); err != nil {
		t.Fatalf("insert preserved subscription.create: %v", err)
	}

	billingInertiaClient(client.ActingAs(&ownerB)).
		Post(middleware.TeamPath(teamB.Slug, "billing/checkout"), url.Values{
			"plan":     {"investor"},
			"interval": {"monthly"},
			"email":    {emailB},
		}).AssertStatus(http.StatusConflict)

	mu.Lock()
	refB := lastInitRef
	initCustByRef[refB] = custB
	mu.Unlock()
	txB, err := model.Query[models.BillingTransaction]().WhereEq("reference", refB).First(client.Context())
	if err != nil || txB.Metadata == nil || txB.Metadata.V["prior_subscription_code"] != "SUB_rec_co" {
		t.Fatalf("expected prior_subscription_code=SUB_rec_co on txB, got %+v err=%v", txB, err)
	}

	client.ActingAs(&ownerB).
		Get(middleware.TeamPath(teamB.Slug, "billing/callback") + "?reference=" + url.QueryEscape(refB)).
		AssertRedirect(middleware.TeamPath(teamB.Slug, "billing"))

	mu.Lock()
	gotCallsB := append([]string(nil), disabledCalls...)
	mu.Unlock()
	if len(gotCallsB) != 2 || gotCallsB[1] != "SUB_rec_co:tok_rec_co" {
		t.Fatalf("expected SUB_rec_co:tok_rec_co disabled, got %v", gotCallsB)
	}

	// Sub-case C: past_due and locally expired (canceled_at=nil) without subscription_code are blocked;
	// canceled and non_renewing (canceled_at!=nil) without subscription_code are allowed to start checkout.
	canceledAt := now.Add(-1 * time.Hour)
	pastEnd := now.Add(-2 * 24 * time.Hour)
	cases := []struct {
		name       string
		status     enums.SubscriptionStatus
		canceledAt *time.Time
		periodEnd  *time.Time
		wantErr    bool
	}{
		{"past_due", enums.SubscriptionStatusPastDue, nil, &pastEnd, true},
		{"expired_uncanceled", enums.SubscriptionStatusExpired, nil, &pastEnd, true},
		{"canceled", enums.SubscriptionStatusCanceled, &canceledAt, &pastEnd, false},
		{"non_renewing", enums.SubscriptionStatusNonRenewing, &canceledAt, &end, false},
	}
	for i, tc := range cases {
		owner := client.Create(factories.User)
		slug := fmt.Sprintf("sync-co-case-%d", i)
		team, _ := billingSeedWorkspace(t, client, "Sync Case "+tc.name, slug, enums.WorkspacePlanStarter, owner)
		cust := fmt.Sprintf("CUS_sync_case_%d", i)
		planCode := "PLN_pro_monthly"
		email := fmt.Sprintf("sync-case-%d@farmwell.test", i)
		sub := models.WorkspaceSubscription{
			TeamID:               team.ID,
			Plan:                 enums.WorkspacePlanPro.String(),
			BillingInterval:      &monthly,
			Status:               tc.status.String(),
			PaystackCustomerCode: &cust,
			PaystackPlanCode:     &planCode,
			BillingEmail:         &email,
			CurrentPeriodEnd:     tc.periodEnd,
			CanceledAt:           tc.canceledAt,
		}
		if err := model.Create(client.Context(), &sub); err != nil {
			t.Fatal(err)
		}
		_, err := billingactions.InitializeCheckout(
			client.Context(),
			&team,
			&owner,
			enums.WorkspacePlanInvestor,
			enums.BillingIntervalMonthly,
			email,
			"https://app.farmwell.test/callback",
		)
		if tc.wantErr {
			if !errors.Is(err, billingactions.ErrPriorSubscriptionSyncPending) {
				t.Fatalf("case %s: expected ErrPriorSubscriptionSyncPending, got %v", tc.name, err)
			}
		} else if err != nil {
			t.Fatalf("case %s: expected checkout allowed, got %v", tc.name, err)
		}
	}
}

func TestBillingLocallyExpiredSubscriptionRecoversRemoteCodeForCancelAndCheckout(t *testing.T) {
	var (
		mu             sync.Mutex
		lastInitRef    string
		initTeamByRef  = map[string]int64{}
		initCustByRef  = map[string]string{}
		initEmailByRef = map[string]string{}
		disabledCalls  []string
		verifyPaidAt   time.Time
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/transaction/initialize":
			var req services.PaystackInitializeRequest
			_ = json.NewDecoder(r.Body).Decode(&req)
			teamID := teamIDFromRef(t, req.Reference)
			mu.Lock()
			lastInitRef = req.Reference
			initTeamByRef[req.Reference] = teamID
			initEmailByRef[req.Reference] = req.Email
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": true,
				"data": map[string]any{
					"authorization_url": "https://checkout.paystack.com/" + req.Reference,
					"access_code":       "acc_" + req.Reference,
					"reference":         req.Reference,
				},
			})
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/transaction/verify/"):
			ref := strings.TrimPrefix(r.URL.Path, "/transaction/verify/")
			mu.Lock()
			teamID := initTeamByRef[ref]
			cust := initCustByRef[ref]
			email := initEmailByRef[ref]
			paid := verifyPaidAt
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": true,
				"data": map[string]any{
					"id":        881001,
					"status":    "success",
					"reference": ref,
					"amount":    4500000,
					"currency":  "NGN",
					"paid_at":   paid.Format(time.RFC3339),
					"plan":      "PLN_investor_monthly",
					"customer":  map[string]any{"customer_code": cust, "email": email},
					"metadata":  map[string]any{"team_id": teamID, "plan": "investor", "billing_interval": "monthly"},
				},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/subscription/disable":
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			disabledCalls = append(disabledCalls, body["code"]+":"+body["token"])
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{"status": true, "message": "Subscription disabled"})
		default:
			http.Error(w, "unexpected path: "+r.URL.Path, http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := billingNewClient(t, map[string]string{"PAYSTACK_BASE_URL": srv.URL})
	now := date.Now(client.Context()).UTC().Truncate(time.Second)
	verifyPaidAt = now
	monthly := enums.BillingIntervalMonthly.String()
	oldStart := now.Add(-40 * 24 * time.Hour)
	oldEnd := now.Add(-10 * 24 * time.Hour)

	sendModern := func(body []byte) {
		t.Helper()
		sig := billingModernSignature(body, billingTestWebhookSecret, date.Now(client.Context()).UTC().Unix())
		client.WithHeader("Paystack-Signature", sig).
			PostBody("/webhooks/paystack", "application/json", body).
			AssertOK()
	}

	// Case 1: Direct subscription.create webhook recovers code/token on uncanceled locally expired Paystack subscription.
	owner1 := client.Create(factories.User)
	team1, _ := billingSeedWorkspace(t, client, "Expired Recovery WH", "expired-recovery-wh", enums.WorkspacePlanStarter, owner1)
	cust1, plan1, email1 := "CUS_exp_rec_1", "PLN_pro_monthly", "exp-rec-1@farmwell.test"
	sub1 := models.WorkspaceSubscription{
		TeamID:               team1.ID,
		Plan:                 enums.WorkspacePlanPro.String(),
		BillingInterval:      &monthly,
		Status:               enums.SubscriptionStatusExpired.String(),
		PaystackCustomerCode: &cust1,
		PaystackPlanCode:     &plan1,
		BillingEmail:         &email1,
		CurrentPeriodStart:   &oldStart,
		CurrentPeriodEnd:     &oldEnd,
	}
	if err := model.Create(client.Context(), &sub1); err != nil {
		t.Fatal(err)
	}

	if _, err := billingactions.InitializeCheckout(
		client.Context(),
		&team1,
		&owner1,
		enums.WorkspacePlanInvestor,
		enums.BillingIntervalMonthly,
		email1,
		"https://app.farmwell.test/callback",
	); !errors.Is(err, billingactions.ErrPriorSubscriptionSyncPending) {
		t.Fatalf("expected ErrPriorSubscriptionSyncPending before recovery, got %v", err)
	}

	sendModern([]byte(fmt.Sprintf(`{
		"event": "subscription.create",
		"data": {
			"subscription_code": "SUB_exp_rec_1",
			"email_token": "tok_exp_rec_1",
			"next_payment_date": "%s",
			"customer": {"customer_code": "CUS_exp_rec_1", "email": "%s"},
			"plan": {"plan_code": "PLN_pro_monthly"}
		}
	}`, now.Add(20*24*time.Hour).Format(time.RFC3339), email1)))

	sub1After, err := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", team1.ID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if sub1After.Status != enums.SubscriptionStatusExpired.String() ||
		sub1After.PaystackSubscriptionCode == nil || *sub1After.PaystackSubscriptionCode != "SUB_exp_rec_1" ||
		sub1After.PaystackEmailToken == nil || *sub1After.PaystackEmailToken != "tok_exp_rec_1" ||
		sub1After.CurrentPeriodEnd == nil || !sub1After.CurrentPeriodEnd.UTC().Equal(oldEnd) {
		t.Fatalf("expected expired status and period end preserved with SUB_exp_rec_1:tok_exp_rec_1 attached, got %+v", sub1After)
	}

	billingInertiaClient(client.ActingAs(&owner1)).
		Post(middleware.TeamPath(team1.Slug, "billing/checkout"), url.Values{
			"plan":     {"investor"},
			"interval": {"monthly"},
			"email":    {email1},
		}).AssertStatus(http.StatusConflict)

	mu.Lock()
	ref1 := lastInitRef
	initCustByRef[ref1] = cust1
	mu.Unlock()
	tx1, err := model.Query[models.BillingTransaction]().WhereEq("reference", ref1).First(client.Context())
	if err != nil || tx1.Metadata == nil || tx1.Metadata.V["prior_subscription_code"] != "SUB_exp_rec_1" {
		t.Fatalf("expected prior_subscription_code=SUB_exp_rec_1 on tx1, got %+v err=%v", tx1, err)
	}

	client.ActingAs(&owner1).
		Get(middleware.TeamPath(team1.Slug, "billing/callback") + "?reference=" + url.QueryEscape(ref1)).
		AssertRedirect(middleware.TeamPath(team1.Slug, "billing"))

	mu.Lock()
	gotCalls1 := append([]string(nil), disabledCalls...)
	mu.Unlock()
	if len(gotCalls1) != 1 || gotCalls1[0] != "SUB_exp_rec_1:tok_exp_rec_1" {
		t.Fatalf("expected [SUB_exp_rec_1:tok_exp_rec_1] disabled, got %v", gotCalls1)
	}

	// Case 2a: Scheduled ReconcilePendingSubscriptionCreates recovers a >24h-old preserved subscription.create.
	owner2a := client.Create(factories.User)
	team2a, _ := billingSeedWorkspace(t, client, "Expired Recovery Sched", "expired-recovery-sched", enums.WorkspacePlanStarter, owner2a)
	cust2a, plan2a, email2a := "CUS_exp_sched", "PLN_pro_monthly", "exp-sched@farmwell.test"
	sub2a := models.WorkspaceSubscription{
		TeamID:               team2a.ID,
		Plan:                 enums.WorkspacePlanPro.String(),
		BillingInterval:      &monthly,
		Status:               enums.SubscriptionStatusExpired.String(),
		PaystackCustomerCode: &cust2a,
		PaystackPlanCode:     &plan2a,
		BillingEmail:         &email2a,
		CurrentPeriodStart:   &oldStart,
		CurrentPeriodEnd:     &oldEnd,
	}
	if err := model.Create(client.Context(), &sub2a); err != nil {
		t.Fatal(err)
	}
	schedPayload := fmt.Sprintf(`{
		"event": "subscription.create",
		"data": {
			"subscription_code": "SUB_exp_sched",
			"email_token": "tok_exp_sched",
			"next_payment_date": "%s",
			"customer": {"customer_code": "CUS_exp_sched", "email": "%s"},
			"plan": {"plan_code": "PLN_pro_monthly"}
		}
	}`, oldEnd.Format(time.RFC3339), email2a)
	if err := db.Table("billing_webhook_events").Insert(client.Context(), db.Values{
		"event_key":  "exp-sched-create-ev",
		"event_type": "subscription.create",
		"payload":    schedPayload,
		"created_at": oldStart,
		"updated_at": oldStart,
	}); err != nil {
		t.Fatalf("insert preserved event 2a: %v", err)
	}

	// Case 3 (seeded before scheduled run): expired local trial and canceled+expired Paystack row must NOT match.
	owner3a := client.Create(factories.User)
	team3a, _ := billingSeedWorkspace(t, client, "Expired Local Trial", "expired-local-trial", enums.WorkspacePlanStarter, owner3a)
	trialPlan := enums.WorkspacePlanPro.String()
	email3a := "exp-trial@farmwell.test"
	sub3a := models.WorkspaceSubscription{
		TeamID:         team3a.ID,
		Plan:           enums.WorkspacePlanStarter.String(),
		Status:         enums.SubscriptionStatusExpired.String(),
		TrialPlan:      &trialPlan,
		TrialStartedAt: &oldStart,
		TrialEndsAt:    &oldEnd,
		BillingEmail:   &email3a,
	}
	if err := model.Create(client.Context(), &sub3a); err != nil {
		t.Fatal(err)
	}
	owner3b := client.Create(factories.User)
	team3b, _ := billingSeedWorkspace(t, client, "Canceled Expired Row", "canceled-expired-row", enums.WorkspacePlanStarter, owner3b)
	cust3b, plan3b, email3b := "CUS_exp_can", "PLN_pro_monthly", "exp-can@farmwell.test"
	canceledAt := oldEnd.Add(-1 * time.Hour)
	sub3b := models.WorkspaceSubscription{
		TeamID:               team3b.ID,
		Plan:                 enums.WorkspacePlanPro.String(),
		BillingInterval:      &monthly,
		Status:               enums.SubscriptionStatusExpired.String(),
		PaystackCustomerCode: &cust3b,
		PaystackPlanCode:     &plan3b,
		BillingEmail:         &email3b,
		CurrentPeriodStart:   &oldStart,
		CurrentPeriodEnd:     &oldEnd,
		CanceledAt:           &canceledAt,
	}
	if err := model.Create(client.Context(), &sub3b); err != nil {
		t.Fatal(err)
	}
	for _, ev := range []struct {
		key, code, cust, email string
	}{
		{"exp-trial-create-ev", "SUB_exp_trial_no", "", email3a},
		{"exp-can-create-ev", "SUB_exp_can_no", cust3b, email3b},
	} {
		payload := fmt.Sprintf(`{
			"event": "subscription.create",
			"data": {
				"subscription_code": "%s",
				"email_token": "tok_no",
				"customer": {"customer_code": "%s", "email": "%s"},
				"plan": {"plan_code": "PLN_pro_monthly"}
			}
		}`, ev.code, ev.cust, ev.email)
		if err := db.Table("billing_webhook_events").Insert(client.Context(), db.Values{
			"event_key":  ev.key,
			"event_type": "subscription.create",
			"payload":    payload,
			"created_at": oldStart,
			"updated_at": oldStart,
		}); err != nil {
			t.Fatalf("insert negative event %s: %v", ev.key, err)
		}
	}

	linked, err := billingactions.ReconcilePendingSubscriptionCreates(client.Context())
	if err != nil || linked != 1 {
		t.Fatalf("expected ReconcilePendingSubscriptionCreates linked=1 err=nil, got linked=%d err=%v", linked, err)
	}
	sub2aAfter, err := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", team2a.ID).First(client.Context())
	if err != nil || sub2aAfter.Status != enums.SubscriptionStatusExpired.String() ||
		sub2aAfter.PaystackSubscriptionCode == nil || *sub2aAfter.PaystackSubscriptionCode != "SUB_exp_sched" ||
		sub2aAfter.PaystackEmailToken == nil || *sub2aAfter.PaystackEmailToken != "tok_exp_sched" {
		t.Fatalf("expected SUB_exp_sched:tok_exp_sched attached to expired sub2a, got %+v err=%v", sub2aAfter, err)
	}
	for _, negTeamID := range []int64{team3a.ID, team3b.ID} {
		negSub, err := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", negTeamID).First(client.Context())
		if err != nil || negSub.PaystackSubscriptionCode != nil {
			t.Fatalf("team %d should NOT have matched subscription.create, got %+v err=%v", negTeamID, negSub, err)
		}
	}

	// Case 2b: CancelSubscription recovers a >24h-old preserved subscription.create and disables remotely.
	owner2b := client.Create(factories.User)
	team2b, _ := billingSeedWorkspace(t, client, "Expired Recovery Cancel", "expired-recovery-cancel", enums.WorkspacePlanStarter, owner2b)
	cust2b, plan2b, email2b := "CUS_exp_cancel_rec", "PLN_pro_monthly", "exp-cancel-rec@farmwell.test"
	sub2b := models.WorkspaceSubscription{
		TeamID:               team2b.ID,
		Plan:                 enums.WorkspacePlanPro.String(),
		BillingInterval:      &monthly,
		Status:               enums.SubscriptionStatusExpired.String(),
		PaystackCustomerCode: &cust2b,
		PaystackPlanCode:     &plan2b,
		BillingEmail:         &email2b,
		CurrentPeriodStart:   &oldStart,
		CurrentPeriodEnd:     &oldEnd,
	}
	if err := model.Create(client.Context(), &sub2b); err != nil {
		t.Fatal(err)
	}
	cancelPayload := fmt.Sprintf(`{
		"event": "subscription.create",
		"data": {
			"subscription_code": "SUB_exp_cancel_rec",
			"email_token": "tok_exp_cancel_rec",
			"customer": {"customer_code": "CUS_exp_cancel_rec", "email": "%s"},
			"plan": {"plan_code": "PLN_pro_monthly"}
		}
	}`, email2b)
	if err := db.Table("billing_webhook_events").Insert(client.Context(), db.Values{
		"event_key":  "exp-cancel-rec-create-ev",
		"event_type": "subscription.create",
		"payload":    cancelPayload,
		"created_at": oldStart,
		"updated_at": oldStart,
	}); err != nil {
		t.Fatalf("insert preserved event 2b: %v", err)
	}

	canceledSub, err := billingactions.CancelSubscription(client.Context(), &team2b, &owner2b)
	if err != nil {
		t.Fatalf("expected CancelSubscription to recover and disable expired sub2b, got %v", err)
	}
	if canceledSub.Status != enums.SubscriptionStatusCanceled.String() || canceledSub.CanceledAt == nil {
		t.Fatalf("expected canceled status with canceled_at set, got %+v", canceledSub)
	}
	mu.Lock()
	gotCalls2b := append([]string(nil), disabledCalls...)
	mu.Unlock()
	if len(gotCalls2b) != 2 || gotCalls2b[1] != "SUB_exp_cancel_rec:tok_exp_cancel_rec" {
		t.Fatalf("expected SUB_exp_cancel_rec:tok_exp_cancel_rec disabled, got %v", gotCalls2b)
	}
}

func TestBillingLatePaymentAfterWorkspaceDeletionQueuesCleanupWhenSubscriptionCreateArrives(t *testing.T) {
	var (
		mu                    sync.Mutex
		lastInitRef           string
		initTeamByRef         = map[string]int64{}
		initCustByRef         = map[string]string{}
		initEmailByRef        = map[string]string{}
		verifySubCodeByRef    = map[string]string{}
		verifyEmailTokenByRef = map[string]string{}
		disabledCalls         []string
		verifyPaidAt          time.Time
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/transaction/initialize":
			var req services.PaystackInitializeRequest
			_ = json.NewDecoder(r.Body).Decode(&req)
			teamID := teamIDFromRef(t, req.Reference)
			mu.Lock()
			lastInitRef = req.Reference
			initTeamByRef[req.Reference] = teamID
			initEmailByRef[req.Reference] = req.Email
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": true,
				"data": map[string]any{
					"authorization_url": "https://checkout.paystack.com/" + req.Reference,
					"access_code":       "acc_" + req.Reference,
					"reference":         req.Reference,
				},
			})
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/transaction/verify/"):
			ref := strings.TrimPrefix(r.URL.Path, "/transaction/verify/")
			mu.Lock()
			teamID := initTeamByRef[ref]
			cust := initCustByRef[ref]
			email := initEmailByRef[ref]
			subCode := verifySubCodeByRef[ref]
			emailTok := verifyEmailTokenByRef[ref]
			paid := verifyPaidAt
			mu.Unlock()
			data := map[string]any{
				"id":        882001,
				"status":    "success",
				"reference": ref,
				"amount":    1500000,
				"currency":  "NGN",
				"paid_at":   paid.Format(time.RFC3339),
				"plan":      "PLN_pro_monthly",
				"customer":  map[string]any{"customer_code": cust, "email": email},
				"metadata":  map[string]any{"team_id": teamID, "plan": "pro", "billing_interval": "monthly"},
			}
			if subCode != "" || emailTok != "" {
				data["subscription"] = map[string]any{
					"subscription_code": subCode,
					"email_token":       emailTok,
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": true,
				"data":   data,
			})
		case r.Method == http.MethodPost && r.URL.Path == "/subscription/disable":
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			disabledCalls = append(disabledCalls, body["code"]+":"+body["token"])
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{"status": true, "message": "Subscription disabled"})
		default:
			http.Error(w, "unexpected path: "+r.URL.Path, http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := billingNewClient(t, map[string]string{"PAYSTACK_BASE_URL": srv.URL})
	now := date.Now(client.Context()).UTC().Truncate(time.Second)
	verifyPaidAt = now
	monthly := enums.BillingIntervalMonthly.String()

	sendModern := func(body []byte) {
		t.Helper()
		sig := billingModernSignature(body, billingTestWebhookSecret, date.Now(client.Context()).UTC().Unix())
		client.WithHeader("Paystack-Signature", sig).
			PostBody("/webhooks/paystack", "application/json", body).
			AssertOK()
	}
	hasDisabled := func(target string) bool {
		mu.Lock()
		defer mu.Unlock()
		for _, c := range disabledCalls {
			if c == target {
				return true
			}
		}
		return false
	}

	// Sub-case A: charge.success without subscription_code after workspace deletion, then subscription.create.
	ownerA := client.Create(factories.User)
	teamA, _ := billingSeedWorkspace(t, client, "Deleted Late A", "deleted-late-a", enums.WorkspacePlanStarter, ownerA)
	emailA := "del-late-a@farmwell.test"
	billingInertiaClient(client.ActingAs(&ownerA)).
		Post(middleware.TeamPath(teamA.Slug, "billing/checkout"), url.Values{
			"plan":     {"pro"},
			"interval": {"monthly"},
			"email":    {emailA},
		}).AssertStatus(http.StatusConflict)
	mu.Lock()
	refA := lastInitRef
	mu.Unlock()

	if err := teamactions.DeleteTeam(client.Context(), &ownerA, &teamA); err != nil {
		t.Fatalf("delete teamA: %v", err)
	}

	sendModern([]byte(fmt.Sprintf(`{
		"event": "charge.success",
		"data": {
			"id": 920001,
			"reference": "%s",
			"amount": 1500000,
			"currency": "NGN",
			"paid_at": "%s",
			"plan": "PLN_pro_monthly",
			"customer": {"customer_code": "CUS_del_late_a", "email": "%s"},
			"metadata": {"team_id": %d, "plan": "pro", "billing_interval": "monthly"}
		}
	}`, refA, now.Format(time.RFC3339), emailA, teamA.ID)))

	txA, err := model.Query[models.BillingTransaction]().WhereEq("reference", refA).First(client.Context())
	if err != nil || txA.Status != enums.BillingTransactionStatusSucceeded.String() || txA.Metadata == nil || txA.Metadata.V["deleted_workspace_cleanup_pending"] != true {
		t.Fatalf("expected succeeded txA with deleted_workspace_cleanup_pending=true, got %+v err=%v", txA, err)
	}
	if subCount, err := db.Table("workspace_subscriptions").Where("team_id", "=", teamA.ID).Count(client.Context()); err != nil || subCount != 0 {
		t.Fatalf("expected 0 workspace_subscriptions for deleted teamA, got count=%d err=%v", subCount, err)
	}

	sendModern([]byte(fmt.Sprintf(`{
		"event": "subscription.create",
		"data": {
			"subscription_code": "SUB_del_late_a",
			"email_token": "tok_del_late_a",
			"customer": {"customer_code": "CUS_del_late_a", "email": "%s"},
			"plan": {"plan_code": "PLN_pro_monthly"}
		}
	}`, emailA)))

	cleanupA, err := model.Query[models.BillingSubscriptionCleanup]().WhereEq("paystack_subscription_code", "SUB_del_late_a").First(client.Context())
	if err != nil || cleanupA.CompletedAt == nil || !hasDisabled("SUB_del_late_a:tok_del_late_a") {
		t.Fatalf("expected completed cleanup and disable for SUB_del_late_a, got %+v err=%v calls=%v", cleanupA, err, disabledCalls)
	}
	txAAfter, err := model.Query[models.BillingTransaction]().WhereEq("id", txA.ID).First(client.Context())
	if err != nil || txAAfter.Metadata == nil || txAAfter.Metadata.V["deleted_workspace_cleanup_pending"] != false {
		t.Fatalf("expected deleted_workspace_cleanup_pending=false after correlation, got %+v err=%v", txAAfter, err)
	}

	// Sub-case B: subscription.create arrives BEFORE charge.success (after workspace deletion).
	ownerB := client.Create(factories.User)
	teamB, _ := billingSeedWorkspace(t, client, "Deleted Late B", "deleted-late-b", enums.WorkspacePlanStarter, ownerB)
	emailB := "del-late-b@farmwell.test"
	billingInertiaClient(client.ActingAs(&ownerB)).
		Post(middleware.TeamPath(teamB.Slug, "billing/checkout"), url.Values{
			"plan":     {"pro"},
			"interval": {"monthly"},
			"email":    {emailB},
		}).AssertStatus(http.StatusConflict)
	mu.Lock()
	refB := lastInitRef
	mu.Unlock()

	if err := teamactions.DeleteTeam(client.Context(), &ownerB, &teamB); err != nil {
		t.Fatalf("delete teamB: %v", err)
	}

	sendModern([]byte(fmt.Sprintf(`{
		"event": "subscription.create",
		"data": {
			"subscription_code": "SUB_del_late_b",
			"email_token": "tok_del_late_b",
			"customer": {"customer_code": "CUS_del_late_b", "email": "%s"},
			"plan": {"plan_code": "PLN_pro_monthly"}
		}
	}`, emailB)))

	evBMid, err := model.Query[models.BillingWebhookEvent]().
		WhereEq("event_type", "subscription.create").
		OrderByDesc("id").
		First(client.Context())
	if err != nil || evBMid.ProcessedAt != nil {
		t.Fatalf("expected subscription.create preserved with processed_at=nil, got %+v err=%v", evBMid, err)
	}

	sendModern([]byte(fmt.Sprintf(`{
		"event": "charge.success",
		"data": {
			"id": 920002,
			"reference": "%s",
			"amount": 1500000,
			"currency": "NGN",
			"paid_at": "%s",
			"plan": "PLN_pro_monthly",
			"customer": {"customer_code": "CUS_del_late_b", "email": "%s"},
			"metadata": {"team_id": %d, "plan": "pro", "billing_interval": "monthly"}
		}
	}`, refB, now.Format(time.RFC3339), emailB, teamB.ID)))

	evBAfter, err := model.Query[models.BillingWebhookEvent]().WhereEq("id", evBMid.ID).First(client.Context())
	if err != nil || evBAfter.ProcessedAt == nil {
		t.Fatalf("expected preserved subscription.create marked processed after charge.success, got %+v err=%v", evBAfter, err)
	}
	cleanupB, err := model.Query[models.BillingSubscriptionCleanup]().WhereEq("paystack_subscription_code", "SUB_del_late_b").First(client.Context())
	if err != nil || cleanupB.CompletedAt == nil || !hasDisabled("SUB_del_late_b:tok_del_late_b") {
		t.Fatalf("expected completed cleanup and disable for SUB_del_late_b, got %+v err=%v calls=%v", cleanupB, err, disabledCalls)
	}

	// Sub-case C: CompleteCheckoutFromReference on deleted team without subscription_code + scheduled ReconcileSubscriptions.
	ownerC := client.Create(factories.User)
	teamC, _ := billingSeedWorkspace(t, client, "Deleted Late C", "deleted-late-c", enums.WorkspacePlanStarter, ownerC)
	emailC := "del-late-c@farmwell.test"
	billingInertiaClient(client.ActingAs(&ownerC)).
		Post(middleware.TeamPath(teamC.Slug, "billing/checkout"), url.Values{
			"plan":     {"pro"},
			"interval": {"monthly"},
			"email":    {emailC},
		}).AssertStatus(http.StatusConflict)
	mu.Lock()
	refC := lastInitRef
	initCustByRef[refC] = "CUS_del_late_c"
	mu.Unlock()

	if err := teamactions.DeleteTeam(client.Context(), &ownerC, &teamC); err != nil {
		t.Fatalf("delete teamC: %v", err)
	}
	if _, err := billingactions.CompleteCheckoutFromReference(client.Context(), &teamC, refC); err != nil {
		t.Fatalf("CompleteCheckoutFromReference on deleted teamC: %v", err)
	}
	payloadC := fmt.Sprintf(`{
		"event": "subscription.create",
		"data": {
			"subscription_code": "SUB_del_late_c",
			"email_token": "tok_del_late_c",
			"customer": {"customer_code": "CUS_del_late_c", "email": "%s"},
			"plan": {"plan_code": "PLN_pro_monthly"}
		}
	}`, emailC)
	if err := db.Table("billing_webhook_events").Insert(client.Context(), db.Values{
		"event_key":  "del-late-c-create-ev",
		"event_type": "subscription.create",
		"payload":    payloadC,
		"created_at": now,
		"updated_at": now,
	}); err != nil {
		t.Fatalf("insert preserved event C: %v", err)
	}

	if _, err := billingactions.ReconcileSubscriptions(client.Context()); err != nil {
		t.Fatalf("ReconcileSubscriptions: %v", err)
	}
	cleanupC, err := model.Query[models.BillingSubscriptionCleanup]().WhereEq("paystack_subscription_code", "SUB_del_late_c").First(client.Context())
	if err != nil || cleanupC.CompletedAt == nil || !hasDisabled("SUB_del_late_c:tok_del_late_c") {
		t.Fatalf("expected completed cleanup and disable for SUB_del_late_c, got %+v err=%v calls=%v", cleanupC, err, disabledCalls)
	}

	// Sub-case D: Active unlinked workspace sharing customer_code is never hijacked by deleted-workspace cleanup.
	ownerD1 := client.Create(factories.User)
	teamD1, _ := billingSeedWorkspace(t, client, "Deleted Shared D1", "deleted-shared-d1", enums.WorkspacePlanStarter, ownerD1)
	if err := teamactions.DeleteTeam(client.Context(), &ownerD1, &teamD1); err != nil {
		t.Fatalf("delete teamD1: %v", err)
	}
	metaD1 := db.NewJSON(map[string]any{
		"deleted_workspace_cleanup_pending": true,
		"paystack_customer_code":            "CUS_shared_del",
		"paystack_customer_email":           "shared-del@farmwell.test",
		"paystack_plan_code":                "PLN_pro_monthly",
	})
	txD1 := models.BillingTransaction{
		TeamID:          teamD1.ID,
		Reference:       "fw-del-shared-d1",
		Plan:            enums.WorkspacePlanPro.String(),
		BillingInterval: monthly,
		AmountMinor:     1500000,
		Currency:        "NGN",
		Status:          enums.BillingTransactionStatusSucceeded.String(),
		PaidAt:          &now,
		Metadata:        &metaD1,
	}
	if err := model.Create(client.Context(), &txD1); err != nil {
		t.Fatal(err)
	}

	ownerD2 := client.Create(factories.User)
	teamD2, _ := billingSeedWorkspace(t, client, "Active Shared D2", "active-shared-d2", enums.WorkspacePlanPro, ownerD2)
	sharedCust, sharedPlan, sharedEmail := "CUS_shared_del", "PLN_pro_monthly", "shared-del@farmwell.test"
	subD2 := models.WorkspaceSubscription{
		TeamID:               teamD2.ID,
		Plan:                 enums.WorkspacePlanPro.String(),
		BillingInterval:      &monthly,
		Status:               enums.SubscriptionStatusActive.String(),
		PaystackCustomerCode: &sharedCust,
		PaystackPlanCode:     &sharedPlan,
		BillingEmail:         &sharedEmail,
		CurrentPeriodStart:   &now,
	}
	if err := model.Create(client.Context(), &subD2); err != nil {
		t.Fatal(err)
	}

	sendModern([]byte(fmt.Sprintf(`{
		"event": "subscription.create",
		"data": {
			"subscription_code": "SUB_active_d2",
			"email_token": "tok_active_d2",
			"customer": {"customer_code": "CUS_shared_del", "email": "%s"},
			"plan": {"plan_code": "PLN_pro_monthly"}
		}
	}`, sharedEmail)))

	subD2After, err := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", teamD2.ID).First(client.Context())
	if err != nil || subD2After.PaystackSubscriptionCode == nil || *subD2After.PaystackSubscriptionCode != "SUB_active_d2" {
		t.Fatalf("expected SUB_active_d2 linked to active teamD2, got %+v err=%v", subD2After, err)
	}
	if cleanupCount, err := db.Table("billing_subscription_cleanups").Where("paystack_subscription_code", "=", "SUB_active_d2").Count(client.Context()); err != nil || cleanupCount != 0 {
		t.Fatalf("expected 0 cleanups for SUB_active_d2, got count=%d err=%v", cleanupCount, err)
	}
	if hasDisabled("SUB_active_d2:tok_active_d2") {
		t.Fatalf("expected SUB_active_d2 NOT disabled, calls=%v", disabledCalls)
	}

	// Sub-case E1: Active workspace receives early subscription.create, then charge.success with full credentials;
	// a deleted workspace sharing customer_code/plan must not consume or disable the active subscription.
	ownerE1 := client.Create(factories.User)
	teamE1, _ := billingSeedWorkspace(t, client, "Active Linked E1", "active-linked-e1", enums.WorkspacePlanStarter, ownerE1)
	emailE1 := "shared-e1@farmwell.test"
	billingInertiaClient(client.ActingAs(&ownerE1)).
		Post(middleware.TeamPath(teamE1.Slug, "billing/checkout"), url.Values{
			"plan":     {"pro"},
			"interval": {"monthly"},
			"email":    {emailE1},
		}).AssertStatus(http.StatusConflict)
	mu.Lock()
	refE1 := lastInitRef
	mu.Unlock()

	sendModern([]byte(fmt.Sprintf(`{
		"event": "subscription.create",
		"data": {
			"subscription_code": "SUB_active_e1",
			"email_token": "tok_active_e1",
			"customer": {"customer_code": "CUS_shared_e1", "email": "%s"},
			"plan": {"plan_code": "PLN_pro_monthly"}
		}
	}`, emailE1)))

	evE1Mid, err := model.Query[models.BillingWebhookEvent]().
		WhereEq("event_type", "subscription.create").
		OrderByDesc("id").
		First(client.Context())
	if err != nil || evE1Mid.ProcessedAt != nil {
		t.Fatalf("expected early subscription.create E1 preserved with processed_at=nil, got %+v err=%v", evE1Mid, err)
	}

	sendModern([]byte(fmt.Sprintf(`{
		"event": "charge.success",
		"data": {
			"id": 920011,
			"reference": "%s",
			"amount": 1500000,
			"currency": "NGN",
			"paid_at": "%s",
			"plan": "PLN_pro_monthly",
			"customer": {"customer_code": "CUS_shared_e1", "email": "%s"},
			"subscription": {"subscription_code": "SUB_active_e1", "email_token": "tok_active_e1"},
			"metadata": {"team_id": %d, "plan": "pro", "billing_interval": "monthly"}
		}
	}`, refE1, now.Format(time.RFC3339), emailE1, teamE1.ID)))

	evE1After, err := model.Query[models.BillingWebhookEvent]().WhereEq("id", evE1Mid.ID).First(client.Context())
	if err != nil || evE1After.ProcessedAt == nil {
		t.Fatalf("expected preserved subscription.create E1 consumed after full charge.success, got %+v err=%v", evE1After, err)
	}

	ownerE2 := client.Create(factories.User)
	teamE2, _ := billingSeedWorkspace(t, client, "Deleted Shared E2", "deleted-shared-e2", enums.WorkspacePlanStarter, ownerE2)
	billingInertiaClient(client.ActingAs(&ownerE2)).
		Post(middleware.TeamPath(teamE2.Slug, "billing/checkout"), url.Values{
			"plan":     {"pro"},
			"interval": {"monthly"},
			"email":    {emailE1},
		}).AssertStatus(http.StatusConflict)
	mu.Lock()
	refE2 := lastInitRef
	mu.Unlock()

	if err := teamactions.DeleteTeam(client.Context(), &ownerE2, &teamE2); err != nil {
		t.Fatalf("delete teamE2: %v", err)
	}

	sendModern([]byte(fmt.Sprintf(`{
		"event": "charge.success",
		"data": {
			"id": 920012,
			"reference": "%s",
			"amount": 1500000,
			"currency": "NGN",
			"paid_at": "%s",
			"plan": "PLN_pro_monthly",
			"customer": {"customer_code": "CUS_shared_e1", "email": "%s"},
			"metadata": {"team_id": %d, "plan": "pro", "billing_interval": "monthly"}
		}
	}`, refE2, now.Format(time.RFC3339), emailE1, teamE2.ID)))

	if cleanupCount, err := db.Table("billing_subscription_cleanups").Where("paystack_subscription_code", "=", "SUB_active_e1").Count(client.Context()); err != nil || cleanupCount != 0 {
		t.Fatalf("expected 0 cleanups for SUB_active_e1, got count=%d err=%v", cleanupCount, err)
	}
	if hasDisabled("SUB_active_e1:tok_active_e1") {
		t.Fatalf("expected SUB_active_e1 NOT disabled, calls=%v", disabledCalls)
	}
	subE1After, err := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", teamE1.ID).First(client.Context())
	if err != nil || subE1After.Status != enums.SubscriptionStatusActive.String() ||
		subE1After.PaystackSubscriptionCode == nil || *subE1After.PaystackSubscriptionCode != "SUB_active_e1" {
		t.Fatalf("expected active teamE1 linked to SUB_active_e1, got %+v err=%v", subE1After, err)
	}
	txE2After, err := model.Query[models.BillingTransaction]().WhereEq("reference", refE2).First(client.Context())
	if err != nil || txE2After.Metadata == nil || txE2After.Metadata.V["deleted_workspace_cleanup_pending"] != true {
		t.Fatalf("expected txE2 to remain deleted_workspace_cleanup_pending=true, got %+v err=%v", txE2After, err)
	}

	// Sub-case E2: Direct reconcilePendingDeletedWorkspaceCreates ownership guard when an unprocessed
	// subscription.create event already belongs to a linked active workspace.
	ownerE2A := client.Create(factories.User)
	teamE2A, _ := billingSeedWorkspace(t, client, "Active Linked E2A", "active-linked-e2a", enums.WorkspacePlanPro, ownerE2A)
	subCodeE2, tokE2, custE2, emailE2, planE2 := "SUB_active_e2", "tok_active_e2", "CUS_shared_e2", "shared-e2@farmwell.test", "PLN_pro_monthly"
	subE2A := models.WorkspaceSubscription{
		TeamID:                   teamE2A.ID,
		Plan:                     enums.WorkspacePlanPro.String(),
		BillingInterval:          &monthly,
		Status:                   enums.SubscriptionStatusActive.String(),
		PaystackSubscriptionCode: &subCodeE2,
		PaystackEmailToken:       &tokE2,
		PaystackCustomerCode:     &custE2,
		PaystackPlanCode:         &planE2,
		BillingEmail:             &emailE2,
		CurrentPeriodStart:       &now,
	}
	if err := model.Create(client.Context(), &subE2A); err != nil {
		t.Fatal(err)
	}

	payloadE2 := fmt.Sprintf(`{
		"event": "subscription.create",
		"data": {
			"subscription_code": "SUB_active_e2",
			"email_token": "tok_active_e2",
			"customer": {"customer_code": "CUS_shared_e2", "email": "%s"},
			"plan": {"plan_code": "PLN_pro_monthly"}
		}
	}`, emailE2)
	if err := db.Table("billing_webhook_events").Insert(client.Context(), db.Values{
		"event_key":  "e2-active-create-ev",
		"event_type": "subscription.create",
		"payload":    payloadE2,
		"created_at": now,
		"updated_at": now,
	}); err != nil {
		t.Fatalf("insert unprocessed event E2: %v", err)
	}

	ownerE2B := client.Create(factories.User)
	teamE2B, _ := billingSeedWorkspace(t, client, "Deleted Shared E2B", "deleted-shared-e2b", enums.WorkspacePlanStarter, ownerE2B)
	if err := teamactions.DeleteTeam(client.Context(), &ownerE2B, &teamE2B); err != nil {
		t.Fatalf("delete teamE2B: %v", err)
	}
	metaE2B := db.NewJSON(map[string]any{
		"deleted_workspace_cleanup_pending": true,
		"paystack_customer_code":            custE2,
		"paystack_customer_email":           emailE2,
		"paystack_plan_code":                planE2,
	})
	txE2B := models.BillingTransaction{
		TeamID:          teamE2B.ID,
		Reference:       "fw-del-shared-e2b",
		Plan:            enums.WorkspacePlanPro.String(),
		BillingInterval: monthly,
		AmountMinor:     1500000,
		Currency:        "NGN",
		Status:          enums.BillingTransactionStatusSucceeded.String(),
		PaidAt:          &now,
		Metadata:        &metaE2B,
	}
	if err := model.Create(client.Context(), &txE2B); err != nil {
		t.Fatal(err)
	}

	if _, err := billingactions.ReconcileSubscriptions(client.Context()); err != nil {
		t.Fatalf("ReconcileSubscriptions E2: %v", err)
	}
	if cleanupCount, err := db.Table("billing_subscription_cleanups").Where("paystack_subscription_code", "=", "SUB_active_e2").Count(client.Context()); err != nil || cleanupCount != 0 {
		t.Fatalf("expected 0 cleanups for SUB_active_e2, got count=%d err=%v", cleanupCount, err)
	}
	if hasDisabled("SUB_active_e2:tok_active_e2") {
		t.Fatalf("expected SUB_active_e2 NOT disabled, calls=%v", disabledCalls)
	}
	evE2After, err := model.Query[models.BillingWebhookEvent]().WhereEq("event_key", "e2-active-create-ev").First(client.Context())
	if err != nil || evE2After.ProcessedAt == nil {
		t.Fatalf("expected seeded event E2 marked processed, got %+v err=%v", evE2After, err)
	}
	subE2AAfter, err := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", teamE2A.ID).First(client.Context())
	if err != nil || subE2AAfter.Status != enums.SubscriptionStatusActive.String() ||
		subE2AAfter.PaystackSubscriptionCode == nil || *subE2AAfter.PaystackSubscriptionCode != "SUB_active_e2" {
		t.Fatalf("expected active teamE2A to keep SUB_active_e2, got %+v err=%v", subE2AAfter, err)
	}
	txE2BMid, err := model.Query[models.BillingTransaction]().WhereEq("id", txE2B.ID).First(client.Context())
	if err != nil || txE2BMid.Metadata == nil || txE2BMid.Metadata.V["deleted_workspace_cleanup_pending"] != true {
		t.Fatalf("expected txE2B to remain deleted_workspace_cleanup_pending=true, got %+v err=%v", txE2BMid, err)
	}

	sendModern([]byte(fmt.Sprintf(`{
		"event": "subscription.create",
		"data": {
			"subscription_code": "SUB_del_e2b",
			"email_token": "tok_del_e2b",
			"customer": {"customer_code": "CUS_shared_e2", "email": "%s"},
			"plan": {"plan_code": "PLN_pro_monthly"}
		}
	}`, emailE2)))

	cleanupE2B, err := model.Query[models.BillingSubscriptionCleanup]().WhereEq("paystack_subscription_code", "SUB_del_e2b").First(client.Context())
	if err != nil || cleanupE2B.CompletedAt == nil || !hasDisabled("SUB_del_e2b:tok_del_e2b") {
		t.Fatalf("expected completed cleanup and disable for SUB_del_e2b, got %+v err=%v calls=%v", cleanupE2B, err, disabledCalls)
	}
	txE2BAfter, err := model.Query[models.BillingTransaction]().WhereEq("id", txE2B.ID).First(client.Context())
	if err != nil || txE2BAfter.Metadata == nil || txE2BAfter.Metadata.V["deleted_workspace_cleanup_pending"] != false {
		t.Fatalf("expected txE2B deleted_workspace_cleanup_pending=false after SUB_del_e2b, got %+v err=%v", txE2BAfter, err)
	}

	// Sub-case F: In-flight CompleteCheckoutFromReference finishes with subscription credentials
	// after late charge.success already marked the deleted workspace transaction succeeded.
	ownerF := client.Create(factories.User)
	teamF, _ := billingSeedWorkspace(t, client, "Deleted Late F", "deleted-late-f", enums.WorkspacePlanStarter, ownerF)
	emailF := "del-late-f@farmwell.test"
	billingInertiaClient(client.ActingAs(&ownerF)).
		Post(middleware.TeamPath(teamF.Slug, "billing/checkout"), url.Values{
			"plan":     {"pro"},
			"interval": {"monthly"},
			"email":    {emailF},
		}).AssertStatus(http.StatusConflict)
	mu.Lock()
	refF := lastInitRef
	mu.Unlock()

	if err := teamactions.DeleteTeam(client.Context(), &ownerF, &teamF); err != nil {
		t.Fatalf("delete teamF: %v", err)
	}

	sendModern([]byte(fmt.Sprintf(`{
		"event": "charge.success",
		"data": {
			"id": 920013,
			"reference": "%s",
			"amount": 1500000,
			"currency": "NGN",
			"paid_at": "%s",
			"plan": "PLN_pro_monthly",
			"customer": {"customer_code": "CUS_del_late_f", "email": "%s"},
			"metadata": {"team_id": %d, "plan": "pro", "billing_interval": "monthly"}
		}
	}`, refF, now.Format(time.RFC3339), emailF, teamF.ID)))

	txFMid, err := model.Query[models.BillingTransaction]().WhereEq("reference", refF).First(client.Context())
	if err != nil || txFMid.Status != enums.BillingTransactionStatusSucceeded.String() || txFMid.Metadata == nil || txFMid.Metadata.V["deleted_workspace_cleanup_pending"] != true {
		t.Fatalf("expected succeeded txF with deleted_workspace_cleanup_pending=true, got %+v err=%v", txFMid, err)
	}

	mu.Lock()
	initCustByRef[refF] = "CUS_del_late_f"
	verifySubCodeByRef[refF] = "SUB_cb_late_f"
	verifyEmailTokenByRef[refF] = "tok_cb_late_f"
	mu.Unlock()

	if _, err := billingactions.CompleteCheckoutFromReference(client.Context(), &teamF, refF); err != nil {
		t.Fatalf("CompleteCheckoutFromReference on deleted teamF: %v", err)
	}
	cleanupF, err := model.Query[models.BillingSubscriptionCleanup]().WhereEq("paystack_subscription_code", "SUB_cb_late_f").First(client.Context())
	if err != nil || cleanupF.CompletedAt == nil || !hasDisabled("SUB_cb_late_f:tok_cb_late_f") {
		t.Fatalf("expected completed cleanup and disable for SUB_cb_late_f, got %+v err=%v calls=%v", cleanupF, err, disabledCalls)
	}
	txFAfter, err := model.Query[models.BillingTransaction]().WhereEq("id", txFMid.ID).First(client.Context())
	if err != nil || txFAfter.Metadata == nil || txFAfter.Metadata.V["deleted_workspace_cleanup_pending"] != false ||
		txFAfter.Metadata.V["deleted_workspace_cleanup_subscription_code"] != "SUB_cb_late_f" {
		t.Fatalf("expected txF cleanup resolved to SUB_cb_late_f, got %+v err=%v", txFAfter, err)
	}
	if subCount, err := db.Table("workspace_subscriptions").Where("team_id", "=", teamF.ID).Count(client.Context()); err != nil || subCount != 0 {
		t.Fatalf("expected 0 workspace_subscriptions for deleted teamF, got count=%d err=%v", subCount, err)
	}

	// Sub-case G: Pending active checkout for a brand-new workspace sharing customer email and plan
	// must protect its early subscription.create event from a deleted workspace's pending cleanup.
	ownerG1 := client.Create(factories.User)
	teamG1, _ := billingSeedWorkspace(t, client, "Deleted Shared G1", "deleted-shared-g1", enums.WorkspacePlanStarter, ownerG1)
	emailG := "shared-g@farmwell.test"
	billingInertiaClient(client.ActingAs(&ownerG1)).
		Post(middleware.TeamPath(teamG1.Slug, "billing/checkout"), url.Values{
			"plan":     {"pro"},
			"interval": {"monthly"},
			"email":    {emailG},
		}).AssertStatus(http.StatusConflict)
	mu.Lock()
	refG1 := lastInitRef
	mu.Unlock()

	if err := teamactions.DeleteTeam(client.Context(), &ownerG1, &teamG1); err != nil {
		t.Fatalf("delete teamG1: %v", err)
	}

	sendModern([]byte(fmt.Sprintf(`{
		"event": "charge.success",
		"data": {
			"id": 920014,
			"reference": "%s",
			"amount": 1500000,
			"currency": "NGN",
			"paid_at": "%s",
			"plan": "PLN_pro_monthly",
			"customer": {"customer_code": "CUS_shared_g", "email": "%s"},
			"metadata": {"team_id": %d, "plan": "pro", "billing_interval": "monthly"}
		}
	}`, refG1, now.Format(time.RFC3339), emailG, teamG1.ID)))

	txG1, err := model.Query[models.BillingTransaction]().WhereEq("reference", refG1).First(client.Context())
	if err != nil || txG1.Metadata == nil || txG1.Metadata.V["deleted_workspace_cleanup_pending"] != true {
		t.Fatalf("expected txG1 deleted_workspace_cleanup_pending=true, got %+v err=%v", txG1, err)
	}

	teamG2, _ := billingSeedWorkspace(t, client, "Active Pending G2", "active-pending-g2", enums.WorkspacePlanStarter, ownerG1)
	ownerG1.CurrentTeamID = &teamG2.ID
	billingInertiaClient(client.ActingAs(&ownerG1)).
		Post(middleware.TeamPath(teamG2.Slug, "billing/checkout"), url.Values{
			"plan":     {"pro"},
			"interval": {"monthly"},
			"email":    {emailG},
		}).AssertStatus(http.StatusConflict)
	mu.Lock()
	refG2 := lastInitRef
	mu.Unlock()

	sendModern([]byte(fmt.Sprintf(`{
		"event": "subscription.create",
		"data": {
			"subscription_code": "SUB_active_g2",
			"email_token": "tok_active_g2",
			"customer": {"customer_code": "CUS_shared_g", "email": "%s"},
			"plan": {"plan_code": "PLN_pro_monthly"}
		}
	}`, emailG)))

	evG2, err := model.Query[models.BillingWebhookEvent]().
		WhereEq("event_type", "subscription.create").
		OrderByDesc("id").
		First(client.Context())
	if err != nil || evG2.ProcessedAt != nil {
		t.Fatalf("expected early subscription.create G2 preserved with processed_at=nil, got %+v err=%v", evG2, err)
	}
	if cleanupCount, err := db.Table("billing_subscription_cleanups").Where("paystack_subscription_code", "=", "SUB_active_g2").Count(client.Context()); err != nil || cleanupCount != 0 {
		t.Fatalf("expected 0 cleanups for SUB_active_g2 while G2 checkout pending, got count=%d err=%v", cleanupCount, err)
	}
	if hasDisabled("SUB_active_g2:tok_active_g2") {
		t.Fatalf("expected SUB_active_g2 NOT disabled while G2 checkout pending, calls=%v", disabledCalls)
	}
	txG1Mid, err := model.Query[models.BillingTransaction]().WhereEq("id", txG1.ID).First(client.Context())
	if err != nil || txG1Mid.Metadata == nil || txG1Mid.Metadata.V["deleted_workspace_cleanup_pending"] != true {
		t.Fatalf("expected txG1 to remain deleted_workspace_cleanup_pending=true, got %+v err=%v", txG1Mid, err)
	}

	if _, err := billingactions.ReconcileSubscriptions(client.Context()); err != nil {
		t.Fatalf("ReconcileSubscriptions while G2 pending: %v", err)
	}
	evG2Mid, err := model.Query[models.BillingWebhookEvent]().WhereEq("id", evG2.ID).First(client.Context())
	if err != nil || evG2Mid.ProcessedAt != nil {
		t.Fatalf("expected event G2 still preserved after ReconcileSubscriptions while G2 pending, got %+v err=%v", evG2Mid, err)
	}
	if cleanupCount, err := db.Table("billing_subscription_cleanups").Where("paystack_subscription_code", "=", "SUB_active_g2").Count(client.Context()); err != nil || cleanupCount != 0 {
		t.Fatalf("expected 0 cleanups for SUB_active_g2 after ReconcileSubscriptions, got count=%d err=%v", cleanupCount, err)
	}
	if hasDisabled("SUB_active_g2:tok_active_g2") {
		t.Fatalf("expected SUB_active_g2 NOT disabled after ReconcileSubscriptions, calls=%v", disabledCalls)
	}

	sendModern([]byte(fmt.Sprintf(`{
		"event": "charge.success",
		"data": {
			"id": 920015,
			"reference": "%s",
			"amount": 1500000,
			"currency": "NGN",
			"paid_at": "%s",
			"plan": "PLN_pro_monthly",
			"customer": {"customer_code": "CUS_shared_g", "email": "%s"},
			"subscription": {"subscription_code": "SUB_active_g2", "email_token": "tok_active_g2"},
			"metadata": {"team_id": %d, "plan": "pro", "billing_interval": "monthly"}
		}
	}`, refG2, now.Format(time.RFC3339), emailG, teamG2.ID)))

	subG2After, err := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", teamG2.ID).First(client.Context())
	if err != nil || subG2After.Status != enums.SubscriptionStatusActive.String() ||
		subG2After.PaystackSubscriptionCode == nil || *subG2After.PaystackSubscriptionCode != "SUB_active_g2" ||
		subG2After.PaystackEmailToken == nil || *subG2After.PaystackEmailToken != "tok_active_g2" {
		t.Fatalf("expected active teamG2 linked to SUB_active_g2/tok_active_g2, got %+v err=%v", subG2After, err)
	}
	evG2After, err := model.Query[models.BillingWebhookEvent]().WhereEq("id", evG2.ID).First(client.Context())
	if err != nil || evG2After.ProcessedAt == nil {
		t.Fatalf("expected preserved event G2 marked processed after teamG2 charge.success, got %+v err=%v", evG2After, err)
	}
	if cleanupCount, err := db.Table("billing_subscription_cleanups").Where("paystack_subscription_code", "=", "SUB_active_g2").Count(client.Context()); err != nil || cleanupCount != 0 {
		t.Fatalf("expected 0 cleanups for SUB_active_g2 after activation, got count=%d err=%v", cleanupCount, err)
	}
	if hasDisabled("SUB_active_g2:tok_active_g2") {
		t.Fatalf("expected SUB_active_g2 NOT disabled after activation, calls=%v", disabledCalls)
	}

	sendModern([]byte(fmt.Sprintf(`{
		"event": "subscription.create",
		"data": {
			"subscription_code": "SUB_del_g1",
			"email_token": "tok_del_g1",
			"customer": {"customer_code": "CUS_shared_g", "email": "%s"},
			"plan": {"plan_code": "PLN_pro_monthly"}
		}
	}`, emailG)))

	cleanupG1, err := model.Query[models.BillingSubscriptionCleanup]().WhereEq("paystack_subscription_code", "SUB_del_g1").First(client.Context())
	if err != nil || cleanupG1.CompletedAt == nil || !hasDisabled("SUB_del_g1:tok_del_g1") {
		t.Fatalf("expected completed cleanup and disable for SUB_del_g1, got %+v err=%v calls=%v", cleanupG1, err, disabledCalls)
	}
	txG1After, err := model.Query[models.BillingTransaction]().WhereEq("id", txG1.ID).First(client.Context())
	if err != nil || txG1After.Metadata == nil || txG1After.Metadata.V["deleted_workspace_cleanup_pending"] != false {
		t.Fatalf("expected txG1 deleted_workspace_cleanup_pending=false after SUB_del_g1, got %+v err=%v", txG1After, err)
	}

	// Sub-case H (Security): An unrelated user creating an unpaid checkout with a deleted victim's
	// billing email must NOT block deleted-workspace cleanup when Paystack emits subscription.create.
	ownerH1 := client.Create(factories.User)
	teamH1, _ := billingSeedWorkspace(t, client, "Deleted Victim H1", "deleted-victim-h1", enums.WorkspacePlanStarter, ownerH1)
	victimEmailH := "victim-h@farmwell.test"
	billingInertiaClient(client.ActingAs(&ownerH1)).
		Post(middleware.TeamPath(teamH1.Slug, "billing/checkout"), url.Values{
			"plan":     {"pro"},
			"interval": {"monthly"},
			"email":    {victimEmailH},
		}).AssertStatus(http.StatusConflict)
	mu.Lock()
	refH1 := lastInitRef
	mu.Unlock()

	if err := teamactions.DeleteTeam(client.Context(), &ownerH1, &teamH1); err != nil {
		t.Fatalf("delete teamH1: %v", err)
	}

	sendModern([]byte(fmt.Sprintf(`{
		"event": "charge.success",
		"data": {
			"id": 920016,
			"reference": "%s",
			"amount": 1500000,
			"currency": "NGN",
			"paid_at": "%s",
			"plan": "PLN_pro_monthly",
			"customer": {"customer_code": "CUS_victim_h", "email": "%s"},
			"metadata": {"team_id": %d, "plan": "pro", "billing_interval": "monthly"}
		}
	}`, refH1, now.Format(time.RFC3339), victimEmailH, teamH1.ID)))

	txH1, err := model.Query[models.BillingTransaction]().WhereEq("reference", refH1).First(client.Context())
	if err != nil || txH1.Metadata == nil || txH1.Metadata.V["deleted_workspace_cleanup_pending"] != true {
		t.Fatalf("expected txH1 deleted_workspace_cleanup_pending=true, got %+v err=%v", txH1, err)
	}

	attackerH := client.Create(factories.User)
	teamAttackerH, _ := billingSeedWorkspace(t, client, "Attacker H", "attacker-h", enums.WorkspacePlanStarter, attackerH)
	billingInertiaClient(client.ActingAs(&attackerH)).
		Post(middleware.TeamPath(teamAttackerH.Slug, "billing/checkout"), url.Values{
			"plan":     {"pro"},
			"interval": {"monthly"},
			"email":    {victimEmailH},
		}).AssertStatus(http.StatusConflict)

	sendModern([]byte(fmt.Sprintf(`{
		"event": "subscription.create",
		"data": {
			"subscription_code": "SUB_victim_h",
			"email_token": "tok_victim_h",
			"customer": {"customer_code": "CUS_victim_h", "email": "%s"},
			"plan": {"plan_code": "PLN_pro_monthly"}
		}
	}`, victimEmailH)))

	cleanupH1, err := model.Query[models.BillingSubscriptionCleanup]().WhereEq("paystack_subscription_code", "SUB_victim_h").First(client.Context())
	if err != nil || cleanupH1.CompletedAt == nil || !hasDisabled("SUB_victim_h:tok_victim_h") {
		t.Fatalf("expected attacker unpaid checkout NOT to block cleanup for SUB_victim_h, got %+v err=%v calls=%v", cleanupH1, err, disabledCalls)
	}
	txH1After, err := model.Query[models.BillingTransaction]().WhereEq("id", txH1.ID).First(client.Context())
	if err != nil || txH1After.Metadata == nil || txH1After.Metadata.V["deleted_workspace_cleanup_pending"] != false {
		t.Fatalf("expected txH1 deleted_workspace_cleanup_pending=false after SUB_victim_h, got %+v err=%v", txH1After, err)
	}

	// Sub-case I: Verified billing-email ownership protects a pending checkout initiated by another admin
	// on an active workspace where the verified email's owner is an owner/admin.
	ownerI1 := client.Create(factories.User)
	if ownerI1.Email == nil || !ownerI1.HasVerifiedEmail() {
		t.Fatalf("expected factory user ownerI1 to have verified email")
	}
	verifiedEmailI := strings.TrimSpace(*ownerI1.Email)
	teamI1, _ := billingSeedWorkspace(t, client, "Deleted Verified I1", "deleted-verified-i1", enums.WorkspacePlanStarter, ownerI1)
	billingInertiaClient(client.ActingAs(&ownerI1)).
		Post(middleware.TeamPath(teamI1.Slug, "billing/checkout"), url.Values{
			"plan":     {"pro"},
			"interval": {"monthly"},
			"email":    {verifiedEmailI},
		}).AssertStatus(http.StatusConflict)
	mu.Lock()
	refI1 := lastInitRef
	mu.Unlock()

	if err := teamactions.DeleteTeam(client.Context(), &ownerI1, &teamI1); err != nil {
		t.Fatalf("delete teamI1: %v", err)
	}

	sendModern([]byte(fmt.Sprintf(`{
		"event": "charge.success",
		"data": {
			"id": 920017,
			"reference": "%s",
			"amount": 1500000,
			"currency": "NGN",
			"paid_at": "%s",
			"plan": "PLN_pro_monthly",
			"customer": {"customer_code": "CUS_verified_i", "email": "%s"},
			"metadata": {"team_id": %d, "plan": "pro", "billing_interval": "monthly"}
		}
	}`, refI1, now.Format(time.RFC3339), verifiedEmailI, teamI1.ID)))

	teamI2, _ := billingSeedWorkspace(t, client, "Active Verified I2", "active-verified-i2", enums.WorkspacePlanStarter, ownerI1)
	adminI2 := client.Create(factories.User)
	adminMembershipI2 := models.Membership{
		TeamID: teamI2.ID,
		UserID: adminI2.ID,
		Role:   enums.TeamRoleAdmin.String(),
	}
	if err := model.Create(client.Context(), &adminMembershipI2); err != nil {
		t.Fatalf("create adminI2 membership: %v", err)
	}
	if err := model.Update(client.Context(), &adminI2, db.Values{"current_team_id": teamI2.ID}); err != nil {
		t.Fatalf("set adminI2 current_team_id: %v", err)
	}
	adminI2.CurrentTeamID = &teamI2.ID

	billingInertiaClient(client.ActingAs(&adminI2)).
		Post(middleware.TeamPath(teamI2.Slug, "billing/checkout"), url.Values{
			"plan":     {"pro"},
			"interval": {"monthly"},
			"email":    {verifiedEmailI},
		}).AssertStatus(http.StatusConflict)
	mu.Lock()
	refI2 := lastInitRef
	mu.Unlock()

	sendModern([]byte(fmt.Sprintf(`{
		"event": "subscription.create",
		"data": {
			"subscription_code": "SUB_verified_i2",
			"email_token": "tok_verified_i2",
			"customer": {"customer_code": "CUS_verified_i", "email": "%s"},
			"plan": {"plan_code": "PLN_pro_monthly"}
		}
	}`, verifiedEmailI)))

	evI2, err := model.Query[models.BillingWebhookEvent]().
		WhereEq("event_type", "subscription.create").
		OrderByDesc("id").
		First(client.Context())
	if err != nil || evI2.ProcessedAt != nil {
		t.Fatalf("expected verified-owner checkout event I2 preserved with processed_at=nil, got %+v err=%v", evI2, err)
	}
	if cleanupCount, err := db.Table("billing_subscription_cleanups").Where("paystack_subscription_code", "=", "SUB_verified_i2").Count(client.Context()); err != nil || cleanupCount != 0 {
		t.Fatalf("expected 0 cleanups for SUB_verified_i2 while verified-owner checkout pending, got count=%d err=%v", cleanupCount, err)
	}
	if hasDisabled("SUB_verified_i2:tok_verified_i2") {
		t.Fatalf("expected SUB_verified_i2 NOT disabled while verified-owner checkout pending, calls=%v", disabledCalls)
	}

	sendModern([]byte(fmt.Sprintf(`{
		"event": "charge.success",
		"data": {
			"id": 920018,
			"reference": "%s",
			"amount": 1500000,
			"currency": "NGN",
			"paid_at": "%s",
			"plan": "PLN_pro_monthly",
			"customer": {"customer_code": "CUS_verified_i", "email": "%s"},
			"subscription": {"subscription_code": "SUB_verified_i2", "email_token": "tok_verified_i2"},
			"metadata": {"team_id": %d, "plan": "pro", "billing_interval": "monthly"}
		}
	}`, refI2, now.Format(time.RFC3339), verifiedEmailI, teamI2.ID)))

	evI2After, err := model.Query[models.BillingWebhookEvent]().WhereEq("id", evI2.ID).First(client.Context())
	if err != nil || evI2After.ProcessedAt == nil {
		t.Fatalf("expected event I2 consumed after teamI2 charge.success, got %+v err=%v", evI2After, err)
	}
	if cleanupCount, err := db.Table("billing_subscription_cleanups").Where("paystack_subscription_code", "=", "SUB_verified_i2").Count(client.Context()); err != nil || cleanupCount != 0 {
		t.Fatalf("expected 0 cleanups for SUB_verified_i2 after activation, got count=%d err=%v", cleanupCount, err)
	}

	// Sub-case J: Existing workspace with a canceled subscription for CUS_old_j starts a replacement
	// checkout with a different billing email (new-j@farmwell.test); early subscription.create for
	// CUS_new_j must stay protected from deleted workspace J1's pending cleanup.
	ownerJ := client.Create(factories.User)
	teamJ1, _ := billingSeedWorkspace(t, client, "Deleted J1", "deleted-j1", enums.WorkspacePlanStarter, ownerJ)
	emailJ := "new-j@farmwell.test"
	billingInertiaClient(client.ActingAs(&ownerJ)).
		Post(middleware.TeamPath(teamJ1.Slug, "billing/checkout"), url.Values{
			"plan":     {"pro"},
			"interval": {"monthly"},
			"email":    {emailJ},
		}).AssertStatus(http.StatusConflict)
	mu.Lock()
	refJ1 := lastInitRef
	mu.Unlock()

	if err := teamactions.DeleteTeam(client.Context(), &ownerJ, &teamJ1); err != nil {
		t.Fatalf("delete teamJ1: %v", err)
	}

	sendModern([]byte(fmt.Sprintf(`{
		"event": "charge.success",
		"data": {
			"id": 920019,
			"reference": "%s",
			"amount": 1500000,
			"currency": "NGN",
			"paid_at": "%s",
			"plan": "PLN_pro_monthly",
			"customer": {"customer_code": "CUS_new_j", "email": "%s"},
			"metadata": {"team_id": %d, "plan": "pro", "billing_interval": "monthly"}
		}
	}`, refJ1, now.Format(time.RFC3339), emailJ, teamJ1.ID)))

	teamJ2, _ := billingSeedWorkspace(t, client, "Active Replacement J2", "active-replacement-j2", enums.WorkspacePlanStarter, ownerJ)
	ownerJ.CurrentTeamID = &teamJ2.ID
	oldCustJ, oldEmailJ := "CUS_old_j", "old-j@farmwell.test"
	canceledAtJ := now.Add(-48 * time.Hour)
	subJ2Old := models.WorkspaceSubscription{
		TeamID:               teamJ2.ID,
		Plan:                 enums.WorkspacePlanPro.String(),
		BillingInterval:      &monthly,
		Status:               enums.SubscriptionStatusCanceled.String(),
		PaystackCustomerCode: &oldCustJ,
		BillingEmail:         &oldEmailJ,
		CanceledAt:           &canceledAtJ,
	}
	if err := model.Create(client.Context(), &subJ2Old); err != nil {
		t.Fatalf("seed canceled subJ2Old: %v", err)
	}

	billingInertiaClient(client.ActingAs(&ownerJ)).
		Post(middleware.TeamPath(teamJ2.Slug, "billing/checkout"), url.Values{
			"plan":     {"pro"},
			"interval": {"monthly"},
			"email":    {emailJ},
		}).AssertStatus(http.StatusConflict)
	mu.Lock()
	refJ2 := lastInitRef
	mu.Unlock()

	sendModern([]byte(fmt.Sprintf(`{
		"event": "subscription.create",
		"data": {
			"subscription_code": "SUB_new_j2",
			"email_token": "tok_new_j2",
			"customer": {"customer_code": "CUS_new_j", "email": "%s"},
			"plan": {"plan_code": "PLN_pro_monthly"}
		}
	}`, emailJ)))

	evJ2, err := model.Query[models.BillingWebhookEvent]().
		WhereEq("event_type", "subscription.create").
		OrderByDesc("id").
		First(client.Context())
	if err != nil || evJ2.ProcessedAt != nil {
		t.Fatalf("expected replacement checkout event J2 preserved with processed_at=nil, got %+v err=%v", evJ2, err)
	}
	if cleanupCount, err := db.Table("billing_subscription_cleanups").Where("paystack_subscription_code", "=", "SUB_new_j2").Count(client.Context()); err != nil || cleanupCount != 0 {
		t.Fatalf("expected 0 cleanups for SUB_new_j2, got count=%d err=%v", cleanupCount, err)
	}
	if hasDisabled("SUB_new_j2:tok_new_j2") {
		t.Fatalf("expected SUB_new_j2 NOT disabled, calls=%v", disabledCalls)
	}

	sendModern([]byte(fmt.Sprintf(`{
		"event": "charge.success",
		"data": {
			"id": 920020,
			"reference": "%s",
			"amount": 1500000,
			"currency": "NGN",
			"paid_at": "%s",
			"plan": "PLN_pro_monthly",
			"customer": {"customer_code": "CUS_new_j", "email": "%s"},
			"subscription": {"subscription_code": "SUB_new_j2", "email_token": "tok_new_j2"},
			"metadata": {"team_id": %d, "plan": "pro", "billing_interval": "monthly"}
		}
	}`, refJ2, now.Format(time.RFC3339), emailJ, teamJ2.ID)))

	subJ2After, err := model.Query[models.WorkspaceSubscription]().WhereEq("team_id", teamJ2.ID).First(client.Context())
	if err != nil || subJ2After.Status != enums.SubscriptionStatusActive.String() ||
		subJ2After.PaystackSubscriptionCode == nil || *subJ2After.PaystackSubscriptionCode != "SUB_new_j2" {
		t.Fatalf("expected active teamJ2 linked to SUB_new_j2, got %+v err=%v", subJ2After, err)
	}
	evJ2After, err := model.Query[models.BillingWebhookEvent]().WhereEq("id", evJ2.ID).First(client.Context())
	if err != nil || evJ2After.ProcessedAt == nil {
		t.Fatalf("expected event J2 marked processed after teamJ2 charge.success, got %+v err=%v", evJ2After, err)
	}

	// Sub-case K: Timely preserved subscription.create stays protected by an unresolved pending
	// checkout even after the checkout becomes older than 24h; a brand-new event arriving >24h later
	// is not blocked by that old pending checkout.
	ownerK := client.Create(factories.User)
	teamK1, _ := billingSeedWorkspace(t, client, "Deleted Delayed K1", "deleted-delayed-k1", enums.WorkspacePlanStarter, ownerK)
	emailK := "delayed-k@farmwell.test"
	billingInertiaClient(client.ActingAs(&ownerK)).
		Post(middleware.TeamPath(teamK1.Slug, "billing/checkout"), url.Values{
			"plan":     {"pro"},
			"interval": {"monthly"},
			"email":    {emailK},
		}).AssertStatus(http.StatusConflict)
	mu.Lock()
	refK1 := lastInitRef
	mu.Unlock()

	if err := teamactions.DeleteTeam(client.Context(), &ownerK, &teamK1); err != nil {
		t.Fatalf("delete teamK1: %v", err)
	}

	sendModern([]byte(fmt.Sprintf(`{
		"event": "charge.success",
		"data": {
			"id": 920021,
			"reference": "%s",
			"amount": 1500000,
			"currency": "NGN",
			"paid_at": "%s",
			"plan": "PLN_pro_monthly",
			"customer": {"customer_code": "CUS_delayed_k", "email": "%s"},
			"metadata": {"team_id": %d, "plan": "pro", "billing_interval": "monthly"}
		}
	}`, refK1, now.Format(time.RFC3339), emailK, teamK1.ID)))

	txK1, err := model.Query[models.BillingTransaction]().WhereEq("reference", refK1).First(client.Context())
	if err != nil || txK1.Metadata == nil || txK1.Metadata.V["deleted_workspace_cleanup_pending"] != true {
		t.Fatalf("expected txK1 deleted_workspace_cleanup_pending=true, got %+v err=%v", txK1, err)
	}

	teamK2, _ := billingSeedWorkspace(t, client, "Active Delayed K2", "active-delayed-k2", enums.WorkspacePlanStarter, ownerK)
	ownerK.CurrentTeamID = &teamK2.ID
	billingInertiaClient(client.ActingAs(&ownerK)).
		Post(middleware.TeamPath(teamK2.Slug, "billing/checkout"), url.Values{
			"plan":     {"pro"},
			"interval": {"monthly"},
			"email":    {emailK},
		}).AssertStatus(http.StatusConflict)
	mu.Lock()
	refK2 := lastInitRef
	mu.Unlock()

	txK2, err := model.Query[models.BillingTransaction]().WhereEq("reference", refK2).First(client.Context())
	if err != nil {
		t.Fatalf("load txK2: %v", err)
	}

	sendModern([]byte(fmt.Sprintf(`{
		"event": "subscription.create",
		"data": {
			"subscription_code": "SUB_delayed_k2",
			"email_token": "tok_delayed_k2",
			"customer": {"customer_code": "CUS_delayed_k", "email": "%s"},
			"plan": {"plan_code": "PLN_pro_monthly"}
		}
	}`, emailK)))

	evK2, err := model.Query[models.BillingWebhookEvent]().
		WhereEq("event_type", "subscription.create").
		OrderByDesc("id").
		First(client.Context())
	if err != nil || evK2.ProcessedAt != nil {
		t.Fatalf("expected timely event K2 preserved with processed_at=nil, got %+v err=%v", evK2, err)
	}

	past := now.Add(-25 * time.Hour)
	for _, upd := range []struct {
		table string
		id    int64
	}{
		{"billing_transactions", txK1.ID},
		{"billing_transactions", txK2.ID},
		{"billing_webhook_events", evK2.ID},
	} {
		if _, err := db.Table(upd.table).Where("id", "=", upd.id).Update(client.Context(), db.Values{"created_at": past}); err != nil {
			t.Fatalf("backdate %s id=%d: %v", upd.table, upd.id, err)
		}
	}

	if _, err := billingactions.ReconcileSubscriptions(client.Context()); err != nil {
		t.Fatalf("ReconcileSubscriptions after 25h backdate: %v", err)
	}
	evK2After, err := model.Query[models.BillingWebhookEvent]().WhereEq("id", evK2.ID).First(client.Context())
	if err != nil || evK2After.ProcessedAt != nil {
		t.Fatalf("expected timely event K2 STILL preserved after 25h while txK2 pending, got %+v err=%v", evK2After, err)
	}
	if cleanupCount, err := db.Table("billing_subscription_cleanups").Where("paystack_subscription_code", "=", "SUB_delayed_k2").Count(client.Context()); err != nil || cleanupCount != 0 {
		t.Fatalf("expected 0 cleanups for SUB_delayed_k2, got count=%d err=%v", cleanupCount, err)
	}
	if hasDisabled("SUB_delayed_k2:tok_delayed_k2") {
		t.Fatalf("expected SUB_delayed_k2 NOT disabled, calls=%v", disabledCalls)
	}

	sendModern([]byte(fmt.Sprintf(`{
		"event": "subscription.create",
		"data": {
			"subscription_code": "SUB_del_k1_late",
			"email_token": "tok_del_k1_late",
			"customer": {"customer_code": "CUS_delayed_k", "email": "%s"},
			"plan": {"plan_code": "PLN_pro_monthly"}
		}
	}`, emailK)))

	cleanupK1, err := model.Query[models.BillingSubscriptionCleanup]().WhereEq("paystack_subscription_code", "SUB_del_k1_late").First(client.Context())
	if err != nil || cleanupK1.CompletedAt == nil || !hasDisabled("SUB_del_k1_late:tok_del_k1_late") {
		t.Fatalf("expected late event >24h after txK2 to queue and disable SUB_del_k1_late, got %+v err=%v calls=%v", cleanupK1, err, disabledCalls)
	}
	txK1After, err := model.Query[models.BillingTransaction]().WhereEq("id", txK1.ID).First(client.Context())
	if err != nil || txK1After.Metadata == nil || txK1After.Metadata.V["deleted_workspace_cleanup_pending"] != false {
		t.Fatalf("expected txK1 deleted_workspace_cleanup_pending=false after SUB_del_k1_late, got %+v err=%v", txK1After, err)
	}
}

func teamIDFromRef(t *testing.T, ref string) int64 {
	t.Helper()
	parts := strings.Split(ref, "-")
	if len(parts) < 3 {
		t.Fatalf("unexpected reference format: %q", ref)
	}
	var id int64
	if _, err := fmt.Sscanf(parts[1], "%d", &id); err != nil {
		t.Fatalf("parse team id from %q: %v", ref, err)
	}
	return id
}
