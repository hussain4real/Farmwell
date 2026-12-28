export const GA_MEASUREMENT_ID_PATTERN = /^G-[A-Z0-9]{4,32}$/;
export const GTM_CONTAINER_ID_PATTERN = /^GTM-[A-Z0-9]{4,32}$/;

const SAFE_QUERY_PARAMS = new Set([
    'utm_source',
    'utm_medium',
    'utm_campaign',
    'utm_term',
    'utm_content',
    'utm_id',
    'plan',
    'billing',
    'tab',
    'period',
    'range',
]);

const REDACTED_PREFIX_ROUTES = [
    '/reset-password',
    '/verify-email',
    '/email/verify',
    '/invitations',
    '/team-invitations',
    '/accept-invitation',
];

// Mirrors teamSecondSegments in middleware/team_path.go so user-derived
// default workspace slugs (e.g. /jane-doe-s-team/dashboard) are normalized.
const TEAM_SECOND_SEGMENTS = new Set([
    'notifications',
    'dashboard',
    'assistant',
    'onboarding',
    'farms',
    'inventory',
    'health',
    'field-diary',
    'farm-tasks',
    'whatsapp-intakes',
    'finance',
    'harvests',
    'ai-summaries',
    'investors',
    'investor-portal',
    'commodities',
    'farm-activities',
    'investor-agreements',
    'evidence',
    'investor-evidence',
    'billing',
    'sample-farm',
]);

const ANALYTICS_PAGE_TITLES: Record<string, string> = {
    Welcome: 'Farmwell',
    Pricing: 'Pricing - Farmwell',
    Dashboard: 'Dashboard - Farmwell',
    Error: 'Error - Farmwell',
    'ai-summaries/Index': 'AI summaries - Farmwell',
    'assistant/Index': 'Farmwell Assistant - Farmwell',
    'auth/ConfirmPassword': 'Confirm password - Farmwell',
    'auth/ForgotPassword': 'Forgot password - Farmwell',
    'auth/Login': 'Log in - Farmwell',
    'auth/PhoneLogin': 'Phone sign-in - Farmwell',
    'auth/Register': 'Register - Farmwell',
    'auth/ResetPassword': 'Reset password - Farmwell',
    'auth/TwoFactorChallenge': 'Two-factor authentication - Farmwell',
    'auth/VerifyEmail': 'Email verification - Farmwell',
    'billing/Index': 'Plan & Billing - Farmwell',
    'cycles/Show': 'Cycle details - Farmwell',
    'farm-tasks/Index': 'Task Calendar - Farmwell',
    'farms/Index': 'Farms & Cycles - Farmwell',
    'farms/Show': 'Farm details - Farmwell',
    'field-diary/Exports': 'Activity Exports - Farmwell',
    'field-diary/Index': 'Field Diary - Farmwell',
    'finance/BudgetExports': 'Budget variance exports - Farmwell',
    'finance/Budgets': 'Finance / Budgets - Farmwell',
    'finance/Expenses': 'Finance / Expenses - Farmwell',
    'finance/ExternalTransfers': 'Finance / External Transfers - Farmwell',
    'finance/FundingPhases': 'Finance / Funding Phases - Farmwell',
    'finance/Index': 'Finance - Farmwell',
    'harvests/Exports': 'Harvest Exports - Farmwell',
    'harvests/Index': 'Harvests & Sales - Farmwell',
    'health/Index': 'Health & Vaccines - Farmwell',
    'inventory/Index': 'Stock & Feed Inventory - Farmwell',
    'investor-portal/Index': 'Investor Portal - Farmwell',
    'investor-portal/Portfolio': 'My Investments - Farmwell',
    'investor-portal/Statements': 'Investor statements - Farmwell',
    'investors/Approvals': 'Investor Approvals - Farmwell',
    'investors/Index': 'Investors - Farmwell',
    'notifications/Index': 'Notifications - Farmwell',
    'onboarding/Index': 'Onboard Farm - Farmwell',
    'platform/AiUsage': 'AI Usage & Costs - Farmwell',
    'platform/Index': 'Platform administration - Farmwell',
    'settings/Appearance': 'Appearance settings - Farmwell',
    'settings/Notifications': 'Notification settings - Farmwell',
    'settings/Profile': 'Profile settings - Farmwell',
    'settings/Security': 'Security settings - Farmwell',
    'teams/Edit': 'Team settings - Farmwell',
    'teams/Index': 'Teams - Farmwell',
    'whatsapp-intakes/Index': 'WhatsApp Intake - Farmwell',
};

const UUID_SEGMENT_PATTERN =
    /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const OPAQUE_TOKEN_SEGMENT_PATTERN = /^[A-Za-z0-9_-]{24,}$/;
const SAFE_COMPONENT_PATTERN = /^[A-Za-z0-9/_-]+$/;

const FARMWELL_HOSTS = new Set(['farmwell.app', 'app.farmwell.app']);

type GtagFunction = (
    command: 'event' | 'config' | 'js' | 'set',
    actionOrParams: string | Date | Record<string, string>,
    params?: Record<string, string>,
) => void;

type AnalyticsScriptElement = {
    async: boolean;
    src: string;
    parentNode?: {
        insertBefore: (
            newNode: AnalyticsScriptElement,
            referenceNode: AnalyticsScriptElement,
        ) => unknown;
    } | null;
};

type AnalyticsDocument = {
    referrer?: string;
    createElement?: (tagName: 'script') => AnalyticsScriptElement;
    getElementsByTagName?: (
        tagName: 'script',
    ) => ArrayLike<AnalyticsScriptElement>;
    head?: {
        appendChild: (node: AnalyticsScriptElement) => unknown;
    } | null;
};

type AnalyticsWindow = {
    location: { origin: string; reload?: () => void };
    document?: AnalyticsDocument;
    dataLayer?: unknown[];
    gtag?: GtagFunction;
    __FARMWELL_GTM_LOADED__?: boolean;
};

type NavigateEventDetail = {
    page?: {
        component?: string;
        url?: string;
        props?: {
            gaMeasurementId?: unknown;
            gtmContainerId?: unknown;
        };
    };
};

type AnalyticsRouter = {
    on: (
        event: 'navigate',
        callback: (event: { detail?: NavigateEventDetail }) => void,
    ) => void;
};

export function normalizeGaMeasurementId(value: unknown): string {
    if (typeof value !== 'string') {
        return '';
    }

    const trimmed = value.trim();

    return GA_MEASUREMENT_ID_PATTERN.test(trimmed) ? trimmed : '';
}

export function normalizeGtmContainerId(value: unknown): string {
    if (typeof value !== 'string') {
        return '';
    }

    const trimmed = value.trim();

    return GTM_CONTAINER_ID_PATTERN.test(trimmed) ? trimmed : '';
}

export function resolveAnalyticsTitle(component: unknown): string {
    if (typeof component !== 'string') {
        return 'Farmwell';
    }

    const mapped = ANALYTICS_PAGE_TITLES[component];

    if (mapped) {
        return mapped;
    }

    return SAFE_COMPONENT_PATTERN.test(component)
        ? `${component} - Farmwell`
        : 'Farmwell';
}

function redactPathname(pathname: string): string {
    for (const prefix of REDACTED_PREFIX_ROUTES) {
        if (pathname === prefix || pathname.startsWith(`${prefix}/`)) {
            const rest = pathname.slice(prefix.length);

            if (rest.length > 1) {
                return `${prefix}/[redacted]`;
            }
        }
    }

    const segments = pathname.split('/');

    // Leading slash creates an empty first element: ['', seg0, seg1, seg2, ...]
    if (
        segments.length >= 3 &&
        segments[1] &&
        TEAM_SECOND_SEGMENTS.has(segments[2])
    ) {
        segments[1] = '[team]';
    } else if (
        segments.length >= 4 &&
        ((segments[1] === 'settings' && segments[2] === 'teams') ||
            (segments[1] === 'platform' && segments[2] === 'workspaces')) &&
        segments[3]
    ) {
        segments[3] = '[team]';
    }

    return segments
        .map((segment) => {
            if (!segment || segment === '[team]') {
                return segment;
            }

            let decoded: string;

            try {
                decoded = decodeURIComponent(segment);
            } catch {
                decoded = segment;
            }

            if (
                decoded.includes('@') ||
                UUID_SEGMENT_PATTERN.test(segment) ||
                OPAQUE_TOKEN_SEGMENT_PATTERN.test(segment)
            ) {
                return '[redacted]';
            }

            return segment;
        })
        .join('/');
}

export function sanitizeAnalyticsLocation(
    rawUrl: string,
    origin: string,
): { pageLocation: string; pagePath: string } {
    let parsed: URL;

    try {
        parsed = new URL(rawUrl, origin);
    } catch {
        return {
            pagePath: '/',
            pageLocation: `${origin}/`,
        };
    }

    const sanitizedPath = redactPathname(parsed.pathname || '/');
    const safeParams = new URLSearchParams();

    for (const [key, value] of parsed.searchParams.entries()) {
        if (SAFE_QUERY_PARAMS.has(key)) {
            safeParams.append(key, value);
        }
    }

    const query = safeParams.toString();
    const pagePath = query ? `${sanitizedPath}?${query}` : sanitizedPath;

    return {
        pagePath,
        pageLocation: `${parsed.origin}${pagePath}`,
    };
}

export function sanitizeAnalyticsReferrer(
    rawReferrer: string,
    origin: string,
): string {
    const trimmed = rawReferrer.trim();

    if (!trimmed) {
        return '';
    }

    let parsed: URL;

    try {
        parsed = new URL(trimmed, origin);
    } catch {
        return '';
    }

    if (parsed.protocol !== 'http:' && parsed.protocol !== 'https:') {
        return '';
    }

    if (parsed.origin === origin || FARMWELL_HOSTS.has(parsed.hostname)) {
        return sanitizeAnalyticsLocation(parsed.href, origin).pageLocation;
    }

    return `${parsed.origin}/`;
}

export function trackPageView({
    measurementId,
    url,
    origin,
    title,
    referrer,
    gtag,
}: {
    measurementId: unknown;
    url: string;
    origin: string;
    title?: string;
    referrer?: string;
    gtag?: GtagFunction;
}): string | null {
    const id = normalizeGaMeasurementId(measurementId);

    if (!id || typeof gtag !== 'function') {
        return null;
    }

    const { pageLocation, pagePath } = sanitizeAnalyticsLocation(url, origin);
    const pageReferrer = sanitizeAnalyticsReferrer(referrer ?? '', origin);

    const pageParams = {
        page_location: pageLocation,
        page_path: pagePath,
        page_title: title ?? 'Farmwell',
        page_referrer: pageReferrer,
    };

    gtag('set', pageParams);
    gtag('event', 'page_view', {
        ...pageParams,
        send_to: id,
    });

    return pageLocation;
}

export function loadGtmContainer(
    win: AnalyticsWindow | undefined,
    containerId: unknown,
): boolean {
    const id = normalizeGtmContainerId(containerId);
    const doc = win?.document;

    if (!win || !id || win.__FARMWELL_GTM_LOADED__ || !doc?.createElement) {
        return false;
    }

    const firstScript = doc.getElementsByTagName?.('script')[0];
    const insertParent = firstScript?.parentNode ?? null;
    const head = doc.head ?? null;

    if ((!insertParent || !firstScript) && !head) {
        return false;
    }

    const script = doc.createElement('script');
    script.async = true;
    script.src = `https://www.googletagmanager.com/gtm.js?id=${id}`;

    win.dataLayer = win.dataLayer ?? [];
    win.dataLayer.push({ 'gtm.start': Date.now(), event: 'gtm.js' });
    win.__FARMWELL_GTM_LOADED__ = true;

    if (insertParent && firstScript) {
        insertParent.insertBefore(script, firstScript);
    } else {
        head?.appendChild(script);
    }

    return true;
}

export function initializeAnalytics(
    router: AnalyticsRouter,
    options?: {
        getWindow?: () => AnalyticsWindow | undefined;
        schedule?: (callback: () => void) => void;
    },
): void {
    const getWindow =
        options?.getWindow ??
        (() =>
            typeof window === 'undefined'
                ? undefined
                : (window as unknown as AnalyticsWindow));
    const schedule =
        options?.schedule ??
        ((callback: () => void) => {
            setTimeout(callback, 0);
        });
    let lastPageLocation: string | null = null;

    router.on('navigate', (event) => {
        const page = event.detail?.page;
        const winNow = getWindow();
        const gtmId = normalizeGtmContainerId(page?.props?.gtmContainerId);
        const gtmLoaded = Boolean(winNow?.__FARMWELL_GTM_LOADED__);

        if (gtmLoaded && !gtmId) {
            winNow?.location.reload?.();

            return;
        }

        if (!gtmLoaded && gtmId) {
            loadGtmContainer(winNow, gtmId);
        }

        const id = normalizeGaMeasurementId(page?.props?.gaMeasurementId);
        const url = page?.url;

        if (!id || typeof url !== 'string') {
            return;
        }

        const safeTitle = resolveAnalyticsTitle(page?.component);

        schedule(() => {
            const win = getWindow();

            if (!win) {
                return;
            }

            const referrer =
                lastPageLocation === null
                    ? (win.document?.referrer ?? '')
                    : lastPageLocation;
            const trackedLocation = trackPageView({
                measurementId: id,
                url,
                origin: win.location.origin,
                title: safeTitle,
                referrer,
                gtag: win.gtag,
            });

            if (trackedLocation) {
                lastPageLocation = trackedLocation;
            }
        });
    });
}
