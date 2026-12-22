import { Head, setLayoutProps, useForm, usePage } from '@inertiajs/react';
import {
    AlertTriangle,
    CheckCircle2,
    MessageSquare,
    Plus,
    Sparkles,
    XCircle,
} from 'lucide-react';
import type { FormEvent } from 'react';
import { useEffect, useMemo, useState } from 'react';
import {
    DateDisplay,
    EmptyState,
    EvidenceGallery,
    EvidenceUploader,
    InputError,
    PageHero,
    SlideOverForm,
    StatusBadge,
} from '@/components/common';
import {
    nativeSelectClass,
    nativeTextareaClass,
    todayIso,
} from '@/components/farmops/formStyles';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { routes } from '@/routes';
import type {
    Commodity,
    Farm,
    FarmOperationOptions,
    FarmOperationPermissions,
    WhatsappIntake,
} from '@/types';

type WhatsappIntakesProps = {
    permissions: FarmOperationPermissions;
    farms: Farm[];
    commodities: Commodity[];
    pendingIntakes: WhatsappIntake[];
    options: Pick<FarmOperationOptions, 'whatsappIntakeStatuses'>;
};

export default function WhatsappIntakesIndex({
    permissions,
    farms,
    commodities,
    pendingIntakes,
}: WhatsappIntakesProps) {
    const { currentTeam, currentTeamFeatures } = usePage().props;
    const teamSlug = currentTeam?.slug ?? '';
    const investorMode = currentTeamFeatures?.investorMode === true;

    const [queueOpen, setQueueOpen] = useState(false);
    const [convertTarget, setConvertTarget] = useState<WhatsappIntake | null>(
        null,
    );
    const [rejectTarget, setRejectTarget] = useState<WhatsappIntake | null>(
        null,
    );

    useEffect(() => {
        setLayoutProps({
            breadcrumbs: [
                {
                    title: 'Dashboard',
                    href: teamSlug ? routes.dashboard(teamSlug) : '/',
                },
                {
                    title: 'WhatsApp Intake',
                    href: teamSlug
                        ? routes.whatsappIntakes.index(teamSlug)
                        : '/',
                },
            ],
        });
    }, [teamSlug]);

    const queueForm = useForm({
        farm_id: farms[0]?.id ? String(farms[0].id) : '',
        production_unit_id: '',
        production_cycle_id: '',
        commodity_id: commodities[0]?.id ? String(commodities[0].id) : '',
        source_message: '',
        source_sender: '',
        source_date: todayIso(),
        normalized_activity_date: todayIso(),
        normalized_activity_type: '',
        normalized_description: '',
        normalized_cost: '',
        normalized_next_activity: '',
        normalized_investor_safe_summary: '',
        evidence_caption: '',
        evidence: [] as File[],
    });

    const convertForm = useForm({
        farm_id: '',
        production_unit_id: '',
        production_cycle_id: '',
        commodity_id: '',
        activity_date: todayIso(),
        activity_type: 'field_update',
        description: '',
        cost: '',
        next_activity: '',
        investor_safe_summary: '',
        status: 'completed',
    });

    const rejectForm = useForm({
        rejection_reason: '',
    });

    const selectedQueueFarm = useMemo(
        () => farms.find((f) => String(f.id) === queueForm.data.farm_id),
        [farms, queueForm.data.farm_id],
    );

    const selectedConvertFarm = useMemo(
        () => farms.find((f) => String(f.id) === convertForm.data.farm_id),
        [farms, convertForm.data.farm_id],
    );

    const intakesWithMedia = useMemo(
        () => pendingIntakes.filter((i) => i.evidence.length > 0).length,
        [pendingIntakes],
    );

    const urgentCount = useMemo(
        () => pendingIntakes.filter((i) => i.aiTriage?.is_urgent).length,
        [pendingIntakes],
    );

    const openConvert = (intake: WhatsappIntake) => {
        const suggestedFarmId =
            intake.farmId ??
            intake.aiTriage?.suggested_farm_id ??
            farms[0]?.id ??
            '';
        const suggestedCycleId =
            intake.productionCycleId ??
            intake.aiTriage?.suggested_cycle_id ??
            '';

        convertForm.setData({
            farm_id: suggestedFarmId ? String(suggestedFarmId) : '',
            production_unit_id: intake.productionUnitId
                ? String(intake.productionUnitId)
                : '',
            production_cycle_id: suggestedCycleId
                ? String(suggestedCycleId)
                : '',
            commodity_id: intake.commodityId ? String(intake.commodityId) : '',
            activity_date:
                intake.normalizedActivityDate ??
                intake.sourceDate ??
                todayIso(),
            activity_type: intake.normalizedActivityType ?? 'field_update',
            description: intake.normalizedDescription ?? intake.sourceMessage,
            cost: intake.normalizedCost ?? '',
            next_activity: intake.normalizedNextActivity ?? '',
            investor_safe_summary: intake.normalizedInvestorSafeSummary ?? '',
            status: 'completed',
        });
        setConvertTarget(intake);
    };

    const submitQueue = (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();

        if (!teamSlug) {
            return;
        }

        queueForm.transform((data) => ({
            ...data,
            farm_id: data.farm_id || null,
            production_unit_id: data.production_unit_id || null,
            production_cycle_id: data.production_cycle_id || null,
            commodity_id: data.commodity_id || null,
            normalized_cost: data.normalized_cost || null,
        }));

        queueForm.post(routes.whatsappIntakes.store(teamSlug), {
            forceFormData: queueForm.data.evidence.length > 0,
            preserveScroll: true,
            onSuccess: () => {
                queueForm.reset();
                setQueueOpen(false);
            },
        });
    };

    const submitConvert = (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();

        if (!convertTarget || !teamSlug) {
            return;
        }

        convertForm.transform((data) => ({
            ...data,
            production_unit_id: data.production_unit_id || null,
            production_cycle_id: data.production_cycle_id || null,
            commodity_id: data.commodity_id || null,
            cost: data.cost || null,
        }));

        convertForm.patch(
            routes.whatsappIntakes.convert(teamSlug, convertTarget.id),
            {
                preserveScroll: true,
                onSuccess: () => {
                    convertForm.reset();
                    setConvertTarget(null);
                },
            },
        );
    };

    const submitReject = (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();

        if (!rejectTarget || !teamSlug) {
            return;
        }

        rejectForm.patch(
            routes.whatsappIntakes.reject(teamSlug, rejectTarget.id),
            {
                preserveScroll: true,
                onSuccess: () => {
                    rejectForm.reset();
                    setRejectTarget(null);
                },
            },
        );
    };

    return (
        <div className="flex flex-1 flex-col gap-6 p-4 md:p-6">
            <Head title="WhatsApp Intake" />

            <PageHero
                eyebrow="Field Inbox"
                title="WhatsApp Intake Queue"
                description="Review forwarded field messages, inspect AI triage hints and photos, then convert verified updates into field diary entries."
                actions={
                    permissions.canManageFieldWork && (
                        <Button
                            type="button"
                            className="bg-white text-[#1b4d3e] hover:bg-emerald-50"
                            onClick={() => setQueueOpen(true)}
                        >
                            <Plus className="mr-1.5 size-4" />
                            Import message
                        </Button>
                    )
                }
                metrics={
                    <>
                        <div className="px-5 py-3.5 sm:px-7">
                            <span className="block text-xs text-emerald-200/80">
                                Pending review
                            </span>
                            <strong className="mt-0.5 block text-lg font-semibold tabular-nums">
                                {pendingIntakes.length}
                            </strong>
                        </div>
                        <div className="border-l border-white/15 px-5 py-3.5 sm:px-7">
                            <span className="block text-xs text-emerald-200/80">
                                Urgent flagged
                            </span>
                            <strong className="mt-0.5 block text-lg font-semibold tabular-nums">
                                {urgentCount}
                            </strong>
                        </div>
                        <div className="border-t border-white/15 px-5 py-3.5 sm:border-t-0 sm:border-l sm:px-7">
                            <span className="block text-xs text-emerald-200/80">
                                With media
                            </span>
                            <strong className="mt-0.5 block text-lg font-semibold tabular-nums">
                                {intakesWithMedia}
                            </strong>
                        </div>
                        <div className="border-t border-l border-white/15 px-5 py-3.5 sm:border-t-0 sm:px-7">
                            <span className="block text-xs text-emerald-200/80">
                                Farms linked
                            </span>
                            <strong className="mt-0.5 block text-lg font-semibold tabular-nums">
                                {farms.length}
                            </strong>
                        </div>
                    </>
                }
            />

            {pendingIntakes.length === 0 ? (
                <EmptyState
                    title="Inbox is clear"
                    description="Forwarded WhatsApp messages and manually queued field reports will appear here for review."
                    icon={MessageSquare}
                />
            ) : (
                <div className="space-y-4">
                    {pendingIntakes.map((intake) => (
                        <article
                            key={intake.id}
                            className={`space-y-4 rounded-2xl border bg-card p-5 shadow-xs ${
                                intake.aiTriage?.is_urgent
                                    ? 'border-rose-300 dark:border-rose-900'
                                    : ''
                            }`}
                        >
                            <div className="flex flex-wrap items-start justify-between gap-3">
                                <div className="space-y-1">
                                    <div className="flex flex-wrap items-center gap-2">
                                        <h2 className="font-semibold">
                                            {intake.sourceSender ??
                                                'WhatsApp Sender'}
                                        </h2>
                                        <StatusBadge
                                            label={intake.reviewStatusLabel}
                                            tone="warning"
                                        />
                                        {intake.farmName && (
                                            <Badge variant="outline">
                                                {intake.farmName}
                                            </Badge>
                                        )}
                                    </div>
                                    <p className="text-xs text-muted-foreground">
                                        Received{' '}
                                        <DateDisplay
                                            value={intake.sourceDate}
                                        />
                                        {intake.importedBy
                                            ? ` · imported by ${intake.importedBy}`
                                            : ''}
                                    </p>
                                </div>

                                {intake.aiTriage && (
                                    <div className="flex flex-wrap items-center gap-1.5">
                                        <span className="inline-flex items-center gap-1 rounded-full border border-sky-500/30 bg-sky-500/10 px-2.5 py-0.5 text-xs font-medium text-sky-700 dark:text-sky-300">
                                            <Sparkles className="size-3" />
                                            {intake.aiTriage.record_type.replace(
                                                '_',
                                                ' ',
                                            )}
                                            {intake.aiTriage
                                                .record_type_confidence !== null
                                                ? ` (${Math.round(intake.aiTriage.record_type_confidence * 100)}%)`
                                                : ''}
                                        </span>
                                        {intake.aiTriage.is_urgent && (
                                            <span className="inline-flex items-center gap-1 rounded-full bg-rose-100 px-2.5 py-0.5 text-xs font-medium text-rose-800 dark:bg-rose-950/60 dark:text-rose-300">
                                                <AlertTriangle className="size-3" />
                                                Urgent
                                            </span>
                                        )}
                                        {intake.aiTriage.needs_follow_up && (
                                            <StatusBadge
                                                label="Follow-up"
                                                tone="warning"
                                            />
                                        )}
                                    </div>
                                )}
                            </div>

                            <blockquote className="rounded-xl border-l-4 border-primary/40 bg-muted/30 p-3.5 text-sm whitespace-pre-line">
                                {intake.sourceMessage}
                            </blockquote>

                            {(intake.normalizedDescription ||
                                intake.normalizedActivityType ||
                                intake.normalizedCost) && (
                                <div className="grid gap-2 rounded-xl bg-muted/40 p-3 text-xs sm:grid-cols-3">
                                    {intake.normalizedActivityType && (
                                        <div>
                                            <span className="font-medium text-muted-foreground">
                                                Type:{' '}
                                            </span>
                                            <span>
                                                {intake.normalizedActivityType}
                                            </span>
                                        </div>
                                    )}
                                    {intake.normalizedCost && (
                                        <div>
                                            <span className="font-medium text-muted-foreground">
                                                Cost:{' '}
                                            </span>
                                            <span>{intake.normalizedCost}</span>
                                        </div>
                                    )}
                                    {intake.normalizedDescription && (
                                        <div className="sm:col-span-3">
                                            <span className="font-medium text-muted-foreground">
                                                Normalized:{' '}
                                            </span>
                                            <span>
                                                {intake.normalizedDescription}
                                            </span>
                                        </div>
                                    )}
                                </div>
                            )}

                            {intake.evidence.length > 0 && (
                                <EvidenceGallery
                                    items={intake.evidence}
                                    dialogTitle="WhatsApp media attachments"
                                />
                            )}

                            {permissions.canManageFarmOperations && (
                                <div className="flex flex-wrap items-center justify-end gap-2 border-t pt-3">
                                    <Button
                                        type="button"
                                        size="sm"
                                        variant="outline"
                                        className="text-destructive hover:text-destructive"
                                        onClick={() => {
                                            rejectForm.reset();
                                            setRejectTarget(intake);
                                        }}
                                    >
                                        <XCircle className="mr-1.5 size-4" />
                                        Reject
                                    </Button>
                                    <Button
                                        type="button"
                                        size="sm"
                                        onClick={() => openConvert(intake)}
                                    >
                                        <CheckCircle2 className="mr-1.5 size-4" />
                                        Convert to activity
                                    </Button>
                                </div>
                            )}
                        </article>
                    ))}
                </div>
            )}

            {/* Import Message Slide-Over */}
            <SlideOverForm
                open={queueOpen}
                onOpenChange={setQueueOpen}
                title="Import WhatsApp message"
                wide
            >
                <form
                    onSubmit={submitQueue}
                    className="grid gap-4 sm:grid-cols-2"
                >
                    <div className="grid gap-1.5 sm:col-span-2">
                        <Label htmlFor="wa-message">Source message</Label>
                        <textarea
                            id="wa-message"
                            rows={4}
                            value={queueForm.data.source_message}
                            onChange={(e) =>
                                queueForm.setData(
                                    'source_message',
                                    e.target.value,
                                )
                            }
                            placeholder="Paste the forwarded WhatsApp update..."
                            className={nativeTextareaClass}
                            required
                        />
                        <InputError message={queueForm.errors.source_message} />
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="wa-sender">Sender name / phone</Label>
                        <Input
                            id="wa-sender"
                            value={queueForm.data.source_sender}
                            onChange={(e) =>
                                queueForm.setData(
                                    'source_sender',
                                    e.target.value,
                                )
                            }
                        />
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="wa-date">Message date</Label>
                        <Input
                            id="wa-date"
                            type="date"
                            value={queueForm.data.source_date}
                            onChange={(e) =>
                                queueForm.setData('source_date', e.target.value)
                            }
                        />
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="wa-farm">Farm (optional)</Label>
                        <select
                            id="wa-farm"
                            value={queueForm.data.farm_id}
                            onChange={(e) =>
                                queueForm.setData((prev) => ({
                                    ...prev,
                                    farm_id: e.target.value,
                                    production_unit_id: '',
                                    production_cycle_id: '',
                                }))
                            }
                            className={nativeSelectClass}
                        >
                            <option value="">Unassigned</option>
                            {farms.map((farm) => (
                                <option key={farm.id} value={String(farm.id)}>
                                    {farm.name}
                                </option>
                            ))}
                        </select>
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="wa-cycle">Cycle (optional)</Label>
                        <select
                            id="wa-cycle"
                            value={queueForm.data.production_cycle_id}
                            onChange={(e) =>
                                queueForm.setData(
                                    'production_cycle_id',
                                    e.target.value,
                                )
                            }
                            className={nativeSelectClass}
                        >
                            <option value="">None</option>
                            {(selectedQueueFarm?.productionCycles ?? []).map(
                                (c) => (
                                    <option key={c.id} value={String(c.id)}>
                                        {c.name}
                                    </option>
                                ),
                            )}
                        </select>
                    </div>
                    <div className="grid gap-1.5 sm:col-span-2">
                        <Label htmlFor="wa-caption">Media caption</Label>
                        <Input
                            id="wa-caption"
                            value={queueForm.data.evidence_caption}
                            onChange={(e) =>
                                queueForm.setData(
                                    'evidence_caption',
                                    e.target.value,
                                )
                            }
                        />
                    </div>
                    <div className="sm:col-span-2">
                        <EvidenceUploader
                            files={queueForm.data.evidence}
                            onChange={(files) =>
                                queueForm.setData('evidence', files)
                            }
                            error={queueForm.errors.evidence}
                        />
                    </div>
                    <div className="sm:col-span-2">
                        <Button type="submit" disabled={queueForm.processing}>
                            Queue for review
                        </Button>
                    </div>
                </form>
            </SlideOverForm>

            {/* Convert Intake Slide-Over */}
            <SlideOverForm
                open={convertTarget !== null}
                onOpenChange={(open) => {
                    if (!open) {
                        setConvertTarget(null);
                    }
                }}
                title="Convert intake to diary entry"
                wide
            >
                <form
                    onSubmit={submitConvert}
                    className="grid gap-4 sm:grid-cols-2"
                >
                    <div className="grid gap-1.5">
                        <Label htmlFor="conv-farm">Farm</Label>
                        <select
                            id="conv-farm"
                            value={convertForm.data.farm_id}
                            onChange={(e) =>
                                convertForm.setData((prev) => ({
                                    ...prev,
                                    farm_id: e.target.value,
                                    production_unit_id: '',
                                    production_cycle_id: '',
                                }))
                            }
                            className={nativeSelectClass}
                            required
                        >
                            <option value="">Select farm</option>
                            {farms.map((farm) => (
                                <option key={farm.id} value={String(farm.id)}>
                                    {farm.name}
                                </option>
                            ))}
                        </select>
                        <InputError message={convertForm.errors.farm_id} />
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="conv-date">Activity date</Label>
                        <Input
                            id="conv-date"
                            type="date"
                            value={convertForm.data.activity_date}
                            onChange={(e) =>
                                convertForm.setData(
                                    'activity_date',
                                    e.target.value,
                                )
                            }
                            required
                        />
                        <InputError
                            message={convertForm.errors.activity_date}
                        />
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="conv-unit">Unit (optional)</Label>
                        <select
                            id="conv-unit"
                            value={convertForm.data.production_unit_id}
                            onChange={(e) =>
                                convertForm.setData(
                                    'production_unit_id',
                                    e.target.value,
                                )
                            }
                            className={nativeSelectClass}
                        >
                            <option value="">All units</option>
                            {(selectedConvertFarm?.productionUnits ?? []).map(
                                (u) => (
                                    <option key={u.id} value={String(u.id)}>
                                        {u.name}
                                    </option>
                                ),
                            )}
                        </select>
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="conv-cycle">Cycle (optional)</Label>
                        <select
                            id="conv-cycle"
                            value={convertForm.data.production_cycle_id}
                            onChange={(e) =>
                                convertForm.setData(
                                    'production_cycle_id',
                                    e.target.value,
                                )
                            }
                            className={nativeSelectClass}
                        >
                            <option value="">None</option>
                            {(selectedConvertFarm?.productionCycles ?? []).map(
                                (c) => (
                                    <option key={c.id} value={String(c.id)}>
                                        {c.name}
                                    </option>
                                ),
                            )}
                        </select>
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="conv-type">Activity type</Label>
                        <Input
                            id="conv-type"
                            value={convertForm.data.activity_type}
                            onChange={(e) =>
                                convertForm.setData(
                                    'activity_type',
                                    e.target.value,
                                )
                            }
                            required
                        />
                        <InputError
                            message={convertForm.errors.activity_type}
                        />
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="conv-cost">Cost (optional)</Label>
                        <Input
                            id="conv-cost"
                            type="number"
                            step="0.01"
                            min="0"
                            value={convertForm.data.cost}
                            onChange={(e) =>
                                convertForm.setData('cost', e.target.value)
                            }
                        />
                        <InputError message={convertForm.errors.cost} />
                    </div>
                    <div className="grid gap-1.5 sm:col-span-2">
                        <Label htmlFor="conv-desc">Description</Label>
                        <textarea
                            id="conv-desc"
                            rows={3}
                            value={convertForm.data.description}
                            onChange={(e) =>
                                convertForm.setData(
                                    'description',
                                    e.target.value,
                                )
                            }
                            className={nativeTextareaClass}
                            required
                        />
                        <InputError message={convertForm.errors.description} />
                    </div>
                    {investorMode && (
                        <div className="grid gap-1.5 sm:col-span-2">
                            <Label htmlFor="conv-investor">
                                Investor-safe summary
                            </Label>
                            <textarea
                                id="conv-investor"
                                rows={2}
                                value={convertForm.data.investor_safe_summary}
                                onChange={(e) =>
                                    convertForm.setData(
                                        'investor_safe_summary',
                                        e.target.value,
                                    )
                                }
                                className={nativeTextareaClass}
                            />
                        </div>
                    )}
                    <div className="sm:col-span-2">
                        <Button type="submit" disabled={convertForm.processing}>
                            Convert &amp; save to diary
                        </Button>
                    </div>
                </form>
            </SlideOverForm>

            {/* Reject Intake Slide-Over */}
            <SlideOverForm
                open={rejectTarget !== null}
                onOpenChange={(open) => {
                    if (!open) {
                        setRejectTarget(null);
                    }
                }}
                title="Reject WhatsApp intake"
                description="Provide a reason so field staff know why this message was not logged."
            >
                <form onSubmit={submitReject} className="grid gap-4">
                    <div className="grid gap-1.5">
                        <Label htmlFor="reject-reason">Rejection reason</Label>
                        <textarea
                            id="reject-reason"
                            rows={3}
                            value={rejectForm.data.rejection_reason}
                            onChange={(e) =>
                                rejectForm.setData(
                                    'rejection_reason',
                                    e.target.value,
                                )
                            }
                            className={nativeTextareaClass}
                            required
                        />
                        <InputError
                            message={rejectForm.errors.rejection_reason}
                        />
                    </div>
                    <Button
                        type="submit"
                        variant="destructive"
                        disabled={rejectForm.processing}
                    >
                        Reject intake
                    </Button>
                </form>
            </SlideOverForm>
        </div>
    );
}
