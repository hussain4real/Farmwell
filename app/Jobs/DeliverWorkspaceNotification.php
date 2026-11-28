<?php

namespace App\Jobs;

use App\Actions\Notifications\NotificationAccess;
use App\Actions\Notifications\SendWorkspacePush;
use App\Enums\FarmTaskStatus;
use App\Models\NotificationDelivery;
use App\Models\PushSubscription;
use App\Models\Team;
use App\Models\User;
use App\Models\WorkspaceNotification;
use App\Notifications\FarmOperations\DailyFarmRemindersNotification;
use App\Notifications\WorkspaceAlert;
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

    public function handle(SendWorkspacePush $push): void
    {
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

        try {
            $status = $delivery->attempts > self::MaxAttempts ? 'failed' : $this->deliver($delivery, $push);
        } catch (Throwable $exception) {
            $status = $delivery->attempts < self::MaxAttempts ? 'pending' : 'failed';
        }

        $updated = NotificationDelivery::whereKey($delivery->id)->where('attempts', $delivery->attempts)->update([
            'status' => $status,
            'available_at' => now()->addMinutes(2 ** ($delivery->attempts - 1)),
        ]);

        if ($updated && $status === 'failed') {
            Log::error('Workspace notification delivery failed', [
                'delivery_id' => $delivery->id, 'channel' => $delivery->channel,
                'cause' => isset($exception) ? $exception::class : 'Delivery rejected or retry budget exhausted',
            ]);
            $this->fail("Workspace notification {$delivery->channel} delivery {$delivery->id} failed.");
        }
    }

    private function deliver(NotificationDelivery $delivery, SendWorkspacePush $push): string
    {
        $notice = WorkspaceNotification::findOrFail($delivery->workspace_notification_id);
        $user = User::findOrFail($notice->user_id);
        $team = Team::find($notice->team_id);

        if (! $team || ! NotificationAccess::allows($team, $user, $notice->kind, $notice->subject_id)) {
            return 'skipped';
        }

        if ($notice->kind === 'task.reminder' && $team->farmTasks()->whereKey($notice->subject_id)
            ->whereIn('status', [FarmTaskStatus::Completed, FarmTaskStatus::Cancelled, FarmTaskStatus::Skipped])->exists()) {
            return 'skipped';
        }

        $route = ['current_team' => $team, 'notification' => $notice];

        if ($delivery->channel === 'push') {
            $device = PushSubscription::whereKey($delivery->target_id)->where('user_id', $user->id)->first();

            return $device === null ? 'skipped' : $push->handle($device, $notice, route('notifications.open', $route, false));
        }

        if (! $notice->emailsEnabledFor($user)) {
            return 'skipped';
        }

        $mail = $notice->kind === 'operations.digest'
            ? new DailyFarmRemindersNotification($team, $notice->context)
            : new WorkspaceAlert(NotificationAccess::title($notice->kind), route('notifications.open', $route));
        $user->notifyNow($mail, ['mail']);

        return 'sent';
    }
}
