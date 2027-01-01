package farmops

import (
	"context"
	"math"

	"go.laravel.com/model"

	"app/enums"
	"app/models"
	"app/support"
)

// BuildCycleCalculators computes enterprise-specific advisory calculators for a production cycle.
func BuildCycleCalculators(
	ctx context.Context,
	team models.Team,
	cycle models.ProductionCycle,
	telemetry CycleTelemetry,
	profitability *CycleProfitability,
) (map[string]any, error) {
	domain := enums.ProductionLogDomainFromFarmType(enums.FarmType(cycle.FarmType))

	var aqua, poultry, crop any
	switch domain {
	case enums.ProductionLogDomainAquaculture:
		if v := buildAquacultureCalculator(cycle, telemetry); v != nil {
			aqua = v
		}
	case enums.ProductionLogDomainPoultry:
		if v := buildPoultryCalculator(cycle, telemetry); v != nil {
			poultry = v
		}
	case enums.ProductionLogDomainCrop:
		v, err := buildCropCalculator(ctx, team, cycle, telemetry, profitability)
		if err != nil {
			return nil, err
		}
		if v != nil {
			crop = v
		}
	}

	return map[string]any{
		"aquaculture": aqua,
		"poultry":     poultry,
		"crop":        crop,
	}, nil
}

func buildAquacultureCalculator(cycle models.ProductionCycle, telemetry CycleTelemetry) map[string]any {
	var currentStock int64
	if telemetry.Stock.CurrentCount != nil {
		currentStock = *telemetry.Stock.CurrentCount
	} else if cycle.CurrentStockCount != nil {
		currentStock = *cycle.CurrentStockCount
	}

	avgWeightG := 15.0
	if telemetry.Feeding.LatestAverageWeightG != nil {
		avgWeightG = *telemetry.Feeding.LatestAverageWeightG
	} else if cycle.InitialAverageWeightG != nil {
		avgWeightG = cycle.InitialAverageWeightG.Float64()
	}

	estimatedBiomassKg := roundFloat((float64(currentStock)*avgWeightG)/1000, 2)

	var bodyWeightPct float64
	var pelletSize string
	var mealsPerDay int
	switch {
	case avgWeightG < 10.0:
		bodyWeightPct, pelletSize, mealsPerDay = 8.0, "1.5-2mm", 4
	case avgWeightG < 50.0:
		bodyWeightPct, pelletSize, mealsPerDay = 5.0, "2-3mm", 3
	case avgWeightG < 200.0:
		bodyWeightPct, pelletSize, mealsPerDay = 3.5, "3-4mm", 2
	case avgWeightG < 500.0:
		bodyWeightPct, pelletSize, mealsPerDay = 2.5, "4-6mm", 2
	default:
		bodyWeightPct, pelletSize, mealsPerDay = 1.8, "6-8mm", 2
	}

	recommendedDailyFeedKg := roundFloat(estimatedBiomassKg*(bodyWeightPct/100), 2)
	actualDailyFeedKg := telemetry.Feeding.AverageDailyFeedKg

	feedingStatus := "no_data"
	if actualDailyFeedKg > 0 && recommendedDailyFeedKg > 0 {
		switch {
		case actualDailyFeedKg < recommendedDailyFeedKg*0.8:
			feedingStatus = "underfeeding"
		case actualDailyFeedKg > recommendedDailyFeedKg*1.2:
			feedingStatus = "overfeeding"
		default:
			feedingStatus = "on_track"
		}
	}

	return map[string]any{
		"currentStock":           currentStock,
		"avgWeightG":             roundFloat(avgWeightG, 1),
		"estimatedBiomassKg":     estimatedBiomassKg,
		"bodyWeightPercent":      bodyWeightPct,
		"pelletSizeMm":           pelletSize,
		"mealsPerDay":            mealsPerDay,
		"recommendedDailyFeedKg": recommendedDailyFeedKg,
		"actualDailyFeedKg":      actualDailyFeedKg,
		"feedingStatus":          feedingStatus,
	}
}

func buildPoultryCalculator(cycle models.ProductionCycle, telemetry CycleTelemetry) map[string]any {
	ageDays := telemetry.AgeDays
	var currentStock int64
	if telemetry.Stock.CurrentCount != nil {
		currentStock = *telemetry.Stock.CurrentCount
	} else if cycle.CurrentStockCount != nil {
		currentStock = *cycle.CurrentStockCount
	}

	isLayer := cycle.EnterpriseSubtype != nil && enums.EnterpriseSubtype(*cycle.EnterpriseSubtype) == enums.EnterpriseSubtypeLayer

	var currentPhase string
	var nextPhase *string
	var nextTransitionDay *int
	var gramsPerBird int

	if isLayer {
		switch {
		case ageDays <= 56:
			np := "Grower Mash"
			nt := 57
			currentPhase, nextPhase, nextTransitionDay, gramsPerBird = "Chick Mash", &np, &nt, 35
		case ageDays <= 126:
			np := "Layers Mash"
			nt := 127
			currentPhase, nextPhase, nextTransitionDay, gramsPerBird = "Grower Mash", &np, &nt, 75
		default:
			currentPhase, gramsPerBird = "Layers Mash", 115
		}
	} else {
		switch {
		case ageDays <= 14:
			np := "Broiler Grower Mash"
			nt := 15
			currentPhase, nextPhase, nextTransitionDay, gramsPerBird = "Broiler Starter Mash", &np, &nt, 45
		case ageDays <= 28:
			np := "Broiler Finisher Pellets"
			nt := 29
			currentPhase, nextPhase, nextTransitionDay, gramsPerBird = "Broiler Grower Mash", &np, &nt, 105
		default:
			currentPhase, gramsPerBird = "Broiler Finisher Pellets", 155
		}
	}

	var daysToNext *int
	if nextTransitionDay != nil {
		d := max(0, *nextTransitionDay-ageDays)
		daysToNext = &d
	}

	return map[string]any{
		"isLayer":                isLayer,
		"ageDays":                ageDays,
		"currentStock":           currentStock,
		"currentPhase":           currentPhase,
		"nextPhase":              nextPhase,
		"daysToNextPhase":        daysToNext,
		"gramsPerBird":           gramsPerBird,
		"recommendedDailyFeedKg": roundFloat((float64(currentStock)*float64(gramsPerBird))/1000, 2),
		"actualDailyFeedKg":      telemetry.Feeding.AverageDailyFeedKg,
	}
}

func buildCropCalculator(
	ctx context.Context,
	team models.Team,
	cycle models.ProductionCycle,
	telemetry CycleTelemetry,
	profitability *CycleProfitability,
) (map[string]any, error) {
	loaded := cycle
	if len(loaded.ProductionUnits) == 0 {
		if err := model.Load(ctx, &loaded, "production_units"); err != nil {
			return nil, err
		}
	}

	totalArea, areaUnit := sumUnitsArea(loaded.ProductionUnits, "units")
	currency, err := ResolveTeamCurrency(ctx, team)
	if err != nil {
		return nil, err
	}

	var costPerArea *string
	var revenuePerArea *string
	if totalArea > 0 && profitability != nil {
		c := support.ToDecimal(int64(math.Round(float64(profitability.TotalCostMinor) / totalArea)))
		r := support.ToDecimal(int64(math.Round(float64(profitability.NetRevenueMinor) / totalArea)))
		costPerArea = &c
		revenuePerArea = &r
	}

	siblings, err := model.Query[models.ProductionCycle]().
		With("production_units").
		WhereEq("farm_id", cycle.FarmID).
		WhereEq("farm_type", cycle.FarmType).
		OrderByDesc("planned_start_on").
		Limit(5).
		Get(ctx)
	if err != nil {
		return nil, err
	}

	comparisons := make([]map[string]any, 0, len(siblings))
	for _, other := range siblings {
		otherArea, otherUnit := sumUnitsArea(other.ProductionUnits, areaUnit)
		otherTelemetry := telemetry
		if other.ID != cycle.ID {
			otherTelemetry, err = CalculateCycleTelemetry(ctx, other)
			if err != nil {
				return nil, err
			}
		}

		var otherProfit *CycleProfitability
		if profitability != nil {
			if other.ID == cycle.ID {
				otherProfit = profitability
			} else {
				p, err := BuildCycleProfitability(ctx, team, other)
				if err != nil {
					return nil, err
				}
				otherProfit = &p
			}
		}

		var otherCostPerArea *string
		var otherMargin *float64
		if otherProfit != nil {
			otherMargin = otherProfit.MarginPercent
			if otherArea > 0 {
				c := support.ToDecimal(int64(math.Round(float64(otherProfit.TotalCostMinor) / otherArea)))
				otherCostPerArea = &c
			}
		}

		comparisons = append(comparisons, map[string]any{
			"id":                other.ID,
			"name":              other.Name,
			"season":            other.Season,
			"statusLabel":       enums.ProductionCycleStatus(other.Status).Label(),
			"isCurrent":         other.ID == cycle.ID,
			"totalArea":         otherArea,
			"areaUnit":          otherUnit,
			"harvestedQuantity": otherTelemetry.Crop.TotalHarvestedQuantity,
			"yieldPerArea":      otherTelemetry.Crop.YieldPerUnitArea,
			"costPerArea":       otherCostPerArea,
			"marginPercent":     otherMargin,
		})
	}

	return map[string]any{
		"totalArea":         totalArea,
		"areaUnit":          areaUnit,
		"currency":          currency,
		"yieldPerArea":      telemetry.Crop.YieldPerUnitArea,
		"costPerArea":       costPerArea,
		"revenuePerArea":    revenuePerArea,
		"seasonComparisons": comparisons,
	}, nil
}

func sumUnitsArea(units []models.ProductionUnit, fallbackUnit string) (float64, string) {
	var sum float64
	unit := fallbackUnit
	foundUnit := false
	for _, u := range units {
		if u.Size != nil {
			sum += u.Size.Float64()
		}
		if !foundUnit && u.SizeUnit != nil && *u.SizeUnit != "" {
			unit = *u.SizeUnit
			foundUnit = true
		}
	}
	return roundFloat(sum, 2), unit
}
