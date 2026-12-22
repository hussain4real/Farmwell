import { cva } from 'class-variance-authority';
import { ChevronDown } from 'lucide-react';
import { NavigationMenu as RadixNav } from 'radix-ui';
import type { ComponentProps } from 'react';
import { cn } from '@/lib/utils';

export const navigationMenuTriggerStyle = cva(
    'group inline-flex h-9 w-max items-center justify-center rounded-md bg-background px-4 py-2 text-sm font-medium outline-none transition-[color,box-shadow] hover:bg-accent hover:text-accent-foreground focus:bg-accent focus:text-accent-foreground focus-visible:ring-[3px] focus-visible:ring-ring/50 disabled:pointer-events-none disabled:opacity-50 data-[state=open]:bg-accent/50',
);

export function NavigationMenu({
    className,
    children,
    viewport = true,
    ...rest
}: ComponentProps<typeof RadixNav.Root> & { viewport?: boolean }) {
    return (
        <RadixNav.Root
            data-slot="navigation-menu"
            data-viewport={viewport}
            className={cn(
                'relative flex max-w-max flex-1 items-center justify-center',
                className,
            )}
            {...rest}
        >
            {children}
            {viewport && <NavigationMenuViewport />}
        </RadixNav.Root>
    );
}

export function NavigationMenuList({
    className,
    ...rest
}: ComponentProps<typeof RadixNav.List>) {
    return (
        <RadixNav.List
            data-slot="navigation-menu-list"
            className={cn(
                'flex flex-1 list-none items-center justify-center gap-1',
                className,
            )}
            {...rest}
        />
    );
}

export function NavigationMenuItem({
    className,
    ...rest
}: ComponentProps<typeof RadixNav.Item>) {
    return (
        <RadixNav.Item
            data-slot="navigation-menu-item"
            className={cn('relative', className)}
            {...rest}
        />
    );
}

export function NavigationMenuTrigger({
    className,
    children,
    ...rest
}: ComponentProps<typeof RadixNav.Trigger>) {
    return (
        <RadixNav.Trigger
            data-slot="navigation-menu-trigger"
            className={cn(navigationMenuTriggerStyle(), className)}
            {...rest}
        >
            {children}
            <ChevronDown
                className="ml-1 size-3 transition duration-300 group-data-[state=open]:rotate-180"
                aria-hidden="true"
            />
        </RadixNav.Trigger>
    );
}

export function NavigationMenuContent({
    className,
    ...rest
}: ComponentProps<typeof RadixNav.Content>) {
    return (
        <RadixNav.Content
            data-slot="navigation-menu-content"
            className={cn('top-0 left-0 w-full p-2 md:w-auto', className)}
            {...rest}
        />
    );
}

export function NavigationMenuViewport({
    className,
    ...rest
}: ComponentProps<typeof RadixNav.Viewport>) {
    return (
        <div className="absolute top-full left-0 isolate z-50 flex justify-center">
            <RadixNav.Viewport
                data-slot="navigation-menu-viewport"
                className={cn(
                    'relative mt-1.5 h-[var(--radix-navigation-menu-viewport-height)] w-full overflow-hidden rounded-md border bg-popover text-popover-foreground shadow md:w-[var(--radix-navigation-menu-viewport-width)]',
                    className,
                )}
                {...rest}
            />
        </div>
    );
}

export function NavigationMenuLink({
    className,
    ...rest
}: ComponentProps<typeof RadixNav.Link>) {
    return (
        <RadixNav.Link
            data-slot="navigation-menu-link"
            className={cn(
                'flex flex-col gap-1 rounded-sm p-2 text-sm outline-none transition-all hover:bg-accent hover:text-accent-foreground focus:bg-accent focus:text-accent-foreground data-[active=true]:bg-accent/50',
                className,
            )}
            {...rest}
        />
    );
}

export function NavigationMenuIndicator({
    className,
    ...rest
}: ComponentProps<typeof RadixNav.Indicator>) {
    return (
        <RadixNav.Indicator
            data-slot="navigation-menu-indicator"
            className={cn(
                'top-full z-[1] flex h-1.5 items-end justify-center overflow-hidden',
                className,
            )}
            {...rest}
        >
            <div className="relative top-[60%] size-2 rotate-45 rounded-tl-sm bg-border shadow-md" />
        </RadixNav.Indicator>
    );
}
