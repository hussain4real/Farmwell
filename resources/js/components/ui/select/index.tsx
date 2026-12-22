import { Check, ChevronDown, ChevronUp } from 'lucide-react';
import { Select as RadixSelect } from 'radix-ui';
import type { ComponentProps } from 'react';
import { cn } from '@/lib/utils';

export function Select(props: ComponentProps<typeof RadixSelect.Root>) {
    return <RadixSelect.Root data-slot="select" {...props} />;
}

export function SelectGroup(props: ComponentProps<typeof RadixSelect.Group>) {
    return <RadixSelect.Group data-slot="select-group" {...props} />;
}

export function SelectValue(props: ComponentProps<typeof RadixSelect.Value>) {
    return <RadixSelect.Value data-slot="select-value" {...props} />;
}

export function SelectItemText(
    props: ComponentProps<typeof RadixSelect.ItemText>,
) {
    return <RadixSelect.ItemText {...props} />;
}

export function SelectTrigger({
    className,
    size = 'default',
    children,
    ...rest
}: ComponentProps<typeof RadixSelect.Trigger> & { size?: 'sm' | 'default' }) {
    return (
        <RadixSelect.Trigger
            data-slot="select-trigger"
            data-size={size}
            className={cn(
                'flex w-fit items-center justify-between gap-2 rounded-md border border-input bg-transparent px-3 py-2 text-sm whitespace-nowrap shadow-xs outline-none transition-[color,box-shadow] focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50 disabled:cursor-not-allowed disabled:opacity-50 data-[placeholder]:text-muted-foreground data-[size=default]:h-9 data-[size=sm]:h-8 dark:bg-input/30',
                className,
            )}
            {...rest}
        >
            {children}
            <RadixSelect.Icon asChild>
                <ChevronDown className="size-4 opacity-50" />
            </RadixSelect.Icon>
        </RadixSelect.Trigger>
    );
}

export function SelectScrollUpButton({
    className,
    ...rest
}: ComponentProps<typeof RadixSelect.ScrollUpButton>) {
    return (
        <RadixSelect.ScrollUpButton
            data-slot="select-scroll-up-button"
            className={cn(
                'flex cursor-default items-center justify-center py-1',
                className,
            )}
            {...rest}
        >
            <ChevronUp className="size-4" />
        </RadixSelect.ScrollUpButton>
    );
}

export function SelectScrollDownButton({
    className,
    ...rest
}: ComponentProps<typeof RadixSelect.ScrollDownButton>) {
    return (
        <RadixSelect.ScrollDownButton
            data-slot="select-scroll-down-button"
            className={cn(
                'flex cursor-default items-center justify-center py-1',
                className,
            )}
            {...rest}
        >
            <ChevronDown className="size-4" />
        </RadixSelect.ScrollDownButton>
    );
}

export function SelectContent({
    className,
    children,
    position = 'popper',
    ...rest
}: ComponentProps<typeof RadixSelect.Content>) {
    return (
        <RadixSelect.Portal>
            <RadixSelect.Content
                data-slot="select-content"
                position={position}
                className={cn(
                    'relative z-50 max-h-96 min-w-[8rem] overflow-hidden rounded-md border bg-popover text-popover-foreground shadow-md',
                    position === 'popper' && 'translate-y-1',
                    className,
                )}
                {...rest}
            >
                <SelectScrollUpButton />
                <RadixSelect.Viewport
                    className={cn(
                        'p-1',
                        position === 'popper' &&
                            'h-[var(--radix-select-trigger-height)] w-full min-w-[var(--radix-select-trigger-width)]',
                    )}
                >
                    {children}
                </RadixSelect.Viewport>
                <SelectScrollDownButton />
            </RadixSelect.Content>
        </RadixSelect.Portal>
    );
}

export function SelectLabel({
    className,
    ...rest
}: ComponentProps<typeof RadixSelect.Label>) {
    return (
        <RadixSelect.Label
            data-slot="select-label"
            className={cn(
                'px-2 py-1.5 text-xs text-muted-foreground',
                className,
            )}
            {...rest}
        />
    );
}

export function SelectItem({
    className,
    children,
    ...rest
}: ComponentProps<typeof RadixSelect.Item>) {
    return (
        <RadixSelect.Item
            data-slot="select-item"
            className={cn(
                'relative flex w-full cursor-default items-center gap-2 rounded-sm py-1.5 pr-8 pl-2 text-sm outline-none select-none focus:bg-accent focus:text-accent-foreground data-[disabled]:pointer-events-none data-[disabled]:opacity-50',
                className,
            )}
            {...rest}
        >
            <span className="absolute right-2 flex size-3.5 items-center justify-center">
                <RadixSelect.ItemIndicator>
                    <Check className="size-4" />
                </RadixSelect.ItemIndicator>
            </span>
            <RadixSelect.ItemText>{children}</RadixSelect.ItemText>
        </RadixSelect.Item>
    );
}

export function SelectSeparator({
    className,
    ...rest
}: ComponentProps<typeof RadixSelect.Separator>) {
    return (
        <RadixSelect.Separator
            data-slot="select-separator"
            className={cn(
                'pointer-events-none -mx-1 my-1 h-px bg-border',
                className,
            )}
            {...rest}
        />
    );
}
