import { Head, Link, setLayoutProps, useForm, usePage } from '@inertiajs/react';
import {
    Activity,
    ArrowRight,
    ClipboardList,
    Edit,
    HeartPulse,
    ListTodo,
    MapPin,
    Package,
    Plus,
    ShieldAlert,
} from 'lucide-react';
import type { FormEvent } from 'react';
import { useEffect, useMemo, useState } from 'react';
import {
    CurrencyDisplay,
    DateDisplay,
    EmptyState,
    EvidenceGallery,
    FarmTypeBadge,
    Heading,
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
import { QuickDailyLogModal } from '@/components/farmops/QuickDailyLogModal';
import type {
    CycleTelemetry,
    EnterpriseSubtypeOption,
    HealthEventItem,
    InventoryItemRow,
    ProductionLogItem,
} from '@/components/farmops/types';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { routes } from '@/routes';
import type { FarmOperationPermissions, FarmOption } from '@/types';

type FarmUnitDetail = {
    id: number;
    name: string;
    unitType: string;
    unitTypeLabel: string;
    size: string | null;
    sizeUnit: string | null;
    capacity: string | null;
    status: string;
    waterSource: string | null;
    housingSystem: string | null;
    suitabilityNotes: string | null;
};

type FarmCycleDetail = {
    id: number;
    name: string;
    season: string | null;
    farmType: string;
    farmTypeLabel: string;
    enterpriseSubtype: string | null;
    enterpriseSubtypeLabel: string | null;
    breedOrVariety: string | null;
    productionMethod: string | null;
    plannedStartOn: string;
    plannedEndOn: string | null;
    actualStartOn: string | null;
    actualEndOn: string | null;
    expectedOutputQuantity: string | null;
    expectedOutputUnit: string | null;
    initialStockCount: number | null;
    currentStockCount: number | null;
    initialAverageWeightG: string | null;
    targetWeightG: string | null;
    currentGrowthStage: string | null;
    currentGrowthStageLabel: string | null;
    status: string;
    statusLabel: string;
    planVersion: number;
    planSummary: string | null;
    productionUnits: Array<{ id: number; name: string }>;
    commodities: Array<{ id: number; name: string; role: string }>;
    telemetry: CycleTelemetry;
};

type FarmShowProps = {
    permissions: FarmOperationPermissions;
    currency: string;
    farm: {
        id: number;
        name: string;
        farmType: string;
        farmTypeLabel: string;
        domain: string;
        location: string | null;
        status: string;
        registrationNumber: string | null;
        contactName: string | null;
        contactPhone: string | null;
        description: string | null;
        productionUnits: FarmUnitDetail[];
    };
    cycles: FarmCycleDetail[];
    recentLogs: ProductionLogItem[];
    recentActivities: Array<{
        id: number;
        activityDate: string;
        activityType: string;
        description: string;
        unitName: string | null;
        cycleName: string | null;
        statusLabel: string;
        recordedBy: string | null;
    }>;
    openTasks: Array<{
        id: number;
        title: string;
        dueOn: string;
        status: string;
        statusLabel: string;
        unitName: string | null;
        cycleName: string | null;
    }>;
    healthEvents: HealthEventItem[];
    inventoryItems: InventoryItemRow[];
    commodities: Array<{
        id: number;
        name: string;
        farmType: string;
        measurementUnit: string | null;
    }>;
    financeSummary: {
        spent: string;
        netSales: string;
        netMargin: string;
        harvestCount: number;
        scheduledHealthCount: number;
    } | null;
    options: {
        farmTypes: FarmOption[];
        enterpriseSubtypes: EnterpriseSubtypeOption[];
        productionUnitTypes: FarmOption[];
        productionCycleStatuses: FarmOption[];
        commodityRoles: FarmOption[];
        cropGrowthStages: FarmOption[];
        pestPressures: FarmOption[];
    };
};

type TabKey = 'overview' | 'cycles' | 'logs' | 'health' | 'stock';

export default function FarmShow({
    permissions,
    currency,
    farm,
    cycles,
    recentLogs,
    recentActivities,
    openTasks,
    healthEvents,
    inventoryItems,
    commodities,
    financeSummary,
    options,
}: FarmShowProps) {
    const { currentTeam } = usePage().props;
    const teamSlug = currentTeam?.slug ?? '';

    const [activeTab, setActiveTab] = useState<TabKey>('overview');
    const [editFarmOpen, setEditFarmOpen] = useState(false);
    const [unitModalOpen, setUnitModalOpen] = useState(false);
    const [editingUnit, setEditingUnit] = useState<FarmUnitDetail | null>(null);
    const [cycleModalOpen, setCycleModalOpen] = useState(false);
    const [quickLogOpen, setQuickLogOpen] = useState(false);

    useEffect(() => {
        setLayoutProps({
            breadcrumbs: [
                {
                    title: 'Dashboard',
                    href: teamSlug ? routes.dashboard(teamSlug) : '/',
                },
                {
                    title: 'Farms',
                    href: teamSlug ? routes.farms.index(teamSlug) : '/',
                },
                {
                    title: farm.name,
                    href: teamSlug ? routes.farms.show(teamSlug, farm.id) : '/',
                },
            ],
        });
    }, [teamSlug, farm.id, farm.name]);

    const activeCycles = useMemo(
        () =>
            cycles.filter(
                (c) => c.status === 'active' || c.status === 'planned',
            ),
        [cycles],
    );

    const farmForm = useForm({
        name: farm.name,
        farm_type: farm.farmType,
        location: farm.location ?? '',
        status: farm.status,
        registration_number: farm.registrationNumber ?? '',
        contact_name: farm.contactName ?? '',
        contact_phone: farm.contactPhone ?? '',
        description: farm.description ?? '',
    });

    const unitForm = useForm({
        name: '',
        unit_type: options.productionUnitTypes[0]?.value ?? 'pen',
        size: '',
        size_unit: 'sqm',
        capacity: '',
        status: 'available',
        water_source: '',
        housing_system: '',
        suitability_notes: '',
        return_to: 'farm',
    });

    const cycleForm = useForm({
        name: '',
        season: '',
        farm_type: farm.farmType,
        enterprise_subtype: '',
        breed_or_variety: '',
        production_method: '',
        planned_start_on: todayIso(),
        planned_end_on: '',
        expected_output_quantity: '',
        expected_output_unit: '',
        initial_stock_count: '',
        initial_average_weight_g: '',
        target_weight_g: '',
        current_growth_stage: '',
        status: 'active',
        plan_summary: '',
        production_unit_ids: farm.productionUnits[0]?.id
            ? [farm.productionUnits[0].id]
            : ([] as number[]),
        primary_commodity_id: commodities[0]?.id
            ? String(commodities[0].id)
            : '',
        secondary_commodity_id: '',
        return_to: 'farm',
    });

    const openCreateUnit = () => {
        setEditingUnit(null);
        unitForm.setData({
            name: '',
            unit_type: options.productionUnitTypes[0]?.value ?? 'pen',
            size: '',
            size_unit: 'sqm',
            capacity: '',
            status: 'available',
            water_source: '',
            housing_system: '',
            suitability_notes: '',
            return_to: 'farm',
        });
        setUnitModalOpen(true);
    };

    const openEditUnit = (unit: FarmUnitDetail) => {
        setEditingUnit(unit);
        unitForm.setData({
            name: unit.name,
            unit_type: unit.unitType,
            size: unit.size ?? '',
            size_unit: unit.sizeUnit ?? '',
            capacity: unit.capacity ?? '',
            status: unit.status,
            water_source: unit.waterSource ?? '',
            housing_system: unit.housingSystem ?? '',
            suitability_notes: unit.suitabilityNotes ?? '',
            return_to: 'farm',
        });
        setUnitModalOpen(true);
    };

    const submitFarmUpdate = (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();
        farmForm.patch(routes.farms.update(teamSlug, farm.id), {
            preserveScroll: true,
            onSuccess: () => setEditFarmOpen(false),
        });
    };

    const submitUnit = (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();

        const targetUrl = editingUnit
            ? routes.farms.productionUnits.update(
                  teamSlug,
                  farm.id,
                  editingUnit.id,
              )
            : routes.farms.productionUnits.store(teamSlug, farm.id);

        if (editingUnit) {
            unitForm.patch(targetUrl, {
                preserveScroll: true,
                onSuccess: () => setUnitModalOpen(false),
            });
        } else {
            unitForm.post(targetUrl, {
                preserveScroll: true,
                onSuccess: () => {
                    unitForm.reset();
                    setUnitModalOpen(false);
                },
            });
        }
    };

    const submitCycle = (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();
        cycleForm.transform((data) => ({
            ...data,
            enterprise_subtype: data.enterprise_subtype || null,
            current_growth_stage: data.current_growth_stage || null,
            planned_end_on: data.planned_end_on || null,
            expected_output_quantity: data.expected_output_quantity || null,
            initial_stock_count: data.initial_stock_count || null,
            initial_average_weight_g: data.initial_average_weight_g || null,
            target_weight_g: data.target_weight_g || null,
            secondary_commodity_id: data.secondary_commodity_id || null,
        }));
        cycleForm.post(routes.farms.productionCycles.store(teamSlug, farm.id), {
            preserveScroll: true,
            onSuccess: () => {
                cycleForm.reset();
                setCycleModalOpen(false);
            },
        });
    };

    const toggleCycleUnit = (id: number) => {
        const current = cycleForm.data.production_unit_ids;
        cycleForm.setData(
            'production_unit_ids',
            current.includes(id)
                ? current.filter((u) => u !== id)
                : [...current, id],
        );
    };

    const quickLogFarms = useMemo(
        () => [
            {
                id: farm.id,
                name: farm.name,
                farmType: farm.farmType,
                domain: farm.domain,
                productionUnits: farm.productionUnits.map((u) => ({
                    id: u.id,
                    name: u.name,
                })),
                activeCycles: activeCycles.map((c) => ({
                    id: c.id,
                    name: c.name,
                    currentGrowthStage: c.currentGrowthStage,
                })),
            },
        ],
        [farm, activeCycles],
    );

    const tabs: Array<{ key: TabKey; label: string }> = [
        { key: 'overview', label: `Overview (${farm.productionUnits.length})` },
        { key: 'cycles', label: `Cycles (${cycles.length})` },
        { key: 'logs', label: `Daily logs (${recentLogs.length})` },
        { key: 'health', label: `Health (${healthEvents.length})` },
        { key: 'stock', label: `Stock (${inventoryItems.length})` },
    ];

    return (
        <div className="flex flex-1 flex-col gap-6 p-4 md:p-6">
            <Head title={farm.name} />

            <PageHero
                eyebrow={farm.farmTypeLabel}
                title={farm.name}
                description={
                    farm.description ??
                    'Manage units, batches, daily logs, health events, and profitability.'
                }
                badges={
                    <>
                        <FarmTypeBadge
                            farmType={farm.farmType}
                            label={farm.farmTypeLabel}
                            className="border-white/25 bg-white/15 text-white"
                        />
                        <StatusBadge
                            label={farm.status}
                            tone={
                                farm.status === 'active'
                                    ? 'success'
                                    : 'secondary'
                            }
                        />
                    </>
                }
                actions={
                    <>
                        {permissions.canManageFieldWork &&
                            activeCycles.length > 0 && (
                                <Button
                                    type="button"
                                    className="bg-white text-[#1b4d3e] hover:bg-emerald-50"
                                    onClick={() => setQuickLogOpen(true)}
                                >
                                    <Plus className="mr-1.5 size-4" />
                                    Quick daily log
                                </Button>
                            )}
                        {permissions.canManageFarmOperations && (
                            <Button
                                type="button"
                                variant="outline"
                                className="border-white/25 bg-white/10 text-white hover:bg-white/20 hover:text-white"
                                onClick={() => setEditFarmOpen(true)}
                            >
                                <Edit className="mr-1.5 size-4" />
                                Edit farm
                            </Button>
                        )}
                    </>
                }
                metrics={
                    <>
                        <div className="px-5 py-3.5 sm:px-7">
                            <span className="block text-xs text-emerald-200/80">
                                Units
                            </span>
                            <strong className="mt-0.5 block text-lg font-semibold tabular-nums">
                                {farm.productionUnits.length}
                            </strong>
                        </div>
                        <div className="border-l border-white/15 px-5 py-3.5 sm:px-7">
                            <span className="block text-xs text-emerald-200/80">
                                Cycles
                            </span>
                            <strong className="mt-0.5 block text-lg font-semibold tabular-nums">
                                {cycles.length}
                            </strong>
                        </div>
                        {financeSummary ? (
                            <>
                                <div className="border-t border-white/15 px-5 py-3.5 sm:border-t-0 sm:border-l sm:px-7">
                                    <span className="block text-xs text-emerald-200/80">
                                        Net sales
                                    </span>
                                    <strong className="mt-0.5 block text-lg font-semibold tabular-nums">
                                        <CurrencyDisplay
                                            amount={financeSummary.netSales}
                                            currency={currency}
                                        />
                                    </strong>
                                </div>
                                <div className="border-t border-l border-white/15 px-5 py-3.5 sm:border-t-0 sm:px-7">
                                    <span className="block text-xs text-emerald-200/80">
                                        Net margin
                                    </span>
                                    <strong className="mt-0.5 block text-lg font-semibold tabular-nums">
                                        <CurrencyDisplay
                                            amount={financeSummary.netMargin}
                                            currency={currency}
                                        />
                                    </strong>
                                </div>
                            </>
                        ) : (
                            <>
                                <div className="border-t border-white/15 px-5 py-3.5 sm:border-t-0 sm:border-l sm:px-7">
                                    <span className="block text-xs text-emerald-200/80">
                                        Open tasks
                                    </span>
                                    <strong className="mt-0.5 block text-lg font-semibold tabular-nums">
                                        {openTasks.length}
                                    </strong>
                                </div>
                                <div className="border-t border-l border-white/15 px-5 py-3.5 sm:border-t-0 sm:px-7">
                                    <span className="block text-xs text-emerald-200/80">
                                        Recent logs
                                    </span>
                                    <strong className="mt-0.5 block text-lg font-semibold tabular-nums">
                                        {recentLogs.length}
                                    </strong>
                                </div>
                            </>
                        )}
                    </>
                }
            />

            {/* Sub-navigation Tabs */}
            <div className="flex items-center gap-1 overflow-x-auto border-b pb-px">
                {tabs.map((tab) => (
                    <button
                        key={tab.key}
                        type="button"
                        onClick={() => setActiveTab(tab.key)}
                        className={`shrink-0 border-b-2 px-4 py-2.5 text-sm font-medium transition-colors ${
                            activeTab === tab.key
                                ? 'border-primary text-primary'
                                : 'border-transparent text-muted-foreground hover:text-foreground'
                        }`}
                    >
                        {tab.label}
                    </button>
                ))}
            </div>

            {/* Tab: Overview */}
            {activeTab === 'overview' && (
                <section className="space-y-6">
                    <div className="grid gap-4 lg:grid-cols-3">
                        <div className="space-y-2 rounded-2xl border bg-card p-5 text-sm">
                            <h2 className="font-semibold">Site details</h2>
                            <p className="flex items-center gap-1.5 text-muted-foreground">
                                <MapPin className="size-4 shrink-0" />
                                {farm.location ?? 'No location set'}
                            </p>
                            {farm.registrationNumber && (
                                <p className="text-muted-foreground">
                                    Reg #: {farm.registrationNumber}
                                </p>
                            )}
                            {farm.contactName && (
                                <p className="text-muted-foreground">
                                    Manager: {farm.contactName}
                                    {farm.contactPhone
                                        ? ` (${farm.contactPhone})`
                                        : ''}
                                </p>
                            )}
                        </div>

                        <div className="space-y-3 rounded-2xl border bg-card p-5 lg:col-span-2">
                            <div className="flex items-center justify-between gap-2">
                                <Heading
                                    variant="small"
                                    title="Production units"
                                    description="Houses, pens, ponds, tanks, or plots on this farm"
                                />
                                {permissions.canManageFarmOperations && (
                                    <Button
                                        type="button"
                                        size="sm"
                                        variant="outline"
                                        onClick={openCreateUnit}
                                    >
                                        <Plus className="mr-1 size-3.5" />
                                        Add unit
                                    </Button>
                                )}
                            </div>
                            {farm.productionUnits.length > 0 ? (
                                <div className="grid gap-3 sm:grid-cols-2">
                                    {farm.productionUnits.map((unit) => (
                                        <div
                                            key={unit.id}
                                            className="flex flex-col justify-between rounded-xl border bg-muted/20 p-3.5 text-sm"
                                        >
                                            <div className="flex items-start justify-between gap-2">
                                                <div>
                                                    <p className="font-semibold">
                                                        {unit.name}
                                                    </p>
                                                    <p className="text-xs text-muted-foreground">
                                                        {unit.unitTypeLabel}
                                                        {unit.size
                                                            ? ` · ${unit.size} ${unit.sizeUnit ?? ''}`
                                                            : ''}
                                                    </p>
                                                </div>
                                                <Badge variant="outline">
                                                    {unit.status}
                                                </Badge>
                                            </div>
                                            <div className="mt-2 flex items-center justify-between text-xs text-muted-foreground">
                                                <span>
                                                    {unit.capacity ??
                                                        unit.waterSource ??
                                                        unit.housingSystem ??
                                                        'No capacity note'}
                                                </span>
                                                {permissions.canManageFarmOperations && (
                                                    <Button
                                                        type="button"
                                                        size="sm"
                                                        variant="ghost"
                                                        className="h-7 px-2 text-xs"
                                                        onClick={() =>
                                                            openEditUnit(unit)
                                                        }
                                                    >
                                                        Edit
                                                    </Button>
                                                )}
                                            </div>
                                        </div>
                                    ))}
                                </div>
                            ) : (
                                <p className="text-sm text-muted-foreground">
                                    No units added yet.
                                </p>
                            )}
                        </div>
                    </div>

                    <div className="grid gap-6 xl:grid-cols-2">
                        <div className="space-y-3 rounded-2xl border bg-card p-5">
                            <div className="flex items-center gap-2">
                                <ListTodo className="size-4 text-primary" />
                                <Heading
                                    variant="small"
                                    title="Open tasks"
                                    description="Upcoming work assigned to this farm"
                                />
                            </div>
                            {openTasks.length > 0 ? (
                                <div className="space-y-2">
                                    {openTasks.map((task) => (
                                        <div
                                            key={task.id}
                                            className="flex items-center justify-between gap-3 rounded-xl border p-3 text-sm"
                                        >
                                            <div>
                                                <p className="font-medium">
                                                    {task.title}
                                                </p>
                                                <p className="text-xs text-muted-foreground">
                                                    Due{' '}
                                                    <DateDisplay
                                                        value={task.dueOn}
                                                    />
                                                    {task.cycleName
                                                        ? ` · ${task.cycleName}`
                                                        : ''}
                                                </p>
                                            </div>
                                            <Badge variant="secondary">
                                                {task.statusLabel}
                                            </Badge>
                                        </div>
                                    ))}
                                </div>
                            ) : (
                                <p className="text-sm text-muted-foreground">
                                    No open tasks for this farm.
                                </p>
                            )}
                        </div>

                        <div className="space-y-3 rounded-2xl border bg-card p-5">
                            <div className="flex items-center gap-2">
                                <ClipboardList className="size-4 text-primary" />
                                <Heading
                                    variant="small"
                                    title="Recent diary entries"
                                    description="Latest operational activities"
                                />
                            </div>
                            {recentActivities.length > 0 ? (
                                <div className="space-y-2">
                                    {recentActivities.map((activity) => (
                                        <div
                                            key={activity.id}
                                            className="space-y-1 rounded-xl border p-3 text-sm"
                                        >
                                            <div className="flex items-center justify-between gap-2">
                                                <span className="font-medium">
                                                    {activity.activityType}
                                                </span>
                                                <span className="text-xs text-muted-foreground">
                                                    <DateDisplay
                                                        value={
                                                            activity.activityDate
                                                        }
                                                    />
                                                </span>
                                            </div>
                                            <p className="text-xs text-muted-foreground">
                                                {activity.description}
                                            </p>
                                        </div>
                                    ))}
                                </div>
                            ) : (
                                <p className="text-sm text-muted-foreground">
                                    No recent activities recorded.
                                </p>
                            )}
                        </div>
                    </div>
                </section>
            )}

            {/* Tab: Cycles */}
            {activeTab === 'cycles' && (
                <section className="space-y-4">
                    <div className="flex items-center justify-between">
                        <h2 className="text-base font-semibold">
                            Production cycles
                        </h2>
                        {permissions.canManageFarmOperations && (
                            <Button
                                type="button"
                                size="sm"
                                disabled={
                                    farm.productionUnits.length === 0 ||
                                    commodities.length === 0
                                }
                                onClick={() => setCycleModalOpen(true)}
                            >
                                <Plus className="mr-1.5 size-4" />
                                New cycle
                            </Button>
                        )}
                    </div>

                    {cycles.length === 0 ? (
                        <EmptyState
                            title="No production cycles yet"
                            description="Start a batch or growing season to track daily feed, water quality, health, and profitability."
                            icon={Activity}
                        />
                    ) : (
                        <div className="grid gap-4 md:grid-cols-2">
                            {cycles.map((cycle) => (
                                <article
                                    key={cycle.id}
                                    className="flex flex-col justify-between rounded-2xl border bg-card p-5 shadow-xs"
                                >
                                    <div className="space-y-3">
                                        <div className="flex items-start justify-between gap-2">
                                            <div>
                                                <Link
                                                    href={routes.farms.productionCycles.show(
                                                        teamSlug,
                                                        farm.id,
                                                        cycle.id,
                                                    )}
                                                    className="text-base font-semibold hover:text-primary hover:underline"
                                                >
                                                    {cycle.name}
                                                </Link>
                                                <p className="text-xs text-muted-foreground">
                                                    Started{' '}
                                                    <DateDisplay
                                                        value={
                                                            cycle.plannedStartOn
                                                        }
                                                    />
                                                    {cycle.enterpriseSubtypeLabel
                                                        ? ` · ${cycle.enterpriseSubtypeLabel}`
                                                        : ''}
                                                </p>
                                            </div>
                                            <StatusBadge
                                                label={cycle.statusLabel}
                                                tone={
                                                    cycle.status === 'active'
                                                        ? 'success'
                                                        : 'secondary'
                                                }
                                            />
                                        </div>

                                        <div className="grid grid-cols-3 gap-2 rounded-xl bg-muted/40 p-3 text-xs">
                                            <div>
                                                <span className="text-muted-foreground">
                                                    Age
                                                </span>
                                                <p className="font-semibold tabular-nums">
                                                    {cycle.telemetry.ageDays}d
                                                </p>
                                            </div>
                                            <div>
                                                <span className="text-muted-foreground">
                                                    Live stock
                                                </span>
                                                <p className="font-semibold tabular-nums">
                                                    {cycle.currentStockCount !==
                                                    null
                                                        ? cycle.currentStockCount.toLocaleString()
                                                        : '—'}
                                                </p>
                                            </div>
                                            <div>
                                                <span className="text-muted-foreground">
                                                    Logs
                                                </span>
                                                <p className="font-semibold tabular-nums">
                                                    {cycle.telemetry.logCount}
                                                </p>
                                            </div>
                                        </div>
                                    </div>

                                    <div className="mt-4 flex items-center justify-between border-t pt-3">
                                        <span className="text-xs text-muted-foreground">
                                            {cycle.productionUnits
                                                .map((u) => u.name)
                                                .join(', ')}
                                        </span>
                                        <Link
                                            href={routes.farms.productionCycles.show(
                                                teamSlug,
                                                farm.id,
                                                cycle.id,
                                            )}
                                            className="inline-flex shrink-0 items-center gap-1 text-xs font-medium text-primary hover:underline"
                                        >
                                            Open cycle
                                            <ArrowRight className="size-3.5" />
                                        </Link>
                                    </div>
                                </article>
                            ))}
                        </div>
                    )}
                </section>
            )}

            {/* Tab: Daily Logs */}
            {activeTab === 'logs' && (
                <section className="space-y-3">
                    {recentLogs.length === 0 ? (
                        <EmptyState
                            title="No daily production logs yet"
                            description="Record feed, mortality, eggs, water quality, or crop scouting entries to unlock live telemetry."
                            icon={ClipboardList}
                        />
                    ) : (
                        <div className="space-y-3">
                            {recentLogs.map((log) => (
                                <article
                                    key={log.id}
                                    className="space-y-2 rounded-xl border bg-card p-4 text-sm"
                                >
                                    <div className="flex flex-wrap items-start justify-between gap-2">
                                        <div>
                                            <p className="font-semibold">
                                                <DateDisplay
                                                    value={log.logDate}
                                                />{' '}
                                                · {log.domainLabel}
                                            </p>
                                            <p className="text-xs text-muted-foreground">
                                                {log.productionCycleName ?? '—'}
                                                {log.productionUnitName
                                                    ? ` / ${log.productionUnitName}`
                                                    : ''}
                                                {log.recordedBy
                                                    ? ` · by ${log.recordedBy}`
                                                    : ''}
                                            </p>
                                        </div>
                                        <div className="flex flex-wrap gap-1.5 text-xs">
                                            {log.mortalityCount > 0 && (
                                                <StatusBadge
                                                    label={`${log.mortalityCount} mortality`}
                                                    tone="danger"
                                                />
                                            )}
                                            {log.feedUsedKg && (
                                                <Badge variant="outline">
                                                    {log.feedUsedKg} kg feed
                                                </Badge>
                                            )}
                                            {log.eggsCollected !== null && (
                                                <Badge variant="outline">
                                                    {log.eggsCollected} eggs
                                                </Badge>
                                            )}
                                            {log.dissolvedOxygenMgL && (
                                                <Badge variant="outline">
                                                    DO {log.dissolvedOxygenMgL}
                                                </Badge>
                                            )}
                                        </div>
                                    </div>
                                    {log.notes && (
                                        <p className="text-xs text-muted-foreground">
                                            {log.notes}
                                        </p>
                                    )}
                                    {log.evidence.length > 0 && (
                                        <EvidenceGallery
                                            items={log.evidence}
                                            compact
                                        />
                                    )}
                                </article>
                            ))}
                        </div>
                    )}
                </section>
            )}

            {/* Tab: Health */}
            {activeTab === 'health' && (
                <section className="space-y-3">
                    {healthEvents.length === 0 ? (
                        <EmptyState
                            title="No health events for this farm"
                            description="Schedule vaccinations, treatments, or biosecurity events from the Health page or cycle presets."
                            icon={HeartPulse}
                        />
                    ) : (
                        <div className="space-y-2.5">
                            {healthEvents.map((ev) => (
                                <article
                                    key={ev.id}
                                    className="flex flex-wrap items-center justify-between gap-3 rounded-xl border bg-card p-4 text-sm"
                                >
                                    <div className="space-y-1">
                                        <div className="flex flex-wrap items-center gap-2">
                                            <p className="font-semibold">
                                                {ev.title}
                                            </p>
                                            {ev.isUnderWithdrawal && (
                                                <span className="inline-flex items-center gap-1 rounded-full bg-amber-100 px-2 py-0.5 text-xs font-medium text-amber-900 dark:bg-amber-950/60 dark:text-amber-300">
                                                    <ShieldAlert className="size-3" />
                                                    Withdrawal until{' '}
                                                    {ev.withdrawalEndsOn}
                                                </span>
                                            )}
                                        </div>
                                        <p className="text-xs text-muted-foreground">
                                            {ev.eventTypeLabel} ·{' '}
                                            <DateDisplay
                                                value={ev.scheduledOn}
                                            />
                                            {ev.productionCycleName
                                                ? ` · ${ev.productionCycleName}`
                                                : ''}
                                        </p>
                                    </div>
                                    <StatusBadge
                                        label={ev.statusLabel}
                                        tone={
                                            ev.status === 'completed'
                                                ? 'success'
                                                : 'info'
                                        }
                                    />
                                </article>
                            ))}
                        </div>
                    )}
                </section>
            )}

            {/* Tab: Stock */}
            {activeTab === 'stock' && (
                <section className="space-y-3">
                    {inventoryItems.length === 0 ? (
                        <EmptyState
                            title="No stock items assigned"
                            description="Add feed bags, medication, seeds, or fertilizer in Stock & Feed."
                            icon={Package}
                        />
                    ) : (
                        <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
                            {inventoryItems.map((item) => (
                                <article
                                    key={item.id}
                                    className="space-y-2 rounded-xl border bg-card p-4 text-sm"
                                >
                                    <div className="flex items-start justify-between gap-2">
                                        <div>
                                            <p className="font-semibold">
                                                {item.name}
                                            </p>
                                            <p className="text-xs text-muted-foreground">
                                                {item.categoryLabel}
                                            </p>
                                        </div>
                                        {item.isLowStock && (
                                            <StatusBadge
                                                label="Low stock"
                                                tone="warning"
                                            />
                                        )}
                                    </div>
                                    <p className="text-base font-semibold tabular-nums">
                                        {item.currentQuantity} {item.unit}
                                    </p>
                                    <p className="text-xs text-muted-foreground">
                                        Reorder at {item.reorderLevel}{' '}
                                        {item.unit}
                                    </p>
                                </article>
                            ))}
                        </div>
                    )}
                </section>
            )}

            {/* Edit Farm Slide-Over */}
            <SlideOverForm
                open={editFarmOpen}
                onOpenChange={setEditFarmOpen}
                title="Edit farm"
            >
                <form onSubmit={submitFarmUpdate} className="grid gap-4">
                    <div className="grid gap-1.5">
                        <Label htmlFor="edit-farm-name">Farm name</Label>
                        <Input
                            id="edit-farm-name"
                            value={farmForm.data.name}
                            onChange={(e) =>
                                farmForm.setData('name', e.target.value)
                            }
                            required
                        />
                        <InputError message={farmForm.errors.name} />
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="edit-farm-type">Farm type</Label>
                        <select
                            id="edit-farm-type"
                            value={farmForm.data.farm_type}
                            onChange={(e) =>
                                farmForm.setData('farm_type', e.target.value)
                            }
                            className={nativeSelectClass}
                        >
                            {options.farmTypes.map((opt) => (
                                <option key={opt.value} value={opt.value}>
                                    {opt.label}
                                </option>
                            ))}
                        </select>
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="edit-farm-status">Status</Label>
                        <select
                            id="edit-farm-status"
                            value={farmForm.data.status}
                            onChange={(e) =>
                                farmForm.setData('status', e.target.value)
                            }
                            className={nativeSelectClass}
                        >
                            <option value="active">Active</option>
                            <option value="inactive">Inactive</option>
                            <option value="archived">Archived</option>
                        </select>
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="edit-farm-location">Location</Label>
                        <Input
                            id="edit-farm-location"
                            value={farmForm.data.location}
                            onChange={(e) =>
                                farmForm.setData('location', e.target.value)
                            }
                        />
                    </div>
                    <div className="grid gap-4 sm:grid-cols-2">
                        <div className="grid gap-1.5">
                            <Label htmlFor="edit-farm-contact">
                                Contact name
                            </Label>
                            <Input
                                id="edit-farm-contact"
                                value={farmForm.data.contact_name}
                                onChange={(e) =>
                                    farmForm.setData(
                                        'contact_name',
                                        e.target.value,
                                    )
                                }
                            />
                        </div>
                        <div className="grid gap-1.5">
                            <Label htmlFor="edit-farm-phone">
                                Contact phone
                            </Label>
                            <Input
                                id="edit-farm-phone"
                                value={farmForm.data.contact_phone}
                                onChange={(e) =>
                                    farmForm.setData(
                                        'contact_phone',
                                        e.target.value,
                                    )
                                }
                            />
                        </div>
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="edit-farm-desc">Description</Label>
                        <textarea
                            id="edit-farm-desc"
                            rows={2}
                            value={farmForm.data.description}
                            onChange={(e) =>
                                farmForm.setData('description', e.target.value)
                            }
                            className={nativeTextareaClass}
                        />
                    </div>
                    <Button type="submit" disabled={farmForm.processing}>
                        Save changes
                    </Button>
                </form>
            </SlideOverForm>

            {/* Unit Slide-Over */}
            <SlideOverForm
                open={unitModalOpen}
                onOpenChange={setUnitModalOpen}
                title={
                    editingUnit ? 'Edit production unit' : 'Add production unit'
                }
            >
                <form onSubmit={submitUnit} className="grid gap-4">
                    <div className="grid gap-1.5">
                        <Label htmlFor="show-unit-name">Unit name</Label>
                        <Input
                            id="show-unit-name"
                            value={unitForm.data.name}
                            onChange={(e) =>
                                unitForm.setData('name', e.target.value)
                            }
                            required
                        />
                        <InputError message={unitForm.errors.name} />
                    </div>
                    <div className="grid grid-cols-2 gap-3">
                        <div className="grid gap-1.5">
                            <Label htmlFor="show-unit-type">Type</Label>
                            <select
                                id="show-unit-type"
                                value={unitForm.data.unit_type}
                                onChange={(e) =>
                                    unitForm.setData(
                                        'unit_type',
                                        e.target.value,
                                    )
                                }
                                className={nativeSelectClass}
                            >
                                {options.productionUnitTypes.map((opt) => (
                                    <option key={opt.value} value={opt.value}>
                                        {opt.label}
                                    </option>
                                ))}
                            </select>
                        </div>
                        <div className="grid gap-1.5">
                            <Label htmlFor="show-unit-status">Status</Label>
                            <select
                                id="show-unit-status"
                                value={unitForm.data.status}
                                onChange={(e) =>
                                    unitForm.setData('status', e.target.value)
                                }
                                className={nativeSelectClass}
                            >
                                <option value="available">Available</option>
                                <option value="in_use">In use</option>
                                <option value="resting">Resting</option>
                                <option value="maintenance">Maintenance</option>
                                <option value="retired">Retired</option>
                            </select>
                        </div>
                    </div>
                    <div className="grid grid-cols-2 gap-3">
                        <div className="grid gap-1.5">
                            <Label htmlFor="show-unit-size">Size</Label>
                            <Input
                                id="show-unit-size"
                                type="number"
                                step="0.01"
                                min="0"
                                value={unitForm.data.size}
                                onChange={(e) =>
                                    unitForm.setData('size', e.target.value)
                                }
                            />
                        </div>
                        <div className="grid gap-1.5">
                            <Label htmlFor="show-unit-size-unit">
                                Size unit
                            </Label>
                            <Input
                                id="show-unit-size-unit"
                                value={unitForm.data.size_unit}
                                onChange={(e) =>
                                    unitForm.setData(
                                        'size_unit',
                                        e.target.value,
                                    )
                                }
                            />
                        </div>
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="show-unit-capacity">Capacity</Label>
                        <Input
                            id="show-unit-capacity"
                            value={unitForm.data.capacity}
                            onChange={(e) =>
                                unitForm.setData('capacity', e.target.value)
                            }
                        />
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="show-unit-water">Water source</Label>
                        <Input
                            id="show-unit-water"
                            value={unitForm.data.water_source}
                            onChange={(e) =>
                                unitForm.setData('water_source', e.target.value)
                            }
                        />
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="show-unit-housing">
                            Housing system
                        </Label>
                        <Input
                            id="show-unit-housing"
                            value={unitForm.data.housing_system}
                            onChange={(e) =>
                                unitForm.setData(
                                    'housing_system',
                                    e.target.value,
                                )
                            }
                        />
                    </div>
                    <Button type="submit" disabled={unitForm.processing}>
                        {editingUnit ? 'Save unit' : 'Add unit'}
                    </Button>
                </form>
            </SlideOverForm>

            {/* New Cycle Slide-Over */}
            <SlideOverForm
                open={cycleModalOpen}
                onOpenChange={setCycleModalOpen}
                title="Create production cycle"
                wide
            >
                <form
                    onSubmit={submitCycle}
                    className="grid gap-4 sm:grid-cols-2"
                >
                    <div className="grid gap-1.5">
                        <Label htmlFor="show-cycle-name">Cycle name</Label>
                        <Input
                            id="show-cycle-name"
                            value={cycleForm.data.name}
                            onChange={(e) =>
                                cycleForm.setData('name', e.target.value)
                            }
                            required
                        />
                        <InputError message={cycleForm.errors.name} />
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="show-cycle-season">Season</Label>
                        <Input
                            id="show-cycle-season"
                            value={cycleForm.data.season}
                            onChange={(e) =>
                                cycleForm.setData('season', e.target.value)
                            }
                        />
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="show-cycle-start">Planned start</Label>
                        <Input
                            id="show-cycle-start"
                            type="date"
                            value={cycleForm.data.planned_start_on}
                            onChange={(e) =>
                                cycleForm.setData(
                                    'planned_start_on',
                                    e.target.value,
                                )
                            }
                            required
                        />
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="show-cycle-end">Planned end</Label>
                        <Input
                            id="show-cycle-end"
                            type="date"
                            value={cycleForm.data.planned_end_on}
                            onChange={(e) =>
                                cycleForm.setData(
                                    'planned_end_on',
                                    e.target.value,
                                )
                            }
                        />
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="show-cycle-commodity">
                            Primary commodity
                        </Label>
                        <select
                            id="show-cycle-commodity"
                            value={cycleForm.data.primary_commodity_id}
                            onChange={(e) =>
                                cycleForm.setData(
                                    'primary_commodity_id',
                                    e.target.value,
                                )
                            }
                            className={nativeSelectClass}
                            required
                        >
                            {commodities.map((c) => (
                                <option key={c.id} value={String(c.id)}>
                                    {c.name}
                                </option>
                            ))}
                        </select>
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="show-cycle-stock">Initial stock</Label>
                        <Input
                            id="show-cycle-stock"
                            type="number"
                            min="0"
                            value={cycleForm.data.initial_stock_count}
                            onChange={(e) =>
                                cycleForm.setData(
                                    'initial_stock_count',
                                    e.target.value,
                                )
                            }
                        />
                    </div>
                    <div className="grid gap-2 sm:col-span-2">
                        <Label>Assigned units</Label>
                        <div className="flex flex-wrap gap-2">
                            {farm.productionUnits.map((unit) => {
                                const selected =
                                    cycleForm.data.production_unit_ids.includes(
                                        unit.id,
                                    );

                                return (
                                    <button
                                        key={unit.id}
                                        type="button"
                                        onClick={() => toggleCycleUnit(unit.id)}
                                        className={`rounded-full border px-3 py-1 text-xs font-medium ${
                                            selected
                                                ? 'border-primary bg-primary text-primary-foreground'
                                                : 'bg-card text-muted-foreground hover:bg-accent'
                                        }`}
                                    >
                                        {unit.name}
                                    </button>
                                );
                            })}
                        </div>
                        <InputError
                            message={cycleForm.errors.production_unit_ids}
                        />
                    </div>
                    <div className="sm:col-span-2">
                        <Button type="submit" disabled={cycleForm.processing}>
                            Create cycle
                        </Button>
                    </div>
                </form>
            </SlideOverForm>

            {quickLogOpen && teamSlug && (
                <QuickDailyLogModal
                    open={quickLogOpen}
                    onOpenChange={setQuickLogOpen}
                    teamSlug={teamSlug}
                    farms={quickLogFarms}
                    inventoryItems={inventoryItems}
                    growthStages={options.cropGrowthStages}
                    pestPressures={options.pestPressures}
                    initialFarmId={farm.id}
                />
            )}
        </div>
    );
}
