import { Tooltip as RadixTooltip } from 'radix-ui';
import type { ComponentProps } from 'react';
import { cn } from '@/lib/utils';

export function TooltipProvider({
    delayDuration = 0,
    ...rest
}: ComponentProps<typeof RadixTooltip.Provider>) {
    return (
        <RadixTooltip.Provider
            data-slot="tooltip-provider"
            delayDuration={delayDuration}
            {...rest}
        />
    );
}

export function Tooltip(props: ComponentProps<typeof RadixTooltip.Root>) {
    return (
        <TooltipProvider>
            <RadixTooltip.Root data-slot="tooltip" {...props} />
        </TooltipProvider>
    );
}

export function TooltipTrigger(
    props: ComponentProps<typeof RadixTooltip.Trigger>,
) {
    return <RadixTooltip.Trigger data-slot="tooltip-trigger" {...props} />;
}

export function TooltipContent({
    className,
    sideOffset = 4,
    children,
    ...rest
}: ComponentProps<typeof RadixTooltip.Content>) {
    return (
        <RadixTooltip.Portal>
            <RadixTooltip.Content
                data-slot="tooltip-content"
                sideOffset={sideOffset}
                className={cn(
                    'z-50 w-fit rounded-md bg-foreground px-3 py-1.5 text-xs text-balance text-background shadow-sm',
                    className,
                )}
                {...rest}
            >
                {children}
                <RadixTooltip.Arrow className="z-50 size-2.5 translate-y-[calc(-50%_-_2px)] rotate-45 rounded-[2px] bg-foreground fill-foreground" />
            </RadixTooltip.Content>
        </RadixTooltip.Portal>
    );
}
