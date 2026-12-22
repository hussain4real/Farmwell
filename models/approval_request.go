package models

import (
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

// ApprovalSubject is implemented by models that can be attached as an ApprovalRequest subject.
type ApprovalSubject interface {
	approvalSubject()
}

type ApprovalRequest struct {
	model.Model

	ID                   int64                    `json:"id"`
	TeamID               int64                    `json:"team_id"`
	InvestorAgreementID  int64                    `json:"investor_agreement_id"`
	ApprovalRuleID       *int64                   `json:"approval_rule_id"`
	FarmID               *int64                   `json:"farm_id"`
	ProductionCycleID    *int64                   `json:"production_cycle_id"`
	ExpenseCategoryID    *int64                   `json:"expense_category_id"`
	RequestedByID        *int64                   `json:"requested_by_id"`
	DecidedByID          *int64                   `json:"decided_by_id"`
	SubjectType          *string                  `json:"subject_type"`
	SubjectID            *int64                   `json:"subject_id"`
	RequestType          string                   `json:"request_type"`
	TriggerType          string                   `json:"trigger_type"`
	Status               string                   `json:"status" db:",default"`
	ThresholdAmountMinor *int64                   `json:"threshold_amount_minor"`
	RequestedAmountMinor int64                    `json:"requested_amount_minor" db:",default"`
	ApprovedAmountMinor  *int64                   `json:"approved_amount_minor"`
	Currency             string                   `json:"currency"`
	RequesterComment     *string                  `json:"requester_comment"`
	DecisionComment      *string                  `json:"decision_comment"`
	AIRiskAssessment     *db.JSON[map[string]any] `json:"ai_risk_assessment" db:"ai_risk_assessment"`
	RequestedAt          time.Time                `json:"requested_at"`
	DecidedAt            *time.Time               `json:"decided_at"`
	CreatedAt            time.Time                `json:"created_at"`
	UpdatedAt            time.Time                `json:"updated_at"`

	Team                 *Team              `json:"team,omitzero" model:"belongs_to"`
	InvestorAgreement    *InvestorAgreement `json:"investor_agreement,omitzero" model:"belongs_to"`
	ApprovalRule         *ApprovalRule      `json:"approval_rule,omitzero" model:"belongs_to"`
	Farm                 *Farm              `json:"farm,omitzero" model:"belongs_to"`
	ProductionCycle      *ProductionCycle   `json:"production_cycle,omitzero" model:"belongs_to"`
	ExpenseCategory      *ExpenseCategory   `json:"expense_category,omitzero" model:"belongs_to"`
	RequestedBy          *User              `json:"requested_by,omitzero" model:"belongs_to"`
	DecidedBy            *User              `json:"decided_by,omitzero" model:"belongs_to"`
	Subject              ApprovalSubject    `json:"subject,omitzero" model:"morph_to"`
	ClarificationReplies []InvestorComment  `json:"clarification_replies,omitzero" model:"morph_many,name=subject"`
}

func (*ApprovalRequest) investorCommentSubject() {}
