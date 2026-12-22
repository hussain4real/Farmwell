package finance

import (
	"context"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/actions/audit"
	"app/enums"
	"app/models"
)

// CreateBudgetLineInput carries validated fields for creating or updating a budget line.
type CreateBudgetLineInput struct {
	ExpenseCategoryID  *int64
	Description        string
	HasDescription     bool
	PlannedAmountMinor int64
	SortOrder          *int64
}

// CreateBudgetInput carries validated fields for creating a budget with optional lines.
type CreateBudgetInput struct {
	FarmID            int64
	ProductionCycleID *int64
	Name              string
	Status            string
	PeriodStartOn     *date.Date
	PeriodEndOn       *date.Date
	Notes             *string
	Lines             []CreateBudgetLineInput
}

// UpdateBudgetInput carries optional patch fields for updating a budget.
type UpdateBudgetInput struct {
	Name             *string
	Status           *string
	HasPeriodStartOn bool
	PeriodStartOn    *date.Date
	HasPeriodEndOn   bool
	PeriodEndOn      *date.Date
	HasNotes         bool
	Notes            *string
}

// CreateBudget mirrors App\Actions\Finance\CreateBudget inside a transaction.
func CreateBudget(ctx context.Context, team models.Team, actor models.User, input CreateBudgetInput) (models.Budget, error) {
	return db.TransactionValue(ctx, func(tx context.Context) (models.Budget, error) {
		if input.FarmID <= 0 {
			return models.Budget{}, NewValidationError("farm_id", "The selected farm is invalid.")
		}
		if ok, err := db.Table("farms").WhereEq("team_id", team.ID).WhereEq("id", input.FarmID).Exists(tx); err != nil {
			return models.Budget{}, err
		} else if !ok {
			return models.Budget{}, NewValidationError("farm_id", "The selected farm is invalid.")
		}
		if input.ProductionCycleID != nil {
			if *input.ProductionCycleID <= 0 {
				return models.Budget{}, NewValidationError("production_cycle_id", "The selected production cycle is invalid.")
			}
			if ok, err := db.Table("production_cycles").WhereEq("team_id", team.ID).WhereEq("farm_id", input.FarmID).WhereEq("id", *input.ProductionCycleID).Exists(tx); err != nil {
				return models.Budget{}, err
			} else if !ok {
				return models.Budget{}, NewValidationError("production_cycle_id", "The selected production cycle is invalid.")
			}
		}
		for _, lineInput := range input.Lines {
			if lineInput.ExpenseCategoryID != nil {
				if *lineInput.ExpenseCategoryID <= 0 {
					return models.Budget{}, NewValidationError("expense_category_id", "The selected expense category is invalid.")
				}
				if ok, err := db.Table("expense_categories").WhereEq("team_id", team.ID).WhereEq("id", *lineInput.ExpenseCategoryID).Exists(tx); err != nil {
					return models.Budget{}, err
				} else if !ok {
					return models.Budget{}, NewValidationError("expense_category_id", "The selected expense category is invalid.")
				}
			}
		}

		currency, err := ResolveTeamFinanceCurrency(tx, team)
		if err != nil {
			return models.Budget{}, err
		}

		status := enums.BudgetStatus(input.Status)
		if !status.Valid() {
			status = enums.BudgetStatusDraft
		}

		var approvedByID *int64
		var approvedAt *time.Time
		if status == enums.BudgetStatusApproved {
			approvedByID = int64PtrVal(actor.ID)
			now := date.Now(tx).UTC()
			approvedAt = &now
		}

		budget := models.Budget{
			TeamID:            team.ID,
			FarmID:            input.FarmID,
			ProductionCycleID: input.ProductionCycleID,
			CreatedByID:       int64PtrVal(actor.ID),
			ApprovedByID:      approvedByID,
			Name:              input.Name,
			Status:            status.String(),
			Currency:          currency,
			PeriodStartOn:     input.PeriodStartOn,
			PeriodEndOn:       input.PeriodEndOn,
			Notes:             cloneStringPtr(input.Notes),
			ApprovedAt:        approvedAt,
		}
		if err := model.Create(tx, &budget); err != nil {
			return models.Budget{}, err
		}

		for _, lineInput := range input.Lines {
			if _, err := CreateBudgetLine(tx, team, actor, budget, lineInput); err != nil {
				return models.Budget{}, err
			}
		}

		teamID := team.ID
		actorID := actor.ID
		subjectType, subjectID := audit.SubjectRef("budget", budget.ID)
		if _, err := audit.Record(tx, audit.Input{
			TeamID:      &teamID,
			ActorID:     &actorID,
			Action:      "budget.created",
			SubjectType: subjectType,
			SubjectID:   subjectID,
			NewValues: map[string]any{
				"farm_id":             budget.FarmID,
				"production_cycle_id": budget.ProductionCycleID,
				"name":                budget.Name,
				"status":              budget.Status,
				"currency":            budget.Currency,
				"period_start_on":     optionalDateString(budget.PeriodStartOn),
				"period_end_on":       optionalDateString(budget.PeriodEndOn),
			},
		}); err != nil {
			return models.Budget{}, err
		}

		return model.Fresh(tx, &budget)
	})
}

// UpdateBudget mirrors App\Actions\Finance\UpdateBudget inside a locked transaction.
func UpdateBudget(ctx context.Context, team models.Team, actor models.User, budgetID int64, input UpdateBudgetInput) (models.Budget, error) {
	return db.TransactionValue(ctx, func(tx context.Context) (models.Budget, error) {
		budget, err := model.Query[models.Budget]().
			WhereEq("team_id", team.ID).
			WhereEq("id", budgetID).
			LockForUpdate().
			First(tx)
		if err != nil {
			return models.Budget{}, err
		}

		oldValues := make(map[string]any)
		newValues := make(map[string]any)
		updates := db.Values{}

		nextStart := budget.PeriodStartOn
		if input.HasPeriodStartOn {
			nextStart = input.PeriodStartOn
		}
		nextEnd := budget.PeriodEndOn
		if input.HasPeriodEndOn {
			nextEnd = input.PeriodEndOn
		}

		if nextStart != nil && nextEnd != nil && nextStart.After(*nextEnd) {
			return models.Budget{}, NewValidationError("period_end_on", "The end date must be on or after the start date.")
		}

		if input.Name != nil && *input.Name != budget.Name {
			oldValues["name"] = budget.Name
			newValues["name"] = *input.Name
			updates["name"] = *input.Name
		}

		if input.Status != nil {
			nextStatus := enums.BudgetStatus(*input.Status)
			if !nextStatus.Valid() {
				return models.Budget{}, NewValidationError("status", "The selected budget status is invalid.")
			}
			if nextStatus.String() != budget.Status {
				oldValues["status"] = budget.Status
				newValues["status"] = nextStatus.String()
				updates["status"] = nextStatus.String()

				oldValues["approved_by_id"] = budget.ApprovedByID
				oldValues["approved_at"] = budget.ApprovedAt
				if nextStatus == enums.BudgetStatusApproved {
					now := date.Now(tx).UTC()
					id := actor.ID
					newValues["approved_by_id"] = &id
					newValues["approved_at"] = &now
					updates["approved_by_id"] = id
					updates["approved_at"] = now
				} else {
					newValues["approved_by_id"] = nil
					newValues["approved_at"] = nil
					updates["approved_by_id"] = nil
					updates["approved_at"] = nil
				}
			}
		}

		if input.HasPeriodStartOn && !sameDatePtr(input.PeriodStartOn, budget.PeriodStartOn) {
			oldValues["period_start_on"] = optionalDateString(budget.PeriodStartOn)
			newValues["period_start_on"] = optionalDateString(input.PeriodStartOn)
			updates["period_start_on"] = input.PeriodStartOn
		}

		if input.HasPeriodEndOn && !sameDatePtr(input.PeriodEndOn, budget.PeriodEndOn) {
			oldValues["period_end_on"] = optionalDateString(budget.PeriodEndOn)
			newValues["period_end_on"] = optionalDateString(input.PeriodEndOn)
			updates["period_end_on"] = input.PeriodEndOn
		}

		if input.HasNotes && !sameStringPtr(input.Notes, budget.Notes) {
			oldValues["notes"] = budget.Notes
			newValues["notes"] = input.Notes
			updates["notes"] = input.Notes
		}

		if len(updates) == 0 {
			return budget, nil
		}

		if err := model.Update(tx, &budget, updates); err != nil {
			return models.Budget{}, err
		}

		teamID := team.ID
		actorID := actor.ID
		subjectType, subjectID := audit.SubjectRef("budget", budget.ID)
		if _, err := audit.Record(tx, audit.Input{
			TeamID:      &teamID,
			ActorID:     &actorID,
			Action:      "budget.updated",
			SubjectType: subjectType,
			SubjectID:   subjectID,
			OldValues:   oldValues,
			NewValues:   newValues,
		}); err != nil {
			return models.Budget{}, err
		}

		return model.Fresh(tx, &budget)
	})
}

// CreateBudgetLine mirrors App\Actions\Finance\CreateBudgetLine.
func CreateBudgetLine(ctx context.Context, team models.Team, actor models.User, budget models.Budget, input CreateBudgetLineInput) (models.BudgetLine, error) {
	if budget.TeamID != team.ID {
		return models.BudgetLine{}, NewValidationError("budget_id", "The selected budget is invalid.")
	}
	if input.ExpenseCategoryID != nil {
		if *input.ExpenseCategoryID <= 0 {
			return models.BudgetLine{}, NewValidationError("expense_category_id", "The selected expense category is invalid.")
		}
		if ok, err := db.Table("expense_categories").WhereEq("team_id", team.ID).WhereEq("id", *input.ExpenseCategoryID).Exists(ctx); err != nil {
			return models.BudgetLine{}, err
		} else if !ok {
			return models.BudgetLine{}, NewValidationError("expense_category_id", "The selected expense category is invalid.")
		}
	}

	var sortOrder int64
	if input.SortOrder != nil {
		sortOrder = *input.SortOrder
	}

	line := models.BudgetLine{
		TeamID:             team.ID,
		FarmID:             budget.FarmID,
		ProductionCycleID:  budget.ProductionCycleID,
		BudgetID:           budget.ID,
		ExpenseCategoryID:  input.ExpenseCategoryID,
		Description:        input.Description,
		PlannedAmountMinor: input.PlannedAmountMinor,
		Currency:           budget.Currency,
		SortOrder:          sortOrder,
	}
	if err := model.Create(ctx, &line); err != nil {
		return models.BudgetLine{}, err
	}

	teamID := team.ID
	actorID := actor.ID
	subjectType, subjectID := audit.SubjectRef("budget_line", line.ID)
	if _, err := audit.Record(ctx, audit.Input{
		TeamID:      &teamID,
		ActorID:     &actorID,
		Action:      "budget_line.created",
		SubjectType: subjectType,
		SubjectID:   subjectID,
		NewValues: map[string]any{
			"budget_id":            line.BudgetID,
			"expense_category_id":  line.ExpenseCategoryID,
			"description":          line.Description,
			"planned_amount_minor": line.PlannedAmountMinor,
			"currency":             line.Currency,
		},
	}); err != nil {
		return models.BudgetLine{}, err
	}

	return line, nil
}

// UpdateBudgetLine mirrors App\Actions\Finance\UpdateBudgetLine and reconciles related budget overruns.
func UpdateBudgetLine(ctx context.Context, team models.Team, actor models.User, budget models.Budget, lineID int64, input CreateBudgetLineInput) (models.BudgetLine, error) {
	if budget.TeamID != team.ID {
		return models.BudgetLine{}, NewValidationError("budget_id", "The selected budget is invalid.")
	}
	return db.TransactionValue(ctx, func(tx context.Context) (models.BudgetLine, error) {
		if input.ExpenseCategoryID != nil {
			if *input.ExpenseCategoryID <= 0 {
				return models.BudgetLine{}, NewValidationError("expense_category_id", "The selected expense category is invalid.")
			}
			if ok, err := db.Table("expense_categories").WhereEq("team_id", team.ID).WhereEq("id", *input.ExpenseCategoryID).Exists(tx); err != nil {
				return models.BudgetLine{}, err
			} else if !ok {
				return models.BudgetLine{}, NewValidationError("expense_category_id", "The selected expense category is invalid.")
			}
		}

		line, err := model.Query[models.BudgetLine]().
			WhereEq("budget_id", budget.ID).
			WhereEq("team_id", team.ID).
			WhereEq("id", lineID).
			LockForUpdate().
			First(tx)
		if err != nil {
			return models.BudgetLine{}, err
		}

		previousPlannedMinor := line.PlannedAmountMinor
		oldValues := make(map[string]any)
		newValues := make(map[string]any)
		updates := db.Values{}

		if !sameInt64Ptr(input.ExpenseCategoryID, line.ExpenseCategoryID) {
			oldValues["expense_category_id"] = line.ExpenseCategoryID
			newValues["expense_category_id"] = input.ExpenseCategoryID
			updates["expense_category_id"] = input.ExpenseCategoryID
		}

		if input.HasDescription && input.Description != line.Description {
			oldValues["description"] = line.Description
			newValues["description"] = input.Description
			updates["description"] = input.Description
		}

		plannedChanged := input.PlannedAmountMinor != line.PlannedAmountMinor
		if plannedChanged {
			oldValues["planned_amount_minor"] = line.PlannedAmountMinor
			newValues["planned_amount_minor"] = input.PlannedAmountMinor
			updates["planned_amount_minor"] = input.PlannedAmountMinor
		}

		if input.SortOrder != nil && *input.SortOrder != line.SortOrder {
			oldValues["sort_order"] = line.SortOrder
			newValues["sort_order"] = *input.SortOrder
			updates["sort_order"] = *input.SortOrder
		}

		if len(updates) == 0 {
			return line, nil
		}

		if err := model.Update(tx, &line, updates); err != nil {
			return models.BudgetLine{}, err
		}

		freshLine, err := model.Fresh(tx, &line)
		if err != nil {
			return models.BudgetLine{}, err
		}

		teamID := team.ID
		actorID := actor.ID
		subjectType, subjectID := audit.SubjectRef("budget_line", freshLine.ID)
		if _, err := audit.Record(tx, audit.Input{
			TeamID:      &teamID,
			ActorID:     &actorID,
			Action:      "budget_line.updated",
			SubjectType: subjectType,
			SubjectID:   subjectID,
			OldValues:   oldValues,
			NewValues:   newValues,
		}); err != nil {
			return models.BudgetLine{}, err
		}

		if plannedChanged {
			if err := ReconcileBudgetLineOverruns(tx, team, actor, freshLine, previousPlannedMinor); err != nil {
				return models.BudgetLine{}, err
			}
		}

		return freshLine, nil
	})
}
