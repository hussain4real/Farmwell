import { Head, Link, setLayoutProps, useForm, usePage } from '@inertiajs/react';
import {
    AlertTriangle,
    ArrowRight,
    CalendarDays,
    ClipboardList,
    MapPin,
    Plus,
    PlusCircle,
    Search,
    Sprout,
    Tractor,
} from 'lucide-react';
import type { FormEvent } from 'react';
import { useEffect, useMemo, useState } from 'react';
import {
    DateDisplay,
    EmptyState,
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
import type { EnterpriseSubtypeOption } from '@/components/farmops/types';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { routes } from '@/routes';
import type {
    Commodity,
    Farm,
    FarmInvestorAgreement,
    FarmOperationOptions,
    FarmOperationPermissions,
    FarmOption,
    FarmStats,
    ProductionPlanChange,
} from '@/types';

type FarmsIndexProps = {
    permissions: FarmOperationPermissions;
    stats: FarmStats;
    farms: Farm[];
    commodities: Commodity[];
    investorAgreements: FarmInvestorAgreement[];
    latestPlanChanges: ProductionPlanChange[];
    options: Pick<
        FarmOperationOptions,
        | 'farmTypes'
        | 'productionUnitTypes'
        | 'productionCycleStatuses'
        | 'commodityRoles'
        | 'planChangeTypes'
        | 'investorVisibilityStatuses'
    > & {
        enterpriseSubtypes?: EnterpriseSubtypeOption[];
        cropGrowthStages?: FarmOption[];
    };
};

type ActiveSlideOver =
    'farm' | 'commodity' | 'unit' | 'cycle' | 'planChange' | null;

export default function FarmsIndex({
    permissions,
    stats,
    farms,
    commodities,
    investorAgreements,
    latestPlanChanges,
    options,
}: FarmsIndexProps) {
    const { currentTeam, currentTeamFeatures } = usePage().props;
    const teamSlug = currentTeam?.slug ?? '';
    const investorMode = currentTeamFeatures?.investorMode === true;
    const canAddFarm = currentTeamFeatures?.canAddFarm !== false;

    const [activeForm, setActiveForm] = useState<ActiveSlideOver>(null);
    const [typeFilter, setTypeFilter] = useState('all');
    const [searchQuery, setSearchQuery] = useState('');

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
            ],
        });
    }, [teamSlug]);

    const filteredFarms = useMemo(
        () =>
            farms.filter((farm) => {
                if (typeFilter !== 'all' && farm.farmType !== typeFilter) {
                    return false;
                }

                const q = searchQuery.trim().toLowerCase();

                if (
                    q &&
                    !farm.name.toLowerCase().includes(q) &&
                    !(farm.location ?? '').toLowerCase().includes(q)
                ) {
                    return false;
                }

                return true;
            }),
        [farms, typeFilter, searchQuery],
    );

    const cycleTargets = useMemo(
        () =>
            farms.flatMap((farm) =>
                farm.productionCycles.map((cycle) => ({
                    key: `${farm.id}:${cycle.id}`,
                    farmId: farm.id,
                    cycleId: cycle.id,
                    label: `${farm.name} / ${cycle.name}`,
                })),
            ),
        [farms],
    );

    const farmForm = useForm({
        name: '',
        farm_type: options.farmTypes[0]?.value ?? 'crop',
        location: '',
        status: 'active',
        registration_number: '',
        contact_name: '',
        contact_phone: '',
        description: '',
    });

    const commodityForm = useForm({
        name: '',
        farm_type: options.farmTypes[0]?.value ?? 'crop',
        measurement_unit: '',
        notes: '',
    });

    const unitForm = useForm({
        farm_id: farms[0]?.id ? String(farms[0].id) : '',
        name: '',
        unit_type: options.productionUnitTypes[0]?.value ?? 'field',
        size: '',
        size_unit: 'acres',
        capacity: '',
        status: 'available',
        water_source: '',
        housing_system: '',
    });

    const cycleForm = useForm({
        farm_id: farms[0]?.id ? String(farms[0].id) : '',
        name: '',
        season: '',
        farm_type: farms[0]?.farmType ?? options.farmTypes[0]?.value ?? 'crop',
        enterprise_subtype: '',
        breed_or_variety: '',
        production_method: '',
        planned_start_on: todayIso(),
        planned_end_on: '',
        expected_output_quantity: '',
        expected_output_unit: '',
        initial_stock_count: '',
        target_weight_g: '',
        current_growth_stage: '',
        status: 'planned',
        plan_summary: '',
        production_unit_ids: [] as number[],
        primary_commodity_id: commodities[0]?.id
            ? String(commodities[0].id)
            : '',
        secondary_commodity_id: '',
    });

    const planChangeForm = useForm({
        target: cycleTargets[0]?.key ?? '',
        change_type: options.planChangeTypes[0]?.value ?? 'other',
        reason: '',
        impact: '',
        investor_agreement_id: '',
        investor_visibility_status: 'private',
        investor_safe_summary: '',
    });

    const selectedCycleFarm = useMemo(
        () => farms.find((f) => String(f.id) === cycleForm.data.farm_id),
        [farms, cycleForm.data.farm_id],
    );

    const toggleUnitId = (unitId: number) => {
        const current = cycleForm.data.production_unit_ids;
        cycleForm.setData(
            'production_unit_ids',
            current.includes(unitId)
                ? current.filter((id) => id !== unitId)
                : [...current, unitId],
        );
    };

    const submitFarm = (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();
        farmForm.post(routes.farms.store(teamSlug), {
            preserveScroll: true,
            onSuccess: () => {
                farmForm.reset();
                setActiveForm(null);
            },
        });
    };

    const submitCommodity = (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();
        commodityForm.post(routes.commodities.store(teamSlug), {
            preserveScroll: true,
            onSuccess: () => {
                commodityForm.reset();
                setActiveForm(null);
            },
        });
    };

    const submitUnit = (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();

        if (!unitForm.data.farm_id) {
            return;
        }

        unitForm.post(
            routes.farms.productionUnits.store(teamSlug, unitForm.data.farm_id),
            {
                preserveScroll: true,
                onSuccess: () => {
                    unitForm.reset();
                    setActiveForm(null);
                },
            },
        );
    };

    const submitCycle = (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();

        if (!cycleForm.data.farm_id) {
            return;
        }

        cycleForm.transform((data) => ({
            ...data,
            expected_output_quantity: data.expected_output_quantity || null,
            initial_stock_count: data.initial_stock_count || null,
            target_weight_g: data.target_weight_g || null,
            enterprise_subtype: data.enterprise_subtype || null,
            current_growth_stage: data.current_growth_stage || null,
            planned_end_on: data.planned_end_on || null,
            secondary_commodity_id: data.secondary_commodity_id || null,
        }));

        cycleForm.post(
            routes.farms.productionCycles.store(
                teamSlug,
                cycleForm.data.farm_id,
            ),
            {
                preserveScroll: true,
                onSuccess: () => {
                    cycleForm.reset();
                    setActiveForm(null);
                },
            },
        );
    };

    const submitPlanChange = (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();
        const [farmId, cycleId] = planChangeForm.data.target.split(':');

        if (!farmId || !cycleId) {
            return;
        }

        planChangeForm.transform((data) => ({
            ...data,
            investor_agreement_id: data.investor_agreement_id || null,
            investor_safe_summary: data.investor_safe_summary || null,
        }));

        planChangeForm.post(
            routes.farms.productionCycles.planChangesStore(
                teamSlug,
                farmId,
                cycleId,
            ),
            {
                preserveScroll: true,
                onSuccess: () => {
                    planChangeForm.reset();
                    setActiveForm(null);
                },
            },
        );
    };

    const cycleAgreements = useMemo(() => {
        const [farmId] = planChangeForm.data.target.split(':');

        if (!farmId) {
            return investorAgreements;
        }

        return investorAgreements.filter((a) => String(a.farmId) === farmId);
    }, [investorAgreements, planChangeForm.data.target]);

    return (
        <div className="flex flex-1 flex-col gap-6 p-4 md:p-6">
            <Head title="Farms & Cycles" />

            <PageHero
                eyebrow="Farm Operations"
                title="Farms & Production Cycles"
                description="Manage houses, ponds, fields, batches, commodities, and plan changes across your workspace."
                actions={
                    permissions.canManageFarmOperations && (
                        <>
                            {teamSlug && (
                                <Link
                                    href={routes.onboarding.index(teamSlug)}
                                    className="inline-flex h-9 items-center justify-center gap-1.5 rounded-md border border-white/25 bg-white/10 px-4 text-sm font-medium text-white hover:bg-white/20"
                                >
                                    <PlusCircle className="size-4" />
                                    Guided setup
                                </Link>
                            )}
                            <Button
                                type="button"
                                disabled={!canAddFarm}
                                className="bg-white text-[#1b4d3e] hover:bg-emerald-50"
                                onClick={() => setActiveForm('farm')}
                            >
                                <Plus className="mr-1.5 size-4" />
                                New farm
                            </Button>
                        </>
                    )
                }
                metrics={
                    <>
                        <div className="px-5 py-3.5 sm:px-7">
                            <span className="block text-xs text-emerald-200/80">
                                Farms
                            </span>
                            <strong className="mt-0.5 block text-lg font-semibold tabular-nums">
                                {stats.farms}
                            </strong>
                        </div>
                        <div className="border-l border-white/15 px-5 py-3.5 sm:px-7">
                            <span className="block text-xs text-emerald-200/80">
                                Production units
                            </span>
                            <strong className="mt-0.5 block text-lg font-semibold tabular-nums">
                                {stats.productionUnits}
                            </strong>
                        </div>
                        <div className="border-t border-white/15 px-5 py-3.5 sm:border-t-0 sm:border-l sm:px-7">
                            <span className="block text-xs text-emerald-200/80">
                                Cycles
                            </span>
                            <strong className="mt-0.5 block text-lg font-semibold tabular-nums">
                                {stats.productionCycles}
                            </strong>
                        </div>
                        <div className="border-t border-l border-white/15 px-5 py-3.5 sm:border-t-0 sm:px-7">
                            <span className="block text-xs text-emerald-200/80">
                                Commodities
                            </span>
                            <strong className="mt-0.5 block text-lg font-semibold tabular-nums">
                                {stats.commodities}
                            </strong>
                        </div>
                    </>
                }
            />

            {!canAddFarm && permissions.canManageFarmOperations && (
                <div className="flex items-start gap-3 rounded-xl border border-amber-300 bg-amber-50 p-4 text-sm text-amber-950 dark:border-amber-800 dark:bg-amber-950/40 dark:text-amber-200">
                    <AlertTriangle className="mt-0.5 size-5 shrink-0" />
                    <div>
                        <p className="font-semibold">
                            Starter plan farm limit reached
                        </p>
                        <p className="mt-0.5 text-xs opacity-90">
                            Your Starter plan includes 1 farm. Upgrade to Pro
                            Farm to create additional farms.
                        </p>
                    </div>
                </div>
            )}

            <div className="flex flex-col gap-3 md:flex-row md:items-center md:justify-between">
                <div className="flex flex-wrap items-center gap-2">
                    <div className="relative w-full sm:w-64">
                        <Search className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground" />
                        <Input
                            value={searchQuery}
                            onChange={(e) => setSearchQuery(e.target.value)}
                            placeholder="Search farms..."
                            className="pl-9"
                        />
                    </div>
                    <div className="flex flex-wrap gap-1.5">
                        {[
                            { value: 'all', label: 'All' },
                            ...options.farmTypes,
                        ].map((opt) => (
                            <button
                                key={opt.value}
                                type="button"
                                onClick={() => setTypeFilter(opt.value)}
                                className={`rounded-full border px-3 py-1 text-xs font-medium transition-colors ${
                                    typeFilter === opt.value
                                        ? 'border-primary bg-primary text-primary-foreground'
                                        : 'bg-card text-muted-foreground hover:bg-accent'
                                }`}
                            >
                                {opt.label}
                            </button>
                        ))}
                    </div>
                </div>

                {permissions.canManageFarmOperations && (
                    <div className="flex flex-wrap gap-2">
                        <Button
                            type="button"
                            size="sm"
                            variant="outline"
                            disabled={farms.length === 0}
                            onClick={() => setActiveForm('unit')}
                        >
                            <Plus className="mr-1 size-3.5" />
                            Add unit
                        </Button>
                        <Button
                            type="button"
                            size="sm"
                            variant="outline"
                            disabled={
                                farms.length === 0 || commodities.length === 0
                            }
                            onClick={() => setActiveForm('cycle')}
                        >
                            <Plus className="mr-1 size-3.5" />
                            New cycle
                        </Button>
                        <Button
                            type="button"
                            size="sm"
                            variant="outline"
                            onClick={() => setActiveForm('commodity')}
                        >
                            <Plus className="mr-1 size-3.5" />
                            Add commodity
                        </Button>
                    </div>
                )}
            </div>

            {filteredFarms.length === 0 ? (
                <EmptyState
                    title={
                        farms.length === 0
                            ? 'No farms configured yet'
                            : 'No farms match your filter'
                    }
                    description={
                        farms.length === 0
                            ? 'Use guided farm setup to launch a poultry, crop, or fish operation with starter units, tasks, and health schedules.'
                            : 'Try clearing the search query or selecting a different farm type.'
                    }
                    icon={Tractor}
                    action={
                        farms.length === 0 &&
                        permissions.canManageFarmOperations &&
                        teamSlug ? (
                            <Link
                                href={routes.onboarding.index(teamSlug)}
                                className="inline-flex h-10 items-center gap-2 rounded-lg bg-primary px-5 text-sm font-medium text-primary-foreground hover:bg-primary/90"
                            >
                                <PlusCircle className="size-4" />
                                Launch first farm
                            </Link>
                        ) : undefined
                    }
                />
            ) : (
                <div className="grid gap-4 lg:grid-cols-2">
                    {filteredFarms.map((farm) => (
                        <article
                            key={farm.id}
                            className="flex flex-col justify-between rounded-2xl border bg-card p-5 shadow-xs"
                        >
                            <div className="space-y-4">
                                <div className="flex items-start justify-between gap-3">
                                    <div className="space-y-1">
                                        <Link
                                            href={routes.farms.show(
                                                teamSlug,
                                                farm.id,
                                            )}
                                            className="text-lg font-semibold hover:text-primary hover:underline"
                                        >
                                            {farm.name}
                                        </Link>
                                        <p className="flex items-center gap-1 text-xs text-muted-foreground">
                                            <MapPin className="size-3.5" />
                                            {farm.location ?? 'No location set'}
                                        </p>
                                    </div>
                                    <div className="flex items-center gap-2">
                                        <FarmTypeBadge
                                            farmType={farm.farmType}
                                            label={farm.farmTypeLabel}
                                        />
                                        <StatusBadge
                                            label={farm.status}
                                            tone={
                                                farm.status === 'active'
                                                    ? 'success'
                                                    : 'secondary'
                                            }
                                        />
                                    </div>
                                </div>

                                <div className="grid grid-cols-2 gap-3 rounded-xl bg-muted/40 p-3 text-xs">
                                    <div>
                                        <span className="text-muted-foreground">
                                            Units
                                        </span>
                                        <p className="mt-0.5 text-sm font-semibold tabular-nums">
                                            {farm.productionUnitsCount}
                                        </p>
                                    </div>
                                    <div>
                                        <span className="text-muted-foreground">
                                            Cycles
                                        </span>
                                        <p className="mt-0.5 text-sm font-semibold tabular-nums">
                                            {farm.productionCyclesCount}
                                        </p>
                                    </div>
                                </div>

                                {farm.productionCycles.length > 0 && (
                                    <div className="space-y-2">
                                        <p className="text-xs font-medium text-muted-foreground uppercase">
                                            Recent cycles
                                        </p>
                                        <div className="space-y-1.5">
                                            {farm.productionCycles
                                                .slice(0, 3)
                                                .map((cycle) => (
                                                    <Link
                                                        key={cycle.id}
                                                        href={routes.farms.productionCycles.show(
                                                            teamSlug,
                                                            farm.id,
                                                            cycle.id,
                                                        )}
                                                        className="flex items-center justify-between gap-3 rounded-lg border px-3 py-2 text-sm transition-colors hover:bg-accent/50"
                                                    >
                                                        <div className="min-w-0">
                                                            <p className="truncate font-medium">
                                                                {cycle.name}
                                                            </p>
                                                            <p className="flex items-center gap-1 text-xs text-muted-foreground">
                                                                <CalendarDays className="size-3" />
                                                                <DateDisplay
                                                                    value={
                                                                        cycle.plannedStartOn
                                                                    }
                                                                />
                                                            </p>
                                                        </div>
                                                        <Badge variant="secondary">
                                                            {cycle.statusLabel}
                                                        </Badge>
                                                    </Link>
                                                ))}
                                        </div>
                                    </div>
                                )}
                            </div>

                            <div className="mt-4 flex items-center justify-between border-t pt-3">
                                <div className="flex flex-wrap gap-1.5">
                                    {farm.productionUnits
                                        .slice(0, 3)
                                        .map((unit) => (
                                            <Badge
                                                key={unit.id}
                                                variant="outline"
                                                className="text-xs font-normal"
                                            >
                                                {unit.name}
                                            </Badge>
                                        ))}
                                    {farm.productionUnits.length > 3 && (
                                        <Badge
                                            variant="outline"
                                            className="text-xs font-normal"
                                        >
                                            +{farm.productionUnits.length - 3}
                                        </Badge>
                                    )}
                                </div>
                                <Link
                                    href={routes.farms.show(teamSlug, farm.id)}
                                    className="inline-flex shrink-0 items-center gap-1 text-xs font-medium text-primary hover:underline"
                                >
                                    Open farm
                                    <ArrowRight className="size-3.5" />
                                </Link>
                            </div>
                        </article>
                    ))}
                </div>
            )}

            <section className="grid gap-6 xl:grid-cols-2">
                <div className="space-y-4 rounded-2xl border bg-card p-5">
                    <div className="flex items-center justify-between">
                        <div className="flex items-center gap-2">
                            <Sprout className="size-4 text-primary" />
                            <Heading
                                variant="small"
                                title="Commodities catalog"
                                description="Crops, species, and flock outputs tracked across cycles"
                            />
                        </div>
                        {permissions.canManageFarmOperations && (
                            <Button
                                type="button"
                                size="sm"
                                variant="outline"
                                onClick={() => setActiveForm('commodity')}
                            >
                                Add
                            </Button>
                        )}
                    </div>
                    {commodities.length > 0 ? (
                        <div className="flex flex-wrap gap-2">
                            {commodities.map((commodity) => (
                                <div
                                    key={commodity.id}
                                    className="inline-flex items-center gap-2 rounded-full border bg-muted/30 px-3 py-1.5 text-xs"
                                >
                                    <span className="font-medium">
                                        {commodity.name}
                                    </span>
                                    <span className="text-muted-foreground">
                                        {commodity.farmTypeLabel}
                                        {commodity.measurementUnit
                                            ? ` · ${commodity.measurementUnit}`
                                            : ''}
                                    </span>
                                </div>
                            ))}
                        </div>
                    ) : (
                        <p className="text-sm text-muted-foreground">
                            No commodities added yet.
                        </p>
                    )}
                </div>

                <div className="space-y-4 rounded-2xl border bg-card p-5">
                    <div className="flex items-center justify-between gap-3">
                        <div className="flex items-center gap-2">
                            <ClipboardList className="size-4 text-primary" />
                            <Heading
                                variant="small"
                                title="Recent plan changes"
                                description="Tracked scope, date, or input shifts on cycles"
                            />
                        </div>
                        {permissions.canManageFarmOperations &&
                            cycleTargets.length > 0 && (
                                <Button
                                    type="button"
                                    size="sm"
                                    variant="outline"
                                    onClick={() => setActiveForm('planChange')}
                                >
                                    Log change
                                </Button>
                            )}
                    </div>
                    {latestPlanChanges.length > 0 ? (
                        <div className="space-y-3">
                            {latestPlanChanges.map((change) => (
                                <article
                                    key={change.id}
                                    className="space-y-1.5 rounded-xl border p-3 text-sm"
                                >
                                    <div className="flex items-start justify-between gap-2">
                                        <div>
                                            <p className="font-medium">
                                                {change.farmName} /{' '}
                                                {change.cycleName}
                                            </p>
                                            <p className="text-xs text-muted-foreground">
                                                {change.changeTypeLabel} ·{' '}
                                                <DateDisplay
                                                    value={change.createdAt}
                                                />
                                            </p>
                                        </div>
                                        <Badge variant="secondary">
                                            {
                                                change.investorVisibilityStatusLabel
                                            }
                                        </Badge>
                                    </div>
                                    <p className="text-xs text-muted-foreground">
                                        {change.reason}
                                    </p>
                                </article>
                            ))}
                        </div>
                    ) : (
                        <p className="text-sm text-muted-foreground">
                            No cycle plan changes recorded yet.
                        </p>
                    )}
                </div>
            </section>

            {/* Farm Slide-Over */}
            <SlideOverForm
                open={activeForm === 'farm'}
                onOpenChange={(open) => {
                    if (!open) {
                        setActiveForm(null);
                    }
                }}
                title="Create farm"
                description="Add a new poultry, aquaculture, crop, or mixed operation."
            >
                <form onSubmit={submitFarm} className="grid gap-4">
                    <div className="grid gap-1.5">
                        <Label htmlFor="farm-name">Farm name</Label>
                        <Input
                            id="farm-name"
                            value={farmForm.data.name}
                            onChange={(e) =>
                                farmForm.setData('name', e.target.value)
                            }
                            required
                        />
                        <InputError message={farmForm.errors.name} />
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="farm-type">Farm type</Label>
                        <select
                            id="farm-type"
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
                        <InputError message={farmForm.errors.farm_type} />
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="farm-location">Location</Label>
                        <Input
                            id="farm-location"
                            value={farmForm.data.location}
                            onChange={(e) =>
                                farmForm.setData('location', e.target.value)
                            }
                        />
                        <InputError message={farmForm.errors.location} />
                    </div>
                    <div className="grid gap-4 sm:grid-cols-2">
                        <div className="grid gap-1.5">
                            <Label htmlFor="farm-contact-name">
                                Contact name
                            </Label>
                            <Input
                                id="farm-contact-name"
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
                            <Label htmlFor="farm-contact-phone">
                                Contact phone
                            </Label>
                            <Input
                                id="farm-contact-phone"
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
                        <Label htmlFor="farm-description">Description</Label>
                        <textarea
                            id="farm-description"
                            rows={2}
                            value={farmForm.data.description}
                            onChange={(e) =>
                                farmForm.setData('description', e.target.value)
                            }
                            className={nativeTextareaClass}
                        />
                    </div>
                    <Button type="submit" disabled={farmForm.processing}>
                        Create farm
                    </Button>
                </form>
            </SlideOverForm>

            {/* Commodity Slide-Over */}
            <SlideOverForm
                open={activeForm === 'commodity'}
                onOpenChange={(open) => {
                    if (!open) {
                        setActiveForm(null);
                    }
                }}
                title="Add commodity"
                description="Register a crop, livestock, or fish species."
            >
                <form onSubmit={submitCommodity} className="grid gap-4">
                    <div className="grid gap-1.5">
                        <Label htmlFor="commodity-name">Name</Label>
                        <Input
                            id="commodity-name"
                            value={commodityForm.data.name}
                            onChange={(e) =>
                                commodityForm.setData('name', e.target.value)
                            }
                            placeholder="e.g. Broilers, Catfish, Maize"
                            required
                        />
                        <InputError message={commodityForm.errors.name} />
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="commodity-type">Farm type</Label>
                        <select
                            id="commodity-type"
                            value={commodityForm.data.farm_type}
                            onChange={(e) =>
                                commodityForm.setData(
                                    'farm_type',
                                    e.target.value,
                                )
                            }
                            className={nativeSelectClass}
                        >
                            {options.farmTypes.map((opt) => (
                                <option key={opt.value} value={opt.value}>
                                    {opt.label}
                                </option>
                            ))}
                        </select>
                        <InputError message={commodityForm.errors.farm_type} />
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="commodity-unit">Measurement unit</Label>
                        <Input
                            id="commodity-unit"
                            value={commodityForm.data.measurement_unit}
                            onChange={(e) =>
                                commodityForm.setData(
                                    'measurement_unit',
                                    e.target.value,
                                )
                            }
                            placeholder="kg, crates, birds, bags"
                        />
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="commodity-notes">Notes</Label>
                        <textarea
                            id="commodity-notes"
                            rows={2}
                            value={commodityForm.data.notes}
                            onChange={(e) =>
                                commodityForm.setData('notes', e.target.value)
                            }
                            className={nativeTextareaClass}
                        />
                    </div>
                    <Button type="submit" disabled={commodityForm.processing}>
                        Save commodity
                    </Button>
                </form>
            </SlideOverForm>

            {/* Production Unit Slide-Over */}
            <SlideOverForm
                open={activeForm === 'unit'}
                onOpenChange={(open) => {
                    if (!open) {
                        setActiveForm(null);
                    }
                }}
                title="Add production unit"
                description="Add a house, pen, pond, tank, or plot to an existing farm."
            >
                <form onSubmit={submitUnit} className="grid gap-4">
                    <div className="grid gap-1.5">
                        <Label htmlFor="unit-farm">Farm</Label>
                        <select
                            id="unit-farm"
                            value={unitForm.data.farm_id}
                            onChange={(e) =>
                                unitForm.setData('farm_id', e.target.value)
                            }
                            className={nativeSelectClass}
                            required
                        >
                            {farms.map((farm) => (
                                <option key={farm.id} value={String(farm.id)}>
                                    {farm.name}
                                </option>
                            ))}
                        </select>
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="unit-name">Unit name</Label>
                        <Input
                            id="unit-name"
                            value={unitForm.data.name}
                            onChange={(e) =>
                                unitForm.setData('name', e.target.value)
                            }
                            required
                        />
                        <InputError message={unitForm.errors.name} />
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="unit-type">Unit type</Label>
                        <select
                            id="unit-type"
                            value={unitForm.data.unit_type}
                            onChange={(e) =>
                                unitForm.setData('unit_type', e.target.value)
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
                    <div className="grid grid-cols-2 gap-3">
                        <div className="grid gap-1.5">
                            <Label htmlFor="unit-size">Size</Label>
                            <Input
                                id="unit-size"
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
                            <Label htmlFor="unit-size-unit">Size unit</Label>
                            <Input
                                id="unit-size-unit"
                                value={unitForm.data.size_unit}
                                onChange={(e) =>
                                    unitForm.setData(
                                        'size_unit',
                                        e.target.value,
                                    )
                                }
                                placeholder="sqm / acres"
                            />
                        </div>
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="unit-capacity">Capacity</Label>
                        <Input
                            id="unit-capacity"
                            value={unitForm.data.capacity}
                            onChange={(e) =>
                                unitForm.setData('capacity', e.target.value)
                            }
                            placeholder="e.g. 2000 birds"
                        />
                    </div>
                    <Button type="submit" disabled={unitForm.processing}>
                        Save production unit
                    </Button>
                </form>
            </SlideOverForm>

            {/* Production Cycle Slide-Over */}
            <SlideOverForm
                open={activeForm === 'cycle'}
                onOpenChange={(open) => {
                    if (!open) {
                        setActiveForm(null);
                    }
                }}
                title="Create production cycle"
                description="Launch a new batch, flock, pond cycle, or crop season."
                wide
            >
                <form
                    onSubmit={submitCycle}
                    className="grid gap-4 sm:grid-cols-2"
                >
                    <div className="grid gap-1.5 sm:col-span-2">
                        <Label htmlFor="cycle-farm">Farm</Label>
                        <select
                            id="cycle-farm"
                            value={cycleForm.data.farm_id}
                            onChange={(e) => {
                                const nextFarm = farms.find(
                                    (f) => String(f.id) === e.target.value,
                                );
                                cycleForm.setData((prev) => ({
                                    ...prev,
                                    farm_id: e.target.value,
                                    farm_type: nextFarm?.farmType ?? 'crop',
                                    production_unit_ids: [],
                                }));
                            }}
                            className={nativeSelectClass}
                            required
                        >
                            {farms.map((farm) => (
                                <option key={farm.id} value={String(farm.id)}>
                                    {farm.name}
                                </option>
                            ))}
                        </select>
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="cycle-name">Cycle name</Label>
                        <Input
                            id="cycle-name"
                            value={cycleForm.data.name}
                            onChange={(e) =>
                                cycleForm.setData('name', e.target.value)
                            }
                            required
                        />
                        <InputError message={cycleForm.errors.name} />
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="cycle-season">Season</Label>
                        <Input
                            id="cycle-season"
                            value={cycleForm.data.season}
                            onChange={(e) =>
                                cycleForm.setData('season', e.target.value)
                            }
                            placeholder="e.g. Q1 2027"
                        />
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="cycle-start">Planned start</Label>
                        <Input
                            id="cycle-start"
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
                        <InputError
                            message={cycleForm.errors.planned_start_on}
                        />
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="cycle-end">Planned end</Label>
                        <Input
                            id="cycle-end"
                            type="date"
                            value={cycleForm.data.planned_end_on}
                            onChange={(e) =>
                                cycleForm.setData(
                                    'planned_end_on',
                                    e.target.value,
                                )
                            }
                        />
                        <InputError message={cycleForm.errors.planned_end_on} />
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="cycle-status">Status</Label>
                        <select
                            id="cycle-status"
                            value={cycleForm.data.status}
                            onChange={(e) =>
                                cycleForm.setData('status', e.target.value)
                            }
                            className={nativeSelectClass}
                        >
                            {options.productionCycleStatuses.map((opt) => (
                                <option key={opt.value} value={opt.value}>
                                    {opt.label}
                                </option>
                            ))}
                        </select>
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="cycle-stock">Initial stock count</Label>
                        <Input
                            id="cycle-stock"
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
                    <div className="grid gap-1.5">
                        <Label htmlFor="cycle-primary-commodity">
                            Primary commodity
                        </Label>
                        <select
                            id="cycle-primary-commodity"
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
                            <option value="">Select commodity</option>
                            {commodities.map((c) => (
                                <option key={c.id} value={String(c.id)}>
                                    {c.name}
                                </option>
                            ))}
                        </select>
                        <InputError
                            message={
                                (
                                    cycleForm.errors as Record<
                                        string,
                                        string | undefined
                                    >
                                ).commodities
                            }
                        />
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="cycle-secondary-commodity">
                            Intercrop / secondary (optional)
                        </Label>
                        <select
                            id="cycle-secondary-commodity"
                            value={cycleForm.data.secondary_commodity_id}
                            onChange={(e) =>
                                cycleForm.setData(
                                    'secondary_commodity_id',
                                    e.target.value,
                                )
                            }
                            className={nativeSelectClass}
                        >
                            <option value="">None</option>
                            {commodities.map((c) => (
                                <option key={c.id} value={String(c.id)}>
                                    {c.name}
                                </option>
                            ))}
                        </select>
                    </div>
                    <div className="grid gap-2 sm:col-span-2">
                        <Label>Assign production units</Label>
                        {selectedCycleFarm &&
                        selectedCycleFarm.productionUnits.length > 0 ? (
                            <div className="flex flex-wrap gap-2">
                                {selectedCycleFarm.productionUnits.map(
                                    (unit) => {
                                        const selected =
                                            cycleForm.data.production_unit_ids.includes(
                                                unit.id,
                                            );

                                        return (
                                            <button
                                                key={unit.id}
                                                type="button"
                                                onClick={() =>
                                                    toggleUnitId(unit.id)
                                                }
                                                className={`rounded-full border px-3 py-1 text-xs font-medium transition-colors ${
                                                    selected
                                                        ? 'border-primary bg-primary text-primary-foreground'
                                                        : 'bg-card text-muted-foreground hover:bg-accent'
                                                }`}
                                            >
                                                {unit.name}
                                            </button>
                                        );
                                    },
                                )}
                            </div>
                        ) : (
                            <p className="text-xs text-muted-foreground">
                                Add a production unit to this farm first.
                            </p>
                        )}
                        <InputError
                            message={cycleForm.errors.production_unit_ids}
                        />
                    </div>
                    <div className="grid gap-1.5 sm:col-span-2">
                        <Label htmlFor="cycle-summary">Plan summary</Label>
                        <textarea
                            id="cycle-summary"
                            rows={2}
                            value={cycleForm.data.plan_summary}
                            onChange={(e) =>
                                cycleForm.setData(
                                    'plan_summary',
                                    e.target.value,
                                )
                            }
                            className={nativeTextareaClass}
                        />
                    </div>
                    <div className="sm:col-span-2">
                        <Button
                            type="submit"
                            className="w-full sm:w-auto"
                            disabled={cycleForm.processing}
                        >
                            Create cycle
                        </Button>
                    </div>
                </form>
            </SlideOverForm>

            {/* Plan Change Slide-Over */}
            <SlideOverForm
                open={activeForm === 'planChange'}
                onOpenChange={(open) => {
                    if (!open) {
                        setActiveForm(null);
                    }
                }}
                title="Record plan change"
                description="Log an operational change with optional investor visibility."
            >
                <form onSubmit={submitPlanChange} className="grid gap-4">
                    <div className="grid gap-1.5">
                        <Label htmlFor="plan-target">Cycle</Label>
                        <select
                            id="plan-target"
                            value={planChangeForm.data.target}
                            onChange={(e) =>
                                planChangeForm.setData('target', e.target.value)
                            }
                            className={nativeSelectClass}
                            required
                        >
                            {cycleTargets.map((target) => (
                                <option key={target.key} value={target.key}>
                                    {target.label}
                                </option>
                            ))}
                        </select>
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="plan-type">Change type</Label>
                        <select
                            id="plan-type"
                            value={planChangeForm.data.change_type}
                            onChange={(e) =>
                                planChangeForm.setData(
                                    'change_type',
                                    e.target.value,
                                )
                            }
                            className={nativeSelectClass}
                        >
                            {options.planChangeTypes.map((opt) => (
                                <option key={opt.value} value={opt.value}>
                                    {opt.label}
                                </option>
                            ))}
                        </select>
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="plan-reason">Reason</Label>
                        <textarea
                            id="plan-reason"
                            rows={2}
                            value={planChangeForm.data.reason}
                            onChange={(e) =>
                                planChangeForm.setData('reason', e.target.value)
                            }
                            className={nativeTextareaClass}
                            required
                        />
                        <InputError message={planChangeForm.errors.reason} />
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="plan-impact">Expected impact</Label>
                        <textarea
                            id="plan-impact"
                            rows={2}
                            value={planChangeForm.data.impact}
                            onChange={(e) =>
                                planChangeForm.setData('impact', e.target.value)
                            }
                            className={nativeTextareaClass}
                            required
                        />
                        <InputError message={planChangeForm.errors.impact} />
                    </div>
                    {investorMode && cycleAgreements.length > 0 && (
                        <>
                            <div className="grid gap-1.5">
                                <Label htmlFor="plan-agreement">
                                    Investor agreement (optional)
                                </Label>
                                <select
                                    id="plan-agreement"
                                    value={
                                        planChangeForm.data
                                            .investor_agreement_id
                                    }
                                    onChange={(e) =>
                                        planChangeForm.setData(
                                            'investor_agreement_id',
                                            e.target.value,
                                        )
                                    }
                                    className={nativeSelectClass}
                                >
                                    <option value="">None</option>
                                    {cycleAgreements.map((agr) => (
                                        <option
                                            key={agr.id}
                                            value={String(agr.id)}
                                        >
                                            {agr.title} ({agr.investorName})
                                        </option>
                                    ))}
                                </select>
                            </div>
                            <div className="grid gap-1.5">
                                <Label htmlFor="plan-visibility">
                                    Investor visibility
                                </Label>
                                <select
                                    id="plan-visibility"
                                    value={
                                        planChangeForm.data
                                            .investor_visibility_status
                                    }
                                    onChange={(e) =>
                                        planChangeForm.setData(
                                            'investor_visibility_status',
                                            e.target.value,
                                        )
                                    }
                                    className={nativeSelectClass}
                                >
                                    {options.investorVisibilityStatuses.map(
                                        (opt) => (
                                            <option
                                                key={opt.value}
                                                value={opt.value}
                                            >
                                                {opt.label}
                                            </option>
                                        ),
                                    )}
                                </select>
                            </div>
                        </>
                    )}
                    <Button type="submit" disabled={planChangeForm.processing}>
                        Record plan change
                    </Button>
                </form>
            </SlideOverForm>
        </div>
    );
}
