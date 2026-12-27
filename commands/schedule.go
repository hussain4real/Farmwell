package commands

import (
	"context"

	"go.laravel.com/schedule"

	notifact "app/actions/notifications"
)

func Schedule(ctx context.Context, s *schedule.Schedule) {
	s.Command("farmwell:send-daily-reminders").
		DailyAt("07:00").
		When(dailyScheduleEnabled).
		WithoutOverlapping()

	s.Command("farmwell:send-task-reminders").
		EveryMinute().
		WithoutOverlapping()

	s.Command("farmwell:dispatch-notifications").
		EveryMinute().
		WithoutOverlapping()

	s.Command("farmwell:reconcile-subscriptions").
		DailyAt("06:30").
		When(dailyScheduleEnabled).
		WithoutOverlapping()

	s.Command("farmwell:retry-billing-cleanups").
		EveryFifteenMinutes().
		WithoutOverlapping()

	s.Command("ai:sync-model-prices").
		DailyAt("02:00").
		When(dailyScheduleEnabled).
		WithoutOverlapping()
}

func dailyScheduleEnabled(_ context.Context) (bool, error) {
	return notifact.DailyScheduleEnabled(), nil
}
