package harvests

import (
	"fmt"
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/enums"
	"app/jobs"
	"app/middleware"
	"app/models"
	"app/policies"
)

func exportScopeQuery(teamID, userID int64, reportType string) *model.Builder[models.ReportArtifact] {
	return model.Query[models.ReportArtifact]().
		WhereEq("type", reportType).
		WhereEq("team_id", teamID).
		WhereEq("generated_by_id", userID)
}

func validateBaseExportFilters(r *web.Request, in *parsedInput, teamID int64) (farmID int64, cycleID *int64, startStr, endStr string, startDate, endDate any, errs validation.Errors, err error) {
	pStart, okStart := parseDateField(in, "period_start", &errs)
	pEnd, okEnd := parseDateField(in, "period_end", &errs)
	if okStart && okEnd && pEnd.Before(pStart) {
		errs.Add("period_end", "The period end date must be on or after the period start date.")
	}
	startStr, endStr = pStart.String(), pEnd.String()
	startDate, endDate = pStart, pEnd

	var okFarm bool
	farmID, okFarm = in.int64("farm_id")
	if !okFarm || farmID <= 0 {
		errs.Add("farm_id", "The farm field is required.")
	} else {
		var exists bool
		exists, err = existsInTeam(r, "farms", teamID, farmID)
		if err != nil {
			return
		}
		if !exists {
			errs.Add("farm_id", "The selected farm is invalid.")
		}
	}

	var cycleOK bool
	cycleID, cycleOK = in.optInt64("production_cycle_id")
	if !cycleOK {
		errs.Add("production_cycle_id", "The selected production cycle is invalid.")
	} else if cycleID != nil && farmID > 0 {
		var exists bool
		exists, err = existsInTeamAndFarm(r, "production_cycles", teamID, farmID, *cycleID)
		if err != nil {
			return
		}
		if !exists {
			errs.Add("production_cycle_id", "The selected production cycle is invalid.")
		}
	}

	return
}

// HarvestExportsIndex renders harvest export jobs mirroring HarvestExportController::index.
func HarvestExportsIndex(r *web.Request) *web.Response {
	user, team, errResp := requireUserAndTeam(r)
	if errResp != nil {
		return errResp
	}
	if err := auth.Authorize(r, policies.ManageHarvests(team)); err != nil {
		return web.Fail(err)
	}

	farms, err := optionList(r, "farms", team.ID)
	if err != nil {
		return web.Fail(err)
	}
	commodities, err := optionList(r, "commodities", team.ID)
	if err != nil {
		return web.Fail(err)
	}
	units, err := optionList(r, "production_units", team.ID)
	if err != nil {
		return web.Fail(err)
	}
	cycles, err := optionList(r, "production_cycles", team.ID)
	if err != nil {
		return web.Fail(err)
	}
	exports, err := exportScopeQuery(team.ID, user.ID, "harvest_log").OrderByDesc("id").Paginate(r, r.Page(20))
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("harvests/Exports", inertia.Props{
		"report":      "harvests",
		"farms":       farms,
		"commodities": commodities,
		"units":       units,
		"cycles":      cycles,
		"exports":     reportListProps(exports.WithQueryString()),
	})
}

// HarvestExportsStore enqueues a harvest_log XLSX export job mirroring HarvestExportController::store.
func HarvestExportsStore(r *web.Request) *web.Response {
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
	farmID, cycleID, startStr, endStr, _, _, errs, err := validateBaseExportFilters(r, in, team.ID)
	if err != nil {
		return web.Fail(err)
	}

	commID, commOK := in.optInt64("commodity_id")
	if !commOK {
		errs.Add("commodity_id", "The selected commodity is invalid.")
	} else if commID != nil {
		if exists, qErr := existsInTeam(r, "commodities", team.ID, *commID); qErr != nil {
			return web.Fail(qErr)
		} else if !exists {
			errs.Add("commodity_id", "The selected commodity is invalid.")
		}
	}

	unitID, unitOK := in.optInt64("production_unit_id")
	if !unitOK {
		errs.Add("production_unit_id", "The selected production unit is invalid.")
	} else if unitID != nil && farmID > 0 {
		if exists, qErr := existsInTeamAndFarm(r, "production_units", team.ID, farmID, *unitID); qErr != nil {
			return web.Fail(qErr)
		} else if !exists {
			errs.Add("production_unit_id", "The selected production unit is invalid.")
		}
	}

	if len(errs) > 0 {
		return web.InvalidErrors(errs)
	}

	pStart, _ := parseDateField(in, "period_start", &validation.Errors{})
	pEnd, _ := parseDateField(in, "period_end", &validation.Errors{})
	filters := map[string]any{
		"period_start": startStr,
		"period_end":   endStr,
		"farm_id":      farmID,
	}
	if commID != nil {
		filters["commodity_id"] = *commID
	}
	if cycleID != nil {
		filters["production_cycle_id"] = *cycleID
	}
	if unitID != nil {
		filters["production_unit_id"] = *unitID
	}

	if _, err := jobs.EnqueueReport(r, jobs.ReportArtifactInput{
		TeamID:            team.ID,
		GeneratedByID:     user.ID,
		FarmID:            farmID,
		ProductionCycleID: cycleID,
		Type:              "harvest_log",
		PeriodStart:       pStart,
		PeriodEnd:         pEnd,
		Filters:           filters,
	}); err != nil {
		return web.Fail(err)
	}

	return web.Redirect(middleware.TeamPath(team.Slug, "harvests/exports")).WithStatus(http.StatusSeeOther)
}

// HarvestExportsDownload streams a completed harvest_log XLSX report mirroring HarvestExportController::download.
func HarvestExportsDownload(r *web.Request) *web.Response {
	user, team, errResp := requireUserAndTeam(r)
	if errResp != nil {
		return errResp
	}
	if err := auth.Authorize(r, policies.ManageHarvests(team)); err != nil {
		return web.Fail(err)
	}
	return downloadExport(r, team.ID, user.ID, "harvest_log", "harvest-log")
}

// SalesExportsIndex renders sales export jobs mirroring SalesExportController::index.
func SalesExportsIndex(r *web.Request) *web.Response {
	user, team, errResp := requireUserAndTeam(r)
	if errResp != nil {
		return errResp
	}
	if err := auth.Authorize(r, policies.ManageFinance(team)); err != nil {
		return web.Fail(err)
	}

	farms, err := optionList(r, "farms", team.ID)
	if err != nil {
		return web.Fail(err)
	}
	commodities, err := optionList(r, "commodities", team.ID)
	if err != nil {
		return web.Fail(err)
	}
	cycles, err := optionList(r, "production_cycles", team.ID)
	if err != nil {
		return web.Fail(err)
	}
	exports, err := exportScopeQuery(team.ID, user.ID, "sales_log").OrderByDesc("id").Paginate(r, r.Page(20))
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("harvests/Exports", inertia.Props{
		"report":          "sales",
		"farms":           farms,
		"commodities":     commodities,
		"paymentStatuses": enums.SalePaymentStatusOptions(),
		"cycles":          cycles,
		"exports":         reportListProps(exports.WithQueryString()),
	})
}

// SalesExportsStore enqueues a sales_log XLSX export job mirroring SalesExportController::store.
func SalesExportsStore(r *web.Request) *web.Response {
	user, team, errResp := requireUserAndTeam(r)
	if errResp != nil {
		return errResp
	}
	if err := auth.Authorize(r, policies.ManageFinance(team)); err != nil {
		return web.Fail(err)
	}

	in, err := readInput(r)
	if err != nil {
		return web.Fail(err)
	}
	farmID, cycleID, startStr, endStr, _, _, errs, err := validateBaseExportFilters(r, in, team.ID)
	if err != nil {
		return web.Fail(err)
	}

	commID, commOK := in.optInt64("commodity_id")
	if !commOK {
		errs.Add("commodity_id", "The selected commodity is invalid.")
	} else if commID != nil {
		if exists, qErr := existsInTeam(r, "commodities", team.ID, *commID); qErr != nil {
			return web.Fail(qErr)
		} else if !exists {
			errs.Add("commodity_id", "The selected commodity is invalid.")
		}
	}

	paymentStatus := in.str("payment_status")
	if paymentStatus != "" && !enums.SalePaymentStatus(paymentStatus).Valid() {
		errs.Add("payment_status", "The selected payment status is invalid.")
	}

	if len(errs) > 0 {
		return web.InvalidErrors(errs)
	}

	pStart, _ := parseDateField(in, "period_start", &validation.Errors{})
	pEnd, _ := parseDateField(in, "period_end", &validation.Errors{})
	filters := map[string]any{
		"period_start": startStr,
		"period_end":   endStr,
		"farm_id":      farmID,
	}
	if commID != nil {
		filters["commodity_id"] = *commID
	}
	if cycleID != nil {
		filters["production_cycle_id"] = *cycleID
	}
	if paymentStatus != "" {
		filters["payment_status"] = paymentStatus
	}

	if _, err := jobs.EnqueueReport(r, jobs.ReportArtifactInput{
		TeamID:            team.ID,
		GeneratedByID:     user.ID,
		FarmID:            farmID,
		ProductionCycleID: cycleID,
		Type:              "sales_log",
		PeriodStart:       pStart,
		PeriodEnd:         pEnd,
		Filters:           filters,
	}); err != nil {
		return web.Fail(err)
	}

	return web.Redirect(middleware.TeamPath(team.Slug, "harvests/sales/exports")).WithStatus(http.StatusSeeOther)
}

// SalesExportsDownload streams a completed sales_log XLSX report mirroring SalesExportController::download.
func SalesExportsDownload(r *web.Request) *web.Response {
	user, team, errResp := requireUserAndTeam(r)
	if errResp != nil {
		return errResp
	}
	if err := auth.Authorize(r, policies.ManageFinance(team)); err != nil {
		return web.Fail(err)
	}
	return downloadExport(r, team.ID, user.ID, "sales_log", "sales-log")
}

// DistributionExportsIndex renders distribution export jobs mirroring DistributionExportController::index.
func DistributionExportsIndex(r *web.Request) *web.Response {
	user, team, errResp := requireUserAndTeam(r)
	if errResp != nil {
		return errResp
	}
	if err := auth.Authorize(r, policies.ManageFinance(team)); err != nil {
		return web.Fail(err)
	}

	farms, err := optionList(r, "farms", team.ID)
	if err != nil {
		return web.Fail(err)
	}
	agreements, err := optionList(r, "investor_agreements", team.ID)
	if err != nil {
		return web.Fail(err)
	}
	cycles, err := optionList(r, "production_cycles", team.ID)
	if err != nil {
		return web.Fail(err)
	}
	exports, err := exportScopeQuery(team.ID, user.ID, "distribution_log").OrderByDesc("id").Paginate(r, r.Page(20))
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("harvests/Exports", inertia.Props{
		"report":               "distributions",
		"farms":                farms,
		"agreements":           agreements,
		"distributionStatuses": enums.DistributionStatusOptions(),
		"cycles":               cycles,
		"exports":              reportListProps(exports.WithQueryString()),
	})
}

// DistributionExportsStore enqueues a distribution_log XLSX export job mirroring DistributionExportController::store.
func DistributionExportsStore(r *web.Request) *web.Response {
	user, team, errResp := requireUserAndTeam(r)
	if errResp != nil {
		return errResp
	}
	if err := auth.Authorize(r, policies.ManageFinance(team)); err != nil {
		return web.Fail(err)
	}

	in, err := readInput(r)
	if err != nil {
		return web.Fail(err)
	}
	farmID, cycleID, startStr, endStr, _, _, errs, err := validateBaseExportFilters(r, in, team.ID)
	if err != nil {
		return web.Fail(err)
	}

	agrID, agrOK := in.optInt64("investor_agreement_id")
	if !agrOK {
		errs.Add("investor_agreement_id", "The selected investor agreement is invalid.")
	} else if agrID != nil && farmID > 0 {
		if exists, qErr := existsInTeamAndFarm(r, "investor_agreements", team.ID, farmID, *agrID); qErr != nil {
			return web.Fail(qErr)
		} else if !exists {
			errs.Add("investor_agreement_id", "The selected investor agreement is invalid.")
		}
	}

	status := in.str("status")
	if status != "" && !enums.DistributionStatus(status).Valid() {
		errs.Add("status", "The selected status is invalid.")
	}

	if len(errs) > 0 {
		return web.InvalidErrors(errs)
	}

	pStart, _ := parseDateField(in, "period_start", &validation.Errors{})
	pEnd, _ := parseDateField(in, "period_end", &validation.Errors{})
	filters := map[string]any{
		"period_start": startStr,
		"period_end":   endStr,
		"farm_id":      farmID,
	}
	if agrID != nil {
		filters["investor_agreement_id"] = *agrID
	}
	if cycleID != nil {
		filters["production_cycle_id"] = *cycleID
	}
	if status != "" {
		filters["status"] = status
	}

	if _, err := jobs.EnqueueReport(r, jobs.ReportArtifactInput{
		TeamID:            team.ID,
		GeneratedByID:     user.ID,
		FarmID:            farmID,
		ProductionCycleID: cycleID,
		Type:              "distribution_log",
		PeriodStart:       pStart,
		PeriodEnd:         pEnd,
		Filters:           filters,
	}); err != nil {
		return web.Fail(err)
	}

	return web.Redirect(middleware.TeamPath(team.Slug, "harvests/distributions/exports")).WithStatus(http.StatusSeeOther)
}

// DistributionExportsDownload streams a completed distribution_log XLSX report mirroring DistributionExportController::download.
func DistributionExportsDownload(r *web.Request) *web.Response {
	user, team, errResp := requireUserAndTeam(r)
	if errResp != nil {
		return errResp
	}
	if err := auth.Authorize(r, policies.ManageFinance(team)); err != nil {
		return web.Fail(err)
	}
	return downloadExport(r, team.ID, user.ID, "distribution_log", "distribution-log")
}

func downloadExport(r *web.Request, teamID, userID int64, reportType, filenamePrefix string) *web.Response {
	id, err := r.PathInt("report_artifact")
	if err != nil || id <= 0 {
		return web.Abort(http.StatusNotFound)
	}

	report, err := exportScopeQuery(teamID, userID, reportType).
		WhereEq("status", jobs.ReportStatusReady).
		WhereEq("id", id).
		First(r)
	if err != nil {
		return handleActionError(err)
	}

	data, err := jobs.ReadReportDocument(r, report)
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	return streamXLSX(data, fmt.Sprintf("%s-%d.xlsx", filenamePrefix, report.ID))
}
