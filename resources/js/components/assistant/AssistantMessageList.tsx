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
    Volume2,
    XCircle,
} from 'lucide-react';
import { Alert, AlertDescription } from '@/components/ui/alert';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import type {
    AssistantApprovalDecision,
    AssistantMessage,
    AssistantWorkspaceOption,
    PendingApprovalItem,
} from '@/hooks/useFarmwellAssistant';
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
    copiedMessageId: string | null;
    activeWorkspaceName?: string | null;
    isCrossWorkspace?: boolean;
    availableWorkspacesCount?: number;
    variant?: 'drawer' | 'page';
    onSelectPrompt: (prompt: string) => void;
    onCopyMessage: (id: string, text: string) => void;
    onResolveApproval: (
        id: string,
        decision: AssistantApprovalDecision,
    ) => void;
    onClearApproval: (id: string) => void;
    onSelectClarificationWorkspace: (
        workspace: AssistantWorkspaceOption,
        originalPrompt: string,
    ) => void;
    onSwitchWorkspace: (workspace: AssistantWorkspaceOption) => void;
};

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
    copiedMessageId,
    activeWorkspaceName = null,
    isCrossWorkspace = false,
    availableWorkspacesCount = 1,
    variant = 'drawer',
    onSelectPrompt,
    onCopyMessage,
    onResolveApproval,
    onClearApproval,
    onSelectClarificationWorkspace,
    onSwitchWorkspace,
}: AssistantMessageListProps) {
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

    return (
        <div className="space-y-5">
            {loadingHistory && messages.length === 0 ? (
                <div className="space-y-3">
                    <div className="h-12 w-3/4 animate-pulse rounded-xl bg-muted" />
                    <div className="ml-auto h-10 w-2/3 animate-pulse rounded-xl bg-muted" />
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
                                <Sparkles className="size-3.5 text-primary" />
                                <span>Workspace Copilot</span>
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
                                        className="group h-auto items-start justify-between gap-2 rounded-xl border-border/80 bg-card/70 px-3.5 py-2.5 text-left text-xs font-medium whitespace-normal transition-colors hover:border-primary/40 hover:bg-primary/[0.06]"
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

            {messages.map((message, messageIndex) => (
                <div
                    key={message.id}
                    className={cn(
                        'flex flex-col gap-2',
                        message.role === 'user' ? 'items-end' : 'items-start',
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
                                                att.kind === 'image' &&
                                                att.url
                                            ) {
                                                return (
                                                    <a
                                                        key={key}
                                                        href={att.url}
                                                        target="_blank"
                                                        rel="noopener noreferrer"
                                                        className="group overflow-hidden rounded-xl border border-border/80 bg-card shadow-xs transition hover:border-primary/50"
                                                        title={att.name}
                                                    >
                                                        <img
                                                            src={att.url}
                                                            alt={att.name}
                                                            className="h-24 w-24 object-cover transition group-hover:scale-[1.03]"
                                                        />
                                                    </a>
                                                );
                                            }

                                            if (
                                                att.kind === 'audio' &&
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
                                                                {att.name}
                                                            </span>
                                                        </div>
                                                        <audio
                                                            controls
                                                            preload="metadata"
                                                            src={att.url}
                                                            className="h-8 w-56 max-w-full"
                                                        />
                                                    </div>
                                                );
                                            }

                                            if (att.url) {
                                                return (
                                                    <a
                                                        key={key}
                                                        href={att.url}
                                                        target="_blank"
                                                        rel="noopener noreferrer"
                                                        className="inline-flex max-w-56 items-center gap-1.5 rounded-xl border border-border/80 bg-card px-2.5 py-1.5 text-xs font-medium text-foreground shadow-xs transition hover:border-primary/50"
                                                        title={att.name}
                                                    >
                                                        <FileText className="size-3.5 shrink-0 text-primary" />
                                                        <span className="truncate">
                                                            {att.name}
                                                        </span>
                                                    </a>
                                                );
                                            }

                                            return (
                                                <span
                                                    key={key}
                                                    className="inline-flex max-w-56 items-center gap-1.5 rounded-xl border border-border/80 bg-card px-2.5 py-1.5 text-xs font-medium text-foreground shadow-xs"
                                                >
                                                    <FileText className="size-3.5 shrink-0 text-primary" />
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

                            {message.reaction && (
                                <span
                                    data-testid="assistant-user-reaction"
                                    className="-mt-1.5 mr-1 inline-flex items-center rounded-full border border-border/80 bg-card px-2 py-0.5 text-xs leading-none shadow-xs"
                                    aria-label={`Assistant reacted with ${message.reaction}`}
                                >
                                    {message.reaction}
                                </span>
                            )}
                        </div>
                    ) : (
                        <>
                            <div className="flex w-full max-w-[96%] items-center justify-between gap-2 px-0.5">
                                <div className="flex flex-wrap items-center gap-1.5">
                                    <span className="inline-flex items-center gap-1 text-[11px] font-medium text-muted-foreground">
                                        <Sparkles className="size-3 text-primary" />
                                        <span>Farmwell AI</span>
                                    </span>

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
                                                {message.workspace_name}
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
                                                {message.workspace_name}
                                            </span>
                                        </Badge>
                                    ) : null}

                                    {message.tool_calls.map((call) => (
                                        <Badge
                                            key={call.id || call.name}
                                            variant="outline"
                                            className={cn(
                                                'gap-1 rounded-full border-border/70 bg-muted/40 px-2 py-0 text-[11px] font-normal',
                                                call.answered &&
                                                    !call.denied &&
                                                    call.successful
                                                    ? 'border-emerald-500/30 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300'
                                                    : call.denied ||
                                                        !call.successful
                                                      ? 'border-destructive/30 bg-destructive/10 text-destructive'
                                                      : undefined,
                                            )}
                                        >
                                            {streaming && !call.answered ? (
                                                <Loader2 className="size-2.5 animate-spin" />
                                            ) : call.denied ||
                                              !call.successful ? (
                                                <XCircle className="size-2.5" />
                                            ) : (
                                                <CheckCircle2 className="size-2.5" />
                                            )}
                                            <span>
                                                {formatToolName(call.name)}
                                            </span>
                                        </Badge>
                                    ))}
                                </div>

                                {message.content && !streaming && (
                                    <Button
                                        type="button"
                                        variant="ghost"
                                        size="icon-sm"
                                        className="size-6 rounded-md text-muted-foreground hover:text-foreground"
                                        title={
                                            copiedMessageId === message.id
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
                                        {copiedMessageId === message.id ? (
                                            <Check className="size-3 text-emerald-600 dark:text-emerald-400" />
                                        ) : (
                                            <Copy className="size-3" />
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
                                    />
                                </div>
                            ) : streaming &&
                              !message.input_form &&
                              !message.workspace_action ? (
                                <div className="flex items-center gap-2 rounded-2xl rounded-tl-sm border border-border/70 bg-card/70 px-3.5 py-2.5 text-xs text-muted-foreground">
                                    <Loader2 className="size-3.5 animate-spin text-primary" />
                                    <span>{activeToolLabel(message)}</span>
                                </div>
                            ) : null}

                            {message.workspace_action && (
                                <AssistantWorkspaceCard
                                    action={message.workspace_action}
                                    disabled={streaming}
                                    onSelectWorkspace={
                                        onSelectClarificationWorkspace
                                    }
                                    onSwitchWorkspace={onSwitchWorkspace}
                                />
                            )}

                            {message.input_form && (
                                <AssistantInputCard
                                    key={message.id}
                                    formId={message.id}
                                    form={message.input_form}
                                    workspaceName={
                                        isCrossWorkspace
                                            ? activeWorkspaceName
                                            : null
                                    }
                                    submitted={hasLaterUserMessage(
                                        messageIndex,
                                    )}
                                    disabled={
                                        streaming || pendingApprovals.length > 0
                                    }
                                    onSubmit={onSelectPrompt}
                                />
                            )}
                        </>
                    )}
                </div>
            ))}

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
                                    className="inline-flex items-center gap-1.5 rounded-full border border-border/80 bg-card/90 px-3 py-1.5 text-left text-xs font-medium text-foreground shadow-2xs transition-colors hover:border-primary/50 hover:bg-primary/[0.07] focus-visible:ring-2 focus-visible:ring-primary/40 focus-visible:outline-none"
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
                            <Badge
                                variant="outline"
                                className="border-amber-500/40 bg-background/80 text-[10.5px] font-medium text-amber-900 dark:text-amber-200"
                            >
                                {approvalChoices.size} of{' '}
                                {pendingApprovals.length} selected
                            </Badge>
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
                    <AlertCircle className="size-4" />
                    <AlertDescription className="text-xs">
                        {errorMessage}
                    </AlertDescription>
                </Alert>
            )}
        </div>
    );
}

export default AssistantMessageList;
