package jobs

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	permission "github.com/spatie/laravel-permission-go"
	"go.laravel.com/ai"
	"go.laravel.com/auth"
	"go.laravel.com/cache"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/actions/teams"
	"app/agents"
	"app/classifiers"
	"app/handlers/assistant"
	"app/middleware"
	"app/models"
	"app/services"
)

var (
	waLinkCommandPattern   = regexp.MustCompile(`(?i)^LINK\s+(\d{6})$`)
	waSwitchCommandPattern = regexp.MustCompile(`(?is)^/switch(?:\s+(.+))?$`)
	waCamelPattern         = regexp.MustCompile(`([a-z])([A-Z])`)
	waSpacePattern         = regexp.MustCompile(`\s+`)
)

// ProcessWhatsappAssistantMessage handles an inbound WhatsApp Cloud message:
// account linking, workspace switching, slash commands, interactive approval/suggestion/clarification
// callbacks, media downloads, AI routing, and formatted replies.
type ProcessWhatsappAssistantMessage struct {
	EventID int64          `json:"event_id"`
	Payload map[string]any `json:"payload"`
}

func (ProcessWhatsappAssistantMessage) JobOptions() queue.Options {
	return queue.Options{
		Tries:   1,
		Timeout: 90 * time.Second,
	}
}

func (j ProcessWhatsappAssistantMessage) Handle(ctx context.Context) error {
	event, err := model.Find[models.WhatsappInboundEvent](ctx, j.EventID)
	if err != nil {
		if _, missing := errors.AsType[*db.NotFoundError](err); missing {
			return nil
		}
		return err
	}
	if event.Status == "processed" {
		return nil
	}

	svc := services.From(ctx)
	if svc == nil || svc.WhatsApp == nil {
		return j.markEvent(ctx, &event, "failed", "WhatsApp client unavailable.")
	}
	client := svc.WhatsApp

	waID := services.ResolveWhatsAppSenderID(j.Payload)
	wamid, _ := j.Payload["id"].(string)
	if wamid != "" {
		client.MarkAsRead(ctx, wamid)
	}

	if err := j.process(ctx, &event, waID, wamid, client); err != nil {
		slog.ErrorContext(ctx, "failed processing WhatsApp assistant message", "event_id", event.ID, "error", err)
		_ = j.markEvent(ctx, &event, "failed", err.Error())
		if waID != "" {
			_ = client.SendText(ctx, waID, "Sorry, I could not process that message right now. Please try again in a moment.")
		}
	}

	return nil
}

type waMediaDescriptor struct {
	ID   string `json:"id"`
	Type string `json:"type"`
	Name string `json:"name"`
}

type waPendingClarification struct {
	Token            string             `json:"token"`
	Prompt           string             `json:"prompt"`
	Media            *waMediaDescriptor `json:"media"`
	Wamid            string             `json:"wamid"`
	CandidateTeamIDs []int64            `json:"candidate_team_ids"`
}

func (j ProcessWhatsappAssistantMessage) process(
	ctx context.Context,
	event *models.WhatsappInboundEvent,
	waID string,
	wamid string,
	client *services.WhatsappCloudClient,
) error {
	msgType, _ := j.Payload["type"].(string)
	text := j.extractText(msgType)
	interactiveID := j.extractInteractiveID(msgType)
	media := j.extractMediaDescriptor(msgType)

	if text == "" && interactiveID == "" && media == nil {
		_ = client.SendText(ctx, waID, "I can help with text messages, receipt/field photos, PDF/CSV/TXT documents, and voice notes.")
		return j.markEvent(ctx, event, "ignored", "")
	}

	if match := waLinkCommandPattern.FindStringSubmatch(strings.TrimSpace(text)); len(match) == 2 {
		if err := j.handleLinkCommand(ctx, waID, match[1], client); err != nil {
			return err
		}
		return j.markEvent(ctx, event, "processed", "")
	}

	session, err := j.resolveSession(ctx, waID, client)
	if err != nil {
		return err
	}
	if session == nil {
		return j.markEvent(ctx, event, "ignored", "")
	}

	user, err := model.Find[models.User](ctx, session.UserID)
	if err != nil {
		return err
	}

	var preferred *models.Team
	if session.TeamID != nil {
		if t, err := model.Find[models.Team](ctx, *session.TeamID); err == nil && t.DeletedAt == nil {
			preferred = &t
		}
	}
	if strings.HasPrefix(interactiveID, "wa_appr:") {
		if targetCtx := j.resolvePendingApprovalContext(ctx, session, preferred, &user, interactiveID); targetCtx != nil {
			now := date.Now(ctx).UTC()
			if err := model.Update(ctx, session, db.Values{"last_inbound_at": now}); err != nil {
				return err
			}
			session.LastInboundAt = &now
			if err := j.executeApprovalReply(ctx, session, preferred, targetCtx, &user, client); err != nil {
				return err
			}
			return j.markEvent(ctx, event, "processed", "")
		}
	}
	team, err := j.resolveActiveTeam(ctx, &user, preferred)
	if err != nil {
		return err
	}
	if team == nil {
		_ = client.SendText(ctx, waID, "None of your active Farmwell workspaces currently include Farmwell Assistant access.")
		return j.markEvent(ctx, event, "ignored", "")
	}

	now := date.Now(ctx).UTC()
	updates := db.Values{"last_inbound_at": now}
	switchingTeam := session.TeamID == nil || *session.TeamID != team.ID
	var updatedConvMapPtr *db.JSON[map[string]string]
	if switchingTeam {
		convMap := session.WorkspaceConversationMap()
		if session.TeamID != nil && session.ConversationID != nil && strings.TrimSpace(*session.ConversationID) != "" {
			convMap[strconv.FormatInt(*session.TeamID, 10)] = *session.ConversationID
		}
		if len(convMap) > 0 {
			jMap := db.NewJSON(convMap)
			updates["workspace_conversations"] = &jMap
			updatedConvMapPtr = &jMap
		}
		updates["team_id"] = team.ID
		updates["conversation_id"] = nil
	}
	if err := model.Update(ctx, session, updates); err != nil {
		return err
	}
	session.LastInboundAt = &now
	if switchingTeam {
		session.TeamID = &team.ID
		session.ConversationID = nil
		if updatedConvMapPtr != nil {
			session.WorkspaceConversations = updatedConvMapPtr
		}
	}

	membership, err := model.Query[models.Membership]().
		WhereEq("team_id", team.ID).
		WhereEq("user_id", user.ID).
		First(ctx)
	if err != nil {
		return err
	}

	switch {
	case strings.HasPrefix(interactiveID, "wa_switch:"):
		j.clearPendingClarification(ctx, session.ID)
		if err := j.handleWorkspaceSwitch(ctx, session, &user, interactiveID, client); err != nil {
			return err
		}
		return j.markEvent(ctx, event, "processed", "")

	case strings.HasPrefix(interactiveID, "wa_clarify:"):
		if err := j.handleClarificationReply(ctx, session, team, &user, interactiveID, client); err != nil {
			return err
		}
		return j.markEvent(ctx, event, "processed", "")

	case strings.HasPrefix(interactiveID, "wa_appr:"):
		if err := j.handleApprovalReply(ctx, session, team, &user, membership, interactiveID, client); err != nil {
			return err
		}
		return j.markEvent(ctx, event, "processed", "")

	case strings.HasPrefix(interactiveID, "wa_sug:"):
		prompt := strings.TrimSpace(strings.TrimPrefix(interactiveID, "wa_sug:"))
		if prompt == "" {
			prompt = "Help"
		}
		if err := j.handleConversationTurn(ctx, session, team, &user, membership, prompt, nil, wamid, client); err != nil {
			return err
		}
		return j.markEvent(ctx, event, "processed", "")
	}

	trimmed := strings.TrimSpace(text)
	cmd := strings.ToLower(trimmed)
	if cmd == "/help" || cmd == "/new" || waSwitchCommandPattern.MatchString(trimmed) {
		j.clearPendingClarification(ctx, session.ID)
		var switchQuery string
		if m := waSwitchCommandPattern.FindStringSubmatch(trimmed); len(m) >= 1 && waSwitchCommandPattern.MatchString(trimmed) {
			cmd = "/switch"
			if len(m) >= 2 {
				switchQuery = strings.TrimSpace(m[1])
			}
		}
		if err := j.handleSlashCommand(ctx, cmd, switchQuery, session, team, &user, client); err != nil {
			return err
		}
		return j.markEvent(ctx, event, "processed", "")
	}

	if err := j.handleConversationTurn(ctx, session, team, &user, membership, text, media, wamid, client); err != nil {
		return err
	}
	return j.markEvent(ctx, event, "processed", "")
}

func (j ProcessWhatsappAssistantMessage) extractText(msgType string) string {
	sub, _ := j.Payload[msgType].(map[string]any)
	switch msgType {
	case "text":
		body, _ := sub["body"].(string)
		return strings.TrimSpace(body)
	case "image", "document":
		caption, _ := sub["caption"].(string)
		return strings.TrimSpace(caption)
	default:
		return ""
	}
}

func (j ProcessWhatsappAssistantMessage) extractInteractiveID(msgType string) string {
	if msgType != "interactive" {
		return ""
	}
	inter, _ := j.Payload["interactive"].(map[string]any)
	if btn, ok := inter["button_reply"].(map[string]any); ok {
		if id, ok := btn["id"].(string); ok && id != "" {
			return id
		}
	}
	if lst, ok := inter["list_reply"].(map[string]any); ok {
		if id, ok := lst["id"].(string); ok && id != "" {
			return id
		}
	}
	return ""
}

func (j ProcessWhatsappAssistantMessage) extractMediaDescriptor(msgType string) *waMediaDescriptor {
	if msgType != "image" && msgType != "document" && msgType != "audio" {
		return nil
	}
	sub, _ := j.Payload[msgType].(map[string]any)
	mediaID, _ := sub["id"].(string)
	if mediaID == "" {
		return nil
	}
	name, _ := sub["filename"].(string)
	return &waMediaDescriptor{
		ID:   mediaID,
		Type: msgType,
		Name: strings.TrimSpace(name),
	}
}

func (j ProcessWhatsappAssistantMessage) handleLinkCommand(ctx context.Context, waID, digits string, client *services.WhatsappCloudClient) error {
	sum := sha256.Sum256([]byte(digits))
	codeHash := hex.EncodeToString(sum[:])
	now := date.Now(ctx).UTC()

	linkCode, err := model.Query[models.WhatsappAssistantLinkCode]().
		WhereEq("code_hash", codeHash).
		WhereNull("used_at").
		Where("expires_at", ">", now).
		First(ctx)
	if err != nil {
		if _, missing := errors.AsType[*db.NotFoundError](err); missing {
			_ = client.SendText(ctx, waID, "That link code is invalid or expired. Generate a fresh 6-digit code in Farmwell → Settings → Profile.")
			return nil
		}
		return err
	}

	if err := model.Update(ctx, &linkCode, db.Values{"used_at": now}); err != nil {
		return err
	}

	user, err := model.Find[models.User](ctx, linkCode.UserID)
	if err != nil {
		return err
	}

	var preferred *models.Team
	if linkCode.TeamID != nil {
		if t, err := model.Find[models.Team](ctx, *linkCode.TeamID); err == nil && t.DeletedAt == nil {
			preferred = &t
		}
	}
	team, err := j.resolveActiveTeam(ctx, &user, preferred)
	if err != nil {
		return err
	}

	var teamIDVal any
	if team != nil {
		teamIDVal = team.ID
	}
	active := true
	if _, _, err := model.UpdateOrCreate[models.WhatsappAssistantSession](
		ctx,
		db.Values{"wa_id": waID},
		db.Values{
			"user_id":                 user.ID,
			"team_id":                 teamIDVal,
			"conversation_id":         nil,
			"workspace_conversations": nil,
			"is_active":               active,
			"last_inbound_at":         now,
		},
	); err != nil {
		return err
	}

	workspaceNote := "No workspace with Farmwell Assistant access was found yet."
	if team != nil {
		workspaceNote = fmt.Sprintf("Active workspace: *%s*.", team.Name)
	}
	return client.SendText(
		ctx,
		waID,
		fmt.Sprintf("Your WhatsApp is now connected to Farmwell as *%s*.\n%s\nSend a message, receipt photo, PDF, or voice note anytime. Commands: /switch, /new, /help.", user.Name, workspaceNote),
	)
}

func (j ProcessWhatsappAssistantMessage) resolveSession(ctx context.Context, waID string, client *services.WhatsappCloudClient) (*models.WhatsappAssistantSession, error) {
	session, err := model.Query[models.WhatsappAssistantSession]().
		WhereEq("wa_id", waID).
		First(ctx)
	if err == nil {
		if session.IsActive == nil || !*session.IsActive {
			j.sendRateLimitedNotice(ctx, "wa-disconnected:"+waID, waID,
				"WhatsApp Assistant is disconnected for this number. Reconnect it anytime in Farmwell → Settings → Profile.", client)
			return nil, nil
		}
		return &session, nil
	}
	if _, missing := errors.AsType[*db.NotFoundError](err); !missing {
		return nil, err
	}

	if waAllDigits(waID) {
		user, uErr := model.Query[models.User]().
			WhereEq("phone", "+"+waID).
			WhereNotNull("phone_verified_at").
			First(ctx)
		if uErr == nil {
			var preferred *models.Team
			if user.CurrentTeamID != nil {
				if t, tErr := model.Find[models.Team](ctx, *user.CurrentTeamID); tErr == nil && t.DeletedAt == nil {
					preferred = &t
				}
			}
			team, err := j.resolveActiveTeam(ctx, &user, preferred)
			if err != nil {
				return nil, err
			}
			var teamID *int64
			if team != nil {
				teamID = &team.ID
			}
			active := true
			now := date.Now(ctx).UTC()
			created := models.WhatsappAssistantSession{
				WaID:          waID,
				UserID:        user.ID,
				TeamID:        teamID,
				IsActive:      &active,
				LastInboundAt: &now,
			}
			if err := model.Create(ctx, &created); err != nil {
				return nil, err
			}
			return &created, nil
		}
	}

	j.sendRateLimitedNotice(ctx, "wa-unlinked:"+waID, waID,
		"This WhatsApp number is not linked to a Farmwell account yet. Sign in to Farmwell → Settings → Profile to generate a 6-digit link code, then reply with LINK <code>.", client)
	return nil, nil
}

func (j ProcessWhatsappAssistantMessage) sendRateLimitedNotice(ctx context.Context, key, waID, message string, client *services.WhatsappCloudClient) {
	added, err := cache.Add(ctx, key, true, 15*time.Minute)
	if err != nil || !added {
		return
	}
	_ = client.SendText(ctx, waID, message)
}

func (j ProcessWhatsappAssistantMessage) resolveActiveTeam(ctx context.Context, user *models.User, preferred *models.Team) (*models.Team, error) {
	if preferred != nil && preferred.DeletedAt == nil {
		belongs, err := teams.BelongsToTeam(ctx, user, preferred)
		if err == nil && belongs {
			ent, pErr := teams.ResolveWorkspaceEntitlement(ctx, preferred)
			if pErr == nil && ent.CanUseAssistant {
				return preferred, nil
			}
		}
	}

	enabled, err := assistant.AssistantEnabledTeams(ctx, user)
	if err != nil {
		return nil, err
	}
	if len(enabled) == 0 {
		return nil, nil
	}
	chosen := enabled[0]
	return &chosen, nil
}

func (j ProcessWhatsappAssistantMessage) handleSlashCommand(
	ctx context.Context,
	command string,
	switchQuery string,
	session *models.WhatsappAssistantSession,
	team *models.Team,
	user *models.User,
	client *services.WhatsappCloudClient,
) error {
	switch command {
	case "/help":
		return client.SendText(ctx, session.WaID,
			fmt.Sprintf("*Farmwell Assistant on WhatsApp*\nActive workspace: *%s*\n\n• Ask about any of your farms or workspaces directly by name\n• Ask across *all my farms* for a combined check\n• Send receipt photos, PDFs, or voice notes\n• */switch* or */switch <name>* — change workspace (keeps each chat)\n• */new* — start a fresh conversation in this workspace", team.Name))

	case "/new":
		convMap := session.WorkspaceConversationMap()
		delete(convMap, strconv.FormatInt(team.ID, 10))
		var mapVal any
		var mapPtr *db.JSON[map[string]string]
		if len(convMap) > 0 {
			jMap := db.NewJSON(convMap)
			mapVal = &jMap
			mapPtr = &jMap
		}
		if err := model.Update(ctx, session, db.Values{
			"conversation_id":         nil,
			"workspace_conversations": mapVal,
		}); err != nil {
			return err
		}
		session.ConversationID = nil
		session.WorkspaceConversations = mapPtr
		return client.SendText(ctx, session.WaID, fmt.Sprintf("Started a fresh conversation in *%s*.", team.Name))
	}

	if switchQuery != "" {
		res := assistant.ResolveExplicitWorkspaceSwitch(ctx, user, team, switchQuery)
		switch res.Status {
		case "stay":
			return client.SendText(ctx, session.WaID, fmt.Sprintf("You are already in *%s*.", team.Name))
		case "resolved":
			if res.Team != nil {
				_, resumed, err := j.switchSessionTeam(ctx, session, res.Team, user)
				if err != nil {
					return err
				}
				return j.notifyWorkspaceSwitched(ctx, session, res.Team, user, resumed, client)
			}
		case "ambiguous":
			return j.sendWorkspacePicker(ctx, session.WaID, team, res.Candidates, client,
				func(t models.Team) string { return fmt.Sprintf("wa_switch:%d", t.ID) },
				fmt.Sprintf("Multiple workspaces match *%s*.\nSelect which one to switch to:", switchQuery),
				"🔄 Switch Workspace",
				true,
			)
		case "plan_restricted":
			if res.Team != nil {
				return client.SendText(ctx, session.WaID,
					fmt.Sprintf("*%s* does not currently include WhatsApp Assistant access.\n\nActive workspace: *%s*.", res.Team.Name, team.Name))
			}
		}
		return client.SendText(ctx, session.WaID, j.unmatchedWorkspaceMessage(ctx, switchQuery, team, user))
	}

	enabled, err := assistant.AssistantEnabledTeams(ctx, user)
	if err != nil {
		return err
	}
	if len(enabled) <= 1 {
		return client.SendText(ctx, session.WaID, fmt.Sprintf("You only have one assistant-enabled workspace: *%s*.", team.Name))
	}
	return j.sendWorkspacePicker(ctx, session.WaID, team, enabled, client,
		func(t models.Team) string { return fmt.Sprintf("wa_switch:%d", t.ID) },
		fmt.Sprintf("Current workspace: *%s*\nChoose a workspace to switch to:", team.Name),
		"🔄 Switch Workspace",
		false,
	)
}

func (j ProcessWhatsappAssistantMessage) sendWorkspacePicker(
	ctx context.Context,
	waID string,
	currentTeam *models.Team,
	items []models.Team,
	client *services.WhatsappCloudClient,
	idBuilder func(models.Team) string,
	promptText string,
	header string,
	includeNumberedList bool,
) error {
	body := promptText
	if includeNumberedList {
		lines := make([]string, len(items))
		for i, item := range items {
			lines[i] = fmt.Sprintf("%d. *%s*", i+1, item.Name)
		}
		body += "\n\n" + strings.Join(lines, "\n")
	}

	seenTitles := map[string]bool{}
	uniqueTitles := true
	for _, item := range items {
		key := strings.ToLower(strings.TrimSpace(waLimitRunes(item.Name, 20)))
		if seenTitles[key] {
			uniqueTitles = false
			break
		}
		seenTitles[key] = true
	}

	if len(items) <= 3 && uniqueTitles {
		buttons := make([]services.WhatsAppReplyButton, len(items))
		for i, item := range items {
			buttons[i] = services.WhatsAppReplyButton{
				ID:    idBuilder(item),
				Title: item.Name,
			}
		}
		return client.SendReplyButtons(ctx, waID, body, buttons, header, "Farmwell Assistant")
	}

	rows := make([]services.WhatsAppListRow, len(items))
	for i, item := range items {
		desc := waLimitRunes(item.Name, 72)
		if item.ID == currentTeam.ID {
			desc = "Current workspace"
		}
		rows[i] = services.WhatsAppListRow{
			ID:          idBuilder(item),
			Title:       item.Name,
			Description: desc,
		}
	}
	return client.SendListMessage(ctx, waID, body, "Choose workspace", "Your Workspaces", rows, header, "Farmwell Assistant")
}

func (j ProcessWhatsappAssistantMessage) unmatchedWorkspaceMessage(ctx context.Context, ref string, currentTeam *models.Team, user *models.User) string {
	msg := fmt.Sprintf("I couldn't find an accessible farm or workspace matching *%s*.\n\nActive workspace: *%s*", ref, currentTeam.Name)
	enabled, err := assistant.AssistantEnabledTeams(ctx, user)
	if err == nil && len(enabled) > 1 {
		names := make([]string, len(enabled))
		for i, t := range enabled {
			names[i] = t.Name
		}
		msg += "\nAvailable workspaces: " + strings.Join(names, ", ")
	}
	return msg
}

func (j ProcessWhatsappAssistantMessage) handleClarificationReply(
	ctx context.Context,
	session *models.WhatsappAssistantSession,
	currentTeam *models.Team,
	user *models.User,
	interactiveID string,
	client *services.WhatsappCloudClient,
) error {
	parts := strings.SplitN(interactiveID, ":", 3)
	token := ""
	var targetTeamID int64
	if len(parts) >= 2 {
		token = parts[1]
	}
	if len(parts) >= 3 {
		targetTeamID, _ = strconv.ParseInt(parts[2], 10, 64)
	}

	cached := j.pullPendingClarification(ctx, session.ID)
	targetTeam := findEnabledTeamByID(ctx, user, targetTeamID)
	if targetTeam == nil {
		return client.SendText(ctx, session.WaID, "That workspace is not available for WhatsApp Assistant.")
	}

	pendingOnCurrent := j.pendingForSession(ctx, session, currentTeam, user)
	switched := targetTeam.ID != currentTeam.ID
	var reminder string
	var targetMembership models.Membership
	var err error
	if switched {
		reminder = pendingApprovalReminder(currentTeam.Name, len(pendingOnCurrent))
		targetMembership, _, err = j.switchSessionTeam(ctx, session, targetTeam, user)
	} else {
		targetMembership, err = model.Query[models.Membership]().WhereEq("team_id", targetTeam.ID).WhereEq("user_id", user.ID).First(ctx)
	}
	if err != nil {
		return err
	}

	if cached != nil && cached.Token == token && containsInt64(cached.CandidateTeamIDs, targetTeam.ID) {
		return j.executeConversationTurn(ctx, session, targetTeam, user, targetMembership, cached.Prompt, cached.Media, cached.Wamid, client, switched, reminder)
	}

	return client.SendText(ctx, session.WaID, fmt.Sprintf("Switched to *%s*. Please resend your message.", targetTeam.Name))
}

func (j ProcessWhatsappAssistantMessage) handleWorkspaceSwitch(
	ctx context.Context,
	session *models.WhatsappAssistantSession,
	user *models.User,
	interactiveID string,
	client *services.WhatsappCloudClient,
) error {
	targetID, _ := strconv.ParseInt(strings.TrimPrefix(interactiveID, "wa_switch:"), 10, 64)
	targetTeam := findEnabledTeamByID(ctx, user, targetID)
	if targetTeam == nil {
		return client.SendText(ctx, session.WaID, "That workspace is not available for WhatsApp Assistant.")
	}

	_, resumed, err := j.switchSessionTeam(ctx, session, targetTeam, user)
	if err != nil {
		return err
	}
	return j.notifyWorkspaceSwitched(ctx, session, targetTeam, user, resumed, client)
}

func (j ProcessWhatsappAssistantMessage) switchSessionTeam(
	ctx context.Context,
	session *models.WhatsappAssistantSession,
	targetTeam *models.Team,
	user *models.User,
) (models.Membership, bool, error) {
	convMap := session.WorkspaceConversationMap()
	if session.TeamID != nil && session.ConversationID != nil && *session.ConversationID != "" {
		convMap[strconv.FormatInt(*session.TeamID, 10)] = *session.ConversationID
	}

	targetMembership, err := model.Query[models.Membership]().
		WhereEq("team_id", targetTeam.ID).
		WhereEq("user_id", user.ID).
		First(ctx)
	if err != nil {
		return models.Membership{}, false, err
	}

	var restored *string
	if saved, ok := convMap[strconv.FormatInt(targetTeam.ID, 10)]; ok && saved != "" {
		if _, err := ai.Conversations().Find(ctx, ai.ConversationID(saved), assistant.OwnerForMembership(targetMembership)); err == nil {
			s := saved
			restored = &s
		} else {
			delete(convMap, strconv.FormatInt(targetTeam.ID, 10))
		}
	}

	var mapVal any
	var mapPtr *db.JSON[map[string]string]
	if len(convMap) > 0 {
		jMap := db.NewJSON(convMap)
		mapVal = &jMap
		mapPtr = &jMap
	}
	if err := model.Update(ctx, session, db.Values{
		"team_id":                 targetTeam.ID,
		"conversation_id":         restored,
		"workspace_conversations": mapVal,
	}); err != nil {
		return models.Membership{}, false, err
	}

	session.TeamID = &targetTeam.ID
	session.ConversationID = restored
	session.WorkspaceConversations = mapPtr
	return targetMembership, restored != nil, nil
}

func (j ProcessWhatsappAssistantMessage) notifyWorkspaceSwitched(
	ctx context.Context,
	session *models.WhatsappAssistantSession,
	targetTeam *models.Team,
	user *models.User,
	resumed bool,
	client *services.WhatsappCloudClient,
) error {
	if resumed && session.ConversationID != nil && *session.ConversationID != "" {
		pending := j.pendingForSession(ctx, session, targetTeam, user)
		if len(pending) > 0 {
			return j.sendPendingApprovalButtons(
				ctx,
				session.WaID,
				*session.ConversationID,
				targetTeam,
				user,
				pending,
				client,
				fmt.Sprintf("🔄 Switched to *%s*\n*Pending approval resumed*", targetTeam.Name),
			)
		}
		return client.SendText(ctx, session.WaID, fmt.Sprintf("Switched to *%s* and resumed your previous conversation. Send */new* anytime to start fresh.", targetTeam.Name))
	}
	return client.SendText(ctx, session.WaID, fmt.Sprintf("Switched to *%s* with a fresh conversation.", targetTeam.Name))
}

type waApprovalContext struct {
	team           *models.Team
	membership     models.Membership
	conversationID string
	decisions      ai.Decisions
}

func (j ProcessWhatsappAssistantMessage) handleApprovalReply(
	ctx context.Context,
	session *models.WhatsappAssistantSession,
	team *models.Team,
	user *models.User,
	membership models.Membership,
	interactiveID string,
	client *services.WhatsappCloudClient,
) error {
	_ = team
	_ = user
	_ = membership
	_ = interactiveID
	return client.SendText(ctx, session.WaID, "That pending action is no longer awaiting approval.")
}

func (j ProcessWhatsappAssistantMessage) executeApprovalReply(
	ctx context.Context,
	session *models.WhatsappAssistantSession,
	currentTeam *models.Team,
	targetCtx *waApprovalContext,
	user *models.User,
	client *services.WhatsappCloudClient,
) error {
	switched := currentTeam == nil || targetCtx.team.ID != currentTeam.ID
	if switched {
		if _, _, err := j.switchSessionTeam(ctx, session, targetCtx.team, user); err != nil {
			return err
		}
	}

	turnCtx := waBuildTurnContext(ctx, targetCtx.team, user, nil, targetCtx.conversationID)
	def, err := agents.FarmwellAssistant(turnCtx, *targetCtx.team, *user, agents.FarmwellAssistantOptions{
		Channel:               "whatsapp",
		WhatsappRecipientWaID: session.WaID,
		ConversationID:        targetCtx.conversationID,
	})
	if err != nil {
		return err
	}

	resp, err := def.Resume(ai.ConversationID(targetCtx.conversationID), targetCtx.decisions, assistant.OwnerForMembership(targetCtx.membership)).
		Provider(assistant.AssistantProvider(turnCtx)).
		Model(assistant.AssistantModel(turnCtx)).
		Timeout(65 * time.Second).
		Run(turnCtx)
	if err != nil {
		return err
	}

	return j.deliverAgentResponse(ctx, session, targetCtx.team, user, "Approval decision", resp, client, switched, "")
}

func (j ProcessWhatsappAssistantMessage) resolvePendingApprovalContext(
	ctx context.Context,
	session *models.WhatsappAssistantSession,
	preferred *models.Team,
	user *models.User,
	interactiveID string,
) *waApprovalContext {
	parts := strings.SplitN(interactiveID, ":", 3)
	action := ""
	target := ""
	if len(parts) >= 2 {
		action = parts[1]
	}
	if len(parts) >= 3 {
		target = parts[2]
	}

	if preferred != nil && preferred.DeletedAt == nil &&
		session.ConversationID != nil && strings.TrimSpace(*session.ConversationID) != "" {
		if m, err := model.Query[models.Membership]().
			WhereEq("team_id", preferred.ID).
			WhereEq("user_id", user.ID).
			First(ctx); err == nil {
			owner := assistant.OwnerForMembership(m)
			if pending, err := assistant.PendingApprovalsFor(ctx, *session.ConversationID, owner); err == nil {
				if dec, ok := matchApprovalDecisions(pending, *session.ConversationID, action, target); ok {
					return &waApprovalContext{
						team:           preferred,
						membership:     m,
						conversationID: *session.ConversationID,
						decisions:      dec,
					}
				}
			}
		}
	}

	savedMap := session.WorkspaceConversationMap()
	if len(savedMap) == 0 {
		return nil
	}

	teamIDs := make([]int64, 0, len(savedMap))
	for teamIDKey := range savedMap {
		if id, err := strconv.ParseInt(teamIDKey, 10, 64); err == nil && id > 0 {
			teamIDs = append(teamIDs, id)
		}
	}
	sort.Slice(teamIDs, func(i, j int) bool { return teamIDs[i] < teamIDs[j] })

	for _, teamID := range teamIDs {
		convID := strings.TrimSpace(savedMap[strconv.FormatInt(teamID, 10)])
		if convID == "" {
			continue
		}
		if preferred != nil && teamID == preferred.ID &&
			session.ConversationID != nil && convID == strings.TrimSpace(*session.ConversationID) {
			continue
		}
		candTeam, err := model.Find[models.Team](ctx, teamID)
		if err != nil || candTeam.DeletedAt != nil {
			continue
		}
		candMembership, err := model.Query[models.Membership]().
			WhereEq("team_id", candTeam.ID).
			WhereEq("user_id", user.ID).
			First(ctx)
		if err != nil {
			continue
		}
		owner := assistant.OwnerForMembership(candMembership)
		pending, err := assistant.PendingApprovalsFor(ctx, convID, owner)
		if err != nil {
			continue
		}
		if dec, ok := matchApprovalDecisions(pending, convID, action, target); ok {
			tCopy := candTeam
			return &waApprovalContext{
				team:           &tCopy,
				membership:     candMembership,
				conversationID: convID,
				decisions:      dec,
			}
		}
	}

	return nil
}

func matchApprovalDecisions(pending []ai.PendingApproval, conversationID, action, target string) (ai.Decisions, bool) {
	decisions := ai.NewDecisions()
	matched := false

	switch action {
	case "approve_all", "reject_all":
		if target == conversationID && len(pending) > 0 {
			for _, item := range pending {
				if action == "approve_all" {
					decisions = decisions.Approve(item.CallID)
				} else {
					decisions = decisions.Deny(item.CallID, "Declined via WhatsApp.")
				}
			}
			matched = true
		}
	case "approve", "reject":
		for _, item := range pending {
			if item.CallID == target {
				if action == "approve" {
					decisions = decisions.Approve(item.CallID)
				} else {
					decisions = decisions.Deny(item.CallID, "Declined via WhatsApp.")
				}
				matched = true
			}
		}
	}
	return decisions, matched
}

func (j ProcessWhatsappAssistantMessage) handleConversationTurn(
	ctx context.Context,
	session *models.WhatsappAssistantSession,
	team *models.Team,
	user *models.User,
	membership models.Membership,
	text string,
	media *waMediaDescriptor,
	wamid string,
	client *services.WhatsappCloudClient,
) error {
	pendingOnCurrent := j.pendingForSession(ctx, session, team, user)

	pendingClarify := j.pullPendingClarification(ctx, session.ID)
	if pendingClarify != nil && media == nil && strings.TrimSpace(text) != "" {
		if chosen := assistant.ResolveWorkspaceFromCandidates(ctx, user, pendingClarify.CandidateTeamIDs, text); chosen != nil {
			switched := chosen.ID != team.ID
			reminder := ""
			targetMembership := membership
			var err error
			if switched {
				reminder = pendingApprovalReminder(team.Name, len(pendingOnCurrent))
				targetMembership, _, err = j.switchSessionTeam(ctx, session, chosen, user)
				if err != nil {
					return err
				}
			}
			return j.executeConversationTurn(ctx, session, chosen, user, targetMembership, pendingClarify.Prompt, pendingClarify.Media, pendingClarify.Wamid, client, switched, reminder)
		}
	}

	resolution := assistant.ResolveWorkspaceForMessage(ctx, user, team, text)
	switch resolution.Status {
	case "all_workspaces":
		scope := resolution.Scope
		if scope == "" {
			scope = "overview"
		}
		summary := assistant.QueryAuthorizedWorkspaces(ctx, user, scope, session)
		return client.SendText(ctx, session.WaID, assistant.FormatAllWorkspacesWhatsApp(summary))

	case "ambiguous":
		token := randomTokenHex(6)
		candIDs := make([]int64, len(resolution.Candidates))
		for i, cand := range resolution.Candidates {
			candIDs[i] = cand.ID
		}
		j.storePendingClarification(ctx, session.ID, waPendingClarification{
			Token:            token,
			Prompt:           text,
			Media:            media,
			Wamid:            wamid,
			CandidateTeamIDs: candIDs,
		})
		label := resolution.Reference
		if label == "" {
			label = text
		}
		return j.sendWorkspacePicker(ctx, session.WaID, team, resolution.Candidates, client,
			func(t models.Team) string { return fmt.Sprintf("wa_clarify:%s:%d", token, t.ID) },
			fmt.Sprintf("Multiple workspaces match *%s*.\nWhich one did you mean? Tap a choice or reply with its number:", label),
			"🔎 Choose Workspace",
			true,
		)

	case "plan_restricted":
		if resolution.Team != nil {
			return client.SendText(ctx, session.WaID,
				fmt.Sprintf("*%s* does not currently include WhatsApp Assistant access.\n\nActive workspace: *%s*.", resolution.Team.Name, team.Name))
		}

	case "unmatched":
		if resolution.Reference != "" {
			return client.SendText(ctx, session.WaID, j.unmatchedWorkspaceMessage(ctx, resolution.Reference, team, user))
		}
	}

	switched := false
	reminder := ""
	if resolution.Status == "resolved" && resolution.Team != nil {
		reminder = pendingApprovalReminder(team.Name, len(pendingOnCurrent))
		team = resolution.Team
		var err error
		membership, _, err = j.switchSessionTeam(ctx, session, team, user)
		if err != nil {
			return err
		}
		switched = true
	} else if len(pendingOnCurrent) > 0 && session.ConversationID != nil {
		return j.sendPendingApprovalButtons(ctx, session.WaID, *session.ConversationID, team, user, pendingOnCurrent, client,
			"Please approve or decline the pending action before sending a new message:")
	}

	return j.executeConversationTurn(ctx, session, team, user, membership, text, media, wamid, client, switched, reminder)
}

func (j ProcessWhatsappAssistantMessage) executeConversationTurn(
	ctx context.Context,
	session *models.WhatsappAssistantSession,
	team *models.Team,
	user *models.User,
	membership models.Membership,
	text string,
	media *waMediaDescriptor,
	wamid string,
	client *services.WhatsappCloudClient,
	switched bool,
	pendingReminder string,
) error {
	if switched && session.ConversationID != nil && *session.ConversationID != "" {
		pendingOnTarget := j.pendingForSession(ctx, session, team, user)
		if len(pendingOnTarget) > 0 {
			heading := fmt.Sprintf("🔄 Switched to *%s*\nPlease approve or decline the pending action before sending a new message:", team.Name)
			if pendingReminder != "" {
				heading += "\n> ⏳ " + pendingReminder
			}
			return j.sendPendingApprovalButtons(ctx, session.WaID, *session.ConversationID, team, user, pendingOnTarget, client, heading)
		}
	}

	var attachments []ai.Attachment
	if media != nil {
		stored, err := client.DownloadMedia(ctx, media.ID, team.ID, membership.ID, media.Name)
		if err != nil || stored == nil {
			return client.SendText(ctx, session.WaID,
				"Sorry, that file type or size is not supported. Send JPG/PNG/WebP photos, PDF/CSV/TXT documents, or voice notes under 10 MB.")
		}
		attachments = append(attachments, ai.FromDisk(assistant.AttachmentDisk, stored.Path).
			Name(stored.Name).
			ContentType(stored.Mime))
		if text == "" {
			switch stored.Kind {
			case "image":
				text = "Please review the attached image."
			case "audio":
				text = "Please listen to the attached voice note and respond."
			default:
				text = "Please review the attached document."
			}
		}
	}

	routing := classifiers.RouteAssistantTurn(ctx, *team, *user, text, "whatsapp", len(attachments) > 0)
	if routing.Reaction != nil && *routing.Reaction != "" && wamid != "" {
		_ = client.SendReaction(ctx, session.WaID, wamid, *routing.Reaction)
	}

	var convIDStr string
	if session.ConversationID != nil {
		convIDStr = *session.ConversationID
	}
	turnCtx := waBuildTurnContext(ctx, team, user, &routing, convIDStr)
	def, err := agents.FarmwellAssistant(turnCtx, *team, *user, agents.FarmwellAssistantOptions{
		Channel:               "whatsapp",
		WhatsappRecipientWaID: session.WaID,
		ConversationID:        convIDStr,
		Routing:               &routing,
	})
	if err != nil {
		return err
	}

	selectedModel := assistant.AssistantModel(turnCtx)
	if routing.Model != nil && strings.TrimSpace(*routing.Model) != "" {
		selectedModel = ai.ModelID(strings.TrimSpace(*routing.Model))
	}

	convID := ai.ConversationID(convIDStr)

	pending := def.Prompt(text).
		Provider(assistant.AssistantProvider(turnCtx)).
		Model(selectedModel).
		Timeout(65*time.Second).
		Conversation(convID, assistant.OwnerForMembership(membership))
	if len(attachments) > 0 {
		pending = pending.Attach(attachments...)
	}

	resp, err := pending.Run(turnCtx)
	if err != nil {
		return err
	}

	if resp.ConversationID != "" {
		cid := string(resp.ConversationID)
		convMap := session.WorkspaceConversationMap()
		convMap[strconv.FormatInt(team.ID, 10)] = cid
		jMap := db.NewJSON(convMap)
		if err := model.Update(ctx, session, db.Values{
			"conversation_id":         cid,
			"workspace_conversations": &jMap,
		}); err != nil {
			return err
		}
		session.ConversationID = &cid
		session.WorkspaceConversations = &jMap
	}

	return j.deliverAgentResponse(ctx, session, team, user, text, resp, client, switched, pendingReminder)
}

func (j ProcessWhatsappAssistantMessage) deliverAgentResponse(
	ctx context.Context,
	session *models.WhatsappAssistantSession,
	team *models.Team,
	user *models.User,
	userPrompt string,
	resp *ai.Response[string],
	client *services.WhatsappCloudClient,
	switched bool,
	pendingReminder string,
) error {
	if resp.AwaitingApproval() && session.ConversationID != nil && *session.ConversationID != "" {
		heading := "*Approval required*"
		if switched {
			heading = fmt.Sprintf("🔄 Switched to *%s*\n*Approval required*", team.Name)
		}
		if pendingReminder != "" {
			heading += "\n> ⏳ " + pendingReminder
		}
		return j.sendPendingApprovalButtons(ctx, session.WaID, *session.ConversationID, team, user, resp.PendingApprovals, client, heading)
	}

	reply := strings.TrimSpace(resp.Text)
	if reply == "" {
		reply = "Done."
	}

	formatted := services.FormatForWhatsApp(reply)
	if switched {
		banner := fmt.Sprintf("> 🔄 Switched to *%s*\n", team.Name)
		if pendingReminder != "" {
			banner += fmt.Sprintf("> ⏳ %s\n", pendingReminder)
		}
		formatted = banner + "\n" + formatted
	}

	buttons := j.suggestFollowUpButtons(ctx, team, user, userPrompt, formatted)
	if len(buttons) > 0 {
		if utf8.RuneCountInString(formatted) <= 950 {
			if err := client.SendReplyButtons(
				ctx,
				session.WaID,
				formatted,
				buttons,
				fmt.Sprintf("🌱 %s", team.Name),
				"Farmwell Assistant · /switch to change farm",
			); err == nil {
				return nil
			}
		} else {
			if err := client.SendText(ctx, session.WaID, formatted); err != nil {
				return err
			}
			_ = client.SendReplyButtons(
				ctx,
				session.WaID,
				"Quick next steps:",
				buttons,
				"",
				fmt.Sprintf("Farmwell Assistant · %s", team.Name),
			)
			return nil
		}
	}

	return client.SendText(ctx, session.WaID, formatted)
}

func (j ProcessWhatsappAssistantMessage) suggestFollowUpButtons(ctx context.Context, team *models.Team, user *models.User, userPrompt, assistantReply string) []services.WhatsAppReplyButton {
	if ent, err := teams.ResolveWorkspaceEntitlement(ctx, team); err != nil || !ent.CanUseAssistant {
		return nil
	}
	sugCtx := agents.WithSuggestFollowUpsContext(
		permission.WithTeam(auth.WithUser(ctx, user), strconv.FormatInt(team.ID, 10)),
		*team,
		*user,
		"whatsapp",
	)
	def, err := agents.SuggestAssistantFollowUps(sugCtx, *team, *user, "whatsapp")
	if err != nil {
		return nil
	}
	resp, err := def.Prompt("User: " + userPrompt + "\n\nAssistant: " + waLimitRunes(assistantReply, 800)).Run(sugCtx)
	if err != nil {
		return nil
	}

	var buttons []services.WhatsAppReplyButton
	seen := map[string]bool{}
	for _, item := range resp.Output.Suggestions {
		clean := strings.TrimSpace(waSpacePattern.ReplaceAllString(item, " "))
		title := strings.TrimSpace(waLimitRunes(clean, 20))
		key := strings.ToLower(title)
		if title == "" || seen[key] {
			continue
		}
		seen[key] = true
		buttons = append(buttons, services.WhatsAppReplyButton{
			ID:    "wa_sug:" + strings.TrimSpace(waLimitRunes(clean, 200)),
			Title: title,
		})
		if len(buttons) == 3 {
			break
		}
	}
	return buttons
}

func (j ProcessWhatsappAssistantMessage) sendPendingApprovalButtons(
	ctx context.Context,
	waID string,
	conversationID string,
	team *models.Team,
	user *models.User,
	approvals []ai.PendingApproval,
	client *services.WhatsappCloudClient,
	heading string,
) error {
	presented := assistant.PresentPendingApprovals(ctx, team, user, approvals)
	lines := make([]string, len(presented))
	for i, item := range presented {
		label := ""
		if item.Reason != nil {
			label = strings.TrimSpace(*item.Reason)
		}
		if label == "" {
			tool := strings.ReplaceAll(item.Tool, "Tool", "")
			label = strings.TrimSpace(waCamelPattern.ReplaceAllString(tool, "$1 $2"))
			if label == "" {
				label = "Action"
			}
		}
		lines[i] = "• " + label
	}
	body := heading + "\n" + strings.Join(lines, "\n")

	if len(approvals) == 1 {
		id := approvals[0].CallID
		return client.SendReplyButtons(
			ctx,
			waID,
			body,
			[]services.WhatsAppReplyButton{
				{ID: "wa_appr:approve:" + id, Title: "Approve"},
				{ID: "wa_appr:reject:" + id, Title: "Decline"},
			},
			"⚠️ Approval Required",
			fmt.Sprintf("Farmwell · %s", team.Name),
		)
	}

	return client.SendReplyButtons(
		ctx,
		waID,
		body,
		[]services.WhatsAppReplyButton{
			{ID: "wa_appr:approve_all:" + conversationID, Title: "Approve all"},
			{ID: "wa_appr:reject_all:" + conversationID, Title: "Decline all"},
		},
		"⚠️ Approval Required",
		fmt.Sprintf("Farmwell · %s", team.Name),
	)
}

func (j ProcessWhatsappAssistantMessage) pendingForSession(ctx context.Context, session *models.WhatsappAssistantSession, team *models.Team, user *models.User) []ai.PendingApproval {
	if session.ConversationID == nil || *session.ConversationID == "" {
		return nil
	}
	membership, err := model.Query[models.Membership]().WhereEq("team_id", team.ID).WhereEq("user_id", user.ID).First(ctx)
	if err != nil {
		return nil
	}
	pending, err := assistant.PendingApprovalsFor(ctx, *session.ConversationID, assistant.OwnerForMembership(membership))
	if err != nil {
		return nil
	}
	return pending
}

func (j ProcessWhatsappAssistantMessage) storePendingClarification(ctx context.Context, sessionID int64, data waPendingClarification) {
	_ = cache.Put(ctx, clarificationCacheKey(sessionID), data, 15*time.Minute)
}

func (j ProcessWhatsappAssistantMessage) pullPendingClarification(ctx context.Context, sessionID int64) *waPendingClarification {
	val, found, err := cache.Pull[waPendingClarification](ctx, clarificationCacheKey(sessionID))
	if err != nil || !found {
		return nil
	}
	return &val
}

func (j ProcessWhatsappAssistantMessage) clearPendingClarification(ctx context.Context, sessionID int64) {
	_ = cache.Forget(ctx, clarificationCacheKey(sessionID))
}

func (j ProcessWhatsappAssistantMessage) markEvent(ctx context.Context, event *models.WhatsappInboundEvent, status, errMsg string) error {
	now := date.Now(ctx).UTC()
	var errVal any
	var errPtr *string
	if errMsg != "" {
		errVal = errMsg
		errPtr = &errMsg
	}
	if err := model.Update(ctx, event, db.Values{
		"status":        status,
		"error_message": errVal,
		"processed_at":  now,
	}); err != nil {
		return err
	}
	event.Status = status
	event.ErrorMessage = errPtr
	event.ProcessedAt = &now
	return nil
}

func waBuildTurnContext(ctx context.Context, team *models.Team, user *models.User, routing *classifiers.AssistantRoutingDecision, conversationID string) context.Context {
	out := auth.WithUser(ctx, user)
	out = middleware.WithCurrentTeam(out, team)
	out = permission.WithTeam(out, strconv.FormatInt(team.ID, 10))
	out = agents.WithFarmwellAssistantContext(out, *team, *user, "whatsapp", routing, conversationID)
	return out
}

func findEnabledTeamByID(ctx context.Context, user *models.User, teamID int64) *models.Team {
	if teamID <= 0 {
		return nil
	}
	enabled, err := assistant.AssistantEnabledTeams(ctx, user)
	if err != nil {
		return nil
	}
	for i := range enabled {
		if enabled[i].ID == teamID {
			t := enabled[i]
			return &t
		}
	}
	return nil
}

func clarificationCacheKey(sessionID int64) string {
	return fmt.Sprintf("whatsapp_assistant:clarify:%d", sessionID)
}

func pendingApprovalReminder(teamName string, count int) string {
	if count <= 0 {
		return ""
	}
	suffix := "s"
	if count == 1 {
		suffix = ""
	}
	return fmt.Sprintf("*%s* still has %d pending action%s awaiting approval.", teamName, count, suffix)
}

func waAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func waLimitRunes(s string, maxRunes int) string {
	if maxRunes <= 0 || utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	runes := []rune(s)
	return string(runes[:maxRunes])
}

func containsInt64(list []int64, target int64) bool {
	for _, v := range list {
		if v == target {
			return true
		}
	}
	return false
}

func randomTokenHex(nBytes int) string {
	buf := make([]byte, nBytes)
	_, _ = rand.Read(buf)
	return hex.EncodeToString(buf)
}
