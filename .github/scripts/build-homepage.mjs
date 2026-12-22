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
const description =
    'Manage poultry, crop and fish operations, track farm finances, and share progress with investors in one workspace.';
const title = 'Farmwell — Farm Management &amp; Investor Reporting';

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

let body;

try {
    const result = await createInertiaApp({
        page: {
            component: 'Welcome',
            url: '/',
            version: null,
            props: {
                auth: { user: null },
                publicAppOrigin: appOrigin,
                errors: {},
            },
            clearHistory: false,
            encryptHistory: false,
        },
        resolve: async () => {
            const mod = await server.ssrLoadModule(
                '/resources/js/pages/Welcome.tsx',
            );

            return mod.default;
        },
        setup: ({ App, props }) => createElement(App, props),
        render: renderToString,
    });

    if (!result?.body) {
        throw new Error('Inertia did not render the Farmwell welcome page.');
    }

    body = result.body;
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
const classes = [
    ...bodyClasses.split(' '),
    ...Array.from(body.matchAll(/ class="([^"]+)"/g), ([, value]) =>
        value.split(/\s+/),
    ).flat(),
];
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
const output = new URL('.wrangler/homepage/', project);

await mkdir(output, { recursive: true });
await writeFile(
    new URL('index.html', output),
    `<!doctype html>
<html lang="en">
<head>
    <meta charset="utf-8">
    <meta name="viewport" content="width=device-width, initial-scale=1">
    <title>${title}</title>
    <meta name="description" content="${description}">
    <link rel="canonical" href="${publicOrigin}/">
    <link rel="icon" href="${appOrigin}/favicon.svg" type="image/svg+xml">
    <meta property="og:type" content="website">
    <meta property="og:site_name" content="Farmwell">
    <meta property="og:title" content="${title}">
    <meta property="og:description" content="${description}">
    <meta property="og:url" content="${publicOrigin}/">
    <meta property="og:image" content="${socialImage}">
    <meta property="og:image:type" content="image/jpeg">
    <meta property="og:image:width" content="1200">
    <meta property="og:image:height" content="630">
    <meta property="og:image:alt" content="Farmwell. Manage your farm. Keep investors informed. Rows of crops at sunrise.">
    <meta name="twitter:card" content="summary_large_image">
    <style>${fonts.join('')}${css}</style>
</head>
<body class="${bodyClasses}">${body}</body>
</html>
`,
);
