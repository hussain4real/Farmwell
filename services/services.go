package services

import (
	"cmp"
	"context"
	"regexp"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/config"
)

var gaMeasurementIDPattern = regexp.MustCompile(`^G-[A-Z0-9]{4,32}$`)

type AnalyticsConfig struct {
	GAMeasurementID string
}

func NormalizeGAMeasurementID(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if !gaMeasurementIDPattern.MatchString(trimmed) {
		return ""
	}
	return trimmed
}

type PhoneLoginConfig struct {
	Enabled               bool
	Provider              string
	AllowedNumber         string
	PilotHost             string
	FullWorkspace         bool
	PilotSMSDailyLimit    int
	NigerianPilotProvider string
}

type CloudflareConfig struct {
	AccountID string
	Key       string
}

type AIConfig struct {
	DefaultProvider        string
	SummaryModel           string
	AssistantModel         string
	AssistantFastModel     string
	ClassificationEnabled  bool
	ClassificationProvider string
	ClassificationModel    string
	ClassificationTimeout  int
	ModelsDevURL           string
	ModelsDevTimeout       int
	AudioProvider          string
	AudioModel             string
	AudioVoice             string
	TranscriptionProvider  string
	TranscriptionModel     string
}

type Services struct {
	PhoneLogin     PhoneLoginConfig
	Cloudflare     CloudflareConfig
	WebPushConfig  WebPushConfig
	WhatsAppConfig WhatsAppConfig
	AIConfig       AIConfig
	Billing        BillingConfig
	Analytics      AnalyticsConfig

	Infobip   *InfobipClient
	KudiSMS   *KudiSMSClient
	WhatsApp  *WhatsappCloudClient
	WebPush   *WebPushClient
	AIPricing *AIPricingClient
	Paystack  *PaystackClient
}

func New(env *config.Env, app *laravel.App) Services {
	phoneLogin := PhoneLoginConfig{
		Enabled:               env.Bool("PHONE_LOGIN_ENABLED", false),
		Provider:              cmp.Or(env.String("PHONE_OTP_PROVIDER"), "infobip"),
		AllowedNumber:         env.String("PHONE_OTP_ALLOWED_NUMBER"),
		PilotHost:             env.String("PHONE_PILOT_HOST"),
		FullWorkspace:         env.Bool("PHONE_PILOT_FULL_WORKSPACE", false),
		PilotSMSDailyLimit:    env.Int("PHONE_PILOT_SMS_DAILY_LIMIT", 5),
		NigerianPilotProvider: cmp.Or(env.String("PHONE_PILOT_NIGERIA_OTP_PROVIDER"), "infobip"),
	}

	infobipCfg := InfobipConfig{
		BaseURL:       env.String("INFOBIP_BASE_URL"),
		Key:           env.String("INFOBIP_API_KEY"),
		ApplicationID: env.String("INFOBIP_2FA_APP_ID"),
		MessageID:     env.String("INFOBIP_2FA_MESSAGE_ID"),
	}

	kudiCfg := KudiSMSConfig{
		Key:             env.String("KUDISMS_API_KEY"),
		Sender:          cmp.Or(env.String("KUDISMS_SENDER_ID"), "Farmwell"),
		ApplicationCode: env.String("KUDISMS_OTP_APP_CODE"),
		TemplateCode:    env.String("KUDISMS_OTP_TEMPLATE_CODE"),
	}

	whatsappCfg := WhatsAppConfig{
		Enabled:                      env.Bool("WHATSAPP_CLOUD_ENABLED", false),
		AccessToken:                  env.String("WHATSAPP_CLOUD_ACCESS_TOKEN"),
		PhoneNumberID:                env.String("WHATSAPP_CLOUD_PHONE_NUMBER_ID"),
		VerifyToken:                  env.String("WHATSAPP_CLOUD_VERIFY_TOKEN"),
		AppSecret:                    env.String("WHATSAPP_CLOUD_APP_SECRET"),
		DisplayPhone:                 env.String("WHATSAPP_CLOUD_DISPLAY_PHONE"),
		APIVersion:                   cmp.Or(env.String("WHATSAPP_CLOUD_API_VERSION"), WhatsAppDefaultAPIVersion),
		NotificationTemplate:         env.String("WHATSAPP_CLOUD_NOTIFICATION_TEMPLATE"),
		NotificationTemplateLanguage: cmp.Or(env.String("WHATSAPP_CLOUD_NOTIFICATION_TEMPLATE_LANGUAGE"), "en"),
		VoiceRepliesEnabled:          env.Bool("WHATSAPP_VOICE_REPLIES_ENABLED", true),
	}

	cloudflareCfg := CloudflareConfig{
		AccountID: env.String("CLOUDFLARE_ACCOUNT_ID"),
		Key:       env.String("CLOUDFLARE_KEY"),
	}

	webPushCfg := WebPushConfig{
		Subject:    cmp.Or(env.String("WEB_PUSH_SUBJECT"), env.String("APP_URL")),
		PublicKey:  env.String("WEB_PUSH_PUBLIC_KEY"),
		PrivateKey: env.String("WEB_PUSH_PRIVATE_KEY"),
	}

	aiCfg := AIConfig{
		DefaultProvider:        cmp.Or(env.String("AI_PROVIDER"), "gemini"),
		SummaryModel:           cmp.Or(env.String("AI_SUMMARY_MODEL"), "gemini-4-hydrogen"),
		AssistantModel:         cmp.Or(env.String("AI_ASSISTANT_MODEL"), "gemini-4-hydrogen"),
		AssistantFastModel:     cmp.Or(env.String("AI_ASSISTANT_FAST_MODEL"), "gemini-3.8-flash"),
		ClassificationEnabled:  env.Bool("AI_CLASSIFICATION_ENABLED", true),
		ClassificationProvider: cmp.Or(env.String("AI_CLASSIFICATION_PROVIDER"), "gemini"),
		ClassificationModel:    cmp.Or(env.String("AI_CLASSIFICATION_MODEL"), "gemini-decision-1"),
		ClassificationTimeout:  env.Int("AI_CLASSIFICATION_TIMEOUT", 10),
		ModelsDevURL:           cmp.Or(env.String("AI_MODELS_DEV_URL"), DefaultModelsDevURL),
		ModelsDevTimeout:       env.Int("AI_MODELS_DEV_TIMEOUT", DefaultModelsDevTimeoutSeconds),
		AudioProvider:          cmp.Or(env.String("AI_AUDIO_PROVIDER"), "openai"),
		AudioModel:             env.String("AI_AUDIO_MODEL"),
		AudioVoice:             cmp.Or(env.String("AI_AUDIO_VOICE"), "female"),
		TranscriptionProvider:  cmp.Or(env.String("AI_TRANSCRIPTION_PROVIDER"), "openai"),
		TranscriptionModel:     env.String("AI_TRANSCRIPTION_MODEL"),
	}

	proUSD := env.Int("BILLING_PRO_USD_DISPLAY", DefaultProUSDDisplay)
	investorUSD := env.Int("BILLING_INVESTOR_USD_DISPLAY", DefaultInvestorUSDDisplay)
	billingCfg := BillingConfig{
		TrialDays:                   env.Int("BILLING_TRIAL_DAYS", DefaultBillingTrialDays),
		StarterAIMonthlyLimit:       env.Int("BILLING_STARTER_AI_MONTHLY_LIMIT", DefaultStarterAIMonthlyLimit),
		ProMonthlyNGNMinor:          int64(env.Int("BILLING_PRO_MONTHLY_NGN", int(DefaultProMonthlyNGNMinor))),
		ProAnnualNGNMinor:           int64(env.Int("BILLING_PRO_ANNUAL_NGN", int(DefaultProAnnualNGNMinor))),
		ProUSDDisplay:               proUSD,
		ProAnnualUSDDisplay:         proUSD * 10,
		InvestorMonthlyNGNMinor:     int64(env.Int("BILLING_INVESTOR_MONTHLY_NGN", int(DefaultInvestorMonthlyNGNMinor))),
		InvestorAnnualNGNMinor:      int64(env.Int("BILLING_INVESTOR_ANNUAL_NGN", int(DefaultInvestorAnnualNGNMinor))),
		InvestorUSDDisplay:          investorUSD,
		InvestorAnnualUSDDisplay:    investorUSD * 10,
		PaystackSecretKey:           env.String("PAYSTACK_SECRET_KEY"),
		PaystackPublicKey:           env.String("PAYSTACK_PUBLIC_KEY"),
		PaystackWebhookSecret:       env.String("PAYSTACK_WEBHOOK_SECRET"),
		PaystackPlanProMonthly:      env.String("PAYSTACK_PLAN_PRO_MONTHLY"),
		PaystackPlanProAnnual:       env.String("PAYSTACK_PLAN_PRO_ANNUAL"),
		PaystackPlanInvestorMonthly: env.String("PAYSTACK_PLAN_INVESTOR_MONTHLY"),
		PaystackPlanInvestorAnnual:  env.String("PAYSTACK_PLAN_INVESTOR_ANNUAL"),
		PaystackBaseURL:             cmp.Or(env.String("PAYSTACK_BASE_URL"), DefaultPaystackBaseURL),
		SupportEmail:                cmp.Or(env.String("MARKETING_SUPPORT_EMAIL"), DefaultMarketingSupportEmail),
		WhatsAppSalesURL:            env.String("MARKETING_WHATSAPP_URL"),
	}

	gaMeasurementID := ""
	if !env.Bool("REHEARSAL_MODE", false) {
		gaMeasurementID = NormalizeGAMeasurementID(env.String("GA_MEASUREMENT_ID"))
	}

	return Services{
		PhoneLogin:     phoneLogin,
		Cloudflare:     cloudflareCfg,
		WebPushConfig:  webPushCfg,
		WhatsAppConfig: whatsappCfg,
		AIConfig:       aiCfg,
		Billing:        billingCfg,
		Analytics:      AnalyticsConfig{GAMeasurementID: gaMeasurementID},
		Infobip:        NewInfobipClient(infobipCfg, phoneLogin),
		KudiSMS:        NewKudiSMSClient(kudiCfg),
		WhatsApp:       NewWhatsappCloudClient(whatsappCfg),
		WebPush:        NewWebPushClient(webPushCfg),
		AIPricing:      NewAIPricingClient(aiCfg.ModelsDevURL, aiCfg.ModelsDevTimeout),
		Paystack:       NewPaystackClient(billingCfg),
	}
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}
