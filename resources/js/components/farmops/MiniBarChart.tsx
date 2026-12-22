import { cn } from '@/lib/utils';

export type MiniBarChartProps = {
    labels: string[];
    values: number[];
    unit?: string;
    tone?: 'emerald' | 'amber' | 'cyan' | 'rose';
    height?: number;
};

const fillToneClasses: Record<
    NonNullable<MiniBarChartProps['tone']>,
    string
> = {
    emerald: 'fill-primary/85 hover:fill-primary',
    amber: 'fill-amber-500/85 hover:fill-amber-500',
    cyan: 'fill-cyan-600/85 hover:fill-cyan-600',
    rose: 'fill-rose-500/85 hover:fill-rose-500',
};

export function MiniBarChart({
    labels,
    values,
    unit = '',
    tone = 'emerald',
    height = 112,
}: MiniBarChartProps) {
    if (values.length === 0) {
        return (
            <div className="flex h-24 items-center justify-center text-xs text-muted-foreground">
                No logged trend data yet.
            </div>
        );
    }

    const maxVal = Math.max(1, ...values);
    const width = Math.max(120, values.length * 24);
    const fillClass = fillToneClasses[tone];

    return (
        <div className="w-full space-y-1.5">
            <svg
                viewBox={`0 0 ${width} ${height}`}
                className="w-full overflow-visible"
                style={{ height: `${height}px` }}
                role="img"
                aria-label="Trend bar chart"
            >
                {values.map((val, idx) => {
                    const barHeight = Math.max(
                        4,
                        (val / maxVal) * (height - 10),
                    );
                    const y = height - barHeight;
                    const label = labels[idx] ?? '';

                    return (
                        <rect
                            key={`${label}-${idx}`}
                            x={idx * 24 + 4}
                            y={y}
                            width="16"
                            height={barHeight}
                            rx="3"
                            className={cn('transition-all', fillClass)}
                        >
                            <title>
                                {label}: {val}
                                {unit ? ` ${unit}` : ''}
                            </title>
                        </rect>
                    );
                })}
            </svg>
            <div className="flex items-center justify-between text-[10px] text-muted-foreground tabular-nums">
                <span>{labels[0]}</span>
                {labels.length > 1 && <span>{labels[labels.length - 1]}</span>}
            </div>
        </div>
    );
}

export default MiniBarChart;
