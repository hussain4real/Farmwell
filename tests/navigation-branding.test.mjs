import assert from 'node:assert/strict';
import { after, test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { createInertiaApp } from '@inertiajs/react';
import react from '@vitejs/plugin-react';
import { createElement } from 'react';
import { renderToString } from 'react-dom/server';
import { createServer } from 'vite';

const server = await createServer({
    configFile: false,
    plugins: [react()],
    resolve: {
        alias: {
            '@': fileURLToPath(new URL('../resources/js', import.meta.url)),
        },
    },
    server: { middlewareMode: true, hmr: false, ws: false },
    optimizeDeps: { noDiscovery: true, include: [] },
    appType: 'custom',
});
after(() => server.close());

for (const layout of ['AppSidebar', 'AppHeader']) {
    test(`${layout} renders farm navigation without developer links`, async () => {
        const { default: Navigation } = await server.ssrLoadModule(
            `/resources/js/components/shell/${layout}.tsx`,
        );
        const { SidebarProvider } = await server.ssrLoadModule(
            '/resources/js/components/ui/sidebar/index.tsx',
        );
        const Page = () =>
            createElement(SidebarProvider, null, createElement(Navigation));
        const result = await createInertiaApp({
            page: {
                component: 'NavigationTest',
                url: '/test-farm/dashboard',
                version: 'test',
                props: {
                    auth: {
                        user: {
                            id: 1,
                            name: 'Farm Admin',
                            email: 'admin@example.test',
                        },
                    },
                    currentTeam: {
                        id: 1,
                        name: 'Test Farm',
                        slug: 'test-farm',
                        role: 'admin',
                    },
                    currentTeamPermissions: {
                        canViewFarmOperations: true,
                        canManageFieldWork: true,
                    },
                    teams: [],
                    errors: {},
                },
                clearHistory: false,
                encryptHistory: false,
            },
            resolve: () => Page,
            setup: ({ App, props }) => createElement(App, props),
            render: renderToString,
        });

        assert.match(result.body, /Farmwell/);
        assert.match(result.body, /Field Diary/);
        assert.match(result.body, /href="\/test-farm\/field-diary"/);
        assert.doesNotMatch(
            result.body,
            /Repository|Documentation|laravel\.com|github\.com/,
        );
    });
}
