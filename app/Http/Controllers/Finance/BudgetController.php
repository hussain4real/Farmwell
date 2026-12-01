<?php

namespace App\Http\Controllers\Finance;

use App\Actions\Finance\BuildFinancePageData;
use App\Actions\Finance\CreateBudget;
use App\Actions\Finance\UpdateBudget;
use App\Http\Controllers\Controller;
use App\Http\Requests\Finance\StoreBudgetRequest;
use App\Http\Requests\Finance\UpdateBudgetRequest;
use App\Models\Budget;
use App\Models\BudgetLine;
use App\Models\Team;
use App\Models\User;
use App\Support\Money;
use Illuminate\Http\RedirectResponse;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\Gate;
use Inertia\Inertia;
use Inertia\Response;

class BudgetController extends Controller
{
    public function index(Request $request, Team $currentTeam, BuildFinancePageData $pageData): Response
    {
        Gate::authorize('viewFinance', $currentTeam);

        $user = $request->user();
        assert($user instanceof User);

        return Inertia::render('finance/Budgets', $pageData->budgets($currentTeam, $user));
    }

    public function store(StoreBudgetRequest $request, Team $currentTeam, CreateBudget $createBudget): RedirectResponse
    {
        $user = $request->user();
        assert($user instanceof User);

        $budget = $createBudget->handle($currentTeam, $user, $request->budgetAttributes(), $request->budgetLines());

        if ($request->attributes->getBoolean('farmwell_assistant_write')) {
            request()->attributes->set('farmwell_assistant_saved_record', [
                'name' => $budget->name,
                'status' => $budget->status->value,
                'currency' => $budget->currency,
                'lines' => $budget->lines()->orderBy('id')->get(['description', 'planned_amount_minor'])
                    ->map(fn (BudgetLine $line): array => [
                        'description' => $line->description,
                        'planned_amount' => Money::toDecimal($line->planned_amount_minor),
                    ])->all(),
            ]);
        }

        Inertia::flash('toast', ['type' => 'success', 'message' => __('Budget created.')]);

        return to_route('finance.budgets.index', ['current_team' => $currentTeam]);
    }

    public function update(UpdateBudgetRequest $request, Team $currentTeam, Budget $budget, UpdateBudget $updateBudget): RedirectResponse
    {
        $user = $request->user();
        assert($user instanceof User);

        $updateBudget->handle($currentTeam, $user, $budget->id, $request->validated());

        Inertia::flash('toast', ['type' => 'success', 'message' => __('Budget updated.')]);

        return to_route('finance.budgets.index', ['current_team' => $currentTeam]);
    }
}
