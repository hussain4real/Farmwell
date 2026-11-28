export async function pushEndpointHash(endpoint: string): Promise<string> {
    const bytes = await crypto.subtle.digest(
        'SHA-256',
        new TextEncoder().encode(endpoint),
    );

    return Array.from(new Uint8Array(bytes), (byte) =>
        byte.toString(16).padStart(2, '0'),
    ).join('');
}

export async function hasCurrentPushSubscription(
    worker: Pick<ServiceWorkerContainer, 'getRegistration'>,
    boundHash: string,
): Promise<boolean> {
    const registration = await worker.getRegistration();
    const subscription = await registration?.pushManager.getSubscription();

    return Boolean(
        subscription &&
        (subscription.expirationTime ?? Infinity) > Date.now() &&
        (await pushEndpointHash(subscription.endpoint)) === boundHash,
    );
}

export class DeviceBindingError extends Error {
    readonly status: number;

    constructor(status: number) {
        const messages: Record<number, string> = {
            0: 'Farmwell could not be reached. Reconnect and try again.',
            401: 'Sign in again, then enable notifications on this device.',
            403: 'Open your own Farmwell account to change device notifications.',
            409: 'The browser could not renew this device subscription. Reopen Farmwell and try again.',
            419: 'Your session expired. Reload Farmwell and try again.',
            422: 'Farmwell could not use the subscription from this browser. Try a supported browser on this device.',
            429: 'Wait a minute before trying to register this device again.',
        };
        super(
            messages[status] ??
                `Farmwell could not save this device setting (HTTP ${status}). Try again later.`,
        );
        this.status = status;
    }
}

export async function readyPushManager(
    worker: ServiceWorkerContainer,
): Promise<PushManager> {
    const existing = await worker.getRegistration();

    if (existing?.active) {
        return existing.pushManager;
    }

    const registration = await worker.register('/sw.js');

    if (!registration.active) {
        const installing = registration.installing ?? registration.waiting;
        await new Promise<void>((resolve, reject) => {
            function checkState() {
                if (
                    installing &&
                    installing.state !== 'activated' &&
                    installing.state !== 'redundant'
                ) {
                    return;
                }

                installing?.removeEventListener('statechange', checkState);

                if (registration.active || installing?.state === 'activated') {
                    resolve();
                } else {
                    reject(
                        new Error(
                            'The Farmwell service worker could not start.',
                        ),
                    );
                }
            }
            installing?.addEventListener('statechange', checkState);
            checkState();
        });
    }

    return registration.pushManager;
}

export async function bindDevicePush(
    manager: PushManager,
    publicKey: string,
    save: (body: PushSubscriptionJSON) => Promise<void>,
): Promise<PushSubscription> {
    const key = publicKey.trim().replace(/-/g, '+').replace(/_/g, '/');
    const bytes = Uint8Array.from(atob(key), (char) => char.charCodeAt(0));

    if (bytes.length !== 65 || bytes[0] !== 4) {
        throw new DOMException(
            'Invalid application server key',
            'InvalidAccessError',
        );
    }

    const subscribe = () =>
        manager.subscribe({
            userVisibleOnly: true,
            applicationServerKey: bytes,
        });
    // Start in the tap handler so the browser can prompt for permission.
    // A subscription with the same options is returned unchanged by the browser.
    let subscription: PushSubscription;

    try {
        subscription = await subscribe();
    } catch (error) {
        if (
            !(error instanceof DOMException) ||
            error.name !== 'InvalidStateError'
        ) {
            throw error;
        }

        const previous = await manager.getSubscription();

        if (!previous) {
            throw error;
        }

        await previous.unsubscribe();
        subscription = await subscribe();
    }

    if ((subscription.expirationTime ?? Infinity) <= Date.now()) {
        await subscription.unsubscribe();
        subscription = await subscribe();
    }

    try {
        await save(subscription.toJSON());
    } catch (error) {
        if (!(error instanceof DeviceBindingError) || error.status !== 409) {
            throw error;
        }

        await subscription.unsubscribe();
        subscription = await subscribe();
        await save(subscription.toJSON());
    }

    return subscription;
}

export function devicePushErrorMessage(
    error: unknown,
    fallback: string,
): string {
    if (error instanceof DeviceBindingError) {
        return error.message;
    }

    if (error instanceof DOMException) {
        switch (error.name) {
            case 'NotAllowedError':
                return 'Allow notifications for Farmwell in your browser and device settings, then try again.';
            case 'AbortError':
                return 'Your browser could not connect to its push service. Check that device notifications are enabled, then try again.';
            case 'InvalidCharacterError':
            case 'InvalidAccessError':
                return 'The browser could not use Farmwell’s push key. Contact Farmwell support.';
        }
    }

    return fallback;
}
