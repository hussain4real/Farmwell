import type { LucideIcon } from 'lucide-react';
import type { ReactNode } from 'react';

export type EmptyStateProps = {
    title: string;
    description: string;
    icon?: LucideIcon;
    action?: ReactNode;
    children?: ReactNode;
};

export function EmptyState({
    title,
    description,
    icon: Icon,
    action,
    children,
}: EmptyStateProps) {
    const slotContent = action ?? children;

    return (
        <div className="flex flex-col items-center justify-center rounded-2xl border border-dashed border-border bg-card/60 px-6 py-12 text-center">
            {Icon && (
                <div className="mb-4 flex size-12 items-center justify-center rounded-full bg-accent text-accent-foreground">
                    <Icon className="size-6" />
                </div>
            )}
            <h3 className="text-base font-semibold tracking-tight">{title}</h3>
            <p className="mt-1.5 max-w-md text-sm text-muted-foreground">
                {description}
            </p>
            {slotContent && (
                <div className="mt-5 flex flex-wrap justify-center gap-2">
                    {slotContent}
                </div>
            )}
        </div>
    );
}

export default EmptyState;
