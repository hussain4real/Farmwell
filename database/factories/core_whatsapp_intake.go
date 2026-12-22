package factories

import (
	"go.laravel.com/factory"

	"app/models"
)

// WhatsappIntake creates a pending WhatsApp intake record awaiting review.
var WhatsappIntake = factory.New(func(fake *factory.Faker) models.WhatsappIntake {
	return models.WhatsappIntake{
		SourceMessage: fake.Paragraph(),
		ReviewStatus:  "pending",
	}
}).For(Team, "team").For(User, "imported_by")
