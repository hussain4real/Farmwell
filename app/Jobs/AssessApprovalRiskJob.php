<?php

namespace App\Jobs;

use App\Ai\Classifiers\AssessApprovalRisk;
use App\Models\ApprovalRequest;
use Illuminate\Contracts\Queue\ShouldQueue;
use Illuminate\Foundation\Queue\Queueable;

class AssessApprovalRiskJob implements ShouldQueue
{
    use Queueable;

    public int $tries = 1;

    public int $timeout = 30;

    public function __construct(public int $approvalRequestId) {}

    public function handle(AssessApprovalRisk $assessor): void
    {
        $approvalRequest = ApprovalRequest::query()->find($this->approvalRequestId);
        if (! $approvalRequest instanceof ApprovalRequest) {
            return;
        }

        $assessor->handle($approvalRequest);
    }
}
