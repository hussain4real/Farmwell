<script setup lang="ts">
import { router } from '@inertiajs/vue3';
import {
    Check,
    Copy,
    ExternalLink,
    MessageSquare,
    Unlink,
} from 'lucide-vue-next';
import { computed, ref } from 'vue';
import Heading from '@/components/Heading.vue';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import {
    destroy as disconnectWhatsappAssistant,
    linkCode as generateWhatsappLinkCode,
} from '@/routes/settings/whatsapp-assistant';

export type WhatsappAssistantStatus = {
    enabled: boolean;
    linked: boolean;
    maskedPhone: string | null;
    displayPhone: string | null;
    pendingLinkCode: string | null;
    pendingLinkExpiresAt: string | null;
};

const props = defineProps<{
    status: WhatsappAssistantStatus;
}>();

const processing = ref(false);
const copied = ref(false);

const openWhatsappHref = computed(() => {
    const phone = props.status.displayPhone;

    if (!phone) {
        return null;
    }

    if (props.status.pendingLinkCode) {
        return `https://wa.me/${phone}?text=${encodeURIComponent(`LINK ${props.status.pendingLinkCode}`)}`;
    }

    return `https://wa.me/${phone}`;
});

function requestLinkCode(): void {
    processing.value = true;
    router.post(
        generateWhatsappLinkCode().url,
        {},
        {
            preserveScroll: true,
            onFinish: () => {
                processing.value = false;
            },
        },
    );
}

function disconnect(): void {
    processing.value = true;
    router.delete(disconnectWhatsappAssistant().url, {
        preserveScroll: true,
        onFinish: () => {
            processing.value = false;
        },
    });
}

async function copyCode(): Promise<void> {
    if (!props.status.pendingLinkCode || !navigator.clipboard) {
        return;
    }

    await navigator.clipboard.writeText(`LINK ${props.status.pendingLinkCode}`);
    copied.value = true;
    setTimeout(() => {
        copied.value = false;
    }, 1800);
}
</script>

<template>
    <div v-if="status.enabled" class="space-y-4">
        <Heading
            variant="small"
            title="WhatsApp Assistant"
            description="Chat with Farmwell Assistant on WhatsApp using text, receipt photos, PDFs, and voice notes"
        />

        <div
            class="rounded-xl border border-border/80 bg-card/80 p-4 shadow-2xs"
            data-testid="whatsapp-assistant-settings"
        >
            <div
                v-if="status.linked"
                class="flex flex-wrap items-center justify-between gap-3"
            >
                <div class="flex items-center gap-2.5">
                    <div
                        class="flex size-9 items-center justify-center rounded-lg bg-emerald-500/12 text-emerald-600 dark:text-emerald-400"
                    >
                        <MessageSquare class="size-4" />
                    </div>
                    <div>
                        <div class="flex items-center gap-2">
                            <span class="text-sm font-medium"> Connected </span>
                            <Badge
                                variant="outline"
                                class="border-emerald-500/30 bg-emerald-500/10 text-[11px] text-emerald-700 dark:text-emerald-300"
                            >
                                Active
                            </Badge>
                        </div>
                        <p
                            v-if="status.maskedPhone"
                            class="text-xs text-muted-foreground"
                        >
                            {{ status.maskedPhone }}
                        </p>
                    </div>
                </div>

                <div class="flex flex-wrap items-center gap-2">
                    <Button
                        v-if="openWhatsappHref"
                        as="a"
                        :href="openWhatsappHref"
                        target="_blank"
                        rel="noopener noreferrer"
                        variant="outline"
                        size="sm"
                        class="gap-1.5"
                    >
                        <ExternalLink class="size-3.5" />
                        <span>Open in WhatsApp</span>
                    </Button>
                    <Button
                        type="button"
                        variant="ghost"
                        size="sm"
                        class="gap-1.5 text-muted-foreground hover:text-destructive"
                        :disabled="processing"
                        @click="disconnect"
                    >
                        <Unlink class="size-3.5" />
                        <span>Disconnect</span>
                    </Button>
                </div>
            </div>

            <div v-else class="space-y-4">
                <p class="text-sm text-muted-foreground">
                    Generate a one-time 6-digit code and send
                    <code class="rounded bg-muted px-1 py-0.5 text-xs"
                        >LINK &lt;code&gt;</code
                    >
                    to the Farmwell WhatsApp bot to connect your account.
                </p>

                <div
                    v-if="status.pendingLinkCode"
                    class="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-primary/25 bg-primary/[0.05] px-3.5 py-2.5"
                >
                    <div class="space-y-0.5">
                        <p class="text-xs text-muted-foreground">
                            Send this message on WhatsApp (expires in 10 min):
                        </p>
                        <p
                            class="font-mono text-base font-semibold tracking-wider text-foreground"
                            data-testid="whatsapp-link-code"
                        >
                            LINK {{ status.pendingLinkCode }}
                        </p>
                    </div>
                    <div class="flex items-center gap-2">
                        <Button
                            type="button"
                            variant="outline"
                            size="sm"
                            class="gap-1.5"
                            @click="copyCode"
                        >
                            <Check
                                v-if="copied"
                                class="size-3.5 text-emerald-600"
                            />
                            <Copy v-else class="size-3.5" />
                            <span>{{ copied ? 'Copied' : 'Copy' }}</span>
                        </Button>
                        <Button
                            v-if="openWhatsappHref"
                            as="a"
                            :href="openWhatsappHref"
                            target="_blank"
                            rel="noopener noreferrer"
                            size="sm"
                            class="gap-1.5"
                        >
                            <ExternalLink class="size-3.5" />
                            <span>Open WhatsApp</span>
                        </Button>
                    </div>
                </div>

                <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    :disabled="processing"
                    data-testid="generate-whatsapp-link-code"
                    @click="requestLinkCode"
                >
                    {{
                        status.pendingLinkCode
                            ? 'Generate new link code'
                            : 'Generate 6-digit link code'
                    }}
                </Button>
            </div>
        </div>
    </div>
</template>
