package teams

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/enums"
	"app/models"
)

// CreateTeam creates a team, adds user as Owner, configures the workspace plan,
// syncs package-backed permissions, and switches user to the new team.
func CreateTeam(
	ctx context.Context,
	user *models.User,
	name string,
	isPersonal bool,
	plan enums.WorkspacePlan,
) (models.Team, error) {
	var created models.Team

	err := db.Transaction(ctx, func(tx context.Context) error {
		team := models.Team{
			Name:       name,
			IsPersonal: isPersonal,
		}
		if err := model.Create(tx, &team); err != nil {
			return err
		}

		membership := models.Membership{
			TeamID: team.ID,
			UserID: user.ID,
			Role:   enums.TeamRoleOwner.String(),
		}
		if err := model.Create(tx, &membership); err != nil {
			return err
		}

		if err := SetWorkspacePlan(tx, &team, plan, user); err != nil {
			return err
		}

		if err := SyncMembership(tx, user, &team, enums.TeamRoleOwner); err != nil {
			return err
		}

		if _, err := SwitchTeam(tx, user, &team); err != nil {
			return err
		}

		created = team
		return nil
	})
	if err != nil {
		return models.Team{}, err
	}

	return created, nil
}
