<script setup lang="ts">
import { router, usePage } from '@inertiajs/vue3';
import { Bell } from 'lucide-vue-next';
import {
    computed,
    defineAsyncComponent,
    onMounted,
    onUnmounted,
    ref,
    watch,
} from 'vue';
import { Button } from '@/components/ui/button';
import {
    subscribeNotificationSync,
    syncBrowserBadge,
} from '@/lib/notificationSync';
import { count } from '@/routes/notifications';

const NotificationBellPopover = defineAsyncComponent(
    () => import('@/components/notifications/NotificationBellPopover.vue'),
);

const page = usePage();
const team = computed(() =>
    page.props.platformAccess ? null : (page.props.currentTeam?.slug ?? null),
);
const unread = ref(0);
const open = ref(false);
const hasOpened = ref(false);
const bellContainerRef = ref<HTMLElement | null>(null);
const popoverRef = ref<{ fetchRecent?: () => Promise<void> } | null>(null);

let countAbort: AbortController | undefined;
let timer: number | undefined;
let stopNavigation: (() => void) | undefined;
let stopSync: (() => void) | undefined;

watch(unread, (value) => {
    syncBrowserBadge(value);
});

async function refreshCount(): Promise<void> {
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

function togglePopover(): void {
    hasOpened.value = true;
    open.value = !open.value;
}

watch(
    [team, () => page.props.auth?.user?.id],
    () => {
        countAbort?.abort();
        open.value = false;
        unread.value = 0;

        if (typeof document !== 'undefined') {
            void refreshCount();
        }
    },
    { flush: 'sync' },
);

onMounted(() => {
    requestAnimationFrame(() => {
        setTimeout(() => {
            void refreshCount();
        }, 0);
    });
    window.addEventListener('focus', refreshCount);
    document.addEventListener('visibilitychange', refreshCount);
    timer = window.setInterval(refreshCount, 60_000);
    stopNavigation = router.on('success', () => {
        void refreshCount();

        if (open.value) {
            void popoverRef.value?.fetchRecent?.();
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
            void popoverRef.value?.fetchRecent?.();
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
    syncBrowserBadge(0);
});
</script>

<template>
    <div v-if="team" ref="bellContainerRef" class="shrink-0">
        <Button
            type="button"
            variant="ghost"
            size="icon"
            class="relative shrink-0"
            aria-haspopup="dialog"
            :aria-expanded="open"
            :aria-label="
                unread
                    ? 'Notifications, ' + unread + ' unread'
                    : 'Notifications'
            "
            @click="togglePopover"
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

        <NotificationBellPopover
            v-if="hasOpened"
            ref="popoverRef"
            v-model:open="open"
            v-model:unread="unread"
            :team="team"
            :anchor-el="bellContainerRef"
        />
    </div>
</template>
