package notifications

import (
	"context"
	"html"
	"strings"

	"go.laravel.com/lang"
	"go.laravel.com/mail"
	"go.laravel.com/notification"
)

// WorkspaceAlert sends a concise email alert linking back to a workspace notification.
type WorkspaceAlert struct {
	Title string
	URL   string
}

// Messages builds the mail representation of the workspace alert.
func (n WorkspaceAlert) Messages(ctx context.Context, _ notification.Routes) (notification.Messages, error) {
	ctaLabel := lang.Get(ctx, "Open Farmwell")

	var text strings.Builder
	text.WriteString(n.Title)
	text.WriteString("\n\n")
	text.WriteString(ctaLabel)
	text.WriteString(": ")
	text.WriteString(n.URL)
	text.WriteString("\n")

	htmlBody := "<p>" + html.EscapeString(n.Title) + "</p>" +
		"<p><a href=\"" + html.EscapeString(n.URL) + "\">" + html.EscapeString(ctaLabel) + "</a></p>"

	return notification.Messages{
		Mail: mail.Message{
			Subject: n.Title,
			HTML:    htmlBody,
			Text:    text.String(),
		},
	}, nil
}
