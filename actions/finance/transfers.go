package finance

import (
	"context"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions/audit"
	"app/enums"
	"app/models"
)

// RecordExternalTransferInput carries validated fields for recording an external transfer.
type RecordExternalTransferInput struct {
	FarmID                   int64
	ProductionCycleID        *int64
	BudgetID                 *int64
	FundingPhaseID           *int64
	ExpenseID                *int64
	InvestorAgreementID      *int64
	Direction                string
	TransferType             string
	Status                   string
	InvestorVisibilityStatus string
	CounterpartyName         *string
	Reference                *string
	AmountMinor              int64
	TransferredOn            date.Date
	Notes                    *string
	ProofCaption             *string
	Proof                    *web.Upload
}

// ReconcileExternalTransferInput carries validated fields for reconciling an external transfer.
type ReconcileExternalTransferInput struct {
	Status                string
	ReconciledAmountMinor int64
	ReconciledAt          *time.Time
	Notes                 *string
}

// RecordExternalTransfer mirrors App\Actions\Finance\RecordExternalTransfer inside a transaction.
func RecordExternalTransfer(ctx context.Context, team models.Team, actor models.User, input RecordExternalTransferInput) (models.ExternalTransfer, error) {
	return db.TransactionValue(ctx, func(tx context.Context) (models.ExternalTransfer, error) {
		currency, err := ResolveTeamFinanceCurrency(tx, team)
		if err != nil {
			return models.ExternalTransfer{}, err
		}

		status := enums.ExternalTransferStatus(input.Status)
		if !status.Valid() {
			status = enums.ExternalTransferStatusRecorded
		}
		if input.Proof != nil && status == enums.ExternalTransferStatusRecorded {
			status = enums.ExternalTransferStatusProofAttached
		}

		direction := enums.ExternalTransferDirection(input.Direction)
		if !direction.Valid() {
			direction = enums.ExternalTransferDirectionIncoming
		}

		visibility := enums.InvestorVisibilityStatus(input.InvestorVisibilityStatus)
		if !visibility.Valid() {
			visibility = enums.InvestorVisibilityStatusPrivate
		}

		transfer := models.ExternalTransfer{
			TeamID:                   team.ID,
			FarmID:                   input.FarmID,
			ProductionCycleID:        input.ProductionCycleID,
			BudgetID:                 input.BudgetID,
			FundingPhaseID:           input.FundingPhaseID,
			ExpenseID:                input.ExpenseID,
			InvestorAgreementID:      input.InvestorAgreementID,
			RecordedByID:             int64PtrVal(actor.ID),
			Direction:                direction.String(),
			TransferType:             input.TransferType,
			Status:                   status.String(),
			InvestorVisibilityStatus: visibility.String(),
			CounterpartyName:         cloneStringPtr(input.CounterpartyName),
			Reference:                cloneStringPtr(input.Reference),
			AmountMinor:              input.AmountMinor,
			Currency:                 currency,
			TransferredOn:            input.TransferredOn,
			Notes:                    cloneStringPtr(input.Notes),
		}
		if err := model.Create(tx, &transfer); err != nil {
			return models.ExternalTransfer{}, err
		}

		teamID := team.ID
		actorID := actor.ID
		subjectType, subjectID := audit.SubjectRef("external_transfer", transfer.ID)
		if _, err := audit.Record(tx, audit.Input{
			TeamID:      &teamID,
			ActorID:     &actorID,
			Action:      "external_transfer.recorded",
			SubjectType: subjectType,
			SubjectID:   subjectID,
			NewValues: map[string]any{
				"farm_id":                    transfer.FarmID,
				"production_cycle_id":        transfer.ProductionCycleID,
				"budget_id":                  transfer.BudgetID,
				"funding_phase_id":           transfer.FundingPhaseID,
				"expense_id":                 transfer.ExpenseID,
				"investor_agreement_id":      transfer.InvestorAgreementID,
				"direction":                  transfer.Direction,
				"amount_minor":               transfer.AmountMinor,
				"currency":                   transfer.Currency,
				"status":                     transfer.Status,
				"investor_visibility_status": transfer.InvestorVisibilityStatus,
			},
		}); err != nil {
			return models.ExternalTransfer{}, err
		}

		if input.Proof != nil {
			if _, err := AttachFinanceEvidence(tx, &transfer, []*web.Upload{input.Proof}, models.ExternalTransferProofCollection, &actor, input.ProofCaption); err != nil {
				return models.ExternalTransfer{}, err
			}

			if _, err := audit.Record(tx, audit.Input{
				TeamID:      &teamID,
				ActorID:     &actorID,
				Action:      "external_transfer_proof.attached",
				SubjectType: subjectType,
				SubjectID:   subjectID,
				NewValues: map[string]any{
					"proof_count": 1,
				},
			}); err != nil {
				return models.ExternalTransfer{}, err
			}
		}

		return model.Fresh(tx, &transfer)
	})
}

// ReconcileExternalTransfer mirrors App\Actions\Finance\ReconcileExternalTransfer inside a locked transaction.
func ReconcileExternalTransfer(ctx context.Context, team models.Team, actor models.User, transferID int64, input ReconcileExternalTransferInput) (models.TransferReconciliation, error) {
	return db.TransactionValue(ctx, func(tx context.Context) (models.TransferReconciliation, error) {
		transfer, err := model.Query[models.ExternalTransfer]().
			WhereEq("team_id", team.ID).
			WhereEq("id", transferID).
			LockForUpdate().
			First(tx)
		if err != nil {
			return models.TransferReconciliation{}, err
		}

		status := enums.TransferReconciliationStatus(input.Status)
		if !status.Valid() {
			status = enums.TransferReconciliationStatusMatched
		}

		reconciledAt := date.Now(tx).UTC()
		if input.ReconciledAt != nil {
			reconciledAt = input.ReconciledAt.UTC()
		}

		reconciliation := models.TransferReconciliation{
			TeamID:                team.ID,
			ExternalTransferID:    transfer.ID,
			ReconciledByID:        int64PtrVal(actor.ID),
			Status:                status.String(),
			ReconciledAmountMinor: input.ReconciledAmountMinor,
			Currency:              transfer.Currency,
			ReconciledAt:          reconciledAt,
			Notes:                 cloneStringPtr(input.Notes),
		}
		if err := model.Create(tx, &reconciliation); err != nil {
			return models.TransferReconciliation{}, err
		}

		oldStatus := transfer.Status
		nextTransferStatus := enums.ExternalTransferStatusPendingReconciliation
		if status == enums.TransferReconciliationStatusMatched {
			nextTransferStatus = enums.ExternalTransferStatusReconciled
		}

		if err := model.Update(tx, &transfer, db.Values{
			"status": nextTransferStatus.String(),
		}); err != nil {
			return models.TransferReconciliation{}, err
		}

		teamID := team.ID
		actorID := actor.ID
		subjectType, subjectID := audit.SubjectRef("external_transfer", transfer.ID)
		if _, err := audit.Record(tx, audit.Input{
			TeamID:      &teamID,
			ActorID:     &actorID,
			Action:      "external_transfer.reconciled",
			SubjectType: subjectType,
			SubjectID:   subjectID,
			OldValues: map[string]any{
				"status": oldStatus,
			},
			NewValues: map[string]any{
				"status":                  nextTransferStatus.String(),
				"reconciliation_status":   reconciliation.Status,
				"reconciled_amount_minor": reconciliation.ReconciledAmountMinor,
				"currency":                reconciliation.Currency,
			},
		}); err != nil {
			return models.TransferReconciliation{}, err
		}

		return reconciliation, nil
	})
}
