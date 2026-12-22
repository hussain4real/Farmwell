import { ArrowRight, Compass, Lock, Sprout } from 'lucide-react';
import { Badge } from '@/components/ui/badge';
import type {
    AssistantWorkspaceAction,
    AssistantWorkspaceOption,
} from '@/hooks/useFarmwellAssistant';
import { cn } from '@/lib/utils';

export type AssistantWorkspaceCardProps = {
    action: AssistantWorkspaceAction;
    disabled?: boolean;
    onSelectWorkspace: (
        workspace: AssistantWorkspaceOption,
        originalPrompt: string,
    ) => void;
    onSwitchWorkspace: (workspace: AssistantWorkspaceOption) => void;
};

function formatRole(role: string | null | undefined): string {
    if (!role) {
        return '';
    }

    return role
        .replace(/_/g, ' ')
        .replace(/\b\w/g, (char) => char.toUpperCase());
}

export function AssistantWorkspaceCard({
    action,
    disabled = false,
    onSelectWorkspace,
    onSwitchWorkspace,
}: AssistantWorkspaceCardProps) {
    const isHighlighted =
        action.type === 'clarification' || action.type === 'all_workspaces';
    const otherAvailableWorkspaces =
        action.type === 'clarification'
            ? []
            : action.available_workspaces.filter(
                  (workspace) =>
                      workspace.slug !== action.active_workspace.slug,
              );

    return (
        <div
            className={cn(
                'w-full max-w-[96%] overflow-hidden rounded-2xl border bg-card shadow-xs',
                isHighlighted ? 'border-primary/30' : 'border-border/85',
            )}
            data-testid="assistant-workspace-card"
        >
            <div
                className={cn(
                    'flex items-center justify-between gap-2 border-b px-3.5 py-2.5',
                    isHighlighted
                        ? 'border-primary/20 bg-primary/[0.06] dark:bg-primary/[0.12]'
                        : 'border-border/70 bg-muted/45 dark:bg-muted/25',
                )}
            >
                <div className="flex min-w-0 items-center gap-2 text-xs font-semibold">
                    {action.type === 'clarification' ? (
                        <Compass
                            className="size-3.5 shrink-0 text-primary"
                            aria-hidden="true"
                        />
                    ) : action.type === 'all_workspaces' ? (
                        <Sprout
                            className="size-3.5 shrink-0 text-primary"
                            aria-hidden="true"
                        />
                    ) : (
                        <Lock
                            className="size-3.5 shrink-0 text-muted-foreground"
                            aria-hidden="true"
                        />
                    )}
                    <span className="truncate text-foreground">
                        {action.type === 'clarification'
                            ? 'Choose workspace'
                            : action.type === 'all_workspaces'
                              ? 'All authorized workspaces'
                              : action.type === 'plan_restricted'
                                ? 'Assistant unavailable'
                                : 'Workspace access'}
                    </span>
                </div>
                <Badge
                    variant="outline"
                    className={cn(
                        'shrink-0 text-[10.5px]',
                        isHighlighted
                            ? 'border-primary/30 bg-primary/10 text-primary'
                            : 'border-border bg-background/80 text-muted-foreground',
                    )}
                >
                    {action.type === 'clarification'
                        ? `${action.candidates.length} matches`
                        : action.type === 'all_workspaces'
                          ? `${action.available_workspaces.length} workspaces`
                          : action.type === 'plan_restricted'
                            ? 'Plan restricted'
                            : 'Not found'}
                </Badge>
            </div>

            {action.type === 'clarification' ? (
                <div className="divide-y divide-border/60 p-1.5">
                    {action.candidates.map((candidate) => (
                        <button
                            key={candidate.id}
                            type="button"
                            className="group flex w-full items-center justify-between gap-3 rounded-xl px-3 py-2.5 text-left transition-colors hover:bg-primary/[0.06] focus-visible:ring-2 focus-visible:ring-primary/40 focus-visible:outline-none disabled:cursor-not-allowed disabled:opacity-50"
                            disabled={disabled}
                            onClick={() =>
                                onSelectWorkspace(
                                    candidate,
                                    action.original_prompt,
                                )
                            }
                        >
                            <div className="min-w-0 flex-1">
                                <div className="flex flex-wrap items-center gap-1.5">
                                    <span className="text-xs font-semibold text-foreground">
                                        {candidate.name}
                                    </span>
                                    {candidate.role && (
                                        <Badge
                                            variant="outline"
                                            className="border-border/70 bg-muted/40 px-1.5 py-0 text-[10px] font-normal text-muted-foreground"
                                        >
                                            {formatRole(candidate.role)}
                                        </Badge>
                                    )}
                                </div>
                                {candidate.farms &&
                                    candidate.farms.length > 0 && (
                                        <p className="mt-0.5 flex items-center gap-1 truncate text-[11px] text-muted-foreground">
                                            <Sprout
                                                className="size-3 shrink-0 text-primary/70"
                                                aria-hidden="true"
                                            />
                                            <span className="truncate">
                                                {candidate.farms.join(' · ')}
                                            </span>
                                        </p>
                                    )}
                            </div>
                            <ArrowRight
                                className="size-3.5 shrink-0 text-muted-foreground transition-transform group-hover:translate-x-0.5 group-hover:text-primary"
                                aria-hidden="true"
                            />
                        </button>
                    ))}
                </div>
            ) : (
                <div className="space-y-2.5 px-3.5 py-3 text-xs">
                    <p className="text-muted-foreground">
                        Active workspace:{' '}
                        <span className="font-medium text-foreground">
                            {action.active_workspace.name}
                        </span>
                    </p>

                    {otherAvailableWorkspaces.length > 0 && (
                        <div className="space-y-1.5">
                            <p className="text-[10.5px] font-medium tracking-wide text-muted-foreground uppercase">
                                Switch to another workspace
                            </p>
                            <div className="flex flex-wrap gap-1.5">
                                {otherAvailableWorkspaces.map((workspace) => (
                                    <button
                                        key={workspace.id}
                                        type="button"
                                        className="inline-flex items-center gap-1.5 rounded-full border border-border/80 bg-background px-2.5 py-1 text-[11px] font-medium text-foreground transition-colors hover:border-primary/40 hover:bg-primary/[0.06] focus-visible:ring-2 focus-visible:ring-primary/40 focus-visible:outline-none disabled:cursor-not-allowed disabled:opacity-50"
                                        disabled={disabled}
                                        onClick={() =>
                                            onSwitchWorkspace(workspace)
                                        }
                                    >
                                        <Sprout
                                            className="size-3 shrink-0 text-primary/80"
                                            aria-hidden="true"
                                        />
                                        <span>{workspace.name}</span>
                                    </button>
                                ))}
                            </div>
                        </div>
                    )}
                </div>
            )}
        </div>
    );
}

export default AssistantWorkspaceCard;
