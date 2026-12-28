export const GA_MEASUREMENT_ID_PATTERN = /^G-[A-Z0-9]{4,32}$/;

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
    '/invitations',
    '/team-invitations',
    '/accept-invitation',
];

const UUID_SEGMENT_PATTERN =
    /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const OPAQUE_TOKEN_SEGMENT_PATTERN = /^[A-Za-z0-9_-]{24,}$/;

type GtagFunction = (
    command: 'event' | 'config' | 'js' | 'set',
    actionOrParams: string | Date | Record<string, string>,
    params?: Record<string, string>,
) => void;

const FARMWELL_HOSTS = new Set(['farmwell.app', 'app.farmwell.app']);

type AnalyticsWindow = {
    location: { origin: string };
    document?: { title?: string; referrer?: string };
    gtag?: GtagFunction;
};

type NavigateEventDetail = {
    page?: {
        url?: string;
        props?: {
            gaMeasurementId?: unknown;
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

function redactPathname(pathname: string): string {
    for (const prefix of REDACTED_PREFIX_ROUTES) {
        if (pathname === prefix || pathname.startsWith(`${prefix}/`)) {
            const rest = pathname.slice(prefix.length);

            if (rest.length > 1) {
                return `${prefix}/[redacted]`;
            }
        }
    }

    return pathname
        .split('/')
        .map((segment) => {
            if (!segment) {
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
        page_title: title ?? '',
        page_referrer: pageReferrer,
    };

    gtag('set', pageParams);
    gtag('event', 'page_view', {
        ...pageParams,
        send_to: id,
    });

    return pageLocation;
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
        const id = normalizeGaMeasurementId(page?.props?.gaMeasurementId);
        const url = page?.url;

        if (!id || typeof url !== 'string') {
            return;
        }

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
                title: win.document?.title ?? '',
                referrer,
                gtag: win.gtag,
            });

            if (trackedLocation) {
                lastPageLocation = trackedLocation;
            }
        });
    });
}
