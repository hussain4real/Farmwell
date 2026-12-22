import {
    AlertTriangle,
    Calculator,
    Droplets,
    Egg,
    Fish,
    Scale,
    Sprout,
} from 'lucide-react';
import { CurrencyDisplay, MetricCard } from '@/components/common';
import { MiniBarChart } from '@/components/farmops/MiniBarChart';
import { SparklineChart } from '@/components/farmops/SparklineChart';
import type {
    CycleCalculators,
    CycleTelemetry,
} from '@/components/farmops/types';
import { Badge } from '@/components/ui/badge';

export type CycleTelemetrySectionProps = {
    domain: string;
    telemetry: CycleTelemetry;
    calculators: CycleCalculators;
};

export function CycleTelemetrySection({
    domain,
    telemetry,
    calculators,
}: CycleTelemetrySectionProps) {
    return (
        <div className="space-y-4">
            {/* Aquaculture water quality alerts */}
            {domain === 'aquaculture' &&
                telemetry.aquaculture.waterAlerts.length > 0 && (
                    <div className="flex items-start gap-3 rounded-xl border border-rose-300 bg-rose-50 p-4 text-sm text-rose-950 dark:border-rose-800 dark:bg-rose-950/40 dark:text-rose-200">
                        <Droplets className="mt-0.5 size-5 shrink-0" />
                        <div className="space-y-1">
                            <p className="font-semibold">Water quality alert</p>
                            <ul className="list-inside list-disc text-xs opacity-90">
                                {telemetry.aquaculture.waterAlerts.map(
                                    (alert, i) => (
                                        <li key={i}>{alert}</li>
                                    ),
                                )}
                            </ul>
                        </div>
                    </div>
                )}

            {/* Crop pest/disease alerts */}
            {domain === 'crop' &&
                (telemetry.crop.hasHighPestAlert ||
                    telemetry.crop.activeDiseaseAlert) && (
                    <div className="flex items-start gap-3 rounded-xl border border-amber-300 bg-amber-50 p-4 text-sm text-amber-950 dark:border-amber-800 dark:bg-amber-950/40 dark:text-amber-200">
                        <AlertTriangle className="mt-0.5 size-5 shrink-0" />
                        <div className="space-y-0.5">
                            <p className="font-semibold">
                                Field scouting alert
                            </p>
                            {telemetry.crop.hasHighPestAlert && (
                                <p className="text-xs">
                                    Pest pressure is currently{' '}
                                    {telemetry.crop.latestPestPressureLabel}.
                                </p>
                            )}
                            {telemetry.crop.activeDiseaseAlert && (
                                <p className="text-xs">
                                    Disease observed:{' '}
                                    {telemetry.crop.activeDiseaseAlert}
                                </p>
                            )}
                        </div>
                    </div>
                )}

            {/* KPI row */}
            <div className="grid grid-cols-2 gap-3 xl:grid-cols-4">
                {domain !== 'crop' ? (
                    <>
                        <MetricCard
                            label="Live stock"
                            value={
                                telemetry.stock.currentCount !== null
                                    ? telemetry.stock.currentCount.toLocaleString()
                                    : '—'
                            }
                            subtext={
                                telemetry.stock.survivalRatePercent !== null
                                    ? `${telemetry.stock.survivalRatePercent.toFixed(1)}% survival`
                                    : `${telemetry.stock.totalMortality} mortalities`
                            }
                            icon={domain === 'aquaculture' ? Fish : Scale}
                            tone="emerald"
                        />
                        <MetricCard
                            label="Total feed"
                            value={`${telemetry.feeding.totalFeedKg.toFixed(1)} kg`}
                            subtext={`Avg ${telemetry.feeding.averageDailyFeedKg.toFixed(1)} kg/day`}
                            icon={Scale}
                            tone="amber"
                        />
                        <MetricCard
                            label="Avg weight / FCR"
                            value={
                                telemetry.feeding.latestAverageWeightG !== null
                                    ? `${telemetry.feeding.latestAverageWeightG.toFixed(0)} g`
                                    : '—'
                            }
                            subtext={
                                telemetry.feeding.fcr !== null
                                    ? `FCR: ${telemetry.feeding.fcr.toFixed(2)}`
                                    : 'No FCR data yet'
                            }
                            icon={Calculator}
                        />
                        {domain === 'poultry' ? (
                            <MetricCard
                                label="Eggs collected"
                                value={telemetry.poultry.totalEggs.toLocaleString()}
                                subtext={
                                    telemetry.poultry.totalEggs > 0
                                        ? `${telemetry.poultry.totalCrates.toFixed(1)} crates · ${telemetry.poultry.damagedRatePercent.toFixed(1)}% cracked`
                                        : 'No eggs logged yet'
                                }
                                icon={Egg}
                                tone="cyan"
                            />
                        ) : (
                            <MetricCard
                                label="Water status"
                                value={telemetry.aquaculture.waterStatus}
                                subtext={`DO: ${telemetry.aquaculture.latestDissolvedOxygen ?? '—'} · pH: ${telemetry.aquaculture.latestPh ?? '—'}`}
                                icon={Droplets}
                                tone={
                                    telemetry.aquaculture.waterAlerts.length > 0
                                        ? 'rose'
                                        : 'cyan'
                                }
                            />
                        )}
                    </>
                ) : (
                    <>
                        <MetricCard
                            label="Growth stage"
                            value={
                                telemetry.crop.currentGrowthStageLabel ?? '—'
                            }
                            progress={telemetry.crop.stageProgressPercent}
                            icon={Sprout}
                            tone="emerald"
                        />
                        <MetricCard
                            label="Total rainfall"
                            value={`${telemetry.crop.totalRainfallMm.toFixed(1)} mm`}
                            subtext={`${telemetry.crop.irrigationCount} irrigation event(s)`}
                            icon={Droplets}
                            tone="cyan"
                        />
                        <MetricCard
                            label="Pest pressure"
                            value={
                                telemetry.crop.latestPestPressureLabel ?? 'None'
                            }
                            icon={AlertTriangle}
                            tone={
                                telemetry.crop.hasHighPestAlert
                                    ? 'rose'
                                    : 'default'
                            }
                        />
                        <MetricCard
                            label="Harvested yield"
                            value={telemetry.crop.totalHarvestedQuantity.toLocaleString()}
                            subtext={
                                telemetry.crop.yieldPerUnitArea !== null
                                    ? `${telemetry.crop.yieldPerUnitArea.toFixed(2)} / area unit`
                                    : 'Pending harvest'
                            }
                            icon={Sprout}
                            tone="amber"
                        />
                    </>
                )}
            </div>

            {/* Charts row */}
            <div className="grid gap-4 md:grid-cols-2">
                {domain !== 'crop' ? (
                    <>
                        <div className="space-y-3 rounded-2xl border bg-card p-5">
                            <p className="text-sm font-semibold">
                                Daily feed (last 14 days)
                            </p>
                            <MiniBarChart
                                labels={telemetry.series.dates}
                                values={telemetry.series.feedKg}
                                unit="kg"
                                tone="amber"
                            />
                        </div>
                        <div className="space-y-3 rounded-2xl border bg-card p-5">
                            <p className="text-sm font-semibold">
                                {domain === 'aquaculture'
                                    ? 'Dissolved oxygen trend (mg/L)'
                                    : telemetry.poultry.totalEggs > 0
                                      ? 'Eggs collected (last 14 days)'
                                      : 'Daily mortality (last 14 days)'}
                            </p>
                            {domain === 'aquaculture' ? (
                                <SparklineChart
                                    values={telemetry.series.dissolvedOxygen}
                                    tone="cyan"
                                    height={112}
                                />
                            ) : telemetry.poultry.totalEggs > 0 ? (
                                <MiniBarChart
                                    labels={telemetry.series.dates}
                                    values={telemetry.series.eggs}
                                    unit="eggs"
                                    tone="emerald"
                                />
                            ) : (
                                <MiniBarChart
                                    labels={telemetry.series.dates}
                                    values={telemetry.series.mortality}
                                    unit="birds"
                                    tone="rose"
                                />
                            )}
                        </div>
                    </>
                ) : (
                    <>
                        <div className="space-y-3 rounded-2xl border bg-card p-5">
                            <p className="text-sm font-semibold">
                                Rainfall (mm, last 14 days)
                            </p>
                            <MiniBarChart
                                labels={telemetry.series.dates}
                                values={telemetry.series.rainfallMm}
                                unit="mm"
                                tone="cyan"
                            />
                        </div>
                        <div className="space-y-3 rounded-2xl border bg-card p-5">
                            <p className="text-sm font-semibold">
                                Input applications (last 14 days)
                            </p>
                            <MiniBarChart
                                labels={telemetry.series.dates}
                                values={telemetry.series.inputQuantity}
                                tone="emerald"
                            />
                        </div>
                    </>
                )}
            </div>

            {/* Domain Advisory Calculator */}
            {calculators.aquaculture && (
                <div className="rounded-2xl border border-cyan-200 bg-cyan-50/40 p-5 dark:border-cyan-900 dark:bg-cyan-950/20">
                    <div className="flex flex-wrap items-center justify-between gap-2">
                        <p className="text-sm font-semibold text-cyan-900 dark:text-cyan-200">
                            Aquaculture feed &amp; biomass guide
                        </p>
                        <Badge variant="outline">
                            {calculators.aquaculture.feedingStatus.replace(
                                '_',
                                ' ',
                            )}
                        </Badge>
                    </div>
                    <div className="mt-3 grid grid-cols-2 gap-3 text-xs sm:grid-cols-4">
                        <div>
                            <span className="text-muted-foreground">
                                Est. biomass
                            </span>
                            <p className="font-semibold tabular-nums">
                                {calculators.aquaculture.estimatedBiomassKg} kg
                            </p>
                        </div>
                        <div>
                            <span className="text-muted-foreground">
                                Recommended / day
                            </span>
                            <p className="font-semibold tabular-nums">
                                {calculators.aquaculture.recommendedDailyFeedKg}{' '}
                                kg ({calculators.aquaculture.bodyWeightPercent}%
                                BW)
                            </p>
                        </div>
                        <div>
                            <span className="text-muted-foreground">
                                Pellet size
                            </span>
                            <p className="font-semibold">
                                {calculators.aquaculture.pelletSizeMm}
                            </p>
                        </div>
                        <div>
                            <span className="text-muted-foreground">
                                Meals / day
                            </span>
                            <p className="font-semibold tabular-nums">
                                {calculators.aquaculture.mealsPerDay}
                            </p>
                        </div>
                    </div>
                </div>
            )}

            {calculators.poultry && (
                <div className="rounded-2xl border border-amber-200 bg-amber-50/40 p-5 dark:border-amber-900 dark:bg-amber-950/20">
                    <div className="flex flex-wrap items-center justify-between gap-2">
                        <p className="text-sm font-semibold text-amber-900 dark:text-amber-200">
                            Poultry feed phase advisor
                        </p>
                        <Badge variant="outline">
                            {calculators.poultry.currentPhase}
                        </Badge>
                    </div>
                    <div className="mt-3 grid grid-cols-2 gap-3 text-xs sm:grid-cols-4">
                        <div>
                            <span className="text-muted-foreground">
                                Age / birds
                            </span>
                            <p className="font-semibold tabular-nums">
                                {calculators.poultry.ageDays}d ·{' '}
                                {calculators.poultry.currentStock.toLocaleString()}
                            </p>
                        </div>
                        <div>
                            <span className="text-muted-foreground">
                                Daily target
                            </span>
                            <p className="font-semibold tabular-nums">
                                {calculators.poultry.recommendedDailyFeedKg} kg
                                ({calculators.poultry.gramsPerBird}g/bird)
                            </p>
                        </div>
                        <div>
                            <span className="text-muted-foreground">
                                Actual avg / day
                            </span>
                            <p className="font-semibold tabular-nums">
                                {calculators.poultry.actualDailyFeedKg} kg
                            </p>
                        </div>
                        <div>
                            <span className="text-muted-foreground">
                                Next phase
                            </span>
                            <p className="font-semibold">
                                {calculators.poultry.nextPhase
                                    ? `${calculators.poultry.nextPhase} (${calculators.poultry.daysToNextPhase}d)`
                                    : 'Final phase'}
                            </p>
                        </div>
                    </div>
                </div>
            )}

            {calculators.crop && (
                <div className="space-y-3 rounded-2xl border border-emerald-200 bg-emerald-50/40 p-5 dark:border-emerald-900 dark:bg-emerald-950/20">
                    <p className="text-sm font-semibold text-emerald-900 dark:text-emerald-200">
                        Crop area economics ({calculators.crop.totalArea}{' '}
                        {calculators.crop.areaUnit})
                    </p>
                    <div className="grid grid-cols-2 gap-3 text-xs sm:grid-cols-3">
                        <div>
                            <span className="text-muted-foreground">
                                Yield / {calculators.crop.areaUnit}
                            </span>
                            <p className="font-semibold tabular-nums">
                                {calculators.crop.yieldPerArea ?? '—'}
                            </p>
                        </div>
                        <div>
                            <span className="text-muted-foreground">
                                Cost / {calculators.crop.areaUnit}
                            </span>
                            <p className="font-semibold">
                                <CurrencyDisplay
                                    amount={calculators.crop.costPerArea}
                                    currency={calculators.crop.currency}
                                />
                            </p>
                        </div>
                        <div>
                            <span className="text-muted-foreground">
                                Revenue / {calculators.crop.areaUnit}
                            </span>
                            <p className="font-semibold">
                                <CurrencyDisplay
                                    amount={calculators.crop.revenuePerArea}
                                    currency={calculators.crop.currency}
                                />
                            </p>
                        </div>
                    </div>
                </div>
            )}
        </div>
    );
}

export default CycleTelemetrySection;
