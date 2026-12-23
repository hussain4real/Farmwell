export type NamedOption = { id: number | string; name: string };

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

export type AssistantInputOption = {
    value: string;
    label: string;
    hint?: string;
};

export type AssistantInputFieldType =
    | 'text'
    | 'currency'
    | 'number'
    | 'date'
    | 'select'
    | 'radio'
    | 'multiselect'
    | 'textarea';

export type AssistantInputField = {
    name: string;
    label: string;
    type: AssistantInputFieldType;
    required?: boolean;
    placeholder?: string;
    hint?: string;
    default_value?: string;
    options?: AssistantInputOption[];
};

export type AssistantInputForm = {
    title: string;
    description?: string | null;
    submit_label?: string | null;
    currency?: string | null;
    fields: AssistantInputField[];
};
