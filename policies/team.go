package policies

import (
	"context"
	"errors"
	"strconv"
	"strings"

	permission "github.com/spatie/laravel-permission-go"
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/database/seeders"
	"app/enums"
	"app/models"
	"app/support"
)

const defaultPermissionGuard = "web"

// ViewAnyTeam mirrors TeamPolicy::viewAny.
func ViewAnyTeam() auth.Ability[models.User] {
	return func(_ context.Context, _ *models.User) error {
		return nil
	}
}

// ViewTeam mirrors TeamPolicy::view.
func ViewTeam(team *models.Team) auth.Ability[models.User] {
	return func(ctx context.Context, user *models.User) error {
		ok, err := BelongsToTeam(ctx, user, team)
		if err != nil {
			return err
		}

		return auth.Allow(ok)
	}
}

// CreateTeam mirrors TeamPolicy::create.
func CreateTeam() auth.Ability[models.User] {
	return func(_ context.Context, _ *models.User) error {
		return nil
	}
}

// UpdateTeam mirrors TeamPolicy::update.
func UpdateTeam(team *models.Team) auth.Ability[models.User] {
	return teamPermissionAbility(team, enums.TeamPermissionUpdateTeam)
}

// AddMember mirrors TeamPolicy::addMember.
func AddMember(team *models.Team) auth.Ability[models.User] {
	return teamPermissionAbility(team, enums.TeamPermissionAddMember)
}

// UpdateMember mirrors TeamPolicy::updateMember.
func UpdateMember(team *models.Team) auth.Ability[models.User] {
	return teamPermissionAbility(team, enums.TeamPermissionUpdateMember)
}

// RemoveMember mirrors TeamPolicy::removeMember.
func RemoveMember(team *models.Team) auth.Ability[models.User] {
	return teamPermissionAbility(team, enums.TeamPermissionRemoveMember)
}

// InviteMember mirrors TeamPolicy::inviteMember.
func InviteMember(team *models.Team) auth.Ability[models.User] {
	return teamPermissionAbility(team, enums.TeamPermissionCreateInvitation)
}

// CancelInvitation mirrors TeamPolicy::cancelInvitation.
func CancelInvitation(team *models.Team) auth.Ability[models.User] {
	return teamPermissionAbility(team, enums.TeamPermissionCancelInvitation)
}

// ManageSettings mirrors TeamPolicy::manageSettings.
func ManageSettings(team *models.Team) auth.Ability[models.User] {
	return teamPermissionAbility(team, enums.TeamPermissionManageSettings)
}

// ViewAuditEvents mirrors TeamPolicy::viewAuditEvents.
func ViewAuditEvents(team *models.Team) auth.Ability[models.User] {
	return teamPermissionAbility(team, enums.TeamPermissionViewAuditEvents)
}

// ViewFarmOperations mirrors TeamPolicy::viewFarmOperations.
func ViewFarmOperations(team *models.Team) auth.Ability[models.User] {
	return teamPermissionAbility(team, enums.TeamPermissionViewFarmOperations)
}

// ManageFarmOperations mirrors TeamPolicy::manageFarmOperations.
func ManageFarmOperations(team *models.Team) auth.Ability[models.User] {
	return teamPermissionAbility(team, enums.TeamPermissionManageFarmOperations)
}

// ViewFieldWork mirrors TeamPolicy::viewFieldWork.
func ViewFieldWork(team *models.Team) auth.Ability[models.User] {
	return anyTeamPermissionAbility(team, enums.TeamPermissionViewFarmOperations, enums.TeamPermissionManageFieldWork)
}

// ManageFieldWork mirrors TeamPolicy::manageFieldWork.
func ManageFieldWork(team *models.Team) auth.Ability[models.User] {
	return anyTeamPermissionAbility(team, enums.TeamPermissionManageFarmOperations, enums.TeamPermissionManageFieldWork)
}

// ManageHarvests mirrors TeamPolicy::manageHarvests.
func ManageHarvests(team *models.Team) auth.Ability[models.User] {
	return anyTeamPermissionAbility(team, enums.TeamPermissionManageFarmOperations, enums.TeamPermissionManageFinance)
}

// ViewFinance mirrors TeamPolicy::viewFinance.
func ViewFinance(team *models.Team) auth.Ability[models.User] {
	return teamPermissionAbility(team, enums.TeamPermissionViewFinance)
}

// ManageFinance mirrors TeamPolicy::manageFinance.
func ManageFinance(team *models.Team) auth.Ability[models.User] {
	return teamPermissionAbility(team, enums.TeamPermissionManageFinance)
}

// ViewInvestorPortal mirrors TeamPolicy::viewInvestorPortal.
func ViewInvestorPortal(team *models.Team) auth.Ability[models.User] {
	return teamPermissionAbility(team, enums.TeamPermissionViewInvestorPortal)
}

// ViewInvestorAgreements mirrors TeamPolicy::viewInvestorAgreements.
func ViewInvestorAgreements(team *models.Team) auth.Ability[models.User] {
	return teamPermissionAbility(team, enums.TeamPermissionViewInvestorAgreements)
}

// ManageInvestorAgreements mirrors TeamPolicy::manageInvestorAgreements.
func ManageInvestorAgreements(team *models.Team) auth.Ability[models.User] {
	return teamPermissionAbility(team, enums.TeamPermissionManageInvestorAgreements)
}

// ViewApprovalRequests mirrors TeamPolicy::viewApprovalRequests.
func ViewApprovalRequests(team *models.Team) auth.Ability[models.User] {
	return teamPermissionAbility(team, enums.TeamPermissionViewApprovalRequests)
}

// ManageApprovalRequests mirrors TeamPolicy::manageApprovalRequests.
func ManageApprovalRequests(team *models.Team) auth.Ability[models.User] {
	return teamPermissionAbility(team, enums.TeamPermissionManageApprovalRequests)
}

// DeleteTeam mirrors TeamPolicy::delete (personal teams cannot be deleted).
func DeleteTeam(team *models.Team) auth.Ability[models.User] {
	return func(ctx context.Context, user *models.User) error {
		if team == nil || team.IsPersonal {
			return auth.Allow(false)
		}

		ok, err := HasTeamPermission(ctx, user, team, enums.TeamPermissionDeleteTeam)
		if err != nil {
			return err
		}

		return auth.Allow(ok)
	}
}

func teamPermissionAbility(team *models.Team, perm enums.TeamPermission) auth.Ability[models.User] {
	return func(ctx context.Context, user *models.User) error {
		ok, err := HasTeamPermission(ctx, user, team, perm)
		if err != nil {
			return err
		}

		return auth.Allow(ok)
	}
}

func anyTeamPermissionAbility(team *models.Team, perms ...enums.TeamPermission) auth.Ability[models.User] {
	return func(ctx context.Context, user *models.User) error {
		for _, perm := range perms {
			ok, err := HasTeamPermission(ctx, user, team, perm)
			if err != nil {
				return err
			}
			if ok {
				return nil
			}
		}

		return auth.Allow(false)
	}
}

// TeamRole returns the user's membership role in teamID, or nil if not a member.
func TeamRole(ctx context.Context, user *models.User, teamID int64) (*enums.TeamRole, error) {
	if user == nil || teamID <= 0 {
		return nil, nil
	}

	membership, err := model.Query[models.Membership]().
		WhereEq("user_id", user.ID).
		WhereEq("team_id", teamID).
		First(ctx)
	if _, missing := errors.AsType[*db.NotFoundError](err); missing {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	role := enums.TeamRole(membership.Role)
	if !role.Valid() {
		return nil, nil
	}

	return &role, nil
}

// BelongsToTeam reports whether user is a member of an active (non-deleted) team.
func BelongsToTeam(ctx context.Context, user *models.User, team *models.Team) (bool, error) {
	if user == nil || team == nil || team.DeletedAt != nil {
		return false, nil
	}

	return model.Query[models.Membership]().
		WhereEq("user_id", user.ID).
		WhereEq("team_id", team.ID).
		Exists(ctx)
}

// HasTeamPermission checks platform read-only elevation, role defaults, and Spatie team-scoped permissions.
func HasTeamPermission(ctx context.Context, user *models.User, team *models.Team, perm enums.TeamPermission) (bool, error) {
	if user == nil || team == nil {
		return false, nil
	}

	rolePlatform := platformRoleOf(user)
	if support.IsPlatformAccessActiveFor(ctx, rolePlatform, user.ID, team.ID) {
		return support.PlatformAccessAllows(rolePlatform, true, perm), nil
	}

	if team.DeletedAt != nil {
		return false, nil
	}

	role, err := TeamRole(ctx, user, team.ID)
	if err != nil {
		return false, err
	}
	if role == nil {
		return false, nil
	}

	if role.HasPermission(perm) {
		return true, nil
	}

	return hasSpatieTeamPermission(ctx, user, team.ID, perm)
}

func hasSpatieTeamPermission(ctx context.Context, user *models.User, teamID int64, perm enums.TeamPermission) (bool, error) {
	if permission.From(ctx) == nil {
		return false, nil
	}

	teamCtx := permission.WithTeam(ctx, strconv.FormatInt(teamID, 10))
	allowed, err := permission.Can(teamCtx, user, permission.Name(perm.String()))
	if errors.Is(err, permission.ErrNotFound) {
		return false, nil
	}

	return allowed, err
}

// UserTeamPermissions computes the full permission map shared with Inertia and handlers.
func UserTeamPermissions(ctx context.Context, user *models.User, team *models.Team) (support.TeamPermissions, error) {
	if user == nil || team == nil {
		return support.TeamPermissions{}, nil
	}

	rolePlatform := platformRoleOf(user)
	if support.IsPlatformAccessActiveFor(ctx, rolePlatform, user.ID, team.ID) {
		perms := support.TeamPermissionsFromChecker(func(perm enums.TeamPermission) bool {
			return support.PlatformAccessAllows(rolePlatform, true, perm)
		})
		perms.CanManageFieldWork = perms.CanManageFarmOperations || perms.CanManageFieldWork
		return perms, nil
	}

	if team.DeletedAt != nil {
		return support.TeamPermissions{}, nil
	}

	role, err := TeamRole(ctx, user, team.ID)
	if err != nil {
		return support.TeamPermissions{}, err
	}
	if role == nil {
		return support.TeamPermissions{}, nil
	}

	var firstErr error
	var spatieSet map[string]bool
	if registrar := permission.From(ctx); registrar != nil {
		teamCtx := permission.WithTeam(ctx, strconv.FormatInt(team.ID, 10))
		if subject, err := registrar.For(user, defaultPermissionGuard); err == nil {
			names, err := subject.PermissionNames(teamCtx)
			if err == nil {
				spatieSet = make(map[string]bool, len(names))
				for _, n := range names {
					spatieSet[n] = true
				}
			} else if !errors.Is(err, permission.ErrNotFound) {
				firstErr = err
			}
		}
	}
	if firstErr != nil {
		return support.TeamPermissions{}, firstErr
	}

	perms := support.TeamPermissionsFromChecker(func(perm enums.TeamPermission) bool {
		return role.HasPermission(perm) || spatieSet[perm.String()]
	})
	perms.CanManageFieldWork = perms.CanManageFarmOperations || perms.CanManageFieldWork

	return perms, nil
}

// ToUserTeam converts a team and user's role into the frontend UserTeam shape.
func ToUserTeam(ctx context.Context, user *models.User, team *models.Team) (support.UserTeam, error) {
	role, err := TeamRole(ctx, user, team.ID)
	if err != nil {
		return support.UserTeam{}, err
	}

	isCurrent := user != nil && user.CurrentTeamID != nil && *user.CurrentTeamID == team.ID
	return support.NewUserTeam(team.ID, team.Name, team.Slug, team.IsPersonal, role, &isCurrent), nil
}

// ToUserTeams lists all active teams the user belongs to as UserTeam structs.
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

		isCurrent := user.CurrentTeamID != nil && *user.CurrentTeamID == membership.Team.ID
		if !includeCurrent && isCurrent {
			continue
		}

		var role *enums.TeamRole
		parsed := enums.TeamRole(membership.Role)
		if parsed.Valid() {
			r := parsed
			role = &r
		}

		out = append(out, support.NewUserTeam(
			membership.Team.ID,
			membership.Team.Name,
			membership.Team.Slug,
			membership.Team.IsPersonal,
			role,
			&isCurrent,
		))
	}

	return out, nil
}

// SwitchTeam verifies membership and updates user.CurrentTeamID in the database.
func SwitchTeam(ctx context.Context, user *models.User, team *models.Team) (bool, error) {
	belongs, err := BelongsToTeam(ctx, user, team)
	if err != nil || !belongs {
		return false, err
	}

	if err := model.Update(ctx, user, db.Values{"current_team_id": team.ID}); err != nil {
		return false, err
	}

	teamID := team.ID
	user.CurrentTeamID = &teamID
	user.CurrentTeam = team

	return true, nil
}

// PersonalTeam returns the user's personal active team, or nil if none exists.
func PersonalTeam(ctx context.Context, user *models.User) (*models.Team, error) {
	if user == nil {
		return nil, nil
	}

	memberships, err := model.Query[models.Membership]().
		With("team").
		WhereEq("user_id", user.ID).
		Get(ctx)
	if err != nil {
		return nil, err
	}

	for i := range memberships {
		team := memberships[i].Team
		if team != nil && team.DeletedAt == nil && team.IsPersonal {
			return team, nil
		}
	}

	return nil, nil
}

// FallbackTeam returns another active team the user belongs to, sorted alphabetically by name.
func FallbackTeam(ctx context.Context, user *models.User, excludeTeamID int64) (*models.Team, error) {
	if user == nil {
		return nil, nil
	}

	memberships, err := model.Query[models.Membership]().
		With("team").
		WhereEq("user_id", user.ID).
		Get(ctx)
	if err != nil {
		return nil, err
	}

	var best *models.Team
	for i := range memberships {
		team := memberships[i].Team
		if team == nil || team.DeletedAt != nil || (excludeTeamID > 0 && team.ID == excludeTeamID) {
			continue
		}
		if best == nil || strings.ToLower(team.Name) < strings.ToLower(best.Name) {
			best = team
		}
	}

	return best, nil
}

// CurrentOrPersonalTeam returns user's active CurrentTeam or falls back to their PersonalTeam.
func CurrentOrPersonalTeam(ctx context.Context, user *models.User) (*models.Team, error) {
	if user == nil {
		return nil, nil
	}

	if user.CurrentTeamID != nil && *user.CurrentTeamID > 0 {
		team, err := model.Query[models.Team]().
			WhereNull("deleted_at").
			WhereEq("id", *user.CurrentTeamID).
			First(ctx)
		if err == nil {
			belongs, bErr := BelongsToTeam(ctx, user, &team)
			if bErr != nil {
				return nil, bErr
			}
			if belongs {
				return &team, nil
			}
		} else if _, missing := errors.AsType[*db.NotFoundError](err); !missing {
			return nil, err
		}
	}

	return PersonalTeam(ctx, user)
}

// SyncMembershipRole syncs user's Spatie team-scoped role assignment, ensuring baseline roles exist if needed.
func SyncMembershipRole(ctx context.Context, user *models.User, teamID int64, role string) error {
	if permission.From(ctx) == nil {
		return nil
	}

	err := seeders.SyncMembershipRole(ctx, user, teamID, role)
	if errors.Is(err, permission.ErrNotFound) {
		if ensureErr := seeders.EnsureBaselineRolesAndPermissions(ctx); ensureErr != nil {
			return ensureErr
		}
		return seeders.SyncMembershipRole(ctx, user, teamID, role)
	}

	return err
}

// RemoveMembershipRole clears user's Spatie roles within teamID.
func RemoveMembershipRole(ctx context.Context, user *models.User, teamID int64) error {
	if permission.From(ctx) == nil || user == nil || teamID <= 0 {
		return nil
	}

	teamCtx := permission.WithTeam(ctx, strconv.FormatInt(teamID, 10))
	subject, err := permission.For(teamCtx, user)
	if err != nil {
		return err
	}

	return subject.SyncRoles(teamCtx)
}

// PhoneInvitedTeams returns active teams the user joined via an accepted phone invitation matching user.Phone.
func PhoneInvitedTeams(ctx context.Context, user *models.User) ([]models.Team, error) {
	if user == nil || user.Phone == nil || *user.Phone == "" {
		return []models.Team{}, nil
	}

	teamIDs, err := db.Table("team_invitations").
		WhereNotNull("phone").
		Where("phone", "=", *user.Phone).
		WhereNotNull("accepted_at").
		Pluck[int64](ctx, "team_id")
	if err != nil {
		return nil, err
	}
	if len(teamIDs) == 0 {
		return []models.Team{}, nil
	}

	memberships, err := model.Query[models.Membership]().
		With("team").
		WhereEq("user_id", user.ID).
		Get(ctx)
	if err != nil {
		return nil, err
	}

	allowed := make(map[int64]bool, len(teamIDs))
	for _, id := range teamIDs {
		allowed[id] = true
	}

	teams := make([]models.Team, 0)
	for _, m := range memberships {
		if m.Team != nil && m.Team.DeletedAt == nil && allowed[m.Team.ID] {
			teams = append(teams, *m.Team)
		}
	}

	return teams, nil
}

// PhoneInvitedTeamExists reports whether user holds membership in slug via an accepted phone invitation.
func PhoneInvitedTeamExists(ctx context.Context, user *models.User, teamSlug string) (bool, error) {
	teams, err := PhoneInvitedTeams(ctx, user)
	if err != nil {
		return false, err
	}

	for _, t := range teams {
		if t.Slug == teamSlug {
			return true, nil
		}
	}

	return false, nil
}

// RedirectPathForCurrentTeam mirrors RedirectsToCurrentTeam::redirectPathForCurrentTeam.
func RedirectPathForCurrentTeam(ctx context.Context, user *models.User, team *models.Team, suffix string) (string, error) {
	if team == nil {
		return "/settings/teams", nil
	}

	if suffix == "/dashboard" {
		canInvestor, err := HasTeamPermission(ctx, user, team, enums.TeamPermissionViewInvestorPortal)
		if err != nil {
			return "", err
		}
		canOps, err := HasTeamPermission(ctx, user, team, enums.TeamPermissionViewFarmOperations)
		if err != nil {
			return "", err
		}
		canField, err := HasTeamPermission(ctx, user, team, enums.TeamPermissionManageFieldWork)
		if err != nil {
			return "", err
		}
		if canInvestor && !canOps && !canField {
			return "/" + team.Slug + "/investor-portal", nil
		}
	}

	return "/" + team.Slug + suffix, nil
}
