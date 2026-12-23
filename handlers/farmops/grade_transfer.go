package farmops

import (
	"go.laravel.com/model"
	"go.laravel.com/web"

	farmopsact "app/actions/farmops"
	"app/models"
	"app/support"
)

// GradeTransferStore serves POST /{current_team}/farms/{farm}/production-cycles/{production_cycle}/grade-transfer.
func GradeTransferStore(r *web.Request) *web.Response {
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
	sourceCycle, errResp := resolveCycle(r, team.ID, farm.ID, "production_cycle")
	if errResp != nil {
		return errResp
	}

	data, _, err := parseInputMap(r)
	if err != nil {
		return web.Invalid("count", "Invalid request body.")
	}

	errs := map[string]string{}
	sourceUnitID, ok := mapInt64Ptr(data, "source_unit_id")
	if !ok {
		errs["source_unit_id"] = "Invalid source unit ID."
	} else if sourceUnitID != nil {
		exists, err := recordExistsForTeam(r, "production_units", team.ID, *sourceUnitID, [2]any{"farm_id", farm.ID})
		if err != nil {
			return web.Fail(err)
		}
		if !exists {
			errs["source_unit_id"] = "The source unit must belong to this farm."
		}
	}

	targetUnitID, ok := mapInt64Ptr(data, "target_unit_id")
	if !ok || targetUnitID == nil || *targetUnitID <= 0 {
		errs["target_unit_id"] = "The target unit field is required."
	}
	targetCycleID, ok := mapInt64Ptr(data, "target_cycle_id")
	if !ok || targetCycleID == nil || *targetCycleID <= 0 {
		errs["target_cycle_id"] = "The target cycle field is required."
	} else if *targetCycleID == sourceCycle.ID {
		errs["target_cycle_id"] = "Target cycle must differ from the source cycle."
	}

	count, ok := mapInt64Ptr(data, "count")
	if !ok || count == nil || *count < 1 {
		errs["count"] = "Transfer count must be at least 1."
	}
	transferDate, ok := mapDatePtr(data, "transfer_date")
	if !ok || transferDate == nil {
		errs["transfer_date"] = "The transfer date field is required."
	}
	avgWeight, ok := mapDecimalPtr(data, "average_weight_g")
	if !ok || (avgWeight != nil && avgWeight.Sign() < 0) {
		errs["average_weight_g"] = "Average weight must be non-negative."
	}
	validateLength(errs, "notes", mapString(data, "notes"), 1000)

	var targetUnit models.ProductionUnit
	var targetCycle models.ProductionCycle
	if len(errs) == 0 {
		targetUnit, err = model.Query[models.ProductionUnit]().
			WhereEq("team_id", team.ID).
			WhereEq("farm_id", farm.ID).
			WhereEq("id", *targetUnitID).
			First(r)
		if err != nil {
			if isNotFound(err) {
				errs["target_unit_id"] = "The target unit must belong to this farm."
			} else {
				return web.Fail(err)
			}
		}
		targetCycle, err = model.Query[models.ProductionCycle]().
			WhereEq("team_id", team.ID).
			WhereEq("farm_id", farm.ID).
			WhereEq("id", *targetCycleID).
			First(r)
		if err != nil {
			if isNotFound(err) {
				errs["target_cycle_id"] = "The target cycle must belong to this farm."
			} else {
				return web.Fail(err)
			}
		}
	}

	if len(errs) > 0 {
		return invalidMap(errs)
	}

	if _, err := farmopsact.TransferGradedFish(r, *team, sourceCycle, targetUnit, targetCycle, *user, farmopsact.TransferGradedFishInput{
		SourceUnitID:   sourceUnitID,
		TargetUnitID:   targetUnit.ID,
		TargetCycleID:  targetCycle.ID,
		Count:          *count,
		TransferDate:   *transferDate,
		AverageWeightG: avgWeight,
		Notes:          mapStringPtr(data, "notes"),
	}); err != nil {
		return handleActionError(err)
	}

	support.SuccessToast("Graded fish transferred.").Flash(r)
	return web.Back()
}
