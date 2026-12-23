package finance

import (
	"fmt"
	"net/http"
	"strconv"

	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	finactions "app/actions/finance"
	"app/enums"
	"app/models"
	"app/support"
)

const maxBudgetLinesPerRequest = 20

// BudgetIndex renders the budgets listing page.
func BudgetIndex(r *web.Request) *web.Response {
	user, team, errResp := resolveFinanceContext(r)
	if errResp != nil {
		return errResp
	}
	if errResp := requireFinancePermission(r, user, team, enums.TeamPermissionViewFinance); errResp != nil {
		return errResp
	}

	props, err := finactions.BudgetsPageData(r, *team, user)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("finance/Budgets", props)
}

// BudgetStore creates a new budget and optional initial lines.
func BudgetStore(r *web.Request) *web.Response {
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
	farmID, _ := validateScopedRequiredID(r, in, errs, "farm_id", "farms", team.ID, nil)

	var cycleExtra map[string]any
	if farmID > 0 {
		cycleExtra = map[string]any{"farm_id": farmID}
	}
	cycleID := validateScopedOptionalID(r, in, errs, "production_cycle_id", "production_cycles", team.ID, cycleExtra)

	name := in.trimmedString("name")
	if name == "" {
		errs["name"] = "The name field is required."
	} else if len(name) > 255 {
		errs["name"] = "The name must not be greater than 255 characters."
	}

	status := enums.BudgetStatusDraft.String()
	if in.has("status") {
		rawStatus := in.trimmedString("status")
		if rawStatus == "" || !enums.BudgetStatus(rawStatus).Valid() {
			errs["status"] = "The selected status is invalid."
		} else {
			status = rawStatus
		}
	}

	var startDate *date.Date
	if in.filled("period_start_on") {
		d, err := parseStrictDate(in.string("period_start_on"))
		if err != nil {
			errs["period_start_on"] = "The period start date must be a valid date."
		} else {
			startDate = &d
		}
	}

	var endDate *date.Date
	if in.filled("period_end_on") {
		d, err := parseStrictDate(in.string("period_end_on"))
		if err != nil {
			errs["period_end_on"] = "The period end date must be a valid date."
		} else {
			endDate = &d
			if startDate != nil && d.Before(*startDate) {
				errs["period_end_on"] = "The end date must be on or after the start date."
			}
		}
	}

	notes := in.optionalString("notes")
	if notes != nil && len(*notes) > 4000 {
		errs["notes"] = "The notes must not be greater than 4000 characters."
	}

	rawLines, linesValid := in.sliceMaps("lines")
	if !linesValid {
		errs["lines"] = "The lines field must be an array."
	} else if len(rawLines) > maxBudgetLinesPerRequest {
		errs["lines"] = fmt.Sprintf("You may add at most %d lines.", maxBudgetLinesPerRequest)
	}

	lines := make([]finactions.CreateBudgetLineInput, 0, len(rawLines))
	for i, item := range rawLines {
		prefix := fmt.Sprintf("lines.%d.", i)
		desc := mapFieldString(item, "description")
		if desc == "" {
			errs[prefix+"description"] = "The description field is required."
		} else if len(desc) > 255 {
			errs[prefix+"description"] = "The description must not be greater than 255 characters."
		}

		amountStr := mapFieldString(item, "planned_amount")
		minor, err := parseMoneyMinor(amountStr, false)
		if err != nil {
			errs[prefix+"planned_amount"] = "The planned amount must be a valid amount with up to two decimal places."
		}

		var catID *int64
		if catStr := mapFieldString(item, "expense_category_id"); catStr != "" {
			parsed, err := strconv.ParseInt(catStr, 10, 64)
			if err != nil || parsed <= 0 {
				errs[prefix+"expense_category_id"] = "The selected expense category is invalid."
			} else {
				ok, err := scopedExists(r, "expense_categories", parsed, team.ID, nil)
				if err != nil || !ok {
					errs[prefix+"expense_category_id"] = "The selected expense category is invalid."
				} else {
					catID = &parsed
				}
			}
		}

		var sortOrder *int64
		if soStr := mapFieldString(item, "sort_order"); soStr != "" {
			parsed, err := strconv.ParseInt(soStr, 10, 64)
			if err != nil || parsed < 0 || parsed > 500 {
				errs[prefix+"sort_order"] = "The sort order must be between 0 and 500."
			} else {
				sortOrder = &parsed
			}
		}

		lines = append(lines, finactions.CreateBudgetLineInput{
			ExpenseCategoryID:  catID,
			Description:        desc,
			HasDescription:     true,
			PlannedAmountMinor: minor,
			SortOrder:          sortOrder,
		})
	}

	if len(errs) > 0 {
		return invalidMap(errs)
	}

	if _, err := finactions.CreateBudget(r, *team, *user, finactions.CreateBudgetInput{
		FarmID:            farmID,
		ProductionCycleID: cycleID,
		Name:              name,
		Status:            status,
		PeriodStartOn:     startDate,
		PeriodEndOn:       endDate,
		Notes:             notes,
		Lines:             lines,
	}); err != nil {
		return handleFinanceError(err)
	}

	support.SuccessToast("Budget created.").Flash(r)
	return redirectFinance(team.Slug, "finance/budgets")
}

// BudgetUpdate updates an existing budget belonging to the current team.
func BudgetUpdate(r *web.Request) *web.Response {
	user, team, errResp := resolveFinanceContext(r)
	if errResp != nil {
		return errResp
	}
	if errResp := requireFinancePermission(r, user, team, enums.TeamPermissionManageFinance); errResp != nil {
		return errResp
	}

	budgetID, err := r.PathInt("budget")
	if err != nil || budgetID <= 0 {
		return web.Abort(http.StatusNotFound)
	}

	in, err := parseRequestInput(r)
	if err != nil {
		return handleFinanceError(err)
	}

	errs := make(map[string]string)
	input := finactions.UpdateBudgetInput{}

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

	if in.has("status") {
		rawStatus := in.trimmedString("status")
		if rawStatus == "" || !enums.BudgetStatus(rawStatus).Valid() {
			errs["status"] = "The selected status is invalid."
		} else {
			input.Status = &rawStatus
		}
	}

	if in.has("period_start_on") {
		input.HasPeriodStartOn = true
		if in.filled("period_start_on") {
			d, err := parseStrictDate(in.string("period_start_on"))
			if err != nil {
				errs["period_start_on"] = "The period start date must be in YYYY-MM-DD format."
			} else {
				input.PeriodStartOn = &d
			}
		}
	}

	if in.has("period_end_on") {
		input.HasPeriodEndOn = true
		if in.filled("period_end_on") {
			d, err := parseStrictDate(in.string("period_end_on"))
			if err != nil {
				errs["period_end_on"] = "The period end date must be in YYYY-MM-DD format."
			} else {
				input.PeriodEndOn = &d
			}
		}
	}

	if in.has("notes") {
		input.HasNotes = true
		notes := in.optionalString("notes")
		if notes != nil && len(*notes) > 4000 {
			errs["notes"] = "The notes must not be greater than 4000 characters."
		} else {
			input.Notes = notes
		}
	}

	if len(errs) > 0 {
		return invalidMap(errs)
	}

	if _, err := finactions.UpdateBudget(r, *team, *user, budgetID, input); err != nil {
		return handleFinanceError(err)
	}

	support.SuccessToast("Budget updated.").Flash(r)
	return redirectFinance(team.Slug, "finance/budgets")
}

// BudgetLineStore appends a line item to a team-scoped budget.
func BudgetLineStore(r *web.Request) *web.Response {
	user, team, errResp := resolveFinanceContext(r)
	if errResp != nil {
		return errResp
	}
	if errResp := requireFinancePermission(r, user, team, enums.TeamPermissionManageFinance); errResp != nil {
		return errResp
	}

	budgetID, err := r.PathInt("budget")
	if err != nil || budgetID <= 0 {
		return web.Abort(http.StatusNotFound)
	}
	budget, err := model.Query[models.Budget]().WhereEq("team_id", team.ID).WhereEq("id", budgetID).First(r)
	if err != nil {
		return handleFinanceError(err)
	}

	input, errs := parseBudgetLineInput(r, team.ID, true)
	if len(errs) > 0 {
		return invalidMap(errs)
	}

	if _, err := finactions.CreateBudgetLine(r, *team, *user, budget, input); err != nil {
		return handleFinanceError(err)
	}

	support.SuccessToast("Budget line added.").Flash(r)
	return redirectFinance(team.Slug, "finance/budgets")
}

// BudgetLineUpdate updates a line item on a team-scoped budget and reconciles overrun approvals.
func BudgetLineUpdate(r *web.Request) *web.Response {
	user, team, errResp := resolveFinanceContext(r)
	if errResp != nil {
		return errResp
	}
	if errResp := requireFinancePermission(r, user, team, enums.TeamPermissionManageFinance); errResp != nil {
		return errResp
	}

	budgetID, err := r.PathInt("budget")
	if err != nil || budgetID <= 0 {
		return web.Abort(http.StatusNotFound)
	}
	lineID, err := r.PathInt("line")
	if err != nil || lineID <= 0 {
		return web.Abort(http.StatusNotFound)
	}

	budget, err := model.Query[models.Budget]().WhereEq("team_id", team.ID).WhereEq("id", budgetID).First(r)
	if err != nil {
		return handleFinanceError(err)
	}

	input, errs := parseBudgetLineInput(r, team.ID, true)
	if len(errs) > 0 {
		return invalidMap(errs)
	}

	if _, err := finactions.UpdateBudgetLine(r, *team, *user, budget, lineID, input); err != nil {
		return handleFinanceError(err)
	}

	support.SuccessToast("Budget line updated.").Flash(r)
	return redirectFinance(team.Slug, "finance/budgets")
}

func parseBudgetLineInput(r *web.Request, teamID int64, requireDesc bool) (finactions.CreateBudgetLineInput, map[string]string) {
	in, err := parseRequestInput(r)
	if err != nil {
		return finactions.CreateBudgetLineInput{}, map[string]string{"body": err.Error()}
	}

	errs := make(map[string]string)
	catID := validateScopedOptionalID(r, in, errs, "expense_category_id", "expense_categories", teamID, nil)

	desc := in.trimmedString("description")
	hasDesc := in.has("description") || requireDesc
	if hasDesc {
		if desc == "" {
			errs["description"] = "The description field is required."
		} else if len(desc) > 255 {
			errs["description"] = "The description must not be greater than 255 characters."
		}
	}

	minor, err := parseMoneyMinor(in.string("planned_amount"), false)
	if err != nil {
		errs["planned_amount"] = "The planned amount must be a valid amount with up to two decimal places."
	}

	var sortOrder *int64
	if in.has("sort_order") {
		parsed, present, err := in.int64("sort_order")
		if !present || err != nil || parsed < 0 || parsed > 500 {
			errs["sort_order"] = "The sort order must be an integer between 0 and 500."
		} else {
			sortOrder = &parsed
		}
	}

	return finactions.CreateBudgetLineInput{
		ExpenseCategoryID:  catID,
		Description:        desc,
		HasDescription:     hasDesc,
		PlannedAmountMinor: minor,
		SortOrder:          sortOrder,
	}, errs
}
