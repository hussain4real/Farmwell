import { Link, usePage } from '@inertiajs/react';
import { ArrowRight, Sparkles } from 'lucide-react';
import { useState } from 'react';
import { AssistantQuickDrawer } from '@/components/assistant/AssistantQuickDrawer';
import { Button } from '@/components/ui/button';
import {
    Popover,
    PopoverContent,
    PopoverTrigger,
} from '@/components/ui/popover';
import { routes } from '@/routes';
import type { WorkspaceBillingSummary } from '@/types';

type AssistantLauncherTriggerProps = {
    teamSlug: string;
    canUseAssistant: boolean;
    billing?: WorkspaceBillingSummary;
};

function AssistantLauncherTrigger({
    teamSlug,
    canUseAssistant,
    billing,
}: AssistantLauncherTriggerProps) {
    const [open, setOpen] = useState(false);
    const isStarter = billing?.effectivePlan === 'starter';
    const remainingPrompts = isStarter
        ? Math.max(0, billing.starterAiLimit - billing.starterAiUsed)
        : null;
    const triggerTitle =
        isStarter && remainingPrompts !== null
            ? `Ask Farmwell (${remainingPrompts} left this month)`
            : 'Ask Farmwell';

    if (isStarter && !canUseAssistant) {
        return (
            <div className="shrink-0" data-slot="farmwell-assistant">
                <Popover open={open} onOpenChange={setOpen}>
                    <PopoverTrigger asChild>
                        <Button
                            type="button"
                            variant="ghost"
                            size="sm"
                            aria-label="Ask Farmwell"
                            title={`Ask Farmwell (${billing.starterAiUsed}/${billing.starterAiLimit} monthly prompts used)`}
                            aria-expanded={open}
                            className="relative min-h-11 min-w-11 gap-1.5 px-2 md:min-h-9"
                            data-testid="open-farmwell-assistant"
                        >
                            <Sparkles className="size-4" aria-hidden="true" />
                            <span>Ask</span>
                            <span className="rounded-full bg-amber-100 px-1.5 py-0.5 text-[10px] font-semibold text-amber-900 tabular-nums dark:bg-amber-900/60 dark:text-amber-200">
                                0 left
                            </span>
                        </Button>
                    </PopoverTrigger>
                    <PopoverContent align="end" className="w-80 space-y-3">
                        <div className="space-y-1">
                            <p className="text-sm font-semibold">
                                Monthly Starter AI limit reached
                            </p>
                            <p className="text-xs leading-relaxed text-muted-foreground">
                                You have used all {billing.starterAiLimit} free
                                Web AI Copilot prompts included on Starter this
                                month. Upgrade to Pro Farm or Investor / Pilot
                                for unlimited Web &amp; WhatsApp AI assistance.
                            </p>
                        </div>
                        <div className="flex flex-col gap-2">
                            <Button asChild size="sm" className="w-full">
                                <Link
                                    href={routes.billing.show(teamSlug)}
                                    onClick={() => setOpen(false)}
                                >
                                    View plans &amp; billing
                                    <ArrowRight
                                        className="ml-1.5 size-3.5"
                                        aria-hidden="true"
                                    />
                                </Link>
                            </Button>
                            <Button
                                asChild
                                size="sm"
                                variant="outline"
                                className="w-full"
                            >
                                <Link
                                    href={routes.assistant.index(teamSlug)}
                                    onClick={() => setOpen(false)}
                                >
                                    View past conversations
                                </Link>
                            </Button>
                        </div>
                    </PopoverContent>
                </Popover>
            </div>
        );
    }

    return (
        <div className="shrink-0" data-slot="farmwell-assistant">
            <Button
                type="button"
                variant="ghost"
                size="sm"
                aria-label="Ask Farmwell"
                title={triggerTitle}
                aria-expanded={open}
                className="relative min-h-11 min-w-11 gap-1.5 px-2 md:min-h-9"
                data-testid="open-farmwell-assistant"
                onClick={() => setOpen(true)}
            >
                <Sparkles className="size-4" aria-hidden="true" />
                <span>Ask</span>
                {isStarter && remainingPrompts !== null && (
                    <span
                        data-testid="assistant-remaining-prompts"
                        className="rounded-full bg-emerald-100 px-1.5 py-0.5 text-[10px] font-semibold text-emerald-900 tabular-nums dark:bg-emerald-900/60 dark:text-emerald-200"
                    >
                        {remainingPrompts} left
                    </span>
                )}
            </Button>
            <AssistantQuickDrawer open={open} onOpenChange={setOpen} />
        </div>
    );
}

export function AssistantLauncher() {
    const page = usePage();
    const currentTeam = page.props.currentTeam;
    const billing = page.props.currentTeamFeatures?.billing;
    const allowsAssistant =
        page.props.currentTeamFeatures?.plan?.allowsAssistant === true;
    const canUseAssistant = billing?.canUseAssistant ?? allowsAssistant;
    const isStarter = billing?.effectivePlan === 'starter';

    if (
        !currentTeam ||
        page.props.platformAccess ||
        (!canUseAssistant && !isStarter) ||
        page.component === 'assistant/Index'
    ) {
        return null;
    }

    const scopeKey = [
        currentTeam.slug,
        page.props.auth?.user?.id ?? '',
        page.props.platformImpersonation?.id ?? '',
    ].join(':');

    return (
        <AssistantLauncherTrigger
            key={scopeKey}
            teamSlug={currentTeam.slug}
            canUseAssistant={canUseAssistant}
            billing={billing}
        />
    );
}

export default AssistantLauncher;
