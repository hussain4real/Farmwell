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

export type PoultryDailyLogFormProps = {
    teamSlug: string;
    farmId: number;
    cycleId: number;
    units: LogUnitOption[];
    inventoryItems: LogInventoryOption[];
    isLayer?: boolean;
    onSaved?: () => void;
};

export function PoultryDailyLogForm({
    teamSlug,
    farmId,
    cycleId,
    units,
    inventoryItems,
    isLayer = false,
    onSaved,
}: PoultryDailyLogFormProps) {
    const form = useForm({
        domain: 'poultry',
        log_date: todayIso(),
        production_unit_id: units[0]?.id ? String(units[0].id) : '',
        mortality_count: '0',
        cull_count: '0',
        feed_used_kg: '',
        feed_type: '',
        inventory_item_id: '',
        water_used_liters: '',
        average_weight_g: '',
        eggs_collected: '',
        eggs_damaged: '',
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

    const estimatedCrates = useMemo(() => {
        const count = Number(form.data.eggs_collected);

        if (!count || Number.isNaN(count)) {
            return null;
        }

        return (count / 30).toFixed(1);
    }, [form.data.eggs_collected]);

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
                if (key === 'evidence' || typeof value !== 'string') {
                    continue;
                }

                if (value !== '') {
                    payload[key] = value;
                }
            }

            enqueueOfflineLog({
                url: targetUrl,
                domain: 'poultry',
                label: 'Poultry daily log',
                payload,
            });
            form.reset();
            toast.success(
                'Saved offline — will sync automatically when back online.',
            );
            onSaved?.();

            return;
        }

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
                <Label htmlFor="poultry-log-date">Log date</Label>
                <Input
                    id="poultry-log-date"
                    name="log_date"
                    type="date"
                    value={form.data.log_date}
                    onChange={(e) => form.setData('log_date', e.target.value)}
                    required
                />
                <InputError message={form.errors.log_date} />
            </div>

            <div className="grid gap-1.5">
                <Label htmlFor="poultry-log-unit">Pen / House</Label>
                <select
                    id="poultry-log-unit"
                    name="production_unit_id"
                    value={form.data.production_unit_id}
                    onChange={(e) =>
                        form.setData('production_unit_id', e.target.value)
                    }
                    className={nativeSelectClass}
                >
                    <option value="">All cycle houses</option>
                    {units.map((unit) => (
                        <option key={unit.id} value={String(unit.id)}>
                            {unit.name}
                        </option>
                    ))}
                </select>
                <InputError message={form.errors.production_unit_id} />
            </div>

            <div className="grid gap-1.5">
                <Label htmlFor="poultry-mortality">Mortality (birds)</Label>
                <Input
                    id="poultry-mortality"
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
                <Label htmlFor="poultry-culls">Culls (birds)</Label>
                <Input
                    id="poultry-culls"
                    name="cull_count"
                    type="number"
                    inputMode="numeric"
                    min="0"
                    value={form.data.cull_count}
                    onChange={(e) => form.setData('cull_count', e.target.value)}
                />
                <InputError message={form.errors.cull_count} />
            </div>

            <div className="grid gap-1.5">
                <Label htmlFor="poultry-feed">Feed given (kg)</Label>
                <Input
                    id="poultry-feed"
                    name="feed_used_kg"
                    type="number"
                    inputMode="decimal"
                    min="0"
                    step="0.01"
                    placeholder="e.g. 50"
                    value={form.data.feed_used_kg}
                    onChange={(e) =>
                        form.setData('feed_used_kg', e.target.value)
                    }
                />
                <InputError message={form.errors.feed_used_kg} />
            </div>

            <div className="grid gap-1.5">
                <Label htmlFor="poultry-feed-type">Feed type</Label>
                <Input
                    id="poultry-feed-type"
                    name="feed_type"
                    placeholder="Starter / Finisher / Layers Mash"
                    value={form.data.feed_type}
                    onChange={(e) => form.setData('feed_type', e.target.value)}
                />
                <InputError message={form.errors.feed_type} />
            </div>

            {feedInventoryItems.length > 0 && (
                <div className="grid gap-1.5 sm:col-span-2">
                    <Label htmlFor="poultry-stock-item">
                        Deduct from feed stock (optional)
                    </Label>
                    <select
                        id="poultry-stock-item"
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

            <div className="grid gap-1.5">
                <Label htmlFor="poultry-water">Water intake (liters)</Label>
                <Input
                    id="poultry-water"
                    name="water_used_liters"
                    type="number"
                    inputMode="decimal"
                    min="0"
                    step="0.1"
                    value={form.data.water_used_liters}
                    onChange={(e) =>
                        form.setData('water_used_liters', e.target.value)
                    }
                />
                <InputError message={form.errors.water_used_liters} />
            </div>

            <div className="grid gap-1.5">
                <Label htmlFor="poultry-weight">Sample avg weight (g)</Label>
                <Input
                    id="poultry-weight"
                    name="average_weight_g"
                    type="number"
                    inputMode="decimal"
                    min="0"
                    step="0.1"
                    placeholder="e.g. 1450"
                    value={form.data.average_weight_g}
                    onChange={(e) =>
                        form.setData('average_weight_g', e.target.value)
                    }
                />
                <InputError message={form.errors.average_weight_g} />
            </div>

            <div className="grid gap-1.5">
                <Label htmlFor="poultry-eggs">
                    Eggs collected (count)
                    {estimatedCrates && (
                        <span className="ml-1 text-xs font-normal text-emerald-700 dark:text-emerald-300">
                            ≈ {estimatedCrates} crates
                        </span>
                    )}
                </Label>
                <Input
                    id="poultry-eggs"
                    name="eggs_collected"
                    type="number"
                    inputMode="numeric"
                    min="0"
                    placeholder={isLayer ? 'e.g. 420' : 'Optional for broilers'}
                    value={form.data.eggs_collected}
                    onChange={(e) =>
                        form.setData('eggs_collected', e.target.value)
                    }
                />
                <InputError message={form.errors.eggs_collected} />
            </div>

            <div className="grid gap-1.5">
                <Label htmlFor="poultry-eggs-damaged">
                    Cracked / damaged eggs
                </Label>
                <Input
                    id="poultry-eggs-damaged"
                    name="eggs_damaged"
                    type="number"
                    inputMode="numeric"
                    min="0"
                    value={form.data.eggs_damaged}
                    onChange={(e) =>
                        form.setData('eggs_damaged', e.target.value)
                    }
                />
                <InputError message={form.errors.eggs_damaged} />
            </div>

            <div className="grid gap-1.5 sm:col-span-2">
                <Label htmlFor="poultry-notes">Observations &amp; notes</Label>
                <textarea
                    id="poultry-notes"
                    name="notes"
                    rows={2}
                    placeholder="Litter condition, temperature, bird activity..."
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
                    Save poultry log
                </Button>
            </div>
        </form>
    );
}

export default PoultryDailyLogForm;
