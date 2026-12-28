package middleware

import (
	"context"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	teamactions "app/actions/teams"
	"app/enums"
	"app/models"
	"app/policies"
	"app/services"
	"app/support"
)

// ShareInertia builds the shared Inertia props matching HandleInertiaRequests.php.
func ShareInertia(r *web.Request) (inertia.Props, error) {
	ctx := r.Context()
	user := models.CurrentUser(ctx)

	var status any
	if r.HasSession() {
		status = r.Session().Get("status")
	}

	sidebarOpen := true
	if cookie, err := r.Cookie("sidebar_state"); err == nil && cookie.Value != "" {
		sidebarOpen = cookie.Value == "true"
	}

	var platformAccess *support.PlatformAccessContext
	if r.HasSession() && user != nil && r.Session().Has(support.PlatformAccessSessionKey) {
		if access, ok := r.Session().Value[support.PlatformAccessContext](support.PlatformAccessSessionKey); ok {
			role := enums.PlatformRole("")
			if user.PlatformRole != nil {
				role = enums.PlatformRole(*user.PlatformRole)
			}
			if support.ValidatePlatformAccessContext(&access, role, user.ID, date.Now(r)) {
				copied := access
				platformAccess = &copied
			}
		}
	}

	var platformImpersonation *support.PlatformImpersonationContext
	if imp := ImpersonationContext(ctx); imp != nil {
		copied := *imp
		platformImpersonation = &copied
	} else if r.HasSession() && user != nil && r.Session().Has(support.PlatformImpersonationSessionKey) {
		if imp, ok := r.Session().Value[support.PlatformImpersonationContext](support.PlatformImpersonationSessionKey); ok {
			if support.IsPlatformImpersonationActive(&imp, user.ID) {
				copied := imp
				platformImpersonation = &copied
			}
		}
	}

	accessTeam := PlatformAccessTeam(ctx)
	activeTeam := accessTeam
	if activeTeam == nil {
		activeTeam = CurrentTeam(ctx)
	}
	if activeTeam == nil && user != nil {
		resolved, err := policies.CurrentOrPersonalTeam(ctx, user)
		if err != nil {
			return nil, err
		}
		activeTeam = resolved
	}

	var currentTeam *support.UserTeam
	if accessTeam != nil {
		label := "Super Admin · read only"
		isCurrent := true
		ut := support.UserTeam{
			ID:         accessTeam.ID,
			Name:       accessTeam.Name,
			Slug:       accessTeam.Slug,
			IsPersonal: accessTeam.IsPersonal,
			Role:       nil,
			RoleLabel:  &label,
			IsCurrent:  &isCurrent,
		}
		currentTeam = &ut
	} else if activeTeam != nil && user != nil {
		ut, err := policies.ToUserTeam(ctx, user, activeTeam)
		if err != nil {
			return nil, err
		}
		currentTeam = &ut
	}

	var currentTeamPermissions *support.TeamPermissions
	if activeTeam != nil && user != nil {
		perms, err := policies.UserTeamPermissions(ctx, user, activeTeam)
		if err != nil {
			return nil, err
		}
		currentTeamPermissions = &perms
	}

	var currentTeamFeatures any
	if activeTeam != nil {
		features, err := resolveTeamFeatures(ctx, activeTeam)
		if err != nil {
			return nil, err
		}
		if features != nil {
			currentTeamFeatures = features
		}
	}

	teams := []support.UserTeam{}
	if user != nil {
		list, err := policies.ToUserTeams(ctx, user, true)
		if err != nil {
			return nil, err
		}
		teams = list
	}

	gaMeasurementID := ""
	gtmContainerID := ""
	if svc := services.From(ctx); svc != nil {
		gaMeasurementID = svc.Analytics.GAMeasurementID
		if user == nil && isPublicGTMPath(r.URL.Path) {
			gtmContainerID = svc.Analytics.GTMContainerID
		}
	}

	return inertia.Props{
		"name":                   config.From(r).App.Name,
		"gaMeasurementId":        gaMeasurementID,
		"gtmContainerId":         gtmContainerID,
		"status":                 status,
		"auth.user":              user,
		"canManagePlatform":      policies.IsSuperAdmin(user),
		"sidebarOpen":            sidebarOpen,
		"platformAccess":         platformAccess,
		"platformImpersonation":  platformImpersonation,
		"currentTeam":            currentTeam,
		"currentTeamPermissions": currentTeamPermissions,
		"currentTeamFeatures":    currentTeamFeatures,
		"teams":                  teams,
	}, nil
}

func isPublicGTMPath(rawPath string) bool {
	trimmed := strings.TrimSuffix(rawPath, "/")
	if trimmed == "" {
		trimmed = "/"
	}

	switch trimmed {
	case "/", "/pricing", "/login", "/login/phone", "/register", "/forgot-password":
		return true
	default:
		return false
	}
}

func resolveTeamFeatures(ctx context.Context, team *models.Team) (map[string]any, error) {
	ent, err := teamactions.ResolveWorkspaceEntitlement(ctx, team)
	if err != nil {
		return nil, err
	}

	farmCount, err := db.Table("farms").
		Where("team_id", "=", team.ID).
		Where("is_sample", "=", false).
		Count(ctx)
	if err != nil {
		return nil, err
	}

	hasSampleFarm, err := db.Table("farms").
		Where("team_id", "=", team.ID).
		Where("is_sample", "=", true).
		Exists(ctx)
	if err != nil {
		return nil, err
	}

	usedSeatCount, err := teamactions.UsedSeatCount(ctx, team)
	if err != nil {
		return nil, err
	}

	farmLimit := ent.EffectivePlan.MaxFarms()
	canAddFarm := farmLimit == nil || farmCount < *farmLimit

	investorMode, err := teamactions.ResolveInvestorMode(ctx, team)
	if err != nil {
		return nil, err
	}

	return map[string]any{
		"investorMode":    investorMode,
		"needsOnboarding": farmCount == 0,
		"plan":            ent.PlanSummary,
		"canAddFarm":      canAddFarm,
		"hasSampleFarm":   hasSampleFarm,
		"farmCount":       farmCount,
		"usedSeatCount":   usedSeatCount,
		"billing":         ent.BillingSummary(),
	}, nil
}
