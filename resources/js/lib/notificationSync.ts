export type NotificationSyncPayload = {
    team: string;
    unreadCount?: number;
};

const CHANNEL_NAME = 'farmwell-notifications';
const STORAGE_KEY = 'farmwell:notifications-sync';

export function formatBadgeTitle(title: string, unreadCount: number): string {
    const baseTitle = title.replace(/^\(\d+\+?\)\s+/, '');

    if (unreadCount <= 0) {
        return baseTitle;
    }

    const badge = unreadCount > 99 ? '99+' : String(unreadCount);

    return `(${badge}) ${baseTitle}`;
}

export function syncBrowserBadge(unreadCount: number): void {
    if (typeof document !== 'undefined') {
        document.title = formatBadgeTitle(document.title, unreadCount);
    }

    if (typeof navigator === 'undefined') {
        return;
    }

    const nav = navigator as Navigator & {
        setAppBadge?: (count?: number) => Promise<void>;
        clearAppBadge?: () => Promise<void>;
    };

    if (unreadCount > 0 && typeof nav.setAppBadge === 'function') {
        void nav.setAppBadge(unreadCount).catch(() => {});
    } else if (unreadCount <= 0 && typeof nav.clearAppBadge === 'function') {
        void nav.clearAppBadge().catch(() => {});
    }
}

export function broadcastNotificationSync(
    payload: NotificationSyncPayload,
): void {
    if (typeof BroadcastChannel !== 'undefined') {
        try {
            const channel = new BroadcastChannel(CHANNEL_NAME);
            channel.postMessage(payload);
            channel.close();
        } catch {
            // Fall back to storage event below if BroadcastChannel fails.
        }
    }

    if (typeof localStorage !== 'undefined') {
        try {
            localStorage.setItem(
                STORAGE_KEY,
                JSON.stringify({ ...payload, ts: Date.now() }),
            );
        } catch {
            // Ignore private-mode storage restrictions.
        }
    }
}

export function subscribeNotificationSync(
    handler: (payload: NotificationSyncPayload) => void,
): () => void {
    let channel: BroadcastChannel | undefined;

    if (typeof BroadcastChannel !== 'undefined') {
        try {
            channel = new BroadcastChannel(CHANNEL_NAME);
            channel.addEventListener('message', (event: MessageEvent) => {
                const data = event.data as NotificationSyncPayload | undefined;

                if (data && typeof data.team === 'string') {
                    handler(data);
                }
            });
        } catch {
            channel = undefined;
        }
    }

    const onStorage = (event: StorageEvent) => {
        if (event.key !== STORAGE_KEY || !event.newValue) {
            return;
        }

        try {
            const parsed = JSON.parse(event.newValue) as
                NotificationSyncPayload | undefined;

            if (parsed && typeof parsed.team === 'string') {
                handler(parsed);
            }
        } catch {
            // Ignore malformed storage entries.
        }
    };

    if (typeof window !== 'undefined') {
        window.addEventListener('storage', onStorage);
    }

    return () => {
        channel?.close();

        if (typeof window !== 'undefined') {
            window.removeEventListener('storage', onStorage);
        }
    };
}
