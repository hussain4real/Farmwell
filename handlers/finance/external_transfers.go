package finance

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	finactions "app/actions/finance"
	"app/enums"
	"app/support"
)

// ExternalTransferIndex renders the external transfers listing page.
// Mirrors App\Http\Controllers\Finance\ExternalTransferController::index.
func ExternalTransferIndex(r *web.Request) *web.Response {
	user, team, errResp := resolveFinanceContext(r)
	if errResp != nil {
		return errResp
	}
	if errResp := requireFinancePermission(r, user, team, enums.TeamPermissionViewFinance); errResp != nil {
		return errResp
	}

	props, err := finactions.ExternalTransfersPageData(r, *team, user)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("finance/ExternalTransfers", props)
}

// ExternalTransferStore validates and records an external transfer with optional proof attachment.
// Mirrors App\Http\Controllers\Finance\ExternalTransferController::store.
func ExternalTransferStore(r *web.Request) *web.Response {
	user, team, errResp := resolveFinanceContext(r)
	if errResp != nil {
		return errResp
	}
	if errResp := requireFinancePermission(r, user, team, enums.TeamPermissionManageFinance); errResp != nil {
		return errResp
	}

	in, err := parseRequestInput(r)
	if err != nil {
		return handleFinanceError(err)
	}

	errs := make(map[string]string)
	farmID, farmOK := validateScopedRequiredID(r, in, errs, "farm_id", "farms", team.ID, nil)

	var farmExtra map[string]any
	if farmOK {
		farmExtra = map[string]any{"farm_id": farmID}
	}

	cycleID := validateScopedOptionalID(r, in, errs, "production_cycle_id", "production_cycles", team.ID, farmExtra)
	budgetID := validateScopedOptionalID(r, in, errs, "budget_id", "budgets", team.ID, farmExtra)
	fundingPhaseID := validateScopedOptionalID(r, in, errs, "funding_phase_id", "funding_phases", team.ID, farmExtra)
	agreementID := validateScopedOptionalID(r, in, errs, "investor_agreement_id", "investor_agreements", team.ID, farmExtra)
	expenseID := validateScopedOptionalID(r, in, errs, "expense_id", "expenses", team.ID, farmExtra)

	direction := in.trimmedString("direction")
	if !enums.ExternalTransferDirection(direction).Valid() {
		errs["direction"] = "The selected direction is invalid."
	}

	transferType := in.trimmedString("transfer_type")
	if transferType == "" {
		errs["transfer_type"] = "The transfer type field is required."
	} else if len(transferType) > 255 {
		errs["transfer_type"] = "The transfer type must not be greater than 255 characters."
	}

	status := enums.ExternalTransferStatusRecorded.String()
	if in.has("status") {
		rawStatus := in.trimmedString("status")
		if rawStatus == "" || !enums.ExternalTransferStatus(rawStatus).Valid() {
			errs["status"] = "The selected status is invalid."
		} else {
			status = rawStatus
		}
	}

	visibility := enums.InvestorVisibilityStatusPrivate.String()
	if in.has("investor_visibility_status") {
		rawVis := in.trimmedString("investor_visibility_status")
		if rawVis == "" || !enums.InvestorVisibilityStatus(rawVis).Valid() {
			errs["investor_visibility_status"] = "The selected investor visibility status is invalid."
		} else {
			visibility = rawVis
		}
	}

	counterparty := in.optionalString("counterparty_name")
	if counterparty != nil && len(*counterparty) > 255 {
		errs["counterparty_name"] = "The counterparty name must not be greater than 255 characters."
	}

	reference := in.optionalString("reference")
	if reference != nil && len(*reference) > 255 {
		errs["reference"] = "The reference must not be greater than 255 characters."
	}

	amountMinor, err := parseMoneyMinor(in.string("amount"), false)
	if err != nil {
		errs["amount"] = "The amount must be a valid amount with up to two decimal places."
	}

	transferredOn, err := parseStrictDate(in.string("transferred_on"))
	if err != nil {
		errs["transferred_on"] = "The transferred date must be a valid date."
	}

	notes := in.optionalString("notes")
	if notes != nil && len(*notes) > 4000 {
		errs["notes"] = "The notes must not be greater than 4000 characters."
	}

	proofCaption := in.optionalString("proof_caption")
	if proofCaption != nil && len(*proofCaption) > 255 {
		errs["proof_caption"] = "The proof caption must not be greater than 255 characters."
	}

	proof := in.firstFile("proof")
	if proof != nil {
		if verr := finactions.ValidateEvidenceFiles("proof", []*web.Upload{proof}); verr != nil {
			for k, v := range verr.Fields {
				errs[k] = v
			}
		}
	}

	if len(errs) > 0 {
		return invalidMap(errs)
	}

	if _, err := finactions.RecordExternalTransfer(r, *team, *user, finactions.RecordExternalTransferInput{
		FarmID:                   farmID,
		ProductionCycleID:        cycleID,
		BudgetID:                 budgetID,
		FundingPhaseID:           fundingPhaseID,
		ExpenseID:                expenseID,
		InvestorAgreementID:      agreementID,
		Direction:                direction,
		TransferType:             transferType,
		Status:                   status,
		InvestorVisibilityStatus: visibility,
		CounterpartyName:         counterparty,
		Reference:                reference,
		AmountMinor:              amountMinor,
		TransferredOn:            transferredOn,
		Notes:                    notes,
		ProofCaption:             proofCaption,
		Proof:                    proof,
	}); err != nil {
		return handleFinanceError(err)
	}

	support.SuccessToast("External transfer recorded.").Flash(r)
	return redirectFinance(team.Slug, "finance/external-transfers")
}
