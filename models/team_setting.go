package models

import (
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

// TeamSetting stores a scoped JSON setting entry for a team.
type TeamSetting struct {
	model.Model

	ID           int64                   `json:"id"`
	TeamID       int64                   `json:"team_id"`
	SettingGroup string                  `json:"setting_group"`
	SettingKey   string                  `json:"setting_key"`
	Value        db.JSON[map[string]any] `json:"value"`
	UpdatedBy    *int64                  `json:"updated_by"`
	CreatedAt    time.Time               `json:"created_at"`
	UpdatedAt    time.Time               `json:"updated_at"`

	Team          *Team `json:"team,omitzero" model:"belongs_to"`
	UpdatedByUser *User `json:"updated_by_user,omitzero" model:"belongs_to,foreign_key=updated_by"`
}
