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

const CONTENT_SECURITY_POLICY = [
    "default-src 'none'",
    "style-src 'unsafe-inline'",
    'font-src data:',
    'img-src https://app.farmwell.app',
    'script-src https://static.cloudflareinsights.com/beacon.min.js https://static.cloudflareinsights.com/beacon.min.js/',
    "connect-src 'self'",
    "base-uri 'none'",
    "frame-ancestors 'none'",
].join('; ');

export default {
    fetch(request) {
        if (request.method !== 'GET' && request.method !== 'HEAD') {
            return new Response(null, {
                status: 405,
                headers: { Allow: 'GET, HEAD' },
            });
        }

        const url = new URL(request.url);
        const route = STATIC_ROUTES.get(url.pathname);

        if (!route || url.hostname === 'www.farmwell.app' || url.protocol !== 'https:') {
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

        return new Response(request.method === 'HEAD' ? null : route.body, {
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
