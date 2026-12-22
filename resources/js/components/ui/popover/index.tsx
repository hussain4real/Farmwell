import { Popover as RadixPopover } from 'radix-ui';
import type { ComponentProps } from 'react';
import { cn } from '@/lib/utils';

export function Popover(props: ComponentProps<typeof RadixPopover.Root>) {
    return <RadixPopover.Root data-slot="popover" {...props} />;
}

export function PopoverTrigger(
    props: ComponentProps<typeof RadixPopover.Trigger>,
) {
    return <RadixPopover.Trigger data-slot="popover-trigger" {...props} />;
}

export function PopoverAnchor(
    props: ComponentProps<typeof RadixPopover.Anchor>,
) {
    return <RadixPopover.Anchor data-slot="popover-anchor" {...props} />;
}

export function PopoverContent({
    className,
    align = 'center',
    sideOffset = 4,
    ...rest
}: ComponentProps<typeof RadixPopover.Content>) {
    return (
        <RadixPopover.Portal>
            <RadixPopover.Content
                data-slot="popover-content"
                align={align}
                sideOffset={sideOffset}
                className={cn(
                    'z-50 w-72 rounded-md border bg-popover p-4 text-popover-foreground shadow-md outline-none',
                    className,
                )}
                {...rest}
            />
        </RadixPopover.Portal>
    );
}
