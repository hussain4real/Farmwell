<?php

namespace App\Ai\Classifiers;

use App\Ai\ClassificationRunner;
use App\Enums\AiUsageFeature;
use App\Enums\ProductionCycleStatus;
use App\Models\Farm;
use App\Models\ProductionCycle;
use App\Models\WhatsappIntake;
use Illuminate\Support\Str;
use Laravel\Ai\Classification;
use Laravel\Ai\Classification\Boolean;
use Laravel\Ai\Classification\Choice;
use Laravel\Ai\Files\StoredImage;
use Laravel\Ai\Responses\Data\BooleanAnswer;
use Laravel\Ai\Responses\Data\ChoiceAnswer;
use Spatie\MediaLibrary\MediaCollections\Models\Media;

class TriageWhatsappIntake
{
    private const array RecordTypes = [
        'farm_activity' => 'General field diary work, planting, weeding, feeding, maintenance, or observation.',
        'daily_log' => 'Routine daily metrics such as mortality count, feed kg, egg count, or water quality readings.',
        'expense' => 'Purchase, receipt, payment, labour wage, fuel, feed, or input cost.',
        'health_event' => 'Disease symptoms, mortality spike, pest issue, vaccination, or veterinary treatment.',
        'harvest_sale' => 'Harvest output weight/crates, crop yield, or produce sale to a buyer.',
        'other' => 'General message, greeting, or unclear note that does not fit the categories above.',
    ];

    public function __construct(
        private ClassificationRunner $runner,
    ) {}

    public function handle(WhatsappIntake $intake): void
    {
        $intake->loadMissing(['team', 'media']);
        $team = $intake->team;

        $farms = Farm::query()
            ->where('team_id', $team->id)
            ->orderBy('name')
            ->get(['id', 'name', 'farm_type']);

        $cycles = ProductionCycle::query()
            ->where('team_id', $team->id)
            ->whereIn('status', [
                ProductionCycleStatus::Active->value,
                ProductionCycleStatus::Planned->value,
                ProductionCycleStatus::Delayed->value,
            ])
            ->orderBy('name')
            ->get(['id', 'farm_id', 'name', 'status']);

        $questions = [
            'record_type' => new Choice(
                'What Farmwell operational record type does this WhatsApp intake describe?',
                self::RecordTypes,
            ),
            'is_urgent' => new Boolean(
                'Does this intake report an urgent operational issue such as a mortality spike, disease/pest outbreak, or critical equipment failure?',
            ),
            'needs_follow_up' => new Boolean(
                'Is key information missing (such as unclear farm, missing quantity/amount, or ambiguous description) that requires follow-up before conversion?',
            ),
        ];

        $farmOptions = [];
        foreach ($farms as $farm) {
            $farmOptions['farm_'.$farm->id] = "{$farm->name} ({$farm->farm_type->value})";
        }
        if (count($farmOptions) >= 2) {
            $questions['farm_id'] = new Choice(
                'Which workspace farm does this WhatsApp intake belong to?',
                $farmOptions,
            );
        }

        $cycleOptions = [];
        foreach ($cycles as $cycle) {
            $cycleOptions['cycle_'.$cycle->id] = "{$cycle->name} (farm_id: {$cycle->farm_id}, status: {$cycle->status->value})";
        }
        if (count($cycleOptions) >= 2) {
            $questions['production_cycle_id'] = new Choice(
                'Which active production cycle does this WhatsApp intake belong to?',
                $cycleOptions,
            );
        }

        $attachments = $intake->getMedia(WhatsappIntake::EvidenceCollection)
            ->map(static fn (Media $media): ?StoredImage => ClassificationRunner::imageAttachmentFor($media))
            ->filter()
            ->take(3)
            ->values()
            ->all();

        $pending = Classification::of([
            'workspace' => $team->name,
            'source_sender' => $intake->source_sender,
            'source_date' => $intake->source_date?->toDateString(),
            'source_message' => $intake->source_message,
            'current_farm_id' => $intake->farm_id,
            'current_production_cycle_id' => $intake->production_cycle_id,
            'attachment_count' => count($attachments),
        ], $attachments)->questions($questions);

        $response = $this->runner->run(
            classification: $pending,
            feature: AiUsageFeature::WhatsappIntakeTriage,
            teamId: $team->id,
            userId: $intake->imported_by_id,
            classifierClass: self::class,
            metadata: ['whatsapp_intake_id' => $intake->id],
        );

        if ($response === null) {
            return;
        }

        $recordTypeAnswer = $response->answer('record_type');
        $urgentAnswer = $response->answer('is_urgent');
        $followUpAnswer = $response->answer('needs_follow_up');

        $recordType = 'other';
        $recordTypeConfidence = null;
        if ($recordTypeAnswer instanceof ChoiceAnswer) {
            $recordType = $recordTypeAnswer->choice;
            $recordTypeConfidence = round($recordTypeAnswer->probabilityOf($recordType), 4);
        }

        $suggestedFarmId = null;
        $suggestedFarmConfidence = null;
        if (isset($questions['farm_id'])) {
            $farmAnswer = $response->answer('farm_id');
            if ($farmAnswer instanceof ChoiceAnswer) {
                $prob = $farmAnswer->probabilityOf($farmAnswer->choice);
                $parsed = (int) Str::after($farmAnswer->choice, 'farm_');
                if ($parsed > 0 && $farms->contains('id', $parsed)) {
                    $suggestedFarmId = $parsed;
                    $suggestedFarmConfidence = round($prob, 4);
                }
            }
        }

        $suggestedCycleId = null;
        $suggestedCycleConfidence = null;
        if (isset($questions['production_cycle_id'])) {
            $cycleAnswer = $response->answer('production_cycle_id');
            if ($cycleAnswer instanceof ChoiceAnswer) {
                $prob = $cycleAnswer->probabilityOf($cycleAnswer->choice);
                $parsed = (int) Str::after($cycleAnswer->choice, 'cycle_');
                if ($parsed > 0 && $cycles->contains('id', $parsed)) {
                    $suggestedCycleId = $parsed;
                    $suggestedCycleConfidence = round($prob, 4);
                }
            }
        }

        $triage = [
            'record_type' => $recordType,
            'record_type_confidence' => $recordTypeConfidence,
            'suggested_farm_id' => $suggestedFarmId,
            'suggested_farm_confidence' => $suggestedFarmConfidence,
            'suggested_cycle_id' => $suggestedCycleId,
            'suggested_cycle_confidence' => $suggestedCycleConfidence,
            'is_urgent' => $urgentAnswer instanceof BooleanAnswer && $urgentAnswer->isTrue(0.60),
            'urgent_probability' => $urgentAnswer instanceof BooleanAnswer ? round($urgentAnswer->probability, 4) : null,
            'needs_follow_up' => $followUpAnswer instanceof BooleanAnswer && $followUpAnswer->isTrue(0.60),
            'follow_up_probability' => $followUpAnswer instanceof BooleanAnswer ? round($followUpAnswer->probability, 4) : null,
            'triaged_at' => now()->toIso8601String(),
        ];

        $updates = ['ai_triage' => $triage];

        if ($intake->farm_id === null && $suggestedFarmId !== null && $suggestedFarmConfidence >= 0.80) {
            $updates['farm_id'] = $suggestedFarmId;
        }

        if ($intake->production_cycle_id === null && $suggestedCycleId !== null && $suggestedCycleConfidence >= 0.80) {
            $targetFarmId = $updates['farm_id'] ?? $intake->farm_id;
            $cycle = $cycles->firstWhere('id', $suggestedCycleId);
            if ($cycle !== null && ($targetFarmId === null || $cycle->farm_id === $targetFarmId)) {
                $updates['production_cycle_id'] = $suggestedCycleId;
            }
        }

        $intake->forceFill($updates)->save();
    }
}
