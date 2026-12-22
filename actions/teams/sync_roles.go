package teams

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	permission "github.com/spatie/laravel-permission-go"

	"app/enums"
	"app/models"
)

const teamGuardName = "web"

// EnsureBaseline ensures package-backed permissions and global roles mirror Farmwell's enums.
func EnsureBaseline(ctx context.Context) error {
	registrar := permission.From(ctx)
	if registrar == nil {
		return errors.New("teams: permission registrar is not registered")
	}

	for _, perm := range enums.TeamPermissionValues() {
		if _, err := registrar.FindOrCreatePermission(ctx, perm.String(), teamGuardName); err != nil {
			return fmt.Errorf("teams: ensure permission %q: %w", perm, err)
		}
	}

	for _, teamRole := range enums.TeamRoleValues() {
		role, err := registrar.FindRole(ctx, permission.Name(teamRole.String()), teamGuardName)
		if errors.Is(err, permission.ErrNotFound) {
			role, err = registrar.CreateGlobalRole(ctx, teamRole.String(), teamGuardName)
		}
		if err != nil {
			return fmt.Errorf("teams: ensure role %q: %w", teamRole, err)
		}

		perms := teamRole.Permissions()
		refs := make([]permission.Ref, 0, len(perms))
		for _, perm := range perms {
			refs = append(refs, permission.Name(perm.String()))
		}

		if err := registrar.SyncRolePermissions(ctx, permission.FromModel(role), teamGuardName, refs...); err != nil {
			return fmt.Errorf("teams: sync role %q permissions: %w", teamRole, err)
		}
	}

	return nil
}

// SyncMembership syncs one membership's package-backed role within the given team scope.
func SyncMembership(ctx context.Context, user *models.User, team *models.Team, role enums.TeamRole) error {
	if err := EnsureBaseline(ctx); err != nil {
		return err
	}

	teamCtx := permission.WithTeam(ctx, strconv.FormatInt(team.ID, 10))
	subject, err := permission.For(teamCtx, user)
	if err != nil {
		return err
	}

	return subject.SyncRoles(teamCtx, permission.Name(role.String()))
}

// RemoveMembership clears one user's package-backed roles for the given team scope.
func RemoveMembership(ctx context.Context, user *models.User, team *models.Team) error {
	teamCtx := permission.WithTeam(ctx, strconv.FormatInt(team.ID, 10))
	subject, err := permission.For(teamCtx, user)
	if err != nil {
		return err
	}

	return subject.SyncRoles(teamCtx)
}
