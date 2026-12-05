import { createInertiaApp, router } from '@inertiajs/vue3';
import { defineAsyncComponent } from 'vue';
import { initializeTheme } from '@/composables/useAppearance';
import AuthLayout from '@/layouts/AuthLayout.vue';
import { initializeInstallPrompt } from '@/lib/installApp';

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

function scheduleIdleWork(callback: () => void): void {
    if (typeof window === 'undefined') {
        return;
    }

    if ('requestIdleCallback' in window) {
        window.requestIdleCallback(callback, { timeout: 1500 });
    } else {
        setTimeout(callback, 0);
    }
}

initializeInstallPrompt();
scheduleIdleWork(() => {
    void import('@/lib/offlineLogQueue').then(({ registerServiceWorker }) => {
        registerServiceWorker();
    });
    void import('@/lib/appUpdates').then(({ initializeAppUpdates }) => {
        initializeAppUpdates();
    });
});

router.on('start', ({ detail: { visit } }) => {
    if (
        visit.method === 'post' &&
        ['/login', '/login/phone'].includes(visit.url.pathname)
    ) {
        void loadAppLayout().catch(() => {});
    }
});

router.on('flash', (event) => {
    const flash = (event as CustomEvent).detail?.flash;

    if (!flash?.toast) {
        return;
    }

    void import('@/lib/flashToast').then(({ showToast }) => {
        showToast(flash.toast);
    });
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
