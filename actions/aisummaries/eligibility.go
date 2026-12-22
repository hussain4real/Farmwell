package aisummaries

import (
	"context"
	"encoding/json"
	"strconv"

	"go.laravel.com/model"

	"app/enums"
	"app/models"
)

// PublishedFor returns a query for published investor progress summaries belonging to agreement.
func PublishedFor(agreement models.InvestorAgreement) *model.Builder[models.AiSummary] {
	return model.Query[models.AiSummary]().
		WhereEq("team_id", agreement.TeamID).
		WhereEq("investor_agreement_id", agreement.ID).
		WhereEq("type", "investor_progress").
		WhereEq("status", "published").
		WhereNotNull("final_text").
		WhereNotNull("published_at").
		OrderByDesc("published_at").
		OrderByDesc("id")
}

// ForStatement returns the latest current published investor progress summary whose snapshot dates
// all lie within [start, end].
func ForStatement(ctx context.Context, agreement models.InvestorAgreement, start, end string, summaryID *int64) (*models.AiSummary, error) {
	q := PublishedFor(agreement)
	if summaryID != nil {
		q = q.WhereEq("id", *summaryID)
	}

	candidates, err := q.Get(ctx)
	if err != nil {
		return nil, err
	}

	for i := range candidates {
		summary := candidates[i]
		current, err := IsCurrent(ctx, summary, agreement, false)
		if err != nil {
			return nil, err
		}
		if !current || summary.SourceSnapshot == nil {
			continue
		}
		allInRange := true
		for _, source := range summary.SourceSnapshot.V {
			dateStr, _ := source["date"].(string)
			if dateStr < start || dateStr > end {
				allInRange = false
				break
			}
		}
		if allInRange {
			return &candidates[i], nil
		}
	}

	return nil, nil
}

// IsCurrent reports whether summary still matches the live agreement context and underlying farm activities.
func IsCurrent(ctx context.Context, summary models.AiSummary, agreement models.InvestorAgreement, lock bool) (bool, error) {
	if summary.Type != "investor_progress" ||
		summary.TeamID != agreement.TeamID ||
		summary.InvestorAgreementID == nil ||
		*summary.InvestorAgreementID != agreement.ID {
		return false, nil
	}

	if agreement.Status != enums.InvestorAgreementStatusActive.String() &&
		agreement.Status != enums.InvestorAgreementStatusCompleted.String() {
		return false, nil
	}

	if summary.GenerationContext == nil || !matchesGenerationContext(summary.GenerationContext.V, agreement) {
		return false, nil
	}

	if summary.SourceSnapshot == nil || len(summary.SourceSnapshot.V) == 0 {
		return false, nil
	}

	snapshot := summary.SourceSnapshot.V
	seen := make(map[int64]struct{}, len(snapshot))
	ids := make([]int64, 0, len(snapshot))
	for _, rec := range snapshot {
		id, ok := toInt64(rec["id"])
		if !ok || id <= 0 {
			return false, nil
		}
		if _, dup := seen[id]; dup {
			return false, nil
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}

	q := model.Query[models.FarmActivity]().
		WhereEq("team_id", agreement.TeamID).
		WhereEq("farm_id", agreement.FarmID).
		WhereNotNull("investor_safe_summary").
		WhereIn("id", ids)
	if agreement.ProductionCycleID != nil {
		q = q.WhereEq("production_cycle_id", *agreement.ProductionCycleID)
	}
	if lock {
		q = q.LockForUpdate()
	}

	activities, err := q.Get(ctx)
	if err != nil {
		return false, err
	}

	byID := make(map[int64]models.FarmActivity, len(activities))
	for _, a := range activities {
		byID[a.ID] = a
	}

	for _, rec := range snapshot {
		id, _ := toInt64(rec["id"])
		activity, exists := byID[id]
		if !exists {
			return false, nil
		}
		safeSummary := ""
		if activity.InvestorSafeSummary != nil {
			safeSummary = *activity.InvestorSafeSummary
		}
		recDate, _ := rec["date"].(string)
		recType, _ := rec["type"].(string)
		recStatus, _ := rec["status"].(string)
		recSummary, _ := rec["summary"].(string)

		if len(rec) != 5 ||
			recDate != activity.ActivityDate.String() ||
			recType != activity.ActivityType ||
			recStatus != activity.Status ||
			recSummary != safeSummary {
			return false, nil
		}
	}

	return true, nil
}

func matchesGenerationContext(gc map[string]any, agreement models.InvestorAgreement) bool {
	if len(gc) != 4 {
		return false
	}
	teamID, ok := toInt64(gc["team_id"])
	if !ok || teamID != agreement.TeamID {
		return false
	}
	investorID, ok := toInt64(gc["investor_id"])
	if !ok || investorID != agreement.InvestorID {
		return false
	}
	farmID, ok := toInt64(gc["farm_id"])
	if !ok || farmID != agreement.FarmID {
		return false
	}

	rawCycle, exists := gc["production_cycle_id"]
	if !exists {
		return false
	}
	if agreement.ProductionCycleID == nil {
		return rawCycle == nil
	}
	cycleID, ok := toInt64(rawCycle)
	return ok && cycleID == *agreement.ProductionCycleID
}

func toInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case int:
		return int64(n), true
	case int64:
		return n, true
	case float64:
		if float64(int64(n)) != n {
			return 0, false
		}
		return int64(n), true
	case json.Number:
		parsed, err := n.Int64()
		return parsed, err == nil
	case string:
		parsed, err := strconv.ParseInt(n, 10, 64)
		return parsed, err == nil
	default:
		return 0, false
	}
}
