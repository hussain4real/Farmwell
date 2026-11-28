<script setup lang="ts">
import { Link, router, usePage } from '@inertiajs/vue3';
import { Bell } from 'lucide-vue-next';
import { computed, onMounted, onUnmounted, ref, watch } from 'vue';
import { Button } from '@/components/ui/button';
import { count, index } from '@/routes/notifications';

const page = usePage();
const team = computed(() =>
    page.props.platformAccess ? null : page.props.currentTeam?.slug,
);
const unread = ref(0);
let request: AbortController | undefined;
let timer: number | undefined;
let stopNavigation: (() => void) | undefined;

async function refresh() {
    if (!team.value || document.visibilityState !== 'visible') {
        return;
    }

    request?.abort();
    const controller = new AbortController();
    request = controller;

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

watch(
    [team, () => page.props.auth?.user?.id],
    () => {
        request?.abort();
        unread.value = 0;

        if (typeof document !== 'undefined') {
            void refresh();
        }
    },
    { flush: 'sync' },
);

onMounted(() => {
    void refresh();
    window.addEventListener('focus', refresh);
    document.addEventListener('visibilitychange', refresh);
    timer = window.setInterval(refresh, 60_000);
    stopNavigation = router.on('success', () => {
        void refresh();
    });
});

onUnmounted(() => {
    window.removeEventListener('focus', refresh);
    document.removeEventListener('visibilitychange', refresh);
    window.clearInterval(timer);
    stopNavigation?.();
    request?.abort();
});
</script>

<template>
    <Button v-if="team" variant="ghost" size="icon" as-child>
        <Link
            :href="index(team)"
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
        </Link>
    </Button>
</template>
