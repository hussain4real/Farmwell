<?php

namespace App\Actions\Notifications;

use App\Enums\ApprovalRequestStatus;
use App\Models\ApprovalRequest;
use App\Models\Team;

class NotifyApprovalParticipants
{
    public function __construct(private RecordWorkspaceNotification $notifications) {}

    public function investor(Team $team, ApprovalRequest $request, string $kind, string $eventKey): void
    {
        $this->notifications->handle($team, $request->investorAgreement->investor, $kind, $eventKey, $request->id);
    }

    public function decision(Team $team, ApprovalRequest $request): void
    {
        $kind = $request->status === ApprovalRequestStatus::ClarificationRequested
            ? 'approval.clarification'
            : 'approval.'.$request->status->value;
        $recipient = $request->requestedBy;
        if ($recipient === null || ! NotificationAccess::allows($team, $recipient, $kind, $request->id)) {
            $recipient = $team->owner();
        }

        if ($recipient !== null) {
            $this->notifications->handle($team, $recipient, $kind, $kind.':'.$request->id, $request->id);
        }
    }
}
