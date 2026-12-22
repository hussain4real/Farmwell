package feature_test

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"html"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/actions/teams"
	"app/database/factories"
	"app/enums"
	"app/models"
	"app/support"
	"app/tests"
)

type inertiaEnvelope struct {
	Component string         `json:"component"`
	Props     map[string]any `json:"props"`
	Flash     map[string]any `json:"flash"`
}

func platformInertiaGet(t *testing.T, c *laraveltest.Client, path string) *webtest.Response {
	t.Helper()
	verRes := c.GetJSON("/app-version")
	verRes.AssertOK()
	var payload struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal([]byte(verRes.Body), &payload); err != nil {
		t.Fatalf("decode /app-version: %v", err)
	}
	return c.WithHeader("X-Inertia", "true").
		WithHeader("X-Inertia-Version", payload.Version).
		Get(path)
}

func deleteForm(c *laraveltest.Client, path string, values url.Values) *webtest.Response {
	form := url.Values{}
	for k, v := range values {
		form[k] = v
	}
	form.Set("_method", http.MethodDelete)
	return c.Post(path, form)
}

func decodeInertiaPage(t *testing.T, res *webtest.Response) inertiaEnvelope {
	t.Helper()

	body := res.Body
	var env inertiaEnvelope
	if strings.HasPrefix(strings.TrimSpace(body), "{") {
		if err := json.Unmarshal([]byte(body), &env); err != nil {
			t.Fatalf("decode inertia json: %v\nbody=%s", err, body)
		}
		return env
	}

	const marker = `data-page="`
	idx := strings.Index(body, marker)
	if idx < 0 {
		t.Fatalf("response is neither inertia JSON nor HTML with data-page:\n%s", body)
	}
	rest := body[idx+len(marker):]
	end := strings.Index(rest, `"`)
	if end < 0 {
		t.Fatalf("unterminated data-page attribute")
	}
	decoded := html.UnescapeString(rest[:end])
	if err := json.Unmarshal([]byte(decoded), &env); err != nil {
		t.Fatalf("decode data-page json: %v\npayload=%s", err, decoded)
	}
	return env
}

func assertInertiaComponent(t *testing.T, res *webtest.Response, want string) inertiaEnvelope {
	t.Helper()
	env := decodeInertiaPage(t, res)
	if env.Component != want {
		t.Fatalf("inertia component = %q, want %q", env.Component, want)
	}
	return env
}

func newSuperAdmin(client *laraveltest.Client) models.User {
	role := enums.PlatformRoleSuperAdmin.String()
	return client.Create(factories.User, func(u *models.User) {
		u.PlatformRole = &role
	})
}

func TestAppVersionReturnsUncachedJSON(t *testing.T) {
	client := tests.New(t)

	res := client.GetJSON("/app-version")
	res.AssertOK()

	var payload map[string]any
	if err := json.Unmarshal([]byte(res.Body), &payload); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	if _, ok := payload["version"]; !ok {
		t.Fatalf("expected version key in payload, got %v", payload)
	}
	if cc := res.Header.Get("Cache-Control"); !strings.Contains(cc, "no-store") {
		t.Fatalf("Cache-Control = %q, want no-store", cc)
	}
}

func TestPlatformRoutesRequireAuthVerifiedContactAndSuperAdmin(t *testing.T) {
	client := tests.New(t)

	client.Get("/platform").AssertRedirect("/login")

	unverifiedAdmin := client.Create(factories.User.State(factories.Unverified), func(u *models.User) {
		role := enums.PlatformRoleSuperAdmin.String()
		u.PlatformRole = &role
	})
	client.ActingAs(&unverifiedAdmin).WithoutRedirects().Get("/platform").AssertRedirect("/email/verify")

	team := client.Create(factories.Team)
	farm := client.Create(factories.Farm.For(team))
	admin := newSuperAdmin(client)
	member := client.Create(factories.User)
	client.Create(factories.Membership.For(team).For(member), func(m *models.Membership) {
		m.Role = enums.TeamRoleOwner.String()
	})

	for _, role := range enums.TeamRoleValues() {
		t.Run(role.String(), func(t *testing.T) {
			if _, err := db.Table("team_members").
				Where("team_id", "=", team.ID).
				Where("user_id", "=", member.ID).
				Update(client.Context(), db.Values{"role": role.String()}); err != nil {
				t.Fatal(err)
			}

			c := client.ActingAs(&member)
			c.Get("/platform").AssertForbidden()
			c.Get("/platform/ai-usage").AssertForbidden()
			c.Get("/platform/ai-usage/export").AssertForbidden()
			c.Post("/platform/access", url.Values{"team_id": {strconv.FormatInt(team.ID, 10)}, "reason": {"Check"}}).AssertForbidden()
			c.Delete("/platform/access").AssertForbidden()
			c.Post("/platform/impersonate", url.Values{"user_id": {strconv.FormatInt(admin.ID, 10)}, "reason": {"Check"}}).AssertForbidden()
			c.Delete("/platform/impersonate").AssertForbidden()
			c.Post("/platform/farms", url.Values{}).AssertForbidden()
			c.Patch("/platform/farms/"+strconv.FormatInt(farm.ID, 10), url.Values{}).AssertForbidden()
			c.Patch("/platform/farms/"+strconv.FormatInt(farm.ID, 10)+"/status", url.Values{}).AssertForbidden()
			deleteForm(c, "/platform/farms/"+strconv.FormatInt(farm.ID, 10), url.Values{}).AssertForbidden()
			c.Patch("/platform/users/"+strconv.FormatInt(admin.ID, 10), url.Values{}).AssertForbidden()
			c.Put("/platform/users/"+strconv.FormatInt(admin.ID, 10)+"/membership", url.Values{}).AssertForbidden()
			c.Patch("/platform/workspaces/"+team.Slug+"/plan", url.Values{}).AssertForbidden()
			c.Post("/platform/ai-usage/sync-pricing", url.Values{}).AssertForbidden()
			c.Post("/platform/ai-usage/backfill", url.Values{}).AssertForbidden()
		})
	}

	client.AssertDatabaseCount("audit_events", 0)
}

func TestPlatformIndexSpansWorkspacesWithoutExposingSecrets(t *testing.T) {
	client := tests.New(t)
	admin := newSuperAdmin(client)
	team := client.Create(factories.Team)
	member := client.Create(factories.User, func(u *models.User) {
		u.Name = "Active Farmer"
	})
	client.Create(factories.Membership.For(team).For(member), func(m *models.Membership) {
		m.Role = enums.TeamRoleOperator.String()
	})
	disconnected := client.Create(factories.User, func(u *models.User) {
		u.Name = "Disconnected Farmer"
	})
	unlinked := client.Create(factories.User, func(u *models.User) {
		u.Name = "Unlinked Farmer"
	})
	client.Create(factories.Farm.For(team), func(f *models.Farm) {
		f.Name = "First farm"
	})
	secondFarm := client.Create(factories.Farm, func(f *models.Farm) {
		f.Name = "Second farm"
	})

	lastInbound := time.Now().UTC().Add(-3 * time.Hour).Truncate(time.Second)
	client.Create(factories.WhatsappAssistantSession.For(member).For(team), func(s *models.WhatsappAssistantSession) {
		s.WaID = "2348011112222"
		active := true
		s.IsActive = &active
		s.LastInboundAt = &lastInbound
	})
	oldInbound := time.Now().UTC().Add(-24 * time.Hour).Truncate(time.Second)
	client.Create(factories.WhatsappAssistantSession.For(disconnected).For(team), func(s *models.WhatsappAssistantSession) {
		s.WaID = "2348033334444"
		active := false
		s.IsActive = &active
		s.LastInboundAt = &oldInbound
	})

	res := platformInertiaGet(t, client.ActingAs(&admin), "/platform")
	res.AssertOK()
	env := assertInertiaComponent(t, res, "platform/Index")

	farmsProp := env.Props["farms"].(map[string]any)
	farmsData := farmsProp["data"].([]any)
	if len(farmsData) != 2 {
		t.Fatalf("expected 2 farms, got %d", len(farmsData))
	}

	usersProp := env.Props["users"].(map[string]any)
	usersData := usersProp["data"].([]any)
	byID := map[int64]map[string]any{}
	for _, raw := range usersData {
		u := raw.(map[string]any)
		for _, forbidden := range []string{"password", "phone", "two_factor_secret", "two_factor_recovery_codes", "remember_token", "wa_id"} {
			if _, exists := u[forbidden]; exists {
				t.Fatalf("user payload leaked sensitive field %q", forbidden)
			}
		}
		byID[int64(u["id"].(float64))] = u
	}

	if linked, _ := byID[member.ID]["whatsapp_linked"].(bool); !linked {
		t.Fatalf("expected member whatsapp_linked=true")
	}
	if byID[member.ID]["whatsapp_last_inbound_at"] == nil {
		t.Fatalf("expected member whatsapp_last_inbound_at to be set")
	}
	if linked, _ := byID[disconnected.ID]["whatsapp_linked"].(bool); linked {
		t.Fatalf("expected disconnected whatsapp_linked=false")
	}
	if byID[disconnected.ID]["whatsapp_last_inbound_at"] != nil {
		t.Fatalf("expected disconnected whatsapp_last_inbound_at=nil")
	}
	if linked, _ := byID[unlinked.ID]["whatsapp_linked"].(bool); linked {
		t.Fatalf("expected unlinked whatsapp_linked=false")
	}
	if byID[unlinked.ID]["whatsapp_last_inbound_at"] != nil {
		t.Fatalf("expected unlinked whatsapp_last_inbound_at=nil")
	}

	teamsList, ok := byID[member.ID]["teams"].([]any)
	if !ok || len(teamsList) == 0 {
		t.Fatalf("expected member teams to include workspace with pivot.role")
	}
	foundPivot := false
	for _, rawTeam := range teamsList {
		tm := rawTeam.(map[string]any)
		if int64(tm["id"].(float64)) == team.ID {
			pivot := tm["pivot"].(map[string]any)
			if pivot["role"] == enums.TeamRoleOperator.String() {
				foundPivot = true
			}
		}
	}
	if !foundPivot {
		t.Fatalf("expected member teams pivot.role=operator for team %d", team.ID)
	}

	filtered := platformInertiaGet(t, client.ActingAs(&admin), "/platform?search="+url.QueryEscape("Second farm"))
	filtered.AssertOK()
	fEnv := assertInertiaComponent(t, filtered, "platform/Index")
	fRows := fEnv.Props["farms"].(map[string]any)["data"].([]any)
	if len(fRows) != 1 || int64(fRows[0].(map[string]any)["id"].(float64)) != secondFarm.ID {
		t.Fatalf("expected filtered farms to contain only second farm %d, got %v", secondFarm.ID, fRows)
	}
	if uRows := fEnv.Props["users"].(map[string]any)["data"].([]any); len(uRows) != 0 {
		t.Fatalf("expected 0 users for farm name search, got %d", len(uRows))
	}

	emailSearch := platformInertiaGet(t, client.ActingAs(&admin), "/platform?search="+url.QueryEscape(*member.Email))
	emailSearch.AssertOK()
	eEnv := assertInertiaComponent(t, emailSearch, "platform/Index")
	eRows := eEnv.Props["users"].(map[string]any)["data"].([]any)
	if len(eRows) != 1 || int64(eRows[0].(map[string]any)["id"].(float64)) != member.ID {
		t.Fatalf("expected email search to match member %d, got %v", member.ID, eRows)
	}

	invalidSearch := platformInertiaGet(t, client.ActingAs(&admin), "/platform?search="+strings.Repeat("a", 101))
	invalidSearch.AssertOK()
	invEnv := assertInertiaComponent(t, invalidSearch, "platform/Index")
	if invEnv.Props["search"] != "" {
		t.Fatalf("expected invalid overlong search query param to be dropped to \"\", got %v", invEnv.Props["search"])
	}
}

func TestPlatformFarmCRUDStatusAndConfirmationDelete(t *testing.T) {
	client := tests.New(t)
	admin := newSuperAdmin(client)
	team := client.Create(factories.Team)
	otherTeam := client.Create(factories.Team)
	existingFarm := client.Create(factories.Farm.For(team), func(f *models.Farm) {
		f.Name = "First farm"
	})

	c := client.ActingAs(&admin)
	c.From("/platform").Post("/platform/farms", url.Values{
		"team_id":   {strconv.FormatInt(team.ID, 10)},
		"name":      {"New farm"},
		"farm_type": {"aquaculture"},
		"location":  {"Abuja"},
		"reason":    {"Onboard the fish farm"},
	}).AssertRedirect("/platform")

	created, err := model.Query[models.Farm]().WhereEq("name", "New farm").First(client.Context())
	if err != nil {
		t.Fatalf("expected created farm: %v", err)
	}
	if created.TeamID != team.ID || created.Status != "active" {
		t.Fatalf("unexpected created farm state: %+v", created)
	}

	farmPath := "/platform/farms/" + strconv.FormatInt(created.ID, 10)
	c.From("/platform").Patch(farmPath, url.Values{
		"name":      {"Updated farm"},
		"farm_type": {"aquaculture"},
		"location":  {"Abuja"},
		"status":    {"inactive"},
		"reason":    {"Rename and pause"},
	}).AssertRedirect("/platform")

	client.Refresh(&created)
	if created.Name != "Updated farm" || created.Status != "inactive" {
		t.Fatalf("expected updated farm name/status, got %+v", created)
	}

	// Reject prohibited team_id and duplicate name within same team.
	c.From("/platform").Patch(farmPath, url.Values{
		"team_id":   {strconv.FormatInt(otherTeam.ID, 10)},
		"name":      {"Updated farm"},
		"farm_type": {"aquaculture"},
		"reason":    {"Move farm"},
	}).AssertRedirectBackWithErrors("team_id")

	c.From("/platform").Patch(farmPath, url.Values{
		"name":      {existingFarm.Name},
		"farm_type": {"aquaculture"},
		"reason":    {"Duplicate name"},
	}).AssertRedirectBackWithErrors("name")

	c.From("/platform").Post("/platform/farms", url.Values{
		"team_id":   {"999999"},
		"name":      {"Bad team farm"},
		"farm_type": {"crop"},
		"reason":    {"Missing team"},
	}).AssertRedirectBackWithErrors("team_id")

	c.From("/platform").Post("/platform/farms", url.Values{
		"team_id":   {strconv.FormatInt(team.ID, 10)},
		"name":      {"No reason farm"},
		"farm_type": {"crop"},
		"reason":    {""},
	}).AssertRedirectBackWithErrors("reason")

	// Status transitions.
	for _, status := range []string{"inactive", "archived", "active"} {
		c.From("/platform").Patch(farmPath+"/status", url.Values{
			"status": {status},
			"reason": {"Status transition to " + status},
		}).AssertRedirect("/platform")
		client.Refresh(&created)
		if created.Status != status {
			t.Fatalf("expected status %q, got %q", status, created.Status)
		}
	}
	c.From("/platform").Patch(farmPath+"/status", url.Values{
		"status": {"invalid-status"},
		"reason": {"Invalid status check"},
	}).AssertRedirectBackWithErrors("status")

	// Exact-name confirmation delete removes report artifacts.
	client.Create(factories.ReportArtifact.For(team).For(&admin, "generated_by"), func(a *models.ReportArtifact) {
		a.FarmID = created.ID
	})
	deleteForm(c.From("/platform"), farmPath, url.Values{
		"confirm_name": {"Wrong Farm"},
		"reason":       {"Mismatch test"},
	}).AssertRedirectBackWithErrors("confirm_name")
	client.AssertModelExists(&created)

	deleteForm(c.From("/platform"), farmPath, url.Values{
		"confirm_name": {created.Name},
		"reason":       {"Duplicate farm cleanup"},
	}).AssertRedirect("/platform")
	client.AssertModelMissing(&created)
	client.AssertDatabaseCount("report_artifacts", 0)
	client.AssertDatabaseHas("audit_events", db.Values{
		"action":   "platform.farm_deleted",
		"actor_id": admin.ID,
		"team_id":  team.ID,
	})

	// Soft-deleted team's farm returns 404 on mutations.
	trashedTime := time.Now().UTC()
	if err := model.Update(client.Context(), &team, db.Values{"deleted_at": trashedTime}); err != nil {
		t.Fatal(err)
	}
	existingPath := "/platform/farms/" + strconv.FormatInt(existingFarm.ID, 10)
	c.Patch(existingPath, url.Values{
		"name":      {"Blocked"},
		"farm_type": {existingFarm.FarmType},
		"reason":    {"Deleted team"},
	}).AssertNotFound()
	c.Patch(existingPath+"/status", url.Values{
		"status": {"inactive"},
		"reason": {"Deleted team"},
	}).AssertNotFound()
	deleteForm(c, existingPath, url.Values{
		"confirm_name": {existingFarm.Name},
		"reason":       {"Deleted team"},
	}).AssertNotFound()
}

func TestPlatformUserUpdateProhibitsPrivilegesAndCredentials(t *testing.T) {
	client := tests.New(t)
	admin := newSuperAdmin(client)
	member := client.Create(factories.User)
	origEmail := *member.Email

	c := client.ActingAs(&admin)
	userPath := "/platform/users/" + strconv.FormatInt(member.ID, 10)

	c.From("/platform").Patch(userPath, url.Values{
		"name":   {"Corrected name"},
		"reason": {"Correct spelling"},
	}).AssertRedirect("/platform")

	client.Refresh(&member)
	if member.Name != "Corrected name" {
		t.Fatalf("expected updated name, got %q", member.Name)
	}
	client.AssertDatabaseHas("audit_events", db.Values{
		"action":     "platform.user_updated",
		"subject_id": member.ID,
		"actor_id":   admin.ID,
	})

	c.From("/platform").Patch(userPath, url.Values{
		"name":          {"Escalated"},
		"reason":        {"Escalate"},
		"platform_role": {"super_admin"},
		"email":         {"other@example.test"},
		"phone":         {"+2348000000000"},
		"password":      {"wrong"},
	}).AssertRedirectBackWithErrors("platform_role", "email", "phone", "password")

	client.Refresh(&member)
	if member.PlatformRole != nil || *member.Email != origEmail || member.Name != "Corrected name" {
		t.Fatalf("prohibited fields mutated user: %+v", member)
	}
}

func TestPlatformMembershipUpdateRespectsOwnersAndIsolation(t *testing.T) {
	client := tests.New(t)
	admin := newSuperAdmin(client)
	team := client.Create(factories.Team)
	other := client.Create(factories.Team)
	member := client.Create(factories.User)
	client.Create(factories.Membership.For(team).For(member), func(m *models.Membership) {
		m.Role = enums.TeamRoleOperator.String()
	})
	client.Create(factories.Membership.For(other).For(member), func(m *models.Membership) {
		m.Role = enums.TeamRoleInvestor.String()
	})
	if err := model.Update(client.Context(), &member, db.Values{"current_team_id": team.ID}); err != nil {
		t.Fatal(err)
	}

	c := client.ActingAs(&admin)
	path := "/platform/users/" + strconv.FormatInt(member.ID, 10) + "/membership"

	c.From("/platform").Put(path, url.Values{
		"team_id": {strconv.FormatInt(team.ID, 10)},
		"role":    {"admin"},
		"reason":  {"Assign farm finance lead"},
	}).AssertRedirect("/platform")

	teamMembership, err := model.Query[models.Membership]().WhereEq("team_id", team.ID).WhereEq("user_id", member.ID).First(client.Context())
	if err != nil || teamMembership.Role != "admin" {
		t.Fatalf("expected admin role in team, got %+v err=%v", teamMembership, err)
	}
	otherMembership, err := model.Query[models.Membership]().WhereEq("team_id", other.ID).WhereEq("user_id", member.ID).First(client.Context())
	if err != nil || otherMembership.Role != "investor" {
		t.Fatalf("expected investor role untouched in other team, got %+v err=%v", otherMembership, err)
	}

	// Remove membership and verify current_team_id switches away.
	c.From("/platform").Put(path, url.Values{
		"team_id": {strconv.FormatInt(team.ID, 10)},
		"role":    {"remove"},
		"reason":  {"Offboard member"},
	}).AssertRedirect("/platform")
	client.AssertDatabaseMissing("team_members", db.Values{"team_id": team.ID, "user_id": member.ID})
	client.Refresh(&member)
	if member.CurrentTeamID != nil && *member.CurrentTeamID == team.ID {
		t.Fatalf("expected current_team_id to leave removed team %d", team.ID)
	}

	// Removing again returns 404.
	c.Put(path, url.Values{
		"team_id": {strconv.FormatInt(team.ID, 10)},
		"role":    {"remove"},
		"reason":  {"Already removed"},
	}).AssertNotFound()

	// Reject owner and super_admin roles.
	c.From("/platform").Put(path, url.Values{
		"team_id": {strconv.FormatInt(team.ID, 10)},
		"role":    {"super_admin"},
		"reason":  {"Invalid role"},
	}).AssertRedirectBackWithErrors("role")
	c.From("/platform").Put(path, url.Values{
		"team_id": {strconv.FormatInt(team.ID, 10)},
		"role":    {"owner"},
		"reason":  {"Invalid role"},
	}).AssertRedirectBackWithErrors("role")

	// Existing workspace owner cannot be demoted or removed.
	owner := client.Create(factories.User)
	client.Create(factories.Membership.For(team).For(owner), func(m *models.Membership) {
		m.Role = enums.TeamRoleOwner.String()
	})
	ownerPath := "/platform/users/" + strconv.FormatInt(owner.ID, 10) + "/membership"
	for _, r := range []string{"remove", "operator"} {
		c.Put(ownerPath, url.Values{
			"team_id": {strconv.FormatInt(team.ID, 10)},
			"role":    {r},
			"reason":  {"Attempt owner change"},
		}).AssertForbidden()
	}
}

func TestPlatformWorkspacePlanUpdate(t *testing.T) {
	client := tests.New(t)
	admin := newSuperAdmin(client)
	team := client.Create(factories.Team)

	c := client.ActingAs(&admin)
	planPath := "/platform/workspaces/" + team.Slug + "/plan"

	c.From("/platform").Patch(planPath, url.Values{
		"plan":   {"pro"},
		"reason": {"Upgrade pilot farm"},
	}).AssertRedirect("/platform")

	plan, err := teams.ResolveWorkspacePlan(client.Context(), &team)
	if err != nil || plan != enums.WorkspacePlanPro {
		t.Fatalf("expected workspace plan pro, got %q err=%v", plan, err)
	}
	client.AssertDatabaseHas("audit_events", db.Values{
		"action":   "platform.workspace_plan_updated",
		"team_id":  team.ID,
		"actor_id": admin.ID,
	})

	c.From("/platform").Patch(planPath, url.Values{
		"plan":   {"enterprise"},
		"reason": {"Invalid plan"},
	}).AssertRedirectBackWithErrors("plan")

	if err := model.Update(client.Context(), &team, db.Values{"deleted_at": time.Now().UTC()}); err != nil {
		t.Fatal(err)
	}
	c.Patch(planPath, url.Values{
		"plan":   {"starter"},
		"reason": {"Deleted workspace"},
	}).AssertNotFound()
}

func TestPlatformAccessElevationStartSwitchAndExit(t *testing.T) {
	client := tests.New(t)
	admin := newSuperAdmin(client)
	teamA := client.Create(factories.Team)
	teamB := client.Create(factories.Team)

	c := client.ActingAs(&admin)
	c.From("/platform").Post("/platform/access", url.Values{
		"team_id": {strconv.FormatInt(teamA.ID, 10)},
	}).AssertRedirectBackWithErrors("reason")
	c.From("/platform").Post("/platform/access", url.Values{
		"team_id": {"999999"},
		"reason":  {"Missing team"},
	}).AssertRedirectBackWithErrors("team_id")
	client.AssertDatabaseCount("audit_events", 0)

	c.Post("/platform/access", url.Values{
		"team_id": {strconv.FormatInt(teamA.ID, 10)},
		"reason":  {"Investigate pilot records"},
	}).AssertRedirect("/" + teamA.Slug + "/dashboard")

	entered, err := model.Query[models.AuditEvent]().WhereEq("action", "platform.workspace_entered").First(client.Context())
	if err != nil {
		t.Fatalf("expected workspace_entered audit event: %v", err)
	}
	firstAccessID, _ := entered.Metadata.V["access_id"].(string)
	if firstAccessID == "" {
		t.Fatalf("expected access_id metadata, got %v", entered.Metadata)
	}

	c.Post("/platform/access", url.Values{
		"team_id": {strconv.FormatInt(teamB.ID, 10)},
		"reason":  {"Switch investigation"},
	}).AssertRedirect("/" + teamB.Slug + "/dashboard")

	switched, err := model.Query[models.AuditEvent]().WhereEq("action", "platform.workspace_entered").OrderByDesc("id").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if switched.Metadata.V["replaces_access_id"] != firstAccessID {
		t.Fatalf("expected replaces_access_id=%q, got %v", firstAccessID, switched.Metadata.V["replaces_access_id"])
	}

	c.Delete("/platform/access").AssertRedirect("/platform")
	client.AssertDatabaseHas("audit_events", db.Values{
		"action":   "platform.workspace_exited",
		"actor_id": admin.ID,
		"team_id":  teamB.ID,
	})

	// Exiting without an active session still redirects cleanly.
	c.Delete("/platform/access").AssertRedirect("/platform")
}

func TestPlatformImpersonationStartStopAndRevocation(t *testing.T) {
	client := tests.New(t)
	admin := newSuperAdmin(client)
	otherAdmin := newSuperAdmin(client)
	team := client.Create(factories.Team)
	operator := client.Create(factories.User)
	client.Create(factories.Membership.For(team).For(operator), func(m *models.Membership) {
		m.Role = enums.TeamRoleOperator.String()
	})
	if err := model.Update(client.Context(), &operator, db.Values{"current_team_id": team.ID}); err != nil {
		t.Fatal(err)
	}

	investor := client.Create(factories.User)
	client.Create(factories.Membership.For(team).For(investor), func(m *models.Membership) {
		m.Role = enums.TeamRoleInvestor.String()
	})
	if err := model.Update(client.Context(), &investor, db.Values{"current_team_id": team.ID}); err != nil {
		t.Fatal(err)
	}

	c := client.ActingAs(&admin)

	// Cannot impersonate self or another Super Admin.
	c.Post("/platform/impersonate", url.Values{
		"user_id": {strconv.FormatInt(admin.ID, 10)},
		"reason":  {"Self check"},
	}).AssertForbidden()
	c.Post("/platform/impersonate", url.Values{
		"user_id": {strconv.FormatInt(otherAdmin.ID, 10)},
		"reason":  {"Peer check"},
	}).AssertForbidden()
	c.From("/platform").Post("/platform/impersonate", url.Values{
		"user_id": {"999999"},
		"reason":  {"Missing user"},
	}).AssertRedirectBackWithErrors("user_id")

	// Start read-only access first, verify impersonation clears it.
	c.WithoutRedirects().Post("/platform/access", url.Values{
		"team_id": {strconv.FormatInt(team.ID, 10)},
		"reason":  {"Initial inspection"},
	}).AssertRedirect("/" + team.Slug + "/dashboard")

	c.WithoutRedirects().Post("/platform/impersonate", url.Values{
		"user_id": {strconv.FormatInt(operator.ID, 10)},
		"reason":  {"Verify onboarding flow"},
	}).AssertRedirect("/" + team.Slug + "/dashboard")

	// While impersonating operator (via session cookie on base client), /platform is forbidden and nested impersonation is denied.
	client.Get("/platform").AssertForbidden()
	client.Post("/platform/impersonate", url.Values{
		"user_id": {strconv.FormatInt(investor.ID, 10)},
		"reason":  {"Nested impersonation"},
	}).AssertForbidden()

	// Stopping impersonation restores the Super Admin into the session cookie.
	client.WithoutRedirects().Delete("/platform/impersonate").AssertRedirect("/platform")
	platformInertiaGet(t, client, "/platform").AssertOK()

	client.AssertDatabaseHas("audit_events", db.Values{
		"action":     "platform.impersonation_started",
		"actor_id":   admin.ID,
		"subject_id": operator.ID,
		"team_id":    team.ID,
	})
	ended, err := model.Query[models.AuditEvent]().WhereEq("action", "platform.impersonation_ended").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if ended.Metadata.V["end_reason"] != "manual" {
		t.Fatalf("expected end_reason=manual, got %v", ended.Metadata.V["end_reason"])
	}

	// Investor-only target redirects to investor portal.
	client.WithoutRedirects().Post("/platform/impersonate", url.Values{
		"user_id": {strconv.FormatInt(investor.ID, 10)},
		"reason":  {"Verify investor portal"},
	}).AssertRedirect("/" + team.Slug + "/investor-portal")
	client.WithoutRedirects().Delete("/platform/impersonate").AssertRedirect("/platform")

	// Teamless target redirects to /settings/teams.
	teamless := client.Create(factories.User)
	if _, err := db.Table("team_members").Where("user_id", "=", teamless.ID).Delete(client.Context()); err != nil {
		t.Fatal(err)
	}
	if err := model.Update(client.Context(), &teamless, db.Values{"current_team_id": nil}); err != nil {
		t.Fatal(err)
	}
	client.WithoutRedirects().Post("/platform/impersonate", url.Values{
		"user_id": {strconv.FormatInt(teamless.ID, 10)},
		"reason":  {"Verify team onboarding"},
	}).AssertRedirect("/settings/teams")
	client.WithoutRedirects().Delete("/platform/impersonate").AssertRedirect("/platform")

	// Expired impersonation restores the Super Admin and records end_reason=expired.
	client.WithoutRedirects().Post("/platform/impersonate", url.Values{
		"user_id": {strconv.FormatInt(operator.ID, 10)},
		"reason":  {"Support window"},
	}).AssertRedirect("/" + team.Slug + "/dashboard")
	client.Travel((support.PlatformImpersonationDurationMinutes + 1) * time.Minute)
	client.WithoutRedirects().Get("/platform").AssertRedirect("/platform")
	platformInertiaGet(t, client, "/platform").AssertOK()
	expiredEnded, err := model.Query[models.AuditEvent]().WhereEq("action", "platform.impersonation_ended").OrderByDesc("id").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if expiredEnded.Metadata.V["end_reason"] != "expired" {
		t.Fatalf("expected end_reason=expired, got %v", expiredEnded.Metadata.V["end_reason"])
	}
	client.TravelBack()

	// Revoking the impersonator logs out the impersonated session on next request.
	client.WithoutRedirects().Post("/platform/impersonate", url.Values{
		"user_id": {strconv.FormatInt(operator.ID, 10)},
		"reason":  {"Revocation check"},
	}).AssertRedirect("/" + team.Slug + "/dashboard")
	if err := model.Update(client.Context(), &admin, db.Values{"platform_role": nil}); err != nil {
		t.Fatal(err)
	}
	client.WithoutRedirects().Get("/platform").AssertRedirect("/login")

	// Mismatched impersonation session context is ignored by StopImpersonation.
	stale := support.NewPlatformImpersonationContext("stale-id", otherAdmin.ID, otherAdmin.Name, otherAdmin.ID, otherAdmin.Name, otherAdmin.Email, "Stale", time.Now().UTC())
	client.ActingAs(&operator).WithSession(map[string]any{
		support.PlatformImpersonationSessionKey: stale,
	}).Delete("/platform/impersonate").AssertForbidden()
}

func TestPlatformAiUsageDashboardCSVExportSyncPricingAndBackfill(t *testing.T) {
	client := tests.New(t)
	admin := newSuperAdmin(client)
	team := client.Create(factories.Team, func(tm *models.Team) {
		tm.Name = "=EVIL() Farm"
	})
	user := client.Create(factories.User, func(u *models.User) {
		u.Name = "@Alice"
	})

	now := time.Now().UTC()
	client.Create(factories.AiUsageEvent.For(team).For(user, "user"), func(e *models.AiUsageEvent) {
		e.Provider = "openai"
		e.ModelName = "gpt-test-1"
		e.Feature = enums.AiUsageFeatureAssistant.String()
		e.Status = "completed"
		e.PricingStatus = "unpriced"
		e.InputTokens = 1_000_000
		e.OutputTokens = 500_000
		e.TotalTokens = 1_500_000
		e.CostMicrodollars = 0
		e.InputCostMicrodollars = 0
		e.OutputCostMicrodollars = 0
		e.OccurredAt = now
	})
	client.Create(factories.AiUsageEvent.For(team).For(user, "user"), func(e *models.AiUsageEvent) {
		e.Provider = "gemini"
		e.ModelName = "gemini-test-fast"
		e.Feature = enums.AiUsageFeatureWhatsappAssistant.String()
		e.Status = "failed"
		e.PricingStatus = "priced"
		e.CostMicrodollars = 2500
		meta := db.NewJSON(map[string]any{
			"routing_tier":   "fast",
			"read_only":      true,
			"routed_domains": []any{"finance"},
		})
		e.Metadata = &meta
		e.OccurredAt = now.Add(-2 * time.Hour)
	})

	c := client.ActingAs(&admin)
	res := platformInertiaGet(t, c, "/platform/ai-usage?range=30d")
	res.AssertOK()
	env := assertInertiaComponent(t, res, "platform/AiUsage")
	summary := env.Props["summary"].(map[string]any)
	if int(summary["totalCalls"].(float64)) != 2 {
		t.Fatalf("expected totalCalls=2, got %v", summary["totalCalls"])
	}
	if int(summary["unpricedCalls"].(float64)) != 1 {
		t.Fatalf("expected unpricedCalls=1, got %v", summary["unpricedCalls"])
	}
	routing := env.Props["modelRouting"].(map[string]any)
	if int(routing["fastCalls"].(float64)) != 1 || int(routing["readOnlyScopedCalls"].(float64)) != 1 {
		t.Fatalf("unexpected modelRouting: %v", routing)
	}

	// CSV export escapes formulas.
	csvRes := c.Get("/platform/ai-usage/export?range=30d")
	csvRes.AssertOK()
	if ct := csvRes.Header.Get("Content-Type"); !strings.Contains(ct, "text/csv") {
		t.Fatalf("Content-Type = %q, want text/csv", ct)
	}
	records, err := csv.NewReader(bytes.NewBufferString(csvRes.Body)).ReadAll()
	if err != nil {
		t.Fatalf("parse csv: %v\nbody=%s", err, csvRes.Body)
	}
	if len(records) != 3 {
		t.Fatalf("expected header + 2 rows, got %d", len(records))
	}
	if records[0][0] != "Timestamp (UTC)" || len(records[0]) != 17 {
		t.Fatalf("unexpected CSV headers: %v", records[0])
	}
	if records[1][2] != "'=EVIL() Farm" {
		t.Fatalf("expected formula-safe workspace cell, got %q", records[1][2])
	}
	if records[1][3] != "'@Alice" {
		t.Fatalf("expected formula-safe user cell, got %q", records[1][3])
	}

	// Mock models.dev for sync-pricing.
	httpFake := httpclienttest.New(client)
	httpFake.Respond("https://models.dev/api.json", httpclienttest.JSON(map[string]any{
		"openai": map[string]any{
			"models": map[string]any{
				"gpt-test-1": map[string]any{
					"id":   "gpt-test-1",
					"name": "GPT Test 1",
					"cost": map[string]any{
						"input":  3.0,
						"output": 12.0,
					},
				},
			},
		},
	}))

	c.From("/platform/ai-usage").Post("/platform/ai-usage/sync-pricing", url.Values{}).AssertRedirect("/platform/ai-usage")
	client.AssertDatabaseHas("ai_model_prices", db.Values{
		"provider": "openai",
		"model_id": "gpt-test-1",
	})
	client.AssertDatabaseHas("audit_events", db.Values{
		"action":   "platform.ai_pricing_synced",
		"actor_id": admin.ID,
	})
	repriced, err := model.Query[models.AiUsageEvent]().WhereEq("model", "gpt-test-1").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if repriced.PricingStatus != "priced" || repriced.CostMicrodollars != 9_000_000 {
		t.Fatalf("expected repriced cost=9000000 priced, got status=%s cost=%d", repriced.PricingStatus, repriced.CostMicrodollars)
	}

	// Backfill historical assistant conversation messages (idempotent).
	convID := "conv-backfill-1"
	if err := db.Table("agent_conversation_messages").Insert(client.Context(), db.Values{
		"id":              "msg-1",
		"conversation_id": convID,
		"user_id":         strconv.FormatInt(user.ID, 10),
		"agent":           "FarmwellAssistant",
		"role":            "assistant",
		"status":          "completed",
		"content":         "Historical answer",
		"parts":           "[]",
		"usage":           `{"input_tokens":1000,"output_tokens":500}`,
		"meta":            `{"provider":"openai","model":"gpt-test-1"}`,
		"created_at":      now,
		"updated_at":      now,
	}); err != nil {
		t.Fatal(err)
	}

	c.From("/platform/ai-usage").Post("/platform/ai-usage/backfill", url.Values{}).AssertRedirect("/platform/ai-usage")
	client.AssertDatabaseHas("ai_usage_events", db.Values{
		"invocation_id": "backfill:msg:msg-1",
		"model":         "gpt-test-1",
	})
	client.AssertDatabaseHas("audit_events", db.Values{
		"action":   "platform.ai_usage_backfilled",
		"actor_id": admin.ID,
	})

	// Second backfill skips the already-imported row.
	c.From("/platform/ai-usage").Post("/platform/ai-usage/backfill", url.Values{}).AssertRedirect("/platform/ai-usage")
	client.AssertDatabaseCount("ai_usage_events", 3)
}

func TestPlatformAiUsageSyncPricingHandlesUpstreamFailure(t *testing.T) {
	client := tests.New(t)
	admin := newSuperAdmin(client)
	httpFake := httpclienttest.New(client)
	httpFake.Respond("https://models.dev/api.json", httpclienttest.Status(http.StatusInternalServerError))

	res := client.ActingAs(&admin).From("/platform/ai-usage").Post("/platform/ai-usage/sync-pricing", url.Values{})
	res.AssertRedirect("/platform/ai-usage")
	client.AssertDatabaseCount("audit_events", 0)
}
