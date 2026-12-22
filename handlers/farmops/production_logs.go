package farmops

import (
	"net/http"

	"go.laravel.com/web"

	farmopsact "app/actions/farmops"
	"app/enums"
	"app/support"
)

// ProductionLogStore serves POST /{current_team}/farms/{farm}/production-cycles/{production_cycle}/production-logs.
func ProductionLogStore(r *web.Request) *web.Response {
	user, team, errResp := resolveTeamContext(r)
	if errResp != nil {
		return errResp
	}
	if resp := canManageFieldWork(r, user, team); resp != nil {
		return resp
	}
	farm, errResp := resolveFarm(r, team.ID, "farm")
	if errResp != nil {
		return errResp
	}
	cycle, errResp := resolveCycle(r, team.ID, farm.ID, "production_cycle")
	if errResp != nil {
		return errResp
	}

	var (
		data    map[string]any
		uploads []*web.Upload
	)
	if isMultipartRequest(r) {
		var form struct {
			LogDate              string        `json:"log_date"`
			Domain               string        `json:"domain"`
			ProductionUnitID     string        `json:"production_unit_id"`
			InventoryItemID      string        `json:"inventory_item_id"`
			MortalityCount       string        `json:"mortality_count"`
			CullCount            string        `json:"cull_count"`
			FeedUsedKg           string        `json:"feed_used_kg"`
			FeedType             string        `json:"feed_type"`
			FeedPelletSizeMm     string        `json:"feed_pellet_size_mm"`
			WaterUsedLiters      string        `json:"water_used_liters"`
			AverageWeightG       string        `json:"average_weight_g"`
			SampleSize           string        `json:"sample_size"`
			EggsCollected        string        `json:"eggs_collected"`
			EggsDamaged          string        `json:"eggs_damaged"`
			WaterPH              string        `json:"water_ph"`
			WaterTempC           string        `json:"water_temp_c"`
			DissolvedOxygenMgL   string        `json:"dissolved_oxygen_mg_l"`
			AmmoniaMgL           string        `json:"ammonia_mg_l"`
			WaterExchanged       string        `json:"water_exchanged"`
			GrowthStage          string        `json:"growth_stage"`
			RainfallMm           string        `json:"rainfall_mm"`
			IrrigationApplied    string        `json:"irrigation_applied"`
			PestPressure         string        `json:"pest_pressure"`
			DiseaseObserved      string        `json:"disease_observed"`
			InputAppliedName     string        `json:"input_applied_name"`
			InputAppliedQuantity string        `json:"input_applied_quantity"`
			InputAppliedUnit     string        `json:"input_applied_unit"`
			WeatherNotes         string        `json:"weather_notes"`
			Notes                string        `json:"notes"`
			EvidenceCaption      string        `json:"evidence_caption"`
			Evidence             []*web.Upload `json:"evidence"`
		}
		if err := r.BindInto(&form); err != nil {
			return web.Invalid("log_date", "Invalid request body.")
		}
		data = map[string]any{
			"log_date":               form.LogDate,
			"domain":                 form.Domain,
			"production_unit_id":     form.ProductionUnitID,
			"inventory_item_id":      form.InventoryItemID,
			"mortality_count":        form.MortalityCount,
			"cull_count":             form.CullCount,
			"feed_used_kg":           form.FeedUsedKg,
			"feed_type":              form.FeedType,
			"feed_pellet_size_mm":    form.FeedPelletSizeMm,
			"water_used_liters":      form.WaterUsedLiters,
			"average_weight_g":       form.AverageWeightG,
			"sample_size":            form.SampleSize,
			"eggs_collected":         form.EggsCollected,
			"eggs_damaged":           form.EggsDamaged,
			"water_ph":               form.WaterPH,
			"water_temp_c":           form.WaterTempC,
			"dissolved_oxygen_mg_l":  form.DissolvedOxygenMgL,
			"ammonia_mg_l":           form.AmmoniaMgL,
			"water_exchanged":        form.WaterExchanged,
			"growth_stage":           form.GrowthStage,
			"rainfall_mm":            form.RainfallMm,
			"irrigation_applied":     form.IrrigationApplied,
			"pest_pressure":          form.PestPressure,
			"disease_observed":       form.DiseaseObserved,
			"input_applied_name":     form.InputAppliedName,
			"input_applied_quantity": form.InputAppliedQuantity,
			"input_applied_unit":     form.InputAppliedUnit,
			"weather_notes":          form.WeatherNotes,
			"notes":                  form.Notes,
			"evidence_caption":       form.EvidenceCaption,
		}
		uploads = form.Evidence
	} else {
		var err error
		data, _, err = parseInputMap(r)
		if err != nil {
			return web.Invalid("log_date", "Invalid request body.")
		}
	}

	errs := map[string]string{}
	logDate, ok := mapDatePtr(data, "log_date")
	if !ok || logDate == nil {
		errs["log_date"] = "The log date field is required."
	}
	domain := mapString(data, "domain")
	if !enums.ProductionLogDomain(domain).Valid() {
		errs["domain"] = "The selected domain is invalid."
	}

	unitID, ok := mapInt64Ptr(data, "production_unit_id")
	if !ok {
		errs["production_unit_id"] = "Invalid production unit ID."
	} else if unitID != nil {
		exists, err := recordExistsForTeam(r, "production_units", team.ID, *unitID, [2]any{"farm_id", farm.ID})
		if err != nil {
			return web.Fail(err)
		}
		if !exists {
			errs["production_unit_id"] = "The selected production unit does not belong to this farm."
		}
	}

	invID, ok := mapInt64Ptr(data, "inventory_item_id")
	if !ok {
		errs["inventory_item_id"] = "Invalid inventory item ID."
	} else if invID != nil {
		exists, err := recordExistsForTeam(r, "inventory_items", team.ID, *invID)
		if err != nil {
			return web.Fail(err)
		}
		if !exists {
			errs["inventory_item_id"] = "The selected inventory item does not belong to this team."
		}
	}

	mortality, ok := mapInt64Ptr(data, "mortality_count")
	if !ok || (mortality != nil && *mortality < 0) {
		errs["mortality_count"] = "Mortality count must be a non-negative integer."
	}
	cull, ok := mapInt64Ptr(data, "cull_count")
	if !ok || (cull != nil && *cull < 0) {
		errs["cull_count"] = "Cull count must be a non-negative integer."
	}
	sampleSize, ok := mapInt64Ptr(data, "sample_size")
	if !ok || (sampleSize != nil && *sampleSize < 1) {
		errs["sample_size"] = "Sample size must be at least 1."
	}
	eggsCollected, ok := mapInt64Ptr(data, "eggs_collected")
	if !ok || (eggsCollected != nil && *eggsCollected < 0) {
		errs["eggs_collected"] = "Eggs collected must be a non-negative integer."
	}
	eggsDamaged, ok := mapInt64Ptr(data, "eggs_damaged")
	if !ok || (eggsDamaged != nil && *eggsDamaged < 0) {
		errs["eggs_damaged"] = "Eggs damaged must be a non-negative integer."
	}

	feedUsed, ok := mapDecimalPtr(data, "feed_used_kg")
	if !ok || (feedUsed != nil && feedUsed.Sign() < 0) {
		errs["feed_used_kg"] = "Feed used must be non-negative."
	}
	waterUsed, ok := mapDecimalPtr(data, "water_used_liters")
	if !ok || (waterUsed != nil && waterUsed.Sign() < 0) {
		errs["water_used_liters"] = "Water used must be non-negative."
	}
	avgWeight, ok := mapDecimalPtr(data, "average_weight_g")
	if !ok || (avgWeight != nil && avgWeight.Sign() < 0) {
		errs["average_weight_g"] = "Average weight must be non-negative."
	}
	waterPH, ok := mapDecimalPtr(data, "water_ph")
	if !ok || (waterPH != nil && (waterPH.Float64() < 0 || waterPH.Float64() > 14)) {
		errs["water_ph"] = "Water pH must be between 0 and 14."
	}
	waterTemp, ok := mapDecimalPtr(data, "water_temp_c")
	if !ok || (waterTemp != nil && (waterTemp.Float64() < 0 || waterTemp.Float64() > 60)) {
		errs["water_temp_c"] = "Water temp must be between 0 and 60°C."
	}
	dissolvedOxygen, ok := mapDecimalPtr(data, "dissolved_oxygen_mg_l")
	if !ok || (dissolvedOxygen != nil && (dissolvedOxygen.Float64() < 0 || dissolvedOxygen.Float64() > 30)) {
		errs["dissolved_oxygen_mg_l"] = "Dissolved oxygen must be between 0 and 30 mg/L."
	}
	ammonia, ok := mapDecimalPtr(data, "ammonia_mg_l")
	if !ok || (ammonia != nil && (ammonia.Float64() < 0 || ammonia.Float64() > 20)) {
		errs["ammonia_mg_l"] = "Ammonia must be between 0 and 20 mg/L."
	}
	rainfall, ok := mapDecimalPtr(data, "rainfall_mm")
	if !ok || (rainfall != nil && rainfall.Sign() < 0) {
		errs["rainfall_mm"] = "Rainfall must be non-negative."
	}
	inputAppliedQty, ok := mapDecimalPtr(data, "input_applied_quantity")
	if !ok || (inputAppliedQty != nil && inputAppliedQty.Sign() < 0) {
		errs["input_applied_quantity"] = "Input applied quantity must be non-negative."
	}

	growthStage := mapStringPtr(data, "growth_stage")
	if growthStage != nil && !enums.CropGrowthStage(*growthStage).Valid() {
		errs["growth_stage"] = "The selected growth stage is invalid."
	}
	pestPressure := mapStringPtr(data, "pest_pressure")
	if pestPressure != nil && !enums.PestPressure(*pestPressure).Valid() {
		errs["pest_pressure"] = "The selected pest pressure is invalid."
	}

	validateLength(errs, "notes", mapString(data, "notes"), 2000)
	validateLength(errs, "evidence_caption", mapString(data, "evidence_caption"), 255)

	if len(errs) > 0 {
		return invalidMap(errs)
	}

	var mortVal, cullVal int64
	if mortality != nil {
		mortVal = *mortality
	}
	if cull != nil {
		cullVal = *cull
	}

	log, err := farmopsact.RecordProductionLog(r, *team, farm, &cycle, *user, farmopsact.RecordProductionLogInput{
		ProductionUnitID:     unitID,
		InventoryItemID:      invID,
		LogDate:              *logDate,
		Domain:               domain,
		MortalityCount:       mortVal,
		CullCount:            cullVal,
		FeedUsedKg:           feedUsed,
		FeedType:             mapStringPtr(data, "feed_type"),
		FeedPelletSizeMm:     mapStringPtr(data, "feed_pellet_size_mm"),
		WaterUsedLiters:      waterUsed,
		AverageWeightG:       avgWeight,
		SampleSize:           sampleSize,
		EggsCollected:        eggsCollected,
		EggsDamaged:          eggsDamaged,
		WaterPH:              waterPH,
		WaterTempC:           waterTemp,
		DissolvedOxygenMgL:   dissolvedOxygen,
		AmmoniaMgL:           ammonia,
		WaterExchanged:       mapBool(data, "water_exchanged"),
		GrowthStage:          growthStage,
		RainfallMm:           rainfall,
		IrrigationApplied:    mapBool(data, "irrigation_applied"),
		PestPressure:         pestPressure,
		DiseaseObserved:      mapStringPtr(data, "disease_observed"),
		InputAppliedName:     mapStringPtr(data, "input_applied_name"),
		InputAppliedQuantity: inputAppliedQty,
		InputAppliedUnit:     mapStringPtr(data, "input_applied_unit"),
		WeatherNotes:         mapStringPtr(data, "weather_notes"),
		Notes:                mapStringPtr(data, "notes"),
		EvidenceUploads:      uploads,
		EvidenceCaption:      mapStringPtr(data, "evidence_caption"),
	})
	if err != nil {
		return handleActionError(err)
	}

	if r.ExpectsJSON() {
		res := web.JSON(map[string]any{
			"id":      log.ID,
			"message": "Daily production log recorded.",
		})
		res.Status = http.StatusCreated
		return res
	}

	support.SuccessToast("Daily production log recorded.").Flash(r)
	return web.Back()
}

// ProductionLogDestroy serves DELETE /{current_team}/farms/{farm}/production-cycles/{production_cycle}/production-logs/{production_log}.
func ProductionLogDestroy(r *web.Request) *web.Response {
	user, team, errResp := resolveTeamContext(r)
	if errResp != nil {
		return errResp
	}
	if resp := canManageFarmOps(r, user, team); resp != nil {
		return resp
	}
	farm, errResp := resolveFarm(r, team.ID, "farm")
	if errResp != nil {
		return errResp
	}
	cycle, errResp := resolveCycle(r, team.ID, farm.ID, "production_cycle")
	if errResp != nil {
		return errResp
	}
	log, errResp := resolveProductionLog(r, team.ID, farm.ID, cycle.ID, "production_log")
	if errResp != nil {
		return errResp
	}

	if err := farmopsact.DeleteProductionLog(r, *team, log, *user); err != nil {
		return handleActionError(err)
	}

	support.SuccessToast("Production log removed.").Flash(r)
	return web.Back()
}
