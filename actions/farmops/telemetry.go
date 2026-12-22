package farmops

import (
	"context"
	"fmt"
	"math"

	"go.laravel.com/date"
	"go.laravel.com/model"

	"app/enums"
	"app/models"
)

// StockTelemetry holds stock counts and mortality/survival metrics for a cycle.
type StockTelemetry struct {
	InitialCount         *int64   `json:"initialCount"`
	CurrentCount         *int64   `json:"currentCount"`
	TotalMortality       int64    `json:"totalMortality"`
	TotalCulled          int64    `json:"totalCulled"`
	TotalGradedOut       int64    `json:"totalGradedOut"`
	MortalityRatePercent *float64 `json:"mortalityRatePercent"`
	SurvivalRatePercent  *float64 `json:"survivalRatePercent"`
}

// FeedingTelemetry holds feed consumption, weight, biomass, and FCR KPIs.
type FeedingTelemetry struct {
	TotalFeedKg          float64  `json:"totalFeedKg"`
	AverageDailyFeedKg   float64  `json:"averageDailyFeedKg"`
	LatestAverageWeightG *float64 `json:"latestAverageWeightG"`
	EstimatedBiomassKg   *float64 `json:"estimatedBiomassKg"`
	FCR                  *float64 `json:"fcr"`
}

// PoultryTelemetry holds egg collection and lay-rate metrics.
type PoultryTelemetry struct {
	TotalEggs            int64    `json:"totalEggs"`
	TotalCrates          float64  `json:"totalCrates"`
	TotalDamagedEggs     int64    `json:"totalDamagedEggs"`
	DamagedRatePercent   float64  `json:"damagedRatePercent"`
	RecentLayRatePercent *float64 `json:"recentLayRatePercent"`
}

// AquacultureTelemetry holds water quality readings, status, and alert strings.
type AquacultureTelemetry struct {
	LatestPh              *float64 `json:"latestPh"`
	LatestTempC           *float64 `json:"latestTempC"`
	LatestDissolvedOxygen *float64 `json:"latestDissolvedOxygen"`
	LatestAmmonia         *float64 `json:"latestAmmonia"`
	WaterExchangeCount    int      `json:"waterExchangeCount"`
	WaterStatus           string   `json:"waterStatus"`
	WaterAlerts           []string `json:"waterAlerts"`
}

// CropTelemetry holds crop stage, moisture, pest/disease, and yield KPIs.
type CropTelemetry struct {
	CurrentGrowthStage      *string  `json:"currentGrowthStage"`
	CurrentGrowthStageLabel *string  `json:"currentGrowthStageLabel"`
	StageProgressPercent    int      `json:"stageProgressPercent"`
	TotalRainfallMm         float64  `json:"totalRainfallMm"`
	IrrigationCount         int      `json:"irrigationCount"`
	LatestPestPressure      *string  `json:"latestPestPressure"`
	LatestPestPressureLabel *string  `json:"latestPestPressureLabel"`
	HasHighPestAlert        bool     `json:"hasHighPestAlert"`
	ActiveDiseaseAlert      *string  `json:"activeDiseaseAlert"`
	TotalHarvestedQuantity  float64  `json:"totalHarvestedQuantity"`
	YieldPerUnitArea        *float64 `json:"yieldPerUnitArea"`
}

// CycleSeries holds the trailing 14-day chart series for a production cycle.
type CycleSeries struct {
	Dates           []string   `json:"dates"`
	FeedKg          []float64  `json:"feedKg"`
	Mortality       []int64    `json:"mortality"`
	Eggs            []int64    `json:"eggs"`
	DissolvedOxygen []*float64 `json:"dissolvedOxygen"`
	RainfallMm      []float64  `json:"rainfallMm"`
	InputQuantity   []float64  `json:"inputQuantity"`
}

// CycleTelemetry holds all computed operational KPIs for a production cycle.
type CycleTelemetry struct {
	Domain          string               `json:"domain"`
	DomainLabel     string               `json:"domainLabel"`
	AgeDays         int                  `json:"ageDays"`
	ProgressPercent int                  `json:"progressPercent"`
	LogCount        int                  `json:"logCount"`
	Stock           StockTelemetry       `json:"stock"`
	Feeding         FeedingTelemetry     `json:"feeding"`
	Poultry         PoultryTelemetry     `json:"poultry"`
	Aquaculture     AquacultureTelemetry `json:"aquaculture"`
	Crop            CropTelemetry        `json:"crop"`
	Series          CycleSeries          `json:"series"`
}

// CalculateCycleTelemetry computes domain-specific operational KPIs and 14-day chart series.
func CalculateCycleTelemetry(ctx context.Context, cycle models.ProductionCycle) (CycleTelemetry, error) {
	domain := enums.ProductionLogDomainFromFarmType(enums.FarmType(cycle.FarmType))

	logs, err := model.Query[models.ProductionLog]().
		WhereEq("production_cycle_id", cycle.ID).
		OrderBy("log_date").
		OrderBy("id").
		Get(ctx)
	if err != nil {
		return CycleTelemetry{}, err
	}

	startDate := cycle.PlannedStartOn
	if cycle.ActualStartOn != nil && !cycle.ActualStartOn.IsZero() {
		startDate = *cycle.ActualStartOn
	}
	endDate := date.Today(ctx)
	if cycle.ActualEndOn != nil && !cycle.ActualEndOn.IsZero() {
		endDate = *cycle.ActualEndOn
	}
	ageDays := max(0, startDate.DaysUntil(endDate))
	progressPercent := calculateProgressPercent(cycle, domain, ageDays)

	var totalMortality, totalCulled, totalGradedOut int64
	var feedSum float64
	feedingDays := 0
	var latestWeightG *float64
	var totalEggs, totalDamagedEggs int64
	recentEggCutoff := date.Today(ctx).AddDays(-6)
	var recentEggSum int64
	recentEggCount := 0
	var totalRainfall float64
	irrigationCount := 0
	var latestPest *string
	var latestDisease *string

	for _, l := range logs {
		totalMortality += l.MortalityCount
		totalCulled += l.CullCount
		totalGradedOut += l.GradedOutCount

		if l.FeedUsedKg != nil {
			fv := l.FeedUsedKg.Float64()
			feedSum += fv
			if fv > 0 {
				feedingDays++
			}
		}
		if l.AverageWeightG != nil {
			v := l.AverageWeightG.Float64()
			latestWeightG = &v
		}
		if l.EggsCollected != nil {
			totalEggs += *l.EggsCollected
			if !l.LogDate.Before(recentEggCutoff) {
				recentEggSum += *l.EggsCollected
				recentEggCount++
			}
		}
		if l.EggsDamaged != nil {
			totalDamagedEggs += *l.EggsDamaged
		}
		if l.RainfallMm != nil {
			totalRainfall += l.RainfallMm.Float64()
		}
		if l.IrrigationApplied {
			irrigationCount++
		}
		if l.PestPressure != nil && *l.PestPressure != "" {
			p := *l.PestPressure
			latestPest = &p
		}
		if l.DiseaseObserved != nil && *l.DiseaseObserved != "" {
			d := *l.DiseaseObserved
			latestDisease = &d
		}
	}

	if latestWeightG == nil && cycle.InitialAverageWeightG != nil {
		v := cycle.InitialAverageWeightG.Float64()
		latestWeightG = &v
	}

	initialCount := int64PtrVal(cycle.InitialStockCount)
	currentCount := int64PtrVal(cycle.CurrentStockCount)
	if currentCount == nil && initialCount != nil {
		computed := max(int64(0), *initialCount-totalMortality-totalCulled-totalGradedOut)
		currentCount = &computed
	}

	var mortalityRate *float64
	var survivalRate *float64
	if initialCount != nil && *initialCount > 0 {
		mr := roundFloat((float64(totalMortality+totalCulled)/float64(*initialCount))*100, 2)
		mortalityRate = &mr
		if currentCount != nil {
			sr := roundFloat((float64(*currentCount)/float64(*initialCount))*100, 2)
			survivalRate = &sr
		}
	}

	totalFeedKg := roundFloat(feedSum, 2)
	avgDailyFeedKg := 0.0
	if totalFeedKg > 0 {
		avgDailyFeedKg = roundFloat(totalFeedKg/float64(max(1, feedingDays)), 2)
	}

	var estimatedBiomassKg *float64
	if currentCount != nil && latestWeightG != nil {
		b := roundFloat((float64(*currentCount)*(*latestWeightG))/1000, 2)
		estimatedBiomassKg = &b
	}

	var fcr *float64
	if estimatedBiomassKg != nil && totalFeedKg > 0 && initialCount != nil {
		initWt := 0.0
		if cycle.InitialAverageWeightG != nil {
			initWt = cycle.InitialAverageWeightG.Float64()
		}
		initialBiomassKg := (float64(*initialCount) * initWt) / 1000
		weightGainKg := *estimatedBiomassKg - initialBiomassKg
		if weightGainKg > 0 {
			val := roundFloat(totalFeedKg/weightGainKg, 2)
			fcr = &val
		}
	}

	damagedRate := 0.0
	if totalEggs > 0 {
		damagedRate = roundFloat((float64(totalDamagedEggs)/float64(totalEggs))*100, 1)
	}
	var recentLayRate *float64
	if recentEggCount > 0 && currentCount != nil && *currentCount > 0 {
		avgDailyEggs := float64(recentEggSum) / float64(recentEggCount)
		lr := roundFloat((avgDailyEggs/float64(*currentCount))*100, 1)
		recentLayRate = &lr
	}

	harvests, err := model.Query[models.HarvestRecord]().
		WhereEq("production_cycle_id", cycle.ID).
		Get(ctx)
	if err != nil {
		return CycleTelemetry{}, err
	}
	var harvestedSum float64
	for _, h := range harvests {
		harvestedSum += h.Quantity.Float64()
	}
	totalHarvested := roundFloat(harvestedSum, 2)

	var units []models.ProductionUnit
	if len(cycle.ProductionUnits) > 0 {
		units = cycle.ProductionUnits
	} else {
		loaded := cycle
		if err := model.Load(ctx, &loaded, "production_units"); err == nil {
			units = loaded.ProductionUnits
		}
	}
	var totalArea float64
	for _, u := range units {
		if u.Size != nil {
			totalArea += u.Size.Float64()
		}
	}
	var yieldPerArea *float64
	if totalHarvested > 0 && totalArea > 0 {
		y := roundFloat(totalHarvested/totalArea, 2)
		yieldPerArea = &y
	}

	var growthStageLabel *string
	stageProgress := progressPercent
	if cycle.CurrentGrowthStage != nil && *cycle.CurrentGrowthStage != "" {
		gs := enums.CropGrowthStage(*cycle.CurrentGrowthStage)
		if gs.Valid() {
			lbl := gs.Label()
			growthStageLabel = &lbl
			stageProgress = gs.ProgressPercentage()
		}
	}

	var pestLabel *string
	highPest := false
	if latestPest != nil {
		pp := enums.PestPressure(*latestPest)
		if pp.Valid() {
			lbl := pp.Label()
			pestLabel = &lbl
			highPest = pp == enums.PestPressureHigh
		}
	}

	recentLogs := logs
	if len(recentLogs) > 14 {
		recentLogs = recentLogs[len(recentLogs)-14:]
	}

	return CycleTelemetry{
		Domain:          domain.String(),
		DomainLabel:     domain.Label(),
		AgeDays:         ageDays,
		ProgressPercent: progressPercent,
		LogCount:        len(logs),
		Stock: StockTelemetry{
			InitialCount:         initialCount,
			CurrentCount:         currentCount,
			TotalMortality:       totalMortality,
			TotalCulled:          totalCulled,
			TotalGradedOut:       totalGradedOut,
			MortalityRatePercent: mortalityRate,
			SurvivalRatePercent:  survivalRate,
		},
		Feeding: FeedingTelemetry{
			TotalFeedKg:          totalFeedKg,
			AverageDailyFeedKg:   avgDailyFeedKg,
			LatestAverageWeightG: latestWeightG,
			EstimatedBiomassKg:   estimatedBiomassKg,
			FCR:                  fcr,
		},
		Poultry: PoultryTelemetry{
			TotalEggs:            totalEggs,
			TotalCrates:          roundFloat(float64(totalEggs)/30.0, 1),
			TotalDamagedEggs:     totalDamagedEggs,
			DamagedRatePercent:   damagedRate,
			RecentLayRatePercent: recentLayRate,
		},
		Aquaculture: buildAquacultureTelemetry(logs),
		Crop: CropTelemetry{
			CurrentGrowthStage:      strPtrOrNil(cycle.CurrentGrowthStage),
			CurrentGrowthStageLabel: growthStageLabel,
			StageProgressPercent:    stageProgress,
			TotalRainfallMm:         roundFloat(totalRainfall, 1),
			IrrigationCount:         irrigationCount,
			LatestPestPressure:      latestPest,
			LatestPestPressureLabel: pestLabel,
			HasHighPestAlert:        highPest,
			ActiveDiseaseAlert:      latestDisease,
			TotalHarvestedQuantity:  totalHarvested,
			YieldPerUnitArea:        yieldPerArea,
		},
		Series: buildCycleSeries(recentLogs),
	}, nil
}

func calculateProgressPercent(cycle models.ProductionCycle, domain enums.ProductionLogDomain, ageDays int) int {
	if domain == enums.ProductionLogDomainCrop && cycle.CurrentGrowthStage != nil && *cycle.CurrentGrowthStage != "" {
		gs := enums.CropGrowthStage(*cycle.CurrentGrowthStage)
		if gs.Valid() {
			return gs.ProgressPercentage()
		}
	}
	if cycle.PlannedEndOn != nil && !cycle.PlannedEndOn.IsZero() {
		plannedDays := max(1, cycle.PlannedStartOn.DaysUntil(*cycle.PlannedEndOn))
		pct := int(math.Round((float64(ageDays) / float64(plannedDays)) * 100))
		return min(100, max(0, pct))
	}
	return 0
}

func buildAquacultureTelemetry(logs []models.ProductionLog) AquacultureTelemetry {
	var latest *models.ProductionLog
	exchangeCount := 0
	for i := range logs {
		if logs[i].WaterExchanged {
			exchangeCount++
		}
		if logs[i].WaterPH != nil || logs[i].WaterTempC != nil || logs[i].DissolvedOxygenMgL != nil || logs[i].AmmoniaMgL != nil {
			latest = &logs[i]
		}
	}

	alerts := []string{}
	status := "unknown"
	var ph, temp, doVal, ammonia *float64
	if latest != nil {
		status = "optimal"
		ph = floatFromDecimalPtr(latest.WaterPH)
		temp = floatFromDecimalPtr(latest.WaterTempC)
		doVal = floatFromDecimalPtr(latest.DissolvedOxygenMgL)
		ammonia = floatFromDecimalPtr(latest.AmmoniaMgL)

		if ph != nil && (*ph < 6.5 || *ph > 8.5) {
			alerts = append(alerts, fmt.Sprintf("pH %.2f is outside safe range (6.5-8.5)", *ph))
			status = "warning"
		}
		if doVal != nil && *doVal < 4.0 {
			alerts = append(alerts, fmt.Sprintf("Dissolved oxygen %.2f mg/L is low (target >= 4.0)", *doVal))
			if *doVal < 3.0 {
				status = "critical"
			} else {
				status = "warning"
			}
		}
		if ammonia != nil && *ammonia > 0.5 {
			alerts = append(alerts, fmt.Sprintf("Ammonia %.3f mg/L is elevated (target <= 0.5)", *ammonia))
			if *ammonia > 1.0 {
				status = "critical"
			} else {
				status = "warning"
			}
		}
		if temp != nil && (*temp < 24.0 || *temp > 33.0) {
			alerts = append(alerts, fmt.Sprintf("Water temp %.1f°C is outside ideal 24-33°C range", *temp))
			if status != "critical" {
				status = "warning"
			}
		}
	}

	return AquacultureTelemetry{
		LatestPh:              ph,
		LatestTempC:           temp,
		LatestDissolvedOxygen: doVal,
		LatestAmmonia:         ammonia,
		WaterExchangeCount:    exchangeCount,
		WaterStatus:           status,
		WaterAlerts:           alerts,
	}
}

func buildCycleSeries(recentLogs []models.ProductionLog) CycleSeries {
	n := len(recentLogs)
	dates := make([]string, 0, n)
	feedKg := make([]float64, 0, n)
	mortality := make([]int64, 0, n)
	eggs := make([]int64, 0, n)
	dissolvedOxygen := make([]*float64, 0, n)
	rainfallMm := make([]float64, 0, n)
	inputQty := make([]float64, 0, n)

	for _, l := range recentLogs {
		dates = append(dates, l.LogDate.Format("Jan 2"))
		fv := 0.0
		if l.FeedUsedKg != nil {
			fv = l.FeedUsedKg.Float64()
		}
		feedKg = append(feedKg, fv)
		mortality = append(mortality, l.MortalityCount+l.CullCount)
		ev := int64(0)
		if l.EggsCollected != nil {
			ev = *l.EggsCollected
		}
		eggs = append(eggs, ev)
		dissolvedOxygen = append(dissolvedOxygen, floatFromDecimalPtr(l.DissolvedOxygenMgL))
		rv := 0.0
		if l.RainfallMm != nil {
			rv = l.RainfallMm.Float64()
		}
		rainfallMm = append(rainfallMm, rv)
		iv := 0.0
		if l.InputAppliedQuantity != nil {
			iv = l.InputAppliedQuantity.Float64()
		}
		inputQty = append(inputQty, iv)
	}

	return CycleSeries{
		Dates:           dates,
		FeedKg:          feedKg,
		Mortality:       mortality,
		Eggs:            eggs,
		DissolvedOxygen: dissolvedOxygen,
		RainfallMm:      rainfallMm,
		InputQuantity:   inputQty,
	}
}
