package farmops

import (
	"context"
	"math"

	"go.laravel.com/model"

	"app/enums"
	"app/models"
	"app/support"
)

// CycleProfitability holds per-cycle integer minor-unit P&L and formatted decimal amounts.
type CycleProfitability struct {
	Currency                  string   `json:"currency"`
	DirectExpensesMinor       int64    `json:"directExpensesMinor"`
	DirectExpenses            string   `json:"directExpenses"`
	InventoryUsageMinor       int64    `json:"inventoryUsageMinor"`
	InventoryUsage            string   `json:"inventoryUsage"`
	HealthCostsMinor          int64    `json:"healthCostsMinor"`
	HealthCosts               string   `json:"healthCosts"`
	HarvestLabourMinor        int64    `json:"harvestLabourMinor"`
	HarvestLabour             string   `json:"harvestLabour"`
	TotalCostMinor            int64    `json:"totalCostMinor"`
	TotalCost                 string   `json:"totalCost"`
	NetRevenueMinor           int64    `json:"netRevenueMinor"`
	NetRevenue                string   `json:"netRevenue"`
	GrossProfitMinor          int64    `json:"grossProfitMinor"`
	GrossProfit               string   `json:"grossProfit"`
	MarginPercent             *float64 `json:"marginPercent"`
	CostPerLiveUnitMinor      *int64   `json:"costPerLiveUnitMinor"`
	CostPerLiveUnit           *string  `json:"costPerLiveUnit"`
	CostPerHarvestedUnitMinor *int64   `json:"costPerHarvestedUnitMinor"`
	CostPerHarvestedUnit      *string  `json:"costPerHarvestedUnit"`
}

// BuildCycleProfitability computes per-cycle cost, revenue, gross margin, and unit economics.
func BuildCycleProfitability(ctx context.Context, team models.Team, cycle models.ProductionCycle) (CycleProfitability, error) {
	currency, err := ResolveTeamCurrency(ctx, team)
	if err != nil {
		return CycleProfitability{}, err
	}

	expenses, err := model.Query[models.Expense]().
		WhereEq("production_cycle_id", cycle.ID).
		WhereEq("currency", currency).
		WhereIn("status", enums.ExpenseStatusSpendableValues()).
		Get(ctx)
	if err != nil {
		return CycleProfitability{}, err
	}
	var directExpensesMinor int64
	for _, e := range expenses {
		directExpensesMinor += e.AmountMinor
	}

	movements, err := model.Query[models.InventoryMovement]().
		WhereEq("production_cycle_id", cycle.ID).
		WhereEq("currency", currency).
		WhereEq("movement_type", enums.InventoryMovementTypeUsage.String()).
		WhereNull("expense_id").
		Get(ctx)
	if err != nil {
		return CycleProfitability{}, err
	}
	var inventoryUsageMinor int64
	for _, m := range movements {
		inventoryUsageMinor += m.TotalCostMinor
	}

	healthEvents, err := model.Query[models.HealthEvent]().
		WhereEq("production_cycle_id", cycle.ID).
		WhereEq("currency", currency).
		Get(ctx)
	if err != nil {
		return CycleProfitability{}, err
	}
	var healthCostsMinor int64
	for _, h := range healthEvents {
		healthCostsMinor += h.CostMinor
	}

	harvests, err := model.Query[models.HarvestRecord]().
		WhereEq("production_cycle_id", cycle.ID).
		Get(ctx)
	if err != nil {
		return CycleProfitability{}, err
	}
	var harvestLabourMinor int64
	var totalHarvested float64
	for _, h := range harvests {
		totalHarvested += h.Quantity.Float64()
		if h.Currency == currency {
			harvestLabourMinor += h.LabourCostMinor
		}
	}

	totalCostMinor := directExpensesMinor + inventoryUsageMinor + healthCostsMinor + harvestLabourMinor

	sales, err := model.Query[models.SaleRecord]().
		WhereEq("production_cycle_id", cycle.ID).
		WhereEq("currency", currency).
		Get(ctx)
	if err != nil {
		return CycleProfitability{}, err
	}
	var netRevenueMinor int64
	for _, s := range sales {
		netRevenueMinor += s.NetAmountMinor
	}

	grossProfitMinor := netRevenueMinor - totalCostMinor
	var marginPercent *float64
	if netRevenueMinor > 0 {
		m := roundFloat((float64(grossProfitMinor)/float64(netRevenueMinor))*100, 1)
		marginPercent = &m
	}

	var costPerLiveMinor *int64
	var costPerLiveStr *string
	if cycle.CurrentStockCount != nil && *cycle.CurrentStockCount > 0 {
		v := int64(math.Round(float64(totalCostMinor) / float64(*cycle.CurrentStockCount)))
		s := support.ToDecimal(v)
		costPerLiveMinor = &v
		costPerLiveStr = &s
	}

	var costPerHarvestMinor *int64
	var costPerHarvestStr *string
	if totalHarvested > 0 {
		v := int64(math.Round(float64(totalCostMinor) / totalHarvested))
		s := support.ToDecimal(v)
		costPerHarvestMinor = &v
		costPerHarvestStr = &s
	}

	return CycleProfitability{
		Currency:                  currency,
		DirectExpensesMinor:       directExpensesMinor,
		DirectExpenses:            support.ToDecimal(directExpensesMinor),
		InventoryUsageMinor:       inventoryUsageMinor,
		InventoryUsage:            support.ToDecimal(inventoryUsageMinor),
		HealthCostsMinor:          healthCostsMinor,
		HealthCosts:               support.ToDecimal(healthCostsMinor),
		HarvestLabourMinor:        harvestLabourMinor,
		HarvestLabour:             support.ToDecimal(harvestLabourMinor),
		TotalCostMinor:            totalCostMinor,
		TotalCost:                 support.ToDecimal(totalCostMinor),
		NetRevenueMinor:           netRevenueMinor,
		NetRevenue:                support.ToDecimal(netRevenueMinor),
		GrossProfitMinor:          grossProfitMinor,
		GrossProfit:               support.ToDecimal(grossProfitMinor),
		MarginPercent:             marginPercent,
		CostPerLiveUnitMinor:      costPerLiveMinor,
		CostPerLiveUnit:           costPerLiveStr,
		CostPerHarvestedUnitMinor: costPerHarvestMinor,
		CostPerHarvestedUnit:      costPerHarvestStr,
	}, nil
}
