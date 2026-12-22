import { Link, usePage } from '@inertiajs/react';
import { Sparkles } from 'lucide-react';
import { buttonVariants } from '@/components/ui/button';
import { cn } from '@/lib/utils';
import { routes } from '@/routes';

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

    return (
        <div className="shrink-0" data-slot="farmwell-assistant">
            <Link
                href={routes.assistant.index(currentTeam.slug)}
                aria-label="Ask Farmwell"
                title="Ask Farmwell"
                className={cn(
                    buttonVariants({ variant: 'ghost', size: 'sm' }),
                    'relative min-h-11 min-w-11 gap-1.5 px-2 md:min-h-9',
                )}
                data-testid="open-farmwell-assistant"
            >
                <Sparkles className="size-4" aria-hidden="true" />
                <span>Ask</span>
            </Link>
        </div>
    );
}

export default AssistantLauncher;
