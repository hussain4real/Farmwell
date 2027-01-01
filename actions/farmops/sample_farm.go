package farmops

import (
	"context"
	"errors"
	"strconv"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"app/actions/audit"
	"app/enums"
	"app/models"
)

const sampleFarmName = "Greenfield Demo Farm (Sample)"

// CreateSampleFarm provisions an idempotent mixed-enterprise sandbox farm with realistic
// broiler, catfish, inventory, health, budget, expense, harvest/sale, diary, and task records.
func CreateSampleFarm(ctx context.Context, team models.Team, actor models.User) (models.Farm, error) {
	if existing, found, err := findExistingSampleFarm(ctx, team.ID); err != nil {
		return models.Farm{}, err
	} else if found {
		return existing, nil
	}

	var farm models.Farm
	err := db.Transaction(ctx, func(txCtx context.Context) error {
		if existing, found, err := findExistingSampleFarm(txCtx, team.ID); err != nil {
			return err
		} else if found {
			farm = existing
			return nil
		}

		if err := EnsureDefaultExpenseCategories(txCtx, team); err != nil {
			return err
		}

		hasCurrency, err := db.Table("team_settings").
			Where("team_id", "=", team.ID).
			Where("setting_group", "=", "finance").
			Where("setting_key", "=", "default_currency").
			Exists(txCtx)
		if err != nil {
			return err
		}
		if !hasCurrency {
			_, _, err = model.UpdateOrCreate[models.TeamSetting](
				txCtx,
				db.Values{
					"team_id":       team.ID,
					"setting_group": "finance",
					"setting_key":   "default_currency",
				},
				db.Values{
					"value":      db.NewJSON(map[string]any{"currency": "NGN"}),
					"updated_by": actor.ID,
				},
			)
			if err != nil {
				return err
			}
		}

		today := date.Today(txCtx)
		now := date.Now(txCtx).UTC()
		season := strconv.Itoa(today.Year)
		isActive := true

		farm = models.Farm{
			TeamID:      team.ID,
			Name:        sampleFarmName,
			FarmType:    enums.FarmTypeMixed.String(),
			Location:    sampleStrPtr("Ifo, Ogun State, Nigeria"),
			Status:      "active",
			IsSample:    true,
			Description: sampleStrPtr("Explore live broiler and catfish logs, feed stock alerts, withdrawal guardrails, and NGN profitability. Clear this sample farm anytime."),
		}
		if err := model.Create(txCtx, &farm); err != nil {
			return err
		}

		// Load default expense categories for the sample budget and expenses.
		categoryIDs, err := sampleExpenseCategoryIDs(txCtx, team.ID)
		if err != nil {
			return err
		}

		// --- Broiler House 1 (Day 28/49 Cobb 500 batch, live FCR 1.58) ---
		broilerUnit := models.ProductionUnit{
			TeamID:        team.ID,
			FarmID:        farm.ID,
			Name:          "Broiler House 1",
			UnitType:      enums.ProductionUnitTypeHouse.String(),
			Size:          sampleDecPtr("120.00"),
			SizeUnit:      sampleStrPtr("sqm"),
			Capacity:      sampleStrPtr("1,000 birds"),
			HousingSystem: sampleStrPtr("Deep litter"),
			Status:        "in_use",
		}
		if err := model.Create(txCtx, &broilerUnit); err != nil {
			return err
		}

		broilerCommodity, _, err := model.FirstOrCreate[models.Commodity](
			txCtx,
			db.Values{
				"team_id": team.ID,
				"name":    "Broiler Chicken",
			},
			db.Values{
				"farm_type":        enums.FarmTypePoultry.String(),
				"measurement_unit": "birds",
			},
		)
		if err != nil {
			return err
		}

		broilerStart := today.AddDays(-28)
		broilerEnd := today.AddDays(21)
		broilerCycle := models.ProductionCycle{
			TeamID:                 team.ID,
			FarmID:                 farm.ID,
			Name:                   "Batch 1 — Broilers (Sample)",
			Season:                 sampleStrPtr(season),
			FarmType:               enums.FarmTypePoultry.String(),
			EnterpriseSubtype:      sampleStrPtr(enums.EnterpriseSubtypeBroiler.String()),
			BreedOrVariety:         sampleStrPtr("Cobb 500"),
			ProductionMethod:       sampleStrPtr("Deep litter"),
			PlannedStartOn:         broilerStart,
			PlannedEndOn:           &broilerEnd,
			ActualStartOn:          &broilerStart,
			ExpectedOutputQuantity: sampleDecPtr("960"),
			ExpectedOutputUnit:     sampleStrPtr("birds"),
			InitialStockCount:      sampleInt64Ptr(1000),
			CurrentStockCount:      sampleInt64Ptr(985),
			InitialAverageWeightG:  sampleDecPtr("42.0"),
			TargetWeightG:          sampleDecPtr("2400.0"),
			Status:                 enums.ProductionCycleStatusActive.String(),
			PlanVersion:            1,
			PlanSummary:            sampleStrPtr("49-day commercial Cobb 500 broiler batch (sample data)."),
		}
		if err := model.Create(txCtx, &broilerCycle); err != nil {
			return err
		}
		if _, err := model.Sync(txCtx, &broilerCycle, "production_units", []int64{broilerUnit.ID}); err != nil {
			return err
		}
		if _, err := model.SyncWith(txCtx, &broilerCycle, "commodities", map[int64]db.Values{
			broilerCommodity.ID: {
				"role":                     enums.CommodityRolePrimary.String(),
				"expected_output_quantity": sampleDecPtr("960"),
				"expected_output_unit":     "birds",
			},
		}); err != nil {
			return err
		}

		// Broiler feed stock (low-stock alert: 4 bags <= reorder level 10).
		broilerFeed := models.InventoryItem{
			TeamID:          team.ID,
			FarmID:          &farm.ID,
			Name:            "Broiler Starter Mash (25kg)",
			Category:        enums.InventoryCategoryFeed.String(),
			SKU:             sampleStrPtr("SMPL-BR-STR"),
			Unit:            "bags",
			UnitWeightKg:    sampleDecPtr("25.00"),
			CurrentQuantity: numeric.FromInt(4),
			ReorderLevel:    numeric.FromInt(10),
			UnitCostMinor:   1950000,
			Currency:        "NGN",
			SupplierName:    sampleStrPtr("Ultima Feeds Ogun"),
			Notes:           sampleStrPtr("Low stock alert triggered — reorder before transition to finisher."),
			IsActive:        &isActive,
		}
		if err := model.Create(txCtx, &broilerFeed); err != nil {
			return err
		}

		broilerFeedPurchaseCost := int64(1950000)
		broilerFeedMovements := []models.InventoryMovement{
			{
				TeamID:            team.ID,
				InventoryItemID:   broilerFeed.ID,
				FarmID:            &farm.ID,
				ProductionCycleID: &broilerCycle.ID,
				RecordedByID:      &actor.ID,
				MovementType:      enums.InventoryMovementTypePurchase.String(),
				Quantity:          numeric.FromInt(20),
				UnitCostMinor:     &broilerFeedPurchaseCost,
				TotalCostMinor:    20 * broilerFeedPurchaseCost,
				Currency:          "NGN",
				MovementDate:      broilerStart,
				Reference:         sampleStrPtr("PO-SMPL-001"),
				Notes:             sampleStrPtr("Opening batch feed delivery (sample)."),
			},
			{
				TeamID:            team.ID,
				InventoryItemID:   broilerFeed.ID,
				FarmID:            &farm.ID,
				ProductionCycleID: &broilerCycle.ID,
				RecordedByID:      &actor.ID,
				MovementType:      enums.InventoryMovementTypeUsage.String(),
				Quantity:          numeric.FromInt(16),
				UnitCostMinor:     &broilerFeedPurchaseCost,
				TotalCostMinor:    16 * broilerFeedPurchaseCost,
				Currency:          "NGN",
				MovementDate:      today.AddDays(-7),
				Reference:         sampleStrPtr("USG-SMPL-001"),
				Notes:             sampleStrPtr("Issued to Broiler House 1 (sample)."),
			},
		}
		for i := range broilerFeedMovements {
			if err := model.Create(txCtx, &broilerFeedMovements[i]); err != nil {
				return err
			}
		}

		// 7 daily broiler logs (total feed = 2237.0 kg; weight gain = (985*1480 - 1000*42)/1000 = 1415.80 kg -> FCR = 1.58).
		type broilerDay struct {
			offset    int
			mortality int64
			feedKg    string
			feedType  string
			avgWtG    string
			notes     string
		}
		broilerDays := []broilerDay{
			{offset: -6, mortality: 3, feedKg: "1550.00", feedType: "Broiler Starter/Grower", avgWtG: "980.0", notes: "Includes Days 1–21 cumulative starter/grower feed (1,452 kg) plus Day 22 intake (98 kg)."},
			{offset: -5, mortality: 2, feedKg: "104.00", feedType: "Broiler Grower Mash", avgWtG: "1060.0", notes: "Good flock uniformity and active feeding."},
			{offset: -4, mortality: 2, feedKg: "108.00", feedType: "Broiler Grower Mash", avgWtG: "1145.0", notes: "Litter raked; drinkers sanitized."},
			{offset: -3, mortality: 3, feedKg: "112.00", feedType: "Broiler Grower Mash", avgWtG: "1230.0", notes: "Started 3-day Enroflox course per vet check."},
			{offset: -2, mortality: 2, feedKg: "117.00", feedType: "Broiler Grower Mash", avgWtG: "1315.0", notes: "Sample weighed 50 birds; steady gain."},
			{offset: -1, mortality: 2, feedKg: "121.00", feedType: "Broiler Grower Mash", avgWtG: "1400.0", notes: "Curtains opened wider during afternoon heat."},
			{offset: 0, mortality: 1, feedKg: "125.00", feedType: "Broiler Grower Mash", avgWtG: "1480.0", notes: "Day 28 weigh-in complete; preparing finisher transition."},
		}
		for _, d := range broilerDays {
			log := models.ProductionLog{
				TeamID:            team.ID,
				FarmID:            farm.ID,
				ProductionCycleID: &broilerCycle.ID,
				ProductionUnitID:  &broilerUnit.ID,
				RecordedByID:      &actor.ID,
				InventoryItemID:   &broilerFeed.ID,
				LogDate:           today.AddDays(d.offset),
				Domain:            enums.ProductionLogDomainPoultry.String(),
				MortalityCount:    d.mortality,
				FeedUsedKg:        sampleDecPtr(d.feedKg),
				FeedType:          sampleStrPtr(d.feedType),
				AverageWeightG:    sampleDecPtr(d.avgWtG),
				SampleSize:        sampleInt64Ptr(50),
				Notes:             sampleStrPtr(d.notes),
			}
			if err := model.Create(txCtx, &log); err != nil {
				return err
			}
		}

		// Broiler health events (completed vaccines, 1 active withdrawal guardrail, 1 upcoming booster).
		completedDay7 := today.AddDays(-21)
		completedDay14 := today.AddDays(-14)
		completedMed := today.AddDays(-3)
		healthEvents := []models.HealthEvent{
			{
				TeamID:              team.ID,
				FarmID:              farm.ID,
				ProductionCycleID:   &broilerCycle.ID,
				ProductionUnitID:    &broilerUnit.ID,
				RecordedByID:        &actor.ID,
				EventType:           enums.HealthEventTypeVaccination.String(),
				Title:               "Newcastle Lasota (Day 7)",
				ProductName:         sampleStrPtr("LaSota Live Vaccine"),
				AdministrationRoute: sampleStrPtr("Drinking water"),
				ScheduledOn:         completedDay7,
				CompletedOn:         &completedDay7,
				WithdrawalDays:      sampleInt64Ptr(0),
				Status:              enums.HealthEventStatusCompleted.String(),
				AffectedCount:       sampleInt64Ptr(997),
				CostMinor:           500000,
				Currency:            "NGN",
				OutcomeNotes:        sampleStrPtr("Administered within 2 hours; flock responded well."),
			},
			{
				TeamID:              team.ID,
				FarmID:              farm.ID,
				ProductionCycleID:   &broilerCycle.ID,
				ProductionUnitID:    &broilerUnit.ID,
				RecordedByID:        &actor.ID,
				EventType:           enums.HealthEventTypeVaccination.String(),
				Title:               "Gumboro (IBD) booster (Day 14)",
				ProductName:         sampleStrPtr("IBD Intermediate"),
				AdministrationRoute: sampleStrPtr("Drinking water"),
				ScheduledOn:         completedDay14,
				CompletedOn:         &completedDay14,
				WithdrawalDays:      sampleInt64Ptr(0),
				Status:              enums.HealthEventStatusCompleted.String(),
				AffectedCount:       sampleInt64Ptr(993),
				CostMinor:           600000,
				Currency:            "NGN",
				OutcomeNotes:        sampleStrPtr("Completed on schedule with milk stabilizer."),
			},
			{
				TeamID:              team.ID,
				FarmID:              farm.ID,
				ProductionCycleID:   &broilerCycle.ID,
				ProductionUnitID:    &broilerUnit.ID,
				RecordedByID:        &actor.ID,
				EventType:           enums.HealthEventTypeMedication.String(),
				Title:               "Enrofloxacin gut health treatment",
				ProductName:         sampleStrPtr("Enroflox 10% Oral"),
				Dosage:              sampleStrPtr("1 ml per 2 L water"),
				AdministrationRoute: sampleStrPtr("Drinking water"),
				ScheduledOn:         completedMed,
				CompletedOn:         &completedMed,
				WithdrawalDays:      sampleInt64Ptr(7),
				Status:              enums.HealthEventStatusCompleted.String(),
				AffectedCount:       sampleInt64Ptr(988),
				CostMinor:           1850000,
				Currency:            "NGN",
				Notes:               sampleStrPtr("Active 7-day withdrawal guardrail before next harvest."),
			},
			{
				TeamID:              team.ID,
				FarmID:              farm.ID,
				ProductionCycleID:   &broilerCycle.ID,
				ProductionUnitID:    &broilerUnit.ID,
				RecordedByID:        &actor.ID,
				EventType:           enums.HealthEventTypeVaccination.String(),
				Title:               "Newcastle Lasota booster (Day 30)",
				ProductName:         sampleStrPtr("LaSota Live Vaccine"),
				AdministrationRoute: sampleStrPtr("Drinking water"),
				ScheduledOn:         today.AddDays(2),
				WithdrawalDays:      sampleInt64Ptr(0),
				Status:              enums.HealthEventStatusScheduled.String(),
				AffectedCount:       sampleInt64Ptr(985),
				CostMinor:           650000,
				Currency:            "NGN",
				Notes:               sampleStrPtr("Withhold chlorine sanitizer 24h before dosing."),
			},
		}
		for i := range healthEvents {
			if err := model.Create(txCtx, &healthEvents[i]); err != nil {
				return err
			}
		}

		// --- Catfish Pond 1 (1,500 Clarias gariepinus juveniles + water alert) ---
		pondUnit := models.ProductionUnit{
			TeamID:      team.ID,
			FarmID:      farm.ID,
			Name:        "Catfish Pond 1",
			UnitType:    enums.ProductionUnitTypePond.String(),
			Size:        sampleDecPtr("150.00"),
			SizeUnit:    sampleStrPtr("sqm"),
			Capacity:    sampleStrPtr("1,500 fish"),
			WaterSource: sampleStrPtr("Borehole"),
			Status:      "in_use",
		}
		if err := model.Create(txCtx, &pondUnit); err != nil {
			return err
		}

		catfishCommodity, _, err := model.FirstOrCreate[models.Commodity](
			txCtx,
			db.Values{
				"team_id": team.ID,
				"name":    "Catfish (Clarias)",
			},
			db.Values{
				"farm_type":        enums.FarmTypeAquaculture.String(),
				"measurement_unit": "kg",
			},
		)
		if err != nil {
			return err
		}

		pondStart := today.AddDays(-45)
		pondEnd := today.AddDays(90)
		catfishCycle := models.ProductionCycle{
			TeamID:                 team.ID,
			FarmID:                 farm.ID,
			Name:                   "Pond 1 — Catfish Batch (Sample)",
			Season:                 sampleStrPtr(season),
			FarmType:               enums.FarmTypeAquaculture.String(),
			EnterpriseSubtype:      sampleStrPtr(enums.EnterpriseSubtypeCatfish.String()),
			BreedOrVariety:         sampleStrPtr("Clarias gariepinus"),
			ProductionMethod:       sampleStrPtr("Concrete pond"),
			PlannedStartOn:         pondStart,
			PlannedEndOn:           &pondEnd,
			ActualStartOn:          &pondStart,
			ExpectedOutputQuantity: sampleDecPtr("1350"),
			ExpectedOutputUnit:     sampleStrPtr("kg"),
			InitialStockCount:      sampleInt64Ptr(1500),
			CurrentStockCount:      sampleInt64Ptr(1472),
			InitialAverageWeightG:  sampleDecPtr("15.0"),
			TargetWeightG:          sampleDecPtr("1000.0"),
			Status:                 enums.ProductionCycleStatusActive.String(),
			PlanVersion:            1,
			PlanSummary:            sampleStrPtr("Juvenile grow-out cycle for Clarias gariepinus (sample data)."),
		}
		if err := model.Create(txCtx, &catfishCycle); err != nil {
			return err
		}
		if _, err := model.Sync(txCtx, &catfishCycle, "production_units", []int64{pondUnit.ID}); err != nil {
			return err
		}
		if _, err := model.SyncWith(txCtx, &catfishCycle, "commodities", map[int64]db.Values{
			catfishCommodity.ID: {
				"role":                     enums.CommodityRolePrimary.String(),
				"expected_output_quantity": sampleDecPtr("1350"),
				"expected_output_unit":     "kg",
			},
		}); err != nil {
			return err
		}

		catfishFeed := models.InventoryItem{
			TeamID:          team.ID,
			FarmID:          &farm.ID,
			Name:            "Catfish Floating Pellets 4mm (15kg)",
			Category:        enums.InventoryCategoryFeed.String(),
			SKU:             sampleStrPtr("SMPL-CF-4MM"),
			Unit:            "bags",
			UnitWeightKg:    sampleDecPtr("15.00"),
			CurrentQuantity: numeric.FromInt(12),
			ReorderLevel:    numeric.FromInt(5),
			UnitCostMinor:   2400000,
			Currency:        "NGN",
			SupplierName:    sampleStrPtr("BlueAqua Feeds"),
			IsActive:        &isActive,
		}
		if err := model.Create(txCtx, &catfishFeed); err != nil {
			return err
		}

		catfishCost := int64(2400000)
		catfishMovements := []models.InventoryMovement{
			{
				TeamID:            team.ID,
				InventoryItemID:   catfishFeed.ID,
				FarmID:            &farm.ID,
				ProductionCycleID: &catfishCycle.ID,
				RecordedByID:      &actor.ID,
				MovementType:      enums.InventoryMovementTypePurchase.String(),
				Quantity:          numeric.FromInt(18),
				UnitCostMinor:     &catfishCost,
				TotalCostMinor:    18 * catfishCost,
				Currency:          "NGN",
				MovementDate:      today.AddDays(-30),
				Reference:         sampleStrPtr("PO-SMPL-002"),
			},
			{
				TeamID:            team.ID,
				InventoryItemID:   catfishFeed.ID,
				FarmID:            &farm.ID,
				ProductionCycleID: &catfishCycle.ID,
				RecordedByID:      &actor.ID,
				MovementType:      enums.InventoryMovementTypeUsage.String(),
				Quantity:          numeric.FromInt(6),
				UnitCostMinor:     &catfishCost,
				TotalCostMinor:    6 * catfishCost,
				Currency:          "NGN",
				MovementDate:      today.AddDays(-5),
				Reference:         sampleStrPtr("USG-SMPL-002"),
			},
		}
		for i := range catfishMovements {
			if err := model.Create(txCtx, &catfishMovements[i]); err != nil {
				return err
			}
		}

		// Water quality logs — latest reading triggers mild DO/ammonia warning (< 4.0 DO, > 0.5 NH3).
		type pondLog struct {
			offset    int
			mortality int64
			feedKg    string
			avgWtG    string
			ph        string
			tempC     string
			doMgL     string
			ammonia   string
			exchanged bool
			notes     string
		}
		pondLogs := []pondLog{
			{offset: -4, mortality: 12, feedKg: "4.50", avgWtG: "115.0", ph: "7.20", tempC: "28.5", doMgL: "5.40", ammonia: "0.220", exchanged: true, notes: "40% partial water exchange completed; strong feeding response."},
			{offset: -2, mortality: 9, feedKg: "4.80", avgWtG: "122.0", ph: "7.05", tempC: "29.1", doMgL: "4.60", ammonia: "0.380", exchanged: false, notes: "Water slightly cloudy; monitor dissolved oxygen tomorrow."},
			{offset: 0, mortality: 7, feedKg: "4.60", avgWtG: "128.0", ph: "6.90", tempC: "29.8", doMgL: "3.60", ammonia: "0.580", exchanged: false, notes: "Mild DO dip and elevated ammonia — schedule 30% pond flush."},
		}
		for _, pl := range pondLogs {
			log := models.ProductionLog{
				TeamID:             team.ID,
				FarmID:             farm.ID,
				ProductionCycleID:  &catfishCycle.ID,
				ProductionUnitID:   &pondUnit.ID,
				RecordedByID:       &actor.ID,
				InventoryItemID:    &catfishFeed.ID,
				LogDate:            today.AddDays(pl.offset),
				Domain:             enums.ProductionLogDomainAquaculture.String(),
				MortalityCount:     pl.mortality,
				FeedUsedKg:         sampleDecPtr(pl.feedKg),
				FeedType:           sampleStrPtr("Floating Pellets"),
				FeedPelletSizeMm:   sampleStrPtr("4mm"),
				AverageWeightG:     sampleDecPtr(pl.avgWtG),
				SampleSize:         sampleInt64Ptr(30),
				WaterPH:            sampleDecPtr(pl.ph),
				WaterTempC:         sampleDecPtr(pl.tempC),
				DissolvedOxygenMgL: sampleDecPtr(pl.doMgL),
				AmmoniaMgL:         sampleDecPtr(pl.ammonia),
				WaterExchanged:     pl.exchanged,
				Notes:              sampleStrPtr(pl.notes),
			}
			if err := model.Create(txCtx, &log); err != nil {
				return err
			}
		}

		// --- Finance: 1 NGN cycle Budget + 4 BudgetLines + 4 Expenses ---
		budget := models.Budget{
			TeamID:            team.ID,
			FarmID:            farm.ID,
			ProductionCycleID: &broilerCycle.ID,
			CreatedByID:       &actor.ID,
			ApprovedByID:      &actor.ID,
			Name:              "Broiler Batch 1 Budget (Sample)",
			Status:            enums.BudgetStatusApproved.String(),
			Currency:          "NGN",
			PeriodStartOn:     &broilerStart,
			PeriodEndOn:       &broilerEnd,
			Notes:             sampleStrPtr("Approved cycle budget for sample profitability tracking."),
			ApprovedAt:        &now,
		}
		if err := model.Create(txCtx, &budget); err != nil {
			return err
		}

		lineSpecs := []struct {
			slug   string
			desc   string
			amount int64
			order  int64
		}{
			{slug: "seeds-stock", desc: "Day-old chicks (1,000 Cobb 500)", amount: 95000000, order: 1},
			{slug: "feeding", desc: "Broiler starter, grower & finisher feed", amount: 155000000, order: 2},
			{slug: "health-care", desc: "Vaccines, vitamins & vet prophylaxis", amount: 25000000, order: 3},
			{slug: "labour", desc: "Pen labour & brooding utilities", amount: 20000000, order: 4},
		}
		linesBySlug := make(map[string]models.BudgetLine, len(lineSpecs))
		for _, ls := range lineSpecs {
			catID := categoryIDs[ls.slug]
			var catPtr *int64
			if catID > 0 {
				id := catID
				catPtr = &id
			}
			line := models.BudgetLine{
				TeamID:             team.ID,
				FarmID:             farm.ID,
				ProductionCycleID:  &broilerCycle.ID,
				BudgetID:           budget.ID,
				ExpenseCategoryID:  catPtr,
				Description:        ls.desc,
				PlannedAmountMinor: ls.amount,
				Currency:           "NGN",
				SortOrder:          ls.order,
			}
			if err := model.Create(txCtx, &line); err != nil {
				return err
			}
			linesBySlug[ls.slug] = line
		}

		expenseSpecs := []struct {
			slug   string
			offset int
			vendor string
			method string
			desc   string
			amount int64
		}{
			{slug: "seeds-stock", offset: -28, vendor: "Agrited Hatcheries", method: "bank_transfer", desc: "1,000 Cobb 500 day-old chicks", amount: 95000000},
			{slug: "feeding", offset: -28, vendor: "Ultima Feeds Ogun", method: "bank_transfer", desc: "20 bags Broiler Starter Mash", amount: 39000000},
			{slug: "health-care", offset: -3, vendor: "VetCare Agro", method: "cash", desc: "Vaccines and Enroflox 10% oral pack", amount: 2500000},
			{slug: "labour", offset: -7, vendor: "Farm Payroll", method: "bank_transfer", desc: "Poultry attendant stipend (Weeks 1–4)", amount: 12000000},
		}
		for _, es := range expenseSpecs {
			catID := categoryIDs[es.slug]
			line := linesBySlug[es.slug]
			expense := models.Expense{
				TeamID:                   team.ID,
				FarmID:                   farm.ID,
				ProductionCycleID:        &broilerCycle.ID,
				BudgetID:                 &budget.ID,
				BudgetLineID:             &line.ID,
				ExpenseCategoryID:        catID,
				RecordedByID:             &actor.ID,
				IncurredOn:               today.AddDays(es.offset),
				Vendor:                   sampleStrPtr(es.vendor),
				PaymentMethod:            sampleStrPtr(es.method),
				Description:              es.desc,
				AmountMinor:              es.amount,
				Currency:                 "NGN",
				Status:                   enums.ExpenseStatusApproved.String(),
				InvestorVisibilityStatus: "internal",
			}
			if err := model.Create(txCtx, &expense); err != nil {
				return err
			}
		}

		// --- Partial Harvest & Sale (recorded prior to withdrawal window) ---
		harvestDate := today.AddDays(-5)
		harvest := models.HarvestRecord{
			TeamID:                   team.ID,
			FarmID:                   farm.ID,
			ProductionUnitID:         &broilerUnit.ID,
			ProductionCycleID:        &broilerCycle.ID,
			CommodityID:              broilerCommodity.ID,
			RecordedByID:             &actor.ID,
			HarvestedOn:              harvestDate,
			Stage:                    enums.HarvestStageRecurring.String(),
			SequenceNumber:           1,
			Quantity:                 numeric.FromInt(120),
			QuantityUnit:             "birds",
			QualityNotes:             sampleStrPtr("Early thinning batch averaging 1.45 kg live weight."),
			LabourCostMinor:          1500000,
			Currency:                 "NGN",
			Status:                   enums.HarvestRecordStatusSold.String(),
			InvestorVisibilityStatus: "internal",
		}
		if err := model.Create(txCtx, &harvest); err != nil {
			return err
		}

		sale := models.SaleRecord{
			TeamID:                   team.ID,
			FarmID:                   farm.ID,
			ProductionCycleID:        &broilerCycle.ID,
			HarvestRecordID:          harvest.ID,
			CommodityID:              broilerCommodity.ID,
			RecordedByID:             &actor.ID,
			SoldOn:                   harvestDate,
			BuyerName:                "Ifo Fresh Foods (Sample)",
			Quantity:                 numeric.FromInt(120),
			QuantityUnit:             "birds",
			UnitPriceMinor:           420000,
			GrossAmountMinor:         50400000,
			DeductionAmountMinor:     1400000,
			NetAmountMinor:           49000000,
			Currency:                 "NGN",
			PaymentStatus:            enums.SalePaymentStatusPaid.String(),
			Reference:                sampleStrPtr("INV-SMPL-001"),
			InvestorVisibilityStatus: "internal",
			Notes:                    sampleStrPtr("Early thinning sale prior to Enrofloxacin treatment."),
		}
		if err := model.Create(txCtx, &sale); err != nil {
			return err
		}

		// --- 3 Field Diary entries ---
		activities := []models.FarmActivity{
			{
				TeamID:            team.ID,
				FarmID:            farm.ID,
				ProductionUnitID:  &broilerUnit.ID,
				ProductionCycleID: &broilerCycle.ID,
				CommodityID:       &broilerCommodity.ID,
				RecordedByID:      &actor.ID,
				ActivityDate:      today.AddDays(-2),
				ActivityType:      "inspection",
				Description:       "Weighed 50 sample broilers; average reached 1.32 kg with healthy crop fill.",
				InputsUsed:        sampleStrPtr("Weighing scale, crate"),
				LabourUsed:        sampleStrPtr("2 attendants (1 hour)"),
				Status:            enums.FarmActivityStatusCompleted.String(),
				SourceType:        "manual",
			},
			{
				TeamID:            team.ID,
				FarmID:            farm.ID,
				ProductionUnitID:  &broilerUnit.ID,
				ProductionCycleID: &broilerCycle.ID,
				CommodityID:       &broilerCommodity.ID,
				RecordedByID:      &actor.ID,
				ActivityDate:      today.AddDays(-1),
				ActivityType:      "inventory",
				Description:       "Audited feed store: 4 bags of Broiler Starter Mash left — below 10-bag reorder level.",
				NextActivity:      sampleStrPtr("Reorder 20 bags grower/finisher feed."),
				Status:            enums.FarmActivityStatusCompleted.String(),
				SourceType:        "manual",
			},
			{
				TeamID:            team.ID,
				FarmID:            farm.ID,
				ProductionUnitID:  &pondUnit.ID,
				ProductionCycleID: &catfishCycle.ID,
				CommodityID:       &catfishCommodity.ID,
				RecordedByID:      &actor.ID,
				ActivityDate:      today,
				ActivityType:      "water_quality",
				Description:       "Tested Catfish Pond 1: pH 6.9, DO 3.6 mg/L, Ammonia 0.58 mg/L (mild alert).",
				NextActivity:      sampleStrPtr("Flush 30% pond water and re-test DO in the morning."),
				Status:            enums.FarmActivityStatusCompleted.String(),
				SourceType:        "manual",
			},
		}
		for i := range activities {
			if err := model.Create(txCtx, &activities[i]); err != nil {
				return err
			}
		}

		// --- 3 Farm Tasks (1 completed, 1 due soon, 1 overdue) ---
		completedDue := today.AddDays(-3)
		soonDue := today.AddDays(2)
		overdueDue := today.AddDays(-1)
		tasks := []models.FarmTask{
			{
				TeamID:            team.ID,
				FarmID:            farm.ID,
				ProductionUnitID:  &broilerUnit.ID,
				ProductionCycleID: &broilerCycle.ID,
				CreatedByID:       &actor.ID,
				CompletedByID:     &actor.ID,
				Title:             "Sanitize drinkers & turn brooding litter",
				ActivityType:      sampleStrPtr("biosecurity"),
				Description:       sampleStrPtr("Weekly hygiene sweep across Broiler House 1."),
				PlannedFor:        &completedDue,
				DueOn:             completedDue,
				Status:            enums.FarmTaskStatusCompleted.String(),
				CompletedAt:       &now,
			},
			{
				TeamID:            team.ID,
				FarmID:            farm.ID,
				ProductionUnitID:  &broilerUnit.ID,
				ProductionCycleID: &broilerCycle.ID,
				CreatedByID:       &actor.ID,
				Title:             "Administer Newcastle Lasota booster (Day 30)",
				ActivityType:      sampleStrPtr("vaccination"),
				Description:       sampleStrPtr("Withhold chlorinated water 24 hours prior to vaccination."),
				PlannedFor:        &soonDue,
				DueOn:             soonDue,
				Status:            enums.FarmTaskStatusPlanned.String(),
			},
			{
				TeamID:            team.ID,
				FarmID:            farm.ID,
				ProductionUnitID:  &pondUnit.ID,
				ProductionCycleID: &catfishCycle.ID,
				CreatedByID:       &actor.ID,
				Title:             "Flush 30% water in Catfish Pond 1 & restock feed",
				ActivityType:      sampleStrPtr("water_quality"),
				Description:       sampleStrPtr("Address mild DO/ammonia alert and replenish Broiler Starter Mash."),
				PlannedFor:        &overdueDue,
				DueOn:             overdueDue,
				Status:            enums.FarmTaskStatusPlanned.String(),
			},
		}
		for i := range tasks {
			if err := model.Create(txCtx, &tasks[i]); err != nil {
				return err
			}
		}

		subjectType, subjectID := audit.SubjectRef("farm", farm.ID)
		_, err = audit.Record(txCtx, audit.Input{
			TeamID:      &team.ID,
			ActorID:     &actor.ID,
			Action:      "farm.sample_created",
			SubjectType: subjectType,
			SubjectID:   subjectID,
			NewValues: map[string]any{
				"farm_name": farm.Name,
				"is_sample": true,
				"units":     2,
				"cycles":    2,
			},
		})
		return err
	})
	if err != nil {
		return models.Farm{}, err
	}

	return farm, nil
}

// ClearSampleFarms removes every sample farm owned by team, explicitly deleting tables
// with NullOnDelete/missing foreign keys before deleting the farms rows to leave zero orphans.
func ClearSampleFarms(ctx context.Context, team models.Team, actor models.User) (int64, error) {
	var deleted int64

	err := db.Transaction(ctx, func(txCtx context.Context) error {
		farmIDs, err := db.Table("farms").
			Where("team_id", "=", team.ID).
			Where("is_sample", "=", true).
			Pluck[int64](txCtx, "id")
		if err != nil {
			return err
		}
		if len(farmIDs) == 0 {
			return nil
		}

		itemIDs, err := db.Table("inventory_items").
			Where("team_id", "=", team.ID).
			WhereIn("farm_id", farmIDs).
			Pluck[int64](txCtx, "id")
		if err != nil {
			return err
		}

		// Delete inventory movements referencing either the sample farms or sample inventory items.
		if _, err := db.Table("inventory_movements").
			Where("team_id", "=", team.ID).
			WhereIn("farm_id", farmIDs).
			Delete(txCtx); err != nil {
			return err
		}
		if len(itemIDs) > 0 {
			if _, err := db.Table("inventory_movements").
				Where("team_id", "=", team.ID).
				WhereIn("inventory_item_id", itemIDs).
				Delete(txCtx); err != nil {
				return err
			}
		}

		for _, table := range []string{
			"inventory_items",
			"report_artifacts",
			"whatsapp_intakes",
			"approval_requests",
			"ai_summaries",
		} {
			if _, err := db.Table(table).
				Where("team_id", "=", team.ID).
				WhereIn("farm_id", farmIDs).
				Delete(txCtx); err != nil {
				return err
			}
		}

		affected, err := db.Table("farms").
			Where("team_id", "=", team.ID).
			WhereIn("id", farmIDs).
			Delete(txCtx)
		if err != nil {
			return err
		}
		deleted = int64(affected)

		subjectType, subjectID := audit.SubjectRef("team", team.ID)
		_, err = audit.Record(txCtx, audit.Input{
			TeamID:      &team.ID,
			ActorID:     &actor.ID,
			Action:      "farm.sample_cleared",
			SubjectType: subjectType,
			SubjectID:   subjectID,
			NewValues: map[string]any{
				"deleted_count": deleted,
				"farm_ids":      farmIDs,
			},
		})
		return err
	})
	if err != nil {
		return 0, err
	}

	return deleted, nil
}

func findExistingSampleFarm(ctx context.Context, teamID int64) (models.Farm, bool, error) {
	farm, err := model.Query[models.Farm]().
		WhereEq("team_id", teamID).
		WhereEq("is_sample", true).
		OrderBy("id").
		First(ctx)
	if err != nil {
		if _, missing := errors.AsType[*db.NotFoundError](err); missing {
			return models.Farm{}, false, nil
		}
		return models.Farm{}, false, err
	}
	return farm, true, nil
}

func sampleExpenseCategoryIDs(ctx context.Context, teamID int64) (map[string]int64, error) {
	categories, err := model.Query[models.ExpenseCategory]().
		WhereEq("team_id", teamID).
		Get(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[string]int64, len(categories))
	for _, cat := range categories {
		out[cat.Slug] = cat.ID
	}
	return out, nil
}

func sampleStrPtr(s string) *string {
	return &s
}

func sampleInt64Ptr(v int64) *int64 {
	return &v
}

func sampleDecPtr(raw string) *numeric.Decimal {
	d, err := numeric.Parse(raw)
	if err != nil {
		panic("sample_farm: invalid decimal literal " + raw + ": " + err.Error())
	}
	return &d
}
