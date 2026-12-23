package models

import (
	"time"

	"go.laravel.com/model"
)

// InvestorCommentSubject is implemented by models that can receive investor comments.
type InvestorCommentSubject interface {
	investorCommentSubject()
}

type InvestorComment struct {
	model.Model

	ID                  int64                  `json:"id"`
	TeamID              int64                  `json:"team_id"`
	InvestorAgreementID int64                  `json:"investor_agreement_id"`
	AuthorID            int64                  `json:"author_id"`
	SubjectType         *string                `json:"subject_type"`
	SubjectID           *int64                 `json:"subject_id"`
	Body                string                 `json:"body"`
	CreatedAt           time.Time              `json:"created_at"`
	UpdatedAt           time.Time              `json:"updated_at"`

	Team              *Team                  `json:"team,omitzero" model:"belongs_to"`
	InvestorAgreement *InvestorAgreement     `json:"investor_agreement,omitzero" model:"belongs_to"`
	Author            *User                  `json:"author,omitzero" model:"belongs_to"`
	Subject           InvestorCommentSubject `json:"subject,omitzero" model:"morph_to"`
}
