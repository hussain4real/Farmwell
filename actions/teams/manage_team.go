package teams

import (
	"context"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

// UpdateTeam renames team inside a transaction with row locking and returns the refreshed team.
func UpdateTeam(ctx context.Context, team *models.Team, name string) (models.Team, error) {
	var updated models.Team

	err := db.Transaction(ctx, func(tx context.Context) error {
		locked, err := model.Query[models.Team]().
			WhereEq("id", team.ID).
			WhereNull("deleted_at").
			LockForUpdate().
			First(tx)
		if err != nil {
			return err
		}

		if err := model.Update(tx, &locked, db.Values{"name": name}); err != nil {
			return err
		}

		refreshed, err := model.Find[models.Team](tx, locked.ID)
		if err != nil {
			return err
		}
		updated = refreshed
		return nil
	})
	if err != nil {
		return models.Team{}, err
	}

	return updated, nil
}

// DeleteTeam soft-deletes team, removes its invitations and memberships, and switches
// affected users (including actor) to their personal or fallback team.
func DeleteTeam(ctx context.Context, actor *models.User, team *models.Team) error {
	var fallback *models.Team
	var err error

	if IsCurrentTeam(actor, team) {
		fallback, err = FallbackTeam(ctx, actor, team.ID)
		if err != nil {
			return err
		}
	}

	if err := db.Transaction(ctx, func(tx context.Context) error {
		affected, err := model.Query[models.User]().
			WhereEq("current_team_id", team.ID).
			WhereNe("id", actor.ID).
			Get(tx)
		if err != nil {
			return err
		}

		for i := range affected {
			if err := SwitchAfterLeaving(tx, &affected[i], team); err != nil {
				return err
			}
		}

		if _, err := db.Table("team_invitations").Where("team_id", "=", team.ID).Delete(tx); err != nil {
			return err
		}

		if _, err := db.Table("team_members").Where("team_id", "=", team.ID).Delete(tx); err != nil {
			return err
		}

		now := date.Now(tx).UTC()
		if err := model.Update(tx, team, db.Values{"deleted_at": now}); err != nil {
			return err
		}
		team.DeletedAt = &now
		return nil
	}); err != nil {
		return err
	}

	if fallback != nil {
		_, err = SwitchTeam(ctx, actor, fallback)
		return err
	}

	return nil
}
