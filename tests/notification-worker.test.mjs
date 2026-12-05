import assert from 'node:assert/strict';
import { createECDH, createHash } from 'node:crypto';
import { readFile } from 'node:fs/promises';
import test from 'node:test';
import vm from 'node:vm';
import {
    bindDevicePush,
    DeviceBindingError,
    diagnoseDevicePush,
    devicePushErrorMessage,
    hasCurrentPushSubscription,
    readyPushManager,
} from '../resources/js/lib/deviceNotifications.ts';

const keyBytes = Uint8Array.from(createECDH('prime256v1').generateKeys());
const publicKey = Buffer.from(keyBytes).toString('base64url');

test('the isolated push comparison uses separate credentials, keeps the real worker intact and cleans up', async () => {
    for (const [errors, expected] of [
        [[null], /push key worked/],
        [['push service error', null], /temporary key worked/i],
        [
            ['push service error', 'storage error'],
            /both keys failed.*push service error.*storage error/i,
        ],
    ]) {
        const keys = [];
        let unregistered = false;
        let unsubscribed = 0;
        const worker = {
            async register(path) {
                assert.equal(path, '/push-check/worker.js');

                return {
                    active: { state: 'activated' },
                    pushManager: {
                        getSubscription: async () => null,
                        subscribe: async ({ applicationServerKey }) => {
                            const reason = errors[keys.length];
                            keys.push(Buffer.from(applicationServerKey));

                            if (reason) {
                                throw new DOMException(
                                    'Registration failed - ' + reason,
                                    'AbortError',
                                );
                            }

                            return {
                                unsubscribe: async () => {
                                    unsubscribed++;

                                    return true;
                                },
                            };
                        },
                    },
                    unregister: async () => {
                        unregistered = true;

                        return true;
                    },
                };
            },
        };
        assert.match(
            await diagnoseDevicePush(worker, publicKey, 'granted'),
            expected,
        );
        assert.equal(unregistered, true);
        assert.equal(unsubscribed, errors.includes(null) ? 1 : 0);
        assert.deepEqual(keys[0], Buffer.from(keyBytes));
        assert.equal(keys.length, errors.length);

        if (keys[1]) {
            assert.notDeepEqual(keys[0], keys[1]);
        }
    }

    assert.match(await diagnoseDevicePush({}, publicKey, 'denied'), /denied/);
});

function pushBrowser() {
    let current = null;
    let created = 0;

    return {
        permissionState: async () => 'granted',
        getSubscription: async () => current,
        async subscribe({ applicationServerKey, userVisibleOnly }) {
            assert.deepEqual(applicationServerKey, keyBytes);
            assert.equal(userVisibleOnly, true);

            if (current) {
                if (
                    !Buffer.from(current.options.applicationServerKey).equals(
                        applicationServerKey,
                    )
                ) {
                    throw new DOMException(
                        'Subscription options differ',
                        'InvalidStateError',
                    );
                }

                return current;
            }

            const endpoint = 'test-device-' + ++created;
            current = {
                options: { applicationServerKey: applicationServerKey.buffer },
                getKey: (name) =>
                    name === 'p256dh'
                        ? applicationServerKey.buffer
                        : new ArrayBuffer(16),
                expirationTime: null,
                toJSON: () => ({ endpoint }),
                unsubscribe: async () => {
                    current = null;

                    return true;
                },
            };

            return current;
        },
    };
}

test('settings reuse an active worker and wait for the first installation to finish or fail', async () => {
    const manager = pushBrowser();
    assert.equal(
        await readyPushManager({
            getRegistration: async () => ({
                active: { state: 'activated' },
                pushManager: manager,
            }),
        }),
        manager,
    );

    for (const state of ['activated', 'redundant']) {
        const installing = new EventTarget();
        installing.state = 'installing';
        const ready = readyPushManager({
            getRegistration: async () => undefined,
            register: async (path) => {
                assert.equal(path, '/sw.js');
                setImmediate(() => {
                    installing.state = state;
                    installing.dispatchEvent(new Event('statechange'));
                });

                return { installing, pushManager: manager };
            },
        });

        if (state === 'activated') {
            assert.equal(await ready, manager);
        } else {
            await assert.rejects(ready, /service worker/);
        }
    }
});

test('a worker that is still activating is ready only after its state changes to activated', async () => {
    const active = new EventTarget();
    active.state = 'activating';
    let ready = false;
    const result = readyPushManager({
        getRegistration: async () => ({ active, pushManager: {} }),
    }).then(() => {
        ready = true;
    });
    await new Promise((resolve) => setImmediate(resolve));
    assert.equal(ready, false);
    active.state = 'activated';
    active.dispatchEvent(new Event('statechange'));
    await result;
    assert.equal(ready, true);
});

test('the browser can prompt for push during the enable tap', async () => {
    let tapping = true;
    const manager = pushBrowser();
    const original = manager.subscribe.bind(manager);
    manager.subscribe = (options) => {
        assert.equal(tapping, true);

        return original(options);
    };
    const binding = bindDevicePush(manager, publicKey, async () => {});
    tapping = false;
    await binding;
});

test('retrying a failed save binds the same browser subscription', async () => {
    const manager = pushBrowser();
    const saved = [];
    await assert.rejects(
        bindDevicePush(manager, publicKey, async () => {
            throw new DeviceBindingError(503);
        }),
        DeviceBindingError,
    );

    await bindDevicePush(manager, publicKey, async (body) => saved.push(body));

    assert.deepEqual(saved, [{ endpoint: 'test-device-1' }]);
});

test('an account conflict renews the subscription and retries the binding once', async () => {
    const manager = pushBrowser();
    const endpoints = [];
    await bindDevicePush(manager, publicKey, async () => {});

    await bindDevicePush(manager, publicKey, async ({ endpoint }) => {
        endpoints.push(endpoint);

        if (endpoints.length === 1) {
            throw new DeviceBindingError(409);
        }
    });
    assert.deepEqual(endpoints, ['test-device-1', 'test-device-2']);

    let attempts = 0;
    await assert.rejects(
        bindDevicePush(manager, publicKey, async () => {
            attempts++;

            throw new DeviceBindingError(409);
        }),
        DeviceBindingError,
    );
    assert.equal(attempts, 2);
});

test('expired subscriptions and subscriptions created with an old push key are replaced', async () => {
    for (const change of [
        (subscription) => {
            subscription.expirationTime = Date.now() - 1;
        },
        (subscription) => {
            subscription.options.applicationServerKey = new ArrayBuffer(65);
        },
    ]) {
        const manager = pushBrowser();
        await bindDevicePush(manager, publicKey, async () => {});
        change(await manager.getSubscription());
        const saved = [];

        await bindDevicePush(manager, publicKey, async (body) =>
            saved.push(body),
        );
        assert.deepEqual(saved, [{ endpoint: 'test-device-2' }]);
    }
});

test('setup errors distinguish the browser push service, the server key and the signed-in session', async () => {
    const manager = pushBrowser();
    const fallback = 'Browser registration failed.';
    const describe = (error) => devicePushErrorMessage(error, fallback);
    assert.match(
        describe(new DOMException('', 'AbortError')),
        /browser.*stopped/i,
    );
    assert.match(describe(new DeviceBindingError(419)), /session expired/i);
    assert.equal(describe(new Error()), fallback);

    for (const invalidKey of ['broken key!', 'YQ']) {
        await assert.rejects(
            bindDevicePush(manager, invalidKey, async () => {}),
            (error) => {
                assert.match(describe(error), /Farmwell’s push key/);

                return true;
            },
        );
    }

    assert.equal(await manager.getSubscription(), null);
});

test('the enrollment screen distinguishes native failures before the device is saved', async () => {
    for (const [reason, expected] of [
        ['storage corrupt', /storage corrupt/i],
        ['storage error', /storage error/i],
        ['push service error', /push service error/i],
        ['push service not available', /push service not available/i],
        ['no Service Worker', /no service worker/i],
        ['registration limit has been reached', /registration limit/i],
        [
            'could not retrieve the public key',
            /could not retrieve the public key/i,
        ],
    ]) {
        const manager = pushBrowser();
        manager.subscribe = async () => {
            throw new DOMException(
                'Registration failed - ' + reason,
                'AbortError',
            );
        };
        const saves = [];
        await assert.rejects(
            bindDevicePush(manager, publicKey, async (body) =>
                saves.push(body),
            ),
            (error) => {
                assert.match(devicePushErrorMessage(error, ''), expected);

                return true;
            },
        );
        assert.deepEqual(saves, []);
    }

    assert.doesNotMatch(
        devicePushErrorMessage(
            new DOMException('private endpoint example.invalid', 'AbortError'),
            '',
        ),
        /example.invalid/,
    );
});

test('a provider error can reuse an active, matching subscription with granted permission', async () => {
    const manager = pushBrowser();
    const existing = await manager.subscribe({
        applicationServerKey: keyBytes,
        userVisibleOnly: true,
    });
    manager.subscribe = async () => {
        throw new DOMException(
            'Registration failed - push service error',
            'AbortError',
        );
    };
    manager.permissionState = async () => 'granted';
    const saves = [];
    assert.equal(
        await bindDevicePush(manager, publicKey, async (body) =>
            saves.push(body),
        ),
        existing,
    );
    assert.deepEqual(saves, [existing.toJSON()]);

    const originalKey = existing.options.applicationServerKey;

    for (const [permission, key, expirationTime] of [
        ['prompt', originalKey, null],
        ['denied', originalKey, null],
        ['granted', new ArrayBuffer(65), null],
        ['granted', originalKey, 1],
    ]) {
        manager.permissionState = async () => permission;
        existing.options.applicationServerKey = key;
        existing.expirationTime = expirationTime;
        await assert.rejects(
            bindDevicePush(manager, publicKey, async (body) =>
                saves.push(body),
            ),
            { name: 'AbortError' },
        );
    }

    assert.equal(saves.length, 1);
});

test('an invalid production public point is identified even when the provider returns only AbortError', async () => {
    const manager = pushBrowser();
    manager.subscribe = async () => {
        throw new DOMException(
            'Registration failed - push service error',
            'AbortError',
        );
    };
    const invalidPoint = Buffer.alloc(65, 0);
    invalidPoint[0] = 4;
    await assert.rejects(
        bindDevicePush(manager, invalidPoint.toString('base64url'), async () =>
            assert.fail('unexpected save'),
        ),
        { name: 'InvalidAccessError' },
    );
});

test('a previously bound device can re-enroll when its browser registration or subscription expires or disappears', async () => {
    const endpoint = 'https://example.test/this-device';
    const boundHash = createHash('sha256').update(endpoint).digest('hex');
    const worker = (subscription) => ({
        getRegistration: async () => ({
            pushManager: {
                getSubscription: async () =>
                    subscription && { endpoint, ...subscription },
            },
        }),
    });

    assert.equal(
        await hasCurrentPushSubscription(
            {
                getRegistration: async () => undefined,
            },
            boundHash,
        ),
        false,
    );
    assert.equal(
        await hasCurrentPushSubscription(worker(null), boundHash),
        false,
    );
    assert.equal(
        await hasCurrentPushSubscription(
            worker({ endpoint: 'https://example.test/unbound' }),
            boundHash,
        ),
        false,
    );
    assert.equal(
        await hasCurrentPushSubscription(
            worker({ expirationTime: Date.now() - 1000 }),
            boundHash,
        ),
        false,
    );
    assert.equal(
        await hasCurrentPushSubscription(
            worker({ expirationTime: null }),
            boundHash,
        ),
        true,
    );
    assert.equal(
        await hasCurrentPushSubscription(
            worker({ expirationTime: Date.now() + 60_000 }),
            boundHash,
        ),
        true,
    );
});

const worker = await readFile(
    new URL('../public/sw.js', import.meta.url),
    'utf8',
);
const origin = 'https://farmwell.test';

function startWorker() {
    const handlers = new Map();
    const notices = [];
    const windows = [];
    let skippedWaiting = 0;
    const offline = { status: 200 };
    const self = {
        location: { origin },
        addEventListener: (name, handler) => handlers.set(name, handler),
        skipWaiting: () => {
            skippedWaiting++;

            return Promise.resolve();
        },
        registration: {
            showNotification: async (title, options) =>
                notices.push({ title, ...options }),
        },
        clients: { openWindow: async (url) => windows.push(url) },
    };
    vm.runInNewContext(worker, {
        self,
        URL,
        fetch: async () => {
            throw new Error('offline');
        },
        caches: {
            match: async (path) => (path === '/offline.html' ? offline : null),
        },
    });

    async function fire(name, event) {
        let pending;
        const handle = (promise) => {
            pending = promise;
        };
        handlers.get(name)({
            ...event,
            waitUntil: handle,
            respondWith: handle,
        });

        return pending;
    }

    return { fire, handlers, notices, windows, offline, getSkippedWaiting: () => skippedWaiting };
}

test('device notifications open the authenticated Farmwell notification link', async () => {
    const { fire, notices, windows } = startWorker();
    const path = '/farm-one/notifications/17/open';
    await fire('push', {
        data: {
            json: () => ({
                url: path,
                title: 'Review a funding request',
                body: 'An approval needs your review.',
            }),
        },
    });
    assert.equal(notices[0].title, 'Review a funding request');
    assert.equal(notices[0].tag, origin + path);
    assert.equal(notices[0].body, 'An approval needs your review.');
    let closed = false;
    await fire('notificationclick', {
        notification: {
            data: notices[0].data,
            close() {
                closed = true;
            },
        },
    });
    assert.equal(closed, true);
    assert.deepEqual(windows, [origin + path]);
});

test('malformed push payloads and unrelated or external links cannot navigate the device', async () => {
    const { fire, notices, windows } = startWorker();
    await fire('push', {
        data: {
            json() {
                throw new SyntaxError();
            },
        },
    });
    assert.equal(notices[0].data.url, null);

    for (const url of [
        'https://elsewhere.example/f/notifications/1/open',
        '/settings/profile',
        '/f/notifications/1/open?next=/elsewhere',
    ]) {
        await fire('notificationclick', {
            notification: { data: { url }, close() {} },
        });
    }

    assert.equal(windows.length, 0);
});

test('an offline navigation from a notification still reaches the cached offline screen', async () => {
    const { fire, offline } = startWorker();
    const response = await fire('fetch', {
        request: {
            url: origin + '/farm-one/notifications/17/open',
            method: 'GET',
            mode: 'navigate',
        },
    });
    assert.equal(response, offline);
});

test('service worker waits for SKIP_WAITING message before activating updates', async () => {
    const { handlers, getSkippedWaiting } = startWorker();

    handlers.get('message')({ data: { type: 'OTHER' } });
    assert.equal(getSkippedWaiting(), 0);

    handlers.get('message')({ data: { type: 'SKIP_WAITING' } });
    assert.equal(getSkippedWaiting(), 1);
});
