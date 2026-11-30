<?php

namespace App\Actions\Finance;

use App\Actions\Audit\RecordAuditEvent;
use App\Enums\BudgetStatus;
use App\Models\Team;
use App\Models\User;
use Illuminate\Support\Facades\DB;
use Illuminate\Validation\ValidationException;

class UpdateBudget
{
    public function __construct(private RecordAuditEvent $recordAuditEvent) {}

    /** @param array<string, mixed> $attributes */
    public function handle(Team $team, User $actor, int $budgetId, array $attributes): void
    {
        DB::transaction(function () use ($team, $actor, $budgetId, $attributes): void {
            $budget = $team->budgets()->lockForUpdate()->findOrFail($budgetId);
            $previousStatus = $budget->status;
            $budget->fill($attributes);

            if ($budget->period_end_on !== null && $budget->period_start_on?->gt($budget->period_end_on)) {
                throw ValidationException::withMessages(['period_end_on' => __('The end date must be on or after the start date.')]);
            }

            if ($previousStatus !== $budget->status) {
                $budget->fill([
                    'approved_by_id' => $budget->status === BudgetStatus::Approved ? $actor->id : null,
                    'approved_at' => $budget->status === BudgetStatus::Approved ? now() : null,
                ]);
            }

            $changes = $budget->getDirty();
            if ($changes === []) {
                return;
            }

            $previous = array_intersect_key($budget->getRawOriginal(), $changes);
            $budget->save();

            $this->recordAuditEvent->handle($team, $actor, 'budget.updated', $budget, $previous, $changes);
        });
    }
}
