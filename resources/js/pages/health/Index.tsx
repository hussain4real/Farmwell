import { Head, setLayoutProps, useForm, usePage } from '@inertiajs/react';
import {
    AlertCircle,
    CalendarClock,
    CheckCircle2,
    HeartPulse,
    Plus,
    ShieldAlert,
    Sparkles,
} from 'lucide-react';
import type { FormEvent } from 'react';
import { useEffect, useMemo, useState } from 'react';
import {
    CurrencyDisplay,
    DateDisplay,
    EmptyState,
    InputError,
    MetricCard,
    PageHero,
    SlideOverForm,
    StatusBadge,
} from '@/components/common';
import {
    nativeSelectClass,
    nativeTextareaClass,
    todayIso,
} from '@/components/farmops/formStyles';
import type {
    HealthEventItem,
    HealthPresetOption,
} from '@/components/farmops/types';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { routes } from '@/routes';
import type { FarmOperationPermissions, FarmOption } from '@/types';

type HealthFarmOption = {
    id: number;
    name: string;
    farmType: string;
    productionUnits: Array<{ id: number; name: string }>;
    productionCycles: Array<{ id: number; name: string }>;
};

type HealthProps = {
    permissions: FarmOperationPermissions;
    currency: string;
    summary: {
        scheduled: number;
        overdue: number;
        completed: number;
        activeWithdrawals: number;
    };
    events: HealthEventItem[];
    activeWithdrawals: HealthEventItem[];
    farms: HealthFarmOption[];
    inventoryItems: Array<{
        id: number;
        name: string;
        unit: string;
        currentQuantity: string;
    }>;
    options: {
        eventTypes: FarmOption[];
        eventStatuses: FarmOption[];
        presets: HealthPresetOption[];
    };
};

export default function HealthIndex({
    permissions,
    currency,
    summary,
    events,
    activeWithdrawals,
    farms,
    inventoryItems,
    options,
}: HealthProps) {
    const { currentTeam } = usePage().props;
    const teamSlug = currentTeam?.slug ?? '';

    const [createOpen, setCreateOpen] = useState(false);
    const [presetOpen, setPresetOpen] = useState(false);
    const [editingEvent, setEditingEvent] = useState<HealthEventItem | null>(
        null,
    );
    const [statusFilter, setStatusFilter] = useState('all');

    useEffect(() => {
        setLayoutProps({
            breadcrumbs: [
                {
                    title: 'Dashboard',
                    href: teamSlug ? routes.dashboard(teamSlug) : '/',
                },
                {
                    title: 'Health & Vaccines',
                    href: teamSlug ? routes.health.index(teamSlug) : '/',
                },
            ],
        });
    }, [teamSlug]);

    const createForm = useForm({
        farm_id: farms[0]?.id ? String(farms[0].id) : '',
        production_cycle_id: '',
        production_unit_id: '',
        inventory_item_id: '',
        event_type: options.eventTypes[0]?.value ?? 'vaccination',
        title: '',
        product_name: '',
        dosage: '',
        administration_route: '',
        scheduled_on: todayIso(),
        withdrawal_days: '',
        affected_count: '',
        cost: '',
        notes: '',
    });

    const updateForm = useForm({
        status: 'completed',
        completed_on: todayIso(),
        affected_count: '',
        cost: '',
        outcome_notes: '',
        inventory_quantity_used: '',
    });

    const presetForm = useForm({
        farm_id: farms[0]?.id ? String(farms[0].id) : '',
        production_cycle_id: farms[0]?.productionCycles[0]?.id
            ? String(farms[0].productionCycles[0].id)
            : '',
        preset_key: options.presets[0]?.key ?? '',
    });

    const selectedCreateFarm = useMemo(
        () => farms.find((f) => String(f.id) === createForm.data.farm_id),
        [farms, createForm.data.farm_id],
    );

    const selectedPresetFarm = useMemo(
        () => farms.find((f) => String(f.id) === presetForm.data.farm_id),
        [farms, presetForm.data.farm_id],
    );

    const filteredEvents = useMemo(
        () =>
            events.filter((ev) => {
                if (statusFilter === 'overdue') {
                    return Boolean(ev.isOverdue);
                }

                if (statusFilter === 'withdrawal') {
                    return ev.isUnderWithdrawal;
                }

                if (statusFilter !== 'all' && ev.status !== statusFilter) {
                    return false;
                }

                return true;
            }),
        [events, statusFilter],
    );

    const openUpdateEvent = (ev: HealthEventItem) => {
        setEditingEvent(ev);
        updateForm.setData({
            status: ev.status === 'scheduled' ? 'completed' : ev.status,
            completed_on: ev.completedOn ?? todayIso(),
            affected_count:
                ev.affectedCount !== null ? String(ev.affectedCount) : '',
            cost: ev.cost || '',
            outcome_notes: ev.outcomeNotes ?? '',
            inventory_quantity_used: '',
        });
    };

    const submitCreate = (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();

        if (!teamSlug || !createForm.data.farm_id) {
            return;
        }

        createForm.transform((data) => ({
            ...data,
            farm_id: Number(data.farm_id),
            production_cycle_id: data.production_cycle_id
                ? Number(data.production_cycle_id)
                : null,
            production_unit_id: data.production_unit_id
                ? Number(data.production_unit_id)
                : null,
            inventory_item_id: data.inventory_item_id
                ? Number(data.inventory_item_id)
                : null,
            withdrawal_days: data.withdrawal_days
                ? Number(data.withdrawal_days)
                : null,
            affected_count: data.affected_count
                ? Number(data.affected_count)
                : null,
            cost: data.cost || null,
            product_name: data.product_name || null,
            dosage: data.dosage || null,
            administration_route: data.administration_route || null,
            notes: data.notes || null,
        }));

        createForm.post(routes.health.store(teamSlug), {
            preserveScroll: true,
            onSuccess: () => {
                createForm.reset();
                setCreateOpen(false);
            },
        });
    };

    const submitUpdate = (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();

        if (!editingEvent || !teamSlug) {
            return;
        }

        updateForm.transform((data) => ({
            ...data,
            completed_on:
                data.status === 'completed' ? data.completed_on || null : null,
            affected_count: data.affected_count
                ? Number(data.affected_count)
                : null,
            cost: data.cost || null,
            outcome_notes: data.outcome_notes || null,
            inventory_quantity_used: data.inventory_quantity_used || null,
        }));

        updateForm.patch(routes.health.update(teamSlug, editingEvent.id), {
            preserveScroll: true,
            onSuccess: () => {
                updateForm.reset();
                setEditingEvent(null);
            },
        });
    };

    const submitPreset = (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();

        if (
            !teamSlug ||
            !presetForm.data.farm_id ||
            !presetForm.data.production_cycle_id
        ) {
            return;
        }

        presetForm.post(
            routes.farms.productionCycles.healthPresetsStore(
                teamSlug,
                presetForm.data.farm_id,
                presetForm.data.production_cycle_id,
            ),
            {
                preserveScroll: true,
                onSuccess: () => setPresetOpen(false),
            },
        );
    };

    return (
        <div className="flex flex-1 flex-col gap-6 p-4 md:p-6">
            <Head title="Health & Vaccines" />

            <PageHero
                eyebrow="Biosecurity & Welfare"
                title="Health & Withdrawal Tracking"
                description="Schedule vaccinations, treatments, and biosecurity checks while enforcing safe harvest withdrawal holds."
                actions={
                    permissions.canManageFarmOperations &&
                    farms.length > 0 && (
                        <>
                            {options.presets.length > 0 && (
                                <Button
                                    type="button"
                                    variant="outline"
                                    className="border-white/25 bg-white/10 text-white hover:bg-white/20 hover:text-white"
                                    onClick={() => setPresetOpen(true)}
                                >
                                    Apply preset
                                </Button>
                            )}
                            <Button
                                type="button"
                                className="bg-white text-[#1b4d3e] hover:bg-emerald-50"
                                onClick={() => setCreateOpen(true)}
                            >
                                <Plus className="mr-1.5 size-4" />
                                Schedule event
                            </Button>
                        </>
                    )
                }
            />

            <div className="grid grid-cols-2 gap-3 xl:grid-cols-4">
                <MetricCard
                    label="Scheduled"
                    value={summary.scheduled}
                    icon={CalendarClock}
                    tone="cyan"
                />
                <MetricCard
                    label="Overdue"
                    value={summary.overdue}
                    icon={AlertCircle}
                    tone={summary.overdue > 0 ? 'rose' : 'default'}
                />
                <MetricCard
                    label="Completed"
                    value={summary.completed}
                    icon={CheckCircle2}
                    tone="emerald"
                />
                <MetricCard
                    label="Withdrawal holds"
                    value={summary.activeWithdrawals}
                    icon={ShieldAlert}
                    tone={summary.activeWithdrawals > 0 ? 'amber' : 'default'}
                />
            </div>

            {activeWithdrawals.length > 0 && (
                <div className="flex items-start gap-3 rounded-xl border border-amber-300 bg-amber-50 p-4 text-sm text-amber-950 dark:border-amber-800 dark:bg-amber-950/40 dark:text-amber-200">
                    <ShieldAlert className="mt-0.5 size-5 shrink-0" />
                    <div className="space-y-1">
                        <p className="font-semibold">
                            Active withdrawal holds ({activeWithdrawals.length})
                        </p>
                        <ul className="space-y-0.5 text-xs opacity-90">
                            {activeWithdrawals.map((w) => (
                                <li key={w.id}>
                                    <strong>{w.title}</strong> ({w.farmName}
                                    {w.productionCycleName
                                        ? ` / ${w.productionCycleName}`
                                        : ''}
                                    ) — safe harvest after{' '}
                                    <DateDisplay value={w.withdrawalEndsOn} />
                                </li>
                            ))}
                        </ul>
                    </div>
                </div>
            )}

            <div className="flex flex-wrap gap-1.5 rounded-2xl border bg-card p-4">
                {[
                    { value: 'all', label: 'All events' },
                    { value: 'overdue', label: 'Overdue' },
                    { value: 'withdrawal', label: 'Under withdrawal' },
                    ...options.eventStatuses,
                ].map((opt) => (
                    <button
                        key={opt.value}
                        type="button"
                        onClick={() => setStatusFilter(opt.value)}
                        className={`rounded-full border px-3 py-1 text-xs font-medium transition-colors ${
                            statusFilter === opt.value
                                ? 'border-primary bg-primary text-primary-foreground'
                                : 'bg-background text-muted-foreground hover:bg-accent'
                        }`}
                    >
                        {opt.label}
                    </button>
                ))}
            </div>

            {filteredEvents.length === 0 ? (
                <EmptyState
                    title="No health events found"
                    description="Schedule a vaccination, treatment, or biosecurity check, or apply a preset schedule to a production cycle."
                    icon={HeartPulse}
                />
            ) : (
                <div className="space-y-3">
                    {filteredEvents.map((ev) => (
                        <article
                            key={ev.id}
                            className={`space-y-3 rounded-2xl border bg-card p-5 shadow-xs ${
                                ev.isOverdue
                                    ? 'border-rose-300 dark:border-rose-900'
                                    : ev.isUnderWithdrawal
                                      ? 'border-amber-300 dark:border-amber-800'
                                      : ''
                            }`}
                        >
                            <div className="flex flex-wrap items-start justify-between gap-3">
                                <div className="space-y-1">
                                    <div className="flex flex-wrap items-center gap-2">
                                        <h2 className="font-semibold">
                                            {ev.title}
                                        </h2>
                                        <Badge variant="outline">
                                            {ev.eventTypeLabel}
                                        </Badge>
                                        {ev.isOverdue && (
                                            <StatusBadge
                                                label="Overdue"
                                                tone="danger"
                                            />
                                        )}
                                        {ev.isUnderWithdrawal && (
                                            <StatusBadge
                                                label={`Hold until ${ev.withdrawalEndsOn}`}
                                                tone="warning"
                                            />
                                        )}
                                    </div>
                                    <p className="text-xs text-muted-foreground">
                                        {ev.farmName}
                                        {ev.productionCycleName
                                            ? ` / ${ev.productionCycleName}`
                                            : ''}
                                        {' · Scheduled '}
                                        <DateDisplay value={ev.scheduledOn} />
                                        {ev.completedOn
                                            ? ` · Completed ${ev.completedOn}`
                                            : ''}
                                    </p>
                                </div>

                                <div className="flex items-center gap-2">
                                    {ev.costMinor > 0 && (
                                        <span className="text-sm font-semibold">
                                            <CurrencyDisplay
                                                amount={ev.cost}
                                                currency={ev.currency}
                                            />
                                        </span>
                                    )}
                                    <StatusBadge
                                        label={ev.statusLabel}
                                        tone={
                                            ev.status === 'completed'
                                                ? 'success'
                                                : 'info'
                                        }
                                    />
                                    {permissions.canManageFieldWork && (
                                        <Button
                                            type="button"
                                            size="sm"
                                            variant="outline"
                                            onClick={() => openUpdateEvent(ev)}
                                        >
                                            Update
                                        </Button>
                                    )}
                                </div>
                            </div>

                            {ev.aiAssessment && (
                                <div className="flex flex-wrap items-center gap-2 rounded-xl bg-sky-50/70 px-3 py-2 text-xs dark:bg-sky-950/30">
                                    <span className="inline-flex items-center gap-1 font-medium text-sky-800 dark:text-sky-200">
                                        <Sparkles className="size-3.5" />
                                        AI triage:{' '}
                                        {ev.aiAssessment.urgency_label}
                                    </span>
                                    {ev.aiAssessment.outbreak_risk && (
                                        <StatusBadge
                                            label="Outbreak risk"
                                            tone="danger"
                                        />
                                    )}
                                    {ev.aiAssessment.withdrawal_risk && (
                                        <StatusBadge
                                            label="Withdrawal check"
                                            tone="warning"
                                        />
                                    )}
                                    {ev.aiAssessment.suggested_event_type && (
                                        <Badge variant="outline">
                                            Suggested:{' '}
                                            {ev.aiAssessment.suggested_event_type.replace(
                                                '_',
                                                ' ',
                                            )}
                                        </Badge>
                                    )}
                                </div>
                            )}

                            {(ev.productName ||
                                ev.dosage ||
                                ev.notes ||
                                ev.outcomeNotes) && (
                                <p className="text-xs text-muted-foreground">
                                    {[
                                        ev.productName,
                                        ev.dosage,
                                        ev.administrationRoute,
                                        ev.notes,
                                        ev.outcomeNotes
                                            ? `Outcome: ${ev.outcomeNotes}`
                                            : null,
                                    ]
                                        .filter(Boolean)
                                        .join(' · ')}
                                </p>
                            )}
                        </article>
                    ))}
                </div>
            )}

            {/* Schedule Event Slide-Over */}
            <SlideOverForm
                open={createOpen}
                onOpenChange={setCreateOpen}
                title="Schedule health event"
                wide
            >
                <form
                    onSubmit={submitCreate}
                    className="grid gap-4 sm:grid-cols-2"
                >
                    <div className="grid gap-1.5 sm:col-span-2">
                        <Label htmlFor="health-title">Title</Label>
                        <Input
                            id="health-title"
                            value={createForm.data.title}
                            onChange={(e) =>
                                createForm.setData('title', e.target.value)
                            }
                            placeholder="e.g. Gumboro booster vaccine"
                            required
                        />
                        <InputError message={createForm.errors.title} />
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="health-farm">Farm</Label>
                        <select
                            id="health-farm"
                            value={createForm.data.farm_id}
                            onChange={(e) =>
                                createForm.setData((prev) => ({
                                    ...prev,
                                    farm_id: e.target.value,
                                    production_cycle_id: '',
                                    production_unit_id: '',
                                }))
                            }
                            className={nativeSelectClass}
                            required
                        >
                            {farms.map((farm) => (
                                <option key={farm.id} value={String(farm.id)}>
                                    {farm.name}
                                </option>
                            ))}
                        </select>
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="health-type">Event type</Label>
                        <select
                            id="health-type"
                            value={createForm.data.event_type}
                            onChange={(e) =>
                                createForm.setData('event_type', e.target.value)
                            }
                            className={nativeSelectClass}
                        >
                            {options.eventTypes.map((t) => (
                                <option key={t.value} value={t.value}>
                                    {t.label}
                                </option>
                            ))}
                        </select>
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="health-cycle">Cycle (optional)</Label>
                        <select
                            id="health-cycle"
                            value={createForm.data.production_cycle_id}
                            onChange={(e) =>
                                createForm.setData(
                                    'production_cycle_id',
                                    e.target.value,
                                )
                            }
                            className={nativeSelectClass}
                        >
                            <option value="">None</option>
                            {(selectedCreateFarm?.productionCycles ?? []).map(
                                (c) => (
                                    <option key={c.id} value={String(c.id)}>
                                        {c.name}
                                    </option>
                                ),
                            )}
                        </select>
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="health-scheduled">Scheduled date</Label>
                        <Input
                            id="health-scheduled"
                            type="date"
                            value={createForm.data.scheduled_on}
                            onChange={(e) =>
                                createForm.setData(
                                    'scheduled_on',
                                    e.target.value,
                                )
                            }
                            required
                        />
                        <InputError message={createForm.errors.scheduled_on} />
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="health-product">Product name</Label>
                        <Input
                            id="health-product"
                            value={createForm.data.product_name}
                            onChange={(e) =>
                                createForm.setData(
                                    'product_name',
                                    e.target.value,
                                )
                            }
                        />
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="health-dosage">Dosage</Label>
                        <Input
                            id="health-dosage"
                            value={createForm.data.dosage}
                            onChange={(e) =>
                                createForm.setData('dosage', e.target.value)
                            }
                        />
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="health-withdrawal">
                            Withdrawal days
                        </Label>
                        <Input
                            id="health-withdrawal"
                            type="number"
                            min="0"
                            max="365"
                            value={createForm.data.withdrawal_days}
                            onChange={(e) =>
                                createForm.setData(
                                    'withdrawal_days',
                                    e.target.value,
                                )
                            }
                        />
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="health-cost">Cost ({currency})</Label>
                        <Input
                            id="health-cost"
                            type="number"
                            step="0.01"
                            min="0"
                            value={createForm.data.cost}
                            onChange={(e) =>
                                createForm.setData('cost', e.target.value)
                            }
                        />
                    </div>
                    {inventoryItems.length > 0 && (
                        <div className="grid gap-1.5 sm:col-span-2">
                            <Label htmlFor="health-stock">
                                Link stock item (optional)
                            </Label>
                            <select
                                id="health-stock"
                                value={createForm.data.inventory_item_id}
                                onChange={(e) =>
                                    createForm.setData(
                                        'inventory_item_id',
                                        e.target.value,
                                    )
                                }
                                className={nativeSelectClass}
                            >
                                <option value="">None</option>
                                {inventoryItems.map((item) => (
                                    <option
                                        key={item.id}
                                        value={String(item.id)}
                                    >
                                        {item.name} ({item.currentQuantity}{' '}
                                        {item.unit})
                                    </option>
                                ))}
                            </select>
                        </div>
                    )}
                    <div className="grid gap-1.5 sm:col-span-2">
                        <Label htmlFor="health-notes">Notes</Label>
                        <textarea
                            id="health-notes"
                            rows={2}
                            value={createForm.data.notes}
                            onChange={(e) =>
                                createForm.setData('notes', e.target.value)
                            }
                            className={nativeTextareaClass}
                        />
                    </div>
                    <div className="sm:col-span-2">
                        <Button type="submit" disabled={createForm.processing}>
                            Schedule event
                        </Button>
                    </div>
                </form>
            </SlideOverForm>

            {/* Update Event Slide-Over */}
            <SlideOverForm
                open={editingEvent !== null}
                onOpenChange={(open) => {
                    if (!open) {
                        setEditingEvent(null);
                    }
                }}
                title="Update health event"
                description={editingEvent?.title}
            >
                <form onSubmit={submitUpdate} className="grid gap-4">
                    <div className="grid gap-1.5">
                        <Label htmlFor="uh-status">Status</Label>
                        <select
                            id="uh-status"
                            value={updateForm.data.status}
                            onChange={(e) =>
                                updateForm.setData('status', e.target.value)
                            }
                            className={nativeSelectClass}
                        >
                            {options.eventStatuses.map((s) => (
                                <option key={s.value} value={s.value}>
                                    {s.label}
                                </option>
                            ))}
                        </select>
                    </div>
                    {updateForm.data.status === 'completed' && (
                        <div className="grid gap-1.5">
                            <Label htmlFor="uh-completed">Completed date</Label>
                            <Input
                                id="uh-completed"
                                type="date"
                                value={updateForm.data.completed_on}
                                onChange={(e) =>
                                    updateForm.setData(
                                        'completed_on',
                                        e.target.value,
                                    )
                                }
                            />
                        </div>
                    )}
                    <div className="grid grid-cols-2 gap-3">
                        <div className="grid gap-1.5">
                            <Label htmlFor="uh-affected">Affected count</Label>
                            <Input
                                id="uh-affected"
                                type="number"
                                min="0"
                                value={updateForm.data.affected_count}
                                onChange={(e) =>
                                    updateForm.setData(
                                        'affected_count',
                                        e.target.value,
                                    )
                                }
                            />
                        </div>
                        <div className="grid gap-1.5">
                            <Label htmlFor="uh-cost">Cost ({currency})</Label>
                            <Input
                                id="uh-cost"
                                type="number"
                                step="0.01"
                                min="0"
                                value={updateForm.data.cost}
                                onChange={(e) =>
                                    updateForm.setData('cost', e.target.value)
                                }
                            />
                        </div>
                    </div>
                    {editingEvent?.inventoryItemId && (
                        <div className="grid gap-1.5">
                            <Label htmlFor="uh-stock-used">
                                Deduct {editingEvent.inventoryItemName} qty
                            </Label>
                            <Input
                                id="uh-stock-used"
                                type="number"
                                step="0.01"
                                min="0.01"
                                value={updateForm.data.inventory_quantity_used}
                                onChange={(e) =>
                                    updateForm.setData(
                                        'inventory_quantity_used',
                                        e.target.value,
                                    )
                                }
                            />
                            <InputError
                                message={
                                    updateForm.errors.inventory_quantity_used
                                }
                            />
                        </div>
                    )}
                    <div className="grid gap-1.5">
                        <Label htmlFor="uh-notes">Outcome notes</Label>
                        <textarea
                            id="uh-notes"
                            rows={3}
                            value={updateForm.data.outcome_notes}
                            onChange={(e) =>
                                updateForm.setData(
                                    'outcome_notes',
                                    e.target.value,
                                )
                            }
                            className={nativeTextareaClass}
                        />
                    </div>
                    <Button type="submit" disabled={updateForm.processing}>
                        Save update
                    </Button>
                </form>
            </SlideOverForm>

            {/* Apply Preset Slide-Over */}
            <SlideOverForm
                open={presetOpen}
                onOpenChange={setPresetOpen}
                title="Apply health preset schedule"
            >
                <form onSubmit={submitPreset} className="grid gap-4">
                    <div className="grid gap-1.5">
                        <Label htmlFor="preset-farm">Farm</Label>
                        <select
                            id="preset-farm"
                            value={presetForm.data.farm_id}
                            onChange={(e) => {
                                const nextFarm = farms.find(
                                    (f) => String(f.id) === e.target.value,
                                );
                                presetForm.setData((prev) => ({
                                    ...prev,
                                    farm_id: e.target.value,
                                    production_cycle_id: nextFarm
                                        ?.productionCycles[0]?.id
                                        ? String(
                                              nextFarm.productionCycles[0].id,
                                          )
                                        : '',
                                }));
                            }}
                            className={nativeSelectClass}
                            required
                        >
                            {farms.map((farm) => (
                                <option key={farm.id} value={String(farm.id)}>
                                    {farm.name}
                                </option>
                            ))}
                        </select>
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="preset-cycle">Production cycle</Label>
                        <select
                            id="preset-cycle"
                            value={presetForm.data.production_cycle_id}
                            onChange={(e) =>
                                presetForm.setData(
                                    'production_cycle_id',
                                    e.target.value,
                                )
                            }
                            className={nativeSelectClass}
                            required
                        >
                            {(selectedPresetFarm?.productionCycles ?? []).map(
                                (c) => (
                                    <option key={c.id} value={String(c.id)}>
                                        {c.name}
                                    </option>
                                ),
                            )}
                        </select>
                    </div>
                    <div className="space-y-2">
                        {options.presets.map((preset) => (
                            <label
                                key={preset.key}
                                className={`flex cursor-pointer items-start gap-3 rounded-xl border p-3 text-sm ${
                                    presetForm.data.preset_key === preset.key
                                        ? 'border-primary bg-primary/5'
                                        : 'hover:bg-accent/40'
                                }`}
                            >
                                <input
                                    type="radio"
                                    name="preset_key"
                                    value={preset.key}
                                    checked={
                                        presetForm.data.preset_key ===
                                        preset.key
                                    }
                                    onChange={(e) =>
                                        presetForm.setData(
                                            'preset_key',
                                            e.target.value,
                                        )
                                    }
                                    className="mt-1 accent-primary"
                                />
                                <div>
                                    <p className="font-semibold">
                                        {preset.label} ({preset.eventCount}{' '}
                                        events)
                                    </p>
                                    <p className="text-xs text-muted-foreground">
                                        {preset.description}
                                    </p>
                                </div>
                            </label>
                        ))}
                    </div>
                    <Button
                        type="submit"
                        disabled={
                            presetForm.processing ||
                            !presetForm.data.production_cycle_id
                        }
                    >
                        Apply schedule
                    </Button>
                </form>
            </SlideOverForm>
        </div>
    );
}
