package farmops

import (
	"context"
	"mime/multipart"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
	"go.laravel.com/web"

	"app/actions/audit"
	"app/enums"
	"app/models"
)

// RecordFarmActivityInput holds validated attributes for a field diary activity.
type RecordFarmActivityInput struct {
	FarmID              int64
	ProductionUnitID    *int64
	ProductionCycleID   *int64
	CommodityID         *int64
	ActivityDate        date.Date
	ActivityType        string
	Description         string
	InputsUsed          *string
	LabourUsed          *string
	Cost                *numeric.Decimal
	Remarks             *string
	NextActivity        *string
	Status              string
	InternalNotes       *string
	InvestorSafeSummary *string
	SourceType          string
	SourceReferenceID   *int64
	Evidence            []*multipart.FileHeader
	EvidenceUploads     []*web.Upload
	EvidenceCaption     *string
	EvidenceVisibility  string
}

// RecordFarmActivity records a diary activity with optional private/investor-visible evidence and an audit event.
func RecordFarmActivity(ctx context.Context, team models.Team, actor models.User, input RecordFarmActivityInput) (models.FarmActivity, error) {
	if err := ValidateEvidenceFiles(input.Evidence, EvidenceAllowedExtensions); err != nil {
		return models.FarmActivity{}, err
	}
	if err := ValidateWebUploads(input.EvidenceUploads, EvidenceAllowedExtensions); err != nil {
		return models.FarmActivity{}, err
	}

	status := strings.TrimSpace(input.Status)
	if status == "" {
		status = enums.FarmActivityStatusPlanned.String()
	}
	sourceType := strings.TrimSpace(input.SourceType)
	if sourceType == "" {
		sourceType = "manual"
	}
	visibility := strings.TrimSpace(input.EvidenceVisibility)
	if visibility == "" {
		visibility = "private"
	}

	var activity models.FarmActivity
	err := db.Transaction(ctx, func(txCtx context.Context) error {
		if err := requireFarmInTeam(txCtx, team.ID, input.FarmID); err != nil {
			return err
		}
		if err := requireOptionalUnitInFarm(txCtx, team.ID, input.FarmID, int64PtrVal(input.ProductionUnitID), "production_unit_id"); err != nil {
			return err
		}
		if err := requireOptionalCycleInFarm(txCtx, team.ID, input.FarmID, int64PtrVal(input.ProductionCycleID), "production_cycle_id"); err != nil {
			return err
		}
		if err := requireOptionalCommodityInTeam(txCtx, team.ID, int64PtrVal(input.CommodityID), "commodity_id"); err != nil {
			return err
		}

		activity = models.FarmActivity{
			TeamID:              team.ID,
			FarmID:              input.FarmID,
			ProductionUnitID:    int64PtrVal(input.ProductionUnitID),
			ProductionCycleID:   int64PtrVal(input.ProductionCycleID),
			CommodityID:         int64PtrVal(input.CommodityID),
			RecordedByID:        &actor.ID,
			ActivityDate:        input.ActivityDate,
			ActivityType:        strings.TrimSpace(input.ActivityType),
			Description:         strings.TrimSpace(input.Description),
			InputsUsed:          strPtrOrNil(input.InputsUsed),
			LabourUsed:          strPtrOrNil(input.LabourUsed),
			Cost:                input.Cost,
			Remarks:             strPtrOrNil(input.Remarks),
			NextActivity:        strPtrOrNil(input.NextActivity),
			Status:              status,
			InternalNotes:       strPtrOrNil(input.InternalNotes),
			InvestorSafeSummary: strPtrOrNil(input.InvestorSafeSummary),
			SourceType:          sourceType,
			SourceReferenceID:   int64PtrVal(input.SourceReferenceID),
		}
		if err := model.Create(txCtx, &activity); err != nil {
			return err
		}

		attached, err := AttachEvidence(
			txCtx,
			&activity,
			models.FarmActivityEvidenceCollection,
			input.Evidence,
			&actor,
			input.EvidenceCaption,
			visibility,
			&activity.ActivityDate,
		)
		if err != nil {
			return err
		}
		attachedWeb, err := AttachWebUploads(
			txCtx,
			&activity,
			models.FarmActivityEvidenceCollection,
			input.EvidenceUploads,
			&actor,
			input.EvidenceCaption,
			visibility,
			&activity.ActivityDate,
		)
		if err != nil {
			return err
		}
		attached += attachedWeb

		subjectType, subjectID := audit.SubjectRef("farm_activity", activity.ID)
		_, err = audit.Record(txCtx, audit.Input{
			TeamID:      &team.ID,
			ActorID:     &actor.ID,
			Action:      "farm_activity.recorded",
			SubjectType: subjectType,
			SubjectID:   subjectID,
			NewValues: map[string]any{
				"farm_id":             activity.FarmID,
				"production_unit_id":  activity.ProductionUnitID,
				"production_cycle_id": activity.ProductionCycleID,
				"commodity_id":        activity.CommodityID,
				"activity_date":       activity.ActivityDate.String(),
				"activity_type":       activity.ActivityType,
				"cost":                decimalStringPtr(activity.Cost),
				"next_activity":       activity.NextActivity,
				"status":              activity.Status,
				"evidence_count":      attached,
			},
		})
		return err
	})
	if err != nil {
		return models.FarmActivity{}, err
	}

	return activity, nil
}
