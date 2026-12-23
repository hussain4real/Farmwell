import { Head, Link, resetLayoutProps, setLayoutProps } from '@inertiajs/react';
import {
    ArrowRight,
    ClipboardCheck,
    Clock,
    FileSpreadsheet,
    Handshake,
    Landmark,
    Sprout,
    TrendingUp,
    Wallet,
} from 'lucide-react';
import { useEffect } from 'react';
import { CurrencyDisplay } from '@/components/common/CurrencyDisplay';
import { DateDisplay } from '@/components/common/DateDisplay';
import { EmptyState } from '@/components/common/EmptyState';
import { FarmTypeBadge } from '@/components/common/FarmTypeBadge';
import { MetricCard } from '@/components/common/MetricCard';
import { PageHero } from '@/components/common/PageHero';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { formatCurrency } from '@/lib/currency';
import { cn } from '@/lib/utils';
import { routes } from '@/routes';
import type {
    InvestorPendingWorkspace,
    InvestorPortfolioSummary,
} from '@/types/investors';

type FarmInvestment = {
    id: number;
    name: string;
    farmType?: string;
    farmTypeLabel?: string;
    teamSlug: string;
    agreements: {
        id: number;
        title: string;
        status: string;
        statusLabel: string;
        currency: string;
        committed: string;
        funded: string;
        fundingPercent?: number | null;
        released?: string;
        spent?: string;
        capitalRecovered?: string;
        investorShare?: string;
        productionCycleName?: string | null;
        cycleProgressPercent?: number | null;
        pendingDecisionCount?: number;
        latestActivity: { title: string; date: string } | null;
    }[];
};

type PendingDecision = {
    requestId: number;
    agreementId: number;
    agreementTitle: string;
    farmName: string;
    teamSlug: string;
    label: string;
    amount: string;
    currency: string;
    requestedAt: string;
};

type Props = {
    farms: FarmInvestment[];
    pendingWorkspaces?: InvestorPendingWorkspace[];
    attention: PendingDecision[];
    summary?: InvestorPortfolioSummary;
};

export default function InvestorPortalPortfolio({
    farms,
    pendingWorkspaces,
    attention,
    summary,
}: Props) {
    useEffect(() => {
        setLayoutProps({
            breadcrumbs: [
                {
                    title: 'My Investments',
                    href: routes.myInvestments.index(),
                },
            ],
        });

        return () => resetLayoutProps();
    }, []);

    const farmCount = summary?.farmCount ?? farms.length;
    const agreementCount =
        summary?.agreementCount ??
        farms.reduce((total, farm) => total + farm.agreements.length, 0);
    const activeAgreementCount =
        summary?.activeAgreementCount ?? agreementCount;
    const pendingCount = summary?.pendingDecisionCount ?? attention.length;
    const currencyTotals = summary?.totalsByCurrency ?? [];

    return (
        <div className="@container mx-auto flex w-full max-w-7xl min-w-0 flex-1 flex-col gap-6 px-4 py-6 sm:px-6 lg:p-8">
            <Head title="My Investments" />

            <PageHero
                eyebrow="Investor Portfolio"
                title="My Investments"
                description="Track committed capital, approvals needing your decision, and live updates across every farm you back."
                metrics={
                    <>
                        <div className="px-4 py-3 sm:px-6">
                            <p className="text-xs text-emerald-100/75">Farms</p>
                            <p className="mt-0.5 text-lg font-semibold tabular-nums">
                                {farmCount}
                            </p>
                        </div>
                        <div className="border-s border-white/15 px-4 py-3 sm:px-6">
                            <p className="text-xs text-emerald-100/75">
                                Agreements
                            </p>
                            <p className="mt-0.5 text-lg font-semibold tabular-nums">
                                {agreementCount}
                            </p>
                        </div>
                        <div className="border-t border-white/15 px-4 py-3 sm:border-s sm:border-t-0 sm:px-6">
                            <p className="text-xs text-emerald-100/75">
                                Active
                            </p>
                            <p className="mt-0.5 text-lg font-semibold tabular-nums">
                                {activeAgreementCount}
                            </p>
                        </div>
                        <div className="border-s border-t border-white/15 px-4 py-3 sm:border-t-0 sm:px-6">
                            <p className="text-xs text-emerald-100/75">
                                Pending decisions
                            </p>
                            <p className="mt-0.5 text-lg font-semibold tabular-nums">
                                {pendingCount}
                            </p>
                        </div>
                    </>
                }
            />

            {currencyTotals.length > 0 && (
                <section
                    aria-label="Portfolio financial totals"
                    className="space-y-4"
                >
                    {currencyTotals.map((totals) => (
                        <div key={totals.currency} className="space-y-2">
                            {currencyTotals.length > 1 && (
                                <p className="text-xs font-semibold tracking-wider text-muted-foreground uppercase">
                                    {totals.currency} portfolio totals
                                </p>
                            )}
                            <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
                                <MetricCard
                                    label="Committed capital"
                                    value={formatCurrency(
                                        totals.committed,
                                        totals.currency,
                                    )}
                                    subtext="Agreed investment allocation"
                                    tone="emerald"
                                    icon={Handshake}
                                />
                                <MetricCard
                                    label="Recorded funding"
                                    value={formatCurrency(
                                        totals.funded,
                                        totals.currency,
                                    )}
                                    subtext={
                                        totals.fundingPercent !== null
                                            ? `${totals.fundingPercent}% of commitment · ${formatCurrency(totals.released, totals.currency)} released`
                                            : `${formatCurrency(totals.released, totals.currency)} released`
                                    }
                                    progress={totals.fundingPercent}
                                    tone="cyan"
                                    icon={Wallet}
                                />
                                <MetricCard
                                    label="Capital recovered"
                                    value={formatCurrency(
                                        totals.capitalRecovered,
                                        totals.currency,
                                    )}
                                    subtext={`${formatCurrency(totals.spent, totals.currency)} approved spend`}
                                    tone="amber"
                                    icon={Landmark}
                                />
                                <MetricCard
                                    label="Investor profit share"
                                    value={formatCurrency(
                                        totals.investorShare,
                                        totals.currency,
                                    )}
                                    subtext={`${formatCurrency(totals.totalReturned, totals.currency)} total returned`}
                                    tone="emerald"
                                    icon={TrendingUp}
                                />
                            </div>
                        </div>
                    ))}
                </section>
            )}

            <section
                aria-labelledby="investments-attention"
                className={cn(
                    'overflow-hidden rounded-2xl border bg-card text-card-foreground shadow-xs',
                    attention.length > 0 &&
                        'border-amber-300/70 dark:border-amber-800/70',
                )}
            >
                <div
                    className={cn(
                        'flex items-center gap-2.5 px-4 py-4 @xl:px-5',
                        attention.length > 0 &&
                            'bg-amber-50/70 dark:bg-amber-950/30',
                    )}
                >
                    <ClipboardCheck
                        aria-hidden="true"
                        className={cn(
                            'size-5 shrink-0',
                            attention.length > 0
                                ? 'text-amber-700 dark:text-amber-300'
                                : 'text-[#34775c] dark:text-emerald-300',
                        )}
                    />
                    <h2
                        id="investments-attention"
                        className="text-base font-semibold"
                    >
                        Needs your attention
                    </h2>
                    {attention.length > 0 && (
                        <Badge variant="secondary">{attention.length}</Badge>
                    )}
                </div>
                {attention.length > 0 ? (
                    <ul className="divide-y border-t">
                        {attention.map((decision) => (
                            <li key={decision.requestId}>
                                <Link
                                    href={routes.investorPortal.index(
                                        decision.teamSlug,
                                        {
                                            agreement: decision.agreementId,
                                            request: decision.requestId,
                                        },
                                    )}
                                    className="group flex flex-wrap items-center justify-between gap-x-4 gap-y-2 px-4 py-3.5 hover:bg-muted/60 focus-visible:outline-2 focus-visible:-outline-offset-2 @xl:px-5"
                                >
                                    <div className="min-w-0">
                                        <p className="font-medium break-words group-hover:underline">
                                            {decision.label} ·{' '}
                                            <CurrencyDisplay
                                                amount={decision.amount}
                                                currency={decision.currency}
                                            />
                                        </p>
                                        <p className="mt-0.5 text-sm break-words text-muted-foreground">
                                            {decision.farmName} ·{' '}
                                            {decision.agreementTitle}
                                        </p>
                                    </div>
                                    <span className="inline-flex items-center gap-2 text-sm font-medium text-amber-800 dark:text-amber-200">
                                        <DateDisplay
                                            value={decision.requestedAt}
                                        />
                                        <ArrowRight
                                            aria-hidden="true"
                                            className="size-4"
                                        />
                                    </span>
                                </Link>
                            </li>
                        ))}
                    </ul>
                ) : (
                    <p className="border-t px-4 py-4 text-sm text-muted-foreground @xl:px-5">
                        No decisions are waiting for you.
                    </p>
                )}
            </section>

            <section aria-labelledby="investment-farms" className="space-y-3">
                <h2
                    id="investment-farms"
                    className="text-lg font-semibold tracking-tight"
                >
                    Farms you invest in
                </h2>
                {farms.length > 0 ? (
                    <div
                        className={cn(
                            'grid items-start gap-5',
                            farms.length > 1 && '@3xl:grid-cols-2',
                        )}
                    >
                        {farms.map((farm) => (
                            <article
                                key={farm.id}
                                className="min-w-0 overflow-hidden rounded-2xl border bg-card text-card-foreground shadow-xs"
                            >
                                <header className="flex flex-wrap items-center justify-between gap-3 border-b bg-muted/40 px-4 py-4 @xl:px-5">
                                    <div className="flex min-w-0 items-center gap-3">
                                        <span className="grid size-9 shrink-0 place-items-center rounded-lg bg-[#e4f1e8] text-[#214d40] dark:bg-emerald-900/45 dark:text-emerald-200">
                                            <Sprout
                                                aria-hidden="true"
                                                className="size-5"
                                            />
                                        </span>
                                        <h3 className="min-w-0 text-lg font-semibold break-words">
                                            {farm.name}
                                        </h3>
                                    </div>
                                    {farm.farmType && (
                                        <FarmTypeBadge
                                            farmType={farm.farmType}
                                            label={farm.farmTypeLabel}
                                        />
                                    )}
                                </header>
                                <ul className="divide-y">
                                    {farm.agreements.map((agreement) => (
                                        <li
                                            key={agreement.id}
                                            className="space-y-4 p-4 @xl:p-5"
                                        >
                                            <div className="flex flex-wrap items-start justify-between gap-2">
                                                <div className="min-w-0 space-y-1">
                                                    <h4 className="min-w-0 font-semibold break-words">
                                                        {agreement.title}
                                                    </h4>
                                                    {agreement.productionCycleName && (
                                                        <p className="text-xs text-muted-foreground">
                                                            {
                                                                agreement.productionCycleName
                                                            }
                                                            {agreement.cycleProgressPercent !==
                                                                null &&
                                                                agreement.cycleProgressPercent !==
                                                                    undefined &&
                                                                ` · ${agreement.cycleProgressPercent}% cycle progress`}
                                                        </p>
                                                    )}
                                                </div>
                                                <div className="flex flex-wrap items-center gap-1.5">
                                                    {Boolean(
                                                        agreement.pendingDecisionCount,
                                                    ) && (
                                                        <Badge
                                                            variant="secondary"
                                                            className="bg-amber-100 text-amber-900 dark:bg-amber-950/70 dark:text-amber-200"
                                                        >
                                                            {
                                                                agreement.pendingDecisionCount
                                                            }{' '}
                                                            pending
                                                        </Badge>
                                                    )}
                                                    <Badge variant="outline">
                                                        {agreement.statusLabel}
                                                    </Badge>
                                                </div>
                                            </div>

                                            {agreement.fundingPercent !==
                                                null &&
                                                agreement.fundingPercent !==
                                                    undefined && (
                                                    <div className="space-y-1.5">
                                                        <div className="flex items-center justify-between text-xs text-muted-foreground">
                                                            <span>
                                                                Commitment
                                                                funded
                                                            </span>
                                                            <span className="font-medium tabular-nums">
                                                                {
                                                                    agreement.fundingPercent
                                                                }
                                                                %
                                                            </span>
                                                        </div>
                                                        <div className="h-1.5 w-full overflow-hidden rounded-full bg-muted">
                                                            <div
                                                                className="h-full rounded-full bg-primary transition-all"
                                                                style={{
                                                                    width: `${Math.min(100, Math.max(0, agreement.fundingPercent))}%`,
                                                                }}
                                                            />
                                                        </div>
                                                    </div>
                                                )}

                                            <dl className="grid grid-cols-2 gap-3 rounded-xl bg-muted/50 p-3.5 text-sm">
                                                <div className="min-w-0">
                                                    <dt className="text-xs text-muted-foreground">
                                                        Committed capital
                                                    </dt>
                                                    <dd className="mt-1 font-semibold break-words">
                                                        <CurrencyDisplay
                                                            amount={
                                                                agreement.committed
                                                            }
                                                            currency={
                                                                agreement.currency
                                                            }
                                                        />
                                                    </dd>
                                                </div>
                                                <div className="min-w-0">
                                                    <dt className="text-xs text-muted-foreground">
                                                        Recorded funding
                                                    </dt>
                                                    <dd className="mt-1 font-semibold break-words">
                                                        <CurrencyDisplay
                                                            amount={
                                                                agreement.funded
                                                            }
                                                            currency={
                                                                agreement.currency
                                                            }
                                                        />
                                                    </dd>
                                                </div>
                                                {agreement.capitalRecovered !==
                                                    undefined && (
                                                    <div className="min-w-0">
                                                        <dt className="text-xs text-muted-foreground">
                                                            Capital recovered
                                                        </dt>
                                                        <dd className="mt-1 font-semibold break-words">
                                                            <CurrencyDisplay
                                                                amount={
                                                                    agreement.capitalRecovered
                                                                }
                                                                currency={
                                                                    agreement.currency
                                                                }
                                                            />
                                                        </dd>
                                                    </div>
                                                )}
                                                {agreement.investorShare !==
                                                    undefined && (
                                                    <div className="min-w-0">
                                                        <dt className="text-xs text-muted-foreground">
                                                            Investor share
                                                        </dt>
                                                        <dd className="mt-1 font-semibold break-words">
                                                            <CurrencyDisplay
                                                                amount={
                                                                    agreement.investorShare
                                                                }
                                                                currency={
                                                                    agreement.currency
                                                                }
                                                            />
                                                        </dd>
                                                    </div>
                                                )}
                                            </dl>

                                            <div className="space-y-1 text-sm">
                                                <p className="text-xs text-muted-foreground">
                                                    Latest shared field activity
                                                </p>
                                                {agreement.latestActivity ? (
                                                    <p className="flex flex-wrap gap-x-2 break-words">
                                                        <span className="font-medium">
                                                            {
                                                                agreement
                                                                    .latestActivity
                                                                    .title
                                                            }
                                                        </span>
                                                        <DateDisplay
                                                            value={
                                                                agreement
                                                                    .latestActivity
                                                                    .date
                                                            }
                                                            className="text-muted-foreground"
                                                        />
                                                    </p>
                                                ) : (
                                                    <p className="text-muted-foreground">
                                                        Awaiting first shared
                                                        field activity
                                                    </p>
                                                )}
                                            </div>

                                            <div className="flex flex-wrap gap-2">
                                                <Button
                                                    variant="default"
                                                    size="sm"
                                                    asChild
                                                >
                                                    <Link
                                                        href={routes.investorPortal.index(
                                                            farm.teamSlug,
                                                            {
                                                                agreement:
                                                                    agreement.id,
                                                            },
                                                        )}
                                                        aria-label={`Open investor portal for ${agreement.title}`}
                                                        className="min-h-11 sm:min-h-9"
                                                    >
                                                        Open investor portal
                                                        <ArrowRight
                                                            aria-hidden="true"
                                                            className="size-4"
                                                        />
                                                    </Link>
                                                </Button>
                                                <Button
                                                    variant="outline"
                                                    size="sm"
                                                    asChild
                                                >
                                                    <Link
                                                        href={routes.investorStatements.index(
                                                            farm.teamSlug,
                                                            agreement.id,
                                                        )}
                                                        className="min-h-11 sm:min-h-9"
                                                    >
                                                        <FileSpreadsheet
                                                            aria-hidden="true"
                                                            className="size-4"
                                                        />
                                                        Statements
                                                    </Link>
                                                </Button>
                                            </div>
                                        </li>
                                    ))}
                                </ul>
                            </article>
                        ))}
                    </div>
                ) : (
                    <EmptyState
                        icon={Handshake}
                        title="No shared investments yet"
                        description="Farms appear here when an investor agreement is shared with you."
                    />
                )}
            </section>

            {pendingWorkspaces && pendingWorkspaces.length > 0 && (
                <section
                    aria-labelledby="pending-workspaces"
                    className="space-y-3"
                >
                    <div className="space-y-0.5">
                        <h2
                            id="pending-workspaces"
                            className="text-lg font-semibold tracking-tight"
                        >
                            Awaiting agreement setup
                        </h2>
                        <p className="text-sm text-muted-foreground">
                            Workspaces you have been invited to as an investor
                            that do not have an active agreement shared yet.
                        </p>
                    </div>
                    <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
                        {pendingWorkspaces.map((workspace) => (
                            <article
                                key={workspace.id}
                                className="flex flex-col justify-between gap-4 rounded-2xl border bg-card p-4 text-card-foreground shadow-xs @xl:p-5"
                            >
                                <div className="space-y-2">
                                    <div className="flex flex-wrap items-start justify-between gap-2">
                                        <div className="flex min-w-0 items-center gap-2.5">
                                            <span className="grid size-8 shrink-0 place-items-center rounded-lg bg-muted text-muted-foreground">
                                                <Clock
                                                    aria-hidden="true"
                                                    className="size-4"
                                                />
                                            </span>
                                            <h3 className="min-w-0 font-semibold break-words">
                                                {workspace.name}
                                            </h3>
                                        </div>
                                        <Badge variant="outline">
                                            {workspace.hasDraftAgreement
                                                ? 'Draft agreement in progress'
                                                : 'Awaiting agreement'}
                                        </Badge>
                                    </div>
                                    <p className="text-xs text-muted-foreground">
                                        {workspace.farmsCount}{' '}
                                        {workspace.farmsCount === 1
                                            ? 'farm'
                                            : 'farms'}
                                    </p>
                                </div>
                                <div>
                                    <Button variant="outline" size="sm" asChild>
                                        <Link
                                            href={routes.investorPortal.index(
                                                workspace.slug,
                                            )}
                                            className="min-h-11 sm:min-h-9"
                                        >
                                            Open portal
                                            <ArrowRight
                                                aria-hidden="true"
                                                className="size-4"
                                            />
                                        </Link>
                                    </Button>
                                </div>
                            </article>
                        ))}
                    </div>
                </section>
            )}
        </div>
    );
}
