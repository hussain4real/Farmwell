<?php

namespace App\Http\Controllers\FarmOperations;

use App\Actions\FarmOperations\CreateFarmTask;
use App\Actions\FarmOperations\UpdateFarmTaskStatus;
use App\Enums\FarmTaskStatus;
use App\Http\Controllers\Controller;
use App\Http\Requests\FarmOperations\StoreFarmTaskRequest;
use App\Http\Requests\FarmOperations\UpdateFarmTaskStatusRequest;
use App\Models\FarmTask;
use App\Models\Team;
use App\Models\User;
use App\Support\Toast;
use Illuminate\Http\RedirectResponse;
use Illuminate\Http\Request;
use Inertia\Inertia;

class FarmTaskController extends Controller
{
    /**
     * Store a newly scheduled farm task.
     */
    public function store(StoreFarmTaskRequest $request, Team $currentTeam, CreateFarmTask $createFarmTask): RedirectResponse
    {
        $user = $request->user();
        assert($user instanceof User);

        $task = $createFarmTask->handle($currentTeam, $user, $request->taskAttributes());

        Toast::success(__('Task scheduled.'))
            ->description($task->title)
            ->action(__('View task'), route('farm-tasks.index', ['current_team' => $currentTeam, 'task' => $task->id]))
            ->flash();

        return $this->redirectToCalendar($request, $currentTeam);
    }

    /**
     * Update a task status.
     */
    public function updateStatus(
        UpdateFarmTaskStatusRequest $request,
        Team $currentTeam,
        FarmTask $farmTask,
        UpdateFarmTaskStatus $updateFarmTaskStatus,
    ): RedirectResponse {
        $user = $request->user();
        assert($user instanceof User);
        assert($request->team()->is($currentTeam));
        assert($request->farmTask()->is($farmTask));

        $updateFarmTaskStatus->handle(
            team: $currentTeam,
            task: $farmTask,
            actor: $user,
            status: $request->status(),
            reason: $request->reason(),
        );

        Inertia::flash('toast', ['type' => 'success', 'message' => __('Task status updated.')]);

        return $this->redirectToCalendar($request, $currentTeam);
    }

    private function redirectToCalendar(Request $request, Team $team): RedirectResponse
    {
        $status = $request->query('calendar_status');
        $filters = [
            'farm' => filter_var($request->query('calendar_farm'), FILTER_VALIDATE_INT, ['options' => ['min_range' => 1]]),
            'status' => is_string($status) && ($status === 'overdue' || FarmTaskStatus::tryFrom($status) !== null) ? $status : null,
            'page' => filter_var($request->query('calendar_page'), FILTER_VALIDATE_INT, ['options' => ['min_range' => 2]]),
        ];

        return to_route('farm-tasks.index', ['current_team' => $team, ...array_filter($filters)]);
    }
}
