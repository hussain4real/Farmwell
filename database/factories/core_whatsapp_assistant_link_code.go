package factories

import (
	"crypto/sha256"
	"encoding/hex"
	"time"

	"go.laravel.com/factory"

	"app/models"
)

// WhatsappAssistantLinkCode creates an unused WhatsApp linking code expiring in 15 minutes.
var WhatsappAssistantLinkCode = factory.New(func(fake *factory.Faker) models.WhatsappAssistantLinkCode {
	sum := sha256.Sum256([]byte(fake.UUID()))

	return models.WhatsappAssistantLinkCode{
		CodeHash:  hex.EncodeToString(sum[:]),
		ExpiresAt: fake.Now().Add(15 * time.Minute),
	}
}).For(User, "user").For(Team, "team")
