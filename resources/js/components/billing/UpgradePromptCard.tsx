import { Link, router, usePage } from '@inertiajs/react';
import { ArrowRight, Sparkles } from 'lucide-react';
import { useState } from 'react';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Spinner } from '@/components/ui/spinner';
import { cn } from '@/lib/utils';
import { routes } from '@/routes';

export type UpgradePromptCardProps = {
    title: string;
    description: string;
    requiredPlan: 'pro' | 'investor';
    teamSlug: string;
    className?: string;
    dataTest?: string;
};

const planLabels: Record<'pro' | 'investor', string> = {
    pro: 'Pro Farm',
    investor: 'Investor / Pilot',
};

export function UpgradePromptCard({
    title,
    description,
    requiredPlan,
    teamSlug,
    className,
    dataTest,
}: UpgradePromptCardProps) {
    const page = usePage();
    const billing = page.props.currentTeamFeatures?.billing;
    const canManageSettings =
        page.props.currentTeamPermissions?.canManageSettings === true &&
        !page.props.platformAccess &&
        !page.props.platformImpersonation;
    const [startingTrial, setStartingTrial] = useState(false);

    const canStartTrial =
        canManageSettings &&
        Boolean(teamSlug) &&
        !billing?.hasUsedTrial &&
        !billing?.isTrialing &&
        (billing?.effectivePlan ?? 'starter') === 'starter';

    const startTrial = () => {
        if (!teamSlug) {
            return;
        }

        setStartingTrial(true);
        router.post(
            routes.billing.trial(teamSlug),
            { plan: requiredPlan },
            {
                preserveScroll: true,
                onFinish: () => setStartingTrial(false),
            },
        );
    };

    return (
        <section
            data-test={dataTest}
            className={cn(
                'flex flex-col gap-4 rounded-xl border border-amber-300/80 bg-amber-50/70 p-4 text-amber-950 sm:flex-row sm:items-center sm:justify-between sm:p-5 dark:border-amber-800/70 dark:bg-amber-950/30 dark:text-amber-100',
                className,
            )}
        >
            <div className="space-y-1.5">
                <div className="flex flex-wrap items-center gap-2">
                    <Sparkles
                        className="size-4 shrink-0 text-amber-700 dark:text-amber-300"
                        aria-hidden="true"
                    />
                    <h3 className="text-sm font-semibold sm:text-base">
                        {title}
                    </h3>
                    <Badge
                        variant="outline"
                        className="border-amber-400/80 bg-white/70 text-amber-950 dark:border-amber-700 dark:bg-amber-950/60 dark:text-amber-100"
                    >
                        {planLabels[requiredPlan]}
                    </Badge>
                </div>
                <p className="max-w-2xl text-sm text-amber-900/90 dark:text-amber-100/85">
                    {description}
                </p>
            </div>

            {teamSlug && (
                <div className="flex shrink-0 flex-wrap items-center gap-2">
                    {canStartTrial && (
                        <Button
                            type="button"
                            size="sm"
                            disabled={startingTrial}
                            className="min-h-10 sm:min-h-9"
                            onClick={startTrial}
                        >
                            {startingTrial && <Spinner />}
                            Start 60-day free trial
                        </Button>
                    )}
                    <Button
                        asChild
                        variant={canStartTrial ? 'outline' : 'default'}
                        size="sm"
                        className={cn(
                            'min-h-10 sm:min-h-9',
                            canStartTrial &&
                                'border-amber-400/80 bg-white/80 text-amber-950 hover:bg-white dark:border-amber-700 dark:bg-amber-950/60 dark:text-amber-100 dark:hover:bg-amber-900/60',
                        )}
                    >
                        <Link href={routes.billing.show(teamSlug)}>
                            View plans &amp; billing
                            <ArrowRight
                                className="ml-1 size-3.5"
                                aria-hidden="true"
                            />
                        </Link>
                    </Button>
                </div>
            )}
        </section>
    );
}

export default UpgradePromptCard;
