package farmops

import (
	"context"
	"fmt"
	"math"
	"mime/multipart"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
	"go.laravel.com/web"

	"app/actions/audit"
	"app/enums"
	"app/models"
)

// RecordProductionLogInput holds validated attributes for a daily production log entry.
type RecordProductionLogInput struct {
	ProductionUnitID     *int64
	InventoryItemID      *int64
	LogDate              date.Date
	Domain               string
	MortalityCount       int64
	CullCount            int64
	FeedUsedKg           *numeric.Decimal
	FeedType             *string
	FeedPelletSizeMm     *string
	WaterUsedLiters      *numeric.Decimal
	AverageWeightG       *numeric.Decimal
	SampleSize           *int64
	EggsCollected        *int64
	EggsDamaged          *int64
	WaterPH              *numeric.Decimal
	WaterTempC           *numeric.Decimal
	DissolvedOxygenMgL   *numeric.Decimal
	AmmoniaMgL           *numeric.Decimal
	WaterExchanged       bool
	GrowthStage          *string
	RainfallMm           *numeric.Decimal
	IrrigationApplied    bool
	PestPressure         *string
	DiseaseObserved      *string
	InputAppliedName     *string
	InputAppliedQuantity *numeric.Decimal
	InputAppliedUnit     *string
	WeatherNotes         *string
	Notes                *string
	Evidence             []*multipart.FileHeader
	EvidenceUploads      []*web.Upload
	EvidenceCaption      *string
}

// RecordProductionLog creates a daily production log, attaches evidence, synchronizes cycle stock/growth stage,
// deducts linked inventory usage, and records an audit event.
func RecordProductionLog(
	ctx context.Context,
	team models.Team,
	farm models.Farm,
	cycle *models.ProductionCycle,
	actor models.User,
	input RecordProductionLogInput,
) (models.ProductionLog, error) {
	if farm.TeamID != team.ID {
		return models.ProductionLog{}, &db.NotFoundError{Table: "farms"}
	}
	if cycle != nil && (cycle.TeamID != team.ID || cycle.FarmID != farm.ID) {
		return models.ProductionLog{}, &db.NotFoundError{Table: "production_cycles"}
	}
	if err := ValidateEvidenceFiles(input.Evidence, ProductionLogEvidenceExtensions); err != nil {
		return models.ProductionLog{}, err
	}
	if err := ValidateWebUploads(input.EvidenceUploads, ProductionLogEvidenceExtensions); err != nil {
		return models.ProductionLog{}, err
	}

	var log models.ProductionLog
	err := db.Transaction(ctx, func(txCtx context.Context) error {
		var cycleID *int64
		if cycle != nil {
			cycleID = &cycle.ID
		}
		if err := requireOptionalUnitInFarm(txCtx, team.ID, farm.ID, int64PtrVal(input.ProductionUnitID), "production_unit_id"); err != nil {
			return err
		}
		if err := requireOptionalInventoryItemInTeam(txCtx, team.ID, int64PtrVal(input.InventoryItemID), "inventory_item_id"); err != nil {
			return err
		}

		log = models.ProductionLog{
			TeamID:               team.ID,
			FarmID:               farm.ID,
			ProductionCycleID:    cycleID,
			ProductionUnitID:     int64PtrVal(input.ProductionUnitID),
			RecordedByID:         &actor.ID,
			InventoryItemID:      int64PtrVal(input.InventoryItemID),
			LogDate:              input.LogDate,
			Domain:               input.Domain,
			MortalityCount:       input.MortalityCount,
			CullCount:            input.CullCount,
			GradedOutCount:       0,
			FeedUsedKg:           input.FeedUsedKg,
			FeedType:             strPtrOrNil(input.FeedType),
			FeedPelletSizeMm:     strPtrOrNil(input.FeedPelletSizeMm),
			WaterUsedLiters:      input.WaterUsedLiters,
			AverageWeightG:       input.AverageWeightG,
			SampleSize:           int64PtrVal(input.SampleSize),
			EggsCollected:        int64PtrVal(input.EggsCollected),
			EggsDamaged:          int64PtrVal(input.EggsDamaged),
			WaterPH:              input.WaterPH,
			WaterTempC:           input.WaterTempC,
			DissolvedOxygenMgL:   input.DissolvedOxygenMgL,
			AmmoniaMgL:           input.AmmoniaMgL,
			WaterExchanged:       input.WaterExchanged,
			GrowthStage:          strPtrOrNil(input.GrowthStage),
			RainfallMm:           input.RainfallMm,
			IrrigationApplied:    input.IrrigationApplied,
			PestPressure:         strPtrOrNil(input.PestPressure),
			DiseaseObserved:      strPtrOrNil(input.DiseaseObserved),
			InputAppliedName:     strPtrOrNil(input.InputAppliedName),
			InputAppliedQuantity: input.InputAppliedQuantity,
			InputAppliedUnit:     strPtrOrNil(input.InputAppliedUnit),
			WeatherNotes:         strPtrOrNil(input.WeatherNotes),
			Notes:                strPtrOrNil(input.Notes),
		}
		if err := model.Create(txCtx, &log); err != nil {
			return err
		}

		if len(input.Evidence) > 0 {
			if _, err := AttachEvidence(
				txCtx,
				&log,
				models.ProductionLogEvidenceCollection,
				input.Evidence,
				&actor,
				input.EvidenceCaption,
				"private",
				&log.LogDate,
			); err != nil {
				return err
			}
		}
		if len(input.EvidenceUploads) > 0 {
			if _, err := AttachWebUploads(
				txCtx,
				&log,
				models.ProductionLogEvidenceCollection,
				input.EvidenceUploads,
				&actor,
				input.EvidenceCaption,
				"private",
				&log.LogDate,
			); err != nil {
				return err
			}
		}

		if cycle != nil {
			if err := syncCycleStateAfterLog(txCtx, cycle, log); err != nil {
				return err
			}
		}

		if log.InventoryItemID != nil {
			item, err := model.Query[models.InventoryItem]().
				WhereEq("team_id", team.ID).
				WhereEq("id", *log.InventoryItemID).
				LockForUpdate().
				First(txCtx)
			if err != nil && !isNotFound(err) {
				return err
			}
			if err == nil {
				deductQty := resolveInventoryDeductionQuantity(item, log)
				if deductQty.Sign() > 0 {
					notes := fmt.Sprintf("Daily production log #%d", log.ID)
					if RecordInventoryUsageHook != nil {
						if err := RecordInventoryUsageHook(txCtx, team, item, actor, farm.ID, cycleID, log.ID, deductQty, log.LogDate, notes); err != nil {
							return err
						}
					} else {
						if err := deductInventoryFallback(txCtx, team, &item, actor, farm.ID, cycleID, log.ID, deductQty, log.LogDate, notes); err != nil {
							return err
						}
					}
				}
			}
		}

		subjectType, subjectID := audit.SubjectRef("production_log", log.ID)
		_, err := audit.Record(txCtx, audit.Input{
			TeamID:      &team.ID,
			ActorID:     &actor.ID,
			Action:      "production_log.recorded",
			SubjectType: subjectType,
			SubjectID:   subjectID,
			NewValues: map[string]any{
				"farm_id":             log.FarmID,
				"production_cycle_id": log.ProductionCycleID,
				"domain":              log.Domain,
				"log_date":            log.LogDate.String(),
				"mortality_count":     log.MortalityCount,
				"feed_used_kg":        decimalStringPtr(log.FeedUsedKg),
			},
		})
		return err
	})
	if err != nil {
		return models.ProductionLog{}, err
	}

	return log, nil
}

// DeleteProductionLog deletes a production log, recalculates parent cycle stock, and audits deletion.
func DeleteProductionLog(ctx context.Context, team models.Team, log models.ProductionLog, actor models.User) error {
	if log.TeamID != team.ID {
		return &db.NotFoundError{Table: "production_logs"}
	}

	return db.Transaction(ctx, func(txCtx context.Context) error {
		locked, err := model.Query[models.ProductionLog]().
			WhereEq("team_id", team.ID).
			WhereEq("id", log.ID).
			LockForUpdate().
			First(txCtx)
		if err != nil {
			return err
		}

		snapshot := map[string]any{
			"log_date":        locked.LogDate.String(),
			"domain":          locked.Domain,
			"mortality_count": locked.MortalityCount,
		}

		cycleID := locked.ProductionCycleID
		if err := model.Delete(txCtx, &locked); err != nil {
			return err
		}

		if cycleID != nil {
			cycle, err := model.Query[models.ProductionCycle]().
				WhereEq("team_id", team.ID).
				WhereEq("id", *cycleID).
				LockForUpdate().
				First(txCtx)
			if err != nil && !isNotFound(err) {
				return err
			}
			if err == nil && cycle.InitialStockCount != nil {
				if err := recomputeCycleStock(txCtx, &cycle); err != nil {
					return err
				}
			}
		}

		subjectType, subjectID := audit.SubjectRef("production_log", locked.ID)
		_, err = audit.Record(txCtx, audit.Input{
			TeamID:      &team.ID,
			ActorID:     &actor.ID,
			Action:      "production_log.deleted",
			SubjectType: subjectType,
			SubjectID:   subjectID,
			OldValues:   snapshot,
		})
		return err
	})
}

func syncCycleStateAfterLog(ctx context.Context, cycle *models.ProductionCycle, log models.ProductionLog) error {
	locked, err := model.Query[models.ProductionCycle]().
		WhereEq("id", cycle.ID).
		LockForUpdate().
		First(ctx)
	if err != nil {
		return err
	}

	updates := db.Values{}
	if locked.InitialStockCount != nil {
		losses, err := sumCycleStockLosses(ctx, locked.ID)
		if err != nil {
			return err
		}
		nextStock := max(int64(0), *locked.InitialStockCount-losses)
		updates["current_stock_count"] = nextStock
	}
	if log.GrowthStage != nil && *log.GrowthStage != "" {
		updates["current_growth_stage"] = *log.GrowthStage
	}
	if len(updates) > 0 {
		return model.Update(ctx, &locked, updates)
	}
	return nil
}

func recomputeCycleStock(ctx context.Context, cycle *models.ProductionCycle) error {
	if cycle.InitialStockCount == nil {
		return nil
	}
	losses, err := sumCycleStockLosses(ctx, cycle.ID)
	if err != nil {
		return err
	}
	nextStock := max(int64(0), *cycle.InitialStockCount-losses)
	return model.Update(ctx, cycle, db.Values{"current_stock_count": nextStock})
}

func sumCycleStockLosses(ctx context.Context, cycleID int64) (int64, error) {
	rows, err := model.Query[models.ProductionLog]().
		WhereEq("production_cycle_id", cycleID).
		Get(ctx)
	if err != nil {
		return 0, err
	}

	var total int64
	for _, r := range rows {
		total += r.MortalityCount + r.CullCount + r.GradedOutCount
	}
	return total, nil
}

func resolveInventoryDeductionQuantity(item models.InventoryItem, log models.ProductionLog) numeric.Decimal {
	if log.FeedUsedKg != nil && log.FeedUsedKg.Sign() > 0 {
		kg := log.FeedUsedKg.Float64()
		if item.UnitWeightKg != nil && item.UnitWeightKg.Sign() > 0 && strings.Contains(strings.ToLower(item.Unit), "bag") {
			return decimalFromFloat(kg/item.UnitWeightKg.Float64(), 2)
		}
		return decimalFromFloat(kg, 2)
	}
	if log.InputAppliedQuantity != nil && log.InputAppliedQuantity.Sign() > 0 {
		return decimalFromFloat(log.InputAppliedQuantity.Float64(), 2)
	}
	return numeric.FromInt(0)
}

func deductInventoryFallback(
	ctx context.Context,
	team models.Team,
	item *models.InventoryItem,
	actor models.User,
	farmID int64,
	cycleID *int64,
	logID int64,
	qty numeric.Decimal,
	movementDate date.Date,
	notes string,
) error {
	quantity := qty.Round(2)
	if quantity.Cmp(item.CurrentQuantity) > 0 {
		return newValidationError(
			"quantity",
			fmt.Sprintf("Insufficient stock for %s (available: %.2f %s).", item.Name, item.CurrentQuantity.Float64(), item.Unit),
		)
	}

	nextQty := item.CurrentQuantity.Sub(quantity).Round(2)
	unitCostMinor := item.UnitCostMinor
	totalCostMinor := int64(math.Round(quantity.Float64() * float64(unitCostMinor)))

	if err := model.Update(ctx, item, db.Values{"current_quantity": nextQty}); err != nil {
		return err
	}

	movement := models.InventoryMovement{
		TeamID:            team.ID,
		InventoryItemID:   item.ID,
		FarmID:            &farmID,
		ProductionCycleID: int64PtrVal(cycleID),
		ProductionLogID:   &logID,
		RecordedByID:      &actor.ID,
		MovementType:      enums.InventoryMovementTypeUsage.String(),
		Quantity:          quantity,
		UnitCostMinor:     &unitCostMinor,
		TotalCostMinor:    totalCostMinor,
		Currency:          item.Currency,
		MovementDate:      movementDate,
		Notes:             &notes,
	}
	if err := model.Create(ctx, &movement); err != nil {
		return err
	}

	subjectType, subjectID := audit.SubjectRef("inventory_movement", movement.ID)
	_, err := audit.Record(ctx, audit.Input{
		TeamID:      &team.ID,
		ActorID:     &actor.ID,
		Action:      "inventory_movement.recorded",
		SubjectType: subjectType,
		SubjectID:   subjectID,
		NewValues: map[string]any{
			"inventory_item_id": item.ID,
			"movement_type":     movement.MovementType,
			"quantity":          movement.Quantity.String(),
			"total_cost_minor":  totalCostMinor,
			"new_balance":       nextQty.String(),
		},
	})
	return err
}
