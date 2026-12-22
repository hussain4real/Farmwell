package farmops

import (
	"context"
	"fmt"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"app/actions/audit"
	"app/enums"
	"app/models"
)

// TransferGradedFishInput holds validated parameters for aquaculture fish grading transfers.
type TransferGradedFishInput struct {
	SourceUnitID   *int64
	TargetUnitID   int64
	TargetCycleID  int64
	Count          int64
	TransferDate   date.Date
	AverageWeightG *numeric.Decimal
	Notes          *string
}

// TransferGradedFish moves graded fish from a source cycle to a target cycle/pond on the same farm atomically.
func TransferGradedFish(
	ctx context.Context,
	team models.Team,
	sourceCycle models.ProductionCycle,
	targetUnit models.ProductionUnit,
	targetCycle models.ProductionCycle,
	actor models.User,
	input TransferGradedFishInput,
) (models.ProductionLog, error) {
	if sourceCycle.TeamID != team.ID || targetCycle.TeamID != team.ID || targetUnit.TeamID != team.ID {
		return models.ProductionLog{}, &db.NotFoundError{Table: "production_cycles"}
	}
	if targetCycle.FarmID != sourceCycle.FarmID || targetUnit.FarmID != sourceCycle.FarmID {
		return models.ProductionLog{}, newValidationError("target_cycle_id", "Target cycle and unit must belong to the same farm.")
	}
	if targetCycle.ID == sourceCycle.ID {
		return models.ProductionLog{}, newValidationError("target_cycle_id", "Target cycle must differ from the source cycle.")
	}
	if input.Count < 1 {
		return models.ProductionLog{}, newValidationError("count", "Transfer count must be at least 1.")
	}

	var log models.ProductionLog
	err := db.Transaction(ctx, func(txCtx context.Context) error {
		lockedSource, err := model.Query[models.ProductionCycle]().
			WhereEq("team_id", team.ID).
			WhereEq("id", sourceCycle.ID).
			LockForUpdate().
			First(txCtx)
		if err != nil {
			return err
		}

		lockedTarget, err := model.Query[models.ProductionCycle]().
			WhereEq("team_id", team.ID).
			WhereEq("id", targetCycle.ID).
			LockForUpdate().
			First(txCtx)
		if err != nil {
			return err
		}

		if err := requireOptionalUnitInFarm(txCtx, team.ID, lockedSource.FarmID, int64PtrVal(input.SourceUnitID), "source_unit_id"); err != nil {
			return err
		}

		var available int64
		if lockedSource.CurrentStockCount != nil {
			available = *lockedSource.CurrentStockCount
		} else if lockedSource.InitialStockCount != nil {
			available = *lockedSource.InitialStockCount
		}

		if input.Count > available {
			return newValidationError(
				"count",
				fmt.Sprintf("Transfer count (%d) exceeds current stock (%d).", input.Count, available),
			)
		}

		transferDate := input.TransferDate
		if transferDate.IsZero() {
			transferDate = date.Today(txCtx)
		}

		notes := strPtrOrNil(input.Notes)
		if notes == nil {
			defaultNote := fmt.Sprintf("Graded and transferred %d fish to %s (%s).", input.Count, lockedTarget.Name, targetUnit.Name)
			notes = &defaultNote
		}

		log = models.ProductionLog{
			TeamID:            team.ID,
			FarmID:            lockedSource.FarmID,
			ProductionCycleID: &lockedSource.ID,
			ProductionUnitID:  int64PtrVal(input.SourceUnitID),
			RecordedByID:      &actor.ID,
			LogDate:           transferDate,
			Domain:            enums.ProductionLogDomainAquaculture.String(),
			GradedOutCount:    input.Count,
			AverageWeightG:    input.AverageWeightG,
			Notes:             notes,
		}
		if err := model.Create(txCtx, &log); err != nil {
			return err
		}

		if lockedSource.InitialStockCount != nil {
			if err := recomputeCycleStock(txCtx, &lockedSource); err != nil {
				return err
			}
		}

		existsPivot, err := db.Table("production_cycle_production_unit").
			Where("production_cycle_id", "=", lockedTarget.ID).
			Where("production_unit_id", "=", targetUnit.ID).
			Exists(txCtx)
		if err != nil {
			return err
		}
		if !existsPivot {
			if err := model.AttachTo(txCtx, &lockedTarget, "production_units", targetUnit.ID); err != nil {
				return err
			}
		}

		var nextInitial int64
		if lockedTarget.InitialStockCount != nil {
			nextInitial = *lockedTarget.InitialStockCount
		}
		var nextCurrent int64
		if lockedTarget.CurrentStockCount != nil {
			nextCurrent = *lockedTarget.CurrentStockCount
		}
		if err := model.Update(txCtx, &lockedTarget, db.Values{
			"initial_stock_count": nextInitial + input.Count,
			"current_stock_count": nextCurrent + input.Count,
		}); err != nil {
			return err
		}

		subjectType, subjectID := audit.SubjectRef("production_cycle", lockedSource.ID)
		_, err = audit.Record(txCtx, audit.Input{
			TeamID:      &team.ID,
			ActorID:     &actor.ID,
			Action:      "aquaculture.graded_transfer",
			SubjectType: subjectType,
			SubjectID:   subjectID,
			NewValues: map[string]any{
				"source_cycle_id": lockedSource.ID,
				"target_cycle_id": lockedTarget.ID,
				"target_unit_id":  targetUnit.ID,
				"count":           input.Count,
			},
		})
		return err
	})
	if err != nil {
		return models.ProductionLog{}, err
	}

	return log, nil
}
