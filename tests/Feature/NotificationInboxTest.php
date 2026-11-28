<?php

use App\Actions\Notifications\NotificationAccess;
use App\Enums\TeamRole;
use App\Http\Controllers\Settings\NotificationSettingsController;
use App\Models\ApprovalRequest;
use App\Models\FarmTask;
use App\Models\InvestorAgreement;
use App\Models\PushSubscription;
use App\Models\Team;
use App\Models\User;
use App\Models\WorkspaceNotification;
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
