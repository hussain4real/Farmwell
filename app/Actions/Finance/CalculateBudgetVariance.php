<?php

namespace App\Actions\Finance;

use App\Enums\ExpenseStatus;
use App\Models\BudgetLine;
use App\Models\Expense;
use App\Models\ExpenseCategory;
use App\Models\Farm;
use App\Models\ProductionCycle;
use App\Models\Team;
use App\Support\Money;
use Illuminate\Database\Eloquent\Builder;
use Illuminate\Support\Collection;

class CalculateBudgetVariance
{
    public function __construct(private ResolveTeamFinanceCurrency $resolveTeamFinanceCurrency) {}

    /**
     * @return array<string, mixed>
     */
    public function handle(Team $team, ?Farm $farm = null, ?ProductionCycle $cycle = null): array
    {
        $currency = $this->resolveTeamFinanceCurrency->handle($team);
        $budgetedByCategory = $this->budgetLineQuery($team, $farm, $cycle, $currency)
            ->selectRaw('expense_category_id, SUM(planned_amount_minor) AS total_minor')
            ->groupBy('expense_category_id')
            ->pluck('total_minor', 'expense_category_id');
        $spentByCategory = $this->expenseQuery($team, $farm, $cycle, $currency)
            ->selectRaw('expense_category_id, SUM(amount_minor) AS total_minor')
            ->groupBy('expense_category_id')
            ->pluck('total_minor', 'expense_category_id');
        $budgetedMinor = (int) $budgetedByCategory->sum();
        $spentMinor = (int) $spentByCategory->sum();
        $varianceMinor = $budgetedMinor - $spentMinor;

        return [
            'budgetedMinor' => (int) $budgetedMinor,
            'spentMinor' => (int) $spentMinor,
            'balanceMinor' => max(0, (int) $varianceMinor),
            'varianceMinor' => (int) $varianceMinor,
            'budgeted' => Money::toDecimal((int) $budgetedMinor),
            'spent' => Money::toDecimal((int) $spentMinor),
            'balance' => Money::toDecimal(max(0, (int) $varianceMinor)),
            'variance' => Money::toDecimal((int) $varianceMinor),
            'byCategory' => $this->byCategory($team, $budgetedByCategory, $spentByCategory),
        ];
    }

    /**
     * @param  Collection<array-key, mixed>  $budgetedByCategory
     * @param  Collection<array-key, mixed>  $spentByCategory
     * @return array<int, array<string, mixed>>
     */
    private function byCategory(Team $team, Collection $budgetedByCategory, Collection $spentByCategory): array
    {
        return ExpenseCategory::query()
            ->where('team_id', $team->id)
            ->orderBy('sort_order')
            ->orderBy('name')
            ->get()
            ->map(function (ExpenseCategory $category) use ($budgetedByCategory, $spentByCategory): array {
                $budgetedMinor = (int) $budgetedByCategory->get($category->id, 0);
                $spentMinor = (int) $spentByCategory->get($category->id, 0);
                $varianceMinor = $budgetedMinor - $spentMinor;

                return [
                    'categoryId' => $category->id,
                    'categoryName' => $category->name,
                    'budgetedMinor' => (int) $budgetedMinor,
                    'spentMinor' => (int) $spentMinor,
                    'balanceMinor' => max(0, $varianceMinor),
                    'varianceMinor' => $varianceMinor,
                    'budgeted' => Money::toDecimal((int) $budgetedMinor),
                    'spent' => Money::toDecimal((int) $spentMinor),
                    'balance' => Money::toDecimal(max(0, $varianceMinor)),
                    'variance' => Money::toDecimal($varianceMinor),
                ];
            })
            ->values()
            ->toArray();
    }

    private function budgetLineQuery(Team $team, ?Farm $farm, ?ProductionCycle $cycle, string $currency): Builder
    {
        return BudgetLine::query()
            ->where('team_id', $team->id)
            ->where('currency', $currency)
            ->when($farm, fn ($query) => $query->where('farm_id', $farm->id))
            ->when($cycle, fn ($query) => $query->where('production_cycle_id', $cycle->id));
    }

    private function expenseQuery(Team $team, ?Farm $farm, ?ProductionCycle $cycle, string $currency): Builder
    {
        return Expense::query()
            ->where('team_id', $team->id)
            ->where('currency', $currency)
            ->whereIn('status', ExpenseStatus::spendableValues())
            ->when($farm, fn ($query) => $query->where('farm_id', $farm->id))
            ->when($cycle, fn ($query) => $query->where('production_cycle_id', $cycle->id));
    }
}
