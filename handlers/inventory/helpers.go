package inventory

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/numeric"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/support"
)

func parseRawDecimal(v any) (*numeric.Decimal, bool, error) {
	if v == nil {
		return nil, false, nil
	}

	switch val := v.(type) {
	case string:
		trimmed := strings.TrimSpace(val)
		if trimmed == "" {
			return nil, false, nil
		}
		d, err := numeric.Parse(trimmed)
		if err != nil {
			return nil, true, err
		}
		return &d, true, nil
	case json.Number:
		d, err := numeric.Parse(val.String())
		if err != nil {
			return nil, true, err
		}
		return &d, true, nil
	case float64:
		d, err := numeric.Parse(strconv.FormatFloat(val, 'f', -1, 64))
		if err != nil {
			return nil, true, err
		}
		return &d, true, nil
	case int:
		d := numeric.FromInt(int64(val))
		return &d, true, nil
	case int64:
		d := numeric.FromInt(val)
		return &d, true, nil
	default:
		return nil, true, fmt.Errorf("invalid numeric value")
	}
}

func parseRawMoneyMinor(v any) (int64, bool, error) {
	if v == nil {
		return 0, false, nil
	}

	switch val := v.(type) {
	case string:
		trimmed := strings.TrimSpace(val)
		if trimmed == "" {
			return 0, false, nil
		}
		minor, err := support.ToMinorUnit(trimmed)
		if err != nil {
			return 0, true, err
		}
		return minor, true, nil
	case json.Number:
		minor, err := support.ToMinorUnit(val.String())
		if err != nil {
			return 0, true, err
		}
		return minor, true, nil
	case float64:
		if val < 0 {
			return 0, true, support.ErrInvalidMoneyAmount
		}
		minor, err := support.ToMinorUnit(strconv.FormatFloat(val, 'f', -1, 64))
		if err != nil {
			return 0, true, err
		}
		return minor, true, nil
	case int:
		minor, err := support.ToMinorUnitFromInt(int64(val))
		if err != nil {
			return 0, true, err
		}
		return minor, true, nil
	case int64:
		minor, err := support.ToMinorUnitFromInt(val)
		if err != nil {
			return 0, true, err
		}
		return minor, true, nil
	default:
		return 0, true, support.ErrInvalidMoneyAmount
	}
}

func minDecimalRule(minVal string, fieldLabel string) rule.Func {
	minDec := numeric.MustParse(minVal)
	return func(_ context.Context, field validation.Field) error {
		d, present, err := parseRawDecimal(field.Value)
		if !present {
			return nil
		}
		if err != nil {
			return field.Fail(fmt.Sprintf("The %s field must be a number.", fieldLabel))
		}
		if d.Cmp(minDec) < 0 {
			return field.Fail(fmt.Sprintf("The %s field must be at least %s.", fieldLabel, minVal))
		}
		return nil
	}
}

func nonNegativeMoneyRule(fieldLabel string) rule.Func {
	return func(_ context.Context, field validation.Field) error {
		_, present, err := parseRawMoneyMinor(field.Value)
		if !present {
			return nil
		}
		if err != nil {
			return field.Fail(fmt.Sprintf("The %s field must be a non-negative amount with up to two decimal places.", fieldLabel))
		}
		return nil
	}
}

func parseRequiredDate(s string) (date.Date, error) {
	trimmed := strings.TrimSpace(s)
	if len(trimmed) > 10 {
		trimmed = trimmed[:10]
	}
	return date.Parse(trimmed)
}

func peekMovementType(r *web.Request) string {
	var body struct {
		MovementType string `json:"movement_type"`
	}
	if strings.Contains(strings.ToLower(r.Header.Get("Content-Type")), "application/json") {
		decoded, err := r.JSON[struct {
			MovementType string `json:"movement_type"`
		}]()
		if err == nil {
			return strings.TrimSpace(decoded.MovementType)
		}
		return ""
	}
	if err := r.ParseForm(); err == nil {
		body.MovementType = r.PostForm.Get("movement_type")
	}
	return strings.TrimSpace(body.MovementType)
}

func isBlankRaw(v any) bool {
	if v == nil {
		return true
	}
	if s, ok := v.(string); ok {
		return strings.TrimSpace(s) == ""
	}
	return false
}

func requiredDecimalRule(fieldLabel string) rule.Func {
	return func(_ context.Context, field validation.Field) error {
		if isBlankRaw(field.Value) {
			return field.Fail(fmt.Sprintf("The %s field is required.", fieldLabel))
		}
		return nil
	}
}
