package health

import (
	"errors"
	"fmt"
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	healthactions "app/actions/health"
	"app/middleware"
	"app/models"
	"app/policies"
	"app/support"
)

// ApplyHealthPresetForm validates POST /{current_team}/farms/{farm}/production-cycles/{production_cycle}/health-presets.
type ApplyHealthPresetForm struct {
	PresetKey string `json:"preset_key"`
}

func (f *ApplyHealthPresetForm) Rules() validation.Rules {
	ordered := support.OrderedHealthScheduleTemplates()
	keys := make([]string, len(ordered))
	for i, t := range ordered {
		keys[i] = t.Key
	}

	return validation.For(f,
		rule.Field(&f.PresetKey, rule.Required, rule.In(keys...)),
	)
}

// StorePreset applies a health schedule preset template to a team- and farm-scoped production cycle.
func StorePreset(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	team := middleware.CurrentTeam(r)
	if user == nil || team == nil {
		return web.Abort(http.StatusNotFound)
	}

	farmID, err := r.PathInt("farm")
	if err != nil || farmID <= 0 {
		return web.Abort(http.StatusNotFound)
	}
	cycleID, err := r.PathInt("production_cycle")
	if err != nil || cycleID <= 0 {
		return web.Abort(http.StatusNotFound)
	}

	farm, err := model.Query[models.Farm]().
		WhereEq("team_id", team.ID).
		WhereEq("id", farmID).
		First(r)
	if err != nil {
		if _, missing := errors.AsType[*db.NotFoundError](err); missing {
			return web.Abort(http.StatusNotFound)
		}
		return web.Fail(err)
	}

	cycle, err := model.Query[models.ProductionCycle]().
		WhereEq("team_id", team.ID).
		WhereEq("farm_id", farm.ID).
		WhereEq("id", cycleID).
		First(r)
	if err != nil {
		if _, missing := errors.AsType[*db.NotFoundError](err); missing {
			return web.Abort(http.StatusNotFound)
		}
		return web.Fail(err)
	}

	if err := auth.Authorize(r, policies.ManageFarmOperations(team)); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[ApplyHealthPresetForm]()
	if err != nil {
		return web.Fail(err)
	}

	created, err := healthactions.ApplySchedulePreset(r, team, &cycle, user, form.PresetKey)
	if err != nil {
		if errors.Is(err, healthactions.ErrUnknownPreset) {
			return web.Invalid("preset_key", "The selected preset key is invalid.")
		}
		if _, missing := errors.AsType[*db.NotFoundError](err); missing {
			return web.Abort(http.StatusNotFound)
		}
		return web.Fail(err)
	}

	support.SuccessToast(fmt.Sprintf("Applied schedule preset (%d events added).", len(created))).Flash(r)
	return web.Back()
}
