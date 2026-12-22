package feature_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"go.laravel.com/date"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
	"go.laravel.com/webtest"

	healthactions "app/actions/health"
	invactions "app/actions/inventory"
	"app/database/factories"
	"app/enums"
	"app/middleware"
	"app/models"
	"app/tests"
)

type invHealthFixture struct {
	owner    models.User
	operator models.User
	investor models.User
	team     models.Team
	farm     models.Farm
	cycle    models.ProductionCycle
	unit     models.ProductionUnit
}

func invHealthSeedFixture(t *testing.T, client *laraveltest.Client) invHealthFixture {
	t.Helper()

	owner := client.Create(factories.User)
	operator := client.Create(factories.User)
	investor := client.Create(factories.User)
	team := client.Create(factories.Team)

	invHealthAddMember(t, client, team, owner, enums.TeamRoleOwner.String())
	invHealthAddMember(t, client, team, operator, enums.TeamRoleOperator.String())
	invHealthAddMember(t, client, team, investor, enums.TeamRoleInvestor.String())

	if err := model.Update(client.Context(), &owner, map[string]any{"current_team_id": team.ID}); err != nil {
		t.Fatalf("set owner current team: %v", err)
	}
	owner.CurrentTeamID = &team.ID

	farm := client.Create(factories.Farm, func(f *models.Farm) {
		f.TeamID = team.ID
	})
	unit := client.Create(factories.ProductionUnit, func(u *models.ProductionUnit) {
		u.TeamID = team.ID
		u.FarmID = farm.ID
	})
	today := date.Today(client.Context())
	cycle := client.Create(factories.ProductionCycle, func(c *models.ProductionCycle) {
		c.TeamID = team.ID
		c.FarmID = farm.ID
		c.PlannedStartOn = today
		c.ActualStartOn = nil
	})

	return invHealthFixture{
		owner:    owner,
		operator: operator,
		investor: investor,
		team:     team,
		farm:     farm,
		cycle:    cycle,
		unit:     unit,
	}
}

func invHealthAddMember(t *testing.T, client *laraveltest.Client, team models.Team, user models.User, role string) {
	t.Helper()
	membership := models.Membership{
		TeamID: team.ID,
		UserID: user.ID,
		Role:   role,
	}
	if err := model.Create(client.Context(), &membership); err != nil {
		t.Fatalf("create membership: %v", err)
	}
}

func invHealthInertiaGet(t *testing.T, c *laraveltest.Client, path string) *webtest.Response {
	t.Helper()
	verRes := c.GetJSON("/app-version")
	verRes.AssertOK()
	var payload struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal([]byte(verRes.Body), &payload); err != nil {
		t.Fatalf("decode /app-version: %v", err)
	}

	return c.WithHeader("X-Inertia", "true").
		WithHeader("X-Inertia-Version", payload.Version).
		Get(path)
}

func invHealthAssertNoInternalPrefix(t *testing.T, res *webtest.Response) {
	t.Helper()
	if strings.Contains(res.Body, "/_t/") {
		t.Fatalf("response body leaked internal /_t/ prefix: %s", res.Body)
	}
	if loc := res.Header.Get("Location"); strings.Contains(loc, "/_t/") {
		t.Fatalf("Location header leaked internal /_t/ prefix: %s", loc)
	}
}

func invHealthDecodeInertia(t *testing.T, res *webtest.Response) struct {
	Component string         `json:"component"`
	URL       string         `json:"url"`
	Props     map[string]any `json:"props"`
} {
	t.Helper()
	var env struct {
		Component string         `json:"component"`
		URL       string         `json:"url"`
		Props     map[string]any `json:"props"`
	}
	if err := json.Unmarshal([]byte(res.Body), &env); err != nil {
		t.Fatalf("decode inertia response: %v\nbody=%s", err, res.Body)
	}
	return env
}

func invHealthItoa(id int64) string {
	const digits = "0123456789"
	if id == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for id > 0 {
		i--
		buf[i] = digits[id%10]
		id /= 10
	}
	return string(buf[i:])
}

func TestInventoryItemsAndMovementsWorkflow(t *testing.T) {
	client := tests.New(t)
	fx := invHealthSeedFixture(t, client)
	ctx := client.Context()

	invPath := middleware.TeamPath(fx.team.Slug, "inventory")

	// Direct internal prefix must 404.
	client.ActingAs(&fx.owner).Get("/_t/" + fx.team.Slug + "/inventory").AssertStatus(http.StatusNotFound)

	// Index renders Inertia component cleanly without /_t/.
	res := invHealthInertiaGet(t, client.ActingAs(&fx.owner), invPath)
	res.AssertOK()
	invHealthAssertNoInternalPrefix(t, res)
	env := invHealthDecodeInertia(t, res)
	if env.Component != "inventory/Index" {
		t.Fatalf("component = %q, want inventory/Index", env.Component)
	}
	if !strings.HasPrefix(env.URL, invPath) {
		t.Fatalf("inertia url = %q, want prefix %q", env.URL, invPath)
	}

	// Create low-stock item with string unit_cost and numeric quantity/reorder/weight.
	createRes := client.ActingAs(&fx.owner).
		WithHeader("Referer", invPath).
		PostJSON(invPath, map[string]any{
			"farm_id":          fx.farm.ID,
			"name":             "4mm Fish Feed",
			"category":         enums.InventoryCategoryFeed.String(),
			"unit":             "bags",
			"unit_weight_kg":   15,
			"current_quantity": 5,
			"reorder_level":    6,
			"unit_cost":        "25000",
			"supplier_name":    "AquaFeeds Ltd",
		})
	createRes.AssertRedirect(invPath)
	invHealthAssertNoInternalPrefix(t, createRes)

	item, err := model.Query[models.InventoryItem]().
		WhereEq("team_id", fx.team.ID).
		WhereEq("name", "4mm Fish Feed").
		First(ctx)
	if err != nil {
		t.Fatalf("fetch created inventory item: %v", err)
	}
	if !invactions.IsLowStock(item) {
		t.Fatalf("expected item to be low stock (qty=%s, reorder=%s)", item.CurrentQuantity, item.ReorderLevel)
	}
	if got := invactions.StockValueMinor(item); got != 12_500_000 {
		t.Fatalf("stockValueMinor = %d, want 12500000", got)
	}

	// Verify inventory_item.created audit event.
	createdAuditExists, err := model.Query[models.AuditEvent]().
		WhereEq("team_id", fx.team.ID).
		WhereEq("action", "inventory_item.created").
		WhereEq("subject_id", item.ID).
		Exists(ctx)
	if err != nil || !createdAuditExists {
		t.Fatalf("expected inventory_item.created audit event, exists=%v err=%v", createdAuditExists, err)
	}

	itemPath := middleware.TeamPath(fx.team.Slug, "inventory/"+invHealthItoa(item.ID))
	movementsPath := itemPath + "/movements"

	// Update item reorder_level and unit_cost (clears low stock).
	updateRes := client.ActingAs(&fx.owner).
		WithHeader("Referer", invPath).
		PatchJSON(itemPath, map[string]any{
			"reorder_level": 4,
			"unit_cost":     "26000",
		})
	updateRes.AssertRedirect(invPath)
	invHealthAssertNoInternalPrefix(t, updateRes)

	item, err = model.Query[models.InventoryItem]().WhereEq("id", item.ID).First(ctx)
	if err != nil {
		t.Fatalf("reload item: %v", err)
	}
	if invactions.IsLowStock(item) {
		t.Fatalf("expected item NOT low stock after reorder update")
	}
	if item.UnitCostMinor != 2_600_000 {
		t.Fatalf("unit_cost_minor = %d, want 2600000", item.UnitCostMinor)
	}

	// Verify inventory_item.updated audit event.
	updatedAuditExists, err := model.Query[models.AuditEvent]().
		WhereEq("team_id", fx.team.ID).
		WhereEq("action", "inventory_item.updated").
		WhereEq("subject_id", item.ID).
		Exists(ctx)
	if err != nil || !updatedAuditExists {
		t.Fatalf("expected inventory_item.updated audit event, exists=%v err=%v", updatedAuditExists, err)
	}

	todayStr := date.Today(ctx).String()

	// Purchase movement with record_as_expense=true creates Expense and updates unit_cost_minor.
	purchaseRes := client.ActingAs(&fx.owner).
		WithHeader("Referer", invPath).
		PostJSON(movementsPath, map[string]any{
			"movement_type":       enums.InventoryMovementTypePurchase.String(),
			"quantity":            10,
			"unit_cost":           "27000",
			"movement_date":       todayStr,
			"farm_id":             fx.farm.ID,
			"production_cycle_id": fx.cycle.ID,
			"record_as_expense":   true,
		})
	purchaseRes.AssertRedirect(invPath)
	invHealthAssertNoInternalPrefix(t, purchaseRes)

	item, err = model.Query[models.InventoryItem]().WhereEq("id", item.ID).First(ctx)
	if err != nil {
		t.Fatalf("reload item after purchase: %v", err)
	}
	if !item.CurrentQuantity.Equal(numeric.FromInt(15)) {
		t.Fatalf("current_quantity = %s, want 15", item.CurrentQuantity)
	}
	if item.UnitCostMinor != 2_700_000 {
		t.Fatalf("unit_cost_minor = %d, want 2700000", item.UnitCostMinor)
	}

	expense, err := model.Query[models.Expense]().
		WhereEq("team_id", fx.team.ID).
		WhereEq("amount_minor", 27_000_000).
		First(ctx)
	if err != nil {
		t.Fatalf("expected auto-created purchase expense: %v", err)
	}
	if expense.Status != enums.ExpenseStatusApproved.String() {
		t.Fatalf("expense status = %q, want approved", expense.Status)
	}

	// Operator can record usage deduction.
	usageRes := client.ActingAs(&fx.operator).
		WithHeader("Referer", invPath).
		PostJSON(movementsPath, map[string]any{
			"movement_type":       enums.InventoryMovementTypeUsage.String(),
			"quantity":            5,
			"movement_date":       todayStr,
			"farm_id":             fx.farm.ID,
			"production_cycle_id": fx.cycle.ID,
		})
	usageRes.AssertRedirect(invPath)

	item, err = model.Query[models.InventoryItem]().WhereEq("id", item.ID).First(ctx)
	if err != nil {
		t.Fatalf("reload item after usage: %v", err)
	}
	if !item.CurrentQuantity.Equal(numeric.FromInt(10)) {
		t.Fatalf("current_quantity = %s, want 10", item.CurrentQuantity)
	}

	// Insufficient stock rejected with 422 on quantity.
	client.ActingAs(&fx.operator).
		PostJSON(movementsPath, map[string]any{
			"movement_type": enums.InventoryMovementTypeUsage.String(),
			"quantity":      99,
			"movement_date": todayStr,
		}).
		AssertStatus(http.StatusUnprocessableEntity).
		AssertJSONPath("errors.quantity.0", "Insufficient stock for 4mm Fish Feed (available: 10.00 bags).")

	// Adjustment in (+2 -> 12).
	client.ActingAs(&fx.owner).
		WithHeader("Referer", invPath).
		PostJSON(movementsPath, map[string]any{
			"movement_type":        enums.InventoryMovementTypeAdjustment.String(),
			"adjustment_direction": "in",
			"quantity":             2,
			"movement_date":        todayStr,
		}).
		AssertRedirect(invPath)

	item, _ = model.Query[models.InventoryItem]().WhereEq("id", item.ID).First(ctx)
	if !item.CurrentQuantity.Equal(numeric.FromInt(12)) {
		t.Fatalf("current_quantity after adj in = %s, want 12", item.CurrentQuantity)
	}

	// Adjustment out (-3 -> 9).
	client.ActingAs(&fx.owner).
		WithHeader("Referer", invPath).
		PostJSON(movementsPath, map[string]any{
			"movement_type":        enums.InventoryMovementTypeAdjustment.String(),
			"adjustment_direction": "out",
			"quantity":             3,
			"movement_date":        todayStr,
		}).
		AssertRedirect(invPath)

	item, _ = model.Query[models.InventoryItem]().WhereEq("id", item.ID).First(ctx)
	if !item.CurrentQuantity.Equal(numeric.FromInt(9)) {
		t.Fatalf("current_quantity after adj out = %s, want 9", item.CurrentQuantity)
	}

	// Adjustment out exceeding stock rejected with 422 on quantity.
	client.ActingAs(&fx.owner).
		PostJSON(movementsPath, map[string]any{
			"movement_type":        enums.InventoryMovementTypeAdjustment.String(),
			"adjustment_direction": "out",
			"quantity":             50,
			"movement_date":        todayStr,
		}).
		AssertStatus(http.StatusUnprocessableEntity).
		AssertJSONPath("errors.quantity.0", "Adjustment exceeds available stock.")

	// Invalid negative and 3-decimal unit_cost rejected.
	client.ActingAs(&fx.owner).
		PostJSON(invPath, map[string]any{
			"name":      "Bad Cost Item",
			"category":  enums.InventoryCategoryOther.String(),
			"unit":      "units",
			"unit_cost": "-5",
		}).
		AssertStatus(http.StatusUnprocessableEntity)

	client.ActingAs(&fx.owner).
		PostJSON(invPath, map[string]any{
			"name":      "Bad Precision Item",
			"category":  enums.InventoryCategoryOther.String(),
			"unit":      "units",
			"unit_cost": "10.123",
		}).
		AssertStatus(http.StatusUnprocessableEntity)

	// Unpriced item defaults unit_cost_minor=0, and PATCH unit_cost=null clears to 0.
	client.ActingAs(&fx.owner).
		WithHeader("Referer", invPath).
		PostJSON(invPath, map[string]any{
			"farm_id":  fx.farm.ID,
			"name":     "Water Test Kit",
			"category": enums.InventoryCategoryEquipment.String(),
			"unit":     "kits",
		}).
		AssertRedirect(invPath)

	unpriced, err := model.Query[models.InventoryItem]().
		WhereEq("team_id", fx.team.ID).
		WhereEq("name", "Water Test Kit").
		First(ctx)
	if err != nil {
		t.Fatalf("fetch unpriced item: %v", err)
	}
	if unpriced.UnitCostMinor != 0 {
		t.Fatalf("unpriced unit_cost_minor = %d, want 0", unpriced.UnitCostMinor)
	}

	// Update Water Test Kit to nonzero cost, then clear with null.
	unpricedPath := middleware.TeamPath(fx.team.Slug, "inventory/"+invHealthItoa(unpriced.ID))
	client.ActingAs(&fx.owner).
		WithHeader("Referer", invPath).
		PatchJSON(unpricedPath, map[string]any{"unit_cost": "500"}).
		AssertRedirect(invPath)
	unpriced, _ = model.Query[models.InventoryItem]().WhereEq("id", unpriced.ID).First(ctx)
	if unpriced.UnitCostMinor != 50_000 {
		t.Fatalf("unit_cost_minor = %d, want 50000", unpriced.UnitCostMinor)
	}

	client.ActingAs(&fx.owner).
		WithHeader("Referer", invPath).
		PatchJSON(unpricedPath, map[string]any{"unit_cost": nil}).
		AssertRedirect(invPath)
	unpriced, _ = model.Query[models.InventoryItem]().WhereEq("id", unpriced.ID).First(ctx)
	if unpriced.UnitCostMinor != 0 {
		t.Fatalf("unit_cost_minor after null patch = %d, want 0", unpriced.UnitCostMinor)
	}

	// Final Inertia payload lists 2 items and 4 movements.
	finalRes := invHealthInertiaGet(t, client.ActingAs(&fx.owner), invPath)
	finalRes.AssertOK()
	invHealthAssertNoInternalPrefix(t, finalRes)
	finalEnv := invHealthDecodeInertia(t, finalRes)

	itemsProp, _ := finalEnv.Props["items"].([]any)
	movementsProp, _ := finalEnv.Props["movements"].([]any)
	if len(itemsProp) != 2 {
		t.Fatalf("len(items) = %d, want 2", len(itemsProp))
	}
	if len(movementsProp) != 4 {
		t.Fatalf("len(movements) = %d, want 4", len(movementsProp))
	}
}

func TestInventoryPermissionsAndCrossTeamIsolation(t *testing.T) {
	client := tests.New(t)
	fx := invHealthSeedFixture(t, client)
	outsider := client.Create(factories.User)

	item := client.Create(factories.InventoryItem, func(i *models.InventoryItem) {
		i.TeamID = fx.team.ID
		i.FarmID = &fx.farm.ID
	})

	otherTeam := client.Create(factories.Team)
	otherFarm := client.Create(factories.Farm, func(f *models.Farm) {
		f.TeamID = otherTeam.ID
	})
	otherItem := client.Create(factories.InventoryItem, func(i *models.InventoryItem) {
		i.TeamID = otherTeam.ID
		i.FarmID = &otherFarm.ID
	})

	invPath := middleware.TeamPath(fx.team.Slug, "inventory")
	itemPath := middleware.TeamPath(fx.team.Slug, "inventory/"+invHealthItoa(item.ID))
	otherItemPath := middleware.TeamPath(fx.team.Slug, "inventory/"+invHealthItoa(otherItem.ID))

	// Unauthenticated and non-member checks.
	client.Get(invPath).AssertRedirect("/login")
	outsiderRes := client.ActingAs(&outsider).Get(invPath)
	if outsiderRes.Status != http.StatusForbidden && outsiderRes.Status != http.StatusNotFound {
		t.Fatalf("non-member status = %d, want 403 or 404", outsiderRes.Status)
	}

	// Investor cannot view inventory.
	client.ActingAs(&fx.investor).Get(invPath).AssertStatus(http.StatusForbidden)

	// Operator cannot create/update inventory items or record non-usage movements.
	client.ActingAs(&fx.operator).PostJSON(invPath, map[string]any{}).AssertStatus(http.StatusForbidden)
	client.ActingAs(&fx.operator).PatchJSON(itemPath, map[string]any{}).AssertStatus(http.StatusForbidden)
	client.ActingAs(&fx.operator).PostJSON(itemPath+"/movements", map[string]any{
		"movement_type": enums.InventoryMovementTypePurchase.String(),
		"quantity":      1,
		"movement_date": date.Today(client.Context()).String(),
	}).AssertStatus(http.StatusForbidden)

	// Cross-team IDs return 404 on route model binding and 422 on FK references.
	client.ActingAs(&fx.owner).PatchJSON(otherItemPath, map[string]any{}).AssertStatus(http.StatusNotFound)
	client.ActingAs(&fx.owner).PostJSON(otherItemPath+"/movements", map[string]any{
		"movement_type": enums.InventoryMovementTypeUsage.String(),
		"quantity":      1,
		"movement_date": date.Today(client.Context()).String(),
	}).AssertStatus(http.StatusNotFound)

	client.ActingAs(&fx.owner).PostJSON(invPath, map[string]any{
		"farm_id":  otherFarm.ID,
		"name":     "Cross-team Farm Item",
		"category": enums.InventoryCategoryFeed.String(),
		"unit":     "bags",
	}).AssertStatus(http.StatusUnprocessableEntity)
}

func TestHealthEventsPresetsWithdrawalsAndHook(t *testing.T) {
	client := tests.New(t)
	fx := invHealthSeedFixture(t, client)
	ctx := client.Context()

	// Hook fires after commit and sees persisted row.
	var hookEventID int64
	var hookSawCommitted bool
	prevHook := healthactions.OnHealthEventCreated
	healthactions.OnHealthEventCreated = func(hCtx context.Context, id int64) error {
		hookEventID = id
		_, err := model.Query[models.HealthEvent]().WhereEq("id", id).First(hCtx)
		hookSawCommitted = (err == nil)
		return nil
	}
	t.Cleanup(func() {
		healthactions.OnHealthEventCreated = prevHook
	})

	vaccine := client.Create(factories.InventoryItem, func(i *models.InventoryItem) {
		i.TeamID = fx.team.ID
		i.FarmID = &fx.farm.ID
		i.Name = "Lasota Vial"
		i.Category = enums.InventoryCategoryVaccine.String()
		i.Unit = "vials"
		i.CurrentQuantity = numeric.FromInt(10)
		i.UnitCostMinor = 250_000
	})

	healthPath := middleware.TeamPath(fx.team.Slug, "health")
	client.ActingAs(&fx.owner).Get("/_t/" + fx.team.Slug + "/health").AssertStatus(http.StatusNotFound)

	indexRes := invHealthInertiaGet(t, client.ActingAs(&fx.owner), healthPath)
	indexRes.AssertOK()
	invHealthAssertNoInternalPrefix(t, indexRes)
	indexEnv := invHealthDecodeInertia(t, indexRes)
	if indexEnv.Component != "health/Index" {
		t.Fatalf("component = %q, want health/Index", indexEnv.Component)
	}

	yesterday := date.Today(ctx).AddDays(-1).String()

	// Schedule an overdue medication event with withdrawal days.
	createRes := client.ActingAs(&fx.owner).
		WithHeader("Referer", healthPath).
		PostJSON(healthPath, map[string]any{
			"farm_id":             fx.farm.ID,
			"production_cycle_id": fx.cycle.ID,
			"production_unit_id":  fx.unit.ID,
			"inventory_item_id":   vaccine.ID,
			"event_type":          enums.HealthEventTypeMedication.String(),
			"title":               "Antibiotic Course",
			"product_name":        "Oxytetracycline",
			"scheduled_on":        yesterday,
			"withdrawal_days":     10,
			"cost":                "4500",
		})
	createRes.AssertRedirect(healthPath)
	invHealthAssertNoInternalPrefix(t, createRes)

	event, err := model.Query[models.HealthEvent]().
		WhereEq("team_id", fx.team.ID).
		WhereEq("title", "Antibiotic Course").
		First(ctx)
	if err != nil {
		t.Fatalf("fetch health event: %v", err)
	}
	if !healthactions.IsOverdue(ctx, event) {
		t.Fatalf("expected health event scheduled %s to be overdue", event.ScheduledOn)
	}
	if event.CostMinor != 450_000 {
		t.Fatalf("cost_minor = %d, want 450000", event.CostMinor)
	}
	if hookEventID != event.ID || !hookSawCommitted {
		t.Fatalf("OnHealthEventCreated hook mismatch: id=%d want=%d committed=%v", hookEventID, event.ID, hookSawCommitted)
	}

	eventPath := middleware.TeamPath(fx.team.Slug, "health/"+invHealthItoa(event.ID))

	// Operator updates outcome notes without changing status.
	client.ActingAs(&fx.operator).
		WithHeader("Referer", healthPath).
		PatchJSON(eventPath, map[string]any{
			"outcome_notes": "Follow-up check cleared",
		}).
		AssertRedirect(healthPath)

	event, _ = model.Query[models.HealthEvent]().WhereEq("id", event.ID).First(ctx)
	if event.OutcomeNotes == nil || *event.OutcomeNotes != "Follow-up check cleared" {
		t.Fatalf("outcome_notes = %v, want Follow-up check cleared", event.OutcomeNotes)
	}
	if event.Status != enums.HealthEventStatusScheduled.String() {
		t.Fatalf("status unexpectedly changed to %q", event.Status)
	}

	// Completing with insufficient linked inventory rolls back cleanly.
	client.ActingAs(&fx.operator).
		PatchJSON(eventPath, map[string]any{
			"status":                  enums.HealthEventStatusCompleted.String(),
			"inventory_quantity_used": 99,
		}).
		AssertStatus(http.StatusUnprocessableEntity)

	event, _ = model.Query[models.HealthEvent]().WhereEq("id", event.ID).First(ctx)
	if event.Status != enums.HealthEventStatusScheduled.String() {
		t.Fatalf("expected rollback to scheduled after insufficient stock, got %q", event.Status)
	}

	// Operator completes event and deducts 2 vials.
	client.ActingAs(&fx.operator).
		WithHeader("Referer", healthPath).
		PatchJSON(eventPath, map[string]any{
			"status":                  enums.HealthEventStatusCompleted.String(),
			"cost":                    "5000",
			"inventory_quantity_used": 2,
			"outcome_notes":           "Completed smoothly",
		}).
		AssertRedirect(healthPath)

	event, _ = model.Query[models.HealthEvent]().WhereEq("id", event.ID).First(ctx)
	if event.Status != enums.HealthEventStatusCompleted.String() {
		t.Fatalf("status = %q, want completed", event.Status)
	}
	if !healthactions.IsUnderWithdrawal(ctx, event) {
		t.Fatalf("expected completed event with 10 withdrawal days to be under withdrawal")
	}
	if event.CostMinor != 500_000 {
		t.Fatalf("cost_minor = %d, want 500000", event.CostMinor)
	}
	vaccine, _ = model.Query[models.InventoryItem]().WhereEq("id", vaccine.ID).First(ctx)
	if !vaccine.CurrentQuantity.Equal(numeric.FromInt(8)) {
		t.Fatalf("vaccine quantity = %s, want 8", vaccine.CurrentQuantity)
	}

	// Summary reflects completed + active withdrawal.
	updatedPage := invHealthInertiaGet(t, client.ActingAs(&fx.owner), healthPath)
	updatedPage.AssertOK()
	invHealthAssertNoInternalPrefix(t, updatedPage)
	updatedEnv := invHealthDecodeInertia(t, updatedPage)
	summary, _ := updatedEnv.Props["summary"].(map[string]any)
	if summary["activeWithdrawals"] != float64(1) || summary["completed"] != float64(1) {
		t.Fatalf("unexpected health summary: %#v", summary)
	}

	// Apply poultry_broiler preset twice (5 events seeded, second run skips duplicates).
	presetPath := middleware.TeamPath(
		fx.team.Slug,
		"farms/"+invHealthItoa(fx.farm.ID)+"/production-cycles/"+invHealthItoa(fx.cycle.ID)+"/health-presets",
	)

	// Invalid preset key rejected.
	client.ActingAs(&fx.owner).
		PostJSON(presetPath, map[string]any{"preset_key": "nonexistent_preset"}).
		AssertStatus(http.StatusUnprocessableEntity)

	client.ActingAs(&fx.owner).
		WithHeader("Referer", healthPath).
		PostJSON(presetPath, map[string]any{"preset_key": "poultry_broiler"}).
		AssertRedirect(healthPath)

	countAfterFirst, err := model.Query[models.HealthEvent]().
		WhereEq("production_cycle_id", fx.cycle.ID).
		Count(ctx)
	if err != nil || countAfterFirst != 6 {
		t.Fatalf("health event count after first preset = %d (err=%v), want 6", countAfterFirst, err)
	}

	client.ActingAs(&fx.owner).
		WithHeader("Referer", healthPath).
		PostJSON(presetPath, map[string]any{"preset_key": "poultry_broiler"}).
		AssertRedirect(healthPath)

	countAfterSecond, err := model.Query[models.HealthEvent]().
		WhereEq("production_cycle_id", fx.cycle.ID).
		Count(ctx)
	if err != nil || countAfterSecond != 6 {
		t.Fatalf("health event count after second preset = %d (err=%v), want 6", countAfterSecond, err)
	}

	auditExists, err := model.Query[models.AuditEvent]().
		WhereEq("team_id", fx.team.ID).
		WhereEq("action", "health_schedule.applied").
		WhereEq("subject_id", fx.cycle.ID).
		Exists(ctx)
	if err != nil || !auditExists {
		t.Fatalf("expected health_schedule.applied audit event, exists=%v err=%v", auditExists, err)
	}
}

func TestHealthPermissionsAndCrossTeamIsolation(t *testing.T) {
	client := tests.New(t)
	fx := invHealthSeedFixture(t, client)

	otherTeam := client.Create(factories.Team)
	otherFarm := client.Create(factories.Farm, func(f *models.Farm) {
		f.TeamID = otherTeam.ID
	})
	otherCycle := client.Create(factories.ProductionCycle, func(c *models.ProductionCycle) {
		c.TeamID = otherTeam.ID
		c.FarmID = otherFarm.ID
	})
	otherEvent := client.Create(factories.HealthEvent, func(e *models.HealthEvent) {
		e.TeamID = otherTeam.ID
		e.FarmID = otherFarm.ID
	})

	// Second farm in same team to verify farm <-> cycle ownership mismatch returns 404.
	secondFarm := client.Create(factories.Farm, func(f *models.Farm) {
		f.TeamID = fx.team.ID
	})

	healthPath := middleware.TeamPath(fx.team.Slug, "health")
	presetPath := middleware.TeamPath(
		fx.team.Slug,
		"farms/"+invHealthItoa(fx.farm.ID)+"/production-cycles/"+invHealthItoa(fx.cycle.ID)+"/health-presets",
	)
	otherPresetPath := middleware.TeamPath(
		fx.team.Slug,
		"farms/"+invHealthItoa(otherFarm.ID)+"/production-cycles/"+invHealthItoa(otherCycle.ID)+"/health-presets",
	)
	mismatchedCyclePath := middleware.TeamPath(
		fx.team.Slug,
		"farms/"+invHealthItoa(secondFarm.ID)+"/production-cycles/"+invHealthItoa(fx.cycle.ID)+"/health-presets",
	)
	otherEventPath := middleware.TeamPath(fx.team.Slug, "health/"+invHealthItoa(otherEvent.ID))

	client.Get(healthPath).AssertRedirect("/login")
	client.ActingAs(&fx.investor).Get(healthPath).AssertStatus(http.StatusForbidden)
	client.ActingAs(&fx.operator).PostJSON(healthPath, map[string]any{}).AssertStatus(http.StatusForbidden)
	client.ActingAs(&fx.operator).PostJSON(presetPath, map[string]any{
		"preset_key": "poultry_broiler",
	}).AssertStatus(http.StatusForbidden)

	client.ActingAs(&fx.owner).PatchJSON(otherEventPath, map[string]any{}).AssertStatus(http.StatusNotFound)
	client.ActingAs(&fx.owner).PostJSON(otherPresetPath, map[string]any{
		"preset_key": "poultry_broiler",
	}).AssertStatus(http.StatusNotFound)
	client.ActingAs(&fx.owner).PostJSON(mismatchedCyclePath, map[string]any{
		"preset_key": "poultry_broiler",
	}).AssertStatus(http.StatusNotFound)

	// Cross-team farm_id in POST body rejected by validation.
	client.ActingAs(&fx.owner).PostJSON(healthPath, map[string]any{
		"farm_id":      otherFarm.ID,
		"event_type":   enums.HealthEventTypeVaccination.String(),
		"title":        "Unauthorized Farm Event",
		"scheduled_on": date.Today(client.Context()).String(),
	}).AssertStatus(http.StatusUnprocessableEntity)
}
