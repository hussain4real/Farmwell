package factories

import (
	"time"

	"go.laravel.com/factory"
	"go.laravel.com/numeric"

	"app/models"
)

// HarvestRecord creates a recorded harvest entry.
var HarvestRecord = factory.New(func(fake *factory.Faker) models.HarvestRecord {
	qty := numeric.New(int64(fake.Number(100, 50000)), 2)

	return models.HarvestRecord{
		HarvestedOn:              fake.PastDate(14 * 24 * time.Hour),
		Stage:                    fake.Pick("single", "recurring", "cutting", "gathering", "threshing", "bagging", "storage", "final"),
		SequenceNumber:           int64(fake.Number(1, 6)),
		Quantity:                 qty,
		QuantityUnit:             fake.Pick("kg", "bags", "crates"),
		QualityNotes:             new(fake.Sentence()),
		LabourCostMinor:          int64(fake.Number(0, 200_000)),
		Currency:                 "NGN",
		Status:                   "recorded",
		InvestorVisibilityStatus: "private",
		Notes:                    new(fake.Sentence()),
	}
}).For(Team).For(Farm).For(Commodity).For(User, "recorded_by")

// SaleRecord creates a paid sale record linked to a harvest record.
var SaleRecord = factory.New(func(fake *factory.Faker) models.SaleRecord {
	qtyUnits := int64(fake.Number(100, 25000))
	unitPrice := int64(fake.Number(5_000, 50_000))
	gross := (qtyUnits*unitPrice + 50) / 100
	maxDeduction := (gross * 15) / 100
	deduction := int64(fake.Number(0, int(maxDeduction)))

	return models.SaleRecord{
		SoldOn:                   fake.PastDate(7 * 24 * time.Hour),
		BuyerName:                fake.Company(),
		Quantity:                 numeric.New(qtyUnits, 2),
		QuantityUnit:             "kg",
		UnitPriceMinor:           unitPrice,
		GrossAmountMinor:         gross,
		DeductionAmountMinor:     deduction,
		NetAmountMinor:           gross - deduction,
		Currency:                 "NGN",
		PaymentStatus:            "paid",
		Reference:                new("SALE-" + fake.Alphanumeric(4)),
		InvestorVisibilityStatus: "private",
		Notes:                    new(fake.Sentence()),
	}
}).For(Team).For(Farm).For(HarvestRecord).For(Commodity).For(User, "recorded_by")

// DistributionRecord creates a pending-acknowledgement distribution record.
var DistributionRecord = factory.New(func(fake *factory.Faker) models.DistributionRecord {
	return models.DistributionRecord{
		SaleGrossAmountMinor:          1_500_000,
		SaleNetAmountMinor:            1_400_000,
		PreviousCapitalRecoveredMinor: 0,
		CapitalRecoveredMinor:         1_000_000,
		UnrecoveredCapitalMinor:       0,
		GrossProfitMinor:              500_000,
		NetProfitMinor:                400_000,
		InvestorProfitSharePercentage: 40,
		FarmProfitSharePercentage:     60,
		InvestorShareMinor:            160_000,
		FarmShareMinor:                240_000,
		Currency:                      "NGN",
		Status:                        "pending_acknowledgement",
		InvestorVisibilityStatus:      "pending_approval",
		CalculatedAt:                  fake.Now(),
		Notes:                         new(fake.Sentence()),
	}
}).For(Team).For(Farm).For(InvestorAgreement).For(SaleRecord)
