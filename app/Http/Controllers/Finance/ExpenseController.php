<?php

namespace App\Http\Controllers\Finance;

use App\Actions\Audit\RecordAuditEvent;
use App\Actions\Finance\BuildFinancePageData;
use App\Actions\Finance\CorrectExpense;
use App\Actions\Finance\RecordExpense;
use App\Http\Controllers\Controller;
use App\Http\Requests\Finance\CorrectExpenseRequest;
use App\Http\Requests\Finance\StoreExpenseRequest;
use App\Models\Expense;
use App\Models\Team;
use App\Models\User;
use Illuminate\Http\RedirectResponse;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Gate;
use Illuminate\Validation\Rule;
use Inertia\Inertia;
use Inertia\Response;

class ExpenseController extends Controller
{
    public function index(Request $request, Team $currentTeam, BuildFinancePageData $pageData): Response
    {
        Gate::authorize('viewFinance', $currentTeam);

        $user = $request->user();
        assert($user instanceof User);

        $search = $request->query('search');
        $search = is_string($search) ? mb_substr(trim($search), 0, 200) : '';

        return Inertia::render('finance/Expenses', $pageData->expenses($currentTeam, $user, $search));
    }

    public function store(StoreExpenseRequest $request, Team $currentTeam, RecordExpense $recordExpense): RedirectResponse
    {
        $user = $request->user();
        assert($user instanceof User);

        $recordExpense->handle(
            team: $currentTeam,
            actor: $user,
            attributes: $request->expenseAttributes(),
            receipts: $request->receiptFiles(),
            caption: $request->receiptCaption(),
        );

        Inertia::flash('toast', ['type' => 'success', 'message' => __('Expense recorded.')]);

        return to_route('finance.expenses.index', ['current_team' => $currentTeam]);
    }

    public function update(CorrectExpenseRequest $request, Team $currentTeam, Expense $expense, CorrectExpense $correctExpense): RedirectResponse
    {
        $correctExpense->handle($currentTeam, $request->user(), $expense->id, $request->validated());

        Inertia::flash('toast', ['type' => 'success', 'message' => __('Expense correction saved.')]);

        return back();
    }

    public function applySuggestedCategory(
        Request $request,
        Team $currentTeam,
        Expense $expense,
        RecordAuditEvent $audit,
    ): RedirectResponse {
        Gate::authorize('manageFinance', $currentTeam);
        abort_unless($expense->team_id === $currentTeam->id, 404);

        $validated = $request->validate([
            'expense_category_id' => [
                'required',
                'integer',
                Rule::exists('expense_categories', 'id')->where('team_id', $currentTeam->id),
            ],
        ]);

        $user = $request->user();
        assert($user instanceof User);

        $newCategoryId = (int) $validated['expense_category_id'];
        $previousCategoryId = $expense->expense_category_id;

        DB::transaction(function () use ($currentTeam, $expense, $user, $newCategoryId, $previousCategoryId, $audit): void {
            if ($previousCategoryId !== $newCategoryId) {
                $expense->forceFill(['expense_category_id' => $newCategoryId])->save();

                $audit->handle(
                    team: $currentTeam,
                    actor: $user,
                    action: 'expense.category_updated_from_ai',
                    subject: $expense,
                    oldValues: ['expense_category_id' => $previousCategoryId],
                    newValues: ['expense_category_id' => $newCategoryId],
                );
            }

            foreach ($expense->getMedia(Expense::ReceiptsCollection) as $media) {
                $verification = $media->getCustomProperty('ai_verification');
                if (! is_array($verification) || (int) ($verification['suggested_category_id'] ?? 0) !== $newCategoryId) {
                    continue;
                }

                $verification['category_mismatch'] = false;

                if (
                    ($verification['is_legible'] ?? false) === true
                    && ($verification['is_relevant_proof'] ?? false) === true
                    && ($verification['matches_record'] ?? false) === true
                    && (int) ($verification['audit_readiness_level'] ?? 0) >= 2
                ) {
                    $verification['status'] = 'verified';
                }

                $media->setCustomProperty('ai_verification', $verification);
                $media->save();
            }
        });

        Inertia::flash('toast', ['type' => 'success', 'message' => __('Suggested expense category applied.')]);

        return back();
    }
}
