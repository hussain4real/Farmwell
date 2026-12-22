package feature_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
	"go.laravel.com/queuetest"

	"app/actions/farmops"
	"app/actions/finance"
	"app/actions/inventory"
	notifact "app/actions/notifications"
	"app/database/factories"
	"app/enums"
	"app/jobs"
	"app/listeners"
	"app/middleware"
	"app/models"
	"app/tests"
)

func hooksPolishSeedMember(t *testing.T, client *laraveltest.Client, team models.Team, user models.User, role string) {
	t.Helper()
	m := models.Membership{
		TeamID: team.ID,
		UserID: user.ID,
		Role:   role,
	}
	if err := model.Create(client.Context(), &m); err != nil {
		t.Fatalf("seed membership: %v", err)
	}
}

func hooksPolishInertiaPartialGet(t *testing.T, client *laraveltest.Client, path, component, partialData string) map[string]any {
	t.Helper()
	var versionPayload struct {
		Version string `json:"version"`
	}
	res := client.Get("/app-version")
	if err := json.Unmarshal([]byte(res.Body), &versionPayload); err != nil {
		t.Fatalf("decode app-version: %v", err)
	}

	pageRes := client.
		WithoutRedirects().
		WithHeader("X-Inertia", "true").
		WithHeader("X-Inertia-Version", versionPayload.Version).
		WithHeader("X-Inertia-Partial-Component", component).
		WithHeader("X-Inertia-Partial-Data", partialData).
		Get(path)
	pageRes.AssertOK()

	var page struct {
		Props map[string]any `json:"props"`
	}
	if err := json.Unmarshal([]byte(pageRes.Body), &page); err != nil {
		t.Fatalf("decode inertia payload: %v (body=%s)", err, pageRes.Body)
	}
	return page.Props
}

func TestHooksPolishOnboardingSeedsInventoryAndHealthPreset(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	listeners.WireHooks()
	if farmops.CreateStarterInventoryItemHook == nil || farmops.ApplyHealthSchedulePresetHook == nil {
		t.Fatalf("expected onboarding cross-domain hooks to be wired")
	}

	owner := client.Create(factories.User)
	team := client.Create(factories.Team)
	hooksPolishSeedMember(t, client, team, owner, "owner")

	templateKey := "poultry_broiler"
	unitName := "Broiler House A"
	farm, err := farmops.CompleteFarmOnboarding(ctx, team, owner, farmops.CompleteFarmOnboardingInput{
		TemplateKey:            &templateKey,
		FarmName:               "Hook Onboarding Farm",
		FarmType:               enums.FarmTypePoultry.String(),
		Units:                  []farmops.OnboardingUnitInput{{Name: unitName, UnitType: enums.ProductionUnitTypeHouse.String()}},
		CommodityName:          "Broiler Chicken",
		CycleName:              "Batch 1",
		PlannedStartOn:         date.Today(ctx),
		CycleStatus:            enums.ProductionCycleStatusActive.String(),
		CreateStarterInventory: true,
		CreateHealthSchedule:   true,
	})
	if err != nil {
		t.Fatalf("CompleteFarmOnboarding: %v", err)
	}

	// Starter inventory created via inventory.CreateItem writes 2-decimal current_quantity audit values.
	items, err := model.Query[models.InventoryItem]().
		WhereEq("team_id", team.ID).
		WhereEq("farm_id", farm.ID).
		Get(ctx)
	if err != nil || len(items) == 0 {
		t.Fatalf("expected starter inventory items, got %d (err=%v)", len(items), err)
	}

	invAudit, err := model.Query[models.AuditEvent]().
		WhereEq("team_id", team.ID).
		WhereEq("action", "inventory_item.created").
		First(ctx)
	if err != nil {
		t.Fatalf("expected inventory_item.created audit: %v", err)
	}
	if invAudit.NewValues == nil || invAudit.NewValues.V["current_quantity"] != "0.00" {
		t.Fatalf("expected inventory.CreateItem audit current_quantity=0.00, got %+v", invAudit.NewValues)
	}

	// Health schedule preset created via health.ApplySchedulePreset writes health_schedule.applied and deduplicates.
	cycle, err := model.Query[models.ProductionCycle]().
		WhereEq("team_id", team.ID).
		WhereEq("farm_id", farm.ID).
		First(ctx)
	if err != nil {
		t.Fatalf("load onboarded cycle: %v", err)
	}
	beforeCount, err := model.Query[models.HealthEvent]().
		WhereEq("team_id", team.ID).
		WhereEq("production_cycle_id", cycle.ID).
		Count(ctx)
	if err != nil || beforeCount == 0 {
		t.Fatalf("expected health events from preset, got %d (err=%v)", beforeCount, err)
	}
	client.AssertDatabaseHas("audit_events", db.Values{
		"team_id": team.ID,
		"action":  "health_schedule.applied",
	})

	if err := farmops.ApplyHealthSchedulePresetHook(ctx, team, cycle, owner, templateKey); err != nil {
		t.Fatalf("re-apply preset hook: %v", err)
	}
	afterCount, err := model.Query[models.HealthEvent]().
		WhereEq("team_id", team.ID).
		WhereEq("production_cycle_id", cycle.ID).
		Count(ctx)
	if err != nil || afterCount != beforeCount {
		t.Fatalf("expected health.ApplySchedulePreset dedup to keep %d events, got %d (err=%v)", beforeCount, afterCount, err)
	}

	err = farmops.ApplyHealthSchedulePresetHook(ctx, team, cycle, owner, "nonexistent_preset")
	var ve *farmops.ValidationError
	if !errors.As(err, &ve) || ve.Fields["preset"] == "" {
		t.Fatalf("expected ValidationError for unknown preset, got %v", err)
	}
}

func TestHooksPolishProductionLogDeductsInventoryViaHook(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	listeners.WireHooks()
	if farmops.RecordInventoryUsageHook == nil {
		t.Fatalf("expected RecordInventoryUsageHook to be wired")
	}

	owner := client.Create(factories.User)
	team := client.Create(factories.Team)
	hooksPolishSeedMember(t, client, team, owner, "owner")

	farm := client.Create(factories.Farm.For(team, "team"), func(f *models.Farm) {
		f.FarmType = enums.FarmTypePoultry.String()
	})
	cycle := client.Create(factories.ProductionCycle.For(team, "team").For(farm, "farm"))

	bagWeight := numeric.MustParse("25.00")
	item, err := inventory.CreateItem(ctx, &team, &owner, inventory.CreateItemInput{
		FarmID:          &farm.ID,
		Name:            "Grower Mash",
		Category:        enums.InventoryCategoryFeed,
		Unit:            "bags",
		UnitWeightKg:    &bagWeight,
		CurrentQuantity: numeric.MustParse("10.00"),
		ReorderLevel:    numeric.MustParse("2.00"),
		UnitCostMinor:   500000,
	})
	if err != nil {
		t.Fatalf("CreateItem: %v", err)
	}

	feedUsed := numeric.MustParse("50.00")
	log, err := farmops.RecordProductionLog(ctx, team, farm, &cycle, owner, farmops.RecordProductionLogInput{
		InventoryItemID: &item.ID,
		LogDate:         date.Today(ctx),
		Domain:          enums.ProductionLogDomainPoultry.String(),
		FeedUsedKg:      &feedUsed,
	})
	if err != nil {
		t.Fatalf("RecordProductionLog: %v", err)
	}

	updatedItem, err := model.Find[models.InventoryItem](ctx, item.ID)
	if err != nil {
		t.Fatalf("reload item: %v", err)
	}
	if updatedItem.CurrentQuantity.Cmp(numeric.MustParse("8.00")) != 0 {
		t.Fatalf("expected remaining quantity 8.00, got %s", updatedItem.CurrentQuantity.String())
	}

	movement, err := model.Query[models.InventoryMovement]().
		WhereEq("team_id", team.ID).
		WhereEq("production_log_id", log.ID).
		First(ctx)
	if err != nil {
		t.Fatalf("expected inventory movement: %v", err)
	}
	if movement.MovementType != enums.InventoryMovementTypeUsage.String() || movement.TotalCostMinor != 1000000 {
		t.Fatalf("unexpected movement: type=%s total_cost_minor=%d", movement.MovementType, movement.TotalCostMinor)
	}

	// Insufficient stock translates inventory.ValidationError into farmops.ValidationError.
	tooMuch := numeric.MustParse("500.00")
	_, err = farmops.RecordProductionLog(ctx, team, farm, &cycle, owner, farmops.RecordProductionLogInput{
		InventoryItemID: &item.ID,
		LogDate:         date.Today(ctx),
		Domain:          enums.ProductionLogDomainPoultry.String(),
		FeedUsedKg:      &tooMuch,
	})
	var ve *farmops.ValidationError
	if !errors.As(err, &ve) || ve.Fields["quantity"] == "" {
		t.Fatalf("expected farmops.ValidationError on quantity, got %v", err)
	}
}

func TestHooksPolishQuickEggSaleAndInventoryPurchaseExpense(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	listeners.WireHooks()
	if farmops.RecordQuickEggSaleHook == nil || inventory.RecordPurchaseExpense == nil {
		t.Fatalf("expected quick egg sale and purchase expense hooks to be wired")
	}

	owner := client.Create(factories.User)
	team := client.Create(factories.Team)
	hooksPolishSeedMember(t, client, team, owner, "owner")

	farm := client.Create(factories.Farm.For(team, "team"), func(f *models.Farm) {
		f.FarmType = enums.FarmTypePoultry.String()
	})
	cycle := client.Create(factories.ProductionCycle.For(team, "team").For(farm, "farm"))

	sale, err := farmops.RecordQuickEggSale(ctx, team, farm, cycle, owner, farmops.QuickEggSaleInput{
		SoldOn:        date.Today(ctx),
		CratesSold:    numeric.MustParse("2.50"),
		PricePerCrate: "3500.25",
		BuyerName:     "Market Buyer",
		PaymentStatus: enums.SalePaymentStatusPaid,
	})
	if err != nil {
		t.Fatalf("RecordQuickEggSale: %v", err)
	}
	if sale.NetAmountMinor != 875063 {
		t.Fatalf("expected net_amount_minor=875063, got %d", sale.NetAmountMinor)
	}
	// Delegated to harvests.RecordQuickEggSale, which records harvest.recorded and sale.recorded.
	client.AssertDatabaseHas("audit_events", db.Values{"team_id": team.ID, "action": "harvest.recorded"})
	client.AssertDatabaseHas("audit_events", db.Values{"team_id": team.ID, "action": "sale.recorded"})

	// Cross-team mismatch translates harvests.ErrNotFound to *db.NotFoundError.
	otherTeam := client.Create(factories.Team)
	_, err = farmops.RecordQuickEggSale(ctx, otherTeam, farm, cycle, owner, farmops.QuickEggSaleInput{
		SoldOn:        date.Today(ctx),
		CratesSold:    numeric.FromInt(1),
		PricePerCrate: "1000",
		BuyerName:     "Buyer",
		PaymentStatus: enums.SalePaymentStatusPaid,
	})
	var nfe *db.NotFoundError
	if !errors.As(err, &nfe) {
		t.Fatalf("expected *db.NotFoundError for cross-team quick egg sale, got %v", err)
	}

	// Inventory purchase with RecordAsExpense delegates to finance.RecordExpense.
	item, err := inventory.CreateItem(ctx, &team, &owner, inventory.CreateItemInput{
		FarmID:          &farm.ID,
		Name:            "Layer Concentrate",
		Category:        enums.InventoryCategoryFeed,
		Unit:            "bags",
		CurrentQuantity: numeric.FromInt(0),
		ReorderLevel:    numeric.FromInt(2),
		UnitCostMinor:   120000,
	})
	if err != nil {
		t.Fatalf("CreateItem: %v", err)
	}
	unitCost := int64(125000)
	movement, err := inventory.RecordMovement(ctx, &team, &item, &owner, inventory.RecordMovementInput{
		FarmID:            &farm.ID,
		ProductionCycleID: &cycle.ID,
		MovementType:      enums.InventoryMovementTypePurchase,
		Quantity:          numeric.MustParse("4.00"),
		UnitCostMinor:     &unitCost,
		RecordAsExpense:   true,
	})
	if err != nil {
		t.Fatalf("RecordMovement purchase: %v", err)
	}
	if movement.ExpenseID == nil {
		t.Fatalf("expected purchase movement to link an auto-created expense")
	}
	expense, err := model.Find[models.Expense](ctx, *movement.ExpenseID)
	if err != nil {
		t.Fatalf("load expense: %v", err)
	}
	if expense.AmountMinor != 500000 || expense.Status != enums.ExpenseStatusApproved.String() || expense.InvestorVisibilityStatus != enums.InvestorVisibilityStatusPrivate.String() {
		t.Fatalf("unexpected purchase expense: amount=%d status=%s visibility=%s", expense.AmountMinor, expense.Status, expense.InvestorVisibilityStatus)
	}
	client.AssertDatabaseHas("audit_events", db.Values{
		"team_id":    team.ID,
		"action":     "expense.recorded",
		"subject_id": expense.ID,
	})
}

func TestHooksPolishDashboardSummariesAndPlanChangeApproval(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	listeners.WireHooks()
	if farmops.DashboardFinanceSummaryHook == nil || farmops.DashboardHarvestSummaryHook == nil {
		t.Fatalf("expected dashboard summary hooks to be wired")
	}

	owner := client.Create(factories.User)
	investor := client.Create(factories.User)
	team := client.Create(factories.Team)
	hooksPolishSeedMember(t, client, team, owner, "owner")
	hooksPolishSeedMember(t, client, team, investor, "investor")

	farm := client.Create(factories.Farm.For(team, "team"), func(f *models.Farm) {
		f.FarmType = enums.FarmTypePoultry.String()
	})
	cycle := client.Create(factories.ProductionCycle.For(team, "team").For(farm, "farm"))

	if err := finance.EnsureDefaultExpenseCategories(ctx, team); err != nil {
		t.Fatalf("EnsureDefaultExpenseCategories: %v", err)
	}
	cat, err := model.Query[models.ExpenseCategory]().WhereEq("team_id", team.ID).First(ctx)
	if err != nil {
		t.Fatalf("load expense category: %v", err)
	}
	if _, err := finance.RecordExpense(ctx, team, owner, finance.RecordExpenseInput{
		FarmID:                   farm.ID,
		ProductionCycleID:        &cycle.ID,
		ExpenseCategoryID:        cat.ID,
		IncurredOn:               date.Today(ctx),
		Description:              "Generator fuel",
		AmountMinor:              250000,
		Status:                   enums.ExpenseStatusApproved.String(),
		InvestorVisibilityStatus: enums.InvestorVisibilityStatusPrivate.String(),
	}); err != nil {
		t.Fatalf("RecordExpense: %v", err)
	}
	if _, err := farmops.RecordQuickEggSale(ctx, team, farm, cycle, owner, farmops.QuickEggSaleInput{
		SoldOn:        date.Today(ctx),
		CratesSold:    numeric.FromInt(5),
		PricePerCrate: "4000",
		BuyerName:     "Cafe",
		PaymentStatus: enums.SalePaymentStatusPaid,
	}); err != nil {
		t.Fatalf("RecordQuickEggSale: %v", err)
	}

	props := hooksPolishInertiaPartialGet(t, client.ActingAs(&owner), middleware.TeamPath(team.Slug, "dashboard"), "Dashboard", "financeSummary,harvestSummary")
	finSummary, ok := props["financeSummary"].(map[string]any)
	if !ok {
		t.Fatalf("expected financeSummary map, got %T", props["financeSummary"])
	}
	if finSummary["spentMinor"] != float64(250000) || finSummary["variance"] == nil || finSummary["carryForward"] == nil {
		t.Fatalf("expected full finance.DashboardSummary payload, got %+v", finSummary)
	}

	harvSummary, ok := props["harvestSummary"].(map[string]any)
	if !ok {
		t.Fatalf("expected harvestSummary map, got %T", props["harvestSummary"])
	}
	if harvSummary["saleNetMinor"] != float64(2000000) || harvSummary["harvestRecords"] != float64(1) || harvSummary["saleRecords"] != float64(1) {
		t.Fatalf("expected full harvests.BuildDashboardSummary payload, got %+v", harvSummary)
	}

	// Plan change linked to an investor agreement uses inline investors approval calls matching PHP.
	agreement := client.Create(factories.InvestorAgreement.For(team, "team").For(farm, "farm").For(investor, "investor").For(owner, "created_by"), func(a *models.InvestorAgreement) {
		a.ProductionCycleID = &cycle.ID
		a.Currency = "NGN"
		a.Status = enums.InvestorAgreementStatusActive.String()
	})
	planChange, err := farmops.RecordProductionPlanChange(ctx, team, cycle, owner, farmops.RecordProductionPlanChangeInput{
		ChangeType:          enums.ProductionPlanChangeTypeSchedule.String(),
		Reason:              "Delayed hatch delivery",
		Impact:              "Shift harvest by 7 days",
		InvestorAgreementID: &agreement.ID,
	})
	if err != nil {
		t.Fatalf("RecordProductionPlanChange: %v", err)
	}
	client.AssertDatabaseHas("approval_requests", db.Values{
		"team_id":               team.ID,
		"investor_agreement_id": agreement.ID,
		"subject_id":            planChange.ID,
		"request_type":          enums.ApprovalRequestTypePlanChange.String(),
		"status":                enums.ApprovalRequestStatusPending.String(),
	})
}

func TestHooksPolishEnvHeadersAndMultipartGuard(t *testing.T) {
	client := tests.New(t)
	_ = queuetest.New(client)
	ctx := client.Context()

	t.Setenv("FROZEN_TEAM_ID", "42")
	t.Setenv("FROZEN_TEAM_SLUG", "frozen-slug")
	t.Setenv("FARMWELL_DAILY_SCHEDULE_ENABLED", "false")
	if got := notifact.FrozenTeamID(); got != "42" {
		t.Fatalf("expected FROZEN_TEAM_ID=42, got %q", got)
	}
	if got := notifact.FrozenTeamSlug(); got != "frozen-slug" {
		t.Fatalf("expected FROZEN_TEAM_SLUG=frozen-slug, got %q", got)
	}
	if notifact.DailyScheduleEnabled() {
		t.Fatalf("expected FARMWELL_DAILY_SCHEDULE_ENABLED=false")
	}

	owner := client.Create(factories.User)
	team := client.Create(factories.Team)
	hooksPolishSeedMember(t, client, team, owner, "owner")
	farm := client.Create(factories.Farm.For(team, "team"))
	cycle := client.Create(factories.ProductionCycle.For(team, "team").For(farm, "farm"))

	// Cycle summary PDF download includes X-Content-Type-Options: nosniff.
	pdfRes := client.ActingAs(&owner).Get(middleware.TeamPath(team.Slug, "farms/"+strconv.FormatInt(farm.ID, 10)+"/production-cycles/"+strconv.FormatInt(cycle.ID, 10)+"/summary-pdf"))
	pdfRes.AssertOK()
	if got := pdfRes.Header.Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("expected summary-pdf X-Content-Type-Options=nosniff, got %q", got)
	}

	// Activity log export download includes X-Content-Type-Options: nosniff.
	artifact, err := jobs.EnqueueReport(ctx, jobs.ReportArtifactInput{
		TeamID:        team.ID,
		GeneratedByID: owner.ID,
		FarmID:        farm.ID,
		Type:          "activity_log",
		PeriodStart:   date.Today(ctx).AddDays(-7),
		PeriodEnd:     date.Today(ctx),
		Filters: map[string]any{
			"period_start": date.Today(ctx).AddDays(-7).String(),
			"period_end":   date.Today(ctx).String(),
			"farm_id":      farm.ID,
			"currency":     "NGN",
		},
	})
	if err != nil {
		t.Fatalf("EnqueueReport: %v", err)
	}
	if err := (jobs.GenerateReport{ReportArtifactID: artifact.ID}).Handle(ctx); err != nil {
		t.Fatalf("GenerateReport.Handle: %v", err)
	}
	xlsxRes := client.ActingAs(&owner).Get(middleware.TeamPath(team.Slug, "field-diary/exports/"+strconv.FormatInt(artifact.ID, 10)))
	xlsxRes.AssertOK()
	if got := xlsxRes.Header.Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("expected activity export X-Content-Type-Options=nosniff, got %q", got)
	}

	// Non-upload farmops endpoint rejects multipart/form-data instead of calling ParseMultipartForm.
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("name", "Multipart Farm")
	_ = mw.WriteField("farm_type", enums.FarmTypePoultry.String())
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, middleware.TeamPath(team.Slug, "farms"), &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Accept", "application/json")
	client.ActingAs(&owner).WithoutRedirects().Do(req).AssertStatus(http.StatusUnprocessableEntity)
}
