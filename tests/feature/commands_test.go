package feature_test

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
	"go.laravel.com/queue"
	"go.laravel.com/queuetest"

	"app/database/factories"
	"app/jobs"
	"app/models"
	"app/tests"
)

func TestDispatchWorkspaceNotificationsCommand(t *testing.T) {
	client := tests.New(t)
	queued := queuetest.New(client)

	owner := client.Create(factories.User)
	team := client.Create(factories.Team)
	seedMember(t, client, team, owner, "owner")
	_, task := seedFarmAndTask(t, client, team, owner, "Check perimeter fence")

	notice := models.WorkspaceNotification{
		TeamID:    team.ID,
		UserID:    owner.ID,
		Kind:      "task.reminder",
		EventKey:  "task.reminder:dispatch",
		SubjectID: task.ID,
		Context:   db.NewJSON(map[string]any{}),
	}
	if err := model.Create(client.Context(), &notice); err != nil {
		t.Fatal(err)
	}

	now := date.Now(client.Context()).UTC()
	due := models.NotificationDelivery{
		WorkspaceNotificationID: notice.ID,
		Channel:                 "email",
		TargetID:                0,
		Status:                  "pending",
		AvailableAt:             now.Add(-time.Minute),
	}
	future := models.NotificationDelivery{
		WorkspaceNotificationID: notice.ID,
		Channel:                 "whatsapp",
		TargetID:                0,
		Status:                  "pending",
		AvailableAt:             now.Add(time.Hour),
	}
	if err := model.Create(client.Context(), &due); err != nil {
		t.Fatal(err)
	}
	if err := model.Create(client.Context(), &future); err != nil {
		t.Fatal(err)
	}

	client.Command("farmwell:dispatch-notifications").AssertSuccessful()

	queued.AssertPushed(func(j queuetest.Job[jobs.DeliverWorkspaceNotification]) bool {
		return j.Job.DeliveryID == due.ID
	})
	queued.AssertNotPushed(func(j queuetest.Job[jobs.DeliverWorkspaceNotification]) bool {
		return j.Job.DeliveryID == future.ID
	})
}

func TestSendFarmTaskRemindersCommand(t *testing.T) {
	client := tests.New(t)
	owner := client.Create(factories.User)
	worker := client.Create(factories.User)
	team := client.Create(factories.Team)
	seedMember(t, client, team, owner, "owner")
	seedMember(t, client, team, worker, "operator")

	farm, assignedTask := seedFarmAndTask(t, client, team, owner, "Feed growers")
	past := date.Now(client.Context()).UTC().Add(-5 * time.Minute)
	if err := model.Update(client.Context(), &assignedTask, db.Values{
		"assigned_to_id": worker.ID,
		"reminder_at":    past,
	}); err != nil {
		t.Fatal(err)
	}

	unassignedTask := models.FarmTask{
		TeamID:      team.ID,
		FarmID:      farm.ID,
		CreatedByID: &owner.ID,
		Title:       "Order feed bags",
		DueOn:       date.Today(client.Context()),
		ReminderAt:  &past,
		Status:      "planned",
	}
	if err := model.Create(client.Context(), &unassignedTask); err != nil {
		t.Fatal(err)
	}

	completedTask := models.FarmTask{
		TeamID:      team.ID,
		FarmID:      farm.ID,
		CreatedByID: &owner.ID,
		Title:       "Completed task",
		DueOn:       date.Today(client.Context()),
		ReminderAt:  &past,
		Status:      "completed",
	}
	if err := model.Create(client.Context(), &completedTask); err != nil {
		t.Fatal(err)
	}

	client.Command("farmwell:send-task-reminders").AssertSuccessful()

	client.AssertDatabaseHas("workspace_notifications", db.Values{
		"team_id":    team.ID,
		"user_id":    worker.ID,
		"kind":       "task.reminder",
		"subject_id": assignedTask.ID,
	})
	client.AssertDatabaseHas("workspace_notifications", db.Values{
		"team_id":    team.ID,
		"user_id":    owner.ID,
		"kind":       "task.reminder",
		"subject_id": unassignedTask.ID,
	})
	client.AssertDatabaseMissing("workspace_notifications", db.Values{
		"subject_id": completedTask.ID,
	})
	client.Refresh(&assignedTask)
	if assignedTask.ReminderSentAt == nil {
		t.Fatalf("expected reminder_sent_at to be stamped")
	}
}

func TestSendDailyFarmRemindersCommand(t *testing.T) {
	client := tests.New(t)
	owner := client.Create(factories.User)
	investor := client.Create(factories.User)
	alertTeam := client.Create(factories.Team)
	quietTeam := client.Create(factories.Team)
	seedMember(t, client, alertTeam, owner, "owner")
	seedMember(t, client, alertTeam, investor, "investor")
	seedMember(t, client, quietTeam, owner, "owner")

	item := models.InventoryItem{
		TeamID:          alertTeam.ID,
		Name:            "Starter Mash",
		Category:        "feed",
		Unit:            "bags",
		CurrentQuantity: numeric.MustParse("2.00"),
		ReorderLevel:    numeric.MustParse("5.00"),
		UnitCostMinor:   10000,
		Currency:        "NGN",
		IsActive:        new(true),
	}
	if err := model.Create(client.Context(), &item); err != nil {
		t.Fatal(err)
	}

	client.Command("farmwell:send-daily-reminders --team=" + alertTeam.Slug).
		AssertSuccessful().
		AssertErrorOutputContains("Processed 1 daily farm reminder recipient(s).")

	client.AssertDatabaseHas("workspace_notifications", db.Values{
		"team_id": alertTeam.ID,
		"user_id": owner.ID,
		"kind":    "operations.digest",
	})
	client.AssertDatabaseMissing("workspace_notifications", db.Values{
		"team_id": alertTeam.ID,
		"user_id": investor.ID,
	})

	// Disabling daily reminders setting skips the team.
	setting := models.TeamSetting{
		TeamID:       alertTeam.ID,
		SettingGroup: "operations",
		SettingKey:   "daily_reminders",
		Value:        db.NewJSON(map[string]any{"enabled": false}),
	}
	if err := model.Create(client.Context(), &setting); err != nil {
		t.Fatal(err)
	}
	client.Command("farmwell:send-daily-reminders --team=" + alertTeam.Slug).
		AssertSuccessful().
		AssertErrorOutputContains("Processed 0 daily farm reminder recipient(s).")
}

func TestGrantPlatformAdminCommand(t *testing.T) {
	client := tests.New(t)
	verified := client.Create(factories.User)
	unverified := client.Create(factories.User.State(factories.Unverified))

	client.Command("farmwell:platform-admin " + *unverified.Email).AssertExitCode(1)
	client.Command("farmwell:platform-admin missing@example.test").AssertExitCode(1)

	client.Command("farmwell:platform-admin " + *verified.Email).
		AssertSuccessful().
		AssertErrorOutputContains("Platform role updated.")

	client.Refresh(&verified)
	if verified.PlatformRole == nil || *verified.PlatformRole != "super_admin" {
		t.Fatalf("expected super_admin platform role, got %v", verified.PlatformRole)
	}
	client.AssertDatabaseHas("audit_events", db.Values{
		"action":     "platform.role_changed",
		"subject_id": verified.ID,
	})

	client.Command("farmwell:platform-admin --revoke " + *verified.Email).AssertSuccessful()
	client.Refresh(&verified)
	if verified.PlatformRole != nil {
		t.Fatalf("expected revoked platform_role to be nil, got %v", *verified.PlatformRole)
	}
}

func TestSyncAiModelPricesCommand(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{
		"AI_MODELS_DEV_URL": "https://models.dev/api.json",
	}))

	httpclienttest.New(client).Respond("models.dev/api.json", httpclienttest.JSON(map[string]any{
		"google": map[string]any{
			"models": map[string]any{
				"gemini-3.8-flash": map[string]any{
					"id":   "gemini-3.8-flash",
					"name": "Gemini 3.8 Flash",
					"cost": map[string]any{
						"input":  2.0,
						"output": 8.0,
					},
					"limit": map[string]any{
						"context": 1000000,
						"output":  65536,
					},
				},
			},
		},
	}))

	unpriced := models.AiUsageEvent{
		InvocationID:  "inv-unpriced-1",
		Feature:       "assistant",
		AgentClass:    "farmwell-assistant",
		Provider:      "google",
		ModelName:     "gemini-3.8-flash",
		Status:        "completed",
		InputTokens:   500000,
		OutputTokens:  250000,
		TotalTokens:   750000,
		PricingStatus: "unpriced",
		OccurredAt:    date.Now(client.Context()).UTC(),
	}
	if err := model.Create(client.Context(), &unpriced); err != nil {
		t.Fatal(err)
	}

	client.Command("ai:sync-model-prices").
		AssertSuccessful().
		AssertErrorOutputContains("Synced 1 models from models.dev and repriced 1 usage events.")

	client.AssertDatabaseHas("ai_model_prices", db.Values{
		"provider": "gemini",
		"model_id": "gemini-3.8-flash",
	})
	client.Refresh(&unpriced)
	if unpriced.PricingStatus != "priced" || unpriced.CostMicrodollars != 3_000_000 {
		t.Fatalf("expected priced event with 3_000_000 microdollars, got status=%s cost=%d", unpriced.PricingStatus, unpriced.CostMicrodollars)
	}
}

func TestBackfillAiUsageCommand(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	team := client.Create(factories.Team)

	price := models.AiModelPrice{
		Provider:             "gemini",
		ModelID:              "gemini-4-hydrogen",
		DisplayName:          "Gemini 4 Hydrogen",
		InputCostPerMillion:  numeric.MustParse("1.000000"),
		OutputCostPerMillion: numeric.MustParse("4.000000"),
		Source:               "models.dev",
		SyncedAt:             date.Now(client.Context()).UTC(),
	}
	if err := model.Create(client.Context(), &price); err != nil {
		t.Fatal(err)
	}

	convID := "conv-wa-123"
	now := date.Now(client.Context()).UTC()
	if err := db.Table("agent_conversations").Insert(client.Context(), db.Values{
		"id":         convID,
		"user_id":    strconv.FormatInt(user.ID, 10),
		"agent":      "farmwell-assistant",
		"title":      "Check mortality",
		"created_at": now,
		"updated_at": now,
	}); err != nil {
		t.Fatal(err)
	}

	usageJSON, _ := json.Marshal(map[string]any{"input_tokens": 1000000, "output_tokens": 500000})
	metaJSON, _ := json.Marshal(map[string]any{"provider": "gemini", "model": "gemini-4-hydrogen", "team_id": team.ID})
	toolCallsJSON, _ := json.Marshal([]map[string]any{{"name": "list_farms"}})
	if err := db.Table("agent_conversation_messages").Insert(client.Context(), db.Values{
		"id":              "msg-1",
		"conversation_id": convID,
		"user_id":         strconv.FormatInt(user.ID, 10),
		"agent":           "farmwell-assistant",
		"role":            "assistant",
		"status":          "completed",
		"content":         "Here are your farms.",
		"parts":           "[]",
		"tool_calls":      string(toolCallsJSON),
		"usage":           string(usageJSON),
		"meta":            string(metaJSON),
		"created_at":      now,
		"updated_at":      now,
	}); err != nil {
		t.Fatal(err)
	}

	waSession := models.WhatsappAssistantSession{
		WaID:           "2348011112222",
		UserID:         user.ID,
		TeamID:         &team.ID,
		ConversationID: &convID,
		IsActive:       new(true),
	}
	if err := model.Create(client.Context(), &waSession); err != nil {
		t.Fatal(err)
	}

	client.Command("ai:backfill-usage").
		AssertSuccessful().
		AssertErrorOutputContains("Imported 1 historical AI usage events (0 skipped).")

	client.AssertDatabaseHas("ai_usage_events", db.Values{
		"invocation_id":     "backfill:msg:msg-1",
		"team_id":           team.ID,
		"user_id":           user.ID,
		"feature":           "whatsapp_assistant",
		"cost_microdollars": 3_000_000,
		"pricing_status":    "priced",
	})

	// Second run is idempotent.
	client.Command("ai:backfill-usage").
		AssertSuccessful().
		AssertErrorOutputContains("Imported 0 historical AI usage events (1 skipped).")
}

func TestOpsCommandsAndInspire(t *testing.T) {
	client := tests.New(t)

	client.Command("inspire").AssertSuccessful()
	client.Command("ops:failed-job-watermark").AssertSuccessful().AssertOutputContains("0")
	client.Command("ops:next-queue-wake").AssertSuccessful().AssertOutputContains("0")

	now := date.Now(client.Context()).UTC().Truncate(time.Second)
	if err := db.Table("failed_jobs").Insert(client.Context(), db.Values{
		"job_id":     "01950000-0000-7000-8000-000000000001",
		"connection": "database",
		"queue":      "default",
		"payload":    "{}",
		"error":      "boom",
		"failed_at":  now,
	}); err != nil {
		t.Fatal(err)
	}
	id, err := db.Table("failed_jobs").Max[int64](client.Context(), "id")
	if err != nil {
		t.Fatal(err)
	}
	client.Command("ops:failed-job-watermark").AssertSuccessful().AssertOutputContains(strconv.FormatInt(id, 10))

	owner := client.Create(factories.User)
	team := client.Create(factories.Team)
	seedMember(t, client, team, owner, "owner")
	_, task := seedFarmAndTask(t, client, team, owner, "Due wake task")
	reminderTime := now.Add(10 * time.Minute)
	if err := model.Update(client.Context(), &task, db.Values{"reminder_at": reminderTime}); err != nil {
		t.Fatal(err)
	}

	// Reserved job deadline is further out than reminderTime.
	if err := db.Table("jobs").Insert(client.Context(), db.Values{
		"queue":        "default",
		"payload":      "{}",
		"attempts":     1,
		"reserved_at":  now,
		"available_at": now.Add(time.Hour),
		"created_at":   now,
	}); err != nil {
		t.Fatal(err)
	}

	expected := reminderTime.Unix()
	if leaseAt := now.Add(queue.Lease).Unix(); leaseAt < expected {
		expected = leaseAt
	}
	out := client.Command("ops:next-queue-wake").AssertSuccessful()
	if !strings.Contains(out.Stdout, strconv.FormatInt(expected, 10)) {
		t.Fatalf("expected next queue wake %d, got %q", expected, out.Stdout)
	}
}
