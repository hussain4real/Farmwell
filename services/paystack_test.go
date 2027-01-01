package services_test

import (
	"crypto/hmac"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"app/enums"
	"app/services"
)

func signSHA512Hex(payload []byte, secret string) string {
	mac := hmac.New(sha512.New, []byte(secret))
	mac.Write(payload)
	return hex.EncodeToString(mac.Sum(nil))
}

func TestBillingConfigDefaultsAndPublicCatalog(t *testing.T) {
	env := config.NewEnv(map[string]string{
		"PAYSTACK_SECRET_KEY":      "sk_test_123",
		"PAYSTACK_PLAN_PRO_ANNUAL": "PLN_pro_annual",
		"MARKETING_WHATSAPP_URL":   "https://wa.me/2348000000000",
	})
	svc := services.New(env, nil)

	if svc.Billing.TrialDays != 60 {
		t.Fatalf("TrialDays = %d, want 60", svc.Billing.TrialDays)
	}
	if svc.Billing.StarterAIMonthlyLimit != 5 {
		t.Fatalf("StarterAIMonthlyLimit = %d, want 5", svc.Billing.StarterAIMonthlyLimit)
	}
	if svc.Billing.ProMonthlyNGNMinor != 1500000 || svc.Billing.ProAnnualNGNMinor != 15000000 {
		t.Fatalf("unexpected Pro NGN amounts: %+v", svc.Billing)
	}
	if svc.Billing.ProUSDDisplay != 10 || svc.Billing.ProAnnualUSDDisplay != 100 {
		t.Fatalf("unexpected Pro USD display: %+v", svc.Billing)
	}
	if svc.Billing.InvestorMonthlyNGNMinor != 4500000 || svc.Billing.InvestorAnnualNGNMinor != 45000000 {
		t.Fatalf("unexpected Investor NGN amounts: %+v", svc.Billing)
	}
	if svc.Billing.InvestorUSDDisplay != 30 || svc.Billing.InvestorAnnualUSDDisplay != 300 {
		t.Fatalf("unexpected Investor USD display: %+v", svc.Billing)
	}
	if svc.Billing.PaystackBaseURL != services.DefaultPaystackBaseURL {
		t.Fatalf("PaystackBaseURL = %q, want %q", svc.Billing.PaystackBaseURL, services.DefaultPaystackBaseURL)
	}
	if svc.Paystack == nil || !svc.Paystack.Enabled() {
		t.Fatal("expected Paystack client to be enabled")
	}

	catalog := svc.Billing.PublicCatalog()
	if !catalog.PaystackEnabled || catalog.TrialDays != 60 || catalog.StarterAIMonthlyLimit != 5 {
		t.Fatalf("unexpected catalog header: %+v", catalog)
	}
	if catalog.SupportEmail != "support@farmwell.app" {
		t.Fatalf("SupportEmail = %q, want support@farmwell.app", catalog.SupportEmail)
	}
	if catalog.WhatsAppSalesURL == nil || *catalog.WhatsAppSalesURL != "https://wa.me/2348000000000" {
		t.Fatalf("unexpected WhatsAppSalesURL: %v", catalog.WhatsAppSalesURL)
	}
	if len(catalog.Plans) != 3 {
		t.Fatalf("got %d plans, want 3", len(catalog.Plans))
	}
	pro := catalog.Plans[1]
	if pro.Key != "pro" || !pro.Popular || pro.CheckoutAvailableMonthly || !pro.CheckoutAvailableAnnual {
		t.Fatalf("unexpected Pro plan catalog entry: %+v", pro)
	}

	raw, err := json.Marshal(catalog)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "sk_test_123") || strings.Contains(string(raw), "PLN_pro_annual") {
		t.Fatalf("public catalog leaked secret or plan code: %s", raw)
	}

	amount, err := svc.Billing.PlanAmountMinor(enums.WorkspacePlanInvestor, enums.BillingIntervalAnnual)
	if err != nil || amount != 45000000 {
		t.Fatalf("PlanAmountMinor(investor, annual) = %d, %v", amount, err)
	}
	if _, err := svc.Billing.PlanAmountMinor(enums.WorkspacePlanStarter, enums.BillingIntervalMonthly); err == nil {
		t.Fatal("expected error for starter plan amount lookup")
	}
}

func TestPaystackVerifyWebhookSignature(t *testing.T) {
	now := time.Unix(1766820000, 0).UTC()
	body := []byte(`{"event":"charge.success","data":{"reference":"fw-1"}}`)
	secretKey := "sk_live_test"
	webhookSecret := "whsec_test_123"

	client := services.NewPaystackClient(services.BillingConfig{
		PaystackSecretKey:     secretKey,
		PaystackWebhookSecret: webhookSecret,
	})

	// Valid Paystack-Signature within tolerance.
	ts := fmt.Sprintf("%d", now.Unix()-120)
	sigHex := signSHA512Hex([]byte(ts+"."+string(body)), webhookSecret)
	modernHeader := fmt.Sprintf("t=%s,v1=whk_primary:%s", ts, sigHex)
	if !client.VerifyWebhookSignature(body, modernHeader, "", now) {
		t.Fatal("expected valid Paystack-Signature to pass")
	}

	// Valid rotated signature (first candidate wrong, second matches).
	rotated := fmt.Sprintf("t=%s,v1=whk_old:%s,v1=whk_new:%s", ts, strings.Repeat("a", 128), sigHex)
	if !client.VerifyWebhookSignature(body, rotated, "", now) {
		t.Fatal("expected rotated Paystack-Signature to pass")
	}

	// Expired timestamp (>300s skew) rejected.
	staleTS := fmt.Sprintf("%d", now.Unix()-301)
	staleSig := signSHA512Hex([]byte(staleTS+"."+string(body)), webhookSecret)
	staleHeader := fmt.Sprintf("t=%s,v1=whk_primary:%s", staleTS, staleSig)
	if client.VerifyWebhookSignature(body, staleHeader, "", now) {
		t.Fatal("expected stale Paystack-Signature (>300s) to fail")
	}

	// Future timestamp (>300s skew) rejected.
	futureTS := fmt.Sprintf("%d", now.Unix()+301)
	futureSig := signSHA512Hex([]byte(futureTS+"."+string(body)), webhookSecret)
	futureHeader := fmt.Sprintf("t=%s,v1=whk_primary:%s", futureTS, futureSig)
	if client.VerifyWebhookSignature(body, futureHeader, "", now) {
		t.Fatal("expected future Paystack-Signature (>300s) to fail")
	}

	// Tampered body rejected.
	if client.VerifyWebhookSignature([]byte(`{"event":"charge.success","data":{"reference":"fw-2"}}`), modernHeader, "", now) {
		t.Fatal("expected tampered body to fail Paystack-Signature")
	}

	// Invalid Paystack-Signature must NOT downgrade to valid legacy X-Paystack-Signature.
	legacyValid := signSHA512Hex(body, secretKey)
	if client.VerifyWebhookSignature(body, staleHeader, legacyValid, now) {
		t.Fatal("expected invalid Paystack-Signature not to downgrade to legacy header")
	}

	// Valid Paystack-Signature signed with secretKey instead of webhookSecret fails.
	wrongSecretSig := fmt.Sprintf("t=%s,v1=whk_primary:%s", ts, signSHA512Hex([]byte(ts+"."+string(body)), secretKey))
	if client.VerifyWebhookSignature(body, wrongSecretSig, "", now) {
		t.Fatal("expected Paystack-Signature signed with secretKey instead of webhookSecret to fail")
	}

	// Missing webhook secret rejects Paystack-Signature.
	noWebhookSecretClient := services.NewPaystackClient(services.BillingConfig{PaystackSecretKey: secretKey})
	if noWebhookSecretClient.VerifyWebhookSignature(body, modernHeader, "", now) {
		t.Fatal("expected Paystack-Signature without webhook secret to fail")
	}

	// Valid legacy X-Paystack-Signature passes when Paystack-Signature is absent.
	if !client.VerifyWebhookSignature(body, "", legacyValid, now) {
		t.Fatal("expected valid legacy X-Paystack-Signature to pass")
	}

	// Invalid legacy header fails.
	if client.VerifyWebhookSignature(body, "", signSHA512Hex(body, "wrong"), now) {
		t.Fatal("expected invalid legacy X-Paystack-Signature to fail")
	}

	// Empty headers fail.
	if client.VerifyWebhookSignature(body, "", "", now) {
		t.Fatal("expected empty signature headers to fail")
	}

	// Malformed v1 without whk_id: prefix fails.
	if client.VerifyWebhookSignature(body, fmt.Sprintf("t=%s,v1=%s", ts, sigHex), "", now) {
		t.Fatal("expected Paystack-Signature without whk_id prefix to fail")
	}
}

func TestPaystackClientEndpoints(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer sk_test_secret" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")

		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/transaction/initialize":
			var req services.PaystackInitializeRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			if req.Email != "owner@farmwell.test" || req.Amount != 1500000 || req.Plan != "PLN_pro_mo" {
				http.Error(w, "unexpected initialize body", http.StatusBadRequest)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status":  true,
				"message": "Authorization URL created",
				"data": map[string]any{
					"authorization_url": "https://checkout.paystack.com/test-code",
					"access_code":       "acc_test_123",
					"reference":         req.Reference,
				},
			})

		case r.Method == http.MethodGet && r.URL.Path == "/transaction/verify/fw-ref-1":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status":  true,
				"message": "Verification successful",
				"data": map[string]any{
					"id":        987654,
					"status":    "success",
					"reference": "fw-ref-1",
					"amount":    1500000,
					"currency":  "NGN",
					"paid_at":   "2026-12-27T08:00:00.000Z",
					"plan":      "PLN_pro_mo",
					"customer": map[string]any{
						"customer_code": "CUS_abc",
						"email":         "owner@farmwell.test",
					},
					"authorization": map[string]any{
						"authorization_code": "AUTH_xyz",
						"reusable":           true,
					},
					"subscription": map[string]any{
						"subscription_code": "SUB_123",
						"email_token":       "tok_123",
						"next_payment_date": "2027-01-27T08:00:00.000Z",
					},
					"metadata": `{"team_id":42,"plan":"pro","billing_interval":"monthly"}`,
				},
			})

		case r.Method == http.MethodGet && r.URL.Path == "/transaction/verify/fw-ref-fallback":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status":  true,
				"message": "Verification successful",
				"data": map[string]any{
					"id":                987655,
					"status":            "success",
					"reference":         "fw-ref-fallback",
					"amount":            1500000,
					"currency":          "NGN",
					"paid_at":           "2027-01-31 10:00:00",
					"next_payment_date": "2027-02-28 10:00:00",
					"plan":              "PLN_pro_mo",
					"customer": map[string]any{
						"customer_code": "CUS_abc",
						"email":         "owner@farmwell.test",
					},
					"subscription": map[string]any{
						"subscription_code": "SUB_fallback",
						"email_token":       "tok_fallback",
						"next_payment_date": "",
					},
				},
			})

		case r.Method == http.MethodPost && r.URL.Path == "/subscription/disable":
			var body map[string]string
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			if body["code"] != "SUB_old" || body["token"] != "tok_old" {
				http.Error(w, "unexpected disable payload", http.StatusBadRequest)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status":  true,
				"message": "Subscription disabled successfully",
			})

		case r.Method == http.MethodGet && r.URL.Path == "/subscription/SUB_123/manage/link":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status":  true,
				"message": "Link generated",
				"data": map[string]any{
					"link": "https://paystack.com/manage/subscriptions/tok_manage",
				},
			})

		case r.Method == http.MethodGet && r.URL.Path == "/transaction/verify/fw-missing":
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status":  false,
				"message": "Transaction reference not found",
			})

		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := services.NewPaystackClient(services.BillingConfig{
		PaystackSecretKey: "sk_test_secret",
		PaystackBaseURL:   srv.URL,
	})
	ctx := newServiceTestClient(t, laravel.Options{}).Context()

	initRes, err := client.InitializeTransaction(ctx, services.PaystackInitializeRequest{
		Email:       "owner@farmwell.test",
		Amount:      1500000,
		Currency:    "NGN",
		Reference:   "fw-ref-1",
		CallbackURL: "https://app.farmwell.test/acme/billing/callback",
		Plan:        "PLN_pro_mo",
		Metadata:    map[string]any{"team_id": 42},
	})
	if err != nil {
		t.Fatalf("InitializeTransaction error: %v", err)
	}
	if initRes.AccessCode != "acc_test_123" || initRes.AuthorizationURL != "https://checkout.paystack.com/test-code" {
		t.Fatalf("unexpected initRes: %+v", initRes)
	}

	tx, err := client.VerifyTransaction(ctx, "fw-ref-1")
	if err != nil {
		t.Fatalf("VerifyTransaction error: %v", err)
	}
	if tx.ID != "987654" || tx.Status != "success" || tx.PlanCode != "PLN_pro_mo" || tx.Subscription.SubscriptionCode != "SUB_123" || tx.Customer.CustomerCode != "CUS_abc" {
		t.Fatalf("unexpected verify tx: %+v", tx)
	}
	if tx.PaidAt == nil || tx.PaidAt.Format(time.RFC3339) != "2026-12-27T08:00:00Z" {
		t.Fatalf("unexpected PaidAt: %v", tx.PaidAt)
	}
	if tx.Subscription.NextPaymentDate == nil || tx.Subscription.NextPaymentDate.Format(time.RFC3339) != "2027-01-27T08:00:00Z" {
		t.Fatalf("unexpected Subscription.NextPaymentDate: %v", tx.Subscription.NextPaymentDate)
	}
	if tx.Metadata["plan"] != "pro" {
		t.Fatalf("unexpected Metadata: %+v", tx.Metadata)
	}

	fallbackTx, err := client.VerifyTransaction(ctx, "fw-ref-fallback")
	if err != nil {
		t.Fatalf("VerifyTransaction fallback error: %v", err)
	}
	if fallbackTx.Subscription.NextPaymentDate == nil || fallbackTx.Subscription.NextPaymentDate.Format(time.RFC3339) != "2027-02-28T10:00:00Z" {
		t.Fatalf("unexpected fallback Subscription.NextPaymentDate: %v", fallbackTx.Subscription.NextPaymentDate)
	}

	if err := client.DisableSubscription(ctx, "SUB_old", "tok_old"); err != nil {
		t.Fatalf("DisableSubscription error: %v", err)
	}

	link, err := client.GenerateManageLink(ctx, "SUB_123")
	if err != nil || link != "https://paystack.com/manage/subscriptions/tok_manage" {
		t.Fatalf("GenerateManageLink = %q, %v", link, err)
	}

	if _, err := client.VerifyTransaction(ctx, "fw-missing"); err == nil {
		t.Fatal("expected error for 404 verify response")
	}
}

func TestPublicCatalogSerializesFalseCheckoutAvailability(t *testing.T) {
	cfg := services.BillingConfig{
		PaystackSecretKey:      "sk_test_secret",
		PaystackPlanProMonthly: "PLN_pro_monthly",
		PaystackPlanProAnnual:  "",
	}

	raw, err := json.Marshal(cfg.PublicCatalog())
	if err != nil {
		t.Fatalf("marshal catalog: %v", err)
	}

	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal catalog: %v", err)
	}
	plans, _ := decoded["plans"].([]any)
	var pro map[string]any
	for _, entry := range plans {
		m, _ := entry.(map[string]any)
		if m["key"] == "pro" {
			pro = m
			break
		}
	}
	if pro == nil {
		t.Fatalf("expected pro plan in catalog: %s", string(raw))
	}
	monthly, hasMonthly := pro["checkoutAvailableMonthly"]
	annual, hasAnnual := pro["checkoutAvailableAnnual"]
	if !hasMonthly || monthly != true {
		t.Fatalf("expected checkoutAvailableMonthly=true present, got %v (present=%v): %s", monthly, hasMonthly, string(raw))
	}
	if !hasAnnual || annual != false {
		t.Fatalf("expected checkoutAvailableAnnual=false present, got %v (present=%v): %s", annual, hasAnnual, string(raw))
	}
}
