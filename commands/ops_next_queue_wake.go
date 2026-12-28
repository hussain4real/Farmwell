package commands

import (
	"cmp"
	"context"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/console"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/queue"

	notifact "app/actions/notifications"
	"app/enums"
	"app/services"
)

// OpsNextQueueWake prints the earliest pending task reminder, notification delivery,
// or database queue deadline as a UTC Unix timestamp (0 when idle).
type OpsNextQueueWake struct{}

func (*OpsNextQueueWake) Name() string { return "ops:next-queue-wake" }
func (*OpsNextQueueWake) Description() string {
	return "Print the next database queue, notification delivery, or task deadline as a UTC timestamp"
}

func (*OpsNextQueueWake) Run(ctx context.Context, c *console.Console) error {
	var deadlines []int64

	teams, err := notifact.ReceivingNotificationTeams(ctx, "")
	if err != nil {
		return err
	}
	if len(teams) > 0 {
		teamIDs := make([]int64, 0, len(teams))
		for _, t := range teams {
			teamIDs = append(teamIDs, t.ID)
		}

		reminderRaw, err := db.Table("farm_tasks").
			WhereIn("team_id", teamIDs).
			WhereNotNull("reminder_at").
			WhereNull("reminder_sent_at").
			WhereNotIn("status", []string{
				enums.FarmTaskStatusCompleted.String(),
				enums.FarmTaskStatusCancelled.String(),
				enums.FarmTaskStatusSkipped.String(),
			}).
			Min[any](ctx, "reminder_at")
		if err != nil {
			return err
		}
		if ts, ok := parseTimestampUnix(reminderRaw); ok {
			deadlines = append(deadlines, ts)
		}
	}

	deliveryRaw, err := db.Table("notification_deliveries").
		WhereEq("status", "pending").
		Min[any](ctx, "available_at")
	if err != nil {
		return err
	}
	if ts, ok := parseTimestampUnix(deliveryRaw); ok {
		deadlines = append(deadlines, ts)
	}

	dbQueue := config.From(ctx).Queue.Connections["database"]
	table := cmp.Or(dbQueue.Table, "jobs")
	queueName := cmp.Or(dbQueue.Queue, "default")

	queueCtx := ctx
	if dbQueue.Connection != "" {
		queueCtx = db.Connection(ctx, dbQueue.Connection)
	}

	availableRaw, err := db.Table(table).
		WhereEq("queue", queueName).
		WhereNull("reserved_at").
		Min[any](queueCtx, "available_at")
	if err != nil {
		return err
	}
	if ts, ok := parseTimestampUnix(availableRaw); ok {
		deadlines = append(deadlines, ts)
	}

	reservedRaw, err := db.Table(table).
		WhereEq("queue", queueName).
		WhereNotNull("reserved_at").
		Min[any](queueCtx, "reserved_at")
	if err != nil {
		return err
	}
	if ts, ok := parseTimestampUnix(reservedRaw); ok {
		deadlines = append(deadlines, ts+int64(queue.Lease.Seconds()))
	}

	if svc := services.From(ctx); svc != nil && svc.Paystack != nil && svc.Paystack.Enabled() {
		pendingCleanups, err := db.Table("billing_subscription_cleanups").
			WhereNull("completed_at").
			Where("attempts", "<", 12).
			Count(ctx)
		if err != nil {
			return err
		}
		if pendingCleanups > 0 {
			nextCleanup := date.Now(ctx).UTC().Truncate(15 * time.Minute).Add(15 * time.Minute)
			deadlines = append(deadlines, nextCleanup.Unix())
		}
	}

	if len(deadlines) == 0 {
		c.Line("0")
		return nil
	}

	earliest := deadlines[0]
	for _, ts := range deadlines[1:] {
		if ts < earliest {
			earliest = ts
		}
	}

	c.Line(strconv.FormatInt(earliest, 10))
	return nil
}

func parseTimestampUnix(raw any) (int64, bool) {
	if raw == nil {
		return 0, false
	}

	switch v := raw.(type) {
	case time.Time:
		if v.IsZero() {
			return 0, false
		}
		return v.UTC().Unix(), true
	case *time.Time:
		if v == nil || v.IsZero() {
			return 0, false
		}
		return v.UTC().Unix(), true
	case int64:
		return v, true
	case int:
		return int64(v), true
	case float64:
		return int64(v), true
	case []byte:
		return parseTimestampString(string(v))
	case string:
		return parseTimestampString(v)
	default:
		return 0, false
	}
}

func parseTimestampString(s string) (int64, bool) {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return 0, false
	}
	if unix, err := strconv.ParseInt(trimmed, 10, 64); err == nil {
		return unix, true
	}

	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02 15:04:05.999999999-07:00",
		"2006-01-02 15:04:05-07:00",
		"2006-01-02 15:04:05.999999999Z07:00",
		"2006-01-02 15:04:05.999999999",
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05",
	}
	for _, layout := range layouts {
		if parsed, err := time.ParseInLocation(layout, trimmed, time.UTC); err == nil {
			return parsed.UTC().Unix(), true
		}
	}
	return 0, false
}
