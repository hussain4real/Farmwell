import { OTPInput, OTPInputContext } from 'input-otp';
import { Minus } from 'lucide-react';
import type { ComponentProps } from 'react';
import { useContext } from 'react';
import { cn } from '@/lib/utils';

export function InputOTP({
    className,
    containerClassName,
    ...rest
}: ComponentProps<typeof OTPInput> & { containerClassName?: string }) {
    return (
        <OTPInput
            data-slot="input-otp"
            containerClassName={cn(
                'flex items-center gap-2 has-disabled:opacity-50',
                containerClassName,
            )}
            className={cn('disabled:cursor-not-allowed', className)}
            {...rest}
        />
    );
}

export function InputOTPGroup({ className, ...rest }: ComponentProps<'div'>) {
    return (
        <div
            data-slot="input-otp-group"
            className={cn('flex items-center', className)}
            {...rest}
        />
    );
}

export function InputOTPSlot({
    index,
    className,
    ...rest
}: ComponentProps<'div'> & { index: number }) {
    const ctx = useContext(OTPInputContext);
    const slot = ctx?.slots[index];
    const active = slot?.isActive ?? false;

    return (
        <div
            data-slot="input-otp-slot"
            data-active={active}
            className={cn(
                'relative flex size-9 items-center justify-center border-y border-r border-input text-sm shadow-xs transition-all first:rounded-l-md first:border-l last:rounded-r-md data-[active=true]:z-10 data-[active=true]:border-ring data-[active=true]:ring-[3px] data-[active=true]:ring-ring/50 dark:bg-input/30',
                className,
            )}
            {...rest}
        >
            {slot?.char}
            {slot?.hasFakeCaret && (
                <div className="pointer-events-none absolute inset-0 flex items-center justify-center">
                    <div className="h-4 w-px animate-caret-blink bg-foreground duration-1000" />
                </div>
            )}
        </div>
    );
}

export function InputOTPSeparator(props: ComponentProps<'div'>) {
    return (
        <div data-slot="input-otp-separator" role="separator" {...props}>
            <Minus />
        </div>
    );
}
