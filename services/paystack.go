package services

import (
	"context"
	"crypto/hmac"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/httpclient"

	"app/enums"
)

const (
	DefaultPaystackBaseURL          = "https://api.paystack.co"
	DefaultBillingTrialDays         = 60
	DefaultStarterAIMonthlyLimit    = 5
	DefaultProMonthlyNGNMinor       = int64(1500000)
	DefaultProAnnualNGNMinor        = int64(15000000)
	DefaultProUSDDisplay            = 10
	DefaultInvestorMonthlyNGNMinor  = int64(4500000)
	DefaultInvestorAnnualNGNMinor   = int64(45000000)
	DefaultInvestorUSDDisplay       = 30
	DefaultMarketingSupportEmail    = "support@farmwell.app"
	paystackWebhookToleranceSeconds = int64(300)
	paystackTimeout                 = 15 * time.Second
)

// BillingConfig holds workspace trial, pricing catalog, Paystack, and marketing configuration.
type BillingConfig struct {
	TrialDays             int
	StarterAIMonthlyLimit int

	ProMonthlyNGNMinor       int64
	ProAnnualNGNMinor        int64
	ProUSDDisplay            int
	ProAnnualUSDDisplay      int
	InvestorMonthlyNGNMinor  int64
	InvestorAnnualNGNMinor   int64
	InvestorUSDDisplay       int
	InvestorAnnualUSDDisplay int

	PaystackSecretKey           string
	PaystackPublicKey           string
	PaystackWebhookSecret       string
	PaystackPlanProMonthly      string
	PaystackPlanProAnnual       string
	PaystackPlanInvestorMonthly string
	PaystackPlanInvestorAnnual  string
	PaystackBaseURL             string

	SupportEmail     string
	WhatsAppSalesURL string
}

// PublicPricingCatalog describes the pricing and trial metadata shared with public and billing views.
type PublicPricingCatalog struct {
	TrialDays             int               `json:"trialDays"`
	StarterAIMonthlyLimit int               `json:"starterAiMonthlyLimit"`
	SupportEmail          string            `json:"supportEmail"`
	WhatsAppSalesURL      *string           `json:"whatsappSalesUrl"`
	PaystackEnabled       bool              `json:"paystackEnabled"`
	Plans                 []PublicPlanPrice `json:"plans"`
}

// PublicPlanPrice describes one plan's display prices and checkout availability.
type PublicPlanPrice struct {
	Key                      string `json:"key"`
	Label                    string `json:"label"`
	Tagline                  string `json:"tagline"`
	MonthlyNgnMinor          int64  `json:"monthlyNgnMinor"`
	AnnualNgnMinor           int64  `json:"annualNgnMinor"`
	MonthlyUsdDisplay        int    `json:"monthlyUsdDisplay"`
	AnnualUsdDisplay         int    `json:"annualUsdDisplay"`
	Popular                  bool   `json:"popular,omitempty"`
	CheckoutAvailableMonthly bool   `json:"checkoutAvailableMonthly"`
	CheckoutAvailableAnnual  bool   `json:"checkoutAvailableAnnual"`
}

// PaystackEnabled reports whether Paystack checkout is configured with a secret key.
func (c BillingConfig) PaystackEnabled() bool {
	return strings.TrimSpace(c.PaystackSecretKey) != ""
}

// PlanAmountMinor returns the NGN kobo amount configured for the given paid plan and interval.
func (c BillingConfig) PlanAmountMinor(plan enums.WorkspacePlan, interval enums.BillingInterval) (int64, error) {
	switch plan {
	case enums.WorkspacePlanPro:
		switch interval {
		case enums.BillingIntervalMonthly:
			return c.ProMonthlyNGNMinor, nil
		case enums.BillingIntervalAnnual:
			return c.ProAnnualNGNMinor, nil
		}
	case enums.WorkspacePlanInvestor:
		switch interval {
		case enums.BillingIntervalMonthly:
			return c.InvestorMonthlyNGNMinor, nil
		case enums.BillingIntervalAnnual:
			return c.InvestorAnnualNGNMinor, nil
		}
	}
	return 0, fmt.Errorf("paystack: unsupported plan %q or interval %q", plan, interval)
}

// PaystackPlanCode returns the configured Paystack plan code for the plan and interval, if any.
func (c BillingConfig) PaystackPlanCode(plan enums.WorkspacePlan, interval enums.BillingInterval) string {
	switch plan {
	case enums.WorkspacePlanPro:
		switch interval {
		case enums.BillingIntervalMonthly:
			return strings.TrimSpace(c.PaystackPlanProMonthly)
		case enums.BillingIntervalAnnual:
			return strings.TrimSpace(c.PaystackPlanProAnnual)
		}
	case enums.WorkspacePlanInvestor:
		switch interval {
		case enums.BillingIntervalMonthly:
			return strings.TrimSpace(c.PaystackPlanInvestorMonthly)
		case enums.BillingIntervalAnnual:
			return strings.TrimSpace(c.PaystackPlanInvestorAnnual)
		}
	}
	return ""
}

// PublicCatalog builds the public-safe pricing catalog without exposing secret keys or internal plan codes.
func (c BillingConfig) PublicCatalog() PublicPricingCatalog {
	enabled := c.PaystackEnabled()
	trialDays := c.TrialDays
	if trialDays <= 0 {
		trialDays = DefaultBillingTrialDays
	}
	starterLimit := c.StarterAIMonthlyLimit
	if starterLimit < 0 {
		starterLimit = 0
	}
	supportEmail := strings.TrimSpace(c.SupportEmail)
	if supportEmail == "" {
		supportEmail = DefaultMarketingSupportEmail
	}
	var whatsappURL *string
	if trimmed := strings.TrimSpace(c.WhatsAppSalesURL); trimmed != "" {
		whatsappURL = &trimmed
	}

	proAnnualUSD := c.ProAnnualUSDDisplay
	if proAnnualUSD <= 0 {
		proAnnualUSD = c.ProUSDDisplay * 10
	}
	investorAnnualUSD := c.InvestorAnnualUSDDisplay
	if investorAnnualUSD <= 0 {
		investorAnnualUSD = c.InvestorUSDDisplay * 10
	}

	return PublicPricingCatalog{
		TrialDays:             trialDays,
		StarterAIMonthlyLimit: starterLimit,
		SupportEmail:          supportEmail,
		WhatsAppSalesURL:      whatsappURL,
		PaystackEnabled:       enabled,
		Plans: []PublicPlanPrice{
			{
				Key:               enums.WorkspacePlanStarter.String(),
				Label:             enums.WorkspacePlanStarter.Label(),
				Tagline:           "For single farms getting off paper and WhatsApp logs.",
				MonthlyNgnMinor:   0,
				AnnualNgnMinor:    0,
				MonthlyUsdDisplay: 0,
				AnnualUsdDisplay:  0,
			},
			{
				Key:                      enums.WorkspacePlanPro.String(),
				Label:                    enums.WorkspacePlanPro.Label(),
				Tagline:                  "For commercial multi-unit farms with field teams and AI copilot.",
				MonthlyNgnMinor:          c.ProMonthlyNGNMinor,
				AnnualNgnMinor:           c.ProAnnualNGNMinor,
				MonthlyUsdDisplay:        c.ProUSDDisplay,
				AnnualUsdDisplay:         proAnnualUSD,
				Popular:                  true,
				CheckoutAvailableMonthly: enabled && c.PaystackPlanCode(enums.WorkspacePlanPro, enums.BillingIntervalMonthly) != "",
				CheckoutAvailableAnnual:  enabled && c.PaystackPlanCode(enums.WorkspacePlanPro, enums.BillingIntervalAnnual) != "",
			},
			{
				Key:                      enums.WorkspacePlanInvestor.String(),
				Label:                    enums.WorkspacePlanInvestor.Label(),
				Tagline:                  "For funded farms and agri-investors tracking capital, approvals, and payouts.",
				MonthlyNgnMinor:          c.InvestorMonthlyNGNMinor,
				AnnualNgnMinor:           c.InvestorAnnualNGNMinor,
				MonthlyUsdDisplay:        c.InvestorUSDDisplay,
				AnnualUsdDisplay:         investorAnnualUSD,
				CheckoutAvailableMonthly: enabled && c.PaystackPlanCode(enums.WorkspacePlanInvestor, enums.BillingIntervalMonthly) != "",
				CheckoutAvailableAnnual:  enabled && c.PaystackPlanCode(enums.WorkspacePlanInvestor, enums.BillingIntervalAnnual) != "",
			},
		},
	}
}

// PaystackAPIError reports a non-success response returned by Paystack.
type PaystackAPIError struct {
	Status  int
	Message string
}

func (e *PaystackAPIError) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("paystack: status %d: %s", e.Status, e.Message)
	}
	return fmt.Sprintf("paystack: status %d", e.Status)
}

// PaystackInitializeRequest describes POST /transaction/initialize parameters.
type PaystackInitializeRequest struct {
	Email       string         `json:"email"`
	Amount      int64          `json:"amount"`
	Currency    string         `json:"currency,omitempty"`
	Reference   string         `json:"reference"`
	CallbackURL string         `json:"callback_url,omitempty"`
	Plan        string         `json:"plan,omitempty"`
	Metadata    map[string]any `json:"metadata,omitempty"`
}

// PaystackInitializeResponse holds the checkout redirect URL and transaction tokens.
type PaystackInitializeResponse struct {
	AuthorizationURL string `json:"authorization_url"`
	AccessCode       string `json:"access_code"`
	Reference        string `json:"reference"`
}

// PaystackCustomer represents Paystack's customer payload object.
type PaystackCustomer struct {
	CustomerCode string `json:"customer_code"`
	Email        string `json:"email"`
}

// PaystackAuthorization represents Paystack's reusable card/bank authorization object.
type PaystackAuthorization struct {
	AuthorizationCode string `json:"authorization_code"`
	Reusable          bool   `json:"reusable"`
}

// PaystackSubscriptionRef represents Paystack's subscription summary nested on transaction/event payloads.
type PaystackSubscriptionRef struct {
	SubscriptionCode string     `json:"subscription_code"`
	EmailToken       string     `json:"email_token"`
	NextPaymentDate  *time.Time `json:"-"`
}

// PaystackTransaction holds the normalized transaction fields from GET /transaction/verify/{reference}.
type PaystackTransaction struct {
	ID            string
	Status        string
	Reference     string
	Amount        int64
	Currency      string
	PaidAt        *time.Time
	PlanCode      string
	Customer      PaystackCustomer
	Authorization PaystackAuthorization
	Subscription  PaystackSubscriptionRef
	Metadata      map[string]any
}

// PaystackClient calls Paystack REST endpoints and verifies Paystack webhooks.
type PaystackClient struct {
	config BillingConfig
}

// NewPaystackClient constructs a PaystackClient from BillingConfig.
func NewPaystackClient(cfg BillingConfig) *PaystackClient {
	if strings.TrimSpace(cfg.PaystackBaseURL) == "" {
		cfg.PaystackBaseURL = DefaultPaystackBaseURL
	}
	return &PaystackClient{config: cfg}
}

// Enabled reports whether a Paystack secret key is configured.
func (c *PaystackClient) Enabled() bool {
	return c != nil && c.config.PaystackEnabled()
}

// Config returns a copy of the client's billing configuration.
func (c *PaystackClient) Config() BillingConfig {
	if c == nil {
		return BillingConfig{}
	}
	return c.config
}

// InitializeTransaction creates a Paystack checkout session for a subscription or payment.
func (c *PaystackClient) InitializeTransaction(ctx context.Context, req PaystackInitializeRequest) (PaystackInitializeResponse, error) {
	if !c.Enabled() {
		return PaystackInitializeResponse{}, errors.New("paystack: billing is not configured")
	}

	var envelope struct {
		Status  bool                       `json:"status"`
		Message string                     `json:"message"`
		Data    PaystackInitializeResponse `json:"data"`
	}
	if err := c.doJSON(ctx, "POST", "/transaction/initialize", req, &envelope); err != nil {
		return PaystackInitializeResponse{}, err
	}
	if !envelope.Status {
		return PaystackInitializeResponse{}, &PaystackAPIError{Status: 200, Message: envelope.Message}
	}
	if strings.TrimSpace(envelope.Data.AuthorizationURL) == "" {
		return PaystackInitializeResponse{}, errors.New("paystack: initialize response missing authorization_url")
	}
	return envelope.Data, nil
}

// VerifyTransaction fetches and validates a transaction status by reference.
func (c *PaystackClient) VerifyTransaction(ctx context.Context, reference string) (PaystackTransaction, error) {
	if !c.Enabled() {
		return PaystackTransaction{}, errors.New("paystack: billing is not configured")
	}
	ref := strings.TrimSpace(reference)
	if ref == "" {
		return PaystackTransaction{}, errors.New("paystack: reference is required")
	}

	var envelope struct {
		Status  bool   `json:"status"`
		Message string `json:"message"`
		Data    struct {
			ID              json.RawMessage       `json:"id"`
			Status          string                `json:"status"`
			Reference       string                `json:"reference"`
			Amount          int64                 `json:"amount"`
			Currency        string                `json:"currency"`
			PaidAt          *string               `json:"paid_at"`
			NextPaymentDate *string               `json:"next_payment_date"`
			Plan            json.RawMessage       `json:"plan"`
			PlanObject      json.RawMessage       `json:"plan_object"`
			Customer        PaystackCustomer      `json:"customer"`
			Authorization   PaystackAuthorization `json:"authorization"`
			Subscription    struct {
				SubscriptionCode string  `json:"subscription_code"`
				EmailToken       string  `json:"email_token"`
				NextPaymentDate  *string `json:"next_payment_date"`
			} `json:"subscription"`
			Metadata json.RawMessage `json:"metadata"`
		} `json:"data"`
	}
	if err := c.doJSON(ctx, "GET", "/transaction/verify/"+url.PathEscape(ref), nil, &envelope); err != nil {
		return PaystackTransaction{}, err
	}
	if !envelope.Status {
		return PaystackTransaction{}, &PaystackAPIError{Status: 200, Message: envelope.Message}
	}

	nextPayment := parsePaystackTime(envelope.Data.Subscription.NextPaymentDate)
	if nextPayment == nil {
		nextPayment = parsePaystackTime(envelope.Data.NextPaymentDate)
	}

	tx := PaystackTransaction{
		ID:            parsePaystackID(envelope.Data.ID),
		Status:        strings.TrimSpace(envelope.Data.Status),
		Reference:     strings.TrimSpace(envelope.Data.Reference),
		Amount:        envelope.Data.Amount,
		Currency:      strings.TrimSpace(envelope.Data.Currency),
		PaidAt:        parsePaystackTime(envelope.Data.PaidAt),
		PlanCode:      firstNonEmpty(parsePaystackPlanCode(envelope.Data.PlanObject), parsePaystackPlanCode(envelope.Data.Plan)),
		Customer:      envelope.Data.Customer,
		Authorization: envelope.Data.Authorization,
		Subscription: PaystackSubscriptionRef{
			SubscriptionCode: strings.TrimSpace(envelope.Data.Subscription.SubscriptionCode),
			EmailToken:       strings.TrimSpace(envelope.Data.Subscription.EmailToken),
			NextPaymentDate:  nextPayment,
		},
		Metadata: parsePaystackMetadata(envelope.Data.Metadata),
	}
	return tx, nil
}

// DisableSubscription cancels recurring billing for a Paystack subscription.
func (c *PaystackClient) DisableSubscription(ctx context.Context, code, emailToken string) error {
	if !c.Enabled() {
		return errors.New("paystack: billing is not configured")
	}
	trimmedCode := strings.TrimSpace(code)
	trimmedToken := strings.TrimSpace(emailToken)
	if trimmedCode == "" || trimmedToken == "" {
		return errors.New("paystack: subscription code and email token are required")
	}

	var envelope struct {
		Status  bool   `json:"status"`
		Message string `json:"message"`
	}
	payload := map[string]string{
		"code":  trimmedCode,
		"token": trimmedToken,
	}
	if err := c.doJSON(ctx, "POST", "/subscription/disable", payload, &envelope); err != nil {
		return err
	}
	if !envelope.Status {
		return &PaystackAPIError{Status: 200, Message: envelope.Message}
	}
	return nil
}

// PaystackSubscriptionDetails holds subscription status and email_token from GET /subscription/{code}.
type PaystackSubscriptionDetails struct {
	SubscriptionCode string `json:"subscription_code"`
	EmailToken       string `json:"email_token"`
	Status           string `json:"status"`
}

// FetchSubscription retrieves subscription metadata (including email_token and status) from Paystack.
func (c *PaystackClient) FetchSubscription(ctx context.Context, code string) (PaystackSubscriptionDetails, error) {
	if !c.Enabled() {
		return PaystackSubscriptionDetails{}, errors.New("paystack: billing is not configured")
	}
	trimmedCode := strings.TrimSpace(code)
	if trimmedCode == "" {
		return PaystackSubscriptionDetails{}, errors.New("paystack: subscription code is required")
	}
	var envelope struct {
		Status  bool                        `json:"status"`
		Message string                      `json:"message"`
		Data    PaystackSubscriptionDetails `json:"data"`
	}
	if err := c.doJSON(ctx, "GET", "/subscription/"+url.PathEscape(trimmedCode), nil, &envelope); err != nil {
		return PaystackSubscriptionDetails{}, err
	}
	if !envelope.Status {
		return PaystackSubscriptionDetails{}, &PaystackAPIError{Status: 200, Message: envelope.Message}
	}
	return envelope.Data, nil
}

// GenerateManageLink requests a self-service Paystack subscription management link.
func (c *PaystackClient) GenerateManageLink(ctx context.Context, code string) (string, error) {
	if !c.Enabled() {
		return "", errors.New("paystack: billing is not configured")
	}
	trimmedCode := strings.TrimSpace(code)
	if trimmedCode == "" {
		return "", errors.New("paystack: subscription code is required")
	}

	var envelope struct {
		Status  bool   `json:"status"`
		Message string `json:"message"`
		Data    struct {
			Link string `json:"link"`
		} `json:"data"`
	}
	if err := c.doJSON(ctx, "GET", "/subscription/"+url.PathEscape(trimmedCode)+"/manage/link", nil, &envelope); err != nil {
		return "", err
	}
	if !envelope.Status {
		return "", &PaystackAPIError{Status: 200, Message: envelope.Message}
	}
	link := strings.TrimSpace(envelope.Data.Link)
	if link == "" {
		return "", errors.New("paystack: manage link response missing link")
	}
	return link, nil
}

// VerifyWebhookSignature validates either Paystack-Signature (timestamped HMAC-SHA512 using webhook secret,
// max 300s clock skew) or legacy X-Paystack-Signature (HMAC-SHA512 using secret key) in constant time.
// When Paystack-Signature is present, it is verified exclusively and does not downgrade to legacy.
func (c *PaystackClient) VerifyWebhookSignature(rawBody []byte, paystackSigHeader, legacySigHeader string, now time.Time) bool {
	if c == nil {
		return false
	}

	modernHeader := strings.TrimSpace(paystackSigHeader)
	if modernHeader != "" {
		secret := strings.TrimSpace(c.config.PaystackWebhookSecret)
		if secret == "" {
			return false
		}
		return verifyPaystackModernSignature(rawBody, modernHeader, secret, now)
	}

	legacyHeader := strings.TrimSpace(legacySigHeader)
	if legacyHeader == "" {
		return false
	}
	secret := strings.TrimSpace(c.config.PaystackSecretKey)
	if secret == "" {
		return false
	}
	return verifyHMACSHA512Hex(rawBody, legacyHeader, secret)
}

func verifyPaystackModernSignature(rawBody []byte, header, secret string, now time.Time) bool {
	var tsRaw string
	var candidates []string

	for part := range strings.SplitSeq(header, ",") {
		part = strings.TrimSpace(part)
		key, val, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		val = strings.TrimSpace(val)
		switch key {
		case "t":
			if tsRaw != "" {
				return false
			}
			tsRaw = val
		case "v1":
			if val != "" {
				candidates = append(candidates, val)
			}
		}
	}

	if tsRaw == "" || len(candidates) == 0 {
		return false
	}

	ts, err := strconv.ParseInt(tsRaw, 10, 64)
	if err != nil {
		return false
	}
	if exceedsSkew(now.Unix(), ts, paystackWebhookToleranceSeconds) {
		return false
	}

	signed := make([]byte, 0, len(tsRaw)+1+len(rawBody))
	signed = append(signed, tsRaw...)
	signed = append(signed, '.')
	signed = append(signed, rawBody...)

	for _, candidate := range candidates {
		whkID, sigHex, ok := strings.Cut(candidate, ":")
		if !ok || strings.TrimSpace(whkID) == "" || strings.TrimSpace(sigHex) == "" {
			continue
		}
		if verifyHMACSHA512Hex(signed, strings.TrimSpace(sigHex), secret) {
			return true
		}
	}
	return false
}

func verifyHMACSHA512Hex(payload []byte, sigHex, secret string) bool {
	gotMAC, err := hex.DecodeString(strings.TrimSpace(sigHex))
	if err != nil || len(gotMAC) != sha512.Size {
		return false
	}

	mac := hmac.New(sha512.New, []byte(secret))
	mac.Write(payload)
	expectedMAC := mac.Sum(nil)

	return hmac.Equal(gotMAC, expectedMAC)
}

func exceedsSkew(nowUnix, tsUnix, maxSkew int64) bool {
	if nowUnix >= tsUnix {
		return nowUnix-tsUnix > maxSkew
	}
	return tsUnix-nowUnix > maxSkew
}

func (c *PaystackClient) doJSON(ctx context.Context, method, path string, payload any, out any) error {
	base := strings.TrimRight(strings.TrimSpace(c.config.PaystackBaseURL), "/")
	if base == "" {
		base = DefaultPaystackBaseURL
	}
	endpoint := base + path

	client := httpclient.Token(strings.TrimSpace(c.config.PaystackSecretKey)).
		AcceptJSON().
		Timeout(paystackTimeout)
	if payload != nil {
		client = client.JSON(payload)
	}

	res, err := client.Send(ctx, method, endpoint)
	if err != nil {
		return err
	}

	if res.Status < 200 || res.Status >= 300 {
		var errBody struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(res.Body, &errBody)
		return &PaystackAPIError{
			Status:  res.Status,
			Message: strings.TrimSpace(errBody.Message),
		}
	}

	if out == nil {
		return nil
	}
	if err := json.Unmarshal(res.Body, out); err != nil {
		return err
	}
	return nil
}

func parsePaystackID(raw json.RawMessage) string {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return ""
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return strings.TrimSpace(s)
	}
	var n json.Number
	if err := json.Unmarshal(raw, &n); err == nil {
		return strings.TrimSpace(n.String())
	}
	return strings.Trim(trimmed, `"`)
}

func parsePaystackPlanCode(raw json.RawMessage) string {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return ""
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return strings.TrimSpace(s)
	}
	var obj struct {
		PlanCode string `json:"plan_code"`
	}
	if err := json.Unmarshal(raw, &obj); err == nil {
		return strings.TrimSpace(obj.PlanCode)
	}
	return ""
}

func parsePaystackMetadata(raw json.RawMessage) map[string]any {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return nil
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err == nil {
		return m
	}
	// Paystack sometimes returns metadata as a JSON-encoded string.
	var encoded string
	if err := json.Unmarshal(raw, &encoded); err == nil && strings.TrimSpace(encoded) != "" {
		if err := json.Unmarshal([]byte(encoded), &m); err == nil {
			return m
		}
	}
	return nil
}

func parsePaystackTime(raw *string) *time.Time {
	if raw == nil {
		return nil
	}
	s := strings.TrimSpace(*raw)
	if s == "" {
		return nil
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02 15:04:05"} {
		if t, err := time.Parse(layout, s); err == nil {
			u := t.UTC()
			return &u
		}
	}
	return nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return ""
}
