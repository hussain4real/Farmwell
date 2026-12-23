import { FileText, Loader2, Paperclip, Send, X } from 'lucide-react';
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
import { cn } from '@/lib/utils';

export type AssistantComposerProps = {
    value: string;
    onChange: (value: string) => void;
    pendingAttachments: PendingAssistantAttachment[];
    pendingApprovalsCount: number;
    streaming: boolean;
    canSend: boolean;
    onSubmit: () => void;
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
    onAddFiles,
    onRemoveAttachment,
}: AssistantComposerProps) {
    const fileInputRef = useRef<HTMLInputElement | null>(null);
    const textareaRef = useRef<HTMLTextAreaElement | null>(null);
    const [isDragging, setIsDragging] = useState(false);

    useEffect(() => {
        const el = textareaRef.current;

        if (!el) {
            return;
        }

        el.style.height = 'auto';
        el.style.height = `${Math.min(el.scrollHeight, 144)}px`;
    }, [value]);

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
        if (streaming || pendingApprovalsCount > 0) {
            return;
        }

        event.preventDefault();
        setIsDragging(true);
    };

    const handleDrop = (event: DragEvent<HTMLFormElement>) => {
        event.preventDefault();
        setIsDragging(false);

        if (streaming || pendingApprovalsCount > 0) {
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
            onSubmit();
        }
    };

    const handleFormSubmit = (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();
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
                        : 'border-input',
                )}
            >
                <Button
                    type="button"
                    variant="ghost"
                    size="icon"
                    className="shrink-0 rounded-lg text-muted-foreground hover:text-foreground"
                    title={`Attach image or document (max ${MAX_ASSISTANT_ATTACHMENTS})`}
                    aria-label="Attach file"
                    data-testid="assistant-attach-button"
                    disabled={
                        streaming ||
                        pendingApprovalsCount > 0 ||
                        pendingAttachments.length >= MAX_ASSISTANT_ATTACHMENTS
                    }
                    onClick={() => fileInputRef.current?.click()}
                >
                    <Paperclip className="size-4" />
                </Button>

                <textarea
                    ref={textareaRef}
                    value={value}
                    rows={1}
                    placeholder={
                        isDragging
                            ? 'Drop files to attach…'
                            : 'Ask Farmwell, name any farm, or attach a receipt…'
                    }
                    aria-label="Message Farmwell Assistant"
                    className="max-h-36 min-h-10 flex-1 resize-none bg-transparent px-1.5 py-2 text-sm outline-none placeholder:text-muted-foreground disabled:cursor-not-allowed disabled:opacity-50"
                    disabled={streaming || pendingApprovalsCount > 0}
                    onChange={(event) => onChange(event.target.value)}
                    onKeyDown={handleKeyDown}
                    onPaste={handlePaste}
                />

                <Button
                    type="submit"
                    size="icon"
                    className="shrink-0 rounded-lg"
                    disabled={!canSend}
                >
                    {streaming ? (
                        <Loader2 className="size-4 animate-spin" />
                    ) : (
                        <Send className="size-4" />
                    )}
                    <span className="sr-only">Send message</span>
                </Button>
            </div>
            <p className="mt-1.5 hidden px-1 text-[10.5px] text-muted-foreground/80 sm:block">
                Enter to send · Shift+Enter for new line
            </p>
        </form>
    );
}

export default AssistantComposer;
