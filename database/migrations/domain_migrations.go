package migrations

import "go.laravel.com/db"

// DomainMigrations registers all Farmwell domain tables in strict topological
// foreign-key order using lexicographically sorted names between
// CoreBaseMigrations (< 2026_06_01) and CoreDependentMigrations (> 2026_06_01).
var DomainMigrations = []db.Migration{
	{Name: "2026_06_01_000001_create_commodities_table", Run: createCommoditiesTable},
	{Name: "2026_06_01_000002_create_farms_table", Run: createFarmsTable},
	{Name: "2026_06_01_000003_create_production_units_table", Run: createProductionUnitsTable},
	{Name: "2026_06_01_000004_create_production_cycles_table", Run: createProductionCyclesTable},
	{Name: "2026_06_01_000005_create_commodity_production_cycle_table", Run: createCommodityProductionCycleTable},
	{Name: "2026_06_01_000006_create_production_cycle_production_unit_table", Run: createProductionCycleProductionUnitTable},
	{Name: "2026_06_01_000007_create_production_logs_table", Run: createProductionLogsTable},
	{Name: "2026_06_01_000008_create_farm_activities_table", Run: createFarmActivitiesTable},
	{Name: "2026_06_01_000009_create_farm_tasks_table", Run: createFarmTasksTable},
	{Name: "2026_06_01_000010_create_inventory_items_table", Run: createInventoryItemsTable},
	{Name: "2026_06_01_000011_create_health_events_table", Run: createHealthEventsTable},
	{Name: "2026_06_01_000012_create_expense_categories_table", Run: createExpenseCategoriesTable},
	{Name: "2026_06_01_000013_create_budgets_table", Run: createBudgetsTable},
	{Name: "2026_06_01_000014_create_budget_lines_table", Run: createBudgetLinesTable},
	{Name: "2026_06_01_000015_create_investor_agreements_table", Run: createInvestorAgreementsTable},
	{Name: "2026_06_01_000016_create_production_plan_changes_table", Run: createProductionPlanChangesTable},
	{Name: "2026_06_01_000017_create_funding_phases_table", Run: createFundingPhasesTable},
	{Name: "2026_06_01_000018_create_expenses_table", Run: createExpensesTable},
	{Name: "2026_06_01_000019_create_inventory_movements_table", Run: createInventoryMovementsTable},
	{Name: "2026_06_01_000020_create_external_transfers_table", Run: createExternalTransfersTable},
	{Name: "2026_06_01_000021_create_transfer_reconciliations_table", Run: createTransferReconciliationsTable},
	{Name: "2026_06_01_000022_create_approval_rules_table", Run: createApprovalRulesTable},
	{Name: "2026_06_01_000023_create_approval_requests_table", Run: createApprovalRequestsTable},
	{Name: "2026_06_01_000024_create_investor_comments_table", Run: createInvestorCommentsTable},
	{Name: "2026_06_01_000025_create_harvest_records_table", Run: createHarvestRecordsTable},
	{Name: "2026_06_01_000026_create_sale_records_table", Run: createSaleRecordsTable},
	{Name: "2026_06_01_000027_create_distribution_records_table", Run: createDistributionRecordsTable},
}
