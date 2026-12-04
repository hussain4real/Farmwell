import assert from 'node:assert/strict';
import test from 'node:test';
import {
    broadcastNotificationSync,
    formatBadgeTitle,
    subscribeNotificationSync,
    syncBrowserBadge,
} from '../resources/js/lib/notificationSync.ts';
import {
    invokeToastAction,
    isSafeSameOriginUrl,
} from '../resources/js/lib/toastPayload.ts';

test('toast action validator permits only same-origin http(s) destinations', () => {
    const origin = 'https://app.farmwell.app';

    assert.equal(isSafeSameOriginUrl('/farm-one/tasks?task=5', origin), true);
    assert.equal(
        isSafeSameOriginUrl('https://app.farmwell.app/farm-one/tasks', origin),
        true,
    );
    assert.equal(isSafeSameOriginUrl('', origin), false);
    assert.equal(isSafeSameOriginUrl('//evil.example/steal', origin), false);
    assert.equal(
        isSafeSameOriginUrl('https://evil.example/steal', origin),
        false,
    );
    assert.equal(isSafeSameOriginUrl('javascript:alert(1)', origin), false);
});

test('toast action dispatcher prefers callback override and otherwise visits safe URLs', () => {
    const visits = [];
    const visit = (url, options) => visits.push({ url, options });

    let callbackRan = false;
    assert.equal(
        invokeToastAction(
            { label: 'Undo', url: 'https://evil.example' },
            visit,
            () => {
                callbackRan = true;
            },
            'https://app.farmwell.app',
        ),
        true,
    );
    assert.equal(callbackRan, true);
    assert.equal(visits.length, 0);

    assert.equal(
        invokeToastAction(
            { label: 'External', url: 'https://evil.example/phish' },
            visit,
            undefined,
            'https://app.farmwell.app',
        ),
        false,
    );
    assert.equal(visits.length, 0);

    assert.equal(
        invokeToastAction(
            {
                label: 'Undo',
                url: '/farm-one/notifications/3/unarchive',
                method: 'post',
            },
            visit,
            undefined,
            'https://app.farmwell.app',
        ),
        true,
    );
    assert.deepEqual(visits, [
        {
            url: '/farm-one/notifications/3/unarchive',
            options: {
                method: 'post',
                data: undefined,
                preserveScroll: true,
            },
        },
    ]);
});

test('notification badge formatting updates titles cleanly without duplicating counts', () => {
    assert.equal(formatBadgeTitle('Notifications - Farmwell', 0), 'Notifications - Farmwell');
    assert.equal(formatBadgeTitle('(3) Notifications - Farmwell', 0), 'Notifications - Farmwell');
    assert.equal(formatBadgeTitle('Notifications - Farmwell', 4), '(4) Notifications - Farmwell');
    assert.equal(formatBadgeTitle('(4) Notifications - Farmwell', 125), '(99+) Notifications - Farmwell');
});

test('browser badge and cross-tab sync safely interact with global browser APIs', () => {
    const originalDoc = globalThis.document;
    const originalNav = globalThis.navigator;
    const originalChannel = globalThis.BroadcastChannel;
    const originalStorage = globalThis.localStorage;
    const originalWin = globalThis.window;

    const badgeCalls = [];
    const posted = [];
    const storageValues = new Map();
    const listeners = new Map();

    globalThis.document = { title: 'Notifications - Farmwell' };
    Object.defineProperty(globalThis, 'navigator', {
        configurable: true,
        value: {
            setAppBadge: async (n) => badgeCalls.push(['set', n]),
            clearAppBadge: async () => badgeCalls.push(['clear']),
        },
    });
    globalThis.BroadcastChannel = class {
        postMessage(payload) {
            posted.push(payload);
        }
        addEventListener(name, fn) {
            listeners.set(name, fn);
        }
        close() {}
    };
    globalThis.localStorage = {
        setItem: (k, v) => storageValues.set(k, v),
    };
    globalThis.window = {
        addEventListener: (name, fn) => listeners.set('win:' + name, fn),
        removeEventListener: (name) => listeners.delete('win:' + name),
    };

    try {
        syncBrowserBadge(5);
        assert.equal(globalThis.document.title, '(5) Notifications - Farmwell');
        syncBrowserBadge(0);
        assert.equal(globalThis.document.title, 'Notifications - Farmwell');
        assert.deepEqual(badgeCalls, [['set', 5], ['clear']]);

        const received = [];
        const stop = subscribeNotificationSync((payload) => received.push(payload));
        broadcastNotificationSync({ team: 'farm-one', unreadCount: 2 });
        assert.deepEqual(posted, [{ team: 'farm-one', unreadCount: 2 }]);

        listeners.get('message')?.({ data: { team: 'farm-one', unreadCount: 2 } });
        listeners.get('win:storage')?.({
            key: 'farmwell:notifications-sync',
            newValue: JSON.stringify({ team: 'farm-one', unreadCount: 1 }),
        });
        assert.deepEqual(received, [
            { team: 'farm-one', unreadCount: 2 },
            { team: 'farm-one', unreadCount: 1 },
        ]);
        stop();
    } finally {
        globalThis.document = originalDoc;
        Object.defineProperty(globalThis, 'navigator', {
            configurable: true,
            value: originalNav,
        });
        globalThis.BroadcastChannel = originalChannel;
        globalThis.localStorage = originalStorage;
        globalThis.window = originalWin;
    }
});
