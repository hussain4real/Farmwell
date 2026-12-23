import assert from 'node:assert/strict';
import test from 'node:test';
import React from 'react';
import { useSummaryReviewText } from '../resources/js/hooks/useSummaryReviewText.ts';

function depsEqual(prev, next) {
    if (!prev || !next || prev.length !== next.length) {
        return false;
    }

    return prev.every((item, index) => Object.is(item, next[index]));
}

function createHookRunner(hookFn) {
    const internals =
        React.__CLIENT_INTERNALS_DO_NOT_USE_OR_WARN_USERS_THEY_CANNOT_UPGRADE;
    const states = [];
    const memos = [];

    return function render(...args) {
        let stateIndex = 0;
        let memoIndex = 0;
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
                        typeof next === 'function' ? next(states[idx]) : next;
                };

                return [states[idx], setState];
            },
            useMemo(factory, deps) {
                const idx = memoIndex++;
                const previous = memos[idx];

                if (!previous || !depsEqual(previous.deps, deps)) {
                    memos[idx] = { value: factory(), deps };
                }

                return memos[idx].value;
            },
            useCallback(fn, deps) {
                const idx = memoIndex++;
                const previous = memos[idx];

                if (!previous || !depsEqual(previous.deps, deps)) {
                    memos[idx] = { value: fn, deps };
                }

                return memos[idx].value;
            },
        };

        try {
            return hookFn(...args);
        } finally {
            internals.H = prevDispatcher;
        }
    };
}

test('polling preserves review edits and initializes newly generated drafts', () => {
    const render = createHookRunner((summaries) =>
        useSummaryReviewText(summaries),
    );
    let result = render([
        {
            id: 1,
            status: 'draft',
            final_text: null,
            generated_text: 'Original draft',
        },
        { id: 2, status: 'queued', final_text: null, generated_text: null },
    ]);

    assert.equal(result.texts[1], 'Original draft');
    assert.equal(result.texts[2], undefined);

    result.setText(1, 'Reviewer edit');
    result = render([
        {
            id: 1,
            status: 'draft',
            final_text: null,
            generated_text: 'Original draft',
        },
        {
            id: 2,
            status: 'draft',
            final_text: null,
            generated_text: 'New draft',
        },
    ]);

    assert.equal(result.texts[1], 'Reviewer edit');
    assert.equal(result.texts[2], 'New draft');
});
