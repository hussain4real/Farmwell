package farmops

import (
	"context"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/actions/audit"
	"app/actions/notifications"
	"app/enums"
	"app/middleware"
	"app/models"
)

// CreateFarmTaskInput holds validated attributes for creating a field task.
type CreateFarmTaskInput struct {
	FarmID            int64
	ProductionUnitID  *int64
	ProductionCycleID *int64
	AssignedToID      *int64
	Title             string
	ActivityType      *string
	Description       *string
	PlannedFor        *date.Date
	DueOn             date.Date
	ReminderAt        *time.Time
	Status            string
	StatusReason      *string
	InvestorVisible   bool
}

// CreateFarmTask creates a calendar task, records an audit event, notifies the assignee,
// and signals the queued work deadline when reminder_at is set.
func CreateFarmTask(ctx context.Context, team models.Team, actor models.User, input CreateFarmTaskInput) (models.FarmTask, error) {
	status := strings.TrimSpace(input.Status)
	if status == "" {
		status = enums.FarmTaskStatusPlanned.String()
	}

	var reminderAt *time.Time
	if input.ReminderAt != nil {
		utc := input.ReminderAt.UTC()
		reminderAt = &utc
	}

	var task models.FarmTask
	err := db.Transaction(ctx, func(txCtx context.Context) error {
		if err := requireFarmInTeam(txCtx, team.ID, input.FarmID); err != nil {
			return err
		}
		if err := requireOptionalUnitInFarm(txCtx, team.ID, input.FarmID, int64PtrVal(input.ProductionUnitID), "production_unit_id"); err != nil {
			return err
		}
		if err := requireOptionalCycleInFarm(txCtx, team.ID, input.FarmID, int64PtrVal(input.ProductionCycleID), "production_cycle_id"); err != nil {
			return err
		}
		if err := requireOptionalTeamMember(txCtx, team.ID, int64PtrVal(input.AssignedToID), "assigned_to_id"); err != nil {
			return err
		}

		task = models.FarmTask{
			TeamID:            team.ID,
			FarmID:            input.FarmID,
			ProductionUnitID:  int64PtrVal(input.ProductionUnitID),
			ProductionCycleID: int64PtrVal(input.ProductionCycleID),
			AssignedToID:      int64PtrVal(input.AssignedToID),
			CreatedByID:       &actor.ID,
			Title:             strings.TrimSpace(input.Title),
			ActivityType:      strPtrOrNil(input.ActivityType),
			Description:       strPtrOrNil(input.Description),
			PlannedFor:        input.PlannedFor,
			DueOn:             input.DueOn,
			ReminderAt:        reminderAt,
			Status:            status,
			StatusReason:      strPtrOrNil(input.StatusReason),
			InvestorVisible:   input.InvestorVisible,
		}
		if err := model.Create(txCtx, &task); err != nil {
			return err
		}

		subjectType, subjectID := audit.SubjectRef("farm_task", task.ID)
		if _, err := audit.Record(txCtx, audit.Input{
			TeamID:      &team.ID,
			ActorID:     &actor.ID,
			Action:      "farm_task.created",
			SubjectType: subjectType,
			SubjectID:   subjectID,
			NewValues: map[string]any{
				"farm_id":             task.FarmID,
				"production_unit_id":  task.ProductionUnitID,
				"production_cycle_id": task.ProductionCycleID,
				"title":               task.Title,
				"activity_type":       task.ActivityType,
				"due_on":              task.DueOn.String(),
				"status":              task.Status,
				"status_reason":       task.StatusReason,
			},
		}); err != nil {
			return err
		}

		if task.AssignedToID != nil {
			assignee, err := model.Find[models.User](txCtx, *task.AssignedToID)
			if err != nil && !isNotFound(err) {
				return err
			}
			if err == nil {
				if _, err := notifications.QueueWorkspaceNotification(
					txCtx,
					team,
					assignee,
					"task.assigned",
					"task.assigned:"+itoa64(task.ID),
					task.ID,
					nil,
				); err != nil {
					return err
				}
			}
		}

		if task.ReminderAt != nil {
			middleware.SignalNotificationDueAt(txCtx, *task.ReminderAt)
		}

		return nil
	})
	if err != nil {
		return models.FarmTask{}, err
	}

	return task, nil
}

// UpdateFarmTaskStatus updates a task's status/reason, tracks completion metadata, and writes an audit event.
func UpdateFarmTaskStatus(
	ctx context.Context,
	team models.Team,
	task models.FarmTask,
	actor models.User,
	status enums.FarmTaskStatus,
	reason *string,
) (models.FarmTask, error) {
	if task.TeamID != team.ID {
		return models.FarmTask{}, &db.NotFoundError{Table: "farm_tasks"}
	}

	cleanReason := strPtrOrNil(reason)

	var updated models.FarmTask
	err := db.Transaction(ctx, func(txCtx context.Context) error {
		locked, err := model.Query[models.FarmTask]().
			WhereEq("team_id", team.ID).
			WhereEq("id", task.ID).
			LockForUpdate().
			First(txCtx)
		if err != nil {
			return err
		}

		oldValues := map[string]any{
			"status":          locked.Status,
			"status_reason":   locked.StatusReason,
			"completed_at":    locked.CompletedAt,
			"completed_by_id": locked.CompletedByID,
		}

		var completedAt *time.Time
		var completedByID *int64
		if status == enums.FarmTaskStatusCompleted {
			now := date.Now(txCtx).UTC()
			completedAt = &now
			completedByID = &actor.ID
		}

		if err := model.Update(txCtx, &locked, db.Values{
			"status":          status.String(),
			"status_reason":   cleanReason,
			"completed_at":    completedAt,
			"completed_by_id": completedByID,
		}); err != nil {
			return err
		}

		updated, err = model.Find[models.FarmTask](txCtx, locked.ID)
		if err != nil {
			return err
		}

		if updated.ReminderAt != nil && updated.ReminderSentAt == nil {
			middleware.SignalNotificationDueAt(txCtx, *updated.ReminderAt)
		}

		subjectType, subjectID := audit.SubjectRef("farm_task", updated.ID)
		_, err = audit.Record(txCtx, audit.Input{
			TeamID:      &team.ID,
			ActorID:     &actor.ID,
			Action:      "farm_task.status_updated",
			SubjectType: subjectType,
			SubjectID:   subjectID,
			OldValues:   oldValues,
			NewValues: map[string]any{
				"status":          updated.Status,
				"status_reason":   updated.StatusReason,
				"completed_at":    updated.CompletedAt,
				"completed_by_id": updated.CompletedByID,
			},
			Reason: cleanReason,
		})
		return err
	})
	if err != nil {
		return models.FarmTask{}, err
	}

	return updated, nil
}
