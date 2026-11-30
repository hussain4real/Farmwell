import homepage from './.wrangler/homepage/index.html';

export default {
    fetch(request) {
        if (request.method !== 'GET' && request.method !== 'HEAD') {
            return new Response(null, {
                status: 405,
                headers: { Allow: 'GET, HEAD' },
            });
        }

        const url = new URL(request.url);

        if (
            url.pathname !== '/' ||
            url.hostname === 'www.farmwell.app' ||
            url.protocol !== 'https:'
        ) {
            const target = new URL(
                url.pathname === '/'
                    ? 'https://farmwell.app'
                    : 'https://app.farmwell.app',
            );
            target.pathname = url.pathname;
            target.search = url.search;

            return new Response(null, {
                status: 302,
                headers: { 'Cache-Control': 'no-store', Location: target.href },
            });
        }

        const refreshHomepageCache = url.searchParams.get('refresh-homepage') === '1';

        return new Response(request.method === 'HEAD' ? null : homepage, {
            headers: {
                'Cache-Control': refreshHomepageCache
                    ? 'no-store'
                    : 'public, max-age=300',
                ...(refreshHomepageCache && { 'Clear-Site-Data': '"cache"' }),
                'Content-Type': 'text/html; charset=utf-8',
                'Content-Security-Policy': [
                    "default-src 'none'",
                    "style-src 'unsafe-inline'",
                    'font-src data:',
                    'img-src https://app.farmwell.app',
                    'script-src https://static.cloudflareinsights.com/beacon.min.js https://static.cloudflareinsights.com/beacon.min.js/',
                    "connect-src 'self'",
                    "base-uri 'none'",
                    "frame-ancestors 'none'",
                ].join('; '),
                'X-Content-Type-Options': 'nosniff',
            },
        });
    },
};
