<?php

namespace App\Ai;

use App\Actions\Finance\ResolveTeamFinanceCurrency;
use App\Models\Team;
use App\Models\User;
use Laravel\Ai\Approvals\PendingApproval;

class PresentPendingApprovals
{
    private const ToolsWithNumberedReasons = [
        'CorrectExpenseTool',
        'DecideApprovalRequestTool',
        'RecordDailyLogTool',
        'RecordFundingReleaseTool',
        'ReplyToClarificationTool',
        'UpdateAgreementFundingTool',
        'UpdateFundingRequestTool',
    ];

    public function __construct(
        private ResolveTeamFinanceCurrency $resolveCurrency,
        private ResolveApprovalRecordNames $resolveNames,
    ) {}

    /**
     * @param  list<PendingApproval>  $approvals
     * @return list<array<string, mixed>>
     */
    public function handle(Team $team, User $user, array $approvals): array
    {
        $fieldOptions = [];
        $currency = null;
        $recordNames = $this->resolveNames->handle($team, $user, $approvals);

        return array_map(function (PendingApproval $approval) use ($team, $user, &$fieldOptions, &$currency, $recordNames): array {
            $options = $recordNames[$approval->id] ?? [];

            if (array_key_exists('farm_id', $approval->arguments)) {
                $options['farm_id'] = $fieldOptions['farm_id'] ??= $user->canAny(['viewFieldWork', 'viewFinance'], $team)
                    ? $team->farms()->orderBy('name')->get(['id', 'name'])->all()
                    : [];
            }

            if (array_key_exists('expense_category_id', $approval->arguments)) {
                $options['expense_category_id'] = $fieldOptions['expense_category_id'] ??= $user->can('viewFinance', $team)
                    ? $team->expenseCategories()->orderBy('name')->get(['id', 'name'])->all()
                    : [];
            }

            return [
                ...$approval->toArray(),
                'reason' => $approval->reason !== null && in_array($approval->tool, self::ToolsWithNumberedReasons, true)
                    ? preg_replace('/ #\d+\b/', '', $approval->reason)
                    : $approval->reason,
                'fieldOptions' => $options,
                'amountCurrency' => $approval->tool === 'RecordExpenseTool' && $user->can('viewFinance', $team)
                    ? ($currency ??= $this->resolveCurrency->handle($team))
                    : null,
            ];
        }, $approvals);
    }
}
