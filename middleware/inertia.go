package middleware

import (
	"context"
	"errors"

	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/enums"
	"app/models"
	"app/policies"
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

	return inertia.Props{
		"name":                   config.From(r).App.Name,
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

func resolveTeamFeatures(ctx context.Context, team *models.Team) (map[string]any, error) {
	plan := resolveWorkspacePlan(ctx, team.ID)
	farmCount, err := db.Table("farms").Where("team_id", "=", team.ID).Count(ctx)
	if err != nil {
		return nil, err
	}
	farmLimit := plan.MaxFarms()
	canAddFarm := farmLimit == nil || farmCount < *farmLimit

	investorMode, err := resolveInvestorMode(ctx, team.ID, plan)
	if err != nil {
		return nil, err
	}

	return map[string]any{
		"investorMode":    investorMode,
		"needsOnboarding": farmCount == 0,
		"plan":            plan.Summary(),
		"canAddFarm":      canAddFarm,
	}, nil
}

func resolveWorkspacePlan(ctx context.Context, teamID int64) enums.WorkspacePlan {
	setting, err := model.Query[models.TeamSetting]().
		WhereEq("team_id", teamID).
		WhereEq("setting_group", "workspace").
		WhereEq("setting_key", "plan").
		First(ctx)
	if err != nil {
		return enums.WorkspacePlanInvestor
	}
	if raw, ok := setting.Value.V["plan"].(string); ok {
		plan := enums.WorkspacePlan(raw)
		if plan.Valid() {
			return plan
		}
	}

	return enums.WorkspacePlanInvestor
}

func resolveInvestorMode(ctx context.Context, teamID int64, plan enums.WorkspacePlan) (bool, error) {
	if !plan.AllowsInvestorMode() {
		return false, nil
	}

	setting, err := model.Query[models.TeamSetting]().
		WhereEq("team_id", teamID).
		WhereEq("setting_group", "workspace").
		WhereEq("setting_key", "investor_mode").
		First(ctx)
	if err == nil {
		if raw, exists := setting.Value.V["enabled"]; exists {
			enabled, _ := raw.(bool)
			return enabled, nil
		}
	} else if _, missing := errors.AsType[*db.NotFoundError](err); !missing {
		return false, err
	}

	for _, table := range []string{"investor_agreements", "approval_requests"} {
		exists, err := db.Table(table).Where("team_id", "=", teamID).Exists(ctx)
		if err != nil {
			return false, err
		}
		if exists {
			return true, nil
		}
	}

	hasInvestorMember, err := db.Table("team_members").
		Where("team_id", "=", teamID).
		Where("role", "=", enums.TeamRoleInvestor.String()).
		Exists(ctx)
	if err != nil || hasInvestorMember {
		return hasInvestorMember, err
	}

	return db.Table("team_invitations").
		Where("team_id", "=", teamID).
		WhereNull("accepted_at").
		Where("role", "=", enums.TeamRoleInvestor.String()).
		Exists(ctx)
}
