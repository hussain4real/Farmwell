package models

import (
	"time"

	"github.com/spatie/laravel-medialibrary-go"
	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
)

const SaleRecordEvidenceCollection = "sale_evidence"

type SaleRecord struct {
	model.Model

	ID                       int64           `json:"id"`
	TeamID                   int64           `json:"team_id"`
	FarmID                   int64           `json:"farm_id"`
	ProductionCycleID        *int64          `json:"production_cycle_id"`
	HarvestRecordID          int64           `json:"harvest_record_id"`
	CommodityID              int64           `json:"commodity_id"`
	InvestorAgreementID      *int64          `json:"investor_agreement_id"`
	RecordedByID             *int64          `json:"recorded_by_id"`
	SoldOn                   date.Date       `json:"sold_on"`
	BuyerName                string          `json:"buyer_name"`
	Quantity                 numeric.Decimal `json:"quantity"`
	QuantityUnit             string          `json:"quantity_unit"`
	UnitPriceMinor           int64           `json:"unit_price_minor"`
	GrossAmountMinor         int64           `json:"gross_amount_minor"`
	DeductionAmountMinor     int64           `json:"deduction_amount_minor" db:",default"`
	NetAmountMinor           int64           `json:"net_amount_minor"`
	Currency                 string          `json:"currency"`
	PaymentStatus            string          `json:"payment_status" db:",default"`
	Reference                *string         `json:"reference"`
	InvestorVisibilityStatus string          `json:"investor_visibility_status" db:",default"`
	Notes                    *string         `json:"notes"`
	CreatedAt                time.Time       `json:"created_at"`
	UpdatedAt                time.Time       `json:"updated_at"`

	Team               *Team                `json:"team,omitzero" model:"belongs_to"`
	Farm               *Farm                `json:"farm,omitzero" model:"belongs_to"`
	ProductionCycle    *ProductionCycle     `json:"production_cycle,omitzero" model:"belongs_to"`
	HarvestRecord      *HarvestRecord       `json:"harvest_record,omitzero" model:"belongs_to"`
	Commodity          *Commodity           `json:"commodity,omitzero" model:"belongs_to"`
	InvestorAgreement  *InvestorAgreement   `json:"investor_agreement,omitzero" model:"belongs_to"`
	RecordedBy         *User                `json:"recorded_by,omitzero" model:"belongs_to"`
	DistributionRecord *DistributionRecord  `json:"distribution_record,omitzero" model:"has_one"`
	Media              []medialibrary.Media `json:"media,omitzero" model:"morph_many,name=owner"`
}

func (*SaleRecord) approvalSubject()        {}
func (*SaleRecord) investorCommentSubject() {}
