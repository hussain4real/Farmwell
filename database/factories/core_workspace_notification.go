package factories

import (
	"go.laravel.com/db"
	"go.laravel.com/factory"

	"app/models"
)

// WorkspaceNotification creates an unread operations workspace notification.
var WorkspaceNotification = factory.New(func(fake *factory.Faker) models.WorkspaceNotification {
	return models.WorkspaceNotification{
		Kind:      "task.reminder",
		EventKey:  fake.UUID(),
		SubjectID: 1,
		Context:   db.NewJSON(map[string]any{"title": fake.Sentence()}),
	}
}).For(Team, "team").For(User, "user")
