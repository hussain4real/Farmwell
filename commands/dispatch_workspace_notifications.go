package commands

import (
	"context"

	"go.laravel.com/console"
	"go.laravel.com/queue"

	notifact "app/actions/notifications"
	"app/jobs"
)

// DispatchWorkspaceNotifications queues due email, push, and WhatsApp deliveries.
type DispatchWorkspaceNotifications struct{}

func (*DispatchWorkspaceNotifications) Name() string { return "farmwell:dispatch-notifications" }
func (*DispatchWorkspaceNotifications) Description() string {
	return "Queue due email and push deliveries for workspace notifications"
}

func (*DispatchWorkspaceNotifications) Run(ctx context.Context, c *console.Console) error {
	_, err := notifact.DispatchPendingNotifications(ctx, func(deliveryID int64) error {
		_, err := queue.Dispatch(ctx, jobs.DeliverWorkspaceNotification{DeliveryID: deliveryID})
		return err
	})
	return err
}
