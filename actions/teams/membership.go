package teams

import (
	"context"
	"errors"
	"strconv"

	permission "github.com/spatie/laravel-permission-go"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/enums"
	"app/models"
	"app/support"
)

// FindActiveTeamBySlug returns a non-deleted team matching slug, or model.ErrNotFound.
func FindActiveTeamBySlug(ctx context.Context, slug string) (models.Team, error) {
	return model.Query[models.Team]().
		WhereEq("slug", slug).
		WhereNull("deleted_at").
		First(ctx)
}

// BelongsToTeam reports whether user has a membership in team (and team is not soft-deleted).
func BelongsToTeam(ctx context.Context, user *models.User, team *models.Team) (bool, error) {
	if user == nil || team == nil || team.DeletedAt != nil {
		return false, nil
	}

	return db.Table("team_members").
		Join("teams", "teams.id", "=", "team_members.team_id").
		Where("team_members.user_id", "=", user.ID).
		Where("team_members.team_id", "=", team.ID).
		WhereNull("teams.deleted_at").
		Exists(ctx)
}

// TeamRole returns user's role on team, or nil if user is not a member.
func TeamRole(ctx context.Context, user *models.User, team *models.Team) (*enums.TeamRole, error) {
	if user == nil || team == nil || team.DeletedAt != nil {
		return nil, nil
	}

	membership, err := model.Query[models.Membership]().
		WhereEq("user_id", user.ID).
		WhereEq("team_id", team.ID).
		First(ctx)
	if err != nil {
		if _, missing := errors.AsType[*db.NotFoundError](err); missing {
			return nil, nil
		}
		return nil, err
	}

	role := enums.TeamRole(membership.Role)
	if !role.Valid() {
		return nil, nil
	}

	return &role, nil
}

// OwnsTeam reports whether user holds the Owner role on team.
func OwnsTeam(ctx context.Context, user *models.User, team *models.Team) (bool, error) {
	role, err := TeamRole(ctx, user, team)
	if err != nil || role == nil {
		return false, err
	}

	return *role == enums.TeamRoleOwner, nil
}

// TeamOwner returns the owner user of team, or nil when none is found.
func TeamOwner(ctx context.Context, team *models.Team) (*models.User, error) {
	if team == nil {
		return nil, nil
	}

	membership, err := model.Query[models.Membership]().
		With("user").
		WhereEq("team_id", team.ID).
		WhereEq("role", enums.TeamRoleOwner.String()).
		First(ctx)
	if err != nil {
		if _, missing := errors.AsType[*db.NotFoundError](err); missing {
			return nil, nil
		}
		return nil, err
	}

	return membership.User, nil
}

// IsCurrentTeam reports whether team is user's currently selected team.
func IsCurrentTeam(user *models.User, team *models.Team) bool {
	return user != nil && team != nil && user.CurrentTeamID != nil && *user.CurrentTeamID == team.ID
}

// PersonalTeam returns the user's non-deleted personal team, if any.
func PersonalTeam(ctx context.Context, user *models.User) (*models.Team, error) {
	if user == nil {
		return nil, nil
	}

	team, err := model.Query[models.Team]().
		Join("team_members", "teams.id", "=", "team_members.team_id").
		WhereEq("team_members.user_id", user.ID).
		WhereEq("teams.is_personal", true).
		WhereNull("teams.deleted_at").
		First(ctx)
	if err != nil {
		if _, missing := errors.AsType[*db.NotFoundError](err); missing {
			return nil, nil
		}
		return nil, err
	}

	return &team, nil
}

// FallbackTeam returns the alphabetically first non-deleted team the user belongs to,
// optionally excluding excludingTeamID.
func FallbackTeam(ctx context.Context, user *models.User, excludingTeamID int64) (*models.Team, error) {
	if user == nil {
		return nil, nil
	}

	query := model.Query[models.Team]().
		Join("team_members", "teams.id", "=", "team_members.team_id").
		WhereEq("team_members.user_id", user.ID).
		WhereNull("teams.deleted_at")
	if excludingTeamID > 0 {
		query = query.WhereNe("teams.id", excludingTeamID)
	}

	team, err := query.OrderByRaw("LOWER(teams.name)").First(ctx)
	if err != nil {
		if _, missing := errors.AsType[*db.NotFoundError](err); missing {
			return nil, nil
		}
		return nil, err
	}

	return &team, nil
}

// SwitchTeam switches user's current_team_id to team if they belong to it.
func SwitchTeam(ctx context.Context, user *models.User, team *models.Team) (bool, error) {
	belongs, err := BelongsToTeam(ctx, user, team)
	if err != nil || !belongs {
		return false, err
	}

	if err := model.Update(ctx, user, db.Values{"current_team_id": team.ID}); err != nil {
		return false, err
	}

	user.CurrentTeamID = new(team.ID)
	user.CurrentTeam = team
	return true, nil
}

// SwitchAfterLeaving moves user to their personal team (if different) or another fallback team.
func SwitchAfterLeaving(ctx context.Context, user *models.User, team *models.Team) error {
	personal, err := PersonalTeam(ctx, user)
	if err != nil {
		return err
	}

	var next *models.Team
	if personal != nil && personal.ID != team.ID {
		next = personal
	} else {
		next, err = FallbackTeam(ctx, user, team.ID)
		if err != nil {
			return err
		}
	}

	if next != nil {
		_, err = SwitchTeam(ctx, user, next)
		return err
	}

	if err := model.Update(ctx, user, db.Values{"current_team_id": nil}); err != nil {
		return err
	}
	user.CurrentTeamID = nil
	user.CurrentTeam = nil
	return nil
}

// ToUserTeam converts a team into its frontend UserTeam summary for user.
func ToUserTeam(ctx context.Context, user *models.User, team *models.Team) (support.UserTeam, error) {
	role, err := TeamRole(ctx, user, team)
	if err != nil {
		return support.UserTeam{}, err
	}

	current := IsCurrentTeam(user, team)
	return support.NewUserTeam(team.ID, team.Name, team.Slug, team.IsPersonal, role, &current), nil
}

// ToUserTeams returns all non-deleted teams the user belongs to as UserTeam summaries.
func ToUserTeams(ctx context.Context, user *models.User, includeCurrent bool) ([]support.UserTeam, error) {
	if user == nil {
		return []support.UserTeam{}, nil
	}

	memberships, err := model.Query[models.Membership]().
		With("team").
		WhereEq("user_id", user.ID).
		OrderBy("id").
		Get(ctx)
	if err != nil {
		return nil, err
	}

	out := make([]support.UserTeam, 0, len(memberships))
	for _, membership := range memberships {
		if membership.Team == nil || membership.Team.DeletedAt != nil {
			continue
		}
		if !includeCurrent && IsCurrentTeam(user, membership.Team) {
			continue
		}

		var role *enums.TeamRole
		candidate := enums.TeamRole(membership.Role)
		if candidate.Valid() {
			role = &candidate
		}

		current := IsCurrentTeam(user, membership.Team)
		out = append(out, support.NewUserTeam(
			membership.Team.ID,
			membership.Team.Name,
			membership.Team.Slug,
			membership.Team.IsPersonal,
			role,
			&current,
		))
	}

	return out, nil
}

// HasTeamPermission checks whether user holds perm on team via platform access, role defaults,
// or package-backed Spatie permissions.
func HasTeamPermission(ctx context.Context, user *models.User, team *models.Team, perm enums.TeamPermission) (bool, error) {
	if user == nil || team == nil {
		return false, nil
	}

	var platformRole enums.PlatformRole
	if user.PlatformRole != nil {
		platformRole = enums.PlatformRole(*user.PlatformRole)
	}
	if support.IsPlatformAccessActiveFor(ctx, platformRole, user.ID, team.ID) {
		return support.PlatformAccessAllows(platformRole, true, perm), nil
	}

	role, err := TeamRole(ctx, user, team)
	if err != nil || role == nil {
		return false, err
	}
	if role.HasPermission(perm) {
		return true, nil
	}

	teamCtx := permission.WithTeam(ctx, strconv.FormatInt(team.ID, 10))
	return permission.HasPermissionTo(teamCtx, user, permission.Name(perm.String()))
}

// ToTeamPermissions builds the TeamPermissions capability payload for user on team.
func ToTeamPermissions(ctx context.Context, user *models.User, team *models.Team) (support.TeamPermissions, error) {
	if user == nil || team == nil {
		return support.TeamPermissions{}, nil
	}

	allowed := make(map[enums.TeamPermission]bool, len(enums.TeamPermissionValues()))
	for _, perm := range enums.TeamPermissionValues() {
		ok, err := HasTeamPermission(ctx, user, team, perm)
		if err != nil {
			return support.TeamPermissions{}, err
		}
		allowed[perm] = ok
	}

	perms := support.TeamPermissionsFromChecker(func(p enums.TeamPermission) bool {
		return allowed[p]
	})
	if allowed[enums.TeamPermissionManageFarmOperations] {
		perms.CanManageFieldWork = true
	}

	return perms, nil
}
