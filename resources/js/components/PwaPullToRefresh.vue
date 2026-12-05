<script setup lang="ts">
import { router } from '@inertiajs/vue3';
import { ArrowDown, LoaderCircle, RefreshCw } from 'lucide-vue-next';
import { computed, onMounted, onUnmounted, ref } from 'vue';
import { applyAppUpdate, checkForAppUpdate } from '@/lib/appUpdates';

const PULL_THRESHOLD = 72;
const MAX_PULL_DISTANCE = 112;

type StandaloneNavigator = Navigator & {
    standalone?: boolean;
};

const isTracking = ref(false);
const isRefreshing = ref(false);
const pullDistance = ref(0);
let startY = 0;
let stopWindowListeners: (() => void) | undefined;

const isReadyToRelease = computed(() => pullDistance.value >= PULL_THRESHOLD);
const isVisible = computed(() => isRefreshing.value || pullDistance.value > 12);
const indicatorOffset = computed(() =>
    isRefreshing.value ? 16 : Math.min(pullDistance.value - 28, 36),
);

function shouldEnableCustomPullToRefresh(): boolean {
    if (typeof window === 'undefined' || typeof navigator === 'undefined') {
        return false;
    }

    const iosStandalone =
        (navigator as StandaloneNavigator).standalone === true;
    const isAppleTouch =
        /iPad|iPhone|iPod/i.test(navigator.userAgent) ||
        (navigator.platform === 'MacIntel' && navigator.maxTouchPoints > 1);
    const isStandaloneDisplay = window.matchMedia?.(
        '(display-mode: standalone)',
    ).matches;

    return iosStandalone || (isStandaloneDisplay && isAppleTouch);
}

function hasOpenModalOrSheet(): boolean {
    return Boolean(
        document.querySelector(
            '[role="dialog"], dialog[open], [data-slot="sheet-content"][data-state="open"]',
        ),
    );
}

async function triggerRefresh(): Promise<void> {
    if (isRefreshing.value) {
        return;
    }

    isRefreshing.value = true;
    pullDistance.value = PULL_THRESHOLD;

    try {
        const hasUpdate = await checkForAppUpdate({
            force: true,
            prompt: false,
        });

        if (hasUpdate) {
            await applyAppUpdate();

            return;
        }
    } catch {
        // Fall through to reloading current Inertia props when offline/unavailable.
    }

    router.reload({
        onFinish: () => {
            isRefreshing.value = false;
            pullDistance.value = 0;
        },
    });
}

onMounted(() => {
    if (!shouldEnableCustomPullToRefresh()) {
        return;
    }

    const onTouchStart = (event: TouchEvent): void => {
        if (
            isRefreshing.value ||
            event.touches.length !== 1 ||
            window.scrollY > 0 ||
            hasOpenModalOrSheet()
        ) {
            isTracking.value = false;

            return;
        }

        startY = event.touches[0].clientY;
        isTracking.value = true;
        pullDistance.value = 0;
    };

    const onTouchMove = (event: TouchEvent): void => {
        if (!isTracking.value || event.touches.length !== 1) {
            return;
        }

        if (window.scrollY > 0) {
            isTracking.value = false;
            pullDistance.value = 0;

            return;
        }

        const delta = event.touches[0].clientY - startY;

        if (delta <= 0) {
            pullDistance.value = 0;

            return;
        }

        pullDistance.value = Math.min(delta * 0.55, MAX_PULL_DISTANCE);
    };

    const onTouchEnd = (): void => {
        if (!isTracking.value) {
            return;
        }

        isTracking.value = false;

        if (pullDistance.value >= PULL_THRESHOLD) {
            void triggerRefresh();

            return;
        }

        pullDistance.value = 0;
    };

    window.addEventListener('touchstart', onTouchStart, { passive: true });
    window.addEventListener('touchmove', onTouchMove, { passive: true });
    window.addEventListener('touchend', onTouchEnd, { passive: true });
    window.addEventListener('touchcancel', onTouchEnd, { passive: true });

    stopWindowListeners = () => {
        window.removeEventListener('touchstart', onTouchStart);
        window.removeEventListener('touchmove', onTouchMove);
        window.removeEventListener('touchend', onTouchEnd);
        window.removeEventListener('touchcancel', onTouchEnd);
    };
});

onUnmounted(() => {
    stopWindowListeners?.();
});
</script>

<template>
    <div
        v-if="isVisible"
        aria-live="polite"
        class="pointer-events-none fixed inset-x-0 top-[env(safe-area-inset-top)] z-50 flex justify-center transition-transform duration-150"
        :style="{ transform: `translateY(${indicatorOffset}px)` }"
    >
        <div
            class="flex items-center gap-2 rounded-full border bg-background/95 px-3.5 py-1.5 text-xs font-medium text-foreground shadow-md backdrop-blur-sm"
        >
            <LoaderCircle
                v-if="isRefreshing"
                class="size-3.5 animate-spin text-primary"
            />
            <RefreshCw
                v-else-if="isReadyToRelease"
                class="size-3.5 text-primary"
            />
            <ArrowDown v-else class="size-3.5 text-muted-foreground" />
            <span>
                {{
                    isRefreshing
                        ? 'Refreshing…'
                        : isReadyToRelease
                          ? 'Release to refresh'
                          : 'Pull to refresh'
                }}
            </span>
        </div>
    </div>
</template>
