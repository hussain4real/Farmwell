package finance

import (
	"context"

	medialibrary "github.com/spatie/laravel-medialibrary-go"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions/audit"
	"app/enums"
	"app/models"
	"app/policies"
)

// RecordExpenseInput carries validated fields for recording a new expense.
type RecordExpenseInput struct {
	FarmID                   int64
	ProductionCycleID        *int64
	BudgetID                 *int64
	BudgetLineID             *int64
	FundingPhaseID           *int64
	InvestorAgreementID      *int64
	ExpenseCategoryID        int64
	FarmActivityID           *int64
	IncurredOn               date.Date
	Vendor                   *string
	PaymentMethod            *string
	Description              string
	AmountMinor              int64
	Status                   string
	InvestorVisibilityStatus string
	Notes                    *string
	ReceiptCaption           *string
	Receipts                 []*web.Upload
}

// CorrectExpenseInput carries validated patch fields for correcting an existing expense.
type CorrectExpenseInput struct {
	AmountMinor      *int64
	Description      *string
	IncurredOn       *date.Date
	HasVendor        bool
	Vendor           *string
	HasPaymentMethod bool
	PaymentMethod    *string
	HasNotes         bool
	Notes            *string
	Reason           string
}

// IsExpenseCorrectable mirrors CorrectExpense::isCorrectable.
func IsExpenseCorrectable(expense models.Expense, hasInventoryMovements, hasExternalTransfers bool) bool {
	if expense.Status == enums.ExpenseStatusReconciled.String() || expense.Status == enums.ExpenseStatusVoided.String() {
		return false
	}
	return !hasInventoryMovements && !hasExternalTransfers
}

func checkExpenseCorrectable(ctx context.Context, expense models.Expense) (bool, error) {
	if expense.Status == enums.ExpenseStatusReconciled.String() || expense.Status == enums.ExpenseStatusVoided.String() {
		return false, nil
	}

	hasMovements, err := model.Query[models.InventoryMovement]().
		WhereEq("expense_id", expense.ID).
		Exists(ctx)
	if err != nil {
		return false, err
	}
	if hasMovements {
		return false, nil
	}

	hasTransfers, err := model.Query[models.ExternalTransfer]().
		WhereEq("expense_id", expense.ID).
		Exists(ctx)
	if err != nil {
		return false, err
	}
	return !hasTransfers, nil
}

// RecordExpense mirrors App\Actions\Finance\RecordExpense inside a transaction.
func RecordExpense(ctx context.Context, team models.Team, actor models.User, input RecordExpenseInput) (models.Expense, error) {
	return db.TransactionValue(ctx, func(tx context.Context) (models.Expense, error) {
		if input.FarmID <= 0 {
			return models.Expense{}, NewValidationError("farm_id", "The selected farm is invalid.")
		}
		if ok, err := db.Table("farms").WhereEq("team_id", team.ID).WhereEq("id", input.FarmID).Exists(tx); err != nil {
			return models.Expense{}, err
		} else if !ok {
			return models.Expense{}, NewValidationError("farm_id", "The selected farm is invalid.")
		}
		if input.ExpenseCategoryID <= 0 {
			return models.Expense{}, NewValidationError("expense_category_id", "The selected expense category is invalid.")
		}
		if ok, err := db.Table("expense_categories").WhereEq("team_id", team.ID).WhereEq("id", input.ExpenseCategoryID).Exists(tx); err != nil {
			return models.Expense{}, err
		} else if !ok {
			return models.Expense{}, NewValidationError("expense_category_id", "The selected expense category is invalid.")
		}
		if input.ProductionCycleID != nil {
			if *input.ProductionCycleID <= 0 {
				return models.Expense{}, NewValidationError("production_cycle_id", "The selected production cycle is invalid.")
			}
			if ok, err := db.Table("production_cycles").WhereEq("team_id", team.ID).WhereEq("farm_id", input.FarmID).WhereEq("id", *input.ProductionCycleID).Exists(tx); err != nil {
				return models.Expense{}, err
			} else if !ok {
				return models.Expense{}, NewValidationError("production_cycle_id", "The selected production cycle is invalid.")
			}
		}
		if input.BudgetID != nil {
			if *input.BudgetID <= 0 {
				return models.Expense{}, NewValidationError("budget_id", "The selected budget is invalid.")
			}
			if ok, err := db.Table("budgets").WhereEq("team_id", team.ID).WhereEq("farm_id", input.FarmID).WhereEq("id", *input.BudgetID).Exists(tx); err != nil {
				return models.Expense{}, err
			} else if !ok {
				return models.Expense{}, NewValidationError("budget_id", "The selected budget is invalid.")
			}
		}
		if input.BudgetLineID != nil {
			if *input.BudgetLineID <= 0 {
				return models.Expense{}, NewValidationError("budget_line_id", "The selected budget line is invalid.")
			}
			q := db.Table("budget_lines").WhereEq("team_id", team.ID).WhereEq("farm_id", input.FarmID).WhereEq("id", *input.BudgetLineID)
			if input.BudgetID != nil {
				q = q.WhereEq("budget_id", *input.BudgetID)
			}
			if ok, err := q.Exists(tx); err != nil {
				return models.Expense{}, err
			} else if !ok {
				return models.Expense{}, NewValidationError("budget_line_id", "The selected budget line is invalid.")
			}
		}
		if input.FundingPhaseID != nil {
			if *input.FundingPhaseID <= 0 {
				return models.Expense{}, NewValidationError("funding_phase_id", "The selected funding phase is invalid.")
			}
			if ok, err := db.Table("funding_phases").WhereEq("team_id", team.ID).WhereEq("farm_id", input.FarmID).WhereEq("id", *input.FundingPhaseID).Exists(tx); err != nil {
				return models.Expense{}, err
			} else if !ok {
				return models.Expense{}, NewValidationError("funding_phase_id", "The selected funding phase is invalid.")
			}
		}
		if input.InvestorAgreementID != nil {
			if *input.InvestorAgreementID <= 0 {
				return models.Expense{}, NewValidationError("investor_agreement_id", "The selected investor agreement is invalid.")
			}
			if ok, err := db.Table("investor_agreements").WhereEq("team_id", team.ID).WhereEq("farm_id", input.FarmID).WhereEq("id", *input.InvestorAgreementID).Exists(tx); err != nil {
				return models.Expense{}, err
			} else if !ok {
				return models.Expense{}, NewValidationError("investor_agreement_id", "The selected investor agreement is invalid.")
			}
		}
		if input.FarmActivityID != nil {
			if *input.FarmActivityID <= 0 {
				return models.Expense{}, NewValidationError("farm_activity_id", "The selected farm activity is invalid.")
			}
			if ok, err := db.Table("farm_activities").WhereEq("team_id", team.ID).WhereEq("farm_id", input.FarmID).WhereEq("id", *input.FarmActivityID).Exists(tx); err != nil {
				return models.Expense{}, err
			} else if !ok {
				return models.Expense{}, NewValidationError("farm_activity_id", "The selected farm activity is invalid.")
			}
		}

		currency, err := ResolveTeamFinanceCurrency(tx, team)
		if err != nil {
			return models.Expense{}, err
		}

		status := enums.ExpenseStatus(input.Status)
		if !status.Valid() {
			status = enums.ExpenseStatusApproved
		}

		visibility := enums.InvestorVisibilityStatus(input.InvestorVisibilityStatus)
		if !visibility.Valid() {
			visibility = enums.InvestorVisibilityStatusPrivate
		}

		expense := models.Expense{
			TeamID:                   team.ID,
			FarmID:                   input.FarmID,
			ProductionCycleID:        input.ProductionCycleID,
			BudgetID:                 input.BudgetID,
			BudgetLineID:             input.BudgetLineID,
			FundingPhaseID:           input.FundingPhaseID,
			InvestorAgreementID:      input.InvestorAgreementID,
			ExpenseCategoryID:        input.ExpenseCategoryID,
			FarmActivityID:           input.FarmActivityID,
			RecordedByID:             int64PtrVal(actor.ID),
			IncurredOn:               input.IncurredOn,
			Vendor:                   cloneStringPtr(input.Vendor),
			PaymentMethod:            cloneStringPtr(input.PaymentMethod),
			Description:              input.Description,
			AmountMinor:              input.AmountMinor,
			Currency:                 currency,
			Status:                   status.String(),
			InvestorVisibilityStatus: visibility.String(),
			Notes:                    cloneStringPtr(input.Notes),
		}
		if err := model.Create(tx, &expense); err != nil {
			return models.Expense{}, err
		}

		teamID := team.ID
		actorID := actor.ID
		subjectType, subjectID := audit.SubjectRef("expense", expense.ID)
		if _, err := audit.Record(tx, audit.Input{
			TeamID:      &teamID,
			ActorID:     &actorID,
			Action:      "expense.recorded",
			SubjectType: subjectType,
			SubjectID:   subjectID,
			NewValues: map[string]any{
				"farm_id":                    expense.FarmID,
				"production_cycle_id":        expense.ProductionCycleID,
				"budget_id":                  expense.BudgetID,
				"budget_line_id":             expense.BudgetLineID,
				"funding_phase_id":           expense.FundingPhaseID,
				"investor_agreement_id":      expense.InvestorAgreementID,
				"expense_category_id":        expense.ExpenseCategoryID,
				"amount_minor":               expense.AmountMinor,
				"currency":                   expense.Currency,
				"status":                     expense.Status,
				"investor_visibility_status": expense.InvestorVisibilityStatus,
			},
		}); err != nil {
			return models.Expense{}, err
		}

		if len(input.Receipts) > 0 {
			attached, err := AttachFinanceEvidence(tx, &expense, input.Receipts, models.ExpenseReceiptsCollection, &actor, input.ReceiptCaption)
			if err != nil {
				return models.Expense{}, err
			}

			if _, err := audit.Record(tx, audit.Input{
				TeamID:      &teamID,
				ActorID:     &actorID,
				Action:      "expense_receipt.attached",
				SubjectType: subjectType,
				SubjectID:   subjectID,
				NewValues: map[string]any{
					"receipt_count": len(attached),
				},
			}); err != nil {
				return models.Expense{}, err
			}
		}

		if err := RequestExpenseApprovals(tx, team, actor, expense, nil, nil); err != nil {
			return models.Expense{}, err
		}

		return model.Fresh(tx, &expense)
	})
}

// CorrectExpense mirrors App\Actions\Finance\CorrectExpense inside a locked transaction.
func CorrectExpense(ctx context.Context, team models.Team, actor models.User, expenseID int64, input CorrectExpenseInput) (models.Expense, error) {
	allowed, err := policies.HasTeamPermission(ctx, &actor, &team, enums.TeamPermissionManageFinance)
	if err != nil {
		return models.Expense{}, err
	}
	if !allowed {
		return models.Expense{}, ErrForbidden
	}

	return db.TransactionValue(ctx, func(tx context.Context) (models.Expense, error) {
		current, err := model.Query[models.Expense]().
			WhereEq("team_id", team.ID).
			WhereEq("id", expenseID).
			First(tx)
		if err != nil {
			return models.Expense{}, err
		}

		if current.BudgetLineID != nil {
			if _, err := model.Query[models.BudgetLine]().
				WhereEq("team_id", team.ID).
				WhereEq("id", *current.BudgetLineID).
				LockForUpdate().
				First(tx); err != nil {
				return models.Expense{}, err
			}
		}

		expense, err := model.Query[models.Expense]().
			WhereEq("team_id", team.ID).
			WhereEq("id", expenseID).
			LockForUpdate().
			First(tx)
		if err != nil {
			return models.Expense{}, err
		}

		correctable, err := checkExpenseCorrectable(tx, expense)
		if err != nil {
			return models.Expense{}, err
		}
		if !correctable {
			return models.Expense{}, NewValidationError("amount", "Expenses linked to stock movements or external transfers, reconciled expenses, and voided expenses cannot be corrected here.")
		}

		oldValues := make(map[string]any)
		newValues := make(map[string]any)
		updates := db.Values{}
		changedCols := make(map[string]bool)

		if input.AmountMinor != nil && *input.AmountMinor != expense.AmountMinor {
			oldValues["amount_minor"] = expense.AmountMinor
			newValues["amount_minor"] = *input.AmountMinor
			updates["amount_minor"] = *input.AmountMinor
			changedCols["amount_minor"] = true
		}

		if input.Description != nil && *input.Description != expense.Description {
			oldValues["description"] = expense.Description
			newValues["description"] = *input.Description
			updates["description"] = *input.Description
			changedCols["description"] = true
		}

		if input.IncurredOn != nil && *input.IncurredOn != expense.IncurredOn {
			oldValues["incurred_on"] = expense.IncurredOn.String()
			newValues["incurred_on"] = input.IncurredOn.String()
			updates["incurred_on"] = *input.IncurredOn
			changedCols["incurred_on"] = true
		}

		if input.HasVendor && !sameStringPtr(input.Vendor, expense.Vendor) {
			oldValues["vendor"] = expense.Vendor
			newValues["vendor"] = input.Vendor
			updates["vendor"] = input.Vendor
			changedCols["vendor"] = true
		}

		if input.HasPaymentMethod && !sameStringPtr(input.PaymentMethod, expense.PaymentMethod) {
			oldValues["payment_method"] = expense.PaymentMethod
			newValues["payment_method"] = input.PaymentMethod
			updates["payment_method"] = input.PaymentMethod
			changedCols["payment_method"] = true
		}

		if input.HasNotes && !sameStringPtr(input.Notes, expense.Notes) {
			oldValues["notes"] = expense.Notes
			newValues["notes"] = input.Notes
			updates["notes"] = input.Notes
			changedCols["notes"] = true
		}

		if len(updates) == 0 {
			return expense, nil
		}

		if err := model.Update(tx, &expense, updates); err != nil {
			return models.Expense{}, err
		}

		freshExpense, err := model.Fresh(tx, &expense)
		if err != nil {
			return models.Expense{}, err
		}

		teamID := team.ID
		actorID := actor.ID
		subjectType, subjectID := audit.SubjectRef("expense", freshExpense.ID)
		event, err := audit.Record(tx, audit.Input{
			TeamID:      &teamID,
			ActorID:     &actorID,
			Action:      "expense.corrected",
			SubjectType: subjectType,
			SubjectID:   subjectID,
			OldValues:   oldValues,
			NewValues:   newValues,
			Metadata:    map[string]any{"reason": input.Reason},
		})
		if err != nil {
			return models.Expense{}, err
		}

		if err := RequestExpenseApprovals(tx, team, actor, freshExpense, &event.ID, changedCols); err != nil {
			return models.Expense{}, err
		}

		return model.Fresh(tx, &freshExpense)
	})
}

// ApplySuggestedCategory updates an expense's category from an AI verification suggestion
// and clears the category_mismatch flag on matching receipt evidence.
func ApplySuggestedCategory(ctx context.Context, team models.Team, actor models.User, expenseID, newCategoryID int64) (models.Expense, error) {
	allowed, err := policies.HasTeamPermission(ctx, &actor, &team, enums.TeamPermissionManageFinance)
	if err != nil {
		return models.Expense{}, err
	}
	if !allowed {
		return models.Expense{}, ErrForbidden
	}

	return db.TransactionValue(ctx, func(tx context.Context) (models.Expense, error) {
		expense, err := model.Query[models.Expense]().
			WhereEq("team_id", team.ID).
			WhereEq("id", expenseID).
			LockForUpdate().
			First(tx)
		if err != nil {
			return models.Expense{}, err
		}

		catExists, err := model.Query[models.ExpenseCategory]().
			WhereEq("team_id", team.ID).
			WhereEq("id", newCategoryID).
			Exists(tx)
		if err != nil {
			return models.Expense{}, err
		}
		if !catExists {
			return models.Expense{}, NewValidationError("expense_category_id", "The selected expense category is invalid.")
		}

		previousCategoryID := expense.ExpenseCategoryID
		if previousCategoryID != newCategoryID {
			if err := model.Update(tx, &expense, db.Values{
				"expense_category_id": newCategoryID,
			}); err != nil {
				return models.Expense{}, err
			}
			expense.ExpenseCategoryID = newCategoryID

			teamID := team.ID
			actorID := actor.ID
			subjectType, subjectID := audit.SubjectRef("expense", expense.ID)
			if _, err := audit.Record(tx, audit.Input{
				TeamID:      &teamID,
				ActorID:     &actorID,
				Action:      "expense.category_updated_from_ai",
				SubjectType: subjectType,
				SubjectID:   subjectID,
				OldValues:   map[string]any{"expense_category_id": previousCategoryID},
				NewValues:   map[string]any{"expense_category_id": newCategoryID},
			}); err != nil {
				return models.Expense{}, err
			}
		}

		lib := medialibrary.From(tx)
		if lib != nil {
			owner, err := medialibrary.OwnerOf(&expense)
			if err != nil {
				return models.Expense{}, err
			}
			mediaItems, err := lib.GetMedia(tx, owner, models.ExpenseReceiptsCollection)
			if err != nil {
				return models.Expense{}, err
			}
			for i := range mediaItems {
				m := &mediaItems[i]
				rawVer, ok := m.CustomProperty("ai_verification")
				if !ok {
					continue
				}
				verification, ok := rawVer.(map[string]any)
				if !ok || toInt64(verification["suggested_category_id"], 0) != newCategoryID {
					continue
				}

				verification["category_mismatch"] = false
				isLegible, _ := verification["is_legible"].(bool)
				isRelevant, _ := verification["is_relevant_proof"].(bool)
				matchesRecord, _ := verification["matches_record"].(bool)
				readiness := toInt64(verification["audit_readiness_level"], 0)
				if isLegible && isRelevant && matchesRecord && readiness >= 2 {
					verification["status"] = "verified"
				}

				m.SetCustomProperty("ai_verification", verification)
				if err := lib.Save(tx, m); err != nil {
					return models.Expense{}, err
				}
			}
		}

		return model.Fresh(tx, &expense)
	})
}
