import { Check } from 'lucide-react';
import { Checkbox as RadixCheckbox } from 'radix-ui';
import type { ComponentProps } from 'react';
import { cn } from '@/lib/utils';

export function Checkbox({
    className,
    children,
    ...rest
}: ComponentProps<typeof RadixCheckbox.Root>) {
    return (
        <RadixCheckbox.Root
            data-slot="checkbox"
            className={cn(
                'peer size-4 shrink-0 rounded-[4px] border border-input shadow-xs outline-none transition-shadow focus-visible:ring-[3px] focus-visible:ring-ring/50 disabled:cursor-not-allowed disabled:opacity-50 data-[state=checked]:border-primary data-[state=checked]:bg-primary data-[state=checked]:text-primary-foreground',
                className,
            )}
            {...rest}
        >
            <RadixCheckbox.Indicator
                data-slot="checkbox-indicator"
                className="grid place-content-center text-current"
            >
                {children ?? <Check className="size-3.5" />}
            </RadixCheckbox.Indicator>
        </RadixCheckbox.Root>
    );
}
