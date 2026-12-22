package finance

import (
	"context"
	"strconv"
	"time"

	medialibrary "github.com/spatie/laravel-medialibrary-go"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"

	"app/enums"
	"app/middleware"
	"app/models"
	"app/policies"
	"app/support"
)

// FinanceSummary holds workspace finance KPI aggregates for a currency.
type FinanceSummary struct {
	Budgets           int    `json:"budgets"`
	FundingPhases     int    `json:"fundingPhases"`
	Expenses          int    `json:"expenses"`
	ExternalTransfers int    `json:"externalTransfers"`
	BudgetedMinor     int64  `json:"budgetedMinor"`
	SpentMinor        int64  `json:"spentMinor"`
	ReleasedMinor     int64  `json:"releasedMinor"`
	TransfersMinor    int64  `json:"transfersMinor"`
	Budgeted          string `json:"budgeted"`
	Spent             string `json:"spent"`
	Released          string `json:"released"`
	Transfers         string `json:"transfers"`
}

func isReadOnlyFinanceView(ctx context.Context, user *models.User, team models.Team) bool {
	if user == nil {
		return true
	}
	var role enums.PlatformRole
	if user.PlatformRole != nil {
		role = enums.PlatformRole(*user.PlatformRole)
	}
	return support.IsPlatformAccessActiveFor(ctx, role, user.ID, team.ID)
}

func financeOptions() map[string]any {
	return map[string]any{
		"budgetStatuses":                 enums.BudgetStatusOptions(),
		"fundingPhaseStatuses":           enums.FundingPhaseStatusOptions(),
		"expenseStatuses":                enums.ExpenseStatusOptions(),
		"externalTransferDirections":     enums.ExternalTransferDirectionOptions(),
		"externalTransferStatuses":       enums.ExternalTransferStatusOptions(),
		"transferReconciliationStatuses": enums.TransferReconciliationStatusOptions(),
		"investorVisibilityStatuses":     enums.InvestorVisibilityStatusOptions(),
	}
}

func computeSummary(ctx context.Context, team models.Team, currency string) (FinanceSummary, error) {
	budgetCount, err := model.Query[models.Budget]().WhereEq("team_id", team.ID).Count(ctx)
	if err != nil {
		return FinanceSummary{}, err
	}
	phaseCount, err := model.Query[models.FundingPhase]().WhereEq("team_id", team.ID).Count(ctx)
	if err != nil {
		return FinanceSummary{}, err
	}
	expenseCount, err := model.Query[models.Expense]().WhereEq("team_id", team.ID).Count(ctx)
	if err != nil {
		return FinanceSummary{}, err
	}
	transferCount, err := model.Query[models.ExternalTransfer]().WhereEq("team_id", team.ID).Count(ctx)
	if err != nil {
		return FinanceSummary{}, err
	}

	budgetedMinor, err := sumColumnMinor(ctx, "budget_lines", "planned_amount_minor", team.ID, currency, nil)
	if err != nil {
		return FinanceSummary{}, err
	}
	spentMinor, err := sumColumnMinor(ctx, "expenses", "amount_minor", team.ID, currency, enums.ExpenseStatusSpendableValues())
	if err != nil {
		return FinanceSummary{}, err
	}
	releasedMinor, err := sumColumnMinor(ctx, "funding_phases", "externally_released_amount_minor", team.ID, currency, nil)
	if err != nil {
		return FinanceSummary{}, err
	}
	transfersMinor, err := sumColumnMinor(ctx, "external_transfers", "amount_minor", team.ID, currency, nil)
	if err != nil {
		return FinanceSummary{}, err
	}

	return FinanceSummary{
		Budgets:           budgetCount,
		FundingPhases:     phaseCount,
		Expenses:          expenseCount,
		ExternalTransfers: transferCount,
		BudgetedMinor:     budgetedMinor,
		SpentMinor:        spentMinor,
		ReleasedMinor:     releasedMinor,
		TransfersMinor:    transfersMinor,
		Budgeted:          support.ToDecimal(budgetedMinor),
		Spent:             support.ToDecimal(spentMinor),
		Released:          support.ToDecimal(releasedMinor),
		Transfers:         support.ToDecimal(transfersMinor),
	}, nil
}

func sumColumnMinor(ctx context.Context, table, column string, teamID int64, currency string, statuses []string) (int64, error) {
	q := db.Table(table).
		SelectRaw("COALESCE(SUM("+column+"), 0) AS total").
		Where("team_id", "=", teamID).
		Where("currency", "=", currency)
	if len(statuses) > 0 {
		q = q.WhereIn("status", statuses)
	}
	var row struct {
		Total int64 `db:"total"`
	}
	if err := q.FirstInto(ctx, &row); err != nil {
		return 0, err
	}
	return row.Total, nil
}

// DashboardSummary mirrors BuildFinancePageData::dashboardSummary.
func DashboardSummary(ctx context.Context, team models.Team) (map[string]any, error) {
	currency, err := ResolveTeamFinanceCurrency(ctx, team)
	if err != nil {
		return nil, err
	}
	summary, err := computeSummary(ctx, team, currency)
	if err != nil {
		return nil, err
	}
	variance, err := CalculateBudgetVariance(ctx, team, nil, nil)
	if err != nil {
		return nil, err
	}
	carryForward, err := CalculateCarryForwardBalance(ctx, team, nil, nil)
	if err != nil {
		return nil, err
	}

	return map[string]any{
		"budgets":           summary.Budgets,
		"fundingPhases":     summary.FundingPhases,
		"expenses":          summary.Expenses,
		"externalTransfers": summary.ExternalTransfers,
		"budgetedMinor":     summary.BudgetedMinor,
		"spentMinor":        summary.SpentMinor,
		"releasedMinor":     summary.ReleasedMinor,
		"transfersMinor":    summary.TransfersMinor,
		"budgeted":          summary.Budgeted,
		"spent":             summary.Spent,
		"released":          summary.Released,
		"transfers":         summary.Transfers,
		"currency":          currency,
		"variance":          variance,
		"carryForward":      carryForward,
	}, nil
}

// DashboardPageData mirrors BuildFinancePageData::dashboard.
func DashboardPageData(ctx context.Context, team models.Team, user *models.User) (inertia.Props, error) {
	if !isReadOnlyFinanceView(ctx, user, team) {
		if err := EnsureDefaultExpenseCategories(ctx, team); err != nil {
			return nil, err
		}
	}

	perms, err := policies.UserTeamPermissions(ctx, user, &team)
	if err != nil {
		return nil, err
	}
	currency, err := ResolveTeamFinanceCurrency(ctx, team)
	if err != nil {
		return nil, err
	}
	summary, err := computeSummary(ctx, team, currency)
	if err != nil {
		return nil, err
	}
	variance, err := CalculateBudgetVariance(ctx, team, nil, nil)
	if err != nil {
		return nil, err
	}
	carryForward, err := CalculateCarryForwardBalance(ctx, team, nil, nil)
	if err != nil {
		return nil, err
	}
	recentExpenses, err := loadExpensePayloads(ctx, team, 6, "")
	if err != nil {
		return nil, err
	}
	recentTransfers, err := loadExternalTransferPayloads(ctx, team, 6, "")
	if err != nil {
		return nil, err
	}

	return inertia.Props{
		"permissions":     perms,
		"currency":        currency,
		"summary":         summary,
		"variance":        variance,
		"carryForward":    carryForward,
		"recentExpenses":  recentExpenses,
		"recentTransfers": recentTransfers,
	}, nil
}

// BudgetsPageData mirrors BuildFinancePageData::budgets with deferred budget-form props.
func BudgetsPageData(ctx context.Context, team models.Team, user *models.User) (inertia.Props, error) {
	perms, err := policies.UserTeamPermissions(ctx, user, &team)
	if err != nil {
		return nil, err
	}
	currency, err := ResolveTeamFinanceCurrency(ctx, team)
	if err != nil {
		return nil, err
	}
	farmFilters, err := loadFarmFilters(ctx, team)
	if err != nil {
		return nil, err
	}
	budgets, err := loadBudgetPayloads(ctx, team)
	if err != nil {
		return nil, err
	}

	return inertia.Props{
		"permissions": perms,
		"currency":    currency,
		"farmFilters": farmFilters,
		"farms": inertia.Defer(func(dCtx context.Context) ([]map[string]any, error) {
			return loadFarmPayloads(dCtx, team)
		}, "budget-form"),
		"categories": inertia.Defer(func(dCtx context.Context) ([]map[string]any, error) {
			if !isReadOnlyFinanceView(dCtx, user, team) {
				if err := EnsureDefaultExpenseCategories(dCtx, team); err != nil {
					return nil, err
				}
			}
			return loadCategoryPayloads(dCtx, team)
		}, "budget-form"),
		"budgets": budgets,
		"options": financeOptions(),
	}, nil
}

// FundingPhasesPageData mirrors BuildFinancePageData::fundingPhases.
func FundingPhasesPageData(ctx context.Context, team models.Team, user *models.User) (inertia.Props, error) {
	perms, err := policies.UserTeamPermissions(ctx, user, &team)
	if err != nil {
		return nil, err
	}
	currency, err := ResolveTeamFinanceCurrency(ctx, team)
	if err != nil {
		return nil, err
	}
	farms, err := loadFarmPayloads(ctx, team)
	if err != nil {
		return nil, err
	}
	budgets, err := loadBudgetSummaryPayloads(ctx, team)
	if err != nil {
		return nil, err
	}
	agreements, err := loadAgreementPayloads(ctx, team)
	if err != nil {
		return nil, err
	}
	phases, err := loadFundingPhasePayloads(ctx, team)
	if err != nil {
		return nil, err
	}
	carryForward, err := CalculateCarryForwardBalance(ctx, team, nil, nil)
	if err != nil {
		return nil, err
	}

	return inertia.Props{
		"permissions":        perms,
		"currency":           currency,
		"farms":              farms,
		"budgets":            budgets,
		"investorAgreements": agreements,
		"fundingPhases":      phases,
		"carryForward":       carryForward,
		"options":            financeOptions(),
	}, nil
}

// ExpensesPageData mirrors BuildFinancePageData::expenses.
func ExpensesPageData(ctx context.Context, team models.Team, user *models.User, search string) (inertia.Props, error) {
	if !isReadOnlyFinanceView(ctx, user, team) {
		if err := EnsureDefaultExpenseCategories(ctx, team); err != nil {
			return nil, err
		}
	}

	perms, err := policies.UserTeamPermissions(ctx, user, &team)
	if err != nil {
		return nil, err
	}
	currency, err := ResolveTeamFinanceCurrency(ctx, team)
	if err != nil {
		return nil, err
	}
	farms, err := loadFarmPayloads(ctx, team)
	if err != nil {
		return nil, err
	}
	categories, err := loadCategoryPayloads(ctx, team)
	if err != nil {
		return nil, err
	}
	budgets, err := loadBudgetSummaryPayloads(ctx, team)
	if err != nil {
		return nil, err
	}
	budgetLines, err := loadBudgetLinePayloads(ctx, team)
	if err != nil {
		return nil, err
	}
	phases, err := loadFundingPhaseSummaryPayloads(ctx, team)
	if err != nil {
		return nil, err
	}
	agreements, err := loadAgreementPayloads(ctx, team)
	if err != nil {
		return nil, err
	}
	activities, err := loadActivityPayloads(ctx, team)
	if err != nil {
		return nil, err
	}
	expenses, err := loadExpensePayloads(ctx, team, 25, search)
	if err != nil {
		return nil, err
	}
	variance, err := CalculateBudgetVariance(ctx, team, nil, nil)
	if err != nil {
		return nil, err
	}

	return inertia.Props{
		"permissions":        perms,
		"currency":           currency,
		"farms":              farms,
		"categories":         categories,
		"budgets":            budgets,
		"budgetLines":        budgetLines,
		"fundingPhases":      phases,
		"investorAgreements": agreements,
		"activities":         activities,
		"expenseSearch":      search,
		"expenses":           expenses,
		"variance":           variance,
		"options":            financeOptions(),
	}, nil
}

// ExternalTransfersPageData mirrors BuildFinancePageData::externalTransfers.
func ExternalTransfersPageData(ctx context.Context, team models.Team, user *models.User) (inertia.Props, error) {
	perms, err := policies.UserTeamPermissions(ctx, user, &team)
	if err != nil {
		return nil, err
	}
	currency, err := ResolveTeamFinanceCurrency(ctx, team)
	if err != nil {
		return nil, err
	}
	farms, err := loadFarmPayloads(ctx, team)
	if err != nil {
		return nil, err
	}
	budgets, err := loadBudgetSummaryPayloads(ctx, team)
	if err != nil {
		return nil, err
	}
	phases, err := loadFundingPhaseSummaryPayloads(ctx, team)
	if err != nil {
		return nil, err
	}
	expenses, err := loadExpenseSummaryPayloads(ctx, team, 25)
	if err != nil {
		return nil, err
	}
	agreements, err := loadAgreementPayloads(ctx, team)
	if err != nil {
		return nil, err
	}
	transfers, err := loadExternalTransferPayloads(ctx, team, 25, "")
	if err != nil {
		return nil, err
	}

	return inertia.Props{
		"permissions":        perms,
		"currency":           currency,
		"farms":              farms,
		"budgets":            budgets,
		"fundingPhases":      phases,
		"expenses":           expenses,
		"investorAgreements": agreements,
		"externalTransfers":  transfers,
		"options":            financeOptions(),
	}, nil
}

func loadFarmFilters(ctx context.Context, team models.Team) ([]map[string]any, error) {
	farms, err := model.Query[models.Farm]().WhereEq("team_id", team.ID).OrderBy("name").Get(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(farms))
	for _, f := range farms {
		out = append(out, map[string]any{"id": f.ID, "name": f.Name})
	}
	return out, nil
}

func loadFarmPayloads(ctx context.Context, team models.Team) ([]map[string]any, error) {
	farms, err := model.Query[models.Farm]().WhereEq("team_id", team.ID).OrderBy("name").Get(ctx)
	if err != nil {
		return nil, err
	}
	cyclesByFarm := make(map[int64][]map[string]any)
	if len(farms) > 0 {
		cycles, err := model.Query[models.ProductionCycle]().WhereEq("team_id", team.ID).OrderByDesc("id").Get(ctx)
		if err != nil {
			return nil, err
		}
		for _, c := range cycles {
			cyclesByFarm[c.FarmID] = append(cyclesByFarm[c.FarmID], map[string]any{
				"id":   c.ID,
				"name": c.Name,
			})
		}
	}
	out := make([]map[string]any, 0, len(farms))
	for _, f := range farms {
		cycles := cyclesByFarm[f.ID]
		if cycles == nil {
			cycles = []map[string]any{}
		}
		out = append(out, map[string]any{
			"id":               f.ID,
			"name":             f.Name,
			"productionCycles": cycles,
		})
	}
	return out, nil
}

func loadCategoryPayloads(ctx context.Context, team models.Team) ([]map[string]any, error) {
	cats, err := model.Query[models.ExpenseCategory]().
		WhereEq("team_id", team.ID).
		WhereEq("is_active", true).
		OrderBy("sort_order").
		OrderBy("name").
		Get(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(cats))
	for _, c := range cats {
		out = append(out, map[string]any{
			"id":   c.ID,
			"name": c.Name,
			"slug": c.Slug,
		})
	}
	return out, nil
}

func loadNameMaps(ctx context.Context, teamID int64) (
	farms map[int64]string,
	cycles map[int64]string,
	cats map[int64]string,
	budgets map[int64]string,
	phases map[int64]string,
	agreements map[int64]string,
	activities map[int64]models.FarmActivity,
	err error,
) {
	farms = make(map[int64]string)
	cycles = make(map[int64]string)
	cats = make(map[int64]string)
	budgets = make(map[int64]string)
	phases = make(map[int64]string)
	agreements = make(map[int64]string)
	activities = make(map[int64]models.FarmActivity)

	farmRows, err := model.Query[models.Farm]().WhereEq("team_id", teamID).Get(ctx)
	if err != nil {
		return
	}
	for _, f := range farmRows {
		farms[f.ID] = f.Name
	}

	cycleRows, err := model.Query[models.ProductionCycle]().WhereEq("team_id", teamID).Get(ctx)
	if err != nil {
		return
	}
	for _, c := range cycleRows {
		cycles[c.ID] = c.Name
	}

	catRows, err := model.Query[models.ExpenseCategory]().WhereEq("team_id", teamID).Get(ctx)
	if err != nil {
		return
	}
	for _, c := range catRows {
		cats[c.ID] = c.Name
	}

	budgetRows, err := model.Query[models.Budget]().WhereEq("team_id", teamID).Get(ctx)
	if err != nil {
		return
	}
	for _, b := range budgetRows {
		budgets[b.ID] = b.Name
	}

	phaseRows, err := model.Query[models.FundingPhase]().WhereEq("team_id", teamID).Get(ctx)
	if err != nil {
		return
	}
	for _, p := range phaseRows {
		phases[p.ID] = p.Name
	}

	agrRows, err := model.Query[models.InvestorAgreement]().WhereEq("team_id", teamID).Get(ctx)
	if err != nil {
		return
	}
	for _, a := range agrRows {
		agreements[a.ID] = a.Title
	}

	actRows, err := model.Query[models.FarmActivity]().WhereEq("team_id", teamID).Get(ctx)
	if err != nil {
		return
	}
	for _, a := range actRows {
		activities[a.ID] = a
	}

	return
}

func mapPtrName(m map[int64]string, id *int64) *string {
	if id == nil {
		return nil
	}
	if name, ok := m[*id]; ok {
		return stringPtr(name)
	}
	return nil
}

func loadBudgetSummaryPayloads(ctx context.Context, team models.Team) ([]map[string]any, error) {
	rows, err := model.Query[models.Budget]().WhereEq("team_id", team.ID).OrderByDesc("created_at").OrderByDesc("id").Get(ctx)
	if err != nil {
		return nil, err
	}
	farms, cycles, _, _, _, _, _, err := loadNameMaps(ctx, team.ID)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(rows))
	for _, b := range rows {
		out = append(out, budgetSummaryMap(b, farms[b.FarmID], mapPtrName(cycles, b.ProductionCycleID)))
	}
	return out, nil
}

func loadBudgetPayloads(ctx context.Context, team models.Team) ([]map[string]any, error) {
	rows, err := model.Query[models.Budget]().WhereEq("team_id", team.ID).OrderByDesc("created_at").OrderByDesc("id").Get(ctx)
	if err != nil {
		return nil, err
	}
	farms, cycles, cats, _, _, _, _, err := loadNameMaps(ctx, team.ID)
	if err != nil {
		return nil, err
	}
	lines, err := model.Query[models.BudgetLine]().WhereEq("team_id", team.ID).OrderBy("sort_order").OrderBy("id").Get(ctx)
	if err != nil {
		return nil, err
	}
	linesByBudget := make(map[int64][]map[string]any)
	budgetNames := make(map[int64]string, len(rows))
	for _, b := range rows {
		budgetNames[b.ID] = b.Name
	}
	for _, l := range lines {
		linesByBudget[l.BudgetID] = append(linesByBudget[l.BudgetID], map[string]any{
			"id":                  l.ID,
			"budgetId":            l.BudgetID,
			"budgetName":          budgetNames[l.BudgetID],
			"expenseCategoryId":   l.ExpenseCategoryID,
			"expenseCategoryName": mapPtrName(cats, l.ExpenseCategoryID),
			"description":         l.Description,
			"plannedAmountMinor":  l.PlannedAmountMinor,
			"plannedAmount":       support.ToDecimal(l.PlannedAmountMinor),
			"currency":            l.Currency,
		})
	}

	out := make([]map[string]any, 0, len(rows))
	for _, b := range rows {
		payload := budgetSummaryMap(b, farms[b.FarmID], mapPtrName(cycles, b.ProductionCycleID))
		payload["periodStartOn"] = optionalDateString(b.PeriodStartOn)
		payload["periodEndOn"] = optionalDateString(b.PeriodEndOn)
		payload["notes"] = b.Notes
		bl := linesByBudget[b.ID]
		if bl == nil {
			bl = []map[string]any{}
		}
		payload["lines"] = bl
		out = append(out, payload)
	}
	return out, nil
}

func budgetSummaryMap(b models.Budget, farmName string, cycleName *string) map[string]any {
	return map[string]any{
		"id":                  b.ID,
		"name":                b.Name,
		"farmId":              b.FarmID,
		"farmName":            farmName,
		"productionCycleId":   b.ProductionCycleID,
		"productionCycleName": cycleName,
		"status":              b.Status,
		"statusLabel":         enums.BudgetStatus(b.Status).Label(),
		"currency":            b.Currency,
	}
}

func loadBudgetLinePayloads(ctx context.Context, team models.Team) ([]map[string]any, error) {
	lines, err := model.Query[models.BudgetLine]().WhereEq("team_id", team.ID).OrderBy("sort_order").OrderByDesc("id").Get(ctx)
	if err != nil {
		return nil, err
	}
	_, _, cats, budgets, _, _, _, err := loadNameMaps(ctx, team.ID)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(lines))
	for _, l := range lines {
		out = append(out, map[string]any{
			"id":                  l.ID,
			"budgetId":            l.BudgetID,
			"budgetName":          budgets[l.BudgetID],
			"expenseCategoryId":   l.ExpenseCategoryID,
			"expenseCategoryName": mapPtrName(cats, l.ExpenseCategoryID),
			"description":         l.Description,
			"plannedAmountMinor":  l.PlannedAmountMinor,
			"plannedAmount":       support.ToDecimal(l.PlannedAmountMinor),
			"currency":            l.Currency,
		})
	}
	return out, nil
}

func loadAgreementPayloads(ctx context.Context, team models.Team) ([]map[string]any, error) {
	agreements, err := model.Query[models.InvestorAgreement]().
		WhereEq("team_id", team.ID).
		WhereIn("status", []string{
			enums.InvestorAgreementStatusDraft.String(),
			enums.InvestorAgreementStatusActive.String(),
		}).
		OrderByDesc("created_at").
		OrderByDesc("id").
		Get(ctx)
	if err != nil {
		return nil, err
	}

	investorNames := make(map[int64]string)
	if len(agreements) > 0 {
		ids := make([]int64, 0, len(agreements))
		for _, a := range agreements {
			ids = append(ids, a.InvestorID)
		}
		users, err := model.Query[models.User]().WhereIn("id", ids).Get(ctx)
		if err != nil {
			return nil, err
		}
		for _, u := range users {
			investorNames[u.ID] = u.Name
		}
	}

	out := make([]map[string]any, 0, len(agreements))
	for _, a := range agreements {
		out = append(out, map[string]any{
			"id":                a.ID,
			"title":             a.Title,
			"investorName":      investorNames[a.InvestorID],
			"farmId":            a.FarmID,
			"productionCycleId": a.ProductionCycleID,
			"currency":          a.Currency,
		})
	}
	return out, nil
}

func loadFundingPhaseSummaryPayloads(ctx context.Context, team models.Team) ([]map[string]any, error) {
	phases, err := model.Query[models.FundingPhase]().WhereEq("team_id", team.ID).OrderBy("expected_on").OrderByDesc("id").Get(ctx)
	if err != nil {
		return nil, err
	}
	farms, cycles, _, budgets, _, agreements, _, err := loadNameMaps(ctx, team.ID)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(phases))
	for _, p := range phases {
		out = append(out, fundingPhaseSummaryMap(p, farms[p.FarmID], mapPtrName(cycles, p.ProductionCycleID), mapPtrName(budgets, p.BudgetID), mapPtrName(agreements, p.InvestorAgreementID)))
	}
	return out, nil
}

func loadFundingPhasePayloads(ctx context.Context, team models.Team) ([]map[string]any, error) {
	phases, err := model.Query[models.FundingPhase]().WhereEq("team_id", team.ID).OrderBy("expected_on").OrderByDesc("id").Get(ctx)
	if err != nil {
		return nil, err
	}
	farms, cycles, _, budgets, _, agreements, _, err := loadNameMaps(ctx, team.ID)
	if err != nil {
		return nil, err
	}

	phaseMorph := model.MorphName[models.FundingPhase]()
	latestApprovalByPhase := make(map[int64]models.ApprovalRequest)
	existsByPhase := make(map[int64]bool)
	if len(phases) > 0 {
		phaseIDs := make([]int64, len(phases))
		for i, p := range phases {
			phaseIDs[i] = p.ID
		}
		approvals, err := model.Query[models.ApprovalRequest]().
			WhereEq("team_id", team.ID).
			WhereEq("subject_type", phaseMorph).
			WhereIn("subject_id", phaseIDs).
			WhereEq("request_type", enums.ApprovalRequestTypeFundingRelease.String()).
			OrderByDesc("id").
			Get(ctx)
		if err != nil {
			return nil, err
		}
		for _, a := range approvals {
			if a.SubjectID == nil {
				continue
			}
			existsByPhase[*a.SubjectID] = true
			if _, ok := latestApprovalByPhase[*a.SubjectID]; !ok {
				latestApprovalByPhase[*a.SubjectID] = a
			}
		}
	}

	lib := medialibrary.From(ctx)
	out := make([]map[string]any, 0, len(phases))
	for i := range phases {
		p := phases[i]
		var latestApproval *models.ApprovalRequest
		if a, ok := latestApprovalByPhase[p.ID]; ok && p.InvestorAgreementID != nil && a.InvestorAgreementID == *p.InvestorAgreementID {
			ac := a
			latestApproval = &ac
		}

		evidence := []map[string]any{}
		if lib != nil {
			if owner, err := medialibrary.OwnerOf(&p); err == nil {
				if items, err := lib.GetMedia(ctx, owner, models.FundingPhaseEvidenceCollection); err == nil {
					for _, m := range items {
						evidence = append(evidence, MediaPayload(m, team.Slug, middleware.TeamPath))
					}
				}
			}
		}

		payload := fundingPhaseSummaryMap(p, farms[p.FarmID], mapPtrName(cycles, p.ProductionCycleID), mapPtrName(budgets, p.BudgetID), mapPtrName(agreements, p.InvestorAgreementID))
		payload["milestone"] = p.Milestone
		payload["canEditRequest"] = IsFundingRequestEditable(p, latestApproval)
		payload["fundingApprovalExists"] = existsByPhase[p.ID]
		payload["milestoneEvidence"] = evidence
		payload["plannedAmountMinor"] = p.PlannedAmountMinor
		payload["requestedAmountMinor"] = p.RequestedAmountMinor
		payload["approvedAmountMinor"] = p.ApprovedAmountMinor
		payload["externallyReleasedAmountMinor"] = p.ExternallyReleasedAmountMinor
		payload["plannedAmount"] = support.ToDecimal(p.PlannedAmountMinor)
		payload["requestedAmount"] = support.ToDecimal(p.RequestedAmountMinor)
		payload["approvedAmount"] = support.ToDecimal(p.ApprovedAmountMinor)
		payload["externallyReleasedAmount"] = support.ToDecimal(p.ExternallyReleasedAmountMinor)
		payload["expectedOn"] = optionalDateString(p.ExpectedOn)
		payload["releasedOn"] = optionalDateString(p.ReleasedOn)
		payload["notes"] = p.Notes
		out = append(out, payload)
	}
	return out, nil
}

func fundingPhaseSummaryMap(p models.FundingPhase, farmName string, cycleName, budgetName, agreementTitle *string) map[string]any {
	return map[string]any{
		"id":                            p.ID,
		"name":                          p.Name,
		"farmId":                        p.FarmID,
		"farmName":                      farmName,
		"productionCycleId":             p.ProductionCycleID,
		"productionCycleName":           cycleName,
		"budgetId":                      p.BudgetID,
		"budgetName":                    budgetName,
		"investorAgreementId":           p.InvestorAgreementID,
		"investorAgreementTitle":        agreementTitle,
		"investorVisibilityStatus":      p.InvestorVisibilityStatus,
		"investorVisibilityStatusLabel": enums.InvestorVisibilityStatus(p.InvestorVisibilityStatus).Label(),
		"status":                        p.Status,
		"statusLabel":                   enums.FundingPhaseStatus(p.Status).Label(),
		"currency":                      p.Currency,
	}
}

func loadExpenseSummaryPayloads(ctx context.Context, team models.Team, limit int) ([]map[string]any, error) {
	expenses, err := model.Query[models.Expense]().
		WhereEq("team_id", team.ID).
		OrderByDesc("incurred_on").
		OrderByDesc("created_at").
		OrderByDesc("id").
		Limit(limit).
		Get(ctx)
	if err != nil {
		return nil, err
	}
	farms, cycles, cats, budgets, phases, agreements, activities, err := loadNameMaps(ctx, team.ID)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(expenses))
	for _, e := range expenses {
		out = append(out, expenseSummaryMap(e, farms[e.FarmID], mapPtrName(cycles, e.ProductionCycleID), cats[e.ExpenseCategoryID], mapPtrName(budgets, e.BudgetID), mapPtrName(phases, e.FundingPhaseID), mapPtrName(agreements, e.InvestorAgreementID), activities))
	}
	return out, nil
}

func loadExpensePayloads(ctx context.Context, team models.Team, limit int, search string) ([]map[string]any, error) {
	query := model.Query[models.Expense]().WhereEq("team_id", team.ID)
	if search != "" {
		if id, err := strconv.ParseInt(search, 10, 64); err == nil && id > 0 && isAllDigits(search) {
			query = query.WhereEq("id", id)
		} else {
			query = query.WhereLike("description", "%"+search+"%", false)
		}
	}

	expenses, err := query.
		OrderByDesc("incurred_on").
		OrderByDesc("created_at").
		OrderByDesc("id").
		Limit(limit).
		Get(ctx)
	if err != nil {
		return nil, err
	}

	farms, cycles, cats, budgets, phases, agreements, activities, err := loadNameMaps(ctx, team.ID)
	if err != nil {
		return nil, err
	}

	hasMovements := make(map[int64]bool)
	hasTransfers := make(map[int64]bool)
	if len(expenses) > 0 {
		ids := make([]int64, len(expenses))
		for i, e := range expenses {
			ids[i] = e.ID
		}
		movIDs, err := db.Table("inventory_movements").WhereIn("expense_id", ids).Pluck[int64](ctx, "expense_id")
		if err != nil {
			return nil, err
		}
		for _, id := range movIDs {
			hasMovements[id] = true
		}
		trIDs, err := db.Table("external_transfers").WhereIn("expense_id", ids).Pluck[int64](ctx, "expense_id")
		if err != nil {
			return nil, err
		}
		for _, id := range trIDs {
			hasTransfers[id] = true
		}
	}

	lib := medialibrary.From(ctx)
	out := make([]map[string]any, 0, len(expenses))
	for i := range expenses {
		e := expenses[i]
		receipts := []map[string]any{}
		if lib != nil {
			if owner, err := medialibrary.OwnerOf(&e); err == nil {
				if items, err := lib.GetMedia(ctx, owner, models.ExpenseReceiptsCollection); err == nil {
					for _, m := range items {
						receipts = append(receipts, MediaPayload(m, team.Slug, middleware.TeamPath))
					}
				}
			}
		}

		payload := expenseSummaryMap(e, farms[e.FarmID], mapPtrName(cycles, e.ProductionCycleID), cats[e.ExpenseCategoryID], mapPtrName(budgets, e.BudgetID), mapPtrName(phases, e.FundingPhaseID), mapPtrName(agreements, e.InvestorAgreementID), activities)
		payload["canCorrect"] = IsExpenseCorrectable(e, hasMovements[e.ID], hasTransfers[e.ID])
		payload["vendor"] = e.Vendor
		payload["paymentMethod"] = e.PaymentMethod
		payload["description"] = e.Description
		payload["notes"] = e.Notes
		payload["incurredOn"] = e.IncurredOn.String()
		payload["receipts"] = receipts
		out = append(out, payload)
	}
	return out, nil
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func expenseSummaryMap(
	e models.Expense,
	farmName string,
	cycleName *string,
	categoryName string,
	budgetName *string,
	phaseName *string,
	agreementTitle *string,
	activities map[int64]models.FarmActivity,
) map[string]any {
	var actType *string
	if e.FarmActivityID != nil {
		if act, ok := activities[*e.FarmActivityID]; ok {
			actType = stringPtr(act.ActivityType)
		}
	}
	return map[string]any{
		"id":                            e.ID,
		"farmId":                        e.FarmID,
		"farmName":                      farmName,
		"productionCycleId":             e.ProductionCycleID,
		"productionCycleName":           cycleName,
		"budgetId":                      e.BudgetID,
		"budgetName":                    budgetName,
		"budgetLineId":                  e.BudgetLineID,
		"fundingPhaseId":                e.FundingPhaseID,
		"fundingPhaseName":              phaseName,
		"investorAgreementId":           e.InvestorAgreementID,
		"investorAgreementTitle":        agreementTitle,
		"investorVisibilityStatus":      e.InvestorVisibilityStatus,
		"investorVisibilityStatusLabel": enums.InvestorVisibilityStatus(e.InvestorVisibilityStatus).Label(),
		"expenseCategoryId":             e.ExpenseCategoryID,
		"expenseCategoryName":           categoryName,
		"farmActivityId":                e.FarmActivityID,
		"farmActivityType":              actType,
		"amountMinor":                   e.AmountMinor,
		"amount":                        support.ToDecimal(e.AmountMinor),
		"currency":                      e.Currency,
		"status":                        e.Status,
		"statusLabel":                   enums.ExpenseStatus(e.Status).Label(),
	}
}

func loadExternalTransferPayloads(ctx context.Context, team models.Team, limit int, search string) ([]map[string]any, error) {
	query := model.Query[models.ExternalTransfer]().WhereEq("team_id", team.ID)
	if search != "" {
		pattern := "%" + search + "%"
		query = query.WhereGroup(func(q *model.Builder[models.ExternalTransfer]) *model.Builder[models.ExternalTransfer] {
			return q.WhereLike("reference", pattern, false).
				OrWhereLike("transfer_type", pattern, false).
				OrWhereLike("counterparty_name", pattern, false).
				OrWhereLike("notes", pattern, false)
		})
	}

	transfers, err := query.
		OrderByDesc("transferred_on").
		OrderByDesc("created_at").
		OrderByDesc("id").
		Limit(limit).
		Get(ctx)
	if err != nil {
		return nil, err
	}

	farms, cycles, _, budgets, phases, agreements, _, err := loadNameMaps(ctx, team.ID)
	if err != nil {
		return nil, err
	}

	reconciliationsByTransfer := make(map[int64][]map[string]any)
	if len(transfers) > 0 {
		ids := make([]int64, len(transfers))
		for i, t := range transfers {
			ids[i] = t.ID
		}
		recs, err := model.Query[models.TransferReconciliation]().
			WhereEq("team_id", team.ID).
			WhereIn("external_transfer_id", ids).
			OrderBy("id").
			Get(ctx)
		if err != nil {
			return nil, err
		}
		for _, rec := range recs {
			reconciliationsByTransfer[rec.ExternalTransferID] = append(reconciliationsByTransfer[rec.ExternalTransferID], map[string]any{
				"id":                    rec.ID,
				"status":                rec.Status,
				"statusLabel":           enums.TransferReconciliationStatus(rec.Status).Label(),
				"reconciledAmountMinor": rec.ReconciledAmountMinor,
				"reconciledAmount":      support.ToDecimal(rec.ReconciledAmountMinor),
				"reconciledAt":          rec.ReconciledAt.UTC().Format(time.RFC3339Nano),
				"notes":                 rec.Notes,
			})
		}
	}

	lib := medialibrary.From(ctx)
	out := make([]map[string]any, 0, len(transfers))
	for i := range transfers {
		t := transfers[i]
		proof := []map[string]any{}
		if lib != nil {
			if owner, err := medialibrary.OwnerOf(&t); err == nil {
				if items, err := lib.GetMedia(ctx, owner, models.ExternalTransferProofCollection); err == nil {
					for _, m := range items {
						proof = append(proof, MediaPayload(m, team.Slug, middleware.TeamPath))
					}
				}
			}
		}
		recs := reconciliationsByTransfer[t.ID]
		if recs == nil {
			recs = []map[string]any{}
		}

		out = append(out, map[string]any{
			"id":                            t.ID,
			"farmId":                        t.FarmID,
			"farmName":                      farms[t.FarmID],
			"productionCycleId":             t.ProductionCycleID,
			"productionCycleName":           mapPtrName(cycles, t.ProductionCycleID),
			"budgetId":                      t.BudgetID,
			"budgetName":                    mapPtrName(budgets, t.BudgetID),
			"fundingPhaseId":                t.FundingPhaseID,
			"fundingPhaseName":              mapPtrName(phases, t.FundingPhaseID),
			"expenseId":                     t.ExpenseID,
			"investorAgreementId":           t.InvestorAgreementID,
			"investorAgreementTitle":        mapPtrName(agreements, t.InvestorAgreementID),
			"investorVisibilityStatus":      t.InvestorVisibilityStatus,
			"investorVisibilityStatusLabel": enums.InvestorVisibilityStatus(t.InvestorVisibilityStatus).Label(),
			"direction":                     t.Direction,
			"directionLabel":                enums.ExternalTransferDirection(t.Direction).Label(),
			"transferType":                  t.TransferType,
			"status":                        t.Status,
			"statusLabel":                   enums.ExternalTransferStatus(t.Status).Label(),
			"counterpartyName":              t.CounterpartyName,
			"reference":                     t.Reference,
			"amountMinor":                   t.AmountMinor,
			"amount":                        support.ToDecimal(t.AmountMinor),
			"currency":                      t.Currency,
			"transferredOn":                 t.TransferredOn.String(),
			"notes":                         t.Notes,
			"proof":                         proof,
			"reconciliations":               recs,
		})
	}
	return out, nil
}

func loadActivityPayloads(ctx context.Context, team models.Team) ([]map[string]any, error) {
	acts, err := model.Query[models.FarmActivity]().
		WhereEq("team_id", team.ID).
		OrderByDesc("activity_date").
		OrderByDesc("id").
		Limit(25).
		Get(ctx)
	if err != nil {
		return nil, err
	}
	farms, cycles, _, _, _, _, _, err := loadNameMaps(ctx, team.ID)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(acts))
	for _, a := range acts {
		out = append(out, map[string]any{
			"id":                  a.ID,
			"farmId":              a.FarmID,
			"farmName":            farms[a.FarmID],
			"productionCycleId":   a.ProductionCycleID,
			"productionCycleName": mapPtrName(cycles, a.ProductionCycleID),
			"activityType":        a.ActivityType,
			"activityDate":        a.ActivityDate.String(),
		})
	}
	return out, nil
}
