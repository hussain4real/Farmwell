import { router } from '@inertiajs/react';
import { Check, Copy, ExternalLink, MessageSquare, Unlink } from 'lucide-react';
import { useState } from 'react';
import { Heading } from '@/components/common/Heading';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { routes } from '@/routes';

export type WhatsappAssistantStatus = {
    enabled: boolean;
    linked: boolean;
    maskedPhone: string | null;
    displayPhone: string | null;
    pendingLinkCode: string | null;
    pendingLinkExpiresAt: string | null;
};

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

    const disconnect = () => {
        setProcessing(true);
        router.delete(routes.settings.whatsappAssistant.destroy(), {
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
