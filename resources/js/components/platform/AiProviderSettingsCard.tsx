import { router } from '@inertiajs/react';
import {
    AlertTriangle,
    CheckCircle2,
    Cpu,
    Loader2,
    Play,
    RotateCcw,
    ShieldCheck,
    SlidersHorizontal,
    XCircle,
} from 'lucide-react';
import { useEffect, useMemo, useState } from 'react';
import { CollapsibleSection } from '@/components/platform/CollapsibleSection';
import { Alert, AlertDescription } from '@/components/ui/alert';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Checkbox } from '@/components/ui/checkbox';
import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogFooter,
    DialogHeader,
    DialogTitle,
} from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import {
    Select,
    SelectContent,
    SelectItem,
    SelectTrigger,
    SelectValue,
} from '@/components/ui/select';
import type {
    AiProviderOption,
    AiSettingsDraft,
    AiSettingsPayload,
    AiSlotKey,
    AiTestTarget,
    SlotVerificationResult,
} from '@/lib/aiProviderSettings';
import {
    applyProviderChange,
    buildVerificationTokensPayload,
    canConfirmSave,
    draftFromEffective,
    getRequiredVerifications,
    invalidateResultsForServerErrors,
    isDraftDirty,
    isProviderConfigured,
    isVerificationResultExpired,
    isVerificationResultValid,
    verificationKey,
} from '@/lib/aiProviderSettings';
import { formatRatePerMillion } from '@/lib/aiUsageFormat';
import { readXsrfToken } from '@/lib/offlineLogQueue';
import { routes } from '@/routes';

type AiProviderSettingsCardProps = {
    aiSettings: AiSettingsPayload;
    open?: boolean;
    onOpenChange?: (open: boolean) => void;
};

type ProbeResponse = {
    ok: boolean;
    latencyMs?: number;
    sample?: string;
    error?: string;
    verificationToken?: string;
    verificationExpiresAt?: string;
    verificationTtlSeconds?: number;
    resolvedModel?: string;
};

const SLOT_LABELS: Record<AiSlotKey, string> = {
    assistant: 'Assistant (Flagship)',
    assistantFast: 'Assistant (Fast)',
    summary: 'Summaries',
    classification: 'Classification & Router',
};

const CUSTOM_MODE_VALUE = '__custom_model__';

function findProvider(
    list: AiProviderOption[],
    id: string,
): AiProviderOption | undefined {
    const norm = id.trim().toLowerCase();

    return list.find((p) => p.id.toLowerCase() === norm);
}

function modelOptionHint(option: {
    inputPerMillion: number | null;
    outputPerMillion: number | null;
}): string | null {
    if (option.inputPerMillion === null && option.outputPerMillion === null) {
        return null;
    }

    return `${formatRatePerMillion(option.inputPerMillion)} in · ${formatRatePerMillion(option.outputPerMillion)} out`;
}

function ProbeStatusBadge({
    result,
    changed,
    nowMs,
}: {
    result?: SlotVerificationResult;
    changed: boolean;
    nowMs: number;
}) {
    if (result?.status === 'testing') {
        return (
            <span className="inline-flex items-center gap-1 text-xs text-muted-foreground">
                <Loader2 className="size-3.5 animate-spin" aria-hidden="true" />
                Testing live…
            </span>
        );
    }

    if (result?.status === 'passed') {
        if (isVerificationResultExpired(result, nowMs)) {
            return (
                <span className="inline-flex items-center gap-1.5 text-xs font-medium text-amber-700 dark:text-amber-400">
                    <AlertTriangle
                        className="size-3.5 shrink-0"
                        aria-hidden="true"
                    />
                    <span>Verification expired — test again</span>
                </span>
            );
        }

        return (
            <span className="inline-flex flex-wrap items-center gap-1.5 text-xs text-emerald-700 dark:text-emerald-400">
                <CheckCircle2
                    className="size-3.5 shrink-0"
                    aria-hidden="true"
                />
                <span className="font-medium">
                    Verified
                    {typeof result.latencyMs === 'number'
                        ? ` · ${result.latencyMs}ms`
                        : ''}
                </span>
                {result.sample ? (
                    <span className="max-w-[260px] truncate text-muted-foreground">
                        “{result.sample}”
                    </span>
                ) : null}
            </span>
        );
    }

    if (result?.status === 'failed') {
        return (
            <span className="inline-flex items-start gap-1.5 text-xs text-destructive">
                <XCircle
                    className="mt-0.5 size-3.5 shrink-0"
                    aria-hidden="true"
                />
                <span>{result.error || 'Live connectivity test failed.'}</span>
            </span>
        );
    }

    if (changed) {
        return (
            <span className="text-xs font-medium text-amber-700 dark:text-amber-400">
                Changed — live test required before confirming
            </span>
        );
    }

    return (
        <span className="text-xs text-muted-foreground">
            Active (unchanged)
        </span>
    );
}

export function AiProviderSettingsCard({
    aiSettings,
    open,
    onOpenChange,
}: AiProviderSettingsCardProps) {
    const { effective, envDefaults, catalog } = aiSettings;
    const [internalOpen, setInternalOpen] = useState(true);
    const isOpen = open ?? internalOpen;
    const handleOpenChange = onOpenChange ?? setInternalOpen;

    const effectiveSignature = [
        effective.defaultProvider,
        effective.assistantModel,
        effective.assistantFastModel,
        effective.summaryModel,
        String(effective.classificationEnabled),
        effective.classificationProvider,
        effective.classificationModel,
        String(effective.hasOverrides),
        effective.updatedAt ?? '',
    ].join('|');

    const [draft, setDraft] = useState<AiSettingsDraft>(() =>
        draftFromEffective(effective),
    );
    const [results, setResults] = useState<
        Record<string, SlotVerificationResult | undefined>
    >({});
    const [customInputs, setCustomInputs] = useState<
        Partial<Record<AiSlotKey, boolean>>
    >({});
    const [reason, setReason] = useState('');
    const [saving, setSaving] = useState(false);
    const [resetting, setResetting] = useState(false);
    const [resetOpen, setResetOpen] = useState(false);
    const [serverErrors, setServerErrors] = useState<Record<string, string>>(
        {},
    );
    const [nowMs, setNowMs] = useState(() => Date.now());

    useEffect(() => {
        setDraft(draftFromEffective(effective));
        setResults({});
        setCustomInputs({});
        setReason('');
        setServerErrors({});
    }, [effectiveSignature]); // eslint-disable-line react-hooks/exhaustive-deps

    useEffect(() => {
        let earliestExpiry = Number.POSITIVE_INFINITY;

        for (const res of Object.values(results)) {
            if (res?.status !== 'passed' || !res.expiresAt) {
                continue;
            }

            const exp = Date.parse(res.expiresAt);

            if (
                !Number.isNaN(exp) &&
                exp > Date.now() &&
                exp < earliestExpiry
            ) {
                earliestExpiry = exp;
            }
        }

        if (!Number.isFinite(earliestExpiry)) {
            return;
        }

        const delay = Math.max(50, earliestExpiry - Date.now() + 50);
        const timer = window.setTimeout(() => setNowMs(Date.now()), delay);

        return () => window.clearTimeout(timer);
    }, [results, nowMs]);

    const dirty = useMemo(
        () => isDraftDirty(draft, effective),
        [draft, effective],
    );
    const required = useMemo(
        () => getRequiredVerifications(draft, effective),
        [draft, effective],
    );
    const requiredKeySet = useMemo(
        () => new Set(required.map((r) => r.key)),
        [required],
    );
    const canSave = useMemo(
        () => canConfirmSave(draft, effective, catalog, results, nowMs),
        [draft, effective, catalog, results, nowMs],
    );

    const activeTextProvider = findProvider(
        catalog.textProviders,
        draft.defaultProvider,
    );
    const activeClassificationProvider = findProvider(
        catalog.classificationProviders,
        draft.classificationProvider,
    );

    const unverifiedCount = required.filter(
        (r) => !isVerificationResultValid(results[r.key], nowMs),
    ).length;

    const anyTesting = Object.values(results).some(
        (res) => res?.status === 'testing',
    );

    const runProbe = async (
        target: AiTestTarget,
        provider: string,
        model: string,
    ) => {
        const cleanProvider = provider.trim().toLowerCase();
        const cleanModel = model.trim();

        if (!cleanProvider || !cleanModel) {
            return;
        }

        const key = verificationKey(target, cleanProvider, cleanModel);
        setResults((prev) => ({
            ...prev,
            [key]: { status: 'testing' },
        }));

        try {
            const response = await fetch(routes.platform.aiSettings.test(), {
                method: 'POST',
                credentials: 'same-origin',
                headers: {
                    'Content-Type': 'application/json',
                    Accept: 'application/json',
                    'X-Requested-With': 'XMLHttpRequest',
                    'X-XSRF-TOKEN': readXsrfToken(),
                },
                body: JSON.stringify({
                    target,
                    provider: cleanProvider,
                    model: cleanModel,
                }),
            });

            if (!response.ok) {
                let message = `Request failed (${response.status}).`;

                try {
                    const errJson = (await response.json()) as {
                        message?: string;
                        errors?: Record<string, string[]>;
                    };
                    const firstErr = errJson.errors
                        ? Object.values(errJson.errors).flat()[0]
                        : undefined;

                    if (firstErr) {
                        message = firstErr;
                    } else if (errJson.message) {
                        message = errJson.message;
                    }
                } catch {
                    // keep fallback status message
                }

                setResults((prev) => ({
                    ...prev,
                    [key]: { status: 'failed', error: message },
                }));

                return;
            }

            const data = (await response.json()) as ProbeResponse;

            if (data.ok && data.verificationToken) {
                const now = Date.now();
                const expiresAt =
                    typeof data.verificationTtlSeconds === 'number' &&
                    data.verificationTtlSeconds > 0
                        ? new Date(
                              now + data.verificationTtlSeconds * 1000,
                          ).toISOString()
                        : (data.verificationExpiresAt ??
                          new Date(now + 15 * 60 * 1000).toISOString());

                setNowMs(now);
                setResults((prev) => ({
                    ...prev,
                    [key]: {
                        status: 'passed',
                        latencyMs: data.latencyMs,
                        sample: data.sample,
                        resolvedModel: data.resolvedModel,
                        verificationToken: data.verificationToken,
                        expiresAt,
                    },
                }));
            } else {
                setResults((prev) => ({
                    ...prev,
                    [key]: {
                        status: 'failed',
                        latencyMs: data.latencyMs,
                        error: data.error || 'Provider check failed.',
                    },
                }));
            }
        } catch (err) {
            setResults((prev) => ({
                ...prev,
                [key]: {
                    status: 'failed',
                    error:
                        err instanceof Error
                            ? err.message
                            : 'Network error while testing model.',
                },
            }));
        }
    };

    const runPendingTests = async () => {
        const currentNow = Date.now();
        setNowMs(currentNow);
        const pending = required.filter(
            (item) => !isVerificationResultValid(results[item.key], currentNow),
        );
        await Promise.all(
            pending.map((item) =>
                runProbe(item.target, item.provider, item.model),
            ),
        );
    };

    const handleSave = () => {
        const currentNow = Date.now();
        setNowMs(currentNow);

        if (
            !canConfirmSave(draft, effective, catalog, results, currentNow) ||
            saving
        ) {
            return;
        }

        setSaving(true);
        setServerErrors({});

        router.put(
            routes.platform.aiSettings.update(),
            {
                default_provider: draft.defaultProvider,
                assistant_model: draft.assistantModel.trim(),
                assistant_fast_model: draft.assistantFastModel.trim(),
                summary_model: draft.summaryModel.trim(),
                classification_enabled: draft.classificationEnabled,
                classification_provider: draft.classificationProvider,
                classification_model: draft.classificationModel.trim(),
                verification_tokens: buildVerificationTokensPayload(
                    required,
                    results,
                    currentNow,
                ),
                reason: reason.trim() || null,
            },
            {
                preserveScroll: true,
                onError: (errs) => {
                    const normalized = errs as Record<string, string>;
                    setServerErrors(normalized);
                    setResults((prev) =>
                        invalidateResultsForServerErrors(
                            required,
                            prev,
                            normalized,
                        ),
                    );
                },
                onFinish: () => setSaving(false),
            },
        );
    };

    const handleResetConfirm = () => {
        setResetting(true);
        router.delete(routes.platform.aiSettings.reset(), {
            preserveScroll: true,
            onSuccess: () => setResetOpen(false),
            onFinish: () => setResetting(false),
        });
    };

    const handleDiscard = () => {
        setDraft(draftFromEffective(effective));
        setResults({});
        setCustomInputs({});
        setReason('');
        setServerErrors({});
    };

    const renderModelRow = (
        slot: AiSlotKey,
        target: AiTestTarget,
        providerId: string,
        provider: AiProviderOption | undefined,
        value: string,
        onChange: (nextModel: string) => void,
        errorKey: string,
        disabled = false,
        description?: string,
    ) => {
        const models = provider?.models ?? [];
        const matchesPreset = models.some((m) => m.id === value);
        const isCustom = customInputs[slot] ?? (!matchesPreset && value !== '');
        const key = verificationKey(target, providerId, value);
        const changed = requiredKeySet.has(key);
        const result = results[key];
        const configured = isProviderConfigured(catalog, target, providerId);
        const fieldError = serverErrors[errorKey];

        return (
            <div className="space-y-2 rounded-lg border bg-background/60 p-3">
                <div className="flex flex-wrap items-center justify-between gap-2">
                    <div>
                        <Label
                            htmlFor={`ai-slot-${slot}`}
                            className="text-xs font-medium"
                        >
                            {SLOT_LABELS[slot]}
                        </Label>
                        {description ? (
                            <p className="text-[11px] text-muted-foreground">
                                {description}
                            </p>
                        ) : null}
                    </div>

                    <div className="flex items-center gap-2">
                        <button
                            type="button"
                            className="text-[11px] text-muted-foreground underline-offset-2 hover:text-foreground hover:underline disabled:opacity-50"
                            disabled={disabled}
                            onClick={() =>
                                setCustomInputs((prev) => ({
                                    ...prev,
                                    [slot]: !isCustom,
                                }))
                            }
                        >
                            {isCustom ? 'Use preset list' : 'Custom model ID'}
                        </button>
                        <Button
                            type="button"
                            variant="outline"
                            size="sm"
                            data-testid={`test-slot-${slot}`}
                            disabled={
                                disabled ||
                                !configured ||
                                !value.trim() ||
                                result?.status === 'testing'
                            }
                            onClick={() => runProbe(target, providerId, value)}
                        >
                            {result?.status === 'testing' ? (
                                <Loader2
                                    className="mr-1.5 size-3.5 animate-spin"
                                    aria-hidden="true"
                                />
                            ) : (
                                <Play
                                    className="mr-1.5 size-3.5"
                                    aria-hidden="true"
                                />
                            )}
                            Test
                        </Button>
                    </div>
                </div>

                {isCustom ? (
                    <Input
                        id={`ai-slot-${slot}`}
                        value={value}
                        disabled={disabled}
                        placeholder="e.g. gemini-4-helium"
                        onChange={(e) => onChange(e.target.value)}
                    />
                ) : (
                    <Select
                        value={matchesPreset ? value : ''}
                        disabled={disabled}
                        onValueChange={(next) => {
                            if (next === CUSTOM_MODE_VALUE) {
                                setCustomInputs((prev) => ({
                                    ...prev,
                                    [slot]: true,
                                }));

                                return;
                            }

                            onChange(next);
                        }}
                    >
                        <SelectTrigger
                            id={`ai-slot-${slot}`}
                            className="w-full"
                        >
                            <SelectValue placeholder="Select a model" />
                        </SelectTrigger>
                        <SelectContent>
                            {models.map((opt) => {
                                const hint = modelOptionHint(opt);

                                return (
                                    <SelectItem key={opt.id} value={opt.id}>
                                        <span className="flex items-center gap-2">
                                            <span>{opt.id}</span>
                                            {hint ? (
                                                <span className="text-[11px] text-muted-foreground">
                                                    ({hint})
                                                </span>
                                            ) : null}
                                        </span>
                                    </SelectItem>
                                );
                            })}
                            <SelectItem value={CUSTOM_MODE_VALUE}>
                                Enter custom model ID…
                            </SelectItem>
                        </SelectContent>
                    </Select>
                )}

                <div className="flex flex-wrap items-center justify-between gap-2">
                    <ProbeStatusBadge
                        result={result}
                        changed={changed}
                        nowMs={nowMs}
                    />
                </div>

                {fieldError ? (
                    <p className="text-xs text-destructive">{fieldError}</p>
                ) : null}
            </div>
        );
    };

    const collapsedSummary = (
        <span>
            {effective.defaultProvider} ({effective.assistantModel} /{' '}
            {effective.assistantFastModel} / {effective.summaryModel}) ·
            Classifier:{' '}
            {effective.classificationEnabled
                ? `${effective.classificationProvider}/${effective.classificationModel}`
                : 'disabled'}
        </span>
    );

    return (
        <>
            <CollapsibleSection
                id="ai-provider-settings"
                sectionKey="provider-settings"
                testId="ai-provider-settings-card"
                ariaLabel="AI Provider and Model Configuration"
                open={isOpen}
                onOpenChange={handleOpenChange}
                contentClassName="space-y-4"
                icon={
                    <SlidersHorizontal
                        className="size-4 shrink-0 text-primary"
                        aria-hidden="true"
                    />
                }
                title="Provider & Model Configuration"
                badge={
                    effective.hasOverrides ? (
                        <Badge variant="default">Custom override active</Badge>
                    ) : (
                        <Badge variant="secondary">Using .env defaults</Badge>
                    )
                }
                description={
                    <>
                        Switch providers and models without editing environment
                        variables. Every changed model must pass a live test
                        before changes can be confirmed.
                        {effective.hasOverrides && effective.updatedAt ? (
                            <>
                                {' '}
                                Last updated{' '}
                                {new Date(effective.updatedAt).toLocaleString()}
                                {effective.updatedByName
                                    ? ` by ${effective.updatedByName}`
                                    : ''}
                                .
                            </>
                        ) : null}
                    </>
                }
                collapsedSummary={collapsedSummary}
                headerActions={
                    required.length > 0 || effective.hasOverrides ? (
                        <>
                            {required.length > 0 ? (
                                <Button
                                    type="button"
                                    variant="outline"
                                    size="sm"
                                    data-testid="test-changed-models-button"
                                    disabled={
                                        anyTesting || unverifiedCount === 0
                                    }
                                    onClick={runPendingTests}
                                >
                                    {anyTesting ? (
                                        <Loader2
                                            className="mr-1.5 size-3.5 animate-spin"
                                            aria-hidden="true"
                                        />
                                    ) : (
                                        <Play
                                            className="mr-1.5 size-3.5"
                                            aria-hidden="true"
                                        />
                                    )}
                                    Test changed models ({unverifiedCount})
                                </Button>
                            ) : null}

                            {effective.hasOverrides ? (
                                <Button
                                    type="button"
                                    variant="outline"
                                    size="sm"
                                    data-testid="reset-ai-settings-button"
                                    disabled={resetting}
                                    onClick={() => setResetOpen(true)}
                                >
                                    <RotateCcw
                                        className="mr-1.5 size-3.5"
                                        aria-hidden="true"
                                    />
                                    Reset to .env defaults
                                </Button>
                            ) : null}
                        </>
                    ) : undefined
                }
            >
                <div className="grid gap-4 lg:grid-cols-2">
                    {/* Generative AI panel */}
                    <div className="space-y-3 rounded-lg border bg-muted/20 p-4">
                        <div className="flex flex-wrap items-center justify-between gap-2">
                            <div className="flex items-center gap-2">
                                <Cpu
                                    className="size-4 text-muted-foreground"
                                    aria-hidden="true"
                                />
                                <h3 className="text-sm font-medium">
                                    Generative AI (Assistant &amp; Summaries)
                                </h3>
                            </div>
                            {activeTextProvider ? (
                                <Badge
                                    variant={
                                        activeTextProvider.configured
                                            ? 'secondary'
                                            : 'destructive'
                                    }
                                >
                                    {activeTextProvider.configured
                                        ? 'Configured'
                                        : `Missing ${activeTextProvider.envKeyName}`}
                                </Badge>
                            ) : null}
                        </div>

                        <div className="space-y-1.5">
                            <Label
                                htmlFor="ai-text-provider"
                                className="text-xs font-medium"
                            >
                                Text Provider
                            </Label>
                            <Select
                                value={draft.defaultProvider}
                                onValueChange={(next) =>
                                    setDraft((prev) =>
                                        applyProviderChange(
                                            prev,
                                            'text',
                                            next,
                                            catalog,
                                        ),
                                    )
                                }
                            >
                                <SelectTrigger
                                    id="ai-text-provider"
                                    className="w-full"
                                    data-testid="select-text-provider"
                                >
                                    <SelectValue placeholder="Choose text provider" />
                                </SelectTrigger>
                                <SelectContent>
                                    {catalog.textProviders.map((prov) => (
                                        <SelectItem
                                            key={prov.id}
                                            value={prov.id}
                                        >
                                            {prov.label}{' '}
                                            {prov.configured
                                                ? '(Configured)'
                                                : `(Missing ${prov.envKeyName})`}
                                        </SelectItem>
                                    ))}
                                </SelectContent>
                            </Select>
                            {serverErrors.default_provider ? (
                                <p className="text-xs text-destructive">
                                    {serverErrors.default_provider}
                                </p>
                            ) : null}
                        </div>

                        {activeTextProvider &&
                        !activeTextProvider.configured ? (
                            <Alert className="border-amber-500/40 bg-amber-500/10 text-amber-950 dark:text-amber-100">
                                <AlertTriangle
                                    className="size-4 text-amber-600 dark:text-amber-400"
                                    aria-hidden="true"
                                />
                                <AlertDescription className="text-xs">
                                    Set{' '}
                                    <code>{activeTextProvider.envKeyName}</code>{' '}
                                    in the environment before testing or
                                    switching to{' '}
                                    <strong>{activeTextProvider.label}</strong>.
                                </AlertDescription>
                            </Alert>
                        ) : null}

                        <div className="space-y-2.5">
                            {renderModelRow(
                                'assistant',
                                'text',
                                draft.defaultProvider,
                                activeTextProvider,
                                draft.assistantModel,
                                (next) =>
                                    setDraft((prev) => ({
                                        ...prev,
                                        assistantModel: next,
                                    })),
                                'assistant_model',
                                false,
                                'Primary model for complex, write, and tool-heavy turns.',
                            )}
                            {renderModelRow(
                                'assistantFast',
                                'text',
                                draft.defaultProvider,
                                activeTextProvider,
                                draft.assistantFastModel,
                                (next) =>
                                    setDraft((prev) => ({
                                        ...prev,
                                        assistantFastModel: next,
                                    })),
                                'assistant_fast_model',
                                false,
                                'Fast model for simple read-only assistant turns.',
                            )}
                            {renderModelRow(
                                'summary',
                                'text',
                                draft.defaultProvider,
                                activeTextProvider,
                                draft.summaryModel,
                                (next) =>
                                    setDraft((prev) => ({
                                        ...prev,
                                        summaryModel: next,
                                    })),
                                'summary_model',
                                false,
                                'Background jobs for farm and investor summaries.',
                            )}
                        </div>
                    </div>

                    {/* Classification & routing panel */}
                    <div className="space-y-3 rounded-lg border bg-muted/20 p-4">
                        <div className="flex flex-wrap items-center justify-between gap-2">
                            <div className="flex items-center gap-2">
                                <ShieldCheck
                                    className="size-4 text-muted-foreground"
                                    aria-hidden="true"
                                />
                                <h3 className="text-sm font-medium">
                                    Classification &amp; Routing
                                </h3>
                            </div>
                            {activeClassificationProvider ? (
                                <Badge
                                    variant={
                                        activeClassificationProvider.configured
                                            ? 'secondary'
                                            : 'destructive'
                                    }
                                >
                                    {activeClassificationProvider.configured
                                        ? 'Configured'
                                        : `Missing ${activeClassificationProvider.envKeyName}`}
                                </Badge>
                            ) : null}
                        </div>

                        <div className="flex items-start gap-2.5 rounded-lg border bg-background/60 p-3">
                            <Checkbox
                                id="ai-classification-enabled"
                                checked={draft.classificationEnabled}
                                onCheckedChange={(checked) =>
                                    setDraft((prev) => ({
                                        ...prev,
                                        classificationEnabled: checked === true,
                                    }))
                                }
                            />
                            <div className="space-y-0.5">
                                <Label
                                    htmlFor="ai-classification-enabled"
                                    className="cursor-pointer text-xs font-medium"
                                >
                                    Enable AI classification &amp; intent
                                    routing
                                </Label>
                                <p className="text-[11px] text-muted-foreground">
                                    Routes simple turns to the fast model and
                                    classifies WhatsApp intakes and evidence
                                    photos.
                                </p>
                            </div>
                        </div>

                        <div className="space-y-1.5">
                            <Label
                                htmlFor="ai-classification-provider"
                                className="text-xs font-medium"
                            >
                                Classification Provider
                            </Label>
                            <Select
                                value={draft.classificationProvider}
                                disabled={!draft.classificationEnabled}
                                onValueChange={(next) =>
                                    setDraft((prev) =>
                                        applyProviderChange(
                                            prev,
                                            'classification',
                                            next,
                                            catalog,
                                        ),
                                    )
                                }
                            >
                                <SelectTrigger
                                    id="ai-classification-provider"
                                    className="w-full"
                                    data-testid="select-classification-provider"
                                >
                                    <SelectValue placeholder="Choose classification provider" />
                                </SelectTrigger>
                                <SelectContent>
                                    {catalog.classificationProviders.map(
                                        (prov) => (
                                            <SelectItem
                                                key={prov.id}
                                                value={prov.id}
                                            >
                                                {prov.label}{' '}
                                                {prov.configured
                                                    ? '(Configured)'
                                                    : `(Missing ${prov.envKeyName})`}
                                            </SelectItem>
                                        ),
                                    )}
                                </SelectContent>
                            </Select>
                            {serverErrors.classification_provider ? (
                                <p className="text-xs text-destructive">
                                    {serverErrors.classification_provider}
                                </p>
                            ) : null}
                        </div>

                        {draft.classificationEnabled &&
                        activeClassificationProvider &&
                        !activeClassificationProvider.configured ? (
                            <Alert className="border-amber-500/40 bg-amber-500/10 text-amber-950 dark:text-amber-100">
                                <AlertTriangle
                                    className="size-4 text-amber-600 dark:text-amber-400"
                                    aria-hidden="true"
                                />
                                <AlertDescription className="text-xs">
                                    Set{' '}
                                    <code>
                                        {
                                            activeClassificationProvider.envKeyName
                                        }
                                    </code>{' '}
                                    in the environment before enabling{' '}
                                    <strong>
                                        {activeClassificationProvider.label}
                                    </strong>
                                    .
                                </AlertDescription>
                            </Alert>
                        ) : null}

                        {renderModelRow(
                            'classification',
                            'classification',
                            draft.classificationProvider,
                            activeClassificationProvider,
                            draft.classificationModel,
                            (next) =>
                                setDraft((prev) => ({
                                    ...prev,
                                    classificationModel: next,
                                })),
                            'classification_model',
                            !draft.classificationEnabled,
                            'Decision model for routing, guardrails, and intake triage.',
                        )}

                        <div className="rounded-lg border border-dashed bg-background/40 p-3 text-[11px] text-muted-foreground">
                            <span className="font-medium text-foreground">
                                Environment defaults:
                            </span>{' '}
                            {envDefaults.defaultProvider} (
                            {envDefaults.assistantModel} /{' '}
                            {envDefaults.assistantFastModel} /{' '}
                            {envDefaults.summaryModel}) · Classifier:{' '}
                            {envDefaults.classificationEnabled
                                ? `${envDefaults.classificationProvider}/${envDefaults.classificationModel}`
                                : 'disabled'}
                        </div>
                    </div>
                </div>

                <div className="flex flex-wrap items-center justify-between gap-3 border-t pt-4">
                    <div className="flex flex-1 flex-wrap items-center gap-3">
                        <div className="w-full max-w-sm">
                            <Label
                                htmlFor="ai-settings-reason"
                                className="sr-only"
                            >
                                Audit reason (optional)
                            </Label>
                            <Input
                                id="ai-settings-reason"
                                value={reason}
                                placeholder="Optional audit note (e.g. switch to lower-latency model)"
                                disabled={!dirty || saving}
                                onChange={(e) => setReason(e.target.value)}
                            />
                        </div>
                        <p className="text-xs text-muted-foreground">
                            {!dirty
                                ? 'No unsaved changes.'
                                : unverifiedCount > 0
                                  ? `Run live test on ${unverifiedCount} changed model${unverifiedCount === 1 ? '' : 's'} to enable Confirm & Save.`
                                  : 'All changed models verified — ready to confirm.'}
                        </p>
                    </div>

                    <div className="flex items-center gap-2">
                        <Button
                            type="button"
                            variant="ghost"
                            size="sm"
                            disabled={!dirty || saving}
                            onClick={handleDiscard}
                        >
                            Discard
                        </Button>
                        <Button
                            type="button"
                            size="sm"
                            data-testid="confirm-ai-settings-button"
                            disabled={!canSave || saving || anyTesting}
                            onClick={handleSave}
                        >
                            {saving ? (
                                <Loader2
                                    className="mr-1.5 size-3.5 animate-spin"
                                    aria-hidden="true"
                                />
                            ) : null}
                            {saving ? 'Saving…' : 'Confirm & Save'}
                        </Button>
                    </div>
                </div>
            </CollapsibleSection>

            <Dialog open={resetOpen} onOpenChange={setResetOpen}>
                <DialogContent>
                    <DialogHeader>
                        <DialogTitle>Reset AI settings to .env?</DialogTitle>
                        <DialogDescription>
                            This removes the custom database override and
                            immediately reverts Farmwell to{' '}
                            <strong>{envDefaults.defaultProvider}</strong> (
                            {envDefaults.assistantModel} /{' '}
                            {envDefaults.assistantFastModel} /{' '}
                            {envDefaults.summaryModel}).
                        </DialogDescription>
                    </DialogHeader>
                    <DialogFooter>
                        <Button
                            type="button"
                            variant="outline"
                            disabled={resetting}
                            onClick={() => setResetOpen(false)}
                        >
                            Cancel
                        </Button>
                        <Button
                            type="button"
                            variant="destructive"
                            data-testid="confirm-reset-ai-settings-button"
                            disabled={resetting}
                            onClick={handleResetConfirm}
                        >
                            {resetting ? 'Resetting…' : 'Reset to .env'}
                        </Button>
                    </DialogFooter>
                </DialogContent>
            </Dialog>
        </>
    );
}
