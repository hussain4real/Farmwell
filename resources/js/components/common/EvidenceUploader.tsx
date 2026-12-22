import { Paperclip, UploadCloud, X } from 'lucide-react';
import type { ChangeEvent, DragEvent } from 'react';
import { useId, useRef, useState } from 'react';
import { Button } from '@/components/ui/button';
import { cn } from '@/lib/utils';
import { InputError } from './InputError';

export type EvidenceUploaderProps = {
    files: File[];
    onChange: (files: File[]) => void;
    accept?: string;
    multiple?: boolean;
    maxFiles?: number;
    label?: string;
    hint?: string;
    error?: string;
    name?: string;
    disabled?: boolean;
    className?: string;
};

function formatFileSize(bytes: number): string {
    if (bytes < 1024) {
        return `${bytes} B`;
    }

    if (bytes < 1024 * 1024) {
        return `${(bytes / 1024).toFixed(1)} KB`;
    }

    return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}

export function EvidenceUploader({
    files,
    onChange,
    accept = 'image/*,application/pdf',
    multiple = true,
    maxFiles = 5,
    label = 'Upload evidence',
    hint = 'Images or PDF documents',
    error,
    name = 'evidence',
    disabled = false,
    className,
}: EvidenceUploaderProps) {
    const inputId = useId();
    const inputRef = useRef<HTMLInputElement | null>(null);
    const [dragging, setDragging] = useState(false);

    const addFiles = (incoming: FileList | null) => {
        if (!incoming || disabled) {
            return;
        }

        const list = Array.from(incoming);

        if (!multiple) {
            onChange(list.slice(0, 1));

            return;
        }

        onChange([...files, ...list].slice(0, maxFiles));
    };

    const handleChange = (event: ChangeEvent<HTMLInputElement>) => {
        addFiles(event.target.files);
        event.target.value = '';
    };

    const handleDrop = (event: DragEvent<HTMLDivElement>) => {
        event.preventDefault();
        setDragging(false);
        addFiles(event.dataTransfer.files);
    };

    const removeFile = (index: number) => {
        onChange(files.filter((_, currentIndex) => currentIndex !== index));
    };

    return (
        <div className={cn('space-y-2', className)}>
            <div
                onDragOver={(event) => {
                    event.preventDefault();

                    if (!disabled) {
                        setDragging(true);
                    }
                }}
                onDragLeave={() => setDragging(false)}
                onDrop={handleDrop}
                className={cn(
                    'flex flex-col items-center justify-center rounded-xl border border-dashed px-4 py-5 text-center transition-colors',
                    dragging
                        ? 'border-primary bg-primary/5'
                        : 'border-border bg-muted/20 hover:bg-muted/40',
                    disabled && 'pointer-events-none opacity-60',
                )}
            >
                <UploadCloud className="mb-2 size-6 text-muted-foreground" />
                <label
                    htmlFor={inputId}
                    className="cursor-pointer text-sm font-medium text-foreground underline-offset-4 hover:underline"
                >
                    {label}
                </label>
                <p className="mt-1 text-xs text-muted-foreground">
                    {hint}
                    {multiple ? ` (up to ${maxFiles})` : ''}
                </p>
                <input
                    ref={inputRef}
                    id={inputId}
                    name={name}
                    type="file"
                    accept={accept}
                    multiple={multiple}
                    disabled={disabled}
                    className="sr-only"
                    onChange={handleChange}
                />
            </div>

            {files.length > 0 && (
                <ul className="space-y-1.5">
                    {files.map((file, index) => (
                        <li
                            key={`${file.name}-${file.size}-${index}`}
                            className="flex items-center justify-between gap-2 rounded-lg border bg-card px-3 py-2 text-xs"
                        >
                            <div className="flex min-w-0 items-center gap-2">
                                <Paperclip className="size-3.5 shrink-0 text-muted-foreground" />
                                <span className="truncate font-medium">
                                    {file.name}
                                </span>
                                <span className="shrink-0 text-muted-foreground tabular-nums">
                                    {formatFileSize(file.size)}
                                </span>
                            </div>
                            <Button
                                type="button"
                                variant="ghost"
                                size="icon-sm"
                                className="size-6 shrink-0"
                                aria-label={`Remove ${file.name}`}
                                disabled={disabled}
                                onClick={() => removeFile(index)}
                            >
                                <X className="size-3.5" />
                            </Button>
                        </li>
                    ))}
                </ul>
            )}

            <InputError message={error} />
        </div>
    );
}

export default EvidenceUploader;
