import { Link, usePage } from '@inertiajs/react';
import { AlertTriangle, ArrowRight, Clock } from 'lucide-react';
import { routes } from '@/routes';

export function TrialBanner() {
    const page = usePage();
    const currentTeam = page.props.currentTeam;
    const billing = page.props.currentTeamFeatures?.billing;

    if (!currentTeam || page.props.platformAccess || !billing) {
        return null;
    }

    const isPastDue = billing.pastDue;
    const isTrialEndingSoon =
        billing.isTrialing && billing.trialDaysRemaining <= 14;

    if (!isPastDue && !isTrialEndingSoon) {
        return null;
    }

    const billingHref = routes.billing.show(currentTeam.slug);

    if (isPastDue) {
        return (
            <div
                role="alert"
                data-test="billing-past-due-banner"
                className="border-b border-rose-300 bg-rose-50 px-4 py-2.5 text-xs text-rose-950 sm:px-6 dark:border-rose-900 dark:bg-rose-950/50 dark:text-rose-100"
            >
                <div className="flex flex-wrap items-center justify-between gap-2">
                    <div className="flex items-center gap-2">
                        <AlertTriangle
                            className="size-4 shrink-0 text-rose-700 dark:text-rose-300"
                            aria-hidden="true"
                        />
                        <span className="font-medium">
                            Subscription payment is past due. Update your card
                            to keep paid features active without interruption.
                        </span>
                    </div>
                    <Link
                        href={billingHref}
                        className="inline-flex shrink-0 items-center gap-1 font-semibold text-rose-900 underline underline-offset-4 hover:text-rose-700 dark:text-rose-200 dark:hover:text-white"
                    >
                        Update billing
                        <ArrowRight className="size-3.5" aria-hidden="true" />
                    </Link>
                </div>
            </div>
        );
    }

    const daysLabel =
        billing.trialDaysRemaining === 1
            ? '1 day'
            : `${billing.trialDaysRemaining} days`;

    return (
        <div
            role="status"
            data-test="billing-trial-banner"
            className="border-b border-amber-300 bg-amber-50 px-4 py-2.5 text-xs text-amber-950 sm:px-6 dark:border-amber-800 dark:bg-amber-950/40 dark:text-amber-100"
        >
            <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="flex items-center gap-2">
                    <Clock
                        className="size-4 shrink-0 text-amber-700 dark:text-amber-300"
                        aria-hidden="true"
                    />
                    <span className="font-medium">
                        {billing.trialDaysRemaining <= 0
                            ? 'Your free trial ends today. Choose a plan to keep Pro and Investor features unlocked.'
                            : `${daysLabel} left in your free trial. Upgrade anytime to keep your team uninterrupted.`}
                    </span>
                </div>
                <Link
                    href={billingHref}
                    className="inline-flex shrink-0 items-center gap-1 font-semibold text-amber-950 underline underline-offset-4 hover:text-amber-700 dark:text-amber-200 dark:hover:text-white"
                >
                    View plans
                    <ArrowRight className="size-3.5" aria-hidden="true" />
                </Link>
            </div>
        </div>
    );
}

export default TrialBanner;
