package middleware

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	permission "github.com/spatie/laravel-permission-go"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/enums"
	"app/models"
	"app/policies"
	"app/support"
)

// EnsureTeamMembership verifies that the authenticated user belongs to the team
// named by the {current_team} or {team} route parameter (or holds a valid read-only
// Super Admin platform access elevation) before activating permission.WithTeam.
type EnsureTeamMembership struct {
	MinimumRole string
}

func (m EnsureTeamMembership) Handle(r *web.Request, next web.Next) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return web.Abort(http.StatusForbidden)
	}

	team, err := resolveRouteTeam(r)
	if err != nil {
		if _, missing := errors.AsType[*db.NotFoundError](err); missing {
			return web.Abort(http.StatusNotFound)
		}
		return web.Fail(err)
	}
	if team == nil {
		return web.Abort(http.StatusForbidden)
	}

	ctx := r.Context()

	if r.HasSession() && r.Session().Has(support.PlatformAccessSessionKey) {
		nextCtx, handled, res, err := enterPlatformAccess(r, ctx, user, team)
		if err != nil {
			return web.Fail(err)
		}
		if res != nil {
			return res
		}
		if handled {
			return next(r.WithContext(nextCtx))
		}
	}

	role, err := policies.TeamRole(ctx, user, team.ID)
	if err != nil {
		return web.Fail(err)
	}
	if role == nil {
		return web.Abort(http.StatusForbidden)
	}

	if m.MinimumRole != "" {
		required := enums.TeamRole(m.MinimumRole)
		if !required.Valid() || !role.IsAtLeast(required) {
			return web.Abort(http.StatusForbidden)
		}
	}

	ctx = WithCurrentTeam(ctx, team)
	ctx = WithCurrentTeamRole(ctx, role)
	ctx = permission.WithTeam(ctx, strconv.FormatInt(team.ID, 10))
	ctx = context.WithValue(ctx, teamURLDefaultsKey{}, map[string]string{
		"current_team": team.Slug,
		"team":         team.Slug,
	})

	isPartial := r.Header.Get("X-Inertia-Partial-Component") != ""
	if r.PathValue("current_team") != "" && !r.RouteIs("notifications.count") && !isPartial && (user.CurrentTeamID == nil || *user.CurrentTeamID != team.ID) {
		if _, err := policies.SwitchTeam(ctx, user, team); err != nil {
			return web.Fail(err)
		}
	}

	return next(r.WithContext(ctx))
}

func resolveRouteTeam(r *web.Request) (*models.Team, error) {
	slug := r.PathValue("current_team")
	if slug == "" {
		slug = r.PathValue("team")
	}
	if slug == "" {
		return nil, nil
	}

	team, err := model.Query[models.Team]().
		WhereNull("deleted_at").
		WhereEq("slug", slug).
		First(r)
	if err != nil {
		return nil, err
	}

	return &team, nil
}

func enterPlatformAccess(r *web.Request, ctx context.Context, user *models.User, team *models.Team) (context.Context, bool, *web.Response, error) {
	access, ok := r.Session().Value[support.PlatformAccessContext](support.PlatformAccessSessionKey)
	if !ok {
		r.Session().Forget(support.PlatformAccessSessionKey)
		return ctx, false, web.Abortf(http.StatusForbidden, "%s", support.ErrPlatformAccessExpired.Error()), nil
	}

	rolePlatform := enums.PlatformRole("")
	if user.PlatformRole != nil {
		rolePlatform = enums.PlatformRole(*user.PlatformRole)
	}

	routeName := r.Route().Name
	if err := support.CanEnterPlatformAccess(&access, rolePlatform, user.ID, team.ID, r.Method, routeName, date.Now(r)); err != nil {
		if errors.Is(err, support.ErrPlatformAccessExpired) {
			r.Session().Forget(support.PlatformAccessSessionKey)
		}
		return ctx, false, web.Abortf(http.StatusForbidden, "%s", err.Error()), nil
	}

	teamID := team.ID
	actorID := user.ID
	subjectType := "team"
	subjectID := team.ID
	reason := access.Reason
	metaMap := map[string]any{
		"access_id": access.ID,
		"route":     routeName,
	}
	if mediaID := r.PathValue("media"); mediaID != "" {
		if parsed, err := strconv.ParseInt(mediaID, 10, 64); err == nil {
			metaMap["media_id"] = parsed
		}
	}
	metadata := db.NewJSON(metaMap)
	event := models.AuditEvent{
		TeamID:      &teamID,
		ActorID:     &actorID,
		Action:      "platform.workspace_viewed",
		SubjectType: &subjectType,
		SubjectID:   &subjectID,
		Metadata:    &metadata,
		Reason:      &reason,
	}
	if err := model.Create(ctx, &event); err != nil {
		return ctx, false, nil, err
	}

	ctx = support.WithPlatformAccessAttributes(ctx, user.ID, team.ID)
	ctx = WithPlatformAccessTeam(ctx, team)
	ctx = WithCurrentTeam(ctx, team)
	ctx = context.WithValue(ctx, teamURLDefaultsKey{}, map[string]string{
		"current_team": team.Slug,
		"team":         team.Slug,
	})

	return ctx, true, nil, nil
}
