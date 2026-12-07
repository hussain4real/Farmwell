<?php

namespace App\Listeners;

use App\Ai\Exceptions\SafeToolException;
use Illuminate\Support\Facades\Log;
use Laravel\Ai\Events\ToolFailed;

class LogFailedAiTool
{
    public function handle(ToolFailed $event): void
    {
        $original = $event->exception instanceof SafeToolException && $event->exception->getPrevious() !== null
            ? $event->exception->getPrevious()
            : $event->exception;

        Log::warning('AI tool execution failed.', [
            'agent' => $event->agent::class,
            'tool' => $event->tool::class,
            'exception' => $original::class,
            'duration_ms' => round($event->time, 1),
            'invocation_id' => $event->invocationId,
            'tool_invocation_id' => $event->toolInvocationId,
            'argument_keys' => array_values(array_map(strval(...), array_keys($event->arguments))),
        ]);
    }
}
