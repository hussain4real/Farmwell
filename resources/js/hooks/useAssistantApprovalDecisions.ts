import { useCallback, useMemo, useState } from 'react';
import type {
    AssistantApprovalDecision,
    PendingApprovalItem,
} from '@/types/assistant';

const EMPTY_CHOICES = new Map<string, AssistantApprovalDecision>();

export function useAssistantApprovalDecisions(pending: PendingApprovalItem[]) {
    const [state, setState] = useState<{
        pending: PendingApprovalItem[];
        choices: Map<string, AssistantApprovalDecision>;
    }>(() => ({ pending, choices: new Map() }));

    const choices = useMemo(
        () => (state.pending === pending ? state.choices : EMPTY_CHOICES),
        [state, pending],
    );

    const select = useCallback(
        (
            id: string,
            decision: AssistantApprovalDecision,
        ): Record<string, AssistantApprovalDecision> | null => {
            if (!pending.some((approval) => approval.id === id)) {
                return null;
            }

            const base =
                state.pending === pending
                    ? state.choices
                    : new Map<string, AssistantApprovalDecision>();
            const next = new Map(base);
            next.set(id, decision);
            setState({ pending, choices: next });

            return next.size === pending.length
                ? Object.fromEntries(next)
                : null;
        },
        [state, pending],
    );

    return { choices, select };
}
