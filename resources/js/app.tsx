import '../css/app.css';
import { createInertiaApp, router } from '@inertiajs/react';
import type { ReactNode } from 'react';
import { Toaster } from '@/components/ui/sonner';
import { initializeTheme } from '@/hooks/useAppearance';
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

function DefaultAppLayout({ children }: { children: ReactNode }) {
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
    layout: (name) => {
        if (name === 'Welcome' || name === 'Error') {
            return null;
        }

        return DefaultAppLayout;
    },
    progress: {
        color: '#1b4d3e',
    },
});

initializeTheme();
