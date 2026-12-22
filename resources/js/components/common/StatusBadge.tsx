import { Badge } from '@/components/ui/badge';
import { cn } from '@/lib/utils';

export type StatusBadgeTone =
    | 'default'
    | 'secondary'
    | 'success'
    | 'warning'
    | 'danger'
    | 'destructive'
    | 'info'
    | 'outline';

export type StatusBadgeProps = {
    label: string;
    tone?: StatusBadgeTone;
    className?: string;
};

const toneClasses: Record<StatusBadgeTone, string> = {
    default: '',
    secondary: '',
    outline: '',
    destructive: '',
    danger: '',
    success:
        'border-emerald-500/30 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300',
    warning:
        'border-amber-500/30 bg-amber-500/10 text-amber-700 dark:text-amber-300',
    info: 'border-sky-500/30 bg-sky-500/10 text-sky-700 dark:text-sky-300',
};

export function StatusBadge({
    label,
    tone = 'secondary',
    className,
}: StatusBadgeProps) {
    const variant =
        tone === 'danger' || tone === 'destructive'
            ? 'destructive'
            : tone === 'default'
              ? 'default'
              : tone === 'secondary'
                ? 'secondary'
                : 'outline';

    return (
        <Badge variant={variant} className={cn(toneClasses[tone], className)}>
            {label}
        </Badge>
    );
}

export default StatusBadge;
