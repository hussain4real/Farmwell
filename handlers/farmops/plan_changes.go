package farmops

import (
	"go.laravel.com/model"
	"go.laravel.com/web"

	farmopsact "app/actions/farmops"
	"app/enums"
	"app/models"
	"app/support"
)

// ProductionPlanChangeStore serves POST /{current_team}/farms/{farm}/production-cycles/{production_cycle}/plan-changes.
func ProductionPlanChangeStore(r *web.Request) *web.Response {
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

	data, _, err := parseInputMap(r)
	if err != nil {
		return web.Invalid("reason", "Invalid request body.")
	}

	errs := map[string]string{}
	changeType := mapString(data, "change_type")
	if !enums.ProductionPlanChangeType(changeType).Valid() {
		errs["change_type"] = "The selected change type is invalid."
	}
	reason := mapString(data, "reason")
	if reason == "" {
		errs["reason"] = "The reason field is required."
	} else {
		validateLength(errs, "reason", reason, 2000)
	}
	impact := mapString(data, "impact")
	if impact == "" {
		errs["impact"] = "The impact field is required."
	} else {
		validateLength(errs, "impact", impact, 2000)
	}
	validateLength(errs, "investor_safe_summary", mapString(data, "investor_safe_summary"), 2000)

	visibility := mapString(data, "investor_visibility_status")
	if visibility != "" && !enums.InvestorVisibilityStatus(visibility).Valid() {
		errs["investor_visibility_status"] = "The selected visibility status is invalid."
	}

	agreementID, ok := mapInt64Ptr(data, "investor_agreement_id")
	if !ok {
		errs["investor_agreement_id"] = "Invalid investor agreement ID."
	} else if agreementID != nil {
		agr, err := model.Query[models.InvestorAgreement]().
			WhereEq("team_id", team.ID).
			WhereEq("farm_id", farm.ID).
			WhereEq("id", *agreementID).
			First(r)
		if err != nil {
			if isNotFound(err) {
				errs["investor_agreement_id"] = "The selected investor agreement does not belong to this farm."
			} else {
				return web.Fail(err)
			}
		} else if agr.ProductionCycleID != nil && *agr.ProductionCycleID != cycle.ID {
			errs["investor_agreement_id"] = "The selected investor agreement does not cover this cycle."
		}
	}

	if len(errs) > 0 {
		return invalidMap(errs)
	}

	if _, err := farmopsact.RecordProductionPlanChange(r, *team, cycle, *user, farmopsact.RecordProductionPlanChangeInput{
		ChangeType:               changeType,
		Reason:                   reason,
		Impact:                   impact,
		InvestorSafeSummary:      mapStringPtr(data, "investor_safe_summary"),
		InvestorAgreementID:      agreementID,
		InvestorVisibilityStatus: visibility,
		OldValues:                mapObject(data, "old_values"),
		NewValues:                mapObject(data, "new_values"),
	}); err != nil {
		return handleActionError(err)
	}

	support.SuccessToast("Plan change recorded.").Flash(r)
	return teamRedirect(team.Slug, "farms")
}
