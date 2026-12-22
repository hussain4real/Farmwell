import { Head, Link, router, usePage } from '@inertiajs/react';
import {
    ArrowRight,
    Bird,
    CheckCircle2,
    Fish,
    HeartPulse,
    Landmark,
    Package,
    Sprout,
} from 'lucide-react';
import { useEffect } from 'react';
import { isStandaloneApp } from '@/lib/installApp';
import { routes } from '@/routes';

type WelcomeProps = {
    publicAppOrigin?: string;
};

const enterprises = [
    {
        title: 'Poultry Farming',
        badge: 'Broilers & Layers',
        icon: Bird,
        tone: 'bg-amber-50 text-amber-700 dark:bg-amber-950/60 dark:text-amber-300',
        points: [
            'Live flock count, mortality & culls',
            'Feed conversion ratio (FCR) & egg lay rate',
            'Automated Lasota & Gumboro vaccine schedules',
        ],
    },
    {
        title: 'Crop Farming',
        badge: 'Grains & Vegetables',
        icon: Sprout,
        tone: 'bg-emerald-50 text-emerald-700 dark:bg-emerald-950/60 dark:text-emerald-300',
        points: [
            'Field & plot growth stage progression',
            'Pest scouting, rainfall & irrigation logs',
            'Fertilizer/chemical inventory & yield per acre',
        ],
    },
    {
        title: 'Fish Farming',
        badge: 'Catfish & Tilapia',
        icon: Fish,
        tone: 'bg-cyan-50 text-cyan-700 dark:bg-cyan-950/60 dark:text-cyan-300',
        points: [
            'Pond water quality alerts (pH, DO, ammonia)',
            'Biomass sampling, pellet sizing & FCR',
            'Grading & shooter transfers between ponds',
        ],
    },
];

function joinOrigin(origin: string | undefined, path: string): string {
    if (!origin) {
        return path;
    }

    try {
        return new URL(path, origin).href;
    } catch {
        return path;
    }
}

export default function Welcome({ publicAppOrigin }: WelcomeProps) {
    const page = usePage();
    const user = page.props.auth?.user ?? null;
    const currentTeam = page.props.currentTeam ?? null;
    const permissions = page.props.currentTeamPermissions ?? null;

    const loginUrl = publicAppOrigin
        ? joinOrigin(publicAppOrigin, routes.phoneLogin.show())
        : routes.login();
    const registerUrl = joinOrigin(publicAppOrigin, routes.register());
    const privacyUrl = joinOrigin(publicAppOrigin, routes.privacy());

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

    useEffect(() => {
        if (user && currentTeam && isStandaloneApp()) {
            router.visit(homeUrl, { replace: true });
        }
    }, [currentTeam, homeUrl, user]);

    return (
        <div className="min-h-screen bg-[#f6f8f4] text-[#142c22] dark:bg-background dark:text-foreground">
            <Head title="Welcome" />
            <header className="mx-auto flex max-w-6xl items-center justify-between gap-4 px-6 py-6 sm:px-8">
                <div className="flex items-center gap-3">
                    <span className="flex size-10 items-center justify-center rounded-xl bg-[#1b4d3e] text-white shadow-xs">
                        <Sprout className="size-5" aria-hidden="true" />
                    </span>
                    <div>
                        <span className="text-lg font-semibold tracking-tight">
                            Farmwell
                        </span>
                        <span className="block text-[11px] font-medium text-muted-foreground">
                            Multi-Enterprise Farm OS
                        </span>
                    </div>
                </div>
                <nav
                    aria-label="Account"
                    className="flex items-center gap-2 text-sm font-medium"
                >
                    {user ? (
                        <Link
                            href={homeUrl}
                            className="inline-flex items-center gap-2 rounded-lg bg-[#1b4d3e] px-4 py-2.5 text-white transition-colors hover:bg-[#256652]"
                        >
                            Open workspace
                            <ArrowRight className="size-4" aria-hidden="true" />
                        </Link>
                    ) : (
                        <>
                            <Link
                                href={loginUrl}
                                className="rounded-lg px-4 py-2.5 hover:bg-accent"
                            >
                                Log in
                            </Link>
                            <Link
                                href={registerUrl}
                                className="rounded-lg bg-[#1b4d3e] px-4 py-2.5 text-white transition-colors hover:bg-[#256652]"
                            >
                                Start your farm
                            </Link>
                        </>
                    )}
                </nav>
            </header>

            <main className="mx-auto max-w-6xl space-y-16 px-6 py-10 sm:px-8 md:py-16">
                <section className="grid gap-10 lg:grid-cols-[1.15fr_0.85fr] lg:items-center">
                    <div className="space-y-6">
                        <span className="inline-flex items-center gap-2 rounded-full border border-emerald-200 bg-emerald-50 px-3 py-1 text-xs font-medium text-emerald-800 dark:border-emerald-900 dark:bg-emerald-950/60 dark:text-emerald-300">
                            Built for Poultry, Crop &amp; Fish Farmers
                        </span>
                        <h1 className="text-4xl leading-[1.1] font-semibold tracking-tight sm:text-5xl">
                            Run your entire farm from stocking or planting to
                            harvest &amp; profit.
                        </h1>
                        <p className="max-w-xl text-base leading-7 text-muted-foreground">
                            Onboard your poultry houses, crop fields, or fish
                            ponds in minutes. Log daily feed, mortality, water
                            quality, vaccines, stock levels, and sales in one
                            calm, mobile-friendly workspace.
                        </p>
                        <div className="flex flex-wrap gap-3">
                            <Link
                                href={user ? homeUrl : registerUrl}
                                className="inline-flex items-center gap-2 rounded-lg bg-[#1b4d3e] px-5 py-3 text-sm font-semibold text-white shadow-xs transition-colors hover:bg-[#256652]"
                            >
                                {user
                                    ? 'Open your workspace'
                                    : 'Onboard your farm'}
                                <ArrowRight
                                    className="size-4"
                                    aria-hidden="true"
                                />
                            </Link>
                            {!user && (
                                <Link
                                    href={loginUrl}
                                    className="inline-flex items-center rounded-lg border bg-card px-5 py-3 text-sm font-semibold hover:bg-accent"
                                >
                                    Log in
                                </Link>
                            )}
                        </div>
                    </div>

                    <div className="space-y-4 rounded-2xl border border-[#245c4b]/20 bg-gradient-to-br from-[#1b4d3e] to-[#13382c] p-7 text-white shadow-md">
                        <h2 className="text-lg font-semibold">
                            Everything your farm team needs daily
                        </h2>
                        <div className="space-y-4 pt-2">
                            <div className="flex gap-3.5">
                                <Package
                                    className="mt-0.5 size-5 shrink-0 text-emerald-300"
                                    aria-hidden="true"
                                />
                                <div>
                                    <p className="font-medium">
                                        Feed &amp; input stock control
                                    </p>
                                    <p className="text-sm text-emerald-100/80">
                                        Auto-deduct feed and fertilizers
                                        straight from daily logs with low-stock
                                        alerts.
                                    </p>
                                </div>
                            </div>
                            <div className="flex gap-3.5">
                                <HeartPulse
                                    className="mt-0.5 size-5 shrink-0 text-amber-300"
                                    aria-hidden="true"
                                />
                                <div>
                                    <p className="font-medium">
                                        Vaccination &amp; biosecurity guardrails
                                    </p>
                                    <p className="text-sm text-emerald-100/80">
                                        Apply starter schedules and track
                                        medication withdrawal periods before
                                        harvest.
                                    </p>
                                </div>
                            </div>
                            <div className="flex gap-3.5">
                                <Landmark
                                    className="mt-0.5 size-5 shrink-0 text-cyan-300"
                                    aria-hidden="true"
                                />
                                <div>
                                    <p className="font-medium">
                                        Per-batch P&amp;L &amp; optional
                                        investor portal
                                    </p>
                                    <p className="text-sm text-emerald-100/80">
                                        See true cycle margins on standalone
                                        farms, or enable investor approvals when
                                        funded.
                                    </p>
                                </div>
                            </div>
                        </div>
                    </div>
                </section>

                <section className="grid gap-5 md:grid-cols-3">
                    {enterprises.map((item) => {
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
                                    <span className="text-xs font-medium text-muted-foreground">
                                        {item.badge}
                                    </span>
                                </div>
                                <h3 className="mt-4 text-lg font-semibold">
                                    {item.title}
                                </h3>
                                <ul className="mt-3 space-y-2 text-sm text-muted-foreground">
                                    {item.points.map((point) => (
                                        <li
                                            key={point}
                                            className="flex items-start gap-2"
                                        >
                                            <CheckCircle2
                                                className="mt-0.5 size-4 shrink-0 text-primary"
                                                aria-hidden="true"
                                            />
                                            <span>{point}</span>
                                        </li>
                                    ))}
                                </ul>
                            </article>
                        );
                    })}
                </section>
            </main>

            <footer className="mx-auto flex max-w-6xl flex-wrap items-center justify-between gap-2 border-t px-6 py-6 text-xs text-muted-foreground">
                <span>
                    &copy; Farmwell &middot; Contribution Tracker Technologies
                </span>
                <a
                    href={privacyUrl}
                    className="hover:text-foreground hover:underline"
                >
                    Privacy Policy
                </a>
            </footer>
        </div>
    );
}
