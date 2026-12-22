import type { LucideIcon } from 'lucide-react';
import { cn } from '@/lib/utils';

export type MetricCardTone = 'default' | 'emerald' | 'amber' | 'cyan' | 'rose';

export type MetricCardProps = {
    label: string;
    value: string | number;
    subtext?: string;
    icon?: LucideIcon;
    tone?: MetricCardTone;
    progress?: number | null;
    className?: string;
};

const iconToneClasses: Record<MetricCardTone, string> = {
    default: 'bg-muted text-muted-foreground',
    emerald:
        'bg-emerald-50 text-emerald-700 dark:bg-emerald-950/70 dark:text-emerald-300',
    amber: 'bg-amber-50 text-amber-700 dark:bg-amber-950/70 dark:text-amber-300',
    cyan: 'bg-cyan-50 text-cyan-700 dark:bg-cyan-950/70 dark:text-cyan-300',
    rose: 'bg-rose-50 text-rose-700 dark:bg-rose-950/70 dark:text-rose-300',
};

const barToneClasses: Record<MetricCardTone, string> = {
    default: 'bg-primary',
    emerald: 'bg-primary',
    amber: 'bg-amber-500',
    cyan: 'bg-cyan-600',
    rose: 'bg-rose-500',
};

export function MetricCard({
    label,
    value,
    subtext,
    icon: Icon,
    tone = 'default',
    progress = null,
    className,
}: MetricCardProps) {
    const clampedProgress =
        progress !== null ? Math.min(100, Math.max(0, progress)) : null;

    return (
        <div
            className={cn(
                'flex min-w-0 flex-col rounded-xl border bg-card p-4 shadow-xs transition-shadow hover:shadow-sm',
                className,
            )}
        >
            <div className="flex min-h-8 items-start justify-between gap-3">
                <span className="text-xs font-medium text-muted-foreground">
                    {label}
                </span>
                {Icon && (
                    <span
                        className={cn(
                            'flex size-8 shrink-0 items-center justify-center rounded-lg',
                            iconToneClasses[tone],
                        )}
                    >
                        <Icon className="size-4" />
                    </span>
                )}
            </div>
            <div className="mt-3">
                <p className="text-lg font-semibold tracking-tight tabular-nums sm:text-xl">
                    {value}
                </p>
                {subtext && (
                    <p className="mt-1 text-xs text-muted-foreground">
                        {subtext}
                    </p>
                )}
            </div>
            {clampedProgress !== null && (
                <div className="mt-auto pt-3">
                    <div className="h-1.5 w-full overflow-hidden rounded-full bg-muted">
                        <div
                            className={cn(
                                'h-full rounded-full transition-all',
                                barToneClasses[tone],
                            )}
                            style={{ width: `${clampedProgress}%` }}
                        />
                    </div>
                </div>
            )}
        </div>
    );
}

export default MetricCard;
