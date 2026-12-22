package enums

type HarvestRecordStatus string

const (
	HarvestRecordStatusRecorded      HarvestRecordStatus = "recorded"
	HarvestRecordStatusStored        HarvestRecordStatus = "stored"
	HarvestRecordStatusPartiallySold HarvestRecordStatus = "partially_sold"
	HarvestRecordStatusSold          HarvestRecordStatus = "sold"
	HarvestRecordStatusLoss          HarvestRecordStatus = "loss"
)

var allHarvestRecordStatuses = []HarvestRecordStatus{
	HarvestRecordStatusRecorded,
	HarvestRecordStatusStored,
	HarvestRecordStatusPartiallySold,
	HarvestRecordStatusSold,
	HarvestRecordStatusLoss,
}

func HarvestRecordStatusValues() []HarvestRecordStatus {
	return cloneSlice(allHarvestRecordStatuses)
}

func HarvestRecordStatusStringValues() []string {
	return stringValues(allHarvestRecordStatuses)
}

func HarvestRecordStatusOptions() []Option {
	return buildOptions(allHarvestRecordStatuses, HarvestRecordStatus.Label)
}

func (s HarvestRecordStatus) String() string {
	return string(s)
}

func (s HarvestRecordStatus) Valid() bool {
	switch s {
	case HarvestRecordStatusRecorded,
		HarvestRecordStatusStored,
		HarvestRecordStatusPartiallySold,
		HarvestRecordStatusSold,
		HarvestRecordStatusLoss:
		return true
	default:
		return false
	}
}

func (s HarvestRecordStatus) Label() string {
	switch s {
	case HarvestRecordStatusRecorded:
		return "Recorded"
	case HarvestRecordStatusStored:
		return "Stored"
	case HarvestRecordStatusPartiallySold:
		return "Partially sold"
	case HarvestRecordStatusSold:
		return "Sold"
	case HarvestRecordStatusLoss:
		return "Loss"
	default:
		return ""
	}
}

type HarvestStage string

const (
	HarvestStageSingle    HarvestStage = "single"
	HarvestStageRecurring HarvestStage = "recurring"
	HarvestStageCutting   HarvestStage = "cutting"
	HarvestStageGathering HarvestStage = "gathering"
	HarvestStageThreshing HarvestStage = "threshing"
	HarvestStageBagging   HarvestStage = "bagging"
	HarvestStageStorage   HarvestStage = "storage"
	HarvestStageFinal     HarvestStage = "final"
)

var allHarvestStages = []HarvestStage{
	HarvestStageSingle,
	HarvestStageRecurring,
	HarvestStageCutting,
	HarvestStageGathering,
	HarvestStageThreshing,
	HarvestStageBagging,
	HarvestStageStorage,
	HarvestStageFinal,
}

func HarvestStageValues() []HarvestStage {
	return cloneSlice(allHarvestStages)
}

func HarvestStageStringValues() []string {
	return stringValues(allHarvestStages)
}

func HarvestStageOptions() []Option {
	return buildOptions(allHarvestStages, HarvestStage.Label)
}

func (s HarvestStage) String() string {
	return string(s)
}

func (s HarvestStage) Valid() bool {
	switch s {
	case HarvestStageSingle,
		HarvestStageRecurring,
		HarvestStageCutting,
		HarvestStageGathering,
		HarvestStageThreshing,
		HarvestStageBagging,
		HarvestStageStorage,
		HarvestStageFinal:
		return true
	default:
		return false
	}
}

func (s HarvestStage) Label() string {
	switch s {
	case HarvestStageSingle:
		return "Single"
	case HarvestStageRecurring:
		return "Recurring"
	case HarvestStageCutting:
		return "Cutting"
	case HarvestStageGathering:
		return "Gathering"
	case HarvestStageThreshing:
		return "Threshing"
	case HarvestStageBagging:
		return "Bagging"
	case HarvestStageStorage:
		return "Storage"
	case HarvestStageFinal:
		return "Final"
	default:
		return ""
	}
}

type HealthEventStatus string

const (
	HealthEventStatusScheduled HealthEventStatus = "scheduled"
	HealthEventStatusCompleted HealthEventStatus = "completed"
	HealthEventStatusSkipped   HealthEventStatus = "skipped"
	HealthEventStatusOverdue   HealthEventStatus = "overdue"
)

var allHealthEventStatuses = []HealthEventStatus{
	HealthEventStatusScheduled,
	HealthEventStatusCompleted,
	HealthEventStatusSkipped,
	HealthEventStatusOverdue,
}

func HealthEventStatusValues() []HealthEventStatus {
	return cloneSlice(allHealthEventStatuses)
}

func HealthEventStatusStringValues() []string {
	return stringValues(allHealthEventStatuses)
}

func HealthEventStatusOptions() []Option {
	return buildOptions(allHealthEventStatuses, HealthEventStatus.Label)
}

func (s HealthEventStatus) String() string {
	return string(s)
}

func (s HealthEventStatus) Valid() bool {
	switch s {
	case HealthEventStatusScheduled,
		HealthEventStatusCompleted,
		HealthEventStatusSkipped,
		HealthEventStatusOverdue:
		return true
	default:
		return false
	}
}

func (s HealthEventStatus) Label() string {
	switch s {
	case HealthEventStatusScheduled:
		return "Scheduled"
	case HealthEventStatusCompleted:
		return "Completed"
	case HealthEventStatusSkipped:
		return "Skipped"
	case HealthEventStatusOverdue:
		return "Overdue"
	default:
		return ""
	}
}

type HealthEventType string

const (
	HealthEventTypeVaccination            HealthEventType = "vaccination"
	HealthEventTypeMedication             HealthEventType = "medication"
	HealthEventTypeDeworming              HealthEventType = "deworming"
	HealthEventTypeBiosecurity            HealthEventType = "biosecurity"
	HealthEventTypeWaterTreatment         HealthEventType = "water_treatment"
	HealthEventTypeCropProtection         HealthEventType = "crop_protection"
	HealthEventTypeVetVisit               HealthEventType = "vet_visit"
	HealthEventTypeMortalityInvestigation HealthEventType = "mortality_investigation"
)

var allHealthEventTypes = []HealthEventType{
	HealthEventTypeVaccination,
	HealthEventTypeMedication,
	HealthEventTypeDeworming,
	HealthEventTypeBiosecurity,
	HealthEventTypeWaterTreatment,
	HealthEventTypeCropProtection,
	HealthEventTypeVetVisit,
	HealthEventTypeMortalityInvestigation,
}

func HealthEventTypeValues() []HealthEventType {
	return cloneSlice(allHealthEventTypes)
}

func HealthEventTypeStringValues() []string {
	return stringValues(allHealthEventTypes)
}

func HealthEventTypeOptions() []Option {
	return buildOptions(allHealthEventTypes, HealthEventType.Label)
}

func (t HealthEventType) String() string {
	return string(t)
}

func (t HealthEventType) Valid() bool {
	switch t {
	case HealthEventTypeVaccination,
		HealthEventTypeMedication,
		HealthEventTypeDeworming,
		HealthEventTypeBiosecurity,
		HealthEventTypeWaterTreatment,
		HealthEventTypeCropProtection,
		HealthEventTypeVetVisit,
		HealthEventTypeMortalityInvestigation:
		return true
	default:
		return false
	}
}

func (t HealthEventType) Label() string {
	switch t {
	case HealthEventTypeVaccination:
		return "Vaccination"
	case HealthEventTypeMedication:
		return "Medication"
	case HealthEventTypeDeworming:
		return "Deworming"
	case HealthEventTypeBiosecurity:
		return "Biosecurity / Disinfection"
	case HealthEventTypeWaterTreatment:
		return "Water Treatment / Prophylaxis"
	case HealthEventTypeCropProtection:
		return "Crop Spraying / Protection"
	case HealthEventTypeVetVisit:
		return "Vet / Agronomist Visit"
	case HealthEventTypeMortalityInvestigation:
		return "Mortality Investigation"
	default:
		return ""
	}
}

type InventoryCategory string

const (
	InventoryCategoryFeed         InventoryCategory = "feed"
	InventoryCategorySeed         InventoryCategory = "seed"
	InventoryCategoryFertilizer   InventoryCategory = "fertilizer"
	InventoryCategoryAgrochemical InventoryCategory = "agrochemical"
	InventoryCategoryMedication   InventoryCategory = "medication"
	InventoryCategoryVaccine      InventoryCategory = "vaccine"
	InventoryCategoryPackaging    InventoryCategory = "packaging"
	InventoryCategoryFuel         InventoryCategory = "fuel"
	InventoryCategoryEquipment    InventoryCategory = "equipment"
	InventoryCategoryOther        InventoryCategory = "other"
)

var allInventoryCategories = []InventoryCategory{
	InventoryCategoryFeed,
	InventoryCategorySeed,
	InventoryCategoryFertilizer,
	InventoryCategoryAgrochemical,
	InventoryCategoryMedication,
	InventoryCategoryVaccine,
	InventoryCategoryPackaging,
	InventoryCategoryFuel,
	InventoryCategoryEquipment,
	InventoryCategoryOther,
}

func InventoryCategoryValues() []InventoryCategory {
	return cloneSlice(allInventoryCategories)
}

func InventoryCategoryStringValues() []string {
	return stringValues(allInventoryCategories)
}

func InventoryCategoryOptions() []Option {
	return buildOptions(allInventoryCategories, InventoryCategory.Label)
}

func (c InventoryCategory) String() string {
	return string(c)
}

func (c InventoryCategory) Valid() bool {
	switch c {
	case InventoryCategoryFeed,
		InventoryCategorySeed,
		InventoryCategoryFertilizer,
		InventoryCategoryAgrochemical,
		InventoryCategoryMedication,
		InventoryCategoryVaccine,
		InventoryCategoryPackaging,
		InventoryCategoryFuel,
		InventoryCategoryEquipment,
		InventoryCategoryOther:
		return true
	default:
		return false
	}
}

func (c InventoryCategory) Label() string {
	switch c {
	case InventoryCategoryFeed:
		return "Feed"
	case InventoryCategorySeed:
		return "Seeds & Stock"
	case InventoryCategoryFertilizer:
		return "Fertilizer"
	case InventoryCategoryAgrochemical:
		return "Herbicides & Pesticides"
	case InventoryCategoryMedication:
		return "Medication"
	case InventoryCategoryVaccine:
		return "Vaccines"
	case InventoryCategoryPackaging:
		return "Packaging & Crates"
	case InventoryCategoryFuel:
		return "Fuel & Energy"
	case InventoryCategoryEquipment:
		return "Tools & Equipment"
	case InventoryCategoryOther:
		return "Other"
	default:
		return ""
	}
}

func (c InventoryCategory) ExpenseCategorySlug() string {
	switch c {
	case InventoryCategoryFeed:
		return "feeding"
	case InventoryCategorySeed:
		return "seeds-stock"
	case InventoryCategoryFertilizer:
		return "fertilizers"
	case InventoryCategoryAgrochemical:
		return "pest-control"
	case InventoryCategoryMedication, InventoryCategoryVaccine:
		return "health-care"
	case InventoryCategoryPackaging:
		return "harvest-output-handling"
	case InventoryCategoryEquipment:
		return "tools"
	case InventoryCategoryFuel, InventoryCategoryOther:
		return "contingency"
	default:
		return ""
	}
}

type InventoryMovementType string

const (
	InventoryMovementTypePurchase   InventoryMovementType = "purchase"
	InventoryMovementTypeUsage      InventoryMovementType = "usage"
	InventoryMovementTypeAdjustment InventoryMovementType = "adjustment"
	InventoryMovementTypeSpoilage   InventoryMovementType = "spoilage"
	InventoryMovementTypeTransfer   InventoryMovementType = "transfer"
)

var allInventoryMovementTypes = []InventoryMovementType{
	InventoryMovementTypePurchase,
	InventoryMovementTypeUsage,
	InventoryMovementTypeAdjustment,
	InventoryMovementTypeSpoilage,
	InventoryMovementTypeTransfer,
}

func InventoryMovementTypeValues() []InventoryMovementType {
	return cloneSlice(allInventoryMovementTypes)
}

func InventoryMovementTypeStringValues() []string {
	return stringValues(allInventoryMovementTypes)
}

func InventoryMovementTypeOptions() []Option {
	return buildOptions(allInventoryMovementTypes, InventoryMovementType.Label)
}

func (t InventoryMovementType) String() string {
	return string(t)
}

func (t InventoryMovementType) Valid() bool {
	switch t {
	case InventoryMovementTypePurchase,
		InventoryMovementTypeUsage,
		InventoryMovementTypeAdjustment,
		InventoryMovementTypeSpoilage,
		InventoryMovementTypeTransfer:
		return true
	default:
		return false
	}
}

func (t InventoryMovementType) Label() string {
	switch t {
	case InventoryMovementTypePurchase:
		return "Restock / Purchase"
	case InventoryMovementTypeUsage:
		return "Daily Usage"
	case InventoryMovementTypeAdjustment:
		return "Stock Adjustment"
	case InventoryMovementTypeSpoilage:
		return "Spoilage / Loss"
	case InventoryMovementTypeTransfer:
		return "Transfer Out"
	default:
		return ""
	}
}

func (t InventoryMovementType) IsDeduction() bool {
	switch t {
	case InventoryMovementTypeUsage,
		InventoryMovementTypeSpoilage,
		InventoryMovementTypeTransfer:
		return true
	default:
		return false
	}
}
