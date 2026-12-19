<?php

namespace App\Ai;

use App\Actions\Teams\ResolveWorkspacePlan;
use App\Enums\ApprovalRequestStatus;
use App\Enums\FarmTaskStatus;
use App\Enums\ProductionCycleStatus;
use App\Enums\TeamRole;
use App\Models\ApprovalRequest;
use App\Models\Expense;
use App\Models\FarmTask;
use App\Models\FundingPhase;
use App\Models\Membership;
use App\Models\ProductionCycle;
use App\Models\Team;
use App\Models\User;
use App\Models\WhatsappAssistantSession;
use App\Support\Money;
use Illuminate\Support\Facades\Gate;
use Laravel\Ai\Models\Conversation;
use Laravel\Ai\Storage\DatabaseConversationStore;

class QueryAuthorizedWorkspaces
{
    public function __construct(
        private ResolveAssistantWorkspace $workspaceResolver,
    ) {}

    /**
     * @return array{
     *     scope: string,
     *     workspace_count: int,
     *     total_pending_approvals: int,
     *     total_open_tasks: int,
     *     total_paused_actions: int,
     *     workspaces: list<array{
     *         id: int,
     *         name: string,
     *         slug: string,
     *         role: string|null,
     *         farms: list<string>,
     *         pending_approvals_count: int|null,
     *         pending_approvals: list<array{
     *             id: int,
     *             subject_name: string|null,
     *             agreement_title: string|null,
     *             status: string,
     *             requested_amount: string,
     *             currency: string,
     *             requested_at: string
     *         }>,
     *         open_tasks_count: int|null,
     *         open_tasks: list<array{title: string, status: string, due_on: string|null}>,
     *         active_cycles_count: int|null,
     *         paused_assistant_approvals_count: int
     *     }>
     * }
     */
    public function handle(
        User $user,
        ResolveWorkspacePlan $plans,
        string $scope = 'overview',
        ?WhatsappAssistantSession $whatsappSession = null,
        ?DatabaseConversationStore $store = null,
    ): array {
        $previousTeamId = getPermissionsTeamId();
        $workspaces = [];
        $totalPendingApprovals = 0;
        $totalOpenTasks = 0;
        $totalPausedActions = 0;

        try {
            $teams = $user->teams()
                ->orderBy('name')
                ->get()
                ->filter(static fn (Team $team): bool => $plans->handle($team)->allowsAssistant())
                ->values();

            foreach ($teams as $team) {
                $user->activatePermissionsTeam($team);
                $role = $user->teamRole($team);
                $gate = Gate::forUser($user);

                $farms = $this->workspaceResolver
                    ->authorizedFarmsForTeam($user, $team)
                    ->pluck('name')
                    ->values()
                    ->all();

                $pendingApprovalsCount = null;
                $pendingApprovals = [];
                $canViewWorkspaceApprovals = $gate->allows('viewApprovalRequests', $team);
                $canViewPortalApprovals = $gate->allows('viewInvestorPortal', $team);

                if ($canViewWorkspaceApprovals || $canViewPortalApprovals) {
                    $investorOnly = ! $canViewWorkspaceApprovals || $role === TeamRole::Investor;
                    $approvalQuery = ApprovalRequest::query()
                        ->where('team_id', $team->id)
                        ->whereIn('status', [
                            ApprovalRequestStatus::Pending->value,
                            ApprovalRequestStatus::ClarificationRequested->value,
                        ])
                        ->when(
                            $investorOnly,
                            static fn ($query) => $query->whereHas(
                                'investorAgreement',
                                static fn ($agreement) => $agreement->where('investor_id', $user->id),
                            ),
                        );

                    $pendingApprovalsCount = (clone $approvalQuery)->count();
                    $totalPendingApprovals += $pendingApprovalsCount;

                    $pendingApprovals = $approvalQuery
                        ->with(['investorAgreement:id,title', 'subject'])
                        ->latest('id')
                        ->limit(5)
                        ->get()
                        ->map(fn (ApprovalRequest $item): array => [
                            'id' => $item->id,
                            'subject_name' => $this->subjectName($item),
                            'agreement_title' => $item->investorAgreement?->title,
                            'status' => $item->status->value,
                            'requested_amount' => Money::toDecimal($item->requested_amount_minor),
                            'currency' => $item->currency,
                            'requested_at' => $item->requested_at->toDateString(),
                        ])
                        ->all();
                }

                $openTasksCount = null;
                $openTasks = [];
                if ($gate->allows('viewFieldWork', $team)) {
                    $taskQuery = FarmTask::query()
                        ->where('team_id', $team->id)
                        ->whereIn('status', [
                            FarmTaskStatus::Planned->value,
                            FarmTaskStatus::InProgress->value,
                            FarmTaskStatus::Delayed->value,
                            FarmTaskStatus::Blocked->value,
                        ]);

                    $openTasksCount = (clone $taskQuery)->count();
                    $totalOpenTasks += $openTasksCount;

                    $openTasks = $taskQuery
                        ->orderBy('due_on')
                        ->limit(3)
                        ->get(['title', 'status', 'due_on'])
                        ->map(static fn (FarmTask $task): array => [
                            'title' => $task->title,
                            'status' => $task->status->value,
                            'due_on' => $task->due_on?->toDateString(),
                        ])
                        ->all();
                }

                $activeCyclesCount = null;
                if ($gate->allows('viewFieldWork', $team) || $gate->allows('viewFinance', $team)) {
                    $activeCyclesCount = ProductionCycle::query()
                        ->where('team_id', $team->id)
                        ->whereIn('status', [
                            ProductionCycleStatus::Active->value,
                            ProductionCycleStatus::Planned->value,
                            ProductionCycleStatus::Delayed->value,
                        ])
                        ->count();
                }

                $pausedAssistantApprovalsCount = 0;
                if ($whatsappSession !== null && $store !== null) {
                    $savedConvId = $whatsappSession->conversationIdForTeam($team->id);
                    $membership = $team->memberships()->where('user_id', $user->id)->first();
                    if (
                        $savedConvId !== null
                        && $membership instanceof Membership
                        && $store->conversationBelongsTo(
                            $savedConvId,
                            Conversation::participantType($membership),
                            Conversation::participantKey($membership),
                        )
                    ) {
                        $pausedAssistantApprovalsCount = count($store->pendingApprovalsFor($savedConvId));
                        $totalPausedActions += $pausedAssistantApprovalsCount;
                    }
                }

                $workspaces[] = [
                    'id' => $team->id,
                    'name' => $team->name,
                    'slug' => $team->slug,
                    'role' => $role?->value,
                    'farms' => $farms,
                    'pending_approvals_count' => $pendingApprovalsCount,
                    'pending_approvals' => $pendingApprovals,
                    'open_tasks_count' => $openTasksCount,
                    'open_tasks' => $openTasks,
                    'active_cycles_count' => $activeCyclesCount,
                    'paused_assistant_approvals_count' => $pausedAssistantApprovalsCount,
                ];
            }
        } finally {
            setPermissionsTeamId($previousTeamId);
        }

        return [
            'scope' => $scope,
            'workspace_count' => count($workspaces),
            'total_pending_approvals' => $totalPendingApprovals,
            'total_open_tasks' => $totalOpenTasks,
            'total_paused_actions' => $totalPausedActions,
            'workspaces' => $workspaces,
        ];
    }

    /**
     * @param  array<string, mixed>  $summary
     */
    public function formatForWhatsapp(array $summary): string
    {
        $scope = (string) ($summary['scope'] ?? 'overview');
        $workspaceCount = (int) ($summary['workspace_count'] ?? 0);
        $totalApprovals = (int) ($summary['total_pending_approvals'] ?? 0);
        $totalTasks = (int) ($summary['total_open_tasks'] ?? 0);
        $totalPaused = (int) ($summary['total_paused_actions'] ?? 0);
        /** @var list<array<string, mixed>> $workspaces */
        $workspaces = $summary['workspaces'] ?? [];

        $headerLine = match ($scope) {
            'approvals' => "> *{$workspaceCount} workspaces* · *{$totalApprovals}* pending approval".($totalApprovals === 1 ? '' : 's')
                .($totalPaused > 0 ? " · *{$totalPaused}* chat confirmation".($totalPaused === 1 ? '' : 's') : ''),
            'tasks' => "> *{$workspaceCount} workspaces* · *{$totalTasks}* open task".($totalTasks === 1 ? '' : 's'),
            default => "> *{$workspaceCount} workspaces* · *{$totalApprovals}* approval".($totalApprovals === 1 ? '' : 's')." · *{$totalTasks}* open task".($totalTasks === 1 ? '' : 's'),
        };

        $sections = [$headerLine];

        foreach ($workspaces as $workspace) {
            $lines = ["🌱 *{$workspace['name']}*"];
            /** @var list<string> $farms */
            $farms = $workspace['farms'] ?? [];
            if ($farms !== []) {
                $lines[] = 'Farms: '.implode(', ', $farms);
            }

            $approvalCount = $workspace['pending_approvals_count'] ?? null;
            if (is_int($approvalCount) && ($scope !== 'tasks' || $approvalCount > 0)) {
                $lines[] = "Approvals: *{$approvalCount}*";
                /** @var list<array<string, mixed>> $approvals */
                $approvals = $workspace['pending_approvals'] ?? [];
                foreach ($approvals as $item) {
                    $label = $item['subject_name'] ?? $item['agreement_title'] ?? "Request #{$item['id']}";
                    $lines[] = "• {$label} ({$item['currency']} {$item['requested_amount']})";
                }
            }

            $taskCount = $workspace['open_tasks_count'] ?? null;
            if (is_int($taskCount) && $scope !== 'approvals') {
                $lines[] = "Open tasks: *{$taskCount}*";
                /** @var list<array<string, mixed>> $tasks */
                $tasks = $workspace['open_tasks'] ?? [];
                foreach ($tasks as $task) {
                    $due = is_string($task['due_on'] ?? null) ? " (due {$task['due_on']})" : '';
                    $lines[] = "• {$task['title']}{$due}";
                }
            }

            $pausedCount = (int) ($workspace['paused_assistant_approvals_count'] ?? 0);
            if ($pausedCount > 0) {
                $lines[] = "⏳ *{$pausedCount}* pending chat confirmation".($pausedCount === 1 ? '' : 's');
            }

            $sections[] = implode("\n", $lines);
        }

        $sections[] = 'Name any farm or workspace to dive deeper.';

        return implode("\n\n", $sections);
    }

    /**
     * @param  array<string, mixed>  $summary
     */
    public function formatForWeb(array $summary): string
    {
        $scope = (string) ($summary['scope'] ?? 'overview');
        $workspaceCount = (int) ($summary['workspace_count'] ?? 0);
        $totalApprovals = (int) ($summary['total_pending_approvals'] ?? 0);
        $totalTasks = (int) ($summary['total_open_tasks'] ?? 0);
        /** @var list<array<string, mixed>> $workspaces */
        $workspaces = $summary['workspaces'] ?? [];

        $heading = match ($scope) {
            'approvals' => "### Pending approvals across {$workspaceCount} authorized workspaces ({$totalApprovals} total)",
            'tasks' => "### Open tasks across {$workspaceCount} authorized workspaces ({$totalTasks} total)",
            default => "### Overview across {$workspaceCount} authorized workspaces",
        };

        $lines = [$heading];

        foreach ($workspaces as $workspace) {
            $role = is_string($workspace['role'] ?? null) ? ' · '.ucfirst(str_replace('_', ' ', $workspace['role'])) : '';
            $lines[] = '';
            $lines[] = "**{$workspace['name']}**{$role}";

            /** @var list<string> $farms */
            $farms = $workspace['farms'] ?? [];
            if ($farms !== []) {
                $lines[] = '- Farms: '.implode(', ', $farms);
            }

            $approvalCount = $workspace['pending_approvals_count'] ?? null;
            if (is_int($approvalCount) && ($scope !== 'tasks' || $approvalCount > 0)) {
                $lines[] = "- Pending approvals: **{$approvalCount}**";
                /** @var list<array<string, mixed>> $approvals */
                $approvals = $workspace['pending_approvals'] ?? [];
                foreach ($approvals as $item) {
                    $label = $item['subject_name'] ?? $item['agreement_title'] ?? "Request #{$item['id']}";
                    $lines[] = "  - {$label} — {$item['currency']} {$item['requested_amount']} ({$item['requested_at']})";
                }
            }

            $taskCount = $workspace['open_tasks_count'] ?? null;
            if (is_int($taskCount) && $scope !== 'approvals') {
                $lines[] = "- Open tasks: **{$taskCount}**";
                /** @var list<array<string, mixed>> $tasks */
                $tasks = $workspace['open_tasks'] ?? [];
                foreach ($tasks as $task) {
                    $due = is_string($task['due_on'] ?? null) ? " (due {$task['due_on']})" : '';
                    $lines[] = "  - {$task['title']}{$due}";
                }
            }

            $cycleCount = $workspace['active_cycles_count'] ?? null;
            if (is_int($cycleCount) && $scope === 'overview') {
                $lines[] = "- Active/planned cycles: **{$cycleCount}**";
            }
        }

        $lines[] = '';
        $lines[] = 'Select any workspace below or name it in chat to inspect or act on its records.';

        return implode("\n", $lines);
    }

    private function subjectName(ApprovalRequest $request): ?string
    {
        $subject = $request->subject;
        if (
            (! $subject instanceof FundingPhase && ! $subject instanceof Expense)
            || $subject->team_id !== $request->team_id
            || $subject->investor_agreement_id !== $request->investor_agreement_id
        ) {
            return null;
        }

        return $subject instanceof FundingPhase ? $subject->name : $subject->description;
    }
}
