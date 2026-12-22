package factories

import (
	"time"

	"go.laravel.com/factory"

	"app/models"
)

// TeamInvitation creates a pending email invitation for the "member" role.
var TeamInvitation = factory.New(func(fake *factory.Faker) models.TeamInvitation {
	email := fake.Unique().Email()

	return models.TeamInvitation{
		Email: &email,
		Role:  "member",
	}
}).For(Team, "team").For(User, "inviter")

// Accepted marks the invitation as accepted.
func Accepted(fake *factory.Faker, invitation *models.TeamInvitation) {
	invitation.AcceptedAt = new(fake.Now())
}

// Expired marks the invitation as expired one day ago.
func Expired(fake *factory.Faker, invitation *models.TeamInvitation) {
	invitation.ExpiresAt = new(fake.Now().Add(-24 * time.Hour))
}

// ExpiresIn sets the invitation expiration relative to the application clock.
func ExpiresIn(d time.Duration) func(*factory.Faker, *models.TeamInvitation) {
	return func(fake *factory.Faker, invitation *models.TeamInvitation) {
		invitation.ExpiresAt = new(fake.Now().Add(d))
	}
}
