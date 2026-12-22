package support

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"time"

	"app/enums"
)

const (
	PlatformAccessSessionKey             = "platform_access"
	PlatformImpersonationSessionKey      = "platform_impersonation"
	PlatformImpersonationDurationMinutes = 60
	PlatformImpersonationDuration        = PlatformImpersonationDurationMinutes * time.Minute
)

var (
	ErrPlatformAccessExpired       = errors.New("the admin session has expired or is no longer authorized")
	ErrPlatformAccessWrongTeam     = errors.New("exit the admin session before changing workspace")
	ErrPlatformAccessReadOnly      = errors.New("this admin session is read-only")
	ErrImpersonationTargetInvalid  = errors.New("super admins cannot impersonate themselves or another super admin")
)

var platformAccessReadRoutes = []string{
	"dashboard",
	"onboarding.index",
	"farms.index",
	"farms.show",
	"farms.production-cycles.show",
	"farms.production-cycles.summary-pdf",
	"inventory.index",
	"health.index",
	"farm-tasks.index",
	"whatsapp-intakes.index",
	"harvests.index",
	"field-diary.index",
	"finance.index",
	"finance.budgets.index",
	"finance.expenses.index",
	"finance.funding-phases.index",
	"finance.external-transfers.index",
	"investors.index",
	"investors.approvals.index",
	"farm-evidence.show",
	"finance.evidence.show",
	"investor-evidence.show",
}

var platformAccessAllowedPermissions = []enums.TeamPermission{
	enums.TeamPermissionViewFarmOperations,
	enums.TeamPermissionViewFinance,
	enums.TeamPermissionViewInvestorAgreements,
	enums.TeamPermissionViewApprovalRequests,
}

type platformAccessAttrKey struct{}

type platformAccessAttrs struct {
	actorUserID int64
	teamID      int64
}

type PlatformAccessContext struct {
	ID        string `json:"id"`
	UserID    int64  `json:"user_id"`
	TeamID    int64  `json:"team_id"`
	TeamName  string `json:"team_name"`
	TeamSlug  string `json:"team_slug"`
	Reason    string `json:"reason"`
	ExpiresAt int64  `json:"expires_at"`
}

type PlatformImpersonationContext struct {
	ID               string  `json:"id"`
	ImpersonatorID   int64   `json:"impersonator_id"`
	ImpersonatorName string  `json:"impersonator_name"`
	TargetUserID     int64   `json:"target_user_id"`
	TargetUserName   string  `json:"target_user_name"`
	TargetUserEmail  *string `json:"target_user_email"`
	Reason           string  `json:"reason"`
	StartedAt        int64   `json:"started_at"`
	ExpiresAt        int64   `json:"expires_at"`
}

func PlatformAccessReadRoutes() []string {
	return slices.Clone(platformAccessReadRoutes)
}

func IsPlatformAccessReadRoute(routeName string) bool {
	return slices.Contains(platformAccessReadRoutes, routeName)
}

func PlatformAccessAllows(role enums.PlatformRole, activeForTeam bool, permission enums.TeamPermission) bool {
	return role == enums.PlatformRoleSuperAdmin &&
		activeForTeam &&
		slices.Contains(platformAccessAllowedPermissions, permission)
}

func WithPlatformAccessAttributes(ctx context.Context, actorUserID int64, teamID int64) context.Context {
	return context.WithValue(ctx, platformAccessAttrKey{}, platformAccessAttrs{
		actorUserID: actorUserID,
		teamID:      teamID,
	})
}

func IsPlatformAccessActiveFor(ctx context.Context, role enums.PlatformRole, userID int64, teamID int64) bool {
	if role != enums.PlatformRoleSuperAdmin {
		return false
	}

	attrs, ok := ctx.Value(platformAccessAttrKey{}).(platformAccessAttrs)
	return ok && attrs.actorUserID == userID && attrs.teamID == teamID
}

func ValidatePlatformAccessContext(access *PlatformAccessContext, role enums.PlatformRole, userID int64, now time.Time) bool {
	return access != nil &&
		role == enums.PlatformRoleSuperAdmin &&
		access.UserID == userID &&
		access.ExpiresAt > now.Unix()
}

func CanEnterPlatformAccess(
	access *PlatformAccessContext,
	role enums.PlatformRole,
	userID int64,
	teamID int64,
	method string,
	routeName string,
	now time.Time,
) error {
	if !ValidatePlatformAccessContext(access, role, userID, now) {
		return ErrPlatformAccessExpired
	}

	if access.TeamID != teamID {
		return ErrPlatformAccessWrongTeam
	}

	if !isSafeHTTPMethod(method) || !IsPlatformAccessReadRoute(routeName) {
		return ErrPlatformAccessReadOnly
	}

	return nil
}

func NewPlatformImpersonationContext(
	id string,
	impersonatorID int64,
	impersonatorName string,
	targetUserID int64,
	targetUserName string,
	targetUserEmail *string,
	reason string,
	now time.Time,
) PlatformImpersonationContext {
	started := now.UTC()
	return PlatformImpersonationContext{
		ID:               id,
		ImpersonatorID:   impersonatorID,
		ImpersonatorName: impersonatorName,
		TargetUserID:     targetUserID,
		TargetUserName:   targetUserName,
		TargetUserEmail:  clonePtr(targetUserEmail),
		Reason:           reason,
		StartedAt:        started.Unix(),
		ExpiresAt:        started.Add(PlatformImpersonationDuration).Unix(),
	}
}

func ValidatePlatformImpersonationTarget(impersonatorID int64, targetUserID int64, targetRole enums.PlatformRole) error {
	if targetUserID == impersonatorID || targetRole == enums.PlatformRoleSuperAdmin {
		return ErrImpersonationTargetInvalid
	}

	return nil
}

func IsPlatformImpersonationActive(imp *PlatformImpersonationContext, currentUserID int64) bool {
	return imp != nil && imp.TargetUserID == currentUserID
}

func IsPlatformImpersonationValid(imp *PlatformImpersonationContext, impersonatorRole enums.PlatformRole, now time.Time) bool {
	return imp != nil &&
		imp.ExpiresAt > now.Unix() &&
		impersonatorRole == enums.PlatformRoleSuperAdmin
}

func PlatformImpersonationHomeRoute(hasTeam bool, canViewInvestorPortal bool, canViewFieldWork bool) string {
	if !hasTeam {
		return "teams.index"
	}

	if canViewInvestorPortal && !canViewFieldWork {
		return "investor-portal.index"
	}

	return "dashboard"
}

func isSafeHTTPMethod(method string) bool {
	return method == http.MethodGet || method == http.MethodHead || method == http.MethodOptions
}
