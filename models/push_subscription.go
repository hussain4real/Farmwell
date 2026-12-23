package models

import (
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/model"
)

// PushSubscription stores an encrypted Web Push subscription for a user device.
type PushSubscription struct {
	model.Model

	ID           int64                   `json:"id"`
	UserID       int64                   `json:"user_id"`
	EndpointHash string                  `json:"-"`
	Endpoint     crypt.Encrypted[string] `json:"-"`
	PublicKey    crypt.Encrypted[string] `json:"-"`
	AuthToken    crypt.Encrypted[string] `json:"-"`
	CreatedAt    time.Time               `json:"created_at"`
	UpdatedAt    time.Time               `json:"updated_at"`

	User *User `json:"user,omitzero" model:"belongs_to"`
}
