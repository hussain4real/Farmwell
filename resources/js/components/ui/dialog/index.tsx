import { X } from 'lucide-react';
import { Dialog as RadixDialog } from 'radix-ui';
import type { ComponentProps } from 'react';
import { cn } from '@/lib/utils';

export function Dialog(props: ComponentProps<typeof RadixDialog.Root>) {
    return <RadixDialog.Root data-slot="dialog" {...props} />;
}

export function DialogTrigger(
    props: ComponentProps<typeof RadixDialog.Trigger>,
) {
    return <RadixDialog.Trigger data-slot="dialog-trigger" {...props} />;
}

export function DialogPortal(props: ComponentProps<typeof RadixDialog.Portal>) {
    return <RadixDialog.Portal data-slot="dialog-portal" {...props} />;
}

export function DialogClose(props: ComponentProps<typeof RadixDialog.Close>) {
    return <RadixDialog.Close data-slot="dialog-close" {...props} />;
}

export function DialogOverlay({
    className,
    ...rest
}: ComponentProps<typeof RadixDialog.Overlay>) {
    return (
        <RadixDialog.Overlay
            data-slot="dialog-overlay"
            className={cn('fixed inset-0 z-50 bg-black/60', className)}
            {...rest}
        />
    );
}

export function DialogContent({
    className,
    children,
    showCloseButton = true,
    ...rest
}: ComponentProps<typeof RadixDialog.Content> & {
    showCloseButton?: boolean;
}) {
    return (
        <DialogPortal>
            <DialogOverlay />
            <RadixDialog.Content
                data-slot="dialog-content"
                className={cn(
                    'fixed top-1/2 left-1/2 z-50 grid w-full max-w-[calc(100%-2rem)] -translate-x-1/2 -translate-y-1/2 gap-4 rounded-lg border bg-background p-6 shadow-lg outline-none sm:max-w-lg',
                    className,
                )}
                {...rest}
            >
                {children}
                {showCloseButton && (
                    <RadixDialog.Close
                        data-slot="dialog-close"
                        className="absolute top-4 right-4 rounded-xs opacity-70 transition-opacity hover:opacity-100 focus:ring-2 focus:ring-ring focus:outline-none disabled:pointer-events-none"
                    >
                        <X className="size-4" />
                        <span className="sr-only">Close</span>
                    </RadixDialog.Close>
                )}
            </RadixDialog.Content>
        </DialogPortal>
    );
}

export function DialogScrollContent({
    className,
    children,
    ...rest
}: ComponentProps<typeof RadixDialog.Content>) {
    return (
        <DialogPortal>
            <DialogOverlay className="grid place-items-center overflow-y-auto py-8">
                <RadixDialog.Content
                    data-slot="dialog-content"
                    className={cn(
                        'relative z-50 grid w-full max-w-lg gap-4 rounded-lg border bg-background p-6 shadow-lg outline-none',
                        className,
                    )}
                    {...rest}
                >
                    {children}
                    <RadixDialog.Close className="absolute top-4 right-4 rounded-xs opacity-70 hover:opacity-100">
                        <X className="size-4" />
                        <span className="sr-only">Close</span>
                    </RadixDialog.Close>
                </RadixDialog.Content>
            </DialogOverlay>
        </DialogPortal>
    );
}

export function DialogHeader({ className, ...rest }: ComponentProps<'div'>) {
    return (
        <div
            data-slot="dialog-header"
            className={cn(
                'flex flex-col gap-2 text-center sm:text-left',
                className,
            )}
            {...rest}
        />
    );
}

export function DialogFooter({ className, ...rest }: ComponentProps<'div'>) {
    return (
        <div
            data-slot="dialog-footer"
            className={cn(
                'flex flex-col-reverse gap-2 sm:flex-row sm:justify-end',
                className,
            )}
            {...rest}
        />
    );
}

export function DialogTitle({
    className,
    ...rest
}: ComponentProps<typeof RadixDialog.Title>) {
    return (
        <RadixDialog.Title
            data-slot="dialog-title"
            className={cn('text-lg font-semibold leading-none', className)}
            {...rest}
        />
    );
}

export function DialogDescription({
    className,
    ...rest
}: ComponentProps<typeof RadixDialog.Description>) {
    return (
        <RadixDialog.Description
            data-slot="dialog-description"
            className={cn('text-sm text-muted-foreground', className)}
            {...rest}
        />
    );
}
