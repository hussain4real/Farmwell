import { Head, router, setLayoutProps, usePage } from '@inertiajs/react';
import {
    AlertTriangle,
    Banknote,
    CircleDollarSign,
    Plus,
    ReceiptText,
} from 'lucide-react';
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
    MetricCard,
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
    fundingPhaseStatusTone,
    toFormData,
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
    CarryForward,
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
    investorAgreements: FinanceInvestorAgreement[];
    fundingPhases: FundingPhase[];
    carryForward: CarryForward;
    options: Pick<
        FinanceOptions,
        'fundingPhaseStatuses' | 'investorVisibilityStatuses'
    >;
};

type FormErrors = Record<string, string>;

function firstEvidenceError(
    errors: FormErrors,
    prefix: string,
): string | undefined {
    return (
        errors[prefix] ??
        errors[`${prefix}.0`] ??
        Object.entries(errors).find(([key]) =>
            key.startsWith(`${prefix}.`),
        )?.[1]
    );
}

function SubmitFundingPhaseForm({
    teamSlug,
    phase,
}: {
    teamSlug: string;
    phase: FundingPhase;
}) {
    const [files, setFiles] = useState<File[]>([]);
    const [errors, setErrors] = useState<FormErrors>({});
    const [processing, setProcessing] = useState(false);

    const handleSubmit = (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();
        const formData = new FormData();
        appendFormFiles(formData, 'milestone_evidence', files, true);

        router.post(
            routes.finance.fundingPhases.submit(teamSlug, phase.id),
            formData,
            {
                preserveScroll: true,
                onStart: () => setProcessing(true),
                onError: (errs) => setErrors(errs),
                onSuccess: () => {
                    setErrors({});
                    setFiles([]);
                },
                onFinish: () => setProcessing(false),
            },
        );
    };

    return (
        <form
            onSubmit={handleSubmit}
            className="grid gap-3 rounded-xl border bg-muted/25 p-3.5"
        >
            <div className="grid gap-1.5">
                <Label>Milestone evidence</Label>
                <EvidenceUploader
                    files={files}
                    onChange={setFiles}
                    accept="image/*,application/pdf,.doc,.docx"
                    multiple
                    maxFiles={5}
                    label="Attach milestone evidence"
                    hint="Optional photos or supporting documents"
                    name="milestone_evidence[]"
                    error={firstEvidenceError(errors, 'milestone_evidence')}
                    disabled={processing}
                />
            </div>
            <Button
                type="submit"
                disabled={processing}
                className="w-full sm:w-auto"
            >
                {processing && <Spinner />}
                Submit for investor approval
            </Button>
        </form>
    );
}

function ReleaseFundingPhaseForm({
    teamSlug,
    phase,
}: {
    teamSlug: string;
    phase: FundingPhase;
}) {
    const [amount, setAmount] = useState('');
    const [releasedOn, setReleasedOn] = useState('');
    const [errors, setErrors] = useState<FormErrors>({});
    const [processing, setProcessing] = useState(false);

    const handleSubmit = (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();
        router.post(
            routes.finance.fundingPhases.release(teamSlug, phase.id),
            {
                amount,
                released_on: releasedOn,
            },
            {
                preserveScroll: true,
                onStart: () => setProcessing(true),
                onError: (errs) => setErrors(errs),
                onSuccess: () => {
                    setErrors({});
                    setAmount('');
                    setReleasedOn('');
                },
                onFinish: () => setProcessing(false),
            },
        );
    };

    return (
        <form
            onSubmit={handleSubmit}
            className="grid gap-3 rounded-xl border bg-muted/25 p-3.5 sm:grid-cols-2"
        >
            <div className="grid gap-1.5">
                <Label htmlFor={`release-amount-${phase.id}`}>
                    Recorded release ({phase.currency})
                </Label>
                <Input
                    id={`release-amount-${phase.id}`}
                    name="amount"
                    value={amount}
                    onChange={(event) => setAmount(event.target.value)}
                    inputMode="decimal"
                    required
                />
                <InputError message={errors.amount} />
            </div>
            <div className="grid gap-1.5">
                <Label htmlFor={`release-date-${phase.id}`}>Released on</Label>
                <Input
                    id={`release-date-${phase.id}`}
                    name="released_on"
                    type="date"
                    value={releasedOn}
                    onChange={(event) => setReleasedOn(event.target.value)}
                    required
                />
                <InputError message={errors.released_on} />
            </div>
            <div className="space-y-2 sm:col-span-2">
                <p className="text-xs text-muted-foreground">
                    Recording a release automatically updates the linked
                    agreement&apos;s recorded funding.
                </p>
                <Button
                    type="submit"
                    disabled={processing}
                    className="w-full sm:w-auto"
                >
                    {processing && <Spinner />}
                    Record release
                </Button>
            </div>
        </form>
    );
}

function EditFundingPhaseForm({
    teamSlug,
    phase,
    onSuccess,
}: {
    teamSlug: string;
    phase: FundingPhase;
    onSuccess: () => void;
}) {
    const [name, setName] = useState(phase.name);
    const [requestedAmount, setRequestedAmount] = useState(
        phase.requestedAmount ?? '',
    );
    const [milestone, setMilestone] = useState(phase.milestone ?? '');
    const [expectedOn, setExpectedOn] = useState(phase.expectedOn ?? '');
    const [notes, setNotes] = useState(phase.notes ?? '');
    const [errors, setErrors] = useState<FormErrors>({});
    const [processing, setProcessing] = useState(false);

    const handleSubmit = (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();
        router.patch(
            routes.finance.fundingPhases.update(teamSlug, phase.id),
            {
                name,
                requested_amount: requestedAmount,
                milestone,
                expected_on: expectedOn,
                notes,
            },
            {
                preserveScroll: true,
                onStart: () => setProcessing(true),
                onError: (errs) => setErrors(errs),
                onSuccess: () => {
                    setErrors({});
                    onSuccess();
                },
                onFinish: () => setProcessing(false),
            },
        );
    };

    return (
        <form
            onSubmit={handleSubmit}
            aria-label="Edit funding request"
            className="grid gap-4"
        >
            <p className="text-sm text-muted-foreground">
                The investor will see the updated request.
            </p>
            <div aria-live="polite" className="grid gap-4">
                <div className="grid gap-2">
                    <Label htmlFor="fundingPhase-edit-name">Request name</Label>
                    <Input
                        id="fundingPhase-edit-name"
                        name="name"
                        value={name}
                        onChange={(event) => setName(event.target.value)}
                        required
                        maxLength={255}
                        aria-invalid={Boolean(errors.name)}
                        className="min-h-11"
                    />
                    <InputError message={errors.name} />
                </div>
                <div className="grid gap-2">
                    <Label htmlFor="fundingPhase-edit-requested-amount">
                        Requested amount ({phase.currency})
                    </Label>
                    <Input
                        id="fundingPhase-edit-requested-amount"
                        name="requested_amount"
                        value={requestedAmount}
                        onChange={(event) =>
                            setRequestedAmount(event.target.value)
                        }
                        required
                        inputMode="decimal"
                        aria-invalid={Boolean(errors.requested_amount)}
                        className="min-h-11"
                    />
                    <InputError message={errors.requested_amount} />
                </div>
                <div className="grid gap-2">
                    <Label htmlFor="fundingPhase-edit-milestone">
                        Milestone
                    </Label>
                    <Input
                        id="fundingPhase-edit-milestone"
                        name="milestone"
                        value={milestone}
                        onChange={(event) => setMilestone(event.target.value)}
                        maxLength={255}
                        aria-invalid={Boolean(errors.milestone)}
                        className="min-h-11"
                    />
                    <InputError message={errors.milestone} />
                </div>
                <div className="grid gap-2">
                    <Label htmlFor="fundingPhase-edit-expected-on">
                        Expected on
                    </Label>
                    <Input
                        id="fundingPhase-edit-expected-on"
                        name="expected_on"
                        value={expectedOn}
                        onChange={(event) => setExpectedOn(event.target.value)}
                        type="date"
                        aria-invalid={Boolean(errors.expected_on)}
                        className="min-h-11"
                    />
                    <InputError message={errors.expected_on} />
                </div>
                <div className="grid gap-2">
                    <Label htmlFor="fundingPhase-edit-notes">Notes</Label>
                    <NativeTextarea
                        id="fundingPhase-edit-notes"
                        name="notes"
                        value={notes}
                        onChange={(event) => setNotes(event.target.value)}
                        maxLength={4000}
                        aria-invalid={Boolean(errors.notes)}
                        rows={3}
                    />
                    <InputError message={errors.notes} />
                </div>
            </div>
            <Button type="submit" className="min-h-11" disabled={processing}>
                {processing && <Spinner />}
                Save changes
            </Button>
        </form>
    );
}

function CreateFundingPhaseForm({
    teamSlug,
    currency,
    farms,
    budgets,
    investorAgreements,
    options,
    onSuccess,
}: {
    teamSlug: string;
    currency: string;
    farms: FinanceFarm[];
    budgets: Budget[];
    investorAgreements: FinanceInvestorAgreement[];
    options: Props['options'];
    onSuccess: () => void;
}) {
    const [farmId, setFarmId] = useState(
        farms[0]?.id ? String(farms[0].id) : '',
    );
    const [cycleId, setCycleId] = useState('');
    const [budgetId, setBudgetId] = useState('');
    const [investorAgreementId, setInvestorAgreementId] = useState('');
    const [status, setStatus] = useState('draft');
    const [visibilityStatus, setVisibilityStatus] = useState('private');
    const [name, setName] = useState('');
    const [milestone, setMilestone] = useState('');
    const [plannedAmount, setPlannedAmount] = useState('');
    const [requestedAmount, setRequestedAmount] = useState('');
    const [approvedAmount, setApprovedAmount] = useState('');
    const [releasedAmount, setReleasedAmount] = useState('');
    const [expectedOn, setExpectedOn] = useState('');
    const [releasedOn, setReleasedOn] = useState('');
    const [notes, setNotes] = useState('');
    const [evidenceFiles, setEvidenceFiles] = useState<File[]>([]);
    const [errors, setErrors] = useState<FormErrors>({});
    const [processing, setProcessing] = useState(false);

    const selectedFarm = farms.find((farm) => String(farm.id) === farmId);
    const farmBudgets = budgets.filter(
        (budget) => String(budget.farmId) === farmId,
    );
    const farmInvestorAgreements = investorAgreements.filter(
        (agreement) =>
            String(agreement.farmId) === farmId &&
            (!cycleId ||
                agreement.productionCycleId === null ||
                String(agreement.productionCycleId) === cycleId),
    );
    const visibleStatuses = options.fundingPhaseStatuses.filter(
        (item) => !investorAgreementId || item.value === 'requested',
    );

    const handleSubmit = (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();
        const formData = toFormData({
            farm_id: farmId,
            production_cycle_id: cycleId,
            budget_id: budgetId,
            investor_agreement_id: investorAgreementId,
            status: investorAgreementId ? 'requested' : status,
            investor_visibility_status: visibilityStatus,
            name,
            milestone,
            planned_amount: plannedAmount,
            requested_amount: requestedAmount,
            approved_amount: investorAgreementId ? '' : approvedAmount,
            externally_released_amount: investorAgreementId
                ? ''
                : releasedAmount,
            expected_on: expectedOn,
            released_on: investorAgreementId ? '' : releasedOn,
            notes,
        });
        appendFormFiles(formData, 'milestone_evidence', evidenceFiles, true);

        router.post(routes.finance.fundingPhases.store(teamSlug), formData, {
            preserveScroll: true,
            onStart: () => setProcessing(true),
            onError: (errs) => setErrors(errs),
            onSuccess: () => {
                setErrors({});
                onSuccess();
            },
            onFinish: () => setProcessing(false),
        });
    };

    if (farms.length === 0) {
        return (
            <p className="text-sm text-muted-foreground">
                Create a farm before adding funding phases.
            </p>
        );
    }

    return (
        <form onSubmit={handleSubmit} className="grid gap-4 sm:grid-cols-2">
            <div className="grid gap-1.5">
                <Label htmlFor="phase-farm">Farm</Label>
                <NativeSelect
                    id="phase-farm"
                    name="farm_id"
                    value={farmId}
                    onChange={(event) => {
                        setFarmId(event.target.value);
                        setCycleId('');
                        setBudgetId('');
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
                <Label htmlFor="phase-cycle">Cycle</Label>
                <NativeSelect
                    id="phase-cycle"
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
                <Label htmlFor="phase-budget">Budget</Label>
                <NativeSelect
                    id="phase-budget"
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
                <Label htmlFor="phase-status">Status</Label>
                <NativeSelect
                    id="phase-status"
                    name="status"
                    value={investorAgreementId ? 'requested' : status}
                    onChange={(event) => setStatus(event.target.value)}
                >
                    {visibleStatuses.map((option) => (
                        <option key={option.value} value={option.value}>
                            {option.label}
                        </option>
                    ))}
                </NativeSelect>
                <InputError message={errors.status} />
            </div>
            <div className="grid gap-1.5">
                <Label htmlFor="phase-investor-agreement">
                    Investor agreement
                </Label>
                <NativeSelect
                    id="phase-investor-agreement"
                    name="investor_agreement_id"
                    value={investorAgreementId}
                    onChange={(event) => {
                        const next = event.target.value;
                        setInvestorAgreementId(next);

                        if (next) {
                            setStatus('requested');
                        }
                    }}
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
                <Label htmlFor="phase-investor-visibility">
                    Investor visibility
                </Label>
                <NativeSelect
                    id="phase-investor-visibility"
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
                <Label htmlFor="phase-name">Name</Label>
                <Input
                    id="phase-name"
                    name="name"
                    value={name}
                    onChange={(event) => setName(event.target.value)}
                    required
                />
                <InputError message={errors.name} />
            </div>
            <div className="grid gap-1.5">
                <Label htmlFor="phase-milestone">Milestone</Label>
                <Input
                    id="phase-milestone"
                    name="milestone"
                    value={milestone}
                    onChange={(event) => setMilestone(event.target.value)}
                />
                <InputError message={errors.milestone} />
            </div>
            <div className="grid gap-1.5 sm:col-span-2">
                <Label>Milestone evidence</Label>
                <EvidenceUploader
                    files={evidenceFiles}
                    onChange={setEvidenceFiles}
                    accept="image/*,application/pdf,.doc,.docx"
                    multiple
                    maxFiles={5}
                    label="Upload milestone evidence"
                    hint="JPG, PNG, WEBP, PDF, DOC, or DOCX"
                    name="milestone_evidence[]"
                    error={firstEvidenceError(errors, 'milestone_evidence')}
                    disabled={processing}
                />
            </div>
            <div className="grid gap-1.5">
                <Label htmlFor="phase-planned">
                    Planned amount ({currency})
                </Label>
                <Input
                    id="phase-planned"
                    name="planned_amount"
                    value={plannedAmount}
                    onChange={(event) => setPlannedAmount(event.target.value)}
                    inputMode="decimal"
                />
                <InputError message={errors.planned_amount} />
            </div>
            <div className="grid gap-1.5">
                <Label htmlFor="phase-requested">
                    Requested amount ({currency})
                </Label>
                <Input
                    id="phase-requested"
                    name="requested_amount"
                    value={requestedAmount}
                    onChange={(event) => setRequestedAmount(event.target.value)}
                    inputMode="decimal"
                />
                <InputError message={errors.requested_amount} />
            </div>
            {!investorAgreementId && (
                <>
                    <div className="grid gap-1.5">
                        <Label htmlFor="phase-approved">
                            Approved amount ({currency})
                        </Label>
                        <Input
                            id="phase-approved"
                            name="approved_amount"
                            value={approvedAmount}
                            onChange={(event) =>
                                setApprovedAmount(event.target.value)
                            }
                            inputMode="decimal"
                        />
                        <InputError message={errors.approved_amount} />
                    </div>
                    <div className="grid gap-1.5">
                        <Label htmlFor="phase-released">
                            Recorded release ({currency})
                        </Label>
                        <Input
                            id="phase-released"
                            name="externally_released_amount"
                            value={releasedAmount}
                            onChange={(event) =>
                                setReleasedAmount(event.target.value)
                            }
                            inputMode="decimal"
                        />
                        <InputError
                            message={errors.externally_released_amount}
                        />
                    </div>
                </>
            )}
            <div className="grid gap-1.5">
                <Label htmlFor="phase-expected">Expected on</Label>
                <Input
                    id="phase-expected"
                    name="expected_on"
                    type="date"
                    value={expectedOn}
                    onChange={(event) => setExpectedOn(event.target.value)}
                />
                <InputError message={errors.expected_on} />
            </div>
            {!investorAgreementId && (
                <div className="grid gap-1.5">
                    <Label htmlFor="phase-released-on">Released on</Label>
                    <Input
                        id="phase-released-on"
                        name="released_on"
                        type="date"
                        value={releasedOn}
                        onChange={(event) => setReleasedOn(event.target.value)}
                    />
                    <InputError message={errors.released_on} />
                </div>
            )}
            <div className="grid gap-1.5 sm:col-span-2">
                <Label htmlFor="phase-notes">Notes</Label>
                <NativeTextarea
                    id="phase-notes"
                    name="notes"
                    value={notes}
                    onChange={(event) => setNotes(event.target.value)}
                    rows={2}
                />
                <InputError message={errors.notes} />
            </div>
            <div className="sm:col-span-2">
                <Button
                    type="submit"
                    disabled={processing}
                    className="w-full sm:w-auto"
                >
                    {processing && <Spinner />}
                    Create phase
                </Button>
            </div>
        </form>
    );
}

export default function FinanceFundingPhases({
    permissions,
    currency,
    farms,
    budgets,
    investorAgreements,
    fundingPhases,
    carryForward,
    options,
}: Props) {
    const page = usePage();
    const currentTeamSlug = page.props.currentTeam?.slug ?? '';
    const [drawerOpen, setDrawerOpen] = useState(false);
    const [formKey, setFormKey] = useState(0);
    const [farmFilter, setFarmFilter] = useState('all');
    const [statusFilter, setStatusFilter] = useState('all');
    const [editingRecord, setEditingRecord] = useState<FundingPhase | null>(
        () => {
            if (!permissions.canManageFinance) {
                return null;
            }

            const query = page.url.split('?')[1] ?? '';
            const requestedEditId = new URLSearchParams(query).get('edit');

            if (!requestedEditId) {
                return null;
            }

            return (
                fundingPhases.find(
                    (phase) =>
                        phase.canEditRequest &&
                        String(phase.id) === requestedEditId,
                ) ?? null
            );
        },
    );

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
                    title: 'Funding Phases',
                    href: routes.finance.fundingPhases.index(currentTeamSlug),
                },
            ],
        });
    }, [currentTeamSlug]);

    const filteredPhases = useMemo(
        () =>
            fundingPhases.filter(
                (phase) =>
                    (farmFilter === 'all' ||
                        String(phase.farmId) === farmFilter) &&
                    (statusFilter === 'all' || phase.status === statusFilter),
            ),
        [fundingPhases, farmFilter, statusFilter],
    );

    const carryForwardNegative = carryForward.carryForwardMinor < 0;

    return (
        <div className="flex flex-1 flex-col gap-6 p-4 md:p-6">
            <Head title="Finance / Funding Phases" />

            <PageHero
                eyebrow="Farm Accounting"
                title="Funding phases"
                description="Recorded releases, phase milestones, investor approval requests, and carry-forward balances."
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
                            Create phase
                        </Button>
                    ) : undefined
                }
            />

            <section className="grid gap-3 sm:grid-cols-3">
                <MetricCard
                    label="Released"
                    value={formatCurrency(carryForward.released, currency)}
                    icon={Banknote}
                    tone="emerald"
                />
                <MetricCard
                    label="Spent"
                    value={formatCurrency(carryForward.spent, currency)}
                    icon={ReceiptText}
                    tone="amber"
                />
                <MetricCard
                    label="Carry-forward"
                    value={formatCurrency(carryForward.carryForward, currency)}
                    icon={
                        carryForwardNegative ? AlertTriangle : CircleDollarSign
                    }
                    tone={carryForwardNegative ? 'rose' : 'cyan'}
                />
            </section>

            <div className="flex flex-wrap items-center gap-2">
                <NativeSelect
                    value={farmFilter}
                    onChange={(event) => setFarmFilter(event.target.value)}
                    aria-label="Filter phases by farm"
                    className="w-auto min-w-40 bg-card"
                >
                    <option value="all">All farms</option>
                    {farms.map((farm) => (
                        <option key={farm.id} value={String(farm.id)}>
                            {farm.name}
                        </option>
                    ))}
                </NativeSelect>
                <NativeSelect
                    value={statusFilter}
                    onChange={(event) => setStatusFilter(event.target.value)}
                    aria-label="Filter phases by status"
                    className="w-auto min-w-40 bg-card"
                >
                    <option value="all">All statuses</option>
                    {options.fundingPhaseStatuses.map((option) => (
                        <option key={option.value} value={option.value}>
                            {option.label}
                        </option>
                    ))}
                </NativeSelect>
            </div>

            <section className="space-y-4">
                <div className="flex items-center gap-2">
                    <Banknote className="size-4 text-primary" />
                    <Heading
                        variant="small"
                        title="Funding phase register"
                        description="Phase totals, milestone proof, and investor release status"
                    />
                </div>

                {filteredPhases.length > 0 ? (
                    <div className="grid gap-4 xl:grid-cols-2">
                        {filteredPhases.map((phase) => (
                            <article
                                key={phase.id}
                                className="space-y-4 rounded-2xl border bg-card p-5 text-sm shadow-xs"
                            >
                                <div className="flex flex-wrap items-start justify-between gap-3">
                                    <div className="min-w-0">
                                        <h2 className="text-base font-semibold">
                                            {phase.name}
                                        </h2>
                                        <p className="text-xs text-muted-foreground">
                                            {phase.farmName}
                                            {phase.productionCycleName && (
                                                <>
                                                    {' · '}
                                                    {phase.productionCycleName}
                                                </>
                                            )}
                                            {phase.milestone && (
                                                <> · {phase.milestone}</>
                                            )}
                                        </p>
                                    </div>
                                    <StatusBadge
                                        label={phase.statusLabel}
                                        tone={fundingPhaseStatusTone(
                                            phase.status,
                                        )}
                                    />
                                </div>

                                <div className="flex flex-wrap gap-1.5">
                                    {phase.investorAgreementTitle && (
                                        <Badge>
                                            {phase.investorAgreementTitle}
                                        </Badge>
                                    )}
                                    <StatusBadge
                                        label={
                                            phase.investorVisibilityStatusLabel
                                        }
                                        tone={visibilityStatusTone(
                                            phase.investorVisibilityStatus,
                                        )}
                                    />
                                    {phase.expectedOn && (
                                        <Badge variant="outline">
                                            Expected{' '}
                                            <DateDisplay
                                                value={phase.expectedOn}
                                                className="ml-1"
                                            />
                                        </Badge>
                                    )}
                                    {phase.releasedOn && (
                                        <Badge variant="outline">
                                            Released{' '}
                                            <DateDisplay
                                                value={phase.releasedOn}
                                                className="ml-1"
                                            />
                                        </Badge>
                                    )}
                                </div>

                                <dl className="grid grid-cols-2 gap-3 rounded-xl bg-muted/40 p-3.5">
                                    <div className="min-w-0">
                                        <dt className="text-xs text-muted-foreground">
                                            Planned
                                        </dt>
                                        <dd className="mt-0.5 font-semibold whitespace-nowrap tabular-nums">
                                            <CurrencyDisplay
                                                amount={phase.plannedAmount}
                                                currency={phase.currency}
                                            />
                                        </dd>
                                    </div>
                                    <div className="min-w-0">
                                        <dt className="text-xs text-muted-foreground">
                                            Requested
                                        </dt>
                                        <dd className="mt-0.5 font-semibold whitespace-nowrap tabular-nums">
                                            <CurrencyDisplay
                                                amount={phase.requestedAmount}
                                                currency={phase.currency}
                                            />
                                        </dd>
                                    </div>
                                    <div className="min-w-0">
                                        <dt className="text-xs text-muted-foreground">
                                            Approved
                                        </dt>
                                        <dd className="mt-0.5 font-semibold whitespace-nowrap tabular-nums">
                                            <CurrencyDisplay
                                                amount={phase.approvedAmount}
                                                currency={phase.currency}
                                            />
                                        </dd>
                                    </div>
                                    <div className="min-w-0">
                                        <dt className="text-xs text-muted-foreground">
                                            Released
                                        </dt>
                                        <dd className="mt-0.5 font-semibold whitespace-nowrap tabular-nums">
                                            <CurrencyDisplay
                                                amount={
                                                    phase.externallyReleasedAmount
                                                }
                                                currency={phase.currency}
                                            />
                                        </dd>
                                    </div>
                                </dl>

                                {phase.notes && (
                                    <p className="text-xs whitespace-pre-line text-muted-foreground">
                                        {phase.notes}
                                    </p>
                                )}

                                {phase.milestoneEvidence &&
                                    phase.milestoneEvidence.length > 0 && (
                                        <div className="space-y-2">
                                            <p className="text-xs font-medium text-muted-foreground">
                                                Milestone evidence
                                            </p>
                                            <EvidenceGallery
                                                items={phase.milestoneEvidence}
                                                compact
                                                dialogTitle="Milestone evidence"
                                            />
                                        </div>
                                    )}

                                {permissions.canManageFinance &&
                                    currentTeamSlug &&
                                    phase.canEditRequest && (
                                        <Button
                                            type="button"
                                            variant="outline"
                                            size="sm"
                                            onClick={() =>
                                                setEditingRecord(phase)
                                            }
                                        >
                                            Edit funding request
                                        </Button>
                                    )}

                                {permissions.canManageFinance &&
                                    currentTeamSlug &&
                                    phase.status === 'requested' &&
                                    phase.investorAgreementId &&
                                    !phase.fundingApprovalExists && (
                                        <SubmitFundingPhaseForm
                                            teamSlug={currentTeamSlug}
                                            phase={phase}
                                        />
                                    )}

                                {permissions.canManageFinance &&
                                    currentTeamSlug &&
                                    phase.status === 'approved' &&
                                    phase.investorAgreementId && (
                                        <ReleaseFundingPhaseForm
                                            teamSlug={currentTeamSlug}
                                            phase={phase}
                                        />
                                    )}
                            </article>
                        ))}
                    </div>
                ) : (
                    <EmptyState
                        title="No funding phases yet"
                        description="Create a funding phase to schedule milestones, request investor approvals, and track releases."
                        icon={Banknote}
                    />
                )}
            </section>

            <SlideOverForm
                open={Boolean(editingRecord && currentTeamSlug)}
                onOpenChange={(open) => {
                    if (!open) {
                        setEditingRecord(null);
                    }
                }}
                title="Edit funding request"
                description={editingRecord?.name}
            >
                {editingRecord && currentTeamSlug && (
                    <EditFundingPhaseForm
                        key={editingRecord.id}
                        teamSlug={currentTeamSlug}
                        phase={editingRecord}
                        onSuccess={() => setEditingRecord(null)}
                    />
                )}
            </SlideOverForm>

            <SlideOverForm
                open={drawerOpen}
                onOpenChange={setDrawerOpen}
                title="Create funding phase"
                description="External tracking only: recorded release and reconciliation support."
                wide
            >
                {currentTeamSlug && (
                    <CreateFundingPhaseForm
                        key={formKey}
                        teamSlug={currentTeamSlug}
                        currency={currency}
                        farms={farms}
                        budgets={budgets}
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
