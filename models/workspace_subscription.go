package models

import (
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

// WorkspaceSubscription stores a team's trial or Paystack subscription state.
type WorkspaceSubscription struct {
	model.Model

	ID                        int64                       `json:"id"`
	TeamID                    int64                       `json:"team_id"`
	Plan                      string                      `json:"plan"`
	BillingInterval           *string                     `json:"billing_interval"`
	Status                    string                      `json:"status"`
	TrialPlan                 *string                     `json:"trial_plan"`
	TrialStartedAt            *time.Time                  `json:"trial_started_at"`
	TrialEndsAt               *time.Time                  `json:"trial_ends_at"`
	TrialRemindersSent        *db.JSON[map[string]string] `json:"trial_reminders_sent"`
	PaystackCustomerCode      *string                     `json:"paystack_customer_code"`
	PaystackSubscriptionCode  *string                     `json:"paystack_subscription_code"`
	PaystackEmailToken        *string                     `json:"paystack_email_token"`
	PaystackPlanCode          *string                     `json:"paystack_plan_code"`
	PaystackAuthorizationCode *string                     `json:"paystack_authorization_code"`
	BillingEmail              *string                     `json:"billing_email"`
	CurrentPeriodStart        *time.Time                  `json:"current_period_start"`
	CurrentPeriodEnd          *time.Time                  `json:"current_period_end"`
	CanceledAt                *time.Time                  `json:"canceled_at"`
	CreatedAt                 time.Time                   `json:"created_at"`
	UpdatedAt                 time.Time                   `json:"updated_at"`

	Team *Team `json:"team,omitzero" model:"belongs_to"`
}

// TableName returns the database table name for WorkspaceSubscription.
func (WorkspaceSubscription) TableName() string {
	return "workspace_subscriptions"
}

// BillingTransaction records a Paystack checkout attempt or charge for a workspace.
type BillingTransaction struct {
	model.Model

	ID                    int64                    `json:"id"`
	TeamID                int64                    `json:"team_id"`
	UserID                *int64                   `json:"user_id"`
	Reference             string                   `json:"reference"`
	Plan                  string                   `json:"plan"`
	BillingInterval       string                   `json:"billing_interval"`
	AmountMinor           int64                    `json:"amount_minor"`
	Currency              string                   `json:"currency" db:",default"`
	Status                string                   `json:"status"`
	PaystackAccessCode    *string                  `json:"paystack_access_code"`
	PaystackTransactionID *string                  `json:"paystack_transaction_id"`
	PaidAt                *time.Time               `json:"paid_at"`
	Metadata              *db.JSON[map[string]any] `json:"metadata"`
	CreatedAt             time.Time                `json:"created_at"`
	UpdatedAt             time.Time                `json:"updated_at"`

	Team *Team `json:"team,omitzero" model:"belongs_to"`
	User *User `json:"user,omitzero" model:"belongs_to"`
}

// TableName returns the database table name for BillingTransaction.
func (BillingTransaction) TableName() string {
	return "billing_transactions"
}

// BillingWebhookEvent tracks processed Paystack webhook deliveries for idempotency.
type BillingWebhookEvent struct {
	model.Model

	ID          int64                   `json:"id"`
	EventKey    string                  `json:"event_key"`
	EventType   string                  `json:"event_type"`
	Reference   *string                 `json:"reference"`
	Payload     db.JSON[map[string]any] `json:"payload"`
	ProcessedAt *time.Time              `json:"processed_at"`
	CreatedAt   time.Time               `json:"created_at"`
	UpdatedAt   time.Time               `json:"updated_at"`
}

// TableName returns the database table name for BillingWebhookEvent.
func (BillingWebhookEvent) TableName() string {
	return "billing_webhook_events"
}

// BillingSubscriptionCleanup tracks superseded Paystack subscriptions pending disablement retry.
type BillingSubscriptionCleanup struct {
	model.Model

	ID                       int64      `json:"id"`
	TeamID                   int64      `json:"team_id"`
	PaystackSubscriptionCode string     `json:"paystack_subscription_code"`
	PaystackEmailToken       string     `json:"paystack_email_token"`
	Attempts                 int        `json:"attempts"`
	LastError                *string    `json:"last_error"`
	LastAttemptedAt          *time.Time `json:"last_attempted_at"`
	CompletedAt              *time.Time `json:"completed_at"`
	CreatedAt                time.Time  `json:"created_at"`
	UpdatedAt                time.Time  `json:"updated_at"`

	Team *Team `json:"team,omitzero" model:"belongs_to"`
}

// TableName returns the database table name for BillingSubscriptionCleanup.
func (BillingSubscriptionCleanup) TableName() string {
	return "billing_subscription_cleanups"
}
