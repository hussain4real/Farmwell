package finance

import (
	"context"
	"strconv"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions/audit"
	"app/actions/notifications"
	"app/enums"
	"app/models"
	"app/policies"
)

// CreateFundingPhaseInput carries validated fields for creating a funding phase.
type CreateFundingPhaseInput struct {
	FarmID                        int64
	ProductionCycleID             *int64
	BudgetID                      *int64
	InvestorAgreementID           *int64
	Name                          string
	Milestone                     *string
	Status                        string
	InvestorVisibilityStatus      string
	PlannedAmountMinor            int64
	RequestedAmountMinor          int64
	ApprovedAmountMinor           int64
	ExternallyReleasedAmountMinor int64
	ExpectedOn                    *date.Date
	ReleasedOn                    *date.Date
	Notes                         *string
	MilestoneEvidence             []*web.Upload
}

// UpdateFundingRequestInput carries validated patch fields for editing a pending funding request.
type UpdateFundingRequestInput struct {
	Name                 *string
	RequestedAmountMinor *int64
	HasMilestone         bool
	Milestone            *string
	HasExpectedOn        bool
	ExpectedOn           *date.Date
	HasNotes             bool
	Notes                *string
}

// IsFundingRequestEditable mirrors UpdateFundingRequest::isEditable.
func IsFundingRequestEditable(phase models.FundingPhase, approval *models.ApprovalRequest) bool {
	if phase.InvestorAgreementID == nil ||
		phase.Status != enums.FundingPhaseStatusRequested.String() ||
		phase.ApprovedAmountMinor != 0 ||
		phase.ExternallyReleasedAmountMinor != 0 {
		return false
	}

	if approval == nil {
		return true
	}

	return approval.Status == enums.ApprovalRequestStatusPending.String() ||
		approval.Status == enums.ApprovalRequestStatusClarificationRequested.String()
}

// CreateFundingPhase mirrors App\Actions\Finance\CreateFundingPhase inside a transaction.
func CreateFundingPhase(ctx context.Context, team models.Team, actor models.User, input CreateFundingPhaseInput) (models.FundingPhase, error) {
	allowed, err := policies.HasTeamPermission(ctx, &actor, &team, enums.TeamPermissionManageFinance)
	if err != nil {
		return models.FundingPhase{}, err
	}
	if !allowed {
		return models.FundingPhase{}, ErrForbidden
	}

	status := enums.FundingPhaseStatus(input.Status)
	if !status.Valid() {
		status = enums.FundingPhaseStatusDraft
	}

	visibility := enums.InvestorVisibilityStatus(input.InvestorVisibilityStatus)
	if !visibility.Valid() {
		visibility = enums.InvestorVisibilityStatusPrivate
	}

	if input.PlannedAmountMinor < 0 {
		return models.FundingPhase{}, NewValidationError("planned_amount", "The planned amount must be non-negative.")
	}
	if input.RequestedAmountMinor < 0 {
		return models.FundingPhase{}, NewValidationError("requested_amount", "The requested amount must be non-negative.")
	}
	if input.ApprovedAmountMinor < 0 {
		return models.FundingPhase{}, NewValidationError("approved_amount", "The approved amount must be non-negative.")
	}
	if input.ExternallyReleasedAmountMinor < 0 {
		return models.FundingPhase{}, NewValidationError("externally_released_amount", "The externally released amount must be non-negative.")
	}

	if input.InvestorAgreementID != nil {
		if status != enums.FundingPhaseStatusRequested ||
			input.RequestedAmountMinor <= 0 ||
			input.ApprovedAmountMinor > 0 ||
			input.ExternallyReleasedAmountMinor > 0 ||
			input.ReleasedOn != nil {
			return models.FundingPhase{}, NewValidationError(
				"status",
				"Create an investor funding request before recording approval or release.",
			)
		}
	}

	return db.TransactionValue(ctx, func(tx context.Context) (models.FundingPhase, error) {
		farmExists, err := model.Query[models.Farm]().
			WhereEq("team_id", team.ID).
			WhereEq("id", input.FarmID).
			Exists(tx)
		if err != nil {
			return models.FundingPhase{}, err
		}
		if !farmExists {
			return models.FundingPhase{}, NewValidationError("farm_id", "The selected farm is invalid.")
		}

		if input.ProductionCycleID != nil {
			exists, err := model.Query[models.ProductionCycle]().
				WhereEq("team_id", team.ID).
				WhereEq("farm_id", input.FarmID).
				WhereEq("id", *input.ProductionCycleID).
				Exists(tx)
			if err != nil {
				return models.FundingPhase{}, err
			}
			if !exists {
				return models.FundingPhase{}, NewValidationError("production_cycle_id", "The selected production cycle is invalid.")
			}
		}

		if input.BudgetID != nil {
			exists, err := model.Query[models.Budget]().
				WhereEq("team_id", team.ID).
				WhereEq("farm_id", input.FarmID).
				WhereEq("id", *input.BudgetID).
				Exists(tx)
			if err != nil {
				return models.FundingPhase{}, err
			}
			if !exists {
				return models.FundingPhase{}, NewValidationError("budget_id", "The selected budget is invalid.")
			}
		}

		if input.InvestorAgreementID != nil {
			exists, err := model.Query[models.InvestorAgreement]().
				WhereEq("team_id", team.ID).
				WhereEq("farm_id", input.FarmID).
				WhereEq("id", *input.InvestorAgreementID).
				Exists(tx)
			if err != nil {
				return models.FundingPhase{}, err
			}
			if !exists {
				return models.FundingPhase{}, NewValidationError("investor_agreement_id", "The selected investor agreement is invalid.")
			}
		}

		currency, err := ResolveTeamFinanceCurrency(tx, team)
		if err != nil {
			return models.FundingPhase{}, err
		}

		phase := models.FundingPhase{
			TeamID:                        team.ID,
			FarmID:                        input.FarmID,
			ProductionCycleID:             input.ProductionCycleID,
			BudgetID:                      input.BudgetID,
			InvestorAgreementID:           input.InvestorAgreementID,
			CreatedByID:                   int64PtrVal(actor.ID),
			Name:                          input.Name,
			Milestone:                     cloneStringPtr(input.Milestone),
			Status:                        status.String(),
			InvestorVisibilityStatus:      visibility.String(),
			Currency:                      currency,
			PlannedAmountMinor:            input.PlannedAmountMinor,
			RequestedAmountMinor:          input.RequestedAmountMinor,
			ApprovedAmountMinor:           input.ApprovedAmountMinor,
			ExternallyReleasedAmountMinor: input.ExternallyReleasedAmountMinor,
			ExpectedOn:                    input.ExpectedOn,
			ReleasedOn:                    input.ReleasedOn,
			Notes:                         cloneStringPtr(input.Notes),
		}
		if err := model.Create(tx, &phase); err != nil {
			return models.FundingPhase{}, err
		}

		teamID := team.ID
		actorID := actor.ID
		subjectType, subjectID := audit.SubjectRef("funding_phase", phase.ID)
		if _, err := audit.Record(tx, audit.Input{
			TeamID:      &teamID,
			ActorID:     &actorID,
			Action:      "funding_phase.created",
			SubjectType: subjectType,
			SubjectID:   subjectID,
			NewValues: map[string]any{
				"farm_id":                          phase.FarmID,
				"production_cycle_id":              phase.ProductionCycleID,
				"budget_id":                        phase.BudgetID,
				"investor_agreement_id":            phase.InvestorAgreementID,
				"name":                             phase.Name,
				"status":                           phase.Status,
				"investor_visibility_status":       phase.InvestorVisibilityStatus,
				"planned_amount_minor":             phase.PlannedAmountMinor,
				"requested_amount_minor":           phase.RequestedAmountMinor,
				"approved_amount_minor":            phase.ApprovedAmountMinor,
				"externally_released_amount_minor": phase.ExternallyReleasedAmountMinor,
				"currency":                         phase.Currency,
			},
		}); err != nil {
			return models.FundingPhase{}, err
		}

		if len(input.MilestoneEvidence) > 0 {
			if _, err := AttachFinanceEvidence(tx, &phase, input.MilestoneEvidence, models.FundingPhaseEvidenceCollection, &actor, nil); err != nil {
				return models.FundingPhase{}, err
			}
		}

		if phase.InvestorAgreementID != nil && phase.Status == enums.FundingPhaseStatusRequested.String() && phase.RequestedAmountMinor > 0 {
			agreement, err := model.Query[models.InvestorAgreement]().
				WhereEq("team_id", team.ID).
				WhereEq("id", *phase.InvestorAgreementID).
				First(tx)
			if err != nil && !isNotFound(err) {
				return models.FundingPhase{}, err
			}
			if err == nil {
				farm, err := model.Find[models.Farm](tx, phase.FarmID)
				if err != nil {
					return models.FundingPhase{}, err
				}
				farmType := farm.FarmType
				requirement, err := DetermineInvestorApprovalRequirement(
					tx,
					team,
					&agreement,
					enums.ApprovalRequestTypeFundingRelease,
					phase.RequestedAmountMinor,
					nil,
					&phase,
					&farmType,
				)
				if err != nil {
					return models.FundingPhase{}, err
				}
				if requirement.Required {
					comment := requirement.Reason
					if _, err := CreateApprovalRequest(tx, CreateApprovalRequestInput{
						Team:                 team,
						Agreement:            agreement,
						Actor:                &actor,
						SubjectType:          model.MorphName[models.FundingPhase](),
						SubjectID:            phase.ID,
						SubjectTable:         "funding_phases",
						SubjectFarmID:        int64PtrVal(phase.FarmID),
						SubjectCycleID:       phase.ProductionCycleID,
						RequestType:          enums.ApprovalRequestTypeFundingRelease,
						TriggerType:          requirement.TriggerType,
						RequestedAmountMinor: phase.RequestedAmountMinor,
						Currency:             phase.Currency,
						Rule:                 requirement.Rule,
						ThresholdAmountMinor: requirement.ThresholdAmountMinor,
						Comment:              &comment,
					}); err != nil {
						return models.FundingPhase{}, err
					}
				}
			}
		}

		return model.Fresh(tx, &phase)
	})
}

// SubmitFundingRequest mirrors App\Actions\Finance\SubmitFundingRequest inside a locked transaction.
func SubmitFundingRequest(ctx context.Context, team models.Team, actor models.User, phaseID int64, evidence []*web.Upload) error {
	return db.Transaction(ctx, func(tx context.Context) error {
		phase, err := model.Query[models.FundingPhase]().
			WhereEq("team_id", team.ID).
			WhereEq("id", phaseID).
			LockForUpdate().
			First(tx)
		if err != nil {
			return err
		}

		var agreement *models.InvestorAgreement
		if phase.InvestorAgreementID != nil {
			loaded, err := model.Query[models.InvestorAgreement]().
				WhereEq("team_id", team.ID).
				WhereEq("id", *phase.InvestorAgreementID).
				First(tx)
			if err == nil {
				agreement = &loaded
			} else if !isNotFound(err) {
				return err
			}
		}

		alreadyRequested, err := model.Query[models.ApprovalRequest]().
			WhereEq("team_id", team.ID).
			WhereEq("subject_type", model.MorphName[models.FundingPhase]()).
			WhereEq("subject_id", phase.ID).
			WhereEq("request_type", enums.ApprovalRequestTypeFundingRelease.String()).
			Exists(tx)
		if err != nil {
			return err
		}

		validAgreementStatus := agreement != nil &&
			(agreement.Status == enums.InvestorAgreementStatusActive.String() || agreement.Status == enums.InvestorAgreementStatusCompleted.String())

		if alreadyRequested ||
			agreement == nil ||
			agreement.TeamID != team.ID ||
			!validAgreementStatus ||
			phase.Status != enums.FundingPhaseStatusRequested.String() ||
			phase.RequestedAmountMinor <= 0 ||
			phase.ExternallyReleasedAmountMinor != 0 {
			return NewValidationError("milestone_evidence", "This phase cannot be submitted for approval.")
		}

		if len(evidence) > 0 {
			if _, err := AttachFinanceEvidence(tx, &phase, evidence, models.FundingPhaseEvidenceCollection, &actor, nil); err != nil {
				return err
			}
		}

		farm, err := model.Find[models.Farm](tx, phase.FarmID)
		if err != nil {
			return err
		}
		farmType := farm.FarmType

		requirement, err := DetermineInvestorApprovalRequirement(
			tx,
			team,
			agreement,
			enums.ApprovalRequestTypeFundingRelease,
			phase.RequestedAmountMinor,
			nil,
			&phase,
			&farmType,
		)
		if err != nil {
			return err
		}

		comment := requirement.Reason
		_, err = CreateApprovalRequest(tx, CreateApprovalRequestInput{
			Team:                 team,
			Agreement:            *agreement,
			Actor:                &actor,
			SubjectType:          model.MorphName[models.FundingPhase](),
			SubjectID:            phase.ID,
			SubjectTable:         "funding_phases",
			SubjectFarmID:        int64PtrVal(phase.FarmID),
			SubjectCycleID:       phase.ProductionCycleID,
			RequestType:          enums.ApprovalRequestTypeFundingRelease,
			TriggerType:          requirement.TriggerType,
			RequestedAmountMinor: phase.RequestedAmountMinor,
			Currency:             phase.Currency,
			Rule:                 requirement.Rule,
			ThresholdAmountMinor: requirement.ThresholdAmountMinor,
			Comment:              &comment,
		})
		return err
	})
}

// RecordFundingRelease mirrors App\Actions\Finance\RecordFundingRelease inside a locked transaction.
func RecordFundingRelease(ctx context.Context, team models.Team, actor models.User, phaseID int64, amountMinor int64, releasedOn date.Date) error {
	return db.Transaction(ctx, func(tx context.Context) error {
		phase, err := model.Query[models.FundingPhase]().
			WhereEq("team_id", team.ID).
			WhereEq("id", phaseID).
			LockForUpdate().
			First(tx)
		if err != nil {
			return err
		}

		var agreement *models.InvestorAgreement
		if phase.InvestorAgreementID != nil {
			loaded, err := model.Query[models.InvestorAgreement]().
				WhereEq("team_id", team.ID).
				WhereEq("id", *phase.InvestorAgreementID).
				LockForUpdate().
				First(tx)
			if err == nil {
				agreement = &loaded
			} else if !isNotFound(err) {
				return err
			}
		}

		var approval *models.ApprovalRequest
		if phase.InvestorAgreementID != nil {
			loaded, err := model.Query[models.ApprovalRequest]().
				WhereEq("team_id", team.ID).
				WhereEq("investor_agreement_id", *phase.InvestorAgreementID).
				WhereEq("subject_type", model.MorphName[models.FundingPhase]()).
				WhereEq("subject_id", phase.ID).
				WhereEq("request_type", enums.ApprovalRequestTypeFundingRelease.String()).
				WhereEq("status", enums.ApprovalRequestStatusApproved.String()).
				OrderByDesc("id").
				First(tx)
			if err == nil {
				approval = &loaded
			} else if !isNotFound(err) {
				return err
			}
		}

		validAgreementStatus := agreement != nil &&
			(agreement.Status == enums.InvestorAgreementStatusActive.String() || agreement.Status == enums.InvestorAgreementStatusCompleted.String())
		decidedByInvestor := approval != nil && agreement != nil && approval.DecidedByID != nil && *approval.DecidedByID == agreement.InvestorID

		if amountMinor <= 0 ||
			!validAgreementStatus ||
			!decidedByInvestor ||
			phase.Status != enums.FundingPhaseStatusApproved.String() ||
			phase.ExternallyReleasedAmountMinor != 0 ||
			approval.ApprovedAmountMinor == nil ||
			amountMinor > *approval.ApprovedAmountMinor {
			return NewValidationError("amount", "The release requires investor approval and must not exceed the approved amount.")
		}

		if err := model.Update(tx, &phase, db.Values{
			"externally_released_amount_minor": amountMinor,
			"released_on":                      releasedOn,
			"status":                           enums.FundingPhaseStatusReleasedExternally.String(),
		}); err != nil {
			return err
		}

		previousFundedMinor := agreement.AmountFundedMinor
		updatedFundedMinor := previousFundedMinor
		if phase.Currency == agreement.Currency {
			updatedFundedMinor = previousFundedMinor + amountMinor
		}

		if updatedFundedMinor != previousFundedMinor {
			if err := model.Update(tx, agreement, db.Values{
				"amount_funded_minor": updatedFundedMinor,
			}); err != nil {
				return err
			}
		}

		teamID := team.ID
		actorID := actor.ID
		subjectType, subjectID := audit.SubjectRef("funding_phase", phase.ID)
		_, err = audit.Record(tx, audit.Input{
			TeamID:      &teamID,
			ActorID:     &actorID,
			Action:      "funding_phase.released",
			SubjectType: subjectType,
			SubjectID:   subjectID,
			OldValues: map[string]any{
				"externally_released_amount_minor": int64(0),
				"agreement_amount_funded_minor":    previousFundedMinor,
			},
			NewValues: map[string]any{
				"externally_released_amount_minor": amountMinor,
				"released_on":                      releasedOn.String(),
				"approval_request_id":              approval.ID,
				"agreement_amount_funded_minor":    updatedFundedMinor,
			},
		})
		return err
	})
}

// UpdateFundingRequest mirrors App\Actions\Finance\UpdateFundingRequest inside a locked transaction.
func UpdateFundingRequest(ctx context.Context, team models.Team, actor models.User, phaseID int64, input UpdateFundingRequestInput) (models.FundingPhase, error) {
	allowed, err := policies.HasTeamPermission(ctx, &actor, &team, enums.TeamPermissionManageFinance)
	if err != nil {
		return models.FundingPhase{}, err
	}
	if !allowed {
		return models.FundingPhase{}, ErrForbidden
	}

	return db.TransactionValue(ctx, func(tx context.Context) (models.FundingPhase, error) {
		phase, err := model.Query[models.FundingPhase]().
			WhereEq("team_id", team.ID).
			WhereEq("id", phaseID).
			LockForUpdate().
			First(tx)
		if err != nil {
			return models.FundingPhase{}, err
		}

		var approval *models.ApprovalRequest
		if phase.InvestorAgreementID != nil {
			loaded, err := model.Query[models.ApprovalRequest]().
				WhereEq("team_id", team.ID).
				WhereEq("investor_agreement_id", *phase.InvestorAgreementID).
				WhereEq("subject_type", model.MorphName[models.FundingPhase]()).
				WhereEq("subject_id", phase.ID).
				WhereEq("request_type", enums.ApprovalRequestTypeFundingRelease.String()).
				OrderByDesc("id").
				LockForUpdate().
				First(tx)
			if err == nil {
				approval = &loaded
			} else if !isNotFound(err) {
				return models.FundingPhase{}, err
			}
		}

		if !IsFundingRequestEditable(phase, approval) {
			return models.FundingPhase{}, NewValidationError("requested_amount", "Only funding requests awaiting an investor decision can be edited.")
		}

		oldValues := make(map[string]any)
		newValues := make(map[string]any)
		updates := db.Values{}
		notifyChange := false
		nextRequestedMinor := phase.RequestedAmountMinor

		if input.Name != nil && *input.Name != phase.Name {
			oldValues["name"] = phase.Name
			newValues["name"] = *input.Name
			updates["name"] = *input.Name
			notifyChange = true
		}

		if input.RequestedAmountMinor != nil {
			reqMinor := *input.RequestedAmountMinor
			if phase.PlannedAmountMinor == phase.RequestedAmountMinor && reqMinor != phase.PlannedAmountMinor {
				oldValues["planned_amount_minor"] = phase.PlannedAmountMinor
				newValues["planned_amount_minor"] = reqMinor
				updates["planned_amount_minor"] = reqMinor
			}
			if reqMinor != phase.RequestedAmountMinor {
				oldValues["requested_amount_minor"] = phase.RequestedAmountMinor
				newValues["requested_amount_minor"] = reqMinor
				updates["requested_amount_minor"] = reqMinor
				nextRequestedMinor = reqMinor
				notifyChange = true
			}
		}

		if input.HasMilestone && !sameStringPtr(input.Milestone, phase.Milestone) {
			oldValues["milestone"] = phase.Milestone
			newValues["milestone"] = input.Milestone
			updates["milestone"] = input.Milestone
			notifyChange = true
		}

		if input.HasExpectedOn && !sameDatePtr(input.ExpectedOn, phase.ExpectedOn) {
			oldValues["expected_on"] = optionalDateString(phase.ExpectedOn)
			newValues["expected_on"] = optionalDateString(input.ExpectedOn)
			updates["expected_on"] = input.ExpectedOn
			notifyChange = true
		}

		if input.HasNotes && !sameStringPtr(input.Notes, phase.Notes) {
			oldValues["notes"] = phase.Notes
			newValues["notes"] = input.Notes
			updates["notes"] = input.Notes
		}

		if len(updates) == 0 {
			return phase, nil
		}

		if err := model.Update(tx, &phase, updates); err != nil {
			return models.FundingPhase{}, err
		}

		if approval != nil {
			if err := model.Update(tx, approval, db.Values{
				"requested_amount_minor": nextRequestedMinor,
			}); err != nil {
				return models.FundingPhase{}, err
			}
			approval.RequestedAmountMinor = nextRequestedMinor
		}

		var approvalID *int64
		if approval != nil {
			approvalID = int64PtrVal(approval.ID)
		}

		teamID := team.ID
		actorID := actor.ID
		subjectType, subjectID := audit.SubjectRef("funding_phase", phase.ID)
		event, err := audit.Record(tx, audit.Input{
			TeamID:      &teamID,
			ActorID:     &actorID,
			Action:      "funding_phase.updated",
			SubjectType: subjectType,
			SubjectID:   subjectID,
			OldValues:   oldValues,
			NewValues:   newValues,
			Metadata:    map[string]any{"approval_request_id": approvalID},
		})
		if err != nil {
			return models.FundingPhase{}, err
		}

		if approval != nil && notifyChange {
			if err := notifications.NotifyApprovalInvestor(tx, team, *approval, "approval.updated", "funding_phase.updated:"+strconv.FormatInt(event.ID, 10)); err != nil {
				return models.FundingPhase{}, err
			}
		}

		return model.Fresh(tx, &phase)
	})
}
