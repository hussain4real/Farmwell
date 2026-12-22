package factories

import (
	"go.laravel.com/db"
	"go.laravel.com/factory"

	"app/models"
)

// Passkey creates a WebAuthn passkey attached to a user.
var Passkey = factory.New(func(fake *factory.Faker) models.Passkey {
	return models.Passkey{
		Name:         "Passkey " + fake.Word(),
		CredentialID: fake.Unique().Alphanumeric(32),
		Credential:   db.NewJSON(map[string]any{"id": fake.UUID(), "type": "public-key"}),
	}
}).For(User, "user")
