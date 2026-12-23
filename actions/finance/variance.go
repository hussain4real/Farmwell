package finance

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/enums"
	"app/models"
	"app/support"
)

// CategoryBudgetVariance represents budgeted vs spendable amounts for a single category.
type CategoryBudgetVariance struct {
	CategoryID    int64  `json:"categoryId"`
	CategoryName  string `json:"categoryName"`
	BudgetedMinor int64  `json:"budgetedMinor"`
	SpentMinor    int64  `json:"spentMinor"`
	BalanceMinor  int64  `json:"balanceMinor"`
	VarianceMinor int64  `json:"varianceMinor"`
	Budgeted      string `json:"budgeted"`
	Spent         string `json:"spent"`
	Balance       string `json:"balance"`
	Variance      string `json:"variance"`
}

// BudgetVariance holds workspace/farm/cycle budget variance totals and per-category breakdown.
type BudgetVariance struct {
	BudgetedMinor int64                    `json:"budgetedMinor"`
	SpentMinor    int64                    `json:"spentMinor"`
	BalanceMinor  int64                    `json:"balanceMinor"`
	VarianceMinor int64                    `json:"varianceMinor"`
	Budgeted      string                   `json:"budgeted"`
	Spent         string                   `json:"spent"`
	Balance       string                   `json:"balance"`
	Variance      string                   `json:"variance"`
	ByCategory    []CategoryBudgetVariance `json:"byCategory"`
}

type categoryMinorTotal struct {
	ExpenseCategoryID *int64 `db:"expense_category_id"`
	TotalMinor        int64  `db:"total_minor"`
}

// CalculateBudgetVariance mirrors App\Actions\Finance\CalculateBudgetVariance using exact minor units.
func CalculateBudgetVariance(ctx context.Context, team models.Team, farmID *int64, cycleID *int64) (BudgetVariance, error) {
	currency, err := ResolveTeamFinanceCurrency(ctx, team)
	if err != nil {
		return BudgetVariance{}, err
	}

	budgetQuery := db.Table("budget_lines").
		Select("expense_category_id").
		SelectRaw("COALESCE(SUM(planned_amount_minor), 0) AS total_minor").
		Where("team_id", "=", team.ID).
		Where("currency", "=", currency).
		GroupBy("expense_category_id")
	if farmID != nil {
		budgetQuery = budgetQuery.Where("farm_id", "=", *farmID)
	}
	if cycleID != nil {
		budgetQuery = budgetQuery.Where("production_cycle_id", "=", *cycleID)
	}

	var budgetRows []categoryMinorTotal
	if err := budgetQuery.GetInto(ctx, &budgetRows); err != nil {
		return BudgetVariance{}, err
	}

	expenseQuery := db.Table("expenses").
		Select("expense_category_id").
		SelectRaw("COALESCE(SUM(amount_minor), 0) AS total_minor").
		Where("team_id", "=", team.ID).
		Where("currency", "=", currency).
		WhereIn("status", enums.ExpenseStatusSpendableValues()).
		GroupBy("expense_category_id")
	if farmID != nil {
		expenseQuery = expenseQuery.Where("farm_id", "=", *farmID)
	}
	if cycleID != nil {
		expenseQuery = expenseQuery.Where("production_cycle_id", "=", *cycleID)
	}

	var expenseRows []categoryMinorTotal
	if err := expenseQuery.GetInto(ctx, &expenseRows); err != nil {
		return BudgetVariance{}, err
	}

	budgetedByCat := make(map[int64]int64, len(budgetRows))
	var budgetedMinor int64
	for _, row := range budgetRows {
		budgetedMinor += row.TotalMinor
		if row.ExpenseCategoryID != nil {
			budgetedByCat[*row.ExpenseCategoryID] += row.TotalMinor
		}
	}

	spentByCat := make(map[int64]int64, len(expenseRows))
	var spentMinor int64
	for _, row := range expenseRows {
		spentMinor += row.TotalMinor
		if row.ExpenseCategoryID != nil {
			spentByCat[*row.ExpenseCategoryID] += row.TotalMinor
		}
	}

	categories, err := model.Query[models.ExpenseCategory]().
		WhereEq("team_id", team.ID).
		OrderBy("sort_order").
		OrderBy("name").
		Get(ctx)
	if err != nil {
		return BudgetVariance{}, err
	}

	byCategory := make([]CategoryBudgetVariance, 0, len(categories))
	for _, cat := range categories {
		catBudgeted := budgetedByCat[cat.ID]
		catSpent := spentByCat[cat.ID]
		catVariance := catBudgeted - catSpent
		catBalance := max(int64(0), catVariance)
		byCategory = append(byCategory, CategoryBudgetVariance{
			CategoryID:    cat.ID,
			CategoryName:  cat.Name,
			BudgetedMinor: catBudgeted,
			SpentMinor:    catSpent,
			BalanceMinor:  catBalance,
			VarianceMinor: catVariance,
			Budgeted:      support.ToDecimal(catBudgeted),
			Spent:         support.ToDecimal(catSpent),
			Balance:       support.ToDecimal(catBalance),
			Variance:      support.ToDecimal(catVariance),
		})
	}

	varianceMinor := budgetedMinor - spentMinor
	balanceMinor := max(int64(0), varianceMinor)

	return BudgetVariance{
		BudgetedMinor: budgetedMinor,
		SpentMinor:    spentMinor,
		BalanceMinor:  balanceMinor,
		VarianceMinor: varianceMinor,
		Budgeted:      support.ToDecimal(budgetedMinor),
		Spent:         support.ToDecimal(spentMinor),
		Balance:       support.ToDecimal(balanceMinor),
		Variance:      support.ToDecimal(varianceMinor),
		ByCategory:    byCategory,
	}, nil
}
