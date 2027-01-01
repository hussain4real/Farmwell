package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// CoreDependentMigrations runs after DomainMigrations (lexicographically > 2026_06_01_).
var CoreDependentMigrations = []db.Migration{
	{Name: "2026_11_01_000001_create_whatsapp_intakes_table", Run: createWhatsappIntakesTable},
	{Name: "2026_11_01_000002_create_ai_summaries_table", Run: createAiSummariesTable},
	{Name: "2026_11_01_000003_create_report_artifacts_table", Run: createReportArtifactsTable},
	{Name: "2026_12_23_000001_create_platform_ai_settings_table", Run: createPlatformAiSettingsTable},
	{Name: "2026_12_27_000001_create_billing_tables", Run: createBillingTables},
	{Name: "2026_12_27_000002_add_is_sample_to_farms_table", Run: addIsSampleToFarmsTable},
	{Name: "2027_01_01_000001_add_voice_preferences_to_whatsapp_assistant_sessions_table", Run: addVoicePreferencesToWhatsappAssistantSessionsTable},
}

func createWhatsappIntakesTable(ctx context.Context) error {
	return schema.Create(ctx, "whatsapp_intakes", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("team_id").Constrained().CascadeOnDelete()
		table.ForeignID("farm_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("production_unit_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("production_cycle_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("commodity_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("imported_by_id").Nullable().References("users").NullOnDelete()
		table.ForeignID("reviewer_id").Nullable().References("users").NullOnDelete()
		table.ForeignID("converted_activity_id").Nullable().References("farm_activities").NullOnDelete()
		table.Text("source_message")
		table.String("source_sender").Nullable()
		table.Date("source_date").Nullable()
		table.Date("normalized_activity_date").Nullable()
		table.String("normalized_activity_type").Nullable()
		table.Text("normalized_description").Nullable()
		table.Decimal("normalized_cost", 12, 2).Nullable()
		table.Text("normalized_next_activity").Nullable()
		table.Text("normalized_investor_safe_summary").Nullable()
		table.String("review_status").Default("pending")
		table.Timestamp("reviewed_at").Nullable()
		table.Text("rejection_reason").Nullable()
		table.JSON("ai_triage").Nullable()
		table.Timestamps()

		table.Index("team_id", "review_status", "created_at")
		table.Index("farm_id", "production_cycle_id")
	})
}

func createAiSummariesTable(ctx context.Context) error {
	return schema.Create(ctx, "ai_summaries", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("team_id").Constrained().CascadeOnDelete()
		table.ForeignID("investor_agreement_id").Nullable().Constrained().CascadeOnDelete()
		table.ForeignID("farm_id").Nullable().Constrained().CascadeOnDelete()
		table.ForeignID("production_cycle_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("whatsapp_intake_id").Nullable().References("whatsapp_intakes").NullOnDelete()
		table.ForeignID("requested_by_id").Nullable().References("users").NullOnDelete()
		table.String("type").Default("investor_progress")
		table.String("status").Default("queued")
		table.LongText("prompt").Nullable()
		table.Text("input_text").Nullable()
		table.JSON("source_activity_ids").Nullable()
		table.JSON("source_records").Nullable()
		table.JSON("source_snapshot").Nullable()
		table.JSON("generation_context").Nullable()
		table.JSON("guardrail_report").Nullable()
		table.LongText("generated_text").Nullable()
		table.LongText("final_text").Nullable()
		table.ForeignID("reviewed_by_id").Nullable().References("users").NullOnDelete()
		table.Timestamp("reviewed_at").Nullable()
		table.ForeignID("published_by_id").Nullable().References("users").NullOnDelete()
		table.Timestamp("published_at").Nullable()
		table.Timestamps()

		table.Index("team_id", "investor_agreement_id")
	})
}

func createReportArtifactsTable(ctx context.Context) error {
	return schema.Create(ctx, "report_artifacts", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("team_id").Constrained().CascadeOnDelete()
		table.ForeignID("investor_agreement_id").Nullable().Constrained().CascadeOnDelete()
		table.ForeignID("generated_by_id").References("users").CascadeOnDelete()
		table.ForeignID("farm_id")
		table.ForeignID("production_cycle_id").Nullable()
		table.String("type")
		table.Date("period_start")
		table.Date("period_end")
		table.LongText("document")
		table.JSON("filters").Nullable()
		table.String("status").Default("ready")
		table.String("failure_message").Nullable()
		table.Timestamp("generated_at").Nullable()
		table.Timestamps()

		table.Index("investor_agreement_id", "generated_by_id", "id")
		table.Index("team_id", "generated_by_id", "type", "id").Name("report_artifacts_generator_index")
	})
}

func createPlatformAiSettingsTable(ctx context.Context) error {
	return schema.Create(ctx, "platform_ai_settings", func(table *schema.Blueprint) {
		table.ID()
		table.String("setting_key").Length(64).Unique()
		table.String("default_provider").Length(64).Nullable()
		table.String("assistant_model").Length(128).Nullable()
		table.String("assistant_fast_model").Length(128).Nullable()
		table.String("summary_model").Length(128).Nullable()
		table.Boolean("classification_enabled").Nullable()
		table.String("classification_provider").Length(64).Nullable()
		table.String("classification_model").Length(128).Nullable()
		table.ForeignID("updated_by_id").Nullable().References("users").NullOnDelete()
		table.Timestamps()
	})
}

func createBillingTables(ctx context.Context) error {
	if err := schema.Create(ctx, "workspace_subscriptions", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("team_id").Unique().Constrained().CascadeOnDelete()
		table.String("plan")
		table.String("billing_interval").Nullable()
		table.String("status")
		table.String("trial_plan").Nullable()
		table.Timestamp("trial_started_at").Nullable()
		table.Timestamp("trial_ends_at").Nullable().Index()
		table.JSON("trial_reminders_sent").Nullable()
		table.String("paystack_customer_code").Nullable().Index()
		table.String("paystack_subscription_code").Nullable().Index()
		table.String("paystack_email_token").Nullable()
		table.String("paystack_plan_code").Nullable()
		table.String("paystack_authorization_code").Nullable()
		table.String("billing_email").Nullable()
		table.Timestamp("current_period_start").Nullable()
		table.Timestamp("current_period_end").Nullable()
		table.Timestamp("canceled_at").Nullable()
		table.Timestamps()
	}); err != nil {
		return err
	}

	if err := schema.Create(ctx, "billing_transactions", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("team_id").Constrained().CascadeOnDelete()
		table.ForeignID("user_id").Nullable().References("users").NullOnDelete()
		table.String("reference").Unique()
		table.String("plan")
		table.String("billing_interval")
		table.BigInteger("amount_minor")
		table.String("currency").Length(3).Default("NGN")
		table.String("status")
		table.String("paystack_access_code").Nullable()
		table.String("paystack_transaction_id").Nullable()
		table.Timestamp("paid_at").Nullable()
		table.JSON("metadata").Nullable()
		table.Timestamps()

		table.Index("team_id", "created_at")
	}); err != nil {
		return err
	}

	if err := schema.Create(ctx, "billing_subscription_cleanups", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("team_id").Constrained().CascadeOnDelete()
		table.String("paystack_subscription_code").Unique()
		table.String("paystack_email_token")
		table.Integer("attempts").Default(0)
		table.Text("last_error").Nullable()
		table.Timestamp("last_attempted_at").Nullable()
		table.Timestamp("completed_at").Nullable().Index()
		table.Timestamps()

		table.Index("team_id", "completed_at")
	}); err != nil {
		return err
	}

	return schema.Create(ctx, "billing_webhook_events", func(table *schema.Blueprint) {
		table.ID()
		table.String("event_key").Unique()
		table.String("event_type")
		table.String("reference").Nullable()
		table.JSON("payload")
		table.Timestamp("processed_at").Nullable()
		table.Timestamps()
	})
}

func addIsSampleToFarmsTable(ctx context.Context) error {
	return schema.Alter(ctx, "farms", func(table *schema.Blueprint) {
		table.Boolean("is_sample").Default(false)
		table.Index("team_id", "is_sample")
	})
}

func addVoicePreferencesToWhatsappAssistantSessionsTable(ctx context.Context) error {
	return schema.Alter(ctx, "whatsapp_assistant_sessions", func(table *schema.Blueprint) {
		table.String("voice_reply_mode").Length(16).Default("auto")
		table.String("voice_preference").Length(32).Nullable()
	})
}
