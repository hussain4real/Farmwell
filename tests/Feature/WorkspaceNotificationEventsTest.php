<?php

use App\Actions\FarmOperations\CreateFarmTask;
use App\Actions\Investors\DecideApprovalRequest;
use App\Enums\ApprovalRequestStatus;
use App\Enums\ApprovalRequestType;
use App\Enums\FarmTaskStatus;
use App\Enums\TeamRole;
use App\Http\Middleware\SignalQueuedWork;
use App\Models\ApprovalRequest;
use App\Models\Farm;
use App\Models\FarmTask;
use App\Models\Team;
use App\Models\User;
use App\Models\WorkspaceNotification;
use Illuminate\Support\Facades\DB;
use Inertia\Testing\AssertableInertia as Assert;

beforeEach(function () {
    $this->withoutVite();
    $this->team = Team::factory()->create();
    $this->farm = Farm::factory()->for($this->team)->create();
    $this->owner = User::factory()->create();
    $this->operator = User::factory()->create();
    $this->team->members()->attach([
        $this->owner->id => ['role' => TeamRole::Owner],
        $this->operator->id => ['role' => TeamRole::Operator],
    ]);
});

test('assigned task alerts and local-time reminders reach their recipients once', function () {
    $this->travelTo(now()->setDate(2026, 12, 1)->setTime(6, 0));
    $this->actingAs($this->owner)->post(route('farm-tasks.store', $this->team), [
        'farm_id' => $this->farm->id,
        'title' => 'Check the beds',
        'assigned_to_id' => $this->operator->id,
        'due_on' => '2026-12-02',
        'reminder_at' => '2026-12-01T09:05:00+03:00',
    ])->assertSessionHasNoErrors()->assertRedirect()->assertHeader(SignalQueuedWork::Header, 'due:'.now()->timestamp);
    $task = FarmTask::sole();
    expect($task->reminder_at->toDateTimeString())->toBe('2026-12-01 06:05:00');
    $this->assertDatabaseHas('workspace_notifications', ['kind' => 'task.assigned', 'subject_id' => $task->id, 'user_id' => $this->operator->id]);

    $this->artisan('farmwell:send-task-reminders')->assertSuccessful();
    $this->assertDatabaseCount('workspace_notifications', 1);

    $unassigned = FarmTask::factory()->for($this->team)->for($this->farm)->create(['reminder_at' => $task->reminder_at, 'created_by_id' => $this->owner->id]);
    $finished = FarmTask::factory()->for($this->team)->for($this->farm)->create(['reminder_at' => $task->reminder_at, 'status' => FarmTaskStatus::Completed]);
    $this->travel(6)->minutes();
    $this->artisan('farmwell:send-task-reminders')->assertSuccessful();
    $this->artisan('farmwell:send-task-reminders')->assertSuccessful();

    $this->assertDatabaseCount('workspace_notifications', 3);
    $this->assertDatabaseHas('workspace_notifications', ['kind' => 'task.reminder', 'subject_id' => $task->id, 'user_id' => $this->operator->id]);
    $this->assertDatabaseHas('workspace_notifications', ['kind' => 'task.reminder', 'subject_id' => $unassigned->id, 'user_id' => $this->owner->id]);
    $this->assertDatabaseMissing('workspace_notifications', ['subject_id' => $finished->id]);

    $this->get(route('farm-tasks.index', ['current_team' => $this->team, 'task' => $finished->id]))
        ->assertInertia(fn (Assert $page) => $page->where('upcomingTasks.0.id', $finished->id)->has('assignees', 2));
});

test('the daily digest and due task scans skip frozen workspaces', function () {
    config(['notifications.frozen_team_id' => (string) $this->team->id, 'notifications.frozen_team_slug' => $this->team->slug]);
    $task = FarmTask::factory()->for($this->team)->for($this->farm)->create([
        'assigned_to_id' => $this->operator->id,
        'reminder_at' => now()->subMinute(),
        'due_on' => now()->subDay(),
    ]);
    $this->artisan('farmwell:send-task-reminders')->assertSuccessful();
    $this->artisan('farmwell:send-daily-reminders')->assertSuccessful();
    $this->assertDatabaseCount('workspace_notifications', 0);
    expect($task->fresh()->getAttribute('reminder_sent_at'))->toBeNull();
});

test('a rolled back assignment discards both the inbox entry and email delivery', function () {
    DB::beginTransaction();
    try {
        app(CreateFarmTask::class)->handle($this->team, $this->owner, [
            'farm_id' => $this->farm->id,
            'title' => 'Inspect coop',
            'due_on' => today(),
            'assigned_to_id' => $this->operator->id,
        ]);
        $this->assertDatabaseCount('workspace_notifications', 1);
        $this->assertDatabaseCount('notification_deliveries', 1);
    } finally {
        DB::rollBack();
    }

    $this->assertDatabaseCount('workspace_notifications', 0);
    $this->assertDatabaseCount('notification_deliveries', 0);
    $this->assertDatabaseCount('farm_tasks', 0);
});

test('the workspace owner gets the clarification when the requester has lost approval access', function () {
    $request = ApprovalRequest::factory()->for($this->team)->create([
        'request_type' => ApprovalRequestType::PlanChange,
        'requested_by_id' => $this->operator->id,
    ]);
    app(DecideApprovalRequest::class)->handle($this->team, $request, $this->owner, ApprovalRequestStatus::ClarificationRequested, comment: 'Please confirm.');
    $notice = WorkspaceNotification::sole();
    expect($notice->kind)->toBe('approval.clarification')
        ->and($notice->user_id)->toBe($this->owner->id)
        ->and($notice->subject_id)->toBe($request->id);
});
