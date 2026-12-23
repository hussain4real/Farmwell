package investors

import (
	"context"
	"errors"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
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

var (
	// ErrForbidden indicates the actor lacks authorization for the operation.
	ErrForbidden = errors.New("forbidden")
	// ErrNotFound indicates the requested team-scoped resource does not exist.
	ErrNotFound = errors.New("not found")
)

func resolveTeamCurrency(ctx context.Context, team models.Team) (string, error) {
	setting, err := model.Query[models.TeamSetting]().
		WhereEq("team_id", team.ID).
		WhereEq("setting_group", "finance").
		WhereEq("setting_key", "default_currency").
		First(ctx)
	if err != nil {
		if _, missing := errors.AsType[*db.NotFoundError](err); missing {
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

func strPtrOrNil(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func cloneTimePtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	v := t.UTC()
	return &v
}

func formatISO(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.UTC().Format(time.RFC3339Nano)
	return &s
}

func datePtrString(d interface{ String() string }) *string {
	if d == nil {
		return nil
	}
	s := d.String()
	return &s
}
