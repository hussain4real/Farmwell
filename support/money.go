package support

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

var (
	ErrInvalidMoneyAmount = errors.New("money amounts must be positive decimals with up to two places")
	ErrInvalidCurrency    = errors.New("currency must be a three-letter ISO code")
	ErrCurrencyMismatch   = errors.New("money currencies do not match")
	ErrMoneyOverflow      = errors.New("money amount exceeds int64 minor-unit range")

	moneyDecimalPattern = regexp.MustCompile(`^\d+(\.\d{1,2})?$`)
	currencyCodePattern = regexp.MustCompile(`^[A-Z]{3}$`)
)

type Money struct {
	MinorUnits int64  `json:"minorUnits"`
	Currency   string `json:"currency"`
}

func NewMoney(minorUnits int64, currency string) (Money, error) {
	normalized, err := NormalizeCurrency(currency, "NGN")
	if err != nil {
		return Money{}, err
	}

	return Money{
		MinorUnits: minorUnits,
		Currency:   normalized,
	}, nil
}

func ParseMoney(amount string, currency string) (Money, error) {
	minorUnits, err := ToMinorUnit(amount)
	if err != nil {
		return Money{}, err
	}

	return NewMoney(minorUnits, currency)
}

func (m Money) Decimal() string {
	return ToDecimal(m.MinorUnits)
}

func (m Money) String() string {
	if m.Currency == "" {
		return m.Decimal()
	}

	return m.Currency + " " + m.Decimal()
}

func (m Money) Add(other Money) (Money, error) {
	if m.Currency != other.Currency {
		return Money{}, fmt.Errorf("%w: %s vs %s", ErrCurrencyMismatch, m.Currency, other.Currency)
	}

	sum := m.MinorUnits + other.MinorUnits
	if (other.MinorUnits > 0 && sum < m.MinorUnits) || (other.MinorUnits < 0 && sum > m.MinorUnits) {
		return Money{}, ErrMoneyOverflow
	}

	return Money{MinorUnits: sum, Currency: m.Currency}, nil
}

func (m Money) Sub(other Money) (Money, error) {
	if m.Currency != other.Currency {
		return Money{}, fmt.Errorf("%w: %s vs %s", ErrCurrencyMismatch, m.Currency, other.Currency)
	}

	diff := m.MinorUnits - other.MinorUnits
	if (other.MinorUnits > 0 && diff > m.MinorUnits) || (other.MinorUnits < 0 && diff < m.MinorUnits) {
		return Money{}, ErrMoneyOverflow
	}

	return Money{MinorUnits: diff, Currency: m.Currency}, nil
}

func ToMinorUnit(amount string) (int64, error) {
	cleaned := strings.TrimSpace(strings.ReplaceAll(amount, ",", ""))
	if !moneyDecimalPattern.MatchString(cleaned) {
		return 0, ErrInvalidMoneyAmount
	}

	majorStr, minorStr, hasDot := strings.Cut(cleaned, ".")
	if !hasDot {
		minorStr = "00"
	} else if len(minorStr) == 1 {
		minorStr += "0"
	}

	major, err := strconv.ParseInt(majorStr, 10, 64)
	if err != nil {
		return 0, ErrMoneyOverflow
	}

	minor, err := strconv.ParseInt(minorStr, 10, 64)
	if err != nil {
		return 0, ErrMoneyOverflow
	}

	if major > (math.MaxInt64-minor)/100 {
		return 0, ErrMoneyOverflow
	}

	return major*100 + minor, nil
}

func ToMinorUnitFromInt(majorUnits int64) (int64, error) {
	if majorUnits < 0 {
		return 0, ErrInvalidMoneyAmount
	}

	if majorUnits > math.MaxInt64/100 {
		return 0, ErrMoneyOverflow
	}

	return majorUnits * 100, nil
}

func ToDecimal(minorUnits int64) string {
	sign := ""
	var abs uint64
	if minorUnits < 0 {
		sign = "-"
		abs = uint64(-(minorUnits + 1)) + 1
	} else {
		abs = uint64(minorUnits)
	}

	return fmt.Sprintf("%s%d.%02d", sign, abs/100, abs%100)
}

func NormalizeCurrency(currency string, fallback string) (string, error) {
	if strings.TrimSpace(fallback) == "" {
		fallback = "NGN"
	}

	raw := currency
	if strings.TrimSpace(raw) == "" {
		raw = fallback
	}

	normalized := strings.ToUpper(strings.TrimSpace(raw))
	if !currencyCodePattern.MatchString(normalized) {
		return "", ErrInvalidCurrency
	}

	return normalized, nil
}
