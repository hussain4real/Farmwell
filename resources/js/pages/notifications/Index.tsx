import { Head, Link, router, setLayoutProps, usePage } from '@inertiajs/react';
import { Bell, BellOff, Play, Settings } from 'lucide-react';
import { useEffect, useMemo } from 'react';
import { EmptyState } from '@/components/common/EmptyState';
import { Pagination } from '@/components/common/Pagination';
import { NotificationItemRow } from '@/components/shell/NotificationItemRow';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { broadcastNotificationSync } from '@/lib/notificationSync';
import { routes } from '@/routes';
import type {
    NotificationEntry,
    NotificationFilter,
    Paginator,
    SnoozePreset,
} from '@/types/ui';

type NotificationsIndexProps = {
    notifications: Paginator<NotificationEntry>;
    filter: NotificationFilter;
    category: 'all' | 'finance' | 'operations';
    counts: {
        unread: number;
        snoozed: number;
        archived: number;
    };
    pausedUntil: string | null;
};

const dateFormat = new Intl.DateTimeFormat(undefined, {
    dateStyle: 'medium',
    timeStyle: 'short',
});

export default function NotificationsIndex({
    notifications,
    filter,
    category,
    counts,
    pausedUntil,
}: NotificationsIndexProps) {
    const page = usePage();
    const team = page.props.currentTeam?.slug ?? '';

    useEffect(() => {
        if (!team) {
            return;
        }

        setLayoutProps({
            breadcrumbs: [
                {
                    title: 'Notifications',
                    href: routes.notifications.index(team),
                },
            ],
        });
    }, [team]);

    const emptyCopy = useMemo(() => {
        switch (filter) {
            case 'unread':
                return {
                    title: 'All caught up',
                    description: 'You have no unread notifications right now.',
                };
            case 'snoozed':
                return {
                    title: 'No snoozed alerts',
                    description:
                        'Alerts you snooze will reappear here until they return to your inbox.',
                };
            case 'archived':
                return {
                    title: 'Archive is empty',
                    description: 'Archived notifications will be stored here.',
                };
            default:
                return {
                    title: 'No notifications yet',
                    description:
                        'Workspace approvals, task reminders, and daily digests will show up here.',
                };
        }
    }, [filter]);

    const rowMode =
        filter === 'snoozed'
            ? 'snoozed'
            : filter === 'archived'
              ? 'archived'
              : 'inbox';

    const buildFilterUrl = (
        nextFilter: NotificationFilter,
        nextCategory: 'all' | 'finance' | 'operations',
    ) =>
        routes.notifications.index(team, {
            filter: nextFilter,
            ...(nextCategory !== 'all' ? { category: nextCategory } : {}),
        });

    const postAction = (url: string, data: Record<string, string> = {}) => {
        router.post(url, data, {
            preserveScroll: true,
            onSuccess: () => {
                broadcastNotificationSync({ team });
            },
        });
    };

    const handleResume = () => {
        router.delete(routes.settings.notifications.resume(), {
            preserveScroll: true,
        });
    };

    return (
        <div className="mx-auto w-full max-w-4xl space-y-5 p-4 md:p-6">
            <Head title="Notifications" />

            <header className="flex flex-wrap items-center justify-between gap-3">
                <div>
                    <h1 className="text-2xl font-semibold tracking-tight">
                        Notifications
                    </h1>
                    <p className="text-sm text-muted-foreground">
                        Stay on top of workspace approvals, farm tasks, and
                        daily digests.
                    </p>
                </div>

                <div className="flex flex-wrap items-center gap-2">
                    {counts.unread > 0 && team && (
                        <Button asChild variant="outline" size="sm">
                            <Link
                                href={routes.notifications.readAll(team)}
                                method="post"
                                as="button"
                                preserveScroll
                                onSuccess={() =>
                                    broadcastNotificationSync({
                                        team,
                                        unreadCount: 0,
                                    })
                                }
                            >
                                Mark all as read
                            </Link>
                        </Button>
                    )}
                    <Button asChild variant="outline" size="sm">
                        <Link href={routes.settings.notifications.edit()}>
                            <Settings className="size-4" aria-hidden="true" />
                            Preferences
                        </Link>
                    </Button>
                </div>
            </header>

            {pausedUntil && (
                <div
                    role="status"
                    className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-amber-500/30 bg-amber-500/10 px-4 py-3 text-sm text-amber-900 dark:text-amber-200"
                >
                    <span className="flex items-center gap-2">
                        <BellOff
                            className="size-4 shrink-0"
                            aria-hidden="true"
                        />
                        <span>
                            Email and push notifications are paused until{' '}
                            <strong>
                                {dateFormat.format(new Date(pausedUntil))}
                            </strong>
                            .
                        </span>
                    </span>
                    <Button
                        type="button"
                        variant="outline"
                        size="sm"
                        onClick={handleResume}
                    >
                        <Play className="size-3.5" aria-hidden="true" />
                        Resume now
                    </Button>
                </div>
            )}

            <div className="flex flex-wrap items-center justify-between gap-3">
                <nav
                    aria-label="Filter notifications"
                    className="flex flex-wrap gap-2"
                >
                    {(
                        [
                            { key: 'all', label: 'All', count: null },
                            {
                                key: 'unread',
                                label: 'Unread',
                                count: counts.unread,
                            },
                            {
                                key: 'snoozed',
                                label: 'Snoozed',
                                count: counts.snoozed,
                            },
                            {
                                key: 'archived',
                                label: 'Archived',
                                count: counts.archived,
                            },
                        ] as const
                    ).map((tab) => (
                        <Button
                            key={tab.key}
                            asChild
                            size="sm"
                            variant={filter === tab.key ? 'default' : 'outline'}
                        >
                            <Link
                                href={buildFilterUrl(tab.key, category)}
                                aria-current={
                                    tab.key === filter ? 'page' : undefined
                                }
                            >
                                <span>{tab.label}</span>
                                {Boolean(tab.count) && (
                                    <Badge
                                        variant="secondary"
                                        className="ml-1 px-1.5 py-0 text-[10px]"
                                    >
                                        {tab.count}
                                    </Badge>
                                )}
                            </Link>
                        </Button>
                    ))}
                </nav>

                <nav
                    aria-label="Filter by notification category"
                    className="flex flex-wrap gap-1.5"
                >
                    {(
                        [
                            { key: 'all', label: 'All categories' },
                            { key: 'finance', label: 'Finance' },
                            { key: 'operations', label: 'Farm operations' },
                        ] as const
                    ).map((choice) => (
                        <Button
                            key={choice.key}
                            asChild
                            size="sm"
                            variant={
                                category === choice.key ? 'secondary' : 'ghost'
                            }
                        >
                            <Link href={buildFilterUrl(filter, choice.key)}>
                                {choice.label}
                            </Link>
                        </Button>
                    ))}
                </nav>
            </div>

            {notifications.data.length > 0 ? (
                <ul className="divide-y overflow-hidden rounded-xl border bg-card">
                    {notifications.data.map((entry) => (
                        <NotificationItemRow
                            key={entry.id}
                            entry={entry}
                            team={team}
                            mode={rowMode}
                            onToggleRead={(id) =>
                                postAction(
                                    routes.notifications.toggleRead(team, id),
                                )
                            }
                            onArchive={(id) =>
                                postAction(
                                    routes.notifications.archive(team, id),
                                )
                            }
                            onUnarchive={(id) =>
                                postAction(
                                    routes.notifications.unarchive(team, id),
                                )
                            }
                            onSnooze={(id, preset: SnoozePreset) =>
                                postAction(
                                    routes.notifications.snooze(team, id),
                                    { preset },
                                )
                            }
                            onUnsnooze={(id) =>
                                postAction(
                                    routes.notifications.unsnooze(team, id),
                                )
                            }
                        />
                    ))}
                </ul>
            ) : (
                <EmptyState
                    title={emptyCopy.title}
                    description={emptyCopy.description}
                    icon={Bell}
                />
            )}

            <Pagination paginator={notifications} />
        </div>
    );
}
