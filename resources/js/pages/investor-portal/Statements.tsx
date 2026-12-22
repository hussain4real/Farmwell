import {
    Form,
    Head,
    Link,
    resetLayoutProps,
    setLayoutProps,
    usePage,
} from '@inertiajs/react';
import { ArrowLeft, CalendarRange, FileSpreadsheet } from 'lucide-react';
import { useEffect, useMemo, useState } from 'react';
import { DateDisplay } from '@/components/common/DateDisplay';
import { EmptyState } from '@/components/common/EmptyState';
import { InputError } from '@/components/common/InputError';
import { PageHero } from '@/components/common/PageHero';
import { Pagination } from '@/components/common/Pagination';
import { ReportDownload } from '@/components/common/ReportDownload';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { useQueuedPolling } from '@/hooks/useQueuedPolling';
import { routes } from '@/routes';
import { isReportPending } from '@/types/report';
import type { ReportGeneration } from '@/types/report';
import type { Paginator } from '@/types/ui';

type StatementRow = ReportGeneration & {
    id: number;
    period_start: string;
    period_end: string;
    created_at: string;
};

type Props = {
    agreement: {
        id: number;
        title: string;
        currency: string;
        farmName?: string;
        productionCycleName?: string | null;
        startsOn?: string | null;
        endsOn?: string | null;
    };
    statements: Paginator<StatementRow>;
};

function toIsoDate(date: Date): string {
    return date.toISOString().slice(0, 10);
}

export default function InvestorPortalStatements({
    agreement,
    statements,
}: Props) {
    const page = usePage();
    const slug = page.props.currentTeam?.slug ?? '';

    const hasQueued = statements.data.some((item) =>
        isReportPending(item.status),
    );
    useQueuedPolling('statements', hasQueued);

    useEffect(() => {
        setLayoutProps({
            breadcrumbs: [
                {
                    title: 'Investor Portal',
                    href: slug ? routes.investorPortal.index(slug) : '/',
                },
                {
                    title: 'Investor Statements',
                    href: '',
                },
            ],
        });

        return () => resetLayoutProps();
    }, [slug]);

    const heroDescription = useMemo(() => {
        const { title, farmName, productionCycleName } = agreement;
        const parts = [title];

        if (farmName && !title.toLowerCase().includes(farmName.toLowerCase())) {
            parts.push(farmName);
        }

        if (productionCycleName) {
            parts.push(productionCycleName);
        }

        return parts.join(' · ');
    }, [agreement]);

    const [periodStart, setPeriodStart] = useState(() => {
        const now = new Date();

        return toIsoDate(
            new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth(), 1)),
        );
    });
    const [periodEnd, setPeriodEnd] = useState(() => toIsoDate(new Date()));

    const applyPreset = (
        preset: 'this_month' | 'last_month' | 'last_90' | 'agreement',
    ) => {
        const today = new Date();

        if (preset === 'this_month') {
            setPeriodStart(
                toIsoDate(
                    new Date(
                        Date.UTC(
                            today.getUTCFullYear(),
                            today.getUTCMonth(),
                            1,
                        ),
                    ),
                ),
            );
            setPeriodEnd(toIsoDate(today));

            return;
        }

        if (preset === 'last_month') {
            const start = new Date(
                Date.UTC(today.getUTCFullYear(), today.getUTCMonth() - 1, 1),
            );
            const end = new Date(
                Date.UTC(today.getUTCFullYear(), today.getUTCMonth(), 0),
            );
            setPeriodStart(toIsoDate(start));
            setPeriodEnd(toIsoDate(end));

            return;
        }

        if (preset === 'last_90') {
            const start = new Date(today);
            start.setUTCDate(start.getUTCDate() - 89);
            setPeriodStart(toIsoDate(start));
            setPeriodEnd(toIsoDate(today));

            return;
        }

        if (agreement.startsOn) {
            setPeriodStart(agreement.startsOn);
            setPeriodEnd(agreement.endsOn ?? toIsoDate(today));
        }
    };

    return (
        <div className="mx-auto flex w-full max-w-4xl flex-col gap-6 p-4 pb-24 md:p-8">
            <Head title="Investor statements" />

            <PageHero
                eyebrow="Investor Reporting"
                title="Investor statements"
                description={heroDescription}
                actions={
                    slug ? (
                        <Button
                            variant="secondary"
                            asChild
                            className="min-h-11 sm:min-h-9"
                        >
                            <Link
                                href={routes.investorPortal.index(slug, {
                                    agreement: agreement.id,
                                })}
                            >
                                <ArrowLeft
                                    className="size-4"
                                    aria-hidden="true"
                                />
                                Back to investor portal
                            </Link>
                        </Button>
                    ) : undefined
                }
            />

            <section className="space-y-4 rounded-2xl border bg-card p-5 shadow-xs">
                <div className="space-y-1">
                    <h2 className="text-base font-semibold">
                        Create a statement
                    </h2>
                    <p className="text-sm text-muted-foreground">
                        Select a period to report approved funding, expenses,
                        harvests and returns for this agreement in{' '}
                        {agreement.currency}.
                    </p>
                </div>

                <div className="flex flex-wrap items-center gap-2">
                    <span className="inline-flex items-center gap-1.5 text-xs font-medium text-muted-foreground">
                        <CalendarRange
                            className="size-3.5"
                            aria-hidden="true"
                        />
                        Quick range:
                    </span>
                    <Button
                        type="button"
                        variant="outline"
                        size="sm"
                        onClick={() => applyPreset('this_month')}
                    >
                        This month
                    </Button>
                    <Button
                        type="button"
                        variant="outline"
                        size="sm"
                        onClick={() => applyPreset('last_month')}
                    >
                        Last month
                    </Button>
                    <Button
                        type="button"
                        variant="outline"
                        size="sm"
                        onClick={() => applyPreset('last_90')}
                    >
                        Last 90 days
                    </Button>
                    {agreement.startsOn && (
                        <Button
                            type="button"
                            variant="outline"
                            size="sm"
                            onClick={() => applyPreset('agreement')}
                        >
                            Agreement period
                        </Button>
                    )}
                </div>

                <Form
                    action={routes.investorStatements.store(slug, agreement.id)}
                    method="post"
                    className="grid gap-4 sm:grid-cols-2"
                >
                    {({ errors, processing }) => (
                        <>
                            <div className="space-y-2">
                                <Label htmlFor="period_start">From</Label>
                                <Input
                                    id="period_start"
                                    value={periodStart}
                                    onChange={(event) =>
                                        setPeriodStart(event.target.value)
                                    }
                                    name="period_start"
                                    type="date"
                                    required
                                />
                                <InputError message={errors.period_start} />
                            </div>
                            <div className="space-y-2">
                                <Label htmlFor="period_end">Through</Label>
                                <Input
                                    id="period_end"
                                    value={periodEnd}
                                    onChange={(event) =>
                                        setPeriodEnd(event.target.value)
                                    }
                                    name="period_end"
                                    type="date"
                                    required
                                />
                                <InputError message={errors.period_end} />
                            </div>
                            <label className="flex items-start gap-2.5 text-sm sm:col-span-2">
                                <input
                                    type="checkbox"
                                    name="include_summary"
                                    value="1"
                                    className="mt-1 size-4 rounded border"
                                />
                                <span>
                                    Include the latest reviewed and published AI
                                    progress update if all its activities fall
                                    within this period.
                                </span>
                            </label>
                            <div className="sm:col-span-2">
                                <InputError message={errors.include_summary} />
                            </div>
                            <div className="sm:col-span-2">
                                <Button
                                    type="submit"
                                    disabled={processing}
                                    className="min-h-11 sm:min-h-9"
                                >
                                    Generate statement PDF
                                </Button>
                            </div>
                        </>
                    )}
                </Form>
            </section>

            <section className="space-y-3">
                <h2 className="text-base font-semibold">Saved statements</h2>
                {statements.data.length > 0 ? (
                    <div className="space-y-3">
                        {statements.data.map((item) => (
                            <div
                                key={item.id}
                                className="flex flex-wrap items-center justify-between gap-3 rounded-xl border bg-card p-4 shadow-xs"
                            >
                                <div>
                                    <p className="font-medium">
                                        <DateDisplay
                                            value={item.period_start}
                                        />{' '}
                                        through{' '}
                                        <DateDisplay value={item.period_end} />
                                    </p>
                                    <p className="text-sm text-muted-foreground">
                                        Statement #{item.id} · Created{' '}
                                        <DateDisplay value={item.created_at} />
                                    </p>
                                </div>
                                <ReportDownload
                                    report={item}
                                    href={routes.investorStatements.download(
                                        slug,
                                        agreement.id,
                                        item.id,
                                    )}
                                    format="PDF"
                                />
                            </div>
                        ))}
                    </div>
                ) : (
                    <EmptyState
                        icon={FileSpreadsheet}
                        title="No saved statements yet"
                        description="Statements you generate will appear here as downloadable PDFs."
                    />
                )}
                <Pagination paginator={statements} />
            </section>
        </div>
    );
}
