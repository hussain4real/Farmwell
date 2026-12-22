package inventory

import (
	"cmp"
	"context"
	"slices"

	"go.laravel.com/date"
	"go.laravel.com/model"

	"app/enums"
	"app/models"
	"app/policies"
	"app/support"
)

// BuildPageData mirrors App\Actions\Inventory\BuildInventoryPageData.
func BuildPageData(ctx context.Context, team *models.Team, user *models.User) (map[string]any, error) {
	permissions, err := policies.UserTeamPermissions(ctx, user, team)
	if err != nil {
		return nil, err
	}

	currency, err := resolveTeamCurrency(ctx, team.ID)
	if err != nil {
		return nil, err
	}

	items, err := model.Query[models.InventoryItem]().
		With("farm").
		WhereEq("team_id", team.ID).
		OrderBy("name").
		Get(ctx)
	if err != nil {
		return nil, err
	}

	movements, err := model.Query[models.InventoryMovement]().
		With("inventory_item", "farm", "production_cycle", "recorded_by").
		WhereEq("team_id", team.ID).
		OrderByDesc("movement_date").
		OrderByDesc("id").
		Limit(30).
		Get(ctx)
	if err != nil {
		return nil, err
	}

	var totalItems int
	var lowStockCount int
	var totalValueMinor int64
	itemPayloads := make([]map[string]any, 0, len(items))
	for _, item := range items {
		if boolValue(item.IsActive, false) {
			totalItems++
			totalValueMinor += StockValueMinor(item)
		}
		if IsLowStock(item) {
			lowStockCount++
		}
		itemPayloads = append(itemPayloads, ItemPayload(item))
	}

	sinceDate := date.Today(ctx).AddDays(-30)
	usageMovements, err := model.Query[models.InventoryMovement]().
		WhereEq("team_id", team.ID).
		WhereEq("movement_type", enums.InventoryMovementTypeUsage.String()).
		Where("movement_date", ">=", sinceDate).
		Get(ctx)
	if err != nil {
		return nil, err
	}

	var recentUsageCostMinor int64
	for _, m := range usageMovements {
		recentUsageCostMinor += m.TotalCostMinor
	}

	movementPayloads := make([]map[string]any, 0, len(movements))
	for _, movement := range movements {
		movementPayloads = append(movementPayloads, MovementPayload(movement))
	}

	farms, err := model.Query[models.Farm]().
		With("production_cycles").
		WhereEq("team_id", team.ID).
		OrderBy("name").
		Get(ctx)
	if err != nil {
		return nil, err
	}

	farmPayloads := make([]map[string]any, 0, len(farms))
	for _, farm := range farms {
		cycles := slices.Clone(farm.ProductionCycles)
		slices.SortFunc(cycles, func(a, b models.ProductionCycle) int {
			if c := b.CreatedAt.Compare(a.CreatedAt); c != 0 {
				return c
			}
			return cmp.Compare(b.ID, a.ID)
		})

		cyclePayloads := make([]map[string]any, 0, len(cycles))
		for _, cycle := range cycles {
			cyclePayloads = append(cyclePayloads, map[string]any{
				"id":   cycle.ID,
				"name": cycle.Name,
			})
		}

		farmPayloads = append(farmPayloads, map[string]any{
			"id":               farm.ID,
			"name":             farm.Name,
			"productionCycles": cyclePayloads,
		})
	}

	return map[string]any{
		"permissions": permissions,
		"currency":    currency,
		"summary": map[string]any{
			"totalItems":           totalItems,
			"lowStockCount":        lowStockCount,
			"totalStockValueMinor": totalValueMinor,
			"totalStockValue":      support.ToDecimal(totalValueMinor),
			"recentUsageCostMinor": recentUsageCostMinor,
			"recentUsageCost":      support.ToDecimal(recentUsageCostMinor),
		},
		"items":     itemPayloads,
		"movements": movementPayloads,
		"farms":     farmPayloads,
		"options": map[string]any{
			"categories":    enums.InventoryCategoryOptions(),
			"movementTypes": enums.InventoryMovementTypeOptions(),
		},
	}, nil
}

// ItemPayload formats an InventoryItem for Inertia responses.
func ItemPayload(item models.InventoryItem) map[string]any {
	category := enums.InventoryCategory(item.Category)
	var farmName *string
	if item.Farm != nil {
		farmName = &item.Farm.Name
	}
	stockValue := StockValueMinor(item)

	return map[string]any{
		"id":              item.ID,
		"farmId":          item.FarmID,
		"farmName":        farmName,
		"name":            item.Name,
		"category":        category.String(),
		"categoryLabel":   category.Label(),
		"sku":             item.SKU,
		"unit":            item.Unit,
		"unitWeightKg":    optionalDecimal2(item.UnitWeightKg),
		"currentQuantity": formatDecimal2(item.CurrentQuantity),
		"reorderLevel":    formatDecimal2(item.ReorderLevel),
		"isLowStock":      IsLowStock(item),
		"unitCostMinor":   item.UnitCostMinor,
		"unitCost":        support.ToDecimal(item.UnitCostMinor),
		"stockValueMinor": stockValue,
		"stockValue":      support.ToDecimal(stockValue),
		"currency":        item.Currency,
		"supplierName":    item.SupplierName,
		"notes":           item.Notes,
		"isActive":        boolValue(item.IsActive, false),
	}
}

// MovementPayload formats an InventoryMovement for Inertia responses.
func MovementPayload(movement models.InventoryMovement) map[string]any {
	movementType := enums.InventoryMovementType(movement.MovementType)
	var itemName string
	var itemUnit string
	if movement.InventoryItem != nil {
		itemName = movement.InventoryItem.Name
		itemUnit = movement.InventoryItem.Unit
	}
	var farmName *string
	if movement.Farm != nil {
		farmName = &movement.Farm.Name
	}
	var cycleName *string
	if movement.ProductionCycle != nil {
		cycleName = &movement.ProductionCycle.Name
	}
	var recordedBy *string
	if movement.RecordedBy != nil {
		recordedBy = &movement.RecordedBy.Name
	}

	return map[string]any{
		"id":                  movement.ID,
		"inventoryItemId":     movement.InventoryItemID,
		"itemName":            itemName,
		"itemUnit":            itemUnit,
		"farmId":              movement.FarmID,
		"farmName":            farmName,
		"productionCycleId":   movement.ProductionCycleID,
		"productionCycleName": cycleName,
		"movementType":        movementType.String(),
		"movementTypeLabel":   movementType.Label(),
		"isDeduction":         movementType.IsDeduction(),
		"quantity":            formatDecimal2(movement.Quantity),
		"totalCostMinor":      movement.TotalCostMinor,
		"totalCost":           support.ToDecimal(movement.TotalCostMinor),
		"currency":            movement.Currency,
		"movementDate":        movement.MovementDate.String(),
		"reference":           movement.Reference,
		"notes":               movement.Notes,
		"recordedBy":          recordedBy,
	}
}
