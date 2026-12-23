package farmops

import (
	"context"

	"app/actions/notifications"
	"app/models"
	notif "app/notifications"
)

// BuildDailyOperationalReminders delegates to actions/notifications.BuildDailyReminders so
// Farm Operations and daily notification jobs share a single digest computation.
func BuildDailyOperationalReminders(ctx context.Context, team models.Team) (notif.Digest, error) {
	return notifications.BuildDailyReminders(ctx, team)
}
