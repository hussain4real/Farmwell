import { router, usePage } from '@inertiajs/react';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useAssistantApprovalDecisions } from '@/hooks/useAssistantApprovalDecisions';
import {
    MAX_ASSISTANT_CONVERSATION_TITLE_LENGTH,
    MAX_ASSISTANT_MESSAGE_LENGTH,
    assistantDraftAuthScope,
    clearAssistantDrafts,
    consumeAssistantNavigationHandoff,
    countMessageChars,
    filterConversationsByQuery,
    normalizeConversationTitle,
    readAssistantDraft,
    stashAssistantNavigationHandoff,
    writeAssistantDraft,
} from '@/lib/assistantUi';
import { readXsrfToken } from '@/lib/offlineLogQueue';
import type {
    AssistantApprovalDecision,
    AssistantInputForm,
    PendingApprovalItem,
} from '@/types/assistant';

export { MAX_ASSISTANT_MESSAGE_LENGTH };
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
    kind: 'image' | 'audio' | 'document';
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
    created_at?: string | null;
};

export type AssistantConversation = {
    id: string;
    title: string | null;
    updated_at: string | null;
};

export type AssistantRenameResult = {
    ok: boolean;
    error?: string;
};

const CONVERSATIONS_PAGE_SIZE = 20;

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
    scrollToBottom?: (options?: { force?: boolean }) => Promise<void> | void;
};

type FailedPromptSnapshot = {
    prompt: string;
    files: File[];
    workspaceLocked?: boolean;
};

type LoadHistoryOptions = {
    silent?: boolean;
    forceScroll?: boolean;
    preserveNewConversation?: boolean;
};

function isAbortError(error: unknown): boolean {
    if (error instanceof DOMException && error.name === 'AbortError') {
        return true;
    }

    if (error instanceof Error && error.name === 'AbortError') {
        return true;
    }

    return false;
}

function buildOptimisticConversationTitle(text: string): string {
    const collapsed = text.replace(/\s+/g, ' ').trim();

    if (!collapsed) {
        return 'New conversation';
    }

    const chars = Array.from(collapsed);

    if (chars.length <= 60) {
        return collapsed;
    }

    return `${chars.slice(0, 57).join('')}…`;
}

function buildAttachmentItemFromFile(file: File): PendingAssistantAttachment {
    const ext = file.name.split('.').pop()?.toLowerCase() ?? '';
    const isImage =
        file.type.startsWith('image/') ||
        ['jpg', 'jpeg', 'png', 'webp', 'gif'].includes(ext);

    return {
        id: `att-${Date.now()}-${Math.random().toString(36).slice(2, 8)}`,
        file,
        name: file.name,
        size: file.size,
        kind: isImage ? 'image' : 'document',
        previewUrl:
            isImage && typeof URL !== 'undefined'
                ? URL.createObjectURL(file)
                : null,
    };
}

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

function assistantConversationsUrl(slug: string, params?: URLSearchParams) {
    const base = `/${encodeURIComponent(slug)}/assistant/conversations`;
    const query = params?.toString();

    return query ? `${base}?${query}` : base;
}

export function useFarmwellAssistant(
    options: UseFarmwellAssistantOptions = {},
) {
    const page = usePage();
    const currentTeam = page.props.currentTeam ?? null;
    const billing = page.props.currentTeamFeatures?.billing;
    const allowsAssistantPlan =
        page.props.currentTeamFeatures?.plan?.allowsAssistant === true;
    const canAccessAssistant = Boolean(
        currentTeam &&
        !page.props.platformAccess &&
        (allowsAssistantPlan ||
            billing?.effectivePlan === 'starter' ||
            billing?.canUseAssistant === true),
    );
    const canUseAssistant = Boolean(
        currentTeam &&
        !page.props.platformAccess &&
        (billing?.canUseAssistant ?? allowsAssistantPlan),
    );
    const isStarterBilling = billing?.effectivePlan === 'starter';
    const isStarterBillingRef = useRef(isStarterBilling);
    useEffect(() => {
        isStarterBillingRef.current = isStarterBilling;
    }, [isStarterBilling]);
    const draftAuthScope = assistantDraftAuthScope({
        userId: page.props.auth?.user?.id,
        impersonationId: page.props.platformImpersonation?.id,
        platformAccessId: page.props.platformAccess?.id,
    });

    const [loadingHistory, setLoadingHistory] = useState(false);
    const [streaming, setStreaming] = useState(false);
    const [deleting, setDeleting] = useState(false);
    const [promptInput, setPromptInputState] = useState<string>(() =>
        readAssistantDraft(currentTeam?.slug, draftAuthScope),
    );
    const [errorMessage, setErrorMessage] = useState<string | null>(null);
    const [canRetry, setCanRetry] = useState(false);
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
    const {
        choices: approvalChoices,
        select: selectApprovalDecision,
        clear: clearApprovalDecision,
        approveAll: approveAllApprovalDecisions,
    } = useAssistantApprovalDecisions(pendingApprovals);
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
    const [hasMoreConversations, setHasMoreConversations] = useState(false);
    const [loadingMoreConversations, setLoadingMoreConversations] =
        useState(false);
    const [renamingConversationId, setRenamingConversationId] = useState<
        string | null
    >(null);
    const [conversationSearchQuery, setConversationSearchQueryState] =
        useState('');
    const [searchResults, setSearchResults] = useState<AssistantConversation[]>(
        [],
    );
    const [searchHasMore, setSearchHasMore] = useState(false);
    const [serverSearchActive, setServerSearchActive] = useState(false);
    const [searchingConversations, setSearchingConversations] = useState(false);
    const [searchRevision, setSearchRevision] = useState(0);
    const [conversationSearchError, setConversationSearchError] = useState<
        string | null
    >(null);

    const copyResetTimerRef = useRef<ReturnType<typeof setTimeout> | null>(
        null,
    );
    const historyRequestSeqRef = useRef(0);
    const suggestionsRequestSeqRef = useRef(0);
    const conversationsListSeqRef = useRef(0);
    const searchAbortControllerRef = useRef<AbortController | null>(null);
    const loadMoreAbortControllerRef = useRef<AbortController | null>(null);
    const deletedConversationIdsRef = useRef<Set<string>>(new Set());
    const renameSeqRef = useRef(0);
    const renamedConversationsRef = useRef<
        Map<string, { seq: number; title: string }>
    >(new Map());
    const unreconciledConversationIdsRef = useRef<Set<string>>(new Set());
    const streamAbortControllerRef = useRef<AbortController | null>(null);
    const lastFailedRequestRef = useRef<FailedPromptSnapshot | null>(null);
    const optimisticPreviewUrlsRef = useRef<string[]>([]);
    const optionsRef = useRef(options);
    const pendingAttachmentsRef = useRef(pendingAttachments);
    const conversationsRef = useRef(conversations);
    const conversationsWorkspaceSlugRef = useRef<string | null>(null);
    const hasMoreConversationsRef = useRef(hasMoreConversations);
    const loadingMoreConversationsRef = useRef(loadingMoreConversations);
    const renamingConversationIdRef = useRef(renamingConversationId);
    const conversationSearchQueryRef = useRef(conversationSearchQuery);
    const searchResultsRef = useRef(searchResults);
    const searchHasMoreRef = useRef(searchHasMore);
    const serverSearchActiveRef = useRef(serverSearchActive);
    const activeConversationIdRef = useRef(activeConversationId);
    const startedNewConversationRef = useRef(false);
    const preserveNewConversationOnNextHistoryLoadRef = useRef(false);
    const messagesRef = useRef(messages);
    const pendingApprovalsRef = useRef(pendingApprovals);
    const streamingRef = useRef(streaming);
    const errorMessageRef = useRef(errorMessage);
    const followUpSuggestionsRef = useRef(followUpSuggestions);
    const loadHistoryRef = useRef<
        (
            conversationId?: string | null,
            allowNotFoundFallback?: boolean,
            loadOptions?: LoadHistoryOptions,
        ) => Promise<void>
    >(async () => {});

    const setStreamingSync = useCallback((next: boolean): void => {
        streamingRef.current = next;
        setStreaming(next);
    }, []);

    const setActiveConversationIdSync = useCallback(
        (next: string | null): void => {
            activeConversationIdRef.current = next;
            setActiveConversationId(next);
        },
        [],
    );

    const setMessagesSync = useCallback(
        (
            next:
                | AssistantMessage[]
                | ((prev: AssistantMessage[]) => AssistantMessage[]),
        ): void => {
            const resolved =
                typeof next === 'function' ? next(messagesRef.current) : next;
            messagesRef.current = resolved;
            setMessages(resolved);
        },
        [],
    );

    const setPendingApprovalsSync = useCallback(
        (
            next:
                | PendingApprovalItem[]
                | ((prev: PendingApprovalItem[]) => PendingApprovalItem[]),
        ): void => {
            const resolved =
                typeof next === 'function'
                    ? next(pendingApprovalsRef.current)
                    : next;
            pendingApprovalsRef.current = resolved;
            setPendingApprovals(resolved);
        },
        [],
    );

    const setErrorMessageSync = useCallback(
        (
            next: string | null | ((prev: string | null) => string | null),
        ): void => {
            const resolved =
                typeof next === 'function'
                    ? next(errorMessageRef.current)
                    : next;
            errorMessageRef.current = resolved;
            setErrorMessage(resolved);
        },
        [],
    );

    const setFollowUpSuggestionsSync = useCallback((next: string[]): void => {
        followUpSuggestionsRef.current = next;
        setFollowUpSuggestions(next);
    }, []);

    const setPendingAttachmentsSync = useCallback(
        (
            next:
                | PendingAssistantAttachment[]
                | ((
                      prev: PendingAssistantAttachment[],
                  ) => PendingAssistantAttachment[]),
        ): void => {
            const resolved =
                typeof next === 'function'
                    ? next(pendingAttachmentsRef.current)
                    : next;
            pendingAttachmentsRef.current = resolved;
            setPendingAttachments(resolved);
        },
        [],
    );

    const setConversationsSync = useCallback(
        (
            next:
                | AssistantConversation[]
                | ((prev: AssistantConversation[]) => AssistantConversation[]),
        ): void => {
            const resolved =
                typeof next === 'function'
                    ? next(conversationsRef.current)
                    : next;
            conversationsRef.current = resolved;
            setConversations(resolved);
        },
        [],
    );

    const setHasMoreConversationsSync = useCallback((next: boolean): void => {
        hasMoreConversationsRef.current = next;
        setHasMoreConversations(next);
    }, []);

    const setLoadingMoreConversationsSync = useCallback(
        (next: boolean): void => {
            loadingMoreConversationsRef.current = next;
            setLoadingMoreConversations(next);
        },
        [],
    );

    const setRenamingConversationIdSync = useCallback(
        (next: string | null): void => {
            renamingConversationIdRef.current = next;
            setRenamingConversationId(next);
        },
        [],
    );

    const setSearchResultsSync = useCallback(
        (
            next:
                | AssistantConversation[]
                | ((prev: AssistantConversation[]) => AssistantConversation[]),
        ): void => {
            const resolved =
                typeof next === 'function'
                    ? next(searchResultsRef.current)
                    : next;
            searchResultsRef.current = resolved;
            setSearchResults(resolved);
        },
        [],
    );

    const setSearchHasMoreSync = useCallback((next: boolean): void => {
        searchHasMoreRef.current = next;
        setSearchHasMore(next);
    }, []);

    const setServerSearchActiveSync = useCallback((next: boolean): void => {
        serverSearchActiveRef.current = next;
        setServerSearchActive(next);
    }, []);

    const abortConversationSearch = useCallback((): void => {
        if (searchAbortControllerRef.current) {
            searchAbortControllerRef.current.abort();
            searchAbortControllerRef.current = null;
        }
    }, []);

    const cancelPendingLoadMore = useCallback((): void => {
        if (loadMoreAbortControllerRef.current) {
            loadMoreAbortControllerRef.current.abort();
            loadMoreAbortControllerRef.current = null;
        }

        setLoadingMoreConversationsSync(false);
    }, [setLoadingMoreConversationsSync]);

    const refreshActiveServerSearch = useCallback((): void => {
        abortConversationSearch();
        cancelPendingLoadMore();
        conversationsListSeqRef.current += 1;
        setConversationSearchError(null);

        if (
            conversationSearchQueryRef.current.trim() &&
            hasMoreConversationsRef.current
        ) {
            setSearchResultsSync([]);
            setSearchHasMoreSync(false);
            setServerSearchActiveSync(false);
            setSearchingConversations(true);
            setSearchRevision((prev) => prev + 1);
        } else {
            setSearchingConversations(false);
        }
    }, [
        abortConversationSearch,
        cancelPendingLoadMore,
        setSearchHasMoreSync,
        setSearchResultsSync,
        setServerSearchActiveSync,
    ]);

    const retryConversationSearch = useCallback((): void => {
        if (
            !conversationSearchQueryRef.current.trim() ||
            !hasMoreConversationsRef.current
        ) {
            return;
        }

        refreshActiveServerSearch();
    }, [refreshActiveServerSearch]);

    const applyPendingRenames = useCallback(
        (
            items: AssistantConversation[],
            snapshotSeq: number,
        ): AssistantConversation[] => {
            const renamed = renamedConversationsRef.current;

            if (renamed.size === 0) {
                return items;
            }

            return items.map((conv) => {
                const override = renamed.get(conv.id);

                if (!override || override.seq <= snapshotSeq) {
                    return conv;
                }

                return {
                    ...conv,
                    title: override.title,
                };
            });
        },
        [],
    );

    const resetConversationListState = useCallback((): void => {
        abortConversationSearch();
        cancelPendingLoadMore();
        conversationsListSeqRef.current += 1;
        deletedConversationIdsRef.current.clear();
        renamedConversationsRef.current.clear();
        unreconciledConversationIdsRef.current.clear();
        conversationsWorkspaceSlugRef.current = null;
        conversationSearchQueryRef.current = '';
        setConversationSearchQueryState('');
        setConversationSearchError(null);
        setConversationsSync([]);
        setHasMoreConversationsSync(false);
        setRenamingConversationIdSync(null);
        setSearchResultsSync([]);
        setSearchHasMoreSync(false);
        setServerSearchActiveSync(false);
        setSearchingConversations(false);
    }, [
        abortConversationSearch,
        cancelPendingLoadMore,
        setConversationsSync,
        setHasMoreConversationsSync,
        setRenamingConversationIdSync,
        setSearchHasMoreSync,
        setSearchResultsSync,
        setServerSearchActiveSync,
    ]);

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
    const canSendPrompts = isCrossWorkspaceContext || canUseAssistant;

    const assistantScopeKey = [
        currentTeam?.slug ?? '',
        page.props.auth?.user?.id ?? '',
        page.props.platformImpersonation?.id ?? '',
        page.props.platformAccess?.id ?? '',
    ].join(':');
    const scopeKeyRef = useRef(assistantScopeKey);
    const draftAuthScopeRef = useRef(draftAuthScope);

    useEffect(() => {
        optionsRef.current = options;
    }, [options]);

    useEffect(() => {
        pendingAttachmentsRef.current = pendingAttachments;
    }, [pendingAttachments]);

    useEffect(() => {
        activeTeamRef.current = activeTeam;
    }, [activeTeam]);

    useEffect(() => {
        scopeKeyRef.current = assistantScopeKey;
    }, [assistantScopeKey]);

    useEffect(() => {
        draftAuthScopeRef.current = draftAuthScope;
        clearAssistantDrafts(draftAuthScope);
    }, [draftAuthScope]);

    const setPromptInput = useCallback((next: string): void => {
        setPromptInputState(next);
        writeAssistantDraft(
            activeTeamRef.current?.slug,
            draftAuthScopeRef.current,
            next,
        );
    }, []);

    const canSend =
        canSendPrompts &&
        !streaming &&
        !loadingHistory &&
        pendingApprovals.length === 0 &&
        countMessageChars(promptInput.trim()) <= MAX_ASSISTANT_MESSAGE_LENGTH &&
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

        setPendingAttachmentsSync([]);
    }, [setPendingAttachmentsSync]);

    const abortActiveStream = useCallback((): void => {
        if (streamAbortControllerRef.current) {
            streamAbortControllerRef.current.abort();
            streamAbortControllerRef.current = null;
        }
    }, []);

    const stopStreaming = useCallback((): void => {
        abortActiveStream();
    }, [abortActiveStream]);

    const dismissError = useCallback((): void => {
        setErrorMessageSync(null);
        lastFailedRequestRef.current = null;
        setCanRetry(false);
    }, [setErrorMessageSync]);

    const scrollDown = useCallback(async (force = false): Promise<void> => {
        await Promise.resolve();
        await optionsRef.current.scrollToBottom?.({ force });
    }, []);

    const updateMessage = useCallback(
        (id: string, updater: (msg: AssistantMessage) => AssistantMessage) => {
            setMessagesSync((prev) =>
                prev.map((msg) => (msg.id === id ? updater(msg) : msg)),
            );
        },
        [setMessagesSync],
    );

    useEffect(() => {
        return () => {
            abortActiveStream();
            abortConversationSearch();
            cancelPendingLoadMore();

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
    }, [
        abortActiveStream,
        abortConversationSearch,
        cancelPendingLoadMore,
        revokeOptimisticPreviewUrls,
    ]);

    const prevScopeKeyRef = useRef(assistantScopeKey);

    useEffect(() => {
        if (prevScopeKeyRef.current === assistantScopeKey) {
            return;
        }

        prevScopeKeyRef.current = assistantScopeKey;
        draftAuthScopeRef.current = draftAuthScope;
        clearAssistantDrafts(draftAuthScope);
        abortActiveStream();
        historyRequestSeqRef.current += 1;
        suggestionsRequestSeqRef.current += 1;
        lastFailedRequestRef.current = null;
        setCanRetry(false);
        setLoadingHistory(false);
        setLoadingSuggestions(false);
        resetConversationListState();
        startedNewConversationRef.current = false;
        preserveNewConversationOnNextHistoryLoadRef.current = false;
        setActiveConversationIdSync(null);
        setMessagesSync([]);
        setPendingApprovalsSync([]);
        setStarterPrompts([]);
        setFollowUpSuggestionsSync([]);
        setAvailableWorkspaces([]);
        setScopedTeam(null);
        activeTeamRef.current = currentTeam
            ? {
                  id: currentTeam.id,
                  name: currentTeam.name,
                  slug: currentTeam.slug,
              }
            : null;
        setPromptInputState(
            readAssistantDraft(currentTeam?.slug, draftAuthScope),
        );
        setErrorMessageSync(null);
        clearPendingAttachments();
        revokeOptimisticPreviewUrls();
        optionsRef.current.onScopeReset?.();
    }, [
        abortActiveStream,
        assistantScopeKey,
        clearPendingAttachments,
        currentTeam,
        draftAuthScope,
        resetConversationListState,
        revokeOptimisticPreviewUrls,
        setActiveConversationIdSync,
        setErrorMessageSync,
        setFollowUpSuggestionsSync,
        setMessagesSync,
        setPendingApprovalsSync,
    ]);

    const addAttachments = useCallback(
        (input: FileList | File[]): void => {
            const incoming = Array.from(input);

            if (incoming.length === 0) {
                return;
            }

            setErrorMessageSync(null);

            setPendingAttachmentsSync((prev) => {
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
                    setErrorMessageSync(nextError);
                }

                return next;
            });
        },
        [setErrorMessageSync, setPendingAttachmentsSync],
    );

    useEffect(() => {
        const handoff = consumeAssistantNavigationHandoff(
            currentTeam?.slug,
            draftAuthScope,
        );

        if (handoff.preserveNewConversation) {
            startedNewConversationRef.current = true;
            preserveNewConversationOnNextHistoryLoadRef.current = true;
        }

        if (handoff.files.length > 0) {
            addAttachments(handoff.files);
        }
    }, [addAttachments, currentTeam?.slug, draftAuthScope]);

    const stashNavigationHandoff = useCallback(
        (targetTeamSlug?: string | null): void => {
            const slug = targetTeamSlug ?? activeTeamRef.current?.slug;
            const files = pendingAttachmentsRef.current.map(
                (item) => item.file,
            );
            const preserveNewConversation =
                activeConversationIdRef.current === null &&
                startedNewConversationRef.current;

            stashAssistantNavigationHandoff(slug, draftAuthScopeRef.current, {
                files,
                preserveNewConversation,
            });
        },
        [],
    );

    const removeAttachment = useCallback(
        (id: string): void => {
            setPendingAttachmentsSync((prev) => {
                const target = prev.find((item) => item.id === id);

                if (target?.previewUrl) {
                    URL.revokeObjectURL(target.previewUrl);
                }

                return prev.filter((item) => item.id !== id);
            });
        },
        [setPendingAttachmentsSync],
    );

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
                !canSendPrompts ||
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
                    setFollowUpSuggestionsSync(payload.suggestions ?? []);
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
        [canSendPrompts, scrollDown, setFollowUpSuggestionsSync],
    );

    const loadHistory = useCallback(
        async (
            conversationId: string | null = null,
            allowNotFoundFallback = true,
            loadOptions: LoadHistoryOptions = {},
        ): Promise<void> => {
            const team = activeTeamRef.current;
            const slug = team?.slug;

            if (!slug || !canAccessAssistant) {
                return;
            }

            const shouldPreserveNew =
                conversationId === null &&
                (loadOptions.preserveNewConversation === true ||
                    preserveNewConversationOnNextHistoryLoadRef.current);
            preserveNewConversationOnNextHistoryLoadRef.current = false;
            const silent = loadOptions.silent === true;
            const shouldScroll = loadOptions.forceScroll ?? !silent;
            const requestSeq = ++historyRequestSeqRef.current;
            const renameSnapshotSeq = renameSeqRef.current;
            suggestionsRequestSeqRef.current += 1;
            setLoadingSuggestions(false);

            if (!silent) {
                setLoadingHistory(true);
                setErrorMessageSync(null);
            }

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
                    setActiveConversationIdSync(null);
                    setMessagesSync([]);
                    setPendingApprovalsSync([]);
                    setFollowUpSuggestionsSync([]);
                    await loadHistoryRef.current(null, false, loadOptions);

                    return;
                }

                if (!response.ok) {
                    throw new Error('Failed to load assistant history.');
                }

                const payload = (await response.json()) as {
                    conversations: AssistantConversation[];
                    hasMoreConversations?: boolean;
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
                const deletedIds = deletedConversationIdsRef.current;
                const fresh = applyPendingRenames(
                    (payload.conversations ?? []).filter(
                        (conv) => !deletedIds.has(conv.id),
                    ),
                    renameSnapshotSeq,
                );
                const freshIds = new Set(fresh.map((conv) => conv.id));
                const sameWorkspaceList =
                    conversationsWorkspaceSlugRef.current === slug;
                const retainedOlder =
                    sameWorkspaceList && payload.hasMoreConversations === true
                        ? conversationsRef.current.filter(
                              (conv) =>
                                  !freshIds.has(conv.id) &&
                                  !deletedIds.has(conv.id),
                          )
                        : [];

                const prevConversations = conversationsRef.current;
                const prevHasMore = hasMoreConversationsRef.current;
                const nextConversations =
                    retainedOlder.length > 0
                        ? [...fresh, ...retainedOlder]
                        : fresh;
                const nextHasMore =
                    retainedOlder.length > 0
                        ? prevHasMore
                        : Boolean(payload.hasMoreConversations);
                const activeQuery = conversationSearchQueryRef.current
                    .trim()
                    .toLowerCase();
                const unreconciledIds = unreconciledConversationIdsRef.current;
                let shouldRefreshSearch = false;

                if (activeQuery && nextHasMore) {
                    if (!sameWorkspaceList || !prevHasMore) {
                        shouldRefreshSearch = true;
                    } else {
                        const prevById = new Map(
                            prevConversations.map((conv) => [conv.id, conv]),
                        );
                        const searchById = new Map(
                            searchResultsRef.current.map((conv) => [
                                conv.id,
                                conv,
                            ]),
                        );

                        for (const conv of fresh) {
                            const prev = prevById.get(conv.id);
                            const changed =
                                !prev ||
                                unreconciledIds.has(conv.id) ||
                                (prev.title ?? '') !== (conv.title ?? '') ||
                                (prev.updated_at ?? null) !==
                                    (conv.updated_at ?? null);

                            if (!changed) {
                                continue;
                            }

                            const matchesQuery = (conv.title || '')
                                .toLowerCase()
                                .includes(activeQuery);

                            if (matchesQuery || searchById.has(conv.id)) {
                                shouldRefreshSearch = true;
                                break;
                            }
                        }
                    }
                }

                for (const conv of fresh) {
                    unreconciledIds.delete(conv.id);
                }

                conversationsWorkspaceSlugRef.current = slug;
                setConversationsSync(nextConversations);
                setHasMoreConversationsSync(nextHasMore);

                if (shouldRefreshSearch) {
                    refreshActiveServerSearch();
                }

                if (shouldPreserveNew) {
                    startedNewConversationRef.current = true;
                    setActiveConversationIdSync(null);
                    setMessagesSync([]);
                    setPendingApprovalsSync([]);
                    setFollowUpSuggestionsSync([]);
                } else {
                    startedNewConversationRef.current = false;
                    setActiveConversationIdSync(
                        payload.activeConversationId ?? null,
                    );
                    setMessagesSync(
                        (payload.messages ?? []).map((msg) => ({
                            ...msg,
                            attachments: msg.attachments ?? [],
                            tool_calls: msg.tool_calls ?? [],
                            created_at: msg.created_at ?? null,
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
                    setPendingApprovalsSync(payload.pendingApprovals ?? []);
                    setFollowUpSuggestionsSync(
                        payload.followUpSuggestions ?? [],
                    );
                }

                setStarterPrompts(payload.starterPrompts ?? []);

                if (payload.availableWorkspaces) {
                    setAvailableWorkspaces(payload.availableWorkspaces);
                }

                if (shouldScroll) {
                    await scrollDown(true);
                }
            } catch {
                if (requestSeq === historyRequestSeqRef.current && !silent) {
                    setErrorMessageSync(
                        'Unable to load assistant conversations right now.',
                    );
                }
            } finally {
                if (requestSeq === historyRequestSeqRef.current && !silent) {
                    setLoadingHistory(false);
                }
            }
        },
        [
            applyPendingRenames,
            canAccessAssistant,
            isCrossWorkspaceContext,
            refreshActiveServerSearch,
            revokeOptimisticPreviewUrls,
            scrollDown,
            setActiveConversationIdSync,
            setConversationsSync,
            setErrorMessageSync,
            setFollowUpSuggestionsSync,
            setHasMoreConversationsSync,
            setMessagesSync,
            setPendingApprovalsSync,
        ],
    );

    useEffect(() => {
        loadHistoryRef.current = loadHistory;
    }, [loadHistory]);

    const startNewConversation = useCallback((): void => {
        abortActiveStream();
        historyRequestSeqRef.current += 1;
        suggestionsRequestSeqRef.current += 1;
        lastFailedRequestRef.current = null;
        setCanRetry(false);
        setLoadingHistory(false);
        setLoadingSuggestions(false);
        startedNewConversationRef.current = true;
        preserveNewConversationOnNextHistoryLoadRef.current = false;
        setActiveConversationIdSync(null);
        setMessagesSync([]);
        setPendingApprovalsSync([]);
        setFollowUpSuggestionsSync([]);
        setErrorMessageSync(null);
        clearPendingAttachments();
    }, [
        abortActiveStream,
        clearPendingAttachments,
        setActiveConversationIdSync,
        setErrorMessageSync,
        setFollowUpSuggestionsSync,
        setMessagesSync,
        setPendingApprovalsSync,
    ]);

    const selectConversation = useCallback(
        async (id: string): Promise<void> => {
            if (
                !id ||
                id === activeConversationIdRef.current ||
                streamingRef.current
            ) {
                return;
            }

            abortActiveStream();
            lastFailedRequestRef.current = null;
            setCanRetry(false);
            startedNewConversationRef.current = false;
            preserveNewConversationOnNextHistoryLoadRef.current = false;
            setActiveConversationIdSync(id);
            setMessagesSync([]);
            setPendingApprovalsSync([]);
            setFollowUpSuggestionsSync([]);
            setErrorMessageSync(null);

            await loadHistory(id, true, { forceScroll: true });
        },
        [
            abortActiveStream,
            loadHistory,
            setActiveConversationIdSync,
            setErrorMessageSync,
            setFollowUpSuggestionsSync,
            setMessagesSync,
            setPendingApprovalsSync,
        ],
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
            setErrorMessageSync(null);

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
                    deletedConversationIdsRef.current.add(conversationId);
                    renamedConversationsRef.current.delete(conversationId);
                    refreshActiveServerSearch();
                    setConversationsSync((prev) =>
                        prev.filter((c) => c.id !== conversationId),
                    );
                    setSearchResultsSync((prev) =>
                        prev.filter((c) => c.id !== conversationId),
                    );

                    if (deletingActive) {
                        setActiveConversationIdSync(null);
                        setMessagesSync([]);
                        setPendingApprovalsSync([]);
                        setFollowUpSuggestionsSync([]);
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

                    setErrorMessageSync(message);

                    return;
                }

                deletedConversationIdsRef.current.add(conversationId);
                renamedConversationsRef.current.delete(conversationId);
                refreshActiveServerSearch();
                setConversationsSync((prev) =>
                    prev.filter((c) => c.id !== conversationId),
                );
                setSearchResultsSync((prev) =>
                    prev.filter((c) => c.id !== conversationId),
                );

                if (deletingActive) {
                    setActiveConversationIdSync(null);
                    setMessagesSync([]);
                    setPendingApprovalsSync([]);
                    setFollowUpSuggestionsSync([]);
                    await loadHistory(null, false);
                }
            } catch {
                setErrorMessageSync('Unable to delete this conversation.');
            } finally {
                setDeleting(false);
            }
        },
        [
            deleting,
            loadHistory,
            refreshActiveServerSearch,
            setActiveConversationIdSync,
            setConversationsSync,
            setErrorMessageSync,
            setFollowUpSuggestionsSync,
            setMessagesSync,
            setPendingApprovalsSync,
            setSearchResultsSync,
        ],
    );

    const handleAssistantResponse = useCallback(
        async (
            response: Response,
            draftId: string,
            userMessageId?: string,
            userPromptText?: string,
            onWorkspaceResolved?: (team: AssistantWorkspaceOption) => void,
        ): Promise<{ hadError: boolean }> => {
            if (response.status === 409) {
                const payload = (await response.json()) as {
                    message?: string;
                    pendingApprovals?: PendingApprovalItem[];
                    approvals?: PendingApprovalItem[];
                };
                setPendingApprovalsSync(
                    payload.pendingApprovals ?? payload.approvals ?? [],
                );
                setErrorMessageSync(
                    payload.message ??
                        'Please confirm or cancel the pending action first.',
                );
                setMessagesSync((prev) =>
                    prev.filter((msg) => msg.id !== draftId),
                );

                return { hadError: false };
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

                setErrorMessageSync(message);
                setMessagesSync((prev) =>
                    prev.filter((msg) => msg.id !== draftId || msg.content),
                );

                if (response.status === 403 && isStarterBillingRef.current) {
                    router.reload({ only: ['currentTeamFeatures'] });
                }

                return { hadError: true };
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
                    await scrollDown(false);

                    return { hadError: false };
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

                    await scrollDown(false);

                    return { hadError: false };
                }
            }

            let mutatingToolSucceeded = false;
            let workspaceRedirect: string | null = null;
            let receivedApprovalRequest = false;
            let completedStream = false;
            let streamError: string | null = null;
            let retryableError = false;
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
                        const prevSlug = activeTeamRef.current?.slug;
                        setScopedTeam(
                            resolved.slug === currentTeam?.slug
                                ? null
                                : resolved,
                        );
                        activeTeamRef.current = resolved;

                        if (prevSlug !== resolved.slug) {
                            resetConversationListState();
                        }

                        onWorkspaceResolved?.(resolved);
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
                        setActiveConversationIdSync(null);
                        await scrollDown(false);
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
                        const convId = event.conversation_id;
                        resolvedConversationId = convId;
                        startedNewConversationRef.current = false;
                        preserveNewConversationOnNextHistoryLoadRef.current = false;
                        setActiveConversationIdSync(convId);

                        if (conversationsWorkspaceSlugRef.current === null) {
                            conversationsWorkspaceSlugRef.current =
                                activeTeamRef.current?.slug ?? null;
                        }

                        setConversationsSync((prev) => {
                            if (prev.some((item) => item.id === convId)) {
                                return prev;
                            }

                            unreconciledConversationIdsRef.current.add(convId);

                            return [
                                {
                                    id: convId,
                                    title: buildOptimisticConversationTitle(
                                        userPromptText ?? '',
                                    ),
                                    updated_at: new Date().toISOString(),
                                },
                                ...prev,
                            ];
                        });
                    } else if (
                        type === 'text_delta' &&
                        typeof event.delta === 'string'
                    ) {
                        updateMessage(draftId, (msg) => ({
                            ...msg,
                            content: msg.content + (event.delta as string),
                        }));
                        await scrollDown(false);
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
                                await scrollDown(false);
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
                        setPendingApprovalsSync(
                            (event.approvals as PendingApprovalItem[]) ?? [],
                        );
                        await scrollDown(false);
                    } else if (type === 'approval_mismatch') {
                        receivedApprovalRequest = true;
                        setPendingApprovalsSync(
                            (event.approvals as PendingApprovalItem[]) ?? [],
                        );
                        streamError =
                            typeof event.message === 'string'
                                ? event.message
                                : 'Pending actions changed; please review again.';
                        setErrorMessageSync(streamError);
                    } else if (type === 'error') {
                        streamError =
                            typeof event.message === 'string'
                                ? event.message
                                : 'The assistant could not complete this request.';
                        retryableError = true;
                        setErrorMessageSync(streamError);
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
                setPendingApprovalsSync([]);
            }

            if (workspaceRedirect) {
                router.visit(workspaceRedirect);

                return { hadError: false };
            }

            if (resolvedConversationId) {
                await loadHistory(resolvedConversationId, true, {
                    silent: true,
                    forceScroll: false,
                });

                if (streamError) {
                    setErrorMessageSync((curr) => curr ?? streamError);
                }
            } else if (streamError) {
                setMessagesSync((prev) =>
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
            } else if (isStarterBillingRef.current) {
                router.reload({ only: ['currentTeamFeatures'] });
            }

            return { hadError: retryableError };
        },
        [
            currentTeam?.slug,
            loadHistory,
            resetConversationListState,
            scrollDown,
            setActiveConversationIdSync,
            setConversationsSync,
            setErrorMessageSync,
            setMessagesSync,
            setPendingApprovalsSync,
            updateMessage,
        ],
    );

    const sendPrompt = useCallback(
        async (
            overridePrompt?: string,
            sendOptions: {
                workspaceLocked?: boolean;
                retryFiles?: File[];
            } = {},
        ): Promise<void> => {
            const slug = activeTeamRef.current?.slug;
            const authScope = draftAuthScopeRef.current;
            const text = (overridePrompt ?? promptInput).trim();
            const retryItems =
                sendOptions.retryFiles && sendOptions.retryFiles.length > 0
                    ? sendOptions.retryFiles.map(buildAttachmentItemFromFile)
                    : null;
            const filesToSend = retryItems
                ? retryItems
                : overridePrompt
                  ? []
                  : [...pendingAttachmentsRef.current];

            if (
                !slug ||
                !canSendPrompts ||
                (!text && filesToSend.length === 0) ||
                countMessageChars(text) > MAX_ASSISTANT_MESSAGE_LENGTH ||
                streamingRef.current ||
                pendingApprovalsRef.current.length > 0
            ) {
                return;
            }

            let activeRequestSlug = slug;

            const snapshot: FailedPromptSnapshot = {
                prompt: text,
                files: filesToSend.map((item) => item.file),
                workspaceLocked: sendOptions.workspaceLocked,
            };

            if (!overridePrompt && !retryItems) {
                setPromptInputState('');
                writeAssistantDraft(slug, authScope, '');
                setPendingAttachmentsSync([]);
            }

            abortActiveStream();
            const controller = new AbortController();
            streamAbortControllerRef.current = controller;
            const scope = scopeKeyRef.current;
            lastFailedRequestRef.current = null;
            setCanRetry(false);
            historyRequestSeqRef.current += 1;
            suggestionsRequestSeqRef.current += 1;
            setLoadingSuggestions(false);
            setFollowUpSuggestionsSync([]);
            setErrorMessageSync(null);
            setStreamingSync(true);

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
            const nowIso = new Date().toISOString();

            setMessagesSync((prev) => [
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
                    created_at: nowIso,
                },
                {
                    id: assistantDraftId,
                    role: 'assistant',
                    content: '',
                    attachments: [],
                    tool_calls: [],
                    created_at: nowIso,
                },
            ]);
            await scrollDown(true);

            let wasAborted = false;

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
                        signal: controller.signal,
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
                        signal: controller.signal,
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

                const result = await handleAssistantResponse(
                    response,
                    assistantDraftId,
                    userMessageId,
                    text,
                    (resolved) => {
                        activeRequestSlug = resolved.slug;
                    },
                );

                if (result.hadError) {
                    lastFailedRequestRef.current = snapshot;
                    setCanRetry(true);
                }
            } catch (error) {
                if (controller.signal.aborted || isAbortError(error)) {
                    wasAborted = true;

                    if (activeConversationIdRef.current) {
                        setMessagesSync((prev) =>
                            prev.filter(
                                (msg) =>
                                    msg.id !== assistantDraftId ||
                                    msg.content ||
                                    msg.tool_calls.length > 0 ||
                                    msg.input_form ||
                                    msg.workspace_action,
                            ),
                        );

                        if (scope === scopeKeyRef.current) {
                            await loadHistory(
                                activeConversationIdRef.current,
                                false,
                                {
                                    silent: true,
                                    forceScroll: false,
                                },
                            );
                        }
                    } else {
                        setMessagesSync((prev) =>
                            prev.filter(
                                (msg) =>
                                    msg.id !== assistantDraftId &&
                                    msg.id !== userMessageId,
                            ),
                        );

                        const restoredPreviewUrls = new Set(
                            filesToSend
                                .map((item) => item.previewUrl)
                                .filter((url): url is string => Boolean(url)),
                        );
                        const sameContext =
                            scope === scopeKeyRef.current &&
                            activeTeamRef.current?.slug === activeRequestSlug;

                        if (sameContext) {
                            if (
                                (!overridePrompt || Boolean(retryItems)) &&
                                snapshot.prompt
                            ) {
                                setPromptInputState(snapshot.prompt);
                                writeAssistantDraft(
                                    activeRequestSlug,
                                    authScope,
                                    snapshot.prompt,
                                );
                            }

                            if (filesToSend.length > 0) {
                                if (restoredPreviewUrls.size > 0) {
                                    optimisticPreviewUrlsRef.current =
                                        optimisticPreviewUrlsRef.current.filter(
                                            (url) =>
                                                !restoredPreviewUrls.has(url),
                                        );
                                }

                                setPendingAttachmentsSync(filesToSend);
                            }
                        } else if (restoredPreviewUrls.size > 0) {
                            optimisticPreviewUrlsRef.current =
                                optimisticPreviewUrlsRef.current.filter(
                                    (url) => !restoredPreviewUrls.has(url),
                                );

                            for (const url of restoredPreviewUrls) {
                                URL.revokeObjectURL(url);
                            }
                        }
                    }
                } else {
                    lastFailedRequestRef.current = snapshot;
                    setCanRetry(true);
                    setErrorMessageSync(
                        'Connection lost while talking to Farmwell Assistant.',
                    );
                }
            } finally {
                if (streamAbortControllerRef.current === controller) {
                    streamAbortControllerRef.current = null;
                }

                setStreamingSync(false);
            }

            if (
                !wasAborted &&
                activeConversationIdRef.current &&
                pendingApprovalsRef.current.length === 0 &&
                !errorMessageRef.current &&
                followUpSuggestionsRef.current.length === 0
            ) {
                void fetchFollowUpSuggestions(activeConversationIdRef.current);
            }
        },
        [
            abortActiveStream,
            canSendPrompts,
            fetchFollowUpSuggestions,
            handleAssistantResponse,
            loadHistory,
            promptInput,
            scrollDown,
            setErrorMessageSync,
            setFollowUpSuggestionsSync,
            setMessagesSync,
            setPendingAttachmentsSync,
            setStreamingSync,
        ],
    );

    const retryLastPrompt = useCallback(async (): Promise<void> => {
        const snapshot = lastFailedRequestRef.current;

        if (!snapshot || streamingRef.current) {
            return;
        }

        await sendPrompt(snapshot.prompt, {
            workspaceLocked: snapshot.workspaceLocked,
            retryFiles: snapshot.files,
        });
    }, [sendPrompt]);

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

            abortActiveStream();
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
            lastFailedRequestRef.current = null;
            setCanRetry(false);
            setLoadingHistory(false);
            setLoadingSuggestions(false);
            resetConversationListState();
            startedNewConversationRef.current = false;
            preserveNewConversationOnNextHistoryLoadRef.current = false;
            setActiveConversationIdSync(null);
            setMessagesSync([]);
            setPendingApprovalsSync([]);
            setFollowUpSuggestionsSync([]);
            setErrorMessageSync(null);
            setPromptInputState(
                readAssistantDraft(target.slug, draftAuthScopeRef.current),
            );

            if (switchOptions.rerunPrompt) {
                await sendPrompt(switchOptions.rerunPrompt, {
                    workspaceLocked: switchOptions.lockWorkspace ?? true,
                });

                return;
            }

            await loadHistory(null, false, { forceScroll: true });
        },
        [
            abortActiveStream,
            currentTeam,
            loadHistory,
            resetConversationListState,
            sendPrompt,
            setActiveConversationIdSync,
            setErrorMessageSync,
            setFollowUpSuggestionsSync,
            setMessagesSync,
            setPendingApprovalsSync,
        ],
    );

    const openActiveWorkspacePage = useCallback((): void => {
        const slug = activeTeamRef.current?.slug;

        if (!slug || streamingRef.current) {
            return;
        }

        stashNavigationHandoff(slug);
        router.visit(assistantIndexUrl(slug, activeConversationIdRef.current));
    }, [stashNavigationHandoff]);

    const submitApprovalDecisions = useCallback(
        async (
            decisions: Record<string, AssistantApprovalDecision>,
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

            abortActiveStream();
            const controller = new AbortController();
            streamAbortControllerRef.current = controller;
            const scope = scopeKeyRef.current;
            lastFailedRequestRef.current = null;
            setCanRetry(false);
            historyRequestSeqRef.current += 1;
            suggestionsRequestSeqRef.current += 1;
            setLoadingSuggestions(false);
            setFollowUpSuggestionsSync([]);
            setErrorMessageSync(null);
            setStreamingSync(true);

            const assistantDraftId = `assistant-resume-${Date.now()}`;
            setMessagesSync((prev) => [
                ...prev,
                {
                    id: assistantDraftId,
                    role: 'assistant',
                    content: '',
                    attachments: [],
                    tool_calls: [],
                    created_at: new Date().toISOString(),
                },
            ]);
            await scrollDown(true);

            let wasAborted = false;

            try {
                const response = await fetch(
                    assistantApprovalsUrl(slug, conversationId),
                    {
                        method: 'POST',
                        credentials: 'same-origin',
                        signal: controller.signal,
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
            } catch (error) {
                if (controller.signal.aborted || isAbortError(error)) {
                    wasAborted = true;
                    setMessagesSync((prev) =>
                        prev.filter(
                            (msg) =>
                                msg.id !== assistantDraftId ||
                                msg.content ||
                                msg.tool_calls.length > 0 ||
                                msg.input_form ||
                                msg.workspace_action,
                        ),
                    );

                    if (scope === scopeKeyRef.current) {
                        await loadHistory(conversationId, false, {
                            silent: true,
                            forceScroll: false,
                        });
                    }
                } else if (scope === scopeKeyRef.current) {
                    await loadHistory(conversationId, true, {
                        silent: true,
                        forceScroll: false,
                    });
                    setErrorMessageSync(
                        (curr) =>
                            curr ??
                            'Connection lost while submitting decisions. Review the current status before trying again.',
                    );
                }
            } finally {
                if (streamAbortControllerRef.current === controller) {
                    streamAbortControllerRef.current = null;
                }

                setStreamingSync(false);
            }

            if (
                !wasAborted &&
                scope === scopeKeyRef.current &&
                activeConversationIdRef.current &&
                pendingApprovalsRef.current.length === 0 &&
                !errorMessageRef.current &&
                followUpSuggestionsRef.current.length === 0
            ) {
                void fetchFollowUpSuggestions(activeConversationIdRef.current);
            }
        },
        [
            abortActiveStream,
            fetchFollowUpSuggestions,
            handleAssistantResponse,
            loadHistory,
            loadingHistory,
            scrollDown,
            setErrorMessageSync,
            setFollowUpSuggestionsSync,
            setMessagesSync,
            setStreamingSync,
        ],
    );

    const resolveApproval = useCallback(
        async (
            id: string,
            decision: AssistantApprovalDecision,
        ): Promise<void> => {
            if (streamingRef.current || loadingHistory) {
                return;
            }

            const decisions = selectApprovalDecision(id, decision);

            if (!decisions) {
                return;
            }

            await submitApprovalDecisions(decisions);
        },
        [loadingHistory, selectApprovalDecision, submitApprovalDecisions],
    );

    const approveAllPending = useCallback(async (): Promise<void> => {
        if (streamingRef.current || loadingHistory) {
            return;
        }

        const decisions = approveAllApprovalDecisions();

        if (!decisions) {
            return;
        }

        await submitApprovalDecisions(decisions);
    }, [approveAllApprovalDecisions, loadingHistory, submitApprovalDecisions]);

    const setConversationSearchQuery = useCallback(
        (next: string): void => {
            conversationSearchQueryRef.current = next;
            setConversationSearchQueryState(next);
            abortConversationSearch();
            cancelPendingLoadMore();
            conversationsListSeqRef.current += 1;
            setSearchResultsSync([]);
            setSearchHasMoreSync(false);
            setServerSearchActiveSync(false);
            setConversationSearchError(null);
            setSearchingConversations(
                Boolean(next.trim() && hasMoreConversationsRef.current),
            );
        },
        [
            abortConversationSearch,
            cancelPendingLoadMore,
            setSearchHasMoreSync,
            setSearchResultsSync,
            setServerSearchActiveSync,
        ],
    );

    useEffect(() => {
        void searchRevision;
        const trimmed = conversationSearchQuery.trim();
        const slug = activeTeam?.slug;

        if (!trimmed || !slug || !canAccessAssistant || !hasMoreConversations) {
            abortConversationSearch();
            serverSearchActiveRef.current = false;

            return;
        }

        abortConversationSearch();
        const requestSeq = ++conversationsListSeqRef.current;
        const scope = scopeKeyRef.current;
        const controller = new AbortController();
        searchAbortControllerRef.current = controller;

        const timer = setTimeout(() => {
            if (
                controller.signal.aborted ||
                requestSeq !== conversationsListSeqRef.current
            ) {
                return;
            }

            setSearchingConversations(true);
            setConversationSearchError(null);
            void (async () => {
                try {
                    const renameSnapshotSeq = renameSeqRef.current;
                    const params = new URLSearchParams({
                        q: trimmed,
                        limit: String(CONVERSATIONS_PAGE_SIZE),
                    });
                    const response = await fetch(
                        assistantConversationsUrl(slug, params),
                        {
                            credentials: 'same-origin',
                            signal: controller.signal,
                            headers: { Accept: 'application/json' },
                        },
                    );

                    if (
                        requestSeq !== conversationsListSeqRef.current ||
                        scope !== scopeKeyRef.current ||
                        activeTeamRef.current?.slug !== slug
                    ) {
                        return;
                    }

                    if (!response.ok) {
                        let message =
                            response.status === 429
                                ? 'Too many search requests. Wait a moment and try again.'
                                : 'Unable to search all conversations right now.';

                        if (response.status !== 429) {
                            try {
                                const errPayload = (await response.json()) as {
                                    message?: string;
                                };

                                if (errPayload.message) {
                                    message = errPayload.message;
                                }
                            } catch {
                                // Keep default fallback error message
                            }
                        }

                        if (
                            requestSeq !== conversationsListSeqRef.current ||
                            scope !== scopeKeyRef.current ||
                            activeTeamRef.current?.slug !== slug
                        ) {
                            return;
                        }

                        setSearchResultsSync([]);
                        setSearchHasMoreSync(false);
                        setServerSearchActiveSync(false);
                        setConversationSearchError(message);

                        return;
                    }

                    const payload = (await response.json()) as {
                        conversations?: AssistantConversation[];
                        hasMore?: boolean;
                    };

                    if (
                        requestSeq !== conversationsListSeqRef.current ||
                        scope !== scopeKeyRef.current ||
                        activeTeamRef.current?.slug !== slug
                    ) {
                        return;
                    }

                    const deletedIds = deletedConversationIdsRef.current;
                    setSearchResultsSync(
                        applyPendingRenames(
                            (payload.conversations ?? []).filter(
                                (conv) => !deletedIds.has(conv.id),
                            ),
                            renameSnapshotSeq,
                        ),
                    );
                    setSearchHasMoreSync(Boolean(payload.hasMore));
                    setServerSearchActiveSync(true);
                    setConversationSearchError(null);
                } catch {
                    if (
                        requestSeq === conversationsListSeqRef.current &&
                        scope === scopeKeyRef.current &&
                        !controller.signal.aborted
                    ) {
                        setSearchResultsSync([]);
                        setSearchHasMoreSync(false);
                        setServerSearchActiveSync(false);
                        setConversationSearchError(
                            'Unable to search all conversations right now.',
                        );
                    }
                } finally {
                    if (searchAbortControllerRef.current === controller) {
                        searchAbortControllerRef.current = null;
                        setSearchingConversations(false);
                    }
                }
            })();
        }, 300);

        return () => {
            clearTimeout(timer);
            controller.abort();

            if (searchAbortControllerRef.current === controller) {
                searchAbortControllerRef.current = null;
            }
        };
    }, [
        abortConversationSearch,
        activeTeam?.slug,
        applyPendingRenames,
        canAccessAssistant,
        conversationSearchQuery,
        hasMoreConversations,
        searchRevision,
        setSearchHasMoreSync,
        setSearchResultsSync,
        setServerSearchActiveSync,
    ]);

    const trimmedSearchQuery = conversationSearchQuery.trim();
    const effectiveServerSearchActive = Boolean(
        trimmedSearchQuery && hasMoreConversations && serverSearchActive,
    );
    const effectiveSearchingConversations = Boolean(
        trimmedSearchQuery && hasMoreConversations && searchingConversations,
    );
    const effectiveConversationSearchError =
        trimmedSearchQuery && hasMoreConversations
            ? conversationSearchError
            : null;
    const displayedConversations = useMemo(() => {
        if (!trimmedSearchQuery) {
            return conversations;
        }

        if (effectiveServerSearchActive) {
            return searchResults;
        }

        return filterConversationsByQuery(conversations, trimmedSearchQuery);
    }, [
        conversations,
        effectiveServerSearchActive,
        searchResults,
        trimmedSearchQuery,
    ]);

    const displayedHasMore = trimmedSearchQuery
        ? effectiveServerSearchActive
            ? searchHasMore
            : false
        : hasMoreConversations;

    const loadMoreConversations = useCallback(async (): Promise<void> => {
        const slug = activeTeamRef.current?.slug;

        if (
            !slug ||
            !canAccessAssistant ||
            loadingMoreConversationsRef.current
        ) {
            return;
        }

        const query = conversationSearchQueryRef.current.trim();
        const isSearching =
            Boolean(query) &&
            hasMoreConversationsRef.current &&
            serverSearchActiveRef.current;
        const canLoad = query
            ? isSearching && searchHasMoreRef.current
            : hasMoreConversationsRef.current;

        if (!canLoad) {
            return;
        }

        const offset = isSearching
            ? searchResultsRef.current.length
            : conversationsRef.current.length;
        const requestSeq = ++conversationsListSeqRef.current;
        const renameSnapshotSeq = renameSeqRef.current;
        const scope = scopeKeyRef.current;
        const controller = new AbortController();
        loadMoreAbortControllerRef.current = controller;
        setLoadingMoreConversationsSync(true);

        try {
            const params = new URLSearchParams({
                offset: String(offset),
                limit: String(CONVERSATIONS_PAGE_SIZE),
            });

            if (isSearching && query) {
                params.set('q', query);
            }

            const response = await fetch(
                assistantConversationsUrl(slug, params),
                {
                    credentials: 'same-origin',
                    signal: controller.signal,
                    headers: { Accept: 'application/json' },
                },
            );

            if (
                requestSeq !== conversationsListSeqRef.current ||
                scope !== scopeKeyRef.current ||
                activeTeamRef.current?.slug !== slug
            ) {
                return;
            }

            if (!response.ok) {
                throw new Error('Failed to load more conversations.');
            }

            const payload = (await response.json()) as {
                conversations?: AssistantConversation[];
                hasMore?: boolean;
            };

            if (
                requestSeq !== conversationsListSeqRef.current ||
                scope !== scopeKeyRef.current ||
                activeTeamRef.current?.slug !== slug
            ) {
                return;
            }

            const deletedIds = deletedConversationIdsRef.current;
            const incoming = applyPendingRenames(
                (payload.conversations ?? []).filter(
                    (conv) => !deletedIds.has(conv.id),
                ),
                renameSnapshotSeq,
            );

            const appendUnique = (
                prev: AssistantConversation[],
            ): AssistantConversation[] => {
                const seen = new Set(prev.map((item) => item.id));
                const next = [...prev];

                for (const item of incoming) {
                    if (!seen.has(item.id)) {
                        seen.add(item.id);
                        next.push(item);
                    }
                }

                return next;
            };

            if (isSearching) {
                setSearchResultsSync(appendUnique);
                setSearchHasMoreSync(Boolean(payload.hasMore));
            } else {
                setConversationsSync(appendUnique);
                setHasMoreConversationsSync(Boolean(payload.hasMore));
            }
        } catch {
            if (
                requestSeq === conversationsListSeqRef.current &&
                scope === scopeKeyRef.current &&
                !controller.signal.aborted
            ) {
                setErrorMessageSync(
                    'Unable to load more conversations right now.',
                );
            }
        } finally {
            if (loadMoreAbortControllerRef.current === controller) {
                loadMoreAbortControllerRef.current = null;
                setLoadingMoreConversationsSync(false);
            }
        }
    }, [
        applyPendingRenames,
        canAccessAssistant,
        setConversationsSync,
        setErrorMessageSync,
        setHasMoreConversationsSync,
        setLoadingMoreConversationsSync,
        setSearchHasMoreSync,
        setSearchResultsSync,
    ]);

    const renameConversation = useCallback(
        async (
            id: string,
            nextTitle: string,
        ): Promise<AssistantRenameResult> => {
            const slug = activeTeamRef.current?.slug;

            if (!slug || !id || !canAccessAssistant) {
                return { ok: false, error: 'Unable to rename right now.' };
            }

            const normalized = normalizeConversationTitle(nextTitle);

            if (!normalized) {
                return { ok: false, error: 'Enter a conversation title.' };
            }

            if (
                countMessageChars(normalized) >
                MAX_ASSISTANT_CONVERSATION_TITLE_LENGTH
            ) {
                return {
                    ok: false,
                    error: `Title must be ${MAX_ASSISTANT_CONVERSATION_TITLE_LENGTH} characters or fewer.`,
                };
            }

            const existing =
                conversationsRef.current.find((item) => item.id === id) ??
                searchResultsRef.current.find((item) => item.id === id);

            if (existing && (existing.title ?? '') === normalized) {
                return { ok: true };
            }

            const scope = scopeKeyRef.current;
            setRenamingConversationIdSync(id);

            try {
                const response = await fetch(
                    assistantConversationUrl(slug, id),
                    {
                        method: 'PATCH',
                        credentials: 'same-origin',
                        headers: {
                            Accept: 'application/json',
                            'Content-Type': 'application/json',
                            'X-XSRF-TOKEN': readXsrfToken(),
                        },
                        body: JSON.stringify({ title: normalized }),
                    },
                );

                if (
                    scope !== scopeKeyRef.current ||
                    activeTeamRef.current?.slug !== slug
                ) {
                    return { ok: false };
                }

                if (response.status === 404) {
                    deletedConversationIdsRef.current.add(id);
                    renamedConversationsRef.current.delete(id);
                    refreshActiveServerSearch();
                    setConversationsSync((prev) =>
                        prev.filter((item) => item.id !== id),
                    );
                    setSearchResultsSync((prev) =>
                        prev.filter((item) => item.id !== id),
                    );

                    return {
                        ok: false,
                        error: 'This conversation could not be found.',
                    };
                }

                if (!response.ok) {
                    let message = 'Unable to rename this conversation.';

                    try {
                        const payload = (await response.json()) as {
                            message?: string;
                            errors?: { title?: string[] };
                        };

                        if (payload.errors?.title?.[0]) {
                            message = payload.errors.title[0];
                        } else if (payload.message) {
                            message = payload.message;
                        }
                    } catch {
                        // Keep default fallback error message
                    }

                    return { ok: false, error: message };
                }

                const payload = (await response.json()) as {
                    conversation?: AssistantConversation;
                };
                const updatedTitle = payload.conversation?.title ?? normalized;
                const renameSeq = ++renameSeqRef.current;
                renamedConversationsRef.current.set(id, {
                    seq: renameSeq,
                    title: updatedTitle,
                });
                const applyTitle = (prev: AssistantConversation[]) =>
                    prev.map((item) =>
                        item.id === id
                            ? {
                                  ...item,
                                  title: updatedTitle,
                                  updated_at:
                                      payload.conversation?.updated_at ??
                                      item.updated_at,
                              }
                            : item,
                    );

                setConversationsSync(applyTitle);

                const activeQuery = conversationSearchQueryRef.current
                    .trim()
                    .toLowerCase();

                if (activeQuery && hasMoreConversationsRef.current) {
                    const wasInSearchResults = searchResultsRef.current.some(
                        (item) => item.id === id,
                    );
                    const nextMatches = updatedTitle
                        .toLowerCase()
                        .includes(activeQuery);

                    if (
                        !serverSearchActiveRef.current ||
                        wasInSearchResults !== nextMatches
                    ) {
                        refreshActiveServerSearch();
                    } else {
                        setSearchResultsSync(applyTitle);
                    }
                } else {
                    setSearchResultsSync(applyTitle);
                }

                return { ok: true };
            } catch {
                return {
                    ok: false,
                    error: 'Unable to rename this conversation.',
                };
            } finally {
                if (renamingConversationIdRef.current === id) {
                    setRenamingConversationIdSync(null);
                }
            }
        },
        [
            canAccessAssistant,
            refreshActiveServerSearch,
            setConversationsSync,
            setRenamingConversationIdSync,
            setSearchResultsSync,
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
        canRetry,
        conversations,
        displayedConversations,
        hasMoreConversations,
        displayedHasMore,
        loadingMoreConversations,
        renamingConversationId,
        conversationSearchQuery,
        setConversationSearchQuery,
        searchingConversations: effectiveSearchingConversations,
        conversationSearchError: effectiveConversationSearchError,
        retryConversationSearch,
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
        loadMoreConversations,
        startNewConversation,
        selectConversation,
        renameConversation,
        deleteConversation,
        switchWorkspaceContext,
        openActiveWorkspacePage,
        sendPrompt,
        stopStreaming,
        retryLastPrompt,
        dismissError,
        resolveApproval,
        clearApprovalDecision,
        approveAllPending,
        addAttachments,
        removeAttachment,
        stashNavigationHandoff,
        copyMessageContent,
    };
}
