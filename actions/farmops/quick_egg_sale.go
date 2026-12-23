package farmops

import (
	"context"
	"math"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"app/actions/audit"
	"app/enums"
	"app/models"
	"app/support"
)

// QuickEggSaleInput holds validated fields for recording an immediate poultry egg crate harvest + sale.
type QuickEggSaleInput struct {
	SoldOn        date.Date
	CratesSold    numeric.Decimal
	PricePerCrate string
	BuyerName     string
	PaymentStatus enums.SalePaymentStatus
	Notes         *string
}

// RecordQuickEggSale creates an Eggs harvest record and matching immediate sale record inside a single transaction
// using exact integer minor-unit arithmetic.
func RecordQuickEggSale(
	ctx context.Context,
	team models.Team,
	farm models.Farm,
	cycle models.ProductionCycle,
	actor models.User,
	input QuickEggSaleInput,
) (models.SaleRecord, error) {
	if farm.TeamID != team.ID || cycle.TeamID != team.ID || cycle.FarmID != farm.ID {
		return models.SaleRecord{}, &db.NotFoundError{Table: "production_cycles"}
	}

	if RecordQuickEggSaleHook != nil {
		return RecordQuickEggSaleHook(ctx, team, farm, cycle, actor, input)
	}

	unitPriceMinor, err := support.ToMinorUnit(input.PricePerCrate)
	if err != nil {
		return models.SaleRecord{}, newValidationError("price_per_crate", err.Error())
	}

	crates := input.CratesSold.Round(2)
	cratesInHundredths := int64(math.Round(crates.Float64() * 100))
	if cratesInHundredths <= 0 {
		return models.SaleRecord{}, newValidationError("crates_sold", "Crates sold must be greater than zero.")
	}
	if cratesInHundredths > 0 && unitPriceMinor > (math.MaxInt64-50)/cratesInHundredths {
		return models.SaleRecord{}, newValidationError("price_per_crate", "Sale total exceeds supported range.")
	}
	grossAmountMinor := ((cratesInHundredths * unitPriceMinor) + 50) / 100

	var sale models.SaleRecord
	err = db.Transaction(ctx, func(txCtx context.Context) error {
		currency, err := ResolveTeamCurrency(txCtx, team)
		if err != nil {
			return err
		}

		unit := "crates"
		commodity, _, err := model.FirstOrCreate[models.Commodity](
			txCtx,
			db.Values{
				"team_id": team.ID,
				"name":    "Eggs",
			},
			db.Values{
				"farm_type":        enums.FarmTypePoultry.String(),
				"measurement_unit": unit,
			},
		)
		if err != nil {
			return err
		}

		qualityNote := "Quick crate sale"
		harvest := models.HarvestRecord{
			TeamID:                   team.ID,
			FarmID:                   farm.ID,
			ProductionCycleID:        &cycle.ID,
			CommodityID:              commodity.ID,
			RecordedByID:             &actor.ID,
			HarvestedOn:              input.SoldOn,
			Stage:                    enums.HarvestStageFinal.String(),
			SequenceNumber:           1,
			Quantity:                 crates,
			QuantityUnit:             "crates",
			QualityNotes:             &qualityNote,
			LabourCostMinor:          0,
			Currency:                 currency,
			Status:                   enums.HarvestRecordStatusSold.String(),
			InvestorVisibilityStatus: enums.InvestorVisibilityStatusPrivate.String(),
			Notes:                    strPtrOrNil(input.Notes),
		}
		if err := model.Create(txCtx, &harvest); err != nil {
			return err
		}

		harvestType, harvestID := audit.SubjectRef("harvest_record", harvest.ID)
		if _, err := audit.Record(txCtx, audit.Input{
			TeamID:      &team.ID,
			ActorID:     &actor.ID,
			Action:      "harvest_record.recorded",
			SubjectType: harvestType,
			SubjectID:   harvestID,
			NewValues: map[string]any{
				"farm_id":             harvest.FarmID,
				"production_cycle_id": harvest.ProductionCycleID,
				"commodity_id":        harvest.CommodityID,
				"quantity":            harvest.Quantity.String(),
				"quantity_unit":       harvest.QuantityUnit,
				"status":              harvest.Status,
			},
		}); err != nil {
			return err
		}

		sale = models.SaleRecord{
			TeamID:                   team.ID,
			FarmID:                   farm.ID,
			ProductionCycleID:        &cycle.ID,
			HarvestRecordID:          harvest.ID,
			CommodityID:              commodity.ID,
			RecordedByID:             &actor.ID,
			SoldOn:                   input.SoldOn,
			BuyerName:                strings.TrimSpace(input.BuyerName),
			Quantity:                 crates,
			QuantityUnit:             "crates",
			UnitPriceMinor:           unitPriceMinor,
			GrossAmountMinor:         grossAmountMinor,
			DeductionAmountMinor:     0,
			NetAmountMinor:           grossAmountMinor,
			Currency:                 currency,
			PaymentStatus:            input.PaymentStatus.String(),
			InvestorVisibilityStatus: enums.InvestorVisibilityStatusPrivate.String(),
			Notes:                    strPtrOrNil(input.Notes),
		}
		if err := model.Create(txCtx, &sale); err != nil {
			return err
		}

		saleType, saleID := audit.SubjectRef("sale_record", sale.ID)
		_, err = audit.Record(txCtx, audit.Input{
			TeamID:      &team.ID,
			ActorID:     &actor.ID,
			Action:      "sale_record.recorded",
			SubjectType: saleType,
			SubjectID:   saleID,
			NewValues: map[string]any{
				"harvest_record_id": sale.HarvestRecordID,
				"buyer_name":        sale.BuyerName,
				"quantity":          sale.Quantity.String(),
				"net_amount_minor":  sale.NetAmountMinor,
				"currency":          sale.Currency,
				"payment_status":    sale.PaymentStatus,
			},
		})
		return err
	})
	if err != nil {
		return models.SaleRecord{}, err
	}

	return sale, nil
}
