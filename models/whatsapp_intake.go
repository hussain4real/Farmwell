package models

import (
	"time"

	medialibrary "github.com/spatie/laravel-medialibrary-go"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
)

const WhatsappIntakeEvidenceCollection = "evidence"

// WhatsappIntake represents a staged WhatsApp field update awaiting review or conversion.
type WhatsappIntake struct {
	model.Model

	ID                            int64                    `json:"id"`
	TeamID                        int64                    `json:"team_id"`
	FarmID                        *int64                   `json:"farm_id"`
	ProductionUnitID              *int64                   `json:"production_unit_id"`
	ProductionCycleID             *int64                   `json:"production_cycle_id"`
	CommodityID                   *int64                   `json:"commodity_id"`
	ImportedByID                  *int64                   `json:"imported_by_id"`
	ReviewerID                    *int64                   `json:"reviewer_id"`
	ConvertedActivityID           *int64                   `json:"converted_activity_id"`
	SourceMessage                 string                   `json:"source_message"`
	SourceSender                  *string                  `json:"source_sender"`
	SourceDate                    *date.Date               `json:"source_date"`
	NormalizedActivityDate        *date.Date               `json:"normalized_activity_date"`
	NormalizedActivityType        *string                  `json:"normalized_activity_type"`
	NormalizedDescription         *string                  `json:"normalized_description"`
	NormalizedCost                *numeric.Decimal         `json:"normalized_cost"`
	NormalizedNextActivity        *string                  `json:"normalized_next_activity"`
	NormalizedInvestorSafeSummary *string                  `json:"normalized_investor_safe_summary"`
	ReviewStatus                  string                   `json:"review_status" db:",default"`
	ReviewedAt                    *time.Time               `json:"reviewed_at"`
	RejectionReason               *string                  `json:"rejection_reason"`
	AiTriage                      *db.JSON[map[string]any] `json:"ai_triage"`
	CreatedAt                     time.Time                `json:"created_at"`
	UpdatedAt                     time.Time                `json:"updated_at"`

	Team              *Team                `json:"team,omitzero" model:"belongs_to"`
	Farm              *Farm                `json:"farm,omitzero" model:"belongs_to"`
	ProductionUnit    *ProductionUnit      `json:"production_unit,omitzero" model:"belongs_to"`
	ProductionCycle   *ProductionCycle     `json:"production_cycle,omitzero" model:"belongs_to"`
	Commodity         *Commodity           `json:"commodity,omitzero" model:"belongs_to"`
	ImportedBy        *User                `json:"imported_by,omitzero" model:"belongs_to,foreign_key=imported_by_id"`
	Reviewer          *User                `json:"reviewer,omitzero" model:"belongs_to,foreign_key=reviewer_id"`
	ConvertedActivity *FarmActivity        `json:"converted_activity,omitzero" model:"belongs_to,foreign_key=converted_activity_id"`
	Media             []medialibrary.Media `json:"media,omitzero" model:"morph_many,name=owner"`
}

func (WhatsappIntake) MorphName() string {
	return "whatsapp_intake"
}
