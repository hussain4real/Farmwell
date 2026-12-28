import '../css/app.css';
import { createInertiaApp, router } from '@inertiajs/react';
import type { ReactNode } from 'react';
import { AppErrorBoundary } from '@/components/common/AppErrorBoundary';
import { Toaster } from '@/components/ui/sonner';
import { initializeTheme } from '@/hooks/useAppearance';
import { AppLayout } from '@/layouts/AppLayout';
import { AuthLayout } from '@/layouts/AuthLayout';
import { SettingsLayout } from '@/layouts/SettingsLayout';
import { initializeAnalytics } from '@/lib/analytics';
import { initializeInstallPrompt } from '@/lib/installApp';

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

function MinimalLayout({ children }: { children: ReactNode }) {
    return (
        <>
            {children}
            <Toaster />
        </>
    );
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

initializeAnalytics(router);

router.on('flash', (event) => {
    const flash = (event as CustomEvent).detail?.flash;

    if (!flash?.toast) {
        return;
    }

    void import('@/lib/flashToast').then(({ showToast }) => {
        showToast(flash.toast);
    });
});

void createInertiaApp({
    serverHead: true,
    title: (title) => (title ? `${title} - ${appName}` : appName),
    withApp: (app) => <AppErrorBoundary>{app}</AppErrorBoundary>,
    layout: (name) => {
        switch (true) {
            case name === 'Welcome':
            case name === 'Pricing':
            case name === 'Error':
                return MinimalLayout;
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
        color: '#1b4d3e',
    },
});

initializeTheme();
