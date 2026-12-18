<?php

namespace App\Http\Controllers\Settings;

use App\Actions\Audit\RecordAuditEvent;
use App\Actions\Notifications\SendWorkspaceWhatsapp;
use App\Http\Controllers\Controller;
use App\Http\Middleware\SignalQueuedWork;
use App\Http\Requests\Settings\StorePushSubscriptionRequest;
use App\Models\NotificationDelivery;
use App\Models\PushSubscription;
use App\Models\User;
use App\Models\WorkspaceNotification;
use App\Support\NotificationPreferences;
use App\Support\PlatformImpersonation;
use App\Support\Toast;
use Illuminate\Http\JsonResponse;
use Illuminate\Http\RedirectResponse;
use Illuminate\Http\Request;
use Illuminate\Http\Response;
use Illuminate\Support\Facades\Cookie;
use Illuminate\Support\Facades\DB;
use Inertia\Inertia;
use Inertia\Response as InertiaResponse;

class NotificationSettingsController extends Controller
{
    public const DeviceCookie = 'farmwell_push_device';

    public function edit(Request $request): InertiaResponse
    {
        $user = $request->user();
        assert($user instanceof User);

        $deviceHash = PushSubscription::where('user_id', $user->id)->whereKey((int) $request->cookie(self::DeviceCookie))->value('endpoint_hash');
        $whatsappRecipient = SendWorkspaceWhatsapp::resolveRecipient($user);

        return Inertia::render('settings/Notifications', [
            'financeEmailEnabled' => (bool) $user->finance_email_enabled,
            'operationsEmailEnabled' => (bool) $user->operations_email_enabled,
            'hasVerifiedEmail' => $user->email !== null && $user->hasVerifiedEmail(),
            'vapidPublicKey' => config('notifications.vapid.private_key') ? config('notifications.vapid.public_key') : null,
            'deviceSubscribed' => $deviceHash !== null,
            'deviceEndpointHash' => $deviceHash,
            'preferences' => $user->notificationPreferences()->toFrontendArray(),
            'timezones' => timezone_identifiers_list(),
            'whatsapp' => [
                'enabled' => (bool) config('services.whatsapp_cloud.enabled'),
                'linked' => $whatsappRecipient !== null,
                'maskedPhone' => $whatsappRecipient !== null && strlen($whatsappRecipient['wa_id']) >= 4
                    ? '+••• ••• '.substr($whatsappRecipient['wa_id'], -4)
                    : null,
                'templateConfigured' => trim((string) config('services.whatsapp_cloud.notification_template', '')) !== '',
            ],
        ]);
    }

    public function update(Request $request, RecordAuditEvent $audit, PlatformImpersonation $platformImpersonation): RedirectResponse
    {
        $impersonation = PlatformImpersonation::context($request);
        $impersonator = $impersonation !== null ? PlatformImpersonation::resolveImpersonator($impersonation) : null;
        abort_if($impersonation !== null && ! $impersonator instanceof User, 403);

        $validated = $request->validate([
            'finance_email_enabled' => ['required', 'boolean'],
            'operations_email_enabled' => ['required', 'boolean'],
            'finance_push_enabled' => ['sometimes', 'boolean'],
            'operations_push_enabled' => ['sometimes', 'boolean'],
            'finance_whatsapp_enabled' => ['sometimes', 'boolean'],
            'operations_whatsapp_enabled' => ['sometimes', 'boolean'],
            'quiet_hours_enabled' => ['sometimes', 'boolean'],
            'quiet_hours_start' => ['sometimes', 'date_format:H:i'],
            'quiet_hours_end' => ['sometimes', 'date_format:H:i'],
            'notification_timezone' => ['sometimes', 'string', 'timezone:all'],
        ]);

        $user = $request->user();
        assert($user instanceof User);
        $current = $user->notificationPreferences();

        $before = [
            'finance_email_enabled' => (bool) $user->finance_email_enabled,
            'operations_email_enabled' => (bool) $user->operations_email_enabled,
            'notification_timezone' => $current->timezone(),
            'notification_preferences' => $current->toFrontendArray(),
        ];

        $attributes = [
            'finance_email_enabled' => (bool) $validated['finance_email_enabled'],
            'operations_email_enabled' => (bool) $validated['operations_email_enabled'],
            'notification_timezone' => $validated['notification_timezone'] ?? $current->timezone(),
            'notification_preferences' => [
                'channels' => [
                    NotificationPreferences::CategoryFinance => [
                        'push' => (bool) ($validated['finance_push_enabled'] ?? $current->pushEnabled(NotificationPreferences::CategoryFinance)),
                        'whatsapp' => (bool) ($validated['finance_whatsapp_enabled'] ?? $current->whatsappEnabled(NotificationPreferences::CategoryFinance)),
                    ],
                    NotificationPreferences::CategoryOperations => [
                        'push' => (bool) ($validated['operations_push_enabled'] ?? $current->pushEnabled(NotificationPreferences::CategoryOperations)),
                        'whatsapp' => (bool) ($validated['operations_whatsapp_enabled'] ?? $current->whatsappEnabled(NotificationPreferences::CategoryOperations)),
                    ],
                ],
                'quiet_hours' => [
                    'enabled' => (bool) ($validated['quiet_hours_enabled'] ?? $current->quietHoursEnabled()),
                    'start' => $validated['quiet_hours_start'] ?? $current->quietHoursStart(),
                    'end' => $validated['quiet_hours_end'] ?? $current->quietHoursEnd(),
                ],
            ],
        ];

        DB::transaction(function () use ($user, $attributes, $before, $impersonation, $impersonator, $audit, $platformImpersonation): void {
            $user->forceFill($attributes)->save();

            if ($impersonation !== null && $impersonator instanceof User) {
                $after = $user->notificationPreferences();

                $audit->handle(
                    $platformImpersonation->resolveTeam($user),
                    $impersonator,
                    'platform.notification_preferences_updated',
                    $user,
                    oldValues: $before,
                    newValues: [
                        'finance_email_enabled' => (bool) $user->finance_email_enabled,
                        'operations_email_enabled' => (bool) $user->operations_email_enabled,
                        'notification_timezone' => $after->timezone(),
                        'notification_preferences' => $after->toFrontendArray(),
                    ],
                    reason: $impersonation['reason'],
                    metadata: [
                        'impersonation_id' => $impersonation['id'],
                        'impersonator_id' => $impersonator->id,
                        'target_user_id' => $user->id,
                    ],
                );
            }
        });

        Toast::success(__('Notification preferences saved.'))->flash();

        return back();
    }

    public function pause(Request $request): JsonResponse|RedirectResponse
    {
        abort_if(PlatformImpersonation::context($request) !== null, 403);
        $validated = $request->validate([
            'preset' => ['required', 'string', 'in:30m,1h,2h,tomorrow'],
        ]);

        $user = $request->user();
        assert($user instanceof User);
        $timezone = $user->notificationPreferences()->timezone();
        $pausedUntil = NotificationPreferences::resolvePausePreset($validated['preset'], $timezone);
        $user->forceFill(['notifications_paused_until' => $pausedUntil])->save();

        $toast = Toast::info(__('Notifications paused.'))
            ->description(__('Email and push alerts are muted until :time.', [
                'time' => $pausedUntil->copy()->setTimezone($timezone)->format('M j, H:i'),
            ]))
            ->action(__('Resume'), route('settings.notifications.resume'), 'delete');

        if ($request->wantsJson()) {
            return response()->json([
                'pausedUntil' => $pausedUntil->toISOString(),
                'toast' => $toast->toArray(),
            ]);
        }

        $toast->flash();

        return back();
    }

    public function resume(Request $request): JsonResponse|RedirectResponse
    {
        abort_if(PlatformImpersonation::context($request) !== null, 403);
        $user = $request->user();
        assert($user instanceof User);
        $user->forceFill(['notifications_paused_until' => null])->save();

        $deliverAt = $user->notificationPreferences()->nextDeliveryAt(now());
        $updated = NotificationDelivery::query()
            ->where('status', 'pending')
            ->where('available_at', '>', now())
            ->whereIn('workspace_notification_id', WorkspaceNotification::query()->where('user_id', $user->id)->select('id'))
            ->update(['available_at' => $deliverAt]);

        if ($updated > 0) {
            SignalQueuedWork::notifyAt($deliverAt);
        }

        $toast = Toast::success(__('Notifications resumed.'));

        if ($request->wantsJson()) {
            return response()->json([
                'pausedUntil' => null,
                'toast' => $toast->toArray(),
            ]);
        }

        $toast->flash();

        return back();
    }

    public function subscribe(StorePushSubscriptionRequest $request): Response
    {
        abort_unless(config('notifications.vapid.public_key') && config('notifications.vapid.private_key'), 503);
        $attributes = $request->validated();
        $userId = $request->user()->id;
        $device = DB::transaction(function () use ($attributes, $userId, $request): PushSubscription {
            $device = PushSubscription::query()->firstOrCreate(
                ['endpoint_hash' => hash('sha256', $attributes['endpoint'])],
                ['user_id' => $userId, 'endpoint' => $attributes['endpoint'], 'public_key' => $attributes['keys']['p256dh'], 'auth_token' => $attributes['keys']['auth']],
            );
            abort_unless($device->user_id === $userId && hash_equals($device->public_key, $attributes['keys']['p256dh'])
                && hash_equals($device->auth_token, $attributes['keys']['auth']), 409, 'Renew this device subscription.');

            $previous = (int) $request->cookie(self::DeviceCookie);
            if ($previous && $previous !== $device->id) {
                PushSubscription::where('user_id', $userId)->whereKey($previous)->delete();
            }

            return $device;
        });

        return response()->noContent()->withCookie(Cookie::forever(self::DeviceCookie, (string) $device->id));
    }

    public function unsubscribe(Request $request): Response
    {
        abort_if(PlatformImpersonation::context($request) !== null, 403);
        PushSubscription::where('user_id', $request->user()->id)->whereKey((int) $request->cookie(self::DeviceCookie))->delete();

        return response()->noContent()->withCookie(Cookie::forget(self::DeviceCookie));
    }
}
