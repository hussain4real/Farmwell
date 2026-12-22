package harvests

import (
	"context"
	"errors"
	"math"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
	"go.laravel.com/validation"

	"app/models"
	"app/support"
)

// ValidationError carries field-scoped validation messages matching Laravel's ValidationException.
type ValidationError struct {
	Field   string
	Message string
}

func NewValidationError(field, message string) *ValidationError {
	return &ValidationError{Field: field, Message: message}
}

func (e *ValidationError) Error() string {
	return e.Message
}

func (e *ValidationError) ToValidationErrors() validation.Errors {
	var errs validation.Errors
	errs.Add(e.Field, e.Message)
	return errs
}

// ErrNotFound indicates a requested team-scoped harvest or sale record does not exist.
var ErrNotFound = errors.New("not found")

func resolveTeamCurrency(ctx context.Context, team models.Team) (string, error) {
	setting, err := model.Query[models.TeamSetting]().
		WhereEq("team_id", team.ID).
		WhereEq("setting_group", "finance").
		WhereEq("setting_key", "default_currency").
		First(ctx)
	if err != nil {
		if isNotFound(err) {
			return support.NormalizeCurrency("", "NGN")
		}
		return "", err
	}

	raw, _ := setting.Value.V["currency"].(string)
	return support.NormalizeCurrency(raw, "NGN")
}

func isNotFound(err error) bool {
	if err == nil {
		return false
	}
	_, missing := errors.AsType[*db.NotFoundError](err)
	return missing
}

func normalizeQuantityUnit(unit string) string {
	return strings.ToLower(strings.TrimSpace(unit))
}

func quantityInHundredths(q numeric.Decimal) int64 {
	return int64(math.Round(q.Float64() * 100))
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}
