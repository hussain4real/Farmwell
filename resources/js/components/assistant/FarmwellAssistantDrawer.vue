<script setup lang="ts">
import { usePage } from '@inertiajs/vue3';
import { useMounted, useStorage } from '@vueuse/core';
import { Sparkles, X } from 'lucide-vue-next';
import {
    computed,
    defineAsyncComponent,
    nextTick,
    ref,
    useTemplateRef,
} from 'vue';
import { Badge } from '@/components/ui/badge';
import { Button, buttonVariants } from '@/components/ui/button';
import { cn } from '@/lib/utils';

const FarmwellAssistantSheet = defineAsyncComponent(
    () => import('@/components/assistant/FarmwellAssistantSheet.vue'),
);

const page = usePage();
const open = ref(false);
const hasOpened = ref(false);
const pendingCount = ref(0);
const mounted = useMounted();
const showFloatingShortcut = useStorage(
    'farmwell:assistant-floating-shortcut',
    true,
    undefined,
    { initOnMounted: true },
);
const headerLauncher = useTemplateRef<HTMLButtonElement>('headerLauncher');
let dialogOpener: HTMLButtonElement | null = null;

const shouldRenderDrawer = computed(
    () =>
        Boolean(page.props.currentTeam) &&
        !page.props.platformAccess &&
        page.props.currentTeamFeatures?.plan?.allowsAssistant === true &&
        page.component !== 'assistant/Index',
);

function openAssistant(event: MouseEvent): void {
    if (event.currentTarget instanceof HTMLButtonElement) {
        dialogOpener = event.currentTarget;
    }

    hasOpened.value = true;
    open.value = true;
}

function restoreLauncherFocus(event: Event): void {
    const launcher = dialogOpener?.isConnected
        ? dialogOpener
        : headerLauncher.value;
    dialogOpener = null;

    if (launcher) {
        event.preventDefault();
        launcher.focus({ preventScroll: true });
    }
}

async function dismissFloatingShortcut(): Promise<void> {
    showFloatingShortcut.value = false;
    await nextTick();
    headerLauncher.value?.focus({ preventScroll: true });
}
</script>

<template>
    <div
        v-if="shouldRenderDrawer"
        class="shrink-0"
        data-slot="farmwell-assistant"
    >
        <button
            ref="headerLauncher"
            type="button"
            aria-label="Ask Farmwell"
            title="Ask Farmwell"
            aria-haspopup="dialog"
            :aria-expanded="open"
            :class="
                cn(
                    buttonVariants({ variant: 'ghost', size: 'sm' }),
                    'relative min-h-11 min-w-11 gap-1.5 px-2 md:min-h-9',
                )
            "
            data-testid="open-farmwell-assistant"
            @click="openAssistant"
        >
            <Sparkles class="size-4" aria-hidden="true" />
            <span>Ask</span>
            <Badge
                v-if="pendingCount > 0"
                class="absolute -top-0.5 -right-0.5 min-w-4 justify-center rounded-full px-1 py-0 text-[10px]"
                aria-hidden="true"
            >
                {{ pendingCount }}
            </Badge>
        </button>

        <FarmwellAssistantSheet
            v-if="hasOpened"
            v-model:open="open"
            v-model:show-floating-shortcut="showFloatingShortcut"
            :mounted="mounted"
            @pending-count="pendingCount = $event"
            @close-auto-focus="restoreLauncherFocus"
        />

        <Teleport v-if="mounted && showFloatingShortcut" to="body">
            <div
                class="farmwell-assistant-floating fixed right-4 bottom-[calc(5.25rem+env(safe-area-inset-bottom))] z-40 flex items-center gap-1.5 md:right-6 md:bottom-6"
            >
                <Button
                    type="button"
                    size="lg"
                    class="min-h-11 rounded-full shadow-lg"
                    aria-label="Ask Farmwell"
                    aria-haspopup="dialog"
                    :aria-expanded="open"
                    data-testid="open-floating-farmwell-assistant"
                    @click="openAssistant"
                >
                    <Sparkles class="size-4" aria-hidden="true" />
                    <span>Ask Farmwell</span>
                    <Badge
                        v-if="pendingCount > 0"
                        variant="secondary"
                        class="ml-0.5 size-5 justify-center rounded-full p-0 text-[11px]"
                        aria-hidden="true"
                    >
                        {{ pendingCount }}
                    </Badge>
                </Button>
                <Button
                    type="button"
                    variant="outline"
                    size="icon"
                    class="size-11 rounded-full shadow-lg"
                    aria-label="Hide floating Ask Farmwell shortcut"
                    @click="dismissFloatingShortcut"
                >
                    <X class="size-4" aria-hidden="true" />
                </Button>
            </div>
        </Teleport>
    </div>
</template>

<style>
body:has(:focus-visible) .farmwell-assistant-floating:not(:focus-within) {
    pointer-events: none;
    opacity: 0;
}
</style>
