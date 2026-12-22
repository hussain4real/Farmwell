package models

import (
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
)

type InventoryMovement struct {
	model.Model

	ID                int64           `json:"id"`
	TeamID            int64           `json:"team_id"`
	InventoryItemID   int64           `json:"inventory_item_id"`
	FarmID            *int64          `json:"farm_id"`
	ProductionCycleID *int64          `json:"production_cycle_id"`
	ProductionLogID   *int64          `json:"production_log_id"`
	ExpenseID         *int64          `json:"expense_id"`
	RecordedByID      *int64          `json:"recorded_by_id"`
	MovementType      string          `json:"movement_type"`
	Quantity          numeric.Decimal `json:"quantity"`
	UnitCostMinor     *int64          `json:"unit_cost_minor"`
	TotalCostMinor    int64           `json:"total_cost_minor" db:",default"`
	Currency          string          `json:"currency"`
	MovementDate      date.Date       `json:"movement_date"`
	Reference         *string         `json:"reference"`
	Notes             *string         `json:"notes"`
	CreatedAt         time.Time       `json:"created_at"`
	UpdatedAt         time.Time       `json:"updated_at"`

	Team            *Team            `json:"team,omitzero" model:"belongs_to"`
	InventoryItem   *InventoryItem   `json:"inventory_item,omitzero" model:"belongs_to"`
	Farm            *Farm            `json:"farm,omitzero" model:"belongs_to"`
	ProductionCycle *ProductionCycle `json:"production_cycle,omitzero" model:"belongs_to"`
	ProductionLog   *ProductionLog   `json:"production_log,omitzero" model:"belongs_to"`
	Expense         *Expense         `json:"expense,omitzero" model:"belongs_to"`
	RecordedBy      *User            `json:"recorded_by,omitzero" model:"belongs_to"`
}
