import { router } from '@inertiajs/react';
import { RefreshCw, Trash2, WifiOff } from 'lucide-react';
import { useCallback, useEffect, useRef, useState } from 'react';
import { toast } from 'sonner';
import { Button } from '@/components/ui/button';
import type { QueuedProductionLog } from '@/lib/offlineLogQueue';
import {
    OFFLINE_QUEUE_EVENT,
    getOfflineLogs,
    removeOfflineLog,
    syncOfflineLogs,
} from '@/lib/offlineLogQueue';

export function OfflineStatusBar() {
    const [isOnline, setIsOnline] = useState(true);
    const [queuedLogs, setQueuedLogs] = useState<QueuedProductionLog[]>([]);
    const [syncing, setSyncing] = useState(false);
    const syncingRef = useRef(false);

    const refreshState = useCallback(() => {
        setIsOnline(typeof navigator === 'undefined' ? true : navigator.onLine);
        setQueuedLogs(getOfflineLogs());
    }, []);

    const handleSync = useCallback(
        async (silentIfEmpty = false) => {
            if (
                syncingRef.current ||
                (typeof navigator !== 'undefined' && !navigator.onLine)
            ) {
                return;
            }

            if (getOfflineLogs().length === 0) {
                if (!silentIfEmpty) {
                    refreshState();
                }

                return;
            }

            syncingRef.current = true;
            setSyncing(true);

            try {
                const result = await syncOfflineLogs();
                refreshState();

                if (result.synced > 0) {
                    toast.success(
                        `Synced ${result.synced} offline farm log${result.synced === 1 ? '' : 's'}.`,
                    );
                    router.reload();
                }

                if (result.failed > 0) {
                    toast.error(
                        `${result.failed} queued log${result.failed === 1 ? '' : 's'} need attention before syncing.`,
                    );
                }
            } finally {
                syncingRef.current = false;
                setSyncing(false);
            }
        },
        [refreshState],
    );

    useEffect(() => {
        const initTimer = window.setTimeout(() => {
            refreshState();

            if (
                (typeof navigator === 'undefined' || navigator.onLine) &&
                getOfflineLogs().length > 0
            ) {
                void handleSync(true);
            }
        }, 0);

        const onOnline = () => {
            refreshState();
            void handleSync(true);
        };

        window.addEventListener('online', onOnline);
        window.addEventListener('offline', refreshState);
        window.addEventListener(OFFLINE_QUEUE_EVENT, refreshState);

        return () => {
            window.clearTimeout(initTimer);
            window.removeEventListener('online', onOnline);
            window.removeEventListener('offline', refreshState);
            window.removeEventListener(OFFLINE_QUEUE_EVENT, refreshState);
        };
    }, [handleSync, refreshState]);

    if (isOnline && queuedLogs.length === 0) {
        return null;
    }

    const erroredLogs = queuedLogs.filter((entry) => entry.lastError);

    return (
        <div
            className={`border-b px-4 py-2.5 text-xs sm:px-6 ${
                !isOnline
                    ? 'border-amber-300 bg-amber-50 text-amber-950 dark:border-amber-800 dark:bg-amber-950/40 dark:text-amber-200'
                    : 'border-emerald-200 bg-emerald-50/80 text-emerald-950 dark:border-emerald-900 dark:bg-emerald-950/30 dark:text-emerald-200'
            }`}
        >
            <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="flex items-center gap-2">
                    {!isOnline ? (
                        <WifiOff className="size-4 shrink-0" />
                    ) : (
                        <RefreshCw
                            className={`size-4 shrink-0 ${syncing ? 'animate-spin' : ''}`}
                        />
                    )}
                    <span className="font-medium">
                        {!isOnline
                            ? 'Offline mode — daily logs you record will queue on this device'
                            : `Back online — ${queuedLogs.length} queued log${queuedLogs.length === 1 ? '' : 's'} ready to sync`}
                    </span>
                </div>

                <div className="flex items-center gap-2">
                    {isOnline && queuedLogs.length > 0 && (
                        <Button
                            type="button"
                            size="sm"
                            variant="secondary"
                            className="h-7 px-2.5 text-xs"
                            disabled={syncing}
                            onClick={() => {
                                void handleSync(false);
                            }}
                        >
                            Sync now ({queuedLogs.length})
                        </Button>
                    )}
                </div>
            </div>

            {erroredLogs.length > 0 && (
                <ul className="mt-2 space-y-1">
                    {erroredLogs.map((item) => (
                        <li
                            key={item.id}
                            className="flex items-center justify-between gap-2 rounded-md bg-background/70 px-2.5 py-1 text-[11px] text-rose-700 dark:text-rose-300"
                        >
                            <span>
                                {item.label}: {item.lastError}
                            </span>
                            <button
                                type="button"
                                className="inline-flex items-center gap-1 font-medium underline"
                                onClick={() => removeOfflineLog(item.id)}
                            >
                                <Trash2 className="size-3" />
                                Dismiss
                            </button>
                        </li>
                    ))}
                </ul>
            )}
        </div>
    );
}

export default OfflineStatusBar;
