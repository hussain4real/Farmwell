package teams

import (
	"net/http"
	"regexp"
	"strings"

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

	if settingGroup == teamactions.InvestorModeSettingGroup &&
		settingKey == teamactions.InvestorModeSettingKey &&
		isTruthy(form.Value["enabled"]) {
		plan, err := teamactions.ResolveWorkspacePlan(r, team)
		if err != nil {
			return web.Fail(err)
		}
		if !plan.AllowsInvestorMode() {
			return web.Invalid("value", "Investor Transparency Mode requires the Investor / Pilot plan.")
		}
	}

	if _, err := teamactions.UpdateTeamSetting(r, team, user, settingGroup, settingKey, form.Value, form.Reason); err != nil {
		return web.Fail(err)
	}

	support.SuccessToast("Team setting updated.").Flash(r)
	return web.RedirectRoute("teams.edit", team)
}

func isTruthy(v any) bool {
	switch val := v.(type) {
	case bool:
		return val
	case string:
		s := strings.ToLower(strings.TrimSpace(val))
		return s != "" && s != "0" && s != "false" && s != "off" && s != "no"
	case int:
		return val != 0
	case int64:
		return val != 0
	case float64:
		return val != 0
	default:
		return false
	}
}
