import { Head, Link, setLayoutProps, useForm, usePage } from '@inertiajs/react';
import {
    ArrowLeft,
    ChevronLeft,
    ChevronRight,
    FileSpreadsheet,
} from 'lucide-react';
import type { FormEvent } from 'react';
import { useEffect } from 'react';
import {
    DateDisplay,
    EmptyState,
    Heading,
    InputError,
    Pagination,
    ReportDownload,
    StatusBadge,
} from '@/components/common';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Spinner } from '@/components/ui/spinner';
import { useQueuedPolling } from '@/hooks/useQueuedPolling';
import { routes } from '@/routes';
import type { PaginationLink } from '@/types';
import { isReportPending } from '@/types/report';
import type { ReportGeneration } from '@/types/report';

type ExportItem = ReportGeneration & {
    id: number;
    period_start: string;
    period_end: string;
    created_at: string;
};

type Props = {
    budget: {
        id: number;
        name: string;
        currency: string;
        start: string | null;
        end: string | null;
    };
    exports: {
        data: ExportItem[];
        current_page?: number;
        per_page?: number;
        total?: number;
        last_page?: number;
        from?: number | null;
        to?: number | null;
        prev_page_url?: string | null;
        next_page_url?: string | null;
        links?: PaginationLink[];
    };
};

function reportStatusTone(status: ReportGeneration['status']) {
    if (status === 'ready') {
        return 'success' as const;
    }

    if (status === 'failed') {
        return 'danger' as const;
    }

    return 'warning' as const;
}

export default function BudgetExports({ budget, exports }: Props) {
    const { props: shared } = usePage();
    const currentTeamSlug = shared.currentTeam?.slug ?? '';
    const hasQueued = exports.data.some((item) => isReportPending(item.status));

    useQueuedPolling('exports', hasQueued);

    useEffect(() => {
        if (!currentTeamSlug) {
            return;
        }

        setLayoutProps({
            breadcrumbs: [
                {
                    title: 'Dashboard',
                    href: routes.dashboard(currentTeamSlug),
                },
                {
                    title: 'Finance',
                    href: routes.finance.index(currentTeamSlug),
                },
                {
                    title: 'Budgets',
                    href: routes.finance.budgets.index(currentTeamSlug),
                },
                {
                    title: 'Variance Exports',
                    href: routes.finance.budgetExports.index(
                        currentTeamSlug,
                        budget.id,
                    ),
                },
            ],
        });
    }, [currentTeamSlug, budget.id]);

    const { data, setData, post, processing, errors } = useForm({
        period_start: budget.start ?? '',
        period_end: budget.end ?? '',
    });

    const handleSubmit = (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();

        if (!currentTeamSlug) {
            return;
        }

        post(routes.finance.budgetExports.store(currentTeamSlug, budget.id), {
            preserveScroll: true,
        });
    };

    const currentPage = exports.current_page ?? 1;
    const lastPage = exports.last_page ?? 1;
    const hasFullLinks = Boolean(exports.links && exports.links.length > 0);
    const prevHref =
        exports.prev_page_url ??
        (currentTeamSlug && currentPage > 1
            ? routes.finance.budgetExports.index(currentTeamSlug, budget.id, {
                  page: currentPage - 1,
              })
            : null);
    const nextHref =
        exports.next_page_url ??
        (currentTeamSlug && currentPage < lastPage
            ? routes.finance.budgetExports.index(currentTeamSlug, budget.id, {
                  page: currentPage + 1,
              })
            : null);

    return (
        <main className="mx-auto w-full max-w-4xl space-y-8 p-4 md:p-8">
            <Head title="Budget variance exports" />

            {currentTeamSlug && (
                <Link
                    href={routes.finance.budgets.index(currentTeamSlug)}
                    className="inline-flex items-center gap-1.5 text-sm text-muted-foreground hover:text-foreground hover:underline"
                >
                    <ArrowLeft className="size-4" />
                    Back to budgets
                </Link>
            )}

            <Heading
                title="Budget variance exports"
                description={budget.name}
            />

            <section className="space-y-4 rounded-2xl border bg-card p-5 shadow-xs">
                <div className="space-y-1">
                    <h2 className="font-semibold">Create a workbook</h2>
                    <p className="text-sm text-muted-foreground">
                        Compare the full budget with expenses recorded in the
                        selected period, in {budget.currency}. Includes draft,
                        submitted, approved and reconciled expenses. Each
                        workbook can include up to 1,000 expenses.
                    </p>
                </div>

                <form
                    onSubmit={handleSubmit}
                    className="flex flex-wrap items-start gap-4"
                >
                    <div className="grid gap-1.5">
                        <Label htmlFor="period_start">From</Label>
                        <Input
                            id="period_start"
                            name="period_start"
                            type="date"
                            value={data.period_start}
                            onChange={(event) =>
                                setData('period_start', event.target.value)
                            }
                            required
                        />
                        <InputError message={errors.period_start} />
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="period_end">Through</Label>
                        <Input
                            id="period_end"
                            name="period_end"
                            type="date"
                            value={data.period_end}
                            onChange={(event) =>
                                setData('period_end', event.target.value)
                            }
                            required
                        />
                        <InputError message={errors.period_end} />
                    </div>
                    <Button
                        type="submit"
                        disabled={processing || !currentTeamSlug}
                        className="self-end"
                    >
                        {processing && <Spinner />}
                        Generate workbook
                    </Button>
                </form>
            </section>

            <section className="space-y-3">
                <div className="flex items-center justify-between gap-2">
                    <h2 className="font-semibold">Saved exports</h2>
                    {hasQueued && (
                        <StatusBadge label="Updating…" tone="warning" />
                    )}
                </div>

                {exports.data.length === 0 ? (
                    <EmptyState
                        title="No exports yet"
                        description="Workbooks you generate will appear here for download."
                        icon={FileSpreadsheet}
                    />
                ) : (
                    <div className="space-y-3">
                        {exports.data.map((item) => (
                            <article
                                key={item.id}
                                className="flex flex-wrap items-center justify-between gap-3 rounded-xl border bg-card p-4 shadow-xs"
                            >
                                <div className="space-y-1">
                                    <div className="flex flex-wrap items-center gap-2">
                                        <p className="font-medium">
                                            <DateDisplay
                                                value={item.period_start}
                                            />{' '}
                                            through{' '}
                                            <DateDisplay
                                                value={item.period_end}
                                            />
                                        </p>
                                        <StatusBadge
                                            label={item.status}
                                            tone={reportStatusTone(item.status)}
                                        />
                                    </div>
                                    <p className="text-xs text-muted-foreground">
                                        Export #{item.id}
                                        {item.created_at && (
                                            <>
                                                {' · '}
                                                <DateDisplay
                                                    value={item.created_at}
                                                    withTime
                                                />
                                            </>
                                        )}
                                    </p>
                                </div>
                                {currentTeamSlug && (
                                    <ReportDownload
                                        report={item}
                                        href={routes.finance.budgetExports.download(
                                            currentTeamSlug,
                                            budget.id,
                                            item.id,
                                        )}
                                        format="XLSX"
                                    />
                                )}
                            </article>
                        ))}
                    </div>
                )}

                {hasFullLinks ? (
                    <Pagination
                        paginator={{
                            current_page: currentPage,
                            last_page: lastPage,
                            total: exports.total ?? exports.data.length,
                            from: exports.from,
                            to: exports.to,
                            links: exports.links ?? [],
                        }}
                    />
                ) : (
                    (prevHref || nextHref) && (
                        <nav
                            aria-label="Export pages"
                            className="flex items-center justify-between gap-4 pt-2"
                        >
                            <p className="text-xs text-muted-foreground tabular-nums">
                                Page {currentPage} of {lastPage}
                            </p>
                            <div className="flex items-center gap-2">
                                {prevHref && (
                                    <Button variant="outline" size="sm" asChild>
                                        <Link href={prevHref}>
                                            <ChevronLeft className="size-4" />
                                            Previous
                                        </Link>
                                    </Button>
                                )}
                                {nextHref && (
                                    <Button variant="outline" size="sm" asChild>
                                        <Link href={nextHref}>
                                            Next
                                            <ChevronRight className="size-4" />
                                        </Link>
                                    </Button>
                                )}
                            </div>
                        </nav>
                    )
                )}
            </section>
        </main>
    );
}
