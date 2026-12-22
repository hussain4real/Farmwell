package models

import (
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

// Passkey stores a WebAuthn passkey credential registered to a user.
type Passkey struct {
	model.Model

	ID           int64                   `json:"id"`
	UserID       int64                   `json:"user_id"`
	Name         string                  `json:"name"`
	CredentialID string                  `json:"credential_id"`
	Credential   db.JSON[map[string]any] `json:"-"`
	LastUsedAt   *time.Time              `json:"last_used_at"`
	CreatedAt    time.Time               `json:"created_at"`
	UpdatedAt    time.Time               `json:"updated_at"`

	User *User `json:"user,omitzero" model:"belongs_to"`
}
