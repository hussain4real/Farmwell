package commands

import (
	"context"
	"database/sql"
	"errors"
	"flag"

	laravel "go.laravel.com"
	"go.laravel.com/console"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/actions/audit"
	"app/enums"
	"app/models"
)

// GrantPlatformAdmin grants or revokes super-admin platform access for an existing verified account.
type GrantPlatformAdmin struct {
	revoke bool
}

func (*GrantPlatformAdmin) Name() string { return "farmwell:platform-admin" }
func (*GrantPlatformAdmin) Description() string {
	return "Grant or revoke platform administration for an existing verified account"
}

func (*GrantPlatformAdmin) Arguments() []laravel.Argument {
	return []laravel.Argument{
		{
			Name:        "email",
			Description: "Email address of the existing user account",
			Required:    true,
		},
	}
}

func (cmd *GrantPlatformAdmin) Flags(flags *flag.FlagSet) {
	flags.BoolVar(&cmd.revoke, "revoke", false, "Revoke platform administration instead of granting it")
}

func (cmd *GrantPlatformAdmin) Run(ctx context.Context, c *console.Console) error {
	email := c.Args[0]
	failed := false

	err := db.Transaction(ctx, func(txCtx context.Context) error {
		user, err := model.Query[models.User]().
			WhereEq("email", email).
			LockForUpdate().
			First(txCtx)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				c.Error("An existing verified email account is required.")
				failed = true
				return nil
			}
			return err
		}

		if !cmd.revoke && !user.HasVerifiedEmail() {
			c.Error("An existing verified email account is required.")
			failed = true
			return nil
		}

		var before any
		if user.PlatformRole != nil {
			before = *user.PlatformRole
		}

		var nextRole *string
		var after any
		if !cmd.revoke {
			role := enums.PlatformRoleSuperAdmin.String()
			nextRole = &role
			after = role
		}

		if err := model.Update(txCtx, &user, db.Values{"platform_role": nextRole}); err != nil {
			return err
		}

		subjectType, subjectID := audit.SubjectRef("App\\Models\\User", user.ID)
		reason := "Authorized CLI administration"
		if _, err := audit.Record(txCtx, audit.Input{
			Action:      "platform.role_changed",
			SubjectType: subjectType,
			SubjectID:   subjectID,
			OldValues:   map[string]any{"platform_role": before},
			NewValues:   map[string]any{"platform_role": after},
			Reason:      &reason,
		}); err != nil {
			return err
		}

		return nil
	})
	if err != nil {
		return err
	}
	if failed {
		return console.Exit(1)
	}

	c.Success("Platform role updated. Farm memberships were not changed.")
	return nil
}
