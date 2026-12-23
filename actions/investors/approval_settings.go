package investors

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/actions/audit"
	"app/actions/teams"
	"app/enums"
	"app/models"
	"app/support"
)

const (
	// DefaultApprovalCurrency is the default currency for approval threshold settings.
	DefaultApprovalCurrency = "NGN"
	// DefaultExpenseThresholdMinor is 500,000.00 in minor units.
	DefaultExpenseThresholdMinor int64 = 50_000_000
)

// ApprovalSettings holds resolved team-level investor approval threshold configuration.
type ApprovalSettings struct {
	Currency              string `json:"currency"`
	ExpenseThresholdMinor int64  `json:"expenseThresholdMinor"`
	ExpenseThreshold      string `json:"expenseThreshold"`
}

// ResolveApprovalSettings mirrors App\Actions\Investors\ResolveInvestorApprovalSettings.
func ResolveApprovalSettings(ctx context.Context, team models.Team) (ApprovalSettings, error) {
	setting, err := model.Query[models.TeamSetting]().
		WhereEq("team_id", team.ID).
		WhereEq("setting_group", "approvals").
		WhereEq("setting_key", "investor_expense_threshold").
		First(ctx)
	if err != nil && !isNotFound(err) {
		return ApprovalSettings{}, err
	}

	var rawCurrency string
	thresholdMinor := DefaultExpenseThresholdMinor
	if err == nil && setting.Value.V != nil {
		if c, ok := setting.Value.V["currency"].(string); ok {
			rawCurrency = c
		}
		switch v := setting.Value.V["threshold_amount_minor"].(type) {
		case float64:
			thresholdMinor = int64(v)
		case int64:
			thresholdMinor = v
		case int:
			thresholdMinor = int64(v)
		}
	}

	currency, err := support.NormalizeCurrency(rawCurrency, DefaultApprovalCurrency)
	if err != nil {
		currency = DefaultApprovalCurrency
	}

	return ApprovalSettings{
		Currency:              currency,
		ExpenseThresholdMinor: thresholdMinor,
		ExpenseThreshold:      support.ToDecimal(thresholdMinor),
	}, nil
}

// UpdateApprovalSettings mirrors App\Actions\Investors\UpdateInvestorApprovalSettings.
func UpdateApprovalSettings(
	ctx context.Context,
	team models.Team,
	actor models.User,
	currency string,
	thresholdAmountMinor int64,
	reason *string,
) (models.ApprovalRule, error) {
	var result models.ApprovalRule

	err := db.Transaction(ctx, func(txCtx context.Context) error {
		normalizedCurrency, err := support.NormalizeCurrency(currency, DefaultApprovalCurrency)
		if err != nil {
			return NewValidationError("currency", "Currency must be a three-letter ISO code.")
		}

		teamCopy := team
		actorCopy := actor
		if _, err := teams.UpdateTeamSetting(
			txCtx,
			&teamCopy,
			&actorCopy,
			"approvals",
			"investor_expense_threshold",
			map[string]any{
				"currency":               normalizedCurrency,
				"threshold_amount_minor": thresholdAmountMinor,
			},
			reason,
		); err != nil {
			return err
		}

		existing, err := model.Query[models.ApprovalRule]().
			WhereEq("team_id", team.ID).
			WhereEq("request_type", enums.ApprovalRequestTypeExpense.String()).
			WhereEq("trigger_type", enums.ApprovalTriggerTypeThreshold.String()).
			WhereNull("investor_agreement_id").
			WhereNull("expense_category_id").
			First(txCtx)
		if err != nil && !isNotFound(err) {
			return err
		}

		oldValues := map[string]any{}
		active := true
		if err == nil {
			isActive := false
			if existing.IsActive != nil {
				isActive = *existing.IsActive
			}
			oldValues = map[string]any{
				"threshold_amount_minor": existing.ThresholdAmountMinor,
				"currency":               existing.Currency,
				"is_active":              isActive,
			}

			threshold := thresholdAmountMinor
			if updErr := model.Update(txCtx, &existing, db.Values{
				"threshold_amount_minor": threshold,
				"currency":               normalizedCurrency,
				"is_active":              active,
			}); updErr != nil {
				return updErr
			}
			existing.ThresholdAmountMinor = &threshold
			existing.Currency = normalizedCurrency
			existing.IsActive = &active
			result = existing
		} else {
			threshold := thresholdAmountMinor
			actorID := actor.ID
			rule := models.ApprovalRule{
				TeamID:               team.ID,
				Name:                 "Default investor expense threshold",
				RequestType:          enums.ApprovalRequestTypeExpense.String(),
				TriggerType:          enums.ApprovalTriggerTypeThreshold.String(),
				ThresholdAmountMinor: &threshold,
				Currency:             normalizedCurrency,
				IsActive:             &active,
				CreatedByID:          &actorID,
			}
			if createErr := model.Create(txCtx, &rule); createErr != nil {
				return createErr
			}
			result = rule
		}

		teamID := team.ID
		actorID := actor.ID
		subjectType, subjectID := audit.SubjectRef(model.MorphName[models.ApprovalRule](), result.ID)
		_, err = audit.Record(txCtx, audit.Input{
			TeamID:      &teamID,
			ActorID:     &actorID,
			Action:      "approval_rule.updated",
			SubjectType: subjectType,
			SubjectID:   subjectID,
			OldValues:   oldValues,
			NewValues: map[string]any{
				"threshold_amount_minor": thresholdAmountMinor,
				"currency":               normalizedCurrency,
				"is_active":              true,
			},
			Reason: reason,
		})
		return err
	})
	if err != nil {
		return models.ApprovalRule{}, err
	}

	return result, nil
}

// UpdateExpenseCategoryInvestorApproval mirrors App\Actions\Investors\UpdateExpenseCategoryInvestorApproval.
func UpdateExpenseCategoryInvestorApproval(
	ctx context.Context,
	team models.Team,
	category models.ExpenseCategory,
	actor models.User,
	requiresApproval bool,
	reason *string,
) (models.ExpenseCategory, error) {
	if category.TeamID != team.ID {
		return models.ExpenseCategory{}, ErrNotFound
	}

	var result models.ExpenseCategory
	err := db.Transaction(ctx, func(txCtx context.Context) error {
		locked, err := model.Query[models.ExpenseCategory]().
			WhereEq("team_id", team.ID).
			WhereEq("id", category.ID).
			LockForUpdate().
			First(txCtx)
		if err != nil {
			if isNotFound(err) {
				return ErrNotFound
			}
			return err
		}

		oldVal := locked.RequiresInvestorApproval
		if err := model.Update(txCtx, &locked, db.Values{
			"requires_investor_approval": requiresApproval,
		}); err != nil {
			return err
		}
		locked.RequiresInvestorApproval = requiresApproval
		result = locked

		if oldVal != requiresApproval {
			teamID := team.ID
			actorID := actor.ID
			subjectType, subjectID := audit.SubjectRef(model.MorphName[models.ExpenseCategory](), locked.ID)
			_, err = audit.Record(txCtx, audit.Input{
				TeamID:      &teamID,
				ActorID:     &actorID,
				Action:      "expense_category.investor_approval_updated",
				SubjectType: subjectType,
				SubjectID:   subjectID,
				OldValues:   map[string]any{"requires_investor_approval": oldVal},
				NewValues:   map[string]any{"requires_investor_approval": requiresApproval},
				Reason:      reason,
			})
			return err
		}
		return nil
	})
	if err != nil {
		return models.ExpenseCategory{}, err
	}

	return result, nil
}
