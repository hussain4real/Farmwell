package auth

import (
	"context"
	"errors"
	"net/http"
	"net/url"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
	"app/policies"
)

const (
	phoneInviteAfter2FASessionKey = "phone_invite_after_2fa"
	deviceCookieName              = "farmwell_push_device"
)

type pendingPhoneInvite struct {
	Code   string `json:"code"`
	UserID int64  `json:"user_id"`
}

func redirectAfterAuth(r *web.Request, user *models.User, defaultSuffix string, jsonStatus int) *web.Response {
	if r.ExpectsJSON() {
		return web.JSON(map[string]any{"two_factor": false}).WithStatus(jsonStatus)
	}

	target, err := resolveRedirectTarget(r, user, defaultSuffix)
	if err != nil {
		return web.Fail(err)
	}

	return web.Redirect(target)
}

func resolveRedirectTarget(r *web.Request, user *models.User, defaultSuffix string) (string, error) {
	team, err := policies.CurrentOrPersonalTeam(r, user)
	if err != nil {
		return "", err
	}
	if team == nil {
		return "", web.Errorf(http.StatusForbidden, "No active workspace is assigned to this account.")
	}

	fallback, err := policies.RedirectPathForCurrentTeam(r, user, team, defaultSuffix)
	if err != nil {
		return "", err
	}

	if !r.HasSession() {
		return fallback, nil
	}

	intended, ok := r.Session().Pull[string]("url.intended")
	if !ok || intended == "" {
		return fallback, nil
	}

	// Investor-only users should always land on their investor portal unless they intended that exact portal URL.
	portalPath := "/" + team.Slug + "/investor-portal"
	if fallback == portalPath {
		parsed, parseErr := url.Parse(intended)
		if parseErr != nil || parsed.Path != portalPath {
			return portalPath, nil
		}
	}

	return intended, nil
}

func acceptPhoneInvitation(ctx context.Context, invite *models.TeamInvitation, user *models.User) error {
	now := date.Now(ctx)
	exists, err := model.Query[models.Membership]().
		WhereEq("team_id", invite.TeamID).
		WhereEq("user_id", user.ID).
		Exists(ctx)
	if err != nil {
		return err
	}

	if !exists {
		membership := models.Membership{
			TeamID: invite.TeamID,
			UserID: user.ID,
			Role:   invite.Role,
		}
		if err := model.Create(ctx, &membership); err != nil {
			return err
		}
	}

	if err := policies.SyncMembershipRole(ctx, user, invite.TeamID, invite.Role); err != nil {
		return err
	}

	if err := model.Update(ctx, invite, db.Values{"accepted_at": now}); err != nil {
		return err
	}

	if err := model.Update(ctx, user, db.Values{"current_team_id": invite.TeamID}); err != nil {
		return err
	}

	teamID := invite.TeamID
	user.CurrentTeamID = &teamID

	return nil
}

func findTeamByID(ctx context.Context, teamID int64) (*models.Team, error) {
	team, err := model.Query[models.Team]().
		WhereNull("deleted_at").
		WhereEq("id", teamID).
		First(ctx)
	if _, missing := errors.AsType[*db.NotFoundError](err); missing {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	return &team, nil
}
