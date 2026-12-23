package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createExpenseCategoriesTable(ctx context.Context) error {
	return schema.Create(ctx, "expense_categories", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("team_id").Constrained().CascadeOnDelete()
		table.String("name")
		table.String("slug")
		table.SmallInteger("sort_order").Unsigned().Default(0)
		table.Boolean("is_active").Default(true)
		table.Boolean("requires_investor_approval").Default(false)
		table.Timestamps()

		table.Unique("team_id", "slug")
		table.Index("team_id", "is_active", "sort_order")
	})
}

func createBudgetsTable(ctx context.Context) error {
	return schema.Create(ctx, "budgets", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("team_id").Constrained().CascadeOnDelete()
		table.ForeignID("farm_id").Constrained().CascadeOnDelete()
		table.ForeignID("production_cycle_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("created_by_id").Nullable().References("users").NullOnDelete()
		table.ForeignID("approved_by_id").Nullable().References("users").NullOnDelete()
		table.String("name")
		table.String("status").Default("draft")
		table.Char("currency").Length(3)
		table.Date("period_start_on").Nullable()
		table.Date("period_end_on").Nullable()
		table.Text("notes").Nullable()
		table.Timestamp("approved_at").Nullable()
		table.Timestamps()

		table.Index("team_id", "farm_id", "production_cycle_id")
		table.Index("team_id", "status")
	})
}

func createBudgetLinesTable(ctx context.Context) error {
	return schema.Create(ctx, "budget_lines", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("team_id").Constrained().CascadeOnDelete()
		table.ForeignID("farm_id").Constrained().CascadeOnDelete()
		table.ForeignID("production_cycle_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("budget_id").Constrained().CascadeOnDelete()
		table.ForeignID("expense_category_id").Nullable().Constrained().NullOnDelete()
		table.String("description")
		table.BigInteger("planned_amount_minor").Unsigned()
		table.Char("currency").Length(3)
		table.SmallInteger("sort_order").Unsigned().Default(0)
		table.Timestamps()

		table.Index("team_id", "farm_id", "production_cycle_id")
		table.Index("budget_id", "expense_category_id")
	})
}

func createFundingPhasesTable(ctx context.Context) error {
	return schema.Create(ctx, "funding_phases", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("team_id").Constrained().CascadeOnDelete()
		table.ForeignID("farm_id").Constrained().CascadeOnDelete()
		table.ForeignID("production_cycle_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("budget_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("investor_agreement_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("created_by_id").Nullable().References("users").NullOnDelete()
		table.String("name")
		table.String("milestone").Nullable()
		table.String("status").Default("draft")
		table.String("investor_visibility_status").Default("private")
		table.Char("currency").Length(3)
		table.BigInteger("planned_amount_minor").Unsigned().Default(0)
		table.BigInteger("requested_amount_minor").Unsigned().Default(0)
		table.BigInteger("approved_amount_minor").Unsigned().Default(0)
		table.BigInteger("externally_released_amount_minor").Unsigned().Default(0)
		table.Date("expected_on").Nullable()
		table.Date("released_on").Nullable()
		table.Text("notes").Nullable()
		table.Timestamps()

		table.Index("team_id", "farm_id", "production_cycle_id")
		table.Index("team_id", "status")
		table.Index("team_id", "investor_agreement_id")
		table.Index("investor_agreement_id", "investor_visibility_status")
	})
}

func createExpensesTable(ctx context.Context) error {
	return schema.Create(ctx, "expenses", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("team_id").Constrained().CascadeOnDelete()
		table.ForeignID("farm_id").Constrained().CascadeOnDelete()
		table.ForeignID("production_cycle_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("budget_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("budget_line_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("funding_phase_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("investor_agreement_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("expense_category_id").Constrained().RestrictOnDelete()
		table.ForeignID("farm_activity_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("recorded_by_id").Nullable().References("users").NullOnDelete()
		table.Date("incurred_on")
		table.String("vendor").Nullable()
		table.String("payment_method").Nullable()
		table.Text("description")
		table.BigInteger("amount_minor").Unsigned()
		table.Char("currency").Length(3)
		table.String("status").Default("approved")
		table.String("investor_visibility_status").Default("private")
		table.Text("notes").Nullable()
		table.Timestamps()

		table.Index("team_id", "farm_id", "production_cycle_id")
		table.Index("team_id", "expense_category_id")
		table.Index("funding_phase_id", "status")
		table.Index("team_id", "investor_agreement_id")
		table.Index("investor_agreement_id", "investor_visibility_status")
	})
}

func createExternalTransfersTable(ctx context.Context) error {
	return schema.Create(ctx, "external_transfers", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("team_id").Constrained().CascadeOnDelete()
		table.ForeignID("farm_id").Constrained().CascadeOnDelete()
		table.ForeignID("production_cycle_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("budget_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("funding_phase_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("expense_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("investor_agreement_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("recorded_by_id").Nullable().References("users").NullOnDelete()
		table.String("direction")
		table.String("transfer_type")
		table.String("status").Default("recorded")
		table.String("investor_visibility_status").Default("private")
		table.String("counterparty_name").Nullable()
		table.String("reference").Nullable()
		table.BigInteger("amount_minor").Unsigned()
		table.Char("currency").Length(3)
		table.Date("transferred_on")
		table.Text("notes").Nullable()
		table.Timestamps()

		table.Index("team_id", "farm_id", "production_cycle_id")
		table.Index("team_id", "status")
		table.Index("funding_phase_id", "direction")
		table.Index("team_id", "investor_agreement_id")
		table.Index("investor_agreement_id", "investor_visibility_status")
	})
}

func createTransferReconciliationsTable(ctx context.Context) error {
	return schema.Create(ctx, "transfer_reconciliations", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("team_id").Constrained().CascadeOnDelete()
		table.ForeignID("external_transfer_id").Constrained().CascadeOnDelete()
		table.ForeignID("reconciled_by_id").Nullable().References("users").NullOnDelete()
		table.String("status")
		table.BigInteger("reconciled_amount_minor").Unsigned()
		table.Char("currency").Length(3)
		table.Timestamp("reconciled_at")
		table.Text("notes").Nullable()
		table.Timestamps()

		table.Index("team_id", "status")
		table.Index("external_transfer_id", "reconciled_at")
	})
}
