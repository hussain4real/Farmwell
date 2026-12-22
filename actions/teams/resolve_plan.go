package teams

import (
	"context"
	"errors"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/enums"
	"app/models"
)

const (
	// WorkspacePlanSettingGroup is the team_settings group storing workspace plan selection.
	WorkspacePlanSettingGroup = "workspace"
	// WorkspacePlanSettingKey is the team_settings key storing workspace plan selection.
	WorkspacePlanSettingKey = "plan"
)

// ResolveWorkspacePlan returns the active plan for the workspace.
// Workspaces without an explicit setting default to Investor / Pilot.
func ResolveWorkspacePlan(ctx context.Context, team *models.Team) (enums.WorkspacePlan, error) {
	if team == nil {
		return enums.WorkspacePlanInvestor, nil
	}

	var setting *models.TeamSetting
	if len(team.Settings) > 0 {
		for i := range team.Settings {
			item := &team.Settings[i]
			if item.SettingGroup == WorkspacePlanSettingGroup && item.SettingKey == WorkspacePlanSettingKey {
				setting = item
				break
			}
		}
	}

	if setting == nil {
		found, err := model.Query[models.TeamSetting]().
			WhereEq("team_id", team.ID).
			WhereEq("setting_group", WorkspacePlanSettingGroup).
			WhereEq("setting_key", WorkspacePlanSettingKey).
			First(ctx)
		if err != nil {
			if _, missing := errors.AsType[*db.NotFoundError](err); missing {
				return enums.WorkspacePlanInvestor, nil
			}
			return "", err
		}
		setting = &found
	}

	if raw, ok := setting.Value.V["plan"].(string); ok {
		plan := enums.WorkspacePlan(raw)
		if plan.Valid() {
			return plan, nil
		}
	}

	return enums.WorkspacePlanInvestor, nil
}

// SetWorkspacePlan persists the workspace plan setting for a team.
func SetWorkspacePlan(ctx context.Context, team *models.Team, plan enums.WorkspacePlan, actor *models.User) error {
	var updatedBy any
	if actor != nil {
		updatedBy = actor.ID
	}

	_, _, err := model.UpdateOrCreate[models.TeamSetting](
		ctx,
		db.Values{
			"team_id":       team.ID,
			"setting_group": WorkspacePlanSettingGroup,
			"setting_key":   WorkspacePlanSettingKey,
		},
		db.Values{
			"value":      db.NewJSON(map[string]any{"plan": plan.String()}),
			"updated_by": updatedBy,
		},
	)
	if err != nil {
		return err
	}

	team.Settings = nil
	return nil
}

// UsedSeatCount returns the number of active memberships plus unexpired pending invitations.
func UsedSeatCount(ctx context.Context, team *models.Team) (int, error) {
	members, err := model.Query[models.Membership]().
		WhereEq("team_id", team.ID).
		Count(ctx)
	if err != nil {
		return 0, err
	}

	now := date.Now(ctx).UTC()
	pending, err := db.Table("team_invitations").
		Where("team_id", "=", team.ID).
		WhereNull("accepted_at").
		WhereGroup(func(q *db.Query) *db.Query {
			return q.WhereNull("expires_at").OrWhere("expires_at", ">", now)
		}).
		Count(ctx)
	if err != nil {
		return 0, err
	}

	return members + pending, nil
}

// CanAddFarm reports whether the team's plan permits creating another farm.
func CanAddFarm(ctx context.Context, team *models.Team) (bool, error) {
	plan, err := ResolveWorkspacePlan(ctx, team)
	if err != nil {
		return false, err
	}

	limit := plan.MaxFarms()
	if limit == nil {
		return true, nil
	}

	count, err := db.Table("farms").Where("team_id", "=", team.ID).Count(ctx)
	if err != nil {
		return false, err
	}

	return count < *limit, nil
}

// CanAddMember reports whether the team's plan permits adding or inviting another member.
func CanAddMember(ctx context.Context, team *models.Team) (bool, error) {
	plan, err := ResolveWorkspacePlan(ctx, team)
	if err != nil {
		return false, err
	}

	limit := plan.MaxMembers()
	if limit == nil {
		return true, nil
	}

	used, err := UsedSeatCount(ctx, team)
	if err != nil {
		return false, err
	}

	return used < *limit, nil
}
