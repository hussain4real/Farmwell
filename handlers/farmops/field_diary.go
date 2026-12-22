package farmops

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	farmopsact "app/actions/farmops"
	"app/enums"
	"app/support"
)

// FieldDiaryIndex serves GET /{current_team}/field-diary.
func FieldDiaryIndex(r *web.Request) *web.Response {
	user, team, errResp := resolveTeamContext(r)
	if errResp != nil {
		return errResp
	}
	if resp := canViewFieldWork(r, user, team); resp != nil {
		return resp
	}

	props, err := farmopsact.BuildFieldDiaryPageData(r, *team, *user)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("field-diary/Index", props)
}

// FarmActivityStore serves POST /{current_team}/farm-activities.
func FarmActivityStore(r *web.Request) *web.Response {
	user, team, errResp := resolveTeamContext(r)
	if errResp != nil {
		return errResp
	}
	if resp := canManageFieldWork(r, user, team); resp != nil {
		return resp
	}

	var (
		data    map[string]any
		uploads []*web.Upload
	)
	if isMultipartRequest(r) {
		var form struct {
			FarmID              string        `json:"farm_id"`
			ProductionUnitID    string        `json:"production_unit_id"`
			ProductionCycleID   string        `json:"production_cycle_id"`
			CommodityID         string        `json:"commodity_id"`
			ActivityDate        string        `json:"activity_date"`
			ActivityType        string        `json:"activity_type"`
			Description         string        `json:"description"`
			InputsUsed          string        `json:"inputs_used"`
			LabourUsed          string        `json:"labour_used"`
			Cost                string        `json:"cost"`
			Remarks             string        `json:"remarks"`
			NextActivity        string        `json:"next_activity"`
			Status              string        `json:"status"`
			InternalNotes       string        `json:"internal_notes"`
			InvestorSafeSummary string        `json:"investor_safe_summary"`
			EvidenceCaption     string        `json:"evidence_caption"`
			EvidenceVisibility  string        `json:"evidence_visibility"`
			Evidence            []*web.Upload `json:"evidence"`
		}
		if err := r.BindInto(&form); err != nil {
			return web.Invalid("farm_id", "Invalid request body.")
		}
		data = map[string]any{
			"farm_id":               form.FarmID,
			"production_unit_id":    form.ProductionUnitID,
			"production_cycle_id":   form.ProductionCycleID,
			"commodity_id":          form.CommodityID,
			"activity_date":         form.ActivityDate,
			"activity_type":         form.ActivityType,
			"description":           form.Description,
			"inputs_used":           form.InputsUsed,
			"labour_used":           form.LabourUsed,
			"cost":                  form.Cost,
			"remarks":               form.Remarks,
			"next_activity":         form.NextActivity,
			"internal_notes":        form.InternalNotes,
			"investor_safe_summary": form.InvestorSafeSummary,
			"evidence_caption":      form.EvidenceCaption,
			"evidence_visibility":   form.EvidenceVisibility,
		}
		if form.Status != "" {
			data["status"] = form.Status
		}
		uploads = form.Evidence
	} else {
		var err error
		data, _, err = parseInputMap(r)
		if err != nil {
			return web.Invalid("farm_id", "Invalid request body.")
		}
	}

	errs := map[string]string{}
	farmID, ok := mapInt64Ptr(data, "farm_id")
	if !ok || farmID == nil || *farmID <= 0 {
		errs["farm_id"] = "The farm field is required."
	} else {
		exists, err := recordExistsForTeam(r, "farms", team.ID, *farmID)
		if err != nil {
			return web.Fail(err)
		}
		if !exists {
			errs["farm_id"] = "The selected farm does not belong to this team."
		}
	}

	unitID, ok := mapInt64Ptr(data, "production_unit_id")
	if !ok {
		errs["production_unit_id"] = "Invalid production unit ID."
	} else if unitID != nil && farmID != nil {
		exists, err := recordExistsForTeam(r, "production_units", team.ID, *unitID, [2]any{"farm_id", *farmID})
		if err != nil {
			return web.Fail(err)
		}
		if !exists {
			errs["production_unit_id"] = "The selected production unit does not belong to this farm."
		}
	}

	cycleID, ok := mapInt64Ptr(data, "production_cycle_id")
	if !ok {
		errs["production_cycle_id"] = "Invalid production cycle ID."
	} else if cycleID != nil && farmID != nil {
		exists, err := recordExistsForTeam(r, "production_cycles", team.ID, *cycleID, [2]any{"farm_id", *farmID})
		if err != nil {
			return web.Fail(err)
		}
		if !exists {
			errs["production_cycle_id"] = "The selected production cycle does not belong to this farm."
		}
	}

	commodityID, ok := mapInt64Ptr(data, "commodity_id")
	if !ok {
		errs["commodity_id"] = "Invalid commodity ID."
	} else if commodityID != nil {
		exists, err := recordExistsForTeam(r, "commodities", team.ID, *commodityID)
		if err != nil {
			return web.Fail(err)
		}
		if !exists {
			errs["commodity_id"] = "The selected commodity does not belong to this team."
		}
	}

	activityDate, ok := mapDatePtr(data, "activity_date")
	if !ok || activityDate == nil {
		errs["activity_date"] = "The activity date field is required."
	}
	activityType := mapString(data, "activity_type")
	if activityType == "" {
		errs["activity_type"] = "The activity type field is required."
	} else {
		validateLength(errs, "activity_type", activityType, 100)
	}
	description := mapString(data, "description")
	if description == "" {
		errs["description"] = "The description field is required."
	} else {
		validateLength(errs, "description", description, 4000)
	}
	cost, ok := mapDecimalPtr(data, "cost")
	if !ok || (cost != nil && cost.Sign() < 0) {
		errs["cost"] = "Cost must be non-negative."
	}
	status := mapString(data, "status")
	if mapHas(data, "status") && !enums.FarmActivityStatus(status).Valid() {
		errs["status"] = "The selected status is invalid."
	}
	visibility := mapString(data, "evidence_visibility")
	if visibility != "" && visibility != "private" && visibility != "investor_visible" {
		errs["evidence_visibility"] = "Invalid evidence visibility."
	}
	validateLength(errs, "inputs_used", mapString(data, "inputs_used"), 2000)
	validateLength(errs, "labour_used", mapString(data, "labour_used"), 2000)
	validateLength(errs, "remarks", mapString(data, "remarks"), 2000)
	validateLength(errs, "next_activity", mapString(data, "next_activity"), 2000)
	validateLength(errs, "internal_notes", mapString(data, "internal_notes"), 4000)
	validateLength(errs, "investor_safe_summary", mapString(data, "investor_safe_summary"), 2000)
	validateLength(errs, "evidence_caption", mapString(data, "evidence_caption"), 255)

	if len(errs) > 0 {
		return invalidMap(errs)
	}

	if _, err := farmopsact.RecordFarmActivity(r, *team, *user, farmopsact.RecordFarmActivityInput{
		FarmID:              *farmID,
		ProductionUnitID:    unitID,
		ProductionCycleID:   cycleID,
		CommodityID:         commodityID,
		ActivityDate:        *activityDate,
		ActivityType:        activityType,
		Description:         description,
		InputsUsed:          mapStringPtr(data, "inputs_used"),
		LabourUsed:          mapStringPtr(data, "labour_used"),
		Cost:                cost,
		Remarks:             mapStringPtr(data, "remarks"),
		NextActivity:        mapStringPtr(data, "next_activity"),
		Status:              status,
		InternalNotes:       mapStringPtr(data, "internal_notes"),
		InvestorSafeSummary: mapStringPtr(data, "investor_safe_summary"),
		EvidenceUploads:     uploads,
		EvidenceCaption:     mapStringPtr(data, "evidence_caption"),
		EvidenceVisibility:  visibility,
	}); err != nil {
		return handleActionError(err)
	}

	support.SuccessToast("Activity recorded.").Flash(r)
	return teamRedirect(team.Slug, "field-diary")
}
