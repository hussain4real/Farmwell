import { useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';
import { useMemo } from 'react';
import { toast } from 'sonner';
import { EvidenceUploader, InputError } from '@/components/common';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { enqueueOfflineLog } from '@/lib/offlineLogQueue';
import type { OfflineLogPayload } from '@/lib/offlineLogQueue';
import { routes } from '@/routes';
import type { FarmOption } from '@/types';
import { nativeSelectClass, nativeTextareaClass, todayIso } from './formStyles';
import type { LogInventoryOption, LogUnitOption } from './types';

export type CropDailyLogFormProps = {
    teamSlug: string;
    farmId: number;
    cycleId: number;
    units: LogUnitOption[];
    inventoryItems: LogInventoryOption[];
    growthStages: FarmOption[];
    pestPressures: FarmOption[];
    currentGrowthStage?: string | null;
    onSaved?: () => void;
};

export function CropDailyLogForm({
    teamSlug,
    farmId,
    cycleId,
    units,
    inventoryItems,
    growthStages,
    pestPressures,
    currentGrowthStage,
    onSaved,
}: CropDailyLogFormProps) {
    const form = useForm({
        domain: 'crop',
        log_date: todayIso(),
        production_unit_id: units[0]?.id ? String(units[0].id) : '',
        growth_stage: currentGrowthStage ?? '',
        pest_pressure: 'none',
        rainfall_mm: '',
        irrigation_applied: false,
        disease_observed: '',
        input_applied_name: '',
        input_applied_quantity: '',
        input_applied_unit: '',
        inventory_item_id: '',
        notes: '',
        evidence: [] as File[],
    });

    const cropInventoryItems = useMemo(
        () =>
            inventoryItems.filter((item) =>
                ['seed', 'fertilizer', 'agrochemical', 'other'].includes(
                    item.category ?? '',
                ),
            ),
        [inventoryItems],
    );

    const handleSubmit = (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();

        const targetUrl = routes.farms.productionCycles.productionLogsStore(
            teamSlug,
            farmId,
            cycleId,
        );

        if (typeof navigator !== 'undefined' && navigator.onLine === false) {
            const payload: OfflineLogPayload = {};

            for (const [key, value] of Object.entries(form.data)) {
                if (key === 'evidence') {
                    continue;
                }

                if (typeof value === 'boolean') {
                    payload[key] = value ? '1' : '0';
                } else if (typeof value === 'string' && value !== '') {
                    payload[key] = value;
                }
            }

            enqueueOfflineLog({
                url: targetUrl,
                domain: 'crop',
                label: 'Crop daily log',
                payload,
            });
            form.reset();
            toast.success(
                'Saved offline — will sync automatically when back online.',
            );
            onSaved?.();

            return;
        }

        form.transform((data) => ({
            ...data,
            irrigation_applied: data.irrigation_applied ? '1' : '0',
        }));

        form.post(targetUrl, {
            forceFormData: form.data.evidence.length > 0,
            preserveScroll: true,
            onSuccess: () => {
                form.reset();
                onSaved?.();
            },
        });
    };

    return (
        <form onSubmit={handleSubmit} className="grid gap-4 sm:grid-cols-2">
            <div className="grid gap-1.5">
                <Label htmlFor="crop-log-date">Log date</Label>
                <Input
                    id="crop-log-date"
                    name="log_date"
                    type="date"
                    value={form.data.log_date}
                    onChange={(e) => form.setData('log_date', e.target.value)}
                    required
                />
                <InputError message={form.errors.log_date} />
            </div>

            <div className="grid gap-1.5">
                <Label htmlFor="crop-log-unit">Field / Plot</Label>
                <select
                    id="crop-log-unit"
                    name="production_unit_id"
                    value={form.data.production_unit_id}
                    onChange={(e) =>
                        form.setData('production_unit_id', e.target.value)
                    }
                    className={nativeSelectClass}
                >
                    <option value="">All cycle plots</option>
                    {units.map((unit) => (
                        <option key={unit.id} value={String(unit.id)}>
                            {unit.name}
                        </option>
                    ))}
                </select>
                <InputError message={form.errors.production_unit_id} />
            </div>

            <div className="grid gap-1.5">
                <Label htmlFor="crop-growth-stage">Growth stage</Label>
                <select
                    id="crop-growth-stage"
                    name="growth_stage"
                    value={form.data.growth_stage}
                    onChange={(e) =>
                        form.setData('growth_stage', e.target.value)
                    }
                    className={nativeSelectClass}
                >
                    <option value="">Unchanged</option>
                    {growthStages.map((stage) => (
                        <option key={stage.value} value={stage.value}>
                            {stage.label}
                        </option>
                    ))}
                </select>
                <InputError message={form.errors.growth_stage} />
            </div>

            <div className="grid gap-1.5">
                <Label htmlFor="crop-pest-pressure">Pest pressure</Label>
                <select
                    id="crop-pest-pressure"
                    name="pest_pressure"
                    value={form.data.pest_pressure}
                    onChange={(e) =>
                        form.setData('pest_pressure', e.target.value)
                    }
                    className={nativeSelectClass}
                >
                    {pestPressures.map((pressure) => (
                        <option key={pressure.value} value={pressure.value}>
                            {pressure.label}
                        </option>
                    ))}
                </select>
                <InputError message={form.errors.pest_pressure} />
            </div>

            <div className="grid gap-1.5">
                <Label htmlFor="crop-rainfall">Rainfall (mm)</Label>
                <Input
                    id="crop-rainfall"
                    name="rainfall_mm"
                    type="number"
                    inputMode="decimal"
                    min="0"
                    step="0.1"
                    placeholder="0"
                    value={form.data.rainfall_mm}
                    onChange={(e) =>
                        form.setData('rainfall_mm', e.target.value)
                    }
                />
                <InputError message={form.errors.rainfall_mm} />
            </div>

            <div className="flex items-end pb-2">
                <label className="flex items-center gap-2 text-sm">
                    <input
                        type="checkbox"
                        checked={form.data.irrigation_applied}
                        onChange={(e) =>
                            form.setData('irrigation_applied', e.target.checked)
                        }
                        className="size-4 accent-primary"
                    />
                    <span>Irrigation applied today</span>
                </label>
            </div>

            <div className="grid gap-1.5 sm:col-span-2">
                <Label htmlFor="crop-disease">
                    Disease / deficiency observed
                </Label>
                <Input
                    id="crop-disease"
                    name="disease_observed"
                    placeholder="e.g. Early blight on lower leaves, nitrogen yellowing"
                    value={form.data.disease_observed}
                    onChange={(e) =>
                        form.setData('disease_observed', e.target.value)
                    }
                />
                <InputError message={form.errors.disease_observed} />
            </div>

            <div className="grid gap-1.5">
                <Label htmlFor="crop-input-name">
                    Input applied (fertilizer/spray)
                </Label>
                <Input
                    id="crop-input-name"
                    name="input_applied_name"
                    placeholder="e.g. NPK 15-15-15"
                    value={form.data.input_applied_name}
                    onChange={(e) =>
                        form.setData('input_applied_name', e.target.value)
                    }
                />
                <InputError message={form.errors.input_applied_name} />
            </div>

            <div className="grid grid-cols-2 gap-2">
                <div className="grid gap-1.5">
                    <Label htmlFor="crop-input-qty">Quantity</Label>
                    <Input
                        id="crop-input-qty"
                        name="input_applied_quantity"
                        type="number"
                        inputMode="decimal"
                        min="0"
                        step="0.01"
                        value={form.data.input_applied_quantity}
                        onChange={(e) =>
                            form.setData(
                                'input_applied_quantity',
                                e.target.value,
                            )
                        }
                    />
                    <InputError message={form.errors.input_applied_quantity} />
                </div>
                <div className="grid gap-1.5">
                    <Label htmlFor="crop-input-unit">Unit</Label>
                    <Input
                        id="crop-input-unit"
                        name="input_applied_unit"
                        placeholder="bags / L"
                        value={form.data.input_applied_unit}
                        onChange={(e) =>
                            form.setData('input_applied_unit', e.target.value)
                        }
                    />
                    <InputError message={form.errors.input_applied_unit} />
                </div>
            </div>

            {cropInventoryItems.length > 0 && (
                <div className="grid gap-1.5 sm:col-span-2">
                    <Label htmlFor="crop-stock-item">
                        Deduct from input stock (optional)
                    </Label>
                    <select
                        id="crop-stock-item"
                        name="inventory_item_id"
                        value={form.data.inventory_item_id}
                        onChange={(e) =>
                            form.setData('inventory_item_id', e.target.value)
                        }
                        className={nativeSelectClass}
                    >
                        <option value="">Do not deduct stock</option>
                        {cropInventoryItems.map((item) => (
                            <option key={item.id} value={String(item.id)}>
                                {item.name} ({item.currentQuantity} {item.unit}{' '}
                                left)
                            </option>
                        ))}
                    </select>
                    <InputError message={form.errors.inventory_item_id} />
                </div>
            )}

            <div className="grid gap-1.5 sm:col-span-2">
                <Label htmlFor="crop-notes">Field scouting notes</Label>
                <textarea
                    id="crop-notes"
                    name="notes"
                    rows={2}
                    placeholder="Canopy cover, weed status, moisture level..."
                    className={nativeTextareaClass}
                    value={form.data.notes}
                    onChange={(e) => form.setData('notes', e.target.value)}
                />
                <InputError message={form.errors.notes} />
            </div>

            <div className="sm:col-span-2">
                <EvidenceUploader
                    files={form.data.evidence}
                    onChange={(files) => form.setData('evidence', files)}
                    label="Field photo (optional)"
                    hint="JPG, PNG, WEBP, or PDF"
                    error={form.errors.evidence}
                />
            </div>

            <div className="flex justify-end sm:col-span-2">
                <Button
                    type="submit"
                    disabled={form.processing}
                    className="min-h-11 w-full sm:min-h-9 sm:w-auto"
                >
                    Save crop log
                </Button>
            </div>
        </form>
    );
}

export default CropDailyLogForm;
