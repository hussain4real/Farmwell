import { Head, Link, setLayoutProps, useForm, usePage } from '@inertiajs/react';
import { ArrowLeft, FileSpreadsheet } from 'lucide-react';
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
import { NativeSelect } from '@/components/finance/formControls';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Spinner } from '@/components/ui/spinner';
import { useQueuedPolling } from '@/hooks/useQueuedPolling';
import { cn } from '@/lib/utils';
import { routes } from '@/routes';
import type { Paginator } from '@/types';
import { isReportPending } from '@/types/report';
import type { ReportGeneration } from '@/types/report';

type Option = { id: number; name: string };
type ReportType = 'harvests' | 'sales' | 'distributions';

type ExportRow = ReportGeneration & {
    id: number;
    farm_id: number;
    period_start: string;
    period_end: string;
};

type Props = {
    farms: Option[];
    commodities?: Option[];
    agreements?: Array<{ id: number; farm_id: number; title: string }>;
    distributionStatuses?: Array<{ value: string; label: string }>;
    report: ReportType;
    paymentStatuses?: Array<{ value: string; label: string }>;
    units?: Array<Option & { farm_id: number }>;
    cycles: Array<Option & { farm_id: number }>;
    exports: Paginator<ExportRow>;
};

const REPORT_META: Record<
    ReportType,
    { title: string; label: string; description: string }
> = {
    harvests: {
        title: 'Export harvest records',
        label: 'Harvests',
        description:
            'Download up to 1,000 harvest records. Each row shows the recorded quantity, its unit, and how much had sold by the end of the period.',
    },
    sales: {
        title: 'Export sales records',
        label: 'Sales',
        description:
            'Download up to 1,000 sales by sale date. Totals are grouped by commodity, unit and currency.',
    },
    distributions: {
        title: 'Export distributions',
        label: 'Distributions',
        description:
            'Download up to 1,000 distributions by calculation date. Compare recovered capital and profit shares by agreement and currency.',
    },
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

function getExportRoutes(report: ReportType) {
    if (report === 'sales') {
        return routes.harvests.salesExports;
    }

    if (report === 'distributions') {
        return routes.harvests.distributionExports;
    }

    return routes.harvests.exports;
}

function ExportRequestForm({
    teamSlug,
    report,
    farms,
    commodities,
    agreements,
    distributionStatuses,
    paymentStatuses,
    units,
    cycles,
}: {
    teamSlug: string;
    report: ReportType;
    farms: Option[];
    commodities?: Option[];
    agreements?: Array<{ id: number; farm_id: number; title: string }>;
    distributionStatuses?: Array<{ value: string; label: string }>;
    paymentStatuses?: Array<{ value: string; label: string }>;
    units?: Array<Option & { farm_id: number }>;
    cycles: Array<Option & { farm_id: number }>;
}) {
    const initialFarm = farms[0]?.id ? String(farms[0].id) : '';
    const { data, setData, post, processing, errors } = useForm({
        farm_id: initialFarm,
        period_start: '',
        period_end: '',
        production_unit_id: '',
        commodity_id: '',
        investor_agreement_id: '',
        production_cycle_id: '',
        payment_status: '',
        status: '',
    });

    const handleSubmit = (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();
        const endpoint = getExportRoutes(report).store(teamSlug);
        post(endpoint, { preserveScroll: true });
    };

    if (farms.length === 0) {
        return (
            <p className="text-sm text-muted-foreground">
                Add a farm to create an export.
            </p>
        );
    }

    const selectedFarmId = Number(data.farm_id);
    const farmUnits = (units ?? []).filter(
        (item) => item.farm_id === selectedFarmId,
    );
    const farmAgreements = (agreements ?? []).filter(
        (item) => item.farm_id === selectedFarmId,
    );
    const farmCycles = cycles.filter((item) => item.farm_id === selectedFarmId);

    return (
        <form onSubmit={handleSubmit} className="grid gap-4 sm:grid-cols-2">
            <div className="grid gap-1.5">
                <Label htmlFor="export-farm">Farm</Label>
                <NativeSelect
                    id="export-farm"
                    name="farm_id"
                    value={data.farm_id}
                    onChange={(event) => {
                        const next = event.target.value;
                        setData((prev) => ({
                            ...prev,
                            farm_id: next,
                            production_unit_id: '',
                            production_cycle_id: '',
                            investor_agreement_id: '',
                        }));
                    }}
                    required
                >
                    {farms.map((item) => (
                        <option key={item.id} value={String(item.id)}>
                            {item.name}
                        </option>
                    ))}
                </NativeSelect>
                <InputError message={errors.farm_id} />
            </div>

            <div className="grid gap-1.5">
                <Label htmlFor="export-from">From</Label>
                <Input
                    id="export-from"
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
                <Label htmlFor="export-through">Through</Label>
                <Input
                    id="export-through"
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

            {report !== 'harvests' ? (
                <div className="grid gap-1.5">
                    <Label htmlFor="export-status">
                        {report === 'sales'
                            ? 'Payment status'
                            : 'Distribution status'}
                    </Label>
                    <NativeSelect
                        id="export-status"
                        name={report === 'sales' ? 'payment_status' : 'status'}
                        value={
                            report === 'sales'
                                ? data.payment_status
                                : data.status
                        }
                        onChange={(event) => {
                            if (report === 'sales') {
                                setData('payment_status', event.target.value);
                            } else {
                                setData('status', event.target.value);
                            }
                        }}
                    >
                        <option value="">All statuses</option>
                        {(report === 'sales'
                            ? (paymentStatuses ?? [])
                            : (distributionStatuses ?? [])
                        ).map((option) => (
                            <option key={option.value} value={option.value}>
                                {option.label}
                            </option>
                        ))}
                    </NativeSelect>
                    <InputError
                        message={
                            report === 'sales'
                                ? errors.payment_status
                                : errors.status
                        }
                    />
                </div>
            ) : (
                <div className="grid gap-1.5">
                    <Label htmlFor="export-unit">Production unit</Label>
                    <NativeSelect
                        id="export-unit"
                        name="production_unit_id"
                        value={data.production_unit_id}
                        onChange={(event) =>
                            setData('production_unit_id', event.target.value)
                        }
                    >
                        <option value="">All units</option>
                        {farmUnits.map((item) => (
                            <option key={item.id} value={String(item.id)}>
                                {item.name}
                            </option>
                        ))}
                    </NativeSelect>
                    <InputError message={errors.production_unit_id} />
                </div>
            )}

            {report === 'distributions' ? (
                <div className="grid gap-1.5">
                    <Label htmlFor="export-agreement">Investor agreement</Label>
                    <NativeSelect
                        id="export-agreement"
                        name="investor_agreement_id"
                        value={data.investor_agreement_id}
                        onChange={(event) =>
                            setData('investor_agreement_id', event.target.value)
                        }
                    >
                        <option value="">All agreements</option>
                        {farmAgreements.map((item) => (
                            <option key={item.id} value={String(item.id)}>
                                {item.title}
                            </option>
                        ))}
                    </NativeSelect>
                    <InputError message={errors.investor_agreement_id} />
                </div>
            ) : (
                <div className="grid gap-1.5">
                    <Label htmlFor="export-commodity">Commodity</Label>
                    <NativeSelect
                        id="export-commodity"
                        name="commodity_id"
                        value={data.commodity_id}
                        onChange={(event) =>
                            setData('commodity_id', event.target.value)
                        }
                    >
                        <option value="">All commodities</option>
                        {(commodities ?? []).map((item) => (
                            <option key={item.id} value={String(item.id)}>
                                {item.name}
                            </option>
                        ))}
                    </NativeSelect>
                    <InputError message={errors.commodity_id} />
                </div>
            )}

            <div className="grid gap-1.5">
                <Label htmlFor="export-cycle">Production cycle</Label>
                <NativeSelect
                    id="export-cycle"
                    name="production_cycle_id"
                    value={data.production_cycle_id}
                    onChange={(event) =>
                        setData('production_cycle_id', event.target.value)
                    }
                >
                    <option value="">All cycles</option>
                    {farmCycles.map((item) => (
                        <option key={item.id} value={String(item.id)}>
                            {item.name}
                        </option>
                    ))}
                </NativeSelect>
                <InputError message={errors.production_cycle_id} />
            </div>

            <div className="flex items-end sm:col-span-2">
                <Button type="submit" disabled={processing}>
                    {processing && <Spinner />}
                    Generate export
                </Button>
            </div>
        </form>
    );
}

export default function HarvestsExports({
    farms,
    commodities,
    agreements,
    distributionStatuses,
    report,
    paymentStatuses,
    units,
    cycles,
    exports,
}: Props) {
    const { props: shared } = usePage();
    const currentTeamSlug = shared.currentTeam?.slug ?? '';
    const canManageFinance =
        shared.currentTeamPermissions?.canManageFinance === true;
    const investorMode = shared.currentTeamFeatures?.investorMode === true;
    const selected = REPORT_META[report];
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
                    title: 'Harvests',
                    href: routes.harvests.index(currentTeamSlug),
                },
                {
                    title: selected.title,
                    href: getExportRoutes(report).index(currentTeamSlug),
                },
            ],
        });
    }, [currentTeamSlug, report, selected.title]);

    const tabs: Array<{ key: ReportType; label: string; href: string }> =
        currentTeamSlug
            ? [
                  {
                      key: 'harvests',
                      label: REPORT_META.harvests.label,
                      href: routes.harvests.exports.index(currentTeamSlug),
                  },
                  ...(canManageFinance
                      ? [
                            {
                                key: 'sales' as const,
                                label: REPORT_META.sales.label,
                                href: routes.harvests.salesExports.index(
                                    currentTeamSlug,
                                ),
                            },
                        ]
                      : []),
                  ...(canManageFinance && investorMode
                      ? [
                            {
                                key: 'distributions' as const,
                                label: REPORT_META.distributions.label,
                                href: routes.harvests.distributionExports.index(
                                    currentTeamSlug,
                                ),
                            },
                        ]
                      : []),
              ]
            : [];

    const exportRoutes = getExportRoutes(report);

    return (
        <main className="mx-auto w-full max-w-4xl space-y-6 p-4 md:p-8">
            <Head title={selected.title} />

            {currentTeamSlug && (
                <Link
                    href={routes.harvests.index(currentTeamSlug)}
                    className="inline-flex items-center gap-1.5 text-sm text-muted-foreground hover:text-foreground hover:underline"
                >
                    <ArrowLeft className="size-4" />
                    Back to harvests
                </Link>
            )}

            {tabs.length > 1 && (
                <nav
                    aria-label="Export report types"
                    className="flex flex-wrap gap-1 rounded-xl border bg-muted/40 p-1"
                >
                    {tabs.map((tab) => {
                        const active = tab.key === report;

                        return (
                            <Link
                                key={tab.key}
                                href={tab.href}
                                aria-current={active ? 'page' : undefined}
                                className={cn(
                                    'rounded-lg px-3 py-1.5 text-sm font-medium transition-colors',
                                    active
                                        ? 'bg-background text-foreground shadow-xs'
                                        : 'text-muted-foreground hover:text-foreground',
                                )}
                            >
                                {tab.label}
                            </Link>
                        );
                    })}
                </nav>
            )}

            <Heading
                title={selected.title}
                description={selected.description}
            />

            <section className="space-y-4 rounded-2xl border bg-card p-5 shadow-xs">
                {currentTeamSlug ? (
                    <ExportRequestForm
                        key={`${report}-${currentTeamSlug}`}
                        teamSlug={currentTeamSlug}
                        report={report}
                        farms={farms}
                        commodities={commodities}
                        agreements={agreements}
                        distributionStatuses={distributionStatuses}
                        paymentStatuses={paymentStatuses}
                        units={units}
                        cycles={cycles}
                    />
                ) : (
                    <p className="text-sm text-muted-foreground">
                        Select a workspace to create an export.
                    </p>
                )}
            </section>

            <section className="space-y-3">
                <div className="flex items-center justify-between gap-2">
                    <h2 className="font-semibold">Your saved exports</h2>
                    {hasQueued && (
                        <StatusBadge label="Updating…" tone="warning" />
                    )}
                </div>

                {exports.data.length === 0 ? (
                    <EmptyState
                        title="No exports yet"
                        description="Your first export will appear here when ready to download."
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
                                            {farms.find(
                                                (farm) =>
                                                    farm.id === item.farm_id,
                                            )?.name ?? 'Farm'}{' '}
                                            · Export #{item.id}
                                        </p>
                                        <StatusBadge
                                            label={item.status}
                                            tone={reportStatusTone(item.status)}
                                        />
                                    </div>
                                    <p className="text-xs text-muted-foreground">
                                        <DateDisplay
                                            value={item.period_start}
                                        />{' '}
                                        through{' '}
                                        <DateDisplay value={item.period_end} />
                                    </p>
                                </div>
                                {currentTeamSlug && (
                                    <ReportDownload
                                        report={item}
                                        href={exportRoutes.download(
                                            currentTeamSlug,
                                            item.id,
                                        )}
                                        format="XLSX"
                                    />
                                )}
                            </article>
                        ))}
                    </div>
                )}

                <Pagination paginator={exports} />
            </section>
        </main>
    );
}
