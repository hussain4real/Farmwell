package factories

import (
	"go.laravel.com/db"
	"go.laravel.com/factory"

	"app/models"
)

// AuditEvent creates a team-scoped audit event record.
var AuditEvent = factory.New(func(fake *factory.Faker) models.AuditEvent {
	oldValues := db.NewJSON(map[string]any{"value": map[string]any{"enabled": false}})
	newValues := db.NewJSON(map[string]any{"value": map[string]any{"enabled": true}})
	metadata := db.NewJSON(map[string]any{})
	reason := fake.Sentence()

	return models.AuditEvent{
		Action:    "team_setting.updated",
		OldValues: &oldValues,
		NewValues: &newValues,
		Metadata:  &metadata,
		Reason:    &reason,
	}
}).For(Team, "team").For(User, "actor")
