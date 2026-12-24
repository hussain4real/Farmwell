import { Link } from '@inertiajs/react';
import {
    ArrowDown,
    Maximize2,
    MessageSquarePlus,
    Paperclip,
    Sparkles,
    Sprout,
} from 'lucide-react';
import type { DragEvent, MouseEvent } from 'react';
import { useCallback, useEffect, useRef, useState } from 'react';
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
    SheetTitle,
} from '@/components/ui/sheet';
import { useFarmwellAssistant } from '@/hooks/useFarmwellAssistant';
import {
    buildConversationPageUrl,
    isViewportNearBottom,
} from '@/lib/assistantUi';
import { routes } from '@/routes';
import { AssistantComposer } from './AssistantComposer';
import { AssistantMessageList } from './AssistantMessageList';

export type AssistantQuickDrawerProps = {
    open: boolean;
    onOpenChange: (open: boolean) => void;
};

function hasDraggedFiles(event: DragEvent<HTMLElement>): boolean {
    const types = event.dataTransfer?.types;

    if (!types) {
        return false;
    }

    return Array.from(types).includes('Files');
}

export function AssistantQuickDrawerBody({ onClose }: { onClose: () => void }) {
    const messagesViewportRef = useRef<HTMLDivElement | null>(null);
    const loadedSlugRef = useRef<string | null>(null);
    const isPinnedToBottomRef = useRef(true);
    const dragDepthRef = useRef(0);
    const [showJumpToLatest, setShowJumpToLatest] = useState(false);
    const [isViewportDragging, setIsViewportDragging] = useState(false);

    const scrollToBottom = useCallback(
        async (scrollOptions?: { force?: boolean }): Promise<void> => {
            const force = scrollOptions?.force === true;

            if (!force && !isPinnedToBottomRef.current) {
                return;
            }

            if (force) {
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
        },
        [],
    );

    const handleScopeReset = useCallback(() => {
        loadedSlugRef.current = null;
        isPinnedToBottomRef.current = true;
        setShowJumpToLatest(false);
        dragDepthRef.current = 0;
        setIsViewportDragging(false);
    }, []);

    const {
        currentTeam,
        activeTeam,
        availableWorkspaces,
        isCrossWorkspaceContext,
        loadingHistory,
        streaming,
        promptInput,
        setPromptInput,
        errorMessage,
        canRetry,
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
        switchWorkspaceContext,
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
    } = useFarmwellAssistant({
        scrollToBottom,
        onScopeReset: handleScopeReset,
    });

    const currentTeamSlug = currentTeam?.slug ?? '';

    useEffect(() => {
        if (!currentTeamSlug) {
            return;
        }

        if (loadedSlugRef.current !== currentTeamSlug) {
            loadedSlugRef.current = currentTeamSlug;
            void loadHistory(null);
        }
    }, [currentTeamSlug, loadHistory]);

    const expandSlug = activeTeam?.slug ?? currentTeamSlug;
    const expandHref = expandSlug
        ? buildConversationPageUrl(
              routes.assistant.index(expandSlug),
              expandSlug,
              activeConversationId,
          )
        : '/';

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
        dragDepthRef.current = 0;
        setIsViewportDragging(false);

        if (!hasDraggedFiles(event) || event.defaultPrevented) {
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

    const handleExpandClick = (event: MouseEvent<Element>) => {
        if (streaming) {
            event.preventDefault();

            return;
        }

        if (
            !event.metaKey &&
            !event.ctrlKey &&
            !event.shiftKey &&
            !event.altKey &&
            event.button === 0
        ) {
            stashNavigationHandoff(expandSlug);
            onClose();
        }
    };

    return (
        <div
            className="relative flex min-h-0 flex-1 flex-col"
            onDragEnter={handleDragEnter}
            onDragOver={handleDragOver}
            onDragLeave={handleDragLeave}
            onDrop={handleDrop}
        >
            {isViewportDragging && (
                <div
                    data-testid="assistant-drawer-drop-overlay"
                    className="pointer-events-none absolute inset-0 z-40 flex items-center justify-center bg-background/85 p-6 backdrop-blur-xs"
                >
                    <div className="flex max-w-xs flex-col items-center gap-2 rounded-2xl border-2 border-dashed border-primary/60 bg-card/95 px-6 py-5 text-center shadow-lg">
                        <div className="flex size-10 items-center justify-center rounded-full bg-primary/12 text-primary">
                            <Paperclip className="size-4" aria-hidden="true" />
                        </div>
                        <p className="text-sm font-semibold text-foreground">
                            Drop files to attach
                        </p>
                        <p className="text-xs text-muted-foreground">
                            Images, PDF, CSV, or TXT up to 10 MB each.
                        </p>
                    </div>
                </div>
            )}

            <header className="border-b border-border/80 bg-background/95 px-4 py-3 pr-11 backdrop-blur-xs">
                <div className="flex items-center justify-between gap-2">
                    <div className="flex min-w-0 items-center gap-2">
                        <div className="flex size-7 shrink-0 items-center justify-center rounded-lg bg-primary/12 text-primary ring-1 ring-primary/20">
                            <Sparkles className="size-3.5" aria-hidden="true" />
                        </div>
                        <div className="min-w-0">
                            <SheetTitle className="truncate text-sm font-semibold">
                                Farmwell Assistant
                            </SheetTitle>
                            <SheetDescription className="truncate text-[11px]">
                                {activeTeam?.name ?? currentTeam?.name}
                            </SheetDescription>
                        </div>
                    </div>

                    <div className="flex shrink-0 items-center gap-1">
                        <Button
                            type="button"
                            variant="ghost"
                            size="icon-sm"
                            aria-label="New conversation"
                            title="New conversation"
                            disabled={streaming}
                            onClick={startNewConversation}
                            className="size-9 rounded-lg text-muted-foreground hover:text-foreground sm:size-8"
                        >
                            <MessageSquarePlus
                                className="size-4"
                                aria-hidden="true"
                            />
                        </Button>
                        {streaming ? (
                            <Button
                                type="button"
                                variant="ghost"
                                size="icon-sm"
                                disabled
                                data-testid="assistant-drawer-expand"
                                aria-label="Expand to full page (available when response finishes)"
                                title="Wait for the response to finish before expanding"
                                className="size-9 rounded-lg text-muted-foreground sm:size-8"
                            >
                                <Maximize2
                                    className="size-4"
                                    aria-hidden="true"
                                />
                            </Button>
                        ) : (
                            <Button
                                asChild
                                variant="ghost"
                                size="icon-sm"
                                className="size-9 rounded-lg text-muted-foreground hover:text-foreground sm:size-8"
                            >
                                <Link
                                    href={expandHref}
                                    data-testid="assistant-drawer-expand"
                                    aria-label="Expand to full page"
                                    title="Expand to full page"
                                    onClick={handleExpandClick}
                                >
                                    <Maximize2
                                        className="size-4"
                                        aria-hidden="true"
                                    />
                                </Link>
                            </Button>
                        )}
                    </div>
                </div>

                {availableWorkspaces.length > 1 && (
                    <div className="mt-2.5">
                        <Select
                            value={activeTeam?.slug ?? undefined}
                            disabled={streaming || loadingHistory}
                            onValueChange={handleWorkspaceSelect}
                        >
                            <SelectTrigger
                                aria-label="Assistant workspace"
                                size="sm"
                                className="h-9 w-full rounded-lg border-input bg-background text-xs font-medium text-foreground sm:h-8"
                            >
                                <Sprout
                                    className="size-3.5 shrink-0 text-primary"
                                    aria-hidden="true"
                                />
                                <SelectValue
                                    placeholder={
                                        activeTeam?.name ?? 'Select workspace'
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
                    </div>
                )}
            </header>

            <div className="relative min-h-0 flex-1">
                <div
                    ref={messagesViewportRef}
                    onScroll={handleMessagesScroll}
                    className="h-full scroll-pb-24 overflow-y-auto px-4 py-4"
                >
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
                        activeWorkspaceName={
                            activeTeam?.name ?? currentTeam?.name ?? null
                        }
                        isCrossWorkspace={isCrossWorkspaceContext}
                        availableWorkspacesCount={availableWorkspaces.length}
                        variant="drawer"
                        onNavigate={onClose}
                        onSelectPrompt={(prompt) => void sendPrompt(prompt)}
                        onCopyMessage={(id, text) =>
                            void copyMessageContent(id, text)
                        }
                        onResolveApproval={resolveApproval}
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

                {showJumpToLatest && (
                    <div className="pointer-events-none absolute inset-x-0 bottom-3 flex justify-center px-4">
                        <Button
                            type="button"
                            variant="outline"
                            size="sm"
                            data-testid="assistant-drawer-jump-to-latest"
                            onClick={() => void scrollToBottom({ force: true })}
                            className="pointer-events-auto h-8 gap-1.5 rounded-full border-border/90 bg-background/95 px-3 text-xs font-medium shadow-md backdrop-blur-xs"
                        >
                            <ArrowDown
                                className="size-3.5"
                                aria-hidden="true"
                            />
                            <span>Jump to latest</span>
                        </Button>
                    </div>
                )}
            </div>

            <AssistantComposer
                key={activeTeam?.slug || currentTeamSlug || 'default'}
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
    );
}

export function AssistantQuickDrawer({
    open,
    onOpenChange,
}: AssistantQuickDrawerProps) {
    return (
        <Sheet open={open} onOpenChange={onOpenChange}>
            <SheetContent
                side="right"
                data-testid="assistant-quick-drawer"
                className="flex h-dvh w-full max-w-full flex-col gap-0 p-0 sm:max-w-lg"
            >
                {open ? (
                    <AssistantQuickDrawerBody
                        onClose={() => onOpenChange(false)}
                    />
                ) : null}
            </SheetContent>
        </Sheet>
    );
}

export default AssistantQuickDrawer;
