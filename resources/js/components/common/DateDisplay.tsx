import { cn } from '@/lib/utils';

export type DateDisplayProps = {
    value: string | null | undefined;
    withTime?: boolean;
    fallback?: string;
    className?: string;
};

const dateOnlyFormatter = new Intl.DateTimeFormat('en-US', {
    year: 'numeric',
    month: 'short',
    day: 'numeric',
    timeZone: 'UTC',
});

const dateTimeFormatter = new Intl.DateTimeFormat('en-US', {
    year: 'numeric',
    month: 'short',
    day: 'numeric',
    hour: 'numeric',
    minute: '2-digit',
    timeZone: 'UTC',
});

export function formatDisplayDate(
    value: string | null | undefined,
    withTime = false,
    fallback = '—',
): string {
    if (!value) {
        return fallback;
    }

    const parsed = new Date(value);

    if (Number.isNaN(parsed.getTime())) {
        return value;
    }

    return withTime
        ? dateTimeFormatter.format(parsed)
        : dateOnlyFormatter.format(parsed);
}

export function DateDisplay({
    value,
    withTime = false,
    fallback = '—',
    className,
}: DateDisplayProps) {
    if (!value) {
        return <span className={className}>{fallback}</span>;
    }

    return (
        <time
            dateTime={value}
            className={cn('tabular-nums', className)}
            title={value}
        >
            {formatDisplayDate(value, withTime, fallback)}
        </time>
    );
}

export default DateDisplay;
