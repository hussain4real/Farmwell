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

    if (existing?.active && existing.active.state !== 'redundant') {
        return activePushManager(existing);
    }

    const registration = await worker.register('/sw.js');

    return activePushManager(registration);
}

async function activePushManager(
    registration: ServiceWorkerRegistration,
): Promise<PushManager> {
    if (registration.active?.state !== 'activated') {
        const installing =
            registration.active ??
            registration.installing ??
            registration.waiting;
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

                if (
                    registration.active?.state === 'activated' ||
                    installing?.state === 'activated'
                ) {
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

const registrationFailures = new Map([
    [
        'push service error',
        'The push provider returned an error while creating the device subscription.',
    ],
    [
        'push service not available',
        'The browser’s push provider is unavailable on this device.',
    ],
    [
        'could not connect to push server',
        'The browser could not reach its push provider.',
    ],
    [
        'storage corrupt',
        'The browser found damaged push registration data for this site.',
    ],
    [
        'storage error',
        'The browser could not read or save the push registration on this device.',
    ],
    [
        'registration limit has been reached',
        'The browser has reached its push subscription limit.',
    ],
    [
        'no Service Worker',
        'Reload Farmwell so its notification service can start.',
    ],
    ['renderer shutdown', 'Keep Farmwell open while enabling notifications.'],
    [
        'could not retrieve the public key',
        'The browser could not retrieve the encryption key for this device.',
    ],
    [
        'permission denied',
        'The browser declined the push request. Check the site permission in a regular tab.',
    ],
    [
        'missing applicationServerKey, and gcm_sender_id not found in manifest',
        'The browser did not receive an application server key.',
    ],
    [
        'missing applicationServerKey, and manifest empty or missing',
        'The browser did not receive an application server key.',
    ],
    [
        'GCM Sender IDs are no longer supported, please upgrade to VAPID authentication instead',
        'The browser expected a VAPID public key.',
    ],
]);

function registrationFailure(error: DOMException): string | undefined {
    const reason = error.message.split('Registration failed - ').at(-1);

    return reason && registrationFailures.has(reason) ? reason : undefined;
}

async function recoverAbortedRegistration(
    manager: PushManager,
    bytes: Uint8Array<ArrayBuffer>,
    error: DOMException,
): Promise<PushSubscription> {
    // Validate the actual public point after the browser call to preserve the tap gesture.
    try {
        await crypto.subtle.importKey(
            'raw',
            bytes,
            { name: 'ECDSA', namedCurve: 'P-256' },
            false,
            ['verify'],
        );
    } catch (keyError) {
        if (keyError instanceof DOMException && keyError.name === 'DataError') {
            throw new DOMException(
                'Invalid P-256 public key',
                'InvalidAccessError',
            );
        }

        throw error;
    }

    const reason = registrationFailure(error);

    if (
        !reason ||
        ![
            'push service error',
            'push service not available',
            'could not connect to push server',
        ].includes(reason)
    ) {
        throw error;
    }

    const permission = await manager
        .permissionState?.({
            applicationServerKey: bytes,
            userVisibleOnly: true,
        })
        .catch(() => undefined);

    if (permission !== 'granted') {
        throw error;
    }

    const existing = await manager.getSubscription().catch(() => null);
    const key = existing?.options.applicationServerKey;

    if (
        !existing ||
        !key ||
        key.byteLength !== bytes.length ||
        (existing.expirationTime ?? Infinity) <= Date.now() ||
        !new Uint8Array(key).every((byte, index) => byte === bytes[index]) ||
        !existing.getKey('p256dh') ||
        !existing.getKey('auth')
    ) {
        throw error;
    }

    return existing;
}

function decodePushPublicKey(publicKey: string): Uint8Array<ArrayBuffer> {
    const key = publicKey.trim().replace(/-/g, '+').replace(/_/g, '/');
    const bytes = Uint8Array.from(atob(key), (char) => char.charCodeAt(0));

    if (bytes.length !== 65 || bytes[0] !== 4) {
        throw new DOMException(
            'Invalid application server key',
            'InvalidAccessError',
        );
    }

    return bytes;
}

export async function bindDevicePush(
    manager: PushManager,
    publicKey: string,
    save: (body: PushSubscriptionJSON) => Promise<void>,
): Promise<PushSubscription> {
    const bytes = decodePushPublicKey(publicKey);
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
        if (!(error instanceof DOMException)) {
            throw error;
        }

        if (error.name === 'AbortError') {
            subscription = await recoverAbortedRegistration(
                manager,
                bytes,
                error,
            );
        } else if (error.name === 'InvalidStateError') {
            const previous = await manager.getSubscription();

            if (!previous) {
                throw error;
            }

            await previous.unsubscribe();
            subscription = await subscribe();
        } else {
            throw error;
        }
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
            case 'AbortError': {
                const reason = registrationFailure(error);

                return reason
                    ? `${registrationFailures.get(reason)} Browser detail: ${reason}.`
                    : 'The browser stopped push registration (AbortError) without a recognized reason.';
            }
            case 'InvalidCharacterError':
            case 'InvalidAccessError':
                return 'The browser could not use Farmwell’s push key. Contact Farmwell support.';
        }
    }

    return fallback;
}

async function testPushKey(
    manager: PushManager,
    key: BufferSource,
): Promise<string | null> {
    let subscription: PushSubscription;

    try {
        subscription = await manager.subscribe({
            userVisibleOnly: true,
            applicationServerKey: key,
        });
    } catch (error) {
        if (error instanceof DOMException) {
            return (
                registrationFailure(error) ??
                ([
                    'NotAllowedError',
                    'AbortError',
                    'InvalidAccessError',
                    'InvalidStateError',
                    'NetworkError',
                ].includes(error.name)
                    ? error.name
                    : 'unclassified browser error')
            );
        }

        return 'unclassified browser error';
    }

    await subscription.unsubscribe();

    return null;
}

export async function diagnoseDevicePush(
    worker: ServiceWorkerContainer,
    publicKey: string,
    permission: NotificationPermission,
): Promise<string> {
    if (permission !== 'granted') {
        return `The browser reports notification permission as “${permission}” for this site.`;
    }

    const configuredKey = decodePushPublicKey(publicKey);
    const registration = await worker.register('/push-check/worker.js');

    try {
        const manager = await activePushManager(registration);
        // Only this diagnostic worker's subscription can be removed here.
        const leftover = await manager.getSubscription();
        await leftover?.unsubscribe();
        const configuredFailure = await testPushKey(manager, configuredKey);

        if (!configuredFailure) {
            return 'Farmwell’s push key worked with a fresh service worker on this device. The original registration failed.';
        }

        const pending = await manager.getSubscription();

        if (pending && !(await pending.unsubscribe())) {
            return `The Farmwell key failed (${configuredFailure}). The browser could not remove the temporary subscription to test another key.`;
        }

        const control = await crypto.subtle.generateKey(
            { name: 'ECDSA', namedCurve: 'P-256' },
            false,
            ['verify', 'sign'],
        );
        const controlKey = await crypto.subtle.exportKey(
            'raw',
            control.publicKey,
        );
        const controlFailure = await testPushKey(manager, controlKey);

        if (!controlFailure) {
            return `The temporary key worked. Farmwell’s push key failed on the same worker (${configuredFailure}).`;
        }

        return `Both keys failed on a fresh service worker. Farmwell key (${configuredFailure}). Temporary key (${controlFailure}).`;
    } finally {
        await registration.unregister();
    }
}
