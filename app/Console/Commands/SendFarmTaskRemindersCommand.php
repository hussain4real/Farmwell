<?php

namespace App\Console\Commands;

use App\Actions\Notifications\RecordWorkspaceNotification;
use App\Models\FarmTask;
use Illuminate\Console\Command;
use Illuminate\Support\Facades\DB;

class SendFarmTaskRemindersCommand extends Command
{
    protected $signature = 'farmwell:send-task-reminders';

    protected $description = 'Notify farm task assignees when their scheduled reminder is due';

    public function handle(RecordWorkspaceNotification $notifications): int
    {
        $due = FarmTask::query()->awaitingReminder()->where('reminder_at', '<=', now());

        do {
            $count = DB::transaction(function () use ($due, $notifications): int {
                $tasks = (clone $due)->orderBy('id')->limit(100)->lockForUpdate()->get();
                foreach ($tasks as $task) {
                    $recipient = $task->assigned_to_id === null ? $task->createdBy : $task->assignedTo;
                    if ($recipient !== null) {
                        $notifications->handle($task->team, $recipient, 'task.reminder', 'task.reminder:'.$task->id, $task->id);
                    }

                    $task->forceFill(['reminder_sent_at' => now()])->save();
                }

                return $tasks->count();
            });
        } while ($count === 100);

        return self::SUCCESS;
    }
}
