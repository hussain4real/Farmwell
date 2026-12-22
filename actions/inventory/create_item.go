package inventory

import (
	"context"
	"errors"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"app/actions/audit"
	"app/enums"
	"app/models"
	"app/support"
)

// CreateItemInput holds the fields used to create a workspace inventory item.
type CreateItemInput struct {
	FarmID          *int64
	Name            string
	Category        enums.InventoryCategory
	SKU             *string
	Unit            string
	UnitWeightKg    *numeric.Decimal
	CurrentQuantity numeric.Decimal
	ReorderLevel    numeric.Decimal
	UnitCostMinor   int64
	Currency        string
	SupplierName    *string
	Notes           *string
}

// CreateItem mirrors App\Actions\Inventory\CreateInventoryItem inside a transaction
// and records an inventory_item.created audit event.
func CreateItem(ctx context.Context, team *models.Team, actor *models.User, input CreateItemInput) (models.InventoryItem, error) {
	if team == nil || actor == nil {
		return models.InventoryItem{}, errors.New("team and actor are required")
	}
	if err := ensureValidInventoryCategory(input.Category); err != nil {
		return models.InventoryItem{}, err
	}

	var item models.InventoryItem
	err := db.Transaction(ctx, func(tx context.Context) error {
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

		currency := input.Currency
		if currency == "" {
			var err error
			currency, err = resolveTeamCurrency(tx, team.ID)
			if err != nil {
				return err
			}
		} else {
			var err error
			currency, err = support.NormalizeCurrency(currency, "NGN")
			if err != nil {
				return err
			}
		}

		var unitWeight *numeric.Decimal
		if input.UnitWeightKg != nil {
			rounded := round2(*input.UnitWeightKg)
			unitWeight = &rounded
		}

		item = models.InventoryItem{
			TeamID:          team.ID,
			FarmID:          input.FarmID,
			Name:            input.Name,
			Category:        input.Category.String(),
			SKU:             input.SKU,
			Unit:            input.Unit,
			UnitWeightKg:    unitWeight,
			CurrentQuantity: round2(input.CurrentQuantity),
			ReorderLevel:    round2(input.ReorderLevel),
			UnitCostMinor:   input.UnitCostMinor,
			Currency:        currency,
			SupplierName:    input.SupplierName,
			Notes:           input.Notes,
			IsActive:        new(true),
		}

		if err := model.Create(tx, &item); err != nil {
			return err
		}

		subjectType, subjectID := audit.SubjectRef("inventory_item", item.ID)
		_, err := audit.Record(tx, audit.Input{
			TeamID:      &team.ID,
			ActorID:     &actor.ID,
			Action:      "inventory_item.created",
			SubjectType: subjectType,
			SubjectID:   subjectID,
			NewValues: map[string]any{
				"name":             item.Name,
				"category":         item.Category,
				"unit":             item.Unit,
				"current_quantity": formatDecimal2(item.CurrentQuantity),
			},
		})
		return err
	})
	if err != nil {
		return models.InventoryItem{}, err
	}

	return item, nil
}
