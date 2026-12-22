package investors

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strconv"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/actions/audit"
	notifact "app/actions/notifications"
	"app/enums"
	"app/models"
	"app/policies"
)

// OnApprovalRequestCreated is an optional callback hook wired by Wave 4 to trigger AI approval risk assessment.
var OnApprovalRequestCreated func(ctx context.Context, requestID int64) error

// ApprovalRequirementInput describes an action being evaluated for investor approval.
type ApprovalRequirementInput struct {
	Team        models.Team
	Agreement   *models.InvestorAgreement
	RequestType enums.ApprovalRequestType
	AmountMinor int64
	Category    *models.ExpenseCategory
	Phase       *models.FundingPhase
	FarmType    *string
}

// ApprovalRequirement is the resolved approval requirement returned by DetermineApprovalRequirement.
type ApprovalRequirement struct {
	Required             bool
	TriggerType          enums.ApprovalTriggerType
	ThresholdAmountMinor *int64
	Rule                 *models.ApprovalRule
	Reason               string
}

// CreateApprovalRequestInput holds inputs for creating or reusing a pending approval request.
type CreateApprovalRequestInput struct {
	Team                 models.Team
	Agreement            models.InvestorAgreement
	Actor                *models.User
	SubjectType          string
	SubjectID            int64
	FarmID               *int64
	ProductionCycleID    *int64
	CategoryID           *int64
	RequestType          enums.ApprovalRequestType
	TriggerType          enums.ApprovalTriggerType
	RequestedAmountMinor int64
	Currency             string
	RuleID               *int64
	ThresholdAmountMinor *int64
	Comment              *string
}

// DetermineApprovalRequirement mirrors App\Actions\Investors\DetermineInvestorApprovalRequirement.
func DetermineApprovalRequirement(ctx context.Context, input ApprovalRequirementInput) (ApprovalRequirement, error) {
	if input.Agreement == nil {
		return ApprovalRequirement{
			Required:    false,
			TriggerType: enums.ApprovalTriggerTypeManual,
			Reason:      "No investor agreement is linked.",
		}, nil
	}

	switch input.RequestType {
	case enums.ApprovalRequestTypeFundingRelease:
		rule, err := matchingApprovalRule(ctx, input.Team, *input.Agreement, input.RequestType, enums.ApprovalTriggerTypeFundingRelease, input.Category, input.Phase, input.FarmType)
		if err != nil {
			return ApprovalRequirement{}, err
		}
		return ApprovalRequirement{Required: true, TriggerType: enums.ApprovalTriggerTypeFundingRelease, Rule: rule, Reason: "Funding releases require investor approval."}, nil
	case enums.ApprovalRequestTypePlanChange:
		rule, err := matchingApprovalRule(ctx, input.Team, *input.Agreement, input.RequestType, enums.ApprovalTriggerTypePlanChange, input.Category, input.Phase, input.FarmType)
		if err != nil {
			return ApprovalRequirement{}, err
		}
		return ApprovalRequirement{Required: true, TriggerType: enums.ApprovalTriggerTypePlanChange, Rule: rule, Reason: "Material plan changes require investor approval."}, nil
	case enums.ApprovalRequestTypeDistributionAcknowledgement:
		rule, err := matchingApprovalRule(ctx, input.Team, *input.Agreement, input.RequestType, enums.ApprovalTriggerTypeDistributionAcknowledgement, input.Category, input.Phase, input.FarmType)
		if err != nil {
			return ApprovalRequirement{}, err
		}
		return ApprovalRequirement{Required: true, TriggerType: enums.ApprovalTriggerTypeDistributionAcknowledgement, Rule: rule, Reason: "Final distribution records require investor acknowledgement."}, nil
	case enums.ApprovalRequestTypeBudgetOverrun:
		rule, err := matchingApprovalRule(ctx, input.Team, *input.Agreement, input.RequestType, enums.ApprovalTriggerTypeBudgetOverrun, input.Category, input.Phase, input.FarmType)
		if err != nil {
			return ApprovalRequirement{}, err
		}
		return ApprovalRequirement{Required: true, TriggerType: enums.ApprovalTriggerTypeBudgetOverrun, Rule: rule, Reason: "This expense creates a material budget overrun."}, nil
	}

	if input.Category != nil && input.Category.RequiresInvestorApproval {
		rule, err := matchingApprovalRule(ctx, input.Team, *input.Agreement, input.RequestType, enums.ApprovalTriggerTypeCategory, input.Category, input.Phase, input.FarmType)
		if err != nil {
			return ApprovalRequirement{}, err
		}
		return ApprovalRequirement{Required: true, TriggerType: enums.ApprovalTriggerTypeCategory, Rule: rule, Reason: "This expense category requires investor approval."}, nil
	}

	settings, err := ResolveApprovalSettings(ctx, input.Team)
	if err != nil {
		return ApprovalRequirement{}, err
	}
	threshold := settings.ExpenseThresholdMinor

	if input.AmountMinor >= threshold {
		rule, err := matchingApprovalRule(ctx, input.Team, *input.Agreement, input.RequestType, enums.ApprovalTriggerTypeThreshold, input.Category, input.Phase, input.FarmType)
		if err != nil {
			return ApprovalRequirement{}, err
		}
		return ApprovalRequirement{
			Required:             true,
			TriggerType:          enums.ApprovalTriggerTypeThreshold,
			ThresholdAmountMinor: &threshold,
			Rule:                 rule,
			Reason:               "The amount meets the investor approval threshold.",
		}, nil
	}

	return ApprovalRequirement{
		Required:             false,
		TriggerType:          enums.ApprovalTriggerTypeManual,
		ThresholdAmountMinor: &threshold,
		Reason:               "This record is below the configured investor approval threshold.",
	}, nil
}

func matchingApprovalRule(
	ctx context.Context,
	team models.Team,
	agreement models.InvestorAgreement,
	requestType enums.ApprovalRequestType,
	triggerType enums.ApprovalTriggerType,
	category *models.ExpenseCategory,
	phase *models.FundingPhase,
	farmType *string,
) (*models.ApprovalRule, error) {
	query := model.Query[models.ApprovalRule]().
		WhereEq("team_id", team.ID).
		WhereEq("request_type", requestType.String()).
		WhereEq("trigger_type", triggerType.String()).
		WhereEq("is_active", true).
		WhereGroup(func(q *model.Builder[models.ApprovalRule]) *model.Builder[models.ApprovalRule] {
			return q.WhereNull("investor_agreement_id").OrWhere("investor_agreement_id", "=", agreement.ID)
		}).
		WhereGroup(func(q *model.Builder[models.ApprovalRule]) *model.Builder[models.ApprovalRule] {
			if category != nil {
				return q.WhereNull("expense_category_id").OrWhere("expense_category_id", "=", category.ID)
			}
			return q.WhereNull("expense_category_id")
		}).
		WhereGroup(func(q *model.Builder[models.ApprovalRule]) *model.Builder[models.ApprovalRule] {
			if phase != nil {
				return q.WhereNull("funding_phase_id").OrWhere("funding_phase_id", "=", phase.ID)
			}
			return q.WhereNull("funding_phase_id")
		}).
		WhereGroup(func(q *model.Builder[models.ApprovalRule]) *model.Builder[models.ApprovalRule] {
			if farmType != nil && *farmType != "" {
				return q.WhereNull("farm_type").OrWhere("farm_type", "=", *farmType)
			}
			return q.WhereNull("farm_type")
		}).
		OrderByDesc("id")

	rule, err := query.First(ctx)
	if err != nil {
		if isNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	return &rule, nil
}

// CreateApprovalRequest mirrors App\Actions\Investors\CreateApprovalRequest.
func CreateApprovalRequest(ctx context.Context, input CreateApprovalRequestInput) (models.ApprovalRequest, error) {
	var (
		result  models.ApprovalRequest
		created bool
	)

	err := db.Transaction(ctx, func(txCtx context.Context) error {
		existing, err := model.Query[models.ApprovalRequest]().
			WhereEq("team_id", input.Team.ID).
			WhereEq("investor_agreement_id", input.Agreement.ID).
			WhereEq("subject_type", input.SubjectType).
			WhereEq("subject_id", input.SubjectID).
			WhereEq("request_type", input.RequestType.String()).
			WhereEq("status", enums.ApprovalRequestStatusPending.String()).
			First(txCtx)
		if err != nil && !isNotFound(err) {
			return err
		}

		if err == nil {
			result = existing
		} else {
			farmID := input.FarmID
			if farmID == nil || *farmID <= 0 {
				fid := input.Agreement.FarmID
				farmID = &fid
			}
			cycleID := input.ProductionCycleID
			if cycleID == nil {
				cycleID = input.Agreement.ProductionCycleID
			}
			var actorID *int64
			if input.Actor != nil {
				id := input.Actor.ID
				actorID = &id
			}
			subjectType := input.SubjectType
			subjectID := input.SubjectID
			req := models.ApprovalRequest{
				TeamID:               input.Team.ID,
				InvestorAgreementID:  input.Agreement.ID,
				ApprovalRuleID:       input.RuleID,
				FarmID:               farmID,
				ProductionCycleID:    cycleID,
				ExpenseCategoryID:    input.CategoryID,
				RequestedByID:        actorID,
				SubjectType:          &subjectType,
				SubjectID:            &subjectID,
				RequestType:          input.RequestType.String(),
				TriggerType:          input.TriggerType.String(),
				Status:               enums.ApprovalRequestStatusPending.String(),
				ThresholdAmountMinor: input.ThresholdAmountMinor,
				RequestedAmountMinor: input.RequestedAmountMinor,
				Currency:             input.Currency,
				RequesterComment:     input.Comment,
				RequestedAt:          date.Now(txCtx).UTC(),
			}
			if createErr := model.Create(txCtx, &req); createErr != nil {
				return createErr
			}
			result = req
			created = true

			teamID := input.Team.ID
			reqSubjectType, reqSubjectID := audit.SubjectRef(model.MorphName[models.ApprovalRequest](), req.ID)
			if _, auditErr := audit.Record(txCtx, audit.Input{
				TeamID:      &teamID,
				ActorID:     actorID,
				Action:      "approval_request.created",
				SubjectType: reqSubjectType,
				SubjectID:   reqSubjectID,
				NewValues: map[string]any{
					"investor_agreement_id":  input.Agreement.ID,
					"request_type":           input.RequestType.String(),
					"trigger_type":           input.TriggerType.String(),
					"requested_amount_minor": input.RequestedAmountMinor,
					"currency":               input.Currency,
				},
			}); auditErr != nil {
				return auditErr
			}

			eventKey := "approval.created:" + strconv.FormatInt(req.ID, 10)
			if notifyErr := notifact.NotifyApprovalInvestor(txCtx, input.Team, req, "approval.created", eventKey); notifyErr != nil {
				return notifyErr
			}
		}

		return updateSubjectVisibility(txCtx, input.Team.ID, input.SubjectType, input.SubjectID, enums.InvestorVisibilityStatusPendingApproval)
	})
	if err != nil {
		return models.ApprovalRequest{}, err
	}

	if created && OnApprovalRequestCreated != nil {
		if err := OnApprovalRequestCreated(ctx, result.ID); err != nil {
			return result, err
		}
	}

	return result, nil
}

// CanDecideApprovalRequest reports whether actor may decide req for team.
// Non-funding-release requests permit manageApprovalRequests; funding releases are
// restricted to the active or completed agreement's assigned investor with viewInvestorPortal.
func CanDecideApprovalRequest(ctx context.Context, actor *models.User, team *models.Team, req models.ApprovalRequest) (bool, error) {
	if actor == nil || team == nil {
		return false, nil
	}
	if req.RequestType != enums.ApprovalRequestTypeFundingRelease.String() {
		canManage, err := policies.HasTeamPermission(ctx, actor, team, enums.TeamPermissionManageApprovalRequests)
		if err != nil || canManage {
			return canManage, err
		}
	}
	if req.InvestorAgreementID <= 0 {
		return false, nil
	}
	agreement := req.InvestorAgreement
	if agreement == nil {
		loaded, err := model.Query[models.InvestorAgreement]().
			WhereEq("team_id", team.ID).
			WhereEq("id", req.InvestorAgreementID).
			First(ctx)
		if err != nil {
			if isNotFound(err) {
				return false, nil
			}
			return false, err
		}
		agreement = &loaded
	}
	if agreement.InvestorID != actor.ID {
		return false, nil
	}
	st := enums.InvestorAgreementStatus(agreement.Status)
	if st != enums.InvestorAgreementStatusActive && st != enums.InvestorAgreementStatusCompleted {
		return false, nil
	}
	return policies.HasTeamPermission(ctx, actor, team, enums.TeamPermissionViewInvestorPortal)
}

// DecideApprovalRequest mirrors App\Actions\Investors\DecideApprovalRequest.
func DecideApprovalRequest(
	ctx context.Context,
	team models.Team,
	approvalRequestID int64,
	actor models.User,
	newStatus enums.ApprovalRequestStatus,
	approvedAmountMinor *int64,
	comment *string,
	reviewToken *string,
) (models.ApprovalRequest, error) {
	var result models.ApprovalRequest

	err := db.Transaction(ctx, func(txCtx context.Context) error {
		initial, err := model.Query[models.ApprovalRequest]().
			WhereEq("team_id", team.ID).
			WhereEq("id", approvalRequestID).
			First(txCtx)
		if err != nil {
			if isNotFound(err) {
				return ErrNotFound
			}
			return err
		}

		var (
			lockedPhase   *models.FundingPhase
			lockedExpense *models.Expense
		)
		if initial.SubjectType != nil && initial.SubjectID != nil {
			switch *initial.SubjectType {
			case model.MorphName[models.FundingPhase]():
				p, pErr := model.Query[models.FundingPhase]().
					WhereEq("team_id", team.ID).
					WhereEq("id", *initial.SubjectID).
					LockForUpdate().
					First(txCtx)
				if pErr == nil {
					lockedPhase = &p
				} else if !isNotFound(pErr) {
					return pErr
				}
			case model.MorphName[models.Expense]():
				e, eErr := model.Query[models.Expense]().
					WhereEq("team_id", team.ID).
					WhereEq("id", *initial.SubjectID).
					LockForUpdate().
					First(txCtx)
				if eErr == nil {
					lockedExpense = &e
				} else if !isNotFound(eErr) {
					return eErr
				}
			}
		}

		req, err := model.Query[models.ApprovalRequest]().
			WhereEq("team_id", team.ID).
			WhereEq("id", approvalRequestID).
			LockForUpdate().
			First(txCtx)
		if err != nil {
			if isNotFound(err) {
				return ErrNotFound
			}
			return err
		}

		authorized, authErr := CanDecideApprovalRequest(txCtx, &actor, &team, req)
		if authErr != nil {
			return authErr
		}
		if !authorized {
			return ErrForbidden
		}

		currentStatus := enums.ApprovalRequestStatus(req.Status)
		if !isApprovalTransitionAllowed(currentStatus, newStatus) {
			return NewValidationError("status", "This approval request has already been decided.")
		}

		if reviewToken != nil && *reviewToken != "" {
			expected := ComputeReviewToken(req, lockedPhase, lockedExpense)
			if expected == nil || *reviewToken != *expected {
				return NewValidationError("status", "This request changed. Review the updated request before deciding.")
			}
		}

		if req.RequestType == enums.ApprovalRequestTypeFundingRelease.String() && newStatus == enums.ApprovalRequestStatusApproved {
			if approvedAmountMinor != nil && (*approvedAmountMinor <= 0 || *approvedAmountMinor > req.RequestedAmountMinor) {
				return NewValidationError("approved_amount", "The approved amount must be positive and no greater than the requested amount.")
			}
		}

		oldValues := map[string]any{
			"status":                req.Status,
			"approved_amount_minor": req.ApprovedAmountMinor,
		}

		var decidedAmount *int64
		if newStatus == enums.ApprovalRequestStatusApproved {
			amt := req.RequestedAmountMinor
			if approvedAmountMinor != nil {
				amt = *approvedAmountMinor
			}
			decidedAmount = &amt
		}

		now := date.Now(txCtx).UTC()
		actorID := actor.ID
		if err := model.Update(txCtx, &req, db.Values{
			"status":                newStatus.String(),
			"decided_by_id":         actorID,
			"approved_amount_minor": decidedAmount,
			"decision_comment":      comment,
			"decided_at":            now,
		}); err != nil {
			return err
		}

		req.Status = newStatus.String()
		req.DecidedByID = &actorID
		req.ApprovedAmountMinor = decidedAmount
		req.DecisionComment = comment
		req.DecidedAt = &now

		if req.SubjectType != nil && req.SubjectID != nil {
			visibility := enums.InvestorVisibilityStatusPendingApproval
			switch newStatus {
			case enums.ApprovalRequestStatusApproved:
				visibility = enums.InvestorVisibilityStatusApproved
			case enums.ApprovalRequestStatusRejected:
				visibility = enums.InvestorVisibilityStatusRejected
			case enums.ApprovalRequestStatusClarificationRequested:
				visibility = enums.InvestorVisibilityStatusClarificationRequested
			}

			if err := updateSubjectVisibility(txCtx, team.ID, *req.SubjectType, *req.SubjectID, visibility); err != nil {
				return err
			}

			if lockedPhase != nil && req.RequestType == enums.ApprovalRequestTypeFundingRelease.String() &&
				lockedPhase.Status == enums.FundingPhaseStatusRequested.String() &&
				newStatus == enums.ApprovalRequestStatusApproved {
				amt := int64(0)
				if req.ApprovedAmountMinor != nil {
					amt = *req.ApprovedAmountMinor
				}
				if err := model.Update(txCtx, lockedPhase, db.Values{
					"status":                enums.FundingPhaseStatusApproved.String(),
					"approved_amount_minor": amt,
				}); err != nil {
					return err
				}
			}

			if *req.SubjectType == model.MorphName[models.DistributionRecord]() {
				dist, dErr := model.Query[models.DistributionRecord]().
					WhereEq("team_id", team.ID).
					WhereEq("id", *req.SubjectID).
					LockForUpdate().
					First(txCtx)
				if dErr == nil {
					distStatus := enums.DistributionStatusPendingAcknowledgement.String()
					var ackAt *date.Date
					_ = ackAt
					var ackTime any
					if dist.Status == enums.DistributionStatusLossRecorded.String() {
						distStatus = enums.DistributionStatusLossRecorded.String()
						if newStatus == enums.ApprovalRequestStatusApproved {
							ackTime = now
						}
					} else if newStatus == enums.ApprovalRequestStatusApproved {
						distStatus = enums.DistributionStatusAcknowledged.String()
						ackTime = now
					}
					if err := model.Update(txCtx, &dist, db.Values{
						"status":          distStatus,
						"acknowledged_at": ackTime,
					}); err != nil {
						return err
					}
				} else if !isNotFound(dErr) {
					return dErr
				}
			}
		}

		teamID := team.ID
		subjType, subjID := audit.SubjectRef(model.MorphName[models.ApprovalRequest](), req.ID)
		if _, err := audit.Record(txCtx, audit.Input{
			TeamID:      &teamID,
			ActorID:     &actorID,
			Action:      "approval_request.decided",
			SubjectType: subjType,
			SubjectID:   subjID,
			OldValues:   oldValues,
			NewValues: map[string]any{
				"status":                req.Status,
				"approved_amount_minor": req.ApprovedAmountMinor,
				"decision_comment":      comment,
			},
		}); err != nil {
			return err
		}

		if err := notifact.NotifyApprovalDecision(txCtx, team, req); err != nil {
			return err
		}

		result = req
		return nil
	})
	if err != nil {
		return models.ApprovalRequest{}, err
	}

	return result, nil
}

// ComputeReviewToken computes a deterministic SHA-256 fingerprint over an approval request's
// decision-relevant fields so concurrent edits to a funding phase or expense invalidate stale decisions.
func ComputeReviewToken(req models.ApprovalRequest, phase *models.FundingPhase, expense *models.Expense) *string {
	switch enums.ApprovalRequestType(req.RequestType) {
	case enums.ApprovalRequestTypeFundingRelease, enums.ApprovalRequestTypeExpense, enums.ApprovalRequestTypeBudgetOverrun:
	default:
		return nil
	}

	var details any
	switch {
	case phase != nil && phase.TeamID == req.TeamID && phase.InvestorAgreementID != nil && *phase.InvestorAgreementID == req.InvestorAgreementID:
		var expOn *string
		if phase.ExpectedOn != nil {
			s := phase.ExpectedOn.String()
			expOn = &s
		}
		details = []any{phase.Name, phase.Milestone, expOn}
	case expense != nil && expense.TeamID == req.TeamID && expense.InvestorAgreementID != nil && *expense.InvestorAgreementID == req.InvestorAgreementID:
		details = []any{expense.Description, expense.IncurredOn.String(), expense.Vendor, expense.AmountMinor}
	default:
		return nil
	}

	raw, _ := json.Marshal([]any{req.Status, req.RequestedAmountMinor, details})
	sum := sha256.Sum256(raw)
	token := hex.EncodeToString(sum[:])
	return &token
}

func isApprovalTransitionAllowed(current, next enums.ApprovalRequestStatus) bool {
	switch current {
	case enums.ApprovalRequestStatusPending:
		return next == enums.ApprovalRequestStatusApproved ||
			next == enums.ApprovalRequestStatusRejected ||
			next == enums.ApprovalRequestStatusClarificationRequested
	case enums.ApprovalRequestStatusClarificationRequested:
		return next == enums.ApprovalRequestStatusApproved ||
			next == enums.ApprovalRequestStatusRejected
	default:
		return false
	}
}

func updateSubjectVisibility(ctx context.Context, teamID int64, subjectType string, subjectID int64, status enums.InvestorVisibilityStatus) error {
	table := subjectTableForVisibility(subjectType)
	if table == "" {
		return nil
	}
	_, err := db.Table(table).
		WhereEq("team_id", teamID).
		WhereEq("id", subjectID).
		Update(ctx, db.Values{
			"investor_visibility_status": status.String(),
		})
	return err
}

func subjectTableForVisibility(subjectType string) string {
	switch subjectType {
	case model.MorphName[models.Expense]():
		return "expenses"
	case model.MorphName[models.FundingPhase]():
		return "funding_phases"
	case model.MorphName[models.ExternalTransfer]():
		return "external_transfers"
	case model.MorphName[models.HarvestRecord]():
		return "harvest_records"
	case model.MorphName[models.SaleRecord]():
		return "sale_records"
	case model.MorphName[models.DistributionRecord]():
		return "distribution_records"
	case model.MorphName[models.ProductionPlanChange]():
		return "production_plan_changes"
	default:
		return ""
	}
}
