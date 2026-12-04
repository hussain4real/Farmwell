<?php

use App\Actions\FarmOperations\BuildDailyOperationalReminders;
use App\Actions\Notifications\RecordWorkspaceNotification;
use App\Actions\Notifications\SendWorkspacePush;
use App\Enums\FarmTaskStatus;
use App\Jobs\DeliverWorkspaceNotification;
use App\Models\Farm;
use App\Models\FarmTask;
use App\Models\NotificationDelivery;
use App\Models\PushSubscription;
use App\Models\User;
use App\Models\WorkspaceNotification;
use App\Notifications\FarmOperations\DailyFarmRemindersNotification;
use App\Notifications\WorkspaceAlert;
use Illuminate\Http\Client\Request;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Http;
use Illuminate\Support\Facades\Log;
use Illuminate\Support\Facades\Notification;
use Minishlink\WebPush\VAPID;

function deliveryTask(User $user): FarmTask
{
    return FarmTask::factory()->create([
        'farm_id' => Farm::factory()->create(['team_id' => $user->current_team_id])->id,
        'created_by_id' => $user->id, 'assigned_to_id' => $user->id,
    ]);
}

function deliveryDevice(User $user, string $endpoint): PushSubscription
{
    $keys = VAPID::createVapidKeys();

    return PushSubscription::create([
        'user_id' => $user->id, 'endpoint_hash' => hash('sha256', $endpoint), 'endpoint' => $endpoint,
        'public_key' => $keys['publicKey'], 'auth_token' => rtrim(strtr(base64_encode(random_bytes(16)), '+/', '-_'), '='),
    ]);
}

function configureDeliveryVapid(): void
{
    $keys = VAPID::createVapidKeys();
    config(['notifications.vapid' => [
        'subject' => 'mailto:push@example.org',
        'public_key' => $keys['publicKey'], 'private_key' => $keys['privateKey'],
    ]]);
}

it('records inbox and separate deliveries atomically once per event and recipient', function () {
    $user = User::factory()->create();
    $task = deliveryTask($user);
    $device = deliveryDevice($user, 'https://fcm.googleapis.com/fcm/send/one');
    deliveryDevice($user, 'https://fcm.googleapis.com/fcm/send/two');
    $record = app(RecordWorkspaceNotification::class);

    expect(fn () => DB::transaction(function () use ($record, $user, $task) {
        $record->handle($user->currentTeam, $user, 'task.assigned', 'first', $task->id);
        throw new RuntimeException('roll back');
    }))->toThrow(RuntimeException::class);
    $this->assertDatabaseEmpty('workspace_notifications');
    $this->assertDatabaseEmpty('notification_deliveries');

    $record->handle($user->currentTeam, $user, 'task.assigned', 'first', $task->id);
    $record->handle($user->currentTeam, $user, 'task.assigned', 'first', $task->id);
    $record->handle($user->currentTeam, User::factory()->create(), 'task.assigned', 'first', $task->id);

    $this->assertDatabaseCount('workspace_notifications', 1);
    $this->assertDatabaseCount('notification_deliveries', 3);
    $this->assertDatabaseHas('notification_deliveries', ['channel' => 'push', 'target_id' => $device->id]);
    expect(DB::table('push_subscriptions')->find($device->id)->endpoint)->not->toBe($device->endpoint);
});

it('sends an email with an authenticated link and never resends a delivered alert', function () {
    $user = User::factory()->create();
    $task = deliveryTask($user);
    app(RecordWorkspaceNotification::class)->handle($user->currentTeam, $user, 'task.assigned', 'assigned', $task->id);
    Notification::fake();

    $this->artisan('farmwell:dispatch-notifications')->assertSuccessful();
    (new DeliverWorkspaceNotification(NotificationDelivery::sole()->id))->handle(app(SendWorkspacePush::class));

    $notice = WorkspaceNotification::sole();
    Notification::assertSentTo($user, WorkspaceAlert::class, function (WorkspaceAlert $alert) use ($user, $notice) {
        $mail = $alert->toMail($user);

        return $mail->subject === 'New farm task assigned to you'
            && $mail->actionUrl === route('notifications.open', [$user->currentTeam, $notice]);
    });
    Notification::assertCount(1);
    $this->assertDatabaseHas('notification_deliveries', ['status' => 'sent', 'attempts' => 1]);
});

it('rechecks eligibility when delivering a queued notification', function (string $change) {
    $user = User::factory()->create();
    $task = deliveryTask($user);
    app(RecordWorkspaceNotification::class)->handle($user->currentTeam, $user, 'task.reminder', 'due', $task->id);
    match ($change) {
        'email disabled' => $user->forceFill(['operations_email_enabled' => false])->save(),
        'completed task' => $task->update(['status' => FarmTaskStatus::Completed]),
        'removed member' => $user->currentTeam->members()->detach($user),
        'workspace archived' => $user->currentTeam->delete(),
    };
    Notification::fake();

    $this->artisan('farmwell:dispatch-notifications')->assertSuccessful();

    $this->assertDatabaseHas('notification_deliveries', ['status' => 'skipped']);
    Notification::assertNothingSent();
})->with(['email disabled', 'completed task', 'removed member', 'workspace archived']);

it('sends encrypted push per device and handles revoked or expired subscriptions independently', function () {
    $user = User::factory()->unverified()->create();
    $task = deliveryTask($user);
    $endpoint = 'https://fcm.googleapis.com/fcm/send/';
    $sent = deliveryDevice($user, $endpoint.'current');
    $expired = deliveryDevice($user, $endpoint.'expired');
    $revoked = deliveryDevice($user, $endpoint.'revoked');
    configureDeliveryVapid();
    Http::preventStrayRequests();
    Http::fake([$sent->endpoint => Http::response('', 201), $expired->endpoint => Http::response('', 410)]);
    app(RecordWorkspaceNotification::class)->handle($user->currentTeam, $user, 'task.assigned', 'device', $task->id);
    $revoked->delete();

    $this->artisan('farmwell:dispatch-notifications')->assertSuccessful();

    Http::assertSent(fn (Request $request): bool => $request->url() === $sent->endpoint
        && $request->hasHeader('Content-Encoding', 'aes128gcm') && $request->hasHeader('Authorization')
        && ! str_contains($request->body(), 'Open Farmwell'));
    Http::assertSentCount(2);
    $this->assertDatabaseCount('notification_deliveries', 3);
    $this->assertDatabaseHas('notification_deliveries', ['target_id' => $sent->id, 'status' => 'sent']);
    $this->assertDatabaseHas('notification_deliveries', ['target_id' => $expired->id, 'status' => 'skipped']);
    $this->assertModelMissing($expired);
    $this->assertDatabaseHas('notification_deliveries', ['target_id' => $revoked->id, 'status' => 'skipped']);
});

it('backs off transient failures and records terminal failures by channel', function () {
    $this->freezeTime();
    $user = User::factory()->unverified()->create();
    $task = deliveryTask($user);
    $device = deliveryDevice($user, 'https://fcm.googleapis.com/fcm/send/unavailable');
    configureDeliveryVapid();
    Http::fake([$device->endpoint => Http::sequence()->push('', 503)->push('', 429)->push('', 400)]);
    Log::spy();
    app(RecordWorkspaceNotification::class)->handle($user->currentTeam, $user, 'task.assigned', 'retry', $task->id);

    $this->artisan('farmwell:dispatch-notifications')->assertSuccessful();
    $this->artisan('farmwell:dispatch-notifications')->assertSuccessful();
    Http::assertSentCount(1);
    $this->assertDatabaseHas('notification_deliveries', ['status' => 'pending', 'attempts' => 1]);
    $this->travel(1)->minutes();
    $this->artisan('farmwell:dispatch-notifications')->assertSuccessful();
    $this->travel(2)->minutes();
    $this->artisan('farmwell:dispatch-notifications')->assertSuccessful();

    $this->assertDatabaseHas('notification_deliveries', ['status' => 'failed', 'attempts' => 3]);
    Log::shouldHaveReceived('error')->once()->withArgs(fn ($message, $context) => $context['channel'] === 'push');
});

it('delivers the existing operational summary by email and never schedules digest push', function () {
    $owner = User::factory()->create();
    deliveryDevice($owner, 'https://fcm.googleapis.com/fcm/send/digest');
    $digest = app(BuildDailyOperationalReminders::class)->handle($owner->currentTeam);
    app(RecordWorkspaceNotification::class)->handle($owner->currentTeam, $owner, 'operations.digest', 'digest:today', $owner->current_team_id, $digest);
    Notification::fake();

    $this->artisan('farmwell:dispatch-notifications')->assertSuccessful();

    $this->assertDatabaseCount('notification_deliveries', 1);
    $this->assertDatabaseHas('notification_deliveries', ['channel' => 'email', 'status' => 'sent']);
    Notification::assertSentTo($owner, DailyFarmRemindersNotification::class,
        fn ($alert): bool => $alert->digest['date'] === $digest['date'] && $alert->team->is($owner->currentTeam));
});

it('respects per-category push preferences and defers delivery during pause and quiet hours', function () {
    $this->travelTo(now()->setDate(2026, 12, 1)->setTime(22, 30)); // 23:30 in Africa/Lagos (+1)
    $user = User::factory()->create([
        'notification_timezone' => 'Africa/Lagos',
        'notification_preferences' => [
            'channels' => [
                'operations' => ['push' => false],
                'finance' => ['push' => true],
            ],
            'quiet_hours' => [
                'enabled' => true,
                'start' => '22:00',
                'end' => '07:00',
            ],
        ],
    ]);
    $task = deliveryTask($user);
    $device = deliveryDevice($user, 'https://fcm.googleapis.com/fcm/send/quiet');

    // Push disabled for operations skips creating push delivery; quiet hours schedule email at 07:00 Lagos (06:00 UTC)
    app(RecordWorkspaceNotification::class)->handle($user->currentTeam, $user, 'task.assigned', 'quiet-overnight', $task->id);

    $delivery = NotificationDelivery::sole();
    expect($delivery->channel)->toBe('email')
        ->and($delivery->available_at)->toBe('2026-12-02 06:00:00');

    // Also test delivery job deferral if a delivery was queued before quiet hours/pause were enabled
    $user->forceFill(['notifications_paused_until' => now()->addHours(2)])->save();
    $delivery->update(['available_at' => now()]);
    Notification::fake();

    $this->artisan('farmwell:dispatch-notifications')->assertSuccessful();
    Notification::assertNothingSent();
    expect($delivery->fresh()->status)->toBe('pending')
        ->and($delivery->fresh()->attempts)->toBe(0);

    // Check early-morning overnight, daytime quiet window, equal start==end, and pausedAt helper branches
    $user->forceFill([
        'notifications_paused_until' => null,
        'notification_preferences' => [
            'channels' => ['operations' => ['push' => true]],
            'quiet_hours' => ['enabled' => true, 'start' => '22:00', 'end' => '07:00'],
        ],
    ])->save();
    $prefs = $user->fresh()->notificationPreferences();
    expect($prefs->pausedUntil())->toBeNull()
        ->and($prefs->nextDeliveryAt(now()->setDate(2026, 12, 2)->setTime(3, 0))->toDateTimeString())->toBe('2026-12-02 06:00:00')
        ->and($prefs->nextDeliveryAt(now()->setDate(2026, 12, 2)->setTime(10, 0))->toDateTimeString())->toBe('2026-12-02 10:00:00');

    $user->forceFill([
        'notification_preferences' => [
            'quiet_hours' => ['enabled' => true, 'start' => '12:00', 'end' => '14:00'],
        ],
    ])->save();
    expect($user->fresh()->notificationPreferences()->nextDeliveryAt(now()->setDate(2026, 12, 2)->setTime(12, 30))->toDateTimeString())
        ->toBe('2026-12-02 13:00:00');

    // Disabling push before job runs causes queued push delivery to be skipped
    app(RecordWorkspaceNotification::class)->handle($user->currentTeam, $user, 'task.assigned', 'push-skip', $task->id);
    $pushDelivery = NotificationDelivery::where('channel', 'push')->firstOrFail();
    $user->forceFill([
        'notification_preferences' => [
            'channels' => ['operations' => ['push' => false]],
            'quiet_hours' => ['enabled' => false, 'start' => '07:00', 'end' => '07:00'],
        ],
    ])->save();
    $pushDelivery->update(['available_at' => now()]);
    $this->travel(2)->hours();
    $this->artisan('farmwell:dispatch-notifications')->assertSuccessful();
    expect($pushDelivery->fresh()->status)->toBe('skipped');

    // A delivery whose attempts already reached MaxAttempts fails without dispatching
    $exhausted = NotificationDelivery::create([
        'workspace_notification_id' => $pushDelivery->workspace_notification_id,
        'channel' => 'email',
        'target_id' => 999,
        'status' => 'pending',
        'attempts' => 5,
        'available_at' => now()->subMinute(),
    ]);
    Log::spy();
    (new DeliverWorkspaceNotification($exhausted->id))->handle(app(SendWorkspacePush::class));
    expect($exhausted->fresh()->status)->toBe('failed');
});
