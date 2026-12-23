package factories

import (
	"fmt"
	"time"

	"go.laravel.com/factory"

	"app/models"
)

// ExpenseCategory creates an active expense category belonging to a team.
var ExpenseCategory = factory.New(func(fake *factory.Faker) models.ExpenseCategory {
	slug := fake.Unique().Slug()

	return models.ExpenseCategory{
		Name:                     fake.Unique().Word() + " " + fake.Word(),
		Slug:                     slug,
		SortOrder:                int64(fake.Number(1, 50)),
		IsActive:                 new(true),
		RequiresInvestorApproval: false,
	}
}).For(Team)

// Budget creates a draft budget belonging to a team and farm.
var Budget = factory.New(func(fake *factory.Faker) models.Budget {
	start := fake.PastDate(30 * 24 * time.Hour)
	end := fake.FutureDate(90 * 24 * time.Hour)

	return models.Budget{
		Name:          fake.Words(3) + " budget",
		Status:        "draft",
		Currency:      "NGN",
		PeriodStartOn: &start,
		PeriodEndOn:   &end,
		Notes:         new(fake.Sentence()),
	}
}).For(Team).For(Farm).For(User, "created_by")

// BudgetLine creates a planned budget line item.
var BudgetLine = factory.New(func(fake *factory.Faker) models.BudgetLine {
	return models.BudgetLine{
		Description:        fake.Sentence(),
		PlannedAmountMinor: int64(fake.Number(50_000, 2_000_000)),
		Currency:           "NGN",
		SortOrder:          int64(fake.Number(1, 20)),
	}
}).For(Team).For(Farm).For(Budget).For(ExpenseCategory)

// FundingPhase creates a draft funding phase belonging to a team and farm.
var FundingPhase = factory.New(func(fake *factory.Faker) models.FundingPhase {
	expected := fake.FutureDate(60 * 24 * time.Hour)

	return models.FundingPhase{
		Name:                          fmt.Sprintf("Phase %d", fake.Number(1, 5)),
		Milestone:                     new(fake.Words(3)),
		Status:                        "draft",
		InvestorVisibilityStatus:      "private",
		Currency:                      "NGN",
		PlannedAmountMinor:            int64(fake.Number(100_000, 5_000_000)),
		RequestedAmountMinor:          int64(fake.Number(100_000, 5_000_000)),
		ApprovedAmountMinor:           int64(fake.Number(100_000, 5_000_000)),
		ExternallyReleasedAmountMinor: int64(fake.Number(100_000, 5_000_000)),
		ExpectedOn:                    &expected,
		Notes:                         new(fake.Sentence()),
	}
}).For(Team).For(Farm).For(User, "created_by")

// Expense creates an approved expense belonging to a team, farm, and category.
var Expense = factory.New(func(fake *factory.Faker) models.Expense {
	return models.Expense{
		IncurredOn:               fake.PastDate(30 * 24 * time.Hour),
		Vendor:                   new(fake.Company()),
		PaymentMethod:            new(fake.Pick("cash", "bank transfer", "card")),
		Description:              fake.Sentence(),
		AmountMinor:              int64(fake.Number(10_000, 1_000_000)),
		Currency:                 "NGN",
		Status:                   "approved",
		InvestorVisibilityStatus: "private",
		Notes:                    new(fake.Sentence()),
	}
}).For(Team).For(Farm).For(ExpenseCategory).For(User, "recorded_by")

// ExternalTransfer creates a recorded incoming external transfer.
var ExternalTransfer = factory.New(func(fake *factory.Faker) models.ExternalTransfer {
	return models.ExternalTransfer{
		Direction:                "incoming",
		TransferType:             "recorded release",
		Status:                   "recorded",
		InvestorVisibilityStatus: "private",
		CounterpartyName:         new(fake.Company()),
		Reference:                new("TRF-" + fake.Alphanumeric(4)),
		AmountMinor:              int64(fake.Number(100_000, 5_000_000)),
		Currency:                 "NGN",
		TransferredOn:            fake.PastDate(30 * 24 * time.Hour),
		Notes:                    new(fake.Sentence()),
	}
}).For(Team).For(Farm).For(User, "recorded_by")

// TransferReconciliation creates a matched transfer reconciliation record.
var TransferReconciliation = factory.New(func(fake *factory.Faker) models.TransferReconciliation {
	return models.TransferReconciliation{
		Status:                "matched",
		ReconciledAmountMinor: int64(fake.Number(100_000, 5_000_000)),
		Currency:              "NGN",
		ReconciledAt:          fake.Now(),
		Notes:                 new(fake.Sentence()),
	}
}).For(Team).For(ExternalTransfer).For(User, "reconciled_by")
