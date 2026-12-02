<script setup lang="ts">
import { FileText, Loader2, Paperclip, Send, X } from 'lucide-vue-next';
import { ref, useTemplateRef } from 'vue';
import { Button } from '@/components/ui/button';
import { MAX_ASSISTANT_ATTACHMENTS } from '@/composables/useFarmwellAssistant';
import type { PendingAssistantAttachment } from '@/composables/useFarmwellAssistant';

const props = defineProps<{
    modelValue: string;
    pendingAttachments: PendingAssistantAttachment[];
    pendingApprovalsCount: number;
    streaming: boolean;
    canSend: boolean;
}>();

const emit = defineEmits<{
    'update:modelValue': [value: string];
    submit: [];
    addFiles: [files: FileList | File[]];
    removeAttachment: [id: string];
}>();

const fileInput = useTemplateRef<HTMLInputElement>('fileInput');
const isDragging = ref(false);

function formatFileSize(bytes: number): string {
    if (bytes < 1024) {
        return `${bytes} B`;
    }

    if (bytes < 1024 * 1024) {
        return `${(bytes / 1024).toFixed(0)} KB`;
    }

    return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}

function openFilePicker(): void {
    fileInput.value?.click();
}

function handleFileChange(event: Event): void {
    const target = event.target as HTMLInputElement;

    if (target.files && target.files.length > 0) {
        emit('addFiles', target.files);
    }

    target.value = '';
}

function handlePaste(event: ClipboardEvent): void {
    const files = event.clipboardData?.files;

    if (files && files.length > 0) {
        emit('addFiles', files);
    }
}

function handleDragOver(event: DragEvent): void {
    if (props.streaming || props.pendingApprovalsCount > 0) {
        return;
    }

    event.preventDefault();
    isDragging.value = true;
}

function handleDragLeave(): void {
    isDragging.value = false;
}

function handleDrop(event: DragEvent): void {
    event.preventDefault();
    isDragging.value = false;

    if (props.streaming || props.pendingApprovalsCount > 0) {
        return;
    }

    const files = event.dataTransfer?.files;

    if (files && files.length > 0) {
        emit('addFiles', files);
    }
}

function handleComposerKeydown(event: KeyboardEvent): void {
    if (event.isComposing) {
        return;
    }

    if (event.key === 'Enter' && !event.shiftKey) {
        event.preventDefault();
        emit('submit');
    }
}
</script>

<template>
    <form
        class="border-t border-border/80 bg-background/95 p-3 pb-[calc(0.75rem+env(safe-area-inset-bottom))] backdrop-blur-xs"
        @submit.prevent="emit('submit')"
        @dragover="handleDragOver"
        @dragleave="handleDragLeave"
        @drop="handleDrop"
    >
        <p
            v-if="pendingApprovalsCount === 1"
            class="mb-2 text-xs text-amber-700 dark:text-amber-300"
        >
            Approve or decline the pending action above before sending another
            message.
        </p>

        <div
            v-if="pendingAttachments.length > 0"
            class="mb-2 flex flex-wrap gap-2"
            data-testid="assistant-pending-attachments"
        >
            <div
                v-for="item in pendingAttachments"
                :key="item.id"
                class="group relative flex items-center gap-2 rounded-lg border border-border/80 bg-card px-2 py-1.5 pr-7 text-xs shadow-2xs"
            >
                <img
                    v-if="item.kind === 'image' && item.previewUrl"
                    :src="item.previewUrl"
                    :alt="item.name"
                    class="size-8 rounded object-cover"
                />
                <FileText v-else class="size-4 shrink-0 text-primary" />
                <div class="max-w-36 min-w-0">
                    <p class="truncate font-medium text-foreground">
                        {{ item.name }}
                    </p>
                    <p class="text-[10px] text-muted-foreground">
                        {{ formatFileSize(item.size) }}
                    </p>
                </div>
                <button
                    type="button"
                    class="absolute top-1 right-1 rounded p-0.5 text-muted-foreground transition hover:bg-muted hover:text-foreground"
                    :aria-label="`Remove ${item.name}`"
                    @click="emit('removeAttachment', item.id)"
                >
                    <X class="size-3" />
                </button>
            </div>
        </div>

        <input
            ref="fileInput"
            type="file"
            multiple
            accept="image/jpeg,image/png,image/webp,image/gif,application/pdf,.csv,.txt"
            class="hidden"
            data-testid="assistant-file-input"
            @change="handleFileChange"
        />

        <div
            class="flex items-end gap-1.5 rounded-xl border bg-card/80 p-1.5 transition-colors focus-within:border-primary/50 focus-within:ring-2 focus-within:ring-primary/20"
            :class="
                isDragging
                    ? 'border-primary bg-primary/[0.06] ring-2 ring-primary/25'
                    : 'border-input'
            "
        >
            <Button
                type="button"
                variant="ghost"
                size="icon"
                class="shrink-0 rounded-lg text-muted-foreground hover:text-foreground"
                :title="`Attach image or document (max ${MAX_ASSISTANT_ATTACHMENTS})`"
                aria-label="Attach file"
                data-testid="assistant-attach-button"
                :disabled="
                    streaming ||
                    pendingApprovalsCount > 0 ||
                    pendingAttachments.length >= MAX_ASSISTANT_ATTACHMENTS
                "
                @click="openFilePicker"
            >
                <Paperclip class="size-4" />
            </Button>

            <textarea
                :value="modelValue"
                rows="2"
                placeholder="Ask Farmwell, attach a receipt, or request a change…"
                aria-label="Message Farmwell Assistant"
                class="min-h-10 flex-1 resize-none bg-transparent px-1.5 py-1.5 text-sm outline-none placeholder:text-muted-foreground disabled:cursor-not-allowed disabled:opacity-50"
                :disabled="streaming || pendingApprovalsCount > 0"
                @input="
                    emit(
                        'update:modelValue',
                        ($event.target as HTMLTextAreaElement).value,
                    )
                "
                @keydown="handleComposerKeydown"
                @paste="handlePaste"
            />

            <Button
                type="submit"
                size="icon"
                class="shrink-0 rounded-lg"
                :disabled="!canSend"
            >
                <Loader2 v-if="streaming" class="size-4 animate-spin" />
                <Send v-else class="size-4" />
                <span class="sr-only">Send message</span>
            </Button>
        </div>
    </form>
</template>
