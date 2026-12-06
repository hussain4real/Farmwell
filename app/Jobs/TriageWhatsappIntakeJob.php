<?php

namespace App\Jobs;

use App\Ai\Classifiers\TriageWhatsappIntake;
use App\Models\WhatsappIntake;
use Illuminate\Contracts\Queue\ShouldQueue;
use Illuminate\Foundation\Queue\Queueable;

class TriageWhatsappIntakeJob implements ShouldQueue
{
    use Queueable;

    public int $tries = 1;

    public int $timeout = 30;

    public function __construct(public int $whatsappIntakeId) {}

    public function handle(TriageWhatsappIntake $triage): void
    {
        $intake = WhatsappIntake::query()->find($this->whatsappIntakeId);
        if (! $intake instanceof WhatsappIntake) {
            return;
        }

        $triage->handle($intake);
    }
}
