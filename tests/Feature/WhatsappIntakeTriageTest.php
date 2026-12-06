<?php

use App\Actions\FarmOperations\BuildFarmOperationsPageData;
use App\Actions\FarmOperations\CreateWhatsappIntake;
use App\Ai\Classifiers\TriageWhatsappIntake;
use App\Enums\ProductionCycleStatus;
use App\Enums\TeamRole;
use App\Jobs\TriageWhatsappIntakeJob;
use App\Models\Farm;
use App\Models\ProductionCycle;
use App\Models\Team;
use App\Models\User;
use App\Models\WhatsappIntake;
use Illuminate\Http\UploadedFile;
use Illuminate\Support\Facades\Http;
use Illuminate\Support\Facades\Storage;
use Laravel\Ai\Classification;
use Laravel\Ai\Responses\Data\BooleanAnswer;
use Laravel\Ai\Responses\Data\ChoiceAnswer;
use Laravel\Ai\Responses\Data\ScoreAnswer;

beforeEach(function () {
    $this->withoutVite();
    Http::preventStrayRequests();
    Storage::fake('farmwell_private');
});

test('creating a whatsapp intake runs triage, stores ai_triage, and auto-fills high-confidence farm and cycle', function () {
    $team = Team::factory()->create();
    $user = User::factory()->create();
    $team->members()->attach($user, ['role' => TeamRole::Owner->value]);
    $user->switchTeam($team);

    $farmA = Farm::factory()->create(['team_id' => $team->id, 'name' => 'North Pond']);
    $farmB = Farm::factory()->create(['team_id' => $team->id, 'name' => 'South Poultry']);

    $cycleA = ProductionCycle::factory()->create([
        'team_id' => $team->id,
        'farm_id' => $farmA->id,
        'name' => 'Catfish Batch 4',
        'status' => ProductionCycleStatus::Active,
    ]);
    $cycleB = ProductionCycle::factory()->create([
        'team_id' => $team->id,
        'farm_id' => $farmB->id,
        'name' => 'Layers Flock 2',
        'status' => ProductionCycleStatus::Active,
    ]);

    Classification::fake([
        [
            'is_legible' => new BooleanAnswer(0.95),
            'is_relevant_proof' => new BooleanAnswer(0.92),
            'matches_record' => new BooleanAnswer(0.90),
            'audit_readiness' => new ScoreAnswer(2.7, [0.01, 0.04, 0.25, 0.70], ['Unusable', 'Incomplete', 'Acceptable', 'Audit-ready'], 0.70),
        ],
        [
            'record_type' => new ChoiceAnswer('health_event', ['health_event' => 0.93, 'other' => 0.07], 0.93),
            'is_urgent' => new BooleanAnswer(0.95),
            'needs_follow_up' => new BooleanAnswer(0.15),
            'farm_id' => new ChoiceAnswer(
                'farm_'.$farmA->id,
                ['farm_'.$farmA->id => 0.89, 'farm_'.$farmB->id => 0.11],
                0.89,
            ),
            'production_cycle_id' => new ChoiceAnswer(
                'cycle_'.$cycleA->id,
                ['cycle_'.$cycleA->id => 0.86, 'cycle_'.$cycleB->id => 0.14],
                0.86,
            ),
        ],
    ]);

    $intake = app(CreateWhatsappIntake::class)->handle(
        team: $team,
        actor: $user,
        attributes: [
            'source_message' => 'Urgent: 18 fish died overnight in North Pond batch 4, water looks cloudy.',
            'source_sender' => 'Musa (Pond Lead)',
            'source_date' => now()->toDateString(),
        ],
        evidence: [UploadedFile::fake()->image('pond-issue.jpg', 64, 64)],
    );

    $intake->refresh();

    expect($intake->farm_id)->toBe($farmA->id)
        ->and($intake->production_cycle_id)->toBe($cycleA->id)
        ->and($intake->ai_triage)->toMatchArray([
            'record_type' => 'health_event',
            'suggested_farm_id' => $farmA->id,
            'suggested_cycle_id' => $cycleA->id,
            'is_urgent' => true,
            'needs_follow_up' => false,
        ]);

    $pageData = app(BuildFarmOperationsPageData::class)->whatsappIntake($team, $user);
    $presented = collect($pageData['pendingIntakes'])->firstWhere('id', $intake->id);

    expect($presented['aiTriage'])->toMatchArray([
        'record_type' => 'health_event',
        'is_urgent' => true,
    ]);
});

test('triage skips missing jobs and leaves ai_triage null when classification is disabled', function () {
    TriageWhatsappIntakeJob::dispatchSync(999_999);

    config()->set('ai.classification.enabled', false);
    $disabledIntake = WhatsappIntake::factory()->create();
    app(TriageWhatsappIntake::class)->handle($disabledIntake);
    expect($disabledIntake->fresh()->ai_triage)->toBeNull();
});
