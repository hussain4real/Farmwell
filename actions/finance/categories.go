package finance

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

// DefaultExpenseCategories mirrors App\Actions\Finance\EnsureDefaultExpenseCategories::Defaults.
var DefaultExpenseCategories = []string{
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

// EnsureDefaultExpenseCategories seeds any missing default expense categories for team.
// Mirrors App\Actions\Finance\EnsureDefaultExpenseCategories.
func EnsureDefaultExpenseCategories(ctx context.Context, team models.Team) error {
	slugs := make([]string, len(DefaultExpenseCategories))
	for i, name := range DefaultExpenseCategories {
		slugs[i] = slugifyCategory(name)
	}

	existingSlugs, err := model.Query[models.ExpenseCategory]().
		WhereEq("team_id", team.ID).
		WhereIn("slug", slugs).
		Pluck[string](ctx, "slug")
	if err != nil {
		return err
	}

	existing := make(map[string]struct{}, len(existingSlugs))
	for _, s := range existingSlugs {
		existing[s] = struct{}{}
	}

	for idx, name := range DefaultExpenseCategories {
		slug := slugs[idx]
		if _, ok := existing[slug]; ok {
			continue
		}

		active := true
		if _, _, err := model.FirstOrCreate[models.ExpenseCategory](
			ctx,
			db.Values{
				"team_id": team.ID,
				"slug":    slug,
			},
			db.Values{
				"name":                       titleCaseCategory(name),
				"sort_order":                 int64(idx + 1),
				"is_active":                  active,
				"requires_investor_approval": false,
			},
		); err != nil {
			return err
		}
	}

	return nil
}
