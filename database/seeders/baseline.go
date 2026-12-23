package seeders

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	permission "github.com/spatie/laravel-permission-go"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

const (
	defaultGuard                 = "web"
	defaultCurrency              = "NGN"
	defaultExpenseThresholdMinor = int64(50_000_000)
)

var allTeamPermissions = []string{
	"team:update",
	"team:delete",
	"member:add",
	"member:update",
	"member:remove",
	"invitation:create",
	"invitation:cancel",
	"settings:manage",
	"audit-events:view",
	"farm-operations:view",
	"farm-operations:manage",
	"field-work:manage",
	"finance:view",
	"finance:manage",
	"investor-portal:view",
	"investor-agreements:view",
	"investor-agreements:manage",
	"approval-requests:view",
	"approval-requests:manage",
}

var teamRolePermissions = map[string][]string{
	"owner": allTeamPermissions,
	"admin": {
		"team:update",
		"invitation:create",
		"invitation:cancel",
		"settings:manage",
		"farm-operations:view",
		"farm-operations:manage",
		"field-work:manage",
		"finance:view",
		"finance:manage",
		"investor-agreements:view",
		"investor-agreements:manage",
		"approval-requests:view",
		"approval-requests:manage",
	},
	"member": {
		"farm-operations:view",
	},
	"operator": {
		"field-work:manage",
	},
	"investor": {
		"investor-portal:view",
	},
}

var defaultExpenseCategories = []struct {
	Name string
	Slug string
}{
	{Name: "Tools", Slug: "tools"},
	{Name: "Seeds/Stock", Slug: "seeds-stock"},
	{Name: "Land Preparation", Slug: "land-preparation"},
	{Name: "Herbicides", Slug: "herbicides"},
	{Name: "Planting", Slug: "planting"},
	{Name: "Labour", Slug: "labour"},
	{Name: "Feeding", Slug: "feeding"},
	{Name: "Health Care", Slug: "health-care"},
	{Name: "Fertilizers", Slug: "fertilizers"},
	{Name: "Pest Control", Slug: "pest-control"},
	{Name: "Harvest/Output Handling", Slug: "harvest-output-handling"},
	{Name: "Transport", Slug: "transport"},
	{Name: "Contingency", Slug: "contingency"},
}

// FarmwellBaselineSeeder ensures baseline roles/permissions, syncs team memberships,
// and creates default team settings, expense categories, and approval threshold rules.
func FarmwellBaselineSeeder(ctx context.Context) error {
	if err := EnsureBaselineRolesAndPermissions(ctx); err != nil {
		return err
	}

	memberships, err := model.Query[models.Membership]().
		With("team", "user").
		OrderBy("id").
		Get(ctx)
	if err != nil {
		return err
	}

	for _, membership := range memberships {
		if membership.Team == nil || membership.User == nil {
			continue
		}

		if err := SyncMembershipRole(ctx, membership.User, membership.TeamID, membership.Role); err != nil {
			return err
		}
	}

	teams, err := model.Query[models.Team]().OrderBy("id").Get(ctx)
	if err != nil {
		return err
	}

	for _, team := range teams {
		if err := seedTeamSettings(ctx, team.ID); err != nil {
			return err
		}
		if err := seedDefaultExpenseCategories(ctx, team.ID); err != nil {
			return err
		}
		if err := seedApprovalThresholdRule(ctx, team.ID); err != nil {
			return err
		}
	}

	return nil
}

// EnsureBaselineRolesAndPermissions idempotently creates all web-guard team permissions
// and global roles and syncs each role's permission set.
func EnsureBaselineRolesAndPermissions(ctx context.Context) error {
	registrar := permission.From(ctx)
	if registrar == nil {
		return errors.New("seeders: permission registrar is not registered")
	}

	for _, name := range allTeamPermissions {
		if _, err := registrar.FindOrCreatePermission(ctx, name, defaultGuard); err != nil {
			return fmt.Errorf("create permission %q: %w", name, err)
		}
	}

	for roleName, perms := range teamRolePermissions {
		role, err := registrar.FindRole(ctx, permission.Name(roleName), defaultGuard)
		if errors.Is(err, permission.ErrNotFound) {
			role, err = registrar.CreateGlobalRole(ctx, roleName, defaultGuard)
		}
		if err != nil {
			return fmt.Errorf("ensure role %q: %w", roleName, err)
		}

		refs := make([]permission.Ref, 0, len(perms))
		for _, perm := range perms {
			refs = append(refs, permission.Name(perm))
		}

		if err := registrar.SyncRolePermissions(ctx, permission.FromModel(role), defaultGuard, refs...); err != nil {
			return fmt.Errorf("sync role %q permissions: %w", roleName, err)
		}
	}

	return nil
}

// SyncMembershipRole syncs a user's package-backed role assignment within the given team scope.
func SyncMembershipRole(ctx context.Context, user *models.User, teamID int64, role string) error {
	teamCtx := permission.WithTeam(ctx, strconv.FormatInt(teamID, 10))
	subject, err := permission.For(teamCtx, user)
	if err != nil {
		return err
	}

	return subject.SyncRoles(teamCtx, permission.Name(role))
}

func seedTeamSettings(ctx context.Context, teamID int64) error {
	if _, _, err := model.FirstOrCreate[models.TeamSetting](
		ctx,
		db.Values{
			"team_id":       teamID,
			"setting_group": "finance",
			"setting_key":   "default_currency",
		},
		db.Values{
			"value":      db.NewJSON(map[string]any{"currency": defaultCurrency}),
			"updated_by": nil,
		},
	); err != nil {
		return err
	}

	_, _, err := model.FirstOrCreate[models.TeamSetting](
		ctx,
		db.Values{
			"team_id":       teamID,
			"setting_group": "approvals",
			"setting_key":   "investor_expense_threshold",
		},
		db.Values{
			"value": db.NewJSON(map[string]any{
				"currency":               defaultCurrency,
				"threshold_amount_minor": defaultExpenseThresholdMinor,
			}),
			"updated_by": nil,
		},
	)

	return err
}

func seedDefaultExpenseCategories(ctx context.Context, teamID int64) error {
	now := time.Now().UTC()
	for idx, cat := range defaultExpenseCategories {
		exists, err := db.Table("expense_categories").
			Where("team_id", "=", teamID).
			Where("slug", "=", cat.Slug).
			Exists(ctx)
		if err != nil {
			return err
		}
		if exists {
			continue
		}

		if err := db.Table("expense_categories").Insert(ctx, db.Values{
			"team_id":                    teamID,
			"name":                       cat.Name,
			"slug":                       cat.Slug,
			"sort_order":                 idx + 1,
			"is_active":                  true,
			"requires_investor_approval": false,
			"created_at":                 now,
			"updated_at":                 now,
		}); err != nil {
			return err
		}
	}

	return nil
}

func seedApprovalThresholdRule(ctx context.Context, teamID int64) error {
	exists, err := db.Table("approval_rules").
		Where("team_id", "=", teamID).
		Where("request_type", "=", "expense").
		Where("trigger_type", "=", "threshold").
		WhereNull("investor_agreement_id").
		WhereNull("expense_category_id").
		WhereNull("funding_phase_id").
		Exists(ctx)
	if err != nil || exists {
		return err
	}

	currency, threshold := resolveApprovalThreshold(ctx, teamID)
	now := time.Now().UTC()
	return db.Table("approval_rules").Insert(ctx, db.Values{
		"team_id":                teamID,
		"investor_agreement_id":  nil,
		"expense_category_id":    nil,
		"funding_phase_id":       nil,
		"created_by_id":          nil,
		"name":                   "Default investor expense threshold",
		"request_type":           "expense",
		"trigger_type":           "threshold",
		"threshold_amount_minor": threshold,
		"currency":               currency,
		"farm_type":              nil,
		"is_active":              true,
		"notes":                  "Seeded baseline approval threshold.",
		"created_at":             now,
		"updated_at":             now,
	})
}

func resolveApprovalThreshold(ctx context.Context, teamID int64) (string, int64) {
	setting, err := model.Query[models.TeamSetting]().
		WhereEq("team_id", teamID).
		WhereEq("setting_group", "approvals").
		WhereEq("setting_key", "investor_expense_threshold").
		First(ctx)
	if err != nil {
		return defaultCurrency, defaultExpenseThresholdMinor
	}

	currency := defaultCurrency
	if raw, ok := setting.Value.V["currency"].(string); ok {
		trimmed := strings.ToUpper(strings.TrimSpace(raw))
		if len(trimmed) == 3 {
			currency = trimmed
		}
	}

	threshold := defaultExpenseThresholdMinor
	switch v := setting.Value.V["threshold_amount_minor"].(type) {
	case float64:
		threshold = int64(v)
	case int64:
		threshold = v
	case int:
		threshold = int64(v)
	}

	return currency, threshold
}
