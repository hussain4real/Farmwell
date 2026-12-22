package models

import (
	"time"

	"go.laravel.com/model"
)

// WhatsappAssistantLinkCode stores a hashed one-time code for linking a WhatsApp number to a user account.
type WhatsappAssistantLinkCode struct {
	model.Model

	ID        int64      `json:"id"`
	UserID    int64      `json:"user_id"`
	TeamID    *int64     `json:"team_id"`
	CodeHash  string     `json:"-"`
	ExpiresAt time.Time  `json:"expires_at"`
	UsedAt    *time.Time `json:"used_at"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`

	User *User `json:"user,omitzero" model:"belongs_to"`
	Team *Team `json:"team,omitzero" model:"belongs_to"`
}
