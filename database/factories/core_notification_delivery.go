package factories

import (
	"go.laravel.com/factory"

	"app/models"
)

// NotificationDelivery creates a pending delivery row for a WorkspaceNotification.
var NotificationDelivery = factory.New(func(fake *factory.Faker) models.NotificationDelivery {
	return models.NotificationDelivery{
		Channel:     "email",
		TargetID:    1,
		Status:      "pending",
		Attempts:    0,
		AvailableAt: fake.Now(),
	}
}).For(WorkspaceNotification, "workspace_notification")
