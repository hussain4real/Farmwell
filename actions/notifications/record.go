package notifications

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/enums"
	"app/middleware"
	"app/models"
)

// QueueWorkspaceNotification records an idempotent workspace notification row and
// queues channel delivery records respecting user preferences and quiet hours.
// Mirrors App\Actions\Notifications\RecordWorkspaceNotification.
func QueueWorkspaceNotification(
	ctx context.Context,
	team models.Team,
	recipient models.User,
	kind string,
	eventKey string,
	subjectID int64,
	contextData map[string]any,
) (*models.WorkspaceNotification, error) {
	var createdNotice *models.WorkspaceNotification

	err := db.Transaction(ctx, func(txCtx context.Context) error {
		allowed, err := Allows(txCtx, team, recipient, kind, subjectID)
		if err != nil || !allowed {
			return err
		}

		payload := contextData
		if payload == nil {
			payload = map[string]any{}
		}

		notice, created, err := model.FirstOrCreate[models.WorkspaceNotification](
			txCtx,
			db.Values{
				"team_id":   team.ID,
				"user_id":   recipient.ID,
				"kind":      kind,
				"event_key": eventKey,
			},
			db.Values{
				"subject_id": subjectID,
				"context":    db.NewJSON(payload),
			},
		)
		if err != nil || !created {
			return err
		}

		deliverAt := PreferencesForUser(recipient).NextDeliveryAt(date.Now(txCtx).UTC())

		if EmailsEnabledFor(notice, recipient) {
			if err := queueDelivery(txCtx, notice.ID, "email", 0, deliverAt); err != nil {
				return err
			}
		}

		if kind != "operations.digest" && PushEnabledFor(notice, recipient) {
			subscriptionIDs, err := db.Table("push_subscriptions").
				WhereEq("user_id", recipient.ID).
				Pluck[int64](txCtx, "id")
			if err != nil {
				return err
			}
			for _, subID := range subscriptionIDs {
				if err := queueDelivery(txCtx, notice.ID, "push", subID, deliverAt); err != nil {
					return err
				}
			}
		}

		if WhatsAppEnabledFor(notice, recipient) {
			if err := queueDelivery(txCtx, notice.ID, "whatsapp", 0, deliverAt); err != nil {
				return err
			}
		}

		noticeCopy := notice
		createdNotice = &noticeCopy
		return nil
	})
	if err != nil {
		return nil, err
	}

	return createdNotice, nil
}

// Record is a shorthand alias for QueueWorkspaceNotification.
func Record(
	ctx context.Context,
	team models.Team,
	recipient models.User,
	kind string,
	eventKey string,
	subjectID int64,
	contextData map[string]any,
) (*models.WorkspaceNotification, error) {
	return QueueWorkspaceNotification(ctx, team, recipient, kind, eventKey, subjectID, contextData)
}

func queueDelivery(ctx context.Context, notificationID int64, channel string, targetID int64, availableAt time.Time) error {
	delivery := models.NotificationDelivery{
		WorkspaceNotificationID: notificationID,
		Channel:                 channel,
		TargetID:                targetID,
		Status:                  "pending",
		Attempts:                0,
		AvailableAt:             availableAt.UTC(),
	}
	if err := model.Create(ctx, &delivery); err != nil {
		return err
	}
	middleware.SignalNotificationDueAt(ctx, availableAt.UTC())
	return nil
}

// NotifyApprovalInvestor mirrors NotifyApprovalParticipants::investor().
func NotifyApprovalInvestor(ctx context.Context, team models.Team, req models.ApprovalRequest, kind, eventKey string) error {
	agreement, err := model.Find[models.InvestorAgreement](ctx, req.InvestorAgreementID)
	if err != nil {
		return err
	}
	investor, err := model.Find[models.User](ctx, agreement.InvestorID)
	if err != nil {
		return err
	}

	_, err = QueueWorkspaceNotification(ctx, team, investor, kind, eventKey, req.ID, nil)
	return err
}

// NotifyApprovalDecision mirrors NotifyApprovalParticipants::decision().
func NotifyApprovalDecision(ctx context.Context, team models.Team, req models.ApprovalRequest) error {
	kind := "approval." + req.Status
	if req.Status == enums.ApprovalRequestStatusClarificationRequested.String() {
		kind = "approval.clarification"
	}

	var recipient *models.User
	if req.RequestedByID != nil {
		user, err := model.Find[models.User](ctx, *req.RequestedByID)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if err == nil {
			allowed, err := Allows(ctx, team, user, kind, req.ID)
			if err != nil {
				return err
			}
			if allowed {
				recipient = &user
			}
		}
	}

	if recipient == nil {
		owner, err := TeamOwner(ctx, team.ID)
		if err != nil {
			return err
		}
		recipient = owner
	}

	if recipient == nil {
		return nil
	}

	_, err := QueueWorkspaceNotification(ctx, team, *recipient, kind, kind+":"+itoa(req.ID), req.ID, nil)
	return err
}

func itoa(v int64) string {
	const digits = "0123456789"
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = digits[v%10]
		v /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
