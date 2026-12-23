import { router, usePage } from '@inertiajs/react';
import { Bell } from 'lucide-react';
import { useCallback, useEffect, useRef, useState } from 'react';
import { Button } from '@/components/ui/button';
import { Popover, PopoverTrigger } from '@/components/ui/popover';
import {
    subscribeNotificationSync,
    syncBrowserBadge,
} from '@/lib/notificationSync';
import { routes } from '@/routes';
import { NotificationBellPopover } from './NotificationBellPopover';

function NotificationBellInner({ team }: { team: string }) {
    const [unread, setUnread] = useState(0);
    const [open, setOpen] = useState(false);
    const [refreshSignal, setRefreshSignal] = useState(0);
    const countAbortRef = useRef<AbortController | null>(null);
    const openRef = useRef(open);

    useEffect(() => {
        openRef.current = open;
    }, [open]);

    useEffect(() => {
        syncBrowserBadge(unread);
    }, [unread]);

    const refreshCount = useCallback(async () => {
        if (
            typeof document === 'undefined' ||
            document.visibilityState !== 'visible'
        ) {
            return;
        }

        countAbortRef.current?.abort();
        const controller = new AbortController();
        countAbortRef.current = controller;

        try {
            const response = await fetch(routes.notifications.count(team), {
                credentials: 'same-origin',
                headers: { Accept: 'application/json' },
                cache: 'no-store',
                signal: controller.signal,
            });

            if (!response.ok) {
                return;
            }

            const data: unknown = await response.json();

            if (
                !controller.signal.aborted &&
                data &&
                typeof data === 'object' &&
                'unreadCount' in data &&
                typeof data.unreadCount === 'number'
            ) {
                setUnread(data.unreadCount);
            }
        } catch {
            // Refresh on the next focus or interval when the network is available.
        }
    }, [team]);

    useEffect(() => {
        const rafId = requestAnimationFrame(() => {
            setTimeout(() => {
                void refreshCount();
            }, 0);
        });

        const onFocus = () => {
            void refreshCount();
        };

        const onVisibility = () => {
            void refreshCount();
        };

        window.addEventListener('focus', onFocus);
        document.addEventListener('visibilitychange', onVisibility);
        const timer = window.setInterval(onFocus, 60_000);

        const stopNavigation = router.on('success', () => {
            void refreshCount();

            if (openRef.current) {
                setRefreshSignal((prev) => prev + 1);
            }
        });

        const stopSync = subscribeNotificationSync((payload) => {
            if (payload.team !== team) {
                return;
            }

            if (typeof payload.unreadCount === 'number') {
                setUnread(payload.unreadCount);
            } else {
                void refreshCount();
            }

            if (openRef.current) {
                setRefreshSignal((prev) => prev + 1);
            }
        });

        return () => {
            cancelAnimationFrame(rafId);
            window.removeEventListener('focus', onFocus);
            document.removeEventListener('visibilitychange', onVisibility);
            window.clearInterval(timer);
            stopNavigation();
            stopSync();
            countAbortRef.current?.abort();
            syncBrowserBadge(0);
        };
    }, [refreshCount, team]);

    return (
        <div className="shrink-0">
            <Popover open={open} onOpenChange={setOpen}>
                <PopoverTrigger asChild>
                    <Button
                        type="button"
                        variant="ghost"
                        size="icon"
                        className="relative shrink-0"
                        aria-haspopup="dialog"
                        aria-expanded={open}
                        aria-label={
                            unread
                                ? `Notifications, ${unread} unread`
                                : 'Notifications'
                        }
                    >
                        <Bell className="size-5" aria-hidden="true" />
                        {unread > 0 && (
                            <span
                                aria-hidden="true"
                                className="absolute -top-1 -right-1 min-w-4 rounded-full bg-primary px-1 text-center text-[10px] leading-4 font-semibold text-primary-foreground"
                            >
                                {unread > 99 ? '99+' : unread}
                            </span>
                        )}
                    </Button>
                </PopoverTrigger>
                <NotificationBellPopover
                    open={open}
                    team={team}
                    unread={unread}
                    refreshSignal={refreshSignal}
                    onOpenChange={setOpen}
                    onUnreadChange={setUnread}
                />
            </Popover>
        </div>
    );
}

export function NotificationBell() {
    const page = usePage();
    const team = page.props.platformAccess
        ? null
        : (page.props.currentTeam?.slug ?? null);
    const userId = page.props.auth?.user?.id ?? 'anon';

    if (!team) {
        return null;
    }

    return <NotificationBellInner key={`${team}:${userId}`} team={team} />;
}

export default NotificationBell;
