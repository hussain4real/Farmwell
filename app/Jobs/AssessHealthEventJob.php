<?php

namespace App\Jobs;

use App\Ai\Classifiers\AssessHealthEvent;
use App\Models\HealthEvent;
use Illuminate\Contracts\Queue\ShouldQueue;
use Illuminate\Foundation\Queue\Queueable;

class AssessHealthEventJob implements ShouldQueue
{
    use Queueable;

    public int $tries = 1;

    public int $timeout = 30;

    public function __construct(public int $healthEventId) {}

    public function handle(AssessHealthEvent $assessor): void
    {
        $event = HealthEvent::query()->find($this->healthEventId);
        if (! $event instanceof HealthEvent) {
            return;
        }

        $assessor->handle($event);
    }
}
