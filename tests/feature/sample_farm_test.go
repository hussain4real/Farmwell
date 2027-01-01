package feature_test

import (
	"fmt"
	"net/url"
	"testing"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	farmopsact "app/actions/farmops"
	teamactions "app/actions/teams"
	"app/database/factories"
	"app/enums"
	"app/middleware"
	"app/models"
	"app/tests"
)

func TestSampleFarmCreationIsIdempotentAndPopulatesDomains(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	owner := client.Create(factories.User)
	team := client.Find[models.Team](*owner.CurrentTeamID)

	res1 := client.ActingAs(&owner).WithoutRedirects().
		Post(middleware.TeamPath(team.Slug, "sample-farm"), url.Values{})

	sampleFarm, err := model.Query[models.Farm]().
		WhereEq("team_id", team.ID).
		WhereEq("is_sample", true).
		First(ctx)
	if err != nil {
		t.Fatalf("expected sample farm to be created: %v", err)
	}
	res1.AssertRedirect(middleware.TeamPath(team.Slug, fmt.Sprintf("farms/%d", sampleFarm.ID)))

	if sampleFarm.Name != "Greenfield Demo Farm (Sample)" {
		t.Fatalf("unexpected sample farm name %q", sampleFarm.Name)
	}
	if sampleFarm.FarmType != enums.FarmTypeMixed.String() {
		t.Fatalf("expected mixed farm type, got %q", sampleFarm.FarmType)
	}

	// Default currency should be NGN.
	currency, err := farmopsact.ResolveTeamCurrency(ctx, team)
	if err != nil || currency != "NGN" {
		t.Fatalf("expected default currency NGN, got %q err=%v", currency, err)
	}

	// 2 units & 2 cycles (Broiler House 1 + Catfish Pond 1).
	units, err := model.Query[models.ProductionUnit]().WhereEq("farm_id", sampleFarm.ID).Get(ctx)
	if err != nil || len(units) != 2 {
		t.Fatalf("expected 2 sample production units, got %d err=%v", len(units), err)
	}
	cycles, err := model.Query[models.ProductionCycle]().WhereEq("farm_id", sampleFarm.ID).Get(ctx)
	if err != nil || len(cycles) != 2 {
		t.Fatalf("expected 2 sample production cycles, got %d err=%v", len(cycles), err)
	}

	var broilerCycle, catfishCycle models.ProductionCycle
	for _, c := range cycles {
		if c.FarmType == enums.FarmTypePoultry.String() {
			broilerCycle = c
		} else if c.FarmType == enums.FarmTypeAquaculture.String() {
			catfishCycle = c
		}
	}
	if broilerCycle.ID == 0 || catfishCycle.ID == 0 {
		t.Fatalf("expected both broiler and catfish cycles, got %+v", cycles)
	}

	broilerTel, err := farmopsact.CalculateCycleTelemetry(ctx, broilerCycle)
	if err != nil {
		t.Fatalf("CalculateCycleTelemetry(broiler): %v", err)
	}
	if broilerTel.LogCount != 7 {
		t.Fatalf("expected 7 broiler production logs, got %d", broilerTel.LogCount)
	}
	if broilerTel.Feeding.FCR == nil || *broilerTel.Feeding.FCR != 1.58 {
		t.Fatalf("expected broiler live FCR 1.58, got %v", broilerTel.Feeding.FCR)
	}

	catfishTel, err := farmopsact.CalculateCycleTelemetry(ctx, catfishCycle)
	if err != nil {
		t.Fatalf("CalculateCycleTelemetry(catfish): %v", err)
	}
	if catfishTel.Aquaculture.WaterStatus != "warning" || len(catfishTel.Aquaculture.WaterAlerts) == 0 {
		t.Fatalf("expected catfish mild water warning alert, got status=%q alerts=%v", catfishTel.Aquaculture.WaterStatus, catfishTel.Aquaculture.WaterAlerts)
	}

	// Health events: at least 1 active withdrawal guardrail & 1 upcoming booster.
	healthEvents, err := model.Query[models.HealthEvent]().WhereEq("farm_id", sampleFarm.ID).Get(ctx)
	if err != nil || len(healthEvents) < 4 {
		t.Fatalf("expected >=4 health events, got %d err=%v", len(healthEvents), err)
	}
	hasWithdrawal := false
	hasUpcoming := false
	today := date.Today(ctx)
	for _, ev := range healthEvents {
		if ev.WithdrawalDays != nil && *ev.WithdrawalDays > 0 && ev.CompletedOn != nil {
			if ev.CompletedOn.AddDays(int(*ev.WithdrawalDays)).After(today) {
				hasWithdrawal = true
			}
		}
		if ev.Status == enums.HealthEventStatusScheduled.String() && ev.ScheduledOn.After(today) {
			hasUpcoming = true
		}
	}
	if !hasWithdrawal || !hasUpcoming {
		t.Fatalf("expected active withdrawal guardrail (%v) and upcoming booster (%v)", hasWithdrawal, hasUpcoming)
	}

	// Inventory: 2 items including 1 low-stock item, plus 4 movements.
	invItems, err := model.Query[models.InventoryItem]().WhereEq("farm_id", sampleFarm.ID).Get(ctx)
	if err != nil || len(invItems) != 2 {
		t.Fatalf("expected 2 inventory items, got %d err=%v", len(invItems), err)
	}
	hasLowStock := false
	for _, item := range invItems {
		if item.CurrentQuantity.Cmp(item.ReorderLevel) <= 0 {
			hasLowStock = true
		}
	}
	if !hasLowStock {
		t.Fatal("expected at least 1 low-stock inventory item")
	}
	if mvCount, err := model.Query[models.InventoryMovement]().WhereEq("farm_id", sampleFarm.ID).Count(ctx); err != nil || mvCount != 4 {
		t.Fatalf("expected 4 inventory movements, got %d err=%v", mvCount, err)
	}

	// Finance, harvests, sales, diary, tasks, and audit event.
	for _, check := range []struct {
		table string
		want  int
	}{
		{"budgets", 1},
		{"budget_lines", 4},
		{"expenses", 4},
		{"harvest_records", 1},
		{"sale_records", 1},
		{"farm_activities", 3},
		{"farm_tasks", 3},
	} {
		got, err := db.Table(check.table).Where("farm_id", "=", sampleFarm.ID).Count(ctx)
		if err != nil || got != check.want {
			t.Fatalf("expected %d rows in %s for sample farm, got %d err=%v", check.want, check.table, got, err)
		}
	}

	// Second call is idempotent and redirects to the same farm ID.
	res2 := client.ActingAs(&owner).WithoutRedirects().
		Post(middleware.TeamPath(team.Slug, "sample-farm"), url.Values{})
	res2.AssertRedirect(middleware.TeamPath(team.Slug, fmt.Sprintf("farms/%d", sampleFarm.ID)))

	if count, err := db.Table("farms").Where("team_id", "=", team.ID).Where("is_sample", "=", true).Count(ctx); err != nil || count != 1 {
		t.Fatalf("expected idempotent 1 sample farm, got %d err=%v", count, err)
	}

	client.AssertDatabaseHas("audit_events", db.Values{
		"team_id": team.ID,
		"action":  "farm.sample_created",
	})
}

func TestSampleFarmExcludedFromStarterFarmLimit(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	owner := client.Create(factories.User)
	team := client.Find[models.Team](*owner.CurrentTeamID)
	if err := teamactions.SetWorkspacePlan(ctx, &team, enums.WorkspacePlanStarter, &owner); err != nil {
		t.Fatalf("SetWorkspacePlan: %v", err)
	}

	// Provision sample farm first.
	client.ActingAs(&owner).WithoutRedirects().
		Post(middleware.TeamPath(team.Slug, "sample-farm"), url.Values{})

	canAdd, err := teamactions.CanAddFarm(ctx, &team)
	if err != nil || !canAdd {
		t.Fatalf("expected Starter workspace with only a sample farm to still allow 1 real farm, got canAdd=%v err=%v", canAdd, err)
	}

	// Creating 1 real farm succeeds on Starter.
	createFirst := client.ActingAs(&owner).WithoutRedirects().
		Post(middleware.TeamPath(team.Slug, "farms"), url.Values{
			"name":      {"My Real Poultry Farm"},
			"farm_type": {"poultry"},
		})
	createFirst.AssertRedirect(middleware.TeamPath(team.Slug, "farms"))

	// Creating a second real farm is blocked by the Starter 1-farm limit.
	createSecond := client.ActingAs(&owner).WithoutRedirects().
		Post(middleware.TeamPath(team.Slug, "farms"), url.Values{
			"name":      {"Second Real Farm"},
			"farm_type": {"crop"},
		})
	createSecond.AssertInvalid("name")
}

func TestSampleFarmDestroyRemovesAllRecordsWithoutOrphans(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	owner := client.Create(factories.User)
	team := client.Find[models.Team](*owner.CurrentTeamID)

	// Create a real farm with an inventory item so we verify non-sample records survive untouched.
	realFarm := client.Create(factories.Farm, func(f *models.Farm) {
		f.TeamID = team.ID
		f.Name = "Real Farm"
	})
	realItem := client.Create(factories.InventoryItem, func(i *models.InventoryItem) {
		i.TeamID = team.ID
		i.FarmID = &realFarm.ID
		i.Name = "Real Feed"
		i.CurrentQuantity = numeric.FromInt(20)
		i.Currency = "NGN"
	})

	// Provision sample farm.
	client.ActingAs(&owner).WithoutRedirects().
		Post(middleware.TeamPath(team.Slug, "sample-farm"), url.Values{})

	sampleFarm, err := model.Query[models.Farm]().
		WhereEq("team_id", team.ID).
		WhereEq("is_sample", true).
		First(ctx)
	if err != nil {
		t.Fatalf("find sample farm: %v", err)
	}

	// Attach synthetic rows in NullOnDelete/missing-FK/ai_summaries tables referencing sampleFarm.ID.
	today := date.Today(ctx)
	if err := db.Table("report_artifacts").Insert(ctx, db.Values{
		"team_id":         team.ID,
		"generated_by_id": owner.ID,
		"farm_id":         sampleFarm.ID,
		"type":            "activity_log",
		"period_start":    today.String(),
		"period_end":      today.String(),
		"document":        "sample",
		"status":          "ready",
	}); err != nil {
		t.Fatalf("insert report_artifact: %v", err)
	}
	if err := db.Table("whatsapp_intakes").Insert(ctx, db.Values{
		"team_id":        team.ID,
		"farm_id":        sampleFarm.ID,
		"source_message": "sample whatsapp message",
		"review_status":  "pending",
	}); err != nil {
		t.Fatalf("insert whatsapp_intake: %v", err)
	}
	ag := client.Create(factories.InvestorAgreement.For(team).For(sampleFarm).For(owner, "investor").For(owner, "created_by"))
	client.Create(factories.ApprovalRequest.For(team).For(ag), func(r *models.ApprovalRequest) {
		r.FarmID = &sampleFarm.ID
		r.RequestType = enums.ApprovalRequestTypeExpense.String()
		r.TriggerType = enums.ApprovalTriggerTypeManual.String()
		r.Status = enums.ApprovalRequestStatusPending.String()
		r.RequestedAmountMinor = 10000
		r.Currency = "NGN"
	})
	if err := db.Table("ai_summaries").Insert(ctx, db.Values{
		"team_id": team.ID,
		"farm_id": sampleFarm.ID,
		"type":    "weekly",
		"status":  "queued",
	}); err != nil {
		t.Fatalf("insert ai_summary: %v", err)
	}

	// Delete sample farm.
	delRes := client.ActingAs(&owner).WithoutRedirects().
		Delete(middleware.TeamPath(team.Slug, "sample-farm"))
	delRes.AssertRedirect(middleware.TeamPath(team.Slug, "dashboard"))

	// Zero rows referencing sampleFarm.ID anywhere, and zero NullOnDelete orphans.
	for _, table := range []string{
		"production_units",
		"production_cycles",
		"production_logs",
		"health_events",
		"inventory_items",
		"inventory_movements",
		"budgets",
		"budget_lines",
		"expenses",
		"harvest_records",
		"sale_records",
		"farm_activities",
		"farm_tasks",
		"report_artifacts",
		"whatsapp_intakes",
		"approval_requests",
		"ai_summaries",
		"investor_agreements",
	} {
		count, err := db.Table(table).Where("team_id", "=", team.ID).Where("farm_id", "=", sampleFarm.ID).Count(ctx)
		if err != nil || count != 0 {
			t.Fatalf("expected 0 %s referencing deleted sample farm, got %d err=%v", table, count, err)
		}
	}
	for _, table := range []string{"inventory_items", "inventory_movements", "whatsapp_intakes", "approval_requests", "ai_summaries"} {
		orphans, err := db.Table(table).Where("team_id", "=", team.ID).WhereNull("farm_id").Count(ctx)
		if err != nil || orphans != 0 {
			t.Fatalf("expected 0 null farm_id orphans in %s, got %d err=%v", table, orphans, err)
		}
	}

	// Real farm and its item remain untouched.
	client.AssertDatabaseHas("farms", db.Values{"id": realFarm.ID, "name": "Real Farm"})
	client.AssertDatabaseHas("inventory_items", db.Values{"id": realItem.ID, "farm_id": realFarm.ID})
	client.AssertDatabaseHas("audit_events", db.Values{"team_id": team.ID, "action": "farm.sample_cleared"})
}

func TestSampleFarmRoutesRequireManageFarmOps(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	owner := client.Create(factories.User)
	team := client.Find[models.Team](*owner.CurrentTeamID)
	member := client.Create(factories.User)
	if err := model.Create(ctx, &models.Membership{
		TeamID: team.ID,
		UserID: member.ID,
		Role:   enums.TeamRoleMember.String(),
	}); err != nil {
		t.Fatalf("create member membership: %v", err)
	}
	if err := teamactions.SyncMembership(ctx, &member, &team, enums.TeamRoleMember); err != nil {
		t.Fatalf("sync member role: %v", err)
	}

	client.ActingAs(&member).Post(middleware.TeamPath(team.Slug, "sample-farm"), url.Values{}).AssertForbidden()
	client.ActingAs(&member).Delete(middleware.TeamPath(team.Slug, "sample-farm")).AssertForbidden()
}
