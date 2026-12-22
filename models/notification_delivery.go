package models

import (
	"time"

	"go.laravel.com/model"
)

// NotificationDelivery tracks a queued or completed delivery attempt for a WorkspaceNotification.
type NotificationDelivery struct {
	model.Model

	ID                      int64     `json:"id"`
	WorkspaceNotificationID int64     `json:"workspace_notification_id"`
	Channel                 string    `json:"channel"`
	TargetID                int64     `json:"target_id"`
	Status                  string    `json:"status" db:",default"`
	Attempts                int64     `json:"attempts" db:",default"`
	AvailableAt             time.Time `json:"available_at"`
	CreatedAt               time.Time `json:"created_at"`
	UpdatedAt               time.Time `json:"updated_at"`

	WorkspaceNotification *WorkspaceNotification `json:"workspace_notification,omitzero" model:"belongs_to,foreign_key=workspace_notification_id"`
}
