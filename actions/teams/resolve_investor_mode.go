package teams

import (
	"context"
	"errors"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/enums"
	"app/models"
)

const (
	// InvestorModeSettingGroup is the team_settings group storing investor transparency mode.
	InvestorModeSettingGroup = "workspace"
	// InvestorModeSettingKey is the team_settings key storing investor transparency mode.
	InvestorModeSettingKey = "investor_mode"
)

// ResolveInvestorMode reports whether Investor Transparency Mode is enabled for the team.
func ResolveInvestorMode(ctx context.Context, team *models.Team) (bool, error) {
	plan, err := ResolveWorkspacePlan(ctx, team)
	if err != nil {
		return false, err
	}
	if !plan.AllowsInvestorMode() {
		return false, nil
	}

	var setting *models.TeamSetting
	if len(team.Settings) > 0 {
		for i := range team.Settings {
			item := &team.Settings[i]
			if item.SettingGroup == InvestorModeSettingGroup && item.SettingKey == InvestorModeSettingKey {
				setting = item
				break
			}
		}
	}

	if setting == nil {
		found, err := model.Query[models.TeamSetting]().
			WhereEq("team_id", team.ID).
			WhereEq("setting_group", InvestorModeSettingGroup).
			WhereEq("setting_key", InvestorModeSettingKey).
			First(ctx)
		if err != nil {
			if _, missing := errors.AsType[*db.NotFoundError](err); !missing {
				return false, err
			}
		} else {
			setting = &found
		}
	}

	if setting != nil {
		if raw, exists := setting.Value.V["enabled"]; exists {
			enabled, _ := raw.(bool)
			return enabled, nil
		}
	}

	hasAgreements, err := db.Table("investor_agreements").Where("team_id", "=", team.ID).Exists(ctx)
	if err != nil || hasAgreements {
		return hasAgreements, err
	}

	hasApprovals, err := db.Table("approval_requests").Where("team_id", "=", team.ID).Exists(ctx)
	if err != nil || hasApprovals {
		return hasApprovals, err
	}

	hasInvestorMember, err := db.Table("team_members").
		Where("team_id", "=", team.ID).
		Where("role", "=", enums.TeamRoleInvestor.String()).
		Exists(ctx)
	if err != nil || hasInvestorMember {
		return hasInvestorMember, err
	}

	return db.Table("team_invitations").
		Where("team_id", "=", team.ID).
		WhereNull("accepted_at").
		Where("role", "=", enums.TeamRoleInvestor.String()).
		Exists(ctx)
}
