import { useMemo, useState } from 'react';
import { SlideOverForm } from '@/components/common';
import type { FarmOption } from '@/types';
import { CropDailyLogForm } from './CropDailyLogForm';
import { FishDailyLogForm } from './FishDailyLogForm';
import { nativeSelectClass } from './formStyles';
import { PoultryDailyLogForm } from './PoultryDailyLogForm';
import type { LogInventoryOption, QuickLogFarm } from './types';

export type QuickDailyLogModalProps = {
    open: boolean;
    onOpenChange: (open: boolean) => void;
    teamSlug: string;
    farms: QuickLogFarm[];
    inventoryItems: LogInventoryOption[];
    growthStages: FarmOption[];
    pestPressures: FarmOption[];
    initialFarmId?: number | null;
};

export function QuickDailyLogModal({
    open,
    onOpenChange,
    teamSlug,
    farms,
    inventoryItems,
    growthStages,
    pestPressures,
    initialFarmId,
}: QuickDailyLogModalProps) {
    const [selectedFarmId, setSelectedFarmId] = useState<string>(() =>
        initialFarmId
            ? String(initialFarmId)
            : farms[0]?.id
              ? String(farms[0].id)
              : '',
    );

    const selectedFarm = useMemo(
        () =>
            farms.find((farm) => String(farm.id) === selectedFarmId) ??
            farms[0],
        [farms, selectedFarmId],
    );

    const [selectedCycleId, setSelectedCycleId] = useState<string>('');

    const effectiveCycleId = useMemo(() => {
        const cycles = selectedFarm?.activeCycles ?? [];

        if (cycles.some((cycle) => String(cycle.id) === selectedCycleId)) {
            return selectedCycleId;
        }

        return cycles[0]?.id ? String(cycles[0].id) : '';
    }, [selectedFarm, selectedCycleId]);

    const selectedCycle = useMemo(
        () =>
            selectedFarm?.activeCycles.find(
                (cycle) => String(cycle.id) === effectiveCycleId,
            ),
        [selectedFarm, effectiveCycleId],
    );

    const farmInventory = useMemo(
        () =>
            inventoryItems.filter(
                (item) =>
                    item.farmId === null ||
                    item.farmId === undefined ||
                    item.farmId === selectedFarm?.id,
            ),
        [inventoryItems, selectedFarm],
    );

    const handleFarmChange = (nextFarmId: string) => {
        setSelectedFarmId(nextFarmId);
        const nextFarm = farms.find((farm) => String(farm.id) === nextFarmId);
        setSelectedCycleId(
            nextFarm?.activeCycles[0]?.id
                ? String(nextFarm.activeCycles[0].id)
                : '',
        );
    };

    return (
        <SlideOverForm
            open={open}
            onOpenChange={onOpenChange}
            title="Quick daily farm log"
            description="Automatically adapts to your poultry, fish, or crop operation"
            wide
        >
            {farms.length > 0 ? (
                <div className="space-y-5">
                    <div className="grid gap-3 rounded-xl border bg-muted/40 p-3.5 sm:grid-cols-2">
                        <div className="grid gap-1.5">
                            <label
                                htmlFor="quick-log-farm"
                                className="text-xs font-medium text-muted-foreground"
                            >
                                Farm
                            </label>
                            <select
                                id="quick-log-farm"
                                value={
                                    selectedFarm ? String(selectedFarm.id) : ''
                                }
                                onChange={(e) =>
                                    handleFarmChange(e.target.value)
                                }
                                className={nativeSelectClass}
                            >
                                {farms.map((farm) => (
                                    <option
                                        key={farm.id}
                                        value={String(farm.id)}
                                    >
                                        {farm.name}
                                    </option>
                                ))}
                            </select>
                        </div>
                        <div className="grid gap-1.5">
                            <label
                                htmlFor="quick-log-cycle"
                                className="text-xs font-medium text-muted-foreground"
                            >
                                Active cycle / batch
                            </label>
                            <select
                                id="quick-log-cycle"
                                value={effectiveCycleId}
                                onChange={(e) =>
                                    setSelectedCycleId(e.target.value)
                                }
                                className={nativeSelectClass}
                            >
                                {(selectedFarm?.activeCycles ?? []).map(
                                    (cycle) => (
                                        <option
                                            key={cycle.id}
                                            value={String(cycle.id)}
                                        >
                                            {cycle.name}
                                        </option>
                                    ),
                                )}
                            </select>
                        </div>
                    </div>

                    {selectedFarm && selectedCycle ? (
                        selectedFarm.domain === 'poultry' ? (
                            <PoultryDailyLogForm
                                key={`${selectedFarm.id}-${selectedCycle.id}`}
                                teamSlug={teamSlug}
                                farmId={selectedFarm.id}
                                cycleId={selectedCycle.id}
                                units={selectedFarm.productionUnits}
                                inventoryItems={farmInventory}
                                onSaved={() => onOpenChange(false)}
                            />
                        ) : selectedFarm.domain === 'aquaculture' ? (
                            <FishDailyLogForm
                                key={`${selectedFarm.id}-${selectedCycle.id}`}
                                teamSlug={teamSlug}
                                farmId={selectedFarm.id}
                                cycleId={selectedCycle.id}
                                units={selectedFarm.productionUnits}
                                inventoryItems={farmInventory}
                                onSaved={() => onOpenChange(false)}
                            />
                        ) : (
                            <CropDailyLogForm
                                key={`${selectedFarm.id}-${selectedCycle.id}`}
                                teamSlug={teamSlug}
                                farmId={selectedFarm.id}
                                cycleId={selectedCycle.id}
                                units={selectedFarm.productionUnits}
                                inventoryItems={farmInventory}
                                growthStages={growthStages}
                                pestPressures={pestPressures}
                                currentGrowthStage={
                                    selectedCycle.currentGrowthStage
                                }
                                onSaved={() => onOpenChange(false)}
                            />
                        )
                    ) : (
                        <p className="text-sm text-muted-foreground">
                            This farm needs an active or planned production
                            cycle before recording daily logs.
                        </p>
                    )}
                </div>
            ) : (
                <p className="text-sm text-muted-foreground">
                    Onboard a farm first to start recording daily logs.
                </p>
            )}
        </SlideOverForm>
    );
}

export default QuickDailyLogModal;
