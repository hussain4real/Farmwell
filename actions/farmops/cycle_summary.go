package farmops

import (
	"context"
	"fmt"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/model"

	"app/enums"
	"app/models"
	"app/policies"
	"app/services"
)

// CycleSummaryExport compiles the full printable/shareable summary for a production cycle.
type CycleSummaryExport struct {
	TeamName          string
	FarmName          string
	CycleName         string
	FarmTypeLabel     string
	Domain            string
	StatusLabel       string
	PlannedStartOn    string
	PlannedEndOn      *string
	BreedOrVariety    *string
	Commodities       string
	Units             string
	Telemetry         CycleTelemetry
	Profitability     *CycleProfitability
	Calculators       map[string]any
	RecentLogs        []models.ProductionLog
	ActiveWithdrawals []services.CycleWithdrawalHold
	GeneratedAt       string
	WhatsappText      string
}

// BuildCycleSummaryExport builds PDF and WhatsApp summary data for a cycle.
func BuildCycleSummaryExport(ctx context.Context, team models.Team, farm models.Farm, cycle models.ProductionCycle, actor models.User) (CycleSummaryExport, error) {
	loaded := cycle
	if err := model.Load(ctx, &loaded, "production_units", "commodities", "health_events"); err != nil {
		return CycleSummaryExport{}, err
	}

	telemetry, err := CalculateCycleTelemetry(ctx, loaded)
	if err != nil {
		return CycleSummaryExport{}, err
	}

	canViewFinance, err := policies.HasTeamPermission(ctx, &actor, &team, enums.TeamPermissionViewFinance)
	if err != nil {
		return CycleSummaryExport{}, err
	}

	var profitability *CycleProfitability
	if canViewFinance {
		p, err := BuildCycleProfitability(ctx, team, loaded)
		if err != nil {
			return CycleSummaryExport{}, err
		}
		profitability = &p
	}

	calculators, err := BuildCycleCalculators(ctx, team, loaded, telemetry, profitability)
	if err != nil {
		return CycleSummaryExport{}, err
	}

	recentLogs, err := model.Query[models.ProductionLog]().
		With("production_unit", "recorded_by").
		WhereEq("production_cycle_id", loaded.ID).
		OrderByDesc("log_date").
		OrderByDesc("id").
		Limit(15).
		Get(ctx)
	if err != nil {
		return CycleSummaryExport{}, err
	}

	today := date.Today(ctx)
	withdrawals := make([]services.CycleWithdrawalHold, 0)
	for _, ev := range loaded.HealthEvents {
		if ev.Status != enums.HealthEventStatusCompleted.String() || ev.CompletedOn == nil || ev.WithdrawalDays == nil || *ev.WithdrawalDays <= 0 {
			continue
		}
		endsOn := ev.CompletedOn.AddDays(int(*ev.WithdrawalDays))
		if !endsOn.After(today) {
			continue
		}
		endsStr := endsOn.String()
		withdrawals = append(withdrawals, services.CycleWithdrawalHold{
			Title:  ev.Title,
			EndsOn: &endsStr,
		})
	}

	commodityNames := make([]string, 0, len(loaded.Commodities))
	for _, c := range loaded.Commodities {
		commodityNames = append(commodityNames, c.Name)
	}
	unitNames := make([]string, 0, len(loaded.ProductionUnits))
	for _, u := range loaded.ProductionUnits {
		unitNames = append(unitNames, u.Name)
	}

	summary := CycleSummaryExport{
		TeamName:          team.Name,
		FarmName:          farm.Name,
		CycleName:         loaded.Name,
		FarmTypeLabel:     enums.FarmType(loaded.FarmType).Label(),
		Domain:            telemetry.Domain,
		StatusLabel:       enums.ProductionCycleStatus(loaded.Status).Label(),
		PlannedStartOn:    loaded.PlannedStartOn.String(),
		PlannedEndOn:      datePtrString(loaded.PlannedEndOn),
		BreedOrVariety:    loaded.BreedOrVariety,
		Commodities:       strings.Join(commodityNames, ", "),
		Units:             strings.Join(unitNames, ", "),
		Telemetry:         telemetry,
		Profitability:     profitability,
		Calculators:       calculators,
		RecentLogs:        recentLogs,
		ActiveWithdrawals: withdrawals,
		GeneratedAt:       date.Now(ctx).UTC().Format("2006-01-02 15:04"),
	}
	summary.WhatsappText = FormatCycleSummaryWhatsApp(summary)

	return summary, nil
}

// ToPDFData converts CycleSummaryExport to services.CycleSummaryData for GenerateCycleSummaryPDF.
func (s CycleSummaryExport) ToPDFData() services.CycleSummaryData {
	var currentCount *int
	if s.Telemetry.Stock.CurrentCount != nil {
		c := int(*s.Telemetry.Stock.CurrentCount)
		currentCount = &c
	}

	var fcr *string
	if s.Telemetry.Feeding.FCR != nil {
		str := fmt.Sprintf("%.2f", *s.Telemetry.Feeding.FCR)
		fcr = &str
	}

	var biomass *string
	if s.Telemetry.Feeding.EstimatedBiomassKg != nil {
		str := fmt.Sprintf("%.2f", *s.Telemetry.Feeding.EstimatedBiomassKg)
		biomass = &str
	}

	var ph *string
	if s.Telemetry.Aquaculture.LatestPh != nil {
		str := fmt.Sprintf("%.2f", *s.Telemetry.Aquaculture.LatestPh)
		ph = &str
	}

	var doStr *string
	if s.Telemetry.Aquaculture.LatestDissolvedOxygen != nil {
		str := fmt.Sprintf("%.2f", *s.Telemetry.Aquaculture.LatestDissolvedOxygen)
		doStr = &str
	}

	var profit *services.CycleProfitabilityData
	if s.Profitability != nil {
		var margin *string
		if s.Profitability.MarginPercent != nil {
			m := fmt.Sprintf("%.1f", *s.Profitability.MarginPercent)
			margin = &m
		}
		profit = &services.CycleProfitabilityData{
			Currency:       s.Profitability.Currency,
			DirectExpenses: s.Profitability.DirectExpenses,
			InventoryUsage: s.Profitability.InventoryUsage,
			HealthCosts:    s.Profitability.HealthCosts,
			HarvestLabour:  s.Profitability.HarvestLabour,
			TotalCost:      s.Profitability.TotalCost,
			NetRevenue:     s.Profitability.NetRevenue,
			GrossProfit:    s.Profitability.GrossProfit,
			MarginPercent:  margin,
		}
	}

	recentLogs := make([]services.CycleLogEntry, 0, len(s.RecentLogs))
	for _, l := range s.RecentLogs {
		var unitName *string
		if l.ProductionUnit != nil {
			u := l.ProductionUnit.Name
			unitName = &u
		}
		var recBy *string
		if l.RecordedBy != nil {
			r := l.RecordedBy.Name
			recBy = &r
		}
		notes := ""
		if l.Notes != nil {
			notes = *l.Notes
		}
		recentLogs = append(recentLogs, services.CycleLogEntry{
			LogDate:            l.LogDate.String(),
			ProductionUnitName: unitName,
			MortalityCount:     int(l.MortalityCount),
			FeedUsedKg:         decimalStringPtr(l.FeedUsedKg),
			EggsCollected:      intPtrFromInt64Ptr(l.EggsCollected),
			WaterPh:            decimalStringPtr(l.WaterPH),
			RainfallMm:         decimalStringPtr(l.RainfallMm),
			Notes:              notes,
			RecordedBy:         recBy,
		})
	}

	return services.CycleSummaryData{
		TeamName:       s.TeamName,
		FarmName:       s.FarmName,
		CycleName:      s.CycleName,
		FarmTypeLabel:  s.FarmTypeLabel,
		Domain:         s.Domain,
		StatusLabel:    s.StatusLabel,
		PlannedStartOn: s.PlannedStartOn,
		PlannedEndOn:   s.PlannedEndOn,
		Units:          s.Units,
		Commodities:    s.Commodities,
		Telemetry: services.CycleTelemetryData{
			AgeDays:  s.Telemetry.AgeDays,
			LogCount: s.Telemetry.LogCount,
			Stock: services.CycleStockTelemetry{
				CurrentCount:         currentCount,
				TotalMortality:       int(s.Telemetry.Stock.TotalMortality),
				TotalCulled:          int(s.Telemetry.Stock.TotalCulled),
				MortalityRatePercent: s.Telemetry.Stock.MortalityRatePercent,
			},
			Feeding: services.CycleFeedingTelemetry{
				TotalFeedKg:        fmt.Sprintf("%.2f", s.Telemetry.Feeding.TotalFeedKg),
				FCR:                fcr,
				EstimatedBiomassKg: biomass,
			},
			Poultry: services.CyclePoultryTelemetry{
				TotalEggs:   int(s.Telemetry.Poultry.TotalEggs),
				TotalCrates: fmt.Sprintf("%.1f", s.Telemetry.Poultry.TotalCrates),
			},
			Aquaculture: services.CycleAquacultureTelemetry{
				LatestPh:              ph,
				LatestDissolvedOxygen: doStr,
				WaterStatus:           s.Telemetry.Aquaculture.WaterStatus,
			},
			Crop: services.CycleCropTelemetry{
				CurrentGrowthStageLabel: s.Telemetry.Crop.CurrentGrowthStageLabel,
				StageProgressPercent:    s.Telemetry.Crop.StageProgressPercent,
				TotalRainfallMm:         fmt.Sprintf("%.1f", s.Telemetry.Crop.TotalRainfallMm),
				IrrigationCount:         s.Telemetry.Crop.IrrigationCount,
				LatestPestPressureLabel: s.Telemetry.Crop.LatestPestPressureLabel,
				TotalHarvestedQuantity:  fmt.Sprintf("%.2f", s.Telemetry.Crop.TotalHarvestedQuantity),
			},
		},
		ActiveWithdrawals: s.ActiveWithdrawals,
		Profitability:     profit,
		RecentLogs:        recentLogs,
		GeneratedAt:       s.GeneratedAt,
	}
}

// FormatCycleSummaryWhatsApp renders a compact WhatsApp summary matching BuildCycleSummaryExport::toWhatsappText.
func FormatCycleSummaryWhatsApp(summary CycleSummaryExport) string {
	t := summary.Telemetry
	lines := []string{
		fmt.Sprintf("*%s — %s*", summary.FarmName, summary.CycleName),
		fmt.Sprintf("%s · %s · Day %d", summary.FarmTypeLabel, summary.StatusLabel, t.AgeDays),
	}

	switch summary.Domain {
	case "poultry":
		current := "N/A"
		if t.Stock.CurrentCount != nil {
			current = itoa64(*t.Stock.CurrentCount)
		}
		mortRate := "0"
		if t.Stock.MortalityRatePercent != nil {
			mortRate = fmt.Sprintf("%g", *t.Stock.MortalityRatePercent)
		}
		fcr := "—"
		if t.Feeding.FCR != nil {
			fcr = fmt.Sprintf("%g", *t.Feeding.FCR)
		}
		lines = append(lines, fmt.Sprintf("Flock: %s birds | Mortality: %d (%s%%) | Feed: %g kg | FCR: %s",
			current, t.Stock.TotalMortality, mortRate, t.Feeding.TotalFeedKg, fcr))
		if t.Poultry.TotalEggs > 0 {
			lines = append(lines, fmt.Sprintf("Eggs: %d (%g crates)", t.Poultry.TotalEggs, t.Poultry.TotalCrates))
		}
	case "aquaculture":
		current := "N/A"
		if t.Stock.CurrentCount != nil {
			current = itoa64(*t.Stock.CurrentCount)
		}
		biomass := "—"
		if t.Feeding.EstimatedBiomassKg != nil {
			biomass = fmt.Sprintf("%g", *t.Feeding.EstimatedBiomassKg)
		}
		fcr := "—"
		if t.Feeding.FCR != nil {
			fcr = fmt.Sprintf("%g", *t.Feeding.FCR)
		}
		lines = append(lines, fmt.Sprintf("Stock: %s fish | Biomass: %s kg | Feed: %g kg | FCR: %s | Water: %s",
			current, biomass, t.Feeding.TotalFeedKg, fcr, strings.ToUpper(t.Aquaculture.WaterStatus)))
	case "crop":
		stage := "In progress"
		if t.Crop.CurrentGrowthStageLabel != nil {
			stage = *t.Crop.CurrentGrowthStageLabel
		}
		pest := "None"
		if t.Crop.LatestPestPressureLabel != nil {
			pest = *t.Crop.LatestPestPressureLabel
		}
		lines = append(lines, fmt.Sprintf("Stage: %s | Rainfall: %g mm | Pest: %s | Harvested: %g",
			stage, t.Crop.TotalRainfallMm, pest, t.Crop.TotalHarvestedQuantity))
	}

	if summary.Profitability != nil {
		p := summary.Profitability
		lines = append(lines, fmt.Sprintf("P&L (%s): Cost %s | Sales %s | Gross Profit %s",
			p.Currency, p.TotalCost, p.NetRevenue, p.GrossProfit))
	}

	return strings.Join(lines, "\n")
}
