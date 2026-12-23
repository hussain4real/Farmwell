package factories

import (
	"go.laravel.com/factory"

	"app/models"
)

// WhatsappAssistantSession creates an active WhatsApp Assistant session linked to a user.
var WhatsappAssistantSession = factory.New(func(fake *factory.Faker) models.WhatsappAssistantSession {
	return models.WhatsappAssistantSession{
		WaID:          "234802" + fake.Unique().Alphanumeric(7),
		IsActive:      new(true),
		LastInboundAt: new(fake.Now()),
	}
}).For(User, "user").For(Team, "team")
