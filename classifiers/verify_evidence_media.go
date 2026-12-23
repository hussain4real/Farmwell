package classifiers

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	medialibrary "github.com/spatie/laravel-medialibrary-go"
	"go.laravel.com/ai"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/enums"
	"app/models"
	"app/support"
)

var evidenceAuditLevels = []string{
	"Unusable: unreadable, corrupted, or completely unrelated image.",
	"Incomplete: partially legible or missing key proof details (date, amount, or subject).",
	"Acceptable: legible proof supporting the record with minor gaps.",
	"Audit-ready: crisp, clearly legible proof matching the record details.",
}

var evidenceAuditLabels = []string{"Unusable", "Incomplete", "Acceptable", "Audit-ready"}

// VerifyEvidenceMedia runs multimodal verification on an uploaded evidence image and writes ai_verification custom property.
func VerifyEvidenceMedia(ctx context.Context, media *medialibrary.Media) error {
	if media == nil {
		return nil
	}

	att, err := ImageAttachmentFor(ctx, *media)
	if err != nil || att == nil {
		return err
	}

	teamID, recordPayload, expense, err := serializeMediaSubject(ctx, *media)
	if err != nil {
		return err
	}

	var uploadedByID *int64
	if raw, ok := media.CustomProperty("uploaded_by_id"); ok {
		if id, valid := asInt64(raw); valid && id > 0 {
			uploadedByID = &id
		}
	}

	var caption any
	if raw, ok := media.CustomProperty("caption"); ok {
		caption = raw
	}

	pending := ai.ClassifyJSON(map[string]any{
		"media_id":   media.ID,
		"collection": media.CollectionName,
		"file_name":  media.FileName,
		"caption":    caption,
		"record":     recordPayload,
	}).
		Attach(*att).
		Boolean("is_legible", "Is the uploaded image crisp and legible enough for human reviewers to read text, numbers, or inspect the subject?").
		Boolean("is_relevant_proof", "Does this image look like genuine supporting operational or financial proof (e.g., receipt, transfer slip, milestone photo, or harvest/field photo) for the linked record?").
		Boolean("matches_record", "Do the visible details in the image (such as amount, date, vendor, or activity) align with the linked record metadata?").
		Score("audit_readiness", "Rate the audit-readiness quality of this uploaded evidence.", evidenceAuditLevels...)

	var categories []models.ExpenseCategory
	categoryByID := map[int64]models.ExpenseCategory{}
	askCategory := false
	if expense != nil && teamID != nil {
		categories, err = model.Query[models.ExpenseCategory]().
			WhereEq("team_id", *teamID).
			OrderBy("name").
			Get(ctx)
		if err != nil {
			return err
		}
		if len(categories) >= 2 {
			opts := make([]ai.ChoiceOption, 0, len(categories))
			for _, cat := range categories {
				categoryByID[cat.ID] = cat
				opts = append(opts, ai.Option(fmt.Sprintf("category_%d", cat.ID), cat.Name))
			}
			pending = pending.Choice("suggested_category_id", "Which workspace expense category best matches the receipt or proof image?", opts...)
			askCategory = true
		}
	}

	resp, err := Run(
		ctx,
		pending,
		enums.AiUsageFeatureEvidenceVerification,
		teamID,
		uploadedByID,
		"App\\Ai\\Classifiers\\VerifyEvidenceMedia",
		map[string]any{
			"media_id":     media.ID,
			"subject_type": media.OwnerType,
			"subject_id":   media.OwnerID,
		},
		0,
	)
	if err != nil || resp == nil {
		return err
	}

	isLegible := false
	if ans, err := resp.Result.Boolean("is_legible"); err == nil {
		isLegible = ans.IsTrueAbove(0.60)
	}
	isRelevantProof := false
	if ans, err := resp.Result.Boolean("is_relevant_proof"); err == nil {
		isRelevantProof = ans.IsTrueAbove(0.60)
	}
	matchesRecord := false
	if ans, err := resp.Result.Boolean("matches_record"); err == nil {
		matchesRecord = ans.IsTrueAbove(0.60)
	}

	readinessLevel := 1
	var readinessScore any
	if ans, err := resp.Result.Score("audit_readiness"); err == nil {
		readinessLevel = scoreLevel(ans, len(evidenceAuditLabels)-1)
		readinessScore = roundTo(ans.Score, 3)
	}
	readinessLabel := "Incomplete"
	if readinessLevel >= 0 && readinessLevel < len(evidenceAuditLabels) {
		readinessLabel = evidenceAuditLabels[readinessLevel]
	}

	var suggestedCategoryID *int64
	var suggestedCategoryName *string
	categoryMismatch := false
	if askCategory && expense != nil {
		if ans, err := resp.Result.Choice("suggested_category_id"); err == nil {
			if parsed, ok := parsePrefixedID(ans.Choice, "category_"); ok {
				if matched, exists := categoryByID[parsed]; exists {
					id := matched.ID
					name := matched.Name
					suggestedCategoryID = &id
					suggestedCategoryName = &name
					prob := ans.Probability
					if p, ok := ans.ProbabilityOf(ans.Choice); ok {
						prob = p
					}
					categoryMismatch = matched.ID != expense.ExpenseCategoryID && prob >= 0.70
				}
			}
		}
	}

	status := "verified"
	switch {
	case !isLegible || !isRelevantProof || readinessLevel == 0:
		status = "flagged"
	case !matchesRecord || categoryMismatch || readinessLevel <= 1:
		status = "needs_review"
	}

	media.SetCustomProperty("ai_verification", map[string]any{
		"status":                  status,
		"is_legible":              isLegible,
		"is_relevant_proof":       isRelevantProof,
		"matches_record":          matchesRecord,
		"audit_readiness_level":   readinessLevel,
		"audit_readiness_label":   readinessLabel,
		"audit_readiness_score":   readinessScore,
		"suggested_category_id":   suggestedCategoryID,
		"suggested_category_name": suggestedCategoryName,
		"category_mismatch":       categoryMismatch,
		"verified_at":             date.Now(ctx).UTC().Format(time.RFC3339),
	})

	lib := medialibrary.From(ctx)
	if lib == nil {
		return nil
	}
	return lib.Save(ctx, media)
}

func serializeMediaSubject(ctx context.Context, media medialibrary.Media) (*int64, map[string]any, *models.Expense, error) {
	ownerID, err := strconv.ParseInt(media.OwnerID, 10, 64)
	if err != nil || ownerID <= 0 {
		return nil, map[string]any{"type": media.OwnerType}, nil, nil
	}

	switch media.OwnerType {
	case model.MorphName[models.Expense](), "App\\Models\\Expense":
		expense, err := model.Query[models.Expense]().With("expense_category").WhereEq("id", ownerID).First(ctx)
		if err != nil {
			if _, missing := errors.AsType[*db.NotFoundError](err); missing {
				return nil, map[string]any{"type": "expense"}, nil, nil
			}
			return nil, nil, nil, err
		}
		catName := ""
		if expense.ExpenseCategory != nil {
			catName = expense.ExpenseCategory.Name
		}
		teamID := expense.TeamID
		return &teamID, map[string]any{
			"type":          "expense",
			"incurred_on":   expense.IncurredOn.String(),
			"vendor":        expense.Vendor,
			"description":   expense.Description,
			"amount":        support.ToDecimal(expense.AmountMinor),
			"currency":      expense.Currency,
			"category_id":   expense.ExpenseCategoryID,
			"category_name": catName,
		}, &expense, nil

	case model.MorphName[models.ExternalTransfer](), "App\\Models\\ExternalTransfer":
		transfer, err := model.Find[models.ExternalTransfer](ctx, ownerID)
		if err != nil {
			if _, missing := errors.AsType[*db.NotFoundError](err); missing {
				return nil, map[string]any{"type": "external_transfer"}, nil, nil
			}
			return nil, nil, nil, err
		}
		teamID := transfer.TeamID
		return &teamID, map[string]any{
			"type":           "external_transfer",
			"direction":      transfer.Direction,
			"transferred_on": transfer.TransferredOn.String(),
			"reference":      transfer.Reference,
			"counterparty":   transfer.CounterpartyName,
			"amount":         support.ToDecimal(transfer.AmountMinor),
			"currency":       transfer.Currency,
			"notes":          transfer.Notes,
		}, nil, nil

	case model.MorphName[models.FundingPhase](), "App\\Models\\FundingPhase":
		phase, err := model.Find[models.FundingPhase](ctx, ownerID)
		if err != nil {
			if _, missing := errors.AsType[*db.NotFoundError](err); missing {
				return nil, map[string]any{"type": "funding_phase"}, nil, nil
			}
			return nil, nil, nil, err
		}
		var expectedOn any
		if phase.ExpectedOn != nil {
			expectedOn = phase.ExpectedOn.String()
		}
		teamID := phase.TeamID
		return &teamID, map[string]any{
			"type":             "funding_phase",
			"name":             phase.Name,
			"milestone":        phase.Milestone,
			"requested_amount": support.ToDecimal(phase.RequestedAmountMinor),
			"currency":         phase.Currency,
			"expected_on":      expectedOn,
			"notes":            phase.Notes,
		}, nil, nil

	case model.MorphName[models.FarmActivity](), "App\\Models\\FarmActivity":
		activity, err := model.Find[models.FarmActivity](ctx, ownerID)
		if err != nil {
			if _, missing := errors.AsType[*db.NotFoundError](err); missing {
				return nil, map[string]any{"type": "farm_activity"}, nil, nil
			}
			return nil, nil, nil, err
		}
		teamID := activity.TeamID
		return &teamID, map[string]any{
			"type":          "farm_activity",
			"activity_date": activity.ActivityDate.String(),
			"activity_type": activity.ActivityType,
			"description":   activity.Description,
			"cost":          activity.Cost,
		}, nil, nil

	case model.MorphName[models.HarvestRecord](), "App\\Models\\HarvestRecord":
		harvest, err := model.Find[models.HarvestRecord](ctx, ownerID)
		if err != nil {
			if _, missing := errors.AsType[*db.NotFoundError](err); missing {
				return nil, map[string]any{"type": "harvest_record"}, nil, nil
			}
			return nil, nil, nil, err
		}
		teamID := harvest.TeamID
		return &teamID, map[string]any{
			"type":          "harvest_record",
			"harvested_on":  harvest.HarvestedOn.String(),
			"quantity":      harvest.Quantity.String(),
			"unit":          harvest.QuantityUnit,
			"quality_notes": harvest.QualityNotes,
			"notes":         harvest.Notes,
		}, nil, nil

	case "whatsapp_intake", "App\\Models\\WhatsappIntake":
		intake, err := model.Find[models.WhatsappIntake](ctx, ownerID)
		if err != nil {
			if _, missing := errors.AsType[*db.NotFoundError](err); missing {
				return nil, map[string]any{"type": "whatsapp_intake"}, nil, nil
			}
			return nil, nil, nil, err
		}
		var sourceDate any
		if intake.SourceDate != nil {
			sourceDate = intake.SourceDate.String()
		}
		teamID := intake.TeamID
		return &teamID, map[string]any{
			"type":           "whatsapp_intake",
			"source_date":    sourceDate,
			"source_sender":  intake.SourceSender,
			"source_message": intake.SourceMessage,
		}, nil, nil
	}

	kind := media.OwnerType
	if kind == "" {
		kind = "unknown"
	}
	return nil, map[string]any{"type": kind}, nil, nil
}

func asInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case int:
		return int64(n), true
	case int64:
		return n, true
	case float64:
		return int64(n), true
	case string:
		id, err := strconv.ParseInt(n, 10, 64)
		return id, err == nil
	default:
		return 0, false
	}
}
