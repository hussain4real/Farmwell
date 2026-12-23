package teams

import (
	"errors"
	"net/http"
	"regexp"

	"go.laravel.com/auth"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	teamactions "app/actions/teams"
	"app/middleware"
	"app/models"
	"app/policies"
	"app/support"
)

var settingSegmentPattern = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// UpdateTeamSettingForm validates team-scoped setting updates.
type UpdateTeamSettingForm struct {
	Value  map[string]any `json:"value"`
	Reason *string        `json:"reason"`
}

func (f *UpdateTeamSettingForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Value, rule.Required),
		rule.Field(&f.Reason, rule.Max(500)),
	)
}

// UpdateSetting updates a team-scoped setting after enforcing regex segment checks,
// plan-lock rules, and investor-mode eligibility.
func UpdateSetting(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	team := middleware.CurrentTeam(r)
	if team == nil || user == nil {
		return web.Abort(http.StatusForbidden)
	}

	if err := auth.Authorize(r, policies.ManageSettings(team)); err != nil {
		return web.Fail(err)
	}

	settingGroup := r.PathValue("settingGroup")
	settingKey := r.PathValue("settingKey")
	if !settingSegmentPattern.MatchString(settingGroup) || !settingSegmentPattern.MatchString(settingKey) {
		return web.Abort(http.StatusNotFound)
	}

	if settingGroup == teamactions.WorkspacePlanSettingGroup && settingKey == teamactions.WorkspacePlanSettingKey {
		return web.Abort(http.StatusForbidden)
	}

	form, err := r.Validate[UpdateTeamSettingForm]()
	if err != nil {
		return web.Fail(err)
	}

	if _, err := teamactions.UpdateTeamSetting(r, team, user, settingGroup, settingKey, form.Value, form.Reason); err != nil {
		var vErr *teamactions.ValidationError
		if errors.As(err, &vErr) {
			return web.Invalid(vErr.Field, vErr.Message)
		}
		return web.Fail(err)
	}

	support.SuccessToast("Team setting updated.").Flash(r)
	return web.RedirectRoute("teams.edit", team)
}
