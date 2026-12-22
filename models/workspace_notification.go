package models

import (
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

// WorkspaceNotification represents an in-app notification row for a team member.
type WorkspaceNotification struct {
	model.Model

	ID           int64                   `json:"id"`
	TeamID       int64                   `json:"team_id"`
	UserID       int64                   `json:"user_id"`
	Kind         string                  `json:"kind"`
	EventKey     string                  `json:"event_key"`
	SubjectID    int64                   `json:"subject_id"`
	Context      db.JSON[map[string]any] `json:"context"`
	ReadAt       *time.Time              `json:"read_at"`
	ArchivedAt   *time.Time              `json:"archived_at"`
	SnoozedUntil *time.Time              `json:"snoozed_until"`
	CreatedAt    time.Time               `json:"created_at"`
	UpdatedAt    time.Time               `json:"updated_at"`

	Team       *Team                  `json:"team,omitzero" model:"belongs_to"`
	User       *User                  `json:"user,omitzero" model:"belongs_to"`
	Deliveries []NotificationDelivery `json:"deliveries,omitzero" model:"has_many,foreign_key=workspace_notification_id"`
}

func (n WorkspaceNotification) Category() string {
	if strings.HasPrefix(n.Kind, "approval.") {
		return "finance"
	}

	return "operations"
}

func (n WorkspaceNotification) IsSnoozed(now time.Time) bool {
	return n.SnoozedUntil != nil && n.SnoozedUntil.After(now)
}
