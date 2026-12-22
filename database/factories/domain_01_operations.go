package factories

import (
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/factory"
	"go.laravel.com/numeric"

	"app/models"
)

// Commodity creates a farm commodity belonging to a team.
var Commodity = factory.New(func(fake *factory.Faker) models.Commodity {
	name := fake.Unique().Word() + " " + fake.Word()

	return models.Commodity{
		Name:            strings.ToUpper(name[:1]) + name[1:],
		FarmType:        fake.Pick("crop", "livestock", "poultry", "aquaculture", "plantation", "mixed", "other"),
		MeasurementUnit: new(fake.Pick("kg", "tons", "crates", "heads")),
		Notes:           new(fake.Sentence()),
	}
}).For(Team)

// Farm creates an active farm belonging to a team.
var Farm = factory.New(func(fake *factory.Faker) models.Farm {
	return models.Farm{
		Name:               fake.Unique().Company() + " Farm",
		FarmType:           fake.Pick("crop", "livestock", "poultry", "aquaculture", "plantation", "mixed", "other"),
		Location:           new(fake.City()),
		Status:             "active",
		RegistrationNumber: new("FW-" + fake.Alphanumeric(4)),
		ContactName:        new(fake.Name()),
		ContactPhone:       new(fake.PhoneNumber()),
		Description:        new(fake.Paragraph()),
	}
}).For(Team)

// ProductionUnit creates an available production unit belonging to a team and farm.
var ProductionUnit = factory.New(func(fake *factory.Faker) models.ProductionUnit {
	size := numeric.New(int64(fake.Number(25, 2500)), 2)

	return models.ProductionUnit{
		Name:             fake.Unique().Word() + " " + fake.Alphanumeric(3),
		UnitType:         fake.Pick("field", "plot", "greenhouse", "pen", "pond", "house", "other"),
		Size:             &size,
		SizeUnit:         new(fake.Pick("hectares", "acres", "sqm", "pens")),
		Capacity:         new(fake.Pick("2,000 plants", "500 birds", "12 ponds")),
		Status:           "available",
		GPSCoordinates:   new("6.5244, 3.3792"),
		SuitabilityNotes: new(fake.Sentence()),
		HistoryNotes:     new(fake.Sentence()),
	}
}).For(Team).For(Farm)

// ProductionCycle creates a planned production cycle belonging to a team and farm.
var ProductionCycle = factory.New(func(fake *factory.Faker) models.ProductionCycle {
	start := fake.DateBetween(date.Of(fake.Now().AddDate(0, -1, 0)), date.Of(fake.Now().AddDate(0, 1, 0)))
	end := start.AddDays(fake.Number(30, 180))
	expectedQty := numeric.New(int64(fake.Number(100, 50000)), 2)

	return models.ProductionCycle{
		Name:                   fake.Unique().Word() + " " + fake.Words(2),
		Season:                 new(strconv.Itoa(fake.Now().Year())),
		FarmType:               fake.Pick("crop", "livestock", "poultry", "aquaculture", "plantation", "mixed", "other"),
		ProductionMethod:       new(fake.Pick("Rain-fed", "Irrigated", "Greenhouse", "Deep litter")),
		PlannedStartOn:         start,
		PlannedEndOn:           &end,
		ExpectedOutputQuantity: &expectedQty,
		ExpectedOutputUnit:     new(fake.Pick("kg", "tons", "crates", "heads")),
		Status:                 "planned",
		PlanVersion:            1,
		PlanSummary:            new(fake.Paragraph()),
	}
}).For(Team).For(Farm)

// ProductionPlanChange creates a production plan change record.
var ProductionPlanChange = factory.New(func(fake *factory.Faker) models.ProductionPlanChange {
	return models.ProductionPlanChange{
		ChangeType: fake.Pick(
			"schedule",
			"commodity_mix",
			"production_method",
			"unit_allocation",
			"expected_output",
			"budget_impact",
			"risk_decision",
			"other",
		),
		Reason:                   fake.Sentence(),
		Impact:                   fake.Sentence(),
		InvestorSafeSummary:      new(fake.Sentence()),
		InvestorVisibilityStatus: "private",
	}
}).For(Team).For(ProductionCycle).For(User, "actor")

// ProductionLog creates a daily production log entry.
var ProductionLog = factory.New(func(fake *factory.Faker) models.ProductionLog {
	return models.ProductionLog{
		LogDate:           date.Of(fake.Now()),
		Domain:            "general",
		MortalityCount:    0,
		CullCount:         0,
		GradedOutCount:    0,
		WaterExchanged:    false,
		IrrigationApplied: false,
		Notes:             new(fake.Sentence()),
	}
}).For(Team).For(Farm).For(ProductionCycle).For(ProductionUnit).For(User, "recorded_by")

// FarmActivity creates a completed farm activity record.
var FarmActivity = factory.New(func(fake *factory.Faker) models.FarmActivity {
	cost := numeric.New(int64(fake.Number(50000, 2500000)), 2)

	return models.FarmActivity{
		ActivityDate:        fake.PastDate(14 * 24 * time.Hour),
		ActivityType:        fake.Pick("Clearing", "Planting", "Feeding", "Inspection"),
		Description:         fake.Paragraph(),
		InputsUsed:          new(fake.Sentence()),
		LabourUsed:          new(fake.Sentence()),
		Cost:                &cost,
		Remarks:             new(fake.Sentence()),
		NextActivity:        new(fake.Sentence()),
		Status:              "completed",
		InternalNotes:       new(fake.Sentence()),
		InvestorSafeSummary: new(fake.Sentence()),
		SourceType:          "manual",
	}
}).For(Team).For(Farm).For(User, "recorded_by")

// FarmTask creates a planned farm task.
var FarmTask = factory.New(func(fake *factory.Faker) models.FarmTask {
	planned := fake.FutureDate(7 * 24 * time.Hour)
	reminder := fake.Future(7 * 24 * time.Hour)

	return models.FarmTask{
		Title:           fake.Sentence(),
		ActivityType:    new(fake.Pick("Clearing", "Planting", "Feeding", "Inspection")),
		Description:     new(fake.Paragraph()),
		PlannedFor:      &planned,
		DueOn:           fake.FutureDate(14 * 24 * time.Hour),
		ReminderAt:      &reminder,
		Status:          "planned",
		InvestorVisible: false,
	}
}).For(Team).For(Farm).For(User, "created_by")
