import { ChevronDown } from 'lucide-react';
import type { ReactNode } from 'react';
import {
    Collapsible,
    CollapsibleContent,
    CollapsibleTrigger,
} from '@/components/ui/collapsible';
import { cn } from '@/lib/utils';

type CollapsibleSectionProps = {
    id?: string;
    sectionKey: string;
    title: ReactNode;
    description?: ReactNode;
    icon?: ReactNode;
    badge?: ReactNode;
    collapsedSummary?: ReactNode;
    headerActions?: ReactNode;
    open: boolean;
    onOpenChange: (open: boolean) => void;
    ariaLabel?: string;
    testId?: string;
    className?: string;
    contentClassName?: string;
    children: ReactNode;
};

export function CollapsibleSection({
    id,
    sectionKey,
    title,
    description,
    icon,
    badge,
    collapsedSummary,
    headerActions,
    open,
    onOpenChange,
    ariaLabel,
    testId,
    className,
    contentClassName,
    children,
}: CollapsibleSectionProps) {
    const subtitle = !open && collapsedSummary ? collapsedSummary : description;

    return (
        <Collapsible open={open} onOpenChange={onOpenChange} asChild>
            <section
                id={id}
                data-testid={testId}
                aria-label={ariaLabel}
                className={cn(
                    'rounded-xl border bg-card p-5 shadow-xs',
                    className,
                )}
            >
                <div className="flex flex-wrap items-start justify-between gap-3">
                    <CollapsibleTrigger asChild>
                        <button
                            type="button"
                            data-testid={`toggle-section-${sectionKey}`}
                            aria-expanded={open}
                            className="group flex min-w-0 flex-1 items-start gap-2 rounded-md text-left outline-none focus-visible:ring-2 focus-visible:ring-ring/50"
                        >
                            <ChevronDown
                                className={cn(
                                    'mt-0.5 size-4 shrink-0 text-muted-foreground transition-transform duration-150',
                                    !open && '-rotate-90',
                                )}
                                aria-hidden="true"
                            />
                            <div className="min-w-0 space-y-1">
                                <div className="flex flex-wrap items-center gap-2">
                                    {icon}
                                    <h2 className="text-base font-semibold tracking-tight">
                                        {title}
                                    </h2>
                                    {badge}
                                </div>
                                {subtitle ? (
                                    <p className="text-xs text-muted-foreground">
                                        {subtitle}
                                    </p>
                                ) : null}
                            </div>
                        </button>
                    </CollapsibleTrigger>

                    {headerActions ? (
                        <div className="flex flex-wrap items-center gap-2">
                            {headerActions}
                        </div>
                    ) : null}
                </div>

                <CollapsibleContent className={cn('mt-4', contentClassName)}>
                    {children}
                </CollapsibleContent>
            </section>
        </Collapsible>
    );
}
