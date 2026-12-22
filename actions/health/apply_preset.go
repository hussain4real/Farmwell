package health

import (
	"context"
	"errors"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/actions/audit"
	"app/enums"
	"app/models"
	"app/support"
)

// ApplySchedulePreset mirrors App\Actions\Health\ApplyHealthSchedulePreset,
// seeding non-duplicate scheduled health events for a production cycle from
// support.FindHealthScheduleTemplate.
func ApplySchedulePreset(ctx context.Context, team *models.Team, cycle *models.ProductionCycle, actor *models.User, presetKey string) ([]models.HealthEvent, error) {
	if team == nil || cycle == nil || actor == nil {
		return nil, errors.New("team, cycle, and actor are required")
	}

	template, ok := support.FindHealthScheduleTemplate(presetKey)
	if !ok {
		return nil, ErrUnknownPreset
	}

	var created []models.HealthEvent
	err := db.Transaction(ctx, func(tx context.Context) error {
		lockedCycle, err := model.Query[models.ProductionCycle]().
			WhereEq("team_id", team.ID).
			WhereEq("id", cycle.ID).
			First(tx)
		if err != nil {
			return err
		}

		currency, err := resolveTeamCurrency(tx, team.ID)
		if err != nil {
			return err
		}

		baseDate := lockedCycle.PlannedStartOn
		if lockedCycle.ActualStartOn != nil && !lockedCycle.ActualStartOn.IsZero() {
			baseDate = *lockedCycle.ActualStartOn
		}

		created = make([]models.HealthEvent, 0, len(template.Events))
		for _, item := range template.Events {
			scheduledOn := baseDate.AddDays(item.DayOffset)

			exists, err := model.Query[models.HealthEvent]().
				WhereEq("team_id", team.ID).
				WhereEq("production_cycle_id", lockedCycle.ID).
				WhereEq("title", item.Title).
				WhereEq("scheduled_on", scheduledOn).
				Exists(tx)
			if err != nil {
				return err
			}
			if exists {
				continue
			}

			var productName *string
			if item.ProductName != "" {
				p := item.ProductName
				productName = &p
			}
			var withdrawalDays *int64
			if item.WithdrawalDays != nil {
				wd := int64(*item.WithdrawalDays)
				withdrawalDays = &wd
			}
			var notes *string
			if item.Notes != "" {
				n := item.Notes
				notes = &n
			}

			event := models.HealthEvent{
				TeamID:              team.ID,
				FarmID:              lockedCycle.FarmID,
				ProductionCycleID:   &lockedCycle.ID,
				RecordedByID:        &actor.ID,
				EventType:           item.EventType,
				Title:               item.Title,
				ProductName:         productName,
				AdministrationRoute: item.AdministrationRoute,
				ScheduledOn:         scheduledOn,
				WithdrawalDays:      withdrawalDays,
				Status:              enums.HealthEventStatusScheduled.String(),
				CostMinor:           0,
				Currency:            currency,
				Notes:               notes,
			}
			if err := model.Create(tx, &event); err != nil {
				return err
			}
			created = append(created, event)
		}

		subjectType, subjectID := audit.SubjectRef("production_cycle", lockedCycle.ID)
		_, err = audit.Record(tx, audit.Input{
			TeamID:      &team.ID,
			ActorID:     &actor.ID,
			Action:      "health_schedule.applied",
			SubjectType: subjectType,
			SubjectID:   subjectID,
			NewValues: map[string]any{
				"preset":        presetKey,
				"created_count": len(created),
			},
		})
		return err
	})
	if err != nil {
		return nil, err
	}

	return created, nil
}
