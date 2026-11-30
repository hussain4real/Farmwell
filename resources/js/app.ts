import { createInertiaApp, router } from '@inertiajs/vue3';
import { defineAsyncComponent } from 'vue';
import { initializeTheme } from '@/composables/useAppearance';
import AuthLayout from '@/layouts/AuthLayout.vue';
import { initializeFlashToast } from '@/lib/flashToast';
import { initializeInstallPrompt } from '@/lib/installApp';
import { registerServiceWorker } from '@/lib/offlineLogQueue';
import { store as emailSignIn } from '@/routes/login';
import { verify as phoneSignIn } from '@/routes/phone-login';

const loadAppLayout = () => import('@/layouts/AppLayout.vue');
const AppLayout = defineAsyncComponent(loadAppLayout);
const SettingsLayout = defineAsyncComponent(
    () => import('@/layouts/settings/Layout.vue'),
);

const configuredAppName = import.meta.env.VITE_APP_NAME;
const appName =
    !configuredAppName || configuredAppName === 'Laravel'
        ? 'Farmwell'
        : configuredAppName;

initializeInstallPrompt();
registerServiceWorker();

router.on('start', ({ detail: { visit } }) => {
    if (
        visit.method === 'post' &&
        [emailSignIn.url(), phoneSignIn.url()].includes(visit.url.pathname)
    ) {
        void loadAppLayout().catch(() => {});
    }
});

createInertiaApp({
    title: (title) => (title ? `${title} - ${appName}` : appName),
    layout: (name) => {
        switch (true) {
            case name === 'Welcome':
                return null;
            case name.startsWith('auth/'):
                return AuthLayout;
            case name.startsWith('settings/'):
            case name.startsWith('teams/'):
                return [AppLayout, SettingsLayout];
            default:
                return AppLayout;
        }
    },
    progress: {
        color: '#4B5563',
    },
});

// This will set light / dark mode on page load...
initializeTheme();

// This will listen for flash toast data from the server...
initializeFlashToast();
