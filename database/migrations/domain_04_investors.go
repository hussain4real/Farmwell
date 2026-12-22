package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createInvestorAgreementsTable(ctx context.Context) error {
	return schema.Create(ctx, "investor_agreements", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("team_id").Constrained().CascadeOnDelete()
		table.ForeignID("investor_id").References("users").CascadeOnDelete()
		table.ForeignID("farm_id").Constrained().CascadeOnDelete()
		table.ForeignID("production_cycle_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("created_by_id").Nullable().References("users").NullOnDelete()
		table.String("title")
		table.String("status").Default("draft")
		table.Char("currency").Length(3)
		table.BigInteger("amount_committed_minor").Unsigned().Default(0)
		table.BigInteger("amount_funded_minor").Unsigned().Default(0)
		table.String("capital_recovery_rule").Default("capital_first")
		table.TinyInteger("investor_profit_share_percentage").Unsigned().Default(40)
		table.TinyInteger("farm_profit_share_percentage").Unsigned().Default(60)
		table.String("funding_model").Nullable()
		table.Text("role_responsibilities").Nullable()
		table.Text("public_notes").Nullable()
		table.Text("internal_notes").Nullable()
		table.Date("starts_on").Nullable()
		table.Date("ends_on").Nullable()
		table.Timestamp("signed_at").Nullable()
		table.Timestamps()

		table.Index("team_id", "investor_id", "status")
		table.Index("team_id", "farm_id", "production_cycle_id")
	})
}

func createApprovalRulesTable(ctx context.Context) error {
	return schema.Create(ctx, "approval_rules", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("team_id").Constrained().CascadeOnDelete()
		table.ForeignID("investor_agreement_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("expense_category_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("funding_phase_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("created_by_id").Nullable().References("users").NullOnDelete()
		table.String("name")
		table.String("request_type").Default("expense")
		table.String("trigger_type").Default("threshold")
		table.BigInteger("threshold_amount_minor").Unsigned().Nullable()
		table.Char("currency").Length(3).Default("NGN")
		table.String("farm_type").Nullable()
		table.Boolean("is_active").Default(true)
		table.Text("notes").Nullable()
		table.Timestamps()

		table.Index("team_id", "request_type", "is_active")
		table.Index("team_id", "expense_category_id")
		table.Index("team_id", "investor_agreement_id")
	})
}

func createApprovalRequestsTable(ctx context.Context) error {
	return schema.Create(ctx, "approval_requests", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("team_id").Constrained().CascadeOnDelete()
		table.ForeignID("investor_agreement_id").Constrained().CascadeOnDelete()
		table.ForeignID("approval_rule_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("farm_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("production_cycle_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("expense_category_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("requested_by_id").Nullable().References("users").NullOnDelete()
		table.ForeignID("decided_by_id").Nullable().References("users").NullOnDelete()
		table.NullableMorphs("subject")
		table.String("request_type")
		table.String("trigger_type")
		table.String("status").Default("pending")
		table.BigInteger("threshold_amount_minor").Unsigned().Nullable()
		table.BigInteger("requested_amount_minor").Unsigned().Default(0)
		table.BigInteger("approved_amount_minor").Unsigned().Nullable()
		table.Char("currency").Length(3)
		table.Text("requester_comment").Nullable()
		table.Text("decision_comment").Nullable()
		table.JSON("ai_risk_assessment").Nullable()
		table.Timestamp("requested_at")
		table.Timestamp("decided_at").Nullable()
		table.Timestamps()

		table.Index("team_id", "status", "request_type")
		table.Index("team_id", "investor_agreement_id")
		table.Index("decided_by_id", "status")
	})
}

func createInvestorCommentsTable(ctx context.Context) error {
	return schema.Create(ctx, "investor_comments", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("team_id").Constrained().CascadeOnDelete()
		table.ForeignID("investor_agreement_id").Constrained().CascadeOnDelete()
		table.ForeignID("author_id").References("users").CascadeOnDelete()
		table.NullableMorphs("subject")
		table.Text("body")
		table.Timestamps()

		table.Index("team_id", "investor_agreement_id")
		table.Index("author_id", "created_at")
	})
}
