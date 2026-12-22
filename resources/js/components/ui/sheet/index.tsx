import { X } from 'lucide-react';
import { Dialog as RadixDialog } from 'radix-ui';
import type { ComponentProps } from 'react';
import { cn } from '@/lib/utils';

export function Sheet(props: ComponentProps<typeof RadixDialog.Root>) {
    return <RadixDialog.Root data-slot="sheet" {...props} />;
}

export function SheetTrigger(
    props: ComponentProps<typeof RadixDialog.Trigger>,
) {
    return <RadixDialog.Trigger data-slot="sheet-trigger" {...props} />;
}

export function SheetClose(props: ComponentProps<typeof RadixDialog.Close>) {
    return <RadixDialog.Close data-slot="sheet-close" {...props} />;
}

export function SheetOverlay({
    className,
    ...rest
}: ComponentProps<typeof RadixDialog.Overlay>) {
    return (
        <RadixDialog.Overlay
            data-slot="sheet-overlay"
            className={cn('fixed inset-0 z-50 bg-black/60', className)}
            {...rest}
        />
    );
}

export function SheetContent({
    className,
    children,
    side = 'right',
    ...rest
}: ComponentProps<typeof RadixDialog.Content> & {
    side?: 'top' | 'right' | 'bottom' | 'left';
}) {
    const sideClass =
        side === 'left'
            ? 'inset-y-0 left-0 h-full w-3/4 border-r sm:max-w-sm'
            : side === 'top'
              ? 'inset-x-0 top-0 h-auto border-b'
              : side === 'bottom'
                ? 'inset-x-0 bottom-0 h-auto border-t'
                : 'inset-y-0 right-0 h-full w-3/4 border-l sm:max-w-sm';

    return (
        <RadixDialog.Portal>
            <SheetOverlay />
            <RadixDialog.Content
                data-slot="sheet-content"
                className={cn(
                    'fixed z-50 flex flex-col gap-4 bg-background shadow-lg transition ease-in-out outline-none',
                    sideClass,
                    className,
                )}
                {...rest}
            >
                {children}
                <RadixDialog.Close className="absolute top-4 right-4 rounded-xs opacity-70 hover:opacity-100 focus:ring-2 focus:ring-ring focus:outline-none">
                    <X className="size-4" />
                    <span className="sr-only">Close</span>
                </RadixDialog.Close>
            </RadixDialog.Content>
        </RadixDialog.Portal>
    );
}

export function SheetHeader({ className, ...rest }: ComponentProps<'div'>) {
    return (
        <div
            data-slot="sheet-header"
            className={cn('flex flex-col gap-1.5 p-4', className)}
            {...rest}
        />
    );
}

export function SheetFooter({ className, ...rest }: ComponentProps<'div'>) {
    return (
        <div
            data-slot="sheet-footer"
            className={cn('mt-auto flex flex-col gap-2 p-4', className)}
            {...rest}
        />
    );
}

export function SheetTitle({
    className,
    ...rest
}: ComponentProps<typeof RadixDialog.Title>) {
    return (
        <RadixDialog.Title
            data-slot="sheet-title"
            className={cn('font-semibold text-foreground', className)}
            {...rest}
        />
    );
}

export function SheetDescription({
    className,
    ...rest
}: ComponentProps<typeof RadixDialog.Description>) {
    return (
        <RadixDialog.Description
            data-slot="sheet-description"
            className={cn('text-sm text-muted-foreground', className)}
            {...rest}
        />
    );
}
