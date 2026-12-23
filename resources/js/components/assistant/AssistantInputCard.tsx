import {
    ArrowRight,
    CheckCircle2,
    ChevronDown,
    ChevronUp,
    SlidersHorizontal,
} from 'lucide-react';
import type { FormEvent } from 'react';
import { useMemo, useRef, useState } from 'react';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import type {
    AssistantInputField,
    AssistantInputForm,
} from '@/types/assistant';
import { AssistantInputFieldControl } from './AssistantInputField';

export type AssistantInputCardProps = {
    formId: string;
    form: AssistantInputForm;
    workspaceName?: string | null;
    submitted?: boolean;
    disabled?: boolean;
    onSubmit: (message: string) => void;
};

const CURRENCY_SYMBOLS: Record<string, string> = {
    NGN: '₦',
    USD: '$',
    GBP: '£',
    EUR: '€',
};

function buildInitialValues(
    form: AssistantInputForm,
): Record<string, string | string[]> {
    const initial: Record<string, string | string[]> = {};

    for (const field of form.fields) {
        if (field.type === 'multiselect') {
            initial[field.name] = field.default_value
                ? field.default_value
                      .split(',')
                      .map((part) => part.trim())
                      .filter(Boolean)
                : [];
        } else {
            initial[field.name] = field.default_value ?? '';
        }
    }

    return initial;
}

function validateField(
    field: AssistantInputField,
    rawValue: string | string[] | undefined,
): string | undefined {
    const isRequired = field.required !== false;

    if (field.type === 'multiselect') {
        const selected = Array.isArray(rawValue) ? rawValue : [];

        if (isRequired && selected.length === 0) {
            return `Select at least one option for ${field.label.toLowerCase()}.`;
        }

        return undefined;
    }

    const strValue = typeof rawValue === 'string' ? rawValue.trim() : '';

    if (isRequired && strValue === '') {
        if (field.type === 'select' || field.type === 'radio') {
            return `Choose an option for ${field.label.toLowerCase()}.`;
        }

        return `Enter ${field.label.toLowerCase()}.`;
    }

    if (
        strValue !== '' &&
        (field.type === 'currency' || field.type === 'number')
    ) {
        const cleaned = strValue.replace(/,/g, '');
        const numeric = Number(cleaned);

        if (!Number.isFinite(numeric) || numeric <= 0) {
            return field.type === 'currency'
                ? 'Enter a valid amount greater than zero.'
                : 'Enter a valid number greater than zero.';
        }
    }

    return undefined;
}

function formatOptionSummary(
    field: AssistantInputField,
    selectedValue: string,
): string {
    const matched = field.options?.find((opt) => opt.value === selectedValue);

    if (!matched) {
        return selectedValue;
    }

    return matched.label === matched.value
        ? matched.label
        : `${matched.label} (${matched.value})`;
}

export function AssistantInputCard({
    formId,
    form,
    workspaceName = null,
    submitted = false,
    disabled = false,
    onSubmit,
}: AssistantInputCardProps) {
    const [showOptional, setShowOptional] = useState(false);
    const [values, setValues] = useState<Record<string, string | string[]>>(
        () => buildInitialValues(form),
    );
    const [touched, setTouched] = useState<Record<string, boolean>>({});
    const [errors, setErrors] = useState<Record<string, string | undefined>>(
        {},
    );
    const formElementRef = useRef<HTMLFormElement | null>(null);

    const currencyCode = (form.currency ?? 'NGN').toUpperCase();
    const currencyPrefix = CURRENCY_SYMBOLS[currencyCode] ?? currencyCode;

    const requiredFields = useMemo(
        () => form.fields.filter((field) => field.required !== false),
        [form.fields],
    );
    const optionalFields = useMemo(
        () => form.fields.filter((field) => field.required === false),
        [form.fields],
    );
    const visiblePrimaryFields =
        requiredFields.length > 0 ? requiredFields : form.fields;
    const collapsibleOptionalFields =
        requiredFields.length > 0 ? optionalFields : [];

    const handleBlur = (field: AssistantInputField) => {
        setTouched((current) => ({ ...current, [field.name]: true }));
        setErrors((current) => ({
            ...current,
            [field.name]: validateField(field, values[field.name]),
        }));
    };

    const handleFieldChange = (
        field: AssistantInputField,
        nextValue: string | string[],
    ) => {
        setValues((current) => ({ ...current, [field.name]: nextValue }));

        if (touched[field.name] || errors[field.name]) {
            setErrors((current) => ({
                ...current,
                [field.name]: validateField(field, nextValue),
            }));
        }
    };

    const handleSubmit = (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();

        if (disabled || submitted) {
            return;
        }

        let firstInvalidField: AssistantInputField | null = null;
        const nextTouched: Record<string, boolean> = {};
        const nextErrors: Record<string, string | undefined> = {};

        for (const field of form.fields) {
            nextTouched[field.name] = true;
            const message = validateField(field, values[field.name]);
            nextErrors[field.name] = message;

            if (message && !firstInvalidField) {
                firstInvalidField = field;
            }
        }

        setTouched(nextTouched);
        setErrors(nextErrors);

        if (firstInvalidField) {
            if (
                collapsibleOptionalFields.some(
                    (item) => item.name === firstInvalidField?.name,
                )
            ) {
                setShowOptional(true);
            }

            const target = formElementRef.current?.querySelector<HTMLElement>(
                `[name="${CSS.escape(firstInvalidField.name)}"]`,
            );
            target?.focus();

            return;
        }

        const summaryLines: string[] = [];

        for (const field of form.fields) {
            const raw = values[field.name];

            if (field.type === 'multiselect') {
                const selected = Array.isArray(raw) ? raw : [];

                if (selected.length > 0) {
                    summaryLines.push(
                        `- ${field.label}: ${selected.map((val) => formatOptionSummary(field, val)).join(', ')}`,
                    );
                }

                continue;
            }

            const trimmed = typeof raw === 'string' ? raw.trim() : '';

            if (trimmed === '') {
                continue;
            }

            if (field.type === 'currency') {
                const normalized = trimmed.replace(/,/g, '');
                summaryLines.push(
                    `- ${field.label}: ${normalized} ${form.currency ?? ''}`.trim(),
                );
            } else if (field.type === 'select' || field.type === 'radio') {
                summaryLines.push(
                    `- ${field.label}: ${formatOptionSummary(field, trimmed)}`,
                );
            } else {
                summaryLines.push(`- ${field.label}: ${trimmed}`);
            }
        }

        onSubmit(summaryLines.join('\n'));
    };

    if (submitted) {
        return (
            <div
                className="flex w-full max-w-[96%] items-center justify-between gap-2 rounded-xl border border-emerald-500/25 bg-emerald-500/[0.06] px-3.5 py-2.5 text-xs text-emerald-800 dark:text-emerald-200"
                data-testid="assistant-input-submitted"
            >
                <div className="flex min-w-0 items-center gap-2">
                    <CheckCircle2 className="size-3.5 shrink-0 text-emerald-600 dark:text-emerald-400" />
                    <span className="truncate font-medium">{form.title}</span>
                </div>
                <Badge
                    variant="outline"
                    className="shrink-0 border-emerald-500/30 bg-emerald-500/10 text-[11px] text-emerald-700 dark:text-emerald-300"
                >
                    Submitted
                </Badge>
            </div>
        );
    }

    return (
        <form
            ref={formElementRef}
            noValidate
            aria-labelledby={`assistant-form-title-${formId}`}
            className="w-full max-w-[96%] rounded-2xl border border-primary/25 bg-linear-to-b from-primary/[0.07] via-card to-card p-4 shadow-sm"
            data-testid="assistant-input-card"
            onSubmit={handleSubmit}
        >
            <div className="flex items-start justify-between gap-2">
                <div className="flex min-w-0 items-start gap-2.5">
                    <div className="mt-0.5 flex size-7 shrink-0 items-center justify-center rounded-lg bg-primary/12 text-primary ring-1 ring-primary/20">
                        <SlidersHorizontal className="size-3.5" />
                    </div>
                    <div className="min-w-0">
                        <h4
                            id={`assistant-form-title-${formId}`}
                            className="text-sm font-semibold tracking-tight text-foreground"
                        >
                            {form.title}
                        </h4>
                        {form.description && (
                            <p className="mt-0.5 text-xs leading-relaxed text-muted-foreground">
                                {form.description}
                            </p>
                        )}
                    </div>
                </div>
                <div className="flex flex-wrap items-center gap-1.5">
                    {workspaceName && (
                        <Badge
                            variant="outline"
                            className="shrink-0 border-border/80 bg-background/80 text-[10.5px] font-medium text-foreground"
                        >
                            {workspaceName}
                        </Badge>
                    )}
                    <Badge
                        variant="outline"
                        className="shrink-0 border-primary/30 bg-primary/10 text-[11px] text-primary"
                    >
                        Input needed
                    </Badge>
                </div>
            </div>

            <div className="mt-4 space-y-4">
                {visiblePrimaryFields.map((field) => (
                    <AssistantInputFieldControl
                        key={field.name}
                        formId={formId}
                        field={field}
                        value={values[field.name] ?? ''}
                        currencyPrefix={currencyPrefix}
                        error={errors[field.name]}
                        disabled={disabled}
                        onChange={(nextValue) =>
                            handleFieldChange(field, nextValue)
                        }
                        onBlur={() => handleBlur(field)}
                        onFieldChange={() => {}}
                    />
                ))}

                {collapsibleOptionalFields.length > 0 && (
                    <div className="border-t border-border/60 pt-3">
                        <button
                            type="button"
                            aria-expanded={showOptional}
                            aria-controls={`assistant-form-optional-${formId}`}
                            className="flex w-full items-center justify-between text-xs font-medium text-muted-foreground transition-colors hover:text-foreground"
                            onClick={() =>
                                setShowOptional((current) => !current)
                            }
                        >
                            <span>
                                Optional details (
                                {collapsibleOptionalFields.length})
                            </span>
                            {showOptional ? (
                                <ChevronUp className="size-3.5" />
                            ) : (
                                <ChevronDown className="size-3.5" />
                            )}
                        </button>

                        {showOptional && (
                            <div
                                id={`assistant-form-optional-${formId}`}
                                className="mt-3 space-y-3.5"
                            >
                                {collapsibleOptionalFields.map((field) => (
                                    <AssistantInputFieldControl
                                        key={field.name}
                                        formId={formId}
                                        field={field}
                                        value={values[field.name] ?? ''}
                                        currencyPrefix={currencyPrefix}
                                        error={errors[field.name]}
                                        disabled={disabled}
                                        onChange={(nextValue) =>
                                            handleFieldChange(field, nextValue)
                                        }
                                        onBlur={() => handleBlur(field)}
                                        onFieldChange={() => {}}
                                    />
                                ))}
                            </div>
                        )}
                    </div>
                )}
            </div>

            <div className="mt-4 flex items-center justify-end gap-2">
                <Button
                    type="submit"
                    size="sm"
                    className="h-9 gap-1.5 rounded-xl px-4"
                    disabled={disabled}
                >
                    <span>{form.submit_label || 'Continue'}</span>
                    <ArrowRight className="size-3.5" aria-hidden="true" />
                </Button>
            </div>
        </form>
    );
}

export default AssistantInputCard;
