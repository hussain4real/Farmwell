import { cn } from '@/lib/utils';

export type MiniBarChartProps = {
    labels: string[];
    values: number[];
    unit?: string;
    tone?: 'emerald' | 'amber' | 'cyan' | 'rose' | 'default';
    height?: number;
};

const barToneClasses: Record<NonNullable<MiniBarChartProps['tone']>, string> = {
    default: 'bg-primary',
    emerald: 'bg-emerald-600 dark:bg-emerald-400',
    amber: 'bg-amber-500 dark:bg-amber-400',
    cyan: 'bg-cyan-600 dark:bg-cyan-400',
    rose: 'bg-rose-500 dark:bg-rose-400',
};

export function MiniBarChart({
    labels,
    values,
    unit = '',
    tone = 'emerald',
    height = 88,
}: MiniBarChartProps) {
    const max = Math.max(...values, 0);

    return (
        <div
            className="flex items-end gap-1.5"
            style={{ height }}
            role="img"
            aria-label={`Bar chart showing ${values.length} entries${unit ? ` in ${unit}` : ''}`}
        >
            {values.map((value, index) => {
                const pct =
                    max > 0
                        ? Math.max(value > 0 ? 6 : 2, (value / max) * 100)
                        : 2;
                const label = labels[index] ?? `#${index + 1}`;
                const title = `${label}: ${value.toLocaleString()}${unit ? ` ${unit}` : ''}`;

                return (
                    <div
                        key={`${label}-${index}`}
                        className="flex h-full min-w-0 flex-1 flex-col items-center justify-end"
                        title={title}
                    >
                        <div
                            className={cn(
                                'w-full rounded-t-sm transition-all',
                                value > 0
                                    ? barToneClasses[tone]
                                    : 'bg-muted-foreground/20',
                            )}
                            style={{ height: `${pct}%` }}
                        />
                    </div>
                );
            })}
        </div>
    );
}

export default MiniBarChart;
