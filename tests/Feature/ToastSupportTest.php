<?php

use App\Enums\TeamRole;
use App\Models\Farm;
use App\Models\FarmTask;
use App\Models\Team;
use App\Models\User;
use App\Support\Toast;

test('toast builder constructs structured payloads for every variant', function () {
    $success = Toast::success('Saved')
        ->description('All records updated.')
        ->duration(5000)
        ->action('Undo', '/undo', 'post', ['id' => 7], preserveScroll: false)
        ->cancel('Dismiss');

    expect($success->toArray())->toBe([
        'type' => 'success',
        'message' => 'Saved',
        'description' => 'All records updated.',
        'duration' => 5000,
        'action' => [
            'label' => 'Undo',
            'url' => '/undo',
            'method' => 'post',
            'preserveScroll' => false,
            'data' => ['id' => 7],
        ],
        'cancel' => ['label' => 'Dismiss'],
    ]);

    expect(Toast::info('Heads up')->toArray())->toBe(['type' => 'info', 'message' => 'Heads up'])
        ->and(Toast::warning('Careful')->toArray())->toBe(['type' => 'warning', 'message' => 'Careful'])
        ->and(Toast::error('Failed')->toArray())->toBe(['type' => 'error', 'message' => 'Failed']);
});

test('scheduling a task flashes an actionable view-task toast', function () {
    $user = User::factory()->create();
    $team = Team::factory()->create();
    $team->members()->attach($user, ['role' => TeamRole::Owner->value]);
    $farm = Farm::factory()->for($team)->create();

    $response = $this->actingAs($user)->post(route('farm-tasks.store', $team), [
        'farm_id' => $farm->id,
        'title' => 'Inspect irrigation valves',
        'due_on' => '2026-12-10',
    ]);

    $task = FarmTask::sole();
    $response->assertRedirect();

    expect($this->app['session']->get('inertia.flash_data.toast'))->toBe([
        'type' => 'success',
        'message' => 'Task scheduled.',
        'description' => 'Inspect irrigation valves',
        'action' => [
            'label' => 'View task',
            'url' => route('farm-tasks.index', ['current_team' => $team, 'task' => $task->id]),
            'method' => 'get',
            'preserveScroll' => true,
        ],
    ]);
});
