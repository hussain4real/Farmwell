import {
    Activity,
    CloudRain,
    Droplets,
    Egg,
    HeartPulse,
    Scale,
    Sprout,
    Wheat,
} from 'lucide-react';
import { DateDisplay } from '@/components/common/DateDisplay';
import { FarmTypeBadge } from '@/components/common/FarmTypeBadge';
import { MetricCard } from '@/components/common/MetricCard';
import { Badge } from '@/components/ui/badge';
import type { InvestorCycleSnapshot } from '@/types/investors';
import { MiniBarChart } from './MiniBarChart';

export type InvestorCycleHealthCardProps = {
    snapshot: InvestorCycleSnapshot;
};

function getWaterBadge(
    status: InvestorCycleSnapshot['aquaculture']['waterStatus'],
) {
    switch (status) {
        case 'optimal': {
            return {
                label: 'Optimal water',
                classes:
                    'border-emerald-200 bg-emerald-50 text-emerald-800 dark:border-emerald-800/60 dark:bg-emerald-950/60 dark:text-emerald-200',
            };
        }

        case 'warning': {
            return {
                label: 'Water attention',
                classes:
                    'border-amber-200 bg-amber-50 text-amber-800 dark:border-amber-800/60 dark:bg-amber-950/60 dark:text-amber-200',
            };
        }

        case 'critical': {
            return {
                label: 'Critical water alert',
                classes:
                    'border-rose-200 bg-rose-50 text-rose-800 dark:border-rose-800/60 dark:bg-rose-950/60 dark:text-rose-200',
            };
        }

        default: {
            return {
                label: 'No water readings',
                classes: 'border-border bg-muted text-muted-foreground',
            };
        }
    }
}

function getPestTone(
    pressure: string | null,
): 'emerald' | 'amber' | 'rose' | 'default' {
    switch (pressure) {
        case 'none':
        case 'low': {
            return 'emerald';
        }

        case 'moderate': {
            return 'amber';
        }

        case 'high': {
            return 'rose';
        }

        default: {
            return 'default';
        }
    }
}

function getChartSeries(snapshot: InvestorCycleSnapshot) {
    if (
        snapshot.domain === 'poultry' &&
        snapshot.series.eggs.some((value) => value > 0)
    ) {
        return {
            title: 'Daily egg collection (last 14 logs)',
            values: snapshot.series.eggs,
            unit: 'eggs',
            tone: 'amber' as const,
        };
    }

    if (snapshot.domain === 'crop') {
        return {
            title: 'Rainfall recorded (last 14 logs)',
            values: snapshot.series.rainfallMm,
            unit: 'mm',
            tone: 'cyan' as const,
        };
    }

    return {
        title: 'Daily feed used (last 14 logs)',
        values: snapshot.series.feedKg,
        unit: 'kg',
        tone: 'emerald' as const,
    };
}

export function InvestorCycleHealthCard({
    snapshot,
}: InvestorCycleHealthCardProps) {
    const waterBadge = getWaterBadge(snapshot.aquaculture.waterStatus);
    const pestTone = getPestTone(snapshot.crop.latestPestPressure);
    const chartSeries = getChartSeries(snapshot);
    const clampedProgress = Math.min(
        100,
        Math.max(0, snapshot.progressPercent),
    );

    return (
        <section
            aria-label="Live cycle health and progress"
            className="space-y-4 rounded-2xl border bg-card p-4 shadow-xs sm:p-6"
        >
            <div className="flex flex-wrap items-start justify-between gap-3">
                <div className="min-w-0 space-y-1">
                    <div className="flex flex-wrap items-center gap-2">
                        <FarmTypeBadge
                            farmType={snapshot.farmType}
                            label={snapshot.farmTypeLabel}
                        />
                        <Badge variant="outline">{snapshot.statusLabel}</Badge>
                        {snapshot.domain === 'aquaculture' && (
                            <Badge
                                variant="outline"
                                className={waterBadge.classes}
                            >
                                {waterBadge.label}
                            </Badge>
                        )}
                    </div>
                    <h3 className="text-base font-semibold tracking-tight sm:text-lg">
                        {snapshot.cycleName}
                        {snapshot.season && (
                            <span className="text-sm font-normal text-muted-foreground">
                                {' '}
                                · {snapshot.season}
                            </span>
                        )}
                    </h3>
                    <p className="text-xs text-muted-foreground">
                        Live operational snapshot · Day {snapshot.ageDays}
                        {snapshot.lastLoggedOn && (
                            <>
                                {' '}
                                · Last daily log{' '}
                                <DateDisplay value={snapshot.lastLoggedOn} />
                            </>
                        )}
                    </p>
                </div>
                <div className="min-w-36 text-start sm:text-end">
                    <p className="text-xs text-muted-foreground">
                        Cycle progress
                    </p>
                    <p className="text-xl font-semibold tabular-nums">
                        {snapshot.progressPercent}%
                    </p>
                    <div className="mt-1.5 h-1.5 w-36 overflow-hidden rounded-full bg-muted">
                        <div
                            className="h-full rounded-full bg-primary transition-all"
                            style={{ width: `${clampedProgress}%` }}
                        />
                    </div>
                </div>
            </div>

            {snapshot.domain === 'poultry' && (
                <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
                    <MetricCard
                        label="Current flock"
                        value={
                            snapshot.stock.currentCount !== null
                                ? snapshot.stock.currentCount.toLocaleString()
                                : '—'
                        }
                        subtext={
                            snapshot.stock.survivalRatePercent !== null
                                ? `${snapshot.stock.survivalRatePercent}% survival`
                                : 'Stock count not tracked'
                        }
                        progress={snapshot.stock.survivalRatePercent}
                        tone="emerald"
                        icon={HeartPulse}
                    />
                    <MetricCard
                        label="Eggs collected"
                        value={snapshot.poultry.totalEggs.toLocaleString()}
                        subtext={`${snapshot.poultry.totalCrates} crates total`}
                        tone="amber"
                        icon={Egg}
                    />
                    <MetricCard
                        label="7-day lay rate"
                        value={
                            snapshot.poultry.recentLayRatePercent !== null
                                ? `${snapshot.poultry.recentLayRatePercent}%`
                                : '—'
                        }
                        subtext="Rolling weekly flock average"
                        tone="cyan"
                        icon={Activity}
                    />
                    <MetricCard
                        label="Feed consumed"
                        value={`${snapshot.feeding.totalFeedKg.toLocaleString()} kg`}
                        subtext={
                            snapshot.feeding.fcr !== null
                                ? `FCR ${snapshot.feeding.fcr} · ${snapshot.feeding.averageDailyFeedKg} kg/day`
                                : `${snapshot.feeding.averageDailyFeedKg} kg/day avg`
                        }
                        icon={Scale}
                    />
                </div>
            )}

            {snapshot.domain === 'aquaculture' && (
                <div className="space-y-3">
                    <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
                        <MetricCard
                            label="Current stock"
                            value={
                                snapshot.stock.currentCount !== null
                                    ? snapshot.stock.currentCount.toLocaleString()
                                    : '—'
                            }
                            subtext={
                                snapshot.stock.survivalRatePercent !== null
                                    ? `${snapshot.stock.survivalRatePercent}% survival`
                                    : 'Stocking count pending'
                            }
                            progress={snapshot.stock.survivalRatePercent}
                            tone="cyan"
                            icon={HeartPulse}
                        />
                        <MetricCard
                            label="Estimated biomass"
                            value={
                                snapshot.feeding.estimatedBiomassKg !== null
                                    ? `${snapshot.feeding.estimatedBiomassKg.toLocaleString()} kg`
                                    : '—'
                            }
                            subtext={
                                snapshot.feeding.latestAverageWeightG !== null
                                    ? `${snapshot.feeding.latestAverageWeightG} g avg weight`
                                    : 'Weight sampling pending'
                            }
                            tone="emerald"
                            icon={Scale}
                        />
                        <MetricCard
                            label="Feed consumed"
                            value={`${snapshot.feeding.totalFeedKg.toLocaleString()} kg`}
                            subtext={
                                snapshot.feeding.fcr !== null
                                    ? `FCR ${snapshot.feeding.fcr}`
                                    : `${snapshot.feeding.averageDailyFeedKg} kg/day avg`
                            }
                            tone="amber"
                            icon={Activity}
                        />
                        <MetricCard
                            label="Water exchanges"
                            value={snapshot.aquaculture.waterExchangeCount}
                            subtext={`${snapshot.logCount} daily logs recorded`}
                            tone="cyan"
                            icon={Droplets}
                        />
                    </div>

                    <dl className="grid grid-cols-2 gap-3 rounded-xl border bg-muted/30 p-3 text-xs sm:grid-cols-4">
                        <div>
                            <dt className="text-muted-foreground">Water pH</dt>
                            <dd className="mt-0.5 text-sm font-semibold tabular-nums">
                                {snapshot.aquaculture.latestPh ?? '—'}
                            </dd>
                        </div>
                        <div>
                            <dt className="text-muted-foreground">
                                Temperature
                            </dt>
                            <dd className="mt-0.5 text-sm font-semibold tabular-nums">
                                {snapshot.aquaculture.latestTempC !== null
                                    ? `${snapshot.aquaculture.latestTempC} °C`
                                    : '—'}
                            </dd>
                        </div>
                        <div>
                            <dt className="text-muted-foreground">
                                Dissolved O₂
                            </dt>
                            <dd className="mt-0.5 text-sm font-semibold tabular-nums">
                                {snapshot.aquaculture.latestDissolvedOxygen !==
                                null
                                    ? `${snapshot.aquaculture.latestDissolvedOxygen} mg/L`
                                    : '—'}
                            </dd>
                        </div>
                        <div>
                            <dt className="text-muted-foreground">Ammonia</dt>
                            <dd className="mt-0.5 text-sm font-semibold tabular-nums">
                                {snapshot.aquaculture.latestAmmonia !== null
                                    ? `${snapshot.aquaculture.latestAmmonia} mg/L`
                                    : '—'}
                            </dd>
                        </div>
                    </dl>
                </div>
            )}

            {snapshot.domain === 'crop' && (
                <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
                    <MetricCard
                        label="Growth stage"
                        value={
                            snapshot.crop.currentGrowthStageLabel ?? 'Recorded'
                        }
                        subtext={`${snapshot.crop.stageProgressPercent}% of stage timeline`}
                        progress={snapshot.crop.stageProgressPercent}
                        tone="emerald"
                        icon={Sprout}
                    />
                    <MetricCard
                        label="Cumulative rainfall"
                        value={`${snapshot.crop.totalRainfallMm} mm`}
                        subtext={`${snapshot.logCount} field logs recorded`}
                        tone="cyan"
                        icon={CloudRain}
                    />
                    <MetricCard
                        label="Irrigation runs"
                        value={snapshot.crop.irrigationCount}
                        subtext="Recorded irrigation sessions"
                        tone="emerald"
                        icon={Droplets}
                    />
                    <MetricCard
                        label="Pest pressure"
                        value={
                            snapshot.crop.latestPestPressureLabel ??
                            'Not logged'
                        }
                        subtext="Latest field assessment"
                        tone={pestTone}
                        icon={Wheat}
                    />
                </div>
            )}

            {snapshot.domain === 'general' && (
                <div className="grid gap-3 sm:grid-cols-3">
                    <MetricCard
                        label="Daily logs"
                        value={snapshot.logCount}
                        subtext={`Cycle day ${snapshot.ageDays}`}
                        tone="emerald"
                        icon={Activity}
                    />
                    <MetricCard
                        label="Current stock"
                        value={
                            snapshot.stock.currentCount !== null
                                ? snapshot.stock.currentCount.toLocaleString()
                                : '—'
                        }
                        subtext={
                            snapshot.stock.survivalRatePercent !== null
                                ? `${snapshot.stock.survivalRatePercent}% survival`
                                : undefined
                        }
                        icon={HeartPulse}
                    />
                    <MetricCard
                        label="Feed consumed"
                        value={`${snapshot.feeding.totalFeedKg.toLocaleString()} kg`}
                        icon={Scale}
                    />
                </div>
            )}

            {snapshot.series.dates.length > 0 && (
                <div className="rounded-xl border bg-muted/20 p-3.5">
                    <p className="mb-2 text-xs font-medium text-muted-foreground">
                        {chartSeries.title}
                    </p>
                    <MiniBarChart
                        labels={snapshot.series.dates}
                        values={chartSeries.values}
                        unit={chartSeries.unit}
                        tone={chartSeries.tone}
                        height={88}
                    />
                </div>
            )}
        </section>
    );
}

export default InvestorCycleHealthCard;
