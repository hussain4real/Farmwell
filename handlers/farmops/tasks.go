package farmops

import (
	"net/url"
	"strconv"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	farmopsact "app/actions/farmops"
	"app/enums"
	"app/middleware"
	"app/models"
	"app/policies"
	"app/support"
)

// FarmTasksIndex serves GET /{current_team}/farm-tasks.
func FarmTasksIndex(r *web.Request) *web.Response {
	user, team, errResp := resolveTeamContext(r)
	if errResp != nil {
		return errResp
	}
	if resp := canViewFieldWork(r, user, team); resp != nil {
		return resp
	}

	props, err := farmopsact.BuildTaskCalendarPageData(r, *team, *user, r.Request)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("farm-tasks/Index", props)
}

// FarmTaskStore serves POST /{current_team}/farm-tasks.
func FarmTaskStore(r *web.Request) *web.Response {
	user, team, errResp := resolveTeamContext(r)
	if errResp != nil {
		return errResp
	}
	if resp := canManageFieldWork(r, user, team); resp != nil {
		return resp
	}

	data, _, err := parseInputMap(r)
	if err != nil {
		return web.Invalid("title", "Invalid request body.")
	}

	errs := map[string]string{}
	farmID, ok := mapInt64Ptr(data, "farm_id")
	if !ok || farmID == nil || *farmID <= 0 {
		errs["farm_id"] = "The farm field is required."
	} else {
		exists, err := recordExistsForTeam(r, "farms", team.ID, *farmID)
		if err != nil {
			return web.Fail(err)
		}
		if !exists {
			errs["farm_id"] = "The selected farm does not belong to this team."
		}
	}

	unitID, ok := mapInt64Ptr(data, "production_unit_id")
	if !ok {
		errs["production_unit_id"] = "Invalid production unit ID."
	} else if unitID != nil && farmID != nil {
		exists, err := recordExistsForTeam(r, "production_units", team.ID, *unitID, [2]any{"farm_id", *farmID})
		if err != nil {
			return web.Fail(err)
		}
		if !exists {
			errs["production_unit_id"] = "The production unit must belong to the selected farm."
		}
	}

	cycleID, ok := mapInt64Ptr(data, "production_cycle_id")
	if !ok {
		errs["production_cycle_id"] = "Invalid production cycle ID."
	} else if cycleID != nil && farmID != nil {
		exists, err := recordExistsForTeam(r, "production_cycles", team.ID, *cycleID, [2]any{"farm_id", *farmID})
		if err != nil {
			return web.Fail(err)
		}
		if !exists {
			errs["production_cycle_id"] = "The production cycle must belong to the selected farm."
		}
	}

	assignedToID, ok := mapInt64Ptr(data, "assigned_to_id")
	if !ok {
		errs["assigned_to_id"] = "Invalid assigned user ID."
	} else if assignedToID != nil {
		assignee, err := model.Find[models.User](r, *assignedToID)
		if err != nil {
			if isNotFound(err) {
				errs["assigned_to_id"] = "The assigned user does not exist."
			} else {
				return web.Fail(err)
			}
		} else {
			canOps, err := policies.HasTeamPermission(r, &assignee, team, enums.TeamPermissionViewFarmOperations)
			if err != nil {
				return web.Fail(err)
			}
			canField, err := policies.HasTeamPermission(r, &assignee, team, enums.TeamPermissionManageFieldWork)
			if err != nil {
				return web.Fail(err)
			}
			if !canOps && !canField {
				errs["assigned_to_id"] = "The assigned user must belong to this team and be able to view farm tasks."
			}
		}
	}

	title := mapString(data, "title")
	if title == "" {
		errs["title"] = "The title field is required."
	} else {
		validateLength(errs, "title", title, 255)
	}
	plannedFor, ok := mapDatePtr(data, "planned_for")
	if !ok {
		errs["planned_for"] = "Invalid planned date."
	}
	dueOn, ok := mapDatePtr(data, "due_on")
	if !ok || dueOn == nil {
		errs["due_on"] = "The due date field is required."
	}
	reminderAt, ok := mapTimePtr(data, "reminder_at")
	if !ok {
		errs["reminder_at"] = "Invalid reminder timestamp."
	}

	status := mapString(data, "status")
	statusEnum := enums.FarmTaskStatus(status)
	if mapHas(data, "status") && !statusEnum.Valid() {
		errs["status"] = "The selected status is invalid."
	}
	reason := mapStringPtr(data, "status_reason")
	if statusEnum.Valid() && statusEnum.RequiresReason() && reason == nil {
		errs["status_reason"] = "A reason is required for this task status."
	}
	validateLength(errs, "activity_type", mapString(data, "activity_type"), 100)
	validateLength(errs, "description", mapString(data, "description"), 2000)
	validateLength(errs, "status_reason", mapString(data, "status_reason"), 2000)

	if len(errs) > 0 {
		return invalidMap(errs)
	}

	task, err := farmopsact.CreateFarmTask(r, *team, *user, farmopsact.CreateFarmTaskInput{
		FarmID:            *farmID,
		ProductionUnitID:  unitID,
		ProductionCycleID: cycleID,
		AssignedToID:      assignedToID,
		Title:             title,
		ActivityType:      mapStringPtr(data, "activity_type"),
		Description:       mapStringPtr(data, "description"),
		PlannedFor:        plannedFor,
		DueOn:             *dueOn,
		ReminderAt:        reminderAt,
		Status:            status,
		StatusReason:      reason,
		InvestorVisible:   mapBool(data, "investor_visible"),
	})
	if err != nil {
		return handleActionError(err)
	}

	taskURL := middleware.TeamPath(team.Slug, "farm-tasks?task="+itoa64(task.ID))
	support.SuccessToast("Task scheduled.").
		Description(task.Title).
		Action("View task", taskURL, "get", nil, false).
		Flash(r)

	return redirectToTaskCalendar(r, team.Slug)
}

// FarmTaskUpdateStatus serves PATCH /{current_team}/farm-tasks/{farm_task}/status.
func FarmTaskUpdateStatus(r *web.Request) *web.Response {
	user, team, errResp := resolveTeamContext(r)
	if errResp != nil {
		return errResp
	}
	if resp := canManageFieldWork(r, user, team); resp != nil {
		return resp
	}
	task, errResp := resolveTask(r, team.ID, "farm_task")
	if errResp != nil {
		return errResp
	}

	data, _, err := parseInputMap(r)
	if err != nil {
		return web.Invalid("status", "Invalid request body.")
	}

	errs := map[string]string{}
	status := enums.FarmTaskStatus(mapString(data, "status"))
	if !status.Valid() {
		errs["status"] = "The selected status is invalid."
	}
	reason := mapStringPtr(data, "status_reason")
	if status.Valid() && status.RequiresReason() && reason == nil {
		errs["status_reason"] = "A reason is required for this task status."
	}
	validateLength(errs, "status_reason", mapString(data, "status_reason"), 2000)

	if len(errs) > 0 {
		return invalidMap(errs)
	}

	if _, err := farmopsact.UpdateFarmTaskStatus(r, *team, task, *user, status, reason); err != nil {
		return handleActionError(err)
	}

	support.SuccessToast("Task status updated.").Flash(r)
	return redirectToTaskCalendar(r, team.Slug)
}

func redirectToTaskCalendar(r *web.Request, teamSlug string) *web.Response {
	q := url.Values{}
	if rawFarm := r.URL.Query().Get("calendar_farm"); rawFarm != "" {
		if n, err := strconv.Atoi(rawFarm); err == nil && n >= 1 {
			q.Set("farm", strconv.Itoa(n))
		}
	}
	if rawStatus := r.URL.Query().Get("calendar_status"); rawStatus != "" {
		if rawStatus == "overdue" || enums.FarmTaskStatus(rawStatus).Valid() {
			q.Set("status", rawStatus)
		}
	}
	if rawPage := r.URL.Query().Get("calendar_page"); rawPage != "" {
		if n, err := strconv.Atoi(rawPage); err == nil && n >= 2 {
			q.Set("page", strconv.Itoa(n))
		}
	}
	target := "farm-tasks"
	if encoded := q.Encode(); encoded != "" {
		target += "?" + encoded
	}
	return teamRedirect(teamSlug, target)
}
