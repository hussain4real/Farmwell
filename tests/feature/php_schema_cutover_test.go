package feature_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"
	medialibrary "github.com/spatie/laravel-medialibrary-go"
	permission "github.com/spatie/laravel-permission-go"
	"go.laravel.com/ai"
	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"
	"go.laravel.com/schema"

	teamactions "app/actions/teams"
	"app/agents/tools"
	"app/commands"
	"app/database/migrations"
	"app/enums"
	"app/models"
	"app/policies"
	"app/tests"
)

func phpSerializeString(s string) string {
	return fmt.Sprintf(`s:%d:"%s";`, len(s), s)
}

func setupLegacyPHPDatabase(t *testing.T, ctx context.Context) (user models.User, team models.Team, membership models.Membership, farm models.Farm, expense models.Expense, totpSecret string, mediaID int64, convID string) {
	t.Helper()

	if err := schema.WithoutForeignKeyConstraints(ctx, func(txCtx context.Context) error {
		for _, tbl := range []string{
			"model_has_permissions",
			"model_has_roles",
			"role_has_permissions",
			"roles",
			"permissions",
			"media",
			"agent_conversation_messages",
			"agent_conversations",
			"sessions",
			"cache",
			"cache_locks",
			"jobs",
			"failed_jobs",
			"job_batches",
		} {
			if err := schema.DropIfExists(txCtx, tbl); err != nil {
				return err
			}
		}

		// Legacy PHP Spatie permission tables (bigint NULL team_id, no guard_name on pivots).
		if err := schema.Create(txCtx, "permissions", func(b *schema.Blueprint) {
			b.BigIncrements("id")
			b.String("name")
			b.String("guard_name")
			b.Timestamps()
			b.Unique("name", "guard_name")
		}); err != nil {
			return err
		}
		if err := schema.Create(txCtx, "roles", func(b *schema.Blueprint) {
			b.BigIncrements("id")
			b.ForeignID("team_id").Nullable().Index()
			b.String("name")
			b.String("guard_name")
			b.Timestamps()
			b.Unique("team_id", "name", "guard_name")
		}); err != nil {
			return err
		}
		if err := schema.Create(txCtx, "role_has_permissions", func(b *schema.Blueprint) {
			b.ForeignID("permission_id").References("permissions", "id").CascadeOnDelete()
			b.ForeignID("role_id").References("roles", "id").CascadeOnDelete()
			b.Primary("permission_id", "role_id")
		}); err != nil {
			return err
		}
		if err := schema.Create(txCtx, "model_has_roles", func(b *schema.Blueprint) {
			b.ForeignID("role_id").References("roles", "id").CascadeOnDelete()
			b.String("model_type")
			b.ForeignID("model_id")
			b.ForeignID("team_id").Index()
			b.Primary("team_id", "role_id", "model_id", "model_type")
		}); err != nil {
			return err
		}
		if err := schema.Create(txCtx, "model_has_permissions", func(b *schema.Blueprint) {
			b.ForeignID("permission_id").References("permissions", "id").CascadeOnDelete()
			b.String("model_type")
			b.ForeignID("model_id")
			b.ForeignID("team_id").Index()
			b.Primary("team_id", "permission_id", "model_id", "model_type")
		}); err != nil {
			return err
		}

		// Legacy PHP Spatie media table.
		if err := schema.Create(txCtx, "media", func(b *schema.Blueprint) {
			b.ID()
			b.String("model_type")
			b.ForeignID("model_id")
			b.String("uuid").Nullable().Unique()
			b.String("collection_name")
			b.String("name")
			b.String("file_name")
			b.String("mime_type").Nullable()
			b.String("disk")
			b.String("conversions_disk").Nullable()
			b.BigInteger("size").Unsigned()
			b.JSON("manipulations")
			b.JSON("custom_properties")
			b.JSON("generated_conversions")
			b.JSON("responsive_images")
			b.Integer("order_column").Unsigned().Nullable()
			b.Timestamps()
		}); err != nil {
			return err
		}

		// Legacy PHP Laravel AI tables (participant_type/participant_id).
		if err := schema.Create(txCtx, "agent_conversations", func(b *schema.Blueprint) {
			b.String("id").Length(36).Primary()
			b.String("participant_type").Nullable()
			b.ForeignID("participant_id").Nullable()
			b.String("title")
			b.Timestamps()
		}); err != nil {
			return err
		}
		if err := schema.Create(txCtx, "agent_conversation_messages", func(b *schema.Blueprint) {
			b.String("id").Length(36).Primary()
			b.String("conversation_id").Length(36)
			b.String("participant_type").Nullable()
			b.ForeignID("participant_id").Nullable()
			b.String("agent")
			b.String("role").Length(25)
			b.Text("content")
			b.Text("attachments")
			b.Text("tool_calls").Nullable()
			b.Text("tool_results").Nullable()
			b.Text("usage")
			b.Text("meta")
			b.Text("approval_state").Nullable()
			b.Text("steps").Nullable()
			b.String("status").Length(25).Default("completed")
			b.Timestamps()
		}); err != nil {
			return err
		}

		// Legacy PHP transient tables using integer timestamps.
		if err := schema.Create(txCtx, "sessions", func(b *schema.Blueprint) {
			b.String("id").Primary()
			b.ForeignID("user_id").Nullable()
			b.String("ip_address").Length(45).Nullable()
			b.Text("user_agent").Nullable()
			b.LongText("payload")
			b.Integer("last_activity")
		}); err != nil {
			return err
		}
		if err := schema.Create(txCtx, "cache", func(b *schema.Blueprint) {
			b.String("key").Primary()
			b.MediumText("value")
			b.Integer("expiration")
		}); err != nil {
			return err
		}
		if err := schema.Create(txCtx, "cache_locks", func(b *schema.Blueprint) {
			b.String("key").Primary()
			b.String("owner")
			b.Integer("expiration")
		}); err != nil {
			return err
		}
		if err := schema.Create(txCtx, "jobs", func(b *schema.Blueprint) {
			b.ID()
			b.String("queue")
			b.LongText("payload")
			b.Integer("attempts")
			b.Integer("reserved_at").Nullable()
			b.Integer("available_at")
			b.Integer("created_at")
		}); err != nil {
			return err
		}
		if err := schema.Create(txCtx, "failed_jobs", func(b *schema.Blueprint) {
			b.ID()
			b.String("uuid").Unique()
			b.Text("connection")
			b.Text("queue")
			b.LongText("payload")
			b.LongText("exception")
			b.Timestamp("failed_at")
		}); err != nil {
			return err
		}
		if err := schema.Create(txCtx, "job_batches", func(b *schema.Blueprint) {
			b.String("id").Primary()
			b.String("name")
			b.Integer("total_jobs")
			b.Integer("pending_jobs")
			b.Integer("failed_jobs")
			b.LongText("failed_job_ids")
			b.MediumText("options").Nullable()
			b.Integer("cancelled_at").Nullable()
			b.Integer("created_at")
			b.Integer("finished_at").Nullable()
		}); err != nil {
			return err
		}
		return nil
	}); err != nil {
		t.Fatalf("create legacy PHP schema: %v", err)
	}

	// Create business records that must survive the cutover untouched.
	pwHash, err := hash.Make(ctx, "CutoverPass123!")
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	totpKey, err := totp.Generate(totp.GenerateOpts{Issuer: "Farmwell", AccountName: "owner-legacy@example.test"})
	if err != nil {
		t.Fatalf("generate totp: %v", err)
	}
	totpSecret = totpKey.Secret()
	encSecret, err := crypt.EncryptString(ctx, phpSerializeString(totpSecret))
	if err != nil {
		t.Fatalf("encrypt php-serialized 2fa secret: %v", err)
	}
	recoveryJSON := `["CODE1-AAAAA","CODE2-BBBBB"]`
	encRecovery, err := crypt.EncryptString(ctx, phpSerializeString(recoveryJSON))
	if err != nil {
		t.Fatalf("encrypt php-serialized 2fa recovery codes: %v", err)
	}

	now := time.Now().UTC().Truncate(time.Second)
	user = models.User{
		Name:                   "Legacy Owner",
		Email:                  new("owner-legacy@example.test"),
		EmailVerifiedAt:        &now,
		Password:               pwHash,
		TwoFactorSecret:        &encSecret,
		TwoFactorRecoveryCodes: &encRecovery,
		TwoFactorConfirmedAt:   &now,
	}
	if err := model.Create(ctx, &user); err != nil {
		t.Fatalf("create user: %v", err)
	}

	team = models.Team{Name: "Legacy Farm Co", Slug: "legacy-farm-co", IsPersonal: false}
	if err := model.Create(ctx, &team); err != nil {
		t.Fatalf("create team: %v", err)
	}
	if err := model.Update(ctx, &user, db.Values{"current_team_id": team.ID}); err != nil {
		t.Fatalf("update user current_team_id: %v", err)
	}

	membership = models.Membership{TeamID: team.ID, UserID: user.ID, Role: enums.TeamRoleOwner.String()}
	if err := model.Create(ctx, &membership); err != nil {
		t.Fatalf("create membership: %v", err)
	}

	farm = models.Farm{
		TeamID:   team.ID,
		Name:     "Legacy North Farm",
		FarmType: enums.FarmTypePoultry.String(),
		Status:   "active",
	}
	if err := model.Create(ctx, &farm); err != nil {
		t.Fatalf("create farm: %v", err)
	}

	cat := models.ExpenseCategory{
		TeamID: team.ID,
		Name:   "Feed",
		Slug:   "feed",
	}
	if err := model.Create(ctx, &cat); err != nil {
		t.Fatalf("create expense category: %v", err)
	}

	expense = models.Expense{
		TeamID:            team.ID,
		FarmID:            farm.ID,
		ExpenseCategoryID: cat.ID,
		RecordedByID:      &user.ID,
		IncurredOn:        date.Today(ctx),
		Description:       "Starter mash bags",
		AmountMinor:       500000,
		Currency:          "NGN",
		PaymentMethod:     new("cash"),
		Status:            "posted",
	}
	if err := model.Create(ctx, &expense); err != nil {
		t.Fatalf("create expense: %v", err)
	}

	// Seed legacy agreement + approval_request + investor_comment + audit_event with App\Models\* morph names.
	agreement := models.InvestorAgreement{
		TeamID:                        team.ID,
		InvestorID:                    user.ID,
		FarmID:                        farm.ID,
		Title:                         "Legacy Seed Agreement",
		AmountCommittedMinor:          1000000,
		Currency:                      "NGN",
		InvestorProfitSharePercentage: 40,
		FarmProfitSharePercentage:     60,
		Status:                        enums.InvestorAgreementStatusActive.String(),
	}
	if err := model.Create(ctx, &agreement); err != nil {
		t.Fatalf("create agreement: %v", err)
	}

	legacyExpenseMorph := `App\Models\Expense`
	legacyMemberMorph := `App\Models\Membership`
	approval := models.ApprovalRequest{
		TeamID:               team.ID,
		InvestorAgreementID:  agreement.ID,
		SubjectType:          &legacyExpenseMorph,
		SubjectID:            &expense.ID,
		RequestType:          "expense",
		TriggerType:          "threshold",
		Status:               "pending",
		RequestedAmountMinor: 500000,
		Currency:             "NGN",
		RequestedAt:          now,
	}
	if err := model.Create(ctx, &approval); err != nil {
		t.Fatalf("create approval_request: %v", err)
	}

	comment := models.InvestorComment{
		TeamID:              team.ID,
		InvestorAgreementID: agreement.ID,
		AuthorID:            user.ID,
		SubjectType:         &legacyExpenseMorph,
		SubjectID:           &expense.ID,
		Body:                "Looks accurate.",
	}
	if err := model.Create(ctx, &comment); err != nil {
		t.Fatalf("create investor_comment: %v", err)
	}

	auditEv := models.AuditEvent{
		TeamID:      &team.ID,
		ActorID:     &user.ID,
		Action:      "member.updated",
		SubjectType: &legacyMemberMorph,
		SubjectID:   &membership.ID,
	}
	if err := model.Create(ctx, &auditEv); err != nil {
		t.Fatalf("create audit_event: %v", err)
	}
	if _, err := db.Table("audit_events").WhereEq("id", auditEv.ID).Update(ctx, db.Values{
		"metadata": "[]",
	}); err != nil {
		t.Fatalf("set legacy audit_event metadata array: %v", err)
	}
	if err := db.Table("workspace_notifications").Insert(ctx, db.Values{
		"team_id":    team.ID,
		"user_id":    user.ID,
		"kind":       "approval.requested",
		"event_key":  fmt.Sprintf("approval.requested:%d", approval.ID),
		"subject_id": approval.ID,
		"context":    "[]",
		"created_at": now,
		"updated_at": now,
	}); err != nil {
		t.Fatalf("insert legacy workspace_notification: %v", err)
	}

	// Seed whatsapp_assistant_sessions row to confirm survival.
	waConvID := "11111111-2222-3333-4444-555555555555"
	waSession := models.WhatsappAssistantSession{
		WaID:           "2348000000001",
		UserID:         user.ID,
		TeamID:         &team.ID,
		ConversationID: &waConvID,
		IsActive:       new(true),
	}
	if err := model.Create(ctx, &waSession); err != nil {
		t.Fatalf("create whatsapp_assistant_session: %v", err)
	}

	// Seed one incompatible legacy PHP passkey and one valid Go passkey.
	if err := db.Table("passkeys").Insert(ctx, db.Values{
		"user_id":       user.ID,
		"name":          "Old PHP Passkey",
		"credential_id": "legacy-php-cred-id",
		"credential":    `{"publicKeyCredentialId":"legacy-php-cred-id","type":"public-key"}`,
		"created_at":    now,
		"updated_at":    now,
	}); err != nil {
		t.Fatalf("insert legacy passkey: %v", err)
	}
	if err := db.Table("passkeys").Insert(ctx, db.Values{
		"user_id":       user.ID,
		"name":          "Native Go Passkey",
		"credential_id": "native-go-cred-id",
		"credential":    `{"ID":"bmF0aXZlLWdv","PublicKey":"cHVibGljLWtleQ=="}`,
		"created_at":    now,
		"updated_at":    now,
	}); err != nil {
		t.Fatalf("insert go passkey: %v", err)
	}

	// Seed legacy Spatie permissions/roles/pivots.
	if err := db.Table("permissions").Insert(ctx, db.Values{
		"id":         101,
		"name":       enums.TeamPermissionManageFinance.String(),
		"guard_name": "web",
		"created_at": now,
		"updated_at": now,
	}); err != nil {
		t.Fatalf("insert permission: %v", err)
	}
	if err := db.Table("permissions").Insert(ctx, db.Values{
		"id":         102,
		"name":       "legacy.direct.permission",
		"guard_name": "web",
		"created_at": now,
		"updated_at": now,
	}); err != nil {
		t.Fatalf("insert direct permission: %v", err)
	}
	if err := db.Table("roles").Insert(ctx, db.Values{
		"id":         201,
		"team_id":    nil,
		"name":       enums.TeamRoleOwner.String(),
		"guard_name": "web",
		"created_at": now,
		"updated_at": now,
	}); err != nil {
		t.Fatalf("insert role: %v", err)
	}
	if err := db.Table("role_has_permissions").Insert(ctx, db.Values{
		"permission_id": 101,
		"role_id":       201,
	}); err != nil {
		t.Fatalf("insert role_has_permissions: %v", err)
	}
	if err := db.Table("model_has_roles").Insert(ctx, db.Values{
		"role_id":    201,
		"model_type": `App\Models\User`,
		"model_id":   user.ID,
		"team_id":    team.ID,
	}); err != nil {
		t.Fatalf("insert model_has_roles: %v", err)
	}
	if err := db.Table("model_has_permissions").Insert(ctx, db.Values{
		"permission_id": 102,
		"model_type":    `App\Models\User`,
		"model_id":      user.ID,
		"team_id":       team.ID,
	}); err != nil {
		t.Fatalf("insert model_has_permissions: %v", err)
	}

	// Seed legacy Spatie media row (empty [] JSON arrays, NULL mime/conversions_disk/order_column, object custom_properties).
	mediaID = 42
	if err := db.Table("media").Insert(ctx, db.Values{
		"id":                    mediaID,
		"model_type":            `App\Models\Expense`,
		"model_id":              expense.ID,
		"uuid":                  "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee",
		"collection_name":       "evidence",
		"name":                  "receipt",
		"file_name":             "receipt.jpg",
		"mime_type":             nil,
		"disk":                  "farmwell_private",
		"conversions_disk":      nil,
		"size":                  12345,
		"manipulations":         "[]",
		"custom_properties":     `{"visibility":"investor_visible","verified":true}`,
		"generated_conversions": "[]",
		"responsive_images":     "[]",
		"order_column":          nil,
		"created_at":            now,
		"updated_at":            now,
	}); err != nil {
		t.Fatalf("insert media: %v", err)
	}

	// Seed legacy AI conversation & messages.
	convID = "99999999-8888-7777-6666-555555555555"
	if err := db.Table("agent_conversations").Insert(ctx, db.Values{
		"id":               convID,
		"participant_type": `App\Models\Membership`,
		"participant_id":   membership.ID,
		"title":            "Feed expenditure review",
		"created_at":       now,
		"updated_at":       now,
	}); err != nil {
		t.Fatalf("insert conversation: %v", err)
	}
	if err := db.Table("agent_conversation_messages").Insert(ctx, db.Values{
		"id":               "aaaaaaaa-1111-2222-3333-444444444444",
		"conversation_id":  convID,
		"participant_type": `App\Models\Membership`,
		"participant_id":   membership.ID,
		"agent":            `App\Ai\Agents\FarmwellAssistant`,
		"role":             "user",
		"content":          "How much did we spend on feed?",
		"attachments":      fmt.Sprintf(`[{"type":"stored-image","disk":"farmwell_private","path":"assistant-attachments/%d/%d/receipt.jpg","name":"Feed Receipt.jpg","mime":"image/jpeg"}]`, team.ID, membership.ID),
		"tool_calls":       "[]",
		"tool_results":     "[]",
		"usage":            "{}",
		"meta":             "{}",
		"status":           "completed",
		"created_at":       now,
		"updated_at":       now,
	}); err != nil {
		t.Fatalf("insert user message: %v", err)
	}
	if err := db.Table("agent_conversation_messages").Insert(ctx, db.Values{
		"id":               "bbbbbbbb-1111-2222-3333-444444444444",
		"conversation_id":  convID,
		"participant_type": `App\Models\Membership`,
		"participant_id":   membership.ID,
		"agent":            `App\Ai\Agents\FarmwellAssistant`,
		"role":             "assistant",
		"content":          "You spent 5,000 NGN on starter mash bags.",
		"attachments":      "[]",
		"tool_calls":       `[{"id":"call_legacy_1","name":"GetWorkspaceOverviewTool","arguments":{"scope":"farms"}}]`,
		"tool_results":     `[{"id":"call_legacy_1","name":"GetWorkspaceOverviewTool","result":{"farms":1}}]`,
		"approval_state":   `{"pending":[]}`,
		"steps":            nil,
		"usage":            `{"prompt_tokens":100,"completion_tokens":20}`,
		"meta":             "{}",
		"status":           "completed",
		"created_at":       now.Add(time.Second),
		"updated_at":       now.Add(time.Second),
	}); err != nil {
		t.Fatalf("insert assistant message: %v", err)
	}
	// Seed a post-2026_10_01 steps-only assistant message where tool_calls and tool_results are NULL.
	askInputResult := `{"ui_type":"input_form","title":"Funding Release Details","fields":[{"name":"amount","label":"Amount","type":"number","required":true}]}`
	stepsPayload, err := json.Marshal([]map[string]any{
		{
			"text":      "Fill out the details below to continue.",
			"reasoning": "Need missing amount before releasing funds.",
			"tool_calls": []map[string]any{
				{
					"id":        "call_input_1",
					"name":      "AskUserInputTool",
					"arguments": map[string]any{"title": "Funding Release Details"},
					"result":    askInputResult,
				},
				{
					"id":        "call_read_1",
					"name":      "GetFinanceSummaryTool",
					"arguments": map[string]any{},
					"result":    "Declined by owner.",
					"denied":    true,
				},
				{
					"id":        "call_fail_1",
					"name":      "RecordExpenseTool",
					"arguments": map[string]any{"amount": 99999999},
					"result":    "Budget exceeded",
					"failed":    true,
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("marshal steps payload: %v", err)
	}
	if err := db.Table("agent_conversation_messages").Insert(ctx, db.Values{
		"id":               "cccccccc-1111-2222-3333-444444444444",
		"conversation_id":  convID,
		"participant_type": `App\Models\Membership`,
		"participant_id":   membership.ID,
		"agent":            `App\Ai\Agents\FarmwellAssistant`,
		"role":             "assistant",
		"content":          "Fill out the details below to continue.",
		"attachments":      "[]",
		"tool_calls":       nil,
		"tool_results":     nil,
		"steps":            string(stepsPayload),
		"usage":            `{}`,
		"meta":             "{}",
		"status":           "completed",
		"created_at":       now.Add(2 * time.Second),
		"updated_at":       now.Add(2 * time.Second),
	}); err != nil {
		t.Fatalf("insert steps-only assistant message: %v", err)
	}

	// Replace migrations table entries with the complete legacy PHP migration history.
	if _, err := db.Table("migrations").Delete(ctx); err != nil {
		t.Fatalf("clear migrations: %v", err)
	}
	for _, legacyName := range commands.RequiredLegacyPHPMigrations() {
		if err := db.Table("migrations").Insert(ctx, db.Values{"migration": legacyName, "batch": 1}); err != nil {
			t.Fatalf("insert legacy migration %s: %v", legacyName, err)
		}
	}

	return user, team, membership, farm, expense, totpSecret, mediaID, convID
}

func TestPHPSchemaCutoverEndToEnd(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	user, team, membership, farm, expense, totpSecret, mediaID, convID := setupLegacyPHPDatabase(t, ctx)

	// 1. CheckNativeSchema must reject legacy PHP history before cutover.
	if err := commands.CheckNativeSchema(ctx); err == nil || !strings.Contains(err.Error(), "ops:upgrade-php-schema") {
		t.Fatalf("expected CheckNativeSchema to fail with cutover hint, got: %v", err)
	}

	// 2. Dry-run reports counts without mutating the database.
	dryRes, err := commands.UpgradePHPSchemaToNative(ctx, commands.UpgradePHPSchemaOptions{DryRun: true})
	if err != nil {
		t.Fatalf("dry-run failed: %v", err)
	}
	if dryRes.PermissionsMigrated != 2 || dryRes.RolesMigrated != 1 || dryRes.RolePermissionsMigrated != 1 ||
		dryRes.ModelRolesMigrated != 1 || dryRes.ModelPermissionsMigrated != 1 ||
		dryRes.MediaMigrated != 1 || dryRes.ConversationsMigrated != 1 || dryRes.ConversationMessagesMigrated != 3 ||
		dryRes.MorphTypesNormalized != 3 || dryRes.JSONObjectsNormalized != 2 || dryRes.TwoFactorReencrypted != 1 || dryRes.LegacyPasskeysRemoved != 1 {
		t.Fatalf("unexpected dry-run counts: %+v", dryRes)
	}
	if err := commands.CheckNativeSchema(ctx); err == nil {
		t.Fatalf("expected CheckNativeSchema to still fail after dry-run")
	}

	// 3. Apply the one-time cutover.
	res, err := commands.UpgradePHPSchemaToNative(ctx, commands.UpgradePHPSchemaOptions{Force: true})
	if err != nil {
		t.Fatalf("upgrade failed: %v", err)
	}
	if res.MediaMigrated != 1 || res.ConversationsMigrated != 1 || res.ConversationMessagesMigrated != 3 ||
		res.MorphTypesNormalized != 3 || res.JSONObjectsNormalized != 2 || res.TwoFactorReencrypted != 1 || res.LegacyPasskeysRemoved != 1 {
		t.Fatalf("unexpected upgrade result: %+v", res)
	}

	// 4. Domain records survived intact.
	if gotFarm, err := model.Find[models.Farm](ctx, farm.ID); err != nil || gotFarm.Name != "Legacy North Farm" {
		t.Fatalf("farm missing or altered: %+v err=%v", gotFarm, err)
	}
	if gotExp, err := model.Find[models.Expense](ctx, expense.ID); err != nil || gotExp.AmountMinor != 500000 {
		t.Fatalf("expense missing or altered: %+v err=%v", gotExp, err)
	}
	if count, err := model.Query[models.WhatsappAssistantSession]().WhereEq("wa_id", "2348000000001").Count(ctx); err != nil || count != 1 {
		t.Fatalf("whatsapp_assistant_session lost: count=%d err=%v", count, err)
	}

	// 5. Native permission check works (both baseline role and preserved direct permission).
	teamCtx := permission.WithTeam(ctx, fmt.Sprint(team.ID))
	allowed, err := policies.HasTeamPermission(ctx, &user, &team, enums.TeamPermissionManageFinance)
	if err != nil || !allowed {
		t.Fatalf("expected manage_finance permission after cutover, allowed=%v err=%v", allowed, err)
	}
	directAllowed, err := permission.Can(teamCtx, &user, permission.Name("legacy.direct.permission"))
	if err != nil || !directAllowed {
		t.Fatalf("expected direct permission preserved after cutover, allowed=%v err=%v", directAllowed, err)
	}

	// 6. Native medialibrary Find & List work with preserved ID, original_path, and custom_properties.
	lib := medialibrary.From(ctx)
	m, err := lib.Find(ctx, mediaID)
	if err != nil {
		t.Fatalf("medialibrary.Find failed: %v", err)
	}
	if m.OwnerType != "expense" || m.OwnerID != fmt.Sprint(expense.ID) || m.OriginalPath != fmt.Sprintf("%d/receipt.jpg", mediaID) {
		t.Fatalf("unexpected migrated media metadata: %+v", m)
	}
	if vis, ok := m.CustomProperty("visibility"); !ok || vis != "investor_visible" {
		t.Fatalf("expected custom property visibility=investor_visible, got %v (ok=%v)", vis, ok)
	}
	if len(m.Manipulations) != 0 || len(m.GeneratedConversions) != 0 || len(m.ResponsiveImages) != 0 || len(m.Placeholders) != 0 {
		t.Fatalf("expected empty JSON maps for conversions/manipulations/responsive/placeholders, got %+v", m)
	}
	owner, err := medialibrary.OwnerOf(&expense)
	if err != nil {
		t.Fatalf("OwnerOf expense: %v", err)
	}
	listed, err := lib.GetMedia(ctx, owner, "evidence")
	if err != nil || len(listed) != 1 || listed[0].ID != mediaID {
		t.Fatalf("expected medialibrary.GetMedia to return migrated media, got %+v err=%v", listed, err)
	}

	// 7. Native AI Conversations API reads migrated conversation & messages under membership owner.
	convOwner := tools.ConversationOwnerForMembership(membership.ID)
	conv, err := ai.Conversations().Find(ctx, ai.ConversationID(convID), convOwner)
	if err != nil {
		t.Fatalf("ai.Conversations().Find failed: %v", err)
	}
	if conv.Agent != "farmwell-assistant" || conv.Title != "Feed expenditure review" {
		t.Fatalf("unexpected migrated conversation: %+v", conv)
	}
	msgs, err := ai.Conversations().Messages(ctx, ai.ConversationID(convID), convOwner)
	if err != nil || len(msgs) != 3 {
		t.Fatalf("expected 3 migrated messages, got %d err=%v", len(msgs), err)
	}
	if msgs[0].Role != ai.RoleUser || msgs[0].Text() != "How much did we spend on feed?" {
		t.Fatalf("unexpected first message: %+v", msgs[0])
	}
	if msgs[1].Role != ai.RoleAssistant || msgs[1].Text() != "You spent 5,000 NGN on starter mash bags." {
		t.Fatalf("unexpected second message: %+v", msgs[1])
	}
	if len(msgs[1].ToolCalls()) != 0 || len(msgs[1].ToolResults()) != 0 {
		t.Fatalf("expected replay-safe parts with zero tool parts on message 2, got calls=%+v results=%+v", msgs[1].ToolCalls(), msgs[1].ToolResults())
	}
	var rawMsg2 ai.ConversationMessage
	if err := db.Table("agent_conversation_messages").WhereEq("id", "bbbbbbbb-1111-2222-3333-444444444444").FirstInto(ctx, &rawMsg2); err != nil {
		t.Fatalf("load migrated message 2: %v", err)
	}
	if rawMsg2.ToolCalls == nil || rawMsg2.ToolResults == nil {
		t.Fatalf("expected migrated tool_calls and tool_results on message 2, got calls=%v results=%v", rawMsg2.ToolCalls, rawMsg2.ToolResults)
	}
	var msg2Results []ai.ToolResult
	if err := json.Unmarshal([]byte(*rawMsg2.ToolResults), &msg2Results); err != nil || len(msg2Results) != 1 {
		t.Fatalf("expected 1 migrated tool result on message 2, got %+v err=%v", msg2Results, err)
	}
	if msg2Results[0].CallID != "call_legacy_1" || msg2Results[0].Name != "GetWorkspaceOverviewTool" || string(msg2Results[0].Output) != `{"farms":1}` {
		t.Fatalf("unexpected migrated tool result on message 2: %+v (output=%s)", msg2Results[0], string(msg2Results[0].Output))
	}

	if msgs[2].Role != ai.RoleAssistant || msgs[2].Text() != "Fill out the details below to continue." {
		t.Fatalf("unexpected third message: %+v", msgs[2])
	}
	if len(msgs[2].ToolCalls()) != 0 || len(msgs[2].ToolResults()) != 0 {
		t.Fatalf("expected replay-safe parts with zero tool parts on message 3, got calls=%+v results=%+v", msgs[2].ToolCalls(), msgs[2].ToolResults())
	}
	var rawStepMsg ai.ConversationMessage
	if err := db.Table("agent_conversation_messages").WhereEq("id", "cccccccc-1111-2222-3333-444444444444").FirstInto(ctx, &rawStepMsg); err != nil {
		t.Fatalf("load migrated steps-only message: %v", err)
	}
	if rawStepMsg.ToolCalls == nil || rawStepMsg.ToolResults == nil {
		t.Fatalf("expected migrated tool_calls and tool_results from steps, got calls=%v results=%v", rawStepMsg.ToolCalls, rawStepMsg.ToolResults)
	}
	var migratedCalls []ai.ToolCall
	if err := json.Unmarshal([]byte(*rawStepMsg.ToolCalls), &migratedCalls); err != nil || len(migratedCalls) != 3 {
		t.Fatalf("expected 3 migrated tool calls, got %+v err=%v", migratedCalls, err)
	}
	if migratedCalls[0].ID != "call_input_1" || migratedCalls[0].Name != "AskUserInputTool" ||
		migratedCalls[1].ID != "call_read_1" || migratedCalls[1].Name != "GetFinanceSummaryTool" ||
		migratedCalls[2].ID != "call_fail_1" || migratedCalls[2].Name != "RecordExpenseTool" {
		t.Fatalf("unexpected migrated tool calls: %+v", migratedCalls)
	}
	var migratedResults []ai.ToolResult
	if err := json.Unmarshal([]byte(*rawStepMsg.ToolResults), &migratedResults); err != nil || len(migratedResults) != 3 {
		t.Fatalf("expected 3 migrated tool results, got %+v err=%v", migratedResults, err)
	}
	var inputForm map[string]any
	if err := json.Unmarshal([]byte(migratedResults[0].Output), &inputForm); err != nil || inputForm["ui_type"] != "input_form" || migratedResults[0].CallID != "call_input_1" {
		t.Fatalf("expected AskUserInputTool input_form output preserved, got %+v (output=%s) err=%v", migratedResults[0], string(migratedResults[0].Output), err)
	}
	var deniedOut map[string]any
	if err := json.Unmarshal([]byte(migratedResults[1].Output), &deniedOut); err != nil || deniedOut["denied"] != true || deniedOut["result"] != "Declined by owner." || !migratedResults[1].IsError || migratedResults[1].CallID != "call_read_1" {
		t.Fatalf("expected wrapped denied flag, result, and IsError preserved, got %+v (output=%s) err=%v", migratedResults[1], string(migratedResults[1].Output), err)
	}
	var failedOut map[string]any
	if err := json.Unmarshal([]byte(migratedResults[2].Output), &failedOut); err != nil || failedOut["error"] != "Budget exceeded" || failedOut["result"] != "Budget exceeded" || !migratedResults[2].IsError || migratedResults[2].CallID != "call_fail_1" {
		t.Fatalf("expected wrapped error, result, and IsError preserved, got %+v (output=%s) err=%v", migratedResults[2], string(migratedResults[2].Output), err)
	}
	var hasReasoningPart, hasTextPart bool
	for _, p := range msgs[2].Parts {
		switch p.Kind {
		case ai.PartReasoning:
			hasReasoningPart = true
		case ai.PartText:
			hasTextPart = true
		case ai.PartToolCall, ai.PartToolResult:
			t.Fatalf("unexpected tool part %q in replay-safe RoleAssistant parts: %+v", p.Kind, msgs[2].Parts)
		}
	}
	if !hasReasoningPart || !hasTextPart {
		t.Fatalf("expected reasoning and text parts on steps-only message, got %+v", msgs[2].Parts)
	}

	// 8. 2FA secrets unwrapped to raw Base32 and raw JSON array (TOTP validation passes).
	upgradedUser, err := model.Find[models.User](ctx, user.ID)
	if err != nil {
		t.Fatalf("reload user: %v", err)
	}
	plainSecret, err := crypt.DecryptString(ctx, *upgradedUser.TwoFactorSecret)
	if err != nil || plainSecret != totpSecret {
		t.Fatalf("unexpected decrypted 2FA secret: got=%q want=%q err=%v", plainSecret, totpSecret, err)
	}
	code, err := totp.GenerateCode(plainSecret, time.Now())
	if err != nil || !totp.Validate(code, plainSecret) {
		t.Fatalf("expected TOTP validation to succeed, err=%v", err)
	}
	plainRecovery, err := crypt.DecryptString(ctx, *upgradedUser.TwoFactorRecoveryCodes)
	if err != nil {
		t.Fatalf("decrypt recovery codes: %v", err)
	}
	var recoveryCodes []string
	if err := json.Unmarshal([]byte(plainRecovery), &recoveryCodes); err != nil || len(recoveryCodes) != 2 {
		t.Fatalf("expected valid recovery codes JSON array, got=%q err=%v", plainRecovery, err)
	}

	// 9. Morph subject_type values normalized.
	ap, err := model.Query[models.ApprovalRequest]().WhereEq("team_id", team.ID).First(ctx)
	if err != nil || ap.SubjectType == nil || *ap.SubjectType != "expense" {
		t.Fatalf("expected approval_request subject_type=expense, got %+v err=%v", ap.SubjectType, err)
	}
	cm, err := model.Query[models.InvestorComment]().WhereEq("team_id", team.ID).First(ctx)
	if err != nil || cm.SubjectType == nil || *cm.SubjectType != "expense" {
		t.Fatalf("expected investor_comment subject_type=expense, got %+v err=%v", cm.SubjectType, err)
	}
	ae, err := model.Query[models.AuditEvent]().WhereEq("team_id", team.ID).First(ctx)
	if err != nil || ae.SubjectType == nil || *ae.SubjectType != "membership" {
		t.Fatalf("expected audit_event subject_type=membership, got %+v err=%v", ae.SubjectType, err)
	}
	if ae.Metadata == nil || len(ae.Metadata.V) != 0 {
		t.Fatalf("expected normalized empty metadata map on audit_event, got %+v", ae.Metadata)
	}
	notices, err := model.Query[models.WorkspaceNotification]().WhereEq("team_id", team.ID).Get(ctx)
	if err != nil || len(notices) != 1 || notices[0].Context.V == nil || len(notices[0].Context.V) != 0 {
		t.Fatalf("expected 1 workspace_notification with normalized empty context map, got %+v err=%v", notices, err)
	}

	// 10. Incompatible legacy passkey removed; native Go passkey preserved.
	passkeys, err := model.Query[models.Passkey]().WhereEq("user_id", user.ID).Get(ctx)
	if err != nil || len(passkeys) != 1 || passkeys[0].CredentialID != "native-go-cred-id" {
		t.Fatalf("expected only native-go-cred-id passkey to remain, got %+v err=%v", passkeys, err)
	}

	// 11. CheckNativeSchema passes and every native migration (app + Spatie) is recorded with zero legacy markers.
	if err := commands.CheckNativeSchema(ctx); err != nil {
		t.Fatalf("expected CheckNativeSchema to pass after cutover, got: %v", err)
	}
	recorded, err := db.Table("migrations").Pluck[string](ctx, "migration")
	if err != nil {
		t.Fatalf("read migrations after cutover: %v", err)
	}
	recordedSet := make(map[string]bool, len(recorded))
	for _, name := range recorded {
		recordedSet[name] = true
	}
	for _, m := range migrations.All {
		if !recordedSet[m.Name] {
			t.Fatalf("missing recorded native migration %q after cutover", m.Name)
		}
	}
	for _, pkgMig := range []string{
		"2026_12_02_000000_create_permission_tables",
		"2026_12_02_000000_create_media_table",
		"2026_12_03_000000_native_media_model",
	} {
		if !recordedSet[pkgMig] {
			t.Fatalf("missing recorded package migration %q after cutover", pkgMig)
		}
	}
	for _, legacy := range []string{
		"0001_01_01_000001_create_cache_table",
		"0001_01_01_000002_create_jobs_table",
		"2026_05_31_033145_create_permission_tables",
		"2026_05_31_115345_create_media_table",
		"2026_07_25_075645_create_agent_conversations_table",
	} {
		if recordedSet[legacy] {
			t.Fatalf("legacy migration marker %q still present after cutover", legacy)
		}
	}

	// 12. Re-running cutover is a safe no-op returning AlreadyNative=true.
	again, err := commands.UpgradePHPSchemaToNative(ctx, commands.UpgradePHPSchemaOptions{Force: true})
	if err != nil || !again.AlreadyNative {
		t.Fatalf("expected AlreadyNative=true on second run, got %+v err=%v", again, err)
	}

	// 13. HTTP feature flow works against the upgraded DB (login -> 2FA challenge -> dashboard).
	loginRes := client.Post("/login", url.Values{
		"email":    {"owner-legacy@example.test"},
		"password": {"CutoverPass123!"},
	})
	loginRes.AssertRedirect("/two-factor-challenge")

	tfaCode, err := totp.GenerateCode(totpSecret, time.Now())
	if err != nil {
		t.Fatalf("generate login totp: %v", err)
	}
	client.Post("/two-factor-challenge", url.Values{"code": {tfaCode}}).AssertRedirect("/legacy-farm-co/dashboard")
	client.Get("/legacy-farm-co/dashboard").AssertOK()

	// Grant an assistant-enabled plan and verify the migrated conversation history renders via HTTP JSON.
	if err := teamactions.SetWorkspacePlan(ctx, &team, enums.WorkspacePlanPro, &user); err != nil {
		t.Fatalf("set workspace plan: %v", err)
	}
	histRes := client.WithHeader("Accept", "application/json").Get("/legacy-farm-co/assistant?conversation_id=" + convID)
	histRes.AssertOK()
	var hist struct {
		ActiveConversationID string `json:"activeConversationId"`
		Messages             []struct {
			ID          string `json:"id"`
			Attachments []struct {
				Index int    `json:"index"`
				Name  string `json:"name"`
				Kind  string `json:"kind"`
				URL   string `json:"url"`
			} `json:"attachments"`
			ToolCalls []struct {
				ID         string `json:"id"`
				Name       string `json:"name"`
				Successful bool   `json:"successful"`
				Denied     bool   `json:"denied"`
				Answered   bool   `json:"answered"`
			} `json:"tool_calls"`
			InputForm map[string]any `json:"input_form"`
		} `json:"messages"`
	}
	if err := json.Unmarshal([]byte(histRes.Body), &hist); err != nil {
		t.Fatalf("decode assistant history JSON: %v (body=%s)", err, histRes.Body)
	}
	if hist.ActiveConversationID != convID || len(hist.Messages) != 3 {
		t.Fatalf("unexpected assistant history header: active=%q len=%d body=%s", hist.ActiveConversationID, len(hist.Messages), histRes.Body)
	}
	msg1Atts := hist.Messages[0].Attachments
	if len(msg1Atts) != 1 || msg1Atts[0].Name != "Feed Receipt.jpg" || msg1Atts[0].Kind != "image" ||
		!strings.HasSuffix(msg1Atts[0].URL, "/assistant/messages/aaaaaaaa-1111-2222-3333-444444444444/attachments/0") {
		t.Fatalf("expected translated legacy attachment on message 1, got %+v", msg1Atts)
	}
	msg3 := hist.Messages[2]
	if msg3.InputForm == nil || msg3.InputForm["ui_type"] != "input_form" || msg3.InputForm["title"] != "Funding Release Details" {
		t.Fatalf("expected input_form reconstructed on message 3, got %+v", msg3.InputForm)
	}
	if len(msg3.ToolCalls) != 2 {
		t.Fatalf("expected 2 visible tool_calls on message 3, got %+v", msg3.ToolCalls)
	}
	if msg3.ToolCalls[0].Name != "GetFinanceSummaryTool" || !msg3.ToolCalls[0].Denied || msg3.ToolCalls[0].Successful || !msg3.ToolCalls[0].Answered {
		t.Fatalf("unexpected denied tool_call summary: %+v", msg3.ToolCalls[0])
	}
	if msg3.ToolCalls[1].Name != "RecordExpenseTool" || msg3.ToolCalls[1].Denied || msg3.ToolCalls[1].Successful || !msg3.ToolCalls[1].Answered {
		t.Fatalf("unexpected failed tool_call summary: %+v", msg3.ToolCalls[1])
	}

	// Verify notification inbox pagination and recent feed deserialize the migrated approval notification.
	client.WithHeader("Accept", "application/json").Get("/legacy-farm-co/notifications/recent").AssertOK()
	client.Get("/legacy-farm-co/notifications").AssertOK()
}

func TestPHPSchemaCutoverRejectsPendingApprovals(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	_, _, _, _, _, _, _, convID := setupLegacyPHPDatabase(t, ctx)

	// Case A: Non-completed/non-failed status (awaiting_approval) rejects both dry-run and force.
	if _, err := db.Table("agent_conversation_messages").
		WhereEq("id", "cccccccc-1111-2222-3333-444444444444").
		Update(ctx, db.Values{"status": "awaiting_approval"}); err != nil {
		t.Fatalf("mark message awaiting_approval: %v", err)
	}
	for _, opts := range []commands.UpgradePHPSchemaOptions{{DryRun: true}, {Force: true}} {
		_, err := commands.UpgradePHPSchemaToNative(ctx, opts)
		if err == nil || !strings.Contains(err.Error(), "pending AI tool approvals") || !strings.Contains(err.Error(), convID) {
			t.Fatalf("expected awaiting_approval preflight error (opts=%+v), got: %v", opts, err)
		}
	}
	if err := commands.CheckNativeSchema(ctx); err == nil {
		t.Fatalf("expected database to remain untouched after awaiting_approval rejection")
	}

	// Case B: Completed status with non-empty approval_state also rejects both dry-run and force.
	if _, err := db.Table("agent_conversation_messages").
		WhereEq("id", "cccccccc-1111-2222-3333-444444444444").
		Update(ctx, db.Values{
			"status":         "completed",
			"approval_state": `{"pending":[{"id":"call_99"}]}`,
		}); err != nil {
		t.Fatalf("set message approval_state: %v", err)
	}
	for _, opts := range []commands.UpgradePHPSchemaOptions{{DryRun: true}, {Force: true}} {
		_, err := commands.UpgradePHPSchemaToNative(ctx, opts)
		if err == nil || !strings.Contains(err.Error(), "pending AI tool approvals") || !strings.Contains(err.Error(), convID) {
			t.Fatalf("expected approval_state preflight error (opts=%+v), got: %v", opts, err)
		}
	}
	if err := commands.CheckNativeSchema(ctx); err == nil {
		t.Fatalf("expected database to remain untouched after approval_state rejection")
	}

	// Case C: Malformed approval_state also rejects both dry-run and force.
	if _, err := db.Table("agent_conversation_messages").
		WhereEq("id", "cccccccc-1111-2222-3333-444444444444").
		Update(ctx, db.Values{
			"status":         "completed",
			"approval_state": `{"pending":true}`,
		}); err != nil {
		t.Fatalf("set malformed approval_state: %v", err)
	}
	for _, opts := range []commands.UpgradePHPSchemaOptions{{DryRun: true}, {Force: true}} {
		_, err := commands.UpgradePHPSchemaToNative(ctx, opts)
		if err == nil || !strings.Contains(err.Error(), "malformed approval_state") {
			t.Fatalf("expected malformed approval_state error (opts=%+v), got: %v", opts, err)
		}
	}
	if err := commands.CheckNativeSchema(ctx); err == nil {
		t.Fatalf("expected database to remain untouched after malformed approval_state rejection")
	}
}

func TestPHPSchemaCutoverRejectsIncompleteLegacySchema(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	setupLegacyPHPDatabase(t, ctx)

	const latestMig = "2026_12_19_121833_add_workspace_conversations_to_whatsapp_assistant_sessions_table"

	// Case A: Missing a required legacy PHP migration row rejects both dry-run and force.
	if _, err := db.Table("migrations").WhereEq("migration", latestMig).Delete(ctx); err != nil {
		t.Fatalf("delete latest legacy migration: %v", err)
	}
	for _, opts := range []commands.UpgradePHPSchemaOptions{{DryRun: true}, {Force: true}} {
		_, err := commands.UpgradePHPSchemaToNative(ctx, opts)
		if err == nil || !strings.Contains(err.Error(), "missing required legacy PHP migration") || !strings.Contains(err.Error(), latestMig) {
			t.Fatalf("expected missing migration error (opts=%+v), got: %v", opts, err)
		}
	}
	if err := commands.CheckNativeSchema(ctx); err == nil {
		t.Fatalf("expected database to remain untouched after missing migration rejection")
	}

	// Case B: Re-insert migration row, drop a required domain table, and verify both dry-run and force fail.
	if err := db.Table("migrations").Insert(ctx, db.Values{"migration": latestMig, "batch": 1}); err != nil {
		t.Fatalf("restore latest legacy migration: %v", err)
	}
	if err := schema.DropIfExists(ctx, "whatsapp_assistant_link_codes"); err != nil {
		t.Fatalf("drop whatsapp_assistant_link_codes: %v", err)
	}
	for _, opts := range []commands.UpgradePHPSchemaOptions{{DryRun: true}, {Force: true}} {
		_, err := commands.UpgradePHPSchemaToNative(ctx, opts)
		if err == nil || !strings.Contains(err.Error(), "missing required legacy table") || !strings.Contains(err.Error(), "whatsapp_assistant_link_codes") {
			t.Fatalf("expected missing table error (opts=%+v), got: %v", opts, err)
		}
	}
	if err := commands.CheckNativeSchema(ctx); err == nil {
		t.Fatalf("expected database to remain untouched after missing table rejection")
	}
}
