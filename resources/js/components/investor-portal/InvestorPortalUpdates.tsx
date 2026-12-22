import { useMemo, useState } from 'react';
import { DateDisplay } from '@/components/common/DateDisplay';
import { EvidenceGallery } from '@/components/common/EvidenceGallery';
import { Heading } from '@/components/common/Heading';
import { SummaryText } from '@/components/common/SummaryText';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { cn } from '@/lib/utils';
import type {
    InvestorActivityEvidence,
    InvestorPortalAgreement,
} from '@/types/investors';

type UpdateKind = 'summary' | 'activity' | 'task' | 'plan';

type UpdateItem = {
    id: string;
    kind: UpdateKind;
    title: string;
    date: string | null;
    detail?: string | null;
    html?: string;
    evidence?: InvestorActivityEvidence[];
};

const labels: Record<UpdateKind, string> = {
    summary: 'Reviewed summary',
    activity: 'Field activity',
    task: 'Task',
    plan: 'Plan change',
};

export type InvestorPortalUpdatesProps = {
    agreement: InvestorPortalAgreement;
};

export function InvestorPortalUpdates({
    agreement,
}: InvestorPortalUpdatesProps) {
    const [filter, setFilter] = useState<'all' | UpdateKind>('all');

    const updates = useMemo<UpdateItem[]>(() => {
        const items: UpdateItem[] = [
            ...agreement.aiSummaries.map((summary): UpdateItem => ({
                id: `summary-${summary.id}`,
                kind: 'summary',
                title: 'Reviewed progress summary',
                date: summary.publishedAt,
                html: summary.html,
            })),
            ...agreement.activities.map((activity): UpdateItem => ({
                id: `activity-${activity.id}`,
                kind: 'activity',
                title: activity.activityType,
                date: activity.activityDate,
                detail: activity.summary,
                evidence: activity.evidence,
            })),
            ...agreement.tasks.map((task): UpdateItem => ({
                id: `task-${task.id}`,
                kind: 'task',
                title: task.title,
                date: task.dueOn,
                detail: task.status.replaceAll('_', ' '),
            })),
            ...agreement.planChanges.map((change): UpdateItem => ({
                id: `plan-${change.id}`,
                kind: 'plan',
                title: change.changeType.replaceAll('_', ' '),
                date: change.createdAt,
                detail: change.summary ?? change.impact,
            })),
        ];

        return items.sort((first, second) =>
            (second.date ?? '').localeCompare(first.date ?? ''),
        );
    }, [agreement]);

    const visibleUpdates = useMemo(
        () =>
            filter === 'all'
                ? updates
                : updates.filter((update) => update.kind === filter),
        [filter, updates],
    );

    return (
        <section className="space-y-5">
            <div className="flex flex-wrap items-start justify-between gap-4">
                <Heading
                    variant="small"
                    title="Farm updates"
                    description="Field activity, tasks and progress shared with you."
                />
                {updates.length > 0 && (
                    <div
                        role="group"
                        aria-label="Filter updates"
                        className="flex flex-wrap gap-1.5"
                    >
                        <Button
                            type="button"
                            size="sm"
                            variant={filter === 'all' ? 'default' : 'outline'}
                            onClick={() => setFilter('all')}
                        >
                            All ({updates.length})
                        </Button>
                        {(
                            Object.entries(labels) as Array<
                                [UpdateKind, string]
                            >
                        ).map(([kind, label]) => (
                            <Button
                                key={kind}
                                type="button"
                                size="sm"
                                variant={
                                    filter === kind ? 'default' : 'outline'
                                }
                                onClick={() => setFilter(kind)}
                            >
                                {label}
                            </Button>
                        ))}
                    </div>
                )}
            </div>

            {visibleUpdates.length > 0 ? (
                <ol className="ms-2 space-y-6 border-s border-border ps-5 sm:ps-7">
                    {visibleUpdates.map((update) => (
                        <li
                            key={update.id}
                            className="relative min-w-0 rounded-2xl border bg-card p-4 shadow-xs"
                        >
                            <span
                                aria-hidden="true"
                                className="absolute start-[-1.55rem] top-5 size-2.5 rounded-full bg-[#34775c] ring-4 ring-background sm:start-[-2.05rem] dark:bg-emerald-400"
                            />
                            <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted-foreground">
                                <Badge variant="outline">
                                    {labels[update.kind]}
                                </Badge>
                                {update.date && (
                                    <span>
                                        {update.kind === 'task' ? 'Due ' : ''}
                                        <DateDisplay value={update.date} />
                                    </span>
                                )}
                            </div>
                            <h3 className="mt-2 font-semibold break-words">
                                {update.title}
                            </h3>
                            {update.html ? (
                                <div className="mt-2 text-sm">
                                    <SummaryText html={update.html} />
                                </div>
                            ) : update.detail ? (
                                <p
                                    className={cn(
                                        'mt-1 text-sm break-words whitespace-pre-wrap text-muted-foreground',
                                        update.kind === 'task' && 'capitalize',
                                    )}
                                >
                                    {update.detail}
                                </p>
                            ) : null}
                            {update.evidence && update.evidence.length > 0 && (
                                <div className="mt-3">
                                    <EvidenceGallery
                                        items={update.evidence}
                                        dialogTitle="Farm update photos"
                                    />
                                </div>
                            )}
                        </li>
                    ))}
                </ol>
            ) : (
                <p
                    role="status"
                    className="rounded-xl border border-dashed p-5 text-sm text-muted-foreground"
                >
                    {updates.length
                        ? 'No updates match this filter.'
                        : 'No farm updates have been shared for this agreement yet.'}
                </p>
            )}
        </section>
    );
}

export default InvestorPortalUpdates;
