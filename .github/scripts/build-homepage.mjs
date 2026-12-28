import { mkdir, readFile, writeFile } from 'node:fs/promises';
import { fileURLToPath } from 'node:url';
import { createInertiaApp } from '@inertiajs/react';
import { compile, optimize } from '@tailwindcss/node';
import react from '@vitejs/plugin-react';
import { createElement } from 'react';
import { renderToString } from 'react-dom/server';
import { createServer } from 'vite';

const project = new URL('../../', import.meta.url);
const appOrigin = 'https://app.farmwell.app';
const publicOrigin = 'https://farmwell.app';
const socialImage = `${appOrigin}/farmwell-social.jpg`;
const homeTitle = 'Farmwell — Farm Management &amp; Investor Reporting';
const homeDescription =
    'Manage poultry, crop, and fish operations on web or WhatsApp, track finances in NGN & USD, and share capital-first progress with investors.';
const pricingTitle = 'Pricing — Farmwell';
const pricingDescription =
    'Transparent NGN & USD reference pricing for poultry, crop, and fish farms. Start free on Starter or run a 60-day trial with no card required.';

function jsonLdScript(data) {
    return `<script type="application/ld+json">${JSON.stringify(data).replace(/</g, '\\u003c')}</script>`;
}

function extractClasses(html) {
    return Array.from(html.matchAll(/ class="([^"]+)"/g), ([, value]) =>
        value
            .replaceAll('&amp;', '&')
            .replaceAll('&quot;', '"')
            .split(/\s+/),
    ).flat();
}

function renderTemplateHtml(template) {
    return template
        .replace(
            /\s*\{\{if \.(?:GAMeasurementID|GTMContainerID)\}\}[\s\S]*?\{\{end\}\}/g,
            '',
        )
        .replaceAll('{{.AppName}}', 'Farmwell')
        .replaceAll('{{.Locale}}', 'en');
}

function renderDocument({
    pageTitle,
    pageDescription,
    canonicalUrl,
    jsonLd,
    css,
    fonts,
    bodyClasses,
    body,
}) {
    return `<!doctype html>
<html lang="en">
<head>
    <meta charset="utf-8">
    <meta name="viewport" content="width=device-width, initial-scale=1">
    <title>${pageTitle}</title>
    <meta name="description" content="${pageDescription}">
    <link rel="canonical" href="${canonicalUrl}">
    <link rel="icon" href="${appOrigin}/favicon.svg" type="image/svg+xml">
    <meta property="og:type" content="website">
    <meta property="og:site_name" content="Farmwell">
    <meta property="og:title" content="${pageTitle}">
    <meta property="og:description" content="${pageDescription}">
    <meta property="og:url" content="${canonicalUrl}">
    <meta property="og:image" content="${socialImage}">
    <meta property="og:image:type" content="image/jpeg">
    <meta property="og:image:width" content="1200">
    <meta property="og:image:height" content="630">
    <meta property="og:image:alt" content="Farmwell. Manage your farm. Keep investors informed. Rows of crops at sunrise.">
    <meta name="twitter:card" content="summary_large_image">
    ${jsonLdScript(jsonLd)}
    <style>${fonts.join('')}${css}</style>
</head>
<body class="${bodyClasses}">${body}</body>
</html>
`;
}

const server = await createServer({
    configFile: false,
    root: fileURLToPath(project),
    plugins: [react()],
    resolve: {
        alias: { '@': fileURLToPath(new URL('resources/js', project)) },
    },
    server: { middlewareMode: true, hmr: false, ws: false },
    optimizeDeps: { noDiscovery: true, include: [] },
    appType: 'custom',
});

let welcomeBody;
let pricingBody;
let defaultPricing;
let welcomeFaqs;

try {
    const welcomeMod = await server.ssrLoadModule(
        '/resources/js/pages/Welcome.tsx',
    );
    const pricingMod = await server.ssrLoadModule(
        '/resources/js/pages/Pricing.tsx',
    );

    defaultPricing = welcomeMod.DEFAULT_PUBLIC_PRICING;
    welcomeFaqs = welcomeMod.WELCOME_FAQS;

    const welcomeResult = await createInertiaApp({
        page: {
            component: 'Welcome',
            url: '/',
            version: null,
            props: {
                auth: { user: null },
                publicAppOrigin: appOrigin,
                pricing: defaultPricing,
                trialDays: defaultPricing.trialDays,
                whatsappSalesUrl: defaultPricing.whatsappSalesUrl,
                errors: {},
            },
            clearHistory: false,
            encryptHistory: false,
        },
        resolve: async () => welcomeMod.default,
        setup: ({ App, props }) => createElement(App, props),
        render: renderToString,
    });

    if (!welcomeResult?.body) {
        throw new Error('Inertia did not render the Farmwell welcome page.');
    }

    welcomeBody = welcomeResult.body;

    const pricingResult = await createInertiaApp({
        page: {
            component: 'Pricing',
            url: '/pricing',
            version: null,
            props: {
                auth: { user: null },
                publicAppOrigin: appOrigin,
                pricing: defaultPricing,
                trialDays: defaultPricing.trialDays,
                whatsappSalesUrl: defaultPricing.whatsappSalesUrl,
                errors: {},
            },
            clearHistory: false,
            encryptHistory: false,
        },
        resolve: async () => pricingMod.default,
        setup: ({ App, props }) => createElement(App, props),
        render: renderToString,
    });

    if (!pricingResult?.body) {
        throw new Error('Inertia did not render the Farmwell pricing page.');
    }

    pricingBody = pricingResult.body;
} finally {
    await server.close();
}

const cssFile = new URL('resources/css/app.css', project);
const appStyles = await readFile(cssFile, 'utf8');
const styles = await compile(
    appStyles
        .replace(
            /@custom-variant dark [^;]+;/,
            '@custom-variant dark (@media (prefers-color-scheme: dark));',
        )
        .replace(
            /\n\.dark \{([^}]+)\}/,
            '\n@media (prefers-color-scheme: dark) { :root {$1} }',
        ),
    {
        base: fileURLToPath(new URL('.', cssFile)),
        from: fileURLToPath(cssFile),
        onDependency() {},
    },
);

const bodyClasses = 'font-sans antialiased';
const classes = Array.from(
    new Set([
        ...bodyClasses.split(' '),
        ...extractClasses(welcomeBody),
        ...extractClasses(pricingBody),
    ]),
);
const fonts = await Promise.all(
    [
        [400, 'regular'],
        [500, 'medium'],
        [600, 'semibold'],
    ].map(async ([weight, variant]) => {
        const font = await readFile(
            new URL(
                `resources/fonts/instrument-sans/${variant}.woff2`,
                project,
            ),
        );

        return `@font-face{font-family:"Instrument Sans";font-style:normal;font-weight:${weight};font-display:swap;src:url("data:font/woff2;base64,${font.toString('base64')}") format("woff2")}`;
    }),
);
const css = optimize(styles.build(classes), { minify: true }).code;

const offerItems = defaultPricing.plans.flatMap((plan) => {
    const monthlyNaira = Math.round(plan.monthlyNgnMinor / 100);
    const annualNaira = Math.round(plan.annualNgnMinor / 100);

    if (monthlyNaira === 0) {
        return [
            {
                '@type': 'Offer',
                name: plan.label,
                description: plan.tagline,
                price: '0',
                priceCurrency: 'NGN',
                url: `${appOrigin}/register`,
            },
        ];
    }

    return [
        {
            '@type': 'Offer',
            name: `${plan.label} (Monthly)`,
            description: plan.tagline,
            price: String(monthlyNaira),
            priceCurrency: 'NGN',
            url: `${appOrigin}/register?plan=${plan.key}`,
        },
        {
            '@type': 'Offer',
            name: `${plan.label} (Annual — Save 17%)`,
            description: plan.tagline,
            price: String(annualNaira),
            priceCurrency: 'NGN',
            url: `${appOrigin}/register?plan=${plan.key}`,
        },
    ];
});

const homeJsonLd = [
    {
        '@context': 'https://schema.org',
        '@type': 'SoftwareApplication',
        name: 'Farmwell',
        applicationCategory: 'BusinessApplication',
        operatingSystem: 'Web, Android, iOS',
        url: `${publicOrigin}/`,
        description: homeDescription,
        offers: offerItems,
        publisher: {
            '@type': 'Organization',
            name: 'Contribution Tracker Technologies',
            email: defaultPricing.supportEmail,
        },
    },
    {
        '@context': 'https://schema.org',
        '@type': 'FAQPage',
        mainEntity: welcomeFaqs.map((faq) => ({
            '@type': 'Question',
            name: faq.question,
            acceptedAnswer: {
                '@type': 'Answer',
                text: faq.answer,
            },
        })),
    },
];

const pricingJsonLd = {
    '@context': 'https://schema.org',
    '@type': 'OfferCatalog',
    name: 'Farmwell Subscription Plans',
    url: `${publicOrigin}/pricing`,
    description: pricingDescription,
    itemListElement: offerItems,
};

const [privacyTemplate, termsTemplate, robotsTxt] = await Promise.all([
    readFile(new URL('resources/views/privacy.html', project), 'utf8'),
    readFile(new URL('resources/views/terms.html', project), 'utf8'),
    readFile(new URL('public/robots.txt', project), 'utf8'),
]);

const sitemapXml = `<?xml version="1.0" encoding="UTF-8"?>
<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
    <url>
        <loc>${publicOrigin}/</loc>
        <changefreq>weekly</changefreq>
        <priority>1.0</priority>
    </url>
    <url>
        <loc>${publicOrigin}/pricing</loc>
        <changefreq>weekly</changefreq>
        <priority>0.9</priority>
    </url>
    <url>
        <loc>${publicOrigin}/privacy</loc>
        <changefreq>monthly</changefreq>
        <priority>0.4</priority>
    </url>
    <url>
        <loc>${publicOrigin}/terms</loc>
        <changefreq>monthly</changefreq>
        <priority>0.4</priority>
    </url>
</urlset>
`;

const output = new URL('.wrangler/homepage/', project);

await mkdir(output, { recursive: true });
await Promise.all([
    writeFile(
        new URL('index.html', output),
        renderDocument({
            pageTitle: homeTitle,
            pageDescription: homeDescription,
            canonicalUrl: `${publicOrigin}/`,
            jsonLd: homeJsonLd,
            css,
            fonts,
            bodyClasses,
            body: welcomeBody,
        }),
    ),
    writeFile(
        new URL('pricing.html', output),
        renderDocument({
            pageTitle: pricingTitle,
            pageDescription: pricingDescription,
            canonicalUrl: `${publicOrigin}/pricing`,
            jsonLd: pricingJsonLd,
            css,
            fonts,
            bodyClasses,
            body: pricingBody,
        }),
    ),
    writeFile(
        new URL('privacy.html', output),
        renderTemplateHtml(privacyTemplate),
    ),
    writeFile(
        new URL('terms.html', output),
        renderTemplateHtml(termsTemplate),
    ),
    writeFile(new URL('sitemap.xml', output), sitemapXml),
    writeFile(new URL('robots.txt', output), robotsTxt),
]);
