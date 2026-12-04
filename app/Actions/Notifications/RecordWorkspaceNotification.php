<?php

namespace App\Actions\Notifications;

use App\Http\Middleware\SignalQueuedWork;
use App\Models\NotificationDelivery;
use App\Models\PushSubscription;
use App\Models\Team;
use App\Models\User;
use App\Models\WorkspaceNotification;
use Carbon\CarbonInterface;
use Illuminate\Support\Facades\DB;

class RecordWorkspaceNotification
{
    /** @param array<string, mixed> $context */
    public function handle(Team $team, User $recipient, string $kind, string $eventKey, int $subjectId, array $context = []): void
    {
        DB::transaction(function () use ($team, $recipient, $kind, $eventKey, $subjectId, $context): void {
            if (! NotificationAccess::allows($team, $recipient, $kind, $subjectId)) {
                return;
            }

            $notice = WorkspaceNotification::query()->firstOrCreate([
                'team_id' => $team->id,
                'user_id' => $recipient->id,
                'kind' => $kind,
                'event_key' => $eventKey,
            ], ['subject_id' => $subjectId, 'context' => $context]);

            if (! $notice->wasRecentlyCreated) {
                return;
            }

            $deliverAt = $recipient->notificationPreferences()->nextDeliveryAt(now());

            if ($notice->emailsEnabledFor($recipient)) {
                $this->queueDelivery($notice, 'email', 0, $deliverAt);
            }

            if ($kind !== 'operations.digest' && $notice->pushEnabledFor($recipient)) {
                foreach (PushSubscription::query()->where('user_id', $recipient->id)->pluck('id') as $subscriptionId) {
                    $this->queueDelivery($notice, 'push', $subscriptionId, $deliverAt);
                }
            }

            if ($notice->whatsappEnabledFor($recipient)) {
                $this->queueDelivery($notice, 'whatsapp', 0, $deliverAt);
            }
        });
    }

    private function queueDelivery(WorkspaceNotification $notification, string $channel, int $targetId, CarbonInterface $availableAt): void
    {
        NotificationDelivery::create([
            'workspace_notification_id' => $notification->id,
            'channel' => $channel,
            'target_id' => $targetId,
            'available_at' => $availableAt,
        ]);
        SignalQueuedWork::notifyAt($availableAt);
    }
}
