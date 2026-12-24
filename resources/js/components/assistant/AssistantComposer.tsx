import {
    FileText,
    Loader2,
    Mic,
    MicOff,
    Paperclip,
    Send,
    Square,
    X,
} from 'lucide-react';
import type {
    ChangeEvent,
    ClipboardEvent,
    DragEvent,
    FormEvent,
    KeyboardEvent,
} from 'react';
import { useEffect, useRef, useState } from 'react';
import { Button } from '@/components/ui/button';
import { MAX_ASSISTANT_ATTACHMENTS } from '@/hooks/useFarmwellAssistant';
import type { PendingAssistantAttachment } from '@/hooks/useFarmwellAssistant';
import { useVoiceDictation } from '@/hooks/useVoiceDictation';
import {
    MAX_ASSISTANT_MESSAGE_LENGTH,
    countMessageChars,
} from '@/lib/assistantUi';
import { cn } from '@/lib/utils';

export type AssistantComposerProps = {
    value: string;
    onChange: (value: string) => void;
    pendingAttachments: PendingAssistantAttachment[];
    pendingApprovalsCount: number;
    streaming: boolean;
    canSend: boolean;
    onSubmit: () => void;
    onStop?: () => void;
    maxLength?: number;
    onAddFiles: (files: FileList | File[]) => void;
    onRemoveAttachment: (id: string) => void;
};

function formatFileSize(bytes: number): string {
    if (bytes < 1024) {
        return `${bytes} B`;
    }

    if (bytes < 1024 * 1024) {
        return `${(bytes / 1024).toFixed(0)} KB`;
    }

    return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}

export function AssistantComposer({
    value,
    onChange,
    pendingAttachments,
    pendingApprovalsCount,
    streaming,
    canSend,
    onSubmit,
    onStop,
    maxLength = MAX_ASSISTANT_MESSAGE_LENGTH,
    onAddFiles,
    onRemoveAttachment,
}: AssistantComposerProps) {
    const fileInputRef = useRef<HTMLInputElement | null>(null);
    const textareaRef = useRef<HTMLTextAreaElement | null>(null);
    const [isDragging, setIsDragging] = useState(false);

    const textValue = value ?? '';
    const isInputDisabled = streaming || pendingApprovalsCount > 0;
    const voice = useVoiceDictation({
        value: textValue,
        disabled: isInputDisabled,
        onTranscript: onChange,
    });
    const charCount = countMessageChars(textValue);
    const warnThreshold = Math.floor(maxLength * 0.75);
    const nearLimitThreshold = Math.floor(maxLength * 0.925);
    const isOverLimit = charCount > maxLength;
    const showCharCount = charCount >= warnThreshold;

    useEffect(() => {
        const el = textareaRef.current;

        if (!el) {
            return;
        }

        el.style.height = 'auto';
        el.style.height = `${Math.min(el.scrollHeight, 144)}px`;
    }, [textValue]);

    const handleFileChange = (event: ChangeEvent<HTMLInputElement>) => {
        if (event.target.files && event.target.files.length > 0) {
            onAddFiles(event.target.files);
        }

        event.target.value = '';
    };

    const handlePaste = (event: ClipboardEvent<HTMLTextAreaElement>) => {
        const files = event.clipboardData?.files;

        if (files && files.length > 0) {
            onAddFiles(files);
        }
    };

    const handleDragOver = (event: DragEvent<HTMLFormElement>) => {
        if (isInputDisabled) {
            return;
        }

        event.preventDefault();
        setIsDragging(true);
    };

    const handleDrop = (event: DragEvent<HTMLFormElement>) => {
        event.preventDefault();
        setIsDragging(false);

        if (isInputDisabled) {
            return;
        }

        const files = event.dataTransfer?.files;

        if (files && files.length > 0) {
            onAddFiles(files);
        }
    };

    const handleKeyDown = (event: KeyboardEvent<HTMLTextAreaElement>) => {
        if (event.nativeEvent.isComposing) {
            return;
        }

        if (event.key === 'Enter' && !event.shiftKey) {
            event.preventDefault();

            if (!canSend || isOverLimit) {
                return;
            }

            if (voice.isListening) {
                voice.stop();
            }

            voice.clearError();
            onSubmit();
        }
    };

    const handleFormSubmit = (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();

        if (!canSend || isOverLimit) {
            return;
        }

        if (voice.isListening) {
            voice.stop();
        }

        voice.clearError();
        onSubmit();
    };

    return (
        <form
            className="border-t border-border/80 bg-background/95 p-3 pb-[calc(0.75rem+env(safe-area-inset-bottom))] backdrop-blur-xs"
            onSubmit={handleFormSubmit}
            onDragOver={handleDragOver}
            onDragLeave={() => setIsDragging(false)}
            onDrop={handleDrop}
        >
            {pendingApprovalsCount > 0 && (
                <p
                    className="mb-2 text-xs text-amber-700 dark:text-amber-300"
                    data-testid="assistant-pending-approvals-notice"
                >
                    {pendingApprovalsCount === 1
                        ? 'Approve or decline the pending action above before sending another message.'
                        : `Review all ${pendingApprovalsCount} pending actions above before sending another message.`}
                </p>
            )}

            {pendingAttachments.length > 0 && (
                <div
                    className="mb-2 flex flex-wrap gap-2"
                    data-testid="assistant-pending-attachments"
                >
                    {pendingAttachments.map((item) => (
                        <div
                            key={item.id}
                            className="group relative flex items-center gap-2 rounded-lg border border-border/80 bg-card px-2 py-1.5 pr-7 text-xs shadow-2xs"
                        >
                            {item.kind === 'image' && item.previewUrl ? (
                                <img
                                    src={item.previewUrl}
                                    alt={item.name}
                                    className="size-8 rounded object-cover"
                                />
                            ) : (
                                <FileText className="size-4 shrink-0 text-primary" />
                            )}
                            <div className="max-w-36 min-w-0">
                                <p className="truncate font-medium text-foreground">
                                    {item.name}
                                </p>
                                <p className="text-[10px] text-muted-foreground">
                                    {formatFileSize(item.size)}
                                </p>
                            </div>
                            <button
                                type="button"
                                className="absolute top-1 right-1 rounded p-0.5 text-muted-foreground transition hover:bg-muted hover:text-foreground"
                                aria-label={`Remove ${item.name}`}
                                onClick={() => onRemoveAttachment(item.id)}
                            >
                                <X className="size-3" />
                            </button>
                        </div>
                    ))}
                </div>
            )}

            <input
                ref={fileInputRef}
                type="file"
                multiple
                accept="image/jpeg,image/png,image/webp,image/gif,application/pdf,.csv,.txt"
                className="hidden"
                data-testid="assistant-file-input"
                onChange={handleFileChange}
            />

            <div
                className={cn(
                    'flex items-end gap-1.5 rounded-xl border bg-card/80 p-1.5 transition-colors focus-within:border-primary/50 focus-within:ring-2 focus-within:ring-primary/20',
                    isDragging
                        ? 'border-primary bg-primary/[0.06] ring-2 ring-primary/25'
                        : isOverLimit
                          ? 'border-destructive focus-within:border-destructive focus-within:ring-destructive/20'
                          : 'border-input',
                )}
            >
                <Button
                    type="button"
                    variant="ghost"
                    size="icon"
                    className="size-10 shrink-0 rounded-lg text-muted-foreground hover:text-foreground sm:size-9"
                    title={`Attach image or document (max ${MAX_ASSISTANT_ATTACHMENTS})`}
                    aria-label="Attach file"
                    data-testid="assistant-attach-button"
                    disabled={
                        isInputDisabled ||
                        pendingAttachments.length >= MAX_ASSISTANT_ATTACHMENTS
                    }
                    onClick={() => fileInputRef.current?.click()}
                >
                    <Paperclip className="size-4" aria-hidden="true" />
                </Button>

                <textarea
                    ref={textareaRef}
                    value={textValue}
                    rows={1}
                    placeholder={
                        isDragging
                            ? 'Drop files to attach…'
                            : 'Ask Farmwell, name any farm, or attach a receipt…'
                    }
                    aria-label="Message Farmwell Assistant"
                    aria-invalid={isOverLimit ? true : false}
                    className="max-h-36 min-h-10 flex-1 resize-none bg-transparent px-1.5 py-2 text-base outline-none placeholder:text-muted-foreground disabled:cursor-not-allowed disabled:opacity-50 sm:text-sm"
                    disabled={isInputDisabled}
                    onChange={(event) => {
                        if (voice.isListening) {
                            voice.stop();
                        }

                        if (voice.error) {
                            voice.clearError();
                        }

                        onChange(event.target.value);
                    }}
                    onKeyDown={handleKeyDown}
                    onPaste={handlePaste}
                />

                {voice.isSupported && !(streaming && onStop) && (
                    <Button
                        type="button"
                        variant={voice.isListening ? 'outline' : 'ghost'}
                        size="icon"
                        data-testid="assistant-voice-button"
                        aria-label={
                            voice.isListening
                                ? 'Stop voice dictation'
                                : 'Start voice dictation'
                        }
                        title={
                            voice.isListening
                                ? 'Stop voice dictation'
                                : 'Dictate message'
                        }
                        aria-pressed={voice.isListening}
                        disabled={isInputDisabled}
                        onClick={voice.toggle}
                        className={cn(
                            'size-10 shrink-0 rounded-lg sm:size-9',
                            voice.isListening
                                ? 'animate-pulse border-destructive/40 bg-destructive/10 text-destructive hover:bg-destructive/20 hover:text-destructive'
                                : 'text-muted-foreground hover:text-foreground',
                        )}
                    >
                        {voice.isListening ? (
                            <MicOff className="size-4" aria-hidden="true" />
                        ) : (
                            <Mic className="size-4" aria-hidden="true" />
                        )}
                    </Button>
                )}

                {streaming && onStop ? (
                    <Button
                        type="button"
                        variant="outline"
                        size="icon"
                        className="size-10 shrink-0 rounded-lg border-destructive/40 bg-destructive/10 text-destructive hover:bg-destructive/20 hover:text-destructive sm:size-9"
                        aria-label="Stop generating"
                        title="Stop generating"
                        data-testid="assistant-stop-button"
                        onClick={onStop}
                    >
                        <Square
                            className="size-3.5 fill-current"
                            aria-hidden="true"
                        />
                        <span className="sr-only">Stop generating</span>
                    </Button>
                ) : (
                    <Button
                        type="submit"
                        size="icon"
                        className="size-10 shrink-0 rounded-lg sm:size-9"
                        disabled={!canSend || isOverLimit}
                    >
                        {streaming ? (
                            <Loader2
                                className="size-4 animate-spin"
                                aria-hidden="true"
                            />
                        ) : (
                            <Send className="size-4" aria-hidden="true" />
                        )}
                        <span className="sr-only">Send message</span>
                    </Button>
                )}
            </div>

            <div className="mt-1.5 flex items-center justify-between gap-2 px-1 text-[10.5px]">
                {voice.isListening ? (
                    <p
                        role="status"
                        data-testid="assistant-voice-status"
                        className="font-medium text-primary"
                    >
                        Listening…
                    </p>
                ) : voice.error ? (
                    <p
                        role="alert"
                        data-testid="assistant-voice-error"
                        className="font-medium text-destructive"
                    >
                        {voice.error}
                    </p>
                ) : (
                    <p className="hidden text-muted-foreground/80 sm:block">
                        {isOverLimit ? (
                            <span
                                role="status"
                                className="font-medium text-destructive"
                            >
                                Message exceeds the {maxLength.toLocaleString()}
                                -character limit.
                            </span>
                        ) : (
                            'Enter to send · Shift+Enter for new line'
                        )}
                    </p>
                )}
                {!voice.isListening && !voice.error && isOverLimit && (
                    <p
                        role="status"
                        className="font-medium text-destructive sm:hidden"
                    >
                        Limit exceeded ({maxLength.toLocaleString()} max).
                    </p>
                )}
                {showCharCount && (
                    <span
                        data-testid="assistant-char-counter"
                        className={cn(
                            'ml-auto tabular-nums',
                            isOverLimit
                                ? 'font-semibold text-destructive'
                                : charCount >= nearLimitThreshold
                                  ? 'font-medium text-amber-700 dark:text-amber-300'
                                  : 'text-muted-foreground',
                        )}
                    >
                        {charCount.toLocaleString()} /{' '}
                        {maxLength.toLocaleString()}
                    </span>
                )}
            </div>
        </form>
    );
}

export default AssistantComposer;
