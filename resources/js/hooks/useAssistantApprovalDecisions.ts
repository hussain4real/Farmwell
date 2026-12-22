import { useCallback, useEffect, useState } from 'react';
import type {
    AssistantApprovalDecision,
    PendingApprovalItem,
} from '@/types/assistant';

export function useAssistantApprovalDecisions(pending: PendingApprovalItem[]) {
    const [choices, setChoices] = useState<
        Map<string, AssistantApprovalDecision>
    >(() => new Map());

    useEffect(() => {
        setChoices(new Map());
    }, [pending]);

    const select = useCallback(
        (
            id: string,
            decision: AssistantApprovalDecision,
        ): Record<string, AssistantApprovalDecision> | null => {
            if (!pending.some((approval) => approval.id === id)) {
                return null;
            }

            const next = new Map(choices);
            next.set(id, decision);
            setChoices(next);

            return next.size === pending.length
                ? Object.fromEntries(next)
                : null;
        },
        [choices, pending],
    );

    return { choices, select };
}
