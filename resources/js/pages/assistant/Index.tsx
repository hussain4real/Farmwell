import { Head, resetLayoutProps, setLayoutProps } from '@inertiajs/react';
import {
    ArrowDown,
    ExternalLink,
    MessageSquare,
    MessageSquarePlus,
    PanelLeft,
    Paperclip,
    ShieldAlert,
    Sparkles,
    Sprout,
    Trash2,
} from 'lucide-react';
import type { DragEvent } from 'react';
import { useCallback, useEffect, useRef, useState } from 'react';
import {
    AssistantComposer,
    AssistantMessageList,
} from '@/components/assistant';
import { ConfirmDialog } from '@/components/common/ConfirmDialog';
import { Badge } from '@/components/ui/badge';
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
import { useFarmwellAssistant } from '@/hooks/useFarmwellAssistant';
import {
    buildConversationPageUrl,
    isViewportNearBottom,
} from '@/lib/assistantUi';
import { cn } from '@/lib/utils';
import { routes } from '@/routes';

type Props = {
    initialConversationId?: string | null;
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

function hasDraggedFiles(event: DragEvent<HTMLElement>): boolean {
    return Array.from(event.dataTransfer?.types ?? []).includes('Files');
}

export default function AssistantIndex({ initialConversationId }: Props) {
    const messagesViewportRef = useRef<HTMLDivElement | null>(null);
    const loadedSlugRef = useRef<string | null>(null);
    const isPinnedToBottomRef = useRef(true);
    const dragDepthRef = useRef(0);

    const [showJumpToLatest, setShowJumpToLatest] = useState(false);
    const [mobileHistoryOpen, setMobileHistoryOpen] = useState(false);
    const [isViewportDragging, setIsViewportDragging] = useState(false);
    const [deleteTargetId, setDeleteTargetId] = useState<string | null>(null);

    const scrollToBottom = useCallback(async (opts?: { force?: boolean }) => {
        if (!opts?.force && !isPinnedToBottomRef.current) {
            return;
        }

        if (opts?.force) {
            isPinnedToBottomRef.current = true;
            setShowJumpToLatest(false);
        }

        await Promise.resolve();
        requestAnimationFrame(() => {
            if (messagesViewportRef.current) {
                messagesViewportRef.current.scrollTop =
                    messagesViewportRef.current.scrollHeight;
            }
        });
    }, []);

    const {
        currentTeam,
        activeTeam,
        availableWorkspaces,
        isCrossWorkspaceContext,
        loadingHistory,
        streaming,
        deleting,
        promptInput,
        setPromptInput,
        errorMessage,
        canRetry,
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
        stopStreaming,
        retryLastPrompt,
        dismissError,
        resolveApproval,
        clearApprovalDecision,
        approveAllPending,
        addAttachments,
        removeAttachment,
        copyMessageContent,
    } = useFarmwellAssistant({
        scrollToBottom,
    });

    const currentTeamSlug = currentTeam?.slug ?? '';

    useEffect(() => {
        setLayoutProps({
            breadcrumbs: [
                {
                    title: 'Dashboard',
                    href: currentTeamSlug
                        ? routes.dashboard(currentTeamSlug)
                        : '/',
                },
                {
                    title: 'AI Assistant',
                    href: currentTeamSlug
                        ? routes.assistant.index(currentTeamSlug)
                        : '/',
                },
            ],
        });

        return () => resetLayoutProps();
    }, [currentTeamSlug]);

    useEffect(() => {
        if (!currentTeamSlug) {
            return;
        }

        if (loadedSlugRef.current === null) {
            loadedSlugRef.current = currentTeamSlug;
            void loadHistory(initialConversationId ?? null);

            return;
        }

        if (loadedSlugRef.current !== currentTeamSlug) {
            loadedSlugRef.current = currentTeamSlug;
            void loadHistory(null);
        }
    }, [currentTeamSlug, initialConversationId, loadHistory]);

    useEffect(() => {
        if (
            typeof window === 'undefined' ||
            !currentTeamSlug ||
            loadedSlugRef.current !== currentTeamSlug ||
            isCrossWorkspaceContext ||
            activeTeam?.slug !== currentTeamSlug
        ) {
            return;
        }

        const nextUrl = buildConversationPageUrl(
            window.location.href,
            currentTeamSlug,
            activeConversationId,
        );
        const currentUrl = `${window.location.pathname}${window.location.search}${window.location.hash}`;

        if (nextUrl !== currentUrl) {
            window.history.replaceState(window.history.state, '', nextUrl);
        }
    }, [
        activeConversationId,
        activeTeam?.slug,
        currentTeamSlug,
        isCrossWorkspaceContext,
    ]);

    const handleMessagesScroll = () => {
        const el = messagesViewportRef.current;

        if (!el) {
            return;
        }

        const nearBottom = isViewportNearBottom(el, 80);
        isPinnedToBottomRef.current = nearBottom;
        setShowJumpToLatest(!nearBottom);
    };

    const handleWorkspaceSelect = (value: string) => {
        if (!value) {
            return;
        }

        const target = availableWorkspaces.find(
            (workspace) => workspace.slug === value,
        );

        if (target && target.slug !== activeTeam?.slug) {
            void switchWorkspaceContext(target);
        }
    };

    const handleSelectConversation = (id: string, closeMobileSheet = false) => {
        if (closeMobileSheet) {
            setMobileHistoryOpen(false);
        }

        void selectConversation(id);
    };

    const handleStartNewConversation = (closeMobileSheet = false) => {
        if (closeMobileSheet) {
            setMobileHistoryOpen(false);
        }

        startNewConversation();
    };

    const handleConfirmDelete = async () => {
        if (!deleteTargetId) {
            return;
        }

        const target = deleteTargetId;
        setDeleteTargetId(null);
        await deleteConversation(target);
    };

    const canDropFiles = !streaming && pendingApprovals.length === 0;

    const handleDragEnter = (event: DragEvent<HTMLElement>) => {
        if (!canDropFiles || !hasDraggedFiles(event)) {
            return;
        }

        event.preventDefault();
        dragDepthRef.current += 1;
        setIsViewportDragging(true);
    };

    const handleDragOver = (event: DragEvent<HTMLElement>) => {
        if (!canDropFiles || !hasDraggedFiles(event)) {
            return;
        }

        event.preventDefault();
    };

    const handleDragLeave = (event: DragEvent<HTMLElement>) => {
        if (!hasDraggedFiles(event)) {
            return;
        }

        dragDepthRef.current = Math.max(0, dragDepthRef.current - 1);

        if (dragDepthRef.current === 0) {
            setIsViewportDragging(false);
        }
    };

    const handleDrop = (event: DragEvent<HTMLElement>) => {
        if (!hasDraggedFiles(event)) {
            return;
        }

        dragDepthRef.current = 0;
        setIsViewportDragging(false);

        if (event.defaultPrevented) {
            return;
        }

        event.preventDefault();

        if (!canDropFiles) {
            return;
        }

        const files = event.dataTransfer?.files;

        if (files && files.length > 0) {
            addAttachments(files);
        }
    };

    const renderConversationList = (isMobileSheet: boolean) => (
        <div className="flex-1 space-y-1 overflow-y-auto p-2">
            {!loadingHistory && conversations.length === 0 && (
                <p className="px-2 py-6 text-center text-xs text-muted-foreground">
                    No past conversations yet.
                </p>
            )}

            {conversations.map((conversation) => {
                const isActive = conversation.id === activeConversationId;

                return (
                    <div
                        key={conversation.id}
                        className={cn(
                            'group flex items-center gap-1 rounded-lg transition-colors',
                            isActive
                                ? 'bg-primary/10 text-foreground'
                                : 'text-muted-foreground hover:bg-muted/60 hover:text-foreground',
                        )}
                    >
                        <button
                            type="button"
                            className={cn(
                                'flex min-w-0 flex-1 items-center gap-2 px-2.5 text-left text-xs',
                                isMobileSheet ? 'min-h-11 py-2.5' : 'py-2',
                            )}
                            disabled={streaming || loadingHistory || deleting}
                            onClick={() =>
                                handleSelectConversation(
                                    conversation.id,
                                    isMobileSheet,
                                )
                            }
                        >
                            <MessageSquare
                                className="size-3.5 shrink-0 opacity-70"
                                aria-hidden="true"
                            />
                            <span className="min-w-0 flex-1 truncate font-medium">
                                {conversation.title || 'Untitled conversation'}
                            </span>
                            {conversation.updated_at && (
                                <span className="shrink-0 text-[10px] opacity-65">
                                    {formatUpdatedAt(conversation.updated_at)}
                                </span>
                            )}
                        </button>
                        <Button
                            type="button"
                            variant="ghost"
                            size="icon-sm"
                            className={cn(
                                'mr-1 shrink-0 text-muted-foreground transition-opacity hover:text-destructive focus-visible:opacity-100',
                                isMobileSheet
                                    ? 'size-10 opacity-100'
                                    : 'size-6 opacity-0 group-hover:opacity-100',
                            )}
                            title="Delete conversation"
                            aria-label="Delete conversation"
                            disabled={streaming || deleting}
                            onClick={() => setDeleteTargetId(conversation.id)}
                        >
                            <Trash2
                                className={isMobileSheet ? 'size-4' : 'size-3'}
                                aria-hidden="true"
                            />
                        </Button>
                    </div>
                );
            })}
        </div>
    );

    return (
        <div
            className="flex h-[calc(100dvh-4rem)] min-h-0 flex-1 flex-col lg:flex-row"
            data-testid="farmwell-assistant-page"
        >
            <Head title="AI Assistant" />

            <aside
                className="hidden w-72 shrink-0 flex-col border-r border-border/80 bg-muted/20 lg:flex"
                aria-label="Assistant conversations"
            >
                <div className="flex items-center justify-between gap-2 border-b border-border/80 px-4 py-3.5">
                    <div className="flex min-w-0 items-center gap-2">
                        <div className="flex size-7 shrink-0 items-center justify-center rounded-lg bg-primary/12 text-primary ring-1 ring-primary/20">
                            <Sparkles className="size-3.5" aria-hidden="true" />
                        </div>
                        <div className="min-w-0">
                            <h1 className="truncate text-sm font-semibold">
                                Farmwell AI
                            </h1>
                            <p className="truncate text-[11px] text-muted-foreground">
                                {activeTeam?.name ?? currentTeam?.name}
                            </p>
                        </div>
                    </div>
                    <Button
                        type="button"
                        variant="outline"
                        size="sm"
                        className="h-8 gap-1.5 rounded-lg px-2.5 text-xs"
                        disabled={streaming}
                        onClick={() => handleStartNewConversation(false)}
                    >
                        <MessageSquarePlus
                            className="size-3.5"
                            aria-hidden="true"
                        />
                        <span>New</span>
                    </Button>
                </div>

                {renderConversationList(false)}
            </aside>

            <Sheet open={mobileHistoryOpen} onOpenChange={setMobileHistoryOpen}>
                <SheetContent
                    side="left"
                    className="flex w-[86vw] max-w-xs flex-col gap-0 p-0 lg:hidden"
                >
                    <SheetHeader className="border-b border-border/80 px-4 pt-4 pr-11 pb-3">
                        <SheetTitle className="text-sm font-semibold">
                            Conversations
                        </SheetTitle>
                        <SheetDescription className="truncate text-xs">
                            {activeTeam?.name ?? currentTeam?.name}
                        </SheetDescription>
                    </SheetHeader>

                    <div className="flex flex-col gap-2 border-b border-border/70 p-3">
                        <Button
                            type="button"
                            variant="outline"
                            size="sm"
                            className="min-h-10 w-full justify-start gap-2 rounded-lg text-xs font-medium"
                            disabled={streaming}
                            onClick={() => handleStartNewConversation(true)}
                        >
                            <MessageSquarePlus
                                className="size-4 text-primary"
                                aria-hidden="true"
                            />
                            <span>New conversation</span>
                        </Button>

                        {availableWorkspaces.length > 1 && (
                            <Select
                                value={activeTeam?.slug ?? undefined}
                                disabled={streaming || loadingHistory}
                                onValueChange={(value) => {
                                    handleWorkspaceSelect(value);
                                    setMobileHistoryOpen(false);
                                }}
                            >
                                <SelectTrigger
                                    aria-label="Assistant workspace"
                                    size="sm"
                                    className="min-h-10 w-full rounded-lg border-input bg-background text-xs font-medium text-foreground"
                                >
                                    <Sprout
                                        className="size-3.5 shrink-0 text-primary"
                                        aria-hidden="true"
                                    />
                                    <SelectValue
                                        placeholder={
                                            activeTeam?.name ??
                                            'Select workspace'
                                        }
                                    />
                                </SelectTrigger>
                                <SelectContent className="max-w-[calc(100vw-3rem)]">
                                    {availableWorkspaces.map((workspace) => (
                                        <SelectItem
                                            key={workspace.id}
                                            value={workspace.slug}
                                            className="text-xs"
                                        >
                                            {workspace.name}
                                        </SelectItem>
                                    ))}
                                </SelectContent>
                            </Select>
                        )}
                    </div>

                    {renderConversationList(true)}
                </SheetContent>
            </Sheet>

            <section
                className="relative flex min-h-0 min-w-0 flex-1 flex-col"
                onDragEnter={handleDragEnter}
                onDragOver={handleDragOver}
                onDragLeave={handleDragLeave}
                onDrop={handleDrop}
            >
                {isViewportDragging && (
                    <div
                        data-testid="assistant-drop-overlay"
                        className="pointer-events-none fixed inset-0 z-40 flex items-center justify-center bg-background/80 p-6 backdrop-blur-xs lg:absolute"
                    >
                        <div className="flex max-w-sm flex-col items-center gap-2 rounded-2xl border-2 border-dashed border-primary/60 bg-card/95 px-8 py-6 text-center shadow-lg">
                            <div className="flex size-11 items-center justify-center rounded-full bg-primary/12 text-primary">
                                <Paperclip
                                    className="size-5"
                                    aria-hidden="true"
                                />
                            </div>
                            <p className="text-sm font-semibold text-foreground">
                                Drop files to attach
                            </p>
                            <p className="text-xs text-muted-foreground">
                                Images (JPG, PNG, WebP, GIF) or documents (PDF,
                                CSV, TXT) up to 10 MB each.
                            </p>
                        </div>
                    </div>
                )}

                <div className="hidden items-center justify-between gap-3 border-b border-border/80 bg-background/90 px-6 py-2.5 backdrop-blur-xs lg:flex">
                    <div className="flex min-w-0 items-center gap-2.5">
                        {availableWorkspaces.length > 1 ? (
                            <Select
                                value={activeTeam?.slug ?? undefined}
                                disabled={streaming || loadingHistory}
                                onValueChange={handleWorkspaceSelect}
                            >
                                <SelectTrigger
                                    aria-label="Assistant workspace"
                                    size="sm"
                                    className="h-8 w-auto max-w-xs gap-2 rounded-lg border-border/80 bg-card text-xs font-medium"
                                >
                                    <Sprout
                                        className="size-3.5 shrink-0 text-primary"
                                        aria-hidden="true"
                                    />
                                    <SelectValue
                                        placeholder={
                                            activeTeam?.name ??
                                            'Select workspace'
                                        }
                                    />
                                </SelectTrigger>
                                <SelectContent>
                                    {availableWorkspaces.map((workspace) => (
                                        <SelectItem
                                            key={workspace.id}
                                            value={workspace.slug}
                                            className="text-xs"
                                        >
                                            {workspace.name}
                                        </SelectItem>
                                    ))}
                                </SelectContent>
                            </Select>
                        ) : (
                            <div className="flex min-w-0 items-center gap-2 text-xs font-medium text-foreground">
                                <Sprout
                                    className="size-3.5 shrink-0 text-primary"
                                    aria-hidden="true"
                                />
                                <span className="truncate">
                                    {activeTeam?.name ?? currentTeam?.name}
                                </span>
                            </div>
                        )}

                        {pendingApprovals.length > 0 && (
                            <Badge
                                variant="outline"
                                className="gap-1 border-amber-500/40 bg-amber-500/10 text-[11px] text-amber-800 dark:text-amber-200"
                            >
                                <ShieldAlert
                                    className="size-3"
                                    aria-hidden="true"
                                />
                                <span>
                                    {pendingApprovals.length} pending approval
                                    {pendingApprovals.length === 1 ? '' : 's'}
                                </span>
                            </Badge>
                        )}
                    </div>

                    <span className="text-[11px] text-muted-foreground">
                        Changes always require approval
                    </span>
                </div>

                {isCrossWorkspaceContext && activeTeam && currentTeam && (
                    <div
                        className="flex flex-wrap items-center justify-between gap-2 border-b border-primary/25 bg-primary/[0.07] px-4 py-2 text-xs lg:px-6"
                        data-testid="assistant-cross-workspace-banner"
                    >
                        <div className="flex min-w-0 items-center gap-2 text-foreground">
                            <Sprout
                                className="size-3.5 shrink-0 text-primary"
                                aria-hidden="true"
                            />
                            <span className="truncate">
                                Answering in <strong>{activeTeam.name}</strong>
                            </span>
                        </div>
                        <div className="flex items-center gap-1.5">
                            <Button
                                type="button"
                                variant="outline"
                                size="sm"
                                className="h-8 gap-1 rounded-lg bg-background/90 px-2.5 text-[11px] sm:h-7"
                                disabled={streaming}
                                onClick={openActiveWorkspacePage}
                            >
                                <ExternalLink
                                    className="size-3"
                                    aria-hidden="true"
                                />
                                <span>Open workspace</span>
                            </Button>
                            <Button
                                type="button"
                                variant="ghost"
                                size="sm"
                                className="h-8 rounded-lg px-2.5 text-[11px] text-muted-foreground hover:text-foreground sm:h-7"
                                disabled={streaming}
                                onClick={() =>
                                    void switchWorkspaceContext({
                                        id: currentTeam.id,
                                        name: currentTeam.name,
                                        slug: currentTeam.slug,
                                    })
                                }
                            >
                                Back to {currentTeam.name}
                            </Button>
                        </div>
                    </div>
                )}

                <div className="flex items-center justify-between gap-2 border-b border-border/80 bg-linear-to-b from-primary/[0.06] to-transparent px-2 py-1.5 lg:hidden">
                    <div className="flex min-w-0 items-center gap-1.5">
                        <Button
                            type="button"
                            variant="ghost"
                            size="icon"
                            className="min-h-11 min-w-11 shrink-0 rounded-lg"
                            aria-label="Open conversation history"
                            data-testid="assistant-mobile-history-trigger"
                            onClick={() => setMobileHistoryOpen(true)}
                        >
                            <PanelLeft className="size-5" aria-hidden="true" />
                        </Button>
                        <div className="min-w-0">
                            <div className="flex items-center gap-1.5">
                                <h1 className="truncate text-sm font-semibold">
                                    Farmwell Assistant
                                </h1>
                                {pendingApprovals.length > 0 && (
                                    <Badge
                                        variant="outline"
                                        className="shrink-0 gap-1 border-amber-500/40 bg-amber-500/10 px-1.5 py-0 text-[10px] text-amber-800 dark:text-amber-200"
                                    >
                                        <ShieldAlert
                                            className="size-2.5"
                                            aria-hidden="true"
                                        />
                                        <span>{pendingApprovals.length}</span>
                                    </Badge>
                                )}
                            </div>
                            <p className="truncate text-[11px] text-muted-foreground">
                                {activeTeam?.name ?? currentTeam?.name}
                            </p>
                        </div>
                    </div>

                    <Button
                        type="button"
                        variant="ghost"
                        size="icon"
                        className="min-h-11 min-w-11 shrink-0 rounded-lg"
                        title="New conversation"
                        aria-label="New conversation"
                        disabled={streaming}
                        onClick={() => handleStartNewConversation(false)}
                    >
                        <MessageSquarePlus
                            className="size-5"
                            aria-hidden="true"
                        />
                    </Button>
                </div>

                <div className="relative flex min-h-0 flex-1 flex-col">
                    <div
                        ref={messagesViewportRef}
                        onScroll={handleMessagesScroll}
                        className="flex-1 scroll-pb-24 overflow-y-auto px-4 py-6"
                    >
                        <div className="mx-auto w-full max-w-3xl">
                            <AssistantMessageList
                                messages={messages}
                                pendingApprovals={pendingApprovals}
                                approvalChoices={approvalChoices}
                                starterPrompts={starterPrompts}
                                followUpSuggestions={followUpSuggestions}
                                loadingHistory={loadingHistory}
                                loadingSuggestions={loadingSuggestions}
                                streaming={streaming}
                                errorMessage={errorMessage}
                                canRetry={canRetry}
                                copiedMessageId={copiedMessageId}
                                activeWorkspaceName={activeTeam?.name ?? null}
                                isCrossWorkspace={isCrossWorkspaceContext}
                                availableWorkspacesCount={
                                    availableWorkspaces.length
                                }
                                variant="page"
                                onSelectPrompt={(prompt) =>
                                    void sendPrompt(prompt)
                                }
                                onCopyMessage={(id, content) =>
                                    void copyMessageContent(id, content)
                                }
                                onResolveApproval={(id, decision) =>
                                    void resolveApproval(id, decision)
                                }
                                onClearApproval={clearApprovalDecision}
                                onApproveAll={() => void approveAllPending()}
                                onRetry={() => void retryLastPrompt()}
                                onDismissError={dismissError}
                                onSelectClarificationWorkspace={(
                                    workspace,
                                    originalPrompt,
                                ) =>
                                    void switchWorkspaceContext(workspace, {
                                        rerunPrompt: originalPrompt,
                                        lockWorkspace: true,
                                    })
                                }
                                onSwitchWorkspace={(workspace) =>
                                    void switchWorkspaceContext(workspace)
                                }
                            />
                        </div>
                    </div>

                    {showJumpToLatest && messages.length > 0 && (
                        <div className="pointer-events-none absolute inset-x-0 bottom-3 flex justify-center px-4">
                            <Button
                                type="button"
                                variant="outline"
                                size="sm"
                                data-testid="assistant-jump-to-latest"
                                className="pointer-events-auto min-h-10 gap-1.5 rounded-full border-border/90 bg-background/95 px-3.5 text-xs font-medium shadow-md backdrop-blur-xs hover:bg-muted sm:min-h-8"
                                onClick={() =>
                                    void scrollToBottom({ force: true })
                                }
                            >
                                <ArrowDown
                                    className="size-3.5 text-primary"
                                    aria-hidden="true"
                                />
                                <span>
                                    {streaming
                                        ? 'New output · Jump to latest'
                                        : 'Jump to latest'}
                                </span>
                            </Button>
                        </div>
                    )}
                </div>

                <div className="mx-auto w-full max-w-3xl">
                    <AssistantComposer
                        value={promptInput}
                        onChange={setPromptInput}
                        pendingAttachments={pendingAttachments}
                        pendingApprovalsCount={pendingApprovals.length}
                        streaming={streaming}
                        canSend={canSend}
                        onSubmit={() => void sendPrompt()}
                        onStop={stopStreaming}
                        onAddFiles={addAttachments}
                        onRemoveAttachment={removeAttachment}
                    />
                </div>
            </section>

            <ConfirmDialog
                open={deleteTargetId !== null}
                onOpenChange={(open) => {
                    if (!open) {
                        setDeleteTargetId(null);
                    }
                }}
                title="Delete conversation?"
                description="This permanently removes the conversation history and any uploaded attachments."
                confirmLabel="Delete"
                variant="destructive"
                processing={deleting}
                onConfirm={handleConfirmDelete}
            />
        </div>
    );
}
