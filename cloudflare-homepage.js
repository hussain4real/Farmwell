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
const GTM_CONTAINER_ID_PATTERN = /^GTM-[A-Z0-9]{4,32}$/;

const CONTENT_SECURITY_POLICY = [
    "default-src 'none'",
    "style-src 'unsafe-inline'",
    'font-src data:',
    'img-src https://app.farmwell.app https://*.google-analytics.com https://analytics.google.com https://*.analytics.google.com https://*.googletagmanager.com',
    'script-src https://static.cloudflareinsights.com/beacon.min.js https://static.cloudflareinsights.com/beacon.min.js/ https://www.googletagmanager.com https://farmwell.app/ga-init.js https://farmwell.app/gtm-init.js',
    "connect-src 'self' https://*.google-analytics.com https://analytics.google.com https://*.analytics.google.com https://*.googletagmanager.com",
    'frame-src https://www.googletagmanager.com',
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

function resolveGtmContainerId(env) {
    if (env?.REHEARSAL_MODE === 'true') {
        return '';
    }

    const value =
        typeof env?.GTM_CONTAINER_ID === 'string'
            ? env.GTM_CONTAINER_ID.trim()
            : '';

    return GTM_CONTAINER_ID_PATTERN.test(value) ? value : '';
}

function injectTrackingScripts(html, gaMeasurementId, gtmContainerId) {
    let result = html;
    const headTags = [];

    if (gaMeasurementId) {
        headTags.push(
            `<script async src="https://www.googletagmanager.com/gtag/js?id=${gaMeasurementId}"></script>`,
            '<script defer src="/ga-init.js"></script>',
        );
    }

    if (gtmContainerId) {
        headTags.push('<script defer src="/gtm-init.js"></script>');
    }

    if (headTags.length > 0) {
        result = result.replace(
            '</head>',
            `    ${headTags.join('\n    ')}\n</head>`,
        );
    }

    if (gtmContainerId) {
        const noscript = `<noscript><iframe src="https://www.googletagmanager.com/ns.html?id=${gtmContainerId}" height="0" width="0" style="display:none;visibility:hidden"></iframe></noscript>`;
        result = result.replace(/<body\b[^>]*>/i, (match) => `${match}\n    ${noscript}`);
    }

    return result;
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
        `gtag('config', '${measurementId}');`,
        '',
    ].join('\n');
}

function gtmInitScript(containerId) {
    return [
        'window.dataLayer = window.dataLayer || [];',
        "window.dataLayer.push({ 'gtm.start': new Date().getTime(), event: 'gtm.js' });",
        '(function() {',
        "    var script = document.createElement('script');",
        '    script.async = true;',
        `    script.src = 'https://www.googletagmanager.com/gtm.js?id=${containerId}';`,
        "    var firstScript = document.getElementsByTagName('script')[0];",
        '    if (firstScript && firstScript.parentNode) {',
        '        firstScript.parentNode.insertBefore(script, firstScript);',
        '    } else {',
        '        document.head.appendChild(script);',
        '    }',
        '})();',
        '',
    ].join('\n');
}

function serveExternalInitScript(request, url, scriptPath, id, renderBody) {
    if (!id) {
        return new Response(null, {
            status: 404,
            headers: { 'Cache-Control': 'no-store' },
        });
    }

    if (url.hostname === 'www.farmwell.app' || url.protocol !== 'https:') {
        const target = new URL(`https://farmwell.app${scriptPath}`);

        return new Response(null, {
            status: 302,
            headers: {
                'Cache-Control': 'no-store',
                Location: target.href,
            },
        });
    }

    return new Response(request.method === 'HEAD' ? null : renderBody(id), {
        headers: {
            'Cache-Control': 'public, max-age=300',
            'Content-Type': 'application/javascript; charset=utf-8',
            'X-Content-Type-Options': 'nosniff',
        },
    });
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
        const gtmContainerId = resolveGtmContainerId(env);

        if (url.pathname === '/ga-init.js') {
            return serveExternalInitScript(
                request,
                url,
                '/ga-init.js',
                gaMeasurementId,
                gaInitScript,
            );
        }

        if (url.pathname === '/gtm-init.js') {
            return serveExternalInitScript(
                request,
                url,
                '/gtm-init.js',
                gtmContainerId,
                gtmInitScript,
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
            ? injectTrackingScripts(route.body, gaMeasurementId, gtmContainerId)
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
