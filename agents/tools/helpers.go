package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	medialibrary "github.com/spatie/laravel-medialibrary-go"
	"go.laravel.com/ai"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/storage"

	"app/actions/farmops"
	"app/actions/finance"
	"app/actions/investors"
	"app/actions/notifications"
	"app/actions/teams"
	"app/enums"
	"app/models"
	"app/policies"
	"app/support"
)

const (
	attachmentDisk         = "farmwell_private"
	maxEvidenceFiles       = 5
	recentEvidenceMsgLimit = 10
)

var (
	allowedAttachmentTypes = []string{"stored-image", "stored-document", "storage"}
	allowedEvidenceExts    = []string{"jpg", "jpeg", "png", "webp", "pdf"}
	evidenceToolNames      = []string{"RecordFarmActivityTool", "RecordExpenseTool", "RecordDailyLogTool"}
	toolsWithNumberedNote  = []string{
		"CorrectExpenseTool",
		"DecideApprovalRequestTool",
		"RecordDailyLogTool",
		"RecordFundingReleaseTool",
		"ReplyToClarificationTool",
		"UpdateAgreementFundingTool",
		"UpdateFundingRequestTool",
	}
	numberedHashPattern = regexp.MustCompile(` #\d+\b`)
	safeStemPattern     = regexp.MustCompile(`[^A-Za-z0-9._-]+`)
	recordIDFieldRegex  = regexp.MustCompile(`^([a-z_]+)_ids?$`)
	digitsOnlyRegex     = regexp.MustCompile(`^\d+$`)
)

// ConversationOwnerForMembership returns the membership-scoped ai.Owner key matching
// handlers/assistant, jobs/whatsapp.go, and PHP's Membership morph owner.
func ConversationOwnerForMembership(membershipID int64) ai.Owner {
	return ai.Owner{UserID: fmt.Sprintf("membership:%d", membershipID)}
}

// AuthorizedWorkspaceApproval is a single pending approval entry in a cross-workspace summary.
type AuthorizedWorkspaceApproval struct {
	ID              int64   `json:"id"`
	SubjectName     *string `json:"subject_name"`
	AgreementTitle  *string `json:"agreement_title"`
	Status          string  `json:"status"`
	RequestedAmount string  `json:"requested_amount"`
	Currency        string  `json:"currency"`
	RequestedAt     string  `json:"requested_at"`
}

// AuthorizedWorkspaceTask is a single open task entry in a cross-workspace summary.
type AuthorizedWorkspaceTask struct {
	Title  string  `json:"title"`
	Status string  `json:"status"`
	DueOn  *string `json:"due_on"`
}

// AuthorizedWorkspaceItem summarizes one assistant-enabled workspace the user belongs to.
type AuthorizedWorkspaceItem struct {
	ID                            int64                         `json:"id"`
	Name                          string                        `json:"name"`
	Slug                          string                        `json:"slug"`
	Role                          *string                       `json:"role"`
	Farms                         []string                      `json:"farms"`
	PendingApprovalsCount         *int                          `json:"pending_approvals_count"`
	PendingApprovals              []AuthorizedWorkspaceApproval `json:"pending_approvals"`
	OpenTasksCount                *int                          `json:"open_tasks_count"`
	OpenTasks                     []AuthorizedWorkspaceTask     `json:"open_tasks"`
	ActiveCyclesCount             *int                          `json:"active_cycles_count"`
	PausedAssistantApprovalsCount int                           `json:"paused_assistant_approvals_count"`
}

// AuthorizedWorkspacesSummary mirrors the output of App\Ai\QueryAuthorizedWorkspaces.
type AuthorizedWorkspacesSummary struct {
	Scope                 string                    `json:"scope"`
	WorkspaceCount        int                       `json:"workspace_count"`
	TotalPendingApprovals int                       `json:"total_pending_approvals"`
	TotalOpenTasks        int                       `json:"total_open_tasks"`
	TotalPausedActions    int                       `json:"total_paused_actions"`
	Workspaces            []AuthorizedWorkspaceItem `json:"workspaces"`
}

// AuthorizedFarmsForTeam returns the team farms the user is allowed to see.
// Mirrors ResolveAssistantWorkspace::authorizedFarmsForTeam.
func AuthorizedFarmsForTeam(ctx context.Context, user models.User, team models.Team) ([]models.Farm, error) {
	canOps, err := userAllowsAnyAbility(ctx, &user, &team, []string{"viewFieldWork", "viewFinance", "viewInvestorAgreements"})
	if err != nil {
		return nil, err
	}
	if canOps {
		return model.Query[models.Farm]().
			WhereEq("team_id", team.ID).
			OrderBy("name").
			Get(ctx)
	}

	canPortal, err := userAllowsAbility(ctx, &user, &team, "viewInvestorPortal")
	if err != nil || !canPortal {
		return []models.Farm{}, err
	}

	role, err := teamRole(ctx, &user, team.ID)
	if err != nil {
		return nil, err
	}

	agQuery := model.Query[models.InvestorAgreement]().WhereEq("team_id", team.ID)
	if role == enums.TeamRoleInvestor {
		agQuery = agQuery.WhereEq("investor_id", user.ID)
	}
	agreements, err := agQuery.Get(ctx)
	if err != nil {
		return nil, err
	}
	if len(agreements) == 0 {
		return []models.Farm{}, nil
	}

	seen := make(map[int64]bool, len(agreements))
	farmIDs := make([]int64, 0, len(agreements))
	for _, ag := range agreements {
		if !seen[ag.FarmID] {
			seen[ag.FarmID] = true
			farmIDs = append(farmIDs, ag.FarmID)
		}
	}

	return model.Query[models.Farm]().
		WhereEq("team_id", team.ID).
		WhereIn("id", farmIDs).
		OrderBy("name").
		Get(ctx)
}

// QueryAuthorizedWorkspaces summarizes all assistant-enabled workspaces the user belongs to.
// Mirrors App\Ai\QueryAuthorizedWorkspaces.
func QueryAuthorizedWorkspaces(
	ctx context.Context,
	user models.User,
	scope string,
	whatsappSession *models.WhatsappAssistantSession,
) (AuthorizedWorkspacesSummary, error) {
	if strings.TrimSpace(scope) == "" {
		scope = "overview"
	}

	memberships, err := model.Query[models.Membership]().
		With("team").
		WhereEq("user_id", user.ID).
		Get(ctx)
	if err != nil {
		return AuthorizedWorkspacesSummary{}, err
	}

	userTeams := make([]models.Team, 0, len(memberships))
	membershipByTeam := make(map[int64]int64, len(memberships))
	for _, m := range memberships {
		if m.Team == nil || m.Team.DeletedAt != nil {
			continue
		}
		plan, pErr := teams.ResolveWorkspacePlan(ctx, m.Team)
		if pErr != nil {
			return AuthorizedWorkspacesSummary{}, pErr
		}
		if !plan.AllowsAssistant() {
			continue
		}
		userTeams = append(userTeams, *m.Team)
		membershipByTeam[m.Team.ID] = m.ID
	}

	sort.Slice(userTeams, func(i, j int) bool {
		return strings.ToLower(userTeams[i].Name) < strings.ToLower(userTeams[j].Name)
	})

	workspaces := make([]AuthorizedWorkspaceItem, 0, len(userTeams))
	totalPendingApprovals := 0
	totalOpenTasks := 0
	totalPausedActions := 0

	for _, team := range userTeams {
		role, err := teamRole(ctx, &user, team.ID)
		if err != nil {
			return AuthorizedWorkspacesSummary{}, err
		}
		var rolePtr *string
		if role != "" {
			r := role.String()
			rolePtr = &r
		}

		farms, err := AuthorizedFarmsForTeam(ctx, user, team)
		if err != nil {
			return AuthorizedWorkspacesSummary{}, err
		}
		farmNames := make([]string, 0, len(farms))
		for _, f := range farms {
			farmNames = append(farmNames, f.Name)
		}

		var pendingCount *int
		pendingList := make([]AuthorizedWorkspaceApproval, 0)
		canViewApprovals, err := userAllowsAbility(ctx, &user, &team, "viewApprovalRequests")
		if err != nil {
			return AuthorizedWorkspacesSummary{}, err
		}
		canViewPortal, err := userAllowsAbility(ctx, &user, &team, "viewInvestorPortal")
		if err != nil {
			return AuthorizedWorkspacesSummary{}, err
		}

		if canViewApprovals || canViewPortal {
			investorOnly := !canViewApprovals || role == enums.TeamRoleInvestor
			statuses := []string{
				enums.ApprovalRequestStatusPending.String(),
				enums.ApprovalRequestStatusClarificationRequested.String(),
			}

			var investorAgreementIDs []int64
			if investorOnly {
				ags, err := model.Query[models.InvestorAgreement]().
					WhereEq("team_id", team.ID).
					WhereEq("investor_id", user.ID).
					Get(ctx)
				if err != nil {
					return AuthorizedWorkspacesSummary{}, err
				}
				for _, ag := range ags {
					investorAgreementIDs = append(investorAgreementIDs, ag.ID)
				}
			}

			if investorOnly && len(investorAgreementIDs) == 0 {
				zero := 0
				pendingCount = &zero
			} else {
				countQ := model.Query[models.ApprovalRequest]().
					WhereEq("team_id", team.ID).
					WhereIn("status", statuses)
				listQ := model.Query[models.ApprovalRequest]().
					With("investor_agreement").
					WhereEq("team_id", team.ID).
					WhereIn("status", statuses)
				if investorOnly {
					countQ = countQ.WhereIn("investor_agreement_id", investorAgreementIDs)
					listQ = listQ.WhereIn("investor_agreement_id", investorAgreementIDs)
				}

				c, err := countQ.Count(ctx)
				if err != nil {
					return AuthorizedWorkspacesSummary{}, err
				}
				ci := int(c)
				pendingCount = &ci
				totalPendingApprovals += ci

				items, err := listQ.OrderByDesc("id").Limit(5).Get(ctx)
				if err != nil {
					return AuthorizedWorkspacesSummary{}, err
				}
				for _, item := range items {
					var agTitle *string
					if item.InvestorAgreement != nil {
						t := item.InvestorAgreement.Title
						agTitle = &t
					}
					pendingList = append(pendingList, AuthorizedWorkspaceApproval{
						ID:              item.ID,
						SubjectName:     resolveApprovalSubjectName(ctx, item),
						AgreementTitle:  agTitle,
						Status:          item.Status,
						RequestedAmount: support.ToDecimal(item.RequestedAmountMinor),
						Currency:        item.Currency,
						RequestedAt:     item.RequestedAt.Format("2006-01-02"),
					})
				}
			}
		}

		var openTasksCount *int
		openTasks := make([]AuthorizedWorkspaceTask, 0)
		canFieldWork, err := userAllowsAbility(ctx, &user, &team, "viewFieldWork")
		if err != nil {
			return AuthorizedWorkspacesSummary{}, err
		}
		if canFieldWork {
			openStatuses := []string{
				enums.FarmTaskStatusPlanned.String(),
				enums.FarmTaskStatusInProgress.String(),
				enums.FarmTaskStatusDelayed.String(),
				enums.FarmTaskStatusBlocked.String(),
			}
			c, err := model.Query[models.FarmTask]().
				WhereEq("team_id", team.ID).
				WhereIn("status", openStatuses).
				Count(ctx)
			if err != nil {
				return AuthorizedWorkspacesSummary{}, err
			}
			ci := int(c)
			openTasksCount = &ci
			totalOpenTasks += ci

			tasks, err := model.Query[models.FarmTask]().
				WhereEq("team_id", team.ID).
				WhereIn("status", openStatuses).
				OrderBy("due_on").
				Limit(3).
				Get(ctx)
			if err != nil {
				return AuthorizedWorkspacesSummary{}, err
			}
			for _, task := range tasks {
				var due *string
				if !task.DueOn.IsZero() {
					d := task.DueOn.String()
					due = &d
				}
				openTasks = append(openTasks, AuthorizedWorkspaceTask{
					Title:  task.Title,
					Status: task.Status,
					DueOn:  due,
				})
			}
		}

		var activeCyclesCount *int
		canFinance, err := userAllowsAbility(ctx, &user, &team, "viewFinance")
		if err != nil {
			return AuthorizedWorkspacesSummary{}, err
		}
		if canFieldWork || canFinance {
			cycleStatuses := []string{
				enums.ProductionCycleStatusActive.String(),
				enums.ProductionCycleStatusPlanned.String(),
				enums.ProductionCycleStatusDelayed.String(),
			}
			c, err := model.Query[models.ProductionCycle]().
				WhereEq("team_id", team.ID).
				WhereIn("status", cycleStatuses).
				Count(ctx)
			if err != nil {
				return AuthorizedWorkspacesSummary{}, err
			}
			ci := int(c)
			activeCyclesCount = &ci
		}

		pausedCount := 0
		if whatsappSession != nil {
			convID := whatsappSession.ConversationIDForTeam(team.ID)
			if convID != "" {
				if membershipID := membershipByTeam[team.ID]; membershipID > 0 {
					owner := ConversationOwnerForMembership(membershipID)
					if conv, fErr := ai.Conversations().Find(ctx, ai.ConversationID(convID), owner); fErr == nil && conv.PendingState != nil && *conv.PendingState != "" {
						pausedCount = 1
						totalPausedActions += pausedCount
					}
				}
			}
		}

		workspaces = append(workspaces, AuthorizedWorkspaceItem{
			ID:                            team.ID,
			Name:                          team.Name,
			Slug:                          team.Slug,
			Role:                          rolePtr,
			Farms:                         farmNames,
			PendingApprovalsCount:         pendingCount,
			PendingApprovals:              pendingList,
			OpenTasksCount:                openTasksCount,
			OpenTasks:                     openTasks,
			ActiveCyclesCount:             activeCyclesCount,
			PausedAssistantApprovalsCount: pausedCount,
		})
	}

	return AuthorizedWorkspacesSummary{
		Scope:                 scope,
		WorkspaceCount:        len(workspaces),
		TotalPendingApprovals: totalPendingApprovals,
		TotalOpenTasks:        totalOpenTasks,
		TotalPausedActions:    totalPausedActions,
		Workspaces:            workspaces,
	}, nil
}

// FormatWorkspacesForWhatsapp formats AuthorizedWorkspacesSummary for WhatsApp replies.
func FormatWorkspacesForWhatsapp(summary AuthorizedWorkspacesSummary) string {
	plural := func(n int) string {
		if n == 1 {
			return ""
		}
		return "s"
	}

	var headerLine string
	switch summary.Scope {
	case "approvals":
		headerLine = fmt.Sprintf("> *%d workspaces* · *%d* pending approval%s",
			summary.WorkspaceCount, summary.TotalPendingApprovals, plural(summary.TotalPendingApprovals))
		if summary.TotalPausedActions > 0 {
			headerLine += fmt.Sprintf(" · *%d* chat confirmation%s",
				summary.TotalPausedActions, plural(summary.TotalPausedActions))
		}
	case "tasks":
		headerLine = fmt.Sprintf("> *%d workspaces* · *%d* open task%s",
			summary.WorkspaceCount, summary.TotalOpenTasks, plural(summary.TotalOpenTasks))
	default:
		headerLine = fmt.Sprintf("> *%d workspaces* · *%d* approval%s · *%d* open task%s",
			summary.WorkspaceCount, summary.TotalPendingApprovals, plural(summary.TotalPendingApprovals),
			summary.TotalOpenTasks, plural(summary.TotalOpenTasks))
	}

	sections := []string{headerLine}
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
					due = fmt.Sprintf(" (due %s)", *task.DueOn)
				}
				lines = append(lines, fmt.Sprintf("• %s%s", task.Title, due))
			}
		}
		if ws.PausedAssistantApprovalsCount > 0 {
			lines = append(lines, fmt.Sprintf("⏳ *%d* pending chat confirmation%s",
				ws.PausedAssistantApprovalsCount, plural(ws.PausedAssistantApprovalsCount)))
		}
		sections = append(sections, strings.Join(lines, "\n"))
	}

	sections = append(sections, "Name any farm or workspace to dive deeper.")
	return strings.Join(sections, "\n\n")
}

// FormatWorkspacesForWeb formats AuthorizedWorkspacesSummary as web assistant markdown.
func FormatWorkspacesForWeb(summary AuthorizedWorkspacesSummary) string {
	var heading string
	switch summary.Scope {
	case "approvals":
		heading = fmt.Sprintf("### Pending approvals across %d authorized workspaces (%d total)",
			summary.WorkspaceCount, summary.TotalPendingApprovals)
	case "tasks":
		heading = fmt.Sprintf("### Open tasks across %d authorized workspaces (%d total)",
			summary.WorkspaceCount, summary.TotalOpenTasks)
	default:
		heading = fmt.Sprintf("### Overview across %d authorized workspaces", summary.WorkspaceCount)
	}

	lines := []string{heading}
	for _, ws := range summary.Workspaces {
		roleSuffix := ""
		if ws.Role != nil && *ws.Role != "" {
			r := strings.ReplaceAll(*ws.Role, "_", " ")
			roleSuffix = " · " + strings.ToUpper(r[:1]) + r[1:]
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
					due = fmt.Sprintf(" (due %s)", *task.DueOn)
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

func resolveApprovalSubjectName(ctx context.Context, req models.ApprovalRequest) *string {
	if req.SubjectType == nil || req.SubjectID == nil || *req.SubjectID <= 0 {
		return nil
	}

	switch *req.SubjectType {
	case model.MorphName[models.FundingPhase]():
		phase, ok, err := teamModelByID[models.FundingPhase](ctx, req.TeamID, *req.SubjectID)
		if err != nil || !ok || !isValidMorphSubject(req.TeamID, req.InvestorAgreementID, phase.TeamID, phase.InvestorAgreementID) {
			return nil
		}
		name := phase.Name
		return &name
	case model.MorphName[models.Expense]():
		exp, ok, err := teamModelByID[models.Expense](ctx, req.TeamID, *req.SubjectID)
		if err != nil || !ok || !isValidMorphSubject(req.TeamID, req.InvestorAgreementID, exp.TeamID, exp.InvestorAgreementID) {
			return nil
		}
		desc := exp.Description
		return &desc
	default:
		return nil
	}
}

// ApprovalFieldOption is an id/name label pair sent to the frontend for pending tool approval forms.
type ApprovalFieldOption struct {
	ID   any    `json:"id"`
	Name string `json:"name"`
}

// PresentedPendingApproval formats an ai.PendingApproval with frontend metadata mirroring PresentPendingApprovals.
type PresentedPendingApproval struct {
	ID             string                           `json:"id"`
	Tool           string                           `json:"tool"`
	Arguments      map[string]any                   `json:"arguments"`
	Reason         *string                          `json:"reason"`
	FieldOptions   map[string][]ApprovalFieldOption `json:"fieldOptions"`
	AmountCurrency *string                          `json:"amountCurrency"`
}

// PresentPendingApprovals enriches paused tool calls with field options, record labels, and currency hints.
// Mirrors App\Ai\PresentPendingApprovals.
func PresentPendingApprovals(ctx context.Context, team models.Team, user models.User, approvals []ai.PendingApproval) ([]PresentedPendingApproval, error) {
	recordNames, err := ResolveApprovalRecordNames(ctx, team, user, approvals)
	if err != nil {
		return nil, err
	}

	var cachedFarms []ApprovalFieldOption
	farmsLoaded := false
	var cachedCategories []ApprovalFieldOption
	categoriesLoaded := false
	var cachedCurrency *string

	canViewFieldOrFinance, err := userAllowsAnyAbility(ctx, &user, &team, []string{"viewFieldWork", "viewFinance"})
	if err != nil {
		return nil, err
	}
	canViewFinance, err := userAllowsAbility(ctx, &user, &team, "viewFinance")
	if err != nil {
		return nil, err
	}

	out := make([]PresentedPendingApproval, 0, len(approvals))
	for _, approval := range approvals {
		args := decodeApprovalArgs(approval)
		options := make(map[string][]ApprovalFieldOption)
		for k, v := range recordNames[approval.CallID] {
			options[k] = v
		}

		if _, hasFarm := args["farm_id"]; hasFarm {
			if !farmsLoaded {
				farmsLoaded = true
				cachedFarms = []ApprovalFieldOption{}
				if canViewFieldOrFinance {
					farms, fErr := model.Query[models.Farm]().WhereEq("team_id", team.ID).OrderBy("name").Get(ctx)
					if fErr != nil {
						return nil, fErr
					}
					for _, f := range farms {
						cachedFarms = append(cachedFarms, ApprovalFieldOption{ID: f.ID, Name: f.Name})
					}
				}
			}
			options["farm_id"] = cachedFarms
		}

		if _, hasCat := args["expense_category_id"]; hasCat {
			if !categoriesLoaded {
				categoriesLoaded = true
				cachedCategories = []ApprovalFieldOption{}
				if canViewFinance {
					cats, cErr := model.Query[models.ExpenseCategory]().WhereEq("team_id", team.ID).OrderBy("name").Get(ctx)
					if cErr != nil {
						return nil, cErr
					}
					for _, c := range cats {
						cachedCategories = append(cachedCategories, ApprovalFieldOption{ID: c.ID, Name: c.Name})
					}
				}
			}
			options["expense_category_id"] = cachedCategories
		}

		var reason *string
		if strings.TrimSpace(approval.Message) != "" {
			r := approval.Message
			if slices.Contains(toolsWithNumberedNote, approval.ToolName) {
				r = numberedHashPattern.ReplaceAllString(r, "")
			}
			reason = &r
		}

		var amountCurrency *string
		if approval.ToolName == "RecordExpenseTool" && canViewFinance {
			if cachedCurrency == nil {
				cur, cErr := finance.ResolveTeamFinanceCurrency(ctx, team)
				if cErr != nil {
					return nil, cErr
				}
				cachedCurrency = &cur
			}
			amountCurrency = cachedCurrency
		}

		out = append(out, PresentedPendingApproval{
			ID:             approval.CallID,
			Tool:           approval.ToolName,
			Arguments:      args,
			Reason:         reason,
			FieldOptions:   options,
			AmountCurrency: amountCurrency,
		})
	}

	return out, nil
}

var approvalRecordAliases = map[string]string{
	"source_unit":               "production_unit",
	"target_unit":               "production_unit",
	"target_cycle":              "production_cycle",
	"primary_commodity":         "commodity",
	"secondary_commodity":       "commodity",
	"required_expense_category": "expense_category",
	"assigned_to":               "assignee",
	"agreement":                 "investor_agreement",
}

type approvalRefEntry struct {
	kind string
	id   any
}

// ResolveApprovalRecordNames resolves human-readable labels for IDs referenced in pending tool approvals.
// Mirrors App\Ai\ResolveApprovalRecordNames.
func ResolveApprovalRecordNames(
	ctx context.Context,
	team models.Team,
	user models.User,
	approvals []ai.PendingApproval,
) (map[string]map[string][]ApprovalFieldOption, error) {
	refs := make(map[string]map[string]approvalRefEntry)
	idsByKind := make(map[string][]any)

	for _, approval := range approvals {
		args := decodeApprovalArgs(approval)
		flat := make(map[string]any)
		flattenMap("", args, flat)

		for keyPath, value := range flat {
			if keyPath == "farm_id" || keyPath == "expense_category_id" {
				continue
			}
			kind := approvalRecordType(keyPath)
			if kind == "" {
				continue
			}
			var id any
			if kind == "invitation" {
				if s, ok := value.(string); ok && strings.TrimSpace(s) != "" {
					id = s
				}
			} else if parsed, ok := parsePositiveRecordID(value); ok {
				id = parsed
			}

			if refs[approval.CallID] == nil {
				refs[approval.CallID] = make(map[string]approvalRefEntry)
			}
			refs[approval.CallID][keyPath] = approvalRefEntry{kind: kind, id: id}
			if id != nil {
				idsByKind[kind] = append(idsByKind[kind], id)
			}
		}
	}

	resolved := make(map[string]map[any]string)
	budgetByLine := make(map[int64]int64)
	agreementsByID := make(map[int64]models.InvestorAgreement)

	for kind, rawIDs := range idsByKind {
		labels, bLines, ags, err := loadApprovalRecordLabels(ctx, team, user, kind, rawIDs)
		if err != nil {
			return nil, err
		}
		resolved[kind] = labels
		for k, v := range bLines {
			budgetByLine[k] = v
		}
		for k, v := range ags {
			agreementsByID[k] = v
		}
	}

	out := make(map[string]map[string][]ApprovalFieldOption)
	for _, approval := range approvals {
		args := decodeApprovalArgs(approval)
		argBudgetID, hasBudgetArg := parsePositiveRecordID(args["budget_id"])
		approvalOut := make(map[string][]ApprovalFieldOption)

		for keyPath, ref := range refs[approval.CallID] {
			if ref.id == nil {
				approvalOut[keyPath] = []ApprovalFieldOption{}
				continue
			}

			name := ""
			if ref.kind == "subject" {
				if subjectID, ok := ref.id.(int64); ok {
					name = resolveCommentSubjectLabel(ctx, team, user, approval, args, agreementsByID, subjectID)
				}
			} else if ref.kind == "budget_line" && hasBudgetArg {
				lineID, _ := ref.id.(int64)
				if budgetByLine[lineID] == argBudgetID && resolved["budget"][argBudgetID] != "" {
					name = resolved[ref.kind][ref.id]
				}
			} else {
				name = resolved[ref.kind][ref.id]
			}

			name = strings.TrimSpace(name)
			if name == "" {
				approvalOut[keyPath] = []ApprovalFieldOption{}
			} else {
				approvalOut[keyPath] = []ApprovalFieldOption{{ID: ref.id, Name: name}}
			}
		}
		out[approval.CallID] = approvalOut
	}

	return out, nil
}

func resolveCommentSubjectLabel(
	ctx context.Context,
	team models.Team,
	user models.User,
	approval ai.PendingApproval,
	args map[string]any,
	agreements map[int64]models.InvestorAgreement,
	subjectID int64,
) string {
	if approval.ToolName != "PostInvestorCommentTool" {
		return ""
	}
	agID, ok := parsePositiveRecordID(args["investor_agreement_id"])
	if !ok {
		return ""
	}
	ag, exists := agreements[agID]
	if !exists {
		return ""
	}
	subjectType, ok := args["subject_type"].(string)
	if !ok || strings.TrimSpace(subjectType) == "" {
		return ""
	}

	subject, err := investors.FindCommentSubject(ctx, team, ag, user, &subjectType, &subjectID)
	if err != nil || subject == nil {
		return ""
	}

	switch subject.MorphType {
	case model.MorphName[models.Expense]():
		if rec, found, _ := teamModelByID[models.Expense](ctx, team.ID, subject.ID); found {
			return rec.Description
		}
	case model.MorphName[models.FundingPhase]():
		if rec, found, _ := teamModelByID[models.FundingPhase](ctx, team.ID, subject.ID); found {
			return rec.Name
		}
	case model.MorphName[models.ExternalTransfer]():
		if rec, found, _ := teamModelByID[models.ExternalTransfer](ctx, team.ID, subject.ID); found {
			return formatTransferLabel(rec)
		}
	case model.MorphName[models.HarvestRecord]():
		if rec, found, _ := teamModelByID[models.HarvestRecord](ctx, team.ID, subject.ID); found {
			return formatHarvestLabel(ctx, rec)
		}
	case model.MorphName[models.SaleRecord]():
		if rec, found, _ := teamModelByID[models.SaleRecord](ctx, team.ID, subject.ID); found {
			return rec.BuyerName + " · " + rec.SoldOn.String()
		}
	case model.MorphName[models.DistributionRecord]():
		if rec, found, _ := teamModelByID[models.DistributionRecord](ctx, team.ID, subject.ID); found {
			return "Distribution · " + rec.CalculatedAt.Format("2006-01-02")
		}
	case model.MorphName[models.ProductionPlanChange]():
		if rec, found, _ := teamModelByID[models.ProductionPlanChange](ctx, team.ID, subject.ID); found {
			return enums.ProductionPlanChangeType(rec.ChangeType).Label() + " · " + rec.CreatedAt.Format("2006-01-02")
		}
	case model.MorphName[models.FarmActivity]():
		if rec, found, _ := teamModelByID[models.FarmActivity](ctx, team.ID, subject.ID); found {
			return rec.ActivityType + " · " + rec.ActivityDate.String()
		}
	case model.MorphName[models.FarmTask]():
		if rec, found, _ := teamModelByID[models.FarmTask](ctx, team.ID, subject.ID); found {
			return rec.Title
		}
	case model.MorphName[models.ApprovalRequest]():
		if subject.ApprovalRequest != nil {
			return formatApprovalRequestLabel(ctx, *subject.ApprovalRequest)
		}
	}
	return ""
}

func loadApprovalRecordLabels(
	ctx context.Context,
	team models.Team,
	user models.User,
	kind string,
	rawIDs []any,
) (map[any]string, map[int64]int64, map[int64]models.InvestorAgreement, error) {
	labels := make(map[any]string)
	budgetByLine := make(map[int64]int64)
	agreements := make(map[int64]models.InvestorAgreement)

	intIDs := uniqueInt64IDs(rawIDs)
	strIDs := uniqueStringIDs(rawIDs)

	switch kind {
	case "assignee", "member", "investor":
		abilities := map[string][]string{
			"assignee": {"viewFieldWork"},
			"member":   {"updateMember", "removeMember"},
			"investor": {"manageInvestorAgreements"},
		}[kind]
		allowed, err := userAllowsAnyAbility(ctx, &user, &team, abilities)
		if err != nil || !allowed || len(intIDs) == 0 {
			return labels, budgetByLine, agreements, err
		}
		q := model.Query[models.Membership]().With("user").WhereEq("team_id", team.ID).WhereIn("user_id", intIDs)
		if kind == "investor" {
			q = q.WhereEq("role", enums.TeamRoleInvestor.String())
		}
		rows, err := q.Get(ctx)
		if err != nil {
			return labels, budgetByLine, agreements, err
		}
		for _, m := range rows {
			if m.User != nil {
				labels[m.User.ID] = m.User.Name
			}
		}
		return labels, budgetByLine, agreements, nil

	case "invitation":
		allowed, err := userAllowsAbility(ctx, &user, &team, "cancelInvitation")
		if err != nil || !allowed || len(strIDs) == 0 {
			return labels, budgetByLine, agreements, err
		}
		rows, err := model.Query[models.TeamInvitation]().WhereEq("team_id", team.ID).WhereIn("code", strIDs).Get(ctx)
		if err != nil {
			return labels, budgetByLine, agreements, err
		}
		for _, inv := range rows {
			label := ""
			if inv.Email != nil && *inv.Email != "" {
				label = *inv.Email
			} else if inv.Phone != nil && *inv.Phone != "" {
				label = *inv.Phone
			}
			labels[inv.Code] = label
		}
		return labels, budgetByLine, agreements, nil

	case "notification":
		if len(intIDs) == 0 {
			return labels, budgetByLine, agreements, nil
		}
		inboxQ, err := notifications.Inbox(ctx, team, user)
		if err != nil {
			return labels, budgetByLine, agreements, err
		}
		rows, err := inboxQ.WhereIn("id", intIDs).Get(ctx)
		if err != nil {
			return labels, budgetByLine, agreements, err
		}
		for _, n := range rows {
			labels[n.ID] = notifications.Title(n.Kind) + " · " + n.CreatedAt.Format("2006-01-02")
		}
		return labels, budgetByLine, agreements, nil
	}

	if len(intIDs) == 0 {
		return labels, budgetByLine, agreements, nil
	}

	abilityMap := map[string]string{
		"farm":               "viewFieldWork",
		"production_unit":    "viewFieldWork",
		"production_cycle":   "viewFieldWork",
		"commodity":          "viewFieldWork",
		"inventory_item":     "viewFieldWork",
		"farm_task":          "viewFieldWork",
		"farm_activity":      "viewFieldWork",
		"production_log":     "viewFieldWork",
		"health_event":       "viewFieldWork",
		"whatsapp_intake":    "manageFarmOperations",
		"budget":             "viewFinance",
		"budget_line":        "viewFinance",
		"expense_category":   "viewFinance",
		"expense":            "viewFinance",
		"funding_phase":      "viewFinance",
		"external_transfer":  "viewFinance",
		"harvest_record":     "viewFarmOperations",
		"investor_agreement": "viewInvestorAgreements",
		"approval_request":   "viewApprovalRequests",
		"ai_summary":         "manageFarmOperations",
	}

	ability, ok := abilityMap[kind]
	if !ok {
		return labels, budgetByLine, agreements, nil
	}

	canView, err := userAllowsAbility(ctx, &user, &team, ability)
	if err != nil {
		return labels, budgetByLine, agreements, err
	}
	canViewPortal := false
	if kind == "investor_agreement" || kind == "approval_request" {
		canViewPortal, err = userAllowsAbility(ctx, &user, &team, "viewInvestorPortal")
		if err != nil {
			return labels, budgetByLine, agreements, err
		}
	}
	canManageInvestors := false
	if kind == "ai_summary" {
		canManageInvestors, err = userAllowsAbility(ctx, &user, &team, "manageInvestorAgreements")
		if err != nil {
			return labels, budgetByLine, agreements, err
		}
	}
	if !canView && !canViewPortal && !canManageInvestors {
		return labels, budgetByLine, agreements, nil
	}

	switch kind {
	case "farm":
		rows, err := model.Query[models.Farm]().WhereEq("team_id", team.ID).WhereIn("id", intIDs).Get(ctx)
		if err != nil {
			return labels, budgetByLine, agreements, err
		}
		for _, r := range rows {
			labels[r.ID] = r.Name
		}
	case "production_unit":
		rows, err := model.Query[models.ProductionUnit]().WhereEq("team_id", team.ID).WhereIn("id", intIDs).Get(ctx)
		if err != nil {
			return labels, budgetByLine, agreements, err
		}
		for _, r := range rows {
			labels[r.ID] = r.Name
		}
	case "production_cycle":
		rows, err := model.Query[models.ProductionCycle]().WhereEq("team_id", team.ID).WhereIn("id", intIDs).Get(ctx)
		if err != nil {
			return labels, budgetByLine, agreements, err
		}
		for _, r := range rows {
			labels[r.ID] = r.Name
		}
	case "commodity":
		rows, err := model.Query[models.Commodity]().WhereEq("team_id", team.ID).WhereIn("id", intIDs).Get(ctx)
		if err != nil {
			return labels, budgetByLine, agreements, err
		}
		for _, r := range rows {
			labels[r.ID] = r.Name
		}
	case "inventory_item":
		rows, err := model.Query[models.InventoryItem]().WhereEq("team_id", team.ID).WhereIn("id", intIDs).Get(ctx)
		if err != nil {
			return labels, budgetByLine, agreements, err
		}
		for _, r := range rows {
			labels[r.ID] = r.Name
		}
	case "farm_task":
		rows, err := model.Query[models.FarmTask]().WhereEq("team_id", team.ID).WhereIn("id", intIDs).Get(ctx)
		if err != nil {
			return labels, budgetByLine, agreements, err
		}
		for _, r := range rows {
			labels[r.ID] = r.Title
		}
	case "farm_activity":
		rows, err := model.Query[models.FarmActivity]().WhereEq("team_id", team.ID).WhereIn("id", intIDs).Get(ctx)
		if err != nil {
			return labels, budgetByLine, agreements, err
		}
		for _, r := range rows {
			labels[r.ID] = r.ActivityType + " · " + r.ActivityDate.String()
		}
	case "production_log":
		rows, err := model.Query[models.ProductionLog]().WhereEq("team_id", team.ID).WhereIn("id", intIDs).Get(ctx)
		if err != nil {
			return labels, budgetByLine, agreements, err
		}
		for _, r := range rows {
			labels[r.ID] = enums.ProductionLogDomain(r.Domain).Label() + " · " + r.LogDate.String()
		}
	case "health_event":
		rows, err := model.Query[models.HealthEvent]().WhereEq("team_id", team.ID).WhereIn("id", intIDs).Get(ctx)
		if err != nil {
			return labels, budgetByLine, agreements, err
		}
		for _, r := range rows {
			labels[r.ID] = r.Title
		}
	case "whatsapp_intake":
		rows, err := model.Query[models.WhatsappIntake]().WhereEq("team_id", team.ID).WhereIn("id", intIDs).Get(ctx)
		if err != nil {
			return labels, budgetByLine, agreements, err
		}
		for _, r := range rows {
			prefix := "WhatsApp intake"
			if r.NormalizedActivityType != nil && *r.NormalizedActivityType != "" {
				prefix = *r.NormalizedActivityType
			}
			dt := r.CreatedAt.Format("2006-01-02")
			if r.SourceDate != nil && !r.SourceDate.IsZero() {
				dt = r.SourceDate.String()
			}
			labels[r.ID] = prefix + " · " + dt
		}
	case "budget":
		rows, err := model.Query[models.Budget]().WhereEq("team_id", team.ID).WhereIn("id", intIDs).Get(ctx)
		if err != nil {
			return labels, budgetByLine, agreements, err
		}
		for _, r := range rows {
			labels[r.ID] = r.Name
		}
	case "budget_line":
		rows, err := model.Query[models.BudgetLine]().WhereEq("team_id", team.ID).WhereIn("id", intIDs).Get(ctx)
		if err != nil {
			return labels, budgetByLine, agreements, err
		}
		for _, r := range rows {
			labels[r.ID] = r.Description
			budgetByLine[r.ID] = r.BudgetID
		}
	case "expense_category":
		rows, err := model.Query[models.ExpenseCategory]().WhereEq("team_id", team.ID).WhereIn("id", intIDs).Get(ctx)
		if err != nil {
			return labels, budgetByLine, agreements, err
		}
		for _, r := range rows {
			labels[r.ID] = r.Name
		}
	case "expense":
		rows, err := model.Query[models.Expense]().WhereEq("team_id", team.ID).WhereIn("id", intIDs).Get(ctx)
		if err != nil {
			return labels, budgetByLine, agreements, err
		}
		for _, r := range rows {
			labels[r.ID] = r.Description
		}
	case "funding_phase":
		rows, err := model.Query[models.FundingPhase]().WhereEq("team_id", team.ID).WhereIn("id", intIDs).Get(ctx)
		if err != nil {
			return labels, budgetByLine, agreements, err
		}
		for _, r := range rows {
			labels[r.ID] = r.Name
		}
	case "external_transfer":
		rows, err := model.Query[models.ExternalTransfer]().WhereEq("team_id", team.ID).WhereIn("id", intIDs).Get(ctx)
		if err != nil {
			return labels, budgetByLine, agreements, err
		}
		for _, r := range rows {
			labels[r.ID] = formatTransferLabel(r)
		}
	case "harvest_record":
		rows, err := model.Query[models.HarvestRecord]().With("commodity").WhereEq("team_id", team.ID).WhereIn("id", intIDs).Get(ctx)
		if err != nil {
			return labels, budgetByLine, agreements, err
		}
		for _, r := range rows {
			labels[r.ID] = formatHarvestLabel(ctx, r)
		}
	case "investor_agreement":
		q := model.Query[models.InvestorAgreement]().WhereEq("team_id", team.ID).WhereIn("id", intIDs)
		if !canView {
			q = q.WhereEq("investor_id", user.ID).WhereIn("status", []string{
				enums.InvestorAgreementStatusActive.String(),
				enums.InvestorAgreementStatusCompleted.String(),
			})
		}
		rows, err := q.Get(ctx)
		if err != nil {
			return labels, budgetByLine, agreements, err
		}
		for _, r := range rows {
			labels[r.ID] = r.Title
			agreements[r.ID] = r
		}
	case "approval_request":
		rows, err := model.Query[models.ApprovalRequest]().
			With("investor_agreement").
			WhereEq("team_id", team.ID).
			WhereIn("id", intIDs).
			Get(ctx)
		if err != nil {
			return labels, budgetByLine, agreements, err
		}
		for _, r := range rows {
			if r.InvestorAgreement == nil || r.InvestorAgreement.TeamID != team.ID {
				continue
			}
			if !canView && r.InvestorAgreement.InvestorID != user.ID {
				continue
			}
			labels[r.ID] = formatApprovalRequestLabel(ctx, r)
		}
	case "ai_summary":
		q := model.Query[models.AiSummary]().WhereEq("team_id", team.ID).WhereIn("id", intIDs)
		if !canView {
			q = q.WhereEq("type", "investor_progress")
		}
		if !canManageInvestors {
			q = q.Where("type", "!=", "investor_progress")
		}
		rows, err := q.Get(ctx)
		if err != nil {
			return labels, budgetByLine, agreements, err
		}
		for _, r := range rows {
			t := strings.ReplaceAll(r.Type, "_", " ")
			if t != "" {
				t = strings.ToUpper(t[:1]) + t[1:]
			}
			labels[r.ID] = t + " summary · " + r.CreatedAt.Format("2006-01-02")
		}
	}

	return labels, budgetByLine, agreements, nil
}

func formatTransferLabel(r models.ExternalTransfer) string {
	head := enums.ExternalTransferDirection(r.Direction).Label()
	if r.Reference != nil && strings.TrimSpace(*r.Reference) != "" {
		head = *r.Reference
	}
	return head + " · " + r.TransferredOn.String()
}

func formatHarvestLabel(ctx context.Context, r models.HarvestRecord) string {
	name := "Harvest"
	if r.Commodity != nil && r.Commodity.TeamID == r.TeamID {
		name = r.Commodity.Name + " harvest"
	} else if c, ok, _ := teamModelByID[models.Commodity](ctx, r.TeamID, r.CommodityID); ok {
		name = c.Name + " harvest"
	}
	return name + " · " + r.HarvestedOn.String()
}

func formatApprovalRequestLabel(ctx context.Context, req models.ApprovalRequest) string {
	label := ""
	if req.InvestorAgreement != nil {
		label = req.InvestorAgreement.Title
	}
	if name := resolveApprovalSubjectName(ctx, req); name != nil && *name != "" {
		label = *name
	}
	return enums.ApprovalRequestType(req.RequestType).Label() + " · " + label
}

func decodeApprovalArgs(a ai.PendingApproval) map[string]any {
	out := make(map[string]any)
	if len(a.Arguments) == 0 {
		return out
	}
	_ = json.Unmarshal([]byte(a.Arguments), &out)
	return out
}

func flattenMap(prefix string, m map[string]any, out map[string]any) {
	for k, v := range m {
		key := k
		if prefix != "" {
			key = prefix + "." + k
		}
		switch typed := v.(type) {
		case map[string]any:
			flattenMap(key, typed, out)
		case []any:
			for i, elem := range typed {
				elemKey := fmt.Sprintf("%s.%d", key, i)
				if em, ok := elem.(map[string]any); ok {
					flattenMap(elemKey, em, out)
				} else {
					out[elemKey] = elem
				}
			}
		default:
			out[key] = v
		}
	}
}

func approvalRecordType(keyPath string) string {
	if keyPath == "invitation_code" {
		return "invitation"
	}
	parts := strings.Split(keyPath, ".")
	field := parts[len(parts)-1]
	parts = parts[:len(parts)-1]
	if digitsOnlyRegex.MatchString(field) && len(parts) > 0 {
		field = parts[len(parts)-1]
	}
	if field == "id" && strings.HasPrefix(keyPath, "commodities.") {
		return "commodity"
	}
	m := recordIDFieldRegex.FindStringSubmatch(field)
	if len(m) != 2 {
		return ""
	}
	if alias, ok := approvalRecordAliases[m[1]]; ok {
		return alias
	}
	return m[1]
}

func parsePositiveRecordID(v any) (int64, bool) {
	switch n := v.(type) {
	case int64:
		return n, n > 0
	case int:
		return int64(n), n > 0
	case float64:
		if n > 0 && n == float64(int64(n)) {
			return int64(n), true
		}
	case string:
		trimmed := strings.TrimSpace(n)
		if !digitsOnlyRegex.MatchString(trimmed) {
			return 0, false
		}
		p, err := strconv.ParseInt(trimmed, 10, 64)
		return p, err == nil && p > 0
	}
	return 0, false
}

func uniqueInt64IDs(raw []any) []int64 {
	seen := make(map[int64]bool, len(raw))
	out := make([]int64, 0, len(raw))
	for _, item := range raw {
		if id, ok := item.(int64); ok && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

func uniqueStringIDs(raw []any) []string {
	seen := make(map[string]bool, len(raw))
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		if s, ok := item.(string); ok && s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

// AttachConversationEvidence copies recent uploaded chat/WhatsApp evidence files owned by the user in this
// team/conversation onto the given medialibrary owner model inside attachmentDisk.
// Mirrors App\Ai\AttachConversationEvidence.
func AttachConversationEvidence[M any](
	ctx context.Context,
	team models.Team,
	user models.User,
	conversationID string,
	owner *M,
	collection string,
	attachEvidence *bool,
	caption *string,
	visibility string,
	capturedOn *date.Date,
) (int, error) {
	if (attachEvidence != nil && !*attachEvidence) || strings.TrimSpace(conversationID) == "" {
		return 0, nil
	}

	membership, err := model.Query[models.Membership]().
		WhereEq("team_id", team.ID).
		WhereEq("user_id", user.ID).
		First(ctx)
	if err != nil {
		if isNotFound(err) {
			return 0, nil
		}
		return 0, err
	}

	if _, err := ai.Conversations().Find(ctx, ai.ConversationID(conversationID), ConversationOwnerForMembership(membership.ID)); err != nil {
		return 0, nil
	}

	explicit := attachEvidence != nil && *attachEvidence
	candidates, err := resolveConversationEvidenceCandidates(ctx, conversationID, explicit)
	if err != nil || len(candidates) == 0 {
		return 0, err
	}

	if strings.TrimSpace(visibility) == "" {
		visibility = "private"
	}

	prefix := fmt.Sprintf("assistant-attachments/%d/%d/", team.ID, membership.ID)
	disk := storage.Use(attachmentDisk)
	attached := 0
	seenPaths := make(map[string]bool)

	for _, entry := range candidates {
		if attached >= maxEvidenceFiles {
			break
		}

		entryType, _ := entry["type"].(string)
		entryPath, _ := entry["path"].(string)
		entryDisk, _ := entry["disk"].(string)
		if entryDisk == "" {
			entryDisk = attachmentDisk
		}
		ext := strings.ToLower(strings.TrimPrefix(path.Ext(entryPath), "."))

		if !slices.Contains(allowedAttachmentTypes, entryType) ||
			entryDisk != attachmentDisk ||
			entryPath == "" ||
			strings.Contains(entryPath, "..") ||
			!strings.HasPrefix(entryPath, prefix) ||
			!slices.Contains(allowedEvidenceExts, ext) ||
			seenPaths[entryPath] {
			continue
		}

		exists, err := disk.Exists(ctx, entryPath)
		if err != nil || !exists {
			continue
		}
		seenPaths[entryPath] = true

		rawName := path.Base(entryPath)
		if n, ok := entry["name"].(string); ok && strings.TrimSpace(n) != "" {
			rawName = path.Base(strings.TrimSpace(n))
		}
		rawStem := strings.TrimSuffix(rawName, path.Ext(rawName))
		stem := strings.Trim(safeStemPattern.ReplaceAllString(rawStem, "-"), ".-")
		if stem == "" {
			stem = strings.TrimSuffix(path.Base(entryPath), path.Ext(entryPath))
		}
		stem = limitRunes(stem, 80)
		safeFileName := stem + "." + ext

		props := map[string]any{
			"caption":        caption,
			"visibility":     visibility,
			"uploaded_by_id": user.ID,
		}
		if capturedOn != nil && !capturedOn.IsZero() {
			props["captured_on"] = capturedOn.String()
		}

		media, err := medialibrary.AddMediaFromDisk(ctx, owner, entryPath, attachmentDisk).
			PreservingOriginal().
			UsingName(stem).
			UsingFileName(safeFileName).
			WithCustomProperties(props).
			ToMediaCollection(ctx, collection, attachmentDisk)
		if err != nil {
			return attached, err
		}

		if farmops.IsSupportedVerificationImage(media) {
			hook := OnEvidenceMediaAttached
			if hook == nil {
				hook = farmops.OnEvidenceUploaded
			}
			if hook != nil {
				mediaID := media.ID
				if err := db.AfterCommit(ctx, func(commitCtx context.Context) error {
					return hook(commitCtx, mediaID)
				}); err != nil {
					return attached, err
				}
			}
		}

		attached++
	}

	return attached, nil
}

func resolveConversationEvidenceCandidates(ctx context.Context, conversationID string, explicitlyRequested bool) ([]map[string]any, error) {
	rows, err := db.Table("agent_conversation_messages").
		Where("conversation_id", "=", conversationID).
		OrderByDesc("created_at").
		OrderByDesc("id").
		Limit(recentEvidenceMsgLimit).
		Get[ai.ConversationMessage](ctx)
	if err != nil {
		return nil, err
	}

	var batches [][]map[string]any
	for _, msg := range rows {
		if msg.Role == ai.RoleAssistant {
			if msg.Status == ai.MessageStatusAwaitingApproval {
				continue
			}
			if len(batches) > 0 || !explicitlyRequested || hasCompletedEvidenceTool(msg) {
				break
			}
			continue
		}

		if msg.Role == ai.RoleUser && msg.Attachments != nil && strings.TrimSpace(*msg.Attachments) != "" {
			var parsed []map[string]any
			if err := json.Unmarshal([]byte(*msg.Attachments), &parsed); err == nil && len(parsed) > 0 {
				batches = append(batches, parsed)
			}
		}
	}

	var entries []map[string]any
	for i := len(batches) - 1; i >= 0; i-- {
		entries = append(entries, batches[i]...)
	}
	return entries, nil
}

func hasCompletedEvidenceTool(msg ai.ConversationMessage) bool {
	if msg.ToolCalls == nil || strings.TrimSpace(*msg.ToolCalls) == "" {
		return false
	}
	var calls []map[string]any
	if err := json.Unmarshal([]byte(*msg.ToolCalls), &calls); err != nil {
		return false
	}
	for _, call := range calls {
		name, _ := call["name"].(string)
		denied, _ := call["denied"].(bool)
		failed, _ := call["failed"].(bool)
		if slices.Contains(evidenceToolNames, name) && !denied && !failed {
			return true
		}
	}
	return false
}

// Keep unused imports guard satisfied cleanly.
var _ = policies.BelongsToTeam
