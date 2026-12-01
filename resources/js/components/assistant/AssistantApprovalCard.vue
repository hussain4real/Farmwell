<script setup lang="ts">
import { Check, Pencil, ShieldAlert, X } from 'lucide-vue-next';
import { computed, ref, watch } from 'vue';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { formatCurrency } from '@/lib/currency';

type NamedOption = { id: number | string; name: string };
type ArgumentField = {
    path: string;
    label: string;
    value: unknown;
    reference: boolean;
};

export type PendingApprovalItem = {
    id: string;
    tool: string;
    arguments: Record<string, unknown>;
    reason?: string | null;
    fieldOptions?: Record<string, NamedOption[] | undefined>;
    amountCurrency?: string | null;
};

export type AssistantApprovalDecision =
    | { action: 'approve' }
    | { action: 'edit'; arguments: Record<string, unknown> }
    | { action: 'reject'; reason: string };

type Props = {
    approval: PendingApprovalItem;
    disabled?: boolean;
    selected?: AssistantApprovalDecision;
};

const props = withDefaults(defineProps<Props>(), {
    disabled: false,
});

const emit = defineEmits<{
    resolve: [id: string, decision: AssistantApprovalDecision];
    clear: [id: string];
}>();

const TOOL_LABELS: Record<string, string> = {
    RecordExpenseTool: 'Record Expense',
    CreateFundingPhaseTool: 'Create Funding Phase',
    RecordFundingReleaseTool: 'Record Funding Release',
    UpdateAgreementFundingTool: 'Update Agreement Funding',
    RecordDailyLogTool: 'Record Daily Log',
    RecordFarmActivityTool: 'Record Farm Activity',
    DecideApprovalRequestTool: 'Decide Approval Request',
};

const REFERENCE_LABELS: Record<string, string> = {
    id: 'Record',
    assigned_to_id: 'Assignee',
    budget_id: 'Budget',
    budget_line_id: 'Budget line',
    expense_category_id: 'Expense category',
    farm_id: 'Farm',
    invitation_code: 'Invitation',
    source_unit_id: 'Source production unit',
    target_unit_id: 'Target production unit',
    target_cycle_id: 'Target production cycle',
    whatsapp_intake_id: 'WhatsApp intake',
};

const editing = ref(false);
const draftValues = ref<Record<string, string>>({});

function isReference(key: string): boolean {
    return /(?:^id$|_ids?$|^invitation_code$)/.test(key);
}

function isObject(value: unknown): value is Record<string, unknown> {
    return value !== null && typeof value === 'object' && !Array.isArray(value);
}

function hasReferences(value: unknown): boolean {
    return (
        (isObject(value) || Array.isArray(value)) &&
        Object.entries(value).some(
            ([key, child]) =>
                key === 'review_token' ||
                isReference(key) ||
                hasReferences(child),
        )
    );
}

function argumentFields(
    values: Record<string, unknown> | unknown[],
    parentPath = '',
    parentLabel = '',
    referenceList = false,
): ArgumentField[] {
    return Object.entries(values).flatMap(([key, value]) => {
        if (key === 'review_token') {
            return [];
        }

        const path = parentPath ? parentPath + '.' + key : key;
        const reference = referenceList || isReference(key);
        const fieldLabel =
            key === 'id' && path.startsWith('commodities.')
                ? 'Commodity'
                : (REFERENCE_LABELS[key] ??
                  key.replace(/_ids?$/, '').replace(/_/g, ' '));
        const label = Array.isArray(values)
            ? parentLabel + ' ' + (Number(key) + 1)
            : [parentLabel, fieldLabel].filter(Boolean).join(' · ');

        if (
            (reference || hasReferences(value)) &&
            (isObject(value) || Array.isArray(value)) &&
            Object.keys(value).length > 0
        ) {
            return argumentFields(value, path, label, reference);
        }

        return [{ path, label, value, reference }];
    });
}

function referenceOptions(field: ArgumentField): NamedOption[] | undefined {
    if (field.reference && !Array.isArray(field.value)) {
        return props.approval.fieldOptions?.[field.path] ?? [];
    }
}

function resetDrafts(args: Record<string, unknown>): void {
    const next: Record<string, string> = {};

    for (const field of argumentFields(args)) {
        const { path, value } = field;
        const options = referenceOptions(field);

        if (options) {
            next[path] = options.some(
                (option) => String(option.id) === String(value),
            )
                ? String(value)
                : '';
        } else if (value === null || value === undefined) {
            next[path] = '';
        } else if (typeof value === 'object') {
            next[path] = JSON.stringify(value);
        } else {
            next[path] = String(value);
        }
    }

    draftValues.value = next;
}

watch(
    () => props.approval,
    (next) => {
        editing.value = false;
        resetDrafts(next.arguments ?? {});
    },
    { immediate: true, deep: true },
);

const toolTitle = computed(() => {
    if (TOOL_LABELS[props.approval.tool]) {
        return TOOL_LABELS[props.approval.tool];
    }

    return props.approval.tool
        .replace(/Tool$/, '')
        .replace(/([a-z])([A-Z])/g, '$1 $2')
        .trim();
});

const selectionLabels = {
    approve: 'Selected to approve',
    edit: 'Selected to approve with edits',
    reject: 'Selected to decline',
};

const argumentEntries = computed(() =>
    argumentFields(
        props.selected?.action === 'edit'
            ? props.selected.arguments
            : props.approval.arguments,
    ).map((field) => {
        const { path, value, reference } = field;
        const options = referenceOptions(field);
        const currency =
            path === 'amount' ? props.approval.amountCurrency : null;
        const display =
            value === null || value === undefined || value === ''
                ? '—'
                : options
                  ? (options.find(
                        (option) => String(option.id) === String(value),
                    )?.name ?? 'Unavailable')
                  : reference
                    ? 'None'
                    : currency
                      ? formatCurrency(String(value), currency)
                      : typeof value === 'object'
                        ? JSON.stringify(value)
                        : String(value);

        return { ...field, display, options, currency };
    }),
);

const hasUnresolvedReference = computed(() =>
    argumentEntries.value.some(
        (entry) =>
            entry.options &&
            entry.value !== null &&
            entry.value !== undefined &&
            entry.value !== '' &&
            !draftValues.value[entry.path],
    ),
);

function editedValue(field: ArgumentField): unknown {
    const previous = field.value;
    const raw = draftValues.value[field.path] ?? '';
    const trimmed = raw.trim();
    const options = referenceOptions(field);

    if (options) {
        return (
            options.find((option) => String(option.id) === raw)?.id ?? previous
        );
    }

    if (field.reference) {
        return previous;
    }

    if (typeof previous === 'number') {
        const numeric = Number(trimmed);

        return trimmed !== '' && Number.isFinite(numeric) ? numeric : previous;
    }

    if (typeof previous === 'boolean') {
        return trimmed.toLowerCase() === 'true' || trimmed === '1';
    }

    if (previous === null && trimmed === '') {
        return null;
    }

    if (typeof previous === 'object' && previous !== null) {
        try {
            return JSON.parse(raw);
        } catch {
            return previous;
        }
    }

    return raw;
}

function coerceEditedArguments(): Record<string, unknown> {
    const original = props.approval.arguments;
    const edits = new Map(
        argumentFields(original).map((field) => [
            field.path,
            editedValue(field),
        ]),
    );

    function applyEdits(value: unknown, path: string): unknown {
        if (edits.has(path)) {
            return edits.get(path);
        }

        if (Array.isArray(value)) {
            return value.map((item, index) =>
                applyEdits(item, path + '.' + index),
            );
        }

        if (isObject(value)) {
            return Object.fromEntries(
                Object.entries(value).map(([key, child]) => [
                    key,
                    applyEdits(child, path + '.' + key),
                ]),
            );
        }

        return value;
    }

    return Object.fromEntries(
        Object.entries(original).map(([key, value]) => [
            key,
            applyEdits(value, key),
        ]),
    );
}

function submitApprove(): void {
    emit('resolve', props.approval.id, { action: 'approve' });
}

function submitEdit(): void {
    emit('resolve', props.approval.id, {
        action: 'edit',
        arguments: coerceEditedArguments(),
    });
    editing.value = false;
}

function submitReject(): void {
    emit('resolve', props.approval.id, {
        action: 'reject',
        reason: 'Declined by user.',
    });
}
</script>

<template>
    <div
        class="rounded-xl border border-amber-300/80 bg-amber-50/70 p-3.5 text-sm shadow-xs dark:border-amber-800/80 dark:bg-amber-950/30"
        data-testid="assistant-approval-card"
    >
        <div class="flex items-start justify-between gap-2">
            <div
                class="flex items-center gap-2 font-medium text-amber-950 dark:text-amber-100"
            >
                <ShieldAlert
                    class="size-4 shrink-0 text-amber-600 dark:text-amber-400"
                />
                <span>{{ toolTitle }}</span>
            </div>
            <Badge
                variant="outline"
                class="border-amber-400/70 bg-amber-100/70 text-[11px] text-amber-900 dark:border-amber-700 dark:bg-amber-900/40 dark:text-amber-200"
            >
                {{
                    selected
                        ? selectionLabels[selected.action]
                        : 'Approval required'
                }}
            </Badge>
        </div>

        <p
            v-if="approval.reason"
            class="mt-2 text-xs leading-relaxed text-amber-900/90 dark:text-amber-100/90"
        >
            {{ approval.reason }}
        </p>

        <dl
            v-if="!editing && argumentEntries.length > 0"
            class="mt-2.5 grid grid-cols-1 gap-1.5 rounded-lg border border-amber-200/70 bg-background/80 p-2.5 text-xs dark:border-amber-900/70"
        >
            <div
                v-for="entry in argumentEntries"
                :key="entry.path"
                class="flex items-start justify-between gap-3"
            >
                <dt
                    class="max-w-[45%] shrink-0 wrap-break-word text-muted-foreground capitalize"
                >
                    {{ entry.label }}
                </dt>
                <dd
                    class="max-w-[65%] min-w-0 text-right font-medium wrap-break-word text-foreground tabular-nums"
                >
                    {{ entry.display }}
                </dd>
            </div>
        </dl>

        <div
            v-else-if="editing"
            class="mt-2.5 space-y-2 rounded-lg border border-amber-200/70 bg-background p-2.5 dark:border-amber-900/70"
        >
            <div
                v-for="entry in argumentEntries"
                :key="entry.path"
                class="space-y-1"
            >
                <Label
                    :for="
                        entry.options?.length || !entry.reference
                            ? `approval-${approval.id}-${entry.path}`
                            : undefined
                    "
                    class="text-xs text-muted-foreground capitalize"
                >
                    {{ entry.label
                    }}{{ entry.currency ? ` (${entry.currency})` : '' }}
                </Label>
                <select
                    v-if="entry.options?.length"
                    :id="`approval-${approval.id}-${entry.path}`"
                    v-model="draftValues[entry.path]"
                    class="h-9 w-full rounded-md border bg-background px-2 text-xs"
                    :disabled="disabled"
                >
                    <option value="" disabled>
                        Select {{ entry.label.toLowerCase() }}
                    </option>
                    <option
                        v-for="option in entry.options"
                        :key="option.id"
                        :value="String(option.id)"
                    >
                        {{ option.name }}
                    </option>
                </select>
                <Input
                    v-else-if="!entry.reference"
                    :id="`approval-${approval.id}-${entry.path}`"
                    v-model="draftValues[entry.path]"
                    class="h-8 text-xs"
                    :disabled="disabled"
                />
                <p v-else class="text-xs">{{ entry.display }}</p>
            </div>
        </div>

        <Button
            v-if="selected"
            type="button"
            variant="outline"
            size="sm"
            class="mt-3 min-h-12"
            :disabled="disabled"
            @click="emit('clear', approval.id)"
        >
            Change choice
        </Button>

        <div v-else class="mt-3 flex flex-wrap items-center gap-2">
            <Button
                v-if="!editing"
                type="button"
                size="sm"
                class="h-8 gap-1.5"
                :disabled="disabled"
                @click="submitApprove"
            >
                <Check class="size-3.5" />
                <span>Approve</span>
            </Button>
            <Button
                v-else
                type="button"
                size="sm"
                class="h-8 gap-1.5"
                :disabled="disabled || hasUnresolvedReference"
                @click="submitEdit"
            >
                <Check class="size-3.5" />
                <span>Save &amp; Approve</span>
            </Button>

            <Button
                type="button"
                variant="outline"
                size="sm"
                class="h-8 gap-1.5 border-destructive/40 bg-destructive/5 text-destructive hover:bg-destructive/15 hover:text-destructive"
                :disabled="disabled"
                @click="submitReject"
            >
                <X class="size-3.5" />
                <span>Decline</span>
            </Button>

            <Button
                type="button"
                variant="ghost"
                size="sm"
                class="ml-auto h-8 gap-1.5 text-muted-foreground"
                :disabled="disabled"
                @click="editing = !editing"
            >
                <Pencil class="size-3.5" />
                <span>{{ editing ? 'Back' : 'Edit' }}</span>
            </Button>
        </div>
    </div>
</template>
