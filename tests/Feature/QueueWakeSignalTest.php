<?php

use App\Http\Middleware\SignalQueuedWork;
use App\Jobs\GenerateAiSummary;
use App\Models\FarmTask;
use App\Models\NotificationDelivery;
use App\Models\User;
use App\Models\WorkspaceNotification;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Route;
use Illuminate\Support\Facades\Schedule;

test('database jobs signal the worker only after they commit', function () {
    Route::post('/test-queued-work', function () {
        DB::transaction(function () {
            GenerateAiSummary::dispatch(1)->onConnection('database')->beforeCommit();
        });

        return response()->noContent();
    });
    Route::post('/test-rolled-back-work', function () {
        DB::beginTransaction();
        GenerateAiSummary::dispatch(2)->onConnection('database')->beforeCommit();
        DB::rollBack();

        return response()->noContent();
    });

    $this->post('/test-queued-work')->assertNoContent()->assertHeader(SignalQueuedWork::Header, '1');
    $this->post('/test-rolled-back-work', [], [SignalQueuedWork::Header => '1'])
        ->assertNoContent()->assertHeaderMissing(SignalQueuedWork::Header);
    $this->assertDatabaseCount('jobs', 1);
});

test('the next worker deadline follows open reminders, delivery retries and queue reservations', function () {
    $this->travelTo(now()->startOfMinute());
    $this->artisan('ops:next-queue-wake')->expectsOutput('0')->assertSuccessful();
    $owner = User::factory()->create();
    $task = FarmTask::factory()->create(['reminder_at' => now()->addHours(2)]);
    config(['notifications.frozen_team_id' => $task->team_id]);
    $this->artisan('ops:next-queue-wake')->expectsOutput('0')->assertSuccessful();
    config(['notifications.frozen_team_id' => null]);
    $this->artisan('ops:next-queue-wake')->expectsOutput((string) now()->addHours(2)->timestamp)->assertSuccessful();

    $notice = WorkspaceNotification::create(['team_id' => $task->team_id, 'user_id' => $owner->id, 'kind' => 'task.reminder', 'subject_id' => $task->id, 'event_key' => 'test', 'context' => []]);
    $delivery = NotificationDelivery::create(['workspace_notification_id' => $notice->id, 'channel' => 'email', 'target_id' => 0, 'available_at' => now()->addHour()]);
    $this->artisan('ops:next-queue-wake')->expectsOutput((string) now()->addHour()->timestamp)->assertSuccessful();

    GenerateAiSummary::dispatch(52)->onConnection('database')->delay(now()->addMinutes(10));
    $this->artisan('ops:next-queue-wake')->expectsOutput((string) now()->addMinutes(10)->timestamp)->assertSuccessful();
    DB::table('jobs')->update(['reserved_at' => now()->timestamp]);
    $this->artisan('ops:next-queue-wake')->expectsOutput((string) (now()->timestamp + config('queue.connections.database.retry_after')))->assertSuccessful();
    DB::table('jobs')->delete();
    $delivery->update(['status' => 'sent']);
    $task->update(['status' => 'completed']);
    $this->artisan('ops:next-queue-wake')->expectsOutput('0')->assertSuccessful();
});

test('notification hints use only committed deadlines and preserve the earliest one in a request', function () {
    $this->travelTo(now()->startOfMinute());
    Route::post('/test-deadline', function () {
        DB::transaction(fn () => SignalQueuedWork::notifyAt(now()->addHours(4)));
        DB::beginTransaction();
        SignalQueuedWork::notifyAt(now());
        DB::rollBack();
        DB::transaction(fn () => SignalQueuedWork::notifyAt(now()->addHours(6)));

        return response()->noContent();
    });
    $this->post('/test-deadline')->assertNoContent()->assertHeader(SignalQueuedWork::Header, 'due:'.now()->addHours(4)->timestamp);
});

test('disabling daily housekeeping still allows due notification and task scans', function () {
    $this->artisan('schedule:list')->assertSuccessful();
    config(['notifications.daily_schedule_enabled' => false]);
    $events = collect(Schedule::events());
    foreach (['farmwell:send-daily-reminders', 'ai:sync-model-prices', 'farmwell:send-task-reminders', 'farmwell:dispatch-notifications'] as $name) {
        $event = $events->first(fn ($event) => str_contains($event->command, $name));
        expect($event->filtersPass(app()))->toBe(in_array($name, ['farmwell:send-task-reminders', 'farmwell:dispatch-notifications'], true));
    }
});
