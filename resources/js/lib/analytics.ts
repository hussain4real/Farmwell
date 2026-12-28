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
    command: 'event' | 'config' | 'js',
    action: string | Date,
    params?: Record<string, string>,
) => void;

type AnalyticsWindow = {
    location: { origin: string };
    document?: { title?: string };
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

export function trackPageView({
    measurementId,
    url,
    origin,
    title,
    gtag,
}: {
    measurementId: unknown;
    url: string;
    origin: string;
    title?: string;
    gtag?: GtagFunction;
}): boolean {
    const id = normalizeGaMeasurementId(measurementId);

    if (!id || typeof gtag !== 'function') {
        return false;
    }

    const { pageLocation, pagePath } = sanitizeAnalyticsLocation(url, origin);

    gtag('event', 'page_view', {
        page_location: pageLocation,
        page_path: pagePath,
        page_title: title ?? '',
        send_to: id,
    });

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

            trackPageView({
                measurementId: id,
                url,
                origin: win.location.origin,
                title: win.document?.title ?? '',
                gtag: win.gtag,
            });
        });
    });
}
