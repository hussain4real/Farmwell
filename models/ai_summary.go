package models

import (
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

// AiSummary stores an AI-generated draft or published summary for investor or operations workflows.
type AiSummary struct {
	model.Model

	ID                  int64                      `json:"id"`
	TeamID              int64                      `json:"team_id"`
	InvestorAgreementID *int64                     `json:"investor_agreement_id"`
	FarmID              *int64                     `json:"farm_id"`
	ProductionCycleID   *int64                     `json:"production_cycle_id"`
	WhatsappIntakeID    *int64                     `json:"whatsapp_intake_id"`
	RequestedByID       *int64                     `json:"requested_by_id"`
	Type                string                     `json:"type" db:",default"`
	Status              string                     `json:"status" db:",default"`
	Prompt              *string                    `json:"prompt"`
	InputText           *string                    `json:"input_text"`
	SourceActivityIDs   *db.JSON[[]int64]          `json:"source_activity_ids"`
	SourceRecords       *db.JSON[map[string]any]   `json:"source_records"`
	SourceSnapshot      *db.JSON[[]map[string]any] `json:"source_snapshot"`
	GenerationContext   *db.JSON[map[string]any]   `json:"generation_context"`
	GuardrailReport     *db.JSON[map[string]any]   `json:"guardrail_report"`
	GeneratedText       *string                    `json:"generated_text"`
	FinalText           *string                    `json:"final_text"`
	ReviewedByID        *int64                     `json:"reviewed_by_id"`
	ReviewedAt          *time.Time                 `json:"reviewed_at"`
	PublishedByID       *int64                     `json:"published_by_id"`
	PublishedAt         *time.Time                 `json:"published_at"`
	CreatedAt           time.Time                  `json:"created_at"`
	UpdatedAt           time.Time                  `json:"updated_at"`

	Team              *Team              `json:"team,omitzero" model:"belongs_to"`
	InvestorAgreement *InvestorAgreement `json:"investor_agreement,omitzero" model:"belongs_to"`
	Farm              *Farm              `json:"farm,omitzero" model:"belongs_to"`
	ProductionCycle   *ProductionCycle   `json:"production_cycle,omitzero" model:"belongs_to"`
	WhatsappIntake    *WhatsappIntake    `json:"whatsapp_intake,omitzero" model:"belongs_to"`
	RequestedBy       *User              `json:"requested_by,omitzero" model:"belongs_to,foreign_key=requested_by_id"`
	ReviewedBy        *User              `json:"reviewed_by,omitzero" model:"belongs_to,foreign_key=reviewed_by_id"`
	PublishedBy       *User              `json:"published_by,omitzero" model:"belongs_to,foreign_key=published_by_id"`
}
