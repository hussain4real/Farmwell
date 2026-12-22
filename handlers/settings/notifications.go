package settings

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"go.laravel.com/cookie"
	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/urls"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions/audit"
	"app/middleware"
	"app/models"
	"app/policies"
	"app/services"
	"app/support"
)

// DeviceCookieName stores the encrypted push_subscriptions row ID for the current browser device.
const DeviceCookieName = "farmwell_push_device"

var (
	p256dhPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{87}=?$`)
	authPattern   = regexp.MustCompile(`^[A-Za-z0-9_-]{22}(?:==)?$`)

	timezonesOnce sync.Once
	cachedTZList  []string
)

// UpdateNotificationSettingsForm validates user notification preference updates.
type UpdateNotificationSettingsForm struct {
	FinanceEmailEnabled       *bool                        `json:"finance_email_enabled"`
	OperationsEmailEnabled    *bool                        `json:"operations_email_enabled"`
	FinancePushEnabled        validation.Sometimes[bool]   `json:"finance_push_enabled"`
	OperationsPushEnabled     validation.Sometimes[bool]   `json:"operations_push_enabled"`
	FinanceWhatsappEnabled    validation.Sometimes[bool]   `json:"finance_whatsapp_enabled"`
	OperationsWhatsappEnabled validation.Sometimes[bool]   `json:"operations_whatsapp_enabled"`
	QuietHoursEnabled         validation.Sometimes[bool]   `json:"quiet_hours_enabled"`
	QuietHoursStart           validation.Sometimes[string] `json:"quiet_hours_start"`
	QuietHoursEnd             validation.Sometimes[string] `json:"quiet_hours_end"`
	NotificationTimezone      validation.Sometimes[string] `json:"notification_timezone"`
}

func (f *UpdateNotificationSettingsForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.FinanceEmailEnabled, rule.Required),
		rule.Field(&f.OperationsEmailEnabled, rule.Required),
		rule.Field(&f.QuietHoursStart, rule.DateFormat("15:04")),
		rule.Field(&f.QuietHoursEnd, rule.DateFormat("15:04")),
		rule.Field(&f.NotificationTimezone, rule.Timezone),
	)
}

// PauseNotificationsForm validates notification snooze/pause presets.
type PauseNotificationsForm struct {
	Preset string `json:"preset"`
}

func (f *PauseNotificationsForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Preset, rule.Required, rule.In("30m", "1h", "2h", "tomorrow")),
	)
}

// PushSubscriptionKeys holds browser-supplied ECDH/auth WebPush key material.
type PushSubscriptionKeys struct {
	P256DH string `json:"p256dh"`
	Auth   string `json:"auth"`
}

// StorePushSubscriptionForm validates WebPush device subscription registration.
type StorePushSubscriptionForm struct {
	Endpoint string               `json:"endpoint"`
	Keys     PushSubscriptionKeys `json:"keys"`
}

func (f *StorePushSubscriptionForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Endpoint, rule.Required, rule.URLSchemes("https"), rule.Max(4096), rule.Func(func(_ context.Context, field validation.Field) error {
			endpoint, ok := field.Value.(string)
			if !ok || !SupportsPushEndpoint(endpoint) {
				return field.Fail("This browser push service is unsupported.")
			}
			return nil
		})),
		rule.Field(&f.Keys.P256DH, rule.Required, rule.Regex(p256dhPattern.String())),
		rule.Field(&f.Keys.Auth, rule.Required, rule.Regex(authPattern.String())),
	)
}

type whatsappChannelProp struct {
	Enabled            bool    `json:"enabled"`
	Linked             bool    `json:"linked"`
	MaskedPhone        *string `json:"maskedPhone"`
	TemplateConfigured bool    `json:"templateConfigured"`
}

// EditNotifications renders the user's notification preferences settings page.
func EditNotifications(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return web.Abort(http.StatusUnauthorized)
	}

	var deviceHash *string
	if rawID := r.CookieValue(DeviceCookieName); rawID != "" {
		if id, err := strconv.ParseInt(rawID, 10, 64); err == nil && id > 0 {
			sub, err := model.Query[models.PushSubscription]().
				WhereEq("user_id", user.ID).
				WhereEq("id", id).
				First(r)
			if err == nil {
				h := sub.EndpointHash
				deviceHash = &h
			}
		}
	}

	waID, waLinked := resolveWhatsappRecipient(r, user)
	var maskedPhone *string
	if waLinked && len(waID) >= 4 {
		m := "+••• ••• " + waID[len(waID)-4:]
		maskedPhone = &m
	}

	svc := services.From(r)
	var vapidPublicKey *string
	if svc.WebPushConfig.PrivateKey != "" && svc.WebPushConfig.PublicKey != "" {
		k := svc.WebPushConfig.PublicKey
		vapidPublicKey = &k
	}

	prefs := buildNotificationPreferences(user)

	financeEmail := true
	if user.FinanceEmailEnabled != nil {
		financeEmail = *user.FinanceEmailEnabled
	}
	opsEmail := true
	if user.OperationsEmailEnabled != nil {
		opsEmail = *user.OperationsEmailEnabled
	}

	return inertia.Render("settings/Notifications", inertia.Props{
		"financeEmailEnabled":    financeEmail,
		"operationsEmailEnabled": opsEmail,
		"hasVerifiedEmail":       user.Email != nil && user.HasVerifiedEmail(),
		"vapidPublicKey":         vapidPublicKey,
		"deviceSubscribed":       deviceHash != nil,
		"deviceEndpointHash":     deviceHash,
		"preferences":            prefs.ToFrontend(date.Now(r)),
		"timezones":              availableTimezones(),
		"whatsapp": whatsappChannelProp{
			Enabled:            svc.WhatsAppConfig.Enabled,
			Linked:             waLinked,
			MaskedPhone:        maskedPhone,
			TemplateConfigured: strings.TrimSpace(svc.WhatsAppConfig.NotificationTemplate) != "",
		},
	})
}

// UpdateNotifications persists channel and quiet-hours notification preferences,
// writing an audit record when performed under platform impersonation.
func UpdateNotifications(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return web.Abort(http.StatusUnauthorized)
	}

	imp := middleware.ImpersonationContext(r)
	var impersonator *models.User
	if imp != nil {
		found, err := model.Find[models.User](r, imp.ImpersonatorID)
		if err != nil || !policies.IsSuperAdmin(&found) {
			return web.Abort(http.StatusForbidden)
		}
		impersonator = &found
	}

	form, err := r.Validate[UpdateNotificationSettingsForm]()
	if err != nil {
		return web.Fail(err)
	}

	current := buildNotificationPreferences(user)
	now := date.Now(r)

	oldFinanceEmail := true
	if user.FinanceEmailEnabled != nil {
		oldFinanceEmail = *user.FinanceEmailEnabled
	}
	oldOpsEmail := true
	if user.OperationsEmailEnabled != nil {
		oldOpsEmail = *user.OperationsEmailEnabled
	}

	before := map[string]any{
		"finance_email_enabled":    oldFinanceEmail,
		"operations_email_enabled": oldOpsEmail,
		"notification_timezone":    current.Timezone(),
		"notification_preferences": current.ToFrontend(now),
	}

	financeEmail := *form.FinanceEmailEnabled
	opsEmail := *form.OperationsEmailEnabled
	financePush := boolSometimes(form.FinancePushEnabled, current.PushEnabled(support.NotificationCategoryFinance))
	opsPush := boolSometimes(form.OperationsPushEnabled, current.PushEnabled(support.NotificationCategoryOperations))
	financeWA := boolSometimes(form.FinanceWhatsappEnabled, current.WhatsAppEnabled(support.NotificationCategoryFinance))
	opsWA := boolSometimes(form.OperationsWhatsappEnabled, current.WhatsAppEnabled(support.NotificationCategoryOperations))
	quietEnabled := boolSometimes(form.QuietHoursEnabled, current.QuietHoursEnabled())
	quietStart := stringSometimes(form.QuietHoursStart, current.QuietHoursStart())
	quietEnd := stringSometimes(form.QuietHoursEnd, current.QuietHoursEnd())
	tz := stringSometimes(form.NotificationTimezone, current.Timezone())

	rawPrefs := map[string]any{
		"channels": map[string]any{
			support.NotificationCategoryFinance: map[string]any{
				"push":     financePush,
				"whatsapp": financeWA,
			},
			support.NotificationCategoryOperations: map[string]any{
				"push":     opsPush,
				"whatsapp": opsWA,
			},
		},
		"quiet_hours": map[string]any{
			"enabled": quietEnabled,
			"start":   quietStart,
			"end":     quietEnd,
		},
	}

	if err := db.Transaction(r, func(tx context.Context) error {
		if err := model.Update(tx, user, db.Values{
			"finance_email_enabled":    financeEmail,
			"operations_email_enabled": opsEmail,
			"notification_timezone":    tz,
			"notification_preferences": db.NewJSON(rawPrefs),
		}); err != nil {
			return err
		}

		user.FinanceEmailEnabled = new(financeEmail)
		user.OperationsEmailEnabled = new(opsEmail)
		user.NotificationTimezone = new(tz)
		j := db.NewJSON(rawPrefs)
		user.NotificationPreferences = &j

		if imp != nil && impersonator != nil {
			afterPrefs := buildNotificationPreferences(user)
			team, err := policies.CurrentOrPersonalTeam(tx, user)
			if err != nil {
				return err
			}
			var teamID *int64
			if team != nil {
				id := team.ID
				teamID = &id
			}
			actorID := impersonator.ID
			subjectType, subjectID := audit.SubjectRef("user", user.ID)
			reason := imp.Reason
			if _, err := audit.Record(tx, audit.Input{
				TeamID:      teamID,
				ActorID:     &actorID,
				Action:      "platform.notification_preferences_updated",
				SubjectType: subjectType,
				SubjectID:   subjectID,
				OldValues:   before,
				NewValues: map[string]any{
					"finance_email_enabled":    financeEmail,
					"operations_email_enabled": opsEmail,
					"notification_timezone":    afterPrefs.Timezone(),
					"notification_preferences": afterPrefs.ToFrontend(now),
				},
				Reason: &reason,
				Metadata: map[string]any{
					"impersonation_id": imp.ID,
					"impersonator_id":  impersonator.ID,
					"target_user_id":   user.ID,
				},
			}); err != nil {
				return err
			}
		}

		return nil
	}); err != nil {
		return web.Fail(err)
	}

	support.SuccessToast("Notification preferences saved.").Flash(r)
	return web.Back()
}

// PauseNotifications temporarily mutes email and push notifications until the chosen preset expires.
func PauseNotifications(r *web.Request) *web.Response {
	if middleware.Impersonating(r) {
		return web.Abort(http.StatusForbidden)
	}

	user := models.CurrentUser(r)
	if user == nil {
		return web.Abort(http.StatusUnauthorized)
	}

	form, err := r.Validate[PauseNotificationsForm]()
	if err != nil {
		return web.Fail(err)
	}

	prefs := buildNotificationPreferences(user)
	tz := prefs.Timezone()
	pausedUntil := support.ResolvePausePreset(form.Preset, tz, date.Now(r))

	if err := model.Update(r, user, db.Values{
		"notifications_paused_until": pausedUntil,
	}); err != nil {
		return web.Fail(err)
	}
	user.NotificationsPausedUntil = &pausedUntil

	loc, err := time.LoadLocation(tz)
	if err != nil {
		loc = time.UTC
	}
	resumeURL := "/settings/notifications/pause"
	if resolved, err := urls.Route(r, "settings.notifications.resume"); err == nil {
		resumeURL = resolved
	}

	toast := support.InfoToast("Notifications paused.").
		Description("Email and push alerts are muted until "+pausedUntil.In(loc).Format("Jan 2, 15:04")+".").
		Action("Resume", resumeURL, "delete", nil, false)

	if r.ExpectsJSON() {
		return web.JSON(map[string]any{
			"pausedUntil": pausedUntil.UTC().Format(time.RFC3339Nano),
			"toast":       toast.ToMap(),
		})
	}

	toast.Flash(r)
	return web.Back()
}

// ResumeNotifications clears any notification pause and reschedules future pending deliveries.
func ResumeNotifications(r *web.Request) *web.Response {
	if middleware.Impersonating(r) {
		return web.Abort(http.StatusForbidden)
	}

	user := models.CurrentUser(r)
	if user == nil {
		return web.Abort(http.StatusUnauthorized)
	}

	if err := model.Update(r, user, db.Values{
		"notifications_paused_until": nil,
	}); err != nil {
		return web.Fail(err)
	}
	user.NotificationsPausedUntil = nil

	now := date.Now(r).UTC()
	deliverAt := buildNotificationPreferences(user).NextDeliveryAt(now)

	noticeIDs, err := db.Table("workspace_notifications").
		Where("user_id", "=", user.ID).
		Pluck[int64](r, "id")
	if err != nil {
		return web.Fail(err)
	}

	var updated int64
	if len(noticeIDs) > 0 {
		updated, err = db.Table("notification_deliveries").
			Where("status", "=", "pending").
			Where("available_at", ">", now).
			WhereIn("workspace_notification_id", noticeIDs).
			Update(r, db.Values{"available_at": deliverAt})
		if err != nil {
			return web.Fail(err)
		}
	}

	if updated > 0 {
		middleware.SignalNotificationDueAt(r, deliverAt)
	}

	toast := support.SuccessToast("Notifications resumed.")
	if r.ExpectsJSON() {
		return web.JSON(map[string]any{
			"pausedUntil": nil,
			"toast":       toast.ToMap(),
		})
	}

	toast.Flash(r)
	return web.Back()
}

// SubscribeDevice stores an encrypted browser WebPush subscription and sets the device cookie.
func SubscribeDevice(r *web.Request) *web.Response {
	if middleware.Impersonating(r) {
		return web.Abort(http.StatusForbidden)
	}

	user := models.CurrentUser(r)
	if user == nil {
		return web.Abort(http.StatusUnauthorized)
	}

	svc := services.From(r)
	if svc.WebPushConfig.PublicKey == "" || svc.WebPushConfig.PrivateKey == "" {
		return web.Abort(http.StatusServiceUnavailable)
	}

	form, err := r.Validate[StorePushSubscriptionForm]()
	if err != nil {
		return web.Fail(err)
	}

	sum := sha256.Sum256([]byte(form.Endpoint))
	endpointHash := hex.EncodeToString(sum[:])

	var device models.PushSubscription
	var conflict bool

	if err := db.Transaction(r, func(tx context.Context) error {
		existing, err := model.Query[models.PushSubscription]().
			WhereEq("endpoint_hash", endpointHash).
			First(tx)
		if err != nil {
			if _, missing := errors.AsType[*db.NotFoundError](err); !missing {
				return err
			}

			created := models.PushSubscription{
				UserID:       user.ID,
				EndpointHash: endpointHash,
				Endpoint:     crypt.NewEncrypted(form.Endpoint),
				PublicKey:    crypt.NewEncrypted(form.Keys.P256DH),
				AuthToken:    crypt.NewEncrypted(form.Keys.Auth),
			}
			if err := model.Create(tx, &created); err != nil {
				return err
			}
			device = created
		} else {
			if existing.UserID != user.ID ||
				subtle.ConstantTimeCompare([]byte(existing.PublicKey.Value), []byte(form.Keys.P256DH)) != 1 ||
				subtle.ConstantTimeCompare([]byte(existing.AuthToken.Value), []byte(form.Keys.Auth)) != 1 {
				conflict = true
				return nil
			}
			device = existing
		}

		if rawPrev := r.CookieValue(DeviceCookieName); rawPrev != "" {
			if prevID, err := strconv.ParseInt(rawPrev, 10, 64); err == nil && prevID > 0 && prevID != device.ID {
				if _, err := db.Table("push_subscriptions").
					Where("user_id", "=", user.ID).
					Where("id", "=", prevID).
					Delete(tx); err != nil {
					return err
				}
			}
		}

		return nil
	}); err != nil {
		return web.Fail(err)
	}

	if conflict {
		return web.Abortf(http.StatusConflict, "Renew this device subscription.")
	}

	return web.NoContent().WithCookie(cookie.Forever(DeviceCookieName, strconv.FormatInt(device.ID, 10)))
}

// UnsubscribeDevice removes the current browser's stored WebPush subscription and clears its cookie.
func UnsubscribeDevice(r *web.Request) *web.Response {
	if middleware.Impersonating(r) {
		return web.Abort(http.StatusForbidden)
	}

	user := models.CurrentUser(r)
	if user == nil {
		return web.Abort(http.StatusUnauthorized)
	}

	if rawID := r.CookieValue(DeviceCookieName); rawID != "" {
		if id, err := strconv.ParseInt(rawID, 10, 64); err == nil && id > 0 {
			if _, err := db.Table("push_subscriptions").
				Where("user_id", "=", user.ID).
				Where("id", "=", id).
				Delete(r); err != nil {
				return web.Fail(err)
			}
		}
	}

	return web.NoContent().WithoutCookie(DeviceCookieName)
}

// SupportsPushEndpoint checks that endpoint belongs to a supported browser push service over HTTPS.
func SupportsPushEndpoint(endpoint string) bool {
	if strings.Contains(endpoint, `\`) {
		return false
	}
	for _, r := range endpoint {
		if unicode.IsControl(r) || unicode.IsSpace(r) {
			return false
		}
	}

	parsed, err := url.Parse(endpoint)
	if err != nil {
		return false
	}
	if parsed.Scheme != "https" || parsed.User != nil || parsed.Fragment != "" {
		return false
	}
	if port := parsed.Port(); port != "" && port != "443" {
		return false
	}

	host := strings.ToLower(parsed.Hostname())
	return host == "fcm.googleapis.com" ||
		host == "updates.push.services.mozilla.com" ||
		host == "web.push.apple.com" ||
		strings.HasSuffix(host, ".push.apple.com") ||
		strings.HasSuffix(host, ".notify.windows.com")
}

func buildNotificationPreferences(user *models.User) *support.NotificationPreferences {
	var raw map[string]any
	if user.NotificationPreferences != nil {
		raw = user.NotificationPreferences.V
	}
	financeEmail := true
	if user.FinanceEmailEnabled != nil {
		financeEmail = *user.FinanceEmailEnabled
	}
	opsEmail := true
	if user.OperationsEmailEnabled != nil {
		opsEmail = *user.OperationsEmailEnabled
	}
	tz := ""
	if user.NotificationTimezone != nil {
		tz = *user.NotificationTimezone
	}

	return support.NewNotificationPreferences(support.NotificationPreferencesInput{
		RawPreferences:         raw,
		FinanceEmailEnabled:    financeEmail,
		OperationsEmailEnabled: opsEmail,
		Timezone:               tz,
		PausedUntil:            user.NotificationsPausedUntil,
	})
}

func resolveWhatsappRecipient(r *web.Request, user *models.User) (string, bool) {
	session, err := model.Query[models.WhatsappAssistantSession]().
		WhereEq("user_id", user.ID).
		OrderByDesc("id").
		First(r)
	if err == nil {
		if session.IsActive == nil || !*session.IsActive {
			return "", false
		}
		return session.WaID, true
	}

	if user.Phone != nil && *user.Phone != "" && user.PhoneVerifiedAt != nil {
		return strings.TrimPrefix(*user.Phone, "+"), true
	}

	return "", false
}

func boolSometimes(field validation.Sometimes[bool], fallback bool) bool {
	if field.Present {
		return field.Value
	}
	return fallback
}

func stringSometimes(field validation.Sometimes[string], fallback string) string {
	if field.Present && strings.TrimSpace(field.Value) != "" {
		return strings.TrimSpace(field.Value)
	}
	return fallback
}

func availableTimezones() []string {
	timezonesOnce.Do(func() {
		const zoneDir = "/usr/share/zoneinfo"
		var zones []string
		_ = filepath.WalkDir(zoneDir, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			rel, err := filepath.Rel(zoneDir, path)
			if err != nil || rel == "" {
				return nil
			}
			if !strings.Contains(rel, "/") && rel != "UTC" {
				return nil
			}
			if strings.HasPrefix(rel, "posix/") || strings.HasPrefix(rel, "right/") || strings.HasPrefix(rel, "Etc/") {
				return nil
			}
			if _, loadErr := time.LoadLocation(rel); loadErr == nil {
				zones = append(zones, rel)
			}
			return nil
		})
		if len(zones) == 0 {
			zones = []string{"UTC", "Africa/Lagos", "Asia/Qatar", "Europe/London", "America/New_York"}
		} else {
			if !slices.Contains(zones, "UTC") {
				zones = append(zones, "UTC")
			}
			slices.Sort(zones)
		}
		cachedTZList = zones
	})

	return slices.Clone(cachedTZList)
}
