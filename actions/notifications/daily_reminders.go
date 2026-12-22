package notifications

import (
	"context"
	"fmt"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/model"

	"app/enums"
	"app/models"
	notif "app/notifications"
)

// BuildDailyReminders constructs the daily operational reminder digest for a team,
// mirroring BuildDailyOperationalReminders.php and aquaculture water alerts from CalculateCycleTelemetry.php.
func BuildDailyReminders(ctx context.Context, team models.Team) (notif.Digest, error) {
	today := date.Today(ctx)
	horizon := today.AddDays(3)

	scheduledEvents, err := model.Query[models.HealthEvent]().
		With("farm", "production_cycle").
		WhereEq("team_id", team.ID).
		WhereEq("status", enums.HealthEventStatusScheduled.String()).
		WhereDate("scheduled_on", "<=", horizon.String()).
		OrderBy("scheduled_on").
		Get(ctx)
	if err != nil {
		return notif.Digest{}, err
	}

	overdueHealth := make([]notif.HealthEventAlertItem, 0)
	dueSoonHealth := make([]notif.HealthEventAlertItem, 0)
	for _, ev := range scheduledEvents {
		item := notif.HealthEventAlertItem{
			ID:          ev.ID,
			Title:       ev.Title,
			FarmName:    farmName(ev.Farm),
			CycleName:   cycleName(ev.ProductionCycle),
			ScheduledOn: ev.ScheduledOn.String(),
		}
		if ev.ScheduledOn.Before(today) {
			overdueHealth = append(overdueHealth, item)
		} else {
			dueSoonHealth = append(dueSoonHealth, item)
		}
	}

	completedEvents, err := model.Query[models.HealthEvent]().
		With("farm", "production_cycle").
		WhereEq("team_id", team.ID).
		WhereEq("status", enums.HealthEventStatusCompleted.String()).
		Get(ctx)
	if err != nil {
		return notif.Digest{}, err
	}

	activeWithdrawals := make([]notif.WithdrawalAlertItem, 0)
	for _, ev := range completedEvents {
		if ev.CompletedOn == nil || ev.WithdrawalDays == nil || *ev.WithdrawalDays <= 0 {
			continue
		}
		endsOn := ev.CompletedOn.AddDays(int(*ev.WithdrawalDays))
		if !endsOn.After(today) {
			continue
		}
		endsOnStr := endsOn.String()
		activeWithdrawals = append(activeWithdrawals, notif.WithdrawalAlertItem{
			ID:        ev.ID,
			Title:     ev.Title,
			FarmName:  farmName(ev.Farm),
			CycleName: cycleName(ev.ProductionCycle),
			EndsOn:    &endsOnStr,
		})
	}

	inventoryItems, err := model.Query[models.InventoryItem]().
		With("farm").
		WhereEq("team_id", team.ID).
		WhereEq("is_active", true).
		OrderBy("name").
		Get(ctx)
	if err != nil {
		return notif.Digest{}, err
	}

	lowStock := make([]notif.LowStockAlertItem, 0)
	for _, item := range inventoryItems {
		if item.IsActive != nil && !*item.IsActive {
			continue
		}
		if item.CurrentQuantity.Cmp(item.ReorderLevel) > 0 {
			continue
		}
		var fName *string
		if item.Farm != nil {
			s := item.Farm.Name
			fName = &s
		}
		lowStock = append(lowStock, notif.LowStockAlertItem{
			ID:              item.ID,
			Name:            item.Name,
			FarmName:        fName,
			CurrentQuantity: item.CurrentQuantity.String(),
			Unit:            item.Unit,
		})
	}

	aquaCycles, err := model.Query[models.ProductionCycle]().
		With("farm").
		WhereEq("team_id", team.ID).
		WhereEq("farm_type", enums.FarmTypeAquaculture.String()).
		WhereIn("status", []string{
			enums.ProductionCycleStatusActive.String(),
			enums.ProductionCycleStatusPlanned.String(),
		}).
		Get(ctx)
	if err != nil {
		return notif.Digest{}, err
	}

	waterAlerts := make([]notif.WaterQualityAlertItem, 0)
	for _, cycle := range aquaCycles {
		alerts, err := aquacultureWaterAlerts(ctx, cycle.ID)
		if err != nil {
			return notif.Digest{}, err
		}
		if len(alerts) > 0 {
			waterAlerts = append(waterAlerts, notif.WaterQualityAlertItem{
				CycleID:   cycle.ID,
				FarmID:    cycle.FarmID,
				FarmName:  farmName(cycle.Farm),
				CycleName: cycle.Name,
				Alerts:    alerts,
			})
		}
	}

	overdueTasksCount, err := model.Query[models.FarmTask]().
		WhereEq("team_id", team.ID).
		WhereNotIn("status", []string{
			enums.FarmTaskStatusCompleted.String(),
			enums.FarmTaskStatusCancelled.String(),
		}).
		WhereDate("due_on", "<", today.String()).
		Count(ctx)
	if err != nil {
		return notif.Digest{}, err
	}

	digest := notif.Digest{
		TeamName:            team.Name,
		Date:                today.String(),
		OverdueHealthEvents: overdueHealth,
		DueSoonHealthEvents: dueSoonHealth,
		ActiveWithdrawals:   activeWithdrawals,
		LowStockItems:       lowStock,
		WaterQualityAlerts:  waterAlerts,
		OverdueTasksCount:   overdueTasksCount,
		HasAlerts: len(overdueHealth) > 0 ||
			len(dueSoonHealth) > 0 ||
			len(activeWithdrawals) > 0 ||
			len(lowStock) > 0 ||
			len(waterAlerts) > 0 ||
			overdueTasksCount > 0,
	}
	digest.WhatsappText = formatDigestWhatsAppText(digest)

	return digest, nil
}

func aquacultureWaterAlerts(ctx context.Context, cycleID int64) ([]string, error) {
	logs, err := model.Query[models.ProductionLog]().
		WhereEq("production_cycle_id", cycleID).
		OrderBy("log_date").
		OrderBy("id").
		Get(ctx)
	if err != nil {
		return nil, err
	}

	var latest *models.ProductionLog
	for i := len(logs) - 1; i >= 0; i-- {
		row := logs[i]
		if row.WaterPH != nil || row.WaterTempC != nil || row.DissolvedOxygenMgL != nil || row.AmmoniaMgL != nil {
			latest = &row
			break
		}
	}
	if latest == nil {
		return nil, nil
	}

	alerts := make([]string, 0)
	if latest.WaterPH != nil {
		ph := latest.WaterPH.Float64()
		if ph < 6.5 || ph > 8.5 {
			alerts = append(alerts, fmt.Sprintf("pH %.2f is outside safe range (6.5-8.5)", ph))
		}
	}
	if latest.DissolvedOxygenMgL != nil {
		do := latest.DissolvedOxygenMgL.Float64()
		if do < 4.0 {
			alerts = append(alerts, fmt.Sprintf("Dissolved oxygen %.2f mg/L is low (target >= 4.0)", do))
		}
	}
	if latest.AmmoniaMgL != nil {
		ammonia := latest.AmmoniaMgL.Float64()
		if ammonia > 0.5 {
			alerts = append(alerts, fmt.Sprintf("Ammonia %.3f mg/L is elevated (target <= 0.5)", ammonia))
		}
	}
	if latest.WaterTempC != nil {
		temp := latest.WaterTempC.Float64()
		if temp < 24.0 || temp > 33.0 {
			alerts = append(alerts, fmt.Sprintf("Water temp %.1f°C is outside ideal 24-33°C range", temp))
		}
	}

	return alerts, nil
}

func formatDigestWhatsAppText(digest notif.Digest) string {
	lines := []string{fmt.Sprintf("Farmwell Daily Brief (%s) — %s", digest.Date, digest.TeamName)}

	for _, water := range digest.WaterQualityAlerts {
		lines = append(lines, fmt.Sprintf("• Water Alert [%s / %s]: %s", water.FarmName, water.CycleName, strings.Join(water.Alerts, "; ")))
	}
	for _, ev := range digest.OverdueHealthEvents {
		lines = append(lines, fmt.Sprintf("• Overdue Health [%s]: %s (due %s)", ev.FarmName, ev.Title, ev.ScheduledOn))
	}
	for _, ev := range digest.DueSoonHealthEvents {
		lines = append(lines, fmt.Sprintf("• Upcoming Health [%s]: %s (%s)", ev.FarmName, ev.Title, ev.ScheduledOn))
	}
	for _, w := range digest.ActiveWithdrawals {
		endsOn := "TBD"
		if w.EndsOn != nil && *w.EndsOn != "" {
			endsOn = *w.EndsOn
		}
		lines = append(lines, fmt.Sprintf("• Withdrawal Hold [%s]: %s until %s", w.FarmName, w.Title, endsOn))
	}
	for _, item := range digest.LowStockItems {
		lines = append(lines, fmt.Sprintf("• Low Stock: %s (%s %s left)", item.Name, item.CurrentQuantity, item.Unit))
	}
	if digest.OverdueTasksCount > 0 {
		lines = append(lines, fmt.Sprintf("• Overdue Tasks: %d", digest.OverdueTasksCount))
	}

	return strings.Join(lines, "\n")
}

func farmName(f *models.Farm) string {
	if f == nil {
		return ""
	}
	return f.Name
}

func cycleName(c *models.ProductionCycle) *string {
	if c == nil {
		return nil
	}
	s := c.Name
	return &s
}
