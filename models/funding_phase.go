package models

import (
	"time"

	"github.com/spatie/laravel-medialibrary-go"
	"go.laravel.com/date"
	"go.laravel.com/model"
)

const FundingPhaseEvidenceCollection = "milestone-evidence"

type FundingPhase struct {
	model.Model

	ID                            int64      `json:"id"`
	TeamID                        int64      `json:"team_id"`
	FarmID                        int64      `json:"farm_id"`
	ProductionCycleID             *int64     `json:"production_cycle_id"`
	BudgetID                      *int64     `json:"budget_id"`
	InvestorAgreementID           *int64     `json:"investor_agreement_id"`
	CreatedByID                   *int64     `json:"created_by_id"`
	Name                          string     `json:"name"`
	Milestone                     *string    `json:"milestone"`
	Status                        string     `json:"status" db:",default"`
	InvestorVisibilityStatus      string     `json:"investor_visibility_status" db:",default"`
	Currency                      string     `json:"currency"`
	PlannedAmountMinor            int64      `json:"planned_amount_minor" db:",default"`
	RequestedAmountMinor          int64      `json:"requested_amount_minor" db:",default"`
	ApprovedAmountMinor           int64      `json:"approved_amount_minor" db:",default"`
	ExternallyReleasedAmountMinor int64      `json:"externally_released_amount_minor" db:",default"`
	ExpectedOn                    *date.Date `json:"expected_on"`
	ReleasedOn                    *date.Date `json:"released_on"`
	Notes                         *string    `json:"notes"`
	CreatedAt                     time.Time  `json:"created_at"`
	UpdatedAt                     time.Time  `json:"updated_at"`

	Team              *Team                `json:"team,omitzero" model:"belongs_to"`
	Farm              *Farm                `json:"farm,omitzero" model:"belongs_to"`
	ProductionCycle   *ProductionCycle     `json:"production_cycle,omitzero" model:"belongs_to"`
	Budget            *Budget              `json:"budget,omitzero" model:"belongs_to"`
	InvestorAgreement *InvestorAgreement   `json:"investor_agreement,omitzero" model:"belongs_to"`
	CreatedBy         *User                `json:"created_by,omitzero" model:"belongs_to"`
	ApprovalRequests  []ApprovalRequest    `json:"approval_requests,omitzero" model:"morph_many,name=subject"`
	Expenses          []Expense            `json:"expenses,omitzero" model:"has_many"`
	ExternalTransfers []ExternalTransfer   `json:"external_transfers,omitzero" model:"has_many"`
	Media             []medialibrary.Media `json:"media,omitzero" model:"morph_many,name=owner"`
}

func (*FundingPhase) approvalSubject()        {}
func (*FundingPhase) investorCommentSubject() {}
