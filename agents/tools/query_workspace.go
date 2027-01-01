package tools

import (
	"context"
	"encoding/json"
	"encoding/json/jsontext"
	"fmt"
	"slices"
	"sort"
	"strings"

	"go.laravel.com/ai"
	"go.laravel.com/model"

	"app/actions/farmops"
	"app/actions/finance"
	"app/actions/harvests"
	"app/actions/health"
	"app/actions/inventory"
	"app/actions/investors"
	"app/actions/notifications"
	"app/actions/teams"
	"app/enums"
	"app/middleware"
	"app/models"
	"app/support"
)

// QueryDef describes one allowed read-only workspace resource in QueryWorkspaceTool.
type QueryDef struct {
	Resource  string
	Route     string
	Abilities []string
	Sections  []string
	Domains   []string
}

var querySnapshotSections = map[string][]string{
	"dashboard":          {"latestActivities", "upcomingTasks"},
	"farms":              {"latestPlanChanges"},
	"farm":               {"recentLogs", "recentActivities", "openTasks", "healthEvents"},
	"production_cycle":   {"logs", "inventoryMovements", "planChanges"},
	"whatsapp_intake":    {"pendingIntakes"},
	"inventory":          {"movements"},
	"health":             {"events"},
	"finance":            {"recentExpenses", "recentTransfers"},
	"expenses":           {"activities"},
	"external_transfers": {"expenses"},
	"harvests":           {"harvestRecords", "saleRecords", "distributionRecords"},
	"investor_portal":    {"agreements"},
}

var querySourceSearchSections = map[string]string{
	"field_diary":        "latestActivities",
	"tasks":              "upcomingTasks",
	"expenses":           "expenses",
	"external_transfers": "externalTransfers",
}

var reportArtifactTypeByResource = map[string]string{
	"activity_exports":     "activity_log_xlsx",
	"budget_exports":       "budget_variance_xlsx",
	"harvest_exports":      "harvest_xlsx",
	"sales_exports":        "sales_xlsx",
	"distribution_exports": "distribution_xlsx",
	"investor_statements":  "investor_statement_pdf",
}

var reportDownloadPrefixByResource = map[string]string{
	"activity_exports":     "/field-diary/exports/",
	"harvest_exports":      "/harvests/exports/",
	"sales_exports":        "/harvests/sales/exports/",
	"distribution_exports": "/harvests/distributions/exports/",
}

// DefaultQueryDefinitions returns the full allowlisted workspace query catalog mirroring WorkspaceToolCatalog::Queries.
func DefaultQueryDefinitions() []QueryDef {
	return []QueryDef{
		{
			Resource: "dashboard", Route: "dashboard", Abilities: []string{"viewFieldWork"},
			Sections: []string{"stats", "farmHighlights", "alerts", "latestActivities", "upcomingTasks", "financeSummary", "harvestSummary"},
			Domains:  []string{"general", "field_work", "finance", "harvests", "health", "inventory", "investors", "approvals", "reports"},
		},
		{
			Resource: "onboarding", Route: "onboarding.index", Abilities: []string{"manageFarmOperations"},
			Sections: []string{"templates", "investorMode", "options", "currency"},
			Domains:  []string{"field_work", "general"},
		},
		{
			Resource: "farms", Route: "farms.index", Abilities: []string{"viewFarmOperations"},
			Sections: []string{"stats", "farms", "commodities", "latestPlanChanges", "options"},
			Domains:  []string{"field_work"},
		},
		{
			Resource: "farm", Route: "farms.show", Abilities: []string{"viewFieldWork"},
			Sections: []string{"farm", "cycles", "recentLogs", "recentActivities", "openTasks", "healthEvents", "inventoryItems", "commodities", "financeSummary", "options"},
			Domains:  []string{"field_work"},
		},
		{
			Resource: "production_cycle", Route: "farms.production-cycles.show", Abilities: []string{"viewFieldWork"},
			Sections: []string{"farm", "cycle", "telemetry", "profitability", "calculators", "logs", "healthEvents", "activeWithdrawals", "inventoryMovements", "inventoryItems", "siblingCycles", "planChanges", "options"},
			Domains:  []string{"field_work", "health", "inventory", "harvests"},
		},
		{
			Resource: "field_diary", Route: "field-diary.index", Abilities: []string{"viewFieldWork"},
			Sections: []string{"latestActivities", "farms", "commodities", "options", "currency"},
			Domains:  []string{"field_work"},
		},
		{
			Resource: "tasks", Route: "farm-tasks.index", Abilities: []string{"viewFieldWork"},
			Sections: []string{"upcomingTasks", "assignees", "farms", "options"},
			Domains:  []string{"field_work"},
		},
		{
			Resource: "whatsapp_intake", Route: "whatsapp-intakes.index", Abilities: []string{"viewFarmOperations"},
			Sections: []string{"pendingIntakes", "farms", "commodities", "options"},
			Domains:  []string{"field_work"},
		},
		{
			Resource: "inventory", Route: "inventory.index", Abilities: []string{"viewFieldWork"},
			Sections: []string{"items", "movements", "summary", "options", "currency"},
			Domains:  []string{"inventory", "field_work"},
		},
		{
			Resource: "health", Route: "health.index", Abilities: []string{"viewFieldWork"},
			Sections: []string{"events", "activeWithdrawals", "summary", "options", "currency"},
			Domains:  []string{"health", "field_work"},
		},
		{
			Resource: "finance", Route: "finance.index", Abilities: []string{"viewFinance"},
			Sections: []string{"summary", "variance", "carryForward", "recentExpenses", "recentTransfers", "currency"},
			Domains:  []string{"finance"},
		},
		{
			Resource: "budgets", Route: "finance.budgets.index", Abilities: []string{"viewFinance"},
			Sections: []string{"budgets", "categories", "options", "currency"},
			Domains:  []string{"finance"},
		},
		{
			Resource: "expenses", Route: "finance.expenses.index", Abilities: []string{"viewFinance"},
			Sections: []string{"expenses", "variance", "categories", "budgets", "budgetLines", "fundingPhases", "activities", "options", "currency"},
			Domains:  []string{"finance"},
		},
		{
			Resource: "funding_phases", Route: "finance.funding-phases.index", Abilities: []string{"viewFinance"},
			Sections: []string{"fundingPhases", "carryForward", "budgets", "investorAgreements", "options", "currency"},
			Domains:  []string{"finance", "investors"},
		},
		{
			Resource: "external_transfers", Route: "finance.external-transfers.index", Abilities: []string{"viewFinance"},
			Sections: []string{"externalTransfers", "options", "currency"},
			Domains:  []string{"finance"},
		},
		{
			Resource: "harvests", Route: "harvests.index", Abilities: []string{"viewFarmOperations", "viewFinance"},
			Sections: []string{"summary", "harvestRecords", "saleRecords", "distributionRecords", "activeWithdrawals", "commodities", "options", "currency"},
			Domains:  []string{"harvests", "finance"},
		},
		{
			Resource: "investors", Route: "investors.index", Abilities: []string{"viewInvestorAgreements"},
			Sections: []string{"agreements", "investors", "approvalSettings", "summary", "categories", "options"},
			Domains:  []string{"investors", "approvals"},
		},
		{
			Resource: "investor_portal", Route: "investor-portal.index", Abilities: []string{"viewInvestorPortal"},
			Sections: []string{"agreements", "options"},
			Domains:  []string{"investors", "approvals"},
		},
		{
			Resource: "approvals", Route: "investors.approvals.index", Abilities: []string{"viewApprovalRequests"},
			Sections: []string{"approvalRequests", "counts", "options"},
			Domains:  []string{"approvals", "investors"},
		},
		{
			Resource: "summaries", Route: "ai-summaries.index", Abilities: []string{"manageFarmOperations", "manageInvestorAgreements"},
			Sections: []string{"summaries", "farms", "agreements", "intakes", "aiSummariesEnabled"},
			Domains:  []string{"reports", "investors", "field_work"},
		},
		{
			Resource: "activity_exports", Route: "activity-exports.index", Abilities: []string{"manageFarmOperations"},
			Sections: []string{"exports", "farms", "units", "commodities", "phases"},
			Domains:  []string{"reports", "field_work"},
		},
		{
			Resource: "budget_exports", Route: "finance.budget-exports.index", Abilities: []string{"manageFinance"},
			Sections: []string{"exports", "budget"},
			Domains:  []string{"reports", "finance"},
		},
		{
			Resource: "harvest_exports", Route: "harvests.exports.index", Abilities: []string{"manageHarvests"},
			Sections: []string{"exports"},
			Domains:  []string{"reports", "harvests"},
		},
		{
			Resource: "sales_exports", Route: "harvests.sales.exports.index", Abilities: []string{"manageFinance"},
			Sections: []string{"exports"},
			Domains:  []string{"reports", "harvests", "finance"},
		},
		{
			Resource: "distribution_exports", Route: "harvests.distributions.exports.index", Abilities: []string{"manageFinance"},
			Sections: []string{"exports"},
			Domains:  []string{"reports", "harvests", "finance"},
		},
		{
			Resource: "investor_statements", Route: "investor-statements.index", Abilities: []string{"viewInvestorPortal"},
			Sections: []string{"statements", "agreement"},
			Domains:  []string{"reports", "investors"},
		},
		{
			Resource: "workspace_team", Route: "teams.edit", Abilities: []string{"view"},
			Sections: []string{"team", "members", "plan", "canAddMember", "usedSeatCount", "investorMode", "dailyRemindersEnabled", "availableRoles"},
			Domains:  []string{"general"},
		},
		{
			Resource: "notifications", Route: "notifications.index", Abilities: []string{"view"},
			Sections: []string{"notifications", "filter"},
			Domains:  []string{"general"},
		},
		{
			Resource: "notification_preferences", Route: "settings.notifications.edit", Abilities: []string{"view"},
			Sections: []string{"financeEmailEnabled", "operationsEmailEnabled", "hasVerifiedEmail"},
			Domains:  []string{"general"},
		},
	}
}

// NewQueryWorkspaceTool builds QueryWorkspaceTool restricted strictly to the authorized query map.
func NewQueryWorkspaceTool(tc Context, queries map[string]QueryDef) ai.DynamicTool {
	keys := make([]string, 0, len(queries))
	for k := range queries {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	resourceDescs := make([]string, 0, len(keys))
	for _, k := range keys {
		def := queries[k]
		resourceDescs = append(resourceDescs, fmt.Sprintf("%s (%s)", k, strings.Join(def.Sections, ", ")))
	}

	description := "Read current records, totals, report status and form choices from the workspace. Available resources and sections: " +
		strings.Join(resourceDescs, "; ") +
		". Use section and search for a narrower result. Browse reports and notifications by page. The notifications filter supports unread. Follow next_page when present. Counts in total_in_snapshot describe the web page sample only."

	schema := buildToolSchemaFromMap("QueryWorkspaceTool", description, map[string]any{
		"resource":              map[string]any{"type": "string", "enum": keys},
		"section":               map[string]any{"type": "string", "description": "Optional section from the selected resource."},
		"farm_id":               map[string]any{"type": "integer", "description": "Required for farm and production_cycle."},
		"production_cycle_id":   map[string]any{"type": "integer", "description": "Required for production_cycle."},
		"budget_id":             map[string]any{"type": "integer", "description": "Required for budget_exports."},
		"investor_agreement_id": map[string]any{"type": "integer", "description": "Required for investor_statements."},
		"task":                  map[string]any{"type": "integer", "description": "Include a specific task by ID on the tasks resource."},
		"filter":                map[string]any{"type": "string", "enum": []string{"all", "unread"}, "description": "Inbox filter for notifications."},
		"search":                map[string]any{"type": "string", "description": "Search records by name or other displayed text."},
		"page":                  map[string]any{"type": "integer", "minimum": 1},
		"limit":                 map[string]any{"type": "integer", "minimum": 1, "maximum": 20, "description": "Number of items per page where supported."},
	}, []string{"resource"})

	return ai.Dynamic("QueryWorkspaceTool", description, schema, func(ctx context.Context, rawArgs jsontext.Value) (any, error) {
		var args map[string]any
		if len(rawArgs) > 0 {
			if err := json.Unmarshal([]byte(rawArgs), &args); err != nil {
				return safeMapError("Invalid query parameters."), nil
			}
		}
		if args == nil {
			args = map[string]any{}
		}

		resource, _ := args["resource"].(string)
		def, exists := queries[resource]
		if !exists {
			return safeMapError("You do not have access to this workspace resource."), nil
		}

		belongs, err := userOwnsTeamScope(ctx, tc.User, tc.Team)
		if err != nil {
			tc.logToolError(ctx, "QueryWorkspaceTool", "team_scope", err)
			return safeMapError("You do not have access to this workspace resource."), nil
		}
		if !belongs {
			return safeMapError("You do not have access to this workspace resource."), nil
		}

		allowed, err := tc.allowsAny(ctx, def.Abilities)
		if err != nil {
			tc.logToolError(ctx, "QueryWorkspaceTool", "authorize:"+resource, err)
			return safeMapError("You do not have access to this workspace resource."), nil
		}
		if !allowed {
			return safeMapError("You do not have access to this workspace resource."), nil
		}

		sections := slices.Clone(def.Sections)
		if rawSec, ok := args["section"].(string); ok && strings.TrimSpace(rawSec) != "" {
			sec := strings.TrimSpace(rawSec)
			if !slices.Contains(def.Sections, sec) {
				return map[string]any{
					"error":    "That section is unavailable for this resource.",
					"sections": def.Sections,
				}, nil
			}
			sections = []string{sec}
		}

		page := clampInt(asInt(args["page"], 1), 1, 10000)
		limit := clampInt(asInt(args["limit"], 10), 1, 20)
		search := ""
		if s, ok := args["search"].(string); ok {
			search = limitRunes(strings.TrimSpace(s), 150)
		}

		res, err := executeWorkspaceQuery(ctx, tc, resource, def, args, sections, page, limit, search)
		if err != nil {
			tc.logToolError(ctx, "QueryWorkspaceTool", "query:"+resource, err)
			return safeMapError("Unable to complete that action right now. Please try again."), nil
		}
		return res, nil
	})
}

func executeWorkspaceQuery(
	ctx context.Context,
	tc Context,
	resource string,
	def QueryDef,
	args map[string]any,
	sections []string,
	page, limit int,
	search string,
) (map[string]any, error) {
	farmID, _ := parsePositiveRecordID(args["farm_id"])
	cycleID, _ := parsePositiveRecordID(args["production_cycle_id"])
	budgetID, _ := parsePositiveRecordID(args["budget_id"])
	agreementID, _ := parsePositiveRecordID(args["investor_agreement_id"])
	taskID, _ := parsePositiveRecordID(args["task"])
	filter, _ := args["filter"].(string)

	var (
		rawData    map[string]any
		summaryPDF string
		urlPath    string
		err        error
	)

	switch resource {
	case "dashboard":
		urlPath = middleware.TeamPath(tc.Team.Slug, "/dashboard")
		rawData, err = buildQueryDashboardData(ctx, tc)
		if err != nil {
			return nil, err
		}
		return formatQueryResult(urlPath, resource, rawData, sections, search, page, limit, summaryPDF), nil

	case "onboarding":
		urlPath = middleware.TeamPath(tc.Team.Slug, "/onboarding")
		cur, err := finance.ResolveTeamFinanceCurrency(ctx, tc.Team)
		if err != nil {
			return nil, err
		}
		invMode, err := teams.ResolveInvestorMode(ctx, &tc.Team)
		if err != nil {
			return nil, err
		}
		rawData = map[string]any{
			"templates":    support.AllFarmTemplates(),
			"investorMode": invMode,
			"currency":     cur,
			"options": map[string]any{
				"farmTypes": enums.FarmTypeOptions(),
				"unitTypes": enums.ProductionUnitTypeOptions(),
			},
		}

	case "farms":
		urlPath = middleware.TeamPath(tc.Team.Slug, "/farms")
		farms, err := model.Query[models.Farm]().WhereEq("team_id", tc.Team.ID).OrderBy("name").Get(ctx)
		if err != nil {
			return nil, err
		}
		commodities, err := model.Query[models.Commodity]().WhereEq("team_id", tc.Team.ID).OrderBy("name").Get(ctx)
		if err != nil {
			return nil, err
		}
		planChanges, err := model.Query[models.ProductionPlanChange]().WhereEq("team_id", tc.Team.ID).OrderByDesc("id").Limit(10).Get(ctx)
		if err != nil {
			return nil, err
		}
		rawData = map[string]any{
			"stats": map[string]any{
				"farmCount":      len(farms),
				"commodityCount": len(commodities),
			},
			"farms":             farms,
			"commodities":       commodities,
			"latestPlanChanges": planChanges,
			"options":           map[string]any{"farmTypes": enums.FarmTypeOptions()},
		}

	case "farm":
		if farmID <= 0 {
			return safeMapError("A valid farm_id is required."), nil
		}
		farm, found, err := teamModelByID[models.Farm](ctx, tc.Team.ID, farmID)
		if err != nil {
			return nil, err
		}
		if !found {
			return safeMapError("The record is unavailable or you do not have permission."), nil
		}
		urlPath = middleware.TeamPath(tc.Team.Slug, fmt.Sprintf("/farms/%d", farm.ID))
		cycles, err := model.Query[models.ProductionCycle]().WhereEq("team_id", tc.Team.ID).WhereEq("farm_id", farm.ID).OrderByDesc("id").Get(ctx)
		if err != nil {
			return nil, err
		}
		logs, err := model.Query[models.ProductionLog]().WhereEq("team_id", tc.Team.ID).WhereEq("farm_id", farm.ID).OrderByDesc("log_date").Limit(15).Get(ctx)
		if err != nil {
			return nil, err
		}
		acts, err := model.Query[models.FarmActivity]().WhereEq("team_id", tc.Team.ID).WhereEq("farm_id", farm.ID).OrderByDesc("activity_date").Limit(15).Get(ctx)
		if err != nil {
			return nil, err
		}
		tasks, err := model.Query[models.FarmTask]().WhereEq("team_id", tc.Team.ID).WhereEq("farm_id", farm.ID).OrderBy("due_on").Limit(15).Get(ctx)
		if err != nil {
			return nil, err
		}
		events, err := model.Query[models.HealthEvent]().WhereEq("team_id", tc.Team.ID).WhereEq("farm_id", farm.ID).OrderByDesc("scheduled_on").Limit(15).Get(ctx)
		if err != nil {
			return nil, err
		}
		items, err := model.Query[models.InventoryItem]().WhereEq("team_id", tc.Team.ID).WhereEq("farm_id", farm.ID).OrderBy("name").Get(ctx)
		if err != nil {
			return nil, err
		}
		comms, err := model.Query[models.Commodity]().WhereEq("team_id", tc.Team.ID).OrderBy("name").Get(ctx)
		if err != nil {
			return nil, err
		}
		rawData = map[string]any{
			"farm":             farm,
			"cycles":           cycles,
			"recentLogs":       logs,
			"recentActivities": acts,
			"openTasks":        tasks,
			"healthEvents":     events,
			"inventoryItems":   items,
			"commodities":      comms,
			"financeSummary":   nil,
			"options":          map[string]any{},
		}
		if canFin, _ := tc.allows(ctx, "viewFinance"); canFin {
			rawData["financeSummary"], _ = finance.DashboardSummary(ctx, tc.Team)
		}

	case "production_cycle":
		if farmID <= 0 || cycleID <= 0 {
			return safeMapError("Valid farm_id and production_cycle_id are required."), nil
		}
		farm, farmFound, err := teamModelByID[models.Farm](ctx, tc.Team.ID, farmID)
		if err != nil {
			return nil, err
		}
		if !farmFound {
			return safeMapError("The record is unavailable or you do not have permission."), nil
		}
		cycle, err := model.Query[models.ProductionCycle]().
			WhereEq("team_id", tc.Team.ID).
			WhereEq("farm_id", farm.ID).
			WhereEq("id", cycleID).
			First(ctx)
		if isNotFound(err) {
			return safeMapError("The record is unavailable or you do not have permission."), nil
		}
		if err != nil {
			return nil, err
		}
		urlPath = middleware.TeamPath(tc.Team.Slug, fmt.Sprintf("/farms/%d/production-cycles/%d", farm.ID, cycle.ID))
		summaryPDF = middleware.TeamPath(tc.Team.Slug, fmt.Sprintf("/farms/%d/production-cycles/%d/summary.pdf", farm.ID, cycle.ID))

		telemetry, _ := farmops.CalculateCycleTelemetry(ctx, cycle)
		var profitability any
		if canFin, _ := tc.allows(ctx, "viewFinance"); canFin {
			if p, pErr := farmops.BuildCycleProfitability(ctx, tc.Team, cycle); pErr == nil {
				profitability = p
			}
		}
		logs, _ := model.Query[models.ProductionLog]().WhereEq("team_id", tc.Team.ID).WhereEq("production_cycle_id", cycle.ID).OrderByDesc("log_date").Limit(15).Get(ctx)
		events, _ := model.Query[models.HealthEvent]().WhereEq("team_id", tc.Team.ID).WhereEq("production_cycle_id", cycle.ID).OrderByDesc("scheduled_on").Limit(15).Get(ctx)
		movements, _ := model.Query[models.InventoryMovement]().WhereEq("team_id", tc.Team.ID).WhereEq("production_cycle_id", cycle.ID).OrderByDesc("movement_date").Limit(15).Get(ctx)
		items, _ := model.Query[models.InventoryItem]().WhereEq("team_id", tc.Team.ID).WhereEq("farm_id", farm.ID).OrderBy("name").Get(ctx)
		siblings, _ := model.Query[models.ProductionCycle]().WhereEq("team_id", tc.Team.ID).WhereEq("farm_id", farm.ID).OrderByDesc("id").Get(ctx)
		changes, _ := model.Query[models.ProductionPlanChange]().WhereEq("team_id", tc.Team.ID).WhereEq("production_cycle_id", cycle.ID).OrderByDesc("id").Limit(15).Get(ctx)
		rawData = map[string]any{
			"farm":               farm,
			"cycle":              cycle,
			"telemetry":          telemetry,
			"profitability":      profitability,
			"calculators":        map[string]any{},
			"logs":               logs,
			"healthEvents":       events,
			"activeWithdrawals":  []any{},
			"inventoryMovements": movements,
			"inventoryItems":     items,
			"siblingCycles":      siblings,
			"planChanges":        changes,
			"options":            map[string]any{},
		}

	case "field_diary":
		urlPath = middleware.TeamPath(tc.Team.Slug, "/field-diary")
		q := model.Query[models.FarmActivity]().WhereEq("team_id", tc.Team.ID)
		if search != "" {
			like := "%" + search + "%"
			q = q.Where("description", "like", like)
		}
		acts, err := q.OrderByDesc("activity_date").OrderByDesc("id").Get(ctx)
		if err != nil {
			return nil, err
		}
		farms, _ := model.Query[models.Farm]().WhereEq("team_id", tc.Team.ID).OrderBy("name").Get(ctx)
		comms, _ := model.Query[models.Commodity]().WhereEq("team_id", tc.Team.ID).OrderBy("name").Get(ctx)
		cur, _ := finance.ResolveTeamFinanceCurrency(ctx, tc.Team)
		rawData = map[string]any{
			"latestActivities": acts,
			"farms":            farms,
			"commodities":      comms,
			"currency":         cur,
			"options":          map[string]any{"statuses": enums.FarmActivityStatusOptions()},
		}

	case "tasks":
		urlPath = middleware.TeamPath(tc.Team.Slug, "/tasks")
		q := model.Query[models.FarmTask]().WhereEq("team_id", tc.Team.ID)
		if taskID > 0 {
			q = q.WhereEq("id", taskID)
		}
		if search != "" {
			q = q.Where("title", "like", "%"+search+"%")
		}
		tasks, err := q.OrderBy("due_on").Get(ctx)
		if err != nil {
			return nil, err
		}
		farms, _ := model.Query[models.Farm]().WhereEq("team_id", tc.Team.ID).OrderBy("name").Get(ctx)
		members, _ := model.Query[models.Membership]().With("user").WhereEq("team_id", tc.Team.ID).Get(ctx)
		assignees := make([]map[string]any, 0, len(members))
		for _, m := range members {
			if m.User != nil {
				assignees = append(assignees, map[string]any{"id": m.User.ID, "name": m.User.Name})
			}
		}
		rawData = map[string]any{
			"upcomingTasks": tasks,
			"assignees":     assignees,
			"farms":         farms,
			"options":       map[string]any{"statuses": enums.FarmTaskStatusOptions()},
		}

	case "whatsapp_intake":
		urlPath = middleware.TeamPath(tc.Team.Slug, "/whatsapp-intakes")
		intakes, err := model.Query[models.WhatsappIntake]().
			WhereEq("team_id", tc.Team.ID).
			WhereIn("status", []string{
				enums.WhatsappIntakeStatusPending.String(),
				enums.WhatsappIntakeStatusNeedsClarification.String(),
			}).
			OrderByDesc("id").
			Get(ctx)
		if err != nil {
			return nil, err
		}
		farms, _ := model.Query[models.Farm]().WhereEq("team_id", tc.Team.ID).OrderBy("name").Get(ctx)
		comms, _ := model.Query[models.Commodity]().WhereEq("team_id", tc.Team.ID).OrderBy("name").Get(ctx)
		rawData = map[string]any{
			"pendingIntakes": intakes,
			"farms":          farms,
			"commodities":    comms,
			"options":        map[string]any{},
		}

	case "inventory":
		urlPath = middleware.TeamPath(tc.Team.Slug, "/inventory")
		rawData, err = inventory.BuildPageData(ctx, &tc.Team, &tc.User)
		if err != nil {
			return nil, err
		}

	case "health":
		urlPath = middleware.TeamPath(tc.Team.Slug, "/health")
		rawData, err = health.BuildPageData(ctx, &tc.Team, &tc.User)
		if err != nil {
			return nil, err
		}

	case "finance":
		urlPath = middleware.TeamPath(tc.Team.Slug, "/finance")
		summary, err := finance.DashboardSummary(ctx, tc.Team)
		if err != nil {
			return nil, err
		}
		exps, _ := model.Query[models.Expense]().WhereEq("team_id", tc.Team.ID).OrderByDesc("incurred_on").Limit(10).Get(ctx)
		transfers, _ := model.Query[models.ExternalTransfer]().WhereEq("team_id", tc.Team.ID).OrderByDesc("transferred_on").Limit(10).Get(ctx)
		rawData = map[string]any{
			"summary":         summary,
			"variance":        summary["variance"],
			"carryForward":    summary["carryForward"],
			"recentExpenses":  exps,
			"recentTransfers": transfers,
			"currency":        summary["currency"],
		}

	case "budgets":
		urlPath = middleware.TeamPath(tc.Team.Slug, "/finance/budgets")
		budgets, err := model.Query[models.Budget]().With("lines").WhereEq("team_id", tc.Team.ID).OrderByDesc("id").Get(ctx)
		if err != nil {
			return nil, err
		}
		cats, _ := model.Query[models.ExpenseCategory]().WhereEq("team_id", tc.Team.ID).OrderBy("name").Get(ctx)
		cur, _ := finance.ResolveTeamFinanceCurrency(ctx, tc.Team)
		rawData = map[string]any{
			"budgets":    budgets,
			"categories": cats,
			"currency":   cur,
			"options":    map[string]any{"statuses": enums.BudgetStatusOptions()},
		}

	case "expenses":
		urlPath = middleware.TeamPath(tc.Team.Slug, "/finance/expenses")
		expQ := model.Query[models.Expense]().WhereEq("team_id", tc.Team.ID)
		if search != "" {
			expQ = expQ.Where("description", "like", "%"+search+"%")
		}
		exps, err := expQ.OrderByDesc("incurred_on").OrderByDesc("id").Get(ctx)
		if err != nil {
			return nil, err
		}
		variance, _ := finance.CalculateBudgetVariance(ctx, tc.Team, nil, nil)
		cats, _ := model.Query[models.ExpenseCategory]().WhereEq("team_id", tc.Team.ID).OrderBy("name").Get(ctx)
		budgets, _ := model.Query[models.Budget]().WhereEq("team_id", tc.Team.ID).OrderByDesc("id").Get(ctx)
		lines, _ := model.Query[models.BudgetLine]().WhereEq("team_id", tc.Team.ID).OrderBy("id").Get(ctx)
		phases, _ := model.Query[models.FundingPhase]().WhereEq("team_id", tc.Team.ID).OrderByDesc("id").Get(ctx)
		acts, _ := model.Query[models.FarmActivity]().WhereEq("team_id", tc.Team.ID).OrderByDesc("activity_date").Limit(15).Get(ctx)
		cur, _ := finance.ResolveTeamFinanceCurrency(ctx, tc.Team)
		rawData = map[string]any{
			"expenses":      exps,
			"variance":      variance,
			"categories":    cats,
			"budgets":       budgets,
			"budgetLines":   lines,
			"fundingPhases": phases,
			"activities":    acts,
			"currency":      cur,
			"options":       map[string]any{"statuses": enums.ExpenseStatusOptions()},
		}

	case "funding_phases":
		urlPath = middleware.TeamPath(tc.Team.Slug, "/finance/funding-phases")
		phases, err := model.Query[models.FundingPhase]().WhereEq("team_id", tc.Team.ID).OrderByDesc("id").Get(ctx)
		if err != nil {
			return nil, err
		}
		cf, _ := finance.CalculateCarryForwardBalance(ctx, tc.Team, nil, nil)
		budgets, _ := model.Query[models.Budget]().WhereEq("team_id", tc.Team.ID).OrderByDesc("id").Get(ctx)
		ags, _ := model.Query[models.InvestorAgreement]().WhereEq("team_id", tc.Team.ID).OrderByDesc("id").Get(ctx)
		cur, _ := finance.ResolveTeamFinanceCurrency(ctx, tc.Team)
		rawData = map[string]any{
			"fundingPhases":      phases,
			"carryForward":       cf,
			"budgets":            budgets,
			"investorAgreements": ags,
			"currency":           cur,
			"options":            map[string]any{"statuses": enums.FundingPhaseStatusOptions()},
		}

	case "external_transfers":
		urlPath = middleware.TeamPath(tc.Team.Slug, "/finance/external-transfers")
		q := model.Query[models.ExternalTransfer]().WhereEq("team_id", tc.Team.ID)
		if search != "" {
			q = q.Where("reference", "like", "%"+search+"%")
		}
		transfers, err := q.OrderByDesc("transferred_on").OrderByDesc("id").Get(ctx)
		if err != nil {
			return nil, err
		}
		cur, _ := finance.ResolveTeamFinanceCurrency(ctx, tc.Team)
		rawData = map[string]any{
			"externalTransfers": transfers,
			"currency":          cur,
			"options":           map[string]any{"directions": enums.ExternalTransferDirectionOptions(), "statuses": enums.ExternalTransferStatusOptions()},
		}

	case "harvests":
		urlPath = middleware.TeamPath(tc.Team.Slug, "/harvests")
		rawData, err = harvests.BuildDashboardPageData(ctx, tc.Team, tc.User)
		if err != nil {
			return nil, err
		}

	case "investors":
		urlPath = middleware.TeamPath(tc.Team.Slug, "/investors")
		rawData, err = investors.BuildInvestorsPageData(ctx, tc.Team, tc.User)
		if err != nil {
			return nil, err
		}

	case "investor_portal":
		urlPath = middleware.TeamPath(tc.Team.Slug, "/investor-portal")
		rawData, err = investors.BuildPortalPageData(ctx, tc.Team, tc.User)
		if err != nil {
			return nil, err
		}

	case "approvals":
		urlPath = middleware.TeamPath(tc.Team.Slug, "/investors/approvals")
		rawData, err = investors.BuildApprovalsPageData(ctx, tc.Team, tc.User)
		if err != nil {
			return nil, err
		}

	case "summaries":
		urlPath = middleware.TeamPath(tc.Team.Slug, "/ai-summaries")
		canOps, _ := tc.allows(ctx, "manageFarmOperations")
		canInv, _ := tc.allows(ctx, "manageInvestorAgreements")
		sq := model.Query[models.AiSummary]().WhereEq("team_id", tc.Team.ID)
		if !canOps {
			sq = sq.WhereEq("type", "investor_progress")
		}
		if !canInv {
			sq = sq.Where("type", "!=", "investor_progress")
		}
		summaries, err := sq.OrderByDesc("id").Get(ctx)
		if err != nil {
			return nil, err
		}
		farms, _ := model.Query[models.Farm]().WhereEq("team_id", tc.Team.ID).OrderBy("name").Get(ctx)
		ags, _ := model.Query[models.InvestorAgreement]().WhereEq("team_id", tc.Team.ID).OrderBy("title").Get(ctx)
		intakes, _ := model.Query[models.WhatsappIntake]().WhereEq("team_id", tc.Team.ID).OrderByDesc("id").Limit(20).Get(ctx)
		plan, _ := teams.ResolveWorkspacePlan(ctx, &tc.Team)
		rawData = map[string]any{
			"summaries":          summaries,
			"farms":              farms,
			"agreements":         ags,
			"intakes":            intakes,
			"aiSummariesEnabled": plan.AllowsAiSummaries(),
		}

	case "activity_exports", "budget_exports", "harvest_exports", "sales_exports", "distribution_exports", "investor_statements":
		artType := reportArtifactTypeByResource[resource]
		aq := model.Query[models.ReportArtifact]().WhereEq("team_id", tc.Team.ID).WhereEq("type", artType)
		extra := map[string]any{}

		switch resource {
		case "budget_exports":
			if budgetID <= 0 {
				return safeMapError("A valid budget_id is required."), nil
			}
			budget, found, err := teamModelByID[models.Budget](ctx, tc.Team.ID, budgetID)
			if err != nil || !found {
				return safeMapError("The record is unavailable or you do not have permission."), nil
			}
			urlPath = middleware.TeamPath(tc.Team.Slug, fmt.Sprintf("/finance/budgets/%d/exports", budget.ID))
			extra["budget"] = budget
			aq = aq.WhereEq("farm_id", budget.FarmID)

		case "investor_statements":
			if agreementID <= 0 {
				return safeMapError("A valid investor_agreement_id is required."), nil
			}
			ag, found, err := teamModelByID[models.InvestorAgreement](ctx, tc.Team.ID, agreementID)
			if err != nil || !found {
				return safeMapError("The record is unavailable or you do not have permission."), nil
			}
			canManageAg, _ := tc.allows(ctx, "viewInvestorAgreements")
			role, _ := teamRole(ctx, &tc.User, tc.Team.ID)
			if (!canManageAg || role == enums.TeamRoleInvestor) && ag.InvestorID != tc.User.ID {
				return safeMapError("The record is unavailable or you do not have permission."), nil
			}
			urlPath = middleware.TeamPath(tc.Team.Slug, fmt.Sprintf("/investor-portal/agreements/%d/statements", ag.ID))
			extra["agreement"] = ag
			aq = aq.WhereEq("investor_agreement_id", ag.ID)

		case "activity_exports":
			urlPath = middleware.TeamPath(tc.Team.Slug, "/field-diary/exports")
			farms, _ := model.Query[models.Farm]().WhereEq("team_id", tc.Team.ID).OrderBy("name").Get(ctx)
			units, _ := model.Query[models.ProductionUnit]().WhereEq("team_id", tc.Team.ID).OrderBy("name").Get(ctx)
			comms, _ := model.Query[models.Commodity]().WhereEq("team_id", tc.Team.ID).OrderBy("name").Get(ctx)
			phases, _ := model.Query[models.FundingPhase]().WhereEq("team_id", tc.Team.ID).OrderByDesc("id").Get(ctx)
			extra["farms"] = farms
			extra["units"] = units
			extra["commodities"] = comms
			extra["phases"] = phases

		case "harvest_exports":
			urlPath = middleware.TeamPath(tc.Team.Slug, "/harvests/exports")
		case "sales_exports":
			urlPath = middleware.TeamPath(tc.Team.Slug, "/harvests/sales/exports")
		case "distribution_exports":
			urlPath = middleware.TeamPath(tc.Team.Slug, "/harvests/distributions/exports")
		}

		artifacts, err := aq.OrderByDesc("id").Get(ctx)
		if err != nil {
			return nil, err
		}
		if search != "" {
			return map[string]any{
				"error":   "Search is unavailable for exports. Browse its pages to find the record.",
				"section": "exports",
			}, nil
		}

		expRows := make([]map[string]any, 0, len(artifacts))
		for _, a := range artifacts {
			row := map[string]any{
				"id":           a.ID,
				"type":         a.Type,
				"status":       a.Status,
				"period_start": a.PeriodStart.String(),
				"period_end":   a.PeriodEnd.String(),
				"generated_at": a.GeneratedAt,
			}
			if a.Status == "ready" {
				switch resource {
				case "budget_exports":
					row["download_url"] = middleware.TeamPath(tc.Team.Slug, fmt.Sprintf("/finance/budgets/%d/exports/%d/download", budgetID, a.ID))
				case "investor_statements":
					row["download_url"] = middleware.TeamPath(tc.Team.Slug, fmt.Sprintf("/investor-portal/agreements/%d/statements/%d/download", agreementID, a.ID))
				default:
					if prefix, ok := reportDownloadPrefixByResource[resource]; ok {
						row["download_url"] = middleware.TeamPath(tc.Team.Slug, fmt.Sprintf("%s%d/download", prefix, a.ID))
					}
				}
			}
			expRows = append(expRows, row)
		}

		key := "exports"
		if resource == "investor_statements" {
			key = "statements"
		}
		rawData = map[string]any{key: expRows}
		for k, v := range extra {
			rawData[k] = v
		}

	case "workspace_team":
		urlPath = "/settings/teams/" + tc.Team.Slug
		members, err := model.Query[models.Membership]().With("user").WhereEq("team_id", tc.Team.ID).OrderBy("id").Get(ctx)
		if err != nil {
			return nil, err
		}
		memberRows := make([]map[string]any, 0, len(members))
		for _, m := range members {
			row := map[string]any{"id": m.UserID, "role": m.Role}
			if m.User != nil {
				row["name"] = m.User.Name
				row["email"] = m.User.Email
			}
			memberRows = append(memberRows, row)
		}
		plan, _ := teams.ResolveWorkspacePlan(ctx, &tc.Team)
		usedSeats, _ := teams.UsedSeatCount(ctx, &tc.Team)
		canAdd, _ := teams.CanAddMember(ctx, &tc.Team)
		invMode, _ := teams.ResolveInvestorMode(ctx, &tc.Team)
		rawData = map[string]any{
			"team":           map[string]any{"id": tc.Team.ID, "name": tc.Team.Name, "slug": tc.Team.Slug, "is_personal": tc.Team.IsPersonal},
			"members":        memberRows,
			"plan":           plan.Summary(),
			"canAddMember":   canAdd,
			"usedSeatCount":  usedSeats,
			"investorMode":   invMode,
			"availableRoles": enums.TeamRoleAssignable(),
		}
		if slices.Contains(def.Sections, "invitations") {
			invs, _ := model.Query[models.TeamInvitation]().WhereEq("team_id", tc.Team.ID).WhereNull("accepted_at").OrderByDesc("id").Get(ctx)
			invRows := make([]map[string]any, 0, len(invs))
			for _, inv := range invs {
				invRows = append(invRows, map[string]any{
					"code":  inv.Code,
					"email": inv.Email,
					"phone": inv.Phone,
					"role":  inv.Role,
				})
			}
			rawData["invitations"] = invRows
		}

	case "notifications":
		urlPath = middleware.TeamPath(tc.Team.Slug, "/notifications")
		inboxQ, err := notifications.Inbox(ctx, tc.Team, tc.User)
		if err != nil {
			return nil, err
		}
		if filter == "unread" {
			inboxQ = inboxQ.WhereNull("read_at")
		}
		rows, err := inboxQ.OrderByDesc("id").Get(ctx)
		if err != nil {
			return nil, err
		}
		presented, _ := notifications.Present(ctx, tc.Team, rows)
		rawData = map[string]any{
			"notifications": presented,
			"filter":        filter,
		}

	case "notification_preferences":
		urlPath = "/settings/notifications"
		finEnabled := true
		if tc.User.FinanceEmailEnabled != nil {
			finEnabled = *tc.User.FinanceEmailEnabled
		}
		opsEnabled := true
		if tc.User.OperationsEmailEnabled != nil {
			opsEnabled = *tc.User.OperationsEmailEnabled
		}
		rawData = map[string]any{
			"financeEmailEnabled":    finEnabled,
			"operationsEmailEnabled": opsEnabled,
			"hasVerifiedEmail":       tc.User.HasVerifiedEmail(),
		}
	}

	return formatQueryResult(urlPath, resource, rawData, sections, search, page, limit, summaryPDF), nil
}

func buildQueryDashboardData(ctx context.Context, tc Context) (map[string]any, error) {
	farms, _ := model.Query[models.Farm]().WhereEq("team_id", tc.Team.ID).OrderBy("name").Get(ctx)
	acts, _ := model.Query[models.FarmActivity]().WhereEq("team_id", tc.Team.ID).OrderByDesc("activity_date").Limit(10).Get(ctx)
	tasks, _ := model.Query[models.FarmTask]().WhereEq("team_id", tc.Team.ID).
		WhereIn("status", []string{
			enums.FarmTaskStatusPlanned.String(),
			enums.FarmTaskStatusInProgress.String(),
			enums.FarmTaskStatusDelayed.String(),
			enums.FarmTaskStatusBlocked.String(),
		}).OrderBy("due_on").Limit(10).Get(ctx)

	var finSummary, harvestSummary any
	if canFin, _ := tc.allows(ctx, "viewFinance"); canFin {
		finSummary, _ = finance.DashboardSummary(ctx, tc.Team)
		harvestSummary, _ = harvests.BuildDashboardSummary(ctx, tc.Team)
	}

	return map[string]any{
		"stats":            map[string]any{"farmCount": len(farms), "openTaskCount": len(tasks)},
		"farmHighlights":   farms,
		"alerts":           map[string]any{},
		"latestActivities": acts,
		"upcomingTasks":    tasks,
		"financeSummary":   finSummary,
		"harvestSummary":   harvestSummary,
	}, nil
}

func formatQueryResult(
	urlPath, resource string,
	rawData map[string]any,
	sections []string,
	search string,
	page, limit int,
	summaryPDF string,
) map[string]any {
	selected := make(map[string]any, len(sections))
	for _, sec := range sections {
		if val, ok := rawData[sec]; ok {
			selected[sec] = val
		}
	}

	// Normalize through JSON so structs, slices, and maps behave uniformly for stripping, searching, and pagination.
	b, _ := json.Marshal(selected)
	var normalized map[string]any
	_ = json.Unmarshal(b, &normalized)
	if normalized == nil {
		normalized = map[string]any{}
	}

	needle := strings.ToLower(strings.TrimSpace(search))
	snapshotSet := querySnapshotSections[resource]
	pagination := map[string]any{}

	for sec, val := range normalized {
		list, isList := val.([]any)
		if !isList {
			continue
		}

		list = stripSensitiveQueryFields(sec, list)
		if needle != "" {
			if srcSec, ok := querySourceSearchSections[resource]; !ok || srcSec != sec {
				filtered := make([]any, 0, len(list))
				for _, item := range list {
					raw, _ := json.Marshal(item)
					if strings.Contains(strings.ToLower(string(raw)), needle) {
						filtered = append(filtered, item)
					}
				}
				list = filtered
			}
		}

		total := len(list)
		offset := (page - 1) * limit
		var slice []any
		if offset < total {
			end := offset + limit
			if end > total {
				end = total
			}
			slice = list[offset:end]
		} else {
			slice = []any{}
		}
		normalized[sec] = slice

		totalKey := "total"
		if slices.Contains(snapshotSet, sec) {
			totalKey = "total_in_snapshot"
		}
		var nextPage any
		if total > offset+limit {
			nextPage = page + 1
		}
		pagination[sec] = map[string]any{
			"page":      page,
			totalKey:    total,
			"next_page": nextPage,
		}
	}

	out := map[string]any{
		"url":  urlPath,
		"data": normalized,
	}
	if summaryPDF != "" {
		out["summary_pdf"] = summaryPDF
	}
	if len(pagination) > 0 {
		out["pagination"] = pagination
	}
	return out
}

func stripSensitiveQueryFields(section string, list []any) []any {
	var stripKeys []string
	switch section {
	case "approvalRequests":
		stripKeys = []string{"reviewToken", "review_token"}
	case "invitations":
		stripKeys = []string{"phone_url"}
	case "summaries":
		stripKeys = []string{"source_snapshot", "generated_html", "final_html"}
	default:
		return list
	}

	out := make([]any, 0, len(list))
	for _, item := range list {
		if m, ok := item.(map[string]any); ok {
			for _, k := range stripKeys {
				delete(m, k)
			}
			out = append(out, m)
		} else {
			out = append(out, item)
		}
	}
	return out
}

func asInt(v any, fallback int) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	case int64:
		return int(n)
	default:
		return fallback
	}
}

func clampInt(v, minV, maxV int) int {
	if v < minV {
		return minV
	}
	if v > maxV {
		return maxV
	}
	return v
}
