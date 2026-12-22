package classifiers

import (
	"context"
	"errors"
	"time"

	"go.laravel.com/ai"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/enums"
	"app/models"
	"app/support"
)

var approvalRiskLevels = []string{
	"Low: routine, well-described request consistent with category and normal spend.",
	"Moderate: minor ambiguity or slightly elevated spend worth a quick check.",
	"Elevated: noticeable anomaly, vague description, category mismatch, or potential split.",
	"High: strong anomaly, unclear justification, or probable split/policy concern.",
}

var approvalRiskLabels = []string{"Low", "Moderate", "Elevated", "High"}

// AssessApprovalRisk classifies an approval request and persists ai_risk_assessment JSON.
func AssessApprovalRisk(ctx context.Context, req *models.ApprovalRequest) error {
	if req == nil {
		return nil
	}

	subjectPayload, excludeExpenseID, err := serializeApprovalSubject(ctx, *req)
	if err != nil {
		return err
	}

	recentExpenses := make([]map[string]any, 0)
	if req.FarmID != nil {
		cutoff := date.Today(ctx).AddDays(-7).String()
		q := model.Query[models.Expense]().
			WhereEq("team_id", req.TeamID).
			WhereEq("farm_id", *req.FarmID).
			Where("incurred_on", ">=", cutoff).
			OrderByDesc("incurred_on").
			Limit(10)
		if excludeExpenseID > 0 {
			q = q.Where("id", "!=", excludeExpenseID)
		}

		rows, err := q.Get(ctx)
		if err != nil {
			return err
		}
		recentExpenses = make([]map[string]any, 0, len(rows))
		for _, exp := range rows {
			recentExpenses = append(recentExpenses, map[string]any{
				"id":          exp.ID,
				"incurred_on": exp.IncurredOn.String(),
				"category_id": exp.ExpenseCategoryID,
				"vendor":      exp.Vendor,
				"description": exp.Description,
				"amount":      support.ToDecimal(exp.AmountMinor),
				"currency":    exp.Currency,
			})
		}
	}

	var thresholdAmount any
	if req.ThresholdAmountMinor != nil {
		thresholdAmount = support.ToDecimal(*req.ThresholdAmountMinor)
	}

	pending := ai.ClassifyJSON(map[string]any{
		"request_type":                 req.RequestType,
		"trigger_type":                 req.TriggerType,
		"requested_amount":             support.ToDecimal(req.RequestedAmountMinor),
		"threshold_amount":             thresholdAmount,
		"currency":                     req.Currency,
		"requester_comment":            req.RequesterComment,
		"subject":                      subjectPayload,
		"recent_same_farm_expenses_7d": recentExpenses,
	}).
		Score("risk_level", "Assess the financial and governance review risk level for this investor approval request.", approvalRiskLevels...).
		Boolean("category_mismatch", "Does the expense or request description seem mismatched with its assigned expense category or subject type?").
		Boolean("unusual_description", "Is the description overly vague, generic, or unusual relative to the requested amount?").
		Boolean("possible_split_expense", "Does this request appear to be split from recent same-farm expenses (e.g., similar vendor/description just below the approval threshold)?")

	teamID := req.TeamID
	resp, err := Run(
		ctx,
		pending,
		enums.AiUsageFeatureApprovalRiskAssessment,
		&teamID,
		req.RequestedByID,
		"App\\Ai\\Classifiers\\AssessApprovalRisk",
		map[string]any{
			"approval_request_id": req.ID,
		},
		0,
	)
	if err != nil || resp == nil {
		return err
	}

	riskLevel := 0
	var riskScore any
	if ans, err := resp.Result.Score("risk_level"); err == nil {
		riskLevel = scoreLevel(ans, len(approvalRiskLabels)-1)
		riskScore = roundTo(ans.Score, 3)
	}
	riskLabel := "Low"
	if riskLevel >= 0 && riskLevel < len(approvalRiskLabels) {
		riskLabel = approvalRiskLabels[riskLevel]
	}

	flags := make([]string, 0, 3)
	if ans, err := resp.Result.Boolean("category_mismatch"); err == nil && ans.IsTrueAbove(0.65) {
		flags = append(flags, "category_mismatch")
	}
	if ans, err := resp.Result.Boolean("unusual_description"); err == nil && ans.IsTrueAbove(0.65) {
		flags = append(flags, "unusual_description")
	}
	if ans, err := resp.Result.Boolean("possible_split_expense"); err == nil && ans.IsTrueAbove(0.65) {
		flags = append(flags, "possible_split_expense")
	}

	assessment := map[string]any{
		"risk_level":  riskLevel,
		"risk_label":  riskLabel,
		"risk_score":  riskScore,
		"flags":       flags,
		"assessed_at": date.Now(ctx).UTC().Format(time.RFC3339),
	}

	if err := model.Update(ctx, req, db.Values{
		"ai_risk_assessment": db.JSON[map[string]any]{V: assessment},
	}); err != nil {
		return err
	}
	req.AIRiskAssessment = &db.JSON[map[string]any]{V: assessment}
	return nil
}

func serializeApprovalSubject(ctx context.Context, req models.ApprovalRequest) (map[string]any, int64, error) {
	if req.SubjectType == nil || req.SubjectID == nil || *req.SubjectID <= 0 {
		return map[string]any{}, 0, nil
	}

	subjectType := *req.SubjectType
	subjectID := *req.SubjectID

	switch subjectType {
	case model.MorphName[models.Expense](), "App\\Models\\Expense":
		expense, err := model.Query[models.Expense]().With("expense_category").WhereEq("id", subjectID).First(ctx)
		if err != nil {
			if _, missing := errors.AsType[*db.NotFoundError](err); missing {
				return map[string]any{}, 0, nil
			}
			return nil, 0, err
		}
		categoryName := ""
		if expense.ExpenseCategory != nil {
			categoryName = expense.ExpenseCategory.Name
		}
		return map[string]any{
			"type":          "expense",
			"incurred_on":   expense.IncurredOn.String(),
			"vendor":        expense.Vendor,
			"description":   expense.Description,
			"category_name": categoryName,
			"amount":        support.ToDecimal(expense.AmountMinor),
		}, expense.ID, nil

	case model.MorphName[models.FundingPhase](), "App\\Models\\FundingPhase":
		phase, err := model.Find[models.FundingPhase](ctx, subjectID)
		if err != nil {
			if _, missing := errors.AsType[*db.NotFoundError](err); missing {
				return map[string]any{}, 0, nil
			}
			return nil, 0, err
		}
		var expectedOn any
		if phase.ExpectedOn != nil {
			expectedOn = phase.ExpectedOn.String()
		}
		return map[string]any{
			"type":        "funding_phase",
			"name":        phase.Name,
			"milestone":   phase.Milestone,
			"expected_on": expectedOn,
			"notes":       phase.Notes,
		}, 0, nil

	case model.MorphName[models.ProductionPlanChange](), "App\\Models\\ProductionPlanChange":
		pc, err := model.Find[models.ProductionPlanChange](ctx, subjectID)
		if err != nil {
			if _, missing := errors.AsType[*db.NotFoundError](err); missing {
				return map[string]any{}, 0, nil
			}
			return nil, 0, err
		}
		return map[string]any{
			"type":        "plan_change",
			"change_type": pc.ChangeType,
			"reason":      pc.Reason,
			"impact":      pc.Impact,
		}, 0, nil
	}

	return map[string]any{}, 0, nil
}
