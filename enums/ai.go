package enums

// WhatsappStandaloneVoiceUsageClass identifies standalone WhatsApp media turns (e.g., TTS-only
// all-workspaces summaries or command-only voice note transcriptions) so they count against the
// monthly Starter AI prompt quota without double-counting normal agent turns.
const WhatsappStandaloneVoiceUsageClass = "App\\Jobs\\ProcessWhatsappAssistantMessage\\StandaloneVoice"

type AiUsageFeature string

const (
	AiUsageFeatureAssistant               AiUsageFeature = "assistant"
	AiUsageFeatureWhatsappAssistant       AiUsageFeature = "whatsapp_assistant"
	AiUsageFeatureWhatsappVoice           AiUsageFeature = "whatsapp_voice"
	AiUsageFeatureWhatsappTranscription   AiUsageFeature = "whatsapp_transcription"
	AiUsageFeatureAssistantRouting        AiUsageFeature = "assistant_routing"
	AiUsageFeatureWhatsappIntakeTriage    AiUsageFeature = "whatsapp_intake_triage"
	AiUsageFeatureEvidenceVerification    AiUsageFeature = "evidence_verification"
	AiUsageFeatureSummaryGuardrails       AiUsageFeature = "summary_guardrails"
	AiUsageFeatureApprovalRiskAssessment  AiUsageFeature = "approval_risk_assessment"
	AiUsageFeatureHealthEventAssessment   AiUsageFeature = "health_event_assessment"
	AiUsageFeatureSummaryInvestorProgress AiUsageFeature = "summary_investor_progress"
	AiUsageFeatureSummaryWeekly           AiUsageFeature = "summary_weekly"
	AiUsageFeatureSummaryRiskDecision     AiUsageFeature = "summary_risk_decision"
	AiUsageFeatureSummaryIntakeCleanup    AiUsageFeature = "summary_intake_cleanup"
	AiUsageFeatureOther                   AiUsageFeature = "other"
)

var allAiUsageFeatures = []AiUsageFeature{
	AiUsageFeatureAssistant,
	AiUsageFeatureWhatsappAssistant,
	AiUsageFeatureWhatsappVoice,
	AiUsageFeatureWhatsappTranscription,
	AiUsageFeatureAssistantRouting,
	AiUsageFeatureWhatsappIntakeTriage,
	AiUsageFeatureEvidenceVerification,
	AiUsageFeatureSummaryGuardrails,
	AiUsageFeatureApprovalRiskAssessment,
	AiUsageFeatureHealthEventAssessment,
	AiUsageFeatureSummaryInvestorProgress,
	AiUsageFeatureSummaryWeekly,
	AiUsageFeatureSummaryRiskDecision,
	AiUsageFeatureSummaryIntakeCleanup,
	AiUsageFeatureOther,
}

func AiUsageFeatureValues() []AiUsageFeature {
	return cloneSlice(allAiUsageFeatures)
}

func AiUsageFeatureStringValues() []string {
	return stringValues(allAiUsageFeatures)
}

func AiUsageFeatureOptions() []Option {
	return buildOptions(allAiUsageFeatures, AiUsageFeature.Label)
}

func AiUsageFeatureForAssistantChannel(channel string) AiUsageFeature {
	if channel == "whatsapp" {
		return AiUsageFeatureWhatsappAssistant
	}

	return AiUsageFeatureAssistant
}

func AiUsageFeatureFromSummaryType(summaryType string) AiUsageFeature {
	switch summaryType {
	case "investor_progress":
		return AiUsageFeatureSummaryInvestorProgress
	case "weekly":
		return AiUsageFeatureSummaryWeekly
	case "risk_decision":
		return AiUsageFeatureSummaryRiskDecision
	case "intake_cleanup":
		return AiUsageFeatureSummaryIntakeCleanup
	default:
		return AiUsageFeatureOther
	}
}

func (f AiUsageFeature) String() string {
	return string(f)
}

func (f AiUsageFeature) Valid() bool {
	switch f {
	case AiUsageFeatureAssistant,
		AiUsageFeatureWhatsappAssistant,
		AiUsageFeatureWhatsappVoice,
		AiUsageFeatureWhatsappTranscription,
		AiUsageFeatureAssistantRouting,
		AiUsageFeatureWhatsappIntakeTriage,
		AiUsageFeatureEvidenceVerification,
		AiUsageFeatureSummaryGuardrails,
		AiUsageFeatureApprovalRiskAssessment,
		AiUsageFeatureHealthEventAssessment,
		AiUsageFeatureSummaryInvestorProgress,
		AiUsageFeatureSummaryWeekly,
		AiUsageFeatureSummaryRiskDecision,
		AiUsageFeatureSummaryIntakeCleanup,
		AiUsageFeatureOther:
		return true
	default:
		return false
	}
}

func (f AiUsageFeature) Label() string {
	switch f {
	case AiUsageFeatureAssistant:
		return "Farmwell Assistant"
	case AiUsageFeatureWhatsappAssistant:
		return "WhatsApp Assistant"
	case AiUsageFeatureWhatsappVoice:
		return "WhatsApp Voice Reply"
	case AiUsageFeatureWhatsappTranscription:
		return "WhatsApp Voice Transcription"
	case AiUsageFeatureAssistantRouting:
		return "Assistant Routing"
	case AiUsageFeatureWhatsappIntakeTriage:
		return "WhatsApp Intake Triage"
	case AiUsageFeatureEvidenceVerification:
		return "Evidence Verification"
	case AiUsageFeatureSummaryGuardrails:
		return "Summary Guardrails"
	case AiUsageFeatureApprovalRiskAssessment:
		return "Approval Risk Assessment"
	case AiUsageFeatureHealthEventAssessment:
		return "Health Event Assessment"
	case AiUsageFeatureSummaryInvestorProgress:
		return "Investor Progress Summary"
	case AiUsageFeatureSummaryWeekly:
		return "Weekly Progress Summary"
	case AiUsageFeatureSummaryRiskDecision:
		return "Risk & Decision Summary"
	case AiUsageFeatureSummaryIntakeCleanup:
		return "WhatsApp Intake Cleanup"
	case AiUsageFeatureOther:
		return "Other AI Call"
	default:
		return ""
	}
}
