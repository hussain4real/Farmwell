<script setup lang="ts">
import { Head, Link, router, usePage } from '@inertiajs/vue3';
import { Bell, BellOff, Play, Settings } from 'lucide-vue-next';
import { computed } from 'vue';
import EmptyState from '@/components/farm/EmptyState.vue';
import NotificationItemRow from '@/components/notifications/NotificationItemRow.vue';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { broadcastNotificationSync } from '@/lib/notificationSync';
import {
    archive,
    index,
    readAll,
    snooze,
    toggleRead,
    unarchive,
    unsnooze,
} from '@/routes/notifications';
import {
    edit as editNotificationSettings,
    resume as resumeNotifications,
} from '@/routes/settings/notifications';
import type {
    NotificationEntry,
    NotificationFilter,
    SnoozePreset,
} from '@/types/ui';

const props = defineProps<{
    notifications: {
        data: NotificationEntry[];
        prev_page_url: string | null;
        next_page_url: string | null;
        current_page: number;
        last_page: number;
    };
    filter: NotificationFilter;
    category: 'all' | 'finance' | 'operations';
    counts: {
        unread: number;
        snoozed: number;
        archived: number;
    };
    pausedUntil: string | null;
}>();

const page = usePage();
const team = computed(() => page.props.currentTeam?.slug ?? '');

const dateFormat = new Intl.DateTimeFormat(undefined, {
    dateStyle: 'medium',
    timeStyle: 'short',
});

const emptyCopy = computed(() => {
    switch (props.filter) {
        case 'unread':
            return {
                title: 'No unread notifications',
                description: 'You’re all caught up.',
            };
        case 'snoozed':
            return {
                title: 'No snoozed notifications',
                description:
                    'Snoozed alerts return to your inbox at their scheduled time.',
            };
        case 'archived':
            return {
                title: 'No archived notifications',
                description:
                    'Archived updates are kept here if you ever need them again.',
            };
        default:
            return {
                title: 'No notifications yet',
                description: 'Updates for this workspace will appear here.',
            };
    }
});

const rowMode = computed(() => {
    if (props.filter === 'snoozed') {
        return 'snoozed';
    }

    if (props.filter === 'archived') {
        return 'archived';
    }

    return 'inbox';
});

function buildFilterUrl(
    nextFilter: NotificationFilter,
    nextCategory: 'all' | 'finance' | 'operations',
) {
    return index(team.value, {
        query: {
            filter: nextFilter,
            ...(nextCategory !== 'all' ? { category: nextCategory } : {}),
        },
    });
}

function postAction(url: string, data: Record<string, string> = {}) {
    router.post(url, data, {
        preserveScroll: true,
        onSuccess: () => {
            broadcastNotificationSync({ team: team.value });
        },
    });
}

function handleToggleRead(id: number) {
    postAction(toggleRead.url([team.value, id]));
}

function handleArchive(id: number) {
    postAction(archive.url([team.value, id]));
}

function handleUnarchive(id: number) {
    postAction(unarchive.url([team.value, id]));
}

function handleSnooze(id: number, preset: SnoozePreset) {
    postAction(snooze.url([team.value, id]), { preset });
}

function handleUnsnooze(id: number) {
    postAction(unsnooze.url([team.value, id]));
}

function handleResume() {
    router.delete(resumeNotifications.url(), { preserveScroll: true });
}
</script>

<template>
    <div class="mx-auto w-full max-w-4xl space-y-5 p-4 md:p-6">
        <Head title="Notifications" />

        <header class="flex flex-wrap items-center justify-between gap-3">
            <div>
                <h1 class="text-2xl font-semibold tracking-tight">
                    Notifications
                </h1>
                <p class="text-sm text-muted-foreground">
                    Stay on top of workspace approvals, farm tasks, and daily
                    digests.
                </p>
            </div>

            <div class="flex flex-wrap items-center gap-2">
                <Button
                    v-if="counts.unread > 0"
                    as-child
                    variant="outline"
                    size="sm"
                >
                    <Link
                        :href="readAll(team)"
                        as="button"
                        preserve-scroll
                        @success="
                            broadcastNotificationSync({
                                team,
                                unreadCount: 0,
                            })
                        "
                        >Mark all as read</Link
                    >
                </Button>
                <Button as-child variant="outline" size="sm">
                    <Link :href="editNotificationSettings()">
                        <Settings class="size-4" aria-hidden="true" />
                        Preferences
                    </Link>
                </Button>
            </div>
        </header>

        <div
            v-if="pausedUntil"
            role="status"
            class="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-amber-500/30 bg-amber-500/10 px-4 py-3 text-sm text-amber-900 dark:text-amber-200"
        >
            <span class="flex items-center gap-2">
                <BellOff class="size-4 shrink-0" aria-hidden="true" />
                <span>
                    Email and push notifications are paused until
                    <strong>{{
                        dateFormat.format(new Date(pausedUntil))
                    }}</strong>.
                </span>
            </span>
            <Button
                type="button"
                variant="outline"
                size="sm"
                @click="handleResume"
            >
                <Play class="size-3.5" aria-hidden="true" />
                Resume now
            </Button>
        </div>

        <div class="flex flex-wrap items-center justify-between gap-3">
            <nav aria-label="Filter notifications" class="flex flex-wrap gap-2">
                <Button
                    v-for="tab in [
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
                    ] as const"
                    :key="tab.key"
                    as-child
                    size="sm"
                    :variant="filter === tab.key ? 'default' : 'outline'"
                >
                    <Link
                        :href="buildFilterUrl(tab.key, category)"
                        :aria-current="tab.key === filter ? 'page' : undefined"
                    >
                        <span>{{ tab.label }}</span>
                        <Badge
                            v-if="tab.count"
                            variant="secondary"
                            class="ml-1 px-1.5 py-0 text-[10px]"
                        >
                            {{ tab.count }}
                        </Badge>
                    </Link>
                </Button>
            </nav>

            <nav
                aria-label="Filter by notification category"
                class="flex flex-wrap gap-1.5"
            >
                <Button
                    v-for="choice in [
                        { key: 'all', label: 'All categories' },
                        { key: 'finance', label: 'Finance' },
                        { key: 'operations', label: 'Farm operations' },
                    ] as const"
                    :key="choice.key"
                    as-child
                    size="sm"
                    :variant="category === choice.key ? 'secondary' : 'ghost'"
                >
                    <Link :href="buildFilterUrl(filter, choice.key)">
                        {{ choice.label }}
                    </Link>
                </Button>
            </nav>
        </div>

        <ul
            v-if="notifications.data.length"
            class="divide-y overflow-hidden rounded-xl border bg-card"
        >
            <NotificationItemRow
                v-for="entry in notifications.data"
                :key="entry.id"
                :entry="entry"
                :team="team"
                :mode="rowMode"
                @toggle-read="handleToggleRead"
                @archive="handleArchive"
                @unarchive="handleUnarchive"
                @snooze="handleSnooze"
                @unsnooze="handleUnsnooze"
            />
        </ul>

        <EmptyState
            v-else
            :title="emptyCopy.title"
            :description="emptyCopy.description"
            :icon="Bell"
        />

        <nav
            v-if="notifications.last_page > 1"
            aria-label="Notification pages"
            class="flex items-center justify-between gap-3"
        >
            <Button
                v-if="notifications.prev_page_url"
                as-child
                variant="outline"
                size="sm"
                ><Link :href="notifications.prev_page_url" rel="prev"
                    >Previous</Link
                ></Button
            >
            <span class="text-sm text-muted-foreground"
                >Page {{ notifications.current_page }} of
                {{ notifications.last_page }}</span
            >
            <Button
                v-if="notifications.next_page_url"
                as-child
                variant="outline"
                size="sm"
                ><Link :href="notifications.next_page_url" rel="next"
                    >Next</Link
                ></Button
            >
        </nav>
    </div>
</template>
