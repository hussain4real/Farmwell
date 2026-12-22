package finance

import (
	"context"

	"go.laravel.com/model"

	"app/models"
	"app/support"
)

// DefaultFinanceCurrency is the fallback currency when no team setting exists.
const DefaultFinanceCurrency = "NGN"

// ResolveTeamFinanceCurrency returns the normalized 3-letter ISO finance currency for team.
// Mirrors App\Actions\Finance\ResolveTeamFinanceCurrency.
func ResolveTeamFinanceCurrency(ctx context.Context, team models.Team) (string, error) {
	if len(team.Settings) > 0 {
		for _, item := range team.Settings {
			if item.SettingGroup == "finance" && item.SettingKey == "default_currency" {
				return normalizeFinanceCurrencySetting(item.Value.V)
			}
		}
		return DefaultFinanceCurrency, nil
	}

	setting, err := model.Query[models.TeamSetting]().
		WhereEq("team_id", team.ID).
		WhereEq("setting_group", "finance").
		WhereEq("setting_key", "default_currency").
		First(ctx)
	if err != nil {
		if isNotFound(err) {
			return DefaultFinanceCurrency, nil
		}
		return "", err
	}

	return normalizeFinanceCurrencySetting(setting.Value.V)
}

func normalizeFinanceCurrencySetting(value map[string]any) (string, error) {
	raw := ""
	if s, ok := value["currency"].(string); ok {
		raw = s
	}

	normalized, err := support.NormalizeCurrency(raw, DefaultFinanceCurrency)
	if err != nil {
		return DefaultFinanceCurrency, nil
	}
	return normalized, nil
}
