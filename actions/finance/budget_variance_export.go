package finance

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/enums"
	"app/models"
	"app/services"
)

// BuildBudgetVarianceExport loads scoped budget lines and spendable expenses for a period
// and builds an XLSX workbook via services.BuildBudgetVarianceXLSX.
// Mirrors App\Actions\Finance\BudgetVarianceExport.
func BuildBudgetVarianceExport(ctx context.Context, budget models.Budget, startDate, endDate string) ([]byte, error) {
	start, err := parseDateString(startDate)
	if err != nil {
		return nil, NewValidationError("period_start", "The period start date must be in YYYY-MM-DD format.")
	}
	end, err := parseDateString(endDate)
	if err != nil {
		return nil, NewValidationError("period_end", "The period end date must be in YYYY-MM-DD format.")
	}
	if end.Before(start) {
		return nil, NewValidationError("period_end", "The period end date must be on or after the start date.")
	}

	farm, err := model.Find[models.Farm](ctx, budget.FarmID)
	if err != nil {
		return nil, err
	}

	lines, err := model.Query[models.BudgetLine]().
		WhereEq("budget_id", budget.ID).
		WhereEq("team_id", budget.TeamID).
		WhereEq("farm_id", budget.FarmID).
		WhereEq("currency", budget.Currency).
		Get(ctx)
	if err != nil {
		return nil, err
	}

	plannedByCat := make(map[int64]int64)
	lineIDs := make([]int64, 0, len(lines))
	catIDSet := make(map[int64]struct{})
	for _, line := range lines {
		lineIDs = append(lineIDs, line.ID)
		var catID int64
		if line.ExpenseCategoryID != nil {
			catID = *line.ExpenseCategoryID
			catIDSet[catID] = struct{}{}
		}
		plannedByCat[catID] += line.PlannedAmountMinor
	}

	endExclusive := end.AddDays(1)
	expenseQuery := model.Query[models.Expense]().
		WhereEq("team_id", budget.TeamID).
		WhereEq("farm_id", budget.FarmID).
		WhereEq("currency", budget.Currency).
		WhereIn("status", enums.ExpenseStatusSpendableValues()).
		Where("incurred_on", ">=", start).
		Where("incurred_on", "<", endExclusive)

	if len(lineIDs) > 0 {
		expenseQuery = expenseQuery.WhereGroup(func(q *model.Builder[models.Expense]) *model.Builder[models.Expense] {
			return q.WhereEq("budget_id", budget.ID).
				OrWhereGroup(func(sub *model.Builder[models.Expense]) *model.Builder[models.Expense] {
					return sub.WhereNull("budget_id").WhereIn("budget_line_id", lineIDs)
				})
		})
	} else {
		expenseQuery = expenseQuery.WhereEq("budget_id", budget.ID)
	}

	expenses, err := expenseQuery.
		OrderBy("incurred_on").
		OrderBy("id").
		Limit(services.MaxExportRows + 1).
		Get(ctx)
	if err != nil {
		return nil, err
	}

	if len(expenses) > services.MaxExportRows {
		return nil, &services.ExportRowLimitError{
			Field:   "period_end",
			Message: "More than 1000 expenses match. Choose a shorter period.",
		}
	}

	activityIDSet := make(map[int64]struct{})
	for _, exp := range expenses {
		catIDSet[exp.ExpenseCategoryID] = struct{}{}
		if exp.FarmActivityID != nil {
			activityIDSet[*exp.FarmActivityID] = struct{}{}
		}
	}

	catNames := make(map[int64]string, len(catIDSet))
	if len(catIDSet) > 0 {
		catIDs := make([]int64, 0, len(catIDSet))
		for id := range catIDSet {
			if id > 0 {
				catIDs = append(catIDs, id)
			}
		}
		if len(catIDs) > 0 {
			cats, err := model.Query[models.ExpenseCategory]().
				WhereEq("team_id", budget.TeamID).
				WhereIn("id", catIDs).
				Get(ctx)
			if err != nil {
				return nil, err
			}
			for _, cat := range cats {
				catNames[cat.ID] = cat.Name
			}
		}
	}

	activityTypes := make(map[int64]string, len(activityIDSet))
	if len(activityIDSet) > 0 {
		actIDs := make([]int64, 0, len(activityIDSet))
		for id := range activityIDSet {
			actIDs = append(actIDs, id)
		}
		type actRow struct {
			ID           int64  `db:"id"`
			ActivityType string `db:"activity_type"`
		}
		var acts []actRow
		if err := db.Table("farm_activities").
			Select("id", "activity_type").
			Where("team_id", "=", budget.TeamID).
			Where("farm_id", "=", budget.FarmID).
			WhereIn("id", actIDs).
			GetInto(ctx, &acts); err != nil {
			return nil, err
		}
		for _, a := range acts {
			activityTypes[a.ID] = a.ActivityType
		}
	}

	categories := make([]services.BudgetVarianceCategory, 0, len(plannedByCat))
	for catID, amount := range plannedByCat {
		categories = append(categories, services.BudgetVarianceCategory{
			CategoryID:         catID,
			CategoryName:       catNames[catID],
			PlannedAmountMinor: amount,
		})
	}

	exportExpenses := make([]services.BudgetVarianceExpense, 0, len(expenses))
	for _, exp := range expenses {
		var actType *string
		if exp.FarmActivityID != nil {
			if t, ok := activityTypes[*exp.FarmActivityID]; ok {
				tc := t
				actType = &tc
			}
		}
		exportExpenses = append(exportExpenses, services.BudgetVarianceExpense{
			IncurredOn:       exp.IncurredOn.String(),
			CategoryID:       exp.ExpenseCategoryID,
			AmountMinor:      exp.AmountMinor,
			StatusLabel:      enums.ExpenseStatus(exp.Status).Label(),
			Description:      stringPtr(exp.Description),
			Notes:            cloneStringPtr(exp.Notes),
			FarmActivityID:   exp.FarmActivityID,
			FarmActivityType: actType,
		})
	}

	return services.BuildBudgetVarianceXLSX(services.BudgetVarianceExportInput{
		BudgetName:  budget.Name,
		FarmName:    farm.Name,
		PeriodStart: start.String(),
		PeriodEnd:   end.String(),
		Currency:    budget.Currency,
		Categories:  categories,
		Expenses:    exportExpenses,
	})
}
