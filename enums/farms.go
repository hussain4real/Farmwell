package enums

type CommodityRole string

const (
	CommodityRolePrimary   CommodityRole = "primary"
	CommodityRoleIntercrop CommodityRole = "intercrop"
	CommodityRoleMixed     CommodityRole = "mixed"
	CommodityRoleRotation  CommodityRole = "rotation"
)

var allCommodityRoles = []CommodityRole{
	CommodityRolePrimary,
	CommodityRoleIntercrop,
	CommodityRoleMixed,
	CommodityRoleRotation,
}

func CommodityRoleValues() []CommodityRole {
	return cloneSlice(allCommodityRoles)
}

func CommodityRoleStringValues() []string {
	return stringValues(allCommodityRoles)
}

func CommodityRoleOptions() []Option {
	return buildOptions(allCommodityRoles, CommodityRole.Label)
}

func (r CommodityRole) String() string {
	return string(r)
}

func (r CommodityRole) Valid() bool {
	switch r {
	case CommodityRolePrimary, CommodityRoleIntercrop, CommodityRoleMixed, CommodityRoleRotation:
		return true
	default:
		return false
	}
}

func (r CommodityRole) Label() string {
	switch r {
	case CommodityRolePrimary:
		return "Primary"
	case CommodityRoleIntercrop:
		return "Intercrop"
	case CommodityRoleMixed:
		return "Mixed"
	case CommodityRoleRotation:
		return "Rotation"
	default:
		return ""
	}
}

type CropGrowthStage string

const (
	CropGrowthStageLandPrep    CropGrowthStage = "land_prep"
	CropGrowthStageNursery     CropGrowthStage = "nursery"
	CropGrowthStagePlanting    CropGrowthStage = "planting"
	CropGrowthStageGermination CropGrowthStage = "germination"
	CropGrowthStageVegetative  CropGrowthStage = "vegetative"
	CropGrowthStageFlowering   CropGrowthStage = "flowering"
	CropGrowthStageFruiting    CropGrowthStage = "fruiting"
	CropGrowthStageMaturity    CropGrowthStage = "maturity"
	CropGrowthStageHarvesting  CropGrowthStage = "harvesting"
	CropGrowthStagePostHarvest CropGrowthStage = "post_harvest"
)

var allCropGrowthStages = []CropGrowthStage{
	CropGrowthStageLandPrep,
	CropGrowthStageNursery,
	CropGrowthStagePlanting,
	CropGrowthStageGermination,
	CropGrowthStageVegetative,
	CropGrowthStageFlowering,
	CropGrowthStageFruiting,
	CropGrowthStageMaturity,
	CropGrowthStageHarvesting,
	CropGrowthStagePostHarvest,
}

type CropGrowthStageOption struct {
	Value    string `json:"value"`
	Label    string `json:"label"`
	Progress int    `json:"progress"`
}

func CropGrowthStageValues() []CropGrowthStage {
	return cloneSlice(allCropGrowthStages)
}

func CropGrowthStageStringValues() []string {
	return stringValues(allCropGrowthStages)
}

func CropGrowthStageOptions() []CropGrowthStageOption {
	out := make([]CropGrowthStageOption, len(allCropGrowthStages))
	for i, s := range allCropGrowthStages {
		out[i] = CropGrowthStageOption{
			Value:    string(s),
			Label:    s.Label(),
			Progress: s.ProgressPercentage(),
		}
	}

	return out
}

func (s CropGrowthStage) String() string {
	return string(s)
}

func (s CropGrowthStage) Valid() bool {
	switch s {
	case CropGrowthStageLandPrep,
		CropGrowthStageNursery,
		CropGrowthStagePlanting,
		CropGrowthStageGermination,
		CropGrowthStageVegetative,
		CropGrowthStageFlowering,
		CropGrowthStageFruiting,
		CropGrowthStageMaturity,
		CropGrowthStageHarvesting,
		CropGrowthStagePostHarvest:
		return true
	default:
		return false
	}
}

func (s CropGrowthStage) Label() string {
	switch s {
	case CropGrowthStageLandPrep:
		return "Land Preparation"
	case CropGrowthStageNursery:
		return "Nursery"
	case CropGrowthStagePlanting:
		return "Planting / Transplanting"
	case CropGrowthStageGermination:
		return "Germination / Emergence"
	case CropGrowthStageVegetative:
		return "Vegetative Growth"
	case CropGrowthStageFlowering:
		return "Flowering"
	case CropGrowthStageFruiting:
		return "Fruiting / Pod Fill"
	case CropGrowthStageMaturity:
		return "Maturity / Ripening"
	case CropGrowthStageHarvesting:
		return "Harvesting"
	case CropGrowthStagePostHarvest:
		return "Post-Harvest / Storage"
	default:
		return ""
	}
}

func (s CropGrowthStage) ProgressPercentage() int {
	switch s {
	case CropGrowthStageLandPrep:
		return 10
	case CropGrowthStageNursery:
		return 20
	case CropGrowthStagePlanting:
		return 30
	case CropGrowthStageGermination:
		return 40
	case CropGrowthStageVegetative:
		return 55
	case CropGrowthStageFlowering:
		return 70
	case CropGrowthStageFruiting:
		return 80
	case CropGrowthStageMaturity:
		return 90
	case CropGrowthStageHarvesting:
		return 95
	case CropGrowthStagePostHarvest:
		return 100
	default:
		return 0
	}
}

type EnterpriseSubtype string

const (
	EnterpriseSubtypeBroiler        EnterpriseSubtype = "broiler"
	EnterpriseSubtypeLayer          EnterpriseSubtype = "layer"
	EnterpriseSubtypeCockerel       EnterpriseSubtype = "cockerel"
	EnterpriseSubtypeTurkey         EnterpriseSubtype = "turkey"
	EnterpriseSubtypeCatfish        EnterpriseSubtype = "catfish"
	EnterpriseSubtypeTilapia        EnterpriseSubtype = "tilapia"
	EnterpriseSubtypeArableCrop     EnterpriseSubtype = "arable_crop"
	EnterpriseSubtypeVegetable      EnterpriseSubtype = "vegetable"
	EnterpriseSubtypeTreeCrop       EnterpriseSubtype = "tree_crop"
	EnterpriseSubtypeMixedLivestock EnterpriseSubtype = "mixed_livestock"
	EnterpriseSubtypeCustom         EnterpriseSubtype = "custom"
)

var allEnterpriseSubtypes = []EnterpriseSubtype{
	EnterpriseSubtypeBroiler,
	EnterpriseSubtypeLayer,
	EnterpriseSubtypeCockerel,
	EnterpriseSubtypeTurkey,
	EnterpriseSubtypeCatfish,
	EnterpriseSubtypeTilapia,
	EnterpriseSubtypeArableCrop,
	EnterpriseSubtypeVegetable,
	EnterpriseSubtypeTreeCrop,
	EnterpriseSubtypeMixedLivestock,
	EnterpriseSubtypeCustom,
}

type EnterpriseSubtypeOption struct {
	Value    string `json:"value"`
	Label    string `json:"label"`
	FarmType string `json:"farmType"`
}

func EnterpriseSubtypeValues() []EnterpriseSubtype {
	return cloneSlice(allEnterpriseSubtypes)
}

func EnterpriseSubtypeStringValues() []string {
	return stringValues(allEnterpriseSubtypes)
}

func EnterpriseSubtypeOptions() []EnterpriseSubtypeOption {
	out := make([]EnterpriseSubtypeOption, len(allEnterpriseSubtypes))
	for i, st := range allEnterpriseSubtypes {
		out[i] = EnterpriseSubtypeOption{
			Value:    string(st),
			Label:    st.Label(),
			FarmType: string(st.FarmType()),
		}
	}

	return out
}

func (s EnterpriseSubtype) String() string {
	return string(s)
}

func (s EnterpriseSubtype) Valid() bool {
	switch s {
	case EnterpriseSubtypeBroiler,
		EnterpriseSubtypeLayer,
		EnterpriseSubtypeCockerel,
		EnterpriseSubtypeTurkey,
		EnterpriseSubtypeCatfish,
		EnterpriseSubtypeTilapia,
		EnterpriseSubtypeArableCrop,
		EnterpriseSubtypeVegetable,
		EnterpriseSubtypeTreeCrop,
		EnterpriseSubtypeMixedLivestock,
		EnterpriseSubtypeCustom:
		return true
	default:
		return false
	}
}

func (s EnterpriseSubtype) Label() string {
	switch s {
	case EnterpriseSubtypeBroiler:
		return "Broilers"
	case EnterpriseSubtypeLayer:
		return "Layers"
	case EnterpriseSubtypeCockerel:
		return "Cockerels"
	case EnterpriseSubtypeTurkey:
		return "Turkeys"
	case EnterpriseSubtypeCatfish:
		return "African Catfish"
	case EnterpriseSubtypeTilapia:
		return "Tilapia"
	case EnterpriseSubtypeArableCrop:
		return "Arable Crop"
	case EnterpriseSubtypeVegetable:
		return "Vegetables"
	case EnterpriseSubtypeTreeCrop:
		return "Tree / Plantation"
	case EnterpriseSubtypeMixedLivestock:
		return "Mixed Livestock"
	case EnterpriseSubtypeCustom:
		return "Custom"
	default:
		return ""
	}
}

func (s EnterpriseSubtype) FarmType() FarmType {
	switch s {
	case EnterpriseSubtypeBroiler,
		EnterpriseSubtypeLayer,
		EnterpriseSubtypeCockerel,
		EnterpriseSubtypeTurkey:
		return FarmTypePoultry
	case EnterpriseSubtypeCatfish, EnterpriseSubtypeTilapia:
		return FarmTypeAquaculture
	case EnterpriseSubtypeArableCrop, EnterpriseSubtypeVegetable:
		return FarmTypeCrop
	case EnterpriseSubtypeTreeCrop:
		return FarmTypePlantation
	case EnterpriseSubtypeMixedLivestock:
		return FarmTypeLivestock
	case EnterpriseSubtypeCustom:
		return FarmTypeMixed
	default:
		return ""
	}
}

type FarmActivityStatus string

const (
	FarmActivityStatusPlanned    FarmActivityStatus = "planned"
	FarmActivityStatusInProgress FarmActivityStatus = "in_progress"
	FarmActivityStatusCompleted  FarmActivityStatus = "completed"
	FarmActivityStatusDelayed    FarmActivityStatus = "delayed"
	FarmActivityStatusBlocked    FarmActivityStatus = "blocked"
	FarmActivityStatusSkipped    FarmActivityStatus = "skipped"
	FarmActivityStatusChanged    FarmActivityStatus = "changed"
)

var allFarmActivityStatuses = []FarmActivityStatus{
	FarmActivityStatusPlanned,
	FarmActivityStatusInProgress,
	FarmActivityStatusCompleted,
	FarmActivityStatusDelayed,
	FarmActivityStatusBlocked,
	FarmActivityStatusSkipped,
	FarmActivityStatusChanged,
}

func FarmActivityStatusValues() []FarmActivityStatus {
	return cloneSlice(allFarmActivityStatuses)
}

func FarmActivityStatusStringValues() []string {
	return stringValues(allFarmActivityStatuses)
}

func FarmActivityStatusOptions() []Option {
	return buildOptions(allFarmActivityStatuses, FarmActivityStatus.Label)
}

func (s FarmActivityStatus) String() string {
	return string(s)
}

func (s FarmActivityStatus) Valid() bool {
	switch s {
	case FarmActivityStatusPlanned,
		FarmActivityStatusInProgress,
		FarmActivityStatusCompleted,
		FarmActivityStatusDelayed,
		FarmActivityStatusBlocked,
		FarmActivityStatusSkipped,
		FarmActivityStatusChanged:
		return true
	default:
		return false
	}
}

func (s FarmActivityStatus) Label() string {
	switch s {
	case FarmActivityStatusPlanned:
		return "Planned"
	case FarmActivityStatusInProgress:
		return "In progress"
	case FarmActivityStatusCompleted:
		return "Completed"
	case FarmActivityStatusDelayed:
		return "Delayed"
	case FarmActivityStatusBlocked:
		return "Blocked"
	case FarmActivityStatusSkipped:
		return "Skipped"
	case FarmActivityStatusChanged:
		return "Changed"
	default:
		return ""
	}
}

type FarmTaskStatus string

const (
	FarmTaskStatusPlanned    FarmTaskStatus = "planned"
	FarmTaskStatusInProgress FarmTaskStatus = "in_progress"
	FarmTaskStatusCompleted  FarmTaskStatus = "completed"
	FarmTaskStatusDelayed    FarmTaskStatus = "delayed"
	FarmTaskStatusBlocked    FarmTaskStatus = "blocked"
	FarmTaskStatusSkipped    FarmTaskStatus = "skipped"
	FarmTaskStatusCancelled  FarmTaskStatus = "cancelled"
)

var allFarmTaskStatuses = []FarmTaskStatus{
	FarmTaskStatusPlanned,
	FarmTaskStatusInProgress,
	FarmTaskStatusCompleted,
	FarmTaskStatusDelayed,
	FarmTaskStatusBlocked,
	FarmTaskStatusSkipped,
	FarmTaskStatusCancelled,
}

func FarmTaskStatusValues() []FarmTaskStatus {
	return cloneSlice(allFarmTaskStatuses)
}

func FarmTaskStatusStringValues() []string {
	return stringValues(allFarmTaskStatuses)
}

func FarmTaskStatusOptions() []Option {
	return buildOptions(allFarmTaskStatuses, FarmTaskStatus.Label)
}

func (s FarmTaskStatus) String() string {
	return string(s)
}

func (s FarmTaskStatus) Valid() bool {
	switch s {
	case FarmTaskStatusPlanned,
		FarmTaskStatusInProgress,
		FarmTaskStatusCompleted,
		FarmTaskStatusDelayed,
		FarmTaskStatusBlocked,
		FarmTaskStatusSkipped,
		FarmTaskStatusCancelled:
		return true
	default:
		return false
	}
}

func (s FarmTaskStatus) Label() string {
	switch s {
	case FarmTaskStatusPlanned:
		return "Planned"
	case FarmTaskStatusInProgress:
		return "In progress"
	case FarmTaskStatusCompleted:
		return "Completed"
	case FarmTaskStatusDelayed:
		return "Delayed"
	case FarmTaskStatusBlocked:
		return "Blocked"
	case FarmTaskStatusSkipped:
		return "Skipped"
	case FarmTaskStatusCancelled:
		return "Cancelled"
	default:
		return ""
	}
}

func (s FarmTaskStatus) RequiresReason() bool {
	switch s {
	case FarmTaskStatusDelayed,
		FarmTaskStatusBlocked,
		FarmTaskStatusSkipped,
		FarmTaskStatusCancelled:
		return true
	default:
		return false
	}
}

type FarmType string

const (
	FarmTypeCrop        FarmType = "crop"
	FarmTypeLivestock   FarmType = "livestock"
	FarmTypePoultry     FarmType = "poultry"
	FarmTypeAquaculture FarmType = "aquaculture"
	FarmTypePlantation  FarmType = "plantation"
	FarmTypeMixed       FarmType = "mixed"
	FarmTypeOther       FarmType = "other"
)

var allFarmTypes = []FarmType{
	FarmTypeCrop,
	FarmTypeLivestock,
	FarmTypePoultry,
	FarmTypeAquaculture,
	FarmTypePlantation,
	FarmTypeMixed,
	FarmTypeOther,
}

func FarmTypeValues() []FarmType {
	return cloneSlice(allFarmTypes)
}

func FarmTypeStringValues() []string {
	return stringValues(allFarmTypes)
}

func FarmTypeOptions() []Option {
	return buildOptions(allFarmTypes, FarmType.Label)
}

func (t FarmType) String() string {
	return string(t)
}

func (t FarmType) Valid() bool {
	switch t {
	case FarmTypeCrop,
		FarmTypeLivestock,
		FarmTypePoultry,
		FarmTypeAquaculture,
		FarmTypePlantation,
		FarmTypeMixed,
		FarmTypeOther:
		return true
	default:
		return false
	}
}

func (t FarmType) Label() string {
	switch t {
	case FarmTypeCrop:
		return "Crop"
	case FarmTypeLivestock:
		return "Livestock"
	case FarmTypePoultry:
		return "Poultry"
	case FarmTypeAquaculture:
		return "Aquaculture"
	case FarmTypePlantation:
		return "Plantation"
	case FarmTypeMixed:
		return "Mixed"
	case FarmTypeOther:
		return "Other"
	default:
		return ""
	}
}

type PestPressure string

const (
	PestPressureNone     PestPressure = "none"
	PestPressureLow      PestPressure = "low"
	PestPressureModerate PestPressure = "moderate"
	PestPressureHigh     PestPressure = "high"
)

var allPestPressures = []PestPressure{
	PestPressureNone,
	PestPressureLow,
	PestPressureModerate,
	PestPressureHigh,
}

func PestPressureValues() []PestPressure {
	return cloneSlice(allPestPressures)
}

func PestPressureStringValues() []string {
	return stringValues(allPestPressures)
}

func PestPressureOptions() []Option {
	return buildOptions(allPestPressures, PestPressure.Label)
}

func (p PestPressure) String() string {
	return string(p)
}

func (p PestPressure) Valid() bool {
	switch p {
	case PestPressureNone, PestPressureLow, PestPressureModerate, PestPressureHigh:
		return true
	default:
		return false
	}
}

func (p PestPressure) Label() string {
	switch p {
	case PestPressureNone:
		return "None"
	case PestPressureLow:
		return "Low"
	case PestPressureModerate:
		return "Moderate"
	case PestPressureHigh:
		return "High"
	default:
		return ""
	}
}

type ProductionCycleStatus string

const (
	ProductionCycleStatusDraft     ProductionCycleStatus = "draft"
	ProductionCycleStatusPlanned   ProductionCycleStatus = "planned"
	ProductionCycleStatusActive    ProductionCycleStatus = "active"
	ProductionCycleStatusDelayed   ProductionCycleStatus = "delayed"
	ProductionCycleStatusChanged   ProductionCycleStatus = "changed"
	ProductionCycleStatusCompleted ProductionCycleStatus = "completed"
	ProductionCycleStatusClosed    ProductionCycleStatus = "closed"
	ProductionCycleStatusCancelled ProductionCycleStatus = "cancelled"
)

var allProductionCycleStatuses = []ProductionCycleStatus{
	ProductionCycleStatusDraft,
	ProductionCycleStatusPlanned,
	ProductionCycleStatusActive,
	ProductionCycleStatusDelayed,
	ProductionCycleStatusChanged,
	ProductionCycleStatusCompleted,
	ProductionCycleStatusClosed,
	ProductionCycleStatusCancelled,
}

func ProductionCycleStatusValues() []ProductionCycleStatus {
	return cloneSlice(allProductionCycleStatuses)
}

func ProductionCycleStatusStringValues() []string {
	return stringValues(allProductionCycleStatuses)
}

func ProductionCycleStatusOptions() []Option {
	return buildOptions(allProductionCycleStatuses, ProductionCycleStatus.Label)
}

func (s ProductionCycleStatus) String() string {
	return string(s)
}

func (s ProductionCycleStatus) Valid() bool {
	switch s {
	case ProductionCycleStatusDraft,
		ProductionCycleStatusPlanned,
		ProductionCycleStatusActive,
		ProductionCycleStatusDelayed,
		ProductionCycleStatusChanged,
		ProductionCycleStatusCompleted,
		ProductionCycleStatusClosed,
		ProductionCycleStatusCancelled:
		return true
	default:
		return false
	}
}

func (s ProductionCycleStatus) Label() string {
	switch s {
	case ProductionCycleStatusDraft:
		return "Draft"
	case ProductionCycleStatusPlanned:
		return "Planned"
	case ProductionCycleStatusActive:
		return "Active"
	case ProductionCycleStatusDelayed:
		return "Delayed"
	case ProductionCycleStatusChanged:
		return "Changed"
	case ProductionCycleStatusCompleted:
		return "Completed"
	case ProductionCycleStatusClosed:
		return "Closed"
	case ProductionCycleStatusCancelled:
		return "Cancelled"
	default:
		return ""
	}
}

type ProductionLogDomain string

const (
	ProductionLogDomainPoultry     ProductionLogDomain = "poultry"
	ProductionLogDomainCrop        ProductionLogDomain = "crop"
	ProductionLogDomainAquaculture ProductionLogDomain = "aquaculture"
	ProductionLogDomainGeneral     ProductionLogDomain = "general"
)

var allProductionLogDomains = []ProductionLogDomain{
	ProductionLogDomainPoultry,
	ProductionLogDomainCrop,
	ProductionLogDomainAquaculture,
	ProductionLogDomainGeneral,
}

func ProductionLogDomainValues() []ProductionLogDomain {
	return cloneSlice(allProductionLogDomains)
}

func ProductionLogDomainStringValues() []string {
	return stringValues(allProductionLogDomains)
}

func ProductionLogDomainOptions() []Option {
	return buildOptions(allProductionLogDomains, ProductionLogDomain.Label)
}

func ProductionLogDomainFromFarmType(farmType FarmType) ProductionLogDomain {
	switch farmType {
	case FarmTypePoultry:
		return ProductionLogDomainPoultry
	case FarmTypeAquaculture:
		return ProductionLogDomainAquaculture
	case FarmTypeCrop, FarmTypePlantation:
		return ProductionLogDomainCrop
	default:
		return ProductionLogDomainGeneral
	}
}

func (d ProductionLogDomain) String() string {
	return string(d)
}

func (d ProductionLogDomain) Valid() bool {
	switch d {
	case ProductionLogDomainPoultry,
		ProductionLogDomainCrop,
		ProductionLogDomainAquaculture,
		ProductionLogDomainGeneral:
		return true
	default:
		return false
	}
}

func (d ProductionLogDomain) Label() string {
	switch d {
	case ProductionLogDomainPoultry:
		return "Poultry"
	case ProductionLogDomainCrop:
		return "Crop"
	case ProductionLogDomainAquaculture:
		return "Fish / Aquaculture"
	case ProductionLogDomainGeneral:
		return "General"
	default:
		return ""
	}
}

type ProductionPlanChangeType string

const (
	ProductionPlanChangeTypeSchedule         ProductionPlanChangeType = "schedule"
	ProductionPlanChangeTypeCommodityMix     ProductionPlanChangeType = "commodity_mix"
	ProductionPlanChangeTypeProductionMethod ProductionPlanChangeType = "production_method"
	ProductionPlanChangeTypeUnitAllocation   ProductionPlanChangeType = "unit_allocation"
	ProductionPlanChangeTypeExpectedOutput   ProductionPlanChangeType = "expected_output"
	ProductionPlanChangeTypeBudgetImpact     ProductionPlanChangeType = "budget_impact"
	ProductionPlanChangeTypeRiskDecision     ProductionPlanChangeType = "risk_decision"
	ProductionPlanChangeTypeOther            ProductionPlanChangeType = "other"
)

var allProductionPlanChangeTypes = []ProductionPlanChangeType{
	ProductionPlanChangeTypeSchedule,
	ProductionPlanChangeTypeCommodityMix,
	ProductionPlanChangeTypeProductionMethod,
	ProductionPlanChangeTypeUnitAllocation,
	ProductionPlanChangeTypeExpectedOutput,
	ProductionPlanChangeTypeBudgetImpact,
	ProductionPlanChangeTypeRiskDecision,
	ProductionPlanChangeTypeOther,
}

func ProductionPlanChangeTypeValues() []ProductionPlanChangeType {
	return cloneSlice(allProductionPlanChangeTypes)
}

func ProductionPlanChangeTypeStringValues() []string {
	return stringValues(allProductionPlanChangeTypes)
}

func ProductionPlanChangeTypeOptions() []Option {
	return buildOptions(allProductionPlanChangeTypes, ProductionPlanChangeType.Label)
}

func (t ProductionPlanChangeType) String() string {
	return string(t)
}

func (t ProductionPlanChangeType) Valid() bool {
	switch t {
	case ProductionPlanChangeTypeSchedule,
		ProductionPlanChangeTypeCommodityMix,
		ProductionPlanChangeTypeProductionMethod,
		ProductionPlanChangeTypeUnitAllocation,
		ProductionPlanChangeTypeExpectedOutput,
		ProductionPlanChangeTypeBudgetImpact,
		ProductionPlanChangeTypeRiskDecision,
		ProductionPlanChangeTypeOther:
		return true
	default:
		return false
	}
}

func (t ProductionPlanChangeType) Label() string {
	switch t {
	case ProductionPlanChangeTypeSchedule:
		return "Schedule"
	case ProductionPlanChangeTypeCommodityMix:
		return "Commodity mix"
	case ProductionPlanChangeTypeProductionMethod:
		return "Production method"
	case ProductionPlanChangeTypeUnitAllocation:
		return "Unit allocation"
	case ProductionPlanChangeTypeExpectedOutput:
		return "Expected output"
	case ProductionPlanChangeTypeBudgetImpact:
		return "Budget impact"
	case ProductionPlanChangeTypeRiskDecision:
		return "Risk or decision"
	case ProductionPlanChangeTypeOther:
		return "Other"
	default:
		return ""
	}
}

type ProductionUnitType string

const (
	ProductionUnitTypeField      ProductionUnitType = "field"
	ProductionUnitTypePlot       ProductionUnitType = "plot"
	ProductionUnitTypeGreenhouse ProductionUnitType = "greenhouse"
	ProductionUnitTypePen        ProductionUnitType = "pen"
	ProductionUnitTypePond       ProductionUnitType = "pond"
	ProductionUnitTypeHouse      ProductionUnitType = "house"
	ProductionUnitTypeOther      ProductionUnitType = "other"
)

var allProductionUnitTypes = []ProductionUnitType{
	ProductionUnitTypeField,
	ProductionUnitTypePlot,
	ProductionUnitTypeGreenhouse,
	ProductionUnitTypePen,
	ProductionUnitTypePond,
	ProductionUnitTypeHouse,
	ProductionUnitTypeOther,
}

func ProductionUnitTypeValues() []ProductionUnitType {
	return cloneSlice(allProductionUnitTypes)
}

func ProductionUnitTypeStringValues() []string {
	return stringValues(allProductionUnitTypes)
}

func ProductionUnitTypeOptions() []Option {
	return buildOptions(allProductionUnitTypes, ProductionUnitType.Label)
}

func (t ProductionUnitType) String() string {
	return string(t)
}

func (t ProductionUnitType) Valid() bool {
	switch t {
	case ProductionUnitTypeField,
		ProductionUnitTypePlot,
		ProductionUnitTypeGreenhouse,
		ProductionUnitTypePen,
		ProductionUnitTypePond,
		ProductionUnitTypeHouse,
		ProductionUnitTypeOther:
		return true
	default:
		return false
	}
}

func (t ProductionUnitType) Label() string {
	switch t {
	case ProductionUnitTypeField:
		return "Field"
	case ProductionUnitTypePlot:
		return "Plot"
	case ProductionUnitTypeGreenhouse:
		return "Greenhouse"
	case ProductionUnitTypePen:
		return "Pen"
	case ProductionUnitTypePond:
		return "Pond"
	case ProductionUnitTypeHouse:
		return "House"
	case ProductionUnitTypeOther:
		return "Other"
	default:
		return ""
	}
}
