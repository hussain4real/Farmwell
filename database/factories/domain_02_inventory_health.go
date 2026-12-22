package factories

import (
	"go.laravel.com/date"
	"go.laravel.com/factory"
	"go.laravel.com/numeric"

	"app/models"
)

// InventoryItem creates an active feed inventory item belonging to a team.
var InventoryItem = factory.New(func(fake *factory.Faker) models.InventoryItem {
	unitWeight := numeric.New(2500, 2)

	return models.InventoryItem{
		Name:            fake.Words(3),
		Category:        "feed",
		Unit:            "bags",
		UnitWeightKg:    &unitWeight,
		CurrentQuantity: numeric.FromInt(20),
		ReorderLevel:    numeric.FromInt(5),
		UnitCostMinor:   1_500_000,
		Currency:        "NGN",
		IsActive:        new(true),
	}
}).For(Team)

// InventoryMovement creates a purchase movement for an inventory item.
var InventoryMovement = factory.New(func(fake *factory.Faker) models.InventoryMovement {
	return models.InventoryMovement{
		MovementType:   "purchase",
		Quantity:       numeric.FromInt(10),
		UnitCostMinor:  new(int64(1_500_000)),
		TotalCostMinor: 15_000_000,
		Currency:       "NGN",
		MovementDate:   date.Of(fake.Now()),
	}
}).For(Team).For(InventoryItem).For(User, "recorded_by")

// HealthEvent creates a scheduled vaccination event belonging to a team and farm.
var HealthEvent = factory.New(func(fake *factory.Faker) models.HealthEvent {
	return models.HealthEvent{
		EventType:   "vaccination",
		Title:       "Lasota Booster",
		ScheduledOn: date.Of(fake.Now().AddDate(0, 0, 3)),
		Status:      "scheduled",
		CostMinor:   0,
		Currency:    "NGN",
	}
}).For(Team).For(Farm)
