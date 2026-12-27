import { Head } from '@inertiajs/react';
import {
    ArrowRight,
    Check,
    CheckCircle2,
    MessageSquare,
    Minus,
    ShieldCheck,
} from 'lucide-react';
import { routes } from '@/routes';
import {
    FaqAccordion,
    formatNgnFromMinor,
    formatUsdReference,
    joinOrigin,
    MARKETING_PLAN_FEATURES,
    MARKETING_STYLE_CSS,
    MarketingFooter,
    MarketingHeader,
    resolvePublicPricing,
    useMarketingHomeUrl,
} from './Welcome';
import type { FaqEntry, MarketingPageProps } from './Welcome';

type ComparisonValue = boolean | string;

type ComparisonRow = {
    category: string;
    feature: string;
    starter: ComparisonValue;
    pro: ComparisonValue;
    investor: ComparisonValue;
};

const COMPARISON_ROWS: ComparisonRow[] = [
    {
        category: 'Workspace & Scale',
        feature: 'Active farms (Sample Farm excluded)',
        starter: '1 farm',
        pro: 'Unlimited',
        investor: 'Unlimited',
    },
    {
        category: 'Workspace & Scale',
        feature: 'Team members & supervisors',
        starter: '2 email members',
        pro: 'Unlimited',
        investor: 'Unlimited',
    },
    {
        category: 'Workspace & Scale',
        feature: '1-click Sample Farm sandbox',
        starter: true,
        pro: true,
        investor: true,
    },
    {
        category: 'Field Operations',
        feature: 'Daily ops, stock, health, harvests & sales',
        starter: true,
        pro: true,
        investor: true,
    },
    {
        category: 'Field Operations',
        feature: 'Offline-capable mobile PWA',
        starter: true,
        pro: true,
        investor: true,
    },
    {
        category: 'Field Operations',
        feature: 'SMS Phone OTP worker invites',
        starter: false,
        pro: true,
        investor: true,
    },
    {
        category: 'AI & WhatsApp',
        feature: 'Web AI Copilot',
        starter: '5 prompts / month',
        pro: 'Unlimited',
        investor: 'Unlimited',
    },
    {
        category: 'AI & WhatsApp',
        feature: 'WhatsApp AI Copilot & intake triage',
        starter: false,
        pro: true,
        investor: true,
    },
    {
        category: 'AI & WhatsApp',
        feature: 'Reviewed AI Summaries',
        starter: false,
        pro: false,
        investor: true,
    },
    {
        category: 'Exports & Reporting',
        feature: 'Excel exports',
        starter: false,
        pro: true,
        investor: true,
    },
    {
        category: 'Exports & Reporting',
        feature: 'Capital-first PDF statements',
        starter: false,
        pro: false,
        investor: true,
    },
    {
        category: 'Investor Governance',
        feature: 'Investor Transparency Mode & portal agreements',
        starter: false,
        pro: false,
        investor: 'Unlimited',
    },
    {
        category: 'Investor Governance',
        feature: 'Threshold approvals',
        starter: false,
        pro: false,
        investor: true,
    },
];

const BILLING_FAQS: FaqEntry[] = [
    {
        question: 'Do I need a card to start the 60-day free trial?',
        answer: 'No. Every eligible new workspace can start a full 60-day trial on Pro Farm or Investor / Pilot without entering payment details—enough time to run a full 7-week broiler batch end-to-end.',
    },
    {
        question: 'How does annual billing save 17%?',
        answer: 'Annual plans charge for 10 months and give you 12 full months of access: Pro Farm is ₦150,000/year (~$100/year) instead of ₦180,000/year, and Investor / Pilot is ₦450,000/year (~$300/year) instead of ₦540,000/year.',
    },
    {
        question: 'Which currency am I actually charged in?',
        answer: 'Paystack settles subscriptions in Nigerian Naira (NGN). USD amounts are displayed strictly as approximate reference points for international and diaspora stakeholders; your bank or card issuer may apply its own FX rate when paying with a foreign card.',
    },
    {
        question: 'Can I cancel or change plans anytime?',
        answer: 'Yes. Workspace owners can manage subscriptions or cancel anytime from Workspace Billing via Paystack. Cancellations take effect at the end of your current billing period, and you can export or keep reading historical records on Starter (Free).',
    },
    {
        question: 'What happens if a renewal payment fails?',
        answer: 'We provide a 7-day past-due grace period so farm operations are never abruptly interrupted. If payment is still unresolved after 7 days, the workspace moves to Starter (Free) limits without deleting any data.',
    },
    {
        question:
            'Are investor payouts processed through Paystack or Farmwell?',
        answer: 'No. Paystack is used solely for Farmwell software subscriptions. Farmwell is non-custodial and never holds, pools, or disburses investor funds; external transfers between farmers and backers are recorded for transparency only.',
    },
];

function renderComparisonValue(value: ComparisonValue) {
    if (value === true) {
        return (
            <span className="inline-flex items-center gap-1.5 font-medium text-[#1b4d3e] dark:text-emerald-300">
                <Check className="size-4 shrink-0" aria-hidden="true" />
                <span className="sr-only">Included</span>
            </span>
        );
    }

    if (value === false) {
        return (
            <span className="inline-flex items-center gap-1.5 text-muted-foreground/70">
                <Minus className="size-4 shrink-0" aria-hidden="true" />
                <span className="sr-only">Not included</span>
            </span>
        );
    }

    return <span className="text-sm font-medium text-foreground">{value}</span>;
}

export default function Pricing({
    publicAppOrigin,
    pricing,
    trialDays,
    whatsappSalesUrl,
}: MarketingPageProps) {
    const { user, homeUrl } = useMarketingHomeUrl();
    const catalog = resolvePublicPricing(pricing, trialDays, whatsappSalesUrl);
    const registerUrl = joinOrigin(publicAppOrigin, routes.register());

    return (
        <div className="min-h-screen bg-[#f6f8f4] text-[#142c22] dark:bg-background dark:text-foreground">
            <Head title="Pricing" />
            <style dangerouslySetInnerHTML={{ __html: MARKETING_STYLE_CSS }} />

            <MarketingHeader
                activePage="pricing"
                publicAppOrigin={publicAppOrigin}
                user={user}
                homeUrl={homeUrl}
                trialDays={catalog.trialDays}
            />

            <main className="mx-auto max-w-6xl space-y-16 px-6 py-12 sm:px-8 md:space-y-20 md:py-16">
                <section className="mx-auto max-w-3xl space-y-4 text-center">
                    <span className="inline-flex items-center gap-2 rounded-full border border-emerald-200 bg-emerald-50 px-3.5 py-1 text-xs font-semibold text-emerald-900 dark:border-emerald-900 dark:bg-emerald-950/60 dark:text-emerald-200">
                        Transparent NGN &amp; USD Reference Pricing
                    </span>
                    <h1 className="text-4xl leading-[1.1] font-semibold tracking-tight sm:text-5xl">
                        Simple plans for every farm size
                    </h1>
                    <p className="text-base leading-7 text-muted-foreground sm:text-lg">
                        Start free forever on Starter, or test full commercial
                        and investor workflows free for {catalog.trialDays}{' '}
                        days. Pay in Nigerian Naira via Paystack when you are
                        ready to grow.
                    </p>
                </section>

                <section
                    aria-labelledby="trial-banner-heading"
                    className="flex flex-col gap-5 rounded-3xl border border-[#245c4b]/25 bg-gradient-to-br from-[#1b4d3e] to-[#113328] p-6 text-white shadow-md sm:p-8 lg:flex-row lg:items-center lg:justify-between"
                >
                    <div className="max-w-2xl space-y-2">
                        <p className="inline-flex items-center gap-1.5 text-xs font-semibold tracking-wider text-emerald-200 uppercase">
                            <ShieldCheck
                                className="size-4"
                                aria-hidden="true"
                            />
                            {catalog.trialDays}-Day Full Trial
                        </p>
                        <h2
                            id="trial-banner-heading"
                            className="text-2xl font-semibold tracking-tight sm:text-3xl"
                        >
                            Run an entire 7-week broiler batch free &mdash; no
                            card required
                        </h2>
                        <p className="text-sm leading-6 text-emerald-100/90">
                            Unlock unlimited Web &amp; WhatsApp AI Copilot,
                            WhatsApp intake triage, Excel exports, and Investor
                            Transparency Mode with capital-first PDF statements
                            and reviewed AI Summaries. Step down to Starter
                            (Free) anytime with zero data loss.
                        </p>
                    </div>
                    <div className="flex shrink-0 flex-wrap gap-3">
                        <a
                            href={user ? homeUrl : registerUrl}
                            className="inline-flex items-center gap-2 rounded-lg bg-white px-5 py-3 text-sm font-semibold text-[#142c22] shadow-xs transition-colors hover:bg-emerald-50 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white"
                        >
                            {user
                                ? 'Open workspace'
                                : `Start ${catalog.trialDays}-day free trial`}
                            <ArrowRight className="size-4" aria-hidden="true" />
                        </a>
                        {catalog.whatsappSalesUrl && (
                            <a
                                href={catalog.whatsappSalesUrl}
                                target="_blank"
                                rel="noreferrer"
                                className="inline-flex items-center gap-1.5 rounded-lg border border-white/30 bg-white/10 px-4 py-3 text-sm font-semibold text-white transition-colors hover:bg-white/20 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white"
                            >
                                <MessageSquare
                                    className="size-4"
                                    aria-hidden="true"
                                />
                                WhatsApp sales
                            </a>
                        )}
                    </div>
                </section>

                <section aria-labelledby="plans-heading" className="space-y-4">
                    <h2 id="plans-heading" className="sr-only">
                        Subscription plans
                    </h2>
                    <div className="grid gap-6 lg:grid-cols-3">
                        {catalog.plans.map((plan) => {
                            const isFree = plan.monthlyNgnMinor === 0;
                            const ctaHref = joinOrigin(
                                publicAppOrigin,
                                isFree
                                    ? routes.register()
                                    : routes.register({ plan: plan.key }),
                            );
                            const monthlyEquivalent = Math.round(
                                plan.annualNgnMinor / 12,
                            );

                            return (
                                <article
                                    key={plan.key}
                                    className={`flex flex-col rounded-2xl border bg-card p-6 shadow-xs sm:p-7 ${
                                        plan.popular
                                            ? 'border-[#1b4d3e] ring-2 ring-[#1b4d3e]/15 dark:border-emerald-400 dark:ring-emerald-400/20'
                                            : ''
                                    }`}
                                >
                                    <div className="flex items-start justify-between gap-2">
                                        <div>
                                            <h3 className="text-xl font-semibold">
                                                {plan.label}
                                            </h3>
                                            <p className="mt-1.5 text-sm leading-5 text-muted-foreground">
                                                {plan.tagline}
                                            </p>
                                        </div>
                                        {plan.popular && (
                                            <span className="shrink-0 rounded-full bg-[#1b4d3e] px-2.5 py-0.5 text-[11px] font-semibold text-white">
                                                Popular
                                            </span>
                                        )}
                                    </div>

                                    <div className="mt-6 grid gap-3 sm:grid-cols-2 lg:grid-cols-1">
                                        <div className="rounded-xl border border-border/80 bg-muted/30 p-3.5 tabular-nums">
                                            <p className="text-[11px] font-semibold tracking-wide text-muted-foreground uppercase">
                                                Monthly
                                            </p>
                                            <p className="mt-1 text-2xl font-semibold tracking-tight">
                                                {formatNgnFromMinor(
                                                    plan.monthlyNgnMinor,
                                                )}
                                                <span className="ml-1 text-xs font-normal text-muted-foreground">
                                                    {isFree ? 'forever' : '/mo'}
                                                </span>
                                            </p>
                                            <p className="mt-0.5 text-xs text-muted-foreground">
                                                {formatUsdReference(
                                                    plan.monthlyUsdDisplay,
                                                )}
                                                {isFree
                                                    ? ' · Free forever'
                                                    : '/mo approx. USD'}
                                            </p>
                                        </div>

                                        <div
                                            className={`rounded-xl border p-3.5 tabular-nums ${
                                                isFree
                                                    ? 'border-border/80 bg-muted/20'
                                                    : 'border-emerald-200 bg-emerald-50/70 dark:border-emerald-900 dark:bg-emerald-950/40'
                                            }`}
                                        >
                                            <div className="flex items-center justify-between gap-2">
                                                <p className="text-[11px] font-semibold tracking-wide text-muted-foreground uppercase">
                                                    Annual
                                                </p>
                                                {!isFree && (
                                                    <span className="rounded-full bg-[#1b4d3e] px-2 py-0.5 text-[10px] font-semibold text-white">
                                                        Save 17%
                                                    </span>
                                                )}
                                            </div>
                                            <p className="mt-1 text-2xl font-semibold tracking-tight">
                                                {formatNgnFromMinor(
                                                    plan.annualNgnMinor,
                                                )}
                                                <span className="ml-1 text-xs font-normal text-muted-foreground">
                                                    {isFree ? 'forever' : '/yr'}
                                                </span>
                                            </p>
                                            <p className="mt-0.5 text-xs text-muted-foreground">
                                                {isFree
                                                    ? 'No credit card required'
                                                    : `${formatNgnFromMinor(monthlyEquivalent)}/mo eq. · ${formatUsdReference(plan.annualUsdDisplay)}/yr`}
                                            </p>
                                        </div>
                                    </div>

                                    <ul className="mt-6 grow space-y-2.5 text-sm text-muted-foreground">
                                        {MARKETING_PLAN_FEATURES[plan.key].map(
                                            (feature) => (
                                                <li
                                                    key={feature}
                                                    className="flex items-start gap-2"
                                                >
                                                    <CheckCircle2
                                                        className="mt-0.5 size-4 shrink-0 text-[#1b4d3e] dark:text-emerald-300"
                                                        aria-hidden="true"
                                                    />
                                                    <span>{feature}</span>
                                                </li>
                                            ),
                                        )}
                                    </ul>

                                    <a
                                        href={ctaHref}
                                        className={`mt-6 inline-flex items-center justify-center gap-2 rounded-lg px-4 py-3 text-sm font-semibold transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring ${
                                            plan.popular
                                                ? 'bg-[#1b4d3e] text-white hover:bg-[#256652]'
                                                : 'border border-border bg-background text-foreground hover:bg-accent'
                                        }`}
                                    >
                                        {isFree
                                            ? 'Start free'
                                            : `Start ${catalog.trialDays}-day trial`}
                                        <ArrowRight
                                            className="size-4"
                                            aria-hidden="true"
                                        />
                                    </a>
                                </article>
                            );
                        })}
                    </div>
                    <p className="text-center text-xs text-muted-foreground">
                        All paid subscriptions are billed in Nigerian Naira
                        (NGN) via Paystack. USD values are approximate reference
                        amounts. Need custom multi-estate rollout support? Email{' '}
                        <a
                            href={`mailto:${catalog.supportEmail}`}
                            className="font-medium text-foreground underline underline-offset-2"
                        >
                            {catalog.supportEmail}
                        </a>
                        .
                    </p>
                </section>

                <section
                    aria-labelledby="plan-comparison-heading"
                    className="space-y-4"
                >
                    <div className="space-y-1.5">
                        <h2
                            id="plan-comparison-heading"
                            className="text-2xl font-semibold tracking-tight sm:text-3xl"
                        >
                            Compare every feature
                        </h2>
                        <p className="text-sm text-muted-foreground">
                            Starter stays free forever. Paid plans unlock higher
                            limits, unlimited AI, and investor reporting.
                        </p>
                    </div>

                    <div
                        tabIndex={0}
                        role="region"
                        aria-labelledby="plan-comparison-caption"
                        className="fw-table-wrap rounded-2xl border bg-card shadow-xs focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
                    >
                        <table className="text-left text-sm">
                            <caption
                                id="plan-comparison-caption"
                                className="sr-only"
                            >
                                Feature comparison across Starter (Free), Pro
                                Farm, and Investor / Pilot plans
                            </caption>
                            <thead className="bg-muted/90 backdrop-blur-xs">
                                <tr>
                                    <th
                                        scope="col"
                                        className="border-b border-border px-5 py-3.5 font-semibold text-foreground"
                                    >
                                        Feature
                                    </th>
                                    <th
                                        scope="col"
                                        className="border-b border-border px-5 py-3.5 font-semibold text-foreground"
                                    >
                                        Starter (Free)
                                    </th>
                                    <th
                                        scope="col"
                                        className="border-b border-border bg-emerald-50/90 px-5 py-3.5 font-semibold text-[#1b4d3e] dark:bg-emerald-950/60 dark:text-emerald-200"
                                    >
                                        Pro Farm
                                    </th>
                                    <th
                                        scope="col"
                                        className="border-b border-border px-5 py-3.5 font-semibold text-foreground"
                                    >
                                        Investor / Pilot
                                    </th>
                                </tr>
                            </thead>
                            <tbody>
                                {COMPARISON_ROWS.map((row) => (
                                    <tr
                                        key={`${row.category}-${row.feature}`}
                                        className="border-b border-border/70 last:border-b-0"
                                    >
                                        <th
                                            scope="row"
                                            className="border-b border-border/60 bg-card px-5 py-3.5 font-medium text-foreground"
                                        >
                                            <span className="block text-[11px] font-medium tracking-wide text-muted-foreground uppercase">
                                                {row.category}
                                            </span>
                                            <span>{row.feature}</span>
                                        </th>
                                        <td
                                            data-plan-label="Starter (Free)"
                                            className="border-b border-border/60 px-5 py-3.5"
                                        >
                                            {renderComparisonValue(row.starter)}
                                        </td>
                                        <td
                                            data-plan-label="Pro Farm"
                                            className="border-b border-border/60 bg-emerald-50/40 px-5 py-3.5 dark:bg-emerald-950/25"
                                        >
                                            {renderComparisonValue(row.pro)}
                                        </td>
                                        <td
                                            data-plan-label="Investor / Pilot"
                                            className="border-b border-border/60 px-5 py-3.5"
                                        >
                                            {renderComparisonValue(
                                                row.investor,
                                            )}
                                        </td>
                                    </tr>
                                ))}
                            </tbody>
                        </table>
                    </div>
                </section>

                <FaqAccordion
                    headingId="billing-faq-heading"
                    heading="Billing & Trial FAQ"
                    subheading="Everything to know about our 60-day trial, Paystack recurring billing, and non-custodial terms."
                    items={BILLING_FAQS}
                />
            </main>

            <MarketingFooter
                publicAppOrigin={publicAppOrigin}
                supportEmail={catalog.supportEmail}
                whatsappSalesUrl={catalog.whatsappSalesUrl}
            />
        </div>
    );
}
