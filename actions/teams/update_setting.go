package teams

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/actions/audit"
	"app/models"
)

// UpdateTeamSetting upserts a team setting inside a transaction and records an audit event when changed.
func UpdateTeamSetting(
	ctx context.Context,
	team *models.Team,
	actor *models.User,
	settingGroup string,
	settingKey string,
	value map[string]any,
	reason *string,
) (models.TeamSetting, error) {
	var result models.TeamSetting

	err := db.Transaction(ctx, func(tx context.Context) error {
		if settingGroup == InvestorModeSettingGroup &&
			settingKey == InvestorModeSettingKey &&
			isTruthySettingValue(value["enabled"]) {
			plan, err := ResolveWorkspacePlan(tx, &models.Team{ID: team.ID})
			if err != nil {
				return err
			}
			if !plan.AllowsInvestorMode() {
				return NewValidationError("value", "Investor Transparency Mode requires the Investor / Pilot plan.")
			}
		}

		existing, err := model.Query[models.TeamSetting]().
			WhereEq("team_id", team.ID).
			WhereEq("setting_group", settingGroup).
			WhereEq("setting_key", settingKey).
			LockForUpdate().
			First(tx)

		var oldValue map[string]any
		hasExisting := true
		if err != nil {
			if _, missing := errors.AsType[*db.NotFoundError](err); missing {
				hasExisting = false
			} else {
				return err
			}
		} else {
			oldValue = existing.Value.V
		}

		var updatedBy *int64
		if actor != nil {
			id := actor.ID
			updatedBy = &id
		}

		if hasExisting {
			if err := model.Update(tx, &existing, db.Values{
				"value":      db.NewJSON(value),
				"updated_by": updatedBy,
			}); err != nil {
				return err
			}
			existing.Value = db.NewJSON(value)
			existing.UpdatedBy = updatedBy
			result = existing
		} else {
			setting := models.TeamSetting{
				TeamID:       team.ID,
				SettingGroup: settingGroup,
				SettingKey:   settingKey,
				Value:        db.NewJSON(value),
				UpdatedBy:    updatedBy,
			}
			if err := model.Create(tx, &setting); err != nil {
				return err
			}
			result = setting
		}

		if !hasExisting || !jsonMapsEqual(oldValue, value) {
			teamID := team.ID
			subjectType, subjectID := audit.SubjectRef("team_setting", result.ID)
			_, err = audit.Record(tx, audit.Input{
				TeamID:      &teamID,
				ActorID:     updatedBy,
				Action:      "team_setting.updated",
				SubjectType: subjectType,
				SubjectID:   subjectID,
				OldValues: map[string]any{
					"value": oldValue,
				},
				NewValues: map[string]any{
					"setting_group": settingGroup,
					"setting_key":   settingKey,
					"value":         value,
				},
				Reason: reason,
			})
			if err != nil {
				return err
			}
		}

		return nil
	})
	if err != nil {
		return models.TeamSetting{}, err
	}

	return result, nil
}

func jsonMapsEqual(a, b map[string]any) bool {
	if a == nil && b == nil {
		return true
	}
	ab, errA := json.Marshal(a)
	bb, errB := json.Marshal(b)
	if errA != nil || errB != nil {
		return reflect.DeepEqual(a, b)
	}
	return string(ab) == string(bb)
}

func isTruthySettingValue(v any) bool {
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
