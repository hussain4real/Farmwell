<?php

namespace App\Http\Controllers\Investors;

use App\Actions\Investors\FindInvestorCommentSubject;
use App\Actions\Investors\RecordInvestorComment;
use App\Actions\Investors\ReplyToClarification;
use App\Enums\ApprovalRequestStatus;
use App\Http\Controllers\Controller;
use App\Http\Requests\Investors\ReplyToClarificationRequest;
use App\Http\Requests\Investors\StoreInvestorCommentRequest;
use App\Models\ApprovalRequest;
use App\Models\InvestorAgreement;
use App\Models\Team;
use App\Models\User;
use Illuminate\Http\RedirectResponse;
use Inertia\Inertia;

class InvestorCommentController extends Controller
{
    public function store(
        StoreInvestorCommentRequest $request,
        Team $currentTeam,
        InvestorAgreement $investorAgreement,
        FindInvestorCommentSubject $findSubject,
        RecordInvestorComment $recordInvestorComment,
        ReplyToClarification $reply,
    ): RedirectResponse {
        $user = $request->user();
        assert($user instanceof User);

        $validated = $request->validated();
        $subject = $findSubject->handle(
            team: $currentTeam,
            agreement: $investorAgreement,
            user: $user,
            subjectType: is_string($validated['subject_type'] ?? null) ? $validated['subject_type'] : null,
            subjectId: isset($validated['subject_id']) ? (int) $validated['subject_id'] : null,
        );

        $body = (string) $validated['body'];
        if ($subject instanceof ApprovalRequest && $subject->status === ApprovalRequestStatus::ClarificationRequested
            && $investorAgreement->investor_id !== $user->id && ReplyToClarification::canReply($user, $currentTeam)) {
            $reply->handle($currentTeam, $user, $subject->id, $body);
        } else {
            $recordInvestorComment->handle($currentTeam, $investorAgreement, $user, $body, $subject);
        }

        Inertia::flash('toast', ['type' => 'success', 'message' => __('Comment recorded.')]);

        return back();
    }

    public function reply(ReplyToClarificationRequest $request, Team $currentTeam, ApprovalRequest $approvalRequest, ReplyToClarification $reply): RedirectResponse
    {
        $reply->handle($currentTeam, $request->user(), $approvalRequest->id, $request->validated('body'));

        Inertia::flash('toast', ['type' => 'success', 'message' => __('Clarification reply sent.')]);

        return back();
    }
}
