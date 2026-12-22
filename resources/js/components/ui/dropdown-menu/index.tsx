import { Check, ChevronRight, Circle } from 'lucide-react';
import { DropdownMenu as RadixMenu } from 'radix-ui';
import type { ComponentProps } from 'react';
import { cn } from '@/lib/utils';

export function DropdownMenu(
    props: ComponentProps<typeof RadixMenu.Root>,
) {
    return <RadixMenu.Root data-slot="dropdown-menu" {...props} />;
}

export function DropdownMenuPortal(
    props: ComponentProps<typeof RadixMenu.Portal>,
) {
    return <RadixMenu.Portal data-slot="dropdown-menu-portal" {...props} />;
}

export function DropdownMenuTrigger(
    props: ComponentProps<typeof RadixMenu.Trigger>,
) {
    return <RadixMenu.Trigger data-slot="dropdown-menu-trigger" {...props} />;
}

export function DropdownMenuGroup(
    props: ComponentProps<typeof RadixMenu.Group>,
) {
    return <RadixMenu.Group data-slot="dropdown-menu-group" {...props} />;
}

export function DropdownMenuSub(props: ComponentProps<typeof RadixMenu.Sub>) {
    return <RadixMenu.Sub data-slot="dropdown-menu-sub" {...props} />;
}

export function DropdownMenuRadioGroup(
    props: ComponentProps<typeof RadixMenu.RadioGroup>,
) {
    return (
        <RadixMenu.RadioGroup
            data-slot="dropdown-menu-radio-group"
            {...props}
        />
    );
}

export function DropdownMenuContent({
    className,
    sideOffset = 4,
    ...rest
}: ComponentProps<typeof RadixMenu.Content>) {
    return (
        <RadixMenu.Portal>
            <RadixMenu.Content
                data-slot="dropdown-menu-content"
                sideOffset={sideOffset}
                className={cn(
                    'z-50 min-w-[8rem] overflow-hidden rounded-md border bg-popover p-1 text-popover-foreground shadow-md',
                    className,
                )}
                {...rest}
            />
        </RadixMenu.Portal>
    );
}

export function DropdownMenuItem({
    className,
    inset,
    variant = 'default',
    ...rest
}: ComponentProps<typeof RadixMenu.Item> & {
    inset?: boolean;
    variant?: 'default' | 'destructive';
}) {
    return (
        <RadixMenu.Item
            data-slot="dropdown-menu-item"
            data-inset={inset}
            data-variant={variant}
            className={cn(
                'relative flex cursor-default items-center gap-2 rounded-sm px-2 py-1.5 text-sm outline-none select-none focus:bg-accent focus:text-accent-foreground data-[disabled]:pointer-events-none data-[disabled]:opacity-50 data-[inset]:pl-8 data-[variant=destructive]:text-destructive [&_svg]:pointer-events-none [&_svg]:shrink-0 [&_svg:not([class*="size-"])]:size-4',
                className,
            )}
            {...rest}
        />
    );
}

export function DropdownMenuCheckboxItem({
    className,
    children,
    ...rest
}: ComponentProps<typeof RadixMenu.CheckboxItem>) {
    return (
        <RadixMenu.CheckboxItem
            data-slot="dropdown-menu-checkbox-item"
            className={cn(
                'relative flex cursor-default items-center gap-2 rounded-sm py-1.5 pr-2 pl-8 text-sm outline-none select-none focus:bg-accent focus:text-accent-foreground data-[disabled]:pointer-events-none data-[disabled]:opacity-50',
                className,
            )}
            {...rest}
        >
            <span className="pointer-events-none absolute left-2 flex size-3.5 items-center justify-center">
                <RadixMenu.ItemIndicator>
                    <Check className="size-4" />
                </RadixMenu.ItemIndicator>
            </span>
            {children}
        </RadixMenu.CheckboxItem>
    );
}

export function DropdownMenuRadioItem({
    className,
    children,
    ...rest
}: ComponentProps<typeof RadixMenu.RadioItem>) {
    return (
        <RadixMenu.RadioItem
            data-slot="dropdown-menu-radio-item"
            className={cn(
                'relative flex cursor-default items-center gap-2 rounded-sm py-1.5 pr-2 pl-8 text-sm outline-none select-none focus:bg-accent focus:text-accent-foreground data-[disabled]:pointer-events-none data-[disabled]:opacity-50',
                className,
            )}
            {...rest}
        >
            <span className="pointer-events-none absolute left-2 flex size-3.5 items-center justify-center">
                <RadixMenu.ItemIndicator>
                    <Circle className="size-2 fill-current" />
                </RadixMenu.ItemIndicator>
            </span>
            {children}
        </RadixMenu.RadioItem>
    );
}

export function DropdownMenuLabel({
    className,
    inset,
    ...rest
}: ComponentProps<typeof RadixMenu.Label> & { inset?: boolean }) {
    return (
        <RadixMenu.Label
            data-slot="dropdown-menu-label"
            data-inset={inset}
            className={cn(
                'px-2 py-1.5 text-sm font-medium data-[inset]:pl-8',
                className,
            )}
            {...rest}
        />
    );
}

export function DropdownMenuSeparator({
    className,
    ...rest
}: ComponentProps<typeof RadixMenu.Separator>) {
    return (
        <RadixMenu.Separator
            data-slot="dropdown-menu-separator"
            className={cn('-mx-1 my-1 h-px bg-border', className)}
            {...rest}
        />
    );
}

export function DropdownMenuShortcut({
    className,
    ...rest
}: ComponentProps<'span'>) {
    return (
        <span
            data-slot="dropdown-menu-shortcut"
            className={cn(
                'ml-auto text-xs tracking-widest text-muted-foreground',
                className,
            )}
            {...rest}
        />
    );
}

export function DropdownMenuSubTrigger({
    className,
    inset,
    children,
    ...rest
}: ComponentProps<typeof RadixMenu.SubTrigger> & { inset?: boolean }) {
    return (
        <RadixMenu.SubTrigger
            data-slot="dropdown-menu-sub-trigger"
            data-inset={inset}
            className={cn(
                'flex cursor-default items-center gap-2 rounded-sm px-2 py-1.5 text-sm outline-none select-none focus:bg-accent focus:text-accent-foreground data-[inset]:pl-8 data-[state=open]:bg-accent',
                className,
            )}
            {...rest}
        >
            {children}
            <ChevronRight className="ml-auto size-4" />
        </RadixMenu.SubTrigger>
    );
}

export function DropdownMenuSubContent({
    className,
    ...rest
}: ComponentProps<typeof RadixMenu.SubContent>) {
    return (
        <RadixMenu.SubContent
            data-slot="dropdown-menu-sub-content"
            className={cn(
                'z-50 min-w-[8rem] overflow-hidden rounded-md border bg-popover p-1 text-popover-foreground shadow-lg',
                className,
            )}
            {...rest}
        />
    );
}
