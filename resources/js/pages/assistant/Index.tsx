import { Head, resetLayoutProps, setLayoutProps } from '@inertiajs/react';
import {
    ExternalLink,
    MessageSquare,
    MessageSquarePlus,
    ShieldAlert,
    Sparkles,
    Sprout,
    Trash2,
} from 'lucide-react';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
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
import { useFarmwellAssistant } from '@/hooks/useFarmwellAssistant';
import type {
    AssistantApprovalDecision,
    PendingApprovalItem,
} from '@/hooks/useFarmwellAssistant';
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

export default function AssistantIndex({ initialConversationId }: Props) {
    const messagesViewportRef = useRef<HTMLDivElement | null>(null);
    const loadedSlugRef = useRef<string | null>(null);

    const scrollToBottom = useCallback(async () => {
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

    const [deleteTargetId, setDeleteTargetId] = useState<string | null>(null);
    const [clearedState, setClearedState] = useState<{
        list: PendingApprovalItem[];
        ids: string[];
    }>({ list: [], ids: [] });

    const activeClearedIds = useMemo(
        () => (clearedState.list === pendingApprovals ? clearedState.ids : []),
        [clearedState, pendingApprovals],
    );

    const visibleApprovalChoices = useMemo(() => {
        if (activeClearedIds.length === 0) {
            return approvalChoices;
        }

        const next = new Map(approvalChoices);

        for (const id of activeClearedIds) {
            next.delete(id);
        }

        return next;
    }, [activeClearedIds, approvalChoices]);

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

    const handleConversationSelect = (value: string) => {
        if (value.length > 0) {
            void selectConversation(value);
        }
    };

    const handleResolveApproval = (
        id: string,
        decision: AssistantApprovalDecision,
    ) => {
        setClearedState((current) => {
            const base = current.list === pendingApprovals ? current.ids : [];

            return {
                list: pendingApprovals,
                ids: base.filter((entry) => entry !== id),
            };
        });
        void resolveApproval(id, decision);
    };

    const handleClearApproval = (id: string) => {
        setClearedState((current) => {
            const base = current.list === pendingApprovals ? current.ids : [];

            if (base.includes(id)) {
                return current;
            }

            return { list: pendingApprovals, ids: [...base, id] };
        });
    };

    const handleConfirmDelete = async () => {
        if (!deleteTargetId) {
            return;
        }

        const target = deleteTargetId;
        setDeleteTargetId(null);
        await deleteConversation(target);
    };

    return (
        <div
            className="flex h-[calc(100svh-4rem)] min-h-0 flex-1 flex-col lg:flex-row"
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
                            <Sparkles className="size-3.5" />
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
                        onClick={() => startNewConversation()}
                    >
                        <MessageSquarePlus className="size-3.5" />
                        <span>New</span>
                    </Button>
                </div>

                <div className="flex-1 space-y-1 overflow-y-auto p-2">
                    {!loadingHistory && conversations.length === 0 && (
                        <p className="px-2 py-6 text-center text-xs text-muted-foreground">
                            No past conversations yet.
                        </p>
                    )}

                    {conversations.map((conversation) => {
                        const isActive =
                            conversation.id === activeConversationId;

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
                                    className="flex min-w-0 flex-1 items-center gap-2 px-2.5 py-2 text-left text-xs"
                                    disabled={
                                        streaming || loadingHistory || deleting
                                    }
                                    onClick={() =>
                                        void selectConversation(conversation.id)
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
                                    className="mr-1 size-6 shrink-0 text-muted-foreground opacity-0 transition-opacity group-hover:opacity-100 hover:text-destructive focus-visible:opacity-100"
                                    title="Delete conversation"
                                    disabled={streaming || deleting}
                                    onClick={() =>
                                        setDeleteTargetId(conversation.id)
                                    }
                                >
                                    <Trash2 className="size-3" />
                                    <span className="sr-only">
                                        Delete conversation
                                    </span>
                                </Button>
                            </div>
                        );
                    })}
                </div>
            </aside>

            <section className="flex min-h-0 min-w-0 flex-1 flex-col">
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
                                    <Sprout className="size-3.5 shrink-0 text-primary" />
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
                                <Sprout className="size-3.5 shrink-0 text-primary" />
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
                                <ShieldAlert className="size-3" />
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
                            <Sprout className="size-3.5 shrink-0 text-primary" />
                            <span className="truncate">
                                Answering in <strong>{activeTeam.name}</strong>
                            </span>
                        </div>
                        <div className="flex items-center gap-1.5">
                            <Button
                                type="button"
                                variant="outline"
                                size="sm"
                                className="h-7 gap-1 rounded-lg bg-background/90 px-2.5 text-[11px]"
                                disabled={streaming}
                                onClick={openActiveWorkspacePage}
                            >
                                <ExternalLink className="size-3" />
                                <span>Open workspace</span>
                            </Button>
                            <Button
                                type="button"
                                variant="ghost"
                                size="sm"
                                className="h-7 rounded-lg px-2.5 text-[11px] text-muted-foreground hover:text-foreground"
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

                <div className="flex flex-col gap-2 border-b border-border/80 bg-linear-to-b from-primary/[0.06] to-transparent px-4 py-3 lg:hidden">
                    <div className="flex items-center justify-between gap-2">
                        <div className="flex min-w-0 items-center gap-2">
                            <div className="flex size-7 shrink-0 items-center justify-center rounded-lg bg-primary/12 text-primary ring-1 ring-primary/20">
                                <Sparkles className="size-3.5" />
                            </div>
                            <div className="min-w-0">
                                <h1 className="truncate text-sm font-semibold">
                                    Farmwell Assistant
                                </h1>
                                <p className="truncate text-[11px] text-muted-foreground">
                                    {activeTeam?.name ?? currentTeam?.name} ·
                                    Actions require approval
                                </p>
                            </div>
                        </div>
                        <div className="flex items-center gap-1">
                            <Button
                                type="button"
                                variant="ghost"
                                size="icon-sm"
                                title="New conversation"
                                disabled={streaming}
                                onClick={() => startNewConversation()}
                            >
                                <MessageSquarePlus className="size-4" />
                                <span className="sr-only">
                                    New conversation
                                </span>
                            </Button>
                            {activeConversationId && (
                                <Button
                                    type="button"
                                    variant="ghost"
                                    size="icon-sm"
                                    title="Delete conversation"
                                    className="text-muted-foreground hover:text-destructive"
                                    disabled={streaming || deleting}
                                    onClick={() =>
                                        setDeleteTargetId(activeConversationId)
                                    }
                                >
                                    <Trash2 className="size-4" />
                                    <span className="sr-only">
                                        Delete conversation
                                    </span>
                                </Button>
                            )}
                        </div>
                    </div>

                    {availableWorkspaces.length > 1 && (
                        <Select
                            value={activeTeam?.slug ?? undefined}
                            disabled={streaming || loadingHistory}
                            onValueChange={handleWorkspaceSelect}
                        >
                            <SelectTrigger
                                aria-label="Assistant workspace"
                                size="sm"
                                className="w-full rounded-lg border-input bg-background/85 text-xs font-medium text-foreground"
                            >
                                <Sprout className="size-3.5 shrink-0 text-primary" />
                                <SelectValue
                                    placeholder={
                                        activeTeam?.name ?? 'Select workspace'
                                    }
                                />
                            </SelectTrigger>
                            <SelectContent className="max-w-[calc(100vw-2rem)]">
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

                    {conversations.length > 0 && (
                        <Select
                            value={activeConversationId ?? undefined}
                            disabled={streaming || loadingHistory || deleting}
                            onValueChange={handleConversationSelect}
                        >
                            <SelectTrigger
                                aria-label="Conversation history"
                                size="sm"
                                className="w-full rounded-lg border-input bg-background/85 text-xs font-medium text-foreground"
                            >
                                <SelectValue placeholder="New conversation — or switch chat…" />
                            </SelectTrigger>
                            <SelectContent className="max-w-[calc(100vw-2rem)]">
                                {conversations.map((conversation) => (
                                    <SelectItem
                                        key={conversation.id}
                                        value={conversation.id}
                                        className="text-xs"
                                    >
                                        {conversation.title ||
                                            'Untitled conversation'}
                                    </SelectItem>
                                ))}
                            </SelectContent>
                        </Select>
                    )}
                </div>

                <div
                    ref={messagesViewportRef}
                    className="flex-1 overflow-y-auto px-4 py-6"
                >
                    <div className="mx-auto w-full max-w-3xl">
                        <AssistantMessageList
                            messages={messages}
                            pendingApprovals={pendingApprovals}
                            approvalChoices={visibleApprovalChoices}
                            starterPrompts={starterPrompts}
                            followUpSuggestions={followUpSuggestions}
                            loadingHistory={loadingHistory}
                            loadingSuggestions={loadingSuggestions}
                            streaming={streaming}
                            errorMessage={errorMessage}
                            copiedMessageId={copiedMessageId}
                            activeWorkspaceName={activeTeam?.name ?? null}
                            isCrossWorkspace={isCrossWorkspaceContext}
                            availableWorkspacesCount={
                                availableWorkspaces.length
                            }
                            variant="page"
                            onSelectPrompt={(prompt) => void sendPrompt(prompt)}
                            onCopyMessage={(id, content) =>
                                void copyMessageContent(id, content)
                            }
                            onResolveApproval={handleResolveApproval}
                            onClearApproval={handleClearApproval}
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

                <div className="mx-auto w-full max-w-3xl">
                    <AssistantComposer
                        value={promptInput}
                        onChange={setPromptInput}
                        pendingAttachments={pendingAttachments}
                        pendingApprovalsCount={pendingApprovals.length}
                        streaming={streaming}
                        canSend={canSend}
                        onSubmit={() => void sendPrompt()}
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
