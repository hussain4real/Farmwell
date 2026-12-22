package middleware

import (
	"context"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
	"app/policies"
	"app/support"
)

// EnsurePlatformImpersonationValid validates any active platform impersonation session
// and logs out or restores the impersonator on revocation or expiry.
type EnsurePlatformImpersonationValid struct{}

func (EnsurePlatformImpersonationValid) Handle(r *web.Request, next web.Next) *web.Response {
	if !r.HasSession() || !r.Session().Has(support.PlatformImpersonationSessionKey) {
		return next(r)
	}

	imp, ok := r.Session().Value[support.PlatformImpersonationContext](support.PlatformImpersonationSessionKey)
	if !ok || imp.ImpersonatorID <= 0 {
		r.Session().Forget(support.PlatformImpersonationSessionKey)
		return next(r)
	}

	currentUser := models.CurrentUser(r)
	if currentUser == nil || !support.IsPlatformImpersonationActive(&imp, currentUser.ID) {
		return next(r)
	}

	impersonator, err := model.Find[models.User](r, imp.ImpersonatorID)
	if err != nil || !policies.IsSuperAdmin(&impersonator) {
		r.Session().Forget(support.PlatformImpersonationSessionKey)
		if logoutErr := auth.Logout(r); logoutErr != nil {
			return web.Fail(logoutErr)
		}

		return web.RedirectRoute("login")
	}

	if imp.ExpiresAt <= date.Now(r).Unix() {
		if err := recordImpersonationEnded(r, &impersonator, currentUser, imp); err != nil {
			return web.Fail(err)
		}

		r.Session().Forget(support.PlatformImpersonationSessionKey)
		r.Session().Forget(support.PlatformAccessSessionKey)

		if err := auth.Login(r, &impersonator, false); err != nil {
			return web.Fail(err)
		}

		return web.RedirectRoute("platform.index")
	}

	return next(r.WithContext(WithImpersonationContext(r.Context(), &imp)))
}

func recordImpersonationEnded(ctx context.Context, impersonator, target *models.User, imp support.PlatformImpersonationContext) error {
	var teamID *int64
	team, err := policies.CurrentOrPersonalTeam(ctx, target)
	if err != nil {
		return err
	}
	if team != nil {
		id := team.ID
		teamID = &id
	}

	subjectType := "user"
	subjectID := target.ID
	actorID := impersonator.ID
	reason := imp.Reason
	metadata := db.NewJSON(map[string]any{
		"impersonation_id": imp.ID,
		"target_user_id":   imp.TargetUserID,
		"end_reason":       "expired",
	})

	event := models.AuditEvent{
		TeamID:      teamID,
		ActorID:     &actorID,
		Action:      "platform.impersonation_ended",
		SubjectType: &subjectType,
		SubjectID:   &subjectID,
		Metadata:    &metadata,
		Reason:      &reason,
	}

	return model.Create(ctx, &event)
}
