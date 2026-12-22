package jobs

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/mail"
	"go.laravel.com/model"
	"go.laravel.com/notification"
	"go.laravel.com/queue"

	notifact "app/actions/notifications"
	"app/enums"
	"app/models"
	notif "app/notifications"
	"app/services"
)

const maxNotificationDeliveryAttempts = 5

// DeliverWorkspaceNotification executes a single delivery attempt for a notification_deliveries row.
// Mirrors App\Jobs\DeliverWorkspaceNotification.
type DeliverWorkspaceNotification struct {
	DeliveryID int64 `json:"delivery_id"`
}

func (DeliverWorkspaceNotification) JobOptions() queue.Options {
	return queue.Options{
		Tries:     1,
		Timeout:   60 * time.Second,
		UniqueFor: 180 * time.Second,
	}
}

func (j DeliverWorkspaceNotification) UniqueID() string {
	return strconv.FormatInt(j.DeliveryID, 10)
}

func (j DeliverWorkspaceNotification) Handle(ctx context.Context) error {
	now := date.Now(ctx).UTC()
	var claimed *models.NotificationDelivery

	if err := db.Transaction(ctx, func(txCtx context.Context) error {
		delivery, err := model.Query[models.NotificationDelivery]().
			WhereEq("id", j.DeliveryID).
			WhereEq("status", "pending").
			Where("available_at", "<=", now).
			LockForUpdate().
			First(txCtx)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil
			}
			return err
		}

		nextAttempts := delivery.Attempts + 1
		if err := model.Update(txCtx, &delivery, db.Values{
			"attempts":     nextAttempts,
			"available_at": now.Add(3 * time.Minute),
		}); err != nil {
			return err
		}

		delivery.Attempts = nextAttempts
		claimed = &delivery
		return nil
	}); err != nil {
		return err
	}

	if claimed == nil {
		return nil
	}

	var (
		status     string
		deferUntil *time.Time
		deliverErr error
	)

	if claimed.Attempts > maxNotificationDeliveryAttempts {
		status = "failed"
	} else {
		status, deferUntil, deliverErr = deliverNotification(ctx, *claimed, now)
		if deliverErr != nil {
			if claimed.Attempts < maxNotificationDeliveryAttempts {
				status = "pending"
			} else {
				status = "failed"
			}
		}
	}

	backoffMinutes := 1 << max(0, claimed.Attempts-1)
	nextAvailable := now.Add(time.Duration(backoffMinutes) * time.Minute)
	if deferUntil != nil {
		nextAvailable = deferUntil.UTC()
	}

	updates := db.Values{
		"status":       status,
		"available_at": nextAvailable,
	}
	if deferUntil != nil {
		updates["attempts"] = max(0, claimed.Attempts-1)
	}

	updated, err := db.Table("notification_deliveries").
		WhereEq("id", claimed.ID).
		WhereEq("attempts", claimed.Attempts).
		Update(ctx, updates)
	if err != nil {
		return err
	}

	if updated > 0 && status == "failed" {
		cause := "Delivery rejected or retry budget exhausted"
		if deliverErr != nil {
			cause = fmt.Sprintf("%T", deliverErr)
		}
		slog.ErrorContext(ctx, "Workspace notification delivery failed",
			"delivery_id", claimed.ID,
			"channel", claimed.Channel,
			"cause", cause,
		)
		return queue.Fail(fmt.Errorf("Workspace notification %s delivery %d failed.", claimed.Channel, claimed.ID))
	}

	return nil
}

func deliverNotification(ctx context.Context, delivery models.NotificationDelivery, now time.Time) (string, *time.Time, error) {
	notice, err := model.Find[models.WorkspaceNotification](ctx, delivery.WorkspaceNotificationID)
	if err != nil {
		return "", nil, err
	}

	user, err := model.Find[models.User](ctx, notice.UserID)
	if err != nil {
		return "", nil, err
	}

	team, err := model.Find[models.Team](ctx, notice.TeamID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "skipped", nil, nil
		}
		return "", nil, err
	}
	if team.DeletedAt != nil {
		return "skipped", nil, nil
	}

	allowed, err := notifact.Allows(ctx, team, user, notice.Kind, notice.SubjectID)
	if err != nil {
		return "", nil, err
	}
	if !allowed {
		return "skipped", nil, nil
	}

	if notice.Kind == "task.reminder" {
		terminal, err := model.Query[models.FarmTask]().
			WhereEq("team_id", team.ID).
			WhereEq("id", notice.SubjectID).
			WhereIn("status", []string{
				enums.FarmTaskStatusCompleted.String(),
				enums.FarmTaskStatusCancelled.String(),
				enums.FarmTaskStatusSkipped.String(),
			}).
			Exists(ctx)
		if err != nil {
			return "", nil, err
		}
		if terminal {
			return "skipped", nil, nil
		}
	}

	var device *models.PushSubscription
	switch delivery.Channel {
	case "push":
		if !notifact.PushEnabledFor(notice, user) {
			return "skipped", nil, nil
		}
		sub, err := model.Query[models.PushSubscription]().
			WhereEq("id", delivery.TargetID).
			WhereEq("user_id", user.ID).
			First(ctx)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return "skipped", nil, nil
			}
			return "", nil, err
		}
		device = &sub
	case "whatsapp":
		if !notifact.WhatsAppEnabledFor(notice, user) {
			return "skipped", nil, nil
		}
	default:
		if !notifact.EmailsEnabledFor(notice, user) {
			return "skipped", nil, nil
		}
	}

	deferUntil := notifact.PreferencesForUser(user).NextDeliveryAt(now)
	if deferUntil.After(now) {
		return "pending", &deferUntil, nil
	}

	if delivery.Channel == "whatsapp" {
		openURL := notifact.OpenURL(ctx, team, notice, true)
		outcome, err := notifact.SendWorkspaceWhatsApp(ctx, team, user, notice, openURL)
		return outcome, nil, err
	}

	if device != nil {
		openPath := notifact.OpenURL(ctx, team, notice, false)
		outcome, _, err := services.From(ctx).WebPush.SendWorkspaceNotice(
			ctx,
			services.PushSubscriptionInput{
				Endpoint:  device.Endpoint.Value,
				PublicKey: device.PublicKey.Value,
				AuthToken: device.AuthToken.Value,
			},
			notice.ID,
			notice.Kind,
			openPath,
		)
		if err != nil {
			return "", nil, err
		}
		if outcome == services.PushOutcomeSkipped {
			_, _ = db.Table("push_subscriptions").
				WhereEq("id", device.ID).
				WhereEq("user_id", device.UserID).
				Delete(ctx)
			return "skipped", nil, nil
		}
		return string(outcome), nil, nil
	}

	if user.Email == nil || *user.Email == "" {
		return "skipped", nil, nil
	}

	route := notification.Routes{"mail": mail.Addr(*user.Email, user.Name)}
	if notice.Kind == "operations.digest" {
		digest := notif.DigestFromMap(notice.Context.V)
		err = notification.Send(ctx, notif.DailyFarmReminders{
			TeamName: team.Name,
			TeamSlug: team.Slug,
			Digest:   digest,
		}, route)
	} else {
		openURL := notifact.OpenURL(ctx, team, notice, true)
		err = notification.Send(ctx, notif.WorkspaceAlert{
			Title: notifact.Title(notice.Kind),
			URL:   openURL,
		}, route)
	}
	if err != nil {
		return "", nil, errors.Join(err)
	}

	return "sent", nil, nil
}
