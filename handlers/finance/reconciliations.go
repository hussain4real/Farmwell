package finance

import (
	"net/http"
	"time"

	"go.laravel.com/web"

	finactions "app/actions/finance"
	"app/enums"
	"app/support"
)

// TransferReconciliationStore records a reconciliation entry against a team-scoped external transfer.
// Mirrors App\Http\Controllers\Finance\TransferReconciliationController::store.
func TransferReconciliationStore(r *web.Request) *web.Response {
	user, team, errResp := resolveFinanceContext(r)
	if errResp != nil {
		return errResp
	}
	if errResp := requireFinancePermission(r, user, team, enums.TeamPermissionManageFinance); errResp != nil {
		return errResp
	}

	transferID, err := r.PathInt("external_transfer")
	if err != nil || transferID <= 0 {
		return web.Abort(http.StatusNotFound)
	}

	exists, err := scopedExists(r, "external_transfers", transferID, team.ID, nil)
	if err != nil {
		return web.Fail(err)
	}
	if !exists {
		return web.Abort(http.StatusNotFound)
	}

	in, err := parseRequestInput(r)
	if err != nil {
		return handleFinanceError(err)
	}

	errs := make(map[string]string)
	status := in.trimmedString("status")
	if !enums.TransferReconciliationStatus(status).Valid() {
		errs["status"] = "The selected reconciliation status is invalid."
	}

	amountMinor, err := parseMoneyMinor(in.string("reconciled_amount"), false)
	if err != nil {
		errs["reconciled_amount"] = "The reconciled amount must be a valid amount with up to two decimal places."
	}

	var reconciledAt *time.Time
	if in.filled("reconciled_at") {
		parsed, err := parseDateTimeInput(in.string("reconciled_at"))
		if err != nil {
			errs["reconciled_at"] = "The reconciled at field must be a valid date."
		} else {
			reconciledAt = &parsed
		}
	}

	notes := in.optionalString("notes")
	if notes != nil && len(*notes) > 4000 {
		errs["notes"] = "The notes must not be greater than 4000 characters."
	}

	if len(errs) > 0 {
		return invalidMap(errs)
	}

	if _, err := finactions.ReconcileExternalTransfer(r, *team, *user, transferID, finactions.ReconcileExternalTransferInput{
		Status:                status,
		ReconciledAmountMinor: amountMinor,
		ReconciledAt:          reconciledAt,
		Notes:                 notes,
	}); err != nil {
		return handleFinanceError(err)
	}

	support.SuccessToast("Transfer reconciled.").Flash(r)
	return redirectFinance(team.Slug, "finance/external-transfers")
}
