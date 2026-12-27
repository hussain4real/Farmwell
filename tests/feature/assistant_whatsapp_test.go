package feature_test

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"go.laravel.com/ai"
	"go.laravel.com/aitest"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"
	"go.laravel.com/storage"
	"go.laravel.com/vite"
	"go.laravel.com/webtest"

	aiactions "app/actions/ai"
	teamactions "app/actions/teams"
	"app/agents"
	"app/bootstrap"
	"app/database/factories"
	"app/enums"
	"app/handlers/assistant"
	"app/jobs"
	"app/middleware"
	"app/models"
	"app/services"
)

const (
	assistantWATestVerifyToken = "farmwell-wa-verify-secret"
	assistantWATestAppSecret   = "farmwell-wa-app-secret"
	assistantWATestPhoneNumID  = "1234567890"
)

func assistantWANewClient(t *testing.T, waEnabled bool) *laraveltest.Client {
	t.Helper()
	client := laraveltest.New(t, bootstrap.Options(),
		laraveltest.Env(map[string]string{
			"APP_ENV":                        "testing",
			"APP_DEBUG":                      "true",
			"BCRYPT_ROUNDS":                  "4",
			"BROADCAST_CONNECTION":           "discard",
			"CACHE_STORE":                    "memory",
			"DATABASE_URL":                   "sqlite::memory:",
			"FEATURE_STORE":                  "memory",
			"INERTIA_SSR":                    "false",
			"MAIL_MAILER":                    "log",
			"OTEL_SDK_DISABLED":              "true",
			"QUEUE_CONNECTION":               "sync",
			"SEARCH_ENGINE":                  "database",
			"SESSION_DRIVER":                 "memory",
			"SMS_SENDER":                     "log",
			"WORKFLOW_STORE":                 "memory",
			"AI_CLASSIFICATION_ENABLED":      "true",
			"WHATSAPP_CLOUD_ENABLED":         fmt.Sprintf("%t", waEnabled),
			"WHATSAPP_CLOUD_VERIFY_TOKEN":    assistantWATestVerifyToken,
			"WHATSAPP_CLOUD_APP_SECRET":      assistantWATestAppSecret,
			"WHATSAPP_CLOUD_ACCESS_TOKEN":    "test-wa-token",
			"WHATSAPP_CLOUD_PHONE_NUMBER_ID": assistantWATestPhoneNumID,
			"WHATSAPP_CLOUD_API_VERSION":     "v25.0",
		}),
		laraveltest.RefreshDatabase,
		laraveltest.FakeDisk("farmwell_private"),
	)
	return client
}

func assistantWAInertiaGet(client *laraveltest.Client, path string) *webtest.Response {
	version, _ := vite.From(client.Context()).ManifestHash()
	return client.
		WithoutRedirects().
		WithHeader("X-Inertia", "true").
		WithHeader("X-Inertia-Version", version).
		Get(path)
}

func assistantWASeedWorkspace(t *testing.T, client *laraveltest.Client, name, slug string, plan enums.WorkspacePlan, owner models.User) (models.Team, models.Membership) {
	t.Helper()
	team := models.Team{
		Name:       name,
		Slug:       slug,
		IsPersonal: false,
	}
	if err := model.Create(client.Context(), &team); err != nil {
		t.Fatalf("create team: %v", err)
	}
	membership := models.Membership{
		TeamID: team.ID,
		UserID: owner.ID,
		Role:   enums.TeamRoleOwner.String(),
	}
	if err := model.Create(client.Context(), &membership); err != nil {
		t.Fatalf("create membership: %v", err)
	}
	if err := teamactions.SetWorkspacePlan(client.Context(), &team, plan, &owner); err != nil {
		t.Fatalf("set workspace plan: %v", err)
	}
	if err := model.Update(client.Context(), &owner, db.Values{"current_team_id": team.ID}); err != nil {
		t.Fatalf("set current team: %v", err)
	}
	return team, membership
}

func assistantWASeedStarterQuotaExhausted(t *testing.T, client *laraveltest.Client, team models.Team, user models.User) {
	t.Helper()
	now := date.Now(client.Context()).UTC()
	for i := range 5 {
		evt := models.AiUsageEvent{
			InvocationID:  fmt.Sprintf("starter-quota-%d-%d", team.ID, i+1),
			TeamID:        &team.ID,
			UserID:        &user.ID,
			Feature:       enums.AiUsageFeatureAssistant.String(),
			AgentClass:    "App\\Ai\\Agents\\FarmwellAssistant",
			Provider:      "gemini",
			ModelName:     "gemini-4-hydrogen",
			Status:        "completed",
			PricingStatus: "unpriced",
			OccurredAt:    now,
		}
		if err := model.Create(client.Context(), &evt); err != nil {
			t.Fatalf("seed starter quota usage event %d: %v", i+1, err)
		}
	}
}

func assistantWASignBody(body []byte, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func assistantWAPostMultipart(t *testing.T, client *laraveltest.Client, path string, fields map[string]string, fileField, fileName, contentType string, fileBytes []byte) *webtest.Response {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for k, v := range fields {
		if err := mw.WriteField(k, v); err != nil {
			t.Fatalf("write field %s: %v", k, err)
		}
	}
	h := make(textproto.MIMEHeader)
	h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="%s"; filename="%s"`, fileField, fileName))
	h.Set("Content-Type", contentType)
	part, err := mw.CreatePart(h)
	if err != nil {
		t.Fatalf("create part: %v", err)
	}
	if _, err := part.Write(fileBytes); err != nil {
		t.Fatalf("write file bytes: %v", err)
	}
	if err := mw.Close(); err != nil {
		t.Fatalf("close multipart: %v", err)
	}
	return client.PostBody(path, mw.FormDataContentType(), buf.Bytes())
}

func assistantWAFakeClassification(client *laraveltest.Client) *aitest.ClassificationFake {
	return aitest.FakeClassification(client).Respond(
		aitest.NewClassificationReply().
			Choice("primary_domain", "general", 0.90).
			Boolean("is_write_request", 0.10).
			Choice("complexity", "simple", 0.85).
			Boolean("is_prompt_injection", 0.01).
			Boolean("is_out_of_scope", 0.01).
			Choice("reaction", "looking", 0.92),
	)
}

func assistantWAExtractSSEEvents(body string) []map[string]any {
	var events []map[string]any
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		raw := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if raw == "" || raw == "[DONE]" {
			continue
		}
		var evt map[string]any
		if json.Unmarshal([]byte(raw), &evt) == nil {
			events = append(events, evt)
		}
	}
	return events
}

func TestAssistantIndexSendSuggestionsDeleteAndIsolation(t *testing.T) {
	client := assistantWANewClient(t, false)
	owner := client.Create(factories.User)
	other := client.Create(factories.User)
	team, ownerMembership := assistantWASeedWorkspace(t, client, "Alpha Farm", "alpha-farm", enums.WorkspacePlanInvestor, owner)

	otherMembership := models.Membership{
		TeamID: team.ID,
		UserID: other.ID,
		Role:   enums.TeamRoleMember.String(),
	}
	if err := model.Create(client.Context(), &otherMembership); err != nil {
		t.Fatalf("create other membership: %v", err)
	}

	starterTeam, _ := assistantWASeedWorkspace(t, client, "Starter Farm", "starter-farm", enums.WorkspacePlanStarter, owner)
	assistantWASeedStarterQuotaExhausted(t, client, starterTeam, owner)

	// Starter plan keeps history readable after monthly quota exhaustion, while new prompts return 403.
	client.ActingAs(&owner).
		GetJSON(middleware.TeamPath(starterTeam.Slug, "assistant")).
		AssertOK()
	client.ActingAs(&owner).
		PostJSON(middleware.TeamPath(starterTeam.Slug, "assistant/messages"), map[string]any{
			"message": "Should be blocked after quota exhaustion",
		}).
		AssertForbidden()

	// Inertia shell renders assistant/Index.
	assistantWAInertiaGet(client.ActingAs(&owner), middleware.TeamPath(team.Slug, "assistant")).
		AssertOK().
		AssertJSONPath("component", "assistant/Index")

	// Empty JSON index returns starter prompts and available workspaces.
	indexRes := client.ActingAs(&owner).
		GetJSON(middleware.TeamPath(team.Slug, "assistant")).
		AssertOK()
	if !strings.Contains(indexRes.Body, "starterPrompts") || !strings.Contains(indexRes.Body, "Alpha Farm") {
		t.Fatalf("unexpected assistant index JSON: %s", indexRes.Body)
	}

	// Send a message with aitest.
	fakeAI := aitest.New(client).PreventStrayPrompts()
	assistantWAFakeClassification(client)
	aitest.ForAgent(fakeAI, ai.Agent(agents.FarmwellAssistantName),
		aitest.Text("Your active farm looks healthy today."),
	)
	aitest.ForAgent(fakeAI, ai.Agent(agents.SuggestAssistantFollowUpsName),
		aitest.Structured(agents.FollowUpSuggestions{
			Suggestions: []string{"Show open tasks", "Recent expenses", "Show open tasks"},
		}),
	)

	sendRes := client.ActingAs(&owner).
		PostJSON(middleware.TeamPath(team.Slug, "assistant/messages"), map[string]any{
			"message": "How is Alpha Farm doing?",
		}).
		AssertOK()

	if !strings.Contains(sendRes.Body, "[DONE]") {
		t.Fatalf("expected SSE [DONE] sentinel, got: %s", sendRes.Body)
	}

	events := assistantWAExtractSSEEvents(sendRes.Body)
	var convID string
	var convCount int
	firstConvIdx := -1
	firstTextIdx := -1
	var gotReaction bool
	var fullText strings.Builder
	for i, ev := range events {
		switch ev["type"] {
		case "conversation":
			convCount++
			if firstConvIdx == -1 {
				firstConvIdx = i
			}
			convID, _ = ev["conversation_id"].(string)
		case "user_reaction":
			gotReaction = ev["emoji"] == "👀"
		case "text_delta":
			if firstTextIdx == -1 {
				firstTextIdx = i
			}
			if s, _ := ev["delta"].(string); s != "" {
				fullText.WriteString(s)
			}
		}
	}
	if convID == "" || !strings.Contains(fullText.String(), "healthy today") || !gotReaction {
		t.Fatalf("expected conversation, reaction, and text_delta events; got text=%q events=%+v", fullText.String(), events)
	}
	if convCount != 1 || firstConvIdx == -1 || firstTextIdx == -1 || firstConvIdx > firstTextIdx {
		t.Fatalf("expected single conversation event before first text_delta; convCount=%d firstConvIdx=%d firstTextIdx=%d events=%+v", convCount, firstConvIdx, firstTextIdx, events)
	}

	// Follow-up suggestions are generated and cached.
	sugRes := client.ActingAs(&owner).
		GetJSON(middleware.TeamPath(team.Slug, fmt.Sprintf("assistant/conversations/%s/suggestions", convID))).
		AssertOK()
	var sugBody struct {
		Suggestions []string `json:"suggestions"`
	}
	if err := json.Unmarshal([]byte(sugRes.Body), &sugBody); err != nil {
		t.Fatalf("decode suggestions: %v", err)
	}
	if len(sugBody.Suggestions) != 2 {
		t.Fatalf("expected 2 deduplicated suggestions, got %+v", sugBody.Suggestions)
	}

	// History index includes RFC3339 created_at timestamps on messages.
	histRes := client.ActingAs(&owner).
		GetJSON(middleware.TeamPath(team.Slug, "assistant?conversation_id="+convID)).
		AssertOK()
	var histBody struct {
		Messages []struct {
			ID        string `json:"id"`
			Role      string `json:"role"`
			CreatedAt string `json:"created_at"`
		} `json:"messages"`
	}
	if err := json.Unmarshal([]byte(histRes.Body), &histBody); err != nil {
		t.Fatalf("decode history: %v", err)
	}
	if len(histBody.Messages) < 2 {
		t.Fatalf("expected at least 2 messages in history, got %+v", histBody.Messages)
	}
	for _, msg := range histBody.Messages {
		if msg.CreatedAt == "" {
			t.Fatalf("expected created_at on message %+v", msg)
		}
		if _, err := time.Parse(time.RFC3339, msg.CreatedAt); err != nil {
			t.Fatalf("expected RFC3339 created_at on message %+v: %v", msg, err)
		}
	}

	// Cross-user access is isolated with 404.
	client.ActingAs(&other).
		GetJSON(middleware.TeamPath(team.Slug, "assistant?conversation_id="+convID)).
		AssertNotFound()
	client.ActingAs(&other).
		GetJSON(middleware.TeamPath(team.Slug, fmt.Sprintf("assistant/conversations/%s/suggestions", convID))).
		AssertNotFound()
	client.ActingAs(&other).
		DeleteJSON(middleware.TeamPath(team.Slug, "assistant/conversations/"+convID)).
		AssertNotFound()

	// Cross-team isolation (same owner in another team cannot access Alpha Farm's conversation).
	secondTeam, _ := assistantWASeedWorkspace(t, client, "Beta Farm", "beta-farm", enums.WorkspacePlanInvestor, owner)
	client.ActingAs(&owner).
		GetJSON(middleware.TeamPath(secondTeam.Slug, "assistant?conversation_id="+convID)).
		AssertNotFound()

	// Ensure ownership uses membership scoping.
	conv, err := ai.Conversations().Find(client.Context(), ai.ConversationID(convID), assistant.OwnerForMembership(ownerMembership))
	if err != nil || conv.ID != ai.ConversationID(convID) {
		t.Fatalf("expected conversation owned by ownerMembership: %v", err)
	}

	// Owner can delete conversation.
	client.ActingAs(&owner).
		DeleteJSON(middleware.TeamPath(team.Slug, "assistant/conversations/"+convID)).
		AssertNoContent()

	client.AssertDatabaseMissing("agent_conversations", db.Values{"id": convID})
}

func TestAssistantAttachmentsAndPendingApprovals(t *testing.T) {
	client := assistantWANewClient(t, false)
	owner := client.Create(factories.User)
	other := client.Create(factories.User)
	team, ownerMembership := assistantWASeedWorkspace(t, client, "Delta Farm", "delta-farm", enums.WorkspacePlanInvestor, owner)

	otherMembership := models.Membership{
		TeamID: team.ID,
		UserID: other.ID,
		Role:   enums.TeamRoleMember.String(),
	}
	if err := model.Create(client.Context(), &otherMembership); err != nil {
		t.Fatalf("create other membership: %v", err)
	}

	fakeAI := aitest.New(client).PreventStrayPrompts()
	assistantWAFakeClassification(client)
	aitest.ForAgent(fakeAI, ai.Agent(agents.FarmwellAssistantName),
		aitest.Text("Reviewed the uploaded receipt."),
	)

	sendRes := assistantWAPostMultipart(
		t,
		client.ActingAs(&owner),
		middleware.TeamPath(team.Slug, "assistant/messages"),
		map[string]string{"message": "Check this receipt"},
		"attachments[]",
		"receipt.txt",
		"text/plain",
		[]byte("Feed purchase 50000"),
	).AssertOK()

	var convID string
	for _, ev := range assistantWAExtractSSEEvents(sendRes.Body) {
		if ev["type"] == "conversation" {
			convID, _ = ev["conversation_id"].(string)
		}
	}
	if convID == "" {
		t.Fatalf("expected conversation ID from multipart send: %s", sendRes.Body)
	}

	// Fetch JSON history to discover the attachment URL.
	histRes := client.ActingAs(&owner).
		GetJSON(middleware.TeamPath(team.Slug, "assistant?conversation_id="+convID)).
		AssertOK()
	var hist struct {
		Messages []struct {
			ID          string `json:"id"`
			Attachments []struct {
				URL string `json:"url"`
			} `json:"attachments"`
		} `json:"messages"`
	}
	if err := json.Unmarshal([]byte(histRes.Body), &hist); err != nil {
		t.Fatalf("decode history: %v", err)
	}
	var attURL string
	for _, m := range hist.Messages {
		if len(m.Attachments) > 0 {
			attURL = m.Attachments[0].URL
			break
		}
	}
	if attURL == "" {
		t.Fatalf("expected attachment URL in history, got: %s", histRes.Body)
	}
	if strings.Contains(attURL, "/_t/") {
		t.Fatalf("attachment URL leaked internal /_t/ prefix: %s", attURL)
	}

	// Owner receives attachment with private, no-store and nosniff headers.
	attRes := client.ActingAs(&owner).Get(attURL).AssertOK()
	if cc := attRes.Header.Get("Cache-Control"); cc != "private, no-store" {
		t.Fatalf("expected Cache-Control private, no-store, got %q", cc)
	}
	if xcto := attRes.Header.Get("X-Content-Type-Options"); xcto != "nosniff" {
		t.Fatalf("expected X-Content-Type-Options nosniff, got %q", xcto)
	}
	if attRes.Body != "Feed purchase 50000" {
		t.Fatalf("unexpected attachment body: %q", attRes.Body)
	}

	// Cross-user attachment request returns 404.
	client.ActingAs(&other).Get(attURL).AssertNotFound()

	// Pause conversation with pending approval state -> sending new message returns 409 Conflict.
	pendingState := `{"agent":"farmwell-assistant","conversation_id":"` + convID + `","messages":[],"pending":[{"call_id":"call_99","tool_name":"RecordExpenseTool","arguments":{"amount":"100.00"},"message":"Record expense?"}],"step_number":1}`
	if _, err := db.Table("agent_conversations").WhereEq("id", convID).Update(client.Context(), db.Values{
		"pending_state": pendingState,
	}); err != nil {
		t.Fatalf("seed pending state: %v", err)
	}

	conflictRes := client.ActingAs(&owner).
		PostJSON(middleware.TeamPath(team.Slug, "assistant/messages"), map[string]any{
			"message":         "Another message while paused",
			"conversation_id": convID,
		})
	if conflictRes.Status != http.StatusConflict {
		t.Fatalf("expected 409 Conflict when approval is pending, got %d: %s", conflictRes.Status, conflictRes.Body)
	}

	// Resolving approvals with a non-owner returns 404.
	client.ActingAs(&other).
		PostJSON(middleware.TeamPath(team.Slug, fmt.Sprintf("assistant/conversations/%s/approvals", convID)), map[string]any{
			"decisions": map[string]any{"call_99": map[string]any{"action": "reject", "reason": "No"}},
		}).
		AssertNotFound()

	// Owner resolves approval via deny -> streams approval_mismatch or completion cleanly.
	aitest.ForAgent(fakeAI, ai.Agent(agents.FarmwellAssistantName),
		aitest.Text("Understood, I cancelled that action."),
	)
	resolveRes := client.ActingAs(&owner).
		PostJSON(middleware.TeamPath(team.Slug, fmt.Sprintf("assistant/conversations/%s/approvals", convID)), map[string]any{
			"decisions": map[string]any{"call_99": map[string]any{"action": "reject", "reason": "Cancelled in test"}},
		}).
		AssertOK()
	if !strings.Contains(resolveRes.Body, "[DONE]") {
		t.Fatalf("expected SSE [DONE] from resolveApprovals, got: %s", resolveRes.Body)
	}

	// Deleting the conversation removes stored attachment from farmwell_private.
	var storedPath string
	msgs, _ := db.Table("agent_conversation_messages").WhereEq("conversation_id", convID).Get[ai.ConversationMessage](client.Context())
	for _, msg := range msgs {
		if msg.Attachments != nil && strings.Contains(*msg.Attachments, "assistant-attachments/") {
			var atts []ai.Attachment
			_ = json.Unmarshal([]byte(*msg.Attachments), &atts)
			if len(atts) > 0 {
				storedPath = atts[0].Path
			}
		}
	}
	client.ActingAs(&owner).
		DeleteJSON(middleware.TeamPath(team.Slug, "assistant/conversations/"+convID)).
		AssertNoContent()
	if storedPath != "" {
		exists, _ := storage.From(client.Context()).Disk(assistant.AttachmentDisk).Exists(client.Context(), storedPath)
		if exists {
			t.Fatalf("expected attachment %s to be deleted with conversation", storedPath)
		}
	}

	_ = ownerMembership
}

func TestAiSummariesLifecycleAndPermissions(t *testing.T) {
	client := assistantWANewClient(t, false)
	owner := client.Create(factories.User)
	investor := client.Create(factories.User)
	member := client.Create(factories.User)
	team, _ := assistantWASeedWorkspace(t, client, "Gamma Farm", "gamma-farm", enums.WorkspacePlanInvestor, owner)

	for _, pair := range []struct {
		u models.User
		r string
	}{
		{investor, enums.TeamRoleInvestor.String()},
		{member, enums.TeamRoleMember.String()},
	} {
		m := models.Membership{TeamID: team.ID, UserID: pair.u.ID, Role: pair.r}
		if err := model.Create(client.Context(), &m); err != nil {
			t.Fatalf("create membership: %v", err)
		}
	}

	farm := models.Farm{TeamID: team.ID, Name: "North Farm", FarmType: "poultry", Status: "active"}
	if err := model.Create(client.Context(), &farm); err != nil {
		t.Fatalf("create farm: %v", err)
	}
	agreement := models.InvestorAgreement{
		TeamID:                        team.ID,
		InvestorID:                    investor.ID,
		FarmID:                        farm.ID,
		Title:                         "Q4 Poultry Agreement",
		Status:                        enums.InvestorAgreementStatusActive.String(),
		Currency:                      "NGN",
		AmountCommittedMinor:          1000000,
		AmountFundedMinor:             500000,
		CapitalRecoveryRule:           "capital_first",
		InvestorProfitSharePercentage: 40,
		FarmProfitSharePercentage:     60,
	}
	if err := model.Create(client.Context(), &agreement); err != nil {
		t.Fatalf("create agreement: %v", err)
	}
	safeSummary := "Fed flock on schedule."
	activity := models.FarmActivity{
		TeamID:              team.ID,
		FarmID:              farm.ID,
		ActivityDate:        date.Today(client.Context()),
		ActivityType:        "feeding",
		Description:         "Morning feeding",
		Status:              "completed",
		InvestorSafeSummary: &safeSummary,
	}
	if err := model.Create(client.Context(), &activity); err != nil {
		t.Fatalf("create activity: %v", err)
	}

	// Member without manage permissions gets 403.
	client.ActingAs(&member).
		Get(middleware.TeamPath(team.Slug, "ai-summaries")).
		AssertForbidden()

	// Owner renders ai-summaries/Index via Inertia.
	assistantWAInertiaGet(client.ActingAs(&owner), middleware.TeamPath(team.Slug, "ai-summaries")).
		AssertOK().
		AssertJSONPath("component", "ai-summaries/Index")

	// Queue generation dispatches GenerateAiSummary.
	queued := queuetest.New(client)
	storeRes := client.ActingAs(&owner).WithoutRedirects().
		Post(middleware.TeamPath(team.Slug, "ai-summaries"), url.Values{
			"type":         {"investor_progress"},
			"agreement_id": {fmt.Sprintf("%d", agreement.ID)},
		})
	storeRes.AssertRedirect(middleware.TeamPath(team.Slug, "ai-summaries"))

	summary, err := model.Query[models.AiSummary]().
		WhereEq("team_id", team.ID).
		WhereEq("investor_agreement_id", agreement.ID).
		First(client.Context())
	if err != nil {
		t.Fatalf("find queued summary: %v", err)
	}
	queued.AssertPushed(func(job queuetest.Job[jobs.GenerateAiSummary]) bool {
		return job.Job.SummaryID == summary.ID
	})

	// Seed summary as a current draft ready for review & publish.
	gc := db.NewJSON(map[string]any{
		"team_id":             team.ID,
		"investor_id":         investor.ID,
		"farm_id":             farm.ID,
		"production_cycle_id": nil,
	})
	snap := db.NewJSON([]map[string]any{
		{
			"id":      activity.ID,
			"date":    activity.ActivityDate.String(),
			"type":    activity.ActivityType,
			"status":  activity.Status,
			"summary": safeSummary,
		},
	})
	if err := model.Update(client.Context(), &summary, db.Values{
		"status":             "draft",
		"generated_text":     "Draft investor update.",
		"generation_context": &gc,
		"source_snapshot":    &snap,
	}); err != nil {
		t.Fatalf("update summary to draft: %v", err)
	}

	// Approve draft.
	client.ActingAs(&owner).WithoutRedirects().
		Patch(middleware.TeamPath(team.Slug, fmt.Sprintf("ai-summaries/%d", summary.ID)), url.Values{
			"action":     {"approve"},
			"final_text": {"Approved investor progress update."},
		}).
		AssertRedirect(middleware.TeamPath(team.Slug, "ai-summaries"))

	client.Refresh(&summary)
	if summary.Status != "approved" {
		t.Fatalf("expected approved status, got %q", summary.Status)
	}

	// Publish approved current summary.
	client.ActingAs(&owner).WithoutRedirects().
		Patch(middleware.TeamPath(team.Slug, fmt.Sprintf("ai-summaries/%d/publish", summary.ID)), url.Values{}).
		AssertRedirect(middleware.TeamPath(team.Slug, "ai-summaries"))

	client.Refresh(&summary)
	if summary.Status != "published" || summary.PublishedAt == nil {
		t.Fatalf("expected published summary, got status=%q", summary.Status)
	}

	// Withdraw reverts published -> approved.
	client.ActingAs(&owner).WithoutRedirects().
		Patch(middleware.TeamPath(team.Slug, fmt.Sprintf("ai-summaries/%d/withdraw", summary.ID)), url.Values{}).
		AssertRedirect(middleware.TeamPath(team.Slug, "ai-summaries"))

	client.Refresh(&summary)
	if summary.Status != "approved" || summary.PublishedAt != nil {
		t.Fatalf("expected withdrawn summary back in approved status, got %q", summary.Status)
	}
}

func TestWhatsappWebhookVerificationHmacAndDeduplication(t *testing.T) {
	// Disabled returns 404 for both GET and POST.
	disabledClient := assistantWANewClient(t, false)
	disabledClient.Get("/webhooks/whatsapp?hub.mode=subscribe&hub.verify_token=" + assistantWATestVerifyToken + "&hub.challenge=123").
		AssertNotFound()
	disabledClient.PostBody("/webhooks/whatsapp", "application/json", []byte(`{}`)).
		AssertNotFound()

	// Enabled client.
	client := assistantWANewClient(t, true)
	queued := queuetest.New(client)

	// GET challenge with bad token -> 403.
	client.Get("/webhooks/whatsapp?hub.mode=subscribe&hub.verify_token=wrong&hub.challenge=abc").
		AssertForbidden()

	// GET challenge with valid token (both Meta dotted and underscored query params) -> 200 plain text.
	verifyRes := client.Get("/webhooks/whatsapp?hub.mode=subscribe&hub.verify_token=" + assistantWATestVerifyToken + "&hub.challenge=challenge-42").
		AssertOK()
	if verifyRes.Body != "challenge-42" {
		t.Fatalf("expected challenge-42, got %q", verifyRes.Body)
	}
	verifyRes2 := client.Get("/webhooks/whatsapp?hub_mode=subscribe&hub_verify_token=" + assistantWATestVerifyToken + "&hub_challenge=challenge-99").
		AssertOK()
	if verifyRes2.Body != "challenge-99" {
		t.Fatalf("expected challenge-99, got %q", verifyRes2.Body)
	}

	payload := []byte(`{"entry":[{"changes":[{"field":"messages","value":{"metadata":{"phone_number_id":"1234567890"},"messages":[{"id":"wamid.abc123","from":"2348012345678","type":"text","text":{"body":"Hello Farmwell"}}]}}]}]}`)

	// POST without CSRF token but bad HMAC signature -> 403.
	client.
		WithHeader("X-Hub-Signature-256", "sha256=deadbeef").
		PostBody("/webhooks/whatsapp", "application/json", payload).
		AssertForbidden()

	// POST with valid HMAC signature (no CSRF token required via Routes.Bare!) -> 200 + queued once.
	sig := assistantWASignBody(payload, assistantWATestAppSecret)
	firstRes := client.
		WithHeader("X-Hub-Signature-256", sig).
		PostBody("/webhooks/whatsapp", "application/json", payload).
		AssertOK()
	if firstRes.Header.Get(middleware.WakeQueueHeader) != "1" {
		t.Fatalf("expected %s: 1 header on dispatch, got %q", middleware.WakeQueueHeader, firstRes.Header.Get(middleware.WakeQueueHeader))
	}

	// Duplicate wamid -> 200 but ignored (still only 1 event & 1 dispatched job).
	client.
		WithHeader("X-Hub-Signature-256", sig).
		PostBody("/webhooks/whatsapp", "application/json", payload).
		AssertOK()

	client.AssertDatabaseCount("whatsapp_inbound_events", 1)
	queued.AssertPushedTimes[jobs.ProcessWhatsappAssistantMessage](1)
	queued.AssertPushed(func(job queuetest.Job[jobs.ProcessWhatsappAssistantMessage]) bool {
		return job.Job.Payload["id"] == "wamid.abc123"
	})
}

func TestProcessWhatsappAssistantMessageLinkSwitchAgentAndInteractive(t *testing.T) {
	client := assistantWANewClient(t, true)
	owner := client.Create(factories.User)
	teamA, _ := assistantWASeedWorkspace(t, client, "Savanna Farm", "savanna-farm", enums.WorkspacePlanInvestor, owner)
	teamB, _ := assistantWASeedWorkspace(t, client, "Riverbend Farm", "riverbend-farm", enums.WorkspacePlanPro, owner)

	var sentPayloads []map[string]any
	fakeHTTP := httpclienttest.New(client).Respond(
		"https://graph.facebook.com/*",
		httpclienttest.AnswerFunc(func(req *httpclienttest.Request) httpclienttest.Answer {
			if strings.HasSuffix(req.URL, "/messages") {
				var body map[string]any
				if json.Unmarshal(req.Body, &body) == nil {
					sentPayloads = append(sentPayloads, body)
				}
				return httpclienttest.JSON(map[string]any{"messages": []map[string]string{{"id": "wamid.out"}}})
			}
			return httpclienttest.JSON(map[string]any{
				"url":       "https://lookaside.fbsbx.com/wa-media/receipt.txt",
				"mime_type": "text/plain",
				"file_size": 12,
			})
		}),
	)
	fakeHTTP.Respond("https://lookaside.fbsbx.com/*", httpclienttest.Text("feed receipt").WithHeader("Content-Type", "text/plain"))

	// Seed a valid 6-digit link code.
	rawCode := "482913"
	hashBytes := sha256.Sum256([]byte(rawCode))
	linkCode := models.WhatsappAssistantLinkCode{
		UserID:    owner.ID,
		TeamID:    &teamA.ID,
		CodeHash:  hex.EncodeToString(hashBytes[:]),
		ExpiresAt: date.Now(client.Context()).UTC().Add(10 * time.Minute),
	}
	if err := model.Create(client.Context(), &linkCode); err != nil {
		t.Fatalf("create link code: %v", err)
	}

	linkEvent := models.WhatsappInboundEvent{
		Wamid:       "wamid.link1",
		WaID:        "2348011112222",
		MessageType: "text",
		Status:      "queued",
	}
	if err := model.Create(client.Context(), &linkEvent); err != nil {
		t.Fatalf("create link event: %v", err)
	}

	client.Attempt(jobs.ProcessWhatsappAssistantMessage{
		EventID: linkEvent.ID,
		Payload: map[string]any{
			"id":   "wamid.link1",
			"from": "2348011112222",
			"type": "text",
			"text": map[string]any{"body": "LINK " + rawCode},
		},
	}).AssertSucceeded()

	client.AssertDatabaseHas("whatsapp_assistant_sessions", db.Values{
		"wa_id":   "2348011112222",
		"user_id": owner.ID,
		"team_id": teamA.ID,
	})
	client.Refresh(&linkCode)
	if linkCode.UsedAt == nil {
		t.Fatalf("expected link code used_at to be set")
	}

	// Turn 1: agent reply with aitest + interactive follow-up buttons.
	fakeAI := aitest.New(client).PreventStrayPrompts()
	assistantWAFakeClassification(client)
	aitest.ForAgent(fakeAI, ai.Agent(agents.FarmwellAssistantName),
		aitest.Text("Here is **Savanna Farm** status."),
	)
	aitest.ForAgent(fakeAI, ai.Agent(agents.SuggestAssistantFollowUpsName),
		aitest.Structured(agents.FollowUpSuggestions{
			Suggestions: []string{"Recent expenses", "Open tasks"},
		}),
	)

	turnEvent := models.WhatsappInboundEvent{
		Wamid:       "wamid.turn1",
		WaID:        "2348011112222",
		MessageType: "text",
		Status:      "queued",
	}
	if err := model.Create(client.Context(), &turnEvent); err != nil {
		t.Fatalf("create turn event: %v", err)
	}

	client.Attempt(jobs.ProcessWhatsappAssistantMessage{
		EventID: turnEvent.ID,
		Payload: map[string]any{
			"id":   "wamid.turn1",
			"from": "2348011112222",
			"type": "text",
			"text": map[string]any{"body": "Status check"},
		},
	}).AssertSucceeded()

	var gotInteractiveButtons bool
	for _, p := range sentPayloads {
		if p["type"] == "interactive" {
			inter, _ := p["interactive"].(map[string]any)
			body, _ := inter["body"].(map[string]any)
			if text, _ := body["text"].(string); strings.Contains(text, "*Savanna Farm*") {
				gotInteractiveButtons = true
			}
		}
	}
	if !gotInteractiveButtons {
		t.Fatalf("expected interactive reply buttons with formatted *Savanna Farm*, got: %+v", sentPayloads)
	}

	// Verify /switch saves teamA conversation into workspace_conversations and switches to teamB.
	switchEvent := models.WhatsappInboundEvent{
		Wamid:       "wamid.switch1",
		WaID:        "2348011112222",
		MessageType: "interactive",
		Status:      "queued",
	}
	if err := model.Create(client.Context(), &switchEvent); err != nil {
		t.Fatalf("create switch event: %v", err)
	}

	client.Attempt(jobs.ProcessWhatsappAssistantMessage{
		EventID: switchEvent.ID,
		Payload: map[string]any{
			"id":   "wamid.switch1",
			"from": "2348011112222",
			"type": "interactive",
			"interactive": map[string]any{
				"button_reply": map[string]any{"id": fmt.Sprintf("wa_switch:%d", teamB.ID), "title": "Riverbend Farm"},
			},
		},
	}).AssertSucceeded()

	session, err := model.Query[models.WhatsappAssistantSession]().WhereEq("wa_id", "2348011112222").First(client.Context())
	if err != nil {
		t.Fatalf("find session: %v", err)
	}
	if session.TeamID == nil || *session.TeamID != teamB.ID {
		t.Fatalf("expected session switched to teamB (%d), got %v", teamB.ID, session.TeamID)
	}
	if saved := session.ConversationIDForTeam(teamA.ID); saved == "" {
		t.Fatalf("expected teamA conversation preserved in workspace_conversations, got %+v", session.WorkspaceConversations)
	}

	// Verify inbound document media downloads via WhatsApp Cloud and invokes agent.
	mediaEvent := models.WhatsappInboundEvent{
		Wamid:       "wamid.media1",
		WaID:        "2348011112222",
		MessageType: "document",
		Status:      "queued",
	}
	if err := model.Create(client.Context(), &mediaEvent); err != nil {
		t.Fatalf("create media event: %v", err)
	}
	aitest.ForAgent(fakeAI, ai.Agent(agents.FarmwellAssistantName),
		aitest.Text("Read your document."),
	)
	aitest.ForAgent(fakeAI, ai.Agent(agents.SuggestAssistantFollowUpsName),
		aitest.Structured(agents.FollowUpSuggestions{Suggestions: []string{}}),
	)

	client.Attempt(jobs.ProcessWhatsappAssistantMessage{
		EventID: mediaEvent.ID,
		Payload: map[string]any{
			"id":   "wamid.media1",
			"from": "2348011112222",
			"type": "document",
			"document": map[string]any{
				"id":       "media-123",
				"filename": "receipt.txt",
				"caption":  "Log this",
			},
		},
	}).AssertSucceeded()

	fakeHTTP.AssertSent(func(req *httpclienttest.Request) bool {
		return strings.Contains(req.URL, "media-123")
	})

	_ = services.WhatsAppDefaultAPIVersion
	_ = time.Second
}

func TestAssistantHistoryMergesMultiStepToolRowsAndSuggestionsRespectInputForms(t *testing.T) {
	client := assistantWANewClient(t, false)
	owner := client.Create(factories.User)
	team, ownerMembership := assistantWASeedWorkspace(t, client, "Echo Farm", "echo-farm", enums.WorkspacePlanInvestor, owner)

	convOwner := assistant.OwnerForMembership(ownerMembership)
	convID := "01950000-0000-7000-8000-000000000101"
	now := time.Now().UTC().Add(-time.Minute)
	if err := db.Table("agent_conversations").Insert(client.Context(), db.Values{
		"id":         convID,
		"user_id":    convOwner.UserID,
		"agent":      agents.FarmwellAssistantName,
		"title":      "Multi-step test",
		"created_at": now,
		"updated_at": now,
	}); err != nil {
		t.Fatalf("insert conversation: %v", err)
	}

	insertMsg := func(offset time.Duration, id, role, content string, toolCalls, toolResults any) {
		t.Helper()
		ts := now.Add(offset)
		if err := db.Table("agent_conversation_messages").Insert(client.Context(), db.Values{
			"id":              id,
			"conversation_id": convID,
			"user_id":         convOwner.UserID,
			"agent":           agents.FarmwellAssistantName,
			"role":            role,
			"status":          "completed",
			"content":         content,
			"parts":           "[]",
			"tool_calls":      toolCalls,
			"tool_results":    toolResults,
			"created_at":      ts,
			"updated_at":      ts,
		}); err != nil {
			t.Fatalf("insert message %s: %v", id, err)
		}
	}

	// Turn 1: user -> assistant(tool_call) -> tool(tool_result) -> assistant(empty failed) -> assistant(final text).
	insertMsg(1*time.Second, "01950000-0000-7000-8000-000000000201", "user", "Any pending approvals?", nil, nil)
	insertMsg(2*time.Second, "01950000-0000-7000-8000-000000000202", "assistant", "", `[{"id":"call_approvals","name":"ListPendingApprovalsTool","arguments":{}}]`, nil)
	insertMsg(3*time.Second, "01950000-0000-7000-8000-000000000203", "tool", "", nil, `[{"call_id":"call_approvals","name":"ListPendingApprovalsTool","output":{"items":[]},"is_error":false}]`)
	insertMsg(4*time.Second, "01950000-0000-7000-8000-000000000204", "assistant", "   ", nil, nil)
	insertMsg(5*time.Second, "01950000-0000-7000-8000-000000000205", "assistant", "There are no pending approvals.", nil, nil)

	// Turn 2: user -> assistant(AskUserInputTool) -> tool(input_form) -> assistant(intro text).
	insertMsg(6*time.Second, "01950000-0000-7000-8000-000000000206", "user", "Record an expense", nil, nil)
	insertMsg(7*time.Second, "01950000-0000-7000-8000-000000000207", "assistant", "", `[{"id":"call_form","name":"AskUserInputTool","arguments":{}}]`, nil)
	insertMsg(8*time.Second, "01950000-0000-7000-8000-000000000208", "tool", "", nil, `[{"call_id":"call_form","name":"AskUserInputTool","output":{"ui_type":"input_form","title":"Expense details","fields":[{"name":"amount","label":"Amount","type":"currency","required":true}]},"is_error":false}]`)
	insertMsg(9*time.Second, "01950000-0000-7000-8000-000000000209", "assistant", "Please complete the form below.", nil, nil)

	histRes := client.ActingAs(&owner).
		GetJSON(middleware.TeamPath(team.Slug, "assistant?conversation_id="+convID)).
		AssertOK()

	var hist struct {
		Messages []struct {
			ID        string `json:"id"`
			Role      string `json:"role"`
			Content   string `json:"content"`
			ToolCalls []struct {
				ID         string `json:"id"`
				Name       string `json:"name"`
				Successful bool   `json:"successful"`
				Answered   bool   `json:"answered"`
			} `json:"tool_calls"`
			InputForm map[string]any `json:"input_form"`
		} `json:"messages"`
		FollowUpSuggestions []string `json:"followUpSuggestions"`
	}
	if err := json.Unmarshal([]byte(histRes.Body), &hist); err != nil {
		t.Fatalf("decode history: %v", err)
	}
	if len(hist.Messages) != 4 {
		t.Fatalf("expected 4 merged messages (user, assistant, user, assistant), got %d: %s", len(hist.Messages), histRes.Body)
	}

	turn1Reply := hist.Messages[1]
	if turn1Reply.Role != "assistant" || turn1Reply.Content != "There are no pending approvals." {
		t.Fatalf("unexpected turn1 reply: %#v", turn1Reply)
	}
	if len(turn1Reply.ToolCalls) != 1 || turn1Reply.ToolCalls[0].ID != "call_approvals" || !turn1Reply.ToolCalls[0].Answered || !turn1Reply.ToolCalls[0].Successful {
		t.Fatalf("expected answered successful ListPendingApprovalsTool badge, got %#v", turn1Reply.ToolCalls)
	}

	turn2Reply := hist.Messages[3]
	if turn2Reply.Role != "assistant" || turn2Reply.Content != "Please complete the form below." {
		t.Fatalf("unexpected turn2 reply: %#v", turn2Reply)
	}
	if len(turn2Reply.ToolCalls) != 0 {
		t.Fatalf("expected AskUserInputTool hidden from visible tool_calls, got %#v", turn2Reply.ToolCalls)
	}
	if turn2Reply.InputForm == nil || turn2Reply.InputForm["ui_type"] != "input_form" {
		t.Fatalf("expected hydrated input_form from separate tool row, got %#v", turn2Reply.InputForm)
	}
	if len(hist.FollowUpSuggestions) != 0 {
		t.Fatalf("expected empty followUpSuggestions when input form is active, got %#v", hist.FollowUpSuggestions)
	}

	// Suggestions endpoint must also return [] when trailing RoleTool row holds an active input form.
	sugRes := client.ActingAs(&owner).
		GetJSON(middleware.TeamPath(team.Slug, fmt.Sprintf("assistant/conversations/%s/suggestions", convID))).
		AssertOK()
	var sugBody struct {
		Suggestions []string `json:"suggestions"`
	}
	if err := json.Unmarshal([]byte(sugRes.Body), &sugBody); err != nil {
		t.Fatalf("decode suggestions: %v", err)
	}
	if len(sugBody.Suggestions) != 0 {
		t.Fatalf("expected 0 suggestions when AskUserInputTool form is active in RoleTool row, got %#v", sugBody.Suggestions)
	}
}

func TestAssistantSuggestionsRegeneratesEmptyCacheAndUsesOverriddenFastModel(t *testing.T) {
	client := assistantWANewClient(t, false)
	owner := client.Create(factories.User)
	team, ownerMembership := assistantWASeedWorkspace(t, client, "Foxtrot Farm", "foxtrot-farm", enums.WorkspacePlanInvestor, owner)

	convOwner := assistant.OwnerForMembership(ownerMembership)
	convID := "01950000-0000-7000-8000-000000000301"
	now := time.Now().UTC().Add(-time.Minute)
	if err := db.Table("agent_conversations").Insert(client.Context(), db.Values{
		"id":         convID,
		"user_id":    convOwner.UserID,
		"agent":      agents.FarmwellAssistantName,
		"title":      "Follow-up suggestions regression",
		"created_at": now,
		"updated_at": now,
	}); err != nil {
		t.Fatalf("insert conversation: %v", err)
	}

	userMsgID := "01950000-0000-7000-8000-000000000302"
	assistantMsgID := "01950000-0000-7000-8000-000000000303"
	if err := db.Table("agent_conversation_messages").Insert(client.Context(), db.Values{
		"id":              userMsgID,
		"conversation_id": convID,
		"user_id":         convOwner.UserID,
		"agent":           agents.FarmwellAssistantName,
		"role":            "user",
		"status":          "completed",
		"content":         "Any pending approvals?",
		"parts":           "[]",
		"created_at":      now.Add(1 * time.Second),
		"updated_at":      now.Add(1 * time.Second),
	}); err != nil {
		t.Fatalf("insert user message: %v", err)
	}
	if err := db.Table("agent_conversation_messages").Insert(client.Context(), db.Values{
		"id":              assistantMsgID,
		"conversation_id": convID,
		"user_id":         convOwner.UserID,
		"agent":           agents.FarmwellAssistantName,
		"role":            "assistant",
		"status":          "completed",
		"content":         "No pending approvals right now.",
		"parts":           "[]",
		"meta":            "{}",
		"created_at":      now.Add(2 * time.Second),
		"updated_at":      now.Add(2 * time.Second),
	}); err != nil {
		t.Fatalf("insert assistant message: %v", err)
	}

	// Empty generated suggestions must NOT be cached in message meta.
	fakeAI := aitest.New(client).PreventStrayPrompts()
	returnEmpty := true
	var calls int
	var seenProvider, seenModel string
	fakeAI.RespondFunc(func(req aitest.RecordedRequest) (aitest.Reply, error) {
		calls++
		seenProvider = req.Provider
		seenModel = string(req.Request.Model)
		if returnEmpty {
			return aitest.Structured(agents.FollowUpSuggestions{Suggestions: []string{}}), nil
		}
		return aitest.Structured(agents.FollowUpSuggestions{
			Suggestions: []string{"Review open tasks", "Log an expense"},
		}), nil
	})
	emptyRes := client.ActingAs(&owner).
		GetJSON(middleware.TeamPath(team.Slug, fmt.Sprintf("assistant/conversations/%s/suggestions", convID))).
		AssertOK()
	var sugBody struct {
		Suggestions []string `json:"suggestions"`
	}
	if err := json.Unmarshal([]byte(emptyRes.Body), &sugBody); err != nil {
		t.Fatalf("decode empty suggestions: %v", err)
	}
	if len(sugBody.Suggestions) != 0 || calls != 1 {
		t.Fatalf("expected 0 suggestions and 1 call, got calls=%d suggestions=%#v", calls, sugBody.Suggestions)
	}
	msgRow, err := db.Table("agent_conversation_messages").WhereEq("id", assistantMsgID).First[ai.ConversationMessage](client.Context())
	if err != nil {
		t.Fatalf("load assistant message: %v", err)
	}
	if msgRow.Meta != nil && strings.Contains(*msgRow.Meta, "suggestions") {
		t.Fatalf("expected empty suggestions not to be cached in meta, got %q", *msgRow.Meta)
	}

	// Seed an empty cached suggestions list and an active platform AI override.
	if _, err := db.Table("agent_conversation_messages").WhereEq("id", assistantMsgID).Update(client.Context(), db.Values{
		"meta": `{"suggestions":[]}`,
	}); err != nil {
		t.Fatalf("seed empty cached suggestions: %v", err)
	}
	if _, err := aiactions.SavePlatformAISettings(client.Context(), aiactions.SavePlatformAISettingsInput{
		DefaultProvider:        "gemini",
		AssistantModel:         "gemini-4-helium",
		AssistantFastModel:     "gemini-3.1-flash-lite",
		SummaryModel:           "gemini-4-helium",
		ClassificationEnabled:  true,
		ClassificationProvider: "gemini",
		ClassificationModel:    "gemini-decision-1",
	}, &owner.ID); err != nil {
		t.Fatalf("save platform_ai_settings: %v", err)
	}

	returnEmpty = false
	regenRes := client.ActingAs(&owner).
		GetJSON(middleware.TeamPath(team.Slug, fmt.Sprintf("assistant/conversations/%s/suggestions", convID))).
		AssertOK()
	if err := json.Unmarshal([]byte(regenRes.Body), &sugBody); err != nil {
		t.Fatalf("decode regenerated suggestions: %v", err)
	}
	if len(sugBody.Suggestions) != 2 || sugBody.Suggestions[0] != "Review open tasks" {
		t.Fatalf("expected regenerated suggestions, got %#v", sugBody.Suggestions)
	}
	if calls != 2 {
		t.Fatalf("expected empty cached suggestions to trigger regeneration (calls=2), got %d", calls)
	}
	if seenProvider != "gemini" || seenModel != "gemini-3.1-flash-lite" {
		t.Fatalf("expected SuggestAssistantFollowUps to use gemini/gemini-3.1-flash-lite override, got %s/%s", seenProvider, seenModel)
	}

	// Non-empty suggestions are now cached and returned without another model call.
	cachedRes := client.ActingAs(&owner).
		GetJSON(middleware.TeamPath(team.Slug, fmt.Sprintf("assistant/conversations/%s/suggestions", convID))).
		AssertOK()
	if err := json.Unmarshal([]byte(cachedRes.Body), &sugBody); err != nil {
		t.Fatalf("decode cached suggestions: %v", err)
	}
	if len(sugBody.Suggestions) != 2 || calls != 2 {
		t.Fatalf("expected cached suggestions without extra call (calls=%d), got %#v", calls, sugBody.Suggestions)
	}
}

func TestAssistantConversationsPaginationSearchAndRename(t *testing.T) {
	client := assistantWANewClient(t, false)
	owner := client.Create(factories.User)
	other := client.Create(factories.User)
	team, ownerMembership := assistantWASeedWorkspace(t, client, "Alpha Farm", "alpha-farm", enums.WorkspacePlanInvestor, owner)

	otherMembership := models.Membership{
		TeamID: team.ID,
		UserID: other.ID,
		Role:   enums.TeamRoleMember.String(),
	}
	if err := model.Create(client.Context(), &otherMembership); err != nil {
		t.Fatalf("create other membership: %v", err)
	}

	starterTeam, _ := assistantWASeedWorkspace(t, client, "Starter Farm", "starter-farm", enums.WorkspacePlanStarter, owner)
	assistantWASeedStarterQuotaExhausted(t, client, starterTeam, owner)

	// Unauthenticated requests are rejected; starter plan keeps history readable at quota limit while blocking new prompts.
	client.GetJSON(middleware.TeamPath(team.Slug, "assistant/conversations")).AssertUnauthorized()
	client.ActingAs(&owner).GetJSON(middleware.TeamPath(starterTeam.Slug, "assistant/conversations")).AssertOK()
	client.ActingAs(&owner).PostJSON(middleware.TeamPath(starterTeam.Slug, "assistant/messages"), map[string]any{
		"message": "Blocked after monthly quota",
	}).AssertForbidden()

	ownerUserID := assistant.OwnerForMembership(ownerMembership).UserID
	otherUserID := assistant.OwnerForMembership(otherMembership).UserID
	baseTime := date.Now(client.Context()).UTC().Truncate(time.Second)

	seedConversation := func(id, userID, title string, updatedAt time.Time) {
		t.Helper()
		if err := db.Table("agent_conversations").Insert(client.Context(), db.Values{
			"id":         id,
			"user_id":    userID,
			"agent":      agents.FarmwellAssistantName,
			"title":      title,
			"created_at": updatedAt,
			"updated_at": updatedAt,
		}); err != nil {
			t.Fatalf("insert conversation %s: %v", id, err)
		}
	}

	var firstID string
	var oldestID string
	var percentID string
	for i := range 25 {
		id := string(ai.NewConversationID())
		updatedAt := baseTime.Add(-time.Duration(i) * time.Minute)
		title := fmt.Sprintf("Farm update #%02d", i+1)
		if i == 0 {
			firstID = id
		}
		if i == 22 {
			title = "Feed discount 50% review"
			percentID = id
		}
		if i == 24 {
			oldestID = id
		}
		seedConversation(id, ownerUserID, title, updatedAt)
	}

	otherConvID := string(ai.NewConversationID())
	seedConversation(otherConvID, otherUserID, "Feed discount 50% secret", baseTime.Add(time.Minute))

	// GET /{slug}/assistant returns first 20 conversations and hasMoreConversations=true.
	var indexPayload struct {
		Conversations []struct {
			ID        string  `json:"id"`
			Title     string  `json:"title"`
			UpdatedAt *string `json:"updated_at"`
		} `json:"conversations"`
		HasMoreConversations bool `json:"hasMoreConversations"`
	}
	indexRes := client.ActingAs(&owner).
		GetJSON(middleware.TeamPath(team.Slug, "assistant")).
		AssertOK()
	if err := json.Unmarshal([]byte(indexRes.Body), &indexPayload); err != nil {
		t.Fatalf("decode index payload: %v", err)
	}
	if len(indexPayload.Conversations) != assistant.DefaultConversationsPerPage || !indexPayload.HasMoreConversations {
		t.Fatalf("expected %d conversations with hasMoreConversations=true, got %d (hasMore=%v)", assistant.DefaultConversationsPerPage, len(indexPayload.Conversations), indexPayload.HasMoreConversations)
	}
	if indexPayload.Conversations[0].ID != firstID {
		t.Fatalf("expected newest conversation %s first, got %s", firstID, indexPayload.Conversations[0].ID)
	}

	seen := map[string]bool{}
	for _, conv := range indexPayload.Conversations {
		if conv.ID == otherConvID {
			t.Fatalf("leaked other member's conversation %s", otherConvID)
		}
		seen[conv.ID] = true
	}

	// Second page returns remaining 5 conversations with hasMore=false and no overlap.
	var pagePayload struct {
		Conversations []struct {
			ID        string  `json:"id"`
			Title     string  `json:"title"`
			UpdatedAt *string `json:"updated_at"`
		} `json:"conversations"`
		HasMore bool `json:"hasMore"`
	}
	page2Res := client.ActingAs(&owner).
		GetJSON(middleware.TeamPath(team.Slug, "assistant/conversations?offset=20&limit=20")).
		AssertOK()
	if err := json.Unmarshal([]byte(page2Res.Body), &pagePayload); err != nil {
		t.Fatalf("decode page 2 payload: %v", err)
	}
	if len(pagePayload.Conversations) != 5 || pagePayload.HasMore {
		t.Fatalf("expected 5 conversations with hasMore=false on page 2, got %d (hasMore=%v)", len(pagePayload.Conversations), pagePayload.HasMore)
	}
	for _, conv := range pagePayload.Conversations {
		if seen[conv.ID] {
			t.Fatalf("duplicate conversation %s across pages", conv.ID)
		}
		if conv.ID == otherConvID {
			t.Fatalf("leaked other member's conversation %s on page 2", otherConvID)
		}
	}
	if pagePayload.Conversations[len(pagePayload.Conversations)-1].ID != oldestID {
		t.Fatalf("expected oldest conversation %s last, got %s", oldestID, pagePayload.Conversations[len(pagePayload.Conversations)-1].ID)
	}

	// Negative offset and oversized limit clamp safely.
	clampRes := client.ActingAs(&owner).
		GetJSON(middleware.TeamPath(team.Slug, "assistant/conversations?offset=-5&limit=999")).
		AssertOK()
	if err := json.Unmarshal([]byte(clampRes.Body), &pagePayload); err != nil {
		t.Fatalf("decode clamped payload: %v", err)
	}
	if len(pagePayload.Conversations) != 25 || pagePayload.HasMore {
		t.Fatalf("expected clamped limit to return all 25 conversations with hasMore=false, got %d (hasMore=%v)", len(pagePayload.Conversations), pagePayload.HasMore)
	}

	// Search escapes literal '%' and enforces owner isolation.
	searchRes := client.ActingAs(&owner).
		GetJSON(middleware.TeamPath(team.Slug, "assistant/conversations?q="+url.QueryEscape("50%"))).
		AssertOK()
	if err := json.Unmarshal([]byte(searchRes.Body), &pagePayload); err != nil {
		t.Fatalf("decode search payload: %v", err)
	}
	if len(pagePayload.Conversations) != 1 || pagePayload.Conversations[0].ID != percentID {
		t.Fatalf("expected only %s for literal 50%% search, got %#v", percentID, pagePayload.Conversations)
	}

	// Rename validation: blank/whitespace title and >120 rune title fail with 422.
	client.ActingAs(&owner).
		PatchJSON(middleware.TeamPath(team.Slug, "assistant/conversations/"+percentID), map[string]any{
			"title": "   \t\n  ",
		}).
		AssertStatus(http.StatusUnprocessableEntity)

	client.ActingAs(&owner).
		PatchJSON(middleware.TeamPath(team.Slug, "assistant/conversations/"+percentID), map[string]any{
			"title": strings.Repeat("a", assistant.MaxConversationTitleLength+1),
		}).
		AssertStatus(http.StatusUnprocessableEntity)

	// Cross-user rename returns 404.
	client.ActingAs(&other).
		PatchJSON(middleware.TeamPath(team.Slug, "assistant/conversations/"+percentID), map[string]any{
			"title": "Stolen title",
		}).
		AssertNotFound()

	beforeRename, err := ai.Conversations().Find(client.Context(), ai.ConversationID(percentID), assistant.OwnerForMembership(ownerMembership))
	if err != nil {
		t.Fatalf("load conversation before rename: %v", err)
	}

	// Valid rename collapses whitespace and preserves updated_at unchanged.
	var renamePayload struct {
		Conversation struct {
			ID        string  `json:"id"`
			Title     string  `json:"title"`
			UpdatedAt *string `json:"updated_at"`
		} `json:"conversation"`
	}
	renameRes := client.ActingAs(&owner).
		PatchJSON(middleware.TeamPath(team.Slug, "assistant/conversations/"+percentID), map[string]any{
			"title": "  Renamed   feed\n\treview  ",
		}).
		AssertOK()
	if err := json.Unmarshal([]byte(renameRes.Body), &renamePayload); err != nil {
		t.Fatalf("decode rename payload: %v", err)
	}
	if renamePayload.Conversation.Title != "Renamed feed review" {
		t.Fatalf("expected collapsed title, got %q", renamePayload.Conversation.Title)
	}

	afterRename, err := ai.Conversations().Find(client.Context(), ai.ConversationID(percentID), assistant.OwnerForMembership(ownerMembership))
	if err != nil {
		t.Fatalf("load conversation after rename: %v", err)
	}
	if afterRename.Title != "Renamed feed review" {
		t.Fatalf("expected persisted title, got %q", afterRename.Title)
	}
	if !afterRename.UpdatedAt.Equal(beforeRename.UpdatedAt) {
		t.Fatalf("expected updated_at preserved (%s), got %s", beforeRename.UpdatedAt, afterRename.UpdatedAt)
	}

	// Repeating the same title is idempotent.
	client.ActingAs(&owner).
		PatchJSON(middleware.TeamPath(team.Slug, "assistant/conversations/"+percentID), map[string]any{
			"title": "Renamed feed review",
		}).
		AssertOK()
}

func TestAssistantWorkspaceReferenceParsing(t *testing.T) {
	client := assistantWANewClient(t, false)
	owner := client.Create(factories.User)
	team, _ := assistantWASeedWorkspace(t, client, "Alpha Farm", "alpha-farm", enums.WorkspacePlanInvestor, owner)
	_, _ = assistantWASeedWorkspace(t, client, "Organic Acres Farm", "organic-acres-farm", enums.WorkspacePlanInvestor, owner)
	_, _ = assistantWASeedWorkspace(t, client, "Limits Holdings", "limits-holdings", enums.WorkspacePlanInvestor, owner)

	fakeAI := aitest.New(client).PreventStrayPrompts()
	assistantWAFakeClassification(client)
	aitest.ForAgent(fakeAI, ai.Agent(agents.FarmwellAssistantName),
		aitest.Text("OK"),
	)
	aitest.ForAgent(fakeAI, ai.Agent(agents.SuggestAssistantFollowUpsName),
		aitest.Structured(agents.FollowUpSuggestions{
			Suggestions: []string{"Show open tasks"},
		}),
	)

	// Generic farm phrase must NOT be intercepted as an unmatched workspace notice.
	genericRes := client.ActingAs(&owner).
		PostJSON(middleware.TeamPath(team.Slug, "assistant/messages"), map[string]any{
			"message": "For a UI display check only (do not record or modify any farm data), reply with OK.",
		}).
		AssertOK()
	if strings.Contains(genericRes.Body, `"workspace_notice"`) || strings.Contains(genericRes.Body, `"unmatched"`) {
		t.Fatalf("expected generic farm phrase to reach assistant, got: %s", genericRes.Body)
	}
	if !strings.Contains(genericRes.Body, "[DONE]") {
		t.Fatalf("expected SSE [DONE] sentinel for generic farm phrase, got: %s", genericRes.Body)
	}

	// Generic organic farm phrase must NOT route via partial match to Organic Acres Farm.
	aitest.ForAgent(fakeAI, ai.Agent(agents.FarmwellAssistantName),
		aitest.Text("Rotate crops and compost regularly."),
	)
	aitest.ForAgent(fakeAI, ai.Agent(agents.SuggestAssistantFollowUpsName),
		aitest.Structured(agents.FollowUpSuggestions{
			Suggestions: []string{"Show open tasks"},
		}),
	)
	organicGenericRes := client.ActingAs(&owner).
		PostJSON(middleware.TeamPath(team.Slug, "assistant/messages"), map[string]any{
			"message": "How do I improve my organic farm practices?",
		}).
		AssertOK()
	if strings.Contains(organicGenericRes.Body, `"workspace_notice"`) ||
		strings.Contains(organicGenericRes.Body, `"unmatched"`) ||
		strings.Contains(organicGenericRes.Body, `"switched"`) {
		t.Fatalf("expected generic organic farm phrase to stay in current workspace, got: %s", organicGenericRes.Body)
	}
	if !strings.Contains(organicGenericRes.Body, "[DONE]") {
		t.Fatalf("expected SSE [DONE] sentinel for generic organic farm phrase, got: %s", organicGenericRes.Body)
	}

	commercialFarm := models.Farm{TeamID: team.ID, Name: "Acme Commercial Farm", FarmType: "crop", Status: "active"}
	if err := model.Create(client.Context(), &commercialFarm); err != nil {
		t.Fatalf("create commercial farm: %v", err)
	}

	// Explicit references to inaccessible/unknown farms must still return workspace_notice (unmatched).
	for _, tc := range []struct {
		message   string
		reference string
	}{
		{message: "How are expenses on Nonexistent Farm?", reference: "Nonexistent Farm"},
		{message: "Check Will's Farm", reference: "Will's Farm"},
		{message: "Show expenses on May Farm", reference: "May Farm"},
		{message: "Show expenses on Acme Organic Farm", reference: "Acme Organic Farm"},
		{message: "Show expenses on Small Organic Farm", reference: "Small Organic Farm"},
		{message: "Check No Limits Farm", reference: "No Limits Farm"},
	} {
		unmatchedRes := client.ActingAs(&owner).
			PostJSON(middleware.TeamPath(team.Slug, "assistant/messages"), map[string]any{
				"message": tc.message,
			}).
			AssertOK()

		var notice struct {
			Type      string `json:"type"`
			Status    string `json:"status"`
			Reference string `json:"reference"`
		}
		if err := json.Unmarshal([]byte(unmatchedRes.Body), &notice); err != nil {
			t.Fatalf("decode unmatched notice for %q (%s): %v", tc.message, unmatchedRes.Body, err)
		}
		if notice.Type != "workspace_notice" || notice.Status != "unmatched" || notice.Reference != tc.reference {
			t.Fatalf("unexpected unmatched notice for %q: %+v (body=%s)", tc.message, notice, unmatchedRes.Body)
		}
	}
}

func TestWhatsappPendingApprovalResolvesAtStarterQuotaWithOtherEnabledWorkspace(t *testing.T) {
	client := assistantWANewClient(t, true)
	owner := client.Create(factories.User)
	starterTeam, starterMembership := assistantWASeedWorkspace(t, client, "Starter Approval Farm", "starter-approval-farm", enums.WorkspacePlanStarter, owner)
	proTeam, _ := assistantWASeedWorkspace(t, client, "Pro Fallback Farm", "pro-fallback-farm", enums.WorkspacePlanPro, owner)
	assistantWASeedStarterQuotaExhausted(t, client, starterTeam, owner)

	var (
		mu           sync.Mutex
		sentPayloads []map[string]any
	)
	httpclienttest.New(client).Respond(
		"https://graph.facebook.com/*",
		httpclienttest.AnswerFunc(func(req *httpclienttest.Request) httpclienttest.Answer {
			if strings.HasSuffix(req.URL, "/messages") {
				var body map[string]any
				if json.Unmarshal(req.Body, &body) == nil {
					mu.Lock()
					sentPayloads = append(sentPayloads, body)
					mu.Unlock()
				}
			}
			return httpclienttest.JSON(map[string]any{"messages": []map[string]string{{"id": "wamid.out"}}})
		}),
	)

	now := date.Now(client.Context()).UTC()
	ownerUserID := assistant.OwnerForMembership(starterMembership).UserID

	seedPendingConv := func(convID, callID string) {
		t.Helper()
		pendingState := fmt.Sprintf(`{"agent":"farmwell-assistant","conversation_id":"%s","messages":[],"pending":[{"call_id":"%s","tool_name":"RecordExpenseTool","arguments":{"amount":"100.00"},"message":"Record expense?"}],"step_number":1}`, convID, callID)
		if err := db.Table("agent_conversations").Insert(client.Context(), db.Values{
			"id":            convID,
			"user_id":       ownerUserID,
			"agent":         agents.FarmwellAssistantName,
			"title":         "Pending WhatsApp Approval",
			"pending_state": pendingState,
			"created_at":    now,
			"updated_at":    now,
		}); err != nil {
			t.Fatalf("insert pending conversation %s: %v", convID, err)
		}
	}

	// Expect ONLY FarmwellAssistantName resumes — zero follow-up suggestion LLM calls at exhausted Starter quota.
	fakeAI := aitest.New(client).PreventStrayPrompts()

	// Sub-case A: session is currently on starterTeam with exhausted quota while proTeam is also enabled.
	convA := "aaaaaaaa-1111-2222-3333-444444444401"
	seedPendingConv(convA, "call_wa_5th")
	isActive := true
	session := models.WhatsappAssistantSession{
		WaID:           "2348099990001",
		UserID:         owner.ID,
		TeamID:         &starterTeam.ID,
		ConversationID: &convA,
		IsActive:       &isActive,
		LastInboundAt:  &now,
	}
	if err := model.Create(client.Context(), &session); err != nil {
		t.Fatalf("create whatsapp session: %v", err)
	}

	eventA := models.WhatsappInboundEvent{
		Wamid:       "wamid.appr.a",
		WaID:        session.WaID,
		MessageType: "interactive",
		Status:      "queued",
	}
	if err := model.Create(client.Context(), &eventA); err != nil {
		t.Fatalf("create event A: %v", err)
	}
	aitest.ForAgent(fakeAI, ai.Agent(agents.FarmwellAssistantName),
		aitest.Text("Cancelled Starter approval A."),
	)

	client.Attempt(jobs.ProcessWhatsappAssistantMessage{
		EventID: eventA.ID,
		Payload: map[string]any{
			"id":   eventA.Wamid,
			"from": session.WaID,
			"type": "interactive",
			"interactive": map[string]any{
				"button_reply": map[string]any{"id": "wa_appr:reject:call_wa_5th", "title": "Decline"},
			},
		},
	}).AssertSucceeded()

	client.Refresh(&session)
	if session.TeamID == nil || *session.TeamID != starterTeam.ID || session.ConversationID == nil || *session.ConversationID != convA {
		t.Fatalf("expected session to stay on starterTeam (%d) conv %s, got team=%v conv=%v", starterTeam.ID, convA, session.TeamID, session.ConversationID)
	}
	mu.Lock()
	var sawReplyA bool
	for _, p := range sentPayloads {
		textObj, _ := p["text"].(map[string]any)
		body, _ := textObj["body"].(string)
		if strings.Contains(body, "Cancelled Starter approval A.") {
			sawReplyA = true
		}
		if strings.Contains(body, "no longer awaiting approval") {
			mu.Unlock()
			t.Fatalf("unexpected expired approval notice in sub-case A: %+v", sentPayloads)
		}
	}
	sentPayloads = nil
	mu.Unlock()
	if !sawReplyA {
		t.Fatalf("expected resumed reply for sub-case A")
	}

	// Sub-case B: session switched to proTeam, while starterTeam's pending approval is stored in workspace_conversations.
	convB := "bbbbbbbb-1111-2222-3333-444444444402"
	seedPendingConv(convB, "call_wa_saved")
	savedMap := db.NewJSON(map[string]string{
		strconv.FormatInt(starterTeam.ID, 10): convB,
	})
	if err := model.Update(client.Context(), &session, db.Values{
		"team_id":                 proTeam.ID,
		"conversation_id":         nil,
		"workspace_conversations": &savedMap,
	}); err != nil {
		t.Fatalf("update session for sub-case B: %v", err)
	}

	eventB := models.WhatsappInboundEvent{
		Wamid:       "wamid.appr.b",
		WaID:        session.WaID,
		MessageType: "interactive",
		Status:      "queued",
	}
	if err := model.Create(client.Context(), &eventB); err != nil {
		t.Fatalf("create event B: %v", err)
	}
	aitest.ForAgent(fakeAI, ai.Agent(agents.FarmwellAssistantName),
		aitest.Text("Cancelled Starter approval B."),
	)

	client.Attempt(jobs.ProcessWhatsappAssistantMessage{
		EventID: eventB.ID,
		Payload: map[string]any{
			"id":   eventB.Wamid,
			"from": session.WaID,
			"type": "interactive",
			"interactive": map[string]any{
				"button_reply": map[string]any{"id": "wa_appr:reject:call_wa_saved", "title": "Decline"},
			},
		},
	}).AssertSucceeded()

	mu.Lock()
	var sawReplyB bool
	for _, p := range sentPayloads {
		textObj, _ := p["text"].(map[string]any)
		body, _ := textObj["body"].(string)
		if strings.Contains(body, "Cancelled Starter approval B.") {
			sawReplyB = true
		}
		if strings.Contains(body, "no longer awaiting approval") {
			mu.Unlock()
			t.Fatalf("unexpected expired approval notice in sub-case B: %+v", sentPayloads)
		}
	}
	mu.Unlock()
	if !sawReplyB {
		t.Fatalf("expected resumed reply for sub-case B")
	}
}
