package enums

import (
	"encoding/json"
	"reflect"
	"testing"
)

type enumTestCase[T interface {
	~string
	String() string
	Valid() bool
	Label() string
}] struct {
	name      string
	values    []T
	strValues []string
	expected  []Option
	invalid   T
}

func checkEnum[T interface {
	~string
	String() string
	Valid() bool
	Label() string
}](t *testing.T, tc enumTestCase[T]) {
	t.Helper()

	t.Run(tc.name, func(t *testing.T) {
		if len(tc.values) != len(tc.expected) {
			t.Fatalf("expected %d values, got %d", len(tc.expected), len(tc.values))
		}
		if len(tc.strValues) != len(tc.expected) {
			t.Fatalf("expected %d string values, got %d", len(tc.expected), len(tc.strValues))
		}

		seen := make(map[string]bool, len(tc.values))
		for i, v := range tc.values {
			want := tc.expected[i]
			if v.String() != want.Value {
				t.Errorf("index %d: got value %q, want %q", i, v.String(), want.Value)
			}
			if tc.strValues[i] != want.Value {
				t.Errorf("index %d: got string value %q, want %q", i, tc.strValues[i], want.Value)
			}
			if !v.Valid() {
				t.Errorf("expected %q to be valid", v)
			}
			if v.Label() != want.Label {
				t.Errorf("value %q: got label %q, want %q", v, v.Label(), want.Label)
			}
			if seen[want.Value] {
				t.Errorf("duplicate value %q", want.Value)
			}
			seen[want.Value] = true
		}

		if tc.invalid.Valid() {
			t.Errorf("expected invalid value %q to return Valid()=false", tc.invalid)
		}
		if tc.invalid.Label() != "" {
			t.Errorf("expected invalid value %q to return empty label, got %q", tc.invalid, tc.invalid.Label())
		}
	})
}

func TestAll37EnumsValuesLabelsAndValidity(t *testing.T) {
	checkEnum(t, enumTestCase[AiUsageFeature]{
		name: "AiUsageFeature", values: AiUsageFeatureValues(), strValues: AiUsageFeatureStringValues(), invalid: "unknown",
		expected: []Option{
			{"assistant", "Farmwell Assistant"},
			{"whatsapp_assistant", "WhatsApp Assistant"},
			{"whatsapp_voice", "WhatsApp Voice Reply"},
			{"whatsapp_transcription", "WhatsApp Voice Transcription"},
			{"assistant_routing", "Assistant Routing"},
			{"whatsapp_intake_triage", "WhatsApp Intake Triage"},
			{"evidence_verification", "Evidence Verification"},
			{"summary_guardrails", "Summary Guardrails"},
			{"approval_risk_assessment", "Approval Risk Assessment"},
			{"health_event_assessment", "Health Event Assessment"},
			{"summary_investor_progress", "Investor Progress Summary"},
			{"summary_weekly", "Weekly Progress Summary"},
			{"summary_risk_decision", "Risk & Decision Summary"},
			{"summary_intake_cleanup", "WhatsApp Intake Cleanup"},
			{"other", "Other AI Call"},
		},
	})
	checkEnum(t, enumTestCase[ApprovalRequestStatus]{
		name: "ApprovalRequestStatus", values: ApprovalRequestStatusValues(), strValues: ApprovalRequestStatusStringValues(), invalid: "unknown",
		expected: []Option{
			{"pending", "Pending"},
			{"approved", "Approved"},
			{"rejected", "Rejected"},
			{"clarification_requested", "Clarification requested"},
			{"cancelled", "Cancelled"},
		},
	})
	checkEnum(t, enumTestCase[ApprovalRequestType]{
		name: "ApprovalRequestType", values: ApprovalRequestTypeValues(), strValues: ApprovalRequestTypeStringValues(), invalid: "unknown",
		expected: []Option{
			{"funding_release", "Funding release"},
			{"expense", "Expense"},
			{"budget_overrun", "Budget overrun"},
			{"plan_change", "Plan change"},
			{"distribution_acknowledgement", "Distribution acknowledgement"},
		},
	})
	checkEnum(t, enumTestCase[ApprovalTriggerType]{
		name: "ApprovalTriggerType", values: ApprovalTriggerTypeValues(), strValues: ApprovalTriggerTypeStringValues(), invalid: "unknown",
		expected: []Option{
			{"threshold", "Threshold"},
			{"category", "Category"},
			{"funding_release", "Funding release"},
			{"budget_overrun", "Budget overrun"},
			{"plan_change", "Plan change"},
			{"distribution_acknowledgement", "Distribution acknowledgement"},
			{"manual", "Manual"},
		},
	})
	checkEnum(t, enumTestCase[BudgetStatus]{
		name: "BudgetStatus", values: BudgetStatusValues(), strValues: BudgetStatusStringValues(), invalid: "unknown",
		expected: []Option{
			{"draft", "Draft"},
			{"approved", "Approved"},
			{"closed", "Closed"},
		},
	})
	checkEnum(t, enumTestCase[CapitalRecoveryRule]{
		name: "CapitalRecoveryRule", values: CapitalRecoveryRuleValues(), strValues: CapitalRecoveryRuleStringValues(), invalid: "unknown",
		expected: []Option{
			{"capital_first", "Capital first"},
		},
	})
	checkEnum(t, enumTestCase[CommodityRole]{
		name: "CommodityRole", values: CommodityRoleValues(), strValues: CommodityRoleStringValues(), invalid: "unknown",
		expected: []Option{
			{"primary", "Primary"},
			{"intercrop", "Intercrop"},
			{"mixed", "Mixed"},
			{"rotation", "Rotation"},
		},
	})
	checkEnum(t, enumTestCase[CropGrowthStage]{
		name: "CropGrowthStage", values: CropGrowthStageValues(), strValues: CropGrowthStageStringValues(), invalid: "unknown",
		expected: []Option{
			{"land_prep", "Land Preparation"},
			{"nursery", "Nursery"},
			{"planting", "Planting / Transplanting"},
			{"germination", "Germination / Emergence"},
			{"vegetative", "Vegetative Growth"},
			{"flowering", "Flowering"},
			{"fruiting", "Fruiting / Pod Fill"},
			{"maturity", "Maturity / Ripening"},
			{"harvesting", "Harvesting"},
			{"post_harvest", "Post-Harvest / Storage"},
		},
	})
	checkEnum(t, enumTestCase[DistributionStatus]{
		name: "DistributionStatus", values: DistributionStatusValues(), strValues: DistributionStatusStringValues(), invalid: "unknown",
		expected: []Option{
			{"pending_acknowledgement", "Pending acknowledgement"},
			{"acknowledged", "Acknowledged"},
			{"paid", "Paid"},
			{"loss_recorded", "Loss recorded"},
		},
	})
	checkEnum(t, enumTestCase[EnterpriseSubtype]{
		name: "EnterpriseSubtype", values: EnterpriseSubtypeValues(), strValues: EnterpriseSubtypeStringValues(), invalid: "unknown",
		expected: []Option{
			{"broiler", "Broilers"},
			{"layer", "Layers"},
			{"cockerel", "Cockerels"},
			{"turkey", "Turkeys"},
			{"catfish", "African Catfish"},
			{"tilapia", "Tilapia"},
			{"arable_crop", "Arable Crop"},
			{"vegetable", "Vegetables"},
			{"tree_crop", "Tree / Plantation"},
			{"mixed_livestock", "Mixed Livestock"},
			{"custom", "Custom"},
		},
	})
	checkEnum(t, enumTestCase[ExpenseStatus]{
		name: "ExpenseStatus", values: ExpenseStatusValues(), strValues: ExpenseStatusStringValues(), invalid: "unknown",
		expected: []Option{
			{"draft", "Draft"},
			{"submitted", "Submitted"},
			{"approved", "Approved"},
			{"rejected", "Rejected"},
			{"reconciled", "Reconciled"},
			{"disputed", "Disputed"},
			{"voided", "Voided"},
		},
	})
	checkEnum(t, enumTestCase[ExternalTransferDirection]{
		name: "ExternalTransferDirection", values: ExternalTransferDirectionValues(), strValues: ExternalTransferDirectionStringValues(), invalid: "unknown",
		expected: []Option{
			{"incoming", "Incoming"},
			{"outgoing", "Outgoing"},
		},
	})
	checkEnum(t, enumTestCase[ExternalTransferStatus]{
		name: "ExternalTransferStatus", values: ExternalTransferStatusValues(), strValues: ExternalTransferStatusStringValues(), invalid: "unknown",
		expected: []Option{
			{"recorded", "Recorded"},
			{"proof_attached", "Proof attached"},
			{"pending_reconciliation", "Pending reconciliation"},
			{"reconciled", "Reconciled"},
			{"disputed", "Disputed"},
			{"voided", "Voided"},
		},
	})
	checkEnum(t, enumTestCase[FarmActivityStatus]{
		name: "FarmActivityStatus", values: FarmActivityStatusValues(), strValues: FarmActivityStatusStringValues(), invalid: "unknown",
		expected: []Option{
			{"planned", "Planned"},
			{"in_progress", "In progress"},
			{"completed", "Completed"},
			{"delayed", "Delayed"},
			{"blocked", "Blocked"},
			{"skipped", "Skipped"},
			{"changed", "Changed"},
		},
	})
	checkEnum(t, enumTestCase[FarmTaskStatus]{
		name: "FarmTaskStatus", values: FarmTaskStatusValues(), strValues: FarmTaskStatusStringValues(), invalid: "unknown",
		expected: []Option{
			{"planned", "Planned"},
			{"in_progress", "In progress"},
			{"completed", "Completed"},
			{"delayed", "Delayed"},
			{"blocked", "Blocked"},
			{"skipped", "Skipped"},
			{"cancelled", "Cancelled"},
		},
	})
	checkEnum(t, enumTestCase[FarmType]{
		name: "FarmType", values: FarmTypeValues(), strValues: FarmTypeStringValues(), invalid: "unknown",
		expected: []Option{
			{"crop", "Crop"},
			{"livestock", "Livestock"},
			{"poultry", "Poultry"},
			{"aquaculture", "Aquaculture"},
			{"plantation", "Plantation"},
			{"mixed", "Mixed"},
			{"other", "Other"},
		},
	})
	checkEnum(t, enumTestCase[FundingPhaseStatus]{
		name: "FundingPhaseStatus", values: FundingPhaseStatusValues(), strValues: FundingPhaseStatusStringValues(), invalid: "unknown",
		expected: []Option{
			{"draft", "Draft"},
			{"requested", "Requested"},
			{"approved", "Approved"},
			{"released_externally", "Released externally"},
			{"partially_spent", "Partially spent"},
			{"complete", "Complete"},
			{"reconciled", "Reconciled"},
			{"closed", "Closed"},
		},
	})
	checkEnum(t, enumTestCase[HarvestRecordStatus]{
		name: "HarvestRecordStatus", values: HarvestRecordStatusValues(), strValues: HarvestRecordStatusStringValues(), invalid: "unknown",
		expected: []Option{
			{"recorded", "Recorded"},
			{"stored", "Stored"},
			{"partially_sold", "Partially sold"},
			{"sold", "Sold"},
			{"loss", "Loss"},
		},
	})
	checkEnum(t, enumTestCase[HarvestStage]{
		name: "HarvestStage", values: HarvestStageValues(), strValues: HarvestStageStringValues(), invalid: "unknown",
		expected: []Option{
			{"single", "Single"},
			{"recurring", "Recurring"},
			{"cutting", "Cutting"},
			{"gathering", "Gathering"},
			{"threshing", "Threshing"},
			{"bagging", "Bagging"},
			{"storage", "Storage"},
			{"final", "Final"},
		},
	})
	checkEnum(t, enumTestCase[HealthEventStatus]{
		name: "HealthEventStatus", values: HealthEventStatusValues(), strValues: HealthEventStatusStringValues(), invalid: "unknown",
		expected: []Option{
			{"scheduled", "Scheduled"},
			{"completed", "Completed"},
			{"skipped", "Skipped"},
			{"overdue", "Overdue"},
		},
	})
	checkEnum(t, enumTestCase[HealthEventType]{
		name: "HealthEventType", values: HealthEventTypeValues(), strValues: HealthEventTypeStringValues(), invalid: "unknown",
		expected: []Option{
			{"vaccination", "Vaccination"},
			{"medication", "Medication"},
			{"deworming", "Deworming"},
			{"biosecurity", "Biosecurity / Disinfection"},
			{"water_treatment", "Water Treatment / Prophylaxis"},
			{"crop_protection", "Crop Spraying / Protection"},
			{"vet_visit", "Vet / Agronomist Visit"},
			{"mortality_investigation", "Mortality Investigation"},
		},
	})
	checkEnum(t, enumTestCase[InventoryCategory]{
		name: "InventoryCategory", values: InventoryCategoryValues(), strValues: InventoryCategoryStringValues(), invalid: "unknown",
		expected: []Option{
			{"feed", "Feed"},
			{"seed", "Seeds & Stock"},
			{"fertilizer", "Fertilizer"},
			{"agrochemical", "Herbicides & Pesticides"},
			{"medication", "Medication"},
			{"vaccine", "Vaccines"},
			{"packaging", "Packaging & Crates"},
			{"fuel", "Fuel & Energy"},
			{"equipment", "Tools & Equipment"},
			{"other", "Other"},
		},
	})
	checkEnum(t, enumTestCase[InventoryMovementType]{
		name: "InventoryMovementType", values: InventoryMovementTypeValues(), strValues: InventoryMovementTypeStringValues(), invalid: "unknown",
		expected: []Option{
			{"purchase", "Restock / Purchase"},
			{"usage", "Daily Usage"},
			{"adjustment", "Stock Adjustment"},
			{"spoilage", "Spoilage / Loss"},
			{"transfer", "Transfer Out"},
		},
	})
	checkEnum(t, enumTestCase[InvestorAgreementStatus]{
		name: "InvestorAgreementStatus", values: InvestorAgreementStatusValues(), strValues: InvestorAgreementStatusStringValues(), invalid: "unknown",
		expected: []Option{
			{"draft", "Draft"},
			{"active", "Active"},
			{"suspended", "Suspended"},
			{"completed", "Completed"},
			{"cancelled", "Cancelled"},
		},
	})
	checkEnum(t, enumTestCase[InvestorVisibilityStatus]{
		name: "InvestorVisibilityStatus", values: InvestorVisibilityStatusValues(), strValues: InvestorVisibilityStatusStringValues(), invalid: "unknown",
		expected: []Option{
			{"private", "Private"},
			{"pending_approval", "Pending approval"},
			{"approved", "Approved"},
			{"rejected", "Rejected"},
			{"clarification_requested", "Clarification requested"},
		},
	})
	checkEnum(t, enumTestCase[PestPressure]{
		name: "PestPressure", values: PestPressureValues(), strValues: PestPressureStringValues(), invalid: "unknown",
		expected: []Option{
			{"none", "None"},
			{"low", "Low"},
			{"moderate", "Moderate"},
			{"high", "High"},
		},
	})
	checkEnum(t, enumTestCase[PlatformRole]{
		name: "PlatformRole", values: PlatformRoleValues(), strValues: PlatformRoleStringValues(), invalid: "unknown",
		expected: []Option{
			{"super_admin", "Super Admin"},
		},
	})
	checkEnum(t, enumTestCase[ProductionCycleStatus]{
		name: "ProductionCycleStatus", values: ProductionCycleStatusValues(), strValues: ProductionCycleStatusStringValues(), invalid: "unknown",
		expected: []Option{
			{"draft", "Draft"},
			{"planned", "Planned"},
			{"active", "Active"},
			{"delayed", "Delayed"},
			{"changed", "Changed"},
			{"completed", "Completed"},
			{"closed", "Closed"},
			{"cancelled", "Cancelled"},
		},
	})
	checkEnum(t, enumTestCase[ProductionLogDomain]{
		name: "ProductionLogDomain", values: ProductionLogDomainValues(), strValues: ProductionLogDomainStringValues(), invalid: "unknown",
		expected: []Option{
			{"poultry", "Poultry"},
			{"crop", "Crop"},
			{"aquaculture", "Fish / Aquaculture"},
			{"general", "General"},
		},
	})
	checkEnum(t, enumTestCase[ProductionPlanChangeType]{
		name: "ProductionPlanChangeType", values: ProductionPlanChangeTypeValues(), strValues: ProductionPlanChangeTypeStringValues(), invalid: "unknown",
		expected: []Option{
			{"schedule", "Schedule"},
			{"commodity_mix", "Commodity mix"},
			{"production_method", "Production method"},
			{"unit_allocation", "Unit allocation"},
			{"expected_output", "Expected output"},
			{"budget_impact", "Budget impact"},
			{"risk_decision", "Risk or decision"},
			{"other", "Other"},
		},
	})
	checkEnum(t, enumTestCase[ProductionUnitType]{
		name: "ProductionUnitType", values: ProductionUnitTypeValues(), strValues: ProductionUnitTypeStringValues(), invalid: "unknown",
		expected: []Option{
			{"field", "Field"},
			{"plot", "Plot"},
			{"greenhouse", "Greenhouse"},
			{"pen", "Pen"},
			{"pond", "Pond"},
			{"house", "House"},
			{"other", "Other"},
		},
	})
	checkEnum(t, enumTestCase[SalePaymentStatus]{
		name: "SalePaymentStatus", values: SalePaymentStatusValues(), strValues: SalePaymentStatusStringValues(), invalid: "unknown",
		expected: []Option{
			{"pending", "Pending"},
			{"partially_paid", "Partially paid"},
			{"paid", "Paid"},
			{"reconciled", "Reconciled"},
		},
	})
	checkEnum(t, enumTestCase[TeamPermission]{
		name: "TeamPermission", values: TeamPermissionValues(), strValues: TeamPermissionStringValues(), invalid: "unknown",
		expected: []Option{
			{"team:update", "Update team"},
			{"team:delete", "Delete team"},
			{"member:add", "Add member"},
			{"member:update", "Update member"},
			{"member:remove", "Remove member"},
			{"invitation:create", "Create invitation"},
			{"invitation:cancel", "Cancel invitation"},
			{"settings:manage", "Manage settings"},
			{"audit-events:view", "View audit events"},
			{"farm-operations:view", "View farm operations"},
			{"farm-operations:manage", "Manage farm operations"},
			{"field-work:manage", "Manage field work"},
			{"finance:view", "View finance"},
			{"finance:manage", "Manage finance"},
			{"investor-portal:view", "View investor portal"},
			{"investor-agreements:view", "View investor agreements"},
			{"investor-agreements:manage", "Manage investor agreements"},
			{"approval-requests:view", "View approval requests"},
			{"approval-requests:manage", "Manage approval requests"},
		},
	})
	checkEnum(t, enumTestCase[TeamRole]{
		name: "TeamRole", values: TeamRoleValues(), strValues: TeamRoleStringValues(), invalid: "unknown",
		expected: []Option{
			{"owner", "Owner"},
			{"admin", "Admin"},
			{"member", "Member"},
			{"operator", "Operator"},
			{"investor", "Investor"},
		},
	})
	checkEnum(t, enumTestCase[TransferReconciliationStatus]{
		name: "TransferReconciliationStatus", values: TransferReconciliationStatusValues(), strValues: TransferReconciliationStatusStringValues(), invalid: "unknown",
		expected: []Option{
			{"matched", "Matched"},
			{"partially_matched", "Partially matched"},
			{"unmatched", "Unmatched"},
		},
	})
	checkEnum(t, enumTestCase[WhatsappIntakeStatus]{
		name: "WhatsappIntakeStatus", values: WhatsappIntakeStatusValues(), strValues: WhatsappIntakeStatusStringValues(), invalid: "unknown",
		expected: []Option{
			{"pending", "Pending review"},
			{"converted", "Converted"},
			{"rejected", "Rejected"},
			{"needs_clarification", "Needs clarification"},
		},
	})
	checkEnum(t, enumTestCase[WorkspacePlan]{
		name: "WorkspacePlan", values: WorkspacePlanValues(), strValues: WorkspacePlanStringValues(), invalid: "unknown",
		expected: []Option{
			{"starter", "Starter (Free)"},
			{"pro", "Pro Farm"},
			{"investor", "Investor / Pilot"},
		},
	})
}

func TestEnumDomainHelpers(t *testing.T) {
	if got := AiUsageFeatureForAssistantChannel("whatsapp"); got != AiUsageFeatureWhatsappAssistant {
		t.Errorf("whatsapp channel: got %q", got)
	}
	if got := AiUsageFeatureForAssistantChannel("web"); got != AiUsageFeatureAssistant {
		t.Errorf("web channel: got %q", got)
	}
	summaryMap := map[string]AiUsageFeature{
		"investor_progress": AiUsageFeatureSummaryInvestorProgress,
		"weekly":            AiUsageFeatureSummaryWeekly,
		"risk_decision":     AiUsageFeatureSummaryRiskDecision,
		"intake_cleanup":    AiUsageFeatureSummaryIntakeCleanup,
		"anything_else":     AiUsageFeatureOther,
	}
	for input, want := range summaryMap {
		if got := AiUsageFeatureFromSummaryType(input); got != want {
			t.Errorf("summary type %q: got %q, want %q", input, got, want)
		}
	}

	wantSpendable := []string{"draft", "submitted", "approved", "reconciled"}
	if got := ExpenseStatusSpendableValues(); !reflect.DeepEqual(got, wantSpendable) {
		t.Errorf("ExpenseStatusSpendableValues = %v, want %v", got, wantSpendable)
	}

	wantProgress := []CropGrowthStageOption{
		{"land_prep", "Land Preparation", 10},
		{"nursery", "Nursery", 20},
		{"planting", "Planting / Transplanting", 30},
		{"germination", "Germination / Emergence", 40},
		{"vegetative", "Vegetative Growth", 55},
		{"flowering", "Flowering", 70},
		{"fruiting", "Fruiting / Pod Fill", 80},
		{"maturity", "Maturity / Ripening", 90},
		{"harvesting", "Harvesting", 95},
		{"post_harvest", "Post-Harvest / Storage", 100},
	}
	if got := CropGrowthStageOptions(); !reflect.DeepEqual(got, wantProgress) {
		t.Errorf("CropGrowthStageOptions = %v, want %v", got, wantProgress)
	}

	if got := EnterpriseSubtypeBroiler.FarmType(); got != FarmTypePoultry {
		t.Errorf("broiler farm type = %q", got)
	}
	if got := EnterpriseSubtypeCatfish.FarmType(); got != FarmTypeAquaculture {
		t.Errorf("catfish farm type = %q", got)
	}
	if got := EnterpriseSubtypeArableCrop.FarmType(); got != FarmTypeCrop {
		t.Errorf("arable crop farm type = %q", got)
	}
	if got := EnterpriseSubtypeTreeCrop.FarmType(); got != FarmTypePlantation {
		t.Errorf("tree crop farm type = %q", got)
	}
	if got := EnterpriseSubtypeMixedLivestock.FarmType(); got != FarmTypeLivestock {
		t.Errorf("mixed livestock farm type = %q", got)
	}
	if got := EnterpriseSubtypeCustom.FarmType(); got != FarmTypeMixed {
		t.Errorf("custom farm type = %q", got)
	}
	if len(EnterpriseSubtypeOptions()) != 11 {
		t.Errorf("expected 11 EnterpriseSubtypeOptions")
	}

	for _, status := range FarmTaskStatusValues() {
		want := status == FarmTaskStatusDelayed ||
			status == FarmTaskStatusBlocked ||
			status == FarmTaskStatusSkipped ||
			status == FarmTaskStatusCancelled
		if status.RequiresReason() != want {
			t.Errorf("FarmTaskStatus(%q).RequiresReason() = %v, want %v", status, status.RequiresReason(), want)
		}
	}

	wantSlugs := map[InventoryCategory]string{
		InventoryCategoryFeed:         "feeding",
		InventoryCategorySeed:         "seeds-stock",
		InventoryCategoryFertilizer:   "fertilizers",
		InventoryCategoryAgrochemical: "pest-control",
		InventoryCategoryMedication:   "health-care",
		InventoryCategoryVaccine:      "health-care",
		InventoryCategoryPackaging:    "harvest-output-handling",
		InventoryCategoryFuel:         "contingency",
		InventoryCategoryEquipment:    "tools",
		InventoryCategoryOther:        "contingency",
	}
	for cat, want := range wantSlugs {
		if got := cat.ExpenseCategorySlug(); got != want {
			t.Errorf("InventoryCategory(%q).ExpenseCategorySlug() = %q, want %q", cat, got, want)
		}
	}

	for _, mt := range InventoryMovementTypeValues() {
		want := mt == InventoryMovementTypeUsage ||
			mt == InventoryMovementTypeSpoilage ||
			mt == InventoryMovementTypeTransfer
		if mt.IsDeduction() != want {
			t.Errorf("InventoryMovementType(%q).IsDeduction() = %v, want %v", mt, mt.IsDeduction(), want)
		}
	}

	if got := ProductionLogDomainFromFarmType(FarmTypePoultry); got != ProductionLogDomainPoultry {
		t.Errorf("poultry domain = %q", got)
	}
	if got := ProductionLogDomainFromFarmType(FarmTypeAquaculture); got != ProductionLogDomainAquaculture {
		t.Errorf("aquaculture domain = %q", got)
	}
	if got := ProductionLogDomainFromFarmType(FarmTypeCrop); got != ProductionLogDomainCrop {
		t.Errorf("crop domain = %q", got)
	}
	if got := ProductionLogDomainFromFarmType(FarmTypePlantation); got != ProductionLogDomainCrop {
		t.Errorf("plantation domain = %q", got)
	}
	if got := ProductionLogDomainFromFarmType(FarmTypeLivestock); got != ProductionLogDomainGeneral {
		t.Errorf("livestock domain = %q", got)
	}
	if got := ProductionLogDomainFromFarmType(FarmTypeMixed); got != ProductionLogDomainGeneral {
		t.Errorf("mixed domain = %q", got)
	}
	if got := ProductionLogDomainFromFarmType(FarmTypeOther); got != ProductionLogDomainGeneral {
		t.Errorf("other domain = %q", got)
	}
}

func TestTeamRolePermissionsAndHierarchy(t *testing.T) {
	if len(TeamRoleOwner.Permissions()) != 19 {
		t.Errorf("owner should have 19 permissions, got %d", len(TeamRoleOwner.Permissions()))
	}
	if len(TeamRoleAdmin.Permissions()) != 13 {
		t.Errorf("admin should have 13 permissions, got %d", len(TeamRoleAdmin.Permissions()))
	}
	for _, forbidden := range []TeamPermission{
		TeamPermissionDeleteTeam,
		TeamPermissionAddMember,
		TeamPermissionUpdateMember,
		TeamPermissionRemoveMember,
		TeamPermissionViewAuditEvents,
		TeamPermissionViewInvestorPortal,
	} {
		if TeamRoleAdmin.HasPermission(forbidden) {
			t.Errorf("admin must not have %q", forbidden)
		}
	}
	if !TeamRoleMember.HasPermission(TeamPermissionViewFarmOperations) || len(TeamRoleMember.Permissions()) != 1 {
		t.Errorf("member permissions mismatch: %v", TeamRoleMember.Permissions())
	}
	if !TeamRoleOperator.HasPermission(TeamPermissionManageFieldWork) || len(TeamRoleOperator.Permissions()) != 1 {
		t.Errorf("operator permissions mismatch: %v", TeamRoleOperator.Permissions())
	}
	if !TeamRoleInvestor.HasPermission(TeamPermissionViewInvestorPortal) || len(TeamRoleInvestor.Permissions()) != 1 {
		t.Errorf("investor permissions mismatch: %v", TeamRoleInvestor.Permissions())
	}

	if !TeamRoleOwner.IsAtLeast(TeamRoleAdmin) || TeamRoleAdmin.IsAtLeast(TeamRoleOwner) {
		t.Errorf("owner/admin hierarchy mismatch")
	}
	if !TeamRoleMember.IsAtLeast(TeamRoleOperator) || !TeamRoleOperator.IsAtLeast(TeamRoleMember) {
		t.Errorf("member and operator should share level 1")
	}
	if !TeamRoleOperator.IsAtLeast(TeamRoleInvestor) || TeamRoleInvestor.IsAtLeast(TeamRoleMember) {
		t.Errorf("investor hierarchy mismatch")
	}

	assignable := TeamRoleAssignable()
	wantAssignable := []Option{
		{"admin", "Admin"},
		{"member", "Member"},
		{"operator", "Operator"},
		{"investor", "Investor"},
	}
	if !reflect.DeepEqual(assignable, wantAssignable) {
		t.Errorf("TeamRoleAssignable() = %v, want %v", assignable, wantAssignable)
	}

	mutated := TeamRoleOwner.Permissions()
	mutated[0] = "tampered"
	if TeamRoleOwner.Permissions()[0] != TeamPermissionUpdateTeam {
		t.Errorf("TeamRoleOwner.Permissions() returned mutable backing slice")
	}
}

func TestWorkspacePlanLimitsAndSummaryJSON(t *testing.T) {
	starter := WorkspacePlanStarter.Summary()
	if starter.MaxFarms == nil || *starter.MaxFarms != 1 {
		t.Fatalf("starter maxFarms = %v, want 1", starter.MaxFarms)
	}
	if starter.MaxMembers == nil || *starter.MaxMembers != 2 {
		t.Fatalf("starter maxMembers = %v, want 2", starter.MaxMembers)
	}
	if starter.AllowsPhoneInvitations || starter.AllowsAiSummaries || starter.AllowsInvestorMode || starter.AllowsAssistant {
		t.Errorf("starter should disallow paid features: %+v", starter)
	}

	pro := WorkspacePlanPro.Summary()
	if pro.MaxFarms != nil || pro.MaxMembers != nil {
		t.Errorf("pro should have unlimited farms/members: %+v", pro)
	}
	if !pro.AllowsPhoneInvitations || !pro.AllowsAssistant || pro.AllowsAiSummaries || pro.AllowsInvestorMode {
		t.Errorf("pro feature flags mismatch: %+v", pro)
	}

	investor := WorkspacePlanInvestor.Summary()
	if investor.MaxFarms != nil || investor.MaxMembers != nil {
		t.Errorf("investor should have unlimited farms/members: %+v", investor)
	}
	if !investor.AllowsPhoneInvitations || !investor.AllowsAssistant || !investor.AllowsAiSummaries || !investor.AllowsInvestorMode {
		t.Errorf("investor feature flags mismatch: %+v", investor)
	}

	raw, err := json.Marshal(starter)
	if err != nil {
		t.Fatalf("marshal summary: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal summary: %v", err)
	}
	for _, key := range []string{
		"key", "label", "description", "maxFarms", "maxMembers",
		"allowsPhoneInvitations", "allowsAiSummaries", "allowsInvestorMode", "allowsAssistant",
	} {
		if _, ok := decoded[key]; !ok {
			t.Errorf("missing JSON key %q in WorkspacePlanSummary", key)
		}
	}

	if len(WorkspacePlanOptions()) != 3 {
		t.Errorf("expected 3 WorkspacePlanOptions")
	}
}

func TestOptionHelpersReturnDefensiveCopies(t *testing.T) {
	vals := ExpenseStatusValues()
	vals[0] = "mutated"
	if ExpenseStatusValues()[0] != ExpenseStatusDraft {
		t.Errorf("Values() must return a defensive copy")
	}
	if len(AiUsageFeatureOptions()) != 15 {
		t.Errorf("expected 15 AiUsageFeatureOptions")
	}
	if len(BudgetStatusOptions()) != 3 {
		t.Errorf("expected 3 BudgetStatusOptions")
	}
}
