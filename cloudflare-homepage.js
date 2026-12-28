import homepage from './.wrangler/homepage/index.html';
import pricing from './.wrangler/homepage/pricing.html';
import privacy from './.wrangler/homepage/privacy.html';
import robots from './.wrangler/homepage/robots.txt';
import sitemap from './.wrangler/homepage/sitemap.xml';
import terms from './.wrangler/homepage/terms.html';

const STATIC_ROUTES = new Map([
    ['/', { body: homepage, contentType: 'text/html; charset=utf-8' }],
    ['/pricing', { body: pricing, contentType: 'text/html; charset=utf-8' }],
    ['/privacy', { body: privacy, contentType: 'text/html; charset=utf-8' }],
    ['/terms', { body: terms, contentType: 'text/html; charset=utf-8' }],
    [
        '/sitemap.xml',
        { body: sitemap, contentType: 'application/xml; charset=utf-8' },
    ],
    ['/robots.txt', { body: robots, contentType: 'text/plain; charset=utf-8' }],
]);

const GA_MEASUREMENT_ID_PATTERN = /^G-[A-Z0-9]{4,32}$/;

const CONTENT_SECURITY_POLICY = [
    "default-src 'none'",
    "style-src 'unsafe-inline'",
    'font-src data:',
    'img-src https://app.farmwell.app https://*.google-analytics.com https://analytics.google.com https://*.analytics.google.com https://*.googletagmanager.com',
    'script-src https://static.cloudflareinsights.com/beacon.min.js https://static.cloudflareinsights.com/beacon.min.js/ https://www.googletagmanager.com https://farmwell.app/ga-init.js',
    "connect-src 'self' https://*.google-analytics.com https://analytics.google.com https://*.analytics.google.com https://*.googletagmanager.com",
    "base-uri 'none'",
    "frame-ancestors 'none'",
].join('; ');

function resolveGaMeasurementId(env) {
    if (env?.REHEARSAL_MODE === 'true') {
        return '';
    }

    const value =
        typeof env?.GA_MEASUREMENT_ID === 'string'
            ? env.GA_MEASUREMENT_ID.trim()
            : '';

    return GA_MEASUREMENT_ID_PATTERN.test(value) ? value : '';
}

function injectGaScripts(html, measurementId) {
    if (!measurementId) {
        return html;
    }

    const snippet = [
        `<script async src="https://www.googletagmanager.com/gtag/js?id=${measurementId}"></script>`,
        '<script defer src="/ga-init.js"></script>',
    ].join('\n    ');

    return html.replace('</head>', `    ${snippet}\n</head>`);
}

function gaInitScript(measurementId) {
    return [
        'window.dataLayer = window.dataLayer || [];',
        'function gtag(){window.dataLayer.push(arguments);}',
        'window.gtag = gtag;',
        "gtag('js', new Date());",
        "var safePath = '/';",
        "var safeLocation = window.location.origin + '/';",
        "var safeReferrer = '';",
        'try {',
        '    var parsedUrl = new URL(window.location.href);',
        '    var allowedParams = { utm_source: 1, utm_medium: 1, utm_campaign: 1, utm_term: 1, utm_content: 1, utm_id: 1, plan: 1, billing: 1, tab: 1, period: 1, range: 1 };',
        '    var safeParams = new URLSearchParams();',
        '    parsedUrl.searchParams.forEach(function(value, key) {',
        '        if (allowedParams[key]) safeParams.append(key, value);',
        '    });',
        '    var safeQuery = safeParams.toString();',
        "    safePath = safeQuery ? (parsedUrl.pathname || '/') + '?' + safeQuery : (parsedUrl.pathname || '/');",
        '    safeLocation = parsedUrl.origin + safePath;',
        '    if (document.referrer) {',
        '        var parsedReferrer = new URL(document.referrer);',
        "        if (parsedReferrer.protocol === 'http:' || parsedReferrer.protocol === 'https:') {",
        "            safeReferrer = parsedReferrer.origin + '/';",
        '        }',
        '    }',
        '} catch (e) {}',
        "gtag('set', { page_location: safeLocation, page_path: safePath, page_referrer: safeReferrer });",
        `gtag('config', '${measurementId}', { page_location: safeLocation, page_path: safePath, page_referrer: safeReferrer });`,
        '',
    ].join('\n');
}

export default {
    fetch(request, env) {
        if (request.method !== 'GET' && request.method !== 'HEAD') {
            return new Response(null, {
                status: 405,
                headers: { Allow: 'GET, HEAD' },
            });
        }

        const url = new URL(request.url);
        const gaMeasurementId = resolveGaMeasurementId(env);

        if (url.pathname === '/ga-init.js') {
            if (!gaMeasurementId) {
                return new Response(null, {
                    status: 404,
                    headers: { 'Cache-Control': 'no-store' },
                });
            }

            if (url.hostname === 'www.farmwell.app' || url.protocol !== 'https:') {
                const target = new URL('https://farmwell.app/ga-init.js');

                return new Response(null, {
                    status: 302,
                    headers: {
                        'Cache-Control': 'no-store',
                        Location: target.href,
                    },
                });
            }

            return new Response(
                request.method === 'HEAD'
                    ? null
                    : gaInitScript(gaMeasurementId),
                {
                    headers: {
                        'Cache-Control': 'public, max-age=300',
                        'Content-Type': 'application/javascript; charset=utf-8',
                        'X-Content-Type-Options': 'nosniff',
                    },
                },
            );
        }

        const route = STATIC_ROUTES.get(url.pathname);

        if (
            !route ||
            url.hostname === 'www.farmwell.app' ||
            url.protocol !== 'https:'
        ) {
            const target = new URL(
                route ? 'https://farmwell.app' : 'https://app.farmwell.app',
            );
            target.pathname = url.pathname;
            target.search = url.search;

            return new Response(null, {
                status: 302,
                headers: { 'Cache-Control': 'no-store', Location: target.href },
            });
        }

        const refreshHomepageCache =
            url.pathname === '/' &&
            url.searchParams.get('refresh-homepage') === '1';

        const body = route.contentType.startsWith('text/html')
            ? injectGaScripts(route.body, gaMeasurementId)
            : route.body;

        return new Response(request.method === 'HEAD' ? null : body, {
            headers: {
                'Cache-Control': refreshHomepageCache
                    ? 'no-store'
                    : 'public, max-age=300',
                ...(refreshHomepageCache && { 'Clear-Site-Data': '"cache"' }),
                'Content-Type': route.contentType,
                'Content-Security-Policy': CONTENT_SECURITY_POLICY,
                'X-Content-Type-Options': 'nosniff',
            },
        });
    },
};
