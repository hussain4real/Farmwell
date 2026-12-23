package notifications

import (
	"context"

	"go.laravel.com/date"
	"go.laravel.com/db"
)

// DispatchPendingNotifications scans due pending notification_deliveries in ascending ID batches
// and invokes dispatch for each delivery ID.
func DispatchPendingNotifications(ctx context.Context, dispatch func(deliveryID int64) error) (int, error) {
	now := date.Now(ctx).UTC()
	var lastID int64
	dispatched := 0

	for {
		ids, err := db.Table("notification_deliveries").
			WhereEq("status", "pending").
			Where("available_at", "<=", now).
			Where("id", ">", lastID).
			OrderBy("id").
			Limit(100).
			Pluck[int64](ctx, "id")
		if err != nil {
			return dispatched, err
		}
		if len(ids) == 0 {
			break
		}

		for _, id := range ids {
			if err := dispatch(id); err != nil {
				return dispatched, err
			}
			dispatched++
			lastID = id
		}

		if len(ids) < 100 {
			break
		}
	}

	return dispatched, nil
}
