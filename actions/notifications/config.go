package notifications

import (
	"os"
	"strconv"
	"strings"

	"app/models"
	"app/support"
)

// FrozenTeamID returns the configured FROZEN_TEAM_ID environment setting.
func FrozenTeamID() string {
	return strings.TrimSpace(os.Getenv("FROZEN_TEAM_ID"))
}

// FrozenTeamSlug returns the configured FROZEN_TEAM_SLUG environment setting.
func FrozenTeamSlug() string {
	return strings.TrimSpace(os.Getenv("FROZEN_TEAM_SLUG"))
}

// DailyScheduleEnabled reports whether FARMWELL_DAILY_SCHEDULE_ENABLED is enabled (default true).
func DailyScheduleEnabled() bool {
	raw, ok := os.LookupEnv("FARMWELL_DAILY_SCHEDULE_ENABLED")
	if !ok || strings.TrimSpace(raw) == "" {
		return true
	}

	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "0", "false", "no", "off":
		return false
	default:
		return true
	}
}

// IsTeamFrozen mirrors NotificationAccess::frozen().
func IsTeamFrozen(team models.Team) bool {
	if frozenID := FrozenTeamID(); frozenID != "" && strconv.FormatInt(team.ID, 10) == frozenID {
		return true
	}
	if frozenSlug := FrozenTeamSlug(); frozenSlug != "" && team.Slug == frozenSlug {
		return true
	}
	return false
}

// PreferencesForUser builds a NotificationPreferences value from a models.User row.
func PreferencesForUser(user models.User) *support.NotificationPreferences {
	financeEmail := true
	if user.FinanceEmailEnabled != nil {
		financeEmail = *user.FinanceEmailEnabled
	}

	opsEmail := true
	if user.OperationsEmailEnabled != nil {
		opsEmail = *user.OperationsEmailEnabled
	}

	var raw map[string]any
	if user.NotificationPreferences != nil {
		raw = user.NotificationPreferences.V
	}

	timezone := ""
	if user.NotificationTimezone != nil {
		timezone = *user.NotificationTimezone
	}

	return support.NewNotificationPreferences(support.NotificationPreferencesInput{
		RawPreferences:         raw,
		FinanceEmailEnabled:    financeEmail,
		OperationsEmailEnabled: opsEmail,
		Timezone:               timezone,
		PausedUntil:            user.NotificationsPausedUntil,
	})
}

// EmailsEnabledFor reports whether email delivery is enabled for the notice category.
func EmailsEnabledFor(notice models.WorkspaceNotification, user models.User) bool {
	return PreferencesForUser(user).EmailEnabled(notice.Category())
}

// PushEnabledFor reports whether Web Push delivery is enabled for the notice category.
func PushEnabledFor(notice models.WorkspaceNotification, user models.User) bool {
	return PreferencesForUser(user).PushEnabled(notice.Category())
}

// WhatsAppEnabledFor reports whether WhatsApp delivery is enabled for the notice category.
func WhatsAppEnabledFor(notice models.WorkspaceNotification, user models.User) bool {
	return PreferencesForUser(user).WhatsAppEnabled(notice.Category())
}
