package models

import (
	"slices"
	"time"

	"github.com/spatie/laravel-medialibrary-go"
	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
)

const FarmActivityEvidenceCollection = "evidence"

var farmActivityInvestorPhotoMIMETypes = []string{"image/jpeg", "image/png", "image/webp"}

type FarmActivity struct {
	model.Model

	ID                  int64            `json:"id"`
	TeamID              int64            `json:"team_id"`
	FarmID              int64            `json:"farm_id"`
	ProductionUnitID    *int64           `json:"production_unit_id"`
	ProductionCycleID   *int64           `json:"production_cycle_id"`
	CommodityID         *int64           `json:"commodity_id"`
	RecordedByID        *int64           `json:"recorded_by_id"`
	ActivityDate        date.Date        `json:"activity_date"`
	ActivityType        string           `json:"activity_type"`
	Description         string           `json:"description"`
	InputsUsed          *string          `json:"inputs_used"`
	LabourUsed          *string          `json:"labour_used"`
	Cost                *numeric.Decimal `json:"cost"`
	Remarks             *string          `json:"remarks"`
	NextActivity        *string          `json:"next_activity"`
	Status              string           `json:"status" db:",default"`
	InternalNotes       *string          `json:"internal_notes"`
	InvestorSafeSummary *string          `json:"investor_safe_summary"`
	SourceType          string           `json:"source_type" db:",default"`
	SourceReferenceID   *int64           `json:"source_reference_id"`
	CreatedAt           time.Time        `json:"created_at"`
	UpdatedAt           time.Time        `json:"updated_at"`

	Team            *Team                `json:"team,omitzero" model:"belongs_to"`
	Farm            *Farm                `json:"farm,omitzero" model:"belongs_to"`
	ProductionUnit  *ProductionUnit      `json:"production_unit,omitzero" model:"belongs_to"`
	ProductionCycle *ProductionCycle     `json:"production_cycle,omitzero" model:"belongs_to"`
	Commodity       *Commodity           `json:"commodity,omitzero" model:"belongs_to"`
	RecordedBy      *User                `json:"recorded_by,omitzero" model:"belongs_to"`
	Media           []medialibrary.Media `json:"media,omitzero" model:"morph_many,name=owner"`
}

// SharesEvidenceWithInvestors reports whether a media item attached to this activity is visible to investors.
func (a FarmActivity) SharesEvidenceWithInvestors(media medialibrary.Media) bool {
	visibility, _ := media.CustomProperty("visibility")
	visStr, _ := visibility.(string)

	return media.CollectionName == FarmActivityEvidenceCollection &&
		visStr == "investor_visible" &&
		(a.InvestorSafeSummary != nil || slices.Contains(farmActivityInvestorPhotoMIMETypes, media.MIMEType))
}

func (*FarmActivity) investorCommentSubject() {}
