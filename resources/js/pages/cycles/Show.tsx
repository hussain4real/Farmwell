import {
    Head,
    router,
    setLayoutProps,
    useForm,
    usePage,
} from '@inertiajs/react';
import {
    ArrowLeftRight,
    ClipboardList,
    Edit,
    Egg,
    FileDown,
    HeartPulse,
    Package,
    Plus,
    Share2,
    ShieldAlert,
    Trash2,
} from 'lucide-react';
import type { FormEvent } from 'react';
import { useEffect, useState } from 'react';
import { toast } from 'sonner';
import {
    ConfirmDialog,
    CurrencyDisplay,
    DateDisplay,
    EmptyState,
    EvidenceGallery,
    FarmTypeBadge,
    InputError,
    MetricCard,
    PageHero,
    SlideOverForm,
    StatusBadge,
} from '@/components/common';
import { CycleTelemetrySection } from '@/components/cycles/CycleTelemetrySection';
import { CropDailyLogForm } from '@/components/farmops/CropDailyLogForm';
import { FishDailyLogForm } from '@/components/farmops/FishDailyLogForm';
import {
    nativeSelectClass,
    nativeTextareaClass,
    todayIso,
} from '@/components/farmops/formStyles';
import { GradeFishModal } from '@/components/farmops/GradeFishModal';
import { PoultryDailyLogForm } from '@/components/farmops/PoultryDailyLogForm';
import type {
    CycleCalculators,
    CycleProfitability,
    CycleTelemetry,
    EnterpriseSubtypeOption,
    HealthEventItem,
    HealthPresetOption,
    InventoryItemRow,
    InventoryMovementRow,
    ProductionLogItem,
} from '@/components/farmops/types';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { formatCurrency } from '@/lib/currency';
import { routes } from '@/routes';
import type { FarmOperationPermissions, FarmOption } from '@/types';

type CycleShowProps = {
    permissions: FarmOperationPermissions;
    farm: {
        id: number;
        name: string;
        farmType: string;
        farmTypeLabel: string;
        units: Array<{ id: number; name: string; unitTypeLabel: string }>;
    };
    cycle: {
        id: number;
        name: string;
        season: string | null;
        farmType: string;
        farmTypeLabel: string;
        domain: string;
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
        productionUnits: Array<{
            id: number;
            name: string;
            unitTypeLabel: string;
            size: string | null;
            sizeUnit: string | null;
        }>;
        commodities: Array<{
            id: number;
            name: string;
            measurementUnit: string | null;
        }>;
    };
    telemetry: CycleTelemetry;
    profitability: CycleProfitability | null;
    calculators: CycleCalculators;
    summaryWhatsappText: string;
    logs: ProductionLogItem[];
    healthEvents: HealthEventItem[];
    activeWithdrawals: HealthEventItem[];
    inventoryMovements: InventoryMovementRow[];
    inventoryItems: InventoryItemRow[];
    siblingCycles: Array<{
        id: number;
        name: string;
        currentStockCount: number | null;
    }>;
    planChanges: Array<{
        id: number;
        changeTypeLabel: string;
        reason: string;
        impact: string;
        recordedBy: string | null;
        createdAt: string;
    }>;
    options: {
        cycleStatuses: FarmOption[];
        enterpriseSubtypes: EnterpriseSubtypeOption[];
        cropGrowthStages: FarmOption[];
        pestPressures: FarmOption[];
        healthEventTypes: FarmOption[];
        healthEventStatuses: FarmOption[];
        healthPresets: HealthPresetOption[];
        paymentStatuses: FarmOption[];
    };
};

type CycleTab = 'logs' | 'health' | 'stock' | 'profit';

export default function CycleShow({
    permissions,
    farm,
    cycle,
    telemetry,
    profitability,
    calculators,
    summaryWhatsappText,
    logs,
    healthEvents,
    activeWithdrawals,
    inventoryMovements,
    inventoryItems,
    siblingCycles,
    planChanges,
    options,
}: CycleShowProps) {
    const { currentTeam } = usePage().props;
    const teamSlug = currentTeam?.slug ?? '';

    const [activeTab, setActiveTab] = useState<CycleTab>('logs');
    const [logModalOpen, setLogModalOpen] = useState(false);
    const [editModalOpen, setEditModalOpen] = useState(false);
    const [presetModalOpen, setPresetModalOpen] = useState(false);
    const [eggSaleOpen, setEggSaleOpen] = useState(false);
    const [gradeModalOpen, setGradeModalOpen] = useState(false);
    const [planChangeOpen, setPlanChangeOpen] = useState(false);
    const [logToDelete, setLogToDelete] = useState<ProductionLogItem | null>(
        null,
    );
    const [deletingLog, setDeletingLog] = useState(false);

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
                {
                    title: cycle.name,
                    href: teamSlug
                        ? routes.farms.productionCycles.show(
                              teamSlug,
                              farm.id,
                              cycle.id,
                          )
                        : '/',
                },
            ],
        });
    }, [teamSlug, farm.id, farm.name, cycle.id, cycle.name]);

    const editForm = useForm({
        name: cycle.name,
        season: cycle.season ?? '',
        status: cycle.status,
        breed_or_variety: cycle.breedOrVariety ?? '',
        planned_start_on: cycle.plannedStartOn,
        planned_end_on: cycle.plannedEndOn ?? '',
        actual_start_on: cycle.actualStartOn ?? '',
        actual_end_on: cycle.actualEndOn ?? '',
        target_weight_g: cycle.targetWeightG ?? '',
        current_growth_stage: cycle.currentGrowthStage ?? '',
        plan_summary: cycle.planSummary ?? '',
    });

    const presetForm = useForm({
        preset_key: options.healthPresets[0]?.key ?? '',
    });

    const eggSaleForm = useForm({
        sold_on: todayIso(),
        crates_sold: '',
        price_per_crate: '',
        buyer_name: '',
        payment_status: options.paymentStatuses[0]?.value ?? 'paid',
        notes: '',
    });

    const planChangeForm = useForm({
        change_type: 'schedule',
        reason: '',
        impact: '',
        investor_visibility_status: 'private',
    });

    const handleShareSummary = async () => {
        if (!summaryWhatsappText) {
            return;
        }

        if (
            typeof navigator !== 'undefined' &&
            typeof navigator.share === 'function'
        ) {
            try {
                await navigator.share({
                    title: `${farm.name} — ${cycle.name}`,
                    text: summaryWhatsappText,
                });

                return;
            } catch {
                // Fall back to clipboard.
            }
        }

        if (typeof navigator !== 'undefined' && navigator.clipboard) {
            await navigator.clipboard
                .writeText(summaryWhatsappText)
                .catch(() => {});
            toast.success('Cycle summary copied — ready for WhatsApp.');
        }
    };

    const submitEdit = (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();
        editForm.transform((data) => ({
            ...data,
            planned_end_on: data.planned_end_on || null,
            actual_start_on: data.actual_start_on || null,
            actual_end_on: data.actual_end_on || null,
            target_weight_g: data.target_weight_g || null,
            current_growth_stage: data.current_growth_stage || null,
        }));
        editForm.patch(
            routes.farms.productionCycles.update(teamSlug, farm.id, cycle.id),
            {
                preserveScroll: true,
                onSuccess: () => setEditModalOpen(false),
            },
        );
    };

    const submitPreset = (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();
        presetForm.post(
            routes.farms.productionCycles.healthPresetsStore(
                teamSlug,
                farm.id,
                cycle.id,
            ),
            {
                preserveScroll: true,
                onSuccess: () => setPresetModalOpen(false),
            },
        );
    };

    const submitEggSale = (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();
        eggSaleForm.post(
            routes.farms.productionCycles.quickEggSaleStore(
                teamSlug,
                farm.id,
                cycle.id,
            ),
            {
                preserveScroll: true,
                onSuccess: () => {
                    eggSaleForm.reset();
                    setEggSaleOpen(false);
                },
            },
        );
    };

    const submitPlanChange = (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();
        planChangeForm.post(
            routes.farms.productionCycles.planChangesStore(
                teamSlug,
                farm.id,
                cycle.id,
            ),
            {
                preserveScroll: true,
                onSuccess: () => {
                    planChangeForm.reset();
                    setPlanChangeOpen(false);
                },
            },
        );
    };

    const confirmDeleteLog = () => {
        if (!logToDelete || !teamSlug) {
            return;
        }

        setDeletingLog(true);
        router.delete(
            routes.farms.productionCycles.productionLogsDestroy(
                teamSlug,
                farm.id,
                cycle.id,
                logToDelete.id,
            ),
            {
                preserveScroll: true,
                onFinish: () => {
                    setDeletingLog(false);
                    setLogToDelete(null);
                },
            },
        );
    };

    const isPoultry = cycle.domain === 'poultry';
    const isAquaculture = cycle.domain === 'aquaculture';
    const isLayer = cycle.enterpriseSubtype === 'layer';

    const tabs: Array<{ key: CycleTab; label: string }> = [
        { key: 'logs', label: `Daily logs (${logs.length})` },
        { key: 'health', label: `Health (${healthEvents.length})` },
        { key: 'stock', label: `Stock moves (${inventoryMovements.length})` },
        ...(profitability
            ? [{ key: 'profit' as const, label: 'Profitability & Plan' }]
            : []),
    ];

    return (
        <div className="flex flex-1 flex-col gap-6 p-4 md:p-6">
            <Head title={`${cycle.name} — ${farm.name}`} />

            <PageHero
                eyebrow={`${farm.name} · ${cycle.domain}`}
                title={cycle.name}
                description={
                    cycle.planSummary ??
                    `${cycle.farmTypeLabel}${cycle.breedOrVariety ? ` · ${cycle.breedOrVariety}` : ''} · Started ${cycle.plannedStartOn}`
                }
                badges={
                    <>
                        <FarmTypeBadge
                            farmType={cycle.farmType}
                            label={cycle.farmTypeLabel}
                            className="border-white/25 bg-white/15 text-white"
                        />
                        <StatusBadge
                            label={cycle.statusLabel}
                            tone={
                                cycle.status === 'active'
                                    ? 'success'
                                    : 'secondary'
                            }
                        />
                        <Badge
                            variant="outline"
                            className="border-white/25 text-white"
                        >
                            v{cycle.planVersion}
                        </Badge>
                    </>
                }
                actions={
                    <>
                        {permissions.canManageFieldWork && (
                            <Button
                                type="button"
                                className="bg-white text-[#1b4d3e] hover:bg-emerald-50"
                                onClick={() => setLogModalOpen(true)}
                            >
                                <Plus className="mr-1.5 size-4" />
                                Daily log
                            </Button>
                        )}
                        {isAquaculture && permissions.canManageFieldWork && (
                            <Button
                                type="button"
                                variant="outline"
                                className="border-white/25 bg-white/10 text-white hover:bg-white/20 hover:text-white"
                                onClick={() => setGradeModalOpen(true)}
                            >
                                <ArrowLeftRight className="mr-1.5 size-4" />
                                Grade &amp; transfer
                            </Button>
                        )}
                        {isPoultry && permissions.canManageFinance && (
                            <Button
                                type="button"
                                variant="outline"
                                className="border-white/25 bg-white/10 text-white hover:bg-white/20 hover:text-white"
                                onClick={() => setEggSaleOpen(true)}
                            >
                                <Egg className="mr-1.5 size-4" />
                                Quick egg sale
                            </Button>
                        )}
                        {teamSlug && (
                            <a
                                href={routes.farms.productionCycles.summaryPdf(
                                    teamSlug,
                                    farm.id,
                                    cycle.id,
                                )}
                                className="inline-flex h-9 items-center justify-center gap-1.5 rounded-md border border-white/25 bg-white/10 px-3 text-sm font-medium text-white hover:bg-white/20"
                            >
                                <FileDown className="size-4" />
                                Summary PDF
                            </a>
                        )}
                        <Button
                            type="button"
                            variant="outline"
                            className="border-white/25 bg-white/10 text-white hover:bg-white/20 hover:text-white"
                            onClick={() => {
                                void handleShareSummary();
                            }}
                        >
                            <Share2 className="mr-1.5 size-4" />
                            Share
                        </Button>
                        {permissions.canManageFarmOperations && (
                            <Button
                                type="button"
                                variant="outline"
                                className="border-white/25 bg-white/10 text-white hover:bg-white/20 hover:text-white"
                                onClick={() => setEditModalOpen(true)}
                            >
                                <Edit className="mr-1.5 size-4" />
                                Edit
                            </Button>
                        )}
                    </>
                }
                metrics={
                    <>
                        <div className="px-5 py-3.5 sm:px-7">
                            <span className="block text-xs text-emerald-200/80">
                                Age
                            </span>
                            <strong className="mt-0.5 block text-lg font-semibold tabular-nums">
                                {telemetry.ageDays} days
                            </strong>
                        </div>
                        <div className="border-l border-white/15 px-5 py-3.5 sm:px-7">
                            <span className="block text-xs text-emerald-200/80">
                                Progress
                            </span>
                            <strong className="mt-0.5 block text-lg font-semibold tabular-nums">
                                {telemetry.progressPercent}%
                            </strong>
                        </div>
                        <div className="border-t border-white/15 px-5 py-3.5 sm:border-t-0 sm:border-l sm:px-7">
                            <span className="block text-xs text-emerald-200/80">
                                Logs recorded
                            </span>
                            <strong className="mt-0.5 block text-lg font-semibold tabular-nums">
                                {telemetry.logCount}
                            </strong>
                        </div>
                        <div className="border-t border-l border-white/15 px-5 py-3.5 sm:border-t-0 sm:px-7">
                            <span className="block text-xs text-emerald-200/80">
                                Units
                            </span>
                            <strong className="mt-0.5 block text-lg font-semibold tabular-nums">
                                {cycle.productionUnits.length}
                            </strong>
                        </div>
                    </>
                }
            />

            {activeWithdrawals.length > 0 && (
                <div className="flex items-start gap-3 rounded-xl border border-amber-300 bg-amber-50 p-4 text-sm text-amber-950 dark:border-amber-800 dark:bg-amber-950/40 dark:text-amber-200">
                    <ShieldAlert className="mt-0.5 size-5 shrink-0" />
                    <div className="space-y-1">
                        <p className="font-semibold">
                            Active withdrawal hold ({activeWithdrawals.length})
                        </p>
                        <p className="text-xs opacity-90">
                            Do not harvest or sell products from this cycle
                            until safe dates pass:{' '}
                            {activeWithdrawals
                                .map(
                                    (w) =>
                                        `${w.title} (ends ${w.withdrawalEndsOn})`,
                                )
                                .join(', ')}
                        </p>
                    </div>
                </div>
            )}

            <CycleTelemetrySection
                domain={cycle.domain}
                telemetry={telemetry}
                calculators={calculators}
            />

            {/* Tabs */}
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

            {activeTab === 'logs' && (
                <section className="space-y-3">
                    {logs.length === 0 ? (
                        <EmptyState
                            title="No daily logs yet"
                            description="Log feed, mortality, eggs, water quality, or crop scouting observations to start tracking cycle KPIs."
                            icon={ClipboardList}
                            action={
                                permissions.canManageFieldWork ? (
                                    <Button
                                        type="button"
                                        onClick={() => setLogModalOpen(true)}
                                    >
                                        <Plus className="mr-1.5 size-4" />
                                        Record first log
                                    </Button>
                                ) : undefined
                            }
                        />
                    ) : (
                        <div className="space-y-3">
                            {logs.map((log) => (
                                <article
                                    key={log.id}
                                    className="space-y-2 rounded-xl border bg-card p-4 text-sm"
                                >
                                    <div className="flex flex-wrap items-start justify-between gap-2">
                                        <div>
                                            <p className="font-semibold">
                                                <DateDisplay
                                                    value={log.logDate}
                                                />
                                                {log.productionUnitName
                                                    ? ` · ${log.productionUnitName}`
                                                    : ''}
                                            </p>
                                            <p className="text-xs text-muted-foreground">
                                                {log.recordedBy
                                                    ? `Logged by ${log.recordedBy}`
                                                    : log.domainLabel}
                                            </p>
                                        </div>
                                        <div className="flex flex-wrap items-center gap-1.5 text-xs">
                                            {log.mortalityCount > 0 && (
                                                <StatusBadge
                                                    label={`${log.mortalityCount} mort`}
                                                    tone="danger"
                                                />
                                            )}
                                            {log.gradedOutCount > 0 && (
                                                <StatusBadge
                                                    label={`${log.gradedOutCount} graded`}
                                                    tone="info"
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
                                            {log.waterPh && (
                                                <Badge variant="outline">
                                                    pH {log.waterPh}
                                                </Badge>
                                            )}
                                            {log.dissolvedOxygenMgL && (
                                                <Badge variant="outline">
                                                    DO {log.dissolvedOxygenMgL}
                                                </Badge>
                                            )}
                                            {log.rainfallMm && (
                                                <Badge variant="outline">
                                                    {log.rainfallMm} mm rain
                                                </Badge>
                                            )}
                                            {permissions.canManageFarmOperations && (
                                                <Button
                                                    type="button"
                                                    size="icon-sm"
                                                    variant="ghost"
                                                    className="size-7 text-destructive"
                                                    aria-label="Delete log"
                                                    onClick={() =>
                                                        setLogToDelete(log)
                                                    }
                                                >
                                                    <Trash2 className="size-3.5" />
                                                </Button>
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

            {activeTab === 'health' && (
                <section className="space-y-4">
                    <div className="flex flex-wrap items-center justify-between gap-2">
                        <h2 className="text-base font-semibold">
                            Health &amp; vaccination schedule
                        </h2>
                        {permissions.canManageFarmOperations &&
                            options.healthPresets.length > 0 && (
                                <Button
                                    type="button"
                                    size="sm"
                                    variant="outline"
                                    onClick={() => setPresetModalOpen(true)}
                                >
                                    <HeartPulse className="mr-1.5 size-4" />
                                    Apply preset schedule
                                </Button>
                            )}
                    </div>
                    {healthEvents.length === 0 ? (
                        <EmptyState
                            title="No health events scheduled"
                            description="Apply a vaccination or biosecurity preset template to populate this cycle's calendar."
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
                                                <StatusBadge
                                                    label={`Hold until ${ev.withdrawalEndsOn}`}
                                                    tone="warning"
                                                />
                                            )}
                                        </div>
                                        <p className="text-xs text-muted-foreground">
                                            {ev.eventTypeLabel} ·{' '}
                                            <DateDisplay
                                                value={ev.scheduledOn}
                                            />
                                            {ev.productName
                                                ? ` · ${ev.productName}`
                                                : ''}
                                            {ev.dosage ? ` (${ev.dosage})` : ''}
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

            {activeTab === 'stock' && (
                <section className="space-y-3">
                    {inventoryMovements.length === 0 ? (
                        <EmptyState
                            title="No stock movements linked"
                            description="Deduct feed or inputs when saving daily logs to see usage history here."
                            icon={Package}
                        />
                    ) : (
                        <div className="space-y-2">
                            {inventoryMovements.map((move) => (
                                <article
                                    key={move.id}
                                    className="flex flex-wrap items-center justify-between gap-3 rounded-xl border bg-card p-4 text-sm"
                                >
                                    <div>
                                        <p className="font-semibold">
                                            {move.inventoryItemName ??
                                                move.itemName ??
                                                'Item'}{' '}
                                            · {move.movementTypeLabel}
                                        </p>
                                        <p className="text-xs text-muted-foreground">
                                            <DateDisplay
                                                value={move.movementDate}
                                            />
                                            {move.recordedBy
                                                ? ` · ${move.recordedBy}`
                                                : ''}
                                            {move.notes
                                                ? ` · ${move.notes}`
                                                : ''}
                                        </p>
                                    </div>
                                    <div className="text-right">
                                        <p className="font-semibold tabular-nums">
                                            {move.quantity}{' '}
                                            {move.unit ?? move.itemUnit ?? ''}
                                        </p>
                                        <p className="text-xs text-muted-foreground">
                                            <CurrencyDisplay
                                                amount={move.totalCost}
                                                currency={move.currency}
                                            />
                                        </p>
                                    </div>
                                </article>
                            ))}
                        </div>
                    )}
                </section>
            )}

            {activeTab === 'profit' && profitability && (
                <section className="space-y-6">
                    <div className="grid grid-cols-2 gap-3 xl:grid-cols-4">
                        <MetricCard
                            label="Total cost"
                            value={formatCurrency(
                                profitability.totalCost,
                                profitability.currency,
                            )}
                            tone="amber"
                        />
                        <MetricCard
                            label="Net revenue"
                            value={formatCurrency(
                                profitability.netRevenue,
                                profitability.currency,
                            )}
                            tone="emerald"
                        />
                        <MetricCard
                            label="Gross profit"
                            value={formatCurrency(
                                profitability.grossProfit,
                                profitability.currency,
                            )}
                            subtext={
                                profitability.marginPercent !== null
                                    ? `${profitability.marginPercent.toFixed(1)}% margin`
                                    : undefined
                            }
                            tone={
                                profitability.grossProfitMinor >= 0
                                    ? 'emerald'
                                    : 'rose'
                            }
                        />
                        <MetricCard
                            label="Cost / live unit"
                            value={formatCurrency(
                                profitability.costPerLiveUnit,
                                profitability.currency,
                            )}
                        />
                    </div>

                    <div className="grid gap-3 rounded-2xl border bg-card p-5 text-sm sm:grid-cols-2 lg:grid-cols-4">
                        <div>
                            <span className="text-xs text-muted-foreground">
                                Direct expenses
                            </span>
                            <p className="font-semibold">
                                <CurrencyDisplay
                                    amount={profitability.directExpenses}
                                    currency={profitability.currency}
                                />
                            </p>
                        </div>
                        <div>
                            <span className="text-xs text-muted-foreground">
                                Inventory usage
                            </span>
                            <p className="font-semibold">
                                <CurrencyDisplay
                                    amount={profitability.inventoryUsage}
                                    currency={profitability.currency}
                                />
                            </p>
                        </div>
                        <div>
                            <span className="text-xs text-muted-foreground">
                                Health costs
                            </span>
                            <p className="font-semibold">
                                <CurrencyDisplay
                                    amount={profitability.healthCosts}
                                    currency={profitability.currency}
                                />
                            </p>
                        </div>
                        <div>
                            <span className="text-xs text-muted-foreground">
                                Harvest labour
                            </span>
                            <p className="font-semibold">
                                <CurrencyDisplay
                                    amount={profitability.harvestLabour}
                                    currency={profitability.currency}
                                />
                            </p>
                        </div>
                    </div>

                    <div className="space-y-3 rounded-2xl border bg-card p-5">
                        <div className="flex items-center justify-between">
                            <h3 className="text-sm font-semibold">
                                Plan change history
                            </h3>
                            {permissions.canManageFarmOperations && (
                                <Button
                                    type="button"
                                    size="sm"
                                    variant="outline"
                                    onClick={() => setPlanChangeOpen(true)}
                                >
                                    Log change
                                </Button>
                            )}
                        </div>
                        {planChanges.length === 0 ? (
                            <p className="text-sm text-muted-foreground">
                                No plan changes logged for this cycle.
                            </p>
                        ) : (
                            <div className="space-y-2">
                                {planChanges.map((change) => (
                                    <article
                                        key={change.id}
                                        className="rounded-xl border p-3 text-sm"
                                    >
                                        <div className="flex items-center justify-between gap-2">
                                            <span className="font-medium">
                                                {change.changeTypeLabel}
                                            </span>
                                            <span className="text-xs text-muted-foreground">
                                                <DateDisplay
                                                    value={change.createdAt}
                                                />
                                            </span>
                                        </div>
                                        <p className="mt-1 text-xs text-muted-foreground">
                                            {change.reason} — Impact:{' '}
                                            {change.impact}
                                        </p>
                                    </article>
                                ))}
                            </div>
                        )}
                    </div>
                </section>
            )}

            {/* Daily Log Slide-Over (offline queue enabled!) */}
            <SlideOverForm
                open={logModalOpen}
                onOpenChange={setLogModalOpen}
                title={`Log daily update — ${cycle.name}`}
                description="Submissions made offline queue automatically and sync when you reconnect."
                wide
            >
                {isPoultry ? (
                    <PoultryDailyLogForm
                        teamSlug={teamSlug}
                        farmId={farm.id}
                        cycleId={cycle.id}
                        units={cycle.productionUnits}
                        inventoryItems={inventoryItems}
                        isLayer={isLayer}
                        onSaved={() => setLogModalOpen(false)}
                    />
                ) : isAquaculture ? (
                    <FishDailyLogForm
                        teamSlug={teamSlug}
                        farmId={farm.id}
                        cycleId={cycle.id}
                        units={cycle.productionUnits}
                        inventoryItems={inventoryItems}
                        onSaved={() => setLogModalOpen(false)}
                    />
                ) : (
                    <CropDailyLogForm
                        teamSlug={teamSlug}
                        farmId={farm.id}
                        cycleId={cycle.id}
                        units={cycle.productionUnits}
                        inventoryItems={inventoryItems}
                        growthStages={options.cropGrowthStages}
                        pestPressures={options.pestPressures}
                        currentGrowthStage={cycle.currentGrowthStage}
                        onSaved={() => setLogModalOpen(false)}
                    />
                )}
            </SlideOverForm>

            {/* Edit Cycle Slide-Over */}
            <SlideOverForm
                open={editModalOpen}
                onOpenChange={setEditModalOpen}
                title="Edit production cycle"
            >
                <form onSubmit={submitEdit} className="grid gap-4">
                    <div className="grid gap-1.5">
                        <Label htmlFor="edit-cycle-name">Name</Label>
                        <Input
                            id="edit-cycle-name"
                            value={editForm.data.name}
                            onChange={(e) =>
                                editForm.setData('name', e.target.value)
                            }
                            required
                        />
                        <InputError message={editForm.errors.name} />
                    </div>
                    <div className="grid grid-cols-2 gap-3">
                        <div className="grid gap-1.5">
                            <Label htmlFor="edit-cycle-status">Status</Label>
                            <select
                                id="edit-cycle-status"
                                value={editForm.data.status}
                                onChange={(e) =>
                                    editForm.setData('status', e.target.value)
                                }
                                className={nativeSelectClass}
                            >
                                {options.cycleStatuses.map((opt) => (
                                    <option key={opt.value} value={opt.value}>
                                        {opt.label}
                                    </option>
                                ))}
                            </select>
                        </div>
                        <div className="grid gap-1.5">
                            <Label htmlFor="edit-cycle-season">Season</Label>
                            <Input
                                id="edit-cycle-season"
                                value={editForm.data.season}
                                onChange={(e) =>
                                    editForm.setData('season', e.target.value)
                                }
                            />
                        </div>
                    </div>
                    <div className="grid grid-cols-2 gap-3">
                        <div className="grid gap-1.5">
                            <Label htmlFor="edit-cycle-start">
                                Planned start
                            </Label>
                            <Input
                                id="edit-cycle-start"
                                type="date"
                                value={editForm.data.planned_start_on}
                                onChange={(e) =>
                                    editForm.setData(
                                        'planned_start_on',
                                        e.target.value,
                                    )
                                }
                                required
                            />
                        </div>
                        <div className="grid gap-1.5">
                            <Label htmlFor="edit-cycle-end">Planned end</Label>
                            <Input
                                id="edit-cycle-end"
                                type="date"
                                value={editForm.data.planned_end_on}
                                onChange={(e) =>
                                    editForm.setData(
                                        'planned_end_on',
                                        e.target.value,
                                    )
                                }
                            />
                        </div>
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="edit-cycle-summary">Plan summary</Label>
                        <textarea
                            id="edit-cycle-summary"
                            rows={2}
                            value={editForm.data.plan_summary}
                            onChange={(e) =>
                                editForm.setData('plan_summary', e.target.value)
                            }
                            className={nativeTextareaClass}
                        />
                    </div>
                    <Button type="submit" disabled={editForm.processing}>
                        Save cycle
                    </Button>
                </form>
            </SlideOverForm>

            {/* Apply Health Preset */}
            <SlideOverForm
                open={presetModalOpen}
                onOpenChange={setPresetModalOpen}
                title="Apply health schedule preset"
                description="Automatically generate scheduled vaccination, biosecurity, or spray reminders."
            >
                <form onSubmit={submitPreset} className="grid gap-4">
                    <div className="space-y-2">
                        {options.healthPresets.map((preset) => (
                            <label
                                key={preset.key}
                                className={`flex cursor-pointer items-start gap-3 rounded-xl border p-3.5 text-sm ${
                                    presetForm.data.preset_key === preset.key
                                        ? 'border-primary bg-primary/5'
                                        : 'hover:bg-accent/40'
                                }`}
                            >
                                <input
                                    type="radio"
                                    name="preset_key"
                                    value={preset.key}
                                    checked={
                                        presetForm.data.preset_key ===
                                        preset.key
                                    }
                                    onChange={(e) =>
                                        presetForm.setData(
                                            'preset_key',
                                            e.target.value,
                                        )
                                    }
                                    className="mt-1 accent-primary"
                                />
                                <div>
                                    <p className="font-semibold">
                                        {preset.label} ({preset.eventCount}{' '}
                                        events)
                                    </p>
                                    <p className="text-xs text-muted-foreground">
                                        {preset.description}
                                    </p>
                                </div>
                            </label>
                        ))}
                    </div>
                    <InputError message={presetForm.errors.preset_key} />
                    <Button type="submit" disabled={presetForm.processing}>
                        Apply schedule
                    </Button>
                </form>
            </SlideOverForm>

            {/* Quick Egg Sale */}
            <SlideOverForm
                open={eggSaleOpen}
                onOpenChange={setEggSaleOpen}
                title="Quick egg crate sale"
                description="Record a crate sale directly into cycle revenue."
            >
                <form onSubmit={submitEggSale} className="grid gap-4">
                    <div className="grid gap-1.5">
                        <Label htmlFor="egg-sale-date">Sale date</Label>
                        <Input
                            id="egg-sale-date"
                            type="date"
                            value={eggSaleForm.data.sold_on}
                            onChange={(e) =>
                                eggSaleForm.setData('sold_on', e.target.value)
                            }
                            required
                        />
                        <InputError message={eggSaleForm.errors.sold_on} />
                    </div>
                    <div className="grid grid-cols-2 gap-3">
                        <div className="grid gap-1.5">
                            <Label htmlFor="egg-crates">Crates sold</Label>
                            <Input
                                id="egg-crates"
                                type="number"
                                step="0.5"
                                min="0.5"
                                value={eggSaleForm.data.crates_sold}
                                onChange={(e) =>
                                    eggSaleForm.setData(
                                        'crates_sold',
                                        e.target.value,
                                    )
                                }
                                required
                            />
                            <InputError
                                message={eggSaleForm.errors.crates_sold}
                            />
                        </div>
                        <div className="grid gap-1.5">
                            <Label htmlFor="egg-price">Price / crate</Label>
                            <Input
                                id="egg-price"
                                type="number"
                                step="0.01"
                                min="0.01"
                                value={eggSaleForm.data.price_per_crate}
                                onChange={(e) =>
                                    eggSaleForm.setData(
                                        'price_per_crate',
                                        e.target.value,
                                    )
                                }
                                required
                            />
                            <InputError
                                message={eggSaleForm.errors.price_per_crate}
                            />
                        </div>
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="egg-buyer">Buyer name</Label>
                        <Input
                            id="egg-buyer"
                            value={eggSaleForm.data.buyer_name}
                            onChange={(e) =>
                                eggSaleForm.setData(
                                    'buyer_name',
                                    e.target.value,
                                )
                            }
                            required
                        />
                        <InputError message={eggSaleForm.errors.buyer_name} />
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="egg-payment">Payment status</Label>
                        <select
                            id="egg-payment"
                            value={eggSaleForm.data.payment_status}
                            onChange={(e) =>
                                eggSaleForm.setData(
                                    'payment_status',
                                    e.target.value,
                                )
                            }
                            className={nativeSelectClass}
                        >
                            {options.paymentStatuses.map((opt) => (
                                <option key={opt.value} value={opt.value}>
                                    {opt.label}
                                </option>
                            ))}
                        </select>
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="egg-notes">Notes</Label>
                        <textarea
                            id="egg-notes"
                            rows={2}
                            value={eggSaleForm.data.notes}
                            onChange={(e) =>
                                eggSaleForm.setData('notes', e.target.value)
                            }
                            className={nativeTextareaClass}
                        />
                    </div>
                    <Button type="submit" disabled={eggSaleForm.processing}>
                        Record sale
                    </Button>
                </form>
            </SlideOverForm>

            {/* Plan Change Slide-Over */}
            <SlideOverForm
                open={planChangeOpen}
                onOpenChange={setPlanChangeOpen}
                title="Record plan change"
            >
                <form onSubmit={submitPlanChange} className="grid gap-4">
                    <div className="grid gap-1.5">
                        <Label htmlFor="cycle-plan-type">Change type</Label>
                        <select
                            id="cycle-plan-type"
                            value={planChangeForm.data.change_type}
                            onChange={(e) =>
                                planChangeForm.setData(
                                    'change_type',
                                    e.target.value,
                                )
                            }
                            className={nativeSelectClass}
                        >
                            <option value="schedule">Schedule</option>
                            <option value="commodity_mix">Commodity mix</option>
                            <option value="production_method">
                                Production method
                            </option>
                            <option value="unit_allocation">
                                Unit allocation
                            </option>
                            <option value="expected_output">
                                Expected output
                            </option>
                            <option value="budget_impact">Budget impact</option>
                            <option value="risk_decision">Risk decision</option>
                            <option value="other">Other</option>
                        </select>
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="cycle-plan-reason">Reason</Label>
                        <textarea
                            id="cycle-plan-reason"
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
                        <Label htmlFor="cycle-plan-impact">Impact</Label>
                        <textarea
                            id="cycle-plan-impact"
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
                    <Button type="submit" disabled={planChangeForm.processing}>
                        Save plan change
                    </Button>
                </form>
            </SlideOverForm>

            {/* Grade & Transfer Fish Modal */}
            {isAquaculture && (
                <GradeFishModal
                    open={gradeModalOpen}
                    onOpenChange={setGradeModalOpen}
                    teamSlug={teamSlug}
                    farmId={farm.id}
                    cycleId={cycle.id}
                    units={farm.units}
                    siblingCycles={siblingCycles}
                />
            )}

            <ConfirmDialog
                open={logToDelete !== null}
                onOpenChange={(open) => {
                    if (!open) {
                        setLogToDelete(null);
                    }
                }}
                title="Delete production log?"
                description="This removes the daily log entry and its stock impact cannot be undone automatically."
                confirmLabel="Delete log"
                variant="destructive"
                processing={deletingLog}
                onConfirm={confirmDeleteLog}
            />
        </div>
    );
}
