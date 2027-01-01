import assert from 'node:assert/strict';
import { after, test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { createInertiaApp } from '@inertiajs/react';
import react from '@vitejs/plugin-react';
import React, { createElement as h } from 'react';
import { renderToString } from 'react-dom/server';
import { createServer } from 'vite';

import { useAssistantApprovalDecisions } from '../resources/js/hooks/useAssistantApprovalDecisions.ts';
import { isInternalAppHref } from '../resources/js/lib/assistantMarkdown.ts';
import { routes } from '../resources/js/routes.ts';

function depsEqual(prev, next) {
    if (!prev || !next || prev.length !== next.length) {
        return false;
    }

    return prev.every((item, index) => Object.is(item, next[index]));
}

function createHookRunner(hookFn, options = {}) {
    const internals =
        React.__CLIENT_INTERNALS_DO_NOT_USE_OR_WARN_USERS_THEY_CANNOT_UPGRADE;
    const states = [];
    const refs = [];
    const memos = [];
    const effects = [];
    const effectSlots = [];
    const pendingEffects = [];

    return {
        effects,
        flushEffects() {
            while (pendingEffects.length > 0) {
                const { idx, create } = pendingEffects.shift();
                const slot = effectSlots[idx];

                if (typeof slot.cleanup === 'function') {
                    slot.cleanup();
                    slot.cleanup = undefined;
                }

                const cleanup = create();

                if (typeof cleanup === 'function') {
                    slot.cleanup = cleanup;
                }
            }
        },
        unmount() {
            pendingEffects.length = 0;

            for (const slot of effectSlots) {
                if (typeof slot?.cleanup === 'function') {
                    slot.cleanup();
                    slot.cleanup = undefined;
                }
            }
        },
        render(...args) {
            let stateIndex = 0;
            let refIndex = 0;
            let memoIndex = 0;
            let effectIndex = 0;
            const prevDispatcher = internals.H;
            const stateChanges = options.onStateChange;

            internals.H = {
                use() {
                    return options.pageValue;
                },
                useContext() {
                    return options.pageValue;
                },
                useState(initial) {
                    const idx = stateIndex++;

                    if (!(idx in states)) {
                        states[idx] =
                            typeof initial === 'function' ? initial() : initial;
                    }

                    const setState = (next) => {
                        const resolved =
                            typeof next === 'function'
                                ? next(states[idx])
                                : next;
                        states[idx] = resolved;
                        stateChanges?.(idx, resolved);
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
                useCallback(fn, deps) {
                    const idx = memoIndex++;
                    const previous = memos[idx];

                    if (!previous || !depsEqual(previous.deps, deps)) {
                        memos[idx] = { value: fn, deps };
                    }

                    return memos[idx].value;
                },
                useEffect(create, deps) {
                    if (options.trackEffectDeps) {
                        const idx = effectIndex++;
                        const previous = effectSlots[idx];

                        if (
                            !previous ||
                            !deps ||
                            !depsEqual(previous.deps, deps)
                        ) {
                            effectSlots[idx] = {
                                deps,
                                cleanup: previous?.cleanup,
                            };
                            pendingEffects.push({ idx, create });
                        }

                        return;
                    }

                    if (options.collectEffects) {
                        effects.push(create);
                    }
                },
                useSyncExternalStore(_subscribe, getSnapshot) {
                    return getSnapshot();
                },
            };

            try {
                return hookFn(...args);
            } finally {
                internals.H = prevDispatcher;
            }
        },
    };
}

const server = await createServer({
    configFile: false,
    logLevel: 'error',
    plugins: [react()],
    resolve: {
        alias: {
            '@': fileURLToPath(new URL('../resources/js', import.meta.url)),
        },
    },
    server: { middlewareMode: true, hmr: false, ws: false },
    optimizeDeps: { noDiscovery: true, include: [] },
    appType: 'custom',
});

after(async () => {
    await server.close();
});

const {
    MAX_ASSISTANT_CONVERSATION_TITLE_LENGTH,
    MAX_ASSISTANT_MESSAGE_LENGTH,
    assistantDraftAuthScope,
    buildConversationPageUrl,
    clearAssistantAttachmentsHandoff,
    clearAssistantDrafts,
    consumeAssistantAttachmentsHandoff,
    consumeAssistantNavigationHandoff,
    countMessageChars,
    filterConversationsByQuery,
    formatMessageDayDivider,
    formatMessageTime,
    groupConversationsByDate,
    isDateField,
    isImeComposingKeyEvent,
    isNumericField,
    isViewportNearBottom,
    mapVoiceDictationError,
    mergeDictationTranscript,
    messageDayKey,
    neutralizeSpreadsheetCell,
    normalizeConversationTitle,
    readAssistantDraft,
    serializeMarkdownTableToCsv,
    serializeMarkdownTableToTsv,
    stashAssistantAttachmentsHandoff,
    stashAssistantNavigationHandoff,
    stripInlineMarkdownForExport,
    summarizeToolCalls,
    validateApprovalEditField,
    writeAssistantDraft,
} = await server.ssrLoadModule('/resources/js/lib/assistantUi.ts');

test('assistantUi pure helpers compute character counts, scroll proximity, URL sync, tool summaries, and edit validation', () => {
    assert.equal(countMessageChars('hello'), 5);
    assert.equal(countMessageChars('₦1,500'), 6);
    assert.equal(countMessageChars('🌾'), 1);
    assert.equal(MAX_ASSISTANT_MESSAGE_LENGTH, 2000);

    assert.equal(
        isViewportNearBottom({
            scrollHeight: 1000,
            scrollTop: 520,
            clientHeight: 400,
        }),
        true,
    );
    assert.equal(
        isViewportNearBottom({
            scrollHeight: 1000,
            scrollTop: 519,
            clientHeight: 400,
        }),
        false,
    );

    assert.equal(
        buildConversationPageUrl(
            'https://farmwell.test/acme/assistant?tab=all#top',
            'acme',
            'conv-123',
        ),
        '/acme/assistant?tab=all&conversation_id=conv-123#top',
    );
    assert.equal(
        buildConversationPageUrl(
            'https://farmwell.test/acme/assistant?tab=all&conversation_id=conv-123#top',
            'acme',
            null,
        ),
        '/acme/assistant?tab=all#top',
    );

    const runningSummary = summarizeToolCalls(
        [
            {
                id: '1',
                name: 'QueryWorkspaceTool',
                successful: true,
                denied: false,
                answered: true,
            },
            {
                id: '2',
                name: 'ListPendingApprovalsTool',
                successful: true,
                denied: false,
                answered: false,
            },
        ],
        true,
    );
    assert.equal(runningSummary.runningCall?.id, '2');
    assert.equal(runningSummary.shouldCollapse, false);

    const collapsedSummary = summarizeToolCalls(
        [
            {
                id: '1',
                name: 'QueryWorkspaceTool',
                successful: true,
                denied: false,
                answered: true,
            },
            {
                id: '2',
                name: 'ListPendingApprovalsTool',
                successful: false,
                denied: false,
                answered: true,
            },
        ],
        false,
    );
    assert.equal(collapsedSummary.shouldCollapse, true);
    assert.equal(collapsedSummary.allSucceeded, false);
    assert.equal(collapsedSummary.failedCount, 1);

    assert.equal(isDateField('expense_date', '2026-12-24'), true);
    assert.equal(isDateField('title', '2026-12-24'), true);
    assert.equal(isDateField('description', 'Feed order'), false);
    assert.equal(isNumericField('amount', '5000'), true);
    assert.equal(isNumericField('qty', 10), true);
    assert.equal(isNumericField('notes', 'ok'), false);

    assert.equal(
        validateApprovalEditField(
            {
                path: 'amount',
                label: 'amount',
                value: '5000',
                reference: false,
            },
            '1,250.50',
            false,
        ),
        undefined,
    );
    assert.match(
        validateApprovalEditField(
            { path: 'amount', label: 'amount', value: 5000, reference: false },
            'abc',
            false,
        ) ?? '',
        /valid number/,
    );
    assert.match(
        validateApprovalEditField(
            {
                path: 'meta',
                label: 'meta',
                value: { a: 1 },
                reference: false,
            },
            '{bad json',
            false,
        ) ?? '',
        /valid JSON/,
    );
    assert.match(
        validateApprovalEditField(
            {
                path: 'expense_date',
                label: 'expense date',
                value: '2026-12-24',
                reference: false,
            },
            '2026-02-31',
            false,
        ) ?? '',
        /valid calendar date/,
    );
    assert.equal(
        validateApprovalEditField(
            { path: 'amount', label: 'amount', value: null, reference: false },
            '',
            false,
        ),
        undefined,
    );
    assert.equal(
        validateApprovalEditField(
            { path: 'amount', label: 'amount', value: '', reference: false },
            '',
            false,
        ),
        undefined,
    );
    assert.equal(
        validateApprovalEditField(
            {
                path: 'amount',
                label: 'amount',
                value: '5000',
                reference: false,
            },
            '',
            false,
        ),
        undefined,
    );
    assert.equal(
        validateApprovalEditField(
            {
                path: 'approved_amount',
                label: 'approved amount',
                value: '',
                reference: false,
            },
            '',
            false,
        ),
        undefined,
    );
    assert.match(
        validateApprovalEditField(
            { path: 'amount', label: 'amount', value: null, reference: false },
            'abc',
            false,
        ) ?? '',
        /valid number/,
    );
    assert.match(
        validateApprovalEditField(
            {
                path: 'mortality_count',
                label: 'mortality count',
                value: 2,
                reference: false,
            },
            '',
            false,
        ) ?? '',
        /valid number/,
    );
});

test('useAssistantApprovalDecisions clear removes stale choice and approveAll fills remaining undecided cards', () => {
    const first = {
        id: 'call_1',
        tool: 'RecordExpenseTool',
        arguments: { amount: '100' },
    };
    const second = {
        id: 'call_2',
        tool: 'RecordExpenseTool',
        arguments: { amount: '200' },
    };
    const third = {
        id: 'call_3',
        tool: 'RecordExpenseTool',
        arguments: { amount: '300' },
    };
    const runner = createHookRunner((items) =>
        useAssistantApprovalDecisions(items),
    );
    const pending = [first, second, third];

    let state = runner.render(pending);
    assert.equal(
        state.select(first.id, { action: 'reject', reason: 'Wrong farm' }),
        null,
    );
    state = runner.render(pending);
    assert.equal(state.choices.size, 1);

    state.clear(first.id);
    state = runner.render(pending);
    assert.equal(state.choices.size, 0);

    assert.equal(
        state.select(second.id, {
            action: 'edit',
            arguments: { amount: '250' },
        }),
        null,
    );
    state = runner.render(pending);
    // Selecting third MUST NOT submit cleared first card.
    assert.equal(state.select(third.id, { action: 'approve' }), null);
    state = runner.render(pending);
    assert.equal(state.choices.has(first.id), false);

    // approveAll fills remaining undecided card(s) while preserving existing choices.
    assert.deepEqual(state.approveAll(), {
        call_2: { action: 'edit', arguments: { amount: '250' } },
        call_3: { action: 'approve' },
        call_1: { action: 'approve' },
    });
});

test('useFarmwellAssistant supports stopStreaming, retryLastPrompt, dismissError, and silent post-stream loadHistory', async () => {
    const { useFarmwellAssistant } = await server.ssrLoadModule(
        '/resources/js/hooks/useFarmwellAssistant.ts',
    );
    const pageValue = {
        props: {
            auth: { user: { id: 1, name: 'Test Owner' } },
            currentTeam: { id: 1, name: 'Test Farm', slug: 'test-farm' },
            currentTeamFeatures: { plan: { allowsAssistant: true } },
            platformAccess: null,
            platformImpersonation: null,
        },
    };
    const loadingHistoryValues = [];
    const runner = createHookRunner(() => useFarmwellAssistant(), {
        pageValue,
        collectEffects: true,
        onStateChange(idx, val) {
            // State index 0 is loadingHistory inside useFarmwellAssistant.
            if (idx === 0) {
                loadingHistoryValues.push(val);
            }
        },
    });

    const origFetch = globalThis.fetch;
    const origDocument = globalThis.document;
    globalThis.document = { cookie: '' };
    let mode = 'abort';
    let messagePosts = 0;

    globalThis.fetch = async (input, init) => {
        const url = String(input);

        if (url === '/test-farm/assistant/messages') {
            messagePosts += 1;

            if (mode === 'abort') {
                return await new Promise((_, reject) => {
                    init.signal?.addEventListener('abort', () => {
                        const err = new Error('Aborted');
                        err.name = 'AbortError';
                        reject(err);
                    });
                });
            }

            if (mode === 'fail') {
                return new Response(
                    JSON.stringify({ message: 'Temporary upstream outage.' }),
                    {
                        status: 503,
                        headers: { 'Content-Type': 'application/json' },
                    },
                );
            }

            const encoder = new TextEncoder();
            const stream = new globalThis.ReadableStream({
                start(controller) {
                    controller.enqueue(
                        encoder.encode(
                            'data: {"type":"conversation","conversation_id":"conv-2"}\n\n',
                        ),
                    );
                    controller.enqueue(
                        encoder.encode(
                            'data: {"type":"text_delta","delta":"Recovered."}\n\n',
                        ),
                    );
                    controller.enqueue(encoder.encode('data: [DONE]\n\n'));
                    controller.close();
                },
            });

            return new Response(stream, {
                status: 200,
                headers: { 'Content-Type': 'text/event-stream' },
            });
        }

        if (url === '/test-farm/assistant?conversation_id=conv-2') {
            return new Response(
                JSON.stringify({
                    conversations: [
                        { id: 'conv-2', title: 'Retry chat', updated_at: null },
                    ],
                    activeConversationId: 'conv-2',
                    messages: [
                        {
                            id: 'u1',
                            role: 'user',
                            content: 'Check status',
                            attachments: [],
                            tool_calls: [],
                        },
                        {
                            id: 'a1',
                            role: 'assistant',
                            content: 'Recovered.',
                            attachments: [],
                            tool_calls: [],
                        },
                    ],
                    pendingApprovals: [],
                    followUpSuggestions: [],
                    starterPrompts: [],
                }),
                {
                    status: 200,
                    headers: { 'Content-Type': 'application/json' },
                },
            );
        }

        if (url === '/test-farm/assistant/conversations/conv-2/suggestions') {
            return new Response(JSON.stringify({ suggestions: [] }), {
                status: 200,
                headers: { 'Content-Type': 'application/json' },
            });
        }

        throw new Error(`Unexpected URL: ${url}`);
    };

    try {
        // 1. Abort an in-flight stream -> no error banner and no retry button.
        let hook = runner.render();

        for (const fn of runner.effects) {
            fn();
        }

        const inflight = hook.sendPrompt('Long query');
        await new Promise((resolve) => setTimeout(resolve, 10));
        hook = runner.render();
        hook.stopStreaming();
        await inflight;

        hook = runner.render();
        assert.equal(hook.errorMessage, null);
        assert.equal(hook.canRetry, false);
        assert.equal(hook.streaming, false);

        // 2. Transient HTTP failure -> canRetry = true, dismissError clears both.
        mode = 'fail';
        await hook.sendPrompt('Check status');
        hook = runner.render();
        assert.equal(hook.errorMessage, 'Temporary upstream outage.');
        assert.equal(hook.canRetry, true);

        hook.dismissError();
        hook = runner.render();
        assert.equal(hook.errorMessage, null);
        assert.equal(hook.canRetry, false);

        // 3. Failure followed by retryLastPrompt succeeds with silent post-stream loadHistory.
        await hook.sendPrompt('Check status');
        hook = runner.render();
        assert.equal(hook.canRetry, true);

        loadingHistoryValues.length = 0;
        mode = 'succeed';
        const postsBeforeRetry = messagePosts;
        await hook.retryLastPrompt();
        hook = runner.render();
        assert.equal(messagePosts, postsBeforeRetry + 1);
        assert.equal(hook.errorMessage, null);
        assert.equal(hook.canRetry, false);
        assert.equal(hook.activeConversationId, 'conv-2');
        assert.equal(
            loadingHistoryValues.includes(true),
            false,
            `Expected silent post-stream loadHistory, got transitions: ${JSON.stringify(loadingHistoryValues)}`,
        );
    } finally {
        globalThis.fetch = origFetch;
        globalThis.document = origDocument;
    }
});

test('AssistantComposer, AssistantMessageList, and AssistantApprovalCard render Batch 1 polish controls', async () => {
    const { AssistantComposer } = await server.ssrLoadModule(
        '/resources/js/components/assistant/AssistantComposer.tsx',
    );
    const { AssistantMessageList } = await server.ssrLoadModule(
        '/resources/js/components/assistant/AssistantMessageList.tsx',
    );
    const { AssistantApprovalCard } = await server.ssrLoadModule(
        '/resources/js/components/assistant/AssistantApprovalCard.tsx',
    );

    const stopHtml = renderToString(
        h(AssistantComposer, {
            value: 'hello',
            onChange: () => {},
            pendingAttachments: [],
            pendingApprovalsCount: 0,
            streaming: true,
            canSend: false,
            onSubmit: () => {},
            onStop: () => {},
            onAddFiles: () => {},
            onRemoveAttachment: () => {},
        }),
    );
    assert.match(stopHtml, /data-testid="assistant-stop-button"/);
    assert.match(stopHtml, /Stop generating/);
    assert.match(stopHtml, /text-base/);

    const counterHtml = renderToString(
        h(AssistantComposer, {
            value: 'a'.repeat(1900),
            onChange: () => {},
            pendingAttachments: [],
            pendingApprovalsCount: 0,
            streaming: false,
            canSend: true,
            onSubmit: () => {},
            onAddFiles: () => {},
            onRemoveAttachment: () => {},
        }),
    );
    assert.match(counterHtml, /data-testid="assistant-char-counter"/);
    assert.match(counterHtml, /1,900/);
    assert.match(counterHtml, /2,000/);

    const overLimitHtml = renderToString(
        h(AssistantComposer, {
            value: 'a'.repeat(2005),
            onChange: () => {},
            pendingAttachments: [],
            pendingApprovalsCount: 0,
            streaming: false,
            canSend: false,
            onSubmit: () => {},
            onAddFiles: () => {},
            onRemoveAttachment: () => {},
        }),
    );
    assert.match(overLimitHtml, /exceeds the/);

    const listHtml = renderToString(
        h(AssistantMessageList, {
            messages: [
                {
                    id: 'a1',
                    role: 'assistant',
                    content: 'Summary complete.',
                    attachments: [],
                    tool_calls: [
                        {
                            id: 't1',
                            name: 'QueryWorkspaceTool',
                            successful: true,
                            denied: false,
                            answered: true,
                        },
                        {
                            id: 't2',
                            name: 'ListPendingApprovalsTool',
                            successful: true,
                            denied: false,
                            answered: true,
                        },
                    ],
                },
            ],
            pendingApprovals: [
                {
                    id: 'p1',
                    tool: 'RecordExpenseTool',
                    arguments: { amount: '100' },
                },
                {
                    id: 'p2',
                    tool: 'RecordExpenseTool',
                    arguments: { amount: '200' },
                },
            ],
            approvalChoices: new Map(),
            starterPrompts: [],
            followUpSuggestions: [],
            loadingHistory: false,
            loadingSuggestions: false,
            streaming: false,
            errorMessage: 'Request timed out.',
            canRetry: true,
            copiedMessageId: null,
            onSelectPrompt: () => {},
            onCopyMessage: () => {},
            onResolveApproval: () => {},
            onClearApproval: () => {},
            onApproveAll: () => {},
            onRetry: () => {},
            onDismissError: () => {},
            onSelectClarificationWorkspace: () => {},
            onSwitchWorkspace: () => {},
        }),
    );
    assert.match(listHtml, /role="log"/);
    assert.match(listHtml, /data-testid="assistant-tools-toggle"/);
    assert.match(listHtml, /Used 2 tools/);
    assert.match(listHtml, /data-testid="assistant-approve-all"/);
    assert.match(listHtml, /Approve all/);
    assert.match(listHtml, /data-testid="assistant-retry-button"/);
    assert.match(listHtml, /data-testid="assistant-dismiss-error"/);

    const declinedCardHtml = renderToString(
        h(AssistantApprovalCard, {
            approval: {
                id: 'call_1',
                tool: 'RecordExpenseTool',
                arguments: { amount: '5000', description: 'Fuel' },
            },
            selected: { action: 'reject', reason: 'Use Feed category instead' },
            onResolve: () => {},
            onClear: () => {},
        }),
    );
    assert.match(declinedCardHtml, /Use Feed category instead/);
    assert.match(declinedCardHtml, /Change choice/);
});

test('readAssistantDraft, writeAssistantDraft, and clearAssistantDrafts catch SecurityError from sessionStorage getter', () => {
    const origWindow = globalThis.window;
    const blockedWindow = {};
    Object.defineProperty(blockedWindow, 'sessionStorage', {
        get() {
            const err = new Error('Access denied');
            err.name = 'SecurityError';

            throw err;
        },
    });
    globalThis.window = blockedWindow;

    try {
        assert.equal(readAssistantDraft('test-farm', '1::'), '');
        assert.doesNotThrow(() =>
            writeAssistantDraft('test-farm', '1::', 'draft'),
        );
        assert.doesNotThrow(() => clearAssistantDrafts());
        assert.doesNotThrow(() => clearAssistantDrafts('1::'));
    } finally {
        globalThis.window = origWindow;
    }
});

test('assistant drafts are isolated by authenticated identity and pruned at auth boundaries', async () => {
    assert.equal(assistantDraftAuthScope(null), null);
    assert.equal(assistantDraftAuthScope({}), null);
    assert.equal(assistantDraftAuthScope({ userId: null }), null);
    assert.equal(assistantDraftAuthScope({ userId: undefined }), null);
    assert.equal(assistantDraftAuthScope({ userId: '   ' }), null);

    const userAScope = assistantDraftAuthScope({ userId: 1 });
    const userBScope = assistantDraftAuthScope({ userId: 2 });
    const impScope = assistantDraftAuthScope({
        userId: 1,
        impersonationId: 'imp-1',
    });
    const platformScope = assistantDraftAuthScope({
        userId: 1,
        platformAccessId: 'pa-1',
    });

    assert.equal(userAScope, '1::');
    assert.equal(userBScope, '2::');
    assert.equal(impScope, '1:imp-1:');
    assert.equal(platformScope, '1::pa-1');
    assert.notEqual(userAScope, userBScope);
    assert.notEqual(userAScope, impScope);
    assert.notEqual(userAScope, platformScope);

    const store = new Map();
    const mockSessionStorage = {
        get length() {
            return store.size;
        },
        key(index) {
            return Array.from(store.keys())[index] ?? null;
        },
        getItem(key) {
            return store.get(key) ?? null;
        },
        setItem(key, value) {
            store.set(key, String(value));
        },
        removeItem(key) {
            store.delete(key);
        },
    };

    const origWindow = globalThis.window;
    globalThis.window = { sessionStorage: mockSessionStorage };

    try {
        writeAssistantDraft('test-farm', userAScope, 'User A secret draft');
        writeAssistantDraft('test-farm', userBScope, 'User B draft');
        writeAssistantDraft('other-farm', userBScope, 'User B other draft');
        writeAssistantDraft('test-farm', impScope, 'Impersonated draft');
        writeAssistantDraft('test-farm', null, 'Should not persist');
        mockSessionStorage.setItem(
            'farmwell:assistant:draft:test-farm',
            'Legacy unscoped draft',
        );
        mockSessionStorage.setItem('unrelated:key', 'keep-me');

        assert.equal(
            readAssistantDraft('test-farm', userAScope),
            'User A secret draft',
        );
        assert.equal(
            readAssistantDraft('test-farm', userBScope),
            'User B draft',
        );
        assert.equal(
            readAssistantDraft('test-farm', impScope),
            'Impersonated draft',
        );
        assert.equal(readAssistantDraft('test-farm', null), '');
        assert.equal(store.has('unrelated:key'), true);

        clearAssistantDrafts(userBScope);
        assert.equal(readAssistantDraft('test-farm', userAScope), '');
        assert.equal(readAssistantDraft('test-farm', impScope), '');
        assert.equal(
            mockSessionStorage.getItem('farmwell:assistant:draft:test-farm'),
            null,
        );
        assert.equal(
            readAssistantDraft('test-farm', userBScope),
            'User B draft',
        );
        assert.equal(
            readAssistantDraft('other-farm', userBScope),
            'User B other draft',
        );
        assert.equal(mockSessionStorage.getItem('unrelated:key'), 'keep-me');

        clearAssistantDrafts();
        assert.equal(readAssistantDraft('test-farm', userBScope), '');
        assert.equal(readAssistantDraft('other-farm', userBScope), '');
        assert.equal(mockSessionStorage.getItem('unrelated:key'), 'keep-me');

        // Hook regression: User A writes a draft, then User B mounts on the same workspace in the same tab.
        const { useFarmwellAssistant } = await server.ssrLoadModule(
            '/resources/js/hooks/useFarmwellAssistant.ts',
        );
        const runnerA = createHookRunner(() => useFarmwellAssistant(), {
            pageValue: {
                props: {
                    auth: { user: { id: 1, name: 'User A' } },
                    currentTeam: {
                        id: 1,
                        name: 'Test Farm',
                        slug: 'test-farm',
                    },
                    currentTeamFeatures: { plan: { allowsAssistant: true } },
                    platformAccess: null,
                    platformImpersonation: null,
                },
            },
            collectEffects: true,
        });
        let hookA = runnerA.render();

        for (const fn of runnerA.effects) {
            fn();
        }

        hookA.setPromptInput('Private owner prompt');
        hookA = runnerA.render();
        assert.equal(hookA.promptInput, 'Private owner prompt');
        assert.equal(
            readAssistantDraft('test-farm', userAScope),
            'Private owner prompt',
        );

        const runnerB = createHookRunner(() => useFarmwellAssistant(), {
            pageValue: {
                props: {
                    auth: { user: { id: 2, name: 'User B' } },
                    currentTeam: {
                        id: 1,
                        name: 'Test Farm',
                        slug: 'test-farm',
                    },
                    currentTeamFeatures: { plan: { allowsAssistant: true } },
                    platformAccess: null,
                    platformImpersonation: null,
                },
            },
            collectEffects: true,
        });
        const hookB = runnerB.render();

        for (const fn of runnerB.effects) {
            fn();
        }

        assert.equal(hookB.promptInput, '');
        assert.equal(readAssistantDraft('test-farm', userAScope), '');
    } finally {
        globalThis.window = origWindow;
    }
});

test('useFarmwellAssistant handles pre-conversation abort, awaits mid-stream Turn-1 reconciliation, and invalidates stale history reads', async () => {
    const { useFarmwellAssistant } = await server.ssrLoadModule(
        '/resources/js/hooks/useFarmwellAssistant.ts',
    );
    const pageValue = {
        props: {
            auth: { user: { id: 1, name: 'Test Owner' } },
            currentTeam: { id: 1, name: 'Test Farm', slug: 'test-farm' },
            currentTeamFeatures: { plan: { allowsAssistant: true } },
            platformAccess: null,
            platformImpersonation: null,
        },
    };
    const runner = createHookRunner(() => useFarmwellAssistant(), {
        pageValue,
        collectEffects: true,
    });

    const origFetch = globalThis.fetch;
    const origDocument = globalThis.document;
    globalThis.document = { cookie: '' };

    let scenario = 'pre_conv_abort';
    let resolveStopHistory;
    let stopHistoryResolved = false;
    let resolveStaleHistory;
    const sentBodies = [];

    globalThis.fetch = async (input, init) => {
        const url = String(input);

        if (url === '/test-farm/assistant/messages') {
            if (init?.body) {
                sentBodies.push(JSON.parse(String(init.body)));
            }

            if (scenario === 'pre_conv_abort') {
                return await new Promise((_, reject) => {
                    init.signal?.addEventListener('abort', () => {
                        const err = new Error('Aborted');
                        err.name = 'AbortError';
                        reject(err);
                    });
                });
            }

            if (scenario === 'mid_stream_turn1_abort') {
                const encoder = new TextEncoder();
                const stream = new globalThis.ReadableStream({
                    start(controller) {
                        controller.enqueue(
                            encoder.encode(
                                'data: {"type":"conversation","conversation_id":"conv-new-1"}\n\n',
                            ),
                        );
                        controller.enqueue(
                            encoder.encode(
                                'data: {"type":"text_delta","delta":"Partial answer"}\n\n',
                            ),
                        );
                        init.signal?.addEventListener('abort', () => {
                            const err = new Error('Aborted');
                            err.name = 'AbortError';
                            controller.error(err);
                        });
                    },
                });

                return new Response(stream, {
                    status: 200,
                    headers: { 'Content-Type': 'text/event-stream' },
                });
            }

            const encoder = new TextEncoder();
            const stream = new globalThis.ReadableStream({
                start(controller) {
                    controller.enqueue(
                        encoder.encode(
                            'data: {"type":"conversation","conversation_id":"conv-new-1"}\n\n',
                        ),
                    );
                    controller.enqueue(
                        encoder.encode(
                            'data: {"type":"text_delta","delta":"Follow-up ok"}\n\n',
                        ),
                    );
                    controller.enqueue(encoder.encode('data: [DONE]\n\n'));
                    controller.close();
                },
            });

            return new Response(stream, {
                status: 200,
                headers: { 'Content-Type': 'text/event-stream' },
            });
        }

        if (url === '/test-farm/assistant?conversation_id=conv-new-1') {
            if (scenario === 'mid_stream_turn1_abort') {
                await new Promise((resolve) => {
                    resolveStopHistory = () => {
                        stopHistoryResolved = true;
                        resolve();
                    };
                });
            }

            if (scenario === 'stale_history_race') {
                return await new Promise((resolve) => {
                    resolveStaleHistory = () =>
                        resolve(
                            new Response(
                                JSON.stringify({
                                    conversations: [
                                        {
                                            id: 'conv-new-1',
                                            title: 'Stale',
                                            updated_at: null,
                                        },
                                    ],
                                    activeConversationId: 'conv-new-1',
                                    messages: [
                                        {
                                            id: 'stale-msg',
                                            role: 'assistant',
                                            content: 'STALE OVERWRITE',
                                            attachments: [],
                                            tool_calls: [],
                                        },
                                    ],
                                    pendingApprovals: [],
                                    followUpSuggestions: [],
                                    starterPrompts: [],
                                }),
                                {
                                    status: 200,
                                    headers: {
                                        'Content-Type': 'application/json',
                                    },
                                },
                            ),
                        );
                });
            }

            return new Response(
                JSON.stringify({
                    conversations: [
                        {
                            id: 'conv-new-1',
                            title: 'First turn',
                            updated_at: null,
                        },
                    ],
                    activeConversationId: 'conv-new-1',
                    messages: [
                        {
                            id: 'u-1',
                            role: 'user',
                            content: 'Hello',
                            attachments: [],
                            tool_calls: [],
                        },
                        {
                            id: 'a-1',
                            role: 'assistant',
                            content: 'Partial answer',
                            attachments: [],
                            tool_calls: [],
                        },
                    ],
                    pendingApprovals: [],
                    followUpSuggestions: [],
                    starterPrompts: [],
                }),
                {
                    status: 200,
                    headers: { 'Content-Type': 'application/json' },
                },
            );
        }

        if (
            url === '/test-farm/assistant/conversations/conv-new-1/suggestions'
        ) {
            return new Response(JSON.stringify({ suggestions: [] }), {
                status: 200,
                headers: { 'Content-Type': 'application/json' },
            });
        }

        throw new Error(`Unexpected URL: ${url}`);
    };

    try {
        let hook = runner.render();

        for (const fn of runner.effects) {
            fn();
        }

        // 1. Pre-conversation abort removes optimistic turn and restores typed prompt.
        hook.setPromptInput('Restore me');
        hook = runner.render();
        const preConvPromise = hook.sendPrompt();
        await new Promise((resolve) => setTimeout(resolve, 10));
        hook = runner.render();
        hook.stopStreaming();
        await preConvPromise;

        hook = runner.render();
        assert.equal(hook.messages.length, 0);
        assert.equal(hook.promptInput, 'Restore me');
        assert.equal(hook.errorMessage, null);
        assert.equal(hook.activeConversationId, null);

        // 2. Mid-stream Turn-1 abort keeps conv-new-1 and awaits reconciliation before streaming=false.
        scenario = 'mid_stream_turn1_abort';
        const turn1Promise = hook.sendPrompt('Hello');
        await new Promise((resolve) => setTimeout(resolve, 20));
        hook = runner.render();
        assert.equal(hook.activeConversationId, 'conv-new-1');

        hook.stopStreaming();
        await new Promise((resolve) => setTimeout(resolve, 20));
        hook = runner.render();
        assert.equal(
            hook.streaming,
            true,
            'streaming must stay true until stop reconciliation finishes',
        );
        assert.equal(stopHistoryResolved, false);

        resolveStopHistory();
        await turn1Promise;
        hook = runner.render();
        assert.equal(hook.streaming, false);
        assert.equal(hook.activeConversationId, 'conv-new-1');
        assert.equal(stopHistoryResolved, true);

        // 3. Earlier pending loadHistory must not overwrite a new turn's messages.
        scenario = 'stale_history_race';
        const staleLoadPromise = hook.loadHistory('conv-new-1', false, {
            silent: true,
            forceScroll: false,
        });
        await new Promise((resolve) => setTimeout(resolve, 10));
        scenario = 'follow_up_ok';
        const followUpPromise = hook.sendPrompt('Next question');
        await new Promise((resolve) => setTimeout(resolve, 15));
        resolveStaleHistory();
        await Promise.all([staleLoadPromise, followUpPromise]);

        hook = runner.render();
        assert.equal(
            sentBodies[sentBodies.length - 1].conversation_id,
            'conv-new-1',
        );
        assert.equal(
            hook.messages.some((m) => m.content === 'STALE OVERWRITE'),
            false,
        );
    } finally {
        globalThis.fetch = origFetch;
        globalThis.document = origDocument;
    }
});

test('useFarmwellAssistant restores image attachments and preview URLs on pre-conversation abort', async () => {
    const { useFarmwellAssistant } = await server.ssrLoadModule(
        '/resources/js/hooks/useFarmwellAssistant.ts',
    );
    const pageValue = {
        props: {
            auth: { user: { id: 1, name: 'Test Owner' } },
            currentTeam: { id: 1, name: 'Test Farm', slug: 'test-farm' },
            currentTeamFeatures: { plan: { allowsAssistant: true } },
            platformAccess: null,
            platformImpersonation: null,
        },
    };
    const runner = createHookRunner(() => useFarmwellAssistant(), {
        pageValue,
        collectEffects: true,
    });

    const origFetch = globalThis.fetch;
    const origDocument = globalThis.document;
    const origCreateObjectURL = globalThis.URL.createObjectURL;
    const origRevokeObjectURL = globalThis.URL.revokeObjectURL;
    const revokedUrls = [];
    let createdCount = 0;

    globalThis.document = { cookie: '' };
    globalThis.URL.createObjectURL = () =>
        `blob:test-preview-${++createdCount}`;
    globalThis.URL.revokeObjectURL = (url) => {
        revokedUrls.push(url);
    };

    let mode = 'abort';
    let resentAttachmentNames = [];

    globalThis.fetch = async (input, init) => {
        const url = String(input);

        if (url === '/test-farm/assistant/messages') {
            if (mode === 'abort') {
                return await new Promise((_, reject) => {
                    init.signal?.addEventListener('abort', () => {
                        const err = new Error('Aborted');
                        err.name = 'AbortError';
                        reject(err);
                    });
                });
            }

            if (init?.body instanceof globalThis.FormData) {
                resentAttachmentNames = init.body
                    .getAll('attachments[]')
                    .map((entry) => entry.name);
            }

            const encoder = new TextEncoder();
            const stream = new globalThis.ReadableStream({
                start(controller) {
                    controller.enqueue(
                        encoder.encode(
                            'data: {"type":"conversation","conversation_id":"conv-att-1"}\n\n',
                        ),
                    );
                    controller.enqueue(
                        encoder.encode(
                            'data: {"type":"text_delta","delta":"Receipt received."}\n\n',
                        ),
                    );
                    controller.enqueue(encoder.encode('data: [DONE]\n\n'));
                    controller.close();
                },
            });

            return new Response(stream, {
                status: 200,
                headers: { 'Content-Type': 'text/event-stream' },
            });
        }

        if (url === '/test-farm/assistant?conversation_id=conv-att-1') {
            return new Response(
                JSON.stringify({
                    conversations: [
                        {
                            id: 'conv-att-1',
                            title: 'Receipt upload',
                            updated_at: null,
                        },
                    ],
                    activeConversationId: 'conv-att-1',
                    messages: [],
                    pendingApprovals: [],
                    followUpSuggestions: [],
                    starterPrompts: [],
                }),
                {
                    status: 200,
                    headers: { 'Content-Type': 'application/json' },
                },
            );
        }

        if (
            url === '/test-farm/assistant/conversations/conv-att-1/suggestions'
        ) {
            return new Response(JSON.stringify({ suggestions: [] }), {
                status: 200,
                headers: { 'Content-Type': 'application/json' },
            });
        }

        throw new Error(`Unexpected URL: ${url}`);
    };

    try {
        let hook = runner.render();

        for (const fn of runner.effects) {
            fn();
        }

        const receipt = new globalThis.File(['img-bytes'], 'receipt.png', {
            type: 'image/png',
        });
        hook.addAttachments([receipt]);
        hook = runner.render();
        assert.equal(hook.pendingAttachments.length, 1);
        const originalPreviewUrl = hook.pendingAttachments[0].previewUrl;
        assert.equal(originalPreviewUrl, 'blob:test-preview-1');

        const sendPromise = hook.sendPrompt();
        await new Promise((resolve) => setTimeout(resolve, 10));
        hook = runner.render();
        hook.stopStreaming();
        await sendPromise;

        hook = runner.render();
        assert.equal(hook.messages.length, 0);
        assert.equal(hook.errorMessage, null);
        assert.equal(hook.pendingAttachments.length, 1);
        assert.equal(hook.pendingAttachments[0].file, receipt);
        assert.equal(hook.pendingAttachments[0].previewUrl, originalPreviewUrl);
        assert.equal(
            revokedUrls.includes(originalPreviewUrl),
            false,
            'restored preview URL must not be revoked',
        );

        // Resending submits the restored attachment and loadHistory does not revoke it prematurely.
        mode = 'succeed';
        await hook.sendPrompt();
        assert.deepEqual(resentAttachmentNames, ['receipt.png']);
        hook = runner.render();
        assert.equal(hook.activeConversationId, 'conv-att-1');
        assert.equal(hook.pendingAttachments.length, 0);
    } finally {
        globalThis.fetch = origFetch;
        globalThis.document = origDocument;
        globalThis.URL.createObjectURL = origCreateObjectURL;
        globalThis.URL.revokeObjectURL = origRevokeObjectURL;
    }
});

test('useFarmwellAssistant restores draft and attachments in resolved workspace when stopping after workspace_resolved before conversation', async () => {
    const { useFarmwellAssistant } = await server.ssrLoadModule(
        '/resources/js/hooks/useFarmwellAssistant.ts',
    );
    const store = new Map();
    const mockSessionStorage = {
        get length() {
            return store.size;
        },
        key(index) {
            return Array.from(store.keys())[index] ?? null;
        },
        getItem(key) {
            return store.get(key) ?? null;
        },
        setItem(key, value) {
            store.set(key, String(value));
        },
        removeItem(key) {
            store.delete(key);
        },
    };
    const origWindow = globalThis.window;
    const origFetch = globalThis.fetch;
    const origDocument = globalThis.document;
    const origCreateObjectURL = globalThis.URL.createObjectURL;
    const origRevokeObjectURL = globalThis.URL.revokeObjectURL;
    const revokedUrls = [];
    let createdCount = 0;

    globalThis.window = { sessionStorage: mockSessionStorage };
    globalThis.document = { cookie: '' };
    globalThis.URL.createObjectURL = () =>
        `blob:resolved-preview-${++createdCount}`;
    globalThis.URL.revokeObjectURL = (url) => {
        revokedUrls.push(url);
    };

    const pageValue = {
        props: {
            auth: { user: { id: 1, name: 'Test Owner' } },
            currentTeam: { id: 1, name: 'Test Farm', slug: 'test-farm' },
            currentTeamFeatures: { plan: { allowsAssistant: true } },
            platformAccess: null,
            platformImpersonation: null,
        },
    };
    const runner = createHookRunner(() => useFarmwellAssistant(), {
        pageValue,
        collectEffects: true,
    });

    globalThis.fetch = async (input, init) => {
        const url = String(input);

        if (url === '/test-farm/assistant/messages') {
            const encoder = new TextEncoder();
            const stream = new globalThis.ReadableStream({
                start(controller) {
                    controller.enqueue(
                        encoder.encode(
                            'data: {"type":"workspace_resolved","team":{"id":2,"name":"Second Farm","slug":"second-farm"},"previous_team_name":"Test Farm"}\n\n',
                        ),
                    );
                    init.signal?.addEventListener('abort', () => {
                        const err = new Error('Aborted');
                        err.name = 'AbortError';
                        controller.error(err);
                    });
                },
            });

            return new Response(stream, {
                status: 200,
                headers: { 'Content-Type': 'text/event-stream' },
            });
        }

        throw new Error(`Unexpected URL: ${url}`);
    };

    try {
        let hook = runner.render();

        for (const fn of runner.effects) {
            fn();
        }

        const promptText = 'Log feed expense for Second Farm';
        const receipt = new globalThis.File(['img-bytes'], 'receipt.png', {
            type: 'image/png',
        });

        hook.setPromptInput(promptText);
        hook.addAttachments([receipt]);
        hook = runner.render();
        assert.equal(hook.pendingAttachments.length, 1);
        const originalPreviewUrl = hook.pendingAttachments[0].previewUrl;

        const sendPromise = hook.sendPrompt();
        await new Promise((resolve) => setTimeout(resolve, 20));
        hook = runner.render();
        assert.equal(hook.activeTeam?.slug, 'second-farm');

        hook.stopStreaming();
        await sendPromise;

        hook = runner.render();
        assert.equal(hook.messages.length, 0);
        assert.equal(hook.errorMessage, null);
        assert.equal(hook.activeTeam?.slug, 'second-farm');
        assert.equal(hook.promptInput, promptText);
        assert.equal(readAssistantDraft('second-farm', '1::'), promptText);
        assert.equal(readAssistantDraft('test-farm', '1::'), '');
        assert.equal(hook.pendingAttachments.length, 1);
        assert.equal(hook.pendingAttachments[0].file, receipt);
        assert.equal(hook.pendingAttachments[0].previewUrl, originalPreviewUrl);
        assert.equal(revokedUrls.includes(originalPreviewUrl), false);
    } finally {
        globalThis.window = origWindow;
        globalThis.fetch = origFetch;
        globalThis.document = origDocument;
        globalThis.URL.createObjectURL = origCreateObjectURL;
        globalThis.URL.revokeObjectURL = origRevokeObjectURL;
    }
});

test('Batch 2 pure helpers group conversations by local date buckets, filter queries, normalize titles, and detect IME composition', () => {
    assert.equal(MAX_ASSISTANT_CONVERSATION_TITLE_LENGTH, 120);

    const now = new Date(2026, 11, 24, 15, 30, 0);
    const todayEarly = new Date(2026, 11, 24, 0, 1, 0).toISOString();
    const yesterdayLate = new Date(2026, 11, 23, 23, 59, 0).toISOString();
    const sixDaysAgo = new Date(2026, 11, 18, 12, 0, 0).toISOString();
    const eightDaysAgo = new Date(2026, 11, 16, 12, 0, 0).toISOString();

    const groups = groupConversationsByDate(
        [
            { id: 'c1', title: 'Feed log', updated_at: todayEarly },
            { id: 'c2', title: 'Budget review', updated_at: yesterdayLate },
            { id: 'c3', title: 'Weekly summary', updated_at: sixDaysAgo },
            { id: 'c4', title: 'Archive', updated_at: eightDaysAgo },
            { id: 'c5', title: 'No date', updated_at: null },
            { id: 'c6', title: 'Bad date', updated_at: 'not-a-date' },
        ],
        now,
    );

    assert.deepEqual(
        groups.map((g) => ({
            key: g.key,
            label: g.label,
            ids: g.items.map((i) => i.id),
        })),
        [
            { key: 'today', label: 'Today', ids: ['c1'] },
            { key: 'yesterday', label: 'Yesterday', ids: ['c2'] },
            { key: 'last_7_days', label: 'Last 7 days', ids: ['c3'] },
            { key: 'older', label: 'Older', ids: ['c4', 'c5', 'c6'] },
        ],
    );

    assert.deepEqual(
        groupConversationsByDate(
            [{ id: 'c1', title: 'Only today', updated_at: todayEarly }],
            now,
        ).map((g) => g.key),
        ['today'],
    );

    const filtered = filterConversationsByQuery(
        [
            { id: '1', title: 'Poultry Feed Check', updated_at: todayEarly },
            { id: '2', title: null, updated_at: todayEarly },
        ],
        '  untitled ',
    );
    assert.deepEqual(
        filtered.map((c) => c.id),
        ['2'],
    );

    assert.equal(
        normalizeConversationTitle('  Hello\n\t  world  '),
        'Hello world',
    );

    assert.equal(isImeComposingKeyEvent({ isComposing: true }), true);
    assert.equal(
        isImeComposingKeyEvent({ nativeEvent: { isComposing: true } }),
        true,
    );
    assert.equal(isImeComposingKeyEvent({ keyCode: 229 }), true);
    assert.equal(
        isImeComposingKeyEvent({ nativeEvent: { keyCode: 229 } }),
        true,
    );
    assert.equal(
        isImeComposingKeyEvent({ isComposing: false, keyCode: 13 }),
        false,
    );
});

test('AssistantConversationList and AssistantMessageList render Batch 2 sidebar polish and unified branding', async () => {
    const { AssistantConversationList } = await server.ssrLoadModule(
        '/resources/js/components/assistant/AssistantConversationList.tsx',
    );
    const { AssistantMessageList } = await server.ssrLoadModule(
        '/resources/js/components/assistant/AssistantMessageList.tsx',
    );

    const now = new Date();
    const yesterday = new Date(
        now.getFullYear(),
        now.getMonth(),
        now.getDate() - 1,
        12,
    ).toISOString();
    const lastWeek = new Date(
        now.getFullYear(),
        now.getMonth(),
        now.getDate() - 4,
        12,
    ).toISOString();
    const older = new Date(
        now.getFullYear(),
        now.getMonth(),
        now.getDate() - 20,
        12,
    ).toISOString();

    const baseProps = {
        conversations: [
            { id: 'c1', title: 'Today chat', updated_at: now.toISOString() },
            { id: 'c2', title: 'Yesterday chat', updated_at: yesterday },
            { id: 'c3', title: 'Recent chat', updated_at: lastWeek },
            { id: 'c4', title: 'Old chat', updated_at: older },
        ],
        activeConversationId: 'c1',
        loadingConversations: false,
        loadingMore: false,
        hasMore: true,
        searching: false,
        searchQuery: '',
        streaming: false,
        deleting: false,
        renamingConversationId: null,
        isMobileSheet: false,
        idPrefix: 'desktop',
        onSearchChange: () => {},
        onSelectConversation: () => {},
        onRenameConversation: async () => ({ ok: true }),
        onRequestDelete: () => {},
        onLoadMore: () => {},
    };

    const desktopHtml = renderToString(h(AssistantConversationList, baseProps));
    assert.match(desktopHtml, /role="searchbox"/);
    assert.match(desktopHtml, /data-testid="assistant-date-group-today"/);
    assert.match(desktopHtml, /data-testid="assistant-date-group-yesterday"/);
    assert.match(desktopHtml, /data-testid="assistant-date-group-last_7_days"/);
    assert.match(desktopHtml, /data-testid="assistant-date-group-older"/);
    assert.match(desktopHtml, /aria-label="Rename conversation"/);
    assert.match(desktopHtml, /aria-label="Delete conversation"/);
    assert.match(desktopHtml, /\[@media\(hover:none\)\]:opacity-100/);
    assert.match(desktopHtml, /\[@media\(pointer:coarse\)\]:opacity-100/);
    assert.match(
        desktopHtml,
        /data-testid="assistant-load-more-conversations"/,
    );

    const mobileHtml = renderToString(
        h(AssistantConversationList, {
            ...baseProps,
            isMobileSheet: true,
            idPrefix: 'mobile',
        }),
    );
    assert.match(mobileHtml, /size-10 opacity-100/);

    const skeletonHtml = renderToString(
        h(AssistantConversationList, {
            ...baseProps,
            conversations: [],
            loadingConversations: true,
            hasMore: false,
        }),
    );
    assert.match(skeletonHtml, /data-testid="assistant-sidebar-skeleton"/);

    const emptySearchHtml = renderToString(
        h(AssistantConversationList, {
            ...baseProps,
            conversations: [],
            hasMore: false,
            searchQuery: 'missing topic',
        }),
    );
    assert.match(emptySearchHtml, /No conversations matching/);
    assert.match(emptySearchHtml, /Clear search/);

    const searchingHtml = renderToString(
        h(AssistantConversationList, {
            ...baseProps,
            conversations: [],
            hasMore: false,
            searching: true,
            searchQuery: 'harvest',
        }),
    );
    assert.match(searchingHtml, /data-testid="assistant-searching-status"/);
    assert.doesNotMatch(searchingHtml, /No past conversations yet/);

    const emptySearchErrorHtml = renderToString(
        h(AssistantConversationList, {
            ...baseProps,
            conversations: [],
            hasMore: false,
            searching: false,
            searchQuery: 'harvest',
            searchError:
                'Too many search requests. Wait a moment and try again.',
            onRetrySearch: () => {},
        }),
    );
    assert.match(emptySearchErrorHtml, /data-testid="assistant-search-error"/);
    assert.match(emptySearchErrorHtml, /data-testid="assistant-retry-search"/);
    assert.match(emptySearchErrorHtml, /Too many search requests/);
    assert.doesNotMatch(emptySearchErrorHtml, /No conversations matching/);

    const partialSearchErrorHtml = renderToString(
        h(AssistantConversationList, {
            ...baseProps,
            conversations: [baseProps.conversations[0]],
            hasMore: false,
            searching: false,
            searchQuery: 'harvest',
            searchError: 'Unable to search all conversations right now.',
            onRetrySearch: () => {},
        }),
    );
    assert.match(
        partialSearchErrorHtml,
        /data-testid="assistant-search-error"/,
    );
    assert.match(
        partialSearchErrorHtml,
        /Showing matches from loaded conversations only/,
    );
    assert.match(
        partialSearchErrorHtml,
        /data-testid="assistant-retry-search"/,
    );
    assert.match(partialSearchErrorHtml, /Today chat/);

    const emptyListHtml = renderToString(
        h(AssistantMessageList, {
            messages: [],
            pendingApprovals: [],
            approvalChoices: new Map(),
            starterPrompts: [],
            followUpSuggestions: [],
            loadingHistory: false,
            loadingSuggestions: false,
            streaming: false,
            errorMessage: null,
            copiedMessageId: null,
            onSelectPrompt: () => {},
            onCopyMessage: () => {},
            onResolveApproval: () => {},
            onClearApproval: () => {},
            onSelectClarificationWorkspace: () => {},
            onSwitchWorkspace: () => {},
        }),
    );
    assert.match(emptyListHtml, /Farmwell Assistant/);
    assert.doesNotMatch(emptyListHtml, /Workspace Copilot/);

    const messageHtml = renderToString(
        h(AssistantMessageList, {
            messages: [
                {
                    id: 'a1',
                    role: 'assistant',
                    content: 'Hello.',
                    attachments: [],
                    tool_calls: [],
                },
            ],
            pendingApprovals: [],
            approvalChoices: new Map(),
            starterPrompts: [],
            followUpSuggestions: [],
            loadingHistory: false,
            loadingSuggestions: false,
            streaming: false,
            errorMessage: null,
            copiedMessageId: null,
            onSelectPrompt: () => {},
            onCopyMessage: () => {},
            onResolveApproval: () => {},
            onClearApproval: () => {},
            onSelectClarificationWorkspace: () => {},
            onSwitchWorkspace: () => {},
        }),
    );
    assert.match(messageHtml, /Farmwell Assistant/);
    assert.doesNotMatch(messageHtml, />Farmwell AI</);
});

test('useFarmwellAssistant supports pagination merging, rename responses, local filtering, and debounced server search', async () => {
    const { useFarmwellAssistant } = await server.ssrLoadModule(
        '/resources/js/hooks/useFarmwellAssistant.ts',
    );
    const pageValue = {
        props: {
            auth: { user: { id: 1, name: 'Test Owner' } },
            currentTeam: { id: 1, name: 'Test Farm', slug: 'test-farm' },
            currentTeamFeatures: { plan: { allowsAssistant: true } },
            platformAccess: null,
            platformImpersonation: null,
        },
    };
    const runner = createHookRunner(() => useFarmwellAssistant(), {
        pageValue,
        collectEffects: true,
    });

    const origFetch = globalThis.fetch;
    const origDocument = globalThis.document;
    globalThis.document = { cookie: '' };

    const requestedUrls = [];
    let historyHasMore = true;
    let historyList = [
        { id: 'c1', title: 'Alpha feed', updated_at: '2026-12-24T12:00:00Z' },
        { id: 'c2', title: 'Beta budget', updated_at: '2026-12-23T12:00:00Z' },
    ];
    let renameMode = 'ok';

    globalThis.fetch = async (input, init) => {
        const url = String(input);
        requestedUrls.push(`${init?.method ?? 'GET'} ${url}`);

        if (
            url === '/test-farm/assistant' ||
            url === '/test-farm/assistant?conversation_id=c3'
        ) {
            return new Response(
                JSON.stringify({
                    conversations: historyList,
                    hasMoreConversations: historyHasMore,
                    activeConversationId: url.includes('c3') ? 'c3' : 'c1',
                    messages: [],
                    pendingApprovals: [],
                    followUpSuggestions: [],
                    starterPrompts: [],
                }),
                {
                    status: 200,
                    headers: { 'Content-Type': 'application/json' },
                },
            );
        }

        if (url === '/test-farm/assistant/conversations?offset=2&limit=20') {
            return new Response(
                JSON.stringify({
                    conversations: [
                        // Duplicate c2 should be deduplicated.
                        {
                            id: 'c2',
                            title: 'Beta budget',
                            updated_at: '2026-12-23T12:00:00Z',
                        },
                        {
                            id: 'c3',
                            title: 'Gamma harvest',
                            updated_at: '2026-12-20T12:00:00Z',
                        },
                    ],
                    hasMore: false,
                }),
                {
                    status: 200,
                    headers: { 'Content-Type': 'application/json' },
                },
            );
        }

        if (url === '/test-farm/assistant/conversations?q=harvest&limit=20') {
            return new Response(
                JSON.stringify({
                    conversations: [
                        {
                            id: 'c9',
                            title: 'Older harvest plan',
                            updated_at: '2026-11-01T12:00:00Z',
                        },
                    ],
                    hasMore: false,
                }),
                {
                    status: 200,
                    headers: { 'Content-Type': 'application/json' },
                },
            );
        }

        if (
            init?.method === 'PATCH' &&
            url === '/test-farm/assistant/conversations/c1'
        ) {
            if (renameMode === 'ok') {
                return new Response(
                    JSON.stringify({
                        conversation: {
                            id: 'c1',
                            title: 'Renamed Alpha',
                            updated_at: '2026-12-24T12:00:00Z',
                        },
                    }),
                    {
                        status: 200,
                        headers: { 'Content-Type': 'application/json' },
                    },
                );
            }

            if (renameMode === '422') {
                return new Response(
                    JSON.stringify({
                        errors: { title: ['Title is too long.'] },
                    }),
                    {
                        status: 422,
                        headers: { 'Content-Type': 'application/json' },
                    },
                );
            }

            return new Response(null, { status: 404 });
        }

        throw new Error(`Unexpected URL: ${init?.method ?? 'GET'} ${url}`);
    };

    try {
        const cleanups = [];
        const flushEffects = () => {
            while (cleanups.length > 0) {
                const cleanup = cleanups.pop();
                cleanup?.();
            }

            const pending = runner.effects.splice(0);

            for (const fn of pending) {
                const maybeCleanup = fn();

                if (typeof maybeCleanup === 'function') {
                    cleanups.push(maybeCleanup);
                }
            }
        };

        let hook = runner.render();
        flushEffects();

        // 1. Initial load fetches page 1 with hasMoreConversations=true.
        await hook.loadHistory();
        hook = runner.render();
        assert.equal(hook.conversations.length, 2);
        assert.equal(hook.hasMoreConversations, true);

        // 2. loadMoreConversations appends page 2 and deduplicates c2.
        await hook.loadMoreConversations();
        hook = runner.render();
        assert.deepEqual(
            hook.conversations.map((c) => c.id),
            ['c1', 'c2', 'c3'],
        );
        assert.equal(hook.hasMoreConversations, false);

        // 3. loadHistory with hasMoreConversations=true retains loaded older page (c3).
        await hook.loadHistory('c3');
        hook = runner.render();
        assert.deepEqual(
            hook.conversations.map((c) => c.id),
            ['c1', 'c2', 'c3'],
        );

        // 4. Local filtering makes zero network calls when hasMoreConversations=false.
        const beforeLocalFilter = requestedUrls.length;
        hook.setConversationSearchQuery('gamma');
        hook = runner.render();
        flushEffects();
        await new Promise((resolve) => setTimeout(resolve, 350));
        assert.equal(requestedUrls.length, beforeLocalFilter);
        assert.deepEqual(
            hook.displayedConversations.map((c) => c.id),
            ['c3'],
        );
        assert.equal(hook.displayedHasMore, false);
        hook.setConversationSearchQuery('');

        // 5. loadHistory with hasMoreConversations=false replaces list completely (clears stale c3).
        historyHasMore = false;
        historyList = [
            {
                id: 'c1',
                title: 'Alpha feed',
                updated_at: '2026-12-24T12:00:00Z',
            },
        ];
        await hook.loadHistory();
        hook = runner.render();
        assert.deepEqual(
            hook.conversations.map((c) => c.id),
            ['c1'],
        );

        // 6. When hasMoreConversations=true, typing a query triggers debounced server search.
        historyHasMore = true;
        historyList = [
            {
                id: 'c1',
                title: 'Alpha feed',
                updated_at: '2026-12-24T12:00:00Z',
            },
            {
                id: 'c2',
                title: 'Beta budget',
                updated_at: '2026-12-23T12:00:00Z',
            },
        ];
        await hook.loadHistory();
        hook = runner.render();
        hook.setConversationSearchQuery('harvest');
        hook = runner.render();
        flushEffects();
        await new Promise((resolve) => setTimeout(resolve, 360));
        hook = runner.render();
        assert.ok(
            requestedUrls.includes(
                'GET /test-farm/assistant/conversations?q=harvest&limit=20',
            ),
        );
        assert.deepEqual(
            hook.displayedConversations.map((c) => c.id),
            ['c9'],
        );

        // Switching query clears stale 'harvest' results immediately and falls back to local filter during debounce.
        hook.setConversationSearchQuery('alpha');
        hook = runner.render();
        assert.deepEqual(
            hook.displayedConversations.map((c) => c.id),
            ['c1'],
        );
        assert.equal(hook.displayedHasMore, false);
        assert.equal(hook.searchingConversations, true);
        hook.setConversationSearchQuery('');
        hook = runner.render();
        assert.equal(hook.searchingConversations, false);

        // 7. renameConversation updates title on 200, surfaces 422 error, and removes on 404.
        const okResult = await hook.renameConversation(
            'c1',
            '  Renamed   Alpha ',
        );
        hook = runner.render();
        assert.equal(okResult.ok, true);
        assert.equal(
            hook.conversations.find((c) => c.id === 'c1')?.title,
            'Renamed Alpha',
        );

        renameMode = '422';
        const errResult = await hook.renameConversation('c1', 'Another title');
        assert.equal(errResult.ok, false);
        assert.equal(errResult.error, 'Title is too long.');

        renameMode = '404';
        const missingResult = await hook.renameConversation('c1', 'Gone chat');
        hook = runner.render();
        assert.equal(missingResult.ok, false);
        assert.equal(
            hook.conversations.some((c) => c.id === 'c1'),
            false,
        );

        while (cleanups.length > 0) {
            cleanups.pop()?.();
        }
    } finally {
        globalThis.fetch = origFetch;
        globalThis.document = origDocument;
    }
});

test('useFarmwellAssistant clears loadingMoreConversations when search or delete invalidates an in-flight pagination request', async () => {
    const { useFarmwellAssistant } = await server.ssrLoadModule(
        '/resources/js/hooks/useFarmwellAssistant.ts',
    );
    const pageValue = {
        props: {
            auth: { user: { id: 1, name: 'Test Owner' } },
            currentTeam: { id: 1, name: 'Test Farm', slug: 'test-farm' },
            currentTeamFeatures: { plan: { allowsAssistant: true } },
            platformAccess: null,
            platformImpersonation: null,
        },
    };
    const runner = createHookRunner(() => useFarmwellAssistant(), {
        pageValue,
        collectEffects: true,
    });

    const origFetch = globalThis.fetch;
    const origDocument = globalThis.document;
    globalThis.document = { cookie: '' };

    let paginationAttempt = 0;

    globalThis.fetch = async (input, init) => {
        const url = String(input);

        if (url === '/test-farm/assistant') {
            return new Response(
                JSON.stringify({
                    conversations: [
                        {
                            id: 'c1',
                            title: 'Alpha chat',
                            updated_at: '2026-12-24T12:00:00Z',
                        },
                        {
                            id: 'c2',
                            title: 'Beta chat',
                            updated_at: '2026-12-23T12:00:00Z',
                        },
                    ],
                    hasMoreConversations: true,
                    activeConversationId: 'c1',
                    messages: [],
                    pendingApprovals: [],
                    followUpSuggestions: [],
                    starterPrompts: [],
                }),
                {
                    status: 200,
                    headers: { 'Content-Type': 'application/json' },
                },
            );
        }

        if (url.startsWith('/test-farm/assistant/conversations?offset=')) {
            paginationAttempt += 1;
            const currentAttempt = paginationAttempt;

            if (currentAttempt === 1 || currentAttempt === 3) {
                return await new Promise((_, reject) => {
                    init.signal?.addEventListener('abort', () => {
                        const err = new Error('Aborted');
                        err.name = 'AbortError';
                        reject(err);
                    });
                });
            }

            if (currentAttempt === 2) {
                return new Response(
                    JSON.stringify({
                        conversations: [
                            {
                                id: 'c3',
                                title: 'Gamma chat',
                                updated_at: '2026-12-20T12:00:00Z',
                            },
                        ],
                        hasMore: true,
                    }),
                    {
                        status: 200,
                        headers: { 'Content-Type': 'application/json' },
                    },
                );
            }

            return new Response(
                JSON.stringify({
                    conversations: [
                        {
                            id: 'c4',
                            title: 'Delta chat',
                            updated_at: '2026-12-19T12:00:00Z',
                        },
                    ],
                    hasMore: false,
                }),
                {
                    status: 200,
                    headers: { 'Content-Type': 'application/json' },
                },
            );
        }

        if (
            init?.method === 'DELETE' &&
            url === '/test-farm/assistant/conversations/c2'
        ) {
            return new Response(null, { status: 204 });
        }

        throw new Error(`Unexpected URL: ${init?.method ?? 'GET'} ${url}`);
    };

    try {
        let hook = runner.render();

        for (const fn of runner.effects) {
            fn();
        }

        await hook.loadHistory();
        hook = runner.render();
        assert.equal(hook.hasMoreConversations, true);

        // 1. Typing in search while Load more is in flight immediately clears loadingMoreConversations.
        const firstPagePromise = hook.loadMoreConversations();
        await new Promise((resolve) => setTimeout(resolve, 10));
        hook = runner.render();
        assert.equal(hook.loadingMoreConversations, true);

        hook.setConversationSearchQuery('alpha');
        hook = runner.render();
        assert.equal(hook.loadingMoreConversations, false);
        await firstPagePromise;

        hook.setConversationSearchQuery('');
        hook = runner.render();
        await hook.loadMoreConversations();
        hook = runner.render();
        assert.deepEqual(
            hook.conversations.map((c) => c.id),
            ['c1', 'c2', 'c3'],
        );
        assert.equal(hook.loadingMoreConversations, false);

        // 2. Deleting a conversation while Load more is in flight clears loadingMoreConversations.
        const thirdPagePromise = hook.loadMoreConversations();
        await new Promise((resolve) => setTimeout(resolve, 10));
        hook = runner.render();
        assert.equal(hook.loadingMoreConversations, true);

        await hook.deleteConversation('c2');
        hook = runner.render();
        assert.equal(hook.loadingMoreConversations, false);
        await thirdPagePromise;

        await hook.loadMoreConversations();
        hook = runner.render();
        assert.deepEqual(
            hook.conversations.map((c) => c.id),
            ['c1', 'c3', 'c4'],
        );
        assert.equal(hook.loadingMoreConversations, false);
        assert.equal(hook.errorMessage, null);
    } finally {
        globalThis.fetch = origFetch;
        globalThis.document = origDocument;
    }
});

test('useFarmwellAssistant drops previous workspace conversations after workspace_resolved when destination has more pages', async () => {
    const { useFarmwellAssistant } = await server.ssrLoadModule(
        '/resources/js/hooks/useFarmwellAssistant.ts',
    );
    const pageValue = {
        props: {
            auth: { user: { id: 1, name: 'Test Owner' } },
            currentTeam: { id: 1, name: 'Test Farm', slug: 'test-farm' },
            currentTeamFeatures: { plan: { allowsAssistant: true } },
            platformAccess: null,
            platformImpersonation: null,
        },
    };
    const runner = createHookRunner(() => useFarmwellAssistant(), {
        pageValue,
        collectEffects: true,
    });

    const origFetch = globalThis.fetch;
    const origDocument = globalThis.document;
    globalThis.document = { cookie: '' };

    globalThis.fetch = async (input) => {
        const url = String(input);

        if (url === '/test-farm/assistant') {
            return new Response(
                JSON.stringify({
                    conversations: [
                        {
                            id: 'farm-a-1',
                            title: 'Farm A chat 1',
                            updated_at: '2026-12-24T12:00:00Z',
                        },
                        {
                            id: 'farm-a-2',
                            title: 'Farm A chat 2',
                            updated_at: '2026-12-23T12:00:00Z',
                        },
                    ],
                    hasMoreConversations: true,
                    activeConversationId: 'farm-a-1',
                    messages: [],
                    pendingApprovals: [],
                    followUpSuggestions: [],
                    starterPrompts: [],
                }),
                {
                    status: 200,
                    headers: { 'Content-Type': 'application/json' },
                },
            );
        }

        if (url === '/test-farm/assistant/messages') {
            const encoder = new TextEncoder();
            const stream = new globalThis.ReadableStream({
                start(controller) {
                    controller.enqueue(
                        encoder.encode(
                            'data: {"type":"workspace_resolved","team":{"id":2,"name":"Second Farm","slug":"second-farm"},"previous_team_name":"Test Farm"}\n\n',
                        ),
                    );
                    controller.enqueue(
                        encoder.encode(
                            'data: {"type":"conversation","conversation_id":"farm-b-1"}\n\n',
                        ),
                    );
                    controller.enqueue(
                        encoder.encode(
                            'data: {"type":"text_delta","delta":"Switched."}\n\n',
                        ),
                    );
                    controller.enqueue(encoder.encode('data: [DONE]\n\n'));
                    controller.close();
                },
            });

            return new Response(stream, {
                status: 200,
                headers: { 'Content-Type': 'text/event-stream' },
            });
        }

        if (url === '/second-farm/assistant?conversation_id=farm-b-1') {
            return new Response(
                JSON.stringify({
                    conversations: [
                        {
                            id: 'farm-b-1',
                            title: 'Farm B chat 1',
                            updated_at: '2026-12-24T12:05:00Z',
                        },
                        {
                            id: 'farm-b-2',
                            title: 'Farm B chat 2',
                            updated_at: '2026-12-22T12:00:00Z',
                        },
                    ],
                    hasMoreConversations: true,
                    activeConversationId: 'farm-b-1',
                    messages: [
                        {
                            id: 'u1',
                            role: 'user',
                            content: 'Check Second Farm',
                            attachments: [],
                            tool_calls: [],
                        },
                        {
                            id: 'a1',
                            role: 'assistant',
                            content: 'Switched.',
                            attachments: [],
                            tool_calls: [],
                        },
                    ],
                    pendingApprovals: [],
                    followUpSuggestions: [],
                    starterPrompts: [],
                }),
                {
                    status: 200,
                    headers: { 'Content-Type': 'application/json' },
                },
            );
        }

        if (
            url === '/second-farm/assistant/conversations/farm-b-1/suggestions'
        ) {
            return new Response(JSON.stringify({ suggestions: [] }), {
                status: 200,
                headers: { 'Content-Type': 'application/json' },
            });
        }

        throw new Error(`Unexpected URL: ${url}`);
    };

    try {
        let hook = runner.render();

        for (const fn of runner.effects) {
            fn();
        }

        await hook.loadHistory();
        hook = runner.render();
        assert.deepEqual(
            hook.conversations.map((c) => c.id),
            ['farm-a-1', 'farm-a-2'],
        );

        await hook.sendPrompt('Check Second Farm');
        hook = runner.render();
        assert.equal(hook.activeTeam?.slug, 'second-farm');
        assert.deepEqual(
            hook.conversations.map((c) => c.id),
            ['farm-b-1', 'farm-b-2'],
        );
        assert.equal(hook.hasMoreConversations, true);
    } finally {
        globalThis.fetch = origFetch;
        globalThis.document = origDocument;
    }
});

test('useFarmwellAssistant restarts pending server search after deleting a nonactive conversation', async () => {
    const { useFarmwellAssistant } = await server.ssrLoadModule(
        '/resources/js/hooks/useFarmwellAssistant.ts',
    );
    const pageValue = {
        props: {
            auth: { user: { id: 1, name: 'Test Owner' } },
            currentTeam: { id: 1, name: 'Test Farm', slug: 'test-farm' },
            currentTeamFeatures: { plan: { allowsAssistant: true } },
            platformAccess: null,
            platformImpersonation: null,
        },
    };
    const runner = createHookRunner(() => useFarmwellAssistant(), {
        pageValue,
        trackEffectDeps: true,
    });

    const origFetch = globalThis.fetch;
    const origDocument = globalThis.document;
    globalThis.document = { cookie: '' };

    let harvestSearchAttempts = 0;
    let firstHarvestSearchAborted = false;
    let betaSearchAttempts = 0;

    globalThis.fetch = async (input, init) => {
        const url = String(input);

        if (url === '/test-farm/assistant') {
            return new Response(
                JSON.stringify({
                    conversations: [
                        {
                            id: 'c1',
                            title: 'Alpha chat',
                            updated_at: '2026-12-24T12:00:00Z',
                        },
                        {
                            id: 'c2',
                            title: 'Beta chat',
                            updated_at: '2026-12-23T12:00:00Z',
                        },
                        {
                            id: 'c3',
                            title: 'Beta two',
                            updated_at: '2026-12-22T12:00:00Z',
                        },
                        {
                            id: 'c4',
                            title: 'Beta four',
                            updated_at: '2026-12-21T12:00:00Z',
                        },
                    ],
                    hasMoreConversations: true,
                    activeConversationId: 'c1',
                    messages: [],
                    pendingApprovals: [],
                    followUpSuggestions: [],
                    starterPrompts: [],
                }),
                {
                    status: 200,
                    headers: { 'Content-Type': 'application/json' },
                },
            );
        }

        if (url === '/test-farm/assistant/conversations?q=harvest&limit=20') {
            harvestSearchAttempts += 1;

            if (harvestSearchAttempts === 1) {
                return await new Promise((_, reject) => {
                    init.signal?.addEventListener('abort', () => {
                        firstHarvestSearchAborted = true;
                        const err = new Error('Aborted');
                        err.name = 'AbortError';
                        reject(err);
                    });
                });
            }

            return new Response(
                JSON.stringify({
                    conversations: [
                        {
                            id: 'c9',
                            title: 'Harvest report',
                            updated_at: '2026-12-20T12:00:00Z',
                        },
                    ],
                    hasMore: false,
                }),
                {
                    status: 200,
                    headers: { 'Content-Type': 'application/json' },
                },
            );
        }

        if (url === '/test-farm/assistant/conversations?q=beta&limit=20') {
            betaSearchAttempts += 1;

            return new Response(
                JSON.stringify({
                    conversations: [
                        {
                            id: 'c4',
                            title: 'Beta four',
                            updated_at: '2026-12-21T12:00:00Z',
                        },
                    ],
                    hasMore: false,
                }),
                {
                    status: 200,
                    headers: { 'Content-Type': 'application/json' },
                },
            );
        }

        if (
            init?.method === 'DELETE' &&
            (url === '/test-farm/assistant/conversations/c2' ||
                url === '/test-farm/assistant/conversations/c3')
        ) {
            return new Response(null, { status: 204 });
        }

        throw new Error(`Unexpected URL: ${init?.method ?? 'GET'} ${url}`);
    };

    try {
        let hook = runner.render();
        runner.flushEffects();

        await hook.loadHistory();
        hook = runner.render();
        runner.flushEffects();

        // 1. Delete while server search request is in-flight.
        hook.setConversationSearchQuery('harvest');
        hook = runner.render();
        runner.flushEffects();
        await new Promise((resolve) => setTimeout(resolve, 340));

        assert.equal(harvestSearchAttempts, 1);
        hook = runner.render();
        assert.equal(hook.searchingConversations, true);

        await hook.deleteConversation('c2');
        assert.equal(firstHarvestSearchAborted, true);

        hook = runner.render();
        runner.flushEffects();
        await new Promise((resolve) => setTimeout(resolve, 350));

        hook = runner.render();
        assert.equal(harvestSearchAttempts, 2);
        assert.equal(hook.searchingConversations, false);
        assert.deepEqual(
            hook.displayedConversations.map((c) => c.id),
            ['c9'],
        );
        assert.equal(
            hook.conversations.some((c) => c.id === 'c2'),
            false,
        );

        // 2. Delete while server search is still inside the 300ms debounce window.
        hook.setConversationSearchQuery('beta');
        hook = runner.render();
        runner.flushEffects();
        await new Promise((resolve) => setTimeout(resolve, 60));

        await hook.deleteConversation('c3');
        assert.equal(betaSearchAttempts, 0);

        hook = runner.render();
        runner.flushEffects();
        await new Promise((resolve) => setTimeout(resolve, 360));

        hook = runner.render();
        assert.equal(betaSearchAttempts, 1);
        assert.equal(hook.searchingConversations, false);
        assert.deepEqual(
            hook.displayedConversations.map((c) => c.id),
            ['c4'],
        );
        assert.equal(
            hook.conversations.some((c) => c.id === 'c3'),
            false,
        );
    } finally {
        runner.unmount();
        globalThis.fetch = origFetch;
        globalThis.document = origDocument;
    }
});

test('useFarmwellAssistant refreshes search pagination when rename changes query membership', async () => {
    const { useFarmwellAssistant } = await server.ssrLoadModule(
        '/resources/js/hooks/useFarmwellAssistant.ts',
    );
    const pageValue = {
        props: {
            auth: { user: { id: 1, name: 'Test Owner' } },
            currentTeam: { id: 1, name: 'Test Farm', slug: 'test-farm' },
            currentTeamFeatures: { plan: { allowsAssistant: true } },
            platformAccess: null,
            platformImpersonation: null,
        },
    };
    const runner = createHookRunner(() => useFarmwellAssistant(), {
        pageValue,
        trackEffectDeps: true,
    });

    const origFetch = globalThis.fetch;
    const origDocument = globalThis.document;
    globalThis.document = { cookie: '' };

    const requestedUrls = [];
    let searchRows = [
        {
            id: 'c9',
            title: 'Harvest plan',
            updated_at: '2026-12-20T12:00:00Z',
        },
        {
            id: 'c10',
            title: 'Late harvest',
            updated_at: '2026-12-19T12:00:00Z',
        },
        {
            id: 'c11',
            title: 'Winter harvest',
            updated_at: '2026-12-18T12:00:00Z',
        },
    ];
    let conversations = [
        {
            id: 'c1',
            title: 'Alpha feed',
            updated_at: '2026-12-24T12:00:00Z',
        },
        {
            id: 'c2',
            title: 'Beta budget',
            updated_at: '2026-12-23T12:00:00Z',
        },
    ];

    globalThis.fetch = async (input, init) => {
        const method = init?.method ?? 'GET';
        const url = String(input);
        requestedUrls.push(`${method} ${url}`);

        if (method === 'GET' && url === '/test-farm/assistant') {
            return new Response(
                JSON.stringify({
                    conversations,
                    hasMoreConversations: true,
                    activeConversationId: 'c1',
                    messages: [],
                    pendingApprovals: [],
                    followUpSuggestions: [],
                    starterPrompts: [],
                }),
                {
                    status: 200,
                    headers: { 'Content-Type': 'application/json' },
                },
            );
        }

        if (
            method === 'PATCH' &&
            url.startsWith('/test-farm/assistant/conversations/')
        ) {
            const id = url.split('/').pop();
            const body = JSON.parse(String(init.body));

            const updateRow = (item) =>
                item.id === id ? { ...item, title: body.title } : item;
            conversations = conversations.map(updateRow);
            searchRows = searchRows.map(updateRow);

            const target =
                searchRows.find((item) => item.id === id) ??
                conversations.find((item) => item.id === id);

            if (
                target &&
                !searchRows.some((item) => item.id === id) &&
                body.title.toLowerCase().includes('harvest')
            ) {
                searchRows = [target, ...searchRows];
            }

            return new Response(
                JSON.stringify({
                    conversation: target ?? {
                        id,
                        title: body.title,
                        updated_at: '2026-12-20T12:00:00Z',
                    },
                }),
                {
                    status: 200,
                    headers: { 'Content-Type': 'application/json' },
                },
            );
        }

        if (
            method === 'GET' &&
            url.startsWith('/test-farm/assistant/conversations?')
        ) {
            const parsed = new URL(url, 'http://localhost');
            const query = (parsed.searchParams.get('q') ?? '').toLowerCase();
            const offset = Number(parsed.searchParams.get('offset') ?? '0');
            const matches = searchRows.filter((item) =>
                item.title.toLowerCase().includes(query),
            );
            const page = matches.slice(offset, offset + 1);

            return new Response(
                JSON.stringify({
                    conversations: page,
                    hasMore: offset + page.length < matches.length,
                }),
                {
                    status: 200,
                    headers: { 'Content-Type': 'application/json' },
                },
            );
        }

        throw new Error(`Unexpected URL: ${method} ${url}`);
    };

    try {
        let hook = runner.render();
        runner.flushEffects();

        await hook.loadHistory();
        hook = runner.render();
        runner.flushEffects();

        hook.setConversationSearchQuery('harvest');
        hook = runner.render();
        runner.flushEffects();
        await new Promise((resolve) => setTimeout(resolve, 350));

        hook = runner.render();
        assert.deepEqual(
            hook.displayedConversations.map((c) => c.id),
            ['c9'],
        );
        assert.equal(hook.displayedHasMore, true);

        // 1. Renaming while staying a match updates in place with no extra search request.
        const beforeStayMatch = requestedUrls.filter((entry) =>
            entry.includes('?q=harvest'),
        ).length;
        const stayResult = await hook.renameConversation('c9', 'Harvest 2026');
        assert.equal(stayResult.ok, true);
        hook = runner.render();
        runner.flushEffects();
        await new Promise((resolve) => setTimeout(resolve, 350));

        hook = runner.render();
        assert.equal(
            requestedUrls.filter((entry) => entry.includes('?q=harvest'))
                .length,
            beforeStayMatch,
        );
        assert.equal(hook.displayedConversations[0]?.title, 'Harvest 2026');

        // 2. Renaming out of the query removes c9 immediately and restarts pagination from offset 0.
        const leaveResult = await hook.renameConversation(
            'c9',
            'Irrigation schedule',
        );
        assert.equal(leaveResult.ok, true);
        hook = runner.render();
        assert.equal(
            hook.displayedConversations.some((c) => c.id === 'c9'),
            false,
        );
        assert.equal(hook.searchingConversations, true);

        runner.flushEffects();
        await new Promise((resolve) => setTimeout(resolve, 350));

        hook = runner.render();
        assert.equal(hook.searchingConversations, false);
        assert.deepEqual(
            hook.displayedConversations.map((c) => c.id),
            ['c10'],
        );
        assert.equal(hook.displayedHasMore, true);

        await hook.loadMoreConversations();
        hook = runner.render();
        assert.ok(
            requestedUrls.includes(
                'GET /test-farm/assistant/conversations?offset=1&limit=20&q=harvest',
            ),
        );
        assert.deepEqual(
            hook.displayedConversations.map((c) => c.id),
            ['c10', 'c11'],
        );
        assert.equal(hook.displayedHasMore, false);

        // 3. Renaming a non-matching row into the query refreshes search so it appears.
        const beforeEnterMatch = requestedUrls.filter(
            (entry) =>
                entry ===
                'GET /test-farm/assistant/conversations?q=harvest&limit=20',
        ).length;
        const enterResult = await hook.renameConversation(
            'c1',
            'Autumn harvest',
        );
        assert.equal(enterResult.ok, true);

        hook = runner.render();
        runner.flushEffects();
        await new Promise((resolve) => setTimeout(resolve, 350));

        hook = runner.render();
        assert.equal(
            requestedUrls.filter(
                (entry) =>
                    entry ===
                    'GET /test-farm/assistant/conversations?q=harvest&limit=20',
            ).length,
            beforeEnterMatch + 1,
        );
        assert.deepEqual(
            hook.displayedConversations.map((c) => c.id),
            ['c1'],
        );
    } finally {
        runner.unmount();
        globalThis.fetch = origFetch;
        globalThis.document = origDocument;
    }
});

test('useFarmwellAssistant preserves renamed titles against in-flight history and pagination reads', async () => {
    const { useFarmwellAssistant } = await server.ssrLoadModule(
        '/resources/js/hooks/useFarmwellAssistant.ts',
    );
    const pageValue = {
        props: {
            auth: { user: { id: 1, name: 'Test Owner' } },
            currentTeam: { id: 1, name: 'Test Farm', slug: 'test-farm' },
            currentTeamFeatures: { plan: { allowsAssistant: true } },
            platformAccess: null,
            platformImpersonation: null,
        },
    };
    const runner = createHookRunner(() => useFarmwellAssistant(), {
        pageValue,
        trackEffectDeps: true,
    });

    const origFetch = globalThis.fetch;
    const origDocument = globalThis.document;
    globalThis.document = { cookie: '' };

    const patchRequests = [];
    let historyMode = 'initial';
    let resolveDeferredHistory;
    let resolveDeferredLoadMore;

    globalThis.fetch = async (input, init) => {
        const method = init?.method ?? 'GET';
        const url = String(input);

        if (method === 'GET' && url === '/test-farm/assistant') {
            return new Response(
                JSON.stringify({
                    conversations: [
                        {
                            id: 'c1',
                            title: 'Original title',
                            updated_at: '2026-12-24T12:00:00Z',
                        },
                        {
                            id: 'c2',
                            title: 'Second chat',
                            updated_at: '2026-12-23T12:00:00Z',
                        },
                    ],
                    hasMoreConversations: true,
                    activeConversationId: 'c1',
                    messages: [],
                    pendingApprovals: [],
                    followUpSuggestions: [],
                    starterPrompts: [],
                }),
                {
                    status: 200,
                    headers: { 'Content-Type': 'application/json' },
                },
            );
        }

        if (
            method === 'GET' &&
            url === '/test-farm/assistant?conversation_id=c2'
        ) {
            if (historyMode === 'deferred_stale') {
                return await new Promise((resolve) => {
                    resolveDeferredHistory = () =>
                        resolve(
                            new Response(
                                JSON.stringify({
                                    conversations: [
                                        {
                                            id: 'c1',
                                            title: 'Original title',
                                            updated_at: '2026-12-24T12:00:00Z',
                                        },
                                        {
                                            id: 'c2',
                                            title: 'Second chat',
                                            updated_at: '2026-12-23T12:00:00Z',
                                        },
                                    ],
                                    hasMoreConversations: true,
                                    activeConversationId: 'c2',
                                    messages: [],
                                    pendingApprovals: [],
                                    followUpSuggestions: [],
                                    starterPrompts: [],
                                }),
                                {
                                    status: 200,
                                    headers: {
                                        'Content-Type': 'application/json',
                                    },
                                },
                            ),
                        );
                });
            }

            return new Response(
                JSON.stringify({
                    conversations: [
                        {
                            id: 'c1',
                            title: 'Server updated title',
                            updated_at: '2026-12-24T12:00:00Z',
                        },
                        {
                            id: 'c2',
                            title: 'Second chat',
                            updated_at: '2026-12-23T12:00:00Z',
                        },
                    ],
                    hasMoreConversations: true,
                    activeConversationId: 'c2',
                    messages: [],
                    pendingApprovals: [],
                    followUpSuggestions: [],
                    starterPrompts: [],
                }),
                {
                    status: 200,
                    headers: { 'Content-Type': 'application/json' },
                },
            );
        }

        if (
            method === 'GET' &&
            url === '/test-farm/assistant/conversations?offset=2&limit=20'
        ) {
            return await new Promise((resolve) => {
                resolveDeferredLoadMore = () =>
                    resolve(
                        new Response(
                            JSON.stringify({
                                conversations: [
                                    {
                                        id: 'c3',
                                        title: 'Old page 2',
                                        updated_at: '2026-12-20T12:00:00Z',
                                    },
                                ],
                                hasMore: false,
                            }),
                            {
                                status: 200,
                                headers: { 'Content-Type': 'application/json' },
                            },
                        ),
                    );
            });
        }

        if (
            method === 'PATCH' &&
            url.startsWith('/test-farm/assistant/conversations/')
        ) {
            const id = url.split('/').pop();
            const body = JSON.parse(String(init.body));
            patchRequests.push({ id, title: body.title });

            return new Response(
                JSON.stringify({
                    conversation: {
                        id,
                        title: body.title,
                        updated_at: '2026-12-24T12:00:00Z',
                    },
                }),
                {
                    status: 200,
                    headers: { 'Content-Type': 'application/json' },
                },
            );
        }

        throw new Error(`Unexpected URL: ${method} ${url}`);
    };

    try {
        let hook = runner.render();
        runner.flushEffects();

        await hook.loadHistory();
        hook = runner.render();
        runner.flushEffects();

        // 1. Rename c1 while selectConversation('c2') history response is pending.
        historyMode = 'deferred_stale';
        const pendingHistory = hook.selectConversation('c2');
        await new Promise((resolve) => setTimeout(resolve, 10));

        const firstRename = await hook.renameConversation(
            'c1',
            'Renamed title',
        );
        assert.equal(firstRename.ok, true);

        resolveDeferredHistory();
        await pendingHistory;

        hook = runner.render();
        assert.equal(
            hook.conversations.find((c) => c.id === 'c1')?.title,
            'Renamed title',
        );

        // 2. Restoring the original title sends a real PATCH instead of short-circuiting.
        const restoreRename = await hook.renameConversation(
            'c1',
            'Original title',
        );
        assert.equal(restoreRename.ok, true);
        assert.equal(patchRequests.length, 2);
        assert.deepEqual(patchRequests[1], {
            id: 'c1',
            title: 'Original title',
        });

        hook = runner.render();
        assert.equal(
            hook.conversations.find((c) => c.id === 'c1')?.title,
            'Original title',
        );

        // 3. A history read started after the rename reflects fresh server state.
        historyMode = 'fresh';
        await hook.loadHistory('c2');
        hook = runner.render();
        assert.equal(
            hook.conversations.find((c) => c.id === 'c1')?.title,
            'Server updated title',
        );

        // 4. Rename c3 while loadMoreConversations() is in-flight.
        const pendingLoadMore = hook.loadMoreConversations();
        await new Promise((resolve) => setTimeout(resolve, 10));

        const page2Rename = await hook.renameConversation('c3', 'Fresh page 2');
        assert.equal(page2Rename.ok, true);

        resolveDeferredLoadMore();
        await pendingLoadMore;

        hook = runner.render();
        assert.equal(
            hook.conversations.find((c) => c.id === 'c3')?.title,
            'Fresh page 2',
        );
    } finally {
        runner.unmount();
        globalThis.fetch = origFetch;
        globalThis.document = origDocument;
    }
});

test('useFarmwellAssistant refreshes active server search when post-stream loadHistory adds a matching conversation', async () => {
    const { useFarmwellAssistant } = await server.ssrLoadModule(
        '/resources/js/hooks/useFarmwellAssistant.ts',
    );
    const pageValue = {
        props: {
            auth: { user: { id: 1, name: 'Test Owner' } },
            currentTeam: { id: 1, name: 'Test Farm', slug: 'test-farm' },
            currentTeamFeatures: { plan: { allowsAssistant: true } },
            platformAccess: null,
            platformImpersonation: null,
        },
    };
    const runner = createHookRunner(() => useFarmwellAssistant(), {
        pageValue,
        trackEffectDeps: true,
    });

    const origFetch = globalThis.fetch;
    const origDocument = globalThis.document;
    globalThis.document = { cookie: '' };

    const baseConversations = [
        {
            id: 'c1',
            title: 'Alpha feed',
            updated_at: '2026-12-24T12:00:00Z',
        },
        {
            id: 'c2',
            title: 'Beta budget',
            updated_at: '2026-12-23T12:00:00Z',
        },
    ];
    let created = false;
    let searchCalls = 0;

    globalThis.fetch = async (input, init) => {
        const method = init?.method ?? 'GET';
        const url = String(input);

        if (
            method === 'GET' &&
            (url === '/test-farm/assistant' ||
                url === '/test-farm/assistant?conversation_id=c9')
        ) {
            return new Response(
                JSON.stringify({
                    conversations: baseConversations,
                    hasMoreConversations: true,
                    activeConversationId: url.includes('c9') ? 'c9' : 'c1',
                    messages: [],
                    pendingApprovals: [],
                    followUpSuggestions: [],
                    starterPrompts: [],
                }),
                {
                    status: 200,
                    headers: { 'Content-Type': 'application/json' },
                },
            );
        }

        if (
            method === 'GET' &&
            url === '/test-farm/assistant?conversation_id=c_new'
        ) {
            return new Response(
                JSON.stringify({
                    conversations: [
                        {
                            id: 'c_new',
                            title: 'Show harvest yield',
                            updated_at: '2026-12-24T12:10:00Z',
                        },
                        ...baseConversations,
                    ],
                    hasMoreConversations: true,
                    activeConversationId: 'c_new',
                    messages: [
                        {
                            id: 'u-1',
                            role: 'user',
                            content: 'Show harvest yield',
                            attachments: [],
                            tool_calls: [],
                        },
                        {
                            id: 'a-1',
                            role: 'assistant',
                            content: 'Here is your yield summary.',
                            attachments: [],
                            tool_calls: [],
                        },
                    ],
                    pendingApprovals: [],
                    followUpSuggestions: [],
                    starterPrompts: [],
                }),
                {
                    status: 200,
                    headers: { 'Content-Type': 'application/json' },
                },
            );
        }

        if (
            method === 'GET' &&
            url === '/test-farm/assistant/conversations/c_new/suggestions'
        ) {
            return new Response(JSON.stringify({ suggestions: [] }), {
                status: 200,
                headers: { 'Content-Type': 'application/json' },
            });
        }

        if (method === 'POST' && url === '/test-farm/assistant/messages') {
            created = true;
            const encoder = new TextEncoder();
            const stream = new globalThis.ReadableStream({
                start(controller) {
                    controller.enqueue(
                        encoder.encode(
                            'data: {"type":"conversation","conversation_id":"c_new"}\n\n',
                        ),
                    );
                    controller.enqueue(
                        encoder.encode(
                            'data: {"type":"text_delta","delta":"Here is your yield summary."}\n\n',
                        ),
                    );
                    controller.enqueue(encoder.encode('data: [DONE]\n\n'));
                    controller.close();
                },
            });

            return new Response(stream, {
                status: 200,
                headers: { 'Content-Type': 'text/event-stream' },
            });
        }

        if (
            method === 'GET' &&
            url === '/test-farm/assistant/conversations?q=harvest&limit=20'
        ) {
            searchCalls += 1;
            const rows = created
                ? [
                      {
                          id: 'c_new',
                          title: 'Show harvest yield',
                          updated_at: '2026-12-24T12:10:00Z',
                      },
                      {
                          id: 'c9',
                          title: 'Harvest plan',
                          updated_at: '2026-12-20T12:00:00Z',
                      },
                  ]
                : [
                      {
                          id: 'c9',
                          title: 'Harvest plan',
                          updated_at: '2026-12-20T12:00:00Z',
                      },
                  ];

            return new Response(
                JSON.stringify({ conversations: rows, hasMore: false }),
                {
                    status: 200,
                    headers: { 'Content-Type': 'application/json' },
                },
            );
        }

        throw new Error(`Unexpected URL: ${method} ${url}`);
    };

    try {
        let hook = runner.render();
        runner.flushEffects();

        await hook.loadHistory();
        hook = runner.render();
        runner.flushEffects();

        hook.setConversationSearchQuery('harvest');
        hook = runner.render();
        runner.flushEffects();
        await new Promise((resolve) => setTimeout(resolve, 350));

        hook = runner.render();
        assert.equal(searchCalls, 1);
        assert.deepEqual(
            hook.displayedConversations.map((c) => c.id),
            ['c9'],
        );

        // Selecting an existing conversation with unchanged history does not rerun server search.
        await hook.selectConversation('c9');
        hook = runner.render();
        runner.flushEffects();
        await new Promise((resolve) => setTimeout(resolve, 350));
        hook = runner.render();
        assert.equal(searchCalls, 1);
        assert.deepEqual(
            hook.displayedConversations.map((c) => c.id),
            ['c9'],
        );

        // Creating a new matching conversation refreshes the active search after post-stream loadHistory.
        hook.startNewConversation();
        hook = runner.render();
        await hook.sendPrompt('Show harvest yield');
        hook = runner.render();
        runner.flushEffects();
        await new Promise((resolve) => setTimeout(resolve, 360));

        hook = runner.render();
        assert.equal(searchCalls, 2);
        assert.deepEqual(
            hook.displayedConversations.map((c) => c.id),
            ['c_new', 'c9'],
        );
    } finally {
        runner.unmount();
        globalThis.fetch = origFetch;
        globalThis.document = origDocument;
    }
});

test('useFarmwellAssistant surfaces failed server searches and retries cleanly', async () => {
    const { useFarmwellAssistant } = await server.ssrLoadModule(
        '/resources/js/hooks/useFarmwellAssistant.ts',
    );
    const pageValue = {
        props: {
            auth: { user: { id: 1, name: 'Test Owner' } },
            currentTeam: { id: 1, name: 'Test Farm', slug: 'test-farm' },
            currentTeamFeatures: { plan: { allowsAssistant: true } },
            platformAccess: null,
            platformImpersonation: null,
        },
    };
    const runner = createHookRunner(() => useFarmwellAssistant(), {
        pageValue,
        trackEffectDeps: true,
    });

    const origFetch = globalThis.fetch;
    const origDocument = globalThis.document;
    globalThis.document = { cookie: '' };

    let searchAttempt = 0;

    globalThis.fetch = async (input, init) => {
        const method = init?.method ?? 'GET';
        const url = String(input);

        if (method === 'GET' && url === '/test-farm/assistant') {
            return new Response(
                JSON.stringify({
                    conversations: [
                        {
                            id: 'c1',
                            title: 'Alpha feed',
                            updated_at: '2026-12-24T12:00:00Z',
                        },
                    ],
                    hasMoreConversations: true,
                    activeConversationId: 'c1',
                    messages: [],
                    pendingApprovals: [],
                    followUpSuggestions: [],
                    starterPrompts: [],
                }),
                {
                    status: 200,
                    headers: { 'Content-Type': 'application/json' },
                },
            );
        }

        if (
            method === 'GET' &&
            url === '/test-farm/assistant/conversations?q=harvest&limit=20'
        ) {
            searchAttempt += 1;

            if (searchAttempt === 1) {
                return new Response(
                    JSON.stringify({ message: 'Too many requests.' }),
                    {
                        status: 429,
                        headers: { 'Content-Type': 'application/json' },
                    },
                );
            }

            if (searchAttempt === 2) {
                throw new Error('Network down');
            }

            return new Response(
                JSON.stringify({
                    conversations: [
                        {
                            id: 'c9',
                            title: 'Harvest report',
                            updated_at: '2026-12-20T12:00:00Z',
                        },
                    ],
                    hasMore: true,
                }),
                {
                    status: 200,
                    headers: { 'Content-Type': 'application/json' },
                },
            );
        }

        throw new Error(`Unexpected URL: ${method} ${url}`);
    };

    try {
        let hook = runner.render();
        runner.flushEffects();

        await hook.loadHistory();
        hook = runner.render();
        runner.flushEffects();

        // 1. HTTP 429 surfaces throttle error instead of pretending search completed empty.
        hook.setConversationSearchQuery('harvest');
        hook = runner.render();
        runner.flushEffects();
        await new Promise((resolve) => setTimeout(resolve, 350));

        hook = runner.render();
        assert.equal(hook.searchingConversations, false);
        assert.match(hook.conversationSearchError ?? '', /Too many search/);
        assert.equal(hook.displayedHasMore, false);

        // 2. Retry hitting network failure surfaces generic search error.
        hook.retryConversationSearch();
        hook = runner.render();
        runner.flushEffects();
        await new Promise((resolve) => setTimeout(resolve, 350));

        hook = runner.render();
        assert.equal(hook.searchingConversations, false);
        assert.equal(
            hook.conversationSearchError,
            'Unable to search all conversations right now.',
        );

        // 3. Retry succeeding clears the error and restores server search results + pagination.
        hook.retryConversationSearch();
        hook = runner.render();
        runner.flushEffects();
        await new Promise((resolve) => setTimeout(resolve, 350));

        hook = runner.render();
        assert.equal(hook.searchingConversations, false);
        assert.equal(hook.conversationSearchError, null);
        assert.deepEqual(
            hook.displayedConversations.map((c) => c.id),
            ['c9'],
        );
        assert.equal(hook.displayedHasMore, true);
    } finally {
        runner.unmount();
        globalThis.fetch = origFetch;
        globalThis.document = origDocument;
    }
});

test('Batch 3 pure helpers handle message timestamps, internal hrefs, formula-safe CSV/TSV export, and dictation', () => {
    const now = new Date(2026, 11, 24, 15, 30, 0);
    const todayIso = new Date(2026, 11, 24, 9, 15, 0).toISOString();
    const yesterdayIso = new Date(2026, 11, 23, 18, 0, 0).toISOString();
    const sameYearIso = new Date(2026, 9, 5, 12, 0, 0).toISOString();
    const priorYearIso = new Date(2025, 0, 12, 12, 0, 0).toISOString();

    assert.equal(messageDayKey(todayIso), '2026-12-24');
    assert.equal(messageDayKey(null), null);
    assert.equal(messageDayKey('not-a-date'), null);

    assert.equal(formatMessageDayDivider(todayIso, now), 'Today');
    assert.equal(formatMessageDayDivider(yesterdayIso, now), 'Yesterday');
    assert.match(formatMessageDayDivider(sameYearIso, now) ?? '', /Oct\s*5/);
    assert.doesNotMatch(
        formatMessageDayDivider(sameYearIso, now) ?? '',
        /2026/,
    );
    assert.match(formatMessageDayDivider(priorYearIso, now) ?? '', /2025/);
    assert.equal(formatMessageDayDivider('invalid', now), null);

    assert.ok(formatMessageTime(todayIso).length > 0);
    assert.equal(formatMessageTime(null), '');
    assert.equal(formatMessageTime('invalid'), '');

    assert.equal(isInternalAppHref('/test-farm/dashboard'), true);
    assert.equal(isInternalAppHref('/test-farm/cycles/1?tab=logs#top'), true);
    assert.equal(isInternalAppHref('/test-farm/field-diary/exports'), true);
    assert.equal(
        isInternalAppHref('/test-farm/finance/budgets/5/exports'),
        true,
    );
    assert.equal(isInternalAppHref('/test-farm/harvests/exports'), true);
    assert.equal(
        isInternalAppHref('/test-farm/investor-portal/7/statements'),
        true,
    );
    assert.equal(
        isInternalAppHref('/test-farm/assistant?conversation_id=abc'),
        true,
    );
    assert.equal(isInternalAppHref('//evil.example/path'), false);
    assert.equal(isInternalAppHref('https://example.com/page'), false);
    assert.equal(
        isInternalAppHref('/test-farm/assistant/messages/m1/attachments/0'),
        false,
    );
    assert.equal(isInternalAppHref('/test-farm/field-diary/exports/42'), false);
    assert.equal(
        isInternalAppHref('/test-farm/field-diary/exports/42?download=1'),
        false,
    );
    assert.equal(
        isInternalAppHref('/test-farm/finance/budgets/5/exports/42'),
        false,
    );
    assert.equal(
        isInternalAppHref('/test-farm/finance/budgets/5/exports/42/download'),
        false,
    );
    assert.equal(isInternalAppHref('/test-farm/harvests/exports/12'), false);
    assert.equal(
        isInternalAppHref('/test-farm/harvests/sales/exports/12'),
        false,
    );
    assert.equal(
        isInternalAppHref('/test-farm/harvests/distributions/exports/12'),
        false,
    );
    assert.equal(
        isInternalAppHref('/test-farm/investor-portal/7/statements/99'),
        false,
    );
    assert.equal(
        isInternalAppHref('/test-farm/farms/1/production-cycles/2/summary-pdf'),
        false,
    );
    assert.equal(isInternalAppHref('/platform/ai-usage/export'), false);
    assert.equal(isInternalAppHref('/test-farm/evidence/15'), false);
    assert.equal(
        isInternalAppHref('/test-farm/finance/evidence/15?variant=thumb'),
        false,
    );
    assert.equal(isInternalAppHref('/test-farm/investor-evidence/15'), false);
    assert.equal(isInternalAppHref('/storage/private/local/report'), false);
    assert.equal(isInternalAppHref('/test-farm/reports/summary.pdf'), false);
    assert.equal(isInternalAppHref('/test-farm/exports/data.csv?dl=1'), false);
    assert.equal(isInternalAppHref('/test-farm/exports/data.xlsx?dl=1'), false);

    assert.equal(
        stripInlineMarkdownForExport('**Feed** [Cycle 1](/test-farm/cycles/1)'),
        'Feed Cycle 1',
    );
    assert.equal(neutralizeSpreadsheetCell('=SUM(A1:A2)'), "'=SUM(A1:A2)");
    assert.equal(neutralizeSpreadsheetCell('+1+2'), "'+1+2");
    assert.equal(neutralizeSpreadsheetCell('@cmd'), "'@cmd");
    assert.equal(neutralizeSpreadsheetCell('-cmd'), "'-cmd");
    assert.equal(neutralizeSpreadsheetCell('-1,250.50'), '-1,250.50');
    assert.equal(neutralizeSpreadsheetCell('-12%'), '-12%');

    const csv = serializeMarkdownTableToCsv(
        ['Item', 'Notes', 'Delta'],
        [
            {
                cells: [
                    '[Feed, Layer](/test-farm/expenses)',
                    '=HYPERLINK("http://x")',
                    '-1,250.50',
                ],
            },
            { cells: ['Quoted "item"', 'line\nbreak', '+200'] },
        ],
    );
    assert.equal(
        csv,
        [
            'Item,Notes,Delta',
            '"Feed, Layer","\'=HYPERLINK(""http://x"")",-1,250.50'.replace(
                ',-1,250.50',
                ',"-1,250.50"',
            ),
            '"Quoted ""item""","line\nbreak",\'+200',
        ].join('\r\n'),
    );

    const tsv = serializeMarkdownTableToTsv(
        ['Item', 'Formula'],
        [{ cells: ['**Broilers**', '=1+1'] }],
    );
    assert.equal(tsv, "Item\tFormula\nBroilers\t'=1+1");

    assert.equal(mergeDictationTranscript('', 'Hello world'), 'Hello world');
    assert.equal(
        mergeDictationTranscript('Check feed', 'costs'),
        'Check feed costs',
    );
    assert.equal(
        mergeDictationTranscript('Check feed ', 'costs'),
        'Check feed costs',
    );
    assert.equal(mergeDictationTranscript('Existing', '   '), 'Existing');

    assert.equal(mapVoiceDictationError('aborted'), null);
    assert.match(mapVoiceDictationError('no-speech') ?? '', /No speech/);
    assert.match(
        mapVoiceDictationError('not-allowed') ?? '',
        /Microphone access/,
    );
    assert.match(
        mapVoiceDictationError('audio-capture') ?? '',
        /No microphone/,
    );
    assert.match(mapVoiceDictationError('network') ?? '', /internet/);
    assert.match(mapVoiceDictationError('other') ?? '', /stopped unexpectedly/);
});

test('AssistantMessageContent and AssistantInlineTokens render internal links, table actions, column-0 links, and code headers', async () => {
    const { AssistantMessageContent } = await server.ssrLoadModule(
        '/resources/js/components/assistant/AssistantMessageContent.tsx',
    );

    const markdown = [
        '| Cycle | Total |',
        '|---|---:|',
        '| [Cycle A](/test-farm/cycles/1) | ₦50,000 |',
        '',
        'See [Dashboard](/test-farm/dashboard), [Exports Page](/test-farm/field-diary/exports), [Activity Export](/test-farm/field-diary/exports/42), [Receipt](/test-farm/assistant/messages/m1/attachments/0), and [Docs](https://example.com/docs).',
        '',
        '```sql',
        'SELECT * FROM expenses LIMIT 5;',
        '```',
        '',
        '```',
        'plain snippet',
        '```',
    ].join('\n');

    const html = renderToString(
        h(AssistantMessageContent, { content: markdown }),
    );

    assert.match(html, /data-testid="assistant-table-copy"/);
    assert.match(html, /data-testid="assistant-table-csv"/);
    assert.match(html, /role="region"/);
    assert.match(html, /tabindex="0"/);

    // Table column 0 internal link rendered without target="_blank".
    const cycleLinkMatch = html.match(
        /<a[^>]*href="\/test-farm\/cycles\/1"[^>]*>/,
    );
    assert.ok(cycleLinkMatch, 'expected column-0 internal link to render');
    assert.doesNotMatch(cycleLinkMatch[0], /target="_blank"/);

    const dashboardLinkMatch = html.match(
        /<a[^>]*href="\/test-farm\/dashboard"[^>]*>/,
    );
    assert.ok(dashboardLinkMatch, 'expected internal dashboard link to render');
    assert.doesNotMatch(dashboardLinkMatch[0], /target="_blank"/);

    const exportsIndexMatch = html.match(
        /<a[^>]*href="\/test-farm\/field-diary\/exports"[^>]*>/,
    );
    assert.ok(
        exportsIndexMatch,
        'expected internal exports index link to render',
    );
    assert.doesNotMatch(exportsIndexMatch[0], /target="_blank"/);

    const exportDownloadMatch = html.match(
        /<a[^>]*href="\/test-farm\/field-diary\/exports\/42"[^>]*>/,
    );
    assert.ok(exportDownloadMatch, 'expected export download link to render');
    assert.match(exportDownloadMatch[0], /target="_blank"/);
    assert.match(exportDownloadMatch[0], /rel="noopener noreferrer"/);

    // Attachment and external links open in a new tab with rel="noopener noreferrer".
    const attachmentLinkMatch = html.match(
        /<a[^>]*href="\/test-farm\/assistant\/messages\/m1\/attachments\/0"[^>]*>/,
    );
    assert.ok(attachmentLinkMatch, 'expected attachment link to render');
    assert.match(attachmentLinkMatch[0], /target="_blank"/);
    assert.match(attachmentLinkMatch[0], /rel="noopener noreferrer"/);

    const externalLinkMatch = html.match(
        /<a[^>]*href="https:\/\/example\.com\/docs"[^>]*>/,
    );
    assert.ok(externalLinkMatch, 'expected external link to render');
    assert.match(externalLinkMatch[0], /target="_blank"/);
    assert.match(externalLinkMatch[0], /rel="noopener noreferrer"/);

    // Code blocks render language header and copy button.
    const codeBlockMatches = html.match(/data-testid="assistant-code-block"/g);
    assert.equal(codeBlockMatches?.length, 2);
    const codeCopyMatches = html.match(/data-testid="assistant-code-copy"/g);
    assert.equal(codeCopyMatches?.length, 2);
    assert.match(html, />sql</);
    assert.match(html, />code</);
    assert.match(html, /aria-label="Copy sql code"/);
    assert.match(html, /aria-label="Copy code"/);
});

test('AssistantMessageList renders day dividers, timestamps, and lightbox button thumbnails for images', async () => {
    const { AssistantMessageList } = await server.ssrLoadModule(
        '/resources/js/components/assistant/AssistantMessageList.tsx',
    );

    const now = new Date();
    const yesterday = new Date(
        now.getFullYear(),
        now.getMonth(),
        now.getDate() - 1,
        10,
        30,
    ).toISOString();
    const today = new Date(
        now.getFullYear(),
        now.getMonth(),
        now.getDate(),
        14,
        15,
    ).toISOString();

    const html = renderToString(
        h(AssistantMessageList, {
            messages: [
                {
                    id: 'm1',
                    role: 'user',
                    content: 'Uploaded receipt and summary PDF.',
                    created_at: yesterday,
                    attachments: [
                        {
                            index: 0,
                            name: 'feed-receipt.jpg',
                            kind: 'image',
                            url: '/test-farm/assistant/messages/m1/attachments/0',
                        },
                        {
                            index: 1,
                            name: 'invoice.pdf',
                            kind: 'document',
                            url: '/test-farm/assistant/messages/m1/attachments/1',
                        },
                    ],
                    tool_calls: [],
                },
                {
                    id: 'm2',
                    role: 'assistant',
                    content: 'Recorded your receipt details.',
                    created_at: today,
                    attachments: [],
                    tool_calls: [],
                },
            ],
            pendingApprovals: [],
            approvalChoices: new Map(),
            starterPrompts: [],
            followUpSuggestions: [],
            loadingHistory: false,
            loadingSuggestions: false,
            streaming: false,
            errorMessage: null,
            copiedMessageId: null,
            onSelectPrompt: () => {},
            onCopyMessage: () => {},
            onResolveApproval: () => {},
            onClearApproval: () => {},
            onSelectClarificationWorkspace: () => {},
            onSwitchWorkspace: () => {},
        }),
    );

    const dividerMatches = html.match(/data-testid="assistant-day-divider"/g);
    assert.equal(dividerMatches?.length, 2);
    assert.match(html, /aria-label="Yesterday"/);
    assert.match(html, /aria-label="Today"/);

    const timeMatches = html.match(/data-testid="assistant-message-time"/g);
    assert.equal(timeMatches?.length, 2);
    assert.match(html, /<time datetime="/i);

    // Image attachment renders a lightbox button thumbnail, not a target="_blank" link.
    assert.match(html, /<button[^>]*data-testid="assistant-image-thumbnail"/);
    assert.match(html, /aria-label="View feed-receipt\.jpg"/);
    assert.doesNotMatch(
        html,
        /<a[^>]*href="\/test-farm\/assistant\/messages\/m1\/attachments\/0"/,
    );

    // PDF attachment keeps direct new-tab download link.
    const pdfLinkMatch = html.match(
        /<a[^>]*href="\/test-farm\/assistant\/messages\/m1\/attachments\/1"[^>]*>/,
    );
    assert.ok(pdfLinkMatch, 'expected PDF attachment link to render');
    assert.match(pdfLinkMatch[0], /target="_blank"/);
    assert.match(pdfLinkMatch[0], /rel="noopener noreferrer"/);
});

test('AssistantLauncher renders closed quick drawer trigger and respects eligibility guards', async () => {
    const { AssistantLauncher } = await server.ssrLoadModule(
        '/resources/js/components/shell/AssistantLauncher.tsx',
    );
    await server.ssrLoadModule(
        '/resources/js/components/assistant/AssistantQuickDrawer.tsx',
    );

    const renderLauncher = async ({
        component = 'Dashboard',
        allowsAssistant = true,
        platformAccess = null,
    } = {}) =>
        createInertiaApp({
            page: {
                component,
                url: '/test-farm/dashboard',
                props: {
                    auth: { user: { id: 1, name: 'Farm Owner' } },
                    platformAccess,
                    platformImpersonation: null,
                    currentTeam: {
                        id: 1,
                        name: 'Test Farm',
                        slug: 'test-farm',
                    },
                    currentTeamFeatures: {
                        plan: { allowsAssistant },
                    },
                },
                clearHistory: false,
                encryptHistory: false,
            },
            resolve: () => () => h(AssistantLauncher),
            setup: ({ App, props }) => h(App, props),
            render: renderToString,
        });

    const openTriggerPage = await renderLauncher();
    assert.match(openTriggerPage.body, /data-testid="open-farmwell-assistant"/);
    assert.match(openTriggerPage.body, /aria-label="Ask Farmwell"/);
    assert.match(openTriggerPage.body, /aria-expanded="false"/);
    assert.doesNotMatch(
        openTriggerPage.body,
        /data-testid="assistant-quick-drawer"/,
    );

    const assistantPage = await renderLauncher({
        component: 'assistant/Index',
    });
    assert.doesNotMatch(
        assistantPage.body,
        /data-testid="open-farmwell-assistant"/,
    );

    const starterPage = await renderLauncher({ allowsAssistant: false });
    assert.doesNotMatch(
        starterPage.body,
        /data-testid="open-farmwell-assistant"/,
    );

    const adminPage = await renderLauncher({
        platformAccess: { team_name: 'Test Farm' },
    });
    assert.doesNotMatch(
        adminPage.body,
        /data-testid="open-farmwell-assistant"/,
    );

    assert.equal(
        buildConversationPageUrl(
            routes.assistant.index('test-farm'),
            'test-farm',
            'conv-42',
        ),
        '/test-farm/assistant?conversation_id=conv-42',
    );
});

test('useVoiceDictation aborts and invalidates active recognition on unmount and when disabled', async () => {
    const { useVoiceDictation } = await server.ssrLoadModule(
        '/resources/js/hooks/useVoiceDictation.ts',
    );

    const instances = [];

    class FakeSpeechRecognition {
        constructor() {
            this.lang = '';
            this.interimResults = false;
            this.continuous = false;
            this.onresult = null;
            this.onerror = null;
            this.onend = null;
            this.aborted = false;
            this.stopped = false;
            instances.push(this);
        }

        start() {}

        stop() {
            this.stopped = true;
        }

        abort() {
            this.aborted = true;
        }
    }

    const origWindow = globalThis.window;
    globalThis.window = { SpeechRecognition: FakeSpeechRecognition };

    try {
        const transcripts = [];
        const runner = createHookRunner((opts) => useVoiceDictation(opts), {
            trackEffectDeps: true,
        });

        let hook = runner.render({
            value: 'Farm A draft',
            disabled: false,
            onTranscript: (next) => transcripts.push(next),
        });
        runner.flushEffects();
        assert.equal(hook.isSupported, true);

        hook.start();
        hook = runner.render({
            value: 'Farm A draft',
            disabled: false,
            onTranscript: (next) => transcripts.push(next),
        });
        runner.flushEffects();
        assert.equal(hook.isListening, true);
        assert.equal(instances.length, 1);

        const firstRecognition = instances[0];
        const savedFirstOnResult = firstRecognition.onresult;
        assert.equal(typeof savedFirstOnResult, 'function');

        savedFirstOnResult({
            results: [[{ transcript: 'feed cost' }]],
        });
        assert.deepEqual(transcripts, ['Farm A draft feed cost']);

        // Unmount (e.g. composer remounts on workspace switch): detaches handlers and aborts.
        runner.unmount();
        assert.equal(firstRecognition.aborted, true);
        assert.equal(firstRecognition.onresult, null);
        assert.equal(firstRecognition.onerror, null);
        assert.equal(firstRecognition.onend, null);

        // Even invoking a retained onresult reference after unmount must not overwrite the draft.
        savedFirstOnResult({
            results: [[{ transcript: 'stale farm A text' }]],
        });
        assert.deepEqual(transcripts, ['Farm A draft feed cost']);

        // Toggling disabled=true while listening detaches onresult/onerror, aborts, ignores late results, and clears listening on onend.
        const disabledTranscripts = [];
        const runner2 = createHookRunner((opts) => useVoiceDictation(opts), {
            trackEffectDeps: true,
        });
        let hook2 = runner2.render({
            value: 'Current draft',
            disabled: false,
            onTranscript: (next) => disabledTranscripts.push(next),
        });
        runner2.flushEffects();
        hook2.start();

        const secondRecognition = instances[1];
        const savedSecondOnResult = secondRecognition.onresult;
        assert.equal(typeof savedSecondOnResult, 'function');

        hook2 = runner2.render({
            value: 'Current draft',
            disabled: true,
            onTranscript: (next) => disabledTranscripts.push(next),
        });
        runner2.flushEffects();

        assert.equal(secondRecognition.aborted, true);
        assert.equal(secondRecognition.onresult, null);
        assert.equal(secondRecognition.onerror, null);
        assert.equal(typeof secondRecognition.onend, 'function');

        savedSecondOnResult({
            results: [[{ transcript: 'late result' }]],
        });
        assert.deepEqual(disabledTranscripts, []);

        secondRecognition.onend();
        hook2 = runner2.render({
            value: 'Current draft',
            disabled: true,
            onTranscript: (next) => disabledTranscripts.push(next),
        });
        assert.equal(hook2.isListening, false);
        runner2.unmount();
    } finally {
        globalThis.window = origWindow;
    }
});

test('AssistantQuickDrawerBody deduplicates composer file drops and keys AssistantComposer by workspace like AssistantIndex', async () => {
    const { AssistantQuickDrawerBody } = await server.ssrLoadModule(
        '/resources/js/components/assistant/AssistantQuickDrawer.tsx',
    );
    const { AssistantComposer } = await server.ssrLoadModule(
        '/resources/js/components/assistant/AssistantComposer.tsx',
    );
    const { default: AssistantIndex } = await server.ssrLoadModule(
        '/resources/js/pages/assistant/Index.tsx',
    );

    const findElement = (node, predicate) => {
        if (!node || typeof node !== 'object') {
            return null;
        }

        if (Array.isArray(node)) {
            for (const item of node) {
                const found = findElement(item, predicate);

                if (found) {
                    return found;
                }
            }

            return null;
        }

        if (predicate(node)) {
            return node;
        }

        return findElement(node.props?.children, predicate);
    };

    const pageValue = {
        props: {
            auth: { user: { id: 1, name: 'Farm Owner' } },
            platformAccess: null,
            platformImpersonation: null,
            currentTeam: {
                id: 1,
                name: 'Test Farm',
                slug: 'test-farm',
            },
            currentTeamFeatures: {
                plan: { allowsAssistant: true },
            },
        },
    };

    const origFetch = globalThis.fetch;
    globalThis.fetch = async () =>
        new Response(
            JSON.stringify({
                conversations: [],
                messages: [],
                pending_approvals: [],
                starter_prompts: [],
                workspaces: [
                    { id: 1, name: 'Test Farm', slug: 'test-farm' },
                    { id: 2, name: 'North Farm', slug: 'north-farm' },
                ],
                has_more: false,
            }),
            { status: 200, headers: { 'Content-Type': 'application/json' } },
        );

    try {
        const drawerRunner = createHookRunner(
            () => AssistantQuickDrawerBody({ onClose: () => {} }),
            { pageValue, collectEffects: true },
        );
        let drawerTree = drawerRunner.render();

        const outerDropDiv = findElement(
            drawerTree,
            (el) => el.type === 'div' && typeof el.props?.onDrop === 'function',
        );
        const drawerComposerEl = findElement(
            drawerTree,
            (el) => el.type === AssistantComposer,
        );

        assert.ok(outerDropDiv, 'expected drawer outer drop container');
        assert.ok(drawerComposerEl, 'expected drawer AssistantComposer');
        assert.equal(drawerComposerEl.key, 'test-farm');

        const composerRunner = createHookRunner(
            (props) => AssistantComposer(props),
            { pageValue },
        );
        const composerForm = composerRunner.render(drawerComposerEl.props);
        assert.equal(composerForm.type, 'form');
        assert.equal(typeof composerForm.props?.onDrop, 'function');

        const receiptFile = new globalThis.File(
            ['png-bytes'],
            'feed-receipt.png',
            {
                type: 'image/png',
            },
        );
        const bubbledDropEvent = {
            defaultPrevented: false,
            preventDefault() {
                this.defaultPrevented = true;
            },
            dataTransfer: {
                types: ['Files'],
                files: [receiptFile],
            },
        };

        // Simulate bubbling from composer <form onDrop> to drawer outer <div onDrop>.
        composerForm.props.onDrop(bubbledDropEvent);
        assert.equal(bubbledDropEvent.defaultPrevented, true);
        outerDropDiv.props.onDrop(bubbledDropEvent);

        drawerTree = drawerRunner.render();
        const afterBubbledComposer = findElement(
            drawerTree,
            (el) => el.type === AssistantComposer,
        );
        assert.equal(afterBubbledComposer.props.pendingAttachments.length, 1);

        // Fresh drop directly on the drawer outside the composer still adds the file once.
        const directDropEvent = {
            defaultPrevented: false,
            preventDefault() {
                this.defaultPrevented = true;
            },
            dataTransfer: {
                types: ['Files'],
                files: [
                    new globalThis.File(['png-bytes-2'], 'second-receipt.png', {
                        type: 'image/png',
                    }),
                ],
            },
        };
        const latestOuterDropDiv = findElement(
            drawerTree,
            (el) => el.type === 'div' && typeof el.props?.onDrop === 'function',
        );
        latestOuterDropDiv.props.onDrop(directDropEvent);
        assert.equal(directDropEvent.defaultPrevented, true);

        drawerTree = drawerRunner.render();
        const afterDirectComposer = findElement(
            drawerTree,
            (el) => el.type === AssistantComposer,
        );
        assert.equal(afterDirectComposer.props.pendingAttachments.length, 2);

        // Verify workspace switch updates the composer key so React remounts AssistantComposer.
        const selectEl = findElement(
            drawerTree,
            (el) => typeof el.props?.onValueChange === 'function',
        );

        if (selectEl) {
            selectEl.props.onValueChange('north-farm');
            drawerTree = drawerRunner.render();
            const switchedComposer = findElement(
                drawerTree,
                (el) => el.type === AssistantComposer,
            );
            assert.equal(switchedComposer.key, 'north-farm');
        } else {
            // Workspaces populate after loadHistory resolves; verify AssistantComposer key tracks activeTeam via onSelectClarificationWorkspace.
            const msgList = findElement(
                drawerTree,
                (el) => typeof el.props?.onSwitchWorkspace === 'function',
            );
            assert.ok(msgList, 'expected AssistantMessageList in drawer');
            msgList.props.onSwitchWorkspace({
                id: 2,
                name: 'North Farm',
                slug: 'north-farm',
            });
            drawerTree = drawerRunner.render();
            const switchedComposer = findElement(
                drawerTree,
                (el) => el.type === AssistantComposer,
            );
            assert.equal(switchedComposer.key, 'north-farm');
        }

        // Verify AssistantIndex also keys AssistantComposer by active workspace slug.
        const indexRunner = createHookRunner(
            () => AssistantIndex({ initialConversationId: null }),
            { pageValue, collectEffects: true },
        );
        const indexTree = indexRunner.render();
        const indexComposer = findElement(
            indexTree,
            (el) => el.type === AssistantComposer,
        );
        assert.ok(indexComposer, 'expected AssistantIndex AssistantComposer');
        assert.equal(indexComposer.key, 'test-farm');

        drawerRunner.unmount();
        indexRunner.unmount();
        composerRunner.unmount();
    } finally {
        globalThis.fetch = origFetch;
    }
});

test('pending attachment handoff preserves files across quick drawer expansion and clears on auth/TTL boundaries', async () => {
    const { AssistantQuickDrawerBody } = await server.ssrLoadModule(
        '/resources/js/components/assistant/AssistantQuickDrawer.tsx',
    );
    const { AssistantComposer } = await server.ssrLoadModule(
        '/resources/js/components/assistant/AssistantComposer.tsx',
    );
    const { default: AssistantIndex } = await server.ssrLoadModule(
        '/resources/js/pages/assistant/Index.tsx',
    );

    const findElement = (node, predicate) => {
        if (!node || typeof node !== 'object') {
            return null;
        }

        if (Array.isArray(node)) {
            for (const item of node) {
                const found = findElement(item, predicate);

                if (found) {
                    return found;
                }
            }

            return null;
        }

        if (predicate(node)) {
            return node;
        }

        return findElement(node.props?.children, predicate);
    };

    const origFetch = globalThis.fetch;
    const origDateNow = Date.now;
    const origWindow = globalThis.window;
    globalThis.window = {
        sessionStorage: null,
        location: {
            href: 'http://localhost/test-farm/assistant',
            pathname: '/test-farm/assistant',
            search: '',
            hash: '',
        },
        history: {
            state: null,
            replaceState() {},
        },
    };
    globalThis.fetch = async () =>
        new Response(
            JSON.stringify({
                conversations: [],
                messages: [],
                pending_approvals: [],
                starter_prompts: [],
                workspaces: [
                    { id: 1, name: 'Test Farm', slug: 'test-farm' },
                    { id: 2, name: 'North Farm', slug: 'north-farm' },
                ],
                has_more: false,
            }),
            { status: 200, headers: { 'Content-Type': 'application/json' } },
        );

    try {
        clearAssistantAttachmentsHandoff();

        const fileA = new globalThis.File(['bytes-a'], 'receipt-a.png', {
            type: 'image/png',
        });
        const scopeA = assistantDraftAuthScope({ userId: 1 });
        const scopeB = assistantDraftAuthScope({ userId: 2 });

        // Matching (teamSlug, authScope) consumes once and clears.
        stashAssistantAttachmentsHandoff('test-farm', scopeA, [fileA]);
        assert.deepEqual(
            consumeAssistantAttachmentsHandoff('north-farm', scopeA),
            [],
        );
        assert.deepEqual(
            consumeAssistantAttachmentsHandoff('test-farm', scopeA),
            [fileA],
        );
        assert.deepEqual(
            consumeAssistantAttachmentsHandoff('test-farm', scopeA),
            [],
        );

        // Mismatched authScope clears and returns empty.
        stashAssistantAttachmentsHandoff('test-farm', scopeA, [fileA]);
        assert.deepEqual(
            consumeAssistantAttachmentsHandoff('test-farm', scopeB),
            [],
        );
        assert.deepEqual(
            consumeAssistantAttachmentsHandoff('test-farm', scopeA),
            [],
        );

        // clearAssistantDrafts preserves matching authScope, clears different scope and unconditional clear.
        stashAssistantAttachmentsHandoff('test-farm', scopeA, [fileA]);
        clearAssistantDrafts(scopeA);
        assert.deepEqual(
            consumeAssistantAttachmentsHandoff('test-farm', scopeA),
            [fileA],
        );

        stashAssistantAttachmentsHandoff('test-farm', scopeA, [fileA]);
        clearAssistantDrafts(scopeB);
        assert.deepEqual(
            consumeAssistantAttachmentsHandoff('test-farm', scopeA),
            [],
        );

        stashAssistantAttachmentsHandoff('test-farm', scopeA, [fileA]);
        clearAssistantDrafts();
        assert.deepEqual(
            consumeAssistantAttachmentsHandoff('test-farm', scopeA),
            [],
        );

        // Expired handoff clears and returns empty.
        let nowMs = 1_000_000;
        Date.now = () => nowMs;
        stashAssistantAttachmentsHandoff('test-farm', scopeA, [fileA]);
        nowMs += 31_000;
        assert.deepEqual(
            consumeAssistantAttachmentsHandoff('test-farm', scopeA),
            [],
        );
        Date.now = origDateNow;

        // End-to-end drawer -> expand -> unmount -> full page mount handoff.
        const pageValue = {
            props: {
                auth: { user: { id: 1, name: 'Farm Owner' } },
                platformAccess: null,
                platformImpersonation: null,
                currentTeam: {
                    id: 1,
                    name: 'Test Farm',
                    slug: 'test-farm',
                },
                currentTeamFeatures: {
                    plan: { allowsAssistant: true },
                },
            },
        };

        let closeCount = 0;
        const drawerRunner = createHookRunner(
            () =>
                AssistantQuickDrawerBody({
                    onClose: () => {
                        closeCount += 1;
                    },
                }),
            { pageValue, trackEffectDeps: true },
        );
        let drawerTree = drawerRunner.render();
        drawerRunner.flushEffects();

        const drawerComposer = findElement(
            drawerTree,
            (el) => el.type === AssistantComposer,
        );
        assert.ok(drawerComposer, 'expected drawer AssistantComposer');

        const receiptFile = new globalThis.File(['img-bytes'], 'receipt.png', {
            type: 'image/png',
        });
        drawerComposer.props.onAddFiles([receiptFile]);
        drawerTree = drawerRunner.render();

        const expandLink = findElement(
            drawerTree,
            (el) => el.props?.['data-testid'] === 'assistant-drawer-expand',
        );
        assert.ok(expandLink, 'expected expand link in drawer');

        // Cmd+click neither closes drawer nor stashes attachments.
        expandLink.props.onClick({
            metaKey: true,
            ctrlKey: false,
            shiftKey: false,
            altKey: false,
            button: 0,
        });
        assert.equal(closeCount, 0);
        assert.deepEqual(
            consumeAssistantAttachmentsHandoff('test-farm', scopeA),
            [],
        );

        // Unmodified left-click stashes attachments and closes drawer.
        expandLink.props.onClick({
            metaKey: false,
            ctrlKey: false,
            shiftKey: false,
            altKey: false,
            button: 0,
        });
        assert.equal(closeCount, 1);
        drawerRunner.unmount();

        // Mounting full-page AssistantIndex consumes the stashed receipt with a fresh preview URL.
        const indexRunner = createHookRunner(
            () => AssistantIndex({ initialConversationId: null }),
            { pageValue, trackEffectDeps: true },
        );
        let indexTree = indexRunner.render();
        indexRunner.flushEffects();
        indexTree = indexRunner.render();

        const indexComposer = findElement(
            indexTree,
            (el) => el.type === AssistantComposer,
        );
        assert.ok(indexComposer, 'expected AssistantIndex AssistantComposer');
        assert.equal(indexComposer.props.pendingAttachments.length, 1);
        assert.equal(
            indexComposer.props.pendingAttachments[0].name,
            'receipt.png',
        );
        assert.ok(
            Boolean(indexComposer.props.pendingAttachments[0].previewUrl),
            'expected previewUrl to be regenerated on full page',
        );

        indexRunner.unmount();
    } finally {
        clearAssistantAttachmentsHandoff();
        Date.now = origDateNow;
        globalThis.fetch = origFetch;
        globalThis.window = origWindow;
    }
});

test('expanding quick drawer preserves new-conversation state and disables expand while streaming', async () => {
    const { AssistantQuickDrawerBody } = await server.ssrLoadModule(
        '/resources/js/components/assistant/AssistantQuickDrawer.tsx',
    );
    const { AssistantComposer } = await server.ssrLoadModule(
        '/resources/js/components/assistant/AssistantComposer.tsx',
    );
    const { AssistantMessageList } = await server.ssrLoadModule(
        '/resources/js/components/assistant/AssistantMessageList.tsx',
    );
    const { AssistantConversationList } = await server.ssrLoadModule(
        '/resources/js/components/assistant/AssistantConversationList.tsx',
    );
    const { default: AssistantIndex } = await server.ssrLoadModule(
        '/resources/js/pages/assistant/Index.tsx',
    );

    const findElement = (node, predicate) => {
        if (!node || typeof node !== 'object') {
            return null;
        }

        if (Array.isArray(node)) {
            for (const item of node) {
                const found = findElement(item, predicate);

                if (found) {
                    return found;
                }
            }

            return null;
        }

        if (predicate(node)) {
            return node;
        }

        return findElement(node.props?.children, predicate);
    };

    const flushMicrotasks = async () => {
        for (let i = 0; i < 6; i += 1) {
            await Promise.resolve();
        }

        await new Promise((resolve) => setTimeout(resolve, 15));
    };

    const origFetch = globalThis.fetch;
    const origWindow = globalThis.window;
    const origDocument = globalThis.document;
    const origRaf = globalThis.requestAnimationFrame;
    globalThis.requestAnimationFrame = (cb) => {
        cb(0);

        return 0;
    };
    globalThis.document = { cookie: '' };
    globalThis.window = {
        sessionStorage: null,
        location: {
            href: 'http://localhost/test-farm/assistant',
            pathname: '/test-farm/assistant',
            search: '',
            hash: '',
        },
        history: {
            state: null,
            replaceState() {},
        },
    };

    let abortStream = null;
    globalThis.fetch = async (input, init) => {
        const url = String(input);

        if (url.includes('/assistant/messages')) {
            return await new Promise((_, reject) => {
                abortStream = () => {
                    const err = new Error('Aborted');
                    err.name = 'AbortError';
                    reject(err);
                };
                init?.signal?.addEventListener('abort', abortStream);
            });
        }

        return new Response(
            JSON.stringify({
                conversations: [
                    {
                        id: 'conv-1',
                        title: 'Existing chat',
                        updated_at: '2026-12-24T10:00:00Z',
                    },
                ],
                hasMoreConversations: false,
                activeConversationId: 'conv-1',
                messages: [
                    {
                        id: 'm1',
                        role: 'user',
                        content: 'Old message',
                        attachments: [],
                        tool_calls: [],
                    },
                ],
                pendingApprovals: [],
                followUpSuggestions: [],
                starterPrompts: ['Check expenses'],
                availableWorkspaces: [
                    { id: 1, name: 'Test Farm', slug: 'test-farm' },
                ],
            }),
            { status: 200, headers: { 'Content-Type': 'application/json' } },
        );
    };

    const pageValue = {
        props: {
            auth: { user: { id: 1, name: 'Farm Owner' } },
            platformAccess: null,
            platformImpersonation: null,
            currentTeam: {
                id: 1,
                name: 'Test Farm',
                slug: 'test-farm',
            },
            currentTeamFeatures: {
                plan: { allowsAssistant: true },
            },
        },
    };

    try {
        // Pure helper allows zero-file new-conversation handoff.
        const scopeA = assistantDraftAuthScope({ userId: 1 });
        stashAssistantNavigationHandoff('test-farm', scopeA, {
            files: [],
            preserveNewConversation: true,
        });
        assert.deepEqual(
            consumeAssistantNavigationHandoff('test-farm', scopeA),
            { files: [], preserveNewConversation: true },
        );

        // Drawer loads existing conversation conv-1, user clicks New conversation, attaches file, expands.
        let closeCount = 0;
        const drawerRunner = createHookRunner(
            () =>
                AssistantQuickDrawerBody({
                    onClose: () => {
                        closeCount += 1;
                    },
                }),
            { pageValue, trackEffectDeps: true },
        );
        let drawerTree = drawerRunner.render();
        drawerRunner.flushEffects();
        await flushMicrotasks();
        drawerTree = drawerRunner.render();

        const loadedList = findElement(
            drawerTree,
            (el) => el.type === AssistantMessageList,
        );
        assert.equal(loadedList.props.messages.length, 1);

        const newChatBtn = findElement(
            drawerTree,
            (el) => el.props?.['aria-label'] === 'New conversation',
        );
        assert.ok(newChatBtn, 'expected New conversation button in drawer');
        newChatBtn.props.onClick();
        drawerTree = drawerRunner.render();

        const receiptFile = new globalThis.File(['img-bytes'], 'receipt.png', {
            type: 'image/png',
        });
        const drawerComposer = findElement(
            drawerTree,
            (el) => el.type === AssistantComposer,
        );
        drawerComposer.props.onAddFiles([receiptFile]);
        drawerTree = drawerRunner.render();

        const expandLink = findElement(
            drawerTree,
            (el) => el.props?.['data-testid'] === 'assistant-drawer-expand',
        );
        assert.ok(expandLink, 'expected expand link when not streaming');
        expandLink.props.onClick({
            metaKey: false,
            ctrlKey: false,
            shiftKey: false,
            altKey: false,
            button: 0,
        });
        assert.equal(closeCount, 1);
        drawerRunner.unmount();

        // Full-page AssistantIndex keeps conversations list, stays on blank new conversation, and restores receipt.
        const indexRunner = createHookRunner(
            () => AssistantIndex({ initialConversationId: null }),
            { pageValue, trackEffectDeps: true },
        );
        let indexTree = indexRunner.render();
        indexRunner.flushEffects();
        await flushMicrotasks();
        indexTree = indexRunner.render();

        const convList = findElement(
            indexTree,
            (el) => el.type === AssistantConversationList,
        );
        assert.ok(convList, 'expected AssistantConversationList');
        assert.equal(convList.props.conversations.length, 1);
        assert.equal(convList.props.conversations[0].id, 'conv-1');
        assert.equal(convList.props.activeConversationId, null);

        const indexMessages = findElement(
            indexTree,
            (el) => el.type === AssistantMessageList,
        );
        assert.equal(indexMessages.props.messages.length, 0);
        assert.deepEqual(indexMessages.props.starterPrompts, [
            'Check expenses',
        ]);

        const indexComposer = findElement(
            indexTree,
            (el) => el.type === AssistantComposer,
        );
        assert.equal(indexComposer.props.pendingAttachments.length, 1);
        assert.equal(
            indexComposer.props.pendingAttachments[0].name,
            'receipt.png',
        );
        indexRunner.unmount();

        // While streaming, expand control renders as a disabled button with no href.
        const streamDrawer = createHookRunner(
            () =>
                AssistantQuickDrawerBody({
                    onClose: () => {
                        throw new Error('must not close while streaming');
                    },
                }),
            { pageValue, trackEffectDeps: true },
        );
        let streamTree = streamDrawer.render();
        streamRunnerFlush(streamDrawer);
        await flushMicrotasks();
        streamTree = streamDrawer.render();

        const streamComposer = findElement(
            streamTree,
            (el) => el.type === AssistantComposer,
        );
        streamComposer.props.onChange('Hello farm assistant');
        streamTree = streamDrawer.render();
        const readyComposer = findElement(
            streamTree,
            (el) => el.type === AssistantComposer,
        );
        readyComposer.props.onSubmit();
        await flushMicrotasks();
        streamTree = streamDrawer.render();

        const disabledExpand = findElement(
            streamTree,
            (el) => el.props?.['data-testid'] === 'assistant-drawer-expand',
        );
        assert.ok(disabledExpand, 'expected expand control while streaming');
        assert.equal(disabledExpand.props.disabled, true);
        assert.equal(disabledExpand.props.href, undefined);

        streamDrawer.unmount();
    } finally {
        clearAssistantAttachmentsHandoff();
        abortStream?.();
        globalThis.requestAnimationFrame = origRaf;
        globalThis.fetch = origFetch;
        globalThis.window = origWindow;
        globalThis.document = origDocument;
    }

    function streamRunnerFlush(runner) {
        runner.flushEffects();
    }
});

test('useFarmwellAssistant reloads currentTeamFeatures after completed Starter read-only turns and 403 responses', async () => {
    const { useFarmwellAssistant } = await server.ssrLoadModule(
        '/resources/js/hooks/useFarmwellAssistant.ts',
    );
    const { router } = await server.ssrLoadModule('@inertiajs/react');
    const origReload = router.reload;
    const origFetch = globalThis.fetch;
    const origWindow = globalThis.window;
    const origDocument = globalThis.document;
    const origRaf = globalThis.requestAnimationFrame;

    const reloadCalls = [];
    let messageMode = 'stream';

    globalThis.requestAnimationFrame = (cb) => {
        cb(0);

        return 0;
    };
    globalThis.document = { cookie: '' };
    globalThis.window = {
        sessionStorage: null,
        location: {
            href: 'http://localhost/starter-farm/assistant',
            pathname: '/starter-farm/assistant',
            search: '',
            hash: '',
        },
        history: {
            state: null,
            replaceState() {},
        },
    };
    router.reload = (opts) => {
        reloadCalls.push(opts ?? null);
    };
    globalThis.fetch = async (input) => {
        const url = String(input);

        if (url.includes('/assistant/messages')) {
            if (messageMode === 'forbidden') {
                return new Response(
                    JSON.stringify({ message: 'Monthly prompt limit reached.' }),
                    {
                        status: 403,
                        headers: { 'Content-Type': 'application/json' },
                    },
                );
            }

            const encoder = new TextEncoder();
            const stream = new globalThis.ReadableStream({
                start(controller) {
                    controller.enqueue(
                        encoder.encode(
                            'data: {"type":"conversation","conversation_id":"conv-starter"}\n\n',
                        ),
                    );
                    controller.enqueue(
                        encoder.encode(
                            'data: {"type":"text_delta","text":"All good."}\n\n',
                        ),
                    );
                    controller.enqueue(encoder.encode('data: [DONE]\n\n'));
                    controller.close();
                },
            });

            return new Response(stream, {
                status: 200,
                headers: { 'Content-Type': 'text/event-stream' },
            });
        }

        return new Response(
            JSON.stringify({
                conversations: [],
                hasMoreConversations: false,
                activeConversationId: null,
                messages: [],
                pendingApprovals: [],
                followUpSuggestions: [],
                starterPrompts: [],
                availableWorkspaces: [],
            }),
            { status: 200, headers: { 'Content-Type': 'application/json' } },
        );
    };

    const pageValue = {
        props: {
            auth: { user: { id: 1, name: 'Starter Owner' } },
            platformAccess: null,
            platformImpersonation: null,
            currentTeam: {
                id: 1,
                name: 'Starter Farm',
                slug: 'starter-farm',
            },
            currentTeamFeatures: {
                plan: { allowsAssistant: false },
                billing: {
                    effectivePlan: 'starter',
                    canUseAssistant: true,
                    starterAiUsed: 4,
                    starterAiLimit: 5,
                },
            },
        },
    };

    const flushAsync = async () => {
        for (let i = 0; i < 6; i += 1) {
            await Promise.resolve();
        }

        await new Promise((resolve) => setTimeout(resolve, 15));
    };

    try {
        const runner = createHookRunner(() => useFarmwellAssistant(), {
            pageValue,
            trackEffectDeps: true,
        });
        let hook = runner.render();
        runner.flushEffects();
        await flushAsync();
        hook = runner.render();

        await hook.sendPrompt('How many flocks are active?');
        await flushAsync();
        hook = runner.render();

        assert.deepEqual(reloadCalls, [{ only: ['currentTeamFeatures'] }]);

        messageMode = 'forbidden';
        await hook.sendPrompt('One more prompt after exhaustion');
        await flushAsync();

        assert.deepEqual(reloadCalls, [
            { only: ['currentTeamFeatures'] },
            { only: ['currentTeamFeatures'] },
        ]);

        runner.unmount();
    } finally {
        router.reload = origReload;
        globalThis.fetch = origFetch;
        globalThis.window = origWindow;
        globalThis.document = origDocument;
        globalThis.requestAnimationFrame = origRaf;
    }
});
