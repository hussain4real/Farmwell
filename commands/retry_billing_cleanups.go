package commands

import (
	"context"

	"go.laravel.com/console"

	billingactions "app/actions/billing"
)

// RetryBillingCleanups correlates pending subscription.create webhooks and retries superseded Paystack disables.
type RetryBillingCleanups struct{}

func (*RetryBillingCleanups) Name() string { return "farmwell:retry-billing-cleanups" }
func (*RetryBillingCleanups) Description() string {
	return "Correlate pending Paystack subscription.create events and retry disabling superseded subscriptions"
}

func (*RetryBillingCleanups) Run(ctx context.Context, c *console.Console) error {
	linked, err := billingactions.ReconcilePendingSubscriptionCreates(ctx)
	if err != nil {
		return err
	}
	cleaned, err := billingactions.RetryPendingSubscriptionCleanups(ctx)
	if err != nil {
		return err
	}

	c.Successf("Billing cleanup pass finished: %d linked subscription(s), %d superseded subscription(s) disabled.", linked, cleaned)
	return nil
}
