package inventory

import (
	"errors"
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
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

// StoreInventoryItemForm validates POST /{current_team}/inventory requests.
type StoreInventoryItemForm struct {
	teamID int64

	FarmID          *int64  `json:"farm_id"`
	Name            string  `json:"name"`
	Category        string  `json:"category"`
	SKU             *string `json:"sku"`
	Unit            string  `json:"unit"`
	UnitWeightKg    any     `json:"unit_weight_kg"`
	CurrentQuantity any     `json:"current_quantity"`
	ReorderLevel    any     `json:"reorder_level"`
	UnitCost        any     `json:"unit_cost"`
	SupplierName    *string `json:"supplier_name"`
	Notes           *string `json:"notes"`
}

func (f *StoreInventoryItemForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.FarmID, model.Exists[models.Farm]().Where("team_id", f.teamID)),
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Category, rule.Required, rule.In(enums.InventoryCategoryStringValues()...)),
		rule.Field(&f.SKU, rule.Max(100)),
		rule.Field(&f.Unit, rule.Required, rule.Max(50)),
		rule.Field(&f.UnitWeightKg, minDecimalRule("0.01", "unit weight")),
		rule.Field(&f.CurrentQuantity, minDecimalRule("0", "current quantity")),
		rule.Field(&f.ReorderLevel, minDecimalRule("0", "reorder level")),
		rule.Field(&f.UnitCost, nonNegativeMoneyRule("unit cost")),
		rule.Field(&f.SupplierName, rule.Max(150)),
		rule.Field(&f.Notes, rule.Max(1000)),
	)
}

// UpdateInventoryItemForm validates PATCH /{current_team}/inventory/{inventory_item} requests.
type UpdateInventoryItemForm struct {
	teamID int64

	FarmID       validation.Sometimes[*int64]  `json:"farm_id"`
	Name         validation.Sometimes[string]  `json:"name"`
	Category     validation.Sometimes[string]  `json:"category"`
	SKU          validation.Sometimes[*string] `json:"sku"`
	Unit         validation.Sometimes[string]  `json:"unit"`
	UnitWeightKg validation.Sometimes[any]     `json:"unit_weight_kg"`
	ReorderLevel validation.Sometimes[any]     `json:"reorder_level"`
	UnitCost     validation.Sometimes[any]     `json:"unit_cost"`
	SupplierName validation.Sometimes[*string] `json:"supplier_name"`
	Notes        validation.Sometimes[*string] `json:"notes"`
	IsActive     validation.Sometimes[bool]    `json:"is_active"`
}

func (f *UpdateInventoryItemForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.FarmID, model.Exists[models.Farm]().Where("team_id", f.teamID)),
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Category, rule.Required, rule.In(enums.InventoryCategoryStringValues()...)),
		rule.Field(&f.SKU, rule.Max(100)),
		rule.Field(&f.Unit, rule.Required, rule.Max(50)),
		rule.Field(&f.UnitWeightKg, minDecimalRule("0.01", "unit weight")),
		rule.Field(&f.ReorderLevel, minDecimalRule("0", "reorder level")),
		rule.Field(&f.UnitCost, nonNegativeMoneyRule("unit cost")),
		rule.Field(&f.SupplierName, rule.Max(150)),
		rule.Field(&f.Notes, rule.Max(1000)),
	)
}

// Index renders the inventory management page for the current team.
func Index(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	team := middleware.CurrentTeam(r)
	if user == nil || team == nil {
		return web.Abort(http.StatusNotFound)
	}

	if err := auth.Authorize(r, policies.ViewFieldWork(team)); err != nil {
		return web.Fail(err)
	}

	props, err := invactions.BuildPageData(r, team, user)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("inventory/Index", inertia.Props(props))
}

// Store creates a new inventory item within the current team.
func Store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	team := middleware.CurrentTeam(r)
	if user == nil || team == nil {
		return web.Abort(http.StatusNotFound)
	}

	if err := auth.Authorize(r, policies.ManageFarmOperations(team)); err != nil {
		return web.Fail(err)
	}

	form := StoreInventoryItemForm{teamID: team.ID}
	if err := r.ValidateInto(&form); err != nil {
		return web.Fail(err)
	}

	unitWeightKg, _, err := parseRawDecimal(form.UnitWeightKg)
	if err != nil {
		return web.Invalid("unit_weight_kg", "The unit weight field must be a number.")
	}
	currentQtyPtr, _, err := parseRawDecimal(form.CurrentQuantity)
	if err != nil {
		return web.Invalid("current_quantity", "The current quantity field must be a number.")
	}
	reorderPtr, _, err := parseRawDecimal(form.ReorderLevel)
	if err != nil {
		return web.Invalid("reorder_level", "The reorder level field must be a number.")
	}
	unitCostMinor, _, err := parseRawMoneyMinor(form.UnitCost)
	if err != nil {
		return web.Invalid("unit_cost", "The unit cost field must be a non-negative amount with up to two decimal places.")
	}

	var currentQty, reorderLevel numeric.Decimal
	if currentQtyPtr != nil {
		currentQty = *currentQtyPtr
	}
	if reorderPtr != nil {
		reorderLevel = *reorderPtr
	}

	if _, err := invactions.CreateItem(r, team, user, invactions.CreateItemInput{
		FarmID:          form.FarmID,
		Name:            form.Name,
		Category:        enums.InventoryCategory(form.Category),
		SKU:             form.SKU,
		Unit:            form.Unit,
		UnitWeightKg:    unitWeightKg,
		CurrentQuantity: currentQty,
		ReorderLevel:    reorderLevel,
		UnitCostMinor:   unitCostMinor,
		SupplierName:    form.SupplierName,
		Notes:           form.Notes,
	}); err != nil {
		if vErr, ok := errors.AsType[*invactions.ValidationError](err); ok {
			return web.Invalid(vErr.Field, vErr.Message)
		}
		return web.Fail(err)
	}

	support.SuccessToast("Inventory item added.").Flash(r)
	return web.Back()
}

// Update modifies an existing team-scoped inventory item.
func Update(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	team := middleware.CurrentTeam(r)
	if user == nil || team == nil {
		return web.Abort(http.StatusNotFound)
	}

	item, errResp := resolveInventoryItem(r, team)
	if errResp != nil {
		return errResp
	}

	if err := auth.Authorize(r, policies.ManageFarmOperations(team)); err != nil {
		return web.Fail(err)
	}

	form := UpdateInventoryItemForm{teamID: team.ID}
	if err := r.ValidateInto(&form); err != nil {
		return web.Fail(err)
	}

	input := invactions.UpdateItemInput{
		FarmID:       form.FarmID,
		Name:         form.Name,
		Category:     form.Category,
		SKU:          form.SKU,
		Unit:         form.Unit,
		SupplierName: form.SupplierName,
		Notes:        form.Notes,
		IsActive:     form.IsActive,
	}

	if form.UnitWeightKg.Present {
		val, _, err := parseRawDecimal(form.UnitWeightKg.Value)
		if err != nil {
			return web.Invalid("unit_weight_kg", "The unit weight field must be a number.")
		}
		input.UnitWeightKg = validation.Sometimes[*numeric.Decimal]{Value: val, Present: true}
	}
	if form.ReorderLevel.Present {
		val, present, err := parseRawDecimal(form.ReorderLevel.Value)
		if err != nil {
			return web.Invalid("reorder_level", "The reorder level field must be a number.")
		}
		var qty numeric.Decimal
		if present && val != nil {
			qty = *val
		}
		input.ReorderLevel = validation.Sometimes[numeric.Decimal]{Value: qty, Present: true}
	}
	if form.UnitCost.Present {
		minor, present, err := parseRawMoneyMinor(form.UnitCost.Value)
		if err != nil {
			return web.Invalid("unit_cost", "The unit cost field must be a non-negative amount with up to two decimal places.")
		}
		if !present {
			minor = 0
		}
		input.UnitCostMinor = validation.Sometimes[int64]{Value: minor, Present: true}
	}

	if _, err := invactions.UpdateItem(r, team, item, user, input); err != nil {
		if vErr, ok := errors.AsType[*invactions.ValidationError](err); ok {
			return web.Invalid(vErr.Field, vErr.Message)
		}
		if _, missing := errors.AsType[*db.NotFoundError](err); missing {
			return web.Abort(http.StatusNotFound)
		}
		return web.Fail(err)
	}

	support.SuccessToast("Inventory item updated.").Flash(r)
	return web.Back()
}

func resolveInventoryItem(r *web.Request, team *models.Team) (*models.InventoryItem, *web.Response) {
	id, err := r.PathInt("inventory_item")
	if err != nil || id <= 0 {
		return nil, web.Abort(http.StatusNotFound)
	}

	item, err := model.Query[models.InventoryItem]().
		WhereEq("team_id", team.ID).
		WhereEq("id", id).
		First(r)
	if err != nil {
		if _, missing := errors.AsType[*db.NotFoundError](err); missing {
			return nil, web.Abort(http.StatusNotFound)
		}
		return nil, web.Fail(err)
	}

	return &item, nil
}
