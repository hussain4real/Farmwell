package models

import (
	"time"

	"go.laravel.com/model"
)

// Membership represents a user's membership and role in a team.
type Membership struct {
	model.Model

	ID        int64     `json:"id"`
	TeamID    int64     `json:"team_id"`
	UserID    int64     `json:"user_id"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	Team *Team `json:"team,omitzero" model:"belongs_to"`
	User *User `json:"user,omitzero" model:"belongs_to"`
}

func (Membership) TableName() string {
	return "team_members"
}
