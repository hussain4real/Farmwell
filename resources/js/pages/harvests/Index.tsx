import { Head, Link, router, setLayoutProps, usePage } from '@inertiajs/react';
import {
    Download,
    HandCoins,
    Plus,
    ReceiptText,
    Scale,
    ShieldAlert,
    Sprout,
} from 'lucide-react';
import type { FormEvent } from 'react';
import { useEffect, useMemo, useState } from 'react';
import {
    CurrencyDisplay,
    DataTable,
    DateDisplay,
    EmptyState,
    EvidenceGallery,
    EvidenceUploader,
    Heading,
    InputError,
    MetricCard,
    PageHero,
    SlideOverForm,
    StatusBadge,
} from '@/components/common';
import type { DataTableColumn } from '@/components/common';
import {
    NativeSelect,
    NativeTextarea,
} from '@/components/finance/formControls';
import {
    appendFormFiles,
    toFormData,
    visibilityStatusTone,
} from '@/components/finance/statusTone';
import {
    distributionStatusTone,
    harvestStatusTone,
    salePaymentStatusTone,
} from '@/components/harvests/statusTone';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Spinner } from '@/components/ui/spinner';
import { formatCurrency } from '@/lib/currency';
import { cn } from '@/lib/utils';
import { routes } from '@/routes';
import type {
    DistributionRecord,
    HarvestCommodity,
    HarvestFarm,
    HarvestInvestorAgreement,
    HarvestOptions,
    HarvestPermissions,
    HarvestRecord,
    HarvestSummary,
    SaleRecord,
} from '@/types';

type ActiveWithdrawalWarning = {
    id: number;
    title: string;
    productName: string | null;
    farmName: string;
    cycleName: string | null;
    withdrawalEndsOn: string | null;
};

type Props = {
    permissions: HarvestPermissions;
    currency: string;
    summary: HarvestSummary;
    farms: HarvestFarm[];
    commodities: HarvestCommodity[];
    investorAgreements: HarvestInvestorAgreement[];
    harvestRecords: HarvestRecord[];
    saleRecords: SaleRecord[];
    distributionRecords: DistributionRecord[];
    activeWithdrawals?: ActiveWithdrawalWarning[];
    options: HarvestOptions;
};

type FormErrors = Record<string, string>;

function firstEvidenceError(errors: FormErrors): string | undefined {
    return (
        errors.evidence ??
        errors['evidence.0'] ??
        Object.entries(errors).find(([key]) => key.startsWith('evidence.'))?.[1]
    );
}

function RecordHarvestForm({
    teamSlug,
    currency,
    investorMode,
    canViewFinance,
    farms,
    commodities,
    investorAgreements,
    options,
    onSuccess,
}: {
    teamSlug: string;
    currency: string;
    investorMode: boolean;
    canViewFinance: boolean;
    farms: HarvestFarm[];
    commodities: HarvestCommodity[];
    investorAgreements: HarvestInvestorAgreement[];
    options: HarvestOptions;
    onSuccess: () => void;
}) {
    const [farmId, setFarmId] = useState(
        farms[0]?.id ? String(farms[0].id) : '',
    );
    const [unitId, setUnitId] = useState('');
    const [cycleId, setCycleId] = useState('');
    const [commodityId, setCommodityId] = useState(
        commodities[0]?.id ? String(commodities[0].id) : '',
    );
    const [harvestedOn, setHarvestedOn] = useState('');
    const [stage, setStage] = useState(
        options.harvestStages[0]?.value ?? 'single',
    );
    const [sequenceNumber, setSequenceNumber] = useState('1');
    const [quantity, setQuantity] = useState('');
    const [quantityUnit, setQuantityUnit] = useState(
        commodities[0]?.measurementUnit ?? '',
    );
    const [labourCost, setLabourCost] = useState('');
    const [status, setStatus] = useState(
        options.harvestStatuses[0]?.value ?? 'recorded',
    );
    const [investorAgreementId, setInvestorAgreementId] = useState('');
    const [visibilityStatus, setVisibilityStatus] = useState('private');
    const [qualityNotes, setQualityNotes] = useState('');
    const [notes, setNotes] = useState('');
    const [evidenceCaption, setEvidenceCaption] = useState('');
    const [evidenceFiles, setEvidenceFiles] = useState<File[]>([]);
    const [errors, setErrors] = useState<FormErrors>({});
    const [processing, setProcessing] = useState(false);
    const [uploadPct, setUploadPct] = useState<number | null>(null);

    const selectedFarm = farms.find((farm) => String(farm.id) === farmId);
    const farmInvestorAgreements = investorAgreements.filter(
        (agreement) =>
            String(agreement.farmId) === farmId &&
            (!cycleId ||
                agreement.productionCycleId === null ||
                String(agreement.productionCycleId) === cycleId),
    );

    const handleSubmit = (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();
        const formData = toFormData({
            farm_id: farmId,
            production_unit_id: unitId,
            production_cycle_id: cycleId,
            commodity_id: commodityId,
            harvested_on: harvestedOn,
            stage,
            sequence_number: sequenceNumber,
            quantity,
            quantity_unit: quantityUnit,
            labour_cost: canViewFinance ? labourCost : '',
            status,
            investor_agreement_id: investorMode ? investorAgreementId : '',
            investor_visibility_status: investorMode
                ? visibilityStatus
                : 'private',
            quality_notes: qualityNotes,
            notes,
            evidence_caption: evidenceCaption,
        });
        appendFormFiles(formData, 'evidence', evidenceFiles, true);

        router.post(routes.harvests.store(teamSlug), formData, {
            preserveScroll: true,
            onStart: () => {
                setProcessing(true);
                setUploadPct(null);
            },
            onProgress: (progress) => {
                setUploadPct(progress?.percentage ?? null);
            },
            onError: (errs) => setErrors(errs),
            onSuccess: () => {
                setErrors({});
                onSuccess();
            },
            onFinish: () => {
                setProcessing(false);
                setUploadPct(null);
            },
        });
    };

    return (
        <form onSubmit={handleSubmit} className="grid gap-4 sm:grid-cols-2">
            <div className="grid gap-1.5">
                <Label htmlFor="harvest-farm">Farm</Label>
                <NativeSelect
                    id="harvest-farm"
                    name="farm_id"
                    value={farmId}
                    onChange={(event) => {
                        setFarmId(event.target.value);
                        setUnitId('');
                        setCycleId('');
                        setInvestorAgreementId('');
                    }}
                    required
                >
                    {farms.map((farm) => (
                        <option key={farm.id} value={String(farm.id)}>
                            {farm.name}
                        </option>
                    ))}
                </NativeSelect>
                <InputError message={errors.farm_id} />
            </div>
            <div className="grid gap-1.5">
                <Label htmlFor="harvest-unit">Unit</Label>
                <NativeSelect
                    id="harvest-unit"
                    name="production_unit_id"
                    value={unitId}
                    onChange={(event) => setUnitId(event.target.value)}
                >
                    <option value="">Farm-level</option>
                    {(selectedFarm?.productionUnits ?? []).map((unit) => (
                        <option key={unit.id} value={String(unit.id)}>
                            {unit.name}
                        </option>
                    ))}
                </NativeSelect>
                <InputError message={errors.production_unit_id} />
            </div>
            <div className="grid gap-1.5">
                <Label htmlFor="harvest-cycle">Cycle</Label>
                <NativeSelect
                    id="harvest-cycle"
                    name="production_cycle_id"
                    value={cycleId}
                    onChange={(event) => {
                        setCycleId(event.target.value);
                        setInvestorAgreementId('');
                    }}
                >
                    <option value="">Farm-level</option>
                    {(selectedFarm?.productionCycles ?? []).map((cycle) => (
                        <option key={cycle.id} value={String(cycle.id)}>
                            {cycle.name}
                        </option>
                    ))}
                </NativeSelect>
                <InputError message={errors.production_cycle_id} />
            </div>
            <div className="grid gap-1.5">
                <Label htmlFor="harvest-commodity">Commodity</Label>
                <NativeSelect
                    id="harvest-commodity"
                    name="commodity_id"
                    value={commodityId}
                    onChange={(event) => {
                        const nextId = event.target.value;
                        const prevUnit = commodities.find(
                            (item) => String(item.id) === commodityId,
                        )?.measurementUnit;
                        const nextUnit = commodities.find(
                            (item) => String(item.id) === nextId,
                        )?.measurementUnit;

                        setCommodityId(nextId);

                        if (
                            nextUnit &&
                            (!quantityUnit || quantityUnit === prevUnit)
                        ) {
                            setQuantityUnit(nextUnit);
                        }
                    }}
                    required
                >
                    {commodities.map((commodity) => (
                        <option key={commodity.id} value={String(commodity.id)}>
                            {commodity.name}
                        </option>
                    ))}
                </NativeSelect>
                <InputError message={errors.commodity_id} />
            </div>
            <div className="grid gap-1.5">
                <Label htmlFor="harvest-date">Harvested on</Label>
                <Input
                    id="harvest-date"
                    name="harvested_on"
                    type="date"
                    value={harvestedOn}
                    onChange={(event) => setHarvestedOn(event.target.value)}
                    required
                />
                <InputError message={errors.harvested_on} />
            </div>
            <div className="grid gap-1.5">
                <Label htmlFor="harvest-stage">Stage</Label>
                <NativeSelect
                    id="harvest-stage"
                    name="stage"
                    value={stage}
                    onChange={(event) => setStage(event.target.value)}
                    required
                >
                    {options.harvestStages.map((option) => (
                        <option key={option.value} value={option.value}>
                            {option.label}
                        </option>
                    ))}
                </NativeSelect>
                <InputError message={errors.stage} />
            </div>
            <div className="grid gap-1.5">
                <Label htmlFor="harvest-sequence">Sequence</Label>
                <Input
                    id="harvest-sequence"
                    name="sequence_number"
                    type="number"
                    min={1}
                    max={999}
                    value={sequenceNumber}
                    onChange={(event) => setSequenceNumber(event.target.value)}
                    required
                />
                <InputError message={errors.sequence_number} />
            </div>
            <div className="grid gap-1.5">
                <Label htmlFor="harvest-quantity">Quantity</Label>
                <Input
                    id="harvest-quantity"
                    name="quantity"
                    type="number"
                    min="0.01"
                    step="0.01"
                    value={quantity}
                    onChange={(event) => setQuantity(event.target.value)}
                    required
                />
                <InputError message={errors.quantity} />
            </div>
            <div className="grid gap-1.5">
                <Label htmlFor="harvest-unit-text">Quantity unit</Label>
                <Input
                    id="harvest-unit-text"
                    name="quantity_unit"
                    maxLength={32}
                    value={quantityUnit}
                    onChange={(event) => setQuantityUnit(event.target.value)}
                    placeholder="kg, crates, trays"
                    required
                />
                <InputError message={errors.quantity_unit} />
            </div>
            {canViewFinance && (
                <div className="grid gap-1.5">
                    <Label htmlFor="harvest-labour-cost">
                        Labour cost ({currency})
                    </Label>
                    <Input
                        id="harvest-labour-cost"
                        name="labour_cost"
                        type="number"
                        min="0"
                        step="0.01"
                        value={labourCost}
                        onChange={(event) => setLabourCost(event.target.value)}
                    />
                    <InputError message={errors.labour_cost} />
                </div>
            )}
            <div className="grid gap-1.5">
                <Label htmlFor="harvest-status">Status</Label>
                <NativeSelect
                    id="harvest-status"
                    name="status"
                    value={status}
                    onChange={(event) => setStatus(event.target.value)}
                >
                    {options.harvestStatuses.map((option) => (
                        <option key={option.value} value={option.value}>
                            {option.label}
                        </option>
                    ))}
                </NativeSelect>
                <InputError message={errors.status} />
            </div>
            {investorMode && (
                <>
                    <div className="grid gap-1.5">
                        <Label htmlFor="harvest-agreement">Agreement</Label>
                        <NativeSelect
                            id="harvest-agreement"
                            name="investor_agreement_id"
                            value={investorAgreementId}
                            onChange={(event) =>
                                setInvestorAgreementId(event.target.value)
                            }
                        >
                            <option value="">No investor agreement</option>
                            {farmInvestorAgreements.map((agreement) => (
                                <option
                                    key={agreement.id}
                                    value={String(agreement.id)}
                                >
                                    {agreement.title}
                                </option>
                            ))}
                        </NativeSelect>
                        <InputError message={errors.investor_agreement_id} />
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="harvest-visibility">
                            Investor visibility
                        </Label>
                        <NativeSelect
                            id="harvest-visibility"
                            name="investor_visibility_status"
                            value={visibilityStatus}
                            onChange={(event) =>
                                setVisibilityStatus(event.target.value)
                            }
                        >
                            {options.investorVisibilityStatuses.map(
                                (option) => (
                                    <option
                                        key={option.value}
                                        value={option.value}
                                    >
                                        {option.label}
                                    </option>
                                ),
                            )}
                        </NativeSelect>
                        <InputError
                            message={errors.investor_visibility_status}
                        />
                    </div>
                </>
            )}
            <div className="grid gap-1.5 sm:col-span-2">
                <Label htmlFor="harvest-quality">Quality notes</Label>
                <NativeTextarea
                    id="harvest-quality"
                    name="quality_notes"
                    value={qualityNotes}
                    onChange={(event) => setQualityNotes(event.target.value)}
                    rows={2}
                />
                <InputError message={errors.quality_notes} />
            </div>
            <div className="grid gap-1.5 sm:col-span-2">
                <Label htmlFor="harvest-notes">Notes</Label>
                <NativeTextarea
                    id="harvest-notes"
                    name="notes"
                    value={notes}
                    onChange={(event) => setNotes(event.target.value)}
                    rows={2}
                />
                <InputError message={errors.notes} />
            </div>
            <div className="grid gap-1.5 sm:col-span-2">
                <Label htmlFor="harvest-evidence-caption">
                    Evidence caption
                </Label>
                <Input
                    id="harvest-evidence-caption"
                    name="evidence_caption"
                    value={evidenceCaption}
                    onChange={(event) => setEvidenceCaption(event.target.value)}
                />
                <InputError message={errors.evidence_caption} />
            </div>
            <div className="grid gap-1.5 sm:col-span-2">
                <Label>Evidence</Label>
                <EvidenceUploader
                    files={evidenceFiles}
                    onChange={setEvidenceFiles}
                    accept="image/*,application/pdf,.doc,.docx"
                    multiple
                    maxFiles={5}
                    label="Upload harvest evidence"
                    hint="Weigh-in photos or grading slips"
                    name="evidence[]"
                    error={firstEvidenceError(errors)}
                    disabled={processing}
                />
                {uploadPct !== null && (
                    <progress
                        value={uploadPct}
                        max={100}
                        className="h-1.5 w-full overflow-hidden rounded-full accent-primary"
                    />
                )}
            </div>
            <div className="sm:col-span-2">
                <Button
                    type="submit"
                    disabled={processing}
                    className="w-full sm:w-auto"
                >
                    {processing && <Spinner />}
                    Record harvest
                </Button>
            </div>
        </form>
    );
}

function RecordSaleForm({
    teamSlug,
    currency,
    investorMode,
    harvestRecords,
    investorAgreements,
    options,
    onSuccess,
}: {
    teamSlug: string;
    currency: string;
    investorMode: boolean;
    harvestRecords: HarvestRecord[];
    investorAgreements: HarvestInvestorAgreement[];
    options: HarvestOptions;
    onSuccess: () => void;
}) {
    const initialHarvest = harvestRecords[0];
    const [harvestRecordId, setHarvestRecordId] = useState(
        initialHarvest?.id ? String(initialHarvest.id) : '',
    );
    const [soldOn, setSoldOn] = useState('');
    const [buyerName, setBuyerName] = useState('');
    const [quantity, setQuantity] = useState('');
    const [quantityUnit, setQuantityUnit] = useState(
        initialHarvest?.quantityUnit ?? '',
    );
    const [unitPrice, setUnitPrice] = useState('');
    const [grossAmount, setGrossAmount] = useState('');
    const [deductionAmount, setDeductionAmount] = useState('');
    const [paymentStatus, setPaymentStatus] = useState('paid');
    const [reference, setReference] = useState('');
    const [investorAgreementId, setInvestorAgreementId] = useState(
        initialHarvest?.investorAgreementId
            ? String(initialHarvest.investorAgreementId)
            : '',
    );
    const [visibilityStatus, setVisibilityStatus] = useState('private');
    const [notes, setNotes] = useState('');
    const [evidenceCaption, setEvidenceCaption] = useState('');
    const [evidenceFiles, setEvidenceFiles] = useState<File[]>([]);
    const [errors, setErrors] = useState<FormErrors>({});
    const [processing, setProcessing] = useState(false);
    const [uploadPct, setUploadPct] = useState<number | null>(null);

    const selectedHarvest = harvestRecords.find(
        (harvest) => String(harvest.id) === harvestRecordId,
    );
    const saleAgreements = investorAgreements.filter((agreement) => {
        if (!selectedHarvest) {
            return false;
        }

        return (
            agreement.farmId === selectedHarvest.farmId &&
            (agreement.productionCycleId === null ||
                agreement.productionCycleId ===
                    selectedHarvest.productionCycleId)
        );
    });

    const computedGross = useMemo(() => {
        const qty = Number(quantity);
        const price = Number(unitPrice);

        if (
            !Number.isFinite(qty) ||
            !Number.isFinite(price) ||
            qty <= 0 ||
            price < 0
        ) {
            return null;
        }

        return (qty * price).toFixed(2);
    }, [quantity, unitPrice]);

    const handleSubmit = (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();
        const formData = toFormData({
            harvest_record_id: harvestRecordId,
            sold_on: soldOn,
            buyer_name: buyerName,
            quantity,
            quantity_unit: quantityUnit,
            unit_price: unitPrice,
            gross_amount: grossAmount,
            deduction_amount: deductionAmount,
            payment_status: paymentStatus,
            reference,
            investor_agreement_id: investorMode ? investorAgreementId : '',
            investor_visibility_status: investorMode
                ? visibilityStatus
                : 'private',
            notes,
            evidence_caption: evidenceCaption,
        });
        appendFormFiles(formData, 'evidence', evidenceFiles, true);

        router.post(routes.harvests.salesStore(teamSlug), formData, {
            preserveScroll: true,
            onStart: () => {
                setProcessing(true);
                setUploadPct(null);
            },
            onProgress: (progress) => {
                setUploadPct(progress?.percentage ?? null);
            },
            onError: (errs) => setErrors(errs),
            onSuccess: () => {
                setErrors({});
                onSuccess();
            },
            onFinish: () => {
                setProcessing(false);
                setUploadPct(null);
            },
        });
    };

    return (
        <form onSubmit={handleSubmit} className="grid gap-4 sm:grid-cols-2">
            <div className="grid gap-1.5">
                <Label htmlFor="sale-harvest">Harvest</Label>
                <NativeSelect
                    id="sale-harvest"
                    name="harvest_record_id"
                    value={harvestRecordId}
                    onChange={(event) => {
                        const nextId = event.target.value;
                        const nextHarvest = harvestRecords.find(
                            (harvest) => String(harvest.id) === nextId,
                        );
                        setHarvestRecordId(nextId);
                        setInvestorAgreementId(
                            nextHarvest?.investorAgreementId
                                ? String(nextHarvest.investorAgreementId)
                                : '',
                        );

                        if (nextHarvest) {
                            setQuantityUnit(nextHarvest.quantityUnit);
                        }
                    }}
                    required
                >
                    {harvestRecords.map((harvest) => (
                        <option key={harvest.id} value={String(harvest.id)}>
                            {harvest.commodityName} /{' '}
                            {harvest.remainingQuantity} {harvest.quantityUnit}
                        </option>
                    ))}
                </NativeSelect>
                <InputError message={errors.harvest_record_id} />
            </div>
            <div className="grid gap-1.5">
                <Label htmlFor="sale-date">Sold on</Label>
                <Input
                    id="sale-date"
                    name="sold_on"
                    type="date"
                    value={soldOn}
                    onChange={(event) => setSoldOn(event.target.value)}
                    required
                />
                <InputError message={errors.sold_on} />
            </div>
            <div className="grid gap-1.5">
                <Label htmlFor="sale-buyer">Buyer</Label>
                <Input
                    id="sale-buyer"
                    name="buyer_name"
                    value={buyerName}
                    onChange={(event) => setBuyerName(event.target.value)}
                    required
                />
                <InputError message={errors.buyer_name} />
            </div>
            <div className="grid gap-1.5">
                <Label htmlFor="sale-quantity">Quantity</Label>
                <Input
                    id="sale-quantity"
                    name="quantity"
                    type="number"
                    min="0.01"
                    step="0.01"
                    value={quantity}
                    onChange={(event) => setQuantity(event.target.value)}
                    required
                />
                <InputError message={errors.quantity} />
            </div>
            <div className="grid gap-1.5">
                <Label htmlFor="sale-unit">Quantity unit</Label>
                <Input
                    id="sale-unit"
                    name="quantity_unit"
                    maxLength={32}
                    value={quantityUnit}
                    onChange={(event) => setQuantityUnit(event.target.value)}
                    required
                />
                <InputError message={errors.quantity_unit} />
            </div>
            <div className="grid gap-1.5">
                <Label htmlFor="sale-unit-price">Unit price ({currency})</Label>
                <Input
                    id="sale-unit-price"
                    name="unit_price"
                    type="number"
                    min="0"
                    step="0.01"
                    value={unitPrice}
                    onChange={(event) => setUnitPrice(event.target.value)}
                    required
                />
                <InputError message={errors.unit_price} />
            </div>
            <div className="grid gap-1.5">
                <div className="flex items-center justify-between gap-2">
                    <Label htmlFor="sale-gross">
                        Gross amount ({currency})
                    </Label>
                    {computedGross !== null &&
                        computedGross !== grossAmount && (
                            <button
                                type="button"
                                onClick={() => setGrossAmount(computedGross)}
                                className="text-xs font-medium text-primary hover:underline"
                            >
                                Use {computedGross}
                            </button>
                        )}
                </div>
                <Input
                    id="sale-gross"
                    name="gross_amount"
                    type="number"
                    min="0"
                    step="0.01"
                    value={grossAmount}
                    onChange={(event) => setGrossAmount(event.target.value)}
                    required
                />
                <InputError message={errors.gross_amount} />
            </div>
            <div className="grid gap-1.5">
                <Label htmlFor="sale-deductions">Deductions ({currency})</Label>
                <Input
                    id="sale-deductions"
                    name="deduction_amount"
                    type="number"
                    min="0"
                    step="0.01"
                    value={deductionAmount}
                    onChange={(event) => setDeductionAmount(event.target.value)}
                />
                <InputError message={errors.deduction_amount} />
            </div>
            <div className="grid gap-1.5">
                <Label htmlFor="sale-payment-status">Payment status</Label>
                <NativeSelect
                    id="sale-payment-status"
                    name="payment_status"
                    value={paymentStatus}
                    onChange={(event) => setPaymentStatus(event.target.value)}
                >
                    {options.salePaymentStatuses.map((option) => (
                        <option key={option.value} value={option.value}>
                            {option.label}
                        </option>
                    ))}
                </NativeSelect>
                <InputError message={errors.payment_status} />
            </div>
            <div className="grid gap-1.5">
                <Label htmlFor="sale-reference">Reference</Label>
                <Input
                    id="sale-reference"
                    name="reference"
                    value={reference}
                    onChange={(event) => setReference(event.target.value)}
                />
                <InputError message={errors.reference} />
            </div>
            {investorMode && (
                <>
                    <div className="grid gap-1.5">
                        <Label htmlFor="sale-agreement">Agreement</Label>
                        <NativeSelect
                            id="sale-agreement"
                            name="investor_agreement_id"
                            value={investorAgreementId}
                            onChange={(event) =>
                                setInvestorAgreementId(event.target.value)
                            }
                        >
                            <option value="">No investor agreement</option>
                            {saleAgreements.map((agreement) => (
                                <option
                                    key={agreement.id}
                                    value={String(agreement.id)}
                                >
                                    {agreement.title}
                                </option>
                            ))}
                        </NativeSelect>
                        <InputError message={errors.investor_agreement_id} />
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="sale-visibility">
                            Investor visibility
                        </Label>
                        <NativeSelect
                            id="sale-visibility"
                            name="investor_visibility_status"
                            value={visibilityStatus}
                            onChange={(event) =>
                                setVisibilityStatus(event.target.value)
                            }
                        >
                            {options.investorVisibilityStatuses.map(
                                (option) => (
                                    <option
                                        key={option.value}
                                        value={option.value}
                                    >
                                        {option.label}
                                    </option>
                                ),
                            )}
                        </NativeSelect>
                        <InputError
                            message={errors.investor_visibility_status}
                        />
                    </div>
                </>
            )}
            <div className="grid gap-1.5 sm:col-span-2">
                <Label htmlFor="sale-notes">Notes</Label>
                <NativeTextarea
                    id="sale-notes"
                    name="notes"
                    value={notes}
                    onChange={(event) => setNotes(event.target.value)}
                    rows={2}
                />
                <InputError message={errors.notes} />
            </div>
            <div className="grid gap-1.5 sm:col-span-2">
                <Label htmlFor="sale-evidence-caption">Evidence caption</Label>
                <Input
                    id="sale-evidence-caption"
                    name="evidence_caption"
                    value={evidenceCaption}
                    onChange={(event) => setEvidenceCaption(event.target.value)}
                />
                <InputError message={errors.evidence_caption} />
            </div>
            <div className="grid gap-1.5 sm:col-span-2">
                <Label>Sale evidence</Label>
                <EvidenceUploader
                    files={evidenceFiles}
                    onChange={setEvidenceFiles}
                    accept="image/*,application/pdf,.doc,.docx"
                    multiple
                    maxFiles={5}
                    label="Upload sale evidence"
                    hint="Buyer receipts or delivery notes"
                    name="evidence[]"
                    error={firstEvidenceError(errors)}
                    disabled={processing}
                />
                {uploadPct !== null && (
                    <progress
                        value={uploadPct}
                        max={100}
                        className="h-1.5 w-full overflow-hidden rounded-full accent-primary"
                    />
                )}
            </div>
            <div className="sm:col-span-2">
                <Button
                    type="submit"
                    disabled={processing}
                    className="w-full sm:w-auto"
                >
                    {processing && <Spinner />}
                    Record sale
                </Button>
            </div>
        </form>
    );
}

export default function HarvestsIndex({
    permissions,
    currency,
    summary,
    farms,
    commodities,
    investorAgreements,
    harvestRecords,
    saleRecords,
    distributionRecords,
    activeWithdrawals = [],
    options,
}: Props) {
    const { props: shared } = usePage();
    const currentTeamSlug = shared.currentTeam?.slug ?? '';
    const investorMode = shared.currentTeamFeatures?.investorMode === true;
    const [activeDrawer, setActiveDrawer] = useState<'harvest' | 'sale' | null>(
        null,
    );
    const [harvestFormKey, setHarvestFormKey] = useState(0);
    const [saleFormKey, setSaleFormKey] = useState(0);

    useEffect(() => {
        if (!currentTeamSlug) {
            return;
        }

        setLayoutProps({
            breadcrumbs: [
                {
                    title: 'Dashboard',
                    href: routes.dashboard(currentTeamSlug),
                },
                {
                    title: 'Harvests',
                    href: routes.harvests.index(currentTeamSlug),
                },
            ],
        });
    }, [currentTeamSlug]);

    const distributionColumns = useMemo<DataTableColumn<DistributionRecord>[]>(
        () => [
            {
                key: 'agreement',
                header: 'Agreement',
                cell: (row) => (
                    <div className="min-w-40">
                        <p className="font-medium">
                            {row.investorAgreementTitle}
                        </p>
                        <p className="text-xs text-muted-foreground">
                            {row.investorName}
                        </p>
                    </div>
                ),
            },
            {
                key: 'buyer',
                header: 'Buyer',
                cell: (row) => (
                    <div>
                        <p>{row.buyerName}</p>
                        <DateDisplay
                            value={row.calculatedAt}
                            className="text-xs text-muted-foreground"
                        />
                    </div>
                ),
            },
            {
                key: 'saleNet',
                header: 'Sale net',
                align: 'right',
                cell: (row) => (
                    <CurrencyDisplay
                        amount={row.saleNetAmount}
                        currency={row.currency}
                        className="whitespace-nowrap"
                    />
                ),
            },
            {
                key: 'recovered',
                header: 'Capital recovered',
                align: 'right',
                cell: (row) => (
                    <CurrencyDisplay
                        amount={row.capitalRecovered}
                        currency={row.currency}
                        className="whitespace-nowrap"
                    />
                ),
            },
            {
                key: 'profit',
                header: 'Net profit',
                align: 'right',
                cell: (row) => (
                    <CurrencyDisplay
                        amount={row.netProfit}
                        currency={row.currency}
                        className="whitespace-nowrap"
                    />
                ),
            },
            {
                key: 'investorShare',
                header: 'Investor',
                align: 'right',
                cell: (row) => (
                    <div className="whitespace-nowrap">
                        <CurrencyDisplay
                            amount={row.investorShare}
                            currency={row.currency}
                            className="font-medium"
                        />
                        <span className="ml-1 text-xs text-muted-foreground">
                            ({row.investorProfitSharePercentage}%)
                        </span>
                    </div>
                ),
            },
            {
                key: 'farmShare',
                header: 'Farm',
                align: 'right',
                cell: (row) => (
                    <div className="whitespace-nowrap">
                        <CurrencyDisplay
                            amount={row.farmShare}
                            currency={row.currency}
                        />
                        <span className="ml-1 text-xs text-muted-foreground">
                            ({row.farmProfitSharePercentage}%)
                        </span>
                    </div>
                ),
            },
            {
                key: 'status',
                header: 'Status',
                cell: (row) => (
                    <StatusBadge
                        label={row.statusLabel}
                        tone={distributionStatusTone(row.status)}
                    />
                ),
            },
        ],
        [],
    );

    const canRecordHarvest =
        (permissions.canManageFarmOperations || permissions.canManageFinance) &&
        Boolean(currentTeamSlug) &&
        farms.length > 0 &&
        commodities.length > 0;
    const canRecordSale =
        permissions.canManageFinance &&
        Boolean(currentTeamSlug) &&
        harvestRecords.length > 0;

    return (
        <div className="flex flex-1 flex-col gap-6 p-4 md:p-6">
            <Head title="Harvests & Sales" />

            <PageHero
                eyebrow="Output & Revenue"
                title="Harvests & sales"
                description={
                    investorMode
                        ? 'Output records, buyer sales, capital recovery, and investor distributions.'
                        : 'Track harvests, egg/fish/crop output, buyer sales, and net proceeds.'
                }
                actions={
                    canRecordHarvest || canRecordSale ? (
                        <>
                            {canRecordHarvest && (
                                <Button
                                    type="button"
                                    className="bg-white text-[#1b4d3e] hover:bg-emerald-50"
                                    onClick={() => {
                                        setHarvestFormKey((prev) => prev + 1);
                                        setActiveDrawer('harvest');
                                    }}
                                >
                                    <Plus className="size-4" />
                                    Record harvest
                                </Button>
                            )}
                            {canRecordSale && (
                                <Button
                                    type="button"
                                    variant="secondary"
                                    onClick={() => {
                                        setSaleFormKey((prev) => prev + 1);
                                        setActiveDrawer('sale');
                                    }}
                                >
                                    <ReceiptText className="size-4" />
                                    Record sale
                                </Button>
                            )}
                        </>
                    ) : undefined
                }
            />

            {activeWithdrawals.length > 0 && (
                <section
                    role="alert"
                    className="rounded-2xl border border-amber-300 bg-amber-50 p-4 text-sm text-amber-950 dark:border-amber-800 dark:bg-amber-950/40 dark:text-amber-200"
                >
                    <div className="flex items-start gap-3">
                        <ShieldAlert className="mt-0.5 size-5 shrink-0" />
                        <div className="space-y-1">
                            <p className="font-semibold">
                                Medication / chemical withdrawal active before
                                harvest
                            </p>
                            {activeWithdrawals.map((warning) => (
                                <p key={warning.id} className="text-xs">
                                    <strong>{warning.farmName}</strong>
                                    {warning.cycleName && (
                                        <> ({warning.cycleName})</>
                                    )}
                                    {' — '}
                                    {warning.title}
                                    {warning.productName && (
                                        <> ({warning.productName})</>
                                    )}
                                    : safe harvest on/after{' '}
                                    <strong>
                                        <DateDisplay
                                            value={warning.withdrawalEndsOn}
                                        />
                                    </strong>
                                </p>
                            ))}
                        </div>
                    </div>
                </section>
            )}

            {currentTeamSlug &&
                (permissions.canManageFarmOperations ||
                    permissions.canManageFinance) && (
                    <nav
                        aria-label="Report exports"
                        className="flex flex-wrap gap-2 text-xs font-medium"
                    >
                        <Link
                            href={routes.harvests.exports.index(
                                currentTeamSlug,
                            )}
                            className="inline-flex items-center gap-1.5 rounded-lg border bg-card px-3 py-1.5 transition-colors hover:bg-accent"
                        >
                            <Download className="size-3.5" />
                            Export harvests XLSX
                        </Link>
                        {permissions.canManageFinance && (
                            <Link
                                href={routes.harvests.salesExports.index(
                                    currentTeamSlug,
                                )}
                                className="inline-flex items-center gap-1.5 rounded-lg border bg-card px-3 py-1.5 transition-colors hover:bg-accent"
                            >
                                <Download className="size-3.5" />
                                Export sales XLSX
                            </Link>
                        )}
                        {investorMode && permissions.canManageFinance && (
                            <Link
                                href={routes.harvests.distributionExports.index(
                                    currentTeamSlug,
                                )}
                                className="inline-flex items-center gap-1.5 rounded-lg border bg-card px-3 py-1.5 transition-colors hover:bg-accent"
                            >
                                <Download className="size-3.5" />
                                Export distributions XLSX
                            </Link>
                        )}
                    </nav>
                )}

            <section className="grid grid-cols-2 gap-4 xl:grid-cols-5">
                <MetricCard
                    label="Harvest records"
                    value={summary.harvestRecords}
                    icon={Sprout}
                    tone="emerald"
                />
                {permissions.canViewFinance && (
                    <MetricCard
                        label="Net sales"
                        value={formatCurrency(summary.saleNet, currency)}
                        subtext={
                            summary.saleRecords !== null
                                ? `${summary.saleRecords} ${summary.saleRecords === 1 ? 'sale' : 'sales'}`
                                : undefined
                        }
                        icon={ReceiptText}
                        tone="emerald"
                    />
                )}
                {investorMode && permissions.canViewFinance && (
                    <>
                        <MetricCard
                            label="Capital recovered"
                            value={formatCurrency(
                                summary.capitalRecovered,
                                currency,
                            )}
                            subtext={
                                summary.unrecoveredCapital !== null
                                    ? `${formatCurrency(summary.unrecoveredCapital, currency)} unrecovered`
                                    : undefined
                            }
                            icon={Scale}
                        />
                        <MetricCard
                            label="Investor share"
                            value={formatCurrency(
                                summary.investorShare,
                                currency,
                            )}
                            icon={HandCoins}
                            tone="cyan"
                        />
                        <MetricCard
                            label="Farm share"
                            value={formatCurrency(summary.farmShare, currency)}
                            icon={HandCoins}
                            tone="amber"
                        />
                    </>
                )}
            </section>

            <section
                className={cn(
                    'grid gap-6',
                    permissions.canViewFinance && 'xl:grid-cols-2',
                )}
            >
                <div className="space-y-4 rounded-2xl border bg-card p-5 shadow-xs">
                    <div className="flex items-center gap-2">
                        <Sprout className="size-4 text-primary" />
                        <Heading
                            variant="small"
                            title="Harvest records"
                            description="Output entries by commodity, stage, and sale status"
                        />
                    </div>
                    {harvestRecords.length > 0 ? (
                        <div className="space-y-3">
                            {harvestRecords.map((harvest) => (
                                <article
                                    key={harvest.id}
                                    className="space-y-2 rounded-xl border p-3.5 text-sm"
                                >
                                    <div className="flex items-start justify-between gap-3">
                                        <div className="min-w-0">
                                            <p className="font-semibold">
                                                {harvest.commodityName} ·{' '}
                                                {harvest.stageLabel}
                                            </p>
                                            <p className="text-xs text-muted-foreground">
                                                {harvest.farmName}
                                                {harvest.productionUnitName && (
                                                    <>
                                                        {' · '}
                                                        {
                                                            harvest.productionUnitName
                                                        }
                                                    </>
                                                )}
                                                {' · '}
                                                <DateDisplay
                                                    value={harvest.harvestedOn}
                                                />
                                            </p>
                                        </div>
                                        <StatusBadge
                                            label={harvest.statusLabel}
                                            tone={harvestStatusTone(
                                                harvest.status,
                                            )}
                                        />
                                    </div>
                                    <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted-foreground tabular-nums">
                                        <span>
                                            {harvest.quantity}{' '}
                                            {harvest.quantityUnit} harvested ·{' '}
                                            {harvest.remainingQuantity}{' '}
                                            {harvest.quantityUnit} remaining
                                        </span>
                                        {permissions.canViewFinance &&
                                            harvest.labourCostMinor > 0 && (
                                                <span>
                                                    Labour:{' '}
                                                    <CurrencyDisplay
                                                        amount={
                                                            harvest.labourCost
                                                        }
                                                        currency={
                                                            harvest.currency
                                                        }
                                                    />
                                                </span>
                                            )}
                                    </div>
                                    {permissions.canViewFinance &&
                                        investorMode && (
                                            <div className="flex flex-wrap gap-1.5">
                                                {harvest.investorAgreementTitle && (
                                                    <Badge>
                                                        {
                                                            harvest.investorAgreementTitle
                                                        }
                                                    </Badge>
                                                )}
                                                <StatusBadge
                                                    label={
                                                        harvest.investorVisibilityStatusLabel
                                                    }
                                                    tone={visibilityStatusTone(
                                                        harvest.investorVisibilityStatus,
                                                    )}
                                                />
                                            </div>
                                        )}
                                    {harvest.qualityNotes && (
                                        <p className="text-xs text-muted-foreground">
                                            {harvest.qualityNotes}
                                        </p>
                                    )}
                                    {harvest.evidence.length > 0 && (
                                        <EvidenceGallery
                                            items={harvest.evidence}
                                            compact
                                            dialogTitle="Harvest evidence"
                                        />
                                    )}
                                </article>
                            ))}
                        </div>
                    ) : (
                        <EmptyState
                            title="No harvest records yet"
                            description="Recorded harvests will appear here with remaining sellable quantity."
                            icon={Sprout}
                        />
                    )}
                </div>

                {permissions.canViewFinance && (
                    <div className="space-y-4 rounded-2xl border bg-card p-5 shadow-xs">
                        <div className="flex items-center gap-2">
                            <ReceiptText className="size-4 text-primary" />
                            <Heading
                                variant="small"
                                title="Sales"
                                description="Buyer records, net proceeds, and payment status"
                            />
                        </div>
                        {saleRecords.length > 0 ? (
                            <div className="space-y-3">
                                {saleRecords.map((sale) => (
                                    <article
                                        key={sale.id}
                                        className="space-y-2 rounded-xl border p-3.5 text-sm"
                                    >
                                        <div className="flex items-start justify-between gap-3">
                                            <div className="min-w-0">
                                                <p className="font-semibold">
                                                    {sale.buyerName}
                                                </p>
                                                <p className="text-xs text-muted-foreground">
                                                    {sale.commodityName} ·{' '}
                                                    {sale.quantity}{' '}
                                                    {sale.quantityUnit} ·{' '}
                                                    <DateDisplay
                                                        value={sale.soldOn}
                                                    />
                                                </p>
                                            </div>
                                            <StatusBadge
                                                label={sale.paymentStatusLabel}
                                                tone={salePaymentStatusTone(
                                                    sale.paymentStatus,
                                                )}
                                            />
                                        </div>
                                        <p className="text-xs text-muted-foreground tabular-nums">
                                            Net{' '}
                                            <CurrencyDisplay
                                                amount={sale.netAmount}
                                                currency={sale.currency}
                                                className="font-medium text-foreground"
                                            />{' '}
                                            after{' '}
                                            <CurrencyDisplay
                                                amount={sale.deductionAmount}
                                                currency={sale.currency}
                                            />{' '}
                                            deductions
                                            {sale.reference && (
                                                <> · Ref: {sale.reference}</>
                                            )}
                                        </p>
                                        {investorMode && (
                                            <div className="flex flex-wrap gap-1.5">
                                                {sale.investorAgreementTitle && (
                                                    <Badge>
                                                        {
                                                            sale.investorAgreementTitle
                                                        }
                                                    </Badge>
                                                )}
                                                <StatusBadge
                                                    label={
                                                        sale.investorVisibilityStatusLabel
                                                    }
                                                    tone={visibilityStatusTone(
                                                        sale.investorVisibilityStatus,
                                                    )}
                                                />
                                            </div>
                                        )}
                                        {sale.evidence.length > 0 && (
                                            <EvidenceGallery
                                                items={sale.evidence}
                                                compact
                                                dialogTitle="Sale evidence"
                                            />
                                        )}
                                    </article>
                                ))}
                            </div>
                        ) : (
                            <EmptyState
                                title="No sales recorded yet"
                                description="Record buyer sales against harvests to track net revenue."
                                icon={ReceiptText}
                            />
                        )}
                    </div>
                )}
            </section>

            {investorMode && permissions.canViewFinance && (
                <section className="space-y-4 rounded-2xl border bg-card p-5 shadow-xs">
                    <div className="flex items-center gap-2">
                        <HandCoins className="size-4 text-primary" />
                        <Heading
                            variant="small"
                            title="Capital recovery and distributions"
                            description="Capital-first recovery before configurable profit sharing"
                        />
                    </div>
                    <DataTable
                        rows={distributionRecords}
                        columns={distributionColumns}
                        getRowKey={(row) => row.id}
                        caption="Capital recovery and investor distributions"
                        emptyState={
                            <EmptyState
                                title="No distribution records yet"
                                description="Sales linked to active investor agreements automatically calculate recovery and profit splits."
                                icon={HandCoins}
                            />
                        }
                    />
                </section>
            )}

            <SlideOverForm
                open={activeDrawer === 'harvest'}
                onOpenChange={(open) => {
                    if (!open) {
                        setActiveDrawer(null);
                    }
                }}
                title="Record harvest / output"
                wide
            >
                {currentTeamSlug &&
                    farms.length > 0 &&
                    commodities.length > 0 && (
                        <RecordHarvestForm
                            key={harvestFormKey}
                            teamSlug={currentTeamSlug}
                            currency={currency}
                            investorMode={investorMode}
                            canViewFinance={permissions.canViewFinance}
                            farms={farms}
                            commodities={commodities}
                            investorAgreements={investorAgreements}
                            options={options}
                            onSuccess={() => {
                                setHarvestFormKey((prev) => prev + 1);
                                setActiveDrawer(null);
                            }}
                        />
                    )}
            </SlideOverForm>

            <SlideOverForm
                open={activeDrawer === 'sale'}
                onOpenChange={(open) => {
                    if (!open) {
                        setActiveDrawer(null);
                    }
                }}
                title="Record sale"
                wide
            >
                {currentTeamSlug && harvestRecords.length > 0 && (
                    <RecordSaleForm
                        key={saleFormKey}
                        teamSlug={currentTeamSlug}
                        currency={currency}
                        investorMode={investorMode}
                        harvestRecords={harvestRecords}
                        investorAgreements={investorAgreements}
                        options={options}
                        onSuccess={() => {
                            setSaleFormKey((prev) => prev + 1);
                            setActiveDrawer(null);
                        }}
                    />
                )}
            </SlideOverForm>
        </div>
    );
}
