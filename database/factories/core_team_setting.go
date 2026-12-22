package factories

import (
	"go.laravel.com/db"
	"go.laravel.com/factory"

	"app/models"
)

// TeamSetting creates a team setting entry under the "operations" group.
var TeamSetting = factory.New(func(fake *factory.Faker) models.TeamSetting {
	return models.TeamSetting{
		SettingGroup: "operations",
		SettingKey:   fake.Unique().Slug(),
		Value:        db.NewJSON(map[string]any{"enabled": fake.Boolean(50)}),
	}
}).For(Team, "team").For(User, "updated_by_user")
