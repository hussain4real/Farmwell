package models

import (
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
)

// CommodityProductionCycle holds pivot columns for commodity_production_cycle.
type CommodityProductionCycle struct {
	Role                   string           `json:"role"`
	ExpectedOutputQuantity *numeric.Decimal `json:"expected_output_quantity"`
	ExpectedOutputUnit     *string          `json:"expected_output_unit"`
	Notes                  *string          `json:"notes"`
	CreatedAt              time.Time        `json:"created_at"`
	UpdatedAt              time.Time        `json:"updated_at"`
}

// ProductionCycleCommodity pairs a Commodity with its cycle pivot attributes.
type ProductionCycleCommodity struct {
	Commodity
	Join CommodityProductionCycle `json:"join" model:"join"`
}

type ProductionCycle struct {
	model.Model

	ID                     int64            `json:"id"`
	TeamID                 int64            `json:"team_id"`
	FarmID                 int64            `json:"farm_id"`
	Name                   string           `json:"name"`
	Season                 *string          `json:"season"`
	FarmType               string           `json:"farm_type"`
	EnterpriseSubtype      *string          `json:"enterprise_subtype"`
	BreedOrVariety         *string          `json:"breed_or_variety"`
	ProductionMethod       *string          `json:"production_method"`
	PlannedStartOn         date.Date        `json:"planned_start_on"`
	PlannedEndOn           *date.Date       `json:"planned_end_on"`
	ActualStartOn          *date.Date       `json:"actual_start_on"`
	ActualEndOn            *date.Date       `json:"actual_end_on"`
	ExpectedOutputQuantity *numeric.Decimal `json:"expected_output_quantity"`
	ExpectedOutputUnit     *string          `json:"expected_output_unit"`
	InitialStockCount      *int64           `json:"initial_stock_count"`
	CurrentStockCount      *int64           `json:"current_stock_count"`
	InitialAverageWeightG  *numeric.Decimal `json:"initial_average_weight_g" db:"initial_average_weight_g"`
	TargetWeightG          *numeric.Decimal `json:"target_weight_g" db:"target_weight_g"`
	CurrentGrowthStage     *string          `json:"current_growth_stage"`
	Status                 string           `json:"status" db:",default"`
	PlanVersion            int64            `json:"plan_version" db:",default"`
	PlanSummary            *string          `json:"plan_summary"`
	CreatedAt              time.Time        `json:"created_at"`
	UpdatedAt              time.Time        `json:"updated_at"`

	Team                *Team                      `json:"team,omitzero" model:"belongs_to"`
	Farm                *Farm                      `json:"farm,omitzero" model:"belongs_to"`
	ProductionUnits     []ProductionUnit           `json:"production_units,omitzero" model:"belongs_to_many,table=production_cycle_production_unit,parent_column=production_cycle_id,related_column=production_unit_id"`
	Commodities         []ProductionCycleCommodity `json:"commodities,omitzero" model:"belongs_to_many,table=commodity_production_cycle,parent_column=production_cycle_id,related_column=commodity_id"`
	PlanChanges         []ProductionPlanChange     `json:"plan_changes,omitzero" model:"has_many"`
	FarmActivities      []FarmActivity             `json:"farm_activities,omitzero" model:"has_many"`
	FarmTasks           []FarmTask                 `json:"farm_tasks,omitzero" model:"has_many"`
	Budgets             []Budget                   `json:"budgets,omitzero" model:"has_many"`
	FundingPhases       []FundingPhase             `json:"funding_phases,omitzero" model:"has_many"`
	Expenses            []Expense                  `json:"expenses,omitzero" model:"has_many"`
	ExternalTransfers   []ExternalTransfer         `json:"external_transfers,omitzero" model:"has_many"`
	HarvestRecords      []HarvestRecord            `json:"harvest_records,omitzero" model:"has_many"`
	SaleRecords         []SaleRecord               `json:"sale_records,omitzero" model:"has_many"`
	DistributionRecords []DistributionRecord       `json:"distribution_records,omitzero" model:"has_many"`
	InvestorAgreements  []InvestorAgreement        `json:"investor_agreements,omitzero" model:"has_many"`
	ProductionLogs      []ProductionLog            `json:"production_logs,omitzero" model:"has_many"`
	HealthEvents        []HealthEvent              `json:"health_events,omitzero" model:"has_many"`
	InventoryMovements  []InventoryMovement        `json:"inventory_movements,omitzero" model:"has_many"`
}
