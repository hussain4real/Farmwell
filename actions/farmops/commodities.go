package farmops

import (
	"context"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/actions/audit"
	"app/models"
)

// CreateCommodityInput holds validated attributes for creating a team commodity.
type CreateCommodityInput struct {
	Name            string
	FarmType        string
	MeasurementUnit *string
	Notes           *string
}

// CreateCommodity persists a team-scoped commodity and records an audit event.
func CreateCommodity(ctx context.Context, team models.Team, actor models.User, input CreateCommodityInput) (models.Commodity, error) {
	var commodity models.Commodity

	err := db.Transaction(ctx, func(txCtx context.Context) error {
		commodity = models.Commodity{
			TeamID:          team.ID,
			Name:            strings.TrimSpace(input.Name),
			FarmType:        input.FarmType,
			MeasurementUnit: strPtrOrNil(input.MeasurementUnit),
			Notes:           strPtrOrNil(input.Notes),
		}
		if err := model.Create(txCtx, &commodity); err != nil {
			return err
		}

		subjectType, subjectID := audit.SubjectRef("commodity", commodity.ID)
		_, err := audit.Record(txCtx, audit.Input{
			TeamID:      &team.ID,
			ActorID:     &actor.ID,
			Action:      "commodity.created",
			SubjectType: subjectType,
			SubjectID:   subjectID,
			NewValues: map[string]any{
				"name":             commodity.Name,
				"farm_type":        commodity.FarmType,
				"measurement_unit": commodity.MeasurementUnit,
			},
		})
		return err
	})
	if err != nil {
		return models.Commodity{}, err
	}

	return commodity, nil
}
