package inventory

import (
	"context"
	"errors"
	"fmt"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"app/actions/audit"
	"app/enums"
	"app/models"
	"app/policies"
)

// RecordMovementInput holds fields for recording a stock movement against an inventory item.
type RecordMovementInput struct {
	FarmID              *int64
	ProductionCycleID   *int64
	ProductionLogID     *int64
	MovementType        enums.InventoryMovementType
	AdjustmentDirection string
	Quantity            numeric.Decimal
	UnitCostMinor       *int64
	MovementDate        *date.Date
	Reference           *string
	Notes               *string
	RecordAsExpense     bool
}

// CanRecordMovementType reports whether actor is allowed to record movementType for team.
// Usage movements permit manageFieldWork; all other types require manageFarmOperations.
func CanRecordMovementType(ctx context.Context, actor *models.User, team *models.Team, movementType enums.InventoryMovementType) (bool, error) {
	if actor == nil || team == nil {
		return false, nil
	}
	if movementType == enums.InventoryMovementTypeUsage {
		canField, err := policies.HasTeamPermission(ctx, actor, team, enums.TeamPermissionManageFieldWork)
		if err != nil || canField {
			return canField, err
		}
	}
	return policies.HasTeamPermission(ctx, actor, team, enums.TeamPermissionManageFarmOperations)
}

// RecordMovement mirrors App\Actions\Inventory\RecordInventoryMovement inside a transaction
// with LockForUpdate balance validation, optional purchase expense creation, and audit logging.
func RecordMovement(ctx context.Context, team *models.Team, item *models.InventoryItem, actor *models.User, input RecordMovementInput) (models.InventoryMovement, error) {
	if team == nil || item == nil || actor == nil {
		return models.InventoryMovement{}, errors.New("team, item, and actor are required")
	}
	if !input.MovementType.Valid() {
		return models.InventoryMovement{}, &ValidationError{
			Field:   "movement_type",
			Message: "The selected movement type is invalid.",
		}
	}
	allowed, err := CanRecordMovementType(ctx, actor, team, input.MovementType)
	if err != nil {
		return models.InventoryMovement{}, err
	}
	if !allowed {
		return models.InventoryMovement{}, ErrForbidden
	}

	var movement models.InventoryMovement
	err = db.Transaction(ctx, func(tx context.Context) error {
		lockedItem, err := model.Query[models.InventoryItem]().
			WhereEq("team_id", team.ID).
			WhereEq("id", item.ID).
			LockForUpdate().
			First(tx)
		if err != nil {
			return err
		}

		quantity := round2(input.Quantity)
		if quantity.Sign() <= 0 {
			return &ValidationError{
				Field:   "quantity",
				Message: "The quantity field must be at least 0.01.",
			}
		}

		currentQuantity := round2(lockedItem.CurrentQuantity)
		var nextQuantity numeric.Decimal

		switch {
		case input.MovementType.IsDeduction():
			if quantity.Cmp(currentQuantity) > 0 {
				return &ValidationError{
					Field: "quantity",
					Message: fmt.Sprintf(
						"Insufficient stock for %s (available: %s %s).",
						lockedItem.Name,
						formatDecimal2(currentQuantity),
						lockedItem.Unit,
					),
				}
			}
			nextQuantity = round2(currentQuantity.Sub(quantity))
		case input.MovementType == enums.InventoryMovementTypeAdjustment:
			direction := input.AdjustmentDirection
			if direction == "" {
				direction = "in"
			}
			if direction != "in" && direction != "out" {
				return &ValidationError{
					Field:   "adjustment_direction",
					Message: "The selected adjustment direction is invalid.",
				}
			}
			if direction == "out" {
				if quantity.Cmp(currentQuantity) > 0 {
					return &ValidationError{
						Field:   "quantity",
						Message: "Adjustment exceeds available stock.",
					}
				}
				nextQuantity = round2(currentQuantity.Sub(quantity))
			} else {
				nextQuantity = round2(currentQuantity.Add(quantity))
			}
		default:
			nextQuantity = round2(currentQuantity.Add(quantity))
		}

		unitCostMinor := lockedItem.UnitCostMinor
		if input.UnitCostMinor != nil {
			unitCostMinor = *input.UnitCostMinor
		}
		totalCostMinor := decimalToRoundedInt64(quantity.Mul(numeric.FromInt(unitCostMinor)))

		itemUpdates := db.Values{
			"current_quantity": nextQuantity,
		}
		if input.MovementType == enums.InventoryMovementTypePurchase && unitCostMinor > 0 {
			itemUpdates["unit_cost_minor"] = unitCostMinor
		}
		if err := model.Update(tx, &lockedItem, itemUpdates); err != nil {
			return err
		}

		farmID := input.FarmID
		if farmID == nil {
			farmID = lockedItem.FarmID
		}
		if input.FarmID != nil {
			if *input.FarmID <= 0 {
				return &ValidationError{Field: "farm_id", Message: "The selected farm is invalid."}
			}
			exists, err := db.Table("farms").WhereEq("team_id", team.ID).WhereEq("id", *input.FarmID).Exists(tx)
			if err != nil {
				return err
			}
			if !exists {
				return &ValidationError{Field: "farm_id", Message: "The selected farm is invalid."}
			}
		}
		if input.ProductionCycleID != nil {
			if *input.ProductionCycleID <= 0 {
				return &ValidationError{Field: "production_cycle_id", Message: "The selected production cycle is invalid."}
			}
			q := db.Table("production_cycles").WhereEq("team_id", team.ID).WhereEq("id", *input.ProductionCycleID)
			if farmID != nil {
				q = q.WhereEq("farm_id", *farmID)
			}
			exists, err := q.Exists(tx)
			if err != nil {
				return err
			}
			if !exists {
				return &ValidationError{Field: "production_cycle_id", Message: "The selected production cycle is invalid."}
			}
		}

		movementDate := date.Today(tx)
		if input.MovementDate != nil && !input.MovementDate.IsZero() {
			movementDate = *input.MovementDate
		}

		var expenseID *int64
		if input.RecordAsExpense &&
			input.MovementType == enums.InventoryMovementTypePurchase &&
			farmID != nil &&
			totalCostMinor > 0 {
			canManageFinance, err := policies.HasTeamPermission(tx, actor, team, enums.TeamPermissionManageFinance)
			if err != nil {
				return err
			}
			if canManageFinance {
				id, err := createPurchaseExpense(tx, team, actor, lockedItem, *farmID, input.ProductionCycleID, movementDate, quantity, totalCostMinor)
				if err != nil {
					return err
				}
				expenseID = &id
			}
		}

		unitCostCopy := unitCostMinor
		movement = models.InventoryMovement{
			TeamID:            team.ID,
			InventoryItemID:   lockedItem.ID,
			FarmID:            farmID,
			ProductionCycleID: input.ProductionCycleID,
			ProductionLogID:   input.ProductionLogID,
			ExpenseID:         expenseID,
			RecordedByID:      &actor.ID,
			MovementType:      input.MovementType.String(),
			Quantity:          quantity,
			UnitCostMinor:     &unitCostCopy,
			TotalCostMinor:    totalCostMinor,
			Currency:          lockedItem.Currency,
			MovementDate:      movementDate,
			Reference:         input.Reference,
			Notes:             input.Notes,
		}
		if err := model.Create(tx, &movement); err != nil {
			return err
		}

		subjectType, subjectID := audit.SubjectRef("inventory_movement", movement.ID)
		_, err = audit.Record(tx, audit.Input{
			TeamID:      &team.ID,
			ActorID:     &actor.ID,
			Action:      "inventory_movement.recorded",
			SubjectType: subjectType,
			SubjectID:   subjectID,
			NewValues: map[string]any{
				"inventory_item_id": lockedItem.ID,
				"movement_type":     input.MovementType.String(),
				"quantity":          formatDecimal2(movement.Quantity),
				"total_cost_minor":  totalCostMinor,
				"new_balance":       formatDecimal2(nextQuantity),
			},
		})
		return err
	})
	if err != nil {
		return models.InventoryMovement{}, err
	}

	return movement, nil
}

func createPurchaseExpense(
	ctx context.Context,
	team *models.Team,
	actor *models.User,
	item models.InventoryItem,
	farmID int64,
	productionCycleID *int64,
	movementDate date.Date,
	quantity numeric.Decimal,
	totalCostMinor int64,
) (int64, error) {
	slug := enums.InventoryCategory(item.Category).ExpenseCategorySlug()
	if slug == "" {
		slug = "contingency"
	}

	category, err := ensureDefaultExpenseCategory(ctx, team.ID, slug)
	if err != nil {
		return 0, err
	}

	currency, err := resolveTeamCurrency(ctx, team.ID)
	if err != nil {
		return 0, err
	}

	description := fmt.Sprintf("Stock purchase: %s (%s %s)", item.Name, formatDecimal2(quantity), item.Unit)

	if RecordPurchaseExpense != nil {
		return RecordPurchaseExpense(ctx, team, actor, PurchaseExpenseInput{
			FarmID:            farmID,
			ProductionCycleID: productionCycleID,
			ExpenseCategoryID: category.ID,
			IncurredOn:        movementDate.String(),
			Vendor:            item.SupplierName,
			Description:       description,
			AmountMinor:       totalCostMinor,
			Currency:          currency,
		})
	}

	expense := models.Expense{
		TeamID:                   team.ID,
		FarmID:                   farmID,
		ProductionCycleID:        productionCycleID,
		ExpenseCategoryID:        category.ID,
		RecordedByID:             &actor.ID,
		IncurredOn:               movementDate,
		Vendor:                   item.SupplierName,
		Description:              description,
		AmountMinor:              totalCostMinor,
		Currency:                 currency,
		Status:                   enums.ExpenseStatusApproved.String(),
		InvestorVisibilityStatus: enums.InvestorVisibilityStatusPrivate.String(),
	}
	if err := model.Create(ctx, &expense); err != nil {
		return 0, err
	}

	subjectType, subjectID := audit.SubjectRef("expense", expense.ID)
	if _, err := audit.Record(ctx, audit.Input{
		TeamID:      &team.ID,
		ActorID:     &actor.ID,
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
		return 0, err
	}

	return expense.ID, nil
}
