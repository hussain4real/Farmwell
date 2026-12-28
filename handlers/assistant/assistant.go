package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	permission "github.com/spatie/laravel-permission-go"
	"go.laravel.com/ai"
	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/storage"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/actions/teams"
	"app/agents"
	"app/classifiers"
	"app/middleware"
	"app/models"
	"app/policies"
)

// Index serves GET /{current_team}/assistant (Inertia shell or JSON conversation history).
func Index(r *web.Request) *web.Response {
	user, team, errResp := resolveTeamContext(r)
	if errResp != nil {
		return errResp
	}
	membership, errResp := teamMembershipFor(r, user, team)
	if errResp != nil {
		return errResp
	}

	var requestedID *string
	if q := strings.TrimSpace(r.URL.Query().Get("conversation_id")); q != "" {
		requestedID = &q
	}

	if !r.ExpectsJSON() || r.Header.Get("X-Inertia") != "" {
		return inertia.Render("assistant/Index", inertia.Props{
			"initialConversationId": requestedID,
		})
	}

	owner := OwnerForMembership(membership)
	conversations, hasMoreConversations, err := listConversationsPage(r, owner, 0, DefaultConversationsPerPage, "")
	if err != nil {
		return web.Fail(err)
	}

	activeID := ""
	if requestedID != nil {
		activeID = *requestedID
	} else if len(conversations) > 0 {
		activeID = string(conversations[0].ID)
	}

	messagesPayload := []map[string]any{}
	pendingApprovals := []PresentedApproval{}
	followUpSuggestions := []string{}

	if activeID != "" {
		if _, err := verifyConversationOwnership(r, activeID, owner); err != nil {
			if isNotFound(err) {
				return web.Abort(http.StatusNotFound)
			}
			return web.Fail(err)
		}

		records, err := db.Table("agent_conversation_messages").
			WhereEq("conversation_id", activeID).
			OrderBy("created_at").
			OrderBy("id").
			Get[ai.ConversationMessage](r)
		if err != nil {
			return web.Fail(err)
		}

		resultsByCall := map[string]ai.ToolResult{}
		for _, msg := range records {
			if msg.ToolResults != nil && strings.TrimSpace(*msg.ToolResults) != "" {
				var results []ai.ToolResult
				if json.Unmarshal([]byte(*msg.ToolResults), &results) == nil {
					for _, tr := range results {
						resultsByCall[tr.CallID] = tr
					}
				}
			}
		}

		var latestInputForm any
		var latestMeta map[string]any
		var latestRole string
		var sawToolSincePrevAssistant bool

		for _, msg := range records {
			if msg.Role == ai.RoleTool {
				sawToolSincePrevAssistant = true
				continue
			}

			hasEmbeddedResults := msg.ToolResults != nil &&
				strings.TrimSpace(*msg.ToolResults) != "" &&
				strings.TrimSpace(*msg.ToolResults) != "[]"

			var inputForm any
			visibleCalls := []map[string]any{}
			if msg.ToolCalls != nil && strings.TrimSpace(*msg.ToolCalls) != "" {
				var calls []ai.ToolCall
				if json.Unmarshal([]byte(*msg.ToolCalls), &calls) == nil {
					for _, call := range calls {
						tr, answered := resultsByCall[call.ID]
						resPayload := toolPayloadMap([]byte(tr.Output))
						if call.Name == "AskUserInputTool" || call.Name == "ask_user_input" {
							if answered && resPayload["ui_type"] == "input_form" {
								if fields, ok := resPayload["fields"].([]any); ok && len(fields) > 0 {
									inputForm = resPayload
								}
							}
							continue
						}

						_, hasErr := resPayload["error"]
						denied, _ := resPayload["denied"].(bool)
						if !denied {
							if errStr, ok := resPayload["error"].(string); ok {
								low := strings.ToLower(errStr)
								denied = strings.Contains(low, "denied") || strings.Contains(low, "declined")
							}
						}
						visibleCalls = append(visibleCalls, map[string]any{
							"id":         call.ID,
							"name":       call.Name,
							"successful": !tr.IsError && !denied && !hasErr,
							"denied":     denied,
							"answered":   answered,
						})
					}
				}
			}

			attachments := presentAttachments(team.Slug, team.ID, msg.ID, msg.Attachments)
			if msg.Role == ai.RoleAssistant {
				if strings.TrimSpace(msg.Content) == "" && len(visibleCalls) == 0 && inputForm == nil && len(attachments) == 0 {
					continue
				}
			}

			meta := decodeMeta(msg.Meta)
			var reaction *string
			if msg.Role == ai.RoleUser {
				if rx, ok := meta["reaction"].(string); ok && rx != "" {
					reaction = &rx
				}
			}

			var createdAt *string
			if !msg.CreatedAt.IsZero() {
				ts := msg.CreatedAt.UTC().Format(time.RFC3339)
				createdAt = &ts
			}

			if msg.Role == ai.RoleAssistant && !hasEmbeddedResults && len(messagesPayload) > 0 && messagesPayload[len(messagesPayload)-1]["role"] == string(ai.RoleAssistant) {
				prev := messagesPayload[len(messagesPayload)-1]
				prevContent, _ := prev["content"].(string)
				if sawToolSincePrevAssistant || strings.TrimSpace(prevContent) == "" {
					prev["id"] = msg.ID
					if strings.TrimSpace(msg.Content) != "" {
						if strings.TrimSpace(prevContent) != "" {
							prev["content"] = prevContent + "\n\n" + msg.Content
						} else {
							prev["content"] = msg.Content
						}
					}
					if prevCalls, ok := prev["tool_calls"].([]map[string]any); ok {
						prev["tool_calls"] = append(prevCalls, visibleCalls...)
					} else {
						prev["tool_calls"] = visibleCalls
					}
					if prevAtts, ok := prev["attachments"].([]map[string]any); ok {
						prev["attachments"] = append(prevAtts, attachments...)
					} else {
						prev["attachments"] = attachments
					}
					if inputForm != nil {
						prev["input_form"] = inputForm
					}
					if createdAt != nil {
						prev["created_at"] = createdAt
					}
					latestInputForm = prev["input_form"]
					latestMeta = meta
					latestRole = string(ai.RoleAssistant)
					sawToolSincePrevAssistant = false
					continue
				}
			}

			messagesPayload = append(messagesPayload, map[string]any{
				"id":          msg.ID,
				"role":        string(msg.Role),
				"content":     msg.Content,
				"attachments": attachments,
				"tool_calls":  visibleCalls,
				"input_form":  inputForm,
				"reaction":    reaction,
				"created_at":  createdAt,
			})

			latestInputForm = inputForm
			latestMeta = meta
			latestRole = string(msg.Role)
			sawToolSincePrevAssistant = false
		}

		rawPending, err := PendingApprovalsFor(r, activeID, owner)
		if err != nil && !isNotFound(err) {
			return web.Fail(err)
		}
		pendingApprovals = PresentPendingApprovals(r, team, user, rawPending)

		if len(pendingApprovals) == 0 && latestRole == string(ai.RoleAssistant) && latestInputForm == nil && latestMeta != nil {
			if rawSug, ok := latestMeta["suggestions"].([]any); ok {
				items := make([]string, 0, len(rawSug))
				for _, elem := range rawSug {
					if s, ok := elem.(string); ok {
						items = append(items, s)
					}
				}
				followUpSuggestions = normalizeSuggestions(items)
			}
		}
	}

	convsPayload := presentConversations(conversations)

	var activeOut any
	if activeID != "" {
		activeOut = activeID
	}

	return web.JSON(map[string]any{
		"conversations":        convsPayload,
		"hasMoreConversations": hasMoreConversations,
		"activeConversationId": activeOut,
		"messages":             messagesPayload,
		"pendingApprovals":     pendingApprovals,
		"followUpSuggestions":  followUpSuggestions,
		"starterPrompts":       starterPromptsFor(r, team, user),
		"availableWorkspaces":  AvailableWorkspacesFor(r, user),
	})
}

// Conversations serves GET /{current_team}/assistant/conversations for paginated sidebar history and search.
func Conversations(r *web.Request) *web.Response {
	user, team, errResp := resolveTeamContext(r)
	if errResp != nil {
		return errResp
	}
	membership, errResp := teamMembershipFor(r, user, team)
	if errResp != nil {
		return errResp
	}

	type conversationsFilter struct {
		Offset int    `json:"offset"`
		Limit  int    `json:"limit"`
		Query  string `json:"q"`
	}

	filters := conversationsFilter{Limit: DefaultConversationsPerPage}
	if err := r.QueryInto(&filters); err != nil {
		return web.Fail(err)
	}

	owner := OwnerForMembership(membership)
	conversations, hasMore, err := listConversationsPage(r, owner, filters.Offset, filters.Limit, filters.Query)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{
		"conversations": presentConversations(conversations),
		"hasMore":       hasMore,
	})
}

// Update serves PATCH /{current_team}/assistant/conversations/{conversation} to rename a conversation.
func Update(r *web.Request) *web.Response {
	user, team, errResp := resolveTeamContext(r)
	if errResp != nil {
		return errResp
	}
	membership, errResp := teamMembershipFor(r, user, team)
	if errResp != nil {
		return errResp
	}

	conversationID := strings.TrimSpace(r.PathValue("conversation"))
	if conversationID == "" {
		return web.Abort(http.StatusNotFound)
	}

	owner := OwnerForMembership(membership)
	conv, err := verifyConversationOwnership(r, conversationID, owner)
	if err != nil {
		if isNotFound(err) {
			return web.Abort(http.StatusNotFound)
		}
		return web.Fail(err)
	}

	var body struct {
		Title string `json:"title"`
	}
	if err := readJSONBody(r, &body); err != nil {
		return web.Invalid("title", "The title field is required.")
	}

	title := strings.TrimSpace(whitespaceCollapsePattern.ReplaceAllString(body.Title, " "))
	if title == "" {
		return web.Invalid("title", "The title field is required.")
	}
	if utf8.RuneCountInString(title) > MaxConversationTitleLength {
		return web.Invalid("title", fmt.Sprintf("The title must not be greater than %d characters.", MaxConversationTitleLength))
	}

	if title != conv.Title {
		affected, err := db.Table("agent_conversations").
			WhereEq("id", string(conv.ID)).
			WhereEq("user_id", owner.UserID).
			Update(r, db.Values{"title": title})
		if err != nil {
			return web.Fail(err)
		}
		if affected == 0 {
			return web.Abort(http.StatusNotFound)
		}
		conv.Title = title
	}

	return web.JSON(map[string]any{
		"conversation": presentConversation(conv),
	})
}

func listConversationsPage(ctx context.Context, owner ai.Owner, offset, limit int, search string) ([]ai.Conversation, bool, error) {
	if limit <= 0 {
		limit = DefaultConversationsPerPage
	} else if limit > MaxConversationsPerPage {
		limit = MaxConversationsPerPage
	}
	if offset < 0 {
		offset = 0
	}

	q := db.Table("agent_conversations").
		WhereEq("user_id", owner.UserID)

	if trimmed := limitRunes(strings.TrimSpace(search), 200); trimmed != "" {
		q = q.WhereContains("title", trimmed)
	}

	rows, err := q.
		OrderByDesc("updated_at").
		OrderByDesc("id").
		Limit(limit + 1).
		Offset(offset).
		Get[ai.Conversation](ctx)
	if err != nil {
		return nil, false, err
	}

	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}

	return rows, hasMore, nil
}

func presentConversation(conv ai.Conversation) map[string]any {
	var updatedAt *string
	if !conv.UpdatedAt.IsZero() {
		ts := conv.UpdatedAt.UTC().Format(time.RFC3339)
		updatedAt = &ts
	}
	return map[string]any{
		"id":         string(conv.ID),
		"title":      conv.Title,
		"updated_at": updatedAt,
	}
}

func presentConversations(conversations []ai.Conversation) []map[string]any {
	out := make([]map[string]any, 0, len(conversations))
	for _, conv := range conversations {
		out = append(out, presentConversation(conv))
	}
	return out
}

// Send serves POST /{current_team}/assistant/messages and streams SSE events.
func Send(r *web.Request) *web.Response {
	user, team, errResp := resolveTeamContext(r)
	if errResp != nil {
		return errResp
	}
	membership, errResp := membershipFor(r, user, team)
	if errResp != nil {
		return errResp
	}

	messageText, conversationID, workspaceLocked, uploads, errs := parseSendRequest(r)
	if len(errs) > 0 {
		return web.InvalidErrors(errs)
	}

	owner := OwnerForMembership(membership)
	if conversationID != "" {
		if _, err := verifyConversationOwnership(r, conversationID, owner); err != nil {
			if isNotFound(err) {
				return web.Abort(http.StatusNotFound)
			}
			return web.Fail(err)
		}

		pending, err := PendingApprovalsFor(r, conversationID, owner)
		if err != nil {
			return web.Fail(err)
		}
		if len(pending) > 0 {
			res := web.JSON(map[string]any{
				"message":          "Please approve or decline the pending action before sending a new message.",
				"pendingApprovals": PresentPendingApprovals(r, team, user, pending),
			})
			res.Status = http.StatusConflict
			return res
		}
	}

	targetTeam := team
	targetMembership := membership
	var resolvedFromTeam *models.Team

	if !workspaceLocked && messageText != "" {
		resolution := ResolveWorkspaceForMessage(r, user, team, messageText)

		switch resolution.Status {
		case "all_workspaces":
			scope := resolution.Scope
			if scope == "" {
				scope = "overview"
			}
			summary := QueryAuthorizedWorkspaces(r, user, scope, nil)
			return web.JSON(map[string]any{
				"type":      "workspace_notice",
				"status":    "all_workspaces",
				"reference": "all workspaces",
				"message":   FormatAllWorkspacesWeb(summary),
				"active_workspace": map[string]any{
					"id":   team.ID,
					"name": team.Name,
					"slug": team.Slug,
				},
				"available_workspaces": AvailableWorkspacesFor(r, user),
				"summary":              summary,
			})

		case "ambiguous":
			ref := resolution.Reference
			if ref == "" {
				ref = messageText
			}
			candidates := make([]map[string]any, 0, len(resolution.Candidates))
			for _, cand := range resolution.Candidates {
				var rolePtr *string
				if role, err := policies.TeamRole(r, user, cand.ID); err == nil && role != nil {
					rv := role.String()
					rolePtr = &rv
				}
				farms := AuthorizedFarmsForTeam(r, user, &cand)
				farmNames := make([]string, 0, len(farms))
				for _, f := range farms {
					farmNames = append(farmNames, f.Name)
				}
				candidates = append(candidates, map[string]any{
					"id":    cand.ID,
					"name":  cand.Name,
					"slug":  cand.Slug,
					"role":  rolePtr,
					"farms": farmNames,
				})
			}
			return web.JSON(map[string]any{
				"type":            "workspace_clarification",
				"reference":       ref,
				"message":         fmt.Sprintf("Multiple workspaces match %q. Choose which workspace you want to check:", ref),
				"original_prompt": messageText,
				"candidates":      candidates,
			})

		case "plan_restricted":
			if resolution.Team != nil {
				return web.JSON(map[string]any{
					"type":      "workspace_notice",
					"status":    "plan_restricted",
					"reference": resolution.Team.Name,
					"message":   fmt.Sprintf("%s does not currently include Farmwell Assistant access.", resolution.Team.Name),
					"active_workspace": map[string]any{
						"id":   team.ID,
						"name": team.Name,
						"slug": team.Slug,
					},
					"available_workspaces": AvailableWorkspacesFor(r, user),
				})
			}

		case "unmatched":
			if resolution.Reference != "" {
				return web.JSON(map[string]any{
					"type":      "workspace_notice",
					"status":    "unmatched",
					"reference": resolution.Reference,
					"message":   fmt.Sprintf("I could not find an accessible farm or workspace matching %q.", resolution.Reference),
					"active_workspace": map[string]any{
						"id":   team.ID,
						"name": team.Name,
						"slug": team.Slug,
					},
					"available_workspaces": AvailableWorkspacesFor(r, user),
				})
			}

		case "resolved":
			if resolution.Team != nil {
				targetTeam = resolution.Team
				found, err := model.Query[models.Membership]().
					WhereEq("team_id", targetTeam.ID).
					WhereEq("user_id", user.ID).
					First(r)
				if err != nil {
					return web.Fail(err)
				}
				targetMembership = found
				owner = OwnerForMembership(targetMembership)
				conversationID = ""
				resolvedFromTeam = team
			}
		}
	}

	attachments, err := storeUploadedAttachments(r, targetTeam, targetMembership, uploads)
	if err != nil {
		return web.Fail(err)
	}
	if messageText == "" && len(attachments) > 0 {
		messageText = "Please review the attached file(s)."
	}

	routing := classifiers.RouteAssistantTurn(r, *targetTeam, *user, messageText, "web", len(attachments) > 0)
	turnCtx := buildTurnContext(r, targetTeam, user, "web", &routing, conversationID)

	def, err := agents.FarmwellAssistant(turnCtx, *targetTeam, *user, agents.FarmwellAssistantOptions{
		Channel:        "web",
		ConversationID: conversationID,
		Routing:        &routing,
	})
	if err != nil {
		return web.Fail(err)
	}

	selectedModel := AssistantModel(turnCtx)
	if routing.Model != nil && strings.TrimSpace(*routing.Model) != "" {
		selectedModel = ai.ModelID(strings.TrimSpace(*routing.Model))
	}

	pending := def.Prompt(messageText).
		Provider(AssistantProvider(turnCtx)).
		Model(selectedModel).
		Conversation(ai.ConversationID(conversationID), owner)
	if len(attachments) > 0 {
		pending = pending.Attach(attachments...)
	}

	return streamAgent(turnCtx, pending.Stream(turnCtx), targetTeam, user, routing.Reaction, resolvedFromTeam)
}

// Attachment serves GET /{current_team}/assistant/messages/{message}/attachments/{index}.
func Attachment(r *web.Request) *web.Response {
	user, team, errResp := resolveTeamContext(r)
	if errResp != nil {
		return errResp
	}
	membership, errResp := teamMembershipFor(r, user, team)
	if errResp != nil {
		return errResp
	}

	messageID := strings.TrimSpace(r.PathValue("message"))
	index, err := r.PathInt("index")
	if messageID == "" || err != nil || index < 0 {
		return web.Abort(http.StatusNotFound)
	}

	msg, err := db.Table("agent_conversation_messages").
		WhereEq("id", messageID).
		First[ai.ConversationMessage](r)
	if err != nil {
		if isNotFound(err) {
			return web.Abort(http.StatusNotFound)
		}
		return web.Fail(err)
	}

	owner := OwnerForMembership(membership)
	if _, err := verifyConversationOwnership(r, string(msg.ConversationID), owner); err != nil {
		if isNotFound(err) {
			return web.Abort(http.StatusNotFound)
		}
		return web.Fail(err)
	}

	if msg.Attachments == nil || strings.TrimSpace(*msg.Attachments) == "" {
		return web.Abort(http.StatusNotFound)
	}
	var atts []ai.Attachment
	if err := json.Unmarshal([]byte(*msg.Attachments), &atts); err != nil || int(index) >= len(atts) {
		return web.Abort(http.StatusNotFound)
	}

	att := atts[index]
	if !isValidAttachmentPath(team.ID, att.Disk, att.Path) {
		return web.Abort(http.StatusNotFound)
	}

	disk := storage.From(r).Disk(AttachmentDisk)
	exists, err := disk.Exists(r, att.Path)
	if err != nil || !exists {
		return web.Abort(http.StatusNotFound)
	}

	data, err := disk.Get(r, att.Path)
	if err != nil {
		return web.Fail(err)
	}

	filename := sanitizeDownloadFilename(att.Filename)
	if filename == "attachment" {
		filename = sanitizeDownloadFilename(filepath.Base(att.Path))
	}

	return web.Stream(func(w io.Writer) error {
		_, writeErr := w.Write(data)
		return writeErr
	}).
		WithHeader("Content-Type", mimeTypeForAttachment(att)).
		WithHeader("Content-Disposition", fmt.Sprintf(`inline; filename="%s"`, filename)).
		WithHeader("Cache-Control", "private, no-store").
		WithHeader("X-Content-Type-Options", "nosniff")
}

// Suggestions serves GET /{current_team}/assistant/conversations/{conversation}/suggestions.
func Suggestions(r *web.Request) *web.Response {
	user, team, errResp := resolveTeamContext(r)
	if errResp != nil {
		return errResp
	}
	membership, errResp := teamMembershipFor(r, user, team)
	if errResp != nil {
		return errResp
	}

	conversationID := strings.TrimSpace(r.PathValue("conversation"))
	owner := OwnerForMembership(membership)
	if _, err := verifyConversationOwnership(r, conversationID, owner); err != nil {
		if isNotFound(err) {
			return web.Abort(http.StatusNotFound)
		}
		return web.Fail(err)
	}

	pending, err := PendingApprovalsFor(r, conversationID, owner)
	if err != nil {
		return web.Fail(err)
	}
	if len(pending) > 0 {
		return web.JSON(map[string]any{"suggestions": []string{}})
	}

	recent, err := db.Table("agent_conversation_messages").
		WhereEq("conversation_id", conversationID).
		OrderByDesc("created_at").
		OrderByDesc("id").
		Limit(6).
		Get[ai.ConversationMessage](r)
	if err != nil {
		return web.Fail(err)
	}
	if len(recent) == 0 {
		return web.JSON(map[string]any{"suggestions": []string{}})
	}

	latestIdx := -1
	for i := range recent {
		if recent[i].Role != ai.RoleTool {
			latestIdx = i
			break
		}
	}
	if latestIdx == -1 {
		return web.JSON(map[string]any{"suggestions": []string{}})
	}
	latest := recent[latestIdx]
	if latest.Role != ai.RoleAssistant || strings.TrimSpace(latest.Content) == "" {
		return web.JSON(map[string]any{"suggestions": []string{}})
	}
	for i := 0; i < len(recent) && recent[i].Role != ai.RoleUser; i++ {
		if hasActiveInputForm(recent[i].ToolResults) {
			return web.JSON(map[string]any{"suggestions": []string{}})
		}
	}

	meta := decodeMeta(latest.Meta)
	if rawSug, ok := meta["suggestions"].([]any); ok {
		items := make([]string, 0, len(rawSug))
		for _, elem := range rawSug {
			if s, ok := elem.(string); ok {
				items = append(items, s)
			}
		}
		if normalized := normalizeSuggestions(items); len(normalized) > 0 {
			return web.JSON(map[string]any{"suggestions": normalized})
		}
	}

	ent, err := teams.ResolveWorkspaceEntitlement(r, team)
	if err != nil {
		return web.Fail(err)
	}
	if !ent.CanUseAssistant {
		return web.JSON(map[string]any{"suggestions": []string{}})
	}

	var lines []string
	for i := len(recent) - 1; i >= 0; i-- {
		item := recent[i]
		if item.Role == ai.RoleTool || strings.TrimSpace(item.Content) == "" {
			continue
		}
		roleLabel := "Assistant"
		if item.Role == ai.RoleUser {
			roleLabel = "User"
		}
		lines = append(lines, roleLabel+": "+limitRunes(strings.TrimSpace(item.Content), 600))
	}
	transcript := strings.Join(lines, "\n\n")

	sugCtx := agents.WithSuggestFollowUpsContext(
		permission.WithTeam(auth.WithUser(r, user), strconv.FormatInt(team.ID, 10)),
		*team,
		*user,
		"web",
	)
	def, err := agents.SuggestAssistantFollowUps(sugCtx, *team, *user, "web")
	if err != nil {
		slog.ErrorContext(r, "failed building follow-up suggestions agent", "error", err)
		return web.JSON(map[string]any{"suggestions": []string{}})
	}

	res, err := def.Prompt(
		"Recent conversation:\n" + transcript + "\n\nSuggest 2 to 3 concise next actions or follow-up questions the user can click next.",
	).Run(sugCtx)
	if err != nil {
		slog.ErrorContext(r, "failed generating follow-up suggestions", "error", err)
		return web.JSON(map[string]any{"suggestions": []string{}})
	}

	suggestions := normalizeSuggestions(res.Output.Suggestions)
	if len(suggestions) > 0 {
		meta["suggestions"] = suggestions
		if encoded, err := json.Marshal(meta); err == nil {
			_, _ = db.Table("agent_conversation_messages").
				WhereEq("id", latest.ID).
				Update(r, db.Values{
					"meta":       string(encoded),
					"updated_at": date.Now(r).UTC(),
				})
		}
	}

	return web.JSON(map[string]any{"suggestions": suggestions})
}

// ResolveApprovals serves POST /{current_team}/assistant/conversations/{conversation}/approvals.
func ResolveApprovals(r *web.Request) *web.Response {
	user, team, errResp := resolveTeamContext(r)
	if errResp != nil {
		return errResp
	}
	membership, errResp := teamMembershipFor(r, user, team)
	if errResp != nil {
		return errResp
	}

	conversationID := strings.TrimSpace(r.PathValue("conversation"))
	owner := OwnerForMembership(membership)
	if _, err := verifyConversationOwnership(r, conversationID, owner); err != nil {
		if isNotFound(err) {
			return web.Abort(http.StatusNotFound)
		}
		return web.Fail(err)
	}

	ent, err := teams.ResolveWorkspaceEntitlement(r, team)
	if err != nil {
		return web.Fail(err)
	}
	if !ent.CanUseAssistant {
		pending, err := PendingApprovalsFor(r, conversationID, owner)
		if err != nil {
			return web.Fail(err)
		}
		if len(pending) == 0 {
			return web.Abort(http.StatusForbidden)
		}
	}

	var body struct {
		Decisions map[string]struct {
			Action    string         `json:"action"`
			Arguments map[string]any `json:"arguments"`
			Reason    *string        `json:"reason"`
		} `json:"decisions"`
	}
	if err := readJSONBody(r, &body); err != nil || len(body.Decisions) == 0 {
		return web.Invalid("decisions", "The decisions field is required and must contain at least one item.")
	}

	errs := validation.Errors{}
	decisions := ai.NewDecisions()
	for callID, entry := range body.Decisions {
		switch entry.Action {
		case "approve":
			decisions = decisions.Approve(callID)
		case "edit":
			if entry.Arguments == nil {
				errs.Add("decisions."+callID+".arguments", "Arguments are required when editing an action.")
				continue
			}
			decisions = decisions.ApproveWith(callID, entry.Arguments)
		case "reject", "deny":
			reason := "Declined by user."
			if entry.Reason != nil {
				if len([]rune(*entry.Reason)) > 500 {
					errs.Add("decisions."+callID+".reason", "The reason must not be greater than 500 characters.")
					continue
				}
				if trimmed := strings.TrimSpace(*entry.Reason); trimmed != "" {
					reason = trimmed
				}
			}
			decisions = decisions.Deny(callID, reason)
		default:
			errs.Add("decisions."+callID+".action", "The selected action is invalid.")
		}
	}
	if len(errs) > 0 {
		return web.InvalidErrors(errs)
	}

	turnCtx := buildTurnContext(r, team, user, "web", nil, conversationID)
	def, err := agents.FarmwellAssistant(turnCtx, *team, *user, agents.FarmwellAssistantOptions{
		Channel:        "web",
		ConversationID: conversationID,
	})
	if err != nil {
		return web.Fail(err)
	}

	stream := def.Resume(ai.ConversationID(conversationID), decisions, owner).
		Provider(AssistantProvider(turnCtx)).
		Model(AssistantModel(turnCtx)).
		Stream(turnCtx)

	return streamAgent(turnCtx, stream, team, user, nil, nil)
}

// Destroy serves DELETE /{current_team}/assistant/conversations/{conversation}.
func Destroy(r *web.Request) *web.Response {
	user, team, errResp := resolveTeamContext(r)
	if errResp != nil {
		return errResp
	}
	membership, errResp := teamMembershipFor(r, user, team)
	if errResp != nil {
		return errResp
	}

	conversationID := strings.TrimSpace(r.PathValue("conversation"))
	owner := OwnerForMembership(membership)
	if _, err := verifyConversationOwnership(r, conversationID, owner); err != nil {
		if isNotFound(err) {
			return web.Abort(http.StatusNotFound)
		}
		return web.Fail(err)
	}

	deleteConversationAttachments(r, team, conversationID)

	if err := ai.Conversations().Delete(r, ai.ConversationID(conversationID), owner); err != nil {
		if isNotFound(err) {
			return web.Abort(http.StatusNotFound)
		}
		return web.Fail(err)
	}

	return web.NoContent()
}

func buildTurnContext(r *web.Request, team *models.Team, user *models.User, channel string, routing *classifiers.AssistantRoutingDecision, conversationID string) context.Context {
	ctx := auth.WithUser(r, user)
	ctx = middleware.WithCurrentTeam(ctx, team)
	ctx = permission.WithTeam(ctx, strconv.FormatInt(team.ID, 10))
	ctx = agents.WithFarmwellAssistantContext(ctx, *team, *user, channel, routing, conversationID)
	return ctx
}

func streamAgent(
	ctx context.Context,
	stream *ai.Stream[string],
	team *models.Team,
	user *models.User,
	userReaction *string,
	resolvedFromTeam *models.Team,
) *web.Response {
	res := web.EventStream{
		WithoutEndEvent: true,
		Stream: func(send func(web.Event) error) error {
			emit := func(payload map[string]any) error {
				raw, err := json.Marshal(payload)
				if err != nil {
					return err
				}
				return send(web.Event{OmitName: true, Data: string(raw)})
			}

			if resolvedFromTeam != nil {
				var rolePtr *string
				if role, err := policies.TeamRole(ctx, user, team.ID); err == nil && role != nil {
					rv := role.String()
					rolePtr = &rv
				}
				if err := emit(map[string]any{
					"type": "workspace_resolved",
					"team": map[string]any{
						"id":   team.ID,
						"name": team.Name,
						"slug": team.Slug,
						"role": rolePtr,
					},
					"previous_team_name": resolvedFromTeam.Name,
					"assistant_url":      middleware.TeamPath(team.Slug, "assistant"),
				}); err != nil {
					return err
				}
			}

			if userReaction != nil && *userReaction != "" {
				if err := emit(map[string]any{
					"type":  "user_reaction",
					"emoji": *userReaction,
				}); err != nil {
					return err
				}
			}

			hasVisibleOutput := false
			conversationEmitted := false
			reactionPersisted := false
			var convID ai.ConversationID
			var finishReason string
			var lastModel string
			var stepCount int

			for ev, err := range stream.Events() {
				if err != nil {
					var mismatch *ai.ApprovalMismatchError
					if errors.As(err, &mismatch) {
						pending := []PresentedApproval{}
						if convID != "" {
							// Best-effort refresh of pending approvals from DB.
							if membership, mErr := model.Query[models.Membership]().WhereEq("team_id", team.ID).WhereEq("user_id", user.ID).First(ctx); mErr == nil {
								if rawPending, pErr := PendingApprovalsFor(ctx, string(convID), OwnerForMembership(membership)); pErr == nil {
									pending = PresentPendingApprovals(ctx, team, user, rawPending)
								}
							}
						}
						_ = emit(map[string]any{
							"type":      "approval_mismatch",
							"message":   mismatch.Message,
							"approvals": pending,
						})
					} else {
						slog.ErrorContext(ctx, "assistant stream error", "error", err)
						_ = emit(map[string]any{
							"type":    "error",
							"message": "The assistant could not complete this request right now. Please try again.",
						})
					}
					return send(web.Event{OmitName: true, Data: "[DONE]"})
				}

				if ev.ConversationID != "" {
					convID = ev.ConversationID
					if !conversationEmitted {
						if userReaction != nil && *userReaction != "" && !reactionPersisted {
							persistUserReaction(ctx, string(convID), *userReaction)
							reactionPersisted = true
						}
						if err := emit(map[string]any{
							"type":            "conversation",
							"conversation_id": string(convID),
							"team_slug":       team.Slug,
							"team_name":       team.Name,
						}); err != nil {
							return err
						}
						conversationEmitted = true
					}
				}

				switch ev.Kind {
				case ai.StreamEventTextDelta:
					if strings.TrimSpace(ev.Delta) != "" {
						hasVisibleOutput = true
					}
					if err := emit(map[string]any{
						"type":  "text_delta",
						"delta": ev.Delta,
					}); err != nil {
						return err
					}

				case ai.StreamEventToolCall:
					hasVisibleOutput = true
					if ev.ToolCall != nil {
						_ = emit(map[string]any{
							"type":      "tool_call",
							"tool_id":   ev.ToolCall.ID,
							"tool_name": ev.ToolCall.Name,
							"arguments": toolPayloadMap([]byte(ev.ToolCall.Arguments)),
						})
					}

				case ai.StreamEventToolResult:
					hasVisibleOutput = true
					if ev.ToolResult != nil {
						payload := toolPayloadMap([]byte(ev.ToolResult.Output))
						_, hasErr := payload["error"]
						denied, _ := payload["denied"].(bool)
						successful := !ev.ToolResult.IsError && !hasErr && !denied
						saved, _ := payload["saved"].(bool)
						var redirect any
						if successful {
							redirect = payload["workspace_redirect"]
						}
						_ = emit(map[string]any{
							"type":               "tool_result",
							"tool_id":            ev.ToolResult.CallID,
							"tool_name":          ev.ToolResult.Name,
							"result":             payload,
							"successful":         successful,
							"denied":             denied,
							"workspace_changed":  successful && saved,
							"workspace_redirect": redirect,
						})
					}

				case ai.StreamEventApprovalRequest:
					hasVisibleOutput = true
					_ = emit(map[string]any{
						"type":      "tool_approval_request",
						"approvals": PresentPendingApprovals(ctx, team, user, ev.PendingApprovals),
					})

				case ai.StreamEventStepFinish:
					stepCount++
					if ev.Step != nil {
						finishReason = string(ev.Step.FinishReason)
						if ev.Step.Model != "" {
							lastModel = ev.Step.Model
						}
					}

				case ai.StreamEventFinish:
					if ev.Response != nil {
						if ev.Response.ConversationID != "" {
							convID = ev.Response.ConversationID
						}
						if ev.Response.Model != "" {
							lastModel = ev.Response.Model
						}
						if ev.Response.FinishReason != "" {
							finishReason = string(ev.Response.FinishReason)
						}
						if len(ev.Response.Steps) > stepCount {
							stepCount = len(ev.Response.Steps)
						}
					}
				}
			}

			if !hasVisibleOutput {
				slog.WarnContext(ctx, "assistant stream completed without visible output",
					"conversation_id", string(convID),
					"team_id", team.ID,
					"user_id", user.ID,
					"finish_reason", finishReason,
					"steps", stepCount,
					"model", lastModel,
				)
				_ = emit(map[string]any{
					"type":    "error",
					"message": "The assistant did not return a response. Please try again.",
				})
			}

			if convID != "" {
				if userReaction != nil && *userReaction != "" && !reactionPersisted {
					persistUserReaction(ctx, string(convID), *userReaction)
				}
				if !conversationEmitted {
					_ = emit(map[string]any{
						"type":            "conversation",
						"conversation_id": string(convID),
						"team_slug":       team.Slug,
						"team_name":       team.Name,
					})
				}
			}

			return send(web.Event{OmitName: true, Data: "[DONE]"})
		},
	}.Response()

	return res.
		WithHeader("Cache-Control", "no-cache, no-transform").
		WithHeader("X-Accel-Buffering", "no")
}

func persistUserReaction(ctx context.Context, conversationID, reaction string) {
	msg, err := db.Table("agent_conversation_messages").
		WhereEq("conversation_id", conversationID).
		WhereEq("role", string(ai.RoleUser)).
		OrderByDesc("created_at").
		OrderByDesc("id").
		First[ai.ConversationMessage](ctx)
	if err != nil {
		return
	}

	meta := decodeMeta(msg.Meta)
	meta["reaction"] = reaction
	encoded, err := json.Marshal(meta)
	if err != nil {
		return
	}
	_, _ = db.Table("agent_conversation_messages").
		WhereEq("id", msg.ID).
		Update(ctx, db.Values{
			"meta":       string(encoded),
			"updated_at": date.Now(ctx).UTC(),
		})
}

func parseSendRequest(r *web.Request) (message string, conversationID string, workspaceLocked bool, uploads []*web.Upload, errs validation.Errors) {
	ct := strings.ToLower(r.Header.Get("Content-Type"))
	if strings.Contains(ct, "multipart/form-data") {
		var raw map[string]any
		if err := r.BindInto(&raw); err != nil {
			errs.Add("message", "Invalid request body.")
			return
		}
		if s, ok := raw["message"].(string); ok {
			message = strings.TrimSpace(s)
		}
		if s, ok := raw["conversation_id"].(string); ok {
			conversationID = strings.TrimSpace(s)
		}
		switch wl := raw["workspace_locked"].(type) {
		case bool:
			workspaceLocked = wl
		case string:
			low := strings.ToLower(strings.TrimSpace(wl))
			workspaceLocked = low == "1" || low == "true" || low == "yes" || low == "on"
		}
		for _, key := range []string{"attachments", "attachments[]"} {
			switch v := raw[key].(type) {
			case *web.Upload:
				uploads = append(uploads, v)
			case []*web.Upload:
				uploads = append(uploads, v...)
			case []any:
				for _, elem := range v {
					if u, ok := elem.(*web.Upload); ok {
						uploads = append(uploads, u)
					}
				}
			}
		}
	} else {
		var body struct {
			Message         *string `json:"message"`
			ConversationID  *string `json:"conversation_id"`
			WorkspaceLocked bool    `json:"workspace_locked"`
		}
		if err := readJSONBody(r, &body); err != nil {
			errs.Add("message", "Invalid request body.")
			return
		}
		if body.Message != nil {
			message = strings.TrimSpace(*body.Message)
		}
		if body.ConversationID != nil {
			conversationID = strings.TrimSpace(*body.ConversationID)
		}
		workspaceLocked = body.WorkspaceLocked
	}

	if message == "" && len(uploads) == 0 {
		errs.Add("message", "The message field is required when attachments are not present.")
	} else if len([]rune(message)) > MaxMessageLength {
		errs.Add("message", fmt.Sprintf("The message field must not be greater than %d characters.", MaxMessageLength))
	}

	if conversationID != "" && !isUUID(conversationID) {
		errs.Add("conversation_id", "The conversation ID must be a valid UUID.")
	}

	if len(uploads) > MaxAttachmentsPerMessage {
		errs.Add("attachments", fmt.Sprintf("You may attach at most %d files.", MaxAttachmentsPerMessage))
	}
	for i, u := range uploads {
		if u == nil {
			errs.Add(fmt.Sprintf("attachments.%d", i), "Invalid attachment.")
			continue
		}
		if u.Size <= 0 || u.Size > MaxAttachmentBytes {
			errs.Add(fmt.Sprintf("attachments.%d", i), "Each attachment must be between 1 byte and 10 MB.")
		}
		ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(u.Name)), ".")
		if !allowedAttachmentExts[ext] {
			errs.Add(fmt.Sprintf("attachments.%d", i), "Unsupported file type. Allowed: jpg, jpeg, png, webp, gif, pdf, csv, txt.")
		}
	}

	return
}

func storeUploadedAttachments(ctx context.Context, team *models.Team, membership models.Membership, uploads []*web.Upload) ([]ai.Attachment, error) {
	if len(uploads) == 0 {
		return nil, nil
	}

	disk := storage.From(ctx).Disk(AttachmentDisk)
	dir := fmt.Sprintf("assistant-attachments/%d/%d", team.ID, membership.ID)
	attachments := make([]ai.Attachment, 0, len(uploads))
	storedPaths := make([]string, 0, len(uploads))

	cleanup := func() {
		for _, p := range storedPaths {
			_ = disk.Delete(ctx, p)
		}
	}

	for _, u := range uploads {
		f, err := u.Open()
		if err != nil {
			cleanup()
			return nil, err
		}
		data, err := io.ReadAll(io.LimitReader(f, MaxAttachmentBytes+1))
		_ = f.Close()
		if err != nil {
			cleanup()
			return nil, err
		}

		ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(u.Name)), ".")
		if ext == "" {
			ext = "bin"
		}
		filename := newUUIDv7() + "." + ext
		storedPath := dir + "/" + filename

		if err := disk.Put(ctx, storedPath, data); err != nil {
			cleanup()
			return nil, err
		}
		storedPaths = append(storedPaths, storedPath)

		displayName := strings.TrimSpace(u.Name)
		if displayName == "" {
			displayName = filename
		}
		mimeType := strings.TrimSpace(u.ContentType())
		if mimeType == "" {
			mimeType = "application/octet-stream"
		}
		attachments = append(attachments, ai.FromDisk(AttachmentDisk, storedPath).
			Name(displayName).
			ContentType(mimeType))
	}

	return attachments, nil
}

func readJSONBody(r *web.Request, dst any) error {
	if strings.Contains(strings.ToLower(r.Header.Get("Content-Type")), "application/json") {
		if r.Body == nil {
			return nil
		}
		data, err := io.ReadAll(io.LimitReader(r.Body, 2<<20))
		if err != nil {
			return err
		}
		if strings.TrimSpace(string(data)) == "" {
			return nil
		}
		return json.Unmarshal(data, dst)
	}
	return r.BindInto(dst)
}

func decodeMeta(raw *string) map[string]any {
	out := map[string]any{}
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return out
	}
	_ = json.Unmarshal([]byte(*raw), &out)
	return out
}
