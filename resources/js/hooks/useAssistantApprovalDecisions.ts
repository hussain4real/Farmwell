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

    const clear = useCallback(
        (id: string): void => {
            const base =
                state.pending === pending ? state.choices : EMPTY_CHOICES;

            if (!base.has(id)) {
                return;
            }

            const next = new Map(base);
            next.delete(id);
            setState({ pending, choices: next });
        },
        [state, pending],
    );

    const approveAll = useCallback((): Record<
        string,
        AssistantApprovalDecision
    > | null => {
        if (pending.length === 0) {
            return null;
        }

        const base =
            state.pending === pending
                ? state.choices
                : new Map<string, AssistantApprovalDecision>();
        const next = new Map(base);

        for (const approval of pending) {
            if (!next.has(approval.id)) {
                next.set(approval.id, { action: 'approve' });
            }
        }

        setState({ pending, choices: next });

        return Object.fromEntries(next);
    }, [state, pending]);

    return { choices, select, clear, approveAll };
}
