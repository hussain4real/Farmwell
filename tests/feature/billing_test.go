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

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/vite"

	billingactions "app/actions/billing"
	teamactions "app/actions/teams"
	"app/bootstrap"
	"app/database/factories"
	"app/enums"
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

	// Prompts 1–5 are allowed on Starter.
	for i := range 5 {
		ent, err := teamactions.ResolveWorkspaceEntitlement(client.Context(), &team)
		if err != nil {
			t.Fatalf("ResolveWorkspaceEntitlement before prompt %d: %v", i+1, err)
		}
		if ent.StarterAIPromptsUsed != i || ent.StarterAIPromptsLimit != 5 || !ent.CanUseAssistant {
			t.Fatalf("prompt %d: unexpected entitlement used=%d limit=%d canUse=%v", i+1, ent.StarterAIPromptsUsed, ent.StarterAIPromptsLimit, ent.CanUseAssistant)
		}

		client.ActingAs(&owner).
			GetJSON(middleware.TeamPath(team.Slug, "assistant")).
			AssertOK()

		evt := models.AiUsageEvent{
			InvocationID:  fmt.Sprintf("billing-quota-%d", i+1),
			TeamID:        &team.ID,
			UserID:        &owner.ID,
			Feature:       enums.AiUsageFeatureAssistant.String(),
			AgentClass:    "farmwell-assistant",
			Provider:      "gemini",
			ModelName:     "gemini-4-hydrogen",
			Status:        "completed",
			PricingStatus: "unpriced",
			OccurredAt:    date.Now(client.Context()).UTC(),
		}
		if err := model.Create(client.Context(), &evt); err != nil {
			t.Fatalf("seed usage event %d: %v", i+1, err)
		}
	}

	// 6th prompt is blocked with 403 once monthly allowance is exhausted.
	entExhausted, err := teamactions.ResolveWorkspaceEntitlement(client.Context(), &team)
	if err != nil {
		t.Fatalf("ResolveWorkspaceEntitlement exhausted: %v", err)
	}
	if entExhausted.StarterAIPromptsUsed != 5 || entExhausted.CanUseAssistant {
		t.Fatalf("expected exhausted quota, got used=%d canUse=%v", entExhausted.StarterAIPromptsUsed, entExhausted.CanUseAssistant)
	}
	client.ActingAs(&owner).
		GetJSON(middleware.TeamPath(team.Slug, "assistant")).
		AssertForbidden()

	// Advancing into the next UTC month resets the Starter AI quota cleanly.
	client.Travel(32 * 24 * time.Hour)
	entReset, err := teamactions.ResolveWorkspaceEntitlement(client.Context(), &team)
	if err != nil {
		t.Fatalf("ResolveWorkspaceEntitlement reset: %v", err)
	}
	if entReset.StarterAIPromptsUsed != 0 || !entReset.CanUseAssistant {
		t.Fatalf("expected reset quota in next month, got used=%d canUse=%v", entReset.StarterAIPromptsUsed, entReset.CanUseAssistant)
	}
	client.ActingAs(&owner).
		GetJSON(middleware.TeamPath(team.Slug, "assistant")).
		AssertOK()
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
