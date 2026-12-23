package feature_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	medialibrary "github.com/spatie/laravel-medialibrary-go"
	"go.laravel.com/ai"
	"go.laravel.com/aitest"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
	"go.laravel.com/queuetest"

	aiactions "app/actions/ai"
	"app/actions/aisummaries"
	"app/actions/farmops"
	"app/actions/finance"
	"app/actions/health"
	"app/actions/investors"
	"app/actions/media"
	"app/agents"
	"app/agents/tools"
	"app/bootstrap"
	"app/classifiers"
	"app/database/factories"
	"app/enums"
	"app/jobs"
	"app/listeners"
	"app/models"
	"app/services"
	"app/tests"
)

func aiAgentsSeedMember(t *testing.T, client *laraveltest.Client, team models.Team, user models.User, role enums.TeamRole) {
	t.Helper()
	m := models.Membership{
		TeamID: team.ID,
		UserID: user.ID,
		Role:   role.String(),
	}
	if err := model.Create(client.Context(), &m); err != nil {
		t.Fatalf("seed membership: %v", err)
	}
}

func aiAgentsTinyPNG() []byte {
	return []byte{
		0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a,
		0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52,
		0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4,
		0x89, 0x00, 0x00, 0x00, 0x0a, 0x49, 0x44, 0x41,
		0x54, 0x78, 0x9c, 0x63, 0x00, 0x01, 0x00, 0x00,
		0x05, 0x00, 0x01, 0x0d, 0x0a, 0x2d, 0xb4, 0x00,
		0x00, 0x00, 0x00, 0x49, 0x45, 0x4e, 0x44, 0xae,
		0x42, 0x60, 0x82,
	}
}

func aiAgentsStoreEvidenceMedia(t *testing.T, client *laraveltest.Client, ownerType string, ownerID int64, collection string, fileName string, uploaderID int64) medialibrary.Media {
	t.Helper()
	ctx := client.Context()
	lib := medialibrary.From(ctx)
	if lib == nil {
		t.Fatalf("medialibrary not registered")
	}
	owner := medialibrary.Owner{Type: ownerType, ID: aiAgentsItoa64(ownerID)}
	item, err := lib.AddMediaFromStream(owner, fileName, bytes.NewReader(aiAgentsTinyPNG())).
		WithCustomProperties(map[string]any{
			"uploaded_by_id": uploaderID,
			"caption":        "Test receipt photo",
		}).
		ToMediaCollection(ctx, collection, "farmwell_private")
	if err != nil {
		t.Fatalf("attach evidence media: %v", err)
	}
	return item
}

func aiAgentsItoa64(v int64) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func aiAgentsEnvWithClassification(enabled string) laraveltest.Option {
	return laraveltest.Env(map[string]string{
		"AI_CLASSIFICATION_ENABLED": enabled,
	})
}

func TestAiAgentsAllFourAgentsRunAndRecordUsage(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk("farmwell_private"))
	ctx := client.Context()
	owner := client.Create(factories.User)
	team := client.Create(factories.Team)
	aiAgentsSeedMember(t, client, team, owner, enums.TeamRoleOwner)
	_ = client.Create(factories.Farm.For(team))
	_ = client.Create(factories.ExpenseCategory.For(team))

	fake := aitest.New(client).PreventStrayPrompts()

	routing := classifiers.AssistantRoutingDecision{
		Tier:     "fast",
		Domains:  []string{"field_work"},
		ReadOnly: true,
		Metadata: map[string]any{"complexity": "simple", "simple_probability": 0.92},
	}

	assistantDef, err := agents.FarmwellAssistant(ctx, team, owner, agents.FarmwellAssistantOptions{
		Channel: "whatsapp",
		Routing: &routing,
	})
	if err != nil {
		t.Fatalf("FarmwellAssistant: %v", err)
	}
	aitest.ForAgent(fake, assistantDef, aitest.Text("Here is your farm overview."))
	runCtx := agents.WithFarmwellAssistantContext(ctx, team, owner, "whatsapp", &routing, "conv-123")
	res, err := assistantDef.Prompt("How is the farm?").Run(runCtx)
	if err != nil {
		t.Fatalf("FarmwellAssistant.Run: %v", err)
	}
	if !strings.Contains(res.Text, "farm overview") {
		t.Fatalf("unexpected assistant response: %q", res.Text)
	}

	internalDef := agents.InternalFarmSummary()
	aitest.ForAgent(fake, internalDef, aitest.Text("Internal weekly draft."))
	summaryID := int64(42)
	_, err = internalDef.Prompt("Draft weekly update").Run(
		agents.WithInternalFarmSummaryContext(ctx, &team.ID, &owner.ID, enums.AiUsageFeatureSummaryWeekly, &summaryID),
	)
	if err != nil {
		t.Fatalf("InternalFarmSummary.Run: %v", err)
	}

	investorDef := agents.InvestorProgressSummary()
	aitest.ForAgent(fake, investorDef, aitest.Text("Investor progress draft."))
	_, err = investorDef.Prompt("Draft investor progress").Run(
		agents.WithInvestorProgressSummaryContext(ctx, &team.ID, &owner.ID, &summaryID),
	)
	if err != nil {
		t.Fatalf("InvestorProgressSummary.Run: %v", err)
	}

	suggestDef, err := agents.SuggestAssistantFollowUps(ctx, team, owner, "whatsapp")
	if err != nil {
		t.Fatalf("SuggestAssistantFollowUps: %v", err)
	}
	aitest.ForAgent(fake, suggestDef, aitest.Structured(agents.FollowUpSuggestions{
		Suggestions: []string{"Recent expenses", "Pending approvals"},
	}))
	sRes, err := suggestDef.Prompt("Last reply summary").Run(
		agents.WithSuggestFollowUpsContext(ctx, team, owner, "whatsapp"),
	)
	if err != nil {
		t.Fatalf("SuggestAssistantFollowUps.Run: %v", err)
	}
	if len(sRes.Output.Suggestions) != 2 || sRes.Output.Suggestions[0] != "Recent expenses" {
		t.Fatalf("unexpected suggestions: %#v", sRes.Output.Suggestions)
	}

	client.AssertDatabaseHas("ai_usage_events", db.Values{
		"team_id": team.ID,
		"user_id": owner.ID,
		"feature": enums.AiUsageFeatureWhatsappAssistant.String(),
		"status":  "completed",
	})
	client.AssertDatabaseHas("ai_usage_events", db.Values{
		"team_id": team.ID,
		"feature": enums.AiUsageFeatureSummaryWeekly.String(),
	})
	client.AssertDatabaseHas("ai_usage_events", db.Values{
		"team_id": team.ID,
		"feature": enums.AiUsageFeatureSummaryInvestorProgress.String(),
	})

	fake.AssertPromptedCount(4)
}

func TestAiClassifiersAllSixWorkAndFailOpen(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk("farmwell_private"))
	ctx := client.Context()
	owner := client.Create(factories.User)
	investor := client.Create(factories.User)
	team := client.Create(factories.Team)
	aiAgentsSeedMember(t, client, team, owner, enums.TeamRoleOwner)
	aiAgentsSeedMember(t, client, team, investor, enums.TeamRoleInvestor)

	farmA := client.Create(factories.Farm.For(team))
	farmB := client.Create(factories.Farm.For(team))
	cycleA := client.Create(factories.ProductionCycle.For(team).For(farmA), func(m *models.ProductionCycle) {
		m.Status = "active"
	})
	_ = client.Create(factories.ProductionCycle.For(team).For(farmB), func(m *models.ProductionCycle) {
		m.Status = "active"
	})
	catFeed := client.Create(factories.ExpenseCategory.For(team), func(m *models.ExpenseCategory) {
		m.Name = "Feed"
	})
	catFuel := client.Create(factories.ExpenseCategory.For(team), func(m *models.ExpenseCategory) {
		m.Name = "Fuel"
	})
	agreement := client.Create(factories.InvestorAgreement.For(team).For(farmA).For(investor, "investor").For(owner, "created_by"))
	expense := client.Create(factories.Expense.For(team).For(farmA).For(catFeed).For(owner, "recorded_by"))

	expType := model.MorphName[models.Expense]()
	approvalReq := client.Create(factories.ApprovalRequest.For(team).For(agreement), func(m *models.ApprovalRequest) {
		m.FarmID = &farmA.ID
		m.SubjectType = &expType
		m.SubjectID = &expense.ID
	})
	healthEvent := client.Create(factories.HealthEvent.For(team).For(farmA), func(m *models.HealthEvent) {
		m.RecordedByID = &owner.ID
	})
	intake := client.Create(factories.WhatsappIntake.For(team).For(owner, "imported_by"), func(m *models.WhatsappIntake) {
		m.SourceMessage = "Bought 10 bags of feed for farm A today"
	})
	summary := client.Create(factories.AiSummary.For(team).For(owner, "requested_by"), func(m *models.AiSummary) {
		m.Type = "investor_progress"
	})

	mediaItem := aiAgentsStoreEvidenceMedia(t, client, expType, expense.ID, models.ExpenseReceiptsCollection, "receipt.png", owner.ID)

	fake := aitest.FakeClassification(client).PreventStray()

	// 1. RouteAssistantTurn (fast, read-only, finance, wave emoji)
	fake.Respond(
		aitest.NewClassificationReply().
			Choice("primary_domain", "finance", 0.91).
			Boolean("is_write_request", 0.12).
			Choice("complexity", "simple", 0.89).
			Boolean("is_prompt_injection", 0.02).
			Boolean("is_out_of_scope", 0.03).
			Choice("reaction", "looking", 0.88),
	)
	decision := classifiers.RouteAssistantTurn(ctx, team, owner, "Show my recent expenses", "whatsapp", false)
	if decision.Tier != "fast" || !decision.ReadOnly || len(decision.Domains) != 1 || decision.Domains[0] != "finance" {
		t.Fatalf("unexpected routing decision: %#v", decision)
	}
	if decision.Reaction == nil || *decision.Reaction != "👀" {
		t.Fatalf("expected 👀 reaction, got %#v", decision.Reaction)
	}

	// 2. AssessApprovalRisk
	fake.Respond(
		aitest.NewClassificationReply().
			Score("risk_level", 2.1, 0.05, 0.15, 0.70, 0.10).
			Boolean("category_mismatch", 0.82).
			Boolean("unusual_description", 0.40).
			Boolean("possible_split_expense", 0.77),
	)
	client.Attempt(jobs.AssessApprovalRiskJob{ApprovalRequestID: approvalReq.ID}).AssertSucceeded()
	client.Refresh(&approvalReq)
	if approvalReq.AIRiskAssessment == nil || approvalReq.AIRiskAssessment.V["risk_label"] != "Elevated" {
		t.Fatalf("unexpected approval risk assessment: %#v", approvalReq.AIRiskAssessment)
	}

	// 3. AssessHealthEvent
	fake.Respond(
		aitest.NewClassificationReply().
			Score("urgency", 2.9, 0.01, 0.04, 0.15, 0.80).
			Boolean("outbreak_risk", 0.88).
			Boolean("withdrawal_risk", 0.72).
			Choice("suggested_event_type", enums.HealthEventTypeMortalityInvestigation.String(), 0.90),
	)
	client.Attempt(jobs.AssessHealthEventJob{HealthEventID: healthEvent.ID}).AssertSucceeded()
	client.Refresh(&healthEvent)
	if healthEvent.AIAssessment == nil || healthEvent.AIAssessment.V["urgency_label"] != "Critical" {
		t.Fatalf("unexpected health assessment: %#v", healthEvent.AIAssessment)
	}
	if healthEvent.AIAssessment.V["outbreak_risk"] != true || healthEvent.AIAssessment.V["withdrawal_risk"] != true {
		t.Fatalf("expected outbreak_risk and withdrawal_risk true: %#v", healthEvent.AIAssessment.V)
	}

	// 4. TriageWhatsappIntake (auto-fills farm_id & production_cycle_id when >= 0.80)
	fake.Respond(
		aitest.NewClassificationReply().
			Choice("record_type", "expense", 0.95).
			Boolean("is_urgent", 0.10).
			Boolean("needs_follow_up", 0.65).
			Choice("farm_id", "farm_"+aiAgentsItoa64(farmA.ID), 0.92).
			Choice("production_cycle_id", "cycle_"+aiAgentsItoa64(cycleA.ID), 0.86),
	)
	client.Attempt(jobs.TriageWhatsappIntakeJob{WhatsappIntakeID: intake.ID}).AssertSucceeded()
	client.Refresh(&intake)
	if intake.FarmID == nil || *intake.FarmID != farmA.ID {
		t.Fatalf("expected auto-filled farm_id=%d, got %v (triage=%#v)", farmA.ID, intake.FarmID, intake.AiTriage)
	}
	if intake.ProductionCycleID == nil || *intake.ProductionCycleID != cycleA.ID {
		t.Fatalf("expected auto-filled production_cycle_id=%d, got %v", cycleA.ID, intake.ProductionCycleID)
	}
	if intake.AiTriage == nil || intake.AiTriage.V["record_type"] != "expense" || intake.AiTriage.V["needs_follow_up"] != true {
		t.Fatalf("unexpected intake triage: %#v", intake.AiTriage)
	}

	// 5. VerifyEvidenceMedia (category mismatch -> needs_review)
	fake.Respond(
		aitest.NewClassificationReply().
			Boolean("is_legible", 0.95).
			Boolean("is_relevant_proof", 0.90).
			Boolean("matches_record", 0.88).
			Score("audit_readiness", 2.8, 0.0, 0.05, 0.25, 0.70).
			Choice("suggested_category_id", "category_"+aiAgentsItoa64(catFuel.ID), 0.91),
	)
	client.Attempt(jobs.VerifyEvidenceMediaJob{MediaID: mediaItem.ID}).AssertSucceeded()
	updatedMedia, err := medialibrary.From(ctx).Find(ctx, mediaItem.ID)
	if err != nil {
		t.Fatalf("reload media: %v", err)
	}
	verRaw, ok := updatedMedia.CustomProperty("ai_verification")
	if !ok {
		t.Fatalf("expected ai_verification custom property on media")
	}
	ver, _ := verRaw.(map[string]any)
	if ver["status"] != "needs_review" || ver["category_mismatch"] != true {
		t.Fatalf("unexpected ai_verification: %#v", ver)
	}

	// 6. CheckAiSummaryGuardrails (investor_progress includes leaks_internal_notes)
	fake.Respond(
		aitest.NewClassificationReply().
			Boolean("contains_financial_promises", 0.85).
			Boolean("claims_approval_or_publication", 0.12).
			Boolean("contains_ungrounded_numbers", 0.72).
			Boolean("leaks_internal_notes", 0.90),
	)
	report, err := classifiers.CheckAiSummaryGuardrails(ctx, summary, []map[string]any{}, "Guaranteed 50% return!")
	if err != nil {
		t.Fatalf("CheckAiSummaryGuardrails: %v", err)
	}
	if report["passed"] != false {
		t.Fatalf("expected guardrail report failed, got %#v", report)
	}
	flags, _ := report["flags"].([]string)
	if len(flags) != 3 {
		t.Fatalf("expected 3 guardrail flags, got %#v", flags)
	}

	fake.AssertClassifiedTimes(6)
}

func TestAiGenerateAiSummaryDraftAndFailure(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	owner := client.Create(factories.User)
	investor := client.Create(factories.User)
	team := client.Create(factories.Team)
	farm := client.Create(factories.Farm.For(team))
	cycle := client.Create(factories.ProductionCycle.For(team).For(farm))
	agreement := client.Create(factories.InvestorAgreement.For(team).For(farm).For(investor, "investor").For(owner, "created_by"), func(m *models.InvestorAgreement) {
		m.ProductionCycleID = &cycle.ID
		m.Status = "active"
	})
	activity := client.Create(factories.FarmActivity.For(team).For(farm).For(cycle).For(owner, "recorded_by"), func(m *models.FarmActivity) {
		m.ActivityDate = date.Today(ctx)
		m.InvestorSafeSummary = new("Planted 5 hectares of maize cleanly.")
	})

	summary := client.Create(factories.AiSummary.For(team).For(owner, "requested_by"), func(m *models.AiSummary) {
		m.InvestorAgreementID = &agreement.ID
		m.Type = "investor_progress"
		m.Status = "queued"
	})

	aiFake := aitest.New(client).PreventStrayPrompts()
	aiFake.Respond(aitest.Text("Summary draft: maize planted safely for review."))

	clsFake := aitest.FakeClassification(client).PreventStray()
	clsFake.Respond(
		aitest.NewClassificationReply().
			Boolean("contains_financial_promises", 0.05).
			Boolean("claims_approval_or_publication", 0.04).
			Boolean("contains_ungrounded_numbers", 0.10).
			Boolean("leaks_internal_notes", 0.02),
	)

	client.Attempt(jobs.GenerateAiSummary{SummaryID: summary.ID}).AssertSucceeded()
	client.Refresh(&summary)
	if summary.Status != "draft" {
		t.Fatalf("expected status=draft, got %q", summary.Status)
	}
	if summary.GeneratedText == nil || !strings.Contains(*summary.GeneratedText, "maize planted") {
		t.Fatalf("unexpected generated_text: %v", summary.GeneratedText)
	}
	if summary.GuardrailReport == nil || summary.GuardrailReport.V["passed"] != true {
		t.Fatalf("expected passed guardrail_report, got %#v", summary.GuardrailReport)
	}

	// Verify source_records is a JSON object with activities list.
	var srcRaw *string
	row, err := db.Table("ai_summaries").Select("source_records").WhereEq("id", summary.ID).First[struct {
		SourceRecords *string `db:"source_records"`
	}](ctx)
	if err != nil {
		t.Fatalf("query source_records: %v", err)
	}
	srcRaw = row.SourceRecords
	if srcRaw == nil || !strings.Contains(*srcRaw, `"activities"`) {
		t.Fatalf("expected source_records JSON object, got %v", srcRaw)
	}

	// Verify InvestorSummaryEligibility.IsCurrent after publishing.
	now := date.Now(ctx).UTC()
	finalText := "Published summary."
	if err := model.Update(ctx, &summary, db.Values{
		"status":       "published",
		"final_text":   finalText,
		"published_at": now,
	}); err != nil {
		t.Fatalf("publish summary: %v", err)
	}
	client.Refresh(&summary)
	current, err := aisummaries.IsCurrent(ctx, summary, agreement, false)
	if err != nil || !current {
		t.Fatalf("expected IsCurrent=true, got %v err=%v", current, err)
	}
	found, err := aisummaries.ForStatement(ctx, agreement, date.Today(ctx).AddDays(-1).String(), date.Today(ctx).AddDays(1).String(), nil)
	if err != nil || found == nil || found.ID != summary.ID {
		t.Fatalf("expected ForStatement to return summary %d, got %v err=%v", summary.ID, found, err)
	}

	// Mutating activity invalidates eligibility.
	if err := model.Update(ctx, &activity, db.Values{"investor_safe_summary": "Edited summary text"}); err != nil {
		t.Fatalf("update activity: %v", err)
	}
	current, err = aisummaries.IsCurrent(ctx, summary, agreement, false)
	if err != nil || current {
		t.Fatalf("expected IsCurrent=false after activity edit, got %v err=%v", current, err)
	}

	// Non-retryable failure returns queue.Fail; invoking Failed hook marks queued summary failed.
	badSummary := client.Create(factories.AiSummary.For(team).For(owner, "requested_by"), func(m *models.AiSummary) {
		m.Type = "unsupported_type"
		m.Status = "queued"
	})
	badJob := jobs.GenerateAiSummary{SummaryID: badSummary.ID}
	client.Attempt(badJob).AssertFailed()
	if err := badJob.Failed(ctx, errors.New("The summary type is not supported.")); err != nil {
		t.Fatalf("GenerateAiSummary.Failed: %v", err)
	}
	client.Refresh(&badSummary)
	if badSummary.Status != "failed" {
		t.Fatalf("expected bad summary status=failed, got %q", badSummary.Status)
	}
}

func TestAiListenersUsagePricingAndFailedTool(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	owner := client.Create(factories.User)
	team := client.Create(factories.Team)

	price := models.AiModelPrice{
		Provider:             "gemini",
		ModelID:              "gemini-4-hydrogen",
		DisplayName:          "Gemini 4 Hydrogen",
		InputCostPerMillion:  numeric.MustParse("2.000000"),
		OutputCostPerMillion: numeric.MustParse("8.000000"),
		Source:               "models.dev",
		SyncedAt:             date.Now(ctx).UTC(),
	}
	if err := model.Create(ctx, &price); err != nil {
		t.Fatalf("create price: %v", err)
	}

	ucCtx := classifiers.WithUsageContext(ctx, classifiers.UsageContext{
		TeamID:          &team.ID,
		UserID:          &owner.ID,
		Feature:         enums.AiUsageFeatureAssistant,
		ClassifierClass: "App\\Ai\\Agents\\FarmwellAssistant",
	})

	err := listeners.RecordPromptedUsage(ucCtx, ai.Prompted{
		InvocationID:     "inv-paused-1",
		Agent:            agents.FarmwellAssistantName,
		Provider:         "google",
		Model:            "gemini-4-hydrogen-2026-10-01",
		Usage:            ai.Usage{InputTokens: 1000, OutputTokens: 500},
		Steps:            2,
		AwaitingApproval: true,
		Duration:         150 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("RecordPromptedUsage: %v", err)
	}
	// Idempotent duplicate call should not insert a second row.
	_ = listeners.RecordPromptedUsage(ucCtx, ai.Prompted{
		InvocationID: "inv-paused-1",
		Provider:     "google",
		Model:        "gemini-4-hydrogen-2026-10-01",
	})

	client.AssertDatabaseHas("ai_usage_events", db.Values{
		"invocation_id":     "inv-paused-1",
		"provider":          "gemini",
		"status":            "paused",
		"cost_microdollars": 6000, // 1000*2 + 500*8
		"pricing_status":    "priced",
	})
	client.AssertDatabaseCount("ai_usage_events", 1)

	_ = listeners.RecordPromptFailedUsage(ucCtx, ai.PromptFailed{
		InvocationID: "inv-fail-1",
		Agent:        agents.FarmwellAssistantName,
		Provider:     "gemini",
		Model:        "gemini-4-hydrogen",
		Steps:        1,
		Err:          errors.New("timeout"),
		Duration:     50 * time.Millisecond,
	})
	client.AssertDatabaseHas("ai_usage_events", db.Values{
		"invocation_id": "inv-fail-1",
		"status":        "failed",
		"error_message": "timeout",
	})

	_ = listeners.RecordClassifiedUsage(classifiers.WithUsageContext(ctx, classifiers.UsageContext{
		TeamID:          &team.ID,
		UserID:          &owner.ID,
		Feature:         enums.AiUsageFeatureAssistantRouting,
		InvocationID:    "cls-1",
		ClassifierClass: "App\\Ai\\Classifiers\\RouteAssistantTurn",
	}), ai.Classified{
		Provider:      "gemini",
		Model:         "gemini-decision-1",
		QuestionCount: 6,
		Usage:         ai.Usage{InputTokens: 2000, OutputTokens: 0},
		Duration:      20 * time.Millisecond,
	})
	client.AssertDatabaseHas("ai_usage_events", db.Values{
		"invocation_id":     "cls-1",
		"cost_microdollars": 200, // fallback 0.10 per 1M input
		"pricing_status":    "priced",
	})

	if err := listeners.LogFailedAiTool(ctx, ai.ToolFailed{
		InvocationID: "inv-tool-1",
		Agent:        agents.FarmwellAssistantName,
		StepNumber:   1,
		CallID:       "call_1",
		Tool:         "record_expense",
		Err:          errors.New("boom"),
		Duration:     12 * time.Millisecond,
	}); err != nil {
		t.Fatalf("LogFailedAiTool: %v", err)
	}
}

func TestAiActionsSyncBackfillAndAnalytics(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	owner := client.Create(factories.User)
	team := client.Create(factories.Team)

	unpriced := models.AiUsageEvent{
		InvocationID:  "unpriced-1",
		TeamID:        &team.ID,
		UserID:        &owner.ID,
		Feature:       enums.AiUsageFeatureAssistant.String(),
		AgentClass:    "farmwell-assistant",
		Provider:      "gemini",
		ModelName:     "gemini-4-hydrogen",
		Status:        "completed",
		InputTokens:   1000,
		OutputTokens:  1000,
		TotalTokens:   2000,
		PricingStatus: "unpriced",
		OccurredAt:    date.Now(ctx).UTC(),
	}
	if err := model.Create(ctx, &unpriced); err != nil {
		t.Fatalf("create unpriced event: %v", err)
	}

	httpFake := httpclienttest.New(client)
	httpFake.Respond("https://models.dev/*", httpclienttest.JSON(map[string]any{
		"google": map[string]any{
			"models": map[string]any{
				"gemini-4-hydrogen": map[string]any{
					"id":   "gemini-4-hydrogen",
					"name": "Gemini 4 Hydrogen",
					"cost": map[string]any{
						"input":  1.5,
						"output": 4.5,
					},
				},
			},
		},
	}))

	syncRes, err := aiactions.SyncModelsDevPricing(ctx)
	if err != nil {
		t.Fatalf("SyncModelsDevPricing: %v", err)
	}
	if syncRes.SyncedModels != 1 || syncRes.RepricedEvents != 1 {
		t.Fatalf("unexpected sync result: %#v", syncRes)
	}
	client.Refresh(&unpriced)
	if unpriced.PricingStatus != "priced" || unpriced.CostMicrodollars != 6000 {
		t.Fatalf("expected repriced 6000 microdollars, got status=%s cost=%d", unpriced.PricingStatus, unpriced.CostMicrodollars)
	}

	// Backfill idempotency check.
	if err := db.Table("agent_conversations").Insert(ctx, db.Values{
		"id":         "conv-bf-1",
		"user_id":    aiAgentsItoa64(owner.ID),
		"agent":      agents.FarmwellAssistantName,
		"title":      "Backfill",
		"created_at": date.Now(ctx).UTC(),
		"updated_at": date.Now(ctx).UTC(),
	}); err != nil {
		t.Fatalf("insert conversation: %v", err)
	}
	if err := db.Table("agent_conversation_messages").Insert(ctx, db.Values{
		"id":              "msg-bf-1",
		"conversation_id": "conv-bf-1",
		"user_id":         aiAgentsItoa64(owner.ID),
		"agent":           agents.FarmwellAssistantName,
		"role":            "assistant",
		"status":          "completed",
		"content":         "hi",
		"parts":           "[]",
		"usage":           `{"input_tokens":100,"output_tokens":50}`,
		"meta":            `{"provider":"gemini","model":"gemini-4-hydrogen"}`,
		"created_at":      date.Now(ctx).UTC(),
		"updated_at":      date.Now(ctx).UTC(),
	}); err != nil {
		t.Fatalf("insert message: %v", err)
	}

	bf1, err := aiactions.BackfillAiUsageEvents(ctx)
	if err != nil || bf1.Imported != 1 {
		t.Fatalf("expected 1 imported, got %#v err=%v", bf1, err)
	}
	bf2, err := aiactions.BackfillAiUsageEvents(ctx)
	if err != nil || bf2.Skipped != 1 {
		t.Fatalf("expected 1 skipped on rerun, got %#v err=%v", bf2, err)
	}

	analytics, err := aiactions.BuildAiUsageAnalytics(ctx, aiactions.UsageFilters{Range: "30d", TeamID: &team.ID}, 1)
	if err != nil {
		t.Fatalf("BuildAiUsageAnalytics: %v", err)
	}
	if analytics["summary"] == nil {
		t.Fatalf("expected summary in analytics")
	}

	rows, err := aiactions.ExportAiUsageRows(ctx, aiactions.UsageFilters{Range: "30d"})
	if err != nil || len(rows) < 2 {
		t.Fatalf("expected header + rows in CSV export, got len=%d err=%v", len(rows), err)
	}
}

func TestAiHooksDispatchWhenEnabledAndSkipWhenDisabled(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	queued := queuetest.New(client)

	if farmops.OnWhatsappIntakeCreated == nil ||
		farmops.OnEvidenceUploaded == nil ||
		health.OnHealthEventCreated == nil ||
		finance.OnEvidenceUploaded == nil ||
		finance.OnApprovalRequested == nil ||
		investors.OnApprovalRequestCreated == nil ||
		media.OnMediaAttached == nil ||
		tools.OnEvidenceMediaAttached == nil ||
		tools.OnSummaryRequested == nil ||
		tools.OnReportRequested == nil {
		t.Fatal("expected all Wave 3 and tool hooks to be wired by listeners.WireHooks()")
	}

	_ = farmops.OnWhatsappIntakeCreated(ctx, 11)
	_ = farmops.OnEvidenceUploaded(ctx, 22)
	_ = health.OnHealthEventCreated(ctx, 33)
	_ = finance.OnApprovalRequested(ctx, 44)
	_ = tools.OnSummaryRequested(ctx, 55)
	_ = tools.OnReportRequested(ctx, 66)

	queued.AssertPushed(func(j queuetest.Job[jobs.TriageWhatsappIntakeJob]) bool { return j.Job.WhatsappIntakeID == 11 })
	queued.AssertPushed(func(j queuetest.Job[jobs.VerifyEvidenceMediaJob]) bool { return j.Job.MediaID == 22 })
	queued.AssertPushed(func(j queuetest.Job[jobs.AssessHealthEventJob]) bool { return j.Job.HealthEventID == 33 })
	queued.AssertPushed(func(j queuetest.Job[jobs.AssessApprovalRiskJob]) bool { return j.Job.ApprovalRequestID == 44 })
	queued.AssertPushed(func(j queuetest.Job[jobs.GenerateAiSummary]) bool { return j.Job.SummaryID == 55 })
	queued.AssertPushed(func(j queuetest.Job[jobs.GenerateReport]) bool { return j.Job.ReportArtifactID == 66 })

	// When AI_CLASSIFICATION_ENABLED=false, classification hooks do not dispatch.
	disabledClient := tests.New(t, aiAgentsEnvWithClassification("false"))
	disabledQueue := queuetest.New(disabledClient)
	if svc := services.From(disabledClient.Context()); svc.AIConfig.ClassificationEnabled {
		t.Fatal("expected ClassificationEnabled=false")
	}
	_ = health.OnHealthEventCreated(disabledClient.Context(), 99)
	disabledQueue.AssertNothingPushed()
}

func TestRouteAssistantTurnUsesPlainBooleanAndAssistantReasoningLevels(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk("farmwell_private"))
	ctx := client.Context()
	owner := client.Create(factories.User)
	team := client.Create(factories.Team)
	aiAgentsSeedMember(t, client, team, owner, enums.TeamRoleOwner)

	clsFake := aitest.FakeClassification(client).PreventStray()
	clsFake.Respond(
		aitest.NewClassificationReply().
			Choice("primary_domain", "general", 0.90).
			Boolean("is_write_request", 0.05).
			Choice("complexity", "simple", 0.92).
			Boolean("is_prompt_injection", 0.01).
			Boolean("is_out_of_scope", 0.01).
			Choice("reaction", "wave", 0.85),
	)

	decision := classifiers.RouteAssistantTurn(ctx, team, owner, "Hi", "web", false)
	if decision.Tier != "fast" {
		t.Fatalf("expected fast tier, got %q", decision.Tier)
	}
	recordedCls := clsFake.Recorded()
	if len(recordedCls) != 1 {
		t.Fatalf("expected 1 recorded classification, got %d", len(recordedCls))
	}
	var foundWriteQuestion bool
	for _, q := range recordedCls[0].Questions {
		if q.Key == "is_write_request" {
			foundWriteQuestion = true
			if q.Kind != ai.QuestionBoolean {
				t.Fatalf("expected is_write_request kind boolean, got %v", q.Kind)
			}
			if q.TrueDescription != "" || q.FalseDescription != "" {
				t.Fatalf("expected plain boolean without criteria descriptions, got true=%q false=%q", q.TrueDescription, q.FalseDescription)
			}
		}
	}
	if !foundWriteQuestion {
		t.Fatalf("expected is_write_request question in recorded classification: %#v", recordedCls[0].Questions)
	}

	aiFake := aitest.New(client).PreventStrayPrompts()

	fastRouting := classifiers.AssistantRoutingDecision{Tier: "fast"}
	fastDef, err := agents.FarmwellAssistant(ctx, team, owner, agents.FarmwellAssistantOptions{
		Channel: "web",
		Routing: &fastRouting,
	})
	if err != nil {
		t.Fatalf("FarmwellAssistant fast: %v", err)
	}
	aitest.ForAgent(aiFake, fastDef, aitest.Text("Hi!"))
	if _, err := fastDef.Prompt("Hi").Run(ctx); err != nil {
		t.Fatalf("fast run: %v", err)
	}

	flagshipRouting := classifiers.AssistantRoutingDecision{Tier: "flagship"}
	flagshipDef, err := agents.FarmwellAssistant(ctx, team, owner, agents.FarmwellAssistantOptions{
		Channel: "web",
		Routing: &flagshipRouting,
	})
	if err != nil {
		t.Fatalf("FarmwellAssistant flagship: %v", err)
	}
	aitest.ForAgent(aiFake, flagshipDef, aitest.Text("Detailed answer."))
	if _, err := flagshipDef.Prompt("Reconcile expenses").Run(ctx); err != nil {
		t.Fatalf("flagship run: %v", err)
	}

	reqs := aiFake.Requests()
	if len(reqs) != 2 {
		t.Fatalf("expected 2 AI requests, got %d", len(reqs))
	}
	if reqs[0].Request.Reasoning != ai.ReasoningLow {
		t.Fatalf("expected fast tier reasoning=low, got %q", reqs[0].Request.Reasoning)
	}
	if reqs[1].Request.Reasoning != ai.ReasoningMedium {
		t.Fatalf("expected flagship tier reasoning=medium, got %q", reqs[1].Request.Reasoning)
	}
}

func TestFarmwellAssistantInvestorPendingApprovalsStrictNullArgs(t *testing.T) {
	seedInvestorFixture := func(t *testing.T, client *laraveltest.Client) (models.Team, models.User, models.InvestorAgreement, models.ApprovalRequest) {
		t.Helper()
		investor := client.Create(factories.User)
		owner := client.Create(factories.User)
		team := client.Create(factories.Team)
		aiAgentsSeedMember(t, client, team, owner, enums.TeamRoleOwner)
		aiAgentsSeedMember(t, client, team, investor, enums.TeamRoleInvestor)
		farm := client.Create(factories.Farm.For(team))
		agreement := client.Create(factories.InvestorAgreement.For(team).For(farm).For(investor, "investor").For(owner, "created_by"))
		req := client.Create(factories.ApprovalRequest.For(team).For(agreement))
		return team, investor, agreement, req
	}

	decodeToolOutput := func(raw []byte) string {
		var s string
		if err := json.Unmarshal(raw, &s); err == nil {
			return s
		}
		return string(raw)
	}

	t.Run("RepairToolCall strips optional nulls for ListPendingApprovalsTool and QueryWorkspaceTool", func(t *testing.T) {
		client := tests.New(t, laraveltest.FakeDisk("farmwell_private"))
		ctx := client.Context()
		team, investor, agreement, approvalReq := seedInvestorFixture(t, client)

		fake := aitest.New(client).PreventStrayPrompts()
		routing := classifiers.AssistantRoutingDecision{
			Tier:     "fast",
			Domains:  []string{"approvals"},
			ReadOnly: true,
		}
		def, err := agents.FarmwellAssistant(ctx, team, investor, agents.FarmwellAssistantOptions{
			Channel: "whatsapp",
			Routing: &routing,
		})
		if err != nil {
			t.Fatalf("FarmwellAssistant: %v", err)
		}

		aitest.ForAgent(fake, def,
			aitest.Reply{}.
				CallWithID("c1", "ListPendingApprovalsTool", `{"agreement_id":null,"approval_request_id":null}`).
				CallWithID("c2", "QueryWorkspaceTool", `{"resource":"investor_portal","section":"agreements","farm_id":null,"production_cycle_id":null,"budget_id":null,"investor_agreement_id":null,"task":null,"filter":null,"search":null,"page":null,"limit":null}`),
			aitest.Text("You have 1 pending approval request."),
		)

		res, err := def.Prompt("Pending approvals").Run(ctx)
		if err != nil {
			t.Fatalf("FarmwellAssistant.Run failed: %v", err)
		}
		if len(res.Steps) != 2 {
			t.Fatalf("expected 2 steps, got %d", len(res.Steps))
		}
		if len(res.ToolResults) != 2 {
			t.Fatalf("expected 2 tool results, got %d", len(res.ToolResults))
		}

		var foundList, foundQuery bool
		for _, tr := range res.ToolResults {
			if tr.IsError {
				t.Fatalf("tool %s returned error: %s", tr.Name, string(tr.Output))
			}
			out := decodeToolOutput(tr.Output)
			if strings.Contains(out, `"error"`) {
				t.Fatalf("tool %s returned error payload: %s", tr.Name, out)
			}
			switch tr.Name {
			case "ListPendingApprovalsTool":
				foundList = true
				wantID := fmt.Sprintf(`"id":%d`, approvalReq.ID)
				if !strings.Contains(out, wantID) {
					t.Fatalf("expected %s in ListPendingApprovalsTool output, got %s", wantID, out)
				}
			case "QueryWorkspaceTool":
				foundQuery = true
				if !strings.Contains(out, agreement.Title) {
					t.Fatalf("expected agreement title %q in QueryWorkspaceTool output, got %s", agreement.Title, out)
				}
			}
		}
		if !foundList || !foundQuery {
			t.Fatalf("expected both tool results, got %#v", res.ToolResults)
		}
	})

	t.Run("required null argument still fails validation", func(t *testing.T) {
		client := tests.New(t, laraveltest.FakeDisk("farmwell_private"))
		ctx := client.Context()
		team, investor, _, _ := seedInvestorFixture(t, client)

		fake := aitest.New(client).PreventStrayPrompts()
		routing := classifiers.AssistantRoutingDecision{
			Tier:     "fast",
			Domains:  []string{"approvals"},
			ReadOnly: true,
		}
		def, err := agents.FarmwellAssistant(ctx, team, investor, agents.FarmwellAssistantOptions{
			Channel: "whatsapp",
			Routing: &routing,
		})
		if err != nil {
			t.Fatalf("FarmwellAssistant: %v", err)
		}

		aitest.ForAgent(fake, def,
			aitest.Reply{}.CallWithID("c1", "QueryWorkspaceTool", `{"resource":null}`),
			aitest.Text("Could not validate request."),
		)

		res, err := def.Prompt("Check approvals").Run(ctx)
		if err != nil {
			t.Fatalf("FarmwellAssistant.Run failed: %v", err)
		}
		if len(res.ToolResults) != 1 || !res.ToolResults[0].IsError {
			t.Fatalf("expected 1 validation error tool result, got %#v", res.ToolResults)
		}
		if !strings.Contains(string(res.ToolResults[0].Output), "expected non-null value") {
			t.Fatalf("expected 'expected non-null value' error, got %s", string(res.ToolResults[0].Output))
		}
	})

	t.Run("end-to-end via OpenAIProvider against mock Responses API server", func(t *testing.T) {
		var reqNum atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/v1/responses" {
				http.NotFound(w, r)
				return
			}
			n := reqNum.Add(1)
			w.Header().Set("Content-Type", "application/json")
			if n == 1 {
				_, _ = fmt.Fprint(w, `{
					"id": "resp_1",
					"model": "gpt-6.2-sol",
					"status": "completed",
					"output": [
						{
							"type": "function_call",
							"call_id": "call_list",
							"name": "ListPendingApprovalsTool",
							"arguments": "{\"agreement_id\":null,\"approval_request_id\":null}"
						},
						{
							"type": "function_call",
							"call_id": "call_query",
							"name": "QueryWorkspaceTool",
							"arguments": "{\"resource\":\"investor_portal\",\"section\":\"agreements\",\"farm_id\":null,\"production_cycle_id\":null,\"budget_id\":null,\"investor_agreement_id\":null,\"task\":null,\"filter\":null,\"search\":null,\"page\":null,\"limit\":null}"
						}
					],
					"usage": {"input_tokens": 50, "output_tokens": 20}
				}`)
				return
			}
			_, _ = fmt.Fprint(w, `{
				"id": "resp_2",
				"model": "gpt-6.2-sol",
				"status": "completed",
				"output": [
					{
						"type": "message",
						"role": "assistant",
						"content": [
							{"type": "output_text", "text": "You have 1 pending approval request."}
						]
					}
				],
				"usage": {"input_tokens": 80, "output_tokens": 12}
			}`)
		}))
		defer srv.Close()

		client := laraveltest.New(t, bootstrap.Options(),
			laraveltest.Env(map[string]string{
				"APP_ENV":              "testing",
				"APP_DEBUG":            "true",
				"BCRYPT_ROUNDS":        "4",
				"BROADCAST_CONNECTION": "discard",
				"CACHE_STORE":          "memory",
				"DATABASE_URL":         "sqlite::memory:",
				"FEATURE_STORE":        "memory",
				"INERTIA_SSR":          "false",
				"MAIL_MAILER":          "log",
				"OTEL_SDK_DISABLED":    "true",
				"QUEUE_CONNECTION":     "sync",
				"SEARCH_ENGINE":        "database",
				"SESSION_DRIVER":       "memory",
				"SMS_SENDER":           "log",
				"WORKFLOW_STORE":       "memory",
				"AI_PROVIDER":          "openai",
				"OPENAI_API_KEY":       "test-key",
				"OPENAI_URL":           srv.URL + "/v1",
			}),
			laraveltest.RefreshDatabase,
			laraveltest.FakeDisk("farmwell_private"),
		)
		ctx := client.Context()
		team, investor, agreement, approvalReq := seedInvestorFixture(t, client)

		routing := classifiers.AssistantRoutingDecision{
			Tier:     "flagship",
			Domains:  []string{"approvals"},
			ReadOnly: true,
		}
		def, err := agents.FarmwellAssistant(ctx, team, investor, agents.FarmwellAssistantOptions{
			Channel: "whatsapp",
			Routing: &routing,
		})
		if err != nil {
			t.Fatalf("FarmwellAssistant: %v", err)
		}

		res, err := def.Provider(ai.Provider("openai")).Model(ai.ModelID("gpt-6.2-sol")).Prompt("any pending approvals?").Run(ctx)
		if err != nil {
			t.Fatalf("FarmwellAssistant.Run via openai provider failed: %v", err)
		}
		if len(res.Steps) != 2 {
			t.Fatalf("expected 2 steps, got %d", len(res.Steps))
		}
		if len(res.ToolCalls) != 2 {
			t.Fatalf("expected 2 tool calls, got %d", len(res.ToolCalls))
		}
		for _, tc := range res.ToolCalls {
			if tc.Name == "ListPendingApprovalsTool" && string(tc.Arguments) != `{}` {
				t.Fatalf("expected OpenAIProvider to sanitize ListPendingApprovalsTool args to {}, got %s", string(tc.Arguments))
			}
			if tc.Name == "QueryWorkspaceTool" && string(tc.Arguments) != `{"resource":"investor_portal","section":"agreements"}` {
				t.Fatalf("expected OpenAIProvider to sanitize QueryWorkspaceTool args, got %s", string(tc.Arguments))
			}
		}
		for _, tr := range res.ToolResults {
			out := decodeToolOutput(tr.Output)
			if tr.IsError || strings.Contains(out, `"error"`) {
				t.Fatalf("tool %s failed: %s", tr.Name, out)
			}
			if tr.Name == "ListPendingApprovalsTool" && !strings.Contains(out, fmt.Sprintf(`"id":%d`, approvalReq.ID)) {
				t.Fatalf("expected approval ID %d in %s", approvalReq.ID, out)
			}
			if tr.Name == "QueryWorkspaceTool" && !strings.Contains(out, agreement.Title) {
				t.Fatalf("expected agreement title %q in %s", agreement.Title, out)
			}
		}
		if !strings.Contains(res.Text, "1 pending approval") {
			t.Fatalf("unexpected final assistant reply: %q", res.Text)
		}
	})
}

