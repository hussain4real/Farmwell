import {
    Deferred,
    Head,
    Link,
    router,
    setLayoutProps,
    usePage,
    WhenVisible,
} from '@inertiajs/react';
import {
    AlertTriangle,
    ArrowRight,
    CalendarDays,
    ClipboardList,
    Droplets,
    FlaskConical,
    HeartPulse,
    Landmark,
    ListTodo,
    MessageSquare,
    Package,
    Plus,
    PlusCircle,
    Share2,
    ShieldAlert,
    Smartphone,
    Sprout,
    Tractor,
} from 'lucide-react';
import { useEffect, useMemo, useState } from 'react';
import { toast } from 'sonner';
import {
    FarmTypeBadge,
    Heading,
    MetricCard,
    PageHero,
} from '@/components/common';
import { QuickDailyLogModal } from '@/components/farmops/QuickDailyLogModal';
import type {
    LogInventoryOption,
    QuickLogFarm,
} from '@/components/farmops/types';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Skeleton } from '@/components/ui/skeleton';
import { Spinner } from '@/components/ui/spinner';
import { formatCurrency } from '@/lib/currency';
import { routes } from '@/routes';
import type {
    FarmActivity,
    FarmOperationPermissions,
    FarmOption,
    FarmStats,
    FarmTask,
    FinanceDashboardSummary,
    HarvestSummary,
} from '@/types';

type FarmHighlight = Omit<QuickLogFarm, 'activeCycles'> & {
    farmTypeLabel: string;
    location: string | null;
    status: string;
    productionUnitsCount: number;
    productionCyclesCount: number;
    liveStockTotal: number;
    activeCycles: Array<{
        id: number;
        name: string;
        status: string;
        statusLabel: string;
        currentStockCount: number | null;
        currentGrowthStage: string | null;
        currentGrowthStageLabel: string | null;
    }>;
};

type DashboardAlerts = {
    overdueTasks: number;
    lowStockCount: number;
    lowStockNames: Array<{
        id: number;
        name: string;
        currentQuantity: string;
        unit: string;
    }>;
    upcomingHealthCount: number;
    activeWithdrawals: number;
    waterQualityAlertCount?: number;
    whatsappDigestText?: string | null;
};

type DashboardProps = {
    permissions: FarmOperationPermissions;
    stats: FarmStats;
    farmHighlights: FarmHighlight[];
    alerts?: DashboardAlerts;
    quickLogInventory?: LogInventoryOption[];
    quickLogOptions: {
        cropGrowthStages: FarmOption[];
        pestPressures: FarmOption[];
    };
    latestActivities?: FarmActivity[];
    upcomingTasks?: FarmTask[];
    financeSummary?: FinanceDashboardSummary | null;
    harvestSummary?: HarvestSummary | null;
};

export default function Dashboard({
    permissions,
    stats,
    farmHighlights,
    alerts,
    quickLogInventory,
    quickLogOptions,
    latestActivities,
    upcomingTasks,
    financeSummary,
    harvestSummary,
}: DashboardProps) {
    const { currentTeam, currentTeamPermissions, currentTeamFeatures } =
        usePage().props;
    const teamSlug = currentTeam?.slug ?? '';
    const investorMode = currentTeamFeatures?.investorMode === true;

    const [quickLogOpen, setQuickLogOpen] = useState(false);
    const [quickLogFarmId, setQuickLogFarmId] = useState<number | null>(null);
    const [seedingSample, setSeedingSample] = useState(false);

    useEffect(() => {
        setLayoutProps({
            breadcrumbs: [
                {
                    title: 'Dashboard',
                    href: teamSlug ? routes.dashboard(teamSlug) : '/',
                },
            ],
        });
    }, [teamSlug]);

    const openQuickLog = (farmId?: number) => {
        setQuickLogFarmId(farmId ?? farmHighlights[0]?.id ?? null);
        setQuickLogOpen(true);
    };

    const handleLaunchSampleFarm = () => {
        if (!teamSlug || seedingSample) {
            return;
        }

        setSeedingSample(true);
        router.post(
            routes.sampleFarm.store(teamSlug),
            {},
            {
                preserveScroll: true,
                onFinish: () => setSeedingSample(false),
            },
        );
    };

    const workspaceLinks = useMemo(() => {
        if (!teamSlug) {
            return [];
        }

        const perms = currentTeamPermissions ?? permissions;

        return [
            {
                title: 'Farms & Cycles',
                href: routes.farms.index(teamSlug),
                description: 'Houses, ponds, fields, batches & telemetry',
                icon: Tractor,
                visible: perms.canViewFarmOperations,
            },
            {
                title: 'Stock & Feed',
                href: routes.inventory.index(teamSlug),
                description: 'Feed bags, seeds, fertilizers & low-stock alerts',
                icon: Package,
                visible: true,
            },
            {
                title: 'Health & Vaccines',
                href: routes.health.index(teamSlug),
                description: 'Vaccination schedules, treatments & withdrawals',
                icon: HeartPulse,
                visible: true,
            },
            {
                title: 'Field Diary',
                href: routes.fieldDiary.index(teamSlug),
                description: 'Activities, photo evidence & operating notes',
                icon: ClipboardList,
                visible: true,
            },
            {
                title: 'Tasks',
                href: routes.farmTasks.index(teamSlug),
                description: 'Daily checklists, due dates & delay tracking',
                icon: ListTodo,
                visible: true,
            },
            {
                title: 'Harvests & Sales',
                href: routes.harvests.index(teamSlug),
                description: 'Output tracking, buyer sales & margins',
                icon: Sprout,
                visible: perms.canViewFarmOperations || perms.canViewFinance,
            },
            {
                title: 'Finance',
                href: routes.finance.index(teamSlug),
                description: 'Budgets, expenses & variance tracking',
                icon: Landmark,
                visible: perms.canViewFinance,
            },
            {
                title: 'WhatsApp Intake',
                href: routes.whatsappIntakes.index(teamSlug),
                description: 'Review & convert forwarded field messages',
                icon: MessageSquare,
                visible: perms.canViewFarmOperations,
            },
        ].filter((link) => link.visible);
    }, [teamSlug, currentTeamPermissions, permissions]);

    const shareDailyAlerts = async () => {
        const text = alerts?.whatsappDigestText;

        if (!text) {
            return;
        }

        if (
            typeof navigator !== 'undefined' &&
            typeof navigator.share === 'function'
        ) {
            try {
                await navigator.share({
                    title: 'Farmwell Daily Alerts',
                    text,
                });

                return;
            } catch {
                // Fall through to clipboard copy.
            }
        }

        if (typeof navigator !== 'undefined' && navigator.clipboard) {
            await navigator.clipboard.writeText(text).catch(() => {});
            toast.success('Daily alert summary copied — ready for WhatsApp.');
        }
    };

    const hasAnyAlert =
        alerts !== undefined &&
        (alerts.overdueTasks > 0 ||
            alerts.lowStockCount > 0 ||
            alerts.upcomingHealthCount > 0 ||
            alerts.activeWithdrawals > 0 ||
            (alerts.waterQualityAlertCount ?? 0) > 0);

    return (
        <div className="flex flex-1 flex-col gap-6 p-4 md:p-6">
            <Head title="Dashboard" />

            <PageHero
                eyebrow="Farm Operations Hub"
                title={currentTeam?.name ?? 'Dashboard'}
                description={
                    investorMode
                        ? 'Live poultry, crop & fish operations with investor transparency enabled.'
                        : 'Your daily command center for poultry, crop, and fish operations.'
                }
                actions={
                    <>
                        {permissions.canManageFieldWork &&
                            farmHighlights.length > 0 && (
                                <Button
                                    type="button"
                                    disabled={quickLogInventory === undefined}
                                    className="bg-white text-[#1b4d3e] hover:bg-emerald-50"
                                    onClick={() => openQuickLog()}
                                >
                                    <Plus className="mr-1.5 size-4" />
                                    Quick daily log
                                </Button>
                            )}
                        {permissions.canManageFarmOperations && teamSlug && (
                            <Link
                                href={routes.onboarding.index(teamSlug)}
                                className="inline-flex h-9 items-center justify-center gap-1.5 rounded-md border border-white/25 bg-white/10 px-4 text-sm font-medium text-white transition-colors hover:bg-white/20"
                            >
                                <PlusCircle className="size-4" />
                                Onboard farm
                            </Link>
                        )}
                    </>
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
                                Active cycles
                            </span>
                            <strong className="mt-0.5 block text-lg font-semibold tabular-nums">
                                {stats.productionCycles}
                            </strong>
                        </div>
                        <div className="border-t border-white/15 px-5 py-3.5 sm:border-t-0 sm:border-l sm:px-7">
                            <span className="block text-xs text-emerald-200/80">
                                Open tasks
                            </span>
                            <strong className="mt-0.5 block text-lg font-semibold tabular-nums">
                                {stats.openTasks}
                            </strong>
                        </div>
                        <div className="border-t border-l border-white/15 px-5 py-3.5 sm:border-t-0 sm:px-7">
                            <span className="block text-xs text-emerald-200/80">
                                Diary entries
                            </span>
                            <strong className="mt-0.5 block text-lg font-semibold tabular-nums">
                                {stats.activities}
                            </strong>
                        </div>
                    </>
                }
            />

            {stats.farms === 0 && (
                <section
                    aria-labelledby="activation-launchpad-heading"
                    data-test="activation-launchpad"
                    className="space-y-4 rounded-2xl border bg-card p-5 shadow-xs sm:p-6"
                >
                    <div className="space-y-1">
                        <h2
                            id="activation-launchpad-heading"
                            className="text-lg font-semibold tracking-tight"
                        >
                            Get started with Farmwell
                        </h2>
                        <p className="text-sm text-muted-foreground">
                            Launch your real operation, test-drive a seeded
                            sandbox, or link WhatsApp for field updates.
                        </p>
                    </div>

                    <div className="grid gap-4 md:grid-cols-3">
                        <article className="flex flex-col justify-between gap-4 rounded-xl border bg-background p-5">
                            <div className="space-y-2.5">
                                <span className="flex size-10 items-center justify-center rounded-xl bg-emerald-100 text-emerald-800 dark:bg-emerald-950/60 dark:text-emerald-300">
                                    <Tractor
                                        className="size-5"
                                        aria-hidden="true"
                                    />
                                </span>
                                <div>
                                    <h3 className="font-semibold">
                                        Launch your real farm
                                    </h3>
                                    <p className="mt-1 text-xs leading-relaxed text-muted-foreground">
                                        2-minute guided setup for Poultry, Crop,
                                        or Fish farms with starter tasks, stock,
                                        and vaccine schedules.
                                    </p>
                                </div>
                            </div>
                            {permissions.canManageFarmOperations && teamSlug ? (
                                <Button
                                    asChild
                                    className="min-h-10 w-full sm:min-h-9"
                                >
                                    <Link
                                        href={routes.onboarding.index(teamSlug)}
                                    >
                                        <PlusCircle
                                            className="mr-1.5 size-4"
                                            aria-hidden="true"
                                        />
                                        Start guided setup
                                    </Link>
                                </Button>
                            ) : (
                                <p className="text-xs text-muted-foreground">
                                    Ask a workspace admin to onboard a farm.
                                </p>
                            )}
                        </article>

                        <article className="flex flex-col justify-between gap-4 rounded-xl border bg-background p-5">
                            <div className="space-y-2.5">
                                <span className="flex size-10 items-center justify-center rounded-xl bg-amber-100 text-amber-800 dark:bg-amber-950/60 dark:text-amber-300">
                                    <FlaskConical
                                        className="size-5"
                                        aria-hidden="true"
                                    />
                                </span>
                                <div>
                                    <h3 className="font-semibold">
                                        Explore live Sample Farm
                                    </h3>
                                    <p className="mt-1 text-xs leading-relaxed text-muted-foreground">
                                        Load realistic cycles, daily logs, and
                                        feed history to try Farmwell safely.
                                        Never counts toward your plan limit.
                                    </p>
                                </div>
                            </div>
                            {permissions.canManageFarmOperations && teamSlug ? (
                                <Button
                                    type="button"
                                    variant="outline"
                                    disabled={seedingSample}
                                    className="min-h-10 w-full sm:min-h-9"
                                    data-test="launch-sample-farm-button"
                                    onClick={handleLaunchSampleFarm}
                                >
                                    {seedingSample ? (
                                        <Spinner />
                                    ) : (
                                        <FlaskConical
                                            className="mr-1.5 size-4"
                                            aria-hidden="true"
                                        />
                                    )}
                                    {seedingSample
                                        ? 'Loading sample farm...'
                                        : 'Try sample farm'}
                                </Button>
                            ) : (
                                <p className="text-xs text-muted-foreground">
                                    Ask a workspace admin to load sample data.
                                </p>
                            )}
                        </article>

                        <article className="flex flex-col justify-between gap-4 rounded-xl border bg-background p-5">
                            <div className="space-y-2.5">
                                <span className="flex size-10 items-center justify-center rounded-xl bg-sky-100 text-sky-800 dark:bg-sky-950/60 dark:text-sky-300">
                                    <Smartphone
                                        className="size-5"
                                        aria-hidden="true"
                                    />
                                </span>
                                <div>
                                    <h3 className="font-semibold">
                                        Connect WhatsApp Assistant
                                    </h3>
                                    <p className="mt-1 text-xs leading-relaxed text-muted-foreground">
                                        Log mortality, feed usage, and egg
                                        counts straight from WhatsApp with AI
                                        verification.
                                    </p>
                                </div>
                            </div>
                            <Button
                                asChild
                                variant="outline"
                                className="min-h-10 w-full sm:min-h-9"
                            >
                                <Link href={routes.profile.edit()}>
                                    <MessageSquare
                                        className="mr-1.5 size-4"
                                        aria-hidden="true"
                                    />
                                    Connect WhatsApp
                                </Link>
                            </Button>
                        </article>
                    </div>
                </section>
            )}

            {farmHighlights.length > 0 && (
                <section className="space-y-3">
                    <div className="flex items-center justify-between">
                        <h2 className="text-base font-semibold">
                            Active farms
                        </h2>
                        {teamSlug && (
                            <Link
                                href={routes.farms.index(teamSlug)}
                                className="text-sm font-medium text-primary hover:underline"
                            >
                                View all farms
                            </Link>
                        )}
                    </div>
                    <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
                        {farmHighlights.map((farm) => (
                            <article
                                key={farm.id}
                                className="flex flex-col justify-between rounded-2xl border bg-card p-5 shadow-xs transition-shadow hover:shadow-sm"
                            >
                                <div className="space-y-3">
                                    <div className="flex items-start justify-between gap-2">
                                        <div>
                                            {teamSlug ? (
                                                <Link
                                                    href={routes.farms.show(
                                                        teamSlug,
                                                        farm.id,
                                                    )}
                                                    className="text-base font-semibold hover:text-primary hover:underline"
                                                >
                                                    {farm.name}
                                                </Link>
                                            ) : (
                                                <span className="text-base font-semibold">
                                                    {farm.name}
                                                </span>
                                            )}
                                            <p className="text-xs text-muted-foreground">
                                                {farm.location ??
                                                    'No location set'}{' '}
                                                · {farm.productionUnitsCount}{' '}
                                                unit(s)
                                            </p>
                                        </div>
                                        <FarmTypeBadge
                                            farmType={farm.farmType}
                                            label={farm.farmTypeLabel}
                                        />
                                    </div>

                                    {farm.activeCycles.length > 0 ? (
                                        <div className="space-y-1.5 rounded-xl bg-muted/40 p-3 text-xs">
                                            {farm.activeCycles
                                                .slice(0, 2)
                                                .map((cycle) => (
                                                    <div
                                                        key={cycle.id}
                                                        className="flex items-center justify-between gap-2"
                                                    >
                                                        {teamSlug ? (
                                                            <Link
                                                                href={routes.farms.productionCycles.show(
                                                                    teamSlug,
                                                                    farm.id,
                                                                    cycle.id,
                                                                )}
                                                                className="truncate font-medium hover:text-primary hover:underline"
                                                            >
                                                                {cycle.name}
                                                            </Link>
                                                        ) : (
                                                            <span className="truncate font-medium">
                                                                {cycle.name}
                                                            </span>
                                                        )}
                                                        <span className="shrink-0 text-muted-foreground tabular-nums">
                                                            {cycle.currentStockCount !==
                                                            null
                                                                ? `${cycle.currentStockCount.toLocaleString()} live`
                                                                : (cycle.currentGrowthStageLabel ??
                                                                  cycle.statusLabel)}
                                                        </span>
                                                    </div>
                                                ))}
                                        </div>
                                    ) : (
                                        <p className="text-xs text-muted-foreground">
                                            No active cycles yet.
                                        </p>
                                    )}
                                </div>

                                <div className="mt-4 flex items-center justify-between gap-2 border-t pt-3">
                                    {permissions.canManageFieldWork &&
                                        farm.activeCycles.length > 0 && (
                                            <Button
                                                type="button"
                                                size="sm"
                                                variant="outline"
                                                disabled={
                                                    quickLogInventory ===
                                                    undefined
                                                }
                                                onClick={() =>
                                                    openQuickLog(farm.id)
                                                }
                                            >
                                                <Plus className="mr-1 size-3.5" />
                                                Quick log
                                            </Button>
                                        )}
                                    {teamSlug && (
                                        <Link
                                            href={routes.farms.show(
                                                teamSlug,
                                                farm.id,
                                            )}
                                            className="ml-auto inline-flex items-center gap-1 text-xs font-medium text-primary hover:underline"
                                        >
                                            Command center
                                            <ArrowRight className="size-3.5" />
                                        </Link>
                                    )}
                                </div>
                            </article>
                        ))}
                    </div>
                </section>
            )}

            {stats.farms > 0 && (
                <Deferred
                    data="alerts"
                    fallback={
                        <div role="status">
                            <span className="sr-only">
                                Loading today&apos;s alerts
                            </span>
                            <Skeleton
                                aria-hidden="true"
                                className="h-20 rounded-xl motion-reduce:animate-none"
                            />
                        </div>
                    }
                >
                    {hasAnyAlert && alerts && (
                        <section className="space-y-3">
                            <div className="flex flex-wrap items-center justify-between gap-2">
                                <h2 className="text-sm font-semibold tracking-wide text-muted-foreground uppercase">
                                    Today&apos;s alerts
                                </h2>
                                {alerts.whatsappDigestText && (
                                    <Button
                                        type="button"
                                        size="sm"
                                        variant="outline"
                                        className="min-h-9"
                                        onClick={() => {
                                            void shareDailyAlerts();
                                        }}
                                    >
                                        <Share2 className="mr-1.5 size-3.5" />
                                        Share daily alerts
                                    </Button>
                                )}
                            </div>
                            <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
                                {alerts.overdueTasks > 0 && teamSlug && (
                                    <Link
                                        href={routes.farmTasks.index(teamSlug)}
                                        className="flex items-center gap-3 rounded-xl border border-rose-200 bg-rose-50/70 p-3.5 text-sm text-rose-900 transition-colors hover:bg-rose-50 dark:border-rose-900 dark:bg-rose-950/30 dark:text-rose-200"
                                    >
                                        <AlertTriangle className="size-5 shrink-0" />
                                        <div>
                                            <p className="font-semibold">
                                                {alerts.overdueTasks} overdue
                                                task(s)
                                            </p>
                                            <p className="text-xs opacity-80">
                                                Review task calendar
                                            </p>
                                        </div>
                                    </Link>
                                )}
                                {alerts.lowStockCount > 0 && teamSlug && (
                                    <Link
                                        href={routes.inventory.index(teamSlug)}
                                        className="flex items-center gap-3 rounded-xl border border-amber-200 bg-amber-50/70 p-3.5 text-sm text-amber-900 transition-colors hover:bg-amber-50 dark:border-amber-900 dark:bg-amber-950/30 dark:text-amber-200"
                                    >
                                        <Package className="size-5 shrink-0" />
                                        <div>
                                            <p className="font-semibold">
                                                {alerts.lowStockCount} low-stock
                                                item(s)
                                            </p>
                                            <p className="text-xs opacity-80">
                                                {alerts.lowStockNames
                                                    .map((item) => item.name)
                                                    .join(', ')}
                                            </p>
                                        </div>
                                    </Link>
                                )}
                                {alerts.upcomingHealthCount > 0 && teamSlug && (
                                    <Link
                                        href={routes.health.index(teamSlug)}
                                        className="flex items-center gap-3 rounded-xl border border-cyan-200 bg-cyan-50/70 p-3.5 text-sm text-cyan-900 transition-colors hover:bg-cyan-50 dark:border-cyan-900 dark:bg-cyan-950/30 dark:text-cyan-200"
                                    >
                                        <HeartPulse className="size-5 shrink-0" />
                                        <div>
                                            <p className="font-semibold">
                                                {alerts.upcomingHealthCount}{' '}
                                                health event(s) due
                                            </p>
                                            <p className="text-xs opacity-80">
                                                Next 7 days
                                            </p>
                                        </div>
                                    </Link>
                                )}
                                {alerts.activeWithdrawals > 0 && teamSlug && (
                                    <Link
                                        href={routes.health.index(teamSlug)}
                                        className="flex items-center gap-3 rounded-xl border border-amber-300 bg-amber-50 p-3.5 text-sm text-amber-950 transition-colors hover:bg-amber-100/70 dark:border-amber-800 dark:bg-amber-950/40 dark:text-amber-200"
                                    >
                                        <ShieldAlert className="size-5 shrink-0" />
                                        <div>
                                            <p className="font-semibold">
                                                {alerts.activeWithdrawals}{' '}
                                                withdrawal window(s)
                                            </p>
                                            <p className="text-xs opacity-80">
                                                Check safe harvest dates
                                            </p>
                                        </div>
                                    </Link>
                                )}
                                {(alerts.waterQualityAlertCount ?? 0) > 0 &&
                                    teamSlug && (
                                        <Link
                                            href={routes.farms.index(teamSlug)}
                                            className="flex items-center gap-3 rounded-xl border border-rose-300 bg-rose-50 p-3.5 text-sm text-rose-950 transition-colors hover:bg-rose-100/70 dark:border-rose-800 dark:bg-rose-950/40 dark:text-rose-200"
                                        >
                                            <Droplets className="size-5 shrink-0" />
                                            <div>
                                                <p className="font-semibold">
                                                    {
                                                        alerts.waterQualityAlertCount
                                                    }{' '}
                                                    pond water alert(s)
                                                </p>
                                                <p className="text-xs opacity-80">
                                                    Check aquaculture cycles
                                                </p>
                                            </div>
                                        </Link>
                                    )}
                            </div>
                        </section>
                    )}
                </Deferred>
            )}

            {permissions.canViewFinance && (
                <Deferred
                    data={['financeSummary', 'harvestSummary']}
                    fallback={
                        <div role="status">
                            <span className="sr-only">
                                Loading finance and harvest totals
                            </span>
                            <div
                                aria-hidden="true"
                                className="grid grid-cols-2 gap-4 xl:grid-cols-4"
                            >
                                {[1, 2, 3, 4].map((card) => (
                                    <Skeleton
                                        key={card}
                                        className="h-28 rounded-xl motion-reduce:animate-none"
                                    />
                                ))}
                            </div>
                        </div>
                    }
                >
                    {(financeSummary || harvestSummary) && (
                        <section className="grid grid-cols-2 gap-4 xl:grid-cols-4">
                            {financeSummary && (
                                <MetricCard
                                    label="Budgeted"
                                    value={formatCurrency(
                                        financeSummary.budgeted,
                                        financeSummary.currency,
                                    )}
                                    icon={Landmark}
                                />
                            )}
                            {financeSummary && (
                                <MetricCard
                                    label="Spent"
                                    value={formatCurrency(
                                        financeSummary.spent,
                                        financeSummary.currency,
                                    )}
                                    icon={Landmark}
                                    tone="amber"
                                />
                            )}
                            {harvestSummary && (
                                <MetricCard
                                    label="Net sales"
                                    value={formatCurrency(
                                        harvestSummary.saleNet,
                                        harvestSummary.currency ?? '',
                                    )}
                                    icon={Sprout}
                                    tone="emerald"
                                />
                            )}
                            {investorMode && harvestSummary ? (
                                <MetricCard
                                    label="Capital recovered"
                                    value={formatCurrency(
                                        harvestSummary.capitalRecovered,
                                        harvestSummary.currency ?? '',
                                    )}
                                    subtext={`Investor share: ${formatCurrency(harvestSummary.investorShare, harvestSummary.currency ?? '')}`}
                                    icon={Landmark}
                                />
                            ) : (
                                financeSummary && (
                                    <MetricCard
                                        label="Budget variance"
                                        value={formatCurrency(
                                            financeSummary.variance?.variance,
                                            financeSummary.currency,
                                        )}
                                        icon={CalendarDays}
                                    />
                                )
                            )}
                        </section>
                    )}
                </Deferred>
            )}

            <section className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
                {workspaceLinks.map((workspace) => {
                    const Icon = workspace.icon;

                    return (
                        <Link
                            key={workspace.title}
                            href={workspace.href}
                            className="rounded-xl border bg-card p-4 transition-colors hover:bg-accent/50"
                        >
                            <div className="flex items-start gap-3">
                                <span className="flex size-8 shrink-0 items-center justify-center rounded-lg bg-accent text-accent-foreground">
                                    <Icon className="size-4" />
                                </span>
                                <div>
                                    <h3 className="text-sm font-semibold">
                                        {workspace.title}
                                    </h3>
                                    <p className="mt-0.5 text-xs text-muted-foreground">
                                        {workspace.description}
                                    </p>
                                </div>
                            </div>
                        </Link>
                    );
                })}
            </section>

            <WhenVisible
                data={['latestActivities', 'upcomingTasks']}
                buffer={200}
                fallback={
                    <div role="status">
                        <span className="sr-only">
                            Loading recent activities and upcoming tasks
                        </span>
                        <Skeleton
                            aria-hidden="true"
                            className="h-40 rounded-2xl motion-reduce:animate-none"
                        />
                    </div>
                }
            >
                <section className="grid gap-6 [contain-intrinsic-size:auto_24rem] [content-visibility:auto] xl:grid-cols-2">
                    <div className="space-y-4 rounded-2xl border bg-card p-5">
                        <div className="flex items-center gap-2">
                            <ClipboardList className="size-4 text-primary" />
                            <Heading
                                variant="small"
                                title="Recent activities"
                                description="Latest diary entries and evidence"
                            />
                        </div>

                        {latestActivities && latestActivities.length > 0 ? (
                            <div className="space-y-3">
                                {latestActivities.map((activity) => (
                                    <article
                                        key={activity.id}
                                        className="space-y-1.5 rounded-xl border p-3 text-sm"
                                    >
                                        <div className="flex items-start justify-between gap-3">
                                            <div>
                                                <p className="font-medium">
                                                    {activity.farmName} /{' '}
                                                    {activity.activityType}
                                                </p>
                                                <p className="text-xs text-muted-foreground">
                                                    {activity.activityDate}
                                                </p>
                                            </div>
                                            <Badge variant="secondary">
                                                {activity.statusLabel}
                                            </Badge>
                                        </div>
                                        <p className="text-muted-foreground">
                                            {activity.description}
                                        </p>
                                    </article>
                                ))}
                            </div>
                        ) : (
                            <p className="text-sm text-muted-foreground">
                                No activity entries yet.
                            </p>
                        )}
                    </div>

                    <div className="space-y-4 rounded-2xl border bg-card p-5">
                        <div className="flex items-center gap-2">
                            <ListTodo className="size-4 text-primary" />
                            <Heading
                                variant="small"
                                title="Upcoming tasks"
                                description="Open work that still needs attention"
                            />
                        </div>

                        {upcomingTasks && upcomingTasks.length > 0 ? (
                            <div className="space-y-3">
                                {upcomingTasks.map((task) => (
                                    <article
                                        key={task.id}
                                        className="space-y-1.5 rounded-xl border p-3 text-sm"
                                    >
                                        <div className="flex items-start justify-between gap-3">
                                            <div>
                                                <p className="font-medium">
                                                    {task.title}
                                                </p>
                                                <p className="text-xs text-muted-foreground">
                                                    {task.farmName} / due{' '}
                                                    {task.dueOn}
                                                </p>
                                            </div>
                                            <Badge variant="secondary">
                                                {task.statusLabel}
                                            </Badge>
                                        </div>
                                        {task.statusReason && (
                                            <p className="text-xs text-muted-foreground">
                                                Reason: {task.statusReason}
                                            </p>
                                        )}
                                    </article>
                                ))}
                            </div>
                        ) : (
                            <p className="text-sm text-muted-foreground">
                                No open tasks yet.
                            </p>
                        )}
                    </div>
                </section>
            </WhenVisible>

            {quickLogOpen && teamSlug && quickLogInventory && (
                <QuickDailyLogModal
                    open={quickLogOpen}
                    onOpenChange={setQuickLogOpen}
                    teamSlug={teamSlug}
                    farms={farmHighlights}
                    inventoryItems={quickLogInventory}
                    growthStages={quickLogOptions.cropGrowthStages}
                    pestPressures={quickLogOptions.pestPressures}
                    initialFarmId={quickLogFarmId}
                />
            )}
        </div>
    );
}
