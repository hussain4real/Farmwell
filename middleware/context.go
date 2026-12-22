package middleware

import (
	"context"
	"sync"

	"app/enums"
	"app/models"
	"app/support"
)

type (
	currentTeamKey          struct{}
	currentTeamRoleKey      struct{}
	platformAccessTeamKey   struct{}
	impersonationContextKey struct{}
	appearanceKey           struct{}
	teamURLDefaultsKey      struct{}
	queuedWorkSignalKey     struct{}
)

type queuedWorkSignal struct {
	mu       sync.Mutex
	queued   bool
	deadline int64
}

// WithCurrentTeam returns a child context carrying team as the active workspace.
func WithCurrentTeam(ctx context.Context, team *models.Team) context.Context {
	return context.WithValue(ctx, currentTeamKey{}, team)
}

// CurrentTeam returns the active workspace resolved by EnsureTeamMembership or SetTeamUrlDefaults.
func CurrentTeam(ctx context.Context) *models.Team {
	team, _ := ctx.Value(currentTeamKey{}).(*models.Team)
	return team
}

// WithCurrentTeamRole returns a child context carrying the authenticated user's verified role on the current team.
func WithCurrentTeamRole(ctx context.Context, role *enums.TeamRole) context.Context {
	return context.WithValue(ctx, currentTeamRoleKey{}, role)
}

// CurrentTeamRole returns the verified membership role attached by EnsureTeamMembership, or nil.
func CurrentTeamRole(ctx context.Context) *enums.TeamRole {
	role, _ := ctx.Value(currentTeamRoleKey{}).(*enums.TeamRole)
	return role
}

// WithPlatformAccessTeam stores the team currently accessed via Super Admin read-only elevation.
func WithPlatformAccessTeam(ctx context.Context, team *models.Team) context.Context {
	return context.WithValue(ctx, platformAccessTeamKey{}, team)
}

// PlatformAccessTeam returns the team accessed under read-only Super Admin elevation, if active.
func PlatformAccessTeam(ctx context.Context) *models.Team {
	team, _ := ctx.Value(platformAccessTeamKey{}).(*models.Team)
	return team
}

// WithImpersonationContext stores the validated impersonation context on ctx.
func WithImpersonationContext(ctx context.Context, imp *support.PlatformImpersonationContext) context.Context {
	return context.WithValue(ctx, impersonationContextKey{}, imp)
}

// ImpersonationContext returns the active validated impersonation context, or nil.
func ImpersonationContext(ctx context.Context) *support.PlatformImpersonationContext {
	imp, _ := ctx.Value(impersonationContextKey{}).(*support.PlatformImpersonationContext)
	return imp
}

// Impersonating reports whether the current request is running under a validated platform impersonation session.
func Impersonating(ctx context.Context) bool {
	return ImpersonationContext(ctx) != nil
}

// Appearance returns the theme preference shared by HandleAppearance ("system" by default).
func Appearance(ctx context.Context) string {
	val, _ := ctx.Value(appearanceKey{}).(string)
	if val == "" {
		return "system"
	}

	return val
}

// TeamURLDefaults returns the default team slug parameters attached by SetTeamUrlDefaults.
func TeamURLDefaults(ctx context.Context) map[string]string {
	defaults, _ := ctx.Value(teamURLDefaultsKey{}).(map[string]string)
	return defaults
}
