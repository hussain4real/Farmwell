<?php

namespace App\Actions\Notifications;

use App\Http\Middleware\SignalQueuedWork;
use App\Models\NotificationDelivery;
use App\Models\PushSubscription;
use App\Models\Team;
use App\Models\User;
use App\Models\WorkspaceNotification;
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

            if ($notice->emailsEnabledFor($recipient)) {
                $this->queueDelivery($notice, 'email', 0);
            }

            if ($kind !== 'operations.digest') {
                foreach (PushSubscription::query()->where('user_id', $recipient->id)->pluck('id') as $subscriptionId) {
                    $this->queueDelivery($notice, 'push', $subscriptionId);
                }
            }
        });
    }

    private function queueDelivery(WorkspaceNotification $notification, string $channel, int $targetId): void
    {
        NotificationDelivery::create([
            'workspace_notification_id' => $notification->id,
            'channel' => $channel,
            'target_id' => $targetId,
            'available_at' => now(),
        ]);
        SignalQueuedWork::notifyAt(now());
    }
}
