import { Link } from '@inertiajs/react';
import {
    Bell,
    BellOff,
    CheckCheck,
    PauseCircle,
    Play,
    Settings,
} from 'lucide-react';
import { useCallback, useEffect, useRef, useState } from 'react';
import { Button } from '@/components/ui/button';
import {
    DropdownMenu,
    DropdownMenuContent,
    DropdownMenuItem,
    DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu';
import { PopoverContent } from '@/components/ui/popover';
import { Skeleton } from '@/components/ui/skeleton';
import { showToast } from '@/lib/flashToast';
import { broadcastNotificationSync } from '@/lib/notificationSync';
import { readXsrfToken } from '@/lib/offlineLogQueue';
import { routes } from '@/routes';
import type {
    FlashToast,
    NotificationEntry,
    PausePreset,
    SnoozePreset,
} from '@/types/ui';
import { NotificationItemRow } from './NotificationItemRow';

export type NotificationBellPopoverProps = {
    open: boolean;
    team: string;
    unread: number;
    refreshSignal?: number;
    onOpenChange: (open: boolean) => void;
    onUnreadChange: (unread: number) => void;
};

type NotificationActionResponse = {
    unreadCount?: number;
    readAt?: string | null;
    pausedUntil?: string | null;
    toast?: FlashToast;
};

const pauseDateFormat = new Intl.DateTimeFormat('en-US', {
    month: 'short',
    day: 'numeric',
    hour: 'numeric',
    minute: '2-digit',
    timeZone: 'UTC',
});

const pausePresets: Array<{ preset: PausePreset; label: string }> = [
    { preset: '30m', label: 'For 30 minutes' },
    { preset: '1h', label: 'For 1 hour' },
    { preset: '2h', label: 'For 2 hours' },
    { preset: 'tomorrow', label: 'Until tomorrow 9:00 AM' },
];

export function NotificationBellPopover({
    open,
    team,
    unread,
    refreshSignal = 0,
    onOpenChange,
    onUnreadChange,
}: NotificationBellPopoverProps) {
    const [loading, setLoading] = useState(false);
    const [mutating, setMutating] = useState(false);
    const [filter, setFilter] = useState<'unread' | 'all'>('all');
    const [category, setCategory] = useState<'all' | 'finance' | 'operations'>(
        'all',
    );
    const [items, setItems] = useState<NotificationEntry[]>([]);
    const [pausedUntil, setPausedUntil] = useState<string | null>(null);
    const feedAbortRef = useRef<AbortController | null>(null);

    const fetchRecent = useCallback(async (): Promise<void> => {
        if (!team) {
            return;
        }

        feedAbortRef.current?.abort();
        const controller = new AbortController();
        feedAbortRef.current = controller;
        setLoading(true);

        try {
            const response = await fetch(
                routes.notifications.recent(team, { filter, category }),
                {
                    credentials: 'same-origin',
                    headers: { Accept: 'application/json' },
                    cache: 'no-store',
                    signal: controller.signal,
                },
            );

            if (!response.ok || controller.signal.aborted) {
                return;
            }

            const data = (await response.json()) as {
                unreadCount?: number;
                notifications?: NotificationEntry[];
                pausedUntil?: string | null;
            };

            if (typeof data.unreadCount === 'number') {
                onUnreadChange(data.unreadCount);
            }

            if (Array.isArray(data.notifications)) {
                setItems(data.notifications);
            }

            setPausedUntil(data.pausedUntil ?? null);
        } catch {
            // Ignore transient network errors inside popover fetch.
        } finally {
            if (!controller.signal.aborted) {
                setLoading(false);
            }
        }
    }, [category, filter, onUnreadChange, team]);

    useEffect(() => {
        if (!open) {
            return;
        }

        const timer = window.setTimeout(() => {
            void fetchRecent();
        }, 0);

        return () => {
            window.clearTimeout(timer);
        };
    }, [fetchRecent, open, refreshSignal]);

    useEffect(() => {
        return () => {
            feedAbortRef.current?.abort();
        };
    }, []);

    const postJson = async (
        url: string,
        method: 'POST' | 'DELETE' = 'POST',
        body?: Record<string, unknown>,
    ): Promise<NotificationActionResponse | null> => {
        setMutating(true);

        try {
            const response = await fetch(url, {
                method,
                credentials: 'same-origin',
                headers: {
                    Accept: 'application/json',
                    'Content-Type': 'application/json',
                    'X-XSRF-TOKEN': readXsrfToken(),
                },
                body: body ? JSON.stringify(body) : undefined,
            });

            if (!response.ok) {
                return null;
            }

            return (await response.json()) as NotificationActionResponse;
        } catch {
            return null;
        } finally {
            setMutating(false);
        }
    };

    const syncTeamCount = (nextUnread?: number) => {
        const countValue = typeof nextUnread === 'number' ? nextUnread : unread;

        if (typeof nextUnread === 'number') {
            onUnreadChange(nextUnread);
        }

        broadcastNotificationSync({
            team,
            unreadCount: countValue,
        });
    };

    const handleToggleRead = async (id: number) => {
        const result = await postJson(
            routes.notifications.toggleRead(team, id),
        );

        if (!result) {
            return;
        }

        if (filter === 'unread' && result.readAt) {
            setItems((prev) => prev.filter((item) => item.id !== id));
        } else {
            setItems((prev) =>
                prev.map((item) =>
                    item.id === id
                        ? { ...item, readAt: result.readAt ?? null }
                        : item,
                ),
            );
        }

        syncTeamCount(result.unreadCount);
    };

    const handleArchive = async (id: number) => {
        const result = await postJson(routes.notifications.archive(team, id));

        if (!result) {
            return;
        }

        setItems((prev) => prev.filter((item) => item.id !== id));
        syncTeamCount(result.unreadCount);

        if (result.toast) {
            showToast(result.toast, () => {
                void postJson(routes.notifications.unarchive(team, id)).then(
                    (restored) => {
                        if (restored) {
                            syncTeamCount(restored.unreadCount);

                            if (open) {
                                void fetchRecent();
                            }

                            if (restored.toast) {
                                showToast(restored.toast);
                            }
                        }
                    },
                );
            });
        }
    };

    const handleSnooze = async (id: number, preset: SnoozePreset) => {
        const result = await postJson(
            routes.notifications.snooze(team, id),
            'POST',
            { preset },
        );

        if (!result) {
            return;
        }

        setItems((prev) => prev.filter((item) => item.id !== id));
        syncTeamCount(result.unreadCount);

        if (result.toast) {
            showToast(result.toast, () => {
                void postJson(routes.notifications.unsnooze(team, id)).then(
                    (restored) => {
                        if (restored) {
                            syncTeamCount(restored.unreadCount);

                            if (open) {
                                void fetchRecent();
                            }

                            if (restored.toast) {
                                showToast(restored.toast);
                            }
                        }
                    },
                );
            });
        }
    };

    const handleReadAll = async () => {
        const result = await postJson(routes.notifications.readAll(team));

        if (!result) {
            return;
        }

        if (filter === 'unread') {
            setItems([]);
        } else {
            const nowIso = new Date().toISOString();
            setItems((prev) =>
                prev.map((item) => ({
                    ...item,
                    readAt: item.readAt ?? nowIso,
                })),
            );
        }

        syncTeamCount(result.unreadCount);

        if (result.toast) {
            showToast(result.toast);
        }
    };

    const handleResume = async () => {
        const result = await postJson(
            routes.settings.notifications.resume(),
            'DELETE',
        );

        if (!result) {
            return;
        }

        setPausedUntil(null);

        if (result.toast) {
            showToast(result.toast);
        }
    };

    const handlePause = async (preset: PausePreset) => {
        const result = await postJson(
            routes.settings.notifications.pause(),
            'POST',
            { preset },
        );

        if (!result) {
            return;
        }

        setPausedUntil(result.pausedUntil ?? null);

        if (result.toast) {
            showToast(result.toast, () => {
                void handleResume();
            });
        }
    };

    return (
        <PopoverContent
            align="end"
            sideOffset={8}
            className="w-[min(25rem,calc(100vw-1rem))] overflow-hidden p-0"
        >
            <div className="flex items-center justify-between gap-2 border-b px-4 py-3">
                <div className="flex items-center gap-2">
                    <h2 className="text-sm font-semibold">Notifications</h2>
                    {unread > 0 && (
                        <span className="rounded-full bg-primary/10 px-2 py-0.5 text-xs font-medium text-primary">
                            {unread} unread
                        </span>
                    )}
                </div>

                <div className="flex items-center gap-1">
                    {unread > 0 && (
                        <Button
                            type="button"
                            variant="ghost"
                            size="sm"
                            className="h-7 px-2 text-xs"
                            disabled={mutating}
                            onClick={() => {
                                void handleReadAll();
                            }}
                        >
                            <CheckCheck
                                className="size-3.5"
                                aria-hidden="true"
                            />
                            Mark all read
                        </Button>
                    )}
                    <Button
                        asChild
                        variant="ghost"
                        size="icon-sm"
                        title="Notification settings"
                    >
                        <Link
                            href={routes.settings.notifications.edit()}
                            aria-label="Notification settings"
                            onClick={() => onOpenChange(false)}
                        >
                            <Settings className="size-4" aria-hidden="true" />
                        </Link>
                    </Button>
                </div>
            </div>

            {pausedUntil && (
                <div className="flex items-center justify-between gap-2 border-b bg-amber-500/10 px-4 py-2 text-xs text-amber-800 dark:text-amber-200">
                    <span className="flex items-center gap-1.5">
                        <BellOff
                            className="size-3.5 shrink-0"
                            aria-hidden="true"
                        />
                        Paused until{' '}
                        {pauseDateFormat.format(new Date(pausedUntil))}
                    </span>
                    <button
                        type="button"
                        className="inline-flex items-center gap-1 font-semibold underline underline-offset-2 hover:no-underline"
                        disabled={mutating}
                        onClick={() => {
                            void handleResume();
                        }}
                    >
                        <Play className="size-3" aria-hidden="true" />
                        Resume
                    </button>
                </div>
            )}

            <div className="flex flex-wrap items-center justify-between gap-2 border-b bg-muted/30 px-3 py-2">
                <div
                    className="inline-flex rounded-lg bg-muted p-0.5 text-xs font-medium"
                    role="group"
                    aria-label="Filter notification status"
                >
                    {(['all', 'unread'] as const).map((tab) => (
                        <button
                            key={tab}
                            type="button"
                            className={`rounded-md px-2.5 py-1 capitalize transition-colors ${
                                filter === tab
                                    ? 'bg-background text-foreground shadow-xs'
                                    : 'text-muted-foreground hover:text-foreground'
                            }`}
                            onClick={() => setFilter(tab)}
                        >
                            {tab}
                        </button>
                    ))}
                </div>

                <div
                    className="flex items-center gap-1 text-xs"
                    role="group"
                    aria-label="Filter notification category"
                >
                    {(
                        [
                            { key: 'all', label: 'All' },
                            { key: 'finance', label: 'Finance' },
                            { key: 'operations', label: 'Ops' },
                        ] as const
                    ).map((choice) => (
                        <button
                            key={choice.key}
                            type="button"
                            className={`rounded-md px-2 py-1 transition-colors ${
                                category === choice.key
                                    ? 'bg-primary/10 font-medium text-primary'
                                    : 'text-muted-foreground hover:text-foreground'
                            }`}
                            onClick={() => setCategory(choice.key)}
                        >
                            {choice.label}
                        </button>
                    ))}
                </div>
            </div>

            <div className="max-h-[22rem] overflow-y-auto">
                {loading && items.length === 0 ? (
                    <div className="space-y-3 p-4" aria-busy="true">
                        {[0, 1, 2].map((n) => (
                            <div key={n} className="flex items-start gap-3">
                                <Skeleton className="size-8 shrink-0 rounded-lg" />
                                <div className="flex-1 space-y-2">
                                    <Skeleton className="h-3.5 w-3/4" />
                                    <Skeleton className="h-3 w-1/2" />
                                </div>
                            </div>
                        ))}
                    </div>
                ) : items.length > 0 ? (
                    <ul className="divide-y">
                        {items.map((entry) => (
                            <NotificationItemRow
                                key={entry.id}
                                entry={entry}
                                team={team}
                                compact
                                busy={mutating}
                                onToggleRead={(id) => {
                                    void handleToggleRead(id);
                                }}
                                onArchive={(id) => {
                                    void handleArchive(id);
                                }}
                                onSnooze={(id, preset) => {
                                    void handleSnooze(id, preset);
                                }}
                                onNavigate={() => onOpenChange(false)}
                            />
                        ))}
                    </ul>
                ) : (
                    <div className="flex flex-col items-center justify-center px-4 py-10 text-center">
                        <Bell
                            className="mb-2 size-6 text-muted-foreground/60"
                            aria-hidden="true"
                        />
                        <p className="text-sm font-medium">
                            {filter === 'unread'
                                ? 'You’re all caught up'
                                : 'No notifications yet'}
                        </p>
                        <p className="mt-0.5 text-xs text-muted-foreground">
                            {filter === 'unread'
                                ? 'No unread alerts in this view.'
                                : 'Updates for this workspace will appear here.'}
                        </p>
                    </div>
                )}
            </div>

            <div className="flex items-center justify-between gap-2 border-t bg-muted/20 px-4 py-2.5 text-xs">
                <Link
                    href={routes.notifications.index(team)}
                    className="font-medium text-primary hover:underline"
                    onClick={() => onOpenChange(false)}
                >
                    View all notifications
                </Link>

                {!pausedUntil && (
                    <DropdownMenu>
                        <DropdownMenuTrigger asChild>
                            <Button
                                type="button"
                                variant="ghost"
                                size="sm"
                                className="h-7 px-2 text-xs text-muted-foreground"
                                disabled={mutating}
                            >
                                <PauseCircle
                                    className="size-3.5"
                                    aria-hidden="true"
                                />
                                Pause alerts
                            </Button>
                        </DropdownMenuTrigger>
                        <DropdownMenuContent align="end" className="w-48">
                            {pausePresets.map((option) => (
                                <DropdownMenuItem
                                    key={option.preset}
                                    onSelect={() => {
                                        void handlePause(option.preset);
                                    }}
                                >
                                    {option.label}
                                </DropdownMenuItem>
                            ))}
                        </DropdownMenuContent>
                    </DropdownMenu>
                )}
            </div>
        </PopoverContent>
    );
}

export default NotificationBellPopover;
