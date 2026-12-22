package finance

import (
	"context"
	"strconv"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/actions/audit"
	"app/actions/notifications"
	"app/enums"
	"app/models"
	"app/support"
)

const (
	// DefaultApprovalCurrency mirrors ResolveInvestorApprovalSettings::DefaultCurrency.
	DefaultApprovalCurrency = "NGN"

	// DefaultExpenseApprovalThresholdMinor mirrors ResolveInvestorApprovalSettings::DefaultExpenseThresholdMinor.
	DefaultExpenseApprovalThresholdMinor int64 = 50_000_000
)

// OnApprovalRequested is an optional Wave 4 hook invoked after commit when an approval request is created.
var OnApprovalRequested func(ctx context.Context, requestID int64) error

// InvestorApprovalSettings holds team-configured expense approval thresholds.
type InvestorApprovalSettings struct {
	Currency              string `json:"currency"`
	ExpenseThresholdMinor int64  `json:"expenseThresholdMinor"`
	ExpenseThreshold      string `json:"expenseThreshold"`
}

// ApprovalRequirement describes whether a financial action requires investor approval.
type ApprovalRequirement struct {
	Required             bool
	TriggerType          enums.ApprovalTriggerType
	ThresholdAmountMinor *int64
	Rule                 *models.ApprovalRule
	Reason               string
}

// ResolveInvestorApprovalSettings mirrors App\Actions\Investors\ResolveInvestorApprovalSettings.
func ResolveInvestorApprovalSettings(ctx context.Context, team models.Team) (InvestorApprovalSettings, error) {
	setting, err := model.Query[models.TeamSetting]().
		WhereEq("team_id", team.ID).
		WhereEq("setting_group", "approvals").
		WhereEq("setting_key", "investor_expense_threshold").
		First(ctx)
	if err != nil && !isNotFound(err) {
		return InvestorApprovalSettings{}, err
	}

	currency := DefaultApprovalCurrency
	thresholdMinor := DefaultExpenseApprovalThresholdMinor
	if err == nil {
		if rawCurrency, ok := setting.Value.V["currency"].(string); ok {
			if norm, nErr := support.NormalizeCurrency(rawCurrency, DefaultApprovalCurrency); nErr == nil {
				currency = norm
			}
		}
		if rawThreshold, ok := setting.Value.V["threshold_amount_minor"]; ok {
			thresholdMinor = toInt64(rawThreshold, DefaultExpenseApprovalThresholdMinor)
		}
	}

	return InvestorApprovalSettings{
		Currency:              currency,
		ExpenseThresholdMinor: thresholdMinor,
		ExpenseThreshold:      support.ToDecimal(thresholdMinor),
	}, nil
}

func toInt64(v any, fallback int64) int64 {
	switch n := v.(type) {
	case int:
		return int64(n)
	case int64:
		return n
	case float64:
		return int64(n)
	case string:
		parsed, err := strconv.ParseInt(n, 10, 64)
		if err == nil {
			return parsed
		}
		return fallback
	default:
		return fallback
	}
}

// DetermineInvestorApprovalRequirement mirrors App\Actions\Investors\DetermineInvestorApprovalRequirement.
func DetermineInvestorApprovalRequirement(
	ctx context.Context,
	team models.Team,
	agreement *models.InvestorAgreement,
	requestType enums.ApprovalRequestType,
	amountMinor int64,
	category *models.ExpenseCategory,
	fundingPhase *models.FundingPhase,
	farmType *string,
) (ApprovalRequirement, error) {
	if agreement == nil {
		return ApprovalRequirement{
			Required:    false,
			TriggerType: enums.ApprovalTriggerTypeManual,
			Reason:      "No investor agreement is linked.",
		}, nil
	}

	var catID *int64
	if category != nil {
		catID = int64PtrVal(category.ID)
	}
	var phaseID *int64
	if fundingPhase != nil {
		phaseID = int64PtrVal(fundingPhase.ID)
	}

	switch requestType {
	case enums.ApprovalRequestTypeFundingRelease:
		rule, err := matchingApprovalRule(ctx, team.ID, agreement.ID, requestType, enums.ApprovalTriggerTypeFundingRelease, catID, phaseID, farmType)
		if err != nil {
			return ApprovalRequirement{}, err
		}
		return ApprovalRequirement{
			Required:    true,
			TriggerType: enums.ApprovalTriggerTypeFundingRelease,
			Rule:        rule,
			Reason:      "Funding releases require investor approval.",
		}, nil

	case enums.ApprovalRequestTypePlanChange:
		rule, err := matchingApprovalRule(ctx, team.ID, agreement.ID, requestType, enums.ApprovalTriggerTypePlanChange, catID, phaseID, farmType)
		if err != nil {
			return ApprovalRequirement{}, err
		}
		return ApprovalRequirement{
			Required:    true,
			TriggerType: enums.ApprovalTriggerTypePlanChange,
			Rule:        rule,
			Reason:      "Material plan changes require investor approval.",
		}, nil

	case enums.ApprovalRequestTypeDistributionAcknowledgement:
		rule, err := matchingApprovalRule(ctx, team.ID, agreement.ID, requestType, enums.ApprovalTriggerTypeDistributionAcknowledgement, catID, phaseID, farmType)
		if err != nil {
			return ApprovalRequirement{}, err
		}
		return ApprovalRequirement{
			Required:    true,
			TriggerType: enums.ApprovalTriggerTypeDistributionAcknowledgement,
			Rule:        rule,
			Reason:      "Final distribution records require investor acknowledgement.",
		}, nil

	case enums.ApprovalRequestTypeBudgetOverrun:
		rule, err := matchingApprovalRule(ctx, team.ID, agreement.ID, requestType, enums.ApprovalTriggerTypeBudgetOverrun, catID, phaseID, farmType)
		if err != nil {
			return ApprovalRequirement{}, err
		}
		return ApprovalRequirement{
			Required:    true,
			TriggerType: enums.ApprovalTriggerTypeBudgetOverrun,
			Rule:        rule,
			Reason:      "This expense creates a material budget overrun.",
		}, nil
	}

	if category != nil && category.RequiresInvestorApproval {
		rule, err := matchingApprovalRule(ctx, team.ID, agreement.ID, requestType, enums.ApprovalTriggerTypeCategory, catID, phaseID, farmType)
		if err != nil {
			return ApprovalRequirement{}, err
		}
		return ApprovalRequirement{
			Required:    true,
			TriggerType: enums.ApprovalTriggerTypeCategory,
			Rule:        rule,
			Reason:      "This expense category requires investor approval.",
		}, nil
	}

	settings, err := ResolveInvestorApprovalSettings(ctx, team)
	if err != nil {
		return ApprovalRequirement{}, err
	}

	threshold := settings.ExpenseThresholdMinor
	if amountMinor >= threshold {
		rule, err := matchingApprovalRule(ctx, team.ID, agreement.ID, requestType, enums.ApprovalTriggerTypeThreshold, catID, phaseID, farmType)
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
	teamID int64,
	agreementID int64,
	requestType enums.ApprovalRequestType,
	triggerType enums.ApprovalTriggerType,
	categoryID *int64,
	fundingPhaseID *int64,
	farmType *string,
) (*models.ApprovalRule, error) {
	query := model.Query[models.ApprovalRule]().
		WhereEq("team_id", teamID).
		WhereEq("request_type", requestType.String()).
		WhereEq("trigger_type", triggerType.String()).
		WhereEq("is_active", true).
		WhereGroup(func(q *model.Builder[models.ApprovalRule]) *model.Builder[models.ApprovalRule] {
			return q.WhereNull("investor_agreement_id").OrWhereEq("investor_agreement_id", agreementID)
		}).
		WhereGroup(func(q *model.Builder[models.ApprovalRule]) *model.Builder[models.ApprovalRule] {
			if categoryID != nil {
				return q.WhereNull("expense_category_id").OrWhereEq("expense_category_id", *categoryID)
			}
			return q.WhereNull("expense_category_id")
		}).
		WhereGroup(func(q *model.Builder[models.ApprovalRule]) *model.Builder[models.ApprovalRule] {
			if fundingPhaseID != nil {
				return q.WhereNull("funding_phase_id").OrWhereEq("funding_phase_id", *fundingPhaseID)
			}
			return q.WhereNull("funding_phase_id")
		}).
		WhereGroup(func(q *model.Builder[models.ApprovalRule]) *model.Builder[models.ApprovalRule] {
			if farmType != nil && *farmType != "" {
				return q.WhereNull("farm_type").OrWhereEq("farm_type", *farmType)
			}
			return q.WhereNull("farm_type")
		})

	rule, err := query.OrderByDesc("id").First(ctx)
	if err != nil {
		if isNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	return &rule, nil
}

// CreateApprovalRequestInput holds fields for creating a pending approval request.
type CreateApprovalRequestInput struct {
	Team                 models.Team
	Agreement            models.InvestorAgreement
	Actor                *models.User
	SubjectType          string
	SubjectID            int64
	SubjectTable         string
	SubjectFarmID        *int64
	SubjectCycleID       *int64
	RequestType          enums.ApprovalRequestType
	TriggerType          enums.ApprovalTriggerType
	RequestedAmountMinor int64
	Currency             string
	Rule                 *models.ApprovalRule
	Category             *models.ExpenseCategory
	ThresholdAmountMinor *int64
	Comment              *string
}

// CreateApprovalRequest mirrors App\Actions\Investors\CreateApprovalRequest inside a transaction.
func CreateApprovalRequest(ctx context.Context, input CreateApprovalRequestInput) (models.ApprovalRequest, error) {
	return db.TransactionValue(ctx, func(tx context.Context) (models.ApprovalRequest, error) {
		existing, err := model.Query[models.ApprovalRequest]().
			WhereEq("team_id", input.Team.ID).
			WhereEq("investor_agreement_id", input.Agreement.ID).
			WhereEq("subject_type", input.SubjectType).
			WhereEq("subject_id", input.SubjectID).
			WhereEq("request_type", input.RequestType.String()).
			WhereEq("status", enums.ApprovalRequestStatusPending.String()).
			First(tx)

		var req models.ApprovalRequest
		if err == nil {
			req = existing
		} else if !isNotFound(err) {
			return models.ApprovalRequest{}, err
		} else {
			farmID := input.SubjectFarmID
			if farmID == nil || *farmID == 0 {
				f := input.Agreement.FarmID
				farmID = &f
			}
			cycleID := input.SubjectCycleID
			if cycleID == nil || *cycleID == 0 {
				cycleID = input.Agreement.ProductionCycleID
			}
			var ruleID *int64
			if input.Rule != nil {
				ruleID = int64PtrVal(input.Rule.ID)
			}
			var catID *int64
			if input.Category != nil {
				catID = int64PtrVal(input.Category.ID)
			}
			var actorID *int64
			if input.Actor != nil {
				actorID = int64PtrVal(input.Actor.ID)
			}

			req = models.ApprovalRequest{
				TeamID:               input.Team.ID,
				InvestorAgreementID:  input.Agreement.ID,
				ApprovalRuleID:       ruleID,
				FarmID:               farmID,
				ProductionCycleID:    cycleID,
				ExpenseCategoryID:    catID,
				RequestedByID:        actorID,
				SubjectType:          stringPtr(input.SubjectType),
				SubjectID:            int64PtrVal(input.SubjectID),
				RequestType:          input.RequestType.String(),
				TriggerType:          input.TriggerType.String(),
				Status:               enums.ApprovalRequestStatusPending.String(),
				ThresholdAmountMinor: input.ThresholdAmountMinor,
				RequestedAmountMinor: input.RequestedAmountMinor,
				Currency:             input.Currency,
				RequesterComment:     cloneStringPtr(input.Comment),
				RequestedAt:          date.Now(tx).UTC(),
			}
			if err := model.Create(tx, &req); err != nil {
				return models.ApprovalRequest{}, err
			}

			teamID := input.Team.ID
			subjectType, subjectID := audit.SubjectRef("approval_request", req.ID)
			if _, err := audit.Record(tx, audit.Input{
				TeamID:      &teamID,
				ActorID:     actorID,
				Action:      "approval_request.created",
				SubjectType: subjectType,
				SubjectID:   subjectID,
				NewValues: map[string]any{
					"investor_agreement_id":  input.Agreement.ID,
					"request_type":           input.RequestType.String(),
					"trigger_type":           input.TriggerType.String(),
					"requested_amount_minor": input.RequestedAmountMinor,
					"currency":               input.Currency,
				},
			}); err != nil {
				return models.ApprovalRequest{}, err
			}

			if err := notifications.NotifyApprovalInvestor(tx, input.Team, req, "approval.created", "approval.created:"+strconv.FormatInt(req.ID, 10)); err != nil {
				return models.ApprovalRequest{}, err
			}

			if OnApprovalRequested != nil {
				reqID := req.ID
				hook := OnApprovalRequested
				if err := db.AfterCommit(tx, func(commitCtx context.Context) error {
					return hook(commitCtx, reqID)
				}); err != nil {
					return models.ApprovalRequest{}, err
				}
			}
		}

		if input.SubjectTable != "" {
			if _, err := db.Table(input.SubjectTable).
				Where("id", "=", input.SubjectID).
				Where("team_id", "=", input.Team.ID).
				Update(tx, db.Values{
					"investor_visibility_status": enums.InvestorVisibilityStatusPendingApproval.String(),
				}); err != nil {
				return models.ApprovalRequest{}, err
			}
		}

		return model.Fresh(tx, &req)
	})
}

var openApprovalStatuses = []string{
	enums.ApprovalRequestStatusPending.String(),
	enums.ApprovalRequestStatusClarificationRequested.String(),
}

// RequestExpenseApprovals mirrors App\Actions\Finance\RequestExpenseApprovals.
// changedCols tracks which columns were modified during a correction (empty when recording a new expense).
func RequestExpenseApprovals(
	ctx context.Context,
	team models.Team,
	actor models.User,
	expense models.Expense,
	correctionEventID *int64,
	changedCols map[string]bool,
) error {
	correcting := correctionEventID != nil
	amountChanged := changedCols["amount_minor"]
	refreshRelatedOverruns := correcting && expense.BudgetLineID != nil && amountChanged

	var agreement *models.InvestorAgreement
	if expense.InvestorAgreementID != nil {
		loaded, err := model.Query[models.InvestorAgreement]().
			WhereEq("team_id", team.ID).
			WhereEq("id", *expense.InvestorAgreementID).
			First(ctx)
		if err != nil && !isNotFound(err) {
			return err
		}
		if err == nil {
			agreement = &loaded
		}
	}

	var overrunMinor int64
	if (agreement != nil || refreshRelatedOverruns) && expense.BudgetLineID != nil {
		line, err := model.Query[models.BudgetLine]().
			WhereEq("team_id", team.ID).
			WhereEq("id", *expense.BudgetLineID).
			First(ctx)
		if err != nil && !isNotFound(err) {
			return err
		}
		if err == nil {
			overrunMinor, err = budgetLineOverrunMinor(ctx, team.ID, line)
			if err != nil {
				return err
			}
		}
	}

	if refreshRelatedOverruns && expense.BudgetLineID != nil {
		if err := refreshRelatedOverrunRequests(ctx, team, actor, *expense.BudgetLineID, overrunMinor, &expense.ID); err != nil {
			return err
		}
	}

	if agreement == nil {
		return nil
	}

	var approvals []models.ApprovalRequest
	if correcting {
		var err error
		approvals, err = model.Query[models.ApprovalRequest]().
			WhereEq("team_id", team.ID).
			WhereEq("subject_type", model.MorphName[models.Expense]()).
			WhereEq("subject_id", expense.ID).
			WhereIn("request_type", []string{
				enums.ApprovalRequestTypeExpense.String(),
				enums.ApprovalRequestTypeBudgetOverrun.String(),
			}).
			WhereNe("status", enums.ApprovalRequestStatusCancelled.String()).
			OrderByDesc("id").
			LockForUpdate().
			Get(ctx)
		if err != nil {
			return err
		}
	}

	returnForReview := correcting && (len(approvals) > 0 || expense.InvestorVisibilityStatus != enums.InvestorVisibilityStatusPrivate.String())

	for _, reqType := range []enums.ApprovalRequestType{
		enums.ApprovalRequestTypeExpense,
		enums.ApprovalRequestTypeBudgetOverrun,
	} {
		amountMinor := expense.AmountMinor
		applies := true
		if reqType == enums.ApprovalRequestTypeBudgetOverrun {
			amountMinor = overrunMinor
			applies = overrunMinor > 0
		}

		matching := make([]models.ApprovalRequest, 0)
		for _, a := range approvals {
			if a.RequestType == reqType.String() {
				matching = append(matching, a)
			}
		}

		var open *models.ApprovalRequest
		if applies {
			open = selectOpenApproval(matching, agreement.ID)
		}

		for i := range matching {
			if open != nil && matching[i].ID == open.ID {
				continue
			}
			if err := supersedeApprovalRequest(ctx, team, actor, &matching[i]); err != nil {
				return err
			}
		}

		if !applies {
			continue
		}

		if open != nil {
			materialChange := open.RequestedAmountMinor != amountMinor ||
				changedCols["description"] ||
				changedCols["incurred_on"] ||
				changedCols["vendor"] ||
				changedCols["amount_minor"]
			if err := model.Update(ctx, open, db.Values{
				"requested_amount_minor": amountMinor,
			}); err != nil {
				return err
			}
			open.RequestedAmountMinor = amountMinor
			if materialChange {
				eventKey := "expense.corrected:" + strconv.FormatInt(*correctionEventID, 10) + ":" + strconv.FormatInt(open.ID, 10)
				if err := notifications.NotifyApprovalInvestor(ctx, team, *open, "approval.updated", eventKey); err != nil {
					return err
				}
			}
			continue
		}

		if err := createExpenseApproval(ctx, team, actor, expense, *agreement, reqType, amountMinor, returnForReview); err != nil {
			return err
		}
	}

	return nil
}

// ReconcileBudgetLineOverruns mirrors RequestExpenseApprovals::reconcileBudgetLineOverruns.
func ReconcileBudgetLineOverruns(
	ctx context.Context,
	team models.Team,
	actor models.User,
	budgetLine models.BudgetLine,
	previousPlannedMinor int64,
) error {
	spentMinor, err := budgetLineSpentMinor(ctx, team.ID, budgetLine.ID)
	if err != nil {
		return err
	}

	previousOverrunMinor := max(int64(0), spentMinor-previousPlannedMinor)
	overrunMinor := max(int64(0), spentMinor-budgetLine.PlannedAmountMinor)

	if err := refreshRelatedOverrunRequests(ctx, team, actor, budgetLine.ID, overrunMinor, nil); err != nil {
		return err
	}

	if overrunMinor > previousOverrunMinor {
		return requestNewBudgetOverruns(ctx, team, actor, budgetLine, previousOverrunMinor, overrunMinor)
	}

	return nil
}

func createExpenseApproval(
	ctx context.Context,
	team models.Team,
	actor models.User,
	expense models.Expense,
	agreement models.InvestorAgreement,
	reqType enums.ApprovalRequestType,
	amountMinor int64,
	returnForReview bool,
) error {
	var category *models.ExpenseCategory
	cat, err := model.Query[models.ExpenseCategory]().
		WhereEq("team_id", team.ID).
		WhereEq("id", expense.ExpenseCategoryID).
		First(ctx)
	if err == nil {
		category = &cat
	} else if !isNotFound(err) {
		return err
	}

	var phase *models.FundingPhase
	if expense.FundingPhaseID != nil {
		fp, err := model.Query[models.FundingPhase]().
			WhereEq("team_id", team.ID).
			WhereEq("id", *expense.FundingPhaseID).
			First(ctx)
		if err == nil {
			phase = &fp
		} else if !isNotFound(err) {
			return err
		}
	}

	var farmType *string
	farm, err := model.Find[models.Farm](ctx, expense.FarmID)
	if err != nil {
		return err
	}
	ft := farm.FarmType
	farmType = &ft

	requirement, err := DetermineInvestorApprovalRequirement(ctx, team, &agreement, reqType, amountMinor, category, phase, farmType)
	if err != nil {
		return err
	}

	if !requirement.Required && !returnForReview {
		return nil
	}

	comment := requirement.Reason
	if !requirement.Required {
		comment = "A corrected expense requires investor review."
	}

	_, err = CreateApprovalRequest(ctx, CreateApprovalRequestInput{
		Team:                 team,
		Agreement:            agreement,
		Actor:                &actor,
		SubjectType:          model.MorphName[models.Expense](),
		SubjectID:            expense.ID,
		SubjectTable:         "expenses",
		SubjectFarmID:        int64PtrVal(expense.FarmID),
		SubjectCycleID:       expense.ProductionCycleID,
		RequestType:          reqType,
		TriggerType:          requirement.TriggerType,
		RequestedAmountMinor: amountMinor,
		Currency:             expense.Currency,
		Rule:                 requirement.Rule,
		Category:             category,
		ThresholdAmountMinor: requirement.ThresholdAmountMinor,
		Comment:              &comment,
	})
	return err
}

func requestNewBudgetOverruns(
	ctx context.Context,
	team models.Team,
	actor models.User,
	budgetLine models.BudgetLine,
	previousOverrunMinor int64,
	overrunMinor int64,
) error {
	expenseMorph := model.MorphName[models.Expense]()

	expenses, err := model.Query[models.Expense]().
		WhereEq("team_id", team.ID).
		WhereEq("budget_line_id", budgetLine.ID).
		WhereIn("status", enums.ExpenseStatusSpendableValues()).
		WhereNotNull("investor_agreement_id").
		OrderBy("id").
		LockForUpdate().
		Get(ctx)
	if err != nil {
		return err
	}

	for _, expense := range expenses {
		agreement, err := model.Query[models.InvestorAgreement]().
			WhereEq("team_id", team.ID).
			WhereEq("id", *expense.InvestorAgreementID).
			First(ctx)
		if err != nil {
			if isNotFound(err) {
				continue
			}
			return err
		}

		hasOpen, err := model.Query[models.ApprovalRequest]().
			WhereEq("team_id", team.ID).
			WhereEq("investor_agreement_id", agreement.ID).
			WhereEq("subject_type", expenseMorph).
			WhereEq("subject_id", expense.ID).
			WhereEq("request_type", enums.ApprovalRequestTypeBudgetOverrun.String()).
			WhereIn("status", openApprovalStatuses).
			Exists(ctx)
		if err != nil {
			return err
		}
		if hasOpen {
			continue
		}

		decision, err := model.Query[models.ApprovalRequest]().
			WhereEq("team_id", team.ID).
			WhereEq("investor_agreement_id", agreement.ID).
			WhereEq("subject_type", expenseMorph).
			WhereEq("subject_id", expense.ID).
			WhereEq("request_type", enums.ApprovalRequestTypeBudgetOverrun.String()).
			WhereIn("status", []string{
				enums.ApprovalRequestStatusApproved.String(),
				enums.ApprovalRequestStatusRejected.String(),
			}).
			OrderByDesc("id").
			First(ctx)
		var reviewedMinor int64
		if err == nil {
			if decision.ApprovedAmountMinor != nil {
				reviewedMinor = *decision.ApprovedAmountMinor
			} else {
				reviewedMinor = decision.RequestedAmountMinor
			}
		} else if !isNotFound(err) {
			return err
		}

		if previousOverrunMinor > 0 && overrunMinor <= reviewedMinor {
			continue
		}

		awaitsClarification := expense.InvestorVisibilityStatus == enums.InvestorVisibilityStatusClarificationRequested.String()
		if err := createExpenseApproval(ctx, team, actor, expense, agreement, enums.ApprovalRequestTypeBudgetOverrun, overrunMinor, false); err != nil {
			return err
		}

		if awaitsClarification {
			if err := model.Update(ctx, &expense, db.Values{
				"investor_visibility_status": enums.InvestorVisibilityStatusClarificationRequested.String(),
			}); err != nil {
				return err
			}
		}
	}

	return nil
}

func refreshRelatedOverrunRequests(
	ctx context.Context,
	team models.Team,
	actor models.User,
	budgetLineID int64,
	overrunMinor int64,
	correctedExpenseID *int64,
) error {
	expenseMorph := model.MorphName[models.Expense]()

	query := model.Query[models.Expense]().
		WhereEq("team_id", team.ID).
		WhereEq("budget_line_id", budgetLineID)
	if correctedExpenseID != nil {
		query = query.WhereNe("id", *correctedExpenseID)
	}
	relatedExpenses, err := query.OrderBy("id").LockForUpdate().Get(ctx)
	if err != nil {
		return err
	}

	for _, related := range relatedExpenses {
		if related.InvestorAgreementID == nil {
			continue
		}

		hasOpenOverrun, err := model.Query[models.ApprovalRequest]().
			WhereEq("team_id", team.ID).
			WhereEq("investor_agreement_id", *related.InvestorAgreementID).
			WhereEq("subject_type", expenseMorph).
			WhereEq("subject_id", related.ID).
			WhereEq("request_type", enums.ApprovalRequestTypeBudgetOverrun.String()).
			WhereIn("status", openApprovalStatuses).
			Exists(ctx)
		if err != nil {
			return err
		}
		if !hasOpenOverrun {
			continue
		}

		approvals, err := model.Query[models.ApprovalRequest]().
			WhereEq("team_id", team.ID).
			WhereEq("investor_agreement_id", *related.InvestorAgreementID).
			WhereEq("subject_type", expenseMorph).
			WhereEq("subject_id", related.ID).
			WhereIn("request_type", []string{
				enums.ApprovalRequestTypeExpense.String(),
				enums.ApprovalRequestTypeBudgetOverrun.String(),
			}).
			WhereNe("status", enums.ApprovalRequestStatusCancelled.String()).
			OrderByDesc("id").
			LockForUpdate().
			Get(ctx)
		if err != nil {
			return err
		}

		var mutatedOverruns int
		for i := range approvals {
			req := &approvals[i]
			if req.RequestType != enums.ApprovalRequestTypeBudgetOverrun.String() {
				continue
			}
			if req.Status != enums.ApprovalRequestStatusPending.String() && req.Status != enums.ApprovalRequestStatusClarificationRequested.String() {
				continue
			}
			if overrunMinor > 0 && req.RequestedAmountMinor == overrunMinor {
				continue
			}

			mutatedOverruns++
			if overrunMinor == 0 {
				if err := supersedeApprovalRequest(ctx, team, actor, req); err != nil {
					return err
				}
				continue
			}

			prevMinor := req.RequestedAmountMinor
			if err := model.Update(ctx, req, db.Values{
				"requested_amount_minor": overrunMinor,
			}); err != nil {
				return err
			}
			req.RequestedAmountMinor = overrunMinor

			meta := map[string]any{"budget_line_id": budgetLineID}
			if correctedExpenseID != nil {
				meta = map[string]any{"corrected_expense_id": *correctedExpenseID}
			}

			teamID := team.ID
			actorID := actor.ID
			subjectType, subjectID := audit.SubjectRef("approval_request", req.ID)
			event, err := audit.Record(ctx, audit.Input{
				TeamID:      &teamID,
				ActorID:     &actorID,
				Action:      "approval_request.revised",
				SubjectType: subjectType,
				SubjectID:   subjectID,
				OldValues:   map[string]any{"requested_amount_minor": prevMinor},
				NewValues:   map[string]any{"requested_amount_minor": overrunMinor},
				Metadata:    meta,
			})
			if err != nil {
				return err
			}
			if err := notifications.NotifyApprovalInvestor(ctx, team, *req, "approval.updated", "approval_request.revised:"+strconv.FormatInt(event.ID, 10)); err != nil {
				return err
			}
		}

		if overrunMinor == 0 && mutatedOverruns > 0 {
			if err := restoreRelatedVisibility(ctx, team, actor, related, approvals); err != nil {
				return err
			}
		}
	}

	return nil
}

func restoreRelatedVisibility(
	ctx context.Context,
	team models.Team,
	actor models.User,
	expense models.Expense,
	approvals []models.ApprovalRequest,
) error {
	seenTypes := make(map[string]struct{})
	statuses := make(map[string]bool)
	for _, a := range approvals {
		if a.Status == enums.ApprovalRequestStatusCancelled.String() {
			continue
		}
		if _, exists := seenTypes[a.RequestType]; exists {
			continue
		}
		seenTypes[a.RequestType] = struct{}{}
		statuses[a.Status] = true
	}

	var visibility string
	switch {
	case statuses[enums.ApprovalRequestStatusClarificationRequested.String()]:
		visibility = enums.InvestorVisibilityStatusClarificationRequested.String()
	case statuses[enums.ApprovalRequestStatusPending.String()]:
		visibility = enums.InvestorVisibilityStatusPendingApproval.String()
	case statuses[enums.ApprovalRequestStatusRejected.String()]:
		visibility = enums.InvestorVisibilityStatusRejected.String()
	case statuses[enums.ApprovalRequestStatusApproved.String()]:
		visibility = enums.InvestorVisibilityStatusApproved.String()
	default:
		var err error
		visibility, err = recordedExpenseVisibility(ctx, team.ID, expense.ID)
		if err != nil {
			return err
		}
	}

	if expense.InvestorVisibilityStatus == visibility {
		return nil
	}

	previous := expense.InvestorVisibilityStatus
	if err := model.Update(ctx, &expense, db.Values{
		"investor_visibility_status": visibility,
	}); err != nil {
		return err
	}

	teamID := team.ID
	actorID := actor.ID
	subjectType, subjectID := audit.SubjectRef("expense", expense.ID)
	_, err := audit.Record(ctx, audit.Input{
		TeamID:      &teamID,
		ActorID:     &actorID,
		Action:      "expense.investor_visibility_reconciled",
		SubjectType: subjectType,
		SubjectID:   subjectID,
		OldValues:   map[string]any{"investor_visibility_status": previous},
		NewValues:   map[string]any{"investor_visibility_status": visibility},
	})
	return err
}

func recordedExpenseVisibility(ctx context.Context, teamID, expenseID int64) (string, error) {
	recording, err := model.Query[models.AuditEvent]().
		WhereEq("team_id", teamID).
		WhereEq("subject_type", model.MorphName[models.Expense]()).
		WhereEq("subject_id", expenseID).
		WhereEq("action", "expense.recorded").
		OrderBy("id").
		First(ctx)
	if err != nil {
		if isNotFound(err) {
			return enums.InvestorVisibilityStatusPrivate.String(), nil
		}
		return "", err
	}

	if recording.NewValues != nil {
		if v, ok := recording.NewValues.V["investor_visibility_status"].(string); ok && v == enums.InvestorVisibilityStatusApproved.String() {
			return enums.InvestorVisibilityStatusApproved.String(), nil
		}
	}
	return enums.InvestorVisibilityStatusPrivate.String(), nil
}

func supersedeApprovalRequest(ctx context.Context, team models.Team, actor models.User, req *models.ApprovalRequest) error {
	oldStatus := req.Status
	if err := model.Update(ctx, req, db.Values{
		"status": enums.ApprovalRequestStatusCancelled.String(),
	}); err != nil {
		return err
	}
	req.Status = enums.ApprovalRequestStatusCancelled.String()

	teamID := team.ID
	actorID := actor.ID
	subjectType, subjectID := audit.SubjectRef("approval_request", req.ID)
	_, err := audit.Record(ctx, audit.Input{
		TeamID:      &teamID,
		ActorID:     &actorID,
		Action:      "approval_request.superseded",
		SubjectType: subjectType,
		SubjectID:   subjectID,
		OldValues:   map[string]any{"status": oldStatus},
		NewValues:   map[string]any{"status": enums.ApprovalRequestStatusCancelled.String()},
	})
	return err
}

func selectOpenApproval(approvals []models.ApprovalRequest, agreementID int64) *models.ApprovalRequest {
	for i := range approvals {
		if approvals[i].InvestorAgreementID == agreementID && approvals[i].Status == enums.ApprovalRequestStatusClarificationRequested.String() {
			return &approvals[i]
		}
	}
	for i := range approvals {
		if approvals[i].InvestorAgreementID == agreementID && approvals[i].Status == enums.ApprovalRequestStatusPending.String() {
			return &approvals[i]
		}
	}
	return nil
}

func budgetLineOverrunMinor(ctx context.Context, teamID int64, line models.BudgetLine) (int64, error) {
	spent, err := budgetLineSpentMinor(ctx, teamID, line.ID)
	if err != nil {
		return 0, err
	}
	return max(int64(0), spent-line.PlannedAmountMinor), nil
}

func budgetLineSpentMinor(ctx context.Context, teamID, budgetLineID int64) (int64, error) {
	type sumRow struct {
		Total int64 `db:"total"`
	}
	var row sumRow
	if err := db.Table("expenses").
		SelectRaw("COALESCE(SUM(amount_minor), 0) AS total").
		Where("team_id", "=", teamID).
		Where("budget_line_id", "=", budgetLineID).
		WhereIn("status", enums.ExpenseStatusSpendableValues()).
		FirstInto(ctx, &row); err != nil {
		return 0, err
	}
	return row.Total, nil
}
