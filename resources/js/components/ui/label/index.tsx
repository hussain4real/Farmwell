import { Label as RadixLabel } from 'radix-ui';
import type { ComponentProps } from 'react';
import { cn } from '@/lib/utils';

export function Label({
    className,
    ...rest
}: ComponentProps<typeof RadixLabel.Root>) {
    return (
        <RadixLabel.Root
            data-slot="label"
            className={cn(
                'flex items-center gap-2 text-sm font-medium leading-none select-none peer-disabled:cursor-not-allowed peer-disabled:opacity-50',
                className,
            )}
            {...rest}
        />
    );
}
