import {
    Deferred,
    Head,
    Link,
    setLayoutProps,
    useForm,
    usePage,
} from '@inertiajs/react';
import { ArrowLeft, FileSpreadsheet } from 'lucide-react';
import type { FormEvent } from 'react';
import { useEffect, useMemo } from 'react';
import {
    EmptyState,
    Heading,
    InputError,
    Pagination,
    ReportDownload,
} from '@/components/common';
import { nativeSelectClass } from '@/components/farmops/formStyles';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Skeleton } from '@/components/ui/skeleton';
import { useQueuedPolling } from '@/hooks/useQueuedPolling';
import { routes } from '@/routes';
import { isReportPending } from '@/types/report';
import type { ReportGeneration } from '@/types/report';
import type { Paginator } from '@/types/ui';

type ExportOption = { id: number; name: string };
type ScopedOption = ExportOption & { farm_id: number };

type ActivityExportRow = ReportGeneration & {
    id: number;
    farm_id: number;
    period_start: string;
    period_end: string;
};

type ActivityExportsProps = {
    farms?: ExportOption[];
    commodities?: ExportOption[];
    units?: ScopedOption[];
    phases?: ScopedOption[];
    exports: Paginator<ActivityExportRow>;
};

export default function FieldDiaryExports({
    farms,
    commodities,
    units,
    phases,
    exports: exportPaginator,
}: ActivityExportsProps) {
    const { currentTeam } = usePage().props;
    const teamSlug = currentTeam?.slug ?? '';

    const hasQueued = useMemo(
        () => exportPaginator.data.some((item) => isReportPending(item.status)),
        [exportPaginator.data],
    );

    useQueuedPolling('exports', hasQueued);

    useEffect(() => {
        setLayoutProps({
            breadcrumbs: [
                {
                    title: 'Dashboard',
                    href: teamSlug ? routes.dashboard(teamSlug) : '/',
                },
                {
                    title: 'Field Diary',
                    href: teamSlug ? routes.fieldDiary.index(teamSlug) : '/',
                },
                {
                    title: 'Exports',
                    href: teamSlug
                        ? routes.activityExports.index(teamSlug)
                        : '/',
                },
            ],
        });
    }, [teamSlug]);

    const form = useForm({
        farm_id: farms?.[0]?.id ? String(farms[0].id) : '',
        activity_type: '',
        period_start: '',
        period_end: '',
        production_unit_id: '',
        commodity_id: '',
        funding_phase_id: '',
    });

    const selectedFarmId =
        form.data.farm_id || (farms?.[0]?.id ? String(farms[0].id) : '');

    const farmUnits = useMemo(
        () => (units ?? []).filter((u) => String(u.farm_id) === selectedFarmId),
        [units, selectedFarmId],
    );

    const farmPhases = useMemo(
        () =>
            (phases ?? []).filter((p) => String(p.farm_id) === selectedFarmId),
        [phases, selectedFarmId],
    );

    const handleSubmit = (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();

        if (!teamSlug || !selectedFarmId) {
            return;
        }

        form.transform((data) => ({
            ...data,
            farm_id: selectedFarmId,
            production_unit_id: data.production_unit_id || null,
            commodity_id: data.commodity_id || null,
            funding_phase_id: data.funding_phase_id || null,
            activity_type: data.activity_type || null,
        }));

        form.post(routes.activityExports.store(teamSlug), {
            preserveScroll: true,
        });
    };

    return (
        <main className="mx-auto w-full max-w-4xl space-y-8 p-4 md:p-8">
            <Head title="Activity Exports" />

            {teamSlug && (
                <Link
                    href={routes.fieldDiary.index(teamSlug)}
                    className="inline-flex items-center gap-1.5 text-sm text-muted-foreground hover:text-foreground"
                >
                    <ArrowLeft className="size-4" />
                    Back to field diary
                </Link>
            )}

            <Heading
                title="Export activity log"
                description="Download up to 1,000 field diary entries per Excel workbook. Queued exports refresh automatically."
            />

            <section className="space-y-4 rounded-2xl border bg-card p-5 shadow-xs">
                <Deferred
                    data={['farms', 'commodities', 'units', 'phases']}
                    fallback={
                        <div
                            className="grid gap-4 sm:grid-cols-2"
                            role="status"
                        >
                            <span className="sr-only">
                                Loading export filters
                            </span>
                            {[1, 2, 3, 4].map((i) => (
                                <Skeleton key={i} className="h-10 rounded-md" />
                            ))}
                        </div>
                    }
                >
                    {!farms || farms.length === 0 ? (
                        <p className="text-sm text-muted-foreground">
                            Add a farm to start exporting activities.
                        </p>
                    ) : (
                        <form
                            onSubmit={handleSubmit}
                            className="grid gap-4 sm:grid-cols-2"
                        >
                            <div className="grid gap-1.5">
                                <Label htmlFor="export-farm">Farm</Label>
                                <select
                                    id="export-farm"
                                    value={selectedFarmId}
                                    onChange={(e) =>
                                        form.setData((prev) => ({
                                            ...prev,
                                            farm_id: e.target.value,
                                            production_unit_id: '',
                                            funding_phase_id: '',
                                        }))
                                    }
                                    className={nativeSelectClass}
                                    required
                                >
                                    {farms.map((item) => (
                                        <option
                                            key={item.id}
                                            value={String(item.id)}
                                        >
                                            {item.name}
                                        </option>
                                    ))}
                                </select>
                                <InputError message={form.errors.farm_id} />
                            </div>
                            <div className="grid gap-1.5">
                                <Label htmlFor="export-type">
                                    Activity type (optional)
                                </Label>
                                <Input
                                    id="export-type"
                                    value={form.data.activity_type}
                                    maxLength={100}
                                    placeholder="e.g. Planting"
                                    onChange={(e) =>
                                        form.setData(
                                            'activity_type',
                                            e.target.value,
                                        )
                                    }
                                />
                                <InputError
                                    message={form.errors.activity_type}
                                />
                            </div>
                            <div className="grid gap-1.5">
                                <Label htmlFor="export-from">From</Label>
                                <Input
                                    id="export-from"
                                    type="date"
                                    value={form.data.period_start}
                                    onChange={(e) =>
                                        form.setData(
                                            'period_start',
                                            e.target.value,
                                        )
                                    }
                                    required
                                />
                                <InputError
                                    message={form.errors.period_start}
                                />
                            </div>
                            <div className="grid gap-1.5">
                                <Label htmlFor="export-through">Through</Label>
                                <Input
                                    id="export-through"
                                    type="date"
                                    value={form.data.period_end}
                                    onChange={(e) =>
                                        form.setData(
                                            'period_end',
                                            e.target.value,
                                        )
                                    }
                                    required
                                />
                                <InputError message={form.errors.period_end} />
                            </div>
                            <div className="grid gap-1.5">
                                <Label htmlFor="export-unit">
                                    Production unit
                                </Label>
                                <select
                                    id="export-unit"
                                    value={form.data.production_unit_id}
                                    onChange={(e) =>
                                        form.setData(
                                            'production_unit_id',
                                            e.target.value,
                                        )
                                    }
                                    className={nativeSelectClass}
                                >
                                    <option value="">All units</option>
                                    {farmUnits.map((item) => (
                                        <option
                                            key={item.id}
                                            value={String(item.id)}
                                        >
                                            {item.name}
                                        </option>
                                    ))}
                                </select>
                                <InputError
                                    message={form.errors.production_unit_id}
                                />
                            </div>
                            <div className="grid gap-1.5">
                                <Label htmlFor="export-commodity">
                                    Commodity
                                </Label>
                                <select
                                    id="export-commodity"
                                    value={form.data.commodity_id}
                                    onChange={(e) =>
                                        form.setData(
                                            'commodity_id',
                                            e.target.value,
                                        )
                                    }
                                    className={nativeSelectClass}
                                >
                                    <option value="">All commodities</option>
                                    {(commodities ?? []).map((item) => (
                                        <option
                                            key={item.id}
                                            value={String(item.id)}
                                        >
                                            {item.name}
                                        </option>
                                    ))}
                                </select>
                                <InputError
                                    message={form.errors.commodity_id}
                                />
                            </div>
                            <div className="grid gap-1.5">
                                <Label htmlFor="export-phase">
                                    Funding phase
                                </Label>
                                <select
                                    id="export-phase"
                                    value={form.data.funding_phase_id}
                                    onChange={(e) =>
                                        form.setData(
                                            'funding_phase_id',
                                            e.target.value,
                                        )
                                    }
                                    className={nativeSelectClass}
                                >
                                    <option value="">All activities</option>
                                    {farmPhases.map((item) => (
                                        <option
                                            key={item.id}
                                            value={String(item.id)}
                                        >
                                            {item.name}
                                        </option>
                                    ))}
                                </select>
                                <InputError
                                    message={form.errors.funding_phase_id}
                                />
                                <p className="text-xs text-muted-foreground">
                                    Selecting a phase includes only activities
                                    with an expense linked to that phase.
                                </p>
                            </div>
                            <div className="flex items-end">
                                <Button
                                    type="submit"
                                    disabled={form.processing}
                                    className="w-full sm:w-auto"
                                >
                                    <FileSpreadsheet className="mr-1.5 size-4" />
                                    Generate export
                                </Button>
                            </div>
                        </form>
                    )}
                </Deferred>
            </section>

            <section className="space-y-3">
                <h2 className="text-base font-semibold">Your saved exports</h2>
                {exportPaginator.data.length === 0 ? (
                    <EmptyState
                        title="No exports yet"
                        description="Generate an Excel export above to download your activity diary."
                        icon={FileSpreadsheet}
                    />
                ) : (
                    <div className="space-y-2.5">
                        {exportPaginator.data.map((item) => (
                            <div
                                key={item.id}
                                className="flex flex-wrap items-center justify-between gap-3 rounded-xl border bg-card p-4"
                            >
                                <div>
                                    <p className="font-medium">
                                        {farms?.find(
                                            (f) => f.id === item.farm_id,
                                        )?.name ?? 'Farm'}{' '}
                                        · Export #{item.id}
                                    </p>
                                    <p className="text-xs text-muted-foreground">
                                        {item.period_start} through{' '}
                                        {item.period_end}
                                    </p>
                                </div>
                                {teamSlug && (
                                    <ReportDownload
                                        report={item}
                                        href={routes.activityExports.download(
                                            teamSlug,
                                            item.id,
                                        )}
                                        format="XLSX"
                                    />
                                )}
                            </div>
                        ))}
                    </div>
                )}

                {exportPaginator.links && (
                    <Pagination paginator={exportPaginator} />
                )}
            </section>
        </main>
    );
}
