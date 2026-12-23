import { formatCurrency } from '@/lib/currency';
import { cn } from '@/lib/utils';

export type CurrencyDisplayProps = {
    amount: string | null | undefined;
    currency: string;
    className?: string;
};

export function CurrencyDisplay({
    amount,
    currency,
    className,
}: CurrencyDisplayProps) {
    return (
        <span className={cn('tabular-nums', className)}>
            {formatCurrency(amount, currency)}
        </span>
    );
}

export default CurrencyDisplay;
