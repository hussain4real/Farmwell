package models

import (
	"strconv"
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
