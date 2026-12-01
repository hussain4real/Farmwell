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
        $budgetOptions = $this->budgetLineOptions($team, $user, $approvals);

        return array_map(function (PendingApproval $approval) use ($team, $user, &$fieldOptions, &$currency, $budgetOptions): array {
            $options = $budgetOptions[$approval->id] ?? [];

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

    /**
     * @param  list<PendingApproval>  $approvals
     * @return array<string, array<string, list<array{id: int, name: string}>>>
     */
    private function budgetLineOptions(Team $team, User $user, array $approvals): array
    {
        $references = [];

        foreach ($approvals as $approval) {
            if ($approval->tool === 'UpdateBudgetLineTool') {
                $references[$approval->id] = [
                    'budget' => $this->recordId($approval->arguments['budget_id'] ?? null),
                    'line' => $this->recordId($approval->arguments['budget_line_id'] ?? null),
                ];
            }
        }

        if ($references === [] || ! $user->can('viewFinance', $team)) {
            return [];
        }

        $budgets = $team->budgets()
            ->whereIn('id', array_filter(array_column($references, 'budget')))
            ->get(['id', 'name'])
            ->keyBy('id');
        $lines = $team->budgetLines()
            ->whereIn('budget_id', $budgets->modelKeys())
            ->whereIn('id', array_filter(array_column($references, 'line')))
            ->get(['id', 'budget_id', 'description'])
            ->keyBy('id');

        return array_map(static function (array $reference) use ($budgets, $lines): array {
            $budget = $budgets->get($reference['budget']);
            $line = $lines->get($reference['line']);

            return [
                'budget_id' => $budget ? [['id' => $budget->id, 'name' => $budget->name]] : [],
                'budget_line_id' => $line && $line->budget_id === $budget?->id
                    ? [['id' => $line->id, 'name' => $line->description]]
                    : [],
            ];
        }, $references);
    }

    private function recordId(mixed $value): ?int
    {
        if (! is_int($value) && ! is_string($value)) {
            return null;
        }

        return filter_var($value, FILTER_VALIDATE_INT, ['options' => ['min_range' => 1]]) ?: null;
    }
}
