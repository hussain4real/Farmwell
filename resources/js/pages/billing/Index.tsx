import { Head, router, setLayoutProps, usePage } from '@inertiajs/react';
import {
    AlertTriangle,
    CalendarDays,
    Check,
    CreditCard,
    ExternalLink,
    Mail,
    MessageSquare,
    ShieldCheck,
    Sparkles,
    Tractor,
    Users,
} from 'lucide-react';
import type { FormEvent } from 'react';
import { useEffect, useMemo, useState } from 'react';
import { ConfirmDialog, DateDisplay, PageHero } from '@/components/common';
import { InputError } from '@/components/common/InputError';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import {
    Card,
    CardContent,
    CardDescription,
    CardFooter,
    CardHeader,
    CardTitle,
} from '@/components/ui/card';
import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogFooter,
    DialogHeader,
    DialogTitle,
} from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Spinner } from '@/components/ui/spinner';
import { formatCurrency } from '@/lib/currency';
import { cn } from '@/lib/utils';
import { routes } from '@/routes';
import type {
    BillingTransactionItem,
    PublicPlanPrice,
    PublicPricingCatalog,
    WorkspaceBillingSummary,
} from '@/types';

type BillingUsage = {
    farms: number;
    maxFarms: number | null;
    seats: number;
    maxMembers: number | null;
    starterAiUsed: number;
    starterAiLimit: number;
};

type BillingSubscription = {
    status: string;
    billingInterval: string | null;
    currentPeriodStart: string | null;
    currentPeriodEnd: string | null;
    trialEndsAt: string | null;
    canceledAt: string | null;
    hasPaystackSubscription: boolean;
    billingEmail: string | null;
};

type BillingIndexProps = {
    entitlement: WorkspaceBillingSummary;
    pricing: PublicPricingCatalog;
    usage: BillingUsage;
    subscription: BillingSubscription | null;
    transactions: BillingTransactionItem[];
    defaultBillingEmail: string | null;
    canManageBilling: boolean;
};

const PLAN_FEATURES: Record<'starter' | 'pro' | 'investor', string[]> = {
    starter: [
        '1 active farm (sample farm excluded)',
        'Up to 2 email team members',
        'Poultry, crop & fish daily logs + stock control',
        '5 Web AI Copilot prompts/month',
        'Offline-capable mobile PWA',
    ],
    pro: [
        'Unlimited active farms & team members',
        'Web + WhatsApp AI Copilot',
        'SMS phone OTP worker invitations',
        'Excel exports',
        'Daily operational alerts & WhatsApp intake triage',
    ],
    investor: [
        'Everything in Pro Farm included',
        'Investor Transparency Mode & portal agreements',
        'Review-gated AI Summaries',
        'Funding phases & threshold approvals',
        'Capital-first PDF statements & payout waterfalls',
    ],
};

function formatPlanLabel(key: string): string {
    switch (key) {
        case 'pro':
            return 'Pro Farm';
        case 'investor':
            return 'Investor / Pilot';
        case 'starter':
            return 'Starter (Free)';
        default:
            return key;
    }
}

function formatPlanPrice(amountMinor: number, currency = 'NGN'): string {
    if (amountMinor === 0) {
        return '₦0';
    }

    if (currency === 'NGN' && amountMinor % 100 === 0) {
        return `₦${Math.round(amountMinor / 100).toLocaleString('en-US')}`;
    }

    return formatCurrency((amountMinor / 100).toFixed(2), currency);
}

function formatStatusLabel(status: string): string {
    switch (status) {
        case 'trialing':
            return 'Free trial';
        case 'active':
            return 'Active';
        case 'non_renewing':
            return 'Non-renewing';
        case 'past_due':
            return 'Past due';
        case 'canceled':
            return 'Canceled';
        case 'expired':
            return 'Expired';
        case 'free':
            return 'Free';
        case 'succeeded':
            return 'Paid';
        case 'pending':
            return 'Pending';
        case 'failed':
            return 'Failed';
        default:
            return status.replace(/_/g, ' ');
    }
}

function statusBadgeVariant(
    status: string,
): 'default' | 'secondary' | 'destructive' | 'outline' {
    switch (status) {
        case 'active':
        case 'succeeded':
            return 'default';
        case 'past_due':
        case 'failed':
            return 'destructive';
        case 'trialing':
        case 'non_renewing':
        case 'pending':
            return 'secondary';
        default:
            return 'outline';
    }
}

function isPlanHigher(
    candidate: 'starter' | 'pro' | 'investor',
    current: 'starter' | 'pro' | 'investor',
): boolean {
    const order = { starter: 0, pro: 1, investor: 2 };

    return order[candidate] > order[current];
}

export default function BillingIndex({
    entitlement,
    pricing,
    usage,
    subscription,
    transactions,
    defaultBillingEmail,
    canManageBilling,
}: BillingIndexProps) {
    const { currentTeam } = usePage().props;
    const teamSlug = currentTeam?.slug ?? '';
    const trialDaysTotal = Math.max(1, pricing.trialDays || 60);

    const [interval, setInterval] = useState<'monthly' | 'annual'>(
        entitlement.billingInterval === 'annual' ? 'annual' : 'monthly',
    );
    const [busyAction, setBusyAction] = useState<string | null>(null);
    const [emailDialogPlan, setEmailDialogPlan] = useState<
        'pro' | 'investor' | null
    >(null);
    const [billingEmailInput, setBillingEmailInput] = useState(
        defaultBillingEmail ?? '',
    );
    const [billingEmailError, setBillingEmailError] = useState<string | null>(
        null,
    );
    const [cancelDialogOpen, setCancelDialogOpen] = useState(false);

    useEffect(() => {
        setLayoutProps({
            breadcrumbs: [
                {
                    title: 'Dashboard',
                    href: teamSlug ? routes.dashboard(teamSlug) : '/',
                },
                {
                    title: 'Plan & Billing',
                    href: teamSlug ? routes.billing.show(teamSlug) : '/',
                },
            ],
        });
    }, [teamSlug]);

    const trialProgressElapsed = useMemo(() => {
        const remaining = Math.max(
            0,
            Math.min(trialDaysTotal, entitlement.trialDaysRemaining),
        );

        return trialDaysTotal - remaining;
    }, [entitlement.trialDaysRemaining, trialDaysTotal]);

    const canStartTrial =
        canManageBilling &&
        Boolean(teamSlug) &&
        !entitlement.hasUsedTrial &&
        entitlement.basePlan === 'starter' &&
        !entitlement.isTrialing;

    const handleStartTrial = (plan: 'pro' | 'investor' = 'investor') => {
        if (!teamSlug) {
            return;
        }

        setBusyAction(`trial:${plan}`);
        router.post(
            routes.billing.trial(teamSlug),
            { plan },
            {
                preserveScroll: true,
                onFinish: () => setBusyAction(null),
            },
        );
    };

    const submitCheckout = (plan: 'pro' | 'investor', email: string) => {
        if (!teamSlug) {
            return;
        }

        setBusyAction(`checkout:${plan}`);
        router.post(
            routes.billing.checkout(teamSlug),
            {
                plan,
                interval,
                email,
            },
            {
                preserveScroll: true,
                onSuccess: () => {
                    setEmailDialogPlan(null);
                    setBillingEmailError(null);
                },
                onError: (errors) => {
                    if (errors.email || errors.billing_email) {
                        setEmailDialogPlan(plan);
                        setBillingEmailError(
                            errors.email ?? errors.billing_email ?? null,
                        );
                    }
                },
                onFinish: () => setBusyAction(null),
            },
        );
    };

    const handleSubscribeClick = (plan: 'pro' | 'investor') => {
        const trimmed = (defaultBillingEmail ?? '').trim();

        if (!trimmed) {
            setBillingEmailInput('');
            setBillingEmailError(null);
            setEmailDialogPlan(plan);

            return;
        }

        submitCheckout(plan, trimmed);
    };

    const handleEmailDialogSubmit = (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();

        if (!emailDialogPlan) {
            return;
        }

        const trimmed = billingEmailInput.trim();

        if (!trimmed || !trimmed.includes('@')) {
            setBillingEmailError('Enter a valid billing email address.');

            return;
        }

        setBillingEmailError(null);
        submitCheckout(emailDialogPlan, trimmed);
    };

    const handleManageCard = () => {
        if (!teamSlug) {
            return;
        }

        setBusyAction('manage');
        router.post(
            routes.billing.manageLink(teamSlug),
            {},
            {
                preserveScroll: true,
                onFinish: () => setBusyAction(null),
            },
        );
    };

    const handleCancelSubscription = () => {
        if (!teamSlug) {
            return;
        }

        setBusyAction('cancel');
        router.post(
            routes.billing.cancel(teamSlug),
            {},
            {
                preserveScroll: true,
                onFinish: () => {
                    setBusyAction(null);
                    setCancelDialogOpen(false);
                },
            },
        );
    };

    const canCheckoutForInterval = (plan: PublicPlanPrice) => {
        if (!pricing.paystackEnabled) {
            return false;
        }

        if (interval === 'annual') {
            return plan.checkoutAvailableAnnual !== false;
        }

        return plan.checkoutAvailableMonthly !== false;
    };

    const farmMeterMax = usage.maxFarms ?? Math.max(usage.farms, 1);
    const seatMeterMax = usage.maxMembers ?? Math.max(usage.seats, 1);
    const aiMeterMax = Math.max(1, usage.starterAiLimit || 5);
    const showStarterAiMeter = entitlement.effectivePlan === 'starter';

    return (
        <div className="flex flex-1 flex-col gap-6 p-4 md:p-6">
            <Head title="Plan & Billing" />

            <PageHero
                eyebrow="Workspace Billing"
                title="Plan & Billing"
                description="Manage your workspace plan, free trial, usage limits, Paystack subscription, and invoice history."
                badges={
                    <Badge className="border-white/25 bg-white/15 text-white hover:bg-white/20">
                        {formatPlanLabel(entitlement.effectivePlan)}
                    </Badge>
                }
                actions={
                    canStartTrial ? (
                        <Button
                            type="button"
                            disabled={busyAction !== null}
                            className="bg-white text-[#1b4d3e] hover:bg-emerald-50"
                            onClick={() => handleStartTrial('investor')}
                        >
                            {busyAction === 'trial:investor' && <Spinner />}
                            Start {trialDaysTotal}-day free trial
                        </Button>
                    ) : subscription?.hasPaystackSubscription &&
                      canManageBilling &&
                      pricing.paystackEnabled ? (
                        <Button
                            type="button"
                            disabled={busyAction !== null}
                            className="bg-white text-[#1b4d3e] hover:bg-emerald-50"
                            onClick={handleManageCard}
                        >
                            {busyAction === 'manage' && <Spinner />}
                            <CreditCard
                                className="mr-1.5 size-4"
                                aria-hidden="true"
                            />
                            Update card on Paystack
                        </Button>
                    ) : undefined
                }
            />

            {entitlement.pastDue && (
                <div
                    role="alert"
                    className="flex flex-col gap-3 rounded-xl border border-rose-300 bg-rose-50 p-4 text-sm text-rose-950 sm:flex-row sm:items-center sm:justify-between dark:border-rose-900 dark:bg-rose-950/40 dark:text-rose-100"
                >
                    <div className="flex items-start gap-3">
                        <AlertTriangle
                            className="mt-0.5 size-5 shrink-0 text-rose-700 dark:text-rose-300"
                            aria-hidden="true"
                        />
                        <div>
                            <p className="font-semibold">
                                Payment past due — action required
                            </p>
                            <p className="mt-0.5 text-rose-900/90 dark:text-rose-100/85">
                                Your last renewal did not go through. Update
                                your payment method via Paystack to keep your
                                workspace features active.
                            </p>
                        </div>
                    </div>
                    {canManageBilling &&
                        subscription?.hasPaystackSubscription &&
                        pricing.paystackEnabled && (
                            <Button
                                type="button"
                                variant="destructive"
                                size="sm"
                                className="min-h-10 shrink-0 sm:min-h-9"
                                disabled={busyAction !== null}
                                onClick={handleManageCard}
                            >
                                {busyAction === 'manage' && <Spinner />}
                                Update payment method
                            </Button>
                        )}
                </div>
            )}

            <section className="grid gap-4 lg:grid-cols-3">
                <Card className="lg:col-span-2">
                    <CardHeader>
                        <div className="flex flex-wrap items-center justify-between gap-2">
                            <CardTitle className="flex items-center gap-2 text-lg">
                                <ShieldCheck
                                    className="size-5 text-primary"
                                    aria-hidden="true"
                                />
                                Current Plan:{' '}
                                {formatPlanLabel(entitlement.effectivePlan)}
                            </CardTitle>
                            <Badge
                                variant={statusBadgeVariant(entitlement.status)}
                            >
                                {formatStatusLabel(entitlement.status)}
                            </Badge>
                        </div>
                        <CardDescription>
                            {entitlement.isTrialing
                                ? 'Full-platform trial active — no payment card required.'
                                : entitlement.status === 'non_renewing'
                                  ? 'Auto-renewal is turned off; paid access remains active until the end of the current period.'
                                  : entitlement.status === 'active'
                                    ? 'Your workspace subscription is active.'
                                    : entitlement.effectivePlan === 'starter'
                                      ? `Free plan with 1 active farm, 2 email member seats, and ${usage.starterAiLimit} Web AI prompts/month.`
                                      : 'Paid workspace plan active.'}
                        </CardDescription>
                    </CardHeader>
                    <CardContent className="space-y-4">
                        {entitlement.isTrialing && (
                            <div className="space-y-2 rounded-xl border border-emerald-200 bg-emerald-50/70 p-4 dark:border-emerald-900 dark:bg-emerald-950/30">
                                <div className="flex flex-wrap items-center justify-between gap-2 text-sm">
                                    <span className="font-semibold text-emerald-950 dark:text-emerald-100">
                                        {trialDaysTotal}-day free trial progress
                                    </span>
                                    <span className="font-medium text-emerald-900 tabular-nums dark:text-emerald-200">
                                        {entitlement.trialDaysRemaining}{' '}
                                        {entitlement.trialDaysRemaining === 1
                                            ? 'day'
                                            : 'days'}{' '}
                                        remaining
                                    </span>
                                </div>
                                <progress
                                    aria-label="Free trial days elapsed"
                                    value={trialProgressElapsed}
                                    max={trialDaysTotal}
                                    className="block h-2 w-full appearance-none overflow-hidden rounded-full border-0 bg-emerald-200/70 dark:bg-emerald-900/70 [&::-moz-progress-bar]:rounded-full [&::-moz-progress-bar]:bg-emerald-700 dark:[&::-moz-progress-bar]:bg-emerald-400 [&::-webkit-progress-bar]:bg-transparent [&::-webkit-progress-value]:rounded-full [&::-webkit-progress-value]:bg-emerald-700 dark:[&::-webkit-progress-value]:bg-emerald-400"
                                />
                                {entitlement.trialEndsAt && (
                                    <p className="text-xs text-emerald-900/80 dark:text-emerald-200/80">
                                        Trial ends on{' '}
                                        <DateDisplay
                                            value={entitlement.trialEndsAt}
                                        />
                                        .
                                    </p>
                                )}
                            </div>
                        )}

                        {!entitlement.isTrialing &&
                            entitlement.currentPeriodEnd && (
                                <div className="flex flex-wrap items-center gap-2 rounded-xl border bg-muted/40 p-3.5 text-sm">
                                    <CalendarDays
                                        className="size-4 shrink-0 text-muted-foreground"
                                        aria-hidden="true"
                                    />
                                    <span>
                                        {entitlement.status === 'non_renewing'
                                            ? 'Access continues through '
                                            : 'Next renewal on '}
                                        <strong>
                                            <DateDisplay
                                                value={
                                                    entitlement.currentPeriodEnd
                                                }
                                            />
                                        </strong>
                                        {entitlement.billingInterval && (
                                            <span className="text-muted-foreground">
                                                {' '}
                                                ({
                                                    entitlement.billingInterval
                                                }{' '}
                                                billing)
                                            </span>
                                        )}
                                    </span>
                                </div>
                            )}

                        {subscription?.billingEmail && (
                            <p className="text-xs text-muted-foreground">
                                Billing email:{' '}
                                <span className="font-medium text-foreground">
                                    {subscription.billingEmail}
                                </span>
                            </p>
                        )}
                    </CardContent>
                    {subscription?.hasPaystackSubscription &&
                        canManageBilling && (
                            <CardFooter className="flex flex-wrap gap-2 border-t pt-4">
                                {pricing.paystackEnabled && (
                                    <Button
                                        type="button"
                                        variant="outline"
                                        size="sm"
                                        className="min-h-10 sm:min-h-9"
                                        disabled={busyAction !== null}
                                        onClick={handleManageCard}
                                    >
                                        {busyAction === 'manage' && <Spinner />}
                                        <ExternalLink
                                            className="mr-1.5 size-3.5"
                                            aria-hidden="true"
                                        />
                                        Update card on Paystack
                                    </Button>
                                )}
                                {entitlement.status !== 'non_renewing' &&
                                    entitlement.status !== 'canceled' &&
                                    !subscription.canceledAt && (
                                        <Button
                                            type="button"
                                            variant="ghost"
                                            size="sm"
                                            className="min-h-10 text-destructive hover:text-destructive sm:min-h-9"
                                            disabled={busyAction !== null}
                                            onClick={() =>
                                                setCancelDialogOpen(true)
                                            }
                                        >
                                            Cancel auto-renewal
                                        </Button>
                                    )}
                            </CardFooter>
                        )}
                </Card>

                <Card>
                    <CardHeader>
                        <CardTitle className="text-lg">
                            Workspace usage
                        </CardTitle>
                        <CardDescription>
                            Sample farms never count toward your limit.
                        </CardDescription>
                    </CardHeader>
                    <CardContent className="space-y-4">
                        <div className="space-y-1.5">
                            <div className="flex items-center justify-between gap-2 text-sm">
                                <span className="flex items-center gap-1.5 font-medium">
                                    <Tractor
                                        className="size-4 text-muted-foreground"
                                        aria-hidden="true"
                                    />
                                    Active farms
                                </span>
                                <span className="text-muted-foreground tabular-nums">
                                    {usage.farms} /{' '}
                                    {usage.maxFarms === null
                                        ? 'Unlimited'
                                        : usage.maxFarms}
                                </span>
                            </div>
                            <progress
                                aria-label="Active farms used"
                                value={
                                    usage.maxFarms === null
                                        ? 0
                                        : Math.min(usage.farms, farmMeterMax)
                                }
                                max={farmMeterMax}
                                className="block h-2 w-full appearance-none overflow-hidden rounded-full border-0 bg-muted [&::-moz-progress-bar]:rounded-full [&::-moz-progress-bar]:bg-primary [&::-webkit-progress-bar]:bg-transparent [&::-webkit-progress-value]:rounded-full [&::-webkit-progress-value]:bg-primary"
                            />
                        </div>

                        <div className="space-y-1.5">
                            <div className="flex items-center justify-between gap-2 text-sm">
                                <span className="flex items-center gap-1.5 font-medium">
                                    <Users
                                        className="size-4 text-muted-foreground"
                                        aria-hidden="true"
                                    />
                                    Team seats
                                </span>
                                <span className="text-muted-foreground tabular-nums">
                                    {usage.seats} /{' '}
                                    {usage.maxMembers === null
                                        ? 'Unlimited'
                                        : usage.maxMembers}
                                </span>
                            </div>
                            <progress
                                aria-label="Team seats used"
                                value={
                                    usage.maxMembers === null
                                        ? 0
                                        : Math.min(usage.seats, seatMeterMax)
                                }
                                max={seatMeterMax}
                                className="block h-2 w-full appearance-none overflow-hidden rounded-full border-0 bg-muted [&::-moz-progress-bar]:rounded-full [&::-moz-progress-bar]:bg-primary [&::-webkit-progress-bar]:bg-transparent [&::-webkit-progress-value]:rounded-full [&::-webkit-progress-value]:bg-primary"
                            />
                        </div>

                        {showStarterAiMeter && (
                            <div className="space-y-1.5">
                                <div className="flex items-center justify-between gap-2 text-sm">
                                    <span className="flex items-center gap-1.5 font-medium">
                                        <Sparkles
                                            className="size-4 text-muted-foreground"
                                            aria-hidden="true"
                                        />
                                        AI prompts (month)
                                    </span>
                                    <span className="text-muted-foreground tabular-nums">
                                        {usage.starterAiUsed} /{' '}
                                        {usage.starterAiLimit}
                                    </span>
                                </div>
                                <progress
                                    aria-label="Monthly Starter AI prompts used"
                                    value={Math.min(
                                        usage.starterAiUsed,
                                        aiMeterMax,
                                    )}
                                    max={aiMeterMax}
                                    className={cn(
                                        'block h-2 w-full appearance-none overflow-hidden rounded-full border-0 bg-muted [&::-moz-progress-bar]:rounded-full [&::-webkit-progress-bar]:bg-transparent [&::-webkit-progress-value]:rounded-full',
                                        usage.starterAiUsed >=
                                            usage.starterAiLimit
                                            ? '[&::-moz-progress-bar]:bg-destructive [&::-webkit-progress-value]:bg-destructive'
                                            : '[&::-moz-progress-bar]:bg-amber-600 [&::-webkit-progress-value]:bg-amber-600',
                                    )}
                                />
                            </div>
                        )}
                    </CardContent>
                </Card>
            </section>

            {!pricing.paystackEnabled && (
                <section className="flex flex-col gap-3 rounded-xl border border-dashed bg-muted/40 p-4 text-sm sm:flex-row sm:items-center sm:justify-between">
                    <div className="space-y-0.5">
                        <p className="font-semibold">
                            Billing checkout not yet configured
                        </p>
                        <p className="text-muted-foreground">
                            Online Paystack checkout is currently offline in
                            this environment. Reach out to our team to upgrade
                            or activate an invoice.
                        </p>
                    </div>
                    <div className="flex flex-wrap items-center gap-2">
                        <a
                            href={`mailto:${pricing.supportEmail}`}
                            className="inline-flex min-h-9 items-center gap-1.5 rounded-md border bg-background px-3 text-xs font-medium hover:bg-accent"
                        >
                            <Mail className="size-3.5" aria-hidden="true" />
                            {pricing.supportEmail}
                        </a>
                        {pricing.whatsappSalesUrl && (
                            <a
                                href={pricing.whatsappSalesUrl}
                                target="_blank"
                                rel="noopener noreferrer"
                                className="inline-flex min-h-9 items-center gap-1.5 rounded-md border bg-background px-3 text-xs font-medium hover:bg-accent"
                            >
                                <MessageSquare
                                    className="size-3.5"
                                    aria-hidden="true"
                                />
                                WhatsApp sales
                            </a>
                        )}
                    </div>
                </section>
            )}

            <section className="space-y-5">
                <div className="flex flex-col gap-3 sm:flex-row sm:items-end sm:justify-between">
                    <div>
                        <h2 className="text-xl font-semibold tracking-tight">
                            Choose a plan
                        </h2>
                        <p className="text-sm text-muted-foreground">
                            Subscriptions settle in Nigerian Naira (NGN) via
                            Paystack. USD figures are approximate references.
                        </p>
                    </div>

                    <div
                        role="group"
                        aria-label="Billing interval"
                        className="inline-flex w-fit items-center rounded-lg border bg-muted/60 p-1"
                    >
                        <button
                            type="button"
                            aria-pressed={interval === 'monthly'}
                            onClick={() => setInterval('monthly')}
                            className={cn(
                                'min-h-9 rounded-md px-3.5 text-sm font-medium transition-colors',
                                interval === 'monthly'
                                    ? 'bg-background text-foreground shadow-xs'
                                    : 'text-muted-foreground hover:text-foreground',
                            )}
                        >
                            Monthly
                        </button>
                        <button
                            type="button"
                            aria-pressed={interval === 'annual'}
                            onClick={() => setInterval('annual')}
                            className={cn(
                                'inline-flex min-h-9 items-center gap-2 rounded-md px-3.5 text-sm font-medium transition-colors',
                                interval === 'annual'
                                    ? 'bg-background text-foreground shadow-xs'
                                    : 'text-muted-foreground hover:text-foreground',
                            )}
                        >
                            <span>Annual</span>
                            <span className="rounded-full bg-emerald-100 px-2 py-0.5 text-[11px] font-semibold text-emerald-900 dark:bg-emerald-900/60 dark:text-emerald-200">
                                Save 17% — 2 months free
                            </span>
                        </button>
                    </div>
                </div>

                <div className="grid gap-4 lg:grid-cols-3">
                    {pricing.plans.map((plan) => {
                        const isCurrent =
                            entitlement.effectivePlan === plan.key;
                        const isCurrentPaid =
                            isCurrent &&
                            !entitlement.isTrialing &&
                            entitlement.status === 'active';
                        const priceMinor =
                            interval === 'annual'
                                ? plan.annualNgnMinor
                                : plan.monthlyNgnMinor;
                        const usdDisplay =
                            interval === 'annual'
                                ? plan.annualUsdDisplay
                                : plan.monthlyUsdDisplay;
                        const features = PLAN_FEATURES[plan.key] ?? [];
                        const canCheckout =
                            plan.key !== 'starter' &&
                            canManageBilling &&
                            canCheckoutForInterval(plan);

                        return (
                            <Card
                                key={plan.key}
                                className={cn(
                                    'flex flex-col',
                                    plan.popular &&
                                        'border-primary/60 shadow-sm ring-1 ring-primary/20',
                                )}
                            >
                                <CardHeader>
                                    <div className="flex flex-wrap items-center justify-between gap-2">
                                        <CardTitle className="text-lg">
                                            {plan.label}
                                        </CardTitle>
                                        <div className="flex items-center gap-1.5">
                                            {plan.popular && (
                                                <Badge variant="default">
                                                    Popular
                                                </Badge>
                                            )}
                                            {isCurrent && (
                                                <Badge variant="outline">
                                                    {entitlement.isTrialing
                                                        ? 'Trialing'
                                                        : 'Current'}
                                                </Badge>
                                            )}
                                        </div>
                                    </div>
                                    <CardDescription>
                                        {plan.tagline}
                                    </CardDescription>
                                    <div className="pt-2">
                                        <p className="text-3xl font-semibold tracking-tight tabular-nums">
                                            {formatPlanPrice(priceMinor, 'NGN')}
                                            <span className="ml-1 text-sm font-normal text-muted-foreground">
                                                /
                                                {interval === 'annual'
                                                    ? 'yr'
                                                    : 'mo'}
                                            </span>
                                        </p>
                                        <p className="mt-0.5 text-xs text-muted-foreground tabular-nums">
                                            {priceMinor === 0
                                                ? 'Free forever · $0'
                                                : `≈ $${usdDisplay.toLocaleString('en-US')} / ${interval === 'annual' ? 'yr' : 'mo'} approx.`}
                                        </p>
                                    </div>
                                </CardHeader>

                                <CardContent className="flex-1">
                                    <ul className="space-y-2.5 text-sm">
                                        {features.map((item) => (
                                            <li
                                                key={item}
                                                className="flex items-start gap-2"
                                            >
                                                <Check
                                                    className="mt-0.5 size-4 shrink-0 text-primary"
                                                    aria-hidden="true"
                                                />
                                                <span>{item}</span>
                                            </li>
                                        ))}
                                    </ul>
                                </CardContent>

                                <CardFooter className="flex flex-col gap-2 pt-2">
                                    {plan.key === 'starter' ? (
                                        <Button
                                            type="button"
                                            variant="outline"
                                            className="min-h-10 w-full sm:min-h-9"
                                            disabled
                                        >
                                            {entitlement.effectivePlan ===
                                            'starter'
                                                ? 'Current plan'
                                                : 'Included as fallback'}
                                        </Button>
                                    ) : (
                                        <>
                                            {canStartTrial && (
                                                <Button
                                                    type="button"
                                                    variant="outline"
                                                    className="min-h-10 w-full sm:min-h-9"
                                                    disabled={
                                                        busyAction !== null
                                                    }
                                                    onClick={() =>
                                                        handleStartTrial(
                                                            plan.key as
                                                                | 'pro'
                                                                | 'investor',
                                                        )
                                                    }
                                                >
                                                    {busyAction ===
                                                        `trial:${plan.key}` && (
                                                        <Spinner />
                                                    )}
                                                    Start {trialDaysTotal}-day
                                                    free trial
                                                </Button>
                                            )}

                                            {canCheckout ? (
                                                <Button
                                                    type="button"
                                                    className="min-h-10 w-full sm:min-h-9"
                                                    variant={
                                                        plan.popular
                                                            ? 'default'
                                                            : 'secondary'
                                                    }
                                                    disabled={
                                                        busyAction !== null ||
                                                        (isCurrentPaid &&
                                                            entitlement.billingInterval ===
                                                                interval)
                                                    }
                                                    onClick={() =>
                                                        handleSubscribeClick(
                                                            plan.key as
                                                                | 'pro'
                                                                | 'investor',
                                                        )
                                                    }
                                                >
                                                    {busyAction ===
                                                        `checkout:${plan.key}` && (
                                                        <Spinner />
                                                    )}
                                                    {isCurrentPaid &&
                                                    entitlement.billingInterval ===
                                                        interval
                                                        ? 'Current active plan'
                                                        : isPlanHigher(
                                                                plan.key,
                                                                entitlement.effectivePlan,
                                                            )
                                                          ? `Subscribe with Paystack`
                                                          : `Subscribe (${interval})`}
                                                </Button>
                                            ) : !canManageBilling ? (
                                                <p className="w-full text-center text-xs text-muted-foreground">
                                                    Only workspace admins can
                                                    change plans.
                                                </p>
                                            ) : (
                                                <Button
                                                    type="button"
                                                    variant="outline"
                                                    className="min-h-10 w-full sm:min-h-9"
                                                    disabled
                                                >
                                                    Checkout unavailable
                                                </Button>
                                            )}
                                        </>
                                    )}
                                </CardFooter>
                            </Card>
                        );
                    })}
                </div>
            </section>

            <section className="space-y-3">
                <div>
                    <h2
                        id="payment-history-heading"
                        className="text-xl font-semibold tracking-tight"
                    >
                        Payment history
                    </h2>
                    <p className="text-sm text-muted-foreground">
                        Recent Paystack transactions recorded for this
                        workspace.
                    </p>
                </div>

                {transactions.length === 0 ? (
                    <div className="rounded-xl border border-dashed bg-card p-6 text-center text-sm text-muted-foreground">
                        No billing transactions yet.
                    </div>
                ) : (
                    <div
                        tabIndex={0}
                        role="region"
                        aria-labelledby="payment-history-heading"
                        className="@container overflow-auto rounded-xl border bg-card"
                    >
                        <table className="w-full border-collapse text-left text-sm">
                            <caption className="sr-only">
                                Workspace Paystack billing transaction history
                            </caption>
                            <thead className="hidden bg-muted/95 text-xs tracking-wide text-muted-foreground uppercase @[600px]:sticky @[600px]:top-0 @[600px]:z-10 @[600px]:table-header-group">
                                <tr>
                                    <th
                                        scope="col"
                                        className="border-b px-4 py-3 font-medium"
                                    >
                                        Reference
                                    </th>
                                    <th
                                        scope="col"
                                        className="border-b px-4 py-3 font-medium"
                                    >
                                        Plan
                                    </th>
                                    <th
                                        scope="col"
                                        className="border-b px-4 py-3 font-medium"
                                    >
                                        Interval
                                    </th>
                                    <th
                                        scope="col"
                                        className="border-b px-4 py-3 font-medium"
                                    >
                                        Amount
                                    </th>
                                    <th
                                        scope="col"
                                        className="border-b px-4 py-3 font-medium"
                                    >
                                        Status
                                    </th>
                                    <th
                                        scope="col"
                                        className="border-b px-4 py-3 font-medium"
                                    >
                                        Date
                                    </th>
                                </tr>
                            </thead>
                            <tbody className="block divide-y @[600px]:table-row-group">
                                {transactions.map((tx) => (
                                    <tr
                                        key={tx.id}
                                        className="block space-y-1.5 p-4 @[600px]:table-row @[600px]:space-y-0 @[600px]:p-0 @[600px]:hover:bg-muted/30"
                                    >
                                        <th
                                            scope="row"
                                            className="block font-mono text-xs font-medium @[600px]:sticky @[600px]:left-0 @[600px]:table-cell @[600px]:bg-card @[600px]:px-4 @[600px]:py-3"
                                        >
                                            <span className="mr-2 font-sans text-xs font-medium text-muted-foreground @[600px]:hidden">
                                                Reference:
                                            </span>
                                            {tx.reference}
                                        </th>
                                        <td className="block text-sm @[600px]:table-cell @[600px]:px-4 @[600px]:py-3">
                                            <span className="mr-2 text-xs font-medium text-muted-foreground @[600px]:hidden">
                                                Plan:
                                            </span>
                                            {formatPlanLabel(tx.plan)}
                                        </td>
                                        <td className="block text-sm capitalize @[600px]:table-cell @[600px]:px-4 @[600px]:py-3">
                                            <span className="mr-2 text-xs font-medium text-muted-foreground @[600px]:hidden">
                                                Interval:
                                            </span>
                                            {tx.billingInterval}
                                        </td>
                                        <td className="block text-sm font-medium tabular-nums @[600px]:table-cell @[600px]:px-4 @[600px]:py-3">
                                            <span className="mr-2 text-xs font-normal text-muted-foreground @[600px]:hidden">
                                                Amount:
                                            </span>
                                            {formatCurrency(
                                                (tx.amountMinor / 100).toFixed(
                                                    2,
                                                ),
                                                tx.currency,
                                            )}
                                        </td>
                                        <td className="block @[600px]:table-cell @[600px]:px-4 @[600px]:py-3">
                                            <span className="mr-2 text-xs font-medium text-muted-foreground @[600px]:hidden">
                                                Status:
                                            </span>
                                            <Badge
                                                variant={statusBadgeVariant(
                                                    tx.status,
                                                )}
                                            >
                                                {formatStatusLabel(tx.status)}
                                            </Badge>
                                        </td>
                                        <td className="block text-sm text-muted-foreground @[600px]:table-cell @[600px]:px-4 @[600px]:py-3">
                                            <span className="mr-2 text-xs font-medium @[600px]:hidden">
                                                Date:
                                            </span>
                                            <DateDisplay
                                                value={
                                                    tx.paidAt ?? tx.createdAt
                                                }
                                                withTime
                                            />
                                        </td>
                                    </tr>
                                ))}
                            </tbody>
                        </table>
                    </div>
                )}
            </section>

            <Dialog
                open={emailDialogPlan !== null}
                onOpenChange={(open) => {
                    if (!open && busyAction === null) {
                        setEmailDialogPlan(null);
                        setBillingEmailError(null);
                    }
                }}
            >
                <DialogContent>
                    <DialogHeader>
                        <DialogTitle>Enter billing email</DialogTitle>
                        <DialogDescription>
                            Paystack sends your payment receipt and subscription
                            management link to this email address.
                        </DialogDescription>
                    </DialogHeader>
                    <form
                        onSubmit={handleEmailDialogSubmit}
                        className="space-y-4"
                    >
                        <div className="grid gap-2">
                            <Label htmlFor="billing-email-input">
                                Billing email
                            </Label>
                            <Input
                                id="billing-email-input"
                                name="email"
                                type="email"
                                required
                                autoComplete="email"
                                spellCheck={false}
                                placeholder="owner@example.com"
                                value={billingEmailInput}
                                onChange={(e) =>
                                    setBillingEmailInput(e.target.value)
                                }
                            />
                            <InputError
                                message={billingEmailError ?? undefined}
                            />
                        </div>
                        <DialogFooter className="gap-2">
                            <Button
                                type="button"
                                variant="secondary"
                                disabled={busyAction !== null}
                                onClick={() => {
                                    setEmailDialogPlan(null);
                                    setBillingEmailError(null);
                                }}
                            >
                                Cancel
                            </Button>
                            <Button
                                type="submit"
                                disabled={busyAction !== null}
                            >
                                {busyAction?.startsWith('checkout:') && (
                                    <Spinner />
                                )}
                                Continue to Paystack
                            </Button>
                        </DialogFooter>
                    </form>
                </DialogContent>
            </Dialog>

            <ConfirmDialog
                open={cancelDialogOpen}
                onOpenChange={setCancelDialogOpen}
                title="Cancel auto-renewal?"
                description="Your workspace keeps paid access through the end of the current billing period. Afterward, it moves to Starter (Free) without deleting any farm records."
                confirmLabel="Cancel auto-renewal"
                cancelLabel="Keep subscription"
                variant="destructive"
                processing={busyAction === 'cancel'}
                onConfirm={handleCancelSubscription}
            />
        </div>
    );
}
