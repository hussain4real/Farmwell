package models

import (
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
)

// ReportArtifact stores a generated PDF or XLSX report artifact scoped to a team.
type ReportArtifact struct {
	model.Model

	ID                  int64                    `json:"id"`
	TeamID              int64                    `json:"team_id"`
	InvestorAgreementID *int64                   `json:"investor_agreement_id"`
	GeneratedByID       int64                    `json:"generated_by_id"`
	FarmID              int64                    `json:"farm_id"`
	ProductionCycleID   *int64                   `json:"production_cycle_id"`
	Type                string                   `json:"type"`
	PeriodStart         date.Date                `json:"period_start"`
	PeriodEnd           date.Date                `json:"period_end"`
	Document            string                   `json:"-"`
	Filters             *db.JSON[map[string]any] `json:"filters"`
	Status              string                   `json:"status" db:",default"`
	FailureMessage      *string                  `json:"failure_message"`
	GeneratedAt         *time.Time               `json:"generated_at"`
	CreatedAt           time.Time                `json:"created_at"`
	UpdatedAt           time.Time                `json:"updated_at"`

	Team              *Team              `json:"team,omitzero" model:"belongs_to"`
	InvestorAgreement *InvestorAgreement `json:"investor_agreement,omitzero" model:"belongs_to"`
	GeneratedBy       *User              `json:"generated_by,omitzero" model:"belongs_to,foreign_key=generated_by_id"`
	Farm              *Farm              `json:"farm,omitzero" model:"belongs_to"`
	ProductionCycle   *ProductionCycle   `json:"production_cycle,omitzero" model:"belongs_to"`
}
