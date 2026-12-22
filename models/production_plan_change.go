package models

import (
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

type ProductionPlanChange struct {
	model.Model

	ID                       int64                    `json:"id"`
	TeamID                   int64                    `json:"team_id"`
	ProductionCycleID        int64                    `json:"production_cycle_id"`
	InvestorAgreementID      *int64                   `json:"investor_agreement_id"`
	ActorID                  *int64                   `json:"actor_id"`
	ChangeType               string                   `json:"change_type"`
	Reason                   string                   `json:"reason"`
	Impact                   string                   `json:"impact"`
	InvestorSafeSummary      *string                  `json:"investor_safe_summary"`
	InvestorVisibilityStatus string                   `json:"investor_visibility_status" db:",default"`
	OldValues                *db.JSON[map[string]any] `json:"old_values"`
	NewValues                *db.JSON[map[string]any] `json:"new_values"`
	CreatedAt                time.Time                `json:"created_at"`
	UpdatedAt                time.Time                `json:"updated_at"`

	Team              *Team              `json:"team,omitzero" model:"belongs_to"`
	ProductionCycle   *ProductionCycle   `json:"production_cycle,omitzero" model:"belongs_to"`
	InvestorAgreement *InvestorAgreement `json:"investor_agreement,omitzero" model:"belongs_to"`
	Actor             *User              `json:"actor,omitzero" model:"belongs_to"`
}

func (*ProductionPlanChange) approvalSubject()        {}
func (*ProductionPlanChange) investorCommentSubject() {}
