import { Head, Link, router, setLayoutProps } from '@inertiajs/react';
import {
    Activity,
    AlertTriangle,
    ArrowLeft,
    ChevronsDownUp,
    ChevronsUpDown,
    Coins,
    Cpu,
    Download,
    History,
    RefreshCw,
    SlidersHorizontal,
    Sparkles,
    Users,
    Zap,
} from 'lucide-react';
import { useEffect, useMemo, useState } from 'react';
import { Pagination } from '@/components/common/Pagination';
import type { AiDailyUsagePoint } from '@/components/platform/AiDailyUsageChart';
import { AiDailyUsageChart } from '@/components/platform/AiDailyUsageChart';
import { AiProviderSettingsCard } from '@/components/platform/AiProviderSettingsCard';
import { CollapsibleSection } from '@/components/platform/CollapsibleSection';
import { Alert, AlertDescription } from '@/components/ui/alert';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Label } from '@/components/ui/label';
import type { AiSettingsPayload } from '@/lib/aiProviderSettings';
import {
    formatDurationMs,
    formatRatePerMillion,
    formatTokenCount,
    formatUsdFromMicrodollars,
} from '@/lib/aiUsageFormat';
import { routes } from '@/routes';
import type { Paginator } from '@/types/ui';

type Filters = {
    range: '7d' | '30d' | '90d' | 'all';
    team_id: number | null;
    user_id: number | null;
    feature: string | null;
    model: string | null;
    status: string | null;
};

type Summary = {
    totalCostMicrodollars: number;
    previousCostMicrodollars: number | null;
    costDeltaPercent: number | null;
    inputCostMicrodollars: number;
    outputCostMicrodollars: number;
    cacheCostMicrodollars: number;
    estimatedCacheSavingsMicrodollars: number;
    totalCalls: number;
    completedCalls: number;
    pausedCalls: number;
    failedCalls: number;
    successRatePercent: number;
    totalInputTokens: number;
    uncachedInputTokens: number;
    cacheReadTokens: number;
    cacheWriteTokens: number;
    totalOutputTokens: number;
    reasoningTokens: number;
    totalTokens: number;
    cacheHitRatePercent: number;
    avgCostMicrodollars: number;
    avgDurationMs: number | null;
    avgStepsPerCall: number;
    totalToolCalls: number;
    activeUsers: number;
    activeWorkspaces: number;
    unpricedCalls: number;
};

type FeatureBreakdown = {
    feature: string;
    label: string;
    calls: number;
    failedCalls: number;
    toolCalls: number;
    inputTokens: number;
    outputTokens: number;
    totalTokens: number;
    costMicrodollars: number;
    sharePercent: number;
};

type ModelBreakdown = {
    provider: string;
    model: string;
    displayName: string;
    calls: number;
    inputTokens: number;
    outputTokens: number;
    cacheReadTokens: number;
    totalTokens: number;
    costMicrodollars: number;
    sharePercent: number;
    inputPerMillion: number | null;
    outputPerMillion: number | null;
};

type UserBreakdown = {
    userId: number | null;
    name: string;
    email: string | null;
    calls: number;
    inputTokens: number;
    outputTokens: number;
    totalTokens: number;
    avgCostMicrodollars: number;
    costMicrodollars: number;
    sharePercent: number;
};

type WorkspaceBreakdown = {
    teamId: number | null;
    name: string;
    slug: string | null;
    planLabel: string | null;
    activeUsers: number;
    calls: number;
    totalTokens: number;
    costMicrodollars: number;
    sharePercent: number;
};

type RecentCall = {
    id: number;
    feature: string;
    featureLabel: string;
    provider: string;
    model: string;
    status: string;
    isStreamed: boolean;
    stepsCount: number;
    toolCallsCount: number;
    inputTokens: number;
    cacheReadTokens: number;
    outputTokens: number;
    totalTokens: number;
    costMicrodollars: number;
    pricingStatus: string;
    durationMs: number | null;
    errorMessage: string | null;
    occurredAt: string;
    occurredAtFormatted: string;
    user: { id: number; name: string; email: string | null } | null;
    impersonator: { id: number; name: string } | null;
    team: { id: number; name: string; slug: string } | null;
};

type ModelRouting = {
    routedCalls: number;
    fastCalls: number;
    fastSharePercent: number;
    fastAvgDurationMs: number | null;
    fastAvgTokens: number;
    fastCostMicrodollars: number;
    flagshipCalls: number;
    flagshipSharePercent: number;
    flagshipAvgDurationMs: number | null;
    flagshipAvgTokens: number;
    flagshipCostMicrodollars: number;
    readOnlyScopedCalls: number;
    domainScopedCalls: number;
    routerCalls: number;
    routerAvgDurationMs: number | null;
    routerCostMicrodollars: number;
    models: {
        fast: string;
        flagship: string;
        classifier: string;
    };
};

type AiUsageProps = {
    filters: Filters;
    summary: Summary;
    daily: AiDailyUsagePoint[];
    byFeature: FeatureBreakdown[];
    byModel: ModelBreakdown[];
    byUser: UserBreakdown[];
    byWorkspace: WorkspaceBreakdown[];
    modelRouting?: ModelRouting;
    recentCalls: Paginator<RecentCall>;
    filterOptions: {
        workspaces: Array<{ id: number; name: string; slug: string }>;
        features: Array<{ value: string; label: string }>;
        models: string[];
        statuses: Array<{ value: string; label: string }>;
    };
    catalog: {
        syncedModelsCount: number;
        lastSyncedAt: string | null;
        unpricedModels: Array<{ provider: string; model: string }>;
        activeModels: {
            assistant: string;
            assistantFast?: string;
            classification?: string;
            summary: string;
        };
    };
    aiSettings: AiSettingsPayload;
};

function statusBadgeVariant(
    status: string,
): 'default' | 'secondary' | 'destructive' | 'outline' {
    if (status === 'completed') {
        return 'default';
    }

    if (status === 'failed') {
        return 'destructive';
    }

    if (status === 'paused') {
        return 'secondary';
    }

    return 'outline';
}

type AiUsageSectionKey =
    | 'providerSettings'
    | 'filters'
    | 'overview'
    | 'dailyUsage'
    | 'modelRouting'
    | 'byFeature'
    | 'byModel'
    | 'byUser'
    | 'byWorkspace'
    | 'recentCalls';

const DEFAULT_SECTIONS_OPEN: Record<AiUsageSectionKey, boolean> = {
    providerSettings: true,
    filters: true,
    overview: true,
    dailyUsage: true,
    modelRouting: true,
    byFeature: true,
    byModel: true,
    byUser: true,
    byWorkspace: true,
    recentCalls: true,
};

export default function PlatformAiUsage({
    filters,
    summary,
    daily,
    byFeature,
    byModel,
    byUser,
    byWorkspace,
    modelRouting,
    recentCalls,
    filterOptions,
    catalog,
    aiSettings,
}: AiUsageProps) {
    const [syncing, setSyncing] = useState(false);
    const [backfilling, setBackfilling] = useState(false);
    const [sectionsOpen, setSectionsOpen] = useState<
        Record<AiUsageSectionKey, boolean>
    >(DEFAULT_SECTIONS_OPEN);

    const visibleSectionKeys = useMemo<AiUsageSectionKey[]>(() => {
        const keys: AiUsageSectionKey[] = [
            'providerSettings',
            'filters',
            'overview',
            'dailyUsage',
        ];

        if (modelRouting) {
            keys.push('modelRouting');
        }

        keys.push(
            'byFeature',
            'byModel',
            'byUser',
            'byWorkspace',
            'recentCalls',
        );

        return keys;
    }, [modelRouting]);

    const allCollapsed = visibleSectionKeys.every((key) => !sectionsOpen[key]);

    const toggleSection = (key: AiUsageSectionKey, open: boolean) => {
        setSectionsOpen((prev) => ({ ...prev, [key]: open }));
    };

    const toggleAllSections = () => {
        const nextOpen = allCollapsed;
        setSectionsOpen((prev) => {
            const updated = { ...prev };

            for (const key of visibleSectionKeys) {
                updated[key] = nextOpen;
            }

            return updated;
        });
    };

    const activeFilterCount = [
        filters.team_id,
        filters.user_id,
        filters.feature,
        filters.model,
        filters.status,
    ].filter(Boolean).length;

    useEffect(() => {
        setLayoutProps({
            breadcrumbs: [
                {
                    title: 'Platform administration',
                    href: routes.platform.index(),
                },
                {
                    title: 'AI Usage & Costs',
                    href: routes.platform.aiUsage.index(),
                },
            ],
        });
    }, []);

    const activeQuery = useMemo(() => {
        const query: Record<string, string | number> = {
            range: filters.range,
        };

        if (filters.team_id) {
            query.team_id = filters.team_id;
        }

        if (filters.user_id) {
            query.user_id = filters.user_id;
        }

        if (filters.feature) {
            query.feature = filters.feature;
        }

        if (filters.model) {
            query.model = filters.model;
        }

        if (filters.status) {
            query.status = filters.status;
        }

        return query;
    }, [filters]);

    const hasSecondaryFilters = Boolean(
        filters.team_id ||
        filters.user_id ||
        filters.feature ||
        filters.model ||
        filters.status ||
        filters.range !== '30d',
    );

    const exportHref = routes.platform.aiUsage.export(activeQuery);

    const applyFilter = (patch: Partial<Filters>) => {
        const next: Filters = { ...filters, ...patch };
        const query: Record<string, string | number> = { range: next.range };

        if (next.team_id) {
            query.team_id = next.team_id;
        }

        if (next.user_id) {
            query.user_id = next.user_id;
        }

        if (next.feature) {
            query.feature = next.feature;
        }

        if (next.model) {
            query.model = next.model;
        }

        if (next.status) {
            query.status = next.status;
        }

        router.get(
            routes.platform.aiUsage.index(query),
            {},
            {
                preserveScroll: true,
                preserveState: true,
                replace: true,
            },
        );
    };

    const resetFilters = () => {
        router.get(
            routes.platform.aiUsage.index({ range: '30d' }),
            {},
            { preserveScroll: true, preserveState: true, replace: true },
        );
    };

    const triggerSyncPricing = () => {
        setSyncing(true);
        router.post(
            routes.platform.aiUsage.syncPricing(),
            {},
            {
                preserveScroll: true,
                onFinish: () => setSyncing(false),
            },
        );
    };

    const triggerBackfill = () => {
        setBackfilling(true);
        router.post(
            routes.platform.aiUsage.backfill(),
            {},
            {
                preserveScroll: true,
                onFinish: () => setBackfilling(false),
            },
        );
    };

    const lastSyncedText = catalog.lastSyncedAt
        ? `${catalog.syncedModelsCount} models synced · ${new Date(catalog.lastSyncedAt).toLocaleString()}`
        : `${catalog.syncedModelsCount} models synced`;

    return (
        <div className="mx-auto w-full max-w-6xl space-y-6 p-4 md:p-6">
            <Head title="AI Usage & Costs" />

            <header className="rounded-2xl border bg-[#1b4d3e] p-6 text-white shadow-xs">
                <div className="mb-3 flex items-center justify-between gap-2">
                    <span className="inline-flex items-center gap-1.5 text-xs font-medium tracking-wide text-emerald-100 uppercase">
                        <Sparkles className="size-4" aria-hidden="true" />
                        Platform AI Analytics
                    </span>
                    <Button asChild variant="secondary" size="sm">
                        <Link href={routes.platform.index()}>
                            <ArrowLeft
                                className="mr-1.5 size-3.5"
                                aria-hidden="true"
                            />
                            Back to Platform
                        </Link>
                    </Button>
                </div>

                <div className="flex flex-wrap items-end justify-between gap-4">
                    <div className="space-y-1">
                        <h1 className="text-2xl font-semibold tracking-tight md:text-3xl">
                            AI Usage &amp; Costs
                        </h1>
                        <p className="text-sm text-emerald-50/85">
                            Token volume, spend, latency, and routing across
                            Farmwell Assistant and classifiers. Active model:{' '}
                            <strong className="font-medium text-white">
                                {aiSettings.effective.defaultProvider} /{' '}
                                {aiSettings.effective.assistantModel}
                            </strong>{' '}
                            ({lastSyncedText}).
                        </p>
                    </div>

                    <div className="flex flex-wrap gap-2">
                        <Button
                            type="button"
                            variant="secondary"
                            size="sm"
                            data-testid="toggle-all-ai-sections"
                            onClick={toggleAllSections}
                        >
                            {allCollapsed ? (
                                <ChevronsUpDown
                                    className="mr-1.5 size-3.5"
                                    aria-hidden="true"
                                />
                            ) : (
                                <ChevronsDownUp
                                    className="mr-1.5 size-3.5"
                                    aria-hidden="true"
                                />
                            )}
                            {allCollapsed ? 'Expand all' : 'Collapse all'}
                        </Button>

                        <Button
                            type="button"
                            variant="secondary"
                            size="sm"
                            onClick={() => {
                                toggleSection('providerSettings', true);
                                requestAnimationFrame(() => {
                                    document
                                        .getElementById('ai-provider-settings')
                                        ?.scrollIntoView({
                                            behavior: 'smooth',
                                            block: 'start',
                                        });
                                });
                            }}
                        >
                            <SlidersHorizontal
                                className="mr-1.5 size-3.5"
                                aria-hidden="true"
                            />
                            Configure Models
                        </Button>

                        <Button
                            type="button"
                            variant="secondary"
                            size="sm"
                            disabled={syncing}
                            data-testid="sync-models-dev-button"
                            onClick={triggerSyncPricing}
                        >
                            <RefreshCw
                                className={`mr-1.5 size-3.5 ${syncing ? 'animate-spin' : ''}`}
                                aria-hidden="true"
                            />
                            {syncing ? 'Syncing…' : 'Sync models.dev prices'}
                        </Button>

                        <Button
                            type="button"
                            variant="secondary"
                            size="sm"
                            disabled={backfilling}
                            data-testid="backfill-ai-usage-button"
                            onClick={triggerBackfill}
                        >
                            <History
                                className="mr-1.5 size-3.5"
                                aria-hidden="true"
                            />
                            {backfilling
                                ? 'Importing…'
                                : 'Backfill assistant history'}
                        </Button>

                        <Button asChild variant="secondary" size="sm">
                            <a
                                href={exportHref}
                                data-testid="export-ai-usage-csv"
                            >
                                <Download
                                    className="mr-1.5 size-3.5"
                                    aria-hidden="true"
                                />
                                Export CSV
                            </a>
                        </Button>
                    </div>
                </div>
            </header>

            {summary.unpricedCalls > 0 && (
                <Alert className="border-amber-500/40 bg-amber-500/10 text-amber-950 dark:text-amber-100">
                    <AlertTriangle
                        className="size-4 text-amber-600 dark:text-amber-400"
                        aria-hidden="true"
                    />
                    <AlertDescription className="flex flex-wrap items-center justify-between gap-2 text-xs">
                        <span>
                            {summary.unpricedCalls} recorded call(s) use
                            unpriced models (
                            {catalog.unpricedModels
                                .map((item) => `${item.provider}/${item.model}`)
                                .join(', ')}
                            ). Sync <code>models.dev</code> pricing to calculate
                            exact costs retroactively.
                        </span>
                        <Button
                            type="button"
                            size="sm"
                            variant="outline"
                            disabled={syncing}
                            onClick={triggerSyncPricing}
                        >
                            Sync &amp; Reprice
                        </Button>
                    </AlertDescription>
                </Alert>
            )}

            <AiProviderSettingsCard
                aiSettings={aiSettings}
                open={sectionsOpen.providerSettings}
                onOpenChange={(open) => toggleSection('providerSettings', open)}
            />

            <CollapsibleSection
                sectionKey="filters"
                ariaLabel="Analytics filters"
                title="Filters"
                collapsedSummary={`Window: ${filters.range.toUpperCase()}${
                    activeFilterCount > 0
                        ? ` · ${activeFilterCount} active filter${activeFilterCount === 1 ? '' : 's'}`
                        : ' · All data'
                }`}
                open={sectionsOpen.filters}
                onOpenChange={(open) => toggleSection('filters', open)}
                contentClassName="flex flex-wrap items-end gap-3"
                headerActions={
                    hasSecondaryFilters ? (
                        <Button
                            type="button"
                            variant="ghost"
                            size="sm"
                            className="h-8 text-xs"
                            onClick={resetFilters}
                        >
                            Reset
                        </Button>
                    ) : undefined
                }
            >
                <div className="flex flex-col gap-1.5">
                    <span className="text-[11px] font-medium tracking-wide text-muted-foreground uppercase">
                        Window
                    </span>
                    <div className="inline-flex rounded-lg border bg-muted/40 p-0.5">
                        {(
                            [
                                { id: '7d', label: '7D' },
                                { id: '30d', label: '30D' },
                                { id: '90d', label: '90D' },
                                { id: 'all', label: 'All' },
                            ] as const
                        ).map((option) => (
                            <Button
                                key={option.id}
                                type="button"
                                size="sm"
                                variant={
                                    filters.range === option.id
                                        ? 'default'
                                        : 'ghost'
                                }
                                className="h-7 px-2.5 text-xs"
                                onClick={() =>
                                    applyFilter({ range: option.id })
                                }
                            >
                                {option.label}
                            </Button>
                        ))}
                    </div>
                </div>

                <div className="flex min-w-[10rem] flex-1 flex-col gap-1.5">
                    <Label htmlFor="filter-feature" className="text-xs">
                        Feature
                    </Label>
                    <select
                        id="filter-feature"
                        value={filters.feature ?? ''}
                        className="h-9 rounded-md border border-input bg-background px-2.5 text-xs"
                        onChange={(e) =>
                            applyFilter({ feature: e.target.value || null })
                        }
                    >
                        <option value="">All features</option>
                        {filterOptions.features.map((item) => (
                            <option key={item.value} value={item.value}>
                                {item.label}
                            </option>
                        ))}
                    </select>
                </div>

                <div className="flex min-w-[10rem] flex-1 flex-col gap-1.5">
                    <Label htmlFor="filter-model" className="text-xs">
                        Model
                    </Label>
                    <select
                        id="filter-model"
                        value={filters.model ?? ''}
                        className="h-9 rounded-md border border-input bg-background px-2.5 text-xs"
                        onChange={(e) =>
                            applyFilter({ model: e.target.value || null })
                        }
                    >
                        <option value="">All models</option>
                        {filterOptions.models.map((modelName) => (
                            <option key={modelName} value={modelName}>
                                {modelName}
                            </option>
                        ))}
                    </select>
                </div>

                <div className="flex min-w-[10rem] flex-1 flex-col gap-1.5">
                    <Label htmlFor="filter-workspace" className="text-xs">
                        Workspace
                    </Label>
                    <select
                        id="filter-workspace"
                        value={filters.team_id ? String(filters.team_id) : ''}
                        className="h-9 rounded-md border border-input bg-background px-2.5 text-xs"
                        onChange={(e) =>
                            applyFilter({
                                team_id: e.target.value
                                    ? Number(e.target.value)
                                    : null,
                            })
                        }
                    >
                        <option value="">All workspaces</option>
                        {filterOptions.workspaces.map((workspace) => (
                            <option
                                key={workspace.id}
                                value={String(workspace.id)}
                            >
                                {workspace.name}
                            </option>
                        ))}
                    </select>
                </div>

                <div className="flex min-w-[8.5rem] flex-col gap-1.5">
                    <Label htmlFor="filter-status" className="text-xs">
                        Status
                    </Label>
                    <select
                        id="filter-status"
                        value={filters.status ?? ''}
                        className="h-9 rounded-md border border-input bg-background px-2.5 text-xs"
                        onChange={(e) =>
                            applyFilter({ status: e.target.value || null })
                        }
                    >
                        <option value="">All statuses</option>
                        {filterOptions.statuses.map((item) => (
                            <option key={item.value} value={item.value}>
                                {item.label}
                            </option>
                        ))}
                    </select>
                </div>
            </CollapsibleSection>

            <CollapsibleSection
                sectionKey="overview"
                ariaLabel="AI usage overview"
                title="Overview"
                description="Aggregate spend, call volume, token efficiency, and average latency."
                collapsedSummary={`${formatUsdFromMicrodollars(summary.totalCostMicrodollars)} spend · ${summary.totalCalls} calls · ${formatTokenCount(summary.totalTokens)} tokens · ${formatDurationMs(summary.avgDurationMs)} avg latency`}
                open={sectionsOpen.overview}
                onOpenChange={(open) => toggleSection('overview', open)}
                contentClassName="grid gap-4 sm:grid-cols-2 lg:grid-cols-4"
            >
                <article className="rounded-xl border bg-card p-5">
                    <div className="flex items-center justify-between text-xs text-muted-foreground">
                        <span>Total spend</span>
                        <Coins className="size-4" aria-hidden="true" />
                    </div>
                    <p className="mt-2 text-2xl font-semibold tabular-nums">
                        {formatUsdFromMicrodollars(
                            summary.totalCostMicrodollars,
                        )}
                    </p>
                    <p className="mt-1 text-xs text-muted-foreground tabular-nums">
                        Avg{' '}
                        {formatUsdFromMicrodollars(summary.avgCostMicrodollars)}
                        /call
                        {summary.costDeltaPercent !== null && (
                            <span className="ml-1">
                                ({summary.costDeltaPercent > 0 ? '+' : ''}
                                {summary.costDeltaPercent}% vs prev)
                            </span>
                        )}
                    </p>
                </article>

                <article className="rounded-xl border bg-card p-5">
                    <div className="flex items-center justify-between text-xs text-muted-foreground">
                        <span>Agent &amp; classifier calls</span>
                        <Activity className="size-4" aria-hidden="true" />
                    </div>
                    <p className="mt-2 text-2xl font-semibold tabular-nums">
                        {summary.totalCalls}
                    </p>
                    <p className="mt-1 text-xs text-muted-foreground tabular-nums">
                        {summary.successRatePercent}% success ·{' '}
                        {summary.failedCalls} failed · {summary.totalToolCalls}{' '}
                        tools
                    </p>
                </article>

                <article className="rounded-xl border bg-card p-5">
                    <div className="flex items-center justify-between text-xs text-muted-foreground">
                        <span>Total tokens</span>
                        <Cpu className="size-4" aria-hidden="true" />
                    </div>
                    <p className="mt-2 text-2xl font-semibold tabular-nums">
                        {formatTokenCount(summary.totalTokens)}
                    </p>
                    <p className="mt-1 text-xs text-muted-foreground tabular-nums">
                        Cache hit {summary.cacheHitRatePercent}% · Saved{' '}
                        {formatUsdFromMicrodollars(
                            summary.estimatedCacheSavingsMicrodollars,
                        )}
                    </p>
                </article>

                <article className="rounded-xl border bg-card p-5">
                    <div className="flex items-center justify-between text-xs text-muted-foreground">
                        <span>Active usage &amp; latency</span>
                        <Users className="size-4" aria-hidden="true" />
                    </div>
                    <p className="mt-2 text-2xl font-semibold tabular-nums">
                        {formatDurationMs(summary.avgDurationMs)}
                    </p>
                    <p className="mt-1 text-xs text-muted-foreground tabular-nums">
                        {summary.activeUsers} user(s) ·{' '}
                        {summary.activeWorkspaces} workspace(s) ·{' '}
                        {summary.avgStepsPerCall} steps/call
                    </p>
                </article>
            </CollapsibleSection>

            <CollapsibleSection
                sectionKey="daily-usage"
                ariaLabel="Daily AI usage"
                title="Daily AI Usage"
                description="Toggle between USD spend, token consumption, and call volume."
                collapsedSummary={`${daily.length} day(s) in window · ${summary.totalCalls} total calls`}
                open={sectionsOpen.dailyUsage}
                onOpenChange={(open) => toggleSection('dailyUsage', open)}
            >
                <AiDailyUsageChart days={daily} />
            </CollapsibleSection>

            {modelRouting && (
                <CollapsibleSection
                    sectionKey="model-routing"
                    ariaLabel="Dynamic model routing"
                    icon={
                        <Zap
                            className="size-4 shrink-0 text-primary"
                            aria-hidden="true"
                        />
                    }
                    title="Dynamic Model Routing"
                    description={`${modelRouting.routedCalls} routed turn(s) · ${modelRouting.readOnlyScopedCalls} read-only scoped · ${modelRouting.domainScopedCalls} domain-scoped · ${modelRouting.routerCalls} classifier call(s) (${formatDurationMs(modelRouting.routerAvgDurationMs)}, ${formatUsdFromMicrodollars(modelRouting.routerCostMicrodollars)})`}
                    collapsedSummary={`${modelRouting.fastCalls} fast (${modelRouting.fastSharePercent}%) · ${modelRouting.flagshipCalls} flagship (${modelRouting.flagshipSharePercent}%)`}
                    open={sectionsOpen.modelRouting}
                    onOpenChange={(open) => toggleSection('modelRouting', open)}
                >
                    <div className="grid gap-3 md:grid-cols-2">
                        <div className="rounded-lg border p-3.5 text-xs">
                            <div className="flex items-center justify-between gap-2">
                                <span className="font-medium">
                                    Fast tier ·{' '}
                                    <code>{modelRouting.models.fast}</code>
                                </span>
                                <span className="font-semibold tabular-nums">
                                    {modelRouting.fastCalls} calls (
                                    {modelRouting.fastSharePercent}%)
                                </span>
                            </div>
                            <p className="mt-1.5 text-muted-foreground tabular-nums">
                                Avg latency:{' '}
                                {formatDurationMs(
                                    modelRouting.fastAvgDurationMs,
                                )}{' '}
                                · Avg tokens:{' '}
                                {formatTokenCount(modelRouting.fastAvgTokens)} ·
                                Cost:{' '}
                                {formatUsdFromMicrodollars(
                                    modelRouting.fastCostMicrodollars,
                                )}
                            </p>
                        </div>

                        <div className="rounded-lg border p-3.5 text-xs">
                            <div className="flex items-center justify-between gap-2">
                                <span className="font-medium">
                                    Flagship tier ·{' '}
                                    <code>{modelRouting.models.flagship}</code>
                                </span>
                                <span className="font-semibold tabular-nums">
                                    {modelRouting.flagshipCalls} calls (
                                    {modelRouting.flagshipSharePercent}%)
                                </span>
                            </div>
                            <p className="mt-1.5 text-muted-foreground tabular-nums">
                                Avg latency:{' '}
                                {formatDurationMs(
                                    modelRouting.flagshipAvgDurationMs,
                                )}{' '}
                                · Avg tokens:{' '}
                                {formatTokenCount(
                                    modelRouting.flagshipAvgTokens,
                                )}{' '}
                                · Cost:{' '}
                                {formatUsdFromMicrodollars(
                                    modelRouting.flagshipCostMicrodollars,
                                )}
                            </p>
                        </div>
                    </div>
                </CollapsibleSection>
            )}

            <div className="grid items-start gap-6 lg:grid-cols-2">
                <CollapsibleSection
                    sectionKey="cost-by-feature"
                    ariaLabel="Cost by feature"
                    title="Cost by Feature"
                    description="Click a feature to filter the dashboard to that AI workflow."
                    collapsedSummary={`${byFeature.length} feature(s)`}
                    open={sectionsOpen.byFeature}
                    onOpenChange={(open) => toggleSection('byFeature', open)}
                >
                    {byFeature.length === 0 ? (
                        <p className="rounded-lg border border-dashed p-6 text-center text-xs text-muted-foreground">
                            No feature usage recorded in this window.
                        </p>
                    ) : (
                        <div className="space-y-1.5">
                            {byFeature.map((row) => (
                                <button
                                    key={row.feature}
                                    type="button"
                                    aria-pressed={
                                        filters.feature === row.feature
                                    }
                                    className={`w-full space-y-1.5 rounded-lg border px-2.5 py-2 text-left transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring ${
                                        filters.feature === row.feature
                                            ? 'border-primary/40 bg-primary/5'
                                            : 'border-transparent hover:bg-muted/50'
                                    }`}
                                    onClick={() =>
                                        applyFilter({
                                            feature:
                                                filters.feature === row.feature
                                                    ? null
                                                    : row.feature,
                                        })
                                    }
                                >
                                    <div className="flex items-center justify-between gap-2 text-sm">
                                        <span className="font-medium">
                                            {row.label}
                                        </span>
                                        <span className="font-semibold tabular-nums">
                                            {formatUsdFromMicrodollars(
                                                row.costMicrodollars,
                                            )}{' '}
                                            <span className="ml-1 text-xs font-normal text-muted-foreground">
                                                ({row.sharePercent}%)
                                            </span>
                                        </span>
                                    </div>
                                    <div className="h-2 w-full overflow-hidden rounded-full bg-muted">
                                        <div
                                            className="h-full rounded-full bg-primary transition-all"
                                            style={{
                                                width: `${Math.max(4, Math.min(100, row.sharePercent))}%`,
                                            }}
                                        />
                                    </div>
                                    <p className="text-xs text-muted-foreground tabular-nums">
                                        {row.calls} calls ·{' '}
                                        {formatTokenCount(row.totalTokens)}{' '}
                                        tokens · {row.toolCalls} tool calls
                                    </p>
                                </button>
                            ))}
                        </div>
                    )}
                </CollapsibleSection>

                <CollapsibleSection
                    sectionKey="cost-by-model"
                    ariaLabel="Cost by model"
                    title="Cost by Model"
                    description={
                        <>
                            Per-model token volume and <code>models.dev</code>{' '}
                            unit rates (USD per 1M tokens).
                        </>
                    }
                    collapsedSummary={`${byModel.length} model(s)`}
                    open={sectionsOpen.byModel}
                    onOpenChange={(open) => toggleSection('byModel', open)}
                >
                    {byModel.length === 0 ? (
                        <p className="rounded-lg border border-dashed p-6 text-center text-xs text-muted-foreground">
                            No model calls recorded in this window.
                        </p>
                    ) : (
                        <div
                            role="region"
                            tabIndex={0}
                            aria-label="Cost by model table"
                            className="overflow-x-auto"
                        >
                            <table className="w-full text-left text-xs">
                                <thead>
                                    <tr className="border-b text-muted-foreground">
                                        <th
                                            scope="col"
                                            className="py-2 pr-3 font-medium"
                                        >
                                            Model
                                        </th>
                                        <th
                                            scope="col"
                                            className="px-2 py-2 text-right font-medium"
                                        >
                                            Calls
                                        </th>
                                        <th
                                            scope="col"
                                            className="px-2 py-2 text-right font-medium"
                                        >
                                            Tokens
                                        </th>
                                        <th
                                            scope="col"
                                            className="py-2 pl-2 text-right font-medium"
                                        >
                                            Cost
                                        </th>
                                    </tr>
                                </thead>
                                <tbody className="divide-y">
                                    {byModel.map((row) => (
                                        <tr
                                            key={`${row.provider}-${row.model}`}
                                        >
                                            <td className="py-2.5 pr-3">
                                                <div className="font-medium text-foreground">
                                                    {row.model}
                                                </div>
                                                <div className="text-[11px] text-muted-foreground">
                                                    {row.provider} · In{' '}
                                                    {formatRatePerMillion(
                                                        row.inputPerMillion,
                                                    )}{' '}
                                                    · Out{' '}
                                                    {formatRatePerMillion(
                                                        row.outputPerMillion,
                                                    )}
                                                </div>
                                            </td>
                                            <td className="px-2 py-2.5 text-right tabular-nums">
                                                {row.calls}
                                            </td>
                                            <td className="px-2 py-2.5 text-right tabular-nums">
                                                {formatTokenCount(
                                                    row.totalTokens,
                                                )}
                                            </td>
                                            <td className="py-2.5 pl-2 text-right font-semibold tabular-nums">
                                                {formatUsdFromMicrodollars(
                                                    row.costMicrodollars,
                                                )}
                                            </td>
                                        </tr>
                                    ))}
                                </tbody>
                            </table>
                        </div>
                    )}
                </CollapsibleSection>
            </div>

            <div className="grid items-start gap-6 lg:grid-cols-2">
                <CollapsibleSection
                    sectionKey="cost-by-user"
                    ariaLabel="Cost by user"
                    title="Cost by User"
                    description="Click a user to filter invocations by account."
                    collapsedSummary={`${byUser.length} user(s)`}
                    open={sectionsOpen.byUser}
                    onOpenChange={(open) => toggleSection('byUser', open)}
                >
                    {byUser.length === 0 ? (
                        <p className="rounded-lg border border-dashed p-6 text-center text-xs text-muted-foreground">
                            No user calls recorded in this window.
                        </p>
                    ) : (
                        <div
                            role="region"
                            tabIndex={0}
                            aria-label="Cost by user table"
                            className="overflow-x-auto"
                        >
                            <table className="w-full text-left text-xs">
                                <thead>
                                    <tr className="border-b text-muted-foreground">
                                        <th
                                            scope="col"
                                            className="py-2 pr-3 font-medium"
                                        >
                                            User
                                        </th>
                                        <th
                                            scope="col"
                                            className="px-2 py-2 text-right font-medium"
                                        >
                                            Calls
                                        </th>
                                        <th
                                            scope="col"
                                            className="px-2 py-2 text-right font-medium"
                                        >
                                            Tokens
                                        </th>
                                        <th
                                            scope="col"
                                            className="py-2 pl-2 text-right font-medium"
                                        >
                                            Cost
                                        </th>
                                    </tr>
                                </thead>
                                <tbody className="divide-y">
                                    {byUser.map((row) => (
                                        <tr key={row.userId ?? 'system'}>
                                            <td className="py-2.5 pr-3">
                                                {row.userId ? (
                                                    <button
                                                        type="button"
                                                        className="text-left font-medium text-foreground underline-offset-2 hover:underline"
                                                        onClick={() =>
                                                            applyFilter({
                                                                user_id:
                                                                    row.userId,
                                                            })
                                                        }
                                                    >
                                                        {row.name}
                                                    </button>
                                                ) : (
                                                    <span className="font-medium">
                                                        {row.name}
                                                    </span>
                                                )}
                                                {row.email && (
                                                    <div className="text-[11px] text-muted-foreground">
                                                        {row.email}
                                                    </div>
                                                )}
                                            </td>
                                            <td className="px-2 py-2.5 text-right tabular-nums">
                                                {row.calls}
                                            </td>
                                            <td className="px-2 py-2.5 text-right tabular-nums">
                                                {formatTokenCount(
                                                    row.totalTokens,
                                                )}
                                            </td>
                                            <td className="py-2.5 pl-2 text-right font-semibold tabular-nums">
                                                {formatUsdFromMicrodollars(
                                                    row.costMicrodollars,
                                                )}
                                            </td>
                                        </tr>
                                    ))}
                                </tbody>
                            </table>
                        </div>
                    )}
                </CollapsibleSection>

                <CollapsibleSection
                    sectionKey="cost-by-workspace"
                    ariaLabel="Cost by workspace"
                    title="Cost by Workspace"
                    description="Spend and active users grouped by farm workspace."
                    collapsedSummary={`${byWorkspace.length} workspace(s)`}
                    open={sectionsOpen.byWorkspace}
                    onOpenChange={(open) => toggleSection('byWorkspace', open)}
                >
                    {byWorkspace.length === 0 ? (
                        <p className="rounded-lg border border-dashed p-6 text-center text-xs text-muted-foreground">
                            No workspace calls recorded in this window.
                        </p>
                    ) : (
                        <div
                            role="region"
                            tabIndex={0}
                            aria-label="Cost by workspace table"
                            className="overflow-x-auto"
                        >
                            <table className="w-full text-left text-xs">
                                <thead>
                                    <tr className="border-b text-muted-foreground">
                                        <th
                                            scope="col"
                                            className="py-2 pr-3 font-medium"
                                        >
                                            Workspace
                                        </th>
                                        <th
                                            scope="col"
                                            className="px-2 py-2 text-right font-medium"
                                        >
                                            Calls
                                        </th>
                                        <th
                                            scope="col"
                                            className="px-2 py-2 text-right font-medium"
                                        >
                                            Tokens
                                        </th>
                                        <th
                                            scope="col"
                                            className="py-2 pl-2 text-right font-medium"
                                        >
                                            Cost
                                        </th>
                                    </tr>
                                </thead>
                                <tbody className="divide-y">
                                    {byWorkspace.map((row) => (
                                        <tr key={row.teamId ?? 'unassigned'}>
                                            <td className="py-2.5 pr-3">
                                                {row.teamId ? (
                                                    <button
                                                        type="button"
                                                        className="text-left font-medium text-foreground underline-offset-2 hover:underline"
                                                        onClick={() =>
                                                            applyFilter({
                                                                team_id:
                                                                    row.teamId,
                                                            })
                                                        }
                                                    >
                                                        {row.name}
                                                    </button>
                                                ) : (
                                                    <span className="font-medium">
                                                        {row.name}
                                                    </span>
                                                )}
                                                <div className="text-[11px] text-muted-foreground">
                                                    {row.planLabel ?? '—'} ·{' '}
                                                    {row.activeUsers} user(s)
                                                </div>
                                            </td>
                                            <td className="px-2 py-2.5 text-right tabular-nums">
                                                {row.calls}
                                            </td>
                                            <td className="px-2 py-2.5 text-right tabular-nums">
                                                {formatTokenCount(
                                                    row.totalTokens,
                                                )}
                                            </td>
                                            <td className="py-2.5 pl-2 text-right font-semibold tabular-nums">
                                                {formatUsdFromMicrodollars(
                                                    row.costMicrodollars,
                                                )}
                                            </td>
                                        </tr>
                                    ))}
                                </tbody>
                            </table>
                        </div>
                    )}
                </CollapsibleSection>
            </div>

            <CollapsibleSection
                sectionKey="recent-calls"
                ariaLabel="Recent AI calls"
                title="Recent AI Calls"
                description={`${recentCalls.total} invocation(s) matching current filters.`}
                collapsedSummary={`${recentCalls.total} invocation(s) matching current filters`}
                open={sectionsOpen.recentCalls}
                onOpenChange={(open) => toggleSection('recentCalls', open)}
                contentClassName="space-y-4"
            >
                {recentCalls.data.length === 0 ? (
                    <p className="rounded-lg border border-dashed p-8 text-center text-sm text-muted-foreground">
                        No AI calls match the selected filters.
                    </p>
                ) : (
                    <div
                        role="region"
                        tabIndex={0}
                        aria-label="Recent AI calls ledger"
                        className="overflow-x-auto"
                    >
                        <table className="w-full text-left text-xs">
                            <thead>
                                <tr className="border-b text-muted-foreground">
                                    <th
                                        scope="col"
                                        className="py-2 pr-3 font-medium"
                                    >
                                        When
                                    </th>
                                    <th
                                        scope="col"
                                        className="px-2 py-2 font-medium"
                                    >
                                        Feature
                                    </th>
                                    <th
                                        scope="col"
                                        className="px-2 py-2 font-medium"
                                    >
                                        User / Workspace
                                    </th>
                                    <th
                                        scope="col"
                                        className="px-2 py-2 font-medium"
                                    >
                                        Model
                                    </th>
                                    <th
                                        scope="col"
                                        className="px-2 py-2 text-right font-medium"
                                    >
                                        Tokens (In / Out)
                                    </th>
                                    <th
                                        scope="col"
                                        className="px-2 py-2 text-right font-medium"
                                    >
                                        Latency
                                    </th>
                                    <th
                                        scope="col"
                                        className="px-2 py-2 font-medium"
                                    >
                                        Status
                                    </th>
                                    <th
                                        scope="col"
                                        className="py-2 pl-2 text-right font-medium"
                                    >
                                        Cost
                                    </th>
                                </tr>
                            </thead>
                            <tbody className="divide-y">
                                {recentCalls.data.map((call) => (
                                    <tr key={call.id}>
                                        <td className="py-2.5 pr-3 whitespace-nowrap text-muted-foreground tabular-nums">
                                            {call.occurredAtFormatted}
                                        </td>
                                        <td className="px-2 py-2.5 font-medium whitespace-nowrap">
                                            {call.featureLabel}
                                        </td>
                                        <td className="px-2 py-2.5">
                                            <div className="font-medium">
                                                {call.user?.name ?? 'System'}
                                                {call.impersonator && (
                                                    <span className="ml-1 text-[11px] font-normal text-amber-600 dark:text-amber-400">
                                                        (via{' '}
                                                        {call.impersonator.name}
                                                        )
                                                    </span>
                                                )}
                                            </div>
                                            <div className="text-[11px] text-muted-foreground">
                                                {call.team?.name ??
                                                    'Unassigned'}
                                            </div>
                                        </td>
                                        <td className="px-2 py-2.5 whitespace-nowrap">
                                            <span className="font-medium">
                                                {call.model}
                                            </span>
                                            <span className="ml-1 text-[11px] text-muted-foreground">
                                                ({call.provider})
                                            </span>
                                        </td>
                                        <td className="px-2 py-2.5 text-right whitespace-nowrap tabular-nums">
                                            {formatTokenCount(call.inputTokens)}{' '}
                                            /{' '}
                                            {formatTokenCount(
                                                call.outputTokens,
                                            )}
                                        </td>
                                        <td className="px-2 py-2.5 text-right whitespace-nowrap text-muted-foreground tabular-nums">
                                            {formatDurationMs(call.durationMs)}
                                        </td>
                                        <td className="px-2 py-2.5">
                                            <Badge
                                                variant={statusBadgeVariant(
                                                    call.status,
                                                )}
                                            >
                                                {call.status}
                                            </Badge>
                                        </td>
                                        <td className="py-2.5 pl-2 text-right font-semibold whitespace-nowrap tabular-nums">
                                            {call.pricingStatus === 'priced' ? (
                                                formatUsdFromMicrodollars(
                                                    call.costMicrodollars,
                                                )
                                            ) : (
                                                <span className="font-normal text-amber-600 dark:text-amber-400">
                                                    Unpriced
                                                </span>
                                            )}
                                        </td>
                                    </tr>
                                ))}
                            </tbody>
                        </table>
                    </div>
                )}

                <Pagination paginator={recentCalls} />
            </CollapsibleSection>
        </div>
    );
}
