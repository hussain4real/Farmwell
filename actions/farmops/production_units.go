package farmops

import (
	"context"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"app/actions/audit"
	"app/models"
)

// ProductionUnitInput holds validated attributes for creating or updating a production unit.
type ProductionUnitInput struct {
	Name             string
	UnitType         string
	Size             *numeric.Decimal
	SizeUnit         *string
	Capacity         *string
	Status           string
	GPSCoordinates   *string
	WaterSource      *string
	HousingSystem    *string
	SuitabilityNotes *string
	HistoryNotes     *string
}

// CreateProductionUnit creates a farm production unit and records an audit event.
func CreateProductionUnit(ctx context.Context, team models.Team, farm models.Farm, actor models.User, input ProductionUnitInput) (models.ProductionUnit, error) {
	if farm.TeamID != team.ID {
		return models.ProductionUnit{}, &db.NotFoundError{Table: "farms"}
	}

	status := strings.TrimSpace(input.Status)
	if status == "" {
		status = "available"
	}

	var unit models.ProductionUnit
	err := db.Transaction(ctx, func(txCtx context.Context) error {
		unit = models.ProductionUnit{
			TeamID:           team.ID,
			FarmID:           farm.ID,
			Name:             strings.TrimSpace(input.Name),
			UnitType:         input.UnitType,
			Size:             input.Size,
			SizeUnit:         strPtrOrNil(input.SizeUnit),
			Capacity:         strPtrOrNil(input.Capacity),
			Status:           status,
			GPSCoordinates:   strPtrOrNil(input.GPSCoordinates),
			WaterSource:      strPtrOrNil(input.WaterSource),
			HousingSystem:    strPtrOrNil(input.HousingSystem),
			SuitabilityNotes: strPtrOrNil(input.SuitabilityNotes),
			HistoryNotes:     strPtrOrNil(input.HistoryNotes),
		}
		if err := model.Create(txCtx, &unit); err != nil {
			return err
		}

		subjectType, subjectID := audit.SubjectRef("production_unit", unit.ID)
		_, err := audit.Record(txCtx, audit.Input{
			TeamID:      &team.ID,
			ActorID:     &actor.ID,
			Action:      "production_unit.created",
			SubjectType: subjectType,
			SubjectID:   subjectID,
			NewValues: map[string]any{
				"farm_id":   unit.FarmID,
				"name":      unit.Name,
				"unit_type": unit.UnitType,
				"size":      decimalStringPtr(unit.Size),
				"size_unit": unit.SizeUnit,
				"status":    unit.Status,
			},
		})
		return err
	})
	if err != nil {
		return models.ProductionUnit{}, err
	}

	return unit, nil
}

// UpdateProductionUnit updates a production unit and records before/after audit values.
func UpdateProductionUnit(ctx context.Context, team models.Team, unit models.ProductionUnit, actor models.User, input ProductionUnitInput) (models.ProductionUnit, error) {
	if unit.TeamID != team.ID {
		return models.ProductionUnit{}, &db.NotFoundError{Table: "production_units"}
	}

	var updated models.ProductionUnit
	err := db.Transaction(ctx, func(txCtx context.Context) error {
		locked, err := model.Query[models.ProductionUnit]().
			WhereEq("team_id", team.ID).
			WhereEq("id", unit.ID).
			LockForUpdate().
			First(txCtx)
		if err != nil {
			return err
		}

		oldValues := map[string]any{
			"name":           locked.Name,
			"unit_type":      locked.UnitType,
			"size":           decimalStringPtr(locked.Size),
			"size_unit":      locked.SizeUnit,
			"capacity":       locked.Capacity,
			"status":         locked.Status,
			"water_source":   locked.WaterSource,
			"housing_system": locked.HousingSystem,
		}

		updates := db.Values{
			"name":              strings.TrimSpace(input.Name),
			"unit_type":         input.UnitType,
			"size":              input.Size,
			"size_unit":         strPtrOrNil(input.SizeUnit),
			"capacity":          strPtrOrNil(input.Capacity),
			"status":            strings.TrimSpace(input.Status),
			"gps_coordinates":   strPtrOrNil(input.GPSCoordinates),
			"water_source":      strPtrOrNil(input.WaterSource),
			"housing_system":    strPtrOrNil(input.HousingSystem),
			"suitability_notes": strPtrOrNil(input.SuitabilityNotes),
			"history_notes":     strPtrOrNil(input.HistoryNotes),
		}
		if err := model.Update(txCtx, &locked, updates); err != nil {
			return err
		}

		updated, err = model.Find[models.ProductionUnit](txCtx, locked.ID)
		if err != nil {
			return err
		}

		subjectType, subjectID := audit.SubjectRef("production_unit", updated.ID)
		_, err = audit.Record(txCtx, audit.Input{
			TeamID:      &team.ID,
			ActorID:     &actor.ID,
			Action:      "production_unit.updated",
			SubjectType: subjectType,
			SubjectID:   subjectID,
			OldValues:   oldValues,
			NewValues: map[string]any{
				"name":           updated.Name,
				"unit_type":      updated.UnitType,
				"size":           decimalStringPtr(updated.Size),
				"size_unit":      updated.SizeUnit,
				"capacity":       updated.Capacity,
				"status":         updated.Status,
				"water_source":   updated.WaterSource,
				"housing_system": updated.HousingSystem,
			},
		})
		return err
	})
	if err != nil {
		return models.ProductionUnit{}, err
	}

	return updated, nil
}
