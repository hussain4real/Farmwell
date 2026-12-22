package feature_test

import (
	"crypto/ecdh"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"
	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"
	"go.laravel.com/model"
	"go.laravel.com/notification"
	"go.laravel.com/notificationtest"
	"go.laravel.com/queuetest"

	"app/actions/audit"
	notifact "app/actions/notifications"
	"app/database/factories"
	"app/jobs"
	"app/models"
	notif "app/notifications"
	"app/services"
	"app/tests"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return fn(req)
}

func seedMember(t *testing.T, client *laraveltest.Client, team models.Team, user models.User, role string) {
	t.Helper()
	membership := models.Membership{
		TeamID: team.ID,
		UserID: user.ID,
		Role:   role,
	}
	if err := model.Create(client.Context(), &membership); err != nil {
		t.Fatalf("create membership: %v", err)
	}
}

func seedApprovalFixture(t *testing.T, client *laraveltest.Client, team models.Team, farm models.Farm, investor models.User, requester models.User) (models.InvestorAgreement, models.ApprovalRequest) {
	t.Helper()
	agreement := models.InvestorAgreement{
		TeamID:                        team.ID,
		InvestorID:                    investor.ID,
		FarmID:                        farm.ID,
		Title:                         "Dry Season Maize",
		Status:                        "active",
		Currency:                      "NGN",
		AmountCommittedMinor:          5000000,
		AmountFundedMinor:             2500000,
		CapitalRecoveryRule:           "capital_first",
		InvestorProfitSharePercentage: 40,
		FarmProfitSharePercentage:     60,
	}
	if err := model.Create(client.Context(), &agreement); err != nil {
		t.Fatalf("create investor agreement: %v", err)
	}

	req := models.ApprovalRequest{
		TeamID:               team.ID,
		InvestorAgreementID:  agreement.ID,
		FarmID:               &farm.ID,
		RequestedByID:        &requester.ID,
		RequestType:          "expense",
		TriggerType:          "threshold",
		Status:               "pending",
		RequestedAmountMinor: 125000,
		Currency:             "NGN",
		RequestedAt:          date.Now(client.Context()).UTC(),
	}
	if err := model.Create(client.Context(), &req); err != nil {
		t.Fatalf("create approval request: %v", err)
	}

	return agreement, req
}

func seedFarmAndTask(t *testing.T, client *laraveltest.Client, team models.Team, creator models.User, title string) (models.Farm, models.FarmTask) {
	t.Helper()
	farm := models.Farm{
		TeamID:   team.ID,
		Name:     "North Ridge Farm",
		FarmType: "poultry",
		Status:   "active",
	}
	if err := model.Create(client.Context(), &farm); err != nil {
		t.Fatalf("create farm: %v", err)
	}

	dueOn := date.Today(client.Context()).AddDays(2)
	task := models.FarmTask{
		TeamID:      team.ID,
		FarmID:      farm.ID,
		CreatedByID: &creator.ID,
		Title:       title,
		DueOn:       dueOn,
		Status:      "planned",
	}
	if err := model.Create(client.Context(), &task); err != nil {
		t.Fatalf("create farm task: %v", err)
	}

	return farm, task
}

func generatePushSubscription(t *testing.T, client *laraveltest.Client, user models.User) models.PushSubscription {
	t.Helper()
	priv, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate ecdh key: %v", err)
	}
	authBytes := make([]byte, 16)
	if _, err := rand.Read(authBytes); err != nil {
		t.Fatalf("generate auth bytes: %v", err)
	}

	endpoint := "https://push.example.test/subscriptions/" + base64.RawURLEncoding.EncodeToString(authBytes)
	sum := sha256.Sum256([]byte(endpoint))

	sub := models.PushSubscription{
		UserID:       user.ID,
		EndpointHash: hex.EncodeToString(sum[:]),
		Endpoint:     crypt.NewEncrypted(endpoint),
		PublicKey:    crypt.NewEncrypted(base64.RawURLEncoding.EncodeToString(priv.PublicKey().Bytes())),
		AuthToken:    crypt.NewEncrypted(base64.RawURLEncoding.EncodeToString(authBytes)),
	}
	if err := model.Create(client.Context(), &sub); err != nil {
		t.Fatalf("create push subscription: %v", err)
	}
	return sub
}

func TestNotificationRoutesRequireAuthAndMembership(t *testing.T) {
	client := tests.New(t)
	owner := client.Create(factories.User)
	outsider := client.Create(factories.User)
	team := client.Create(factories.Team)
	seedMember(t, client, team, owner, "owner")

	client.Get("/" + team.Slug + "/notifications").AssertRedirect("/login")

	resp := client.ActingAs(&outsider).Get("/" + team.Slug + "/notifications/count")
	if resp.Status != http.StatusForbidden && resp.Status != http.StatusNotFound {
		t.Fatalf("expected 403 or 404 for non-member, got %d", resp.Status)
	}
}

func TestNotificationsIndexCountRecentAndCategoryFilters(t *testing.T) {
	client := tests.New(t)
	owner := client.Create(factories.User)
	investor := client.Create(factories.User)
	team := client.Create(factories.Team)
	seedMember(t, client, team, owner, "owner")
	seedMember(t, client, team, investor, "investor")

	farm, task := seedFarmAndTask(t, client, team, owner, "Check poultry drinkers")
	_, approval := seedApprovalFixture(t, client, team, farm, investor, owner)

	taskNotice, err := notifact.QueueWorkspaceNotification(client.Context(), team, owner, "task.reminder", "task.reminder:"+task.Title, task.ID, nil)
	if err != nil || taskNotice == nil {
		t.Fatalf("queue task notice: notice=%v err=%v", taskNotice, err)
	}
	approvalNotice, err := notifact.QueueWorkspaceNotification(client.Context(), team, owner, "approval.clarification", "approval.clarification:1", approval.ID, nil)
	if err != nil || approvalNotice == nil {
		t.Fatalf("queue approval notice: notice=%v err=%v", approvalNotice, err)
	}
	investorNotice, err := notifact.QueueWorkspaceNotification(client.Context(), team, investor, "approval.created", "approval.created:1", approval.ID, nil)
	if err != nil || investorNotice == nil {
		t.Fatalf("queue investor notice: notice=%v err=%v", investorNotice, err)
	}

	home := client.Get("/").AssertOK()
	version := ""
	if idx := strings.Index(home.Body, `"version":"`); idx >= 0 {
		rest := home.Body[idx+len(`"version":"`):]
		if end := strings.IndexByte(rest, '"'); end >= 0 {
			version = rest[:end]
		}
	}

	page := client.ActingAs(&owner).
		WithHeader("X-Inertia", "true").
		WithHeader("X-Inertia-Version", version).
		Get("/" + team.Slug + "/notifications").AssertOK()
	var inertiaBody struct {
		Component string `json:"component"`
		URL       string `json:"url"`
		Props     struct {
			Filter        string         `json:"filter"`
			Category      string         `json:"category"`
			Counts        map[string]int `json:"counts"`
			Notifications struct {
				Data         []notifact.PresentedNotification `json:"data"`
				FirstPageURL string                           `json:"first_page_url"`
			} `json:"notifications"`
		} `json:"props"`
	}
	if err := json.Unmarshal([]byte(page.Body), &inertiaBody); err != nil {
		t.Fatalf("decode inertia page: %v (body=%s)", err, page.Body)
	}
	if inertiaBody.Component != "notifications/Index" {
		t.Fatalf("expected component notifications/Index, got %q", inertiaBody.Component)
	}
	if strings.Contains(inertiaBody.URL, "/_t/") || strings.Contains(inertiaBody.Props.Notifications.FirstPageURL, "/_t/") {
		t.Fatalf("internal /_t/ prefix leaked: url=%q first_page_url=%q", inertiaBody.URL, inertiaBody.Props.Notifications.FirstPageURL)
	}
	if inertiaBody.Props.Filter != "all" || inertiaBody.Props.Category != "all" || inertiaBody.Props.Counts["unread"] != 2 || len(inertiaBody.Props.Notifications.Data) != 2 {
		t.Fatalf("unexpected inertia props: %+v", inertiaBody.Props)
	}

	countResp := client.ActingAs(&owner).GetJSON("/" + team.Slug + "/notifications/count").AssertOK()
	if cc := countResp.Header.Get("Cache-Control"); cc != "private, no-store" {
		t.Fatalf("expected Cache-Control private, no-store, got %q", cc)
	}
	var countBody struct {
		UnreadCount int `json:"unreadCount"`
	}
	if err := json.Unmarshal([]byte(countResp.Body), &countBody); err != nil {
		t.Fatalf("decode count: %v", err)
	}
	if countBody.UnreadCount != 2 {
		t.Fatalf("expected 2 unread owner notifications, got %d", countBody.UnreadCount)
	}

	recentResp := client.ActingAs(&owner).GetJSON("/" + team.Slug + "/notifications/recent?category=finance").AssertOK()
	if cc := recentResp.Header.Get("Cache-Control"); cc != "private, no-store" {
		t.Fatalf("expected Cache-Control private, no-store, got %q", cc)
	}
	var recentBody struct {
		UnreadCount   int                              `json:"unreadCount"`
		Notifications []notifact.PresentedNotification `json:"notifications"`
	}
	if err := json.Unmarshal([]byte(recentResp.Body), &recentBody); err != nil {
		t.Fatalf("decode recent: %v", err)
	}
	if len(recentBody.Notifications) != 1 || recentBody.Notifications[0].ID != approvalNotice.ID {
		t.Fatalf("expected only approval notice for finance category, got %+v", recentBody.Notifications)
	}

	// Investor sees only their own approval.created notice, never owner's task notice.
	invRecent := client.ActingAs(&investor).GetJSON("/" + team.Slug + "/notifications/recent").AssertOK()
	var invBody struct {
		UnreadCount   int                              `json:"unreadCount"`
		Notifications []notifact.PresentedNotification `json:"notifications"`
	}
	if err := json.Unmarshal([]byte(invRecent.Body), &invBody); err != nil {
		t.Fatalf("decode investor recent: %v", err)
	}
	if invBody.UnreadCount != 1 || len(invBody.Notifications) != 1 || invBody.Notifications[0].ID != investorNotice.ID {
		t.Fatalf("unexpected investor notices: %+v", invBody)
	}
}

func TestNotificationLifecycleReadOpenToggleArchiveSnoozeAndReadAll(t *testing.T) {
	client := tests.New(t)
	owner := client.Create(factories.User)
	other := client.Create(factories.User)
	team := client.Create(factories.Team)
	seedMember(t, client, team, owner, "owner")
	seedMember(t, client, team, other, "owner")

	farm, task1 := seedFarmAndTask(t, client, team, owner, "Vaccinate batch A")
	task2 := models.FarmTask{
		TeamID:      team.ID,
		FarmID:      farm.ID,
		CreatedByID: &owner.ID,
		Title:       "Clean coop B",
		DueOn:       date.Today(client.Context()).AddDays(3),
		Status:      "planned",
	}
	if err := model.Create(client.Context(), &task2); err != nil {
		t.Fatalf("create task2: %v", err)
	}

	n1, err := notifact.QueueWorkspaceNotification(client.Context(), team, owner, "task.reminder", "task.reminder:1", task1.ID, nil)
	if err != nil || n1 == nil {
		t.Fatalf("queue n1: %v", err)
	}
	n2, err := notifact.QueueWorkspaceNotification(client.Context(), team, owner, "task.reminder", "task.reminder:2", task2.ID, nil)
	if err != nil || n2 == nil {
		t.Fatalf("queue n2: %v", err)
	}

	base := "/" + team.Slug + "/notifications"

	// Open redirects without marking as read.
	openResp := client.WithoutRedirects().ActingAs(&owner).Get(base + "/" + itoaTest(n1.ID) + "/open")
	openResp.AssertStatus(http.StatusFound)
	if loc := openResp.Header.Get("Location"); !strings.Contains(loc, "farm-tasks") || strings.Contains(loc, "/_t/") {
		t.Fatalf("expected farm-tasks redirect without /_t/, got %q", loc)
	}
	client.Refresh(n1)
	if n1.ReadAt != nil {
		t.Fatalf("open should not mark notification as read")
	}

	// Cross-user isolation: another member of the same team cannot access owner's notification.
	client.ActingAs(&other).PostJSON(base+"/"+itoaTest(n1.ID)+"/toggle-read", nil).AssertStatus(http.StatusNotFound)

	// Toggle read on and off via JSON.
	toggleOn := client.ActingAs(&owner).PostJSON(base+"/"+itoaTest(n1.ID)+"/toggle-read", nil).AssertOK()
	var togglePayload struct {
		UnreadCount int     `json:"unreadCount"`
		ReadAt      *string `json:"readAt"`
	}
	if err := json.Unmarshal([]byte(toggleOn.Body), &togglePayload); err != nil {
		t.Fatalf("decode toggleOn: %v", err)
	}
	if togglePayload.UnreadCount != 1 || togglePayload.ReadAt == nil {
		t.Fatalf("unexpected toggleOn payload: %+v", togglePayload)
	}
	client.ActingAs(&owner).PostJSON(base+"/"+itoaTest(n1.ID)+"/toggle-read", nil).AssertOK()
	client.Refresh(n1)
	if n1.ReadAt != nil {
		t.Fatalf("expected second toggle to clear read_at")
	}

	// Snooze rejects invalid preset.
	client.ActingAs(&owner).PostJSON(base+"/"+itoaTest(n1.ID)+"/snooze", map[string]any{"preset": "forever"}).
		AssertStatus(http.StatusUnprocessableEntity)

	// Snooze valid preset hides notice from active inbox, then unsnooze restores it.
	snoozeResp := client.ActingAs(&owner).PostJSON(base+"/"+itoaTest(n1.ID)+"/snooze", map[string]any{"preset": "3h"}).AssertOK()
	var toastPayload struct {
		UnreadCount int            `json:"unreadCount"`
		Toast       map[string]any `json:"toast"`
	}
	if err := json.Unmarshal([]byte(snoozeResp.Body), &toastPayload); err != nil {
		t.Fatalf("decode snooze: %v", err)
	}
	if toastPayload.UnreadCount != 1 {
		t.Fatalf("expected 1 active unread while n1 snoozed, got %d", toastPayload.UnreadCount)
	}
	if action, ok := toastPayload.Toast["action"].(map[string]any); ok {
		if u, _ := action["url"].(string); strings.Contains(u, "/_t/") {
			t.Fatalf("snooze undo URL leaked /_t/: %q", u)
		}
	}
	client.Refresh(n1)
	if n1.SnoozedUntil == nil {
		t.Fatalf("expected snoozed_until to be populated")
	}

	// Read endpoint marks read AND clears snoozed_until.
	client.WithoutRedirects().ActingAs(&owner).Post(base+"/"+itoaTest(n1.ID)+"/read", url.Values{}).AssertStatus(http.StatusFound)
	client.Refresh(n1)
	if n1.ReadAt == nil || n1.SnoozedUntil != nil {
		t.Fatalf("expected read to set read_at and clear snoozed_until, got read=%v snoozed=%v", n1.ReadAt, n1.SnoozedUntil)
	}

	// Archive and unarchive.
	client.ActingAs(&owner).PostJSON(base+"/"+itoaTest(n2.ID)+"/archive", nil).AssertOK()
	client.Refresh(n2)
	if n2.ArchivedAt == nil {
		t.Fatalf("expected archived_at to be set")
	}
	client.ActingAs(&owner).PostJSON(base+"/"+itoaTest(n2.ID)+"/unarchive", nil).AssertOK()
	client.Refresh(n2)
	if n2.ArchivedAt != nil {
		t.Fatalf("expected archived_at to be cleared on unarchive")
	}

	// Re-snooze n1 (with unread n2 active), mark n1 unread, then read-all should only mark active n2.
	if err := model.Update(client.Context(), n1, db.Values{"read_at": nil}); err != nil {
		t.Fatal(err)
	}
	client.ActingAs(&owner).PostJSON(base+"/"+itoaTest(n1.ID)+"/snooze", map[string]any{"preset": "tomorrow"}).AssertOK()
	client.ActingAs(&owner).PostJSON(base+"/read-all", nil).AssertOK()
	client.Refresh(n1)
	client.Refresh(n2)
	if n2.ReadAt == nil {
		t.Fatalf("expected active n2 to be marked read by read-all")
	}
	if n1.ReadAt != nil {
		t.Fatalf("expected snoozed n1 to stay unread after read-all")
	}
	client.ActingAs(&owner).PostJSON(base+"/"+itoaTest(n1.ID)+"/unsnooze", nil).AssertOK()
	client.Refresh(n1)
	if n1.SnoozedUntil != nil {
		t.Fatalf("expected unsnooze to clear snoozed_until")
	}
}

func TestDeliverWorkspaceNotificationEmailPushWhatsAppAndDeferral(t *testing.T) {
	privKey, pubKey, err := webpush.GenerateVAPIDKeys()
	if err != nil {
		t.Fatalf("generate vapid keys: %v", err)
	}

	client := tests.New(t, laraveltest.Env(map[string]string{
		"WEB_PUSH_PUBLIC_KEY":                  pubKey,
		"WEB_PUSH_PRIVATE_KEY":                 privKey,
		"WEB_PUSH_SUBJECT":                     "mailto:alerts@farmwell.test",
		"WHATSAPP_CLOUD_ENABLED":               "true",
		"WHATSAPP_CLOUD_ACCESS_TOKEN":          "wa-test-token",
		"WHATSAPP_CLOUD_PHONE_NUMBER_ID":       "123456789",
		"WHATSAPP_CLOUD_NOTIFICATION_TEMPLATE": "farmwell_alert",
		"WHATSAPP_CLOUD_API_VERSION":           "v25.0",
	}))
	sentNotifs := notificationtest.New(client)
	fakeHTTP := httpclienttest.New(client).Respond("graph.facebook.com/*", httpclienttest.JSON(map[string]any{"messages": []map[string]string{{"id": "wamid.1"}}}))

	var pushStatus = http.StatusCreated
	var pushCalls int
	services.From(client.Context()).WebPush.HTTPClient = &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			pushCalls++
			return &http.Response{
				StatusCode: pushStatus,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader("")),
				Request:    req,
			}, nil
		}),
	}

	ownerEmail := "owner@farmwell.test"
	owner := client.Create(factories.User, func(u *models.User) {
		u.Email = &ownerEmail
		prefs := db.NewJSON(map[string]any{
			"channels": map[string]any{
				"operations": map[string]any{"push": true, "whatsapp": true},
			},
		})
		u.NotificationPreferences = &prefs
	})
	team := client.Create(factories.Team)
	seedMember(t, client, team, owner, "owner")
	_, task := seedFarmAndTask(t, client, team, owner, "Check borehole pump")
	sub := generatePushSubscription(t, client, owner)

	waSession := models.WhatsappAssistantSession{
		WaID:          "2348099990001",
		UserID:        owner.ID,
		TeamID:        &team.ID,
		IsActive:      new(true),
		LastInboundAt: new(date.Now(client.Context()).UTC()),
	}
	if err := model.Create(client.Context(), &waSession); err != nil {
		t.Fatal(err)
	}

	notice, err := notifact.QueueWorkspaceNotification(client.Context(), team, owner, "task.reminder", "task.reminder:deliver", task.ID, nil)
	if err != nil || notice == nil {
		t.Fatalf("queue workspace notification: %v", err)
	}

	deliveries, err := model.Query[models.NotificationDelivery]().
		WhereEq("workspace_notification_id", notice.ID).
		OrderBy("id").
		Get(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(deliveries) != 3 {
		t.Fatalf("expected 3 deliveries (email, push, whatsapp), got %d", len(deliveries))
	}

	for _, d := range deliveries {
		client.Attempt(jobs.DeliverWorkspaceNotification{DeliveryID: d.ID}).AssertSucceeded()
		client.Refresh(&d)
		if d.Status != "sent" {
			t.Fatalf("expected delivery %s to be sent, got %s", d.Channel, d.Status)
		}
	}

	sentNotifs.AssertSentTo(notification.Routes{"mail": mail.Addr(ownerEmail, owner.Name)}, func(s notificationtest.Sent[notif.WorkspaceAlert]) bool {
		return s.Notification.Title == "Farm task reminder"
	})
	if pushCalls != 1 {
		t.Fatalf("expected 1 push call, got %d", pushCalls)
	}
	fakeHTTP.AssertSent(func(req *httpclienttest.Request) bool {
		return strings.Contains(req.URL, "graph.facebook.com") && req.Data()["type"] == "text"
	})

	// Expired push subscription (410) deletes subscription and marks delivery skipped.
	pushStatus = http.StatusGone
	subDelivery := models.NotificationDelivery{
		WorkspaceNotificationID: notice.ID,
		Channel:                 "push",
		TargetID:                sub.ID,
		Status:                  "pending",
		Attempts:                0,
		AvailableAt:             date.Now(client.Context()).UTC().Add(-time.Minute),
	}
	// Replace existing push row to avoid unique constraint.
	if _, err := db.Table("notification_deliveries").WhereEq("workspace_notification_id", notice.ID).WhereEq("channel", "push").Delete(client.Context()); err != nil {
		t.Fatal(err)
	}
	if err := model.Create(client.Context(), &subDelivery); err != nil {
		t.Fatal(err)
	}
	client.Attempt(jobs.DeliverWorkspaceNotification{DeliveryID: subDelivery.ID}).AssertSucceeded()
	client.Refresh(&subDelivery)
	if subDelivery.Status != "skipped" {
		t.Fatalf("expected expired push delivery to be skipped, got %s", subDelivery.Status)
	}
	client.AssertModelMissing(&sub)

	// Closed 24h WhatsApp window falls back to template send.
	expiredInbound := date.Now(client.Context()).UTC().Add(-48 * time.Hour)
	if err := model.Update(client.Context(), &waSession, db.Values{"last_inbound_at": expiredInbound}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Table("notification_deliveries").WhereEq("workspace_notification_id", notice.ID).WhereEq("channel", "whatsapp").Delete(client.Context()); err != nil {
		t.Fatal(err)
	}
	waDelivery := models.NotificationDelivery{
		WorkspaceNotificationID: notice.ID,
		Channel:                 "whatsapp",
		TargetID:                0,
		Status:                  "pending",
		Attempts:                0,
		AvailableAt:             date.Now(client.Context()).UTC().Add(-time.Minute),
	}
	if err := model.Create(client.Context(), &waDelivery); err != nil {
		t.Fatal(err)
	}
	client.Attempt(jobs.DeliverWorkspaceNotification{DeliveryID: waDelivery.ID}).AssertSucceeded()
	client.Refresh(&waDelivery)
	if waDelivery.Status != "sent" {
		t.Fatalf("expected template WhatsApp delivery to succeed, got %s", waDelivery.Status)
	}
	fakeHTTP.AssertSent(func(req *httpclienttest.Request) bool {
		return strings.Contains(req.URL, "graph.facebook.com") && req.Data()["type"] == "template"
	})

	// Paused notifications defer delivery and restore attempt count.
	pausedUntil := date.Now(client.Context()).UTC().Add(2 * time.Hour)
	if err := model.Update(client.Context(), &owner, db.Values{"notifications_paused_until": pausedUntil}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Table("notification_deliveries").WhereEq("workspace_notification_id", notice.ID).WhereEq("channel", "email").Delete(client.Context()); err != nil {
		t.Fatal(err)
	}
	deferred := models.NotificationDelivery{
		WorkspaceNotificationID: notice.ID,
		Channel:                 "email",
		TargetID:                0,
		Status:                  "pending",
		Attempts:                0,
		AvailableAt:             date.Now(client.Context()).UTC().Add(-time.Minute),
	}
	if err := model.Create(client.Context(), &deferred); err != nil {
		t.Fatal(err)
	}
	client.Attempt(jobs.DeliverWorkspaceNotification{DeliveryID: deferred.ID}).AssertSucceeded()
	client.Refresh(&deferred)
	if deferred.Status != "pending" || deferred.Attempts != 0 || !deferred.AvailableAt.After(date.Now(client.Context()).UTC().Add(time.Hour)) {
		t.Fatalf("expected paused delivery to stay pending with attempts=0 and future available_at, got %+v", deferred)
	}
}

func TestIdempotencyFrozenTeamAuditAndTeamInvitation(t *testing.T) {
	client := tests.New(t)
	sent := notificationtest.New(client)
	_ = queuetest.New(client)

	owner := client.Create(factories.User)
	team := client.Create(factories.Team)
	seedMember(t, client, team, owner, "owner")
	_, task := seedFarmAndTask(t, client, team, owner, "Log feed usage")

	first, err := notifact.QueueWorkspaceNotification(client.Context(), team, owner, "task.assigned", "task.assigned:dup", task.ID, nil)
	if err != nil || first == nil {
		t.Fatalf("first queue failed: %v", err)
	}
	second, err := notifact.QueueWorkspaceNotification(client.Context(), team, owner, "task.assigned", "task.assigned:dup", task.ID, nil)
	if err != nil || second != nil {
		t.Fatalf("expected duplicate queue to return nil without error, got %v %v", second, err)
	}
	client.AssertDatabaseCount("workspace_notifications", 1)

	t.Setenv("FROZEN_TEAM_SLUG", team.Slug)
	blocked, err := notifact.QueueWorkspaceNotification(client.Context(), team, owner, "task.assigned", "task.assigned:frozen", task.ID, nil)
	if err != nil || blocked != nil {
		t.Fatalf("expected frozen team notification to be skipped, got %v %v", blocked, err)
	}
	client.AssertDatabaseCount("workspace_notifications", 1)

	// Audit recording leaves empty maps nil.
	subjType, subjID := audit.SubjectRef("App\\Models\\User", owner.ID)
	reason := "Unit test audit"
	ev, err := audit.Record(client.Context(), audit.Input{
		TeamID:      &team.ID,
		ActorID:     &owner.ID,
		Action:      "team.updated",
		SubjectType: subjType,
		SubjectID:   subjID,
		NewValues:   map[string]any{"name": team.Name},
		Reason:      &reason,
	})
	if err != nil {
		t.Fatalf("audit.Record: %v", err)
	}
	if ev.OldValues != nil || ev.Metadata != nil {
		t.Fatalf("expected empty OldValues/Metadata to be nil, got %+v", ev)
	}

	// TeamInvitation sends via notification.Routes.
	invitee := "new-member@farmwell.test"
	inv := models.TeamInvitation{
		TeamID:    team.ID,
		Email:     &invitee,
		Role:      "operator",
		InvitedBy: owner.ID,
	}
	if err := model.Create(client.Context(), &inv); err != nil {
		t.Fatalf("create invitation: %v", err)
	}
	route := notification.Routes{"mail": mail.Addr(invitee)}
	if err := notification.Send(client.Context(), notif.TeamInvitation{
		Invitation:  inv,
		TeamName:    team.Name,
		InviterName: owner.Name,
	}, route); err != nil {
		t.Fatalf("send team invitation: %v", err)
	}
	sent.AssertSentTo(route, func(s notificationtest.Sent[notif.TeamInvitation]) bool {
		return s.Mail != nil &&
			strings.Contains(s.Mail.Subject, team.Name) &&
			strings.Contains(s.Mail.Text, "/invitations/"+inv.Code+"/accept")
	})
}

func itoaTest(v int64) string {
	b, _ := json.Marshal(v)
	return string(b)
}
