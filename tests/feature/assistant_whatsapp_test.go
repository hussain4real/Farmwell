package feature_test

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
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
	"unicode/utf8"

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

type waRecordedMediaUpload struct {
	URL         string
	ContentType string
	FormType    string
	Files       []httpclienttest.File
}

type waMockCloudRecorder struct {
	mu           sync.Mutex
	messages     []map[string]any
	mediaUploads []waRecordedMediaUpload
}

func (r *waMockCloudRecorder) reset() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.messages = nil
	r.mediaUploads = nil
}

func (r *waMockCloudRecorder) snapshot() ([]map[string]any, []waRecordedMediaUpload) {
	r.mu.Lock()
	defer r.mu.Unlock()
	msgs := make([]map[string]any, len(r.messages))
	copy(msgs, r.messages)
	uploads := make([]waRecordedMediaUpload, len(r.mediaUploads))
	copy(uploads, r.mediaUploads)
	return msgs, uploads
}

func assistantWAMakeTestOggOpus() []byte {
	crc32Ogg := func(page []byte) uint32 {
		var crc uint32
		for i, b := range page {
			if i >= 22 && i < 26 {
				b = 0
			}
			crc ^= uint32(b) << 24
			for bit := 0; bit < 8; bit++ {
				if crc&0x80000000 != 0 {
					crc = (crc << 1) ^ 0x04c11db7
				} else {
					crc <<= 1
				}
			}
		}
		return crc
	}
	makePage := func(seq uint32, headerType byte, granule uint64, pkts [][]byte) []byte {
		var buf bytes.Buffer
		buf.WriteString("OggS")
		buf.WriteByte(0)
		buf.WriteByte(headerType)
		var gran [8]byte
		binary.LittleEndian.PutUint64(gran[:], granule)
		buf.Write(gran[:])
		var ser [4]byte
		binary.LittleEndian.PutUint32(ser[:], 1)
		buf.Write(ser[:])
		var s [4]byte
		binary.LittleEndian.PutUint32(s[:], seq)
		buf.Write(s[:])
		buf.Write(make([]byte, 4))
		buf.WriteByte(byte(len(pkts)))
		for _, p := range pkts {
			buf.WriteByte(byte(len(p)))
		}
		for _, p := range pkts {
			buf.Write(p)
		}
		page := buf.Bytes()
		binary.LittleEndian.PutUint32(page[22:26], crc32Ogg(page))
		return page
	}
	opusHead := make([]byte, 19)
	copy(opusHead[0:8], "OpusHead")
	opusHead[8] = 1
	opusHead[9] = 1
	opusTags := []byte("OpusTags\x00\x00\x00\x00\x00\x00\x00\x00")
	pkt := []byte{0x08, 0x00, 0x00} // SILK NB 20ms (960 samples @ 48 kHz)
	pkts := make([][]byte, 50)      // 1 second
	for i := range pkts {
		pkts[i] = pkt
	}
	var out bytes.Buffer
	out.Write(makePage(0, 0x02, 0, [][]byte{opusHead}))
	out.Write(makePage(1, 0x00, 0, [][]byte{opusTags}))
	out.Write(makePage(2, 0x04, 50*960, pkts))
	return out.Bytes()
}

func assistantWARegisterMockCloud(client *laraveltest.Client, audioBytes []byte, audioMime string) (*httpclienttest.Fake, *waMockCloudRecorder) {
	rec := &waMockCloudRecorder{}
	fakeHTTP := httpclienttest.New(client).Respond(
		"https://graph.facebook.com/*",
		httpclienttest.AnswerFunc(func(req *httpclienttest.Request) httpclienttest.Answer {
			switch {
			case strings.HasSuffix(req.URL, "/messages"):
				var body map[string]any
				if json.Unmarshal(req.Body, &body) == nil {
					rec.mu.Lock()
					rec.messages = append(rec.messages, body)
					rec.mu.Unlock()
				}
				return httpclienttest.JSON(map[string]any{"messages": []map[string]string{{"id": "wamid.out"}}})
			case strings.HasSuffix(req.URL, "/media"):
				formType, _ := req.Data()["type"].(string)
				rec.mu.Lock()
				rec.mediaUploads = append(rec.mediaUploads, waRecordedMediaUpload{
					URL:         req.URL,
					ContentType: req.Header.Get("Content-Type"),
					FormType:    formType,
					Files:       append([]httpclienttest.File(nil), req.Files...),
				})
				rec.mu.Unlock()
				return httpclienttest.JSON(map[string]any{"id": "media-uploaded-1"})
			default:
				return httpclienttest.JSON(map[string]any{
					"url":       "https://lookaside.fbsbx.com/wa-media/voice.ogg",
					"mime_type": audioMime,
					"file_size": len(audioBytes),
				})
			}
		}),
	)
	fakeHTTP.Respond("https://lookaside.fbsbx.com/*", httpclienttest.Text(string(audioBytes)).WithHeader("Content-Type", audioMime))
	return fakeHTTP, rec
}

func assistantWACreateLinkedSession(t *testing.T, client *laraveltest.Client, user models.User, team models.Team, waID string) models.WhatsappAssistantSession {
	t.Helper()
	active := true
	session := models.WhatsappAssistantSession{
		WaID:           waID,
		UserID:         user.ID,
		TeamID:         &team.ID,
		IsActive:       &active,
		VoiceReplyMode: services.WhatsAppVoiceModeAuto,
	}
	if err := model.Create(client.Context(), &session); err != nil {
		t.Fatalf("create whatsapp session: %v", err)
	}
	return session
}

func assistantWADispatchInbound(t *testing.T, client *laraveltest.Client, wamid, waID, msgType string, payload map[string]any) models.WhatsappInboundEvent {
	t.Helper()
	ev := models.WhatsappInboundEvent{
		Wamid:       wamid,
		WaID:        waID,
		MessageType: msgType,
		Status:      "queued",
	}
	if err := model.Create(client.Context(), &ev); err != nil {
		t.Fatalf("create inbound event %s: %v", wamid, err)
	}
	client.Attempt(jobs.ProcessWhatsappAssistantMessage{
		EventID: ev.ID,
		Payload: payload,
	}).AssertSucceeded()
	client.Refresh(&ev)
	return ev
}

func TestWhatsappVoiceNoteCrossWorkspaceRoutingAndTypingIndicator(t *testing.T) {
	client := assistantWANewClient(t, true)
	owner := client.Create(factories.User)
	teamA, _ := assistantWASeedWorkspace(t, client, "Savanna Farm", "savanna-farm", enums.WorkspacePlanInvestor, owner)
	teamB, _ := assistantWASeedWorkspace(t, client, "Riverbend Farm", "riverbend-farm", enums.WorkspacePlanPro, owner)
	const waID = "2348011119001"
	session := assistantWACreateLinkedSession(t, client, owner, teamA, waID)

	inboundOgg := assistantWAMakeTestOggOpus()
	_, rec := assistantWARegisterMockCloud(client, inboundOgg, "audio/ogg; codecs=opus")

	fakeAI := aitest.New(client).PreventStrayPrompts()
	assistantWAFakeClassification(client)
	fakeSTT := aitest.FakeTranscriptions(client).PreventStray().
		Respond("Check feed stock at Riverbend Farm")
	fakeAudio := aitest.FakeAudio(client).PreventStray().
		RespondWithMime([]byte("OggS-synthesized-reply"), "audio/ogg")

	aitest.ForAgent(fakeAI, ai.Agent(agents.FarmwellAssistantName),
		aitest.Text("Riverbend Farm currently has **12 bags** of starter feed."),
	)
	aitest.ForAgent(fakeAI, ai.Agent(agents.SuggestAssistantFollowUpsName),
		aitest.Structured(agents.FollowUpSuggestions{Suggestions: []string{"Recent expenses"}}),
	)

	ev := assistantWADispatchInbound(t, client, "wamid.voice.cross.1", waID, "audio", map[string]any{
		"id":   "wamid.voice.cross.1",
		"from": waID,
		"type": "audio",
		"audio": map[string]any{
			"id":    "media-voice-cross-1",
			"voice": true,
		},
	})
	if ev.Status != "processed" {
		t.Fatalf("expected processed status, got %q (err=%v)", ev.Status, ev.ErrorMessage)
	}

	fakeSTT.AssertGeneratedTimes(1)
	fakeAudio.AssertGeneratedTimes(1)

	client.Refresh(&session)
	if session.TeamID == nil || *session.TeamID != teamB.ID {
		t.Fatalf("expected cross-workspace routing to switch session to Riverbend Farm (%d), got %v", teamB.ID, session.TeamID)
	}
	if session.ConversationID == nil || *session.ConversationID == "" {
		t.Fatalf("expected conversation ID stored on session")
	}

	msgs, uploads := rec.snapshot()
	var sawTypingIndicator, sawOggVoiceReply, sawTranscriptAndSwitch bool
	for _, m := range msgs {
		if m["status"] == "read" && m["message_id"] == "wamid.voice.cross.1" {
			if ti, ok := m["typing_indicator"].(map[string]any); ok && ti["type"] == "text" {
				sawTypingIndicator = true
			}
		}
		if m["type"] == "audio" {
			audioObj, _ := m["audio"].(map[string]any)
			if audioObj["id"] == "media-uploaded-1" && audioObj["voice"] == true {
				sawOggVoiceReply = true
			}
		}
		var bodyText string
		if m["type"] == "text" {
			txt, _ := m["text"].(map[string]any)
			bodyText, _ = txt["body"].(string)
		} else if m["type"] == "interactive" {
			inter, _ := m["interactive"].(map[string]any)
			b, _ := inter["body"].(map[string]any)
			bodyText, _ = b["text"].(string)
		}
		if strings.Contains(bodyText, `> 🎙️ _"Check feed stock at Riverbend Farm"_`) &&
			strings.Contains(bodyText, "Switched to *Riverbend Farm*") &&
			strings.Contains(bodyText, "*12 bags*") {
			sawTranscriptAndSwitch = true
		}
	}
	if !sawTypingIndicator {
		t.Fatalf("expected MarkAsRead payload with typing_indicator.type=text, got %+v", msgs)
	}
	if !sawOggVoiceReply {
		t.Fatalf("expected outbound native OGG voice note (type=audio, voice=true), got %+v", msgs)
	}
	if !sawTranscriptAndSwitch {
		t.Fatalf("expected formatted text reply with transcript quote and switch banner, got %+v", msgs)
	}

	if len(uploads) != 1 || uploads[0].FormType != "audio/ogg" || len(uploads[0].Files) != 1 ||
		uploads[0].Files[0].ContentType != "audio/ogg" || uploads[0].Files[0].Name != "reply.ogg" ||
		!bytes.HasPrefix(uploads[0].Files[0].Contents, []byte("OggS")) {
		t.Fatalf("expected 1 audio/ogg reply.ogg media upload, got %+v", uploads)
	}

	// Verify AI telemetry recorded both transcription and voice synthesis features.
	client.AssertDatabaseHas("ai_usage_events", db.Values{
		"team_id": teamA.ID,
		"user_id": owner.ID,
		"feature": enums.AiUsageFeatureWhatsappTranscription.String(),
		"status":  "completed",
	})
	client.AssertDatabaseHas("ai_usage_events", db.Values{
		"team_id": teamB.ID,
		"user_id": owner.ID,
		"feature": enums.AiUsageFeatureWhatsappVoice.String(),
		"status":  "completed",
	})

	// Verify stored voice attachment was placed under the routed destination team (Riverbend Farm)
	// so it is visible and streamable in Team B's Web Assistant.
	histRes := client.ActingAs(&owner).
		GetJSON(middleware.TeamPath(teamB.Slug, "assistant?conversation_id="+*session.ConversationID)).
		AssertOK()
	var hist struct {
		Messages []struct {
			Attachments []struct {
				Kind string `json:"kind"`
				URL  string `json:"url"`
			} `json:"attachments"`
		} `json:"messages"`
	}
	if err := json.Unmarshal([]byte(histRes.Body), &hist); err != nil {
		t.Fatalf("decode teamB assistant history: %v", err)
	}
	var audioURL string
	for _, m := range hist.Messages {
		for _, a := range m.Attachments {
			if a.Kind == "audio" {
				audioURL = a.URL
			}
		}
	}
	if audioURL == "" {
		t.Fatalf("expected audio attachment in routed teamB Web Assistant history, got: %s", histRes.Body)
	}
	audioRes := client.ActingAs(&owner).Get(audioURL).AssertOK()
	if audioRes.Body != string(inboundOgg) {
		t.Fatalf("expected stored voice bytes %q, got %q", string(inboundOgg), audioRes.Body)
	}
}

func TestWhatsappVoiceModesExplicitRequestAndSlashVoiceCommands(t *testing.T) {
	client := assistantWANewClient(t, true)
	owner := client.Create(factories.User)
	team, _ := assistantWASeedWorkspace(t, client, "Savanna Farm", "savanna-farm", enums.WorkspacePlanInvestor, owner)
	const waID = "2348011119002"
	session := assistantWACreateLinkedSession(t, client, owner, team, waID)

	_, rec := assistantWARegisterMockCloud(client, assistantWAMakeTestOggOpus(), "audio/ogg")

	fakeAI := aitest.New(client).PreventStrayPrompts()
	assistantWAFakeClassification(client)
	fakeSTT := aitest.FakeTranscriptions(client).PreventStray().Respond("How is the farm?")
	fakeAudio := aitest.FakeAudio(client).PreventStray().
		RespondWithMime([]byte("OggS-out-1"), "audio/ogg").
		RespondWithMime([]byte("OggS-out-2"), "audio/ogg").
		RespondWithMime([]byte("OggS-out-3"), "audio/ogg")

	// 1. Default auto mode + plain typed text -> text-only (no TTS).
	aitest.ForAgent(fakeAI, ai.Agent(agents.FarmwellAssistantName), aitest.Text("Everything looks good today."))
	aitest.ForAgent(fakeAI, ai.Agent(agents.SuggestAssistantFollowUpsName), aitest.Structured(agents.FollowUpSuggestions{}))

	assistantWADispatchInbound(t, client, "wamid.text.auto.1", waID, "text", map[string]any{
		"id": "wamid.text.auto.1", "from": waID, "type": "text",
		"text": map[string]any{"body": "Give me a quick status update"},
	})
	fakeAudio.AssertNothingGenerated()
	msgs, _ := rec.snapshot()
	for _, m := range msgs {
		if m["type"] == "audio" {
			t.Fatalf("did not expect outbound audio for typed text in auto mode: %+v", msgs)
		}
	}

	// 2. Auto mode + typed text explicitly asking for voice -> calls TTS and sends voice note.
	rec.reset()
	aitest.ForAgent(fakeAI, ai.Agent(agents.FarmwellAssistantName), aitest.Text("Feed stock is 45 bags."))
	aitest.ForAgent(fakeAI, ai.Agent(agents.SuggestAssistantFollowUpsName), aitest.Structured(agents.FollowUpSuggestions{}))

	assistantWADispatchInbound(t, client, "wamid.text.askvoice.1", waID, "text", map[string]any{
		"id": "wamid.text.askvoice.1", "from": waID, "type": "text",
		"text": map[string]any{"body": "Please reply with a voice note on feed stock"},
	})
	fakeAudio.AssertGeneratedTimes(1)
	if !fakeAudio.Recorded()[0].IsFemale() {
		t.Fatalf("expected default female voice, got %+v", fakeAudio.Recorded()[0].Voice)
	}
	msgs, _ = rec.snapshot()
	var sawAudio bool
	for _, m := range msgs {
		if m["type"] == "audio" {
			sawAudio = true
		}
	}
	if !sawAudio {
		t.Fatalf("expected outbound audio when user explicitly asked for voice note, got %+v", msgs)
	}

	// 3. /voice with no args -> sends interactive reply buttons wa_voice:mode:*.
	rec.reset()
	assistantWADispatchInbound(t, client, "wamid.cmd.voice.picker", waID, "text", map[string]any{
		"id": "wamid.cmd.voice.picker", "from": waID, "type": "text",
		"text": map[string]any{"body": "/voice"},
	})
	msgs, _ = rec.snapshot()
	var pickerButtonIDs []string
	for _, m := range msgs {
		if m["type"] == "interactive" {
			inter, _ := m["interactive"].(map[string]any)
			action, _ := inter["action"].(map[string]any)
			if btns, ok := action["buttons"].([]any); ok {
				for _, b := range btns {
					bm, _ := b.(map[string]any)
					rep, _ := bm["reply"].(map[string]any)
					if id, _ := rep["id"].(string); id != "" {
						pickerButtonIDs = append(pickerButtonIDs, id)
					}
				}
			}
		}
	}
	if strings.Join(pickerButtonIDs, ",") != "wa_voice:mode:auto,wa_voice:mode:always,wa_voice:mode:off" {
		t.Fatalf("expected wa_voice:mode:* picker buttons, got %v (msgs=%+v)", pickerButtonIDs, msgs)
	}

	// 4. Interactive callback wa_voice:mode:off persists mode=off and suppresses voice replies even for voice notes.
	assistantWADispatchInbound(t, client, "wamid.cb.voice.off", waID, "interactive", map[string]any{
		"id": "wamid.cb.voice.off", "from": waID, "type": "interactive",
		"interactive": map[string]any{
			"button_reply": map[string]any{"id": "wa_voice:mode:off", "title": "Text only"},
		},
	})
	client.Refresh(&session)
	if session.VoiceReplyMode != services.WhatsAppVoiceModeOff {
		t.Fatalf("expected voice_reply_mode=off, got %q", session.VoiceReplyMode)
	}
	aitest.ForAgent(fakeAI, ai.Agent(agents.FarmwellAssistantName), aitest.Text("Text only reply in off mode."))
	aitest.ForAgent(fakeAI, ai.Agent(agents.SuggestAssistantFollowUpsName), aitest.Structured(agents.FollowUpSuggestions{}))
	assistantWADispatchInbound(t, client, "wamid.voice.inoff", waID, "audio", map[string]any{
		"id": "wamid.voice.inoff", "from": waID, "type": "audio",
		"audio": map[string]any{"id": "media-off-1", "voice": true},
	})
	fakeSTT.AssertGeneratedTimes(1)
	fakeAudio.AssertGeneratedTimes(1) // Still 1: no TTS in off mode.

	// 5. /voice male + /voice on persists male + always -> plain text now triggers male voice reply.
	assistantWADispatchInbound(t, client, "wamid.cmd.voice.male", waID, "text", map[string]any{
		"id": "wamid.cmd.voice.male", "from": waID, "type": "text",
		"text": map[string]any{"body": "/voice male"},
	})
	assistantWADispatchInbound(t, client, "wamid.cmd.voice.on", waID, "text", map[string]any{
		"id": "wamid.cmd.voice.on", "from": waID, "type": "text",
		"text": map[string]any{"body": "/voice on"},
	})
	client.Refresh(&session)
	if session.VoiceReplyMode != services.WhatsAppVoiceModeAlways {
		t.Fatalf("expected voice_reply_mode=always after /voice on, got %q", session.VoiceReplyMode)
	}
	if session.VoicePreference == nil || *session.VoicePreference != services.WhatsAppVoicePrefMale {
		t.Fatalf("expected voice_preference=male after /voice male, got %v", session.VoicePreference)
	}

	aitest.ForAgent(fakeAI, ai.Agent(agents.FarmwellAssistantName), aitest.Text("All pens are stocked."))
	aitest.ForAgent(fakeAI, ai.Agent(agents.SuggestAssistantFollowUpsName), aitest.Structured(agents.FollowUpSuggestions{}))
	assistantWADispatchInbound(t, client, "wamid.text.always.1", waID, "text", map[string]any{
		"id": "wamid.text.always.1", "from": waID, "type": "text",
		"text": map[string]any{"body": "Plain text turn"},
	})
	fakeAudio.AssertGeneratedTimes(2)
	if !fakeAudio.Recorded()[1].IsMale() {
		t.Fatalf("expected male voice after /voice male, got %+v", fakeAudio.Recorded()[1].Voice)
	}

	// 6. /voice female, /voice auto, /voice off all persist cleanly.
	assistantWADispatchInbound(t, client, "wamid.cmd.voice.female", waID, "text", map[string]any{
		"id": "wamid.cmd.voice.female", "from": waID, "type": "text",
		"text": map[string]any{"body": "/voice female"},
	})
	assistantWADispatchInbound(t, client, "wamid.cmd.voice.auto", waID, "text", map[string]any{
		"id": "wamid.cmd.voice.auto", "from": waID, "type": "text",
		"text": map[string]any{"body": "/voice auto"},
	})
	client.Refresh(&session)
	if session.VoiceReplyMode != services.WhatsAppVoiceModeAuto || session.VoicePreference == nil || *session.VoicePreference != services.WhatsAppVoicePrefFemale {
		t.Fatalf("expected auto + female, got mode=%q pref=%v", session.VoiceReplyMode, session.VoicePreference)
	}
	assistantWADispatchInbound(t, client, "wamid.cmd.voice.off2", waID, "text", map[string]any{
		"id": "wamid.cmd.voice.off2", "from": waID, "type": "text",
		"text": map[string]any{"body": "/voice off"},
	})
	client.Refresh(&session)
	if session.VoiceReplyMode != services.WhatsAppVoiceModeOff {
		t.Fatalf("expected voice_reply_mode=off after /voice off, got %q", session.VoiceReplyMode)
	}
}

func TestWhatsappMenuCommandAndCallbacks(t *testing.T) {
	client := assistantWANewClient(t, true)
	owner := client.Create(factories.User)
	teamA, _ := assistantWASeedWorkspace(t, client, "Savanna Farm", "savanna-farm", enums.WorkspacePlanInvestor, owner)
	_, _ = assistantWASeedWorkspace(t, client, "Riverbend Farm", "riverbend-farm", enums.WorkspacePlanPro, owner)
	const waID = "2348011119003"
	assistantWACreateLinkedSession(t, client, owner, teamA, waID)

	_, rec := assistantWARegisterMockCloud(client, nil, "audio/ogg")
	fakeAI := aitest.New(client).PreventStrayPrompts()
	assistantWAFakeClassification(client)
	fakeAudio := aitest.FakeAudio(client).PreventStray()

	// 1. /menu sends an interactive WhatsApp List Message with quick actions.
	assistantWADispatchInbound(t, client, "wamid.menu.1", waID, "text", map[string]any{
		"id": "wamid.menu.1", "from": waID, "type": "text",
		"text": map[string]any{"body": "/menu"},
	})
	msgs, _ := rec.snapshot()
	var listRowIDs []string
	for _, m := range msgs {
		if m["type"] == "interactive" {
			inter, _ := m["interactive"].(map[string]any)
			if inter["type"] == "list" {
				action, _ := inter["action"].(map[string]any)
				sections, _ := action["sections"].([]any)
				if len(sections) > 0 {
					sec, _ := sections[0].(map[string]any)
					rows, _ := sec["rows"].([]any)
					for _, r := range rows {
						rm, _ := r.(map[string]any)
						if id, _ := rm["id"].(string); id != "" {
							listRowIDs = append(listRowIDs, id)
						}
					}
				}
			}
		}
	}
	joined := strings.Join(listRowIDs, ",")
	for _, expected := range []string{"wa_menu:overview", "wa_menu:approvals", "wa_menu:tasks", "wa_menu:finance", "wa_menu:all", "wa_menu:switch", "wa_menu:voice"} {
		if !strings.Contains(joined, expected) {
			t.Fatalf("expected /menu list to include %q, got %v", expected, listRowIDs)
		}
	}

	// 2. wa_menu:switch opens workspace switcher.
	rec.reset()
	assistantWADispatchInbound(t, client, "wamid.menu.switch", waID, "interactive", map[string]any{
		"id": "wamid.menu.switch", "from": waID, "type": "interactive",
		"interactive": map[string]any{
			"list_reply": map[string]any{"id": "wa_menu:switch", "title": "Switch workspace"},
		},
	})
	msgs, _ = rec.snapshot()
	var sawSwitchPicker bool
	for _, m := range msgs {
		raw, _ := json.Marshal(m)
		if strings.Contains(string(raw), "wa_switch:") {
			sawSwitchPicker = true
		}
	}
	if !sawSwitchPicker {
		t.Fatalf("expected wa_menu:switch to send wa_switch:* picker, got %+v", msgs)
	}

	// 3. wa_menu:voice opens voice reply picker.
	rec.reset()
	assistantWADispatchInbound(t, client, "wamid.menu.voice", waID, "interactive", map[string]any{
		"id": "wamid.menu.voice", "from": waID, "type": "interactive",
		"interactive": map[string]any{
			"list_reply": map[string]any{"id": "wa_menu:voice", "title": "Voice settings"},
		},
	})
	msgs, _ = rec.snapshot()
	var sawVoicePicker bool
	for _, m := range msgs {
		raw, _ := json.Marshal(m)
		if strings.Contains(string(raw), "wa_voice:mode:auto") {
			sawVoicePicker = true
		}
	}
	if !sawVoicePicker {
		t.Fatalf("expected wa_menu:voice to send wa_voice:mode:* picker, got %+v", msgs)
	}

	// 4. wa_menu:all sends combined summary across authorized farms.
	rec.reset()
	assistantWADispatchInbound(t, client, "wamid.menu.all", waID, "interactive", map[string]any{
		"id": "wamid.menu.all", "from": waID, "type": "interactive",
		"interactive": map[string]any{
			"list_reply": map[string]any{"id": "wa_menu:all", "title": "All my farms"},
		},
	})
	msgs, _ = rec.snapshot()
	var sawAllWorkspaces bool
	for _, m := range msgs {
		if m["type"] == "text" {
			txt, _ := m["text"].(map[string]any)
			body, _ := txt["body"].(string)
			if strings.Contains(body, "Savanna Farm") && strings.Contains(body, "Riverbend Farm") {
				sawAllWorkspaces = true
			}
		}
	}
	if !sawAllWorkspaces {
		t.Fatalf("expected wa_menu:all summary with both workspaces, got %+v", msgs)
	}

	// 5. wa_menu:overview invokes the assistant turn and returns formatted overview.
	rec.reset()
	aitest.ForAgent(fakeAI, ai.Agent(agents.FarmwellAssistantName), aitest.Text("Savanna Farm has **2 active cycles** and **0 overdue tasks**."))
	aitest.ForAgent(fakeAI, ai.Agent(agents.SuggestAssistantFollowUpsName), aitest.Structured(agents.FollowUpSuggestions{}))
	assistantWADispatchInbound(t, client, "wamid.menu.overview", waID, "interactive", map[string]any{
		"id": "wamid.menu.overview", "from": waID, "type": "interactive",
		"interactive": map[string]any{
			"list_reply": map[string]any{"id": "wa_menu:overview", "title": "Workspace overview"},
		},
	})
	msgs, _ = rec.snapshot()
	var sawOverviewReply bool
	for _, m := range msgs {
		raw, _ := json.Marshal(m)
		if strings.Contains(string(raw), "*2 active cycles*") {
			sawOverviewReply = true
		}
	}
	if !sawOverviewReply {
		t.Fatalf("expected wa_menu:overview to deliver assistant reply, got %+v", msgs)
	}
	fakeAudio.AssertNothingGenerated()
}

func TestWhatsappVoiceNoteApprovalPausedTurnAndFallbacks(t *testing.T) {
	t.Run("approval-paused turn from voice note sends spoken confirmation voice note and Approve/Decline buttons", func(t *testing.T) {
		client := assistantWANewClient(t, true)
		owner := client.Create(factories.User)
		team, _ := assistantWASeedWorkspace(t, client, "Savanna Farm", "savanna-farm", enums.WorkspacePlanInvestor, owner)
		farm := client.Create(factories.Farm.For(team), func(f *models.Farm) {
			f.Name = "Main Poultry"
			f.FarmType = "poultry"
		})
		cat := client.Create(factories.ExpenseCategory.For(team), func(c *models.ExpenseCategory) {
			c.Name = "Feed"
			c.Slug = "feed"
		})
		const waID = "2348011119004"
		assistantWACreateLinkedSession(t, client, owner, team, waID)

		_, rec := assistantWARegisterMockCloud(client, assistantWAMakeTestOggOpus(), "audio/ogg")
		fakeAI := aitest.New(client).PreventStrayPrompts()
		aitest.FakeClassification(client).Respond(
			aitest.NewClassificationReply().
				Choice("primary_domain", "finance", 0.95).
				Boolean("is_write_request", 0.95).
				Choice("complexity", "simple", 0.85).
				Boolean("is_prompt_injection", 0.01).
				Boolean("is_out_of_scope", 0.01).
				Choice("reaction", "none", 0.90),
		)
		aitest.FakeTranscriptions(client).PreventStray().
			Respond("Record a feed expense of 5000 naira for today")
		fakeAudio := aitest.FakeAudio(client).PreventStray().
			RespondWithMime([]byte("OggS-approval-confirm"), "audio/ogg")

		aitest.ForAgent(fakeAI, ai.Agent(agents.FarmwellAssistantName),
			aitest.Reply{}.CallWithID("call_exp_voice_1", "RecordExpenseTool", map[string]any{
				"farm_id":             farm.ID,
				"expense_category_id": cat.ID,
				"amount":              "5000.00",
				"incurred_on":         date.Today(client.Context()).String(),
				"description":         "Broiler feed",
			}),
		)

		ev := assistantWADispatchInbound(t, client, "wamid.voice.approval.1", waID, "audio", map[string]any{
			"id": "wamid.voice.approval.1", "from": waID, "type": "audio",
			"audio": map[string]any{"id": "media-voice-appr-1", "voice": true},
		})
		if ev.Status != "processed" {
			t.Fatalf("expected processed status, got %q (err=%v)", ev.Status, ev.ErrorMessage)
		}

		fakeAudio.AssertGeneratedTimes(1)
		if !fakeAudio.Recorded()[0].Contains("Savanna Farm") || !fakeAudio.Recorded()[0].Contains("Approve or Decline") {
			t.Fatalf("expected concise approval voice summary, got %q", fakeAudio.Recorded()[0].Text)
		}

		msgs, _ := rec.snapshot()
		var sawVoice, sawApproveButtons, sawTranscriptQuote bool
		for _, m := range msgs {
			if m["type"] == "audio" {
				audioObj, _ := m["audio"].(map[string]any)
				if audioObj["voice"] == true {
					sawVoice = true
				}
			}
			if m["type"] == "interactive" {
				raw, _ := json.Marshal(m)
				if strings.Contains(string(raw), "wa_appr:approve:call_exp_voice_1") &&
					strings.Contains(string(raw), "wa_appr:reject:call_exp_voice_1") {
					sawApproveButtons = true
				}
				if strings.Contains(string(raw), `> 🎙️ _\"Record a feed expense of 5000 naira for today\"_`) ||
					strings.Contains(string(raw), `Record a feed expense of 5000 naira for today`) {
					sawTranscriptQuote = true
				}
			}
		}
		if !sawVoice || !sawApproveButtons || !sawTranscriptQuote {
			t.Fatalf("expected voice note, Approve/Decline buttons, and transcript quote, got sawVoice=%v sawButtons=%v sawQuote=%v msgs=%+v", sawVoice, sawApproveButtons, sawTranscriptQuote, msgs)
		}
	})

	t.Run("TTS failure still delivers text reply and marks event processed", func(t *testing.T) {
		client := assistantWANewClient(t, true)
		owner := client.Create(factories.User)
		team, _ := assistantWASeedWorkspace(t, client, "Savanna Farm", "savanna-farm", enums.WorkspacePlanInvestor, owner)
		const waID = "2348011119005"
		assistantWACreateLinkedSession(t, client, owner, team, waID)

		_, rec := assistantWARegisterMockCloud(client, assistantWAMakeTestOggOpus(), "audio/ogg")
		fakeAI := aitest.New(client).PreventStrayPrompts()
		assistantWAFakeClassification(client)
		aitest.FakeTranscriptions(client).PreventStray().Respond("What is our balance?")
		fakeAudio := aitest.FakeAudio(client).PreventStray().RespondErr(errors.New("tts provider outage"))

		aitest.ForAgent(fakeAI, ai.Agent(agents.FarmwellAssistantName), aitest.Text("Available balance is **₦120,000**."))
		aitest.ForAgent(fakeAI, ai.Agent(agents.SuggestAssistantFollowUpsName), aitest.Structured(agents.FollowUpSuggestions{}))

		ev := assistantWADispatchInbound(t, client, "wamid.voice.ttsfail", waID, "audio", map[string]any{
			"id": "wamid.voice.ttsfail", "from": waID, "type": "audio",
			"audio": map[string]any{"id": "media-tts-fail", "voice": true},
		})
		if ev.Status != "processed" {
			t.Fatalf("expected processed even when TTS fails, got %q (err=%v)", ev.Status, ev.ErrorMessage)
		}
		fakeAudio.AssertGeneratedTimes(1)

		msgs, _ := rec.snapshot()
		var sawText, sawAudio bool
		for _, m := range msgs {
			if m["type"] == "audio" {
				sawAudio = true
			}
			if m["type"] == "text" {
				txt, _ := m["text"].(map[string]any)
				body, _ := txt["body"].(string)
				if strings.Contains(body, `> 🎙️ _"What is our balance?"_`) && strings.Contains(body, "*₦120,000*") {
					sawText = true
				}
			}
		}
		if sawAudio || !sawText {
			t.Fatalf("expected text fallback without audio on TTS error, got sawAudio=%v sawText=%v msgs=%+v", sawAudio, sawText, msgs)
		}
	})

	t.Run("STT failure falls back to attaching stored audio with default prompt", func(t *testing.T) {
		client := assistantWANewClient(t, true)
		owner := client.Create(factories.User)
		team, _ := assistantWASeedWorkspace(t, client, "Savanna Farm", "savanna-farm", enums.WorkspacePlanInvestor, owner)
		const waID = "2348011119006"
		session := assistantWACreateLinkedSession(t, client, owner, team, waID)

		_, rec := assistantWARegisterMockCloud(client, assistantWAMakeTestOggOpus(), "audio/ogg")
		fakeAI := aitest.New(client).PreventStrayPrompts()
		assistantWAFakeClassification(client)
		fakeSTT := aitest.FakeTranscriptions(client).PreventStray().RespondErr(errors.New("stt provider outage"))
		fakeAudio := aitest.FakeAudio(client).PreventStray().
			RespondWithMime([]byte("OggS-fallback-reply"), "audio/ogg")

		aitest.ForAgent(fakeAI, ai.Agent(agents.FarmwellAssistantName), aitest.Text("I listened to your voice note."))
		aitest.ForAgent(fakeAI, ai.Agent(agents.SuggestAssistantFollowUpsName), aitest.Structured(agents.FollowUpSuggestions{}))

		ev := assistantWADispatchInbound(t, client, "wamid.voice.sttfail", waID, "audio", map[string]any{
			"id": "wamid.voice.sttfail", "from": waID, "type": "audio",
			"audio": map[string]any{"id": "media-stt-fail", "voice": true},
		})
		if ev.Status != "processed" {
			t.Fatalf("expected processed even when STT fails, got %q (err=%v)", ev.Status, ev.ErrorMessage)
		}
		fakeSTT.AssertGeneratedTimes(1)
		fakeAudio.AssertGeneratedTimes(1)
		fakeAI.AssertPromptedText("Please listen to the attached voice note and respond.")

		client.Refresh(&session)
		if session.ConversationID == nil || *session.ConversationID == "" {
			t.Fatalf("expected conversation created on STT fallback")
		}
		// Verify stored audio file was attached to the persisted user message.
		msgsDB, err := db.Table("agent_conversation_messages").
			WhereEq("conversation_id", *session.ConversationID).
			Get[ai.ConversationMessage](client.Context())
		if err != nil {
			t.Fatalf("query conversation messages: %v", err)
		}
		var hasAudioAttachment bool
		for _, m := range msgsDB {
			if m.Role == ai.RoleUser && m.Attachments != nil && strings.Contains(*m.Attachments, "audio/ogg") {
				hasAudioAttachment = true
			}
		}
		if !hasAudioAttachment {
			t.Fatalf("expected stored audio attachment on user message after STT failure")
		}

		msgs, _ := rec.snapshot()
		var sawReplyText bool
		for _, m := range msgs {
			if m["type"] == "text" {
				txt, _ := m["text"].(map[string]any)
				body, _ := txt["body"].(string)
				if strings.Contains(body, "I listened to your voice note.") && !strings.Contains(body, "🎙️") {
					sawReplyText = true
				}
			}
		}
		if !sawReplyText {
			t.Fatalf("expected reply text without transcript quote when STT failed, got %+v", msgs)
		}
	})
}

func TestWhatsappVoicePreferencesProfileEndpointAndWebAudioAttachments(t *testing.T) {
	client := assistantWANewClient(t, true)
	owner := client.Create(factories.User)
	other := client.Create(factories.User)
	team, ownerMembership := assistantWASeedWorkspace(t, client, "Savanna Farm", "savanna-farm", enums.WorkspacePlanInvestor, owner)
	otherMembership := models.Membership{TeamID: team.ID, UserID: other.ID, Role: enums.TeamRoleMember.String()}
	if err := model.Create(client.Context(), &otherMembership); err != nil {
		t.Fatalf("create other membership: %v", err)
	}

	session := assistantWACreateLinkedSession(t, client, owner, team, "2348011119007")

	// Unauthenticated request redirects to login.
	client.WithoutRedirects().
		Patch("/settings/whatsapp-assistant/preferences", url.Values{"voice_reply_mode": {"always"}}).
		AssertRedirect("/login")

	// Validation rejects invalid mode and invalid voice preference.
	client.ActingAs(&owner).WithoutRedirects().
		PatchJSON("/settings/whatsapp-assistant/preferences", map[string]any{
			"voice_reply_mode": "loud",
			"voice_preference": "female",
		}).
		AssertInvalid("voice_reply_mode")

	client.ActingAs(&owner).WithoutRedirects().
		PatchJSON("/settings/whatsapp-assistant/preferences", map[string]any{
			"voice_reply_mode": "auto",
			"voice_preference": "robot",
		}).
		AssertInvalid("voice_preference")

	// Valid update persists voice_reply_mode and voice_preference.
	client.ActingAs(&owner).WithoutRedirects().
		PatchJSON("/settings/whatsapp-assistant/preferences", map[string]any{
			"voice_reply_mode": "always",
			"voice_preference": "male",
		}).
		AssertRedirect("/settings/profile")

	client.Refresh(&session)
	if session.VoiceReplyMode != "always" || session.VoicePreference == nil || *session.VoicePreference != "male" {
		t.Fatalf("expected always/male persisted, got mode=%q pref=%v", session.VoiceReplyMode, session.VoicePreference)
	}

	// Profile Inertia props return voiceReplyMode and voicePreference.
	assistantWAInertiaGet(client.ActingAs(&owner), "/settings/profile").
		AssertOK().
		AssertJSONPath("component", "settings/Profile").
		AssertJSONMatches(func(j *webtest.JSON) {
			j.Equals("props.whatsappAssistant.linked", true)
			j.Equals("props.whatsappAssistant.voiceReplyMode", "always")
			j.Equals("props.whatsappAssistant.voicePreference", "male")
			j.Etc()
		})

	// Cross-user preference update must not mutate owner's session.
	client.ActingAs(&other).WithoutRedirects().
		PatchJSON("/settings/whatsapp-assistant/preferences", map[string]any{
			"voice_reply_mode": "off",
			"voice_preference": "female",
		}).
		AssertRedirect("/settings/profile")

	client.Refresh(&session)
	if session.VoiceReplyMode != "always" || session.VoicePreference == nil || *session.VoicePreference != "male" {
		t.Fatalf("cross-user update mutated owner session: mode=%q pref=%v", session.VoiceReplyMode, session.VoicePreference)
	}

	// Phone-verified user without an existing session row persists preferences cleanly.
	verifiedAt := date.Now(client.Context()).UTC()
	phone := "+2348011119999"
	phoneUser := client.Create(factories.User, func(u *models.User) {
		u.Phone = &phone
		u.PhoneVerifiedAt = &verifiedAt
		u.CurrentTeamID = &team.ID
	})
	client.ActingAs(&phoneUser).WithoutRedirects().
		PatchJSON("/settings/whatsapp-assistant/preferences", map[string]any{
			"voice_reply_mode": "always",
			"voice_preference": "male",
		}).
		AssertRedirect("/settings/profile")

	createdSession, err := model.Query[models.WhatsappAssistantSession]().
		WhereEq("user_id", phoneUser.ID).
		First(client.Context())
	if err != nil {
		t.Fatalf("expected session created for phone-verified user: %v", err)
	}
	if createdSession.WaID != "2348011119999" || createdSession.VoiceReplyMode != "always" || createdSession.VoicePreference == nil || *createdSession.VoicePreference != "male" {
		t.Fatalf("unexpected created phone-verified session: %+v", createdSession)
	}
	assistantWAInertiaGet(client.ActingAs(&phoneUser), "/settings/profile").
		AssertOK().
		AssertJSONMatches(func(j *webtest.JSON) {
			j.Equals("props.whatsappAssistant.linked", true)
			j.Equals("props.whatsappAssistant.voiceReplyMode", "always")
			j.Equals("props.whatsappAssistant.voicePreference", "male")
			j.Etc()
		})

	// Omitting voice_preference updates mode without clobbering existing voice_preference.
	client.ActingAs(&owner).WithoutRedirects().
		PatchJSON("/settings/whatsapp-assistant/preferences", map[string]any{
			"voice_reply_mode": "off",
		}).
		AssertRedirect("/settings/profile")

	client.Refresh(&session)
	if session.VoiceReplyMode != "off" || session.VoicePreference == nil || *session.VoicePreference != "male" {
		t.Fatalf("expected mode=off while preserving voice_preference=male, got mode=%q pref=%v", session.VoiceReplyMode, session.VoicePreference)
	}

	// Web Assistant audio attachment listing (kind: "audio") and inline streaming with audio/* Content-Type.
	convID := string(ai.NewConversationID())
	msgID := string(ai.NewConversationID())
	now := date.Now(client.Context()).UTC()
	ownerStr := assistant.OwnerForMembership(ownerMembership).UserID
	if err := db.Table("agent_conversations").Insert(client.Context(), db.Values{
		"id":         convID,
		"user_id":    ownerStr,
		"agent":      agents.FarmwellAssistantName,
		"title":      "Voice note test",
		"created_at": now,
		"updated_at": now,
	}); err != nil {
		t.Fatalf("insert conversation: %v", err)
	}

	audioBytes := []byte("OggS-web-assistant-playback")
	audioPath := fmt.Sprintf("assistant-attachments/%d/%d/voice-note.ogg", team.ID, ownerMembership.ID)
	if err := storage.Use(assistant.AttachmentDisk).Put(client.Context(), audioPath, audioBytes); err != nil {
		t.Fatalf("store audio attachment: %v", err)
	}

	attsRaw, err := json.Marshal([]ai.Attachment{
		{
			Disk:      assistant.AttachmentDisk,
			Path:      audioPath,
			Filename:  "voice-note.ogg",
			MediaType: "audio/ogg",
		},
	})
	if err != nil {
		t.Fatalf("marshal attachments: %v", err)
	}

	if err := db.Table("agent_conversation_messages").Insert(client.Context(), db.Values{
		"id":              msgID,
		"conversation_id": convID,
		"user_id":         ownerStr,
		"agent":           agents.FarmwellAssistantName,
		"role":            string(ai.RoleUser),
		"status":          "completed",
		"content":         "Check pond water level",
		"parts":           "[]",
		"attachments":     string(attsRaw),
		"created_at":      now,
		"updated_at":      now,
	}); err != nil {
		t.Fatalf("insert message: %v", err)
	}

	histRes := client.ActingAs(&owner).
		GetJSON(middleware.TeamPath(team.Slug, "assistant?conversation_id="+convID)).
		AssertOK()

	var hist struct {
		Messages []struct {
			ID          string `json:"id"`
			Attachments []struct {
				Index int    `json:"index"`
				Name  string `json:"name"`
				Kind  string `json:"kind"`
				URL   string `json:"url"`
			} `json:"attachments"`
		} `json:"messages"`
	}
	if err := json.Unmarshal([]byte(histRes.Body), &hist); err != nil {
		t.Fatalf("decode history: %v", err)
	}
	if len(hist.Messages) != 1 || len(hist.Messages[0].Attachments) != 1 {
		t.Fatalf("expected 1 message with 1 attachment, got %s", histRes.Body)
	}
	att := hist.Messages[0].Attachments[0]
	if att.Kind != "audio" || att.Name != "voice-note.ogg" || strings.Contains(att.URL, "/_t/") {
		t.Fatalf("unexpected audio attachment presentation: %+v", att)
	}

	expectedURL := middleware.TeamPath(team.Slug, fmt.Sprintf("assistant/messages/%s/attachments/0", msgID))
	if att.URL != expectedURL {
		t.Fatalf("expected URL %q, got %q", expectedURL, att.URL)
	}

	streamRes := client.ActingAs(&owner).Get(att.URL).AssertOK()
	if ct := streamRes.Header.Get("Content-Type"); !strings.HasPrefix(ct, "audio/ogg") {
		t.Fatalf("expected audio/ogg Content-Type, got %q", ct)
	}
	if cd := streamRes.Header.Get("Content-Disposition"); !strings.HasPrefix(cd, "inline;") {
		t.Fatalf("expected inline Content-Disposition, got %q", cd)
	}
	if streamRes.Header.Get("Cache-Control") != "private, no-store" || streamRes.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("unexpected security headers: cc=%q xcto=%q", streamRes.Header.Get("Cache-Control"), streamRes.Header.Get("X-Content-Type-Options"))
	}
	if streamRes.Body != string(audioBytes) {
		t.Fatalf("expected audio bytes %q, got %q", string(audioBytes), streamRes.Body)
	}

	// Cross-user access is denied with 404.
	client.ActingAs(&other).Get(att.URL).AssertNotFound()
}

func TestWhatsappVoiceUsesConfiguredDefaultWhenSessionPreferenceUnset(t *testing.T) {
	client := assistantWANewClient(t, true)
	services.From(client.Context()).AIConfig.AudioVoice = services.WhatsAppVoicePrefMale
	owner := client.Create(factories.User)
	team, _ := assistantWASeedWorkspace(t, client, "Cedar Farm", "cedar-farm", enums.WorkspacePlanInvestor, owner)
	const waID = "2348011119022"
	assistantWACreateLinkedSession(t, client, owner, team, waID)

	_, _ = assistantWARegisterMockCloud(client, assistantWAMakeTestOggOpus(), "audio/ogg")
	fakeAI := aitest.New(client).PreventStrayPrompts()
	assistantWAFakeClassification(client)
	aitest.FakeTranscriptions(client).PreventStray().Respond("Check farm status")
	fakeAudio := aitest.FakeAudio(client).PreventStray().
		RespondWithMime([]byte("OggS-male-default"), "audio/ogg")

	aitest.ForAgent(fakeAI, ai.Agent(agents.FarmwellAssistantName), aitest.Text("Cedar Farm is on track."))
	aitest.ForAgent(fakeAI, ai.Agent(agents.SuggestAssistantFollowUpsName), aitest.Structured(agents.FollowUpSuggestions{}))

	ev := assistantWADispatchInbound(t, client, "wamid.voice.default.male", waID, "audio", map[string]any{
		"id": "wamid.voice.default.male", "from": waID, "type": "audio",
		"audio": map[string]any{"id": "media-default-male", "voice": true},
	})
	if ev.Status != "processed" {
		t.Fatalf("expected processed status, got %q (err=%v)", ev.Status, ev.ErrorMessage)
	}
	fakeAudio.AssertGeneratedTimes(1)
	if !fakeAudio.Recorded()[0].IsMale() {
		t.Fatalf("expected configured AI_AUDIO_VOICE=male to apply when session preference is nil, got %+v", fakeAudio.Recorded()[0].Voice)
	}
}

func TestWhatsappProfileVoicePreferenceUsesConfiguredDefault(t *testing.T) {
	client := assistantWANewClient(t, true)
	services.From(client.Context()).AIConfig.AudioVoice = services.WhatsAppVoicePrefMale

	owner := client.Create(factories.User)
	team, _ := assistantWASeedWorkspace(t, client, "Cedar Default Farm", "cedar-default-farm", enums.WorkspacePlanInvestor, owner)
	const waID = "2348011119122"
	session := assistantWACreateLinkedSession(t, client, owner, team, waID)
	if session.VoicePreference != nil {
		t.Fatalf("expected initial session VoicePreference nil, got %v", *session.VoicePreference)
	}

	// 1. Profile Inertia props resolve configured AI_AUDIO_VOICE=male when session preference is unset.
	assistantWAInertiaGet(client.ActingAs(&owner), "/settings/profile").
		AssertOK().
		AssertJSONPath("component", "settings/Profile").
		AssertJSONMatches(func(j *webtest.JSON) {
			j.Equals("props.whatsappAssistant.linked", true)
			j.Equals("props.whatsappAssistant.voicePreference", "male")
			j.Etc()
		})

	// 2. WhatsApp /voice command also reports configured AI_AUDIO_VOICE=male.
	_, rec := assistantWARegisterMockCloud(client, nil, "audio/ogg")
	ev := assistantWADispatchInbound(t, client, "wamid.voice.cmd.default", waID, "text", map[string]any{
		"id": "wamid.voice.cmd.default", "from": waID, "type": "text",
		"text": map[string]any{"body": "/voice"},
	})
	if ev.Status != "processed" {
		t.Fatalf("expected /voice processed, got %q (err=%v)", ev.Status, ev.ErrorMessage)
	}
	msgs, _ := rec.snapshot()
	rawMsgs, _ := json.Marshal(msgs)
	if !strings.Contains(string(rawMsgs), "Voice: *male*") {
		t.Fatalf("expected /voice reply to display configured male default, got %s", string(rawMsgs))
	}

	// 3. First mode-only save for a phone-verified user without a prior session leaves voice_preference NULL.
	phoneUser := client.Create(factories.User)
	phone := "+2348011119123"
	verifiedAt := date.Now(client.Context()).UTC()
	if err := model.Update(client.Context(), &phoneUser, db.Values{
		"phone":             phone,
		"phone_verified_at": verifiedAt,
	}); err != nil {
		t.Fatalf("verify phone user: %v", err)
	}
	phoneUser.Phone = &phone
	phoneUser.PhoneVerifiedAt = &verifiedAt

	client.ActingAs(&phoneUser).WithoutRedirects().
		PatchJSON("/settings/whatsapp-assistant/preferences", map[string]any{
			"voice_reply_mode": "always",
		}).
		AssertRedirect("/settings/profile")

	created, err := model.Query[models.WhatsappAssistantSession]().
		WhereEq("user_id", phoneUser.ID).
		First(client.Context())
	if err != nil {
		t.Fatalf("load created session for phoneUser: %v", err)
	}
	if created.VoicePreference != nil {
		t.Fatalf("expected omitted voice_preference to remain NULL on first save, got %q", *created.VoicePreference)
	}
	assistantWAInertiaGet(client.ActingAs(&phoneUser), "/settings/profile").
		AssertOK().
		AssertJSONMatches(func(j *webtest.JSON) {
			j.Equals("props.whatsappAssistant.voiceReplyMode", "always")
			j.Equals("props.whatsappAssistant.voicePreference", "male")
			j.Etc()
		})
}

func TestWhatsappStandaloneTTSChargesStarterQuota(t *testing.T) {
	client := assistantWANewClient(t, true)
	services.From(client.Context()).Billing.StarterAIMonthlyLimit = 1

	owner := client.Create(factories.User)
	team, _ := assistantWASeedWorkspace(t, client, "Starter Voice Farm", "starter-voice-farm", enums.WorkspacePlanStarter, owner)
	if _, err := db.Table("team_members").WhereEq("user_id", owner.ID).Where("team_id", "!=", team.ID).Delete(client.Context()); err != nil {
		t.Fatalf("remove default personal team membership: %v", err)
	}
	const waID = "2348011119033"
	session := assistantWACreateLinkedSession(t, client, owner, team, waID)
	if err := model.Update(client.Context(), &session, db.Values{"voice_reply_mode": services.WhatsAppVoiceModeAlways}); err != nil {
		t.Fatalf("set voice_reply_mode=always: %v", err)
	}

	_, _ = assistantWARegisterMockCloud(client, nil, "audio/ogg")
	fakeAudio := aitest.FakeAudio(client).PreventStray().
		RespondWithMime([]byte("OggS-all-farms-tts"), "audio/ogg")

	// First "all my farms" turn synthesizes TTS and consumes the 1 monthly Starter prompt.
	ev1 := assistantWADispatchInbound(t, client, "wamid.starter.all.1", waID, "text", map[string]any{
		"id": "wamid.starter.all.1", "from": waID, "type": "text",
		"text": map[string]any{"body": "all my farms"},
	})
	if ev1.Status != "processed" {
		t.Fatalf("expected first event processed, got %q (err=%v)", ev1.Status, ev1.ErrorMessage)
	}
	fakeAudio.AssertGeneratedTimes(1)

	ent, err := teamactions.ResolveWorkspaceEntitlement(client.Context(), &team)
	if err != nil {
		t.Fatalf("ResolveWorkspaceEntitlement: %v", err)
	}
	if ent.CanUseAssistant || ent.StarterAIPromptsUsed != 1 {
		t.Fatalf("expected Starter quota exhausted (used=1, canUse=false), got used=%d canUse=%v", ent.StarterAIPromptsUsed, ent.CanUseAssistant)
	}

	// Second "all my farms" turn is blocked before invoking paid TTS again.
	ev2 := assistantWADispatchInbound(t, client, "wamid.starter.all.2", waID, "text", map[string]any{
		"id": "wamid.starter.all.2", "from": waID, "type": "text",
		"text": map[string]any{"body": "all my farms"},
	})
	if ev2.Status != "ignored" {
		t.Fatalf("expected second event ignored after quota exhausted, got %q", ev2.Status)
	}
	fakeAudio.AssertGeneratedTimes(1)
}

func TestWhatsappCommandOnlySTTChargesStarterQuota(t *testing.T) {
	client := assistantWANewClient(t, true)
	services.From(client.Context()).Billing.StarterAIMonthlyLimit = 1

	owner := client.Create(factories.User)
	team, _ := assistantWASeedWorkspace(t, client, "Starter STT Farm", "starter-stt-farm", enums.WorkspacePlanStarter, owner)
	if _, err := db.Table("team_members").WhereEq("user_id", owner.ID).Where("team_id", "!=", team.ID).Delete(client.Context()); err != nil {
		t.Fatalf("remove default personal team membership: %v", err)
	}
	const waID = "2348011119044"
	assistantWACreateLinkedSession(t, client, owner, team, waID)

	_, _ = assistantWARegisterMockCloud(client, assistantWAMakeTestOggOpus(), "audio/ogg")
	fakeSTT := aitest.FakeTranscriptions(client).PreventStray().Respond("/help")

	// First voice note transcribes to "/help" (command-only) and consumes the 1 monthly Starter prompt.
	ev1 := assistantWADispatchInbound(t, client, "wamid.starter.stt.1", waID, "audio", map[string]any{
		"id": "wamid.starter.stt.1", "from": waID, "type": "audio",
		"audio": map[string]any{"id": "media-stt-cmd-1", "voice": true},
	})
	if ev1.Status != "processed" {
		t.Fatalf("expected first voice command processed, got %q (err=%v)", ev1.Status, ev1.ErrorMessage)
	}
	fakeSTT.AssertGeneratedTimes(1)

	ent, err := teamactions.ResolveWorkspaceEntitlement(client.Context(), &team)
	if err != nil {
		t.Fatalf("ResolveWorkspaceEntitlement: %v", err)
	}
	if ent.CanUseAssistant || ent.StarterAIPromptsUsed != 1 {
		t.Fatalf("expected Starter quota exhausted by command-only STT (used=1, canUse=false), got used=%d canUse=%v", ent.StarterAIPromptsUsed, ent.CanUseAssistant)
	}

	// Second voice note is blocked before invoking paid STT again.
	ev2 := assistantWADispatchInbound(t, client, "wamid.starter.stt.2", waID, "audio", map[string]any{
		"id": "wamid.starter.stt.2", "from": waID, "type": "audio",
		"audio": map[string]any{"id": "media-stt-cmd-2", "voice": true},
	})
	if ev2.Status != "ignored" {
		t.Fatalf("expected second voice command ignored after quota exhausted, got %q", ev2.Status)
	}
	fakeSTT.AssertGeneratedTimes(1)
}

func TestWhatsappVoiceAllFarmsUnsupportedTTSFormatChargesOnce(t *testing.T) {
	client := assistantWANewClient(t, true)
	services.From(client.Context()).Billing.StarterAIMonthlyLimit = 2

	owner := client.Create(factories.User)
	team, _ := assistantWASeedWorkspace(t, client, "Starter WAV Farm", "starter-wav-farm", enums.WorkspacePlanStarter, owner)
	if _, err := db.Table("team_members").WhereEq("user_id", owner.ID).Where("team_id", "!=", team.ID).Delete(client.Context()); err != nil {
		t.Fatalf("remove default personal team membership: %v", err)
	}
	const waID = "2348011119055"
	assistantWACreateLinkedSession(t, client, owner, team, waID)

	_, _ = assistantWARegisterMockCloud(client, assistantWAMakeTestOggOpus(), "audio/ogg")
	fakeSTT := aitest.FakeTranscriptions(client).PreventStray().Respond("all my farms")
	fakeAudio := aitest.FakeAudio(client).PreventStray().RespondWithMime([]byte("RIFF-wav-bytes"), "audio/wav")

	ev := assistantWADispatchInbound(t, client, "wamid.starter.wav.1", waID, "audio", map[string]any{
		"id": "wamid.starter.wav.1", "from": waID, "type": "audio",
		"audio": map[string]any{"id": "media-wav-1", "voice": true},
	})
	if ev.Status != "processed" {
		t.Fatalf("expected event processed, got %q (err=%v)", ev.Status, ev.ErrorMessage)
	}
	fakeSTT.AssertGeneratedTimes(1)
	fakeAudio.AssertGeneratedTimes(1)

	ent, err := teamactions.ResolveWorkspaceEntitlement(client.Context(), &team)
	if err != nil {
		t.Fatalf("ResolveWorkspaceEntitlement: %v", err)
	}
	if !ent.CanUseAssistant || ent.StarterAIPromptsUsed != 1 {
		t.Fatalf("expected unsupported TTS format on voice all-farms turn to charge once (used=1, canUse=true), got used=%d canUse=%v", ent.StarterAIPromptsUsed, ent.CanUseAssistant)
	}
}

func TestWhatsappAmbiguousVoiceClarificationChargesOnceOnStarter(t *testing.T) {
	client := assistantWANewClient(t, true)
	services.From(client.Context()).Billing.StarterAIMonthlyLimit = 1

	owner := client.Create(factories.User)
	teamA, _ := assistantWASeedWorkspace(t, client, "Sunrise North Farm", "sunrise-north-farm", enums.WorkspacePlanStarter, owner)
	teamB, _ := assistantWASeedWorkspace(t, client, "Sunrise South Farm", "sunrise-south-farm", enums.WorkspacePlanStarter, owner)
	if _, err := db.Table("team_members").WhereEq("user_id", owner.ID).Where("team_id", "!=", teamA.ID).Where("team_id", "!=", teamB.ID).Delete(client.Context()); err != nil {
		t.Fatalf("remove default personal team membership: %v", err)
	}
	const waID = "2348011119066"
	assistantWACreateLinkedSession(t, client, owner, teamA, waID)

	_, _ = assistantWARegisterMockCloud(client, assistantWAMakeTestOggOpus(), "audio/ogg")
	fakeAI := aitest.New(client).PreventStrayPrompts()
	assistantWAFakeClassification(client)
	fakeSTT := aitest.FakeTranscriptions(client).PreventStray().Respond("Check balance on Sunrise Farm")
	aitest.FakeAudio(client).PreventStray().RespondWithMime([]byte("OggS-ambig-reply"), "audio/ogg")

	// 1. Ambiguous voice note reserves 1 Starter prompt immediately (prevents uncharged abandonment spam).
	ev1 := assistantWADispatchInbound(t, client, "wamid.starter.ambig.1", waID, "audio", map[string]any{
		"id": "wamid.starter.ambig.1", "from": waID, "type": "audio",
		"audio": map[string]any{"id": "media-ambig-1", "voice": true},
	})
	if ev1.Status != "processed" {
		t.Fatalf("expected ambiguous voice note processed, got %q (err=%v)", ev1.Status, ev1.ErrorMessage)
	}
	fakeSTT.AssertGeneratedTimes(1)

	entA, err := teamactions.ResolveWorkspaceEntitlement(client.Context(), &teamA)
	if err != nil {
		t.Fatalf("ResolveWorkspaceEntitlement teamA after ev1: %v", err)
	}
	if entA.StarterAIPromptsUsed != 1 || entA.CanUseAssistant {
		t.Fatalf("expected ambiguous voice note to reserve 1 Starter prompt on teamA (used=1, canUse=false), got used=%d canUse=%v", entA.StarterAIPromptsUsed, entA.CanUseAssistant)
	}

	// 2. Answering "1" selects teamA and executes the agent turn, releasing the STT reservation so total stays 1.
	aitest.ForAgent(fakeAI, ai.Agent(agents.FarmwellAssistantName), aitest.Text("Balance is ₦50,000."))
	aitest.ForAgent(fakeAI, ai.Agent(agents.SuggestAssistantFollowUpsName), aitest.Structured(agents.FollowUpSuggestions{}))
	ev2 := assistantWADispatchInbound(t, client, "wamid.starter.ambig.2", waID, "text", map[string]any{
		"id": "wamid.starter.ambig.2", "from": waID, "type": "text",
		"text": map[string]any{"body": "1"},
	})
	if ev2.Status != "processed" {
		t.Fatalf("expected clarification answer processed, got %q (err=%v)", ev2.Status, ev2.ErrorMessage)
	}

	entA, err = teamactions.ResolveWorkspaceEntitlement(client.Context(), &teamA)
	if err != nil {
		t.Fatalf("ResolveWorkspaceEntitlement teamA after ev2: %v", err)
	}
	entB, err := teamactions.ResolveWorkspaceEntitlement(client.Context(), &teamB)
	if err != nil {
		t.Fatalf("ResolveWorkspaceEntitlement teamB after ev2: %v", err)
	}
	if entA.StarterAIPromptsUsed != 1 || entA.CanUseAssistant {
		t.Fatalf("expected answered clarification on teamA to charge once total (used=1, canUse=false), got used=%d canUse=%v", entA.StarterAIPromptsUsed, entA.CanUseAssistant)
	}
	if entB.StarterAIPromptsUsed != 0 {
		t.Fatalf("expected teamB unaffected (used=0), got used=%d", entB.StarterAIPromptsUsed)
	}
	standaloneSTTCount, err := db.Table("ai_usage_events").
		WhereEq("team_id", teamA.ID).
		WhereEq("feature", enums.AiUsageFeatureWhatsappTranscription.String()).
		WhereEq("agent_class", enums.WhatsappStandaloneVoiceUsageClass).
		Count(client.Context())
	if err != nil {
		t.Fatalf("count standalone STT usage events: %v", err)
	}
	if standaloneSTTCount != 0 {
		t.Fatalf("expected teamA standalone STT reservation released (0), got %d", standaloneSTTCount)
	}
}

func TestWhatsappAmbiguousVoiceClarificationSucceedsWhenAllOtherTeamsExhausted(t *testing.T) {
	client := assistantWANewClient(t, true)
	services.From(client.Context()).Billing.StarterAIMonthlyLimit = 1

	owner := client.Create(factories.User)
	teamA, _ := assistantWASeedWorkspace(t, client, "Sunrise North Farm", "sunrise-north-farm", enums.WorkspacePlanStarter, owner)
	teamB, _ := assistantWASeedWorkspace(t, client, "Sunrise South Farm", "sunrise-south-farm", enums.WorkspacePlanStarter, owner)
	if _, err := db.Table("team_members").WhereEq("user_id", owner.ID).Where("team_id", "!=", teamA.ID).Where("team_id", "!=", teamB.ID).Delete(client.Context()); err != nil {
		t.Fatalf("remove default personal team membership: %v", err)
	}
	const waID = "2348011119077"
	assistantWACreateLinkedSession(t, client, owner, teamA, waID)

	_, _ = assistantWARegisterMockCloud(client, assistantWAMakeTestOggOpus(), "audio/ogg")
	fakeAI := aitest.New(client).PreventStrayPrompts()
	assistantWAFakeClassification(client)
	fakeSTT := aitest.FakeTranscriptions(client).PreventStray().Respond("Check balance on Sunrise Farm")
	aitest.FakeAudio(client).PreventStray().RespondWithMime([]byte("OggS-ambig-reply"), "audio/ogg")

	// 1. Ambiguous voice note reserves teamA's 1/1 monthly Starter prompt.
	ev1 := assistantWADispatchInbound(t, client, "wamid.starter.exhausted.1", waID, "audio", map[string]any{
		"id": "wamid.starter.exhausted.1", "from": waID, "type": "audio",
		"audio": map[string]any{"id": "media-exhausted-1", "voice": true},
	})
	if ev1.Status != "processed" {
		t.Fatalf("expected ambiguous voice note processed, got %q (err=%v)", ev1.Status, ev1.ErrorMessage)
	}
	fakeSTT.AssertGeneratedTimes(1)

	// 2. Exhaust teamB as well so resolveActiveTeam returns nil.
	exhaustEvent := models.AiUsageEvent{
		InvocationID:  "exhaust-team-b-1",
		TeamID:        &teamB.ID,
		UserID:        &owner.ID,
		Feature:       enums.AiUsageFeatureWhatsappAssistant.String(),
		AgentClass:    "App\\Ai\\Agents\\FarmwellAssistant",
		Provider:      "openai",
		ModelName:     "gpt-4o-mini",
		Status:        "completed",
		PricingStatus: "priced",
		OccurredAt:    date.Now(client.Context()).UTC(),
	}
	if err := model.Create(client.Context(), &exhaustEvent); err != nil {
		t.Fatalf("create teamB exhaust usage event: %v", err)
	}

	entA, err := teamactions.ResolveWorkspaceEntitlement(client.Context(), &teamA)
	if err != nil {
		t.Fatalf("ResolveWorkspaceEntitlement teamA before replies: %v", err)
	}
	entB, err := teamactions.ResolveWorkspaceEntitlement(client.Context(), &teamB)
	if err != nil {
		t.Fatalf("ResolveWorkspaceEntitlement teamB before replies: %v", err)
	}
	if entA.CanUseAssistant || entB.CanUseAssistant {
		t.Fatalf("expected both teams exhausted before replies, got teamA.canUse=%v teamB.canUse=%v", entA.CanUseAssistant, entB.CanUseAssistant)
	}

	// 3. Unrelated text must still be ignored and keep teamA's reservation intact.
	evUnrelated := assistantWADispatchInbound(t, client, "wamid.starter.exhausted.unrelated", waID, "text", map[string]any{
		"id": "wamid.starter.exhausted.unrelated", "from": waID, "type": "text",
		"text": map[string]any{"body": "hello"},
	})
	if evUnrelated.Status != "ignored" {
		t.Fatalf("expected unrelated text ignored while all teams exhausted, got %q", evUnrelated.Status)
	}
	entA, err = teamactions.ResolveWorkspaceEntitlement(client.Context(), &teamA)
	if err != nil {
		t.Fatalf("ResolveWorkspaceEntitlement teamA after unrelated: %v", err)
	}
	if entA.StarterAIPromptsUsed != 1 || entA.CanUseAssistant {
		t.Fatalf("expected teamA reservation intact after unrelated text (used=1, canUse=false), got used=%d canUse=%v", entA.StarterAIPromptsUsed, entA.CanUseAssistant)
	}
	standaloneSTTCount, err := db.Table("ai_usage_events").
		WhereEq("team_id", teamA.ID).
		WhereEq("feature", enums.AiUsageFeatureWhatsappTranscription.String()).
		WhereEq("agent_class", enums.WhatsappStandaloneVoiceUsageClass).
		Count(client.Context())
	if err != nil {
		t.Fatalf("count standalone STT after unrelated: %v", err)
	}
	if standaloneSTTCount != 1 {
		t.Fatalf("expected teamA standalone STT reservation intact (1), got %d", standaloneSTTCount)
	}

	// 4. Selecting teamA ("1") releases the held reservation, executes the agent turn, and charges 1 total.
	aitest.ForAgent(fakeAI, ai.Agent(agents.FarmwellAssistantName), aitest.Text("Balance is ₦50,000."))
	aitest.ForAgent(fakeAI, ai.Agent(agents.SuggestAssistantFollowUpsName), aitest.Structured(agents.FollowUpSuggestions{}))
	ev2 := assistantWADispatchInbound(t, client, "wamid.starter.exhausted.2", waID, "text", map[string]any{
		"id": "wamid.starter.exhausted.2", "from": waID, "type": "text",
		"text": map[string]any{"body": "1"},
	})
	if ev2.Status != "processed" {
		t.Fatalf("expected clarification answer processed when all other teams exhausted, got %q (err=%v)", ev2.Status, ev2.ErrorMessage)
	}

	entA, err = teamactions.ResolveWorkspaceEntitlement(client.Context(), &teamA)
	if err != nil {
		t.Fatalf("ResolveWorkspaceEntitlement teamA after ev2: %v", err)
	}
	if entA.StarterAIPromptsUsed != 1 || entA.CanUseAssistant {
		t.Fatalf("expected teamA charged once total (used=1, canUse=false), got used=%d canUse=%v", entA.StarterAIPromptsUsed, entA.CanUseAssistant)
	}
	standaloneSTTCount, err = db.Table("ai_usage_events").
		WhereEq("team_id", teamA.ID).
		WhereEq("feature", enums.AiUsageFeatureWhatsappTranscription.String()).
		WhereEq("agent_class", enums.WhatsappStandaloneVoiceUsageClass).
		Count(client.Context())
	if err != nil {
		t.Fatalf("count standalone STT after ev2: %v", err)
	}
	if standaloneSTTCount != 0 {
		t.Fatalf("expected teamA standalone STT reservation released (0), got %d", standaloneSTTCount)
	}
}

func TestWhatsappAmbiguousVoiceClarificationPreservesPickerIndexWhenOption1Exhausted(t *testing.T) {
	client := assistantWANewClient(t, true)
	services.From(client.Context()).Billing.StarterAIMonthlyLimit = 1

	owner := client.Create(factories.User)
	teamA, _ := assistantWASeedWorkspace(t, client, "Sunrise Alpha Farm", "sunrise-alpha-farm", enums.WorkspacePlanStarter, owner)
	teamB, _ := assistantWASeedWorkspace(t, client, "Sunrise Beta Farm", "sunrise-beta-farm", enums.WorkspacePlanStarter, owner)
	if _, err := db.Table("team_members").WhereEq("user_id", owner.ID).Where("team_id", "!=", teamA.ID).Where("team_id", "!=", teamB.ID).Delete(client.Context()); err != nil {
		t.Fatalf("remove default personal team membership: %v", err)
	}
	const waID = "2348011119088"
	assistantWACreateLinkedSession(t, client, owner, teamB, waID)

	_, rec := assistantWARegisterMockCloud(client, assistantWAMakeTestOggOpus(), "audio/ogg")
	fakeAI := aitest.New(client).PreventStrayPrompts()
	assistantWAFakeClassification(client)
	fakeSTT := aitest.FakeTranscriptions(client).PreventStray().Respond("Check balance on Sunrise Farm")
	aitest.FakeAudio(client).PreventStray().RespondWithMime([]byte("OggS-ambig-index-reply"), "audio/ogg")

	// 1. Ambiguous voice note reserves teamB's 1/1 monthly Starter prompt.
	ev1 := assistantWADispatchInbound(t, client, "wamid.starter.idx.1", waID, "audio", map[string]any{
		"id": "wamid.starter.idx.1", "from": waID, "type": "audio",
		"audio": map[string]any{"id": "media-idx-1", "voice": true},
	})
	if ev1.Status != "processed" {
		t.Fatalf("expected ambiguous voice note processed, got %q (err=%v)", ev1.Status, ev1.ErrorMessage)
	}
	fakeSTT.AssertGeneratedTimes(1)

	// Confirm the picker ordering so we know which index corresponds to teamA (other) vs teamB (reserved).
	msgs, _ := rec.snapshot()
	var optionIDs []int64
	for _, m := range msgs {
		if m["type"] != "interactive" {
			continue
		}
		inter, _ := m["interactive"].(map[string]any)
		action, _ := inter["action"].(map[string]any)
		if buttons, ok := action["buttons"].([]any); ok {
			for _, btn := range buttons {
				btnMap, _ := btn.(map[string]any)
				replyMap, _ := btnMap["reply"].(map[string]any)
				idStr, _ := replyMap["id"].(string)
				if strings.HasPrefix(idStr, "wa_clarify:") {
					parts := strings.SplitN(idStr, ":", 3)
					if len(parts) == 3 {
						if tid, err := strconv.ParseInt(parts[2], 10, 64); err == nil {
							optionIDs = append(optionIDs, tid)
						}
					}
				}
			}
		}
		sections, _ := action["sections"].([]any)
		for _, sec := range sections {
			secMap, _ := sec.(map[string]any)
			rows, _ := secMap["rows"].([]any)
			for _, row := range rows {
				rowMap, _ := row.(map[string]any)
				idStr, _ := rowMap["id"].(string)
				if strings.HasPrefix(idStr, "wa_clarify:") {
					parts := strings.SplitN(idStr, ":", 3)
					if len(parts) == 3 {
						if tid, err := strconv.ParseInt(parts[2], 10, 64); err == nil {
							optionIDs = append(optionIDs, tid)
						}
					}
				}
			}
		}
	}
	if len(optionIDs) != 2 {
		t.Fatalf("expected 2 clarification picker options, got %v (msgs=%+v)", optionIDs, msgs)
	}
	var reservedIdx, otherIdx int
	var otherTeam *models.Team
	for i, tid := range optionIDs {
		if tid == teamB.ID {
			reservedIdx = i + 1
		} else if tid == teamA.ID {
			otherIdx = i + 1
			otherTeam = &teamA
		}
	}
	if reservedIdx == 0 || otherIdx == 0 || otherTeam == nil {
		t.Fatalf("expected both teamA (%d) and teamB (%d) in picker options %v", teamA.ID, teamB.ID, optionIDs)
	}

	// 2. Exhaust the non-reserved team so only releasing teamB's reservation unlocks teamB.
	exhaustEvent := models.AiUsageEvent{
		InvocationID:  "exhaust-other-team-idx-1",
		TeamID:        &otherTeam.ID,
		UserID:        &owner.ID,
		Feature:       enums.AiUsageFeatureWhatsappAssistant.String(),
		AgentClass:    "App\\Ai\\Agents\\FarmwellAssistant",
		Provider:      "openai",
		ModelName:     "gpt-4o-mini",
		Status:        "completed",
		PricingStatus: "priced",
		OccurredAt:    date.Now(client.Context()).UTC(),
	}
	if err := model.Create(client.Context(), &exhaustEvent); err != nil {
		t.Fatalf("create otherTeam exhaust usage event: %v", err)
	}

	// 3. Replying with the exhausted option's index must NOT execute on teamB or drop its reservation.
	evWrong := assistantWADispatchInbound(t, client, "wamid.starter.idx.wrong", waID, "text", map[string]any{
		"id": "wamid.starter.idx.wrong", "from": waID, "type": "text",
		"text": map[string]any{"body": strconv.Itoa(otherIdx)},
	})
	if evWrong.Status != "ignored" {
		t.Fatalf("expected exhausted option %d reply ignored (not remapped to teamB option %d), got %q", otherIdx, reservedIdx, evWrong.Status)
	}
	standaloneSTTCount, err := db.Table("ai_usage_events").
		WhereEq("team_id", teamB.ID).
		WhereEq("feature", enums.AiUsageFeatureWhatsappTranscription.String()).
		WhereEq("agent_class", enums.WhatsappStandaloneVoiceUsageClass).
		Count(client.Context())
	if err != nil {
		t.Fatalf("count standalone STT after wrong index: %v", err)
	}
	if standaloneSTTCount != 1 {
		t.Fatalf("expected teamB standalone STT reservation intact (1) after wrong index, got %d", standaloneSTTCount)
	}

	// 4. Replying with teamB's original picker index succeeds and charges 1 total on teamB.
	aitest.ForAgent(fakeAI, ai.Agent(agents.FarmwellAssistantName), aitest.Text("Balance is ₦50,000."))
	aitest.ForAgent(fakeAI, ai.Agent(agents.SuggestAssistantFollowUpsName), aitest.Structured(agents.FollowUpSuggestions{}))
	evRight := assistantWADispatchInbound(t, client, "wamid.starter.idx.right", waID, "text", map[string]any{
		"id": "wamid.starter.idx.right", "from": waID, "type": "text",
		"text": map[string]any{"body": strconv.Itoa(reservedIdx)},
	})
	if evRight.Status != "processed" {
		t.Fatalf("expected original reserved option %d reply processed, got %q (err=%v)", reservedIdx, evRight.Status, evRight.ErrorMessage)
	}

	entB, err := teamactions.ResolveWorkspaceEntitlement(client.Context(), &teamB)
	if err != nil {
		t.Fatalf("ResolveWorkspaceEntitlement teamB after evRight: %v", err)
	}
	if entB.StarterAIPromptsUsed != 1 || entB.CanUseAssistant {
		t.Fatalf("expected teamB charged once total (used=1, canUse=false), got used=%d canUse=%v", entB.StarterAIPromptsUsed, entB.CanUseAssistant)
	}
	standaloneSTTCount, err = db.Table("ai_usage_events").
		WhereEq("team_id", teamB.ID).
		WhereEq("feature", enums.AiUsageFeatureWhatsappTranscription.String()).
		WhereEq("agent_class", enums.WhatsappStandaloneVoiceUsageClass).
		Count(client.Context())
	if err != nil {
		t.Fatalf("count standalone STT after evRight: %v", err)
	}
	if standaloneSTTCount != 0 {
		t.Fatalf("expected teamB standalone STT reservation released (0), got %d", standaloneSTTCount)
	}
}

func TestWhatsappVoiceNoteRejectsExcessiveDuration(t *testing.T) {
	client := assistantWANewClient(t, true)
	services.From(client.Context()).Billing.StarterAIMonthlyLimit = 2

	owner := client.Create(factories.User)
	team, _ := assistantWASeedWorkspace(t, client, "Duration Guard Farm", "duration-guard-farm", enums.WorkspacePlanStarter, owner)
	if _, err := db.Table("team_members").WhereEq("user_id", owner.ID).Where("team_id", "!=", team.ID).Delete(client.Context()); err != nil {
		t.Fatalf("remove default personal team membership: %v", err)
	}
	const waID = "2348011119099"
	assistantWACreateLinkedSession(t, client, owner, team, waID)

	// 1. Valid 200s AMR-NB payload (~130 KiB, well under 2 MiB) is rejected before calling STT or charging quota.
	amrFrame := append([]byte{0x04}, make([]byte, 12)...)
	longAMR := append([]byte("#!AMR\n"), bytes.Repeat(amrFrame, 10000)...)
	_, rec := assistantWARegisterMockCloud(client, longAMR, "audio/amr")
	fakeSTT := aitest.FakeTranscriptions(client).PreventStray().Respond(strings.Repeat("a", 5000))
	assistantWAFakeClassification(client)

	ev1 := assistantWADispatchInbound(t, client, "wamid.duration.long.1", waID, "audio", map[string]any{
		"id": "wamid.duration.long.1", "from": waID, "type": "audio",
		"audio": map[string]any{"id": "media-long-amr-1", "voice": true},
	})
	if ev1.Status != "ignored" {
		t.Fatalf("expected long AMR-NB voice note ignored, got %q (err=%v)", ev1.Status, ev1.ErrorMessage)
	}
	fakeSTT.AssertGeneratedTimes(0)
	ent, err := teamactions.ResolveWorkspaceEntitlement(client.Context(), &team)
	if err != nil {
		t.Fatalf("ResolveWorkspaceEntitlement after long AMR: %v", err)
	}
	if ent.StarterAIPromptsUsed != 0 {
		t.Fatalf("expected 0 Starter prompts consumed when rejected before STT, got %d", ent.StarterAIPromptsUsed)
	}
	msgs, _ := rec.snapshot()
	var sawDurationErr bool
	for _, m := range msgs {
		if m["type"] == "text" {
			txt, _ := m["text"].(map[string]any)
			body, _ := txt["body"].(string)
			if strings.Contains(body, "3 minutes") {
				sawDurationErr = true
			}
		}
	}
	if !sawDurationErr {
		t.Fatalf("expected duration rejection message mentioning \"3 minutes\", got %+v", msgs)
	}
}

func TestWhatsappVoiceNoteCapsTranscriptLength(t *testing.T) {
	client := assistantWANewClient(t, true)
	services.From(client.Context()).Billing.StarterAIMonthlyLimit = 2

	owner := client.Create(factories.User)
	team, _ := assistantWASeedWorkspace(t, client, "Transcript Cap Farm", "transcript-cap-farm", enums.WorkspacePlanStarter, owner)
	if _, err := db.Table("team_members").WhereEq("user_id", owner.ID).Where("team_id", "!=", team.ID).Delete(client.Context()); err != nil {
		t.Fatalf("remove default personal team membership: %v", err)
	}
	const waID = "2348011119100"
	assistantWACreateLinkedSession(t, client, owner, team, waID)

	amrFrame := append([]byte{0x04}, make([]byte, 12)...)
	shortAMR := append([]byte("#!AMR\n"), bytes.Repeat(amrFrame, 50)...) // 1s
	_, _ = assistantWARegisterMockCloud(client, shortAMR, "audio/amr")
	fakeSTT := aitest.FakeTranscriptions(client).PreventStray().Respond(strings.Repeat("a", 5000))
	fakeAI := aitest.New(client).PreventStrayPrompts()
	assistantWAFakeClassification(client)
	aitest.FakeAudio(client).PreventStray().RespondWithMime([]byte("OggS-cap-reply"), "audio/ogg")
	aitest.ForAgent(fakeAI, ai.Agent(agents.FarmwellAssistantName), aitest.Text("Got it."))
	aitest.ForAgent(fakeAI, ai.Agent(agents.SuggestAssistantFollowUpsName), aitest.Structured(agents.FollowUpSuggestions{}))

	ev := assistantWADispatchInbound(t, client, "wamid.duration.short.2", waID, "audio", map[string]any{
		"id": "wamid.duration.short.2", "from": waID, "type": "audio",
		"audio": map[string]any{"id": "media-short-amr-2", "voice": true},
	})
	if ev.Status != "processed" {
		t.Fatalf("expected short AMR-NB voice note processed, got %q (err=%v)", ev.Status, ev.ErrorMessage)
	}
	fakeSTT.AssertGeneratedTimes(1)
	var sawAssistantPrompt bool
	for _, p := range fakeAI.Requests() {
		if p.Agent != agents.FarmwellAssistantName {
			continue
		}
		sawAssistantPrompt = true
		if n := utf8.RuneCountInString(p.LastUserText()); n > services.WhatsAppMaxTranscriptRunes {
			t.Fatalf("expected assistant prompt capped at %d runes, got %d", services.WhatsAppMaxTranscriptRunes, n)
		}
	}
	if !sawAssistantPrompt {
		t.Fatalf("expected FarmwellAssistant prompt to be recorded")
	}
}

func TestPrepareVoiceScriptPreservesFencedTableDataForSummarizer(t *testing.T) {
	client := assistantWANewClient(t, true)
	fakeAI := aitest.New(client).PreventStrayPrompts()
	fakeAI.Respond(aitest.Text("Feed cost was 77,500 naira and water cost was 12,000 naira."))

	raw := strings.Join([]string{
		"Cost breakdown:",
		"```",
		"Item     Amount",
		"Feed     NGN 77,500.00",
		"Water    NGN 12,000.00",
		"```",
	}, "\n")

	script := services.PrepareVoiceScript(client.Context(), raw)
	fakeAI.AssertPromptedCount(1)
	fakeAI.AssertPromptedText("77,500 naira")
	fakeAI.AssertPromptedText("12,000 naira")
	if !strings.Contains(script, "77,500 naira") {
		t.Fatalf("expected summarized spoken script with table metrics, got %q", script)
	}
}

func TestWhatsappVoiceClarificationPreservesOriginalVoiceContext(t *testing.T) {
	client := assistantWANewClient(t, true)
	owner := client.Create(factories.User)
	teamA, _ := assistantWASeedWorkspace(t, client, "Sunrise North Farm", "sunrise-north-farm", enums.WorkspacePlanInvestor, owner)
	_, _ = assistantWASeedWorkspace(t, client, "Sunrise South Farm", "sunrise-south-farm", enums.WorkspacePlanPro, owner)
	const waID = "2348011119010"
	assistantWACreateLinkedSession(t, client, owner, teamA, waID)

	_, rec := assistantWARegisterMockCloud(client, assistantWAMakeTestOggOpus(), "audio/ogg")
	fakeAI := aitest.New(client).PreventStrayPrompts()
	assistantWAFakeClassification(client)
	aitest.FakeTranscriptions(client).PreventStray().
		Respond("Check balance on Sunrise Farm").
		Respond("1")
	fakeAudio := aitest.FakeAudio(client).PreventStray().
		RespondWithMime([]byte("OggS-clarify-reply"), "audio/ogg")

	// 1. Voice note triggers workspace clarification (quote must be shown on picker).
	ev1 := assistantWADispatchInbound(t, client, "wamid.voice.clarify.1", waID, "audio", map[string]any{
		"id": "wamid.voice.clarify.1", "from": waID, "type": "audio",
		"audio": map[string]any{"id": "media-clarify-1", "voice": true},
	})
	if ev1.Status != "processed" {
		t.Fatalf("expected processed status on clarification prompt, got %q", ev1.Status)
	}
	msgs, _ := rec.snapshot()
	var sawPickerQuote bool
	for _, m := range msgs {
		if m["type"] == "interactive" {
			raw, _ := json.Marshal(m)
			if strings.Contains(string(raw), "Check balance on Sunrise Farm") && strings.Contains(string(raw), "wa_clarify:") {
				sawPickerQuote = true
			}
		}
	}
	if !sawPickerQuote {
		t.Fatalf("expected clarification picker to quote voice transcript, got %+v", msgs)
	}

	// 2. Replying in text ("1") must preserve original voice note's voice-reply flag and transcript quote.
	rec.reset()
	aitest.ForAgent(fakeAI, ai.Agent(agents.FarmwellAssistantName), aitest.Text("Balance is **₦50,000**."))
	aitest.ForAgent(fakeAI, ai.Agent(agents.SuggestAssistantFollowUpsName), aitest.Structured(agents.FollowUpSuggestions{}))
	ev2 := assistantWADispatchInbound(t, client, "wamid.text.clarify.1", waID, "text", map[string]any{
		"id": "wamid.text.clarify.1", "from": waID, "type": "text",
		"text": map[string]any{"body": "1"},
	})
	if ev2.Status != "processed" {
		t.Fatalf("expected processed status on clarification answer, got %q", ev2.Status)
	}
	fakeAudio.AssertGeneratedTimes(1)
	msgs, _ = rec.snapshot()
	var sawAudio, sawOrigQuote bool
	for _, m := range msgs {
		if m["type"] == "audio" {
			sawAudio = true
		}
		if m["type"] == "text" {
			txt, _ := m["text"].(map[string]any)
			body, _ := txt["body"].(string)
			if strings.Contains(body, `> 🎙️ _"Check balance on Sunrise Farm"_`) {
				sawOrigQuote = true
			}
		}
	}
	if !sawAudio || !sawOrigQuote {
		t.Fatalf("expected voice reply and original transcript quote after text clarification, got sawAudio=%v sawOrigQuote=%v msgs=%+v", sawAudio, sawOrigQuote, msgs)
	}

	// 3. Text prompt triggers clarification; clarifying via voice ("1") must NOT quote "1" or attach "1" audio.
	rec.reset()
	ev3 := assistantWADispatchInbound(t, client, "wamid.text.clarify.2", waID, "text", map[string]any{
		"id": "wamid.text.clarify.2", "from": waID, "type": "text",
		"text": map[string]any{"body": "Check tasks on Sunrise Farm"},
	})
	if ev3.Status != "processed" {
		t.Fatalf("expected processed status on text clarification prompt, got %q", ev3.Status)
	}
	aitest.ForAgent(fakeAI, ai.Agent(agents.FarmwellAssistantName), aitest.Text("No overdue tasks."))
	aitest.ForAgent(fakeAI, ai.Agent(agents.SuggestAssistantFollowUpsName), aitest.Structured(agents.FollowUpSuggestions{}))
	ev4 := assistantWADispatchInbound(t, client, "wamid.voice.clarify.2", waID, "audio", map[string]any{
		"id": "wamid.voice.clarify.2", "from": waID, "type": "audio",
		"audio": map[string]any{"id": "media-clarify-2", "voice": true},
	})
	if ev4.Status != "processed" {
		t.Fatalf("expected processed status on voice clarification answer, got %q", ev4.Status)
	}
	msgs, _ = rec.snapshot()
	for _, m := range msgs {
		if m["type"] == "text" {
			txt, _ := m["text"].(map[string]any)
			body, _ := txt["body"].(string)
			if strings.Contains(body, `_"1"_`) {
				t.Fatalf("expected clarification reply NOT to quote turn-2 audio \"1\", got %q", body)
			}
		}
	}

	// ev1's standalone clarification STT reservation was released when ev2 ran the agent turn,
	// and ev4 clarified a text prompt and ran the agent turn, so no STT events remain standalone.
	standaloneSTTCount, err := db.Table("ai_usage_events").
		WhereEq("feature", enums.AiUsageFeatureWhatsappTranscription.String()).
		WhereEq("agent_class", enums.WhatsappStandaloneVoiceUsageClass).
		Count(client.Context())
	if err != nil {
		t.Fatalf("count standalone STT usage events: %v", err)
	}
	if standaloneSTTCount != 0 {
		t.Fatalf("expected 0 standalone STT events after both clarifications ran agent turns, got %d", standaloneSTTCount)
	}
}

func TestWhatsappVoiceNoteRecoversFromDeletedStaleConversationID(t *testing.T) {
	client := assistantWANewClient(t, true)
	owner := client.Create(factories.User)
	team, membership := assistantWASeedWorkspace(t, client, "Savanna Farm", "savanna-farm", enums.WorkspacePlanInvestor, owner)
	const waID = "2348011119091"
	session := assistantWACreateLinkedSession(t, client, owner, team, waID)

	// Seed a real conversation, point both session columns to it, then delete it
	// via ai.Conversations().Delete to reproduce Web Assistant deletion/pruning.
	deletedConvID := string(ai.NewConversationID())
	now := date.Now(client.Context()).UTC()
	if err := db.Table("agent_conversations").Insert(client.Context(), db.Values{
		"id":         deletedConvID,
		"user_id":    assistant.OwnerForMembership(membership).UserID,
		"agent":      agents.FarmwellAssistantName,
		"title":      "Old deleted chat",
		"created_at": now,
		"updated_at": now,
	}); err != nil {
		t.Fatalf("insert conversation: %v", err)
	}
	teamKey := strconv.FormatInt(team.ID, 10)
	staleMap := db.NewJSON(map[string]string{teamKey: deletedConvID})
	if err := model.Update(client.Context(), &session, db.Values{
		"conversation_id":         deletedConvID,
		"workspace_conversations": &staleMap,
	}); err != nil {
		t.Fatalf("update session with stale conversation_id: %v", err)
	}
	if err := ai.Conversations().Delete(client.Context(), ai.ConversationID(deletedConvID), assistant.OwnerForMembership(membership)); err != nil {
		t.Fatalf("delete conversation: %v", err)
	}

	_, rec := assistantWARegisterMockCloud(client, assistantWAMakeTestOggOpus(), "audio/ogg")
	fakeAI := aitest.New(client).PreventStrayPrompts()
	assistantWAFakeClassification(client)
	aitest.FakeTranscriptions(client).PreventStray().Respond("What is my balance?")
	fakeAudio := aitest.FakeAudio(client).PreventStray().
		RespondWithMime([]byte("OggS-recovered-reply"), "audio/ogg")

	aitest.ForAgent(fakeAI, ai.Agent(agents.FarmwellAssistantName), aitest.Text("Your balance is **₦244,000**."))
	aitest.ForAgent(fakeAI, ai.Agent(agents.SuggestAssistantFollowUpsName), aitest.Structured(agents.FollowUpSuggestions{}))

	ev := assistantWADispatchInbound(t, client, "wamid.voice.stale.1", waID, "audio", map[string]any{
		"id": "wamid.voice.stale.1", "from": waID, "type": "audio",
		"audio": map[string]any{"id": "media-stale-1", "voice": true},
	})
	if ev.Status != "processed" {
		t.Fatalf("expected processed status after recovering stale conversation, got %q (err=%v)", ev.Status, ev.ErrorMessage)
	}

	client.Refresh(&session)
	if session.ConversationID == nil || *session.ConversationID == "" || *session.ConversationID == deletedConvID {
		t.Fatalf("expected session.ConversationID to be replaced with a new conversation ID, got %v (deleted=%q)", session.ConversationID, deletedConvID)
	}
	if got := session.WorkspaceConversationMap()[teamKey]; got != *session.ConversationID {
		t.Fatalf("expected workspace_conversations[%s] == %q, got %q", teamKey, *session.ConversationID, got)
	}

	fakeAudio.AssertGeneratedTimes(1)
	msgs, _ := rec.snapshot()
	var sawVoice, sawText bool
	for _, m := range msgs {
		if m["type"] == "audio" {
			if audioObj, _ := m["audio"].(map[string]any); audioObj["voice"] == true {
				sawVoice = true
			}
		}
		if m["type"] == "text" {
			if txt, _ := m["text"].(map[string]any); strings.Contains(fmt.Sprint(txt["body"]), "What is my balance?") &&
				strings.Contains(fmt.Sprint(txt["body"]), "*₦244,000*") {
				sawText = true
			}
		}
	}
	if !sawVoice || !sawText {
		t.Fatalf("expected both voice and text replies with transcript quote, got sawVoice=%v sawText=%v msgs=%+v", sawVoice, sawText, msgs)
	}
}

func TestWhatsappTranscribedVoiceNoteOmitsAudioFromLLMPromptButKeepsWebAudioAttachment(t *testing.T) {
	client := assistantWANewClient(t, true)
	owner := client.Create(factories.User)
	team, _ := assistantWASeedWorkspace(t, client, "Savanna Farm", "savanna-farm", enums.WorkspacePlanInvestor, owner)
	const waID = "2348011119092"
	session := assistantWACreateLinkedSession(t, client, owner, team, waID)

	inboundOgg := assistantWAMakeTestOggOpus()
	_, _ = assistantWARegisterMockCloud(client, inboundOgg, "audio/ogg")
	fakeAI := aitest.New(client).PreventStrayPrompts()
	fakeClassify := assistantWAFakeClassification(client)
	aitest.FakeTranscriptions(client).PreventStray().Respond("Check my pond balance")
	aitest.FakeAudio(client).PreventStray().RespondWithMime([]byte("OggS-balance-reply"), "audio/ogg")

	aitest.ForAgent(fakeAI, ai.Agent(agents.FarmwellAssistantName), aitest.Text("Balance is **₦244,000**."))
	aitest.ForAgent(fakeAI, ai.Agent(agents.SuggestAssistantFollowUpsName), aitest.Structured(agents.FollowUpSuggestions{}))

	ev1 := assistantWADispatchInbound(t, client, "wamid.voice.noattach.1", waID, "audio", map[string]any{
		"id": "wamid.voice.noattach.1", "from": waID, "type": "audio",
		"audio": map[string]any{"id": "media-noattach-1", "voice": true},
	})
	if ev1.Status != "processed" {
		t.Fatalf("expected processed status for voice note, got %q (err=%v)", ev1.Status, ev1.ErrorMessage)
	}

	// Follow-up plain text message on the same conversation must not replay audio/ogg either.
	fakeClassify.Respond(
		aitest.NewClassificationReply().
			Choice("primary_domain", "general", 0.90).
			Boolean("is_write_request", 0.10).
			Choice("complexity", "simple", 0.85).
			Boolean("is_prompt_injection", 0.01).
			Boolean("is_out_of_scope", 0.01).
			Choice("reaction", "looking", 0.92),
	)
	aitest.ForAgent(fakeAI, ai.Agent(agents.FarmwellAssistantName), aitest.Text("Recent expenses total **₦248,500**."))
	aitest.ForAgent(fakeAI, ai.Agent(agents.SuggestAssistantFollowUpsName), aitest.Structured(agents.FollowUpSuggestions{}))

	ev2 := assistantWADispatchInbound(t, client, "wamid.text.noattach.2", waID, "text", map[string]any{
		"id": "wamid.text.noattach.2", "from": waID, "type": "text",
		"text": map[string]any{"body": "And recent expenses?"},
	})
	if ev2.Status != "processed" {
		t.Fatalf("expected processed status for follow-up text, got %q (err=%v)", ev2.Status, ev2.ErrorMessage)
	}

	var assistantReqs int
	for _, req := range fakeAI.Requests() {
		if req.Agent != agents.FarmwellAssistantName {
			continue
		}
		assistantReqs++
		for _, msg := range req.Request.Messages {
			for _, part := range msg.Parts {
				if part.Kind == ai.PartAttachment {
					t.Fatalf("expected NO PartAttachment in LLM request %d for transcribed voice conversation, got %+v", assistantReqs, part.Attachment)
				}
			}
		}
	}
	if assistantReqs < 2 {
		t.Fatalf("expected at least 2 FarmwellAssistant requests, got %d", assistantReqs)
	}

	client.Refresh(&session)
	if session.ConversationID == nil || *session.ConversationID == "" {
		t.Fatalf("expected conversation ID on session")
	}

	// DB parts must NOT hold audio attachments (prevents LLM replay), while attachments column MUST hold audio/ogg for Web playback.
	rows, err := db.Table("agent_conversation_messages").
		WhereEq("conversation_id", *session.ConversationID).
		OrderBy("created_at").
		OrderBy("id").
		Get[ai.ConversationMessage](client.Context())
	if err != nil {
		t.Fatalf("query conversation messages: %v", err)
	}
	var sawUserAudioMeta bool
	for _, row := range rows {
		if row.Role != ai.RoleUser {
			continue
		}
		if strings.Contains(row.Parts, `"kind":"attachment"`) || strings.Contains(row.Parts, "audio/ogg") {
			t.Fatalf("expected user message parts to exclude audio attachment, got %s", row.Parts)
		}
		if row.Attachments != nil && strings.Contains(*row.Attachments, "audio/ogg") {
			sawUserAudioMeta = true
		}
	}
	if !sawUserAudioMeta {
		t.Fatalf("expected audio/ogg metadata persisted in agent_conversation_messages.attachments for Web Assistant playback")
	}

	// Verify Web Assistant history lists kind: "audio" and streams back exact uploaded bytes.
	histRes := client.ActingAs(&owner).
		GetJSON(middleware.TeamPath(team.Slug, "assistant?conversation_id="+*session.ConversationID)).
		AssertOK()
	var hist struct {
		Messages []struct {
			Attachments []struct {
				Kind string `json:"kind"`
				URL  string `json:"url"`
			} `json:"attachments"`
		} `json:"messages"`
	}
	if err := json.Unmarshal([]byte(histRes.Body), &hist); err != nil {
		t.Fatalf("decode assistant history: %v", err)
	}
	var audioURL string
	for _, m := range hist.Messages {
		for _, a := range m.Attachments {
			if a.Kind == "audio" {
				audioURL = a.URL
			}
		}
	}
	if audioURL == "" {
		t.Fatalf("expected audio attachment in Web Assistant history, got: %s", histRes.Body)
	}
	audioRes := client.ActingAs(&owner).Get(audioURL).AssertOK()
	if audioRes.Body != string(inboundOgg) {
		t.Fatalf("expected streamed audio bytes %q, got %q", string(inboundOgg), audioRes.Body)
	}
}

func TestWhatsappAudioAttachmentTargetsOriginatingUserMessageDuringConcurrentTurn(t *testing.T) {
	client := assistantWANewClient(t, true)
	owner := client.Create(factories.User)
	team, membership := assistantWASeedWorkspace(t, client, "Savanna Farm", "savanna-farm", enums.WorkspacePlanInvestor, owner)
	const waID = "2348011119093"
	session := assistantWACreateLinkedSession(t, client, owner, team, waID)

	// Seed an existing conversation so both the WhatsApp turn and a simulated concurrent
	// Web Assistant turn write user messages to the same conversation_id.
	convID := string(ai.NewConversationID())
	ownerStr := assistant.OwnerForMembership(membership).UserID
	seedTime := date.Now(client.Context()).UTC().Add(-time.Minute)
	if err := db.Table("agent_conversations").Insert(client.Context(), db.Values{
		"id":         convID,
		"user_id":    ownerStr,
		"agent":      agents.FarmwellAssistantName,
		"title":      "Shared conversation",
		"created_at": seedTime,
		"updated_at": seedTime,
	}); err != nil {
		t.Fatalf("insert conversation: %v", err)
	}
	teamKey := strconv.FormatInt(team.ID, 10)
	convMap := db.NewJSON(map[string]string{teamKey: convID})
	if err := model.Update(client.Context(), &session, db.Values{
		"conversation_id":         convID,
		"workspace_conversations": &convMap,
	}); err != nil {
		t.Fatalf("update session conversation: %v", err)
	}

	_, _ = assistantWARegisterMockCloud(client, assistantWAMakeTestOggOpus(), "audio/ogg")
	fakeAI := aitest.New(client).PreventStrayPrompts()
	assistantWAFakeClassification(client)
	aitest.FakeTranscriptions(client).PreventStray().Respond("Check pond oxygen levels")
	aitest.FakeAudio(client).PreventStray().RespondWithMime([]byte("OggS-concurrent-reply"), "audio/ogg")

	concurrentMsgID := string(ai.NewConversationID())
	injected := false
	fakeAI.RespondFunc(func(req aitest.RecordedRequest) (aitest.Reply, error) {
		if req.Agent == agents.SuggestAssistantFollowUpsName {
			return aitest.Structured(agents.FollowUpSuggestions{}), nil
		}
		if req.Agent == agents.FarmwellAssistantName && !injected {
			injected = true
			// Simulate a concurrent Web Assistant user message arriving later in the same conversation.
			later := date.Now(client.Context()).UTC().Add(5 * time.Second)
			if err := db.Table("agent_conversation_messages").Insert(client.Context(), db.Values{
				"id":              concurrentMsgID,
				"conversation_id": convID,
				"user_id":         ownerStr,
				"agent":           agents.FarmwellAssistantName,
				"role":            string(ai.RoleUser),
				"status":          "completed",
				"content":         "Unrelated concurrent web question",
				"parts":           `[{"kind":"text","text":"Unrelated concurrent web question"}]`,
				"created_at":      later,
				"updated_at":      later,
			}); err != nil {
				return aitest.Reply{}, err
			}
			return aitest.Text("Oxygen levels are normal."), nil
		}
		return aitest.Reply{}, fmt.Errorf("unexpected prompt for agent %s", req.Agent)
	})

	ev := assistantWADispatchInbound(t, client, "wamid.voice.concurrent.1", waID, "audio", map[string]any{
		"id": "wamid.voice.concurrent.1", "from": waID, "type": "audio",
		"audio": map[string]any{"id": "media-concurrent-1", "voice": true},
	})
	if ev.Status != "processed" {
		t.Fatalf("expected processed status, got %q (err=%v)", ev.Status, ev.ErrorMessage)
	}
	if !injected {
		t.Fatalf("expected concurrent web message to be injected during FarmwellAssistant execution")
	}

	rows, err := db.Table("agent_conversation_messages").
		WhereEq("conversation_id", convID).
		WhereEq("role", string(ai.RoleUser)).
		Get[ai.ConversationMessage](client.Context())
	if err != nil {
		t.Fatalf("query user messages: %v", err)
	}
	var sawOnVoiceMsg, sawOnConcurrentMsg bool
	for _, row := range rows {
		hasAudio := row.Attachments != nil && strings.Contains(*row.Attachments, "audio/ogg")
		if row.ID == concurrentMsgID && hasAudio {
			sawOnConcurrentMsg = true
		}
		if row.Content == "Check pond oxygen levels" && hasAudio {
			sawOnVoiceMsg = true
		}
	}
	if !sawOnVoiceMsg || sawOnConcurrentMsg {
		t.Fatalf("expected audio/ogg attached ONLY to originating voice message (sawOnVoiceMsg=%v sawOnConcurrentMsg=%v)", sawOnVoiceMsg, sawOnConcurrentMsg)
	}
}
