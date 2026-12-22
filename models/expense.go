package models

import (
	"time"

	"github.com/spatie/laravel-medialibrary-go"
	"go.laravel.com/date"
	"go.laravel.com/model"
)

const ExpenseReceiptsCollection = "receipts"

type Expense struct {
	model.Model

	ID                       int64     `json:"id"`
	TeamID                   int64     `json:"team_id"`
	FarmID                   int64     `json:"farm_id"`
	ProductionCycleID        *int64    `json:"production_cycle_id"`
	BudgetID                 *int64    `json:"budget_id"`
	BudgetLineID             *int64    `json:"budget_line_id"`
	FundingPhaseID           *int64    `json:"funding_phase_id"`
	InvestorAgreementID      *int64    `json:"investor_agreement_id"`
	ExpenseCategoryID        int64     `json:"expense_category_id"`
	FarmActivityID           *int64    `json:"farm_activity_id"`
	RecordedByID             *int64    `json:"recorded_by_id"`
	IncurredOn               date.Date `json:"incurred_on"`
	Vendor                   *string   `json:"vendor"`
	PaymentMethod            *string   `json:"payment_method"`
	Description              string    `json:"description"`
	AmountMinor              int64     `json:"amount_minor"`
	Currency                 string    `json:"currency"`
	Status                   string    `json:"status" db:",default"`
	InvestorVisibilityStatus string    `json:"investor_visibility_status" db:",default"`
	Notes                    *string   `json:"notes"`
	CreatedAt                time.Time `json:"created_at"`
	UpdatedAt                time.Time `json:"updated_at"`

	Team               *Team                `json:"team,omitzero" model:"belongs_to"`
	Farm               *Farm                `json:"farm,omitzero" model:"belongs_to"`
	ProductionCycle    *ProductionCycle     `json:"production_cycle,omitzero" model:"belongs_to"`
	Budget             *Budget              `json:"budget,omitzero" model:"belongs_to"`
	BudgetLine         *BudgetLine          `json:"budget_line,omitzero" model:"belongs_to"`
	FundingPhase       *FundingPhase        `json:"funding_phase,omitzero" model:"belongs_to"`
	InvestorAgreement  *InvestorAgreement   `json:"investor_agreement,omitzero" model:"belongs_to"`
	ExpenseCategory    *ExpenseCategory     `json:"expense_category,omitzero" model:"belongs_to"`
	FarmActivity       *FarmActivity        `json:"farm_activity,omitzero" model:"belongs_to"`
	RecordedBy         *User                `json:"recorded_by,omitzero" model:"belongs_to"`
	ApprovalRequests   []ApprovalRequest    `json:"approval_requests,omitzero" model:"morph_many,name=subject"`
	InventoryMovements []InventoryMovement  `json:"inventory_movements,omitzero" model:"has_many"`
	ExternalTransfers  []ExternalTransfer   `json:"external_transfers,omitzero" model:"has_many"`
	Media              []medialibrary.Media `json:"media,omitzero" model:"morph_many,name=owner"`
}

func (*Expense) approvalSubject()        {}
func (*Expense) investorCommentSubject() {}
