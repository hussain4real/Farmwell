package models

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

// Team represents a Farmwell workspace.
type Team struct {
	model.Model

	ID         int64      `json:"id"`
	Name       string     `json:"name"`
	Slug       string     `json:"slug"`
	IsPersonal bool       `json:"is_personal" db:",default"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
	DeletedAt  *time.Time `json:"deleted_at"`

	Members                 []User                   `json:"members,omitzero" model:"belongs_to_many,table=team_members,parent_column=team_id,related_column=user_id"`
	Memberships             []Membership             `json:"memberships,omitzero" model:"has_many"`
	Invitations             []TeamInvitation         `json:"invitations,omitzero" model:"has_many"`
	Settings                []TeamSetting            `json:"settings,omitzero" model:"has_many"`
	Commodities             []Commodity              `json:"commodities,omitzero" model:"has_many"`
	Farms                   []Farm                   `json:"farms,omitzero" model:"has_many"`
	ProductionUnits         []ProductionUnit         `json:"production_units,omitzero" model:"has_many"`
	ProductionCycles        []ProductionCycle        `json:"production_cycles,omitzero" model:"has_many"`
	FarmActivities          []FarmActivity           `json:"farm_activities,omitzero" model:"has_many"`
	FarmTasks               []FarmTask               `json:"farm_tasks,omitzero" model:"has_many"`
	WhatsappIntakes         []WhatsappIntake         `json:"whatsapp_intakes,omitzero" model:"has_many"`
	ExpenseCategories       []ExpenseCategory        `json:"expense_categories,omitzero" model:"has_many"`
	Budgets                 []Budget                 `json:"budgets,omitzero" model:"has_many"`
	BudgetLines             []BudgetLine             `json:"budget_lines,omitzero" model:"has_many"`
	FundingPhases           []FundingPhase           `json:"funding_phases,omitzero" model:"has_many"`
	Expenses                []Expense                `json:"expenses,omitzero" model:"has_many"`
	ExternalTransfers       []ExternalTransfer       `json:"external_transfers,omitzero" model:"has_many"`
	HarvestRecords          []HarvestRecord          `json:"harvest_records,omitzero" model:"has_many"`
	SaleRecords             []SaleRecord             `json:"sale_records,omitzero" model:"has_many"`
	DistributionRecords     []DistributionRecord     `json:"distribution_records,omitzero" model:"has_many"`
	TransferReconciliations []TransferReconciliation `json:"transfer_reconciliations,omitzero" model:"has_many"`
	InvestorAgreements      []InvestorAgreement      `json:"investor_agreements,omitzero" model:"has_many"`
	ApprovalRules           []ApprovalRule           `json:"approval_rules,omitzero" model:"has_many"`
	ApprovalRequests        []ApprovalRequest        `json:"approval_requests,omitzero" model:"has_many"`
	InvestorComments        []InvestorComment        `json:"investor_comments,omitzero" model:"has_many"`
	AuditEvents             []AuditEvent             `json:"audit_events,omitzero" model:"has_many"`
	ProductionLogs          []ProductionLog          `json:"production_logs,omitzero" model:"has_many"`
	InventoryItems          []InventoryItem          `json:"inventory_items,omitzero" model:"has_many"`
	InventoryMovements      []InventoryMovement      `json:"inventory_movements,omitzero" model:"has_many"`
	HealthEvents            []HealthEvent            `json:"health_events,omitzero" model:"has_many"`
	WorkspaceNotifications  []WorkspaceNotification  `json:"workspace_notifications,omitzero" model:"has_many"`
	AiSummaries             []AiSummary              `json:"ai_summaries,omitzero" model:"has_many"`
	AiUsageEvents           []AiUsageEvent           `json:"ai_usage_events,omitzero" model:"has_many"`
	ReportArtifacts         []ReportArtifact         `json:"report_artifacts,omitzero" model:"has_many"`
}

func (Team) RouteKeyName() string {
	return "slug"
}

func (t *Team) Creating(ctx context.Context) error {
	if strings.TrimSpace(t.Slug) != "" {
		return nil
	}

	slug, err := generateUniqueTeamSlug(ctx, t.Name, 0)
	if err != nil {
		return err
	}

	t.Slug = slug

	return nil
}

func (t *Team) Updating(ctx context.Context, values db.Values) error {
	rawName, hasName := values["name"]
	if !hasName {
		return nil
	}

	if _, hasSlug := values["slug"]; hasSlug {
		return nil
	}

	name, ok := rawName.(string)
	if !ok || name == t.Name {
		return nil
	}

	slug, err := generateUniqueTeamSlug(ctx, name, t.ID)
	if err != nil {
		return err
	}

	values["slug"] = slug

	return nil
}

var reservedTeamRouteSegments = map[string]bool{
	"_t":                   true,
	"api":                  true,
	"app-version":          true,
	"auth":                 true,
	"billing":              true,
	"broadcasting":         true,
	"build":                true,
	"confirm-password":     true,
	"email":                true,
	"forgot-password":      true,
	"invitations":          true,
	"login":                true,
	"logout":               true,
	"my-investments":       true,
	"passkeys":             true,
	"password":             true,
	"platform":             true,
	"pricing":              true,
	"privacy":              true,
	"push-check":           true,
	"register":             true,
	"reset-password":       true,
	"settings":             true,
	"sitemap.xml":          true,
	"storage":              true,
	"terms":                true,
	"two-factor":           true,
	"two-factor-challenge": true,
	"up":                   true,
	"user":                 true,
	"verify-email":         true,
	"webhooks":             true,
}

// IsReservedTeamRouteSegment reports whether segment collides with a top-level non-team route prefix.
func IsReservedTeamRouteSegment(segment string) bool {
	return reservedTeamRouteSegments[strings.ToLower(strings.TrimSpace(segment))]
}

func generateUniqueTeamSlug(ctx context.Context, name string, excludeID int64) (string, error) {
	base := SlugifyTeamName(name)
	if IsReservedTeamRouteSegment(base) {
		base += "-team"
	}

	query := db.Table("teams").WhereGroup(func(q *db.Query) *db.Query {
		return q.Where("slug", "=", base).OrWhere("slug", "like", base+"-%")
	})

	if excludeID > 0 {
		query = query.Where("id", "!=", excludeID)
	}

	existing, err := query.Pluck[string](ctx, "slug")
	if err != nil {
		return "", err
	}

	if len(existing) == 0 {
		return base, nil
	}

	suffixPattern := regexp.MustCompile(`^` + regexp.QuoteMeta(base) + `-(\d+)$`)
	maxSuffix := 0
	for _, slug := range existing {
		if slug == base {
			continue
		}

		matches := suffixPattern.FindStringSubmatch(slug)
		if len(matches) != 2 {
			continue
		}

		n, err := strconv.Atoi(matches[1])
		if err == nil && n > maxSuffix {
			maxSuffix = n
		}
	}

	return fmt.Sprintf("%s-%d", base, maxSuffix+1), nil
}

// SlugifyTeamName converts a team name into an ASCII URL slug, defaulting to "team" when empty.
func SlugifyTeamName(name string) string {
	var b strings.Builder
	prevDash := false

	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if r <= unicode.MaxASCII {
				b.WriteRune(r)
				prevDash = false
				continue
			}
		}

		if b.Len() > 0 && !prevDash {
			b.WriteByte('-')
			prevDash = true
		}
	}

	result := strings.Trim(b.String(), "-")
	if result == "" {
		return "team"
	}

	return result
}
