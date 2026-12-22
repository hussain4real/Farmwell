import { Form } from '@inertiajs/react';
import {
    CheckCircle2,
    ClipboardCheck,
    HelpCircle,
    Paperclip,
    XCircle,
} from 'lucide-react';
import { useMemo, useState } from 'react';
import { CurrencyDisplay } from '@/components/common/CurrencyDisplay';
import { DateDisplay } from '@/components/common/DateDisplay';
import { EmptyState } from '@/components/common/EmptyState';
import { Heading } from '@/components/common/Heading';
import { InputError } from '@/components/common/InputError';
import { StatusBadge } from '@/components/common/StatusBadge';
import type { StatusBadgeTone } from '@/components/common/StatusBadge';
import { ApprovalClarificationReplies } from '@/components/investors/ApprovalClarificationReplies';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { cn } from '@/lib/utils';
import { routes } from '@/routes';
import type { InvestorApprovalRequest } from '@/types/investors';

type DecisionValue = 'approved' | 'rejected' | 'clarification_requested';

export type InvestorPortalDecisionsProps = {
    requests: InvestorApprovalRequest[];
    currentTeamSlug: string;
    agreementId: number;
};

function isActionable(request: InvestorApprovalRequest): boolean {
    return (
        request.status === 'pending' ||
        request.status === 'clarification_requested'
    );
}

function statusTone(status: string): StatusBadgeTone {
    switch (status) {
        case 'approved': {
            return 'success';
        }

        case 'rejected': {
            return 'danger';
        }

        case 'clarification_requested': {
            return 'info';
        }

        default: {
            return 'warning';
        }
    }
}

function decisionOptionsFor(request: InvestorApprovalRequest) {
    const options: Array<{
        value: DecisionValue;
        label: string;
        icon: typeof CheckCircle2;
        activeClass: string;
    }> = [
        {
            value: 'approved',
            label: 'Approve',
            icon: CheckCircle2,
            activeClass:
                'border-emerald-600 bg-emerald-600 text-white dark:bg-emerald-600',
        },
    ];

    if (request.status === 'pending') {
        options.push({
            value: 'clarification_requested',
            label: 'Request clarification',
            icon: HelpCircle,
            activeClass:
                'border-cyan-600 bg-cyan-600 text-white dark:bg-cyan-600',
        });
    }

    options.push({
        value: 'rejected',
        label: 'Reject',
        icon: XCircle,
        activeClass: 'border-rose-600 bg-rose-600 text-white dark:bg-rose-600',
    });

    return options;
}

export function InvestorPortalDecisions({
    requests,
    currentTeamSlug,
}: InvestorPortalDecisionsProps) {
    const [filter, setFilter] = useState<'all' | 'pending' | 'history'>('all');
    const [selectedDecisions, setSelectedDecisions] = useState<
        Record<number, DecisionValue | ''>
    >({});

    const pendingRequests = useMemo(
        () => requests.filter((request) => isActionable(request)),
        [requests],
    );
    const historyRequests = useMemo(
        () => requests.filter((request) => !isActionable(request)),
        [requests],
    );
    const visibleRequests = useMemo(() => {
        if (filter === 'pending') {
            return pendingRequests;
        }

        if (filter === 'history') {
            return historyRequests;
        }

        return [...pendingRequests, ...historyRequests];
    }, [filter, historyRequests, pendingRequests]);

    const selectDecision = (requestId: number, value: DecisionValue) => {
        setSelectedDecisions((current) => ({ ...current, [requestId]: value }));
    };

    return (
        <section
            id="investor-decisions"
            tabIndex={-1}
            className="space-y-4 focus:outline-none"
        >
            <Heading
                variant="small"
                title="Approval requests"
                description="Investor decisions and clarification history"
            />

            {requests.length > 0 && (
                <div className="flex flex-wrap items-center justify-between gap-3">
                    <p className="text-sm text-muted-foreground" role="status">
                        {visibleRequests.length} of {requests.length} requests
                    </p>
                    <div
                        role="group"
                        aria-label="Filter approval requests"
                        className="flex flex-wrap gap-1.5"
                    >
                        <Button
                            type="button"
                            size="sm"
                            variant={filter === 'all' ? 'default' : 'outline'}
                            onClick={() => setFilter('all')}
                        >
                            All ({requests.length})
                        </Button>
                        <Button
                            type="button"
                            size="sm"
                            variant={
                                filter === 'pending' ? 'default' : 'outline'
                            }
                            onClick={() => setFilter('pending')}
                        >
                            Needs a decision ({pendingRequests.length})
                        </Button>
                        <Button
                            type="button"
                            size="sm"
                            variant={
                                filter === 'history' ? 'default' : 'outline'
                            }
                            onClick={() => setFilter('history')}
                        >
                            Decision history ({historyRequests.length})
                        </Button>
                    </div>
                </div>
            )}

            {visibleRequests.length > 0 ? (
                <div className="space-y-4">
                    {visibleRequests.map((request) => {
                        const selected = selectedDecisions[request.id] ?? '';

                        return (
                            <div
                                key={request.id}
                                id={`investor-request-${request.id}`}
                                tabIndex={-1}
                                className="scroll-mt-4 rounded-2xl border bg-card p-4 text-sm shadow-xs focus:outline-2 focus:outline-offset-2 focus:outline-ring sm:p-5"
                            >
                                <div className="flex flex-wrap items-start justify-between gap-3">
                                    <div className="min-w-0 space-y-1">
                                        <div className="flex flex-wrap items-center gap-2">
                                            <p className="text-base font-semibold">
                                                {request.requestTypeLabel}
                                            </p>
                                            <Badge variant="outline">
                                                {request.triggerTypeLabel}
                                            </Badge>
                                        </div>
                                        <p className="text-xs text-muted-foreground">
                                            Requested{' '}
                                            <DateDisplay
                                                value={request.requestedAt}
                                            />
                                        </p>
                                    </div>
                                    <StatusBadge
                                        label={request.statusLabel}
                                        tone={statusTone(request.status)}
                                    />
                                </div>

                                <div className="mt-3 flex flex-wrap items-baseline justify-between gap-2 rounded-xl bg-muted/40 px-3.5 py-2.5">
                                    <span className="font-medium">
                                        {request.subjectLabel}
                                    </span>
                                    <CurrencyDisplay
                                        amount={request.requestedAmount}
                                        currency={request.currency}
                                        className="text-base font-semibold"
                                    />
                                </div>

                                {request.expenseDescription && (
                                    <div className="mt-3">
                                        <p className="text-xs font-medium text-muted-foreground">
                                            Expense description
                                        </p>
                                        <p className="mt-1 break-words whitespace-pre-wrap">
                                            {request.expenseDescription}
                                        </p>
                                    </div>
                                )}

                                {request.requesterComment && (
                                    <div className="mt-3">
                                        <p className="text-xs font-medium text-muted-foreground">
                                            Requester’s comment
                                        </p>
                                        <p className="mt-1 break-words whitespace-pre-wrap">
                                            {request.requesterComment}
                                        </p>
                                    </div>
                                )}

                                {request.milestone && (
                                    <p className="mt-3 text-muted-foreground">
                                        <span className="font-medium text-foreground">
                                            Milestone:
                                        </span>{' '}
                                        {request.milestone}
                                    </p>
                                )}

                                {request.expectedOn && (
                                    <p className="mt-3 text-muted-foreground">
                                        Expected on{' '}
                                        <DateDisplay
                                            value={request.expectedOn}
                                        />
                                    </p>
                                )}

                                {request.milestoneEvidence.length > 0 && (
                                    <div className="mt-3">
                                        <p className="text-xs font-medium text-muted-foreground">
                                            Milestone evidence
                                        </p>
                                        <div className="mt-1.5 flex flex-wrap gap-2">
                                            {request.milestoneEvidence.map(
                                                (file) => (
                                                    <a
                                                        key={file.id}
                                                        href={file.downloadUrl}
                                                        className="inline-flex items-center gap-1.5 rounded-md border px-2.5 py-1 text-xs font-medium underline-offset-4 hover:bg-muted hover:underline"
                                                    >
                                                        <Paperclip
                                                            className="size-3.5"
                                                            aria-hidden="true"
                                                        />
                                                        {file.fileName}
                                                    </a>
                                                ),
                                            )}
                                        </div>
                                    </div>
                                )}

                                {(request.approvedAmount !== null ||
                                    request.decidedAt ||
                                    request.decisionComment) && (
                                    <div className="mt-3 space-y-1 border-t pt-3 text-xs text-muted-foreground">
                                        {request.approvedAmount !== null && (
                                            <p className="font-medium text-foreground">
                                                Approved amount:{' '}
                                                <CurrencyDisplay
                                                    amount={
                                                        request.approvedAmount
                                                    }
                                                    currency={request.currency}
                                                />
                                            </p>
                                        )}
                                        {request.decidedAt && (
                                            <p>
                                                Decision recorded{' '}
                                                <DateDisplay
                                                    value={request.decidedAt}
                                                />
                                            </p>
                                        )}
                                        {request.decisionComment && (
                                            <p className="text-sm break-words whitespace-pre-wrap text-foreground">
                                                {request.decisionComment}
                                            </p>
                                        )}
                                    </div>
                                )}

                                <ApprovalClarificationReplies
                                    replies={request.clarificationReplies}
                                    className="mt-3"
                                />

                                {isActionable(request) && currentTeamSlug && (
                                    <Form
                                        action={routes.investors.approvals.decisionsStore(
                                            currentTeamSlug,
                                            request.id,
                                        )}
                                        method="post"
                                        className="mt-4 space-y-4 border-t pt-4"
                                    >
                                        {({ errors, processing }) => (
                                            <>
                                                {request.reviewToken && (
                                                    <input
                                                        type="hidden"
                                                        name="review_token"
                                                        value={
                                                            request.reviewToken
                                                        }
                                                    />
                                                )}
                                                <div className="space-y-2">
                                                    <Label
                                                        htmlFor={`portal-decision-${request.id}`}
                                                    >
                                                        Choose a decision
                                                    </Label>
                                                    <input
                                                        id={`portal-decision-${request.id}`}
                                                        type="hidden"
                                                        name="status"
                                                        value={selected}
                                                    />
                                                    <div className="flex flex-wrap gap-2">
                                                        {decisionOptionsFor(
                                                            request,
                                                        ).map((option) => {
                                                            const Icon =
                                                                option.icon;
                                                            const isActive =
                                                                selected ===
                                                                option.value;

                                                            return (
                                                                <button
                                                                    key={
                                                                        option.value
                                                                    }
                                                                    type="button"
                                                                    aria-pressed={
                                                                        isActive
                                                                    }
                                                                    className={cn(
                                                                        'inline-flex min-h-11 items-center gap-1.5 rounded-lg border px-3.5 py-2 text-sm font-medium transition-colors sm:min-h-9',
                                                                        isActive
                                                                            ? option.activeClass
                                                                            : 'border-border bg-background text-foreground hover:bg-muted',
                                                                    )}
                                                                    onClick={() =>
                                                                        selectDecision(
                                                                            request.id,
                                                                            option.value,
                                                                        )
                                                                    }
                                                                >
                                                                    <Icon
                                                                        className="size-4"
                                                                        aria-hidden="true"
                                                                    />
                                                                    {
                                                                        option.label
                                                                    }
                                                                </button>
                                                            );
                                                        })}
                                                    </div>
                                                    <InputError
                                                        message={errors.status}
                                                    />
                                                </div>

                                                <div className="grid gap-3 sm:grid-cols-2">
                                                    {request.requestType ===
                                                        'funding_release' &&
                                                        selected ===
                                                            'approved' && (
                                                            <div className="grid gap-2">
                                                                <Label
                                                                    htmlFor={`portal-approved-amount-${request.id}`}
                                                                >
                                                                    Approved
                                                                    amount (
                                                                    {
                                                                        request.currency
                                                                    }
                                                                    )
                                                                </Label>
                                                                <Input
                                                                    id={`portal-approved-amount-${request.id}`}
                                                                    name="approved_amount"
                                                                    inputMode="decimal"
                                                                    placeholder={
                                                                        request.requestedAmount
                                                                    }
                                                                />
                                                                <p className="text-xs text-muted-foreground">
                                                                    Leave blank
                                                                    to approve
                                                                    the full
                                                                    requested
                                                                    amount.
                                                                </p>
                                                                <InputError
                                                                    message={
                                                                        errors.approved_amount
                                                                    }
                                                                />
                                                            </div>
                                                        )}

                                                    <div
                                                        className={cn(
                                                            'grid gap-2',
                                                            !(
                                                                request.requestType ===
                                                                    'funding_release' &&
                                                                selected ===
                                                                    'approved'
                                                            ) &&
                                                                'sm:col-span-2',
                                                        )}
                                                    >
                                                        <Label
                                                            htmlFor={`portal-decision-comment-${request.id}`}
                                                        >
                                                            Comment
                                                        </Label>
                                                        <Input
                                                            id={`portal-decision-comment-${request.id}`}
                                                            name="decision_comment"
                                                            maxLength={2000}
                                                            placeholder="Add context or conditions for the farm team"
                                                        />
                                                        <InputError
                                                            message={
                                                                errors.decision_comment
                                                            }
                                                        />
                                                    </div>
                                                </div>

                                                <div>
                                                    <Button
                                                        type="submit"
                                                        disabled={
                                                            processing ||
                                                            !selected
                                                        }
                                                        className="min-h-11 sm:min-h-9"
                                                    >
                                                        Save decision
                                                    </Button>
                                                </div>
                                            </>
                                        )}
                                    </Form>
                                )}
                            </div>
                        );
                    })}
                </div>
            ) : (
                <EmptyState
                    icon={ClipboardCheck}
                    title={
                        requests.length
                            ? 'No requests match this filter'
                            : 'No approval requests yet'
                    }
                    description={
                        requests.length
                            ? 'Switch filters to review other approval requests.'
                            : 'Funding release and expense approval requests will appear here.'
                    }
                />
            )}
        </section>
    );
}

export default InvestorPortalDecisions;
