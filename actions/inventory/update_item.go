package inventory

import (
	"context"
	"errors"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
	"go.laravel.com/validation"

	"app/actions/audit"
	"app/enums"
	"app/models"
)

// UpdateItemInput holds partial update fields mirroring UpdateInventoryItemRequest.
type UpdateItemInput struct {
	FarmID        validation.Sometimes[*int64]
	Name          validation.Sometimes[string]
	Category      validation.Sometimes[string]
	SKU           validation.Sometimes[*string]
	Unit          validation.Sometimes[string]
	UnitWeightKg  validation.Sometimes[*numeric.Decimal]
	ReorderLevel  validation.Sometimes[numeric.Decimal]
	UnitCostMinor validation.Sometimes[int64]
	SupplierName  validation.Sometimes[*string]
	Notes         validation.Sometimes[*string]
	IsActive      validation.Sometimes[bool]
}

// UpdateItem mirrors App\Actions\Inventory\UpdateInventoryItem inside a transaction,
// verifying team ownership and logging inventory_item.updated with before/after values.
func UpdateItem(ctx context.Context, team *models.Team, item *models.InventoryItem, actor *models.User, input UpdateItemInput) (models.InventoryItem, error) {
	if team == nil || item == nil || actor == nil {
		return models.InventoryItem{}, errors.New("team, item, and actor are required")
	}

	var updated models.InventoryItem
	err := db.Transaction(ctx, func(tx context.Context) error {
		locked, err := model.Query[models.InventoryItem]().
			WhereEq("team_id", team.ID).
			WhereEq("id", item.ID).
			LockForUpdate().
			First(tx)
		if err != nil {
			return err
		}

		oldValues := map[string]any{
			"name":            locked.Name,
			"category":        locked.Category,
			"reorder_level":   formatDecimal2(locked.ReorderLevel),
			"unit_cost_minor": locked.UnitCostMinor,
			"is_active":       boolValue(locked.IsActive, false),
		}

		values := db.Values{}
		if input.FarmID.Present {
			if input.FarmID.Value != nil {
				if *input.FarmID.Value <= 0 {
					return &ValidationError{Field: "farm_id", Message: "The selected farm is invalid."}
				}
				exists, err := db.Table("farms").WhereEq("team_id", team.ID).WhereEq("id", *input.FarmID.Value).Exists(tx)
				if err != nil {
					return err
				}
				if !exists {
					return &ValidationError{Field: "farm_id", Message: "The selected farm is invalid."}
				}
			}
			values["farm_id"] = input.FarmID.Value
		}
		if input.Name.Present {
			values["name"] = input.Name.Value
		}
		if input.Category.Present {
			cat := enums.InventoryCategory(input.Category.Value)
			if err := ensureValidInventoryCategory(cat); err != nil {
				return err
			}
			values["category"] = cat.String()
		}
		if input.SKU.Present {
			values["sku"] = input.SKU.Value
		}
		if input.Unit.Present {
			values["unit"] = input.Unit.Value
		}
		if input.UnitWeightKg.Present {
			if input.UnitWeightKg.Value == nil {
				values["unit_weight_kg"] = nil
			} else {
				rounded := round2(*input.UnitWeightKg.Value)
				values["unit_weight_kg"] = &rounded
			}
		}
		if input.ReorderLevel.Present {
			values["reorder_level"] = round2(input.ReorderLevel.Value)
		}
		if input.UnitCostMinor.Present {
			values["unit_cost_minor"] = input.UnitCostMinor.Value
		}
		if input.SupplierName.Present {
			values["supplier_name"] = input.SupplierName.Value
		}
		if input.Notes.Present {
			values["notes"] = input.Notes.Value
		}
		if input.IsActive.Present {
			values["is_active"] = new(input.IsActive.Value)
		}

		if len(values) > 0 {
			if err := model.Update(tx, &locked, values); err != nil {
				return err
			}
		}

		locked, err = model.Query[models.InventoryItem]().
			WhereEq("team_id", team.ID).
			WhereEq("id", item.ID).
			First(tx)
		if err != nil {
			return err
		}

		subjectType, subjectID := audit.SubjectRef("inventory_item", locked.ID)
		if _, err := audit.Record(tx, audit.Input{
			TeamID:      &team.ID,
			ActorID:     &actor.ID,
			Action:      "inventory_item.updated",
			SubjectType: subjectType,
			SubjectID:   subjectID,
			OldValues:   oldValues,
			NewValues: map[string]any{
				"name":            locked.Name,
				"category":        locked.Category,
				"reorder_level":   formatDecimal2(locked.ReorderLevel),
				"unit_cost_minor": locked.UnitCostMinor,
				"is_active":       boolValue(locked.IsActive, false),
			},
		}); err != nil {
			return err
		}

		updated = locked
		return nil
	})
	if err != nil {
		return models.InventoryItem{}, err
	}

	return updated, nil
}
