import { router } from '@inertiajs/react';
import { Check, Copy, ExternalLink, MessageSquare, Unlink } from 'lucide-react';
import { useState } from 'react';
import { Heading } from '@/components/common/Heading';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { cn } from '@/lib/utils';
import { routes } from '@/routes';

export type WhatsappVoiceReplyMode = 'auto' | 'always' | 'off';
export type WhatsappVoicePreference = 'female' | 'male';

export type WhatsappAssistantStatus = {
    enabled: boolean;
    linked: boolean;
    maskedPhone: string | null;
    displayPhone: string | null;
    pendingLinkCode: string | null;
    pendingLinkExpiresAt: string | null;
    voiceReplyMode?: WhatsappVoiceReplyMode;
    voicePreference?: string;
};

const VOICE_REPLY_MODE_OPTIONS: Array<{
    value: WhatsappVoiceReplyMode;
    label: string;
    description: string;
}> = [
    {
        value: 'auto',
        label: 'Voice notes only',
        description:
            'Replies with audio only when you send a WhatsApp voice note.',
    },
    {
        value: 'always',
        label: 'Always',
        description: 'Includes a spoken audio reply on every message.',
    },
    {
        value: 'off',
        label: 'Text only',
        description: 'Always replies with text messages only.',
    },
];

const VOICE_PREFERENCE_OPTIONS: Array<{
    value: WhatsappVoicePreference;
    label: string;
}> = [
    { value: 'female', label: 'Female' },
    { value: 'male', label: 'Male' },
];

export type WhatsappAssistantSettingsProps = {
    status: WhatsappAssistantStatus;
};

export function WhatsappAssistantSettings({
    status,
}: WhatsappAssistantSettingsProps) {
    const [processing, setProcessing] = useState(false);
    const [copied, setCopied] = useState(false);

    if (!status.enabled) {
        return null;
    }

    const openWhatsappHref = (() => {
        const phone = status.displayPhone;

        if (!phone) {
            return null;
        }

        if (status.pendingLinkCode) {
            return `https://wa.me/${phone}?text=${encodeURIComponent(`LINK ${status.pendingLinkCode}`)}`;
        }

        return `https://wa.me/${phone}`;
    })();

    const requestLinkCode = () => {
        setProcessing(true);
        router.post(
            routes.settings.whatsappAssistant.linkCode(),
            {},
            {
                preserveScroll: true,
                onFinish: () => setProcessing(false),
            },
        );
    };

    const voiceReplyMode: WhatsappVoiceReplyMode =
        status.voiceReplyMode ?? 'auto';
    const voicePreference: string = status.voicePreference ?? 'female';
    const activeModeOption =
        VOICE_REPLY_MODE_OPTIONS.find(
            (option) => option.value === voiceReplyMode,
        ) ?? VOICE_REPLY_MODE_OPTIONS[0];

    const disconnect = () => {
        setProcessing(true);
        router.delete(routes.settings.whatsappAssistant.destroy(), {
            preserveScroll: true,
            onFinish: () => setProcessing(false),
        });
    };

    const updatePreferences = (
        nextMode: WhatsappVoiceReplyMode,
        nextVoice?: WhatsappVoicePreference,
    ) => {
        if (
            processing ||
            (nextMode === voiceReplyMode &&
                (nextVoice === undefined || nextVoice === voicePreference))
        ) {
            return;
        }

        const payload: {
            voice_reply_mode: WhatsappVoiceReplyMode;
            voice_preference?: WhatsappVoicePreference;
        } = {
            voice_reply_mode: nextMode,
        };

        if (nextVoice !== undefined) {
            payload.voice_preference = nextVoice;
        }

        setProcessing(true);
        router.patch(routes.settings.whatsappAssistant.preferences(), payload, {
            preserveScroll: true,
            onFinish: () => setProcessing(false),
        });
    };

    const copyCode = async () => {
        if (!status.pendingLinkCode || !navigator.clipboard) {
            return;
        }

        await navigator.clipboard.writeText(`LINK ${status.pendingLinkCode}`);
        setCopied(true);
        setTimeout(() => {
            setCopied(false);
        }, 1800);
    };

    return (
        <div className="space-y-4">
            <Heading
                variant="small"
                title="WhatsApp Assistant"
                description="Chat with Farmwell Assistant on WhatsApp using text, receipt photos, PDFs, and voice notes"
            />

            <div
                className="rounded-xl border border-border/80 bg-card/80 p-4 shadow-2xs"
                data-testid="whatsapp-assistant-settings"
            >
                {status.linked ? (
                    <div>
                        <div className="flex flex-wrap items-center justify-between gap-3">
                            <div className="flex items-center gap-2.5">
                                <div className="flex size-9 items-center justify-center rounded-lg bg-emerald-500/12 text-emerald-600 dark:text-emerald-400">
                                    <MessageSquare
                                        className="size-4"
                                        aria-hidden="true"
                                    />
                                </div>
                                <div>
                                    <div className="flex items-center gap-2">
                                        <span className="text-sm font-medium">
                                            Connected
                                        </span>
                                        <Badge
                                            variant="outline"
                                            className="border-emerald-500/30 bg-emerald-500/10 text-[11px] text-emerald-700 dark:text-emerald-300"
                                        >
                                            Active
                                        </Badge>
                                    </div>
                                    {status.maskedPhone && (
                                        <p className="text-xs text-muted-foreground">
                                            {status.maskedPhone}
                                        </p>
                                    )}
                                </div>
                            </div>

                            <div className="flex flex-wrap items-center gap-2">
                                {openWhatsappHref && (
                                    <Button
                                        asChild
                                        variant="outline"
                                        size="sm"
                                        className="gap-1.5"
                                    >
                                        <a
                                            href={openWhatsappHref}
                                            target="_blank"
                                            rel="noopener noreferrer"
                                        >
                                            <ExternalLink
                                                className="size-3.5"
                                                aria-hidden="true"
                                            />
                                            <span>Open in WhatsApp</span>
                                        </a>
                                    </Button>
                                )}
                                <Button
                                    type="button"
                                    variant="ghost"
                                    size="sm"
                                    className="gap-1.5 text-muted-foreground hover:text-destructive"
                                    disabled={processing}
                                    onClick={disconnect}
                                >
                                    <Unlink
                                        className="size-3.5"
                                        aria-hidden="true"
                                    />
                                    <span>Disconnect</span>
                                </Button>
                            </div>
                        </div>

                        <div className="mt-3.5 flex flex-col gap-3 border-t border-border/60 pt-3.5">
                            <div className="flex flex-wrap items-start justify-between gap-3">
                                <div className="flex flex-col gap-0.5">
                                    <p className="text-sm font-medium">
                                        Voice replies
                                    </p>
                                    <p className="text-xs text-muted-foreground">
                                        {activeModeOption.description}
                                    </p>
                                </div>

                                <div
                                    role="group"
                                    aria-label="Voice replies"
                                    className="inline-flex flex-wrap items-center gap-1 rounded-lg border border-border/70 bg-muted/40 p-0.5"
                                >
                                    {VOICE_REPLY_MODE_OPTIONS.map((option) => {
                                        const isActive =
                                            voiceReplyMode === option.value;

                                        return (
                                            <Button
                                                key={option.value}
                                                type="button"
                                                variant={
                                                    isActive
                                                        ? 'secondary'
                                                        : 'ghost'
                                                }
                                                size="sm"
                                                disabled={processing}
                                                aria-pressed={isActive}
                                                data-testid={`whatsapp-voice-mode-${option.value}`}
                                                className={cn(
                                                    'h-7 px-2.5 text-xs',
                                                    isActive
                                                        ? 'bg-background text-foreground shadow-2xs hover:bg-background'
                                                        : 'text-muted-foreground hover:text-foreground',
                                                )}
                                                onClick={() =>
                                                    updatePreferences(
                                                        option.value,
                                                    )
                                                }
                                            >
                                                {option.label}
                                            </Button>
                                        );
                                    })}
                                </div>
                            </div>

                            {voiceReplyMode !== 'off' && (
                                <div className="flex flex-wrap items-center justify-between gap-3">
                                    <p className="text-sm font-medium">Voice</p>

                                    <div
                                        role="group"
                                        aria-label="Voice preference"
                                        className="inline-flex items-center gap-1 rounded-lg border border-border/70 bg-muted/40 p-0.5"
                                    >
                                        {VOICE_PREFERENCE_OPTIONS.map(
                                            (option) => {
                                                const isActive =
                                                    voicePreference ===
                                                    option.value;

                                                return (
                                                    <Button
                                                        key={option.value}
                                                        type="button"
                                                        variant={
                                                            isActive
                                                                ? 'secondary'
                                                                : 'ghost'
                                                        }
                                                        size="sm"
                                                        disabled={processing}
                                                        aria-pressed={isActive}
                                                        data-testid={`whatsapp-voice-preference-${option.value}`}
                                                        className={cn(
                                                            'h-7 px-3 text-xs',
                                                            isActive
                                                                ? 'bg-background text-foreground shadow-2xs hover:bg-background'
                                                                : 'text-muted-foreground hover:text-foreground',
                                                        )}
                                                        onClick={() =>
                                                            updatePreferences(
                                                                voiceReplyMode,
                                                                option.value,
                                                            )
                                                        }
                                                    >
                                                        {option.label}
                                                    </Button>
                                                );
                                            },
                                        )}
                                    </div>
                                </div>
                            )}
                        </div>
                    </div>
                ) : (
                    <div className="space-y-4">
                        <p className="text-sm text-muted-foreground">
                            Generate a one-time 6-digit code and send{' '}
                            <code className="rounded bg-muted px-1 py-0.5 text-xs">
                                LINK &lt;code&gt;
                            </code>{' '}
                            to the Farmwell WhatsApp bot to connect your
                            account.
                        </p>

                        {status.pendingLinkCode && (
                            <div className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-primary/25 bg-primary/[0.05] px-3.5 py-2.5">
                                <div className="space-y-0.5">
                                    <p className="text-xs text-muted-foreground">
                                        Send this message on WhatsApp (expires
                                        in 10 min):
                                    </p>
                                    <p
                                        className="font-mono text-base font-semibold tracking-wider text-foreground"
                                        data-testid="whatsapp-link-code"
                                    >
                                        LINK {status.pendingLinkCode}
                                    </p>
                                </div>
                                <div className="flex items-center gap-2">
                                    <Button
                                        type="button"
                                        variant="outline"
                                        size="sm"
                                        className="gap-1.5"
                                        onClick={() => {
                                            void copyCode();
                                        }}
                                    >
                                        {copied ? (
                                            <Check
                                                className="size-3.5 text-emerald-600"
                                                aria-hidden="true"
                                            />
                                        ) : (
                                            <Copy
                                                className="size-3.5"
                                                aria-hidden="true"
                                            />
                                        )}
                                        <span>
                                            {copied ? 'Copied' : 'Copy'}
                                        </span>
                                    </Button>
                                    {openWhatsappHref && (
                                        <Button
                                            asChild
                                            size="sm"
                                            className="gap-1.5"
                                        >
                                            <a
                                                href={openWhatsappHref}
                                                target="_blank"
                                                rel="noopener noreferrer"
                                            >
                                                <ExternalLink
                                                    className="size-3.5"
                                                    aria-hidden="true"
                                                />
                                                <span>Open WhatsApp</span>
                                            </a>
                                        </Button>
                                    )}
                                </div>
                            </div>
                        )}

                        <Button
                            type="button"
                            variant="outline"
                            size="sm"
                            disabled={processing}
                            data-testid="generate-whatsapp-link-code"
                            onClick={requestLinkCode}
                        >
                            {status.pendingLinkCode
                                ? 'Generate new link code'
                                : 'Generate 6-digit link code'}
                        </Button>
                    </div>
                )}
            </div>
        </div>
    );
}

export default WhatsappAssistantSettings;
