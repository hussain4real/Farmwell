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
