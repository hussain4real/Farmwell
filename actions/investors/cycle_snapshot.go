package investors

import (
	"context"
	"math"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"

	"app/enums"
	"app/models"
)

// BuildCycleSnapshot mirrors App\Actions\Investors\BuildInvestorCycleSnapshot.
func BuildCycleSnapshot(ctx context.Context, cycle models.ProductionCycle) (map[string]any, error) {
	farmType := enums.FarmType(cycle.FarmType)
	domain := enums.ProductionLogDomainFromFarmType(farmType)

	logs, err := model.Query[models.ProductionLog]().
		WhereEq("production_cycle_id", cycle.ID).
		WhereEq("team_id", cycle.TeamID).
		OrderBy("log_date").OrderBy("id").
		Get(ctx)
	if err != nil {
		return nil, err
	}

	now := date.Now(ctx).UTC()
	startDate := cycle.PlannedStartOn
	if cycle.ActualStartOn != nil {
		startDate = *cycle.ActualStartOn
	}
	endDate := date.Of(now)
	if cycle.ActualEndOn != nil {
		endDate = *cycle.ActualEndOn
	}
	ageDays := max(0, calendarDaysBetween(startDate, endDate))
	progressPercent := CalculateProgressPercent(ctx, cycle, &domain, &ageDays)

	var totalMortality, totalCulled, totalGradedOut int64
	var totalFeedKg, totalRainfallMm float64
	feedingDays := 0
	var totalEggs int64
	var latestWeightLog *float64
	var latestPest *string
	waterExchangeCount := 0
	irrigationCount := 0

	sixDaysAgo := date.Of(now).AddDays(-6)
	recentEggSum := int64(0)
	recentEggCount := 0

	for _, log := range logs {
		totalMortality += log.MortalityCount
		totalCulled += log.CullCount
		totalGradedOut += log.GradedOutCount
		if log.FeedUsedKg != nil {
			f := log.FeedUsedKg.Float64()
			totalFeedKg += f
			if f > 0 {
				feedingDays++
			}
		}
		if log.AverageWeightG != nil {
			w := log.AverageWeightG.Float64()
			latestWeightLog = &w
		}
		if log.EggsCollected != nil {
			totalEggs += *log.EggsCollected
			if !log.LogDate.Before(sixDaysAgo) {
				recentEggSum += *log.EggsCollected
				recentEggCount++
			}
		}
		if log.WaterExchanged {
			waterExchangeCount++
		}
		if log.RainfallMm != nil {
			totalRainfallMm += log.RainfallMm.Float64()
		}
		if log.IrrigationApplied {
			irrigationCount++
		}
		if log.PestPressure != nil {
			p := *log.PestPressure
			latestPest = &p
		}
	}

	var currentCount *int64
	if cycle.CurrentStockCount != nil {
		c := *cycle.CurrentStockCount
		currentCount = &c
	} else if cycle.InitialStockCount != nil {
		c := max(int64(0), *cycle.InitialStockCount-totalMortality-totalCulled-totalGradedOut)
		currentCount = &c
	}

	var mortalityRatePercent, survivalRatePercent *float64
	if cycle.InitialStockCount != nil && *cycle.InitialStockCount > 0 {
		m := roundTo(float64(totalMortality+totalCulled)/float64(*cycle.InitialStockCount)*100, 2)
		mortalityRatePercent = &m
		if currentCount != nil {
			s := roundTo(float64(*currentCount)/float64(*cycle.InitialStockCount)*100, 2)
			survivalRatePercent = &s
		}
	}

	totalFeedKg = roundTo(totalFeedKg, 2)
	if feedingDays < 1 {
		feedingDays = 1
	}
	averageDailyFeedKg := 0.0
	if totalFeedKg > 0 {
		averageDailyFeedKg = roundTo(totalFeedKg/float64(feedingDays), 2)
	}

	latestAverageWeightG := latestWeightLog
	if latestAverageWeightG == nil && cycle.InitialAverageWeightG != nil {
		w := cycle.InitialAverageWeightG.Float64()
		latestAverageWeightG = &w
	}

	var estimatedBiomassKg, fcr *float64
	if currentCount != nil && latestAverageWeightG != nil {
		b := roundTo(float64(*currentCount)*(*latestAverageWeightG)/1000.0, 2)
		estimatedBiomassKg = &b
	}
	if estimatedBiomassKg != nil && totalFeedKg > 0 && cycle.InitialStockCount != nil {
		initialWeight := 0.0
		if cycle.InitialAverageWeightG != nil {
			initialWeight = cycle.InitialAverageWeightG.Float64()
		}
		initialBiomassKg := float64(*cycle.InitialStockCount) * initialWeight / 1000.0
		weightGainKg := *estimatedBiomassKg - initialBiomassKg
		if weightGainKg > 0 {
			val := roundTo(totalFeedKg/weightGainKg, 2)
			fcr = &val
		}
	}

	var recentLayRatePercent *float64
	if recentEggCount > 0 && currentCount != nil && *currentCount > 0 {
		avgEggs := float64(recentEggSum) / float64(recentEggCount)
		rate := roundTo((avgEggs/float64(*currentCount))*100, 1)
		recentLayRatePercent = &rate
	}

	var latestPestPressure, latestPestPressureLabel *string
	if latestPest != nil {
		p := enums.PestPressure(*latestPest)
		if p.Valid() {
			latestPestPressure = latestPest
			lbl := p.Label()
			latestPestPressureLabel = &lbl
		}
	}

	var lastLoggedOn *string
	if len(logs) > 0 {
		s := logs[len(logs)-1].LogDate.String()
		lastLoggedOn = &s
	}

	var plannedEndOn *string
	if cycle.PlannedEndOn != nil {
		s := cycle.PlannedEndOn.String()
		plannedEndOn = &s
	}

	var growthStageLabel *string
	stageProgressPercent := progressPercent
	if cycle.CurrentGrowthStage != nil {
		gs := enums.CropGrowthStage(*cycle.CurrentGrowthStage)
		if gs.Valid() {
			lbl := gs.Label()
			growthStageLabel = &lbl
			stageProgressPercent = gs.ProgressPercentage()
		}
	}

	status := enums.ProductionCycleStatus(cycle.Status)

	return map[string]any{
		"cycleId":         cycle.ID,
		"cycleName":       cycle.Name,
		"season":          cycle.Season,
		"domain":          domain.String(),
		"domainLabel":     domain.Label(),
		"farmType":        cycle.FarmType,
		"farmTypeLabel":   farmType.Label(),
		"status":          cycle.Status,
		"statusLabel":     status.Label(),
		"plannedStartOn":  cycle.PlannedStartOn.String(),
		"plannedEndOn":    plannedEndOn,
		"ageDays":         ageDays,
		"progressPercent": progressPercent,
		"logCount":        len(logs),
		"lastLoggedOn":    lastLoggedOn,
		"stock": map[string]any{
			"initialCount":         cycle.InitialStockCount,
			"currentCount":         currentCount,
			"survivalRatePercent":  survivalRatePercent,
			"mortalityRatePercent": mortalityRatePercent,
		},
		"feeding": map[string]any{
			"totalFeedKg":          totalFeedKg,
			"averageDailyFeedKg":   averageDailyFeedKg,
			"latestAverageWeightG": latestAverageWeightG,
			"estimatedBiomassKg":   estimatedBiomassKg,
			"fcr":                  fcr,
		},
		"poultry": map[string]any{
			"totalEggs":            totalEggs,
			"totalCrates":          roundTo(float64(totalEggs)/30.0, 1),
			"recentLayRatePercent": recentLayRatePercent,
		},
		"aquaculture": waterTelemetry(logs, waterExchangeCount),
		"crop": map[string]any{
			"currentGrowthStage":      cycle.CurrentGrowthStage,
			"currentGrowthStageLabel": growthStageLabel,
			"stageProgressPercent":    stageProgressPercent,
			"totalRainfallMm":         roundTo(totalRainfallMm, 1),
			"irrigationCount":         irrigationCount,
			"latestPestPressure":      latestPestPressure,
			"latestPestPressureLabel": latestPestPressureLabel,
		},
		"series": buildSeries(logs),
	}, nil
}

// CalculateProgressPercent mirrors BuildInvestorCycleSnapshot::calculateProgressPercent.
func CalculateProgressPercent(ctx context.Context, cycle models.ProductionCycle, domain *enums.ProductionLogDomain, ageDays *int) int {
	d := enums.ProductionLogDomainFromFarmType(enums.FarmType(cycle.FarmType))
	if domain != nil {
		d = *domain
	}

	if d == enums.ProductionLogDomainCrop && cycle.CurrentGrowthStage != nil {
		gs := enums.CropGrowthStage(*cycle.CurrentGrowthStage)
		if gs.Valid() {
			return gs.ProgressPercentage()
		}
	}

	if cycle.PlannedEndOn != nil {
		age := 0
		if ageDays != nil {
			age = *ageDays
		} else {
			startDate := cycle.PlannedStartOn
			if cycle.ActualStartOn != nil {
				startDate = *cycle.ActualStartOn
			}
			endDate := date.Of(date.Now(ctx).UTC())
			if cycle.ActualEndOn != nil {
				endDate = *cycle.ActualEndOn
			}
			age = max(0, calendarDaysBetween(startDate, endDate))
		}

		plannedDays := max(1, calendarDaysBetween(cycle.PlannedStartOn, *cycle.PlannedEndOn))
		pct := int(math.Round(float64(age) / float64(plannedDays) * 100))
		return min(100, max(0, pct))
	}

	return 0
}

func waterTelemetry(logs []models.ProductionLog, exchangeCount int) map[string]any {
	var latest *models.ProductionLog
	for i := len(logs) - 1; i >= 0; i-- {
		l := logs[i]
		if l.WaterPH != nil || l.WaterTempC != nil || l.DissolvedOxygenMgL != nil || l.AmmoniaMgL != nil {
			latest = &logs[i]
			break
		}
	}

	status := "unknown"
	var ph, temp, doVal, ammonia *float64
	if latest != nil {
		status = "optimal"
		if latest.WaterPH != nil {
			v := latest.WaterPH.Float64()
			ph = &v
		}
		if latest.WaterTempC != nil {
			v := latest.WaterTempC.Float64()
			temp = &v
		}
		if latest.DissolvedOxygenMgL != nil {
			v := latest.DissolvedOxygenMgL.Float64()
			doVal = &v
		}
		if latest.AmmoniaMgL != nil {
			v := latest.AmmoniaMgL.Float64()
			ammonia = &v
		}

		if (ph != nil && (*ph < 6.5 || *ph > 8.5)) || (temp != nil && (*temp < 24.0 || *temp > 33.0)) {
			status = "warning"
		}
		if doVal != nil && *doVal < 4.0 {
			if *doVal < 3.0 {
				status = "critical"
			} else {
				status = "warning"
			}
		}
		if ammonia != nil && *ammonia > 0.5 {
			if *ammonia > 1.0 {
				status = "critical"
			} else if status != "critical" {
				status = "warning"
			}
		}
	}

	return map[string]any{
		"waterStatus":           status,
		"waterExchangeCount":    exchangeCount,
		"latestPh":              ph,
		"latestTempC":           temp,
		"latestDissolvedOxygen": doVal,
		"latestAmmonia":         ammonia,
	}
}

func buildSeries(logs []models.ProductionLog) map[string]any {
	start := 0
	if len(logs) > 14 {
		start = len(logs) - 14
	}
	recent := logs[start:]

	dates := make([]string, 0, len(recent))
	feedKg := make([]float64, 0, len(recent))
	eggs := make([]int64, 0, len(recent))
	rainfallMm := make([]float64, 0, len(recent))

	for _, log := range recent {
		t := time.Date(log.LogDate.Year, log.LogDate.Month, log.LogDate.Day, 0, 0, 0, 0, time.UTC)
		dates = append(dates, t.Format("Jan 2"))
		if log.FeedUsedKg != nil {
			feedKg = append(feedKg, log.FeedUsedKg.Float64())
		} else {
			feedKg = append(feedKg, 0)
		}
		if log.EggsCollected != nil {
			eggs = append(eggs, *log.EggsCollected)
		} else {
			eggs = append(eggs, 0)
		}
		if log.RainfallMm != nil {
			rainfallMm = append(rainfallMm, log.RainfallMm.Float64())
		} else {
			rainfallMm = append(rainfallMm, 0)
		}
	}

	return map[string]any{
		"dates":      dates,
		"feedKg":     feedKg,
		"eggs":       eggs,
		"rainfallMm": rainfallMm,
	}
}

func calendarDaysBetween(start, end date.Date) int {
	st := time.Date(start.Year, start.Month, start.Day, 0, 0, 0, 0, time.UTC)
	et := time.Date(end.Year, end.Month, end.Day, 0, 0, 0, 0, time.UTC)
	return int(et.Sub(st) / (24 * time.Hour))
}

func roundTo(val float64, places int) float64 {
	factor := math.Pow(10, float64(places))
	return math.Round(val*factor) / factor
}
