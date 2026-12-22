import { useMemo, useState } from 'react';
import { Button } from '@/components/ui/button';
import {
    formatTokenCount,
    formatUsdFromMicrodollars,
} from '@/lib/aiUsageFormat';

export type AiDailyUsagePoint = {
    date: string;
    label: string;
    costMicrodollars: number;
    inputCostMicrodollars: number;
    outputCostMicrodollars: number;
    cacheCostMicrodollars: number;
    calls: number;
    failedCalls: number;
    inputTokens: number;
    outputTokens: number;
    cacheReadTokens: number;
    totalTokens: number;
};

export type AiDailyUsageChartProps = {
    days: AiDailyUsagePoint[];
};

const chartHeight = 168;
const plotTop = 10;
const plotBottom = 148;
const plotHeight = plotBottom - plotTop;

export function AiDailyUsageChart({ days }: AiDailyUsageChartProps) {
    const [metric, setMetric] = useState<'cost' | 'tokens' | 'calls'>('cost');
    const [activeIndex, setActiveIndex] = useState<number | null>(null);

    const hasActivity = useMemo(
        () =>
            days.some(
                (day) =>
                    day.calls > 0 ||
                    day.totalTokens > 0 ||
                    day.costMicrodollars > 0,
            ),
        [days],
    );

    const maxMetricValue = useMemo(() => {
        const peak = Math.max(
            0,
            ...days.map((day) => {
                if (metric === 'cost') {
                    return day.costMicrodollars;
                }

                if (metric === 'tokens') {
                    return day.totalTokens;
                }

                return day.calls;
            }),
        );

        return Math.max(1, peak);
    }, [days, metric]);

    const highlightedDay = useMemo<AiDailyUsagePoint | null>(() => {
        if (days.length === 0) {
            return null;
        }

        if (
            activeIndex !== null &&
            activeIndex >= 0 &&
            activeIndex < days.length
        ) {
            return days[activeIndex];
        }

        const lastNonZero = [...days]
            .reverse()
            .find((day) => day.calls > 0 || day.costMicrodollars > 0);

        return lastNonZero ?? days[days.length - 1];
    }, [activeIndex, days]);

    const chartWidth = Math.max(420, days.length * 22);
    const slotWidth = days.length > 0 ? chartWidth / days.length : 22;
    const barWidth = Math.max(5, Math.min(20, slotWidth * 0.64));

    const barX = (index: number): number =>
        index * slotWidth + (slotWidth - barWidth) / 2;

    const scaledHeight = (value: number): number => {
        if (value <= 0) {
            return 0;
        }

        return Math.max(2, (value / maxMetricValue) * plotHeight);
    };

    const yTicks = [maxMetricValue, Math.round(maxMetricValue / 2), 0];

    const formatYTick = (value: number): string => {
        if (metric === 'cost') {
            return formatUsdFromMicrodollars(value, { compact: true });
        }

        if (metric === 'tokens') {
            return formatTokenCount(value);
        }

        return String(value);
    };

    const xTickIndices = useMemo(() => {
        const count = days.length;

        if (count === 0) {
            return [];
        }

        if (count <= 7) {
            return days.map((_, idx) => idx);
        }

        const mid = Math.floor((count - 1) / 2);

        return [0, mid, count - 1];
    }, [days]);

    return (
        <div className="space-y-4">
            <div className="flex flex-wrap items-center justify-between gap-3">
                <div className="flex flex-wrap items-center gap-3">
                    <span className="inline-flex items-center gap-1.5 text-xs text-muted-foreground">
                        <span className="size-2.5 rounded-xs bg-emerald-500" />
                        {metric === 'cost'
                            ? 'Input / Cache'
                            : metric === 'tokens'
                              ? 'Input tokens'
                              : 'Succeeded'}
                    </span>
                    <span className="inline-flex items-center gap-1.5 text-xs text-muted-foreground">
                        <span
                            className={`size-2.5 rounded-xs ${
                                metric === 'calls'
                                    ? 'bg-rose-500'
                                    : 'bg-cyan-500'
                            }`}
                        />
                        {metric === 'cost'
                            ? 'Output'
                            : metric === 'tokens'
                              ? 'Output tokens'
                              : 'Failed'}
                    </span>
                </div>

                <div
                    className="inline-flex rounded-lg border bg-muted/40 p-0.5"
                    role="group"
                    aria-label="Chart metric"
                >
                    {(
                        [
                            { id: 'cost', label: 'Cost (USD)' },
                            { id: 'tokens', label: 'Tokens' },
                            { id: 'calls', label: 'Agent Calls' },
                        ] as const
                    ).map((item) => (
                        <Button
                            key={item.id}
                            type="button"
                            size="sm"
                            variant={metric === item.id ? 'default' : 'ghost'}
                            className="h-7 px-2.5 text-xs"
                            aria-pressed={metric === item.id}
                            onClick={() => setMetric(item.id)}
                        >
                            {item.label}
                        </Button>
                    ))}
                </div>
            </div>

            {highlightedDay && hasActivity && (
                <div className="flex flex-wrap items-center justify-between gap-2 rounded-lg border bg-muted/30 px-3 py-2 text-xs tabular-nums">
                    <span className="font-medium text-foreground">
                        {highlightedDay.label}{' '}
                        <span className="ml-1 font-normal text-muted-foreground">
                            ({highlightedDay.date})
                        </span>
                    </span>
                    <div className="flex flex-wrap items-center gap-4 text-muted-foreground">
                        <span>
                            Cost:{' '}
                            <strong className="text-foreground">
                                {formatUsdFromMicrodollars(
                                    highlightedDay.costMicrodollars,
                                )}
                            </strong>
                        </span>
                        <span>
                            Calls:{' '}
                            <strong className="text-foreground">
                                {highlightedDay.calls}
                            </strong>
                            {highlightedDay.failedCalls > 0 && (
                                <span className="ml-1 text-rose-600 dark:text-rose-400">
                                    ({highlightedDay.failedCalls} failed)
                                </span>
                            )}
                        </span>
                        <span>
                            In:{' '}
                            <strong className="text-foreground">
                                {formatTokenCount(highlightedDay.inputTokens)}
                            </strong>
                        </span>
                        <span>
                            Out:{' '}
                            <strong className="text-foreground">
                                {formatTokenCount(highlightedDay.outputTokens)}
                            </strong>
                        </span>
                    </div>
                </div>
            )}

            {!hasActivity ? (
                <div className="flex h-44 items-center justify-center rounded-xl border border-dashed text-sm text-muted-foreground">
                    No AI calls recorded in this date window yet.
                </div>
            ) : (
                <div className="grid grid-cols-[auto_1fr] items-end gap-2">
                    <div className="flex h-[168px] flex-col justify-between pb-5 text-right text-[11px] text-muted-foreground tabular-nums">
                        {yTicks.map((tick, idx) => (
                            <span key={idx}>{formatYTick(tick)}</span>
                        ))}
                    </div>

                    <div className="min-w-0 space-y-1 overflow-x-auto">
                        <svg
                            viewBox={`0 0 ${chartWidth} ${chartHeight}`}
                            className="h-[168px] w-full min-w-[420px]"
                            role="img"
                            aria-label="Daily AI usage chart"
                        >
                            {[
                                plotTop,
                                plotTop + plotHeight / 2,
                                plotBottom,
                            ].map((y) => (
                                <line
                                    key={y}
                                    x1={0}
                                    y1={y}
                                    x2={chartWidth}
                                    y2={y}
                                    stroke="currentColor"
                                    className="text-border/70"
                                    strokeDasharray="3 3"
                                />
                            ))}

                            {days.map((day, index) => {
                                const dimmed =
                                    activeIndex !== null &&
                                    activeIndex !== index;
                                const opacityClass = dimmed
                                    ? 'opacity-50'
                                    : 'opacity-95';

                                return (
                                    <g
                                        key={day.date}
                                        tabIndex={0}
                                        className="cursor-pointer outline-none"
                                        onMouseEnter={() =>
                                            setActiveIndex(index)
                                        }
                                        onFocus={() => setActiveIndex(index)}
                                        onMouseLeave={() =>
                                            setActiveIndex(null)
                                        }
                                    >
                                        <rect
                                            x={index * slotWidth}
                                            y={plotTop}
                                            width={slotWidth}
                                            height={plotHeight}
                                            className="fill-transparent"
                                        />

                                        {metric === 'cost' && (
                                            <>
                                                {day.inputCostMicrodollars +
                                                    day.cacheCostMicrodollars >
                                                    0 && (
                                                    <rect
                                                        x={barX(index)}
                                                        y={
                                                            plotBottom -
                                                            scaledHeight(
                                                                day.inputCostMicrodollars +
                                                                    day.cacheCostMicrodollars,
                                                            ) -
                                                            scaledHeight(
                                                                day.outputCostMicrodollars,
                                                            )
                                                        }
                                                        width={barWidth}
                                                        height={scaledHeight(
                                                            day.inputCostMicrodollars +
                                                                day.cacheCostMicrodollars,
                                                        )}
                                                        rx={2}
                                                        className={`fill-emerald-500/90 transition-opacity hover:opacity-100 ${opacityClass}`}
                                                    />
                                                )}
                                                {day.outputCostMicrodollars >
                                                    0 && (
                                                    <rect
                                                        x={barX(index)}
                                                        y={
                                                            plotBottom -
                                                            scaledHeight(
                                                                day.outputCostMicrodollars,
                                                            )
                                                        }
                                                        width={barWidth}
                                                        height={scaledHeight(
                                                            day.outputCostMicrodollars,
                                                        )}
                                                        rx={2}
                                                        className={`fill-cyan-500/90 transition-opacity hover:opacity-100 ${opacityClass}`}
                                                    />
                                                )}
                                            </>
                                        )}

                                        {metric === 'tokens' && (
                                            <>
                                                {day.inputTokens > 0 && (
                                                    <rect
                                                        x={barX(index)}
                                                        y={
                                                            plotBottom -
                                                            scaledHeight(
                                                                day.inputTokens,
                                                            ) -
                                                            scaledHeight(
                                                                day.outputTokens,
                                                            )
                                                        }
                                                        width={barWidth}
                                                        height={scaledHeight(
                                                            day.inputTokens,
                                                        )}
                                                        rx={2}
                                                        className={`fill-emerald-500/90 transition-opacity ${opacityClass}`}
                                                    />
                                                )}
                                                {day.outputTokens > 0 && (
                                                    <rect
                                                        x={barX(index)}
                                                        y={
                                                            plotBottom -
                                                            scaledHeight(
                                                                day.outputTokens,
                                                            )
                                                        }
                                                        width={barWidth}
                                                        height={scaledHeight(
                                                            day.outputTokens,
                                                        )}
                                                        rx={2}
                                                        className={`fill-cyan-500/90 transition-opacity ${opacityClass}`}
                                                    />
                                                )}
                                            </>
                                        )}

                                        {metric === 'calls' && (
                                            <>
                                                {day.calls - day.failedCalls >
                                                    0 && (
                                                    <rect
                                                        x={barX(index)}
                                                        y={
                                                            plotBottom -
                                                            scaledHeight(
                                                                day.calls -
                                                                    day.failedCalls,
                                                            ) -
                                                            scaledHeight(
                                                                day.failedCalls,
                                                            )
                                                        }
                                                        width={barWidth}
                                                        height={scaledHeight(
                                                            day.calls -
                                                                day.failedCalls,
                                                        )}
                                                        rx={2}
                                                        className={`fill-emerald-500/90 transition-opacity ${opacityClass}`}
                                                    />
                                                )}
                                                {day.failedCalls > 0 && (
                                                    <rect
                                                        x={barX(index)}
                                                        y={
                                                            plotBottom -
                                                            scaledHeight(
                                                                day.failedCalls,
                                                            )
                                                        }
                                                        width={barWidth}
                                                        height={scaledHeight(
                                                            day.failedCalls,
                                                        )}
                                                        rx={2}
                                                        className={`fill-rose-500/90 transition-opacity ${opacityClass}`}
                                                    />
                                                )}
                                            </>
                                        )}

                                        <title>
                                            {`${day.date} · ${day.calls} calls · ${formatUsdFromMicrodollars(day.costMicrodollars)} · ${formatTokenCount(day.totalTokens)} tokens`}
                                        </title>
                                    </g>
                                );
                            })}
                        </svg>

                        <div className="flex items-center justify-between text-[11px] text-muted-foreground tabular-nums">
                            {xTickIndices.map((idx) => (
                                <span key={idx}>{days[idx]?.label}</span>
                            ))}
                        </div>
                    </div>
                </div>
            )}
        </div>
    );
}

export default AiDailyUsageChart;
