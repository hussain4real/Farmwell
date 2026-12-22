package factories

import (
	"time"

	"go.laravel.com/date"
	"go.laravel.com/factory"

	"app/models"
)

// ReportArtifact creates a ready investor statement report artifact.
var ReportArtifact = factory.New(func(fake *factory.Faker) models.ReportArtifact {
	now := fake.Now()

	return models.ReportArtifact{
		FarmID:      1,
		Type:        "investor_statement",
		PeriodStart: date.Of(now.Add(-30 * 24 * time.Hour)),
		PeriodEnd:   date.Of(now),
		Document:    "",
		Status:      "ready",
		GeneratedAt: new(now),
	}
}).For(Team, "team").For(User, "generated_by")
