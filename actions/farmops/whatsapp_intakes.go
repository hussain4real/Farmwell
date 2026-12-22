package farmops

import (
	"context"
	"mime/multipart"
	"strings"

	medialibrary "github.com/spatie/laravel-medialibrary-go"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
	"go.laravel.com/web"

	"app/actions/audit"
	"app/enums"
	"app/models"
)

// CreateWhatsappIntakeInput holds validated attributes for staging a WhatsApp intake.
type CreateWhatsappIntakeInput struct {
	FarmID                        *int64
	ProductionUnitID              *int64
	ProductionCycleID             *int64
	CommodityID                   *int64
	SourceMessage                 string
	SourceSender                  *string
	SourceDate                    *date.Date
	NormalizedActivityDate        *date.Date
	NormalizedActivityType        *string
	NormalizedDescription         *string
	NormalizedCost                *numeric.Decimal
	NormalizedNextActivity        *string
	NormalizedInvestorSafeSummary *string
	Evidence                      []*multipart.FileHeader
	EvidenceUploads               []*web.Upload
	EvidenceCaption               *string
}

// ConvertWhatsappIntakeInput holds validated normalized fields when converting an intake into a diary activity.
type ConvertWhatsappIntakeInput struct {
	FarmID              int64
	ProductionUnitID    *int64
	ProductionCycleID   *int64
	CommodityID         *int64
	ActivityDate        date.Date
	ActivityType        string
	Description         string
	Cost                *numeric.Decimal
	NextActivity        *string
	InvestorSafeSummary *string
	Status              string
}

// CreateWhatsappIntake stores a pending WhatsApp intake record, attaches private evidence,
// audits creation, and fires OnWhatsappIntakeCreated after commit.
func CreateWhatsappIntake(ctx context.Context, team models.Team, actor models.User, input CreateWhatsappIntakeInput) (models.WhatsappIntake, error) {
	if err := ValidateEvidenceFiles(input.Evidence, EvidenceAllowedExtensions); err != nil {
		return models.WhatsappIntake{}, err
	}
	if err := ValidateWebUploads(input.EvidenceUploads, EvidenceAllowedExtensions); err != nil {
		return models.WhatsappIntake{}, err
	}

	var intake models.WhatsappIntake
	err := db.Transaction(ctx, func(txCtx context.Context) error {
		intake = models.WhatsappIntake{
			TeamID:                        team.ID,
			FarmID:                        int64PtrVal(input.FarmID),
			ProductionUnitID:              int64PtrVal(input.ProductionUnitID),
			ProductionCycleID:             int64PtrVal(input.ProductionCycleID),
			CommodityID:                   int64PtrVal(input.CommodityID),
			ImportedByID:                  &actor.ID,
			SourceMessage:                 strings.TrimSpace(input.SourceMessage),
			SourceSender:                  strPtrOrNil(input.SourceSender),
			SourceDate:                    input.SourceDate,
			NormalizedActivityDate:        input.NormalizedActivityDate,
			NormalizedActivityType:        strPtrOrNil(input.NormalizedActivityType),
			NormalizedDescription:         strPtrOrNil(input.NormalizedDescription),
			NormalizedCost:                input.NormalizedCost,
			NormalizedNextActivity:        strPtrOrNil(input.NormalizedNextActivity),
			NormalizedInvestorSafeSummary: strPtrOrNil(input.NormalizedInvestorSafeSummary),
			ReviewStatus:                  enums.WhatsappIntakeStatusPending.String(),
		}
		if err := model.Create(txCtx, &intake); err != nil {
			return err
		}

		attached, err := AttachEvidence(
			txCtx,
			&intake,
			models.WhatsappIntakeEvidenceCollection,
			input.Evidence,
			&actor,
			input.EvidenceCaption,
			"private",
			intake.SourceDate,
		)
		if err != nil {
			return err
		}
		attachedWeb, err := AttachWebUploads(
			txCtx,
			&intake,
			models.WhatsappIntakeEvidenceCollection,
			input.EvidenceUploads,
			&actor,
			input.EvidenceCaption,
			"private",
			intake.SourceDate,
		)
		if err != nil {
			return err
		}
		attached += attachedWeb

		subjectType, subjectID := audit.SubjectRef("whatsapp_intake", intake.ID)
		if _, err := audit.Record(txCtx, audit.Input{
			TeamID:      &team.ID,
			ActorID:     &actor.ID,
			Action:      "whatsapp_intake.created",
			SubjectType: subjectType,
			SubjectID:   subjectID,
			NewValues: map[string]any{
				"farm_id":        intake.FarmID,
				"source_sender":  intake.SourceSender,
				"source_date":    datePtrString(intake.SourceDate),
				"review_status":  intake.ReviewStatus,
				"evidence_count": attached,
			},
		}); err != nil {
			return err
		}

		if OnWhatsappIntakeCreated != nil {
			intakeID := intake.ID
			hook := OnWhatsappIntakeCreated
			if err := db.AfterCommit(txCtx, func(commitCtx context.Context) error {
				return hook(commitCtx, intakeID)
			}); err != nil {
				return err
			}
		}

		return nil
	})
	if err != nil {
		return models.WhatsappIntake{}, err
	}

	return intake, nil
}

// ConvertWhatsappIntake atomically converts a pending intake into a farm activity, copies its private evidence,
// marks it converted, and records an audit event.
func ConvertWhatsappIntake(ctx context.Context, team models.Team, intake models.WhatsappIntake, reviewer models.User, input ConvertWhatsappIntakeInput) (models.FarmActivity, error) {
	if intake.TeamID != team.ID {
		return models.FarmActivity{}, &db.NotFoundError{Table: "whatsapp_intakes"}
	}

	var activity models.FarmActivity
	err := db.Transaction(ctx, func(txCtx context.Context) error {
		locked, err := model.Query[models.WhatsappIntake]().
			WhereEq("team_id", team.ID).
			WhereEq("id", intake.ID).
			LockForUpdate().
			First(txCtx)
		if err != nil {
			return err
		}

		if locked.ReviewStatus != enums.WhatsappIntakeStatusPending.String() {
			return newValidationError("whatsapp_intake", "This WhatsApp intake has already been reviewed.")
		}

		activity, err = RecordFarmActivity(txCtx, team, reviewer, RecordFarmActivityInput{
			FarmID:              input.FarmID,
			ProductionUnitID:    input.ProductionUnitID,
			ProductionCycleID:   input.ProductionCycleID,
			CommodityID:         input.CommodityID,
			ActivityDate:        input.ActivityDate,
			ActivityType:        input.ActivityType,
			Description:         input.Description,
			Cost:                input.Cost,
			NextActivity:        input.NextActivity,
			Status:              input.Status,
			InvestorSafeSummary: input.InvestorSafeSummary,
			SourceType:          "whatsapp_intake",
			SourceReferenceID:   &locked.ID,
		})
		if err != nil {
			return err
		}

		lib := medialibrary.From(txCtx)
		if lib != nil {
			intakeOwner, err := medialibrary.OwnerOf(&locked)
			if err != nil {
				return err
			}
			activityOwner, err := medialibrary.OwnerOf(&activity)
			if err != nil {
				return err
			}
			mediaItems, err := lib.GetMedia(txCtx, intakeOwner, models.WhatsappIntakeEvidenceCollection)
			if err != nil {
				return err
			}
			for _, m := range mediaItems {
				if _, err := lib.Copy(txCtx, m.ID, activityOwner, models.FarmActivityEvidenceCollection, PrivateEvidenceDisk); err != nil {
					return err
				}
			}
		}

		now := date.Now(txCtx).UTC()
		if err := model.Update(txCtx, &locked, db.Values{
			"farm_id":                          input.FarmID,
			"production_unit_id":               int64PtrVal(input.ProductionUnitID),
			"production_cycle_id":              int64PtrVal(input.ProductionCycleID),
			"commodity_id":                     int64PtrVal(input.CommodityID),
			"normalized_activity_date":         input.ActivityDate,
			"normalized_activity_type":         strings.TrimSpace(input.ActivityType),
			"normalized_description":           strings.TrimSpace(input.Description),
			"normalized_cost":                  input.Cost,
			"normalized_next_activity":         strPtrOrNil(input.NextActivity),
			"normalized_investor_safe_summary": strPtrOrNil(input.InvestorSafeSummary),
			"review_status":                    enums.WhatsappIntakeStatusConverted.String(),
			"reviewer_id":                      reviewer.ID,
			"reviewed_at":                      now,
			"converted_activity_id":            activity.ID,
			"rejection_reason":                 nil,
		}); err != nil {
			return err
		}

		subjectType, subjectID := audit.SubjectRef("whatsapp_intake", locked.ID)
		_, err = audit.Record(txCtx, audit.Input{
			TeamID:      &team.ID,
			ActorID:     &reviewer.ID,
			Action:      "whatsapp_intake.converted",
			SubjectType: subjectType,
			SubjectID:   subjectID,
			NewValues: map[string]any{
				"converted_activity_id": activity.ID,
				"review_status":         enums.WhatsappIntakeStatusConverted.String(),
			},
		})
		return err
	})
	if err != nil {
		return models.FarmActivity{}, err
	}

	return activity, nil
}

// RejectWhatsappIntake marks a pending WhatsApp intake as rejected with a reason and records an audit event.
func RejectWhatsappIntake(ctx context.Context, team models.Team, intake models.WhatsappIntake, reviewer models.User, reason string) (models.WhatsappIntake, error) {
	if intake.TeamID != team.ID {
		return models.WhatsappIntake{}, &db.NotFoundError{Table: "whatsapp_intakes"}
	}

	cleanReason := strings.TrimSpace(reason)

	var updated models.WhatsappIntake
	err := db.Transaction(ctx, func(txCtx context.Context) error {
		locked, err := model.Query[models.WhatsappIntake]().
			WhereEq("team_id", team.ID).
			WhereEq("id", intake.ID).
			LockForUpdate().
			First(txCtx)
		if err != nil {
			return err
		}

		if locked.ReviewStatus != enums.WhatsappIntakeStatusPending.String() {
			return newValidationError("whatsapp_intake", "This WhatsApp intake has already been reviewed.")
		}

		now := date.Now(txCtx).UTC()
		if err := model.Update(txCtx, &locked, db.Values{
			"review_status":    enums.WhatsappIntakeStatusRejected.String(),
			"reviewer_id":      reviewer.ID,
			"reviewed_at":      now,
			"rejection_reason": cleanReason,
		}); err != nil {
			return err
		}

		updated, err = model.Find[models.WhatsappIntake](txCtx, locked.ID)
		if err != nil {
			return err
		}

		subjectType, subjectID := audit.SubjectRef("whatsapp_intake", updated.ID)
		_, err = audit.Record(txCtx, audit.Input{
			TeamID:      &team.ID,
			ActorID:     &reviewer.ID,
			Action:      "whatsapp_intake.rejected",
			SubjectType: subjectType,
			SubjectID:   subjectID,
			NewValues: map[string]any{
				"review_status":    updated.ReviewStatus,
				"reviewer_id":      updated.ReviewerID,
				"reviewed_at":      updated.ReviewedAt,
				"rejection_reason": updated.RejectionReason,
			},
			Reason: &cleanReason,
		})
		return err
	})
	if err != nil {
		return models.WhatsappIntake{}, err
	}

	return updated, nil
}
