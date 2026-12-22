package platform

import (
	"net/http"

	"github.com/google/uuid"
	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions/audit"
	"app/enums"
	"app/models"
	"app/policies"
	"app/support"
)

// StartImpersonation validates input for impersonating a non-admin user account.
type StartImpersonation struct {
	UserID int64  `json:"user_id"`
	Reason string `json:"reason"`
}

func (f *StartImpersonation) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.UserID, rule.Required, model.Exists[models.User]()),
		rule.Field(&f.Reason, rule.Required, rule.Max(maxReasonLength)),
	)
}

// StoreImpersonation switches the active session to a non-Super-Admin user with audit logging.
func StoreImpersonation(r *web.Request) *web.Response {
	form, err := r.Validate[StartImpersonation]()
	if err != nil {
		return web.Fail(err)
	}

	impersonator := models.CurrentUser(r)
	target, err := model.Find[models.User](r, form.UserID)
	if err != nil {
		return web.Fail(err)
	}

	targetRole := enums.PlatformRole("")
	if target.PlatformRole != nil {
		targetRole = enums.PlatformRole(*target.PlatformRole)
	}

	if err := support.ValidatePlatformImpersonationTarget(impersonator.ID, target.ID, targetRole); err != nil {
		return web.Abortf(http.StatusForbidden, "Super Admins cannot impersonate themselves or another Super Admin.")
	}

	team, err := resolveTeamForUser(r, &target)
	if err != nil {
		return web.Fail(err)
	}

	now := date.Now(r).UTC()
	imp := support.NewPlatformImpersonationContext(
		uuid.NewString(),
		impersonator.ID,
		impersonator.Name,
		target.ID,
		target.Name,
		target.Email,
		form.Reason,
		now,
	)

	subjectType, subjectID := audit.SubjectRef("user", target.ID)
	if _, err := audit.Record(r, audit.Input{
		TeamID:      teamIDPtr(team),
		ActorID:     &impersonator.ID,
		Action:      "platform.impersonation_started",
		SubjectType: subjectType,
		SubjectID:   subjectID,
		Reason:      stringPtr(form.Reason),
		Metadata: map[string]any{
			"impersonation_id": imp.ID,
			"impersonator_id":  impersonator.ID,
			"target_user_id":   target.ID,
			"expires_at":       imp.ExpiresAt,
		},
	}); err != nil {
		return web.Fail(err)
	}

	r.Session().Forget(support.PlatformAccessSessionKey)
	if err := auth.Login(r, &target, false); err != nil {
		return web.Fail(err)
	}
	r.Session().Regenerate()
	r.Session().Put(support.PlatformImpersonationSessionKey, imp)

	if team == nil {
		return web.RedirectRoute("teams.index")
	}

	canViewInvestorPortal, err := policies.HasTeamPermission(r, &target, team, enums.TeamPermissionViewInvestorPortal)
	if err != nil {
		return web.Fail(err)
	}
	canViewFieldWork, err := policies.HasTeamPermission(r, &target, team, enums.TeamPermissionManageFieldWork)
	if err != nil {
		return web.Fail(err)
	}
	if !canViewFieldWork {
		canViewFieldWork, err = policies.HasTeamPermission(r, &target, team, enums.TeamPermissionViewFarmOperations)
		if err != nil {
			return web.Fail(err)
		}
	}

	routeName := support.PlatformImpersonationHomeRoute(true, canViewInvestorPortal, canViewFieldWork)
	suffix := "/dashboard"
	if routeName == "investor-portal.index" {
		suffix = "/investor-portal"
	}
	return redirectToTeamRoute(r, routeName, team.Slug, suffix)
}

// StopImpersonation ends an active impersonation session and restores the original Super Admin.
func StopImpersonation(r *web.Request) *web.Response {
	imp := activeImpersonationContext(r)
	if imp == nil {
		return web.Abortf(http.StatusForbidden, "No active impersonation session.")
	}

	impersonator, err := model.Find[models.User](r, imp.ImpersonatorID)
	if err != nil {
		return web.Fail(err)
	}

	target := models.CurrentUser(r)
	team, err := resolveTeamForUser(r, target)
	if err != nil {
		return web.Fail(err)
	}

	subjectType, subjectID := audit.SubjectRef("user", target.ID)
	if _, err := audit.Record(r, audit.Input{
		TeamID:      teamIDPtr(team),
		ActorID:     &impersonator.ID,
		Action:      "platform.impersonation_ended",
		SubjectType: subjectType,
		SubjectID:   subjectID,
		Reason:      stringPtr(imp.Reason),
		Metadata: map[string]any{
			"impersonation_id": imp.ID,
			"target_user_id":   imp.TargetUserID,
			"end_reason":       "manual",
		},
	}); err != nil {
		return web.Fail(err)
	}

	r.Session().Forget(support.PlatformImpersonationSessionKey, support.PlatformAccessSessionKey)
	if err := auth.Login(r, &impersonator, false); err != nil {
		return web.Fail(err)
	}
	r.Session().Regenerate()

	return web.RedirectRoute("platform.index")
}
