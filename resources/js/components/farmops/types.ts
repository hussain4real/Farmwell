import type { Evidence, FarmOption } from '@/types';

export type LogUnitOption = {
    id: number;
    name: string;
};

export type LogInventoryOption = {
    id: number;
    farmId?: number | null;
    name: string;
    category?: string;
    unit: string;
    currentQuantity: string;
};

export type QuickLogFarm = {
    id: number;
    name: string;
    farmType: string;
    domain: string;
    productionUnits: LogUnitOption[];
    activeCycles: Array<{
        id: number;
        name: string;
        currentGrowthStage: string | null;
    }>;
};

export type CycleTelemetry = {
    domain: string;
    domainLabel: string;
    ageDays: number;
    progressPercent: number;
    logCount: number;
    stock: {
        initialCount: number | null;
        currentCount: number | null;
        totalMortality: number;
        totalCulled: number;
        totalGradedOut: number;
        mortalityRatePercent: number | null;
        survivalRatePercent: number | null;
    };
    feeding: {
        totalFeedKg: number;
        averageDailyFeedKg: number;
        latestAverageWeightG: number | null;
        estimatedBiomassKg: number | null;
        fcr: number | null;
    };
    poultry: {
        totalEggs: number;
        totalCrates: number;
        totalDamagedEggs: number;
        damagedRatePercent: number;
        recentLayRatePercent: number | null;
    };
    aquaculture: {
        latestPh: number | null;
        latestTempC: number | null;
        latestDissolvedOxygen: number | null;
        latestAmmonia: number | null;
        waterExchangeCount: number;
        waterStatus: string;
        waterAlerts: string[];
    };
    crop: {
        currentGrowthStage: string | null;
        currentGrowthStageLabel: string | null;
        stageProgressPercent: number;
        totalRainfallMm: number;
        irrigationCount: number;
        latestPestPressure: string | null;
        latestPestPressureLabel: string | null;
        hasHighPestAlert: boolean;
        activeDiseaseAlert: string | null;
        totalHarvestedQuantity: number;
        yieldPerUnitArea: number | null;
    };
    series: {
        dates: string[];
        feedKg: number[];
        mortality: number[];
        eggs: number[];
        dissolvedOxygen: Array<number | null>;
        rainfallMm: number[];
        inputQuantity: number[];
    };
};

export type ProductionLogItem = {
    id: number;
    logDate: string;
    domain: string;
    domainLabel: string;
    productionCycleId: number | null;
    productionCycleName: string | null;
    productionUnitId: number | null;
    productionUnitName: string | null;
    mortalityCount: number;
    cullCount: number;
    gradedOutCount: number;
    feedUsedKg: string | null;
    feedType: string | null;
    feedPelletSizeMm: string | null;
    waterUsedLiters: string | null;
    averageWeightG: string | null;
    sampleSize: number | null;
    eggsCollected: number | null;
    eggsDamaged: number | null;
    waterPh: string | null;
    waterTempC: string | null;
    dissolvedOxygenMgL: string | null;
    ammoniaMgL: string | null;
    waterExchanged: boolean;
    growthStage: string | null;
    growthStageLabel: string | null;
    rainfallMm: string | null;
    irrigationApplied: boolean;
    pestPressure: string | null;
    pestPressureLabel: string | null;
    diseaseObserved: string | null;
    inputAppliedName: string | null;
    inputAppliedQuantity: string | null;
    inputAppliedUnit: string | null;
    inventoryItemName: string | null;
    notes: string | null;
    recordedBy: string | null;
    evidence: Evidence[];
};

export type HealthEventAssessment = {
    urgency_level: number;
    urgency_label: string;
    urgency_score: number | null;
    outbreak_risk: boolean;
    withdrawal_risk: boolean;
    suggested_event_type: string;
    assessed_at: string;
};

export type HealthEventItem = {
    id: number;
    farmId: number;
    farmName?: string;
    productionCycleId: number | null;
    productionCycleName: string | null;
    productionUnitId: number | null;
    productionUnitName: string | null;
    inventoryItemId: number | null;
    inventoryItemName: string | null;
    eventType: string;
    eventTypeLabel: string;
    title: string;
    productName: string | null;
    dosage: string | null;
    administrationRoute: string | null;
    scheduledOn: string;
    completedOn: string | null;
    withdrawalDays: number | null;
    withdrawalEndsOn: string | null;
    isUnderWithdrawal: boolean;
    isOverdue?: boolean;
    status: string;
    statusLabel: string;
    affectedCount: number | null;
    costMinor: number;
    cost: string;
    currency: string;
    notes: string | null;
    outcomeNotes: string | null;
    aiAssessment?: HealthEventAssessment | null;
};

export type HealthPresetOption = {
    key: string;
    label: string;
    description: string;
    eventCount: number;
};

export type InventoryItemRow = {
    id: number;
    farmId: number | null;
    farmName?: string | null;
    name: string;
    category: string;
    categoryLabel: string;
    sku: string | null;
    unit: string;
    unitWeightKg: string | null;
    currentQuantity: string;
    reorderLevel: string;
    isLowStock: boolean;
    unitCostMinor: number;
    unitCost: string;
    stockValueMinor?: number;
    stockValue?: string;
    currency: string;
    supplierName: string | null;
    notes?: string | null;
    isActive?: boolean;
};

export type InventoryMovementRow = {
    id: number;
    inventoryItemId: number;
    itemName?: string;
    inventoryItemName?: string | null;
    itemUnit?: string;
    unit?: string | null;
    farmId?: number | null;
    farmName?: string | null;
    productionCycleId?: number | null;
    productionCycleName?: string | null;
    movementType: string;
    movementTypeLabel: string;
    isDeduction?: boolean;
    quantity: string;
    totalCostMinor: number;
    totalCost: string;
    currency: string;
    movementDate: string;
    reference: string | null;
    notes: string | null;
    recordedBy: string | null;
};

export type EnterpriseSubtypeOption = FarmOption & {
    farmType?: string;
};

export type CycleProfitability = {
    currency: string;
    directExpensesMinor: number;
    directExpenses: string;
    inventoryUsageMinor: number;
    inventoryUsage: string;
    healthCostsMinor: number;
    healthCosts: string;
    harvestLabourMinor: number;
    harvestLabour: string;
    totalCostMinor: number;
    totalCost: string;
    netRevenueMinor: number;
    netRevenue: string;
    grossProfitMinor: number;
    grossProfit: string;
    marginPercent: number | null;
    costPerLiveUnitMinor: number | null;
    costPerLiveUnit: string | null;
    costPerHarvestedUnitMinor: number | null;
    costPerHarvestedUnit: string | null;
};

export type CycleCalculators = {
    aquaculture: {
        currentStock: number;
        avgWeightG: number;
        estimatedBiomassKg: number;
        bodyWeightPercent: number;
        pelletSizeMm: string;
        mealsPerDay: number;
        recommendedDailyFeedKg: number;
        actualDailyFeedKg: number;
        feedingStatus: 'no_data' | 'underfeeding' | 'overfeeding' | 'on_track';
    } | null;
    poultry: {
        isLayer: boolean;
        ageDays: number;
        currentStock: number;
        currentPhase: string;
        nextPhase: string | null;
        daysToNextPhase: number | null;
        gramsPerBird: number;
        recommendedDailyFeedKg: number;
        actualDailyFeedKg: number;
    } | null;
    crop: {
        totalArea: number;
        areaUnit: string;
        currency: string;
        yieldPerArea: number | null;
        costPerArea: string | null;
        revenuePerArea: string | null;
        seasonComparisons: Array<{
            id: number;
            name: string;
            season: string | null;
            statusLabel: string;
            isCurrent: boolean;
            totalArea: number;
            areaUnit: string;
            harvestedQuantity: number;
            yieldPerArea: number | null;
            costPerArea: string | null;
            marginPercent: number | null;
        }>;
    } | null;
};
