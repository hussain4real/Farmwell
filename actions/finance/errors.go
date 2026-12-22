package finance

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/validation"
)

// ErrForbidden is returned when an actor lacks the required team permission.
var ErrForbidden = errors.New("forbidden")

// ValidationError carries field-scoped validation messages matching Laravel's ValidationException.
type ValidationError struct {
	Fields map[string]string
}

func NewValidationError(field, message string) *ValidationError {
	return &ValidationError{
		Fields: map[string]string{field: message},
	}
}

func (e *ValidationError) Error() string {
	keys := make([]string, 0, len(e.Fields))
	for k := range e.Fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	if len(keys) == 0 {
		return "validation failed"
	}
	return fmt.Sprintf("%s: %s", keys[0], e.Fields[keys[0]])
}

func (e *ValidationError) ToValidationErrors() validation.Errors {
	keys := make([]string, 0, len(e.Fields))
	for k := range e.Fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var out validation.Errors
	for _, field := range keys {
		out.Add(field, e.Fields[field])
	}
	return out
}

func isNotFound(err error) bool {
	return db.IsNotFound(err)
}

func parseDateString(raw string) (date.Date, error) {
	return date.Parse(strings.TrimSpace(raw))
}

func parseOptionalDate(raw *string) (*date.Date, error) {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return nil, nil
	}
	d, err := date.Parse(strings.TrimSpace(*raw))
	if err != nil {
		return nil, err
	}
	return &d, nil
}

func optionalDateString(d *date.Date) *string {
	if d == nil || d.IsZero() {
		return nil
	}
	s := d.String()
	return &s
}

func int64PtrVal(v int64) *int64 {
	return &v
}

func stringPtr(s string) *string {
	return &s
}

func cloneStringPtr(v *string) *string {
	if v == nil {
		return nil
	}
	c := *v
	return &c
}

func sameInt64Ptr(a, b *int64) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}

func sameDatePtr(a, b *date.Date) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}

func sameStringPtr(a, b *string) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}

func slugifyCategory(input string) string {
	var b strings.Builder
	prevDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(input)) {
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
	return strings.Trim(b.String(), "-")
}

func titleCaseCategory(input string) string {
	var b strings.Builder
	capNext := true
	for _, r := range input {
		if unicode.IsLetter(r) {
			if capNext {
				b.WriteRune(unicode.ToTitle(r))
				capNext = false
			} else {
				b.WriteRune(unicode.ToLower(r))
			}
			continue
		}
		b.WriteRune(r)
		capNext = !unicode.IsDigit(r)
	}
	return b.String()
}
