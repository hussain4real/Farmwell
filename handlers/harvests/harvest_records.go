package harvests

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	harvestact "app/actions/harvests"
	"app/actions/media"
	"app/enums"
	"app/middleware"
	"app/models"
	"app/policies"
	"app/support"
)

// StoreHarvest validates and records a harvest record mirroring HarvestRecordController::store.
func StoreHarvest(r *web.Request) *web.Response {
	user, team, errResp := requireUserAndTeam(r)
	if errResp != nil {
		return errResp
	}
	if err := auth.Authorize(r, policies.ManageHarvests(team)); err != nil {
		return web.Fail(err)
	}

	in, err := readInput(r)
	if err != nil {
		return web.Fail(err)
	}

	var errs validation.Errors
	farmID, ok := in.int64("farm_id")
	if !ok || farmID <= 0 {
		errs.Add("farm_id", "The farm field is required.")
	} else if exists, err := existsInTeam(r, "farms", team.ID, farmID); err != nil {
		return web.Fail(err)
	} else if !exists {
		errs.Add("farm_id", "The selected farm is invalid.")
	}

	unitID, unitOK := in.optInt64("production_unit_id")
	if !unitOK {
		errs.Add("production_unit_id", "The selected production unit is invalid.")
	} else if unitID != nil && farmID > 0 {
		if exists, err := existsInTeamAndFarm(r, "production_units", team.ID, farmID, *unitID); err != nil {
			return web.Fail(err)
		} else if !exists {
			errs.Add("production_unit_id", "The selected production unit is invalid.")
		}
	}

	cycleID, cycleOK := in.optInt64("production_cycle_id")
	if !cycleOK {
		errs.Add("production_cycle_id", "The selected production cycle is invalid.")
	} else if cycleID != nil && farmID > 0 {
		if exists, err := existsInTeamAndFarm(r, "production_cycles", team.ID, farmID, *cycleID); err != nil {
			return web.Fail(err)
		} else if !exists {
			errs.Add("production_cycle_id", "The selected production cycle is invalid.")
		}
	}

	commodityID, ok := in.int64("commodity_id")
	if !ok || commodityID <= 0 {
		errs.Add("commodity_id", "The commodity field is required.")
	} else if exists, err := existsInTeam(r, "commodities", team.ID, commodityID); err != nil {
		return web.Fail(err)
	} else if !exists {
		errs.Add("commodity_id", "The selected commodity is invalid.")
	}

	agreementID, agrOK := in.optInt64("investor_agreement_id")
	if !agrOK {
		errs.Add("investor_agreement_id", "The selected investor agreement is invalid.")
	} else if agreementID != nil && farmID > 0 {
		agr, err := model.Query[models.InvestorAgreement]().WhereEq("team_id", team.ID).WhereEq("farm_id", farmID).WhereEq("id", *agreementID).First(r)
		if err != nil {
			errs.Add("investor_agreement_id", "The selected investor agreement is invalid.")
		} else if agr.ProductionCycleID != nil && (cycleID == nil || *agr.ProductionCycleID != *cycleID) {
			errs.Add("investor_agreement_id", "The investor agreement must belong to the harvest farm and production cycle.")
		}
	}

	harvestedOn, _ := parseDateField(in, "harvested_on", &errs)

	stage := enums.HarvestStage(in.str("stage"))
	if !stage.Valid() {
		errs.Add("stage", "The selected stage is invalid.")
	}

	seq, seqOK := in.int64("sequence_number")
	if !seqOK || seq < 1 || seq > 999 {
		errs.Add("sequence_number", "The sequence number must be between 1 and 999.")
	}

	qtyStr := in.str("quantity")
	var qty numeric.Decimal
	if qtyStr == "" || !decimalAmountPattern.MatchString(qtyStr) {
		errs.Add("quantity", "The quantity must be a positive number with up to 2 decimal places.")
	} else if parsed, pErr := numeric.Parse(qtyStr); pErr != nil || parsed.Sign() <= 0 {
		errs.Add("quantity", "The quantity must be greater than zero.")
	} else {
		qty = parsed
	}

	qtyUnit := in.str("quantity_unit")
	if qtyUnit == "" || len(qtyUnit) > 32 {
		errs.Add("quantity_unit", "The quantity unit field is required (max 32 characters).")
	}

	if qn := in.str("quality_notes"); len(qn) > 4000 {
		errs.Add("quality_notes", "The quality notes must not exceed 4000 characters.")
	}
	if notes := in.str("notes"); len(notes) > 4000 {
		errs.Add("notes", "The notes must not exceed 4000 characters.")
	}
	if capStr := in.str("evidence_caption"); len(capStr) > 255 {
		errs.Add("evidence_caption", "The evidence caption must not exceed 255 characters.")
	}

	var labourMinor int64
	if lc := in.str("labour_cost"); lc != "" {
		if !decimalAmountPattern.MatchString(lc) {
			errs.Add("labour_cost", "The labour cost must be a valid non-negative amount.")
		} else if minor, mErr := support.ToMinorUnit(lc); mErr != nil {
			errs.Add("labour_cost", mErr.Error())
		} else {
			labourMinor = minor
		}
	}

	status := enums.HarvestRecordStatusRecorded
	if in.has("status") {
		status = enums.HarvestRecordStatus(in.str("status"))
		if !status.Valid() {
			errs.Add("status", "The selected status is invalid.")
		}
	}

	visibility := enums.InvestorVisibilityStatusPrivate
	if in.has("investor_visibility_status") {
		visibility = enums.InvestorVisibilityStatus(in.str("investor_visibility_status"))
		if !visibility.Valid() {
			errs.Add("investor_visibility_status", "The selected investor visibility status is invalid.")
		}
	}

	files := in.files["evidence"]
	if err := media.ValidateWebUploads("evidence", files, 5); err != nil {
		if mv, ok := err.(*media.ValidationError); ok {
			errs.Add(mv.Field, mv.Message)
		} else {
			return web.Fail(err)
		}
	}

	if len(errs) > 0 {
		return web.InvalidErrors(errs)
	}

	if _, err := harvestact.RecordHarvest(r, *team, *user, harvestact.RecordHarvestInput{
		FarmID:                   farmID,
		ProductionUnitID:         unitID,
		ProductionCycleID:        cycleID,
		CommodityID:              commodityID,
		InvestorAgreementID:      agreementID,
		HarvestedOn:              harvestedOn,
		Stage:                    stage,
		SequenceNumber:           seq,
		Quantity:                 qty,
		QuantityUnit:             qtyUnit,
		QualityNotes:             in.optStr("quality_notes"),
		LabourCostMinor:          labourMinor,
		Status:                   status,
		InvestorVisibilityStatus: visibility,
		Notes:                    in.optStr("notes"),
		EvidenceUploads:          files,
	}, nil, in.optStr("evidence_caption")); err != nil {
		return handleActionError(err)
	}

	support.SuccessToast("Harvest recorded.").Flash(r)
	return web.Redirect(middleware.TeamPath(team.Slug, "harvests")).WithStatus(http.StatusSeeOther)
}
