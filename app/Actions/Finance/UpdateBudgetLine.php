<?php

namespace App\Actions\Finance;

use App\Actions\Audit\RecordAuditEvent;
use App\Models\Budget;
use App\Models\Team;
use App\Models\User;
use Illuminate\Support\Facades\DB;

class UpdateBudgetLine
{
    public function __construct(
        private RecordAuditEvent $recordAuditEvent,
        private RequestExpenseApprovals $requestExpenseApprovals,
    ) {}

    /** @param array<string, mixed> $attributes */
    public function handle(Team $team, User $actor, Budget $budget, int $lineId, array $attributes): void
    {
        DB::transaction(function () use ($team, $actor, $budget, $lineId, $attributes): void {
            $line = $budget->lines()->where('team_id', $team->id)->lockForUpdate()->findOrFail($lineId);
            $previousPlannedMinor = $line->planned_amount_minor;
            $line->fill($attributes);
            $changes = $line->getDirty();
            if ($changes === []) {
                return;
            }

            $previous = array_intersect_key($line->getRawOriginal(), $changes);
            $line->save();

            $this->recordAuditEvent->handle($team, $actor, 'budget_line.updated', $line, $previous, $changes);

            if ($line->wasChanged('planned_amount_minor')) {
                $this->requestExpenseApprovals->reconcileBudgetLineOverruns($team, $actor, $line, $previousPlannedMinor);
            }
        });
    }
}
