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
	"strings"
	"testing"

	medialibrary "github.com/spatie/laravel-medialibrary-go"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/schema"
	"go.laravel.com/storage"
	"go.laravel.com/webtest"

	"app/actions/farmops"
	"app/actions/finance"
	"app/actions/media"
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
