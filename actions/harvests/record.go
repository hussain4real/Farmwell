package harvests

import (
	"context"
	"fmt"
	"mime/multipart"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
	"go.laravel.com/web"

	"app/actions/audit"
	"app/enums"
	"app/models"
	"app/support"
)

// RecordHarvestInput holds validated inputs for recording a harvest.
type RecordHarvestInput struct {
	FarmID                   int64
	ProductionUnitID         *int64
	ProductionCycleID        *int64
	CommodityID              int64
	InvestorAgreementID      *int64
	HarvestedOn              date.Date
	Stage                    enums.HarvestStage
	SequenceNumber           int64
	Quantity                 numeric.Decimal
	QuantityUnit             string
	QualityNotes             *string
	LabourCostMinor          int64
	Status                   enums.HarvestRecordStatus
	InvestorVisibilityStatus enums.InvestorVisibilityStatus
	Notes                    *string
	EvidenceUploads          []*web.Upload
}

// RecordSaleInput holds validated inputs for recording a sale against a harvest.
type RecordSaleInput struct {
	HarvestRecordID          int64
	InvestorAgreementID      *int64
	SoldOn                   date.Date
	BuyerName                string
	Quantity                 numeric.Decimal
	QuantityUnit             string
	UnitPriceMinor           int64
	GrossAmountMinor         int64
	DeductionAmountMinor     int64
	NetAmountMinor           int64
	PaymentStatus            enums.SalePaymentStatus
	Reference                *string
	InvestorVisibilityStatus enums.InvestorVisibilityStatus
	Notes                    *string
	EvidenceUploads          []*web.Upload
}

// QuickEggSaleInput holds validated inputs for recording an egg crate harvest + immediate sale.
type QuickEggSaleInput struct {
	SoldOn        date.Date
	CratesSold    numeric.Decimal
	PricePerCrate string
	BuyerName     string
	PaymentStatus enums.SalePaymentStatus
	Notes         *string
}

// RecordHarvest mirrors App\Actions\Harvests\RecordHarvest.
func RecordHarvest(
	ctx context.Context,
	team models.Team,
	actor models.User,
	input RecordHarvestInput,
	evidence []*multipart.FileHeader,
	caption *string,
) (models.HarvestRecord, error) {
	status := input.Status
	if !status.Valid() {
		status = enums.HarvestRecordStatusRecorded
	}
	visibility := input.InvestorVisibilityStatus
	if !visibility.Valid() {
		visibility = enums.InvestorVisibilityStatusPrivate
	}

	var result models.HarvestRecord
	err := db.Transaction(ctx, func(txCtx context.Context) error {
		if input.FarmID <= 0 {
			return NewValidationError("farm_id", "The selected farm is invalid.")
		}
		if ok, err := db.Table("farms").WhereEq("team_id", team.ID).WhereEq("id", input.FarmID).Exists(txCtx); err != nil {
			return err
		} else if !ok {
			return NewValidationError("farm_id", "The selected farm is invalid.")
		}
		if input.CommodityID <= 0 {
			return NewValidationError("commodity_id", "The selected commodity is invalid.")
		}
		if ok, err := db.Table("commodities").WhereEq("team_id", team.ID).WhereEq("id", input.CommodityID).Exists(txCtx); err != nil {
			return err
		} else if !ok {
			return NewValidationError("commodity_id", "The selected commodity is invalid.")
		}
		if input.ProductionUnitID != nil {
			if *input.ProductionUnitID <= 0 {
				return NewValidationError("production_unit_id", "The selected production unit is invalid.")
			}
			if ok, err := db.Table("production_units").WhereEq("team_id", team.ID).WhereEq("farm_id", input.FarmID).WhereEq("id", *input.ProductionUnitID).Exists(txCtx); err != nil {
				return err
			} else if !ok {
				return NewValidationError("production_unit_id", "The selected production unit is invalid.")
			}
		}
		if input.ProductionCycleID != nil {
			if *input.ProductionCycleID <= 0 {
				return NewValidationError("production_cycle_id", "The selected production cycle is invalid.")
			}
			if ok, err := db.Table("production_cycles").WhereEq("team_id", team.ID).WhereEq("farm_id", input.FarmID).WhereEq("id", *input.ProductionCycleID).Exists(txCtx); err != nil {
				return err
			} else if !ok {
				return NewValidationError("production_cycle_id", "The selected production cycle is invalid.")
			}
		}
		if err := validateAgreementScope(txCtx, team.ID, input.InvestorAgreementID, input.FarmID, input.ProductionCycleID); err != nil {
			return err
		}

		currency, err := resolveTeamCurrency(txCtx, team)
		if err != nil {
			return err
		}

		actorID := actor.ID
		harvest := models.HarvestRecord{
			TeamID:                   team.ID,
			FarmID:                   input.FarmID,
			ProductionUnitID:         input.ProductionUnitID,
			ProductionCycleID:        input.ProductionCycleID,
			CommodityID:              input.CommodityID,
			InvestorAgreementID:      input.InvestorAgreementID,
			RecordedByID:             &actorID,
			HarvestedOn:              input.HarvestedOn,
			Stage:                    input.Stage.String(),
			SequenceNumber:           input.SequenceNumber,
			Quantity:                 input.Quantity,
			QuantityUnit:             input.QuantityUnit,
			QualityNotes:             input.QualityNotes,
			LabourCostMinor:          input.LabourCostMinor,
			Currency:                 currency,
			Status:                   status.String(),
			InvestorVisibilityStatus: visibility.String(),
			Notes:                    input.Notes,
		}
		if err := model.Create(txCtx, &harvest); err != nil {
			return err
		}

		teamID := team.ID
		subjType, subjID := audit.SubjectRef(model.MorphName[models.HarvestRecord](), harvest.ID)
		if _, err := audit.Record(txCtx, audit.Input{
			TeamID:      &teamID,
			ActorID:     &actorID,
			Action:      "harvest.recorded",
			SubjectType: subjType,
			SubjectID:   subjID,
			NewValues: map[string]any{
				"farm_id":                    harvest.FarmID,
				"production_cycle_id":        harvest.ProductionCycleID,
				"commodity_id":               harvest.CommodityID,
				"investor_agreement_id":      harvest.InvestorAgreementID,
				"quantity":                   harvest.Quantity.String(),
				"quantity_unit":              harvest.QuantityUnit,
				"stage":                      harvest.Stage,
				"status":                     harvest.Status,
				"investor_visibility_status": harvest.InvestorVisibilityStatus,
			},
		}); err != nil {
			return err
		}

		evCount := len(evidence) + len(input.EvidenceUploads)
		if evCount > 0 {
			actorCopy := actor
			if len(evidence) > 0 {
				if _, err := AttachHarvestEvidence(txCtx, &harvest, evidence, models.HarvestRecordEvidenceCollection, &actorCopy, caption); err != nil {
					return err
				}
			}
			if len(input.EvidenceUploads) > 0 {
				if _, err := AttachHarvestEvidenceUploads(txCtx, &harvest, input.EvidenceUploads, models.HarvestRecordEvidenceCollection, &actorCopy, caption); err != nil {
					return err
				}
			}
			if _, err := audit.Record(txCtx, audit.Input{
				TeamID:      &teamID,
				ActorID:     &actorID,
				Action:      "harvest_evidence.attached",
				SubjectType: subjType,
				SubjectID:   subjID,
				NewValues:   map[string]any{"evidence_count": evCount},
			}); err != nil {
				return err
			}
		}

		result = harvest
		return nil
	})
	if err != nil {
		return models.HarvestRecord{}, err
	}

	return result, nil
}

// RecordSale mirrors App\Actions\Harvests\RecordSale.
func RecordSale(
	ctx context.Context,
	team models.Team,
	actor models.User,
	input RecordSaleInput,
	evidence []*multipart.FileHeader,
	caption *string,
) (models.SaleRecord, error) {
	visibility := input.InvestorVisibilityStatus
	if !visibility.Valid() {
		visibility = enums.InvestorVisibilityStatusPrivate
	}

	var result models.SaleRecord
	err := db.Transaction(ctx, func(txCtx context.Context) error {
		harvest, err := model.Query[models.HarvestRecord]().
			WhereEq("team_id", team.ID).
			WhereEq("id", input.HarvestRecordID).
			LockForUpdate().
			First(txCtx)
		if err != nil {
			if isNotFound(err) {
				return ErrNotFound
			}
			return err
		}

		if normalizeQuantityUnit(input.QuantityUnit) != normalizeQuantityUnit(harvest.QuantityUnit) {
			return NewValidationError("quantity_unit", "The sale quantity unit must match the harvest quantity unit.")
		}

		existingSales, err := model.Query[models.SaleRecord]().
			WhereEq("team_id", team.ID).
			WhereEq("harvest_record_id", harvest.ID).
			Get(txCtx)
		if err != nil {
			return err
		}

		var soldHundredths int64
		for _, s := range existingSales {
			soldHundredths += quantityInHundredths(s.Quantity)
		}
		remainingHundredths := max(int64(0), quantityInHundredths(harvest.Quantity)-soldHundredths)
		saleHundredths := quantityInHundredths(input.Quantity)
		if saleHundredths > remainingHundredths {
			return NewValidationError("quantity", "The sale quantity may not exceed the remaining harvest quantity.")
		}

		expectedGross := ((saleHundredths * input.UnitPriceMinor) + 50) / 100
		if expectedGross != input.GrossAmountMinor {
			return NewValidationError("gross_amount", "The gross amount must equal the sale quantity multiplied by the unit price.")
		}
		if input.DeductionAmountMinor > input.GrossAmountMinor {
			return NewValidationError("deduction_amount", "The deduction amount may not exceed the gross amount.")
		}

		agreementID := input.InvestorAgreementID
		if agreementID == nil {
			agreementID = harvest.InvestorAgreementID
		}

		var agreement *models.InvestorAgreement
		if agreementID != nil {
			found, err := model.Query[models.InvestorAgreement]().
				WhereEq("team_id", team.ID).
				WhereEq("id", *agreementID).
				First(txCtx)
			if err != nil && !isNotFound(err) {
				return err
			}
			if err != nil || found.FarmID != harvest.FarmID ||
				(found.ProductionCycleID != nil && (harvest.ProductionCycleID == nil || *found.ProductionCycleID != *harvest.ProductionCycleID)) {
				return NewValidationError("investor_agreement_id", "The investor agreement must belong to the harvest farm and production cycle.")
			}
			agreement = &found
		}

		currency, err := resolveTeamCurrency(txCtx, team)
		if err != nil {
			return err
		}
		if agreement != nil {
			agrCurr, err := support.NormalizeCurrency(agreement.Currency, "NGN")
			if err != nil {
				return err
			}
			if agrCurr != currency {
				return NewValidationError("investor_agreement_id", "The investor agreement currency must match the sale currency.")
			}
		}

		var resolvedAgreementID *int64
		if agreement != nil {
			id := agreement.ID
			resolvedAgreementID = &id
		}
		actorID := actor.ID
		netMinor := input.GrossAmountMinor - input.DeductionAmountMinor
		sale := models.SaleRecord{
			TeamID:                   team.ID,
			FarmID:                   harvest.FarmID,
			ProductionCycleID:        harvest.ProductionCycleID,
			HarvestRecordID:          harvest.ID,
			CommodityID:              harvest.CommodityID,
			InvestorAgreementID:      resolvedAgreementID,
			RecordedByID:             &actorID,
			SoldOn:                   input.SoldOn,
			BuyerName:                input.BuyerName,
			Quantity:                 input.Quantity,
			QuantityUnit:             harvest.QuantityUnit,
			UnitPriceMinor:           input.UnitPriceMinor,
			GrossAmountMinor:         input.GrossAmountMinor,
			DeductionAmountMinor:     input.DeductionAmountMinor,
			NetAmountMinor:           netMinor,
			Currency:                 currency,
			PaymentStatus:            input.PaymentStatus.String(),
			Reference:                input.Reference,
			InvestorVisibilityStatus: visibility.String(),
			Notes:                    input.Notes,
		}
		if err := model.Create(txCtx, &sale); err != nil {
			return err
		}

		newHarvestStatus := enums.HarvestRecordStatusPartiallySold
		if soldHundredths+saleHundredths >= quantityInHundredths(harvest.Quantity) {
			newHarvestStatus = enums.HarvestRecordStatusSold
		}
		if err := model.Update(txCtx, &harvest, db.Values{
			"status": newHarvestStatus.String(),
		}); err != nil {
			return err
		}

		teamID := team.ID
		subjType, subjID := audit.SubjectRef(model.MorphName[models.SaleRecord](), sale.ID)
		if _, err := audit.Record(txCtx, audit.Input{
			TeamID:      &teamID,
			ActorID:     &actorID,
			Action:      "sale.recorded",
			SubjectType: subjType,
			SubjectID:   subjID,
			NewValues: map[string]any{
				"harvest_record_id":          sale.HarvestRecordID,
				"buyer_name":                 sale.BuyerName,
				"gross_amount_minor":         sale.GrossAmountMinor,
				"deduction_amount_minor":     sale.DeductionAmountMinor,
				"net_amount_minor":           sale.NetAmountMinor,
				"payment_status":             sale.PaymentStatus,
				"investor_agreement_id":      sale.InvestorAgreementID,
				"investor_visibility_status": sale.InvestorVisibilityStatus,
			},
		}); err != nil {
			return err
		}

		evCount := len(evidence) + len(input.EvidenceUploads)
		if evCount > 0 {
			actorCopy := actor
			if len(evidence) > 0 {
				if _, err := AttachHarvestEvidence(txCtx, &sale, evidence, models.SaleRecordEvidenceCollection, &actorCopy, caption); err != nil {
					return err
				}
			}
			if len(input.EvidenceUploads) > 0 {
				if _, err := AttachHarvestEvidenceUploads(txCtx, &sale, input.EvidenceUploads, models.SaleRecordEvidenceCollection, &actorCopy, caption); err != nil {
					return err
				}
			}
			if _, err := audit.Record(txCtx, audit.Input{
				TeamID:      &teamID,
				ActorID:     &actorID,
				Action:      "sale_evidence.attached",
				SubjectType: subjType,
				SubjectID:   subjID,
				NewValues:   map[string]any{"evidence_count": evCount},
			}); err != nil {
				return err
			}
		}

		if _, err := RecalculateDistribution(txCtx, team, sale, actor); err != nil {
			return err
		}

		result = sale
		return nil
	})
	if err != nil {
		return models.SaleRecord{}, err
	}

	return result, nil
}

// RecordQuickEggSale mirrors App\Actions\Harvests\RecordQuickEggSale.
func RecordQuickEggSale(
	ctx context.Context,
	team models.Team,
	farm models.Farm,
	cycle models.ProductionCycle,
	actor models.User,
	input QuickEggSaleInput,
) (models.SaleRecord, error) {
	if farm.TeamID != team.ID || cycle.TeamID != team.ID || cycle.FarmID != farm.ID {
		return models.SaleRecord{}, ErrNotFound
	}

	unitPriceMinor, err := support.ToMinorUnit(input.PricePerCrate)
	if err != nil {
		return models.SaleRecord{}, NewValidationError("price_per_crate", err.Error())
	}

	cratesStr := fmt.Sprintf("%.2f", input.CratesSold.Float64())
	crates, err := numeric.Parse(cratesStr)
	if err != nil {
		return models.SaleRecord{}, NewValidationError("crates_sold", "The crates sold value is invalid.")
	}
	cratesHundredths := quantityInHundredths(crates)
	grossMinor := ((cratesHundredths * unitPriceMinor) + 50) / 100

	var result models.SaleRecord
	err = db.Transaction(ctx, func(txCtx context.Context) error {
		unit := "crates"
		commodity, _, err := model.FirstOrCreate[models.Commodity](
			txCtx,
			db.Values{
				"team_id": team.ID,
				"name":    "Eggs",
			},
			db.Values{
				"farm_type":        enums.FarmTypePoultry.String(),
				"measurement_unit": &unit,
			},
		)
		if err != nil {
			return err
		}

		cycleID := cycle.ID
		qualityNotes := "Quick crate sale"
		harvest, err := RecordHarvest(txCtx, team, actor, RecordHarvestInput{
			FarmID:                   farm.ID,
			ProductionCycleID:        &cycleID,
			CommodityID:              commodity.ID,
			HarvestedOn:              input.SoldOn,
			Stage:                    enums.HarvestStageFinal,
			SequenceNumber:           1,
			Quantity:                 crates,
			QuantityUnit:             "crates",
			QualityNotes:             &qualityNotes,
			LabourCostMinor:          0,
			Status:                   enums.HarvestRecordStatusSold,
			InvestorVisibilityStatus: enums.InvestorVisibilityStatusPrivate,
			Notes:                    input.Notes,
		}, nil, nil)
		if err != nil {
			return err
		}

		sale, err := RecordSale(txCtx, team, actor, RecordSaleInput{
			HarvestRecordID:          harvest.ID,
			SoldOn:                   input.SoldOn,
			BuyerName:                input.BuyerName,
			Quantity:                 crates,
			QuantityUnit:             "crates",
			UnitPriceMinor:           unitPriceMinor,
			GrossAmountMinor:         grossMinor,
			DeductionAmountMinor:     0,
			NetAmountMinor:           grossMinor,
			PaymentStatus:            input.PaymentStatus,
			InvestorVisibilityStatus: enums.InvestorVisibilityStatusPrivate,
			Notes:                    input.Notes,
		}, nil, nil)
		if err != nil {
			return err
		}

		result = sale
		return nil
	})
	if err != nil {
		return models.SaleRecord{}, err
	}

	return result, nil
}

func validateAgreementScope(ctx context.Context, teamID int64, agreementID *int64, farmID int64, cycleID *int64) error {
	if agreementID == nil {
		return nil
	}

	agreement, err := model.Query[models.InvestorAgreement]().
		WhereEq("team_id", teamID).
		WhereEq("id", *agreementID).
		First(ctx)
	if err != nil && !isNotFound(err) {
		return err
	}
	if err != nil || agreement.FarmID != farmID ||
		(agreement.ProductionCycleID != nil && (cycleID == nil || *agreement.ProductionCycleID != *cycleID)) {
		return NewValidationError("investor_agreement_id", "The investor agreement must belong to the harvest farm and production cycle.")
	}
	return nil
}
