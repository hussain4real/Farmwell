package factories

import (
	"go.laravel.com/factory"

	"app/models"
)

// Membership creates a team membership defaulting to the "member" role.
var Membership = factory.New(func(_ *factory.Faker) models.Membership {
	return models.Membership{
		Role: "member",
	}
}).For(Team, "team").For(User, "user")

// AsRole sets the membership role.
func AsRole(role string) func(*factory.Faker, *models.Membership) {
	return func(_ *factory.Faker, membership *models.Membership) {
		membership.Role = role
	}
}
