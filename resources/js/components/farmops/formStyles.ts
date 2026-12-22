export const nativeSelectClass =
    'flex h-11 w-full rounded-md border border-input bg-background px-3 text-base shadow-xs transition-colors focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50 focus-visible:outline-none disabled:cursor-not-allowed disabled:opacity-50 md:h-9 md:text-sm';

export const nativeTextareaClass =
    'flex w-full rounded-md border border-input bg-background px-3 py-2 text-base shadow-xs transition-colors placeholder:text-muted-foreground focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50 focus-visible:outline-none disabled:cursor-not-allowed disabled:opacity-50 md:text-sm';

export function todayIso(): string {
    return new Date().toISOString().slice(0, 10);
}

export function addDaysIso(dateStr: string, days: number): string {
    const parsed = new Date(dateStr);

    if (Number.isNaN(parsed.getTime())) {
        return dateStr;
    }

    parsed.setDate(parsed.getDate() + days);

    return parsed.toISOString().slice(0, 10);
}
