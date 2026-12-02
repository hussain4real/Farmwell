<script setup lang="ts">
import { router, usePage } from '@inertiajs/vue3';
import { useMounted, useStorage } from '@vueuse/core';
import {
    Maximize2,
    MessageSquarePlus,
    Sparkles,
    Trash2,
    X,
} from 'lucide-vue-next';
import { computed, nextTick, ref, useTemplateRef, watch } from 'vue';
import AssistantComposer from '@/components/assistant/AssistantComposer.vue';
import AssistantMessageList from '@/components/assistant/AssistantMessageList.vue';
import { Badge } from '@/components/ui/badge';
import { Button, buttonVariants } from '@/components/ui/button';
import {
    Select,
    SelectContent,
    SelectItem,
    SelectTrigger,
    SelectValue,
} from '@/components/ui/select';
import {
    Sheet,
    SheetContent,
    SheetDescription,
    SheetHeader,
    SheetTitle,
    SheetTrigger,
} from '@/components/ui/sheet';
import { useFarmwellAssistant } from '@/composables/useFarmwellAssistant';
import { cn } from '@/lib/utils';
import assistant from '@/routes/assistant';

const page = usePage();
const open = ref(false);
const mounted = useMounted();
const showFloatingShortcut = useStorage(
    'farmwell:assistant-floating-shortcut',
    true,
    undefined,
    { initOnMounted: true },
);
const headerLauncher = useTemplateRef<HTMLButtonElement>('headerLauncher');
const messagesViewport = ref<HTMLElement | null>(null);
let dialogOpener: HTMLButtonElement | null = null;

const isDedicatedAssistantPage = computed(
    () => page.component === 'assistant/Index',
);

async function scrollToBottom(): Promise<void> {
    await nextTick();

    if (messagesViewport.value) {
        messagesViewport.value.scrollTop = messagesViewport.value.scrollHeight;
    }
}

const {
    currentTeam,
    canUseAssistant,
    loadingHistory,
    streaming,
    deleting,
    promptInput,
    errorMessage,
    conversations,
    activeConversationId,
    messages,
    pendingApprovals,
    approvalChoices,
    starterPrompts,
    followUpSuggestions,
    loadingSuggestions,
    pendingAttachments,
    copiedMessageId,
    canSend,
    loadHistory,
    startNewConversation,
    selectConversation,
    deleteConversation,
    sendPrompt,
    resolveApproval,
    addAttachments,
    removeAttachment,
    copyMessageContent,
} = useFarmwellAssistant({
    onScopeReset: () => {
        open.value = false;
    },
    scrollToBottom,
});

const shouldRenderDrawer = computed(
    () => canUseAssistant.value && !isDedicatedAssistantPage.value,
);

watch(open, (isOpen) => {
    if (isOpen && shouldRenderDrawer.value) {
        void loadHistory(activeConversationId.value);
    }
});

function handleConversationSelect(value: unknown): void {
    if (typeof value === 'string' && value.length > 0) {
        void selectConversation(value);
    }
}

function openFullPage(): void {
    const slug = currentTeam.value?.slug;

    if (!slug) {
        return;
    }

    const url = assistant.index(slug, {
        query: activeConversationId.value
            ? { conversation_id: activeConversationId.value }
            : {},
    }).url;

    open.value = false;
    router.visit(url);
}

function rememberLauncher(event: MouseEvent): void {
    if (event.currentTarget instanceof HTMLButtonElement) {
        dialogOpener = event.currentTarget;
    }
}

function openFromFloatingShortcut(event: MouseEvent): void {
    rememberLauncher(event);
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
        <Sheet v-model:open="open">
            <SheetTrigger as-child>
                <button
                    ref="headerLauncher"
                    type="button"
                    aria-label="Ask Farmwell"
                    title="Ask Farmwell"
                    :class="
                        cn(
                            buttonVariants({ variant: 'ghost', size: 'sm' }),
                            'relative min-h-11 min-w-11 gap-1.5 px-2 md:min-h-9',
                        )
                    "
                    data-testid="open-farmwell-assistant"
                    @click="rememberLauncher"
                >
                    <Sparkles class="size-4" aria-hidden="true" />
                    <span>Ask</span>
                    <Badge
                        v-if="pendingApprovals.length > 0"
                        class="absolute -top-0.5 -right-0.5 min-w-4 justify-center rounded-full px-1 py-0 text-[10px]"
                        aria-hidden="true"
                    >
                        {{ pendingApprovals.length }}
                    </Badge>
                </button>
            </SheetTrigger>
            <SheetContent
                side="right"
                class="flex h-full w-full flex-col gap-0 p-0 sm:max-w-lg"
                @close-auto-focus="restoreLauncherFocus"
            >
                <SheetHeader
                    class="border-b border-border/80 bg-linear-to-b from-primary/[0.07] to-transparent px-4 py-3.5 pr-12"
                >
                    <div class="flex items-center justify-between gap-2">
                        <div class="flex min-w-0 items-center gap-2.5">
                            <div
                                class="flex size-8 shrink-0 items-center justify-center rounded-xl bg-primary/12 text-primary ring-1 ring-primary/20"
                            >
                                <Sparkles class="size-4" />
                            </div>
                            <div class="min-w-0">
                                <SheetTitle class="text-base leading-tight">
                                    Farmwell Assistant
                                </SheetTitle>
                                <SheetDescription class="truncate text-xs">
                                    {{ currentTeam?.name }} · Actions require
                                    your approval
                                </SheetDescription>
                            </div>
                        </div>
                        <div class="flex items-center gap-1">
                            <Button
                                type="button"
                                variant="ghost"
                                size="icon-sm"
                                title="Open full page"
                                data-testid="assistant-open-full-page"
                                :disabled="streaming"
                                @click="openFullPage"
                            >
                                <Maximize2 class="size-4" />
                                <span class="sr-only">Open full page</span>
                            </Button>
                            <Button
                                type="button"
                                variant="ghost"
                                size="icon-sm"
                                title="New conversation"
                                :disabled="streaming"
                                @click="startNewConversation"
                            >
                                <MessageSquarePlus class="size-4" />
                                <span class="sr-only">New conversation</span>
                            </Button>
                            <Button
                                v-if="activeConversationId"
                                type="button"
                                variant="ghost"
                                size="icon-sm"
                                title="Delete conversation"
                                class="text-muted-foreground hover:text-destructive"
                                :disabled="streaming || deleting"
                                @click="deleteConversation()"
                            >
                                <Trash2 class="size-4" />
                                <span class="sr-only">Delete conversation</span>
                            </Button>
                        </div>
                    </div>

                    <div v-if="conversations.length > 0" class="mt-2.5">
                        <Select
                            :model-value="activeConversationId ?? undefined"
                            :disabled="streaming || loadingHistory || deleting"
                            @update:model-value="handleConversationSelect"
                        >
                            <SelectTrigger
                                aria-label="Conversation history"
                                size="sm"
                                data-testid="assistant-conversation-select"
                                class="w-full rounded-lg border-input bg-background/85 text-xs font-medium text-foreground"
                            >
                                <SelectValue
                                    placeholder="New conversation — or switch chat…"
                                />
                            </SelectTrigger>
                            <SelectContent
                                class="z-[60] max-w-[calc(100vw-2rem)] sm:max-w-[29rem]"
                            >
                                <SelectItem
                                    v-for="conversation in conversations"
                                    :key="conversation.id"
                                    :value="conversation.id"
                                    class="text-xs"
                                >
                                    {{
                                        conversation.title ||
                                        'Untitled conversation'
                                    }}
                                </SelectItem>
                            </SelectContent>
                        </Select>
                    </div>
                    <Button
                        v-if="mounted"
                        type="button"
                        variant="ghost"
                        size="sm"
                        class="mt-2 self-start text-xs text-muted-foreground"
                        @click="showFloatingShortcut = !showFloatingShortcut"
                    >
                        {{
                            showFloatingShortcut
                                ? 'Hide floating shortcut'
                                : 'Show floating shortcut'
                        }}
                    </Button>
                </SheetHeader>

                <div
                    ref="messagesViewport"
                    class="flex-1 overflow-y-auto px-4 py-4"
                >
                    <AssistantMessageList
                        :messages="messages"
                        :pending-approvals="pendingApprovals"
                        :approval-choices="approvalChoices"
                        :starter-prompts="starterPrompts"
                        :follow-up-suggestions="followUpSuggestions"
                        :loading-history="loadingHistory"
                        :loading-suggestions="loadingSuggestions"
                        :streaming="streaming"
                        :error-message="errorMessage"
                        :copied-message-id="copiedMessageId"
                        variant="drawer"
                        @select-prompt="sendPrompt($event)"
                        @copy-message="copyMessageContent"
                        @resolve-approval="resolveApproval"
                        @clear-approval="approvalChoices.delete($event)"
                    />
                </div>

                <AssistantComposer
                    v-model="promptInput"
                    :pending-attachments="pendingAttachments"
                    :pending-approvals-count="pendingApprovals.length"
                    :streaming="streaming"
                    :can-send="canSend"
                    @submit="sendPrompt()"
                    @add-files="addAttachments"
                    @remove-attachment="removeAttachment"
                />
            </SheetContent>
        </Sheet>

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
                    @click="openFromFloatingShortcut"
                >
                    <Sparkles class="size-4" aria-hidden="true" />
                    <span>Ask Farmwell</span>
                    <Badge
                        v-if="pendingApprovals.length > 0"
                        variant="secondary"
                        class="ml-0.5 size-5 justify-center rounded-full p-0 text-[11px]"
                        aria-hidden="true"
                    >
                        {{ pendingApprovals.length }}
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
