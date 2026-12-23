import { router, usePage } from '@inertiajs/react';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useAssistantApprovalDecisions } from '@/hooks/useAssistantApprovalDecisions';
import { readXsrfToken } from '@/lib/offlineLogQueue';
import type {
    AssistantApprovalDecision,
    AssistantInputForm,
    PendingApprovalItem,
} from '@/types/assistant';

export type {
    AssistantApprovalDecision,
    AssistantInputForm,
    PendingApprovalItem,
};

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

export type AssistantWorkspaceOption = {
    id: number;
    name: string;
    slug: string;
    role?: string | null;
    farms?: string[];
};

export type AssistantWorkspaceAction =
    | {
          type: 'clarification';
          reference: string;
          original_prompt: string;
          candidates: AssistantWorkspaceOption[];
      }
    | {
          type: 'unmatched' | 'plan_restricted' | 'all_workspaces';
          reference: string;
          active_workspace: { id: number; name: string; slug: string };
          available_workspaces: AssistantWorkspaceOption[];
      };

export type AssistantMessage = {
    id: string;
    role: string;
    content: string;
    attachments: AssistantMessageAttachment[];
    tool_calls: ToolCallSummary[];
    input_form?: AssistantInputForm | null;
    reaction?: string | null;
    workspace_name?: string | null;
    workspace_slug?: string | null;
    switched_from?: string | null;
    workspace_action?: AssistantWorkspaceAction | null;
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

function assistantIndexUrl(slug: string, conversationId?: string | null) {
    const base = `/${encodeURIComponent(slug)}/assistant`;

    if (!conversationId) {
        return base;
    }

    const params = new URLSearchParams({ conversation_id: conversationId });

    return `${base}?${params.toString()}`;
}

function assistantMessagesUrl(slug: string) {
    return `/${encodeURIComponent(slug)}/assistant/messages`;
}

function assistantSuggestionsUrl(slug: string, conversationId: string) {
    return `/${encodeURIComponent(slug)}/assistant/conversations/${encodeURIComponent(conversationId)}/suggestions`;
}

function assistantApprovalsUrl(slug: string, conversationId: string) {
    return `/${encodeURIComponent(slug)}/assistant/conversations/${encodeURIComponent(conversationId)}/approvals`;
}

function assistantConversationUrl(slug: string, conversationId: string) {
    return `/${encodeURIComponent(slug)}/assistant/conversations/${encodeURIComponent(conversationId)}`;
}

export function useFarmwellAssistant(
    options: UseFarmwellAssistantOptions = {},
) {
    const page = usePage();
    const currentTeam = page.props.currentTeam ?? null;
    const canUseAssistant = Boolean(
        currentTeam &&
        !page.props.platformAccess &&
        page.props.currentTeamFeatures?.plan?.allowsAssistant === true,
    );

    const [loadingHistory, setLoadingHistory] = useState(false);
    const [streaming, setStreaming] = useState(false);
    const [deleting, setDeleting] = useState(false);
    const [promptInput, setPromptInput] = useState('');
    const [errorMessage, setErrorMessage] = useState<string | null>(null);
    const [conversations, setConversations] = useState<AssistantConversation[]>(
        [],
    );
    const [activeConversationId, setActiveConversationId] = useState<
        string | null
    >(null);
    const [messages, setMessages] = useState<AssistantMessage[]>([]);
    const [pendingApprovals, setPendingApprovals] = useState<
        PendingApprovalItem[]
    >([]);
    const { choices: approvalChoices, select: selectApprovalDecision } =
        useAssistantApprovalDecisions(pendingApprovals);
    const [starterPrompts, setStarterPrompts] = useState<string[]>([]);
    const [followUpSuggestions, setFollowUpSuggestions] = useState<string[]>(
        [],
    );
    const [loadingSuggestions, setLoadingSuggestions] = useState(false);
    const [pendingAttachments, setPendingAttachments] = useState<
        PendingAssistantAttachment[]
    >([]);
    const [copiedMessageId, setCopiedMessageId] = useState<string | null>(null);
    const [availableWorkspaces, setAvailableWorkspaces] = useState<
        AssistantWorkspaceOption[]
    >([]);
    const [scopedTeam, setScopedTeam] =
        useState<AssistantWorkspaceOption | null>(null);

    const copyResetTimerRef = useRef<ReturnType<typeof setTimeout> | null>(
        null,
    );
    const historyRequestSeqRef = useRef(0);
    const suggestionsRequestSeqRef = useRef(0);
    const optimisticPreviewUrlsRef = useRef<string[]>([]);
    const optionsRef = useRef(options);
    const pendingAttachmentsRef = useRef(pendingAttachments);
    const activeConversationIdRef = useRef(activeConversationId);
    const messagesRef = useRef(messages);
    const pendingApprovalsRef = useRef(pendingApprovals);
    const streamingRef = useRef(streaming);
    const errorMessageRef = useRef(errorMessage);
    const loadHistoryRef = useRef<
        (
            conversationId?: string | null,
            allowNotFoundFallback?: boolean,
        ) => Promise<void>
    >(async () => {});

    const activeTeam = useMemo<AssistantWorkspaceOption | null>(() => {
        if (scopedTeam) {
            return scopedTeam;
        }

        if (!currentTeam) {
            return null;
        }

        return {
            id: currentTeam.id,
            name: currentTeam.name,
            slug: currentTeam.slug,
        };
    }, [currentTeam, scopedTeam]);

    const activeTeamRef = useRef(activeTeam);

    const isCrossWorkspaceContext = Boolean(
        scopedTeam && currentTeam && scopedTeam.slug !== currentTeam.slug,
    );

    const assistantScopeKey = [
        currentTeam?.slug ?? '',
        page.props.auth?.user?.id ?? '',
        page.props.platformImpersonation?.id ?? '',
        page.props.platformAccess?.id ?? '',
    ].join(':');
    const scopeKeyRef = useRef(assistantScopeKey);

    useEffect(() => {
        optionsRef.current = options;
        pendingAttachmentsRef.current = pendingAttachments;
        activeConversationIdRef.current = activeConversationId;
        messagesRef.current = messages;
        pendingApprovalsRef.current = pendingApprovals;
        streamingRef.current = streaming;
        errorMessageRef.current = errorMessage;
        activeTeamRef.current = activeTeam;
        scopeKeyRef.current = assistantScopeKey;
    }, [
        options,
        pendingAttachments,
        activeConversationId,
        messages,
        pendingApprovals,
        streaming,
        errorMessage,
        activeTeam,
        assistantScopeKey,
    ]);

    const canSend =
        !streaming &&
        !loadingHistory &&
        pendingApprovals.length === 0 &&
        (promptInput.trim().length > 0 || pendingAttachments.length > 0);

    const revokeOptimisticPreviewUrls = useCallback((): void => {
        while (optimisticPreviewUrlsRef.current.length > 0) {
            const url = optimisticPreviewUrlsRef.current.pop();

            if (url) {
                URL.revokeObjectURL(url);
            }
        }
    }, []);

    const clearPendingAttachments = useCallback((): void => {
        for (const item of pendingAttachmentsRef.current) {
            if (item.previewUrl) {
                URL.revokeObjectURL(item.previewUrl);
            }
        }

        setPendingAttachments([]);
    }, []);

    const scrollDown = useCallback(async (): Promise<void> => {
        await Promise.resolve();
        await optionsRef.current.scrollToBottom?.();
    }, []);

    const updateMessage = useCallback(
        (id: string, updater: (msg: AssistantMessage) => AssistantMessage) => {
            setMessages((prev) =>
                prev.map((msg) => (msg.id === id ? updater(msg) : msg)),
            );
        },
        [],
    );

    useEffect(() => {
        return () => {
            if (copyResetTimerRef.current) {
                clearTimeout(copyResetTimerRef.current);
            }

            for (const item of pendingAttachmentsRef.current) {
                if (item.previewUrl) {
                    URL.revokeObjectURL(item.previewUrl);
                }
            }

            revokeOptimisticPreviewUrls();
        };
    }, [revokeOptimisticPreviewUrls]);

    const prevScopeKeyRef = useRef(assistantScopeKey);

    useEffect(() => {
        if (prevScopeKeyRef.current === assistantScopeKey) {
            return;
        }

        prevScopeKeyRef.current = assistantScopeKey;
        historyRequestSeqRef.current += 1;
        suggestionsRequestSeqRef.current += 1;
        setLoadingHistory(false);
        setLoadingSuggestions(false);
        setConversations([]);
        setActiveConversationId(null);
        setMessages([]);
        setPendingApprovals([]);
        setStarterPrompts([]);
        setFollowUpSuggestions([]);
        setAvailableWorkspaces([]);
        setScopedTeam(null);
        setPromptInput('');
        setErrorMessage(null);
        clearPendingAttachments();
        revokeOptimisticPreviewUrls();
        optionsRef.current.onScopeReset?.();
    }, [
        assistantScopeKey,
        clearPendingAttachments,
        revokeOptimisticPreviewUrls,
    ]);

    const addAttachments = useCallback((input: FileList | File[]): void => {
        const incoming = Array.from(input);

        if (incoming.length === 0) {
            return;
        }

        setErrorMessage(null);

        setPendingAttachments((prev) => {
            const next = [...prev];
            let nextError: string | null = null;

            for (const file of incoming) {
                if (next.length >= MAX_ASSISTANT_ATTACHMENTS) {
                    nextError = `You can attach up to ${MAX_ASSISTANT_ATTACHMENTS} files per message.`;
                    break;
                }

                const ext = file.name.split('.').pop()?.toLowerCase() ?? '';

                if (!ALLOWED_ASSISTANT_ATTACHMENT_EXTENSIONS.has(ext)) {
                    nextError = `"${file.name}" is not a supported file type. Attach images (JPG, PNG, WebP, GIF) or documents (PDF, CSV, TXT).`;
                    continue;
                }

                if (file.size > MAX_ASSISTANT_ATTACHMENT_BYTES) {
                    nextError = `"${file.name}" exceeds the 10 MB file size limit.`;
                    continue;
                }

                const isImage =
                    file.type.startsWith('image/') ||
                    ['jpg', 'jpeg', 'png', 'webp', 'gif'].includes(ext);

                next.push({
                    id: `att-${Date.now()}-${Math.random().toString(36).slice(2, 8)}`,
                    file,
                    name: file.name,
                    size: file.size,
                    kind: isImage ? 'image' : 'document',
                    previewUrl: isImage ? URL.createObjectURL(file) : null,
                });
            }

            if (nextError) {
                setErrorMessage(nextError);
            }

            return next;
        });
    }, []);

    const removeAttachment = useCallback((id: string): void => {
        setPendingAttachments((prev) => {
            const target = prev.find((item) => item.id === id);

            if (target?.previewUrl) {
                URL.revokeObjectURL(target.previewUrl);
            }

            return prev.filter((item) => item.id !== id);
        });
    }, []);

    const copyMessageContent = useCallback(
        async (id: string, text: string): Promise<void> => {
            if (
                !text ||
                typeof navigator === 'undefined' ||
                !navigator.clipboard
            ) {
                return;
            }

            try {
                await navigator.clipboard.writeText(text);
                setCopiedMessageId(id);

                if (copyResetTimerRef.current) {
                    clearTimeout(copyResetTimerRef.current);
                }

                copyResetTimerRef.current = setTimeout(() => {
                    setCopiedMessageId((curr) => (curr === id ? null : curr));
                }, 1800);
            } catch {
                // Clipboard permission denied
            }
        },
        [],
    );

    const fetchFollowUpSuggestions = useCallback(
        async (conversationId: string): Promise<void> => {
            const slug = activeTeamRef.current?.slug;

            if (
                !slug ||
                !conversationId ||
                !canUseAssistant ||
                streamingRef.current ||
                pendingApprovalsRef.current.length > 0
            ) {
                return;
            }

            const latest = messagesRef.current[messagesRef.current.length - 1];

            if (!latest || latest.role !== 'assistant' || latest.input_form) {
                return;
            }

            const requestSeq = ++suggestionsRequestSeqRef.current;
            setLoadingSuggestions(true);

            try {
                const response = await fetch(
                    assistantSuggestionsUrl(slug, conversationId),
                    {
                        credentials: 'same-origin',
                        headers: { Accept: 'application/json' },
                    },
                );

                if (
                    requestSeq !== suggestionsRequestSeqRef.current ||
                    activeConversationIdRef.current !== conversationId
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
                    requestSeq === suggestionsRequestSeqRef.current &&
                    activeConversationIdRef.current === conversationId &&
                    pendingApprovalsRef.current.length === 0
                ) {
                    setFollowUpSuggestions(payload.suggestions ?? []);
                    await scrollDown();
                }
            } catch {
                // Suggestions are non-critical; degrade silently
            } finally {
                if (requestSeq === suggestionsRequestSeqRef.current) {
                    setLoadingSuggestions(false);
                }
            }
        },
        [canUseAssistant, scrollDown],
    );

    const loadHistory = useCallback(
        async (
            conversationId: string | null = null,
            allowNotFoundFallback = true,
        ): Promise<void> => {
            const team = activeTeamRef.current;
            const slug = team?.slug;

            if (!slug || !canUseAssistant) {
                return;
            }

            const requestSeq = ++historyRequestSeqRef.current;
            suggestionsRequestSeqRef.current += 1;
            setLoadingSuggestions(false);
            setLoadingHistory(true);
            setErrorMessage(null);

            try {
                const response = await fetch(
                    assistantIndexUrl(slug, conversationId),
                    {
                        credentials: 'same-origin',
                        headers: { Accept: 'application/json' },
                    },
                );

                if (requestSeq !== historyRequestSeqRef.current) {
                    return;
                }

                if (
                    response.status === 404 &&
                    conversationId !== null &&
                    allowNotFoundFallback
                ) {
                    setActiveConversationId(null);
                    setMessages([]);
                    setPendingApprovals([]);
                    setFollowUpSuggestions([]);
                    await loadHistoryRef.current(null, false);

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
                    availableWorkspaces?: AssistantWorkspaceOption[];
                };

                if (requestSeq !== historyRequestSeqRef.current) {
                    return;
                }

                revokeOptimisticPreviewUrls();
                setConversations(payload.conversations ?? []);
                setActiveConversationId(payload.activeConversationId ?? null);
                setMessages(
                    (payload.messages ?? []).map((msg) => ({
                        ...msg,
                        attachments: msg.attachments ?? [],
                        tool_calls: msg.tool_calls ?? [],
                        ...(isCrossWorkspaceContext &&
                        msg.role === 'assistant' &&
                        team
                            ? {
                                  workspace_name: team.name,
                                  workspace_slug: team.slug,
                              }
                            : {}),
                    })),
                );
                setPendingApprovals(payload.pendingApprovals ?? []);
                setFollowUpSuggestions(payload.followUpSuggestions ?? []);
                setStarterPrompts(payload.starterPrompts ?? []);

                if (payload.availableWorkspaces) {
                    setAvailableWorkspaces(payload.availableWorkspaces);
                }

                await scrollDown();
            } catch {
                if (requestSeq === historyRequestSeqRef.current) {
                    setErrorMessage(
                        'Unable to load assistant conversations right now.',
                    );
                }
            } finally {
                if (requestSeq === historyRequestSeqRef.current) {
                    setLoadingHistory(false);
                }
            }
        },
        [
            canUseAssistant,
            isCrossWorkspaceContext,
            revokeOptimisticPreviewUrls,
            scrollDown,
        ],
    );

    useEffect(() => {
        loadHistoryRef.current = loadHistory;
    }, [loadHistory]);

    const startNewConversation = useCallback((): void => {
        historyRequestSeqRef.current += 1;
        suggestionsRequestSeqRef.current += 1;
        setLoadingHistory(false);
        setLoadingSuggestions(false);
        setActiveConversationId(null);
        setMessages([]);
        setPendingApprovals([]);
        setFollowUpSuggestions([]);
        setErrorMessage(null);
        clearPendingAttachments();
    }, [clearPendingAttachments]);

    const selectConversation = useCallback(
        async (id: string): Promise<void> => {
            if (
                !id ||
                id === activeConversationIdRef.current ||
                streamingRef.current
            ) {
                return;
            }

            setActiveConversationId(id);
            setMessages([]);
            setPendingApprovals([]);
            setFollowUpSuggestions([]);
            setErrorMessage(null);

            await loadHistory(id);
        },
        [loadHistory],
    );

    const deleteConversation = useCallback(
        async (targetId?: string | null): Promise<void> => {
            const slug = activeTeamRef.current?.slug;
            const conversationId = targetId ?? activeConversationIdRef.current;

            if (!slug || !conversationId || deleting) {
                return;
            }

            const deletingActive =
                conversationId === activeConversationIdRef.current;

            if (deletingActive) {
                historyRequestSeqRef.current += 1;
                suggestionsRequestSeqRef.current += 1;
                setLoadingHistory(false);
                setLoadingSuggestions(false);
            }

            setDeleting(true);
            setErrorMessage(null);

            try {
                const response = await fetch(
                    assistantConversationUrl(slug, conversationId),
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
                        setActiveConversationId(null);
                        setMessages([]);
                        setPendingApprovals([]);
                        setFollowUpSuggestions([]);
                    }

                    await loadHistory(
                        deletingActive ? null : activeConversationIdRef.current,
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

                    setErrorMessage(message);

                    return;
                }

                if (deletingActive) {
                    setActiveConversationId(null);
                    setMessages([]);
                    setPendingApprovals([]);
                    setFollowUpSuggestions([]);
                    await loadHistory(null, false);
                } else {
                    setConversations((prev) =>
                        prev.filter((c) => c.id !== conversationId),
                    );
                }
            } catch {
                setErrorMessage('Unable to delete this conversation.');
            } finally {
                setDeleting(false);
            }
        },
        [deleting, loadHistory],
    );

    const handleAssistantResponse = useCallback(
        async (
            response: Response,
            draftId: string,
            userMessageId?: string,
        ): Promise<void> => {
            if (response.status === 409) {
                const payload = (await response.json()) as {
                    message?: string;
                    pendingApprovals?: PendingApprovalItem[];
                    approvals?: PendingApprovalItem[];
                };
                setPendingApprovals(
                    payload.pendingApprovals ?? payload.approvals ?? [],
                );
                setErrorMessage(
                    payload.message ??
                        'Please confirm or cancel the pending action first.',
                );
                setMessages((prev) => prev.filter((msg) => msg.id !== draftId));

                return;
            }

            if (!response.ok || !response.body) {
                let message = 'Unable to complete that assistant request.';

                try {
                    const payload = (await response.json()) as {
                        message?: string;
                    };

                    if (payload.message) {
                        message = payload.message;
                    }
                } catch {
                    // Non-JSON error body
                }

                setErrorMessage(message);
                setMessages((prev) =>
                    prev.filter((msg) => msg.id !== draftId || msg.content),
                );

                return;
            }

            const contentType = response.headers.get('content-type') ?? '';

            if (contentType.includes('application/json')) {
                const payload = (await response.json()) as Record<
                    string,
                    unknown
                >;

                if (payload.type === 'workspace_clarification') {
                    updateMessage(draftId, (msg) => ({
                        ...msg,
                        content: String(payload.message ?? ''),
                        workspace_action: {
                            type: 'clarification',
                            reference: String(payload.reference ?? ''),
                            original_prompt: String(
                                payload.original_prompt ?? '',
                            ),
                            candidates:
                                (payload.candidates as AssistantWorkspaceOption[]) ??
                                [],
                        },
                    }));
                    await scrollDown();

                    return;
                }

                if (payload.type === 'workspace_notice') {
                    const noticeStatus =
                        payload.status === 'plan_restricted'
                            ? 'plan_restricted'
                            : payload.status === 'all_workspaces'
                              ? 'all_workspaces'
                              : 'unmatched';
                    const available =
                        (payload.available_workspaces as AssistantWorkspaceOption[]) ??
                        [];

                    updateMessage(draftId, (msg) => ({
                        ...msg,
                        content: String(payload.message ?? ''),
                        workspace_action: {
                            type: noticeStatus,
                            reference: String(payload.reference ?? ''),
                            active_workspace: payload.active_workspace as {
                                id: number;
                                name: string;
                                slug: string;
                            },
                            available_workspaces: available,
                        },
                    }));

                    if (available.length > 0) {
                        setAvailableWorkspaces(available);
                    }

                    await scrollDown();

                    return;
                }
            }

            let mutatingToolSucceeded = false;
            let workspaceRedirect: string | null = null;
            let receivedApprovalRequest = false;
            let completedStream = false;
            let streamError: string | null = null;
            let resolvedConversationId = activeConversationIdRef.current;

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
                        type === 'workspace_resolved' &&
                        event.team &&
                        typeof event.team === 'object'
                    ) {
                        const resolved = event.team as AssistantWorkspaceOption;
                        setScopedTeam(
                            resolved.slug === currentTeam?.slug
                                ? null
                                : resolved,
                        );
                        updateMessage(draftId, (msg) => ({
                            ...msg,
                            workspace_name: resolved.name,
                            workspace_slug: resolved.slug,
                            switched_from:
                                typeof event.previous_team_name === 'string'
                                    ? event.previous_team_name
                                    : null,
                        }));
                        resolvedConversationId = null;
                        setActiveConversationId(null);
                        await scrollDown();
                    } else if (
                        type === 'user_reaction' &&
                        typeof event.emoji === 'string' &&
                        userMessageId
                    ) {
                        updateMessage(userMessageId, (msg) => ({
                            ...msg,
                            reaction: event.emoji as string,
                        }));
                    } else if (
                        type === 'conversation' &&
                        typeof event.conversation_id === 'string'
                    ) {
                        resolvedConversationId = event.conversation_id;
                        setActiveConversationId(event.conversation_id);
                    } else if (
                        type === 'text_delta' &&
                        typeof event.delta === 'string'
                    ) {
                        updateMessage(draftId, (msg) => ({
                            ...msg,
                            content: msg.content + (event.delta as string),
                        }));
                        await scrollDown();
                    } else if (type === 'tool_call') {
                        const toolName = String(event.tool_name ?? '');

                        if (toolName !== 'AskUserInputTool') {
                            updateMessage(draftId, (msg) => ({
                                ...msg,
                                tool_calls: [
                                    ...msg.tool_calls,
                                    {
                                        id: String(event.tool_id ?? ''),
                                        name: toolName,
                                        successful: true,
                                        denied: false,
                                        answered: false,
                                    },
                                ],
                            }));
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
                                updateMessage(draftId, (msg) => ({
                                    ...msg,
                                    input_form:
                                        parsed as unknown as AssistantInputForm,
                                }));
                                await scrollDown();
                            }
                        } else if (toolName !== 'AskUserInputTool') {
                            updateMessage(draftId, (msg) => {
                                const exists = msg.tool_calls.some(
                                    (call) => call.id === toolId,
                                );

                                if (exists) {
                                    return {
                                        ...msg,
                                        tool_calls: msg.tool_calls.map(
                                            (call) =>
                                                call.id === toolId
                                                    ? {
                                                          ...call,
                                                          successful,
                                                          denied,
                                                          answered: true,
                                                      }
                                                    : call,
                                        ),
                                    };
                                }

                                if (toolName) {
                                    return {
                                        ...msg,
                                        tool_calls: [
                                            ...msg.tool_calls,
                                            {
                                                id: toolId,
                                                name: toolName,
                                                successful,
                                                denied,
                                                answered: true,
                                            },
                                        ],
                                    };
                                }

                                return msg;
                            });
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
                        setPendingApprovals(
                            (event.approvals as PendingApprovalItem[]) ?? [],
                        );
                        await scrollDown();
                    } else if (type === 'approval_mismatch') {
                        receivedApprovalRequest = true;
                        setPendingApprovals(
                            (event.approvals as PendingApprovalItem[]) ?? [],
                        );
                        streamError =
                            typeof event.message === 'string'
                                ? event.message
                                : 'Pending actions changed; please review again.';
                        setErrorMessage(streamError);
                    } else if (type === 'error') {
                        streamError =
                            typeof event.message === 'string'
                                ? event.message
                                : 'The assistant could not complete this request.';
                        setErrorMessage(streamError);
                    }
                }
            }

            if (!completedStream) {
                throw new Error('Incomplete assistant response.');
            }

            if (
                !receivedApprovalRequest &&
                pendingApprovalsRef.current.length > 0 &&
                !streamError
            ) {
                setPendingApprovals([]);
            }

            if (workspaceRedirect) {
                router.visit(workspaceRedirect);

                return;
            }

            if (resolvedConversationId) {
                await loadHistory(resolvedConversationId);

                if (streamError) {
                    setErrorMessage((curr) => curr ?? streamError);
                }
            } else if (streamError) {
                setMessages((prev) =>
                    prev.filter(
                        (msg) =>
                            msg.id !== draftId ||
                            msg.content ||
                            msg.tool_calls.length > 0 ||
                            msg.input_form ||
                            msg.workspace_action,
                    ),
                );
            }

            if (mutatingToolSucceeded) {
                router.reload();
            }
        },
        [currentTeam?.slug, loadHistory, scrollDown, updateMessage],
    );

    const sendPrompt = useCallback(
        async (
            overridePrompt?: string,
            sendOptions: { workspaceLocked?: boolean } = {},
        ): Promise<void> => {
            const slug = activeTeamRef.current?.slug;
            const text = (overridePrompt ?? promptInput).trim();
            const filesToSend = overridePrompt
                ? []
                : [...pendingAttachmentsRef.current];

            if (
                !slug ||
                (!text && filesToSend.length === 0) ||
                streamingRef.current ||
                pendingApprovalsRef.current.length > 0
            ) {
                return;
            }

            if (!overridePrompt) {
                setPromptInput('');
                setPendingAttachments([]);
            }

            suggestionsRequestSeqRef.current += 1;
            setLoadingSuggestions(false);
            setFollowUpSuggestions([]);
            setErrorMessage(null);
            setStreaming(true);

            const optimisticAttachments: AssistantMessageAttachment[] =
                filesToSend.map((item, idx) => {
                    if (item.previewUrl) {
                        optimisticPreviewUrlsRef.current.push(item.previewUrl);
                    }

                    return {
                        index: idx,
                        name: item.name,
                        kind: item.kind,
                        url: item.previewUrl ?? '',
                    };
                });

            const userMessageId = `user-${Date.now()}`;
            const assistantDraftId = `assistant-${Date.now()}`;

            setMessages((prev) => [
                ...prev,
                {
                    id: userMessageId,
                    role: 'user',
                    content:
                        text ||
                        (filesToSend.length > 0
                            ? 'Please review the attached file(s).'
                            : ''),
                    attachments: optimisticAttachments,
                    tool_calls: [],
                    reaction: null,
                },
                {
                    id: assistantDraftId,
                    role: 'assistant',
                    content: '',
                    attachments: [],
                    tool_calls: [],
                },
            ]);
            await scrollDown();

            try {
                let response: Response;

                if (filesToSend.length > 0) {
                    const formData = new FormData();

                    if (text) {
                        formData.append('message', text);
                    }

                    if (activeConversationIdRef.current) {
                        formData.append(
                            'conversation_id',
                            activeConversationIdRef.current,
                        );
                    }

                    if (sendOptions.workspaceLocked) {
                        formData.append('workspace_locked', '1');
                    }

                    for (const item of filesToSend) {
                        formData.append('attachments[]', item.file);
                    }

                    response = await fetch(assistantMessagesUrl(slug), {
                        method: 'POST',
                        credentials: 'same-origin',
                        headers: {
                            Accept: 'text/event-stream, application/json',
                            'X-XSRF-TOKEN': readXsrfToken(),
                        },
                        body: formData,
                    });
                } else {
                    response = await fetch(assistantMessagesUrl(slug), {
                        method: 'POST',
                        credentials: 'same-origin',
                        headers: {
                            Accept: 'text/event-stream, application/json',
                            'Content-Type': 'application/json',
                            'X-XSRF-TOKEN': readXsrfToken(),
                        },
                        body: JSON.stringify({
                            message: text,
                            conversation_id: activeConversationIdRef.current,
                            ...(sendOptions.workspaceLocked
                                ? { workspace_locked: true }
                                : {}),
                        }),
                    });
                }

                await handleAssistantResponse(
                    response,
                    assistantDraftId,
                    userMessageId,
                );
            } catch {
                setErrorMessage(
                    'Connection lost while talking to Farmwell Assistant.',
                );
            } finally {
                setStreaming(false);
            }

            if (
                activeConversationIdRef.current &&
                pendingApprovalsRef.current.length === 0 &&
                !errorMessageRef.current
            ) {
                void fetchFollowUpSuggestions(activeConversationIdRef.current);
            }
        },
        [
            fetchFollowUpSuggestions,
            handleAssistantResponse,
            promptInput,
            scrollDown,
        ],
    );

    const switchWorkspaceContext = useCallback(
        async (
            target: AssistantWorkspaceOption,
            switchOptions: {
                rerunPrompt?: string;
                lockWorkspace?: boolean;
            } = {},
        ): Promise<void> => {
            if (streamingRef.current) {
                return;
            }

            const nextScoped =
                target.slug === currentTeam?.slug ? null : target;
            setScopedTeam(nextScoped);
            activeTeamRef.current =
                nextScoped ??
                (currentTeam
                    ? {
                          id: currentTeam.id,
                          name: currentTeam.name,
                          slug: currentTeam.slug,
                      }
                    : null);
            historyRequestSeqRef.current += 1;
            suggestionsRequestSeqRef.current += 1;
            setLoadingHistory(false);
            setLoadingSuggestions(false);
            setConversations([]);
            setActiveConversationId(null);
            setMessages([]);
            setPendingApprovals([]);
            setFollowUpSuggestions([]);
            setErrorMessage(null);

            if (switchOptions.rerunPrompt) {
                await sendPrompt(switchOptions.rerunPrompt, {
                    workspaceLocked: switchOptions.lockWorkspace ?? true,
                });

                return;
            }

            await loadHistory(null, false);
        },
        [currentTeam, loadHistory, sendPrompt],
    );

    const openActiveWorkspacePage = useCallback((): void => {
        const slug = activeTeamRef.current?.slug;

        if (!slug) {
            return;
        }

        router.visit(assistantIndexUrl(slug, activeConversationIdRef.current));
    }, []);

    const resolveApproval = useCallback(
        async (
            id: string,
            decision: AssistantApprovalDecision,
        ): Promise<void> => {
            const slug = activeTeamRef.current?.slug;
            const conversationId = activeConversationIdRef.current;

            if (
                !slug ||
                !conversationId ||
                streamingRef.current ||
                loadingHistory
            ) {
                return;
            }

            const decisions = selectApprovalDecision(id, decision);

            if (!decisions) {
                return;
            }

            const scope = scopeKeyRef.current;
            suggestionsRequestSeqRef.current += 1;
            setLoadingSuggestions(false);
            setFollowUpSuggestions([]);
            setErrorMessage(null);
            setStreaming(true);

            const assistantDraftId = `assistant-resume-${Date.now()}`;
            setMessages((prev) => [
                ...prev,
                {
                    id: assistantDraftId,
                    role: 'assistant',
                    content: '',
                    attachments: [],
                    tool_calls: [],
                },
            ]);
            await scrollDown();

            try {
                const response = await fetch(
                    assistantApprovalsUrl(slug, conversationId),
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

                if (scope === scopeKeyRef.current) {
                    await handleAssistantResponse(response, assistantDraftId);
                }
            } catch {
                if (scope === scopeKeyRef.current) {
                    await loadHistory(conversationId);
                    setErrorMessage(
                        (curr) =>
                            curr ??
                            'Connection lost while submitting decisions. Review the current status before trying again.',
                    );
                }
            } finally {
                setStreaming(false);
            }

            if (
                scope === scopeKeyRef.current &&
                activeConversationIdRef.current &&
                pendingApprovalsRef.current.length === 0 &&
                !errorMessageRef.current
            ) {
                void fetchFollowUpSuggestions(activeConversationIdRef.current);
            }
        },
        [
            fetchFollowUpSuggestions,
            handleAssistantResponse,
            loadHistory,
            loadingHistory,
            scrollDown,
            selectApprovalDecision,
        ],
    );

    return {
        currentTeam,
        activeTeam,
        availableWorkspaces,
        isCrossWorkspaceContext,
        canUseAssistant,
        loadingHistory,
        streaming,
        deleting,
        promptInput,
        setPromptInput,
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
    };
}
