import {
    Form,
    Head,
    resetLayoutProps,
    router,
    setLayoutProps,
    usePage,
} from '@inertiajs/react';
import { FileText } from 'lucide-react';
import { useEffect, useMemo, useState } from 'react';
import { Heading } from '@/components/common/Heading';
import { InputError } from '@/components/common/InputError';
import { SummaryText } from '@/components/common/SummaryText';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Label } from '@/components/ui/label';
import { useQueuedPolling } from '@/hooks/useQueuedPolling';
import { useSummaryReviewText } from '@/hooks/useSummaryReviewText';
import { routes } from '@/routes';

type GuardrailReport = {
    passed: boolean;
    flags: string[];
    scores: Record<string, number>;
    checked_at: string;
};

type Summary = {
    id: number;
    status:
        'queued' | 'draft' | 'approved' | 'rejected' | 'failed' | 'published';
    type: string;
    publication_current: boolean;
    guardrail_report: GuardrailReport | null;
    source_snapshot:
        | {
              id: number;
              date: string;
              type: string;
              status: string;
              summary: string;
          }[]
        | null;
    generated_text: string | null;
    generated_html: string | null;
    final_html: string | null;
    final_text: string | null;
    created_at: string;
    agreement_label: string;
};

type Props = {
    summaries: Summary[];
    agreements: {
        id: number;
        label: string;
        farm_id: number;
        cycle_id: number | null;
    }[];
    farms: {
        id: number;
        label: string;
        cycles: { id: number; label: string }[];
    }[];
    intakes: {
        id: number;
        farm_id: number | null;
        cycle_id: number | null;
        date: string | null;
    }[];
    aiSummariesEnabled?: boolean;
    canManage: boolean;
    canManageInvestors: boolean;
    canManageOperations: boolean;
};

const typeLabels: Record<string, string> = {
    investor_progress: 'Investor progress',
    weekly: 'Weekly summary',
    risk_decision: 'Risks and decisions',
    intake_cleanup: 'Intake cleanup',
};

const guardrailLabels: Record<string, string> = {
    contains_financial_promises: 'Financial promise',
    claims_approval_or_publication: 'Claims approval',
    contains_ungrounded_numbers: 'Ungrounded numbers',
    leaks_internal_notes: 'Internal notes exposed',
};

export default function AiSummariesIndex({
    summaries,
    agreements,
    farms,
    intakes,
    aiSummariesEnabled: aiSummariesEnabledProp,
    canManage,
    canManageInvestors,
    canManageOperations,
}: Props) {
    const page = usePage();
    const currentTeamSlug = page.props.currentTeam?.slug ?? '';
    const aiSummariesEnabled = aiSummariesEnabledProp !== false;

    const hasQueued = summaries.some((summary) => summary.status === 'queued');
    useQueuedPolling('summaries', hasQueued);

    const { texts: reviewTexts, setText: setReviewText } =
        useSummaryReviewText(summaries);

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
                    title: 'AI summaries',
                    href: currentTeamSlug
                        ? routes.aiSummaries.index(currentTeamSlug)
                        : '/',
                },
            ],
        });

        return () => resetLayoutProps();
    }, [currentTeamSlug]);

    const [summaryType, setSummaryType] = useState(
        canManageInvestors ? 'investor_progress' : 'weekly',
    );
    const [selectedFarm, setSelectedFarm] = useState('');
    const [selectedCycle, setSelectedCycle] = useState('');
    const [reviewProcessingId, setReviewProcessingId] = useState<number | null>(
        null,
    );
    const [reviewErrors, setReviewErrors] = useState<
        Record<number, Record<string, string>>
    >({});

    const selectedFarmDetails = useMemo(
        () => farms.find((farm) => farm.id === Number(selectedFarm)),
        [farms, selectedFarm],
    );

    const availableIntakes = useMemo(
        () =>
            intakes.filter(
                (item) =>
                    item.farm_id === Number(selectedFarm) &&
                    (selectedCycle === '' ||
                        item.cycle_id === Number(selectedCycle)),
            ),
        [intakes, selectedCycle, selectedFarm],
    );

    const submitReview = (summaryId: number, action: 'approve' | 'reject') => {
        if (!currentTeamSlug) {
            return;
        }

        setReviewProcessingId(summaryId);
        setReviewErrors((current) => {
            const next = { ...current };
            delete next[summaryId];

            return next;
        });

        router.patch(
            routes.aiSummaries.review(currentTeamSlug, summaryId),
            {
                action,
                final_text: reviewTexts[summaryId] ?? '',
            },
            {
                preserveScroll: true,
                onError: (errors) => {
                    setReviewErrors((current) => ({
                        ...current,
                        [summaryId]: errors,
                    }));
                },
                onFinish: () => {
                    setReviewProcessingId(null);
                },
            },
        );
    };

    return (
        <div className="flex flex-1 flex-col gap-8 p-4 md:p-6">
            <Head title="AI summaries" />

            <Heading
                title="AI summaries"
                description="Generate and review farm summaries"
            />

            {canManage && currentTeamSlug && aiSummariesEnabled ? (
                <section className="space-y-4 rounded-xl border border-[#d6e5dc] bg-card p-5 dark:border-border">
                    <Heading
                        variant="small"
                        title="Create a draft"
                        description="Selected records are sent to the configured AI provider and require review."
                    />
                    <Form
                        action={routes.aiSummaries.store(currentTeamSlug)}
                        method="post"
                        className="grid gap-4"
                    >
                        {({ errors, processing }) => (
                            <>
                                <div className="grid gap-2">
                                    <Label htmlFor="summary-type">
                                        Summary type
                                    </Label>
                                    <select
                                        id="summary-type"
                                        value={summaryType}
                                        onChange={(event) =>
                                            setSummaryType(event.target.value)
                                        }
                                        name="type"
                                        className="h-9 rounded-md border bg-background px-3 text-sm"
                                    >
                                        {canManageInvestors && (
                                            <option value="investor_progress">
                                                Investor progress
                                            </option>
                                        )}
                                        {canManageOperations && (
                                            <option value="weekly">
                                                Weekly summary
                                            </option>
                                        )}
                                        {canManageOperations && (
                                            <option value="risk_decision">
                                                Risks and decisions
                                            </option>
                                        )}
                                        {canManageOperations && (
                                            <option value="intake_cleanup">
                                                Intake cleanup
                                            </option>
                                        )}
                                    </select>
                                    <InputError message={errors.type} />

                                    {summaryType === 'investor_progress' ? (
                                        <>
                                            <Label htmlFor="summary-agreement">
                                                Investor agreement
                                            </Label>
                                            <select
                                                id="summary-agreement"
                                                name="agreement_id"
                                                className="h-9 rounded-md border bg-background px-3 text-sm"
                                                required
                                            >
                                                <option value="">
                                                    Select an agreement
                                                </option>
                                                {agreements.map((agreement) => (
                                                    <option
                                                        key={agreement.id}
                                                        value={agreement.id}
                                                    >
                                                        {agreement.label}
                                                    </option>
                                                ))}
                                            </select>
                                            <InputError
                                                message={errors.agreement_id}
                                            />
                                        </>
                                    ) : (
                                        <>
                                            <Label htmlFor="summary-farm">
                                                Farm
                                            </Label>
                                            <select
                                                id="summary-farm"
                                                value={selectedFarm}
                                                onChange={(event) => {
                                                    setSelectedFarm(
                                                        event.target.value,
                                                    );
                                                    setSelectedCycle('');
                                                }}
                                                name="farm_id"
                                                className="h-9 rounded-md border bg-background px-3 text-sm"
                                                required
                                            >
                                                <option value="">
                                                    Select a farm
                                                </option>
                                                {farms.map((farm) => (
                                                    <option
                                                        key={farm.id}
                                                        value={farm.id}
                                                    >
                                                        {farm.label}
                                                    </option>
                                                ))}
                                            </select>
                                            <InputError
                                                message={errors.farm_id}
                                            />

                                            <Label htmlFor="summary-cycle">
                                                Production cycle (optional)
                                            </Label>
                                            <select
                                                id="summary-cycle"
                                                value={selectedCycle}
                                                onChange={(event) =>
                                                    setSelectedCycle(
                                                        event.target.value,
                                                    )
                                                }
                                                name="production_cycle_id"
                                                className="h-9 rounded-md border bg-background px-3 text-sm"
                                            >
                                                <option value="">
                                                    All cycles
                                                </option>
                                                {(
                                                    selectedFarmDetails?.cycles ??
                                                    []
                                                ).map((cycle) => (
                                                    <option
                                                        key={cycle.id}
                                                        value={cycle.id}
                                                    >
                                                        {cycle.label}
                                                    </option>
                                                ))}
                                            </select>
                                            <InputError
                                                message={
                                                    errors.production_cycle_id
                                                }
                                            />
                                        </>
                                    )}
                                </div>

                                {summaryType === 'intake_cleanup' && (
                                    <div className="grid gap-2">
                                        <Label htmlFor="summary-intake">
                                            Pending intake
                                        </Label>
                                        <select
                                            id="summary-intake"
                                            name="whatsapp_intake_id"
                                            required
                                            className="h-9 rounded-md border bg-background px-3 text-sm"
                                        >
                                            <option value="">
                                                Select a pending intake
                                            </option>
                                            {availableIntakes.map((intake) => (
                                                <option
                                                    key={intake.id}
                                                    value={intake.id}
                                                >
                                                    Intake #{intake.id}
                                                    {intake.date
                                                        ? ` — ${intake.date}`
                                                        : ''}
                                                </option>
                                            ))}
                                        </select>
                                        <InputError
                                            message={errors.whatsapp_intake_id}
                                        />
                                        <Label htmlFor="summary-excerpt">
                                            Sanitized excerpt
                                        </Label>
                                        <p className="text-sm text-muted-foreground">
                                            This excerpt is sent to the
                                            configured AI provider. Remove
                                            names, bank details and other
                                            sensitive information before
                                            submitting.
                                        </p>
                                        <textarea
                                            id="summary-excerpt"
                                            name="input_text"
                                            required
                                            maxLength={5000}
                                            className="min-h-32 rounded-md border bg-background px-3 py-2 text-sm"
                                        />
                                        <InputError
                                            message={errors.input_text}
                                        />
                                    </div>
                                )}

                                <div className="flex items-end">
                                    <Button
                                        type="submit"
                                        disabled={
                                            processing ||
                                            (summaryType === 'investor_progress'
                                                ? agreements.length === 0
                                                : farms.length === 0)
                                        }
                                    >
                                        Generate draft
                                    </Button>
                                </div>
                            </>
                        )}
                    </Form>
                    {summaryType === 'investor_progress' &&
                        agreements.length === 0 && (
                            <p className="text-sm text-muted-foreground">
                                No eligible agreements are available.
                            </p>
                        )}
                </section>
            ) : canManage && currentTeamSlug ? (
                <section
                    data-test="ai-summaries-upgrade-notice"
                    className="space-y-2 rounded-xl border border-dashed p-5"
                >
                    <Heading
                        variant="small"
                        title="AI Summaries are available on the Investor / Pilot plan"
                        description="Upgrade your workspace plan to generate reviewed investor progress updates, weekly summaries, and intake cleanups."
                    />
                </section>
            ) : null}

            <section className="space-y-4">
                <div className="flex items-center gap-2">
                    <FileText className="size-4" />
                    <Heading
                        variant="small"
                        title="Summary drafts"
                        description="Review generated text before approving it for internal use."
                    />
                </div>

                {summaries.length > 0 ? (
                    <div className="space-y-4">
                        {summaries.map((summary) => {
                            const itemErrors = reviewErrors[summary.id] ?? {};
                            const isReviewing =
                                reviewProcessingId === summary.id;

                            return (
                                <article
                                    key={summary.id}
                                    className="space-y-4 rounded-lg border p-4 text-sm"
                                >
                                    <div className="flex flex-wrap items-start justify-between gap-3">
                                        <div>
                                            <h3 className="font-medium">
                                                {typeLabels[summary.type] ??
                                                    summary.type}{' '}
                                                · {summary.agreement_label}
                                            </h3>
                                            <p className="text-muted-foreground">
                                                {summary.created_at}
                                            </p>
                                        </div>
                                        <div className="flex flex-wrap items-center gap-1.5">
                                            {summary.guardrail_report &&
                                            !summary.guardrail_report.passed ? (
                                                <Badge variant="destructive">
                                                    Guardrail warning
                                                </Badge>
                                            ) : summary.guardrail_report
                                                  ?.passed ? (
                                                <Badge variant="outline">
                                                    Guardrails passed
                                                </Badge>
                                            ) : null}
                                            <Badge
                                                variant="secondary"
                                                className="capitalize"
                                            >
                                                {summary.status}
                                            </Badge>
                                        </div>
                                    </div>

                                    {summary.guardrail_report &&
                                        !summary.guardrail_report.passed && (
                                            <div className="flex flex-wrap items-center gap-2 rounded-md border border-amber-300 bg-amber-50 p-3 text-xs text-amber-900 dark:border-amber-800/60 dark:bg-amber-950/50 dark:text-amber-200">
                                                <span className="font-medium">
                                                    Review before approving:
                                                </span>
                                                {summary.guardrail_report.flags.map(
                                                    (flag) => (
                                                        <Badge
                                                            key={flag}
                                                            variant="outline"
                                                        >
                                                            {guardrailLabels[
                                                                flag
                                                            ] ?? flag}
                                                        </Badge>
                                                    ),
                                                )}
                                            </div>
                                        )}

                                    {summary.status === 'queued' ? (
                                        <p className="text-muted-foreground">
                                            Generation is queued.
                                        </p>
                                    ) : summary.status === 'failed' ? (
                                        <p className="text-muted-foreground">
                                            Generation failed. Create a new
                                            draft to try again.
                                        </p>
                                    ) : (
                                        <>
                                            {summary.generated_text && (
                                                <div className="space-y-2">
                                                    <h4 className="font-medium">
                                                        Generated draft
                                                    </h4>
                                                    <SummaryText
                                                        html={
                                                            summary.generated_html ??
                                                            ''
                                                        }
                                                    />
                                                </div>
                                            )}

                                            {summary.final_text &&
                                                (summary.status ===
                                                    'approved' ||
                                                    summary.status ===
                                                        'published') && (
                                                    <div className="space-y-2">
                                                        <h4 className="font-medium">
                                                            Reviewed text
                                                        </h4>
                                                        <SummaryText
                                                            html={
                                                                summary.final_html ??
                                                                ''
                                                            }
                                                        />
                                                    </div>
                                                )}

                                            {summary.type ===
                                                'investor_progress' &&
                                                summary.source_snapshot &&
                                                summary.source_snapshot.length >
                                                    0 && (
                                                    <details className="space-y-2">
                                                        <summary className="cursor-pointer font-medium">
                                                            Source activities
                                                            used
                                                        </summary>
                                                        <ul className="mt-2 space-y-2">
                                                            {summary.source_snapshot.map(
                                                                (source) => (
                                                                    <li
                                                                        key={
                                                                            source.id
                                                                        }
                                                                    >
                                                                        {
                                                                            source.date
                                                                        }{' '}
                                                                        ·{' '}
                                                                        {
                                                                            source.type
                                                                        }{' '}
                                                                        ·{' '}
                                                                        {
                                                                            source.status
                                                                        }{' '}
                                                                        —{' '}
                                                                        {
                                                                            source.summary
                                                                        }
                                                                    </li>
                                                                ),
                                                            )}
                                                        </ul>
                                                    </details>
                                                )}

                                            {canManage &&
                                                currentTeamSlug &&
                                                summary.type ===
                                                    'investor_progress' &&
                                                summary.status ===
                                                    'approved' && (
                                                    <Form
                                                        action={routes.aiSummaries.publish(
                                                            currentTeamSlug,
                                                            summary.id,
                                                        )}
                                                        method="patch"
                                                    >
                                                        {({
                                                            errors,
                                                            processing,
                                                        }) => (
                                                            <div className="space-y-2">
                                                                <Button
                                                                    type="submit"
                                                                    disabled={
                                                                        processing
                                                                    }
                                                                >
                                                                    Publish to
                                                                    investor
                                                                </Button>
                                                                <InputError
                                                                    message={
                                                                        errors.publication
                                                                    }
                                                                />
                                                            </div>
                                                        )}
                                                    </Form>
                                                )}

                                            {summary.status === 'published' &&
                                                !summary.publication_current && (
                                                    <p className="text-sm text-destructive">
                                                        Hidden from the investor
                                                        because the agreement or
                                                        source activities
                                                        changed. Withdraw and
                                                        generate a new draft.
                                                    </p>
                                                )}

                                            {canManage &&
                                                currentTeamSlug &&
                                                summary.status ===
                                                    'published' && (
                                                    <Form
                                                        action={routes.aiSummaries.withdraw(
                                                            currentTeamSlug,
                                                            summary.id,
                                                        )}
                                                        method="patch"
                                                    >
                                                        {({
                                                            errors,
                                                            processing,
                                                        }) => (
                                                            <div className="space-y-2">
                                                                <Button
                                                                    type="submit"
                                                                    variant="outline"
                                                                    disabled={
                                                                        processing
                                                                    }
                                                                >
                                                                    Withdraw
                                                                    from
                                                                    investor
                                                                </Button>
                                                                <InputError
                                                                    message={
                                                                        errors.publication
                                                                    }
                                                                />
                                                            </div>
                                                        )}
                                                    </Form>
                                                )}

                                            {canManage &&
                                                currentTeamSlug &&
                                                summary.status === 'draft' && (
                                                    <div className="grid gap-3">
                                                        <Label
                                                            htmlFor={`summary-final-${summary.id}`}
                                                        >
                                                            Reviewed text
                                                        </Label>
                                                        <textarea
                                                            id={`summary-final-${summary.id}`}
                                                            name="final_text"
                                                            value={
                                                                reviewTexts[
                                                                    summary.id
                                                                ] ?? ''
                                                            }
                                                            onChange={(event) =>
                                                                setReviewText(
                                                                    summary.id,
                                                                    event.target
                                                                        .value,
                                                                )
                                                            }
                                                            className="min-h-32 rounded-md border bg-background px-3 py-2 text-sm"
                                                        />
                                                        <InputError
                                                            message={
                                                                itemErrors.final_text
                                                            }
                                                        />
                                                        <InputError
                                                            message={
                                                                itemErrors.action
                                                            }
                                                        />
                                                        <div className="flex flex-wrap gap-2">
                                                            <Button
                                                                type="button"
                                                                disabled={
                                                                    isReviewing
                                                                }
                                                                onClick={() =>
                                                                    submitReview(
                                                                        summary.id,
                                                                        'approve',
                                                                    )
                                                                }
                                                            >
                                                                Approve
                                                            </Button>
                                                            <Button
                                                                type="button"
                                                                variant="outline"
                                                                disabled={
                                                                    isReviewing
                                                                }
                                                                onClick={() =>
                                                                    submitReview(
                                                                        summary.id,
                                                                        'reject',
                                                                    )
                                                                }
                                                            >
                                                                Reject
                                                            </Button>
                                                        </div>
                                                    </div>
                                                )}
                                        </>
                                    )}
                                </article>
                            );
                        })}
                    </div>
                ) : (
                    <p className="text-sm text-muted-foreground">
                        No summary drafts yet.
                    </p>
                )}
            </section>
        </div>
    );
}
