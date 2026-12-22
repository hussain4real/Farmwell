import type { ReactNode } from 'react';
import {
    Sheet,
    SheetContent,
    SheetDescription,
    SheetHeader,
    SheetTitle,
} from '@/components/ui/sheet';
import { cn } from '@/lib/utils';

export type SlideOverFormProps = {
    open: boolean;
    onOpenChange: (open: boolean) => void;
    title: string;
    description?: string;
    wide?: boolean;
    footer?: ReactNode;
    children: ReactNode;
};

export function SlideOverForm({
    open,
    onOpenChange,
    title,
    description,
    wide = false,
    footer,
    children,
}: SlideOverFormProps) {
    return (
        <Sheet open={open} onOpenChange={onOpenChange}>
            <SheetContent
                side="right"
                className={cn(
                    'flex h-[100dvh] w-full max-w-[100vw] flex-col overflow-hidden p-0 data-[state=closed]:duration-150 data-[state=open]:duration-200',
                    wide ? 'sm:max-w-xl' : 'sm:max-w-lg',
                    footer && 'gap-0',
                )}
            >
                <SheetHeader className="border-b px-4 pt-[calc(1rem+env(safe-area-inset-top))] pr-12 pb-3.5 sm:px-6 sm:py-4 sm:pr-12">
                    <SheetTitle>{title}</SheetTitle>
                    {description && (
                        <SheetDescription>{description}</SheetDescription>
                    )}
                </SheetHeader>
                <div className="flex-1 overflow-y-auto overscroll-contain px-4 py-4 pb-[calc(1.5rem+env(safe-area-inset-bottom))] sm:px-6 sm:py-5">
                    {children}
                </div>
                {footer && (
                    <div className="grid shrink-0 gap-2 border-t bg-background px-4 pt-3 pb-[calc(0.75rem+env(safe-area-inset-bottom))] sm:px-6">
                        {footer}
                    </div>
                )}
            </SheetContent>
        </Sheet>
    );
}

export default SlideOverForm;
