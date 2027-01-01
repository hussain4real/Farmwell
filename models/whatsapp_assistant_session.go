package models

import (
	"strconv"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

// WhatsappAssistantSession links a WhatsApp sender ID to a Farmwell user and workspace conversations.
type WhatsappAssistantSession struct {
	model.Model

	ID                     int64                       `json:"id"`
	WaID                   string                      `json:"wa_id"`
	UserID                 int64                       `json:"user_id"`
	TeamID                 *int64                      `json:"team_id"`
	ConversationID         *string                     `json:"conversation_id"`
	WorkspaceConversations *db.JSON[map[string]string] `json:"workspace_conversations"`
	IsActive               *bool                       `json:"is_active" db:",default"`
	VoiceReplyMode         string                      `json:"voice_reply_mode" db:",default"`
	VoicePreference        *string                     `json:"voice_preference"`
	LastInboundAt          *time.Time                  `json:"last_inbound_at"`
	CreatedAt              time.Time                   `json:"created_at"`
	UpdatedAt              time.Time                   `json:"updated_at"`

	User *User `json:"user,omitzero" model:"belongs_to"`
	Team *Team `json:"team,omitzero" model:"belongs_to"`
}

func (s WhatsappAssistantSession) WorkspaceConversationMap() map[string]string {
	out := make(map[string]string)
	if s.WorkspaceConversations == nil {
		return out
	}

	for teamID, conversationID := range s.WorkspaceConversations.V {
		if conversationID != "" {
			out[teamID] = conversationID
		}
	}

	return out
}

func (s WhatsappAssistantSession) ConversationIDForTeam(teamID int64) string {
	conversations := s.WorkspaceConversationMap()
	if saved, ok := conversations[strconv.FormatInt(teamID, 10)]; ok && saved != "" {
		return saved
	}

	if s.TeamID != nil && *s.TeamID == teamID && s.ConversationID != nil && *s.ConversationID != "" {
		return *s.ConversationID
	}

	return ""
}

// EffectiveVoiceReplyMode returns the normalized voice reply mode ("always", "off", or "auto").
func (s WhatsappAssistantSession) EffectiveVoiceReplyMode() string {
	switch strings.ToLower(strings.TrimSpace(s.VoiceReplyMode)) {
	case "always", "on":
		return "always"
	case "off":
		return "off"
	default:
		return "auto"
	}
}

// EffectiveVoicePreference returns the normalized voice preference, defaulting to "female".
func (s WhatsappAssistantSession) EffectiveVoicePreference() string {
	if s.VoicePreference == nil {
		return "female"
	}
	trimmed := strings.TrimSpace(*s.VoicePreference)
	switch strings.ToLower(trimmed) {
	case "", "female":
		return "female"
	case "male":
		return "male"
	default:
		return trimmed
	}
}
