package factories

import (
	"crypto/sha256"
	"encoding/hex"

	"go.laravel.com/crypt"
	"go.laravel.com/factory"

	"app/models"
)

// PushSubscription creates an encrypted Web Push subscription for a user.
var PushSubscription = factory.New(func(fake *factory.Faker) models.PushSubscription {
	endpoint := "https://push.example.test/sub/" + fake.UUID()
	sum := sha256.Sum256([]byte(endpoint))

	return models.PushSubscription{
		EndpointHash: hex.EncodeToString(sum[:]),
		Endpoint:     crypt.NewEncrypted(endpoint),
		PublicKey:    crypt.NewEncrypted("test-public-key-" + fake.Alphanumeric(16)),
		AuthToken:    crypt.NewEncrypted("test-auth-token-" + fake.Alphanumeric(16)),
	}
}).For(User, "user")
