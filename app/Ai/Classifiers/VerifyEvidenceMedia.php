<?php

namespace App\Ai\Classifiers;

use App\Ai\ClassificationRunner;
use App\Enums\AiUsageFeature;
use App\Models\Expense;
use App\Models\ExpenseCategory;
use App\Models\ExternalTransfer;
use App\Models\FarmActivity;
use App\Models\FundingPhase;
use App\Models\HarvestRecord;
use App\Models\WhatsappIntake;
use App\Support\Money;
use Illuminate\Database\Eloquent\Model;
use Illuminate\Support\Str;
use Laravel\Ai\Classification;
use Laravel\Ai\Classification\Boolean;
use Laravel\Ai\Classification\Choice;
use Laravel\Ai\Classification\Score;
use Laravel\Ai\Responses\Data\BooleanAnswer;
use Laravel\Ai\Responses\Data\ChoiceAnswer;
use Laravel\Ai\Responses\Data\ScoreAnswer;
use Spatie\MediaLibrary\MediaCollections\Models\Media;

class VerifyEvidenceMedia
{
    private const array AuditLevels = [
        'Unusable: unreadable, corrupted, or completely unrelated image.',
        'Incomplete: partially legible or missing key proof details (date, amount, or subject).',
        'Acceptable: legible proof supporting the record with minor gaps.',
        'Audit-ready: crisp, clearly legible proof matching the record details.',
    ];

    public function __construct(
        private ClassificationRunner $runner,
    ) {}

    public function handle(Media $media): void
    {
        $attachment = ClassificationRunner::imageAttachmentFor($media);
        if ($attachment === null) {
            return;
        }

        $subject = $media->model;
        $teamId = $subject instanceof Model ? $subject->getAttribute('team_id') : null;
        $resolvedTeamId = is_numeric($teamId) ? (int) $teamId : null;
        $userId = $media->getCustomProperty('uploaded_by_id');
        $resolvedUserId = is_numeric($userId) ? (int) $userId : null;

        $questions = [
            'is_legible' => new Boolean(
                'Is the uploaded image crisp and legible enough for human reviewers to read text, numbers, or inspect the subject?',
            ),
            'is_relevant_proof' => new Boolean(
                'Does this image look like genuine supporting operational or financial proof (e.g., receipt, transfer slip, milestone photo, or harvest/field photo) for the linked record?',
            ),
            'matches_record' => new Boolean(
                'Do the visible details in the image (such as amount, date, vendor, or activity) align with the linked record metadata?',
            ),
            'audit_readiness' => new Score(
                'Rate the audit-readiness quality of this uploaded evidence.',
                self::AuditLevels,
            ),
        ];

        $categories = collect();
        if ($subject instanceof Expense && $resolvedTeamId !== null) {
            $categories = ExpenseCategory::query()
                ->where('team_id', $resolvedTeamId)
                ->orderBy('name')
                ->get(['id', 'name']);

            $categoryOptions = [];
            foreach ($categories as $category) {
                $categoryOptions['category_'.$category->id] = $category->name;
            }

            if (count($categoryOptions) >= 2) {
                $questions['suggested_category_id'] = new Choice(
                    'Which workspace expense category best matches the receipt or proof image?',
                    $categoryOptions,
                );
            }
        }

        $pending = Classification::of([
            'media_id' => $media->id,
            'collection' => $media->collection_name,
            'file_name' => $media->file_name,
            'caption' => $media->getCustomProperty('caption'),
            'record' => $this->serializeSubject($subject),
        ], [$attachment])->questions($questions);

        $response = $this->runner->run(
            classification: $pending,
            feature: AiUsageFeature::EvidenceVerification,
            teamId: $resolvedTeamId,
            userId: $resolvedUserId,
            classifierClass: self::class,
            metadata: [
                'media_id' => $media->id,
                'subject_type' => $media->model_type,
                'subject_id' => $media->model_id,
            ],
        );

        if ($response === null) {
            return;
        }

        $legibleAnswer = $response->answer('is_legible');
        $relevantAnswer = $response->answer('is_relevant_proof');
        $matchesAnswer = $response->answer('matches_record');
        $readinessAnswer = $response->answer('audit_readiness');

        $isLegible = $legibleAnswer instanceof BooleanAnswer && $legibleAnswer->isTrue(0.60);
        $isRelevantProof = $relevantAnswer instanceof BooleanAnswer && $relevantAnswer->isTrue(0.60);
        $matchesRecord = $matchesAnswer instanceof BooleanAnswer && $matchesAnswer->isTrue(0.60);
        $readinessLevel = $readinessAnswer instanceof ScoreAnswer ? $readinessAnswer->level() : 1;
        $readinessScore = $readinessAnswer instanceof ScoreAnswer ? round($readinessAnswer->score, 3) : null;

        $suggestedCategoryId = null;
        $suggestedCategoryName = null;
        $categoryMismatch = false;

        if (isset($questions['suggested_category_id']) && $subject instanceof Expense) {
            $categoryAnswer = $response->answer('suggested_category_id');
            if ($categoryAnswer instanceof ChoiceAnswer) {
                $parsed = (int) Str::after($categoryAnswer->choice, 'category_');
                $matched = $categories->firstWhere('id', $parsed);
                if ($matched !== null) {
                    $suggestedCategoryId = $matched->id;
                    $suggestedCategoryName = $matched->name;
                    $categoryMismatch = $matched->id !== $subject->expense_category_id
                        && $categoryAnswer->probabilityOf($categoryAnswer->choice) >= 0.70;
                }
            }
        }

        $status = match (true) {
            ! $isLegible || ! $isRelevantProof || $readinessLevel === 0 => 'flagged',
            ! $matchesRecord || $categoryMismatch || $readinessLevel <= 1 => 'needs_review',
            default => 'verified',
        };

        $media->setCustomProperty('ai_verification', [
            'status' => $status,
            'is_legible' => $isLegible,
            'is_relevant_proof' => $isRelevantProof,
            'matches_record' => $matchesRecord,
            'audit_readiness_level' => $readinessLevel,
            'audit_readiness_label' => ['Unusable', 'Incomplete', 'Acceptable', 'Audit-ready'][$readinessLevel] ?? 'Incomplete',
            'audit_readiness_score' => $readinessScore,
            'suggested_category_id' => $suggestedCategoryId,
            'suggested_category_name' => $suggestedCategoryName,
            'category_mismatch' => $categoryMismatch,
            'verified_at' => now()->toIso8601String(),
        ]);
        $media->save();
    }

    /**
     * @return array<string, mixed>
     */
    private function serializeSubject(?Model $subject): array
    {
        if ($subject instanceof Expense) {
            $subject->loadMissing('expenseCategory');

            return [
                'type' => 'expense',
                'incurred_on' => $subject->incurred_on->toDateString(),
                'vendor' => $subject->vendor,
                'description' => $subject->description,
                'amount' => Money::toDecimal($subject->amount_minor),
                'currency' => $subject->currency,
                'category_id' => $subject->expense_category_id,
                'category_name' => $subject->expenseCategory->name,
            ];
        }

        if ($subject instanceof ExternalTransfer) {
            return [
                'type' => 'external_transfer',
                'direction' => $subject->direction->value,
                'transferred_on' => $subject->transferred_on->toDateString(),
                'reference' => $subject->reference,
                'counterparty' => $subject->counterparty_name,
                'amount' => Money::toDecimal($subject->amount_minor),
                'currency' => $subject->currency,
                'notes' => $subject->notes,
            ];
        }

        if ($subject instanceof FundingPhase) {
            return [
                'type' => 'funding_phase',
                'name' => $subject->name,
                'milestone' => $subject->milestone,
                'requested_amount' => Money::toDecimal($subject->requested_amount_minor),
                'currency' => $subject->currency,
                'expected_on' => $subject->expected_on?->toDateString(),
                'notes' => $subject->notes,
            ];
        }

        if ($subject instanceof FarmActivity) {
            return [
                'type' => 'farm_activity',
                'activity_date' => $subject->activity_date->toDateString(),
                'activity_type' => $subject->activity_type,
                'description' => $subject->description,
                'cost' => $subject->cost,
            ];
        }

        if ($subject instanceof HarvestRecord) {
            return [
                'type' => 'harvest_record',
                'harvested_on' => $subject->harvested_on->toDateString(),
                'quantity' => $subject->quantity,
                'unit' => $subject->quantity_unit,
                'quality_notes' => $subject->quality_notes,
                'notes' => $subject->notes,
            ];
        }

        if ($subject instanceof WhatsappIntake) {
            return [
                'type' => 'whatsapp_intake',
                'source_date' => $subject->source_date?->toDateString(),
                'source_sender' => $subject->source_sender,
                'source_message' => $subject->source_message,
            ];
        }

        return [
            'type' => $subject !== null ? class_basename($subject) : 'unknown',
        ];
    }
}
