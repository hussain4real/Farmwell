package support

import (
	"slices"

	"app/enums"
)

type StarterTaskTemplate struct {
	Title        string `json:"title"`
	ActivityType string `json:"activity_type"`
	DayOffset    int    `json:"day_offset"`
}

type StarterInventoryTemplate struct {
	Name         string   `json:"name"`
	Category     string   `json:"category"`
	Unit         string   `json:"unit"`
	UnitWeightKg *float64 `json:"unit_weight_kg"`
	ReorderLevel int      `json:"reorder_level"`
}

type FarmTemplate struct {
	Key                       string                     `json:"key"`
	Name                      string                     `json:"name"`
	Tagline                   string                     `json:"tagline"`
	FarmType                  string                     `json:"farmType"`
	EnterpriseSubtype         string                     `json:"enterpriseSubtype"`
	DefaultUnitType           string                     `json:"defaultUnitType"`
	DefaultUnitName           string                     `json:"defaultUnitName"`
	DefaultSizeUnit           string                     `json:"defaultSizeUnit"`
	DefaultCommodityName      string                     `json:"defaultCommodityName"`
	DefaultCommodityUnit      string                     `json:"defaultCommodityUnit"`
	DefaultBreed              *string                    `json:"defaultBreed"`
	DefaultDurationDays       int                        `json:"defaultDurationDays"`
	DefaultInitialStock       *int                       `json:"defaultInitialStock"`
	DefaultInitialWeightG     *int                       `json:"defaultInitialWeightG"`
	DefaultTargetWeightG      *int                       `json:"defaultTargetWeightG"`
	DefaultGrowthStage        *string                    `json:"defaultGrowthStage"`
	DefaultExpectedOutputUnit string                     `json:"defaultExpectedOutputUnit"`
	HealthPreset              *string                    `json:"healthPreset"`
	StarterTasks              []StarterTaskTemplate      `json:"starterTasks"`
	StarterInventory          []StarterInventoryTemplate `json:"starterInventory"`
}

type HealthScheduleEventTemplate struct {
	DayOffset           int     `json:"day_offset"`
	EventType           string  `json:"event_type"`
	Title               string  `json:"title"`
	ProductName         string  `json:"product_name"`
	AdministrationRoute *string `json:"administration_route"`
	WithdrawalDays      *int    `json:"withdrawal_days"`
	Notes               string  `json:"notes"`
}

type HealthScheduleTemplate struct {
	Key         string                        `json:"key"`
	Label       string                        `json:"label"`
	Description string                        `json:"description"`
	Events      []HealthScheduleEventTemplate `json:"events"`
}

type HealthScheduleTemplateOption struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Description string `json:"description"`
	EventCount  int    `json:"eventCount"`
}

func intPtr(v int) *int {
	return &v
}

func floatPtr(v float64) *float64 {
	return &v
}

func strPtr(v string) *string {
	return &v
}

func clonePtr[T any](p *T) *T {
	if p == nil {
		return nil
	}

	v := *p
	return &v
}

func cloneFarmTemplate(t FarmTemplate) FarmTemplate {
	t.DefaultBreed = clonePtr(t.DefaultBreed)
	t.DefaultInitialStock = clonePtr(t.DefaultInitialStock)
	t.DefaultInitialWeightG = clonePtr(t.DefaultInitialWeightG)
	t.DefaultTargetWeightG = clonePtr(t.DefaultTargetWeightG)
	t.DefaultGrowthStage = clonePtr(t.DefaultGrowthStage)
	t.HealthPreset = clonePtr(t.HealthPreset)
	t.StarterTasks = slices.Clone(t.StarterTasks)

	inv := make([]StarterInventoryTemplate, len(t.StarterInventory))
	for i, item := range t.StarterInventory {
		item.UnitWeightKg = clonePtr(item.UnitWeightKg)
		inv[i] = item
	}
	t.StarterInventory = inv

	return t
}

func cloneHealthScheduleTemplate(t HealthScheduleTemplate) HealthScheduleTemplate {
	events := make([]HealthScheduleEventTemplate, len(t.Events))
	for i, e := range t.Events {
		e.AdministrationRoute = clonePtr(e.AdministrationRoute)
		e.WithdrawalDays = clonePtr(e.WithdrawalDays)
		events[i] = e
	}
	t.Events = events

	return t
}

func AllFarmTemplates() []FarmTemplate {
	templates := []FarmTemplate{
		{
			Key:                       "poultry_broiler",
			Name:                      "Poultry — Broiler Farm",
			Tagline:                   "Meat bird batches with brooding, feed conversion (FCR), mortality & vaccines",
			FarmType:                  enums.FarmTypePoultry.String(),
			EnterpriseSubtype:         enums.EnterpriseSubtypeBroiler.String(),
			DefaultUnitType:           enums.ProductionUnitTypeHouse.String(),
			DefaultUnitName:           "Broiler House 1",
			DefaultSizeUnit:           "sqm",
			DefaultCommodityName:      "Broiler Chicken",
			DefaultCommodityUnit:      "birds",
			DefaultBreed:              strPtr("Cobb 500 / Arbor Acres"),
			DefaultDurationDays:       49,
			DefaultInitialStock:       intPtr(500),
			DefaultInitialWeightG:     intPtr(42),
			DefaultTargetWeightG:      intPtr(2500),
			DefaultGrowthStage:        nil,
			DefaultExpectedOutputUnit: "birds",
			HealthPreset:              strPtr("poultry_broiler"),
			StarterTasks: []StarterTaskTemplate{
				{Title: "Sanitize brooder & preheat house", ActivityType: "Biosecurity", DayOffset: 0},
				{Title: "Day 7 Lasota vaccination", ActivityType: "Vaccination", DayOffset: 7},
				{Title: "Day 14 Gumboro vaccination", ActivityType: "Vaccination", DayOffset: 14},
				{Title: "Switch feed to Grower / Finisher mash", ActivityType: "Feeding", DayOffset: 24},
				{Title: "Week 6 sample weighing for market", ActivityType: "Sampling", DayOffset: 42},
			},
			StarterInventory: []StarterInventoryTemplate{
				{Name: "Broiler Starter Mash", Category: enums.InventoryCategoryFeed.String(), Unit: "bags", UnitWeightKg: floatPtr(25), ReorderLevel: 5},
				{Name: "Broiler Finisher Mash", Category: enums.InventoryCategoryFeed.String(), Unit: "bags", UnitWeightKg: floatPtr(25), ReorderLevel: 5},
				{Name: "Poultry Multivitamin", Category: enums.InventoryCategoryMedication.String(), Unit: "bottles", UnitWeightKg: nil, ReorderLevel: 2},
			},
		},
		{
			Key:                       "poultry_layer",
			Name:                      "Poultry — Egg Layers",
			Tagline:                   "Daily egg crate collection, lay-rate %, feed tracking & flock biosecurity",
			FarmType:                  enums.FarmTypePoultry.String(),
			EnterpriseSubtype:         enums.EnterpriseSubtypeLayer.String(),
			DefaultUnitType:           enums.ProductionUnitTypeHouse.String(),
			DefaultUnitName:           "Layer Pen 1",
			DefaultSizeUnit:           "sqm",
			DefaultCommodityName:      "Table Eggs",
			DefaultCommodityUnit:      "crates",
			DefaultBreed:              strPtr("Isa Brown"),
			DefaultDurationDays:       365,
			DefaultInitialStock:       intPtr(500),
			DefaultInitialWeightG:     intPtr(1350),
			DefaultTargetWeightG:      intPtr(1900),
			DefaultGrowthStage:        nil,
			DefaultExpectedOutputUnit: "crates",
			HealthPreset:              strPtr("poultry_layer"),
			StarterTasks: []StarterTaskTemplate{
				{Title: "Verify nesting boxes & lighting schedule", ActivityType: "Setup", DayOffset: 1},
				{Title: "Flock deworming & egg weight audit", ActivityType: "Health", DayOffset: 14},
				{Title: "Monthly Newcastle booster check", ActivityType: "Vaccination", DayOffset: 60},
			},
			StarterInventory: []StarterInventoryTemplate{
				{Name: "Layers Mash", Category: enums.InventoryCategoryFeed.String(), Unit: "bags", UnitWeightKg: floatPtr(25), ReorderLevel: 10},
				{Name: "Egg Crates (30-cell)", Category: enums.InventoryCategoryPackaging.String(), Unit: "crates", UnitWeightKg: nil, ReorderLevel: 20},
			},
		},
		{
			Key:                       "crop_arable",
			Name:                      "Crop — Grains & Arable",
			Tagline:                   "Maize, rice, cassava or soybeans with growth stages, scouting & input logs",
			FarmType:                  enums.FarmTypeCrop.String(),
			EnterpriseSubtype:         enums.EnterpriseSubtypeArableCrop.String(),
			DefaultUnitType:           enums.ProductionUnitTypeField.String(),
			DefaultUnitName:           "Main Field A",
			DefaultSizeUnit:           "acres",
			DefaultCommodityName:      "Maize",
			DefaultCommodityUnit:      "kg",
			DefaultBreed:              strPtr("SAMMAZ / Hybrid"),
			DefaultDurationDays:       120,
			DefaultInitialStock:       nil,
			DefaultInitialWeightG:     nil,
			DefaultTargetWeightG:      nil,
			DefaultGrowthStage:        strPtr(enums.CropGrowthStageLandPrep.String()),
			DefaultExpectedOutputUnit: "kg",
			HealthPreset:              strPtr("crop_arable"),
			StarterTasks: []StarterTaskTemplate{
				{Title: "Land clearing, plowing & harrowing", ActivityType: "Land Preparation", DayOffset: 0},
				{Title: "Planting & pre-emergence herbicide", ActivityType: "Planting", DayOffset: 5},
				{Title: "First weeding & NPK fertilizer application", ActivityType: "Fertilizing", DayOffset: 21},
				{Title: "Urea top-dressing & pest scouting", ActivityType: "Scouting", DayOffset: 42},
			},
			StarterInventory: []StarterInventoryTemplate{
				{Name: "Certified Maize Seed", Category: enums.InventoryCategorySeed.String(), Unit: "kg", UnitWeightKg: floatPtr(1), ReorderLevel: 5},
				{Name: "NPK 15-15-15 Fertilizer", Category: enums.InventoryCategoryFertilizer.String(), Unit: "bags", UnitWeightKg: floatPtr(50), ReorderLevel: 2},
				{Name: "Pre-Emergence Herbicide", Category: enums.InventoryCategoryAgrochemical.String(), Unit: "liters", UnitWeightKg: nil, ReorderLevel: 2},
			},
		},
		{
			Key:                       "crop_vegetable",
			Name:                      "Crop — Vegetables & Horticulture",
			Tagline:                   "Tomatoes, pepper, cucumber or okra with nursery, irrigation & spray schedules",
			FarmType:                  enums.FarmTypeCrop.String(),
			EnterpriseSubtype:         enums.EnterpriseSubtypeVegetable.String(),
			DefaultUnitType:           enums.ProductionUnitTypePlot.String(),
			DefaultUnitName:           "Vegetable Plot 1",
			DefaultSizeUnit:           "plots",
			DefaultCommodityName:      "Tomatoes",
			DefaultCommodityUnit:      "crates",
			DefaultBreed:              strPtr("Roma / Hybrid"),
			DefaultDurationDays:       95,
			DefaultInitialStock:       nil,
			DefaultInitialWeightG:     nil,
			DefaultTargetWeightG:      nil,
			DefaultGrowthStage:        strPtr(enums.CropGrowthStageNursery.String()),
			DefaultExpectedOutputUnit: "crates",
			HealthPreset:              strPtr("crop_vegetable"),
			StarterTasks: []StarterTaskTemplate{
				{Title: "Prepare nursery beds under shade net", ActivityType: "Nursery", DayOffset: 0},
				{Title: "Transplant seedlings to main plot", ActivityType: "Transplanting", DayOffset: 21},
				{Title: "Staking & preventive fungicide spray", ActivityType: "Crop Protection", DayOffset: 35},
			},
			StarterInventory: []StarterInventoryTemplate{
				{Name: "Hybrid Vegetable Seed", Category: enums.InventoryCategorySeed.String(), Unit: "sachets", UnitWeightKg: nil, ReorderLevel: 2},
				{Name: "Fungicide Pack", Category: enums.InventoryCategoryAgrochemical.String(), Unit: "liters", UnitWeightKg: nil, ReorderLevel: 1},
			},
		},
		{
			Key:                       "aquaculture_catfish",
			Name:                      "Fish Farm — Catfish / Tilapia",
			Tagline:                   "Pond stocking, water quality alerts (pH, DO, ammonia), feeding, sampling & grading",
			FarmType:                  enums.FarmTypeAquaculture.String(),
			EnterpriseSubtype:         enums.EnterpriseSubtypeCatfish.String(),
			DefaultUnitType:           enums.ProductionUnitTypePond.String(),
			DefaultUnitName:           "Pond 1",
			DefaultSizeUnit:           "sqm",
			DefaultCommodityName:      "African Catfish",
			DefaultCommodityUnit:      "kg",
			DefaultBreed:              strPtr("Clarias gariepinus (Juveniles)"),
			DefaultDurationDays:       150,
			DefaultInitialStock:       intPtr(1000),
			DefaultInitialWeightG:     intPtr(15),
			DefaultTargetWeightG:      intPtr(1000),
			DefaultGrowthStage:        nil,
			DefaultExpectedOutputUnit: "kg",
			HealthPreset:              strPtr("aquaculture_catfish"),
			StarterTasks: []StarterTaskTemplate{
				{Title: "Liming, water filling & pH verification", ActivityType: "Pond Prep", DayOffset: 0},
				{Title: "Week 3 grading & sorting shooters", ActivityType: "Grading", DayOffset: 21},
				{Title: "Bi-weekly biomass weight sampling", ActivityType: "Sampling", DayOffset: 35},
				{Title: "Switch pellet size & partial water flush", ActivityType: "Water Exchange", DayOffset: 45},
			},
			StarterInventory: []StarterInventoryTemplate{
				{Name: "2mm Floating Fish Feed", Category: enums.InventoryCategoryFeed.String(), Unit: "bags", UnitWeightKg: floatPtr(15), ReorderLevel: 3},
				{Name: "4mm Floating Fish Feed", Category: enums.InventoryCategoryFeed.String(), Unit: "bags", UnitWeightKg: floatPtr(15), ReorderLevel: 5},
				{Name: "6mm Floating Fish Feed", Category: enums.InventoryCategoryFeed.String(), Unit: "bags", UnitWeightKg: floatPtr(15), ReorderLevel: 5},
			},
		},
		{
			Key:                       "mixed_custom",
			Name:                      "Mixed / Custom Farm",
			Tagline:                   "Combine crops, livestock, poultry or fish ponds under one farm workspace",
			FarmType:                  enums.FarmTypeMixed.String(),
			EnterpriseSubtype:         enums.EnterpriseSubtypeCustom.String(),
			DefaultUnitType:           enums.ProductionUnitTypePlot.String(),
			DefaultUnitName:           "Unit 1",
			DefaultSizeUnit:           "acres",
			DefaultCommodityName:      "Farm Produce",
			DefaultCommodityUnit:      "kg",
			DefaultBreed:              nil,
			DefaultDurationDays:       120,
			DefaultInitialStock:       nil,
			DefaultInitialWeightG:     nil,
			DefaultTargetWeightG:      nil,
			DefaultGrowthStage:        nil,
			DefaultExpectedOutputUnit: "kg",
			HealthPreset:              nil,
			StarterTasks: []StarterTaskTemplate{
				{Title: "Initial site inspection & baseline setup", ActivityType: "Inspection", DayOffset: 1},
			},
			StarterInventory: []StarterInventoryTemplate{},
		},
	}

	return templates
}

func FindFarmTemplate(key string) (FarmTemplate, bool) {
	for _, t := range AllFarmTemplates() {
		if t.Key == key {
			return cloneFarmTemplate(t), true
		}
	}

	return FarmTemplate{}, false
}

func OrderedHealthScheduleTemplates() []HealthScheduleTemplate {
	return []HealthScheduleTemplate{
		{
			Key:         "poultry_broiler",
			Label:       "Broiler Vaccination & Prophylaxis",
			Description: "Standard 7-week broiler vaccination, vitamin, and coccidiosis schedule.",
			Events: []HealthScheduleEventTemplate{
				{
					DayOffset:           1,
					EventType:           enums.HealthEventTypeMedication.String(),
					Title:               "Day 1 Anti-Stress & Multivitamins",
					ProductName:         "Glucose + Poultry Multivitamin",
					AdministrationRoute: strPtr("Drinking water"),
					WithdrawalDays:      intPtr(0),
					Notes:               "Help day-old chicks recover from transport stress.",
				},
				{
					DayOffset:           7,
					EventType:           enums.HealthEventTypeVaccination.String(),
					Title:               "Newcastle (Lasota / HB1) First Dose",
					ProductName:         "Newcastle Disease Vaccine",
					AdministrationRoute: strPtr("Eye drop / Drinking water"),
					WithdrawalDays:      intPtr(0),
					Notes:               "Withdraw chlorine/sanitizers 24h before vaccination.",
				},
				{
					DayOffset:           14,
					EventType:           enums.HealthEventTypeVaccination.String(),
					Title:               "Infectious Bursal Disease (Gumboro 1)",
					ProductName:         "IBD (Gumboro) Vaccine",
					AdministrationRoute: strPtr("Drinking water"),
					WithdrawalDays:      intPtr(0),
					Notes:               "Administer early morning in cool clean water.",
				},
				{
					DayOffset:           21,
					EventType:           enums.HealthEventTypeVaccination.String(),
					Title:               "Newcastle (Lasota) Booster",
					ProductName:         "Lasota Vaccine",
					AdministrationRoute: strPtr("Drinking water"),
					WithdrawalDays:      intPtr(0),
					Notes:               "Follow with multivitamin booster for 2 days.",
				},
				{
					DayOffset:           28,
					EventType:           enums.HealthEventTypeVaccination.String(),
					Title:               "Gumboro Booster & Coccidiostat Check",
					ProductName:         "IBD Booster",
					AdministrationRoute: strPtr("Drinking water"),
					WithdrawalDays:      intPtr(5),
					Notes:               "Inspect litter moisture and droppings.",
				},
			},
		},
		{
			Key:         "poultry_layer",
			Label:       "Layer Flock Biosecurity & Deworming",
			Description: "Point-of-lay setup, deworming, and Newcastle booster schedule.",
			Events: []HealthScheduleEventTemplate{
				{
					DayOffset:           1,
					EventType:           enums.HealthEventTypeBiosecurity.String(),
					Title:               "Pen Disinfection & Footbath Refresh",
					ProductName:         "Broad-spectrum Disinfectant",
					AdministrationRoute: strPtr("Spray / Footbath"),
					WithdrawalDays:      intPtr(0),
					Notes:               "Sanitize cages/litter and entry footbaths.",
				},
				{
					DayOffset:           14,
					EventType:           enums.HealthEventTypeDeworming.String(),
					Title:               "Flock Deworming",
					ProductName:         "Piperazine / Levamisole",
					AdministrationRoute: strPtr("Drinking water"),
					WithdrawalDays:      intPtr(7),
					Notes:               "Monitor egg production and feed intake.",
				},
				{
					DayOffset:           60,
					EventType:           enums.HealthEventTypeVaccination.String(),
					Title:               "Periodic Newcastle Booster",
					ProductName:         "Lasota Vaccine",
					AdministrationRoute: strPtr("Drinking water"),
					WithdrawalDays:      intPtr(0),
					Notes:               "Repeat every 8-10 weeks during lay.",
				},
			},
		},
		{
			Key:         "aquaculture_catfish",
			Label:       "Fish Pond Conditioning & Biosecurity",
			Description: "Pond liming, stocking salt bath, and mid-cycle water prophylaxis.",
			Events: []HealthScheduleEventTemplate{
				{
					DayOffset:           0,
					EventType:           enums.HealthEventTypeWaterTreatment.String(),
					Title:               "Pre-Stocking Pond Liming & Water Check",
					ProductName:         "Agricultural Lime",
					AdministrationRoute: strPtr("Pond water broadcast"),
					WithdrawalDays:      intPtr(0),
					Notes:               "Verify pH 6.5-8.5 before releasing fingerlings.",
				},
				{
					DayOffset:           21,
					EventType:           enums.HealthEventTypeBiosecurity.String(),
					Title:               "Post-Grading Salt Bath & Stress Prophylaxis",
					ProductName:         "Non-iodized Salt + Vitamin C",
					AdministrationRoute: strPtr("Bath / Feed top-coat"),
					WithdrawalDays:      intPtr(0),
					Notes:               "Prevent handling abrasions after Week 3 sorting.",
				},
				{
					DayOffset:           60,
					EventType:           enums.HealthEventTypeWaterTreatment.String(),
					Title:               "Mid-Cycle Water Quality & Parasite Check",
					ProductName:         "Pond Probiotic / Water Flush",
					AdministrationRoute: strPtr("Pond water"),
					WithdrawalDays:      intPtr(0),
					Notes:               "Inspect gills and fins during biomass sampling.",
				},
			},
		},
		{
			Key:         "crop_arable",
			Label:       "Arable Crop Protection & Scouting",
			Description: "Pre-emergence weed control and early vegetative pest scouting.",
			Events: []HealthScheduleEventTemplate{
				{
					DayOffset:           2,
					EventType:           enums.HealthEventTypeCropProtection.String(),
					Title:               "Pre-Emergence Weed Control",
					ProductName:         "Pre-emergence Herbicide",
					AdministrationRoute: strPtr("Knapsack spray"),
					WithdrawalDays:      intPtr(30),
					Notes:               "Apply within 48 hours of planting on moist soil.",
				},
				{
					DayOffset:           21,
					EventType:           enums.HealthEventTypeCropProtection.String(),
					Title:               "Fall Armyworm & Leaf Scouting",
					ProductName:         "Neem / Approved Insecticide",
					AdministrationRoute: strPtr("Foliar spray (if threshold hit)"),
					WithdrawalDays:      intPtr(14),
					Notes:               "Spray only if pest scouting shows moderate/high pressure.",
				},
			},
		},
		{
			Key:         "crop_vegetable",
			Label:       "Vegetable Fungicide & Pest Schedule",
			Description: "Preventive blight/fungal management and pre-harvest withdrawal guard.",
			Events: []HealthScheduleEventTemplate{
				{
					DayOffset:           14,
					EventType:           enums.HealthEventTypeCropProtection.String(),
					Title:               "Early Blight Preventive Spray",
					ProductName:         "Copper / Broad-Spectrum Fungicide",
					AdministrationRoute: strPtr("Foliar spray"),
					WithdrawalDays:      intPtr(7),
					Notes:               "Avoid spraying during midday heat.",
				},
				{
					DayOffset:           35,
					EventType:           enums.HealthEventTypeCropProtection.String(),
					Title:               "Flowering Pest & Fungal Check",
					ProductName:         "Insecticide + Foliar Micronutrient",
					AdministrationRoute: strPtr("Foliar spray"),
					WithdrawalDays:      intPtr(10),
					Notes:               "Respect withdrawal days before first picking.",
				},
			},
		},
	}
}

func AllHealthScheduleTemplates() map[string]HealthScheduleTemplate {
	ordered := OrderedHealthScheduleTemplates()
	out := make(map[string]HealthScheduleTemplate, len(ordered))
	for _, t := range ordered {
		out[t.Key] = cloneHealthScheduleTemplate(t)
	}

	return out
}

func FindHealthScheduleTemplate(key string) (HealthScheduleTemplate, bool) {
	for _, t := range OrderedHealthScheduleTemplates() {
		if t.Key == key {
			return cloneHealthScheduleTemplate(t), true
		}
	}

	return HealthScheduleTemplate{}, false
}

func HealthScheduleTemplateOptions() []HealthScheduleTemplateOption {
	ordered := OrderedHealthScheduleTemplates()
	out := make([]HealthScheduleTemplateOption, len(ordered))
	for i, t := range ordered {
		out[i] = HealthScheduleTemplateOption{
			Key:         t.Key,
			Label:       t.Label,
			Description: t.Description,
			EventCount:  len(t.Events),
		}
	}

	return out
}
