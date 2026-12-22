package inventory

import (
	"errors"
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	invactions "app/actions/inventory"
	"app/enums"
	"app/middleware"
	"app/models"
	"app/policies"
	"app/support"
)

// StoreInventoryMovementForm validates POST /{current_team}/inventory/{inventory_item}/movements.
type StoreInventoryMovementForm struct {
	teamID int64

	MovementType        string  `json:"movement_type"`
	AdjustmentDirection *string `json:"adjustment_direction"`
	Quantity            any     `json:"quantity"`
	UnitCost            any     `json:"unit_cost"`
	MovementDate        string  `json:"movement_date"`
	FarmID              *int64  `json:"farm_id"`
	ProductionCycleID   *int64  `json:"production_cycle_id"`
	Reference           *string `json:"reference"`
	Notes               *string `json:"notes"`
	RecordAsExpense     bool    `json:"record_as_expense"`
}

func (f *StoreInventoryMovementForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.MovementType, rule.Required, rule.In(enums.InventoryMovementTypeStringValues()...)),
		rule.Field(&f.AdjustmentDirection, rule.In("in", "out")),
		rule.Field(&f.Quantity, requiredDecimalRule("quantity"), minDecimalRule("0.01", "quantity")),
		rule.Field(&f.UnitCost, nonNegativeMoneyRule("unit cost")),
		rule.Field(&f.MovementDate, rule.Required, rule.Date),
		rule.Field(&f.FarmID, model.Exists[models.Farm]().Where("team_id", f.teamID)),
		rule.Field(&f.ProductionCycleID, model.Exists[models.ProductionCycle]().Where("team_id", f.teamID)),
		rule.Field(&f.Reference, rule.Max(150)),
		rule.Field(&f.Notes, rule.Max(1000)),
	)
}

// StoreMovement records a purchase, usage, adjustment, spoilage, or transfer movement.
// Usage movements are permitted for manageFieldWork; all other movement types require manageFarmOperations.
func StoreMovement(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	team := middleware.CurrentTeam(r)
	if user == nil || team == nil {
		return web.Abort(http.StatusNotFound)
	}

	item, errResp := resolveInventoryItem(r, team)
	if errResp != nil {
		return errResp
	}

	movementTypeRaw := peekMovementType(r)
	if enums.InventoryMovementType(movementTypeRaw) == enums.InventoryMovementTypeUsage {
		if err := auth.Authorize(r, policies.ManageFieldWork(team)); err != nil {
			return web.Fail(err)
		}
	} else {
		if err := auth.Authorize(r, policies.ManageFarmOperations(team)); err != nil {
			return web.Fail(err)
		}
	}

	form := StoreInventoryMovementForm{teamID: team.ID}
	if err := r.ValidateInto(&form); err != nil {
		return web.Fail(err)
	}

	qty, present, err := parseRawDecimal(form.Quantity)
	if err != nil || !present || qty == nil {
		return web.Invalid("quantity", "The quantity field must be a number.")
	}

	var unitCostMinorPtr *int64
	if minor, hasCost, err := parseRawMoneyMinor(form.UnitCost); err != nil {
		return web.Invalid("unit_cost", "The unit cost field must be a non-negative amount with up to two decimal places.")
	} else if hasCost {
		unitCostMinorPtr = &minor
	}

	movementDate, err := parseRequiredDate(form.MovementDate)
	if err != nil {
		return web.Invalid("movement_date", "The movement date field must be a valid date.")
	}

	adjDir := ""
	if form.AdjustmentDirection != nil {
		adjDir = *form.AdjustmentDirection
	}

	if _, err := invactions.RecordMovement(r, team, item, user, invactions.RecordMovementInput{
		FarmID:              form.FarmID,
		ProductionCycleID:   form.ProductionCycleID,
		MovementType:        enums.InventoryMovementType(form.MovementType),
		AdjustmentDirection: adjDir,
		Quantity:            *qty,
		UnitCostMinor:       unitCostMinorPtr,
		MovementDate:        &movementDate,
		Reference:           form.Reference,
		Notes:               form.Notes,
		RecordAsExpense:     form.RecordAsExpense,
	}); err != nil {
		if errors.Is(err, invactions.ErrForbidden) {
			return web.Abort(http.StatusForbidden)
		}
		if vErr, ok := errors.AsType[*invactions.ValidationError](err); ok {
			return web.Invalid(vErr.Field, vErr.Message)
		}
		if _, missing := errors.AsType[*db.NotFoundError](err); missing {
			return web.Abort(http.StatusNotFound)
		}
		return web.Fail(err)
	}

	support.SuccessToast("Stock movement recorded.").Flash(r)
	return web.Back()
}
