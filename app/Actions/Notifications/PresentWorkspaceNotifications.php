<?php

namespace App\Actions\Notifications;

use App\Enums\ApprovalRequestStatus;
use App\Enums\FarmTaskStatus;
use App\Models\ApprovalRequest;
use App\Models\FarmTask;
use App\Models\Team;
use App\Models\WorkspaceNotification;
use Illuminate\Support\Collection;

class PresentWorkspaceNotifications
{
    /**
     * @param  Collection<int, WorkspaceNotification>  $notices
     * @return list<array{
     *     id: int,
     *     kind: string,
     *     category: string,
     *     title: string,
     *     summary: string|null,
     *     statusLabel: string|null,
     *     statusTone: string|null,
     *     createdAt: string|null,
     *     readAt: string|null,
     *     archivedAt: string|null,
     *     snoozedUntil: string|null,
     *     isSnoozed: bool,
     * }>
     */
    public function handle(Team $team, Collection $notices): array
    {
        if ($notices->isEmpty()) {
            return [];
        }

        $approvalIds = $notices
            ->filter(fn (WorkspaceNotification $notice): bool => str_starts_with($notice->kind, 'approval.'))
            ->pluck('subject_id')
            ->unique()
            ->values()
            ->all();

        $taskIds = $notices
            ->filter(fn (WorkspaceNotification $notice): bool => str_starts_with($notice->kind, 'task.'))
            ->pluck('subject_id')
            ->unique()
            ->values()
            ->all();

        /** @var Collection<int, ApprovalRequest> $approvals */
        $approvals = $approvalIds === []
            ? collect()
            : ApprovalRequest::query()
                ->where('team_id', $team->id)
                ->whereIn('id', $approvalIds)
                ->get(['id', 'request_type', 'status', 'requested_amount_minor', 'currency'])
                ->keyBy('id');

        /** @var Collection<int, FarmTask> $tasks */
        $tasks = $taskIds === []
            ? collect()
            : FarmTask::query()
                ->where('team_id', $team->id)
                ->whereIn('id', $taskIds)
                ->get(['id', 'title', 'status', 'due_on'])
                ->keyBy('id');

        return $notices->map(function (WorkspaceNotification $notice) use ($approvals, $tasks): array {
            $approval = str_starts_with($notice->kind, 'approval.') ? $approvals->get($notice->subject_id) : null;
            $task = str_starts_with($notice->kind, 'task.') ? $tasks->get($notice->subject_id) : null;
            [$statusLabel, $statusTone] = $this->statusBadge($approval, $task);

            return [
                'id' => $notice->id,
                'kind' => $notice->kind,
                'category' => $notice->category(),
                'title' => NotificationAccess::title($notice->kind).($notice->kind === 'operations.digest' ? '' : ' (#'.$notice->subject_id.')'),
                'summary' => $this->summary($notice, $approval, $task),
                'statusLabel' => $statusLabel,
                'statusTone' => $statusTone,
                'createdAt' => $notice->created_at?->toISOString(),
                'readAt' => $notice->read_at?->toISOString(),
                'archivedAt' => $notice->archived_at?->toISOString(),
                'snoozedUntil' => $notice->snoozed_until?->toISOString(),
                'isSnoozed' => $notice->isSnoozed(),
            ];
        })->values()->all();
    }

    private function summary(WorkspaceNotification $notice, ?ApprovalRequest $approval, ?FarmTask $task): ?string
    {
        if ($approval !== null) {
            return $approval->request_type->label().' · '.number_format($approval->requested_amount_minor / 100, 2).' '.$approval->currency;
        }

        if ($task !== null) {
            return $task->title.' · Due '.$task->due_on->format('M j');
        }

        $digestDate = $notice->context['date'] ?? null;
        if ($notice->kind === 'operations.digest' && is_string($digestDate) && $digestDate !== '') {
            return 'Summary for '.$digestDate;
        }

        return null;
    }

    /**
     * @return array{0: string|null, 1: string|null}
     */
    private function statusBadge(?ApprovalRequest $approval, ?FarmTask $task): array
    {
        if ($approval !== null) {
            return match ($approval->status) {
                ApprovalRequestStatus::Approved => ['Approved', 'success'],
                ApprovalRequestStatus::Rejected => ['Rejected', 'destructive'],
                ApprovalRequestStatus::ClarificationRequested => ['Clarification', 'warning'],
                ApprovalRequestStatus::Cancelled => ['Cancelled', 'secondary'],
                ApprovalRequestStatus::Pending => [null, null],
            };
        }

        if ($task !== null) {
            return match ($task->status) {
                FarmTaskStatus::Completed => ['Completed', 'success'],
                FarmTaskStatus::Cancelled => ['Cancelled', 'secondary'],
                FarmTaskStatus::Skipped => ['Skipped', 'secondary'],
                default => [null, null],
            };
        }

        return [null, null];
    }
}
