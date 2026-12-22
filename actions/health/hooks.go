package health

import (
	"context"
	"errors"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"app/enums"
	"app/models"
	"app/support"
)

// OnHealthEventCreated is an optional callback hook invoked after a health event
// creation transaction commits (used by Wave 4 AI health assessment job wiring).
var OnHealthEventCreated func(ctx context.Context, healthEventID int64) error

// ErrUnknownPreset is returned when ApplySchedulePreset receives an unregistered preset key.
var ErrUnknownPreset = errors.New("unknown health schedule preset")

// WithdrawalEndsOn returns the date on which a completed event's withdrawal period ends,
// or nil if the event has no withdrawal period or has not been completed.
func WithdrawalEndsOn(event models.HealthEvent) *date.Date {
	if event.CompletedOn == nil || event.WithdrawalDays == nil || *event.WithdrawalDays <= 0 {
		return nil
	}

	ends := event.CompletedOn.AddDays(int(*event.WithdrawalDays))
	return &ends
}

// IsUnderWithdrawal reports whether event is completed and still within its withdrawal window.
func IsUnderWithdrawal(ctx context.Context, event models.HealthEvent) bool {
	if event.Status != enums.HealthEventStatusCompleted.String() {
		return false
	}
	endsOn := WithdrawalEndsOn(event)
	if endsOn == nil {
		return false
	}

	return endsOn.After(date.Today(ctx))
}

// IsOverdue reports whether event is still scheduled for a date before today.
func IsOverdue(ctx context.Context, event models.HealthEvent) bool {
	return event.Status == enums.HealthEventStatusScheduled.String() &&
		event.ScheduledOn.Before(date.Today(ctx))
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
