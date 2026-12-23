import { AlertCircle, Check, ChevronDown } from 'lucide-react';
import { Input } from '@/components/ui/input';
import { cn } from '@/lib/utils';
import type { AssistantInputField } from '@/types/assistant';

export type AssistantInputFieldProps = {
    formId: string;
    field: AssistantInputField;
    value: string | string[];
    currencyPrefix: string;
    error?: string;
    disabled?: boolean;
    onChange: (value: string | string[]) => void;
    onBlur: () => void;
    onFieldChange: () => void;
};

export function AssistantInputFieldControl({
    formId,
    field,
    value,
    currencyPrefix,
    error,
    disabled = false,
    onChange,
    onBlur,
    onFieldChange,
}: AssistantInputFieldProps) {
    const inputId = `assistant-field-${formId}-${field.name}`;
    const hintId = `${inputId}-hint`;
    const errorId = `${inputId}-error`;
    const describedBy =
        [field.hint ? hintId : null, error ? errorId : null]
            .filter(Boolean)
            .join(' ') || undefined;
    const isRequired = field.required !== false;

    const isMultiSelected = (optionValue: string): boolean =>
        Array.isArray(value) && value.includes(optionValue);

    const toggleMultiOption = (optionValue: string) => {
        const current = Array.isArray(value) ? [...value] : [];
        const index = current.indexOf(optionValue);

        if (index >= 0) {
            current.splice(index, 1);
        } else {
            current.push(optionValue);
        }

        onChange(current);
        onFieldChange();
    };

    const stringValue = typeof value === 'string' ? value : '';

    return (
        <div className="space-y-1.5">
            {field.type === 'radio' ? (
                <fieldset className="space-y-2">
                    <legend className="text-xs font-medium text-foreground">
                        {field.label}
                        {isRequired && (
                            <span
                                className="text-destructive"
                                aria-hidden="true"
                            >
                                *
                            </span>
                        )}
                    </legend>
                    {field.hint && (
                        <p
                            id={hintId}
                            className="text-[11px] text-muted-foreground"
                        >
                            {field.hint}
                        </p>
                    )}
                    <div className="grid grid-cols-1 gap-2">
                        {(field.options ?? []).map((opt, optIdx) => {
                            const optionId = `${inputId}-${optIdx}`;
                            const checked = stringValue === opt.value;

                            return (
                                <label
                                    key={opt.value}
                                    htmlFor={optionId}
                                    className={cn(
                                        'flex min-h-11 cursor-pointer items-start gap-2.5 rounded-xl border px-3 py-2.5 transition-colors focus-within:ring-2 focus-within:ring-primary/30',
                                        checked
                                            ? 'border-primary/60 bg-primary/[0.08] text-foreground'
                                            : 'border-border/80 bg-background/70 text-foreground/90 hover:border-primary/35',
                                    )}
                                >
                                    <input
                                        id={optionId}
                                        type="radio"
                                        name={field.name}
                                        value={opt.value}
                                        checked={checked}
                                        required={isRequired}
                                        aria-invalid={error ? true : false}
                                        aria-describedby={describedBy}
                                        disabled={disabled}
                                        className="sr-only"
                                        onChange={() => {
                                            onChange(opt.value);
                                            onFieldChange();
                                        }}
                                    />
                                    <span
                                        className={cn(
                                            'mt-0.5 flex size-4 shrink-0 items-center justify-center rounded-full border',
                                            checked
                                                ? 'border-primary bg-primary text-primary-foreground'
                                                : 'border-muted-foreground/50',
                                        )}
                                        aria-hidden="true"
                                    >
                                        {checked && (
                                            <span className="size-1.5 rounded-full bg-current" />
                                        )}
                                    </span>
                                    <span className="min-w-0 flex-1">
                                        <span className="block text-xs font-medium">
                                            {opt.label}
                                        </span>
                                        {opt.hint && (
                                            <span className="mt-0.5 block text-[11px] text-muted-foreground">
                                                {opt.hint}
                                            </span>
                                        )}
                                    </span>
                                </label>
                            );
                        })}
                    </div>
                </fieldset>
            ) : field.type === 'multiselect' ? (
                <fieldset className="space-y-2">
                    <legend className="text-xs font-medium text-foreground">
                        {field.label}
                        {isRequired && (
                            <span
                                className="text-destructive"
                                aria-hidden="true"
                            >
                                *
                            </span>
                        )}
                    </legend>
                    {field.hint && (
                        <p
                            id={hintId}
                            className="text-[11px] text-muted-foreground"
                        >
                            {field.hint}
                        </p>
                    )}
                    <div className="flex flex-wrap gap-2">
                        {(field.options ?? []).map((opt, optIdx) => {
                            const optionId = `${inputId}-${optIdx}`;
                            const selected = isMultiSelected(opt.value);

                            return (
                                <label
                                    key={opt.value}
                                    htmlFor={optionId}
                                    className={cn(
                                        'inline-flex min-h-9 cursor-pointer items-center gap-1.5 rounded-full border px-3 py-1.5 text-xs font-medium transition-colors focus-within:ring-2 focus-within:ring-primary/30',
                                        selected
                                            ? 'border-primary/60 bg-primary/15 text-primary'
                                            : 'border-border/80 bg-background/70 text-foreground/85 hover:border-primary/35',
                                    )}
                                >
                                    <input
                                        id={optionId}
                                        type="checkbox"
                                        name={field.name}
                                        value={opt.value}
                                        checked={selected}
                                        aria-invalid={error ? true : false}
                                        aria-describedby={describedBy}
                                        disabled={disabled}
                                        className="sr-only"
                                        onChange={() =>
                                            toggleMultiOption(opt.value)
                                        }
                                    />
                                    {selected && (
                                        <Check
                                            className="size-3 shrink-0"
                                            aria-hidden="true"
                                        />
                                    )}
                                    <span>{opt.label}</span>
                                </label>
                            );
                        })}
                    </div>
                </fieldset>
            ) : (
                <>
                    <label
                        htmlFor={inputId}
                        className="block text-xs font-medium text-foreground"
                    >
                        {field.label}
                        {isRequired && (
                            <span
                                className="text-destructive"
                                aria-hidden="true"
                            >
                                *
                            </span>
                        )}
                    </label>
                    {field.hint && (
                        <p
                            id={hintId}
                            className="text-[11px] text-muted-foreground"
                        >
                            {field.hint}
                        </p>
                    )}

                    {field.type === 'currency' ? (
                        <div
                            className={cn(
                                'flex min-h-10 items-center overflow-hidden rounded-lg border bg-background transition-colors focus-within:border-primary focus-within:ring-2 focus-within:ring-primary/20',
                                error ? 'border-destructive' : 'border-input',
                            )}
                        >
                            <span className="flex h-full shrink-0 items-center border-r border-input bg-muted/50 px-3 text-xs font-semibold text-muted-foreground">
                                {currencyPrefix}
                            </span>
                            <input
                                id={inputId}
                                value={stringValue}
                                type="text"
                                inputMode="decimal"
                                enterKeyHint="next"
                                name={field.name}
                                required={isRequired}
                                placeholder={field.placeholder ?? '0.00'}
                                aria-invalid={error ? true : false}
                                aria-describedby={describedBy}
                                disabled={disabled}
                                className="min-h-10 w-full bg-transparent px-3 py-2 text-base tabular-nums outline-none placeholder:text-muted-foreground sm:text-sm"
                                onBlur={onBlur}
                                onChange={(event) => {
                                    onChange(event.target.value);
                                    onFieldChange();
                                }}
                            />
                        </div>
                    ) : field.type === 'select' ? (
                        <div className="relative">
                            <select
                                id={inputId}
                                value={stringValue}
                                name={field.name}
                                required={isRequired}
                                aria-invalid={error ? true : false}
                                aria-describedby={describedBy}
                                disabled={disabled}
                                className={cn(
                                    'min-h-10 w-full appearance-none rounded-lg border bg-background py-2 pr-9 pl-3 text-base text-foreground transition-colors outline-none focus-visible:border-primary focus-visible:ring-2 focus-visible:ring-primary/20 sm:text-sm',
                                    error
                                        ? 'border-destructive'
                                        : 'border-input',
                                )}
                                onBlur={onBlur}
                                onChange={(event) => {
                                    onChange(event.target.value);
                                    onFieldChange();
                                }}
                            >
                                <option value="">
                                    {field.placeholder ?? 'Select an option…'}
                                </option>
                                {(field.options ?? []).map((opt) => (
                                    <option key={opt.value} value={opt.value}>
                                        {opt.label}
                                    </option>
                                ))}
                            </select>
                            <ChevronDown
                                className="pointer-events-none absolute top-1/2 right-3 size-4 -translate-y-1/2 text-muted-foreground"
                                aria-hidden="true"
                            />
                        </div>
                    ) : field.type === 'textarea' ? (
                        <textarea
                            id={inputId}
                            value={stringValue}
                            rows={2}
                            name={field.name}
                            required={isRequired}
                            placeholder={field.placeholder}
                            aria-invalid={error ? true : false}
                            aria-describedby={describedBy}
                            disabled={disabled}
                            className={cn(
                                'min-h-20 w-full rounded-lg border bg-background px-3 py-2 text-base text-foreground transition-colors outline-none placeholder:text-muted-foreground focus-visible:border-primary focus-visible:ring-2 focus-visible:ring-primary/20 sm:text-sm',
                                error ? 'border-destructive' : 'border-input',
                            )}
                            onBlur={onBlur}
                            onChange={(event) => {
                                onChange(event.target.value);
                                onFieldChange();
                            }}
                        />
                    ) : field.type === 'date' ? (
                        <input
                            id={inputId}
                            value={stringValue}
                            type="date"
                            name={field.name}
                            required={isRequired}
                            aria-invalid={error ? true : false}
                            aria-describedby={describedBy}
                            disabled={disabled}
                            className={cn(
                                'min-h-10 w-full rounded-lg border bg-background px-3 py-2 text-base text-foreground transition-colors outline-none focus-visible:border-primary focus-visible:ring-2 focus-visible:ring-primary/20 sm:text-sm',
                                error ? 'border-destructive' : 'border-input',
                            )}
                            onBlur={onBlur}
                            onChange={(event) => {
                                onChange(event.target.value);
                                onFieldChange();
                            }}
                        />
                    ) : (
                        <Input
                            id={inputId}
                            value={stringValue}
                            type="text"
                            inputMode={
                                field.type === 'number' ? 'decimal' : 'text'
                            }
                            name={field.name}
                            required={isRequired}
                            placeholder={field.placeholder}
                            aria-invalid={error ? true : false}
                            aria-describedby={describedBy}
                            disabled={disabled}
                            className={cn(
                                'min-h-10 text-base sm:text-sm',
                                field.type === 'number' && 'tabular-nums',
                                error && 'border-destructive',
                            )}
                            onBlur={onBlur}
                            onChange={(event) => {
                                onChange(event.target.value);
                                onFieldChange();
                            }}
                        />
                    )}
                </>
            )}

            {error && (
                <p
                    id={errorId}
                    className="flex items-center gap-1.5 text-xs text-destructive"
                >
                    <AlertCircle
                        className="size-3.5 shrink-0"
                        aria-hidden="true"
                    />
                    <span>{error}</span>
                </p>
            )}
        </div>
    );
}

export default AssistantInputFieldControl;
