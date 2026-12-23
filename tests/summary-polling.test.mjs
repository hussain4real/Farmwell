import assert from 'node:assert/strict';
import test from 'node:test';
import { router } from '@inertiajs/react';
import React from 'react';
import { useQueuedPolling } from '../resources/js/hooks/useQueuedPolling.ts';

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
    const refs = [];
    const memos = [];
    const effects = [];
    let cleanups = [];

    return {
        render(...args) {
            let stateIndex = 0;
            let refIndex = 0;
            let memoIndex = 0;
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
                        states[idx] =
                            typeof next === 'function'
                                ? next(states[idx])
                                : next;
                    };

                    return [states[idx], setState];
                },
                useRef(initial) {
                    const idx = refIndex++;

                    if (!(idx in refs)) {
                        refs[idx] = { current: initial };
                    }

                    return refs[idx];
                },
                useMemo(factory, deps) {
                    const idx = memoIndex++;
                    const previous = memos[idx];

                    if (!previous || !depsEqual(previous.deps, deps)) {
                        memos[idx] = { value: factory(), deps };
                    }

                    return memos[idx].value;
                },
                useCallback(fn) {
                    return fn;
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

            try {
                hookFn(...args);
            } finally {
                internals.H = prevDispatcher;
            }

            for (const effect of pendingEffects) {
                cleanups[effect.idx]?.();
                const cleanup = effect.create();
                cleanups[effect.idx] =
                    typeof cleanup === 'function' ? cleanup : undefined;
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

for (const prop of ['summaries', 'exports', 'statements']) {
    test(
        prop + ' polling runs only while work is queued and is cleaned up',
        () => {
            const events = [];
            const originalPoll = router.poll;
            const start = () => events.push('start');
            const stop = () => events.push('stop');
            const destroy = () => events.push('destroy');
            router.poll = (interval, requestOptions, options) => {
                assert.equal(interval, 5000);
                assert.deepEqual(requestOptions.only, [prop]);
                assert.equal(options.autoStart, false);
                assert.equal(options.mode, 'rest');

                return { start, stop, destroy };
            };

            try {
                const mounted = mountHook((hasQueued) =>
                    useQueuedPolling(prop, hasQueued),
                );
                mounted.render(false);
                assert.deepEqual(events, ['stop']);

                mounted.render(true);
                assert.deepEqual(events, ['stop', 'start']);

                mounted.render(false);
                assert.deepEqual(events, ['stop', 'start', 'stop']);

                mounted.unmount();
                assert.deepEqual(events, ['stop', 'start', 'stop', 'destroy']);
            } finally {
                router.poll = originalPoll;
            }
        },
    );
}
