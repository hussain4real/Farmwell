package factories

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/factory"
	"go.laravel.com/model"

	"app/models"
)

// Team creates a non-personal Farmwell workspace.
var Team = factory.New(func(fake *factory.Faker) models.Team {
	return models.Team{
		Name:       fake.Unique().Company(),
		IsPersonal: false,
	}
})

// Personal marks a team as personal.
func Personal(_ *factory.Faker, team *models.Team) {
	team.IsPersonal = true
}

// Trashed marks a team as soft-deleted.
func Trashed(fake *factory.Faker, team *models.Team) {
	team.DeletedAt = new(fake.Now())
}

// StarterTeam creates a team configured on the starter workspace plan.
var StarterTeam = Team.AfterCreating(func(ctx context.Context, team *models.Team) error {
	return setTeamPlan(ctx, team.ID, "starter")
})

// ProTeam creates a team configured on the pro workspace plan.
var ProTeam = Team.AfterCreating(func(ctx context.Context, team *models.Team) error {
	return setTeamPlan(ctx, team.ID, "pro")
})

func setTeamPlan(ctx context.Context, teamID int64, plan string) error {
	_, _, err := model.UpdateOrCreate[models.TeamSetting](
		ctx,
		db.Values{
			"team_id":       teamID,
			"setting_group": "workspace",
			"setting_key":   "plan",
		},
		db.Values{
			"value": db.NewJSON(map[string]any{"plan": plan}),
		},
	)

	return err
}
