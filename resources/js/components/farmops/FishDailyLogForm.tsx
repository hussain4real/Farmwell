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
import { nativeSelectClass, nativeTextareaClass, todayIso } from './formStyles';
import type { LogInventoryOption, LogUnitOption } from './types';

export type FishDailyLogFormProps = {
    teamSlug: string;
    farmId: number;
    cycleId: number;
    units: LogUnitOption[];
    inventoryItems: LogInventoryOption[];
    onSaved?: () => void;
};

export function FishDailyLogForm({
    teamSlug,
    farmId,
    cycleId,
    units,
    inventoryItems,
    onSaved,
}: FishDailyLogFormProps) {
    const form = useForm({
        domain: 'aquaculture',
        log_date: todayIso(),
        production_unit_id: units[0]?.id ? String(units[0].id) : '',
        feed_used_kg: '',
        feed_pellet_size_mm: '',
        inventory_item_id: '',
        water_ph: '',
        water_temp_c: '',
        dissolved_oxygen_mg_l: '',
        ammonia_mg_l: '',
        water_exchanged: false,
        mortality_count: '0',
        average_weight_g: '',
        notes: '',
        evidence: [] as File[],
    });

    const feedInventoryItems = useMemo(
        () =>
            inventoryItems.filter(
                (item) =>
                    item.category === 'feed' || item.category === 'medication',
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
                domain: 'aquaculture',
                label: 'Fish pond daily log',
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
            water_exchanged: data.water_exchanged ? '1' : '0',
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
                <Label htmlFor="fish-log-date">Log date</Label>
                <Input
                    id="fish-log-date"
                    name="log_date"
                    type="date"
                    value={form.data.log_date}
                    onChange={(e) => form.setData('log_date', e.target.value)}
                    required
                />
                <InputError message={form.errors.log_date} />
            </div>

            <div className="grid gap-1.5">
                <Label htmlFor="fish-log-unit">Pond / Tank</Label>
                <select
                    id="fish-log-unit"
                    name="production_unit_id"
                    value={form.data.production_unit_id}
                    onChange={(e) =>
                        form.setData('production_unit_id', e.target.value)
                    }
                    className={nativeSelectClass}
                >
                    <option value="">All cycle ponds</option>
                    {units.map((unit) => (
                        <option key={unit.id} value={String(unit.id)}>
                            {unit.name}
                        </option>
                    ))}
                </select>
                <InputError message={form.errors.production_unit_id} />
            </div>

            <div className="grid gap-1.5">
                <Label htmlFor="fish-feed">Feed given (kg)</Label>
                <Input
                    id="fish-feed"
                    name="feed_used_kg"
                    type="number"
                    inputMode="decimal"
                    min="0"
                    step="0.01"
                    placeholder="e.g. 15"
                    value={form.data.feed_used_kg}
                    onChange={(e) =>
                        form.setData('feed_used_kg', e.target.value)
                    }
                />
                <InputError message={form.errors.feed_used_kg} />
            </div>

            <div className="grid gap-1.5">
                <Label htmlFor="fish-pellet">Pellet size</Label>
                <Input
                    id="fish-pellet"
                    name="feed_pellet_size_mm"
                    placeholder="e.g. 2mm, 4mm, 6mm"
                    value={form.data.feed_pellet_size_mm}
                    onChange={(e) =>
                        form.setData('feed_pellet_size_mm', e.target.value)
                    }
                />
                <InputError message={form.errors.feed_pellet_size_mm} />
            </div>

            {feedInventoryItems.length > 0 && (
                <div className="grid gap-1.5 sm:col-span-2">
                    <Label htmlFor="fish-stock-item">
                        Deduct from feed stock (optional)
                    </Label>
                    <select
                        id="fish-stock-item"
                        name="inventory_item_id"
                        value={form.data.inventory_item_id}
                        onChange={(e) =>
                            form.setData('inventory_item_id', e.target.value)
                        }
                        className={nativeSelectClass}
                    >
                        <option value="">Do not deduct stock</option>
                        {feedInventoryItems.map((item) => (
                            <option key={item.id} value={String(item.id)}>
                                {item.name} ({item.currentQuantity} {item.unit}{' '}
                                left)
                            </option>
                        ))}
                    </select>
                    <InputError message={form.errors.inventory_item_id} />
                </div>
            )}

            <div className="grid gap-3 rounded-xl border bg-cyan-50/40 p-3.5 sm:col-span-2 sm:grid-cols-2 dark:bg-cyan-950/20">
                <p className="text-xs font-semibold text-cyan-900 sm:col-span-2 dark:text-cyan-200">
                    Water quality readings (safe targets: pH 6.5–8.5, DO ≥ 4.0
                    mg/L, Ammonia ≤ 0.5 mg/L)
                </p>
                <div className="grid gap-1.5">
                    <Label htmlFor="fish-ph">Water pH</Label>
                    <Input
                        id="fish-ph"
                        name="water_ph"
                        type="number"
                        inputMode="decimal"
                        min="0"
                        max="14"
                        step="0.01"
                        placeholder="7.2"
                        value={form.data.water_ph}
                        onChange={(e) =>
                            form.setData('water_ph', e.target.value)
                        }
                    />
                    <InputError message={form.errors.water_ph} />
                </div>
                <div className="grid gap-1.5">
                    <Label htmlFor="fish-temp">Temperature (°C)</Label>
                    <Input
                        id="fish-temp"
                        name="water_temp_c"
                        type="number"
                        inputMode="decimal"
                        min="0"
                        max="60"
                        step="0.1"
                        placeholder="28.0"
                        value={form.data.water_temp_c}
                        onChange={(e) =>
                            form.setData('water_temp_c', e.target.value)
                        }
                    />
                    <InputError message={form.errors.water_temp_c} />
                </div>
                <div className="grid gap-1.5">
                    <Label htmlFor="fish-do">Dissolved oxygen (mg/L)</Label>
                    <Input
                        id="fish-do"
                        name="dissolved_oxygen_mg_l"
                        type="number"
                        inputMode="decimal"
                        min="0"
                        max="30"
                        step="0.01"
                        placeholder="5.5"
                        value={form.data.dissolved_oxygen_mg_l}
                        onChange={(e) =>
                            form.setData(
                                'dissolved_oxygen_mg_l',
                                e.target.value,
                            )
                        }
                    />
                    <InputError message={form.errors.dissolved_oxygen_mg_l} />
                </div>
                <div className="grid gap-1.5">
                    <Label htmlFor="fish-ammonia">Ammonia (mg/L)</Label>
                    <Input
                        id="fish-ammonia"
                        name="ammonia_mg_l"
                        type="number"
                        inputMode="decimal"
                        min="0"
                        max="20"
                        step="0.001"
                        placeholder="0.10"
                        value={form.data.ammonia_mg_l}
                        onChange={(e) =>
                            form.setData('ammonia_mg_l', e.target.value)
                        }
                    />
                    <InputError message={form.errors.ammonia_mg_l} />
                </div>
                <label className="flex min-h-10 items-center gap-2.5 text-sm sm:col-span-2">
                    <input
                        type="checkbox"
                        checked={form.data.water_exchanged}
                        onChange={(e) =>
                            form.setData('water_exchanged', e.target.checked)
                        }
                        className="size-4 accent-primary"
                    />
                    <span>Water flush / partial exchange performed today</span>
                </label>
            </div>

            <div className="grid gap-1.5">
                <Label htmlFor="fish-mortality">Mortality count</Label>
                <Input
                    id="fish-mortality"
                    name="mortality_count"
                    type="number"
                    inputMode="numeric"
                    min="0"
                    value={form.data.mortality_count}
                    onChange={(e) =>
                        form.setData('mortality_count', e.target.value)
                    }
                />
                <InputError message={form.errors.mortality_count} />
            </div>

            <div className="grid gap-1.5">
                <Label htmlFor="fish-weight">Sample avg weight (g)</Label>
                <Input
                    id="fish-weight"
                    name="average_weight_g"
                    type="number"
                    inputMode="decimal"
                    min="0"
                    step="0.1"
                    placeholder="e.g. 320"
                    value={form.data.average_weight_g}
                    onChange={(e) =>
                        form.setData('average_weight_g', e.target.value)
                    }
                />
                <InputError message={form.errors.average_weight_g} />
            </div>

            <div className="grid gap-1.5 sm:col-span-2">
                <Label htmlFor="fish-notes">Feeding response &amp; notes</Label>
                <textarea
                    id="fish-notes"
                    name="notes"
                    rows={2}
                    placeholder="Swimming behavior, water color, appetite..."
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
                    label="Photo evidence (optional)"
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
                    Save pond log
                </Button>
            </div>
        </form>
    );
}

export default FishDailyLogForm;
