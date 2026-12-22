package commands

import (
	"context"

	"go.laravel.com/console"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	notifact "app/actions/notifications"
	"app/enums"
	"app/models"
)

// SendFarmTaskReminders notifies farm task assignees (or creators) when scheduled reminders are due.
type SendFarmTaskReminders struct{}

func (*SendFarmTaskReminders) Name() string { return "farmwell:send-task-reminders" }
func (*SendFarmTaskReminders) Description() string {
	return "Notify farm task assignees when their scheduled reminder is due"
}

func (*SendFarmTaskReminders) Run(ctx context.Context, c *console.Console) error {
	now := date.Now(ctx).UTC()
	teams, err := notifact.ReceivingNotificationTeams(ctx, "")
	if err != nil {
		return err
	}
	if len(teams) == 0 {
		return nil
	}

	teamIDs := make([]int64, 0, len(teams))
	for _, t := range teams {
		teamIDs = append(teamIDs, t.ID)
	}

	for {
		processed := 0
		if err := db.Transaction(ctx, func(txCtx context.Context) error {
			tasks, err := model.Query[models.FarmTask]().
				With("team", "assigned_to", "created_by").
				WhereIn("team_id", teamIDs).
				WhereNotNull("reminder_at").
				WhereNull("reminder_sent_at").
				WhereNotIn("status", []string{
					enums.FarmTaskStatusCompleted.String(),
					enums.FarmTaskStatusCancelled.String(),
					enums.FarmTaskStatusSkipped.String(),
				}).
				Where("reminder_at", "<=", now).
				OrderBy("id").
				Limit(100).
				LockForUpdate().
				Get(txCtx)
			if err != nil {
				return err
			}

			for _, task := range tasks {
				recipient := task.AssignedTo
				if task.AssignedToID == nil {
					recipient = task.CreatedBy
				}
				if recipient != nil && task.Team != nil {
					if _, err := notifact.QueueWorkspaceNotification(
						txCtx,
						*task.Team,
						*recipient,
						"task.reminder",
						"task.reminder:"+itoa(task.ID),
						task.ID,
						nil,
					); err != nil {
						return err
					}
				}

				if err := model.Update(txCtx, &task, db.Values{"reminder_sent_at": now}); err != nil {
					return err
				}
				processed++
			}
			return nil
		}); err != nil {
			return err
		}

		if processed < 100 {
			break
		}
	}

	return nil
}
