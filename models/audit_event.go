package models

import (
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

// AuditEvent records an immutable audit trail entry for workspace or platform actions.
type AuditEvent struct {
	model.Model

	ID          int64                    `json:"id"`
	TeamID      *int64                   `json:"team_id"`
	ActorID     *int64                   `json:"actor_id"`
	Action      string                   `json:"action"`
	SubjectType *string                  `json:"subject_type"`
	SubjectID   *int64                   `json:"subject_id"`
	OldValues   *db.JSON[map[string]any] `json:"old_values"`
	NewValues   *db.JSON[map[string]any] `json:"new_values"`
	Metadata    *db.JSON[map[string]any] `json:"metadata"`
	Reason      *string                  `json:"reason"`
	CreatedAt   time.Time                `json:"created_at"`
	UpdatedAt   time.Time                `json:"updated_at"`

	Team  *Team `json:"team,omitzero" model:"belongs_to"`
	Actor *User `json:"actor,omitzero" model:"belongs_to,foreign_key=actor_id"`
}
