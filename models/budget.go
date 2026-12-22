package models

import (
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"
)

type Budget struct {
	model.Model

	ID                int64      `json:"id"`
	TeamID            int64      `json:"team_id"`
	FarmID            int64      `json:"farm_id"`
	ProductionCycleID *int64     `json:"production_cycle_id"`
	CreatedByID       *int64     `json:"created_by_id"`
	ApprovedByID      *int64     `json:"approved_by_id"`
	Name              string     `json:"name"`
	Status            string     `json:"status" db:",default"`
	Currency          string     `json:"currency"`
	PeriodStartOn     *date.Date `json:"period_start_on"`
	PeriodEndOn       *date.Date `json:"period_end_on"`
	Notes             *string    `json:"notes"`
	ApprovedAt        *time.Time `json:"approved_at"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at"`

	Team            *Team            `json:"team,omitzero" model:"belongs_to"`
	Farm            *Farm            `json:"farm,omitzero" model:"belongs_to"`
	ProductionCycle *ProductionCycle `json:"production_cycle,omitzero" model:"belongs_to"`
	CreatedBy       *User            `json:"created_by,omitzero" model:"belongs_to"`
	ApprovedBy      *User            `json:"approved_by,omitzero" model:"belongs_to"`
	BudgetLines     []BudgetLine     `json:"budget_lines,omitzero" model:"has_many"`
	FundingPhases   []FundingPhase   `json:"funding_phases,omitzero" model:"has_many"`
	Expenses        []Expense        `json:"expenses,omitzero" model:"has_many"`
}
