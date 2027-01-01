import {
    AlertCircle,
    ArrowUpRight,
    Check,
    CheckCircle2,
    ChevronDown,
    ChevronLeft,
    ChevronRight,
    Copy,
    CornerDownRight,
    Download,
    ExternalLink,
    FileText,
    Loader2,
    RotateCcw,
    Sparkles,
    Sprout,
    Volume2,
    Wrench,
    X,
    XCircle,
    ZoomIn,
} from 'lucide-react';
import { Fragment, useMemo, useState } from 'react';
import { Alert, AlertDescription } from '@/components/ui/alert';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import {
    Collapsible,
    CollapsibleContent,
    CollapsibleTrigger,
} from '@/components/ui/collapsible';
import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogHeader,
    DialogTitle,
} from '@/components/ui/dialog';
import type {
    AssistantApprovalDecision,
    AssistantMessage,
    AssistantWorkspaceOption,
    PendingApprovalItem,
    ToolCallSummary,
} from '@/hooks/useFarmwellAssistant';
import {
    formatAssistantToolLabel,
    formatMessageDayDivider,
    formatMessageTime,
    messageDayKey,
    summarizeToolCalls,
} from '@/lib/assistantUi';
import { cn } from '@/lib/utils';
import { AssistantApprovalCard } from './AssistantApprovalCard';
import { AssistantInputCard } from './AssistantInputCard';
import { AssistantMessageContent } from './AssistantMessageContent';
import { AssistantWorkspaceCard } from './AssistantWorkspaceCard';

export type AssistantMessageListProps = {
    messages: AssistantMessage[];
    pendingApprovals: PendingApprovalItem[];
    approvalChoices: Map<string, AssistantApprovalDecision>;
    starterPrompts: string[];
    followUpSuggestions: string[];
    loadingHistory: boolean;
    loadingSuggestions: boolean;
    streaming: boolean;
    errorMessage: string | null;
    canRetry?: boolean;
    copiedMessageId: string | null;
    activeWorkspaceName?: string | null;
    isCrossWorkspace?: boolean;
    availableWorkspacesCount?: number;
    variant?: 'drawer' | 'page';
    onNavigate?: () => void;
    onSelectPrompt: (prompt: string) => void;
    onCopyMessage: (id: string, text: string) => void;
    onResolveApproval: (
        id: string,
        decision: AssistantApprovalDecision,
    ) => void;
    onClearApproval: (id: string) => void;
    onApproveAll?: () => void;
    onRetry?: () => void;
    onDismissError?: () => void;
    onSelectClarificationWorkspace: (
        workspace: AssistantWorkspaceOption,
        originalPrompt: string,
    ) => void;
    onSwitchWorkspace: (workspace: AssistantWorkspaceOption) => void;
};

function activeToolLabel(message: AssistantMessage): string {
    const running = [...message.tool_calls]
        .reverse()
        .find((call) => !call.answered);

    if (!running) {
        return 'Thinking…';
    }

    return `Checking ${formatAssistantToolLabel(running.name).toLowerCase()}…`;
}

function ToolCallBadge({
    call,
    streaming,
}: {
    call: ToolCallSummary;
    streaming: boolean;
}) {
    return (
        <Badge
            variant="outline"
            className={cn(
                'gap-1 rounded-full border-border/70 bg-muted/40 px-2 py-0 text-[11px] font-normal',
                call.answered && !call.denied && call.successful
                    ? 'border-emerald-500/30 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300'
                    : call.denied || !call.successful
                      ? 'border-destructive/30 bg-destructive/10 text-destructive'
                      : undefined,
            )}
        >
            {streaming && !call.answered ? (
                <Loader2 className="size-2.5 animate-spin" aria-hidden="true" />
            ) : call.denied || !call.successful ? (
                <XCircle className="size-2.5" aria-hidden="true" />
            ) : (
                <CheckCircle2 className="size-2.5" aria-hidden="true" />
            )}
            <span>{formatAssistantToolLabel(call.name)}</span>
        </Badge>
    );
}

function MessageToolCalls({
    calls,
    streaming,
}: {
    calls: ToolCallSummary[];
    streaming: boolean;
}) {
    const [expanded, setExpanded] = useState(false);

    if (calls.length === 0) {
        return null;
    }

    const summary = summarizeToolCalls(calls, streaming);

    if (summary.shouldCollapse) {
        const succeededCount = summary.completedCount - summary.failedCount;
        const label = summary.allSucceeded
            ? `Used ${summary.completedCount} tools`
            : `${succeededCount} of ${summary.completedCount} tools succeeded`;

        return (
            <Collapsible
                open={expanded}
                onOpenChange={setExpanded}
                className="flex flex-col items-start gap-1.5"
            >
                <CollapsibleTrigger asChild>
                    <button
                        type="button"
                        data-testid="assistant-tools-toggle"
                        aria-expanded={expanded}
                        className={cn(
                            'inline-flex items-center gap-1 rounded-full border px-2 py-0.5 text-[11px] font-medium transition-colors focus-visible:ring-2 focus-visible:ring-primary/40 focus-visible:outline-none',
                            summary.allSucceeded
                                ? 'border-emerald-500/30 bg-emerald-500/10 text-emerald-700 hover:bg-emerald-500/15 dark:text-emerald-300'
                                : 'border-amber-500/40 bg-amber-500/10 text-amber-800 hover:bg-amber-500/15 dark:text-amber-200',
                        )}
                    >
                        <Wrench className="size-2.5" aria-hidden="true" />
                        <span>{label}</span>
                        <ChevronDown
                            className={cn(
                                'size-3 transition-transform duration-150',
                                expanded && 'rotate-180',
                            )}
                            aria-hidden="true"
                        />
                    </button>
                </CollapsibleTrigger>
                <CollapsibleContent className="flex flex-wrap gap-1.5">
                    {calls.map((call) => (
                        <ToolCallBadge
                            key={call.id || call.name}
                            call={call}
                            streaming={streaming}
                        />
                    ))}
                </CollapsibleContent>
            </Collapsible>
        );
    }

    return (
        <>
            {calls.map((call) => (
                <ToolCallBadge
                    key={call.id || call.name}
                    call={call}
                    streaming={streaming}
                />
            ))}
        </>
    );
}

export function AssistantMessageList({
    messages,
    pendingApprovals,
    approvalChoices,
    starterPrompts,
    followUpSuggestions,
    loadingHistory,
    loadingSuggestions,
    streaming,
    errorMessage,
    canRetry = false,
    copiedMessageId,
    activeWorkspaceName = null,
    isCrossWorkspace = false,
    availableWorkspacesCount = 1,
    variant = 'drawer',
    onNavigate,
    onSelectPrompt,
    onCopyMessage,
    onResolveApproval,
    onClearApproval,
    onApproveAll,
    onRetry,
    onDismissError,
    onSelectClarificationWorkspace,
    onSwitchWorkspace,
}: AssistantMessageListProps) {
    const [lightboxTarget, setLightboxTarget] = useState<{
        messageId: string;
        imageIndex: number;
    } | null>(null);

    const activeLightbox = useMemo(() => {
        if (!lightboxTarget) {
            return null;
        }

        const targetMessage = messages.find(
            (msg) => msg.id === lightboxTarget.messageId,
        );

        if (!targetMessage) {
            return null;
        }

        const images = targetMessage.attachments.filter(
            (att) => att.kind === 'image' && Boolean(att.url),
        );

        if (images.length === 0) {
            return null;
        }

        const safeIndex = Math.min(
            Math.max(0, lightboxTarget.imageIndex),
            images.length - 1,
        );

        return {
            images,
            index: safeIndex,
            current: images[safeIndex],
        };
    }, [lightboxTarget, messages]);

    const messageRows = useMemo(() => {
        const now = new Date();
        let prevDayKey: string | null = null;
        const rows: Array<{
            message: AssistantMessage;
            dayLabel: string | null;
            timeLabel: string;
        }> = [];

        for (const message of messages) {
            const dayKey = messageDayKey(message.created_at);
            const dayLabel =
                dayKey && dayKey !== prevDayKey
                    ? formatMessageDayDivider(message.created_at, now)
                    : null;

            if (dayKey) {
                prevDayKey = dayKey;
            }

            rows.push({
                message,
                dayLabel,
                timeLabel: formatMessageTime(message.created_at),
            });
        }

        return rows;
    }, [messages]);

    const hasLaterUserMessage = (messageIndex: number): boolean =>
        messages.slice(messageIndex + 1).some((item) => item.role === 'user');

    const latest = messages[messages.length - 1];
    const showFollowUpSection =
        !streaming &&
        !loadingHistory &&
        pendingApprovals.length === 0 &&
        messages.length > 0 &&
        latest?.role === 'assistant' &&
        !latest.input_form &&
        (loadingSuggestions || followUpSuggestions.length > 0);

    const statusAnnouncement = errorMessage
        ? errorMessage
        : pendingApprovals.length > 0
          ? `Approval required for ${pendingApprovals.length} ${pendingApprovals.length === 1 ? 'action' : 'actions'}.`
          : streaming
            ? 'Farmwell Assistant is responding.'
            : '';

    return (
        <div
            className="space-y-5"
            role="log"
            aria-label="Conversation messages"
        >
            <div className="sr-only" aria-live="polite" role="status">
                {statusAnnouncement}
            </div>

            {loadingHistory && messages.length === 0 ? (
                <div className="space-y-4" aria-hidden="true">
                    <div className="space-y-2">
                        <div className="h-3 w-24 animate-pulse rounded bg-muted" />
                        <div className="h-16 w-4/5 animate-pulse rounded-2xl rounded-tl-sm bg-muted" />
                    </div>
                    <div className="ml-auto h-10 w-2/5 animate-pulse rounded-2xl rounded-br-sm bg-muted" />
                    <div className="space-y-2">
                        <div className="h-3 w-24 animate-pulse rounded bg-muted" />
                        <div className="h-28 w-11/12 animate-pulse rounded-2xl rounded-tl-sm bg-muted" />
                    </div>
                </div>
            ) : messages.length === 0 ? (
                <div
                    className={cn(
                        'space-y-4',
                        variant === 'page' ? 'py-8' : 'py-3',
                    )}
                >
                    <div
                        className={cn(
                            'rounded-2xl border border-primary/15 bg-linear-to-br from-primary/[0.07] via-card to-card p-4 text-xs leading-relaxed text-muted-foreground shadow-xs',
                            variant === 'page' && 'p-6 text-sm',
                        )}
                    >
                        <div className="mb-1.5 flex flex-wrap items-center justify-between gap-2 font-medium text-foreground">
                            <span className="flex items-center gap-1.5">
                                <Sparkles
                                    className="size-3.5 text-primary"
                                    aria-hidden="true"
                                />
                                <span>Farmwell Assistant</span>
                            </span>
                            {activeWorkspaceName && (
                                <Badge
                                    variant="outline"
                                    className="gap-1 border-primary/25 bg-background/80 text-[10.5px] font-medium text-foreground"
                                >
                                    <Sprout
                                        className="size-3 text-primary"
                                        aria-hidden="true"
                                    />
                                    <span>{activeWorkspaceName}</span>
                                </Badge>
                            )}
                        </div>
                        Ask about your farm operations, finance ledger, funding
                        phases, or investor portal—or attach a receipt photo,
                        PDF, or CSV to extract and record details.
                        {availableWorkspacesCount > 1 && (
                            <>
                                {' '}
                                You can also ask about any of your other
                                authorized farms by name right in this chat.
                            </>
                        )}{' '}
                        Whenever a change is ready to save, you&apos;ll get
                        Approve and Decline buttons first.
                    </div>

                    {starterPrompts.length > 0 && (
                        <div className="space-y-2">
                            <p className="text-[11px] font-medium tracking-wide text-muted-foreground uppercase">
                                Try asking
                            </p>
                            <div
                                className={
                                    variant === 'page'
                                        ? 'grid gap-2.5 sm:grid-cols-2'
                                        : 'flex flex-col gap-2'
                                }
                            >
                                {starterPrompts.map((prompt) => (
                                    <Button
                                        key={prompt}
                                        type="button"
                                        variant="outline"
                                        size="sm"
                                        className="group h-auto min-h-11 items-start justify-between gap-2 rounded-xl border-border/80 bg-card/70 px-3.5 py-2.5 text-left text-xs font-medium whitespace-normal transition-colors hover:border-primary/40 hover:bg-primary/[0.06] sm:min-h-0"
                                        disabled={streaming}
                                        onClick={() => onSelectPrompt(prompt)}
                                    >
                                        <span>{prompt}</span>
                                        <ArrowUpRight
                                            className="mt-0.5 size-3.5 shrink-0 text-muted-foreground/70 transition-transform group-hover:translate-x-0.5 group-hover:-translate-y-0.5 group-hover:text-primary"
                                            aria-hidden="true"
                                        />
                                    </Button>
                                ))}
                            </div>
                        </div>
                    )}
                </div>
            ) : null}

            {messageRows.map(
                ({ message, dayLabel, timeLabel }, messageIndex) => {
                    const validInputForm =
                        message.input_form &&
                        Array.isArray(message.input_form.fields) &&
                        message.input_form.fields.length > 0
                            ? message.input_form
                            : null;
                    const isActiveStreamMessage =
                        streaming &&
                        messageIndex === messages.length - 1 &&
                        message.role === 'assistant';
                    const hasRunningTool =
                        isActiveStreamMessage &&
                        message.tool_calls.some((call) => !call.answered);
                    let nextImageIndex = 0;

                    return (
                        <Fragment key={message.id}>
                            {dayLabel && (
                                <div
                                    role="separator"
                                    aria-label={dayLabel}
                                    data-testid="assistant-day-divider"
                                    className="flex items-center gap-3 py-1"
                                >
                                    <span
                                        className="h-px flex-1 bg-border/70"
                                        aria-hidden="true"
                                    />
                                    <span className="shrink-0 text-[10.5px] font-medium tracking-wide text-muted-foreground uppercase">
                                        {dayLabel}
                                    </span>
                                    <span
                                        className="h-px flex-1 bg-border/70"
                                        aria-hidden="true"
                                    />
                                </div>
                            )}

                            <div
                                className={cn(
                                    'flex flex-col gap-2',
                                    message.role === 'user'
                                        ? 'items-end'
                                        : 'items-start',
                                )}
                            >
                                {message.role === 'user' ? (
                                    <div className="flex max-w-[85%] flex-col items-end gap-2">
                                        {message.attachments.length > 0 && (
                                            <div
                                                className="flex flex-wrap justify-end gap-2"
                                                data-testid="assistant-message-attachments"
                                            >
                                                {message.attachments.map(
                                                    (att, attIndex) => {
                                                        const key = `${message.id}-att-${att.index ?? attIndex}`;

                                                        if (
                                                            att.kind ===
                                                                'image' &&
                                                            att.url
                                                        ) {
                                                            const imageIndex =
                                                                nextImageIndex++;

                                                            return (
                                                                <button
                                                                    key={key}
                                                                    type="button"
                                                                    data-testid="assistant-image-thumbnail"
                                                                    aria-label={`View ${att.name}`}
                                                                    title={`View ${att.name}`}
                                                                    onClick={() =>
                                                                        setLightboxTarget(
                                                                            {
                                                                                messageId:
                                                                                    message.id,
                                                                                imageIndex,
                                                                            },
                                                                        )
                                                                    }
                                                                    className="group relative overflow-hidden rounded-xl border border-border/80 bg-card shadow-xs transition hover:border-primary/50 focus-visible:ring-2 focus-visible:ring-primary/40 focus-visible:outline-none"
                                                                >
                                                                    <img
                                                                        src={
                                                                            att.url
                                                                        }
                                                                        alt={
                                                                            att.name
                                                                        }
                                                                        className="h-24 w-24 object-cover transition group-hover:scale-[1.03]"
                                                                    />
                                                                    <span
                                                                        className="pointer-events-none absolute right-1 bottom-1 flex size-5 items-center justify-center rounded-md bg-black/55 text-white opacity-0 transition-opacity group-hover:opacity-100 group-focus-visible:opacity-100"
                                                                        aria-hidden="true"
                                                                    >
                                                                        <ZoomIn className="size-3" />
                                                                    </span>
                                                                </button>
                                                            );
                                                        }

                                                        if (
                                                            att.kind ===
                                                                'audio' &&
                                                            att.url
                                                        ) {
                                                            return (
                                                                <div
                                                                    key={key}
                                                                    className="flex max-w-full flex-col gap-1.5 rounded-xl border border-border/80 bg-card px-3 py-2 text-xs font-medium text-foreground shadow-xs"
                                                                    data-testid="assistant-audio-attachment"
                                                                >
                                                                    <div className="flex items-center gap-1.5">
                                                                        <Volume2
                                                                            className="size-3.5 shrink-0 text-primary"
                                                                            aria-hidden="true"
                                                                        />
                                                                        <span className="truncate">
                                                                            {
                                                                                att.name
                                                                            }
                                                                        </span>
                                                                    </div>
                                                                    <audio
                                                                        controls
                                                                        preload="metadata"
                                                                        src={
                                                                            att.url
                                                                        }
                                                                        className="h-8 w-56 max-w-full"
                                                                    />
                                                                </div>
                                                            );
                                                        }

                                                        if (att.url) {
                                                            return (
                                                                <a
                                                                    key={key}
                                                                    href={
                                                                        att.url
                                                                    }
                                                                    target="_blank"
                                                                    rel="noopener noreferrer"
                                                                    className="inline-flex max-w-56 items-center gap-1.5 rounded-xl border border-border/80 bg-card px-2.5 py-1.5 text-xs font-medium text-foreground shadow-xs transition hover:border-primary/50"
                                                                    title={
                                                                        att.name
                                                                    }
                                                                >
                                                                    <FileText
                                                                        className="size-3.5 shrink-0 text-primary"
                                                                        aria-hidden="true"
                                                                    />
                                                                    <span className="truncate">
                                                                        {
                                                                            att.name
                                                                        }
                                                                    </span>
                                                                </a>
                                                            );
                                                        }

                                                        return (
                                                            <span
                                                                key={key}
                                                                className="inline-flex max-w-56 items-center gap-1.5 rounded-xl border border-border/80 bg-card px-2.5 py-1.5 text-xs font-medium text-foreground shadow-xs"
                                                            >
                                                                <FileText
                                                                    className="size-3.5 shrink-0 text-primary"
                                                                    aria-hidden="true"
                                                                />
                                                                <span className="truncate">
                                                                    {att.name}
                                                                </span>
                                                            </span>
                                                        );
                                                    },
                                                )}
                                            </div>
                                        )}

                                        {message.content && (
                                            <div className="rounded-2xl rounded-br-sm bg-primary px-3.5 py-2.5 text-sm leading-relaxed font-medium whitespace-pre-wrap text-primary-foreground shadow-xs">
                                                {message.content}
                                            </div>
                                        )}

                                        {(message.reaction || timeLabel) && (
                                            <div className="-mt-1 flex items-center gap-2 px-1">
                                                {timeLabel && (
                                                    <time
                                                        dateTime={
                                                            message.created_at ??
                                                            undefined
                                                        }
                                                        data-testid="assistant-message-time"
                                                        className="text-[10px] text-muted-foreground/75 tabular-nums"
                                                    >
                                                        {timeLabel}
                                                    </time>
                                                )}
                                                {message.reaction && (
                                                    <span
                                                        data-testid="assistant-user-reaction"
                                                        className="inline-flex items-center rounded-full border border-border/80 bg-card px-2 py-0.5 text-xs leading-none shadow-xs"
                                                        aria-label={`Assistant reacted with ${message.reaction}`}
                                                    >
                                                        {message.reaction}
                                                    </span>
                                                )}
                                            </div>
                                        )}
                                    </div>
                                ) : (
                                    <>
                                        <div className="flex w-full max-w-[96%] items-start justify-between gap-2 px-0.5">
                                            <div className="flex flex-wrap items-center gap-1.5">
                                                <span className="inline-flex items-center gap-1 text-[11px] font-medium text-muted-foreground">
                                                    <Sparkles
                                                        className="size-3 text-primary"
                                                        aria-hidden="true"
                                                    />
                                                    <span>
                                                        Farmwell Assistant
                                                    </span>
                                                </span>

                                                {timeLabel && (
                                                    <time
                                                        dateTime={
                                                            message.created_at ??
                                                            undefined
                                                        }
                                                        data-testid="assistant-message-time"
                                                        className="text-[10px] text-muted-foreground/75 tabular-nums"
                                                    >
                                                        {timeLabel}
                                                    </time>
                                                )}

                                                {message.switched_from &&
                                                message.workspace_name ? (
                                                    <Badge
                                                        variant="outline"
                                                        className="gap-1 rounded-full border-primary/35 bg-primary/10 px-2 py-0 text-[10.5px] font-medium text-primary"
                                                        data-testid="assistant-workspace-switched-badge"
                                                    >
                                                        <Sprout
                                                            className="size-2.5"
                                                            aria-hidden="true"
                                                        />
                                                        <span>
                                                            Switched to{' '}
                                                            {
                                                                message.workspace_name
                                                            }
                                                        </span>
                                                    </Badge>
                                                ) : message.workspace_name ? (
                                                    <Badge
                                                        variant="outline"
                                                        className="gap-1 rounded-full border-border/75 bg-muted/40 px-2 py-0 text-[10.5px] font-normal text-muted-foreground"
                                                    >
                                                        <Sprout
                                                            className="size-2.5"
                                                            aria-hidden="true"
                                                        />
                                                        <span>
                                                            {
                                                                message.workspace_name
                                                            }
                                                        </span>
                                                    </Badge>
                                                ) : null}

                                                <MessageToolCalls
                                                    calls={message.tool_calls}
                                                    streaming={
                                                        isActiveStreamMessage
                                                    }
                                                />
                                            </div>

                                            {message.content && !streaming && (
                                                <Button
                                                    type="button"
                                                    variant="ghost"
                                                    size="icon-sm"
                                                    className="size-8 shrink-0 rounded-md text-muted-foreground hover:text-foreground sm:size-6"
                                                    title={
                                                        copiedMessageId ===
                                                        message.id
                                                            ? 'Copied'
                                                            : 'Copy response'
                                                    }
                                                    onClick={() =>
                                                        onCopyMessage(
                                                            message.id,
                                                            message.content,
                                                        )
                                                    }
                                                >
                                                    {copiedMessageId ===
                                                    message.id ? (
                                                        <Check
                                                            className="size-3 text-emerald-600 dark:text-emerald-400"
                                                            aria-hidden="true"
                                                        />
                                                    ) : (
                                                        <Copy
                                                            className="size-3"
                                                            aria-hidden="true"
                                                        />
                                                    )}
                                                    <span className="sr-only">
                                                        Copy response
                                                    </span>
                                                </Button>
                                            )}
                                        </div>

                                        {message.content ? (
                                            <div className="w-full max-w-[96%] rounded-2xl rounded-tl-sm border border-border/75 bg-card/95 px-4 py-3.5 shadow-xs dark:bg-card/85">
                                                <AssistantMessageContent
                                                    content={message.content}
                                                    onNavigate={onNavigate}
                                                />
                                                {isActiveStreamMessage && (
                                                    <div
                                                        className="mt-2 flex items-center gap-1.5 text-[11px] text-muted-foreground"
                                                        data-testid="assistant-streaming-indicator"
                                                    >
                                                        {hasRunningTool ? (
                                                            <>
                                                                <Loader2
                                                                    className="size-3 animate-spin text-primary"
                                                                    aria-hidden="true"
                                                                />
                                                                <span>
                                                                    {activeToolLabel(
                                                                        message,
                                                                    )}
                                                                </span>
                                                            </>
                                                        ) : (
                                                            <span
                                                                className="inline-block h-3.5 w-1.5 animate-pulse rounded-xs bg-primary/70"
                                                                aria-hidden="true"
                                                            />
                                                        )}
                                                    </div>
                                                )}
                                            </div>
                                        ) : streaming &&
                                          !validInputForm &&
                                          !message.workspace_action ? (
                                            <div className="flex items-center gap-2 rounded-2xl rounded-tl-sm border border-border/70 bg-card/70 px-3.5 py-2.5 text-xs text-muted-foreground">
                                                <Loader2
                                                    className="size-3.5 animate-spin text-primary"
                                                    aria-hidden="true"
                                                />
                                                <span>
                                                    {activeToolLabel(message)}
                                                </span>
                                            </div>
                                        ) : null}

                                        {message.workspace_action && (
                                            <AssistantWorkspaceCard
                                                action={
                                                    message.workspace_action
                                                }
                                                disabled={streaming}
                                                onSelectWorkspace={
                                                    onSelectClarificationWorkspace
                                                }
                                                onSwitchWorkspace={
                                                    onSwitchWorkspace
                                                }
                                            />
                                        )}

                                        {validInputForm && (
                                            <AssistantInputCard
                                                key={message.id}
                                                formId={message.id}
                                                form={validInputForm}
                                                workspaceName={
                                                    isCrossWorkspace
                                                        ? activeWorkspaceName
                                                        : null
                                                }
                                                submitted={hasLaterUserMessage(
                                                    messageIndex,
                                                )}
                                                disabled={
                                                    streaming ||
                                                    pendingApprovals.length > 0
                                                }
                                                onSubmit={onSelectPrompt}
                                            />
                                        )}
                                    </>
                                )}
                            </div>
                        </Fragment>
                    );
                },
            )}

            {showFollowUpSection && (
                <div
                    className="space-y-1.5 pt-1"
                    data-testid="assistant-followup-chips"
                >
                    <p className="text-[11px] font-medium tracking-wide text-muted-foreground uppercase">
                        Suggested next
                    </p>
                    {loadingSuggestions && followUpSuggestions.length === 0 ? (
                        <div className="flex flex-wrap gap-2">
                            <div className="h-7 w-36 animate-pulse rounded-full bg-muted" />
                            <div className="h-7 w-44 animate-pulse rounded-full bg-muted" />
                        </div>
                    ) : (
                        <div className="flex flex-wrap gap-1.5">
                            {followUpSuggestions.map((chip) => (
                                <button
                                    key={chip}
                                    type="button"
                                    className="inline-flex min-h-9 items-center gap-1.5 rounded-full border border-border/80 bg-card/90 px-3 py-1.5 text-left text-xs font-medium text-foreground shadow-2xs transition-colors hover:border-primary/50 hover:bg-primary/[0.07] focus-visible:ring-2 focus-visible:ring-primary/40 focus-visible:outline-none sm:min-h-0"
                                    onClick={() => onSelectPrompt(chip)}
                                >
                                    <CornerDownRight
                                        className="size-3 shrink-0 text-primary"
                                        aria-hidden="true"
                                    />
                                    <span>{chip}</span>
                                </button>
                            ))}
                        </div>
                    )}
                </div>
            )}

            {pendingApprovals.length > 0 && (
                <div className="space-y-3">
                    {pendingApprovals.length > 1 && (
                        <div
                            role="status"
                            className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-amber-500/25 bg-amber-500/[0.06] px-3 py-2 text-xs text-muted-foreground"
                        >
                            <span>
                                Review every pending card before Farmwell
                                submits your decisions.
                            </span>
                            <div className="flex flex-wrap items-center gap-2">
                                <Badge
                                    variant="outline"
                                    className="border-amber-500/40 bg-background/80 text-[10.5px] font-medium text-amber-900 dark:text-amber-200"
                                >
                                    {approvalChoices.size} of{' '}
                                    {pendingApprovals.length} selected
                                </Badge>
                                {onApproveAll && (
                                    <Button
                                        type="button"
                                        size="sm"
                                        variant="outline"
                                        className="min-h-9 gap-1 rounded-lg border-emerald-500/40 bg-emerald-500/10 text-xs text-emerald-800 hover:bg-emerald-500/20 sm:min-h-7 dark:text-emerald-200"
                                        disabled={streaming || loadingHistory}
                                        data-testid="assistant-approve-all"
                                        onClick={onApproveAll}
                                    >
                                        <Check
                                            className="size-3"
                                            aria-hidden="true"
                                        />
                                        <span>
                                            {approvalChoices.size > 0
                                                ? 'Approve remaining'
                                                : 'Approve all'}
                                        </span>
                                    </Button>
                                )}
                            </div>
                        </div>
                    )}
                    {pendingApprovals.map((approval) => (
                        <AssistantApprovalCard
                            key={approval.id}
                            approval={approval}
                            workspaceName={
                                isCrossWorkspace ? activeWorkspaceName : null
                            }
                            selected={
                                pendingApprovals.length > 1
                                    ? approvalChoices.get(approval.id)
                                    : undefined
                            }
                            disabled={streaming || loadingHistory}
                            onResolve={onResolveApproval}
                            onClear={onClearApproval}
                        />
                    ))}
                </div>
            )}

            {errorMessage && (
                <Alert variant="destructive">
                    <AlertCircle className="size-4" aria-hidden="true" />
                    <AlertDescription className="flex w-full flex-wrap items-center justify-between gap-2 text-xs">
                        <span className="min-w-0 flex-1">{errorMessage}</span>
                        <div className="flex shrink-0 items-center gap-1.5">
                            {canRetry && onRetry && !streaming && (
                                <Button
                                    type="button"
                                    variant="outline"
                                    size="sm"
                                    data-testid="assistant-retry-button"
                                    className="min-h-9 gap-1 rounded-lg border-destructive/40 bg-background px-2.5 text-xs text-destructive hover:bg-destructive/10 hover:text-destructive sm:min-h-7"
                                    onClick={onRetry}
                                >
                                    <RotateCcw
                                        className="size-3"
                                        aria-hidden="true"
                                    />
                                    <span>Retry</span>
                                </Button>
                            )}
                            {onDismissError && (
                                <Button
                                    type="button"
                                    variant="ghost"
                                    size="icon-sm"
                                    aria-label="Dismiss error"
                                    data-testid="assistant-dismiss-error"
                                    className="size-8 rounded-lg text-destructive/80 hover:bg-destructive/10 hover:text-destructive sm:size-7"
                                    onClick={onDismissError}
                                >
                                    <X
                                        className="size-3.5"
                                        aria-hidden="true"
                                    />
                                </Button>
                            )}
                        </div>
                    </AlertDescription>
                </Alert>
            )}

            <Dialog
                open={Boolean(activeLightbox)}
                onOpenChange={(open) => {
                    if (!open) {
                        setLightboxTarget(null);
                    }
                }}
            >
                {activeLightbox && (
                    <DialogContent
                        data-testid="assistant-image-lightbox"
                        className="max-w-3xl gap-3 p-3 sm:max-w-3xl sm:p-4"
                    >
                        <DialogHeader className="pr-8 text-left">
                            <DialogTitle className="truncate text-sm font-semibold">
                                {activeLightbox.current.name}
                            </DialogTitle>
                            <DialogDescription
                                className={
                                    activeLightbox.images.length > 1
                                        ? 'text-xs text-muted-foreground'
                                        : 'sr-only'
                                }
                            >
                                {activeLightbox.images.length > 1
                                    ? `Image ${activeLightbox.index + 1} of ${activeLightbox.images.length}`
                                    : 'Full-size attachment preview'}
                            </DialogDescription>
                        </DialogHeader>

                        <div className="flex items-center justify-center overflow-hidden rounded-lg bg-muted/30">
                            <img
                                src={activeLightbox.current.url}
                                alt={activeLightbox.current.name}
                                className="max-h-[70dvh] w-full rounded-lg object-contain"
                            />
                        </div>

                        <div className="flex flex-wrap items-center justify-between gap-2">
                            <div className="flex items-center gap-1.5">
                                {activeLightbox.images.length > 1 && (
                                    <>
                                        <Button
                                            type="button"
                                            variant="outline"
                                            size="sm"
                                            aria-label="Previous image"
                                            disabled={
                                                activeLightbox.index === 0
                                            }
                                            onClick={() =>
                                                setLightboxTarget((prev) =>
                                                    prev
                                                        ? {
                                                              ...prev,
                                                              imageIndex:
                                                                  Math.max(
                                                                      0,
                                                                      activeLightbox.index -
                                                                          1,
                                                                  ),
                                                          }
                                                        : null,
                                                )
                                            }
                                            className="h-8 gap-1 px-2.5 text-xs"
                                        >
                                            <ChevronLeft
                                                className="size-3.5"
                                                aria-hidden="true"
                                            />
                                            <span>Previous</span>
                                        </Button>
                                        <Button
                                            type="button"
                                            variant="outline"
                                            size="sm"
                                            aria-label="Next image"
                                            disabled={
                                                activeLightbox.index >=
                                                activeLightbox.images.length - 1
                                            }
                                            onClick={() =>
                                                setLightboxTarget((prev) =>
                                                    prev
                                                        ? {
                                                              ...prev,
                                                              imageIndex:
                                                                  Math.min(
                                                                      activeLightbox
                                                                          .images
                                                                          .length -
                                                                          1,
                                                                      activeLightbox.index +
                                                                          1,
                                                                  ),
                                                          }
                                                        : null,
                                                )
                                            }
                                            className="h-8 gap-1 px-2.5 text-xs"
                                        >
                                            <span>Next</span>
                                            <ChevronRight
                                                className="size-3.5"
                                                aria-hidden="true"
                                            />
                                        </Button>
                                    </>
                                )}
                            </div>
                            <div className="flex items-center gap-2">
                                <Button
                                    asChild
                                    variant="outline"
                                    size="sm"
                                    className="h-8 gap-1.5 px-2.5 text-xs"
                                >
                                    <a
                                        href={activeLightbox.current.url}
                                        target="_blank"
                                        rel="noopener noreferrer"
                                    >
                                        <ExternalLink
                                            className="size-3.5"
                                            aria-hidden="true"
                                        />
                                        <span>Open in new tab</span>
                                    </a>
                                </Button>
                                <Button
                                    asChild
                                    variant="outline"
                                    size="sm"
                                    className="h-8 gap-1.5 px-2.5 text-xs"
                                >
                                    <a
                                        href={activeLightbox.current.url}
                                        download={activeLightbox.current.name}
                                    >
                                        <Download
                                            className="size-3.5"
                                            aria-hidden="true"
                                        />
                                        <span>Download</span>
                                    </a>
                                </Button>
                            </div>
                        </div>
                    </DialogContent>
                )}
            </Dialog>
        </div>
    );
}

export default AssistantMessageList;
