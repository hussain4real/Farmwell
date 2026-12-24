import {
    AlertCircle,
    Check,
    ChevronDown,
    Pencil,
    ShieldAlert,
    X,
} from 'lucide-react';
import { useMemo, useRef, useState } from 'react';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import {
    formatAssistantToolLabel,
    isDateField,
    isNumericField,
    validateApprovalEditField,
} from '@/lib/assistantUi';
import { formatCurrency } from '@/lib/currency';
import { cn } from '@/lib/utils';
import type {
    AssistantApprovalDecision,
    NamedOption,
    PendingApprovalItem,
} from '@/types/assistant';

type ArgumentField = {
    path: string;
    label: string;
    value: unknown;
    reference: boolean;
};

export type AssistantApprovalCardProps = {
    approval: PendingApprovalItem;
    workspaceName?: string | null;
    disabled?: boolean;
    selected?: AssistantApprovalDecision;
    onResolve: (id: string, decision: AssistantApprovalDecision) => void;
    onClear: (id: string) => void;
};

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

const selectionLabels: Record<AssistantApprovalDecision['action'], string> = {
    approve: 'Selected to approve',
    edit: 'Selected to approve with edits',
    reject: 'Selected to decline',
};

const selectionBadgeClasses: Record<
    AssistantApprovalDecision['action'],
    string
> = {
    approve:
        'border-emerald-500/40 bg-emerald-500/12 text-emerald-800 dark:text-emerald-200',
    edit: 'border-primary/40 bg-primary/12 text-primary',
    reject: 'border-destructive/40 bg-destructive/12 text-destructive',
};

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

        const path = parentPath ? `${parentPath}.${key}` : key;
        const reference = referenceList || isReference(key);
        const fieldLabel =
            key === 'id' && path.startsWith('commodities.')
                ? 'Commodity'
                : (REFERENCE_LABELS[key] ??
                  key.replace(/_ids?$/, '').replace(/_/g, ' '));
        const label = Array.isArray(values)
            ? `${parentLabel} ${Number(key) + 1}`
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

function referenceOptions(
    approval: PendingApprovalItem,
    field: ArgumentField,
): NamedOption[] | undefined {
    if (field.reference && !Array.isArray(field.value)) {
        return approval.fieldOptions?.[field.path] ?? [];
    }

    return undefined;
}

function buildInitialDrafts(
    approval: PendingApprovalItem,
): Record<string, string> {
    const next: Record<string, string> = {};

    for (const field of argumentFields(approval.arguments ?? {})) {
        const { path, value } = field;
        const options = referenceOptions(approval, field);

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

    return next;
}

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

export function AssistantApprovalCard({
    approval,
    workspaceName = null,
    disabled = false,
    selected,
    onResolve,
    onClear,
}: AssistantApprovalCardProps) {
    const [editing, setEditing] = useState(false);
    const [declining, setDeclining] = useState(false);
    const [declineReason, setDeclineReason] = useState('');
    const [fieldErrors, setFieldErrors] = useState<
        Record<string, string | undefined>
    >({});
    const [draftValues, setDraftValues] = useState<Record<string, string>>(() =>
        buildInitialDrafts(approval),
    );
    const editContainerRef = useRef<HTMLDivElement | null>(null);

    const toolTitle =
        TOOL_LABELS[approval.tool] ?? formatAssistantToolLabel(approval.tool);

    const argumentEntries = useMemo(
        () =>
            argumentFields(
                selected?.action === 'edit'
                    ? selected.arguments
                    : approval.arguments,
            ).map((field) => {
                const { path, value, reference } = field;
                const options = referenceOptions(approval, field);
                const currency =
                    path === 'amount' ? approval.amountCurrency : null;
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
                    isDate: isDateField(path, value),
                    isNumeric: isNumericField(path, value),
                    isLong: display.length > 60,
                };
            }),
        [approval, selected],
    );

    const hasUnresolvedReference = argumentEntries.some(
        (entry) =>
            entry.options &&
            entry.value !== null &&
            entry.value !== undefined &&
            entry.value !== '' &&
            !draftValues[entry.path],
    );

    const editedValue = (field: ArgumentField): unknown => {
        const previous = field.value;
        const raw = draftValues[field.path] ?? '';
        const trimmed = raw.trim();
        const options = referenceOptions(approval, field);

        if (options) {
            return (
                options.find((option) => String(option.id) === raw)?.id ??
                previous
            );
        }

        if (field.reference) {
            return previous;
        }

        if (typeof previous === 'number') {
            const numeric = Number(trimmed.replace(/,/g, ''));

            return trimmed !== '' && Number.isFinite(numeric)
                ? numeric
                : previous;
        }

        if (
            (typeof previous === 'string' ||
                previous === null ||
                previous === undefined) &&
            /(?:^|\.)(?:amount|.*_amount)$/i.test(field.path)
        ) {
            if (trimmed === '') {
                return previous === null ? null : '';
            }

            return trimmed.replace(/,/g, '');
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
    };

    const coerceEditedArguments = (): Record<string, unknown> => {
        const original = approval.arguments;
        const edits = new Map(
            argumentFields(original).map((field) => [
                field.path,
                editedValue(field),
            ]),
        );

        const applyEdits = (value: unknown, path: string): unknown => {
            if (edits.has(path)) {
                return edits.get(path);
            }

            if (Array.isArray(value)) {
                return value.map((item, index) =>
                    applyEdits(item, `${path}.${index}`),
                );
            }

            if (isObject(value)) {
                return Object.fromEntries(
                    Object.entries(value).map(([key, child]) => [
                        key,
                        applyEdits(child, `${path}.${key}`),
                    ]),
                );
            }

            return value;
        };

        return Object.fromEntries(
            Object.entries(original).map(([key, value]) => [
                key,
                applyEdits(value, key),
            ]),
        );
    };

    const handleDraftChange = (
        entry: (typeof argumentEntries)[number],
        next: string,
    ) => {
        setDraftValues((current) => ({
            ...current,
            [entry.path]: next,
        }));

        if (fieldErrors[entry.path]) {
            const nextError = validateApprovalEditField(
                entry,
                next,
                Boolean(entry.options?.length),
            );
            setFieldErrors((current) => ({
                ...current,
                [entry.path]: nextError,
            }));
        }
    };

    const submitApprove = () => {
        setDeclining(false);
        setDeclineReason('');
        onResolve(approval.id, { action: 'approve' });
    };

    const submitEdit = () => {
        const nextErrors: Record<string, string | undefined> = {};
        let firstInvalidPath: string | null = null;

        for (const entry of argumentEntries) {
            const error = validateApprovalEditField(
                entry,
                draftValues[entry.path] ?? '',
                Boolean(entry.options?.length),
            );

            if (error) {
                nextErrors[entry.path] = error;

                if (!firstInvalidPath) {
                    firstInvalidPath = entry.path;
                }
            }
        }

        setFieldErrors(nextErrors);

        if (firstInvalidPath) {
            const fieldId = `approval-${approval.id}-${firstInvalidPath}`;
            const target = editContainerRef.current?.querySelector<HTMLElement>(
                `#${CSS.escape(fieldId)}`,
            );
            target?.focus();

            return;
        }

        onResolve(approval.id, {
            action: 'edit',
            arguments: coerceEditedArguments(),
        });
        setEditing(false);
        setFieldErrors({});
    };

    const submitReject = () => {
        const trimmed = declineReason.trim();
        onResolve(approval.id, {
            action: 'reject',
            reason: trimmed || 'Declined by user.',
        });
        setDeclining(false);
        setDeclineReason('');
    };

    const showDeclineNote =
        selected?.action === 'reject' &&
        selected.reason.trim() !== '' &&
        selected.reason.trim() !== 'Declined by user.';

    return (
        <div
            className="overflow-hidden rounded-2xl border border-amber-500/35 bg-card text-sm shadow-sm dark:border-amber-700/60"
            data-testid="assistant-approval-card"
        >
            <div className="flex flex-wrap items-center justify-between gap-2 border-b border-amber-500/20 bg-amber-500/[0.08] px-3.5 py-2.5 dark:border-amber-800/50 dark:bg-amber-500/[0.12]">
                <div className="flex min-w-0 items-center gap-2 font-semibold text-amber-950 dark:text-amber-100">
                    <ShieldAlert className="size-4 shrink-0 text-amber-600 dark:text-amber-400" />
                    <span className="truncate">{toolTitle}</span>
                </div>
                <div className="flex flex-wrap items-center gap-1.5">
                    {workspaceName && (
                        <Badge
                            variant="outline"
                            className="border-border/80 bg-background/85 text-[10.5px] font-medium text-foreground"
                        >
                            {workspaceName}
                        </Badge>
                    )}
                    <Badge
                        variant="outline"
                        className={cn(
                            'text-[11px]',
                            selected
                                ? selectionBadgeClasses[selected.action]
                                : 'border-amber-500/40 bg-amber-100/80 text-amber-900 dark:border-amber-700 dark:bg-amber-900/50 dark:text-amber-200',
                        )}
                    >
                        {selected
                            ? selectionLabels[selected.action]
                            : 'Approval required'}
                    </Badge>
                </div>
            </div>

            <div className="p-3.5">
                {approval.reason && (
                    <p className="text-xs leading-relaxed text-foreground/85">
                        {approval.reason}
                    </p>
                )}

                {!editing && argumentEntries.length > 0 && (
                    <dl className="mt-3 divide-y divide-border/60 rounded-xl border border-border/75 bg-muted/25 text-xs dark:bg-muted/15">
                        {argumentEntries.map((entry) => (
                            <div
                                key={entry.path}
                                className={cn(
                                    'px-3 py-2',
                                    entry.isLong
                                        ? 'flex flex-col gap-0.5'
                                        : 'grid grid-cols-1 gap-1 sm:grid-cols-[minmax(0,38%)_minmax(0,62%)] sm:items-start sm:gap-3',
                                )}
                            >
                                <dt className="break-words text-muted-foreground capitalize">
                                    {entry.label}
                                </dt>
                                <dd
                                    className={cn(
                                        'min-w-0 font-medium break-words tabular-nums',
                                        entry.isLong
                                            ? 'text-left'
                                            : 'sm:text-right',
                                        entry.currency
                                            ? 'font-semibold text-foreground'
                                            : 'text-foreground/95',
                                    )}
                                >
                                    {entry.display}
                                </dd>
                            </div>
                        ))}
                    </dl>
                )}

                {editing && (
                    <div
                        ref={editContainerRef}
                        className="mt-3 space-y-2.5 rounded-xl border border-border/75 bg-muted/20 p-3"
                    >
                        {argumentEntries.map((entry) => {
                            const fieldId = `approval-${approval.id}-${entry.path}`;
                            const errorId = `${fieldId}-error`;
                            const error = fieldErrors[entry.path];

                            return (
                                <div key={entry.path} className="space-y-1">
                                    <Label
                                        htmlFor={
                                            entry.options?.length ||
                                            entry.isBoolean ||
                                            !entry.reference
                                                ? fieldId
                                                : undefined
                                        }
                                        className="text-xs text-muted-foreground capitalize"
                                    >
                                        {entry.label}
                                        {entry.currency
                                            ? ` (${entry.currency})`
                                            : ''}
                                    </Label>
                                    {entry.options?.length ? (
                                        <div className="relative">
                                            <select
                                                id={fieldId}
                                                value={
                                                    draftValues[entry.path] ??
                                                    ''
                                                }
                                                aria-invalid={
                                                    error ? true : false
                                                }
                                                aria-describedby={
                                                    error ? errorId : undefined
                                                }
                                                onChange={(event) =>
                                                    handleDraftChange(
                                                        entry,
                                                        event.target.value,
                                                    )
                                                }
                                                className={cn(
                                                    'min-h-10 w-full appearance-none rounded-lg border bg-background py-2 pr-8 pl-2.5 text-base focus-visible:ring-2 focus-visible:ring-ring/40 focus-visible:outline-none sm:min-h-9 sm:text-xs',
                                                    error
                                                        ? 'border-destructive'
                                                        : 'border-input',
                                                )}
                                                disabled={disabled}
                                            >
                                                <option value="" disabled>
                                                    Select{' '}
                                                    {entry.label.toLowerCase()}
                                                </option>
                                                {entry.options.map((option) => (
                                                    <option
                                                        key={option.id}
                                                        value={String(
                                                            option.id,
                                                        )}
                                                    >
                                                        {option.name}
                                                    </option>
                                                ))}
                                            </select>
                                            <ChevronDown
                                                className="pointer-events-none absolute top-1/2 right-2.5 size-4 -translate-y-1/2 text-muted-foreground"
                                                aria-hidden="true"
                                            />
                                        </div>
                                    ) : entry.isBoolean ? (
                                        <div className="relative">
                                            <select
                                                id={fieldId}
                                                value={
                                                    draftValues[entry.path] ??
                                                    'false'
                                                }
                                                aria-invalid={
                                                    error ? true : false
                                                }
                                                aria-describedby={
                                                    error ? errorId : undefined
                                                }
                                                onChange={(event) =>
                                                    handleDraftChange(
                                                        entry,
                                                        event.target.value,
                                                    )
                                                }
                                                className="min-h-10 w-full appearance-none rounded-lg border border-input bg-background py-2 pr-8 pl-2.5 text-base focus-visible:ring-2 focus-visible:ring-ring/40 focus-visible:outline-none sm:min-h-9 sm:text-xs"
                                                disabled={disabled}
                                            >
                                                <option value="true">
                                                    Yes
                                                </option>
                                                <option value="false">
                                                    No
                                                </option>
                                            </select>
                                            <ChevronDown
                                                className="pointer-events-none absolute top-1/2 right-2.5 size-4 -translate-y-1/2 text-muted-foreground"
                                                aria-hidden="true"
                                            />
                                        </div>
                                    ) : !entry.reference && entry.isDate ? (
                                        <input
                                            id={fieldId}
                                            type="date"
                                            value={
                                                draftValues[entry.path] ?? ''
                                            }
                                            aria-invalid={error ? true : false}
                                            aria-describedby={
                                                error ? errorId : undefined
                                            }
                                            onChange={(event) =>
                                                handleDraftChange(
                                                    entry,
                                                    event.target.value,
                                                )
                                            }
                                            className={cn(
                                                'min-h-10 w-full rounded-lg border bg-background px-2.5 text-base focus-visible:ring-2 focus-visible:ring-ring/40 focus-visible:outline-none sm:min-h-9 sm:text-xs',
                                                error
                                                    ? 'border-destructive'
                                                    : 'border-input',
                                            )}
                                            disabled={disabled}
                                        />
                                    ) : !entry.reference ? (
                                        <Input
                                            id={fieldId}
                                            inputMode={
                                                entry.isNumeric
                                                    ? 'decimal'
                                                    : 'text'
                                            }
                                            value={
                                                draftValues[entry.path] ?? ''
                                            }
                                            aria-invalid={error ? true : false}
                                            aria-describedby={
                                                error ? errorId : undefined
                                            }
                                            onChange={(event) =>
                                                handleDraftChange(
                                                    entry,
                                                    event.target.value,
                                                )
                                            }
                                            className={cn(
                                                'min-h-10 rounded-lg text-base sm:min-h-9 sm:text-xs',
                                                entry.isNumeric &&
                                                    'tabular-nums',
                                                error && 'border-destructive',
                                            )}
                                            disabled={disabled}
                                        />
                                    ) : (
                                        <p className="text-xs text-foreground">
                                            {entry.display}
                                        </p>
                                    )}
                                    {error && (
                                        <p
                                            id={errorId}
                                            className="flex items-center gap-1 text-[11px] text-destructive"
                                        >
                                            <AlertCircle
                                                className="size-3 shrink-0"
                                                aria-hidden="true"
                                            />
                                            <span>{error}</span>
                                        </p>
                                    )}
                                </div>
                            );
                        })}
                    </div>
                )}

                {selected ? (
                    <div className="mt-3 space-y-2">
                        {showDeclineNote && (
                            <p className="rounded-lg border border-destructive/20 bg-destructive/[0.06] px-2.5 py-1.5 text-xs text-destructive">
                                Note: {selected.reason}
                            </p>
                        )}
                        <Button
                            type="button"
                            variant="outline"
                            size="sm"
                            className="min-h-10 rounded-lg text-xs sm:min-h-8"
                            disabled={disabled}
                            onClick={() => onClear(approval.id)}
                        >
                            Change choice
                        </Button>
                    </div>
                ) : declining ? (
                    <div
                        className="mt-3.5 space-y-2 rounded-xl border border-destructive/25 bg-destructive/[0.04] p-3"
                        data-testid="assistant-decline-form"
                    >
                        <Label
                            htmlFor={`decline-reason-${approval.id}`}
                            className="text-xs font-medium text-foreground"
                        >
                            Reason for declining (optional)
                        </Label>
                        <Input
                            id={`decline-reason-${approval.id}`}
                            value={declineReason}
                            maxLength={500}
                            placeholder="Optional reason (e.g., wrong category or amount)…"
                            aria-label="Reason for declining"
                            className="min-h-10 rounded-lg bg-background text-base sm:min-h-9 sm:text-xs"
                            disabled={disabled}
                            onChange={(event) =>
                                setDeclineReason(event.target.value)
                            }
                            onKeyDown={(event) => {
                                if (event.key === 'Enter') {
                                    event.preventDefault();
                                    submitReject();
                                } else if (event.key === 'Escape') {
                                    event.preventDefault();
                                    setDeclining(false);
                                    setDeclineReason('');
                                }
                            }}
                        />
                        {declineReason.length > 400 && (
                            <p className="text-right text-[10.5px] text-muted-foreground tabular-nums">
                                {declineReason.length} / 500
                            </p>
                        )}
                        <div className="flex flex-wrap items-center gap-2 pt-0.5">
                            <Button
                                type="button"
                                variant="destructive"
                                size="sm"
                                className="min-h-10 gap-1.5 rounded-lg sm:min-h-8"
                                disabled={disabled}
                                onClick={submitReject}
                            >
                                <X className="size-3.5" aria-hidden="true" />
                                <span>Confirm decline</span>
                            </Button>
                            <Button
                                type="button"
                                variant="ghost"
                                size="sm"
                                className="min-h-10 rounded-lg text-muted-foreground hover:text-foreground sm:min-h-8"
                                disabled={disabled}
                                onClick={() => {
                                    setDeclining(false);
                                    setDeclineReason('');
                                }}
                            >
                                Cancel
                            </Button>
                        </div>
                    </div>
                ) : (
                    <div className="mt-3.5 flex flex-wrap items-center gap-2">
                        {!editing ? (
                            <Button
                                type="button"
                                size="sm"
                                className="min-h-10 gap-1.5 rounded-lg sm:min-h-8"
                                disabled={disabled}
                                onClick={submitApprove}
                            >
                                <Check
                                    className="size-3.5"
                                    aria-hidden="true"
                                />
                                <span>Approve</span>
                            </Button>
                        ) : (
                            <Button
                                type="button"
                                size="sm"
                                className="min-h-10 gap-1.5 rounded-lg sm:min-h-8"
                                disabled={disabled || hasUnresolvedReference}
                                onClick={submitEdit}
                            >
                                <Check
                                    className="size-3.5"
                                    aria-hidden="true"
                                />
                                <span>Save &amp; Approve</span>
                            </Button>
                        )}

                        <Button
                            type="button"
                            variant="outline"
                            size="sm"
                            className="min-h-10 gap-1.5 rounded-lg border-destructive/40 bg-destructive/5 text-destructive hover:bg-destructive/15 hover:text-destructive sm:min-h-8"
                            disabled={disabled}
                            onClick={() => {
                                setEditing(false);
                                setFieldErrors({});
                                setDeclining(true);
                            }}
                        >
                            <X className="size-3.5" aria-hidden="true" />
                            <span>Decline</span>
                        </Button>

                        <Button
                            type="button"
                            variant="ghost"
                            size="sm"
                            className="ml-auto min-h-10 gap-1.5 rounded-lg text-muted-foreground hover:text-foreground sm:min-h-8"
                            disabled={disabled}
                            onClick={() => {
                                setFieldErrors({});
                                setEditing((current) => !current);
                            }}
                        >
                            <Pencil className="size-3.5" aria-hidden="true" />
                            <span>{editing ? 'Back' : 'Edit'}</span>
                        </Button>
                    </div>
                )}
            </div>
        </div>
    );
}

export default AssistantApprovalCard;
