package feature_test

import (
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/database/factories"
	"app/handlers/settings"
	"app/middleware"
	"app/models"
	"app/support"
	"app/tests"
)

func TestSettingsRedirectAppearanceAndVerificationGuards(t *testing.T) {
	client := tests.New(t)
	unverified := client.Create(factories.User.State(factories.Unverified))

	client.ActingAs(&unverified).WithoutRedirects().
		Get("/settings").
		AssertRedirect("/settings/profile")

	teamsInertiaGet(client.ActingAs(&unverified), "/settings/profile").
		AssertOK().
		AssertJSONPath("component", "settings/Profile")

	// Unverified users cannot access verified settings routes.
	client.ActingAs(&unverified).WithoutRedirects().
		Get("/settings/appearance").
		AssertRedirectToRoute("verification.notice")
	client.ActingAs(&unverified).WithoutRedirects().
		Get("/settings/notifications").
		AssertRedirectToRoute("verification.notice")
	client.ActingAs(&unverified).
		DeleteJSON("/settings/profile", map[string]any{"password": "password"}).
		AssertForbidden()

	verified := client.Create(factories.User)
	teamsInertiaGet(client.ActingAs(&verified), "/settings/appearance").
		AssertOK().
		AssertJSONPath("component", "settings/Appearance")
}

func TestProfileEditUpdateAndDelete(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	other := client.Create(factories.User)

	// Duplicate email fails validation.
	client.ActingAs(&user).WithoutRedirects().
		Patch("/settings/profile", url.Values{
			"name":  {"Updated Name"},
			"email": {*other.Email},
		}).
		AssertInvalid("email")

	// Keeping email keeps email_verified_at.
	client.ActingAs(&user).WithoutRedirects().
		Patch("/settings/profile", url.Values{
			"name":  {"Updated Name"},
			"email": {*user.Email},
		}).
		AssertRedirect("/settings/profile")

	client.Refresh(&user)
	if user.Name != "Updated Name" || user.EmailVerifiedAt == nil {
		t.Fatalf("expected updated name and preserved email_verified_at, got name=%q verified=%v", user.Name, user.EmailVerifiedAt)
	}

	// Changing email clears email_verified_at.
	client.ActingAs(&user).WithoutRedirects().
		Patch("/settings/profile", url.Values{
			"name":  {"Updated Name"},
			"email": {"new-address@example.com"},
		}).
		AssertRedirect("/settings/profile")

	client.Refresh(&user)
	if user.Email == nil || *user.Email != "new-address@example.com" || user.EmailVerifiedAt != nil {
		t.Fatalf("expected email updated and verification reset, got email=%v verified=%v", user.Email, user.EmailVerifiedAt)
	}

	// Phone-only verified user can access verified routes, update name, and cannot set email.
	phone := "+2348012345678"
	phoneVerifiedAt := client.Now()
	phoneUser := client.Create(factories.User, func(u *models.User) {
		u.Email = nil
		u.EmailVerifiedAt = nil
		u.Phone = &phone
		u.PhoneVerifiedAt = &phoneVerifiedAt
	})
	teamsInertiaGet(client.ActingAs(&phoneUser), "/settings/profile").
		AssertOK().
		AssertJSONMatches(func(j *webtest.JSON) {
			j.Equals("props.whatsappAssistant.linked", true)
			j.Equals("props.whatsappAssistant.maskedPhone", "+••• ••• 5678")
			j.Etc()
		})
	client.ActingAs(&phoneUser).WithoutRedirects().
		Patch("/settings/profile", url.Values{
			"name":  {"Phone Farmer"},
			"email": {"blocked@example.com"},
		}).
		AssertInvalid("email")
	client.ActingAs(&phoneUser).WithoutRedirects().
		Patch("/settings/profile", url.Values{"name": {"Phone Farmer"}}).
		AssertRedirect("/settings/profile")

	// Profile deletion rejects wrong password and deletes on correct password.
	deletable := client.Create(factories.User)
	client.ActingAs(&deletable).
		DeleteJSON("/settings/profile", map[string]any{"password": "wrong-password"}).
		AssertInvalid("password")
	client.AssertModelExists(&deletable)

	client.ActingAs(&deletable).WithoutRedirects().
		DeleteJSON("/settings/profile", map[string]any{"password": "password"}).
		AssertRedirect("/").
		AssertGuest()
	client.AssertModelMissing(&deletable)
}

func TestSecurityPageAndPasswordUpdate(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	client.Create(factories.Passkey.For(user, "user"), func(p *models.Passkey) {
		p.Name = "MacBook Touch ID"
	})

	// Password confirmation required for security page.
	client.ActingAs(&user).WithoutRedirects().
		Get("/settings/security").
		AssertRedirectToRoute("password.confirm")

	teamsInertiaGet(
		client.ActingAs(&user).WithSession(map[string]any{
			middleware.PasswordConfirmedAtSessionKey: time.Now().Unix(),
		}),
		"/settings/security",
	).
		AssertOK().
		AssertJSONPath("component", "settings/Security").
		AssertJSONMatches(func(j *webtest.JSON) {
			j.Scope("props", func(props *webtest.JSON) {
				props.Equals("canManageTwoFactor", true)
				props.Equals("canManagePasskeys", true)
				props.Equals("twoFactorEnabled", false)
				props.Count("passkeys", 1)
				props.Equals("passkeys.0.name", "MacBook Touch ID")
				props.Etc()
			})
			j.Etc()
		})

	client.ActingAs(&user).WithoutRedirects().
		Put("/settings/password", url.Values{
			"current_password":      {"wrong"},
			"password":              {"new-password-123"},
			"password_confirmation": {"new-password-123"},
		}).
		AssertInvalid("current_password")

	client.ActingAs(&user).WithoutRedirects().
		Put("/settings/password", url.Values{
			"current_password":      {"password"},
			"password":              {"short"},
			"password_confirmation": {"short"},
		}).
		AssertInvalid("password")

	client.ActingAs(&user).WithoutRedirects().
		From("/settings/security").
		Put("/settings/password", url.Values{
			"current_password":      {"password"},
			"password":              {"new-password-123"},
			"password_confirmation": {"new-password-123"},
		}).
		AssertRedirect("/settings/security")

	client.Refresh(&user)
	if !hash.Check("new-password-123", user.Password) {
		t.Fatalf("expected password hash to be updated")
	}
}

func TestNotificationSettingsPreferencesPauseResumeAndDevices(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{
		"WEB_PUSH_PUBLIC_KEY":  "test-vapid-public",
		"WEB_PUSH_PRIVATE_KEY": "test-vapid-private",
	}))
	user := client.Create(factories.User)
	superAdmin := client.Create(factories.User, func(u *models.User) {
		role := "super_admin"
		u.PlatformRole = &role
	})

	teamsInertiaGet(client.ActingAs(&user), "/settings/notifications").
		AssertOK().
		AssertJSONPath("component", "settings/Notifications").
		AssertJSONMatches(func(j *webtest.JSON) {
			j.Equals("props.vapidPublicKey", "test-vapid-public")
			j.Equals("props.deviceSubscribed", false)
			j.Etc()
		})

	client.ActingAs(&user).WithoutRedirects().
		PatchJSON("/settings/notifications", map[string]any{
			"finance_email_enabled":       false,
			"operations_email_enabled":    true,
			"finance_push_enabled":        false,
			"operations_whatsapp_enabled": true,
			"quiet_hours_enabled":         true,
			"quiet_hours_start":           "22:30",
			"quiet_hours_end":             "06:15",
			"notification_timezone":       "Asia/Qatar",
		}).
		AssertRedirect("/settings/notifications")

	client.Refresh(&user)
	if user.FinanceEmailEnabled == nil || *user.FinanceEmailEnabled {
		t.Fatalf("expected finance_email_enabled=false")
	}
	if user.NotificationTimezone == nil || *user.NotificationTimezone != "Asia/Qatar" {
		t.Fatalf("expected Asia/Qatar timezone, got %v", user.NotificationTimezone)
	}

	// Impersonated preference update is audited; pause and resume are blocked.
	imp := support.NewPlatformImpersonationContext("imp-1", superAdmin.ID, superAdmin.Name, user.ID, user.Name, user.Email, "Support help", client.Now())
	impBrowser := client.NewBrowser()
	impBrowser.ActingAs(&user).WithoutRedirects().
		WithSession(map[string]any{
			support.PlatformImpersonationSessionKey: imp,
		}).
		PatchJSON("/settings/notifications", map[string]any{
			"finance_email_enabled":    true,
			"operations_email_enabled": true,
		}).
		AssertRedirect("/")
	client.AssertDatabaseHas("audit_events", db.Values{
		"actor_id": superAdmin.ID,
		"action":   "platform.notification_preferences_updated",
		"reason":   "Support help",
	})

	impBrowser.ActingAs(&user).
		WithSession(map[string]any{support.PlatformImpersonationSessionKey: imp}).
		PostJSON("/settings/notifications/pause", map[string]any{"preset": "1h"}).
		AssertForbidden()
	impBrowser.ActingAs(&user).
		WithSession(map[string]any{support.PlatformImpersonationSessionKey: imp}).
		DeleteJSON("/settings/notifications/pause").
		AssertForbidden()

	// Pause JSON flow (on non-impersonated browser).
	normalBrowser := client.NewBrowser()
	normalBrowser.ActingAs(&user).
		PostJSON("/settings/notifications/pause", map[string]any{"preset": "bad"}).
		AssertInvalid("preset")

	normalBrowser.ActingAs(&user).
		PostJSON("/settings/notifications/pause", map[string]any{"preset": "2h"}).
		AssertOK().
		AssertJSONMatches(func(j *webtest.JSON) {
			j.Has("pausedUntil")
			j.Equals("toast.type", "info")
		})
	client.Refresh(&user)
	if user.NotificationsPausedUntil == nil {
		t.Fatalf("expected notifications_paused_until to be set")
	}

	// Seed a pending future delivery and confirm resume clears pause & reschedules.
	team := client.Find[models.Team](*user.CurrentTeamID)
	notice := client.Create(factories.WorkspaceNotification.For(team, "team").For(user, "user"))
	client.Create(factories.NotificationDelivery.For(notice, "workspace_notification"), func(d *models.NotificationDelivery) {
		d.Status = "pending"
		d.AvailableAt = client.Now().Add(2 * time.Hour)
	})

	normalBrowser.ActingAs(&user).
		DeleteJSON("/settings/notifications/pause").
		AssertOK().
		AssertJSONMatches(func(j *webtest.JSON) {
			j.Equals("pausedUntil", nil)
			j.Etc()
		})
	client.Refresh(&user)
	if user.NotificationsPausedUntil != nil {
		t.Fatalf("expected notifications_paused_until cleared")
	}

	// WebPush device validation + subscribe + conflict + unsubscribe.
	validEndpoint := "https://fcm.googleapis.com/fcm/send/device-1"
	validP256dh := strings.Repeat("A", 87)
	validAuth := strings.Repeat("B", 22)

	normalBrowser.ActingAs(&user).
		PostJSON("/settings/notifications/device", map[string]any{
			"endpoint": "https://evil.example.com/push",
			"keys": map[string]any{
				"p256dh": validP256dh,
				"auth":   validAuth,
			},
		}).
		AssertInvalid("endpoint")

	subRes := normalBrowser.ActingAs(&user).
		PostJSON("/settings/notifications/device", map[string]any{
			"endpoint": validEndpoint,
			"keys": map[string]any{
				"p256dh": validP256dh,
				"auth":   validAuth,
			},
		}).
		AssertNoContent().
		AssertCookiePresent(settings.DeviceCookieName)

	// Another user attempting to claim same endpoint gets 409 Conflict.
	client.NewBrowser().ActingAs(&superAdmin).
		PostJSON("/settings/notifications/device", map[string]any{
			"endpoint": validEndpoint,
			"keys": map[string]any{
				"p256dh": validP256dh,
				"auth":   validAuth,
			},
		}).
		AssertConflict()

	deviceCookie := ""
	if c := subRes.Cookie(settings.DeviceCookieName); c != nil {
		deviceCookie = c.Value
	}

	normalBrowser.ActingAs(&user).
		WithCookie(settings.DeviceCookieName, deviceCookie).
		DeleteJSON("/settings/notifications/device").
		AssertNoContent().
		AssertCookieExpired(settings.DeviceCookieName)
	client.AssertDatabaseEmpty("push_subscriptions")

	// Missing VAPID keys returns 503.
	noVapidClient := tests.New(t)
	noVapidUser := noVapidClient.Create(factories.User)
	noVapidClient.ActingAs(&noVapidUser).
		PostJSON("/settings/notifications/device", map[string]any{
			"endpoint": validEndpoint,
			"keys": map[string]any{
				"p256dh": validP256dh,
				"auth":   validAuth,
			},
		}).
		AssertStatus(503)
}

func TestWhatsappAssistantLinkCodeAndDisconnect(t *testing.T) {
	disabledClient := tests.New(t)
	disabledUser := disabledClient.Create(factories.User)
	disabledClient.ActingAs(&disabledUser).
		Post("/settings/whatsapp-assistant/link-code", nil).
		AssertNotFound()

	client := tests.New(t, laraveltest.Env(map[string]string{
		"WHATSAPP_CLOUD_ENABLED":       "true",
		"WHATSAPP_CLOUD_DISPLAY_PHONE": "+234 801 234 5678",
	}))
	user := client.Create(factories.User)

	// Pre-seed an older unused link code; generating a new one replaces it.
	oldCode := client.Create(factories.WhatsappAssistantLinkCode.For(user, "user"))

	client.ActingAs(&user).WithoutRedirects().
		Post("/settings/whatsapp-assistant/link-code", nil).
		AssertRedirect("/settings/profile").
		AssertSessionPresent("whatsapp_link_code").
		AssertSessionPresent("whatsapp_link_expires_at")

	client.AssertModelMissing(&oldCode)
	client.AssertDatabaseCount("whatsapp_assistant_link_codes", 1)

	stored, err := model.Query[models.WhatsappAssistantLinkCode]().WhereEq("user_id", user.ID).First(client.Context())
	if err != nil {
		t.Fatalf("expected stored link code: %v", err)
	}
	if len(stored.CodeHash) != sha256.Size*2 {
		t.Fatalf("expected sha256 hex hash, got %q", stored.CodeHash)
	}
	if _, err := hex.DecodeString(stored.CodeHash); err != nil {
		t.Fatalf("invalid hex hash: %v", err)
	}

	// Disconnect deactivates active WhatsApp sessions.
	session := client.Create(factories.WhatsappAssistantSession.For(user, "user"), func(s *models.WhatsappAssistantSession) {
		active := true
		s.IsActive = &active
	})

	client.ActingAs(&user).WithoutRedirects().
		Delete("/settings/whatsapp-assistant").
		AssertRedirect("/settings/profile")

	client.Refresh(&session)
	if session.IsActive == nil || *session.IsActive {
		t.Fatalf("expected whatsapp session deactivated")
	}
}
