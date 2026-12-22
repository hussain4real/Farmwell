package feature_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"testing"

	medialibrary "github.com/spatie/laravel-medialibrary-go"
	permission "github.com/spatie/laravel-permission-go"
	"github.com/xuri/excelize/v2"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"
	"go.laravel.com/vite"
	"go.laravel.com/webtest"

	finactions "app/actions/finance"
	"app/database/factories"
	"app/database/seeders"
	"app/enums"
	"app/jobs"
	"app/models"
	"app/tests"
)

func financeNewClient(t *testing.T, with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()
	allOpts := append([]laraveltest.Option{
		laraveltest.FakeDisk("farmwell_private"),
	}, with...)
	return tests.New(t, allOpts...)
}

func financeInertiaGet(client *laraveltest.Client, path string) *webtest.Response {
	version, _ := vite.From(client.Context()).ManifestHash()
	return client.
		WithoutRedirects().
		WithHeader("X-Inertia", "true").
		WithHeader("X-Inertia-Version", version).
		Get(path)
}

func financeAssertNoInternalPrefix(t *testing.T, res *webtest.Response) {
	t.Helper()
	if loc := res.Header.Get("Location"); strings.Contains(loc, "/_t/") {
		t.Fatalf("redirect Location leaked internal /_t/ prefix: %q", loc)
	}
	if strings.Contains(res.Body, "/_t/") {
		t.Fatalf("response body leaked internal /_t/ prefix: %s", res.Body)
	}
}

func financeSeedMember(t *testing.T, client *laraveltest.Client, team models.Team, user models.User, role string) {
	t.Helper()
	m := models.Membership{
		TeamID: team.ID,
		UserID: user.ID,
		Role:   role,
	}
	if err := model.Create(client.Context(), &m); err != nil {
		t.Fatalf("create membership: %v", err)
	}
}

func financeSeedWorkspace(t *testing.T, client *laraveltest.Client) (models.User, models.Team, models.Farm, models.ExpenseCategory) {
	t.Helper()
	owner := client.Create(factories.User)
	team := client.Find[models.Team](*owner.CurrentTeamID)
	farm := client.Create(factories.Farm, func(m *models.Farm) {
		m.TeamID = team.ID
	})
	cat := client.Create(factories.ExpenseCategory, func(m *models.ExpenseCategory) {
		m.TeamID = team.ID
	})
	return owner, team, farm, cat
}

func financeSeedAgreement(t *testing.T, client *laraveltest.Client, team models.Team, farm models.Farm, owner models.User, investor models.User, currency string) models.InvestorAgreement {
	t.Helper()
	return client.Create(factories.InvestorAgreement, func(m *models.InvestorAgreement) {
		m.TeamID = team.ID
		m.FarmID = farm.ID
		m.CreatedByID = &owner.ID
		m.InvestorID = investor.ID
		m.Currency = currency
		m.Status = "active"
		m.AmountFundedMinor = 0
	})
}

func financeJSONProps(t *testing.T, res *webtest.Response) map[string]any {
	t.Helper()
	var payload map[string]any
	if err := json.Unmarshal([]byte(res.Body), &payload); err != nil {
		t.Fatalf("decode inertia JSON: %v\nbody=%s", err, res.Body)
	}
	props, _ := payload["props"].(map[string]any)
	return props
}

func TestFinanceAuthAndPermissions(t *testing.T) {
	client := financeNewClient(t)
	owner, team, farm, cat := financeSeedWorkspace(t, client)
	budget := client.Create(factories.Budget, func(m *models.Budget) {
		m.TeamID = team.ID
		m.FarmID = farm.ID
		m.CreatedByID = &owner.ID
	})
	expense := client.Create(factories.Expense, func(m *models.Expense) {
		m.TeamID = team.ID
		m.FarmID = farm.ID
		m.ExpenseCategoryID = cat.ID
		m.RecordedByID = &owner.ID
	})
	transfer := client.Create(factories.ExternalTransfer, func(m *models.ExternalTransfer) {
		m.TeamID = team.ID
		m.FarmID = farm.ID
		m.RecordedByID = &owner.ID
	})

	// Guest redirected to login; direct /_t/ request returns 404.
	client.WithoutRedirects().Get("/" + team.Slug + "/finance").AssertRedirectToRoute("login")
	client.WithoutRedirects().Get("/_t/" + team.Slug + "/finance").AssertNotFound()

	// Member without finance permissions gets 403 everywhere.
	member := client.Create(factories.User)
	financeSeedMember(t, client, team, member, enums.TeamRoleMember.String())
	financeInertiaGet(client.ActingAs(&member), "/"+team.Slug+"/finance").AssertForbidden()
	financeInertiaGet(client.ActingAs(&member), "/"+team.Slug+"/finance/budgets").AssertForbidden()
	financeInertiaGet(client.ActingAs(&member), "/"+team.Slug+"/finance/expenses").AssertForbidden()
	financeInertiaGet(client.ActingAs(&member), "/"+team.Slug+"/finance/funding-phases").AssertForbidden()
	financeInertiaGet(client.ActingAs(&member), "/"+team.Slug+"/finance/external-transfers").AssertForbidden()

	// Operator gets 403.
	operator := client.Create(factories.User)
	financeSeedMember(t, client, team, operator, enums.TeamRoleOperator.String())
	client.ActingAs(&operator).WithoutRedirects().
		Patch("/"+team.Slug+"/finance/settings/currency", url.Values{"currency": {"USD"}}).
		AssertForbidden()

	// Investor gets 403.
	investor := client.Create(factories.User)
	financeSeedMember(t, client, team, investor, enums.TeamRoleInvestor.String())
	financeInertiaGet(client.ActingAs(&investor), "/"+team.Slug+"/finance").AssertForbidden()

	// View-only user via Spatie permission can view GET pages, denied on mutations & exports.
	if err := seeders.EnsureBaselineRolesAndPermissions(client.Context()); err != nil {
		t.Fatalf("seed permissions: %v", err)
	}
	viewer := client.Create(factories.User)
	financeSeedMember(t, client, team, viewer, enums.TeamRoleMember.String())
	teamCtx := permission.WithTeam(client.Context(), strconv.FormatInt(team.ID, 10))
	subject, err := permission.For(teamCtx, &viewer)
	if err != nil {
		t.Fatalf("permission subject: %v", err)
	}
	if err := subject.GivePermissionTo(teamCtx, permission.Name(enums.TeamPermissionViewFinance.String())); err != nil {
		t.Fatalf("grant view finance: %v", err)
	}

	viewRes := financeInertiaGet(client.ActingAs(&viewer), "/"+team.Slug+"/finance")
	viewRes.AssertOK().AssertJSONPath("component", "finance/Index")
	financeAssertNoInternalPrefix(t, viewRes)

	financeInertiaGet(client.ActingAs(&viewer), "/"+team.Slug+"/finance/budgets/"+strconv.FormatInt(budget.ID, 10)+"/exports").AssertForbidden()
	client.ActingAs(&viewer).WithoutRedirects().
		Patch("/"+team.Slug+"/finance/settings/currency", url.Values{"currency": {"USD"}}).
		AssertForbidden()
	client.ActingAs(&viewer).WithoutRedirects().
		Post("/"+team.Slug+"/finance/budgets", url.Values{"farm_id": {strconv.FormatInt(farm.ID, 10)}, "name": {"Blocked"}}).
		AssertForbidden()
	client.ActingAs(&viewer).WithoutRedirects().
		Patch("/"+team.Slug+"/finance/expenses/"+strconv.FormatInt(expense.ID, 10), url.Values{"reason": {"Denied"}, "amount": {"10.00"}}).
		AssertForbidden()
	client.ActingAs(&viewer).WithoutRedirects().
		Post("/"+team.Slug+"/finance/external-transfers/"+strconv.FormatInt(transfer.ID, 10)+"/reconciliations", url.Values{"status": {"matched"}, "reconciled_amount": {"10.00"}}).
		AssertForbidden()
}

func TestFinanceDashboardAndCurrencySetting(t *testing.T) {
	client := financeNewClient(t)
	owner, team, farm, cat := financeSeedWorkspace(t, client)

	// Invalid lowercase currency rejected.
	client.ActingAs(&owner).WithoutRedirects().
		Patch("/"+team.Slug+"/finance/settings/currency", url.Values{"currency": {"usd"}}).
		AssertInvalid("currency")

	// Update default currency to USD.
	res := client.ActingAs(&owner).WithoutRedirects().
		Patch("/"+team.Slug+"/finance/settings/currency", url.Values{"currency": {"USD"}})
	res.AssertRedirect("/" + team.Slug + "/finance")
	financeAssertNoInternalPrefix(t, res)

	// Seed one USD budget line, one USD spendable expense, one USD voided expense, and one NGN expense (excluded from USD totals).
	budget := client.Create(factories.Budget, func(m *models.Budget) {
		m.TeamID = team.ID
		m.FarmID = farm.ID
		m.Currency = "USD"
		m.CreatedByID = &owner.ID
	})
	client.Create(factories.BudgetLine, func(m *models.BudgetLine) {
		m.TeamID = team.ID
		m.FarmID = farm.ID
		m.BudgetID = budget.ID
		m.ExpenseCategoryID = &cat.ID
		m.Currency = "USD"
		m.PlannedAmountMinor = 250_000
	})
	client.Create(factories.Expense, func(m *models.Expense) {
		m.TeamID = team.ID
		m.FarmID = farm.ID
		m.ExpenseCategoryID = cat.ID
		m.Currency = "USD"
		m.Status = "approved"
		m.AmountMinor = 100_050
	})
	client.Create(factories.Expense, func(m *models.Expense) {
		m.TeamID = team.ID
		m.FarmID = farm.ID
		m.ExpenseCategoryID = cat.ID
		m.Currency = "USD"
		m.Status = "voided"
		m.AmountMinor = 999_999
	})
	client.Create(factories.Expense, func(m *models.Expense) {
		m.TeamID = team.ID
		m.FarmID = farm.ID
		m.ExpenseCategoryID = cat.ID
		m.Currency = "NGN"
		m.Status = "approved"
		m.AmountMinor = 500_000
	})

	dash := financeInertiaGet(client.ActingAs(&owner), "/"+team.Slug+"/finance")
	dash.AssertOK().AssertJSONPath("component", "finance/Index")
	financeAssertNoInternalPrefix(t, dash)

	props := financeJSONProps(t, dash)
	if props["currency"] != "USD" {
		t.Fatalf("expected currency USD, got %v", props["currency"])
	}
	summary := props["summary"].(map[string]any)
	if int64(summary["budgetedMinor"].(float64)) != 250_000 {
		t.Fatalf("expected budgetedMinor 250000, got %v", summary["budgetedMinor"])
	}
	if int64(summary["spentMinor"].(float64)) != 100_050 {
		t.Fatalf("expected spentMinor 100050 (voided and NGN excluded), got %v", summary["spentMinor"])
	}
	variance := props["variance"].(map[string]any)
	if int64(variance["varianceMinor"].(float64)) != 149_950 {
		t.Fatalf("expected varianceMinor 149950, got %v", variance["varianceMinor"])
	}

	// Default categories should have been seeded on dashboard load.
	catCount, err := model.Query[models.ExpenseCategory]().WhereEq("team_id", team.ID).Count(client.Context())
	if err != nil || catCount < len(finactions.DefaultExpenseCategories) {
		t.Fatalf("expected default categories seeded, got count=%d err=%v", catCount, err)
	}
}

func TestFinanceBudgetsLinesAndOverrunReconciliation(t *testing.T) {
	client := financeNewClient(t)
	owner, team, farm, cat := financeSeedWorkspace(t, client)
	investor := client.Create(factories.User)
	financeSeedMember(t, client, team, investor, enums.TeamRoleInvestor.String())
	agreement := financeSeedAgreement(t, client, team, farm, owner, investor, "NGN")

	otherOwner, otherTeam, otherFarm, _ := financeSeedWorkspace(t, client)
	otherBudget := client.Create(factories.Budget, func(m *models.Budget) {
		m.TeamID = otherTeam.ID
		m.FarmID = otherFarm.ID
		m.CreatedByID = &otherOwner.ID
	})

	// Invalid date range rejected.
	client.ActingAs(&owner).WithoutRedirects().Post("/"+team.Slug+"/finance/budgets", url.Values{
		"farm_id":         {strconv.FormatInt(farm.ID, 10)},
		"name":            {"Bad Budget"},
		"period_start_on": {"2026-06-10"},
		"period_end_on":   {"2026-06-01"},
	}).AssertInvalid("period_end_on")

	// Create approved budget with initial line.
	createRes := client.ActingAs(&owner).WithoutRedirects().PostJSON("/"+team.Slug+"/finance/budgets", map[string]any{
		"farm_id":         farm.ID,
		"name":            "Dry Season Budget",
		"status":          "approved",
		"period_start_on": "2026-01-01",
		"period_end_on":   "2026-12-31",
		"lines": []map[string]any{
			{
				"expense_category_id": cat.ID,
				"description":         "Feeds",
				"planned_amount":      "1000.50",
				"sort_order":          1,
			},
		},
	})
	createRes.AssertRedirect("/" + team.Slug + "/finance/budgets")
	financeAssertNoInternalPrefix(t, createRes)

	budget, err := model.Query[models.Budget]().WhereEq("team_id", team.ID).WhereEq("name", "Dry Season Budget").First(client.Context())
	if err != nil {
		t.Fatalf("find created budget: %v", err)
	}
	if budget.ApprovedByID == nil || *budget.ApprovedByID != owner.ID || budget.ApprovedAt == nil {
		t.Fatalf("expected approved metadata set, got by=%v at=%v", budget.ApprovedByID, budget.ApprovedAt)
	}

	line, err := model.Query[models.BudgetLine]().WhereEq("budget_id", budget.ID).First(client.Context())
	if err != nil {
		t.Fatalf("find created budget line: %v", err)
	}
	if line.PlannedAmountMinor != 100_050 {
		t.Fatalf("expected planned 100050, got %d", line.PlannedAmountMinor)
	}

	// Cross-team update denied with 404.
	client.ActingAs(&owner).WithoutRedirects().
		Patch("/"+team.Slug+"/finance/budgets/"+strconv.FormatInt(otherBudget.ID, 10), url.Values{"name": {"Hijack"}}).
		AssertNotFound()

	// Add an expense linked to the line under investor agreement within budget.
	client.Create(factories.Expense, func(m *models.Expense) {
		m.TeamID = team.ID
		m.FarmID = farm.ID
		m.BudgetID = &budget.ID
		m.BudgetLineID = &line.ID
		m.InvestorAgreementID = &agreement.ID
		m.ExpenseCategoryID = cat.ID
		m.AmountMinor = 80_000
		m.Status = "approved"
	})

	// Reduce planned amount below spent (800.00 -> 500.00) triggers budget_overrun approval request of 300.00 (30000).
	updLine := client.ActingAs(&owner).WithoutRedirects().Patch(
		"/"+team.Slug+"/finance/budgets/"+strconv.FormatInt(budget.ID, 10)+"/lines/"+strconv.FormatInt(line.ID, 10),
		url.Values{
			"expense_category_id": {strconv.FormatInt(cat.ID, 10)},
			"description":         {"Feeds updated"},
			"planned_amount":      {"500.00"},
		},
	)
	updLine.AssertRedirect("/" + team.Slug + "/finance/budgets")
	financeAssertNoInternalPrefix(t, updLine)

	overrunReq, err := model.Query[models.ApprovalRequest]().
		WhereEq("team_id", team.ID).
		WhereEq("request_type", enums.ApprovalRequestTypeBudgetOverrun.String()).
		First(client.Context())
	if err != nil {
		t.Fatalf("expected budget_overrun approval request: %v", err)
	}
	if overrunReq.RequestedAmountMinor != 30_000 {
		t.Fatalf("expected overrun amount 30000, got %d", overrunReq.RequestedAmountMinor)
	}

	// Render budgets page and verify no /_t/ leak.
	budgetsPage := financeInertiaGet(client.ActingAs(&owner), "/"+team.Slug+"/finance/budgets")
	budgetsPage.AssertOK().AssertJSONPath("component", "finance/Budgets")
	financeAssertNoInternalPrefix(t, budgetsPage)
}

func TestFinanceBudgetVarianceExportDispatchAndDownload(t *testing.T) {
	client := financeNewClient(t)
	owner, team, farm, cat := financeSeedWorkspace(t, client)
	budget := client.Create(factories.Budget, func(m *models.Budget) {
		m.TeamID = team.ID
		m.FarmID = farm.ID
		m.Currency = "NGN"
		m.CreatedByID = &owner.ID
		m.Name = "Harvest Budget"
	})
	client.Create(factories.BudgetLine, func(m *models.BudgetLine) {
		m.TeamID = team.ID
		m.FarmID = farm.ID
		m.BudgetID = budget.ID
		m.ExpenseCategoryID = &cat.ID
		m.Currency = "NGN"
		m.PlannedAmountMinor = 200_000
	})
	inDate, _ := date.Parse("2026-06-15")
	outDate, _ := date.Parse("2026-08-15")
	client.Create(factories.Expense, func(m *models.Expense) {
		m.TeamID = team.ID
		m.FarmID = farm.ID
		m.BudgetID = &budget.ID
		m.ExpenseCategoryID = cat.ID
		m.Currency = "NGN"
		m.Status = "approved"
		m.IncurredOn = inDate
		m.Description = "Pump repair"
		m.AmountMinor = 45_000
	})
	client.Create(factories.Expense, func(m *models.Expense) {
		m.TeamID = team.ID
		m.FarmID = farm.ID
		m.BudgetID = &budget.ID
		m.ExpenseCategoryID = cat.ID
		m.Currency = "NGN"
		m.Status = "voided"
		m.IncurredOn = inDate
		m.AmountMinor = 90_000
	})
	client.Create(factories.Expense, func(m *models.Expense) {
		m.TeamID = team.ID
		m.FarmID = farm.ID
		m.BudgetID = &budget.ID
		m.ExpenseCategoryID = cat.ID
		m.Currency = "NGN"
		m.Status = "approved"
		m.IncurredOn = outDate
		m.AmountMinor = 75_000
	})

	fakeQ := queuetest.New(client)
	exportsPath := "/" + team.Slug + "/finance/budgets/" + strconv.FormatInt(budget.ID, 10) + "/exports"

	postRes := client.ActingAs(&owner).WithoutRedirects().Post(exportsPath, url.Values{
		"period_start": {"2026-06-01"},
		"period_end":   {"2026-06-30"},
	})
	postRes.AssertRedirect(exportsPath)
	financeAssertNoInternalPrefix(t, postRes)

	fakeQ.AssertPushed(func(job queuetest.Job[jobs.GenerateReport]) bool {
		return job.Job.ReportArtifactID > 0
	})

	artifact, err := model.Query[models.ReportArtifact]().WhereEq("team_id", team.ID).WhereEq("type", "budget_variance").First(client.Context())
	if err != nil {
		t.Fatalf("expected queued report artifact: %v", err)
	}

	// Run GenerateReport job directly.
	if err := (jobs.GenerateReport{ReportArtifactID: artifact.ID}).Handle(client.Context()); err != nil {
		t.Fatalf("GenerateReport.Handle: %v", err)
	}

	dlRes := client.ActingAs(&owner).Get(exportsPath + "/" + strconv.FormatInt(artifact.ID, 10))
	dlRes.AssertOK()
	if ct := dlRes.Header.Get("Content-Type"); !strings.Contains(ct, "spreadsheetml.sheet") {
		t.Fatalf("expected xlsx Content-Type, got %q", ct)
	}
	if cc := dlRes.Header.Get("Cache-Control"); cc != "private, no-store" {
		t.Fatalf("expected private no-store Cache-Control, got %q", cc)
	}

	xl, err := excelize.OpenReader(bytes.NewReader([]byte(dlRes.Body)))
	if err != nil {
		t.Fatalf("open xlsx: %v", err)
	}
	defer xl.Close()
	rows, err := xl.GetRows("Sheet1")
	if err != nil {
		t.Fatalf("read xlsx rows: %v", err)
	}
	var foundPump bool
	for _, row := range rows {
		for _, cell := range row {
			if cell == "Pump repair" {
				foundPump = true
			}
		}
	}
	if !foundPump {
		t.Fatalf("expected Pump repair expense in XLSX rows, got %+v", rows)
	}

	// Another admin on the same team cannot download owner's export.
	otherAdmin := client.Create(factories.User)
	financeSeedMember(t, client, team, otherAdmin, enums.TeamRoleAdmin.String())
	client.ActingAs(&otherAdmin).WithoutRedirects().
		Get(exportsPath + "/" + strconv.FormatInt(artifact.ID, 10)).
		AssertNotFound()

	// Export index renders cleanly.
	idxRes := financeInertiaGet(client.ActingAs(&owner), exportsPath)
	idxRes.AssertOK().AssertJSONPath("component", "finance/BudgetExports")
	financeAssertNoInternalPrefix(t, idxRes)
}

func TestFinanceExpensesCorrectionsEvidenceAndSuggestedCategory(t *testing.T) {
	client := financeNewClient(t)
	owner, team, farm, cat := financeSeedWorkspace(t, client)
	suggestedCat := client.Create(factories.ExpenseCategory, func(m *models.ExpenseCategory) {
		m.TeamID = team.ID
		m.Name = "Feeding"
	})
	investor := client.Create(factories.User)
	financeSeedMember(t, client, team, investor, enums.TeamRoleInvestor.String())
	agreement := financeSeedAgreement(t, client, team, farm, owner, investor, "NGN")

	_, otherTeam, otherFarm, otherCat := financeSeedWorkspace(t, client)
	otherBudget := client.Create(factories.Budget, func(m *models.Budget) {
		m.TeamID = otherTeam.ID
		m.FarmID = otherFarm.ID
	})

	// Capture hooks cleanly.
	var evidenceHookIDs []int64
	var approvalHookIDs []int64
	prevEvidenceHook := finactions.OnEvidenceUploaded
	prevApprovalHook := finactions.OnApprovalRequested
	finactions.OnEvidenceUploaded = func(_ context.Context, mediaID int64) error {
		evidenceHookIDs = append(evidenceHookIDs, mediaID)
		return nil
	}
	finactions.OnApprovalRequested = func(_ context.Context, requestID int64) error {
		approvalHookIDs = append(approvalHookIDs, requestID)
		return nil
	}
	defer func() {
		finactions.OnEvidenceUploaded = prevEvidenceHook
		finactions.OnApprovalRequested = prevApprovalHook
	}()

	// Cross-team budget rejected.
	client.ActingAs(&owner).WithoutRedirects().Post("/"+team.Slug+"/finance/expenses", url.Values{
		"farm_id":             {strconv.FormatInt(farm.ID, 10)},
		"budget_id":           {strconv.FormatInt(otherBudget.ID, 10)},
		"expense_category_id": {strconv.FormatInt(cat.ID, 10)},
		"incurred_on":         {"2026-06-15"},
		"description":         {"Bad scope"},
		"amount":              {"100.00"},
	}).AssertInvalid("budget_id")

	// Record expense above default threshold (500,000.00 NGN = 50,000,000 minor) with image receipt upload.
	img := webtest.FakeImage("receipts[]", "receipt.png", 64, 64)
	storeRes := client.ActingAs(&owner).WithoutRedirects().Upload(
		"/"+team.Slug+"/finance/expenses",
		url.Values{
			"farm_id":               {strconv.FormatInt(farm.ID, 10)},
			"investor_agreement_id": {strconv.FormatInt(agreement.ID, 10)},
			"expense_category_id":   {strconv.FormatInt(cat.ID, 10)},
			"incurred_on":           {"2026-06-15"},
			"description":           {"Generator diesel"},
			"amount":                {"600000.00"},
			"receipt_caption":       {"June fuel receipt"},
		},
		img,
	)
	storeRes.AssertRedirect("/" + team.Slug + "/finance/expenses")
	financeAssertNoInternalPrefix(t, storeRes)

	expense, err := model.Query[models.Expense]().WhereEq("team_id", team.ID).WhereEq("description", "Generator diesel").First(client.Context())
	if err != nil {
		t.Fatalf("find recorded expense: %v", err)
	}
	if expense.AmountMinor != 60_000_000 {
		t.Fatalf("expected amount_minor 60000000, got %d", expense.AmountMinor)
	}
	if len(evidenceHookIDs) != 1 {
		t.Fatalf("expected OnEvidenceUploaded called once, got %v", evidenceHookIDs)
	}
	if len(approvalHookIDs) != 1 {
		t.Fatalf("expected OnApprovalRequested called once, got %v", approvalHookIDs)
	}

	mediaID := evidenceHookIDs[0]

	// Stream original image and thumbnail variant.
	evRes := client.ActingAs(&owner).Get("/" + team.Slug + "/finance/evidence/" + strconv.FormatInt(mediaID, 10))
	evRes.AssertOK()
	if evRes.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("expected nosniff header, got %q", evRes.Header.Get("X-Content-Type-Options"))
	}
	thumbRes := client.ActingAs(&owner).Get("/" + team.Slug + "/finance/evidence/" + strconv.FormatInt(mediaID, 10) + "?thumb=1")
	thumbRes.AssertOK()
	if ct := thumbRes.Header.Get("Content-Type"); ct != "image/jpeg" {
		t.Fatalf("expected image/jpeg thumb, got %q", ct)
	}

	// Reverify triggers hook again.
	client.ActingAs(&owner).WithoutRedirects().
		Post("/"+team.Slug+"/finance/evidence/"+strconv.FormatInt(mediaID, 10)+"/reverify", nil).
		AssertStatus(302)
	if len(evidenceHookIDs) != 2 {
		t.Fatalf("expected reverify hook call, got %d", len(evidenceHookIDs))
	}

	// Cross-team member cannot view Team A evidence.
	otherUser := client.Create(factories.User)
	financeSeedMember(t, client, otherTeam, otherUser, enums.TeamRoleOwner.String())
	client.ActingAs(&otherUser).WithoutRedirects().
		Get("/" + otherTeam.Slug + "/finance/evidence/" + strconv.FormatInt(mediaID, 10)).
		AssertNotFound()

	// Seed ai_verification custom property on receipt and apply suggested category.
	lib := medialibrary.From(client.Context())
	media, err := lib.Find(client.Context(), mediaID)
	if err != nil {
		t.Fatalf("find media: %v", err)
	}
	media.SetCustomProperty("ai_verification", map[string]any{
		"suggested_category_id": suggestedCat.ID,
		"category_mismatch":     true,
		"is_legible":            true,
		"is_relevant_proof":     true,
		"matches_record":        true,
		"audit_readiness_level": 3,
		"status":                "warning",
	})
	if err := lib.Save(client.Context(), &media); err != nil {
		t.Fatalf("save media props: %v", err)
	}

	// Cross-team category rejected.
	client.ActingAs(&owner).WithoutRedirects().
		Patch("/"+team.Slug+"/finance/expenses/"+strconv.FormatInt(expense.ID, 10)+"/suggested-category", url.Values{
			"expense_category_id": {strconv.FormatInt(otherCat.ID, 10)},
		}).AssertInvalid("expense_category_id")

	// Valid suggested category applied and flips verification status to verified.
	client.ActingAs(&owner).WithoutRedirects().
		Patch("/"+team.Slug+"/finance/expenses/"+strconv.FormatInt(expense.ID, 10)+"/suggested-category", url.Values{
			"expense_category_id": {strconv.FormatInt(suggestedCat.ID, 10)},
		}).AssertStatus(302)

	client.Refresh(&expense)
	if expense.ExpenseCategoryID != suggestedCat.ID {
		t.Fatalf("expected updated category %d, got %d", suggestedCat.ID, expense.ExpenseCategoryID)
	}
	media, err = lib.Find(client.Context(), mediaID)
	if err != nil {
		t.Fatalf("reload media: %v", err)
	}
	ver, _ := media.CustomProperty("ai_verification")
	verMap, _ := ver.(map[string]any)
	if verMap["category_mismatch"] != false || verMap["status"] != "verified" {
		t.Fatalf("expected verified ai_verification after category apply, got %#v", verMap)
	}

	// Correct expense updates amount & updates linked approval request.
	client.ActingAs(&owner).WithoutRedirects().
		Patch("/"+team.Slug+"/finance/expenses/"+strconv.FormatInt(expense.ID, 10), url.Values{
			"amount": {"650000.00"},
			"reason": {"Updated invoice total"},
		}).AssertStatus(302)

	client.Refresh(&expense)
	if expense.AmountMinor != 65_000_000 {
		t.Fatalf("expected corrected amount 65000000, got %d", expense.AmountMinor)
	}

	// Non-image (PDF) reverify returns 422.
	pdfFile := webtest.FakeFile("receipts[]", "invoice.pdf", 4)
	client.ActingAs(&owner).WithoutRedirects().Upload(
		"/"+team.Slug+"/finance/expenses",
		url.Values{
			"farm_id":             {strconv.FormatInt(farm.ID, 10)},
			"expense_category_id": {strconv.FormatInt(cat.ID, 10)},
			"incurred_on":         {"2026-06-16"},
			"description":         {"PDF invoice"},
			"amount":              {"50.00"},
		},
		pdfFile,
	).AssertStatus(302)
	pdfExpense, err := model.Query[models.Expense]().WhereEq("team_id", team.ID).WhereEq("description", "PDF invoice").First(client.Context())
	if err != nil {
		t.Fatalf("find pdf expense: %v", err)
	}
	pdfOwner, _ := medialibrary.OwnerOf(&pdfExpense)
	pdfMedia, err := lib.First(client.Context(), pdfOwner, models.ExpenseReceiptsCollection)
	if err != nil {
		t.Fatalf("find pdf media: %v", err)
	}
	client.ActingAs(&owner).WithoutRedirects().
		Post("/"+team.Slug+"/finance/evidence/"+strconv.FormatInt(pdfMedia.ID, 10)+"/reverify", nil).
		AssertInvalid("media")

	// Expenses search works and leaks no /_t/.
	expPage := financeInertiaGet(client.ActingAs(&owner), "/"+team.Slug+"/finance/expenses?search=Generator")
	expPage.AssertOK().AssertJSONPath("component", "finance/Expenses")
	financeAssertNoInternalPrefix(t, expPage)
}

func TestFinanceFundingPhasesLifecycle(t *testing.T) {
	client := financeNewClient(t)
	owner, team, farm, _ := financeSeedWorkspace(t, client)
	investor := client.Create(factories.User)
	financeSeedMember(t, client, team, investor, enums.TeamRoleInvestor.String())
	agreement := financeSeedAgreement(t, client, team, farm, owner, investor, "NGN")

	// Cannot create investor-linked phase directly as approved.
	client.ActingAs(&owner).WithoutRedirects().Post("/"+team.Slug+"/finance/funding-phases", url.Values{
		"farm_id":               {strconv.FormatInt(farm.ID, 10)},
		"investor_agreement_id": {strconv.FormatInt(agreement.ID, 10)},
		"name":                  {"Illegal approved phase"},
		"status":                {"approved"},
		"requested_amount":      {"1000.00"},
		"approved_amount":       {"1000.00"},
	}).AssertInvalid("status")

	// Create requested phase linked to investor agreement -> automatically triggers funding_release approval.
	res := client.ActingAs(&owner).WithoutRedirects().Post("/"+team.Slug+"/finance/funding-phases", url.Values{
		"farm_id":               {strconv.FormatInt(farm.ID, 10)},
		"investor_agreement_id": {strconv.FormatInt(agreement.ID, 10)},
		"name":                  {"Tranche 1"},
		"status":                {"requested"},
		"planned_amount":        {"20000.00"},
		"requested_amount":      {"20000.00"},
	})
	res.AssertRedirect("/" + team.Slug + "/finance/funding-phases")
	financeAssertNoInternalPrefix(t, res)

	phase, err := model.Query[models.FundingPhase]().WhereEq("team_id", team.ID).WhereEq("name", "Tranche 1").First(client.Context())
	if err != nil {
		t.Fatalf("find phase: %v", err)
	}
	approval, err := model.Query[models.ApprovalRequest]().
		WhereEq("team_id", team.ID).
		WhereEq("subject_type", model.MorphName[models.FundingPhase]()).
		WhereEq("subject_id", phase.ID).
		First(client.Context())
	if err != nil {
		t.Fatalf("expected auto-created funding approval request: %v", err)
	}

	// Update pending funding request updates requested_amount_minor & planned_amount_minor & approval request.
	client.ActingAs(&owner).WithoutRedirects().Patch("/"+team.Slug+"/finance/funding-phases/"+strconv.FormatInt(phase.ID, 10), url.Values{
		"requested_amount": {"25000.00"},
	}).AssertStatus(302)
	client.Refresh(&phase)
	client.Refresh(&approval)
	if phase.RequestedAmountMinor != 2_500_000 || phase.PlannedAmountMinor != 2_500_000 || approval.RequestedAmountMinor != 2_500_000 {
		t.Fatalf("expected updated amounts 2500000, got phase=(%d,%d) approval=%d", phase.RequestedAmountMinor, phase.PlannedAmountMinor, approval.RequestedAmountMinor)
	}

	// Duplicate submit fails.
	client.ActingAs(&owner).WithoutRedirects().
		Post("/"+team.Slug+"/finance/funding-phases/"+strconv.FormatInt(phase.ID, 10)+"/submit", nil).
		AssertInvalid("milestone_evidence")

	// Release before approval fails.
	client.ActingAs(&owner).WithoutRedirects().
		Post("/"+team.Slug+"/finance/funding-phases/"+strconv.FormatInt(phase.ID, 10)+"/release", url.Values{
			"amount":      {"25000.00"},
			"released_on": {"2026-06-20"},
		}).AssertInvalid("amount")

	// Simulate investor approval and release.
	approvedAmt := int64(2_200_000)
	if err := model.Update(client.Context(), &approval, db.Values{
		"status":                enums.ApprovalRequestStatusApproved.String(),
		"decided_by_id":         investor.ID,
		"approved_amount_minor": approvedAmt,
	}); err != nil {
		t.Fatalf("approve request: %v", err)
	}
	if err := model.Update(client.Context(), &phase, db.Values{
		"status":                enums.FundingPhaseStatusApproved.String(),
		"approved_amount_minor": approvedAmt,
	}); err != nil {
		t.Fatalf("approve phase: %v", err)
	}

	// Over-approved release fails.
	client.ActingAs(&owner).WithoutRedirects().
		Post("/"+team.Slug+"/finance/funding-phases/"+strconv.FormatInt(phase.ID, 10)+"/release", url.Values{
			"amount":      {"25000.00"},
			"released_on": {"2026-06-20"},
		}).AssertInvalid("amount")

	// Valid release updates phase status and agreement.amount_funded_minor.
	relRes := client.ActingAs(&owner).WithoutRedirects().
		Post("/"+team.Slug+"/finance/funding-phases/"+strconv.FormatInt(phase.ID, 10)+"/release", url.Values{
			"amount":      {"20000.00"},
			"released_on": {"2026-06-20"},
		})
	relRes.AssertRedirect("/" + team.Slug + "/finance/funding-phases")
	financeAssertNoInternalPrefix(t, relRes)

	client.Refresh(&phase)
	client.Refresh(&agreement)
	if phase.Status != enums.FundingPhaseStatusReleasedExternally.String() || phase.ExternallyReleasedAmountMinor != 2_000_000 {
		t.Fatalf("unexpected phase after release: status=%s released=%d", phase.Status, phase.ExternallyReleasedAmountMinor)
	}
	if agreement.AmountFundedMinor != 2_000_000 {
		t.Fatalf("expected agreement funded 2000000, got %d", agreement.AmountFundedMinor)
	}

	// Explicit submit flow for a standalone requested phase (no approval yet).
	unsubmitted := client.Create(factories.FundingPhase, func(m *models.FundingPhase) {
		m.TeamID = team.ID
		m.FarmID = farm.ID
		m.InvestorAgreementID = &agreement.ID
		m.Status = "requested"
		m.RequestedAmountMinor = 500_000
		m.ApprovedAmountMinor = 0
		m.ExternallyReleasedAmountMinor = 0
	})
	client.ActingAs(&owner).WithoutRedirects().
		Post("/"+team.Slug+"/finance/funding-phases/"+strconv.FormatInt(unsubmitted.ID, 10)+"/submit", nil).
		AssertRedirect("/" + team.Slug + "/finance/funding-phases")
	submittedExists, err := model.Query[models.ApprovalRequest]().
		WhereEq("team_id", team.ID).
		WhereEq("subject_type", model.MorphName[models.FundingPhase]()).
		WhereEq("subject_id", unsubmitted.ID).
		Exists(client.Context())
	if err != nil || !submittedExists {
		t.Fatalf("expected approval request after explicit submit, exists=%v err=%v", submittedExists, err)
	}

	fpPage := financeInertiaGet(client.ActingAs(&owner), "/"+team.Slug+"/finance/funding-phases")
	fpPage.AssertOK().AssertJSONPath("component", "finance/FundingPhases")
	financeAssertNoInternalPrefix(t, fpPage)
}

func TestFinanceExternalTransfersAndReconciliations(t *testing.T) {
	client := financeNewClient(t)
	owner, team, farm, _ := financeSeedWorkspace(t, client)
	_, otherTeam, otherFarm, _ := financeSeedWorkspace(t, client)
	otherTransfer := client.Create(factories.ExternalTransfer, func(m *models.ExternalTransfer) {
		m.TeamID = otherTeam.ID
		m.FarmID = otherFarm.ID
	})

	// Record transfer with proof file promotes status to proof_attached.
	proof := webtest.FakeImage("proof", "bank-slip.png", 32, 32)
	storeRes := client.ActingAs(&owner).WithoutRedirects().Upload(
		"/"+team.Slug+"/finance/external-transfers",
		url.Values{
			"farm_id":           {strconv.FormatInt(farm.ID, 10)},
			"direction":         {"incoming"},
			"transfer_type":     {"bank transfer"},
			"counterparty_name": {"Investor Bank"},
			"reference":         {"TXN-991"},
			"amount":            {"75000.25"},
			"transferred_on":    {"2026-06-18"},
		},
		proof,
	)
	storeRes.AssertRedirect("/" + team.Slug + "/finance/external-transfers")
	financeAssertNoInternalPrefix(t, storeRes)

	transfer, err := model.Query[models.ExternalTransfer]().WhereEq("team_id", team.ID).WhereEq("reference", "TXN-991").First(client.Context())
	if err != nil {
		t.Fatalf("find external transfer: %v", err)
	}
	if transfer.Status != enums.ExternalTransferStatusProofAttached.String() || transfer.AmountMinor != 7_500_025 {
		t.Fatalf("unexpected transfer: status=%s amount=%d", transfer.Status, transfer.AmountMinor)
	}

	// Partial reconciliation sets transfer status to pending_reconciliation.
	client.ActingAs(&owner).WithoutRedirects().
		Post("/"+team.Slug+"/finance/external-transfers/"+strconv.FormatInt(transfer.ID, 10)+"/reconciliations", url.Values{
			"status":            {"partially_matched"},
			"reconciled_amount": {"50000.00"},
			"notes":             {"First tranche cleared"},
		}).AssertRedirect("/" + team.Slug + "/finance/external-transfers")
	client.Refresh(&transfer)
	if transfer.Status != enums.ExternalTransferStatusPendingReconciliation.String() {
		t.Fatalf("expected pending_reconciliation, got %s", transfer.Status)
	}

	// Matched reconciliation sets transfer status to reconciled.
	recRes := client.ActingAs(&owner).WithoutRedirects().
		Post("/"+team.Slug+"/finance/external-transfers/"+strconv.FormatInt(transfer.ID, 10)+"/reconciliations", url.Values{
			"status":            {"matched"},
			"reconciled_amount": {"75000.25"},
		})
	recRes.AssertRedirect("/" + team.Slug + "/finance/external-transfers")
	financeAssertNoInternalPrefix(t, recRes)
	client.Refresh(&transfer)
	if transfer.Status != enums.ExternalTransferStatusReconciled.String() {
		t.Fatalf("expected reconciled, got %s", transfer.Status)
	}

	// Cross-team reconciliation returns 404.
	client.ActingAs(&owner).WithoutRedirects().
		Post("/"+team.Slug+"/finance/external-transfers/"+strconv.FormatInt(otherTransfer.ID, 10)+"/reconciliations", url.Values{
			"status":            {"matched"},
			"reconciled_amount": {"100.00"},
		}).AssertNotFound()

	trPage := financeInertiaGet(client.ActingAs(&owner), "/"+team.Slug+"/finance/external-transfers")
	trPage.AssertOK().AssertJSONPath("component", "finance/ExternalTransfers")
	financeAssertNoInternalPrefix(t, trPage)
}
