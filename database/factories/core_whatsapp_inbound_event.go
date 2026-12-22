package factories

import (
	"go.laravel.com/factory"

	"app/models"
)

// WhatsappInboundEvent creates a queued WhatsApp webhook inbound event.
var WhatsappInboundEvent = factory.New(func(fake *factory.Faker) models.WhatsappInboundEvent {
	return models.WhatsappInboundEvent{
		Wamid:       "wamid." + fake.Unique().Alphanumeric(24),
		WaID:        "234801" + fake.Alphanumeric(7),
		MessageType: "text",
		Status:      "queued",
	}
})
