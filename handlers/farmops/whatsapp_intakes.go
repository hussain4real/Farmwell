package farmops

import (
	"net/http"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	farmopsact "app/actions/farmops"
	"app/enums"
	"app/support"
)

// WhatsappIntakesIndex serves GET /{current_team}/whatsapp-intakes.
func WhatsappIntakesIndex(r *web.Request) *web.Response {
	user, team, errResp := resolveTeamContext(r)
	if errResp != nil {
		return errResp
	}
	if resp := canViewFarmOps(r, user, team); resp != nil {
		return resp
	}

	props, err := farmopsact.BuildWhatsappIntakePageData(r, *team, *user)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("whatsapp-intakes/Index", props)
}

// WhatsappIntakeStore serves POST /{current_team}/whatsapp-intakes.
func WhatsappIntakeStore(r *web.Request) *web.Response {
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
			FarmID                        string        `json:"farm_id"`
			ProductionUnitID              string        `json:"production_unit_id"`
			ProductionCycleID             string        `json:"production_cycle_id"`
			CommodityID                   string        `json:"commodity_id"`
			SourceMessage                 string        `json:"source_message"`
			SourceSender                  string        `json:"source_sender"`
			SourceDate                    string        `json:"source_date"`
			NormalizedActivityDate        string        `json:"normalized_activity_date"`
			NormalizedActivityType        string        `json:"normalized_activity_type"`
			NormalizedDescription         string        `json:"normalized_description"`
			NormalizedCost                string        `json:"normalized_cost"`
			NormalizedNextActivity        string        `json:"normalized_next_activity"`
			NormalizedInvestorSafeSummary string        `json:"normalized_investor_safe_summary"`
			EvidenceCaption               string        `json:"evidence_caption"`
			Evidence                      []*web.Upload `json:"evidence"`
		}
		if err := r.BindInto(&form); err != nil {
			return web.Invalid("source_message", "Invalid request body.")
		}
		data = map[string]any{
			"farm_id":                          form.FarmID,
			"production_unit_id":               form.ProductionUnitID,
			"production_cycle_id":              form.ProductionCycleID,
			"commodity_id":                     form.CommodityID,
			"source_message":                   form.SourceMessage,
			"source_sender":                    form.SourceSender,
			"source_date":                      form.SourceDate,
			"normalized_activity_date":         form.NormalizedActivityDate,
			"normalized_activity_type":         form.NormalizedActivityType,
			"normalized_description":           form.NormalizedDescription,
			"normalized_cost":                  form.NormalizedCost,
			"normalized_next_activity":         form.NormalizedNextActivity,
			"normalized_investor_safe_summary": form.NormalizedInvestorSafeSummary,
			"evidence_caption":                 form.EvidenceCaption,
		}
		uploads = form.Evidence
	} else {
		var err error
		data, _, err = parseInputMap(r)
		if err != nil {
			return web.Invalid("source_message", "Invalid request body.")
		}
	}

	errs := map[string]string{}
	farmID, ok := mapInt64Ptr(data, "farm_id")
	if !ok {
		errs["farm_id"] = "Invalid farm ID."
	} else if farmID != nil {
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
	} else if unitID != nil {
		var extra [][2]any
		if farmID != nil {
			extra = append(extra, [2]any{"farm_id", *farmID})
		}
		exists, err := recordExistsForTeam(r, "production_units", team.ID, *unitID, extra...)
		if err != nil {
			return web.Fail(err)
		}
		if !exists {
			errs["production_unit_id"] = "The selected production unit is invalid."
		}
	}

	cycleID, ok := mapInt64Ptr(data, "production_cycle_id")
	if !ok {
		errs["production_cycle_id"] = "Invalid production cycle ID."
	} else if cycleID != nil {
		var extra [][2]any
		if farmID != nil {
			extra = append(extra, [2]any{"farm_id", *farmID})
		}
		exists, err := recordExistsForTeam(r, "production_cycles", team.ID, *cycleID, extra...)
		if err != nil {
			return web.Fail(err)
		}
		if !exists {
			errs["production_cycle_id"] = "The selected production cycle is invalid."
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

	sourceMessage := mapString(data, "source_message")
	if sourceMessage == "" {
		errs["source_message"] = "The source message field is required."
	} else {
		validateLength(errs, "source_message", sourceMessage, 8000)
	}
	sourceDate, ok := mapDatePtr(data, "source_date")
	if !ok {
		errs["source_date"] = "Invalid source date."
	}
	normDate, ok := mapDatePtr(data, "normalized_activity_date")
	if !ok {
		errs["normalized_activity_date"] = "Invalid normalized activity date."
	}
	normCost, ok := mapDecimalPtr(data, "normalized_cost")
	if !ok || (normCost != nil && normCost.Sign() < 0) {
		errs["normalized_cost"] = "Normalized cost must be non-negative."
	}
	validateLength(errs, "source_sender", mapString(data, "source_sender"), 255)
	validateLength(errs, "normalized_activity_type", mapString(data, "normalized_activity_type"), 100)
	validateLength(errs, "normalized_description", mapString(data, "normalized_description"), 4000)
	validateLength(errs, "normalized_next_activity", mapString(data, "normalized_next_activity"), 2000)
	validateLength(errs, "normalized_investor_safe_summary", mapString(data, "normalized_investor_safe_summary"), 2000)
	validateLength(errs, "evidence_caption", mapString(data, "evidence_caption"), 255)

	if len(errs) > 0 {
		return invalidMap(errs)
	}

	if _, err := farmopsact.CreateWhatsappIntake(r, *team, *user, farmopsact.CreateWhatsappIntakeInput{
		FarmID:                        farmID,
		ProductionUnitID:              unitID,
		ProductionCycleID:             cycleID,
		CommodityID:                   commodityID,
		SourceMessage:                 sourceMessage,
		SourceSender:                  mapStringPtr(data, "source_sender"),
		SourceDate:                    sourceDate,
		NormalizedActivityDate:        normDate,
		NormalizedActivityType:        mapStringPtr(data, "normalized_activity_type"),
		NormalizedDescription:         mapStringPtr(data, "normalized_description"),
		NormalizedCost:                normCost,
		NormalizedNextActivity:        mapStringPtr(data, "normalized_next_activity"),
		NormalizedInvestorSafeSummary: mapStringPtr(data, "normalized_investor_safe_summary"),
		EvidenceUploads:               uploads,
		EvidenceCaption:               mapStringPtr(data, "evidence_caption"),
	}); err != nil {
		return handleActionError(err)
	}

	support.SuccessToast("WhatsApp intake queued for review.").Flash(r)
	return teamRedirect(team.Slug, "whatsapp-intakes")
}

// WhatsappIntakeConvert serves PATCH /{current_team}/whatsapp-intakes/{whatsapp_intake}/convert.
func WhatsappIntakeConvert(r *web.Request) *web.Response {
	user, team, errResp := resolveTeamContext(r)
	if errResp != nil {
		return errResp
	}
	if resp := canManageFarmOps(r, user, team); resp != nil {
		return resp
	}
	intake, errResp := resolveIntake(r, team.ID, "whatsapp_intake")
	if errResp != nil {
		return errResp
	}
	if intake.ReviewStatus != enums.WhatsappIntakeStatusPending.String() {
		return web.Abort(http.StatusForbidden)
	}

	data, _, err := parseInputMap(r)
	if err != nil {
		return web.Invalid("farm_id", "Invalid request body.")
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
	validateLength(errs, "next_activity", mapString(data, "next_activity"), 2000)
	validateLength(errs, "investor_safe_summary", mapString(data, "investor_safe_summary"), 2000)

	if len(errs) > 0 {
		return invalidMap(errs)
	}

	if _, err := farmopsact.ConvertWhatsappIntake(r, *team, intake, *user, farmopsact.ConvertWhatsappIntakeInput{
		FarmID:              *farmID,
		ProductionUnitID:    unitID,
		ProductionCycleID:   cycleID,
		CommodityID:         commodityID,
		ActivityDate:        *activityDate,
		ActivityType:        activityType,
		Description:         description,
		Cost:                cost,
		NextActivity:        mapStringPtr(data, "next_activity"),
		InvestorSafeSummary: mapStringPtr(data, "investor_safe_summary"),
		Status:              status,
	}); err != nil {
		return handleActionError(err)
	}

	support.SuccessToast("WhatsApp intake converted.").Flash(r)
	return teamRedirect(team.Slug, "whatsapp-intakes")
}

// WhatsappIntakeReject serves PATCH /{current_team}/whatsapp-intakes/{whatsapp_intake}/reject.
func WhatsappIntakeReject(r *web.Request) *web.Response {
	user, team, errResp := resolveTeamContext(r)
	if errResp != nil {
		return errResp
	}
	if resp := canManageFarmOps(r, user, team); resp != nil {
		return resp
	}
	intake, errResp := resolveIntake(r, team.ID, "whatsapp_intake")
	if errResp != nil {
		return errResp
	}
	if intake.ReviewStatus != enums.WhatsappIntakeStatusPending.String() {
		return web.Abort(http.StatusForbidden)
	}

	data, _, err := parseInputMap(r)
	if err != nil {
		return web.Invalid("rejection_reason", "Invalid request body.")
	}

	errs := map[string]string{}
	reason := mapString(data, "rejection_reason")
	if reason == "" {
		errs["rejection_reason"] = "The rejection reason field is required."
	} else {
		validateLength(errs, "rejection_reason", reason, 2000)
	}

	if len(errs) > 0 {
		return invalidMap(errs)
	}

	if _, err := farmopsact.RejectWhatsappIntake(r, *team, intake, *user, reason); err != nil {
		return handleActionError(err)
	}

	support.SuccessToast("WhatsApp intake rejected.").Flash(r)
	return teamRedirect(team.Slug, "whatsapp-intakes")
}
