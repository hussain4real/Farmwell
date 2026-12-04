<script setup lang="ts">
import { Link, router, usePage } from '@inertiajs/vue3';
import {
    Bell,
    BellOff,
    CheckCheck,
    PauseCircle,
    Play,
    Settings,
} from 'lucide-vue-next';
import { computed, onMounted, onUnmounted, ref, watch } from 'vue';
import NotificationItemRow from '@/components/notifications/NotificationItemRow.vue';
import { Button } from '@/components/ui/button';
import {
    DropdownMenu,
    DropdownMenuContent,
    DropdownMenuItem,
    DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu';
import {
    Popover,
    PopoverContent,
    PopoverTrigger,
} from '@/components/ui/popover';
import { Skeleton } from '@/components/ui/skeleton';
import { showToast } from '@/lib/flashToast';
import {
    broadcastNotificationSync,
    subscribeNotificationSync,
    syncBrowserBadge,
} from '@/lib/notificationSync';
import { readXsrfToken } from '@/lib/offlineLogQueue';
import {
    archive,
    count,
    index,
    readAll,
    recent,
    snooze,
    toggleRead,
    unarchive,
    unsnooze,
} from '@/routes/notifications';
import {
    edit as editNotificationSettings,
    pause as pauseNotifications,
    resume as resumeNotifications,
} from '@/routes/settings/notifications';
import type {
    FlashToast,
    NotificationEntry,
    PausePreset,
    SnoozePreset,
} from '@/types/ui';

const page = usePage();
const team = computed(() =>
    page.props.platformAccess ? null : (page.props.currentTeam?.slug ?? null),
);
const unread = ref(0);
const open = ref(false);
const loading = ref(false);
const mutating = ref(false);
const filter = ref<'unread' | 'all'>('all');
const category = ref<'all' | 'finance' | 'operations'>('all');
const items = ref<NotificationEntry[]>([]);
const pausedUntil = ref<string | null>(null);

let countAbort: AbortController | undefined;
let feedAbort: AbortController | undefined;
let timer: number | undefined;
let stopNavigation: (() => void) | undefined;
let stopSync: (() => void) | undefined;

const pauseDateFormat = new Intl.DateTimeFormat(undefined, {
    month: 'short',
    day: 'numeric',
    hour: 'numeric',
    minute: '2-digit',
});

const pausePresets: Array<{ preset: PausePreset; label: string }> = [
    { preset: '30m', label: 'For 30 minutes' },
    { preset: '1h', label: 'For 1 hour' },
    { preset: '2h', label: 'For 2 hours' },
    { preset: 'tomorrow', label: 'Until tomorrow 9:00 AM' },
];

watch(unread, (value) => {
    syncBrowserBadge(value);
});

async function refreshCount() {
    if (!team.value || document.visibilityState !== 'visible') {
        return;
    }

    countAbort?.abort();
    const controller = new AbortController();
    countAbort = controller;

    try {
        const response = await fetch(count.url(team.value), {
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
            unread.value = data.unreadCount;
        }
    } catch {
        // Refresh on the next focus or interval when the network is available.
    }
}

async function fetchRecent() {
    if (!team.value) {
        return;
    }

    feedAbort?.abort();
    const controller = new AbortController();
    feedAbort = controller;
    loading.value = true;

    try {
        const response = await fetch(
            recent.url(team.value, {
                query: {
                    filter: filter.value,
                    category: category.value,
                },
            }),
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
            unread.value = data.unreadCount;
        }

        if (Array.isArray(data.notifications)) {
            items.value = data.notifications;
        }

        pausedUntil.value = data.pausedUntil ?? null;
    } catch {
        // Ignore transient network errors inside popover fetch.
    } finally {
        if (!controller.signal.aborted) {
            loading.value = false;
        }
    }
}

async function postJson(
    url: string,
    method: 'POST' | 'DELETE' = 'POST',
    body?: Record<string, unknown>,
): Promise<{
    unreadCount?: number;
    readAt?: string | null;
    pausedUntil?: string | null;
    toast?: FlashToast;
} | null> {
    mutating.value = true;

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

        return (await response.json()) as {
            unreadCount?: number;
            readAt?: string | null;
            pausedUntil?: string | null;
            toast?: FlashToast;
        };
    } catch {
        return null;
    } finally {
        mutating.value = false;
    }
}

function syncTeamCount(nextUnread?: number) {
    if (typeof nextUnread === 'number') {
        unread.value = nextUnread;
    }

    if (team.value) {
        broadcastNotificationSync({
            team: team.value,
            unreadCount: unread.value,
        });
    }
}

async function handleToggleRead(id: number) {
    if (!team.value) {
        return;
    }

    const result = await postJson(toggleRead.url([team.value, id]));

    if (!result) {
        return;
    }

    if (filter.value === 'unread' && result.readAt) {
        items.value = items.value.filter((item) => item.id !== id);
    } else {
        items.value = items.value.map((item) =>
            item.id === id ? { ...item, readAt: result.readAt ?? null } : item,
        );
    }

    syncTeamCount(result.unreadCount);
}

async function handleArchive(id: number) {
    if (!team.value) {
        return;
    }

    const currentTeam = team.value;
    const result = await postJson(archive.url([currentTeam, id]));

    if (!result) {
        return;
    }

    items.value = items.value.filter((item) => item.id !== id);
    syncTeamCount(result.unreadCount);

    if (result.toast) {
        showToast(result.toast, () => {
            void postJson(unarchive.url([currentTeam, id])).then((restored) => {
                if (restored) {
                    syncTeamCount(restored.unreadCount);

                    if (open.value) {
                        void fetchRecent();
                    }

                    if (restored.toast) {
                        showToast(restored.toast);
                    }
                }
            });
        });
    }
}

async function handleSnooze(id: number, preset: SnoozePreset) {
    if (!team.value) {
        return;
    }

    const currentTeam = team.value;
    const result = await postJson(snooze.url([currentTeam, id]), 'POST', {
        preset,
    });

    if (!result) {
        return;
    }

    items.value = items.value.filter((item) => item.id !== id);
    syncTeamCount(result.unreadCount);

    if (result.toast) {
        showToast(result.toast, () => {
            void postJson(unsnooze.url([currentTeam, id])).then((restored) => {
                if (restored) {
                    syncTeamCount(restored.unreadCount);

                    if (open.value) {
                        void fetchRecent();
                    }

                    if (restored.toast) {
                        showToast(restored.toast);
                    }
                }
            });
        });
    }
}

async function handleReadAll() {
    if (!team.value) {
        return;
    }

    const result = await postJson(readAll.url(team.value));

    if (!result) {
        return;
    }

    if (filter.value === 'unread') {
        items.value = [];
    } else {
        const nowIso = new Date().toISOString();
        items.value = items.value.map((item) => ({
            ...item,
            readAt: item.readAt ?? nowIso,
        }));
    }

    syncTeamCount(result.unreadCount);

    if (result.toast) {
        showToast(result.toast);
    }
}

async function handlePause(preset: PausePreset) {
    const result = await postJson(pauseNotifications.url(), 'POST', { preset });

    if (!result) {
        return;
    }

    pausedUntil.value = result.pausedUntil ?? null;

    if (result.toast) {
        showToast(result.toast, () => {
            void handleResume();
        });
    }
}

async function handleResume() {
    const result = await postJson(resumeNotifications.url(), 'DELETE');

    if (!result) {
        return;
    }

    pausedUntil.value = null;

    if (result.toast) {
        showToast(result.toast);
    }
}

watch(
    [team, () => page.props.auth?.user?.id],
    () => {
        countAbort?.abort();
        feedAbort?.abort();
        open.value = false;
        items.value = [];
        unread.value = 0;

        if (typeof document !== 'undefined') {
            void refreshCount();
        }
    },
    { flush: 'sync' },
);

watch([open, filter, category], ([isOpen]) => {
    if (isOpen) {
        void fetchRecent();
    }
});

onMounted(() => {
    void refreshCount();
    window.addEventListener('focus', refreshCount);
    document.addEventListener('visibilitychange', refreshCount);
    timer = window.setInterval(refreshCount, 60_000);
    stopNavigation = router.on('success', () => {
        void refreshCount();

        if (open.value) {
            void fetchRecent();
        }
    });
    stopSync = subscribeNotificationSync((payload) => {
        if (payload.team !== team.value) {
            return;
        }

        if (typeof payload.unreadCount === 'number') {
            unread.value = payload.unreadCount;
        } else {
            void refreshCount();
        }

        if (open.value) {
            void fetchRecent();
        }
    });
});

onUnmounted(() => {
    window.removeEventListener('focus', refreshCount);
    document.removeEventListener('visibilitychange', refreshCount);
    window.clearInterval(timer);
    stopNavigation?.();
    stopSync?.();
    countAbort?.abort();
    feedAbort?.abort();
    syncBrowserBadge(0);
});
</script>

<template>
    <div v-if="team" class="shrink-0">
        <Popover v-model:open="open">
            <PopoverTrigger as-child>
                <Button
                    type="button"
                    variant="ghost"
                    size="icon"
                    class="relative shrink-0"
                    :aria-label="
                        unread
                            ? 'Notifications, ' + unread + ' unread'
                            : 'Notifications'
                    "
                >
                    <Bell class="size-5" aria-hidden="true" />
                    <span
                        v-if="unread"
                        aria-hidden="true"
                        class="absolute -top-1 -right-1 min-w-4 rounded-full bg-primary px-1 text-center text-[10px] leading-4 font-semibold text-primary-foreground"
                    >
                        {{ unread > 99 ? '99+' : unread }}
                    </span>
                </Button>
            </PopoverTrigger>

            <PopoverContent
                align="end"
                :side-offset="8"
                class="w-[min(25rem,calc(100vw-1rem))] overflow-hidden p-0"
            >
                <div
                    class="flex items-center justify-between gap-2 border-b px-4 py-3"
                >
                    <div class="flex items-center gap-2">
                        <h2 class="text-sm font-semibold">Notifications</h2>
                        <span
                            v-if="unread"
                            class="rounded-full bg-primary/10 px-2 py-0.5 text-xs font-medium text-primary"
                        >
                            {{ unread }} unread
                        </span>
                    </div>

                    <div class="flex items-center gap-1">
                        <Button
                            v-if="unread > 0"
                            type="button"
                            variant="ghost"
                            size="sm"
                            class="h-7 px-2 text-xs"
                            :disabled="mutating"
                            @click="handleReadAll"
                        >
                            <CheckCheck class="size-3.5" aria-hidden="true" />
                            Mark all read
                        </Button>
                        <Button
                            as-child
                            variant="ghost"
                            size="icon-sm"
                            title="Notification settings"
                        >
                            <Link
                                :href="editNotificationSettings()"
                                aria-label="Notification settings"
                                @click="open = false"
                            >
                                <Settings class="size-4" aria-hidden="true" />
                            </Link>
                        </Button>
                    </div>
                </div>

                <div
                    v-if="pausedUntil"
                    class="flex items-center justify-between gap-2 border-b bg-amber-500/10 px-4 py-2 text-xs text-amber-800 dark:text-amber-200"
                >
                    <span class="flex items-center gap-1.5">
                        <BellOff class="size-3.5 shrink-0" aria-hidden="true" />
                        Paused until
                        {{ pauseDateFormat.format(new Date(pausedUntil)) }}
                    </span>
                    <button
                        type="button"
                        class="inline-flex items-center gap-1 font-semibold underline underline-offset-2 hover:no-underline"
                        :disabled="mutating"
                        @click="handleResume"
                    >
                        <Play class="size-3" aria-hidden="true" />
                        Resume
                    </button>
                </div>

                <div
                    class="flex flex-wrap items-center justify-between gap-2 border-b bg-muted/30 px-3 py-2"
                >
                    <div
                        class="inline-flex rounded-lg bg-muted p-0.5 text-xs font-medium"
                        role="group"
                        aria-label="Filter notification status"
                    >
                        <button
                            v-for="tab in ['all', 'unread'] as const"
                            :key="tab"
                            type="button"
                            class="rounded-md px-2.5 py-1 capitalize transition-colors"
                            :class="
                                filter === tab
                                    ? 'bg-background text-foreground shadow-xs'
                                    : 'text-muted-foreground hover:text-foreground'
                            "
                            @click="filter = tab"
                        >
                            {{ tab }}
                        </button>
                    </div>

                    <div
                        class="flex items-center gap-1 text-xs"
                        role="group"
                        aria-label="Filter notification category"
                    >
                        <button
                            v-for="choice in [
                                { key: 'all', label: 'All' },
                                { key: 'finance', label: 'Finance' },
                                { key: 'operations', label: 'Ops' },
                            ] as const"
                            :key="choice.key"
                            type="button"
                            class="rounded-md px-2 py-1 transition-colors"
                            :class="
                                category === choice.key
                                    ? 'bg-primary/10 font-medium text-primary'
                                    : 'text-muted-foreground hover:text-foreground'
                            "
                            @click="category = choice.key"
                        >
                            {{ choice.label }}
                        </button>
                    </div>
                </div>

                <div class="max-h-[22rem] overflow-y-auto">
                    <div
                        v-if="loading && !items.length"
                        class="space-y-3 p-4"
                        aria-busy="true"
                    >
                        <div
                            v-for="n in 3"
                            :key="n"
                            class="flex items-start gap-3"
                        >
                            <Skeleton class="size-8 shrink-0 rounded-lg" />
                            <div class="flex-1 space-y-2">
                                <Skeleton class="h-3.5 w-3/4" />
                                <Skeleton class="h-3 w-1/2" />
                            </div>
                        </div>
                    </div>

                    <ul v-else-if="items.length" class="divide-y">
                        <NotificationItemRow
                            v-for="entry in items"
                            :key="entry.id"
                            :entry="entry"
                            :team="team"
                            compact
                            :busy="mutating"
                            @toggle-read="handleToggleRead"
                            @archive="handleArchive"
                            @snooze="handleSnooze"
                            @navigate="open = false"
                        />
                    </ul>

                    <div
                        v-else
                        class="flex flex-col items-center justify-center px-4 py-10 text-center"
                    >
                        <Bell
                            class="mb-2 size-6 text-muted-foreground/60"
                            aria-hidden="true"
                        />
                        <p class="text-sm font-medium">
                            {{
                                filter === 'unread'
                                    ? 'You’re all caught up'
                                    : 'No notifications yet'
                            }}
                        </p>
                        <p class="mt-0.5 text-xs text-muted-foreground">
                            {{
                                filter === 'unread'
                                    ? 'No unread alerts in this view.'
                                    : 'Updates for this workspace will appear here.'
                            }}
                        </p>
                    </div>
                </div>

                <div
                    class="flex items-center justify-between gap-2 border-t bg-muted/20 px-4 py-2.5 text-xs"
                >
                    <Link
                        :href="index(team)"
                        class="font-medium text-primary hover:underline"
                        @click="open = false"
                    >
                        View all notifications
                    </Link>

                    <DropdownMenu v-if="!pausedUntil">
                        <DropdownMenuTrigger as-child>
                            <Button
                                type="button"
                                variant="ghost"
                                size="sm"
                                class="h-7 px-2 text-xs text-muted-foreground"
                                :disabled="mutating"
                            >
                                <PauseCircle
                                    class="size-3.5"
                                    aria-hidden="true"
                                />
                                Pause alerts
                            </Button>
                        </DropdownMenuTrigger>
                        <DropdownMenuContent align="end" class="w-48">
                            <DropdownMenuItem
                                v-for="option in pausePresets"
                                :key="option.preset"
                                @select="handlePause(option.preset)"
                            >
                                {{ option.label }}
                            </DropdownMenuItem>
                        </DropdownMenuContent>
                    </DropdownMenu>
                </div>
            </PopoverContent>
        </Popover>
    </div>
</template>
