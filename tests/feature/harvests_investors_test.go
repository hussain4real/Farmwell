package feature_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	medialibrary "github.com/spatie/laravel-medialibrary-go"
	pdf "github.com/spatie/laravel-pdf-go"
	"github.com/xuri/excelize/v2"
	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
	"go.laravel.com/routing"
	"go.laravel.com/storage"
	"go.laravel.com/vite"
	"go.laravel.com/webtest"

	harvestact "app/actions/harvests"
	invact "app/actions/investors"
	"app/actions/media"
	teamactions "app/actions/teams"
	"app/bootstrap"
	"app/database/factories"
	"app/enums"
	"app/jobs"
	"app/models"
	"app/routes"
	"app/tests"
)

func harvestInvNewClient(t testing.TB) (*laraveltest.Client, *pdf.FakeDriver) {
	t.Helper()
	fakePDF := &pdf.FakeDriver{}
	opts := bootstrap.Options()
	for i, pkg := range opts.Packages {
		if _, ok := pkg.(*pdf.Package); ok {
			opts.Packages[i] = pdf.New(func(cfg *pdf.Config) {
				cfg.Drivers = map[string]pdf.Driver{"fake": fakePDF}
				cfg.Driver = "fake"
			})
		}
	}
	// Mount auth + harvests/investors directly so this test runs cleanly before and after routes/web.go wiring.
	opts.Routes.Web = func(route *routing.Router, cfg *config.Config) {
		routes.RegisterAuth(route, cfg)
		routes.RegisterHarvestsInvestors(route, cfg)
	}

	return laraveltest.New(t, opts,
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
		}),
		laraveltest.RefreshDatabase,
	), fakePDF
}

func harvestInvInertiaGet(client *laraveltest.Client, path string) *webtest.Response {
	version, _ := vite.From(client.Context()).ManifestHash()
	return client.
		WithoutRedirects().
		WithHeader("X-Inertia", "true").
		WithHeader("X-Inertia-Version", version).
		Get(path)
}

func harvestInvMultipartPost(t *testing.T, client *laraveltest.Client, path string, fields map[string]string, fileField, fileName string, fileBytes []byte) *webtest.Response {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for k, v := range fields {
		if err := mw.WriteField(k, v); err != nil {
			t.Fatalf("write field %s: %v", k, err)
		}
	}
	if fileField != "" && len(fileBytes) > 0 {
		fw, err := mw.CreateFormFile(fileField, fileName)
		if err != nil {
			t.Fatalf("create form file %s: %v", fileField, err)
		}
		if _, err := fw.Write(fileBytes); err != nil {
			t.Fatalf("write file bytes: %v", err)
		}
	}
	if err := mw.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}
	return client.WithoutRedirects().PostBody(path, mw.FormDataContentType(), buf.Bytes())
}

func harvestInvMakePNG(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			img.Set(x, y, color.RGBA{R: 40, G: 130, B: 80, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func harvestInvMakePDF() []byte {
	return []byte("%PDF-1.4\n1 0 obj<<>>endobj\ntrailer<<>>\n%%EOF\n")
}

func harvestInvParseDate(t *testing.T, s string) date.Date {
	t.Helper()
	d, err := date.Parse(s)
	if err != nil {
		t.Fatalf("parse date %q: %v", s, err)
	}
	return d
}

func harvestInvSeedWorkspace(t *testing.T, client *laraveltest.Client, plan enums.WorkspacePlan) (models.Team, models.User, models.User, models.User, models.Farm, models.ProductionUnit, models.ProductionCycle, models.Commodity) {
	t.Helper()
	ctx := client.Context()

	owner := client.Create(factories.User)
	team := client.Find[models.Team](*owner.CurrentTeamID)
	if err := teamactions.SetWorkspacePlan(ctx, &team, plan, &owner); err != nil {
		t.Fatalf("set workspace plan: %v", err)
	}

	operator := client.Create(factories.User)
	seedMember(t, client, team, operator, enums.TeamRoleOperator.String())

	investor := client.Create(factories.User)
	seedMember(t, client, team, investor, enums.TeamRoleInvestor.String())

	farm := models.Farm{
		TeamID:   team.ID,
		Name:     "Sunrise Poultry Farm",
		FarmType: enums.FarmTypePoultry.String(),
		Status:   "active",
	}
	if err := model.Create(ctx, &farm); err != nil {
		t.Fatalf("create farm: %v", err)
	}

	unit := models.ProductionUnit{
		TeamID:   team.ID,
		FarmID:   farm.ID,
		Name:     "Broiler Pen A",
		UnitType: enums.ProductionUnitTypePen.String(),
		Status:   "active",
	}
	if err := model.Create(ctx, &unit); err != nil {
		t.Fatalf("create unit: %v", err)
	}

	today := date.Today(ctx)
	end := today.AddDays(60)
	initStock := int64(500)
	cycle := models.ProductionCycle{
		TeamID:            team.ID,
		FarmID:            farm.ID,
		Name:              "Cycle 1",
		FarmType:          enums.FarmTypePoultry.String(),
		PlannedStartOn:    today.AddDays(-10),
		PlannedEndOn:      &end,
		InitialStockCount: &initStock,
		CurrentStockCount: &initStock,
		Status:            enums.ProductionCycleStatusActive.String(),
	}
	if err := model.Create(ctx, &cycle); err != nil {
		t.Fatalf("create cycle: %v", err)
	}

	mu := "kg"
	commodity := models.Commodity{
		TeamID:          team.ID,
		Name:            "Broilers",
		FarmType:        enums.FarmTypePoultry.String(),
		MeasurementUnit: &mu,
	}
	if err := model.Create(ctx, &commodity); err != nil {
		t.Fatalf("create commodity: %v", err)
	}

	return team, owner, operator, investor, farm, unit, cycle, commodity
}

func harvestInvAssertNoInternalPrefix(t *testing.T, res *webtest.Response) {
	t.Helper()
	if loc := res.Header.Get("Location"); strings.Contains(loc, "/_t/") {
		t.Fatalf("redirect Location leaked /_t/: %q", loc)
	}
	if idx := strings.Index(res.Body, "/_t/"); idx >= 0 {
		start := max(0, idx-80)
		end := min(len(res.Body), idx+120)
		t.Fatalf("response body leaked /_t/: %s", res.Body[start:end])
	}
}

func TestHarvestsDashboardAndRoleIsolation(t *testing.T) {
	client, _ := harvestInvNewClient(t)
	_ = tests.New
	team, owner, operator, investor, farm, _, cycle, commodity := harvestInvSeedWorkspace(t, client, enums.WorkspacePlanInvestor)
	ctx := client.Context()

	// Seed an active withdrawal hold
	completedOn := date.Today(ctx).AddDays(-1)
	withdrawalDays := int64(7)
	healthEv := models.HealthEvent{
		TeamID:            team.ID,
		FarmID:            farm.ID,
		ProductionCycleID: &cycle.ID,
		EventType:         enums.HealthEventTypeMedication.String(),
		Title:             "Antibiotic Course",
		ScheduledOn:       completedOn,
		CompletedOn:       &completedOn,
		WithdrawalDays:    &withdrawalDays,
		Status:            enums.HealthEventStatusCompleted.String(),
		Currency:          "NGN",
	}
	if err := model.Create(ctx, &healthEv); err != nil {
		t.Fatalf("create health event: %v", err)
	}

	agr, _ := seedApprovalFixture(t, client, team, farm, investor, owner)
	_, err := harvestact.RecordHarvest(ctx, team, owner, harvestact.RecordHarvestInput{
		FarmID:              farm.ID,
		ProductionCycleID:   &cycle.ID,
		CommodityID:         commodity.ID,
		InvestorAgreementID: &agr.ID,
		HarvestedOn:         date.Today(ctx),
		Stage:               enums.HarvestStageFinal,
		SequenceNumber:      1,
		Quantity:            numeric.MustParse("100.00"),
		QuantityUnit:        "kg",
		Status:              enums.HarvestRecordStatusRecorded,
	}, nil, nil)
	if err != nil {
		t.Fatalf("record harvest: %v", err)
	}

	// Direct /_t/ route must 404.
	client.ActingAs(&owner).WithoutRedirects().Get("/_t/" + team.Slug + "/harvests").AssertStatus(http.StatusNotFound)

	// Investor and operator denied harvests dashboard (no viewFarmOperations / viewFinance).
	harvestInvInertiaGet(client.ActingAs(&investor), "/"+team.Slug+"/harvests").AssertForbidden()
	harvestInvInertiaGet(client.ActingAs(&operator), "/"+team.Slug+"/harvests").AssertForbidden()

	// Owner sees financial summary & active withdrawal.
	ownerRes := harvestInvInertiaGet(client.ActingAs(&owner), "/"+team.Slug+"/harvests").
		AssertOK().
		AssertJSONPath("component", "harvests/Index").
		AssertJSONMatches(func(j *webtest.JSON) {
			j.Scope("props", func(p *webtest.JSON) {
				p.Equals("currency", "NGN")
				p.Equals("summary.harvestRecords", 1)
				p.Equals("summary.saleNetMinor", 0)
				p.Equals("activeWithdrawals.0.title", "Antibiotic Course")
				p.Equals("harvestRecords.0.investorAgreementId", agr.ID)
				p.Etc()
			})
			j.Etc()
		})
	harvestInvAssertNoInternalPrefix(t, ownerRes)

	// Member (viewFarmOperations without viewFinance) sees operational summary only (finance hidden).
	member := client.Create(factories.User)
	seedMember(t, client, team, member, enums.TeamRoleMember.String())
	memberRes := harvestInvInertiaGet(client.ActingAs(&member), "/"+team.Slug+"/harvests").
		AssertOK().
		AssertJSONPath("component", "harvests/Index").
		AssertJSONMatches(func(j *webtest.JSON) {
			j.Scope("props", func(p *webtest.JSON) {
				p.Equals("summary.harvestRecords", 1)
				p.Equals("summary.saleNetMinor", nil)
				p.Equals("harvestRecords.0.investorAgreementId", nil)
				p.Etc()
			})
			j.Etc()
		})
	harvestInvAssertNoInternalPrefix(t, memberRes)
}

func TestHarvestAndSaleRecordingDistributionAndEvidence(t *testing.T) {
	client, _ := harvestInvNewClient(t)
	team, owner, _, investor, farm, unit, cycle, commodity := harvestInvSeedWorkspace(t, client, enums.WorkspacePlanInvestor)
	ctx := client.Context()

	var hookedMediaIDs []int64
	var hookedApprovalIDs []int64
	prevMediaHook := media.OnMediaAttached
	prevApprovalHook := invact.OnApprovalRequestCreated
	media.OnMediaAttached = func(_ context.Context, mediaID int64) error {
		hookedMediaIDs = append(hookedMediaIDs, mediaID)
		return nil
	}
	invact.OnApprovalRequestCreated = func(_ context.Context, reqID int64) error {
		hookedApprovalIDs = append(hookedApprovalIDs, reqID)
		return nil
	}
	defer func() {
		media.OnMediaAttached = prevMediaHook
		invact.OnApprovalRequestCreated = prevApprovalHook
	}()

	agr := models.InvestorAgreement{
		TeamID:                        team.ID,
		InvestorID:                    investor.ID,
		FarmID:                        farm.ID,
		ProductionCycleID:             &cycle.ID,
		Title:                         "Broiler Batch A",
		Status:                        enums.InvestorAgreementStatusActive.String(),
		Currency:                      "NGN",
		AmountCommittedMinor:          100000,
		AmountFundedMinor:             100000, // 1,000.00 NGN
		CapitalRecoveryRule:           enums.CapitalRecoveryRuleCapitalFirst.String(),
		InvestorProfitSharePercentage: 40,
		FarmProfitSharePercentage:     60,
	}
	if err := model.Create(ctx, &agr); err != nil {
		t.Fatalf("create agreement: %v", err)
	}

	pngBytes := harvestInvMakePNG(t, 640, 480)
	harvestRes := harvestInvMultipartPost(t, client.ActingAs(&owner), "/"+team.Slug+"/harvests", map[string]string{
		"farm_id":               strconv.FormatInt(farm.ID, 10),
		"production_unit_id":    strconv.FormatInt(unit.ID, 10),
		"production_cycle_id":   strconv.FormatInt(cycle.ID, 10),
		"commodity_id":          strconv.FormatInt(commodity.ID, 10),
		"investor_agreement_id": strconv.FormatInt(agr.ID, 10),
		"harvested_on":          "2026-12-01",
		"stage":                 "final",
		"sequence_number":       "1",
		"quantity":              "100.00",
		"quantity_unit":         "kg",
		"labour_cost":           "50.00",
		"evidence_caption":      "Harvest weigh-in",
	}, "evidence", "weigh-in.png", pngBytes)
	harvestRes.AssertRedirect("/" + team.Slug + "/harvests")
	harvestInvAssertNoInternalPrefix(t, harvestRes)

	if len(hookedMediaIDs) != 1 {
		t.Fatalf("expected OnMediaAttached hook once, got %v", hookedMediaIDs)
	}

	harvest, err := model.Query[models.HarvestRecord]().WhereEq("team_id", team.ID).First(ctx)
	if err != nil {
		t.Fatalf("load harvest: %v", err)
	}

	// Reject mismatched gross amount, unit mismatch, and oversale.
	client.ActingAs(&owner).WithoutRedirects().Post("/"+team.Slug+"/harvests/sales", url.Values{
		"harvest_record_id": {strconv.FormatInt(harvest.ID, 10)},
		"sold_on":           {"2026-12-02"},
		"buyer_name":        {"Market A"},
		"quantity":          {"40.00"},
		"quantity_unit":     {"bags"},
		"unit_price":        {"10.00"},
		"gross_amount":      {"400.00"},
		"payment_status":    {"paid"},
	}).AssertInvalid("quantity_unit")

	client.ActingAs(&owner).WithoutRedirects().Post("/"+team.Slug+"/harvests/sales", url.Values{
		"harvest_record_id": {strconv.FormatInt(harvest.ID, 10)},
		"sold_on":           {"2026-12-02"},
		"buyer_name":        {"Market A"},
		"quantity":          {"40.00"},
		"quantity_unit":     {"kg"},
		"unit_price":        {"10.00"},
		"gross_amount":      {"999.00"},
		"payment_status":    {"paid"},
	}).AssertInvalid("gross_amount")

	client.ActingAs(&owner).WithoutRedirects().Post("/"+team.Slug+"/harvests/sales", url.Values{
		"harvest_record_id": {strconv.FormatInt(harvest.ID, 10)},
		"sold_on":           {"2026-12-02"},
		"buyer_name":        {"Market A"},
		"quantity":          {"150.00"},
		"quantity_unit":     {"kg"},
		"unit_price":        {"10.00"},
		"gross_amount":      {"1500.00"},
		"payment_status":    {"paid"},
	}).AssertInvalid("quantity")

	// First partial sale: 40 kg * 20.00 = 800.00 (80,000 minor), deduction 100.00 -> net 70,000 minor.
	// Remaining capital = 100,000 -> capitalRecovered = 70,000, unrecovered = 30,000, profit = 0.
	sale1Res := client.ActingAs(&owner).WithoutRedirects().Post("/"+team.Slug+"/harvests/sales", url.Values{
		"harvest_record_id": {strconv.FormatInt(harvest.ID, 10)},
		"sold_on":           {"2026-12-02"},
		"buyer_name":        {"Buyer One"},
		"quantity":          {"40.00"},
		"quantity_unit":     {"kg"},
		"unit_price":        {"20.00"},
		"gross_amount":      {"800.00"},
		"deduction_amount":  {"100.00"},
		"payment_status":    {"paid"},
	})
	sale1Res.AssertRedirect("/" + team.Slug + "/harvests")
	harvestInvAssertNoInternalPrefix(t, sale1Res)

	client.Refresh(&harvest)
	if harvest.Status != enums.HarvestRecordStatusPartiallySold.String() {
		t.Fatalf("expected partially_sold, got %q", harvest.Status)
	}
	if len(hookedApprovalIDs) != 1 {
		t.Fatalf("expected OnApprovalRequestCreated hook once, got %v", hookedApprovalIDs)
	}

	// Second sale completes harvest: 60 kg * 20.00 = 1,200.00 (120,000 minor), deduction 0 -> net 120,000.
	// Previous recovered = 70,000, remaining = 30,000 -> capitalRecovered = 30,000, netProfit = 90,000.
	// Investor share (40%) = 36,000, farm share (60%) = 54,000.
	sale2Res := client.ActingAs(&owner).WithoutRedirects().Post("/"+team.Slug+"/harvests/sales", url.Values{
		"harvest_record_id": {strconv.FormatInt(harvest.ID, 10)},
		"sold_on":           {"2026-12-03"},
		"buyer_name":        {"Buyer Two"},
		"quantity":          {"60.00"},
		"quantity_unit":     {"kg"},
		"unit_price":        {"20.00"},
		"gross_amount":      {"1200.00"},
		"payment_status":    {"paid"},
	})
	sale2Res.AssertRedirect("/" + team.Slug + "/harvests")

	client.Refresh(&harvest)
	if harvest.Status != enums.HarvestRecordStatusSold.String() {
		t.Fatalf("expected sold, got %q", harvest.Status)
	}

	dists, err := model.Query[models.DistributionRecord]().WhereEq("team_id", team.ID).OrderBy("id").Get(ctx)
	if err != nil || len(dists) != 2 {
		t.Fatalf("expected 2 distributions, got %d (err=%v)", len(dists), err)
	}
	if dists[0].CapitalRecoveredMinor != 70000 || dists[0].UnrecoveredCapitalMinor != 30000 || dists[0].NetProfitMinor != 0 {
		t.Fatalf("unexpected dist[0]: %+v", dists[0])
	}
	if dists[1].PreviousCapitalRecoveredMinor != 70000 || dists[1].CapitalRecoveredMinor != 30000 ||
		dists[1].UnrecoveredCapitalMinor != 0 || dists[1].NetProfitMinor != 90000 ||
		dists[1].InvestorShareMinor != 36000 || dists[1].FarmShareMinor != 54000 {
		t.Fatalf("unexpected dist[1]: %+v", dists[1])
	}

	// Quick egg sale helper creates Eggs commodity, final harvest, and sale.
	eggSale, err := harvestact.RecordQuickEggSale(ctx, team, farm, cycle, owner, harvestact.QuickEggSaleInput{
		SoldOn:        date.Today(ctx),
		CratesSold:    numeric.MustParse("5.00"),
		PricePerCrate: "3500.00",
		BuyerName:     "Egg Buyer",
		PaymentStatus: enums.SalePaymentStatusPaid,
	})
	if err != nil {
		t.Fatalf("quick egg sale: %v", err)
	}
	if eggSale.NetAmountMinor != 1750000 {
		t.Fatalf("expected egg sale net 1750000, got %d", eggSale.NetAmountMinor)
	}

	// Cross-team isolation: another team cannot sell against Team A's harvest.
	otherOwner := client.Create(factories.User)
	otherTeam := client.Find[models.Team](*otherOwner.CurrentTeamID)
	client.ActingAs(&otherOwner).WithoutRedirects().Post("/"+otherTeam.Slug+"/harvests/sales", url.Values{
		"harvest_record_id": {strconv.FormatInt(harvest.ID, 10)},
		"sold_on":           {"2026-12-03"},
		"buyer_name":        {"Cross Team"},
		"quantity":          {"1.00"},
		"quantity_unit":     {"kg"},
		"unit_price":        {"10.00"},
		"gross_amount":      {"10.00"},
		"payment_status":    {"paid"},
	}).AssertInvalid("harvest_record_id")
}

func TestGenerateReportAllExportsAndInvestorStatementPDF(t *testing.T) {
	client, fakePDF := harvestInvNewClient(t)
	client.TravelTo(time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC))
	team, owner, _, investor, farm, unit, cycle, commodity := harvestInvSeedWorkspace(t, client, enums.WorkspacePlanInvestor)
	ctx := client.Context()

	agr := models.InvestorAgreement{
		TeamID:                        team.ID,
		InvestorID:                    investor.ID,
		FarmID:                        farm.ID,
		ProductionCycleID:             &cycle.ID,
		Title:                         "Layer Fund",
		Status:                        enums.InvestorAgreementStatusActive.String(),
		Currency:                      "NGN",
		AmountCommittedMinor:          500000,
		AmountFundedMinor:             500000,
		CapitalRecoveryRule:           enums.CapitalRecoveryRuleCapitalFirst.String(),
		InvestorProfitSharePercentage: 40,
		FarmProfitSharePercentage:     60,
	}
	if err := model.Create(ctx, &agr); err != nil {
		t.Fatalf("create agreement: %v", err)
	}

	// Seed activity log row with formula-injection-like string
	act := models.FarmActivity{
		TeamID:           team.ID,
		FarmID:           farm.ID,
		ProductionUnitID: &unit.ID,
		CommodityID:      &commodity.ID,
		ActivityDate:     harvestInvParseDate(t, "2026-12-05"),
		ActivityType:     "Feeding",
		Description:      "=SUM(A1:A2)",
		Status:           enums.FarmActivityStatusCompleted.String(),
		SourceType:       "manual",
	}
	if err := model.Create(ctx, &act); err != nil {
		t.Fatalf("create activity: %v", err)
	}

	// Seed budget + line + expense for budget_variance export
	cat := models.ExpenseCategory{TeamID: team.ID, Name: "Feed", Slug: "feeding"}
	if err := model.Create(ctx, &cat); err != nil {
		t.Fatalf("create category: %v", err)
	}
	budget := models.Budget{
		TeamID:            team.ID,
		FarmID:            farm.ID,
		ProductionCycleID: &cycle.ID,
		Name:              "Q4 Budget",
		Status:            enums.BudgetStatusApproved.String(),
		Currency:          "NGN",
	}
	if err := model.Create(ctx, &budget); err != nil {
		t.Fatalf("create budget: %v", err)
	}
	line := models.BudgetLine{
		TeamID:             team.ID,
		FarmID:             farm.ID,
		ProductionCycleID:  &cycle.ID,
		BudgetID:           budget.ID,
		ExpenseCategoryID:  &cat.ID,
		Description:        "Starter feed",
		PlannedAmountMinor: 200000,
		Currency:           "NGN",
	}
	if err := model.Create(ctx, &line); err != nil {
		t.Fatalf("create budget line: %v", err)
	}
	exp := models.Expense{
		TeamID:                   team.ID,
		FarmID:                   farm.ID,
		ProductionCycleID:        &cycle.ID,
		BudgetID:                 &budget.ID,
		BudgetLineID:             &line.ID,
		InvestorAgreementID:      &agr.ID,
		ExpenseCategoryID:        cat.ID,
		FarmActivityID:           &act.ID,
		IncurredOn:               harvestInvParseDate(t, "2026-12-06"),
		Description:              "Feed purchase",
		AmountMinor:              80000,
		Currency:                 "NGN",
		Status:                   enums.ExpenseStatusApproved.String(),
		InvestorVisibilityStatus: enums.InvestorVisibilityStatusApproved.String(),
	}
	if err := model.Create(ctx, &exp); err != nil {
		t.Fatalf("create expense: %v", err)
	}

	// Seed harvest + sale + distribution
	harvest, err := harvestact.RecordHarvest(ctx, team, owner, harvestact.RecordHarvestInput{
		FarmID:              farm.ID,
		ProductionUnitID:    &unit.ID,
		ProductionCycleID:   &cycle.ID,
		CommodityID:         commodity.ID,
		InvestorAgreementID: &agr.ID,
		HarvestedOn:         harvestInvParseDate(t, "2026-12-07"),
		Stage:               enums.HarvestStageFinal,
		SequenceNumber:      1,
		Quantity:            numeric.MustParse("50.00"),
		QuantityUnit:        "kg",
		LabourCostMinor:     5000,
		Status:              enums.HarvestRecordStatusRecorded,
	}, nil, nil)
	if err != nil {
		t.Fatalf("record harvest: %v", err)
	}
	if _, err := harvestact.RecordSale(ctx, team, owner, harvestact.RecordSaleInput{
		HarvestRecordID:     harvest.ID,
		InvestorAgreementID: &agr.ID,
		SoldOn:              harvestInvParseDate(t, "2026-12-08"),
		BuyerName:           "Lagos Wholesale",
		Quantity:            numeric.MustParse("20.00"),
		QuantityUnit:        "kg",
		UnitPriceMinor:      1000,
		GrossAmountMinor:    20000,
		NetAmountMinor:      20000,
		PaymentStatus:       enums.SalePaymentStatusPaid,
	}, nil, nil); err != nil {
		t.Fatalf("record sale: %v", err)
	}

	start := harvestInvParseDate(t, "2026-12-01")
	end := harvestInvParseDate(t, "2026-12-31")

	// 1. activity_log via GenerateReport
	actReport, err := jobs.EnqueueReport(ctx, jobs.ReportArtifactInput{
		TeamID:        team.ID,
		GeneratedByID: owner.ID,
		FarmID:        farm.ID,
		Type:          "activity_log",
		PeriodStart:   start,
		PeriodEnd:     end,
		Filters:       map[string]any{"period_start": "2026-12-01", "period_end": "2026-12-31", "farm_id": farm.ID, "currency": "NGN"},
	})
	if err != nil {
		t.Fatalf("enqueue activity_log: %v", err)
	}
	client.Refresh(&actReport)
	if actReport.Status != jobs.ReportStatusReady {
		t.Fatalf("expected activity_log ready, got %q (%v)", actReport.Status, actReport.FailureMessage)
	}
	actRows := harvestInvReadXLSX(t, ctx, actReport)
	if len(actRows) != 2 || actRows[1][5] != "=SUM(A1:A2)" {
		t.Fatalf("unexpected activity_log rows: %v", actRows)
	}

	// 2. budget_variance via GenerateReport
	bvReport, err := jobs.EnqueueReport(ctx, jobs.ReportArtifactInput{
		TeamID:            team.ID,
		GeneratedByID:     owner.ID,
		FarmID:            farm.ID,
		ProductionCycleID: &cycle.ID,
		Type:              "budget_variance",
		PeriodStart:       start,
		PeriodEnd:         end,
		Filters:           map[string]any{"budget_id": budget.ID, "currency": "NGN"},
	})
	if err != nil {
		t.Fatalf("enqueue budget_variance: %v", err)
	}
	client.Refresh(&bvReport)
	if bvReport.Status != jobs.ReportStatusReady {
		t.Fatalf("expected budget_variance ready, got %q (%v)", bvReport.Status, bvReport.FailureMessage)
	}
	bvRows := harvestInvReadXLSX(t, ctx, bvReport)
	if bvRows[0][1] != "Q4 Budget" || bvRows[5][0] != "Feed" {
		t.Fatalf("unexpected budget_variance rows: %v", bvRows)
	}

	// 3. harvest_log via HTTP
	res := client.ActingAs(&owner).WithoutRedirects().Post("/"+team.Slug+"/harvests/exports", url.Values{
		"period_start": {"2026-12-01"},
		"period_end":   {"2026-12-31"},
		"farm_id":      {strconv.FormatInt(farm.ID, 10)},
	})
	res.AssertRedirect("/" + team.Slug + "/harvests/exports")
	harvestInvAssertNoInternalPrefix(t, res)

	hReport, err := model.Query[models.ReportArtifact]().WhereEq("type", "harvest_log").First(ctx)
	if err != nil || hReport.Status != jobs.ReportStatusReady {
		t.Fatalf("expected ready harvest_log: %+v err=%v", hReport, err)
	}
	dlH := client.ActingAs(&owner).WithoutRedirects().Get("/" + team.Slug + "/harvests/exports/" + strconv.FormatInt(hReport.ID, 10))
	dlH.AssertOK()
	if ct := dlH.Header.Get("Content-Type"); !strings.Contains(ct, "spreadsheetml.sheet") {
		t.Fatalf("unexpected xlsx content-type: %q", ct)
	}
	hRows := harvestInvReadXLSXBytes(t, []byte(dlH.Body))
	if len(hRows) != 2 || hRows[1][10] != "20" || hRows[1][11] != "30" {
		t.Fatalf("unexpected harvest_log rows: %v", hRows)
	}

	// Verify pagination URL on exports index has zero /_t/ leak.
	harvestInvAssertNoInternalPrefix(t, harvestInvInertiaGet(client.ActingAs(&owner), "/"+team.Slug+"/harvests/exports").AssertOK())

	// 4. sales_log via HTTP
	client.ActingAs(&owner).WithoutRedirects().Post("/"+team.Slug+"/harvests/sales/exports", url.Values{
		"period_start": {"2026-12-01"},
		"period_end":   {"2026-12-31"},
		"farm_id":      {strconv.FormatInt(farm.ID, 10)},
	}).AssertRedirect("/" + team.Slug + "/harvests/sales/exports")
	sReport, err := model.Query[models.ReportArtifact]().WhereEq("type", "sales_log").First(ctx)
	if err != nil || sReport.Status != jobs.ReportStatusReady {
		t.Fatalf("expected ready sales_log: %+v err=%v", sReport, err)
	}
	dlS := client.ActingAs(&owner).WithoutRedirects().Get("/" + team.Slug + "/harvests/sales/exports/" + strconv.FormatInt(sReport.ID, 10)).AssertOK()
	sRows := harvestInvReadXLSXBytes(t, []byte(dlS.Body))
	if sRows[0][0] != "Sales register" || sRows[2][6] != "Lagos Wholesale" {
		t.Fatalf("unexpected sales_log rows: %v", sRows)
	}

	// 5. distribution_log via HTTP
	client.ActingAs(&owner).WithoutRedirects().Post("/"+team.Slug+"/harvests/distributions/exports", url.Values{
		"period_start": {"2026-12-01"},
		"period_end":   {"2026-12-31"},
		"farm_id":      {strconv.FormatInt(farm.ID, 10)},
	}).AssertRedirect("/" + team.Slug + "/harvests/distributions/exports")
	dReport, err := model.Query[models.ReportArtifact]().WhereEq("type", "distribution_log").First(ctx)
	if err != nil || dReport.Status != jobs.ReportStatusReady {
		t.Fatalf("expected ready distribution_log: %+v err=%v", dReport, err)
	}
	dlD := client.ActingAs(&owner).WithoutRedirects().Get("/" + team.Slug + "/harvests/distributions/exports/" + strconv.FormatInt(dReport.ID, 10)).AssertOK()
	dRows := harvestInvReadXLSXBytes(t, []byte(dlD.Body))
	if dRows[0][0] != "Distribution register" || dRows[2][5] != "Layer Fund" {
		t.Fatalf("unexpected distribution_log rows: %v", dRows)
	}

	// 6. investor_statement PDF via HTTP using pdf.FakeDriver
	stmtPath := "/" + team.Slug + "/investor-portal/" + strconv.FormatInt(agr.ID, 10) + "/statements"
	stmtRes := client.ActingAs(&investor).WithoutRedirects().Post(stmtPath, url.Values{
		"period_start": {"2026-12-01"},
		"period_end":   {"2026-12-31"},
	})
	stmtRes.AssertRedirect(stmtPath)
	harvestInvAssertNoInternalPrefix(t, stmtRes)

	stmtReport, err := model.Query[models.ReportArtifact]().WhereEq("type", "investor_statement").First(ctx)
	if err != nil || stmtReport.Status != jobs.ReportStatusReady {
		t.Fatalf("expected ready investor_statement: %+v err=%v", stmtReport, err)
	}
	if len(fakePDF.Requests()) == 0 {
		t.Fatalf("expected FakeDriver PDF render call")
	}
	dlPDF := client.ActingAs(&investor).WithoutRedirects().Get(stmtPath + "/" + strconv.FormatInt(stmtReport.ID, 10)).AssertOK()
	if dlPDF.Header.Get("Content-Type") != "application/pdf" {
		t.Fatalf("expected application/pdf, got %q", dlPDF.Header.Get("Content-Type"))
	}
	if dlPDF.Header.Get("Cache-Control") != "private, no-store" {
		t.Fatalf("expected private no-store cache-control, got %q", dlPDF.Header.Get("Cache-Control"))
	}
	if exists, _ := storage.From(ctx).Disk(media.PrivateDisk).Exists(ctx, jobs.ReportStoragePath(stmtReport)); !exists {
		t.Fatalf("expected investor statement persisted on farmwell_private at %s", jobs.ReportStoragePath(stmtReport))
	}

	// Verify unauthorized report fails cleanly with failure_message.
	unauthReport, err := jobs.EnqueueReport(ctx, jobs.ReportArtifactInput{
		TeamID:        team.ID,
		GeneratedByID: investor.ID,
		FarmID:        farm.ID,
		Type:          "sales_log",
		PeriodStart:   start,
		PeriodEnd:     end,
		Filters:       map[string]any{"period_start": "2026-12-01", "period_end": "2026-12-31", "farm_id": farm.ID},
	})
	if err != nil {
		t.Fatalf("enqueue unauthorized report: %v", err)
	}
	client.Refresh(&unauthReport)
	if unauthReport.Status != jobs.ReportStatusFailed || unauthReport.FailureMessage == nil {
		t.Fatalf("expected failed unauthorized report, got %+v", unauthReport)
	}
}

func harvestInvReadXLSX(t *testing.T, ctx context.Context, report models.ReportArtifact) [][]string {
	t.Helper()
	diskBytes, err := storage.From(ctx).Disk(media.PrivateDisk).Get(ctx, jobs.ReportStoragePath(report))
	if err != nil || len(diskBytes) == 0 {
		t.Fatalf("expected report persisted on farmwell_private: err=%v len=%d", err, len(diskBytes))
	}
	dbBytes, err := base64.StdEncoding.DecodeString(report.Document)
	if err != nil || !bytes.Equal(diskBytes, dbBytes) {
		t.Fatalf("expected base64 document to match farmwell_private bytes")
	}
	return harvestInvReadXLSXBytes(t, diskBytes)
}

func harvestInvReadXLSXBytes(t *testing.T, raw []byte) [][]string {
	t.Helper()
	f, err := excelize.OpenReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("open xlsx: %v", err)
	}
	defer func() { _ = f.Close() }()
	rows, err := f.GetRows("Sheet1")
	if err != nil {
		t.Fatalf("get rows: %v", err)
	}
	return rows
}

func TestInvestorAgreementsDocumentsAndPlanGate(t *testing.T) {
	client, _ := harvestInvNewClient(t)
	starterTeam, owner, _, investor, farm, _, cycle, _ := harvestInvSeedWorkspace(t, client, enums.WorkspacePlanStarter)
	ctx := client.Context()

	// Starter plan denied agreement creation.
	client.ActingAs(&owner).WithoutRedirects().Post("/"+starterTeam.Slug+"/investors/agreements", url.Values{
		"investor_id":                      {strconv.FormatInt(investor.ID, 10)},
		"farm_id":                          {strconv.FormatInt(farm.ID, 10)},
		"title":                            {"Blocked"},
		"amount_committed":                 {"1000.00"},
		"investor_profit_share_percentage": {"40"},
		"farm_profit_share_percentage":     {"60"},
	}).AssertForbidden()

	// Upgrade to Investor plan.
	if err := teamactions.SetWorkspacePlan(ctx, &starterTeam, enums.WorkspacePlanInvestor, &owner); err != nil {
		t.Fatalf("upgrade plan: %v", err)
	}

	// Profit share sum != 100 rejected.
	client.ActingAs(&owner).WithoutRedirects().Post("/"+starterTeam.Slug+"/investors/agreements", url.Values{
		"investor_id":                      {strconv.FormatInt(investor.ID, 10)},
		"farm_id":                          {strconv.FormatInt(farm.ID, 10)},
		"title":                            {"Bad Split"},
		"amount_committed":                 {"1000.00"},
		"investor_profit_share_percentage": {"50"},
		"farm_profit_share_percentage":     {"60"},
	}).AssertInvalid("investor_profit_share_percentage")

	// Create agreement with PDF document.
	res := harvestInvMultipartPost(t, client.ActingAs(&owner), "/"+starterTeam.Slug+"/investors/agreements", map[string]string{
		"investor_id":                      strconv.FormatInt(investor.ID, 10),
		"farm_id":                          strconv.FormatInt(farm.ID, 10),
		"production_cycle_id":              strconv.FormatInt(cycle.ID, 10),
		"title":                            "Dry Season Capital",
		"status":                           "active",
		"amount_committed":                 "50000.00",
		"amount_funded":                    "25000.00",
		"investor_profit_share_percentage": "40",
		"farm_profit_share_percentage":     "60",
		"document_caption":                 "Signed contract",
	}, "agreement_document", "contract.pdf", harvestInvMakePDF())
	res.AssertRedirect("/" + starterTeam.Slug + "/investors")
	harvestInvAssertNoInternalPrefix(t, res)

	agr, err := model.Query[models.InvestorAgreement]().WhereEq("title", "Dry Season Capital").First(ctx)
	if err != nil {
		t.Fatalf("load agreement: %v", err)
	}
	if agr.AmountCommittedMinor != 5000000 || agr.AmountFundedMinor != 2500000 {
		t.Fatalf("unexpected minor amounts: %+v", agr)
	}

	// Attach second document.
	docRes := harvestInvMultipartPost(t, client.ActingAs(&owner), "/"+starterTeam.Slug+"/investors/agreements/"+strconv.FormatInt(agr.ID, 10)+"/documents", map[string]string{
		"document_caption": "Addendum",
	}, "agreement_document", "addendum.pdf", harvestInvMakePDF())
	docRes.AssertRedirect("/" + starterTeam.Slug + "/investors")

	// Update agreement.
	client.ActingAs(&owner).WithoutRedirects().Patch("/"+starterTeam.Slug+"/investors/agreements/"+strconv.FormatInt(agr.ID, 10), url.Values{
		"title":                            {"Dry Season Capital v2"},
		"status":                           {"active"},
		"capital_recovery_rule":            {"capital_first"},
		"amount_committed":                 {"60000.00"},
		"amount_funded":                    {"30000.00"},
		"investor_profit_share_percentage": {"35"},
		"farm_profit_share_percentage":     {"65"},
	}).AssertRedirect("/" + starterTeam.Slug + "/investors")

	client.Refresh(&agr)
	if agr.Title != "Dry Season Capital v2" || agr.InvestorProfitSharePercentage != 35 {
		t.Fatalf("unexpected updated agreement: %+v", agr)
	}

	docs, err := model.Query[medialibrary.Media]().
		WhereEq("owner_type", model.MorphName[models.InvestorAgreement]()).
		WhereEq("owner_id", strconv.FormatInt(agr.ID, 10)).
		Get(ctx)
	if err != nil || len(docs) != 2 {
		t.Fatalf("expected 2 agreement docs, got %d (err=%v)", len(docs), err)
	}

	harvestInvAssertNoInternalPrefix(t, harvestInvInertiaGet(client.ActingAs(&owner), "/"+starterTeam.Slug+"/investors").AssertOK())
}

func TestApprovalSettingsDecisionsRepliesAndThrottle(t *testing.T) {
	client, _ := harvestInvNewClient(t)
	team, owner, operator, investor, farm, _, cycle, _ := harvestInvSeedWorkspace(t, client, enums.WorkspacePlanInvestor)
	ctx := client.Context()

	cat1 := models.ExpenseCategory{TeamID: team.ID, Name: "Feed", Slug: "feeding"}
	cat2 := models.ExpenseCategory{TeamID: team.ID, Name: "Fuel", Slug: "fuel"}
	if err := model.Create(ctx, &cat1); err != nil {
		t.Fatalf("create cat1: %v", err)
	}
	if err := model.Create(ctx, &cat2); err != nil {
		t.Fatalf("create cat2: %v", err)
	}

	// Operator denied updating approval settings.
	client.ActingAs(&operator).WithoutRedirects().Patch("/"+team.Slug+"/investors/approval-settings", url.Values{
		"threshold_amount": {"10000.00"},
	}).AssertForbidden()

	// Owner updates threshold and marks cat1 required.
	client.ActingAs(&owner).WithoutRedirects().Patch("/"+team.Slug+"/investors/approval-settings", url.Values{
		"currency":                      {"NGN"},
		"threshold_amount":              {"10000.00"},
		"required_expense_category_ids": {strconv.FormatInt(cat1.ID, 10)},
	}).AssertRedirect("/" + team.Slug + "/investors")

	settings, err := invact.ResolveApprovalSettings(ctx, team)
	if err != nil || settings.ExpenseThresholdMinor != 1000000 {
		t.Fatalf("unexpected approval settings: %+v err=%v", settings, err)
	}
	client.Refresh(&cat1)
	client.Refresh(&cat2)
	if !cat1.RequiresInvestorApproval || cat2.RequiresInvestorApproval {
		t.Fatalf("unexpected category flags: cat1=%v cat2=%v", cat1.RequiresInvestorApproval, cat2.RequiresInvestorApproval)
	}

	// Funding release approval: manager CANNOT self-approve, investor CAN approve with matching review token.
	agr, _ := seedApprovalFixture(t, client, team, farm, investor, owner)
	phase := models.FundingPhase{
		TeamID:                   team.ID,
		FarmID:                   farm.ID,
		ProductionCycleID:        &cycle.ID,
		InvestorAgreementID:      &agr.ID,
		Name:                     "Tranche 1",
		Status:                   enums.FundingPhaseStatusRequested.String(),
		InvestorVisibilityStatus: enums.InvestorVisibilityStatusPendingApproval.String(),
		Currency:                 "NGN",
		PlannedAmountMinor:       500000,
		RequestedAmountMinor:     500000,
	}
	if err := model.Create(ctx, &phase); err != nil {
		t.Fatalf("create phase: %v", err)
	}
	req, err := invact.CreateApprovalRequest(ctx, invact.CreateApprovalRequestInput{
		Team:                 team,
		Agreement:            agr,
		Actor:                &owner,
		SubjectType:          model.MorphName[models.FundingPhase](),
		SubjectID:            phase.ID,
		FarmID:               &farm.ID,
		ProductionCycleID:    &cycle.ID,
		RequestType:          enums.ApprovalRequestTypeFundingRelease,
		TriggerType:          enums.ApprovalTriggerTypeFundingRelease,
		RequestedAmountMinor: 500000,
		Currency:             "NGN",
	})
	if err != nil {
		t.Fatalf("create approval req: %v", err)
	}

	decPath := "/" + team.Slug + "/investors/approvals/" + strconv.FormatInt(req.ID, 10) + "/decisions"
	client.ActingAs(&owner).WithoutRedirects().Post(decPath, url.Values{
		"status": {"approved"},
	}).AssertForbidden()

	// Stale review_token rejected.
	stale := strings.Repeat("a", 64)
	client.ActingAs(&investor).WithoutRedirects().Post(decPath, url.Values{
		"status":       {"approved"},
		"review_token": {stale},
	}).AssertInvalid("status")

	// Investor requests clarification -> manager replies (idempotent) -> investor approves with valid review token.
	client.ActingAs(&investor).WithoutRedirects().Post(decPath, url.Values{
		"status":           {"clarification_requested"},
		"decision_comment": {"Please share supplier quote."},
	}).AssertRedirect("/" + team.Slug + "/investor-portal")

	replyPath := "/" + team.Slug + "/investors/approvals/" + strconv.FormatInt(req.ID, 10) + "/replies"
	client.ActingAs(&investor).WithoutRedirects().Post(replyPath, url.Values{"body": {"Nope"}}).AssertForbidden()
	client.ActingAs(&owner).WithoutRedirects().Post(replyPath, url.Values{"body": {"Quote attached."}}).AssertStatus(http.StatusFound)
	client.ActingAs(&owner).WithoutRedirects().Post(replyPath, url.Values{"body": {"Quote attached."}}).AssertStatus(http.StatusFound)

	replyCount, _ := db.Table("investor_comments").WhereEq("subject_id", req.ID).Count(ctx)
	if replyCount != 1 {
		t.Fatalf("expected idempotent 1 reply, got %d", replyCount)
	}

	client.Refresh(&req)
	validToken := invact.ComputeReviewToken(req, &phase, nil)
	client.ActingAs(&investor).WithoutRedirects().Post(decPath, url.Values{
		"status":          {"approved"},
		"approved_amount": {"4000.00"},
		"review_token":    {*validToken},
	}).AssertRedirect("/" + team.Slug + "/investor-portal")

	client.Refresh(&phase)
	if phase.Status != enums.FundingPhaseStatusApproved.String() || phase.ApprovedAmountMinor != 400000 {
		t.Fatalf("expected phase approved with 400000, got %+v", phase)
	}

	// Already decided cannot be decided again.
	client.ActingAs(&investor).WithoutRedirects().Post(decPath, url.Values{
		"status": {"rejected"},
	}).AssertInvalid("status")

	// Rate limit check: approval-decisions allows 20/min.
	got429 := false
	for i := range 22 {
		res := client.ActingAs(&investor).WithoutRedirects().Post(decPath, url.Values{"status": {"rejected"}})
		if res.Status == http.StatusTooManyRequests {
			got429 = true
			break
		}
		_ = i
	}
	if !got429 {
		t.Fatalf("expected HTTP 429 from approval-decisions throttle")
	}
}

func TestInvestorPortalPortfolioCommentsAndEvidenceAuthorization(t *testing.T) {
	client, _ := harvestInvNewClient(t)
	team, owner, operator, investor, farm, _, cycle, _ := harvestInvSeedWorkspace(t, client, enums.WorkspacePlanInvestor)
	ctx := client.Context()

	otherInvestor := client.Create(factories.User)
	seedMember(t, client, team, otherInvestor, enums.TeamRoleInvestor.String())

	agr := models.InvestorAgreement{
		TeamID:                        team.ID,
		InvestorID:                    investor.ID,
		FarmID:                        farm.ID,
		ProductionCycleID:             &cycle.ID,
		Title:                         "Active Deal",
		Status:                        enums.InvestorAgreementStatusActive.String(),
		Currency:                      "NGN",
		AmountCommittedMinor:          1000000,
		AmountFundedMinor:             500000,
		CapitalRecoveryRule:           enums.CapitalRecoveryRuleCapitalFirst.String(),
		InvestorProfitSharePercentage: 40,
		FarmProfitSharePercentage:     60,
	}
	if err := model.Create(ctx, &agr); err != nil {
		t.Fatalf("create agreement: %v", err)
	}

	// Attach private PDF to agreement
	pdfBytes := harvestInvMakePDF()
	agrDoc, err := medialibrary.AddMediaFromStream(ctx, &agr, "contract.pdf", bytes.NewReader(pdfBytes)).
		WithCustomProperties(map[string]any{"visibility": media.VisibilityPrivate}).
		ToMediaCollection(ctx, models.InvestorAgreementDocumentsCollection, media.PrivateDisk)
	if err != nil {
		t.Fatalf("attach agr doc: %v", err)
	}

	cat := models.ExpenseCategory{TeamID: team.ID, Name: "Feed", Slug: "feeding"}
	_ = model.Create(ctx, &cat)
	approvedExp := models.Expense{
		TeamID:                   team.ID,
		FarmID:                   farm.ID,
		ProductionCycleID:        &cycle.ID,
		InvestorAgreementID:      &agr.ID,
		ExpenseCategoryID:        cat.ID,
		IncurredOn:               date.Today(ctx),
		Description:              "Approved feed",
		AmountMinor:              120000,
		Currency:                 "NGN",
		Status:                   enums.ExpenseStatusApproved.String(),
		InvestorVisibilityStatus: enums.InvestorVisibilityStatusApproved.String(),
	}
	_ = model.Create(ctx, &approvedExp)
	privateExp := models.Expense{
		TeamID:                   team.ID,
		FarmID:                   farm.ID,
		ProductionCycleID:        &cycle.ID,
		InvestorAgreementID:      &agr.ID,
		ExpenseCategoryID:        cat.ID,
		IncurredOn:               date.Today(ctx),
		Description:              "Hidden expense",
		AmountMinor:              99000,
		Currency:                 "NGN",
		Status:                   enums.ExpenseStatusDraft.String(),
		InvestorVisibilityStatus: enums.InvestorVisibilityStatusPrivate.String(),
	}
	_ = model.Create(ctx, &privateExp)

	privateMedia, err := medialibrary.AddMediaFromStream(ctx, &privateExp, "private.pdf", bytes.NewReader(pdfBytes)).
		ToMediaCollection(ctx, models.ExpenseReceiptsCollection, media.PrivateDisk)
	if err != nil {
		t.Fatalf("attach private receipt: %v", err)
	}

	safeSum := "Routine feeding completed"
	act := models.FarmActivity{
		TeamID:              team.ID,
		FarmID:              farm.ID,
		ProductionCycleID:   &cycle.ID,
		ActivityDate:        date.Today(ctx),
		ActivityType:        "Feeding",
		Description:         "Internal details hidden",
		InvestorSafeSummary: &safeSum,
		Status:              enums.FarmActivityStatusCompleted.String(),
		SourceType:          "manual",
	}
	_ = model.Create(ctx, &act)
	pngBytes := harvestInvMakePNG(t, 800, 600)
	actPhoto, err := medialibrary.AddMediaFromStream(ctx, &act, "pen.png", bytes.NewReader(pngBytes)).
		WithCustomProperties(map[string]any{"visibility": media.VisibilityInvestorVisible}).
		ToMediaCollection(ctx, models.FarmActivityEvidenceCollection, media.PrivateDisk)
	if err != nil {
		t.Fatalf("attach activity photo: %v", err)
	}

	// Investor portal hides private expense and shows approved expense + activity.
	portalRes := harvestInvInertiaGet(client.ActingAs(&investor), "/"+team.Slug+"/investor-portal").
		AssertOK().
		AssertJSONPath("component", "investor-portal/Index").
		AssertJSONMatches(func(j *webtest.JSON) {
			j.Scope("props", func(p *webtest.JSON) {
				p.Equals("agreements.0.title", "Active Deal")
				p.Equals("agreements.0.summary.spentMinor", 120000)
				p.Equals("agreements.0.activities.0.summary", safeSum)
				p.Etc()
			})
			j.Etc()
		})
	harvestInvAssertNoInternalPrefix(t, portalRes)
	if strings.Contains(portalRes.Body, "Hidden expense") {
		t.Fatalf("portal leaked private expense")
	}

	// Non-team-scoped /my-investments aggregates investor portfolio cleanly.
	portfolioRes := harvestInvInertiaGet(client.ActingAs(&investor), "/my-investments").
		AssertOK().
		AssertJSONPath("component", "investor-portal/Portfolio").
		AssertJSONMatches(func(j *webtest.JSON) {
			j.Scope("props", func(p *webtest.JSON) {
				p.Equals("summary.farmCount", 1)
				p.Equals("summary.agreementCount", 1)
				p.Equals("summary.totalsByCurrency.0.spent", "1200.00")
				p.Etc()
			})
			j.Etc()
		})
	harvestInvAssertNoInternalPrefix(t, portfolioRes)

	// Comment on approved expense works; private expense returns 404.
	client.ActingAs(&investor).WithoutRedirects().Post("/"+team.Slug+"/investor-agreements/"+strconv.FormatInt(agr.ID, 10)+"/comments", url.Values{
		"body":         {"Thanks for uploading!"},
		"subject_type": {"expense"},
		"subject_id":   {strconv.FormatInt(approvedExp.ID, 10)},
	}).AssertStatus(http.StatusFound)

	client.ActingAs(&investor).WithoutRedirects().Post("/"+team.Slug+"/investor-agreements/"+strconv.FormatInt(agr.ID, 10)+"/comments", url.Values{
		"body":         {"Should fail"},
		"subject_type": {"expense"},
		"subject_id":   {strconv.FormatInt(privateExp.ID, 10)},
	}).AssertStatus(http.StatusNotFound)

	// Evidence authorization:
	// Investor can stream own agreement doc + visible activity photo + thumb JPEG variant.
	evBase := "/" + team.Slug + "/investor-evidence/"
	client.ActingAs(&investor).WithoutRedirects().Get(evBase + strconv.FormatInt(agrDoc.ID, 10)).AssertOK()
	client.ActingAs(&investor).WithoutRedirects().Get(evBase + strconv.FormatInt(actPhoto.ID, 10)).AssertOK()
	thumbRes := client.ActingAs(&investor).WithoutRedirects().Get(evBase + strconv.FormatInt(actPhoto.ID, 10) + "?thumb=1").AssertOK()
	if thumbRes.Header.Get("Content-Type") != "image/jpeg" {
		t.Fatalf("expected resized image/jpeg thumbnail, got %q", thumbRes.Header.Get("Content-Type"))
	}
	// Thumb on PDF agreement doc must 404.
	client.ActingAs(&investor).WithoutRedirects().Get(evBase + strconv.FormatInt(agrDoc.ID, 10) + "?thumb=1").AssertStatus(http.StatusNotFound)

	// Investor cannot stream private expense receipt; otherInvestor cannot stream investor's agreement doc.
	client.ActingAs(&investor).WithoutRedirects().Get(evBase + strconv.FormatInt(privateMedia.ID, 10)).AssertStatus(http.StatusNotFound)
	client.ActingAs(&otherInvestor).WithoutRedirects().Get(evBase + strconv.FormatInt(agrDoc.ID, 10)).AssertStatus(http.StatusNotFound)

	// Operator gets 403 on investor-evidence; owner gets 200 on all team media.
	client.ActingAs(&operator).WithoutRedirects().Get(evBase + strconv.FormatInt(agrDoc.ID, 10)).AssertForbidden()
	client.ActingAs(&owner).WithoutRedirects().Get(evBase + strconv.FormatInt(privateMedia.ID, 10)).AssertOK()

	// Cross-team isolation.
	stranger := client.Create(factories.User)
	strangerTeam := client.Find[models.Team](*stranger.CurrentTeamID)
	client.ActingAs(&stranger).WithoutRedirects().Get("/" + strangerTeam.Slug + "/investor-evidence/" + strconv.FormatInt(agrDoc.ID, 10)).AssertStatus(http.StatusNotFound)
	client.ActingAs(&stranger).WithoutRedirects().Get(evBase + strconv.FormatInt(agrDoc.ID, 10)).AssertForbidden()

	// Sanity check JSON payload format for zero unused imports.
	raw, _ := json.Marshal(map[string]any{"id": agr.ID})
	_ = fmt.Sprintf("%s %v", raw, io.Discard)
}
