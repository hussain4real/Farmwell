import { Head, Link, setLayoutProps, useForm, usePage } from '@inertiajs/react';
import {
    ArrowLeft,
    ArrowRight,
    Bird,
    CheckCircle2,
    Fish,
    Layers,
    Plus,
    Sprout,
    Trash2,
} from 'lucide-react';
import type { FormEvent } from 'react';
import { useEffect, useMemo, useState } from 'react';
import { UpgradePromptCard } from '@/components/billing/UpgradePromptCard';
import { InputError, PageHero } from '@/components/common';
import {
    addDaysIso,
    nativeSelectClass,
    nativeTextareaClass,
    todayIso,
} from '@/components/farmops/formStyles';
import type { EnterpriseSubtypeOption } from '@/components/farmops/types';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { routes } from '@/routes';
import type { FarmOption } from '@/types';

type FarmTemplate = {
    key: string;
    name: string;
    tagline: string;
    farmType: string;
    enterpriseSubtype: string;
    defaultUnitType: string;
    defaultUnitName: string;
    defaultSizeUnit: string;
    defaultCommodityName: string;
    defaultCommodityUnit: string;
    defaultBreed: string | null;
    defaultDurationDays: number;
    defaultInitialStock: number | null;
    defaultInitialWeightG: number | null;
    defaultTargetWeightG: number | null;
    defaultGrowthStage: string | null;
    defaultExpectedOutputUnit: string;
    healthPreset: string | null;
    starterTasks: Array<{
        title: string;
        activity_type: string;
        day_offset: number;
    }>;
    starterInventory: Array<{
        name: string;
        category: string;
        unit: string;
        unit_weight_kg: number | null;
        reorder_level: number;
    }>;
};

type OnboardingUnit = {
    name: string;
    unit_type: string;
    size: string;
    size_unit: string;
    capacity: string;
    water_source: string;
    housing_system: string;
};

type OnboardingProps = {
    currency: string;
    investorMode: boolean;
    templates: FarmTemplate[];
    options: {
        farmTypes: FarmOption[];
        productionUnitTypes: FarmOption[];
        enterpriseSubtypes: EnterpriseSubtypeOption[];
        cropGrowthStages: FarmOption[];
    };
};

const stepLabels = [
    { id: 1, title: 'Blueprint' },
    { id: 2, title: 'Farm Profile' },
    { id: 3, title: 'Units & Batch' },
    { id: 4, title: 'Launch Kit' },
];

function templateIcon(farmType: string) {
    switch (farmType) {
        case 'poultry':
            return Bird;
        case 'aquaculture':
            return Fish;
        case 'mixed':
            return Layers;
        default:
            return Sprout;
    }
}

export default function OnboardingIndex({
    currency,
    investorMode,
    templates,
    options,
}: OnboardingProps) {
    const { currentTeam, currentTeamFeatures } = usePage().props;
    const teamSlug = currentTeam?.slug ?? '';
    const canAddFarm = currentTeamFeatures?.canAddFarm !== false;
    const allowsInvestorMode =
        currentTeamFeatures?.plan?.allowsInvestorMode !== false;

    const [step, setStep] = useState(1);
    const initialTemplate = templates[0];
    const today = useMemo(() => todayIso(), []);

    const form = useForm({
        template_key: initialTemplate?.key ?? 'poultry_broiler',
        currency: currency || 'NGN',
        investor_mode: investorMode,
        farm_name: '',
        farm_type: initialTemplate?.farmType ?? 'poultry',
        location: '',
        contact_name: '',
        contact_phone: '',
        description: '',
        units: [
            {
                name: initialTemplate?.defaultUnitName ?? 'Unit 1',
                unit_type: initialTemplate?.defaultUnitType ?? 'pen',
                size: '',
                size_unit: initialTemplate?.defaultSizeUnit ?? 'sqm',
                capacity: '',
                water_source: '',
                housing_system: '',
            },
        ] as OnboardingUnit[],
        commodity_name: initialTemplate?.defaultCommodityName ?? '',
        commodity_unit: initialTemplate?.defaultCommodityUnit ?? 'kg',
        cycle_name: initialTemplate ? `${initialTemplate.name} — Batch 1` : '',
        season: '',
        enterprise_subtype: initialTemplate?.enterpriseSubtype ?? '',
        breed_or_variety: initialTemplate?.defaultBreed ?? '',
        planned_start_on: today,
        planned_end_on: initialTemplate
            ? addDaysIso(today, initialTemplate.defaultDurationDays)
            : '',
        expected_output_quantity: '',
        expected_output_unit: initialTemplate?.defaultExpectedOutputUnit ?? '',
        initial_stock_count:
            initialTemplate?.defaultInitialStock !== null &&
            initialTemplate?.defaultInitialStock !== undefined
                ? String(initialTemplate.defaultInitialStock)
                : '',
        initial_average_weight_g:
            initialTemplate?.defaultInitialWeightG !== null &&
            initialTemplate?.defaultInitialWeightG !== undefined
                ? String(initialTemplate.defaultInitialWeightG)
                : '',
        target_weight_g:
            initialTemplate?.defaultTargetWeightG !== null &&
            initialTemplate?.defaultTargetWeightG !== undefined
                ? String(initialTemplate.defaultTargetWeightG)
                : '',
        current_growth_stage: initialTemplate?.defaultGrowthStage ?? '',
        cycle_status: 'active',
        plan_summary: '',
        create_starter_tasks: true,
        create_starter_inventory: true,
        create_health_schedule: Boolean(initialTemplate?.healthPreset),
    });

    useEffect(() => {
        setLayoutProps({
            breadcrumbs: [
                {
                    title: 'Dashboard',
                    href: teamSlug ? routes.dashboard(teamSlug) : '/',
                },
                {
                    title: 'Onboard Farm',
                    href: teamSlug ? routes.onboarding.index(teamSlug) : '/',
                },
            ],
        });
    }, [teamSlug]);

    const selectedTemplate = useMemo(
        () => templates.find((t) => t.key === form.data.template_key),
        [templates, form.data.template_key],
    );

    const isStockFarm =
        form.data.farm_type === 'poultry' ||
        form.data.farm_type === 'aquaculture';

    const availableSubtypes = useMemo(
        () =>
            options.enterpriseSubtypes.filter(
                (opt) => !opt.farmType || opt.farmType === form.data.farm_type,
            ),
        [options.enterpriseSubtypes, form.data.farm_type],
    );

    const applyTemplate = (template: FarmTemplate) => {
        form.setData((prev) => ({
            ...prev,
            template_key: template.key,
            farm_type: template.farmType,
            enterprise_subtype: template.enterpriseSubtype,
            commodity_name: template.defaultCommodityName,
            commodity_unit: template.defaultCommodityUnit,
            cycle_name: `${template.name} — Batch 1`,
            breed_or_variety: template.defaultBreed ?? '',
            planned_end_on: addDaysIso(
                prev.planned_start_on || today,
                template.defaultDurationDays,
            ),
            expected_output_unit: template.defaultExpectedOutputUnit,
            initial_stock_count:
                template.defaultInitialStock !== null
                    ? String(template.defaultInitialStock)
                    : '',
            initial_average_weight_g:
                template.defaultInitialWeightG !== null
                    ? String(template.defaultInitialWeightG)
                    : '',
            target_weight_g:
                template.defaultTargetWeightG !== null
                    ? String(template.defaultTargetWeightG)
                    : '',
            current_growth_stage: template.defaultGrowthStage ?? '',
            create_health_schedule: Boolean(template.healthPreset),
            units: [
                {
                    name: template.defaultUnitName,
                    unit_type: template.defaultUnitType,
                    size: '',
                    size_unit: template.defaultSizeUnit,
                    capacity: '',
                    water_source: '',
                    housing_system: '',
                },
            ],
        }));
    };

    const addUnit = () => {
        if (form.data.units.length >= 10) {
            return;
        }

        const nextNumber = form.data.units.length + 1;
        form.setData('units', [
            ...form.data.units,
            {
                name: `${selectedTemplate?.defaultUnitName?.replace(/\d+$/, '').trim() || 'Unit'} ${nextNumber}`,
                unit_type: selectedTemplate?.defaultUnitType ?? 'pen',
                size: '',
                size_unit: selectedTemplate?.defaultSizeUnit ?? 'sqm',
                capacity: '',
                water_source: '',
                housing_system: '',
            },
        ]);
    };

    const updateUnit = (
        index: number,
        field: keyof OnboardingUnit,
        value: string,
    ) => {
        form.setData(
            'units',
            form.data.units.map((unit, idx) =>
                idx === index ? { ...unit, [field]: value } : unit,
            ),
        );
    };

    const removeUnit = (index: number) => {
        if (form.data.units.length <= 1) {
            return;
        }

        form.setData(
            'units',
            form.data.units.filter((_, idx) => idx !== index),
        );
    };

    const handleSubmit = (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();

        if (!teamSlug) {
            return;
        }

        form.transform((data) => ({
            ...data,
            expected_output_quantity: data.expected_output_quantity || null,
            initial_stock_count: data.initial_stock_count || null,
            initial_average_weight_g: data.initial_average_weight_g || null,
            target_weight_g: data.target_weight_g || null,
            planned_end_on: data.planned_end_on || null,
            current_growth_stage: data.current_growth_stage || null,
            enterprise_subtype: data.enterprise_subtype || null,
            units: data.units.map((unit) => ({
                ...unit,
                size: unit.size || null,
                size_unit: unit.size_unit || null,
                capacity: unit.capacity || null,
                water_source: unit.water_source || null,
                housing_system: unit.housing_system || null,
            })),
        }));

        form.post(routes.onboarding.store(teamSlug), {
            onError: (errors) => {
                if (
                    errors.farm_name ||
                    errors.farm_type ||
                    errors.currency ||
                    errors.investor_mode
                ) {
                    setStep(2);
                } else if (
                    errors.cycle_name ||
                    errors.commodity_name ||
                    errors.planned_start_on ||
                    errors.units ||
                    Object.keys(errors).some((k) => k.startsWith('units.'))
                ) {
                    setStep(3);
                }
            },
        });
    };

    const errorMap = form.errors as Record<string, string | undefined>;

    return (
        <div className="mx-auto flex w-full max-w-5xl flex-1 flex-col gap-6 p-4 md:p-6">
            <Head title="Onboard Farm" />

            <PageHero
                eyebrow="Guided Setup"
                title="Launch your farm in minutes"
                description="Choose an enterprise blueprint and Farmwell automatically provisions your production units, starter batch, tasks, feed/input catalog, and health schedule."
                actions={
                    teamSlug ? (
                        <Link
                            href={routes.farms.index(teamSlug)}
                            className="inline-flex h-9 items-center justify-center rounded-md border border-white/25 bg-white/10 px-4 text-sm font-medium text-white hover:bg-white/20"
                        >
                            Back to farms
                        </Link>
                    ) : undefined
                }
            />

            {!canAddFarm && (
                <UpgradePromptCard
                    title="Plan limit reached (1 farm included on Starter)"
                    description="Upgrade to Pro Farm or Investor / Pilot to onboard additional farms and unlock unlimited team collaboration."
                    requiredPlan="pro"
                    teamSlug={teamSlug}
                />
            )}

            <ol className="grid grid-cols-2 gap-2 sm:grid-cols-4">
                {stepLabels.map((item) => {
                    const active = step === item.id;
                    const done = step > item.id;

                    return (
                        <li key={item.id}>
                            <button
                                type="button"
                                onClick={() => setStep(item.id)}
                                className={`flex w-full items-center gap-2 rounded-xl border px-3 py-2.5 text-left text-sm transition-colors ${
                                    active
                                        ? 'border-primary bg-primary/5 font-semibold text-primary'
                                        : done
                                          ? 'border-emerald-500/30 bg-emerald-500/5 text-emerald-700 dark:text-emerald-300'
                                          : 'bg-card text-muted-foreground hover:bg-accent/50'
                                }`}
                            >
                                <span
                                    className={`flex size-6 shrink-0 items-center justify-center rounded-full text-xs font-semibold ${
                                        active
                                            ? 'bg-primary text-primary-foreground'
                                            : done
                                              ? 'bg-emerald-600 text-white'
                                              : 'bg-muted text-muted-foreground'
                                    }`}
                                >
                                    {done ? (
                                        <CheckCircle2 className="size-3.5" />
                                    ) : (
                                        item.id
                                    )}
                                </span>
                                <span className="truncate">{item.title}</span>
                            </button>
                        </li>
                    );
                })}
            </ol>

            <form onSubmit={handleSubmit} className="space-y-6">
                {step === 1 && (
                    <section className="space-y-5 rounded-2xl border bg-card p-6">
                        <div>
                            <h2 className="text-lg font-semibold">
                                Choose your enterprise blueprint
                            </h2>
                            <p className="text-sm text-muted-foreground">
                                You can customize every unit, date, and starter
                                item in the next steps.
                            </p>
                        </div>

                        <div className="grid gap-4 md:grid-cols-2">
                            {templates.map((template) => {
                                const Icon = templateIcon(template.farmType);
                                const selected =
                                    form.data.template_key === template.key;

                                return (
                                    <button
                                        key={template.key}
                                        type="button"
                                        onClick={() => applyTemplate(template)}
                                        className={`flex flex-col items-start gap-3 rounded-2xl border p-5 text-left transition-all ${
                                            selected
                                                ? 'border-primary bg-primary/5 ring-2 ring-primary/20'
                                                : 'bg-background hover:border-primary/40 hover:bg-accent/30'
                                        }`}
                                    >
                                        <div className="flex w-full items-start justify-between gap-3">
                                            <span className="flex size-10 items-center justify-center rounded-xl bg-accent text-accent-foreground">
                                                <Icon className="size-5" />
                                            </span>
                                            {selected && (
                                                <CheckCircle2 className="size-5 text-primary" />
                                            )}
                                        </div>
                                        <div>
                                            <h3 className="font-semibold">
                                                {template.name}
                                            </h3>
                                            <p className="mt-1 text-sm text-muted-foreground">
                                                {template.tagline}
                                            </p>
                                        </div>
                                        <div className="flex flex-wrap gap-2 text-xs text-muted-foreground">
                                            <span className="rounded-full bg-muted px-2.5 py-0.5">
                                                {template.defaultDurationDays}d
                                                cycle
                                            </span>
                                            <span className="rounded-full bg-muted px-2.5 py-0.5">
                                                {template.starterTasks.length}{' '}
                                                tasks
                                            </span>
                                            <span className="rounded-full bg-muted px-2.5 py-0.5">
                                                {
                                                    template.starterInventory
                                                        .length
                                                }{' '}
                                                stock items
                                            </span>
                                        </div>
                                    </button>
                                );
                            })}
                        </div>

                        <div className="flex justify-end">
                            <Button
                                type="button"
                                className="min-h-11 w-full sm:min-h-9 sm:w-auto"
                                onClick={() => setStep(2)}
                            >
                                Continue to Farm Profile
                                <ArrowRight className="ml-2 size-4" />
                            </Button>
                        </div>
                    </section>
                )}

                {step === 2 && (
                    <section className="space-y-5 rounded-2xl border bg-card p-6">
                        <h2 className="text-lg font-semibold">Farm profile</h2>

                        <div className="grid gap-4 md:grid-cols-2">
                            <div className="grid gap-1.5">
                                <Label htmlFor="onboard-farm-name">
                                    Farm name
                                </Label>
                                <Input
                                    id="onboard-farm-name"
                                    value={form.data.farm_name}
                                    onChange={(e) =>
                                        form.setData(
                                            'farm_name',
                                            e.target.value,
                                        )
                                    }
                                    placeholder="e.g. Greenvale Poultry Farm"
                                    required
                                />
                                <InputError message={form.errors.farm_name} />
                            </div>
                            <div className="grid gap-1.5">
                                <Label htmlFor="onboard-farm-type">
                                    Farm type
                                </Label>
                                <select
                                    id="onboard-farm-type"
                                    value={form.data.farm_type}
                                    onChange={(e) =>
                                        form.setData(
                                            'farm_type',
                                            e.target.value,
                                        )
                                    }
                                    className={nativeSelectClass}
                                >
                                    {options.farmTypes.map((opt) => (
                                        <option
                                            key={opt.value}
                                            value={opt.value}
                                        >
                                            {opt.label}
                                        </option>
                                    ))}
                                </select>
                                <InputError message={form.errors.farm_type} />
                            </div>
                            <div className="grid gap-1.5">
                                <Label htmlFor="onboard-location">
                                    Location
                                </Label>
                                <Input
                                    id="onboard-location"
                                    value={form.data.location}
                                    onChange={(e) =>
                                        form.setData('location', e.target.value)
                                    }
                                    placeholder="Town, LGA, or State"
                                />
                                <InputError message={form.errors.location} />
                            </div>
                            <div className="grid gap-1.5">
                                <Label htmlFor="onboard-currency">
                                    Operating currency (3-letter ISO)
                                </Label>
                                <Input
                                    id="onboard-currency"
                                    value={form.data.currency}
                                    maxLength={3}
                                    onChange={(e) =>
                                        form.setData(
                                            'currency',
                                            e.target.value.toUpperCase(),
                                        )
                                    }
                                    placeholder="NGN"
                                />
                                <InputError message={form.errors.currency} />
                            </div>
                            <div className="grid gap-1.5">
                                <Label htmlFor="onboard-contact-name">
                                    Site manager / contact name
                                </Label>
                                <Input
                                    id="onboard-contact-name"
                                    value={form.data.contact_name}
                                    onChange={(e) =>
                                        form.setData(
                                            'contact_name',
                                            e.target.value,
                                        )
                                    }
                                    placeholder="Optional"
                                />
                            </div>
                            <div className="grid gap-1.5">
                                <Label htmlFor="onboard-contact-phone">
                                    Contact phone
                                </Label>
                                <Input
                                    id="onboard-contact-phone"
                                    value={form.data.contact_phone}
                                    onChange={(e) =>
                                        form.setData(
                                            'contact_phone',
                                            e.target.value,
                                        )
                                    }
                                    placeholder="Optional"
                                />
                            </div>
                            <div className="grid gap-1.5 md:col-span-2">
                                <Label htmlFor="onboard-description">
                                    Description
                                </Label>
                                <textarea
                                    id="onboard-description"
                                    rows={2}
                                    value={form.data.description}
                                    onChange={(e) =>
                                        form.setData(
                                            'description',
                                            e.target.value,
                                        )
                                    }
                                    className={nativeTextareaClass}
                                    placeholder="Optional overview of the site and operations"
                                />
                            </div>
                        </div>

                        <div className="rounded-xl border bg-muted/40 p-4">
                            <label className="flex items-start gap-3">
                                <input
                                    type="checkbox"
                                    checked={form.data.investor_mode}
                                    disabled={!allowsInvestorMode}
                                    onChange={(e) =>
                                        form.setData(
                                            'investor_mode',
                                            e.target.checked,
                                        )
                                    }
                                    className="mt-1 size-4 accent-primary"
                                />
                                <span className="text-sm">
                                    <strong className="block font-medium">
                                        Enable Investor Transparency Mode
                                    </strong>
                                    <span className="text-muted-foreground">
                                        {allowsInvestorMode ? (
                                            'Leave unchecked if this is a standalone self-funded farm. You can always enable it later in Team Settings.'
                                        ) : (
                                            <>
                                                Requires Investor / Pilot plan.{' '}
                                                {teamSlug && (
                                                    <Link
                                                        href={routes.billing.show(
                                                            teamSlug,
                                                        )}
                                                        className="font-medium text-primary underline underline-offset-4"
                                                    >
                                                        View plans &amp; billing
                                                    </Link>
                                                )}
                                            </>
                                        )}
                                    </span>
                                </span>
                            </label>
                            <InputError message={form.errors.investor_mode} />
                        </div>

                        <div className="flex flex-col-reverse gap-2 sm:flex-row sm:justify-between">
                            <Button
                                type="button"
                                variant="outline"
                                className="min-h-11 w-full sm:min-h-9 sm:w-auto"
                                onClick={() => setStep(1)}
                            >
                                <ArrowLeft className="mr-2 size-4" />
                                Back
                            </Button>
                            <Button
                                type="button"
                                className="min-h-11 w-full sm:min-h-9 sm:w-auto"
                                onClick={() => setStep(3)}
                            >
                                Continue to Units &amp; Batch
                                <ArrowRight className="ml-2 size-4" />
                            </Button>
                        </div>
                    </section>
                )}

                {step === 3 && (
                    <section className="space-y-6 rounded-2xl border bg-card p-6">
                        <div className="flex flex-wrap items-center justify-between gap-2">
                            <div>
                                <h2 className="text-lg font-semibold">
                                    Production units (
                                    {form.data.farm_type === 'aquaculture'
                                        ? 'Ponds / Tanks'
                                        : form.data.farm_type === 'poultry'
                                          ? 'Houses / Pens'
                                          : 'Fields / Plots'}
                                    )
                                </h2>
                                <p className="text-sm text-muted-foreground">
                                    Add 1 to 10 physical units on this farm.
                                </p>
                            </div>
                            <Button
                                type="button"
                                variant="outline"
                                size="sm"
                                disabled={form.data.units.length >= 10}
                                onClick={addUnit}
                            >
                                <Plus className="mr-1.5 size-4" />
                                Add unit
                            </Button>
                        </div>

                        <InputError message={errorMap.units} />

                        <div className="space-y-3">
                            {form.data.units.map((unit, idx) => (
                                <div
                                    key={idx}
                                    className="grid gap-3 rounded-xl border bg-muted/30 p-4 md:grid-cols-4"
                                >
                                    <div className="grid gap-1.5 md:col-span-2">
                                        <Label>Unit name</Label>
                                        <Input
                                            value={unit.name}
                                            onChange={(e) =>
                                                updateUnit(
                                                    idx,
                                                    'name',
                                                    e.target.value,
                                                )
                                            }
                                            required
                                        />
                                        <InputError
                                            message={
                                                errorMap[`units.${idx}.name`]
                                            }
                                        />
                                    </div>
                                    <div className="grid gap-1.5">
                                        <Label>Type</Label>
                                        <select
                                            value={unit.unit_type}
                                            onChange={(e) =>
                                                updateUnit(
                                                    idx,
                                                    'unit_type',
                                                    e.target.value,
                                                )
                                            }
                                            className={nativeSelectClass}
                                        >
                                            {options.productionUnitTypes.map(
                                                (opt) => (
                                                    <option
                                                        key={opt.value}
                                                        value={opt.value}
                                                    >
                                                        {opt.label}
                                                    </option>
                                                ),
                                            )}
                                        </select>
                                    </div>
                                    <div className="grid gap-1.5">
                                        <Label>Size &amp; unit</Label>
                                        <div className="flex gap-1.5">
                                            <Input
                                                type="number"
                                                inputMode="decimal"
                                                min="0"
                                                step="0.01"
                                                placeholder="Size"
                                                value={unit.size}
                                                onChange={(e) =>
                                                    updateUnit(
                                                        idx,
                                                        'size',
                                                        e.target.value,
                                                    )
                                                }
                                            />
                                            <Input
                                                placeholder="sqm/acres"
                                                className="w-24"
                                                value={unit.size_unit}
                                                onChange={(e) =>
                                                    updateUnit(
                                                        idx,
                                                        'size_unit',
                                                        e.target.value,
                                                    )
                                                }
                                            />
                                        </div>
                                    </div>
                                    {(form.data.farm_type === 'aquaculture' ||
                                        form.data.farm_type === 'crop') && (
                                        <div className="grid gap-1.5 md:col-span-2">
                                            <Label>Water source</Label>
                                            <Input
                                                placeholder="e.g. Borehole, Rain-fed, Drip"
                                                value={unit.water_source}
                                                onChange={(e) =>
                                                    updateUnit(
                                                        idx,
                                                        'water_source',
                                                        e.target.value,
                                                    )
                                                }
                                            />
                                        </div>
                                    )}
                                    {form.data.farm_type === 'poultry' && (
                                        <div className="grid gap-1.5 md:col-span-2">
                                            <Label>Housing system</Label>
                                            <Input
                                                placeholder="e.g. Deep litter, Battery cage"
                                                value={unit.housing_system}
                                                onChange={(e) =>
                                                    updateUnit(
                                                        idx,
                                                        'housing_system',
                                                        e.target.value,
                                                    )
                                                }
                                            />
                                        </div>
                                    )}
                                    <div className="flex items-end justify-between md:col-span-2">
                                        <div className="grid flex-1 gap-1.5">
                                            <Label>Capacity</Label>
                                            <Input
                                                placeholder="e.g. 1000 birds / 2000 fish"
                                                value={unit.capacity}
                                                onChange={(e) =>
                                                    updateUnit(
                                                        idx,
                                                        'capacity',
                                                        e.target.value,
                                                    )
                                                }
                                            />
                                        </div>
                                        {form.data.units.length > 1 && (
                                            <Button
                                                type="button"
                                                variant="ghost"
                                                size="icon"
                                                className="ml-2 text-destructive"
                                                aria-label={`Remove ${unit.name || 'unit'}`}
                                                onClick={() => removeUnit(idx)}
                                            >
                                                <Trash2 className="size-4" />
                                            </Button>
                                        )}
                                    </div>
                                </div>
                            ))}
                        </div>

                        <div className="border-t pt-5">
                            <h3 className="text-base font-semibold">
                                First production cycle / batch
                            </h3>
                            <div className="mt-4 grid gap-4 md:grid-cols-2">
                                <div className="grid gap-1.5">
                                    <Label htmlFor="onboard-cycle-name">
                                        Batch / cycle name
                                    </Label>
                                    <Input
                                        id="onboard-cycle-name"
                                        value={form.data.cycle_name}
                                        onChange={(e) =>
                                            form.setData(
                                                'cycle_name',
                                                e.target.value,
                                            )
                                        }
                                        required
                                    />
                                    <InputError
                                        message={form.errors.cycle_name}
                                    />
                                </div>
                                <div className="grid gap-1.5">
                                    <Label htmlFor="onboard-commodity">
                                        Primary commodity
                                    </Label>
                                    <Input
                                        id="onboard-commodity"
                                        value={form.data.commodity_name}
                                        onChange={(e) =>
                                            form.setData(
                                                'commodity_name',
                                                e.target.value,
                                            )
                                        }
                                        required
                                    />
                                    <InputError
                                        message={form.errors.commodity_name}
                                    />
                                </div>
                                {availableSubtypes.length > 0 && (
                                    <div className="grid gap-1.5">
                                        <Label htmlFor="onboard-subtype">
                                            Enterprise subtype
                                        </Label>
                                        <select
                                            id="onboard-subtype"
                                            value={form.data.enterprise_subtype}
                                            onChange={(e) =>
                                                form.setData(
                                                    'enterprise_subtype',
                                                    e.target.value,
                                                )
                                            }
                                            className={nativeSelectClass}
                                        >
                                            <option value="">
                                                Select subtype
                                            </option>
                                            {availableSubtypes.map((opt) => (
                                                <option
                                                    key={opt.value}
                                                    value={opt.value}
                                                >
                                                    {opt.label}
                                                </option>
                                            ))}
                                        </select>
                                    </div>
                                )}
                                <div className="grid gap-1.5">
                                    <Label htmlFor="onboard-breed">
                                        Breed / variety
                                    </Label>
                                    <Input
                                        id="onboard-breed"
                                        value={form.data.breed_or_variety}
                                        onChange={(e) =>
                                            form.setData(
                                                'breed_or_variety',
                                                e.target.value,
                                            )
                                        }
                                        placeholder="Optional"
                                    />
                                </div>
                                <div className="grid gap-1.5">
                                    <Label htmlFor="onboard-start">
                                        Planned start date
                                    </Label>
                                    <Input
                                        id="onboard-start"
                                        type="date"
                                        value={form.data.planned_start_on}
                                        onChange={(e) =>
                                            form.setData(
                                                'planned_start_on',
                                                e.target.value,
                                            )
                                        }
                                        required
                                    />
                                    <InputError
                                        message={form.errors.planned_start_on}
                                    />
                                </div>
                                <div className="grid gap-1.5">
                                    <Label htmlFor="onboard-end">
                                        Target end / harvest date
                                    </Label>
                                    <Input
                                        id="onboard-end"
                                        type="date"
                                        value={form.data.planned_end_on}
                                        onChange={(e) =>
                                            form.setData(
                                                'planned_end_on',
                                                e.target.value,
                                            )
                                        }
                                    />
                                    <InputError
                                        message={form.errors.planned_end_on}
                                    />
                                </div>
                                {isStockFarm ? (
                                    <>
                                        <div className="grid gap-1.5">
                                            <Label htmlFor="onboard-stock">
                                                Initial stock count (
                                                {form.data.farm_type ===
                                                'poultry'
                                                    ? 'birds'
                                                    : 'fish'}
                                                )
                                            </Label>
                                            <Input
                                                id="onboard-stock"
                                                type="number"
                                                inputMode="numeric"
                                                min="0"
                                                value={
                                                    form.data
                                                        .initial_stock_count
                                                }
                                                onChange={(e) =>
                                                    form.setData(
                                                        'initial_stock_count',
                                                        e.target.value,
                                                    )
                                                }
                                            />
                                        </div>
                                        <div className="grid gap-1.5">
                                            <Label htmlFor="onboard-target-weight">
                                                Target harvest weight (g)
                                            </Label>
                                            <Input
                                                id="onboard-target-weight"
                                                type="number"
                                                inputMode="decimal"
                                                min="0"
                                                value={
                                                    form.data.target_weight_g
                                                }
                                                onChange={(e) =>
                                                    form.setData(
                                                        'target_weight_g',
                                                        e.target.value,
                                                    )
                                                }
                                            />
                                        </div>
                                    </>
                                ) : (
                                    <div className="grid gap-1.5">
                                        <Label htmlFor="onboard-stage">
                                            Current crop stage
                                        </Label>
                                        <select
                                            id="onboard-stage"
                                            value={
                                                form.data.current_growth_stage
                                            }
                                            onChange={(e) =>
                                                form.setData(
                                                    'current_growth_stage',
                                                    e.target.value,
                                                )
                                            }
                                            className={nativeSelectClass}
                                        >
                                            <option value="">
                                                Select stage
                                            </option>
                                            {options.cropGrowthStages.map(
                                                (stage) => (
                                                    <option
                                                        key={stage.value}
                                                        value={stage.value}
                                                    >
                                                        {stage.label}
                                                    </option>
                                                ),
                                            )}
                                        </select>
                                    </div>
                                )}
                            </div>
                        </div>

                        <div className="flex flex-col-reverse gap-2 sm:flex-row sm:justify-between">
                            <Button
                                type="button"
                                variant="outline"
                                className="min-h-11 w-full sm:min-h-9 sm:w-auto"
                                onClick={() => setStep(2)}
                            >
                                <ArrowLeft className="mr-2 size-4" />
                                Back
                            </Button>
                            <Button
                                type="button"
                                className="min-h-11 w-full sm:min-h-9 sm:w-auto"
                                onClick={() => setStep(4)}
                            >
                                Review Starter Kit
                                <ArrowRight className="ml-2 size-4" />
                            </Button>
                        </div>
                    </section>
                )}

                {step === 4 && (
                    <section className="space-y-5 rounded-2xl border bg-card p-6">
                        <h2 className="text-lg font-semibold">
                            Starter automation &amp; launch
                        </h2>
                        <div className="grid gap-3 md:grid-cols-3">
                            <label className="flex items-start gap-3 rounded-xl border p-4">
                                <input
                                    type="checkbox"
                                    checked={form.data.create_starter_tasks}
                                    onChange={(e) =>
                                        form.setData(
                                            'create_starter_tasks',
                                            e.target.checked,
                                        )
                                    }
                                    className="mt-1 size-4 accent-primary"
                                />
                                <span className="text-sm">
                                    <strong className="block font-medium">
                                        Starter tasks
                                    </strong>
                                    <span className="text-muted-foreground">
                                        Pre-load{' '}
                                        {selectedTemplate?.starterTasks
                                            .length ?? 0}{' '}
                                        {(selectedTemplate?.starterTasks
                                            .length ?? 0) === 1
                                            ? 'key milestone reminder'
                                            : 'key milestone reminders'}
                                        .
                                    </span>
                                </span>
                            </label>
                            <label className="flex items-start gap-3 rounded-xl border p-4">
                                <input
                                    type="checkbox"
                                    checked={form.data.create_starter_inventory}
                                    onChange={(e) =>
                                        form.setData(
                                            'create_starter_inventory',
                                            e.target.checked,
                                        )
                                    }
                                    className="mt-1 size-4 accent-primary"
                                />
                                <span className="text-sm">
                                    <strong className="block font-medium">
                                        Stock catalog
                                    </strong>
                                    <span className="text-muted-foreground">
                                        Pre-create{' '}
                                        {selectedTemplate?.starterInventory
                                            .length ?? 0}{' '}
                                        feed/input items.
                                    </span>
                                </span>
                            </label>
                            <label className="flex items-start gap-3 rounded-xl border p-4">
                                <input
                                    type="checkbox"
                                    checked={form.data.create_health_schedule}
                                    onChange={(e) =>
                                        form.setData(
                                            'create_health_schedule',
                                            e.target.checked,
                                        )
                                    }
                                    className="mt-1 size-4 accent-primary"
                                />
                                <span className="text-sm">
                                    <strong className="block font-medium">
                                        Health schedule
                                    </strong>
                                    <span className="text-muted-foreground">
                                        Schedule vaccinations, biosecurity, or
                                        spray reminders.
                                    </span>
                                </span>
                            </label>
                        </div>

                        <div className="rounded-xl border bg-muted/40 p-4 text-sm">
                            <p className="font-medium">Summary</p>
                            <p className="mt-1 text-muted-foreground">
                                Farm:{' '}
                                <strong>
                                    {form.data.farm_name || 'Untitled Farm'}
                                </strong>{' '}
                                ({form.data.farm_type}) ·{' '}
                                {form.data.units.length} unit(s) · Batch/Cycle:{' '}
                                <strong>
                                    {form.data.cycle_name || 'First Cycle'}
                                </strong>
                            </p>
                        </div>

                        <div className="flex flex-col-reverse gap-2 sm:flex-row sm:justify-between">
                            <Button
                                type="button"
                                variant="outline"
                                className="min-h-11 w-full sm:min-h-9 sm:w-auto"
                                onClick={() => setStep(3)}
                            >
                                <ArrowLeft className="mr-2 size-4" />
                                Back
                            </Button>
                            <Button
                                type="submit"
                                disabled={form.processing || !canAddFarm}
                                className="min-h-11 w-full sm:min-h-9 sm:w-auto"
                            >
                                {form.processing
                                    ? 'Launching farm...'
                                    : 'Launch farm workspace'}
                            </Button>
                        </div>
                    </section>
                )}
            </form>
        </div>
    );
}
