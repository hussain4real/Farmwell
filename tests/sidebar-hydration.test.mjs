import assert from 'node:assert/strict';
import test from 'node:test';
import React, { createElement } from 'react';
import { renderToString } from 'react-dom/server';

// Supply a mobile media query before mounting, as a browser would.
let mediaListener;
const media = {
    matches: true,
    addEventListener(_event, listener) {
        mediaListener = listener;
    },
    removeEventListener() {},
};
globalThis.window = {
    matchMedia: (query) => {
        assert.equal(query, '(max-width: 767px)');

        return media;
    },
};

const { useHydratedMediaQuery } =
    await import('../resources/js/hooks/useHydratedMediaQuery.ts');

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
    const effects = [];
    let cleanups = [];
    let dirty = false;
    const renders = [];

    function render() {
        dirty = false;
        let stateIndex = 0;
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
                render();
            }
        },
        unmount() {
            for (const cleanup of cleanups) {
                cleanup?.();
            }

            cleanups = [];
        },
    };
}

function Sidebar() {
    const isMobile = useHydratedMediaQuery('(max-width: 767px)');

    return createElement('div', null, isMobile ? 'mobile' : 'desktop');
}

test('sidebar uses the server layout for hydration and follows viewport changes after mount', () => {
    assert.match(renderToString(createElement(Sidebar)), />desktop<\/div>/);

    const mounted = mountHook(() => useHydratedMediaQuery('(max-width: 767px)'));
    const initial = mounted.render();

    assert.equal(initial, true);
    assert.deepEqual(mounted.renders, [false, true]);

    media.matches = false;
    mediaListener({ matches: false });
    mounted.flush();
    assert.deepEqual(mounted.renders, [false, true, false]);

    mounted.unmount();
});
