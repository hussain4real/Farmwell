import { Head, Link, router, usePage } from '@inertiajs/react';
import {
    AlertTriangle,
    ArrowRight,
    Bird,
    Bot,
    CheckCircle2,
    ChevronDown,
    FileSpreadsheet,
    Fish,
    Landmark,
    MessageSquare,
    ShieldCheck,
    Smartphone,
    Sprout,
    WifiOff,
} from 'lucide-react';
import { useEffect } from 'react';
import { isStandaloneApp } from '@/lib/installApp';
import { routes } from '@/routes';

export type PublicPlanKey = 'starter' | 'pro' | 'investor';

export type PublicPlanPrice = {
    key: PublicPlanKey;
    label: string;
    tagline: string;
    monthlyNgnMinor: number;
    annualNgnMinor: number;
    monthlyUsdDisplay: number;
    annualUsdDisplay: number;
    popular?: boolean;
    checkoutAvailableMonthly?: boolean;
    checkoutAvailableAnnual?: boolean;
};

export type PublicPricingCatalog = {
    trialDays: number;
    starterAiMonthlyLimit: number;
    supportEmail: string;
    whatsappSalesUrl: string | null;
    paystackEnabled: boolean;
    plans: PublicPlanPrice[];
};

export type MarketingPageProps = {
    publicAppOrigin?: string;
    pricing?: PublicPricingCatalog;
    trialDays?: number;
    whatsappSalesUrl?: string | null;
};

export type FaqEntry = {
    question: string;
    answer: string;
};

export const DEFAULT_PUBLIC_PRICING: PublicPricingCatalog = {
    trialDays: 60,
    starterAiMonthlyLimit: 5,
    supportEmail: 'support@farmwell.app',
    whatsappSalesUrl: null,
    paystackEnabled: false,
    plans: [
        {
            key: 'starter',
            label: 'Starter (Free)',
            tagline:
                'Solo & small farms replacing paper notebooks and spreadsheets.',
            monthlyNgnMinor: 0,
            annualNgnMinor: 0,
            monthlyUsdDisplay: 0,
            annualUsdDisplay: 0,
        },
        {
            key: 'pro',
            label: 'Pro Farm',
            tagline:
                'Commercial farms running multiple poultry houses, crop plots, or ponds.',
            monthlyNgnMinor: 1500000,
            annualNgnMinor: 15000000,
            monthlyUsdDisplay: 10,
            annualUsdDisplay: 100,
            popular: true,
        },
        {
            key: 'investor',
            label: 'Investor / Pilot',
            tagline:
                'Funded farms and local or diaspora agri-investor portfolios.',
            monthlyNgnMinor: 4500000,
            annualNgnMinor: 45000000,
            monthlyUsdDisplay: 30,
            annualUsdDisplay: 300,
        },
    ],
};

export const MARKETING_PLAN_FEATURES: Record<PublicPlanKey, string[]> = {
    starter: [
        '1 active farm (Sample Farm excluded)',
        'Up to 2 email team members',
        'Daily ops, stock, health, harvests, sales & offline PWA',
        '5 Web AI Copilot prompts/month',
    ],
    pro: [
        'Unlimited farms & team members',
        'SMS Phone OTP worker invites',
        'Web + WhatsApp AI Copilot & intake triage',
        'Excel exports',
    ],
    investor: [
        'Everything in Pro Farm included',
        'Investor Transparency Mode & unlimited portal agreements',
        'Threshold approvals & capital-first PDF statements',
        'Reviewed AI Summaries',
    ],
};

export const WELCOME_FAQS: FaqEntry[] = [
    {
        question: 'How does the 60-day free trial work?',
        answer: 'New workspaces can start a full 60-day free trial of Pro Farm or Investor / Pilot with no payment card required. That is long enough to run an entire 7-week broiler batch or a full catfish grading cycle from stocking to harvest and profit report.',
    },
    {
        question: 'What happens to my records after the trial ends?',
        answer: 'If you choose not to upgrade when the 60 days end, your workspace automatically steps down to Starter (Free) limits. None of your farm logs, flock histories, expenses, or uploaded evidence are ever deleted, and you can upgrade anytime.',
    },
    {
        question:
            'How do payments work for Nigerian farms and diaspora owners?',
        answer: 'Paid subscriptions are billed in Nigerian Naira (NGN) via Paystack on a monthly or annual cycle (save 17% annually). USD figures on our site are approximate reference equivalents so diaspora co-owners and investors can budget easily.',
    },
    {
        question: 'Does Farmwell hold or transfer investor money?',
        answer: 'No. Farmwell is strictly non-custodial record-keeping and workflow software. It tracks external farm funding, capital recovery balances, approvals, and payout rules, while all bank transfers happen directly between investors and farm operators outside Farmwell.',
    },
    {
        question: 'How does WhatsApp AI Assistant avoid wrong entries?',
        answer: 'You can ask questions or send feed, mortality, and expense updates by text, photo, or voice note on WhatsApp. Every data change stays as a draft until you confirm it, and AI Summaries always require human review before investors see them.',
    },
    {
        question: 'Can field managers use Farmwell with weak mobile signal?',
        answer: 'Yes. Farmwell installs as a lightweight mobile PWA on Android and iOS, supports SMS OTP phone login without password headaches, and queues daily field logs offline until internet signal returns at the farm gate.',
    },
];

export const MARKETING_STYLE_CSS = `
details.fw-faq > summary {
    list-style: none;
    cursor: pointer;
}
details.fw-faq > summary::-webkit-details-marker {
    display: none;
}
details.fw-faq > summary .fw-faq-chevron {
    rotate: -90deg;
}
details.fw-faq[open] > summary .fw-faq-chevron {
    rotate: 0deg;
}
details.fw-faq::details-content {
    interpolate-size: allow-keywords;
    overflow: clip;
    contain: layout;
}
details.fw-faq:not([open])::details-content {
    block-size: 0;
}
@media (prefers-reduced-motion: no-preference) {
    details.fw-faq > summary .fw-faq-chevron {
        transition: rotate 0.2s ease;
    }
    details.fw-faq::details-content {
        transition: block-size, content-visibility, display;
        transition-duration: 0.25s;
        transition-timing-function: ease-in-out;
        transition-behavior: allow-discrete;
    }
}
.fw-table-wrap {
    overflow: auto;
    max-inline-size: 100%;
    container-type: inline-size;
}
.fw-table-wrap table {
    border-collapse: separate;
    border-spacing: 0;
    inline-size: 100%;
}
.fw-table-wrap thead {
    position: sticky;
    inset-block-start: 0;
    z-index: 2;
}
.fw-table-wrap tbody th[scope='row'] {
    position: sticky;
    inset-inline-start: 0;
    z-index: 1;
}
@container (width < 600px) {
    .fw-table-wrap table,
    .fw-table-wrap thead,
    .fw-table-wrap tbody,
    .fw-table-wrap tr,
    .fw-table-wrap th,
    .fw-table-wrap td {
        display: block;
    }
    .fw-table-wrap thead {
        display: none;
    }
    .fw-table-wrap tbody tr {
        margin-block-end: 0.875rem;
        border: 1px solid var(--border);
        border-radius: 0.75rem;
        overflow: hidden;
    }
    .fw-table-wrap tbody th[scope='row'] {
        position: static;
        border-block-end: 1px solid var(--border);
    }
    .fw-table-wrap tbody td {
        display: flex;
        align-items: center;
        justify-content: space-between;
        gap: 0.75rem;
        border-block-end: 1px solid var(--border);
    }
    .fw-table-wrap tbody td:last-child {
        border-block-end: 0;
    }
    .fw-table-wrap tbody td:nth-child(2)::before {
        content: attr(data-plan-label);
        font-weight: 500;
        color: var(--muted-foreground);
    }
    .fw-table-wrap tbody td:nth-child(3)::before {
        content: attr(data-plan-label);
        font-weight: 500;
        color: var(--muted-foreground);
    }
    .fw-table-wrap tbody td:nth-child(4)::before {
        content: attr(data-plan-label);
        font-weight: 500;
        color: var(--muted-foreground);
    }
}
`;

export function joinOrigin(origin: string | undefined, path: string): string {
    if (!origin) {
        return path;
    }

    try {
        return new URL(path, origin).href;
    } catch {
        return path;
    }
}

export function formatNgnFromMinor(minor: number): string {
    const naira = Math.round(minor / 100);
    const whole = String(naira).replace(/\B(?=(\d{3})+(?!\d))/g, ',');

    return `₦${whole}`;
}

export function formatUsdReference(usd: number): string {
    if (usd <= 0) {
        return '$0';
    }

    return `~$${String(usd).replace(/\B(?=(\d{3})+(?!\d))/g, ',')}`;
}

export function resolvePublicPricing(
    pricing: PublicPricingCatalog | undefined,
    trialDays: number | undefined,
    whatsappSalesUrl: string | null | undefined,
): PublicPricingCatalog {
    const base = pricing ?? DEFAULT_PUBLIC_PRICING;
    const plans =
        Array.isArray(base.plans) && base.plans.length > 0
            ? base.plans
            : DEFAULT_PUBLIC_PRICING.plans;

    return {
        trialDays:
            trialDays ?? base.trialDays ?? DEFAULT_PUBLIC_PRICING.trialDays,
        starterAiMonthlyLimit:
            base.starterAiMonthlyLimit ??
            DEFAULT_PUBLIC_PRICING.starterAiMonthlyLimit,
        supportEmail: base.supportEmail || DEFAULT_PUBLIC_PRICING.supportEmail,
        whatsappSalesUrl:
            whatsappSalesUrl !== undefined
                ? whatsappSalesUrl
                : (base.whatsappSalesUrl ?? null),
        paystackEnabled: Boolean(base.paystackEnabled),
        plans,
    };
}

export function useMarketingHomeUrl() {
    const page = usePage();
    const user = page.props.auth?.user ?? null;
    const currentTeam = page.props.currentTeam ?? null;
    const permissions = page.props.currentTeamPermissions ?? null;

    const homeUrl = (() => {
        if (!currentTeam) {
            return routes.home();
        }

        if (
            permissions?.canViewInvestorPortal &&
            !permissions.canViewFarmOperations &&
            !permissions.canViewFinance &&
            !permissions.canViewInvestorAgreements
        ) {
            return routes.investorPortal.index(currentTeam.slug);
        }

        return routes.dashboard(currentTeam.slug);
    })();

    return { user, currentTeam, homeUrl };
}

export function MarketingHeader({
    activePage,
    publicAppOrigin,
    user,
    homeUrl,
    trialDays,
}: {
    activePage: 'home' | 'pricing';
    publicAppOrigin?: string;
    user: unknown;
    homeUrl: string;
    trialDays: number;
}) {
    const loginUrl = publicAppOrigin
        ? joinOrigin(publicAppOrigin, routes.phoneLogin.show())
        : routes.login();
    const registerUrl = joinOrigin(publicAppOrigin, routes.register());
    const sectionPrefix = activePage === 'home' ? '' : '/';

    const brandContent = (
        <>
            <span className="flex size-10 shrink-0 items-center justify-center rounded-xl bg-[#1b4d3e] text-white shadow-xs">
                <Sprout className="size-5" aria-hidden="true" />
            </span>
            <span className="leading-tight">
                <span className="block text-lg font-semibold tracking-tight">
                    Farmwell
                </span>
                <span className="block text-[11px] font-medium text-muted-foreground">
                    Multi-Enterprise Farm OS
                </span>
            </span>
        </>
    );

    return (
        <header className="border-b border-border/70 bg-[#f6f8f4]/95 dark:bg-background/95">
            <div className="mx-auto flex max-w-6xl flex-wrap items-center justify-between gap-x-6 gap-y-3 px-6 py-4 sm:px-8">
                {publicAppOrigin ? (
                    <a
                        href="/"
                        className="flex items-center gap-3 rounded-lg focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
                    >
                        {brandContent}
                    </a>
                ) : (
                    <Link
                        href={routes.home()}
                        className="flex items-center gap-3 rounded-lg focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
                    >
                        {brandContent}
                    </Link>
                )}

                <nav
                    aria-label="Primary"
                    className="order-3 flex w-full flex-wrap items-center gap-x-5 gap-y-2 border-t border-border/60 pt-2.5 text-sm font-medium md:order-2 md:w-auto md:border-t-0 md:pt-0"
                >
                    <a
                        href={`${sectionPrefix}#enterprises`}
                        className="rounded-md text-muted-foreground transition-colors hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
                    >
                        Enterprises
                    </a>
                    <a
                        href={`${sectionPrefix}#ai-whatsapp`}
                        className="rounded-md text-muted-foreground transition-colors hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
                    >
                        AI &amp; WhatsApp
                    </a>
                    <a
                        href={`${sectionPrefix}#investors`}
                        className="rounded-md text-muted-foreground transition-colors hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
                    >
                        Investors
                    </a>
                    {publicAppOrigin ? (
                        <a
                            href={routes.pricing()}
                            aria-current={
                                activePage === 'pricing' ? 'page' : undefined
                            }
                            className={`rounded-md transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring ${
                                activePage === 'pricing'
                                    ? 'font-semibold text-[#1b4d3e] underline decoration-2 underline-offset-4 dark:text-emerald-300'
                                    : 'text-muted-foreground hover:text-foreground'
                            }`}
                        >
                            Pricing
                        </a>
                    ) : (
                        <Link
                            href={routes.pricing()}
                            aria-current={
                                activePage === 'pricing' ? 'page' : undefined
                            }
                            className={`rounded-md transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring ${
                                activePage === 'pricing'
                                    ? 'font-semibold text-[#1b4d3e] underline decoration-2 underline-offset-4 dark:text-emerald-300'
                                    : 'text-muted-foreground hover:text-foreground'
                            }`}
                        >
                            Pricing
                        </Link>
                    )}
                </nav>

                <div className="order-2 flex items-center gap-2 text-sm font-medium md:order-3">
                    {user ? (
                        <Link
                            href={homeUrl}
                            className="inline-flex items-center gap-2 rounded-lg bg-[#1b4d3e] px-4 py-2.5 text-white transition-colors hover:bg-[#256652] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
                        >
                            Open workspace
                            <ArrowRight className="size-4" aria-hidden="true" />
                        </Link>
                    ) : (
                        <>
                            <a
                                href={loginUrl}
                                className="rounded-lg px-3 py-2 text-foreground transition-colors hover:bg-accent focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring sm:px-4 sm:py-2.5"
                            >
                                Log in
                            </a>
                            <a
                                href={registerUrl}
                                className="inline-flex items-center gap-1.5 rounded-lg bg-[#1b4d3e] px-3.5 py-2 text-white shadow-xs transition-colors hover:bg-[#256652] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring sm:px-4 sm:py-2.5"
                            >
                                <span className="hidden sm:inline">
                                    Start {trialDays}-day free trial
                                </span>
                                <span className="sm:hidden">Free trial</span>
                            </a>
                        </>
                    )}
                </div>
            </div>
        </header>
    );
}

export function MarketingFooter({
    publicAppOrigin,
    supportEmail,
    whatsappSalesUrl,
}: {
    publicAppOrigin?: string;
    supportEmail: string;
    whatsappSalesUrl: string | null;
}) {
    const privacyUrl = routes.privacy();
    const termsUrl = routes.terms();

    return (
        <footer className="border-t border-border/80 bg-card/60">
            <div className="mx-auto flex max-w-6xl flex-col gap-4 px-6 py-8 text-xs text-muted-foreground sm:flex-row sm:items-center sm:justify-between sm:px-8">
                <div className="space-y-1">
                    <p className="font-medium text-foreground">
                        &copy; Farmwell &middot; Contribution Tracker
                        Technologies
                    </p>
                    <p>
                        Record-keeping software for farms and agri-investors.
                        Non-custodial: Farmwell never holds or disburses
                        investor funds.
                    </p>
                </div>
                <nav
                    aria-label="Footer"
                    className="flex flex-wrap items-center gap-x-5 gap-y-2"
                >
                    {publicAppOrigin ? (
                        <a
                            href={routes.pricing()}
                            className="hover:text-foreground hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
                        >
                            Pricing
                        </a>
                    ) : (
                        <Link
                            href={routes.pricing()}
                            className="hover:text-foreground hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
                        >
                            Pricing
                        </Link>
                    )}
                    <a
                        href={privacyUrl}
                        className="hover:text-foreground hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
                    >
                        Privacy Policy
                    </a>
                    <a
                        href={termsUrl}
                        className="hover:text-foreground hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
                    >
                        Terms of Service
                    </a>
                    <a
                        href={`mailto:${supportEmail}`}
                        className="hover:text-foreground hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
                    >
                        {supportEmail}
                    </a>
                    {whatsappSalesUrl && (
                        <a
                            href={whatsappSalesUrl}
                            target="_blank"
                            rel="noreferrer"
                            className="font-medium text-[#1b4d3e] hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring dark:text-emerald-300"
                        >
                            WhatsApp Sales
                        </a>
                    )}
                </nav>
            </div>
        </footer>
    );
}

export function FaqAccordion({
    headingId,
    heading,
    subheading,
    items,
}: {
    headingId: string;
    heading: string;
    subheading: string;
    items: FaqEntry[];
}) {
    return (
        <section
            aria-labelledby={headingId}
            className="mx-auto max-w-4xl space-y-6"
        >
            <div className="space-y-2 text-center">
                <h2
                    id={headingId}
                    className="text-2xl font-semibold tracking-tight sm:text-3xl"
                >
                    {heading}
                </h2>
                <p className="text-sm text-muted-foreground sm:text-base">
                    {subheading}
                </p>
            </div>
            <div className="divide-y divide-border overflow-hidden rounded-2xl border bg-card shadow-xs">
                {items.map((item) => (
                    <details key={item.question} className="fw-faq group">
                        <summary className="flex items-center gap-3 px-5 py-4 text-left text-sm font-semibold text-foreground transition-colors hover:bg-muted/50 focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring sm:px-6 sm:text-base">
                            <ChevronDown
                                className="fw-faq-chevron size-4 shrink-0 text-[#1b4d3e] dark:text-emerald-300"
                                aria-hidden="true"
                            />
                            <span>{item.question}</span>
                        </summary>
                        <div className="px-5 pt-0 pb-5 pl-12 text-sm leading-6 text-muted-foreground sm:px-6 sm:pl-13">
                            <p>{item.answer}</p>
                        </div>
                    </details>
                ))}
            </div>
        </section>
    );
}

const OPERATING_LOOP = [
    {
        step: '01',
        title: 'Stock or plant in minutes',
        body: 'Set up broiler houses, layer pens, crop fields, or fish ponds—or load a pre-filled Sample Farm in one click. Apply vaccine schedules and invite supervisors using Nigerian phone numbers.',
    },
    {
        step: '02',
        title: 'Log from the field or WhatsApp',
        body: 'Record feed, mortality, egg crates, water quality, expenses, and harvests online or offline from any phone. Or simply text, snap a receipt, or send a voice note to Farmwell on WhatsApp.',
    },
    {
        step: '03',
        title: 'Track profit & align investors',
        body: 'See live FCR, stock levels, and per-batch P&L as you sell. Export clean Excel/PDF reports and share evidence-backed progress and capital recovery with local or diaspora backers.',
    },
];

const ENTERPRISES = [
    {
        title: 'Poultry Farming',
        badge: 'Broilers & Layers',
        icon: Bird,
        tone: 'bg-amber-50 text-amber-800 dark:bg-amber-950/60 dark:text-amber-300',
        points: [
            'Live flock count, mortality, culls & egg lay rate',
            'Auto-calculated feed conversion ratio (FCR) & weight',
            'Starter Lasota & Gumboro schedules + withdrawal alerts',
        ],
    },
    {
        title: 'Crop Farming',
        badge: 'Grains & Vegetables',
        icon: Sprout,
        tone: 'bg-emerald-50 text-emerald-800 dark:bg-emerald-950/60 dark:text-emerald-300',
        points: [
            'Field & plot growth stages from land prep to harvest',
            'Pest scouting, rainfall & irrigation activity logs',
            'Fertilizer & chemical auto-deduction + yield per acre',
        ],
    },
    {
        title: 'Fish Farming',
        badge: 'Catfish & Tilapia',
        icon: Fish,
        tone: 'bg-cyan-50 text-cyan-800 dark:bg-cyan-950/60 dark:text-cyan-300',
        points: [
            'Pond water quality alerts (pH, DO, ammonia)',
            'Biomass sampling, pellet sizing & feed efficiency',
            'Grading & shooter transfers across ponds',
        ],
    },
];

const DIFFERENTIATORS = [
    {
        id: 'ai-whatsapp',
        eyebrow: 'AI Copilot · Web & WhatsApp',
        title: 'Ask your farm a question—or log feed right from WhatsApp',
        body: 'Field supervisors do not need training manuals. Link WhatsApp once to query live flock FCR, send expense receipts or voice notes, and review every draft before saving.',
        bullets: [
            'Confirmation guardrails before any record is written',
            'Reviewed AI Summaries included on Investor / Pilot',
            '5 Web AI prompts/mo on Starter; Web + WhatsApp unlimited on Pro & Investor',
        ],
        icon: Bot,
        accent: 'bg-emerald-50 text-emerald-800 dark:bg-emerald-950/60 dark:text-emerald-300',
    },
    {
        id: 'offline-pwa',
        eyebrow: 'Built for Farm Gates',
        title: 'SMS phone login & offline-capable mobile PWA',
        body: 'Forgotten passwords and spotty 3G/4G break most farm software. Staff sign in with a Nigerian SMS OTP, install Farmwell straight to Android or iOS, and keep logging when offline.',
        bullets: [
            'One-time SMS login codes & phone-based team invites',
            'Offline queue syncs daily logs once connectivity returns',
            'Fast, lightweight interface built for budget Android phones',
        ],
        icon: Smartphone,
        accent: 'bg-amber-50 text-amber-800 dark:bg-amber-950/60 dark:text-amber-300',
    },
    {
        id: 'investors',
        eyebrow: 'Capital-First Governance',
        title: 'Separate investor portal for local & diaspora backers',
        body: 'Show partners exactly how funds turn into feed, harvests, and sales. Track funding phases, expense evidence, approval requests, and capital-first payout waterfalls in one calm ledger.',
        bullets: [
            'Evidence-backed disbursements & timestamped audit trails',
            'Capital recovery progress before profit-share splits',
            'Non-custodial: tracks external transfers without holding funds',
        ],
        icon: Landmark,
        accent: 'bg-cyan-50 text-cyan-800 dark:bg-cyan-950/60 dark:text-cyan-300',
    },
    {
        id: 'exports-alerts',
        eyebrow: 'Reporting & Alerts',
        title: 'Audit-ready Excel/PDF exports & timely farm alerts',
        body: 'Stop spending Sundays compiling spreadsheets from WhatsApp groups. Export field diaries, budgets, harvests, sales, and investor statements—and get alerted before stock runs dry.',
        bullets: [
            'One-click Excel exports & capital-first investor PDF statements',
            'Push & email alerts for low stock, vaccines & approvals',
            'Multi-currency awareness for NGN operations & USD backers',
        ],
        icon: FileSpreadsheet,
        accent: 'bg-slate-100 text-slate-800 dark:bg-slate-800/80 dark:text-slate-200',
    },
];

export default function Welcome({
    publicAppOrigin,
    pricing,
    trialDays,
    whatsappSalesUrl,
}: MarketingPageProps) {
    const { user, currentTeam, homeUrl } = useMarketingHomeUrl();
    const catalog = resolvePublicPricing(pricing, trialDays, whatsappSalesUrl);
    const loginUrl = publicAppOrigin
        ? joinOrigin(publicAppOrigin, routes.phoneLogin.show())
        : routes.login();
    const registerUrl = joinOrigin(publicAppOrigin, routes.register());

    useEffect(() => {
        if (user && currentTeam && isStandaloneApp()) {
            router.visit(homeUrl, { replace: true });
        }
    }, [currentTeam, homeUrl, user]);

    return (
        <div className="min-h-screen bg-[#f6f8f4] text-[#142c22] dark:bg-background dark:text-foreground">
            <Head title="Farmwell — Multi-Enterprise Farm OS & Investor Reporting" />
            <style dangerouslySetInnerHTML={{ __html: MARKETING_STYLE_CSS }} />

            <MarketingHeader
                activePage="home"
                publicAppOrigin={publicAppOrigin}
                user={user}
                homeUrl={homeUrl}
                trialDays={catalog.trialDays}
            />

            <main className="mx-auto max-w-6xl space-y-20 px-6 py-12 sm:px-8 md:space-y-24 md:py-16">
                <section className="grid gap-10 lg:grid-cols-[1.08fr_0.92fr] lg:items-center">
                    <div className="space-y-6">
                        <span className="inline-flex items-center gap-2 rounded-full border border-emerald-200 bg-emerald-50 px-3.5 py-1 text-xs font-medium text-emerald-900 dark:border-emerald-900 dark:bg-emerald-950/60 dark:text-emerald-200">
                            Built for Nigerian &amp; West African Farms &amp;
                            Agri-Investors
                        </span>
                        <h1 className="text-4xl leading-[1.08] font-semibold tracking-tight sm:text-5xl">
                            Run your entire farm from stocking or planting to
                            harvest &amp; profit.
                        </h1>
                        <p className="max-w-xl text-base leading-7 text-muted-foreground sm:text-lg">
                            Manage poultry houses, crop fields, and fish ponds
                            on web or WhatsApp. Track daily logs, stock, P&amp;L
                            in NGN &amp; USD, and capital-first investor
                            reporting—even when mobile signal drops.
                        </p>
                        <div className="flex flex-wrap items-center gap-3">
                            {user ? (
                                <Link
                                    href={homeUrl}
                                    className="inline-flex items-center gap-2 rounded-lg bg-[#1b4d3e] px-5 py-3 text-sm font-semibold text-white shadow-xs transition-colors hover:bg-[#256652] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
                                >
                                    Open your workspace
                                    <ArrowRight
                                        className="size-4"
                                        aria-hidden="true"
                                    />
                                </Link>
                            ) : (
                                <>
                                    <a
                                        href={registerUrl}
                                        className="inline-flex items-center gap-2 rounded-lg bg-[#1b4d3e] px-5 py-3 text-sm font-semibold text-white shadow-xs transition-colors hover:bg-[#256652] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
                                    >
                                        Start {catalog.trialDays}-day free trial
                                        <ArrowRight
                                            className="size-4"
                                            aria-hidden="true"
                                        />
                                    </a>
                                    <a
                                        href={loginUrl}
                                        className="inline-flex items-center rounded-lg border border-border bg-card px-5 py-3 text-sm font-semibold text-foreground transition-colors hover:bg-accent focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
                                    >
                                        Log in
                                    </a>
                                </>
                            )}
                        </div>
                        <ul className="flex flex-wrap gap-x-5 gap-y-2 text-xs font-medium text-muted-foreground">
                            <li className="flex items-center gap-1.5">
                                <ShieldCheck
                                    className="size-4 text-[#1b4d3e] dark:text-emerald-300"
                                    aria-hidden="true"
                                />
                                No card required
                            </li>
                            <li className="flex items-center gap-1.5">
                                <WifiOff
                                    className="size-4 text-[#1b4d3e] dark:text-emerald-300"
                                    aria-hidden="true"
                                />
                                Offline-ready PWA
                            </li>
                            <li className="flex items-center gap-1.5">
                                <MessageSquare
                                    className="size-4 text-[#1b4d3e] dark:text-emerald-300"
                                    aria-hidden="true"
                                />
                                WhatsApp AI in free trial
                            </li>
                        </ul>
                    </div>

                    <div
                        aria-label="Illustrative live farm snapshot preview"
                        className="rounded-3xl border border-[#245c4b]/25 bg-gradient-to-br from-[#1b4d3e] via-[#163f33] to-[#0f2c23] p-5 text-white shadow-lg sm:p-6"
                    >
                        <div className="mb-4 flex items-center justify-between gap-2 border-b border-white/15 pb-3">
                            <div>
                                <p className="text-xs font-medium tracking-wide text-emerald-200 uppercase">
                                    Live Farm Snapshot
                                </p>
                                <p className="text-sm font-semibold">
                                    Ogun Agro Estates &middot; Sample Workspace
                                </p>
                            </div>
                            <span className="rounded-full bg-emerald-400/20 px-2.5 py-0.5 text-[11px] font-medium text-emerald-100">
                                Day 32
                            </span>
                        </div>

                        <div className="grid gap-3 sm:grid-cols-2">
                            <div className="rounded-2xl bg-white/10 p-4 backdrop-blur-xs">
                                <div className="flex items-center justify-between gap-2">
                                    <span className="inline-flex items-center gap-1.5 text-xs font-medium text-emerald-100">
                                        <Bird
                                            className="size-4 text-amber-300"
                                            aria-hidden="true"
                                        />
                                        Broiler House 1
                                    </span>
                                    <span className="text-[11px] text-emerald-200/90">
                                        Batch #04
                                    </span>
                                </div>
                                <div className="mt-3 flex items-baseline justify-between gap-2 tabular-nums">
                                    <div>
                                        <p className="text-2xl font-semibold">
                                            1.58
                                        </p>
                                        <p className="text-[11px] text-emerald-100/80">
                                            Feed Conversion (FCR)
                                        </p>
                                    </div>
                                    <div className="text-right">
                                        <p className="text-sm font-semibold">
                                            1,940
                                        </p>
                                        <p className="text-[11px] text-emerald-100/80">
                                            live birds &middot; 3.0% mort.
                                        </p>
                                    </div>
                                </div>
                                <div className="mt-3 h-1.5 overflow-hidden rounded-full bg-white/15">
                                    <div className="h-full w-[76%] rounded-full bg-emerald-300" />
                                </div>
                                <p className="mt-1.5 text-[11px] text-emerald-100/80">
                                    76% of 42-day cycle complete
                                </p>
                            </div>

                            <div className="rounded-2xl bg-white/10 p-4 backdrop-blur-xs">
                                <div className="flex items-center justify-between gap-2">
                                    <span className="inline-flex items-center gap-1.5 text-xs font-medium text-emerald-100">
                                        <Fish
                                            className="size-4 text-cyan-300"
                                            aria-hidden="true"
                                        />
                                        Catfish Pond 1
                                    </span>
                                    <span className="inline-flex items-center gap-1 rounded-full bg-amber-400/20 px-2 py-0.5 text-[11px] font-medium text-amber-200">
                                        <AlertTriangle
                                            className="size-3"
                                            aria-hidden="true"
                                        />
                                        Alert
                                    </span>
                                </div>
                                <p className="mt-3 text-sm font-semibold text-amber-200">
                                    Dissolved oxygen at 4.1 mg/L
                                </p>
                                <p className="mt-1 text-xs text-emerald-100/85">
                                    Check aerator &amp; refresh water before
                                    evening feeding.
                                </p>
                                <div className="mt-3 grid grid-cols-2 gap-2 text-[11px] tabular-nums">
                                    <div className="rounded-lg bg-white/10 px-2.5 py-1.5">
                                        <span className="block text-emerald-200/80">
                                            pH Level
                                        </span>
                                        <span className="font-semibold text-white">
                                            7.2
                                        </span>
                                    </div>
                                    <div className="rounded-lg bg-white/10 px-2.5 py-1.5">
                                        <span className="block text-emerald-200/80">
                                            Ammonia
                                        </span>
                                        <span className="font-semibold text-white">
                                            0.02 mg/L
                                        </span>
                                    </div>
                                </div>
                            </div>

                            <div className="rounded-2xl bg-white/10 p-4 backdrop-blur-xs sm:col-span-2">
                                <div className="flex items-center gap-1.5 text-xs font-medium text-emerald-200">
                                    <MessageSquare
                                        className="size-3.5"
                                        aria-hidden="true"
                                    />
                                    WhatsApp AI Assistant
                                </div>
                                <div className="mt-2.5 space-y-2 text-xs">
                                    <p className="ml-auto max-w-[85%] rounded-2xl rounded-tr-sm bg-[#256652] px-3 py-2 text-white">
                                        Logged 4 bags grower feed in House 1, 2
                                        mortality today.
                                    </p>
                                    <p className="max-w-[90%] rounded-2xl rounded-tl-sm bg-white px-3 py-2 text-[#142c22]">
                                        <span className="font-semibold">
                                            Draft ready:
                                        </span>{' '}
                                        House 1 &middot; 4 bags deducted (28
                                        left) &middot; 2 mortality. Reply{' '}
                                        <span className="font-semibold">
                                            YES
                                        </span>{' '}
                                        to save.
                                    </p>
                                </div>
                            </div>

                            <div className="rounded-2xl bg-white/10 p-4 backdrop-blur-xs sm:col-span-2">
                                <div className="flex flex-wrap items-baseline justify-between gap-2">
                                    <span className="text-xs font-medium text-emerald-100">
                                        Investor Capital Recovery &middot; Cycle
                                        #04
                                    </span>
                                    <span className="text-xs font-semibold text-emerald-200 tabular-nums">
                                        ₦4.20M / ₦5.00M (84%)
                                    </span>
                                </div>
                                <div className="mt-2.5 h-2.5 overflow-hidden rounded-full bg-white/15">
                                    <div className="h-full w-[84%] rounded-full bg-gradient-to-r from-emerald-400 to-amber-300" />
                                </div>
                                <div className="mt-2 flex items-center justify-between gap-2 text-[11px] text-emerald-100/80">
                                    <span>Capital-first waterfall active</span>
                                    <span>Non-custodial ledger</span>
                                </div>
                            </div>
                        </div>
                    </div>
                </section>

                <section
                    id="how-it-works"
                    aria-labelledby="how-it-works-heading"
                    className="space-y-8"
                >
                    <div className="max-w-2xl space-y-2">
                        <p className="text-xs font-semibold tracking-wider text-[#1b4d3e] uppercase dark:text-emerald-300">
                            How It Works
                        </p>
                        <h2
                            id="how-it-works-heading"
                            className="text-2xl font-semibold tracking-tight sm:text-3xl"
                        >
                            One calm operating loop from day one to payout day
                        </h2>
                    </div>
                    <ol className="grid gap-5 md:grid-cols-3">
                        {OPERATING_LOOP.map((item) => (
                            <li
                                key={item.step}
                                className="rounded-2xl border bg-card p-6 shadow-xs"
                            >
                                <span className="inline-flex size-9 items-center justify-center rounded-lg bg-[#1b4d3e] text-xs font-semibold text-white tabular-nums">
                                    {item.step}
                                </span>
                                <h3 className="mt-4 text-lg font-semibold">
                                    {item.title}
                                </h3>
                                <p className="mt-2 text-sm leading-6 text-muted-foreground">
                                    {item.body}
                                </p>
                            </li>
                        ))}
                    </ol>
                </section>

                <section
                    id="enterprises"
                    aria-labelledby="enterprises-heading"
                    className="space-y-8"
                >
                    <div className="max-w-2xl space-y-2">
                        <p className="text-xs font-semibold tracking-wider text-[#1b4d3e] uppercase dark:text-emerald-300">
                            Multi-Enterprise Workflows
                        </p>
                        <h2
                            id="enterprises-heading"
                            className="text-2xl font-semibold tracking-tight sm:text-3xl"
                        >
                            Tailored for poultry, crop &amp; aquaculture teams
                        </h2>
                    </div>
                    <div className="grid gap-5 md:grid-cols-3">
                        {ENTERPRISES.map((item) => {
                            const Icon = item.icon;

                            return (
                                <article
                                    key={item.title}
                                    className="rounded-2xl border bg-card p-6 shadow-xs"
                                >
                                    <div className="flex items-center justify-between gap-2">
                                        <span
                                            className={`flex size-10 items-center justify-center rounded-xl ${item.tone}`}
                                        >
                                            <Icon
                                                className="size-5"
                                                aria-hidden="true"
                                            />
                                        </span>
                                        <span className="rounded-full bg-muted px-2.5 py-0.5 text-xs font-medium text-muted-foreground">
                                            {item.badge}
                                        </span>
                                    </div>
                                    <h3 className="mt-4 text-lg font-semibold">
                                        {item.title}
                                    </h3>
                                    <ul className="mt-3 space-y-2.5 text-sm text-muted-foreground">
                                        {item.points.map((point) => (
                                            <li
                                                key={point}
                                                className="flex items-start gap-2"
                                            >
                                                <CheckCircle2
                                                    className="mt-0.5 size-4 shrink-0 text-[#1b4d3e] dark:text-emerald-300"
                                                    aria-hidden="true"
                                                />
                                                <span>{point}</span>
                                            </li>
                                        ))}
                                    </ul>
                                </article>
                            );
                        })}
                    </div>
                </section>

                <section
                    aria-labelledby="platform-heading"
                    className="space-y-8"
                >
                    <div className="max-w-2xl space-y-2">
                        <p className="text-xs font-semibold tracking-wider text-[#1b4d3e] uppercase dark:text-emerald-300">
                            Why Farms Switch to Farmwell
                        </p>
                        <h2
                            id="platform-heading"
                            className="text-2xl font-semibold tracking-tight sm:text-3xl"
                        >
                            Built for real field constraints and serious capital
                        </h2>
                    </div>
                    <div className="grid gap-5 md:grid-cols-2">
                        {DIFFERENTIATORS.map((item) => {
                            const Icon = item.icon;

                            return (
                                <article
                                    key={item.id}
                                    id={item.id}
                                    className="scroll-mt-8 rounded-2xl border bg-card p-6 shadow-xs sm:p-7"
                                >
                                    <div className="flex items-center gap-3">
                                        <span
                                            className={`flex size-10 shrink-0 items-center justify-center rounded-xl ${item.accent}`}
                                        >
                                            <Icon
                                                className="size-5"
                                                aria-hidden="true"
                                            />
                                        </span>
                                        <span className="text-xs font-semibold tracking-wide text-muted-foreground uppercase">
                                            {item.eyebrow}
                                        </span>
                                    </div>
                                    <h3 className="mt-4 text-xl font-semibold tracking-tight">
                                        {item.title}
                                    </h3>
                                    <p className="mt-2 text-sm leading-6 text-muted-foreground">
                                        {item.body}
                                    </p>
                                    <ul className="mt-4 space-y-2 text-sm text-foreground/90">
                                        {item.bullets.map((bullet) => (
                                            <li
                                                key={bullet}
                                                className="flex items-start gap-2"
                                            >
                                                <CheckCircle2
                                                    className="mt-0.5 size-4 shrink-0 text-[#1b4d3e] dark:text-emerald-300"
                                                    aria-hidden="true"
                                                />
                                                <span>{bullet}</span>
                                            </li>
                                        ))}
                                    </ul>
                                </article>
                            );
                        })}
                    </div>
                </section>

                <section
                    id="pricing"
                    aria-labelledby="pricing-preview-heading"
                    className="space-y-8"
                >
                    <div className="flex flex-col gap-4 sm:flex-row sm:items-end sm:justify-between">
                        <div className="max-w-2xl space-y-2">
                            <p className="text-xs font-semibold tracking-wider text-[#1b4d3e] uppercase dark:text-emerald-300">
                                Transparent Pricing
                            </p>
                            <h2
                                id="pricing-preview-heading"
                                className="text-2xl font-semibold tracking-tight sm:text-3xl"
                            >
                                Start free, run a {catalog.trialDays}-day batch
                                trial, scale when ready
                            </h2>
                            <p className="text-sm text-muted-foreground">
                                Billed in NGN via Paystack with approximate USD
                                reference pricing for diaspora teams. Annual
                                billing saves 17%.
                            </p>
                        </div>
                        {publicAppOrigin ? (
                            <a
                                href={routes.pricing()}
                                className="inline-flex shrink-0 items-center gap-1.5 text-sm font-semibold text-[#1b4d3e] hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring dark:text-emerald-300"
                            >
                                Compare all features
                                <ArrowRight
                                    className="size-4"
                                    aria-hidden="true"
                                />
                            </a>
                        ) : (
                            <Link
                                href={routes.pricing()}
                                className="inline-flex shrink-0 items-center gap-1.5 text-sm font-semibold text-[#1b4d3e] hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring dark:text-emerald-300"
                            >
                                Compare all features
                                <ArrowRight
                                    className="size-4"
                                    aria-hidden="true"
                                />
                            </Link>
                        )}
                    </div>

                    <div className="grid gap-5 lg:grid-cols-3">
                        {catalog.plans.map((plan) => {
                            const isFree = plan.monthlyNgnMinor === 0;
                            const ctaUrl = joinOrigin(
                                publicAppOrigin,
                                isFree
                                    ? routes.register()
                                    : routes.register({ plan: plan.key }),
                            );

                            return (
                                <article
                                    key={plan.key}
                                    className={`flex flex-col rounded-2xl border bg-card p-6 shadow-xs ${
                                        plan.popular
                                            ? 'border-[#1b4d3e] ring-2 ring-[#1b4d3e]/15 dark:border-emerald-400 dark:ring-emerald-400/20'
                                            : ''
                                    }`}
                                >
                                    <div className="flex items-center justify-between gap-2">
                                        <h3 className="text-lg font-semibold">
                                            {plan.label}
                                        </h3>
                                        {plan.popular && (
                                            <span className="rounded-full bg-[#1b4d3e] px-2.5 py-0.5 text-[11px] font-semibold text-white">
                                                Most popular
                                            </span>
                                        )}
                                    </div>
                                    <p className="mt-2 text-sm text-muted-foreground">
                                        {plan.tagline}
                                    </p>

                                    <div className="mt-5 border-y border-border/70 py-4 tabular-nums">
                                        <div className="flex items-baseline gap-2">
                                            <span className="text-3xl font-semibold tracking-tight">
                                                {formatNgnFromMinor(
                                                    plan.monthlyNgnMinor,
                                                )}
                                            </span>
                                            <span className="text-sm text-muted-foreground">
                                                {isFree ? 'forever' : '/ month'}
                                            </span>
                                        </div>
                                        <p className="mt-1 text-xs text-muted-foreground">
                                            {isFree
                                                ? '$0 · No card needed'
                                                : `${formatUsdReference(plan.monthlyUsdDisplay)}/mo ref. · or ${formatNgnFromMinor(plan.annualNgnMinor)}/yr (${formatUsdReference(plan.annualUsdDisplay)}/yr)`}
                                        </p>
                                    </div>

                                    <ul className="mt-5 grow space-y-2.5 text-sm text-muted-foreground">
                                        {MARKETING_PLAN_FEATURES[plan.key]
                                            .slice(0, 4)
                                            .map((feature) => (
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
                                            ))}
                                    </ul>

                                    <a
                                        href={ctaUrl}
                                        className={`mt-6 inline-flex items-center justify-center gap-2 rounded-lg px-4 py-2.5 text-sm font-semibold transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring ${
                                            plan.popular
                                                ? 'bg-[#1b4d3e] text-white hover:bg-[#256652]'
                                                : 'border border-border bg-background text-foreground hover:bg-accent'
                                        }`}
                                    >
                                        {isFree
                                            ? 'Start free'
                                            : `Start ${catalog.trialDays}-day free trial`}
                                        <ArrowRight
                                            className="size-4"
                                            aria-hidden="true"
                                        />
                                    </a>
                                </article>
                            );
                        })}
                    </div>
                </section>

                <FaqAccordion
                    headingId="welcome-faq-heading"
                    heading="Frequently Asked Questions"
                    subheading="Straight answers on trials, NGN/USD billing, WhatsApp AI, and non-custodial investor tracking."
                    items={WELCOME_FAQS}
                />

                <section
                    aria-labelledby="final-cta-heading"
                    className="rounded-3xl bg-gradient-to-br from-[#1b4d3e] to-[#113328] px-6 py-12 text-center text-white shadow-md sm:px-10 md:py-14"
                >
                    <h2
                        id="final-cta-heading"
                        className="mx-auto max-w-2xl text-2xl font-semibold tracking-tight sm:text-4xl"
                    >
                        Ready to run your next cycle without chasing paper logs?
                    </h2>
                    <p className="mx-auto mt-3 max-w-xl text-sm leading-6 text-emerald-100 sm:text-base">
                        Create your workspace in under two minutes, explore with
                        a pre-built Sample Farm, and test every Pro or Investor
                        feature free for {catalog.trialDays} days.
                    </p>
                    <div className="mt-7 flex flex-wrap items-center justify-center gap-3">
                        <a
                            href={user ? homeUrl : registerUrl}
                            className="inline-flex items-center gap-2 rounded-lg bg-white px-5 py-3 text-sm font-semibold text-[#142c22] shadow-xs transition-colors hover:bg-emerald-50 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white"
                        >
                            {user
                                ? 'Open your workspace'
                                : `Start ${catalog.trialDays}-day free trial`}
                            <ArrowRight className="size-4" aria-hidden="true" />
                        </a>
                        {publicAppOrigin ? (
                            <a
                                href={routes.pricing()}
                                className="inline-flex items-center rounded-lg border border-white/30 bg-white/10 px-5 py-3 text-sm font-semibold text-white transition-colors hover:bg-white/20 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white"
                            >
                                View pricing
                            </a>
                        ) : (
                            <Link
                                href={routes.pricing()}
                                className="inline-flex items-center rounded-lg border border-white/30 bg-white/10 px-5 py-3 text-sm font-semibold text-white transition-colors hover:bg-white/20 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white"
                            >
                                View pricing
                            </Link>
                        )}
                        {catalog.whatsappSalesUrl && (
                            <a
                                href={catalog.whatsappSalesUrl}
                                target="_blank"
                                rel="noreferrer"
                                className="inline-flex items-center gap-1.5 rounded-lg border border-emerald-300/40 px-5 py-3 text-sm font-semibold text-emerald-100 transition-colors hover:bg-white/10 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white"
                            >
                                <MessageSquare
                                    className="size-4"
                                    aria-hidden="true"
                                />
                                Talk to sales on WhatsApp
                            </a>
                        )}
                    </div>
                </section>
            </main>

            <MarketingFooter
                publicAppOrigin={publicAppOrigin}
                supportEmail={catalog.supportEmail}
                whatsappSalesUrl={catalog.whatsappSalesUrl}
            />
        </div>
    );
}
