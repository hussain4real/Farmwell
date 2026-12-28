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
	"app/middleware"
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
	// ErrCancellationCredentialsMissing indicates a Paystack-managed subscription lacks remote disable credentials.
	ErrCancellationCredentialsMissing = errors.New("cannot disable Paystack auto-renewal because subscription cancellation credentials are not synced yet; use Manage payment method or try again shortly")
	// ErrManagedSubscriptionPlanOverride indicates a workspace plan cannot be manually overridden
	// while Paystack recurring billing is active, syncing, or still within a prepaid period.
	ErrManagedSubscriptionPlanOverride = errors.New("cannot change workspace plan while Paystack billing is active or syncing; cancel recurring billing first")
	// ErrPriorSubscriptionSyncPending indicates a replacement checkout cannot proceed while an active
	// Paystack subscription is still awaiting its remote subscription code from Paystack.
	ErrPriorSubscriptionSyncPending = errors.New("your current Paystack subscription is still syncing; please wait a moment and try again before changing plans")
)

// CheckoutResult returns the Paystack hosted checkout redirect details.
type CheckoutResult struct {
	AuthorizationURL string `json:"authorizationUrl"`
	AccessCode       string `json:"accessCode"`
	Reference        string `json:"reference"`
}

// ReconcileResult summarizes daily subscription reconciliation outcomes.
type ReconcileResult struct {
	TrialsChecked          int
	Reminders14dSent       int
	Reminders3dSent        int
	ExpiredTrials          int
	ExpiredSubscriptions   int
	CleanedUpSubscriptions int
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
		if subscriptionAwaitingRemoteCode(existingSub) {
			if reconciled, _, recErr := reconcilePendingSubscriptionCreateForTeam(ctx, team.ID, nil, ""); recErr != nil {
				slog.WarnContext(ctx, "Failed to correlate pending Paystack subscription.create event before checkout initialization.",
					"team_id", team.ID,
					"error", recErr,
				)
			} else if reconciled != nil {
				existingSub = *reconciled
			}
			if subscriptionAwaitingRemoteCode(existingSub) {
				return CheckoutResult{}, ErrPriorSubscriptionSyncPending
			}
		}
		if existingSub.PaystackSubscriptionCode != nil {
			priorSubCode = strings.TrimSpace(*existingSub.PaystackSubscriptionCode)
		}
	} else if !isNotFound(subErr) {
		return CheckoutResult{}, subErr
	}

	txMeta := make(map[string]any, len(meta)+4)
	for k, v := range meta {
		txMeta[k] = v
	}
	txMeta["prior_subscription_code"] = priorSubCode
	txMeta["paystack_plan_code"] = planCode
	txMeta["paystack_customer_email"] = email
	if subErr == nil && existingSub.PaystackCustomerCode != nil && strings.TrimSpace(*existingSub.PaystackCustomerCode) != "" {
		txMeta["paystack_customer_code"] = strings.TrimSpace(*existingSub.PaystackCustomerCode)
	}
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

	if err := validatePaymentAmountAndCurrency(svc.Billing, localTx, plan, interval, verified.Amount, verified.Currency); err != nil {
		return nil, err
	}

	now := date.Now(ctx).UTC()
	paidAt := now
	if verified.PaidAt != nil {
		paidAt = verified.PaidAt.UTC()
	}

	var (
		updatedSub            models.WorkspaceSubscription
		priorSubCode          string
		checkoutCreatedAt     *time.Time
		skipActivation        bool
		deletedCleanupPending bool
	)

	err = db.Transaction(ctx, func(txCtx context.Context) error {
		lockedTx, findErr := model.Query[models.BillingTransaction]().
			LockForUpdate().
			WhereEq("reference", ref).
			First(txCtx)
		var txPtr *models.BillingTransaction
		alreadySucceeded := false
		if findErr == nil {
			if lockedTx.TeamID != team.ID {
				return ErrCrossTeamTransaction
			}
			pendingDeletedCleanup := lockedTx.Metadata != nil && metadataBool(lockedTx.Metadata.V, "deleted_workspace_cleanup_pending")
			if lockedTx.Status == enums.BillingTransactionStatusSucceeded.String() && !pendingDeletedCleanup {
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
			alreadySucceeded = lockedTx.Status == enums.BillingTransactionStatusSucceeded.String()
			txPtr = &lockedTx
			if !lockedTx.CreatedAt.IsZero() {
				createdAt := lockedTx.CreatedAt.UTC()
				checkoutCreatedAt = &createdAt
			}
		} else if !isNotFound(findErr) {
			return findErr
		}

		lockedTeam, teamErr := model.Query[models.Team]().
			LockForUpdate().
			WhereEq("id", team.ID).
			First(txCtx)
		if teamErr != nil {
			if isNotFound(teamErr) {
				skipActivation = true
				return nil
			}
			return teamErr
		}
		if lockedTeam.DeletedAt != nil {
			if verified.Subscription.SubscriptionCode != "" {
				if err := enqueueSupersededSubscriptionCleanupTx(txCtx, team.ID, verified.Subscription.SubscriptionCode, verified.Subscription.EmailToken, now); err != nil {
					return err
				}
				if txPtr != nil && txPtr.Metadata != nil && metadataBool(txPtr.Metadata.V, "deleted_workspace_cleanup_pending") {
					if err := resolveDeletedWorkspaceCleanupTxMetadata(txCtx, txPtr, verified.Subscription.SubscriptionCode); err != nil {
						return err
					}
				}
			} else {
				if err := recordDeletedWorkspacePaymentForCleanupTx(txCtx, team.ID, ref, txPtr, plan, interval, verified, svc.Billing, paidAt, now); err != nil {
					return err
				}
				deletedCleanupPending = true
			}
			skipActivation = true
			return nil
		}

		if alreadySucceeded {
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

		if verified.Subscription.SubscriptionCode != "" {
			superseded, supErr := isSupersededSubscriptionCodeTx(txCtx, verified.Subscription.SubscriptionCode)
			if supErr != nil {
				return supErr
			}
			if superseded {
				slog.WarnContext(txCtx, "Ignoring Paystack checkout completion for superseded subscription.",
					"team_id", team.ID,
					"reference", ref,
					"subscription_code", verified.Subscription.SubscriptionCode,
				)
				currentSub, subErr := model.Query[models.WorkspaceSubscription]().
					WhereEq("team_id", team.ID).
					First(txCtx)
				if subErr == nil {
					updatedSub = currentSub
				} else if !isNotFound(subErr) {
					return subErr
				}
				skipActivation = true
				return nil
			}
		}

		currentSub, stale, subErr := findStaleSubscription(txCtx, team.ID, paidAt)
		if subErr != nil {
			return subErr
		}
		if err := upsertSucceededTransaction(txCtx, team.ID, ref, txPtr, plan, interval, verified, paidAt); err != nil {
			return err
		}
		if stale {
			if isUnappliedRenewalOfCanceledSubscription(currentSub, txPtr, plan, interval, verified, paidAt) {
				extended, extErr := applyCanceledRenewalTx(txCtx, team, currentSub, plan, interval, verified, paidAt, now)
				if extErr != nil {
					return extErr
				}
				skipActivation = true
				updatedSub = extended
				return nil
			}
			if err := enqueueStaleIncomingSubscriptionCleanupTx(txCtx, team.ID, currentSub, verified.Subscription.SubscriptionCode, verified.Subscription.EmailToken, now); err != nil {
				return err
			}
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

		if err := enqueueSupersededSubscriptionCleanupTx(txCtx, team.ID, prevCode, prevToken, now); err != nil {
			return err
		}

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

	if deletedCleanupPending {
		if _, recErr := reconcilePendingDeletedWorkspaceCreates(ctx, &team.ID); recErr != nil {
			slog.WarnContext(ctx, "Failed to correlate pending Paystack subscription.create event for deleted workspace after checkout.",
				"team_id", team.ID,
				"error", recErr,
			)
		}
	}

	if !skipActivation && updatedSub.ID != 0 {
		if subscriptionNeedsPaystackCredentials(updatedSub) {
			if reconciled, _, recErr := reconcilePendingSubscriptionCreateForTeam(ctx, team.ID, checkoutCreatedAt, priorSubCode); recErr != nil {
				slog.WarnContext(ctx, "Failed to correlate pending Paystack subscription.create event after checkout.",
					"team_id", team.ID,
					"error", recErr,
				)
			} else if reconciled != nil {
				updatedSub = *reconciled
			}
		} else if updatedSub.PaystackSubscriptionCode != nil && strings.TrimSpace(*updatedSub.PaystackSubscriptionCode) != "" {
			subCode := strings.TrimSpace(*updatedSub.PaystackSubscriptionCode)
			if reconciled, recErr := consumePreservedSubscriptionCreateForLinkedCode(ctx, team.ID, subCode); recErr != nil {
				slog.WarnContext(ctx, "Failed to consume preserved Paystack subscription.create event after checkout.",
					"team_id", team.ID,
					"subscription_code", subCode,
					"error", recErr,
				)
			} else if reconciled != nil {
				updatedSub = *reconciled
			}
		}
	}

	if _, cleanupErr := RetryPendingSubscriptionCleanupsForTeam(ctx, team.ID); cleanupErr != nil {
		slog.WarnContext(ctx, "Failed to retry pending superseded Paystack subscription cleanups after checkout.",
			"team_id", team.ID,
			"error", cleanupErr,
		)
	}

	return &updatedSub, nil
}

// ProcessPaystackWebhook processes a signature-verified Paystack webhook body idempotently.
// Returns duplicate=true only when the event key was already fully processed.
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

	if _, err := db.Table("billing_webhook_events").InsertOrIgnore(ctx, insertValues); err != nil {
		return false, err
	}

	var (
		duplicate bool
		res       webhookHandleResult
	)
	if err := db.Transaction(ctx, func(txCtx context.Context) error {
		eventRow, err := model.Query[models.BillingWebhookEvent]().
			LockForUpdate().
			WhereEq("event_key", eventKey).
			First(txCtx)
		if err != nil {
			return err
		}
		if eventRow.ProcessedAt != nil {
			duplicate = true
			return nil
		}

		res, err = handleWebhookEventTx(txCtx, eventType, envelope.Data, now)
		if err != nil {
			return err
		}
		if res.markProcessed {
			if err := model.Update(txCtx, &eventRow, db.Values{
				"processed_at": now,
				"updated_at":   now,
			}); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return false, err
	}

	if duplicate {
		return true, nil
	}

	for _, fn := range res.postCommits {
		fn(ctx)
	}

	return false, nil
}

// HasPaystackBillingMetadata reports whether a subscription carries any Paystack linkage metadata.
func HasPaystackBillingMetadata(sub models.WorkspaceSubscription) bool {
	return (sub.PaystackSubscriptionCode != nil && strings.TrimSpace(*sub.PaystackSubscriptionCode) != "") ||
		(sub.PaystackCustomerCode != nil && strings.TrimSpace(*sub.PaystackCustomerCode) != "") ||
		(sub.PaystackPlanCode != nil && strings.TrimSpace(*sub.PaystackPlanCode) != "") ||
		(sub.PaystackAuthorizationCode != nil && strings.TrimSpace(*sub.PaystackAuthorizationCode) != "")
}

// SubscriptionBlocksPlanOverride reports whether a workspace subscription still has active,
// syncing, or uncanceled remote Paystack billing that prevents a manual platform plan override.
func SubscriptionBlocksPlanOverride(sub models.WorkspaceSubscription, now time.Time) bool {
	if !HasPaystackBillingMetadata(sub) {
		return false
	}
	nowUTC := now.UTC()
	switch enums.SubscriptionStatus(sub.Status) {
	case enums.SubscriptionStatusActive, enums.SubscriptionStatusPastDue, enums.SubscriptionStatusTrialing:
		return true
	case enums.SubscriptionStatusExpired:
		return sub.CanceledAt == nil
	case enums.SubscriptionStatusNonRenewing:
		return sub.CanceledAt == nil || (sub.CurrentPeriodEnd != nil && sub.CurrentPeriodEnd.UTC().After(nowUTC))
	case enums.SubscriptionStatusCanceled:
		return false
	default:
		return true
	}
}

func subscriptionAwaitingRemoteCode(sub models.WorkspaceSubscription) bool {
	if !HasPaystackBillingMetadata(sub) {
		return false
	}
	if sub.PaystackSubscriptionCode != nil && strings.TrimSpace(*sub.PaystackSubscriptionCode) != "" {
		return false
	}
	switch enums.SubscriptionStatus(sub.Status) {
	case enums.SubscriptionStatusActive, enums.SubscriptionStatusPastDue:
		return true
	case enums.SubscriptionStatusExpired:
		return sub.CanceledAt == nil
	default:
		return false
	}
}

func isLocallyExpiredRemoteSubscription(sub models.WorkspaceSubscription) bool {
	return enums.SubscriptionStatus(sub.Status) == enums.SubscriptionStatusExpired &&
		sub.CanceledAt == nil &&
		HasPaystackBillingMetadata(sub)
}

func isCancelableSubscription(sub models.WorkspaceSubscription) bool {
	switch enums.SubscriptionStatus(sub.Status) {
	case enums.SubscriptionStatusActive,
		enums.SubscriptionStatusPastDue,
		enums.SubscriptionStatusTrialing:
		return true
	case enums.SubscriptionStatusExpired:
		return isLocallyExpiredRemoteSubscription(sub)
	default:
		return false
	}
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
	if !isCancelableSubscription(sub) {
		return nil, ErrNoActiveSubscription
	}

	if HasPaystackBillingMetadata(sub) && subscriptionNeedsPaystackCredentials(sub) {
		if reconciled, _, recErr := reconcilePendingSubscriptionCreateForTeam(ctx, team.ID, nil, ""); recErr != nil {
			slog.WarnContext(ctx, "Failed to correlate pending Paystack subscription.create event before cancellation.",
				"team_id", team.ID,
				"error", recErr,
			)
		} else if reconciled != nil {
			sub = *reconciled
			status = enums.SubscriptionStatus(sub.Status)
			if !isCancelableSubscription(sub) {
				return nil, ErrNoActiveSubscription
			}
		}
	}

	var priorSubCode, priorEmailToken string
	if sub.PaystackSubscriptionCode != nil {
		priorSubCode = strings.TrimSpace(*sub.PaystackSubscriptionCode)
	}
	if sub.PaystackEmailToken != nil {
		priorEmailToken = strings.TrimSpace(*sub.PaystackEmailToken)
	}
	hasPaystackBilling := HasPaystackBillingMetadata(sub)
	requiresRemoteDisable := priorSubCode != "" ||
		((status == enums.SubscriptionStatusActive ||
			status == enums.SubscriptionStatusPastDue ||
			status == enums.SubscriptionStatusExpired) && hasPaystackBilling)

	svc := services.From(ctx)
	if requiresRemoteDisable {
		if svc == nil || svc.Paystack == nil || !svc.Paystack.Enabled() {
			return nil, ErrBillingUnavailable
		}
		if priorSubCode == "" || priorEmailToken == "" {
			return nil, ErrCancellationCredentialsMissing
		}
		if err := svc.Paystack.DisableSubscription(ctx, priorSubCode, priorEmailToken); err != nil {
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
		if !isCancelableSubscription(locked) {
			return ErrNoActiveSubscription
		}
		if !requiresRemoteDisable && locked.PaystackSubscriptionCode != nil && strings.TrimSpace(*locked.PaystackSubscriptionCode) != "" {
			return ErrCancellationCredentialsMissing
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

	if _, err := ReconcilePendingSubscriptionCreates(ctx); err != nil {
		return result, err
	}
	cleaned, err := RetryPendingSubscriptionCleanups(ctx)
	if err != nil {
		return result, err
	}
	result.CleanedUpSubscriptions = cleaned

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
			if notifyExpire {
				eventKey := fmt.Sprintf("billing.trial_expired:%d:%d", team.ID, expiredEnds.Unix())
				if err := notifyBillingAdmins(txCtx, *team, "billing.trial_expired", eventKey, map[string]any{
					"message": "Your free trial has ended. Your workspace is now on Starter (Free) with all farm records preserved.",
				}); err != nil {
					return err
				}
			}
			didExpire = true
			return nil
		}); err != nil {
			return err
		}
		if didExpire {
			result.ExpiredTrials++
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
		eventKey := fmt.Sprintf("billing.trial_reminder:%d:%s:%d", team.ID, milestone, endsAt.Unix())
		if err := notifyBillingAdmins(txCtx, *team, "billing.trial_reminder", eventKey, map[string]any{
			"milestone": milestone,
			"message":   message,
		}); err != nil {
			return err
		}
		shouldNotify = true
		return nil
	}); err != nil {
		return err
	}
	if !shouldNotify {
		return nil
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

type webhookHandleResult struct {
	markProcessed bool
	postCommits   []func(context.Context)
}

func handleWebhookEventTx(txCtx context.Context, eventType string, data map[string]any, now time.Time) (webhookHandleResult, error) {
	switch eventType {
	case "charge.success":
		return handleChargeSuccessWebhookTx(txCtx, data, now)
	case "subscription.create":
		return handleSubscriptionCreateWebhookTx(txCtx, data, now)
	case "subscription.not_renew":
		return handleSubscriptionNotRenewWebhookTx(txCtx, data, now)
	case "subscription.disable":
		return handleSubscriptionDisableWebhookTx(txCtx, data, now)
	case "invoice.payment_failed":
		return handleInvoicePaymentFailedWebhookTx(txCtx, data, now)
	default:
		return webhookHandleResult{markProcessed: true}, nil
	}
}

func handleChargeSuccessWebhookTx(txCtx context.Context, data map[string]any, now time.Time) (webhookHandleResult, error) {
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
		found, err := model.Query[models.BillingTransaction]().
			LockForUpdate().
			WhereEq("reference", ref).
			First(txCtx)
		if err == nil {
			localTx = &found
		} else if !isNotFound(err) {
			return webhookHandleResult{}, err
		}
	}

	svc := services.From(txCtx)
	var billingCfg services.BillingConfig
	if svc != nil {
		billingCfg = svc.Billing
	}
	plan, interval := resolvePlanAndInterval(billingCfg, localTx, meta, planCode)
	if !plan.Valid() || plan == enums.WorkspacePlanStarter || !interval.Valid() {
		return webhookHandleResult{markProcessed: true}, nil
	}

	var (
		team          models.Team
		hasTeam       bool
		identified    bool
		deletedTeamID int64
	)
	if localTx != nil {
		identified = true
		found, err := model.Query[models.Team]().LockForUpdate().WhereEq("id", localTx.TeamID).First(txCtx)
		if err == nil {
			if found.DeletedAt == nil {
				team = found
				hasTeam = true
			} else {
				deletedTeamID = found.ID
			}
		} else if !isNotFound(err) {
			return webhookHandleResult{}, err
		}
	}
	if !hasTeam && !identified {
		if teamID, ok := metadataInt64(meta, "team_id"); ok {
			identified = true
			found, err := model.Query[models.Team]().LockForUpdate().WhereEq("id", teamID).First(txCtx)
			if err == nil {
				if found.DeletedAt == nil {
					team = found
					hasTeam = true
				} else {
					deletedTeamID = found.ID
				}
			} else if !isNotFound(err) {
				return webhookHandleResult{}, err
			}
		}
	}
	subCode := stringField(subObj, "subscription_code")
	if !hasTeam && !identified && subCode != "" {
		existing, err := model.Query[models.WorkspaceSubscription]().WhereEq("paystack_subscription_code", subCode).First(txCtx)
		if err == nil {
			identified = true
			found, teamErr := model.Query[models.Team]().LockForUpdate().WhereEq("id", existing.TeamID).First(txCtx)
			if teamErr == nil {
				if found.DeletedAt == nil {
					team = found
					hasTeam = true
				} else {
					deletedTeamID = found.ID
				}
			} else if !isNotFound(teamErr) {
				return webhookHandleResult{}, teamErr
			}
		} else if !isNotFound(err) {
			return webhookHandleResult{}, err
		}
	}
	if !hasTeam && !identified {
		if custCode := stringField(customer, "customer_code"); custCode != "" {
			candidates, err := model.Query[models.WorkspaceSubscription]().
				WhereEq("paystack_customer_code", custCode).
				OrderByDesc("id").
				Get(txCtx)
			if err != nil {
				return webhookHandleResult{}, err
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
				found, err := model.Query[models.Team]().WhereNull("deleted_at").WhereEq("id", candidate.TeamID).First(txCtx)
				if err == nil {
					matched = append(matched, subTeamPair{sub: candidate, team: found})
				} else if !isNotFound(err) {
					return webhookHandleResult{}, err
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
				locked, lockErr := model.Query[models.Team]().LockForUpdate().WhereEq("id", matched[0].team.ID).First(txCtx)
				if lockErr == nil {
					if locked.DeletedAt == nil {
						team = locked
						hasTeam = true
					} else {
						deletedTeamID = locked.ID
					}
				} else if !isNotFound(lockErr) {
					return webhookHandleResult{}, lockErr
				}
			} else if len(matched) > 1 {
				slog.WarnContext(txCtx, "Skipping ambiguous Paystack charge.success webhook without unique team identifier.",
					"reference", ref,
					"customer_code", custCode,
					"plan_code", planCode,
					"match_count", len(matched),
				)
				return webhookHandleResult{markProcessed: true}, nil
			}
		}
	}
	paidAt := now
	if raw := stringField(data, "paid_at"); raw != "" {
		if parsed := parseWebhookTime(raw); parsed != nil {
			paidAt = *parsed
		}
	}

	nextPayment := parseWebhookTime(firstNonEmpty(
		stringField(subObj, "next_payment_date"),
		stringField(data, "next_payment_date"),
	))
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
			NextPaymentDate:  nextPayment,
		},
		Metadata: meta,
	}

	if !hasTeam {
		if deletedTeamID > 0 {
			var postCommits []func(context.Context)
			capturedTeamID := deletedTeamID
			if subCode != "" {
				if err := enqueueSupersededSubscriptionCleanupTx(txCtx, deletedTeamID, subCode, stringField(subObj, "email_token"), now); err != nil {
					return webhookHandleResult{}, err
				}
				if localTx != nil && localTx.Metadata != nil && metadataBool(localTx.Metadata.V, "deleted_workspace_cleanup_pending") {
					if err := resolveDeletedWorkspaceCleanupTxMetadata(txCtx, localTx, subCode); err != nil {
						return webhookHandleResult{}, err
					}
				}
			} else {
				if err := recordDeletedWorkspacePaymentForCleanupTx(txCtx, deletedTeamID, ref, localTx, plan, interval, verified, billingCfg, paidAt, now); err != nil {
					return webhookHandleResult{}, err
				}
				postCommits = append(postCommits, func(postCtx context.Context) {
					if _, recErr := reconcilePendingDeletedWorkspaceCreates(postCtx, &capturedTeamID); recErr != nil {
						slog.WarnContext(postCtx, "Failed to correlate pending Paystack subscription.create event for deleted workspace after charge.success.",
							"team_id", capturedTeamID,
							"error", recErr,
						)
					}
				})
			}
			postCommits = append(postCommits, func(postCtx context.Context) {
				if _, cleanupErr := RetryPendingSubscriptionCleanupsForTeam(postCtx, capturedTeamID); cleanupErr != nil {
					slog.WarnContext(postCtx, "Failed to retry Paystack subscription cleanup for deleted workspace after charge.success.",
						"team_id", capturedTeamID,
						"error", cleanupErr,
					)
				}
			})
			return webhookHandleResult{
				markProcessed: true,
				postCommits:   postCommits,
			}, nil
		}
		return webhookHandleResult{markProcessed: true}, nil
	}

	if localTx != nil && localTx.TeamID != team.ID {
		return webhookHandleResult{}, ErrCrossTeamTransaction
	}

	var (
		priorSubCode      string
		checkoutCreatedAt *time.Time
		skipActivation    bool
		updatedSub        models.WorkspaceSubscription
	)
	if localTx != nil && !localTx.CreatedAt.IsZero() {
		createdAt := localTx.CreatedAt.UTC()
		checkoutCreatedAt = &createdAt
	}

	teamID := team.ID
	buildPostCommits := func() []func(context.Context) {
		var fns []func(context.Context)
		if !skipActivation && updatedSub.ID != 0 {
			if subscriptionNeedsPaystackCredentials(updatedSub) {
				capturedCreatedAt := checkoutCreatedAt
				capturedPrior := priorSubCode
				fns = append(fns, func(postCtx context.Context) {
					if _, _, recErr := reconcilePendingSubscriptionCreateForTeam(postCtx, teamID, capturedCreatedAt, capturedPrior); recErr != nil {
						slog.WarnContext(postCtx, "Failed to correlate pending Paystack subscription.create event after charge.success.",
							"team_id", teamID,
							"error", recErr,
						)
					}
				})
			} else if updatedSub.PaystackSubscriptionCode != nil && strings.TrimSpace(*updatedSub.PaystackSubscriptionCode) != "" {
				capturedSubCode := strings.TrimSpace(*updatedSub.PaystackSubscriptionCode)
				fns = append(fns, func(postCtx context.Context) {
					if _, recErr := consumePreservedSubscriptionCreateForLinkedCode(postCtx, teamID, capturedSubCode); recErr != nil {
						slog.WarnContext(postCtx, "Failed to consume preserved Paystack subscription.create event after charge.success.",
							"team_id", teamID,
							"subscription_code", capturedSubCode,
							"error", recErr,
						)
					}
				})
			}
		}
		fns = append(fns, func(postCtx context.Context) {
			if _, cleanupErr := RetryPendingSubscriptionCleanupsForTeam(postCtx, teamID); cleanupErr != nil {
				slog.WarnContext(postCtx, "Failed to retry pending superseded Paystack subscription cleanups after charge.success.",
					"team_id", teamID,
					"error", cleanupErr,
				)
			}
		})
		return fns
	}

	if localTx != nil && localTx.Status == enums.BillingTransactionStatusSucceeded.String() {
		skipActivation = true
		return webhookHandleResult{markProcessed: true, postCommits: buildPostCommits()}, nil
	}

	if verified.Subscription.SubscriptionCode != "" {
		superseded, supErr := isSupersededSubscriptionCodeTx(txCtx, verified.Subscription.SubscriptionCode)
		if supErr != nil {
			return webhookHandleResult{}, supErr
		}
		if superseded {
			slog.WarnContext(txCtx, "Ignoring Paystack charge.success webhook for superseded subscription.",
				"team_id", team.ID,
				"reference", ref,
				"subscription_code", verified.Subscription.SubscriptionCode,
			)
			skipActivation = true
			return webhookHandleResult{markProcessed: true, postCommits: buildPostCommits()}, nil
		}
	}

	if err := validatePaymentAmountAndCurrency(billingCfg, localTx, plan, interval, verified.Amount, stringField(data, "currency")); err != nil {
		slog.WarnContext(txCtx, "Ignoring Paystack charge.success webhook with invalid payment amount or currency.",
			"team_id", team.ID,
			"reference", ref,
			"amount", verified.Amount,
			"currency", stringField(data, "currency"),
			"error", err,
		)
		return webhookHandleResult{markProcessed: true}, nil
	}

	currentSub, stale, subErr := findStaleSubscription(txCtx, team.ID, paidAt)
	if subErr != nil {
		return webhookHandleResult{}, subErr
	}
	if ref != "" {
		if err := upsertSucceededTransaction(txCtx, team.ID, ref, localTx, plan, interval, verified, paidAt); err != nil {
			return webhookHandleResult{}, err
		}
	}
	if stale {
		if isUnappliedRenewalOfCanceledSubscription(currentSub, localTx, plan, interval, verified, paidAt) {
			extended, extErr := applyCanceledRenewalTx(txCtx, &team, currentSub, plan, interval, verified, paidAt, now)
			if extErr != nil {
				return webhookHandleResult{}, extErr
			}
			skipActivation = true
			updatedSub = extended
			return webhookHandleResult{markProcessed: true, postCommits: buildPostCommits()}, nil
		}
		if err := enqueueStaleIncomingSubscriptionCleanupTx(txCtx, team.ID, currentSub, verified.Subscription.SubscriptionCode, verified.Subscription.EmailToken, now); err != nil {
			return webhookHandleResult{}, err
		}
		skipActivation = true
		updatedSub = currentSub
		return webhookHandleResult{markProcessed: true, postCommits: buildPostCommits()}, nil
	}

	sub, prevCode, prevToken, err := activateSubscription(txCtx, &team, plan, interval, verified, paidAt, localTx)
	if err != nil {
		return webhookHandleResult{}, err
	}
	updatedSub = sub
	priorSubCode = prevCode

	if err := enqueueSupersededSubscriptionCleanupTx(txCtx, team.ID, prevCode, prevToken, now); err != nil {
		return webhookHandleResult{}, err
	}
	if err := teams.SetWorkspacePlan(txCtx, &team, plan, nil); err != nil {
		return webhookHandleResult{}, err
	}

	return webhookHandleResult{markProcessed: true, postCommits: buildPostCommits()}, nil
}

func validatePaymentAmountAndCurrency(
	cfg services.BillingConfig,
	localTx *models.BillingTransaction,
	plan enums.WorkspacePlan,
	interval enums.BillingInterval,
	amount int64,
	currency string,
) error {
	expectedAmount, err := cfg.PlanAmountMinor(plan, interval)
	if err != nil {
		return ErrInvalidPlanSelection
	}
	if localTx != nil && localTx.AmountMinor > 0 {
		expectedAmount = localTx.AmountMinor
	}
	expectedCurrency := "NGN"
	if localTx != nil && strings.TrimSpace(localTx.Currency) != "" {
		expectedCurrency = strings.TrimSpace(localTx.Currency)
	}
	trimmedCurrency := strings.TrimSpace(currency)
	if amount < expectedAmount || (trimmedCurrency != "" && !strings.EqualFold(trimmedCurrency, expectedCurrency)) {
		return ErrPaymentNotCompleted
	}
	return nil
}

func enqueueStaleIncomingSubscriptionCleanupTx(
	txCtx context.Context,
	teamID int64,
	currentSub models.WorkspaceSubscription,
	incomingSubCode, incomingEmailToken string,
	now time.Time,
) error {
	code := strings.TrimSpace(incomingSubCode)
	if code == "" {
		return nil
	}
	if currentSub.PaystackSubscriptionCode != nil && strings.TrimSpace(*currentSub.PaystackSubscriptionCode) == code {
		return nil
	}
	return enqueueSupersededSubscriptionCleanupTx(txCtx, teamID, code, incomingEmailToken, now)
}

func enqueueSupersededSubscriptionCleanupTx(txCtx context.Context, teamID int64, priorSubCode, priorEmailToken string, now time.Time) error {
	priorCode := strings.TrimSpace(priorSubCode)
	priorToken := strings.TrimSpace(priorEmailToken)
	if priorCode == "" {
		return nil
	}
	if _, err := db.Table("billing_subscription_cleanups").InsertOrIgnore(txCtx, db.Values{
		"team_id":                    teamID,
		"paystack_subscription_code": priorCode,
		"paystack_email_token":       priorToken,
		"attempts":                   0,
		"created_at":                 now,
		"updated_at":                 now,
	}); err != nil {
		return err
	}
	if priorToken != "" {
		if _, err := db.Table("billing_subscription_cleanups").
			Where("paystack_subscription_code", "=", priorCode).
			Where("paystack_email_token", "=", "").
			WhereNull("completed_at").
			Update(txCtx, db.Values{
				"paystack_email_token": priorToken,
				"updated_at":           now,
			}); err != nil {
			return err
		}
	}
	return nil
}

func hydrateSupersededCleanupTokenTx(txCtx context.Context, subCode, emailToken string, now time.Time) (bool, int64, error) {
	code := strings.TrimSpace(subCode)
	if code == "" {
		return false, 0, nil
	}
	cleanup, err := model.Query[models.BillingSubscriptionCleanup]().
		LockForUpdate().
		WhereEq("paystack_subscription_code", code).
		First(txCtx)
	if err != nil {
		if isNotFound(err) {
			return false, 0, nil
		}
		return false, 0, err
	}
	if cleanup.CompletedAt != nil {
		return true, 0, nil
	}
	trimmedToken := strings.TrimSpace(emailToken)
	if strings.TrimSpace(cleanup.PaystackEmailToken) == "" && trimmedToken != "" {
		if err := model.Update(txCtx, &cleanup, db.Values{
			"paystack_email_token": trimmedToken,
			"updated_at":           now,
		}); err != nil {
			return false, 0, err
		}
	}
	return true, cleanup.TeamID, nil
}

func recoverCleanupEmailTokenFromWebhooks(ctx context.Context, cleanupID int64, subCode string) (string, bool, error) {
	code := strings.TrimSpace(subCode)
	if code == "" {
		return "", false, nil
	}
	now := date.Now(ctx).UTC()
	var (
		resolvedToken    string
		alreadyCompleted bool
	)
	err := db.Transaction(ctx, func(txCtx context.Context) error {
		// Strict lock order: billing_webhook_events before billing_subscription_cleanups.
		events, err := model.Query[models.BillingWebhookEvent]().
			LockForUpdate().
			WhereEq("event_type", "subscription.create").
			OrderByDesc("id").
			Get(txCtx)
		if err != nil {
			return err
		}

		var (
			foundToken   string
			matchedEvent *models.BillingWebhookEvent
		)
		for i := range events {
			data := mapField(events[i].Payload.V, "data")
			if stringField(data, "subscription_code") != code {
				continue
			}
			if tok := stringField(data, "email_token"); tok != "" {
				foundToken = tok
				matchedEvent = &events[i]
				break
			}
		}

		locked, lockErr := model.Query[models.BillingSubscriptionCleanup]().
			LockForUpdate().
			WhereEq("id", cleanupID).
			First(txCtx)
		if lockErr != nil {
			if isNotFound(lockErr) {
				alreadyCompleted = true
				return nil
			}
			return lockErr
		}
		if locked.CompletedAt != nil {
			alreadyCompleted = true
			return nil
		}
		if existingTok := strings.TrimSpace(locked.PaystackEmailToken); existingTok != "" {
			resolvedToken = existingTok
			return nil
		}
		if foundToken == "" {
			return nil
		}

		if err := model.Update(txCtx, &locked, db.Values{
			"paystack_email_token": foundToken,
			"updated_at":           now,
		}); err != nil {
			return err
		}
		if matchedEvent != nil && matchedEvent.ProcessedAt == nil {
			if err := model.Update(txCtx, matchedEvent, db.Values{
				"processed_at": now,
				"updated_at":   now,
			}); err != nil {
				return err
			}
		}
		resolvedToken = foundToken
		return nil
	})
	return resolvedToken, alreadyCompleted, err
}

func isPaystackSubscriptionAlreadyDisabled(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "cancelled", "canceled", "non-renewing", "completed":
		return true
	default:
		return false
	}
}

func isSupersededSubscriptionCodeTx(ctx context.Context, subCode string) (bool, error) {
	code := strings.TrimSpace(subCode)
	if code == "" {
		return false, nil
	}
	count, err := db.Table("billing_subscription_cleanups").
		Where("paystack_subscription_code", "=", code).
		Count(ctx)
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

// RetryPendingSubscriptionCleanups retries disabling all superseded Paystack subscriptions pending cleanup.
func RetryPendingSubscriptionCleanups(ctx context.Context) (int, error) {
	return retryPendingSubscriptionCleanups(ctx, nil)
}

// RetryPendingSubscriptionCleanupsForTeam retries disabling superseded Paystack subscriptions for a single workspace.
func RetryPendingSubscriptionCleanupsForTeam(ctx context.Context, teamID int64) (int, error) {
	return retryPendingSubscriptionCleanups(ctx, &teamID)
}

func retryPendingSubscriptionCleanups(ctx context.Context, teamIDFilter *int64) (int, error) {
	svc := services.From(ctx)
	if svc == nil || svc.Paystack == nil || !svc.Paystack.Enabled() {
		return 0, nil
	}

	q := model.Query[models.BillingSubscriptionCleanup]().WhereNull("completed_at")
	if teamIDFilter != nil {
		q = q.WhereEq("team_id", *teamIDFilter)
	}
	rows, err := q.OrderBy("id").Get(ctx)
	if err != nil {
		return 0, err
	}

	completedCount := 0
	for _, row := range rows {
		// Safety guard: never disable a subscription code currently linked on the same or any active workspace.
		linkedSubs, subErr := model.Query[models.WorkspaceSubscription]().
			WhereEq("paystack_subscription_code", strings.TrimSpace(row.PaystackSubscriptionCode)).
			OrderBy("id").
			Get(ctx)
		if subErr != nil {
			return completedCount, subErr
		}
		skipCleanup := false
		for _, linked := range linkedSubs {
			if linked.TeamID == row.TeamID {
				skipCleanup = true
				break
			}
			active, activeErr := isActiveTeamID(ctx, linked.TeamID)
			if activeErr != nil {
				return completedCount, activeErr
			}
			if active {
				skipCleanup = true
				break
			}
		}
		if skipCleanup {
			continue
		}

		emailToken := strings.TrimSpace(row.PaystackEmailToken)
		alreadyDisabledRemotely := false
		var tokenRecoveryErr error
		if emailToken == "" {
			recovered, alreadyCompleted, recErr := recoverCleanupEmailTokenFromWebhooks(ctx, row.ID, row.PaystackSubscriptionCode)
			if recErr != nil {
				return completedCount, recErr
			}
			if alreadyCompleted {
				continue
			}
			emailToken = recovered
			if emailToken == "" {
				details, fetchErr := svc.Paystack.FetchSubscription(ctx, row.PaystackSubscriptionCode)
				if fetchErr != nil {
					tokenRecoveryErr = fetchErr
				} else if isPaystackSubscriptionAlreadyDisabled(details.Status) {
					alreadyDisabledRemotely = true
				} else if tok := strings.TrimSpace(details.EmailToken); tok != "" {
					emailToken = tok
				} else {
					tokenRecoveryErr = errors.New("paystack: subscription missing email_token for disable")
				}
			}
		}

		var disableErr error
		switch {
		case alreadyDisabledRemotely:
			disableErr = nil
		case tokenRecoveryErr != nil:
			disableErr = tokenRecoveryErr
		case emailToken == "":
			disableErr = errors.New("paystack: subscription missing email_token for disable")
		default:
			disableErr = svc.Paystack.DisableSubscription(ctx, row.PaystackSubscriptionCode, emailToken)
		}

		if disableErr != nil && tokenRecoveryErr == nil && !alreadyDisabledRemotely {
			if details, fetchErr := svc.Paystack.FetchSubscription(ctx, row.PaystackSubscriptionCode); fetchErr == nil &&
				isPaystackSubscriptionAlreadyDisabled(details.Status) {
				disableErr = nil
			}
		}

		now := date.Now(ctx).UTC()
		var markedComplete bool
		if err := db.Transaction(ctx, func(txCtx context.Context) error {
			locked, lockErr := model.Query[models.BillingSubscriptionCleanup]().
				LockForUpdate().
				WhereEq("id", row.ID).
				First(txCtx)
			if lockErr != nil {
				if isNotFound(lockErr) {
					return nil
				}
				return lockErr
			}
			if locked.CompletedAt != nil {
				return nil
			}
			updates := db.Values{
				"attempts":          locked.Attempts + 1,
				"last_attempted_at": now,
				"updated_at":        now,
			}
			if emailToken != "" && strings.TrimSpace(locked.PaystackEmailToken) == "" {
				updates["paystack_email_token"] = emailToken
			}
			if disableErr == nil {
				updates["completed_at"] = now
				updates["last_error"] = nil
				markedComplete = true
			} else {
				errMsg := disableErr.Error()
				if len(errMsg) > 1000 {
					errMsg = errMsg[:1000]
				}
				updates["last_error"] = errMsg
				slog.WarnContext(txCtx, "Failed to disable superseded Paystack subscription; will retry.",
					"team_id", locked.TeamID,
					"prior_subscription_code", locked.PaystackSubscriptionCode,
					"attempts", locked.Attempts+1,
					"error", disableErr,
				)
				if locked.Attempts+1 < 12 {
					middleware.SignalNotificationDueAt(txCtx, now.Truncate(15*time.Minute).Add(15*time.Minute))
				}
			}
			return model.Update(txCtx, &locked, updates)
		}); err != nil {
			return completedCount, err
		}
		if markedComplete {
			completedCount++
		}
	}

	return completedCount, nil
}

func subscriptionNeedsPaystackCredentials(sub models.WorkspaceSubscription) bool {
	return sub.PaystackSubscriptionCode == nil || strings.TrimSpace(*sub.PaystackSubscriptionCode) == "" ||
		sub.PaystackEmailToken == nil || strings.TrimSpace(*sub.PaystackEmailToken) == ""
}

// ReconcilePendingSubscriptionCreates correlates preserved subscription.create webhook events
// with active, past_due, or uncanceled locally expired workspace subscriptions that are still
// awaiting a Paystack subscription code or email token.
func ReconcilePendingSubscriptionCreates(ctx context.Context) (int, error) {
	subs, err := model.Query[models.WorkspaceSubscription]().
		WhereIn("status", []string{
			enums.SubscriptionStatusActive.String(),
			enums.SubscriptionStatusPastDue.String(),
			enums.SubscriptionStatusExpired.String(),
		}).
		OrderBy("id").
		Get(ctx)
	if err != nil {
		return 0, err
	}

	linked := 0
	for _, sub := range subs {
		if enums.SubscriptionStatus(sub.Status) == enums.SubscriptionStatusExpired && !isLocallyExpiredRemoteSubscription(sub) {
			continue
		}
		if !subscriptionNeedsPaystackCredentials(sub) {
			continue
		}
		activeTeam, teamErr := model.Query[models.Team]().
			WhereNull("deleted_at").
			WhereEq("id", sub.TeamID).
			Exists(ctx)
		if teamErr != nil {
			return linked, teamErr
		}
		if !activeTeam {
			continue
		}
		_, updated, recErr := reconcilePendingSubscriptionCreateForTeam(ctx, sub.TeamID, nil, "")
		if recErr != nil {
			return linked, recErr
		}
		if updated {
			linked++
		}
	}
	deletedLinked, delErr := reconcilePendingDeletedWorkspaceCreates(ctx, nil)
	if delErr != nil {
		return linked, delErr
	}
	linked += deletedLinked
	return linked, nil
}

// ReconcilePendingSubscriptionCreateForTeam correlates any preserved subscription.create webhook
// event waiting for the given workspace.
func ReconcilePendingSubscriptionCreateForTeam(ctx context.Context, teamID int64) (bool, error) {
	_, updated, err := reconcilePendingSubscriptionCreateForTeam(ctx, teamID, nil, "")
	return updated, err
}

func reconcilePendingSubscriptionCreateForTeam(ctx context.Context, teamID int64, checkoutCreatedAt *time.Time, priorSubCode string) (*models.WorkspaceSubscription, bool, error) {
	now := date.Now(ctx).UTC()
	var (
		result  *models.WorkspaceSubscription
		updated bool
	)

	err := db.Transaction(ctx, func(txCtx context.Context) error {
		// Strict lock order: billing_webhook_events before workspace_subscriptions.
		pendingEvents, err := model.Query[models.BillingWebhookEvent]().
			LockForUpdate().
			WhereEq("event_type", "subscription.create").
			WhereNull("processed_at").
			OrderBy("id").
			Get(txCtx)
		if err != nil {
			return err
		}

		lockedSub, err := model.Query[models.WorkspaceSubscription]().
			LockForUpdate().
			WhereEq("team_id", teamID).
			First(txCtx)
		if err != nil {
			if isNotFound(err) {
				return nil
			}
			return err
		}
		result = &lockedSub
		if !subscriptionNeedsPaystackCredentials(lockedSub) {
			return nil
		}
		if len(pendingEvents) == 0 {
			return nil
		}

		existingSubCode := ""
		if lockedSub.PaystackSubscriptionCode != nil {
			existingSubCode = strings.TrimSpace(*lockedSub.PaystackSubscriptionCode)
		}

		type pendingMatch struct {
			event          models.BillingWebhookEvent
			subCode        string
			emailToken     string
			custCode       string
			planCode       string
			nextPayment    *time.Time
			eventCreatedAt *time.Time
		}
		var matches []pendingMatch
		priorTrimmed := strings.TrimSpace(priorSubCode)
		cutoff := now.Add(-24 * time.Hour)
		if lockedSub.CurrentPeriodStart != nil && !lockedSub.CurrentPeriodStart.IsZero() {
			periodCutoff := lockedSub.CurrentPeriodStart.UTC().Add(-24 * time.Hour)
			if periodCutoff.Before(cutoff) {
				cutoff = periodCutoff
			}
		}
		var checkoutCutoff *time.Time
		if checkoutCreatedAt != nil && !checkoutCreatedAt.IsZero() {
			t := checkoutCreatedAt.UTC().Add(-5 * time.Second)
			checkoutCutoff = &t
		}

		for _, ev := range pendingEvents {
			data := mapField(ev.Payload.V, "data")
			subCode := stringField(data, "subscription_code")
			if subCode == "" {
				continue
			}
			emailToken := stringField(data, "email_token")
			superseded, _, supErr := hydrateSupersededCleanupTokenTx(txCtx, subCode, emailToken, now)
			if supErr != nil {
				return supErr
			}
			if superseded {
				evCopy := ev
				if err := model.Update(txCtx, &evCopy, db.Values{
					"processed_at": now,
					"updated_at":   now,
				}); err != nil {
					return err
				}
				continue
			}

			exactCodeMatch := existingSubCode != "" && subCode == existingSubCode
			if existingSubCode != "" && !exactCodeMatch {
				continue
			}
			if !exactCodeMatch {
				if ev.CreatedAt.UTC().Before(cutoff) {
					continue
				}
				if checkoutCutoff != nil && ev.CreatedAt.UTC().Before(*checkoutCutoff) {
					continue
				}
				if priorTrimmed != "" && subCode == priorTrimmed {
					continue
				}
			}

			customer := mapField(data, "customer")
			custCode := stringField(customer, "customer_code")
			custEmail := stringField(customer, "email")
			planObj := mapField(data, "plan")
			planCode := firstNonEmpty(stringField(planObj, "plan_code"), stringField(data, "plan"))
			nextPayment := parseWebhookTime(stringField(data, "next_payment_date"))
			eventCreatedAt := firstWebhookTime(data, "createdAt", "created_at")

			if exactCodeMatch {
				if emailToken == "" {
					continue
				}
				if lockedSub.PaystackPlanCode != nil && strings.TrimSpace(*lockedSub.PaystackPlanCode) != "" &&
					planCode != "" && strings.TrimSpace(*lockedSub.PaystackPlanCode) != planCode {
					continue
				}
			}

			matchedSub, found, findErr := findSubscriptionForCreateWebhook(txCtx, subCode, custCode, custEmail, planCode)
			if findErr != nil {
				return findErr
			}
			if found && matchedSub.ID == lockedSub.ID {
				matches = append(matches, pendingMatch{
					event:          ev,
					subCode:        subCode,
					emailToken:     emailToken,
					custCode:       custCode,
					planCode:       planCode,
					nextPayment:    nextPayment,
					eventCreatedAt: eventCreatedAt,
				})
			}
		}

		if len(matches) > 1 {
			slog.WarnContext(txCtx, "Skipping ambiguous pending Paystack subscription.create correlation.",
				"team_id", teamID,
				"match_count", len(matches),
			)
			return nil
		}
		if len(matches) == 0 {
			return nil
		}

		m := matches[0]
		updates := db.Values{}
		if existingSubCode == "" {
			updates["paystack_subscription_code"] = m.subCode
		}
		if m.emailToken != "" {
			updates["paystack_email_token"] = m.emailToken
		}
		if m.custCode != "" {
			updates["paystack_customer_code"] = m.custCode
		}
		if m.planCode != "" {
			updates["paystack_plan_code"] = m.planCode
		}
		var updatedPeriodEnd *time.Time
		if shouldAdoptSubscriptionCreatePeriodEnd(lockedSub, m.nextPayment, m.eventCreatedAt, now) {
			np := m.nextPayment.UTC()
			updates["current_period_end"] = np
			updatedPeriodEnd = &np
		}
		if len(updates) == 0 {
			return nil
		}
		if err := model.Update(txCtx, &lockedSub, updates); err != nil {
			return err
		}
		if err := model.Update(txCtx, &m.event, db.Values{
			"processed_at": now,
			"updated_at":   now,
		}); err != nil {
			return err
		}
		if existingSubCode == "" {
			subCodeCopy := m.subCode
			lockedSub.PaystackSubscriptionCode = &subCodeCopy
		}
		if m.emailToken != "" {
			tokCopy := m.emailToken
			lockedSub.PaystackEmailToken = &tokCopy
		}
		if m.custCode != "" {
			custCopy := m.custCode
			lockedSub.PaystackCustomerCode = &custCopy
		}
		if m.planCode != "" {
			planCopy := m.planCode
			lockedSub.PaystackPlanCode = &planCopy
		}
		if updatedPeriodEnd != nil {
			lockedSub.CurrentPeriodEnd = updatedPeriodEnd
		}
		updated = true
		result = &lockedSub
		return nil
	})
	if err != nil {
		return nil, false, err
	}
	return result, updated, nil
}

func handleSubscriptionCreateWebhookTx(txCtx context.Context, data map[string]any, now time.Time) (webhookHandleResult, error) {
	subCode := stringField(data, "subscription_code")
	emailToken := stringField(data, "email_token")
	customer := mapField(data, "customer")
	custCode := stringField(customer, "customer_code")
	custEmail := stringField(customer, "email")
	planObj := mapField(data, "plan")
	planCode := firstNonEmpty(stringField(planObj, "plan_code"), stringField(data, "plan"))
	nextPayment := parseWebhookTime(stringField(data, "next_payment_date"))
	eventCreatedAt := firstWebhookTime(data, "createdAt", "created_at")

	if subCode != "" {
		superseded, cleanupTeamID, err := hydrateSupersededCleanupTokenTx(txCtx, subCode, emailToken, now)
		if err != nil {
			return webhookHandleResult{}, err
		}
		if superseded {
			var postCommits []func(context.Context)
			if cleanupTeamID > 0 {
				capturedTeamID := cleanupTeamID
				postCommits = append(postCommits, func(postCtx context.Context) {
					if _, cleanupErr := RetryPendingSubscriptionCleanupsForTeam(postCtx, capturedTeamID); cleanupErr != nil {
						slog.WarnContext(postCtx, "Failed to retry pending superseded Paystack subscription cleanup after subscription.create.",
							"team_id", capturedTeamID,
							"subscription_code", subCode,
							"error", cleanupErr,
						)
					}
				})
			}
			return webhookHandleResult{markProcessed: true, postCommits: postCommits}, nil
		}
	}

	shouldPreserveUnmatched := subCode != "" && (custCode != "" || custEmail != "")
	sub, found, err := findSubscriptionForCreateWebhook(txCtx, subCode, custCode, custEmail, planCode)
	if err != nil {
		return webhookHandleResult{}, err
	}
	if !found {
		if shouldPreserveUnmatched {
			cleanupTeamID, matchedDeleted, delErr := matchDeletedWorkspaceCleanupTx(txCtx, subCode, emailToken, custCode, custEmail, planCode, now)
			if delErr != nil {
				return webhookHandleResult{}, delErr
			}
			if matchedDeleted {
				capturedTeamID := cleanupTeamID
				return webhookHandleResult{
					markProcessed: true,
					postCommits: []func(context.Context){
						func(postCtx context.Context) {
							if _, cleanupErr := RetryPendingSubscriptionCleanupsForTeam(postCtx, capturedTeamID); cleanupErr != nil {
								slog.WarnContext(postCtx, "Failed to retry Paystack subscription cleanup for deleted workspace after subscription.create.",
									"team_id", capturedTeamID,
									"subscription_code", subCode,
									"error", cleanupErr,
								)
							}
						},
					},
				}, nil
			}
		}
		return webhookHandleResult{markProcessed: !shouldPreserveUnmatched}, nil
	}

	locked, err := model.Query[models.WorkspaceSubscription]().
		LockForUpdate().
		WhereEq("id", sub.ID).
		First(txCtx)
	if err != nil {
		if isNotFound(err) {
			return webhookHandleResult{markProcessed: !shouldPreserveUnmatched}, nil
		}
		return webhookHandleResult{}, err
	}
	if locked.PaystackSubscriptionCode != nil && strings.TrimSpace(*locked.PaystackSubscriptionCode) != "" &&
		strings.TrimSpace(*locked.PaystackSubscriptionCode) != subCode {
		return webhookHandleResult{markProcessed: !shouldPreserveUnmatched}, nil
	}
	if locked.PaystackPlanCode != nil && strings.TrimSpace(*locked.PaystackPlanCode) != "" &&
		planCode != "" && strings.TrimSpace(*locked.PaystackPlanCode) != planCode {
		return webhookHandleResult{markProcessed: !shouldPreserveUnmatched}, nil
	}

	updates := db.Values{}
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
	if shouldAdoptSubscriptionCreatePeriodEnd(locked, nextPayment, eventCreatedAt, now) {
		updates["current_period_end"] = nextPayment.UTC()
	}
	if len(updates) == 0 {
		return webhookHandleResult{markProcessed: true}, nil
	}

	if err := model.Update(txCtx, &locked, updates); err != nil {
		return webhookHandleResult{}, err
	}
	return webhookHandleResult{markProcessed: true}, nil
}

func handleSubscriptionNotRenewWebhookTx(txCtx context.Context, data map[string]any, now time.Time) (webhookHandleResult, error) {
	subCode := stringField(data, "subscription_code")
	customer := mapField(data, "customer")
	sub, found, err := findSubscriptionForLifecycleWebhook(txCtx, subCode, stringField(customer, "customer_code"))
	if err != nil {
		return webhookHandleResult{}, err
	}
	if !found {
		return webhookHandleResult{markProcessed: true}, nil
	}

	locked, err := model.Query[models.WorkspaceSubscription]().
		LockForUpdate().
		WhereEq("id", sub.ID).
		First(txCtx)
	if err != nil {
		if isNotFound(err) {
			return webhookHandleResult{markProcessed: true}, nil
		}
		return webhookHandleResult{}, err
	}
	if subCode != "" && (locked.PaystackSubscriptionCode == nil || strings.TrimSpace(*locked.PaystackSubscriptionCode) != subCode) {
		return webhookHandleResult{markProcessed: true}, nil
	}
	lockedStatus := enums.SubscriptionStatus(locked.Status)
	if lockedStatus == enums.SubscriptionStatusCanceled {
		return webhookHandleResult{markProcessed: true}, nil
	}
	if lockedStatus == enums.SubscriptionStatusExpired {
		if locked.CanceledAt == nil {
			if err := model.Update(txCtx, &locked, db.Values{
				"canceled_at": now,
			}); err != nil {
				return webhookHandleResult{}, err
			}
		}
		return webhookHandleResult{markProcessed: true}, nil
	}
	if err := model.Update(txCtx, &locked, db.Values{
		"status":      enums.SubscriptionStatusNonRenewing.String(),
		"canceled_at": now,
	}); err != nil {
		return webhookHandleResult{}, err
	}
	teamID := locked.TeamID
	subjectType, subjectID := audit.SubjectRef("workspace_subscription", locked.ID)
	if _, err := audit.Record(txCtx, audit.Input{
		TeamID:      &teamID,
		Action:      "billing.subscription_not_renewing",
		SubjectType: subjectType,
		SubjectID:   subjectID,
		NewValues:   map[string]any{"status": enums.SubscriptionStatusNonRenewing.String()},
	}); err != nil {
		return webhookHandleResult{}, err
	}
	return webhookHandleResult{markProcessed: true}, nil
}

func handleSubscriptionDisableWebhookTx(txCtx context.Context, data map[string]any, now time.Time) (webhookHandleResult, error) {
	subCode := stringField(data, "subscription_code")
	customer := mapField(data, "customer")
	sub, found, err := findSubscriptionForLifecycleWebhook(txCtx, subCode, stringField(customer, "customer_code"))
	if err != nil {
		return webhookHandleResult{}, err
	}

	if found {
		locked, err := model.Query[models.WorkspaceSubscription]().
			LockForUpdate().
			WhereEq("id", sub.ID).
			First(txCtx)
		if err != nil && !isNotFound(err) {
			return webhookHandleResult{}, err
		}
		if err == nil && (subCode == "" || (locked.PaystackSubscriptionCode != nil && strings.TrimSpace(*locked.PaystackSubscriptionCode) == subCode)) {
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
				return webhookHandleResult{}, err
			}
			if downgrade {
				if err := teams.SetWorkspacePlan(txCtx, &models.Team{ID: locked.TeamID}, enums.WorkspacePlanStarter, nil); err != nil {
					return webhookHandleResult{}, err
				}
			}
			teamID := locked.TeamID
			subjectType, subjectID := audit.SubjectRef("workspace_subscription", locked.ID)
			if _, err := audit.Record(txCtx, audit.Input{
				TeamID:      &teamID,
				Action:      "billing.subscription_disabled",
				SubjectType: subjectType,
				SubjectID:   subjectID,
				NewValues:   map[string]any{"status": nextStatus.String()},
			}); err != nil {
				return webhookHandleResult{}, err
			}
		}
	}

	if subCode != "" {
		if _, err := db.Table("billing_subscription_cleanups").
			Where("paystack_subscription_code", "=", subCode).
			WhereNull("completed_at").
			Update(txCtx, db.Values{
				"completed_at": now,
				"last_error":   nil,
				"updated_at":   now,
			}); err != nil {
			return webhookHandleResult{}, err
		}
	}

	return webhookHandleResult{markProcessed: true}, nil
}

func handleInvoicePaymentFailedWebhookTx(txCtx context.Context, data map[string]any, now time.Time) (webhookHandleResult, error) {
	subObj := mapField(data, "subscription")
	customer := mapField(data, "customer")
	subCode := firstNonEmpty(stringField(subObj, "subscription_code"), stringField(data, "subscription_code"))
	sub, found, err := findSubscriptionForLifecycleWebhook(txCtx, subCode, stringField(customer, "customer_code"))
	if err != nil {
		return webhookHandleResult{}, err
	}
	if !found {
		return webhookHandleResult{markProcessed: true}, nil
	}

	locked, err := model.Query[models.WorkspaceSubscription]().
		LockForUpdate().
		WhereEq("id", sub.ID).
		First(txCtx)
	if err != nil {
		if isNotFound(err) {
			return webhookHandleResult{markProcessed: true}, nil
		}
		return webhookHandleResult{}, err
	}
	if subCode != "" && (locked.PaystackSubscriptionCode == nil || strings.TrimSpace(*locked.PaystackSubscriptionCode) != subCode) {
		return webhookHandleResult{markProcessed: true}, nil
	}
	lockedStatus := enums.SubscriptionStatus(locked.Status)
	if lockedStatus == enums.SubscriptionStatusCanceled || lockedStatus == enums.SubscriptionStatusExpired {
		return webhookHandleResult{markProcessed: true}, nil
	}
	superseded, err := isSupersededInvoiceFailureTx(txCtx, locked, data)
	if err != nil {
		return webhookHandleResult{}, err
	}
	if superseded {
		return webhookHandleResult{markProcessed: true}, nil
	}
	if err := model.Update(txCtx, &locked, db.Values{
		"status": enums.SubscriptionStatusPastDue.String(),
	}); err != nil {
		return webhookHandleResult{}, err
	}
	teamID := locked.TeamID
	subjectType, subjectID := audit.SubjectRef("workspace_subscription", locked.ID)
	if _, err := audit.Record(txCtx, audit.Input{
		TeamID:      &teamID,
		Action:      "billing.payment_failed",
		SubjectType: subjectType,
		SubjectID:   subjectID,
		NewValues:   map[string]any{"status": enums.SubscriptionStatusPastDue.String()},
	}); err != nil {
		return webhookHandleResult{}, err
	}

	invoiceKey := firstNonEmpty(stringField(data, "invoice_code"), now.Format("2006-01-02"))
	team, err := model.Query[models.Team]().
		WhereNull("deleted_at").
		WhereEq("id", teamID).
		First(txCtx)
	if err != nil {
		if !isNotFound(err) {
			return webhookHandleResult{}, err
		}
		return webhookHandleResult{markProcessed: true}, nil
	}
	eventKey := fmt.Sprintf("billing.past_due:%d:%s", team.ID, invoiceKey)
	if err := notifyBillingAdmins(txCtx, team, "billing.past_due", eventKey, map[string]any{
		"message": "Your latest subscription payment failed. Update your payment method within 7 days to avoid downgrading to Starter (Free).",
	}); err != nil {
		return webhookHandleResult{}, err
	}

	return webhookHandleResult{markProcessed: true}, nil
}

func isSupersededInvoiceFailureTx(txCtx context.Context, sub models.WorkspaceSubscription, data map[string]any) (bool, error) {
	if paid, _ := data["paid"].(bool); paid {
		return true, nil
	}
	if stringField(data, "paid_at") != "" || strings.EqualFold(stringField(data, "status"), "success") {
		return true, nil
	}

	txObj := mapField(data, "transaction")
	txRef := firstNonEmpty(stringField(txObj, "reference"), stringField(data, "reference"))
	if txRef != "" {
		count, err := db.Table("billing_transactions").
			Where("team_id", "=", sub.TeamID).
			Where("reference", "=", txRef).
			Where("status", "=", enums.BillingTransactionStatusSucceeded.String()).
			Count(txCtx)
		if err != nil {
			return false, err
		}
		if count > 0 {
			return true, nil
		}
	}

	invoiceTime := firstWebhookTime(data, "created_at", "period_start", "updated_at")
	if invoiceTime == nil {
		invoiceTime = parseWebhookTime(stringField(txObj, "created_at"))
	}
	if invoiceTime != nil && sub.CurrentPeriodStart != nil && invoiceTime.Before(sub.CurrentPeriodStart.UTC()) {
		return true, nil
	}

	invoicePeriodEnd := parseWebhookTime(stringField(data, "period_end"))
	if invoicePeriodEnd != nil && sub.CurrentPeriodEnd != nil && !invoicePeriodEnd.After(sub.CurrentPeriodEnd.UTC()) {
		return true, nil
	}

	subNextPayment := parseWebhookTime(stringField(mapField(data, "subscription"), "next_payment_date"))
	if subNextPayment != nil && sub.CurrentPeriodStart != nil && sub.CurrentPeriodEnd != nil &&
		!subNextPayment.After(sub.CurrentPeriodStart.UTC()) && subNextPayment.Before(sub.CurrentPeriodEnd.UTC()) {
		return true, nil
	}

	return false, nil
}

func firstWebhookTime(data map[string]any, keys ...string) *time.Time {
	for _, key := range keys {
		if parsed := parseWebhookTime(stringField(data, key)); parsed != nil {
			return parsed
		}
	}
	return nil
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
	priorRemotelyCanceled := false
	if hasExisting {
		planChanged = plan.String() != existing.Plan ||
			existing.BillingInterval == nil || *existing.BillingInterval != intervalStr ||
			paystackPlanDiffers
		existingStatus := enums.SubscriptionStatus(existing.Status)
		priorWasEnded = existingStatus == enums.SubscriptionStatusCanceled ||
			existingStatus == enums.SubscriptionStatusNonRenewing ||
			existingStatus == enums.SubscriptionStatusExpired
		priorRemotelyCanceled = existingStatus == enums.SubscriptionStatusCanceled ||
			existingStatus == enums.SubscriptionStatusNonRenewing ||
			(existingStatus == enums.SubscriptionStatusExpired && existing.CanceledAt != nil)
	}

	periodEnd := resolveBillingPeriodEnd(paidAt, interval, verified.Subscription.NextPaymentDate)
	hasProviderEnd := verified.Subscription.NextPaymentDate != nil && verified.Subscription.NextPaymentDate.UTC().After(paidAt.UTC())
	if !hasProviderEnd && hasExisting && existing.CurrentPeriodEnd != nil && existing.CurrentPeriodEnd.UTC().After(periodEnd) &&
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
			} else if priorSubCode != "" && *subCode != priorSubCode {
				updates["paystack_email_token"] = nil
			}
			replacedSub = priorSubCode != "" && *subCode != priorSubCode && !priorRemotelyCanceled
		} else if priorSubCode != "" && !attachedForThisCheckout && (planChanged || isNewCheckout || priorRemotelyCanceled) {
			updates["paystack_subscription_code"] = nil
			updates["paystack_email_token"] = nil
			replacedSub = (planChanged || isNewCheckout) && !priorRemotelyCanceled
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
			} else if priorSubCode != "" && *subCode != priorSubCode {
				existing.PaystackEmailToken = nil
			}
		} else if priorSubCode != "" && !attachedForThisCheckout && (planChanged || isNewCheckout || priorRemotelyCanceled) {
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
		var active []models.WorkspaceSubscription
		for _, candidate := range candidates {
			ok, teamErr := isActiveTeamID(ctx, candidate.TeamID)
			if teamErr != nil {
				return models.WorkspaceSubscription{}, false, teamErr
			}
			if ok {
				active = append(active, candidate)
			}
		}
		if len(active) == 1 {
			return active[0], true, nil
		}
		if len(active) > 1 {
			slog.WarnContext(ctx, "Skipping ambiguous Paystack lifecycle webhook without subscription_code.",
				"customer_code", custCode,
				"match_count", len(active),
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
			ok, teamErr := isActiveTeamID(ctx, candidate.TeamID)
			if teamErr != nil {
				return models.WorkspaceSubscription{}, false, teamErr
			}
			if !ok {
				continue
			}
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
			ok, teamErr := isActiveTeamID(ctx, candidate.TeamID)
			if teamErr != nil {
				return models.WorkspaceSubscription{}, false, teamErr
			}
			if !ok {
				continue
			}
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

func isActiveTeamID(ctx context.Context, teamID int64) (bool, error) {
	return model.Query[models.Team]().
		WhereNull("deleted_at").
		WhereEq("id", teamID).
		Exists(ctx)
}

func matchesUnlinkedSubscriptionAndPlan(sub models.WorkspaceSubscription, planCode string) bool {
	switch enums.SubscriptionStatus(sub.Status) {
	case enums.SubscriptionStatusCanceled, enums.SubscriptionStatusNonRenewing:
		return false
	case enums.SubscriptionStatusExpired:
		if !isLocallyExpiredRemoteSubscription(sub) {
			return false
		}
	}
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

func isUnappliedRenewalOfCanceledSubscription(
	existing models.WorkspaceSubscription,
	localTx *models.BillingTransaction,
	plan enums.WorkspacePlan,
	interval enums.BillingInterval,
	verified services.PaystackTransaction,
	paidAt time.Time,
) bool {
	paidUTC := paidAt.UTC()
	if existing.ID == 0 || existing.CanceledAt == nil || !paidUTC.Before(existing.CanceledAt.UTC()) {
		return false
	}
	if existing.CurrentPeriodStart != nil && paidUTC.Before(existing.CurrentPeriodStart.UTC()) {
		return false
	}
	switch enums.SubscriptionStatus(existing.Status) {
	case enums.SubscriptionStatusNonRenewing, enums.SubscriptionStatusCanceled, enums.SubscriptionStatusExpired:
	default:
		return false
	}
	newPeriodEnd := resolveBillingPeriodEnd(paidUTC, interval, verified.Subscription.NextPaymentDate)
	if existing.CurrentPeriodEnd != nil && !newPeriodEnd.After(existing.CurrentPeriodEnd.UTC()) {
		return false
	}
	if existing.Plan != "" && existing.Plan != plan.String() {
		return false
	}
	if existing.BillingInterval != nil && strings.TrimSpace(*existing.BillingInterval) != "" &&
		strings.TrimSpace(*existing.BillingInterval) != interval.String() {
		return false
	}

	var existingCode string
	if existing.PaystackSubscriptionCode != nil {
		existingCode = strings.TrimSpace(*existing.PaystackSubscriptionCode)
	}
	incomingCode := strings.TrimSpace(verified.Subscription.SubscriptionCode)
	if incomingCode != "" {
		return existingCode != "" && incomingCode == existingCode
	}
	if localTx != nil {
		return false
	}
	var existingPlanCode string
	if existing.PaystackPlanCode != nil {
		existingPlanCode = strings.TrimSpace(*existing.PaystackPlanCode)
	}
	incomingPlanCode := strings.TrimSpace(verified.PlanCode)
	if existingPlanCode != "" && incomingPlanCode != "" && existingPlanCode != incomingPlanCode {
		return false
	}
	var existingCust string
	if existing.PaystackCustomerCode != nil {
		existingCust = strings.TrimSpace(*existing.PaystackCustomerCode)
	}
	incomingCust := strings.TrimSpace(verified.Customer.CustomerCode)
	if existingCust != "" && incomingCust != "" && existingCust != incomingCust {
		return false
	}
	return existingCode != "" || (existingCust != "" && existingCust == incomingCust)
}

func applyCanceledRenewalTx(
	txCtx context.Context,
	team *models.Team,
	existing models.WorkspaceSubscription,
	plan enums.WorkspacePlan,
	interval enums.BillingInterval,
	verified services.PaystackTransaction,
	paidAt, now time.Time,
) (models.WorkspaceSubscription, error) {
	paidUTC := paidAt.UTC()
	nowUTC := now.UTC()
	newPeriodEnd := resolveBillingPeriodEnd(paidUTC, interval, verified.Subscription.NextPaymentDate)
	if existing.CurrentPeriodEnd != nil && existing.CurrentPeriodEnd.UTC().After(newPeriodEnd) {
		newPeriodEnd = existing.CurrentPeriodEnd.UTC()
	}

	var nextStatus enums.SubscriptionStatus
	if newPeriodEnd.After(nowUTC) {
		nextStatus = enums.SubscriptionStatusNonRenewing
	} else {
		cur := enums.SubscriptionStatus(existing.Status)
		if cur == enums.SubscriptionStatusCanceled || cur == enums.SubscriptionStatusExpired {
			nextStatus = cur
		} else {
			nextStatus = enums.SubscriptionStatusExpired
		}
	}

	custCode := nullString(verified.Customer.CustomerCode)
	planCode := nullString(verified.PlanCode)
	authCode := nullString(verified.Authorization.AuthorizationCode)
	billingEmail := nullString(verified.Customer.Email)
	emailToken := nullString(verified.Subscription.EmailToken)

	updates := db.Values{
		"status":               nextStatus.String(),
		"current_period_start": paidUTC,
		"current_period_end":   newPeriodEnd,
	}
	if custCode != nil {
		updates["paystack_customer_code"] = *custCode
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
	updateEmailToken := emailToken != nil && (existing.PaystackEmailToken == nil || strings.TrimSpace(*existing.PaystackEmailToken) == "")
	if updateEmailToken {
		updates["paystack_email_token"] = *emailToken
	}

	if err := model.Update(txCtx, &existing, updates); err != nil {
		return models.WorkspaceSubscription{}, err
	}
	existing.Status = nextStatus.String()
	existing.CurrentPeriodStart = &paidUTC
	existing.CurrentPeriodEnd = &newPeriodEnd
	if custCode != nil {
		existing.PaystackCustomerCode = custCode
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
	if updateEmailToken {
		existing.PaystackEmailToken = emailToken
	}

	if newPeriodEnd.After(nowUTC) {
		if err := teams.SetWorkspacePlan(txCtx, team, plan, nil); err != nil {
			return models.WorkspaceSubscription{}, err
		}
	}

	teamID := team.ID
	subjectType, subjectID := audit.SubjectRef("workspace_subscription", existing.ID)
	if _, err := audit.Record(txCtx, audit.Input{
		TeamID:      &teamID,
		Action:      "billing.renewal_applied_after_cancel",
		SubjectType: subjectType,
		SubjectID:   subjectID,
		NewValues: map[string]any{
			"status":               nextStatus.String(),
			"current_period_start": paidUTC,
			"current_period_end":   newPeriodEnd,
			"reference":            verified.Reference,
		},
	}); err != nil {
		return models.WorkspaceSubscription{}, err
	}

	return existing, nil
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
	years, months := 0, 1
	if interval == enums.BillingIntervalAnnual {
		years, months = 1, 0
	}
	return addClampedCalendarDate(u, years, months)
}

func addClampedCalendarDate(t time.Time, years, months int) time.Time {
	u := t.UTC()
	totalMonths := int(u.Month()) - 1 + months
	targetYear := u.Year() + years + totalMonths/12
	targetMonthZero := totalMonths % 12
	if targetMonthZero < 0 {
		targetMonthZero += 12
		targetYear--
	}
	targetMonth := time.Month(targetMonthZero + 1)
	lastDay := time.Date(targetYear, targetMonth+1, 0, 0, 0, 0, 0, time.UTC).Day()
	day := u.Day()
	if day > lastDay {
		day = lastDay
	}
	return time.Date(targetYear, targetMonth, day, u.Hour(), u.Minute(), u.Second(), u.Nanosecond(), time.UTC)
}

func resolveBillingPeriodEnd(paidAt time.Time, interval enums.BillingInterval, providerNextPayment *time.Time) time.Time {
	paidUTC := paidAt.UTC()
	if providerNextPayment != nil && providerNextPayment.UTC().After(paidUTC) {
		return providerNextPayment.UTC()
	}
	return addBillingInterval(paidUTC, interval)
}

func shouldAdoptSubscriptionCreatePeriodEnd(
	sub models.WorkspaceSubscription,
	nextPayment *time.Time,
	eventCreatedAt *time.Time,
	now time.Time,
) bool {
	if enums.SubscriptionStatus(sub.Status) != enums.SubscriptionStatusActive || nextPayment == nil {
		return false
	}
	np := nextPayment.UTC()
	nowUTC := now.UTC()
	if !np.After(nowUTC) {
		return false
	}
	if sub.CurrentPeriodStart != nil && !np.After(sub.CurrentPeriodStart.UTC()) {
		return false
	}
	if sub.CurrentPeriodEnd == nil {
		return true
	}
	curEnd := sub.CurrentPeriodEnd.UTC()
	if np.Equal(curEnd) {
		return false
	}
	if np.After(curEnd) {
		return true
	}

	// Tightening curEnd to an earlier authoritative provider boundary is only allowed
	// when this subscription.create matches the current billing cycle (not a delayed
	// cycle-1 event arriving after a later renewal has advanced CurrentPeriodStart).
	if sub.CurrentPeriodStart == nil {
		return false
	}
	startUTC := sub.CurrentPeriodStart.UTC()
	if eventCreatedAt != nil && eventCreatedAt.UTC().Before(startUTC.Add(-24*time.Hour)) {
		return false
	}
	periodLen := curEnd.Sub(startUTC)
	if periodLen <= 0 {
		return false
	}
	const maxTighten = 7 * 24 * time.Hour
	return curEnd.Sub(np) <= maxTighten && np.Sub(startUTC) >= periodLen/2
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

func recordDeletedWorkspacePaymentForCleanupTx(
	txCtx context.Context,
	teamID int64,
	ref string,
	localTx *models.BillingTransaction,
	plan enums.WorkspacePlan,
	interval enums.BillingInterval,
	verified services.PaystackTransaction,
	billingCfg services.BillingConfig,
	paidAt, now time.Time,
) error {
	if localTx != nil && localTx.Metadata != nil &&
		strings.TrimSpace(anyToString(localTx.Metadata.V["deleted_workspace_cleanup_subscription_code"])) != "" {
		return nil
	}

	meta := make(map[string]any)
	if localTx != nil && localTx.Metadata != nil {
		for k, v := range localTx.Metadata.V {
			meta[k] = v
		}
	}
	for k, v := range verified.Metadata {
		meta[k] = v
	}
	delete(meta, "deleted_workspace_cleanup_subscription_code")

	custCode := strings.TrimSpace(verified.Customer.CustomerCode)
	custEmail := strings.TrimSpace(verified.Customer.Email)
	effectivePlanCode := firstNonEmpty(verified.PlanCode, billingCfg.PaystackPlanCode(plan, interval))
	meta["deleted_workspace_cleanup_pending"] = true
	if custCode != "" {
		meta["paystack_customer_code"] = custCode
	}
	if custEmail != "" {
		meta["paystack_customer_email"] = custEmail
	}
	if effectivePlanCode != "" {
		meta["paystack_plan_code"] = effectivePlanCode
	}

	metaJSON := db.NewJSON(meta)
	if localTx != nil {
		updates := db.Values{
			"status":   enums.BillingTransactionStatusSucceeded.String(),
			"paid_at":  paidAt,
			"metadata": metaJSON,
		}
		if verified.ID != "" {
			updates["paystack_transaction_id"] = verified.ID
		}
		if verified.Amount > 0 {
			updates["amount_minor"] = verified.Amount
		}
		return model.Update(txCtx, localTx, updates)
	}

	txRef := strings.TrimSpace(ref)
	if txRef == "" {
		txRef = fmt.Sprintf("deleted-%d-%s", teamID, firstNonEmpty(verified.ID, strconv.FormatInt(now.UnixNano(), 10)))
	}
	var paystackTxID *string
	if verified.ID != "" {
		id := verified.ID
		paystackTxID = &id
	}
	currency := firstNonEmpty(strings.ToUpper(verified.Currency), "NGN")
	record := models.BillingTransaction{
		TeamID:                teamID,
		Reference:             txRef,
		Plan:                  plan.String(),
		BillingInterval:       interval.String(),
		AmountMinor:           verified.Amount,
		Currency:              currency,
		Status:                enums.BillingTransactionStatusSucceeded.String(),
		PaystackTransactionID: paystackTxID,
		PaidAt:                &paidAt,
		Metadata:              &metaJSON,
	}
	return model.Create(txCtx, &record)
}

func resolveDeletedWorkspaceCleanupTxMetadata(txCtx context.Context, tx *models.BillingTransaction, subCode string) error {
	nextMeta := make(map[string]any)
	if tx.Metadata != nil {
		for k, v := range tx.Metadata.V {
			nextMeta[k] = v
		}
	}
	nextMeta["deleted_workspace_cleanup_pending"] = false
	nextMeta["deleted_workspace_cleanup_subscription_code"] = strings.TrimSpace(subCode)
	return model.Update(txCtx, tx, db.Values{
		"metadata": db.NewJSON(nextMeta),
	})
}

func findWorkspaceSubscriptionByCode(ctx context.Context, subCode string) (models.WorkspaceSubscription, bool, error) {
	trimmed := strings.TrimSpace(subCode)
	if trimmed == "" {
		return models.WorkspaceSubscription{}, false, nil
	}
	sub, err := model.Query[models.WorkspaceSubscription]().
		WhereEq("paystack_subscription_code", trimmed).
		First(ctx)
	if err == nil {
		return sub, true, nil
	}
	if isNotFound(err) {
		return models.WorkspaceSubscription{}, false, nil
	}
	return models.WorkspaceSubscription{}, false, err
}

func consumePreservedSubscriptionCreateForLinkedCode(ctx context.Context, teamID int64, subCode string) (*models.WorkspaceSubscription, error) {
	trimmed := strings.TrimSpace(subCode)
	if trimmed == "" {
		return nil, nil
	}

	hasPending, err := model.Query[models.BillingWebhookEvent]().
		WhereEq("event_type", "subscription.create").
		WhereNull("processed_at").
		Exists(ctx)
	if err != nil || !hasPending {
		return nil, err
	}

	now := date.Now(ctx).UTC()
	var result *models.WorkspaceSubscription
	err = db.Transaction(ctx, func(txCtx context.Context) error {
		// Strict lock order: billing_webhook_events before workspace_subscriptions.
		pendingEvents, err := model.Query[models.BillingWebhookEvent]().
			LockForUpdate().
			WhereEq("event_type", "subscription.create").
			WhereNull("processed_at").
			OrderBy("id").
			Get(txCtx)
		if err != nil {
			return err
		}

		var matchedEvents []*models.BillingWebhookEvent
		for i := range pendingEvents {
			data := mapField(pendingEvents[i].Payload.V, "data")
			if stringField(data, "subscription_code") == trimmed {
				matchedEvents = append(matchedEvents, &pendingEvents[i])
			}
		}
		if len(matchedEvents) == 0 {
			return nil
		}

		lockedSub, err := model.Query[models.WorkspaceSubscription]().
			LockForUpdate().
			WhereEq("team_id", teamID).
			First(txCtx)
		if err != nil {
			if isNotFound(err) {
				return nil
			}
			return err
		}
		if lockedSub.PaystackSubscriptionCode == nil || strings.TrimSpace(*lockedSub.PaystackSubscriptionCode) != trimmed ||
			subscriptionNeedsPaystackCredentials(lockedSub) {
			return nil
		}

		for _, ev := range matchedEvents {
			data := mapField(ev.Payload.V, "data")
			nextPayment := parseWebhookTime(stringField(data, "next_payment_date"))
			eventCreatedAt := firstWebhookTime(data, "createdAt", "created_at")
			if shouldAdoptSubscriptionCreatePeriodEnd(lockedSub, nextPayment, eventCreatedAt, now) {
				np := nextPayment.UTC()
				if err := model.Update(txCtx, &lockedSub, db.Values{
					"current_period_end": np,
				}); err != nil {
					return err
				}
				lockedSub.CurrentPeriodEnd = &np
				result = &lockedSub
			}
			if err := model.Update(txCtx, ev, db.Values{
				"processed_at": now,
				"updated_at":   now,
			}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func hasAnyActiveUnlinkedCreateCandidate(ctx context.Context, custCode, custEmail, planCode string, deletedTxUserID *int64, eventAt, now time.Time) (bool, error) {
	trimmedCust := strings.TrimSpace(custCode)
	if trimmedCust != "" {
		candidates, err := model.Query[models.WorkspaceSubscription]().
			WhereEq("paystack_customer_code", trimmedCust).
			OrderBy("id").
			Get(ctx)
		if err != nil {
			return false, err
		}
		for _, candidate := range candidates {
			ok, teamErr := isActiveTeamID(ctx, candidate.TeamID)
			if teamErr != nil {
				return false, teamErr
			}
			if ok && matchesUnlinkedSubscriptionAndPlan(candidate, planCode) {
				return true, nil
			}
		}
	}
	if trimmedEmail := strings.TrimSpace(custEmail); trimmedEmail != "" {
		candidates, err := model.Query[models.WorkspaceSubscription]().
			WhereEq("billing_email", trimmedEmail).
			OrderBy("id").
			Get(ctx)
		if err != nil {
			return false, err
		}
		for _, candidate := range candidates {
			if trimmedCust != "" && candidate.PaystackCustomerCode != nil &&
				strings.TrimSpace(*candidate.PaystackCustomerCode) != "" &&
				strings.TrimSpace(*candidate.PaystackCustomerCode) != trimmedCust {
				continue
			}
			ok, teamErr := isActiveTeamID(ctx, candidate.TeamID)
			if teamErr != nil {
				return false, teamErr
			}
			if ok && matchesUnlinkedSubscriptionAndPlan(candidate, planCode) {
				return true, nil
			}
		}
	}
	return hasAnyActivePendingCheckoutForCreate(ctx, custCode, custEmail, planCode, deletedTxUserID, eventAt, now)
}

func hasAnyActivePendingCheckoutForCreate(ctx context.Context, custCode, custEmail, planCode string, deletedTxUserID *int64, eventAt, now time.Time) (bool, error) {
	pendingTxs, err := model.Query[models.BillingTransaction]().
		WhereEq("status", enums.BillingTransactionStatusPending.String()).
		OrderBy("id").
		Get(ctx)
	if err != nil || len(pendingTxs) == 0 {
		return false, err
	}

	svc := services.From(ctx)
	trimmedCust := strings.TrimSpace(custCode)
	trimmedEmail := strings.TrimSpace(custEmail)
	trimmedPlan := strings.TrimSpace(planCode)
	effectiveEventAt := eventAt.UTC()
	if eventAt.IsZero() {
		effectiveEventAt = now.UTC()
	}

	for _, tx := range pendingTxs {
		if !tx.CreatedAt.IsZero() {
			txCreatedUTC := tx.CreatedAt.UTC()
			if effectiveEventAt.Before(txCreatedUTC.Add(-5 * time.Second)) {
				continue
			}
			if effectiveEventAt.Sub(txCreatedUTC) > 24*time.Hour {
				continue
			}
		}
		active, teamErr := isActiveTeamID(ctx, tx.TeamID)
		if teamErr != nil {
			return false, teamErr
		}
		if !active {
			continue
		}

		var txPlanCode, txEmail string
		if tx.Metadata != nil {
			txPlanCode = strings.TrimSpace(anyToString(tx.Metadata.V["paystack_plan_code"]))
			txEmail = strings.TrimSpace(anyToString(tx.Metadata.V["paystack_customer_email"]))
		}
		if txPlanCode == "" && svc != nil {
			txPlanCode = strings.TrimSpace(svc.Billing.PaystackPlanCode(enums.WorkspacePlan(tx.Plan), enums.BillingInterval(tx.BillingInterval)))
		}
		if trimmedPlan != "" && txPlanCode != "" && txPlanCode != trimmedPlan {
			continue
		}

		var (
			txCustCode string
			subEmail   string
		)
		sub, subErr := model.Query[models.WorkspaceSubscription]().
			WhereEq("team_id", tx.TeamID).
			First(ctx)
		if subErr == nil {
			if sub.PaystackCustomerCode != nil {
				txCustCode = strings.TrimSpace(*sub.PaystackCustomerCode)
			}
			if sub.BillingEmail != nil {
				subEmail = strings.TrimSpace(*sub.BillingEmail)
			}
			if txEmail == "" {
				txEmail = subEmail
			}
		} else if !isNotFound(subErr) {
			return false, subErr
		}

		// Proof 1: Provider-bound customer code match when the pending checkout still targets
		// that existing customer (not a replacement checkout switched to a different email).
		if trimmedCust != "" && txCustCode != "" && txCustCode == trimmedCust {
			if subEmail == "" || txEmail == "" || strings.EqualFold(subEmail, txEmail) {
				return true, nil
			}
		}

		if trimmedEmail == "" || txEmail == "" || !strings.EqualFold(txEmail, trimmedEmail) {
			continue
		}

		// Proof 3: Same authenticated checkout user as the candidate deleted workspace transaction.
		if tx.UserID != nil && deletedTxUserID != nil && *tx.UserID == *deletedTxUserID {
			return true, nil
		}

		// Proof 2: Verified billing-email ownership by the initiator or an owner/admin of the active workspace.
		verifiedOwner, verifyErr := hasVerifiedBillingEmailOwnership(ctx, tx.TeamID, tx.UserID, trimmedEmail)
		if verifyErr != nil {
			return false, verifyErr
		}
		if verifiedOwner {
			return true, nil
		}
	}
	return false, nil
}

func hasVerifiedBillingEmailOwnership(ctx context.Context, teamID int64, actorUserID *int64, email string) (bool, error) {
	trimmed := strings.TrimSpace(email)
	if trimmed == "" {
		return false, nil
	}
	userIDSet := make(map[int64]struct{})
	if actorUserID != nil && *actorUserID > 0 {
		userIDSet[*actorUserID] = struct{}{}
	}
	memberships, err := model.Query[models.Membership]().
		WhereEq("team_id", teamID).
		WhereIn("role", []string{
			enums.TeamRoleOwner.String(),
			enums.TeamRoleAdmin.String(),
		}).
		OrderBy("id").
		Get(ctx)
	if err != nil {
		return false, err
	}
	for _, m := range memberships {
		userIDSet[m.UserID] = struct{}{}
	}
	if len(userIDSet) == 0 {
		return false, nil
	}
	userIDs := make([]int64, 0, len(userIDSet))
	for id := range userIDSet {
		userIDs = append(userIDs, id)
	}
	users, err := model.Query[models.User]().
		WhereIn("id", userIDs).
		OrderBy("id").
		Get(ctx)
	if err != nil {
		return false, err
	}
	for _, u := range users {
		if u.HasVerifiedEmail() && u.Email != nil && strings.EqualFold(strings.TrimSpace(*u.Email), trimmed) {
			return true, nil
		}
	}
	return false, nil
}

func deletedWorkspaceTxMatchesCreate(tx models.BillingTransaction, custCode, custEmail, planCode string) (bool, bool) {
	if tx.Metadata == nil || !metadataBool(tx.Metadata.V, "deleted_workspace_cleanup_pending") {
		return false, false
	}
	txPlanCode := strings.TrimSpace(anyToString(tx.Metadata.V["paystack_plan_code"]))
	trimmedPlan := strings.TrimSpace(planCode)
	if trimmedPlan != "" && txPlanCode != "" && txPlanCode != trimmedPlan {
		return false, false
	}

	txCustCode := strings.TrimSpace(anyToString(tx.Metadata.V["paystack_customer_code"]))
	txCustEmail := strings.TrimSpace(anyToString(tx.Metadata.V["paystack_customer_email"]))
	trimmedCust := strings.TrimSpace(custCode)
	trimmedEmail := strings.TrimSpace(custEmail)

	if trimmedCust != "" && txCustCode != "" {
		if txCustCode == trimmedCust {
			return true, true
		}
		return false, false
	}
	if trimmedEmail != "" && txCustEmail != "" && strings.EqualFold(txCustEmail, trimmedEmail) {
		return true, false
	}
	return false, false
}

func matchDeletedWorkspaceCleanupTx(txCtx context.Context, subCode, emailToken, custCode, custEmail, planCode string, now time.Time) (int64, bool, error) {
	ownerSub, owned, ownerErr := findWorkspaceSubscriptionByCode(txCtx, subCode)
	if ownerErr != nil {
		return 0, false, ownerErr
	}
	if owned {
		ownerActive, activeErr := isActiveTeamID(txCtx, ownerSub.TeamID)
		if activeErr != nil || ownerActive {
			return 0, false, activeErr
		}
	}

	// Global lock order: billing_webhook_events -> billing_transactions -> teams (read) -> billing_subscription_cleanups.
	txRows, err := model.Query[models.BillingTransaction]().
		LockForUpdate().
		WhereEq("status", enums.BillingTransactionStatusSucceeded.String()).
		OrderBy("id").
		Get(txCtx)
	if err != nil {
		return 0, false, err
	}

	var (
		strongMatch *models.BillingTransaction
		weakMatch   *models.BillingTransaction
	)
	for i := range txRows {
		matched, strong := deletedWorkspaceTxMatchesCreate(txRows[i], custCode, custEmail, planCode)
		if !matched {
			continue
		}
		deleted, teamErr := model.Query[models.Team]().
			WhereNotNull("deleted_at").
			WhereEq("id", txRows[i].TeamID).
			Exists(txCtx)
		if teamErr != nil {
			return 0, false, teamErr
		}
		if !deleted {
			continue
		}
		if strong {
			strongMatch = &txRows[i]
			break
		}
		if weakMatch == nil {
			weakMatch = &txRows[i]
		}
	}

	matchedTx := strongMatch
	if matchedTx == nil {
		matchedTx = weakMatch
	}
	if matchedTx == nil {
		return 0, false, nil
	}

	hasActive, err := hasAnyActiveUnlinkedCreateCandidate(txCtx, custCode, custEmail, planCode, matchedTx.UserID, now, now)
	if err != nil || hasActive {
		return 0, false, err
	}

	if err := enqueueSupersededSubscriptionCleanupTx(txCtx, matchedTx.TeamID, subCode, emailToken, now); err != nil {
		return 0, false, err
	}
	if err := resolveDeletedWorkspaceCleanupTxMetadata(txCtx, matchedTx, subCode); err != nil {
		return 0, false, err
	}
	return matchedTx.TeamID, true, nil
}

func reconcilePendingDeletedWorkspaceCreates(ctx context.Context, teamIDFilter *int64) (int, error) {
	now := date.Now(ctx).UTC()
	queued := 0

	err := db.Transaction(ctx, func(txCtx context.Context) error {
		// Global lock order: billing_webhook_events -> billing_transactions -> teams (read) -> billing_subscription_cleanups.
		pendingEvents, err := model.Query[models.BillingWebhookEvent]().
			LockForUpdate().
			WhereEq("event_type", "subscription.create").
			WhereNull("processed_at").
			OrderBy("id").
			Get(txCtx)
		if err != nil {
			return err
		}
		if len(pendingEvents) == 0 {
			return nil
		}

		q := model.Query[models.BillingTransaction]().
			LockForUpdate().
			WhereEq("status", enums.BillingTransactionStatusSucceeded.String())
		if teamIDFilter != nil {
			q = q.WhereEq("team_id", *teamIDFilter)
		}
		txRows, err := q.OrderBy("id").Get(txCtx)
		if err != nil {
			return err
		}

		var pendingTxs []models.BillingTransaction
		for _, tx := range txRows {
			if tx.Metadata == nil || !metadataBool(tx.Metadata.V, "deleted_workspace_cleanup_pending") {
				continue
			}
			deleted, teamErr := model.Query[models.Team]().
				WhereNotNull("deleted_at").
				WhereEq("id", tx.TeamID).
				Exists(txCtx)
			if teamErr != nil {
				return teamErr
			}
			if deleted {
				pendingTxs = append(pendingTxs, tx)
			}
		}
		if len(pendingTxs) == 0 {
			return nil
		}

		consumed := make(map[int64]bool, len(pendingTxs))
		for i := range pendingEvents {
			ev := &pendingEvents[i]
			data := mapField(ev.Payload.V, "data")
			subCode := stringField(data, "subscription_code")
			if subCode == "" {
				continue
			}
			emailToken := stringField(data, "email_token")
			superseded, _, supErr := hydrateSupersededCleanupTokenTx(txCtx, subCode, emailToken, now)
			if supErr != nil {
				return supErr
			}
			if superseded {
				if err := model.Update(txCtx, ev, db.Values{
					"processed_at": now,
					"updated_at":   now,
				}); err != nil {
					return err
				}
				continue
			}

			ownerSub, owned, ownerErr := findWorkspaceSubscriptionByCode(txCtx, subCode)
			if ownerErr != nil {
				return ownerErr
			}
			if owned {
				ownerActive, activeErr := isActiveTeamID(txCtx, ownerSub.TeamID)
				if activeErr != nil {
					return activeErr
				}
				if ownerActive {
					if !subscriptionNeedsPaystackCredentials(ownerSub) {
						if err := model.Update(txCtx, ev, db.Values{
							"processed_at": now,
							"updated_at":   now,
						}); err != nil {
							return err
						}
					}
					continue
				}
			}

			customer := mapField(data, "customer")
			custCode := stringField(customer, "customer_code")
			custEmail := stringField(customer, "email")
			planObj := mapField(data, "plan")
			planCode := firstNonEmpty(stringField(planObj, "plan_code"), stringField(data, "plan"))

			var (
				strongMatch *models.BillingTransaction
				weakMatch   *models.BillingTransaction
			)
			for j := range pendingTxs {
				tx := &pendingTxs[j]
				if consumed[tx.ID] {
					continue
				}
				if ev.CreatedAt.UTC().Before(tx.CreatedAt.UTC().Add(-24 * time.Hour)) {
					continue
				}
				matched, strong := deletedWorkspaceTxMatchesCreate(*tx, custCode, custEmail, planCode)
				if !matched {
					continue
				}
				if strong {
					strongMatch = tx
					break
				}
				if weakMatch == nil {
					weakMatch = tx
				}
			}

			matchedTx := strongMatch
			if matchedTx == nil {
				matchedTx = weakMatch
			}
			if matchedTx == nil {
				continue
			}

			hasActive, activeErr := hasAnyActiveUnlinkedCreateCandidate(txCtx, custCode, custEmail, planCode, matchedTx.UserID, ev.CreatedAt.UTC(), now)
			if activeErr != nil {
				return activeErr
			}
			if hasActive {
				continue
			}

			if err := enqueueSupersededSubscriptionCleanupTx(txCtx, matchedTx.TeamID, subCode, emailToken, now); err != nil {
				return err
			}
			if err := resolveDeletedWorkspaceCleanupTxMetadata(txCtx, matchedTx, subCode); err != nil {
				return err
			}
			consumed[matchedTx.ID] = true
			if err := model.Update(txCtx, ev, db.Values{
				"processed_at": now,
				"updated_at":   now,
			}); err != nil {
				return err
			}
			queued++
		}
		return nil
	})
	return queued, err
}

func metadataBool(meta map[string]any, key string) bool {
	if len(meta) == 0 {
		return false
	}
	v, ok := meta[key].(bool)
	return ok && v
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
