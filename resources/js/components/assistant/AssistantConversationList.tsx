import {
    AlertCircle,
    Check,
    Loader2,
    MessageSquare,
    Pencil,
    RotateCcw,
    Search,
    Trash2,
    X,
} from 'lucide-react';
import type { FormEvent, KeyboardEvent } from 'react';
import { useEffect, useMemo, useRef, useState } from 'react';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import type {
    AssistantConversation,
    AssistantRenameResult,
} from '@/hooks/useFarmwellAssistant';
import {
    MAX_ASSISTANT_CONVERSATION_TITLE_LENGTH,
    countMessageChars,
    groupConversationsByDate,
    isImeComposingKeyEvent,
    normalizeConversationTitle,
} from '@/lib/assistantUi';
import { cn } from '@/lib/utils';

export type AssistantConversationListProps = {
    conversations: AssistantConversation[];
    activeConversationId: string | null;
    loadingConversations: boolean;
    loadingMore: boolean;
    hasMore: boolean;
    searching: boolean;
    searchQuery: string;
    searchError?: string | null;
    streaming: boolean;
    deleting: boolean;
    renamingConversationId: string | null;
    isMobileSheet: boolean;
    idPrefix: string;
    onSearchChange: (value: string) => void;
    onRetrySearch?: () => void;
    onSelectConversation: (id: string) => void;
    onRenameConversation: (
        id: string,
        title: string,
    ) => Promise<AssistantRenameResult>;
    onRequestDelete: (id: string) => void;
    onLoadMore: () => void;
};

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

export function AssistantConversationList({
    conversations,
    activeConversationId,
    loadingConversations,
    loadingMore,
    hasMore,
    searching,
    searchQuery,
    searchError = null,
    streaming,
    deleting,
    renamingConversationId,
    isMobileSheet,
    idPrefix,
    onSearchChange,
    onRetrySearch,
    onSelectConversation,
    onRenameConversation,
    onRequestDelete,
    onLoadMore,
}: AssistantConversationListProps) {
    const [editingId, setEditingId] = useState<string | null>(null);
    const [draftTitle, setDraftTitle] = useState('');
    const [renameError, setRenameError] = useState<string | null>(null);
    const renameInputRef = useRef<HTMLInputElement | null>(null);

    const trimmedQuery = searchQuery.trim();
    const editingExists =
        editingId !== null &&
        conversations.some((conversation) => conversation.id === editingId);
    const activeEditingId =
        editingExists && !streaming && !deleting ? editingId : null;

    useEffect(() => {
        if (!activeEditingId) {
            return;
        }

        const input = renameInputRef.current;

        if (input) {
            input.focus();
            input.select();
        }
    }, [activeEditingId]);

    const groupedConversations = useMemo(
        () => groupConversationsByDate(conversations),
        [conversations],
    );

    const startEditing = (conversation: AssistantConversation) => {
        setEditingId(conversation.id);
        setDraftTitle(conversation.title || '');
        setRenameError(null);
    };

    const cancelEditing = () => {
        setEditingId(null);
        setDraftTitle('');
        setRenameError(null);
    };

    const submitRename = async (
        conversationId: string,
        event?: FormEvent<HTMLFormElement>,
    ) => {
        event?.preventDefault();

        if (renamingConversationId === conversationId) {
            return;
        }

        const normalized = normalizeConversationTitle(draftTitle);

        if (!normalized) {
            setRenameError('Enter a conversation title.');
            renameInputRef.current?.focus();

            return;
        }

        if (
            countMessageChars(normalized) >
            MAX_ASSISTANT_CONVERSATION_TITLE_LENGTH
        ) {
            setRenameError(
                `Title must be ${MAX_ASSISTANT_CONVERSATION_TITLE_LENGTH} characters or fewer.`,
            );
            renameInputRef.current?.focus();

            return;
        }

        setRenameError(null);
        const result = await onRenameConversation(conversationId, normalized);

        if (result.ok) {
            setEditingId(null);
            setDraftTitle('');
            setRenameError(null);
        } else if (result.error) {
            setRenameError(result.error);
            renameInputRef.current?.focus();
        }
    };

    const handleRenameKeyDown = (
        conversationId: string,
        event: KeyboardEvent<HTMLInputElement>,
    ) => {
        if (event.key === 'Escape') {
            event.preventDefault();
            cancelEditing();

            return;
        }

        if (event.key === 'Enter') {
            event.preventDefault();

            if (isImeComposingKeyEvent(event)) {
                return;
            }

            if (event.currentTarget.form) {
                event.currentTarget.form.requestSubmit();
            } else {
                void submitRename(conversationId);
            }
        }
    };

    const handleSearchChange = (value: string) => {
        if (editingId !== null) {
            cancelEditing();
        }

        onSearchChange(value);
    };

    const handleSearchKeyDown = (event: KeyboardEvent<HTMLInputElement>) => {
        if (event.key === 'Escape' && searchQuery) {
            event.preventDefault();
            handleSearchChange('');
        }
    };

    const searchInputId = `${idPrefix}-assistant-conversation-search`;
    const renameInputId = activeEditingId
        ? `${idPrefix}-assistant-rename-${activeEditingId}`
        : undefined;
    const renameErrorId = activeEditingId
        ? `${idPrefix}-assistant-rename-error-${activeEditingId}`
        : undefined;

    const actionVisibilityClass = isMobileSheet
        ? 'size-10 opacity-100'
        : 'size-6 opacity-0 group-hover:opacity-100 group-focus-within:opacity-100 [@media(hover:none)]:opacity-100 [@media(pointer:coarse)]:opacity-100';

    return (
        <div className="flex min-h-0 flex-1 flex-col">
            <div className="border-b border-border/70 p-2">
                <div className="relative">
                    <label htmlFor={searchInputId} className="sr-only">
                        Search conversations
                    </label>
                    <Search
                        className="pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2 text-muted-foreground"
                        aria-hidden="true"
                    />
                    <Input
                        id={searchInputId}
                        type="text"
                        role="searchbox"
                        aria-label="Search conversations"
                        data-testid={`${idPrefix}-assistant-conversation-search`}
                        value={searchQuery}
                        onChange={(event) =>
                            handleSearchChange(event.target.value)
                        }
                        onKeyDown={handleSearchKeyDown}
                        placeholder="Search conversations…"
                        className={cn(
                            'rounded-lg bg-background pr-8 pl-8 text-base lg:text-xs',
                            isMobileSheet ? 'min-h-10' : 'h-8',
                        )}
                    />
                    {searching ? (
                        <Loader2
                            className="pointer-events-none absolute top-1/2 right-2.5 size-3.5 -translate-y-1/2 animate-spin text-muted-foreground"
                            aria-hidden="true"
                        />
                    ) : searchQuery ? (
                        <button
                            type="button"
                            aria-label="Clear search"
                            onClick={() => handleSearchChange('')}
                            className="absolute top-1/2 right-1.5 flex size-6 -translate-y-1/2 items-center justify-center rounded-md text-muted-foreground hover:bg-muted hover:text-foreground focus-visible:ring-2 focus-visible:ring-primary/40 focus-visible:outline-none"
                        >
                            <X className="size-3.5" aria-hidden="true" />
                        </button>
                    ) : null}
                </div>
            </div>

            <div className="flex-1 space-y-3 overflow-y-auto p-2">
                {loadingConversations && !trimmedQuery ? (
                    <div
                        data-testid="assistant-sidebar-skeleton"
                        className="space-y-4 px-1 py-1"
                        role="status"
                    >
                        <span className="sr-only">Loading conversations…</span>
                        <div className="space-y-2" aria-hidden="true">
                            <div className="h-3 w-14 animate-pulse rounded bg-muted" />
                            <div className="h-8 w-full animate-pulse rounded-lg bg-muted" />
                            <div className="h-8 w-11/12 animate-pulse rounded-lg bg-muted" />
                        </div>
                        <div className="space-y-2" aria-hidden="true">
                            <div className="h-3 w-20 animate-pulse rounded bg-muted" />
                            <div className="h-8 w-full animate-pulse rounded-lg bg-muted" />
                            <div className="h-8 w-5/6 animate-pulse rounded-lg bg-muted" />
                            <div className="h-8 w-4/5 animate-pulse rounded-lg bg-muted" />
                        </div>
                    </div>
                ) : trimmedQuery && searching && conversations.length === 0 ? (
                    <p
                        role="status"
                        data-testid="assistant-searching-status"
                        className="px-2 py-6 text-center text-xs text-muted-foreground"
                    >
                        Searching conversations…
                    </p>
                ) : trimmedQuery &&
                  searchError &&
                  !searching &&
                  conversations.length === 0 ? (
                    <div
                        role="alert"
                        data-testid="assistant-search-error"
                        className="flex flex-col items-center gap-2 rounded-lg border border-destructive/30 bg-destructive/5 px-3 py-5 text-center"
                    >
                        <AlertCircle
                            className="size-4 text-destructive"
                            aria-hidden="true"
                        />
                        <p className="text-xs text-destructive">
                            {searchError}
                        </p>
                        <div className="flex flex-wrap items-center justify-center gap-2">
                            {onRetrySearch && (
                                <Button
                                    type="button"
                                    variant="outline"
                                    size="sm"
                                    data-testid="assistant-retry-search"
                                    className="h-8 gap-1.5 rounded-lg px-3 text-xs"
                                    onClick={onRetrySearch}
                                >
                                    <RotateCcw
                                        className="size-3"
                                        aria-hidden="true"
                                    />
                                    Retry search
                                </Button>
                            )}
                            <Button
                                type="button"
                                variant="ghost"
                                size="sm"
                                className="h-8 rounded-lg px-3 text-xs"
                                onClick={() => handleSearchChange('')}
                            >
                                Clear search
                            </Button>
                        </div>
                    </div>
                ) : trimmedQuery &&
                  !searching &&
                  !searchError &&
                  conversations.length === 0 ? (
                    <div className="flex flex-col items-center gap-2 px-2 py-6 text-center">
                        <p className="text-xs text-muted-foreground">
                            No conversations matching &ldquo;{trimmedQuery}
                            &rdquo;.
                        </p>
                        <Button
                            type="button"
                            variant="outline"
                            size="sm"
                            className="h-8 rounded-lg px-3 text-xs"
                            onClick={() => handleSearchChange('')}
                        >
                            Clear search
                        </Button>
                    </div>
                ) : !trimmedQuery &&
                  !loadingConversations &&
                  conversations.length === 0 ? (
                    <p className="px-2 py-6 text-center text-xs text-muted-foreground">
                        No past conversations yet.
                    </p>
                ) : (
                    <>
                        {trimmedQuery && searchError && !searching && (
                            <div
                                role="alert"
                                data-testid="assistant-search-error"
                                className="flex flex-col gap-2 rounded-lg border border-destructive/30 bg-destructive/5 px-2.5 py-2 text-xs text-destructive"
                            >
                                <div className="flex items-start gap-1.5">
                                    <AlertCircle
                                        className="mt-0.5 size-3.5 shrink-0"
                                        aria-hidden="true"
                                    />
                                    <span>
                                        {searchError} Showing matches from
                                        loaded conversations only.
                                    </span>
                                </div>
                                {onRetrySearch && (
                                    <Button
                                        type="button"
                                        variant="outline"
                                        size="sm"
                                        data-testid="assistant-retry-search"
                                        className="h-7 w-fit gap-1.5 rounded-md border-destructive/30 bg-background px-2.5 text-xs text-foreground hover:bg-muted"
                                        onClick={onRetrySearch}
                                    >
                                        <RotateCcw
                                            className="size-3"
                                            aria-hidden="true"
                                        />
                                        Retry search
                                    </Button>
                                )}
                            </div>
                        )}
                        {groupedConversations.map((group) => (
                            <section
                                key={group.key}
                                data-testid={`assistant-date-group-${group.key}`}
                                aria-label={group.label}
                                className="space-y-1"
                            >
                                <h2 className="px-2.5 pt-1 text-[10.5px] font-semibold tracking-wide text-muted-foreground/80 uppercase">
                                    {group.label}
                                </h2>

                                {group.items.map((conversation) => {
                                    const isActive =
                                        conversation.id ===
                                        activeConversationId;
                                    const isEditing =
                                        activeEditingId === conversation.id;
                                    const isSaving =
                                        renamingConversationId ===
                                        conversation.id;

                                    if (isEditing) {
                                        return (
                                            <form
                                                key={conversation.id}
                                                onSubmit={(event) =>
                                                    void submitRename(
                                                        conversation.id,
                                                        event,
                                                    )
                                                }
                                                className="rounded-lg border border-primary/40 bg-background p-1.5 shadow-xs"
                                            >
                                                <div className="flex items-center gap-1">
                                                    <label
                                                        htmlFor={renameInputId}
                                                        className="sr-only"
                                                    >
                                                        Conversation title
                                                    </label>
                                                    <Input
                                                        ref={renameInputRef}
                                                        id={renameInputId}
                                                        type="text"
                                                        aria-label="Conversation title"
                                                        value={draftTitle}
                                                        maxLength={
                                                            MAX_ASSISTANT_CONVERSATION_TITLE_LENGTH
                                                        }
                                                        disabled={isSaving}
                                                        aria-invalid={Boolean(
                                                            renameError,
                                                        )}
                                                        aria-describedby={
                                                            renameError
                                                                ? renameErrorId
                                                                : undefined
                                                        }
                                                        onChange={(event) => {
                                                            setDraftTitle(
                                                                event.target
                                                                    .value,
                                                            );

                                                            if (renameError) {
                                                                setRenameError(
                                                                    null,
                                                                );
                                                            }
                                                        }}
                                                        onKeyDown={(event) =>
                                                            handleRenameKeyDown(
                                                                conversation.id,
                                                                event,
                                                            )
                                                        }
                                                        className={cn(
                                                            'min-w-0 flex-1 rounded-md px-2 text-base lg:text-xs',
                                                            isMobileSheet
                                                                ? 'min-h-10'
                                                                : 'h-7',
                                                        )}
                                                    />
                                                    <Button
                                                        type="submit"
                                                        variant="ghost"
                                                        size="icon-sm"
                                                        disabled={isSaving}
                                                        aria-label="Save conversation title"
                                                        title="Save title"
                                                        className={cn(
                                                            'shrink-0 text-primary hover:bg-primary/10',
                                                            isMobileSheet
                                                                ? 'size-10'
                                                                : 'size-7',
                                                        )}
                                                    >
                                                        {isSaving ? (
                                                            <Loader2
                                                                className="size-3.5 animate-spin"
                                                                aria-hidden="true"
                                                            />
                                                        ) : (
                                                            <Check
                                                                className="size-3.5"
                                                                aria-hidden="true"
                                                            />
                                                        )}
                                                    </Button>
                                                    <Button
                                                        type="button"
                                                        variant="ghost"
                                                        size="icon-sm"
                                                        disabled={isSaving}
                                                        aria-label="Cancel rename"
                                                        title="Cancel rename"
                                                        onClick={cancelEditing}
                                                        className={cn(
                                                            'shrink-0 text-muted-foreground hover:text-foreground',
                                                            isMobileSheet
                                                                ? 'size-10'
                                                                : 'size-7',
                                                        )}
                                                    >
                                                        <X
                                                            className="size-3.5"
                                                            aria-hidden="true"
                                                        />
                                                    </Button>
                                                </div>
                                                {renameError && (
                                                    <p
                                                        id={renameErrorId}
                                                        role="alert"
                                                        className="mt-1 px-1 text-[11px] font-medium text-destructive"
                                                    >
                                                        {renameError}
                                                    </p>
                                                )}
                                            </form>
                                        );
                                    }

                                    return (
                                        <div
                                            key={conversation.id}
                                            className={cn(
                                                'group flex items-center gap-0.5 rounded-lg transition-colors',
                                                isActive
                                                    ? 'bg-primary/10 text-foreground'
                                                    : 'text-muted-foreground hover:bg-muted/60 hover:text-foreground',
                                            )}
                                        >
                                            <button
                                                type="button"
                                                className={cn(
                                                    'flex min-w-0 flex-1 items-center gap-2 px-2.5 text-left text-xs focus-visible:ring-2 focus-visible:ring-primary/40 focus-visible:outline-none',
                                                    isMobileSheet
                                                        ? 'min-h-11 py-2.5'
                                                        : 'py-2',
                                                )}
                                                disabled={
                                                    streaming ||
                                                    loadingConversations ||
                                                    deleting
                                                }
                                                onClick={() =>
                                                    onSelectConversation(
                                                        conversation.id,
                                                    )
                                                }
                                            >
                                                <MessageSquare
                                                    className="size-3.5 shrink-0 opacity-70"
                                                    aria-hidden="true"
                                                />
                                                <span className="min-w-0 flex-1 truncate font-medium">
                                                    {conversation.title ||
                                                        'Untitled conversation'}
                                                </span>
                                                {conversation.updated_at && (
                                                    <span className="shrink-0 text-[10px] opacity-65">
                                                        {formatUpdatedAt(
                                                            conversation.updated_at,
                                                        )}
                                                    </span>
                                                )}
                                            </button>
                                            <Button
                                                type="button"
                                                variant="ghost"
                                                size="icon-sm"
                                                className={cn(
                                                    'shrink-0 text-muted-foreground transition-opacity hover:text-foreground focus-visible:opacity-100',
                                                    actionVisibilityClass,
                                                )}
                                                title="Rename conversation"
                                                aria-label="Rename conversation"
                                                disabled={
                                                    streaming ||
                                                    deleting ||
                                                    Boolean(
                                                        renamingConversationId,
                                                    )
                                                }
                                                onClick={() =>
                                                    startEditing(conversation)
                                                }
                                            >
                                                <Pencil
                                                    className={
                                                        isMobileSheet
                                                            ? 'size-4'
                                                            : 'size-3'
                                                    }
                                                    aria-hidden="true"
                                                />
                                            </Button>
                                            <Button
                                                type="button"
                                                variant="ghost"
                                                size="icon-sm"
                                                className={cn(
                                                    'mr-1 shrink-0 text-muted-foreground transition-opacity hover:text-destructive focus-visible:opacity-100',
                                                    actionVisibilityClass,
                                                )}
                                                title="Delete conversation"
                                                aria-label="Delete conversation"
                                                disabled={
                                                    streaming ||
                                                    deleting ||
                                                    renamingConversationId ===
                                                        conversation.id
                                                }
                                                onClick={() =>
                                                    onRequestDelete(
                                                        conversation.id,
                                                    )
                                                }
                                            >
                                                <Trash2
                                                    className={
                                                        isMobileSheet
                                                            ? 'size-4'
                                                            : 'size-3'
                                                    }
                                                    aria-hidden="true"
                                                />
                                            </Button>
                                        </div>
                                    );
                                })}
                            </section>
                        ))}
                    </>
                )}

                {hasMore && !loadingConversations && (
                    <div className="pt-1 pb-2">
                        <Button
                            type="button"
                            variant="outline"
                            size="sm"
                            data-testid="assistant-load-more-conversations"
                            disabled={loadingMore || streaming || deleting}
                            onClick={onLoadMore}
                            className={cn(
                                'w-full gap-1.5 rounded-lg text-xs font-medium',
                                isMobileSheet ? 'min-h-10' : 'min-h-8',
                            )}
                        >
                            {loadingMore && (
                                <Loader2
                                    className="size-3.5 animate-spin"
                                    aria-hidden="true"
                                />
                            )}
                            <span>
                                {loadingMore
                                    ? 'Loading more…'
                                    : 'Load more conversations'}
                            </span>
                        </Button>
                    </div>
                )}
            </div>
        </div>
    );
}
