import { router, usePage } from '@inertiajs/vue3';
import { computed, nextTick, onBeforeUnmount, reactive, ref, watch } from 'vue';
import type {
    AssistantApprovalDecision,
    PendingApprovalItem,
} from '@/components/assistant/AssistantApprovalCard.vue';
import type { AssistantInputForm } from '@/components/assistant/AssistantInputCard.vue';
import { useAssistantApprovalDecisions } from '@/composables/useAssistantApprovalDecisions';
import { readXsrfToken } from '@/lib/offlineLogQueue';
import assistant from '@/routes/assistant';
import assistantApprovals from '@/routes/assistant/approvals';
import assistantConversations from '@/routes/assistant/conversations';
import assistantMessages from '@/routes/assistant/messages';
import assistantSuggestions from '@/routes/assistant/suggestions';

export type ToolCallSummary = {
    id: string;
    name: string;
    successful: boolean;
    denied: boolean;
    answered: boolean;
};

export type AssistantMessageAttachment = {
    index?: number;
    name: string;
    kind: 'image' | 'document';
    url: string;
};

export type PendingAssistantAttachment = {
    id: string;
    file: File;
    name: string;
    size: number;
    kind: 'image' | 'document';
    previewUrl: string | null;
};

export type AssistantMessage = {
    id: string;
    role: string;
    content: string;
    attachments: AssistantMessageAttachment[];
    tool_calls: ToolCallSummary[];
    input_form?: AssistantInputForm | null;
    reaction?: string | null;
};

export type AssistantConversation = {
    id: string;
    title: string | null;
    updated_at: string | null;
};

export const MAX_ASSISTANT_ATTACHMENTS = 4;
export const MAX_ASSISTANT_ATTACHMENT_BYTES = 10 * 1024 * 1024;
export const ALLOWED_ASSISTANT_ATTACHMENT_EXTENSIONS = new Set([
    'jpg',
    'jpeg',
    'png',
    'webp',
    'gif',
    'pdf',
    'csv',
    'txt',
]);

const WRITE_TOOLS = new Set([
    'RecordExpenseTool',
    'CreateFundingPhaseTool',
    'RecordFundingReleaseTool',
    'UpdateAgreementFundingTool',
    'RecordDailyLogTool',
    'RecordFarmActivityTool',
    'DecideApprovalRequestTool',
    'CorrectExpenseTool',
    'ReplyToClarificationTool',
    'UpdateFundingRequestTool',
]);

type UseFarmwellAssistantOptions = {
    onScopeReset?: () => void;
    scrollToBottom?: () => Promise<void> | void;
};

export function useFarmwellAssistant(
    options: UseFarmwellAssistantOptions = {},
) {
    const page = usePage();
    const currentTeam = computed(() => page.props.currentTeam);
    const canUseAssistant = computed(
        () =>
            Boolean(currentTeam.value) &&
            !page.props.platformAccess &&
            page.props.currentTeamFeatures?.plan?.allowsAssistant === true,
    );

    const loadingHistory = ref(false);
    const streaming = ref(false);
    const deleting = ref(false);
    const promptInput = ref('');
    const errorMessage = ref<string | null>(null);
    const conversations = ref<AssistantConversation[]>([]);
    const activeConversationId = ref<string | null>(null);
    const messages = ref<AssistantMessage[]>([]);
    const pendingApprovals = ref<PendingApprovalItem[]>([]);
    const { choices: approvalChoices, select: selectApprovalDecision } =
        useAssistantApprovalDecisions(pendingApprovals);
    const starterPrompts = ref<string[]>([]);
    const followUpSuggestions = ref<string[]>([]);
    const loadingSuggestions = ref(false);
    const pendingAttachments = ref<PendingAssistantAttachment[]>([]);
    const copiedMessageId = ref<string | null>(null);

    let copyResetTimer: ReturnType<typeof setTimeout> | null = null;
    let historyRequestSeq = 0;
    let suggestionsRequestSeq = 0;
    const optimisticPreviewUrls: string[] = [];

    const assistantScopeKey = computed(() =>
        [
            currentTeam.value?.slug ?? '',
            page.props.auth?.user?.id ?? '',
            page.props.platformImpersonation?.id ?? '',
            page.props.platformAccess?.id ?? '',
        ].join(':'),
    );

    const canSend = computed(
        () =>
            !streaming.value &&
            !loadingHistory.value &&
            pendingApprovals.value.length === 0 &&
            (promptInput.value.trim().length > 0 ||
                pendingAttachments.value.length > 0),
    );

    function revokePendingAttachmentUrls(): void {
        for (const item of pendingAttachments.value) {
            if (item.previewUrl) {
                URL.revokeObjectURL(item.previewUrl);
            }
        }
    }

    function revokeOptimisticPreviewUrls(): void {
        while (optimisticPreviewUrls.length > 0) {
            const url = optimisticPreviewUrls.pop();

            if (url) {
                URL.revokeObjectURL(url);
            }
        }
    }

    onBeforeUnmount(() => {
        if (copyResetTimer) {
            clearTimeout(copyResetTimer);
        }

        revokePendingAttachmentUrls();
        revokeOptimisticPreviewUrls();
    });

    async function scrollDown(): Promise<void> {
        await nextTick();
        await options.scrollToBottom?.();
    }

    function clearPendingAttachments(): void {
        revokePendingAttachmentUrls();
        pendingAttachments.value = [];
    }

    function addAttachments(input: FileList | File[]): void {
        const incoming = Array.from(input);

        if (incoming.length === 0) {
            return;
        }

        errorMessage.value = null;

        for (const file of incoming) {
            if (pendingAttachments.value.length >= MAX_ASSISTANT_ATTACHMENTS) {
                errorMessage.value = `You can attach up to ${MAX_ASSISTANT_ATTACHMENTS} files per message.`;
                break;
            }

            const ext = file.name.split('.').pop()?.toLowerCase() ?? '';

            if (!ALLOWED_ASSISTANT_ATTACHMENT_EXTENSIONS.has(ext)) {
                errorMessage.value = `"${file.name}" is not a supported file type. Attach images (JPG, PNG, WebP, GIF) or documents (PDF, CSV, TXT).`;
                continue;
            }

            if (file.size > MAX_ASSISTANT_ATTACHMENT_BYTES) {
                errorMessage.value = `"${file.name}" exceeds the 10 MB file size limit.`;
                continue;
            }

            const isImage =
                file.type.startsWith('image/') ||
                ['jpg', 'jpeg', 'png', 'webp', 'gif'].includes(ext);

            pendingAttachments.value.push({
                id: `att-${Date.now()}-${Math.random().toString(36).slice(2, 8)}`,
                file,
                name: file.name,
                size: file.size,
                kind: isImage ? 'image' : 'document',
                previewUrl: isImage ? URL.createObjectURL(file) : null,
            });
        }
    }

    function removeAttachment(id: string): void {
        const target = pendingAttachments.value.find((item) => item.id === id);

        if (target?.previewUrl) {
            URL.revokeObjectURL(target.previewUrl);
        }

        pendingAttachments.value = pendingAttachments.value.filter(
            (item) => item.id !== id,
        );
    }

    async function copyMessageContent(id: string, text: string): Promise<void> {
        if (!text || typeof navigator === 'undefined' || !navigator.clipboard) {
            return;
        }

        try {
            await navigator.clipboard.writeText(text);
            copiedMessageId.value = id;

            if (copyResetTimer) {
                clearTimeout(copyResetTimer);
            }

            copyResetTimer = setTimeout(() => {
                if (copiedMessageId.value === id) {
                    copiedMessageId.value = null;
                }
            }, 1800);
        } catch {
            // Clipboard permission denied
        }
    }

    watch(assistantScopeKey, () => {
        historyRequestSeq += 1;
        suggestionsRequestSeq += 1;
        loadingHistory.value = false;
        loadingSuggestions.value = false;
        conversations.value = [];
        activeConversationId.value = null;
        messages.value = [];
        pendingApprovals.value = [];
        starterPrompts.value = [];
        followUpSuggestions.value = [];
        promptInput.value = '';
        errorMessage.value = null;
        clearPendingAttachments();
        revokeOptimisticPreviewUrls();
        options.onScopeReset?.();
    });

    async function fetchFollowUpSuggestions(
        conversationId: string,
    ): Promise<void> {
        const slug = currentTeam.value?.slug;

        if (
            !slug ||
            !conversationId ||
            !canUseAssistant.value ||
            streaming.value ||
            pendingApprovals.value.length > 0
        ) {
            return;
        }

        const latest = messages.value[messages.value.length - 1];

        if (!latest || latest.role !== 'assistant' || latest.input_form) {
            return;
        }

        const requestSeq = ++suggestionsRequestSeq;
        loadingSuggestions.value = true;

        try {
            const response = await fetch(
                assistantSuggestions.index({
                    current_team: slug,
                    conversation: conversationId,
                }).url,
                {
                    credentials: 'same-origin',
                    headers: {
                        Accept: 'application/json',
                    },
                },
            );

            if (
                requestSeq !== suggestionsRequestSeq ||
                activeConversationId.value !== conversationId
            ) {
                return;
            }

            if (!response.ok) {
                return;
            }

            const payload = (await response.json()) as {
                suggestions?: string[];
            };

            if (
                requestSeq === suggestionsRequestSeq &&
                activeConversationId.value === conversationId &&
                pendingApprovals.value.length === 0
            ) {
                followUpSuggestions.value = payload.suggestions ?? [];
                await scrollDown();
            }
        } catch {
            // Suggestions are non-critical; degrade silently
        } finally {
            if (requestSeq === suggestionsRequestSeq) {
                loadingSuggestions.value = false;
            }
        }
    }

    async function loadHistory(
        conversationId: string | null = null,
        allowNotFoundFallback = true,
    ): Promise<void> {
        const slug = currentTeam.value?.slug;

        if (!slug || !canUseAssistant.value) {
            return;
        }

        const requestSeq = ++historyRequestSeq;
        suggestionsRequestSeq += 1;
        loadingSuggestions.value = false;
        loadingHistory.value = true;
        errorMessage.value = null;

        try {
            const url = assistant.index(slug, {
                query: conversationId
                    ? { conversation_id: conversationId }
                    : {},
            }).url;

            const response = await fetch(url, {
                credentials: 'same-origin',
                headers: {
                    Accept: 'application/json',
                },
            });

            if (requestSeq !== historyRequestSeq) {
                return;
            }

            if (
                response.status === 404 &&
                conversationId !== null &&
                allowNotFoundFallback
            ) {
                activeConversationId.value = null;
                messages.value = [];
                pendingApprovals.value = [];
                followUpSuggestions.value = [];
                await loadHistory(null, false);

                return;
            }

            if (!response.ok) {
                throw new Error('Failed to load assistant history.');
            }

            const payload = (await response.json()) as {
                conversations: AssistantConversation[];
                activeConversationId: string | null;
                messages: AssistantMessage[];
                pendingApprovals: PendingApprovalItem[];
                followUpSuggestions?: string[];
                starterPrompts: string[];
            };

            if (requestSeq !== historyRequestSeq) {
                return;
            }

            revokeOptimisticPreviewUrls();
            conversations.value = payload.conversations ?? [];
            activeConversationId.value = payload.activeConversationId ?? null;
            messages.value = (payload.messages ?? []).map((msg) => ({
                ...msg,
                attachments: msg.attachments ?? [],
                tool_calls: msg.tool_calls ?? [],
            }));
            pendingApprovals.value = payload.pendingApprovals ?? [];
            followUpSuggestions.value = payload.followUpSuggestions ?? [];
            starterPrompts.value = payload.starterPrompts ?? [];
            await scrollDown();
        } catch {
            if (requestSeq === historyRequestSeq) {
                errorMessage.value =
                    'Unable to load assistant conversations right now.';
            }
        } finally {
            if (requestSeq === historyRequestSeq) {
                loadingHistory.value = false;
            }
        }
    }

    function startNewConversation(): void {
        historyRequestSeq += 1;
        suggestionsRequestSeq += 1;
        loadingHistory.value = false;
        loadingSuggestions.value = false;
        activeConversationId.value = null;
        messages.value = [];
        pendingApprovals.value = [];
        followUpSuggestions.value = [];
        errorMessage.value = null;
        clearPendingAttachments();
    }

    async function selectConversation(id: string): Promise<void> {
        if (!id || id === activeConversationId.value || streaming.value) {
            return;
        }

        activeConversationId.value = id;
        messages.value = [];
        pendingApprovals.value = [];
        followUpSuggestions.value = [];
        errorMessage.value = null;

        await loadHistory(id);
    }

    async function deleteConversation(targetId?: string | null): Promise<void> {
        const slug = currentTeam.value?.slug;
        const conversationId = targetId ?? activeConversationId.value;

        if (!slug || !conversationId || deleting.value) {
            return;
        }

        const deletingActive = conversationId === activeConversationId.value;

        if (deletingActive) {
            historyRequestSeq += 1;
            suggestionsRequestSeq += 1;
            loadingHistory.value = false;
            loadingSuggestions.value = false;
        }

        deleting.value = true;
        errorMessage.value = null;

        try {
            const response = await fetch(
                assistantConversations.destroy({
                    current_team: slug,
                    conversation: conversationId,
                }).url,
                {
                    method: 'DELETE',
                    credentials: 'same-origin',
                    headers: {
                        Accept: 'application/json',
                        'X-XSRF-TOKEN': readXsrfToken(),
                    },
                },
            );

            if (response.status === 404) {
                if (deletingActive) {
                    activeConversationId.value = null;
                    messages.value = [];
                    pendingApprovals.value = [];
                    followUpSuggestions.value = [];
                }

                await loadHistory(
                    deletingActive ? null : activeConversationId.value,
                    false,
                );

                return;
            }

            if (!response.ok) {
                let message = 'Unable to delete this conversation.';

                try {
                    const payload = (await response.json()) as {
                        message?: string;
                    };

                    if (payload.message) {
                        message = payload.message;
                    }
                } catch {
                    // Keep default fallback error message
                }

                errorMessage.value = message;

                return;
            }

            if (deletingActive) {
                activeConversationId.value = null;
                messages.value = [];
                pendingApprovals.value = [];
                followUpSuggestions.value = [];
                await loadHistory(null, false);
            } else {
                conversations.value = conversations.value.filter(
                    (c) => c.id !== conversationId,
                );
            }
        } catch {
            errorMessage.value = 'Unable to delete this conversation.';
        } finally {
            deleting.value = false;
        }
    }

    async function sendPrompt(overridePrompt?: string): Promise<void> {
        const slug = currentTeam.value?.slug;
        const text = (overridePrompt ?? promptInput.value).trim();
        const filesToSend = overridePrompt ? [] : [...pendingAttachments.value];

        if (
            !slug ||
            (!text && filesToSend.length === 0) ||
            streaming.value ||
            pendingApprovals.value.length > 0
        ) {
            return;
        }

        if (!overridePrompt) {
            promptInput.value = '';
            pendingAttachments.value = [];
        }

        suggestionsRequestSeq += 1;
        loadingSuggestions.value = false;
        followUpSuggestions.value = [];
        errorMessage.value = null;
        streaming.value = true;

        const optimisticAttachments: AssistantMessageAttachment[] =
            filesToSend.map((item, idx) => {
                if (item.previewUrl) {
                    optimisticPreviewUrls.push(item.previewUrl);
                }

                return {
                    index: idx,
                    name: item.name,
                    kind: item.kind,
                    url: item.previewUrl ?? '',
                };
            });

        const userMessage = reactive<AssistantMessage>({
            id: `user-${Date.now()}`,
            role: 'user',
            content:
                text ||
                (filesToSend.length > 0
                    ? 'Please review the attached file(s).'
                    : ''),
            attachments: optimisticAttachments,
            tool_calls: [],
            reaction: null,
        });
        messages.value.push(userMessage);

        const assistantDraft = reactive<AssistantMessage>({
            id: `assistant-${Date.now()}`,
            role: 'assistant',
            content: '',
            attachments: [],
            tool_calls: [],
        });
        messages.value.push(assistantDraft);
        await scrollDown();

        try {
            let response: Response;

            if (filesToSend.length > 0) {
                const formData = new FormData();

                if (text) {
                    formData.append('message', text);
                }

                if (activeConversationId.value) {
                    formData.append(
                        'conversation_id',
                        activeConversationId.value,
                    );
                }

                for (const item of filesToSend) {
                    formData.append('attachments[]', item.file);
                }

                response = await fetch(assistantMessages.store(slug).url, {
                    method: 'POST',
                    credentials: 'same-origin',
                    headers: {
                        Accept: 'text/event-stream, application/json',
                        'X-XSRF-TOKEN': readXsrfToken(),
                    },
                    body: formData,
                });
            } else {
                response = await fetch(assistantMessages.store(slug).url, {
                    method: 'POST',
                    credentials: 'same-origin',
                    headers: {
                        Accept: 'text/event-stream, application/json',
                        'Content-Type': 'application/json',
                        'X-XSRF-TOKEN': readXsrfToken(),
                    },
                    body: JSON.stringify({
                        message: text,
                        conversation_id: activeConversationId.value,
                    }),
                });
            }

            await handleAssistantResponse(
                response,
                assistantDraft,
                userMessage,
            );
        } catch {
            errorMessage.value =
                'Connection lost while talking to Farmwell Assistant.';
        } finally {
            streaming.value = false;
        }

        if (
            activeConversationId.value &&
            pendingApprovals.value.length === 0 &&
            !errorMessage.value &&
            followUpSuggestions.value.length === 0
        ) {
            void fetchFollowUpSuggestions(activeConversationId.value);
        }
    }

    async function resolveApproval(
        id: string,
        decision: AssistantApprovalDecision,
    ): Promise<void> {
        const slug = currentTeam.value?.slug;
        const conversationId = activeConversationId.value;

        if (
            !slug ||
            !conversationId ||
            streaming.value ||
            loadingHistory.value
        ) {
            return;
        }

        const decisions = selectApprovalDecision(id, decision);

        if (!decisions) {
            return;
        }

        const scope = assistantScopeKey.value;
        suggestionsRequestSeq += 1;
        loadingSuggestions.value = false;
        followUpSuggestions.value = [];
        errorMessage.value = null;
        streaming.value = true;

        const assistantDraft = reactive<AssistantMessage>({
            id: `assistant-resume-${Date.now()}`,
            role: 'assistant',
            content: '',
            attachments: [],
            tool_calls: [],
        });
        messages.value.push(assistantDraft);
        await scrollDown();

        try {
            const response = await fetch(
                assistantApprovals.store({
                    current_team: slug,
                    conversation: conversationId,
                }).url,
                {
                    method: 'POST',
                    credentials: 'same-origin',
                    headers: {
                        Accept: 'text/event-stream, application/json',
                        'Content-Type': 'application/json',
                        'X-XSRF-TOKEN': readXsrfToken(),
                    },
                    body: JSON.stringify({ decisions }),
                },
            );

            if (scope === assistantScopeKey.value) {
                await handleAssistantResponse(response, assistantDraft);
            }
        } catch {
            if (scope === assistantScopeKey.value) {
                await loadHistory(conversationId);
                errorMessage.value ??=
                    'Connection lost while submitting decisions. Review the current status before trying again.';
            }
        } finally {
            streaming.value = false;
        }

        if (
            scope === assistantScopeKey.value &&
            activeConversationId.value &&
            pendingApprovals.value.length === 0 &&
            !errorMessage.value &&
            followUpSuggestions.value.length === 0
        ) {
            void fetchFollowUpSuggestions(activeConversationId.value);
        }
    }

    async function handleAssistantResponse(
        response: Response,
        assistantDraft: AssistantMessage,
        userMessage?: AssistantMessage,
    ): Promise<void> {
        if (response.status === 409) {
            const payload = (await response.json()) as {
                message?: string;
                pendingApprovals?: PendingApprovalItem[];
                approvals?: PendingApprovalItem[];
            };
            pendingApprovals.value =
                payload.pendingApprovals ?? payload.approvals ?? [];
            errorMessage.value =
                payload.message ??
                'Please confirm or cancel the pending action first.';

            messages.value = messages.value.filter(
                (msg) => msg.id !== assistantDraft.id,
            );

            return;
        }

        if (!response.ok || !response.body) {
            let message = 'Unable to complete that assistant request.';

            try {
                const payload = (await response.json()) as { message?: string };

                if (payload.message) {
                    message = payload.message;
                }
            } catch {
                // Non-JSON error body
            }

            errorMessage.value = message;

            if (!assistantDraft.content) {
                messages.value = messages.value.filter(
                    (msg) => msg.id !== assistantDraft.id,
                );
            }

            return;
        }

        let mutatingToolSucceeded = false;
        let workspaceRedirect: string | null = null;
        let receivedApprovalRequest = false;
        let completedStream = false;
        const reader = response.body.getReader();
        const decoder = new TextDecoder();
        let buffer = '';

        while (true) {
            const { done, value } = await reader.read();

            if (done) {
                break;
            }

            buffer += decoder
                .decode(value, { stream: true })
                .replace(/\r\n/g, '\n');
            const frames = buffer.split('\n\n');
            buffer = frames.pop() ?? '';

            for (const frame of frames) {
                const dataLines = frame
                    .split('\n')
                    .filter((line) => line.startsWith('data:'))
                    .map((line) => line.slice(5).trimStart());

                if (dataLines.length === 0) {
                    continue;
                }

                const raw = dataLines.join('\n').trim();

                if (raw === '[DONE]') {
                    completedStream = true;
                    continue;
                }

                if (!raw) {
                    continue;
                }

                const event = JSON.parse(raw) as Record<string, unknown>;
                const type = event.type;

                if (
                    type === 'user_reaction' &&
                    typeof event.emoji === 'string' &&
                    userMessage
                ) {
                    userMessage.reaction = event.emoji;
                } else if (
                    type === 'conversation' &&
                    typeof event.conversation_id === 'string'
                ) {
                    activeConversationId.value = event.conversation_id;
                } else if (
                    type === 'text_delta' &&
                    typeof event.delta === 'string'
                ) {
                    assistantDraft.content += event.delta;
                    await scrollDown();
                } else if (type === 'tool_call') {
                    const toolName = String(event.tool_name ?? '');

                    if (toolName !== 'AskUserInputTool') {
                        assistantDraft.tool_calls.push({
                            id: String(event.tool_id ?? ''),
                            name: toolName,
                            successful: true,
                            denied: false,
                            answered: false,
                        });
                    }
                } else if (type === 'tool_result') {
                    const toolId = String(event.tool_id ?? '');
                    const toolName = String(event.tool_name ?? '');
                    const successful = event.successful === true;
                    const denied = event.denied === true;

                    if (toolName === 'AskUserInputTool' && successful) {
                        const parsed =
                            typeof event.result === 'string'
                                ? (JSON.parse(event.result) as Record<
                                      string,
                                      unknown
                                  >)
                                : (event.result as Record<
                                      string,
                                      unknown
                                  > | null);

                        if (
                            parsed &&
                            parsed.ui_type === 'input_form' &&
                            Array.isArray(parsed.fields) &&
                            parsed.fields.length > 0
                        ) {
                            assistantDraft.input_form =
                                parsed as unknown as AssistantInputForm;
                            await scrollDown();
                        }
                    } else if (toolName !== 'AskUserInputTool') {
                        const existing = assistantDraft.tool_calls.find(
                            (call) => call.id === toolId,
                        );

                        if (existing) {
                            existing.successful = successful;
                            existing.denied = denied;
                            existing.answered = true;
                        } else if (toolName) {
                            assistantDraft.tool_calls.push({
                                id: toolId,
                                name: toolName,
                                successful,
                                denied,
                                answered: true,
                            });
                        }
                    }

                    if (
                        successful &&
                        (event.workspace_changed === true ||
                            WRITE_TOOLS.has(toolName))
                    ) {
                        mutatingToolSucceeded = true;

                        if (typeof event.workspace_redirect === 'string') {
                            workspaceRedirect = event.workspace_redirect;
                        }
                    }
                } else if (type === 'tool_approval_request') {
                    receivedApprovalRequest = true;
                    pendingApprovals.value =
                        (event.approvals as PendingApprovalItem[]) ?? [];
                    await scrollDown();
                } else if (type === 'approval_mismatch') {
                    receivedApprovalRequest = true;
                    pendingApprovals.value =
                        (event.approvals as PendingApprovalItem[]) ?? [];
                    errorMessage.value =
                        typeof event.message === 'string'
                            ? event.message
                            : 'Pending actions changed; please review again.';
                } else if (type === 'error') {
                    errorMessage.value =
                        typeof event.message === 'string'
                            ? event.message
                            : 'The assistant could not complete this request.';
                }
            }
        }

        if (!completedStream) {
            throw new Error('Incomplete assistant response.');
        }

        if (
            !receivedApprovalRequest &&
            pendingApprovals.value.length > 0 &&
            !errorMessage.value
        ) {
            pendingApprovals.value = [];
        }

        if (workspaceRedirect) {
            router.visit(workspaceRedirect);

            return;
        }

        if (activeConversationId.value) {
            const streamError = errorMessage.value;
            await loadHistory(activeConversationId.value);
            errorMessage.value ??= streamError;
        }

        if (mutatingToolSucceeded) {
            router.reload();
        }
    }

    return {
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
    };
}
