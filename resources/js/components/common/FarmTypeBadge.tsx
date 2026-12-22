import { Bird, Fish, Layers, Sprout, Tractor } from 'lucide-react';
import { cn } from '@/lib/utils';

export type FarmTypeBadgeProps = {
    farmType: string;
    label?: string;
    className?: string;
};

export function FarmTypeBadge({
    farmType,
    label,
    className,
}: FarmTypeBadgeProps) {
    let Icon = Tractor;
    let text = label ?? 'Farm';
    let classes = 'bg-secondary text-secondary-foreground border-border';

    switch (farmType) {
        case 'poultry':
            Icon = Bird;
            text = label ?? 'Poultry';
            classes =
                'bg-amber-50 text-amber-800 border-amber-200/80 dark:bg-amber-950/60 dark:text-amber-300 dark:border-amber-800/50';
            break;
        case 'aquaculture':
            Icon = Fish;
            text = label ?? 'Aquaculture';
            classes =
                'bg-cyan-50 text-cyan-800 border-cyan-200/80 dark:bg-cyan-950/60 dark:text-cyan-300 dark:border-cyan-800/50';
            break;
        case 'crop':
        case 'plantation':
            Icon = Sprout;
            text = label ?? 'Crop';
            classes =
                'bg-emerald-50 text-emerald-800 border-emerald-200/80 dark:bg-emerald-950/60 dark:text-emerald-300 dark:border-emerald-800/50';
            break;
        case 'mixed':
            Icon = Layers;
            text = label ?? 'Mixed';
            classes =
                'bg-lime-50 text-lime-800 border-lime-200/80 dark:bg-lime-950/60 dark:text-lime-300 dark:border-lime-800/50';
            break;
    }

    return (
        <span
            className={cn(
                'inline-flex items-center gap-1.5 rounded-full border px-2.5 py-0.5 text-xs font-medium',
                classes,
                className,
            )}
        >
            <Icon className="size-3.5 shrink-0" />
            <span>{text}</span>
        </span>
    );
}

export default FarmTypeBadge;
