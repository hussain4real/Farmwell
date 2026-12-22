package middleware

import (
	"context"
	"strconv"

	permission "github.com/spatie/laravel-permission-go"
	"go.laravel.com/web"

	"app/models"
	"app/policies"
)

// SetTeamUrlDefaults activates the current user's team permission context and default team URL parameters.
type SetTeamUrlDefaults struct{}

func (SetTeamUrlDefaults) Handle(r *web.Request, next web.Next) *web.Response {
	ctx := r.Context()
	user := models.CurrentUser(ctx)
	if user == nil {
		return next(r)
	}

	team := CurrentTeam(ctx)
	if team == nil {
		resolved, err := policies.CurrentOrPersonalTeam(ctx, user)
		if err != nil {
			return web.Fail(err)
		}
		team = resolved
	}

	if team != nil {
		belongs, err := policies.BelongsToTeam(ctx, user, team)
		if err != nil {
			return web.Fail(err)
		}
		if belongs {
			ctx = WithCurrentTeam(ctx, team)
			ctx = permission.WithTeam(ctx, strconv.FormatInt(team.ID, 10))
			ctx = context.WithValue(ctx, teamURLDefaultsKey{}, map[string]string{
				"current_team": team.Slug,
				"team":         team.Slug,
			})
		}
	}

	return next(r.WithContext(ctx))
}
