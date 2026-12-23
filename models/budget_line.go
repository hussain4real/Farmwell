package models

import (
	"time"

	"go.laravel.com/model"
)

type BudgetLine struct {
	model.Model

	ID                 int64     `json:"id"`
	TeamID             int64     `json:"team_id"`
	FarmID             int64     `json:"farm_id"`
	ProductionCycleID  *int64    `json:"production_cycle_id"`
	BudgetID           int64     `json:"budget_id"`
	ExpenseCategoryID  *int64    `json:"expense_category_id"`
	Description        string    `json:"description"`
	PlannedAmountMinor int64     `json:"planned_amount_minor"`
	Currency           string    `json:"currency"`
	SortOrder          int64     `json:"sort_order" db:",default"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`

	Team            *Team            `json:"team,omitzero" model:"belongs_to"`
	Farm            *Farm            `json:"farm,omitzero" model:"belongs_to"`
	ProductionCycle *ProductionCycle `json:"production_cycle,omitzero" model:"belongs_to"`
	Budget          *Budget          `json:"budget,omitzero" model:"belongs_to"`
	ExpenseCategory *ExpenseCategory `json:"expense_category,omitzero" model:"belongs_to"`
	Expenses        []Expense        `json:"expenses,omitzero" model:"has_many"`
}
