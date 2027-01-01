import assert from 'node:assert/strict';
import test from 'node:test';
import {
    applyProviderChange,
    areAllRequiredTestsPassed,
    buildVerificationTokensPayload,
    canConfirmSave,
    draftFromEffective,
    getChangedSlots,
    getRequiredVerifications,
    invalidateResultsForServerErrors,
    isDraftDirty,
    isProviderConfigured,
    isVerificationResultExpired,
    isVerificationResultValid,
    verificationKey,
} from '../resources/js/lib/aiProviderSettings.ts';

const sampleCatalog = {
    textProviders: [
        {
            id: 'gemini',
            label: 'Google Gemini',
            envKeyName: 'GEMINI_API_KEY',
            configured: true,
            defaultModel: 'gemini-4-helium',
            fastDefaultModel: 'gemini-3.8-flash',
            models: [
                {
                    id: 'gemini-4-helium',
                    displayName: 'Gemini 4 Helium',
                    inputPerMillion: 2.0,
                    outputPerMillion: 10.0,
                    contextLimit: 1000000,
                    curated: true,
                },
                {
                    id: 'gemini-3.8-flash',
                    displayName: 'Gemini 3.8 Flash',
                    inputPerMillion: 0.3,
                    outputPerMillion: 1.2,
                    contextLimit: 1000000,
                    curated: true,
                },
            ],
        },
        {
            id: 'openai',
            label: 'OpenAI',
            envKeyName: 'OPENAI_API_KEY',
            configured: true,
            defaultModel: 'gpt-6.2-sol',
            fastDefaultModel: 'gpt-6-luna',
            models: [
                {
                    id: 'gpt-6.2-sol',
                    displayName: 'GPT-6.2 Sol',
                    inputPerMillion: 2.5,
                    outputPerMillion: 10.0,
                    contextLimit: 200000,
                    curated: true,
                },
                {
                    id: 'gpt-6-luna',
                    displayName: 'GPT-6 Luna',
                    inputPerMillion: 0.25,
                    outputPerMillion: 1.0,
                    contextLimit: 200000,
                    curated: true,
                },
            ],
        },
        {
            id: 'xai',
            label: 'xAI (Grok)',
            envKeyName: 'XAI_API_KEY',
            configured: false,
            defaultModel: 'grok-4.7',
            fastDefaultModel: 'grok-4.20-non-reasoning',
            models: [],
        },
    ],
    classificationProviders: [
        {
            id: 'gemini',
            label: 'Google Gemini Decisions',
            envKeyName: 'GEMINI_API_KEY',
            configured: true,
            defaultModel: 'gemini-decision-2',
            fastDefaultModel: 'gemini-decision-2',
            models: [
                {
                    id: 'gemini-decision-2',
                    displayName: 'Gemini Decision 2',
                    inputPerMillion: 0.1,
                    outputPerMillion: 0.2,
                    contextLimit: 128000,
                    curated: true,
                },
            ],
        },
        {
            id: 'openai',
            label: 'OpenAI Decisions',
            envKeyName: 'OPENAI_API_KEY',
            configured: true,
            defaultModel: 'gpt-6-luna',
            fastDefaultModel: 'gpt-6-luna',
            models: [
                {
                    id: 'gpt-6-luna',
                    displayName: 'GPT-6 Luna',
                    inputPerMillion: 0.1,
                    outputPerMillion: 0,
                    contextLimit: 200000,
                    curated: true,
                },
            ],
        },
        {
            id: 'typesafe',
            label: 'TypeSafe Jev',
            envKeyName: 'TYPESAFE_API_KEY',
            configured: false,
            defaultModel: 'jev-1.14',
            fastDefaultModel: 'jev-1.14',
            models: [],
        },
    ],
};

const baseEffective = {
    defaultProvider: 'gemini',
    assistantModel: 'gemini-4-hydrogen',
    assistantFastModel: 'gemini-3.8-flash',
    summaryModel: 'gemini-4-hydrogen',
    classificationEnabled: true,
    classificationProvider: 'gemini',
    classificationModel: 'gemini-decision-1',
    classificationTimeout: 10,
    hasOverrides: false,
    updatedAt: null,
    updatedByName: null,
};

test('unchanged draft is not dirty and disables confirm', () => {
    const draft = draftFromEffective(baseEffective);
    assert.equal(isDraftDirty(draft, baseEffective), false);
    assert.deepEqual(getChangedSlots(draft, baseEffective), []);
    assert.deepEqual(getRequiredVerifications(draft, baseEffective), []);
    assert.equal(canConfirmSave(draft, baseEffective, sampleCatalog, {}), false);
});

test('changing assistant and summary to the same model deduplicates required verification', () => {
    const draft = {
        ...draftFromEffective(baseEffective),
        assistantModel: 'gemini-4-helium',
        summaryModel: 'gemini-4-helium',
    };
    const required = getRequiredVerifications(draft, baseEffective);
    assert.equal(required.length, 1);
    assert.equal(required[0].key, 'text:gemini:gemini-4-helium');
    assert.deepEqual(required[0].slots, ['assistant', 'summary']);

    assert.equal(canConfirmSave(draft, baseEffective, sampleCatalog, {}), false);

    const passed = {
        'text:gemini:gemini-4-helium': {
            status: 'passed',
            verificationToken: 'tok-shared',
        },
    };
    assert.equal(areAllRequiredTestsPassed(required, passed), true);
    assert.deepEqual(buildVerificationTokensPayload(required, passed), {
        'text:gemini:gemini-4-helium': 'tok-shared',
    });
    assert.equal(
        canConfirmSave(draft, baseEffective, sampleCatalog, passed),
        true,
    );
});

test('switching text provider auto-selects provider defaults and requires verifying all three text slots', () => {
    const draft = applyProviderChange(
        draftFromEffective(baseEffective),
        'text',
        'openai',
        sampleCatalog,
    );
    assert.equal(draft.defaultProvider, 'openai');
    assert.equal(draft.assistantModel, 'gpt-6.2-sol');
    assert.equal(draft.assistantFastModel, 'gpt-6-luna');
    assert.equal(draft.summaryModel, 'gpt-6.2-sol');

    const required = getRequiredVerifications(draft, baseEffective);
    assert.deepEqual(
        required.map((r) => r.key).sort(),
        ['text:openai:gpt-6-luna', 'text:openai:gpt-6.2-sol'],
    );
});

test('switching classification provider to openai selects gpt-6-luna and requires a separate classification verification', () => {
    const draft = applyProviderChange(
        draftFromEffective(baseEffective),
        'classification',
        'openai',
        sampleCatalog,
    );
    assert.equal(draft.classificationProvider, 'openai');
    assert.equal(draft.classificationModel, 'gpt-6-luna');

    const required = getRequiredVerifications(draft, baseEffective);
    assert.deepEqual(
        required.map((r) => r.key),
        ['classification:openai:gpt-6-luna'],
    );

    const textOnlyPassed = {
        'text:openai:gpt-6-luna': {
            status: 'passed',
            verificationToken: 'tok-text-luna',
        },
    };
    assert.equal(areAllRequiredTestsPassed(required, textOnlyPassed), false);
    assert.equal(
        canConfirmSave(draft, baseEffective, sampleCatalog, textOnlyPassed),
        false,
    );
    assert.deepEqual(
        buildVerificationTokensPayload(required, textOnlyPassed),
        {},
    );

    const clsPassed = {
        ...textOnlyPassed,
        'classification:openai:gpt-6-luna': {
            status: 'passed',
            verificationToken: 'tok-cls-luna',
        },
    };
    assert.equal(areAllRequiredTestsPassed(required, clsPassed), true);
    assert.equal(
        canConfirmSave(draft, baseEffective, sampleCatalog, clsPassed),
        true,
    );
    assert.deepEqual(buildVerificationTokensPayload(required, clsPassed), {
        'classification:openai:gpt-6-luna': 'tok-cls-luna',
    });
});

test('disabling classification allows save without testing classification, while re-enabling requires test', () => {
    const disabledDraft = {
        ...draftFromEffective(baseEffective),
        classificationEnabled: false,
    };
    assert.equal(isDraftDirty(disabledDraft, baseEffective), true);
    assert.deepEqual(getRequiredVerifications(disabledDraft, baseEffective), []);
    assert.equal(
        canConfirmSave(disabledDraft, baseEffective, sampleCatalog, {}),
        true,
    );

    const disabledEffective = { ...baseEffective, classificationEnabled: false };
    const reenabledDraft = {
        ...draftFromEffective(disabledEffective),
        classificationEnabled: true,
    };
    const required = getRequiredVerifications(reenabledDraft, disabledEffective);
    assert.equal(required.length, 1);
    assert.equal(
        required[0].key,
        verificationKey('classification', 'gemini', 'gemini-decision-1'),
    );
    assert.equal(
        canConfirmSave(reenabledDraft, disabledEffective, sampleCatalog, {}),
        false,
    );
});

test('unconfigured provider blocks confirm even if a passed token exists', () => {
    const draft = {
        ...draftFromEffective(baseEffective),
        defaultProvider: 'xai',
        assistantModel: 'grok-4.7',
        assistantFastModel: 'grok-4.20-non-reasoning',
        summaryModel: 'grok-4.7',
    };
    assert.equal(isProviderConfigured(sampleCatalog, 'text', 'xai'), false);
    const results = {
        'text:xai:grok-4.7': { status: 'passed', verificationToken: 't1' },
        'text:xai:grok-4.20-non-reasoning': {
            status: 'passed',
            verificationToken: 't2',
        },
    };
    assert.equal(
        canConfirmSave(draft, baseEffective, sampleCatalog, results),
        false,
    );
});

test('expired verification results block confirm and clear tokens from save payload', () => {
    const draft = {
        ...draftFromEffective(baseEffective),
        assistantModel: 'gemini-4-helium',
    };
    const required = getRequiredVerifications(draft, baseEffective);
    const key = 'text:gemini:gemini-4-helium';
    const expiresAt = '2026-12-23T12:15:00Z';
    const results = {
        [key]: {
            status: 'passed',
            verificationToken: 'tok-expiring',
            expiresAt,
        },
    };

    const beforeExpiry = Date.parse('2026-12-23T12:14:59Z');
    const atExpiry = Date.parse('2026-12-23T12:15:00Z');

    assert.equal(isVerificationResultExpired(results[key], beforeExpiry), false);
    assert.equal(isVerificationResultValid(results[key], beforeExpiry), true);
    assert.equal(
        canConfirmSave(draft, baseEffective, sampleCatalog, results, beforeExpiry),
        true,
    );

    assert.equal(isVerificationResultExpired(results[key], atExpiry), true);
    assert.equal(isVerificationResultValid(results[key], atExpiry), false);
    assert.equal(areAllRequiredTestsPassed(required, results, atExpiry), false);
    assert.deepEqual(
        buildVerificationTokensPayload(required, results, atExpiry),
        {},
    );
    assert.equal(
        canConfirmSave(draft, baseEffective, sampleCatalog, results, atExpiry),
        false,
    );
});

test('server verification rejection marks affected probe failed so re-testing is enabled', () => {
    const draft = {
        ...draftFromEffective(baseEffective),
        assistantModel: 'gemini-4-helium',
        summaryModel: 'gemini-4-helium',
    };
    const required = getRequiredVerifications(draft, baseEffective);
    const key = 'text:gemini:gemini-4-helium';
    const results = {
        [key]: {
            status: 'passed',
            verificationToken: 'tok-stale',
        },
    };

    const invalidated = invalidateResultsForServerErrors(required, results, {
        summary_model: 'verification token expired; please test gemini-4-helium again',
    });

    assert.equal(invalidated[key]?.status, 'failed');
    assert.equal(invalidated[key]?.verificationToken, undefined);
    assert.match(invalidated[key]?.error ?? '', /expired/);
    assert.equal(
        canConfirmSave(draft, baseEffective, sampleCatalog, invalidated),
        false,
    );
});
