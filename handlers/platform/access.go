package platform

import (
	"github.com/google/uuid"
	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions/audit"
	"app/models"
	"app/support"
)

// StorePlatformAccess validates input for elevating into a read-only workspace session.
type StorePlatformAccess struct {
	TeamID int64  `json:"team_id"`
	Reason string `json:"reason"`
}

func (f *StorePlatformAccess) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.TeamID, rule.Required, model.Exists[models.Team]().WhereGroup(func(q *model.Builder[models.Team]) *model.Builder[models.Team] {
			return q.WhereNull("deleted_at")
		})),
		rule.Field(&f.Reason, rule.Required, rule.Max(maxReasonLength)),
	)
}

// StoreAccess starts a 30-minute read-only Super Admin elevation session for a workspace.
func StoreAccess(r *web.Request) *web.Response {
	form, err := r.Validate[StorePlatformAccess]()
	if err != nil {
		return web.Fail(err)
	}

	team, err := requireActiveTeamByID(r, form.TeamID)
	if err != nil {
		return web.Fail(err)
	}

	actor := models.CurrentUser(r)
	now := date.Now(r).UTC()
	ctx := support.PlatformAccessContext{
		ID:        uuid.NewString(),
		UserID:    actor.ID,
		TeamID:    team.ID,
		TeamName:  team.Name,
		TeamSlug:  team.Slug,
		Reason:    form.Reason,
		ExpiresAt: now.Add(platformAccessTTL).Unix(),
	}

	var replacesID any
	if previous := platformAccessContext(r, now); previous != nil {
		replacesID = previous.ID
	}

	subjectType, subjectID := audit.SubjectRef("team", team.ID)
	if _, err := audit.Record(r, audit.Input{
		TeamID:      &team.ID,
		ActorID:     userIDPtr(actor),
		Action:      "platform.workspace_entered",
		SubjectType: subjectType,
		SubjectID:   subjectID,
		Reason:      stringPtr(ctx.Reason),
		Metadata: map[string]any{
			"access_id":          ctx.ID,
			"expires_at":         ctx.ExpiresAt,
			"replaces_access_id": replacesID,
		},
	}); err != nil {
		return web.Fail(err)
	}

	r.Session().Put(support.PlatformAccessSessionKey, ctx)

	return redirectToTeamRoute(r, "dashboard", team.Slug, "/dashboard")
}

// DestroyAccess exits any active read-only platform elevation session and returns to /platform.
func DestroyAccess(r *web.Request) *web.Response {
	actor := models.CurrentUser(r)
	now := date.Now(r).UTC()

	if access := platformAccessContext(r, now); access != nil {
		team, err := activeTeamByID(r, access.TeamID)
		if err != nil {
			return web.Fail(err)
		}

		var subjectType *string
		var subjectID *int64
		if team != nil {
			subjectType, subjectID = audit.SubjectRef("team", team.ID)
		}

		if _, err := audit.Record(r, audit.Input{
			TeamID:      teamIDPtr(team),
			ActorID:     userIDPtr(actor),
			Action:      "platform.workspace_exited",
			SubjectType: subjectType,
			SubjectID:   subjectID,
			Reason:      stringPtr(access.Reason),
			Metadata: map[string]any{
				"access_id": access.ID,
			},
		}); err != nil {
			return web.Fail(err)
		}
	}

	r.Session().Forget(support.PlatformAccessSessionKey)

	return web.RedirectRoute("platform.index")
}
