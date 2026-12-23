package health

import (
	"errors"
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	healthactions "app/actions/health"
	invactions "app/actions/inventory"
	"app/enums"
	"app/middleware"
	"app/models"
	"app/policies"
	"app/support"
)

// StoreHealthEventForm validates POST /{current_team}/health requests.
type StoreHealthEventForm struct {
	teamID int64

	FarmID              int64                        `json:"farm_id"`
	ProductionCycleID   *int64                       `json:"production_cycle_id"`
	ProductionUnitID    *int64                       `json:"production_unit_id"`
	InventoryItemID     *int64                       `json:"inventory_item_id"`
	EventType           string                       `json:"event_type"`
	Title               string                       `json:"title"`
	ProductName         *string                      `json:"product_name"`
	Dosage              *string                      `json:"dosage"`
	AdministrationRoute *string                      `json:"administration_route"`
	ScheduledOn         string                       `json:"scheduled_on"`
	CompletedOn         *string                      `json:"completed_on"`
	WithdrawalDays      *int64                       `json:"withdrawal_days"`
	Status              validation.Sometimes[string] `json:"status"`
	AffectedCount       *int64                       `json:"affected_count"`
	Cost                any                          `json:"cost"`
	Notes               *string                      `json:"notes"`
}

func (f *StoreHealthEventForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.FarmID, rule.Required, model.Exists[models.Farm]().Where("team_id", f.teamID)),
		rule.Field(&f.ProductionCycleID, model.Exists[models.ProductionCycle]().Where("team_id", f.teamID)),
		rule.Field(&f.ProductionUnitID, model.Exists[models.ProductionUnit]().Where("team_id", f.teamID)),
		rule.Field(&f.InventoryItemID, model.Exists[models.InventoryItem]().Where("team_id", f.teamID)),
		rule.Field(&f.EventType, rule.Required, rule.In(enums.HealthEventTypeStringValues()...)),
		rule.Field(&f.Title, rule.Required, rule.Max(255)),
		rule.Field(&f.ProductName, rule.Max(150)),
		rule.Field(&f.Dosage, rule.Max(100)),
		rule.Field(&f.AdministrationRoute, rule.Max(100)),
		rule.Field(&f.ScheduledOn, rule.Required, rule.Date),
		rule.Field(&f.CompletedOn, rule.Date),
		rule.Field(&f.WithdrawalDays, rule.Min(0), rule.Max(365)),
		rule.Field(&f.Status, rule.In(enums.HealthEventStatusStringValues()...)),
		rule.Field(&f.AffectedCount, rule.Min(0)),
		rule.Field(&f.Cost, nonNegativeMoneyRule("cost")),
		rule.Field(&f.Notes, rule.Max(2000)),
	)
}

// UpdateHealthEventForm validates PATCH /{current_team}/health/{health_event} requests.
type UpdateHealthEventForm struct {
	Status                validation.Sometimes[string]  `json:"status"`
	CompletedOn           validation.Sometimes[*string] `json:"completed_on"`
	AffectedCount         validation.Sometimes[*int64]  `json:"affected_count"`
	Cost                  validation.Sometimes[any]     `json:"cost"`
	OutcomeNotes          validation.Sometimes[*string] `json:"outcome_notes"`
	InventoryQuantityUsed any                           `json:"inventory_quantity_used"`
}

func (f *UpdateHealthEventForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Status, rule.Required, rule.In(enums.HealthEventStatusStringValues()...)),
		rule.Field(&f.CompletedOn, rule.Date),
		rule.Field(&f.AffectedCount, rule.Min(0)),
		rule.Field(&f.Cost, nonNegativeMoneyRule("cost")),
		rule.Field(&f.OutcomeNotes, rule.Max(2000)),
		rule.Field(&f.InventoryQuantityUsed, minDecimalRule("0.01", "inventory quantity used")),
	)
}

// Index renders the health schedule and withdrawal tracking page for the current team.
func Index(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	team := middleware.CurrentTeam(r)
	if user == nil || team == nil {
		return web.Abort(http.StatusNotFound)
	}

	if err := auth.Authorize(r, policies.ViewFieldWork(team)); err != nil {
		return web.Fail(err)
	}

	props, err := healthactions.BuildPageData(r, team, user)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("health/Index", inertia.Props(props))
}

// Store creates a scheduled or completed health event within the current team.
func Store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	team := middleware.CurrentTeam(r)
	if user == nil || team == nil {
		return web.Abort(http.StatusNotFound)
	}

	if err := auth.Authorize(r, policies.ManageFarmOperations(team)); err != nil {
		return web.Fail(err)
	}

	form := StoreHealthEventForm{teamID: team.ID}
	if err := r.ValidateInto(&form); err != nil {
		return web.Fail(err)
	}

	scheduledOn, err := parseDateString(form.ScheduledOn)
	if err != nil {
		return web.Invalid("scheduled_on", "The scheduled on field must be a valid date.")
	}
	completedOn, err := parseOptionalDate(form.CompletedOn)
	if err != nil {
		return web.Invalid("completed_on", "The completed on field must be a valid date.")
	}

	costMinor, _, err := parseRawMoneyMinor(form.Cost)
	if err != nil {
		return web.Invalid("cost", "The cost field must be a non-negative amount with up to two decimal places.")
	}

	status := enums.HealthEventStatusScheduled
	if form.Status.Present && form.Status.Value != "" {
		status = enums.HealthEventStatus(form.Status.Value)
	}

	if _, err := healthactions.CreateEvent(r, team, user, healthactions.CreateEventInput{
		FarmID:              form.FarmID,
		ProductionCycleID:   form.ProductionCycleID,
		ProductionUnitID:    form.ProductionUnitID,
		InventoryItemID:     form.InventoryItemID,
		EventType:           enums.HealthEventType(form.EventType),
		Title:               form.Title,
		ProductName:         form.ProductName,
		Dosage:              form.Dosage,
		AdministrationRoute: form.AdministrationRoute,
		ScheduledOn:         scheduledOn,
		CompletedOn:         completedOn,
		WithdrawalDays:      form.WithdrawalDays,
		Status:              status,
		AffectedCount:       form.AffectedCount,
		CostMinor:           costMinor,
		Notes:               form.Notes,
	}); err != nil {
		if vErr, ok := errors.AsType[*invactions.ValidationError](err); ok {
			return web.Invalid(vErr.Field, vErr.Message)
		}
		return web.Fail(err)
	}

	support.SuccessToast("Health event scheduled.").Flash(r)
	return web.Back()
}

// Update updates a team-scoped health event and optionally deducts linked inventory stock on completion.
func Update(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	team := middleware.CurrentTeam(r)
	if user == nil || team == nil {
		return web.Abort(http.StatusNotFound)
	}

	event, errResp := resolveHealthEvent(r, team)
	if errResp != nil {
		return errResp
	}

	if err := auth.Authorize(r, policies.ManageFieldWork(team)); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[UpdateHealthEventForm]()
	if err != nil {
		return web.Fail(err)
	}

	input := healthactions.UpdateEventInput{
		Status:        form.Status,
		AffectedCount: form.AffectedCount,
		OutcomeNotes:  form.OutcomeNotes,
	}

	if form.CompletedOn.Present {
		completedOn, err := parseOptionalDate(form.CompletedOn.Value)
		if err != nil {
			return web.Invalid("completed_on", "The completed on field must be a valid date.")
		}
		input.CompletedOn = validation.Sometimes[*date.Date]{Value: completedOn, Present: true}
	}

	if form.Cost.Present {
		minor, hasCost, err := parseRawMoneyMinor(form.Cost.Value)
		if err != nil {
			return web.Invalid("cost", "The cost field must be a non-negative amount with up to two decimal places.")
		}
		if hasCost {
			input.CostMinor = validation.Sometimes[int64]{Value: minor, Present: true}
		}
	}

	if form.InventoryQuantityUsed != nil {
		qty, present, err := parseRawDecimal(form.InventoryQuantityUsed)
		if err != nil {
			return web.Invalid("inventory_quantity_used", "The inventory quantity used field must be a number.")
		}
		if present {
			input.InventoryQuantityUsed = qty
		}
	}

	if _, err := healthactions.UpdateEvent(r, team, event, user, input); err != nil {
		if vErr, ok := errors.AsType[*invactions.ValidationError](err); ok {
			return web.Invalid(vErr.Field, vErr.Message)
		}
		if _, missing := errors.AsType[*db.NotFoundError](err); missing {
			return web.Abort(http.StatusNotFound)
		}
		return web.Fail(err)
	}

	support.SuccessToast("Health event updated.").Flash(r)
	return web.Back()
}

func resolveHealthEvent(r *web.Request, team *models.Team) (*models.HealthEvent, *web.Response) {
	id, err := r.PathInt("health_event")
	if err != nil || id <= 0 {
		return nil, web.Abort(http.StatusNotFound)
	}

	event, err := model.Query[models.HealthEvent]().
		WhereEq("team_id", team.ID).
		WhereEq("id", id).
		First(r)
	if err != nil {
		if _, missing := errors.AsType[*db.NotFoundError](err); missing {
			return nil, web.Abort(http.StatusNotFound)
		}
		return nil, web.Fail(err)
	}

	return &event, nil
}
