package support

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	NotificationCategoryFinance    = "finance"
	NotificationCategoryOperations = "operations"
	DefaultQuietStart              = "22:00"
	DefaultQuietEnd                = "07:00"
)

var quietTimePattern = regexp.MustCompile(`^(\d{2}):(\d{2})$`)

type NotificationPreferencesInput struct {
	RawPreferences           map[string]any
	FinanceEmailEnabled      bool
	OperationsEmailEnabled   bool
	Timezone                 string
	PausedUntil              *time.Time
}

type NotificationPreferences struct {
	emailChannels    map[string]bool
	pushChannels     map[string]bool
	whatsappChannels map[string]bool
	quietEnabled     bool
	quietStart       string
	quietEnd         string
	timezone         string
	location         *time.Location
	pausedUntil      *time.Time
}

type NotificationChannelPreferences struct {
	InApp    bool `json:"inApp"`
	Email    bool `json:"email"`
	Push     bool `json:"push"`
	WhatsApp bool `json:"whatsapp"`
}

type NotificationChannelsData struct {
	Finance    NotificationChannelPreferences `json:"finance"`
	Operations NotificationChannelPreferences `json:"operations"`
}

type NotificationQuietHoursData struct {
	Enabled bool   `json:"enabled"`
	Start   string `json:"start"`
	End     string `json:"end"`
}

type NotificationPreferencesData struct {
	Channels    NotificationChannelsData   `json:"channels"`
	QuietHours  NotificationQuietHoursData `json:"quietHours"`
	Timezone    string                     `json:"timezone"`
	PausedUntil *string                    `json:"pausedUntil"`
}

func NewNotificationPreferences(input NotificationPreferencesInput) *NotificationPreferences {
	prefs := input.RawPreferences
	channels := asMap(prefs["channels"])
	quiet := asMap(prefs["quiet_hours"])

	tzName, loc := resolveTimezone(input.Timezone)

	quietStart := DefaultQuietStart
	if raw, ok := quiet["start"].(string); ok && isValidQuietTime(raw) {
		quietStart = raw
	}

	quietEnd := DefaultQuietEnd
	if raw, ok := quiet["end"].(string); ok && isValidQuietTime(raw) {
		quietEnd = raw
	}

	var pausedUntil *time.Time
	if input.PausedUntil != nil {
		u := input.PausedUntil.UTC()
		pausedUntil = &u
	}

	financeChannels := asMap(channels[NotificationCategoryFinance])
	operationsChannels := asMap(channels[NotificationCategoryOperations])

	return &NotificationPreferences{
		emailChannels: map[string]bool{
			NotificationCategoryFinance:    input.FinanceEmailEnabled,
			NotificationCategoryOperations: input.OperationsEmailEnabled,
		},
		pushChannels: map[string]bool{
			NotificationCategoryFinance:    boolOrDefault(financeChannels["push"], true),
			NotificationCategoryOperations: boolOrDefault(operationsChannels["push"], true),
		},
		whatsappChannels: map[string]bool{
			NotificationCategoryFinance:    boolOrDefault(financeChannels["whatsapp"], false),
			NotificationCategoryOperations: boolOrDefault(operationsChannels["whatsapp"], false),
		},
		quietEnabled: boolOrDefault(quiet["enabled"], false),
		quietStart:   quietStart,
		quietEnd:     quietEnd,
		timezone:     tzName,
		location:     loc,
		pausedUntil:  pausedUntil,
	}
}

func ParseNotificationPreferencesJSON(
	raw []byte,
	financeEmailEnabled bool,
	operationsEmailEnabled bool,
	timezone string,
	pausedUntil *time.Time,
) (*NotificationPreferences, error) {
	var parsed map[string]any
	if len(strings.TrimSpace(string(raw))) > 0 {
		if err := json.Unmarshal(raw, &parsed); err != nil {
			return nil, err
		}
	}

	return NewNotificationPreferences(NotificationPreferencesInput{
		RawPreferences:         parsed,
		FinanceEmailEnabled:    financeEmailEnabled,
		OperationsEmailEnabled: operationsEmailEnabled,
		Timezone:               timezone,
		PausedUntil:            pausedUntil,
	}), nil
}

func (p *NotificationPreferences) EmailEnabled(category string) bool {
	return boolOrDefaultMap(p.emailChannels, category, true)
}

func (p *NotificationPreferences) PushEnabled(category string) bool {
	return boolOrDefaultMap(p.pushChannels, category, true)
}

func (p *NotificationPreferences) WhatsAppEnabled(category string) bool {
	return boolOrDefaultMap(p.whatsappChannels, category, false)
}

func (p *NotificationPreferences) QuietHoursEnabled() bool {
	return p.quietEnabled
}

func (p *NotificationPreferences) QuietHoursStart() string {
	return p.quietStart
}

func (p *NotificationPreferences) QuietHoursEnd() string {
	return p.quietEnd
}

func (p *NotificationPreferences) Timezone() string {
	return p.timezone
}

func (p *NotificationPreferences) PausedUntil() *time.Time {
	if p.pausedUntil == nil {
		return nil
	}

	u := p.pausedUntil.UTC()
	return &u
}

func (p *NotificationPreferences) IsPaused(at time.Time) bool {
	return p.pausedUntil != nil && p.pausedUntil.After(at.UTC())
}

func (p *NotificationPreferences) NextDeliveryAt(at time.Time) time.Time {
	candidate := at.UTC()
	if p.pausedUntil != nil && p.pausedUntil.After(candidate) {
		candidate = p.pausedUntil.UTC()
	}

	if !p.quietEnabled || p.quietStart == p.quietEnd {
		return candidate
	}

	local := candidate.In(p.location)
	currentMinutes := local.Hour()*60 + local.Minute()
	startMinutes := quietTimeMinutes(p.quietStart)
	endHour, endMin := quietTimeParts(p.quietEnd)
	endMinutes := endHour*60 + endMin

	if startMinutes > endMinutes {
		if currentMinutes >= startMinutes {
			nextDay := local.AddDate(0, 0, 1)
			return time.Date(nextDay.Year(), nextDay.Month(), nextDay.Day(), endHour, endMin, 0, 0, p.location).UTC()
		}

		if currentMinutes < endMinutes {
			return time.Date(local.Year(), local.Month(), local.Day(), endHour, endMin, 0, 0, p.location).UTC()
		}
	} else if currentMinutes >= startMinutes && currentMinutes < endMinutes {
		return time.Date(local.Year(), local.Month(), local.Day(), endHour, endMin, 0, 0, p.location).UTC()
	}

	return candidate
}

func (p *NotificationPreferences) ToFrontend(at time.Time) NotificationPreferencesData {
	var pausedUntil *string
	if p.IsPaused(at) {
		iso := p.pausedUntil.UTC().Format(time.RFC3339Nano)
		pausedUntil = &iso
	}

	return NotificationPreferencesData{
		Channels: NotificationChannelsData{
			Finance: NotificationChannelPreferences{
				InApp:    true,
				Email:    p.EmailEnabled(NotificationCategoryFinance),
				Push:     p.PushEnabled(NotificationCategoryFinance),
				WhatsApp: p.WhatsAppEnabled(NotificationCategoryFinance),
			},
			Operations: NotificationChannelPreferences{
				InApp:    true,
				Email:    p.EmailEnabled(NotificationCategoryOperations),
				Push:     p.PushEnabled(NotificationCategoryOperations),
				WhatsApp: p.WhatsAppEnabled(NotificationCategoryOperations),
			},
		},
		QuietHours: NotificationQuietHoursData{
			Enabled: p.quietEnabled,
			Start:   p.quietStart,
			End:     p.quietEnd,
		},
		Timezone:    p.timezone,
		PausedUntil: pausedUntil,
	}
}

func ResolvePausePreset(preset string, timezone string, now time.Time) time.Time {
	_, loc := resolveTimezone(timezone)
	base := now.UTC()

	switch preset {
	case "30m":
		return base.Add(30 * time.Minute)
	case "1h":
		return base.Add(time.Hour)
	case "2h":
		return base.Add(2 * time.Hour)
	default:
		nextDay := base.In(loc).AddDate(0, 0, 1)
		return time.Date(nextDay.Year(), nextDay.Month(), nextDay.Day(), 9, 0, 0, 0, loc).UTC()
	}
}

func ResolveSnoozePreset(preset string, timezone string, now time.Time) time.Time {
	_, loc := resolveTimezone(timezone)
	base := now.UTC()

	switch preset {
	case "1h":
		return base.Add(time.Hour)
	case "3h":
		return base.Add(3 * time.Hour)
	case "next_week":
		local := base.In(loc)
		daysAhead := (int(time.Monday) - int(local.Weekday()) + 7) % 7
		if daysAhead == 0 {
			daysAhead = 7
		}
		nextMonday := local.AddDate(0, 0, daysAhead)
		return time.Date(nextMonday.Year(), nextMonday.Month(), nextMonday.Day(), 9, 0, 0, 0, loc).UTC()
	default:
		nextDay := base.In(loc).AddDate(0, 0, 1)
		return time.Date(nextDay.Year(), nextDay.Month(), nextDay.Day(), 9, 0, 0, 0, loc).UTC()
	}
}

func resolveTimezone(tz string) (string, *time.Location) {
	tz = strings.TrimSpace(tz)
	if tz == "" || tz == "Local" {
		return "UTC", time.UTC
	}

	loc, err := time.LoadLocation(tz)
	if err != nil {
		return "UTC", time.UTC
	}

	return tz, loc
}

func isValidQuietTime(value string) bool {
	matches := quietTimePattern.FindStringSubmatch(value)
	if len(matches) != 3 {
		return false
	}

	hour, err := strconv.Atoi(matches[1])
	if err != nil || hour < 0 || hour > 23 {
		return false
	}

	minute, err := strconv.Atoi(matches[2])
	return err == nil && minute >= 0 && minute <= 59
}

func quietTimeParts(value string) (int, int) {
	hour, _ := strconv.Atoi(value[:2])
	minute, _ := strconv.Atoi(value[3:5])
	return hour, minute
}

func quietTimeMinutes(value string) int {
	hour, minute := quietTimeParts(value)
	return hour*60 + minute
}

func asMap(value any) map[string]any {
	if m, ok := value.(map[string]any); ok {
		return m
	}

	return nil
}

func boolOrDefault(value any, fallback bool) bool {
	if b, ok := value.(bool); ok {
		return b
	}

	return fallback
}

func boolOrDefaultMap(m map[string]bool, key string, fallback bool) bool {
	if v, ok := m[key]; ok {
		return v
	}

	return fallback
}
