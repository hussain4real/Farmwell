package support

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"app/enums"
)

func TestMoneyPrecisionFormattingAndCurrency(t *testing.T) {
	cases := []struct {
		input string
		want  int64
	}{
		{"0", 0},
		{"12", 1200},
		{"12.5", 1250},
		{"12.34", 1234},
		{" 1,234,567.89 ", 123456789},
		{"999999999999.99", 99999999999999},
		{"19.99", 1999},
		{"0.01", 1},
	}
	for _, tc := range cases {
		got, err := ToMinorUnit(tc.input)
		if err != nil {
			t.Errorf("ToMinorUnit(%q) unexpected error: %v", tc.input, err)
		}
		if got != tc.want {
			t.Errorf("ToMinorUnit(%q) = %d, want %d", tc.input, got, tc.want)
		}
	}

	for _, invalid := range []string{"", "-1", "12.345", "abc", ".50", "12.", "1e5"} {
		if _, err := ToMinorUnit(invalid); !errors.Is(err, ErrInvalidMoneyAmount) {
			t.Errorf("ToMinorUnit(%q) err = %v, want ErrInvalidMoneyAmount", invalid, err)
		}
	}

	if _, err := ToMinorUnit("92233720368547758.08"); !errors.Is(err, ErrMoneyOverflow) {
		t.Errorf("expected overflow error for MaxInt64+1 minor units, got %v", err)
	}
	if maxVal, err := ToMinorUnit("92233720368547758.07"); err != nil || maxVal != math.MaxInt64 {
		t.Errorf("expected exact MaxInt64, got %d, %v", maxVal, err)
	}

	if got := ToDecimal(0); got != "0.00" {
		t.Errorf("ToDecimal(0) = %q", got)
	}
	if got := ToDecimal(-125); got != "-1.25" {
		t.Errorf("ToDecimal(-125) = %q", got)
	}
	if got := ToDecimal(math.MinInt64); got != "-92233720368547758.08" {
		t.Errorf("ToDecimal(MinInt64) = %q", got)
	}

	if got, err := NormalizeCurrency("", ""); err != nil || got != "NGN" {
		t.Errorf("NormalizeCurrency empty = %q, %v", got, err)
	}
	if got, err := NormalizeCurrency(" qar ", "NGN"); err != nil || got != "QAR" {
		t.Errorf("NormalizeCurrency qar = %q, %v", got, err)
	}
	if _, err := NormalizeCurrency("US", "NGN"); !errors.Is(err, ErrInvalidCurrency) {
		t.Errorf("expected ErrInvalidCurrency, got %v", err)
	}

	m1, err := ParseMoney("1,500.75", "ngn")
	if err != nil {
		t.Fatalf("ParseMoney failed: %v", err)
	}
	m2, err := ParseMoney("49.25", "NGN")
	if err != nil {
		t.Fatalf("ParseMoney failed: %v", err)
	}
	sum, err := m1.Add(m2)
	if err != nil || sum.MinorUnits != 155000 || sum.String() != "NGN 1550.00" {
		t.Errorf("Add = %+v, %v", sum, err)
	}
	diff, err := m1.Sub(m2)
	if err != nil || diff.MinorUnits != 145150 || diff.Decimal() != "1451.50" {
		t.Errorf("Sub = %+v, %v", diff, err)
	}
	usd, _ := NewMoney(100, "USD")
	if _, err := m1.Add(usd); !errors.Is(err, ErrCurrencyMismatch) {
		t.Errorf("expected ErrCurrencyMismatch, got %v", err)
	}
}

func TestPhoneCallingCodeAndPilotPhone(t *testing.T) {
	if code, ok := PhoneCallingCodeForRecipient("+2348012345678"); !ok || code != "+234" {
		t.Errorf("NG code = %q, %v", code, ok)
	}
	if code, ok := PhoneCallingCodeForRecipient("+97450123456"); !ok || code != "+974" {
		t.Errorf("QA code = %q, %v", code, ok)
	}
	if code, ok := PhoneCallingCodeForRecipient("+14155550123"); !ok || code != "+1" {
		t.Errorf("US code = %q, %v", code, ok)
	}
	if code, ok := PhoneCallingCodeForRecipient("+447911123456"); !ok || code != "+44" {
		t.Errorf("UK code = %q, %v", code, ok)
	}
	if _, ok := PhoneCallingCodeForRecipient("2348012345678"); ok {
		t.Errorf("expected missing plus to fail")
	}
	if _, ok := PhoneCallingCodeForRecipient("+2348012345678\n"); ok {
		t.Errorf("expected trailing newline to fail")
	}

	if !IsValidPilotPhone("+2348012345678") {
		t.Errorf("expected valid NG pilot phone")
	}
	if !IsValidPilotPhone("+97450123456") {
		t.Errorf("expected valid QA pilot phone")
	}
	if IsValidPilotPhone("+447911123456") {
		t.Errorf("expected UK phone to fail pilot validation")
	}
	if IsValidPilotPhone("+2340012345678") {
		t.Errorf("expected NG number starting with 0 to fail")
	}
	if got := NormalizePhone("  00 234-801 (234) 5678 "); got != "+2348012345678" {
		t.Errorf("NormalizePhone = %q", got)
	}
	if country, ok := PilotCountryForPhone("+97450123456"); !ok || country != "QA" {
		t.Errorf("PilotCountryForPhone QA = %q, %v", country, ok)
	}
	if !IsPilotHost("pilot.farmwell.test", "pilot.farmwell.test") || IsPilotHost("app.farmwell.test", "pilot.farmwell.test") || IsPilotHost("pilot.farmwell.test", "") {
		t.Errorf("IsPilotHost mismatch")
	}
	if got := PilotInvitationURL("pilot.farmwell.test", "abc+123", "https://farmwell.test"); got != "https://pilot.farmwell.test/login/phone?invite=abc%2B123" {
		t.Errorf("PilotInvitationURL pilot = %q", got)
	}
	if got := PilotInvitationURL("", "code1", "https://farmwell.test/"); got != "https://farmwell.test/login/phone?invite=code1" {
		t.Errorf("PilotInvitationURL fallback = %q", got)
	}
	if got := PilotCallingCode("QA", "NG", "US"); got != "+974" {
		t.Errorf("PilotCallingCode query priority = %q", got)
	}
	if got := PilotCallingCode("US", "QA", "NG"); got != "+974" {
		t.Errorf("PilotCallingCode cookie priority = %q", got)
	}
	if got := PilotCallingCode("", "", "QA"); got != "+974" {
		t.Errorf("PilotCallingCode header priority = %q", got)
	}
	if got := PilotCallingCode("", "", "US"); got != "+234" {
		t.Errorf("PilotCallingCode default = %q", got)
	}
	countries := PilotPhoneCountries()
	countries["US"] = "+1"
	if _, exists := PilotPhoneCountries()["US"]; exists {
		t.Errorf("PilotPhoneCountries must return a defensive copy")
	}
}

func TestSummaryMarkdownSanitization(t *testing.T) {
	if RenderSummaryMarkdown(nil) != nil {
		t.Fatalf("expected nil input to return nil")
	}

	input := "# Weekly Summary\n\n**Yield** increased by 12%.\n\n<script>alert('xss')</script>\n\nInline <img src=x onerror=alert(1)> safe text.\n\n[safe](https://farmwell.test) [js](javascript:alert(1)) [vb](vbscript:msgbox(1)) [data](data:text/html,<script>alert(1)</script>) [file](file:///etc/passwd)"
	out := RenderSummaryMarkdown(&input)
	if out == nil {
		t.Fatalf("expected rendered markdown")
	}
	html := *out

	for _, want := range []string{"<h1>Weekly Summary</h1>", "<strong>Yield</strong>", `href="https://farmwell.test"`, "safe text."} {
		if !strings.Contains(html, want) {
			t.Errorf("rendered HTML missing %q:\n%s", want, html)
		}
	}
	for _, forbidden := range []string{"<script", "onerror=", "raw HTML omitted", "javascript:", "vbscript:", "data:text/html", "file://"} {
		if strings.Contains(strings.ToLower(html), strings.ToLower(forbidden)) {
			t.Errorf("rendered HTML must not contain %q:\n%s", forbidden, html)
		}
	}

	table := "| Metric | Value |\n| --- | --- |\n| Eggs | 42 |"
	tableHTML := RenderSummaryMarkdownString(table)
	if !strings.Contains(tableHTML, "<table>") || !strings.Contains(tableHTML, "<td>42</td>") {
		t.Errorf("expected GFM table rendering:\n%s", tableHTML)
	}
}

func TestFarmAndHealthTemplates(t *testing.T) {
	farms := AllFarmTemplates()
	if len(farms) != 6 {
		t.Fatalf("expected 6 farm templates, got %d", len(farms))
	}

	healthMap := AllHealthScheduleTemplates()
	if len(healthMap) != 5 {
		t.Fatalf("expected 5 health schedule templates, got %d", len(healthMap))
	}

	for _, ft := range farms {
		if !enums.FarmType(ft.FarmType).Valid() {
			t.Errorf("template %q has invalid farmType %q", ft.Key, ft.FarmType)
		}
		if !enums.EnterpriseSubtype(ft.EnterpriseSubtype).Valid() {
			t.Errorf("template %q has invalid enterpriseSubtype %q", ft.Key, ft.EnterpriseSubtype)
		}
		if !enums.ProductionUnitType(ft.DefaultUnitType).Valid() {
			t.Errorf("template %q has invalid defaultUnitType %q", ft.Key, ft.DefaultUnitType)
		}
		if ft.DefaultGrowthStage != nil && !enums.CropGrowthStage(*ft.DefaultGrowthStage).Valid() {
			t.Errorf("template %q has invalid defaultGrowthStage %q", ft.Key, *ft.DefaultGrowthStage)
		}
		if ft.HealthPreset != nil {
			if _, ok := FindHealthScheduleTemplate(*ft.HealthPreset); !ok {
				t.Errorf("template %q references missing healthPreset %q", ft.Key, *ft.HealthPreset)
			}
		}
		for _, item := range ft.StarterInventory {
			if !enums.InventoryCategory(item.Category).Valid() {
				t.Errorf("template %q inventory item %q has invalid category %q", ft.Key, item.Name, item.Category)
			}
		}
	}

	broiler, ok := FindFarmTemplate("poultry_broiler")
	if !ok || broiler.DefaultDurationDays != 49 || len(broiler.StarterTasks) != 5 || len(broiler.StarterInventory) != 3 {
		t.Fatalf("unexpected broiler template: %+v, %v", broiler, ok)
	}
	*broiler.DefaultInitialStock = 999
	broilerFresh, _ := FindFarmTemplate("poultry_broiler")
	if *broilerFresh.DefaultInitialStock != 500 {
		t.Errorf("FindFarmTemplate must return defensive copy")
	}
	if _, ok := FindFarmTemplate("missing"); ok {
		t.Errorf("expected missing farm template to return ok=false")
	}

	options := HealthScheduleTemplateOptions()
	wantKeys := []string{"poultry_broiler", "poultry_layer", "aquaculture_catfish", "crop_arable", "crop_vegetable"}
	wantCounts := []int{5, 3, 3, 2, 2}
	for i, opt := range options {
		if opt.Key != wantKeys[i] || opt.EventCount != wantCounts[i] {
			t.Errorf("option %d = %+v, want key=%q count=%d", i, opt, wantKeys[i], wantCounts[i])
		}
	}
	for key, ht := range healthMap {
		for _, ev := range ht.Events {
			if !enums.HealthEventType(ev.EventType).Valid() {
				t.Errorf("health template %q event %q has invalid eventType %q", key, ev.Title, ev.EventType)
			}
		}
	}
}

func TestNotificationPreferencesQuietHoursAndPresets(t *testing.T) {
	now := time.Date(2026, time.December, 22, 21, 30, 0, 0, time.UTC) // Tuesday 22:30 in Africa/Lagos (UTC+1)
	paused := now.Add(45 * time.Minute)
	prefs := NewNotificationPreferences(NotificationPreferencesInput{
		RawPreferences: map[string]any{
			"channels": map[string]any{
				"finance": map[string]any{"push": false, "whatsapp": true},
			},
			"quiet_hours": map[string]any{
				"enabled": true,
				"start":   "22:00",
				"end":     "07:00",
			},
		},
		FinanceEmailEnabled:    true,
		OperationsEmailEnabled: false,
		Timezone:               "Africa/Lagos",
		PausedUntil:            &paused,
	})

	if !prefs.EmailEnabled(NotificationCategoryFinance) || prefs.EmailEnabled(NotificationCategoryOperations) {
		t.Errorf("email channel mismatch")
	}
	if prefs.PushEnabled(NotificationCategoryFinance) || !prefs.PushEnabled(NotificationCategoryOperations) {
		t.Errorf("push channel mismatch")
	}
	if !prefs.WhatsAppEnabled(NotificationCategoryFinance) || prefs.WhatsAppEnabled(NotificationCategoryOperations) {
		t.Errorf("whatsapp channel mismatch")
	}
	if !prefs.IsPaused(now) || prefs.IsPaused(paused) {
		t.Errorf("IsPaused boundary mismatch")
	}

	next := prefs.NextDeliveryAt(now)
	wantNext := time.Date(2026, time.December, 23, 6, 0, 0, 0, time.UTC) // 07:00 Lagos == 06:00 UTC
	if !next.Equal(wantNext) {
		t.Errorf("NextDeliveryAt = %v, want %v", next, wantNext)
	}

	frontend := prefs.ToFrontend(now)
	if !frontend.Channels.Finance.InApp || frontend.PausedUntil == nil || frontend.Timezone != "Africa/Lagos" {
		t.Errorf("unexpected frontend payload: %+v", frontend)
	}

	fallback := NewNotificationPreferences(NotificationPreferencesInput{
		RawPreferences: map[string]any{
			"quiet_hours": map[string]any{"enabled": true, "start": "99:00", "end": "bad"},
		},
		Timezone: "Not/A_Zone",
	})
	if fallback.Timezone() != "UTC" || fallback.QuietHoursStart() != DefaultQuietStart || fallback.QuietHoursEnd() != DefaultQuietEnd {
		t.Errorf("fallback prefs mismatch: tz=%q start=%q end=%q", fallback.Timezone(), fallback.QuietHoursStart(), fallback.QuietHoursEnd())
	}

	if got := ResolvePausePreset("30m", "UTC", now); !got.Equal(now.Add(30 * time.Minute)) {
		t.Errorf("pause 30m = %v", got)
	}
	if got := ResolvePausePreset("tomorrow", "Asia/Qatar", time.Date(2026, 12, 22, 22, 0, 0, 0, time.UTC)); !got.Equal(time.Date(2026, 12, 24, 6, 0, 0, 0, time.UTC)) {
		// 2026-12-22 22:00 UTC is 2026-12-23 01:00 in Asia/Qatar (+3); tomorrow 09:00 Qatar is 2026-12-24 06:00 UTC.
		t.Errorf("pause tomorrow Qatar = %v", got)
	}
	if got := ResolveSnoozePreset("3h", "UTC", now); !got.Equal(now.Add(3 * time.Hour)) {
		t.Errorf("snooze 3h = %v", got)
	}
	// 2026-12-21 is Monday; next(MONDAY) must advance 7 days to 2026-12-28 09:00 UTC.
	monday := time.Date(2026, time.December, 21, 10, 0, 0, 0, time.UTC)
	if got := ResolveSnoozePreset("next_week", "UTC", monday); !got.Equal(time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC)) {
		t.Errorf("snooze next_week from Monday = %v", got)
	}
}

func TestToastShapeAndTeamPermissionsAndUserTeam(t *testing.T) {
	toast := SuccessToast("Saved").
		Description("Batch updated.").
		Duration(4000).
		Action("Undo", "/undo", "POST", map[string]any{"id": 7}, true).
		Cancel("Dismiss")

	got := toast.ToMap()
	if got["type"] != "success" || got["message"] != "Saved" || got["description"] != "Batch updated." || got["duration"] != 4000 {
		t.Errorf("unexpected toast fields: %#v", got)
	}
	action, ok := got["action"].(map[string]any)
	if !ok || action["method"] != "post" || action["preserveScroll"] != true {
		t.Errorf("unexpected toast action: %#v", got["action"])
	}
	if data, ok := action["data"].(map[string]any); !ok || data["id"] != 7 {
		t.Errorf("unexpected toast action data: %#v", action["data"])
	}
	cancel, ok := got["cancel"].(map[string]any)
	if !ok || cancel["label"] != "Dismiss" {
		t.Errorf("unexpected toast cancel: %#v", got["cancel"])
	}

	minimal := ErrorToast("Oops").ToMap()
	if len(minimal) != 2 || minimal["type"] != "error" || minimal["message"] != "Oops" {
		t.Errorf("minimal toast should omit nil fields: %#v", minimal)
	}

	ownerPerms := TeamPermissionsForRole(enums.TeamRoleOwner)
	if !ownerPerms.CanDeleteTeam || !ownerPerms.CanViewInvestorPortal || !ownerPerms.CanManageApprovalRequests {
		t.Errorf("owner perms mismatch: %+v", ownerPerms)
	}
	adminPerms := TeamPermissionsForRole(enums.TeamRoleAdmin)
	if adminPerms.CanDeleteTeam || adminPerms.CanViewAuditEvents || !adminPerms.CanManageFinance {
		t.Errorf("admin perms mismatch: %+v", adminPerms)
	}
	roleMap := RolePermissionMap()
	if !reflect.DeepEqual(roleMap[enums.TeamRoleMember], []enums.TeamPermission{enums.TeamPermissionViewFarmOperations}) {
		t.Errorf("roleMap member mismatch: %v", roleMap[enums.TeamRoleMember])
	}
	setPerms := TeamPermissionsForSet([]enums.TeamPermission{enums.TeamPermissionViewFinance})
	if !setPerms.CanViewFinance || setPerms.CanManageFinance {
		t.Errorf("setPerms mismatch: %+v", setPerms)
	}

	role := enums.TeamRoleAdmin
	isCurrent := true
	ut := NewUserTeam(42, "Green Acres", "green-acres", false, &role, &isCurrent)
	if ut.Role == nil || *ut.Role != "admin" || ut.RoleLabel == nil || *ut.RoleLabel != "Admin" || ut.IsCurrent == nil || !*ut.IsCurrent {
		t.Errorf("unexpected UserTeam: %+v", ut)
	}
	raw, err := json.Marshal(ut)
	if err != nil || !strings.Contains(string(raw), `"roleLabel":"Admin"`) {
		t.Errorf("UserTeam JSON mismatch: %s, %v", raw, err)
	}
}

func TestPlatformAccessAndImpersonation(t *testing.T) {
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	access := &PlatformAccessContext{
		ID:        "acc-1",
		UserID:    10,
		TeamID:    99,
		TeamName:  "Pilot Farm",
		TeamSlug:  "pilot-farm",
		Reason:    "Support check",
		ExpiresAt: now.Add(30 * time.Minute).Unix(),
	}

	if err := CanEnterPlatformAccess(access, enums.PlatformRoleSuperAdmin, 10, 99, http.MethodGet, "dashboard", now); err != nil {
		t.Errorf("expected valid read access, got %v", err)
	}
	if err := CanEnterPlatformAccess(access, enums.PlatformRoleSuperAdmin, 10, 99, http.MethodPost, "dashboard", now); !errors.Is(err, ErrPlatformAccessReadOnly) {
		t.Errorf("expected read-only error for POST, got %v", err)
	}
	if err := CanEnterPlatformAccess(access, enums.PlatformRoleSuperAdmin, 10, 99, http.MethodGet, "farms.destroy", now); !errors.Is(err, ErrPlatformAccessReadOnly) {
		t.Errorf("expected read-only error for non-allowlisted route, got %v", err)
	}
	if err := CanEnterPlatformAccess(access, enums.PlatformRoleSuperAdmin, 10, 100, http.MethodGet, "dashboard", now); !errors.Is(err, ErrPlatformAccessWrongTeam) {
		t.Errorf("expected wrong team error, got %v", err)
	}
	if err := CanEnterPlatformAccess(access, enums.PlatformRoleSuperAdmin, 10, 99, http.MethodGet, "dashboard", now.Add(time.Hour)); !errors.Is(err, ErrPlatformAccessExpired) {
		t.Errorf("expected expired error, got %v", err)
	}

	ctx := WithPlatformAccessAttributes(context.Background(), 10, 99)
	if !IsPlatformAccessActiveFor(ctx, enums.PlatformRoleSuperAdmin, 10, 99) {
		t.Errorf("expected platform access active for matching actor and team")
	}
	if IsPlatformAccessActiveFor(ctx, "", 10, 99) || IsPlatformAccessActiveFor(ctx, enums.PlatformRoleSuperAdmin, 11, 99) {
		t.Errorf("expected platform access inactive for wrong role/actor")
	}
	if !PlatformAccessAllows(enums.PlatformRoleSuperAdmin, true, enums.TeamPermissionViewFinance) {
		t.Errorf("expected view finance allowed during platform access")
	}
	if PlatformAccessAllows(enums.PlatformRoleSuperAdmin, true, enums.TeamPermissionManageFinance) {
		t.Errorf("expected manage finance denied during platform access")
	}
	if len(PlatformAccessReadRoutes()) != 22 {
		t.Errorf("expected 22 platform access read routes, got %d", len(PlatformAccessReadRoutes()))
	}

	if err := ValidatePlatformImpersonationTarget(1, 1, ""); !errors.Is(err, ErrImpersonationTargetInvalid) {
		t.Errorf("expected self-impersonation rejected")
	}
	if err := ValidatePlatformImpersonationTarget(1, 2, enums.PlatformRoleSuperAdmin); !errors.Is(err, ErrImpersonationTargetInvalid) {
		t.Errorf("expected super-admin target rejected")
	}
	if err := ValidatePlatformImpersonationTarget(1, 2, ""); err != nil {
		t.Errorf("expected regular target allowed, got %v", err)
	}

	email := "farmer@farmwell.test"
	imp := NewPlatformImpersonationContext("imp-1", 1, "Admin", 2, "Farmer", &email, "Debug", now)
	if imp.ExpiresAt != now.Add(60*time.Minute).Unix() {
		t.Errorf("unexpected impersonation expiry: %d", imp.ExpiresAt)
	}
	if !IsPlatformImpersonationActive(&imp, 2) || IsPlatformImpersonationActive(&imp, 1) {
		t.Errorf("IsPlatformImpersonationActive mismatch")
	}
	if !IsPlatformImpersonationValid(&imp, enums.PlatformRoleSuperAdmin, now) || IsPlatformImpersonationValid(&imp, enums.PlatformRoleSuperAdmin, now.Add(time.Hour)) {
		t.Errorf("IsPlatformImpersonationValid mismatch")
	}
	if got := PlatformImpersonationHomeRoute(false, true, false); got != "teams.index" {
		t.Errorf("no team home route = %q", got)
	}
	if got := PlatformImpersonationHomeRoute(true, true, false); got != "investor-portal.index" {
		t.Errorf("investor home route = %q", got)
	}
	if got := PlatformImpersonationHomeRoute(true, true, true); got != "dashboard" {
		t.Errorf("operator+investor home route = %q", got)
	}
}
