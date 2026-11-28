import { reactive, watch } from 'vue';
import type { Ref } from 'vue';
import type {
    AssistantApprovalDecision,
    PendingApprovalItem,
} from '@/components/assistant/AssistantApprovalCard.vue';

export function useAssistantApprovalDecisions(
    pending: Ref<PendingApprovalItem[]>,
) {
    const choices = reactive(new Map<string, AssistantApprovalDecision>());

    watch(pending, () => choices.clear(), { flush: 'sync' });

    function select(
        id: string,
        decision: AssistantApprovalDecision,
    ): Record<string, AssistantApprovalDecision> | null {
        if (!pending.value.some((approval) => approval.id === id)) {
            return null;
        }

        choices.set(id, decision);

        return choices.size === pending.value.length
            ? Object.fromEntries(choices)
            : null;
    }

    return { choices, select };
}
