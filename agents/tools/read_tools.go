package tools

import (
	"context"
	"slices"
	"strings"
	"time"

	"go.laravel.com/ai"
	"go.laravel.com/model"

	"app/actions/finance"
	"app/actions/investors"
	"app/enums"
	"app/models"
	"app/support"
)

var allowedAskInputTypes = []string{
	"text", "currency", "number", "date", "select", "radio", "multiselect", "textarea",
}

// GetWorkspaceOverviewInput defines JSON schema inputs for GetWorkspaceOverviewTool.
type GetWorkspaceOverviewInput struct {
	FarmID int64 `json:"farm_id,omitempty" description:"Optional farm ID to filter workspace data."`
}

// NewGetWorkspaceOverviewTool constructs GetWorkspaceOverviewTool matching App\Ai\Tools\GetWorkspaceOverviewTool.
func NewGetWorkspaceOverviewTool(tc Context) ai.FunctionTool[GetWorkspaceOverviewInput] {
	return ai.Function("GetWorkspaceOverviewTool",
		"Get the current workspace overview: farms, active production cycles, latest telemetry, low-stock inventory items, and pending or delayed tasks.",
		func(ctx context.Context, in GetWorkspaceOverviewInput) (string, error) {
			allowed, err := tc.allows(ctx, "viewFieldWork")
			if err != nil {
				tc.logToolError(ctx, "GetWorkspaceOverviewTool", "authorize", err)
				return errorResult("Unable to complete that action right now. Please try again.")
			}
			if !allowed {
				return errorResult("Not authorized to view farm operations.")
			}

			farmQ := model.Query[models.Farm]().WhereEq("team_id", tc.Team.ID).OrderBy("name")
			if in.FarmID > 0 {
				farmQ = farmQ.WhereEq("id", in.FarmID)
			}
			farms, err := farmQ.Get(ctx)
			if err != nil {
				tc.logToolError(ctx, "GetWorkspaceOverviewTool", "list_farms", err)
				return errorResult("Unable to complete that action right now. Please try again.")
			}

			cycleQ := model.Query[models.ProductionCycle]().
				With("farm").
				WhereEq("team_id", tc.Team.ID).
				WhereIn("status", []string{
					enums.ProductionCycleStatusActive.String(),
					enums.ProductionCycleStatusPlanned.String(),
					enums.ProductionCycleStatusDelayed.String(),
				}).
				OrderByDesc("id").
				Limit(15)
			if in.FarmID > 0 {
				cycleQ = cycleQ.WhereEq("farm_id", in.FarmID)
			}
			cycles, err := cycleQ.Get(ctx)
			if err != nil {
				tc.logToolError(ctx, "GetWorkspaceOverviewTool", "list_cycles", err)
				return errorResult("Unable to complete that action right now. Please try again.")
			}

			invQ := model.Query[models.InventoryItem]().
				WhereEq("team_id", tc.Team.ID).
				WhereEq("is_active", true).
				OrderBy("name")
			if in.FarmID > 0 {
				invQ = invQ.WhereEq("farm_id", in.FarmID)
			}
			invItems, err := invQ.Get(ctx)
			if err != nil {
				tc.logToolError(ctx, "GetWorkspaceOverviewTool", "list_inventory", err)
				return errorResult("Unable to complete that action right now. Please try again.")
			}
			lowStock := make([]map[string]any, 0)
			for _, item := range invItems {
				if item.CurrentQuantity.Cmp(item.ReorderLevel) <= 0 {
					lowStock = append(lowStock, map[string]any{
						"id":               item.ID,
						"farm_id":          item.FarmID,
						"name":             item.Name,
						"current_quantity": item.CurrentQuantity.String(),
						"reorder_level":    item.ReorderLevel.String(),
						"unit":             item.Unit,
					})
					if len(lowStock) >= 15 {
						break
					}
				}
			}

			taskQ := model.Query[models.FarmTask]().
				WhereEq("team_id", tc.Team.ID).
				WhereIn("status", []string{
					enums.FarmTaskStatusPlanned.String(),
					enums.FarmTaskStatusInProgress.String(),
					enums.FarmTaskStatusDelayed.String(),
					enums.FarmTaskStatusBlocked.String(),
				}).
				OrderBy("due_on").
				Limit(15)
			if in.FarmID > 0 {
				taskQ = taskQ.WhereEq("farm_id", in.FarmID)
			}
			tasks, err := taskQ.Get(ctx)
			if err != nil {
				tc.logToolError(ctx, "GetWorkspaceOverviewTool", "list_tasks", err)
				return errorResult("Unable to complete that action right now. Please try again.")
			}

			farmRows := make([]map[string]any, 0, len(farms))
			for _, f := range farms {
				farmRows = append(farmRows, map[string]any{
					"id":        f.ID,
					"name":      f.Name,
					"farm_type": f.FarmType,
					"status":    f.Status,
					"location":  f.Location,
				})
			}

			cycleRows := make([]map[string]any, 0, len(cycles))
			for _, c := range cycles {
				var farmName *string
				if c.Farm != nil {
					n := c.Farm.Name
					farmName = &n
				}
				var endOn *string
				if c.PlannedEndOn != nil && !c.PlannedEndOn.IsZero() {
					s := c.PlannedEndOn.String()
					endOn = &s
				}
				cycleRows = append(cycleRows, map[string]any{
					"id":                  c.ID,
					"farm_id":             c.FarmID,
					"farm_name":           farmName,
					"name":                c.Name,
					"status":              c.Status,
					"current_stock_count": c.CurrentStockCount,
					"initial_stock_count": c.InitialStockCount,
					"planned_start_on":    c.PlannedStartOn.String(),
					"planned_end_on":      endOn,
				})
			}

			taskRows := make([]map[string]any, 0, len(tasks))
			for _, t := range tasks {
				var dueOn *string
				if !t.DueOn.IsZero() {
					s := t.DueOn.String()
					dueOn = &s
				}
				taskRows = append(taskRows, map[string]any{
					"id":      t.ID,
					"farm_id": t.FarmID,
					"title":   t.Title,
					"status":  t.Status,
					"due_on":  dueOn,
				})
			}

			return encodeResult(map[string]any{
				"farms":           farmRows,
				"cycles":          cycleRows,
				"low_stock_items": lowStock,
				"open_tasks":      taskRows,
			})
		},
	)
}

// GetFinanceSummaryInput defines JSON schema inputs for GetFinanceSummaryTool.
type GetFinanceSummaryInput struct {
	RecordSearch string `json:"record_search,omitempty" description:"Optional record ID or phrase from the expense description or funding phase name."`
	FarmID       int64  `json:"farm_id,omitempty" description:"Optional farm ID to filter finance records."`
}

// NewGetFinanceSummaryTool constructs GetFinanceSummaryTool matching App\Ai\Tools\GetFinanceSummaryTool.
func NewGetFinanceSummaryTool(tc Context) ai.FunctionTool[GetFinanceSummaryInput] {
	return ai.Function("GetFinanceSummaryTool",
		"Get farm accounting balances (released, spent, remaining balance), expense categories, recent expenses and funding phases. Search for older records by ID or text.",
		func(ctx context.Context, in GetFinanceSummaryInput) (string, error) {
			allowed, err := tc.allows(ctx, "viewFinance")
			if err != nil {
				tc.logToolError(ctx, "GetFinanceSummaryTool", "authorize", err)
				return errorResult("Unable to complete that action right now. Please try again.")
			}
			if !allowed {
				return errorResult("Not authorized to view workspace finance.")
			}

			search := strings.TrimSpace(in.RecordSearch)
			recordID, isDigitID := parsePositiveRecordID(search)

			currency, err := finance.ResolveTeamFinanceCurrency(ctx, tc.Team)
			if err != nil {
				tc.logToolError(ctx, "GetFinanceSummaryTool", "resolve_currency", err)
				return errorResult("Unable to complete that action right now. Please try again.")
			}

			phaseTotalQ := model.Query[models.FundingPhase]().
				WhereEq("team_id", tc.Team.ID).
				WhereEq("currency", currency)
			if in.FarmID > 0 {
				phaseTotalQ = phaseTotalQ.WhereEq("farm_id", in.FarmID)
			}
			allPhases, err := phaseTotalQ.Get(ctx)
			if err != nil {
				tc.logToolError(ctx, "GetFinanceSummaryTool", "list_funding_phase_totals", err)
				return errorResult("Unable to complete that action right now. Please try again.")
			}
			var releasedMinor int64
			for _, p := range allPhases {
				releasedMinor += p.ExternallyReleasedAmountMinor
			}

			expTotalQ := model.Query[models.Expense]().
				WhereEq("team_id", tc.Team.ID).
				WhereEq("currency", currency).
				WhereIn("status", enums.ExpenseStatusSpendableValues())
			if in.FarmID > 0 {
				expTotalQ = expTotalQ.WhereEq("farm_id", in.FarmID)
			}
			allExpenses, err := expTotalQ.Get(ctx)
			if err != nil {
				tc.logToolError(ctx, "GetFinanceSummaryTool", "list_expense_totals", err)
				return errorResult("Unable to complete that action right now. Please try again.")
			}
			var spentMinor int64
			for _, e := range allExpenses {
				spentMinor += e.AmountMinor
			}

			categories, err := model.Query[models.ExpenseCategory]().
				WhereEq("team_id", tc.Team.ID).
				OrderBy("name").
				Get(ctx)
			if err != nil {
				tc.logToolError(ctx, "GetFinanceSummaryTool", "list_expense_categories", err)
				return errorResult("Unable to complete that action right now. Please try again.")
			}

			recentExpQ := model.Query[models.Expense]().
				With("expense_category", "farm").
				WhereEq("team_id", tc.Team.ID)
			if in.FarmID > 0 {
				recentExpQ = recentExpQ.WhereEq("farm_id", in.FarmID)
			}
			if isDigitID {
				recentExpQ = recentExpQ.WhereEq("id", recordID)
			} else if search != "" {
				like := "%" + search + "%"
				recentExpQ = recentExpQ.Where("description", "like", like)
			}
			recentExpenses, err := recentExpQ.OrderByDesc("incurred_on").OrderByDesc("id").Limit(10).Get(ctx)
			if err != nil {
				tc.logToolError(ctx, "GetFinanceSummaryTool", "list_recent_expenses", err)
				return errorResult("Unable to complete that action right now. Please try again.")
			}

			phaseListQ := model.Query[models.FundingPhase]().
				With("farm").
				WhereEq("team_id", tc.Team.ID)
			if in.FarmID > 0 {
				phaseListQ = phaseListQ.WhereEq("farm_id", in.FarmID)
			}
			if isDigitID {
				phaseListQ = phaseListQ.WhereEq("id", recordID)
			} else if search != "" {
				phaseListQ = phaseListQ.Where("name", "like", "%"+search+"%")
			}
			fundingPhases, err := phaseListQ.OrderByDesc("id").Limit(10).Get(ctx)
			if err != nil {
				tc.logToolError(ctx, "GetFinanceSummaryTool", "list_funding_phases", err)
				return errorResult("Unable to complete that action right now. Please try again.")
			}

			catRows := make([]map[string]any, 0, len(categories))
			for _, c := range categories {
				catRows = append(catRows, map[string]any{"id": c.ID, "name": c.Name})
			}

			expRows := make([]map[string]any, 0, len(recentExpenses))
			for _, e := range recentExpenses {
				var farmName, catName *string
				if e.Farm != nil {
					n := e.Farm.Name
					farmName = &n
				}
				if e.ExpenseCategory != nil {
					n := e.ExpenseCategory.Name
					catName = &n
				}
				expRows = append(expRows, map[string]any{
					"id":          e.ID,
					"farm_name":   farmName,
					"category":    catName,
					"description": e.Description,
					"amount":      support.ToDecimal(e.AmountMinor),
					"currency":    e.Currency,
					"incurred_on": e.IncurredOn.String(),
					"status":      e.Status,
				})
			}

			phaseRows := make([]map[string]any, 0, len(fundingPhases))
			for _, p := range fundingPhases {
				var farmName *string
				if p.Farm != nil {
					n := p.Farm.Name
					farmName = &n
				}
				phaseRows = append(phaseRows, map[string]any{
					"id":                    p.ID,
					"farm_id":               p.FarmID,
					"farm_name":             farmName,
					"investor_agreement_id": p.InvestorAgreementID,
					"name":                  p.Name,
					"status":                p.Status,
					"requested_amount":      support.ToDecimal(p.RequestedAmountMinor),
					"approved_amount":       support.ToDecimal(p.ApprovedAmountMinor),
					"released_amount":       support.ToDecimal(p.ExternallyReleasedAmountMinor),
					"currency":              p.Currency,
				})
			}

			return encodeResult(map[string]any{
				"currency": currency,
				"totals": map[string]any{
					"released": support.ToDecimal(releasedMinor),
					"spent":    support.ToDecimal(spentMinor),
					"balance":  support.ToDecimal(releasedMinor - spentMinor),
				},
				"expense_categories": catRows,
				"recent_expenses":    expRows,
				"funding_phases":     phaseRows,
			})
		},
	)
}

// GetInvestorSummaryInput defines JSON schema inputs for GetInvestorSummaryTool.
type GetInvestorSummaryInput struct {
	AgreementID int64 `json:"agreement_id,omitempty" description:"Optional agreement ID to focus the summary."`
}

// NewGetInvestorSummaryTool constructs GetInvestorSummaryTool matching App\Ai\Tools\GetInvestorSummaryTool.
func NewGetInvestorSummaryTool(tc Context) ai.FunctionTool[GetInvestorSummaryInput] {
	return ai.Function("GetInvestorSummaryTool",
		"Get investor agreements in this workspace with committed capital, recorded funding, externally released funds, approved spend, balance, and capital recovery.",
		func(ctx context.Context, in GetInvestorSummaryInput) (string, error) {
			canManageAll, err := tc.allows(ctx, "viewInvestorAgreements")
			if err != nil {
				tc.logToolError(ctx, "GetInvestorSummaryTool", "authorize_agreements", err)
				return errorResult("Unable to complete that action right now. Please try again.")
			}
			isInvestorAllowed, err := tc.allows(ctx, "viewInvestorPortal")
			if err != nil {
				tc.logToolError(ctx, "GetInvestorSummaryTool", "authorize_portal", err)
				return errorResult("Unable to complete that action right now. Please try again.")
			}
			if !canManageAll && !isInvestorAllowed {
				return errorResult("Not authorized to view investor agreements.")
			}

			role, err := teamRole(ctx, &tc.User, tc.Team.ID)
			if err != nil {
				tc.logToolError(ctx, "GetInvestorSummaryTool", "team_role", err)
				return errorResult("Unable to complete that action right now. Please try again.")
			}
			investorOnly := !canManageAll || role == enums.TeamRoleInvestor

			q := model.Query[models.InvestorAgreement]().
				With("farm", "investor").
				WhereEq("team_id", tc.Team.ID).
				OrderBy("id")
			if investorOnly {
				q = q.WhereEq("investor_id", tc.User.ID)
			}
			if in.AgreementID > 0 {
				q = q.WhereEq("id", in.AgreementID)
			}
			agreements, err := q.Get(ctx)
			if err != nil {
				tc.logToolError(ctx, "GetInvestorSummaryTool", "list_agreements", err)
				return errorResult("Unable to complete that action right now. Please try again.")
			}

			rows := make([]map[string]any, 0, len(agreements))
			for _, ag := range agreements {
				phases, err := model.Query[models.FundingPhase]().
					WhereEq("team_id", tc.Team.ID).
					WhereEq("investor_agreement_id", ag.ID).
					WhereEq("currency", ag.Currency).
					Get(ctx)
				if err != nil {
					tc.logToolError(ctx, "GetInvestorSummaryTool", "list_funding_phases", err)
					return errorResult("Unable to complete that action right now. Please try again.")
				}
				var releasedMinor int64
				for _, p := range phases {
					releasedMinor += p.ExternallyReleasedAmountMinor
				}

				expenses, err := model.Query[models.Expense]().
					WhereEq("team_id", tc.Team.ID).
					WhereEq("investor_agreement_id", ag.ID).
					WhereEq("currency", ag.Currency).
					WhereEq("investor_visibility_status", enums.InvestorVisibilityStatusApproved.String()).
					Get(ctx)
				if err != nil {
					tc.logToolError(ctx, "GetInvestorSummaryTool", "list_expenses", err)
					return errorResult("Unable to complete that action right now. Please try again.")
				}
				var spentMinor int64
				for _, e := range expenses {
					spentMinor += e.AmountMinor
				}

				dists, err := model.Query[models.DistributionRecord]().
					WhereEq("team_id", tc.Team.ID).
					WhereEq("investor_agreement_id", ag.ID).
					Get(ctx)
				if err != nil {
					tc.logToolError(ctx, "GetInvestorSummaryTool", "list_distributions", err)
					return errorResult("Unable to complete that action right now. Please try again.")
				}
				var recoveredMinor int64
				for _, d := range dists {
					recoveredMinor += d.CapitalRecoveredMinor
				}

				pendingDecisions, err := model.Query[models.ApprovalRequest]().
					WhereEq("team_id", tc.Team.ID).
					WhereEq("investor_agreement_id", ag.ID).
					WhereEq("status", enums.ApprovalRequestStatusPending.String()).
					Count(ctx)
				if err != nil {
					tc.logToolError(ctx, "GetInvestorSummaryTool", "count_pending_approvals", err)
					return errorResult("Unable to complete that action right now. Please try again.")
				}

				var farmName, investorName *string
				if ag.Farm != nil {
					n := ag.Farm.Name
					farmName = &n
				}
				if ag.Investor != nil {
					n := ag.Investor.Name
					investorName = &n
				}

				rows = append(rows, map[string]any{
					"id":                               ag.ID,
					"title":                            ag.Title,
					"farm_id":                          ag.FarmID,
					"farm_name":                        farmName,
					"investor_name":                    investorName,
					"status":                           ag.Status,
					"currency":                         ag.Currency,
					"amount_committed":                 support.ToDecimal(ag.AmountCommittedMinor),
					"amount_funded":                    support.ToDecimal(ag.AmountFundedMinor),
					"released":                         support.ToDecimal(releasedMinor),
					"approved_spent":                   support.ToDecimal(spentMinor),
					"balance":                          support.ToDecimal(releasedMinor - spentMinor),
					"capital_recovered":                support.ToDecimal(recoveredMinor),
					"investor_profit_share_percentage": ag.InvestorProfitSharePercentage,
					"farm_profit_share_percentage":     ag.FarmProfitSharePercentage,
					"pending_decisions":                pendingDecisions,
				})
			}

			return encodeResult(map[string]any{"agreements": rows})
		},
	)
}

// ListPendingApprovalsInput defines JSON schema inputs for ListPendingApprovalsTool.
type ListPendingApprovalsInput struct {
	ApprovalRequestID int64 `json:"approval_request_id,omitempty" description:"Optional approval request ID."`
	AgreementID       int64 `json:"agreement_id,omitempty" description:"Optional agreement ID filter."`
}

// NewListPendingApprovalsTool constructs ListPendingApprovalsTool matching App\Ai\Tools\ListPendingApprovalsTool.
func NewListPendingApprovalsTool(tc Context) ai.FunctionTool[ListPendingApprovalsInput] {
	return ai.Function("ListPendingApprovalsTool",
		"List open investor approval requests (pending or clarification requested) with IDs, requested amounts, record details, investor clarification notes, and replies posted on each request.",
		func(ctx context.Context, in ListPendingApprovalsInput) (string, error) {
			canViewWorkspace, err := tc.allows(ctx, "viewApprovalRequests")
			if err != nil {
				tc.logToolError(ctx, "ListPendingApprovalsTool", "authorize_workspace", err)
				return errorResult("Unable to complete that action right now. Please try again.")
			}
			canViewPortal, err := tc.allows(ctx, "viewInvestorPortal")
			if err != nil {
				tc.logToolError(ctx, "ListPendingApprovalsTool", "authorize_portal", err)
				return errorResult("Unable to complete that action right now. Please try again.")
			}
			if !canViewWorkspace && !canViewPortal {
				return errorResult("Not authorized to view approval requests.")
			}

			role, err := teamRole(ctx, &tc.User, tc.Team.ID)
			if err != nil {
				tc.logToolError(ctx, "ListPendingApprovalsTool", "team_role", err)
				return errorResult("Unable to complete that action right now. Please try again.")
			}
			investorOnly := !canViewWorkspace || role == enums.TeamRoleInvestor

			q := model.Query[models.ApprovalRequest]().
				With("investor_agreement").
				WhereEq("team_id", tc.Team.ID).
				WhereIn("status", []string{
					enums.ApprovalRequestStatusPending.String(),
					enums.ApprovalRequestStatusClarificationRequested.String(),
				})

			if investorOnly {
				ags, err := model.Query[models.InvestorAgreement]().
					WhereEq("team_id", tc.Team.ID).
					WhereEq("investor_id", tc.User.ID).
					Get(ctx)
				if err != nil {
					tc.logToolError(ctx, "ListPendingApprovalsTool", "list_agreements", err)
					return errorResult("Unable to complete that action right now. Please try again.")
				}
				if len(ags) == 0 {
					return encodeResult(map[string]any{"approval_requests": []any{}})
				}
				agIDs := make([]int64, 0, len(ags))
				for _, ag := range ags {
					agIDs = append(agIDs, ag.ID)
				}
				q = q.WhereIn("investor_agreement_id", agIDs)
			}
			if in.AgreementID > 0 {
				q = q.WhereEq("investor_agreement_id", in.AgreementID)
			}
			if in.ApprovalRequestID > 0 {
				q = q.WhereEq("id", in.ApprovalRequestID)
			}

			requests, err := q.OrderByDesc("id").Limit(15).Get(ctx)
			if err != nil {
				tc.logToolError(ctx, "ListPendingApprovalsTool", "list_requests", err)
				return errorResult("Unable to complete that action right now. Please try again.")
			}

			rows := make([]map[string]any, 0, len(requests))
			for _, item := range requests {
				var agTitle *string
				if item.InvestorAgreement != nil {
					t := item.InvestorAgreement.Title
					agTitle = &t
				}

				replies, err := model.Query[models.InvestorComment]().
					With("author").
					WhereEq("team_id", tc.Team.ID).
					WhereEq("investor_agreement_id", item.InvestorAgreementID).
					WhereEq("subject_type", model.MorphName[models.ApprovalRequest]()).
					WhereEq("subject_id", item.ID).
					OrderBy("id").
					Get(ctx)
				if err != nil {
					tc.logToolError(ctx, "ListPendingApprovalsTool", "list_clarification_replies", err)
					return errorResult("Unable to complete that action right now. Please try again.")
				}
				replyRows := make([]map[string]any, 0, len(replies))
				for _, rep := range replies {
					var authorName *string
					if rep.Author != nil {
						n := rep.Author.Name
						authorName = &n
					}
					replyRows = append(replyRows, map[string]any{
						"author_name": authorName,
						"body":        rep.Body,
						"posted_at":   rep.CreatedAt.UTC().Format(time.RFC3339),
					})
				}

				var phase *models.FundingPhase
				var expense *models.Expense
				if item.SubjectType != nil && item.SubjectID != nil && *item.SubjectID > 0 {
					switch *item.SubjectType {
					case model.MorphName[models.FundingPhase]():
						if p, ok, _ := teamModelByID[models.FundingPhase](ctx, item.TeamID, *item.SubjectID); ok {
							phase = &p
						}
					case model.MorphName[models.Expense]():
						if e, ok, _ := teamModelByID[models.Expense](ctx, item.TeamID, *item.SubjectID); ok {
							expense = &e
						}
					}
				}

				var subjectName *string
				if phase != nil && isValidMorphSubject(item.TeamID, item.InvestorAgreementID, phase.TeamID, phase.InvestorAgreementID) {
					n := phase.Name
					subjectName = &n
				} else if expense != nil && isValidMorphSubject(item.TeamID, item.InvestorAgreementID, expense.TeamID, expense.InvestorAgreementID) {
					d := expense.Description
					subjectName = &d
				}

				rows = append(rows, map[string]any{
					"id":                    item.ID,
					"agreement_id":          item.InvestorAgreementID,
					"agreement_title":       agTitle,
					"request_type":          item.RequestType,
					"status":                item.Status,
					"requested_amount":      support.ToDecimal(item.RequestedAmountMinor),
					"currency":              item.Currency,
					"requester_comment":     item.RequesterComment,
					"decision_comment":      item.DecisionComment,
					"clarification_replies": replyRows,
					"review_token":          investors.ComputeReviewToken(item, phase, expense),
					"subject_name":          subjectName,
					"requested_at":          item.RequestedAt.Format("2006-01-02"),
				})
			}

			return encodeResult(map[string]any{"approval_requests": rows})
		},
	)
}

// AskUserInputOption describes one selectable option inside an AskUserInputTool field.
type AskUserInputOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
	Hint  string `json:"hint,omitempty"`
}

// AskUserInputField describes one interactive form field inside AskUserInputTool.
type AskUserInputField struct {
	Name         string               `json:"name" description:"Machine field key matching the target tool argument."`
	Label        string               `json:"label" description:"Clear human-readable label."`
	Type         string               `json:"type" ai:"enum=text|currency|number|date|select|radio|multiselect|textarea"`
	Required     *bool                `json:"required,omitempty" description:"True for required inputs, false for optional inputs."`
	Placeholder  string               `json:"placeholder,omitempty"`
	Hint         string               `json:"hint,omitempty"`
	DefaultValue string               `json:"default_value,omitempty"`
	Options      []AskUserInputOption `json:"options,omitempty" description:"Required for select, radio, and multiselect fields."`
}

// AskUserInputArgs defines JSON schema inputs for AskUserInputTool.
type AskUserInputArgs struct {
	Title       string              `json:"title" description:"Concise form heading shown on the card."`
	Description string              `json:"description,omitempty" description:"Optional brief context, such as matched farm and agreement."`
	SubmitLabel string              `json:"submit_label,omitempty" description:"Action button label, e.g. Review funding request or Prepare expense."`
	Fields      []AskUserInputField `json:"fields" ai:"min_len=1"`
}

// NewAskUserInputTool constructs AskUserInputTool matching App\Ai\Tools\AskUserInputTool.
func NewAskUserInputTool(tc Context) ai.FunctionTool[AskUserInputArgs] {
	return ai.Function("AskUserInputTool",
		"Display an interactive rich form card (radio cards, select menus, multi-select pills, currency, number, date, or text fields) to collect missing required details from the user before executing a task.",
		func(ctx context.Context, in AskUserInputArgs) (string, error) {
			title := strings.TrimSpace(in.Title)
			if title == "" {
				title = "Provide required details"
			}
			description := strPtrIfNonEmpty(in.Description)
			submitLabel := strings.TrimSpace(in.SubmitLabel)
			if submitLabel == "" {
				submitLabel = "Continue"
			}

			fields := make([]map[string]any, 0, len(in.Fields))
			for _, rawField := range in.Fields {
				name := strings.TrimSpace(rawField.Name)
				label := strings.TrimSpace(rawField.Label)
				if name == "" || label == "" {
					continue
				}

				fieldType := rawField.Type
				if !slices.Contains(allowedAskInputTypes, fieldType) {
					fieldType = "text"
				}

				required := true
				if rawField.Required != nil {
					required = *rawField.Required
				}

				field := map[string]any{
					"name":     name,
					"label":    label,
					"type":     fieldType,
					"required": required,
				}
				if p := strings.TrimSpace(rawField.Placeholder); p != "" {
					field["placeholder"] = p
				}
				if h := strings.TrimSpace(rawField.Hint); h != "" {
					field["hint"] = h
				}
				if d := strings.TrimSpace(rawField.DefaultValue); d != "" {
					field["default_value"] = d
				}

				var opts []map[string]any
				for _, rawOpt := range rawField.Options {
					optVal := strings.TrimSpace(rawOpt.Value)
					optLabel := strings.TrimSpace(rawOpt.Label)
					if optVal == "" || optLabel == "" {
						continue
					}
					opt := map[string]any{"value": optVal, "label": optLabel}
					if h := strings.TrimSpace(rawOpt.Hint); h != "" {
						opt["hint"] = h
					}
					opts = append(opts, opt)
				}
				if len(opts) > 0 {
					field["options"] = opts
				}

				fields = append(fields, field)
			}

			currency, _ := finance.ResolveTeamFinanceCurrency(ctx, tc.Team)
			if currency == "" {
				currency = finance.DefaultFinanceCurrency
			}

			return encodeResult(map[string]any{
				"ui_type":             "input_form",
				"awaiting_user_input": true,
				"title":               title,
				"description":         description,
				"submit_label":        submitLabel,
				"currency":            currency,
				"fields":              fields,
			})
		},
	)
}
