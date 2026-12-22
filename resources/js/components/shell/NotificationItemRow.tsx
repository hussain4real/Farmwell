import { Link } from '@inertiajs/react';
import {
    Archive,
    ArchiveRestore,
    BellOff,
    Check,
    CheckCheck,
    ClipboardList,
    Clock,
    Wallet,
} from 'lucide-react';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import {
    DropdownMenu,
    DropdownMenuContent,
    DropdownMenuItem,
    DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu';
import { cn } from '@/lib/utils';
import { routes } from '@/routes';
import type { NotificationEntry, SnoozePreset } from '@/types/ui';

export type NotificationItemRowProps = {
    entry: NotificationEntry;
    team: string;
    compact?: boolean;
    busy?: boolean;
    mode?: 'inbox' | 'snoozed' | 'archived';
    onToggleRead?: (id: number) => void;
    onArchive?: (id: number) => void;
    onUnarchive?: (id: number) => void;
    onSnooze?: (id: number, preset: SnoozePreset) => void;
    onUnsnooze?: (id: number) => void;
    onNavigate?: () => void;
};

const dateFormat = new Intl.DateTimeFormat('en-US', {
    dateStyle: 'medium',
    timeStyle: 'short',
    timeZone: 'UTC',
});

const snoozeOptions: Array<{ preset: SnoozePreset; label: string }> = [
    { preset: '1h', label: '1 hour' },
    { preset: '3h', label: '3 hours' },
    { preset: 'tomorrow', label: 'Tomorrow 9:00 AM' },
    { preset: 'next_week', label: 'Next week' },
];

export function NotificationItemRow({
    entry,
    team,
    compact = false,
    busy = false,
    mode = 'inbox',
    onToggleRead,
    onArchive,
    onUnarchive,
    onSnooze,
    onUnsnooze,
    onNavigate,
}: NotificationItemRowProps) {
    const statusBadgeClasses =
        entry.statusTone === 'success'
            ? 'border-emerald-500/30 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300'
            : entry.statusTone === 'warning'
              ? 'border-amber-500/30 bg-amber-500/10 text-amber-700 dark:text-amber-300'
              : '';

    const statusBadgeVariant =
        entry.statusTone === 'destructive' ? 'destructive' : 'outline';

    return (
        <li
            className={cn(
                'group flex items-start justify-between gap-2 transition-colors hover:bg-muted/50',
                compact ? 'px-3 py-2.5' : 'px-4 py-4',
            )}
        >
            <Link
                as="button"
                method="post"
                href={routes.notifications.read(team, entry.id)}
                className="flex min-w-0 flex-1 items-start gap-3 rounded-md text-left focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
                onClick={() => onNavigate?.()}
            >
                <span
                    className={cn(
                        'mt-0.5 flex size-8 shrink-0 items-center justify-center rounded-lg border',
                        entry.category === 'finance'
                            ? 'border-amber-500/25 bg-amber-500/10 text-amber-700 dark:text-amber-300'
                            : 'border-primary/20 bg-primary/10 text-primary',
                    )}
                    aria-hidden="true"
                >
                    {entry.category === 'finance' ? (
                        <Wallet className="size-4" />
                    ) : (
                        <ClipboardList className="size-4" />
                    )}
                </span>

                <span className="min-w-0 flex-1 space-y-1">
                    <span className="flex flex-wrap items-center gap-2">
                        <span
                            aria-hidden="true"
                            className={cn(
                                'size-2 shrink-0 rounded-full',
                                entry.readAt ? 'bg-transparent' : 'bg-primary',
                            )}
                        />
                        <span
                            className={cn(
                                'text-sm leading-snug',
                                entry.readAt ? 'font-normal' : 'font-semibold',
                            )}
                        >
                            {!entry.readAt && (
                                <span className="sr-only">Unread. </span>
                            )}
                            {entry.title}
                        </span>
                        {entry.statusLabel && (
                            <Badge
                                variant={statusBadgeVariant}
                                className={statusBadgeClasses}
                            >
                                {entry.statusLabel}
                            </Badge>
                        )}
                    </span>

                    {entry.summary && (
                        <span className="block truncate text-xs text-muted-foreground">
                            {entry.summary}
                        </span>
                    )}

                    <span className="flex flex-wrap items-center gap-x-3 gap-y-0.5 text-xs text-muted-foreground">
                        {entry.createdAt && (
                            <time dateTime={entry.createdAt}>
                                {dateFormat.format(new Date(entry.createdAt))}
                            </time>
                        )}
                        {mode === 'snoozed' && entry.snoozedUntil && (
                            <span className="inline-flex items-center gap-1 text-amber-700 dark:text-amber-300">
                                <Clock className="size-3" aria-hidden="true" />
                                Until{' '}
                                {dateFormat.format(
                                    new Date(entry.snoozedUntil),
                                )}
                            </span>
                        )}
                    </span>
                </span>
            </Link>

            <div className="flex shrink-0 items-center gap-1 pt-0.5">
                {mode !== 'archived' && (
                    <Button
                        type="button"
                        variant="ghost"
                        size="icon-sm"
                        disabled={busy}
                        title={entry.readAt ? 'Mark as unread' : 'Mark as read'}
                        aria-label={
                            entry.readAt
                                ? 'Mark notification as unread'
                                : 'Mark notification as read'
                        }
                        onClick={() => onToggleRead?.(entry.id)}
                    >
                        {entry.readAt ? (
                            <Check className="size-3.5" />
                        ) : (
                            <CheckCheck className="size-3.5 text-primary" />
                        )}
                    </Button>
                )}

                {mode === 'snoozed' ? (
                    <Button
                        type="button"
                        variant="ghost"
                        size="icon-sm"
                        disabled={busy}
                        title="Move back to inbox"
                        aria-label="Unsnooze notification"
                        onClick={() => onUnsnooze?.(entry.id)}
                    >
                        <BellOff className="size-3.5" />
                    </Button>
                ) : mode === 'inbox' ? (
                    <DropdownMenu>
                        <DropdownMenuTrigger asChild>
                            <Button
                                type="button"
                                variant="ghost"
                                size="icon-sm"
                                disabled={busy}
                                title="Snooze notification"
                                aria-label="Snooze notification"
                            >
                                <Clock className="size-3.5" />
                            </Button>
                        </DropdownMenuTrigger>
                        <DropdownMenuContent align="end" className="w-44">
                            {snoozeOptions.map((option) => (
                                <DropdownMenuItem
                                    key={option.preset}
                                    onSelect={() =>
                                        onSnooze?.(entry.id, option.preset)
                                    }
                                >
                                    {option.label}
                                </DropdownMenuItem>
                            ))}
                        </DropdownMenuContent>
                    </DropdownMenu>
                ) : null}

                {mode === 'archived' ? (
                    <Button
                        type="button"
                        variant="ghost"
                        size="icon-sm"
                        disabled={busy}
                        title="Restore to inbox"
                        aria-label="Restore notification"
                        onClick={() => onUnarchive?.(entry.id)}
                    >
                        <ArchiveRestore className="size-3.5" />
                    </Button>
                ) : (
                    <Button
                        type="button"
                        variant="ghost"
                        size="icon-sm"
                        disabled={busy}
                        title="Archive notification"
                        aria-label="Archive notification"
                        onClick={() => onArchive?.(entry.id)}
                    >
                        <Archive className="size-3.5" />
                    </Button>
                )}
            </div>
        </li>
    );
}

export default NotificationItemRow;
