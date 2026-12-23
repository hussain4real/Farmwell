package migrations

import (
	"context"

	"go.laravel.com/ai"
	"go.laravel.com/cache"
	"go.laravel.com/db"
	"go.laravel.com/queue"
	"go.laravel.com/schema"
	"go.laravel.com/session"
)

// CoreBaseMigrations runs before DomainMigrations (lexicographically < 2026_06_01_).
// Permission tables and media tables are registered automatically by their Spatie packages.
var CoreBaseMigrations = []db.Migration{
	{Name: "0001_01_01_000000_create_users_table", Run: createUsersTable},
	{Name: "0001_01_01_000001_create_sessions_table", Run: session.CreateTable},
	{Name: "0001_01_01_000002_create_cache_table", Run: cache.CreateTables},
	{Name: "0001_01_01_000003_create_jobs_table", Run: queue.CreateTables},
	{Name: "2024_01_01_000000_create_passkeys_table", Run: createPasskeysTable},
	{Name: "2026_01_27_000001_create_teams_table", Run: createTeamsTables},
	{Name: "2026_01_27_000002_add_current_team_id_to_users_table", Run: addCurrentTeamIDToUsersTable},
	{Name: "2026_05_31_033335_create_audit_events_table", Run: createAuditEventsTable},
	{Name: "2026_05_31_033336_create_team_settings_table", Run: createTeamSettingsTable},
	{Name: "2026_05_31_040000_create_ai_tables", Run: ai.CreateTables},
	{Name: "2026_05_31_040001_create_ai_model_prices_table", Run: createAiModelPricesTable},
	{Name: "2026_05_31_040002_create_ai_usage_events_table", Run: createAiUsageEventsTable},
	{Name: "2026_05_31_040003_create_push_subscriptions_table", Run: createPushSubscriptionsTable},
	{Name: "2026_05_31_040004_create_workspace_notifications_table", Run: createWorkspaceNotificationsTable},
	{Name: "2026_05_31_040005_create_notification_deliveries_table", Run: createNotificationDeliveriesTable},
	{Name: "2026_05_31_040006_create_whatsapp_assistant_sessions_table", Run: createWhatsappAssistantSessionsTable},
	{Name: "2026_05_31_040007_create_whatsapp_inbound_events_table", Run: createWhatsappInboundEventsTable},
	{Name: "2026_05_31_040008_create_whatsapp_assistant_link_codes_table", Run: createWhatsappAssistantLinkCodesTable},
}

func createUsersTable(ctx context.Context) error {
	if err := schema.Create(ctx, "users", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.String("email").Nullable().Unique()
		table.String("phone").Length(16).Nullable().Unique()
		table.Timestamp("email_verified_at").Nullable()
		table.Timestamp("phone_verified_at").Nullable()
		table.String("password")
		table.String("platform_role").Nullable()
		table.Text("two_factor_secret").Nullable()
		table.Text("two_factor_recovery_codes").Nullable()
		table.Timestamp("two_factor_confirmed_at").Nullable()
		table.Boolean("finance_email_enabled").Default(true)
		table.Boolean("operations_email_enabled").Default(true)
		table.JSON("notification_preferences").Nullable()
		table.Timestamp("notifications_paused_until").Nullable()
		table.String("notification_timezone").Length(64).Nullable()
		table.RememberToken()
		table.Timestamps()
	}); err != nil {
		return err
	}

	return schema.Create(ctx, "password_reset_tokens", func(table *schema.Blueprint) {
		table.String("email").Primary()
		table.String("token")
		table.Timestamp("created_at").Nullable()
	})
}

func createPasskeysTable(ctx context.Context) error {
	return schema.Create(ctx, "passkeys", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("name")
		table.String("credential_id").Unique()
		table.JSON("credential")
		table.Timestamp("last_used_at").Nullable()
		table.Timestamps()

		table.Index("user_id")
	})
}

func createTeamsTables(ctx context.Context) error {
	if err := schema.Create(ctx, "teams", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.String("slug").Unique()
		table.Boolean("is_personal").Default(false)
		table.Timestamps()
		table.SoftDeletes()
	}); err != nil {
		return err
	}

	if err := schema.Create(ctx, "team_members", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("team_id").Constrained().CascadeOnDelete()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("role")
		table.Timestamps()

		table.Unique("team_id", "user_id")
	}); err != nil {
		return err
	}

	return schema.Create(ctx, "team_invitations", func(table *schema.Blueprint) {
		table.ID()
		table.String("code").Length(64).Unique()
		table.ForeignID("team_id").Constrained().CascadeOnDelete()
		table.String("email").Nullable()
		table.String("phone").Length(16).Nullable().Index()
		table.String("role")
		table.ForeignID("invited_by").References("users").CascadeOnDelete()
		table.Timestamp("expires_at").Nullable()
		table.Timestamp("accepted_at").Nullable()
		table.Timestamps()
	})
}

func addCurrentTeamIDToUsersTable(ctx context.Context) error {
	return schema.Alter(ctx, "users", func(table *schema.Blueprint) {
		table.ForeignID("current_team_id").Nullable().References("teams").NullOnDelete()
	})
}

func createAuditEventsTable(ctx context.Context) error {
	return schema.Create(ctx, "audit_events", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("team_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("actor_id").Nullable().References("users").NullOnDelete()
		table.String("action")
		table.NullableMorphs("subject")
		table.JSON("old_values").Nullable()
		table.JSON("new_values").Nullable()
		table.JSON("metadata").Nullable()
		table.Text("reason").Nullable()
		table.Timestamps()

		table.Index("team_id", "action")
		table.Index("actor_id", "created_at")
	})
}

func createTeamSettingsTable(ctx context.Context) error {
	return schema.Create(ctx, "team_settings", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("team_id").Constrained().CascadeOnDelete()
		table.String("setting_group")
		table.String("setting_key")
		table.JSON("value")
		table.ForeignID("updated_by").Nullable().References("users").NullOnDelete()
		table.Timestamps()

		table.Unique("team_id", "setting_group", "setting_key")
	})
}

func createAiModelPricesTable(ctx context.Context) error {
	return schema.Create(ctx, "ai_model_prices", func(table *schema.Blueprint) {
		table.ID()
		table.String("provider").Length(64)
		table.String("model_id").Length(128)
		table.String("canonical_id").Length(192).Nullable()
		table.String("display_name").Length(192)
		table.Decimal("input_cost_per_million", 12, 6)
		table.Decimal("output_cost_per_million", 12, 6)
		table.Decimal("cache_read_cost_per_million", 12, 6).Nullable()
		table.Decimal("cache_write_cost_per_million", 12, 6).Nullable()
		table.Decimal("reasoning_cost_per_million", 12, 6).Nullable()
		table.BigInteger("context_limit").Nullable()
		table.BigInteger("output_limit").Nullable()
		table.JSON("tiers").Nullable()
		table.String("source").Length(32).Default("models.dev")
		table.Timestamp("synced_at")
		table.Timestamps()

		table.Unique("provider", "model_id")
		table.Index("model_id")
	})
}

func createAiUsageEventsTable(ctx context.Context) error {
	return schema.Create(ctx, "ai_usage_events", func(table *schema.Blueprint) {
		table.ID()
		table.String("invocation_id").Length(128).Unique()
		table.ForeignID("team_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("user_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("impersonator_id").Nullable().References("users").NullOnDelete()
		table.String("feature").Length(64)
		table.String("agent_class").Length(192)
		table.String("provider").Length(64)
		table.String("model").Length(128)
		table.String("conversation_id").Length(36).Nullable()
		table.String("status").Length(24).Default("completed")
		table.Boolean("is_streamed").Default(false)
		table.Integer("steps_count").Default(1)
		table.Integer("tool_calls_count").Default(0)
		table.BigInteger("input_tokens").Default(0)
		table.BigInteger("uncached_input_tokens").Default(0)
		table.BigInteger("cache_read_tokens").Default(0)
		table.BigInteger("cache_write_tokens").Default(0)
		table.BigInteger("output_tokens").Default(0)
		table.BigInteger("reasoning_tokens").Default(0)
		table.BigInteger("total_tokens").Default(0)
		table.BigInteger("input_cost_microdollars").Default(0)
		table.BigInteger("output_cost_microdollars").Default(0)
		table.BigInteger("cache_cost_microdollars").Default(0)
		table.BigInteger("cost_microdollars").Default(0)
		table.String("pricing_status").Length(24).Default("priced")
		table.Integer("duration_ms").Nullable()
		table.String("error_message").Length(255).Nullable()
		table.JSON("metadata").Nullable()
		table.Timestamp("occurred_at")
		table.Timestamps()

		table.Index("occurred_at")
		table.Index("team_id", "occurred_at")
		table.Index("user_id", "occurred_at")
		table.Index("feature", "occurred_at")
		table.Index("provider", "model", "occurred_at")
		table.Index("pricing_status")
	})
}

func createPushSubscriptionsTable(ctx context.Context) error {
	if err := schema.Create(ctx, "push_subscriptions", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.Char("endpoint_hash").Length(64).Unique()
		table.Text("endpoint")
		table.Text("public_key")
		table.Text("auth_token")
		table.Timestamps()
	}); err != nil {
		return err
	}

	return ApplyPostgresRLSAndGrants(ctx, "push_subscriptions", true)
}

func createWorkspaceNotificationsTable(ctx context.Context) error {
	if err := schema.Create(ctx, "workspace_notifications", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("team_id").Constrained().CascadeOnDelete()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("kind")
		table.String("event_key")
		table.BigInteger("subject_id")
		table.JSON("context")
		table.Timestamp("read_at").Nullable()
		table.Timestamp("archived_at").Nullable()
		table.Timestamp("snoozed_until").Nullable()
		table.Timestamps()

		table.Unique("team_id", "user_id", "kind", "event_key").Name("notification_event_recipient")
		table.Index("user_id", "team_id", "read_at", "id").Name("notification_inbox")
		table.Index("user_id", "team_id", "archived_at", "snoozed_until", "id").Name("notification_inbox_active")
	}); err != nil {
		return err
	}

	return ApplyPostgresRLSAndGrants(ctx, "workspace_notifications", true)
}

func createNotificationDeliveriesTable(ctx context.Context) error {
	if err := schema.Create(ctx, "notification_deliveries", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("workspace_notification_id").Constrained().CascadeOnDelete()
		table.String("channel")
		table.BigInteger("target_id")
		table.String("status").Default("pending")
		table.Integer("attempts").Default(0)
		table.Timestamp("available_at")
		table.Timestamps()

		table.Unique("workspace_notification_id", "channel", "target_id").Name("notification_delivery_target")
		table.Index("status", "available_at", "id").Name("notification_delivery_due")
	}); err != nil {
		return err
	}

	return ApplyPostgresRLSAndGrants(ctx, "notification_deliveries", true)
}

func createWhatsappAssistantSessionsTable(ctx context.Context) error {
	if err := schema.Create(ctx, "whatsapp_assistant_sessions", func(table *schema.Blueprint) {
		table.ID()
		table.String("wa_id").Unique()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.ForeignID("team_id").Nullable().Constrained().NullOnDelete()
		table.String("conversation_id").Length(36).Nullable()
		table.JSON("workspace_conversations").Nullable()
		table.Boolean("is_active").Default(true)
		table.Timestamp("last_inbound_at").Nullable()
		table.Timestamps()

		table.Index("user_id")
	}); err != nil {
		return err
	}

	return ApplyPostgresRLSAndGrants(ctx, "whatsapp_assistant_sessions", false)
}

func createWhatsappInboundEventsTable(ctx context.Context) error {
	if err := schema.Create(ctx, "whatsapp_inbound_events", func(table *schema.Blueprint) {
		table.ID()
		table.String("wamid").Unique()
		table.String("wa_id").Index()
		table.String("message_type").Length(40)
		table.String("status").Length(24).Default("queued")
		table.Text("error_message").Nullable()
		table.Timestamp("processed_at").Nullable()
		table.Timestamps()
	}); err != nil {
		return err
	}

	return ApplyPostgresRLSAndGrants(ctx, "whatsapp_inbound_events", false)
}

func createWhatsappAssistantLinkCodesTable(ctx context.Context) error {
	if err := schema.Create(ctx, "whatsapp_assistant_link_codes", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.ForeignID("team_id").Nullable().Constrained().NullOnDelete()
		table.String("code_hash").Length(64).Unique()
		table.Timestamp("expires_at")
		table.Timestamp("used_at").Nullable()
		table.Timestamps()

		table.Index("user_id", "expires_at")
	}); err != nil {
		return err
	}

	return ApplyPostgresRLSAndGrants(ctx, "whatsapp_assistant_link_codes", false)
}

// ApplyPostgresRLSAndGrants applies Supabase row-level security and optional privilege revocations
// idempotently on PostgreSQL when the Supabase anon role is present.
func ApplyPostgresRLSAndGrants(ctx context.Context, tableName string, revokePublic bool) error {
	if db.From(ctx).Dialect() != db.Postgres {
		return nil
	}

	if revokePublic {
		seqName := tableName + "_id_seq"
		if _, err := db.Exec(ctx, "REVOKE ALL ON "+tableName+" FROM PUBLIC"); err != nil {
			return err
		}
		if _, err := db.Exec(ctx, "REVOKE ALL ON SEQUENCE "+seqName+" FROM PUBLIC"); err != nil {
			return err
		}
		grantsSQL := `
			DO $grants$
			DECLARE
				role_name text;
			BEGIN
				FOR role_name IN SELECT rolname FROM pg_roles WHERE rolname IN ('anon', 'authenticated', 'farmwell_production_backup', 'farmwell_staging_backup') LOOP
					EXECUTE format('REVOKE ALL ON ` + tableName + ` FROM %I', role_name);
					EXECUTE format('REVOKE ALL ON SEQUENCE ` + seqName + ` FROM %I', role_name);
					IF role_name IN ('farmwell_production_backup', 'farmwell_staging_backup') THEN
						EXECUTE format('GRANT SELECT ON ` + tableName + ` TO %I', role_name);
						EXECUTE format('GRANT SELECT ON SEQUENCE ` + seqName + ` TO %I', role_name);
					END IF;
				END LOOP;
			END $grants$;
		`
		if _, err := db.Exec(ctx, grantsSQL); err != nil {
			return err
		}
	}

	rlsSQL := `
		DO $policies$
		DECLARE
			role_name text;
		BEGIN
			IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'anon') THEN
				RETURN;
			END IF;

			EXECUTE format('ALTER TABLE public.%I ENABLE ROW LEVEL SECURITY', '` + tableName + `');
			FOR role_name IN SELECT rolname FROM pg_roles WHERE rolname IN ('farmwell_production_app', 'farmwell_staging_app') LOOP
				IF NOT EXISTS (
					SELECT 1 FROM pg_policies
					WHERE schemaname = 'public' AND tablename = '` + tableName + `' AND policyname = role_name
				) THEN
					EXECUTE format('CREATE POLICY %I ON public.%I FOR ALL USING (CURRENT_USER = %L::name) WITH CHECK (CURRENT_USER = %L::name)', role_name, '` + tableName + `', role_name, role_name);
				END IF;
			END LOOP;
			FOR role_name IN SELECT rolname FROM pg_roles WHERE rolname IN ('farmwell_production_backup', 'farmwell_staging_backup') LOOP
				IF NOT EXISTS (
					SELECT 1 FROM pg_policies
					WHERE schemaname = 'public' AND tablename = '` + tableName + `' AND policyname = role_name
				) THEN
					EXECUTE format('CREATE POLICY %I ON public.%I FOR SELECT USING (CURRENT_USER = %L::name)', role_name, '` + tableName + `', role_name);
				END IF;
			END LOOP;
		END $policies$;
	`
	_, err := db.Exec(ctx, rlsSQL)
	return err
}
