import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import test from 'node:test';
import vm from 'node:vm';
import { hasCurrentPushSubscription } from '../resources/js/lib/deviceNotifications.ts';

test('a previously bound device can re-enroll when its browser registration or subscription expires or disappears', async () => {
    const worker = (subscription) => ({
        getRegistration: async () => ({
            pushManager: { getSubscription: async () => subscription },
        }),
    });

    assert.equal(
        await hasCurrentPushSubscription({
            getRegistration: async () => undefined,
        }),
        false,
    );
    assert.equal(await hasCurrentPushSubscription(worker(null)), false);
    assert.equal(
        await hasCurrentPushSubscription(
            worker({ expirationTime: Date.now() - 1000 }),
        ),
        false,
    );
    assert.equal(
        await hasCurrentPushSubscription(worker({ expirationTime: null })),
        true,
    );
    assert.equal(
        await hasCurrentPushSubscription(
            worker({ expirationTime: Date.now() + 60_000 }),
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
