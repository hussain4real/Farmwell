<script setup lang="ts">
import { router } from '@inertiajs/vue3';
import {
    ExternalLink,
    Maximize2,
    MessageSquarePlus,
    Sparkles,
    Sprout,
    Trash2,
} from 'lucide-vue-next';
import { nextTick, onMounted, ref, watch } from 'vue';
import AssistantComposer from '@/components/assistant/AssistantComposer.vue';
import AssistantMessageList from '@/components/assistant/AssistantMessageList.vue';
import { Button } from '@/components/ui/button';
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
} from '@/components/ui/sheet';
import { useFarmwellAssistant } from '@/composables/useFarmwellAssistant';
import assistant from '@/routes/assistant';

const props = defineProps<{
    open: boolean;
    mounted: boolean;
    showFloatingShortcut: boolean;
}>();

const emit = defineEmits<{
    'update:open': [value: boolean];
    'update:showFloatingShortcut': [value: boolean];
    'pending-count': [count: number];
    'close-auto-focus': [event: Event];
}>();

const messagesViewport = ref<HTMLElement | null>(null);

async function scrollToBottom(): Promise<void> {
    await nextTick();

    if (messagesViewport.value) {
        messagesViewport.value.scrollTop = messagesViewport.value.scrollHeight;
    }
}

const {
    currentTeam,
    activeTeam,
    availableWorkspaces,
    isCrossWorkspaceContext,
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
    switchWorkspaceContext,
    sendPrompt,
    resolveApproval,
    addAttachments,
    removeAttachment,
    copyMessageContent,
} = useFarmwellAssistant({
    onScopeReset: () => {
        emit('update:open', false);
    },
    scrollToBottom,
});

watch(
    () => pendingApprovals.value.length,
    (count) => emit('pending-count', count),
    { immediate: true },
);

watch(
    () => props.open,
    (isOpen) => {
        if (isOpen) {
            void loadHistory(activeConversationId.value);
        }
    },
);

onMounted(() => {
    if (props.open) {
        void loadHistory(activeConversationId.value);
    }
});

function handleConversationSelect(value: unknown): void {
    if (typeof value === 'string' && value.length > 0) {
        void selectConversation(value);
    }
}

function handleWorkspaceSelect(value: unknown): void {
    if (typeof value !== 'string' || !value) {
        return;
    }

    const target = availableWorkspaces.value.find(
        (workspace) => workspace.slug === value,
    );

    if (target && target.slug !== activeTeam.value?.slug) {
        void switchWorkspaceContext(target);
    }
}

function openFullPage(): void {
    const slug = activeTeam.value?.slug ?? currentTeam.value?.slug;

    if (!slug) {
        return;
    }

    const url = assistant.index(slug, {
        query: activeConversationId.value
            ? { conversation_id: activeConversationId.value }
            : {},
    }).url;

    emit('update:open', false);
    router.visit(url);
}
</script>

<template>
    <Sheet :open="open" @update:open="emit('update:open', $event)">
        <SheetContent
            side="right"
            class="flex h-full w-full flex-col gap-0 p-0 sm:max-w-lg"
            @close-auto-focus="emit('close-auto-focus', $event)"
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
                                {{ activeTeam?.name ?? currentTeam?.name }} ·
                                Actions require your approval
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

                <div v-if="availableWorkspaces.length > 1" class="mt-2.5">
                    <Select
                        :model-value="activeTeam?.slug ?? undefined"
                        :disabled="streaming || loadingHistory"
                        @update:model-value="handleWorkspaceSelect"
                    >
                        <SelectTrigger
                            aria-label="Assistant workspace"
                            size="sm"
                            class="w-full rounded-lg border-input bg-background/85 text-xs font-medium text-foreground"
                        >
                            <Sprout class="size-3.5 shrink-0 text-primary" />
                            <SelectValue
                                :placeholder="
                                    activeTeam?.name ?? 'Select workspace'
                                "
                            />
                        </SelectTrigger>
                        <SelectContent
                            class="z-[60] max-w-[calc(100vw-2rem)] sm:max-w-[29rem]"
                        >
                            <SelectItem
                                v-for="workspace in availableWorkspaces"
                                :key="workspace.id"
                                :value="workspace.slug"
                                class="text-xs"
                            >
                                {{ workspace.name }}
                            </SelectItem>
                        </SelectContent>
                    </Select>
                </div>

                <div
                    v-if="isCrossWorkspaceContext && activeTeam && currentTeam"
                    class="mt-2 flex flex-wrap items-center justify-between gap-2 rounded-lg border border-primary/25 bg-primary/[0.08] px-2.5 py-1.5 text-[11px]"
                >
                    <span class="truncate font-medium text-foreground">
                        Answering in {{ activeTeam.name }}
                    </span>
                    <div class="flex items-center gap-1">
                        <Button
                            type="button"
                            variant="outline"
                            size="sm"
                            class="h-6 gap-1 rounded px-2 text-[10.5px]"
                            :disabled="streaming"
                            @click="openFullPage"
                        >
                            <ExternalLink class="size-2.5" />
                            <span>Open</span>
                        </Button>
                        <Button
                            type="button"
                            variant="ghost"
                            size="sm"
                            class="h-6 rounded px-2 text-[10.5px] text-muted-foreground"
                            :disabled="streaming"
                            @click="
                                switchWorkspaceContext({
                                    id: currentTeam.id,
                                    name: currentTeam.name,
                                    slug: currentTeam.slug,
                                })
                            "
                        >
                            Reset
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
                    @click="
                        emit(
                            'update:showFloatingShortcut',
                            !showFloatingShortcut,
                        )
                    "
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
                    :active-workspace-name="activeTeam?.name ?? null"
                    :is-cross-workspace="isCrossWorkspaceContext"
                    :available-workspaces-count="availableWorkspaces.length"
                    variant="drawer"
                    @select-prompt="sendPrompt($event)"
                    @copy-message="copyMessageContent"
                    @resolve-approval="resolveApproval"
                    @clear-approval="approvalChoices.delete($event)"
                    @select-clarification-workspace="
                        (workspace, originalPrompt) =>
                            switchWorkspaceContext(workspace, {
                                rerunPrompt: originalPrompt,
                                lockWorkspace: true,
                            })
                    "
                    @switch-workspace="switchWorkspaceContext($event)"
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
</template>
