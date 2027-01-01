package tools

import (
	"context"
	"slices"

	"go.laravel.com/ai"

	"app/actions/investors"
	"app/enums"
	"app/models"
)

// CatalogOptions configures how WorkspaceToolCatalog filters tools by channel, domain, and mutability.
type CatalogOptions struct {
	Domains  []string
	ReadOnly bool
	Channel  string // "web" (default) or "whatsapp"
}

// WorkspaceToolCatalog builds role-, domain-, and channel-scoped AI tools for a Farmwell workspace.
// Mirrors App\Ai\WorkspaceToolCatalog.
type WorkspaceToolCatalog struct {
	queries []QueryDef
	actions []ActionDef
}

// NewWorkspaceToolCatalog creates the default WorkspaceToolCatalog containing all 29 query resources
// and all workspace action tools.
func NewWorkspaceToolCatalog() *WorkspaceToolCatalog {
	return &WorkspaceToolCatalog{
		queries: DefaultQueryDefinitions(),
		actions: defaultActionDefinitions(),
	}
}

// For returns QueryWorkspaceTool plus role- and domain-filtered WorkspaceActionTools.
// Mirrors App\Ai\WorkspaceToolCatalog::for.
func (c *WorkspaceToolCatalog) For(
	ctx context.Context,
	team models.Team,
	user models.User,
	domains []string,
	readOnly bool,
) ([]ai.Tool, error) {
	tc := Context{Team: team, User: user}
	return c.forWorkspace(ctx, tc, domains, readOnly)
}

func (c *WorkspaceToolCatalog) forWorkspace(
	ctx context.Context,
	tc Context,
	domains []string,
	readOnly bool,
) ([]ai.Tool, error) {
	role, err := teamRole(ctx, &tc.User, tc.Team.ID)
	if err != nil {
		return nil, err
	}

	queries := make(map[string]QueryDef)
	for _, def := range c.queries {
		if len(domains) > 0 && !matchesDomain(def.Domains, domains) {
			continue
		}
		allowed, err := tc.allowsAny(ctx, def.Abilities)
		if err != nil {
			return nil, err
		}
		if !allowed {
			continue
		}
		if def.Resource == "workspace_team" && role == enums.TeamRoleOperator {
			continue
		}
		copied := def
		copied.Sections = slices.Clone(def.Sections)
		if def.Resource == "workspace_team" {
			if canCancel, cErr := tc.allows(ctx, "cancelInvitation"); cErr == nil && canCancel {
				copied.Sections = append(copied.Sections, "invitations")
			}
		}
		queries[def.Resource] = copied
	}

	tools := make([]ai.Tool, 0, 1+len(c.actions))
	if len(queries) > 0 {
		tools = append(tools, NewQueryWorkspaceTool(tc, queries))
	}
	if readOnly {
		return tools, nil
	}

	for _, def := range c.actions {
		if len(domains) > 0 && !matchesDomain(def.Domains, domains) {
			continue
		}
		allowed, err := tc.allowsAny(ctx, def.Abilities)
		if err != nil {
			return nil, err
		}
		if allowed {
			tools = append(tools, NewWorkspaceActionTool(tc, def))
		}
	}

	return tools, nil
}

// ForContext returns the complete assistant tool set (core read/write tools, AskUserInputTool,
// optional SendWhatsappReportPdfTool on WhatsApp, plus catalog QueryWorkspaceTool and WorkspaceActionTools).
// If domain filtering produces zero tools, it falls back to read-only unfiltered tools mirroring PHP.
func (c *WorkspaceToolCatalog) ForContext(ctx context.Context, tc Context, opts CatalogOptions) ([]ai.Tool, error) {
	core, err := CoreTools(ctx, tc, opts)
	if err != nil {
		return nil, err
	}
	catalogTools, err := c.forWorkspace(ctx, tc, opts.Domains, opts.ReadOnly)
	if err != nil {
		return nil, err
	}
	combined := append(core, catalogTools...)
	if len(combined) == 0 && len(opts.Domains) > 0 {
		fallbackOpts := CatalogOptions{ReadOnly: true, Channel: opts.Channel}
		fbCore, err := CoreTools(ctx, tc, fallbackOpts)
		if err != nil {
			return nil, err
		}
		fbCatalog, err := c.forWorkspace(ctx, tc, nil, true)
		if err != nil {
			return nil, err
		}
		return append(fbCore, fbCatalog...), nil
	}
	return combined, nil
}

// CoreTools returns the role-, domain-, and channel-filtered standalone Farmwell tools.
func CoreTools(ctx context.Context, tc Context, opts CatalogOptions) ([]ai.Tool, error) {
	var tools []ai.Tool

	allowsDomain := func(names ...string) bool {
		if len(opts.Domains) == 0 {
			return true
		}
		return matchesDomain(names, opts.Domains)
	}

	role, err := teamRole(ctx, &tc.User, tc.Team.ID)
	if err != nil {
		return nil, err
	}

	canField, _ := tc.allows(ctx, "viewFieldWork")
	canManageField, _ := tc.allows(ctx, "manageFieldWork")
	canFinance, _ := tc.allows(ctx, "viewFinance")
	canManageFinance, _ := tc.allows(ctx, "manageFinance")
	canInvAgreements, _ := tc.allows(ctx, "viewInvestorAgreements")
	canManageInvAgreements, _ := tc.allows(ctx, "manageInvestorAgreements")
	canInvPortal, _ := tc.allows(ctx, "viewInvestorPortal")
	canApprovals, _ := tc.allows(ctx, "viewApprovalRequests")
	canReplyClarification, _ := investors.CanReplyToClarification(ctx, &tc.User, &tc.Team)

	if opts.Channel != "whatsapp" && !opts.ReadOnly {
		tools = append(tools, NewAskUserInputTool(tc))
	}

	if allowsDomain("field_work", "general") && canField {
		tools = append(tools, NewGetWorkspaceOverviewTool(tc))
	}
	if allowsDomain("finance") && canFinance {
		tools = append(tools, NewGetFinanceSummaryTool(tc))
	}
	if allowsDomain("investors", "approvals") && (canInvAgreements || canInvPortal) {
		tools = append(tools, NewGetInvestorSummaryTool(tc))
	}
	if allowsDomain("approvals", "investors") && (canApprovals || canInvPortal) {
		tools = append(tools, NewListPendingApprovalsTool(tc))
	}

	if !opts.ReadOnly {
		if allowsDomain("finance") && canManageFinance {
			tools = append(tools, NewRecordExpenseTool(tc))
			tools = append(tools, NewCreateFundingPhaseTool(tc))
			tools = append(tools, NewRecordFundingReleaseTool(tc))
			tools = append(tools, NewUpdateFundingRequestTool(tc))
			tools = append(tools, NewCorrectExpenseTool(tc))
		}
		if allowsDomain("approvals", "investors") && canReplyClarification {
			tools = append(tools, NewReplyToClarificationTool(tc))
		}
		if allowsDomain("investors") && canManageInvAgreements {
			tools = append(tools, NewUpdateAgreementFundingTool(tc))
		}
		if allowsDomain("field_work") && canManageField {
			tools = append(tools, NewRecordDailyLogTool(tc))
			tools = append(tools, NewRecordFarmActivityTool(tc))
		}
		if allowsDomain("approvals") && canInvPortal && role == enums.TeamRoleInvestor {
			tools = append(tools, NewDecideApprovalRequestTool(tc))
		}
	}

	if opts.Channel == "whatsapp" && allowsDomain("reports", "investors", "field_work", "finance") && tc.RecipientWaID != "" && (canField || canManageFinance || canInvPortal || canInvAgreements) {
		tools = append(tools, NewSendWhatsappReportPdfTool(tc))
	}

	return tools, nil
}

func matchesDomain(itemDomains, targetDomains []string) bool {
	for _, d := range itemDomains {
		if slices.Contains(targetDomains, d) {
			return true
		}
	}
	return false
}
