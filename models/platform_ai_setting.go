package models

import (
	"time"

	"go.laravel.com/model"
)

// PlatformAiSetting stores platform-wide AI provider and model overrides managed by super-admins.
type PlatformAiSetting struct {
	model.Model

	ID                     int64     `json:"id"`
	SettingKey             string    `json:"setting_key"`
	DefaultProvider        *string   `json:"default_provider"`
	AssistantModel         *string   `json:"assistant_model"`
	AssistantFastModel     *string   `json:"assistant_fast_model"`
	SummaryModel           *string   `json:"summary_model"`
	ClassificationEnabled  *bool     `json:"classification_enabled"`
	ClassificationProvider *string   `json:"classification_provider"`
	ClassificationModel    *string   `json:"classification_model"`
	UpdatedByID            *int64    `json:"updated_by_id"`
	CreatedAt              time.Time `json:"created_at"`
	UpdatedAt              time.Time `json:"updated_at"`

	UpdatedByUser *User `json:"updated_by_user,omitzero" model:"belongs_to,foreign_key=updated_by_id"`
}

// TableName returns the database table name for PlatformAiSetting.
func (PlatformAiSetting) TableName() string {
	return "platform_ai_settings"
}
