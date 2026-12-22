package models

import (
	"time"

	"github.com/spatie/laravel-medialibrary-go"
	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
)

const HarvestRecordEvidenceCollection = "harvest_evidence"

type HarvestRecord struct {
	model.Model

	ID                       int64           `json:"id"`
	TeamID                   int64           `json:"team_id"`
	FarmID                   int64           `json:"farm_id"`
	ProductionUnitID         *int64          `json:"production_unit_id"`
	ProductionCycleID        *int64          `json:"production_cycle_id"`
	CommodityID              int64           `json:"commodity_id"`
	InvestorAgreementID      *int64          `json:"investor_agreement_id"`
	RecordedByID             *int64          `json:"recorded_by_id"`
	HarvestedOn              date.Date       `json:"harvested_on"`
	Stage                    string          `json:"stage" db:",default"`
	SequenceNumber           int64           `json:"sequence_number" db:",default"`
	Quantity                 numeric.Decimal `json:"quantity"`
	QuantityUnit             string          `json:"quantity_unit"`
	QualityNotes             *string         `json:"quality_notes"`
	LabourCostMinor          int64           `json:"labour_cost_minor" db:",default"`
	Currency                 string          `json:"currency"`
	Status                   string          `json:"status" db:",default"`
	InvestorVisibilityStatus string          `json:"investor_visibility_status" db:",default"`
	Notes                    *string         `json:"notes"`
	CreatedAt                time.Time       `json:"created_at"`
	UpdatedAt                time.Time       `json:"updated_at"`

	Team              *Team                `json:"team,omitzero" model:"belongs_to"`
	Farm              *Farm                `json:"farm,omitzero" model:"belongs_to"`
	ProductionUnit    *ProductionUnit      `json:"production_unit,omitzero" model:"belongs_to"`
	ProductionCycle   *ProductionCycle     `json:"production_cycle,omitzero" model:"belongs_to"`
	Commodity         *Commodity           `json:"commodity,omitzero" model:"belongs_to"`
	InvestorAgreement *InvestorAgreement   `json:"investor_agreement,omitzero" model:"belongs_to"`
	RecordedBy        *User                `json:"recorded_by,omitzero" model:"belongs_to"`
	SaleRecords       []SaleRecord         `json:"sale_records,omitzero" model:"has_many"`
	Media             []medialibrary.Media `json:"media,omitzero" model:"morph_many,name=owner"`
}

func (*HarvestRecord) approvalSubject()        {}
func (*HarvestRecord) investorCommentSubject() {}
