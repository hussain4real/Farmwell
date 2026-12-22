package models

import (
	"context"
	"crypto/rand"
	"math/big"
	"time"

	"go.laravel.com/model"
)

const invitationCodeAlphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

// TeamInvitation represents a pending or accepted invitation to join a team.
type TeamInvitation struct {
	model.Model

	ID         int64      `json:"id"`
	Code       string     `json:"code"`
	TeamID     int64      `json:"team_id"`
	Email      *string    `json:"email"`
	Phone      *string    `json:"phone"`
	Role       string     `json:"role"`
	InvitedBy  int64      `json:"invited_by"`
	ExpiresAt  *time.Time `json:"expires_at"`
	AcceptedAt *time.Time `json:"accepted_at"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`

	Team    *Team `json:"team,omitzero" model:"belongs_to"`
	Inviter *User `json:"inviter,omitzero" model:"belongs_to,foreign_key=invited_by"`
}

func (TeamInvitation) RouteKeyName() string {
	return "code"
}

func (i *TeamInvitation) Creating(_ context.Context) error {
	if i.Code != "" {
		return nil
	}

	code, err := generateInvitationCode(64)
	if err != nil {
		return err
	}

	i.Code = code

	return nil
}

func (i TeamInvitation) IsAccepted() bool {
	return i.AcceptedAt != nil
}

func (i TeamInvitation) IsExpired(now time.Time) bool {
	return i.ExpiresAt != nil && i.ExpiresAt.Before(now)
}

func (i TeamInvitation) IsPending(now time.Time) bool {
	return i.AcceptedAt == nil && !i.IsExpired(now)
}

func generateInvitationCode(length int) (string, error) {
	out := make([]byte, length)
	max := big.NewInt(int64(len(invitationCodeAlphabet)))

	for idx := range out {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}

		out[idx] = invitationCodeAlphabet[n.Int64()]
	}

	return string(out), nil
}
