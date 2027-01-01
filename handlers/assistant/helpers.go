package assistant

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"go.laravel.com/ai"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/storage"
	"go.laravel.com/web"

	aiactions "app/actions/ai"
	"app/actions/teams"
	"app/agents/tools"
	"app/enums"
	"app/middleware"
	"app/models"
	"app/policies"
)

const (
	// AttachmentDisk is the private storage disk holding assistant uploads.
	AttachmentDisk = "farmwell_private"

	// MaxAttachmentsPerMessage caps uploaded attachments per assistant turn.
	MaxAttachmentsPerMessage = 4

	// MaxAttachmentBytes enforces the 10 MiB per-file limit matching SendAssistantMessageRequest.
	MaxAttachmentBytes = 10 * 1024 * 1024

	// MaxMessageLength caps prompt message length matching SendAssistantMessageRequest.
	MaxMessageLength = 2000

	// DefaultConversationsPerPage is the default page size for assistant conversation history.
	DefaultConversationsPerPage = 20

	// MaxConversationsPerPage caps client-requested conversation page sizes.
	MaxConversationsPerPage = 50

	// MaxConversationTitleLength caps custom conversation titles in runes.
	MaxConversationTitleLength = 120
)

var (
	allowedAttachmentExts = map[string]bool{
		"jpg":  true,
		"jpeg": true,
		"png":  true,
		"webp": true,
		"gif":  true,
		"pdf":  true,
		"csv":  true,
		"txt":  true,
	}

	audioExtensionMimeTypes = map[string]string{
		".ogg":  "audio/ogg",
		".opus": "audio/ogg",
		".mp3":  "audio/mpeg",
		".m4a":  "audio/mp4",
		".aac":  "audio/aac",
		".amr":  "audio/amr",
		".wav":  "audio/wav",
		".webm": "audio/webm",
	}

	whitespaceCollapsePattern = regexp.MustCompile(`\s+`)
	uuidPattern               = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
)

// OwnerForMembership scopes persisted AI conversations strictly to a (team, user) membership.
func OwnerForMembership(membership models.Membership) ai.Owner {
	return tools.ConversationOwnerForMembership(membership.ID)
}

// AssistantProvider returns the configured default AI provider target, or zero when unset.
func AssistantProvider(ctx context.Context) ai.ProviderTarget {
	if p := strings.TrimSpace(aiactions.ResolveAIConfig(ctx).DefaultProvider); p != "" {
		return ai.Provider(p)
	}
	return ai.ProviderTarget{}
}

// AssistantModel returns the configured primary assistant model ID or ai.Balanced.
func AssistantModel(ctx context.Context) ai.Model {
	if m := strings.TrimSpace(aiactions.ResolveAIConfig(ctx).AssistantModel); m != "" {
		return ai.ModelID(m)
	}
	return ai.Balanced
}

// ResolveAssistantModel converts a routed model string into an ai.Model, falling back to AssistantModel.
func ResolveAssistantModel(ctx context.Context, modelID string) ai.Model {
	if trimmed := strings.TrimSpace(modelID); trimmed != "" {
		return ai.ModelID(trimmed)
	}
	return AssistantModel(ctx)
}

func resolveTeamContext(r *web.Request) (*models.User, *models.Team, *web.Response) {
	user := models.CurrentUser(r)
	if user == nil {
		return nil, nil, web.Abort(http.StatusUnauthorized)
	}
	team := middleware.CurrentTeam(r)
	if team == nil {
		return nil, nil, web.Abort(http.StatusNotFound)
	}
	return user, team, nil
}

func teamMembershipFor(r *web.Request, user *models.User, team *models.Team) (models.Membership, *web.Response) {
	if middleware.PlatformAccessTeam(r) != nil {
		return models.Membership{}, web.Abort(http.StatusForbidden)
	}

	membership, err := model.Query[models.Membership]().
		WhereEq("team_id", team.ID).
		WhereEq("user_id", user.ID).
		First(r)
	if err != nil {
		if isNotFound(err) {
			return models.Membership{}, web.Abort(http.StatusNotFound)
		}
		return models.Membership{}, web.Fail(err)
	}

	return membership, nil
}

func membershipFor(r *web.Request, user *models.User, team *models.Team) (models.Membership, *web.Response) {
	if middleware.PlatformAccessTeam(r) != nil {
		return models.Membership{}, web.Abort(http.StatusForbidden)
	}

	ent, err := teams.ResolveWorkspaceEntitlement(r, team)
	if err != nil {
		return models.Membership{}, web.Fail(err)
	}
	if !ent.CanUseAssistant {
		if r.ExpectsJSON() {
			res := web.JSON(map[string]any{
				"message": "You have reached your monthly Starter AI prompt limit. Upgrade in Billing for unlimited AI assistance.",
			})
			res.Status = http.StatusForbidden
			return models.Membership{}, res
		}
		return models.Membership{}, web.Abort(http.StatusForbidden)
	}

	return teamMembershipFor(r, user, team)
}

func verifyConversationOwnership(ctx context.Context, conversationID string, owner ai.Owner) (ai.Conversation, error) {
	return ai.Conversations().Find(ctx, ai.ConversationID(conversationID), owner)
}

// PendingApprovalsFor decodes any paused tool approvals stored on agent_conversations.pending_state.
func PendingApprovalsFor(ctx context.Context, conversationID string, owner ai.Owner) ([]ai.PendingApproval, error) {
	if strings.TrimSpace(conversationID) == "" {
		return nil, nil
	}

	conv, err := ai.Conversations().Find(ctx, ai.ConversationID(conversationID), owner)
	if err != nil {
		return nil, err
	}
	if conv.PendingState == nil || strings.TrimSpace(*conv.PendingState) == "" {
		return nil, nil
	}

	var state struct {
		Pending []ai.PendingApproval `json:"pending"`
	}
	if err := json.Unmarshal([]byte(*conv.PendingState), &state); err != nil {
		return nil, err
	}
	return state.Pending, nil
}

// PresentedApproval aliases tools.PresentedPendingApproval for web and WhatsApp callers.
type PresentedApproval = tools.PresentedPendingApproval

// PresentPendingApprovals formats paused tool approvals via agents/tools with full record label resolution.
func PresentPendingApprovals(ctx context.Context, team *models.Team, user *models.User, approvals []ai.PendingApproval) []PresentedApproval {
	if len(approvals) == 0 {
		return []PresentedApproval{}
	}
	presented, err := tools.PresentPendingApprovals(ctx, *team, *user, approvals)
	if err != nil {
		out := make([]PresentedApproval, 0, len(approvals))
		for _, a := range approvals {
			args := map[string]any{}
			if len(a.Arguments) > 0 {
				_ = json.Unmarshal(a.Arguments, &args)
			}
			var reason *string
			if strings.TrimSpace(a.Message) != "" {
				m := strings.TrimSpace(a.Message)
				reason = &m
			}
			out = append(out, PresentedApproval{
				ID:        a.CallID,
				Tool:      a.ToolName,
				Arguments: args,
				Reason:    reason,
			})
		}
		return out
	}
	return presented
}

func normalizeSuggestions(items []string) []string {
	normalized := make([]string, 0, 3)
	seen := make(map[string]bool, 3)

	for _, item := range items {
		clean := strings.TrimSpace(whitespaceCollapsePattern.ReplaceAllString(item, " "))
		if clean == "" || seen[clean] {
			continue
		}
		seen[clean] = true
		normalized = append(normalized, limitRunes(clean, 90))
		if len(normalized) == 3 {
			break
		}
	}

	return normalized
}

func starterPromptsFor(ctx context.Context, team *models.Team, user *models.User) []string {
	role, _ := policies.TeamRole(ctx, user, team.ID)
	canViewPortal, _ := policies.HasTeamPermission(ctx, user, team, enums.TeamPermissionViewInvestorPortal)
	if role != nil && *role == enums.TeamRoleInvestor && canViewPortal {
		return []string{
			"Summarize my investment balance and recorded funding",
			"Do I have any pending approval requests?",
		}
	}

	canManageFinance, _ := policies.HasTeamPermission(ctx, user, team, enums.TeamPermissionManageFinance)
	if canManageFinance {
		return []string{
			"What is our current funding balance and recent spend?",
			"Request a funding release for this farm",
			"Record a new farm expense for today",
			"Show my budgets and help me edit a budget line",
			"What farm tasks are due this week?",
		}
	}

	return []string{
		"Give me a quick overview of active cycles, stock, and open tasks",
		"Log today's daily production metrics",
		"What farm tasks are due this week?",
	}
}

func isValidAttachmentPath(teamID int64, disk, relPath string) bool {
	if disk != AttachmentDisk || relPath == "" {
		return false
	}
	if strings.Contains(relPath, "..") || strings.HasPrefix(relPath, "/") || strings.ContainsRune(relPath, '\\') {
		return false
	}
	cleaned := path.Clean(relPath)
	prefix := fmt.Sprintf("assistant-attachments/%d/", teamID)
	return cleaned == relPath && strings.HasPrefix(cleaned, prefix)
}

func deleteConversationAttachments(ctx context.Context, team *models.Team, conversationID string) {
	rows, err := db.Table("agent_conversation_messages").
		WhereEq("conversation_id", conversationID).
		Get[ai.ConversationMessage](ctx)
	if err != nil {
		return
	}

	disk := storage.From(ctx).Disk(AttachmentDisk)
	for _, row := range rows {
		if row.Attachments == nil || strings.TrimSpace(*row.Attachments) == "" {
			continue
		}
		var atts []ai.Attachment
		if err := json.Unmarshal([]byte(*row.Attachments), &atts); err != nil {
			continue
		}
		for _, att := range atts {
			if isValidAttachmentPath(team.ID, att.Disk, att.Path) {
				_ = disk.Delete(ctx, att.Path)
			}
		}
	}
}

func presentAttachments(teamSlug string, teamID int64, messageID string, raw *string) []map[string]any {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return []map[string]any{}
	}

	var atts []ai.Attachment
	if err := json.Unmarshal([]byte(*raw), &atts); err != nil || len(atts) == 0 {
		return []map[string]any{}
	}

	out := make([]map[string]any, 0, len(atts))
	for i, att := range atts {
		if !isValidAttachmentPath(teamID, att.Disk, att.Path) {
			continue
		}
		kind := "document"
		mediaType := strings.ToLower(mimeTypeForAttachment(att))
		if strings.HasPrefix(mediaType, "image/") {
			kind = "image"
		} else if strings.HasPrefix(mediaType, "audio/") {
			kind = "audio"
		}
		name := strings.TrimSpace(att.Filename)
		if name == "" {
			name = path.Base(att.Path)
		}
		out = append(out, map[string]any{
			"index": i,
			"name":  name,
			"kind":  kind,
			"url":   middleware.TeamPath(teamSlug, fmt.Sprintf("assistant/messages/%s/attachments/%d", messageID, i)),
		})
	}

	return out
}

func sanitizeDownloadFilename(name string) string {
	base := filepath.Base(strings.TrimSpace(name))
	replacer := strings.NewReplacer("\r", "", "\n", "", `"`, "", "\\", "")
	clean := strings.TrimSpace(replacer.Replace(base))
	if clean == "" || clean == "." || clean == "/" {
		return "attachment"
	}
	return clean
}

func mimeTypeForAttachment(att ai.Attachment) string {
	mediaType := strings.TrimSpace(att.MediaType)
	if mediaType != "" && !strings.EqualFold(mediaType, "application/octet-stream") {
		return mediaType
	}
	ext := strings.ToLower(filepath.Ext(att.Path))
	if ext == "" {
		ext = strings.ToLower(filepath.Ext(att.Filename))
	}
	if m, ok := audioExtensionMimeTypes[ext]; ok {
		return m
	}
	if m := mime.TypeByExtension(ext); m != "" {
		return m
	}
	if mediaType != "" {
		return mediaType
	}
	return "application/octet-stream"
}

func isUUID(value string) bool {
	return uuidPattern.MatchString(strings.TrimSpace(value))
}

func isNotFound(err error) bool {
	var convNotFound *ai.ConversationNotFoundError
	if errors.As(err, &convNotFound) {
		return true
	}
	_, ok := errors.AsType[*db.NotFoundError](err)
	return ok
}

func limitRunes(s string, maxRunes int) string {
	if maxRunes <= 0 || utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	runes := []rune(s)
	return string(runes[:maxRunes])
}

func newUUIDv7() string {
	var b [16]byte
	ms := uint64(time.Now().UnixMilli())
	b[0] = byte(ms >> 40)
	b[1] = byte(ms >> 32)
	b[2] = byte(ms >> 24)
	b[3] = byte(ms >> 16)
	b[4] = byte(ms >> 8)
	b[5] = byte(ms)
	_, _ = rand.Read(b[6:])
	b[6] = (b[6] & 0x0f) | 0x70
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func parseInt64SliceMap(raw any) map[string]any {
	if m, ok := raw.(map[string]any); ok {
		return m
	}
	return map[string]any{}
}

func toolPayloadMap(raw any) map[string]any {
	switch v := raw.(type) {
	case map[string]any:
		return v
	case string:
		var out map[string]any
		if json.Unmarshal([]byte(v), &out) == nil {
			return out
		}
	case []byte:
		var out map[string]any
		if json.Unmarshal(v, &out) == nil {
			return out
		}
	}
	return map[string]any{}
}

func hasActiveInputForm(toolResultsRaw *string) bool {
	if toolResultsRaw == nil || strings.TrimSpace(*toolResultsRaw) == "" {
		return false
	}
	var results []ai.ToolResult
	if err := json.Unmarshal([]byte(*toolResultsRaw), &results); err != nil {
		return false
	}
	for _, res := range results {
		if res.Name != "AskUserInputTool" && res.Name != "ask_user_input" {
			continue
		}
		payload := toolPayloadMap([]byte(res.Output))
		if payload["ui_type"] == "input_form" {
			if fields, ok := payload["fields"].([]any); ok && len(fields) > 0 {
				return true
			}
		}
	}
	return false
}

func strVal(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func formatInt64(v int64) string {
	return strconv.FormatInt(v, 10)
}
