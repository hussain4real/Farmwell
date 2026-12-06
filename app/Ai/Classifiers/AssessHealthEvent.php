<?php

namespace App\Ai\Classifiers;

use App\Ai\ClassificationRunner;
use App\Enums\AiUsageFeature;
use App\Enums\HealthEventType;
use App\Models\HealthEvent;
use Laravel\Ai\Classification;
use Laravel\Ai\Classification\Boolean;
use Laravel\Ai\Classification\Choice;
use Laravel\Ai\Classification\Score;
use Laravel\Ai\Responses\Data\BooleanAnswer;
use Laravel\Ai\Responses\Data\ChoiceAnswer;
use Laravel\Ai\Responses\Data\ScoreAnswer;

class AssessHealthEvent
{
    private const array UrgencyLevels = [
        'Routine: preventive schedule, routine vaccination, or normal biosecurity check.',
        'Monitor: mild symptom or follow-up check requiring routine observation.',
        'Urgent: active illness, elevated mortality, or treatment needing prompt attention.',
        'Critical: severe outbreak risk, mass mortality, or immediate biosecurity containment needed.',
    ];

    public function __construct(
        private ClassificationRunner $runner,
    ) {}

    public function handle(HealthEvent $event): void
    {
        $eventTypeOptions = [];
        foreach (HealthEventType::cases() as $case) {
            $eventTypeOptions[$case->value] = $case->label();
        }

        $pending = Classification::of([
            'event_type' => $event->event_type->value,
            'title' => $event->title,
            'product_name' => $event->product_name,
            'dosage' => $event->dosage,
            'administration_route' => $event->administration_route,
            'scheduled_on' => $event->scheduled_on->toDateString(),
            'completed_on' => $event->completed_on?->toDateString(),
            'withdrawal_days' => $event->withdrawal_days,
            'status' => $event->status->value,
            'affected_count' => $event->affected_count,
            'notes' => $event->notes,
        ])->questions([
            'urgency' => new Score(
                'Rate the operational and veterinary urgency of this farm health event.',
                self::UrgencyLevels,
            ),
            'outbreak_risk' => new Boolean(
                'Do the notes or affected count indicate potential infectious outbreak, contagious disease, or acute mortality risk?',
            ),
            'withdrawal_risk' => new Boolean(
                'Does this event involve medication, antibiotics, chemical sprays, or treatment where withdrawal days are missing or harvest safety needs attention?',
            ),
            'suggested_event_type' => new Choice(
                'Which Farmwell health event type best matches the event title and notes?',
                $eventTypeOptions,
            ),
        ]);

        $response = $this->runner->run(
            classification: $pending,
            feature: AiUsageFeature::HealthEventAssessment,
            teamId: $event->team_id,
            userId: $event->recorded_by_id,
            classifierClass: self::class,
            metadata: ['health_event_id' => $event->id],
        );

        if ($response === null) {
            return;
        }

        $urgencyAnswer = $response->answer('urgency');
        $outbreakAnswer = $response->answer('outbreak_risk');
        $withdrawalAnswer = $response->answer('withdrawal_risk');
        $typeAnswer = $response->answer('suggested_event_type');

        $urgencyLevel = $urgencyAnswer instanceof ScoreAnswer ? $urgencyAnswer->level() : 0;
        $urgencyLabel = ['Routine', 'Monitor', 'Urgent', 'Critical'][$urgencyLevel] ?? 'Routine';
        $suggestedType = $typeAnswer instanceof ChoiceAnswer ? $typeAnswer->choice : $event->event_type->value;

        $event->forceFill([
            'ai_assessment' => [
                'urgency_level' => $urgencyLevel,
                'urgency_label' => $urgencyLabel,
                'urgency_score' => $urgencyAnswer instanceof ScoreAnswer ? round($urgencyAnswer->score, 3) : null,
                'outbreak_risk' => $outbreakAnswer instanceof BooleanAnswer && $outbreakAnswer->isTrue(0.60),
                'withdrawal_risk' => $withdrawalAnswer instanceof BooleanAnswer && $withdrawalAnswer->isTrue(0.60),
                'suggested_event_type' => $suggestedType,
                'assessed_at' => now()->toIso8601String(),
            ],
        ])->save();
    }
}
