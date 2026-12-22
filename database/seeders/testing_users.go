package seeders

import (
	"context"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"

	"app/models"
)

const (
	TestingUsersPassword = "password"
	TestingTeamName      = "Farmwell Role Testing"
	TestingTeamSlug      = "farmwell-role-testing"
)

type TestingUserIdentity struct {
	Role  string
	Name  string
	Email string
}

var TestingUsers = []TestingUserIdentity{
	{Role: "owner", Name: "Farmwell Owner", Email: "owner@farmwell.test"},
	{Role: "admin", Name: "Farmwell Admin", Email: "admin@farmwell.test"},
	{Role: "member", Name: "Farmwell Member", Email: "member@farmwell.test"},
	{Role: "operator", Name: "Farmwell Operator", Email: "operator@farmwell.test"},
	{Role: "investor", Name: "Farmwell Investor", Email: "investor@farmwell.test"},
}

// FarmwellTestingUsersSeeder creates local/testing users for every workspace role
// on a shared team and then runs FarmwellBaselineSeeder.
func FarmwellTestingUsersSeeder(ctx context.Context) error {
	env := config.From(ctx).App.Env
	if env != "local" && env != "testing" {
		return nil
	}

	team, _, err := model.FirstOrCreate[models.Team](
		ctx,
		db.Values{"slug": TestingTeamSlug},
		db.Values{
			"name":        TestingTeamName,
			"is_personal": false,
		},
	)
	if err != nil {
		return err
	}

	if err := model.Update(ctx, &team, db.Values{
		"name":        TestingTeamName,
		"slug":        TestingTeamSlug,
		"is_personal": false,
		"deleted_at":  nil,
	}); err != nil {
		return err
	}

	passwordHash, err := hash.Make(ctx, TestingUsersPassword)
	if err != nil {
		return err
	}

	now := time.Now().UTC()
	for _, identity := range TestingUsers {
		email := identity.Email
		user, _, err := model.UpdateOrCreate[models.User](
			ctx,
			db.Values{"email": email},
			db.Values{
				"name":                      identity.Name,
				"email_verified_at":         now,
				"password":                  passwordHash,
				"current_team_id":           team.ID,
				"two_factor_secret":         nil,
				"two_factor_recovery_codes": nil,
				"two_factor_confirmed_at":   nil,
			},
		)
		if err != nil {
			return err
		}

		if _, _, err := model.UpdateOrCreate[models.Membership](
			ctx,
			db.Values{
				"team_id": team.ID,
				"user_id": user.ID,
			},
			db.Values{
				"role": identity.Role,
			},
		); err != nil {
			return err
		}
	}

	return FarmwellBaselineSeeder(ctx)
}
