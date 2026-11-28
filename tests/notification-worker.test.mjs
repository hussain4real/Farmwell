import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { readFile } from 'node:fs/promises';
import test from 'node:test';
import vm from 'node:vm';
import {
    bindDevicePush,
    DeviceBindingError,
    devicePushErrorMessage,
    hasCurrentPushSubscription,
    readyPushManager,
} from '../resources/js/lib/deviceNotifications.ts';

const keyBytes = Uint8Array.of(4, ...Array(64).fill(255));
const publicKey = Buffer.from(keyBytes).toString('base64url');

function pushBrowser() {
    let current = null;
    let created = 0;

    return {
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
            getRegistration: async () => ({ active: {}, pushManager: manager }),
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
        /browser.*push service/i,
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
    const offline = { status: 200 };
    const self = {
        location: { origin },
        addEventListener: (name, handler) => handlers.set(name, handler),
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

    return { fire, notices, windows, offline };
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
