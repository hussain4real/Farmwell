package models

import (
	"time"

	"go.laravel.com/model"
)

type DistributionRecord struct {
	model.Model

	ID                            int64      `json:"id"`
	TeamID                        int64      `json:"team_id"`
	FarmID                        int64      `json:"farm_id"`
	ProductionCycleID             *int64     `json:"production_cycle_id"`
	InvestorAgreementID           int64      `json:"investor_agreement_id"`
	SaleRecordID                  int64      `json:"sale_record_id"`
	ApprovalRequestID             *int64     `json:"approval_request_id"`
	SaleGrossAmountMinor          int64      `json:"sale_gross_amount_minor"`
	SaleNetAmountMinor            int64      `json:"sale_net_amount_minor"`
	PreviousCapitalRecoveredMinor int64      `json:"previous_capital_recovered_minor" db:",default"`
	CapitalRecoveredMinor         int64      `json:"capital_recovered_minor" db:",default"`
	UnrecoveredCapitalMinor       int64      `json:"unrecovered_capital_minor" db:",default"`
	GrossProfitMinor              int64      `json:"gross_profit_minor" db:",default"`
	NetProfitMinor                int64      `json:"net_profit_minor" db:",default"`
	InvestorProfitSharePercentage int64      `json:"investor_profit_share_percentage"`
	FarmProfitSharePercentage     int64      `json:"farm_profit_share_percentage"`
	InvestorShareMinor            int64      `json:"investor_share_minor" db:",default"`
	FarmShareMinor                int64      `json:"farm_share_minor" db:",default"`
	Currency                      string     `json:"currency"`
	Status                        string     `json:"status" db:",default"`
	InvestorVisibilityStatus      string     `json:"investor_visibility_status" db:",default"`
	CalculatedAt                  time.Time  `json:"calculated_at"`
	AcknowledgedAt                *time.Time `json:"acknowledged_at"`
	PaidAt                        *time.Time `json:"paid_at"`
	Notes                         *string    `json:"notes"`
	CreatedAt                     time.Time  `json:"created_at"`
	UpdatedAt                     time.Time  `json:"updated_at"`

	Team              *Team              `json:"team,omitzero" model:"belongs_to"`
	Farm              *Farm              `json:"farm,omitzero" model:"belongs_to"`
	ProductionCycle   *ProductionCycle   `json:"production_cycle,omitzero" model:"belongs_to"`
	InvestorAgreement *InvestorAgreement `json:"investor_agreement,omitzero" model:"belongs_to"`
	SaleRecord        *SaleRecord        `json:"sale_record,omitzero" model:"belongs_to"`
	ApprovalRequest   *ApprovalRequest   `json:"approval_request,omitzero" model:"belongs_to"`
}

func (*DistributionRecord) approvalSubject()        {}
func (*DistributionRecord) investorCommentSubject() {}
