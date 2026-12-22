import inertia from '@inertiajs/vite';
import tailwindcss from '@tailwindcss/vite';
import react from '@vitejs/plugin-react';
import laravel from 'laravel-vite-plugin';
import { local } from 'laravel-vite-plugin/fonts';
import { defineConfig } from 'vite';

export default defineConfig(({ isSsrBuild }) => ({
    plugins: [
        laravel({
            input: ['resources/css/app.css', 'resources/js/app.tsx'],
            refresh: false,
            detectTls: false,
            fonts: [
                local('Instrument Sans', {
                    variants: [
                        {
                            src: 'resources/fonts/instrument-sans/regular.woff2',
                            weight: 400,
                        },
                        {
                            src: 'resources/fonts/instrument-sans/medium.woff2',
                            weight: 500,
                        },
                        {
                            src: 'resources/fonts/instrument-sans/semibold.woff2',
                            weight: 600,
                        },
                    ],
                }),
            ],
        }),
        inertia(),
        react(),
        tailwindcss(),
    ],
    ssr: isSsrBuild ? { noExternal: true } : undefined,
    server: {
        host: 'localhost',
        watch: { ignored: ['**/storage/**'] },
    },
}));
