package jobs

// All lists every queued job registered with the Laravel queue worker.
var All = []any{
	DeliverWorkspaceNotification{},
	GenerateReport{},
	GenerateAiSummary{},
	AssessApprovalRiskJob{},
	AssessHealthEventJob{},
	TriageWhatsappIntakeJob{},
	VerifyEvidenceMediaJob{},
	ProcessWhatsappAssistantMessage{},
}
