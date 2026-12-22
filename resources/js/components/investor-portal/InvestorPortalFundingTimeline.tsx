import { Paperclip } from 'lucide-react';
import { CurrencyDisplay } from '@/components/common/CurrencyDisplay';
import { DateDisplay } from '@/components/common/DateDisplay';
import { Heading } from '@/components/common/Heading';
import { cn } from '@/lib/utils';
import type { InvestorFundingGroup } from '@/types/investors';

export type InvestorPortalFundingTimelineProps = {
    groups: InvestorFundingGroup[];
    className?: string;
};

export function InvestorPortalFundingTimeline({
    groups,
    className,
}: InvestorPortalFundingTimelineProps) {
    return (
        <section className={cn('space-y-5', className)}>
            <Heading variant="small" title="Funding timeline" />
            {!groups.length ? (
                <p className="rounded-xl border border-dashed p-4 text-sm text-muted-foreground">
                    No funding milestones have been shared for this agreement
                    yet.
                </p>
            ) : (
                groups.map((group) => (
                    <div
                        key={group.cycleId ?? 'unassigned'}
                        className="space-y-3"
                    >
                        <div>
                            <h3 className="text-base font-semibold">
                                {group.cycleName ??
                                    'No season or batch assigned'}
                            </h3>
                            {group.season &&
                                group.season !== group.cycleName && (
                                    <p className="text-sm text-muted-foreground">
                                        {group.season}
                                    </p>
                                )}
                        </div>
                        <ul className="space-y-3" role="list">
                            {group.milestones.map((milestone) => (
                                <li
                                    key={milestone.id}
                                    className="min-w-0 space-y-4 rounded-2xl border bg-card p-4 shadow-xs sm:p-5"
                                >
                                    <header>
                                        <h4 className="font-semibold break-words">
                                            {milestone.name}
                                        </h4>
                                        {milestone.milestone &&
                                            milestone.milestone !==
                                                milestone.name && (
                                                <p className="text-sm break-words text-muted-foreground">
                                                    {milestone.milestone}
                                                </p>
                                            )}
                                        {milestone.expectedOn && (
                                            <p className="mt-1 text-xs text-muted-foreground">
                                                Expected{' '}
                                                <DateDisplay
                                                    value={milestone.expectedOn}
                                                />
                                            </p>
                                        )}
                                    </header>
                                    {milestone.events.length ? (
                                        <ol
                                            role="list"
                                            className="space-y-4 border-s ps-4 text-sm"
                                        >
                                            {milestone.events.map((event) => (
                                                <li
                                                    key={event.id}
                                                    className="relative min-w-0"
                                                >
                                                    <span
                                                        aria-hidden="true"
                                                        className="absolute start-[-1.25rem] top-1.5 size-2 rounded-full bg-primary"
                                                    />
                                                    <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
                                                        <p className="font-medium">
                                                            {event.label}
                                                        </p>
                                                        {event.date && (
                                                            <DateDisplay
                                                                value={
                                                                    event.date
                                                                }
                                                                className="text-xs text-muted-foreground"
                                                            />
                                                        )}
                                                        {event.amount !==
                                                            null && (
                                                            <CurrencyDisplay
                                                                amount={
                                                                    event.amount
                                                                }
                                                                currency={
                                                                    event.currency
                                                                }
                                                                className="font-semibold"
                                                            />
                                                        )}
                                                    </div>
                                                    {event.detail && (
                                                        <p className="mt-1 break-words text-muted-foreground">
                                                            {event.detail}
                                                        </p>
                                                    )}
                                                    {event.files.length > 0 && (
                                                        <ul
                                                            role="list"
                                                            className="mt-2 flex flex-wrap gap-2"
                                                        >
                                                            {event.files.map(
                                                                (file) => (
                                                                    <li
                                                                        key={
                                                                            file.id
                                                                        }
                                                                        className="min-w-0"
                                                                    >
                                                                        <a
                                                                            href={
                                                                                file.downloadUrl
                                                                            }
                                                                            className="inline-flex min-h-9 items-center gap-1.5 rounded-md border px-2.5 py-1 text-xs font-medium break-all underline-offset-4 hover:bg-muted hover:underline"
                                                                        >
                                                                            <Paperclip
                                                                                className="size-3 shrink-0"
                                                                                aria-hidden="true"
                                                                            />
                                                                            {
                                                                                file.fileName
                                                                            }
                                                                        </a>
                                                                    </li>
                                                                ),
                                                            )}
                                                        </ul>
                                                    )}
                                                </li>
                                            ))}
                                        </ol>
                                    ) : (
                                        <p className="text-sm text-muted-foreground">
                                            No funding events recorded yet.
                                        </p>
                                    )}
                                </li>
                            ))}
                        </ul>
                    </div>
                ))
            )}
        </section>
    );
}

export default InvestorPortalFundingTimeline;
