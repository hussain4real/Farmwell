package farmops

import (
	"context"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/actions/audit"
	"app/models"
)

// CreateFarmInput holds validated attributes for creating a team farm.
type CreateFarmInput struct {
	Name               string
	FarmType           string
	Location           *string
	Status             string
	RegistrationNumber *string
	ContactName        *string
	ContactPhone       *string
	Description        *string
}

// UpdateFarmInput holds validated attributes for updating an existing team farm.
type UpdateFarmInput struct {
	Name               string
	FarmType           string
	Location           *string
	Status             string
	RegistrationNumber *string
	ContactName        *string
	ContactPhone       *string
	Description        *string
}

// CreateFarm persists a team-scoped farm and records an audit event.
func CreateFarm(ctx context.Context, team models.Team, actor models.User, input CreateFarmInput) (models.Farm, error) {
	status := strings.TrimSpace(input.Status)
	if status == "" {
		status = "active"
	}

	var farm models.Farm
	err := db.Transaction(ctx, func(txCtx context.Context) error {
		farm = models.Farm{
			TeamID:             team.ID,
			Name:               strings.TrimSpace(input.Name),
			FarmType:           input.FarmType,
			Location:           strPtrOrNil(input.Location),
			Status:             status,
			RegistrationNumber: strPtrOrNil(input.RegistrationNumber),
			ContactName:        strPtrOrNil(input.ContactName),
			ContactPhone:       strPtrOrNil(input.ContactPhone),
			Description:        strPtrOrNil(input.Description),
		}
		if err := model.Create(txCtx, &farm); err != nil {
			return err
		}

		subjectType, subjectID := audit.SubjectRef("farm", farm.ID)
		_, err := audit.Record(txCtx, audit.Input{
			TeamID:      &team.ID,
			ActorID:     &actor.ID,
			Action:      "farm.created",
			SubjectType: subjectType,
			SubjectID:   subjectID,
			NewValues: map[string]any{
				"name":      farm.Name,
				"farm_type": farm.FarmType,
				"location":  farm.Location,
				"status":    farm.Status,
			},
		})
		return err
	})
	if err != nil {
		return models.Farm{}, err
	}

	return farm, nil
}

// UpdateFarm updates a team-scoped farm and records before/after audit values.
func UpdateFarm(ctx context.Context, team models.Team, farm models.Farm, actor models.User, input UpdateFarmInput) (models.Farm, error) {
	if farm.TeamID != team.ID {
		return models.Farm{}, &db.NotFoundError{Table: "farms"}
	}

	var updated models.Farm
	err := db.Transaction(ctx, func(txCtx context.Context) error {
		locked, err := model.Query[models.Farm]().
			WhereEq("team_id", team.ID).
			WhereEq("id", farm.ID).
			LockForUpdate().
			First(txCtx)
		if err != nil {
			return err
		}

		oldValues := map[string]any{
			"name":          locked.Name,
			"farm_type":     locked.FarmType,
			"location":      locked.Location,
			"status":        locked.Status,
			"contact_name":  locked.ContactName,
			"contact_phone": locked.ContactPhone,
		}

		updates := db.Values{
			"name":                strings.TrimSpace(input.Name),
			"farm_type":           input.FarmType,
			"location":            strPtrOrNil(input.Location),
			"status":              strings.TrimSpace(input.Status),
			"registration_number": strPtrOrNil(input.RegistrationNumber),
			"contact_name":        strPtrOrNil(input.ContactName),
			"contact_phone":       strPtrOrNil(input.ContactPhone),
			"description":         strPtrOrNil(input.Description),
		}
		if err := model.Update(txCtx, &locked, updates); err != nil {
			return err
		}

		updated, err = model.Find[models.Farm](txCtx, locked.ID)
		if err != nil {
			return err
		}

		subjectType, subjectID := audit.SubjectRef("farm", updated.ID)
		_, err = audit.Record(txCtx, audit.Input{
			TeamID:      &team.ID,
			ActorID:     &actor.ID,
			Action:      "farm.updated",
			SubjectType: subjectType,
			SubjectID:   subjectID,
			OldValues:   oldValues,
			NewValues: map[string]any{
				"name":          updated.Name,
				"farm_type":     updated.FarmType,
				"location":      updated.Location,
				"status":        updated.Status,
				"contact_name":  updated.ContactName,
				"contact_phone": updated.ContactPhone,
			},
		})
		return err
	})
	if err != nil {
		return models.Farm{}, err
	}

	return updated, nil
}
