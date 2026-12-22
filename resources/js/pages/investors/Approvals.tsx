import {
    Form,
    Head,
    Link,
    resetLayoutProps,
    setLayoutProps,
    usePage,
} from '@inertiajs/react';
import {
    ArrowLeft,
    CheckCircle2,
    Clock,
    HelpCircle,
    Paperclip,
    ShieldCheck,
    XCircle,
} from 'lucide-react';
import { useEffect, useMemo, useState } from 'react';
import { CurrencyDisplay } from '@/components/common/CurrencyDisplay';
import { DateDisplay } from '@/components/common/DateDisplay';
import { EmptyState } from '@/components/common/EmptyState';
import { InputError } from '@/components/common/InputError';
import { MetricCard } from '@/components/common/MetricCard';
import { PageHero } from '@/components/common/PageHero';
import { StatusBadge } from '@/components/common/StatusBadge';
import type { StatusBadgeTone } from '@/components/common/StatusBadge';
import { ApprovalClarificationReplies } from '@/components/investors/ApprovalClarificationReplies';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { cn } from '@/lib/utils';
import { routes } from '@/routes';
import type {
    InvestorApprovalRequest,
    InvestorOptions,
    InvestorPermissions,
} from '@/types/investors';

type DecisionValue = 'approved' | 'rejected' | 'clarification_requested';

type Props = {
    permissions: InvestorPermissions;
    approvalRequests: InvestorApprovalRequest[];
    counts?: {
        total: number;
        pending: number;
        clarificationRequested: number;
        approved: number;
        rejected: number;
    };
    options: Pick<InvestorOptions, 'approvalRequestStatuses'>;
};

function isActionableStatus(status: string): boolean {
    return status === 'pending' || status === 'clarification_requested';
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
    const items: Array<{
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
        items.push({
            value: 'clarification_requested',
            label: 'Request clarification',
            icon: HelpCircle,
            activeClass:
                'border-cyan-600 bg-cyan-600 text-white dark:bg-cyan-600',
        });
    }

    items.push({
        value: 'rejected',
        label: 'Reject',
        icon: XCircle,
        activeClass: 'border-rose-600 bg-rose-600 text-white dark:bg-rose-600',
    });

    return items;
}

export default function InvestorsApprovals({
    permissions,
    approvalRequests,
    counts,
}: Props) {
    const page = usePage();
    const currentTeamSlug = page.props.currentTeam?.slug ?? '';

    useEffect(() => {
        setLayoutProps({
            breadcrumbs: [
                {
                    title: 'Dashboard',
                    href: currentTeamSlug
                        ? routes.dashboard(currentTeamSlug)
                        : '/',
                },
                {
                    title: 'Investors',
                    href: currentTeamSlug
                        ? routes.investors.index(currentTeamSlug)
                        : '/',
                },
                {
                    title: 'Approvals',
                    href: currentTeamSlug
                        ? routes.investors.approvals.index(currentTeamSlug)
                        : '/',
                },
            ],
        });

        return () => resetLayoutProps();
    }, [currentTeamSlug]);

    const linkedRequestId = useMemo(() => {
        if (typeof window === 'undefined') {
            return null;
        }

        const id = new URL(page.url, window.location.origin).searchParams.get(
            'request',
        );

        return id && approvalRequests.some((req) => String(req.id) === id)
            ? id
            : null;
    }, [approvalRequests, page.url]);

    const [filter, setFilter] = useState<
        'all' | 'pending' | 'clarification' | 'history'
    >('all');
    const [selectedDecisions, setSelectedDecisions] = useState<
        Record<number, DecisionValue | ''>
    >({});

    useEffect(() => {
        if (linkedRequestId && typeof document !== 'undefined') {
            document
                .getElementById(`approval-request-${linkedRequestId}`)
                ?.focus();
        }
    }, [linkedRequestId]);

    const summaryCounts = useMemo(
        () => ({
            total: counts?.total ?? approvalRequests.length,
            pending:
                counts?.pending ??
                approvalRequests.filter((r) => r.status === 'pending').length,
            clarificationRequested:
                counts?.clarificationRequested ??
                approvalRequests.filter(
                    (r) => r.status === 'clarification_requested',
                ).length,
            approved:
                counts?.approved ??
                approvalRequests.filter((r) => r.status === 'approved').length,
            rejected:
                counts?.rejected ??
                approvalRequests.filter((r) => r.status === 'rejected').length,
        }),
        [approvalRequests, counts],
    );

    const visibleRequests = useMemo(() => {
        if (filter === 'pending') {
            return approvalRequests.filter((r) => r.status === 'pending');
        }

        if (filter === 'clarification') {
            return approvalRequests.filter(
                (r) => r.status === 'clarification_requested',
            );
        }

        if (filter === 'history') {
            return approvalRequests.filter(
                (r) =>
                    r.status !== 'pending' &&
                    r.status !== 'clarification_requested',
            );
        }

        return approvalRequests;
    }, [approvalRequests, filter]);

    const canTeamDecide = (request: InvestorApprovalRequest): boolean =>
        Boolean(
            permissions.canManageApprovalRequests &&
            currentTeamSlug &&
            request.requestType !== 'funding_release' &&
            isActionableStatus(request.status),
        );

    return (
        <div className="mx-auto flex w-full max-w-7xl min-w-0 flex-1 flex-col gap-6 p-4 md:p-6 lg:p-8">
            <Head title="Investor Approvals" />

            <PageHero
                eyebrow="Investor Governance"
                title="Approvals Queue"
                description="Review pending investor decisions for funding releases, expenses, budget overruns, and plan changes."
                actions={
                    currentTeamSlug ? (
                        <Button
                            variant="secondary"
                            asChild
                            className="min-h-11 sm:min-h-9"
                        >
                            <Link
                                href={routes.investors.index(currentTeamSlug)}
                            >
                                <ArrowLeft
                                    className="size-4"
                                    aria-hidden="true"
                                />
                                Investors &amp; agreements
                            </Link>
                        </Button>
                    ) : undefined
                }
            />

            <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
                <MetricCard
                    label="Pending"
                    value={summaryCounts.pending}
                    subtext="Awaiting initial review"
                    tone="amber"
                    icon={Clock}
                />
                <MetricCard
                    label="Needs clarification"
                    value={summaryCounts.clarificationRequested}
                    subtext="Follow-up requested"
                    tone="cyan"
                    icon={HelpCircle}
                />
                <MetricCard
                    label="Approved"
                    value={summaryCounts.approved}
                    subtext="Published to investor portal"
                    tone="emerald"
                    icon={CheckCircle2}
                />
                <MetricCard
                    label="Rejected"
                    value={summaryCounts.rejected}
                    subtext="Withheld from portal"
                    tone="rose"
                    icon={XCircle}
                />
            </div>

            <section className="space-y-4">
                <div className="flex flex-wrap items-center justify-between gap-3">
                    <div className="flex items-center gap-2">
                        <ShieldCheck className="size-4 text-primary" />
                        <h2 className="text-base font-semibold">
                            Approval queue
                        </h2>
                    </div>

                    {approvalRequests.length > 0 && (
                        <div
                            role="group"
                            aria-label="Filter approval requests"
                            className="flex flex-wrap gap-1.5"
                        >
                            <Button
                                type="button"
                                size="sm"
                                variant={
                                    filter === 'all' ? 'default' : 'outline'
                                }
                                onClick={() => setFilter('all')}
                            >
                                All ({summaryCounts.total})
                            </Button>
                            <Button
                                type="button"
                                size="sm"
                                variant={
                                    filter === 'pending' ? 'default' : 'outline'
                                }
                                onClick={() => setFilter('pending')}
                            >
                                Pending ({summaryCounts.pending})
                            </Button>
                            <Button
                                type="button"
                                size="sm"
                                variant={
                                    filter === 'clarification'
                                        ? 'default'
                                        : 'outline'
                                }
                                onClick={() => setFilter('clarification')}
                            >
                                Needs clarification (
                                {summaryCounts.clarificationRequested})
                            </Button>
                            <Button
                                type="button"
                                size="sm"
                                variant={
                                    filter === 'history' ? 'default' : 'outline'
                                }
                                onClick={() => setFilter('history')}
                            >
                                History
                            </Button>
                        </div>
                    )}
                </div>

                {visibleRequests.length > 0 ? (
                    <div className="space-y-4">
                        {visibleRequests.map((request) => {
                            const selected =
                                selectedDecisions[request.id] ?? '';

                            return (
                                <article
                                    key={request.id}
                                    id={`approval-request-${request.id}`}
                                    tabIndex={-1}
                                    className="space-y-4 rounded-2xl border bg-card p-4 text-sm shadow-xs focus:outline-2 focus:outline-offset-2 focus:outline-ring sm:p-5"
                                >
                                    <div className="flex flex-wrap items-start justify-between gap-3">
                                        <div className="min-w-0 space-y-1">
                                            <div className="flex flex-wrap items-center gap-2">
                                                <h3 className="text-base font-semibold">
                                                    {request.requestTypeLabel} ·{' '}
                                                    {request.subjectLabel}
                                                </h3>
                                                <Badge variant="outline">
                                                    {request.triggerTypeLabel}
                                                </Badge>
                                                {request.aiRiskAssessment &&
                                                    request.aiRiskAssessment
                                                        .risk_level >= 1 && (
                                                        <Badge
                                                            variant={
                                                                request
                                                                    .aiRiskAssessment
                                                                    .risk_level >=
                                                                2
                                                                    ? 'destructive'
                                                                    : 'secondary'
                                                            }
                                                        >
                                                            Risk:{' '}
                                                            {
                                                                request
                                                                    .aiRiskAssessment
                                                                    .risk_label
                                                            }
                                                        </Badge>
                                                    )}
                                            </div>
                                            <p className="text-xs text-muted-foreground">
                                                {request.agreementTitle}
                                                {request.farmName
                                                    ? ` · ${request.farmName}`
                                                    : ''}{' '}
                                                · {request.investorName}
                                            </p>
                                        </div>
                                        <StatusBadge
                                            label={request.statusLabel}
                                            tone={statusTone(request.status)}
                                        />
                                    </div>

                                    {request.aiRiskAssessment &&
                                        request.aiRiskAssessment.flags.length >
                                            0 && (
                                            <div className="flex flex-wrap items-center gap-1.5 rounded-lg border border-amber-300/60 bg-amber-50/70 px-3 py-2 text-xs text-amber-900 dark:border-amber-800/60 dark:bg-amber-950/35 dark:text-amber-200">
                                                <span className="font-medium">
                                                    Risk signals:
                                                </span>
                                                {request.aiRiskAssessment.flags.map(
                                                    (flag) => (
                                                        <Badge
                                                            key={flag}
                                                            variant="outline"
                                                            className="border-amber-400/50 text-[11px]"
                                                        >
                                                            {flag.replaceAll(
                                                                '_',
                                                                ' ',
                                                            )}
                                                        </Badge>
                                                    ),
                                                )}
                                            </div>
                                        )}

                                    <dl className="grid grid-cols-2 gap-3 rounded-xl bg-muted/40 p-3 sm:grid-cols-4">
                                        <div>
                                            <dt className="text-xs text-muted-foreground">
                                                Requested
                                            </dt>
                                            <dd className="mt-0.5 font-semibold">
                                                <CurrencyDisplay
                                                    amount={
                                                        request.requestedAmount
                                                    }
                                                    currency={request.currency}
                                                />
                                            </dd>
                                        </div>
                                        <div>
                                            <dt className="text-xs text-muted-foreground">
                                                Approved amount
                                            </dt>
                                            <dd className="mt-0.5 font-semibold">
                                                {request.approvedAmount !==
                                                null ? (
                                                    <CurrencyDisplay
                                                        amount={
                                                            request.approvedAmount
                                                        }
                                                        currency={
                                                            request.currency
                                                        }
                                                    />
                                                ) : (
                                                    '—'
                                                )}
                                            </dd>
                                        </div>
                                        <div>
                                            <dt className="text-xs text-muted-foreground">
                                                Requested on
                                            </dt>
                                            <dd className="mt-0.5 font-medium">
                                                <DateDisplay
                                                    value={request.requestedAt}
                                                />
                                            </dd>
                                        </div>
                                        <div>
                                            <dt className="text-xs text-muted-foreground">
                                                Decided on
                                            </dt>
                                            <dd className="mt-0.5 font-medium">
                                                {request.decidedAt ? (
                                                    <DateDisplay
                                                        value={
                                                            request.decidedAt
                                                        }
                                                    />
                                                ) : (
                                                    'Pending decision'
                                                )}
                                            </dd>
                                        </div>
                                    </dl>

                                    {request.expectedOn && (
                                        <p className="text-muted-foreground">
                                            Expected on{' '}
                                            <DateDisplay
                                                value={request.expectedOn}
                                            />
                                        </p>
                                    )}
                                    {request.expenseDescription && (
                                        <p className="break-words">
                                            {request.expenseDescription}
                                        </p>
                                    )}
                                    {request.requesterComment && (
                                        <p className="break-words">
                                            <span className="text-xs font-medium text-muted-foreground">
                                                Requester note:{' '}
                                            </span>
                                            {request.requesterComment}
                                        </p>
                                    )}
                                    {request.decisionComment && (
                                        <p className="break-words text-muted-foreground">
                                            <span className="text-xs font-medium text-foreground">
                                                Decision note:{' '}
                                            </span>
                                            {request.decisionComment}
                                        </p>
                                    )}

                                    {request.milestoneEvidence.length > 0 && (
                                        <div className="flex flex-wrap gap-2">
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
                                                        {file.aiVerification && (
                                                            <span
                                                                className={cn(
                                                                    'rounded px-1.5 py-0.5 text-[10px] font-semibold',
                                                                    file
                                                                        .aiVerification
                                                                        .status ===
                                                                        'flagged'
                                                                        ? 'bg-rose-100 text-rose-800 dark:bg-rose-950 dark:text-rose-200'
                                                                        : file
                                                                                .aiVerification
                                                                                .status ===
                                                                            'needs_review'
                                                                          ? 'bg-amber-100 text-amber-800 dark:bg-amber-950 dark:text-amber-200'
                                                                          : 'bg-emerald-100 text-emerald-800 dark:bg-emerald-950 dark:text-emerald-200',
                                                                )}
                                                            >
                                                                {
                                                                    file
                                                                        .aiVerification
                                                                        .audit_readiness_label
                                                                }
                                                            </span>
                                                        )}
                                                    </a>
                                                ),
                                            )}
                                        </div>
                                    )}

                                    <ApprovalClarificationReplies
                                        replies={request.clarificationReplies}
                                    />

                                    {request.editableFundingPhaseId &&
                                        currentTeamSlug && (
                                            <div>
                                                <Button
                                                    variant="outline"
                                                    className="min-h-12"
                                                    asChild
                                                >
                                                    <Link
                                                        href={routes.finance.fundingPhases.index(
                                                            currentTeamSlug,
                                                            {
                                                                edit: request.editableFundingPhaseId,
                                                            },
                                                        )}
                                                    >
                                                        Edit funding request
                                                    </Link>
                                                </Button>
                                            </div>
                                        )}

                                    {request.canReplyToClarification &&
                                        currentTeamSlug && (
                                            <Form
                                                action={routes.investors.approvals.repliesStore(
                                                    currentTeamSlug,
                                                    request.id,
                                                )}
                                                method="post"
                                                options={{
                                                    preserveScroll: true,
                                                }}
                                                errorBag={`clarification-reply-${request.id}`}
                                                resetOnSuccess
                                                aria-labelledby={`clarification-reply-${request.id}-label`}
                                                className="grid gap-3 border-t pt-4"
                                            >
                                                {({ errors, processing }) => (
                                                    <>
                                                        <div className="grid gap-2">
                                                            <Label
                                                                id={`clarification-reply-${request.id}-label`}
                                                                htmlFor={`clarification-reply-${request.id}`}
                                                            >
                                                                Reply to
                                                                clarification
                                                            </Label>
                                                            <textarea
                                                                id={`clarification-reply-${request.id}`}
                                                                name="body"
                                                                required
                                                                maxLength={2000}
                                                                rows={3}
                                                                aria-invalid={Boolean(
                                                                    errors.body,
                                                                )}
                                                                aria-describedby={`clarification-reply-${request.id}-error`}
                                                                className="rounded-md border bg-background px-3 py-2 text-base"
                                                            />
                                                            <div
                                                                id={`clarification-reply-${request.id}-error`}
                                                                aria-live="polite"
                                                            >
                                                                <InputError
                                                                    message={
                                                                        errors.body
                                                                    }
                                                                />
                                                            </div>
                                                        </div>
                                                        <Button
                                                            type="submit"
                                                            className="min-h-12 justify-self-start"
                                                            disabled={
                                                                processing
                                                            }
                                                        >
                                                            Send reply
                                                        </Button>
                                                    </>
                                                )}
                                            </Form>
                                        )}

                                    {request.requestType ===
                                        'funding_release' &&
                                        isActionableStatus(request.status) && (
                                            <p className="rounded-lg border border-amber-200 bg-amber-50/70 px-3 py-2 text-xs font-medium text-amber-900 dark:border-amber-800/60 dark:bg-amber-950/40 dark:text-amber-200">
                                                Awaiting investor decision —
                                                funding release requests can
                                                only be approved or rejected by
                                                the investor.
                                            </p>
                                        )}

                                    {canTeamDecide(request) && (
                                        <Form
                                            action={routes.investors.approvals.decisionsStore(
                                                currentTeamSlug,
                                                request.id,
                                            )}
                                            method="post"
                                            className="space-y-4 border-t pt-4"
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
                                                            htmlFor={`decision-status-${request.id}`}
                                                        >
                                                            Decision
                                                        </Label>
                                                        <input
                                                            id={`decision-status-${request.id}`}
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
                                                                            'inline-flex min-h-10 items-center gap-1.5 rounded-lg border px-3 py-1.5 text-sm font-medium transition-colors',
                                                                            isActive
                                                                                ? option.activeClass
                                                                                : 'border-border bg-background text-foreground hover:bg-muted',
                                                                        )}
                                                                        onClick={() =>
                                                                            setSelectedDecisions(
                                                                                (
                                                                                    current,
                                                                                ) => ({
                                                                                    ...current,
                                                                                    [request.id]:
                                                                                        option.value,
                                                                                }),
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
                                                            message={
                                                                errors.status
                                                            }
                                                        />
                                                    </div>

                                                    <div className="grid gap-3 md:grid-cols-2">
                                                        <div className="grid gap-2">
                                                            <Label
                                                                htmlFor={`decision-amount-${request.id}`}
                                                            >
                                                                Approved amount
                                                                (
                                                                {
                                                                    request.currency
                                                                }
                                                                )
                                                            </Label>
                                                            <Input
                                                                id={`decision-amount-${request.id}`}
                                                                name="approved_amount"
                                                                defaultValue={
                                                                    request.requestedAmount
                                                                }
                                                                inputMode="decimal"
                                                            />
                                                            <InputError
                                                                message={
                                                                    errors.approved_amount
                                                                }
                                                            />
                                                        </div>
                                                        <div className="grid gap-2">
                                                            <Label
                                                                htmlFor={`decision-comment-${request.id}`}
                                                            >
                                                                Comment
                                                            </Label>
                                                            <Input
                                                                id={`decision-comment-${request.id}`}
                                                                name="decision_comment"
                                                                maxLength={2000}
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
                                                            className="min-h-10"
                                                        >
                                                            Submit decision
                                                        </Button>
                                                    </div>
                                                </>
                                            )}
                                        </Form>
                                    )}
                                </article>
                            );
                        })}
                    </div>
                ) : (
                    <EmptyState
                        icon={ShieldCheck}
                        title={
                            approvalRequests.length
                                ? 'No requests match this filter'
                                : 'No approval requests yet'
                        }
                        description={
                            approvalRequests.length
                                ? 'Switch filters to inspect other approval requests.'
                                : 'Triggered expenses, funding releases, and plan changes will appear here.'
                        }
                    />
                )}
            </section>
        </div>
    );
}
