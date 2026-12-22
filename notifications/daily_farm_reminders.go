package notifications

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"html"
	"strings"

	"go.laravel.com/lang"
	"go.laravel.com/mail"
	"go.laravel.com/notification"
	"go.laravel.com/urls"

	"app/middleware"
)

// HealthEventAlertItem represents an overdue or upcoming health event inside a daily digest.
type HealthEventAlertItem struct {
	ID          int64   `json:"id"`
	Title       string  `json:"title"`
	FarmName    string  `json:"farmName"`
	CycleName   *string `json:"cycleName"`
	ScheduledOn string  `json:"scheduledOn"`
}

// WithdrawalAlertItem represents an active withdrawal hold inside a daily digest.
type WithdrawalAlertItem struct {
	ID        int64   `json:"id"`
	Title     string  `json:"title"`
	FarmName  string  `json:"farmName"`
	CycleName *string `json:"cycleName"`
	EndsOn    *string `json:"endsOn"`
}

// LowStockAlertItem represents a low-stock inventory item inside a daily digest.
type LowStockAlertItem struct {
	ID              int64   `json:"id"`
	Name            string  `json:"name"`
	FarmName        *string `json:"farmName"`
	CurrentQuantity string  `json:"currentQuantity"`
	Unit            string  `json:"unit"`
}

// WaterQualityAlertItem represents an aquaculture water-quality alert inside a daily digest.
type WaterQualityAlertItem struct {
	CycleID   int64    `json:"cycleId"`
	FarmID    int64    `json:"farmId"`
	FarmName  string   `json:"farmName"`
	CycleName string   `json:"cycleName"`
	Alerts    []string `json:"alerts"`
}

// Digest holds the structured operational reminder payload mirrored from BuildDailyOperationalReminders.php.
type Digest struct {
	TeamName            string                  `json:"teamName"`
	Date                string                  `json:"date"`
	OverdueHealthEvents []HealthEventAlertItem  `json:"overdueHealthEvents"`
	DueSoonHealthEvents []HealthEventAlertItem  `json:"dueSoonHealthEvents"`
	ActiveWithdrawals   []WithdrawalAlertItem   `json:"activeWithdrawals"`
	LowStockItems       []LowStockAlertItem     `json:"lowStockItems"`
	WaterQualityAlerts  []WaterQualityAlertItem `json:"waterQualityAlerts"`
	OverdueTasksCount   int                     `json:"overdueTasksCount"`
	HasAlerts           bool                    `json:"hasAlerts"`
	WhatsappText        string                  `json:"whatsappText"`
}

// ToMap converts the digest into a JSON-serializable map matching WorkspaceNotification.Context.
func (d Digest) ToMap() map[string]any {
	raw, err := json.Marshal(d)
	if err != nil {
		return map[string]any{"teamName": d.TeamName, "date": d.Date, "hasAlerts": d.HasAlerts}
	}

	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return map[string]any{"teamName": d.TeamName, "date": d.Date, "hasAlerts": d.HasAlerts}
	}

	return out
}

// DigestFromMap decodes a stored WorkspaceNotification.Context map back into a Digest.
func DigestFromMap(raw map[string]any) Digest {
	if len(raw) == 0 {
		return Digest{}
	}

	encoded, err := json.Marshal(raw)
	if err != nil {
		return Digest{}
	}

	var d Digest
	_ = json.Unmarshal(encoded, &d)
	return d
}

// DailyFarmReminders sends the daily operational farm digest email.
type DailyFarmReminders struct {
	TeamName string
	TeamSlug string
	Digest   Digest
}

// Messages builds the email message for the daily operational digest.
func (n DailyFarmReminders) Messages(ctx context.Context, _ notification.Routes) (notification.Messages, error) {
	teamName := cmp.Or(n.TeamName, n.Digest.TeamName)
	subject := lang.Get(ctx, "Daily farm alerts for :team (:date)", "team", teamName, "date", n.Digest.Date)
	greeting := lang.Get(ctx, "Good morning, team")
	intro := lang.Get(ctx, "Here is your operational summary for :team:", "team", teamName)
	ctaLabel := lang.Get(ctx, "Open Farmwell Dashboard")

	dashboardURL := urls.To(ctx, middleware.TeamPath(n.TeamSlug, "dashboard"))

	lines := []string{greeting, intro}
	for _, water := range n.Digest.WaterQualityAlerts {
		lines = append(lines, fmt.Sprintf("Water alert (%s — %s): %s", water.FarmName, water.CycleName, strings.Join(water.Alerts, "; ")))
	}
	for _, event := range n.Digest.OverdueHealthEvents {
		lines = append(lines, fmt.Sprintf("Overdue health event (%s): %s was due %s.", event.FarmName, event.Title, event.ScheduledOn))
	}
	for _, event := range n.Digest.DueSoonHealthEvents {
		lines = append(lines, fmt.Sprintf("Upcoming health event (%s): %s scheduled for %s.", event.FarmName, event.Title, event.ScheduledOn))
	}
	for _, withdrawal := range n.Digest.ActiveWithdrawals {
		endsOn := "N/A"
		if withdrawal.EndsOn != nil && *withdrawal.EndsOn != "" {
			endsOn = *withdrawal.EndsOn
		}
		lines = append(lines, fmt.Sprintf("Withdrawal hold (%s): %s — safe harvest on/after %s.", withdrawal.FarmName, withdrawal.Title, endsOn))
	}
	for _, item := range n.Digest.LowStockItems {
		lines = append(lines, fmt.Sprintf("Low stock: %s (%s %s left).", item.Name, item.CurrentQuantity, item.Unit))
	}
	if n.Digest.OverdueTasksCount > 0 {
		lines = append(lines, fmt.Sprintf("Overdue farm tasks: %d", n.Digest.OverdueTasksCount))
	}

	var text strings.Builder
	var htmlBody strings.Builder
	for i, line := range lines {
		if i > 0 {
			text.WriteString("\n")
		}
		text.WriteString(line)
		if i == 0 {
			htmlBody.WriteString("<h1>")
			htmlBody.WriteString(html.EscapeString(line))
			htmlBody.WriteString("</h1>")
		} else {
			htmlBody.WriteString("<p>")
			htmlBody.WriteString(html.EscapeString(line))
			htmlBody.WriteString("</p>")
		}
	}
	text.WriteString("\n\n")
	text.WriteString(ctaLabel)
	text.WriteString(": ")
	text.WriteString(dashboardURL)
	text.WriteString("\n")

	htmlBody.WriteString("<p><a href=\"")
	htmlBody.WriteString(html.EscapeString(dashboardURL))
	htmlBody.WriteString("\">")
	htmlBody.WriteString(html.EscapeString(ctaLabel))
	htmlBody.WriteString("</a></p>")

	return notification.Messages{
		Mail: mail.Message{
			Subject: subject,
			HTML:    htmlBody.String(),
			Text:    text.String(),
		},
	}, nil
}
