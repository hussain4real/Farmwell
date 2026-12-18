<?php

use App\Actions\Notifications\NotificationAccess;
use App\Enums\ApprovalRequestStatus;
use App\Enums\FarmTaskStatus;
use App\Enums\PlatformRole;
use App\Enums\TeamRole;
use App\Http\Controllers\Settings\NotificationSettingsController;
use App\Http\Middleware\EnsurePlatformImpersonationValid;
use App\Http\Middleware\SignalQueuedWork;
use App\Models\ApprovalRequest;
use App\Models\AuditEvent;
use App\Models\FarmTask;
use App\Models\InvestorAgreement;
use App\Models\NotificationDelivery;
use App\Models\PushSubscription;
use App\Models\Team;
use App\Models\User;
use App\Models\WorkspaceNotification;
use App\Support\PlatformImpersonation;
use Inertia\Testing\AssertableInertia as Assert;

beforeEach(function () {
    $this->withoutVite();
    $this->member = User::factory()->create();
    $this->workspace = Team::factory()->create();
    $this->workspace->members()->attach($this->member, ['role' => TeamRole::Owner->value]);
    $this->actingAs($this->member);
});

function inboxNotice(Team $team, User $user, string $kind, int $id): WorkspaceNotification
{
    return WorkspaceNotification::create(['team_id' => $team->id, 'user_id' => $user->id, 'kind' => $kind,
        'event_key' => fake()->uuid(), 'subject_id' => $id, 'context' => []]);
}

test('the inbox filters by recipient and workspace and opens precise task and digest links', function () {
    $user = $this->member;
    $team = $this->workspace;
    $task = FarmTask::factory()->create(['team_id' => $team->id, 'assigned_to_id' => $user->id]);
    $notice = inboxNotice($team, $user, 'task.assigned', $task->id);
    $digest = inboxNotice($team, $user, 'operations.digest', $team->id);
    $this->assertSame('Farm task reminder', NotificationAccess::title('task.reminder'));
    $private = inboxNotice($team, User::factory()->create(), 'operations.digest', $team->id);
    $other = Team::factory()->create();
    $other->members()->attach($user, ['role' => TeamRole::Owner->value]);
    $otherNotice = inboxNotice($other, $user, 'operations.digest', $other->id);
    $user->switchTeam($other);

    $this->getJson(route('notifications.count', $team))->assertExactJson(['unreadCount' => 2]);
    expect($user->fresh()->current_team_id)->toBe($other->id);
    $this->get(route('notifications.index', $team))->assertInertia(fn (Assert $page) => $page->component('notifications/Index')->has('notifications.data', 2));
    $this->get(route('notifications.open', [$team, $private->id]))->assertNotFound();
    $this->post(route('notifications.read', [$team, $otherNotice->id]))->assertNotFound();
    $this->post(route('notifications.read', [$team, $notice->id]))->assertRedirect(route('farm-tasks.index', ['current_team' => $team, 'task' => $task->id]));
    expect($notice->refresh()->read_at)->not->toBeNull();
    $this->get(route('notifications.index', ['current_team' => $team, 'filter' => 'unread']))->assertInertia(fn (Assert $page) => $page->has('notifications.data', 1)->where('notifications.data.0.id', $digest->id));
    $this->get(route('notifications.open', [$team, $digest->id]))->assertRedirect(route('dashboard', $team));
    expect($digest->refresh()->read_at)->toBeNull();
    $this->post(route('notifications.read-all', $team))->assertRedirect();
    expect($digest->refresh()->read_at)->not->toBeNull()->and($otherNotice->refresh()->read_at)->toBeNull();
});

test('request notifications focus the correct role-specific record and lose access with the agreement', function () {
    $team = $this->workspace;
    $investor = User::factory()->create();
    $team->members()->attach($investor, ['role' => TeamRole::Investor->value]);
    $agreement = InvestorAgreement::factory()->create(['team_id' => $team->id, 'investor_id' => $investor->id]);
    $request = ApprovalRequest::factory()->create(['team_id' => $team->id, 'investor_agreement_id' => $agreement->id, 'requested_by_id' => $this->member->id]);
    $decision = inboxNotice($team, $this->member, 'approval.approved', $request->id);
    $this->get(route('notifications.open', [$team, $decision->id]))->assertRedirect(route('investors.approvals.index', ['current_team' => $team, 'request' => $request->id]));
    $reply = inboxNotice($team, $investor, 'approval.replied', $request->id);
    $this->actingAs($investor)->get(route('notifications.open', [$team, $reply->id]))
        ->assertRedirect(route('investor-portal.index', ['current_team' => $team, 'agreement' => $agreement->id, 'request' => $request->id]));
    $agreement->update(['investor_id' => User::factory()->create()->id]);
    $this->getJson(route('notifications.count', $team))->assertExactJson(['unreadCount' => 0]);
    $this->get(route('notifications.open', [$team, $reply->id]))->assertNotFound();
    config(['notifications.frozen_team_id' => (string) $team->id]);
    expect(NotificationAccess::allows($team, $this->member, 'approval.approved', $request->id))->toBeFalse();
});

test('email preferences and encrypted push registration belong to one account and device', function () {
    $user = $this->member->refresh();
    config(['notifications.vapid.public_key' => 'public', 'notifications.vapid.private_key' => 'private']);
    $this->get(route('settings.notifications.edit'))->assertInertia(fn (Assert $page) => $page->component('settings/Notifications')
        ->where('financeEmailEnabled', true)->where('operationsEmailEnabled', true)->where('deviceSubscribed', false));
    $this->patch(route('settings.notifications.update'), ['finance_email_enabled' => false, 'operations_email_enabled' => true])->assertRedirect();
    expect($user->fresh()->finance_email_enabled)->toBeFalse();
    $keys = ['auth' => str_repeat('A', 22), 'p256dh' => 'B'.str_repeat('A', 86)];
    $data = ['endpoint' => 'https://fcm.googleapis.com/fcm/send/example', 'keys' => $keys];
    $post = route('settings.notifications.subscribe');
    $this->postJson($post, [...$data, 'endpoint' => 'http://localhost/private'])->assertJsonValidationErrors('endpoint');
    $this->postJson($post, [...$data, 'endpoint' => 'https://example.org/private'])->assertJsonValidationErrors('endpoint');
    $this->postJson($post, $data)->assertNoContent();
    $device = PushSubscription::firstOrFail();
    expect($device->getRawOriginal('endpoint'))->not->toBe($data['endpoint']);
    $cookie = NotificationSettingsController::DeviceCookie;
    $this->withCookie($cookie, (string) $device->id)->get(route('settings.notifications.edit'))->assertInertia(fn (Assert $page) => $page->where('deviceSubscribed', true)
        ->where('deviceEndpointHash', hash('sha256', $data['endpoint'])));
    $this->actingAs(User::factory()->create())->get(route('settings.notifications.edit'))->assertInertia(fn (Assert $page) => $page->where('deviceEndpointHash', null));
    $this->postJson($post, $data)->assertConflict();
    $this->actingAs($user)->withCredentials()->postJson($post, [...$data, 'endpoint' => $data['endpoint'].'-renewed'])->assertNoContent();
    expect(PushSubscription::count())->toBe(1)->and(PushSubscription::find($device->id))->toBeNull();
    $renewed = PushSubscription::firstOrFail();
    $this->withCookie($cookie, (string) $renewed->id)->deleteJson(route('settings.notifications.unsubscribe'))->assertNoContent();
    expect(PushSubscription::count())->toBe(0);
    $this->postJson($post, $data)->assertNoContent();
    $this->withCookie($cookie, (string) PushSubscription::firstOrFail()->id)->post(route('logout'))->assertRedirect();
    expect(PushSubscription::count())->toBe(0);
});

test('finance inbox entries identify which request changed and what needs attention', function () {
    $team = $this->workspace;
    $user = $this->member;
    $agreement = InvestorAgreement::factory()->create(['team_id' => $team->id, 'investor_id' => $user->id]);
    $request = ApprovalRequest::factory()->create(['team_id' => $team->id, 'investor_agreement_id' => $agreement->id]);
    $titles = [
        'approval.created' => 'New request ready for review',
        'approval.updated' => 'Request details updated',
        'approval.replied' => 'Clarification reply received',
        'approval.clarification' => 'Clarification requested',
        'approval.approved' => 'Your request was approved',
        'approval.rejected' => 'Your request was rejected',
    ];
    foreach ($titles as $kind => $title) {
        inboxNotice($team, $user, $kind, $request->id);
    }
    $this->get(route('notifications.index', $team))->assertInertia(fn (Assert $page) => $page
        ->where('notifications.data', fn ($rows) => $rows->pluck('title')->all() === array_map(
            fn ($title) => $title.' (#'.$request->id.')', array_reverse(array_values($titles)),
        )));
});

test('notification center supports recent feed, category filters, toggle-read, archive, and snooze with undo toasts', function () {
    $this->freezeTime();
    $team = $this->workspace;
    $user = $this->member;
    $user->forceFill(['notification_timezone' => 'Africa/Lagos'])->save();

    $agreement = InvestorAgreement::factory()->create(['team_id' => $team->id, 'investor_id' => $user->id]);
    $approval = ApprovalRequest::factory()->create([
        'team_id' => $team->id,
        'investor_agreement_id' => $agreement->id,
        'requested_amount_minor' => 250000,
        'currency' => 'NGN',
        'status' => ApprovalRequestStatus::Pending,
    ]);
    $task = FarmTask::factory()->create([
        'team_id' => $team->id,
        'assigned_to_id' => $user->id,
        'title' => 'Check water lines',
        'status' => FarmTaskStatus::Planned,
    ]);

    $financeNotice = inboxNotice($team, $user, 'approval.created', $approval->id);
    $taskNotice = inboxNotice($team, $user, 'task.assigned', $task->id);
    $digestNotice = WorkspaceNotification::create([
        'team_id' => $team->id,
        'user_id' => $user->id,
        'kind' => 'operations.digest',
        'event_key' => 'digest:2026-12-04',
        'subject_id' => $team->id,
        'context' => ['date' => '2026-12-04'],
    ]);

    $this->getJson(route('notifications.recent', $team))
        ->assertOk()
        ->assertHeader('Cache-Control', 'no-store, private')
        ->assertJsonPath('unreadCount', 3)
        ->assertJsonCount(3, 'notifications')
        ->assertJsonPath('notifications.0.summary', 'Summary for 2026-12-04');

    $this->getJson(route('notifications.recent', ['current_team' => $team, 'category' => 'finance']))
        ->assertOk()
        ->assertJsonCount(1, 'notifications')
        ->assertJsonPath('notifications.0.id', $financeNotice->id)
        ->assertJsonPath('notifications.0.category', 'finance');

    $this->postJson(route('notifications.toggle-read', [$team, $taskNotice->id]))
        ->assertOk()
        ->assertJsonPath('unreadCount', 2);
    expect($taskNotice->fresh()->read_at)->not->toBeNull();

    $this->getJson(route('notifications.recent', ['current_team' => $team, 'filter' => 'unread', 'category' => 'operations']))
        ->assertOk()
        ->assertJsonCount(1, 'notifications')
        ->assertJsonPath('notifications.0.id', $digestNotice->id);

    $this->post(route('notifications.toggle-read', [$team, $taskNotice->id]))->assertRedirect();
    expect($taskNotice->fresh()->read_at)->toBeNull();

    $this->postJson(route('notifications.archive', [$team, $digestNotice->id]))
        ->assertOk()
        ->assertJsonPath('unreadCount', 2)
        ->assertJsonPath('toast.action.label', 'Undo')
        ->assertJsonPath('toast.action.url', route('notifications.unarchive', [$team, $digestNotice]));

    $this->getJson(route('notifications.count', $team))->assertExactJson(['unreadCount' => 2]);

    $this->get(route('notifications.index', ['current_team' => $team, 'filter' => 'archived']))
        ->assertInertia(fn (Assert $page) => $page
            ->where('filter', 'archived')
            ->where('counts.archived', 1)
            ->has('notifications.data', 1)
            ->where('notifications.data.0.id', $digestNotice->id));

    $this->post(route('notifications.unarchive', [$team, $digestNotice->id]))->assertRedirect();
    expect($digestNotice->fresh()->archived_at)->toBeNull();

    foreach (['1h', '3h', 'tomorrow', 'next_week'] as $preset) {
        $this->postJson(route('notifications.snooze', [$team, $taskNotice->id]), ['preset' => $preset])
            ->assertOk()
            ->assertJsonPath('toast.action.url', route('notifications.unsnooze', [$team, $taskNotice]));
        expect($taskNotice->fresh()->isSnoozed())->toBeTrue();
    }

    $this->get(route('notifications.index', ['current_team' => $team, 'filter' => 'snoozed']))
        ->assertInertia(fn (Assert $page) => $page
            ->where('filter', 'snoozed')
            ->where('counts.snoozed', 1)
            ->has('notifications.data', 1)
            ->where('notifications.data.0.isSnoozed', true));

    $this->get(route('notifications.index', ['current_team' => $team, 'category' => 'finance']))
        ->assertInertia(fn (Assert $page) => $page
            ->where('category', 'finance')
            ->has('notifications.data', 1)
            ->where('notifications.data.0.id', $financeNotice->id));

    // Clicking read clears snooze too
    $this->post(route('notifications.read', [$team, $taskNotice->id]))->assertRedirect();
    expect($taskNotice->fresh()->snoozed_until)->toBeNull()
        ->and($taskNotice->fresh()->read_at)->not->toBeNull();

    // Re-snooze and unsnooze manually via Inertia + travel past snooze deadline
    $this->post(route('notifications.snooze', [$team, $taskNotice->id]), ['preset' => '1h'])->assertRedirect();
    $this->post(route('notifications.unsnooze', [$team, $taskNotice->id]))->assertRedirect();
    expect($taskNotice->fresh()->snoozed_until)->toBeNull();

    $this->postJson(route('notifications.snooze', [$team, $digestNotice->id]), ['preset' => '1h'])->assertOk();
    $this->travel(61)->minutes();
    $this->getJson(route('notifications.count', $team))->assertExactJson(['unreadCount' => 2]);

    $this->postJson(route('notifications.read-all', $team))
        ->assertOk()
        ->assertJsonPath('unreadCount', 0);

    $this->getJson(route('notifications.recent', ['current_team' => $team, 'filter' => 'unread']))
        ->assertOk()
        ->assertJsonCount(0, 'notifications');
});

test('notification presenter maps live subject statuses and ignores missing subjects cleanly', function () {
    $team = $this->workspace;
    $user = $this->member;
    $agreement = InvestorAgreement::factory()->create(['team_id' => $team->id, 'investor_id' => $user->id]);

    $approved = ApprovalRequest::factory()->create(['team_id' => $team->id, 'investor_agreement_id' => $agreement->id, 'status' => ApprovalRequestStatus::Approved]);
    $rejected = ApprovalRequest::factory()->create(['team_id' => $team->id, 'investor_agreement_id' => $agreement->id, 'status' => ApprovalRequestStatus::Rejected]);
    $clarification = ApprovalRequest::factory()->create(['team_id' => $team->id, 'investor_agreement_id' => $agreement->id, 'status' => ApprovalRequestStatus::ClarificationRequested]);
    $cancelled = ApprovalRequest::factory()->create(['team_id' => $team->id, 'investor_agreement_id' => $agreement->id, 'status' => ApprovalRequestStatus::Cancelled]);

    $completedTask = FarmTask::factory()->create(['team_id' => $team->id, 'status' => FarmTaskStatus::Completed]);
    $cancelledTask = FarmTask::factory()->create(['team_id' => $team->id, 'status' => FarmTaskStatus::Cancelled]);
    $skippedTask = FarmTask::factory()->create(['team_id' => $team->id, 'status' => FarmTaskStatus::Skipped]);

    inboxNotice($team, $user, 'approval.approved', $approved->id);
    inboxNotice($team, $user, 'approval.rejected', $rejected->id);
    inboxNotice($team, $user, 'approval.clarification', $clarification->id);
    inboxNotice($team, $user, 'approval.updated', $cancelled->id);
    inboxNotice($team, $user, 'task.assigned', $completedTask->id);
    inboxNotice($team, $user, 'task.assigned', $cancelledTask->id);
    inboxNotice($team, $user, 'task.reminder', $skippedTask->id);
    inboxNotice($team, $user, 'operations.digest', $team->id);

    $this->get(route('notifications.index', $team))->assertInertia(function (Assert $page): void {
        $rows = collect($page->toArray()['props']['notifications']['data'])->keyBy('id');
        expect($rows->pluck('statusLabel')->filter()->values()->all())->toBe([
            'Skipped',
            'Cancelled',
            'Completed',
            'Cancelled',
            'Clarification',
            'Rejected',
            'Approved',
        ]);
    });
});

test('notification settings update push channels, quiet hours, timezone, pause presets, and resume queued alerts', function () {
    $this->freezeTime();
    $user = $this->member->refresh();
    $team = $this->workspace;

    config(['services.whatsapp_cloud.enabled' => true, 'services.whatsapp_cloud.notification_template' => 'farmwell_alert']);
    $user->forceFill(['phone' => '+2348052774408', 'phone_verified_at' => now()])->save();

    $this->patch(route('settings.notifications.update'), [
        'finance_email_enabled' => true,
        'operations_email_enabled' => false,
        'finance_push_enabled' => false,
        'operations_push_enabled' => true,
        'finance_whatsapp_enabled' => true,
        'operations_whatsapp_enabled' => true,
        'quiet_hours_enabled' => true,
        'quiet_hours_start' => '21:30',
        'quiet_hours_end' => '06:30',
        'notification_timezone' => 'Africa/Lagos',
    ])->assertRedirect();

    $prefs = $user->fresh()->notificationPreferences();
    expect($prefs->emailEnabled('operations'))->toBeFalse()
        ->and($prefs->pushEnabled('finance'))->toBeFalse()
        ->and($prefs->pushEnabled('operations'))->toBeTrue()
        ->and($prefs->whatsappEnabled('finance'))->toBeTrue()
        ->and($prefs->whatsappEnabled('operations'))->toBeTrue()
        ->and($prefs->quietHoursEnabled())->toBeTrue()
        ->and($prefs->quietHoursStart())->toBe('21:30')
        ->and($prefs->quietHoursEnd())->toBe('06:30')
        ->and($prefs->timezone())->toBe('Africa/Lagos');

    $this->get(route('settings.notifications.edit'))->assertInertia(fn (Assert $page) => $page
        ->where('preferences.timezone', 'Africa/Lagos')
        ->where('preferences.quietHours.enabled', true)
        ->where('preferences.channels.finance.push', false)
        ->where('preferences.channels.finance.whatsapp', true)
        ->where('whatsapp.enabled', true)
        ->where('whatsapp.linked', true)
        ->where('whatsapp.maskedPhone', '+••• ••• 4408')
        ->where('whatsapp.templateConfigured', true)
        ->has('timezones'));

    foreach (['30m', '1h', '2h', 'tomorrow'] as $preset) {
        $this->postJson(route('settings.notifications.pause'), ['preset' => $preset])
            ->assertOk()
            ->assertJsonStructure(['pausedUntil', 'toast']);
        expect($user->fresh()->notificationPreferences()->isPaused())->toBeTrue();
    }

    $task = FarmTask::factory()->create(['team_id' => $team->id]);
    $notice = inboxNotice($team, $user, 'task.assigned', $task->id);
    NotificationDelivery::create([
        'workspace_notification_id' => $notice->id,
        'channel' => 'email',
        'target_id' => 0,
        'available_at' => now()->addHours(12),
    ]);

    $this->deleteJson(route('settings.notifications.resume'))
        ->assertOk()
        ->assertHeader(SignalQueuedWork::Header)
        ->assertJsonPath('pausedUntil', null);
    expect($user->fresh()->notifications_paused_until)->toBeNull();

    // Non-JSON pause and resume without pending future deliveries
    $this->post(route('settings.notifications.pause'), ['preset' => '1h'])->assertRedirect();
    $this->delete(route('settings.notifications.resume'))->assertRedirect();

    // Platform impersonation cannot mutate pause state
    $admin = User::factory()->create(['platform_role' => PlatformRole::SuperAdmin]);
    $impersonation = [
        PlatformImpersonation::SessionKey => [
            'id' => 'imp-test',
            'impersonator_id' => $admin->id,
            'impersonator_name' => $admin->name,
            'target_user_id' => $user->id,
            'target_user_name' => $user->name,
            'target_user_email' => $user->email,
            'reason' => 'Support check',
            'started_at' => now()->timestamp,
            'expires_at' => now()->addMinutes(30)->timestamp,
        ],
    ];

    $this->withSession($impersonation)->post(route('settings.notifications.pause'), ['preset' => '1h'])->assertForbidden();
    $this->withSession($impersonation)->delete(route('settings.notifications.resume'))->assertForbidden();
});

test('super admin impersonating a verified user can enable WhatsApp notifications with audit trail while device push and pause stay blocked', function () {
    config([
        'services.whatsapp_cloud.enabled' => true,
        'notifications.vapid.public_key' => 'public',
        'notifications.vapid.private_key' => 'private',
    ]);

    $admin = User::factory()->create(['platform_role' => PlatformRole::SuperAdmin]);
    $farmer = User::factory()->create([
        'name' => 'Muhammad Ibrahim Sani',
        'email' => null,
        'email_verified_at' => null,
        'phone' => '+2348052774408',
        'phone_verified_at' => now(),
    ]);
    $team = Team::factory()->create(['name' => 'Sani Fish Farm']);
    $team->members()->attach($farmer, ['role' => TeamRole::Owner->value]);
    $farmer->switchTeam($team);

    $this->actingAs($admin)
        ->post(route('platform.impersonate.store'), [
            'user_id' => $farmer->id,
            'reason' => 'Help farmer enable WhatsApp notifications',
        ])
        ->assertRedirect(route('dashboard', $team));

    $this->get(route('settings.notifications.edit'))
        ->assertOk()
        ->assertInertia(fn (Assert $page) => $page
            ->component('settings/Notifications')
            ->where('whatsapp.enabled', true)
            ->where('whatsapp.linked', true)
            ->where('preferences.channels.operations.whatsapp', false));

    $this->patch(route('settings.notifications.update'), [
        'finance_email_enabled' => true,
        'operations_email_enabled' => true,
        'finance_push_enabled' => true,
        'operations_push_enabled' => true,
        'finance_whatsapp_enabled' => true,
        'operations_whatsapp_enabled' => true,
        'quiet_hours_enabled' => false,
        'quiet_hours_start' => '22:00',
        'quiet_hours_end' => '07:00',
        'notification_timezone' => 'Africa/Lagos',
    ])->assertRedirect();

    $farmerPrefs = $farmer->fresh()->notificationPreferences();
    expect($farmerPrefs->whatsappEnabled('finance'))->toBeTrue()
        ->and($farmerPrefs->whatsappEnabled('operations'))->toBeTrue()
        ->and($farmerPrefs->timezone())->toBe('Africa/Lagos')
        ->and($admin->fresh()->notificationPreferences()->whatsappEnabled('operations'))->toBeFalse();

    $audit = AuditEvent::query()->where('action', 'platform.notification_preferences_updated')->sole();
    expect($audit->actor_id)->toBe($admin->id)
        ->and($audit->subject_id)->toBe($farmer->id)
        ->and($audit->team_id)->toBe($team->id)
        ->and($audit->reason)->toBe('Help farmer enable WhatsApp notifications')
        ->and($audit->old_values['notification_preferences']['channels']['operations']['whatsapp'])->toBeFalse()
        ->and($audit->new_values['notification_preferences']['channels']['operations']['whatsapp'])->toBeTrue()
        ->and($audit->metadata['impersonator_id'])->toBe($admin->id)
        ->and($audit->metadata['target_user_id'])->toBe($farmer->id);

    // Device-bound push actions and pause/resume controls must remain forbidden during impersonation
    $pushData = [
        'endpoint' => 'https://fcm.googleapis.com/fcm/send/impersonation-blocked',
        'keys' => ['auth' => str_repeat('A', 22), 'p256dh' => 'B'.str_repeat('A', 86)],
    ];
    $this->postJson(route('settings.notifications.subscribe'), $pushData)->assertForbidden();
    $this->deleteJson(route('settings.notifications.unsubscribe'))->assertForbidden();
    $this->post(route('settings.notifications.pause'), ['preset' => '1h'])->assertForbidden();
    $this->delete(route('settings.notifications.resume'))->assertForbidden();
    expect(PushSubscription::count())->toBe(0);
});

test('notification preference updates reject forged, non-super-admin, or expired impersonation contexts', function () {
    $nonAdmin = User::factory()->create(['platform_role' => null]);
    $admin = User::factory()->create(['platform_role' => PlatformRole::SuperAdmin]);
    $farmer = $this->member->refresh();

    $payload = [
        'finance_email_enabled' => true,
        'operations_email_enabled' => true,
        'operations_whatsapp_enabled' => true,
    ];

    $nonAdminSession = [
        PlatformImpersonation::SessionKey => [
            'id' => 'imp-non-admin',
            'impersonator_id' => $nonAdmin->id,
            'impersonator_name' => $nonAdmin->name,
            'target_user_id' => $farmer->id,
            'target_user_name' => $farmer->name,
            'target_user_email' => $farmer->email,
            'reason' => 'Forged session',
            'started_at' => now()->timestamp,
            'expires_at' => now()->addMinutes(30)->timestamp,
        ],
    ];

    $this->withoutMiddleware(EnsurePlatformImpersonationValid::class)
        ->actingAs($farmer)
        ->withSession($nonAdminSession)
        ->patch(route('settings.notifications.update'), $payload)
        ->assertForbidden();

    $expiredSession = [
        PlatformImpersonation::SessionKey => [
            'id' => 'imp-expired',
            'impersonator_id' => $admin->id,
            'impersonator_name' => $admin->name,
            'target_user_id' => $farmer->id,
            'target_user_name' => $farmer->name,
            'target_user_email' => $farmer->email,
            'reason' => 'Expired session',
            'started_at' => now()->subHours(2)->timestamp,
            'expires_at' => now()->subMinute()->timestamp,
        ],
    ];

    $this->withoutMiddleware(EnsurePlatformImpersonationValid::class)
        ->actingAs($farmer)
        ->withSession($expiredSession)
        ->patch(route('settings.notifications.update'), $payload)
        ->assertForbidden();

    expect($farmer->fresh()->notificationPreferences()->whatsappEnabled('operations'))->toBeFalse()
        ->and(AuditEvent::query()->where('action', 'platform.notification_preferences_updated')->count())->toBe(0);
});
