package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"go.laravel.com/ai"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/actions/audit"
	"app/enums"
	"app/models"
	"app/policies"
	"app/support"
)

// Context carries the active workspace, user, conversation, and optional WhatsApp recipient for tool execution.
type Context struct {
	Team           models.Team
	User           models.User
	ConversationID string
	RecipientWaID  string
	Channel        string // "web" (default) or "whatsapp"
}

// OnEvidenceMediaAttached is optionally wired by bootstrap or listeners to dispatch
// VerifyEvidenceMediaJob after commit when conversation evidence images are attached.
// If unset, AttachConversationEvidence falls back to farmops.OnEvidenceUploaded.
var OnEvidenceMediaAttached func(ctx context.Context, mediaID int64) error

// OnSummaryRequested is optionally wired by bootstrap to dispatch GenerateAiSummary
// when GenerateFarmSummaryTool is invoked through WorkspaceActionTool.
var OnSummaryRequested func(ctx context.Context, summaryID int64) error

// OnReportRequested is optionally wired by bootstrap to dispatch GenerateReport
// when export/statement tools are invoked through WorkspaceActionTool.
var OnReportRequested func(ctx context.Context, artifactID int64) error

var datePattern = regexp.MustCompile(`^(\d{4})-(\d{2})-(\d{2})$`)

func (tc Context) allows(ctx context.Context, ability string) (bool, error) {
	return userAllowsAbility(ctx, &tc.User, &tc.Team, ability)
}

func (tc Context) allowsAny(ctx context.Context, abilities []string) (bool, error) {
	return userAllowsAnyAbility(ctx, &tc.User, &tc.Team, abilities)
}

func userAllowsAbility(ctx context.Context, user *models.User, team *models.Team, ability string) (bool, error) {
	if user == nil || team == nil {
		return false, nil
	}

	switch ability {
	case "view":
		return policies.BelongsToTeam(ctx, user, team)
	case "update":
		return policies.HasTeamPermission(ctx, user, team, enums.TeamPermissionUpdateTeam)
	case "delete":
		if team.IsPersonal {
			return false, nil
		}
		return policies.HasTeamPermission(ctx, user, team, enums.TeamPermissionDeleteTeam)
	case "addMember":
		return policies.HasTeamPermission(ctx, user, team, enums.TeamPermissionAddMember)
	case "updateMember":
		return policies.HasTeamPermission(ctx, user, team, enums.TeamPermissionUpdateMember)
	case "removeMember":
		return policies.HasTeamPermission(ctx, user, team, enums.TeamPermissionRemoveMember)
	case "inviteMember":
		return policies.HasTeamPermission(ctx, user, team, enums.TeamPermissionCreateInvitation)
	case "cancelInvitation":
		return policies.HasTeamPermission(ctx, user, team, enums.TeamPermissionCancelInvitation)
	case "manageSettings":
		return policies.HasTeamPermission(ctx, user, team, enums.TeamPermissionManageSettings)
	case "viewAuditEvents":
		return policies.HasTeamPermission(ctx, user, team, enums.TeamPermissionViewAuditEvents)
	case "viewFarmOperations":
		return policies.HasTeamPermission(ctx, user, team, enums.TeamPermissionViewFarmOperations)
	case "manageFarmOperations":
		return policies.HasTeamPermission(ctx, user, team, enums.TeamPermissionManageFarmOperations)
	case "viewFieldWork":
		return hasAnyTeamPermission(ctx, user, team, enums.TeamPermissionViewFarmOperations, enums.TeamPermissionManageFieldWork)
	case "manageFieldWork":
		return hasAnyTeamPermission(ctx, user, team, enums.TeamPermissionManageFarmOperations, enums.TeamPermissionManageFieldWork)
	case "manageHarvests":
		return hasAnyTeamPermission(ctx, user, team, enums.TeamPermissionManageFarmOperations, enums.TeamPermissionManageFinance)
	case "viewFinance":
		return policies.HasTeamPermission(ctx, user, team, enums.TeamPermissionViewFinance)
	case "manageFinance":
		return policies.HasTeamPermission(ctx, user, team, enums.TeamPermissionManageFinance)
	case "viewInvestorPortal":
		return policies.HasTeamPermission(ctx, user, team, enums.TeamPermissionViewInvestorPortal)
	case "viewInvestorAgreements":
		return policies.HasTeamPermission(ctx, user, team, enums.TeamPermissionViewInvestorAgreements)
	case "manageInvestorAgreements":
		return policies.HasTeamPermission(ctx, user, team, enums.TeamPermissionManageInvestorAgreements)
	case "viewApprovalRequests":
		return policies.HasTeamPermission(ctx, user, team, enums.TeamPermissionViewApprovalRequests)
	case "manageApprovalRequests":
		return policies.HasTeamPermission(ctx, user, team, enums.TeamPermissionManageApprovalRequests)
	default:
		return false, nil
	}
}

func userAllowsAnyAbility(ctx context.Context, user *models.User, team *models.Team, abilities []string) (bool, error) {
	for _, ability := range abilities {
		ok, err := userAllowsAbility(ctx, user, team, ability)
		if err != nil {
			return false, err
		}
		if ok {
			return true, nil
		}
	}
	return false, nil
}

func hasAnyTeamPermission(ctx context.Context, user *models.User, team *models.Team, perms ...enums.TeamPermission) (bool, error) {
	for _, perm := range perms {
		ok, err := policies.HasTeamPermission(ctx, user, team, perm)
		if err != nil {
			return false, err
		}
		if ok {
			return true, nil
		}
	}
	return false, nil
}

// teamRole returns the user's membership role in the given team, or empty string if none.
func teamRole(ctx context.Context, user *models.User, teamID int64) (enums.TeamRole, error) {
	role, err := policies.TeamRole(ctx, user, teamID)
	if err != nil || role == nil {
		return "", err
	}
	return *role, nil
}

// parsePositiveMinorAmount parses a strictly positive decimal string with up to two fractional digits into minor units.
func parsePositiveMinorAmount(raw string) (int64, bool) {
	minor, ok := parseNonNegativeMinorAmount(raw)
	if !ok || minor <= 0 {
		return 0, false
	}
	return minor, true
}

// parseNonNegativeMinorAmount parses a non-negative decimal string with up to two fractional digits into minor units.
func parseNonNegativeMinorAmount(raw string) (int64, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.Contains(trimmed, ",") || strings.HasPrefix(trimmed, "-") {
		return 0, false
	}
	minor, err := support.ToMinorUnit(trimmed)
	if err != nil {
		return 0, false
	}
	return minor, true
}

// parseDateString strictly validates YYYY-MM-DD calendar dates.
func parseDateString(raw string) (date.Date, bool) {
	trimmed := strings.TrimSpace(raw)
	if !datePattern.MatchString(trimmed) {
		return date.Date{}, false
	}
	if _, err := time.Parse("2006-01-02", trimmed); err != nil {
		return date.Date{}, false
	}
	d, err := date.Parse(trimmed)
	if err != nil {
		return date.Date{}, false
	}
	return d, true
}

func (tc Context) recordAssistantAudit(ctx context.Context, action string, subjectType string, subjectID *int64, metadata map[string]any) {
	meta := map[string]any{"via": "farmwell_assistant"}
	for k, v := range metadata {
		meta[k] = v
	}

	teamID := tc.Team.ID
	actorID := tc.User.ID
	var st *string
	if subjectType != "" && subjectID != nil && *subjectID > 0 {
		s := subjectType
		st = &s
	}

	_, _ = audit.Record(ctx, audit.Input{
		TeamID:      &teamID,
		ActorID:     &actorID,
		Action:      "assistant." + action,
		SubjectType: st,
		SubjectID:   subjectID,
		Metadata:    meta,
	})
}

func encodeResult(payload map[string]any) (string, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("Unable to encode tool response.")
	}
	return string(raw), nil
}

func errorResult(msg string, extra ...map[string]any) (string, error) {
	payload := map[string]any{"error": msg}
	for _, ex := range extra {
		for k, v := range ex {
			payload[k] = v
		}
	}
	return encodeResult(payload)
}

func safeMapError(msg string) map[string]any {
	return map[string]any{"error": msg}
}

func (tc Context) logToolError(ctx context.Context, tool, stage string, err error) {
	if err == nil {
		return
	}
	channel := tc.Channel
	if channel == "" {
		channel = "web"
	}
	slog.WarnContext(ctx, "assistant tool execution failed",
		"tool", tool,
		"stage", stage,
		"channel", channel,
		"team_id", tc.Team.ID,
		"user_id", tc.User.ID,
		"error", err,
	)
}

func isNotFound(err error) bool {
	_, ok := errors.AsType[*db.NotFoundError](err)
	return ok
}

func strPtrIfNonEmpty(s string) *string {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func int64PtrIfPositive(v int64) *int64 {
	if v <= 0 {
		return nil
	}
	c := v
	return &c
}

func cloneStringPtr(s *string) *string {
	if s == nil {
		return nil
	}
	c := *s
	return &c
}

func limitRunes(s string, max int) string {
	if max <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}

func approvalText(msg string) string {
	return strings.TrimSpace(msg)
}

func userOwnsTeamScope(ctx context.Context, user models.User, team models.Team) (bool, error) {
	return policies.BelongsToTeam(ctx, &user, &team)
}

func isValidMorphSubject(teamID, agreementID, subjectTeamID int64, subjectAgreementID *int64) bool {
	return subjectTeamID == teamID && subjectAgreementID != nil && *subjectAgreementID == agreementID
}

func buildToolSchemaFromMap(name, description string, props map[string]any, required []string) ai.Schema {
	raw := map[string]any{
		"type":                 "object",
		"properties":           props,
		"additionalProperties": false,
	}
	if len(required) > 0 {
		raw["required"] = required
	}
	return ai.Schema{
		Name:        name,
		Description: description,
		Raw:         raw,
	}
}

// teamModelByID fetches a model scoped strictly to team_id.
func teamModelByID[T any](ctx context.Context, teamID, id int64) (T, bool, error) {
	var zero T
	if id <= 0 {
		return zero, false, nil
	}
	rec, err := model.Query[T]().
		WhereEq("team_id", teamID).
		WhereEq("id", id).
		First(ctx)
	if isNotFound(err) {
		return zero, false, nil
	}
	if err != nil {
		return zero, false, err
	}
	return rec, true, nil
}
