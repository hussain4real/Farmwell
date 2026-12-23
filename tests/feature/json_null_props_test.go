package feature_test

import (
	"encoding/json"
	"strings"
	"testing"

	"go.laravel.com/ai"
	"go.laravel.com/aitest"
	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/agents"
	"app/database/factories"
	"app/enums"
	"app/middleware"
	"app/models"
	"app/tests"
)

func assertRawJSONNull(t *testing.T, label string, raw json.RawMessage) {
	t.Helper()
	got := strings.TrimSpace(string(raw))
	if got != "null" {
		t.Fatalf("%s: expected JSON null, got %q", label, got)
	}
}

func assertRawJSONObject(t *testing.T, label string, raw json.RawMessage) {
	t.Helper()
	got := strings.TrimSpace(string(raw))
	if !strings.HasPrefix(got, "{") {
		t.Fatalf("%s: expected JSON object, got %q", label, got)
	}
}

func decodeInertiaProps(t *testing.T, res *webtest.Response) map[string]json.RawMessage {
	t.Helper()
	var page struct {
		Props map[string]json.RawMessage `json:"props"`
	}
	if err := json.Unmarshal([]byte(res.Body), &page); err != nil {
		t.Fatalf("decode inertia page: %v (body=%s)", err, res.Body)
	}
	return page.Props
}

func decodeRawMap(t *testing.T, label string, raw json.RawMessage) map[string]json.RawMessage {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("decode %s: %v (raw=%s)", label, err, string(raw))
	}
	return m
}

func TestCycleShowSerializesUnusedCalculatorsAsNull(t *testing.T) {
	client := tests.New(t)
	owner := client.Create(factories.User)
	team := client.Create(factories.Team)
	farmOpsSeedMember(t, client, team, owner, enums.TeamRoleOwner.String())

	today := date.Today(client.Context())

	cropFarm := client.Create(factories.Farm, func(f *models.Farm) {
		f.TeamID = team.ID
		f.FarmType = enums.FarmTypeCrop.String()
	})
	cropCycle := client.Create(factories.ProductionCycle, func(c *models.ProductionCycle) {
		c.TeamID = team.ID
		c.FarmID = cropFarm.ID
		c.FarmType = enums.FarmTypeCrop.String()
		c.PlannedStartOn = today
	})

	aquaFarm := client.Create(factories.Farm, func(f *models.Farm) {
		f.TeamID = team.ID
		f.FarmType = enums.FarmTypeAquaculture.String()
	})
	aquaCycle := client.Create(factories.ProductionCycle, func(c *models.ProductionCycle) {
		c.TeamID = team.ID
		c.FarmID = aquaFarm.ID
		c.FarmType = enums.FarmTypeAquaculture.String()
		c.PlannedStartOn = today
	})

	cropRes := farmOpsInertiaGet(
		client.ActingAs(&owner),
		middleware.TeamPath(team.Slug, "farms/"+farmOpsItoa(cropFarm.ID)+"/production-cycles/"+farmOpsItoa(cropCycle.ID)),
	).AssertOK()
	cropProps := decodeInertiaProps(t, cropRes)
	cropCalcs := decodeRawMap(t, "crop calculators", cropProps["calculators"])
	assertRawJSONNull(t, "crop.calculators.aquaculture", cropCalcs["aquaculture"])
	assertRawJSONNull(t, "crop.calculators.poultry", cropCalcs["poultry"])
	assertRawJSONObject(t, "crop.calculators.crop", cropCalcs["crop"])

	aquaRes := farmOpsInertiaGet(
		client.ActingAs(&owner),
		middleware.TeamPath(team.Slug, "farms/"+farmOpsItoa(aquaFarm.ID)+"/production-cycles/"+farmOpsItoa(aquaCycle.ID)),
	).AssertOK()
	aquaProps := decodeInertiaProps(t, aquaRes)
	aquaCalcs := decodeRawMap(t, "aqua calculators", aquaProps["calculators"])
	assertRawJSONObject(t, "aqua.calculators.aquaculture", aquaCalcs["aquaculture"])
	assertRawJSONNull(t, "aqua.calculators.poultry", aquaCalcs["poultry"])
	assertRawJSONNull(t, "aqua.calculators.crop", aquaCalcs["crop"])
}

func TestAssistantIndexSerializesAbsentInputFormAsNull(t *testing.T) {
	client := assistantWANewClient(t, false)
	owner := client.Create(factories.User)
	team, _ := assistantWASeedWorkspace(t, client, "Null Check Farm", "null-check-farm", enums.WorkspacePlanInvestor, owner)

	fakeAI := aitest.New(client).PreventStrayPrompts()
	assistantWAFakeClassification(client)
	aitest.ForAgent(fakeAI, ai.Agent(agents.FarmwellAssistantName),
		aitest.Text("Everything looks steady today."),
	)

	sendRes := client.ActingAs(&owner).
		PostJSON(middleware.TeamPath(team.Slug, "assistant/messages"), map[string]any{
			"message": "Status check",
		}).
		AssertOK()

	var convID string
	for _, ev := range assistantWAExtractSSEEvents(sendRes.Body) {
		if ev["type"] == "conversation" {
			convID, _ = ev["conversation_id"].(string)
		}
	}
	if convID == "" {
		t.Fatalf("expected conversation_id in SSE response: %s", sendRes.Body)
	}

	res := client.ActingAs(&owner).
		GetJSON(middleware.TeamPath(team.Slug, "assistant?conversation_id="+convID)).
		AssertOK()

	var body struct {
		Messages []map[string]json.RawMessage `json:"messages"`
	}
	if err := json.Unmarshal([]byte(res.Body), &body); err != nil {
		t.Fatalf("decode assistant json: %v (body=%s)", err, res.Body)
	}
	if len(body.Messages) < 2 {
		t.Fatalf("expected at least 2 messages, got %d (%s)", len(body.Messages), res.Body)
	}
	for i, msg := range body.Messages {
		assertRawJSONNull(t, "messages["+farmOpsItoa(int64(i))+"].input_form", msg["input_form"])
	}
}

func TestFarmShowSerializesFinanceSummaryAsNullWithoutPermission(t *testing.T) {
	client := tests.New(t)
	owner := client.Create(factories.User)
	member := client.Create(factories.User)
	team := client.Create(factories.Team)
	farmOpsSeedMember(t, client, team, owner, enums.TeamRoleOwner.String())
	farmOpsSeedMember(t, client, team, member, enums.TeamRoleMember.String())

	farm := client.Create(factories.Farm, func(f *models.Farm) {
		f.TeamID = team.ID
	})

	memberRes := farmOpsInertiaGet(
		client.ActingAs(&member),
		middleware.TeamPath(team.Slug, "farms/"+farmOpsItoa(farm.ID)),
	).AssertOK()
	memberProps := decodeInertiaProps(t, memberRes)
	assertRawJSONNull(t, "member.financeSummary", memberProps["financeSummary"])

	ownerRes := farmOpsInertiaGet(
		client.ActingAs(&owner),
		middleware.TeamPath(team.Slug, "farms/"+farmOpsItoa(farm.ID)),
	).AssertOK()
	ownerProps := decodeInertiaProps(t, ownerRes)
	assertRawJSONObject(t, "owner.financeSummary", ownerProps["financeSummary"])
}

func TestHealthIndexSerializesNilAIAssessmentAsNull(t *testing.T) {
	client := tests.New(t)
	fx := invHealthSeedFixture(t, client)
	client.Create(factories.HealthEvent, func(e *models.HealthEvent) {
		e.TeamID = fx.team.ID
		e.FarmID = fx.farm.ID
		e.ProductionCycleID = &fx.cycle.ID
		e.AIAssessment = nil
	})

	res := invHealthInertiaGet(t, client.ActingAs(&fx.owner), middleware.TeamPath(fx.team.Slug, "health")).
		AssertOK()
	props := decodeInertiaProps(t, res)

	var events []map[string]json.RawMessage
	if err := json.Unmarshal(props["events"], &events); err != nil {
		t.Fatalf("decode events: %v (raw=%s)", err, string(props["events"]))
	}
	if len(events) == 0 {
		t.Fatalf("expected seeded health event in props.events")
	}
	assertRawJSONNull(t, "events[0].aiAssessment", events[0]["aiAssessment"])
}

func TestInvestorPortfolioSerializesAbsentLatestActivityAsNull(t *testing.T) {
	client := tests.New(t)
	owner := client.Create(factories.User)
	investor := client.Create(factories.User)
	team := client.Create(factories.Team)
	farmOpsSeedMember(t, client, team, owner, enums.TeamRoleOwner.String())
	farmOpsSeedMember(t, client, team, investor, enums.TeamRoleInvestor.String())
	farmOpsSetPlan(t, client, &team, enums.WorkspacePlanInvestor, &owner)

	farm := client.Create(factories.Farm, func(f *models.Farm) {
		f.TeamID = team.ID
	})
	cycle := client.Create(factories.ProductionCycle, func(c *models.ProductionCycle) {
		c.TeamID = team.ID
		c.FarmID = farm.ID
		c.PlannedStartOn = date.Today(client.Context())
	})
	agr := models.InvestorAgreement{
		TeamID:                        team.ID,
		InvestorID:                    investor.ID,
		FarmID:                        farm.ID,
		ProductionCycleID:             &cycle.ID,
		Title:                         "No Activity Yet",
		Status:                        enums.InvestorAgreementStatusActive.String(),
		Currency:                      "NGN",
		AmountCommittedMinor:          100000,
		AmountFundedMinor:             100000,
		CapitalRecoveryRule:           enums.CapitalRecoveryRuleCapitalFirst.String(),
		InvestorProfitSharePercentage: 40,
		FarmProfitSharePercentage:     60,
	}
	if err := model.Create(client.Context(), &agr); err != nil {
		t.Fatalf("create agreement: %v", err)
	}

	res := farmOpsInertiaGet(client.ActingAs(&investor), "/my-investments").AssertOK()
	props := decodeInertiaProps(t, res)

	var farms []struct {
		Agreements []map[string]json.RawMessage `json:"agreements"`
	}
	if err := json.Unmarshal(props["farms"], &farms); err != nil {
		t.Fatalf("decode portfolio farms: %v (raw=%s)", err, string(props["farms"]))
	}
	if len(farms) == 0 || len(farms[0].Agreements) == 0 {
		t.Fatalf("expected investor agreement in portfolio farms, got %s", string(props["farms"]))
	}
	assertRawJSONNull(t, "farms[0].agreements[0].latestActivity", farms[0].Agreements[0]["latestActivity"])
}

func TestTeamEditAndGuestsSerializeOptionalMapsAsNull(t *testing.T) {
	client := tests.New(t)
	owner := client.Create(factories.User)
	team := client.Find[models.Team](*owner.CurrentTeamID)

	teamRes := teamsInertiaGet(client.ActingAs(&owner), "/settings/teams/"+team.Slug).AssertOK()
	teamProps := decodeInertiaProps(t, teamRes)
	assertRawJSONNull(t, "teams.edit.phoneCountries", teamProps["phoneCountries"])

	guestClient := tests.New(t)
	loginRes := farmOpsInertiaGet(guestClient, "/login").AssertOK()
	loginProps := decodeInertiaProps(t, loginRes)
	assertRawJSONNull(t, "login.currentTeamFeatures", loginProps["currentTeamFeatures"])
}
