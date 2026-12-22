import { Head, router, setLayoutProps, usePage } from '@inertiajs/react';
import { Landmark, Plus } from 'lucide-react';
import type { FormEvent } from 'react';
import { useEffect, useMemo, useState } from 'react';
import {
    CurrencyDisplay,
    DateDisplay,
    EmptyState,
    EvidenceGallery,
    EvidenceUploader,
    Heading,
    InputError,
    PageHero,
    SlideOverForm,
    StatusBadge,
} from '@/components/common';
import {
    NativeSelect,
    NativeTextarea,
} from '@/components/finance/formControls';
import {
    appendFormFiles,
    formatMinorCurrency,
    reconciliationStatusTone,
    toFormData,
    transferStatusTone,
    visibilityStatusTone,
} from '@/components/finance/statusTone';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Spinner } from '@/components/ui/spinner';
import { formatCurrency } from '@/lib/currency';
import { routes } from '@/routes';
import type {
    Budget,
    Expense,
    ExternalTransfer,
    FinanceFarm,
    FinanceInvestorAgreement,
    FinanceOptions,
    FinancePermissions,
    FundingPhase,
} from '@/types';

type Props = {
    permissions: FinancePermissions;
    currency: string;
    farms: FinanceFarm[];
    budgets: Budget[];
    fundingPhases: FundingPhase[];
    expenses: Expense[];
    investorAgreements: FinanceInvestorAgreement[];
    externalTransfers: ExternalTransfer[];
    options: Pick<
        FinanceOptions,
        | 'externalTransferDirections'
        | 'externalTransferStatuses'
        | 'investorVisibilityStatuses'
        | 'transferReconciliationStatuses'
    >;
};

type FormErrors = Record<string, string>;

function ReconcileTransferForm({
    teamSlug,
    transfer,
    statuses,
}: {
    teamSlug: string;
    transfer: ExternalTransfer;
    statuses: FinanceOptions['transferReconciliationStatuses'];
}) {
    const [status, setStatus] = useState(statuses[0]?.value ?? '');
    const [reconciledAmount, setReconciledAmount] = useState(transfer.amount);
    const [reconciledAt, setReconciledAt] = useState('');
    const [notes, setNotes] = useState('');
    const [errors, setErrors] = useState<FormErrors>({});
    const [processing, setProcessing] = useState(false);

    const handleSubmit = (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();
        router.post(
            routes.finance.externalTransfers.reconciliationsStore(
                teamSlug,
                transfer.id,
            ),
            {
                status,
                reconciled_amount: reconciledAmount,
                reconciled_at: reconciledAt,
                notes,
            },
            {
                preserveScroll: true,
                onStart: () => setProcessing(true),
                onError: (errs) => setErrors(errs),
                onSuccess: () => {
                    setErrors({});
                    setNotes('');
                    setReconciledAt('');
                },
                onFinish: () => setProcessing(false),
            },
        );
    };

    return (
        <form
            onSubmit={handleSubmit}
            className="mt-3 grid gap-3 sm:grid-cols-2 lg:grid-cols-4"
        >
            <div className="grid gap-1.5">
                <Label htmlFor={`reconcile-status-${transfer.id}`}>
                    Reconciliation
                </Label>
                <NativeSelect
                    id={`reconcile-status-${transfer.id}`}
                    name="status"
                    value={status}
                    onChange={(event) => setStatus(event.target.value)}
                >
                    {statuses.map((option) => (
                        <option key={option.value} value={option.value}>
                            {option.label}
                        </option>
                    ))}
                </NativeSelect>
                <InputError message={errors.status} />
            </div>
            <div className="grid gap-1.5">
                <Label htmlFor={`reconcile-amount-${transfer.id}`}>
                    Amount ({transfer.currency})
                </Label>
                <Input
                    id={`reconcile-amount-${transfer.id}`}
                    name="reconciled_amount"
                    inputMode="decimal"
                    value={reconciledAmount}
                    onChange={(event) =>
                        setReconciledAmount(event.target.value)
                    }
                    required
                />
                <InputError message={errors.reconciled_amount} />
            </div>
            <div className="grid gap-1.5">
                <Label htmlFor={`reconcile-at-${transfer.id}`}>
                    Reconciled at
                </Label>
                <Input
                    id={`reconcile-at-${transfer.id}`}
                    name="reconciled_at"
                    type="datetime-local"
                    value={reconciledAt}
                    onChange={(event) => setReconciledAt(event.target.value)}
                />
                <InputError message={errors.reconciled_at} />
            </div>
            <div className="flex items-end">
                <Button
                    type="submit"
                    disabled={processing}
                    className="w-full sm:w-auto"
                >
                    {processing && <Spinner />}
                    Reconcile
                </Button>
            </div>
            <div className="grid gap-1.5 sm:col-span-2 lg:col-span-4">
                <Label htmlFor={`reconcile-notes-${transfer.id}`}>Notes</Label>
                <Input
                    id={`reconcile-notes-${transfer.id}`}
                    name="notes"
                    value={notes}
                    onChange={(event) => setNotes(event.target.value)}
                    placeholder="Optional bank statement reference or note"
                />
                <InputError message={errors.notes} />
            </div>
        </form>
    );
}

function RecordTransferForm({
    teamSlug,
    currency,
    farms,
    budgets,
    fundingPhases,
    expenses,
    investorAgreements,
    options,
    onSuccess,
}: {
    teamSlug: string;
    currency: string;
    farms: FinanceFarm[];
    budgets: Budget[];
    fundingPhases: FundingPhase[];
    expenses: Expense[];
    investorAgreements: FinanceInvestorAgreement[];
    options: Props['options'];
    onSuccess: () => void;
}) {
    const [farmId, setFarmId] = useState(
        farms[0]?.id ? String(farms[0].id) : '',
    );
    const [cycleId, setCycleId] = useState('');
    const [direction, setDirection] = useState('incoming');
    const [status, setStatus] = useState('recorded');
    const [budgetId, setBudgetId] = useState('');
    const [fundingPhaseId, setFundingPhaseId] = useState('');
    const [expenseId, setExpenseId] = useState('');
    const [investorAgreementId, setInvestorAgreementId] = useState('');
    const [visibilityStatus, setVisibilityStatus] = useState('private');
    const [transferType, setTransferType] = useState('recorded release');
    const [amount, setAmount] = useState('');
    const [transferredOn, setTransferredOn] = useState('');
    const [counterpartyName, setCounterpartyName] = useState('');
    const [reference, setReference] = useState('');
    const [notes, setNotes] = useState('');
    const [proofCaption, setProofCaption] = useState('');
    const [proofFiles, setProofFiles] = useState<File[]>([]);
    const [errors, setErrors] = useState<FormErrors>({});
    const [processing, setProcessing] = useState(false);
    const [uploadPct, setUploadPct] = useState<number | null>(null);

    const selectedFarm = farms.find((farm) => String(farm.id) === farmId);
    const farmBudgets = budgets.filter(
        (budget) => String(budget.farmId) === farmId,
    );
    const farmFundingPhases = fundingPhases.filter(
        (phase) => String(phase.farmId) === farmId,
    );
    const farmExpenses = expenses.filter(
        (expense) => String(expense.farmId) === farmId,
    );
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
            production_cycle_id: cycleId,
            direction,
            status,
            budget_id: budgetId,
            funding_phase_id: fundingPhaseId,
            expense_id: expenseId,
            investor_agreement_id: investorAgreementId,
            investor_visibility_status: visibilityStatus,
            transfer_type: transferType,
            amount,
            transferred_on: transferredOn,
            counterparty_name: counterpartyName,
            reference,
            notes,
            proof_caption: proofCaption,
        });
        appendFormFiles(formData, 'proof', proofFiles, false);

        router.post(
            routes.finance.externalTransfers.store(teamSlug),
            formData,
            {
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
            },
        );
    };

    if (farms.length === 0) {
        return (
            <p className="text-sm text-muted-foreground">
                Create a farm before adding external transfers.
            </p>
        );
    }

    return (
        <form onSubmit={handleSubmit} className="grid gap-4 sm:grid-cols-2">
            <div className="grid gap-1.5">
                <Label htmlFor="transfer-farm">Farm</Label>
                <NativeSelect
                    id="transfer-farm"
                    name="farm_id"
                    value={farmId}
                    onChange={(event) => {
                        setFarmId(event.target.value);
                        setCycleId('');
                        setBudgetId('');
                        setFundingPhaseId('');
                        setExpenseId('');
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
                <Label htmlFor="transfer-cycle">Cycle</Label>
                <NativeSelect
                    id="transfer-cycle"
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
                <Label htmlFor="transfer-direction">Direction</Label>
                <NativeSelect
                    id="transfer-direction"
                    name="direction"
                    value={direction}
                    onChange={(event) => setDirection(event.target.value)}
                    required
                >
                    {options.externalTransferDirections.map((option) => (
                        <option key={option.value} value={option.value}>
                            {option.label}
                        </option>
                    ))}
                </NativeSelect>
                <InputError message={errors.direction} />
            </div>
            <div className="grid gap-1.5">
                <Label htmlFor="transfer-status">Status</Label>
                <NativeSelect
                    id="transfer-status"
                    name="status"
                    value={status}
                    onChange={(event) => setStatus(event.target.value)}
                >
                    {options.externalTransferStatuses.map((option) => (
                        <option key={option.value} value={option.value}>
                            {option.label}
                        </option>
                    ))}
                </NativeSelect>
                <InputError message={errors.status} />
            </div>
            <div className="grid gap-1.5">
                <Label htmlFor="transfer-budget">Budget</Label>
                <NativeSelect
                    id="transfer-budget"
                    name="budget_id"
                    value={budgetId}
                    onChange={(event) => setBudgetId(event.target.value)}
                >
                    <option value="">No budget</option>
                    {farmBudgets.map((budget) => (
                        <option key={budget.id} value={String(budget.id)}>
                            {budget.name}
                        </option>
                    ))}
                </NativeSelect>
                <InputError message={errors.budget_id} />
            </div>
            <div className="grid gap-1.5">
                <Label htmlFor="transfer-phase">Funding phase</Label>
                <NativeSelect
                    id="transfer-phase"
                    name="funding_phase_id"
                    value={fundingPhaseId}
                    onChange={(event) => setFundingPhaseId(event.target.value)}
                >
                    <option value="">No phase</option>
                    {farmFundingPhases.map((phase) => (
                        <option key={phase.id} value={String(phase.id)}>
                            {phase.name}
                        </option>
                    ))}
                </NativeSelect>
                <InputError message={errors.funding_phase_id} />
            </div>
            <div className="grid gap-1.5">
                <Label htmlFor="transfer-expense">Expense</Label>
                <NativeSelect
                    id="transfer-expense"
                    name="expense_id"
                    value={expenseId}
                    onChange={(event) => setExpenseId(event.target.value)}
                >
                    <option value="">No expense</option>
                    {farmExpenses.map((expense) => (
                        <option key={expense.id} value={String(expense.id)}>
                            {expense.expenseCategoryName} /{' '}
                            {formatCurrency(expense.amount, expense.currency)}
                        </option>
                    ))}
                </NativeSelect>
                <InputError message={errors.expense_id} />
            </div>
            <div className="grid gap-1.5">
                <Label htmlFor="transfer-investor-agreement">
                    Investor agreement
                </Label>
                <NativeSelect
                    id="transfer-investor-agreement"
                    name="investor_agreement_id"
                    value={investorAgreementId}
                    onChange={(event) =>
                        setInvestorAgreementId(event.target.value)
                    }
                >
                    <option value="">Not linked</option>
                    {farmInvestorAgreements.map((agreement) => (
                        <option key={agreement.id} value={String(agreement.id)}>
                            {agreement.title} / {agreement.investorName}
                        </option>
                    ))}
                </NativeSelect>
                <InputError message={errors.investor_agreement_id} />
            </div>
            <div className="grid gap-1.5">
                <Label htmlFor="transfer-investor-visibility">
                    Investor visibility
                </Label>
                <NativeSelect
                    id="transfer-investor-visibility"
                    name="investor_visibility_status"
                    value={visibilityStatus}
                    onChange={(event) =>
                        setVisibilityStatus(event.target.value)
                    }
                >
                    {options.investorVisibilityStatuses.map((option) => (
                        <option key={option.value} value={option.value}>
                            {option.label}
                        </option>
                    ))}
                </NativeSelect>
                <InputError message={errors.investor_visibility_status} />
            </div>
            <div className="grid gap-1.5">
                <Label htmlFor="transfer-type">Type</Label>
                <Input
                    id="transfer-type"
                    name="transfer_type"
                    value={transferType}
                    onChange={(event) => setTransferType(event.target.value)}
                    required
                />
                <InputError message={errors.transfer_type} />
            </div>
            <div className="grid gap-1.5">
                <Label htmlFor="transfer-amount">Amount ({currency})</Label>
                <Input
                    id="transfer-amount"
                    name="amount"
                    value={amount}
                    onChange={(event) => setAmount(event.target.value)}
                    inputMode="decimal"
                    required
                />
                <InputError message={errors.amount} />
            </div>
            <div className="grid gap-1.5">
                <Label htmlFor="transfer-date">Transferred on</Label>
                <Input
                    id="transfer-date"
                    name="transferred_on"
                    type="date"
                    value={transferredOn}
                    onChange={(event) => setTransferredOn(event.target.value)}
                    required
                />
                <InputError message={errors.transferred_on} />
            </div>
            <div className="grid gap-1.5">
                <Label htmlFor="transfer-counterparty">Counterparty</Label>
                <Input
                    id="transfer-counterparty"
                    name="counterparty_name"
                    value={counterpartyName}
                    onChange={(event) =>
                        setCounterpartyName(event.target.value)
                    }
                />
                <InputError message={errors.counterparty_name} />
            </div>
            <div className="grid gap-1.5">
                <Label htmlFor="transfer-reference">Reference</Label>
                <Input
                    id="transfer-reference"
                    name="reference"
                    value={reference}
                    onChange={(event) => setReference(event.target.value)}
                />
                <InputError message={errors.reference} />
            </div>
            <div className="grid gap-1.5 sm:col-span-2">
                <Label htmlFor="transfer-notes">Notes</Label>
                <NativeTextarea
                    id="transfer-notes"
                    name="notes"
                    value={notes}
                    onChange={(event) => setNotes(event.target.value)}
                    rows={2}
                />
                <InputError message={errors.notes} />
            </div>
            <div className="grid gap-1.5 sm:col-span-2">
                <Label htmlFor="proof-caption">Proof caption</Label>
                <Input
                    id="proof-caption"
                    name="proof_caption"
                    value={proofCaption}
                    onChange={(event) => setProofCaption(event.target.value)}
                />
                <InputError message={errors.proof_caption} />
            </div>
            <div className="grid gap-1.5 sm:col-span-2">
                <Label>Proof</Label>
                <EvidenceUploader
                    files={proofFiles}
                    onChange={setProofFiles}
                    accept="image/*,application/pdf,.doc,.docx"
                    multiple={false}
                    label="Upload transfer proof"
                    hint="Bank slip, mobile money screenshot, or PDF"
                    name="proof"
                    error={errors.proof}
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
                    Record transfer
                </Button>
            </div>
        </form>
    );
}

export default function FinanceExternalTransfers({
    permissions,
    currency,
    farms,
    budgets,
    fundingPhases,
    expenses,
    investorAgreements,
    externalTransfers,
    options,
}: Props) {
    const { props: shared } = usePage();
    const currentTeamSlug = shared.currentTeam?.slug ?? '';
    const [drawerOpen, setDrawerOpen] = useState(false);
    const [formKey, setFormKey] = useState(0);
    const [farmFilter, setFarmFilter] = useState('all');
    const [directionFilter, setDirectionFilter] = useState('all');
    const [statusFilter, setStatusFilter] = useState('all');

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
                    title: 'Finance',
                    href: routes.finance.index(currentTeamSlug),
                },
                {
                    title: 'External Transfers',
                    href: routes.finance.externalTransfers.index(
                        currentTeamSlug,
                    ),
                },
            ],
        });
    }, [currentTeamSlug]);

    const filteredTransfers = useMemo(
        () =>
            externalTransfers.filter(
                (transfer) =>
                    (farmFilter === 'all' ||
                        String(transfer.farmId) === farmFilter) &&
                    (directionFilter === 'all' ||
                        transfer.direction === directionFilter) &&
                    (statusFilter === 'all' ||
                        transfer.status === statusFilter),
            ),
        [externalTransfers, farmFilter, directionFilter, statusFilter],
    );

    const incomingTotal = useMemo(() => {
        const minor = externalTransfers
            .filter((transfer) => transfer.direction === 'incoming')
            .reduce((sum, transfer) => sum + (transfer.amountMinor ?? 0), 0);

        return formatMinorCurrency(minor, currency);
    }, [externalTransfers, currency]);

    const outgoingTotal = useMemo(() => {
        const minor = externalTransfers
            .filter((transfer) => transfer.direction === 'outgoing')
            .reduce((sum, transfer) => sum + (transfer.amountMinor ?? 0), 0);

        return formatMinorCurrency(minor, currency);
    }, [externalTransfers, currency]);

    return (
        <div className="flex flex-1 flex-col gap-6 p-4 md:p-6">
            <Head title="Finance / External Transfers" />

            <PageHero
                eyebrow="Farm Accounting"
                title="External transfers"
                description="Recorded bank/mobile releases, transfer proof, references, and reconciliation history."
                actions={
                    permissions.canManageFinance &&
                    currentTeamSlug &&
                    farms.length > 0 ? (
                        <Button
                            type="button"
                            className="bg-white text-[#1b4d3e] hover:bg-emerald-50"
                            onClick={() => {
                                setFormKey((prev) => prev + 1);
                                setDrawerOpen(true);
                            }}
                        >
                            <Plus className="size-4" />
                            Record transfer
                        </Button>
                    ) : undefined
                }
                metrics={
                    <>
                        <div className="px-4 py-3 sm:px-6">
                            <p className="text-xs text-emerald-100/75">
                                Transfers
                            </p>
                            <p className="mt-0.5 text-lg font-semibold tabular-nums">
                                {externalTransfers.length}
                            </p>
                        </div>
                        <div className="border-s border-white/15 px-4 py-3 sm:px-6">
                            <p className="text-xs text-emerald-100/75">
                                Incoming
                            </p>
                            <p className="mt-0.5 text-base font-semibold whitespace-nowrap tabular-nums sm:text-lg">
                                {incomingTotal}
                            </p>
                        </div>
                        <div className="col-span-2 border-t border-white/15 px-4 py-3 sm:col-span-2 sm:border-s sm:border-t-0 sm:px-6">
                            <p className="text-xs text-emerald-100/75">
                                Outgoing
                            </p>
                            <p className="mt-0.5 text-base font-semibold whitespace-nowrap tabular-nums sm:text-lg">
                                {outgoingTotal}
                            </p>
                        </div>
                    </>
                }
            />

            <div className="flex flex-wrap items-center gap-2">
                <NativeSelect
                    value={farmFilter}
                    onChange={(event) => setFarmFilter(event.target.value)}
                    aria-label="Filter transfers by farm"
                    className="w-auto min-w-36 bg-card"
                >
                    <option value="all">All farms</option>
                    {farms.map((farm) => (
                        <option key={farm.id} value={String(farm.id)}>
                            {farm.name}
                        </option>
                    ))}
                </NativeSelect>
                <NativeSelect
                    value={directionFilter}
                    onChange={(event) => setDirectionFilter(event.target.value)}
                    aria-label="Filter transfers by direction"
                    className="w-auto min-w-40 bg-card"
                >
                    <option value="all">All directions</option>
                    {options.externalTransferDirections.map((option) => (
                        <option key={option.value} value={option.value}>
                            {option.label}
                        </option>
                    ))}
                </NativeSelect>
                <NativeSelect
                    value={statusFilter}
                    onChange={(event) => setStatusFilter(event.target.value)}
                    aria-label="Filter transfers by status"
                    className="w-auto min-w-36 bg-card"
                >
                    <option value="all">All statuses</option>
                    {options.externalTransferStatuses.map((option) => (
                        <option key={option.value} value={option.value}>
                            {option.label}
                        </option>
                    ))}
                </NativeSelect>
            </div>

            <section className="space-y-4">
                <div className="flex items-center gap-2">
                    <Landmark className="size-4 text-primary" />
                    <Heading
                        variant="small"
                        title="External transfer register"
                        description="Proof and reconciliation history"
                    />
                </div>

                {filteredTransfers.length > 0 ? (
                    <div className="space-y-4">
                        {filteredTransfers.map((transfer) => (
                            <article
                                key={transfer.id}
                                className="space-y-4 rounded-2xl border bg-card p-5 text-sm shadow-xs"
                            >
                                <div className="flex flex-wrap items-start justify-between gap-3">
                                    <div className="min-w-0">
                                        <h2 className="text-base font-semibold">
                                            {transfer.directionLabel} /{' '}
                                            {transfer.transferType}
                                        </h2>
                                        <p className="text-xs text-muted-foreground">
                                            {transfer.farmName}
                                            {transfer.productionCycleName && (
                                                <>
                                                    {' · '}
                                                    {
                                                        transfer.productionCycleName
                                                    }
                                                </>
                                            )}
                                            {' · '}
                                            <DateDisplay
                                                value={transfer.transferredOn}
                                                className="whitespace-nowrap"
                                            />
                                        </p>
                                    </div>
                                    <div className="flex flex-wrap items-center gap-2">
                                        <StatusBadge
                                            label={formatCurrency(
                                                transfer.amount,
                                                transfer.currency,
                                            )}
                                            tone="outline"
                                            className="tabular-nums"
                                        />
                                        <StatusBadge
                                            label={transfer.statusLabel}
                                            tone={transferStatusTone(
                                                transfer.status,
                                            )}
                                        />
                                    </div>
                                </div>

                                <div className="flex flex-wrap gap-1.5">
                                    {transfer.investorAgreementTitle && (
                                        <Badge>
                                            {transfer.investorAgreementTitle}
                                        </Badge>
                                    )}
                                    <StatusBadge
                                        label={
                                            transfer.investorVisibilityStatusLabel
                                        }
                                        tone={visibilityStatusTone(
                                            transfer.investorVisibilityStatus,
                                        )}
                                    />
                                    {transfer.fundingPhaseName && (
                                        <Badge variant="outline">
                                            {transfer.fundingPhaseName}
                                        </Badge>
                                    )}
                                </div>

                                <dl className="grid gap-3 rounded-xl bg-muted/40 p-3.5 sm:grid-cols-2">
                                    <div className="min-w-0">
                                        <dt className="text-xs text-muted-foreground">
                                            Counterparty
                                        </dt>
                                        <dd className="mt-0.5 font-medium break-words">
                                            {transfer.counterpartyName ??
                                                'No counterparty'}
                                        </dd>
                                    </div>
                                    <div className="min-w-0">
                                        <dt className="text-xs text-muted-foreground">
                                            Reference
                                        </dt>
                                        <dd className="mt-0.5 font-medium break-words">
                                            {transfer.reference ??
                                                'No reference'}
                                        </dd>
                                    </div>
                                </dl>

                                {transfer.notes && (
                                    <p className="text-xs whitespace-pre-line text-muted-foreground">
                                        {transfer.notes}
                                    </p>
                                )}

                                {transfer.proof.length > 0 && (
                                    <EvidenceGallery
                                        items={transfer.proof}
                                        compact
                                        dialogTitle="Transfer proof"
                                    />
                                )}

                                {transfer.reconciliations.length > 0 && (
                                    <div className="space-y-2">
                                        {transfer.reconciliations.map(
                                            (reconciliation) => (
                                                <div
                                                    key={reconciliation.id}
                                                    className="flex flex-wrap items-center justify-between gap-2 rounded-xl border bg-muted/20 p-3"
                                                >
                                                    <div className="space-y-0.5">
                                                        <div className="flex flex-wrap items-center gap-2">
                                                            <StatusBadge
                                                                label={
                                                                    reconciliation.statusLabel
                                                                }
                                                                tone={reconciliationStatusTone(
                                                                    reconciliation.status,
                                                                )}
                                                            />
                                                            <CurrencyDisplay
                                                                amount={
                                                                    reconciliation.reconciledAmount
                                                                }
                                                                currency={
                                                                    transfer.currency
                                                                }
                                                                className="font-medium"
                                                            />
                                                        </div>
                                                        {reconciliation.notes && (
                                                            <p className="text-xs text-muted-foreground">
                                                                {
                                                                    reconciliation.notes
                                                                }
                                                            </p>
                                                        )}
                                                    </div>
                                                    <DateDisplay
                                                        value={
                                                            reconciliation.reconciledAt
                                                        }
                                                        withTime
                                                        className="text-xs text-muted-foreground"
                                                    />
                                                </div>
                                            ),
                                        )}
                                    </div>
                                )}

                                {permissions.canManageFinance &&
                                    currentTeamSlug && (
                                        <details className="border-t pt-3">
                                            <summary className="cursor-pointer text-xs font-medium text-primary hover:underline">
                                                Reconcile transfer
                                            </summary>
                                            <ReconcileTransferForm
                                                teamSlug={currentTeamSlug}
                                                transfer={transfer}
                                                statuses={
                                                    options.transferReconciliationStatuses
                                                }
                                            />
                                        </details>
                                    )}
                            </article>
                        ))}
                    </div>
                ) : (
                    <EmptyState
                        title="No external transfers yet"
                        description="Record incoming investor funding or outgoing disbursements alongside bank transfer proof."
                        icon={Landmark}
                    />
                )}
            </section>

            <SlideOverForm
                open={drawerOpen}
                onOpenChange={setDrawerOpen}
                title="Record external transfer"
                description="External tracking only: no wallet, escrow, collection, or disbursement."
                wide
            >
                {currentTeamSlug && (
                    <RecordTransferForm
                        key={formKey}
                        teamSlug={currentTeamSlug}
                        currency={currency}
                        farms={farms}
                        budgets={budgets}
                        fundingPhases={fundingPhases}
                        expenses={expenses}
                        investorAgreements={investorAgreements}
                        options={options}
                        onSuccess={() => {
                            setFormKey((prev) => prev + 1);
                            setDrawerOpen(false);
                        }}
                    />
                )}
            </SlideOverForm>
        </div>
    );
}
