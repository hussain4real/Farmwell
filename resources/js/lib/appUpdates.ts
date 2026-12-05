export const APP_UPDATE_TOAST_ID = 'farmwell-app-update';
const DEFAULT_THROTTLE_MS = 60_000;
const BACKGROUND_CHECK_INTERVAL_MS = 10 * 60_000;
const DEFAULT_RELOAD_FALLBACK_MS = 1_500;

export type UpdatePromptActions = {
    onUpdate: () => void;
    onDismiss: () => void;
};

export type CheckForUpdateOptions = {
    force?: boolean;
    prompt?: boolean;
};

export type AppUpdateDependencies = {
    initialVersion: string | null;
    fetchVersion: () => Promise<string | null>;
    checkServiceWorkerUpdate?: () => Promise<void>;
    getWaitingWorker?: () => Promise<Pick<ServiceWorker, 'postMessage'> | null>;
    hasController?: () => boolean;
    onControllerChange?: (callback: () => void) => (() => void) | void;
    reload: () => void;
    promptUpdate: (actions: UpdatePromptActions) => void;
    now?: () => number;
    throttleMs?: number;
    reloadFallbackMs?: number;
};

export type AppUpdateManager = {
    checkForAppUpdate: (options?: CheckForUpdateOptions) => Promise<boolean>;
    applyAppUpdate: () => Promise<void>;
    notifyWaitingWorker: () => void;
};

export function createAppUpdateManager(
    deps: AppUpdateDependencies,
): AppUpdateManager {
    const now = deps.now ?? (() => Date.now());
    const throttleMs = deps.throttleMs ?? DEFAULT_THROTTLE_MS;
    const reloadFallbackMs =
        deps.reloadFallbackMs ?? DEFAULT_RELOAD_FALLBACK_MS;

    let currentVersion = deps.initialVersion;
    let lastCheckedAt: number | null = null;
    let promptedKey: string | null = null;
    let dismissedKey: string | null = null;
    let knownUpdateKey: string | null = null;
    let inFlightCheck: Promise<boolean> | null = null;
    let isApplying = false;

    function maybePrompt(updateKey: string, forcePrompt: boolean): void {
        if (!forcePrompt) {
            if (dismissedKey === updateKey || promptedKey === updateKey) {
                return;
            }
        }

        promptedKey = updateKey;
        deps.promptUpdate({
            onUpdate: () => {
                void applyAppUpdate();
            },
            onDismiss: () => {
                dismissedKey = updateKey;
                promptedKey = null;
            },
        });
    }

    async function runCheck(
        force: boolean,
        shouldPrompt: boolean,
    ): Promise<boolean> {
        lastCheckedAt = now();

        const [versionResult, waitingResult] = await Promise.all([
            deps
                .checkServiceWorkerUpdate?.()
                .catch(() => {})
                .then(() => deps.fetchVersion().catch(() => null)) ??
                deps.fetchVersion().catch(() => null),
            deps.getWaitingWorker?.().catch(() => null) ??
                Promise.resolve(null),
        ]);

        const remoteVersion = versionResult;

        if (!currentVersion && remoteVersion) {
            currentVersion = remoteVersion;
        }

        const hasVersionMismatch = Boolean(
            remoteVersion && currentVersion && remoteVersion !== currentVersion,
        );
        const hasWaitingWorker = Boolean(
            waitingResult && (deps.hasController?.() ?? true),
        );

        const updateKey = hasVersionMismatch
            ? (remoteVersion as string)
            : hasWaitingWorker
              ? 'sw-waiting'
              : null;

        knownUpdateKey = updateKey;

        if (!updateKey) {
            return false;
        }

        if (shouldPrompt) {
            maybePrompt(updateKey, force);
        }

        return true;
    }

    async function checkForAppUpdate(
        options: CheckForUpdateOptions = {},
    ): Promise<boolean> {
        const force = options.force === true;
        const shouldPrompt = options.prompt !== false;

        if (
            !force &&
            lastCheckedAt !== null &&
            now() - lastCheckedAt < throttleMs
        ) {
            if (knownUpdateKey && shouldPrompt) {
                maybePrompt(knownUpdateKey, false);
            }

            return knownUpdateKey !== null;
        }

        if (inFlightCheck) {
            return inFlightCheck;
        }

        inFlightCheck = runCheck(force, shouldPrompt).finally(() => {
            inFlightCheck = null;
        });

        return inFlightCheck;
    }

    async function applyAppUpdate(): Promise<void> {
        if (isApplying) {
            return;
        }

        isApplying = true;
        const waiting = await deps.getWaitingWorker?.().catch(() => null);

        if (waiting) {
            let completed = false;
            const cleanups: Array<() => void> = [];

            const finishReload = () => {
                if (completed) {
                    return;
                }

                completed = true;

                for (const cleanup of cleanups) {
                    cleanup();
                }

                deps.reload();
            };

            const timer = setTimeout(finishReload, reloadFallbackMs);
            cleanups.push(() => clearTimeout(timer));

            const unsubscribe = deps.onControllerChange?.(finishReload);

            if (unsubscribe) {
                cleanups.push(unsubscribe);
            }

            waiting.postMessage({ type: 'SKIP_WAITING' });

            return;
        }

        deps.reload();
    }

    function notifyWaitingWorker(): void {
        if (deps.hasController && !deps.hasController()) {
            return;
        }

        const updateKey = knownUpdateKey ?? 'sw-waiting';
        knownUpdateKey = updateKey;
        maybePrompt(updateKey, false);
    }

    return {
        checkForAppUpdate,
        applyAppUpdate,
        notifyWaitingWorker,
    };
}

let browserManager: AppUpdateManager | null = null;
let initialized = false;
const watchedRegistrations = new WeakSet<ServiceWorkerRegistration>();

function readMetaAppVersion(): string | null {
    if (typeof document === 'undefined') {
        return null;
    }

    const content = document
        .querySelector('meta[name="app-version"]')
        ?.getAttribute('content')
        ?.trim();

    return content ? content : null;
}

async function fetchServerAppVersion(): Promise<string | null> {
    if (typeof fetch === 'undefined') {
        return null;
    }

    const response = await fetch('/app-version', {
        cache: 'no-store',
        headers: {
            Accept: 'application/json',
        },
        credentials: 'same-origin',
    });

    if (!response.ok) {
        return null;
    }

    const payload = (await response.json()) as { version?: unknown };

    return typeof payload.version === 'string' && payload.version.trim() !== ''
        ? payload.version.trim()
        : null;
}

function getBrowserManager(): AppUpdateManager {
    if (browserManager) {
        return browserManager;
    }

    const swContainer =
        typeof navigator !== 'undefined' && 'serviceWorker' in navigator
            ? navigator.serviceWorker
            : null;

    browserManager = createAppUpdateManager({
        initialVersion: readMetaAppVersion(),
        fetchVersion: fetchServerAppVersion,
        checkServiceWorkerUpdate: async () => {
            if (!swContainer) {
                return;
            }

            const registration = await swContainer.getRegistration();
            await registration?.update();
        },
        getWaitingWorker: async () => {
            if (!swContainer) {
                return null;
            }

            const registration = await swContainer.getRegistration();

            return registration?.waiting ?? null;
        },
        hasController: () => Boolean(swContainer?.controller),
        onControllerChange: (callback) => {
            if (!swContainer) {
                return undefined;
            }

            swContainer.addEventListener('controllerchange', callback, {
                once: true,
            });

            return () => {
                swContainer.removeEventListener('controllerchange', callback);
            };
        },
        reload: () => {
            window.location.reload();
        },
        promptUpdate: ({ onUpdate, onDismiss }) => {
            void import('vue-sonner').then(({ toast }) => {
                toast('A new version of Farmwell is available', {
                    id: APP_UPDATE_TOAST_ID,
                    description: 'Update now to load the latest changes.',
                    duration: Infinity,
                    action: {
                        label: 'Update now',
                        onClick: onUpdate,
                    },
                    cancel: {
                        label: 'Later',
                        onClick: onDismiss,
                    },
                    onDismiss,
                });
            });
        },
    });

    return browserManager;
}

function observeRegistration(
    registration: ServiceWorkerRegistration | undefined,
    manager: AppUpdateManager,
): void {
    if (!registration || watchedRegistrations.has(registration)) {
        return;
    }

    watchedRegistrations.add(registration);

    if (registration.waiting) {
        manager.notifyWaitingWorker();
    }

    registration.addEventListener('updatefound', () => {
        const installing = registration.installing;

        if (!installing) {
            return;
        }

        installing.addEventListener('statechange', () => {
            if (
                installing.state === 'installed' &&
                navigator.serviceWorker.controller
            ) {
                manager.notifyWaitingWorker();
            }
        });
    });
}

export function initializeAppUpdates(): void {
    if (initialized || typeof window === 'undefined') {
        return;
    }

    initialized = true;
    const manager = getBrowserManager();

    if ('serviceWorker' in navigator) {
        void navigator.serviceWorker
            .getRegistration()
            .then((registration) => {
                observeRegistration(registration, manager);
            })
            .catch(() => {});

        void navigator.serviceWorker.ready
            .then((registration) => {
                observeRegistration(registration, manager);
            })
            .catch(() => {});
    }

    document.addEventListener('visibilitychange', () => {
        if (document.visibilityState === 'visible') {
            void manager.checkForAppUpdate();
        }
    });

    window.addEventListener('online', () => {
        void manager.checkForAppUpdate({ force: true });
    });

    window.setInterval(() => {
        if (document.visibilityState === 'visible') {
            void manager.checkForAppUpdate();
        }
    }, BACKGROUND_CHECK_INTERVAL_MS);

    void manager.checkForAppUpdate();
}

export function checkForAppUpdate(
    options?: CheckForUpdateOptions,
): Promise<boolean> {
    return getBrowserManager().checkForAppUpdate(options);
}

export function applyAppUpdate(): Promise<void> {
    return getBrowserManager().applyAppUpdate();
}
