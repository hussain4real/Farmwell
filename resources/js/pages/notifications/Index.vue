<script setup lang="ts">
import { Head, Link, usePage } from '@inertiajs/vue3';
import { Bell } from 'lucide-vue-next';
import { computed } from 'vue';
import EmptyState from '@/components/farm/EmptyState.vue';
import { Button } from '@/components/ui/button';
import { index, read, readAll } from '@/routes/notifications';

type InboxEntry = {
    id: number;
    title: string;
    createdAt: string;
    readAt: string | null;
};
defineProps<{
    notifications: {
        data: InboxEntry[];
        prev_page_url: string | null;
        next_page_url: string | null;
        current_page: number;
        last_page: number;
    };
    filter: 'all' | 'unread';
}>();
const page = usePage();
const team = computed(() => page.props.currentTeam?.slug ?? '');
const dateFormat = new Intl.DateTimeFormat(undefined, {
    dateStyle: 'medium',
    timeStyle: 'short',
});
</script>

<template>
    <div class="mx-auto w-full max-w-4xl space-y-5 p-4 md:p-6">
        <Head title="Notifications" />
        <header class="flex flex-wrap items-center justify-between gap-3">
            <h1 class="text-2xl font-semibold tracking-tight">Notifications</h1>
            <Button
                v-if="notifications.data.length"
                as-child
                variant="outline"
                size="sm"
            >
                <Link :href="readAll(team)" as="button" preserve-scroll
                    >Mark all as read</Link
                >
            </Button>
        </header>
        <nav aria-label="Filter notifications" class="flex gap-2">
            <Button
                v-for="choice in ['all', 'unread'] as const"
                :key="choice"
                as-child
                size="sm"
                :variant="filter === choice ? 'default' : 'outline'"
            >
                <Link
                    :href="index(team, { query: { filter: choice } })"
                    :aria-current="choice === filter ? 'page' : undefined"
                    class="capitalize"
                    >{{ choice }}</Link
                >
            </Button>
        </nav>
        <ul
            v-if="notifications.data.length"
            class="divide-y overflow-hidden rounded-xl border bg-card"
        >
            <li v-for="entry in notifications.data" :key="entry.id">
                <Link
                    as="button"
                    :href="read([team, entry.id])"
                    class="flex w-full items-baseline gap-3 px-4 py-4 text-left hover:bg-muted focus-visible:outline-offset-[-3px]"
                >
                    <span
                        aria-hidden="true"
                        class="size-2 shrink-0 rounded-full"
                        :class="entry.readAt ? 'bg-transparent' : 'bg-primary'"
                    />
                    <span class="flex flex-col gap-1">
                        <span
                            :class="
                                entry.readAt ? 'font-normal' : 'font-semibold'
                            "
                            ><span v-if="!entry.readAt" class="sr-only"
                                >Unread. </span
                            >{{ entry.title }}</span
                        >
                        <time
                            :datetime="entry.createdAt"
                            class="text-xs text-muted-foreground"
                            >{{
                                dateFormat.format(new Date(entry.createdAt))
                            }}</time
                        >
                    </span>
                </Link>
            </li>
        </ul>
        <EmptyState
            v-else
            :title="
                filter === 'unread'
                    ? 'No unread notifications'
                    : 'No notifications yet'
            "
            :description="
                filter === 'unread'
                    ? 'You’re all caught up.'
                    : 'Updates for this workspace will appear here.'
            "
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
