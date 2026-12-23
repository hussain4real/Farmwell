package notifications

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"

	"app/models"
	"app/services"
)

// WhatsAppRecipient holds the resolved destination WA ID and whether the 24h service window is open.
type WhatsAppRecipient struct {
	WaID       string
	WindowOpen bool
}

// ResolveWhatsAppRecipient mirrors SendWorkspaceWhatsapp::resolveRecipient().
func ResolveWhatsAppRecipient(ctx context.Context, user models.User) (*WhatsAppRecipient, error) {
	session, err := model.Query[models.WhatsappAssistantSession]().
		WhereEq("user_id", user.ID).
		OrderByDesc("id").
		First(ctx)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if err == nil {
		if session.IsActive != nil && !*session.IsActive {
			return nil, nil
		}

		windowOpen := session.LastInboundAt != nil &&
			session.LastInboundAt.After(date.Now(ctx).UTC().Add(-24*time.Hour))

		return &WhatsAppRecipient{
			WaID:       session.WaID,
			WindowOpen: windowOpen,
		}, nil
	}

	if user.Phone != nil && *user.Phone != "" && user.PhoneVerifiedAt != nil {
		return &WhatsAppRecipient{
			WaID:       strings.TrimLeft(*user.Phone, "+"),
			WindowOpen: false,
		}, nil
	}

	return nil, nil
}

// SendWorkspaceWhatsApp sends a workspace notification over WhatsApp Cloud API,
// falling back to a configured Meta template outside the 24-hour customer service window.
func SendWorkspaceWhatsApp(
	ctx context.Context,
	team models.Team,
	user models.User,
	notice models.WorkspaceNotification,
	targetURL string,
) (string, error) {
	recipient, err := ResolveWhatsAppRecipient(ctx, user)
	if err != nil {
		return "", err
	}
	if recipient == nil {
		return "skipped", nil
	}

	presentedItems, err := Present(ctx, team, []models.WorkspaceNotification{notice})
	if err != nil {
		return "", err
	}
	presented := presentedItems[0]

	lines := []string{
		"*Farmwell · " + team.Name + "*",
		"*" + presented.Title + "*",
	}
	summaryText := "Open Farmwell to review."
	if presented.Summary != nil && *presented.Summary != "" {
		lines = append(lines, *presented.Summary)
		summaryText = *presented.Summary
	}
	lines = append(lines, "", "Open in Farmwell: "+targetURL)

	svc := services.From(ctx)
	template := strings.TrimSpace(svc.WhatsAppConfig.NotificationTemplate)
	language := cmp.Or(strings.TrimSpace(svc.WhatsAppConfig.NotificationTemplateLanguage), "en")
	params := []string{team.Name, presented.Title, summaryText, targetURL}

	if !recipient.WindowOpen {
		return sendWhatsAppTemplate(ctx, svc.WhatsApp, recipient.WaID, template, language, params)
	}

	if err := svc.WhatsApp.SendText(ctx, recipient.WaID, strings.Join(lines, "\n")); err != nil {
		var apiErr *services.WhatsAppAPIError
		if errors.As(err, &apiErr) && apiErr.Code == 131047 {
			return sendWhatsAppTemplate(ctx, svc.WhatsApp, recipient.WaID, template, language, params)
		}
		return "", err
	}

	return "sent", nil
}

func sendWhatsAppTemplate(
	ctx context.Context,
	client *services.WhatsappCloudClient,
	toWaID string,
	template string,
	language string,
	params []string,
) (string, error) {
	if template == "" {
		return "skipped", nil
	}
	if err := client.SendTemplate(ctx, toWaID, template, language, params); err != nil {
		return "", err
	}
	return "sent", nil
}
