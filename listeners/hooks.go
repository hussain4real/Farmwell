package listeners

import (
	"context"
	"errors"
	"sync"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/numeric"
	"go.laravel.com/queue"

	"app/actions/farmops"
	"app/actions/finance"
	"app/actions/harvests"
	"app/actions/health"
	"app/actions/inventory"
	"app/actions/investors"
	"app/actions/media"
	"app/agents/tools"
	"app/classifiers"
	"app/enums"
	"app/jobs"
	"app/middleware"
	"app/models"
)

var wireHooksOnce sync.Once

// WireHooks connects cross-domain hooks, Wave 3/4 AI hooks, and Wave 4 tool hooks.
// farmops.OnProductionPlanChangeRecorded is intentionally left nil because
// actions/farmops/plan_changes.go already invokes investors.DetermineApprovalRequirement
// and investors.CreateApprovalRequest inline, matching App\Actions\FarmOperations\RecordProductionPlanChange.
func WireHooks() {
	wireHooksOnce.Do(func() {
		farmops.OnWhatsappIntakeCreated = func(ctx context.Context, intakeID int64) error {
			return dispatchIfClassificationEnabled(ctx, jobs.TriageWhatsappIntakeJob{WhatsappIntakeID: intakeID})
		}

		farmops.OnEvidenceUploaded = func(ctx context.Context, mediaID int64) error {
			return dispatchIfClassificationEnabled(ctx, jobs.VerifyEvidenceMediaJob{MediaID: mediaID})
		}

		farmops.RecordQuickEggSaleHook = func(
			ctx context.Context,
			team models.Team,
			farm models.Farm,
			cycle models.ProductionCycle,
			actor models.User,
			input farmops.QuickEggSaleInput,
		) (models.SaleRecord, error) {
			sale, err := harvests.RecordQuickEggSale(ctx, team, farm, cycle, actor, harvests.QuickEggSaleInput{
				SoldOn:        input.SoldOn,
				CratesSold:    input.CratesSold,
				PricePerCrate: input.PricePerCrate,
				BuyerName:     input.BuyerName,
				PaymentStatus: input.PaymentStatus,
				Notes:         input.Notes,
			})
			if err != nil {
				if ve, ok := errors.AsType[*harvests.ValidationError](err); ok {
					return models.SaleRecord{}, &farmops.ValidationError{Fields: map[string]string{ve.Field: ve.Message}}
				}
				if errors.Is(err, harvests.ErrNotFound) {
					return models.SaleRecord{}, &db.NotFoundError{Table: "production_cycles"}
				}
				return models.SaleRecord{}, err
			}
			return sale, nil
		}

		farmops.DashboardFinanceSummaryHook = finance.DashboardSummary
		farmops.DashboardHarvestSummaryHook = harvests.BuildDashboardSummary

		farmops.RecordInventoryUsageHook = func(
			ctx context.Context,
			team models.Team,
			item models.InventoryItem,
			actor models.User,
			farmID int64,
			cycleID *int64,
			logID int64,
			quantity numeric.Decimal,
			movementDate date.Date,
			notes string,
		) error {
			var notesPtr *string
			if notes != "" {
				notesPtr = &notes
			}
			_, err := inventory.RecordMovement(ctx, &team, &item, &actor, inventory.RecordMovementInput{
				FarmID:            &farmID,
				ProductionCycleID: cycleID,
				ProductionLogID:   &logID,
				MovementType:      enums.InventoryMovementTypeUsage,
				Quantity:          quantity,
				MovementDate:      &movementDate,
				Notes:             notesPtr,
			})
			if ve, ok := errors.AsType[*inventory.ValidationError](err); ok {
				return &farmops.ValidationError{Fields: map[string]string{ve.Field: ve.Message}}
			}
			return err
		}

		farmops.CreateStarterInventoryItemHook = func(
			ctx context.Context,
			team models.Team,
			actor models.User,
			input farmops.StarterInventoryInput,
		) error {
			farmID := input.FarmID
			_, err := inventory.CreateItem(ctx, &team, &actor, inventory.CreateItemInput{
				FarmID:          &farmID,
				Name:            input.Name,
				Category:        enums.InventoryCategory(input.Category),
				Unit:            input.Unit,
				UnitWeightKg:    input.UnitWeightKg,
				CurrentQuantity: numeric.FromInt(0),
				ReorderLevel:    input.ReorderLevel,
				UnitCostMinor:   0,
			})
			if ve, ok := errors.AsType[*inventory.ValidationError](err); ok {
				return &farmops.ValidationError{Fields: map[string]string{ve.Field: ve.Message}}
			}
			return err
		}

		farmops.ApplyHealthSchedulePresetHook = func(
			ctx context.Context,
			team models.Team,
			cycle models.ProductionCycle,
			actor models.User,
			presetKey string,
		) error {
			_, err := health.ApplySchedulePreset(ctx, &team, &cycle, &actor, presetKey)
			if errors.Is(err, health.ErrUnknownPreset) {
				return &farmops.ValidationError{Fields: map[string]string{"preset": err.Error()}}
			}
			return err
		}

		inventory.RecordPurchaseExpense = func(
			ctx context.Context,
			team *models.Team,
			actor *models.User,
			input inventory.PurchaseExpenseInput,
		) (int64, error) {
			incurredOn, err := date.Parse(input.IncurredOn)
			if err != nil {
				return 0, &inventory.ValidationError{Field: "movement_date", Message: err.Error()}
			}
			expense, err := finance.RecordExpense(ctx, *team, *actor, finance.RecordExpenseInput{
				FarmID:                   input.FarmID,
				ProductionCycleID:        input.ProductionCycleID,
				ExpenseCategoryID:        input.ExpenseCategoryID,
				IncurredOn:               incurredOn,
				Vendor:                   input.Vendor,
				Description:              input.Description,
				AmountMinor:              input.AmountMinor,
				Status:                   enums.ExpenseStatusApproved.String(),
				InvestorVisibilityStatus: enums.InvestorVisibilityStatusPrivate.String(),
			})
			if err != nil {
				if ve, ok := errors.AsType[*finance.ValidationError](err); ok {
					for field, msg := range ve.Fields {
						return 0, &inventory.ValidationError{Field: field, Message: msg}
					}
				}
				return 0, err
			}
			return expense.ID, nil
		}

		health.OnHealthEventCreated = func(ctx context.Context, healthEventID int64) error {
			return dispatchIfClassificationEnabled(ctx, jobs.AssessHealthEventJob{HealthEventID: healthEventID})
		}

		finance.OnEvidenceUploaded = func(ctx context.Context, mediaID int64) error {
			return dispatchIfClassificationEnabled(ctx, jobs.VerifyEvidenceMediaJob{MediaID: mediaID})
		}

		finance.OnApprovalRequested = func(ctx context.Context, requestID int64) error {
			return dispatchIfClassificationEnabled(ctx, jobs.AssessApprovalRiskJob{ApprovalRequestID: requestID})
		}

		investors.OnApprovalRequestCreated = func(ctx context.Context, requestID int64) error {
			return dispatchIfClassificationEnabled(ctx, jobs.AssessApprovalRiskJob{ApprovalRequestID: requestID})
		}

		media.OnMediaAttached = func(ctx context.Context, mediaID int64) error {
			return dispatchIfClassificationEnabled(ctx, jobs.VerifyEvidenceMediaJob{MediaID: mediaID})
		}

		tools.OnEvidenceMediaAttached = func(ctx context.Context, mediaID int64) error {
			return dispatchIfClassificationEnabled(ctx, jobs.VerifyEvidenceMediaJob{MediaID: mediaID})
		}

		tools.OnSummaryRequested = func(ctx context.Context, summaryID int64) error {
			_, err := queue.Dispatch(ctx, jobs.GenerateAiSummary{SummaryID: summaryID})
			if err == nil {
				middleware.SignalQueuedWorkAfterCommit(ctx)
			}
			return err
		}

		tools.OnReportRequested = func(ctx context.Context, artifactID int64) error {
			_, err := queue.Dispatch(ctx, jobs.GenerateReport{ReportArtifactID: artifactID})
			if err == nil {
				middleware.SignalQueuedWorkAfterCommit(ctx)
			}
			return err
		}
	})
}

func dispatchIfClassificationEnabled(ctx context.Context, job any) error {
	if !classifiers.IsClassificationEnabled(ctx) {
		return nil
	}
	_, err := queue.Dispatch(ctx, job)
	if err == nil {
		middleware.SignalQueuedWorkAfterCommit(ctx)
	}
	return err
}
