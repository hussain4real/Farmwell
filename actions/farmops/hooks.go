package farmops

import (
	"context"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"app/enums"
	"app/models"
	"app/support"
)

// ValidationError carries field-keyed validation failures returned by farmops actions.
type ValidationError struct {
	Fields map[string]string
}

func (e *ValidationError) Error() string {
	for _, msg := range e.Fields {
		return msg
	}
	return "validation failed"
}

func newValidationError(field, message string) error {
	return &ValidationError{Fields: map[string]string{field: message}}
}

// Optional Wave 4 & cross-domain callback hooks.
// Sibling Wave 3/4 domains or bootstrap may wire these without introducing package cycles.
var (
	// OnWhatsappIntakeCreated is called after commit when a WhatsApp intake is created (Wave 4 AI triage).
	OnWhatsappIntakeCreated func(ctx context.Context, intakeID int64) error

	// OnEvidenceUploaded is called after commit when a supported image evidence item is attached (Wave 4 AI verification).
	OnEvidenceUploaded func(ctx context.Context, mediaID int64) error

	// OnProductionPlanChangeRecorded is called inside the transaction when a plan change is linked to an investor agreement.
	OnProductionPlanChangeRecorded func(ctx context.Context, team models.Team, planChange models.ProductionPlanChange, agreement models.InvestorAgreement, actor models.User, farmType string) error

	// RecordInventoryUsageHook optionally delegates daily log inventory deduction to actions/inventory.
	RecordInventoryUsageHook func(ctx context.Context, team models.Team, item models.InventoryItem, actor models.User, farmID int64, cycleID *int64, logID int64, quantity numeric.Decimal, movementDate date.Date, notes string) error

	// CreateStarterInventoryItemHook optionally delegates starter inventory creation during onboarding.
	CreateStarterInventoryItemHook func(ctx context.Context, team models.Team, actor models.User, input StarterInventoryInput) error

	// ApplyHealthSchedulePresetHook optionally delegates health schedule seeding during onboarding.
	ApplyHealthSchedulePresetHook func(ctx context.Context, team models.Team, cycle models.ProductionCycle, actor models.User, presetKey string) error

	// RecordQuickEggSaleHook optionally delegates quick egg crate sales to actions/harvests.
	RecordQuickEggSaleHook func(ctx context.Context, team models.Team, farm models.Farm, cycle models.ProductionCycle, actor models.User, input QuickEggSaleInput) (models.SaleRecord, error)

	// DashboardFinanceSummaryHook supplies deferred dashboard financeSummary when the viewer can view finance.
	DashboardFinanceSummaryHook func(ctx context.Context, team models.Team) (map[string]any, error)

	// DashboardHarvestSummaryHook supplies deferred dashboard harvestSummary when the viewer can view finance.
	DashboardHarvestSummaryHook func(ctx context.Context, team models.Team) (map[string]any, error)
)

// StarterInventoryInput describes a starter inventory item created during onboarding.
type StarterInventoryInput struct {
	FarmID       int64
	Name         string
	Category     string
	Unit         string
	UnitWeightKg *numeric.Decimal
	ReorderLevel numeric.Decimal
}

var defaultExpenseCategories = []string{
	"tools",
	"seeds/stock",
	"land preparation",
	"herbicides",
	"planting",
	"labour",
	"feeding",
	"health care",
	"fertilizers",
	"pest control",
	"harvest/output handling",
	"transport",
	"contingency",
}

var nonAlnumPattern = regexp.MustCompile(`[^a-z0-9]+`)

// ResolveTeamCurrency returns the normalized ISO-4217 default currency for the team (fallback NGN).
func ResolveTeamCurrency(ctx context.Context, team models.Team) (string, error) {
	if len(team.Settings) > 0 {
		for _, item := range team.Settings {
			if item.SettingGroup == "finance" && item.SettingKey == "default_currency" {
				raw, _ := item.Value.V["currency"].(string)
				return support.NormalizeCurrency(raw, "NGN")
			}
		}
	}

	setting, err := model.Query[models.TeamSetting]().
		WhereEq("team_id", team.ID).
		WhereEq("setting_group", "finance").
		WhereEq("setting_key", "default_currency").
		First(ctx)
	if err != nil {
		if _, missing := errors.AsType[*db.NotFoundError](err); missing {
			return "NGN", nil
		}
		return "", err
	}

	raw, _ := setting.Value.V["currency"].(string)
	return support.NormalizeCurrency(raw, "NGN")
}

// EnsureDefaultExpenseCategories creates the default farm expense categories for a team if missing.
func EnsureDefaultExpenseCategories(ctx context.Context, team models.Team) error {
	slugs := make([]string, len(defaultExpenseCategories))
	for i, name := range defaultExpenseCategories {
		slugs[i] = slugify(name)
	}

	existing, err := db.Table("expense_categories").
		Where("team_id", "=", team.ID).
		WhereIn("slug", slugs).
		Pluck[string](ctx, "slug")
	if err != nil {
		return err
	}

	have := make(map[string]bool, len(existing))
	for _, s := range existing {
		have[s] = true
	}

	for i, name := range defaultExpenseCategories {
		slug := slugs[i]
		if have[slug] {
			continue
		}
		_, _, err := model.FirstOrCreate[models.ExpenseCategory](
			ctx,
			db.Values{
				"team_id": team.ID,
				"slug":    slug,
			},
			db.Values{
				"name":                       titleCase(name),
				"sort_order":                 i + 1,
				"is_active":                  true,
				"requires_investor_approval": false,
			},
		)
		if err != nil {
			return err
		}
	}

	return nil
}

func slugify(s string) string {
	lower := strings.ToLower(strings.TrimSpace(s))
	replaced := nonAlnumPattern.ReplaceAllString(lower, "-")
	return strings.Trim(replaced, "-")
}

func titleCase(s string) string {
	words := strings.Fields(s)
	for i, w := range words {
		parts := strings.Split(w, "/")
		for j, p := range parts {
			if p == "" {
				continue
			}
			parts[j] = strings.ToUpper(p[:1]) + p[1:]
		}
		words[i] = strings.Join(parts, "/")
	}
	return strings.Join(words, " ")
}

func roundFloat(val float64, places int) float64 {
	if places <= 0 {
		return math.Round(val)
	}
	factor := math.Pow(10, float64(places))
	return math.Round(val*factor) / factor
}

func decimalFromFloat(val float64, places int) numeric.Decimal {
	format := fmt.Sprintf("%%.%df", places)
	return numeric.MustParse(fmt.Sprintf(format, roundFloat(val, places)))
}

func decimalPtrFromFloat(val *float64, places int) *numeric.Decimal {
	if val == nil {
		return nil
	}
	d := decimalFromFloat(*val, places)
	return &d
}

func decimalStringPtr(d *numeric.Decimal) *string {
	if d == nil {
		return nil
	}
	s := d.String()
	return &s
}

func floatFromDecimalPtr(d *numeric.Decimal) *float64 {
	if d == nil {
		return nil
	}
	v := d.Float64()
	return &v
}

func strPtrOrNil(s *string) *string {
	if s == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*s)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func trimStrPtr(s string) *string {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func int64PtrVal(v *int64) *int64 {
	if v == nil {
		return nil
	}
	c := *v
	return &c
}

func intPtrFromInt64Ptr(v *int64) *int {
	if v == nil {
		return nil
	}
	c := int(*v)
	return &c
}

func itoa64(v int64) string {
	return strconv.FormatInt(v, 10)
}

func datePtrString(d *date.Date) *string {
	if d == nil || d.IsZero() {
		return nil
	}
	s := d.String()
	return &s
}

func cloneMap(in map[string]any) map[string]any {
	if len(in) == 0 {
		return map[string]any{}
	}
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func isValidFarmType(v string) bool {
	return enums.FarmType(v).Valid()
}

func isNotFound(err error) bool {
	_, ok := errors.AsType[*db.NotFoundError](err)
	return ok
}
