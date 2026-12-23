package models

import (
	"time"

	"github.com/spatie/laravel-medialibrary-go"
	"go.laravel.com/date"
	"go.laravel.com/model"
)

const InvestorAgreementDocumentsCollection = "agreement_documents"

type InvestorAgreement struct {
	model.Model

	ID                            int64      `json:"id"`
	TeamID                        int64      `json:"team_id"`
	InvestorID                    int64      `json:"investor_id"`
	FarmID                        int64      `json:"farm_id"`
	ProductionCycleID             *int64     `json:"production_cycle_id"`
	CreatedByID                   *int64     `json:"created_by_id"`
	Title                         string     `json:"title"`
	Status                        string     `json:"status" db:",default"`
	Currency                      string     `json:"currency"`
	AmountCommittedMinor          int64      `json:"amount_committed_minor" db:",default"`
	AmountFundedMinor             int64      `json:"amount_funded_minor" db:",default"`
	CapitalRecoveryRule           string     `json:"capital_recovery_rule" db:",default"`
	InvestorProfitSharePercentage int64      `json:"investor_profit_share_percentage"`
	FarmProfitSharePercentage     int64      `json:"farm_profit_share_percentage"`
	FundingModel                  *string    `json:"funding_model"`
	RoleResponsibilities          *string    `json:"role_responsibilities"`
	PublicNotes                   *string    `json:"public_notes"`
	InternalNotes                 *string    `json:"internal_notes"`
	StartsOn                      *date.Date `json:"starts_on"`
	EndsOn                        *date.Date `json:"ends_on"`
	SignedAt                      *time.Time `json:"signed_at"`
	CreatedAt                     time.Time  `json:"created_at"`
	UpdatedAt                     time.Time  `json:"updated_at"`

	Team                *Team                `json:"team,omitzero" model:"belongs_to"`
	Investor            *User                `json:"investor,omitzero" model:"belongs_to"`
	Farm                *Farm                `json:"farm,omitzero" model:"belongs_to"`
	ProductionCycle     *ProductionCycle     `json:"production_cycle,omitzero" model:"belongs_to"`
	CreatedBy           *User                `json:"created_by,omitzero" model:"belongs_to"`
	FundingPhases       []FundingPhase       `json:"funding_phases,omitzero" model:"has_many"`
	Expenses            []Expense            `json:"expenses,omitzero" model:"has_many"`
	ExternalTransfers   []ExternalTransfer   `json:"external_transfers,omitzero" model:"has_many"`
	HarvestRecords      []HarvestRecord      `json:"harvest_records,omitzero" model:"has_many"`
	SaleRecords         []SaleRecord         `json:"sale_records,omitzero" model:"has_many"`
	DistributionRecords []DistributionRecord `json:"distribution_records,omitzero" model:"has_many"`
	ApprovalRequests    []ApprovalRequest    `json:"approval_requests,omitzero" model:"has_many"`
	InvestorComments    []InvestorComment    `json:"investor_comments,omitzero" model:"has_many"`
	Media               []medialibrary.Media `json:"media,omitzero" model:"morph_many,name=owner"`
}
