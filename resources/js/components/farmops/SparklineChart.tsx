import { cn } from '@/lib/utils';

export type SparklineChartProps = {
    values: Array<number | null>;
    tone?: 'emerald' | 'cyan' | 'amber';
    height?: number;
};

const strokeToneClasses: Record<
    NonNullable<SparklineChartProps['tone']>,
    string
> = {
    cyan: 'stroke-cyan-600 dark:stroke-cyan-400',
    amber: 'stroke-amber-500',
    emerald: 'stroke-emerald-600 dark:stroke-emerald-400',
};

export function SparklineChart({
    values,
    tone = 'cyan',
    height = 48,
}: SparklineChartProps) {
    const cleanPoints = values
        .map((v, i) => ({ v, i }))
        .filter((item): item is { v: number; i: number } => item.v !== null);

    if (cleanPoints.length < 2) {
        return (
            <p className="text-xs text-muted-foreground">
                Record at least 2 readings to plot trend.
            </p>
        );
    }

    const min = Math.min(...cleanPoints.map((p) => p.v));
    const max = Math.max(...cleanPoints.map((p) => p.v));
    const span = max - min || 1;
    const width = 160;
    const h = height - 8;

    const pathD = cleanPoints
        .map((p, idx) => {
            const x = (idx / (cleanPoints.length - 1)) * width;
            const y = h - ((p.v - min) / span) * (h - 6) + 4;

            return `${idx === 0 ? 'M' : 'L'} ${x.toFixed(1)} ${y.toFixed(1)}`;
        })
        .join(' ');

    return (
        <div className="w-full">
            <svg
                viewBox={`0 0 ${width} ${height}`}
                className="w-full overflow-visible"
                style={{ height: `${height}px` }}
                role="img"
                aria-label="Sparkline trend"
            >
                <path
                    d={pathD}
                    fill="none"
                    strokeWidth="2.25"
                    strokeLinecap="round"
                    strokeLinejoin="round"
                    className={cn(strokeToneClasses[tone])}
                />
            </svg>
        </div>
    );
}

export default SparklineChart;
