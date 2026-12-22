package notifications

import (
	"context"
	"html"
	"strings"

	"go.laravel.com/lang"
	"go.laravel.com/mail"
	"go.laravel.com/notification"
	"go.laravel.com/urls"

	"app/models"
)

// TeamInvitation notifies an invitee about a pending team invitation.
// Send it using notification.Routes{"mail": mail.Addr(email)} because invitees
// may not yet have a Farmwell user account (and models.User carries nullable email).
type TeamInvitation struct {
	Invitation  models.TeamInvitation
	TeamName    string
	InviterName string
}

// Messages builds the email message for the invitation using v0.5.0 context-aware notifications.
func (n TeamInvitation) Messages(ctx context.Context, _ notification.Routes) (notification.Messages, error) {
	teamName := strings.TrimSpace(n.TeamName)
	if teamName == "" && n.Invitation.Team != nil {
		teamName = n.Invitation.Team.Name
	}

	inviterName := strings.TrimSpace(n.InviterName)
	if inviterName == "" && n.Invitation.Inviter != nil {
		inviterName = n.Invitation.Inviter.Name
	}
	if inviterName == "" {
		inviterName = "A teammate"
	}

	acceptURL := urls.To(ctx, "/invitations/"+n.Invitation.Code+"/accept")
	subject := lang.Get(ctx, "You've been invited to join :teamName", "teamName", teamName)
	intro := lang.Get(ctx, ":inviterName has invited you to join the :teamName team.", "inviterName", inviterName, "teamName", teamName)
	ctaLabel := lang.Get(ctx, "Accept invitation")

	var text strings.Builder
	text.WriteString(intro)
	text.WriteString("\n\n")
	text.WriteString(ctaLabel)
	text.WriteString(": ")
	text.WriteString(acceptURL)
	text.WriteString("\n")

	htmlBody := "<p>" + html.EscapeString(intro) + "</p>" +
		"<p><a href=\"" + html.EscapeString(acceptURL) + "\">" + html.EscapeString(ctaLabel) + "</a></p>"

	return notification.Messages{
		Mail: mail.Message{
			Subject: subject,
			HTML:    htmlBody,
			Text:    text.String(),
		},
	}, nil
}

// ToArray mirrors TeamInvitation::toArray().
func (n TeamInvitation) ToArray() map[string]any {
	teamName := n.TeamName
	if teamName == "" && n.Invitation.Team != nil {
		teamName = n.Invitation.Team.Name
	}

	return map[string]any{
		"invitation_id": n.Invitation.ID,
		"team_id":       n.Invitation.TeamID,
		"team_name":     teamName,
		"role":          n.Invitation.Role,
	}
}
