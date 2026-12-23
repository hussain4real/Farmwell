package finance

import (
	"net/http"
	"strings"
	"unicode/utf8"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	finactions "app/actions/finance"
	"app/enums"
	"app/models"
	"app/support"
)

// ExpenseIndex renders the expenses page with optional search filtering.
// Mirrors App\Http\Controllers\Finance\ExpenseController::index.
func ExpenseIndex(r *web.Request) *web.Response {
	user, team, errResp := resolveFinanceContext(r)
	if errResp != nil {
		return errResp
	}
	if errResp := requireFinancePermission(r, user, team, enums.TeamPermissionViewFinance); errResp != nil {
		return errResp
	}

	search := strings.TrimSpace(r.URL.Query().Get("search"))
	if utf8.RuneCountInString(search) > 200 {
		runes := []rune(search)
		search = string(runes[:200])
	}

	props, err := finactions.ExpensesPageData(r, *team, user, search)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("finance/Expenses", props)
}

// ExpenseStore validates and records a new expense with optional receipts.
// Mirrors App\Http\Controllers\Finance\ExpenseController::store.
func ExpenseStore(r *web.Request) *web.Response {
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

	var budgetLineExtra map[string]any
	if budgetID != nil {
		budgetLineExtra = map[string]any{"budget_id": *budgetID}
	}
	budgetLineID := validateScopedOptionalID(r, in, errs, "budget_line_id", "budget_lines", team.ID, budgetLineExtra)
	fundingPhaseID := validateScopedOptionalID(r, in, errs, "funding_phase_id", "funding_phases", team.ID, farmExtra)
	agreementID := validateScopedOptionalID(r, in, errs, "investor_agreement_id", "investor_agreements", team.ID, farmExtra)
	categoryID, catOK := validateScopedRequiredID(r, in, errs, "expense_category_id", "expense_categories", team.ID, nil)
	activityID := validateScopedOptionalID(r, in, errs, "farm_activity_id", "farm_activities", team.ID, farmExtra)

	incurredOn, err := parseStrictDate(in.string("incurred_on"))
	if err != nil {
		errs["incurred_on"] = "The incurred on date must be a valid date."
	}

	vendor := in.optionalString("vendor")
	if vendor != nil && len(*vendor) > 255 {
		errs["vendor"] = "The vendor must not be greater than 255 characters."
	}

	paymentMethod := in.optionalString("payment_method")
	if paymentMethod != nil && len(*paymentMethod) > 255 {
		errs["payment_method"] = "The payment method must not be greater than 255 characters."
	}

	description := in.trimmedString("description")
	if description == "" {
		errs["description"] = "The description field is required."
	} else if len(description) > 4000 {
		errs["description"] = "The description must not be greater than 4000 characters."
	}

	amountMinor, err := parseMoneyMinor(in.string("amount"), false)
	if err != nil {
		errs["amount"] = "The amount must be a valid amount with up to two decimal places."
	}

	status := enums.ExpenseStatusApproved.String()
	if in.has("status") {
		rawStatus := in.trimmedString("status")
		if rawStatus == "" || !enums.ExpenseStatus(rawStatus).Valid() {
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

	notes := in.optionalString("notes")
	if notes != nil && len(*notes) > 4000 {
		errs["notes"] = "The notes must not be greater than 4000 characters."
	}

	receiptCaption := in.optionalString("receipt_caption")
	if receiptCaption != nil && len(*receiptCaption) > 255 {
		errs["receipt_caption"] = "The receipt caption must not be greater than 255 characters."
	}

	receipts := in.fileList("receipts")
	if verr := finactions.ValidateEvidenceFiles("receipts", receipts); verr != nil {
		for k, v := range verr.Fields {
			errs[k] = v
		}
	}

	// Cross-field consistency checks matching StoreExpenseRequest::after().
	scopeClear := errs["farm_id"] == "" &&
		errs["production_cycle_id"] == "" &&
		errs["budget_id"] == "" &&
		errs["budget_line_id"] == "" &&
		errs["funding_phase_id"] == "" &&
		errs["expense_category_id"] == "" &&
		farmOK && catOK

	if scopeClear {
		if budgetID != nil {
			budget, err := model.Query[models.Budget]().WhereEq("team_id", team.ID).WhereEq("id", *budgetID).First(r)
			if err != nil {
				return handleFinanceError(err)
			}
			if budget.FarmID != farmID || (budget.ProductionCycleID != nil && !sameOptionalID(budget.ProductionCycleID, cycleID)) {
				errs["budget_id"] = "The budget must belong to the expense farm and production cycle."
			}
		}

		if budgetLineID != nil {
			line, err := model.Query[models.BudgetLine]().WhereEq("team_id", team.ID).WhereEq("id", *budgetLineID).First(r)
			if err != nil {
				return handleFinanceError(err)
			}
			if line.FarmID != farmID ||
				budgetID == nil ||
				line.BudgetID != *budgetID ||
				(line.ProductionCycleID != nil && !sameOptionalID(line.ProductionCycleID, cycleID)) ||
				(line.ExpenseCategoryID != nil && *line.ExpenseCategoryID != categoryID) {
				errs["budget_line_id"] = "The budget line must match the selected budget, category, farm, and production cycle."
			}
		}

		if fundingPhaseID != nil {
			phase, err := model.Query[models.FundingPhase]().WhereEq("team_id", team.ID).WhereEq("id", *fundingPhaseID).First(r)
			if err != nil {
				return handleFinanceError(err)
			}
			if phase.FarmID != farmID ||
				(phase.ProductionCycleID != nil && !sameOptionalID(phase.ProductionCycleID, cycleID)) ||
				(phase.BudgetID != nil && !sameOptionalID(phase.BudgetID, budgetID)) {
				errs["funding_phase_id"] = "The funding phase must match the selected budget, farm, and production cycle."
			}
		}
	}

	if len(errs) > 0 {
		return invalidMap(errs)
	}

	if _, err := finactions.RecordExpense(r, *team, *user, finactions.RecordExpenseInput{
		FarmID:                   farmID,
		ProductionCycleID:        cycleID,
		BudgetID:                 budgetID,
		BudgetLineID:             budgetLineID,
		FundingPhaseID:           fundingPhaseID,
		InvestorAgreementID:      agreementID,
		ExpenseCategoryID:        categoryID,
		FarmActivityID:           activityID,
		IncurredOn:               incurredOn,
		Vendor:                   vendor,
		PaymentMethod:            paymentMethod,
		Description:              description,
		AmountMinor:              amountMinor,
		Status:                   status,
		InvestorVisibilityStatus: visibility,
		Notes:                    notes,
		ReceiptCaption:           receiptCaption,
		Receipts:                 receipts,
	}); err != nil {
		return handleFinanceError(err)
	}

	support.SuccessToast("Expense recorded.").Flash(r)
	return redirectFinance(team.Slug, "finance/expenses")
}

// ExpenseUpdate records an audited correction to an expense.
// Mirrors App\Http\Controllers\Finance\ExpenseController::update.
func ExpenseUpdate(r *web.Request) *web.Response {
	user, team, errResp := resolveFinanceContext(r)
	if errResp != nil {
		return errResp
	}
	if errResp := requireFinancePermission(r, user, team, enums.TeamPermissionManageFinance); errResp != nil {
		return errResp
	}

	expenseID, err := r.PathInt("expense")
	if err != nil || expenseID <= 0 {
		return web.Abort(http.StatusNotFound)
	}

	in, err := parseRequestInput(r)
	if err != nil {
		return handleFinanceError(err)
	}

	errs := make(map[string]string)
	input := finactions.CorrectExpenseInput{}

	reason := in.trimmedString("reason")
	if reason == "" {
		errs["reason"] = "The reason field is required."
	} else if len(reason) > 2000 {
		errs["reason"] = "The reason must not be greater than 2000 characters."
	} else {
		input.Reason = reason
	}

	if in.has("amount") {
		minor, err := parseMoneyMinor(in.string("amount"), false)
		if err != nil {
			errs["amount"] = "The amount must be a valid amount with up to two decimal places."
		} else {
			input.AmountMinor = &minor
		}
	}

	if in.has("description") {
		desc := in.trimmedString("description")
		if desc == "" {
			errs["description"] = "The description field is required."
		} else if len(desc) > 4000 {
			errs["description"] = "The description must not be greater than 4000 characters."
		} else {
			input.Description = &desc
		}
	}

	if in.has("incurred_on") {
		d, err := parseStrictDate(in.string("incurred_on"))
		if err != nil {
			errs["incurred_on"] = "The incurred on date must be in YYYY-MM-DD format."
		} else {
			input.IncurredOn = &d
		}
	}

	if in.has("vendor") {
		input.HasVendor = true
		v := in.optionalString("vendor")
		if v != nil && len(*v) > 255 {
			errs["vendor"] = "The vendor must not be greater than 255 characters."
		} else {
			input.Vendor = v
		}
	}

	if in.has("payment_method") {
		input.HasPaymentMethod = true
		pm := in.optionalString("payment_method")
		if pm != nil && len(*pm) > 255 {
			errs["payment_method"] = "The payment method must not be greater than 255 characters."
		} else {
			input.PaymentMethod = pm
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

	if _, err := finactions.CorrectExpense(r, *team, *user, expenseID, input); err != nil {
		return handleFinanceError(err)
	}

	support.SuccessToast("Expense correction saved.").Flash(r)
	return web.Back()
}

// ExpenseApplySuggestedCategory updates an expense's category from AI receipt verification.
// Mirrors App\Http\Controllers\Finance\ExpenseController::applySuggestedCategory.
func ExpenseApplySuggestedCategory(r *web.Request) *web.Response {
	user, team, errResp := resolveFinanceContext(r)
	if errResp != nil {
		return errResp
	}
	if errResp := requireFinancePermission(r, user, team, enums.TeamPermissionManageFinance); errResp != nil {
		return errResp
	}

	expenseID, err := r.PathInt("expense")
	if err != nil || expenseID <= 0 {
		return web.Abort(http.StatusNotFound)
	}

	exists, err := scopedExists(r, "expenses", expenseID, team.ID, nil)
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
	catID, _ := validateScopedRequiredID(r, in, errs, "expense_category_id", "expense_categories", team.ID, nil)
	if len(errs) > 0 {
		return invalidMap(errs)
	}

	if _, err := finactions.ApplySuggestedCategory(r, *team, *user, expenseID, catID); err != nil {
		return handleFinanceError(err)
	}

	support.SuccessToast("Suggested expense category applied.").Flash(r)
	return web.Back()
}

func sameOptionalID(a, b *int64) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}
