package farmops

import (
	"context"
	"fmt"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/enums"
	"app/models"
	"app/services"
)

// ActivityLogExportMaxRows matches ActivityLogExport::MAX_ROWS.
const ActivityLogExportMaxRows = 1000

// ActivityExportFilters holds validated filters for exporting field diary activities.
type ActivityExportFilters struct {
	FarmID           int64
	ProductionUnitID *int64
	CommodityID      *int64
	FundingPhaseID   *int64
	ActivityType     *string
	PeriodStart      date.Date
	PeriodEnd        date.Date
	Currency         string
}

// QueryActivityExportRows queries matching farm activities (up to ActivityLogExportMaxRows) for XLSX export.
func QueryActivityExportRows(ctx context.Context, teamID int64, filters ActivityExportFilters) ([]services.ActivityLogExportRow, error) {
	q := model.Query[models.FarmActivity]().
		With("farm", "commodity", "production_unit").
		WhereEq("team_id", teamID).
		WhereEq("farm_id", filters.FarmID).
		WhereDate("activity_date", ">=", filters.PeriodStart.String()).
		WhereDate("activity_date", "<", filters.PeriodEnd.AddDays(1).String()).
		OrderBy("activity_date").
		OrderBy("id")

	if filters.ProductionUnitID != nil {
		q = q.WhereEq("production_unit_id", *filters.ProductionUnitID)
	}
	if filters.CommodityID != nil {
		q = q.WhereEq("commodity_id", *filters.CommodityID)
	}
	if typeStr := strPtrOrNil(filters.ActivityType); typeStr != nil {
		q = q.WhereEq("activity_type", *typeStr)
	}
	if filters.FundingPhaseID != nil {
		activityIDs, err := db.Table("expenses").
			Where("team_id", "=", teamID).
			Where("farm_id", "=", filters.FarmID).
			Where("funding_phase_id", "=", *filters.FundingPhaseID).
			WhereNotNull("farm_activity_id").
			Pluck[int64](ctx, "farm_activity_id")
		if err != nil {
			return nil, err
		}
		if len(activityIDs) == 0 {
			return []services.ActivityLogExportRow{}, nil
		}
		q = q.WhereIn("id", activityIDs)
	}

	activities, err := q.Limit(ActivityLogExportMaxRows + 1).Get(ctx)
	if err != nil {
		return nil, err
	}
	if len(activities) > ActivityLogExportMaxRows {
		return nil, newValidationError("period_end", fmt.Sprintf("More than %d activities match. Shorten the period or narrow the filters.", ActivityLogExportMaxRows))
	}

	evidenceCounts := map[int64]int{}
	if len(activities) > 0 {
		ids := make([]string, len(activities))
		idByStr := make(map[string]int64, len(activities))
		for i, a := range activities {
			s := itoa64(a.ID)
			ids[i] = s
			idByStr[s] = a.ID
		}
		ownerTypes := []string{model.MorphName[models.FarmActivity](), "farm_activity"}
		mediaRows, err := db.Table("media").
			WhereIn("owner_type", ownerTypes).
			WhereIn("owner_id", ids).
			Where("collection_name", "=", models.FarmActivityEvidenceCollection).
			Pluck[string](ctx, "owner_id")
		if err == nil {
			for _, ownerID := range mediaRows {
				if aid, ok := idByStr[ownerID]; ok {
					evidenceCounts[aid]++
				}
			}
		}
	}

	out := make([]services.ActivityLogExportRow, 0, len(activities))
	for _, a := range activities {
		farmName := ""
		if a.Farm != nil {
			farmName = a.Farm.Name
		}
		var unitName *string
		if a.ProductionUnit != nil {
			u := a.ProductionUnit.Name
			unitName = &u
		}
		var commodityName *string
		if a.Commodity != nil {
			c := a.Commodity.Name
			commodityName = &c
		}
		desc := a.Description
		out = append(out, services.ActivityLogExportRow{
			ActivityDate:   a.ActivityDate.String(),
			FarmName:       farmName,
			ProductionUnit: unitName,
			Commodity:      commodityName,
			ActivityType:   a.ActivityType,
			Description:    &desc,
			InputsUsed:     a.InputsUsed,
			LabourUsed:     a.LabourUsed,
			Cost:           floatFromDecimalPtr(a.Cost),
			Remarks:        a.Remarks,
			NextActivity:   a.NextActivity,
			StatusLabel:    enums.FarmActivityStatus(a.Status).Label(),
			EvidenceCount:  evidenceCounts[a.ID],
		})
	}

	return out, nil
}
