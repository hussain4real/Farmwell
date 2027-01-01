package assistant

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"go.laravel.com/model"

	"app/actions/teams"
	"app/enums"
	"app/models"
	"app/policies"
	"app/support"
)

// WorkspaceOption mirrors the workspace summary sent to web and WhatsApp clients.
type WorkspaceOption struct {
	ID    int64    `json:"id"`
	Name  string   `json:"name"`
	Slug  string   `json:"slug"`
	Role  *string  `json:"role"`
	Farms []string `json:"farms"`
}

// WorkspaceResolution describes how an assistant message maps to authorized workspaces.
type WorkspaceResolution struct {
	Status          string // "stay", "resolved", "ambiguous", "plan_restricted", "unmatched", "all_workspaces"
	Team            *models.Team
	Candidates      []models.Team
	Reference       string
	Scope           string
	MatchedFarmName string
}

// CrossWorkspaceSummary aggregates status across all assistant-enabled workspaces for a user.
type CrossWorkspaceSummary struct {
	Scope                 string                 `json:"scope"`
	WorkspaceCount        int                    `json:"workspace_count"`
	TotalPendingApprovals int                    `json:"total_pending_approvals"`
	TotalOpenTasks        int                    `json:"total_open_tasks"`
	TotalPausedActions    int                    `json:"total_paused_actions"`
	Workspaces            []CrossWorkspaceDetail `json:"workspaces"`
}

// CrossWorkspaceDetail summarizes one workspace in a cross-workspace query.
type CrossWorkspaceDetail struct {
	ID                            int64               `json:"id"`
	Name                          string              `json:"name"`
	Slug                          string              `json:"slug"`
	Role                          *string             `json:"role"`
	Farms                         []string            `json:"farms"`
	PendingApprovalsCount         *int                `json:"pending_approvals_count"`
	PendingApprovals              []CrossApprovalItem `json:"pending_approvals"`
	OpenTasksCount                *int                `json:"open_tasks_count"`
	OpenTasks                     []CrossTaskItem     `json:"open_tasks"`
	ActiveCyclesCount             *int                `json:"active_cycles_count"`
	PausedAssistantApprovalsCount int                 `json:"paused_assistant_approvals_count"`
}

// CrossApprovalItem holds a summarized approval request for cross-workspace queries.
type CrossApprovalItem struct {
	ID              int64   `json:"id"`
	SubjectName     *string `json:"subject_name"`
	AgreementTitle  *string `json:"agreement_title"`
	Status          string  `json:"status"`
	RequestedAmount string  `json:"requested_amount"`
	Currency        string  `json:"currency"`
	RequestedAt     string  `json:"requested_at"`
}

// CrossTaskItem holds a summarized open farm task for cross-workspace queries.
type CrossTaskItem struct {
	Title  string  `json:"title"`
	Status string  `json:"status"`
	DueOn  *string `json:"due_on"`
}

var (
	wsGenericContainerWords = map[string]bool{
		"farm": true, "farms": true, "workspace": true, "workspaces": true, "team": true, "teams": true,
	}
	wsDomainGenericWords = map[string]bool{
		"farm": true, "farms": true, "workspace": true, "workspaces": true, "team": true, "teams": true,
		"agro": true, "agriculture": true, "enterprise": true, "enterprises": true, "ltd": true,
		"limited": true, "llc": true, "inc": true, "fish": true, "poultry": true, "crop": true,
		"crops": true, "livestock": true, "aquaculture": true, "catfish": true, "broiler": true,
		"broilers": true, "layer": true, "layers": true, "dairy": true, "pond": true, "ponds": true,
		"ranch": true, "orchard": true, "estate": true, "block": true, "unit": true, "house": true,
		"pen": true, "the": true, "and": true, "for": true, "of": true,
	}
	wsCommonWords = map[string]bool{
		"green": true, "blue": true, "red": true, "black": true, "white": true, "golden": true,
		"silver": true, "river": true, "valley": true, "north": true, "south": true, "east": true,
		"west": true, "lush": true, "palm": true, "royal": true, "prime": true, "first": true,
		"star": true, "spring": true, "fresh": true, "good": true, "best": true, "main": true,
		"active": true, "current": true, "other": true, "another": true, "new": true, "next": true,
		"last": true, "daily": true, "total": true, "full": true, "whole": true, "check": true,
		"show": true, "open": true, "view": true, "list": true, "find": true, "help": true,
		"send": true, "tell": true, "give": true, "switch": true, "change": true, "approvals": true,
		"approval": true, "pending": true, "updates": true, "update": true, "status": true,
		"activities": true, "activity": true, "expenses": true, "expense": true, "balance": true,
		"tasks": true, "task": true, "logs": true, "summary": true, "report": true, "reports": true,
		"statement": true, "overview": true, "budget": true, "feed": true, "feeding": true,
		"mortality": true, "harvest": true, "sales": true, "stock": true, "inventory": true,
		"health": true, "water": true, "eggs": true, "record": true, "please": true, "about": true,
		"from": true, "with": true, "this": true, "that": true, "what": true, "which": true,
		"where": true, "when": true, "does": true, "have": true, "been": true, "today": true,
		"yesterday": true, "month": true, "week": true, "year": true, "money": true, "paid": true,
		"cost": true, "price": true, "plan": true, "work": true, "wait": true, "hello": true,
		"thank": true, "thanks": true, "look": true, "looks": true, "leaves": true, "leaf": true,
	}
	// Generic words filtered only during explicit workspace-reference extraction so
	// phrases like "organic farm practices" or "upcoming farm tasks" are ignored
	// without weakening target-name scoring in wsScoreTargets.
	wsExtractionStopWords = map[string]bool{
		"any": true, "all": true, "some": true, "each": true, "every": true, "none": true,
		"your": true, "our": true, "their": true, "these": true, "those": true, "not": true,
		"never": true, "only": true, "just": true, "also": true, "modify": true, "edit": true,
		"delete": true, "remove": true, "create": true, "manage": true, "explain": true, "improve": true,
		"compare": true, "upcoming": true, "existing": true, "general": true, "normal": true,
		"sample": true, "dummy": true, "example": true, "entire": true, "single": true,
		"multiple": true, "individual": true, "specific": true, "particular": true, "different": true,
		"similar": true, "certain": true, "various": true, "several": true, "local": true,
		"small": true, "large": true, "average": true, "typical": true, "modern": true,
		"commercial": true, "organic": true, "sustainable": true, "rural": true, "urban": true,
		"nearby": true, "personal": true, "shared": true, "public": true, "private": true,
		"default": true, "actual": true, "real": true, "live": true, "data": true, "info": true,
		"information": true, "details": true, "settings": true, "metrics": true, "stats": true,
		"numbers": true, "figures": true, "practices": true, "tips": true, "advice": true,
		"guide": true, "ideas": true, "options": true, "tools": true, "equipment": true,
		"supplies": true, "workers": true, "staff": true, "yield": true, "yields": true,
		"costs": true, "prices": true, "profits": true, "revenue": true, "income": true,
		"operations": true, "management": true, "production": true, "performance": true,
		"efficiency": true, "productivity": true, "records": true, "history": true,
	}
	wsPrepositions = map[string]bool{
		"on": true, "for": true, "in": true, "at": true, "about": true, "from": true, "of": true, "to": true,
	}
	wsHardBoundaryWords = map[string]bool{
		// Prepositions.
		"on": true, "for": true, "in": true, "at": true, "about": true, "from": true, "of": true,
		"to": true, "by": true, "with": true, "without": true, "into": true, "onto": true,
		"over": true, "under": true, "across": true, "through": true, "between": true, "among": true,
		"around": true, "within": true, "during": true, "before": true, "after": true, "since": true,
		"until": true, "toward": true, "towards": true, "against": true, "regarding": true,
		"concerning": true, "per": true, "via": true, "as": true, "than": true, "like": true,
		// Determiners, articles, quantifiers, comparatives, and pronouns.
		"a": true, "an": true, "the": true, "my": true, "our": true, "your": true, "his": true,
		"her": true, "its": true, "their": true, "this": true, "that": true, "these": true,
		"those": true, "any": true, "all": true, "some": true, "every": true, "each": true,
		"no": true, "none": true, "neither": true, "either": true, "both": true, "few": true,
		"many": true, "several": true, "various": true, "multiple": true, "other": true,
		"another": true, "such": true, "same": true, "own": true, "more": true, "most": true,
		"less": true, "least": true, "i": true, "we": true, "you": true, "they": true, "he": true,
		"she": true, "it": true, "me": true, "us": true, "him": true, "them": true, "who": true,
		"whom": true, "whose": true, "which": true, "what": true, "whatever": true,
		"whichever": true, "everyone": true, "anyone": true, "someone": true, "nobody": true,
		"everybody": true, "anybody": true, "somebody": true,
		// Clause conjunctions (excluding "and" and "&" for names like "Smith & Sons Farm"),
		// negations, contraction fragments, fillers, and pure auxiliaries.
		"or": true, "nor": true, "but": true, "yet": true, "so": true, "if": true, "unless": true,
		"whether": true, "while": true, "when": true, "where": true, "why": true, "how": true,
		"because": true, "although": true, "though": true, "not": true, "never": true, "dont": true,
		"cant": true, "wont": true, "isnt": true, "arent": true, "doesnt": true, "didnt": true,
		"just": true, "only": true, "also": true, "already": true, "now": true, "then": true,
		"here": true, "there": true, "please": true, "maybe": true, "actually": true, "really": true,
		"very": true, "too": true, "is": true, "are": true, "was": true, "were": true, "be": true,
		"been": true, "being": true, "am": true, "do": true, "does": true, "did": true, "doing": true,
		"done": true, "have": true, "has": true, "had": true, "having": true, "could": true,
		"would": true, "should": true, "shall": true, "might": true, "must": true, "t": true,
		"s": true, "d": true, "m": true, "re": true, "ve": true, "ll": true, "let": true,
	}
	// Modals/adverbs that also appear as common proper names or farm-name words.
	wsNameBoundaryWords = map[string]bool{
		"will": true, "may": true, "can": true, "even": true, "still": true,
	}
	// Action verbs that also appear as proper-name adjectives/nouns in farm names
	// (e.g. "Clear Water Farm", "Open Meadow Farm", "Post Oak Farm", "Link Farm").
	wsNameOverlappingVerbWords = map[string]bool{
		"clear": true, "close": true, "link": true, "log": true, "open": true, "post": true,
		"save": true, "view": true,
	}
	// Conversational & imperative action verbs.
	wsVerbBoundaryWords = map[string]bool{
		"check": true, "checking": true, "show": true, "showing": true, "open": true, "opening": true,
		"view": true, "viewing": true, "get": true, "getting": true, "list": true, "listing": true,
		"find": true, "finding": true, "see": true, "seeing": true, "rename": true, "renaming": true,
		"create": true, "creating": true, "created": true, "delete": true, "deleting": true,
		"deleted": true, "remove": true, "removing": true, "removed": true, "edit": true,
		"editing": true, "edited": true, "update": true, "updating": true, "updated": true,
		"modify": true, "modifying": true, "modified": true, "mutate": true, "mutating": true,
		"alter": true, "touch": true, "adjust": true, "manage": true, "managing": true,
		"invite": true, "setup": true, "configure": true, "build": true, "start": true, "stop": true,
		"close": true, "archive": true, "restore": true, "export": true, "download": true,
		"print": true, "share": true, "reset": true, "clear": true, "link": true, "connect": true,
		"disconnect": true, "enable": true, "disable": true, "save": true, "log": true, "post": true,
		"add": true, "adding": true, "move": true, "copy": true, "assign": true, "approve": true,
		"reject": true, "decline": true, "deny": true, "review": true, "prepare": true,
		"generate": true, "calculate": true, "compare": true, "summarize": true, "explain": true,
		"describe": true, "analyze": true, "analyse": true, "inspect": true, "audit": true,
		"verify": true, "confirm": true, "validate": true, "track": true, "monitor": true,
		"improve": true, "optimize": true, "increase": true, "reduce": true, "record": true,
		"recording": true, "keep": true, "leave": true, "skip": true, "avoid": true, "prevent": true,
		"protect": true, "preserve": true, "want": true, "need": true, "prefer": true, "ask": true,
		"asking": true, "help": true, "helping": true, "say": true, "reply": true, "respond": true,
		"answer": true, "make": true, "take": true, "put": true, "set": true, "setting": true,
		"use": true, "using": true, "choose": true, "pick": true, "select": true, "visit": true,
		"go": true, "come": true, "stay": true, "switch": true, "change": true, "changing": true,
		"tell": true, "give": true, "send": true, "owns": true, "owned": true, "include": true,
		"includes": true, "contain": true, "contains": true, "affect": true, "affects": true,
	}
	wsLeadingWords = map[string]bool{
		"and": true, "&": true,
		"on": true, "for": true, "in": true, "at": true, "about": true, "from": true, "of": true,
		"to": true, "by": true, "with": true, "check": true, "show": true, "open": true, "view": true,
		"get": true, "list": true, "find": true, "see": true, "rename": true, "create": true,
		"delete": true, "remove": true, "edit": true, "update": true, "manage": true, "invite": true,
		"setup": true, "configure": true, "build": true, "start": true, "stop": true, "close": true,
		"archive": true, "restore": true, "export": true, "download": true, "print": true, "share": true,
		"reset": true, "clear": true, "link": true, "connect": true, "disconnect": true, "enable": true,
		"disable": true, "save": true, "log": true, "post": true, "add": true, "move": true, "copy": true,
		"assign": true, "approve": true, "reject": true, "decline": true, "review": true, "prepare": true,
		"generate": true, "calculate": true, "compare": true, "summarize": true, "into": true, "as": true,
		"any": true, "all": true, "is": true, "are": true, "was": true, "were": true, "has": true,
		"have": true, "does": true, "did": true, "do": true, "can": true, "what": true, "which": true,
		"how": true, "where": true, "when": true, "approvals": true, "approval": true, "updates": true,
		"status": true, "pending": true, "activities": true, "activity": true,
		"expenses": true, "expense": true, "balance": true, "balances": true, "tasks": true, "task": true,
		"logs": true, "record": true, "records": true, "summary": true, "report": true,
		"reports": true, "statement": true, "overview": true, "budget": true, "budgets": true,
		"feed": true, "feeding": true, "mortality": true, "harvest": true, "harvests": true, "sales": true,
		"stock": true, "inventory": true, "health": true, "switch": true, "change": true, "use": true,
		"go": true, "the": true, "my": true, "our": true, "this": true, "that": true, "your": true,
		"his": true, "her": true, "their": true, "its": true, "a": true, "an": true, "new": true,
		"next": true, "other": true, "another": true, "current": true, "active": true, "main": true,
		"daily": true, "total": true, "full": true, "whole": true, "latest": true, "recent": true,
		"today": true, "yesterday": true, "please": true, "tell": true, "me": true, "us": true,
		"give": true, "send": true,
	}

	wsAllPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)\b(?:across\s+all|all\s+(?:of\s+)?(?:my|our)|every|any\s+of\s+(?:my|our)|which|list\s+(?:all\s+)?(?:my|our)|show\s+(?:all\s+)?(?:my|our))\s+(?:authorized\s+|accessible\s+)?(?:farms|workspaces)\b`),
		regexp.MustCompile(`(?i)\b(?:across|in)\s+all\s+(?:my\s+|our\s+)?(?:farms|workspaces)\b`),
		regexp.MustCompile(`(?i)\b(?:my|all)\s+(?:farms|workspaces)\s+(?:summary|overview|status|approvals|pending|tasks)\b`),
	}
	wsApprovalsScopePattern = regexp.MustCompile(`(?i)\b(?:approval|approvals|approve|pending|clarification)\b`)
	wsTasksScopePattern     = regexp.MustCompile(`(?i)\b(?:task|tasks|due|overdue)\b`)
	wsPossessiveRefPattern  = regexp.MustCompile(`(?i)\b([A-Za-z0-9&\-]+(?:\s+[A-Za-z0-9&\-]+){0,3})\s*['’]s\s+((?:(?:fish|poultry|crop|livestock|catfish|broiler|layer|dairy)\s+)?(?:farm|farms|workspace|ranch|orchard|estate|pond|ponds))\b`)
	wsDirectRefPattern      = regexp.MustCompile(`(?i)\b([A-Za-z0-9&\-]+(?:\s+[A-Za-z0-9&\-]+){0,3})\s+(farm|farms|workspace|ranch|orchard|estate)\b`)
	wsPossessiveNormPattern = regexp.MustCompile(`(?i)\b([a-z0-9]+)'s\b`)
	wsNonAlnumNormPattern   = regexp.MustCompile(`[^a-z0-9]+`)
)

// AssistantEnabledTeams returns all non-deleted teams user belongs to whose plan allows Assistant.
func AssistantEnabledTeams(ctx context.Context, user *models.User) ([]models.Team, error) {
	allTeams, err := userTeamsOrdered(ctx, user)
	if err != nil {
		return nil, err
	}

	out := make([]models.Team, 0, len(allTeams))
	for _, t := range allTeams {
		ent, err := teams.ResolveWorkspaceEntitlement(ctx, &t)
		if err != nil {
			continue
		}
		if ent.CanUseAssistant {
			out = append(out, t)
		}
	}

	return out, nil
}

// AvailableWorkspacesFor lists assistant-enabled workspaces and authorized farm names for user.
func AvailableWorkspacesFor(ctx context.Context, user *models.User) []WorkspaceOption {
	enabled, err := AssistantEnabledTeams(ctx, user)
	if err != nil {
		return []WorkspaceOption{}
	}

	out := make([]WorkspaceOption, 0, len(enabled))
	for _, team := range enabled {
		var rolePtr *string
		if role, err := policies.TeamRole(ctx, user, team.ID); err == nil && role != nil {
			r := role.String()
			rolePtr = &r
		}
		farms := AuthorizedFarmsForTeam(ctx, user, &team)
		names := make([]string, 0, len(farms))
		for _, f := range farms {
			names = append(names, f.Name)
		}
		out = append(out, WorkspaceOption{
			ID:    team.ID,
			Name:  team.Name,
			Slug:  team.Slug,
			Role:  rolePtr,
			Farms: names,
		})
	}
	return out
}

// AuthorizedFarmsForTeam lists farms within team that user is permitted to see.
func AuthorizedFarmsForTeam(ctx context.Context, user *models.User, team *models.Team) []models.Farm {
	canField, _ := policies.HasTeamPermission(ctx, user, team, enums.TeamPermissionViewFarmOperations)
	if !canField {
		canField, _ = policies.HasTeamPermission(ctx, user, team, enums.TeamPermissionManageFieldWork)
	}
	canFinance, _ := policies.HasTeamPermission(ctx, user, team, enums.TeamPermissionViewFinance)
	canAgreements, _ := policies.HasTeamPermission(ctx, user, team, enums.TeamPermissionViewInvestorAgreements)

	if canField || canFinance || canAgreements {
		farms, err := model.Query[models.Farm]().
			WhereEq("team_id", team.ID).
			OrderBy("name").
			Get(ctx)
		if err != nil {
			return nil
		}
		return farms
	}

	canPortal, _ := policies.HasTeamPermission(ctx, user, team, enums.TeamPermissionViewInvestorPortal)
	if !canPortal {
		return nil
	}

	role, _ := policies.TeamRole(ctx, user, team.ID)
	q := model.Query[models.InvestorAgreement]().WhereEq("team_id", team.ID)
	if role != nil && *role == enums.TeamRoleInvestor {
		q = q.WhereEq("investor_id", user.ID)
	}
	agreements, err := q.Get(ctx)
	if err != nil || len(agreements) == 0 {
		return nil
	}

	farmIDs := make([]int64, 0, len(agreements))
	for _, ag := range agreements {
		farmIDs = append(farmIDs, ag.FarmID)
	}
	farms, err := model.Query[models.Farm]().
		WhereEq("team_id", team.ID).
		WhereIn("id", farmIDs).
		OrderBy("name").
		Get(ctx)
	if err != nil {
		return nil
	}
	return farms
}

// ResolveWorkspaceForMessage resolves cross-workspace references inside a chat prompt.
func ResolveWorkspaceForMessage(ctx context.Context, user *models.User, currentTeam *models.Team, message string) WorkspaceResolution {
	if strings.TrimSpace(message) == "" {
		return WorkspaceResolution{Status: "stay", Team: currentTeam}
	}
	return resolveWorkspace(ctx, user, currentTeam, message, false)
}

// ResolveExplicitWorkspaceSwitch resolves an explicit /switch <query> target workspace.
func ResolveExplicitWorkspaceSwitch(ctx context.Context, user *models.User, currentTeam *models.Team, query string) WorkspaceResolution {
	return resolveWorkspace(ctx, user, currentTeam, strings.TrimSpace(query), true)
}

// ResolveWorkspaceFromCandidates picks one candidate team matching the user's clarification reply.
func ResolveWorkspaceFromCandidates(ctx context.Context, user *models.User, candidateTeamIDs []int64, reply string) *models.Team {
	trimmed := strings.TrimSpace(reply)
	if trimmed == "" || len(candidateTeamIDs) == 0 {
		return nil
	}

	enabled, err := AssistantEnabledTeams(ctx, user)
	if err != nil {
		return nil
	}
	byID := make(map[int64]models.Team, len(enabled))
	for _, t := range enabled {
		byID[t.ID] = t
	}

	if idx, err := strconv.Atoi(trimmed); err == nil {
		if idx >= 1 && idx <= len(candidateTeamIDs) {
			if t, ok := byID[candidateTeamIDs[idx-1]]; ok {
				chosen := t
				return &chosen
			}
		}
		return nil
	}

	candidates := make([]models.Team, 0, len(candidateTeamIDs))
	for _, id := range candidateTeamIDs {
		if t, ok := byID[id]; ok {
			candidates = append(candidates, t)
		}
	}
	if len(candidates) == 0 {
		return nil
	}

	normalized := wsNormalize(trimmed)
	tokens := wsTokenize(normalized)
	winners := wsTopScoringTeams(ctx, candidates, user, normalized, tokens, trimmed, true, false, true)
	if len(winners) == 1 {
		chosen := winners[0].team
		return &chosen
	}

	var meaningful []string
	for _, tok := range tokens {
		if !wsGenericContainerWords[tok] {
			meaningful = append(meaningful, tok)
		}
	}
	if len(meaningful) == 0 {
		return nil
	}

	var matched []models.Team
	for _, cand := range candidates {
		labels := []string{cand.Name}
		for _, f := range AuthorizedFarmsForTeam(ctx, user, &cand) {
			labels = append(labels, f.Name)
		}
		for _, label := range labels {
			targetTokens := wsTokenize(wsNormalize(label))
			if wsAllTokensMatch(meaningful, targetTokens) {
				matched = append(matched, cand)
				break
			}
		}
	}
	if len(matched) == 1 {
		return &matched[0]
	}
	return nil
}

// QueryAuthorizedWorkspaces summarizes approvals, open tasks, cycles, and paused WhatsApp actions across workspaces.
func QueryAuthorizedWorkspaces(ctx context.Context, user *models.User, scope string, session *models.WhatsappAssistantSession) CrossWorkspaceSummary {
	if scope == "" {
		scope = "overview"
	}

	enabled, _ := AssistantEnabledTeams(ctx, user)
	details := make([]CrossWorkspaceDetail, 0, len(enabled))
	totalApprovals := 0
	totalTasks := 0
	totalPaused := 0

	for _, team := range enabled {
		role, _ := policies.TeamRole(ctx, user, team.ID)
		var rolePtr *string
		if role != nil {
			r := role.String()
			rolePtr = &r
		}

		farms := AuthorizedFarmsForTeam(ctx, user, &team)
		farmNames := make([]string, 0, len(farms))
		for _, f := range farms {
			farmNames = append(farmNames, f.Name)
		}

		var approvalsCount *int
		approvalItems := []CrossApprovalItem{}
		canViewApprovals, _ := policies.HasTeamPermission(ctx, user, &team, enums.TeamPermissionViewApprovalRequests)
		canViewPortal, _ := policies.HasTeamPermission(ctx, user, &team, enums.TeamPermissionViewInvestorPortal)
		if canViewApprovals || canViewPortal {
			investorOnly := !canViewApprovals || (role != nil && *role == enums.TeamRoleInvestor)
			q := model.Query[models.ApprovalRequest]().
				With("investor_agreement").
				WhereEq("team_id", team.ID).
				WhereIn("status", []string{
					enums.ApprovalRequestStatusPending.String(),
					enums.ApprovalRequestStatusClarificationRequested.String(),
				})
			if investorOnly {
				agreements, _ := model.Query[models.InvestorAgreement]().
					WhereEq("team_id", team.ID).
					WhereEq("investor_id", user.ID).
					Get(ctx)
				ids := make([]int64, 0, len(agreements))
				for _, ag := range agreements {
					ids = append(ids, ag.ID)
				}
				if len(ids) == 0 {
					zero := 0
					approvalsCount = &zero
				} else {
					q = q.WhereIn("investor_agreement_id", ids)
				}
			}
			if approvalsCount == nil {
				cnt, _ := q.Count(ctx)
				approvalsCount = &cnt
				totalApprovals += cnt

				rows, _ := q.OrderByDesc("id").Limit(5).Get(ctx)
				for _, item := range rows {
					var agTitle *string
					if item.InvestorAgreement != nil {
						t := item.InvestorAgreement.Title
						agTitle = &t
					}
					approvalItems = append(approvalItems, CrossApprovalItem{
						ID:              item.ID,
						AgreementTitle:  agTitle,
						Status:          item.Status,
						RequestedAmount: support.ToDecimal(item.RequestedAmountMinor),
						Currency:        item.Currency,
						RequestedAt:     item.RequestedAt.Format("2006-01-02"),
					})
				}
			}
		}

		var tasksCount *int
		taskItems := []CrossTaskItem{}
		canField, _ := policies.HasTeamPermission(ctx, user, &team, enums.TeamPermissionViewFarmOperations)
		if !canField {
			canField, _ = policies.HasTeamPermission(ctx, user, &team, enums.TeamPermissionManageFieldWork)
		}
		if canField {
			tq := model.Query[models.FarmTask]().
				WhereEq("team_id", team.ID).
				WhereIn("status", []string{
					enums.FarmTaskStatusPlanned.String(),
					enums.FarmTaskStatusInProgress.String(),
					enums.FarmTaskStatusDelayed.String(),
					enums.FarmTaskStatusBlocked.String(),
				})
			cnt, _ := tq.Count(ctx)
			tasksCount = &cnt
			totalTasks += cnt

			tasks, _ := tq.OrderBy("due_on").Limit(3).Get(ctx)
			for _, task := range tasks {
				due := task.DueOn.String()
				taskItems = append(taskItems, CrossTaskItem{
					Title:  task.Title,
					Status: task.Status,
					DueOn:  &due,
				})
			}
		}

		var cyclesCount *int
		canFinance, _ := policies.HasTeamPermission(ctx, user, &team, enums.TeamPermissionViewFinance)
		if canField || canFinance {
			cnt, _ := model.Query[models.ProductionCycle]().
				WhereEq("team_id", team.ID).
				WhereIn("status", []string{
					enums.ProductionCycleStatusActive.String(),
					enums.ProductionCycleStatusPlanned.String(),
					enums.ProductionCycleStatusDelayed.String(),
				}).
				Count(ctx)
			cyclesCount = &cnt
		}

		pausedCount := 0
		if session != nil {
			if savedConv := session.ConversationIDForTeam(team.ID); savedConv != "" {
				if membership, err := model.Query[models.Membership]().WhereEq("team_id", team.ID).WhereEq("user_id", user.ID).First(ctx); err == nil {
					if pending, err := PendingApprovalsFor(ctx, savedConv, OwnerForMembership(membership)); err == nil {
						pausedCount = len(pending)
						totalPaused += pausedCount
					}
				}
			}
		}

		details = append(details, CrossWorkspaceDetail{
			ID:                            team.ID,
			Name:                          team.Name,
			Slug:                          team.Slug,
			Role:                          rolePtr,
			Farms:                         farmNames,
			PendingApprovalsCount:         approvalsCount,
			PendingApprovals:              approvalItems,
			OpenTasksCount:                tasksCount,
			OpenTasks:                     taskItems,
			ActiveCyclesCount:             cyclesCount,
			PausedAssistantApprovalsCount: pausedCount,
		})
	}

	return CrossWorkspaceSummary{
		Scope:                 scope,
		WorkspaceCount:        len(details),
		TotalPendingApprovals: totalApprovals,
		TotalOpenTasks:        totalTasks,
		TotalPausedActions:    totalPaused,
		Workspaces:            details,
	}
}

// FormatAllWorkspacesWhatsApp renders a cross-workspace summary formatted for WhatsApp.
func FormatAllWorkspacesWhatsApp(summary CrossWorkspaceSummary) string {
	var header string
	switch summary.Scope {
	case "approvals":
		header = fmt.Sprintf("> *%d workspaces* · *%d* pending approval%s",
			summary.WorkspaceCount, summary.TotalPendingApprovals, pluralS(summary.TotalPendingApprovals))
		if summary.TotalPausedActions > 0 {
			header += fmt.Sprintf(" · *%d* chat confirmation%s", summary.TotalPausedActions, pluralS(summary.TotalPausedActions))
		}
	case "tasks":
		header = fmt.Sprintf("> *%d workspaces* · *%d* open task%s",
			summary.WorkspaceCount, summary.TotalOpenTasks, pluralS(summary.TotalOpenTasks))
	default:
		header = fmt.Sprintf("> *%d workspaces* · *%d* approval%s · *%d* open task%s",
			summary.WorkspaceCount, summary.TotalPendingApprovals, pluralS(summary.TotalPendingApprovals),
			summary.TotalOpenTasks, pluralS(summary.TotalOpenTasks))
	}

	sections := []string{header}
	for _, ws := range summary.Workspaces {
		lines := []string{fmt.Sprintf("🌱 *%s*", ws.Name)}
		if len(ws.Farms) > 0 {
			lines = append(lines, "Farms: "+strings.Join(ws.Farms, ", "))
		}
		if ws.PendingApprovalsCount != nil && (summary.Scope != "tasks" || *ws.PendingApprovalsCount > 0) {
			lines = append(lines, fmt.Sprintf("Approvals: *%d*", *ws.PendingApprovalsCount))
			for _, item := range ws.PendingApprovals {
				label := fmt.Sprintf("Request #%d", item.ID)
				if item.SubjectName != nil && *item.SubjectName != "" {
					label = *item.SubjectName
				} else if item.AgreementTitle != nil && *item.AgreementTitle != "" {
					label = *item.AgreementTitle
				}
				lines = append(lines, fmt.Sprintf("• %s (%s %s)", label, item.Currency, item.RequestedAmount))
			}
		}
		if ws.OpenTasksCount != nil && summary.Scope != "approvals" {
			lines = append(lines, fmt.Sprintf("Open tasks: *%d*", *ws.OpenTasksCount))
			for _, task := range ws.OpenTasks {
				due := ""
				if task.DueOn != nil && *task.DueOn != "" {
					due = " (due " + *task.DueOn + ")"
				}
				lines = append(lines, fmt.Sprintf("• %s%s", task.Title, due))
			}
		}
		if ws.PausedAssistantApprovalsCount > 0 {
			lines = append(lines, fmt.Sprintf("⏳ *%d* pending chat confirmation%s", ws.PausedAssistantApprovalsCount, pluralS(ws.PausedAssistantApprovalsCount)))
		}
		sections = append(sections, strings.Join(lines, "\n"))
	}
	sections = append(sections, "Name any farm or workspace to dive deeper.")
	return strings.Join(sections, "\n\n")
}

// FormatAllWorkspacesWeb renders a cross-workspace summary formatted as markdown for web chat.
func FormatAllWorkspacesWeb(summary CrossWorkspaceSummary) string {
	var heading string
	switch summary.Scope {
	case "approvals":
		heading = fmt.Sprintf("### Pending approvals across %d authorized workspaces (%d total)", summary.WorkspaceCount, summary.TotalPendingApprovals)
	case "tasks":
		heading = fmt.Sprintf("### Open tasks across %d authorized workspaces (%d total)", summary.WorkspaceCount, summary.TotalOpenTasks)
	default:
		heading = fmt.Sprintf("### Overview across %d authorized workspaces", summary.WorkspaceCount)
	}

	lines := []string{heading}
	for _, ws := range summary.Workspaces {
		roleSuffix := ""
		if ws.Role != nil && *ws.Role != "" {
			roleSuffix = " · " + strings.ReplaceAll(*ws.Role, "_", " ")
		}
		lines = append(lines, "", fmt.Sprintf("**%s**%s", ws.Name, roleSuffix))
		if len(ws.Farms) > 0 {
			lines = append(lines, "- Farms: "+strings.Join(ws.Farms, ", "))
		}
		if ws.PendingApprovalsCount != nil && (summary.Scope != "tasks" || *ws.PendingApprovalsCount > 0) {
			lines = append(lines, fmt.Sprintf("- Pending approvals: **%d**", *ws.PendingApprovalsCount))
			for _, item := range ws.PendingApprovals {
				label := fmt.Sprintf("Request #%d", item.ID)
				if item.SubjectName != nil && *item.SubjectName != "" {
					label = *item.SubjectName
				} else if item.AgreementTitle != nil && *item.AgreementTitle != "" {
					label = *item.AgreementTitle
				}
				lines = append(lines, fmt.Sprintf("  - %s — %s %s (%s)", label, item.Currency, item.RequestedAmount, item.RequestedAt))
			}
		}
		if ws.OpenTasksCount != nil && summary.Scope != "approvals" {
			lines = append(lines, fmt.Sprintf("- Open tasks: **%d**", *ws.OpenTasksCount))
			for _, task := range ws.OpenTasks {
				due := ""
				if task.DueOn != nil && *task.DueOn != "" {
					due = " (due " + *task.DueOn + ")"
				}
				lines = append(lines, fmt.Sprintf("  - %s%s", task.Title, due))
			}
		}
		if ws.ActiveCyclesCount != nil && summary.Scope == "overview" {
			lines = append(lines, fmt.Sprintf("- Active/planned cycles: **%d**", *ws.ActiveCyclesCount))
		}
	}
	lines = append(lines, "", "Select any workspace below or name it in chat to inspect or act on its records.")
	return strings.Join(lines, "\n")
}

func userTeamsOrdered(ctx context.Context, user *models.User) ([]models.Team, error) {
	return model.Query[models.Team]().
		Join("team_members", "teams.id", "=", "team_members.team_id").
		WhereEq("team_members.user_id", user.ID).
		WhereNull("teams.deleted_at").
		OrderBy("teams.name").
		Get(ctx)
}

type wsScoreWinner struct {
	team     models.Team
	score    int
	farmName string
}

type wsTarget struct {
	label    string
	farmName string
}

func resolveWorkspace(ctx context.Context, user *models.User, currentTeam *models.Team, message string, explicitSwitch bool) WorkspaceResolution {
	if !explicitSwitch {
		if scope := wsDetectAllScope(message); scope != "" {
			return WorkspaceResolution{Status: "all_workspaces", Scope: scope}
		}
	}

	allTeams, err := userTeamsOrdered(ctx, user)
	if err != nil {
		return WorkspaceResolution{Status: "stay", Team: currentTeam}
	}

	var assistantTeams, restrictedTeams []models.Team
	for _, cand := range allTeams {
		ent, err := teams.ResolveWorkspaceEntitlement(ctx, &cand)
		if err != nil || !ent.CanUseAssistant {
			restrictedTeams = append(restrictedTeams, cand)
		} else {
			assistantTeams = append(assistantTeams, cand)
		}
	}

	explicitRef := message
	ignoredGenericRef := false
	if !explicitSwitch {
		explicitRef, ignoredGenericRef = wsExtractExplicitRefInfo(message)
	}
	normalized := wsNormalize(message)
	tokens := wsTokenize(normalized)

	winners := wsTopScoringTeams(ctx, assistantTeams, user, normalized, tokens, explicitRef, explicitSwitch, ignoredGenericRef, true)
	if len(winners) == 1 {
		winner := winners[0]
		status := "resolved"
		if winner.team.ID == currentTeam.ID {
			status = "stay"
		}
		teamCopy := winner.team
		return WorkspaceResolution{
			Status:          status,
			Team:            &teamCopy,
			Reference:       explicitRef,
			MatchedFarmName: winner.farmName,
		}
	}
	if len(winners) > 1 {
		cands := make([]models.Team, len(winners))
		for i, w := range winners {
			cands[i] = w.team
		}
		ref := explicitRef
		if ref == "" {
			ref = message
		}
		return WorkspaceResolution{
			Status:     "ambiguous",
			Candidates: cands,
			Reference:  ref,
		}
	}

	if len(restrictedTeams) > 0 {
		restrictedWinners := wsTopScoringTeams(ctx, restrictedTeams, user, normalized, tokens, explicitRef, explicitSwitch, ignoredGenericRef, false)
		if len(restrictedWinners) > 0 {
			teamCopy := restrictedWinners[0].team
			ref := explicitRef
			if ref == "" {
				ref = teamCopy.Name
			}
			return WorkspaceResolution{
				Status:    "plan_restricted",
				Team:      &teamCopy,
				Reference: ref,
			}
		}
	}

	if explicitRef != "" {
		return WorkspaceResolution{
			Status:    "unmatched",
			Reference: explicitRef,
		}
	}

	return WorkspaceResolution{Status: "stay", Team: currentTeam}
}

func wsTopScoringTeams(ctx context.Context, list []models.Team, user *models.User, normalizedMsg string, msgTokens []string, explicitRef string, explicitSwitch, ignoredGenericRef, includeFarms bool) []wsScoreWinner {
	bestScore := 0
	var winners []wsScoreWinner
	for _, team := range list {
		targets := []wsTarget{{label: team.Name}}
		if includeFarms {
			for _, f := range AuthorizedFarmsForTeam(ctx, user, &team) {
				targets = append(targets, wsTarget{label: f.Name, farmName: f.Name})
			}
		}
		score, farmName := wsScoreTargets(targets, normalizedMsg, msgTokens, explicitRef, explicitSwitch, ignoredGenericRef)
		if score == 0 {
			continue
		}
		if score > bestScore {
			bestScore = score
			winners = []wsScoreWinner{{team: team, score: score, farmName: farmName}}
		} else if score == bestScore {
			winners = append(winners, wsScoreWinner{team: team, score: score, farmName: farmName})
		}
	}
	return winners
}

func wsScoreTargets(targets []wsTarget, normalizedMsg string, msgTokens []string, explicitRef string, explicitSwitch, ignoredGenericRef bool) (int, string) {
	refTokens := wsTokenize(wsNormalize(explicitRef))
	refDistinctive := wsDistinctiveTokens(refTokens)
	var refMeaningful []string
	for _, t := range refTokens {
		if !wsGenericContainerWords[t] {
			refMeaningful = append(refMeaningful, t)
		}
	}

	bestScore := 0
	bestFarm := ""

	for _, target := range targets {
		targetPhrase := wsNormalize(target.label)
		targetTokens := wsTokenize(targetPhrase)
		var coreTokens []string
		for _, t := range targetTokens {
			if !wsGenericContainerWords[t] {
				coreTokens = append(coreTokens, t)
			}
		}
		corePhrase := strings.Join(coreTokens, " ")
		distinctive := wsDistinctiveTokens(targetTokens)
		distinctivePhrase := strings.Join(distinctive, " ")

		genericMatches := 0
		for _, tok := range targetTokens {
			if wsDomainGenericWords[tok] && !wsGenericContainerWords[tok] && wsTokenMatchesAny(tok, msgTokens) {
				genericMatches++
			}
		}
		genericBonus := min(10, genericMatches*5)

		score := 0
		switch {
		case len(targetPhrase) >= 3 && wsContainsPhrase(normalizedMsg, targetPhrase):
			score = 100
		case len(distinctive) > 0 && len(distinctivePhrase) >= 3 && wsContainsPhrase(normalizedMsg, distinctivePhrase):
			score = 85 + genericBonus
		case len(distinctive) == 0 && len(coreTokens) >= 2 && len(corePhrase) >= 5 && wsContainsPhrase(normalizedMsg, corePhrase):
			score = 85
		case len(distinctive) > 0 && wsAllTokensMatch(distinctive, msgTokens):
			score = 75 + genericBonus
		case len(distinctive) == 0 && len(coreTokens) >= 2 && wsAllTokensMatch(coreTokens, msgTokens):
			score = 75
		case len(refDistinctive) > 0 && wsAllTokensMatch(refMeaningful, targetTokens) && wsAnyTokenMatches(refDistinctive, distinctive):
			score = 60 + genericBonus
		case !explicitSwitch && explicitRef == "" && !ignoredGenericRef:
			var distinctiveMsg []string
			for _, tok := range msgTokens {
				if len(tok) >= 4 && !wsDomainGenericWords[tok] && !wsCommonWords[tok] {
					distinctiveMsg = append(distinctiveMsg, tok)
				}
			}
			var longTarget []string
			for _, tok := range distinctive {
				if len(tok) >= 4 {
					longTarget = append(longTarget, tok)
				}
			}
			if wsAnyTokenMatches(distinctiveMsg, longTarget) {
				score = 55
			}
		}

		if score > bestScore {
			bestScore = score
			bestFarm = target.farmName
		}
	}

	return bestScore, bestFarm
}

func wsDetectAllScope(message string) string {
	matched := false
	for _, pat := range wsAllPatterns {
		if pat.MatchString(message) {
			matched = true
			break
		}
	}
	if !matched {
		return ""
	}
	if wsApprovalsScopePattern.MatchString(message) {
		return "approvals"
	}
	if wsTasksScopePattern.MatchString(message) {
		return "tasks"
	}
	return "overview"
}

func wsExtractExplicitRef(message string) string {
	ref, _ := wsExtractExplicitRefInfo(message)
	return ref
}

func wsExtractExplicitRefInfo(message string) (string, bool) {
	sawCandidate := false
	for _, entry := range []struct {
		pattern    *regexp.Regexp
		possessive bool
	}{
		{wsPossessiveRefPattern, true},
		{wsDirectRefPattern, false},
	} {
		allIndices := entry.pattern.FindAllStringSubmatchIndex(message, -1)
		for _, idx := range allIndices {
			if len(idx) < 6 || idx[2] < 0 || idx[3] < 0 || idx[4] < 0 || idx[5] < 0 {
				continue
			}
			suffix := strings.TrimSpace(message[idx[4]:idx[5]])
			if suffix == "" {
				continue
			}
			sawCandidate = true
			suffixWords := strings.Fields(suffix)
			suffixTitleCased := len(suffixWords) > 0 && wsIsTitleCased(suffixWords[0])
			prefix := wsCleanPrefix(message[idx[2]:idx[3]], wsStartsClause(message, idx[2]), entry.possessive, suffixTitleCased)
			if prefix == "" {
				continue
			}
			if entry.possessive {
				return prefix + "'s " + suffix, false
			}
			return prefix + " " + suffix, false
		}
	}
	return "", sawCandidate
}

func wsCleanPrefix(raw string, isMatchClauseStart, possessive, suffixTitleCased bool) string {
	words := strings.Fields(strings.TrimSpace(raw))
	lastBoundary := -1
	for i := range words {
		if wsIsClauseBoundaryWord(words, i, isMatchClauseStart, possessive, suffixTitleCased) {
			lastBoundary = i
		}
	}
	start := lastBoundary + 1
	for start < len(words) && wsIsLeadingWord(words, start, isMatchClauseStart, possessive, suffixTitleCased) {
		start++
	}
	words = words[start:]
	for len(words) > 0 {
		last := strings.ToLower(words[len(words)-1])
		if last != "&" && last != "and" {
			break
		}
		words = words[:len(words)-1]
	}
	prefix := strings.TrimSpace(strings.Join(words, " "))
	if prefix == "" || !wsHasExtractionDistinctiveToken(words, possessive, suffixTitleCased) {
		return ""
	}
	return prefix
}

func wsHasExtractionDistinctiveToken(words []string, possessive, suffixTitleCased bool) bool {
	for i, w := range words {
		titleCased := wsIsTitleCased(w)
		isPossessiveOwner := possessive && i == len(words)-1
		for _, tok := range wsDistinctiveTokens(wsTokenize(wsNormalize(w))) {
			if wsHardBoundaryWords[tok] {
				continue
			}
			if wsVerbBoundaryWords[tok] {
				if isPossessiveOwner || ((suffixTitleCased || possessive) && titleCased && wsNameOverlappingVerbWords[tok]) {
					return true
				}
				continue
			}
			if !wsExtractionStopWords[tok] {
				return true
			}
			if (suffixTitleCased || possessive) && titleCased {
				return true
			}
		}
	}
	return false
}

func wsIsTitleCased(word string) bool {
	if word == "" {
		return false
	}
	first, size := utf8.DecodeRuneInString(word)
	if first == utf8.RuneError || !unicode.IsUpper(first) {
		return false
	}
	for _, r := range word[size:] {
		if unicode.IsLower(r) {
			return true
		}
	}
	return false
}

func wsStartsClause(message string, pos int) bool {
	for pos > 0 {
		r, size := utf8.DecodeLastRuneInString(message[:pos])
		if unicode.IsSpace(r) {
			pos -= size
			continue
		}
		switch r {
		case '.', '!', '?', '\n', '\r', ':', ';', '(', '[', '{', '"', '\'', '“', '‘', ',', '—', '–', '-':
			return true
		default:
			return false
		}
	}
	return true
}

func wsHasTitleCasedNameContinuation(words []string, i int, suffixTitleCased bool) bool {
	if i+1 >= len(words) {
		return suffixTitleCased
	}
	hasNonBoundary := false
	for j := i + 1; j < len(words); j++ {
		lower := strings.ToLower(words[j])
		if lower == "&" || lower == "and" {
			if j == len(words)-1 {
				return false
			}
			continue
		}
		if !wsIsTitleCased(words[j]) {
			return false
		}
		if !wsHardBoundaryWords[lower] && (!wsVerbBoundaryWords[lower] || wsNameOverlappingVerbWords[lower]) {
			hasNonBoundary = true
		}
	}
	return hasNonBoundary
}

func wsPreserveAsProperName(words []string, i int, lower string, isMatchClauseStart, possessive, suffixTitleCased bool) bool {
	if possessive && i == len(words)-1 {
		return !wsHardBoundaryWords[lower]
	}
	if !wsIsTitleCased(words[i]) {
		return false
	}
	isWordClauseStart := i == 0 && isMatchClauseStart
	if !isWordClauseStart {
		if wsNameBoundaryWords[lower] {
			return true
		}
		if (suffixTitleCased || possessive) && !wsPrepositions[lower] && (!wsVerbBoundaryWords[lower] || wsNameOverlappingVerbWords[lower]) {
			return wsHasTitleCasedNameContinuation(words, i, suffixTitleCased)
		}
		return false
	}
	if wsNameBoundaryWords[lower] {
		return wsHasTitleCasedNameContinuation(words, i, suffixTitleCased)
	}
	if (suffixTitleCased || possessive) && !wsLeadingWords[lower] && !wsVerbBoundaryWords[lower] && !wsPrepositions[lower] && i+1 < len(words) {
		return wsHasTitleCasedNameContinuation(words, i, suffixTitleCased)
	}
	return false
}

func wsIsClauseBoundaryWord(words []string, i int, isMatchClauseStart, possessive, suffixTitleCased bool) bool {
	lower := strings.ToLower(words[i])
	if !wsHardBoundaryWords[lower] && !wsNameBoundaryWords[lower] && !wsVerbBoundaryWords[lower] {
		return false
	}
	return !wsPreserveAsProperName(words, i, lower, isMatchClauseStart, possessive, suffixTitleCased)
}

func wsIsLeadingWord(words []string, i int, isMatchClauseStart, possessive, suffixTitleCased bool) bool {
	lower := strings.ToLower(words[i])
	if !wsLeadingWords[lower] {
		return false
	}
	return !wsPreserveAsProperName(words, i, lower, isMatchClauseStart, possessive, suffixTitleCased)
}

func wsNormalize(value string) string {
	s := strings.NewReplacer("’", "'", "`", "'").Replace(value)
	s = wsPossessiveNormPattern.ReplaceAllString(s, "$1")
	s = strings.ToLower(s)
	s = wsNonAlnumNormPattern.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}

func wsTokenize(normalized string) []string {
	if normalized == "" {
		return nil
	}
	var out []string
	for _, part := range strings.Split(normalized, " ") {
		if len(part) >= 2 {
			out = append(out, part)
		}
	}
	return out
}

func wsDistinctiveTokens(tokens []string) []string {
	var out []string
	for _, tok := range tokens {
		if !wsDomainGenericWords[tok] && !wsCommonWords[tok] {
			out = append(out, tok)
		}
	}
	return out
}

func wsContainsPhrase(haystack, phrase string) bool {
	return strings.Contains(" "+haystack+" ", " "+phrase+" ")
}

func wsAllTokensMatch(required, pool []string) bool {
	for _, tok := range required {
		if !wsTokenMatchesAny(tok, pool) {
			return false
		}
	}
	return true
}

func wsAnyTokenMatches(left, right []string) bool {
	for _, tok := range left {
		if wsTokenMatchesAny(tok, right) {
			return true
		}
	}
	return false
}

func wsTokenMatchesAny(query string, pool []string) bool {
	return slices.ContainsFunc(pool, func(target string) bool {
		return wsTokensMatch(query, target)
	})
}

func wsTokensMatch(query, target string) bool {
	if query == target {
		return true
	}
	if len(query) >= 3 && len(target) >= 5 && !wsCommonWords[query] && strings.HasPrefix(target, query) {
		return true
	}
	return len(query) >= 4 &&
		len(target) >= 4 &&
		query[0] == target[0] &&
		!wsCommonWords[query] &&
		!wsCommonWords[target] &&
		levenshtein(query, target) == 1
}

func levenshtein(a, b string) int {
	la, lb := len(a), len(b)
	if la == 0 {
		return lb
	}
	if lb == 0 {
		return la
	}
	prev := make([]int, lb+1)
	curr := make([]int, lb+1)
	for j := 0; j <= lb; j++ {
		prev[j] = j
	}
	for i := 1; i <= la; i++ {
		curr[0] = i
		for j := 1; j <= lb; j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			curr[j] = min(prev[j]+1, curr[j-1]+1, prev[j-1]+cost)
		}
		prev, curr = curr, prev
	}
	return prev[lb]
}

func pluralS(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}
