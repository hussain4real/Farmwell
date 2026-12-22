import { useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';
import { InputError, SlideOverForm } from '@/components/common';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { routes } from '@/routes';
import { nativeSelectClass, todayIso } from './formStyles';

export type GradeFishModalProps = {
    open: boolean;
    onOpenChange: (open: boolean) => void;
    teamSlug: string;
    farmId: number;
    cycleId: number;
    units: Array<{ id: number; name: string }>;
    siblingCycles: Array<{
        id: number;
        name: string;
        currentStockCount: number | null;
    }>;
};

export function GradeFishModal({
    open,
    onOpenChange,
    teamSlug,
    farmId,
    cycleId,
    units,
    siblingCycles,
}: GradeFishModalProps) {
    const form = useForm({
        transfer_date: todayIso(),
        count: '',
        target_cycle_id: siblingCycles[0]?.id
            ? String(siblingCycles[0].id)
            : '',
        target_unit_id: units[0]?.id ? String(units[0].id) : '',
        average_weight_g: '',
        notes: '',
    });

    const handleSubmit = (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();

        form.post(
            routes.farms.productionCycles.gradeTransferStore(
                teamSlug,
                farmId,
                cycleId,
            ),
            {
                preserveScroll: true,
                onSuccess: () => {
                    form.reset();
                    onOpenChange(false);
                },
            },
        );
    };

    return (
        <SlideOverForm
            open={open}
            onOpenChange={onOpenChange}
            title="Grade & transfer fish"
            description="Move sorted fish (shooters or runts) to another cycle and pond on this farm"
        >
            {siblingCycles.length > 0 && units.length > 0 ? (
                <form onSubmit={handleSubmit} className="grid gap-4">
                    <div className="grid gap-1.5">
                        <Label htmlFor="grade-date">Transfer date</Label>
                        <Input
                            id="grade-date"
                            name="transfer_date"
                            type="date"
                            value={form.data.transfer_date}
                            onChange={(e) =>
                                form.setData('transfer_date', e.target.value)
                            }
                            required
                        />
                        <InputError message={form.errors.transfer_date} />
                    </div>

                    <div className="grid gap-1.5">
                        <Label htmlFor="grade-count">
                            Number of fish graded out
                        </Label>
                        <Input
                            id="grade-count"
                            name="count"
                            type="number"
                            inputMode="numeric"
                            min="1"
                            value={form.data.count}
                            onChange={(e) =>
                                form.setData('count', e.target.value)
                            }
                            required
                        />
                        <InputError message={form.errors.count} />
                    </div>

                    <div className="grid gap-1.5">
                        <Label htmlFor="grade-target-cycle">
                            Receiving batch / cycle
                        </Label>
                        <select
                            id="grade-target-cycle"
                            name="target_cycle_id"
                            value={form.data.target_cycle_id}
                            onChange={(e) =>
                                form.setData('target_cycle_id', e.target.value)
                            }
                            className={nativeSelectClass}
                            required
                        >
                            {siblingCycles.map((target) => (
                                <option
                                    key={target.id}
                                    value={String(target.id)}
                                >
                                    {target.name}
                                    {target.currentStockCount !== null
                                        ? ` (${target.currentStockCount.toLocaleString()} live)`
                                        : ''}
                                </option>
                            ))}
                        </select>
                        <InputError message={form.errors.target_cycle_id} />
                    </div>

                    <div className="grid gap-1.5">
                        <Label htmlFor="grade-target-unit">
                            Destination pond
                        </Label>
                        <select
                            id="grade-target-unit"
                            name="target_unit_id"
                            value={form.data.target_unit_id}
                            onChange={(e) =>
                                form.setData('target_unit_id', e.target.value)
                            }
                            className={nativeSelectClass}
                            required
                        >
                            {units.map((unit) => (
                                <option key={unit.id} value={String(unit.id)}>
                                    {unit.name}
                                </option>
                            ))}
                        </select>
                        <InputError message={form.errors.target_unit_id} />
                    </div>

                    <div className="grid gap-1.5">
                        <Label htmlFor="grade-avg-weight">
                            Sample avg weight (g)
                        </Label>
                        <Input
                            id="grade-avg-weight"
                            name="average_weight_g"
                            type="number"
                            inputMode="decimal"
                            min="0"
                            step="0.1"
                            value={form.data.average_weight_g}
                            onChange={(e) =>
                                form.setData('average_weight_g', e.target.value)
                            }
                        />
                        <InputError message={form.errors.average_weight_g} />
                    </div>

                    <div className="grid gap-1.5">
                        <Label htmlFor="grade-notes">Notes</Label>
                        <Input
                            id="grade-notes"
                            name="notes"
                            placeholder="e.g. Week 3 grading of shooters"
                            value={form.data.notes}
                            onChange={(e) =>
                                form.setData('notes', e.target.value)
                            }
                        />
                        <InputError message={form.errors.notes} />
                    </div>

                    <Button
                        type="submit"
                        disabled={form.processing}
                        className="min-h-11 w-full sm:min-h-9 sm:w-auto"
                    >
                        Record graded transfer
                    </Button>
                </form>
            ) : (
                <p className="text-sm text-muted-foreground">
                    Create another receiving pond cycle on this farm first to
                    transfer graded fish into it.
                </p>
            )}
        </SlideOverForm>
    );
}

export default GradeFishModal;
