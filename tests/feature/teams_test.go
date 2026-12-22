package feature_test

import (
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	permission "github.com/spatie/laravel-permission-go"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/notificationtest"
	"go.laravel.com/vite"
	"go.laravel.com/webtest"

	teamactions "app/actions/teams"
	"app/database/factories"
	"app/enums"
	"app/models"
	"app/notifications"
	"app/tests"
)

func teamsInertiaGet(client *laraveltest.Client, path string) *webtest.Response {
	version, _ := vite.From(client.Context()).ManifestHash()
	return client.
		WithoutRedirects().
		WithHeader("X-Inertia", "true").
		WithHeader("X-Inertia-Version", version).
		Get(path)
}

func TestTeamsEndpointsRequireAuthentication(t *testing.T) {
	client := tests.New(t).WithoutRedirects()
	team := client.Create(factories.Team)
	inv := client.Create(factories.TeamInvitation.For(team, "team"))

	client.Get("/settings/teams").AssertRedirectToRoute("login")
	client.Post("/settings/teams", url.Values{"name": {"My Farm"}}).AssertRedirectToRoute("login")
	client.Get("/settings/teams/" + team.Slug).AssertRedirectToRoute("login")
	client.Get("/invitations/" + inv.Code + "/accept").AssertRedirectToRoute("login")
}

func TestUsersCanListCreateUpdateAndSwitchTeams(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	initialTeam := client.Find[models.Team](*user.CurrentTeamID)

	teamsInertiaGet(client.ActingAs(&user), "/settings/teams").
		AssertOK().
		AssertJSONPath("component", "teams/Index")

	client.ActingAs(&user).WithoutRedirects().
		Post("/settings/teams", url.Values{"name": {"settings"}}).
		AssertInvalid("name")

	createRes := client.ActingAs(&user).WithoutRedirects().
		Post("/settings/teams", url.Values{"name": {"Green Valley Farm"}})

	created, err := model.Query[models.Team]().WhereEq("name", "Green Valley Farm").First(client.Context())
	if err != nil {
		t.Fatalf("expected created team: %v", err)
	}
	createRes.AssertRedirect("/settings/teams/" + created.Slug)

	client.Refresh(&user)
	if user.CurrentTeamID == nil || *user.CurrentTeamID != created.ID {
		t.Fatalf("expected user current team %d, got %v", created.ID, user.CurrentTeamID)
	}

	plan, err := teamactions.ResolveWorkspacePlan(client.Context(), &created)
	if err != nil || plan != enums.WorkspacePlanStarter {
		t.Fatalf("expected starter plan for new team, got %q (err=%v)", plan, err)
	}

	teamCtx := permission.WithTeam(client.Context(), strconv.FormatInt(created.ID, 10))
	isOwner, err := permission.HasRole(teamCtx, &user, permission.Name("owner"))
	if err != nil || !isOwner {
		t.Fatalf("expected Spatie owner role on team %d: ok=%v err=%v", created.ID, isOwner, err)
	}

	teamsInertiaGet(client.ActingAs(&user), "/settings/teams/"+created.Slug).
		AssertOK().
		AssertJSONPath("component", "teams/Edit").
		AssertJSONMatches(func(j *webtest.JSON) {
			j.Scope("props", func(props *webtest.JSON) {
				props.Equals("team.slug", created.Slug)
				props.Equals("plan.key", "starter")
				props.Equals("usedSeatCount", 1)
				props.Equals("canAddMember", true)
				props.Equals("dailyRemindersEnabled", true)
				props.Etc()
			})
			j.Etc()
		})

	updateRes := client.ActingAs(&user).WithoutRedirects().
		Patch("/settings/teams/"+created.Slug, url.Values{"name": {"Sunset Valley Farm"}})

	client.Refresh(&created)
	if created.Name != "Sunset Valley Farm" {
		t.Fatalf("expected renamed team, got %q", created.Name)
	}
	updateRes.AssertRedirect("/settings/teams/" + created.Slug)

	client.ActingAs(&user).WithoutRedirects().
		From("/settings/teams").
		Post("/settings/teams/"+initialTeam.Slug+"/switch", nil).
		AssertRedirect("/settings/teams")

	client.Refresh(&user)
	if user.CurrentTeamID == nil || *user.CurrentTeamID != initialTeam.ID {
		t.Fatalf("expected switched current team %d, got %v", initialTeam.ID, user.CurrentTeamID)
	}

	outsider := client.Create(factories.User)
	client.ActingAs(&outsider).
		Post("/settings/teams/"+created.Slug+"/switch", nil).
		AssertForbidden()
}

func TestTeamDeletionRequiresOwnerAndNameConfirmation(t *testing.T) {
	client := tests.New(t)
	owner := client.Create(factories.User)
	personalTeam := client.Find[models.Team](*owner.CurrentTeamID)
	member := client.Create(factories.User)

	team, err := teamactions.CreateTeam(client.Context(), &owner, "Temp Farm", false, enums.WorkspacePlanStarter)
	if err != nil {
		t.Fatalf("create team: %v", err)
	}
	client.Create(factories.Membership.For(team, "team").For(member, "user").State(factories.AsRole("admin")))
	if err := model.Update(client.Context(), &member, db.Values{"current_team_id": team.ID}); err != nil {
		t.Fatalf("set member current team: %v", err)
	}
	client.Create(factories.TeamInvitation.For(team, "team").For(owner, "inviter"))

	client.ActingAs(&owner).
		DeleteJSON("/settings/teams/"+personalTeam.Slug, map[string]any{"name": personalTeam.Name}).
		AssertForbidden()

	client.ActingAs(&member).
		DeleteJSON("/settings/teams/"+team.Slug, map[string]any{"name": team.Name}).
		AssertForbidden()

	client.ActingAs(&owner).
		DeleteJSON("/settings/teams/"+team.Slug, map[string]any{"name": "Wrong Name"}).
		AssertInvalid("name")

	client.ActingAs(&owner).WithoutRedirects().
		DeleteJSON("/settings/teams/"+team.Slug, map[string]any{"name": team.Name}).
		AssertRedirect("/settings/teams")

	client.Refresh(&team)
	if team.DeletedAt == nil {
		t.Fatalf("expected soft-deleted team to have deleted_at set")
	}

	client.AssertDatabaseCount("team_members", 2) // owner personal + member personal
	client.AssertDatabaseEmpty("team_invitations")

	client.Refresh(&owner)
	if owner.CurrentTeamID == nil || *owner.CurrentTeamID != personalTeam.ID {
		t.Fatalf("expected owner switched back to personal team %d, got %v", personalTeam.ID, owner.CurrentTeamID)
	}
	client.Refresh(&member)
	if member.CurrentTeamID == nil || *member.CurrentTeamID == team.ID {
		t.Fatalf("expected member switched off deleted team, got %v", member.CurrentTeamID)
	}
}

func TestTeamInvitationsEmailPhoneAndAcceptFlows(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{
		"PHONE_LOGIN_ENABLED": "true",
		"PHONE_OTP_PROVIDER":  "infobip",
		"PHONE_PILOT_HOST":    "pilot.farmwell.test",
		"INFOBIP_BASE_URL":    "https://example.api.infobip.com",
		"INFOBIP_API_KEY":     "test-key",
	}))
	sent := notificationtest.New(client)

	owner := client.Create(factories.User)
	starterTeam, err := teamactions.CreateTeam(client.Context(), &owner, "Starter Farm", false, enums.WorkspacePlanStarter)
	if err != nil {
		t.Fatalf("create starter team: %v", err)
	}

	// Starter plan blocks investor invitations and phone invitations.
	client.ActingAs(&owner).WithoutRedirects().
		Post("/settings/teams/"+starterTeam.Slug+"/invitations", url.Values{
			"email": {"inv@example.com"},
			"role":  {"investor"},
		}).
		AssertInvalid("role")

	client.ActingAs(&owner).WithoutRedirects().
		Post("/settings/teams/"+starterTeam.Slug+"/invitations", url.Values{
			"phone": {"+2348012345678"},
			"role":  {"operator"},
		}).
		AssertInvalid("phone")

	// First email invitation succeeds (seat 2 of 2 on Starter).
	client.ActingAs(&owner).WithoutRedirects().
		Post("/settings/teams/"+starterTeam.Slug+"/invitations", url.Values{
			"email": {"Worker@Example.com"},
			"role":  {"member"},
		}).
		AssertRedirect("/settings/teams/" + starterTeam.Slug)

	inv, err := model.Query[models.TeamInvitation]().
		WhereEq("team_id", starterTeam.ID).
		WhereEq("email", "worker@example.com").
		First(client.Context())
	if err != nil {
		t.Fatalf("expected created invitation: %v", err)
	}
	if len(inv.Code) != 64 {
		t.Fatalf("expected 64-char invitation code, got %d", len(inv.Code))
	}

	sent.AssertSent(func(s notificationtest.Sent[notifications.TeamInvitation]) bool {
		return s.Notification.Invitation.ID == inv.ID && s.Notification.TeamName == starterTeam.Name
	})

	// Duplicate email invite rejected.
	client.ActingAs(&owner).WithoutRedirects().
		Post("/settings/teams/"+starterTeam.Slug+"/invitations", url.Values{
			"email": {"worker@example.com"},
			"role":  {"member"},
		}).
		AssertInvalid("email")

	// Existing member email rejected.
	client.ActingAs(&owner).WithoutRedirects().
		Post("/settings/teams/"+starterTeam.Slug+"/invitations", url.Values{
			"email": {*owner.Email},
			"role":  {"member"},
		}).
		AssertInvalid("email")

	// Starter seat cap (owner + 1 pending invite = 2) rejects a 3rd seat.
	client.ActingAs(&owner).WithoutRedirects().
		Post("/settings/teams/"+starterTeam.Slug+"/invitations", url.Values{
			"email": {"third@example.com"},
			"role":  {"member"},
		}).
		AssertInvalid("email")

	// Wrong user email cannot accept invitation.
	wrongUser := client.Create(factories.User)
	client.ActingAs(&wrongUser).WithoutRedirects().
		Get("/invitations/" + inv.Code + "/accept").
		AssertInvalid("invitation")

	// Matching invitee accepts invitation.
	workerEmail := "worker@example.com"
	worker := client.Create(factories.User, func(u *models.User) {
		u.Email = &workerEmail
	})
	client.ActingAs(&worker).WithoutRedirects().
		Get("/invitations/" + inv.Code + "/accept").
		AssertRedirect("/" + starterTeam.Slug + "/dashboard")

	client.AssertDatabaseHas("team_members", db.Values{
		"team_id": starterTeam.ID,
		"user_id": worker.ID,
		"role":    "member",
	})

	teamCtx := permission.WithTeam(client.Context(), strconv.FormatInt(starterTeam.ID, 10))
	hasMemberRole, err := permission.HasRole(teamCtx, &worker, permission.Name("member"))
	if err != nil || !hasMemberRole {
		t.Fatalf("expected worker to hold Spatie member role: ok=%v err=%v", hasMemberRole, err)
	}

	// Already accepted invitation cannot be accepted again.
	client.ActingAs(&worker).WithoutRedirects().
		Get("/invitations/" + inv.Code + "/accept").
		AssertInvalid("invitation")

	// Expired invitation cannot be accepted.
	expiredEmail := "expired@example.com"
	expiredUser := client.Create(factories.User, func(u *models.User) {
		u.Email = &expiredEmail
	})
	expiredInv := client.Create(
		factories.TeamInvitation.For(starterTeam, "team").For(owner, "inviter").State(factories.Expired),
		func(i *models.TeamInvitation) {
			i.Email = &expiredEmail
		},
	)
	client.ActingAs(&expiredUser).WithoutRedirects().
		Get("/invitations/" + expiredInv.Code + "/accept").
		AssertInvalid("invitation")

	// Pro/Investor plan allows phone invitations without emailing.
	investorTeam, err := teamactions.CreateTeam(client.Context(), &owner, "Pilot Farm", false, enums.WorkspacePlanInvestor)
	if err != nil {
		t.Fatalf("create investor team: %v", err)
	}
	client.ActingAs(&owner).WithoutRedirects().
		Post("/settings/teams/"+investorTeam.Slug+"/invitations", url.Values{
			"phone": {"+2348012345678"},
			"role":  {"operator"},
		}).
		AssertRedirect("/settings/teams/" + investorTeam.Slug)

	phoneInv, err := model.Query[models.TeamInvitation]().
		WhereEq("team_id", investorTeam.ID).
		WhereEq("phone", "+2348012345678").
		First(client.Context())
	if err != nil {
		t.Fatalf("expected phone invitation: %v", err)
	}
	sent.AssertSentTimes[notifications.TeamInvitation](1)

	// Member without invite/cancel permissions does not see phone invitations.
	viewer := client.Create(factories.User)
	client.Create(factories.Membership.For(investorTeam, "team").For(viewer, "user").State(factories.AsRole("member")))
	teamsInertiaGet(client.ActingAs(&viewer), "/settings/teams/"+investorTeam.Slug).
		AssertOK().
		AssertJSONMatches(func(j *webtest.JSON) {
			j.Count("props.invitations", 0)
			j.Etc()
		})

	// Cross-team invitation deletion returns 404.
	client.ActingAs(&owner).
		Delete("/settings/teams/" + starterTeam.Slug + "/invitations/" + phoneInv.Code).
		AssertNotFound()

	// Owner cancels invitation within the right team.
	client.ActingAs(&owner).WithoutRedirects().
		Delete("/settings/teams/" + investorTeam.Slug + "/invitations/" + phoneInv.Code).
		AssertRedirect("/settings/teams/" + investorTeam.Slug)
	client.AssertModelMissing(&phoneInv)

	// Investor acceptance redirects to investor portal.
	investorEmail := "investor@example.com"
	investorUser := client.Create(factories.User, func(u *models.User) {
		u.Email = &investorEmail
	})
	investorInv := client.Create(
		factories.TeamInvitation.For(investorTeam, "team").For(owner, "inviter").State(factories.ExpiresIn(24*time.Hour)),
		func(i *models.TeamInvitation) {
			i.Email = &investorEmail
			i.Role = "investor"
		},
	)
	client.ActingAs(&investorUser).WithoutRedirects().
		Get("/invitations/" + investorInv.Code + "/accept").
		AssertRedirect("/" + investorTeam.Slug + "/investor-portal")
}

func TestTeamMembersUpdateAndRemoval(t *testing.T) {
	client := tests.New(t)
	owner := client.Create(factories.User)
	member := client.Create(factories.User)
	otherTeam, err := teamactions.CreateTeam(client.Context(), &owner, "Ops Team", false, enums.WorkspacePlanInvestor)
	if err != nil {
		t.Fatalf("create team: %v", err)
	}
	client.Create(factories.Membership.For(otherTeam, "team").For(member, "user").State(factories.AsRole("member")))
	if err := teamactions.SyncMembership(client.Context(), &member, &otherTeam, enums.TeamRoleMember); err != nil {
		t.Fatalf("sync member role: %v", err)
	}
	if err := model.Update(client.Context(), &member, db.Values{"current_team_id": otherTeam.ID}); err != nil {
		t.Fatalf("set member current team: %v", err)
	}

	// Non-owner cannot change or remove members.
	client.ActingAs(&member).
		Patch("/settings/teams/"+otherTeam.Slug+"/members/"+strconv.FormatInt(owner.ID, 10), url.Values{"role": {"admin"}}).
		AssertForbidden()

	// Owner role cannot be changed or removed.
	client.ActingAs(&owner).
		Patch("/settings/teams/"+otherTeam.Slug+"/members/"+strconv.FormatInt(owner.ID, 10), url.Values{"role": {"admin"}}).
		AssertForbidden()
	client.ActingAs(&owner).
		Delete("/settings/teams/" + otherTeam.Slug + "/members/" + strconv.FormatInt(owner.ID, 10)).
		AssertForbidden()

	// Owner promotes member to admin with audit trail.
	client.ActingAs(&owner).WithoutRedirects().
		Patch("/settings/teams/"+otherTeam.Slug+"/members/"+strconv.FormatInt(member.ID, 10), url.Values{
			"role":   {"admin"},
			"reason": {"Promoted farm lead"},
		}).
		AssertRedirect("/settings/teams/" + otherTeam.Slug)

	client.AssertDatabaseHas("team_members", db.Values{
		"team_id": otherTeam.ID,
		"user_id": member.ID,
		"role":    "admin",
	})
	client.AssertDatabaseHas("audit_events", db.Values{
		"team_id":  otherTeam.ID,
		"actor_id": owner.ID,
		"action":   "team_member.role_updated",
		"reason":   "Promoted farm lead",
	})

	teamCtx := permission.WithTeam(client.Context(), strconv.FormatInt(otherTeam.ID, 10))
	isAdmin, err := permission.HasRole(teamCtx, &member, permission.Name("admin"))
	if err != nil || !isAdmin {
		t.Fatalf("expected Spatie admin role after update: ok=%v err=%v", isAdmin, err)
	}

	// Removing member clears team membership, Spatie role, and switches current_team_id.
	client.ActingAs(&owner).WithoutRedirects().
		Delete("/settings/teams/" + otherTeam.Slug + "/members/" + strconv.FormatInt(member.ID, 10)).
		AssertRedirect("/settings/teams/" + otherTeam.Slug)

	client.AssertDatabaseMissing("team_members", db.Values{
		"team_id": otherTeam.ID,
		"user_id": member.ID,
	})
	isStillAdmin, err := permission.HasRole(teamCtx, &member, permission.Name("admin"))
	if err != nil || isStillAdmin {
		t.Fatalf("expected Spatie role cleared after removal: ok=%v err=%v", isStillAdmin, err)
	}
	client.Refresh(&member)
	if member.CurrentTeamID == nil || *member.CurrentTeamID == otherTeam.ID {
		t.Fatalf("expected removed member switched off team, got %v", member.CurrentTeamID)
	}
}

func TestTeamSettingsUpdateAndIsolation(t *testing.T) {
	client := tests.New(t)
	owner := client.Create(factories.User)
	operator := client.Create(factories.User)
	outsider := client.Create(factories.User)

	starterTeam, err := teamactions.CreateTeam(client.Context(), &owner, "Setting Starter", false, enums.WorkspacePlanStarter)
	if err != nil {
		t.Fatalf("create starter team: %v", err)
	}
	client.Create(factories.Membership.For(starterTeam, "team").For(operator, "user").State(factories.AsRole("operator")))

	// Team isolation: outsider gets 403, unknown team gets 404, operator gets 403 on teams.edit.
	client.ActingAs(&outsider).Get("/settings/teams/" + starterTeam.Slug).AssertForbidden()
	client.ActingAs(&outsider).Patch("/settings/teams/"+starterTeam.Slug, url.Values{"name": {"Hijack"}}).AssertForbidden()
	client.ActingAs(&owner).Get("/settings/teams/nonexistent-team-slug").AssertNotFound()
	client.ActingAs(&operator).Get("/settings/teams/" + starterTeam.Slug).AssertForbidden()

	// Invalid setting segment rejected by regex route constraint.
	client.ActingAs(&owner).
		PatchJSON("/settings/teams/"+starterTeam.Slug+"/settings/bad!group/key", map[string]any{
			"value": map[string]any{"enabled": true},
		}).
		AssertNotFound()

	// workspace/plan cannot be changed through generic team settings endpoint.
	client.ActingAs(&owner).
		PatchJSON("/settings/teams/"+starterTeam.Slug+"/settings/workspace/plan", map[string]any{
			"value": map[string]any{"plan": "investor"},
		}).
		AssertForbidden()

	// Enabling investor_mode on starter plan fails validation.
	client.ActingAs(&owner).
		PatchJSON("/settings/teams/"+starterTeam.Slug+"/settings/workspace/investor_mode", map[string]any{
			"value": map[string]any{"enabled": true},
		}).
		AssertInvalid("value")

	// Updating regular team setting persists row and records audit event.
	client.ActingAs(&owner).WithoutRedirects().
		PatchJSON("/settings/teams/"+starterTeam.Slug+"/settings/operations/daily_reminders", map[string]any{
			"value":  map[string]any{"enabled": false},
			"reason": "Pause during holiday",
		}).
		AssertRedirect("/settings/teams/" + starterTeam.Slug)

	client.AssertDatabaseHas("team_settings", db.Values{
		"team_id":       starterTeam.ID,
		"setting_group": "operations",
		"setting_key":   "daily_reminders",
	})
	client.AssertDatabaseHas("audit_events", db.Values{
		"team_id":  starterTeam.ID,
		"actor_id": owner.ID,
		"action":   "team_setting.updated",
		"reason":   "Pause during holiday",
	})

	// Member without manageSettings cannot update settings.
	client.ActingAs(&operator).
		PatchJSON("/settings/teams/"+starterTeam.Slug+"/settings/operations/daily_reminders", map[string]any{
			"value": map[string]any{"enabled": true},
		}).
		AssertForbidden()

	// Confirm teams.edit reflects updated dailyRemindersEnabled=false.
	teamsInertiaGet(client.ActingAs(&owner), "/settings/teams/"+starterTeam.Slug).
		AssertOK().
		AssertJSONMatches(func(j *webtest.JSON) {
			j.Equals("props.dailyRemindersEnabled", false)
			j.Equals("props.team.name", strings.TrimSpace(starterTeam.Name))
			j.Etc()
		})
}
