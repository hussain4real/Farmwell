package investors

import (
	"context"
	"mime/multipart"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions/audit"
	"app/actions/media"
	"app/actions/teams"
	"app/enums"
	"app/models"
)

// CreateAgreementInput holds validated attributes for creating an InvestorAgreement.
type CreateAgreementInput struct {
	InvestorID                    int64
	FarmID                        int64
	ProductionCycleID             *int64
	Title                         string
	Status                        enums.InvestorAgreementStatus
	Currency                      string
	AmountCommittedMinor          int64
	AmountFundedMinor             int64
	CapitalRecoveryRule           enums.CapitalRecoveryRule
	InvestorProfitSharePercentage int64
	FarmProfitSharePercentage     int64
	FundingModel                  *string
	RoleResponsibilities          *string
	PublicNotes                   *string
	InternalNotes                 *string
	StartsOn                      *date.Date
	EndsOn                        *date.Date
	SignedAt                      *time.Time
	DocumentUpload                *web.Upload
}

// UpdateAgreementInput holds validated attributes for updating an InvestorAgreement.
type UpdateAgreementInput struct {
	ProductionCycleID             *int64
	Title                         string
	Status                        enums.InvestorAgreementStatus
	Currency                      string
	AmountCommittedMinor          int64
	UpdateAmountFunded            bool
	AmountFundedMinor             int64
	CapitalRecoveryRule           enums.CapitalRecoveryRule
	InvestorProfitSharePercentage int64
	FarmProfitSharePercentage     int64
	FundingModel                  *string
	RoleResponsibilities          *string
	PublicNotes                   *string
	InternalNotes                 *string
	StartsOn                      *date.Date
	EndsOn                        *date.Date
	SignedAt                      *time.Time
}

// CreateInvestorAgreement mirrors App\Actions\Investors\CreateInvestorAgreement.
func CreateInvestorAgreement(
	ctx context.Context,
	team models.Team,
	actor models.User,
	input CreateAgreementInput,
	document *multipart.FileHeader,
	caption *string,
) (models.InvestorAgreement, error) {
	plan, err := teams.ResolveWorkspacePlan(ctx, &models.Team{ID: team.ID})
	if err != nil {
		return models.InvestorAgreement{}, err
	}
	if !plan.AllowsInvestorMode() {
		return models.InvestorAgreement{}, ErrForbidden
	}

	if document != nil {
		if err := media.ValidateAgreementDocument("agreement_document", document); err != nil {
			var vErr *media.ValidationError
			if errorsAs(err, &vErr) {
				return models.InvestorAgreement{}, NewValidationError(vErr.Field, vErr.Message)
			}
			return models.InvestorAgreement{}, err
		}
	}
	if input.DocumentUpload != nil {
		if err := media.ValidateAgreementWebUpload("agreement_document", input.DocumentUpload); err != nil {
			var vErr *media.ValidationError
			if errorsAs(err, &vErr) {
				return models.InvestorAgreement{}, NewValidationError(vErr.Field, vErr.Message)
			}
			return models.InvestorAgreement{}, err
		}
	}

	hasDocument := document != nil || input.DocumentUpload != nil
	status := input.Status
	if !status.Valid() {
		status = enums.InvestorAgreementStatusActive
	}
	rule := input.CapitalRecoveryRule
	if !rule.Valid() {
		rule = enums.CapitalRecoveryRuleCapitalFirst
	}

	var result models.InvestorAgreement
	err = db.Transaction(ctx, func(txCtx context.Context) error {
		txPlan, err := teams.ResolveWorkspacePlan(txCtx, &models.Team{ID: team.ID})
		if err != nil {
			return err
		}
		if !txPlan.AllowsInvestorMode() {
			return ErrForbidden
		}

		investorExists, err := db.Table("team_members").
			WhereEq("team_id", team.ID).
			WhereEq("user_id", input.InvestorID).
			WhereEq("role", enums.TeamRoleInvestor.String()).
			Exists(txCtx)
		if err != nil {
			return err
		}
		if !investorExists {
			return NewValidationError("investor_id", "The selected investor must be an investor member of this workspace.")
		}
		if input.FarmID <= 0 {
			return NewValidationError("farm_id", "The selected farm is invalid.")
		}
		if ok, err := db.Table("farms").WhereEq("team_id", team.ID).WhereEq("id", input.FarmID).Exists(txCtx); err != nil {
			return err
		} else if !ok {
			return NewValidationError("farm_id", "The selected farm is invalid.")
		}
		if input.ProductionCycleID != nil {
			if *input.ProductionCycleID <= 0 {
				return NewValidationError("production_cycle_id", "The selected production cycle is invalid.")
			}
			if ok, err := db.Table("production_cycles").WhereEq("team_id", team.ID).WhereEq("farm_id", input.FarmID).WhereEq("id", *input.ProductionCycleID).Exists(txCtx); err != nil {
				return err
			} else if !ok {
				return NewValidationError("production_cycle_id", "The selected production cycle is invalid.")
			}
		}

		actorID := actor.ID
		agreement := models.InvestorAgreement{
			TeamID:                        team.ID,
			InvestorID:                    input.InvestorID,
			FarmID:                        input.FarmID,
			ProductionCycleID:             input.ProductionCycleID,
			CreatedByID:                   &actorID,
			Title:                         input.Title,
			Status:                        status.String(),
			Currency:                      input.Currency,
			AmountCommittedMinor:          input.AmountCommittedMinor,
			AmountFundedMinor:             input.AmountFundedMinor,
			CapitalRecoveryRule:           rule.String(),
			InvestorProfitSharePercentage: input.InvestorProfitSharePercentage,
			FarmProfitSharePercentage:     input.FarmProfitSharePercentage,
			FundingModel:                  input.FundingModel,
			RoleResponsibilities:          input.RoleResponsibilities,
			PublicNotes:                   input.PublicNotes,
			InternalNotes:                 input.InternalNotes,
			StartsOn:                      input.StartsOn,
			EndsOn:                        input.EndsOn,
			SignedAt:                      cloneTimePtr(input.SignedAt),
		}
		if err := model.Create(txCtx, &agreement); err != nil {
			return err
		}

		if _, _, err := model.UpdateOrCreate[models.TeamSetting](
			txCtx,
			db.Values{
				"team_id":       team.ID,
				"setting_group": teams.InvestorModeSettingGroup,
				"setting_key":   teams.InvestorModeSettingKey,
			},
			db.Values{
				"value":      db.NewJSON(map[string]any{"enabled": true}),
				"updated_by": actorID,
			},
		); err != nil {
			return err
		}

		if document != nil {
			actorCopy := actor
			if _, err := media.AttachAgreementDocument(txCtx, &agreement, document, &actorCopy, caption); err != nil {
				return err
			}
		} else if input.DocumentUpload != nil {
			actorCopy := actor
			if _, err := media.AttachAgreementWebUpload(txCtx, &agreement, input.DocumentUpload, &actorCopy, caption); err != nil {
				return err
			}
		}

		teamID := team.ID
		subjectType, subjectID := audit.SubjectRef(model.MorphName[models.InvestorAgreement](), agreement.ID)
		if _, err := audit.Record(txCtx, audit.Input{
			TeamID:      &teamID,
			ActorID:     &actorID,
			Action:      "investor_agreement.created",
			SubjectType: subjectType,
			SubjectID:   subjectID,
			NewValues: map[string]any{
				"investor_id":            agreement.InvestorID,
				"farm_id":                agreement.FarmID,
				"production_cycle_id":    agreement.ProductionCycleID,
				"amount_committed_minor": agreement.AmountCommittedMinor,
				"amount_funded_minor":    agreement.AmountFundedMinor,
				"currency":               agreement.Currency,
				"status":                 agreement.Status,
			},
		}); err != nil {
			return err
		}

		if hasDocument {
			if _, err := audit.Record(txCtx, audit.Input{
				TeamID:      &teamID,
				ActorID:     &actorID,
				Action:      "investor_agreement_document.attached",
				SubjectType: subjectType,
				SubjectID:   subjectID,
				NewValues:   map[string]any{"document_count": 1},
			}); err != nil {
				return err
			}
		}

		result = agreement
		return nil
	})
	if err != nil {
		return models.InvestorAgreement{}, err
	}

	return result, nil
}

// UpdateInvestorAgreement mirrors App\Actions\Investors\UpdateInvestorAgreement.
func UpdateInvestorAgreement(
	ctx context.Context,
	team models.Team,
	agreementID int64,
	actor models.User,
	input UpdateAgreementInput,
) (models.InvestorAgreement, error) {
	var result models.InvestorAgreement

	err := db.Transaction(ctx, func(txCtx context.Context) error {
		agreement, err := model.Query[models.InvestorAgreement]().
			WhereEq("team_id", team.ID).
			WhereEq("id", agreementID).
			LockForUpdate().
			First(txCtx)
		if err != nil {
			if isNotFound(err) {
				return ErrNotFound
			}
			return err
		}
		if input.ProductionCycleID != nil {
			if *input.ProductionCycleID <= 0 {
				return NewValidationError("production_cycle_id", "The selected production cycle is invalid.")
			}
			if ok, err := db.Table("production_cycles").WhereEq("team_id", team.ID).WhereEq("farm_id", agreement.FarmID).WhereEq("id", *input.ProductionCycleID).Exists(txCtx); err != nil {
				return err
			} else if !ok {
				return NewValidationError("production_cycle_id", "The selected production cycle is invalid.")
			}
		}

		oldValues := agreementAuditValues(agreement)
		fundedMinor := agreement.AmountFundedMinor
		if input.UpdateAmountFunded {
			fundedMinor = input.AmountFundedMinor
		}

		values := db.Values{
			"production_cycle_id":              input.ProductionCycleID,
			"title":                            input.Title,
			"status":                           input.Status.String(),
			"currency":                         input.Currency,
			"amount_committed_minor":           input.AmountCommittedMinor,
			"amount_funded_minor":              fundedMinor,
			"capital_recovery_rule":            input.CapitalRecoveryRule.String(),
			"investor_profit_share_percentage": input.InvestorProfitSharePercentage,
			"farm_profit_share_percentage":     input.FarmProfitSharePercentage,
			"funding_model":                    input.FundingModel,
			"role_responsibilities":            input.RoleResponsibilities,
			"public_notes":                     input.PublicNotes,
			"internal_notes":                   input.InternalNotes,
			"starts_on":                        input.StartsOn,
			"ends_on":                          input.EndsOn,
			"signed_at":                        cloneTimePtr(input.SignedAt),
		}
		if err := model.Update(txCtx, &agreement, values); err != nil {
			return err
		}

		agreement.ProductionCycleID = input.ProductionCycleID
		agreement.Title = input.Title
		agreement.Status = input.Status.String()
		agreement.Currency = input.Currency
		agreement.AmountCommittedMinor = input.AmountCommittedMinor
		agreement.AmountFundedMinor = fundedMinor
		agreement.CapitalRecoveryRule = input.CapitalRecoveryRule.String()
		agreement.InvestorProfitSharePercentage = input.InvestorProfitSharePercentage
		agreement.FarmProfitSharePercentage = input.FarmProfitSharePercentage
		agreement.FundingModel = input.FundingModel
		agreement.RoleResponsibilities = input.RoleResponsibilities
		agreement.PublicNotes = input.PublicNotes
		agreement.InternalNotes = input.InternalNotes
		agreement.StartsOn = input.StartsOn
		agreement.EndsOn = input.EndsOn
		agreement.SignedAt = cloneTimePtr(input.SignedAt)

		teamID := team.ID
		actorID := actor.ID
		subjectType, subjectID := audit.SubjectRef(model.MorphName[models.InvestorAgreement](), agreement.ID)
		if _, err := audit.Record(txCtx, audit.Input{
			TeamID:      &teamID,
			ActorID:     &actorID,
			Action:      "investor_agreement.updated",
			SubjectType: subjectType,
			SubjectID:   subjectID,
			OldValues:   oldValues,
			NewValues:   agreementAuditValues(agreement),
		}); err != nil {
			return err
		}

		result = agreement
		return nil
	})
	if err != nil {
		return models.InvestorAgreement{}, err
	}

	return result, nil
}

// AttachInvestorAgreementDocument mirrors App\Actions\Investors\AttachInvestorAgreementDocument.
func AttachInvestorAgreementDocument(
	ctx context.Context,
	team models.Team,
	agreement models.InvestorAgreement,
	actor models.User,
	document *multipart.FileHeader,
	caption *string,
) (models.InvestorAgreement, error) {
	if agreement.TeamID != team.ID {
		return models.InvestorAgreement{}, ErrNotFound
	}

	if _, err := media.AttachAgreementDocument(ctx, &agreement, document, &actor, caption); err != nil {
		var vErr *media.ValidationError
		if errorsAs(err, &vErr) {
			return models.InvestorAgreement{}, NewValidationError(vErr.Field, vErr.Message)
		}
		return models.InvestorAgreement{}, err
	}

	return recordAgreementDocumentAudit(ctx, team, agreement, actor)
}

// AttachInvestorAgreementWebUpload attaches a *web.Upload agreement document and records an audit event.
func AttachInvestorAgreementWebUpload(
	ctx context.Context,
	team models.Team,
	agreement models.InvestorAgreement,
	actor models.User,
	document *web.Upload,
	caption *string,
) (models.InvestorAgreement, error) {
	if agreement.TeamID != team.ID {
		return models.InvestorAgreement{}, ErrNotFound
	}

	if _, err := media.AttachAgreementWebUpload(ctx, &agreement, document, &actor, caption); err != nil {
		var vErr *media.ValidationError
		if errorsAs(err, &vErr) {
			return models.InvestorAgreement{}, NewValidationError(vErr.Field, vErr.Message)
		}
		return models.InvestorAgreement{}, err
	}

	return recordAgreementDocumentAudit(ctx, team, agreement, actor)
}

func recordAgreementDocumentAudit(ctx context.Context, team models.Team, agreement models.InvestorAgreement, actor models.User) (models.InvestorAgreement, error) {
	teamID := team.ID
	actorID := actor.ID
	subjectType, subjectID := audit.SubjectRef(model.MorphName[models.InvestorAgreement](), agreement.ID)
	if _, err := audit.Record(ctx, audit.Input{
		TeamID:      &teamID,
		ActorID:     &actorID,
		Action:      "investor_agreement_document.attached",
		SubjectType: subjectType,
		SubjectID:   subjectID,
		NewValues:   map[string]any{"document_count": 1},
	}); err != nil {
		return models.InvestorAgreement{}, err
	}
	return agreement, nil
}

func agreementAuditValues(a models.InvestorAgreement) map[string]any {
	var startsOn, endsOn *string
	if a.StartsOn != nil {
		s := a.StartsOn.String()
		startsOn = &s
	}
	if a.EndsOn != nil {
		s := a.EndsOn.String()
		endsOn = &s
	}
	return map[string]any{
		"title":                            a.Title,
		"status":                           a.Status,
		"production_cycle_id":              a.ProductionCycleID,
		"currency":                         a.Currency,
		"amount_committed_minor":           a.AmountCommittedMinor,
		"amount_funded_minor":              a.AmountFundedMinor,
		"capital_recovery_rule":            a.CapitalRecoveryRule,
		"investor_profit_share_percentage": a.InvestorProfitSharePercentage,
		"farm_profit_share_percentage":     a.FarmProfitSharePercentage,
		"starts_on":                        startsOn,
		"ends_on":                          endsOn,
	}
}

func errorsAs[T any](err error, target *T) bool {
	if err == nil {
		return false
	}
	switch v := any(target).(type) {
	case **media.ValidationError:
		if mv, ok := err.(*media.ValidationError); ok {
			*v = mv
			return true
		}
	}
	return false
}
