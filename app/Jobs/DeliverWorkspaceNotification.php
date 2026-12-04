<?php

namespace App\Jobs;

use App\Actions\Notifications\NotificationAccess;
use App\Actions\Notifications\SendWorkspacePush;
use App\Actions\Notifications\SendWorkspaceWhatsapp;
use App\Enums\FarmTaskStatus;
use App\Models\NotificationDelivery;
use App\Models\PushSubscription;
use App\Models\Team;
use App\Models\User;
use App\Models\WorkspaceNotification;
use App\Notifications\FarmOperations\DailyFarmRemindersNotification;
use App\Notifications\WorkspaceAlert;
use Carbon\CarbonInterface;
use Illuminate\Contracts\Queue\ShouldBeUnique;
use Illuminate\Contracts\Queue\ShouldQueue;
use Illuminate\Foundation\Queue\Queueable;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Log;
use Throwable;

class DeliverWorkspaceNotification implements ShouldBeUnique, ShouldQueue
{
    use Queueable;

    private const MaxAttempts = 5;

    public int $tries = 1;

    public int $timeout = 60;

    public int $uniqueFor = 180;

    public function __construct(public readonly int $deliveryId) {}

    public function uniqueId(): string
    {
        return (string) $this->deliveryId;
    }

    public function handle(SendWorkspacePush $push, ?SendWorkspaceWhatsapp $whatsapp = null): void
    {
        $whatsapp ??= app(SendWorkspaceWhatsapp::class);
        $delivery = DB::transaction(function (): ?NotificationDelivery {
            $delivery = NotificationDelivery::whereKey($this->deliveryId)->where('status', 'pending')
                ->where('available_at', '<=', now())->lockForUpdate()->first();

            if ($delivery !== null) {
                $delivery->update(['attempts' => $delivery->attempts + 1, 'available_at' => now()->addMinutes(3)]);
            }

            return $delivery;
        });

        if ($delivery === null) {
            return;
        }

        $deferUntil = null;

        try {
            [$status, $deferUntil] = $delivery->attempts > self::MaxAttempts
                ? ['failed', null]
                : $this->deliver($delivery, $push, $whatsapp);
        } catch (Throwable $exception) {
            $status = $delivery->attempts < self::MaxAttempts ? 'pending' : 'failed';
        }

        $attributes = [
            'status' => $status,
            'available_at' => $deferUntil ?? now()->addMinutes(2 ** ($delivery->attempts - 1)),
        ];

        if ($deferUntil !== null) {
            $attributes['attempts'] = max(0, $delivery->attempts - 1);
        }

        $updated = NotificationDelivery::whereKey($delivery->id)->where('attempts', $delivery->attempts)->update($attributes);

        if ($updated && $status === 'failed') {
            Log::error('Workspace notification delivery failed', [
                'delivery_id' => $delivery->id, 'channel' => $delivery->channel,
                'cause' => isset($exception) ? $exception::class : 'Delivery rejected or retry budget exhausted',
            ]);
            $this->fail("Workspace notification {$delivery->channel} delivery {$delivery->id} failed.");
        }
    }

    /**
     * @return array{0: string, 1: CarbonInterface|null}
     */
    private function deliver(NotificationDelivery $delivery, SendWorkspacePush $push, SendWorkspaceWhatsapp $whatsapp): array
    {
        $notice = WorkspaceNotification::findOrFail($delivery->workspace_notification_id);
        $user = User::findOrFail($notice->user_id);
        $team = Team::find($notice->team_id);

        if (! $team || ! NotificationAccess::allows($team, $user, $notice->kind, $notice->subject_id)) {
            return ['skipped', null];
        }

        if ($notice->kind === 'task.reminder' && $team->farmTasks()->whereKey($notice->subject_id)
            ->whereIn('status', [FarmTaskStatus::Completed, FarmTaskStatus::Cancelled, FarmTaskStatus::Skipped])->exists()) {
            return ['skipped', null];
        }

        $device = null;

        if ($delivery->channel === 'push') {
            $device = $notice->pushEnabledFor($user)
                ? PushSubscription::whereKey($delivery->target_id)->where('user_id', $user->id)->first()
                : null;

            if ($device === null) {
                return ['skipped', null];
            }
        } elseif ($delivery->channel === 'whatsapp') {
            if (! $notice->whatsappEnabledFor($user)) {
                return ['skipped', null];
            }
        } elseif (! $notice->emailsEnabledFor($user)) {
            return ['skipped', null];
        }

        $deferUntil = $user->notificationPreferences()->nextDeliveryAt(now());
        if ($deferUntil->greaterThan(now())) {
            return ['pending', $deferUntil];
        }

        $route = ['current_team' => $team, 'notification' => $notice];

        if ($delivery->channel === 'whatsapp') {
            return [$whatsapp->handle($team, $user, $notice, route('notifications.open', $route)), null];
        }

        if ($device !== null) {
            return [$push->handle($device, $notice, route('notifications.open', $route, false)), null];
        }

        $mail = $notice->kind === 'operations.digest'
            ? new DailyFarmRemindersNotification($team, $notice->context)
            : new WorkspaceAlert(NotificationAccess::title($notice->kind), route('notifications.open', $route));
        $user->notifyNow($mail, ['mail']);

        return ['sent', null];
    }
}
