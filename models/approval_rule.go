package models

import (
	"time"

	"go.laravel.com/model"
)

type ApprovalRule struct {
	model.Model

	ID                   int64     `json:"id"`
	TeamID               int64     `json:"team_id"`
	InvestorAgreementID  *int64    `json:"investor_agreement_id"`
	ExpenseCategoryID    *int64    `json:"expense_category_id"`
	FundingPhaseID       *int64    `json:"funding_phase_id"`
	CreatedByID          *int64    `json:"created_by_id"`
	Name                 string    `json:"name"`
	RequestType          string    `json:"request_type" db:",default"`
	TriggerType          string    `json:"trigger_type" db:",default"`
	ThresholdAmountMinor *int64    `json:"threshold_amount_minor"`
	Currency             string    `json:"currency" db:",default"`
	FarmType             *string   `json:"farm_type"`
	IsActive             *bool     `json:"is_active" db:",default"`
	Notes                *string   `json:"notes"`
	CreatedAt            time.Time `json:"created_at"`
	UpdatedAt            time.Time `json:"updated_at"`

	Team              *Team              `json:"team,omitzero" model:"belongs_to"`
	InvestorAgreement *InvestorAgreement `json:"investor_agreement,omitzero" model:"belongs_to"`
	ExpenseCategory   *ExpenseCategory   `json:"expense_category,omitzero" model:"belongs_to"`
	FundingPhase      *FundingPhase      `json:"funding_phase,omitzero" model:"belongs_to"`
	CreatedBy         *User              `json:"created_by,omitzero" model:"belongs_to"`
}
