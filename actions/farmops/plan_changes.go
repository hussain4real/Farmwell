package farmops

import (
	"context"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/actions/audit"
	"app/actions/investors"
	"app/enums"
	"app/models"
)

// RecordProductionPlanChangeInput holds validated attributes for a cycle plan change.
type RecordProductionPlanChangeInput struct {
	ChangeType               string
	Reason                   string
	Impact                   string
	InvestorSafeSummary      *string
	InvestorAgreementID      *int64
	InvestorVisibilityStatus string
	OldValues                map[string]any
	NewValues                map[string]any
}

// RecordProductionPlanChange records a reasoned plan change, advances plan_version atomically,
// writes an audit event, and invokes OnProductionPlanChangeRecorded when linked to an investor agreement.
func RecordProductionPlanChange(ctx context.Context, team models.Team, cycle models.ProductionCycle, actor models.User, input RecordProductionPlanChangeInput) (models.ProductionPlanChange, error) {
	if cycle.TeamID != team.ID {
		return models.ProductionPlanChange{}, &db.NotFoundError{Table: "production_cycles"}
	}

	visibility := strings.TrimSpace(input.InvestorVisibilityStatus)
	if visibility == "" {
		visibility = enums.InvestorVisibilityStatusPrivate.String()
	}

	var planChange models.ProductionPlanChange
	err := db.Transaction(ctx, func(txCtx context.Context) error {
		locked, err := model.Query[models.ProductionCycle]().
			With("farm").
			WhereEq("team_id", team.ID).
			WhereEq("id", cycle.ID).
			LockForUpdate().
			First(txCtx)
		if err != nil {
			return err
		}

		if err := requireOptionalAgreementInFarm(txCtx, team.ID, locked.FarmID, &locked.ID, int64PtrVal(input.InvestorAgreementID), "investor_agreement_id"); err != nil {
			return err
		}

		nextVersion := locked.PlanVersion + 1
		oldValues := cloneMap(input.OldValues)
		oldValues["plan_version"] = locked.PlanVersion
		// Match PHP merge order: [...['plan_version' => old], ...$requestOldValues]
		for k, v := range input.OldValues {
			oldValues[k] = v
		}

		newValues := cloneMap(input.NewValues)
		newValues["plan_version"] = nextVersion

		if err := model.Update(txCtx, &locked, db.Values{"plan_version": nextVersion}); err != nil {
			return err
		}

		oldJSON := db.NewJSON(oldValues)
		newJSON := db.NewJSON(newValues)
		planChange = models.ProductionPlanChange{
			TeamID:                   team.ID,
			ProductionCycleID:        locked.ID,
			InvestorAgreementID:      int64PtrVal(input.InvestorAgreementID),
			ActorID:                  &actor.ID,
			ChangeType:               input.ChangeType,
			Reason:                   strings.TrimSpace(input.Reason),
			Impact:                   strings.TrimSpace(input.Impact),
			InvestorSafeSummary:      strPtrOrNil(input.InvestorSafeSummary),
			InvestorVisibilityStatus: visibility,
			OldValues:                &oldJSON,
			NewValues:                &newJSON,
		}
		if err := model.Create(txCtx, &planChange); err != nil {
			return err
		}

		auditNew := cloneMap(newValues)
		auditNew["production_cycle_id"] = locked.ID
		auditNew["change_type"] = planChange.ChangeType
		auditNew["impact"] = planChange.Impact

		reason := planChange.Reason
		subjectType, subjectID := audit.SubjectRef("production_plan_change", planChange.ID)
		if _, err := audit.Record(txCtx, audit.Input{
			TeamID:      &team.ID,
			ActorID:     &actor.ID,
			Action:      "production_plan_change.recorded",
			SubjectType: subjectType,
			SubjectID:   subjectID,
			OldValues:   oldValues,
			NewValues:   auditNew,
			Reason:      &reason,
		}); err != nil {
			return err
		}

		if planChange.InvestorAgreementID != nil {
			agreement, err := model.Query[models.InvestorAgreement]().
				WhereEq("team_id", team.ID).
				WhereEq("id", *planChange.InvestorAgreementID).
				First(txCtx)
			if err != nil {
				return err
			}
			farmType := locked.FarmType
			if locked.Farm != nil {
				farmType = locked.Farm.FarmType
			}
			if OnProductionPlanChangeRecorded != nil {
				if err := OnProductionPlanChangeRecorded(txCtx, team, planChange, agreement, actor, farmType); err != nil {
					return err
				}
			} else {
				req, err := investors.DetermineApprovalRequirement(txCtx, investors.ApprovalRequirementInput{
					Team:        team,
					Agreement:   &agreement,
					RequestType: enums.ApprovalRequestTypePlanChange,
					AmountMinor: 0,
					FarmType:    &farmType,
				})
				if err != nil {
					return err
				}
				var ruleID *int64
				if req.Rule != nil {
					ruleID = &req.Rule.ID
				}
				var comment *string
				if req.Reason != "" {
					comment = &req.Reason
				}
				if _, err := investors.CreateApprovalRequest(txCtx, investors.CreateApprovalRequestInput{
					Team:                 team,
					Agreement:            agreement,
					Actor:                &actor,
					SubjectType:          model.MorphName[models.ProductionPlanChange](),
					SubjectID:            planChange.ID,
					FarmID:               &locked.FarmID,
					ProductionCycleID:    &locked.ID,
					RequestType:          enums.ApprovalRequestTypePlanChange,
					TriggerType:          req.TriggerType,
					RequestedAmountMinor: 0,
					Currency:             agreement.Currency,
					RuleID:               ruleID,
					ThresholdAmountMinor: req.ThresholdAmountMinor,
					Comment:              comment,
				}); err != nil {
					return err
				}
			}
		}

		return nil
	})
	if err != nil {
		return models.ProductionPlanChange{}, err
	}

	return planChange, nil
}
