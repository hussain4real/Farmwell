package inventory

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"app/enums"
	"app/models"
	"app/support"
)

// ErrForbidden indicates the actor lacks permission for the requested inventory movement type.
var ErrForbidden = errors.New("forbidden")

// ValidationError reports a field-level domain validation failure (e.g. insufficient stock).
type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string {
	return e.Message
}

// PurchaseExpenseInput carries the expense fields generated when a purchase movement
// is recorded with record_as_expense=true.
type PurchaseExpenseInput struct {
	FarmID            int64
	ProductionCycleID *int64
	ExpenseCategoryID int64
	IncurredOn        string
	Vendor            *string
	Description       string
	AmountMinor       int64
	Currency          string
}

// RecordPurchaseExpense is an optional hook allowing Wave 4 / finance wiring to delegate
// auto-created stock purchase expenses to actions/finance.RecordExpense. When nil, a local
// expense row and expense.recorded audit event are written inside the active transaction.
var RecordPurchaseExpense func(ctx context.Context, team *models.Team, actor *models.User, input PurchaseExpenseInput) (int64, error)

type defaultExpenseCategorySpec struct {
	slug string
	name string
}

// defaultExpenseCategories mirrors App\Actions\Finance\EnsureDefaultExpenseCategories::Defaults
// so expense category slugs always align with enums.InventoryCategory.ExpenseCategorySlug().
var defaultExpenseCategories = []defaultExpenseCategorySpec{
	{slug: "tools", name: "Tools"},
	{slug: "seeds-stock", name: "Seeds/Stock"},
	{slug: "land-preparation", name: "Land Preparation"},
	{slug: "herbicides", name: "Herbicides"},
	{slug: "planting", name: "Planting"},
	{slug: "labour", name: "Labour"},
	{slug: "feeding", name: "Feeding"},
	{slug: "health-care", name: "Health Care"},
	{slug: "fertilizers", name: "Fertilizers"},
	{slug: "pest-control", name: "Pest Control"},
	{slug: "harvest-output-handling", name: "Harvest/Output Handling"},
	{slug: "transport", name: "Transport"},
	{slug: "contingency", name: "Contingency"},
}

// IsLowStock reports whether an active inventory item's quantity is at or below its reorder level.
func IsLowStock(item models.InventoryItem) bool {
	if item.IsActive == nil || !*item.IsActive {
		return false
	}

	return item.CurrentQuantity.Cmp(item.ReorderLevel) <= 0
}

// StockValueMinor returns the item's total stock value in minor units using exact decimal rounding.
func StockValueMinor(item models.InventoryItem) int64 {
	return decimalToRoundedInt64(item.CurrentQuantity.Mul(numeric.FromInt(item.UnitCostMinor)))
}

func resolveTeamCurrency(ctx context.Context, teamID int64) (string, error) {
	setting, err := model.Query[models.TeamSetting]().
		WhereEq("team_id", teamID).
		WhereEq("setting_group", "finance").
		WhereEq("setting_key", "default_currency").
		First(ctx)
	if err != nil {
		if _, missing := errors.AsType[*db.NotFoundError](err); missing {
			return support.NormalizeCurrency("", "NGN")
		}
		return "", err
	}

	raw := ""
	if setting.Value.V != nil {
		if c, ok := setting.Value.V["currency"].(string); ok {
			raw = c
		}
	}

	return support.NormalizeCurrency(raw, "NGN")
}

func ensureDefaultExpenseCategory(ctx context.Context, teamID int64, slug string) (models.ExpenseCategory, error) {
	existingRows, err := model.Query[models.ExpenseCategory]().
		WhereEq("team_id", teamID).
		Get(ctx)
	if err != nil {
		return models.ExpenseCategory{}, err
	}

	bySlug := make(map[string]models.ExpenseCategory, len(existingRows))
	for _, row := range existingRows {
		bySlug[row.Slug] = row
	}

	for idx, spec := range defaultExpenseCategories {
		if _, ok := bySlug[spec.slug]; ok {
			continue
		}

		cat := models.ExpenseCategory{
			TeamID:                   teamID,
			Name:                     spec.name,
			Slug:                     spec.slug,
			SortOrder:                int64(idx + 1),
			IsActive:                 new(true),
			RequiresInvestorApproval: false,
		}
		if err := model.Create(ctx, &cat); err != nil {
			// Re-fetch in case a concurrent request inserted the same unique slug.
			refetched, fetchErr := model.Query[models.ExpenseCategory]().
				WhereEq("team_id", teamID).
				WhereEq("slug", spec.slug).
				First(ctx)
			if fetchErr != nil {
				return models.ExpenseCategory{}, err
			}
			bySlug[spec.slug] = refetched
			continue
		}
		bySlug[spec.slug] = cat
	}

	target, ok := bySlug[slug]
	if !ok {
		return models.ExpenseCategory{}, fmt.Errorf("default expense category %q not found", slug)
	}

	return target, nil
}

func round2(d numeric.Decimal) numeric.Decimal {
	return d.Round(2)
}

func decimalToRoundedInt64(d numeric.Decimal) int64 {
	rounded := d.Round(0)
	intPart, _, _ := strings.Cut(rounded.String(), ".")
	if intPart == "" || intPart == "-" {
		return 0
	}

	val, err := strconv.ParseInt(intPart, 10, 64)
	if err != nil {
		return 0
	}

	return val
}

func formatDecimal2(d numeric.Decimal) string {
	rounded := d.Round(2)
	s := rounded.String()
	neg := strings.HasPrefix(s, "-")
	if neg {
		s = strings.TrimPrefix(s, "-")
	}

	intPart, fracPart, hasDot := strings.Cut(s, ".")
	if intPart == "" {
		intPart = "0"
	}
	if !hasDot {
		fracPart = "00"
	} else if len(fracPart) == 1 {
		fracPart += "0"
	} else if len(fracPart) > 2 {
		fracPart = fracPart[:2]
	}

	if neg && (intPart != "0" || fracPart != "00") {
		return "-" + intPart + "." + fracPart
	}

	return intPart + "." + fracPart
}

func optionalDecimal2(d *numeric.Decimal) *string {
	if d == nil {
		return nil
	}
	s := formatDecimal2(*d)
	return &s
}

func ensureValidInventoryCategory(c enums.InventoryCategory) error {
	if !c.Valid() {
		return &ValidationError{
			Field:   "category",
			Message: "The selected category is invalid.",
		}
	}
	return nil
}

func boolValue(p *bool, fallback bool) bool {
	if p == nil {
		return fallback
	}
	return *p
}
