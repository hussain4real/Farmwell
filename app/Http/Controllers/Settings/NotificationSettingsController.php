<?php

namespace App\Http\Controllers\Settings;

use App\Http\Controllers\Controller;
use App\Http\Requests\Settings\StorePushSubscriptionRequest;
use App\Models\PushSubscription;
use App\Support\PlatformImpersonation;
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
        $deviceHash = PushSubscription::where('user_id', $user->id)->whereKey((int) $request->cookie(self::DeviceCookie))->value('endpoint_hash');

        return Inertia::render('settings/Notifications', [
            'financeEmailEnabled' => (bool) $user->finance_email_enabled,
            'operationsEmailEnabled' => (bool) $user->operations_email_enabled,
            'hasVerifiedEmail' => $user->email !== null && $user->hasVerifiedEmail(),
            'vapidPublicKey' => config('notifications.vapid.private_key') ? config('notifications.vapid.public_key') : null,
            'deviceSubscribed' => $deviceHash !== null,
            'deviceEndpointHash' => $deviceHash,
        ]);
    }

    public function update(Request $request): RedirectResponse
    {
        abort_if(PlatformImpersonation::context($request) !== null, 403);
        $preferences = $request->validate([
            'finance_email_enabled' => ['required', 'boolean'],
            'operations_email_enabled' => ['required', 'boolean'],
        ]);
        $request->user()->forceFill($preferences)->save();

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
