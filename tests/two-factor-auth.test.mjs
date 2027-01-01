import assert from 'node:assert/strict';
import test from 'node:test';
import React from 'react';

const { useTwoFactorAuth } =
    await import('../resources/js/hooks/useTwoFactorAuth.ts');

function depsEqual(prev, next) {
    if (!prev || !next || prev.length !== next.length) {
        return false;
    }

    return prev.every((item, index) => Object.is(item, next[index]));
}

function mountHook(hookFn) {
    const internals =
        React.__CLIENT_INTERNALS_DO_NOT_USE_OR_WARN_USERS_THEY_CANNOT_UPGRADE;
    const states = [];
    const callbacks = [];
    const effects = [];
    let cleanups = [];
    let dirty = false;
    const renders = [];

    function render() {
        dirty = false;
        let stateIndex = 0;
        let callbackIndex = 0;
        let effectIndex = 0;
        const pendingEffects = [];
        const prevDispatcher = internals.H;
        internals.H = {
            useState(initial) {
                const idx = stateIndex++;

                if (!(idx in states)) {
                    states[idx] =
                        typeof initial === 'function' ? initial() : initial;
                }

                const setState = (next) => {
                    const value =
                        typeof next === 'function' ? next(states[idx]) : next;

                    if (!Object.is(value, states[idx])) {
                        states[idx] = value;
                        dirty = true;
                    }
                };

                return [states[idx], setState];
            },
            useCallback(fn, deps) {
                const idx = callbackIndex++;
                const previous = callbacks[idx];

                if (!previous || !depsEqual(previous.deps, deps)) {
                    callbacks[idx] = { fn, deps };
                }

                return callbacks[idx].fn;
            },
            useEffect(create, deps) {
                const idx = effectIndex++;
                const previous = effects[idx];

                if (!previous || !depsEqual(previous.deps, deps)) {
                    effects[idx] = { create, deps };
                    pendingEffects.push({ idx, create });
                }
            },
        };
        let value;

        try {
            value = hookFn();
            renders.push(value);
        } finally {
            internals.H = prevDispatcher;
        }

        for (const effect of pendingEffects) {
            cleanups[effect.idx]?.();
            const cleanup = effect.create();
            cleanups[effect.idx] =
                typeof cleanup === 'function' ? cleanup : undefined;
        }

        if (dirty) {
            return render();
        }

        return value;
    }

    return {
        renders,
        render,
        flush() {
            if (dirty) {
                return render();
            }

            return renders.at(-1);
        },
        unmount() {
            for (const cleanup of cleanups) {
                cleanup?.();
            }

            cleanups = [];
        },
    };
}

test('useTwoFactorAuth fetches QR and secret key once and keeps callback identities stable', async () => {
    const calls = [];
    const originalFetch = globalThis.fetch;
    globalThis.fetch = async (url, options) => {
        calls.push({ url, options });

        if (url === '/user/two-factor-qr-code') {
            return {
                ok: true,
                json: async () => ({ svg: '<svg></svg>', url: 'otpauth://...' }),
            };
        }

        if (url === '/user/two-factor-secret-key') {
            return {
                ok: true,
                json: async () => ({ secretKey: 'BASE32SECRET' }),
            };
        }

        throw new Error(`Unexpected fetch URL: ${url}`);
    };

    try {
        const mounted = mountHook(() => useTwoFactorAuth());
        const initial = mounted.render();

        await initial.fetchSetupData();
        const after = mounted.flush();

        assert.equal(calls.length, 2);
        assert.deepEqual(
            calls.map((c) => c.url).sort(),
            ['/user/two-factor-qr-code', '/user/two-factor-secret-key'],
        );

        for (const call of calls) {
            assert.equal(call.options.credentials, 'same-origin');
            assert.equal(call.options.headers.Accept, 'application/json');
        }

        assert.equal(after.qrCodeSvg, '<svg></svg>');
        assert.equal(after.manualSetupKey, 'BASE32SECRET');
        assert.equal(after.hasSetupData, true);
        assert.deepEqual(after.errors, []);

        assert.equal(Object.is(initial.fetchSetupData, after.fetchSetupData), true);
        assert.equal(Object.is(initial.fetchQrCode, after.fetchQrCode), true);
        assert.equal(Object.is(initial.fetchSetupKey, after.fetchSetupKey), true);
        assert.equal(Object.is(initial.clearSetupData, after.clearSetupData), true);
        assert.equal(Object.is(initial.clearErrors, after.clearErrors), true);
        assert.equal(
            Object.is(initial.fetchRecoveryCodes, after.fetchRecoveryCodes),
            true,
        );

        mounted.unmount();
    } finally {
        globalThis.fetch = originalFetch;
    }
});

test('useTwoFactorAuth rejects non-string payloads without retrying', async () => {
    const calls = [];
    const originalFetch = globalThis.fetch;
    globalThis.fetch = async (url) => {
        calls.push(url);

        if (url === '/user/two-factor-qr-code') {
            return {
                ok: true,
                json: async () => ({ svg: 123 }),
            };
        }

        if (url === '/user/two-factor-secret-key') {
            return {
                ok: true,
                json: async () => ({ secretKey: null }),
            };
        }

        throw new Error(`Unexpected fetch URL: ${url}`);
    };

    try {
        const mounted = mountHook(() => useTwoFactorAuth());
        const initial = mounted.render();

        await initial.fetchSetupData();
        const after = mounted.flush();

        assert.equal(calls.length, 2);
        assert.equal(after.qrCodeSvg, null);
        assert.equal(after.manualSetupKey, null);
        assert.equal(after.hasSetupData, false);
        assert.equal(after.errors.length, 2);

        mounted.unmount();
    } finally {
        globalThis.fetch = originalFetch;
    }
});
