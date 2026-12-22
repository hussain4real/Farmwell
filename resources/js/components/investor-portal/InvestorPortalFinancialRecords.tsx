import { Paperclip } from 'lucide-react';
import { useState } from 'react';
import { CurrencyDisplay } from '@/components/common/CurrencyDisplay';
import { DateDisplay } from '@/components/common/DateDisplay';
import { Heading } from '@/components/common/Heading';
import { Badge } from '@/components/ui/badge';
import type { InvestorPortalAgreement } from '@/types/investors';
import { InvestorPortalFundingTimeline } from './InvestorPortalFundingTimeline';

type SectionFilter =
    | 'all'
    | 'timeline'
    | 'transfers_expenses'
    | 'harvests_sales'
    | 'distributions';

const sectionOptions: Array<{ value: SectionFilter; label: string }> = [
    { value: 'all', label: 'All records' },
    { value: 'timeline', label: 'Funding timeline' },
    { value: 'transfers_expenses', label: 'Transfers & expenses' },
    { value: 'harvests_sales', label: 'Harvests & sales' },
    { value: 'distributions', label: 'Distributions' },
];

export type InvestorPortalFinancialRecordsProps = {
    agreement: InvestorPortalAgreement;
};

export function InvestorPortalFinancialRecords({
    agreement,
}: InvestorPortalFinancialRecordsProps) {
    const [activeSection, setActiveSection] = useState<SectionFilter>('all');
    const showSection = (section: Exclude<SectionFilter, 'all'>) =>
        activeSection === 'all' || activeSection === section;

    return (
        <div className="space-y-6">
            <section className="rounded-2xl border bg-card p-4 shadow-xs sm:p-5">
                <dl className="grid grid-cols-2 gap-4 sm:grid-cols-4">
                    <div>
                        <dt className="text-xs text-muted-foreground">
                            Recorded funding
                        </dt>
                        <dd className="mt-0.5 font-semibold">
                            <CurrencyDisplay
                                amount={agreement.amountFunded}
                                currency={agreement.currency}
                            />
                        </dd>
                    </div>
                    <div>
                        <dt className="text-xs text-muted-foreground">
                            Capital recovered
                        </dt>
                        <dd className="mt-0.5 font-semibold">
                            <CurrencyDisplay
                                amount={agreement.summary.capitalRecovered}
                                currency={agreement.currency}
                            />
                        </dd>
                    </div>
                    <div>
                        <dt className="text-xs text-muted-foreground">
                            Unrecovered capital
                        </dt>
                        <dd className="mt-0.5 font-semibold">
                            <CurrencyDisplay
                                amount={agreement.summary.unrecoveredCapital}
                                currency={agreement.currency}
                            />
                        </dd>
                    </div>
                    <div>
                        <dt className="text-xs text-muted-foreground">
                            Investor profit share
                        </dt>
                        <dd className="mt-0.5 font-semibold">
                            <CurrencyDisplay
                                amount={agreement.summary.investorShare}
                                currency={agreement.currency}
                            />
                        </dd>
                    </div>
                </dl>
            </section>

            <div
                role="group"
                aria-label="Filter financial sections"
                className="flex flex-wrap gap-1.5"
            >
                {sectionOptions.map((option) => (
                    <button
                        key={option.value}
                        type="button"
                        onClick={() => setActiveSection(option.value)}
                        className={`inline-flex h-8 items-center rounded-md border px-3 text-xs font-medium transition-colors ${
                            activeSection === option.value
                                ? 'border-primary bg-primary text-primary-foreground'
                                : 'border-border bg-background text-foreground hover:bg-muted'
                        }`}
                    >
                        {option.label}
                    </button>
                ))}
            </div>

            <div className="grid gap-x-8 gap-y-6 lg:grid-cols-2">
                {showSection('timeline') && (
                    <InvestorPortalFundingTimeline
                        groups={agreement.fundingTimeline}
                        className="lg:col-span-2"
                    />
                )}

                {showSection('transfers_expenses') && (
                    <section className="space-y-3">
                        <Heading
                            variant="small"
                            title="External transfers"
                            description="Approved recorded releases and proof"
                        />
                        {agreement.externalTransfers.length > 0 ? (
                            <div className="space-y-3">
                                {agreement.externalTransfers.map((transfer) => (
                                    <div
                                        key={transfer.id}
                                        className="rounded-xl border bg-card p-3.5 text-sm shadow-xs"
                                    >
                                        <div className="flex items-start justify-between gap-3">
                                            <p className="font-medium capitalize">
                                                {transfer.transferType.replaceAll(
                                                    '_',
                                                    ' ',
                                                )}
                                            </p>
                                            <Badge variant="secondary">
                                                <CurrencyDisplay
                                                    amount={transfer.amount}
                                                    currency={transfer.currency}
                                                />
                                            </Badge>
                                        </div>
                                        <p className="mt-1 text-xs text-muted-foreground">
                                            <DateDisplay
                                                value={transfer.transferredOn}
                                            />
                                        </p>
                                        {transfer.proof.length > 0 && (
                                            <div className="mt-2.5 flex flex-wrap gap-2">
                                                {transfer.proof.map((proof) => (
                                                    <a
                                                        key={proof.id}
                                                        href={proof.downloadUrl}
                                                        className="inline-flex items-center gap-1.5 rounded-md border px-2.5 py-1 text-xs font-medium underline-offset-4 hover:bg-muted hover:underline"
                                                    >
                                                        <Paperclip
                                                            className="size-3"
                                                            aria-hidden="true"
                                                        />
                                                        {proof.fileName}
                                                    </a>
                                                ))}
                                            </div>
                                        )}
                                    </div>
                                ))}
                            </div>
                        ) : (
                            <p className="rounded-xl border border-dashed p-4 text-sm text-muted-foreground">
                                No approved external transfers yet.
                            </p>
                        )}
                    </section>
                )}

                {showSection('transfers_expenses') && (
                    <section className="space-y-3">
                        <Heading
                            variant="small"
                            title="Approved expenses"
                            description="Category, amount, status, and receipt evidence"
                        />
                        {agreement.expenses.length > 0 ? (
                            <div className="space-y-3">
                                {agreement.expenses.map((expense) => (
                                    <div
                                        key={expense.id}
                                        className="rounded-xl border bg-card p-3.5 text-sm shadow-xs"
                                    >
                                        <div className="flex items-start justify-between gap-3">
                                            <div>
                                                <p className="font-medium">
                                                    {expense.categoryName}
                                                </p>
                                                <p className="text-xs text-muted-foreground">
                                                    <DateDisplay
                                                        value={
                                                            expense.incurredOn
                                                        }
                                                    />
                                                </p>
                                            </div>
                                            <Badge variant="secondary">
                                                <CurrencyDisplay
                                                    amount={expense.amount}
                                                    currency={expense.currency}
                                                />
                                            </Badge>
                                        </div>
                                        <p className="mt-2">
                                            {expense.description}
                                        </p>
                                        {expense.receipts.length > 0 && (
                                            <div className="mt-2.5 flex flex-wrap gap-2">
                                                {expense.receipts.map(
                                                    (receipt) => (
                                                        <a
                                                            key={receipt.id}
                                                            href={
                                                                receipt.downloadUrl
                                                            }
                                                            className="inline-flex items-center gap-1.5 rounded-md border px-2.5 py-1 text-xs font-medium underline-offset-4 hover:bg-muted hover:underline"
                                                        >
                                                            <Paperclip
                                                                className="size-3"
                                                                aria-hidden="true"
                                                            />
                                                            {receipt.fileName}
                                                        </a>
                                                    ),
                                                )}
                                            </div>
                                        )}
                                    </div>
                                ))}
                            </div>
                        ) : (
                            <p className="rounded-xl border border-dashed p-4 text-sm text-muted-foreground">
                                No approved expenses yet.
                            </p>
                        )}
                    </section>
                )}

                {showSection('harvests_sales') && (
                    <section className="space-y-3">
                        <Heading
                            variant="small"
                            title="Harvest output"
                            description="Approved output entries and evidence"
                        />
                        {agreement.harvestRecords.length > 0 ? (
                            <div className="space-y-3">
                                {agreement.harvestRecords.map((harvest) => (
                                    <div
                                        key={harvest.id}
                                        className="rounded-xl border bg-card p-3.5 text-sm shadow-xs"
                                    >
                                        <div className="flex items-start justify-between gap-3">
                                            <p className="font-medium">
                                                {harvest.commodityName}
                                            </p>
                                            <Badge variant="secondary">
                                                {harvest.statusLabel}
                                            </Badge>
                                        </div>
                                        <p className="mt-1 text-xs text-muted-foreground">
                                            {harvest.stageLabel} ·{' '}
                                            <DateDisplay
                                                value={harvest.harvestedOn}
                                            />
                                        </p>
                                        <p className="mt-2 font-medium tabular-nums">
                                            {harvest.quantity}{' '}
                                            {harvest.quantityUnit}
                                        </p>
                                        {harvest.qualityNotes && (
                                            <p className="mt-1 text-xs text-muted-foreground">
                                                {harvest.qualityNotes}
                                            </p>
                                        )}
                                        {harvest.evidence.length > 0 && (
                                            <div className="mt-2.5 flex flex-wrap gap-2">
                                                {harvest.evidence.map(
                                                    (evidence) => (
                                                        <a
                                                            key={evidence.id}
                                                            href={
                                                                evidence.downloadUrl
                                                            }
                                                            className="inline-flex items-center gap-1.5 rounded-md border px-2.5 py-1 text-xs font-medium underline-offset-4 hover:bg-muted hover:underline"
                                                        >
                                                            <Paperclip
                                                                className="size-3"
                                                                aria-hidden="true"
                                                            />
                                                            {evidence.fileName}
                                                        </a>
                                                    ),
                                                )}
                                            </div>
                                        )}
                                    </div>
                                ))}
                            </div>
                        ) : (
                            <p className="rounded-xl border border-dashed p-4 text-sm text-muted-foreground">
                                No approved harvest output yet.
                            </p>
                        )}
                    </section>
                )}

                {showSection('harvests_sales') && (
                    <section className="space-y-3">
                        <Heading
                            variant="small"
                            title="Sales"
                            description="Approved buyer records and net proceeds"
                        />
                        {agreement.saleRecords.length > 0 ? (
                            <div className="space-y-3">
                                {agreement.saleRecords.map((sale) => (
                                    <div
                                        key={sale.id}
                                        className="rounded-xl border bg-card p-3.5 text-sm shadow-xs"
                                    >
                                        <div className="flex items-start justify-between gap-3">
                                            <div>
                                                <p className="font-medium">
                                                    {sale.buyerName}
                                                </p>
                                                <p className="text-xs text-muted-foreground">
                                                    {sale.commodityName} ·{' '}
                                                    <DateDisplay
                                                        value={sale.soldOn}
                                                    />
                                                </p>
                                            </div>
                                            <Badge variant="secondary">
                                                <CurrencyDisplay
                                                    amount={sale.netAmount}
                                                    currency={sale.currency}
                                                />
                                            </Badge>
                                        </div>
                                        <p className="mt-2 text-xs text-muted-foreground">
                                            {sale.quantity} {sale.quantityUnit}{' '}
                                            · Gross{' '}
                                            <CurrencyDisplay
                                                amount={sale.grossAmount}
                                                currency={sale.currency}
                                            />
                                            , deductions{' '}
                                            <CurrencyDisplay
                                                amount={sale.deductionAmount}
                                                currency={sale.currency}
                                            />{' '}
                                            · {sale.paymentStatusLabel}
                                        </p>
                                        {sale.evidence.length > 0 && (
                                            <div className="mt-2.5 flex flex-wrap gap-2">
                                                {sale.evidence.map(
                                                    (evidence) => (
                                                        <a
                                                            key={evidence.id}
                                                            href={
                                                                evidence.downloadUrl
                                                            }
                                                            className="inline-flex items-center gap-1.5 rounded-md border px-2.5 py-1 text-xs font-medium underline-offset-4 hover:bg-muted hover:underline"
                                                        >
                                                            <Paperclip
                                                                className="size-3"
                                                                aria-hidden="true"
                                                            />
                                                            {evidence.fileName}
                                                        </a>
                                                    ),
                                                )}
                                            </div>
                                        )}
                                    </div>
                                ))}
                            </div>
                        ) : (
                            <p className="rounded-xl border border-dashed p-4 text-sm text-muted-foreground">
                                No approved sales yet.
                            </p>
                        )}
                    </section>
                )}

                {showSection('distributions') && (
                    <section className="space-y-3 lg:col-span-2">
                        <Heading
                            variant="small"
                            title="Distributions"
                            description="Capital recovery before profit share"
                        />
                        {agreement.distributionRecords.length > 0 ? (
                            <div className="grid gap-3 md:grid-cols-2">
                                {agreement.distributionRecords.map(
                                    (distribution) => (
                                        <div
                                            key={distribution.id}
                                            className="rounded-xl border bg-card p-3.5 text-sm shadow-xs"
                                        >
                                            <div className="flex items-start justify-between gap-3">
                                                <div>
                                                    <p className="font-medium">
                                                        {distribution.buyerName}
                                                    </p>
                                                    <p className="text-xs text-muted-foreground">
                                                        <DateDisplay
                                                            value={
                                                                distribution.calculatedAt
                                                            }
                                                        />
                                                    </p>
                                                </div>
                                                <Badge variant="secondary">
                                                    {distribution.statusLabel}
                                                </Badge>
                                            </div>
                                            <p className="mt-2">
                                                Capital{' '}
                                                <CurrencyDisplay
                                                    amount={
                                                        distribution.capitalRecovered
                                                    }
                                                    currency={
                                                        distribution.currency
                                                    }
                                                />
                                                , profit{' '}
                                                <CurrencyDisplay
                                                    amount={
                                                        distribution.netProfit
                                                    }
                                                    currency={
                                                        distribution.currency
                                                    }
                                                />
                                            </p>
                                            <p className="mt-1 text-muted-foreground">
                                                Investor{' '}
                                                <CurrencyDisplay
                                                    amount={
                                                        distribution.investorShare
                                                    }
                                                    currency={
                                                        distribution.currency
                                                    }
                                                />{' '}
                                                / farm{' '}
                                                <CurrencyDisplay
                                                    amount={
                                                        distribution.farmShare
                                                    }
                                                    currency={
                                                        distribution.currency
                                                    }
                                                />
                                            </p>
                                        </div>
                                    ),
                                )}
                            </div>
                        ) : (
                            <p className="rounded-xl border border-dashed p-4 text-sm text-muted-foreground">
                                No approved distributions yet.
                            </p>
                        )}
                    </section>
                )}
            </div>
        </div>
    );
}

export default InvestorPortalFinancialRecords;
