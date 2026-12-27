package billing

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/actions/audit"
	notifact "app/actions/notifications"
	"app/actions/teams"
	"app/enums"
	"app/models"
	"app/services"
)

var (
	// ErrBillingUnavailable indicates Paystack keys are not configured.
	ErrBillingUnavailable = errors.New("online billing is currently unavailable")
	// ErrInvalidPlanSelection indicates a non-purchasable plan or invalid billing interval.
	ErrInvalidPlanSelection = errors.New("select a valid paid plan and billing interval")
	// ErrBillingEmailRequired indicates no billing email was provided or found on the actor.
	ErrBillingEmailRequired = errors.New("a billing email address is required")
	// ErrPaymentNotCompleted indicates Paystack reported a non-success transaction status.
	ErrPaymentNotCompleted = errors.New("payment has not been completed yet")
	// ErrCrossTeamTransaction indicates a verified Paystack reference does not belong to this workspace.
	ErrCrossTeamTransaction = errors.New("payment reference does not belong to this workspace")
	// ErrNoActiveSubscription indicates there is no active subscription to cancel or manage.
	ErrNoActiveSubscription = errors.New("there is no active subscription to cancel")
	// ErrNoManageLink indicates no Paystack subscription code is stored for manage-link generation.
	ErrNoManageLink = errors.New("no Paystack-managed subscription is linked to this workspace")
)

// CheckoutResult returns the Paystack hosted checkout redirect details.
type CheckoutResult struct {
	AuthorizationURL string `json:"authorizationUrl"`
	AccessCode       string `json:"accessCode"`
	Reference        string `json:"reference"`
}

// ReconcileResult summarizes daily subscription reconciliation outcomes.
type ReconcileResult struct {
	TrialsChecked        int
	Reminders14dSent     int
	Reminders3dSent      int
	ExpiredTrials        int
	ExpiredSubscriptions int
}

// InitializeCheckout creates a pending billing transaction and starts a Paystack hosted checkout session.
func InitializeCheckout(
	ctx context.Context,
	team *models.Team,
	actor *models.User,
	plan enums.WorkspacePlan,
	interval enums.BillingInterval,
	billingEmail string,
	callbackURL string,
) (CheckoutResult, error) {
	if team == nil {
		return CheckoutResult{}, errors.New("billing: team is required")
	}
	if (plan != enums.WorkspacePlanPro && plan != enums.WorkspacePlanInvestor) || !interval.Valid() {
		return CheckoutResult{}, ErrInvalidPlanSelection
	}

	svc := services.From(ctx)
	if svc == nil || svc.Paystack == nil || !svc.Paystack.Enabled() {
		return CheckoutResult{}, ErrBillingUnavailable
	}

	email := strings.TrimSpace(billingEmail)
	if email == "" && actor != nil && actor.Email != nil {
		email = strings.TrimSpace(*actor.Email)
	}
	if email == "" {
		return CheckoutResult{}, ErrBillingEmailRequired
	}

	amountMinor, err := svc.Billing.PlanAmountMinor(plan, interval)
	if err != nil {
		return CheckoutResult{}, ErrInvalidPlanSelection
	}

	planCode := svc.Billing.PaystackPlanCode(plan, interval)
	if planCode == "" {
		return CheckoutResult{}, ErrBillingUnavailable
	}
	reference := fmt.Sprintf("fw-%d-%s", team.ID, strings.ReplaceAll(uuid.NewString(), "-", "")[:16])

	var actorID *int64
	if actor != nil {
		id := actor.ID
		actorID = &id
	}
	meta := map[string]any{
		"team_id":          team.ID,
		"team_slug":        team.Slug,
		"plan":             plan.String(),
		"billing_interval": interval.String(),
	}
	if actorID != nil {
		meta["user_id"] = *actorID
	}
	priorSubCode := ""
	existingSub, subErr := model.Query[models.WorkspaceSubscription]().
		WhereEq("team_id", team.ID).
		First(ctx)
	if subErr == nil {
		if existingSub.PaystackSubscriptionCode != nil {
			priorSubCode = strings.TrimSpace(*existingSub.PaystackSubscriptionCode)
		}
	} else if !isNotFound(subErr) {
		return CheckoutResult{}, subErr
	}

	txMeta := make(map[string]any, len(meta)+1)
	for k, v := range meta {
		txMeta[k] = v
	}
	txMeta["prior_subscription_code"] = priorSubCode
	txMetaJSON := db.NewJSON(txMeta)

	txRecord := models.BillingTransaction{
		TeamID:          team.ID,
		UserID:          actorID,
		Reference:       reference,
		Plan:            plan.String(),
		BillingInterval: interval.String(),
		AmountMinor:     amountMinor,
		Currency:        "NGN",
		Status:          enums.BillingTransactionStatusPending.String(),
		Metadata:        &txMetaJSON,
	}
	if err := model.Create(ctx, &txRecord); err != nil {
		return CheckoutResult{}, err
	}

	initRes, err := svc.Paystack.InitializeTransaction(ctx, services.PaystackInitializeRequest{
		Email:       email,
		Amount:      amountMinor,
		Currency:    "NGN",
		Reference:   reference,
		CallbackURL: callbackURL,
		Plan:        planCode,
		Metadata:    meta,
	})
	if err != nil {
		_ = model.Update(ctx, &txRecord, db.Values{
			"status": enums.BillingTransactionStatusFailed.String(),
		})
		return CheckoutResult{}, err
	}

	accessCode := strings.TrimSpace(initRes.AccessCode)
	updates := db.Values{}
	if accessCode != "" {
		updates["paystack_access_code"] = accessCode
	}
	if len(updates) > 0 {
		if err := model.Update(ctx, &txRecord, updates); err != nil {
			return CheckoutResult{}, err
		}
	}

	return CheckoutResult{
		AuthorizationURL: initRes.AuthorizationURL,
		AccessCode:       accessCode,
		Reference:        reference,
	}, nil
}

// CompleteCheckoutFromReference verifies a Paystack transaction reference for team, rejects
// cross-team replay, activates the subscription, and disables any prior differing Paystack
// subscription ONLY AFTER the new payment succeeds.
func CompleteCheckoutFromReference(ctx context.Context, team *models.Team, reference string) (*models.WorkspaceSubscription, error) {
	if team == nil {
		return nil, errors.New("billing: team is required")
	}
	ref := strings.TrimSpace(reference)
	if ref == "" {
		return nil, ErrPaymentNotCompleted
	}

	svc := services.From(ctx)
	if svc == nil || svc.Paystack == nil || !svc.Paystack.Enabled() {
		return nil, ErrBillingUnavailable
	}

	verified, err := svc.Paystack.VerifyTransaction(ctx, ref)
	if err != nil {
		return nil, err
	}

	metaTeamID, hasMetaTeam := metadataInt64(verified.Metadata, "team_id")
	if !hasMetaTeam || metaTeamID != team.ID {
		return nil, ErrCrossTeamTransaction
	}

	var localTx *models.BillingTransaction
	foundTx, err := model.Query[models.BillingTransaction]().
		WhereEq("reference", ref).
		First(ctx)
	if err == nil {
		if foundTx.TeamID != team.ID {
			return nil, ErrCrossTeamTransaction
		}
		localTx = &foundTx
	} else if !isNotFound(err) {
		return nil, err
	}

	if !strings.EqualFold(verified.Status, "success") {
		if localTx != nil && localTx.Status == enums.BillingTransactionStatusPending.String() {
			_ = model.Update(ctx, localTx, db.Values{
				"status": enums.BillingTransactionStatusFailed.String(),
			})
		}
		return nil, ErrPaymentNotCompleted
	}

	plan, interval := resolvePlanAndInterval(svc.Billing, localTx, verified.Metadata, verified.PlanCode)
	if !plan.Valid() || plan == enums.WorkspacePlanStarter || !interval.Valid() {
		return nil, ErrInvalidPlanSelection
	}

	expectedAmount, err := svc.Billing.PlanAmountMinor(plan, interval)
	if err != nil {
		return nil, ErrInvalidPlanSelection
	}
	if localTx != nil && localTx.AmountMinor > 0 {
		expectedAmount = localTx.AmountMinor
	}
	if verified.Amount < expectedAmount || (verified.Currency != "" && !strings.EqualFold(verified.Currency, "NGN")) {
		return nil, ErrPaymentNotCompleted
	}

	now := date.Now(ctx).UTC()
	paidAt := now
	if verified.PaidAt != nil {
		paidAt = verified.PaidAt.UTC()
	}

	var (
		updatedSub      models.WorkspaceSubscription
		priorSubCode    string
		priorEmailToken string
		skipActivation  bool
	)

	err = db.Transaction(ctx, func(txCtx context.Context) error {
		lockedTx, findErr := model.Query[models.BillingTransaction]().
			LockForUpdate().
			WhereEq("reference", ref).
			First(txCtx)
		var txPtr *models.BillingTransaction
		if findErr == nil {
			if lockedTx.TeamID != team.ID {
				return ErrCrossTeamTransaction
			}
			if lockedTx.Status == enums.BillingTransactionStatusSucceeded.String() {
				skipActivation = true
				currentSub, subErr := model.Query[models.WorkspaceSubscription]().
					WhereEq("team_id", team.ID).
					First(txCtx)
				if subErr == nil {
					updatedSub = currentSub
				} else if !isNotFound(subErr) {
					return subErr
				}
				return nil
			}
			txPtr = &lockedTx
		} else if !isNotFound(findErr) {
			return findErr
		}

		currentSub, stale, subErr := findStaleSubscription(txCtx, team.ID, paidAt)
		if subErr != nil {
			return subErr
		}
		if err := upsertSucceededTransaction(txCtx, team.ID, ref, txPtr, plan, interval, verified, paidAt); err != nil {
			return err
		}
		if stale {
			skipActivation = true
			updatedSub = currentSub
			return nil
		}

		sub, prevCode, prevToken, err := activateSubscription(txCtx, team, plan, interval, verified, paidAt, txPtr)
		if err != nil {
			return err
		}
		updatedSub = sub
		priorSubCode = prevCode
		priorEmailToken = prevToken

		if err := teams.SetWorkspacePlan(txCtx, team, plan, nil); err != nil {
			return err
		}

		teamID := team.ID
		subjectType, subjectID := audit.SubjectRef("workspace_subscription", updatedSub.ID)
		_, err = audit.Record(txCtx, audit.Input{
			TeamID:      &teamID,
			Action:      "billing.checkout_completed",
			SubjectType: subjectType,
			SubjectID:   subjectID,
			NewValues: map[string]any{
				"reference":        ref,
				"plan":             plan.String(),
				"billing_interval": interval.String(),
				"amount_minor":     verified.Amount,
			},
		})
		return err
	})
	if err != nil {
		return nil, err
	}

	if !skipActivation {
		// Only disable the old Paystack subscription when activation actually replaced it.
		disableSupersededSubscription(ctx, svc, team.ID, priorSubCode, priorEmailToken)
	}

	return &updatedSub, nil
}

// ProcessPaystackWebhook processes a signature-verified Paystack webhook body idempotently.
// Returns duplicate=true when the delivery event key was already recorded.
func ProcessPaystackWebhook(ctx context.Context, rawBody []byte) (bool, error) {
	var envelope struct {
		Event string         `json:"event"`
		Data  map[string]any `json:"data"`
	}
	if err := json.Unmarshal(rawBody, &envelope); err != nil {
		return false, err
	}

	eventType := strings.TrimSpace(envelope.Event)
	if eventType == "" {
		return false, errors.New("billing: webhook event name missing")
	}

	eventKey := buildWebhookEventKey(eventType, envelope.Data, rawBody)
	ref := stringField(envelope.Data, "reference")
	now := date.Now(ctx).UTC()

	payloadMap := map[string]any{
		"event": eventType,
		"data":  envelope.Data,
	}
	payloadJSON, err := json.Marshal(payloadMap)
	if err != nil {
		return false, err
	}

	insertValues := db.Values{
		"event_key":  eventKey,
		"event_type": eventType,
		"payload":    string(payloadJSON),
		"created_at": now,
		"updated_at": now,
	}
	if ref != "" {
		insertValues["reference"] = ref
	}

	inserted, err := db.Table("billing_webhook_events").InsertOrIgnore(ctx, insertValues)
	if err != nil {
		return false, err
	}
	if inserted == 0 {
		return true, nil
	}

	if err := handleWebhookEvent(ctx, eventType, envelope.Data, now); err != nil {
		_, _ = db.Table("billing_webhook_events").WhereEq("event_key", eventKey).Delete(ctx)
		return false, err
	}

	_, _ = db.Table("billing_webhook_events").
		WhereEq("event_key", eventKey).
		Update(ctx, db.Values{
			"processed_at": now,
			"updated_at":   now,
		})

	return false, nil
}

// CancelSubscription disables recurring Paystack billing (when linked) and marks the subscription
// non_renewing (preserving paid time) or canceled immediately when no paid period remains.
func CancelSubscription(ctx context.Context, team *models.Team, actor *models.User) (*models.WorkspaceSubscription, error) {
	if team == nil {
		return nil, errors.New("billing: team is required")
	}

	sub, err := model.Query[models.WorkspaceSubscription]().
		WhereEq("team_id", team.ID).
		First(ctx)
	if err != nil {
		if isNotFound(err) {
			return nil, ErrNoActiveSubscription
		}
		return nil, err
	}

	status := enums.SubscriptionStatus(sub.Status)
	if status != enums.SubscriptionStatusActive &&
		status != enums.SubscriptionStatusPastDue &&
		status != enums.SubscriptionStatusTrialing {
		return nil, ErrNoActiveSubscription
	}

	var priorSubCode string
	if sub.PaystackSubscriptionCode != nil {
		priorSubCode = strings.TrimSpace(*sub.PaystackSubscriptionCode)
	}

	svc := services.From(ctx)
	if priorSubCode != "" &&
		sub.PaystackEmailToken != nil && strings.TrimSpace(*sub.PaystackEmailToken) != "" &&
		svc != nil && svc.Paystack != nil && svc.Paystack.Enabled() {
		if err := svc.Paystack.DisableSubscription(ctx, *sub.PaystackSubscriptionCode, *sub.PaystackEmailToken); err != nil {
			return nil, err
		}
	}

	now := date.Now(ctx).UTC()
	var (
		nextStatus         enums.SubscriptionStatus
		downgradeToStarter bool
	)

	err = db.Transaction(ctx, func(txCtx context.Context) error {
		locked, err := model.Query[models.WorkspaceSubscription]().
			LockForUpdate().
			WhereEq("id", sub.ID).
			First(txCtx)
		if err != nil {
			return err
		}

		lockedStatus := enums.SubscriptionStatus(locked.Status)
		if lockedStatus != enums.SubscriptionStatusActive &&
			lockedStatus != enums.SubscriptionStatusPastDue &&
			lockedStatus != enums.SubscriptionStatusTrialing {
			return ErrNoActiveSubscription
		}
		if priorSubCode != "" && (locked.PaystackSubscriptionCode == nil || strings.TrimSpace(*locked.PaystackSubscriptionCode) != priorSubCode) {
			sub = locked
			return nil
		}

		nextStatus = enums.SubscriptionStatusCanceled
		downgradeToStarter = true
		if (lockedStatus == enums.SubscriptionStatusActive || lockedStatus == enums.SubscriptionStatusPastDue) &&
			locked.CurrentPeriodEnd != nil && locked.CurrentPeriodEnd.UTC().After(now) {
			nextStatus = enums.SubscriptionStatusNonRenewing
			downgradeToStarter = false
		}

		if err := model.Update(txCtx, &locked, db.Values{
			"status":      nextStatus.String(),
			"canceled_at": now,
		}); err != nil {
			return err
		}
		locked.Status = nextStatus.String()
		locked.CanceledAt = &now
		sub = locked

		if downgradeToStarter {
			if err := teams.SetWorkspacePlan(txCtx, team, enums.WorkspacePlanStarter, actor); err != nil {
				return err
			}
		}

		var actorID *int64
		if actor != nil {
			id := actor.ID
			actorID = &id
		}
		teamID := team.ID
		subjectType, subjectID := audit.SubjectRef("workspace_subscription", sub.ID)
		_, err = audit.Record(txCtx, audit.Input{
			TeamID:      &teamID,
			ActorID:     actorID,
			Action:      "billing.subscription_canceled",
			SubjectType: subjectType,
			SubjectID:   subjectID,
			NewValues: map[string]any{
				"status": nextStatus.String(),
			},
		})
		return err
	})
	if err != nil {
		return nil, err
	}

	return &sub, nil
}

// ReconcileSubscriptions sends idempotent 14d/3d/0d trial reminders and downgrades expired trials,
// elapsed non_renewing periods, and past_due subscriptions beyond the 7-day grace window to Starter
// without deleting any workspace data.
func ReconcileSubscriptions(ctx context.Context) (ReconcileResult, error) {
	now := date.Now(ctx).UTC()
	var result ReconcileResult

	subs, err := model.Query[models.WorkspaceSubscription]().
		WhereIn("status", []string{
			enums.SubscriptionStatusTrialing.String(),
			enums.SubscriptionStatusNonRenewing.String(),
			enums.SubscriptionStatusPastDue.String(),
		}).
		OrderBy("id").
		Get(ctx)
	if err != nil {
		return result, err
	}

	for _, sub := range subs {
		team, err := model.Query[models.Team]().
			WhereNull("deleted_at").
			WhereEq("id", sub.TeamID).
			First(ctx)
		if err != nil {
			if isNotFound(err) {
				continue
			}
			return result, err
		}

		switch enums.SubscriptionStatus(sub.Status) {
		case enums.SubscriptionStatusTrialing:
			if sub.TrialEndsAt == nil {
				continue
			}
			result.TrialsChecked++
			if err := reconcileTrial(ctx, &team, &sub, now, &result); err != nil {
				return result, err
			}

		case enums.SubscriptionStatusNonRenewing:
			if sub.CurrentPeriodEnd != nil && !sub.CurrentPeriodEnd.UTC().After(now) {
				expired, err := expireSubscription(ctx, &team, sub.ID, enums.SubscriptionStatusNonRenewing, "billing.subscription_expired", now)
				if err != nil {
					return result, err
				}
				if expired {
					result.ExpiredSubscriptions++
				}
			}

		case enums.SubscriptionStatusPastDue:
			if sub.CurrentPeriodEnd != nil && !sub.CurrentPeriodEnd.UTC().Add(teams.PastDueGracePeriod).After(now) {
				expired, err := expireSubscription(ctx, &team, sub.ID, enums.SubscriptionStatusPastDue, "billing.past_due_expired", now)
				if err != nil {
					return result, err
				}
				if expired {
					result.ExpiredSubscriptions++
				}
			}
		}
	}

	return result, nil
}

func reconcileTrial(ctx context.Context, team *models.Team, sub *models.WorkspaceSubscription, now time.Time, result *ReconcileResult) error {
	endsAt := sub.TrialEndsAt.UTC()
	remaining := endsAt.Sub(now)
	reminders := cloneReminderMap(sub.TrialRemindersSent)

	if remaining <= 0 {
		var (
			didExpire    bool
			notifyExpire bool
			expiredEnds  time.Time
		)
		if err := db.Transaction(ctx, func(txCtx context.Context) error {
			locked, err := model.Query[models.WorkspaceSubscription]().
				LockForUpdate().
				WhereEq("id", sub.ID).
				First(txCtx)
			if err != nil {
				if isNotFound(err) {
					return nil
				}
				return err
			}
			if locked.Status != enums.SubscriptionStatusTrialing.String() || locked.TrialEndsAt == nil || locked.TrialEndsAt.UTC().After(now) {
				return nil
			}
			lockedReminders := cloneReminderMap(locked.TrialRemindersSent)
			expiredEnds = locked.TrialEndsAt.UTC()
			if _, sent := lockedReminders["0d"]; !sent {
				notifyExpire = true
				lockedReminders["0d"] = now.Format(time.RFC3339)
			}
			remJSON := db.NewJSON(lockedReminders)
			if err := model.Update(txCtx, &locked, db.Values{
				"status":               enums.SubscriptionStatusExpired.String(),
				"trial_reminders_sent": remJSON,
			}); err != nil {
				return err
			}
			if err := teams.SetWorkspacePlan(txCtx, team, enums.WorkspacePlanStarter, nil); err != nil {
				return err
			}
			teamID := team.ID
			subjectType, subjectID := audit.SubjectRef("workspace_subscription", locked.ID)
			_, err = audit.Record(txCtx, audit.Input{
				TeamID:      &teamID,
				Action:      "billing.trial_expired",
				SubjectType: subjectType,
				SubjectID:   subjectID,
				NewValues: map[string]any{
					"status": enums.SubscriptionStatusExpired.String(),
					"plan":   enums.WorkspacePlanStarter.String(),
				},
			})
			if err != nil {
				return err
			}
			didExpire = true
			return nil
		}); err != nil {
			return err
		}
		if didExpire {
			result.ExpiredTrials++
			if notifyExpire {
				eventKey := fmt.Sprintf("billing.trial_expired:%d:%d", team.ID, expiredEnds.Unix())
				if err := notifyBillingAdmins(ctx, *team, "billing.trial_expired", eventKey, map[string]any{
					"message": "Your free trial has ended. Your workspace is now on Starter (Free) with all farm records preserved.",
				}); err != nil {
					return err
				}
			}
		}
		return nil
	}

	var milestone string
	var message string
	if remaining <= 3*24*time.Hour {
		if _, sent := reminders["3d"]; !sent {
			milestone = "3d"
			message = "Your Farmwell free trial ends in 3 days or less. Choose a plan to keep unlimited farms, team members, and AI features."
		}
	} else if remaining <= 14*24*time.Hour {
		if _, sent := reminders["14d"]; !sent {
			milestone = "14d"
			message = "Your Farmwell free trial ends in under 2 weeks. Review plans anytime in Billing."
		}
	}

	if milestone == "" {
		return nil
	}

	var shouldNotify bool
	if err := db.Transaction(ctx, func(txCtx context.Context) error {
		locked, err := model.Query[models.WorkspaceSubscription]().
			LockForUpdate().
			WhereEq("id", sub.ID).
			First(txCtx)
		if err != nil {
			if isNotFound(err) {
				return nil
			}
			return err
		}
		if locked.Status != enums.SubscriptionStatusTrialing.String() || locked.TrialEndsAt == nil || !locked.TrialEndsAt.UTC().After(now) {
			return nil
		}
		lockedRemaining := locked.TrialEndsAt.UTC().Sub(now)
		if (milestone == "3d" && lockedRemaining > 3*24*time.Hour) ||
			(milestone == "14d" && lockedRemaining > 14*24*time.Hour) {
			return nil
		}
		lockedReminders := cloneReminderMap(locked.TrialRemindersSent)
		if _, sent := lockedReminders[milestone]; sent {
			return nil
		}
		lockedReminders[milestone] = now.Format(time.RFC3339)
		remJSON := db.NewJSON(lockedReminders)
		if err := model.Update(txCtx, &locked, db.Values{
			"trial_reminders_sent": remJSON,
		}); err != nil {
			return err
		}
		endsAt = locked.TrialEndsAt.UTC()
		shouldNotify = true
		return nil
	}); err != nil {
		return err
	}
	if !shouldNotify {
		return nil
	}

	eventKey := fmt.Sprintf("billing.trial_reminder:%d:%s:%d", team.ID, milestone, endsAt.Unix())
	if err := notifyBillingAdmins(ctx, *team, "billing.trial_reminder", eventKey, map[string]any{
		"milestone": milestone,
		"message":   message,
	}); err != nil {
		return err
	}

	if milestone == "14d" {
		result.Reminders14dSent++
	} else {
		result.Reminders3dSent++
	}
	return nil
}

func expireSubscription(ctx context.Context, team *models.Team, subID int64, expectedStatus enums.SubscriptionStatus, auditAction string, now time.Time) (bool, error) {
	var expired bool
	err := db.Transaction(ctx, func(txCtx context.Context) error {
		locked, err := model.Query[models.WorkspaceSubscription]().
			LockForUpdate().
			WhereEq("id", subID).
			First(txCtx)
		if err != nil {
			if isNotFound(err) {
				return nil
			}
			return err
		}
		if locked.Status != expectedStatus.String() || locked.CurrentPeriodEnd == nil {
			return nil
		}
		deadline := locked.CurrentPeriodEnd.UTC()
		if expectedStatus == enums.SubscriptionStatusPastDue {
			deadline = deadline.Add(teams.PastDueGracePeriod)
		}
		if deadline.After(now) {
			return nil
		}

		if err := model.Update(txCtx, &locked, db.Values{
			"status": enums.SubscriptionStatusExpired.String(),
		}); err != nil {
			return err
		}
		if err := teams.SetWorkspacePlan(txCtx, team, enums.WorkspacePlanStarter, nil); err != nil {
			return err
		}
		teamID := team.ID
		subjectType, subjectID := audit.SubjectRef("workspace_subscription", locked.ID)
		_, err = audit.Record(txCtx, audit.Input{
			TeamID:      &teamID,
			Action:      auditAction,
			SubjectType: subjectType,
			SubjectID:   subjectID,
			NewValues: map[string]any{
				"status": enums.SubscriptionStatusExpired.String(),
				"plan":   enums.WorkspacePlanStarter.String(),
			},
		})
		if err != nil {
			return err
		}
		expired = true
		return nil
	})
	return expired, err
}

func handleWebhookEvent(ctx context.Context, eventType string, data map[string]any, now time.Time) error {
	switch eventType {
	case "charge.success":
		return handleChargeSuccessWebhook(ctx, data, now)
	case "subscription.create":
		return handleSubscriptionCreateWebhook(ctx, data, now)
	case "subscription.not_renew":
		return handleSubscriptionNotRenewWebhook(ctx, data, now)
	case "subscription.disable":
		return handleSubscriptionDisableWebhook(ctx, data, now)
	case "invoice.payment_failed":
		return handleInvoicePaymentFailedWebhook(ctx, data, now)
	default:
		return nil
	}
}

func handleChargeSuccessWebhook(ctx context.Context, data map[string]any, now time.Time) error {
	ref := stringField(data, "reference")
	meta := mapField(data, "metadata")
	customer := mapField(data, "customer")
	auth := mapField(data, "authorization")
	subObj := mapField(data, "subscription")
	planCode := firstNonEmpty(stringField(mapField(data, "plan_object"), "plan_code"), stringField(data, "plan"))
	if planCode == "" {
		planCode = stringField(mapField(data, "plan"), "plan_code")
	}

	var localTx *models.BillingTransaction
	if ref != "" {
		found, err := model.Query[models.BillingTransaction]().WhereEq("reference", ref).First(ctx)
		if err == nil {
			localTx = &found
		} else if !isNotFound(err) {
			return err
		}
	}

	svc := services.From(ctx)
	var billingCfg services.BillingConfig
	if svc != nil {
		billingCfg = svc.Billing
	}
	plan, interval := resolvePlanAndInterval(billingCfg, localTx, meta, planCode)
	if !plan.Valid() || plan == enums.WorkspacePlanStarter || !interval.Valid() {
		return nil
	}

	var team models.Team
	var hasTeam bool
	var identified bool
	if localTx != nil {
		identified = true
		found, err := model.Query[models.Team]().WhereNull("deleted_at").WhereEq("id", localTx.TeamID).First(ctx)
		if err == nil {
			team = found
			hasTeam = true
		} else if !isNotFound(err) {
			return err
		}
	}
	if !hasTeam && !identified {
		if teamID, ok := metadataInt64(meta, "team_id"); ok {
			identified = true
			found, err := model.Query[models.Team]().WhereNull("deleted_at").WhereEq("id", teamID).First(ctx)
			if err == nil {
				team = found
				hasTeam = true
			} else if !isNotFound(err) {
				return err
			}
		}
	}
	subCode := stringField(subObj, "subscription_code")
	if !hasTeam && !identified && subCode != "" {
		existing, err := model.Query[models.WorkspaceSubscription]().WhereEq("paystack_subscription_code", subCode).First(ctx)
		if err == nil {
			identified = true
			found, teamErr := model.Query[models.Team]().WhereNull("deleted_at").WhereEq("id", existing.TeamID).First(ctx)
			if teamErr == nil {
				team = found
				hasTeam = true
			} else if !isNotFound(teamErr) {
				return teamErr
			}
		} else if !isNotFound(err) {
			return err
		}
	}
	if !hasTeam && !identified {
		if custCode := stringField(customer, "customer_code"); custCode != "" {
			candidates, err := model.Query[models.WorkspaceSubscription]().
				WhereEq("paystack_customer_code", custCode).
				OrderByDesc("id").
				Get(ctx)
			if err != nil {
				return err
			}
			type subTeamPair struct {
				sub  models.WorkspaceSubscription
				team models.Team
			}
			var matched []subTeamPair
			trimmedPlan := strings.TrimSpace(planCode)
			for _, candidate := range candidates {
				if subCode != "" {
					if !matchesUnlinkedSubscriptionAndPlan(candidate, planCode) {
						continue
					}
				} else if trimmedPlan != "" && candidate.PaystackPlanCode != nil && strings.TrimSpace(*candidate.PaystackPlanCode) != "" {
					if strings.TrimSpace(*candidate.PaystackPlanCode) != trimmedPlan {
						continue
					}
				} else if candidate.Plan != plan.String() || (candidate.BillingInterval != nil && *candidate.BillingInterval != interval.String()) {
					continue
				}
				found, err := model.Query[models.Team]().WhereNull("deleted_at").WhereEq("id", candidate.TeamID).First(ctx)
				if err == nil {
					matched = append(matched, subTeamPair{sub: candidate, team: found})
				} else if !isNotFound(err) {
					return err
				}
			}
			if len(matched) > 1 {
				if authCode := stringField(auth, "authorization_code"); authCode != "" {
					var narrowed []subTeamPair
					for _, pair := range matched {
						if pair.sub.PaystackAuthorizationCode != nil && strings.TrimSpace(*pair.sub.PaystackAuthorizationCode) == authCode {
							narrowed = append(narrowed, pair)
						}
					}
					if len(narrowed) == 1 {
						matched = narrowed
					}
				}
			}
			if len(matched) == 1 {
				team = matched[0].team
				hasTeam = true
			} else if len(matched) > 1 {
				slog.WarnContext(ctx, "Skipping ambiguous Paystack charge.success webhook without unique team identifier.",
					"reference", ref,
					"customer_code", custCode,
					"plan_code", planCode,
					"match_count", len(matched),
				)
				return nil
			}
		}
	}
	if !hasTeam {
		return nil
	}

	paidAt := now
	if raw := stringField(data, "paid_at"); raw != "" {
		if parsed := parseWebhookTime(raw); parsed != nil {
			paidAt = *parsed
		}
	}

	verified := services.PaystackTransaction{
		ID:        anyToString(data["id"]),
		Status:    "success",
		Reference: ref,
		Amount:    anyToInt64(data["amount"]),
		Currency:  firstNonEmpty(stringField(data, "currency"), "NGN"),
		PaidAt:    &paidAt,
		PlanCode:  planCode,
		Customer: services.PaystackCustomer{
			CustomerCode: stringField(customer, "customer_code"),
			Email:        stringField(customer, "email"),
		},
		Authorization: services.PaystackAuthorization{
			AuthorizationCode: stringField(auth, "authorization_code"),
		},
		Subscription: services.PaystackSubscriptionRef{
			SubscriptionCode: stringField(subObj, "subscription_code"),
			EmailToken:       stringField(subObj, "email_token"),
		},
		Metadata: meta,
	}

	var (
		priorSubCode    string
		priorEmailToken string
		skipActivation  bool
	)

	err := db.Transaction(ctx, func(txCtx context.Context) error {
		var txPtr *models.BillingTransaction
		if ref != "" {
			lockedTx, findErr := model.Query[models.BillingTransaction]().
				LockForUpdate().
				WhereEq("reference", ref).
				First(txCtx)
			if findErr == nil {
				if lockedTx.TeamID != team.ID {
					return ErrCrossTeamTransaction
				}
				if lockedTx.Status == enums.BillingTransactionStatusSucceeded.String() {
					skipActivation = true
					return nil
				}
				txPtr = &lockedTx
			} else if !isNotFound(findErr) {
				return findErr
			}
		}

		_, stale, subErr := findStaleSubscription(txCtx, team.ID, paidAt)
		if subErr != nil {
			return subErr
		}
		if ref != "" {
			if err := upsertSucceededTransaction(txCtx, team.ID, ref, txPtr, plan, interval, verified, paidAt); err != nil {
				return err
			}
		}
		if stale {
			skipActivation = true
			return nil
		}

		_, prevCode, prevToken, err := activateSubscription(txCtx, &team, plan, interval, verified, paidAt, txPtr)
		if err != nil {
			return err
		}
		priorSubCode = prevCode
		priorEmailToken = prevToken
		return teams.SetWorkspacePlan(txCtx, &team, plan, nil)
	})
	if err != nil {
		return err
	}

	if !skipActivation {
		disableSupersededSubscription(ctx, svc, team.ID, priorSubCode, priorEmailToken)
	}
	return nil
}

func disableSupersededSubscription(ctx context.Context, svc *services.Services, teamID int64, priorSubCode, priorEmailToken string) {
	if svc == nil || svc.Paystack == nil || !svc.Paystack.Enabled() {
		return
	}
	priorCode := strings.TrimSpace(priorSubCode)
	priorToken := strings.TrimSpace(priorEmailToken)
	if priorCode == "" || priorToken == "" {
		return
	}
	if disableErr := svc.Paystack.DisableSubscription(ctx, priorCode, priorToken); disableErr != nil {
		slog.WarnContext(ctx, "Failed to disable superseded Paystack subscription.",
			"team_id", teamID,
			"prior_subscription_code", priorCode,
			"error", disableErr,
		)
	}
}

func handleSubscriptionCreateWebhook(ctx context.Context, data map[string]any, now time.Time) error {
	subCode := stringField(data, "subscription_code")
	emailToken := stringField(data, "email_token")
	customer := mapField(data, "customer")
	custCode := stringField(customer, "customer_code")
	custEmail := stringField(customer, "email")
	planObj := mapField(data, "plan")
	planCode := firstNonEmpty(stringField(planObj, "plan_code"), stringField(data, "plan"))
	nextPayment := parseWebhookTime(stringField(data, "next_payment_date"))

	sub, found, err := findSubscriptionForCreateWebhook(ctx, subCode, custCode, custEmail, planCode)
	if err != nil || !found {
		return err
	}

	return db.Transaction(ctx, func(txCtx context.Context) error {
		locked, err := model.Query[models.WorkspaceSubscription]().
			LockForUpdate().
			WhereEq("id", sub.ID).
			First(txCtx)
		if err != nil {
			if isNotFound(err) {
				return nil
			}
			return err
		}
		if locked.PaystackSubscriptionCode != nil && strings.TrimSpace(*locked.PaystackSubscriptionCode) != "" &&
			strings.TrimSpace(*locked.PaystackSubscriptionCode) != subCode {
			return nil
		}
		if locked.PaystackPlanCode != nil && strings.TrimSpace(*locked.PaystackPlanCode) != "" &&
			planCode != "" && strings.TrimSpace(*locked.PaystackPlanCode) != planCode {
			return nil
		}

		updates := db.Values{}
		lockedStatus := enums.SubscriptionStatus(locked.Status)
		canActivate := lockedStatus == enums.SubscriptionStatusActive || lockedStatus == enums.SubscriptionStatusPastDue
		if canActivate {
			updates["status"] = enums.SubscriptionStatusActive.String()
			updates["canceled_at"] = nil
		}
		if subCode != "" {
			updates["paystack_subscription_code"] = subCode
		}
		if emailToken != "" {
			updates["paystack_email_token"] = emailToken
		}
		if custCode != "" {
			updates["paystack_customer_code"] = custCode
		}
		if planCode != "" {
			updates["paystack_plan_code"] = planCode
		}
		if canActivate && nextPayment != nil && nextPayment.After(now) {
			updates["current_period_end"] = *nextPayment
		}
		if len(updates) == 0 {
			return nil
		}

		return model.Update(txCtx, &locked, updates)
	})
}

func handleSubscriptionNotRenewWebhook(ctx context.Context, data map[string]any, now time.Time) error {
	subCode := stringField(data, "subscription_code")
	customer := mapField(data, "customer")
	sub, found, err := findSubscriptionForLifecycleWebhook(ctx, subCode, stringField(customer, "customer_code"))
	if err != nil || !found {
		return err
	}

	return db.Transaction(ctx, func(txCtx context.Context) error {
		locked, err := model.Query[models.WorkspaceSubscription]().
			LockForUpdate().
			WhereEq("id", sub.ID).
			First(txCtx)
		if err != nil {
			if isNotFound(err) {
				return nil
			}
			return err
		}
		if subCode != "" && (locked.PaystackSubscriptionCode == nil || strings.TrimSpace(*locked.PaystackSubscriptionCode) != subCode) {
			return nil
		}
		lockedStatus := enums.SubscriptionStatus(locked.Status)
		if lockedStatus == enums.SubscriptionStatusCanceled || lockedStatus == enums.SubscriptionStatusExpired {
			return nil
		}
		if err := model.Update(txCtx, &locked, db.Values{
			"status":      enums.SubscriptionStatusNonRenewing.String(),
			"canceled_at": now,
		}); err != nil {
			return err
		}
		teamID := locked.TeamID
		subjectType, subjectID := audit.SubjectRef("workspace_subscription", locked.ID)
		_, err = audit.Record(txCtx, audit.Input{
			TeamID:      &teamID,
			Action:      "billing.subscription_not_renewing",
			SubjectType: subjectType,
			SubjectID:   subjectID,
			NewValues:   map[string]any{"status": enums.SubscriptionStatusNonRenewing.String()},
		})
		return err
	})
}

func handleSubscriptionDisableWebhook(ctx context.Context, data map[string]any, now time.Time) error {
	subCode := stringField(data, "subscription_code")
	customer := mapField(data, "customer")
	sub, found, err := findSubscriptionForLifecycleWebhook(ctx, subCode, stringField(customer, "customer_code"))
	if err != nil || !found {
		return err
	}

	return db.Transaction(ctx, func(txCtx context.Context) error {
		locked, err := model.Query[models.WorkspaceSubscription]().
			LockForUpdate().
			WhereEq("id", sub.ID).
			First(txCtx)
		if err != nil {
			if isNotFound(err) {
				return nil
			}
			return err
		}
		if subCode != "" && (locked.PaystackSubscriptionCode == nil || strings.TrimSpace(*locked.PaystackSubscriptionCode) != subCode) {
			return nil
		}
		// If paid period still remains, transition to non_renewing rather than cutting off prepaid access.
		nextStatus := enums.SubscriptionStatusCanceled
		downgrade := true
		if locked.CurrentPeriodEnd != nil && locked.CurrentPeriodEnd.UTC().After(now) {
			nextStatus = enums.SubscriptionStatusNonRenewing
			downgrade = false
		}
		if err := model.Update(txCtx, &locked, db.Values{
			"status":      nextStatus.String(),
			"canceled_at": now,
		}); err != nil {
			return err
		}
		if downgrade {
			if err := teams.SetWorkspacePlan(txCtx, &models.Team{ID: locked.TeamID}, enums.WorkspacePlanStarter, nil); err != nil {
				return err
			}
		}
		teamID := locked.TeamID
		subjectType, subjectID := audit.SubjectRef("workspace_subscription", locked.ID)
		_, err = audit.Record(txCtx, audit.Input{
			TeamID:      &teamID,
			Action:      "billing.subscription_disabled",
			SubjectType: subjectType,
			SubjectID:   subjectID,
			NewValues:   map[string]any{"status": nextStatus.String()},
		})
		return err
	})
}

func handleInvoicePaymentFailedWebhook(ctx context.Context, data map[string]any, now time.Time) error {
	subObj := mapField(data, "subscription")
	customer := mapField(data, "customer")
	subCode := firstNonEmpty(stringField(subObj, "subscription_code"), stringField(data, "subscription_code"))
	sub, found, err := findSubscriptionForLifecycleWebhook(ctx, subCode, stringField(customer, "customer_code"))
	if err != nil || !found {
		return err
	}

	var updated bool
	if err := db.Transaction(ctx, func(txCtx context.Context) error {
		locked, err := model.Query[models.WorkspaceSubscription]().
			LockForUpdate().
			WhereEq("id", sub.ID).
			First(txCtx)
		if err != nil {
			if isNotFound(err) {
				return nil
			}
			return err
		}
		if subCode != "" && (locked.PaystackSubscriptionCode == nil || strings.TrimSpace(*locked.PaystackSubscriptionCode) != subCode) {
			return nil
		}
		lockedStatus := enums.SubscriptionStatus(locked.Status)
		if lockedStatus == enums.SubscriptionStatusCanceled || lockedStatus == enums.SubscriptionStatusExpired {
			return nil
		}
		if err := model.Update(txCtx, &locked, db.Values{
			"status": enums.SubscriptionStatusPastDue.String(),
		}); err != nil {
			return err
		}
		teamID := locked.TeamID
		subjectType, subjectID := audit.SubjectRef("workspace_subscription", locked.ID)
		_, err = audit.Record(txCtx, audit.Input{
			TeamID:      &teamID,
			Action:      "billing.payment_failed",
			SubjectType: subjectType,
			SubjectID:   subjectID,
			NewValues:   map[string]any{"status": enums.SubscriptionStatusPastDue.String()},
		})
		if err != nil {
			return err
		}
		updated = true
		return nil
	}); err != nil {
		return err
	}
	if !updated {
		return nil
	}

	team, err := model.Query[models.Team]().WhereNull("deleted_at").WhereEq("id", sub.TeamID).First(ctx)
	if err != nil {
		if isNotFound(err) {
			return nil
		}
		return err
	}

	eventKey := fmt.Sprintf("billing.past_due:%d:%s", team.ID, firstNonEmpty(stringField(data, "invoice_code"), now.Format("2006-01-02")))
	return notifyBillingAdmins(ctx, team, "billing.past_due", eventKey, map[string]any{
		"message": "Your latest subscription payment failed. Update your payment method within 7 days to avoid downgrading to Starter (Free).",
	})
}

func upsertSucceededTransaction(
	ctx context.Context,
	teamID int64,
	reference string,
	localTx *models.BillingTransaction,
	plan enums.WorkspacePlan,
	interval enums.BillingInterval,
	verified services.PaystackTransaction,
	paidAt time.Time,
) error {
	var paystackTxID *string
	if verified.ID != "" {
		id := verified.ID
		paystackTxID = &id
	}
	currency := firstNonEmpty(strings.ToUpper(verified.Currency), "NGN")

	if localTx != nil {
		updates := db.Values{
			"status":  enums.BillingTransactionStatusSucceeded.String(),
			"paid_at": paidAt,
		}
		if paystackTxID != nil {
			updates["paystack_transaction_id"] = *paystackTxID
		}
		if verified.Amount > 0 {
			updates["amount_minor"] = verified.Amount
		}
		return model.Update(ctx, localTx, updates)
	}

	var metaPtr *db.JSON[map[string]any]
	if len(verified.Metadata) > 0 {
		m := db.NewJSON(verified.Metadata)
		metaPtr = &m
	}
	record := models.BillingTransaction{
		TeamID:                teamID,
		Reference:             reference,
		Plan:                  plan.String(),
		BillingInterval:       interval.String(),
		AmountMinor:           verified.Amount,
		Currency:              currency,
		Status:                enums.BillingTransactionStatusSucceeded.String(),
		PaystackTransactionID: paystackTxID,
		PaidAt:                &paidAt,
		Metadata:              metaPtr,
	}
	return model.Create(ctx, &record)
}

func activateSubscription(
	ctx context.Context,
	team *models.Team,
	plan enums.WorkspacePlan,
	interval enums.BillingInterval,
	verified services.PaystackTransaction,
	paidAt time.Time,
	localTx *models.BillingTransaction,
) (models.WorkspaceSubscription, string, string, error) {
	existing, err := model.Query[models.WorkspaceSubscription]().
		LockForUpdate().
		WhereEq("team_id", team.ID).
		First(ctx)
	hasExisting := true
	if err != nil {
		if isNotFound(err) {
			hasExisting = false
		} else {
			return models.WorkspaceSubscription{}, "", "", err
		}
	}

	var priorSubCode, priorEmailToken string
	if hasExisting {
		if existing.PaystackSubscriptionCode != nil {
			priorSubCode = strings.TrimSpace(*existing.PaystackSubscriptionCode)
		}
		if existing.PaystackEmailToken != nil {
			priorEmailToken = strings.TrimSpace(*existing.PaystackEmailToken)
		}
	}

	intervalStr := interval.String()
	custCode := nullString(verified.Customer.CustomerCode)
	subCode := nullString(verified.Subscription.SubscriptionCode)
	emailToken := nullString(verified.Subscription.EmailToken)
	planCode := nullString(verified.PlanCode)
	authCode := nullString(verified.Authorization.AuthorizationCode)
	billingEmail := nullString(verified.Customer.Email)

	isNewCheckout := localTx != nil
	hasCheckoutPriorSub := false
	checkoutPriorSubCode := ""
	if localTx != nil && localTx.Metadata != nil {
		if raw, ok := localTx.Metadata.V["prior_subscription_code"]; ok {
			hasCheckoutPriorSub = true
			checkoutPriorSubCode = strings.TrimSpace(anyToString(raw))
		}
	}

	existingPlanCode := ""
	if hasExisting && existing.PaystackPlanCode != nil {
		existingPlanCode = strings.TrimSpace(*existing.PaystackPlanCode)
	}
	incomingPlanCode := ""
	if planCode != nil {
		incomingPlanCode = strings.TrimSpace(*planCode)
	}
	paystackPlanDiffers := existingPlanCode != "" && incomingPlanCode != "" && existingPlanCode != incomingPlanCode
	paystackPlanMatches := existingPlanCode != "" && incomingPlanCode != "" && existingPlanCode == incomingPlanCode

	attachedForThisCheckout := false
	if hasExisting && subCode == nil && priorSubCode != "" && !paystackPlanDiffers {
		if hasCheckoutPriorSub {
			attachedForThisCheckout = priorSubCode != checkoutPriorSubCode
		} else if paystackPlanMatches && existing.CurrentPeriodStart == nil {
			attachedForThisCheckout = true
		}
	}

	planChanged := false
	priorWasEnded := false
	if hasExisting {
		planChanged = plan.String() != existing.Plan ||
			existing.BillingInterval == nil || *existing.BillingInterval != intervalStr ||
			paystackPlanDiffers
		existingStatus := enums.SubscriptionStatus(existing.Status)
		priorWasEnded = existingStatus == enums.SubscriptionStatusCanceled ||
			existingStatus == enums.SubscriptionStatusNonRenewing ||
			existingStatus == enums.SubscriptionStatusExpired
	}

	periodEnd := addBillingInterval(paidAt, interval)
	if hasExisting && existing.CurrentPeriodEnd != nil && existing.CurrentPeriodEnd.UTC().After(periodEnd) &&
		priorSubCode != "" && !planChanged && !isNewCheckout && !priorWasEnded && (subCode == nil || *subCode == priorSubCode) {
		periodEnd = existing.CurrentPeriodEnd.UTC()
	}

	if hasExisting {
		updates := db.Values{
			"plan":                 plan.String(),
			"billing_interval":     intervalStr,
			"status":               enums.SubscriptionStatusActive.String(),
			"current_period_start": paidAt,
			"current_period_end":   periodEnd,
			"canceled_at":          nil,
		}
		if custCode != nil {
			updates["paystack_customer_code"] = *custCode
		}
		replacedSub := false
		if subCode != nil {
			updates["paystack_subscription_code"] = *subCode
			if emailToken != nil {
				updates["paystack_email_token"] = *emailToken
			}
			replacedSub = priorSubCode != "" && *subCode != priorSubCode && !priorWasEnded
		} else if priorSubCode != "" && !attachedForThisCheckout && (planChanged || isNewCheckout || priorWasEnded) {
			updates["paystack_subscription_code"] = nil
			updates["paystack_email_token"] = nil
			replacedSub = (planChanged || isNewCheckout) && !priorWasEnded
		}
		if planCode != nil {
			updates["paystack_plan_code"] = *planCode
		}
		if authCode != nil {
			updates["paystack_authorization_code"] = *authCode
		}
		if billingEmail != nil {
			updates["billing_email"] = *billingEmail
		}

		if err := model.Update(ctx, &existing, updates); err != nil {
			return models.WorkspaceSubscription{}, "", "", err
		}
		existing.Plan = plan.String()
		existing.BillingInterval = &intervalStr
		existing.Status = enums.SubscriptionStatusActive.String()
		existing.CurrentPeriodStart = &paidAt
		existing.CurrentPeriodEnd = &periodEnd
		existing.CanceledAt = nil
		if custCode != nil {
			existing.PaystackCustomerCode = custCode
		}
		if subCode != nil {
			existing.PaystackSubscriptionCode = subCode
			if emailToken != nil {
				existing.PaystackEmailToken = emailToken
			}
		} else if priorSubCode != "" && !attachedForThisCheckout && (planChanged || isNewCheckout || priorWasEnded) {
			existing.PaystackSubscriptionCode = nil
			existing.PaystackEmailToken = nil
		}
		if planCode != nil {
			existing.PaystackPlanCode = planCode
		}
		if authCode != nil {
			existing.PaystackAuthorizationCode = authCode
		}
		if billingEmail != nil {
			existing.BillingEmail = billingEmail
		}
		if !replacedSub {
			return existing, "", "", nil
		}
		return existing, priorSubCode, priorEmailToken, nil
	}

	sub := models.WorkspaceSubscription{
		TeamID:                    team.ID,
		Plan:                      plan.String(),
		BillingInterval:           &intervalStr,
		Status:                    enums.SubscriptionStatusActive.String(),
		PaystackCustomerCode:      custCode,
		PaystackSubscriptionCode:  subCode,
		PaystackEmailToken:        emailToken,
		PaystackPlanCode:          planCode,
		PaystackAuthorizationCode: authCode,
		BillingEmail:              billingEmail,
		CurrentPeriodStart:        &paidAt,
		CurrentPeriodEnd:          &periodEnd,
	}
	if err := model.Create(ctx, &sub); err != nil {
		return models.WorkspaceSubscription{}, "", "", err
	}
	return sub, "", "", nil
}

func findSubscriptionForLifecycleWebhook(ctx context.Context, subCode, custCode string) (models.WorkspaceSubscription, bool, error) {
	if subCode != "" {
		sub, err := model.Query[models.WorkspaceSubscription]().
			WhereEq("paystack_subscription_code", subCode).
			First(ctx)
		if err == nil {
			return sub, true, nil
		}
		if !isNotFound(err) {
			return models.WorkspaceSubscription{}, false, err
		}
		return models.WorkspaceSubscription{}, false, nil
	}
	if custCode != "" {
		candidates, err := model.Query[models.WorkspaceSubscription]().
			WhereEq("paystack_customer_code", custCode).
			OrderByDesc("id").
			Get(ctx)
		if err != nil {
			return models.WorkspaceSubscription{}, false, err
		}
		if len(candidates) == 1 {
			return candidates[0], true, nil
		}
		if len(candidates) > 1 {
			slog.WarnContext(ctx, "Skipping ambiguous Paystack lifecycle webhook without subscription_code.",
				"customer_code", custCode,
				"match_count", len(candidates),
			)
		}
	}
	return models.WorkspaceSubscription{}, false, nil
}

func findSubscriptionForCreateWebhook(ctx context.Context, subCode, custCode, email, planCode string) (models.WorkspaceSubscription, bool, error) {
	if subCode != "" {
		sub, err := model.Query[models.WorkspaceSubscription]().
			WhereEq("paystack_subscription_code", subCode).
			First(ctx)
		if err == nil {
			return sub, true, nil
		}
		if !isNotFound(err) {
			return models.WorkspaceSubscription{}, false, err
		}
	}
	if custCode != "" {
		candidates, err := model.Query[models.WorkspaceSubscription]().
			WhereEq("paystack_customer_code", custCode).
			OrderByDesc("id").
			Get(ctx)
		if err != nil {
			return models.WorkspaceSubscription{}, false, err
		}
		var matches []models.WorkspaceSubscription
		for _, candidate := range candidates {
			if matchesUnlinkedSubscriptionAndPlan(candidate, planCode) {
				matches = append(matches, candidate)
			}
		}
		if len(matches) == 1 {
			return matches[0], true, nil
		}
		if len(matches) > 1 {
			slog.WarnContext(ctx, "Skipping ambiguous Paystack subscription.create webhook by customer_code.",
				"customer_code", custCode,
				"plan_code", planCode,
				"match_count", len(matches),
			)
			return models.WorkspaceSubscription{}, false, nil
		}
	}
	if trimmedEmail := strings.TrimSpace(email); trimmedEmail != "" {
		candidates, err := model.Query[models.WorkspaceSubscription]().
			WhereEq("billing_email", trimmedEmail).
			OrderByDesc("id").
			Get(ctx)
		if err != nil {
			return models.WorkspaceSubscription{}, false, err
		}
		var matches []models.WorkspaceSubscription
		for _, candidate := range candidates {
			if matchesUnlinkedSubscriptionAndPlan(candidate, planCode) {
				matches = append(matches, candidate)
			}
		}
		if len(matches) == 1 {
			return matches[0], true, nil
		}
		if len(matches) > 1 {
			slog.WarnContext(ctx, "Skipping ambiguous Paystack subscription.create webhook by billing_email.",
				"plan_code", planCode,
				"match_count", len(matches),
			)
		}
	}
	return models.WorkspaceSubscription{}, false, nil
}

func matchesUnlinkedSubscriptionAndPlan(sub models.WorkspaceSubscription, planCode string) bool {
	if sub.PaystackSubscriptionCode != nil && strings.TrimSpace(*sub.PaystackSubscriptionCode) != "" {
		return false
	}
	trimmedPlan := strings.TrimSpace(planCode)
	if trimmedPlan == "" || sub.PaystackPlanCode == nil || strings.TrimSpace(*sub.PaystackPlanCode) == "" {
		return true
	}
	return strings.TrimSpace(*sub.PaystackPlanCode) == trimmedPlan
}

func findStaleSubscription(ctx context.Context, teamID int64, paidAt time.Time) (models.WorkspaceSubscription, bool, error) {
	existing, err := model.Query[models.WorkspaceSubscription]().
		LockForUpdate().
		WhereEq("team_id", teamID).
		First(ctx)
	if err != nil {
		if isNotFound(err) {
			return models.WorkspaceSubscription{}, false, nil
		}
		return models.WorkspaceSubscription{}, false, err
	}
	if existing.CurrentPeriodStart != nil && paidAt.Before(existing.CurrentPeriodStart.UTC()) {
		return existing, true, nil
	}
	if existing.CanceledAt != nil && paidAt.Before(existing.CanceledAt.UTC()) {
		return existing, true, nil
	}
	return existing, false, nil
}

func notifyBillingAdmins(ctx context.Context, team models.Team, kind, eventKey string, data map[string]any) error {
	memberships, err := model.Query[models.Membership]().
		WhereEq("team_id", team.ID).
		WhereIn("role", []string{
			enums.TeamRoleOwner.String(),
			enums.TeamRoleAdmin.String(),
		}).
		OrderBy("id").
		Get(ctx)
	if err != nil {
		return err
	}
	if len(memberships) == 0 {
		return nil
	}

	userIDs := make([]int64, 0, len(memberships))
	for _, m := range memberships {
		userIDs = append(userIDs, m.UserID)
	}
	users, err := model.Query[models.User]().WhereIn("id", userIDs).OrderBy("id").Get(ctx)
	if err != nil {
		return err
	}
	for _, recipient := range users {
		if _, err := notifact.QueueWorkspaceNotification(ctx, team, recipient, kind, eventKey, team.ID, data); err != nil {
			return err
		}
	}
	return nil
}

func resolvePlanAndInterval(cfg services.BillingConfig, localTx *models.BillingTransaction, meta map[string]any, planCode string) (enums.WorkspacePlan, enums.BillingInterval) {
	if localTx != nil {
		p := enums.WorkspacePlan(localTx.Plan)
		i := enums.BillingInterval(localTx.BillingInterval)
		if p.Valid() && i.Valid() {
			return p, i
		}
	}

	p := enums.WorkspacePlan(stringField(meta, "plan"))
	i := enums.BillingInterval(stringField(meta, "billing_interval"))
	if p.Valid() && i.Valid() {
		return p, i
	}

	code := strings.TrimSpace(planCode)
	if code != "" {
		switch code {
		case strings.TrimSpace(cfg.PaystackPlanProMonthly):
			return enums.WorkspacePlanPro, enums.BillingIntervalMonthly
		case strings.TrimSpace(cfg.PaystackPlanProAnnual):
			return enums.WorkspacePlanPro, enums.BillingIntervalAnnual
		case strings.TrimSpace(cfg.PaystackPlanInvestorMonthly):
			return enums.WorkspacePlanInvestor, enums.BillingIntervalMonthly
		case strings.TrimSpace(cfg.PaystackPlanInvestorAnnual):
			return enums.WorkspacePlanInvestor, enums.BillingIntervalAnnual
		}
	}

	return "", ""
}

func addBillingInterval(start time.Time, interval enums.BillingInterval) time.Time {
	u := start.UTC()
	if interval == enums.BillingIntervalAnnual {
		return u.AddDate(1, 0, 0)
	}
	return u.AddDate(0, 1, 0)
}

func buildWebhookEventKey(eventType string, data map[string]any, rawBody []byte) string {
	id := anyToString(data["id"])
	ref := stringField(data, "reference")
	subCode := stringField(data, "subscription_code")
	invoiceCode := stringField(data, "invoice_code")

	if id != "" || ref != "" || subCode != "" || invoiceCode != "" {
		return fmt.Sprintf("%s:%s:%s:%s:%s", eventType, id, ref, subCode, invoiceCode)
	}
	sum := sha256.Sum256(rawBody)
	return eventType + ":" + hex.EncodeToString(sum[:])
}

func cloneReminderMap(in *db.JSON[map[string]string]) map[string]string {
	out := make(map[string]string)
	if in == nil {
		return out
	}
	for k, v := range in.V {
		out[k] = v
	}
	return out
}

func metadataInt64(meta map[string]any, key string) (int64, bool) {
	if len(meta) == 0 {
		return 0, false
	}
	raw, ok := meta[key]
	if !ok || raw == nil {
		return 0, false
	}
	switch v := raw.(type) {
	case int64:
		return v, true
	case int:
		return int64(v), true
	case float64:
		return int64(v), true
	case json.Number:
		parsed, err := v.Int64()
		return parsed, err == nil
	case string:
		parsed, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		return parsed, err == nil
	default:
		return 0, false
	}
}

func stringField(m map[string]any, key string) string {
	if len(m) == 0 {
		return ""
	}
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	s, ok := v.(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(s)
}

func mapField(m map[string]any, key string) map[string]any {
	if len(m) == 0 {
		return nil
	}
	v, ok := m[key]
	if !ok || v == nil {
		return nil
	}
	child, ok := v.(map[string]any)
	if !ok {
		return nil
	}
	return child
}

func anyToString(v any) string {
	if v == nil {
		return ""
	}
	switch val := v.(type) {
	case string:
		return strings.TrimSpace(val)
	case float64:
		return strconv.FormatInt(int64(val), 10)
	case int64:
		return strconv.FormatInt(val, 10)
	case int:
		return strconv.Itoa(val)
	case json.Number:
		return strings.TrimSpace(val.String())
	default:
		return ""
	}
}

func anyToInt64(v any) int64 {
	switch val := v.(type) {
	case int64:
		return val
	case int:
		return int64(val)
	case float64:
		return int64(val)
	case json.Number:
		n, _ := val.Int64()
		return n
	case string:
		n, _ := strconv.ParseInt(strings.TrimSpace(val), 10, 64)
		return n
	default:
		return 0
	}
}

func parseWebhookTime(raw string) *time.Time {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02 15:04:05"} {
		if t, err := time.Parse(layout, s); err == nil {
			u := t.UTC()
			return &u
		}
	}
	return nil
}

func nullString(s string) *string {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func isNotFound(err error) bool {
	_, missing := errors.AsType[*db.NotFoundError](err)
	return missing
}
