<?php

use App\Actions\FarmOperations\ConvertWhatsappIntake;
use App\Enums\FarmActivityStatus;
use App\Enums\FarmTaskStatus;
use App\Enums\FarmType;
use App\Enums\ProductionCycleStatus;
use App\Enums\ProductionUnitType;
use App\Enums\TeamRole;
use App\Enums\WhatsappIntakeStatus;
use App\Models\AuditEvent;
use App\Models\Commodity;
use App\Models\Farm;
use App\Models\FarmActivity;
use App\Models\FarmTask;
use App\Models\ProductionCycle;
use App\Models\ProductionLog;
use App\Models\ProductionUnit;
use App\Models\Team;
use App\Models\User;
use App\Models\WhatsappIntake;
use Illuminate\Http\UploadedFile;
use Illuminate\Support\Facades\Storage;
use Illuminate\Validation\ValidationException;
use Inertia\Testing\AssertableInertia as Assert;

beforeEach(function () {
    $this->withoutVite();
});

function farmwellPhaseThreeContext(TeamRole $role = TeamRole::Owner): array
{
    $user = User::factory()->create();
    $team = Team::factory()->create(['name' => fake()->unique()->company().' Field Ops']);

    $team->members()->attach($user, ['role' => $role->value]);
    $user->switchTeam($team);

    $farm = Farm::factory()->create([
        'team_id' => $team->id,
        'name' => 'North Field Farm',
        'farm_type' => FarmType::Crop,
    ]);
    $unit = ProductionUnit::factory()->create([
        'team_id' => $team->id,
        'farm_id' => $farm->id,
        'name' => 'Block A',
        'unit_type' => ProductionUnitType::Field,
    ]);
    $cycle = ProductionCycle::factory()->create([
        'team_id' => $team->id,
        'farm_id' => $farm->id,
        'name' => 'Tomato 2026',
        'farm_type' => FarmType::Crop,
        'status' => ProductionCycleStatus::Active,
    ]);
    $commodity = Commodity::factory()->create([
        'team_id' => $team->id,
        'name' => 'Tomato',
        'farm_type' => FarmType::Crop,
    ]);

    return [$user, $team, $farm, $unit, $cycle, $commodity];
}

function farmwellPhaseThreeRoute(string $name, Team $team, array $parameters = []): string
{
    return route($name, ['current_team' => $team, ...$parameters]);
}

test('farm operating workspaces render focused page boundaries', function () {
    [$owner, $team, $farm, $unit, $cycle, $commodity] = farmwellPhaseThreeContext();

    FarmActivity::factory()->create([
        'team_id' => $team->id,
        'farm_id' => $farm->id,
        'production_unit_id' => $unit->id,
        'production_cycle_id' => $cycle->id,
        'commodity_id' => $commodity->id,
        'recorded_by_id' => $owner->id,
        'activity_type' => 'Inspection',
    ]);
    FarmTask::factory()->create([
        'team_id' => $team->id,
        'farm_id' => $farm->id,
        'production_unit_id' => $unit->id,
        'production_cycle_id' => $cycle->id,
        'title' => 'Check irrigation',
    ]);
    WhatsappIntake::factory()->create([
        'team_id' => $team->id,
        'farm_id' => $farm->id,
        'production_unit_id' => $unit->id,
        'production_cycle_id' => $cycle->id,
        'commodity_id' => $commodity->id,
        'imported_by_id' => $owner->id,
        'source_message' => 'Forwarded field note.',
        'review_status' => WhatsappIntakeStatus::Pending,
    ]);

    $this
        ->actingAs($owner)
        ->get(farmwellPhaseThreeRoute('dashboard', $team))
        ->assertOk()
        ->assertInertia(fn (Assert $page) => $page
            ->component('Dashboard')
            ->where('stats.activities', 1)
            ->where('stats.openTasks', 1)
            ->where('stats.pendingIntakes', 1)
            ->missing('farms')
        );

    $this
        ->actingAs($owner)
        ->get(farmwellPhaseThreeRoute('farms.index', $team))
        ->assertOk()
        ->assertInertia(fn (Assert $page) => $page
            ->component('farms/Index')
            ->has('farms', 1)
            ->missing('latestActivities')
            ->missing('upcomingTasks')
            ->missing('pendingIntakes')
        );

    $this
        ->actingAs($owner)
        ->get(farmwellPhaseThreeRoute('field-diary.index', $team))
        ->assertOk()
        ->assertInertia(fn (Assert $page) => $page
            ->component('field-diary/Index')
            ->where('currency', 'NGN')
            ->where('latestActivities.0.activityType', 'Inspection')
            ->where('latestActivities.0.productionUnitName', $unit->name)
            ->where('latestActivities.0.commodityName', $commodity->name)
            ->where('farmFilters.0.id', $farm->id)
            ->missing('farms')
            ->missing('commodities')
            ->missing('upcomingTasks')
            ->missing('pendingIntakes')
            ->loadDeferredProps('field-diary-form', fn (Assert $form) => $form
                ->where('farms.0.productionUnits.0.id', $unit->id)
                ->where('farms.0.productionCycles.0.id', $cycle->id)
                ->where('commodities.0.id', $commodity->id)
                ->missing('latestActivities'))
        );

    $this
        ->actingAs($owner)
        ->get(farmwellPhaseThreeRoute('farm-tasks.index', $team))
        ->assertOk()
        ->assertInertia(fn (Assert $page) => $page
            ->component('farm-tasks/Index')
            ->where('tasks.data.0.title', 'Check irrigation')
            ->missing('latestActivities')
            ->missing('pendingIntakes')
        );

    $this
        ->actingAs($owner)
        ->get(farmwellPhaseThreeRoute('whatsapp-intakes.index', $team))
        ->assertOk()
        ->assertInertia(fn (Assert $page) => $page
            ->component('whatsapp-intakes/Index')
            ->where('pendingIntakes.0.sourceMessage', 'Forwarded field note.')
            ->missing('latestActivities')
            ->missing('upcomingTasks')
        );
});

test('farmers can filter completed tasks by farm across pages without seeing other workspaces', function () {
    [$operator, $team, $farm] = farmwellPhaseThreeContext(TeamRole::Operator);
    $otherFarm = Farm::factory()->for($team)->create();
    $completedTasks = FarmTask::factory()->for($farm)->for($operator, 'createdBy')->count(26)->create([
        'status' => FarmTaskStatus::Completed,
        'completed_at' => '2026-06-02 12:00:00',
    ]);
    $open = FarmTask::factory()->for($farm)->for($operator, 'createdBy')->create(['due_on' => now()->subDay()]);
    $cancelled = FarmTask::factory()->for($farm)->for($operator, 'createdBy')->create(['status' => FarmTaskStatus::Cancelled]);
    $otherFarmTask = FarmTask::factory()->for($otherFarm)->for($operator, 'createdBy')->create(['status' => FarmTaskStatus::Completed]);
    FarmTask::factory()->create(['status' => FarmTaskStatus::Completed]);

    $this->actingAs($operator)->get(farmwellPhaseThreeRoute('farm-tasks.index', $team))
        ->assertOk()
        ->assertInertia(fn (Assert $page) => $page
            ->has('tasks.data', 1)
            ->where('tasks.data.0.id', $open->id)
            ->where('taskCounts', ['open' => 1, 'overdue' => 1, 'delayed' => 0])
        );

    $filters = ['farm' => $farm->id, 'status' => FarmTaskStatus::Completed->value];
    $this->get(farmwellPhaseThreeRoute('farm-tasks.index', $team, $filters))
        ->assertOk()
        ->assertInertia(fn (Assert $page) => $page
            ->where('filters', $filters)
            ->has('tasks.data', 25)
            ->where('tasks.data.0.id', $completedTasks->last()->id)
            ->where('tasks.next_page_url', farmwellPhaseThreeRoute('farm-tasks.index', $team, [...$filters, 'page' => 2]))
        );

    $this->get(farmwellPhaseThreeRoute('farm-tasks.index', $team, [...$filters, 'page' => 2]))
        ->assertOk()
        ->assertInertia(fn (Assert $page) => $page
            ->has('tasks.data', 1)
            ->where('tasks.data.0.id', $completedTasks->first()->id)
            ->where('tasks.data.0.status', FarmTaskStatus::Completed->value)
            ->where('tasks.next_page_url', null)
        );

    $this->get(farmwellPhaseThreeRoute('farm-tasks.index', $team, ['status' => FarmTaskStatus::Completed->value, 'page' => 2]))
        ->assertOk()
        ->assertInertia(fn (Assert $page) => $page
            ->has('tasks.data', 2)
            ->where('tasks.data.1.id', $otherFarmTask->id)
        );

    $this->get(farmwellPhaseThreeRoute('farm-tasks.index', $team, ['status' => 'overdue']))
        ->assertOk()
        ->assertInertia(fn (Assert $page) => $page->has('tasks.data', 1)->where('tasks.data.0.id', $open->id));

    $this->get(farmwellPhaseThreeRoute('farm-tasks.index', $team, ['status' => FarmTaskStatus::Cancelled->value]))
        ->assertOk()
        ->assertInertia(fn (Assert $page) => $page->has('tasks.data', 1)->where('tasks.data.0.id', $cancelled->id));
});

test('updating a task returns farmers to the same task filters and page', function () {
    [$operator, $team, $farm] = farmwellPhaseThreeContext(TeamRole::Operator);
    $task = FarmTask::factory()->for($farm)->for($operator, 'createdBy')->create(['status' => FarmTaskStatus::Completed]);

    $this->actingAs($operator)->patch(farmwellPhaseThreeRoute('farm-tasks.status.update', $team, [
        'farm_task' => $task,
        'calendar_farm' => $farm->id,
        'calendar_status' => FarmTaskStatus::Completed->value,
        'calendar_page' => 2,
        'unrelated' => 'discard',
    ]), ['status' => FarmTaskStatus::InProgress->value])
        ->assertRedirect(farmwellPhaseThreeRoute('farm-tasks.index', $team, [
            'farm' => $farm->id,
            'status' => FarmTaskStatus::Completed->value,
            'page' => 2,
        ]));
    expect($task->refresh()->status)->toBe(FarmTaskStatus::InProgress);
});

test('scheduling a task preserves the active calendar filter', function () {
    [$operator, $team, $farm] = farmwellPhaseThreeContext(TeamRole::Operator);

    $this->actingAs($operator)->post(farmwellPhaseThreeRoute('farm-tasks.store', $team, [
        'calendar_farm' => 'invalid',
        'calendar_status' => 'overdue',
        'calendar_page' => 1,
    ]), [
        'farm_id' => $farm->id,
        'title' => 'Check the irrigation lines',
        'due_on' => now()->addDay()->toDateString(),
    ])->assertRedirect(farmwellPhaseThreeRoute('farm-tasks.index', $team, ['status' => 'overdue']));
    $this->assertDatabaseHas('farm_tasks', [
        'team_id' => $team->id,
        'farm_id' => $farm->id,
        'title' => 'Check the irrigation lines',
    ]);
});

test('activities can be recorded with private evidence and downloaded by the tenant', function () {
    Storage::fake('farmwell_private');

    [$owner, $team, $farm, $unit, $cycle, $commodity] = farmwellPhaseThreeContext();

    $this
        ->actingAs($owner)
        ->post(farmwellPhaseThreeRoute('farm-activities.store', $team), [
            'farm_id' => $farm->id,
            'production_unit_id' => $unit->id,
            'production_cycle_id' => $cycle->id,
            'commodity_id' => $commodity->id,
            'activity_date' => '2026-05-31',
            'activity_type' => 'Planting',
            'description' => 'Seedlings transplanted after bed preparation.',
            'inputs_used' => 'Seedlings and compost',
            'labour_used' => 'Four field hands',
            'cost' => '1250.50',
            'remarks' => 'Beds were moist.',
            'next_activity' => 'Irrigation check',
            'status' => FarmActivityStatus::Completed->value,
            'investor_safe_summary' => 'Planting completed on Block A.',
            'evidence_caption' => 'Planting proof',
            'evidence_visibility' => 'investor_visible',
            'evidence' => [
                UploadedFile::fake()->create('planting-proof.pdf', 128, 'application/pdf'),
            ],
        ])
        ->assertRedirect(farmwellPhaseThreeRoute('field-diary.index', $team));

    $activity = FarmActivity::query()->firstOrFail();
    $media = $activity->getFirstMedia(FarmActivity::EvidenceCollection);

    expect($activity->team_id)->toBe($team->id)
        ->and($activity->farm_id)->toBe($farm->id)
        ->and($activity->production_unit_id)->toBe($unit->id)
        ->and($activity->production_cycle_id)->toBe($cycle->id)
        ->and($activity->commodity_id)->toBe($commodity->id)
        ->and($activity->cost)->toBe('1250.50')
        ->and($activity->next_activity)->toBe('Irrigation check')
        ->and($activity->status)->toBe(FarmActivityStatus::Completed)
        ->and($media)->not->toBeNull()
        ->and($media?->disk)->toBe('farmwell_private')
        ->and($media?->getCustomProperty('caption'))->toBe('Planting proof')
        ->and($media?->getCustomProperty('visibility'))->toBe('investor_visible')
        ->and($media?->getCustomProperty('uploaded_by_id'))->toBe($owner->id);

    Storage::disk('farmwell_private')->assertExists($media->getPathRelativeToRoot());

    $this
        ->actingAs($owner)
        ->get(farmwellPhaseThreeRoute('farm-evidence.show', $team, ['media' => $media]))
        ->assertDownload($media->file_name);

    $otherTeam = Team::factory()->create(['name' => 'Other Team']);
    $otherTeam->members()->attach($owner, ['role' => TeamRole::Owner->value]);

    $this
        ->actingAs($owner)
        ->get(farmwellPhaseThreeRoute('farm-evidence.show', $otherTeam, ['media' => $media]))
        ->assertNotFound();

    $this
        ->actingAs($owner)
        ->get(farmwellPhaseThreeRoute('field-diary.index', $team))
        ->assertOk()
        ->assertInertia(fn (Assert $page) => $page
            ->component('field-diary/Index')
            ->where('latestActivities.0.activityType', 'Planting')
            ->where('latestActivities.0.evidence.0.caption', 'Planting proof')
        );

    expect(AuditEvent::query()->where('team_id', $team->id)->pluck('action')->all())
        ->toContain('farm_activity.recorded');
});

test('tasks require delay reasons and status changes are audited', function () {
    [$owner, $team, $farm, $unit, $cycle] = farmwellPhaseThreeContext();
    $assignee = User::factory()->create();
    $team->members()->attach($assignee, ['role' => TeamRole::Member->value]);

    $this
        ->actingAs($owner)
        ->post(farmwellPhaseThreeRoute('farm-tasks.store', $team), [
            'farm_id' => $farm->id,
            'production_unit_id' => $unit->id,
            'production_cycle_id' => $cycle->id,
            'assigned_to_id' => $assignee->id,
            'title' => 'Check irrigation',
            'activity_type' => 'Inspection',
            'description' => 'Verify irrigation lines before noon.',
            'planned_for' => '2026-06-01',
            'due_on' => '2026-06-02',
            'status' => FarmTaskStatus::Delayed->value,
        ])
        ->assertSessionHasErrors('status_reason');

    $this
        ->actingAs($owner)
        ->post(farmwellPhaseThreeRoute('farm-tasks.store', $team), [
            'farm_id' => $farm->id,
            'production_unit_id' => $unit->id,
            'production_cycle_id' => $cycle->id,
            'assigned_to_id' => $assignee->id,
            'title' => 'Check irrigation',
            'activity_type' => 'Inspection',
            'description' => 'Verify irrigation lines before noon.',
            'planned_for' => '2026-06-01',
            'due_on' => '2026-06-02',
            'reminder_at' => '2026-06-01 08:00:00',
            'status' => FarmTaskStatus::Planned->value,
            'investor_visible' => true,
        ])
        ->assertRedirect(farmwellPhaseThreeRoute('farm-tasks.index', $team));

    $task = FarmTask::query()->where('title', 'Check irrigation')->firstOrFail();

    $this
        ->actingAs($owner)
        ->patch(farmwellPhaseThreeRoute('farm-tasks.status.update', $team, ['farm_task' => $task]), [
            'status' => FarmTaskStatus::Delayed->value,
            'status_reason' => 'Pump repair is pending.',
        ])
        ->assertRedirect(farmwellPhaseThreeRoute('farm-tasks.index', $team));

    expect($task->refresh()->status)->toBe(FarmTaskStatus::Delayed)
        ->and($task->status_reason)->toBe('Pump repair is pending.')
        ->and($task->completed_at)->toBeNull()
        ->and($task->completed_by_id)->toBeNull()
        ->and($task->investor_visible)->toBeTrue();

    $this
        ->actingAs($owner)
        ->get(farmwellPhaseThreeRoute('farm-tasks.index', $team))
        ->assertOk()
        ->assertInertia(fn (Assert $page) => $page
            ->component('farm-tasks/Index')
            ->where('tasks.data.0.title', 'Check irrigation')
            ->where('tasks.data.0.statusReason', 'Pump repair is pending.')
        );

    $this
        ->actingAs($owner)
        ->patch(farmwellPhaseThreeRoute('farm-tasks.status.update', $team, ['farm_task' => $task]), [
            'status' => FarmTaskStatus::Completed->value,
        ])
        ->assertRedirect(farmwellPhaseThreeRoute('farm-tasks.index', $team));

    expect($task->refresh()->status)->toBe(FarmTaskStatus::Completed)
        ->and($task->completed_at)->not->toBeNull()
        ->and($task->completed_by_id)->toBe($owner->id);

    expect(AuditEvent::query()->where('team_id', $team->id)->pluck('action')->all())
        ->toContain('farm_task.created', 'farm_task.status_updated');
});

test('whatsapp intake can be converted into official activities or rejected', function () {
    Storage::fake('farmwell_private');

    [$owner, $team, $farm, $unit, $cycle, $commodity] = farmwellPhaseThreeContext();

    $this
        ->actingAs($owner)
        ->post(farmwellPhaseThreeRoute('whatsapp-intakes.store', $team), [
            'farm_id' => $farm->id,
            'production_unit_id' => $unit->id,
            'production_cycle_id' => $cycle->id,
            'commodity_id' => $commodity->id,
            'source_message' => 'We applied compost to Block A today. Cost 900.',
            'source_sender' => 'Field Lead',
            'source_date' => '2026-05-31',
            'normalized_activity_date' => '2026-05-31',
            'normalized_activity_type' => 'Fertilizer',
            'normalized_description' => 'Compost applied to Block A.',
            'normalized_cost' => '900',
            'normalized_next_activity' => 'Water the beds',
            'normalized_investor_safe_summary' => 'Compost applied on schedule.',
            'evidence_caption' => 'Forwarded receipt',
            'evidence' => [
                UploadedFile::fake()->create('compost-receipt.pdf', 64, 'application/pdf'),
            ],
        ])
        ->assertRedirect(farmwellPhaseThreeRoute('whatsapp-intakes.index', $team));

    $intake = WhatsappIntake::query()->firstOrFail();
    $intakeMedia = $intake->getFirstMedia(WhatsappIntake::EvidenceCollection);

    expect($intake->review_status)->toBe(WhatsappIntakeStatus::Pending)
        ->and($intakeMedia)->not->toBeNull()
        ->and($intakeMedia?->getCustomProperty('caption'))->toBe('Forwarded receipt')
        ->and($intakeMedia?->getCustomProperty('visibility'))->toBe('private');

    $this
        ->actingAs($owner)
        ->get(farmwellPhaseThreeRoute('whatsapp-intakes.index', $team))
        ->assertOk()
        ->assertInertia(fn (Assert $page) => $page
            ->component('whatsapp-intakes/Index')
            ->where('pendingIntakes.0.sourceSender', 'Field Lead')
            ->where('pendingIntakes.0.evidence.0.caption', 'Forwarded receipt')
        );

    $this
        ->actingAs($owner)
        ->patch(farmwellPhaseThreeRoute('whatsapp-intakes.convert', $team, ['whatsapp_intake' => $intake]), [
            'farm_id' => $farm->id,
            'production_unit_id' => $unit->id,
            'production_cycle_id' => $cycle->id,
            'commodity_id' => $commodity->id,
            'activity_date' => '2026-05-31',
            'activity_type' => 'Fertilizer',
            'description' => 'Compost applied to Block A.',
            'cost' => '900',
            'next_activity' => 'Water the beds',
            'investor_safe_summary' => 'Compost applied on schedule.',
            'status' => FarmActivityStatus::Completed->value,
        ])
        ->assertRedirect(farmwellPhaseThreeRoute('whatsapp-intakes.index', $team));

    $activity = FarmActivity::query()
        ->where('source_type', 'whatsapp_intake')
        ->where('source_reference_id', $intake->id)
        ->firstOrFail();

    expect($intake->refresh()->review_status)->toBe(WhatsappIntakeStatus::Converted)
        ->and($intake->reviewer_id)->toBe($owner->id)
        ->and($intake->converted_activity_id)->toBe($activity->id)
        ->and($intake->normalized_activity_type)->toBe('Fertilizer')
        ->and($activity->activity_type)->toBe('Fertilizer')
        ->and($activity->status)->toBe(FarmActivityStatus::Completed)
        ->and($activity->getMedia(FarmActivity::EvidenceCollection))->toHaveCount(1);

    $rejectableIntake = WhatsappIntake::factory()->create([
        'team_id' => $team->id,
        'farm_id' => $farm->id,
        'imported_by_id' => $owner->id,
        'source_message' => 'Duplicate message.',
        'review_status' => WhatsappIntakeStatus::Pending,
    ]);

    $this
        ->actingAs($owner)
        ->patch(farmwellPhaseThreeRoute('whatsapp-intakes.reject', $team, ['whatsapp_intake' => $rejectableIntake]), [
            'rejection_reason' => 'Duplicate of converted update.',
        ])
        ->assertRedirect(farmwellPhaseThreeRoute('whatsapp-intakes.index', $team));

    expect($rejectableIntake->refresh()->review_status)->toBe(WhatsappIntakeStatus::Rejected)
        ->and($rejectableIntake->reviewer_id)->toBe($owner->id)
        ->and($rejectableIntake->rejection_reason)->toBe('Duplicate of converted update.');

    expect(AuditEvent::query()->where('team_id', $team->id)->pluck('action')->all())
        ->toContain(
            'whatsapp_intake.created',
            'farm_activity.recorded',
            'whatsapp_intake.converted',
            'whatsapp_intake.rejected',
        );
});

test('whatsapp intake conversion reloads the locked intake before creating an activity', function () {
    [$owner, $team, $farm] = farmwellPhaseThreeContext();
    $intake = WhatsappIntake::factory()->create([
        'team_id' => $team->id,
        'farm_id' => $farm->id,
        'imported_by_id' => $owner->id,
        'review_status' => WhatsappIntakeStatus::Pending,
    ]);

    WhatsappIntake::query()
        ->whereKey($intake->id)
        ->update(['review_status' => WhatsappIntakeStatus::Converted]);

    expect(fn () => app(ConvertWhatsappIntake::class)->handle(
        team: $team,
        intake: $intake,
        reviewer: $owner,
        activityAttributes: [],
        normalizedAttributes: [],
    ))->toThrow(ValidationException::class);

    expect(FarmActivity::query()
        ->where('source_type', 'whatsapp_intake')
        ->where('source_reference_id', $intake->id)
        ->exists())->toBeFalse();
});

test('phase three validation keeps field records scoped to the current team and farm', function () {
    [$owner, $team, $farm] = farmwellPhaseThreeContext();
    $otherTeam = Team::factory()->create(['name' => 'Other Field Ops']);
    $otherFarm = Farm::factory()->create(['team_id' => $otherTeam->id]);
    $otherUnit = ProductionUnit::factory()->create([
        'team_id' => $otherTeam->id,
        'farm_id' => $otherFarm->id,
    ]);
    $otherCycle = ProductionCycle::factory()->create([
        'team_id' => $otherTeam->id,
        'farm_id' => $otherFarm->id,
    ]);
    $otherTask = FarmTask::factory()->create([
        'team_id' => $otherTeam->id,
        'farm_id' => $otherFarm->id,
    ]);
    $otherIntake = WhatsappIntake::factory()->create([
        'team_id' => $otherTeam->id,
        'farm_id' => $otherFarm->id,
        'review_status' => WhatsappIntakeStatus::Pending,
    ]);

    $this
        ->actingAs($owner)
        ->post(farmwellPhaseThreeRoute('farm-activities.store', $team), [
            'farm_id' => $otherFarm->id,
            'activity_date' => '2026-05-31',
            'activity_type' => 'Inspection',
            'description' => 'Wrong team farm should fail.',
        ])
        ->assertSessionHasErrors('farm_id');

    $this
        ->actingAs($owner)
        ->post(farmwellPhaseThreeRoute('farm-tasks.store', $team), [
            'farm_id' => $farm->id,
            'production_unit_id' => $otherUnit->id,
            'production_cycle_id' => $otherCycle->id,
            'assigned_to_id' => User::factory()->create()->id,
            'title' => 'Wrong farm task',
            'due_on' => '2026-06-01',
        ])
        ->assertSessionHasErrors(['production_unit_id', 'production_cycle_id', 'assigned_to_id']);

    $this
        ->actingAs($owner)
        ->patch(farmwellPhaseThreeRoute('farm-tasks.status.update', $team, ['farm_task' => $otherTask]), [
            'status' => FarmTaskStatus::Completed->value,
        ])
        ->assertNotFound();

    $this
        ->actingAs($owner)
        ->post(farmwellPhaseThreeRoute('whatsapp-intakes.store', $team), [
            'farm_id' => $farm->id,
            'production_unit_id' => $otherUnit->id,
            'production_cycle_id' => $otherCycle->id,
            'source_message' => 'Wrong farm intake should fail.',
        ])
        ->assertSessionHasErrors(['production_unit_id', 'production_cycle_id']);

    $this
        ->actingAs($owner)
        ->patch(farmwellPhaseThreeRoute('whatsapp-intakes.convert', $team, ['whatsapp_intake' => $otherIntake]), [
            'farm_id' => $farm->id,
            'activity_date' => '2026-05-31',
            'activity_type' => 'Inspection',
            'description' => 'Wrong team intake should fail.',
        ])
        ->assertNotFound();
});

test('diary photo uploads accept the advertised size and reject oversized evidence without saving a partial entry', function () {
    Storage::fake('farmwell_private');
    [$operator, $team, $farm] = farmwellPhaseThreeContext(TeamRole::Operator);
    $attributes = [
        'farm_id' => $farm->id,
        'activity_date' => '2026-11-11',
        'activity_type' => 'Inspection',
        'description' => 'Phone photo upload regression.',
    ];

    $this->actingAs($operator)->post(farmwellPhaseThreeRoute('farm-activities.store', $team), [
        ...$attributes,
        'evidence' => [
            UploadedFile::fake()->image('phone.jpg')->size(6 * 1024),
            UploadedFile::fake()->image('large.jpg')->size(10 * 1024),
        ],
    ])->assertSessionHasNoErrors()->assertRedirect(farmwellPhaseThreeRoute('field-diary.index', $team));

    $activity = FarmActivity::query()->sole();
    expect($activity->getMedia(FarmActivity::EvidenceCollection))->toHaveCount(2);

    $this->post(farmwellPhaseThreeRoute('farm-activities.store', $team), [
        ...$attributes,
        'evidence' => [
            UploadedFile::fake()->image('valid.jpg'),
            UploadedFile::fake()->image('too-large.jpg')->size(10 * 1024 + 1),
        ],
    ])->assertSessionHasErrors('evidence.1');

    expect(FarmActivity::query()->count())->toBe(1);
    expect($activity->fresh()->getMedia(FarmActivity::EvidenceCollection))->toHaveCount(2);
});

test('field operators can submit photo evidence without finance or team administration access', function () {
    Storage::fake('farmwell_private');
    [$operator, $team, $farm, $unit, $cycle, $commodity] = farmwellPhaseThreeContext(TeamRole::Operator);

    $this->actingAs($operator)->post(farmwellPhaseThreeRoute('farm-activities.store', $team), [
        'farm_id' => $farm->id,
        'production_unit_id' => $unit->id,
        'production_cycle_id' => $cycle->id,
        'commodity_id' => $commodity->id,
        'activity_date' => '2026-05-31',
        'activity_type' => 'Inspection',
        'description' => 'Field inspection with a photo.',
        'status' => FarmActivityStatus::Completed->value,
        'evidence' => [UploadedFile::fake()->image('field.jpg')],
    ])->assertRedirect(farmwellPhaseThreeRoute('field-diary.index', $team));

    $media = FarmActivity::query()->firstOrFail()->getFirstMedia(FarmActivity::EvidenceCollection);
    expect($media)->not->toBeNull();
    Storage::disk('farmwell_private')->assertExists($media->getPathRelativeToRoot());
    $this->get(farmwellPhaseThreeRoute('farm-evidence.show', $team, ['media' => $media]))->assertDownload();
    $intake = WhatsappIntake::factory()->create([
        'team_id' => $team->id,
        'farm_id' => $farm->id,
        'imported_by_id' => $operator->id,
    ]);
    $intakeEvidence = $intake->addMedia(UploadedFile::fake()->image('intake.jpg'))
        ->toMediaCollection(WhatsappIntake::EvidenceCollection, 'farmwell_private');
    $this->get(farmwellPhaseThreeRoute('farm-evidence.show', $team, ['media' => $intakeEvidence]))->assertForbidden();
    $this->post(farmwellPhaseThreeRoute('farm-tasks.store', $team), [
        'farm_id' => $farm->id,
        'title' => 'Check irrigation',
        'due_on' => '2026-06-02',
        'status' => FarmTaskStatus::Planned->value,
    ])->assertRedirect(farmwellPhaseThreeRoute('farm-tasks.index', $team));
    $task = FarmTask::query()->where('title', 'Check irrigation')->firstOrFail();
    $this->patch(farmwellPhaseThreeRoute('farm-tasks.status.update', $team, ['farm_task' => $task]), [
        'status' => FarmTaskStatus::Completed->value,
    ])->assertRedirect(farmwellPhaseThreeRoute('farm-tasks.index', $team));
    $this->get(farmwellPhaseThreeRoute('farms.index', $team))->assertForbidden();
    $this->post(farmwellPhaseThreeRoute('farms.store', $team), [])->assertForbidden();
    $this->get(farmwellPhaseThreeRoute('whatsapp-intakes.index', $team))->assertForbidden();
    $this->post(farmwellPhaseThreeRoute('whatsapp-intakes.store', $team), [])->assertForbidden();
    $this->get(farmwellPhaseThreeRoute('activity-exports.index', $team))->assertForbidden();
    $this->get(farmwellPhaseThreeRoute('finance.index', $team))->assertForbidden();
    $this->get(route('teams.edit', $team))->assertForbidden();
    $this->patch(route('teams.update', $team), ['name' => 'Changed'])->assertForbidden();
});

test('farm operations evidence serves resized thumb and preview variants for photos and rejects non-image files', function () {
    Storage::fake('farmwell_private');
    [$owner, $team, $farm, $unit, $cycle] = farmwellPhaseThreeContext();

    $activity = FarmActivity::factory()->create([
        'team_id' => $team->id,
        'farm_id' => $farm->id,
        'production_cycle_id' => $cycle->id,
    ]);

    $photo = $activity
        ->addMedia(UploadedFile::fake()->image('diary-wide.jpg', 2000, 1200))
        ->toMediaCollection(FarmActivity::EvidenceCollection, 'farmwell_private');

    $pdf = $activity
        ->addMedia(UploadedFile::fake()->create('note.pdf', 12, 'application/pdf'))
        ->toMediaCollection(FarmActivity::EvidenceCollection, 'farmwell_private');

    $log = ProductionLog::factory()->create([
        'team_id' => $team->id,
        'farm_id' => $farm->id,
        'production_cycle_id' => $cycle->id,
    ]);
    $logPhoto = $log
        ->addMedia(UploadedFile::fake()->image('log-wide.jpg', 1800, 1000))
        ->toMediaCollection(ProductionLog::EvidenceCollection, 'farmwell_private');

    $thumbUrl = farmwellPhaseThreeRoute('farm-evidence.show', $team, ['media' => $photo, 'thumb' => 1]);
    $previewUrl = farmwellPhaseThreeRoute('farm-evidence.show', $team, ['media' => $photo, 'preview' => 1]);

    $this->actingAs($owner)
        ->get(farmwellPhaseThreeRoute('field-diary.index', $team))
        ->assertOk()
        ->assertInertia(fn (Assert $page) => $page
            ->where('latestActivities.0.evidence.0.thumbnailUrl', $thumbUrl)
            ->where('latestActivities.0.evidence.0.previewUrl', $previewUrl)
            ->where('latestActivities.0.evidence.1.thumbnailUrl', null)
            ->where('latestActivities.0.evidence.1.previewUrl', null));

    $this->actingAs($owner)
        ->get(farmwellPhaseThreeRoute('farms.production-cycles.show', $team, ['farm' => $farm, 'production_cycle' => $cycle]))
        ->assertOk()
        ->assertInertia(fn (Assert $page) => $page
            ->where('logs.0.evidence.0.thumbnailUrl', farmwellPhaseThreeRoute('farm-evidence.show', $team, ['media' => $logPhoto, 'thumb' => 1]))
            ->where('logs.0.evidence.0.previewUrl', farmwellPhaseThreeRoute('farm-evidence.show', $team, ['media' => $logPhoto, 'preview' => 1])));

    $thumbResponse = $this->get($thumbUrl)
        ->assertOk()
        ->assertHeader('Content-Type', 'image/jpeg')
        ->assertHeader('Cache-Control', 'max-age=3600, private');
    expect(imagesx(imagecreatefromstring($thumbResponse->getContent())))->toBe(480);

    $previewResponse = $this->get($previewUrl)
        ->assertOk()
        ->assertHeader('Content-Type', 'image/jpeg')
        ->assertHeader('Cache-Control', 'max-age=3600, private');
    expect(imagesx(imagecreatefromstring($previewResponse->getContent())))->toBe(1600);

    $this->get(farmwellPhaseThreeRoute('farm-evidence.show', $team, ['media' => $pdf, 'thumb' => 1]))->assertNotFound();
    $this->get(farmwellPhaseThreeRoute('farm-evidence.show', $team, ['media' => $pdf, 'preview' => 1]))->assertNotFound();
});
