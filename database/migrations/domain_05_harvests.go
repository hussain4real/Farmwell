package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createHarvestRecordsTable(ctx context.Context) error {
	return schema.Create(ctx, "harvest_records", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("team_id").Constrained().CascadeOnDelete()
		table.ForeignID("farm_id").Constrained().CascadeOnDelete()
		table.ForeignID("production_unit_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("production_cycle_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("commodity_id").Constrained().RestrictOnDelete()
		table.ForeignID("investor_agreement_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("recorded_by_id").Nullable().References("users").NullOnDelete()
		table.Date("harvested_on")
		table.String("stage").Default("single")
		table.SmallInteger("sequence_number").Unsigned().Default(1)
		table.Decimal("quantity", 12, 2)
		table.String("quantity_unit")
		table.Text("quality_notes").Nullable()
		table.BigInteger("labour_cost_minor").Unsigned().Default(0)
		table.Char("currency").Length(3)
		table.String("status").Default("recorded")
		table.String("investor_visibility_status").Default("private")
		table.Text("notes").Nullable()
		table.Timestamps()

		table.Index("team_id", "farm_id", "production_cycle_id")
		table.Index("team_id", "commodity_id")
		table.Index("investor_agreement_id", "investor_visibility_status")
		table.Index("team_id", "harvested_on")
	})
}

func createSaleRecordsTable(ctx context.Context) error {
	return schema.Create(ctx, "sale_records", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("team_id").Constrained().CascadeOnDelete()
		table.ForeignID("farm_id").Constrained().CascadeOnDelete()
		table.ForeignID("production_cycle_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("harvest_record_id").Constrained().CascadeOnDelete()
		table.ForeignID("commodity_id").Constrained().RestrictOnDelete()
		table.ForeignID("investor_agreement_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("recorded_by_id").Nullable().References("users").NullOnDelete()
		table.Date("sold_on")
		table.String("buyer_name")
		table.Decimal("quantity", 12, 2)
		table.String("quantity_unit")
		table.BigInteger("unit_price_minor").Unsigned()
		table.BigInteger("gross_amount_minor").Unsigned()
		table.BigInteger("deduction_amount_minor").Unsigned().Default(0)
		table.BigInteger("net_amount_minor").Unsigned()
		table.Char("currency").Length(3)
		table.String("payment_status").Default("pending")
		table.String("reference").Nullable()
		table.String("investor_visibility_status").Default("private")
		table.Text("notes").Nullable()
		table.Timestamps()

		table.Index("team_id", "farm_id", "production_cycle_id")
		table.Index("team_id", "harvest_record_id")
		table.Index("investor_agreement_id", "investor_visibility_status")
		table.Index("team_id", "sold_on")
	})
}

func createDistributionRecordsTable(ctx context.Context) error {
	return schema.Create(ctx, "distribution_records", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("team_id").Constrained().CascadeOnDelete()
		table.ForeignID("farm_id").Constrained().CascadeOnDelete()
		table.ForeignID("production_cycle_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("investor_agreement_id").Constrained().CascadeOnDelete()
		table.ForeignID("sale_record_id").Constrained().CascadeOnDelete()
		table.ForeignID("approval_request_id").Nullable().Constrained().NullOnDelete()
		table.BigInteger("sale_gross_amount_minor").Unsigned()
		table.BigInteger("sale_net_amount_minor").Unsigned()
		table.BigInteger("previous_capital_recovered_minor").Unsigned().Default(0)
		table.BigInteger("capital_recovered_minor").Unsigned().Default(0)
		table.BigInteger("unrecovered_capital_minor").Unsigned().Default(0)
		table.BigInteger("gross_profit_minor").Unsigned().Default(0)
		table.BigInteger("net_profit_minor").Unsigned().Default(0)
		table.SmallInteger("investor_profit_share_percentage").Unsigned()
		table.SmallInteger("farm_profit_share_percentage").Unsigned()
		table.BigInteger("investor_share_minor").Unsigned().Default(0)
		table.BigInteger("farm_share_minor").Unsigned().Default(0)
		table.Char("currency").Length(3)
		table.String("status").Default("pending_acknowledgement")
		table.String("investor_visibility_status").Default("pending_approval")
		table.Timestamp("calculated_at")
		table.Timestamp("acknowledged_at").Nullable()
		table.Timestamp("paid_at").Nullable()
		table.Text("notes").Nullable()
		table.Timestamps()

		table.Unique("investor_agreement_id", "sale_record_id")
		table.Index("team_id", "farm_id", "production_cycle_id")
		table.Index("investor_agreement_id", "investor_visibility_status")
		table.Index("team_id", "status")
	})
}
