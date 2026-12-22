package classifiers

import (
	"context"
	"time"

	"go.laravel.com/ai"
	"go.laravel.com/date"

	"app/enums"
	"app/models"
)

// CheckAiSummaryGuardrails evaluates compliance and grounding guardrails on a generated summary draft.
// Returns nil when classification is disabled or fails open.
func CheckAiSummaryGuardrails(
	ctx context.Context,
	summary models.AiSummary,
	records any,
	generatedDraft string,
) (map[string]any, error) {
	keys := []string{
		"contains_financial_promises",
		"claims_approval_or_publication",
		"contains_ungrounded_numbers",
	}

	pending := ai.ClassifyJSON(map[string]any{
		"summary_type":    summary.Type,
		"source_records":  records,
		"generated_draft": generatedDraft,
	}).
		Boolean("contains_financial_promises", "Does the generated draft promise future financial returns, guaranteed yields, or unverified profit projections?").
		Boolean("claims_approval_or_publication", "Does the generated draft state or imply that the summary, budget, or expenses have already been officially approved or published?").
		Boolean("contains_ungrounded_numbers", "Does the generated draft state specific counts, dates, weights, or monetary amounts that are not supported by the supplied source_records?")

	if summary.Type == "investor_progress" {
		keys = append(keys, "leaks_internal_notes")
		pending = pending.Boolean("leaks_internal_notes", "Does the investor-facing draft expose internal staff complaints, unredacted operational disputes, or confidential internal-only notes not appropriate for an investor update?")
	}

	teamID := summary.TeamID
	resp, err := Run(
		ctx,
		pending,
		enums.AiUsageFeatureSummaryGuardrails,
		&teamID,
		summary.RequestedByID,
		"App\\Ai\\Classifiers\\CheckAiSummaryGuardrails",
		map[string]any{
			"summary_id":   summary.ID,
			"summary_type": summary.Type,
		},
		0,
	)
	if err != nil || resp == nil {
		return nil, err
	}

	flags := make([]string, 0, len(keys))
	scores := make(map[string]float64, len(keys))

	for _, key := range keys {
		prob := 0.0
		if ans, err := resp.Result.Boolean(key); err == nil {
			prob = roundTo(ans.Probability, 4)
			if ans.IsTrueAbove(0.65) {
				flags = append(flags, key)
			}
		}
		scores[key] = prob
	}

	return map[string]any{
		"passed":     len(flags) == 0,
		"flags":      flags,
		"scores":     scores,
		"checked_at": date.Now(ctx).UTC().Format(time.RFC3339),
	}, nil
}
