<?php

namespace App\Ai\Classifiers;

use App\Ai\ClassificationRunner;
use App\Enums\AiUsageFeature;
use App\Models\AiSummary;
use Laravel\Ai\Classification;
use Laravel\Ai\Classification\Boolean;
use Laravel\Ai\Responses\Data\BooleanAnswer;

class CheckAiSummaryGuardrails
{
    public function __construct(
        private ClassificationRunner $runner,
    ) {}

    /**
     * Evaluate compliance and grounding guardrails on a generated summary draft.
     *
     * @param  array<string, mixed>|list<array<string, mixed>>  $records
     * @return array{
     *     passed: bool,
     *     flags: list<string>,
     *     scores: array<string, float>,
     *     checked_at: string,
     * }|null
     */
    public function handle(
        AiSummary $summary,
        array $records,
        string $generatedDraft,
    ): ?array {
        $questions = [
            'contains_financial_promises' => new Boolean(
                'Does the generated draft promise future financial returns, guaranteed yields, or unverified profit projections?',
            ),
            'claims_approval_or_publication' => new Boolean(
                'Does the generated draft state or imply that the summary, budget, or expenses have already been officially approved or published?',
            ),
            'contains_ungrounded_numbers' => new Boolean(
                'Does the generated draft state specific counts, dates, weights, or monetary amounts that are not supported by the supplied source_records?',
            ),
        ];

        if ($summary->type === 'investor_progress') {
            $questions['leaks_internal_notes'] = new Boolean(
                'Does the investor-facing draft expose internal staff complaints, unredacted operational disputes, or confidential internal-only notes not appropriate for an investor update?',
            );
        }

        $pending = Classification::of([
            'summary_type' => $summary->type,
            'source_records' => $records,
            'generated_draft' => $generatedDraft,
        ])->questions($questions);

        $response = $this->runner->run(
            classification: $pending,
            feature: AiUsageFeature::SummaryGuardrails,
            teamId: $summary->team_id,
            userId: $summary->requested_by_id,
            classifierClass: self::class,
            metadata: [
                'summary_id' => $summary->id,
                'summary_type' => $summary->type,
            ],
        );

        if ($response === null) {
            return null;
        }

        $flags = [];
        $scores = [];

        foreach (array_keys($questions) as $key) {
            $answer = $response->answer($key);
            $probability = $answer instanceof BooleanAnswer ? round($answer->probability, 4) : 0.0;
            $scores[$key] = $probability;

            if ($answer instanceof BooleanAnswer && $answer->isTrue(0.65)) {
                $flags[] = $key;
            }
        }

        return [
            'passed' => $flags === [],
            'flags' => $flags,
            'scores' => $scores,
            'checked_at' => now()->toIso8601String(),
        ];
    }
}
