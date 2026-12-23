package factories

import (
	"go.laravel.com/date"
	"go.laravel.com/factory"

	"app/models"
)

// InvestorAgreement creates an active investor agreement belonging to a team, investor, and farm.
var InvestorAgreement = factory.New(func(fake *factory.Faker) models.InvestorAgreement {
	now := fake.Now()
	startsOn := date.Of(now)
	endsOn := date.Of(now.AddDate(0, 6, 0))

	return models.InvestorAgreement{
		Title:                         fake.Words(3) + " agreement",
		Status:                        "active",
		Currency:                      "NGN",
		AmountCommittedMinor:          5_000_000,
		AmountFundedMinor:             2_500_000,
		CapitalRecoveryRule:           "capital_first",
		InvestorProfitSharePercentage: 40,
		FarmProfitSharePercentage:     60,
		FundingModel:                  new("phased"),
		RoleResponsibilities:          new(fake.Paragraph()),
		PublicNotes:                   new(fake.Paragraph()),
		InternalNotes:                 new(fake.Paragraph()),
		StartsOn:                      &startsOn,
		EndsOn:                        &endsOn,
		SignedAt:                      &now,
	}
}).For(Team).For(User, "investor").For(Farm).For(User, "created_by")

// ApprovalRule creates an active expense threshold approval rule.
var ApprovalRule = factory.New(func(fake *factory.Faker) models.ApprovalRule {
	return models.ApprovalRule{
		Name:                 "Investor threshold approval",
		RequestType:          "expense",
		TriggerType:          "threshold",
		ThresholdAmountMinor: new(int64(50_000_000)),
		Currency:             "NGN",
		IsActive:             new(true),
		Notes:                new(fake.Sentence()),
	}
}).For(Team).For(User, "created_by")

// ApprovalRequest creates a pending expense approval request.
var ApprovalRequest = factory.New(func(fake *factory.Faker) models.ApprovalRequest {
	return models.ApprovalRequest{
		RequestType:          "expense",
		TriggerType:          "threshold",
		Status:               "pending",
		ThresholdAmountMinor: new(int64(50_000_000)),
		RequestedAmountMinor: 75_000_000,
		Currency:             "NGN",
		RequesterComment:     new(fake.Sentence()),
		RequestedAt:          fake.Now(),
	}
}).For(Team).For(InvestorAgreement)

// InvestorComment creates an investor comment linked to an agreement and author.
var InvestorComment = factory.New(func(fake *factory.Faker) models.InvestorComment {
	return models.InvestorComment{
		Body: fake.Sentence(),
	}
}).For(Team).For(InvestorAgreement).For(User, "author")
