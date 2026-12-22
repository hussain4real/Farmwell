package models

import (
	"time"

	"go.laravel.com/model"
)

type ExpenseCategory struct {
	model.Model

	ID                       int64     `json:"id"`
	TeamID                   int64     `json:"team_id"`
	Name                     string    `json:"name"`
	Slug                     string    `json:"slug"`
	SortOrder                int64     `json:"sort_order" db:",default"`
	IsActive                 *bool     `json:"is_active" db:",default"`
	RequiresInvestorApproval bool      `json:"requires_investor_approval" db:",default"`
	CreatedAt                time.Time `json:"created_at"`
	UpdatedAt                time.Time `json:"updated_at"`

	Team        *Team        `json:"team,omitzero" model:"belongs_to"`
	BudgetLines []BudgetLine `json:"budget_lines,omitzero" model:"has_many"`
	Expenses    []Expense    `json:"expenses,omitzero" model:"has_many"`
}
