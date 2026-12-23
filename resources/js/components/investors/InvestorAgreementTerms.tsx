import { CurrencyDisplay } from '@/components/common/CurrencyDisplay';
import { DateDisplay } from '@/components/common/DateDisplay';
import type { InvestorAgreement } from '@/types/investors';

export type InvestorAgreementTermsProps = {
    agreement: InvestorAgreement;
};

export function InvestorAgreementTerms({
    agreement,
}: InvestorAgreementTermsProps) {
    const investorPct = Math.max(
        0,
        Math.min(100, agreement.investorProfitSharePercentage),
    );
    const farmPct = Math.max(
        0,
        Math.min(100, agreement.farmProfitSharePercentage),
    );

    return (
        <section
            aria-labelledby="agreement-terms-heading"
            className="space-y-6 rounded-2xl border bg-card p-5 shadow-xs sm:p-6"
        >
            <div>
                <h3
                    id="agreement-terms-heading"
                    className="text-base font-semibold tracking-tight"
                >
                    Agreement terms
                </h3>
                <p className="mt-0.5 text-sm text-muted-foreground">
                    Capital commitment, recorded funding, profit split, and
                    agreed scope.
                </p>
            </div>

            <dl className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
                <div className="min-w-0 rounded-xl bg-muted/40 p-3.5">
                    <dt className="text-xs font-medium text-muted-foreground">
                        Committed capital
                    </dt>
                    <dd className="mt-1.5 text-xl font-semibold break-words">
                        <CurrencyDisplay
                            amount={agreement.amountCommitted}
                            currency={agreement.currency}
                        />
                    </dd>
                    <dd className="mt-1 text-xs text-muted-foreground">
                        Total capital commitment agreed for this investment.
                    </dd>
                </div>
                <div className="min-w-0 rounded-xl bg-muted/40 p-3.5">
                    <dt className="text-xs font-medium text-muted-foreground">
                        Recorded funding
                    </dt>
                    <dd className="mt-1.5 text-xl font-semibold break-words">
                        <CurrencyDisplay
                            amount={agreement.amountFunded}
                            currency={agreement.currency}
                        />
                    </dd>
                    <dd className="mt-1 text-xs text-muted-foreground">
                        Funding recorded against this agreement, separate from
                        the commitment.
                    </dd>
                </div>
                <div className="rounded-xl bg-muted/40 p-3.5">
                    <dt className="text-xs font-medium text-muted-foreground">
                        Investor profit share
                    </dt>
                    <dd className="mt-1.5 text-xl font-semibold tabular-nums">
                        {agreement.investorProfitSharePercentage}%
                    </dd>
                    <dd className="mt-1 text-xs text-muted-foreground">
                        {agreement.investorName}
                    </dd>
                </div>
                <div className="rounded-xl bg-muted/40 p-3.5">
                    <dt className="text-xs font-medium text-muted-foreground">
                        Farm / operator profit share
                    </dt>
                    <dd className="mt-1.5 text-xl font-semibold tabular-nums">
                        {agreement.farmProfitSharePercentage}%
                    </dd>
                    <dd className="mt-1 text-xs text-muted-foreground">
                        {agreement.farmName}
                    </dd>
                </div>
            </dl>

            <div className="space-y-1.5">
                <div className="flex justify-between text-xs text-muted-foreground">
                    <span>
                        Profit split: Investor{' '}
                        {agreement.investorProfitSharePercentage}%
                    </span>
                    <span>
                        Farm / operator {agreement.farmProfitSharePercentage}%
                    </span>
                </div>
                <div
                    className="flex h-2 w-full overflow-hidden rounded-full bg-muted"
                    aria-hidden="true"
                >
                    <div
                        className="h-full bg-emerald-600 dark:bg-emerald-500"
                        style={{ width: `${investorPct}%` }}
                    />
                    <div
                        className="h-full bg-amber-500/80 dark:bg-amber-400/80"
                        style={{ width: `${farmPct}%` }}
                    />
                </div>
            </div>

            <div className="grid gap-6 border-t pt-5 lg:grid-cols-2">
                <section className="min-w-0 space-y-3">
                    <h4 className="text-sm font-semibold">
                        Crop, season and agreed scope
                    </h4>
                    {(agreement.productionCycleName ||
                        agreement.startsOn ||
                        agreement.endsOn) && (
                        <dl className="space-y-2 text-sm">
                            {agreement.productionCycleName && (
                                <div>
                                    <dt className="text-muted-foreground">
                                        Production cycle
                                    </dt>
                                    <dd className="font-medium">
                                        {agreement.productionCycleName}
                                    </dd>
                                </div>
                            )}
                            {(agreement.startsOn || agreement.endsOn) && (
                                <div>
                                    <dt className="text-muted-foreground">
                                        Agreement period
                                    </dt>
                                    <dd>
                                        {agreement.startsOn ? (
                                            <DateDisplay
                                                value={agreement.startsOn}
                                            />
                                        ) : (
                                            'Start not recorded'
                                        )}
                                        <span aria-hidden="true"> · </span>
                                        {agreement.endsOn ? (
                                            <>
                                                Ends{' '}
                                                <DateDisplay
                                                    value={agreement.endsOn}
                                                />
                                            </>
                                        ) : (
                                            'End not recorded'
                                        )}
                                    </dd>
                                </div>
                            )}
                        </dl>
                    )}
                    <p className="text-sm leading-7 break-words whitespace-pre-line">
                        {agreement.publicNotes ||
                            'No crop or season breakdown has been recorded for this agreement.'}
                    </p>
                </section>

                <section className="min-w-0 space-y-3">
                    <h4 className="text-sm font-semibold">
                        Funding and profit-sharing terms
                    </h4>
                    <dl className="space-y-4 text-sm">
                        <div>
                            <dt className="text-muted-foreground">
                                Capital recovery
                            </dt>
                            <dd className="mt-1 font-medium">
                                {agreement.capitalRecoveryRuleLabel}
                            </dd>
                            <dd className="mt-1 leading-6 text-muted-foreground">
                                The agreed capital treatment applies before
                                profit is shared. See the agreement scope and
                                document for its conditions.
                            </dd>
                        </div>
                        {agreement.fundingModel && (
                            <div>
                                <dt className="text-muted-foreground">
                                    Funding arrangement
                                </dt>
                                <dd className="mt-1 leading-6 break-words whitespace-pre-line">
                                    {agreement.fundingModel}
                                </dd>
                            </div>
                        )}
                        {agreement.roleResponsibilities && (
                            <div>
                                <dt className="text-muted-foreground">
                                    Responsibilities
                                </dt>
                                <dd className="mt-1 leading-6 break-words whitespace-pre-line">
                                    {agreement.roleResponsibilities}
                                </dd>
                            </div>
                        )}
                    </dl>
                </section>
            </div>
        </section>
    );
}

export default InvestorAgreementTerms;
