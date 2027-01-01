package feature_test

import (
	"context"
	"encoding/json"
	"encoding/json/jsontext"
	"fmt"
	"strings"
	"testing"
	"time"

	"go.laravel.com/ai"
	"go.laravel.com/aitest"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
	"go.laravel.com/storage"

	"app/actions/investors"
	"app/agents/tools"
	"app/database/factories"
	"app/enums"
	"app/models"
	"app/services"
	"app/tests"
)

func aiToolsAttachMember(t *testing.T, client *laraveltest.Client, team models.Team, user models.User, role enums.TeamRole) models.Membership {
	t.Helper()
	return client.Create(factories.Membership.For(team).For(user), func(m *models.Membership) {
		m.Role = role.String()
	})
}

func aiToolsSetPlan(t *testing.T, client *laraveltest.Client, team models.Team, plan enums.WorkspacePlan) {
	t.Helper()
	_, _, err := model.UpdateOrCreate[models.TeamSetting](
		client.Context(),
		db.Values{
			"team_id":       team.ID,
			"setting_group": "workspace",
			"setting_key":   "plan",
		},
		db.Values{
			"value": db.NewJSON(map[string]any{"plan": plan.String()}),
		},
	)
	if err != nil {
		t.Fatalf("failed to set team plan: %v", err)
	}
}

func aiToolsDecodeOutput(t *testing.T, res *ai.Response[string]) map[string]any {
	t.Helper()
	if len(res.ToolResults) == 0 {
		t.Fatalf("expected at least one tool result, got none")
	}
	raw := []byte(res.ToolResults[0].Output)
	var asStr string
	if err := json.Unmarshal(raw, &asStr); err == nil {
		var parsed map[string]any
		if err := json.Unmarshal([]byte(asStr), &parsed); err != nil {
			t.Fatalf("failed to decode tool string output %q: %v", asStr, err)
		}
		return parsed
	}
	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("failed to decode tool output %q: %v", string(raw), err)
	}
	return parsed
}

func aiToolsRunRead(t *testing.T, client *laraveltest.Client, fake *aitest.Fake, tool ai.Tool, args map[string]any) map[string]any {
	t.Helper()
	fake.Respond(
		aitest.Call(tool.Spec().Name, args),
		aitest.Text("ok"),
	)
	res, err := ai.Agent("ai-tools-test").Tools(tool).Prompt("run").Run(client.Context())
	if err != nil {
		t.Fatalf("tool %s run failed: %v", tool.Spec().Name, err)
	}
	if res.AwaitingApproval() {
		t.Fatalf("read tool %s unexpectedly required approval", tool.Spec().Name)
	}
	return aiToolsDecodeOutput(t, res)
}

func aiToolsRunApprovedWrite(t *testing.T, client *laraveltest.Client, fake *aitest.Fake, tool ai.Tool, args map[string]any) (*ai.Response[string], map[string]any) {
	t.Helper()
	callID := "call-approve-1"
	fake.Respond(
		aitest.Reply{}.CallWithID(callID, tool.Spec().Name, args),
		aitest.Text("done"),
	)

	agent := ai.Agent("ai-tools-write-test").Tools(tool)
	paused, err := agent.Prompt("execute").Run(client.Context())
	if err != nil {
		t.Fatalf("tool %s initial run failed: %v", tool.Spec().Name, err)
	}
	if !paused.AwaitingApproval() {
		t.Fatalf("write tool %s must require approval before executing", tool.Spec().Name)
	}
	if len(paused.PendingApprovals) != 1 || paused.PendingApprovals[0].CallID != callID {
		t.Fatalf("unexpected pending approvals for %s: %+v", tool.Spec().Name, paused.PendingApprovals)
	}

	resumed, err := agent.ContinueWith(paused.ApprovalToken, ai.Approve(callID)).Run(client.Context())
	if err != nil {
		t.Fatalf("tool %s approved resume failed: %v", tool.Spec().Name, err)
	}
	return paused, aiToolsDecodeOutput(t, resumed)
}

func aiToolsToolNames(list []ai.Tool) map[string]bool {
	out := make(map[string]bool, len(list))
	for _, item := range list {
		out[item.Spec().Name] = true
	}
	return out
}

func TestAiToolsReadAndAuthorizationScoping(t *testing.T) {
	client := tests.New(t)
	fake := aitest.New(client).PreventStrayPrompts()

	owner := client.Create(factories.User)
	operator := client.Create(factories.User)
	investor := client.Create(factories.User)
	otherInvestor := client.Create(factories.User)

	team := client.Create(factories.ProTeam)
	otherTeam := client.Create(factories.ProTeam)

	aiToolsAttachMember(t, client, team, owner, enums.TeamRoleOwner)
	aiToolsAttachMember(t, client, team, operator, enums.TeamRoleOperator)
	aiToolsAttachMember(t, client, team, investor, enums.TeamRoleInvestor)
	aiToolsAttachMember(t, client, team, otherInvestor, enums.TeamRoleInvestor)
	aiToolsAttachMember(t, client, otherTeam, owner, enums.TeamRoleOwner)

	farm := client.Create(factories.Farm.For(team), func(f *models.Farm) {
		f.Name = "Green Valley Poultry"
		f.FarmType = "poultry"
	})
	otherFarm := client.Create(factories.Farm.For(otherTeam), func(f *models.Farm) {
		f.Name = "Secret Other Farm"
		f.FarmType = "crop"
	})

	cycle := client.Create(factories.ProductionCycle.For(team).For(farm), func(c *models.ProductionCycle) {
		c.Status = "active"
		c.Name = "Batch 1"
	})
	lowItem := client.Create(factories.InventoryItem.For(team).For(farm), func(item *models.InventoryItem) {
		item.Name = "Starter Mash"
		item.CurrentQuantity = numeric.MustParse("2")
		item.ReorderLevel = numeric.MustParse("5")
		item.IsActive = new(true)
	})
	task := client.Create(factories.FarmTask.For(team).For(farm), func(tk *models.FarmTask) {
		tk.Status = "planned"
		tk.Title = "Vaccinate birds"
	})

	cat := client.Create(factories.ExpenseCategory.For(team), func(c *models.ExpenseCategory) {
		c.Name = "Feed"
		c.Slug = "feed"
	})
	ag1 := client.Create(factories.InvestorAgreement.For(team).For(farm).For(investor, "investor").For(owner, "created_by"), func(a *models.InvestorAgreement) {
		a.Title = "Investor One Deal"
		a.Currency = "NGN"
	})
	ag2 := client.Create(factories.InvestorAgreement.For(team).For(farm).For(otherInvestor, "investor").For(owner, "created_by"), func(a *models.InvestorAgreement) {
		a.Title = "Investor Two Deal"
		a.Currency = "NGN"
	})
	_ = client.Create(factories.InvestorAgreement.For(otherTeam).For(otherFarm).For(investor, "investor").For(owner, "created_by"), func(a *models.InvestorAgreement) {
		a.Title = "Other Team Deal"
		a.Currency = "NGN"
	})

	client.Create(factories.FundingPhase.For(team).For(farm).For(ag1).For(owner, "created_by"), func(p *models.FundingPhase) {
		p.Name = "Phase Alpha"
		p.Currency = "NGN"
		p.ExternallyReleasedAmountMinor = 500_000
	})
	exp1 := client.Create(factories.Expense.For(team).For(farm).For(cat).For(ag1).For(owner, "recorded_by"), func(e *models.Expense) {
		e.Description = "Broiler feed purchase"
		e.AmountMinor = 120_000
		e.Currency = "NGN"
		e.Status = "approved"
		e.InvestorVisibilityStatus = "approved"
	})
	client.Create(factories.Expense.For(otherTeam).For(otherFarm).For(owner, "recorded_by"), func(e *models.Expense) {
		e.Description = "Other team secret expense"
		e.AmountMinor = 999_900
		e.Currency = "NGN"
		e.Status = "approved"
	})

	pendingReq := client.Create(factories.ApprovalRequest.For(team).For(ag1), func(r *models.ApprovalRequest) {
		r.Status = "clarification_requested"
		r.RequestType = "expense"
		r.SubjectType = new(model.MorphName[models.Expense]())
		r.SubjectID = new(exp1.ID)
		r.RequestedAmountMinor = 200_000
		r.Currency = "NGN"
	})
	client.Create(factories.ApprovalRequest.For(team).For(ag2), func(r *models.ApprovalRequest) {
		r.Status = "pending"
		r.RequestedAmountMinor = 300_000
		r.Currency = "NGN"
	})
	client.Create(factories.InvestorComment.For(team).For(ag1).For(owner, "author"), func(c *models.InvestorComment) {
		c.SubjectType = new(model.MorphName[models.ApprovalRequest]())
		c.SubjectID = new(pendingReq.ID)
		c.Body = "Invoice attached shortly."
	})

	ownerTC := tools.Context{Team: team, User: owner}
	operatorTC := tools.Context{Team: team, User: operator}
	investorTC := tools.Context{Team: team, User: investor}

	// GetWorkspaceOverviewTool: owner sees only team records; investor denied.
	overview := aiToolsRunRead(t, client, fake, tools.NewGetWorkspaceOverviewTool(ownerTC), map[string]any{})
	if len(overview["farms"].([]any)) != 1 || overview["farms"].([]any)[0].(map[string]any)["name"] != farm.Name {
		t.Fatalf("unexpected overview farms: %#v", overview["farms"])
	}
	if len(overview["cycles"].([]any)) != 1 || int64(overview["cycles"].([]any)[0].(map[string]any)["id"].(float64)) != cycle.ID {
		t.Fatalf("unexpected overview cycles: %#v", overview["cycles"])
	}
	if len(overview["low_stock_items"].([]any)) != 1 || int64(overview["low_stock_items"].([]any)[0].(map[string]any)["id"].(float64)) != lowItem.ID {
		t.Fatalf("unexpected overview low stock: %#v", overview["low_stock_items"])
	}
	if len(overview["open_tasks"].([]any)) != 1 || int64(overview["open_tasks"].([]any)[0].(map[string]any)["id"].(float64)) != task.ID {
		t.Fatalf("unexpected overview tasks: %#v", overview["open_tasks"])
	}
	if denied := aiToolsRunRead(t, client, fake, tools.NewGetWorkspaceOverviewTool(investorTC), map[string]any{}); denied["error"] == nil {
		t.Fatalf("expected investor to be denied GetWorkspaceOverviewTool")
	}

	// GetFinanceSummaryTool: owner gets accurate totals; operator denied; search scopes properly.
	fin := aiToolsRunRead(t, client, fake, tools.NewGetFinanceSummaryTool(ownerTC), map[string]any{"record_search": "Broiler"})
	totals := fin["totals"].(map[string]any)
	if totals["released"] != "5000.00" || totals["spent"] != "1200.00" || totals["balance"] != "3800.00" {
		t.Fatalf("unexpected finance totals: %#v", totals)
	}
	if len(fin["recent_expenses"].([]any)) != 1 {
		t.Fatalf("expected 1 filtered expense, got %#v", fin["recent_expenses"])
	}
	if denied := aiToolsRunRead(t, client, fake, tools.NewGetFinanceSummaryTool(operatorTC), map[string]any{}); denied["error"] == nil {
		t.Fatalf("expected operator to be denied GetFinanceSummaryTool")
	}

	// GetInvestorSummaryTool: investor sees only own agreement on this team (not ag2, not otherTeam).
	invSummary := aiToolsRunRead(t, client, fake, tools.NewGetInvestorSummaryTool(investorTC), map[string]any{})
	ags := invSummary["agreements"].([]any)
	if len(ags) != 1 || ags[0].(map[string]any)["title"] != ag1.Title {
		t.Fatalf("expected only ag1 for investor, got %#v", ags)
	}
	if denied := aiToolsRunRead(t, client, fake, tools.NewGetInvestorSummaryTool(operatorTC), map[string]any{}); denied["error"] == nil {
		t.Fatalf("expected operator to be denied GetInvestorSummaryTool")
	}

	// ListPendingApprovalsTool: investor sees only own request with review_token and clarification reply.
	approvals := aiToolsRunRead(t, client, fake, tools.NewListPendingApprovalsTool(investorTC), map[string]any{})
	reqList := approvals["approval_requests"].([]any)
	if len(reqList) != 1 {
		t.Fatalf("expected 1 approval request for investor, got %#v", reqList)
	}
	firstReq := reqList[0].(map[string]any)
	if firstReq["review_token"] == nil || len(firstReq["clarification_replies"].([]any)) != 1 {
		t.Fatalf("expected review_token and 1 clarification reply, got %#v", firstReq)
	}

	// QueryWorkspaceTool: strips reviewToken, uses TeamPath (no /_t/), denies cross-team farm_id & unauthorized resource.
	catalog := tools.NewWorkspaceToolCatalog()
	ownerCatalogTools, err := catalog.For(client.Context(), team, owner, nil, true)
	if err != nil {
		t.Fatalf("catalog.For failed: %v", err)
	}
	var queryTool ai.Tool
	for _, tl := range ownerCatalogTools {
		if tl.Spec().Name == "QueryWorkspaceTool" {
			queryTool = tl
		}
	}
	if queryTool == nil {
		t.Fatalf("expected QueryWorkspaceTool for owner")
	}
	appRes := aiToolsRunRead(t, client, fake, queryTool, map[string]any{"resource": "approvals"})
	if strings.Contains(appRes["url"].(string), "/_t/") {
		t.Fatalf("QueryWorkspaceTool leaked /_t/ prefix: %s", appRes["url"])
	}
	if dataMap, ok := appRes["data"].(map[string]any); ok {
		if list, ok := dataMap["approvalRequests"].([]any); ok {
			for _, item := range list {
				if row, ok := item.(map[string]any); ok {
					if _, leaked := row["reviewToken"]; leaked {
						t.Fatalf("QueryWorkspaceTool leaked reviewToken: %#v", row)
					}
					if _, leaked := row["review_token"]; leaked {
						t.Fatalf("QueryWorkspaceTool leaked review_token: %#v", row)
					}
				}
			}
		}
	}
	crossFarm := aiToolsRunRead(t, client, fake, queryTool, map[string]any{"resource": "farm", "farm_id": otherFarm.ID})
	if crossFarm["error"] == nil {
		t.Fatalf("expected cross-team farm query denial, got %#v", crossFarm)
	}
	cycleRes := aiToolsRunRead(t, client, fake, queryTool, map[string]any{
		"resource": "production_cycle", "farm_id": farm.ID, "production_cycle_id": cycle.ID,
	})
	if pdfURL, _ := cycleRes["summary_pdf"].(string); pdfURL == "" || strings.Contains(pdfURL, "/_t/") {
		t.Fatalf("unexpected summary_pdf URL: %q", pdfURL)
	}
	badSection := aiToolsRunRead(t, client, fake, queryTool, map[string]any{"resource": "finance", "section": "secrets"})
	if badSection["error"] == nil {
		t.Fatalf("expected unavailable section error")
	}
	opQueryTools, _ := catalog.For(client.Context(), team, operator, []string{"finance"}, true)
	if len(opQueryTools) != 1 {
		t.Fatalf("expected operator to get only dashboard-scoped QueryWorkspaceTool, got %d", len(opQueryTools))
	}
	opQueryRes := aiToolsRunRead(t, client, fake, opQueryTools[0], map[string]any{"resource": "finance"})
	if opQueryRes["error"] == nil {
		t.Fatalf("expected operator to be denied finance resource in QueryWorkspaceTool")
	}
	invQueryTools, _ := catalog.For(client.Context(), team, investor, []string{"finance"}, true)
	if len(invQueryTools) != 0 {
		t.Fatalf("expected investor to have zero finance query tools, got %d", len(invQueryTools))
	}
}

func TestAiToolsWriteToolsRequireApprovalAndExecute(t *testing.T) {
	client := tests.New(t)
	fake := aitest.New(client).PreventStrayPrompts()

	owner := client.Create(factories.User)
	operator := client.Create(factories.User)
	investor := client.Create(factories.User)
	otherTeam := client.Create(factories.ProTeam)
	team := client.Create(factories.ProTeam)

	aiToolsAttachMember(t, client, team, owner, enums.TeamRoleOwner)
	aiToolsAttachMember(t, client, team, operator, enums.TeamRoleOperator)
	aiToolsAttachMember(t, client, team, investor, enums.TeamRoleInvestor)
	aiToolsAttachMember(t, client, otherTeam, owner, enums.TeamRoleOwner)

	farm := client.Create(factories.Farm.For(team), func(f *models.Farm) {
		f.FarmType = "poultry"
	})
	otherFarm := client.Create(factories.Farm.For(otherTeam))
	cycle := client.Create(factories.ProductionCycle.For(team).For(farm), func(c *models.ProductionCycle) {
		c.Status = "active"
	})
	cat := client.Create(factories.ExpenseCategory.For(team), func(c *models.ExpenseCategory) {
		c.Name = "Medication"
		c.Slug = "medication"
	})
	ag := client.Create(factories.InvestorAgreement.For(team).For(farm).For(investor, "investor").For(owner, "created_by"), func(a *models.InvestorAgreement) {
		a.Currency = "NGN"
		a.Status = "active"
	})
	today := date.Today(client.Context()).String()

	ownerTC := tools.Context{Team: team, User: owner}
	operatorTC := tools.Context{Team: team, User: operator}
	investorTC := tools.Context{Team: team, User: investor}

	// 1. RecordDailyLogTool
	_, logOut := aiToolsRunApprovedWrite(t, client, fake, tools.NewRecordDailyLogTool(ownerTC), map[string]any{
		"farm_id": farm.ID, "production_cycle_id": cycle.ID, "log_date": today, "mortality_count": 2, "feed_used_kg": 15.5,
	})
	if logOut["recorded"] != true {
		t.Fatalf("RecordDailyLogTool failed: %#v", logOut)
	}
	// Cross-team farm denied
	_, crossLog := aiToolsRunApprovedWrite(t, client, fake, tools.NewRecordDailyLogTool(ownerTC), map[string]any{
		"farm_id": otherFarm.ID, "log_date": today,
	})
	if crossLog["error"] == nil {
		t.Fatalf("expected cross-team farm denial in RecordDailyLogTool")
	}

	// 2. RecordFarmActivityTool
	_, actOut := aiToolsRunApprovedWrite(t, client, fake, tools.NewRecordFarmActivityTool(operatorTC), map[string]any{
		"farm_id": farm.ID, "activity_date": today, "activity_type": "Vaccination", "description": "Newcastle vaccine applied",
	})
	if actOut["recorded"] != true {
		t.Fatalf("RecordFarmActivityTool failed: %#v", actOut)
	}

	// 3. RecordExpenseTool
	_, expOut := aiToolsRunApprovedWrite(t, client, fake, tools.NewRecordExpenseTool(ownerTC), map[string]any{
		"farm_id": farm.ID, "expense_category_id": cat.ID, "amount": "2500.00", "incurred_on": today, "description": "Vitamins",
	})
	if expOut["recorded"] != true || expOut["amount"] != "2500.00" {
		t.Fatalf("RecordExpenseTool failed: %#v", expOut)
	}
	expenseID := int64(expOut["expense_id"].(float64))

	// 4. CorrectExpenseTool
	_, corrOut := aiToolsRunApprovedWrite(t, client, fake, tools.NewCorrectExpenseTool(ownerTC), map[string]any{
		"expense_id": expenseID, "amount": "2750.00", "reason": "Receipt adjusted for tax",
	})
	if corrOut["corrected"] != true {
		t.Fatalf("CorrectExpenseTool failed: %#v", corrOut)
	}
	client.AssertDatabaseHas("expenses", db.Values{"id": expenseID, "amount_minor": 275_000})

	// 5. CreateFundingPhaseTool
	_, phaseOut := aiToolsRunApprovedWrite(t, client, fake, tools.NewCreateFundingPhaseTool(ownerTC), map[string]any{
		"farm_id": farm.ID, "investor_agreement_id": ag.ID, "name": "Brooder Upgrade", "requested_amount": "10000.00",
	})
	if phaseOut["created"] != true {
		t.Fatalf("CreateFundingPhaseTool failed: %#v", phaseOut)
	}
	phaseID := int64(phaseOut["funding_phase_id"].(float64))

	// 6. UpdateFundingRequestTool
	_, updPhaseOut := aiToolsRunApprovedWrite(t, client, fake, tools.NewUpdateFundingRequestTool(ownerTC), map[string]any{
		"funding_phase_id": phaseID, "name": "Brooder Upgrade v2", "requested_amount": "12000.00",
	})
	if updPhaseOut["updated"] != true {
		t.Fatalf("UpdateFundingRequestTool failed: %#v", updPhaseOut)
	}
	client.AssertDatabaseHas("funding_phases", db.Values{"id": phaseID, "name": "Brooder Upgrade v2", "requested_amount_minor": 1_200_000})

	// 7. DecideApprovalRequestTool: owner denied; investor approves funding release request.
	phase, err := model.Find[models.FundingPhase](client.Context(), phaseID)
	if err != nil {
		t.Fatalf("failed to load phase: %v", err)
	}
	approvalReq := client.Create(factories.ApprovalRequest.For(team).For(ag), func(r *models.ApprovalRequest) {
		r.RequestType = "funding_release"
		r.Status = "pending"
		r.SubjectType = new(model.MorphName[models.FundingPhase]())
		r.SubjectID = new(phase.ID)
		r.RequestedAmountMinor = 1_200_000
		r.Currency = "NGN"
	})
	reviewToken := investors.ComputeReviewToken(approvalReq, &phase, nil)
	if reviewToken == nil {
		t.Fatalf("expected non-nil review token")
	}

	_, ownerDecide := aiToolsRunApprovedWrite(t, client, fake, tools.NewDecideApprovalRequestTool(ownerTC), map[string]any{
		"approval_request_id": approvalReq.ID, "decision": "approved", "review_token": *reviewToken,
	})
	if ownerDecide["error"] == nil {
		t.Fatalf("expected owner to be blocked from DecideApprovalRequestTool")
	}

	_, invDecide := aiToolsRunApprovedWrite(t, client, fake, tools.NewDecideApprovalRequestTool(investorTC), map[string]any{
		"approval_request_id": approvalReq.ID, "decision": "approved", "review_token": *reviewToken, "approved_amount": "12000.00",
	})
	if invDecide["decided"] != true || invDecide["status"] != "approved" {
		t.Fatalf("DecideApprovalRequestTool failed: %#v", invDecide)
	}

	// 8. RecordFundingReleaseTool
	_, relOut := aiToolsRunApprovedWrite(t, client, fake, tools.NewRecordFundingReleaseTool(ownerTC), map[string]any{
		"funding_phase_id": phaseID, "amount": "5000.00", "released_on": today,
	})
	if relOut["released"] != true || relOut["released_amount"] != "5000.00" {
		t.Fatalf("RecordFundingReleaseTool failed: %#v", relOut)
	}

	// 9. UpdateAgreementFundingTool
	_, agUpd := aiToolsRunApprovedWrite(t, client, fake, tools.NewUpdateAgreementFundingTool(ownerTC), map[string]any{
		"investor_agreement_id": ag.ID, "amount_funded": "6500.00",
	})
	if agUpd["updated"] != true || agUpd["amount_funded"] != "6500.00" {
		t.Fatalf("UpdateAgreementFundingTool failed: %#v", agUpd)
	}

	// 10. ReplyToClarificationTool
	clarReq := client.Create(factories.ApprovalRequest.For(team).For(ag), func(r *models.ApprovalRequest) {
		r.Status = "clarification_requested"
		r.RequestedAmountMinor = 50_000
		r.Currency = "NGN"
	})
	_, replyOut := aiToolsRunApprovedWrite(t, client, fake, tools.NewReplyToClarificationTool(ownerTC), map[string]any{
		"approval_request_id": clarReq.ID, "body": "Here is the breakdown.",
	})
	if replyOut["replied"] != true {
		t.Fatalf("ReplyToClarificationTool failed: %#v", replyOut)
	}
	client.AssertDatabaseHas("investor_comments", db.Values{"subject_id": clarReq.ID, "body": "Here is the breakdown."})
}

func TestAiToolsSendWhatsappReportPdfTool(t *testing.T) {
	client := tests.New(t)
	fake := aitest.New(client).PreventStrayPrompts()

	owner := client.Create(factories.User)
	investor := client.Create(factories.User)
	operator := client.Create(factories.User)
	team := client.Create(factories.ProTeam)
	aiToolsAttachMember(t, client, team, owner, enums.TeamRoleOwner)
	aiToolsAttachMember(t, client, team, investor, enums.TeamRoleInvestor)
	aiToolsAttachMember(t, client, team, operator, enums.TeamRoleOperator)

	farm := client.Create(factories.Farm.For(team), func(f *models.Farm) {
		f.Name = "Delta Catfish Farm"
		f.FarmType = "aquaculture"
	})
	cycle := client.Create(factories.ProductionCycle.For(team).For(farm), func(c *models.ProductionCycle) {
		c.Name = "Pond Cycle A"
		c.Status = "active"
	})
	ag := client.Create(factories.InvestorAgreement.For(team).For(farm).For(investor, "investor").For(owner, "created_by"), func(a *models.InvestorAgreement) {
		a.Title = "Delta Pond Deal"
		a.Status = "active"
		a.Currency = "NGN"
	})

	httpFake := httpclienttest.New(client).PreventStrayRequests()
	httpFake.Respond("graph.facebook.com/v25.0/phone-1/media", httpclienttest.JSON(map[string]any{"id": "media-pdf-1"}))
	httpFake.Respond("graph.facebook.com/v25.0/phone-1/messages", httpclienttest.JSON(map[string]any{"messages": []map[string]any{{"id": "wamid.1"}}}))

	svcs := services.From(client.Context())
	svcs.WhatsApp = services.NewWhatsappCloudClient(services.WhatsAppConfig{
		Enabled:       true,
		AccessToken:   "test-token",
		PhoneNumberID: "phone-1",
		APIVersion:    "v25.0",
	})

	// Cycle summary PDF via owner
	ownerTC := tools.Context{Team: team, User: owner, RecipientWaID: "2348011112222", Channel: "whatsapp"}
	cycleOut := aiToolsRunRead(t, client, fake, tools.NewSendWhatsappReportPdfTool(ownerTC), map[string]any{
		"report_type": "cycle_summary", "production_cycle_id": cycle.ID,
	})
	if cycleOut["sent"] != true || cycleOut["report_type"] != "cycle_summary" {
		t.Fatalf("cycle_summary PDF send failed: %#v", cycleOut)
	}

	// Investor statement PDF via investor
	investorTC := tools.Context{Team: team, User: investor, RecipientWaID: "2348011113333", Channel: "whatsapp"}
	stmtOut := aiToolsRunRead(t, client, fake, tools.NewSendWhatsappReportPdfTool(investorTC), map[string]any{
		"report_type": "investor_statement", "investor_agreement_id": ag.ID,
	})
	if stmtOut["sent"] != true || stmtOut["report_type"] != "investor_statement" {
		t.Fatalf("investor_statement PDF send failed: %#v", stmtOut)
	}

	// Operator denied investor statement
	opTC := tools.Context{Team: team, User: operator, RecipientWaID: "2348011114444", Channel: "whatsapp"}
	denied := aiToolsRunRead(t, client, fake, tools.NewSendWhatsappReportPdfTool(opTC), map[string]any{
		"report_type": "investor_statement",
	})
	if denied["error"] == nil {
		t.Fatalf("expected operator denied investor_statement PDF")
	}

	httpFake.AssertSentCount(4) // 2 media uploads + 2 document sends
}

func TestAiToolsSendWhatsappReportExcelExportsAndPermissions(t *testing.T) {
	client := tests.New(t)
	fake := aitest.New(client).PreventStrayPrompts()

	owner := client.Create(factories.User)
	operator := client.Create(factories.User)
	investor := client.Create(factories.User)
	team := client.Create(factories.ProTeam)
	aiToolsAttachMember(t, client, team, owner, enums.TeamRoleOwner)
	aiToolsAttachMember(t, client, team, operator, enums.TeamRoleOperator)
	aiToolsAttachMember(t, client, team, investor, enums.TeamRoleInvestor)

	farm := client.Create(factories.Farm.For(team), func(f *models.Farm) {
		f.Name = "Delta Catfish Farm"
		f.FarmType = "aquaculture"
	})
	cat := client.Create(factories.ExpenseCategory.For(team), func(c *models.ExpenseCategory) {
		c.Name = "Feed"
		c.Slug = "feed"
	})
	today := date.Today(client.Context())
	periodStart := today.AddDays(-15)
	budget := client.Create(factories.Budget.For(team).For(farm).For(owner, "created_by"), func(b *models.Budget) {
		b.Name = "Q4 Catfish Budget"
		b.Currency = "NGN"
		b.PeriodStartOn = &periodStart
		b.PeriodEndOn = &today
	})
	client.Create(factories.BudgetLine.For(team).For(farm).For(budget).For(cat), func(bl *models.BudgetLine) {
		bl.Currency = "NGN"
		bl.PlannedAmountMinor = 500_000
	})
	client.Create(factories.Expense.For(team).For(farm).For(cat).For(owner, "recorded_by"), func(e *models.Expense) {
		e.BudgetID = &budget.ID
		e.AmountMinor = 250_000
		e.Currency = "NGN"
		e.IncurredOn = today
		e.Status = "approved"
		e.Description = "Floating fish feed"
	})
	client.Create(factories.FarmActivity.For(team).For(farm), func(a *models.FarmActivity) {
		a.ActivityDate = today
		a.ActivityType = "feeding"
		a.Description = "Morning pond feeding"
		a.Status = "completed"
	})

	const xlsxMime = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	type recordedUpload struct {
		formType string
		files    []httpclienttest.File
	}
	var uploaded []recordedUpload
	var sentDocs []map[string]any

	httpFake := httpclienttest.New(client).PreventStrayRequests()
	httpFake.Respond("graph.facebook.com/v25.0/phone-1/media", httpclienttest.AnswerFunc(func(req *httpclienttest.Request) httpclienttest.Answer {
		formType, _ := req.Data()["type"].(string)
		uploaded = append(uploaded, recordedUpload{
			formType: formType,
			files:    append([]httpclienttest.File(nil), req.Files...),
		})
		return httpclienttest.JSON(map[string]any{"id": fmt.Sprintf("media-xlsx-%d", len(uploaded))})
	}))
	httpFake.Respond("graph.facebook.com/v25.0/phone-1/messages", httpclienttest.AnswerFunc(func(req *httpclienttest.Request) httpclienttest.Answer {
		var payload map[string]any
		_ = json.Unmarshal(req.Body, &payload)
		sentDocs = append(sentDocs, payload)
		return httpclienttest.JSON(map[string]any{"messages": []map[string]any{{"id": "wamid.xlsx"}}})
	}))

	svcs := services.From(client.Context())
	svcs.WhatsApp = services.NewWhatsappCloudClient(services.WhatsAppConfig{
		Enabled:       true,
		AccessToken:   "test-token",
		PhoneNumberID: "phone-1",
		APIVersion:    "v25.0",
	})

	ownerTC := tools.Context{Team: team, User: owner, RecipientWaID: "2348011112222", Channel: "whatsapp"}
	opTC := tools.Context{Team: team, User: operator, RecipientWaID: "2348011114444", Channel: "whatsapp"}
	invTC := tools.Context{Team: team, User: investor, RecipientWaID: "2348011113333", Channel: "whatsapp"}

	// 1. Owner sends budget_variance .xlsx with Excel MIME type.
	bvOut := aiToolsRunRead(t, client, fake, tools.NewSendWhatsappReportPdfTool(ownerTC), map[string]any{
		"report_type": "budget_variance",
		"budget_id":   budget.ID,
	})
	if bvOut["sent"] != true || bvOut["report_type"] != "budget_variance" || !strings.HasSuffix(fmt.Sprint(bvOut["filename"]), ".xlsx") {
		t.Fatalf("budget_variance XLSX send failed: %#v", bvOut)
	}

	// 2. Owner sends activity_log .xlsx with Excel MIME type.
	actOut := aiToolsRunRead(t, client, fake, tools.NewSendWhatsappReportPdfTool(ownerTC), map[string]any{
		"report_type": "activity_log",
		"farm_id":     farm.ID,
	})
	if actOut["sent"] != true || actOut["report_type"] != "activity_log" || !strings.HasSuffix(fmt.Sprint(actOut["filename"]), ".xlsx") {
		t.Fatalf("activity_log XLSX send failed: %#v", actOut)
	}

	// 3. Operator (has viewFieldWork, lacks viewFinance): allowed activity_log, denied budget_variance.
	opActOut := aiToolsRunRead(t, client, fake, tools.NewSendWhatsappReportPdfTool(opTC), map[string]any{
		"report_type": "activity_log",
		"farm_id":     farm.ID,
	})
	if opActOut["sent"] != true || opActOut["report_type"] != "activity_log" {
		t.Fatalf("expected operator allowed activity_log XLSX, got: %#v", opActOut)
	}
	opDenied := aiToolsRunRead(t, client, fake, tools.NewSendWhatsappReportPdfTool(opTC), map[string]any{
		"report_type": "budget_variance",
		"budget_id":   budget.ID,
	})
	if opDenied["error"] == nil {
		t.Fatalf("expected operator denied budget_variance XLSX, got: %#v", opDenied)
	}

	// 4. Investor (lacks viewFinance and viewFieldWork): denied both.
	invDeniedBV := aiToolsRunRead(t, client, fake, tools.NewSendWhatsappReportPdfTool(invTC), map[string]any{
		"report_type": "budget_variance",
		"budget_id":   budget.ID,
	})
	if invDeniedBV["error"] == nil {
		t.Fatalf("expected investor denied budget_variance XLSX, got: %#v", invDeniedBV)
	}
	invDeniedAct := aiToolsRunRead(t, client, fake, tools.NewSendWhatsappReportPdfTool(invTC), map[string]any{
		"report_type": "activity_log",
		"farm_id":     farm.ID,
	})
	if invDeniedAct["error"] == nil {
		t.Fatalf("expected investor denied activity_log XLSX, got: %#v", invDeniedAct)
	}

	// Verify exact HTTP calls: 3 successful exports (owner budget_variance, owner activity_log, operator activity_log) = 3 uploads + 3 messages.
	httpFake.AssertSentCount(6)
	if len(uploaded) != 3 || len(sentDocs) != 3 {
		t.Fatalf("expected 3 uploads and 3 document messages, got %d uploads, %d docs", len(uploaded), len(sentDocs))
	}
	for i, up := range uploaded {
		if up.formType != xlsxMime {
			t.Fatalf("upload %d form type = %q, want %q", i, up.formType, xlsxMime)
		}
		if len(up.files) != 1 || up.files[0].ContentType != xlsxMime || !strings.HasSuffix(up.files[0].Name, ".xlsx") {
			t.Fatalf("upload %d unexpected file part: %+v", i, up.files)
		}
		// XLSX files are ZIP archives starting with PK\x03\x04.
		if len(up.files[0].Contents) < 4 || string(up.files[0].Contents[:4]) != "PK\x03\x04" {
			t.Fatalf("upload %d missing XLSX ZIP magic bytes", i)
		}
	}
	for i, docMsg := range sentDocs {
		doc, _ := docMsg["document"].(map[string]any)
		fname, _ := doc["filename"].(string)
		if docMsg["type"] != "document" || !strings.HasSuffix(fname, ".xlsx") {
			t.Fatalf("doc message %d unexpected payload: %#v", i, docMsg)
		}
	}

	// Verify CoreTools registers SendWhatsappReportPdfTool when finance domain is requested on WhatsApp.
	catalog := tools.NewWorkspaceToolCatalog()
	finWaTools, err := catalog.ForContext(client.Context(), ownerTC, tools.CatalogOptions{
		Domains: []string{"finance"},
		Channel: "whatsapp",
	})
	if err != nil {
		t.Fatalf("catalog.ForContext finance/whatsapp failed: %v", err)
	}
	if !aiToolsToolNames(finWaTools)["SendWhatsappReportPdfTool"] {
		t.Fatalf("expected SendWhatsappReportPdfTool in finance WhatsApp catalog, got %v", aiToolsToolNames(finWaTools))
	}
}

func TestAiToolsAskUserInputAndCatalogAndActionTool(t *testing.T) {
	client := tests.New(t)
	fake := aitest.New(client).PreventStrayPrompts()

	owner := client.Create(factories.User)
	operator := client.Create(factories.User)
	investor := client.Create(factories.User)
	team := client.Create(factories.ProTeam)
	aiToolsAttachMember(t, client, team, owner, enums.TeamRoleOwner)
	aiToolsAttachMember(t, client, team, operator, enums.TeamRoleOperator)
	aiToolsAttachMember(t, client, team, investor, enums.TeamRoleInvestor)

	ownerTC := tools.Context{Team: team, User: owner}
	askOut := aiToolsRunRead(t, client, fake, tools.NewAskUserInputTool(ownerTC), map[string]any{
		"title": "Record expense details",
		"fields": []map[string]any{
			{
				"name":  "amount",
				"label": "Amount",
				"type":  "currency",
			},
			{
				"name":    "category",
				"label":   "Category",
				"type":    "select",
				"options": []map[string]any{{"value": "feed", "label": "Feed"}},
			},
		},
	})
	if askOut["ui_type"] != "input_form" || askOut["awaiting_user_input"] != true || askOut["currency"] != "NGN" {
		t.Fatalf("unexpected AskUserInputTool output: %#v", askOut)
	}

	catalog := tools.NewWorkspaceToolCatalog()

	// Web vs WhatsApp channel filtering
	webTools, _ := catalog.ForContext(client.Context(), tools.Context{Team: team, User: owner, Channel: "web"}, tools.CatalogOptions{Channel: "web"})
	webNames := aiToolsToolNames(webTools)
	if !webNames["AskUserInputTool"] || webNames["SendWhatsappReportPdfTool"] || webNames["DecideApprovalRequestTool"] {
		t.Fatalf("unexpected web owner tools: %v", webNames)
	}

	waTools, _ := catalog.ForContext(client.Context(), tools.Context{Team: team, User: owner, Channel: "whatsapp", RecipientWaID: "2348012345678"}, tools.CatalogOptions{Channel: "whatsapp"})
	waNames := aiToolsToolNames(waTools)
	if waNames["AskUserInputTool"] || !waNames["SendWhatsappReportPdfTool"] {
		t.Fatalf("unexpected WhatsApp owner tools: %v", waNames)
	}

	// ReadOnly filtering
	roTools, _ := catalog.ForContext(client.Context(), tools.Context{Team: team, User: owner, Channel: "web"}, tools.CatalogOptions{ReadOnly: true, Channel: "web"})
	roNames := aiToolsToolNames(roTools)
	if roNames["RecordExpenseTool"] || roNames["CreateFarmTool"] || roNames["AskUserInputTool"] || !roNames["GetFinanceSummaryTool"] {
		t.Fatalf("unexpected read-only owner tools: %v", roNames)
	}

	// Investor role gets DecideApprovalRequestTool on approvals domain, not RecordExpenseTool
	invTools, _ := catalog.ForContext(client.Context(), tools.Context{Team: team, User: investor, Channel: "web"}, tools.CatalogOptions{Domains: []string{"approvals"}, Channel: "web"})
	invNames := aiToolsToolNames(invTools)
	if !invNames["DecideApprovalRequestTool"] || !invNames["ListPendingApprovalsTool"] || invNames["RecordExpenseTool"] {
		t.Fatalf("unexpected investor approval tools: %v", invNames)
	}

	// WorkspaceActionTool: CreateFarmTool requires approval, rejects undeclared fields, creates farm on approval.
	var createFarmTool ai.Tool
	for _, tl := range webTools {
		if tl.Spec().Name == "CreateFarmTool" {
			createFarmTool = tl
		}
	}
	if createFarmTool == nil {
		t.Fatalf("expected CreateFarmTool for owner")
	}
	fake.Respond(
		aitest.Call(createFarmTool.Spec().Name, map[string]any{
			"name": "Bad Farm", "farm_type": "crop", "evil_extra": true,
		}),
		aitest.Text("rejected"),
	)
	badRes, err := ai.Agent("ai-tools-bad-arg").Tools(createFarmTool).Prompt("create").Run(client.Context())
	if err != nil {
		t.Fatalf("bad field tool call failed unexpectedly: %v", err)
	}
	if badRes.AwaitingApproval() {
		t.Fatalf("expected undeclared field to be rejected before pausing for approval")
	}
	if len(badRes.ToolResults) == 0 || !badRes.ToolResults[0].IsError {
		t.Fatalf("expected tool error for undeclared field, got %+v", badRes.ToolResults)
	}
	client.AssertDatabaseMissing("farms", db.Values{"team_id": team.ID, "name": "Bad Farm"})
	_, createdFarmOut := aiToolsRunApprovedWrite(t, client, fake, createFarmTool, map[string]any{
		"name": "Sunrise Poultry", "farm_type": "poultry",
	})
	if createdFarmOut["saved"] != true || strings.Contains(createdFarmOut["url"].(string), "/_t/") {
		t.Fatalf("unexpected CreateFarmTool result: %#v", createdFarmOut)
	}
	client.AssertDatabaseHas("farms", db.Values{"team_id": team.ID, "name": "Sunrise Poultry"})

	// Operator does not receive CreateFarmTool
	opTools, _ := catalog.For(client.Context(), team, operator, []string{"field_work"}, false)
	if aiToolsToolNames(opTools)["CreateFarmTool"] {
		t.Fatalf("operator should not receive CreateFarmTool")
	}
}

func TestAiToolsHelpersWorkspacesApprovalsAndEvidence(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk("farmwell_private"))
	owner := client.Create(factories.User)
	starterTeam := client.Create(factories.StarterTeam, func(tm *models.Team) {
		tm.Name = "Starter Farm"
	})
	proTeam := client.Create(factories.ProTeam, func(tm *models.Team) {
		tm.Name = "Alpha Pro"
	})

	aiToolsAttachMember(t, client, starterTeam, owner, enums.TeamRoleOwner)
	ownerMembership := aiToolsAttachMember(t, client, proTeam, owner, enums.TeamRoleOwner)
	aiToolsSetPlan(t, client, starterTeam, enums.WorkspacePlanStarter)
	aiToolsSetPlan(t, client, proTeam, enums.WorkspacePlanPro)

	farm := client.Create(factories.Farm.For(proTeam), func(f *models.Farm) {
		f.Name = "Alpha Farm"
	})
	cat := client.Create(factories.ExpenseCategory.For(proTeam), func(c *models.ExpenseCategory) {
		c.Name = "Fuel"
		c.Slug = "fuel"
	})
	client.Create(factories.FarmTask.For(proTeam).For(farm), func(tk *models.FarmTask) {
		tk.Title = "Check pump"
		tk.Status = "planned"
	})

	// QueryAuthorizedWorkspaces skips starterTeam and includes proTeam.
	summary, err := tools.QueryAuthorizedWorkspaces(client.Context(), owner, "overview", nil)
	if err != nil {
		t.Fatalf("QueryAuthorizedWorkspaces failed: %v", err)
	}
	foundPro := false
	for _, ws := range summary.Workspaces {
		if ws.Slug == starterTeam.Slug {
			t.Fatalf("starter team should be excluded from assistant workspaces: %+v", summary.Workspaces)
		}
		if ws.Slug == proTeam.Slug {
			foundPro = true
		}
	}
	if !foundPro || summary.TotalOpenTasks != 1 {
		t.Fatalf("unexpected workspace summary: %+v", summary)
	}
	if waText := tools.FormatWorkspacesForWhatsapp(summary); !strings.Contains(waText, "Alpha Pro") {
		t.Fatalf("unexpected whatsapp format: %s", waText)
	}
	if webText := tools.FormatWorkspacesForWeb(summary); !strings.Contains(webText, "Alpha Pro") {
		t.Fatalf("unexpected web format: %s", webText)
	}

	// PresentPendingApprovals & ResolveApprovalRecordNames strip #id and add farm/category options & currency.
	pendingArgs := jsontext.Value(fmt.Sprintf(`{"farm_id":%d,"expense_category_id":%d,"amount":"100.00"}`, farm.ID, cat.ID))
	presented, err := tools.PresentPendingApprovals(client.Context(), proTeam, owner, []ai.PendingApproval{
		{
			CallID:    "c1",
			ToolName:  "RecordExpenseTool",
			Arguments: pendingArgs,
			Message:   "Record expense",
		},
		{
			CallID:    "c2",
			ToolName:  "CorrectExpenseTool",
			Arguments: jsontext.Value(`{"expense_id":99}`),
			Message:   "Save correction to expense #99",
		},
	})
	if err != nil {
		t.Fatalf("PresentPendingApprovals failed: %v", err)
	}
	if presented[0].AmountCurrency == nil || *presented[0].AmountCurrency != "NGN" {
		t.Fatalf("expected NGN amountCurrency on RecordExpenseTool: %+v", presented[0])
	}
	if len(presented[0].FieldOptions["farm_id"]) != 1 || len(presented[0].FieldOptions["expense_category_id"]) != 1 {
		t.Fatalf("expected farm & category options: %+v", presented[0].FieldOptions)
	}
	if presented[1].Reason == nil || *presented[1].Reason != "Save correction to expense" {
		t.Fatalf("expected #99 stripped from CorrectExpenseTool reason, got %v", presented[1].Reason)
	}

	// AttachConversationEvidence attaches safe file, ignores traversal, fires hook for supported image.
	convID := string(ai.NewConversationID())
	now := time.Now().UTC()
	ownerIDStr := tools.ConversationOwnerForMembership(ownerMembership.ID).UserID
	if err := db.Table("agent_conversations").Insert(client.Context(), db.Values{
		"id": convID, "user_id": ownerIDStr, "agent": "farmwell-assistant", "title": "Evidence test",
		"created_at": now, "updated_at": now,
	}); err != nil {
		t.Fatalf("insert conversation failed: %v", err)
	}

	safePath := fmt.Sprintf("assistant-attachments/%d/%d/receipt.png", proTeam.ID, ownerMembership.ID)
	traversalPath := fmt.Sprintf("assistant-attachments/%d/%d/../other.png", proTeam.ID, ownerMembership.ID)
	pngBytes := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0, 0, 0, 0}
	if err := storage.Use("farmwell_private").Put(client.Context(), safePath, pngBytes); err != nil {
		t.Fatalf("put safe attachment failed: %v", err)
	}
	attsJSON, _ := json.Marshal([]map[string]any{
		{"type": "stored-image", "disk": "farmwell_private", "path": safePath, "name": "receipt.png"},
		{"type": "stored-image", "disk": "farmwell_private", "path": traversalPath, "name": "evil.png"},
	})
	if err := db.Table("agent_conversation_messages").Insert(client.Context(), db.Values{
		"id": string(ai.NewConversationID()), "conversation_id": convID, "user_id": ownerIDStr,
		"agent": "farmwell-assistant", "role": "user", "status": "completed",
		"content": "receipt attached", "parts": "[]", "attachments": string(attsJSON),
		"created_at": now, "updated_at": now,
	}); err != nil {
		t.Fatalf("insert message failed: %v", err)
	}

	prevHook := tools.OnEvidenceMediaAttached
	var hookedID int64
	tools.OnEvidenceMediaAttached = func(_ context.Context, mediaID int64) error {
		hookedID = mediaID
		return nil
	}
	defer func() { tools.OnEvidenceMediaAttached = prevHook }()

	expense := client.Create(factories.Expense.For(proTeam).For(farm).For(cat).For(owner, "recorded_by"))
	wantAttach := true
	count, err := tools.AttachConversationEvidence(
		client.Context(), proTeam, owner, convID,
		&expense, models.ExpenseReceiptsCollection, &wantAttach, nil, "private", nil,
	)
	if err != nil {
		t.Fatalf("AttachConversationEvidence failed: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected exactly 1 safe attachment attached, got %d", count)
	}
	if hookedID <= 0 {
		t.Fatalf("expected OnEvidenceMediaAttached hook to run with attached media ID, got %d", hookedID)
	}
}
