package models

import (
	"time"

	"github.com/spatie/laravel-medialibrary-go"
	"go.laravel.com/date"
	"go.laravel.com/model"
)

const ExternalTransferProofCollection = "transfer_proof"

type ExternalTransfer struct {
	model.Model

	ID                       int64     `json:"id"`
	TeamID                   int64     `json:"team_id"`
	FarmID                   int64     `json:"farm_id"`
	ProductionCycleID        *int64    `json:"production_cycle_id"`
	BudgetID                 *int64    `json:"budget_id"`
	FundingPhaseID           *int64    `json:"funding_phase_id"`
	ExpenseID                *int64    `json:"expense_id"`
	InvestorAgreementID      *int64    `json:"investor_agreement_id"`
	RecordedByID             *int64    `json:"recorded_by_id"`
	Direction                string    `json:"direction"`
	TransferType             string    `json:"transfer_type"`
	Status                   string    `json:"status" db:",default"`
	InvestorVisibilityStatus string    `json:"investor_visibility_status" db:",default"`
	CounterpartyName         *string   `json:"counterparty_name"`
	Reference                *string   `json:"reference"`
	AmountMinor              int64     `json:"amount_minor"`
	Currency                 string    `json:"currency"`
	TransferredOn            date.Date `json:"transferred_on"`
	Notes                    *string   `json:"notes"`
	CreatedAt                time.Time `json:"created_at"`
	UpdatedAt                time.Time `json:"updated_at"`

	Team              *Team                    `json:"team,omitzero" model:"belongs_to"`
	Farm              *Farm                    `json:"farm,omitzero" model:"belongs_to"`
	ProductionCycle   *ProductionCycle         `json:"production_cycle,omitzero" model:"belongs_to"`
	Budget            *Budget                  `json:"budget,omitzero" model:"belongs_to"`
	FundingPhase      *FundingPhase            `json:"funding_phase,omitzero" model:"belongs_to"`
	Expense           *Expense                 `json:"expense,omitzero" model:"belongs_to"`
	InvestorAgreement *InvestorAgreement       `json:"investor_agreement,omitzero" model:"belongs_to"`
	RecordedBy        *User                    `json:"recorded_by,omitzero" model:"belongs_to"`
	Reconciliations   []TransferReconciliation `json:"reconciliations,omitzero" model:"has_many"`
	Media             []medialibrary.Media     `json:"media,omitzero" model:"morph_many,name=owner"`
}

func (*ExternalTransfer) approvalSubject()        {}
func (*ExternalTransfer) investorCommentSubject() {}
