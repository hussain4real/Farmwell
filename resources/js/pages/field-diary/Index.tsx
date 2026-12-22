import {
    Deferred,
    Head,
    Link,
    setLayoutProps,
    useForm,
    usePage,
} from '@inertiajs/react';
import { ClipboardList, FileDown, Filter, Plus } from 'lucide-react';
import type { FormEvent } from 'react';
import { useEffect, useMemo, useState } from 'react';
import {
    CurrencyDisplay,
    DateDisplay,
    EmptyState,
    EvidenceGallery,
    EvidenceUploader,
    InputError,
    PageHero,
    SlideOverForm,
    StatusBadge,
} from '@/components/common';
import {
    nativeSelectClass,
    nativeTextareaClass,
    todayIso,
} from '@/components/farmops/formStyles';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Skeleton } from '@/components/ui/skeleton';
import { routes } from '@/routes';
import type {
    FarmActivity,
    FarmOperationPermissions,
    FarmOption,
} from '@/types';

type DiaryFarmOption = {
    id: number;
    name: string;
    productionUnits: Array<{ id: number; name: string }>;
    productionCycles: Array<{ id: number; name: string }>;
};

type FieldDiaryProps = {
    currency: string;
    permissions: FarmOperationPermissions;
    farmFilters: Array<{ id: number; name: string }>;
    farms?: DiaryFarmOption[];
    commodities?: Array<{ id: number; name: string }>;
    latestActivities: FarmActivity[];
    options: {
        activityStatuses: FarmOption[];
        evidenceVisibilities: FarmOption[];
    };
};

export default function FieldDiaryIndex({
    currency,
    permissions,
    farmFilters,
    farms,
    commodities,
    latestActivities,
    options,
}: FieldDiaryProps) {
    const { currentTeam, currentTeamFeatures } = usePage().props;
    const teamSlug = currentTeam?.slug ?? '';
    const investorMode = currentTeamFeatures?.investorMode === true;

    const [drawerOpen, setDrawerOpen] = useState(false);
    const [farmFilter, setFarmFilter] = useState('all');
    const [statusFilter, setStatusFilter] = useState('all');
    const [searchQuery, setSearchQuery] = useState('');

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
            ],
        });
    }, [teamSlug]);

    const form = useForm({
        farm_id: farms?.[0]?.id ? String(farms[0].id) : '',
        production_unit_id: '',
        production_cycle_id: '',
        commodity_id: '',
        activity_date: todayIso(),
        activity_type: '',
        description: '',
        inputs_used: '',
        labour_used: '',
        cost: '',
        remarks: '',
        next_activity: '',
        status: options.activityStatuses[0]?.value ?? 'completed',
        internal_notes: '',
        investor_safe_summary: '',
        evidence_caption: '',
        evidence_visibility: 'private',
        evidence: [] as File[],
    });

    const selectedFarmId =
        form.data.farm_id || (farms?.[0]?.id ? String(farms[0].id) : '');

    const selectedFarm = useMemo(
        () => farms?.find((f) => String(f.id) === selectedFarmId),
        [farms, selectedFarmId],
    );

    const filteredActivities = useMemo(
        () =>
            latestActivities.filter((activity) => {
                if (
                    farmFilter !== 'all' &&
                    String(activity.farmId) !== farmFilter
                ) {
                    return false;
                }

                if (
                    statusFilter !== 'all' &&
                    activity.status !== statusFilter
                ) {
                    return false;
                }

                const q = searchQuery.trim().toLowerCase();

                if (
                    q &&
                    !activity.description.toLowerCase().includes(q) &&
                    !activity.activityType.toLowerCase().includes(q) &&
                    !activity.farmName.toLowerCase().includes(q)
                ) {
                    return false;
                }

                return true;
            }),
        [latestActivities, farmFilter, statusFilter, searchQuery],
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
            production_cycle_id: data.production_cycle_id || null,
            commodity_id: data.commodity_id || null,
            cost: data.cost || null,
        }));

        form.post(routes.farmActivities.store(teamSlug), {
            forceFormData: form.data.evidence.length > 0,
            preserveScroll: true,
            onSuccess: () => {
                form.reset();
                setDrawerOpen(false);
            },
        });
    };

    const photosCount = useMemo(
        () =>
            latestActivities.reduce((total, a) => total + a.evidence.length, 0),
        [latestActivities],
    );

    return (
        <div className="flex flex-1 flex-col gap-6 p-4 md:p-6">
            <Head title="Field Diary" />

            <PageHero
                eyebrow="Daily Operations"
                title="Field Diary"
                description="Log field observations, input usage, labour notes, costs, and photo evidence across all farms."
                actions={
                    <>
                        {permissions.canManageFarmOperations && teamSlug && (
                            <Link
                                href={routes.activityExports.index(teamSlug)}
                                className="inline-flex h-9 items-center justify-center gap-1.5 rounded-md border border-white/25 bg-white/10 px-4 text-sm font-medium text-white hover:bg-white/20"
                            >
                                <FileDown className="size-4" />
                                Export XLSX
                            </Link>
                        )}
                        {permissions.canManageFieldWork && (
                            <Button
                                type="button"
                                className="bg-white text-[#1b4d3e] hover:bg-emerald-50"
                                onClick={() => setDrawerOpen(true)}
                            >
                                <Plus className="mr-1.5 size-4" />
                                Record activity
                            </Button>
                        )}
                    </>
                }
                metrics={
                    <>
                        <div className="px-5 py-3.5 sm:px-7">
                            <span className="block text-xs text-emerald-200/80">
                                Recent entries
                            </span>
                            <strong className="mt-0.5 block text-lg font-semibold tabular-nums">
                                {latestActivities.length}
                            </strong>
                        </div>
                        <div className="border-l border-white/15 px-5 py-3.5 sm:px-7">
                            <span className="block text-xs text-emerald-200/80">
                                Evidence files
                            </span>
                            <strong className="mt-0.5 block text-lg font-semibold tabular-nums">
                                {photosCount}
                            </strong>
                        </div>
                        <div className="border-t border-white/15 px-5 py-3.5 sm:border-t-0 sm:border-l sm:px-7">
                            <span className="block text-xs text-emerald-200/80">
                                Farms tracked
                            </span>
                            <strong className="mt-0.5 block text-lg font-semibold tabular-nums">
                                {farmFilters.length}
                            </strong>
                        </div>
                        <div className="border-t border-l border-white/15 px-5 py-3.5 sm:border-t-0 sm:px-7">
                            <span className="block text-xs text-emerald-200/80">
                                Currency
                            </span>
                            <strong className="mt-0.5 block text-lg font-semibold">
                                {currency}
                            </strong>
                        </div>
                    </>
                }
            />

            {/* Filters */}
            <div className="flex flex-col gap-3 rounded-2xl border bg-card p-4 sm:flex-row sm:items-center">
                <div className="flex items-center gap-2 text-xs font-medium text-muted-foreground">
                    <Filter className="size-4" />
                    <span>Filters</span>
                </div>
                <Input
                    value={searchQuery}
                    onChange={(e) => setSearchQuery(e.target.value)}
                    placeholder="Search description, type, or farm..."
                    className="sm:max-w-xs"
                />
                <select
                    aria-label="Filter by farm"
                    value={farmFilter}
                    onChange={(e) => setFarmFilter(e.target.value)}
                    className={`${nativeSelectClass} sm:w-48`}
                >
                    <option value="all">All farms</option>
                    {farmFilters.map((farm) => (
                        <option key={farm.id} value={String(farm.id)}>
                            {farm.name}
                        </option>
                    ))}
                </select>
                <select
                    aria-label="Filter by status"
                    value={statusFilter}
                    onChange={(e) => setStatusFilter(e.target.value)}
                    className={`${nativeSelectClass} sm:w-44`}
                >
                    <option value="all">All statuses</option>
                    {options.activityStatuses.map((status) => (
                        <option key={status.value} value={status.value}>
                            {status.label}
                        </option>
                    ))}
                </select>
            </div>

            {filteredActivities.length === 0 ? (
                <EmptyState
                    title={
                        latestActivities.length === 0
                            ? 'No diary entries yet'
                            : 'No activities match your filters'
                    }
                    description={
                        latestActivities.length === 0
                            ? 'Record field visits, spraying, pond checks, or feeding logs with photo evidence.'
                            : 'Adjust your farm, status, or search filters.'
                    }
                    icon={ClipboardList}
                    action={
                        latestActivities.length === 0 &&
                        permissions.canManageFieldWork ? (
                            <Button
                                type="button"
                                onClick={() => setDrawerOpen(true)}
                            >
                                <Plus className="mr-1.5 size-4" />
                                Record first activity
                            </Button>
                        ) : undefined
                    }
                />
            ) : (
                <div className="space-y-4">
                    {filteredActivities.map((activity) => (
                        <article
                            key={activity.id}
                            className="space-y-3 rounded-2xl border bg-card p-5 shadow-xs"
                        >
                            <div className="flex flex-wrap items-start justify-between gap-3">
                                <div>
                                    <div className="flex flex-wrap items-center gap-2">
                                        <h2 className="text-base font-semibold">
                                            {activity.activityType}
                                        </h2>
                                        <Badge variant="outline">
                                            {activity.farmName}
                                        </Badge>
                                        {activity.productionCycleName && (
                                            <Badge variant="secondary">
                                                {activity.productionCycleName}
                                            </Badge>
                                        )}
                                    </div>
                                    <p className="mt-1 text-xs text-muted-foreground">
                                        <DateDisplay
                                            value={activity.activityDate}
                                        />
                                        {activity.productionUnitName
                                            ? ` · ${activity.productionUnitName}`
                                            : ''}
                                        {activity.commodityName
                                            ? ` · ${activity.commodityName}`
                                            : ''}
                                        {activity.recordedBy
                                            ? ` · by ${activity.recordedBy}`
                                            : ''}
                                    </p>
                                </div>
                                <div className="flex items-center gap-2">
                                    {activity.cost && (
                                        <span className="text-sm font-semibold">
                                            <CurrencyDisplay
                                                amount={activity.cost}
                                                currency={currency}
                                            />
                                        </span>
                                    )}
                                    <StatusBadge
                                        label={activity.statusLabel}
                                        tone={
                                            activity.status === 'completed'
                                                ? 'success'
                                                : 'info'
                                        }
                                    />
                                </div>
                            </div>

                            <p className="text-sm leading-relaxed">
                                {activity.description}
                            </p>

                            {(activity.inputsUsed ||
                                activity.labourUsed ||
                                activity.nextActivity) && (
                                <div className="grid gap-2 rounded-xl bg-muted/40 p-3 text-xs sm:grid-cols-3">
                                    {activity.inputsUsed && (
                                        <div>
                                            <span className="font-medium text-muted-foreground">
                                                Inputs:{' '}
                                            </span>
                                            <span>{activity.inputsUsed}</span>
                                        </div>
                                    )}
                                    {activity.labourUsed && (
                                        <div>
                                            <span className="font-medium text-muted-foreground">
                                                Labour:{' '}
                                            </span>
                                            <span>{activity.labourUsed}</span>
                                        </div>
                                    )}
                                    {activity.nextActivity && (
                                        <div>
                                            <span className="font-medium text-muted-foreground">
                                                Next:{' '}
                                            </span>
                                            <span>{activity.nextActivity}</span>
                                        </div>
                                    )}
                                </div>
                            )}

                            {activity.evidence.length > 0 && (
                                <EvidenceGallery
                                    items={activity.evidence}
                                    dialogTitle={`${activity.activityType} evidence`}
                                />
                            )}
                        </article>
                    ))}
                </div>
            )}

            <SlideOverForm
                open={drawerOpen}
                onOpenChange={setDrawerOpen}
                title="Record field activity"
                description="Log completed or planned fieldwork with optional evidence attachments."
                wide
            >
                <Deferred
                    data={['farms', 'commodities']}
                    fallback={
                        <div className="space-y-3" role="status">
                            <span className="sr-only">
                                Loading farm form options
                            </span>
                            <Skeleton className="h-10 rounded-md" />
                            <Skeleton className="h-10 rounded-md" />
                            <Skeleton className="h-24 rounded-md" />
                        </div>
                    }
                >
                    {farms && farms.length > 0 ? (
                        <form
                            onSubmit={handleSubmit}
                            className="grid gap-4 sm:grid-cols-2"
                        >
                            <div className="grid gap-1.5">
                                <Label htmlFor="diary-farm">Farm</Label>
                                <select
                                    id="diary-farm"
                                    value={selectedFarmId}
                                    onChange={(e) =>
                                        form.setData((prev) => ({
                                            ...prev,
                                            farm_id: e.target.value,
                                            production_unit_id: '',
                                            production_cycle_id: '',
                                        }))
                                    }
                                    className={nativeSelectClass}
                                    required
                                >
                                    {farms.map((farm) => (
                                        <option
                                            key={farm.id}
                                            value={String(farm.id)}
                                        >
                                            {farm.name}
                                        </option>
                                    ))}
                                </select>
                                <InputError message={form.errors.farm_id} />
                            </div>
                            <div className="grid gap-1.5">
                                <Label htmlFor="diary-date">
                                    Activity date
                                </Label>
                                <Input
                                    id="diary-date"
                                    type="date"
                                    value={form.data.activity_date}
                                    onChange={(e) =>
                                        form.setData(
                                            'activity_date',
                                            e.target.value,
                                        )
                                    }
                                    required
                                />
                                <InputError
                                    message={form.errors.activity_date}
                                />
                            </div>
                            <div className="grid gap-1.5">
                                <Label htmlFor="diary-unit">
                                    Production unit (optional)
                                </Label>
                                <select
                                    id="diary-unit"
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
                                    {(selectedFarm?.productionUnits ?? []).map(
                                        (u) => (
                                            <option
                                                key={u.id}
                                                value={String(u.id)}
                                            >
                                                {u.name}
                                            </option>
                                        ),
                                    )}
                                </select>
                            </div>
                            <div className="grid gap-1.5">
                                <Label htmlFor="diary-cycle">
                                    Cycle (optional)
                                </Label>
                                <select
                                    id="diary-cycle"
                                    value={form.data.production_cycle_id}
                                    onChange={(e) =>
                                        form.setData(
                                            'production_cycle_id',
                                            e.target.value,
                                        )
                                    }
                                    className={nativeSelectClass}
                                >
                                    <option value="">None</option>
                                    {(selectedFarm?.productionCycles ?? []).map(
                                        (c) => (
                                            <option
                                                key={c.id}
                                                value={String(c.id)}
                                            >
                                                {c.name}
                                            </option>
                                        ),
                                    )}
                                </select>
                            </div>
                            <div className="grid gap-1.5">
                                <Label htmlFor="diary-type">
                                    Activity type
                                </Label>
                                <Input
                                    id="diary-type"
                                    value={form.data.activity_type}
                                    onChange={(e) =>
                                        form.setData(
                                            'activity_type',
                                            e.target.value,
                                        )
                                    }
                                    placeholder="e.g. Vaccination, Weeding, Pond flush"
                                    required
                                />
                                <InputError
                                    message={form.errors.activity_type}
                                />
                            </div>
                            <div className="grid gap-1.5">
                                <Label htmlFor="diary-commodity">
                                    Commodity (optional)
                                </Label>
                                <select
                                    id="diary-commodity"
                                    value={form.data.commodity_id}
                                    onChange={(e) =>
                                        form.setData(
                                            'commodity_id',
                                            e.target.value,
                                        )
                                    }
                                    className={nativeSelectClass}
                                >
                                    <option value="">None</option>
                                    {(commodities ?? []).map((c) => (
                                        <option key={c.id} value={String(c.id)}>
                                            {c.name}
                                        </option>
                                    ))}
                                </select>
                            </div>
                            <div className="grid gap-1.5 sm:col-span-2">
                                <Label htmlFor="diary-desc">Description</Label>
                                <textarea
                                    id="diary-desc"
                                    rows={3}
                                    value={form.data.description}
                                    onChange={(e) =>
                                        form.setData(
                                            'description',
                                            e.target.value,
                                        )
                                    }
                                    className={nativeTextareaClass}
                                    required
                                />
                                <InputError message={form.errors.description} />
                            </div>
                            <div className="grid gap-1.5">
                                <Label htmlFor="diary-inputs">
                                    Inputs used
                                </Label>
                                <Input
                                    id="diary-inputs"
                                    value={form.data.inputs_used}
                                    onChange={(e) =>
                                        form.setData(
                                            'inputs_used',
                                            e.target.value,
                                        )
                                    }
                                />
                            </div>
                            <div className="grid gap-1.5">
                                <Label htmlFor="diary-labour">
                                    Labour used
                                </Label>
                                <Input
                                    id="diary-labour"
                                    value={form.data.labour_used}
                                    onChange={(e) =>
                                        form.setData(
                                            'labour_used',
                                            e.target.value,
                                        )
                                    }
                                />
                            </div>
                            <div className="grid gap-1.5">
                                <Label htmlFor="diary-cost">
                                    Cost ({currency})
                                </Label>
                                <Input
                                    id="diary-cost"
                                    type="number"
                                    step="0.01"
                                    min="0"
                                    value={form.data.cost}
                                    onChange={(e) =>
                                        form.setData('cost', e.target.value)
                                    }
                                />
                                <InputError message={form.errors.cost} />
                            </div>
                            <div className="grid gap-1.5">
                                <Label htmlFor="diary-status">Status</Label>
                                <select
                                    id="diary-status"
                                    value={form.data.status}
                                    onChange={(e) =>
                                        form.setData('status', e.target.value)
                                    }
                                    className={nativeSelectClass}
                                >
                                    {options.activityStatuses.map((s) => (
                                        <option key={s.value} value={s.value}>
                                            {s.label}
                                        </option>
                                    ))}
                                </select>
                            </div>
                            <div className="grid gap-1.5 sm:col-span-2">
                                <Label htmlFor="diary-next">
                                    Next activity
                                </Label>
                                <Input
                                    id="diary-next"
                                    value={form.data.next_activity}
                                    onChange={(e) =>
                                        form.setData(
                                            'next_activity',
                                            e.target.value,
                                        )
                                    }
                                />
                            </div>
                            {investorMode && (
                                <>
                                    <div className="grid gap-1.5 sm:col-span-2">
                                        <Label htmlFor="diary-investor-summary">
                                            Investor-safe summary
                                        </Label>
                                        <textarea
                                            id="diary-investor-summary"
                                            rows={2}
                                            value={
                                                form.data.investor_safe_summary
                                            }
                                            onChange={(e) =>
                                                form.setData(
                                                    'investor_safe_summary',
                                                    e.target.value,
                                                )
                                            }
                                            className={nativeTextareaClass}
                                        />
                                    </div>
                                    <div className="grid gap-1.5">
                                        <Label htmlFor="diary-visibility">
                                            Evidence visibility
                                        </Label>
                                        <select
                                            id="diary-visibility"
                                            value={
                                                form.data.evidence_visibility
                                            }
                                            onChange={(e) =>
                                                form.setData(
                                                    'evidence_visibility',
                                                    e.target.value,
                                                )
                                            }
                                            className={nativeSelectClass}
                                        >
                                            {options.evidenceVisibilities.map(
                                                (v) => (
                                                    <option
                                                        key={v.value}
                                                        value={v.value}
                                                    >
                                                        {v.label}
                                                    </option>
                                                ),
                                            )}
                                        </select>
                                    </div>
                                </>
                            )}
                            <div className="grid gap-1.5">
                                <Label htmlFor="diary-caption">
                                    Evidence caption
                                </Label>
                                <Input
                                    id="diary-caption"
                                    value={form.data.evidence_caption}
                                    onChange={(e) =>
                                        form.setData(
                                            'evidence_caption',
                                            e.target.value,
                                        )
                                    }
                                />
                            </div>
                            <div className="sm:col-span-2">
                                <EvidenceUploader
                                    files={form.data.evidence}
                                    onChange={(files) =>
                                        form.setData('evidence', files)
                                    }
                                    error={form.errors.evidence}
                                />
                            </div>
                            <div className="sm:col-span-2">
                                <Button
                                    type="submit"
                                    disabled={form.processing}
                                    className="w-full sm:w-auto"
                                >
                                    Save diary entry
                                </Button>
                            </div>
                        </form>
                    ) : (
                        <p className="text-sm text-muted-foreground">
                            Create a farm first before recording field diary
                            activities.
                        </p>
                    )}
                </Deferred>
            </SlideOverForm>
        </div>
    );
}
