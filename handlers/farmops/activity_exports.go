package farmops

import (
	"context"
	"net/http"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	farmopsact "app/actions/farmops"
	"app/jobs"
	"app/models"
)

// ActivityExportsIndex serves GET /{current_team}/field-diary/exports.
func ActivityExportsIndex(r *web.Request) *web.Response {
	user, team, errResp := resolveTeamContext(r)
	if errResp != nil {
		return errResp
	}
	if resp := canManageFarmOps(r, user, team); resp != nil {
		return resp
	}

	paginator, err := model.Query[models.ReportArtifact]().
		WhereEq("type", "activity_log").
		WhereEq("team_id", team.ID).
		WhereEq("generated_by_id", user.ID).
		OrderByDesc("id").
		Paginate(r, r.Page(20))
	if err != nil {
		return web.Fail(err)
	}

	exports := paginator.Map(func(a models.ReportArtifact) map[string]any {
		return map[string]any{
			"id":              a.ID,
			"farm_id":         a.FarmID,
			"period_start":    a.PeriodStart.String(),
			"period_end":      a.PeriodEnd.String(),
			"status":          a.Status,
			"failure_message": a.FailureMessage,
		}
	})

	return inertia.Render("field-diary/Exports", inertia.Props{
		"farms": inertia.Defer(func(ctx context.Context) ([]map[string]any, error) {
			farms, err := model.Query[models.Farm]().WhereEq("team_id", team.ID).OrderBy("name").Get(ctx)
			if err != nil {
				return nil, err
			}
			out := make([]map[string]any, 0, len(farms))
			for _, f := range farms {
				out = append(out, map[string]any{"id": f.ID, "name": f.Name})
			}
			return out, nil
		}),
		"commodities": inertia.Defer(func(ctx context.Context) ([]map[string]any, error) {
			items, err := model.Query[models.Commodity]().WhereEq("team_id", team.ID).OrderBy("name").Get(ctx)
			if err != nil {
				return nil, err
			}
			out := make([]map[string]any, 0, len(items))
			for _, c := range items {
				out = append(out, map[string]any{"id": c.ID, "name": c.Name})
			}
			return out, nil
		}),
		"units": inertia.Defer(func(ctx context.Context) ([]map[string]any, error) {
			units, err := model.Query[models.ProductionUnit]().WhereEq("team_id", team.ID).OrderBy("name").Get(ctx)
			if err != nil {
				return nil, err
			}
			out := make([]map[string]any, 0, len(units))
			for _, u := range units {
				out = append(out, map[string]any{"id": u.ID, "farm_id": u.FarmID, "name": u.Name})
			}
			return out, nil
		}),
		"phases": inertia.Defer(func(ctx context.Context) ([]map[string]any, error) {
			phases, err := model.Query[models.FundingPhase]().WhereEq("team_id", team.ID).OrderBy("name").Get(ctx)
			if err != nil {
				return nil, err
			}
			out := make([]map[string]any, 0, len(phases))
			for _, p := range phases {
				out = append(out, map[string]any{"id": p.ID, "farm_id": p.FarmID, "name": p.Name})
			}
			return out, nil
		}),
		"exports": exports,
	})
}

// ActivityExportsStore serves POST /{current_team}/field-diary/exports.
func ActivityExportsStore(r *web.Request) *web.Response {
	user, team, errResp := resolveTeamContext(r)
	if errResp != nil {
		return errResp
	}
	if resp := canManageFarmOps(r, user, team); resp != nil {
		return resp
	}

	data, _, err := parseInputMap(r)
	if err != nil {
		return web.Invalid("farm_id", "Invalid request body.")
	}

	errs := map[string]string{}
	periodStart, ok := mapDatePtr(data, "period_start")
	if !ok || periodStart == nil {
		errs["period_start"] = "The period start date must be formatted as YYYY-MM-DD."
	}
	periodEnd, ok := mapDatePtr(data, "period_end")
	if !ok || periodEnd == nil {
		errs["period_end"] = "The period end date must be formatted as YYYY-MM-DD."
	} else if periodStart != nil && periodEnd.Before(*periodStart) {
		errs["period_end"] = "The period end date must be on or after the period start date."
	}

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

	phaseID, ok := mapInt64Ptr(data, "funding_phase_id")
	if !ok {
		errs["funding_phase_id"] = "Invalid funding phase ID."
	} else if phaseID != nil && farmID != nil {
		exists, err := recordExistsForTeam(r, "funding_phases", team.ID, *phaseID, [2]any{"farm_id", *farmID})
		if err != nil {
			return web.Fail(err)
		}
		if !exists {
			errs["funding_phase_id"] = "The selected funding phase does not belong to this farm."
		}
	}

	activityType := mapStringPtr(data, "activity_type")
	if activityType != nil {
		validateLength(errs, "activity_type", *activityType, 100)
	}

	if len(errs) > 0 {
		return invalidMap(errs)
	}

	currency, err := farmopsact.ResolveTeamCurrency(r, *team)
	if err != nil {
		return web.Fail(err)
	}

	filters := map[string]any{
		"period_start": periodStart.String(),
		"period_end":   periodEnd.String(),
		"farm_id":      *farmID,
		"currency":     currency,
	}
	if unitID != nil {
		filters["production_unit_id"] = *unitID
	}
	if commodityID != nil {
		filters["commodity_id"] = *commodityID
	}
	if phaseID != nil {
		filters["funding_phase_id"] = *phaseID
	}
	if activityType != nil {
		filters["activity_type"] = *activityType
	}

	if _, err := jobs.EnqueueReport(r, jobs.ReportArtifactInput{
		TeamID:        team.ID,
		GeneratedByID: user.ID,
		FarmID:        *farmID,
		Type:          "activity_log",
		PeriodStart:   *periodStart,
		PeriodEnd:     *periodEnd,
		Filters:       filters,
	}); err != nil {
		return web.Fail(err)
	}

	return teamRedirect(team.Slug, "field-diary/exports")
}

// ActivityExportsDownload serves GET /{current_team}/field-diary/exports/{report_artifact}.
func ActivityExportsDownload(r *web.Request) *web.Response {
	user, team, errResp := resolveTeamContext(r)
	if errResp != nil {
		return errResp
	}
	if resp := canManageFarmOps(r, user, team); resp != nil {
		return resp
	}

	artifactID, err := r.PathInt("report_artifact")
	if err != nil || artifactID <= 0 {
		return web.Abort(http.StatusNotFound)
	}

	report, err := model.Query[models.ReportArtifact]().
		WhereEq("id", artifactID).
		WhereEq("type", "activity_log").
		WhereEq("team_id", team.ID).
		WhereEq("generated_by_id", user.ID).
		WhereEq("status", jobs.ReportStatusReady).
		First(r)
	if err != nil {
		if isNotFound(err) {
			return web.Abort(http.StatusNotFound)
		}
		return web.Fail(err)
	}

	docBytes, err := jobs.ReadReportDocument(r, report)
	if err != nil {
		return web.Fail(err)
	}

	return &web.Response{
		Status: http.StatusOK,
		Header: http.Header{
			"Content-Type":           {"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"},
			"Content-Disposition":    {`attachment; filename="activity-log-` + itoa64(report.ID) + `.xlsx"`},
			"Cache-Control":          {"private, no-store"},
			"X-Content-Type-Options": {"nosniff"},
		},
		Body: docBytes,
	}
}
