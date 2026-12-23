package farmops

import (
	"context"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"app/actions/audit"
	"app/enums"
	"app/models"
)

// CycleCommodityInput represents a commodity assignment row on a production cycle.
type CycleCommodityInput struct {
	ID                     int64
	Role                   string
	ExpectedOutputQuantity *numeric.Decimal
	ExpectedOutputUnit     *string
	Notes                  *string
}

// CreateProductionCycleInput holds validated attributes for creating a production cycle.
type CreateProductionCycleInput struct {
	Name                   string
	Season                 *string
	FarmType               string
	EnterpriseSubtype      *string
	BreedOrVariety         *string
	ProductionMethod       *string
	PlannedStartOn         date.Date
	PlannedEndOn           *date.Date
	ExpectedOutputQuantity *numeric.Decimal
	ExpectedOutputUnit     *string
	InitialStockCount      *int64
	CurrentStockCount      *int64
	InitialAverageWeightG  *numeric.Decimal
	TargetWeightG          *numeric.Decimal
	CurrentGrowthStage     *string
	Status                 string
	PlanSummary            *string
	ProductionUnitIDs      []int64
	Commodities            []CycleCommodityInput
}

// UpdateProductionCycleInput holds optional validated fields for updating a production cycle.
type UpdateProductionCycleInput struct {
	Name                   *string
	HasSeason              bool
	Season                 *string
	HasEnterpriseSubtype   bool
	EnterpriseSubtype      *string
	HasBreedOrVariety      bool
	BreedOrVariety         *string
	HasProductionMethod    bool
	ProductionMethod       *string
	PlannedStartOn         *date.Date
	HasPlannedEndOn        bool
	PlannedEndOn           *date.Date
	HasActualStartOn       bool
	ActualStartOn          *date.Date
	HasActualEndOn         bool
	ActualEndOn            *date.Date
	HasExpectedOutputQty   bool
	ExpectedOutputQuantity *numeric.Decimal
	HasExpectedOutputUnit  bool
	ExpectedOutputUnit     *string
	HasInitialStockCount   bool
	InitialStockCount      *int64
	HasInitialAvgWeightG   bool
	InitialAverageWeightG  *numeric.Decimal
	HasTargetWeightG       bool
	TargetWeightG          *numeric.Decimal
	HasCurrentGrowthStage  bool
	CurrentGrowthStage     *string
	Status                 *string
	HasPlanSummary         bool
	PlanSummary            *string
	ProductionUnitIDs      []int64
	SyncUnits              bool
}

// CreateProductionCycle creates a production cycle with synced production units and commodities.
func CreateProductionCycle(ctx context.Context, team models.Team, farm models.Farm, actor models.User, input CreateProductionCycleInput) (models.ProductionCycle, error) {
	if farm.TeamID != team.ID {
		return models.ProductionCycle{}, &db.NotFoundError{Table: "farms"}
	}

	status := strings.TrimSpace(input.Status)
	if status == "" {
		status = enums.ProductionCycleStatusPlanned.String()
	}

	currentStock := int64PtrVal(input.CurrentStockCount)
	if input.InitialStockCount != nil && currentStock == nil {
		currentStock = int64PtrVal(input.InitialStockCount)
	}

	var cycle models.ProductionCycle
	err := db.Transaction(ctx, func(txCtx context.Context) error {
		unitIDs, err := requireUnitsInFarm(txCtx, team.ID, farm.ID, input.ProductionUnitIDs, "production_unit_ids")
		if err != nil {
			return err
		}
		if err := requireCommoditiesInTeam(txCtx, team.ID, input.Commodities); err != nil {
			return err
		}

		cycle = models.ProductionCycle{
			TeamID:                 team.ID,
			FarmID:                 farm.ID,
			Name:                   strings.TrimSpace(input.Name),
			Season:                 strPtrOrNil(input.Season),
			FarmType:               input.FarmType,
			EnterpriseSubtype:      strPtrOrNil(input.EnterpriseSubtype),
			BreedOrVariety:         strPtrOrNil(input.BreedOrVariety),
			ProductionMethod:       strPtrOrNil(input.ProductionMethod),
			PlannedStartOn:         input.PlannedStartOn,
			PlannedEndOn:           input.PlannedEndOn,
			ExpectedOutputQuantity: input.ExpectedOutputQuantity,
			ExpectedOutputUnit:     strPtrOrNil(input.ExpectedOutputUnit),
			InitialStockCount:      int64PtrVal(input.InitialStockCount),
			CurrentStockCount:      currentStock,
			InitialAverageWeightG:  input.InitialAverageWeightG,
			TargetWeightG:          input.TargetWeightG,
			CurrentGrowthStage:     strPtrOrNil(input.CurrentGrowthStage),
			Status:                 status,
			PlanVersion:            1,
			PlanSummary:            strPtrOrNil(input.PlanSummary),
		}
		if err := model.Create(txCtx, &cycle); err != nil {
			return err
		}

		if _, err := model.Sync(txCtx, &cycle, "production_units", unitIDs); err != nil {
			return err
		}

		links := make(map[int64]db.Values, len(input.Commodities))
		auditCommodities := make([]map[string]any, 0, len(input.Commodities))
		for _, c := range input.Commodities {
			links[c.ID] = db.Values{
				"role":                     c.Role,
				"expected_output_quantity": c.ExpectedOutputQuantity,
				"expected_output_unit":     strPtrOrNil(c.ExpectedOutputUnit),
				"notes":                    strPtrOrNil(c.Notes),
			}
			auditCommodities = append(auditCommodities, map[string]any{
				"id":                       c.ID,
				"role":                     c.Role,
				"expected_output_quantity": decimalStringPtr(c.ExpectedOutputQuantity),
				"expected_output_unit":     strPtrOrNil(c.ExpectedOutputUnit),
				"notes":                    strPtrOrNil(c.Notes),
			})
		}
		if _, err := model.SyncWith(txCtx, &cycle, "commodities", links); err != nil {
			return err
		}

		subjectType, subjectID := audit.SubjectRef("production_cycle", cycle.ID)
		_, err = audit.Record(txCtx, audit.Input{
			TeamID:      &team.ID,
			ActorID:     &actor.ID,
			Action:      "production_cycle.created",
			SubjectType: subjectType,
			SubjectID:   subjectID,
			NewValues: map[string]any{
				"farm_id":             cycle.FarmID,
				"name":                cycle.Name,
				"season":              cycle.Season,
				"farm_type":           cycle.FarmType,
				"status":              cycle.Status,
				"plan_version":        cycle.PlanVersion,
				"production_unit_ids": unitIDs,
				"commodities":         auditCommodities,
			},
		})
		return err
	})
	if err != nil {
		return models.ProductionCycle{}, err
	}

	return cycle, nil
}

// UpdateProductionCycle updates a production cycle, sets automatic start/end dates on status transitions, and optionally syncs units.
func UpdateProductionCycle(ctx context.Context, team models.Team, cycle models.ProductionCycle, actor models.User, input UpdateProductionCycleInput) (models.ProductionCycle, error) {
	if cycle.TeamID != team.ID {
		return models.ProductionCycle{}, &db.NotFoundError{Table: "production_cycles"}
	}

	var updated models.ProductionCycle
	err := db.Transaction(ctx, func(txCtx context.Context) error {
		locked, err := model.Query[models.ProductionCycle]().
			WhereEq("team_id", team.ID).
			WhereEq("id", cycle.ID).
			LockForUpdate().
			First(txCtx)
		if err != nil {
			return err
		}

		oldValues := map[string]any{
			"name":                 locked.Name,
			"status":               locked.Status,
			"planned_start_on":     locked.PlannedStartOn.String(),
			"planned_end_on":       datePtrString(locked.PlannedEndOn),
			"current_growth_stage": locked.CurrentGrowthStage,
			"initial_stock_count":  locked.InitialStockCount,
			"current_stock_count":  locked.CurrentStockCount,
		}

		updates := db.Values{}
		if input.Name != nil {
			updates["name"] = strings.TrimSpace(*input.Name)
		}
		if input.HasSeason {
			updates["season"] = strPtrOrNil(input.Season)
		}
		if input.HasEnterpriseSubtype {
			updates["enterprise_subtype"] = strPtrOrNil(input.EnterpriseSubtype)
		}
		if input.HasBreedOrVariety {
			updates["breed_or_variety"] = strPtrOrNil(input.BreedOrVariety)
		}
		if input.HasProductionMethod {
			updates["production_method"] = strPtrOrNil(input.ProductionMethod)
		}
		if input.PlannedStartOn != nil {
			updates["planned_start_on"] = *input.PlannedStartOn
		}
		if input.HasPlannedEndOn {
			updates["planned_end_on"] = input.PlannedEndOn
		}
		if input.HasActualStartOn {
			updates["actual_start_on"] = input.ActualStartOn
		}
		if input.HasActualEndOn {
			updates["actual_end_on"] = input.ActualEndOn
		}
		if input.HasExpectedOutputQty {
			updates["expected_output_quantity"] = input.ExpectedOutputQuantity
		}
		if input.HasExpectedOutputUnit {
			updates["expected_output_unit"] = strPtrOrNil(input.ExpectedOutputUnit)
		}
		if input.HasInitialStockCount {
			updates["initial_stock_count"] = input.InitialStockCount
			if input.InitialStockCount != nil && locked.CurrentStockCount == nil {
				updates["current_stock_count"] = *input.InitialStockCount
			}
		}
		if input.HasInitialAvgWeightG {
			updates["initial_average_weight_g"] = input.InitialAverageWeightG
		}
		if input.HasTargetWeightG {
			updates["target_weight_g"] = input.TargetWeightG
		}
		if input.HasCurrentGrowthStage {
			updates["current_growth_stage"] = strPtrOrNil(input.CurrentGrowthStage)
		}
		if input.Status != nil {
			updates["status"] = *input.Status
		}
		if input.HasPlanSummary {
			updates["plan_summary"] = strPtrOrNil(input.PlanSummary)
		}

		nextStatus := enums.ProductionCycleStatus(locked.Status)
		if input.Status != nil {
			nextStatus = enums.ProductionCycleStatus(*input.Status)
		}
		today := date.Today(txCtx)
		if nextStatus == enums.ProductionCycleStatusActive && locked.ActualStartOn == nil && (!input.HasActualStartOn || input.ActualStartOn == nil) {
			updates["actual_start_on"] = today
		}
		if (nextStatus == enums.ProductionCycleStatusCompleted || nextStatus == enums.ProductionCycleStatusClosed) &&
			locked.ActualEndOn == nil && (!input.HasActualEndOn || input.ActualEndOn == nil) {
			updates["actual_end_on"] = today
		}

		var unitIDs []int64
		if input.SyncUnits {
			unitIDs, err = requireUnitsInFarm(txCtx, team.ID, locked.FarmID, input.ProductionUnitIDs, "production_unit_ids")
			if err != nil {
				return err
			}
		}

		if len(updates) > 0 {
			if err := model.Update(txCtx, &locked, updates); err != nil {
				return err
			}
		}

		if input.SyncUnits {
			if _, err := model.Sync(txCtx, &locked, "production_units", unitIDs); err != nil {
				return err
			}
		}

		updated, err = model.Find[models.ProductionCycle](txCtx, locked.ID)
		if err != nil {
			return err
		}

		subjectType, subjectID := audit.SubjectRef("production_cycle", updated.ID)
		_, err = audit.Record(txCtx, audit.Input{
			TeamID:      &team.ID,
			ActorID:     &actor.ID,
			Action:      "production_cycle.updated",
			SubjectType: subjectType,
			SubjectID:   subjectID,
			OldValues:   oldValues,
			NewValues: map[string]any{
				"name":                 updated.Name,
				"status":               updated.Status,
				"planned_start_on":     updated.PlannedStartOn.String(),
				"planned_end_on":       datePtrString(updated.PlannedEndOn),
				"current_growth_stage": updated.CurrentGrowthStage,
				"initial_stock_count":  updated.InitialStockCount,
				"current_stock_count":  updated.CurrentStockCount,
			},
		})
		return err
	})
	if err != nil {
		return models.ProductionCycle{}, err
	}

	return updated, nil
}
