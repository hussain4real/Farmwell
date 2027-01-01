package feature_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	medialibrary "github.com/spatie/laravel-medialibrary-go"
	"go.laravel.com/ai"
	"go.laravel.com/aitest"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
	"go.laravel.com/queuetest"
	"go.laravel.com/schema"
	"go.laravel.com/session"
	"go.laravel.com/storage"
	"go.laravel.com/web"
	"go.laravel.com/webtest"

	"app/actions/farmops"
	"app/actions/finance"
	"app/actions/harvests"
	"app/actions/health"
	"app/actions/inventory"
	"app/actions/investors"
	"app/actions/media"
	teamactions "app/actions/teams"
	"app/agents/tools"
	"app/commands"
	"app/database/factories"
	"app/enums"
	"app/jobs"
	"app/middleware"
	"app/models"
	"app/tests"
)

func pr211SyntheticPNG(width, height uint32) []byte {
	var buf bytes.Buffer
	buf.Write([]byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A})

	writeChunk := func(chunkType string, data []byte) {
		_ = binary.Write(&buf, binary.BigEndian, uint32(len(data)))
		buf.WriteString(chunkType)
		buf.Write(data)
		crc := crc32.NewIEEE()
		_, _ = crc.Write([]byte(chunkType))
		_, _ = crc.Write(data)
		_ = binary.Write(&buf, binary.BigEndian, crc.Sum32())
	}

	var ihdr bytes.Buffer
	_ = binary.Write(&ihdr, binary.BigEndian, width)
	_ = binary.Write(&ihdr, binary.BigEndian, height)
	ihdr.Write([]byte{8, 2, 0, 0, 0}) // 8-bit RGB, non-interlaced
	writeChunk("IHDR", ihdr.Bytes())
	writeChunk("IEND", nil)
	return buf.Bytes()
}

func pr211MakeMultipartHeader(t *testing.T, field, filename string, content []byte) *multipart.FileHeader {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile(field, filename)
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	if _, err := part.Write(content); err != nil {
		t.Fatalf("write form file: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close writer: %v", err)
	}
	req, err := http.NewRequest(http.MethodPost, "/", &body)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	if err := req.ParseMultipartForm(1 << 20); err != nil {
		t.Fatalf("parse multipart: %v", err)
	}
	return req.MultipartForm.File[field][0]
}

func TestPR211RejectsOversizedImageDimensionsBeforeDecoding(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk(media.PrivateDisk))
	ctx := client.Context()

	bomb := pr211SyntheticPNG(50000, 50000)

	// Direct dimension check rejects without allocating pixel buffers.
	if _, _, err := media.ValidateImageDimensions(bytes.NewReader(bomb)); !errors.Is(err, media.ErrOversizedImage) {
		t.Fatalf("expected ErrOversizedImage from ValidateImageDimensions, got %v", err)
	}

	// Direct multipart header validator rejects oversized PNG.
	fh := pr211MakeMultipartHeader(t, "evidence", "bomb.png", bomb)
	if err := media.ValidateEvidenceFile("evidence", fh); err == nil {
		t.Fatal("expected media.ValidateEvidenceFile to reject oversized PNG")
	}

	// Pre-stored bomb PNG must be rejected at all 3 variant renderers and HTTP preview endpoint (422).
	owner := client.Create(factories.User)
	team := client.Find[models.Team](*owner.CurrentTeamID)
	farm := client.Create(factories.Farm, func(f *models.Farm) {
		f.TeamID = team.ID
	})
	cat := client.Create(factories.ExpenseCategory, func(c *models.ExpenseCategory) {
		c.TeamID = team.ID
	})
	commodity := client.Create(factories.Commodity, func(c *models.Commodity) {
		c.TeamID = team.ID
	})
	act := client.Create(factories.FarmActivity, func(a *models.FarmActivity) {
		a.TeamID = team.ID
		a.FarmID = farm.ID
		a.RecordedByID = &owner.ID
	})

	item, err := medialibrary.AddMediaFromStream(ctx, &act, "bomb.png", bytes.NewReader(bomb)).
		ToMediaCollection(ctx, models.FarmActivityEvidenceCollection, media.PrivateDisk)
	if err != nil {
		t.Fatalf("store synthetic bomb media: %v", err)
	}

	if _, err := media.RenderVariant(ctx, item, media.VariantPreview); !errors.Is(err, media.ErrOversizedImage) {
		t.Fatalf("expected media.RenderVariant ErrOversizedImage, got %v", err)
	}
	if _, err := farmops.RenderMediaVariant(ctx, item, farmops.MediaVariantPreview); !errors.Is(err, media.ErrOversizedImage) {
		t.Fatalf("expected farmops.RenderMediaVariant ErrOversizedImage, got %v", err)
	}
	if _, err := finance.RenderMediaVariant(ctx, item, finance.MediaVariantPreview); !errors.Is(err, media.ErrOversizedImage) {
		t.Fatalf("expected finance.RenderMediaVariant ErrOversizedImage, got %v", err)
	}

	res := client.ActingAs(&owner).Get(middleware.TeamPath(team.Slug, "evidence/"+itoa64Test(item.ID)+"?preview=1"))
	if res.Status != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 on oversized PNG preview, got %d", res.Status)
	}

	// Farmops upload HTTP endpoint rejects bomb PNG with validation error.
	farmOpsUpload := client.ActingAs(&owner).WithoutRedirects().Upload(
		middleware.TeamPath(team.Slug, "farm-activities"),
		url.Values{
			"farm_id":       {itoa64Test(farm.ID)},
			"activity_type": {"inspection"},
			"activity_date": {"2026-12-22"},
			"description":   {"bomb upload test"},
		},
		webtest.File{Field: "evidence", Name: "bomb.png", Content: bomb},
	)
	farmOpsUpload.AssertInvalidMessage("evidence", "image dimensions")

	// Finance upload HTTP endpoint rejects bomb PNG with validation error.
	financeUpload := client.ActingAs(&owner).WithoutRedirects().Upload(
		middleware.TeamPath(team.Slug, "finance/expenses"),
		url.Values{
			"farm_id":             {itoa64Test(farm.ID)},
			"expense_category_id": {itoa64Test(cat.ID)},
			"amount":              {"100"},
			"incurred_on":         {"2026-12-22"},
			"description":         {"bomb receipt test"},
		},
		webtest.File{Field: "receipts", Name: "bomb.png", Content: bomb},
	)
	financeUpload.AssertInvalidMessage("receipts", "image dimensions")

	// Media/harvests upload HTTP endpoint rejects bomb PNG with validation error.
	harvestUpload := client.ActingAs(&owner).WithoutRedirects().Upload(
		middleware.TeamPath(team.Slug, "harvests"),
		url.Values{
			"farm_id":         {itoa64Test(farm.ID)},
			"commodity_id":    {itoa64Test(commodity.ID)},
			"harvested_on":    {"2026-12-22"},
			"stage":           {enums.HarvestStageSingle.String()},
			"sequence_number": {"1"},
			"quantity":        {"10"},
			"quantity_unit":   {"crates"},
		},
		webtest.File{Field: "evidence", Name: "bomb.png", Content: bomb},
	)
	harvestUpload.AssertInvalidMessage("evidence.0", "image dimensions")
}

func itoa64Test(id int64) string {
	return string(bytes.TrimSpace([]byte(func() string {
		var tmp [20]byte
		i := len(tmp)
		for id > 0 {
			i--
			tmp[i] = byte('0' + id%10)
			id /= 10
		}
		return string(tmp[i:])
	}())))
}

func TestPR211GenerateReportRecoveryAndFailedHook(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk(media.PrivateDisk))
	ctx := client.Context()

	owner := client.Create(factories.User)
	team := client.Find[models.Team](*owner.CurrentTeamID)
	farm := client.Create(factories.Farm, func(f *models.Farm) {
		f.TeamID = team.ID
	})

	start, _ := date.Parse("2026-12-01")
	end, _ := date.Parse("2026-12-31")

	// 1. Stuck 'generating' report with generated_at == nil is reclaimed and completed on retry.
	stuck := models.ReportArtifact{
		TeamID:        team.ID,
		GeneratedByID: owner.ID,
		FarmID:        farm.ID,
		Type:          "activity_log",
		PeriodStart:   start,
		PeriodEnd:     end,
		Status:        jobs.ReportStatusGenerating,
		Document:      "",
	}
	if err := model.Create(ctx, &stuck); err != nil {
		t.Fatalf("create stuck report: %v", err)
	}

	job := jobs.GenerateReport{ReportArtifactID: stuck.ID}
	if !job.JobOptions().Unique || job.UniqueID() == "" {
		t.Fatalf("expected GenerateReport to be unique with non-empty UniqueID")
	}
	if err := job.Handle(ctx); err != nil {
		t.Fatalf("Handle failed to reclaim generating report: %v", err)
	}
	client.Refresh(&stuck)
	if stuck.Status != jobs.ReportStatusReady || stuck.GeneratedAt == nil || stuck.Document == "" {
		t.Fatalf("expected reclaimed report ready with document, got status=%q generated_at=%v", stuck.Status, stuck.GeneratedAt)
	}

	// Calling Failed on an already-ready report must leave it ready.
	if err := job.Failed(ctx, errors.New("late failure")); err != nil {
		t.Fatalf("Failed on ready report errored: %v", err)
	}
	client.Refresh(&stuck)
	if stuck.Status != jobs.ReportStatusReady {
		t.Fatalf("expected ready report to stay ready, got %q", stuck.Status)
	}

	// 2. Failed hook transitions a stuck generating report to failed and writes report.failed audit event.
	timedOut := models.ReportArtifact{
		TeamID:        team.ID,
		GeneratedByID: owner.ID,
		FarmID:        farm.ID,
		Type:          "activity_log",
		PeriodStart:   start,
		PeriodEnd:     end,
		Status:        jobs.ReportStatusGenerating,
		Document:      "",
	}
	if err := model.Create(ctx, &timedOut); err != nil {
		t.Fatalf("create timedOut report: %v", err)
	}
	if err := (jobs.GenerateReport{ReportArtifactID: timedOut.ID}).Failed(ctx, context.DeadlineExceeded); err != nil {
		t.Fatalf("Failed on generating report errored: %v", err)
	}
	client.Refresh(&timedOut)
	if timedOut.Status != jobs.ReportStatusFailed || timedOut.FailureMessage == nil {
		t.Fatalf("expected generating report to transition to failed, got status=%q msg=%v", timedOut.Status, timedOut.FailureMessage)
	}

	auditCount, err := model.Query[models.AuditEvent]().
		WhereEq("team_id", team.ID).
		WhereEq("action", "report.failed").
		Count(ctx)
	if err != nil || auditCount < 1 {
		t.Fatalf("expected report.failed audit event, count=%d err=%v", auditCount, err)
	}

	// Ensure private storage disk helper still works cleanly.
	if _, err := storage.From(ctx).Disk(media.PrivateDisk).Get(ctx, jobs.ReportStoragePath(stuck)); err != nil {
		t.Fatalf("expected generated report bytes on private disk: %v", err)
	}
}

func TestPR211CheckNativeSchemaGuard(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	// 1. Native Laravel Go migrated database passes cleanly.
	if err := commands.CheckNativeSchema(ctx); err != nil {
		t.Fatalf("expected CheckNativeSchema to pass on native DB, got: %v", err)
	}

	// 2. Simulate legacy PHP migration history (no native sessions migration marker).
	if _, err := db.Table("migrations").WhereEq("migration", "0001_01_01_000001_create_sessions_table").Delete(ctx); err != nil {
		t.Fatalf("delete native sessions migration marker: %v", err)
	}
	if err := db.Table("migrations").Insert(ctx, db.Values{"migration": "0001_01_01_000001_create_cache_table", "batch": 1}); err != nil {
		t.Fatalf("insert legacy marker: %v", err)
	}
	err := commands.CheckNativeSchema(ctx)
	if err == nil || !strings.Contains(err.Error(), "legacy PHP migration history detected") {
		t.Fatalf("expected CheckNativeSchema to reject legacy PHP history, got: %v", err)
	}

	// 3. Fresh DB without migrations table passes cleanly.
	if err := schema.DropIfExists(ctx, "migrations"); err != nil {
		t.Fatalf("drop migrations table: %v", err)
	}
	if err := commands.CheckNativeSchema(ctx); err != nil {
		t.Fatalf("expected CheckNativeSchema to pass on fresh DB, got: %v", err)
	}
}

func TestPR211RegistrationInitializesStarterPlan(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	res := client.Post("/register", url.Values{
		"name":                  {"Starter Plan User"},
		"email":                 {"starter-plan@example.test"},
		"password":              {"strong-password-123"},
		"password_confirmation": {"strong-password-123"},
	})

	user, err := model.Query[models.User]().WhereEq("email", "starter-plan@example.test").First(ctx)
	if err != nil {
		t.Fatalf("expected registered user: %v", err)
	}
	if user.CurrentTeamID == nil {
		t.Fatal("expected current_team_id to be set on registered user")
	}

	team, err := model.Find[models.Team](ctx, *user.CurrentTeamID)
	if err != nil {
		t.Fatalf("expected personal team: %v", err)
	}
	res.AssertRedirect("/" + team.Slug + "/dashboard")

	ent, err := teamactions.ResolveWorkspaceEntitlement(ctx, &team)
	if err != nil {
		t.Fatalf("ResolveWorkspaceEntitlement: %v", err)
	}
	if ent.BasePlan != enums.WorkspacePlanStarter {
		t.Fatalf("expected base Starter plan on registration, got %q", ent.BasePlan)
	}
	if ent.Status != enums.SubscriptionStatusTrialing.String() || !ent.IsTrialing {
		t.Fatalf("expected active trialing status on registration, got status=%q isTrialing=%v", ent.Status, ent.IsTrialing)
	}
	if ent.EffectivePlan != enums.WorkspacePlanInvestor {
		t.Fatalf("expected effective Investor plan during 60-day trial, got %q", ent.EffectivePlan)
	}

	client.AssertDatabaseHas("team_settings", db.Values{
		"team_id":       team.ID,
		"setting_group": teamactions.WorkspacePlanSettingGroup,
		"setting_key":   teamactions.WorkspacePlanSettingKey,
	})

	investorMode, err := teamactions.ResolveInvestorMode(ctx, &team)
	if err != nil {
		t.Fatalf("ResolveInvestorMode: %v", err)
	}
	if investorMode {
		t.Fatal("expected investor mode to be false for newly registered workspace without plan=investor")
	}

	// After 61 days, the 60-day trial expires and falls back to base Starter.
	client.Travel(61 * 24 * time.Hour)
	expiredEnt, err := teamactions.ResolveWorkspaceEntitlement(ctx, &team)
	if err != nil {
		t.Fatalf("ResolveWorkspaceEntitlement after travel: %v", err)
	}
	if expiredEnt.EffectivePlan != enums.WorkspacePlanStarter || expiredEnt.IsTrialing {
		t.Fatalf("expected fallback to Starter after 61 days, got effective=%q status=%q isTrialing=%v", expiredEnt.EffectivePlan, expiredEnt.Status, expiredEnt.IsTrialing)
	}
}

func TestPR211RegistrationWithWorkspaceNameAndInvestorPlan(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	// Valid plan query param is passed through; invalid plan is omitted.
	authInertiaGet(client, "/register?plan=pro").
		AssertOK().
		AssertInertia("auth/Register").
		AssertProp("selectedPlan", "pro").
		AssertProp("trialDays", 60)
	authInertiaGet(client, "/register?plan=enterprise").
		AssertOK().
		AssertInertia("auth/Register").
		AssertProp("selectedPlan", nil)

	// Register with custom workspace name and plan=investor enables investor mode.
	res := client.Post("/register", url.Values{
		"name":                  {"Investor Trial User"},
		"email":                 {"investor-trial@example.test"},
		"password":              {"strong-password-123"},
		"password_confirmation": {"strong-password-123"},
		"workspace_name":        {"Ogun Agro Partners"},
		"plan":                  {"investor"},
	})
	user, err := model.Query[models.User]().WhereEq("email", "investor-trial@example.test").First(ctx)
	if err != nil {
		t.Fatalf("expected registered user: %v", err)
	}
	team, err := model.Find[models.Team](ctx, *user.CurrentTeamID)
	if err != nil {
		t.Fatalf("expected personal team: %v", err)
	}
	if team.Name != "Ogun Agro Partners" {
		t.Fatalf("expected workspace name Ogun Agro Partners, got %q", team.Name)
	}
	res.AssertRedirect("/" + team.Slug + "/dashboard")

	investorMode, err := teamactions.ResolveInvestorMode(ctx, &team)
	if err != nil || !investorMode {
		t.Fatalf("expected investor_mode true when registering with plan=investor, got %v err=%v", investorMode, err)
	}

	// Log out so guest middleware lets the invalid registration request hit validation.
	client.Post("/logout", url.Values{})
	// Workspace name > 120 chars is rejected.
	client.WithoutRedirects().Post("/register", url.Values{
		"name":                  {"Long Workspace User"},
		"email":                 {"long-ws@example.test"},
		"password":              {"strong-password-123"},
		"password_confirmation": {"strong-password-123"},
		"workspace_name":        {strings.Repeat("A", 121)},
	}).AssertInvalid("workspace_name")
}

func TestPR211ReservedTeamSlugsRejectedAndSafe(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	owner := client.Create(factories.User)

	for _, name := range []string{"Settings!", "Confirm Password", "Two Factor!", "_t", "API!!", "Billing!", "Pricing", "Terms"} {
		client.ActingAs(&owner).WithoutRedirects().
			Post("/settings/teams", url.Values{"name": {name}}).
			AssertInvalid("name")
	}

	// Non-reserved slugs starting with a reserved word still rewrite and route cleanly.
	createRes := client.ActingAs(&owner).WithoutRedirects().
		Post("/settings/teams", url.Values{"name": {"Settings Farm"}})
	createRes.AssertRedirect("/settings/teams/settings-farm")

	client.ActingAs(&owner).
		Get("/settings-farm/dashboard").
		AssertOK()

	// Renaming to a reserved slug is rejected and keeps the existing slug.
	for _, name := range []string{"Settings!", "Verify Email"} {
		client.ActingAs(&owner).WithoutRedirects().
			Patch("/settings/teams/settings-farm", url.Values{"name": {name}}).
			AssertInvalid("name")
	}
	settingsFarm, err := model.Query[models.Team]().WhereEq("slug", "settings-farm").First(ctx)
	if err != nil {
		t.Fatalf("expected settings-farm slug to remain unchanged: %v", err)
	}
	if settingsFarm.Name != "Settings Farm" {
		t.Fatalf("expected team name to remain Settings Farm, got %q", settingsFarm.Name)
	}

	// Programmatic creation bypasses form rules but still avoids reserved route segments.
	direct := models.Team{Name: "Settings!"}
	if err := model.Create(ctx, &direct); err != nil {
		t.Fatalf("direct create team: %v", err)
	}
	if direct.Slug != "settings-team" || models.IsReservedTeamRouteSegment(direct.Slug) {
		t.Fatalf("expected non-reserved slug settings-team, got %q", direct.Slug)
	}
}

func pr211FindTool(t *testing.T, list []ai.Tool, name string) ai.Tool {
	t.Helper()
	for _, tool := range list {
		if tool.Spec().Name == name {
			return tool
		}
	}
	t.Fatalf("tool %s not found in catalog", name)
	return nil
}

func TestPR211EnforcesInvestorOnlyFundingReleaseDecisions(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	fake := aitest.New(client).PreventStrayPrompts()

	owner := client.Create(factories.User)
	team := client.Find[models.Team](*owner.CurrentTeamID)
	aiToolsSetPlan(t, client, team, enums.WorkspacePlanInvestor)

	admin := client.Create(factories.User)
	aiToolsAttachMember(t, client, team, admin, enums.TeamRoleAdmin)
	if err := teamactions.SyncMembership(ctx, &admin, &team, enums.TeamRoleAdmin); err != nil {
		t.Fatalf("sync admin role: %v", err)
	}

	investor := client.Create(factories.User)
	aiToolsAttachMember(t, client, team, investor, enums.TeamRoleInvestor)
	if err := teamactions.SyncMembership(ctx, &investor, &team, enums.TeamRoleInvestor); err != nil {
		t.Fatalf("sync investor role: %v", err)
	}

	farm := client.Create(factories.Farm, func(f *models.Farm) {
		f.TeamID = team.ID
	})
	ag := client.Create(factories.InvestorAgreement.For(team).For(farm).For(investor, "investor").For(owner, "created_by"), func(a *models.InvestorAgreement) {
		a.Status = enums.InvestorAgreementStatusActive.String()
	})
	phase := client.Create(factories.FundingPhase.For(team).For(farm).For(ag).For(owner, "created_by"), func(p *models.FundingPhase) {
		p.Status = enums.FundingPhaseStatusRequested.String()
		p.RequestedAmountMinor = 500_000
		p.Currency = "NGN"
	})
	fundingReq := client.Create(factories.ApprovalRequest.For(team).For(ag), func(r *models.ApprovalRequest) {
		r.RequestType = enums.ApprovalRequestTypeFundingRelease.String()
		r.Status = enums.ApprovalRequestStatusPending.String()
		r.SubjectType = new(model.MorphName[models.FundingPhase]())
		r.SubjectID = new(phase.ID)
		r.RequestedAmountMinor = 500_000
		r.Currency = "NGN"
	})
	fundingToken := investors.ComputeReviewToken(fundingReq, &phase, nil)
	if fundingToken == nil {
		t.Fatal("expected funding release review token")
	}

	// Admin direct action call must be rejected with ErrForbidden.
	if _, err := investors.DecideApprovalRequest(
		ctx, team, fundingReq.ID, admin,
		enums.ApprovalRequestStatusApproved, nil, nil, fundingToken,
	); !errors.Is(err, investors.ErrForbidden) {
		t.Fatalf("expected ErrForbidden when admin decides funding release directly, got %v", err)
	}

	// Admin AI tool call via DecideWorkspaceApprovalTool must also be rejected.
	adminCatalog, err := tools.NewWorkspaceToolCatalog().For(ctx, team, admin, []string{"approvals"}, false)
	if err != nil {
		t.Fatalf("admin catalog: %v", err)
	}
	adminDecideTool := pr211FindTool(t, adminCatalog, "DecideWorkspaceApprovalTool")
	_, adminOut := aiToolsRunApprovedWrite(t, client, fake, adminDecideTool, map[string]any{
		"approval_request_id": fundingReq.ID,
		"status":              enums.ApprovalRequestStatusApproved.String(),
		"review_token":        *fundingToken,
	})
	if adminOut["error"] == nil {
		t.Fatalf("expected admin DecideWorkspaceApprovalTool to reject funding release, got %#v", adminOut)
	}

	client.Refresh(&fundingReq)
	client.Refresh(&phase)
	if fundingReq.Status != enums.ApprovalRequestStatusPending.String() || phase.Status != enums.FundingPhaseStatusRequested.String() {
		t.Fatalf("expected funding request and phase to stay pending, got req=%q phase=%q", fundingReq.Status, phase.Status)
	}

	// Admin CAN still decide a non-funding-release (expense) approval request.
	cat := client.Create(factories.ExpenseCategory, func(c *models.ExpenseCategory) {
		c.TeamID = team.ID
	})
	expense := client.Create(factories.Expense.For(team).For(farm).For(cat).For(ag).For(owner, "recorded_by"), func(e *models.Expense) {
		e.AmountMinor = 100_000
		e.Currency = "NGN"
	})
	expenseReq := client.Create(factories.ApprovalRequest.For(team).For(ag), func(r *models.ApprovalRequest) {
		r.RequestType = enums.ApprovalRequestTypeExpense.String()
		r.Status = enums.ApprovalRequestStatusPending.String()
		r.SubjectType = new(model.MorphName[models.Expense]())
		r.SubjectID = new(expense.ID)
		r.RequestedAmountMinor = 100_000
		r.Currency = "NGN"
	})
	expenseToken := investors.ComputeReviewToken(expenseReq, nil, &expense)
	if expenseToken == nil {
		t.Fatal("expected expense review token")
	}
	if decided, err := investors.DecideApprovalRequest(
		ctx, team, expenseReq.ID, admin,
		enums.ApprovalRequestStatusApproved, nil, nil, expenseToken,
	); err != nil || decided.Status != enums.ApprovalRequestStatusApproved.String() {
		t.Fatalf("expected admin to approve expense request, got decided=%+v err=%v", decided, err)
	}

	// Assigned investor CAN approve the funding release request.
	decidedFunding, err := investors.DecideApprovalRequest(
		ctx, team, fundingReq.ID, investor,
		enums.ApprovalRequestStatusApproved, nil, nil, fundingToken,
	)
	if err != nil || decidedFunding.Status != enums.ApprovalRequestStatusApproved.String() {
		t.Fatalf("expected assigned investor to approve funding release, got decided=%+v err=%v", decidedFunding, err)
	}
	client.Refresh(&phase)
	if phase.Status != enums.FundingPhaseStatusApproved.String() {
		t.Fatalf("expected funding phase approved after investor decision, got %q", phase.Status)
	}
}

func TestPR211EnforcesPerTypeInventoryMovementPermissions(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	fake := aitest.New(client).PreventStrayPrompts()

	owner := client.Create(factories.User)
	team := client.Find[models.Team](*owner.CurrentTeamID)
	aiToolsSetPlan(t, client, team, enums.WorkspacePlanInvestor)

	operator := client.Create(factories.User)
	aiToolsAttachMember(t, client, team, operator, enums.TeamRoleOperator)
	if err := teamactions.SyncMembership(ctx, &operator, &team, enums.TeamRoleOperator); err != nil {
		t.Fatalf("sync operator role: %v", err)
	}

	farm := client.Create(factories.Farm, func(f *models.Farm) {
		f.TeamID = team.ID
	})
	item := client.Create(factories.InventoryItem, func(i *models.InventoryItem) {
		i.TeamID = team.ID
		i.FarmID = &farm.ID
		i.CurrentQuantity = numeric.FromInt(100)
		i.Currency = "NGN"
	})

	today := date.Today(ctx)
	opCatalog, err := tools.NewWorkspaceToolCatalog().For(ctx, team, operator, []string{"inventory", "field_work"}, false)
	if err != nil {
		t.Fatalf("operator catalog: %v", err)
	}
	moveTool := pr211FindTool(t, opCatalog, "RecordInventoryMovementTool")

	forbiddenTypes := []enums.InventoryMovementType{
		enums.InventoryMovementTypePurchase,
		enums.InventoryMovementTypeAdjustment,
		enums.InventoryMovementTypeSpoilage,
		enums.InventoryMovementTypeTransfer,
	}
	for _, mt := range forbiddenTypes {
		if _, err := inventory.RecordMovement(ctx, &team, &item, &operator, inventory.RecordMovementInput{
			FarmID:       &farm.ID,
			MovementType: mt,
			Quantity:     numeric.FromInt(5),
			MovementDate: &today,
		}); !errors.Is(err, inventory.ErrForbidden) {
			t.Fatalf("expected ErrForbidden for operator direct %s movement, got %v", mt, err)
		}

		_, out := aiToolsRunApprovedWrite(t, client, fake, moveTool, map[string]any{
			"inventory_item_id": item.ID,
			"movement_type":     mt.String(),
			"quantity":          5,
			"movement_date":     today.String(),
			"farm_id":           farm.ID,
		})
		if out["error"] == nil {
			t.Fatalf("expected operator AI tool to reject %s movement, got %#v", mt, out)
		}
	}

	client.Refresh(&item)
	if item.CurrentQuantity.Cmp(numeric.FromInt(100)) != 0 {
		t.Fatalf("expected stock unchanged at 100, got %s", item.CurrentQuantity.String())
	}
	if count, err := model.Query[models.InventoryMovement]().WhereEq("inventory_item_id", item.ID).Count(ctx); err != nil || count != 0 {
		t.Fatalf("expected 0 inventory movements after denied calls, got count=%d err=%v", count, err)
	}

	// Operator CAN record a usage movement.
	if _, err := inventory.RecordMovement(ctx, &team, &item, &operator, inventory.RecordMovementInput{
		FarmID:       &farm.ID,
		MovementType: enums.InventoryMovementTypeUsage,
		Quantity:     numeric.FromInt(5),
		MovementDate: &today,
	}); err != nil {
		t.Fatalf("expected operator usage movement to succeed, got %v", err)
	}
	client.Refresh(&item)
	if item.CurrentQuantity.Cmp(numeric.FromInt(95)) != 0 {
		t.Fatalf("expected stock 95 after operator usage, got %s", item.CurrentQuantity.String())
	}

	// Owner CAN record a purchase movement.
	if _, err := inventory.RecordMovement(ctx, &team, &item, &owner, inventory.RecordMovementInput{
		FarmID:       &farm.ID,
		MovementType: enums.InventoryMovementTypePurchase,
		Quantity:     numeric.FromInt(10),
		MovementDate: &today,
	}); err != nil {
		t.Fatalf("expected owner purchase movement to succeed, got %v", err)
	}
	client.Refresh(&item)
	if item.CurrentQuantity.Cmp(numeric.FromInt(105)) != 0 {
		t.Fatalf("expected stock 105 after owner purchase, got %s", item.CurrentQuantity.String())
	}
}

func TestPR211QueuedWorkWakesProductionWorker(t *testing.T) {
	t.Run("report export emits wake header with faked queue", func(t *testing.T) {
		client := tests.New(t, laraveltest.FakeDisk(media.PrivateDisk))
		q := queuetest.New(client)

		owner := client.Create(factories.User)
		team := client.Find[models.Team](*owner.CurrentTeamID)
		farm := client.Create(factories.Farm, func(f *models.Farm) {
			f.TeamID = team.ID
		})

		res := client.ActingAs(&owner).WithoutRedirects().Post(
			middleware.TeamPath(team.Slug, "field-diary/exports"),
			url.Values{
				"farm_id":      {itoa64Test(farm.ID)},
				"period_start": {"2026-12-01"},
				"period_end":   {"2026-12-31"},
			},
		)
		res.AssertRedirect(middleware.TeamPath(team.Slug, "field-diary/exports"))
		res.AssertHeader(middleware.WakeQueueHeader, "1")
		if len(q.Pushed[jobs.GenerateReport]()) != 1 {
			t.Fatalf("expected 1 GenerateReport job dispatched, got %d", len(q.Pushed[jobs.GenerateReport]()))
		}
	})

	t.Run("database queue listener wakes on jobs insert and ignores non-queue tables and rollbacks", func(t *testing.T) {
		client := tests.New(t, laraveltest.FakeDisk(media.PrivateDisk), laraveltest.Env(map[string]string{
			"QUEUE_CONNECTION": "database",
		}))
		ctx := client.Context()

		// Direct listener test: non-queue insert does not set header; queue insert does.
		listener := middleware.NewQueueInsertListener(func() string { return "jobs" })
		mw := middleware.SignalQueuedWork{}
		makeReq := func() *web.Request {
			req, err := http.NewRequest(http.MethodPost, "/test", nil)
			if err != nil {
				t.Fatalf("new request: %v", err)
			}
			return web.NewRequest(req).WithContext(ctx)
		}

		noWakeRes := mw.Handle(makeReq(), func(r *web.Request) *web.Response {
			listener(r.Context(), db.ExecutedQuery{SQL: `insert into "farms" ("name") values (?)`})
			return web.JSON(map[string]string{"ok": "1"})
		})
		if got := noWakeRes.Header.Get(middleware.WakeQueueHeader); got != "" {
			t.Fatalf("expected no wake header for non-queue insert, got %q", got)
		}

		for _, sqlText := range []string{
			`insert into "jobs" ("queue", "payload") values (?, ?)`,
			`INSERT INTO "public"."jobs" (queue, payload) VALUES ($1, $2)`,
			`insert or ignore into ` + "`jobs`" + ` (queue) values (?)`,
		} {
			wakeRes := mw.Handle(makeReq(), func(r *web.Request) *web.Response {
				listener(r.Context(), db.ExecutedQuery{SQL: sqlText})
				return web.JSON(map[string]string{"ok": "1"})
			})
			if got := wakeRes.Header.Get(middleware.WakeQueueHeader); got != "1" {
				t.Fatalf("expected wake header 1 for SQL %q, got %q", sqlText, got)
			}
		}

		// Rolled-back transaction must NOT emit the wake header.
		rollbackRes := mw.Handle(makeReq(), func(r *web.Request) *web.Response {
			_ = db.Transaction(r.Context(), func(txCtx context.Context) error {
				middleware.SignalQueuedWorkAfterCommit(txCtx)
				return errors.New("force rollback")
			})
			return web.JSON(map[string]string{"ok": "1"})
		})
		if got := rollbackRes.Header.Get(middleware.WakeQueueHeader); got != "" {
			t.Fatalf("expected no wake header after rollback, got %q", got)
		}

		// End-to-end DB queue requests emit X-Farmwell-Wake-Queue: 1 and enqueue rows in jobs.
		owner := client.Create(factories.User)
		team := client.Find[models.Team](*owner.CurrentTeamID)
		farm := client.Create(factories.Farm, func(f *models.Farm) {
			f.TeamID = team.ID
		})

		exportRes := client.ActingAs(&owner).WithoutRedirects().Post(
			middleware.TeamPath(team.Slug, "field-diary/exports"),
			url.Values{
				"farm_id":      {itoa64Test(farm.ID)},
				"period_start": {"2026-12-01"},
				"period_end":   {"2026-12-31"},
			},
		)
		exportRes.AssertRedirect(middleware.TeamPath(team.Slug, "field-diary/exports"))
		exportRes.AssertHeader(middleware.WakeQueueHeader, "1")

		jobsAfterExport, err := db.Table("jobs").Count(ctx)
		if err != nil || jobsAfterExport < 1 {
			t.Fatalf("expected queued job row after export, count=%d err=%v", jobsAfterExport, err)
		}

		resetRes := client.WithoutRedirects().Post(
			"/forgot-password",
			url.Values{"email": {*owner.Email}},
		)
		resetRes.AssertHeader(middleware.WakeQueueHeader, "1")

		jobsAfterReset, err := db.Table("jobs").Count(ctx)
		if err != nil || jobsAfterReset <= jobsAfterExport {
			t.Fatalf("expected additional queued job row after forgot-password, before=%d after=%d err=%v", jobsAfterExport, jobsAfterReset, err)
		}
	})
}

func TestPR211EnforcesInvestorApprovalWhenSavingFundingPhases(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	fake := aitest.New(client).PreventStrayPrompts()

	owner := client.Create(factories.User)
	team := client.Find[models.Team](*owner.CurrentTeamID)
	aiToolsSetPlan(t, client, team, enums.WorkspacePlanInvestor)

	admin := client.Create(factories.User)
	aiToolsAttachMember(t, client, team, admin, enums.TeamRoleAdmin)
	if err := teamactions.SyncMembership(ctx, &admin, &team, enums.TeamRoleAdmin); err != nil {
		t.Fatalf("sync admin role: %v", err)
	}

	investor := client.Create(factories.User)
	aiToolsAttachMember(t, client, team, investor, enums.TeamRoleInvestor)
	if err := teamactions.SyncMembership(ctx, &investor, &team, enums.TeamRoleInvestor); err != nil {
		t.Fatalf("sync investor role: %v", err)
	}

	farm := client.Create(factories.Farm, func(f *models.Farm) {
		f.TeamID = team.ID
	})
	ag := client.Create(factories.InvestorAgreement.For(team).For(farm).For(investor, "investor").For(owner, "created_by"), func(a *models.InvestorAgreement) {
		a.Status = enums.InvestorAgreementStatusActive.String()
	})

	// Foreign team agreement for cross-team scoping check.
	otherOwner := client.Create(factories.User)
	otherTeam := client.Find[models.Team](*otherOwner.CurrentTeamID)
	otherFarm := client.Create(factories.Farm, func(f *models.Farm) {
		f.TeamID = otherTeam.ID
	})
	otherAg := client.Create(factories.InvestorAgreement.For(otherTeam).For(otherFarm).For(investor, "investor").For(otherOwner, "created_by"), func(a *models.InvestorAgreement) {
		a.Status = enums.InvestorAgreementStatusActive.String()
	})

	today := date.Today(ctx)
	adminCatalog, err := tools.NewWorkspaceToolCatalog().For(ctx, team, admin, []string{"finance", "investors"}, false)
	if err != nil {
		t.Fatalf("admin catalog: %v", err)
	}
	saveTool := pr211FindTool(t, adminCatalog, "SaveFundingPhaseTool")

	illegalToolCases := []struct {
		name string
		args map[string]any
	}{
		{
			name: "approved status on linked phase",
			args: map[string]any{
				"farm_id": farm.ID, "investor_agreement_id": ag.ID,
				"name": "Illegal Approved", "status": "approved", "approved_amount": "5000.00",
			},
		},
		{
			name: "released_externally status on linked phase",
			args: map[string]any{
				"farm_id": farm.ID, "investor_agreement_id": ag.ID,
				"name": "Illegal Released", "status": "released_externally",
				"externally_released_amount": "5000.00", "released_on": today.String(),
			},
		},
		{
			name: "draft status on linked phase",
			args: map[string]any{
				"farm_id": farm.ID, "investor_agreement_id": ag.ID,
				"name": "Illegal Draft", "status": "draft", "requested_amount": "5000.00",
			},
		},
		{
			name: "requested status with non-zero approved amount",
			args: map[string]any{
				"farm_id": farm.ID, "investor_agreement_id": ag.ID,
				"name": "Illegal PreApproved", "status": "requested",
				"requested_amount": "5000.00", "approved_amount": "1000.00",
			},
		},
		{
			name: "foreign team investor agreement",
			args: map[string]any{
				"farm_id": farm.ID, "investor_agreement_id": otherAg.ID,
				"name": "Foreign Ag", "status": "requested", "requested_amount": "5000.00",
			},
		},
	}

	for _, tc := range illegalToolCases {
		_, out := aiToolsRunApprovedWrite(t, client, fake, saveTool, tc.args)
		if out["error"] == nil {
			t.Fatalf("expected SaveFundingPhaseTool to reject %s, got %#v", tc.name, out)
		}
	}

	// Direct action calls must also reject illegal linked phases and foreign agreements.
	if _, err := finance.CreateFundingPhase(ctx, team, admin, finance.CreateFundingPhaseInput{
		FarmID:               farm.ID,
		InvestorAgreementID:  &ag.ID,
		Name:                 "Direct Approved",
		Status:               enums.FundingPhaseStatusApproved.String(),
		RequestedAmountMinor: 500_000,
		ApprovedAmountMinor:  500_000,
	}); err == nil {
		t.Fatal("expected direct CreateFundingPhase to reject linked approved phase")
	}
	if _, err := finance.CreateFundingPhase(ctx, team, admin, finance.CreateFundingPhaseInput{
		FarmID:               farm.ID,
		InvestorAgreementID:  &otherAg.ID,
		Name:                 "Direct Foreign Ag",
		Status:               enums.FundingPhaseStatusRequested.String(),
		RequestedAmountMinor: 500_000,
	}); err == nil {
		t.Fatal("expected direct CreateFundingPhase to reject foreign agreement")
	}

	if count, err := model.Query[models.FundingPhase]().WhereEq("team_id", team.ID).Count(ctx); err != nil || count != 0 {
		t.Fatalf("expected 0 funding phases after rejected calls, got count=%d err=%v", count, err)
	}
	if count, err := model.Query[models.ApprovalRequest]().WhereEq("team_id", team.ID).Count(ctx); err != nil || count != 0 {
		t.Fatalf("expected 0 approval requests after rejected calls, got count=%d err=%v", count, err)
	}

	// Valid agreement-linked requested phase succeeds and auto-creates a pending approval request.
	_, reqOut := aiToolsRunApprovedWrite(t, client, fake, saveTool, map[string]any{
		"farm_id": farm.ID, "investor_agreement_id": ag.ID,
		"name": "Valid Request", "status": "requested", "requested_amount": "5000.00",
	})
	if reqOut["error"] != nil {
		t.Fatalf("expected valid linked requested phase to succeed, got %#v", reqOut)
	}
	reqPhase, err := model.Query[models.FundingPhase]().WhereEq("team_id", team.ID).WhereEq("name", "Valid Request").First(ctx)
	if err != nil {
		t.Fatalf("find valid requested phase: %v", err)
	}
	if reqPhase.Status != enums.FundingPhaseStatusRequested.String() || reqPhase.ApprovedAmountMinor != 0 || reqPhase.ExternallyReleasedAmountMinor != 0 {
		t.Fatalf("unexpected valid requested phase state: %+v", reqPhase)
	}
	approvalCount, err := model.Query[models.ApprovalRequest]().
		WhereEq("team_id", team.ID).
		WhereEq("subject_type", model.MorphName[models.FundingPhase]()).
		WhereEq("subject_id", reqPhase.ID).
		WhereEq("status", enums.ApprovalRequestStatusPending.String()).
		Count(ctx)
	if err != nil || approvalCount != 1 {
		t.Fatalf("expected 1 pending approval request for valid linked phase, got count=%d err=%v", approvalCount, err)
	}

	// Non-linked draft phase still succeeds via SaveFundingPhaseTool.
	_, draftOut := aiToolsRunApprovedWrite(t, client, fake, saveTool, map[string]any{
		"farm_id": farm.ID, "name": "Unlinked Draft", "status": "draft", "planned_amount": "2000.00",
	})
	if draftOut["error"] != nil {
		t.Fatalf("expected unlinked draft phase to succeed, got %#v", draftOut)
	}
}

func TestPR211EnforcesInvestorPlanGatesInAssistantAndActions(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	fake := aitest.New(client).PreventStrayPrompts()

	owner := client.Create(factories.User)
	proTeam := client.Find[models.Team](*owner.CurrentTeamID)
	aiToolsSetPlan(t, client, proTeam, enums.WorkspacePlanPro)

	member := client.Create(factories.User)
	aiToolsAttachMember(t, client, proTeam, member, enums.TeamRoleMember)
	if err := teamactions.SyncMembership(ctx, &member, &proTeam, enums.TeamRoleMember); err != nil {
		t.Fatalf("sync member role: %v", err)
	}

	inviteeEmail := "pro-investor-blocked@example.com"
	invitee := client.Create(factories.User, func(u *models.User) {
		u.Email = &inviteeEmail
	})

	farm := client.Create(factories.Farm, func(f *models.Farm) {
		f.TeamID = proTeam.ID
	})

	proCatalog, err := tools.NewWorkspaceToolCatalog().For(ctx, proTeam, owner, []string{"general", "investors"}, false)
	if err != nil {
		t.Fatalf("pro catalog: %v", err)
	}
	createAgreementTool := pr211FindTool(t, proCatalog, "CreateInvestorAgreementTool")
	inviteTool := pr211FindTool(t, proCatalog, "InviteWorkspaceMemberTool")
	updateRoleTool := pr211FindTool(t, proCatalog, "UpdateWorkspaceMemberRoleTool")
	transparencyTool := pr211FindTool(t, proCatalog, "UpdateInvestorTransparencyTool")

	// Pro plan rejects CreateInvestorAgreementTool and direct CreateInvestorAgreement.
	_, agOut := aiToolsRunApprovedWrite(t, client, fake, createAgreementTool, map[string]any{
		"investor_id":                      invitee.ID,
		"farm_id":                          farm.ID,
		"title":                            "Blocked Pro Agreement",
		"amount_committed":                 "10000.00",
		"investor_profit_share_percentage": 40,
		"farm_profit_share_percentage":     60,
	})
	if agOut["error"] == nil {
		t.Fatalf("expected CreateInvestorAgreementTool rejected on Pro plan, got %#v", agOut)
	}
	if _, err := investors.CreateInvestorAgreement(ctx, proTeam, owner, investors.CreateAgreementInput{
		InvestorID:                    invitee.ID,
		FarmID:                        farm.ID,
		Title:                         "Blocked Direct Agreement",
		AmountCommittedMinor:          1_000_000,
		InvestorProfitSharePercentage: 40,
		FarmProfitSharePercentage:     60,
		Currency:                      "NGN",
	}, nil, nil); !errors.Is(err, investors.ErrForbidden) {
		t.Fatalf("expected ErrForbidden from CreateInvestorAgreement on Pro plan, got %v", err)
	}

	// Pro plan rejects InviteWorkspaceMemberTool and direct CreateTeamInvitation for investor role.
	_, invOut := aiToolsRunApprovedWrite(t, client, fake, inviteTool, map[string]any{
		"email": inviteeEmail,
		"role":  enums.TeamRoleInvestor.String(),
	})
	if invOut["error"] == nil {
		t.Fatalf("expected InviteWorkspaceMemberTool rejected for investor on Pro plan, got %#v", invOut)
	}
	if _, err := teamactions.CreateTeamInvitation(ctx, &proTeam, &owner, teamactions.CreateInvitationInput{
		Email: &inviteeEmail,
		Role:  enums.TeamRoleInvestor,
	}); err == nil {
		t.Fatal("expected direct CreateTeamInvitation rejected for investor on Pro plan")
	}

	// Pro plan still allows inviting a regular member through the assistant tool.
	_, memberInvOut := aiToolsRunApprovedWrite(t, client, fake, inviteTool, map[string]any{
		"email": "pro-member-ok@example.com",
		"role":  enums.TeamRoleMember.String(),
	})
	if memberInvOut["error"] != nil {
		t.Fatalf("expected InviteWorkspaceMemberTool allowed for member on Pro plan, got %#v", memberInvOut)
	}

	// Pre-existing investor invitation cannot be accepted after downgrade / on Pro plan.
	preInv := client.Create(
		factories.TeamInvitation.For(proTeam).For(owner, "inviter").State(factories.ExpiresIn(24*time.Hour)),
		func(i *models.TeamInvitation) {
			i.Email = &inviteeEmail
			i.Role = enums.TeamRoleInvestor.String()
		},
	)
	if err := teamactions.AcceptTeamInvitation(ctx, &preInv, &invitee); err == nil {
		t.Fatal("expected AcceptTeamInvitation rejected for investor invitation on Pro plan")
	}
	client.ActingAs(&invitee).WithoutRedirects().
		Get("/invitations/" + preInv.Code + "/accept").
		AssertInvalid("invitation")

	// Pro plan rejects promoting an existing member to investor via tool or HTTP.
	_, roleOut := aiToolsRunApprovedWrite(t, client, fake, updateRoleTool, map[string]any{
		"member_id": member.ID,
		"role":      enums.TeamRoleInvestor.String(),
	})
	if roleOut["error"] == nil {
		t.Fatalf("expected UpdateWorkspaceMemberRoleTool rejected for investor on Pro plan, got %#v", roleOut)
	}
	client.ActingAs(&owner).WithoutRedirects().
		Patch("/settings/teams/"+proTeam.Slug+"/members/"+strconv.FormatInt(member.ID, 10), url.Values{
			"role": {enums.TeamRoleInvestor.String()},
		}).
		AssertInvalid("role")

	// Pro plan rejects enabling investor_mode via tool or direct action.
	_, transOut := aiToolsRunApprovedWrite(t, client, fake, transparencyTool, map[string]any{
		"value": map[string]any{"enabled": true},
	})
	if transOut["error"] == nil {
		t.Fatalf("expected UpdateInvestorTransparencyTool rejected on Pro plan, got %#v", transOut)
	}
	if _, err := teamactions.UpdateTeamSetting(ctx, &proTeam, &owner, teamactions.InvestorModeSettingGroup, teamactions.InvestorModeSettingKey, map[string]any{"enabled": true}, nil); err == nil {
		t.Fatal("expected UpdateTeamSetting rejected when enabling investor_mode on Pro plan")
	}

	if count, err := model.Query[models.InvestorAgreement]().WhereEq("team_id", proTeam.ID).Count(ctx); err != nil || count != 0 {
		t.Fatalf("expected 0 agreements on Pro plan, got count=%d err=%v", count, err)
	}
	if count, err := model.Query[models.Membership]().WhereEq("team_id", proTeam.ID).WhereEq("role", enums.TeamRoleInvestor.String()).Count(ctx); err != nil || count != 0 {
		t.Fatalf("expected 0 investor memberships on Pro plan, got count=%d err=%v", count, err)
	}
	if mode, err := teamactions.ResolveInvestorMode(ctx, &proTeam); err != nil || mode {
		t.Fatalf("expected investor_mode false on Pro plan, got mode=%v err=%v", mode, err)
	}

	// Downgrade after building catalog must also be blocked (fresh DB plan check, ignoring stale Settings).
	invOwner := client.Create(factories.User)
	invTeam := client.Find[models.Team](*invOwner.CurrentTeamID)
	aiToolsSetPlan(t, client, invTeam, enums.WorkspacePlanInvestor)
	invUser := client.Create(factories.User)
	aiToolsAttachMember(t, client, invTeam, invUser, enums.TeamRoleInvestor)
	if err := teamactions.SyncMembership(ctx, &invUser, &invTeam, enums.TeamRoleInvestor); err != nil {
		t.Fatalf("sync investor role: %v", err)
	}
	invFarm := client.Create(factories.Farm, func(f *models.Farm) {
		f.TeamID = invTeam.ID
	})
	// Preload Settings on invTeam while on Investor plan to simulate stale cached Settings.
	staleTeam, err := model.Query[models.Team]().With("settings").WhereEq("id", invTeam.ID).First(ctx)
	if err != nil {
		t.Fatalf("load stale team: %v", err)
	}
	staleCatalog, err := tools.NewWorkspaceToolCatalog().For(ctx, staleTeam, invOwner, []string{"general", "investors"}, false)
	if err != nil {
		t.Fatalf("stale catalog: %v", err)
	}
	staleCreateAgreement := pr211FindTool(t, staleCatalog, "CreateInvestorAgreementTool")
	staleInvite := pr211FindTool(t, staleCatalog, "InviteWorkspaceMemberTool")

	// Downgrade DB plan to Pro without refreshing staleTeam.
	aiToolsSetPlan(t, client, invTeam, enums.WorkspacePlanPro)
	_, downgradeAgOut := aiToolsRunApprovedWrite(t, client, fake, staleCreateAgreement, map[string]any{
		"investor_id":                      invUser.ID,
		"farm_id":                          invFarm.ID,
		"title":                            "Post-Downgrade Blocked",
		"amount_committed":                 "10000.00",
		"investor_profit_share_percentage": 40,
		"farm_profit_share_percentage":     60,
	})
	if downgradeAgOut["error"] == nil {
		t.Fatalf("expected post-downgrade CreateInvestorAgreementTool rejected, got %#v", downgradeAgOut)
	}
	_, downgradeInvOut := aiToolsRunApprovedWrite(t, client, fake, staleInvite, map[string]any{
		"email": "post-downgrade-investor@example.com",
		"role":  enums.TeamRoleInvestor.String(),
	})
	if downgradeInvOut["error"] == nil {
		t.Fatalf("expected post-downgrade InviteWorkspaceMemberTool rejected, got %#v", downgradeInvOut)
	}

	// Investor plan allows creating agreements, inviting investors, and enabling transparency mode.
	aiToolsSetPlan(t, client, invTeam, enums.WorkspacePlanInvestor)
	_, okAgOut := aiToolsRunApprovedWrite(t, client, fake, staleCreateAgreement, map[string]any{
		"investor_id":                      invUser.ID,
		"farm_id":                          invFarm.ID,
		"title":                            "Pilot Agreement",
		"amount_committed":                 "10000.00",
		"investor_profit_share_percentage": 40,
		"farm_profit_share_percentage":     60,
	})
	if okAgOut["error"] != nil {
		t.Fatalf("expected CreateInvestorAgreementTool allowed on Investor plan, got %#v", okAgOut)
	}
	_, okInvOut := aiToolsRunApprovedWrite(t, client, fake, staleInvite, map[string]any{
		"email": "investor-allowed@example.com",
		"role":  enums.TeamRoleInvestor.String(),
	})
	if okInvOut["error"] != nil {
		t.Fatalf("expected InviteWorkspaceMemberTool allowed for investor on Investor plan, got %#v", okInvOut)
	}
	invTransTool := pr211FindTool(t, staleCatalog, "UpdateInvestorTransparencyTool")
	_, okTransOut := aiToolsRunApprovedWrite(t, client, fake, invTransTool, map[string]any{
		"value": map[string]any{"enabled": true},
	})
	if okTransOut["error"] != nil {
		t.Fatalf("expected UpdateInvestorTransparencyTool allowed on Investor plan, got %#v", okTransOut)
	}
}

func TestPR211DatabaseSessionRetentionAndCookieLifetime(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{
		"SESSION_DRIVER":   "database",
		"SESSION_LIFETIME": "120",
	}))
	ctx := client.Context()
	sessionCfg := config.From(ctx).Session
	authMaxAge := int(middleware.DefaultAuthenticatedSessionLifetime / time.Second)
	guestMaxAge := int(120 * time.Minute / time.Second)

	cookieByName := func(header http.Header, name string) *http.Cookie {
		for _, c := range (&http.Response{Header: header}).Cookies() {
			if c.Name == name {
				return c
			}
		}
		return nil
	}

	// Guest requests keep the standard idle cookie lifetime.
	guestRes := client.Get("/login?method=email").AssertOK()
	guestCookie := cookieByName(guestRes.Header, sessionCfg.Cookie)
	if guestCookie == nil {
		t.Fatalf("expected guest session cookie %q", sessionCfg.Cookie)
	}
	if guestCookie.MaxAge > guestMaxAge {
		t.Fatalf("expected guest cookie MaxAge <= %d, got %d", guestMaxAge, guestCookie.MaxAge)
	}

	// Sign in via POST /login with remember omitted/false so database session retention is exercised.
	userEmail := "session-retention@example.com"
	user := client.Create(factories.User, func(u *models.User) {
		u.Email = &userEmail
	})
	loginRes := client.WithoutRedirects().Post("/login", url.Values{
		"email":    {userEmail},
		"password": {"password"},
	})
	if loginRes.Status != http.StatusFound && loginRes.Status != http.StatusSeeOther && loginRes.Status != http.StatusOK {
		t.Fatalf("expected login success, got status %d", loginRes.Status)
	}

	authCookie := cookieByName(loginRes.Header, sessionCfg.Cookie)
	xsrfCookie := cookieByName(loginRes.Header, "XSRF-TOKEN")
	if authCookie == nil || authCookie.MaxAge != authMaxAge {
		t.Fatalf("expected authenticated session cookie MaxAge=%d, got %+v", authMaxAge, authCookie)
	}
	if xsrfCookie == nil || xsrfCookie.MaxAge != authMaxAge {
		t.Fatalf("expected authenticated XSRF-TOKEN cookie MaxAge=%d, got %+v", authMaxAge, xsrfCookie)
	}

	type sessionRow struct {
		ID           string
		UserID       *int64
		LastActivity time.Time
	}
	authRows, err := db.Table("sessions").Select("id", "user_id", "last_activity").Where("user_id", "=", user.ID).Get[sessionRow](ctx)
	if err != nil || len(authRows) != 1 || authRows[0].UserID == nil || *authRows[0].UserID != user.ID {
		t.Fatalf("expected 1 authenticated session row for user %d, got rows=%+v err=%v", user.ID, authRows, err)
	}
	authSessionID := authRows[0].ID

	store := middleware.NewAuthenticatedDatabaseSessionStore("sessions", "", 120*time.Minute, middleware.DefaultAuthenticatedSessionLifetime)

	// Insert an expired guest session, a second session for the same user, and another user's session.
	otherUser := client.Create(factories.User)
	expiredGuestID := session.NewID()
	otherDeviceID := session.NewID()
	otherUserSessionID := session.NewID()
	now := date.Now(ctx)
	if err := store.Write(ctx, expiredGuestID, []byte(`{"guest":true}`), session.Write{}); err != nil {
		t.Fatalf("write expired guest session: %v", err)
	}
	if err := store.Write(ctx, otherDeviceID, []byte(`{"device":2}`), session.Write{UserID: strconv.FormatInt(user.ID, 10)}); err != nil {
		t.Fatalf("write second device session: %v", err)
	}
	if err := store.Write(ctx, otherUserSessionID, []byte(`{"other":true}`), session.Write{UserID: strconv.FormatInt(otherUser.ID, 10)}); err != nil {
		t.Fatalf("write other user session: %v", err)
	}

	// Age both guest and authenticated sessions past the 120-minute idle limit (3 hours ago).
	threeHoursAgo := now.Add(-3 * time.Hour)
	if _, err := db.Table("sessions").Where("id", "=", expiredGuestID).Update(ctx, db.Values{"last_activity": threeHoursAgo}); err != nil {
		t.Fatalf("age guest session: %v", err)
	}
	if _, err := db.Table("sessions").Where("id", "=", authSessionID).Update(ctx, db.Values{"last_activity": threeHoursAgo}); err != nil {
		t.Fatalf("age auth session: %v", err)
	}

	if err := store.CollectGarbage(ctx); err != nil {
		t.Fatalf("CollectGarbage: %v", err)
	}
	if payload, err := store.Read(ctx, expiredGuestID); err != nil || payload != nil {
		t.Fatalf("expected expired guest session deleted/unreadable, got payload=%q err=%v", payload, err)
	}
	if payload, err := store.Read(ctx, authSessionID); err != nil || payload == nil {
		t.Fatalf("expected authenticated session to survive 3h idle limit and GC, got payload=%q err=%v", payload, err)
	}

	// Browser cookie (without ActingAs) remains authenticated after 3h idle on the team dashboard.
	userTeam := client.Find[models.Team](*user.CurrentTeamID)
	dashboardPath := "/" + userTeam.Slug + "/dashboard"
	dashRes := client.WithoutRedirects().Get(dashboardPath)
	if dashRes.Status != http.StatusOK {
		t.Fatalf("expected authenticated session to access %s past guest idle limit, got status=%d location=%q", dashboardPath, dashRes.Status, dashRes.Header.Get("Location"))
	}

	// DestroyOthers removes only the same user's other device session.
	if err := store.DestroyOthers(ctx, strconv.FormatInt(user.ID, 10), authSessionID); err != nil {
		t.Fatalf("DestroyOthers: %v", err)
	}
	if payload, err := store.Read(ctx, otherDeviceID); err != nil || payload != nil {
		t.Fatalf("expected other device session removed, got payload=%q err=%v", payload, err)
	}
	if payload, err := store.Read(ctx, authSessionID); err != nil || payload == nil {
		t.Fatalf("expected current session retained after DestroyOthers, got payload=%q err=%v", payload, err)
	}
	if payload, err := store.Read(ctx, otherUserSessionID); err != nil || payload == nil {
		t.Fatalf("expected other user session retained after DestroyOthers, got payload=%q err=%v", payload, err)
	}

	// Aging the authenticated session past 30 days expires it and allows GC to delete it.
	thirtyOneDaysAgo := date.Now(ctx).Add(-31 * 24 * time.Hour)
	if _, err := db.Table("sessions").Where("id", "=", authSessionID).Update(ctx, db.Values{"last_activity": thirtyOneDaysAgo}); err != nil {
		t.Fatalf("age auth session past 30d: %v", err)
	}
	if payload, err := store.Read(ctx, authSessionID); err != nil || payload != nil {
		t.Fatalf("expected 31-day-old authenticated session expired, got payload=%q err=%v", payload, err)
	}
	expiredRes := client.WithoutRedirects().Get(dashboardPath)
	if loc := expiredRes.Header.Get("Location"); !strings.Contains(loc, "/login") {
		t.Fatalf("expected 31-day-old session redirected to /login, got status=%d location=%q", expiredRes.Status, loc)
	}
	if err := store.CollectGarbage(ctx); err != nil {
		t.Fatalf("CollectGarbage after 31d: %v", err)
	}
	if exists, err := db.Table("sessions").Where("id", "=", authSessionID).Exists(ctx); err != nil || exists {
		t.Fatalf("expected 31-day-old authenticated session deleted by GC, exists=%v err=%v", exists, err)
	}
}

func TestPR211EnforcesProductionPasswordPolicyAcrossAuthAndSettings(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{
		"APP_ENV": "production",
		"APP_URL": "http://example.com",
	}))
	emails := mailtest.New(client)

	// Registration and reset pages expose the production passwordRules attribute.
	authInertiaGet(client, "/register").
		AssertOK().
		AssertJSONPath("component", "auth/Register").
		AssertJSONPath("props.passwordRules", "min:12; required: lower; required: upper; required: digit; required: special;")
	authInertiaGet(client, "/reset-password/sample-token?email=test%40example.com").
		AssertOK().
		AssertJSONPath("component", "auth/ResetPassword").
		AssertJSONPath("props.passwordRules", "min:12; required: lower; required: upper; required: digit; required: special;")

	// Registration enforces production complexity rules.
	for _, weak := range []string{"password", "alllowercasepw"} {
		client.Post("/register", url.Values{
			"name":                  {"Policy User"},
			"email":                 {"policy-user@example.com"},
			"password":              {weak},
			"password_confirmation": {weak},
		}).AssertInvalid("password")
	}
	client.Post("/register", url.Values{
		"name":                  {"Policy User"},
		"email":                 {"policy-user@example.com"},
		"password":              {"StrongPass123!"},
		"password_confirmation": {"StrongPass123!"},
	}).AssertValid()

	user, err := model.Query[models.User]().WhereEq("email", "policy-user@example.com").First(client.Context())
	if err != nil {
		t.Fatalf("find registered user: %v", err)
	}

	// Reset password enforces production complexity rules (guest flow).
	client.Post("/logout", nil)
	client.Post("/forgot-password", url.Values{"email": {*user.Email}})
	sent := emails.Queued[auth.ResetPasswordEmail]()
	if len(sent) != 1 {
		t.Fatalf("queued %d reset emails, want 1", len(sent))
	}
	link, err := url.Parse(sent[0].Mailable.URL)
	if err != nil {
		t.Fatalf("parse reset link: %v", err)
	}
	token := strings.TrimPrefix(link.Path, "/reset-password/")

	client.Post("/reset-password", url.Values{
		"token":                 {token},
		"email":                 {*user.Email},
		"password":              {"password"},
		"password_confirmation": {"password"},
	}).AssertInvalid("password")

	client.Post("/reset-password", url.Values{
		"token":                 {token},
		"email":                 {*user.Email},
		"password":              {"ResetPass456!"},
		"password_confirmation": {"ResetPass456!"},
	}).AssertRedirect("/login?method=email")

	client.Refresh(&user)
	if !hash.Check("ResetPass456!", user.Password) {
		t.Fatal("expected password updated to ResetPass456!")
	}

	// Settings password update enforces the same production policy.
	nowVerified := date.Now(client.Context()).UTC()
	if err := model.Update(client.Context(), &user, db.Values{"email_verified_at": nowVerified}); err != nil {
		t.Fatalf("mark user email verified: %v", err)
	}
	client.Refresh(&user)
	client.ActingAs(&user).Put("/settings/password", url.Values{
		"current_password":      {"ResetPass456!"},
		"password":              {"password"},
		"password_confirmation": {"password"},
	}).AssertInvalid("password")

	client.ActingAs(&user).Put("/settings/password", url.Values{
		"current_password":      {"ResetPass456!"},
		"password":              {"UpdatedPass789!"},
		"password_confirmation": {"UpdatedPass789!"},
	}).AssertValid()

	client.Refresh(&user)
	if !hash.Check("UpdatedPass789!", user.Password) {
		t.Fatal("expected password updated to UpdatedPass789!")
	}
}

func TestPR211ScopesCrossTenantRelationsInActionsAndAssistantTools(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	fake := aitest.New(client).PreventStrayPrompts()
	today := date.Today(ctx)

	// Workspace A (attacker's team on Investor plan).
	ownerA := client.Create(factories.User)
	teamA := client.Find[models.Team](*ownerA.CurrentTeamID)
	aiToolsSetPlan(t, client, teamA, enums.WorkspacePlanInvestor)
	invA := client.Create(factories.User)
	aiToolsAttachMember(t, client, teamA, invA, enums.TeamRoleInvestor)
	farmA := client.Create(factories.Farm, func(f *models.Farm) { f.TeamID = teamA.ID })
	unitA := client.Create(factories.ProductionUnit.For(teamA).For(farmA))
	commodityA := client.Create(factories.Commodity.For(teamA))
	cycleA := client.Create(factories.ProductionCycle.For(teamA).For(farmA))
	itemA := client.Create(factories.InventoryItem.For(teamA).For(farmA))
	catA := client.Create(factories.ExpenseCategory.For(teamA))
	if _, err := model.Sync(ctx, &cycleA, "production_units", []int64{unitA.ID}); err != nil {
		t.Fatalf("seed cycleA unit: %v", err)
	}

	// Workspace B (victim's isolated team).
	ownerB := client.Create(factories.User)
	teamB := client.Find[models.Team](*ownerB.CurrentTeamID)
	aiToolsSetPlan(t, client, teamB, enums.WorkspacePlanInvestor)
	invB := client.Create(factories.User)
	aiToolsAttachMember(t, client, teamB, invB, enums.TeamRoleInvestor)
	farmB := client.Create(factories.Farm, func(f *models.Farm) { f.TeamID = teamB.ID })
	unitB := client.Create(factories.ProductionUnit.For(teamB).For(farmB))
	commodityB := client.Create(factories.Commodity.For(teamB))
	cycleB := client.Create(factories.ProductionCycle.For(teamB).For(farmB))
	itemB := client.Create(factories.InventoryItem.For(teamB).For(farmB))
	catB := client.Create(factories.ExpenseCategory.For(teamB))
	agreementB := client.Create(factories.InvestorAgreement.For(teamB).For(farmB).For(invB, "investor").For(ownerB, "created_by"))

	// Build catalog for ownerA on teamA.
	catalogA, err := tools.NewWorkspaceToolCatalog().For(ctx, teamA, ownerA, []string{"field_work", "reports", "investors", "harvests"}, false)
	if err != nil {
		t.Fatalf("catalogA: %v", err)
	}
	createCycleTool := pr211FindTool(t, catalogA, "CreateProductionCycleTool")
	updateCycleTool := pr211FindTool(t, catalogA, "UpdateProductionCycleTool")
	summaryTool := pr211FindTool(t, catalogA, "GenerateFarmSummaryTool")
	harvestExportTool := pr211FindTool(t, catalogA, "GenerateHarvestExportTool")

	// CreateProductionCycleTool rejects foreign unitB and commodityB IDs (no cycle or pivot rows created).
	for _, tc := range []struct {
		name string
		args map[string]any
	}{
		{
			name: "foreign production unit",
			args: map[string]any{
				"farm_id":             farmA.ID,
				"name":                "Evil Unit Cycle",
				"farm_type":           enums.FarmTypePoultry.String(),
				"planned_start_on":    today.String(),
				"production_unit_ids": []any{unitB.ID},
			},
		},
		{
			name: "foreign primary_commodity_id",
			args: map[string]any{
				"farm_id":              farmA.ID,
				"name":                 "Evil Primary Commodity Cycle",
				"farm_type":            enums.FarmTypePoultry.String(),
				"planned_start_on":     today.String(),
				"production_unit_ids":  []any{unitA.ID},
				"primary_commodity_id": commodityB.ID,
			},
		},
		{
			name: "foreign commodities array",
			args: map[string]any{
				"farm_id":             farmA.ID,
				"name":                "Evil Commodity Array Cycle",
				"farm_type":           enums.FarmTypePoultry.String(),
				"planned_start_on":    today.String(),
				"production_unit_ids": []any{unitA.ID},
				"commodities":         []any{map[string]any{"id": commodityB.ID, "role": enums.CommodityRolePrimary.String()}},
			},
		},
	} {
		_, out := aiToolsRunApprovedWrite(t, client, fake, createCycleTool, tc.args)
		if out["error"] == nil {
			t.Fatalf("expected CreateProductionCycleTool to reject %s, got %#v", tc.name, out)
		}
	}

	// Direct CreateProductionCycle rejects foreign unitB and commodityB.
	if _, err := farmops.CreateProductionCycle(ctx, teamA, farmA, ownerA, farmops.CreateProductionCycleInput{
		Name:              "Direct Evil Unit",
		FarmType:          enums.FarmTypePoultry.String(),
		PlannedStartOn:    today,
		ProductionUnitIDs: []int64{unitB.ID},
	}); err == nil {
		t.Fatal("expected CreateProductionCycle to reject foreign unitB")
	}
	if _, err := farmops.CreateProductionCycle(ctx, teamA, farmA, ownerA, farmops.CreateProductionCycleInput{
		Name:           "Direct Evil Commodity",
		FarmType:       enums.FarmTypePoultry.String(),
		PlannedStartOn: today,
		Commodities:    []farmops.CycleCommodityInput{{ID: commodityB.ID, Role: enums.CommodityRolePrimary.String()}},
	}); err == nil {
		t.Fatal("expected CreateProductionCycle to reject foreign commodityB")
	}

	if count, err := model.Query[models.ProductionCycle]().WhereEq("team_id", teamA.ID).Count(ctx); err != nil || count != 1 {
		t.Fatalf("expected only seeded cycleA after rejected creates, got count=%d err=%v", count, err)
	}

	// UpdateProductionCycleTool and direct UpdateProductionCycle reject foreign unitB without altering cycleA pivots.
	_, updOut := aiToolsRunApprovedWrite(t, client, fake, updateCycleTool, map[string]any{
		"farm_id":             farmA.ID,
		"production_cycle_id": cycleA.ID,
		"production_unit_ids": []any{unitB.ID},
	})
	if updOut["error"] == nil {
		t.Fatalf("expected UpdateProductionCycleTool to reject foreign unitB, got %#v", updOut)
	}
	if _, err := farmops.UpdateProductionCycle(ctx, teamA, cycleA, ownerA, farmops.UpdateProductionCycleInput{
		SyncUnits:         true,
		ProductionUnitIDs: []int64{unitB.ID},
	}); err == nil {
		t.Fatal("expected UpdateProductionCycle to reject foreign unitB")
	}
	unitIDs, err := db.Table("production_cycle_production_unit").
		WhereEq("production_cycle_id", cycleA.ID).
		Pluck[int64](ctx, "production_unit_id")
	if err != nil || len(unitIDs) != 1 || unitIDs[0] != unitA.ID {
		t.Fatalf("expected cycleA units unchanged [%d], got %v err=%v", unitA.ID, unitIDs, err)
	}

	// Same-team create and update succeed.
	_, okCreateOut := aiToolsRunApprovedWrite(t, client, fake, createCycleTool, map[string]any{
		"farm_id":              farmA.ID,
		"name":                 "Valid Cycle A",
		"farm_type":            enums.FarmTypePoultry.String(),
		"planned_start_on":     today.String(),
		"production_unit_ids":  []any{unitA.ID},
		"primary_commodity_id": commodityA.ID,
	})
	if okCreateOut["error"] != nil {
		t.Fatalf("expected valid CreateProductionCycleTool to succeed, got %#v", okCreateOut)
	}
	_, okUpdOut := aiToolsRunApprovedWrite(t, client, fake, updateCycleTool, map[string]any{
		"farm_id":             farmA.ID,
		"production_cycle_id": cycleA.ID,
		"production_unit_ids": []any{unitA.ID},
	})
	if okUpdOut["error"] != nil {
		t.Fatalf("expected valid UpdateProductionCycleTool to succeed, got %#v", okUpdOut)
	}

	// Sister shared actions reject foreign tenant IDs.
	if _, err := farmops.RecordFarmActivity(ctx, teamA, ownerA, farmops.RecordFarmActivityInput{
		FarmID: farmA.ID, ProductionUnitID: &unitB.ID, ActivityDate: today, ActivityType: "feeding", Description: "Evil unit",
	}); err == nil {
		t.Fatal("expected RecordFarmActivity to reject foreign unitB")
	}
	if _, err := farmops.RecordFarmActivity(ctx, teamA, ownerA, farmops.RecordFarmActivityInput{
		FarmID: farmA.ID, CommodityID: &commodityB.ID, ActivityDate: today, ActivityType: "feeding", Description: "Evil commodity",
	}); err == nil {
		t.Fatal("expected RecordFarmActivity to reject foreign commodityB")
	}
	if _, err := farmops.CreateFarmTask(ctx, teamA, ownerA, farmops.CreateFarmTaskInput{
		FarmID: farmA.ID, ProductionUnitID: &unitB.ID, Title: "Evil task", DueOn: today,
	}); err == nil {
		t.Fatal("expected CreateFarmTask to reject foreign unitB")
	}
	if _, err := farmops.CreateFarmTask(ctx, teamA, ownerA, farmops.CreateFarmTaskInput{
		FarmID: farmA.ID, AssignedToID: &ownerB.ID, Title: "Evil assignee", DueOn: today,
	}); err == nil {
		t.Fatal("expected CreateFarmTask to reject foreign ownerB")
	}
	if _, err := farmops.RecordProductionLog(ctx, teamA, farmA, &cycleA, ownerA, farmops.RecordProductionLogInput{
		ProductionUnitID: &unitB.ID, LogDate: today, Domain: enums.ProductionLogDomainPoultry.String(),
	}); err == nil {
		t.Fatal("expected RecordProductionLog to reject foreign unitB")
	}
	if _, err := farmops.RecordProductionLog(ctx, teamA, farmA, &cycleA, ownerA, farmops.RecordProductionLogInput{
		InventoryItemID: &itemB.ID, LogDate: today, Domain: enums.ProductionLogDomainPoultry.String(),
	}); err == nil {
		t.Fatal("expected RecordProductionLog to reject foreign itemB")
	}
	if _, err := inventory.RecordMovement(ctx, &teamA, &itemA, &ownerA, inventory.RecordMovementInput{
		MovementType: enums.InventoryMovementTypeUsage, Quantity: numeric.FromInt(1), ProductionCycleID: &cycleB.ID,
	}); err == nil {
		t.Fatal("expected inventory.RecordMovement to reject foreign cycleB")
	}
	if _, err := health.CreateEvent(ctx, &teamA, &ownerA, health.CreateEventInput{
		FarmID: farmA.ID, ProductionUnitID: &unitB.ID, EventType: enums.HealthEventTypeVaccination, Title: "Evil unit", ScheduledOn: today,
	}); err == nil {
		t.Fatal("expected health.CreateEvent to reject foreign unitB")
	}
	if _, err := health.CreateEvent(ctx, &teamA, &ownerA, health.CreateEventInput{
		FarmID: farmA.ID, InventoryItemID: &itemB.ID, EventType: enums.HealthEventTypeVaccination, Title: "Evil item", ScheduledOn: today,
	}); err == nil {
		t.Fatal("expected health.CreateEvent to reject foreign itemB")
	}
	if _, err := finance.CreateBudget(ctx, teamA, ownerA, finance.CreateBudgetInput{
		FarmID: farmA.ID, ProductionCycleID: &cycleB.ID, Name: "Evil cycle budget",
	}); err == nil {
		t.Fatal("expected finance.CreateBudget to reject foreign cycleB")
	}
	if _, err := finance.CreateBudget(ctx, teamA, ownerA, finance.CreateBudgetInput{
		FarmID: farmA.ID, Name: "Evil cat budget",
		Lines: []finance.CreateBudgetLineInput{{ExpenseCategoryID: &catB.ID, Description: "Evil", PlannedAmountMinor: 1000}},
	}); err == nil {
		t.Fatal("expected finance.CreateBudget to reject foreign catB")
	}
	if _, err := finance.RecordExpense(ctx, teamA, ownerA, finance.RecordExpenseInput{
		FarmID: farmA.ID, ExpenseCategoryID: catA.ID, InvestorAgreementID: &agreementB.ID, IncurredOn: today, Description: "Evil ag", AmountMinor: 1000,
	}); err == nil {
		t.Fatal("expected finance.RecordExpense to reject foreign agreementB")
	}
	if _, err := finance.RecordExpense(ctx, teamA, ownerA, finance.RecordExpenseInput{
		FarmID: farmA.ID, ExpenseCategoryID: catA.ID, ProductionCycleID: &cycleB.ID, IncurredOn: today, Description: "Evil cycle", AmountMinor: 1000,
	}); err == nil {
		t.Fatal("expected finance.RecordExpense to reject foreign cycleB")
	}
	if _, err := finance.RecordExternalTransfer(ctx, teamA, ownerA, finance.RecordExternalTransferInput{
		FarmID: farmA.ID, InvestorAgreementID: &agreementB.ID, TransferType: "bank_transfer", AmountMinor: 1000, TransferredOn: today,
	}); err == nil {
		t.Fatal("expected finance.RecordExternalTransfer to reject foreign agreementB")
	}
	if _, err := harvests.RecordHarvest(ctx, teamA, ownerA, harvests.RecordHarvestInput{
		FarmID: farmA.ID, CommodityID: commodityB.ID, HarvestedOn: today, Stage: enums.HarvestStageSingle, Quantity: numeric.FromInt(5), QuantityUnit: "kg",
	}, nil, nil); err == nil {
		t.Fatal("expected harvests.RecordHarvest to reject foreign commodityB")
	}
	if _, err := harvests.RecordHarvest(ctx, teamA, ownerA, harvests.RecordHarvestInput{
		FarmID: farmA.ID, CommodityID: commodityA.ID, ProductionUnitID: &unitB.ID, HarvestedOn: today, Stage: enums.HarvestStageSingle, Quantity: numeric.FromInt(5), QuantityUnit: "kg",
	}, nil, nil); err == nil {
		t.Fatal("expected harvests.RecordHarvest to reject foreign unitB")
	}
	if _, err := investors.CreateInvestorAgreement(ctx, teamA, ownerA, investors.CreateAgreementInput{
		InvestorID: invA.ID, FarmID: farmB.ID, Title: "Evil farm", AmountCommittedMinor: 100_000, InvestorProfitSharePercentage: 40, FarmProfitSharePercentage: 60, Currency: "NGN",
	}, nil, nil); err == nil {
		t.Fatal("expected investors.CreateInvestorAgreement to reject foreign farmB")
	}
	if _, err := investors.CreateInvestorAgreement(ctx, teamA, ownerA, investors.CreateAgreementInput{
		InvestorID: invA.ID, FarmID: farmA.ID, ProductionCycleID: &cycleB.ID, Title: "Evil cycle", AmountCommittedMinor: 100_000, InvestorProfitSharePercentage: 40, FarmProfitSharePercentage: 60, Currency: "NGN",
	}, nil, nil); err == nil {
		t.Fatal("expected investors.CreateInvestorAgreement to reject foreign cycleB")
	}

	// GenerateFarmSummaryTool rejects foreign IDs on Investor plan and rejects Pro plan.
	for _, args := range []map[string]any{
		{"type": "weekly", "farm_id": farmB.ID},
		{"type": "investor_progress", "agreement_id": agreementB.ID},
	} {
		_, out := aiToolsRunApprovedWrite(t, client, fake, summaryTool, args)
		if out["error"] == nil {
			t.Fatalf("expected GenerateFarmSummaryTool to reject foreign IDs %#v, got %#v", args, out)
		}
	}
	proOwner := client.Create(factories.User)
	proTeam := client.Find[models.Team](*proOwner.CurrentTeamID)
	aiToolsSetPlan(t, client, proTeam, enums.WorkspacePlanPro)
	proCatalog, err := tools.NewWorkspaceToolCatalog().For(ctx, proTeam, proOwner, []string{"reports"}, false)
	if err != nil {
		t.Fatalf("proCatalog: %v", err)
	}
	proSummaryTool := pr211FindTool(t, proCatalog, "GenerateFarmSummaryTool")
	_, proSumOut := aiToolsRunApprovedWrite(t, client, fake, proSummaryTool, map[string]any{"type": "weekly"})
	if proSumOut["error"] == nil {
		t.Fatalf("expected GenerateFarmSummaryTool rejected on Pro plan, got %#v", proSumOut)
	}

	// GenerateHarvestExportTool (exportActionDef) rejects foreign production_cycle_id.
	_, expOut := aiToolsRunApprovedWrite(t, client, fake, harvestExportTool, map[string]any{
		"farm_id":             farmA.ID,
		"production_cycle_id": cycleB.ID,
		"period_start":        today.String(),
		"period_end":          today.String(),
	})
	if expOut["error"] == nil {
		t.Fatalf("expected GenerateHarvestExportTool to reject foreign cycleB, got %#v", expOut)
	}
}
