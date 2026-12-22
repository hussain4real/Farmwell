package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createInventoryItemsTable(ctx context.Context) error {
	return schema.Create(ctx, "inventory_items", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("team_id").Constrained().CascadeOnDelete()
		table.ForeignID("farm_id").Nullable().Constrained().NullOnDelete()
		table.String("name")
		table.String("category")
		table.String("sku").Nullable()
		table.String("unit")
		table.Decimal("unit_weight_kg", 10, 2).Nullable()
		table.Decimal("current_quantity", 12, 2).Default(0)
		table.Decimal("reorder_level", 12, 2).Default(0)
		table.BigInteger("unit_cost_minor").Unsigned().Default(0)
		table.String("currency").Length(3)
		table.String("supplier_name").Nullable()
		table.Text("notes").Nullable()
		table.Boolean("is_active").Default(true)
		table.Timestamps()

		table.Index("team_id", "category", "is_active")
		table.Index("team_id", "farm_id")
	})
}

func createInventoryMovementsTable(ctx context.Context) error {
	return schema.Create(ctx, "inventory_movements", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("team_id").Constrained().CascadeOnDelete()
		table.ForeignID("inventory_item_id").Constrained().CascadeOnDelete()
		table.ForeignID("farm_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("production_cycle_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("production_log_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("expense_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("recorded_by_id").Nullable().References("users").NullOnDelete()
		table.String("movement_type")
		table.Decimal("quantity", 12, 2)
		table.BigInteger("unit_cost_minor").Unsigned().Nullable()
		table.BigInteger("total_cost_minor").Unsigned().Default(0)
		table.String("currency").Length(3)
		table.Date("movement_date")
		table.String("reference").Nullable()
		table.Text("notes").Nullable()
		table.Timestamps()

		table.Index("team_id", "inventory_item_id", "movement_date")
		table.Index("production_cycle_id", "movement_type")
	})
}

func createHealthEventsTable(ctx context.Context) error {
	return schema.Create(ctx, "health_events", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("team_id").Constrained().CascadeOnDelete()
		table.ForeignID("farm_id").Constrained().CascadeOnDelete()
		table.ForeignID("production_cycle_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("production_unit_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("inventory_item_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("recorded_by_id").Nullable().References("users").NullOnDelete()
		table.String("event_type")
		table.String("title")
		table.String("product_name").Nullable()
		table.String("dosage").Nullable()
		table.String("administration_route").Nullable()
		table.Date("scheduled_on")
		table.Date("completed_on").Nullable()
		table.Integer("withdrawal_days").Unsigned().Nullable()
		table.String("status").Default("scheduled")
		table.Integer("affected_count").Unsigned().Nullable()
		table.BigInteger("cost_minor").Unsigned().Default(0)
		table.String("currency").Length(3)
		table.Text("notes").Nullable()
		table.Text("outcome_notes").Nullable()
		table.JSON("ai_assessment").Nullable()
		table.Timestamps()

		table.Index("team_id", "farm_id", "status", "scheduled_on")
		table.Index("production_cycle_id", "scheduled_on")
	})
}
