package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createCommoditiesTable(ctx context.Context) error {
	return schema.Create(ctx, "commodities", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("team_id").Constrained().CascadeOnDelete()
		table.String("name")
		table.String("farm_type")
		table.String("measurement_unit").Nullable()
		table.Text("notes").Nullable()
		table.Timestamps()

		table.Unique("team_id", "name")
		table.Index("team_id", "farm_type")
	})
}

func createFarmsTable(ctx context.Context) error {
	return schema.Create(ctx, "farms", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("team_id").Constrained().CascadeOnDelete()
		table.String("name")
		table.String("farm_type")
		table.String("location").Nullable()
		table.String("status").Default("active")
		table.String("registration_number").Nullable()
		table.String("contact_name").Nullable()
		table.String("contact_phone").Nullable()
		table.Text("description").Nullable()
		table.Timestamps()

		table.Unique("team_id", "name")
		table.Index("team_id", "farm_type", "status")
	})
}

func createProductionUnitsTable(ctx context.Context) error {
	return schema.Create(ctx, "production_units", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("team_id").Constrained().CascadeOnDelete()
		table.ForeignID("farm_id").Constrained().CascadeOnDelete()
		table.String("name")
		table.String("unit_type")
		table.Decimal("size", 12, 2).Nullable()
		table.String("size_unit").Nullable()
		table.String("capacity").Nullable()
		table.String("status").Default("available")
		table.String("gps_coordinates").Nullable()
		table.String("water_source").Nullable()
		table.String("housing_system").Nullable()
		table.Text("suitability_notes").Nullable()
		table.Text("history_notes").Nullable()
		table.Timestamps()

		table.Unique("farm_id", "name")
		table.Index("team_id", "farm_id", "status")
	})
}

func createProductionCyclesTable(ctx context.Context) error {
	return schema.Create(ctx, "production_cycles", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("team_id").Constrained().CascadeOnDelete()
		table.ForeignID("farm_id").Constrained().CascadeOnDelete()
		table.String("name")
		table.String("season").Nullable()
		table.String("farm_type")
		table.String("enterprise_subtype").Nullable()
		table.String("breed_or_variety").Nullable()
		table.String("production_method").Nullable()
		table.Date("planned_start_on")
		table.Date("planned_end_on").Nullable()
		table.Date("actual_start_on").Nullable()
		table.Date("actual_end_on").Nullable()
		table.Decimal("expected_output_quantity", 12, 2).Nullable()
		table.String("expected_output_unit").Nullable()
		table.Integer("initial_stock_count").Unsigned().Nullable()
		table.Integer("current_stock_count").Unsigned().Nullable()
		table.Decimal("initial_average_weight_g", 10, 2).Nullable()
		table.Decimal("target_weight_g", 10, 2).Nullable()
		table.String("current_growth_stage").Nullable()
		table.String("status").Default("planned")
		table.Integer("plan_version").Unsigned().Default(1)
		table.Text("plan_summary").Nullable()
		table.Timestamps()

		table.Unique("farm_id", "name")
		table.Index("team_id", "farm_id", "status")
		table.Index("planned_start_on", "planned_end_on")
	})
}

func createCommodityProductionCycleTable(ctx context.Context) error {
	return schema.Create(ctx, "commodity_production_cycle", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("production_cycle_id").Constrained().CascadeOnDelete()
		table.ForeignID("commodity_id").Constrained().CascadeOnDelete()
		table.String("role")
		table.Decimal("expected_output_quantity", 12, 2).Nullable()
		table.String("expected_output_unit").Nullable()
		table.Text("notes").Nullable()
		table.Timestamps()

		table.Unique("production_cycle_id", "commodity_id").Name("cycle_commodity_unique")
		table.Index("commodity_id", "role")
	})
}

func createProductionCycleProductionUnitTable(ctx context.Context) error {
	return schema.Create(ctx, "production_cycle_production_unit", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("production_cycle_id").Constrained().CascadeOnDelete()
		table.ForeignID("production_unit_id").Constrained().CascadeOnDelete()
		table.Timestamps()

		table.Unique("production_cycle_id", "production_unit_id").Name("cycle_unit_unique")
	})
}

func createProductionPlanChangesTable(ctx context.Context) error {
	return schema.Create(ctx, "production_plan_changes", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("team_id").Constrained().CascadeOnDelete()
		table.ForeignID("production_cycle_id").Constrained().CascadeOnDelete()
		table.ForeignID("investor_agreement_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("actor_id").Nullable().References("users").NullOnDelete()
		table.String("change_type")
		table.Text("reason")
		table.Text("impact")
		table.Text("investor_safe_summary").Nullable()
		table.String("investor_visibility_status").Default("private")
		table.JSON("old_values").Nullable()
		table.JSON("new_values").Nullable()
		table.Timestamps()

		table.Index("team_id", "production_cycle_id")
		table.Index("actor_id", "created_at")
		table.Index("team_id", "investor_agreement_id")
		table.Index("investor_agreement_id", "investor_visibility_status")
	})
}

func createProductionLogsTable(ctx context.Context) error {
	return schema.Create(ctx, "production_logs", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("team_id").Constrained().CascadeOnDelete()
		table.ForeignID("farm_id").Constrained().CascadeOnDelete()
		table.ForeignID("production_cycle_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("production_unit_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("recorded_by_id").Nullable().References("users").NullOnDelete()
		table.BigInteger("inventory_item_id").Unsigned().Nullable().Index()
		table.Date("log_date")
		table.String("domain")
		table.Integer("mortality_count").Unsigned().Default(0)
		table.Integer("cull_count").Unsigned().Default(0)
		table.Integer("graded_out_count").Unsigned().Default(0)
		table.Decimal("feed_used_kg", 10, 2).Nullable()
		table.String("feed_type").Nullable()
		table.String("feed_pellet_size_mm").Nullable()
		table.Decimal("water_used_liters", 10, 2).Nullable()
		table.Decimal("average_weight_g", 10, 2).Nullable()
		table.Integer("sample_size").Unsigned().Nullable()
		table.Integer("eggs_collected").Unsigned().Nullable()
		table.Integer("eggs_damaged").Unsigned().Nullable()
		table.Decimal("water_ph", 4, 2).Nullable()
		table.Decimal("water_temp_c", 5, 2).Nullable()
		table.Decimal("dissolved_oxygen_mg_l", 5, 2).Nullable()
		table.Decimal("ammonia_mg_l", 5, 3).Nullable()
		table.Boolean("water_exchanged").Default(false)
		table.String("growth_stage").Nullable()
		table.Decimal("rainfall_mm", 6, 2).Nullable()
		table.Boolean("irrigation_applied").Default(false)
		table.String("pest_pressure").Nullable()
		table.String("disease_observed").Nullable()
		table.String("input_applied_name").Nullable()
		table.Decimal("input_applied_quantity", 10, 2).Nullable()
		table.String("input_applied_unit").Nullable()
		table.String("weather_notes").Nullable()
		table.Text("notes").Nullable()
		table.JSON("metrics").Nullable()
		table.Timestamps()

		table.Index("team_id", "farm_id", "log_date")
		table.Index("production_cycle_id", "log_date")
		table.Index("team_id", "domain", "log_date")
	})
}

func createFarmActivitiesTable(ctx context.Context) error {
	return schema.Create(ctx, "farm_activities", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("team_id").Constrained().CascadeOnDelete()
		table.ForeignID("farm_id").Constrained().CascadeOnDelete()
		table.ForeignID("production_unit_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("production_cycle_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("commodity_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("recorded_by_id").Nullable().References("users").NullOnDelete()
		table.Date("activity_date")
		table.String("activity_type")
		table.Text("description")
		table.Text("inputs_used").Nullable()
		table.Text("labour_used").Nullable()
		table.Decimal("cost", 12, 2).Nullable()
		table.Text("remarks").Nullable()
		table.Text("next_activity").Nullable()
		table.String("status").Default("planned")
		table.Text("internal_notes").Nullable()
		table.Text("investor_safe_summary").Nullable()
		table.String("source_type").Default("manual")
		table.BigInteger("source_reference_id").Unsigned().Nullable()
		table.Timestamps()

		table.Index("team_id", "activity_date")
		table.Index("farm_id", "production_cycle_id")
		table.Index("team_id", "status")
	})
}

func createFarmTasksTable(ctx context.Context) error {
	return schema.Create(ctx, "farm_tasks", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("team_id").Constrained().CascadeOnDelete()
		table.ForeignID("farm_id").Constrained().CascadeOnDelete()
		table.ForeignID("production_unit_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("production_cycle_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("assigned_to_id").Nullable().References("users").NullOnDelete()
		table.ForeignID("created_by_id").Nullable().References("users").NullOnDelete()
		table.ForeignID("completed_by_id").Nullable().References("users").NullOnDelete()
		table.String("title")
		table.String("activity_type").Nullable()
		table.Text("description").Nullable()
		table.Date("planned_for").Nullable()
		table.Date("due_on")
		table.Timestamp("reminder_at").Nullable()
		table.Timestamp("reminder_sent_at").Nullable()
		table.String("status").Default("planned")
		table.Text("status_reason").Nullable()
		table.Timestamp("completed_at").Nullable()
		table.Boolean("investor_visible").Default(false)
		table.Timestamps()

		table.Index("team_id", "due_on", "status")
		table.Index("farm_id", "production_cycle_id")
		table.Index("reminder_sent_at", "reminder_at")
	})
}
