package commands

import (
	"context"

	"go.laravel.com/console"

	billingactions "app/actions/billing"
)

// ReconcileWorkspaceSubscriptions sends trial reminders and downgrades expired trials or past-due subscriptions.
type ReconcileWorkspaceSubscriptions struct{}

func (*ReconcileWorkspaceSubscriptions) Name() string { return "farmwell:reconcile-subscriptions" }
func (*ReconcileWorkspaceSubscriptions) Description() string {
	return "Send trial reminder notifications and reconcile expired trials and past-due workspace subscriptions"
}

func (*ReconcileWorkspaceSubscriptions) Run(ctx context.Context, c *console.Console) error {
	res, err := billingactions.ReconcileSubscriptions(ctx)
	if err != nil {
		return err
	}

	c.Successf(
		"Reconciled %d trial(s): %d 14d reminder(s), %d 3d reminder(s), %d expired trial(s), %d expired subscription(s), %d superseded subscription(s) cleaned up.",
		res.TrialsChecked,
		res.Reminders14dSent,
		res.Reminders3dSent,
		res.ExpiredTrials,
		res.ExpiredSubscriptions,
		res.CleanedUpSubscriptions,
	)
	return nil
}
