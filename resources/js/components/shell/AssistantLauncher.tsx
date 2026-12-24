import { usePage } from '@inertiajs/react';
import { Sparkles } from 'lucide-react';
import { useState } from 'react';
import { AssistantQuickDrawer } from '@/components/assistant/AssistantQuickDrawer';
import { Button } from '@/components/ui/button';

function AssistantLauncherTrigger() {
    const [open, setOpen] = useState(false);

    return (
        <div className="shrink-0" data-slot="farmwell-assistant">
            <Button
                type="button"
                variant="ghost"
                size="sm"
                aria-label="Ask Farmwell"
                title="Ask Farmwell"
                aria-expanded={open}
                className="relative min-h-11 min-w-11 gap-1.5 px-2 md:min-h-9"
                data-testid="open-farmwell-assistant"
                onClick={() => setOpen(true)}
            >
                <Sparkles className="size-4" aria-hidden="true" />
                <span>Ask</span>
            </Button>
            <AssistantQuickDrawer open={open} onOpenChange={setOpen} />
        </div>
    );
}

export function AssistantLauncher() {
    const page = usePage();
    const currentTeam = page.props.currentTeam;
    const allowsAssistant =
        page.props.currentTeamFeatures?.plan?.allowsAssistant === true;

    if (
        !currentTeam ||
        page.props.platformAccess ||
        !allowsAssistant ||
        page.component === 'assistant/Index'
    ) {
        return null;
    }

    const scopeKey = [
        currentTeam.slug,
        page.props.auth?.user?.id ?? '',
        page.props.platformImpersonation?.id ?? '',
    ].join(':');

    return <AssistantLauncherTrigger key={scopeKey} />;
}

export default AssistantLauncher;
