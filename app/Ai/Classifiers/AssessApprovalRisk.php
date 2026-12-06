<?php

namespace App\Ai\Classifiers;

use App\Ai\ClassificationRunner;
use App\Enums\AiUsageFeature;
use App\Models\ApprovalRequest;
use App\Models\Expense;
use App\Models\FundingPhase;
use App\Models\ProductionPlanChange;
use App\Support\Money;
use Laravel\Ai\Classification;
use Laravel\Ai\Classification\Boolean;
use Laravel\Ai\Classification\Score;
use Laravel\Ai\Responses\Data\BooleanAnswer;
use Laravel\Ai\Responses\Data\ScoreAnswer;

class AssessApprovalRisk
{
    private const array RiskLevels = [
        'Low: routine, well-described request consistent with category and normal spend.',
        'Moderate: minor ambiguity or slightly elevated spend worth a quick check.',
        'Elevated: noticeable anomaly, vague description, category mismatch, or potential split.',
        'High: strong anomaly, unclear justification, or probable split/policy concern.',
    ];

    public function __construct(
        private ClassificationRunner $runner,
    ) {}

    public function handle(ApprovalRequest $approvalRequest): void
    {
        $approvalRequest->loadMissing(['subject', 'investorAgreement']);
        $subject = $approvalRequest->subject;

        $recentSameFarmExpenses = [];
        if ($approvalRequest->farm_id !== null) {
            $recentSameFarmExpenses = Expense::query()
                ->where('team_id', $approvalRequest->team_id)
                ->where('farm_id', $approvalRequest->farm_id)
                ->when($subject instanceof Expense, fn ($query) => $query->whereKeyNot($subject->getKey()))
                ->whereDate('incurred_on', '>=', now()->subDays(7)->toDateString())
                ->latest('incurred_on')
                ->limit(10)
                ->get(['id', 'incurred_on', 'expense_category_id', 'vendor', 'description', 'amount_minor', 'currency'])
                ->map(fn (Expense $expense): array => [
                    'id' => $expense->id,
                    'incurred_on' => $expense->incurred_on->toDateString(),
                    'category_id' => $expense->expense_category_id,
                    'vendor' => $expense->vendor,
                    'description' => $expense->description,
                    'amount' => Money::toDecimal($expense->amount_minor),
                    'currency' => $expense->currency,
                ])
                ->all();
        }

        $pending = Classification::of([
            'request_type' => $approvalRequest->request_type->value,
            'trigger_type' => $approvalRequest->trigger_type->value,
            'requested_amount' => Money::toDecimal($approvalRequest->requested_amount_minor),
            'threshold_amount' => $approvalRequest->threshold_amount_minor !== null
                ? Money::toDecimal($approvalRequest->threshold_amount_minor)
                : null,
            'currency' => $approvalRequest->currency,
            'requester_comment' => $approvalRequest->requester_comment,
            'subject' => $this->serializeSubject($subject),
            'recent_same_farm_expenses_7d' => $recentSameFarmExpenses,
        ])->questions([
            'risk_level' => new Score(
                'Assess the financial and governance review risk level for this investor approval request.',
                self::RiskLevels,
            ),
            'category_mismatch' => new Boolean(
                'Does the expense or request description seem mismatched with its assigned expense category or subject type?',
            ),
            'unusual_description' => new Boolean(
                'Is the description overly vague, generic, or unusual relative to the requested amount?',
            ),
            'possible_split_expense' => new Boolean(
                'Does this request appear to be split from recent same-farm expenses (e.g., similar vendor/description just below the approval threshold)?',
            ),
        ]);

        $response = $this->runner->run(
            classification: $pending,
            feature: AiUsageFeature::ApprovalRiskAssessment,
            teamId: $approvalRequest->team_id,
            userId: $approvalRequest->requested_by_id,
            classifierClass: self::class,
            metadata: ['approval_request_id' => $approvalRequest->id],
        );

        if ($response === null) {
            return;
        }

        $riskAnswer = $response->answer('risk_level');
        $categoryAnswer = $response->answer('category_mismatch');
        $descriptionAnswer = $response->answer('unusual_description');
        $splitAnswer = $response->answer('possible_split_expense');

        $riskLevel = $riskAnswer instanceof ScoreAnswer ? $riskAnswer->level() : 0;
        $riskLabel = ['Low', 'Moderate', 'Elevated', 'High'][$riskLevel] ?? 'Low';

        $flags = [];
        if ($categoryAnswer instanceof BooleanAnswer && $categoryAnswer->isTrue(0.65)) {
            $flags[] = 'category_mismatch';
        }
        if ($descriptionAnswer instanceof BooleanAnswer && $descriptionAnswer->isTrue(0.65)) {
            $flags[] = 'unusual_description';
        }
        if ($splitAnswer instanceof BooleanAnswer && $splitAnswer->isTrue(0.65)) {
            $flags[] = 'possible_split_expense';
        }

        $approvalRequest->forceFill([
            'ai_risk_assessment' => [
                'risk_level' => $riskLevel,
                'risk_label' => $riskLabel,
                'risk_score' => $riskAnswer instanceof ScoreAnswer ? round($riskAnswer->score, 3) : null,
                'flags' => $flags,
                'assessed_at' => now()->toIso8601String(),
            ],
        ])->save();
    }

    /**
     * @return array<string, mixed>
     */
    private function serializeSubject(mixed $subject): array
    {
        if ($subject instanceof Expense) {
            $subject->loadMissing('expenseCategory');

            return [
                'type' => 'expense',
                'incurred_on' => $subject->incurred_on->toDateString(),
                'vendor' => $subject->vendor,
                'description' => $subject->description,
                'category_name' => $subject->expenseCategory->name,
                'amount' => Money::toDecimal($subject->amount_minor),
            ];
        }

        if ($subject instanceof FundingPhase) {
            return [
                'type' => 'funding_phase',
                'name' => $subject->name,
                'milestone' => $subject->milestone,
                'expected_on' => $subject->expected_on?->toDateString(),
                'notes' => $subject->notes,
            ];
        }

        if ($subject instanceof ProductionPlanChange) {
            return [
                'type' => 'plan_change',
                'change_type' => $subject->change_type->value,
                'reason' => $subject->reason,
                'impact' => $subject->impact,
            ];
        }

        return [];
    }
}
