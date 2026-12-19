<script setup lang="ts">
import { Head } from '@inertiajs/vue3';
import {
    ExternalLink,
    MessageSquare,
    MessageSquarePlus,
    ShieldAlert,
    Sparkles,
    Sprout,
    Trash2,
} from 'lucide-vue-next';
import { nextTick, onMounted, ref, watch } from 'vue';
import AssistantComposer from '@/components/assistant/AssistantComposer.vue';
import AssistantMessageList from '@/components/assistant/AssistantMessageList.vue';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import {
    Select,
    SelectContent,
    SelectItem,
    SelectTrigger,
    SelectValue,
} from '@/components/ui/select';
import { useFarmwellAssistant } from '@/composables/useFarmwellAssistant';
import { dashboard } from '@/routes';
import { index as assistantIndex } from '@/routes/assistant';
import type { Team } from '@/types';

const props = defineProps<{
    initialConversationId?: string | null;
}>();

defineOptions({
    layout: (pageProps: { currentTeam?: Team | null }) => ({
        breadcrumbs: [
            {
                title: 'Dashboard',
                href: pageProps.currentTeam
                    ? dashboard(pageProps.currentTeam.slug)
                    : '/',
            },
            {
                title: 'AI Assistant',
                href: pageProps.currentTeam
                    ? assistantIndex(pageProps.currentTeam.slug)
                    : '/',
            },
        ],
    }),
});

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
    openActiveWorkspacePage,
    sendPrompt,
    resolveApproval,
    addAttachments,
    removeAttachment,
    copyMessageContent,
} = useFarmwellAssistant({
    scrollToBottom,
});

onMounted(() => {
    void loadHistory(props.initialConversationId ?? null);
});

watch(
    () => currentTeam.value?.slug,
    (nextSlug, prevSlug) => {
        if (nextSlug && nextSlug !== prevSlug) {
            void loadHistory(null);
        }
    },
);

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

function handleConversationSelect(value: unknown): void {
    if (typeof value === 'string' && value.length > 0) {
        void selectConversation(value);
    }
}

function formatUpdatedAt(iso: string | null): string {
    if (!iso) {
        return '';
    }

    const date = new Date(iso);

    if (Number.isNaN(date.getTime())) {
        return '';
    }

    return date.toLocaleDateString(undefined, {
        month: 'short',
        day: 'numeric',
    });
}
</script>

<template>
    <div
        class="flex h-[calc(100svh-4rem)] min-h-0 flex-1 flex-col lg:flex-row"
        data-testid="farmwell-assistant-page"
    >
        <Head title="AI Assistant" />

        <!-- Desktop conversation sidebar -->
        <aside
            class="hidden w-72 shrink-0 flex-col border-r border-border/80 bg-muted/20 lg:flex"
            aria-label="Assistant conversations"
        >
            <div
                class="flex items-center justify-between gap-2 border-b border-border/80 px-4 py-3.5"
            >
                <div class="flex min-w-0 items-center gap-2">
                    <div
                        class="flex size-7 shrink-0 items-center justify-center rounded-lg bg-primary/12 text-primary ring-1 ring-primary/20"
                    >
                        <Sparkles class="size-3.5" />
                    </div>
                    <div class="min-w-0">
                        <h1 class="truncate text-sm font-semibold">
                            Farmwell AI
                        </h1>
                        <p class="truncate text-[11px] text-muted-foreground">
                            {{ activeTeam?.name ?? currentTeam?.name }}
                        </p>
                    </div>
                </div>
                <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    class="h-8 gap-1.5 rounded-lg px-2.5 text-xs"
                    :disabled="streaming"
                    @click="startNewConversation"
                >
                    <MessageSquarePlus class="size-3.5" />
                    <span>New</span>
                </Button>
            </div>

            <div class="flex-1 space-y-1 overflow-y-auto p-2">
                <p
                    v-if="!loadingHistory && conversations.length === 0"
                    class="px-2 py-6 text-center text-xs text-muted-foreground"
                >
                    No past conversations yet.
                </p>

                <div
                    v-for="conversation in conversations"
                    :key="conversation.id"
                    class="group flex items-center gap-1 rounded-lg transition-colors"
                    :class="
                        conversation.id === activeConversationId
                            ? 'bg-primary/10 text-foreground'
                            : 'text-muted-foreground hover:bg-muted/60 hover:text-foreground'
                    "
                >
                    <button
                        type="button"
                        class="flex min-w-0 flex-1 items-center gap-2 px-2.5 py-2 text-left text-xs"
                        :disabled="streaming || loadingHistory || deleting"
                        @click="selectConversation(conversation.id)"
                    >
                        <MessageSquare
                            class="size-3.5 shrink-0 opacity-70"
                            aria-hidden="true"
                        />
                        <span class="min-w-0 flex-1 truncate font-medium">
                            {{ conversation.title || 'Untitled conversation' }}
                        </span>
                        <span
                            v-if="conversation.updated_at"
                            class="shrink-0 text-[10px] opacity-65"
                        >
                            {{ formatUpdatedAt(conversation.updated_at) }}
                        </span>
                    </button>
                    <Button
                        type="button"
                        variant="ghost"
                        size="icon-sm"
                        class="mr-1 size-6 shrink-0 text-muted-foreground opacity-0 transition-opacity group-hover:opacity-100 hover:text-destructive focus-visible:opacity-100"
                        title="Delete conversation"
                        :disabled="streaming || deleting"
                        @click="deleteConversation(conversation.id)"
                    >
                        <Trash2 class="size-3" />
                        <span class="sr-only">Delete conversation</span>
                    </Button>
                </div>
            </div>
        </aside>

        <!-- Main chat area -->
        <section class="flex min-h-0 min-w-0 flex-1 flex-col">
            <!-- Desktop context header -->
            <div
                class="hidden items-center justify-between gap-3 border-b border-border/80 bg-background/90 px-6 py-2.5 backdrop-blur-xs lg:flex"
            >
                <div class="flex min-w-0 items-center gap-2.5">
                    <Select
                        v-if="availableWorkspaces.length > 1"
                        :model-value="activeTeam?.slug ?? undefined"
                        :disabled="streaming || loadingHistory"
                        @update:model-value="handleWorkspaceSelect"
                    >
                        <SelectTrigger
                            aria-label="Assistant workspace"
                            size="sm"
                            class="h-8 w-auto max-w-xs gap-2 rounded-lg border-border/80 bg-card text-xs font-medium"
                        >
                            <Sprout class="size-3.5 shrink-0 text-primary" />
                            <SelectValue
                                :placeholder="
                                    activeTeam?.name ?? 'Select workspace'
                                "
                            />
                        </SelectTrigger>
                        <SelectContent>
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
                    <div
                        v-else
                        class="flex min-w-0 items-center gap-2 text-xs font-medium text-foreground"
                    >
                        <Sprout class="size-3.5 shrink-0 text-primary" />
                        <span class="truncate">{{
                            activeTeam?.name ?? currentTeam?.name
                        }}</span>
                    </div>

                    <Badge
                        v-if="pendingApprovals.length > 0"
                        variant="outline"
                        class="gap-1 border-amber-500/40 bg-amber-500/10 text-[11px] text-amber-800 dark:text-amber-200"
                    >
                        <ShieldAlert class="size-3" />
                        <span>
                            {{ pendingApprovals.length }} pending approval{{
                                pendingApprovals.length === 1 ? '' : 's'
                            }}
                        </span>
                    </Badge>
                </div>

                <span class="text-[11px] text-muted-foreground">
                    Changes always require approval
                </span>
            </div>

            <!-- Cross-workspace context banner -->
            <div
                v-if="isCrossWorkspaceContext && activeTeam && currentTeam"
                class="flex flex-wrap items-center justify-between gap-2 border-b border-primary/25 bg-primary/[0.07] px-4 py-2 text-xs lg:px-6"
                data-testid="assistant-cross-workspace-banner"
            >
                <div class="flex min-w-0 items-center gap-2 text-foreground">
                    <Sprout class="size-3.5 shrink-0 text-primary" />
                    <span class="truncate">
                        Answering in
                        <strong>{{ activeTeam.name }}</strong>
                    </span>
                </div>
                <div class="flex items-center gap-1.5">
                    <Button
                        type="button"
                        variant="outline"
                        size="sm"
                        class="h-7 gap-1 rounded-lg bg-background/90 px-2.5 text-[11px]"
                        :disabled="streaming"
                        @click="openActiveWorkspacePage"
                    >
                        <ExternalLink class="size-3" />
                        <span>Open workspace</span>
                    </Button>
                    <Button
                        type="button"
                        variant="ghost"
                        size="sm"
                        class="h-7 rounded-lg px-2.5 text-[11px] text-muted-foreground hover:text-foreground"
                        :disabled="streaming"
                        @click="
                            switchWorkspaceContext({
                                id: currentTeam.id,
                                name: currentTeam.name,
                                slug: currentTeam.slug,
                            })
                        "
                    >
                        Back to {{ currentTeam.name }}
                    </Button>
                </div>
            </div>

            <!-- Mobile / tablet header -->
            <div
                class="flex flex-col gap-2 border-b border-border/80 bg-linear-to-b from-primary/[0.06] to-transparent px-4 py-3 lg:hidden"
            >
                <div class="flex items-center justify-between gap-2">
                    <div class="flex min-w-0 items-center gap-2">
                        <div
                            class="flex size-7 shrink-0 items-center justify-center rounded-lg bg-primary/12 text-primary ring-1 ring-primary/20"
                        >
                            <Sparkles class="size-3.5" />
                        </div>
                        <div class="min-w-0">
                            <h1 class="truncate text-sm font-semibold">
                                Farmwell Assistant
                            </h1>
                            <p
                                class="truncate text-[11px] text-muted-foreground"
                            >
                                {{ activeTeam?.name ?? currentTeam?.name }} ·
                                Actions require approval
                            </p>
                        </div>
                    </div>
                    <div class="flex items-center gap-1">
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

                <Select
                    v-if="availableWorkspaces.length > 1"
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
                    <SelectContent class="max-w-[calc(100vw-2rem)]">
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

                <Select
                    v-if="conversations.length > 0"
                    :model-value="activeConversationId ?? undefined"
                    :disabled="streaming || loadingHistory || deleting"
                    @update:model-value="handleConversationSelect"
                >
                    <SelectTrigger
                        aria-label="Conversation history"
                        size="sm"
                        class="w-full rounded-lg border-input bg-background/85 text-xs font-medium text-foreground"
                    >
                        <SelectValue
                            placeholder="New conversation — or switch chat…"
                        />
                    </SelectTrigger>
                    <SelectContent class="max-w-[calc(100vw-2rem)]">
                        <SelectItem
                            v-for="conversation in conversations"
                            :key="conversation.id"
                            :value="conversation.id"
                            class="text-xs"
                        >
                            {{ conversation.title || 'Untitled conversation' }}
                        </SelectItem>
                    </SelectContent>
                </Select>
            </div>

            <div
                ref="messagesViewport"
                class="flex-1 overflow-y-auto px-4 py-6"
            >
                <div class="mx-auto w-full max-w-3xl">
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
                        variant="page"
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
            </div>

            <div class="mx-auto w-full max-w-3xl">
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
            </div>
        </section>
    </div>
</template>
