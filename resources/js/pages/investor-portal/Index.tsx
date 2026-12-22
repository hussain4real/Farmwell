import {
    Head,
    Link,
    resetLayoutProps,
    setLayoutProps,
    usePage,
} from '@inertiajs/react';
import {
    ArrowRight,
    ClipboardCheck,
    Coins,
    FileText,
    Handshake,
    Landmark,
    MessageSquare,
    PiggyBank,
    Receipt,
    Sprout,
    TrendingUp,
    Wallet,
} from 'lucide-react';
import { Tabs } from 'radix-ui';
import { useEffect, useMemo, useState } from 'react';
import { EmptyState } from '@/components/common/EmptyState';
import { FarmTypeBadge } from '@/components/common/FarmTypeBadge';
import { Heading } from '@/components/common/Heading';
import { MetricCard } from '@/components/common/MetricCard';
import {
    InvestorCycleHealthCard,
    InvestorPortalDecisions,
    InvestorPortalFinancialRecords,
    InvestorPortalQuestions,
    InvestorPortalUpdates,
} from '@/components/investor-portal';
import { InvestorAgreementTerms } from '@/components/investors/InvestorAgreementTerms';
import { Button } from '@/components/ui/button';
import { Label } from '@/components/ui/label';
import { formatCurrency } from '@/lib/currency';
import { routes } from '@/routes';
import type { InvestorPortalAgreement } from '@/types/investors';

type Props = {
    agreements: InvestorPortalAgreement[];
};

const tabs = [
    { id: 'overview', title: 'Overview', icon: Handshake },
    { id: 'decisions', title: 'Decisions', icon: ClipboardCheck },
    { id: 'financials', title: 'Financials', icon: Wallet },
    { id: 'updates', title: 'Farm updates', icon: Sprout },
    { id: 'documents', title: 'Documents', icon: FileText },
    { id: 'questions', title: 'Questions', icon: MessageSquare },
] as const;

type TabId = (typeof tabs)[number]['id'];
const validTabs = new Set<string>(tabs.map((tab) => tab.id));

export default function InvestorPortalIndex({ agreements }: Props) {
    const page = usePage();
    const currentTeamSlug = page.props.currentTeam?.slug ?? '';
    const currentTeamName = page.props.currentTeam?.name ?? '';

    useEffect(() => {
        setLayoutProps({
            breadcrumbs: [
                {
                    title: 'Investor Portal',
                    href: currentTeamSlug
                        ? routes.investorPortal.index(currentTeamSlug)
                        : '/',
                },
            ],
        });

        return () => resetLayoutProps();
    }, [currentTeamSlug]);

    const linkQuery = useMemo(
        () => new URLSearchParams(page.url.split('?')[1]?.split('#')[0] ?? ''),
        [page.url],
    );

    const urlAgreementId = useMemo(() => {
        const linked = linkQuery.get('agreement');

        if (!linked) {
            return undefined;
        }

        return agreements.find((item) => String(item.id) === linked)?.id;
    }, [agreements, linkQuery]);

    const [selectedOverride, setSelectedOverride] = useState<{
        slug: string;
        id: number;
    } | null>(null);

    const selectedId =
        selectedOverride?.slug === currentTeamSlug &&
        agreements.some((item) => item.id === selectedOverride.id)
            ? selectedOverride.id
            : (urlAgreementId ?? agreements[0]?.id);

    const agreement = useMemo(
        () =>
            agreements.find((item) => item.id === selectedId) ?? agreements[0],
        [agreements, selectedId],
    );

    const linkedRequestId = useMemo(() => {
        if (!agreement) {
            return null;
        }

        if (String(agreement.id) !== linkQuery.get('agreement')) {
            return null;
        }

        const reqParam = linkQuery.get('request');

        if (!reqParam) {
            return null;
        }

        return (
            agreement.approvalRequests.find(
                (item) => String(item.id) === reqParam,
            )?.id ?? null
        );
    }, [agreement, linkQuery]);

    const defaultTab: TabId = useMemo(() => {
        if (linkedRequestId !== null) {
            return 'decisions';
        }

        const requested = linkQuery.get('tab');

        return requested && validTabs.has(requested)
            ? (requested as TabId)
            : 'overview';
    }, [linkQuery, linkedRequestId]);

    const [tabOverride, setTabOverride] = useState<{
        scopeKey: string;
        tab: TabId;
    } | null>(null);

    const scopeKey = `${currentTeamSlug}:${agreement?.id ?? ''}:${page.url}`;
    const activeTab =
        tabOverride?.scopeKey === scopeKey ? tabOverride.tab : defaultTab;

    useEffect(() => {
        if (linkedRequestId !== null && typeof document !== 'undefined') {
            document
                .getElementById(`investor-request-${linkedRequestId}`)
                ?.focus();
        }
    }, [linkedRequestId]);

    const openSection = (tab: 'decisions' | 'documents') => {
        setTabOverride({ scopeKey, tab });
        requestAnimationFrame(() => {
            document.getElementById(`investor-${tab}`)?.focus();
        });
    };

    const actionNeededCount =
        agreement?.approvalRequests.filter(
            (request) =>
                request.status === 'pending' ||
                request.status === 'clarification_requested',
        ).length ?? 0;

    const fundingPercent =
        agreement && agreement.amountCommittedMinor > 0
            ? Math.round(
                  (agreement.amountFundedMinor /
                      agreement.amountCommittedMinor) *
                      100,
              )
            : null;

    const capitalRecoveryPercent =
        agreement && agreement.amountFundedMinor > 0
            ? Math.min(
                  100,
                  Math.round(
                      ((agreement.summary.capitalRecoveredMinor ?? 0) /
                          agreement.amountFundedMinor) *
                          100,
                  ),
              )
            : null;

    const financialMetrics = agreement
        ? [
              {
                  key: 'released' as const,
                  label: 'Released',
                  icon: Landmark,
                  tone: 'emerald' as const,
                  subtext: 'Externally released tranches',
                  progress: null,
              },
              {
                  key: 'spent' as const,
                  label: 'Spent',
                  icon: Receipt,
                  tone: 'amber' as const,
                  subtext: 'Approved farm expenditure',
                  progress: null,
              },
              {
                  key: 'balance' as const,
                  label: 'Balance',
                  icon: Wallet,
                  tone: 'cyan' as const,
                  subtext: 'Released less approved spend',
                  progress: null,
              },
              {
                  key: 'saleNet' as const,
                  label: 'Net sales',
                  icon: Coins,
                  tone: 'emerald' as const,
                  subtext: 'Approved net buyer proceeds',
                  progress: null,
              },
              {
                  key: 'capitalRecovered' as const,
                  label: 'Capital recovered',
                  icon: PiggyBank,
                  tone: 'cyan' as const,
                  subtext:
                      capitalRecoveryPercent !== null
                          ? `${capitalRecoveryPercent}% of funded capital`
                          : 'Capital recovery progress',
                  progress: capitalRecoveryPercent,
              },
              {
                  key: 'investorShare' as const,
                  label: 'Investor share',
                  icon: TrendingUp,
                  tone: 'emerald' as const,
                  subtext: `${agreement.investorProfitSharePercentage}% agreed profit share`,
                  progress: null,
              },
          ]
        : [];

    return (
        <div className="mx-auto flex w-full max-w-7xl min-w-0 flex-1 flex-col gap-6 p-4 md:p-6 lg:p-8">
            <Head title="Investor Portal" />

            <div className="flex flex-wrap items-end justify-between gap-4">
                <div>
                    <p className="text-xs font-semibold tracking-wider text-muted-foreground uppercase">
                        Investor Portal
                    </p>
                    <h1 className="text-2xl font-semibold tracking-tight sm:text-3xl">
                        Your investments
                    </h1>
                </div>
                <div className="flex flex-wrap items-end gap-3">
                    <Button variant="outline" asChild>
                        <Link href={routes.myInvestments.index()}>
                            All investments
                        </Link>
                    </Button>
                    {agreements.length > 1 && (
                        <div className="grid w-full max-w-sm min-w-0 gap-1.5 sm:w-auto">
                            <Label htmlFor="portal-agreement">Agreement</Label>
                            <select
                                id="portal-agreement"
                                value={selectedId ?? ''}
                                onChange={(event) => {
                                    setSelectedOverride({
                                        slug: currentTeamSlug,
                                        id: Number(event.target.value),
                                    });
                                    setTabOverride(null);
                                }}
                                className="h-10 w-full min-w-0 rounded-md border bg-background px-3 py-2 text-sm leading-5"
                            >
                                {agreements.map((item) => (
                                    <option key={item.id} value={item.id}>
                                        {item.title}
                                    </option>
                                ))}
                            </select>
                        </div>
                    )}
                </div>
            </div>

            {agreement ? (
                <Tabs.Root
                    key={`${currentTeamSlug}:${agreement.id}`}
                    value={activeTab}
                    onValueChange={(value) =>
                        setTabOverride({ scopeKey, tab: value as TabId })
                    }
                    className="min-w-0"
                >
                    <div className="relative isolate overflow-hidden rounded-2xl border border-[#245c4b]/30 bg-gradient-to-br from-[#1b4d3e] via-[#1f5948] to-[#163f33] px-5 py-6 text-[#f7fcf8] shadow-sm sm:px-8 sm:py-8 dark:border-emerald-900/50 dark:from-[#13352b] dark:via-[#163e32] dark:to-[#0e2a21]">
                        <div className="grid gap-6 md:grid-cols-[minmax(0,1fr)_minmax(14rem,18rem)] md:items-center">
                            <div className="min-w-0">
                                <div className="flex flex-wrap items-center gap-2">
                                    <span className="inline-flex rounded-full border border-white/25 px-2.5 py-1 text-xs font-medium">
                                        {agreement.statusLabel}
                                    </span>
                                    {agreement.farmType && (
                                        <FarmTypeBadge
                                            farmType={agreement.farmType}
                                            label={agreement.farmTypeLabel}
                                        />
                                    )}
                                </div>
                                <h2 className="mt-3 text-2xl leading-tight font-semibold tracking-tight break-words sm:text-3xl">
                                    {agreement.farmName}
                                </h2>
                                {agreement.title !== agreement.farmName && (
                                    <p className="mt-2 max-w-xl text-sm leading-relaxed text-[#dbede3] sm:text-base">
                                        {agreement.title}
                                    </p>
                                )}
                                {agreement.productionCycleName && (
                                    <p className="mt-1 text-sm text-[#dbede3]">
                                        {agreement.productionCycleName}
                                    </p>
                                )}
                            </div>
                            {fundingPercent !== null && (
                                <div className="min-w-0 border-t border-white/20 pt-4 md:border-s md:border-t-0 md:ps-6 md:pt-0">
                                    <p className="text-sm text-[#dbede3]">
                                        Commitment funded
                                    </p>
                                    <p className="mt-1 text-3xl font-semibold tabular-nums">
                                        {fundingPercent}%
                                    </p>
                                    <progress
                                        aria-label="Share of capital commitment funded"
                                        value={Math.max(
                                            0,
                                            Math.min(fundingPercent, 100),
                                        )}
                                        max={100}
                                        className="mt-3 block h-1.5 w-full appearance-none overflow-hidden rounded-full [&::-moz-progress-bar]:rounded-full [&::-moz-progress-bar]:bg-[#aee2bb] [&::-webkit-progress-bar]:bg-white/20 [&::-webkit-progress-value]:rounded-full [&::-webkit-progress-value]:bg-[#aee2bb]"
                                    />
                                </div>
                            )}
                        </div>
                    </div>

                    {actionNeededCount > 0 && (
                        <div className="mt-4 flex flex-wrap items-center justify-between gap-3 rounded-xl border border-amber-300/70 bg-amber-50 px-4 py-3 text-amber-950 dark:border-amber-800 dark:bg-amber-950/45 dark:text-amber-100">
                            <p className="flex items-center gap-2 text-sm font-medium">
                                <ClipboardCheck
                                    className="size-4 shrink-0"
                                    aria-hidden="true"
                                />
                                {actionNeededCount}{' '}
                                {actionNeededCount === 1
                                    ? 'request needs'
                                    : 'requests need'}{' '}
                                your decision
                            </p>
                            <Button
                                type="button"
                                variant="outline"
                                size="sm"
                                onClick={() => openSection('decisions')}
                            >
                                Review requests
                                <ArrowRight
                                    className="size-4"
                                    aria-hidden="true"
                                />
                            </Button>
                        </div>
                    )}

                    <Tabs.List
                        aria-label="Agreement sections"
                        className="mt-4 grid grid-cols-2 gap-1 rounded-xl border bg-muted/40 p-1.5 sm:grid-cols-3 xl:grid-cols-6"
                    >
                        {tabs.map((tab) => {
                            const Icon = tab.icon;

                            return (
                                <Tabs.Trigger
                                    key={tab.id}
                                    value={tab.id}
                                    className="inline-flex min-h-10 min-w-0 items-center justify-center gap-1.5 rounded-md px-2 py-1.5 text-sm font-medium text-muted-foreground hover:bg-background hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none data-[state=active]:bg-card data-[state=active]:text-foreground data-[state=active]:shadow-sm"
                                >
                                    <Icon
                                        aria-hidden="true"
                                        className="size-4 shrink-0"
                                    />
                                    {tab.title}
                                    {tab.id === 'decisions' &&
                                    actionNeededCount > 0 ? (
                                        <span className="shrink-0 rounded-full bg-amber-100 px-1.5 text-xs text-amber-950 dark:bg-amber-900 dark:text-amber-100">
                                            {actionNeededCount}
                                        </span>
                                    ) : tab.id === 'questions' &&
                                      agreement.comments.length > 0 ? (
                                        <span className="shrink-0 rounded-full bg-muted px-1.5 text-xs text-muted-foreground">
                                            {agreement.comments.length}
                                        </span>
                                    ) : null}
                                </Tabs.Trigger>
                            );
                        })}
                    </Tabs.List>

                    <Tabs.Content
                        value="overview"
                        className="mt-6 space-y-6 focus-visible:ring-2 focus-visible:ring-ring"
                    >
                        <InvestorAgreementTerms agreement={agreement} />

                        <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
                            {financialMetrics.map((metric) => (
                                <MetricCard
                                    key={metric.key}
                                    label={metric.label}
                                    value={formatCurrency(
                                        agreement.summary[metric.key],
                                        agreement.currency,
                                    )}
                                    subtext={metric.subtext}
                                    icon={metric.icon}
                                    tone={metric.tone}
                                    progress={metric.progress}
                                />
                            ))}
                        </div>

                        {agreement.cycleSnapshot && (
                            <InvestorCycleHealthCard
                                snapshot={agreement.cycleSnapshot}
                            />
                        )}

                        {currentTeamSlug && (
                            <div className="flex flex-wrap gap-2">
                                <Button variant="outline" asChild>
                                    <Link
                                        href={routes.investorStatements.index(
                                            currentTeamSlug,
                                            agreement.id,
                                        )}
                                    >
                                        Investor statements
                                    </Link>
                                </Button>
                                {agreement.documents.length > 0 && (
                                    <Button
                                        variant="ghost"
                                        type="button"
                                        onClick={() => openSection('documents')}
                                    >
                                        View agreement files
                                    </Button>
                                )}
                            </div>
                        )}
                    </Tabs.Content>

                    <Tabs.Content
                        value="decisions"
                        className="mt-6 focus-visible:ring-2 focus-visible:ring-ring"
                    >
                        <InvestorPortalDecisions
                            requests={agreement.approvalRequests}
                            currentTeamSlug={currentTeamSlug}
                            agreementId={agreement.id}
                        />
                    </Tabs.Content>

                    <Tabs.Content
                        value="financials"
                        className="mt-6 focus-visible:ring-2 focus-visible:ring-ring"
                    >
                        <InvestorPortalFinancialRecords agreement={agreement} />
                    </Tabs.Content>

                    <Tabs.Content
                        value="updates"
                        className="mt-6 focus-visible:ring-2 focus-visible:ring-ring"
                    >
                        <InvestorPortalUpdates agreement={agreement} />
                    </Tabs.Content>

                    <Tabs.Content
                        value="documents"
                        className="mt-6 space-y-4 focus-visible:ring-2 focus-visible:ring-ring"
                    >
                        <div
                            id="investor-documents"
                            tabIndex={-1}
                            className="flex flex-wrap items-start justify-between gap-3 focus:outline-none"
                        >
                            <Heading
                                variant="small"
                                title="Agreement documents"
                                description="Download shared files or open investor statements."
                            />
                            {currentTeamSlug && (
                                <Button variant="outline" asChild>
                                    <Link
                                        href={routes.investorStatements.index(
                                            currentTeamSlug,
                                            agreement.id,
                                        )}
                                    >
                                        Investor statements
                                    </Link>
                                </Button>
                            )}
                        </div>
                        {agreement.documents.length > 0 ? (
                            <ul className="divide-y overflow-hidden rounded-xl border bg-card">
                                {agreement.documents.map((document) => (
                                    <li key={document.id}>
                                        <a
                                            href={document.downloadUrl}
                                            className="flex items-center gap-3 px-4 py-3 text-sm hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset"
                                        >
                                            <FileText
                                                className="size-4 shrink-0 text-muted-foreground"
                                                aria-hidden="true"
                                            />
                                            <span className="min-w-0 break-all">
                                                {document.fileName}
                                            </span>
                                            <span className="ms-auto underline underline-offset-4">
                                                Download
                                            </span>
                                        </a>
                                    </li>
                                ))}
                            </ul>
                        ) : (
                            <EmptyState
                                icon={FileText}
                                title="No agreement files shared yet"
                                description="Signed agreements and supporting documents uploaded by the farm team will appear here."
                            />
                        )}
                    </Tabs.Content>

                    <Tabs.Content
                        value="questions"
                        className="mt-6 focus-visible:ring-2 focus-visible:ring-ring"
                    >
                        <InvestorPortalQuestions
                            agreement={agreement}
                            currentTeamSlug={currentTeamSlug}
                        />
                    </Tabs.Content>
                </Tabs.Root>
            ) : (
                <EmptyState
                    icon={Handshake}
                    title={
                        currentTeamName
                            ? `Awaiting agreement setup in ${currentTeamName}`
                            : 'No agreements to show'
                    }
                    description={
                        currentTeamName
                            ? `You are an invited investor in ${currentTeamName}. Once the farm team activates an agreement for you, terms, approvals, and field updates will appear here.`
                            : 'Agreements assigned to you will appear here once they are active.'
                    }
                    action={
                        <Button variant="outline" size="sm" asChild>
                            <Link href={routes.myInvestments.index()}>
                                Back to all investments
                            </Link>
                        </Button>
                    }
                />
            )}
        </div>
    );
}
