package platform

import (
	"context"
	"errors"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/enums"
	"app/middleware"
	"app/models"
	"app/policies"
	"app/support"
)

const (
	platformAccessTTL = 30 * time.Minute
	maxReasonLength   = 1000
)

func flashToast(r *web.Request, toastType, message string) {
	inertia.Flash(r, "toast", map[string]string{
		"type":    toastType,
		"message": message,
	})
}

func isNotFound(err error) bool {
	_, ok := errors.AsType[*db.NotFoundError](err)
	return ok
}

func activeTeamByID(ctx context.Context, teamID int64) (*models.Team, error) {
	team, err := model.Query[models.Team]().
		WhereNull("deleted_at").
		WhereEq("id", teamID).
		First(ctx)
	if err != nil {
		if isNotFound(err) {
			return nil, nil
		}
		return nil, err
	}

	return &team, nil
}

func requireActiveTeamByID(ctx context.Context, teamID int64) (*models.Team, error) {
	team, err := model.Query[models.Team]().
		WhereNull("deleted_at").
		WhereEq("id", teamID).
		First(ctx)
	if err != nil {
		return nil, err
	}

	return &team, nil
}

func resolveTeamForUser(ctx context.Context, user *models.User) (*models.Team, error) {
	team, err := policies.CurrentOrPersonalTeam(ctx, user)
	if err != nil {
		return nil, err
	}
	if team != nil {
		return team, nil
	}

	var teams []models.Team
	err = db.Table("teams").
		Join("team_members", "team_members.team_id", "=", "teams.id").
		Where("team_members.user_id", "=", user.ID).
		WhereNull("teams.deleted_at").
		OrderBy("teams.id").
		Limit(1).
		Select("teams.*").
		GetInto(ctx, &teams)
	if err != nil {
		return nil, err
	}
	if len(teams) == 0 {
		return nil, nil
	}

	return &teams[0], nil
}

func platformAccessContext(r *web.Request, now time.Time) *support.PlatformAccessContext {
	if !r.HasSession() || !r.Session().Has(support.PlatformAccessSessionKey) {
		return nil
	}

	user := models.CurrentUser(r)
	if user == nil {
		return nil
	}

	ctx, ok := r.Session().Value[support.PlatformAccessContext](support.PlatformAccessSessionKey)
	if !ok {
		return nil
	}

	role := enums.PlatformRole("")
	if user.PlatformRole != nil {
		role = enums.PlatformRole(*user.PlatformRole)
	}

	if !support.ValidatePlatformAccessContext(&ctx, role, user.ID, now) {
		return nil
	}

	return &ctx
}

func activeImpersonationContext(r *web.Request) *support.PlatformImpersonationContext {
	if !r.HasSession() || !r.Session().Has(support.PlatformImpersonationSessionKey) {
		return nil
	}

	user := models.CurrentUser(r)
	if user == nil {
		return nil
	}

	imp, ok := r.Session().Value[support.PlatformImpersonationContext](support.PlatformImpersonationSessionKey)
	if !ok || !support.IsPlatformImpersonationActive(&imp, user.ID) {
		return nil
	}

	return &imp
}

func userIDPtr(user *models.User) *int64 {
	if user == nil {
		return nil
	}

	id := user.ID
	return &id
}

func teamIDPtr(team *models.Team) *int64 {
	if team == nil {
		return nil
	}

	id := team.ID
	return &id
}

func stringPtr(s string) *string {
	return &s
}

func isValidFarmStatus(status string) bool {
	switch status {
	case "active", "inactive", "archived":
		return true
	default:
		return false
	}
}

func redirectToTeamRoute(_ *web.Request, _ string, teamSlug string, suffix string) *web.Response {
	return web.Redirect(middleware.TeamPath(teamSlug, suffix))
}
