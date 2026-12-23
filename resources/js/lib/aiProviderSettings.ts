export type AiTestTarget = 'text' | 'classification';

export type AiSlotKey =
    'assistant' | 'assistantFast' | 'summary' | 'classification';

export type AiModelOption = {
    id: string;
    displayName: string;
    inputPerMillion: number | null;
    outputPerMillion: number | null;
    contextLimit: number | null;
    curated: boolean;
};

export type AiProviderOption = {
    id: string;
    label: string;
    envKeyName: string;
    configured: boolean;
    defaultModel: string;
    fastDefaultModel: string;
    models: AiModelOption[];
};

export type AiProviderCatalog = {
    textProviders: AiProviderOption[];
    classificationProviders: AiProviderOption[];
};

export type EffectiveAiConfig = {
    defaultProvider: string;
    assistantModel: string;
    assistantFastModel: string;
    summaryModel: string;
    classificationEnabled: boolean;
    classificationProvider: string;
    classificationModel: string;
    classificationTimeout: number;
    hasOverrides: boolean;
    updatedAt: string | null;
    updatedByName: string | null;
};

export type EnvDefaultAiConfig = {
    defaultProvider: string;
    assistantModel: string;
    assistantFastModel: string;
    summaryModel: string;
    classificationEnabled: boolean;
    classificationProvider: string;
    classificationModel: string;
};

export type AiSettingsPayload = {
    effective: EffectiveAiConfig;
    envDefaults: EnvDefaultAiConfig;
    catalog: AiProviderCatalog;
};

export type AiSettingsDraft = {
    defaultProvider: string;
    assistantModel: string;
    assistantFastModel: string;
    summaryModel: string;
    classificationEnabled: boolean;
    classificationProvider: string;
    classificationModel: string;
};

export type RequiredVerification = {
    key: string;
    target: AiTestTarget;
    provider: string;
    model: string;
    slots: AiSlotKey[];
};

export type SlotVerificationResult = {
    status: 'testing' | 'passed' | 'failed';
    latencyMs?: number;
    sample?: string;
    error?: string;
    verificationToken?: string;
    expiresAt?: string;
    resolvedModel?: string;
};

export function verificationKey(
    target: AiTestTarget,
    provider: string,
    model: string,
): string {
    return `${target.trim().toLowerCase()}:${provider.trim().toLowerCase()}:${model.trim()}`;
}

export function draftFromEffective(
    effective: EffectiveAiConfig,
): AiSettingsDraft {
    return {
        defaultProvider: effective.defaultProvider,
        assistantModel: effective.assistantModel,
        assistantFastModel: effective.assistantFastModel,
        summaryModel: effective.summaryModel,
        classificationEnabled: effective.classificationEnabled,
        classificationProvider: effective.classificationProvider,
        classificationModel: effective.classificationModel,
    };
}

export function getChangedSlots(
    draft: AiSettingsDraft,
    effective: EffectiveAiConfig,
): AiSlotKey[] {
    const changed: AiSlotKey[] = [];
    const textProviderChanged =
        draft.defaultProvider.trim().toLowerCase() !==
        effective.defaultProvider.trim().toLowerCase();

    if (
        textProviderChanged ||
        draft.assistantModel.trim() !== effective.assistantModel.trim()
    ) {
        changed.push('assistant');
    }

    if (
        textProviderChanged ||
        draft.assistantFastModel.trim() !== effective.assistantFastModel.trim()
    ) {
        changed.push('assistantFast');
    }

    if (
        textProviderChanged ||
        draft.summaryModel.trim() !== effective.summaryModel.trim()
    ) {
        changed.push('summary');
    }

    if (
        draft.classificationEnabled !== effective.classificationEnabled ||
        draft.classificationProvider.trim().toLowerCase() !==
            effective.classificationProvider.trim().toLowerCase() ||
        draft.classificationModel.trim() !==
            effective.classificationModel.trim()
    ) {
        changed.push('classification');
    }

    return changed;
}

export function isDraftDirty(
    draft: AiSettingsDraft,
    effective: EffectiveAiConfig,
): boolean {
    return getChangedSlots(draft, effective).length > 0;
}

export function getRequiredVerifications(
    draft: AiSettingsDraft,
    effective: EffectiveAiConfig,
): RequiredVerification[] {
    const byKey = new Map<string, RequiredVerification>();
    const add = (
        target: AiTestTarget,
        provider: string,
        model: string,
        slot: AiSlotKey,
    ) => {
        const normProvider = provider.trim().toLowerCase();
        const cleanModel = model.trim();

        if (!normProvider || !cleanModel) {
            return;
        }

        const key = verificationKey(target, normProvider, cleanModel);
        const existing = byKey.get(key);

        if (existing) {
            existing.slots.push(slot);

            return;
        }

        byKey.set(key, {
            key,
            target,
            provider: normProvider,
            model: cleanModel,
            slots: [slot],
        });
    };

    const textProviderChanged =
        draft.defaultProvider.trim().toLowerCase() !==
        effective.defaultProvider.trim().toLowerCase();

    if (
        textProviderChanged ||
        draft.assistantModel.trim() !== effective.assistantModel.trim()
    ) {
        add('text', draft.defaultProvider, draft.assistantModel, 'assistant');
    }

    if (
        textProviderChanged ||
        draft.assistantFastModel.trim() !== effective.assistantFastModel.trim()
    ) {
        add(
            'text',
            draft.defaultProvider,
            draft.assistantFastModel,
            'assistantFast',
        );
    }

    if (
        textProviderChanged ||
        draft.summaryModel.trim() !== effective.summaryModel.trim()
    ) {
        add('text', draft.defaultProvider, draft.summaryModel, 'summary');
    }

    const classificationChanged =
        !effective.classificationEnabled ||
        draft.classificationProvider.trim().toLowerCase() !==
            effective.classificationProvider.trim().toLowerCase() ||
        draft.classificationModel.trim() !==
            effective.classificationModel.trim();

    if (draft.classificationEnabled && classificationChanged) {
        add(
            'classification',
            draft.classificationProvider,
            draft.classificationModel,
            'classification',
        );
    }

    return Array.from(byKey.values());
}

export const SLOT_SERVER_ERROR_FIELDS: Record<AiSlotKey, string> = {
    assistant: 'assistant_model',
    assistantFast: 'assistant_fast_model',
    summary: 'summary_model',
    classification: 'classification_model',
};

export function isVerificationResultExpired(
    result: SlotVerificationResult | undefined,
    nowMs = Date.now(),
): boolean {
    if (result?.status !== 'passed' || !result.expiresAt) {
        return false;
    }

    const expiresMs = Date.parse(result.expiresAt);

    if (Number.isNaN(expiresMs)) {
        return false;
    }

    return expiresMs <= nowMs;
}

export function isVerificationResultValid(
    result: SlotVerificationResult | undefined,
    nowMs = Date.now(),
): boolean {
    if (result?.status !== 'passed' || !result.verificationToken) {
        return false;
    }

    return !isVerificationResultExpired(result, nowMs);
}

export function areAllRequiredTestsPassed(
    required: RequiredVerification[],
    results: Record<string, SlotVerificationResult | undefined>,
    nowMs = Date.now(),
): boolean {
    return required.every((item) =>
        isVerificationResultValid(results[item.key], nowMs),
    );
}

export function buildVerificationTokensPayload(
    required: RequiredVerification[],
    results: Record<string, SlotVerificationResult | undefined>,
    nowMs = Date.now(),
): Record<string, string> {
    const out: Record<string, string> = {};

    for (const item of required) {
        const res = results[item.key];

        if (isVerificationResultValid(res, nowMs) && res?.verificationToken) {
            out[item.key] = res.verificationToken;
        }
    }

    return out;
}

export function invalidateResultsForServerErrors(
    required: RequiredVerification[],
    results: Record<string, SlotVerificationResult | undefined>,
    serverErrors: Record<string, string>,
): Record<string, SlotVerificationResult | undefined> {
    let changed = false;
    const next = { ...results };

    for (const item of required) {
        const matchingField = item.slots.find((slot) =>
            Boolean(serverErrors[SLOT_SERVER_ERROR_FIELDS[slot]]),
        );

        if (!matchingField) {
            continue;
        }

        const errorMessage =
            serverErrors[SLOT_SERVER_ERROR_FIELDS[matchingField]];
        next[item.key] = {
            status: 'failed',
            error:
                errorMessage ||
                'Verification was rejected; please test this model again.',
        };
        changed = true;
    }

    return changed ? next : results;
}

export function isProviderConfigured(
    catalog: AiProviderCatalog,
    target: AiTestTarget,
    providerId: string,
): boolean {
    const list =
        target === 'text'
            ? catalog.textProviders
            : catalog.classificationProviders;
    const norm = providerId.trim().toLowerCase();

    return Boolean(list.find((p) => p.id.toLowerCase() === norm)?.configured);
}

export function hasNonEmptyActiveModels(draft: AiSettingsDraft): boolean {
    if (
        !draft.defaultProvider.trim() ||
        !draft.assistantModel.trim() ||
        !draft.assistantFastModel.trim() ||
        !draft.summaryModel.trim()
    ) {
        return false;
    }

    if (
        draft.classificationEnabled &&
        (!draft.classificationProvider.trim() ||
            !draft.classificationModel.trim())
    ) {
        return false;
    }

    return true;
}

export function canConfirmSave(
    draft: AiSettingsDraft,
    effective: EffectiveAiConfig,
    catalog: AiProviderCatalog,
    results: Record<string, SlotVerificationResult | undefined>,
    nowMs = Date.now(),
): boolean {
    if (!isDraftDirty(draft, effective)) {
        return false;
    }

    if (!hasNonEmptyActiveModels(draft)) {
        return false;
    }

    if (!isProviderConfigured(catalog, 'text', draft.defaultProvider)) {
        return false;
    }

    if (
        draft.classificationEnabled &&
        !isProviderConfigured(
            catalog,
            'classification',
            draft.classificationProvider,
        )
    ) {
        return false;
    }

    const required = getRequiredVerifications(draft, effective);

    return areAllRequiredTestsPassed(required, results, nowMs);
}

export function applyProviderChange(
    draft: AiSettingsDraft,
    target: AiTestTarget,
    nextProviderId: string,
    catalog: AiProviderCatalog,
): AiSettingsDraft {
    const normNext = nextProviderId.trim().toLowerCase();

    if (target === 'text') {
        const provider = catalog.textProviders.find(
            (p) => p.id.toLowerCase() === normNext,
        );

        if (!provider) {
            return { ...draft, defaultProvider: normNext };
        }

        const modelSet = new Set(provider.models.map((m) => m.id));
        const pick = (current: string, fallback: string) =>
            modelSet.has(current) ? current : fallback;

        return {
            ...draft,
            defaultProvider: provider.id,
            assistantModel: pick(draft.assistantModel, provider.defaultModel),
            assistantFastModel: pick(
                draft.assistantFastModel,
                provider.fastDefaultModel || provider.defaultModel,
            ),
            summaryModel: pick(draft.summaryModel, provider.defaultModel),
        };
    }

    const provider = catalog.classificationProviders.find(
        (p) => p.id.toLowerCase() === normNext,
    );

    if (!provider) {
        return { ...draft, classificationProvider: normNext };
    }

    const modelSet = new Set(provider.models.map((m) => m.id));

    return {
        ...draft,
        classificationProvider: provider.id,
        classificationModel: modelSet.has(draft.classificationModel)
            ? draft.classificationModel
            : provider.defaultModel,
    };
}
