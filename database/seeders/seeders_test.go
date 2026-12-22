package seeders_test

import (
	"strconv"
	"testing"

	permission "github.com/spatie/laravel-permission-go"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"

	"app/database/factories"
	"app/database/seeders"
	"app/models"
	"app/tests"
)

func TestFarmwellBaselineSeederIsIdempotent(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	user := client.Create(factories.User)
	team := client.Create(factories.Team)
	operator := client.Create(factories.User)
	client.Create(factories.Membership.For(team, "team").For(user, "user").State(factories.AsRole("owner")))
	client.Create(factories.Membership.For(team, "team").For(operator, "user").State(factories.AsRole("operator")))

	if err := seeders.FarmwellBaselineSeeder(ctx); err != nil {
		t.Fatalf("first baseline seed failed: %v", err)
	}
	if err := seeders.FarmwellBaselineSeeder(ctx); err != nil {
		t.Fatalf("second baseline seed failed: %v", err)
	}

	permCount, err := model.Query[permission.Permission]().Count(ctx)
	if err != nil {
		t.Fatalf("count permissions: %v", err)
	}
	if permCount != 19 {
		t.Fatalf("expected 19 permissions, got %d", permCount)
	}

	roleCount, err := model.Query[permission.Role]().Count(ctx)
	if err != nil {
		t.Fatalf("count roles: %v", err)
	}
	if roleCount != 5 {
		t.Fatalf("expected 5 roles, got %d", roleCount)
	}

	registrar := permission.From(ctx)
	operatorPerms, err := registrar.RolePermissions(ctx, permission.Name("operator"), "web")
	if err != nil {
		t.Fatalf("operator role permissions: %v", err)
	}
	if len(operatorPerms) != 1 || operatorPerms[0].Name != "field-work:manage" {
		t.Fatalf("unexpected operator permissions: %+v", operatorPerms)
	}

	teamCtx := permission.WithTeam(ctx, strconv.FormatInt(team.ID, 10))
	hasOwnerRole, err := permission.HasRole(teamCtx, &user, permission.Name("owner"))
	if err != nil || !hasOwnerRole {
		t.Fatalf("expected user to have owner role on team: ok=%v err=%v", hasOwnerRole, err)
	}
	hasFieldWork, err := permission.HasPermissionTo(teamCtx, &operator, permission.Name("field-work:manage"))
	if err != nil || !hasFieldWork {
		t.Fatalf("expected operator to have field-work:manage permission: ok=%v err=%v", hasFieldWork, err)
	}

	categoriesCount, err := db.Table("expense_categories").Where("team_id", "=", team.ID).Count(ctx)
	if err != nil {
		t.Fatalf("count expense_categories: %v", err)
	}
	if categoriesCount != 13 {
		t.Fatalf("expected 13 expense categories, got %d", categoriesCount)
	}
	for _, slug := range []string{"seeds-stock", "harvest-output-handling"} {
		exists, err := db.Table("expense_categories").Where("team_id", "=", team.ID).Where("slug", "=", slug).Exists(ctx)
		if err != nil || !exists {
			t.Fatalf("expected expense category slug %q to exist: ok=%v err=%v", slug, exists, err)
		}
	}

	rulesCount, err := db.Table("approval_rules").Where("team_id", "=", team.ID).Count(ctx)
	if err != nil || rulesCount != 1 {
		t.Fatalf("expected 1 default approval rule, got %d (err=%v)", rulesCount, err)
	}

	settingsCount, err := model.Query[models.TeamSetting]().WhereEq("team_id", team.ID).Count(ctx)
	if err != nil || settingsCount != 2 {
		t.Fatalf("expected 2 baseline team settings, got %d (err=%v)", settingsCount, err)
	}
}

func TestFarmwellTestingUsersSeederIsIdempotent(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	if err := seeders.FarmwellTestingUsersSeeder(ctx); err != nil {
		t.Fatalf("first testing users seed failed: %v", err)
	}
	if err := seeders.FarmwellTestingUsersSeeder(ctx); err != nil {
		t.Fatalf("second testing users seed failed: %v", err)
	}

	team, err := model.Query[models.Team]().WhereEq("slug", seeders.TestingTeamSlug).First(ctx)
	if err != nil {
		t.Fatalf("find testing team: %v", err)
	}

	teamCtx := permission.WithTeam(ctx, strconv.FormatInt(team.ID, 10))
	for _, identity := range seeders.TestingUsers {
		user, err := model.Query[models.User]().WhereEq("email", identity.Email).First(ctx)
		if err != nil {
			t.Fatalf("find user %s: %v", identity.Email, err)
		}
		if !hash.Check(seeders.TestingUsersPassword, user.Password) {
			t.Fatalf("expected password %q to match for %s", seeders.TestingUsersPassword, identity.Email)
		}
		ok, err := permission.HasRole(teamCtx, &user, permission.Name(identity.Role))
		if err != nil || !ok {
			t.Fatalf("expected %s to have role %s: ok=%v err=%v", identity.Email, identity.Role, ok, err)
		}
	}
}

func TestCoreFactoriesAndHooks(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	user := client.Create(factories.User)
	if user.CurrentTeamID == nil {
		t.Fatal("expected User factory AfterCreating to assign a personal team")
	}

	team1 := client.Create(factories.Team, func(team *models.Team) { team.Name = "Green Valley" })
	team2 := client.Create(factories.Team, func(team *models.Team) { team.Name = "Green Valley" })
	if team1.Slug != "green-valley" || team2.Slug != "green-valley-1" {
		t.Fatalf("unexpected unique team slugs: %q, %q", team1.Slug, team2.Slug)
	}
	if err := model.Update(ctx, &team2, db.Values{"name": "North Ridge"}); err != nil {
		t.Fatalf("update team name: %v", err)
	}
	if team2.Slug != "north-ridge" {
		t.Fatalf("expected updated slug north-ridge, got %q", team2.Slug)
	}

	_ = client.Create(factories.StarterTeam)
	_ = client.Create(factories.ProTeam)
	_ = client.Create(factories.Passkey.For(user, "user"))
	inv := client.Create(factories.TeamInvitation.For(team1, "team").For(user, "inviter"))
	if len(inv.Code) != 64 {
		t.Fatalf("expected 64-char invitation code, got len=%d", len(inv.Code))
	}
	_ = client.Create(factories.TeamSetting.For(team1, "team").For(user, "updated_by_user"))
	_ = client.Create(factories.AuditEvent.For(team1, "team").For(user, "actor"))
	notif := client.Create(factories.WorkspaceNotification.For(team1, "team").For(user, "user"))
	_ = client.Create(factories.NotificationDelivery.For(notif, "workspace_notification"))
	sub := client.Create(factories.PushSubscription.For(user, "user"))
	reloadedSub, err := model.Find[models.PushSubscription](ctx, sub.ID)
	if err != nil || reloadedSub.Endpoint.Value != sub.Endpoint.Value {
		t.Fatalf("expected encrypted push subscription round-trip: err=%v got=%q want=%q", err, reloadedSub.Endpoint.Value, sub.Endpoint.Value)
	}
	_ = client.Create(factories.AiSummary.For(team1, "team").For(user, "requested_by"))
	_ = client.Create(factories.AiUsageEvent.For(team1, "team").For(user, "user"))
	_ = client.Create(factories.AiModelPrice)
	_ = client.Create(factories.ReportArtifact.For(team1, "team").For(user, "generated_by"))
	_ = client.Create(factories.WhatsappIntake.For(team1, "team").For(user, "imported_by"))
	_ = client.Create(factories.WhatsappInboundEvent)
	session := client.Create(factories.WhatsappAssistantSession.For(user, "user").For(team1, "team"), func(s *models.WhatsappAssistantSession) {
		convID := "conv-team-1"
		s.ConversationID = &convID
		ws := db.NewJSON(map[string]string{strconv.FormatInt(team2.ID, 10): "conv-team-2"})
		s.WorkspaceConversations = &ws
	})
	if got := session.ConversationIDForTeam(team1.ID); got != "conv-team-1" {
		t.Fatalf("expected fallback conv-team-1, got %q", got)
	}
	if got := session.ConversationIDForTeam(team2.ID); got != "conv-team-2" {
		t.Fatalf("expected workspace conv-team-2, got %q", got)
	}
	_ = client.Create(factories.WhatsappAssistantLinkCode.For(user, "user").For(team1, "team"))
}
