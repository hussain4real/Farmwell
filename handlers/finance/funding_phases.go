package finance

import (
	"net/http"

	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	finactions "app/actions/finance"
	"app/enums"
	"app/support"
)

// FundingPhaseIndex renders the funding phases listing page.
// Mirrors App\Http\Controllers\Finance\FundingPhaseController::index.
func FundingPhaseIndex(r *web.Request) *web.Response {
	user, team, errResp := resolveFinanceContext(r)
	if errResp != nil {
		return errResp
	}
	if errResp := requireFinancePermission(r, user, team, enums.TeamPermissionViewFinance); errResp != nil {
		return errResp
	}

	props, err := finactions.FundingPhasesPageData(r, *team, user)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("finance/FundingPhases", props)
}

// FundingPhaseStore creates a funding phase and optionally triggers an investor approval request.
// Mirrors App\Http\Controllers\Finance\FundingPhaseController::store.
func FundingPhaseStore(r *web.Request) *web.Response {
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
	agreementID := validateScopedOptionalID(r, in, errs, "investor_agreement_id", "investor_agreements", team.ID, farmExtra)

	name := in.trimmedString("name")
	if name == "" {
		errs["name"] = "The name field is required."
	} else if len(name) > 255 {
		errs["name"] = "The name must not be greater than 255 characters."
	}

	milestone := in.optionalString("milestone")
	if milestone != nil && len(*milestone) > 255 {
		errs["milestone"] = "The milestone must not be greater than 255 characters."
	}

	status := enums.FundingPhaseStatusDraft.String()
	if in.has("status") {
		rawStatus := in.trimmedString("status")
		if rawStatus == "" || !enums.FundingPhaseStatus(rawStatus).Valid() {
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

	plannedMinor := parseOptionalMoney(in, errs, "planned_amount")
	requestedMinor := parseOptionalMoney(in, errs, "requested_amount")
	approvedMinor := parseOptionalMoney(in, errs, "approved_amount")
	releasedMinor := parseOptionalMoney(in, errs, "externally_released_amount")

	var expectedOn *date.Date
	if in.filled("expected_on") {
		d, err := parseStrictDate(in.string("expected_on"))
		if err != nil {
			errs["expected_on"] = "The expected date must be a valid date."
		} else {
			expectedOn = &d
		}
	}

	var releasedOn *date.Date
	if in.filled("released_on") {
		d, err := parseStrictDate(in.string("released_on"))
		if err != nil {
			errs["released_on"] = "The released date must be a valid date."
		} else {
			releasedOn = &d
		}
	}

	notes := in.optionalString("notes")
	if notes != nil && len(*notes) > 4000 {
		errs["notes"] = "The notes must not be greater than 4000 characters."
	}

	evidence := in.fileList("milestone_evidence")
	if verr := finactions.ValidateEvidenceFiles("milestone_evidence", evidence); verr != nil {
		for k, v := range verr.Fields {
			errs[k] = v
		}
	}

	// StoreFundingPhaseRequest::after() guard.
	if agreementID != nil {
		if status != enums.FundingPhaseStatusRequested.String() ||
			requestedMinor <= 0 ||
			approvedMinor > 0 ||
			releasedMinor > 0 ||
			releasedOn != nil {
			errs["status"] = "Create an investor funding request before recording approval or release."
		}
	}

	if len(errs) > 0 {
		return invalidMap(errs)
	}

	if _, err := finactions.CreateFundingPhase(r, *team, *user, finactions.CreateFundingPhaseInput{
		FarmID:                        farmID,
		ProductionCycleID:             cycleID,
		BudgetID:                      budgetID,
		InvestorAgreementID:           agreementID,
		Name:                          name,
		Milestone:                     milestone,
		Status:                        status,
		InvestorVisibilityStatus:      visibility,
		PlannedAmountMinor:            plannedMinor,
		RequestedAmountMinor:          requestedMinor,
		ApprovedAmountMinor:           approvedMinor,
		ExternallyReleasedAmountMinor: releasedMinor,
		ExpectedOn:                    expectedOn,
		ReleasedOn:                    releasedOn,
		Notes:                         notes,
		MilestoneEvidence:             evidence,
	}); err != nil {
		return handleFinanceError(err)
	}

	support.SuccessToast("Funding phase created.").Flash(r)
	return redirectFinance(team.Slug, "finance/funding-phases")
}

// FundingPhaseUpdate updates an editable funding request awaiting investor decision.
// Mirrors App\Http\Controllers\Finance\FundingPhaseController::update.
func FundingPhaseUpdate(r *web.Request) *web.Response {
	user, team, errResp := resolveFinanceContext(r)
	if errResp != nil {
		return errResp
	}
	if errResp := requireFinancePermission(r, user, team, enums.TeamPermissionManageFinance); errResp != nil {
		return errResp
	}

	phaseID, err := r.PathInt("funding_phase")
	if err != nil || phaseID <= 0 {
		return web.Abort(http.StatusNotFound)
	}

	in, err := parseRequestInput(r)
	if err != nil {
		return handleFinanceError(err)
	}

	errs := make(map[string]string)
	input := finactions.UpdateFundingRequestInput{}

	if in.has("name") {
		name := in.trimmedString("name")
		if name == "" {
			errs["name"] = "The name field is required."
		} else if len(name) > 255 {
			errs["name"] = "The name must not be greater than 255 characters."
		} else {
			input.Name = &name
		}
	}

	if in.has("requested_amount") {
		minor, err := parseMoneyMinor(in.string("requested_amount"), true)
		if err != nil {
			errs["requested_amount"] = "The requested amount must be a positive amount with up to two decimal places."
		} else {
			input.RequestedAmountMinor = &minor
		}
	}

	if in.has("milestone") {
		input.HasMilestone = true
		m := in.optionalString("milestone")
		if m != nil && len(*m) > 255 {
			errs["milestone"] = "The milestone must not be greater than 255 characters."
		} else {
			input.Milestone = m
		}
	}

	if in.has("expected_on") {
		input.HasExpectedOn = true
		if in.filled("expected_on") {
			d, err := parseStrictDate(in.string("expected_on"))
			if err != nil {
				errs["expected_on"] = "The expected date must be in YYYY-MM-DD format."
			} else {
				input.ExpectedOn = &d
			}
		}
	}

	if in.has("notes") {
		input.HasNotes = true
		n := in.optionalString("notes")
		if n != nil && len(*n) > 4000 {
			errs["notes"] = "The notes must not be greater than 4000 characters."
		} else {
			input.Notes = n
		}
	}

	if len(errs) > 0 {
		return invalidMap(errs)
	}

	if _, err := finactions.UpdateFundingRequest(r, *team, *user, phaseID, input); err != nil {
		return handleFinanceError(err)
	}

	support.SuccessToast("Funding request updated.").Flash(r)
	return web.Back()
}

// FundingPhaseSubmit submits a requested funding phase for investor approval with optional milestone evidence.
// Mirrors App\Http\Controllers\Finance\FundingPhaseController::submit.
func FundingPhaseSubmit(r *web.Request) *web.Response {
	user, team, errResp := resolveFinanceContext(r)
	if errResp != nil {
		return errResp
	}
	if errResp := requireFinancePermission(r, user, team, enums.TeamPermissionManageFinance); errResp != nil {
		return errResp
	}

	phaseID, err := r.PathInt("funding_phase")
	if err != nil || phaseID <= 0 {
		return web.Abort(http.StatusNotFound)
	}

	exists, err := scopedExists(r, "funding_phases", phaseID, team.ID, nil)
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

	evidence := in.fileList("milestone_evidence")
	if verr := finactions.ValidateEvidenceFiles("milestone_evidence", evidence); verr != nil {
		return invalidMap(verr.Fields)
	}

	if err := finactions.SubmitFundingRequest(r, *team, *user, phaseID, evidence); err != nil {
		return handleFinanceError(err)
	}

	return redirectFinance(team.Slug, "finance/funding-phases")
}

// FundingPhaseRelease records an externally released funding disbursement against an investor-approved phase.
// Mirrors App\Http\Controllers\Finance\FundingPhaseController::release.
func FundingPhaseRelease(r *web.Request) *web.Response {
	user, team, errResp := resolveFinanceContext(r)
	if errResp != nil {
		return errResp
	}
	if errResp := requireFinancePermission(r, user, team, enums.TeamPermissionManageFinance); errResp != nil {
		return errResp
	}

	phaseID, err := r.PathInt("funding_phase")
	if err != nil || phaseID <= 0 {
		return web.Abort(http.StatusNotFound)
	}

	exists, err := scopedExists(r, "funding_phases", phaseID, team.ID, nil)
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
	amountMinor, err := parseMoneyMinor(in.string("amount"), true)
	if err != nil {
		errs["amount"] = "The amount must be a positive amount with up to two decimal places."
	}

	releasedOn, err := parseStrictDate(in.string("released_on"))
	if err != nil {
		errs["released_on"] = "The released date must be a valid date."
	}

	if len(errs) > 0 {
		return invalidMap(errs)
	}

	if err := finactions.RecordFundingRelease(r, *team, *user, phaseID, amountMinor, releasedOn); err != nil {
		return handleFinanceError(err)
	}

	support.SuccessToast("Funding release recorded and agreement funding updated.").Flash(r)
	return redirectFinance(team.Slug, "finance/funding-phases")
}

func parseOptionalMoney(in *requestInput, errs map[string]string, field string) int64 {
	if !in.filled(field) {
		return 0
	}
	minor, err := parseMoneyMinor(in.string(field), false)
	if err != nil {
		errs[field] = "The " + field + " must be a valid amount with up to two decimal places."
		return 0
	}
	return minor
}
