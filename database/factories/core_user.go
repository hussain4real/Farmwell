package factories

import (
	"context"
	"encoding/json"

	"go.laravel.com/db"
	"go.laravel.com/factory"
	"go.laravel.com/model"

	"app/models"
)

// User creates a verified user whose password is "password", along with a personal team when CurrentTeamID is unset.
var User = factory.New(func(fake *factory.Faker) models.User {
	email := fake.Unique().Email()
	rememberToken := fake.Alphanumeric(10)

	return models.User{
		Name:                   fake.Name(),
		Email:                  &email,
		EmailVerifiedAt:        new(fake.Now()),
		Password:               fake.Password(),
		RememberToken:          &rememberToken,
		FinanceEmailEnabled:    new(true),
		OperationsEmailEnabled: new(true),
	}
}).AfterCreating(func(ctx context.Context, user *models.User) error {
	if user.CurrentTeamID != nil {
		return nil
	}

	team := models.Team{
		Name:       user.Name + "'s Team",
		IsPersonal: true,
	}
	if err := model.Create(ctx, &team); err != nil {
		return err
	}

	membership := models.Membership{
		TeamID: team.ID,
		UserID: user.ID,
		Role:   "owner",
	}
	if err := model.Create(ctx, &membership); err != nil {
		return err
	}

	return model.Update(ctx, user, db.Values{"current_team_id": team.ID})
})

// Unverified marks the user's email address as unverified.
func Unverified(_ *factory.Faker, user *models.User) {
	user.EmailVerifiedAt = nil
}

// WithTwoFactor marks the user as having two-factor authentication confirmed.
func WithTwoFactor(fake *factory.Faker, user *models.User) {
	secret := "secret"
	codesBytes, _ := json.Marshal([]string{"recovery-code-1"})
	codes := string(codesBytes)
	user.TwoFactorSecret = &secret
	user.TwoFactorRecoveryCodes = &codes
	user.TwoFactorConfirmedAt = new(fake.Now())
}
