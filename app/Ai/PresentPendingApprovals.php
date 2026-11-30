<?php

namespace App\Ai;

use App\Actions\Finance\ResolveTeamFinanceCurrency;
use App\Models\Team;
use App\Models\User;
use Laravel\Ai\Approvals\PendingApproval;

class PresentPendingApprovals
{
    public function __construct(private ResolveTeamFinanceCurrency $resolveCurrency) {}

    /**
     * @param  list<PendingApproval>  $approvals
     * @return list<array<string, mixed>>
     */
    public function handle(Team $team, User $user, array $approvals): array
    {
        $fieldOptions = [];
        $currency = null;

        return array_map(function (PendingApproval $approval) use ($team, $user, &$fieldOptions, &$currency): array {
            $options = [];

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
                'fieldOptions' => $options,
                'amountCurrency' => $approval->tool === 'RecordExpenseTool' && $user->can('viewFinance', $team)
                    ? ($currency ??= $this->resolveCurrency->handle($team))
                    : null,
            ];
        }, $approvals);
    }
}
