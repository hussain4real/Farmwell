import { Head, Link, setLayoutProps, useForm, usePage } from '@inertiajs/react';
import {
    AlertTriangle,
    ArrowRight,
    Banknote,
    ChartNoAxesCombined,
    CircleDollarSign,
    Landmark,
    ReceiptText,
} from 'lucide-react';
import type { FormEvent } from 'react';
import { useEffect, useMemo } from 'react';
import {
    CurrencyDisplay,
    DateDisplay,
    EmptyState,
    Heading,
    InputError,
    MetricCard,
    PageHero,
    StatusBadge,
} from '@/components/common';
import {
    expenseStatusTone,
    transferStatusTone,
} from '@/components/finance/statusTone';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Spinner } from '@/components/ui/spinner';
import { formatCurrency } from '@/lib/currency';
import { cn } from '@/lib/utils';
import { routes } from '@/routes';
import type {
    CarryForward,
    Expense,
    ExternalTransfer,
    FinancePermissions,
    FinanceSummary,
    FinanceVariance,
} from '@/types';

type Props = {
    permissions: FinancePermissions;
    currency: string;
    summary: FinanceSummary;
    variance: FinanceVariance;
    carryForward: CarryForward;
    recentExpenses: Expense[];
    recentTransfers: ExternalTransfer[];
};

function CurrencySettingsForm({
    teamSlug,
    initialCurrency,
}: {
    teamSlug: string;
    initialCurrency: string;
}) {
    const { data, setData, patch, processing, errors } = useForm({
        currency: initialCurrency,
    });

    const handleSubmit = (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();
        patch(routes.finance.settings.currencyUpdate(teamSlug), {
            preserveScroll: true,
        });
    };

    return (
        <form
            onSubmit={handleSubmit}
            className="grid gap-4 md:grid-cols-[minmax(0,240px)_auto]"
        >
            <div className="grid gap-2">
                <Label htmlFor="finance-currency">Currency (ISO code)</Label>
                <Input
                    id="finance-currency"
                    name="currency"
                    value={data.currency}
                    onChange={(event) =>
                        setData('currency', event.target.value.toUpperCase())
                    }
                    maxLength={3}
                    placeholder="USD"
                    autoCapitalize="characters"
                    required
                />
                <InputError message={errors.currency} />
            </div>
            <div className="flex items-end">
                <Button type="submit" disabled={processing}>
                    {processing && <Spinner />}
                    Save
                </Button>
            </div>
        </form>
    );
}

export default function FinanceIndex({
    permissions,
    currency,
    summary,
    variance,
    carryForward,
    recentExpenses,
    recentTransfers,
}: Props) {
    const { props: shared } = usePage();
    const currentTeamSlug = shared.currentTeam?.slug ?? '';
    const investorMode = shared.currentTeamFeatures?.investorMode === true;

    useEffect(() => {
        if (!currentTeamSlug) {
            return;
        }

        setLayoutProps({
            breadcrumbs: [
                {
                    title: 'Dashboard',
                    href: routes.dashboard(currentTeamSlug),
                },
                {
                    title: 'Finance',
                    href: routes.finance.index(currentTeamSlug),
                },
            ],
        });
    }, [currentTeamSlug]);

    const workspaceLinks = useMemo(() => {
        if (!currentTeamSlug) {
            return [];
        }

        return [
            {
                title: 'Budgets',
                href: routes.finance.budgets.index(currentTeamSlug),
                description:
                    'Budget headers, category lines, and planned totals',
                meta: `${summary.budgets} ${summary.budgets === 1 ? 'budget' : 'budgets'}`,
                icon: ChartNoAxesCombined,
                visible: true,
            },
            {
                title: 'Expenses',
                href: routes.finance.expenses.index(currentTeamSlug),
                description:
                    'Expense records, categories, receipts, and variance',
                meta: `${summary.expenses} ${summary.expenses === 1 ? 'expense' : 'expenses'}`,
                icon: ReceiptText,
                visible: true,
            },
            {
                title: 'Funding phases',
                href: routes.finance.fundingPhases.index(currentTeamSlug),
                description: 'Recorded releases, milestones, and carry-forward',
                meta: `${summary.fundingPhases} ${summary.fundingPhases === 1 ? 'phase' : 'phases'}`,
                icon: Banknote,
                visible: investorMode,
            },
            {
                title: 'External transfers',
                href: routes.finance.externalTransfers.index(currentTeamSlug),
                description: 'Proof, references, and reconciliation records',
                meta: `${summary.externalTransfers} ${summary.externalTransfers === 1 ? 'transfer' : 'transfers'}`,
                icon: Landmark,
                visible: investorMode,
            },
        ].filter((item) => item.visible);
    }, [currentTeamSlug, investorMode, summary]);

    const varianceIsOver = variance.varianceMinor < 0;
    const carryForwardIsNegative = carryForward.carryForwardMinor < 0;

    return (
        <div className="flex flex-1 flex-col gap-6 p-4 md:p-6">
            <Head title="Finance" />

            <PageHero
                eyebrow="Farm Accounting"
                title="Finance & budgets"
                description="Budgets, expenses, and variance tracking in your team’s default currency."
                badges={
                    <StatusBadge
                        label={currency}
                        tone="outline"
                        className="border-white/30 bg-white/10 text-white"
                    />
                }
            />

            <section className="grid grid-cols-2 gap-4 xl:grid-cols-4">
                <MetricCard
                    label="Budgeted"
                    value={formatCurrency(summary.budgeted, currency)}
                    subtext={`${summary.budgets} ${summary.budgets === 1 ? 'budget' : 'budgets'}`}
                    icon={ChartNoAxesCombined}
                />
                <MetricCard
                    label="Spent"
                    value={formatCurrency(summary.spent, currency)}
                    subtext={
                        variance.budgetedMinor > 0
                            ? `${Math.round((variance.spentMinor / variance.budgetedMinor) * 100)}% of budgeted`
                            : `${summary.expenses} ${summary.expenses === 1 ? 'expense' : 'expenses'}`
                    }
                    icon={ReceiptText}
                    tone={varianceIsOver ? 'rose' : 'amber'}
                    progress={
                        variance.budgetedMinor > 0
                            ? Math.min(
                                  100,
                                  Math.round(
                                      (variance.spentMinor /
                                          variance.budgetedMinor) *
                                          100,
                                  ),
                              )
                            : null
                    }
                />
                {investorMode ? (
                    <>
                        <MetricCard
                            label="Released"
                            value={formatCurrency(summary.released, currency)}
                            subtext={`${summary.fundingPhases} funding ${summary.fundingPhases === 1 ? 'phase' : 'phases'}`}
                            icon={Banknote}
                            tone="emerald"
                        />
                        <MetricCard
                            label="Carry-forward"
                            value={formatCurrency(
                                carryForward.carryForward,
                                currency,
                            )}
                            subtext={
                                carryForwardIsNegative
                                    ? 'Spend exceeds released funds'
                                    : 'Released less spent'
                            }
                            icon={
                                carryForwardIsNegative
                                    ? AlertTriangle
                                    : CircleDollarSign
                            }
                            tone={carryForwardIsNegative ? 'rose' : 'cyan'}
                        />
                    </>
                ) : (
                    <>
                        <MetricCard
                            label={
                                varianceIsOver
                                    ? 'Over budget'
                                    : 'Remaining budget'
                            }
                            value={formatCurrency(variance.variance, currency)}
                            subtext={
                                varianceIsOver
                                    ? 'Spending exceeds planned total'
                                    : 'Available planned balance'
                            }
                            icon={
                                varianceIsOver
                                    ? AlertTriangle
                                    : CircleDollarSign
                            }
                            tone={varianceIsOver ? 'rose' : 'emerald'}
                        />
                        <MetricCard
                            label="Recorded expenses"
                            value={summary.expenses}
                            subtext={`Default currency: ${currency}`}
                            icon={ReceiptText}
                        />
                    </>
                )}
            </section>

            <section
                className={cn(
                    'grid gap-4',
                    investorMode
                        ? 'sm:grid-cols-2 xl:grid-cols-4'
                        : 'md:grid-cols-2',
                )}
            >
                {workspaceLinks.map((workspace) => {
                    const Icon = workspace.icon;

                    return (
                        <Link
                            key={workspace.title}
                            href={workspace.href}
                            className="group flex flex-col justify-between gap-3 rounded-2xl border bg-card p-5 shadow-xs transition-colors hover:border-primary/30 hover:bg-accent/40"
                        >
                            <div className="flex items-start gap-3">
                                <span className="flex size-9 shrink-0 items-center justify-center rounded-xl bg-accent text-accent-foreground">
                                    <Icon className="size-4" />
                                </span>
                                <div className="min-w-0">
                                    <h2 className="font-semibold">
                                        {workspace.title}
                                    </h2>
                                    <p className="mt-1 text-sm text-muted-foreground">
                                        {workspace.description}
                                    </p>
                                </div>
                            </div>
                            <div className="flex items-center justify-between text-xs text-muted-foreground">
                                <span className="tabular-nums">
                                    {workspace.meta}
                                </span>
                                <ArrowRight className="size-3.5 transition-transform group-hover:translate-x-0.5" />
                            </div>
                        </Link>
                    );
                })}
            </section>

            {permissions.canManageFinance && currentTeamSlug && (
                <section className="space-y-4 rounded-2xl border bg-card p-5 shadow-xs">
                    <div className="flex items-center gap-2">
                        <Landmark className="size-4 text-primary" />
                        <Heading
                            variant="small"
                            title="Default currency"
                            description="Copied onto new budget, expense, inventory, and sales records"
                        />
                    </div>

                    <CurrencySettingsForm
                        key={currency}
                        teamSlug={currentTeamSlug}
                        initialCurrency={currency}
                    />
                </section>
            )}

            <section className="grid gap-6 xl:grid-cols-2">
                <div className="space-y-4 rounded-2xl border bg-card p-5 shadow-xs">
                    <div className="flex items-center gap-2">
                        <ChartNoAxesCombined className="size-4 text-primary" />
                        <Heading
                            variant="small"
                            title="Variance by category"
                            description="Budgeted, spent, and remaining balance"
                        />
                    </div>

                    {variance.byCategory.length > 0 ? (
                        <div className="space-y-2.5">
                            {variance.byCategory.map((category) => {
                                const isOver = category.varianceMinor < 0;
                                const pct =
                                    category.budgetedMinor > 0
                                        ? Math.min(
                                              100,
                                              Math.round(
                                                  (category.spentMinor /
                                                      category.budgetedMinor) *
                                                      100,
                                              ),
                                          )
                                        : category.spentMinor > 0
                                          ? 100
                                          : 0;

                                return (
                                    <article
                                        key={category.categoryId}
                                        className={cn(
                                            'space-y-2 rounded-xl border p-3 text-sm',
                                            isOver &&
                                                'border-rose-300/70 bg-rose-50/40 dark:border-rose-900/60 dark:bg-rose-950/20',
                                        )}
                                    >
                                        <div className="flex flex-wrap items-baseline justify-between gap-2">
                                            <p className="font-medium">
                                                {category.categoryName}
                                            </p>
                                            <p
                                                className={cn(
                                                    'text-xs font-medium whitespace-nowrap tabular-nums',
                                                    isOver
                                                        ? 'text-rose-700 dark:text-rose-300'
                                                        : 'text-muted-foreground',
                                                )}
                                            >
                                                <CurrencyDisplay
                                                    amount={category.variance}
                                                    currency={currency}
                                                />{' '}
                                                {isOver
                                                    ? 'over budget'
                                                    : 'remaining'}
                                            </p>
                                        </div>
                                        <div className="h-1.5 w-full overflow-hidden rounded-full bg-muted">
                                            <div
                                                className={cn(
                                                    'h-full rounded-full transition-all',
                                                    isOver
                                                        ? 'bg-rose-500'
                                                        : 'bg-primary',
                                                )}
                                                style={{ width: `${pct}%` }}
                                            />
                                        </div>
                                        <div className="flex flex-wrap gap-x-4 gap-y-1 text-xs text-muted-foreground tabular-nums">
                                            <span className="whitespace-nowrap">
                                                Budgeted:{' '}
                                                <CurrencyDisplay
                                                    amount={category.budgeted}
                                                    currency={currency}
                                                />
                                            </span>
                                            <span className="whitespace-nowrap">
                                                Spent:{' '}
                                                <CurrencyDisplay
                                                    amount={category.spent}
                                                    currency={currency}
                                                />
                                            </span>
                                        </div>
                                    </article>
                                );
                            })}
                        </div>
                    ) : (
                        <EmptyState
                            title="No expense categories yet"
                            description="Category variance appears once budgets or expenses are recorded."
                            icon={ChartNoAxesCombined}
                        />
                    )}
                </div>

                <div className="space-y-4 rounded-2xl border bg-card p-5 shadow-xs">
                    <div className="flex items-center justify-between gap-3">
                        <div className="flex items-center gap-2">
                            <ReceiptText className="size-4 text-primary" />
                            <Heading
                                variant="small"
                                title="Recent expenses"
                                description="Latest recorded farm spending"
                            />
                        </div>
                        {currentTeamSlug && (
                            <Link
                                href={routes.finance.expenses.index(
                                    currentTeamSlug,
                                )}
                                className="shrink-0 text-xs font-medium text-primary hover:underline"
                            >
                                View all
                            </Link>
                        )}
                    </div>

                    {recentExpenses.length > 0 ? (
                        <div className="space-y-2.5">
                            {recentExpenses.map((expense) => (
                                <article
                                    key={expense.id}
                                    className="rounded-xl border p-3 text-sm"
                                >
                                    <div className="flex items-start justify-between gap-3">
                                        <div className="min-w-0">
                                            <p className="truncate font-medium">
                                                {expense.expenseCategoryName}
                                            </p>
                                            <p className="text-xs text-muted-foreground">
                                                {expense.farmName}
                                                {expense.incurredOn && (
                                                    <>
                                                        {' · '}
                                                        <DateDisplay
                                                            value={
                                                                expense.incurredOn
                                                            }
                                                        />
                                                    </>
                                                )}
                                            </p>
                                        </div>
                                        <div className="flex shrink-0 flex-col items-end gap-1">
                                            <CurrencyDisplay
                                                amount={expense.amount}
                                                currency={expense.currency}
                                                className="font-semibold"
                                            />
                                            <StatusBadge
                                                label={expense.statusLabel}
                                                tone={expenseStatusTone(
                                                    expense.status,
                                                )}
                                            />
                                        </div>
                                    </div>
                                </article>
                            ))}
                        </div>
                    ) : (
                        <EmptyState
                            title="No expenses recorded yet"
                            description="Recorded expenses will appear here with category and status."
                            icon={ReceiptText}
                        />
                    )}
                </div>
            </section>

            {investorMode && (
                <section className="grid gap-6 xl:grid-cols-2">
                    <div className="space-y-4 rounded-2xl border bg-card p-5 shadow-xs">
                        <div className="flex items-center justify-between gap-3">
                            <div className="flex items-center gap-2">
                                <Banknote className="size-4 text-primary" />
                                <Heading
                                    variant="small"
                                    title="Carry-forward"
                                    description="Release less spend across funding phases"
                                />
                            </div>
                            {currentTeamSlug && (
                                <Link
                                    href={routes.finance.fundingPhases.index(
                                        currentTeamSlug,
                                    )}
                                    className="shrink-0 text-xs font-medium text-primary hover:underline"
                                >
                                    Manage phases
                                </Link>
                            )}
                        </div>

                        {carryForward.phases.length > 0 ? (
                            <div className="space-y-2.5">
                                {carryForward.phases.map((phase) => {
                                    const deficit = phase.carryForwardMinor < 0;

                                    return (
                                        <article
                                            key={phase.phaseId}
                                            className={cn(
                                                'rounded-xl border p-3 text-sm',
                                                deficit &&
                                                    'border-rose-300/70 bg-rose-50/40 dark:border-rose-900/60 dark:bg-rose-950/20',
                                            )}
                                        >
                                            <div className="flex items-start justify-between gap-3">
                                                <p className="font-medium">
                                                    {phase.phaseName}
                                                </p>
                                                <StatusBadge
                                                    label={formatCurrency(
                                                        phase.carryForward,
                                                        currency,
                                                    )}
                                                    tone={
                                                        deficit
                                                            ? 'danger'
                                                            : 'secondary'
                                                    }
                                                    className="tabular-nums"
                                                />
                                            </div>
                                            <p className="mt-1.5 text-xs text-muted-foreground tabular-nums">
                                                Released{' '}
                                                <CurrencyDisplay
                                                    amount={phase.released}
                                                    currency={currency}
                                                />{' '}
                                                / spent{' '}
                                                <CurrencyDisplay
                                                    amount={phase.spent}
                                                    currency={currency}
                                                />
                                            </p>
                                        </article>
                                    );
                                })}
                            </div>
                        ) : (
                            <EmptyState
                                title="No funding phases yet"
                                description="Phase carry-forward balances will appear once funding phases are created."
                                icon={Banknote}
                            />
                        )}
                    </div>

                    <div className="space-y-4 rounded-2xl border bg-card p-5 shadow-xs">
                        <div className="flex items-center justify-between gap-3">
                            <div className="flex items-center gap-2">
                                <Landmark className="size-4 text-primary" />
                                <Heading
                                    variant="small"
                                    title="Recent external transfers"
                                    description="Recorded releases and reconciliation status"
                                />
                            </div>
                            {currentTeamSlug && (
                                <Link
                                    href={routes.finance.externalTransfers.index(
                                        currentTeamSlug,
                                    )}
                                    className="shrink-0 text-xs font-medium text-primary hover:underline"
                                >
                                    View all
                                </Link>
                            )}
                        </div>

                        {recentTransfers.length > 0 ? (
                            <div className="space-y-2.5">
                                {recentTransfers.map((transfer) => (
                                    <article
                                        key={transfer.id}
                                        className="rounded-xl border p-3 text-sm"
                                    >
                                        <div className="flex items-start justify-between gap-3">
                                            <div className="min-w-0">
                                                <p className="truncate font-medium">
                                                    {transfer.directionLabel} /{' '}
                                                    {transfer.transferType}
                                                </p>
                                                <p className="text-xs text-muted-foreground">
                                                    {transfer.farmName}
                                                    {transfer.transferredOn && (
                                                        <>
                                                            {' · '}
                                                            <DateDisplay
                                                                value={
                                                                    transfer.transferredOn
                                                                }
                                                            />
                                                        </>
                                                    )}
                                                </p>
                                            </div>
                                            <div className="flex shrink-0 flex-col items-end gap-1">
                                                <CurrencyDisplay
                                                    amount={transfer.amount}
                                                    currency={transfer.currency}
                                                    className="font-semibold"
                                                />
                                                <StatusBadge
                                                    label={transfer.statusLabel}
                                                    tone={transferStatusTone(
                                                        transfer.status,
                                                    )}
                                                />
                                            </div>
                                        </div>
                                    </article>
                                ))}
                            </div>
                        ) : (
                            <EmptyState
                                title="No external transfers recorded yet"
                                description="Incoming funding and outgoing disbursements appear here."
                                icon={Landmark}
                            />
                        )}
                    </div>
                </section>
            )}
        </div>
    );
}
