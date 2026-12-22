package feature_test

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	medialibrary "github.com/spatie/laravel-medialibrary-go"
	"github.com/xuri/excelize/v2"
	"go.laravel.com/date"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
	"go.laravel.com/queuetest"
	"go.laravel.com/webtest"

	farmopsact "app/actions/farmops"
	"app/actions/teams"
	"app/database/factories"
	"app/enums"
	"app/jobs"
	"app/middleware"
	"app/models"
	"app/tests"
)

func farmOpsItoa(v int64) string {
	return strconv.FormatInt(v, 10)
}

func farmOpsInertiaGet(client *laraveltest.Client, path string) *webtest.Response {
	var payload struct {
		Version string `json:"version"`
	}
	res := client.Get("/app-version")
	_ = json.Unmarshal([]byte(res.Body), &payload)
	return client.
		WithoutRedirects().
		WithHeader("X-Inertia", "true").
		WithHeader("X-Inertia-Version", payload.Version).
		Get(path)
}

func farmOpsSeedMember(t *testing.T, client *laraveltest.Client, team models.Team, user models.User, role string) {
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

func farmOpsSetPlan(t *testing.T, client *laraveltest.Client, team *models.Team, plan enums.WorkspacePlan, actor *models.User) {
	t.Helper()
	if err := teams.SetWorkspacePlan(client.Context(), team, plan, actor); err != nil {
		t.Fatalf("set workspace plan: %v", err)
	}
}

func farmOpsTinyPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	img.Set(0, 0, color.RGBA{R: 30, G: 130, B: 80, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func farmOpsMultipartRequest(t *testing.T, client *laraveltest.Client, method, path string, fields map[string]string, fileField, filename string, fileBytes []byte) *webtest.Response {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for k, v := range fields {
		if err := writer.WriteField(k, v); err != nil {
			t.Fatalf("write field %s: %v", k, err)
		}
	}
	if len(fileBytes) > 0 && fileField != "" {
		part, err := writer.CreateFormFile(fileField, filename)
		if err != nil {
			t.Fatalf("create form file: %v", err)
		}
		if _, err := io.Copy(part, bytes.NewReader(fileBytes)); err != nil {
			t.Fatalf("copy file bytes: %v", err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}

	req := httptest.NewRequest(method, path, &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("Accept", "application/json")
	return client.WithoutRedirects().Do(req)
}

func farmOpsAssertNoInternalPrefix(t *testing.T, res *webtest.Response) {
	t.Helper()
	loc := res.Header.Get("Location")
	if strings.Contains(loc, "/_t/") {
		t.Fatalf("Location header leaked internal /_t/ prefix: %q", loc)
	}
	if strings.Contains(res.Body, "/_t/") {
		t.Fatalf("Response body leaked internal /_t/ prefix: %s", res.Body)
	}
}

func farmOpsSeedBase(t *testing.T, client *laraveltest.Client) (models.User, models.Team, models.Farm, models.ProductionUnit, models.Commodity, models.ProductionCycle) {
	t.Helper()
	owner := client.Create(factories.User)
	team := client.Create(factories.Team)
	farmOpsSeedMember(t, client, team, owner, enums.TeamRoleOwner.String())
	farmOpsSetPlan(t, client, &team, enums.WorkspacePlanInvestor, &owner)

	farm := models.Farm{
		TeamID:   team.ID,
		Name:     "Green Valley Farm",
		FarmType: enums.FarmTypePoultry.String(),
		Status:   "active",
	}
	if err := model.Create(client.Context(), &farm); err != nil {
		t.Fatalf("create farm: %v", err)
	}
	unit := models.ProductionUnit{
		TeamID:   team.ID,
		FarmID:   farm.ID,
		Name:     "Broiler House A",
		UnitType: enums.ProductionUnitTypeHouse.String(),
		Status:   "in_use",
	}
	if err := model.Create(client.Context(), &unit); err != nil {
		t.Fatalf("create unit: %v", err)
	}
	commodity := models.Commodity{
		TeamID:   team.ID,
		Name:     "Broiler Chicken",
		FarmType: enums.FarmTypePoultry.String(),
	}
	if err := model.Create(client.Context(), &commodity); err != nil {
		t.Fatalf("create commodity: %v", err)
	}
	initStock := int64(500)
	curStock := int64(500)
	cycle := models.ProductionCycle{
		TeamID:            team.ID,
		FarmID:            farm.ID,
		Name:              "Batch 2026-Q4",
		FarmType:          enums.FarmTypePoultry.String(),
		PlannedStartOn:    date.Today(client.Context()).AddDays(-10),
		InitialStockCount: &initStock,
		CurrentStockCount: &curStock,
		Status:            enums.ProductionCycleStatusActive.String(),
		PlanVersion:       1,
	}
	if err := model.Create(client.Context(), &cycle); err != nil {
		t.Fatalf("create cycle: %v", err)
	}
	if _, err := model.Sync(client.Context(), &cycle, "production_units", []int64{unit.ID}); err != nil {
		t.Fatalf("sync units: %v", err)
	}
	return owner, team, farm, unit, commodity, cycle
}

func TestFarmOpsDashboardAndOnboardingWithPlanLimits(t *testing.T) {
	client := tests.New(t)
	owner := client.Create(factories.User)
	outsider := client.Create(factories.User)
	team := client.Create(factories.Team)
	farmOpsSeedMember(t, client, team, owner, enums.TeamRoleOwner.String())
	farmOpsSetPlan(t, client, &team, enums.WorkspacePlanStarter, &owner)

	// Direct /_t/ access must always 404.
	client.ActingAs(&owner).Get(middleware.TeamRoutePrefix + "/dashboard").AssertStatus(http.StatusNotFound)

	// Unauthenticated redirects to login.
	client.WithoutRedirects().Get(middleware.TeamPath(team.Slug, "dashboard")).AssertRedirectToRoute("login")

	// Outsider is forbidden.
	client.ActingAs(&outsider).Get(middleware.TeamPath(team.Slug, "dashboard")).AssertForbidden()

	// Dashboard & Onboarding render via Inertia without /_t/ leaks.
	dash := farmOpsInertiaGet(client.ActingAs(&owner), middleware.TeamPath(team.Slug, "dashboard"))
	dash.AssertOK().AssertJSONPath("component", "Dashboard")
	farmOpsAssertNoInternalPrefix(t, dash)

	ob := farmOpsInertiaGet(client.ActingAs(&owner), middleware.TeamPath(team.Slug, "onboarding"))
	ob.AssertOK().AssertJSONPath("component", "onboarding/Index")
	farmOpsAssertNoInternalPrefix(t, ob)

	// Starter plan rejects investor_mode=true during onboarding.
	client.ActingAs(&owner).WithoutRedirects().PostJSON(middleware.TeamPath(team.Slug, "onboarding"), map[string]any{
		"template_key":     "poultry_broiler",
		"currency":         "NGN",
		"investor_mode":    true,
		"farm_name":        "Blocked Farm",
		"farm_type":        "poultry",
		"commodity_name":   "Broiler Chicken",
		"cycle_name":       "Batch 1",
		"planned_start_on": date.Today(client.Context()).String(),
		"units":            []map[string]any{{"name": "House 1", "unit_type": "house"}},
	}).AssertStatus(http.StatusUnprocessableEntity)

	// First farm onboarding succeeds and seeds tasks, inventory, health schedule, and expense categories.
	res := client.ActingAs(&owner).WithoutRedirects().PostJSON(middleware.TeamPath(team.Slug, "onboarding"), map[string]any{
		"template_key":             "poultry_broiler",
		"currency":                 "ngn",
		"farm_name":                "Sunrise Broilers",
		"farm_type":                "poultry",
		"enterprise_subtype":       "broiler",
		"commodity_name":           "Broiler Chicken",
		"commodity_unit":           "birds",
		"cycle_name":               "Broiler Batch 1",
		"planned_start_on":         date.Today(client.Context()).String(),
		"initial_stock_count":      500,
		"create_starter_tasks":     true,
		"create_starter_inventory": true,
		"create_health_schedule":   true,
		"units":                    []map[string]any{{"name": "Broiler House 1", "unit_type": "house", "size": 120, "size_unit": "sqm"}},
	})
	res.AssertStatus(http.StatusFound)
	farmOpsAssertNoInternalPrefix(t, res)

	taskCount, _ := model.Query[models.FarmTask]().WhereEq("team_id", team.ID).Count(client.Context())
	invCount, _ := model.Query[models.InventoryItem]().WhereEq("team_id", team.ID).Count(client.Context())
	healthCount, _ := model.Query[models.HealthEvent]().WhereEq("team_id", team.ID).Count(client.Context())
	catCount, _ := model.Query[models.ExpenseCategory]().WhereEq("team_id", team.ID).Count(client.Context())
	if taskCount == 0 || invCount == 0 || healthCount == 0 || catCount < 10 {
		t.Fatalf("expected seeded rows after onboarding, got tasks=%d inv=%d health=%d cats=%d", taskCount, invCount, healthCount, catCount)
	}

	// Starter plan blocks adding a second farm.
	client.ActingAs(&owner).WithoutRedirects().PostJSON(middleware.TeamPath(team.Slug, "farms"), map[string]any{
		"name":      "Second Blocked Farm",
		"farm_type": "crop",
	}).AssertStatus(http.StatusUnprocessableEntity)

	// Upgrading to Pro Farm unlocks creating a second farm.
	farmOpsSetPlan(t, client, &team, enums.WorkspacePlanPro, &owner)
	res2 := client.ActingAs(&owner).WithoutRedirects().PostJSON(middleware.TeamPath(team.Slug, "farms"), map[string]any{
		"name":      "Second Pro Farm",
		"farm_type": "crop",
	})
	res2.AssertStatus(http.StatusFound)
	farmOpsAssertNoInternalPrefix(t, res2)
}

func TestFarmOpsUnitCyclePlanChangeAndCrossTeamIsolation(t *testing.T) {
	client := tests.New(t)
	owner, team, farm, unit, commodity, cycle := farmOpsSeedBase(t, client)

	otherOwner := client.Create(factories.User)
	otherTeam := client.Create(factories.Team)
	farmOpsSeedMember(t, client, otherTeam, otherOwner, enums.TeamRoleOwner.String())
	otherFarm := models.Farm{TeamID: otherTeam.ID, Name: "Other Team Farm", FarmType: "crop", Status: "active"}
	if err := model.Create(client.Context(), &otherFarm); err != nil {
		t.Fatalf("create other farm: %v", err)
	}

	// Cross-team farm show returns 404.
	client.ActingAs(&owner).Get(middleware.TeamPath(team.Slug, "farms/"+farmOpsItoa(otherFarm.ID))).AssertStatus(http.StatusNotFound)

	// Farms index & farm show & cycle show render via Inertia without /_t/ leaks.
	for _, p := range []string{
		"farms",
		"farms/" + farmOpsItoa(farm.ID),
		"farms/" + farmOpsItoa(farm.ID) + "/production-cycles/" + farmOpsItoa(cycle.ID),
	} {
		res := farmOpsInertiaGet(client.ActingAs(&owner), middleware.TeamPath(team.Slug, p))
		res.AssertOK()
		farmOpsAssertNoInternalPrefix(t, res)
	}

	// Update farm, unit, and cycle.
	res := client.ActingAs(&owner).WithoutRedirects().PatchJSON(middleware.TeamPath(team.Slug, "farms/"+farmOpsItoa(farm.ID)), map[string]any{
		"name":      "Green Valley Updated",
		"farm_type": "poultry",
		"status":    "active",
	})
	res.AssertStatus(http.StatusFound)
	farmOpsAssertNoInternalPrefix(t, res)

	res = client.ActingAs(&owner).WithoutRedirects().PatchJSON(middleware.TeamPath(team.Slug, "farms/"+farmOpsItoa(farm.ID)+"/production-units/"+farmOpsItoa(unit.ID)), map[string]any{
		"name":      "Broiler House A1",
		"unit_type": "house",
		"status":    "in_use",
		"size":      150,
		"size_unit": "sqm",
	})
	res.AssertStatus(http.StatusFound)

	// Create new commodity + unit + cycle.
	client.ActingAs(&owner).WithoutRedirects().PostJSON(middleware.TeamPath(team.Slug, "commodities"), map[string]any{
		"name":             "Table Eggs",
		"farm_type":        "poultry",
		"measurement_unit": "crates",
	}).AssertStatus(http.StatusFound)

	client.ActingAs(&owner).WithoutRedirects().PostJSON(middleware.TeamPath(team.Slug, "farms/"+farmOpsItoa(farm.ID)+"/production-units"), map[string]any{
		"name":      "Broiler House B",
		"unit_type": "house",
	}).AssertStatus(http.StatusFound)

	client.ActingAs(&owner).WithoutRedirects().PostJSON(middleware.TeamPath(team.Slug, "farms/"+farmOpsItoa(farm.ID)+"/production-cycles"), map[string]any{
		"name":                "Batch 2027-Q1",
		"farm_type":           "poultry",
		"planned_start_on":    date.Today(client.Context()).String(),
		"production_unit_ids": []int64{unit.ID},
		"commodities":         []map[string]any{{"id": commodity.ID, "role": "primary"}},
	}).AssertStatus(http.StatusFound)

	// Plan change linked to an active investor agreement bumps plan_version and creates approval request.
	investor := client.Create(factories.User)
	farmOpsSeedMember(t, client, team, investor, enums.TeamRoleInvestor.String())
	agreement := models.InvestorAgreement{
		TeamID:                        team.ID,
		InvestorID:                    investor.ID,
		FarmID:                        farm.ID,
		Title:                         "Q4 Poultry Funding",
		Status:                        "active",
		Currency:                      "NGN",
		AmountCommittedMinor:          10000000,
		AmountFundedMinor:             5000000,
		CapitalRecoveryRule:           "capital_first",
		InvestorProfitSharePercentage: 40,
		FarmProfitSharePercentage:     60,
	}
	if err := model.Create(client.Context(), &agreement); err != nil {
		t.Fatalf("create agreement: %v", err)
	}

	client.ActingAs(&owner).WithoutRedirects().PostJSON(
		middleware.TeamPath(team.Slug, "farms/"+farmOpsItoa(farm.ID)+"/production-cycles/"+farmOpsItoa(cycle.ID)+"/plan-changes"),
		map[string]any{
			"change_type":           "schedule",
			"reason":                "Weather delay shifted brooding",
			"impact":                "Extended harvest window by 5 days",
			"investor_agreement_id": agreement.ID,
		},
	).AssertStatus(http.StatusFound)

	refreshed, _ := model.Find[models.ProductionCycle](client.Context(), cycle.ID)
	if refreshed.PlanVersion != 2 {
		t.Fatalf("expected plan_version=2, got %d", refreshed.PlanVersion)
	}
	approvals, _ := model.Query[models.ApprovalRequest]().WhereEq("team_id", team.ID).Count(client.Context())
	if approvals != 1 {
		t.Fatalf("expected 1 investor approval request from plan change, got %d", approvals)
	}

	// Field worker cannot manage farm operations (403).
	worker := client.Create(factories.User)
	farmOpsSeedMember(t, client, team, worker, enums.TeamRoleOperator.String())
	client.ActingAs(&worker).WithoutRedirects().PostJSON(middleware.TeamPath(team.Slug, "farms"), map[string]any{
		"name":      "Unauthorized Farm",
		"farm_type": "crop",
	}).AssertForbidden()
}

func TestFarmOpsProductionLogsInventoryGradeTransferQuickEggSaleAndPDF(t *testing.T) {
	client := tests.New(t)
	owner, team, farm, unit, _, cycle := farmOpsSeedBase(t, client)
	worker := client.Create(factories.User)
	farmOpsSeedMember(t, client, team, worker, enums.TeamRoleOperator.String())

	// Seed feed inventory item (25 kg/bag, 10 bags in stock).
	bagWeight := numeric.MustParse("25.00")
	isActive := true
	feedItem := models.InventoryItem{
		TeamID:          team.ID,
		FarmID:          &farm.ID,
		Name:            "Broiler Starter Mash",
		Category:        enums.InventoryCategoryFeed.String(),
		Unit:            "bags",
		UnitWeightKg:    &bagWeight,
		CurrentQuantity: numeric.MustParse("10.00"),
		ReorderLevel:    numeric.MustParse("2.00"),
		UnitCostMinor:   1500000,
		Currency:        "NGN",
		IsActive:        &isActive,
	}
	if err := model.Create(client.Context(), &feedItem); err != nil {
		t.Fatalf("create feed item: %v", err)
	}

	// Field worker records daily production log with mortality=10 and feed_used_kg=50 (2 bags).
	logPath := middleware.TeamPath(team.Slug, "farms/"+farmOpsItoa(farm.ID)+"/production-cycles/"+farmOpsItoa(cycle.ID)+"/production-logs")
	res := client.ActingAs(&worker).WithHeader("Accept", "application/json").PostJSON(logPath, map[string]any{
		"log_date":           date.Today(client.Context()).String(),
		"domain":             "poultry",
		"production_unit_id": unit.ID,
		"inventory_item_id":  feedItem.ID,
		"mortality_count":    10,
		"feed_used_kg":       50,
		"eggs_collected":     120,
		"average_weight_g":   650,
	})
	res.AssertStatus(http.StatusCreated)
	var createdLog struct {
		ID int64 `json:"id"`
	}
	_ = json.Unmarshal([]byte(res.Body), &createdLog)

	reloadedCycle, _ := model.Find[models.ProductionCycle](client.Context(), cycle.ID)
	if reloadedCycle.CurrentStockCount == nil || *reloadedCycle.CurrentStockCount != 490 {
		t.Fatalf("expected current_stock_count=490, got %v", reloadedCycle.CurrentStockCount)
	}
	reloadedItem, _ := model.Find[models.InventoryItem](client.Context(), feedItem.ID)
	if reloadedItem.CurrentQuantity.Cmp(numeric.MustParse("8.00")) != 0 {
		t.Fatalf("expected remaining feed=8.00 bags, got %s", reloadedItem.CurrentQuantity.String())
	}

	// Owner deletes production log; stock recovers to 500.
	client.ActingAs(&owner).WithoutRedirects().Delete(logPath + "/" + farmOpsItoa(createdLog.ID)).AssertStatus(http.StatusFound)
	reloadedCycle, _ = model.Find[models.ProductionCycle](client.Context(), cycle.ID)
	if reloadedCycle.CurrentStockCount == nil || *reloadedCycle.CurrentStockCount != 500 {
		t.Fatalf("expected restored current_stock_count=500, got %v", reloadedCycle.CurrentStockCount)
	}

	// Aquaculture grade transfer on a fish farm.
	fishFarm := models.Farm{TeamID: team.ID, Name: "Delta Fish Farm", FarmType: "aquaculture", Status: "active"}
	_ = model.Create(client.Context(), &fishFarm)
	pondA := models.ProductionUnit{TeamID: team.ID, FarmID: fishFarm.ID, Name: "Pond A", UnitType: "pond", Status: "in_use"}
	pondB := models.ProductionUnit{TeamID: team.ID, FarmID: fishFarm.ID, Name: "Pond B", UnitType: "pond", Status: "available"}
	_ = model.Create(client.Context(), &pondA)
	_ = model.Create(client.Context(), &pondB)
	srcInit, srcCur := int64(1000), int64(1000)
	dstInit, dstCur := int64(200), int64(200)
	srcCycle := models.ProductionCycle{TeamID: team.ID, FarmID: fishFarm.ID, Name: "Pond A Cycle", FarmType: "aquaculture", PlannedStartOn: date.Today(client.Context()), InitialStockCount: &srcInit, CurrentStockCount: &srcCur, Status: "active", PlanVersion: 1}
	dstCycle := models.ProductionCycle{TeamID: team.ID, FarmID: fishFarm.ID, Name: "Pond B Cycle", FarmType: "aquaculture", PlannedStartOn: date.Today(client.Context()), InitialStockCount: &dstInit, CurrentStockCount: &dstCur, Status: "active", PlanVersion: 1}
	_ = model.Create(client.Context(), &srcCycle)
	_ = model.Create(client.Context(), &dstCycle)

	transferPath := middleware.TeamPath(team.Slug, "farms/"+farmOpsItoa(fishFarm.ID)+"/production-cycles/"+farmOpsItoa(srcCycle.ID)+"/grade-transfer")
	client.ActingAs(&owner).WithoutRedirects().PostJSON(transferPath, map[string]any{
		"source_unit_id":  pondA.ID,
		"target_unit_id":  pondB.ID,
		"target_cycle_id": dstCycle.ID,
		"count":           5000,
		"transfer_date":   date.Today(client.Context()).String(),
	}).AssertStatus(http.StatusUnprocessableEntity)

	client.ActingAs(&owner).WithoutRedirects().PostJSON(transferPath, map[string]any{
		"source_unit_id":  pondA.ID,
		"target_unit_id":  pondB.ID,
		"target_cycle_id": dstCycle.ID,
		"count":           300,
		"transfer_date":   date.Today(client.Context()).String(),
	}).AssertStatus(http.StatusFound)

	srcAfter, _ := model.Find[models.ProductionCycle](client.Context(), srcCycle.ID)
	dstAfter, _ := model.Find[models.ProductionCycle](client.Context(), dstCycle.ID)
	if *srcAfter.CurrentStockCount != 700 || *dstAfter.CurrentStockCount != 500 {
		t.Fatalf("expected src=700 dst=500, got src=%d dst=%d", *srcAfter.CurrentStockCount, *dstAfter.CurrentStockCount)
	}

	// Quick egg sale: field worker denied (403); owner records exact minor-unit amount.
	eggPath := middleware.TeamPath(team.Slug, "farms/"+farmOpsItoa(farm.ID)+"/production-cycles/"+farmOpsItoa(cycle.ID)+"/quick-egg-sale")
	client.ActingAs(&worker).WithoutRedirects().PostJSON(eggPath, map[string]any{
		"sold_on":         date.Today(client.Context()).String(),
		"crates_sold":     2.5,
		"price_per_crate": "3500.25",
		"buyer_name":      "Market Buyer",
		"payment_status":  "paid",
	}).AssertForbidden()

	client.ActingAs(&owner).WithoutRedirects().PostJSON(eggPath, map[string]any{
		"sold_on":         date.Today(client.Context()).String(),
		"crates_sold":     2.5,
		"price_per_crate": "3500.25",
		"buyer_name":      "Market Buyer",
		"payment_status":  "paid",
	}).AssertStatus(http.StatusFound)

	sale, err := model.Query[models.SaleRecord]().WhereEq("team_id", team.ID).First(client.Context())
	if err != nil {
		t.Fatalf("load quick egg sale: %v", err)
	}
	if sale.NetAmountMinor != 875063 {
		t.Fatalf("expected net_amount_minor=875063, got %d", sale.NetAmountMinor)
	}

	// Cycle summary PDF returns a valid PDF generated by FakeDriver.
	pdfRes := client.ActingAs(&owner).Get(middleware.TeamPath(team.Slug, "farms/"+farmOpsItoa(farm.ID)+"/production-cycles/"+farmOpsItoa(cycle.ID)+"/summary-pdf"))
	pdfRes.AssertOK()
	if ct := pdfRes.Header.Get("Content-Type"); ct != "application/pdf" {
		t.Fatalf("expected application/pdf, got %q", ct)
	}
	if !strings.HasPrefix(pdfRes.Body, "%PDF-") {
		t.Fatalf("expected PDF header bytes, got %q", pdfRes.Body[:min(16, len(pdfRes.Body))])
	}
}

func TestFarmOpsFieldDiaryExportsTasksWhatsappAndEvidenceIsolation(t *testing.T) {
	client := tests.New(t)
	queue := queuetest.New(client)
	owner, team, farm, unit, _, cycle := farmOpsSeedBase(t, client)

	worker := client.Create(factories.User)
	farmOpsSeedMember(t, client, team, worker, enums.TeamRoleOperator.String())

	otherOwner := client.Create(factories.User)
	otherTeam := client.Create(factories.Team)
	farmOpsSeedMember(t, client, otherTeam, otherOwner, enums.TeamRoleOwner.String())

	var evidenceHookIDs []int64
	var triageHookIDs []int64
	prevEvHook := farmopsact.OnEvidenceUploaded
	prevTriageHook := farmopsact.OnWhatsappIntakeCreated
	farmopsact.OnEvidenceUploaded = func(_ context.Context, mediaID int64) error {
		evidenceHookIDs = append(evidenceHookIDs, mediaID)
		return nil
	}
	farmopsact.OnWhatsappIntakeCreated = func(_ context.Context, intakeID int64) error {
		triageHookIDs = append(triageHookIDs, intakeID)
		return nil
	}
	t.Cleanup(func() {
		farmopsact.OnEvidenceUploaded = prevEvHook
		farmopsact.OnWhatsappIntakeCreated = prevTriageHook
	})

	// Field diary page loads cleanly.
	diary := farmOpsInertiaGet(client.ActingAs(&worker), middleware.TeamPath(team.Slug, "field-diary"))
	diary.AssertOK().AssertJSONPath("component", "field-diary/Index")
	farmOpsAssertNoInternalPrefix(t, diary)

	// Record farm activity with PNG evidence upload.
	pngBytes := farmOpsTinyPNG(t)
	actRes := farmOpsMultipartRequest(
		t,
		client.ActingAs(&worker),
		http.MethodPost,
		middleware.TeamPath(team.Slug, "farm-activities"),
		map[string]string{
			"farm_id":             farmOpsItoa(farm.ID),
			"production_unit_id":  farmOpsItoa(unit.ID),
			"production_cycle_id": farmOpsItoa(cycle.ID),
			"activity_date":       date.Today(client.Context()).String(),
			"activity_type":       "Feeding",
			"description":         "Morning starter mash feeding completed",
			"evidence_caption":    "Feed trays photo",
		},
		"evidence",
		"feed.png",
		pngBytes,
	)
	actRes.AssertStatus(http.StatusFound)
	farmOpsAssertNoInternalPrefix(t, actRes)

	if len(evidenceHookIDs) != 1 {
		t.Fatalf("expected OnEvidenceUploaded hook to fire once, got %v", evidenceHookIDs)
	}
	activityMediaID := evidenceHookIDs[0]

	// Activity media streams cleanly for same team (including ?thumb=1), and 404s for another team.
	evRes := client.ActingAs(&worker).Get(middleware.TeamPath(team.Slug, "evidence/"+farmOpsItoa(activityMediaID)))
	evRes.AssertOK()
	if evRes.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("expected X-Content-Type-Options: nosniff, got %q", evRes.Header.Get("X-Content-Type-Options"))
	}
	if !strings.Contains(evRes.Header.Get("Cache-Control"), "private") {
		t.Fatalf("expected private Cache-Control, got %q", evRes.Header.Get("Cache-Control"))
	}
	thumbRes := client.ActingAs(&worker).Get(middleware.TeamPath(team.Slug, "evidence/"+farmOpsItoa(activityMediaID)+"?thumb=1"))
	thumbRes.AssertOK()

	// Cross-team evidence access must return 404.
	client.ActingAs(&otherOwner).Get(middleware.TeamPath(otherTeam.Slug, "evidence/"+farmOpsItoa(activityMediaID))).AssertStatus(http.StatusNotFound)

	// Activity exports: worker is 403; owner dispatches GenerateReport and downloads XLSX.
	exportsPath := middleware.TeamPath(team.Slug, "field-diary/exports")
	client.ActingAs(&worker).Get(exportsPath).AssertForbidden()
	farmOpsInertiaGet(client.ActingAs(&owner), exportsPath).AssertOK().AssertJSONPath("component", "field-diary/Exports")

	todayStr := date.Today(client.Context()).String()
	expRes := client.ActingAs(&owner).WithoutRedirects().PostJSON(exportsPath, map[string]any{
		"farm_id":      farm.ID,
		"period_start": todayStr,
		"period_end":   todayStr,
	})
	expRes.AssertStatus(http.StatusFound)
	farmOpsAssertNoInternalPrefix(t, expRes)

	artifact, err := model.Query[models.ReportArtifact]().
		WhereEq("team_id", team.ID).
		WhereEq("type", "activity_log").
		First(client.Context())
	if err != nil {
		t.Fatalf("find queued report artifact: %v", err)
	}
	queue.AssertPushed(func(job queuetest.Job[jobs.GenerateReport]) bool {
		return job.Job.ReportArtifactID == artifact.ID
	})

	// Run job directly and verify downloadable XLSX contents.
	if err := (jobs.GenerateReport{ReportArtifactID: artifact.ID}).Handle(client.Context()); err != nil {
		t.Fatalf("run GenerateReport: %v", err)
	}
	dlRes := client.ActingAs(&owner).Get(exportsPath + "/" + farmOpsItoa(artifact.ID))
	dlRes.AssertOK()
	if !strings.Contains(dlRes.Header.Get("Content-Type"), "spreadsheetml.sheet") {
		t.Fatalf("expected XLSX content type, got %q", dlRes.Header.Get("Content-Type"))
	}
	wb, err := excelize.OpenReader(strings.NewReader(dlRes.Body))
	if err != nil {
		t.Fatalf("open exported xlsx: %v", err)
	}
	defer func() { _ = wb.Close() }()
	rows, err := wb.GetRows(wb.GetSheetName(0))
	if err != nil || len(rows) < 2 {
		t.Fatalf("expected header + data row in xlsx, got %d rows (err=%v)", len(rows), err)
	}

	// Cross-team export download returns 404.
	client.ActingAs(&otherOwner).Get(middleware.TeamPath(otherTeam.Slug, "field-diary/exports/"+farmOpsItoa(artifact.ID))).AssertStatus(http.StatusNotFound)

	// Farm tasks: create with assignment + reminder_at, verify notification + wake header + status reason rules.
	tasksPath := middleware.TeamPath(team.Slug, "farm-tasks")
	farmOpsInertiaGet(client.ActingAs(&worker), tasksPath).AssertOK().AssertJSONPath("component", "farm-tasks/Index")

	reminder := date.Now(client.Context()).UTC().Add(2 * time.Hour).Format(time.RFC3339)
	tRes := client.ActingAs(&owner).WithoutRedirects().PostJSON(tasksPath, map[string]any{
		"farm_id":        farm.ID,
		"assigned_to_id": worker.ID,
		"title":          "Disinfect footbaths",
		"due_on":         todayStr,
		"reminder_at":    reminder,
	})
	tRes.AssertStatus(http.StatusFound)
	farmOpsAssertNoInternalPrefix(t, tRes)
	if !strings.HasPrefix(tRes.Header.Get(middleware.WakeQueueHeader), "due:") {
		t.Fatalf("expected %s due:* header, got %q", middleware.WakeQueueHeader, tRes.Header.Get(middleware.WakeQueueHeader))
	}

	task, err := model.Query[models.FarmTask]().WhereEq("team_id", team.ID).First(client.Context())
	if err != nil {
		t.Fatalf("find created task: %v", err)
	}
	notifCount, _ := model.Query[models.WorkspaceNotification]().
		WhereEq("team_id", team.ID).
		WhereEq("user_id", worker.ID).
		WhereEq("kind", "task.assigned").
		Count(client.Context())
	if notifCount != 1 {
		t.Fatalf("expected 1 task.assigned notification, got %d", notifCount)
	}

	// Delayed status requires status_reason.
	client.ActingAs(&worker).WithoutRedirects().PatchJSON(tasksPath+"/"+farmOpsItoa(task.ID)+"/status", map[string]any{
		"status": "delayed",
	}).AssertStatus(http.StatusUnprocessableEntity)

	client.ActingAs(&worker).WithoutRedirects().PatchJSON(tasksPath+"/"+farmOpsItoa(task.ID)+"/status", map[string]any{
		"status":        "completed",
		"status_reason": "Completed ahead of schedule",
	}).AssertStatus(http.StatusFound)
	doneTask, _ := model.Find[models.FarmTask](client.Context(), task.ID)
	if doneTask.CompletedAt == nil || doneTask.CompletedByID == nil || *doneTask.CompletedByID != worker.ID {
		t.Fatalf("expected completed metadata set by worker, got %+v", doneTask)
	}

	// WhatsApp intakes: worker can submit intake with evidence; worker CANNOT view/convert/reject (403);
	// owner can view/convert (copies evidence) and reject.
	intakesPath := middleware.TeamPath(team.Slug, "whatsapp-intakes")
	inRes := farmOpsMultipartRequest(
		t,
		client.ActingAs(&worker),
		http.MethodPost,
		intakesPath,
		map[string]string{
			"farm_id":        farmOpsItoa(farm.ID),
			"source_message": "Applied multivitamin to Broiler House A1",
			"source_sender":  "Supervisor John",
			"source_date":    todayStr,
		},
		"evidence",
		"intake.png",
		pngBytes,
	)
	inRes.AssertStatus(http.StatusFound)
	farmOpsAssertNoInternalPrefix(t, inRes)

	if len(triageHookIDs) != 1 {
		t.Fatalf("expected OnWhatsappIntakeCreated hook once, got %v", triageHookIDs)
	}
	intake, err := model.Find[models.WhatsappIntake](client.Context(), triageHookIDs[0])
	if err != nil {
		t.Fatalf("load intake: %v", err)
	}
	intakeOwner, _ := medialibrary.OwnerOf(&intake)
	intakeMedia, _ := medialibrary.From(client.Context()).GetMedia(client.Context(), intakeOwner, models.WhatsappIntakeEvidenceCollection)
	if len(intakeMedia) != 1 {
		t.Fatalf("expected 1 intake evidence item, got %d", len(intakeMedia))
	}

	// Field worker is forbidden from viewing WhatsApp intake evidence directly.
	client.ActingAs(&worker).Get(middleware.TeamPath(team.Slug, "evidence/"+farmOpsItoa(intakeMedia[0].ID))).AssertForbidden()
	// Owner can view it.
	client.ActingAs(&owner).Get(middleware.TeamPath(team.Slug, "evidence/"+farmOpsItoa(intakeMedia[0].ID))).AssertOK()

	farmOpsInertiaGet(client.ActingAs(&owner), intakesPath).AssertOK().AssertJSONPath("component", "whatsapp-intakes/Index")
	client.ActingAs(&worker).Get(intakesPath).AssertForbidden()

	// Convert intake -> creates FarmActivity & copies media.
	client.ActingAs(&owner).WithoutRedirects().PatchJSON(intakesPath+"/"+farmOpsItoa(intake.ID)+"/convert", map[string]any{
		"farm_id":       farm.ID,
		"activity_date": todayStr,
		"activity_type": "Health",
		"description":   "Multivitamin dosing completed",
	}).AssertStatus(http.StatusFound)

	converted, _ := model.Find[models.WhatsappIntake](client.Context(), intake.ID)
	if converted.ReviewStatus != enums.WhatsappIntakeStatusConverted.String() || converted.ConvertedActivityID == nil {
		t.Fatalf("expected converted intake, got status=%s activity=%v", converted.ReviewStatus, converted.ConvertedActivityID)
	}
	convAct, _ := model.Find[models.FarmActivity](client.Context(), *converted.ConvertedActivityID)
	convOwner, _ := medialibrary.OwnerOf(&convAct)
	copiedMedia, _ := medialibrary.From(client.Context()).GetMedia(client.Context(), convOwner, models.FarmActivityEvidenceCollection)
	if len(copiedMedia) != 1 {
		t.Fatalf("expected copied evidence on converted activity, got %d", len(copiedMedia))
	}

	// Re-converting returns 403.
	client.ActingAs(&owner).WithoutRedirects().PatchJSON(intakesPath+"/"+farmOpsItoa(intake.ID)+"/convert", map[string]any{
		"farm_id":       farm.ID,
		"activity_date": todayStr,
		"activity_type": "Health",
		"description":   "Duplicate",
	}).AssertForbidden()

	// Create second intake and reject it.
	client.ActingAs(&worker).WithoutRedirects().PostJSON(intakesPath, map[string]any{
		"farm_id":        farm.ID,
		"source_message": "Unclear duplicate note",
	}).AssertStatus(http.StatusFound)
	secondID := triageHookIDs[1]
	client.ActingAs(&owner).WithoutRedirects().PatchJSON(intakesPath+"/"+farmOpsItoa(secondID)+"/reject", map[string]any{
		"rejection_reason": "Duplicate of morning log",
	}).AssertStatus(http.StatusFound)
	rejected, _ := model.Find[models.WhatsappIntake](client.Context(), secondID)
	if rejected.ReviewStatus != enums.WhatsappIntakeStatusRejected.String() {
		t.Fatalf("expected rejected status, got %s", rejected.ReviewStatus)
	}
}
