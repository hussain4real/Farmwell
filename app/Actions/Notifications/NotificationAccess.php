<?php

namespace App\Actions\Notifications;

use App\Enums\InvestorAgreementStatus;
use App\Enums\TeamRole;
use App\Models\ApprovalRequest;
use App\Models\Team;
use App\Models\User;
use App\Models\WorkspaceNotification;
use App\Support\NotificationPreferences;
use Illuminate\Database\Eloquent\Builder;
use Illuminate\Database\Query\Builder as Query;

class NotificationAccess
{
    private const InvestorEvents = ['approval.created', 'approval.updated', 'approval.replied'];

    private const RequesterEvents = ['approval.clarification', 'approval.approved', 'approval.rejected'];

    private const TaskEvents = ['task.assigned', 'task.reminder'];

    public static function title(string $kind): string
    {
        return match ($kind) {
            'approval.created' => 'New request ready for review',
            'approval.updated' => 'Request details updated',
            'approval.replied' => 'Clarification reply received',
            'approval.clarification' => 'Clarification requested',
            'approval.approved' => 'Your request was approved',
            'approval.rejected' => 'Your request was rejected',
            'task.assigned' => 'New farm task assigned to you',
            'task.reminder' => 'Farm task reminder',
            'operations.digest' => 'Daily farm digest',
        };
    }

    private static function frozen(Team $team): bool
    {
        return (string) $team->id === config('notifications.frozen_team_id') || $team->slug === config('notifications.frozen_team_slug');
    }

    /** @return array<int, array{list<string>, Query}> */
    private static function subjects(Team $team, User $user): array
    {
        if (self::frozen($team) || ! $user->belongsToTeam($team)) {
            return [];
        }
        $groups = [];
        if ($user->can('viewInvestorPortal', $team)) {
            $agreements = $team->investorAgreements()->where('investor_id', $user->id)
                ->whereIn('status', [InvestorAgreementStatus::Active, InvestorAgreementStatus::Completed])->select('id');
            $groups[] = [self::InvestorEvents, $team->approvalRequests()->whereIn('investor_agreement_id', $agreements)->select('id')->toBase()];
        }
        if ($user->can('viewApprovalRequests', $team)) {
            $groups[] = [self::RequesterEvents, $team->approvalRequests()->select('id')->toBase()];
        }
        if ($user->can('viewFieldWork', $team)) {
            $groups[] = [self::TaskEvents, $team->farmTasks()->select('id')->toBase()];
            if (in_array($user->teamRole($team), [TeamRole::Owner, TeamRole::Admin, TeamRole::Operator], true)) {
                $groups[] = [['operations.digest'], Team::whereKey($team->id)->select('id')->toBase()];
            }
        }

        return $groups;
    }

    public static function allows(Team $team, User $user, string $kind, int $subjectId): bool
    {
        foreach (self::subjects($team, $user) as [$kinds, $subjects]) {
            if (in_array($kind, $kinds, true)) {
                return $subjects->where('id', $subjectId)->exists();
            }
        }

        return false;
    }

    /** @return Builder<WorkspaceNotification> */
    public static function inbox(Team $team, User $user): Builder
    {
        $groups = self::subjects($team, $user);

        return WorkspaceNotification::query()->where('team_id', $team->id)->where('user_id', $user->id)
            ->where(function (Builder $query) use ($groups): void {
                $query->whereRaw('1 = 0');
                foreach ($groups as [$kinds, $subjects]) {
                    $query->orWhere(fn (Builder $group) => $group->whereIn('kind', $kinds)->whereIn('subject_id', $subjects));
                }
            });
    }

    /** @return Builder<WorkspaceNotification> */
    public static function activeInbox(Team $team, User $user): Builder
    {
        return self::inbox($team, $user)
            ->whereNull('archived_at')
            ->where(fn (Builder $query): Builder => $query->whereNull('snoozed_until')->orWhere('snoozed_until', '<=', now()));
    }

    /** @return Builder<WorkspaceNotification> */
    public static function snoozedInbox(Team $team, User $user): Builder
    {
        return self::inbox($team, $user)
            ->whereNull('archived_at')
            ->whereNotNull('snoozed_until')
            ->where('snoozed_until', '>', now());
    }

    /** @return Builder<WorkspaceNotification> */
    public static function archivedInbox(Team $team, User $user): Builder
    {
        return self::inbox($team, $user)->whereNotNull('archived_at');
    }

    /**
     * @param  Builder<WorkspaceNotification>  $query
     * @return Builder<WorkspaceNotification>
     */
    public static function filterCategory(Builder $query, ?string $category): Builder
    {
        if ($category === NotificationPreferences::CategoryFinance) {
            return $query->where('kind', 'like', 'approval.%');
        }

        if ($category === NotificationPreferences::CategoryOperations) {
            return $query->where('kind', 'not like', 'approval.%');
        }

        return $query;
    }

    public static function destination(Team $team, WorkspaceNotification $notice): string
    {
        $params = ['current_team' => $team];
        if (in_array($notice->kind, self::InvestorEvents, true)) {
            $approval = ApprovalRequest::where('team_id', $team->id)->findOrFail($notice->subject_id);

            return route('investor-portal.index', [...$params, 'agreement' => $approval->investor_agreement_id, 'request' => $approval->id]);
        }
        if (in_array($notice->kind, self::RequesterEvents, true)) {
            return route('investors.approvals.index', [...$params, 'request' => $notice->subject_id]);
        }
        if (in_array($notice->kind, self::TaskEvents, true)) {
            return route('farm-tasks.index', [...$params, 'task' => $notice->subject_id]);
        }

        return route('dashboard', $params);
    }
}
