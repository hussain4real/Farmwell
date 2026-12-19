<script setup lang="ts">
import {
    AlertCircle,
    ArrowUpRight,
    Check,
    CheckCircle2,
    Copy,
    CornerDownRight,
    FileText,
    Loader2,
    Sparkles,
    Sprout,
    XCircle,
} from 'lucide-vue-next';
import { computed } from 'vue';
import AssistantApprovalCard from '@/components/assistant/AssistantApprovalCard.vue';
import type {
    AssistantApprovalDecision,
    PendingApprovalItem,
} from '@/components/assistant/AssistantApprovalCard.vue';
import AssistantInputCard from '@/components/assistant/AssistantInputCard.vue';
import AssistantMessageContent from '@/components/assistant/AssistantMessageContent.vue';
import AssistantWorkspaceCard from '@/components/assistant/AssistantWorkspaceCard.vue';
import { Alert, AlertDescription } from '@/components/ui/alert';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import type {
    AssistantMessage,
    AssistantWorkspaceOption,
} from '@/composables/useFarmwellAssistant';

const props = withDefaults(
    defineProps<{
        messages: AssistantMessage[];
        pendingApprovals: PendingApprovalItem[];
        approvalChoices: Map<string, AssistantApprovalDecision>;
        starterPrompts: string[];
        followUpSuggestions: string[];
        loadingHistory: boolean;
        loadingSuggestions: boolean;
        streaming: boolean;
        errorMessage: string | null;
        copiedMessageId: string | null;
        activeWorkspaceName?: string | null;
        isCrossWorkspace?: boolean;
        availableWorkspacesCount?: number;
        variant?: 'drawer' | 'page';
    }>(),
    {
        activeWorkspaceName: null,
        isCrossWorkspace: false,
        availableWorkspacesCount: 1,
        variant: 'drawer',
    },
);

const emit = defineEmits<{
    selectPrompt: [prompt: string];
    copyMessage: [id: string, text: string];
    resolveApproval: [id: string, decision: AssistantApprovalDecision];
    clearApproval: [id: string];
    selectClarificationWorkspace: [
        workspace: AssistantWorkspaceOption,
        originalPrompt: string,
    ];
    switchWorkspace: [workspace: AssistantWorkspaceOption];
}>();

const TOOL_DISPLAY_LABELS: Record<string, string> = {
    ListPendingApprovalsTool: 'Pending approvals',
    GetFinanceSummaryTool: 'Finance summary',
    GetInvestorSummaryTool: 'Investor summary',
    GetWorkspaceOverviewTool: 'Workspace overview',
    QueryWorkspaceTool: 'Workspace search',
    RecordExpenseTool: 'Record expense',
    CorrectExpenseTool: 'Correct expense',
    RecordFarmActivityTool: 'Record farm activity',
    RecordDailyLogTool: 'Record daily log',
    CreateFundingPhaseTool: 'Funding request',
    RecordFundingReleaseTool: 'Funding release',
    UpdateAgreementFundingTool: 'Agreement funding',
    UpdateFundingRequestTool: 'Update funding request',
    DecideApprovalRequestTool: 'Approval decision',
    ReplyToClarificationTool: 'Clarification reply',
};

function formatToolName(name: string): string {
    if (TOOL_DISPLAY_LABELS[name]) {
        return TOOL_DISPLAY_LABELS[name];
    }

    return name
        .replace(/Tool$/, '')
        .replace(/([a-z])([A-Z])/g, '$1 $2')
        .trim();
}

function activeToolLabel(message: AssistantMessage): string {
    const running = [...message.tool_calls]
        .reverse()
        .find((call) => !call.answered);

    if (!running) {
        return 'Thinking…';
    }

    return `Checking ${formatToolName(running.name).toLowerCase()}…`;
}

function hasLaterUserMessage(messageIndex: number): boolean {
    return props.messages
        .slice(messageIndex + 1)
        .some((item) => item.role === 'user');
}

const showFollowUpSection = computed(() => {
    if (
        props.streaming ||
        props.loadingHistory ||
        props.pendingApprovals.length > 0 ||
        props.messages.length === 0
    ) {
        return false;
    }

    const latest = props.messages[props.messages.length - 1];

    if (!latest || latest.role !== 'assistant' || latest.input_form) {
        return false;
    }

    return props.loadingSuggestions || props.followUpSuggestions.length > 0;
});
</script>

<template>
    <div class="space-y-5">
        <div v-if="loadingHistory && messages.length === 0" class="space-y-3">
            <div class="h-12 w-3/4 animate-pulse rounded-xl bg-muted" />
            <div class="ml-auto h-10 w-2/3 animate-pulse rounded-xl bg-muted" />
        </div>

        <div
            v-else-if="messages.length === 0"
            class="space-y-4"
            :class="variant === 'page' ? 'py-8' : 'py-3'"
        >
            <div
                class="rounded-2xl border border-primary/15 bg-linear-to-br from-primary/[0.07] via-card to-card p-4 text-xs leading-relaxed text-muted-foreground shadow-xs"
                :class="variant === 'page' ? 'p-6 text-sm' : ''"
            >
                <div
                    class="mb-1.5 flex flex-wrap items-center justify-between gap-2 font-medium text-foreground"
                >
                    <span class="flex items-center gap-1.5">
                        <Sparkles class="size-3.5 text-primary" />
                        <span>Workspace Copilot</span>
                    </span>
                    <Badge
                        v-if="activeWorkspaceName"
                        variant="outline"
                        class="gap-1 border-primary/25 bg-background/80 text-[10.5px] font-medium text-foreground"
                    >
                        <Sprout
                            class="size-3 text-primary"
                            aria-hidden="true"
                        />
                        <span>{{ activeWorkspaceName }}</span>
                    </Badge>
                </div>
                Ask about your farm operations, finance ledger, funding phases,
                or investor portal—or attach a receipt photo, PDF, or CSV to
                extract and record details.
                <template v-if="availableWorkspacesCount > 1">
                    You can also ask about any of your other authorized farms by
                    name right in this chat.
                </template>
                Whenever a change is ready to save, you&apos;ll get Approve and
                Decline buttons first.
            </div>

            <div v-if="starterPrompts.length > 0" class="space-y-2">
                <p
                    class="text-[11px] font-medium tracking-wide text-muted-foreground uppercase"
                >
                    Try asking
                </p>
                <div
                    :class="
                        variant === 'page'
                            ? 'grid gap-2.5 sm:grid-cols-2'
                            : 'flex flex-col gap-2'
                    "
                >
                    <Button
                        v-for="prompt in starterPrompts"
                        :key="prompt"
                        type="button"
                        variant="outline"
                        size="sm"
                        class="group h-auto items-start justify-between gap-2 rounded-xl border-border/80 bg-card/70 px-3.5 py-2.5 text-left text-xs font-medium whitespace-normal transition-colors hover:border-primary/40 hover:bg-primary/[0.06]"
                        :disabled="streaming"
                        @click="emit('selectPrompt', prompt)"
                    >
                        <span>{{ prompt }}</span>
                        <ArrowUpRight
                            class="mt-0.5 size-3.5 shrink-0 text-muted-foreground/70 transition-transform group-hover:translate-x-0.5 group-hover:-translate-y-0.5 group-hover:text-primary"
                            aria-hidden="true"
                        />
                    </Button>
                </div>
            </div>
        </div>

        <div
            v-for="(message, messageIndex) in messages"
            :key="message.id"
            class="flex flex-col gap-2"
            :class="message.role === 'user' ? 'items-end' : 'items-start'"
        >
            <div
                v-if="message.role === 'user'"
                class="flex max-w-[85%] flex-col items-end gap-2"
            >
                <div
                    v-if="message.attachments.length > 0"
                    class="flex flex-wrap justify-end gap-2"
                    data-testid="assistant-message-attachments"
                >
                    <template
                        v-for="(att, attIndex) in message.attachments"
                        :key="`${message.id}-att-${att.index ?? attIndex}`"
                    >
                        <a
                            v-if="att.kind === 'image' && att.url"
                            :href="att.url"
                            target="_blank"
                            rel="noopener noreferrer"
                            class="group overflow-hidden rounded-xl border border-border/80 bg-card shadow-xs transition hover:border-primary/50"
                            :title="att.name"
                        >
                            <img
                                :src="att.url"
                                :alt="att.name"
                                class="h-24 w-24 object-cover transition group-hover:scale-[1.03]"
                            />
                        </a>
                        <a
                            v-else-if="att.url"
                            :href="att.url"
                            target="_blank"
                            rel="noopener noreferrer"
                            class="inline-flex max-w-56 items-center gap-1.5 rounded-xl border border-border/80 bg-card px-2.5 py-1.5 text-xs font-medium text-foreground shadow-xs transition hover:border-primary/50"
                            :title="att.name"
                        >
                            <FileText class="size-3.5 shrink-0 text-primary" />
                            <span class="truncate">{{ att.name }}</span>
                        </a>
                        <span
                            v-else
                            class="inline-flex max-w-56 items-center gap-1.5 rounded-xl border border-border/80 bg-card px-2.5 py-1.5 text-xs font-medium text-foreground shadow-xs"
                        >
                            <FileText class="size-3.5 shrink-0 text-primary" />
                            <span class="truncate">{{ att.name }}</span>
                        </span>
                    </template>
                </div>

                <div
                    v-if="message.content"
                    class="rounded-2xl rounded-br-sm bg-primary px-3.5 py-2.5 text-sm leading-relaxed font-medium whitespace-pre-wrap text-primary-foreground shadow-xs"
                >
                    {{ message.content }}
                </div>

                <span
                    v-if="message.reaction"
                    data-testid="assistant-user-reaction"
                    class="-mt-1.5 mr-1 inline-flex items-center rounded-full border border-border/80 bg-card px-2 py-0.5 text-xs leading-none shadow-xs"
                    :aria-label="`Assistant reacted with ${message.reaction}`"
                >
                    {{ message.reaction }}
                </span>
            </div>

            <template v-else>
                <div
                    class="flex w-full max-w-[96%] items-center justify-between gap-2 px-0.5"
                >
                    <div class="flex flex-wrap items-center gap-1.5">
                        <span
                            class="inline-flex items-center gap-1 text-[11px] font-medium text-muted-foreground"
                        >
                            <Sparkles class="size-3 text-primary" />
                            <span>Farmwell AI</span>
                        </span>

                        <Badge
                            v-if="
                                message.switched_from && message.workspace_name
                            "
                            variant="outline"
                            class="gap-1 rounded-full border-primary/35 bg-primary/10 px-2 py-0 text-[10.5px] font-medium text-primary"
                            data-testid="assistant-workspace-switched-badge"
                        >
                            <Sprout class="size-2.5" aria-hidden="true" />
                            <span
                                >Switched to {{ message.workspace_name }}</span
                            >
                        </Badge>
                        <Badge
                            v-else-if="message.workspace_name"
                            variant="outline"
                            class="gap-1 rounded-full border-border/75 bg-muted/40 px-2 py-0 text-[10.5px] font-normal text-muted-foreground"
                        >
                            <Sprout class="size-2.5" aria-hidden="true" />
                            <span>{{ message.workspace_name }}</span>
                        </Badge>

                        <Badge
                            v-for="call in message.tool_calls"
                            :key="call.id || call.name"
                            variant="outline"
                            class="gap-1 rounded-full border-border/70 bg-muted/40 px-2 py-0 text-[11px] font-normal"
                            :class="
                                call.answered && !call.denied && call.successful
                                    ? 'border-emerald-500/30 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300'
                                    : call.denied || !call.successful
                                      ? 'border-destructive/30 bg-destructive/10 text-destructive'
                                      : ''
                            "
                        >
                            <Loader2
                                v-if="streaming && !call.answered"
                                class="size-2.5 animate-spin"
                            />
                            <XCircle
                                v-else-if="call.denied || !call.successful"
                                class="size-2.5"
                            />
                            <CheckCircle2 v-else class="size-2.5" />
                            <span>{{ formatToolName(call.name) }}</span>
                        </Badge>
                    </div>

                    <Button
                        v-if="message.content && !streaming"
                        type="button"
                        variant="ghost"
                        size="icon-sm"
                        class="size-6 rounded-md text-muted-foreground hover:text-foreground"
                        :title="
                            copiedMessageId === message.id
                                ? 'Copied'
                                : 'Copy response'
                        "
                        @click="
                            emit('copyMessage', message.id, message.content)
                        "
                    >
                        <Check
                            v-if="copiedMessageId === message.id"
                            class="size-3 text-emerald-600 dark:text-emerald-400"
                        />
                        <Copy v-else class="size-3" />
                        <span class="sr-only">Copy response</span>
                    </Button>
                </div>

                <div
                    v-if="message.content"
                    class="w-full max-w-[96%] rounded-2xl rounded-tl-sm border border-border/75 bg-card/95 px-4 py-3.5 shadow-xs dark:bg-card/85"
                >
                    <AssistantMessageContent :content="message.content" />
                </div>

                <div
                    v-else-if="
                        streaming &&
                        !message.input_form &&
                        !message.workspace_action
                    "
                    class="flex items-center gap-2 rounded-2xl rounded-tl-sm border border-border/70 bg-card/70 px-3.5 py-2.5 text-xs text-muted-foreground"
                >
                    <Loader2 class="size-3.5 animate-spin text-primary" />
                    <span>{{ activeToolLabel(message) }}</span>
                </div>

                <AssistantWorkspaceCard
                    v-if="message.workspace_action"
                    :action="message.workspace_action"
                    :disabled="streaming"
                    @select-workspace="
                        (workspace, originalPrompt) =>
                            emit(
                                'selectClarificationWorkspace',
                                workspace,
                                originalPrompt,
                            )
                    "
                    @switch-workspace="emit('switchWorkspace', $event)"
                />

                <AssistantInputCard
                    v-if="message.input_form"
                    :form-id="message.id"
                    :form="message.input_form"
                    :workspace-name="
                        isCrossWorkspace ? activeWorkspaceName : null
                    "
                    :submitted="hasLaterUserMessage(messageIndex)"
                    :disabled="streaming || pendingApprovals.length > 0"
                    @submit="emit('selectPrompt', $event)"
                />
            </template>
        </div>

        <div
            v-if="showFollowUpSection"
            class="space-y-1.5 pt-1"
            data-testid="assistant-followup-chips"
        >
            <p
                class="text-[11px] font-medium tracking-wide text-muted-foreground uppercase"
            >
                Suggested next
            </p>
            <div
                v-if="loadingSuggestions && followUpSuggestions.length === 0"
                class="flex flex-wrap gap-2"
            >
                <div class="h-7 w-36 animate-pulse rounded-full bg-muted" />
                <div class="h-7 w-44 animate-pulse rounded-full bg-muted" />
            </div>
            <div v-else class="flex flex-wrap gap-1.5">
                <button
                    v-for="chip in followUpSuggestions"
                    :key="chip"
                    type="button"
                    class="inline-flex items-center gap-1.5 rounded-full border border-border/80 bg-card/90 px-3 py-1.5 text-left text-xs font-medium text-foreground shadow-2xs transition-colors hover:border-primary/50 hover:bg-primary/[0.07] focus-visible:ring-2 focus-visible:ring-primary/40 focus-visible:outline-none"
                    @click="emit('selectPrompt', chip)"
                >
                    <CornerDownRight
                        class="size-3 shrink-0 text-primary"
                        aria-hidden="true"
                    />
                    <span>{{ chip }}</span>
                </button>
            </div>
        </div>

        <div v-if="pendingApprovals.length > 0" class="space-y-3">
            <div
                v-if="pendingApprovals.length > 1"
                role="status"
                class="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-amber-500/25 bg-amber-500/[0.06] px-3 py-2 text-xs text-muted-foreground"
            >
                <span>
                    Review every pending card before Farmwell submits your
                    decisions.
                </span>
                <Badge
                    variant="outline"
                    class="border-amber-500/40 bg-background/80 text-[10.5px] font-medium text-amber-900 dark:text-amber-200"
                >
                    {{ approvalChoices.size }} of {{ pendingApprovals.length }}
                    selected
                </Badge>
            </div>
            <AssistantApprovalCard
                v-for="approval in pendingApprovals"
                :key="approval.id"
                :approval="approval"
                :workspace-name="isCrossWorkspace ? activeWorkspaceName : null"
                :selected="
                    pendingApprovals.length > 1
                        ? approvalChoices.get(approval.id)
                        : undefined
                "
                :disabled="streaming || loadingHistory"
                @resolve="
                    (id, decision) => emit('resolveApproval', id, decision)
                "
                @clear="emit('clearApproval', $event)"
            />
        </div>

        <Alert v-if="errorMessage" variant="destructive">
            <AlertCircle class="size-4" />
            <AlertDescription class="text-xs">
                {{ errorMessage }}
            </AlertDescription>
        </Alert>
    </div>
</template>
