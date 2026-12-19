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
    workspaceName?: string | null;
    disabled?: boolean;
    selected?: AssistantApprovalDecision;
};

const props = withDefaults(defineProps<Props>(), {
    workspaceName: null,
    disabled: false,
});

const emit = defineEmits<{
    resolve: [id: string, decision: AssistantApprovalDecision];
    clear: [id: string];
}>();

const TOOL_LABELS: Record<string, string> = {
    RecordExpenseTool: 'Record Expense',
    CorrectExpenseTool: 'Correct Expense',
    CreateFundingPhaseTool: 'Create Funding Phase',
    UpdateFundingRequestTool: 'Update Funding Request',
    RecordFundingReleaseTool: 'Record Funding Release',
    UpdateAgreementFundingTool: 'Update Agreement Funding',
    RecordDailyLogTool: 'Record Daily Log',
    RecordFarmActivityTool: 'Record Farm Activity',
    DecideApprovalRequestTool: 'Decide Approval Request',
    DecideWorkspaceApprovalTool: 'Decide Workspace Approval',
    ReplyToClarificationTool: 'Reply to Clarification',
    SendWhatsappReportPdfTool: 'Send WhatsApp Report PDF',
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

const selectionBadgeClasses = {
    approve:
        'border-emerald-500/40 bg-emerald-500/12 text-emerald-800 dark:text-emerald-200',
    edit: 'border-primary/40 bg-primary/12 text-primary',
    reject: 'border-destructive/40 bg-destructive/12 text-destructive',
};

function formatDisplayScalar(value: unknown): string {
    if (typeof value === 'boolean') {
        return value ? 'Yes' : 'No';
    }

    const str = String(value);

    if (/^[a-z0-9]+(?:_[a-z0-9]+)+$/.test(str)) {
        const spaced = str.replace(/_/g, ' ');

        return spaced.charAt(0).toUpperCase() + spaced.slice(1);
    }

    return str;
}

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
                        : formatDisplayScalar(value);

        return {
            ...field,
            display,
            options,
            currency,
            isBoolean: typeof value === 'boolean',
            isLong: display.length > 60,
        };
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
        class="overflow-hidden rounded-2xl border border-amber-500/35 bg-card text-sm shadow-sm dark:border-amber-700/60"
        data-testid="assistant-approval-card"
    >
        <div
            class="flex flex-wrap items-center justify-between gap-2 border-b border-amber-500/20 bg-amber-500/[0.08] px-3.5 py-2.5 dark:border-amber-800/50 dark:bg-amber-500/[0.12]"
        >
            <div
                class="flex min-w-0 items-center gap-2 font-semibold text-amber-950 dark:text-amber-100"
            >
                <ShieldAlert
                    class="size-4 shrink-0 text-amber-600 dark:text-amber-400"
                />
                <span class="truncate">{{ toolTitle }}</span>
            </div>
            <div class="flex flex-wrap items-center gap-1.5">
                <Badge
                    v-if="workspaceName"
                    variant="outline"
                    class="border-border/80 bg-background/85 text-[10.5px] font-medium text-foreground"
                >
                    {{ workspaceName }}
                </Badge>
                <Badge
                    variant="outline"
                    class="text-[11px]"
                    :class="
                        selected
                            ? selectionBadgeClasses[selected.action]
                            : 'border-amber-500/40 bg-amber-100/80 text-amber-900 dark:border-amber-700 dark:bg-amber-900/50 dark:text-amber-200'
                    "
                >
                    {{
                        selected
                            ? selectionLabels[selected.action]
                            : 'Approval required'
                    }}
                </Badge>
            </div>
        </div>

        <div class="p-3.5">
            <p
                v-if="approval.reason"
                class="text-xs leading-relaxed text-foreground/85"
            >
                {{ approval.reason }}
            </p>

            <dl
                v-if="!editing && argumentEntries.length > 0"
                class="mt-3 divide-y divide-border/60 rounded-xl border border-border/75 bg-muted/25 text-xs dark:bg-muted/15"
            >
                <div
                    v-for="entry in argumentEntries"
                    :key="entry.path"
                    class="px-3 py-2"
                    :class="
                        entry.isLong
                            ? 'flex flex-col gap-0.5'
                            : 'grid grid-cols-1 gap-1 sm:grid-cols-[minmax(0,38%)_minmax(0,62%)] sm:items-start sm:gap-3'
                    "
                >
                    <dt
                        class="wrap-break-word text-muted-foreground capitalize"
                    >
                        {{ entry.label }}
                    </dt>
                    <dd
                        class="min-w-0 font-medium wrap-break-word tabular-nums"
                        :class="[
                            entry.isLong ? 'text-left' : 'sm:text-right',
                            entry.currency
                                ? 'font-semibold text-foreground'
                                : 'text-foreground/95',
                        ]"
                    >
                        {{ entry.display }}
                    </dd>
                </div>
            </dl>

            <div
                v-else-if="editing"
                class="mt-3 space-y-2.5 rounded-xl border border-border/75 bg-muted/20 p-3"
            >
                <div
                    v-for="entry in argumentEntries"
                    :key="entry.path"
                    class="space-y-1"
                >
                    <Label
                        :for="
                            entry.options?.length ||
                            entry.isBoolean ||
                            !entry.reference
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
                        class="h-9 w-full rounded-lg border border-input bg-background px-2.5 text-xs focus-visible:ring-2 focus-visible:ring-ring/40 focus-visible:outline-none"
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
                    <select
                        v-else-if="entry.isBoolean"
                        :id="`approval-${approval.id}-${entry.path}`"
                        v-model="draftValues[entry.path]"
                        class="h-9 w-full rounded-lg border border-input bg-background px-2.5 text-xs focus-visible:ring-2 focus-visible:ring-ring/40 focus-visible:outline-none"
                        :disabled="disabled"
                    >
                        <option value="true">Yes</option>
                        <option value="false">No</option>
                    </select>
                    <Input
                        v-else-if="!entry.reference"
                        :id="`approval-${approval.id}-${entry.path}`"
                        v-model="draftValues[entry.path]"
                        class="h-9 rounded-lg text-xs"
                        :disabled="disabled"
                    />
                    <p v-else class="text-xs text-foreground">
                        {{ entry.display }}
                    </p>
                </div>
            </div>

            <Button
                v-if="selected"
                type="button"
                variant="outline"
                size="sm"
                class="mt-3 h-8 rounded-lg text-xs"
                :disabled="disabled"
                @click="emit('clear', approval.id)"
            >
                Change choice
            </Button>

            <div v-else class="mt-3.5 flex flex-wrap items-center gap-2">
                <Button
                    v-if="!editing"
                    type="button"
                    size="sm"
                    class="h-8 gap-1.5 rounded-lg"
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
                    class="h-8 gap-1.5 rounded-lg"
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
                    class="h-8 gap-1.5 rounded-lg border-destructive/40 bg-destructive/5 text-destructive hover:bg-destructive/15 hover:text-destructive"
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
                    class="ml-auto h-8 gap-1.5 rounded-lg text-muted-foreground hover:text-foreground"
                    :disabled="disabled"
                    @click="editing = !editing"
                >
                    <Pencil class="size-3.5" />
                    <span>{{ editing ? 'Back' : 'Edit' }}</span>
                </Button>
            </div>
        </div>
    </div>
</template>
