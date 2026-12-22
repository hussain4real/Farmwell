package finance

import (
	"regexp"
	"strings"

	"go.laravel.com/web"

	"app/actions/teams"
	"app/enums"
	"app/support"
)

var financeCurrencyPattern = regexp.MustCompile(`^[A-Z]{3}$`)

// UpdateCurrency updates the team's default finance currency setting.
// Mirrors App\Http\Controllers\Finance\FinanceSettingController::updateCurrency.
func UpdateCurrency(r *web.Request) *web.Response {
	user, team, errResp := resolveFinanceContext(r)
	if errResp != nil {
		return errResp
	}
	if errResp := requireFinancePermission(r, user, team, enums.TeamPermissionManageFinance); errResp != nil {
		return errResp
	}

	in, err := parseRequestInput(r)
	if err != nil {
		return handleFinanceError(err)
	}

	raw := in.string("currency")
	if strings.TrimSpace(raw) == "" {
		return web.Invalid("currency", "The currency field is required.")
	}
	if len(raw) != 3 || !financeCurrencyPattern.MatchString(raw) {
		return web.Invalid("currency", "The currency must be a 3-letter uppercase ISO code.")
	}

	reason := "Finance default currency changed."
	if _, err := teams.UpdateTeamSetting(
		r,
		team,
		user,
		"finance",
		"default_currency",
		map[string]any{"currency": raw},
		&reason,
	); err != nil {
		return handleFinanceError(err)
	}

	support.SuccessToast("Finance currency updated.").Flash(r)
	return redirectFinance(team.Slug, "finance")
}
