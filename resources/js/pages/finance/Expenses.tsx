import { Head, Link, router, setLayoutProps, usePage } from '@inertiajs/react';
import {
    AlertTriangle,
    Plus,
    ReceiptText,
    RefreshCw,
    Search,
    Sparkles,
    X,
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
    evidenceVerificationTone,
    expenseStatusTone,
    toFormData,
    visibilityStatusTone,
} from '@/components/finance/statusTone';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Spinner } from '@/components/ui/spinner';
import { formatCurrency } from '@/lib/currency';
import { cn } from '@/lib/utils';
import { routes } from '@/routes';
import type {
    Budget,
    BudgetLine,
    Expense,
    ExpenseCategory,
    FinanceActivity,
    FinanceFarm,
    FinanceInvestorAgreement,
    FinanceOptions,
    FinancePermissions,
    FinanceVariance,
    FinanceVarianceCategory,
    FundingPhase,
} from '@/types';

type Props = {
    permissions: FinancePermissions;
    currency: string;
    farms: FinanceFarm[];
    categories: ExpenseCategory[];
    budgets: Budget[];
    budgetLines: BudgetLine[];
    fundingPhases: FundingPhase[];
    investorAgreements: FinanceInvestorAgreement[];
    activities: FinanceActivity[];
    expenses: Expense[];
    expenseSearch: string;
    variance: FinanceVariance;
    options: Pick<
        FinanceOptions,
        'expenseStatuses' | 'investorVisibilityStatuses'
    >;
};

type FormErrors = Record<string, string>;

function categoryUtilization(category: FinanceVarianceCategory): number {
    if (category.budgetedMinor <= 0) {
        return category.spentMinor > 0 ? 100 : 0;
    }

    return Math.min(
        100,
        Math.round((category.spentMinor / category.budgetedMinor) * 100),
    );
}

function CorrectExpenseForm({
    teamSlug,
    expense,
    onSuccess,
}: {
    teamSlug: string;
    expense: Expense;
    onSuccess: () => void;
}) {
    const [description, setDescription] = useState(expense.description ?? '');
    const [amount, setAmount] = useState(expense.amount);
    const [incurredOn, setIncurredOn] = useState(expense.incurredOn ?? '');
    const [vendor, setVendor] = useState(expense.vendor ?? '');
    const [paymentMethod, setPaymentMethod] = useState(
        expense.paymentMethod ?? '',
    );
    const [notes, setNotes] = useState(expense.notes ?? '');
    const [reason, setReason] = useState('');
    const [errors, setErrors] = useState<FormErrors>({});
    const [processing, setProcessing] = useState(false);

    const handleSubmit = (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();
        router.patch(
            routes.finance.expenses.update(teamSlug, expense.id),
            {
                description,
                amount,
                incurred_on: incurredOn,
                vendor,
                payment_method: paymentMethod,
                notes,
                reason,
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
            aria-label="Correct expense"
            className="grid gap-4"
        >
            <div aria-live="polite" className="grid gap-4">
                <div className="grid gap-2">
                    <Label htmlFor="expense-edit-description">
                        Description
                    </Label>
                    <NativeTextarea
                        id="expense-edit-description"
                        name="description"
                        value={description}
                        onChange={(event) => setDescription(event.target.value)}
                        required
                        maxLength={4000}
                        aria-invalid={Boolean(errors.description)}
                        aria-describedby="expense-edit-description-error"
                        rows={3}
                    />
                    <div id="expense-edit-description-error">
                        <InputError message={errors.description} />
                    </div>
                </div>
                <div className="grid gap-2">
                    <Label htmlFor="expense-edit-amount">
                        Amount ({expense.currency})
                    </Label>
                    <Input
                        id="expense-edit-amount"
                        name="amount"
                        value={amount}
                        onChange={(event) => setAmount(event.target.value)}
                        required
                        inputMode="decimal"
                        aria-invalid={Boolean(errors.amount)}
                        aria-describedby="expense-edit-amount-error"
                        className="min-h-11"
                    />
                    <div id="expense-edit-amount-error">
                        <InputError message={errors.amount} />
                    </div>
                </div>
                <div className="grid gap-2">
                    <Label htmlFor="expense-edit-incurred-on">
                        Expense date
                    </Label>
                    <Input
                        id="expense-edit-incurred-on"
                        name="incurred_on"
                        value={incurredOn}
                        onChange={(event) => setIncurredOn(event.target.value)}
                        required
                        type="date"
                        aria-invalid={Boolean(errors.incurred_on)}
                        aria-describedby="expense-edit-incurred-on-error"
                        className="min-h-11"
                    />
                    <div id="expense-edit-incurred-on-error">
                        <InputError message={errors.incurred_on} />
                    </div>
                </div>
                <div className="grid gap-2">
                    <Label htmlFor="expense-edit-vendor">Vendor</Label>
                    <Input
                        id="expense-edit-vendor"
                        name="vendor"
                        value={vendor}
                        onChange={(event) => setVendor(event.target.value)}
                        maxLength={255}
                        aria-invalid={Boolean(errors.vendor)}
                        aria-describedby="expense-edit-vendor-error"
                        className="min-h-11"
                    />
                    <div id="expense-edit-vendor-error">
                        <InputError message={errors.vendor} />
                    </div>
                </div>
                <div className="grid gap-2">
                    <Label htmlFor="expense-edit-payment-method">
                        Payment method
                    </Label>
                    <Input
                        id="expense-edit-payment-method"
                        name="payment_method"
                        value={paymentMethod}
                        onChange={(event) =>
                            setPaymentMethod(event.target.value)
                        }
                        maxLength={255}
                        aria-invalid={Boolean(errors.payment_method)}
                        aria-describedby="expense-edit-payment-method-error"
                        className="min-h-11"
                    />
                    <div id="expense-edit-payment-method-error">
                        <InputError message={errors.payment_method} />
                    </div>
                </div>
                <div className="grid gap-2">
                    <Label htmlFor="expense-edit-notes">Notes</Label>
                    <NativeTextarea
                        id="expense-edit-notes"
                        name="notes"
                        value={notes}
                        onChange={(event) => setNotes(event.target.value)}
                        maxLength={4000}
                        aria-invalid={Boolean(errors.notes)}
                        aria-describedby="expense-edit-notes-error"
                        rows={3}
                    />
                    <div id="expense-edit-notes-error">
                        <InputError message={errors.notes} />
                    </div>
                </div>
                <div className="grid gap-2">
                    <Label htmlFor="expense-edit-reason">
                        Reason for correction
                    </Label>
                    <NativeTextarea
                        id="expense-edit-reason"
                        name="reason"
                        value={reason}
                        onChange={(event) => setReason(event.target.value)}
                        required
                        maxLength={2000}
                        aria-invalid={Boolean(errors.reason)}
                        aria-describedby="expense-edit-reason-error"
                        rows={3}
                    />
                    <div id="expense-edit-reason-error">
                        <InputError message={errors.reason} />
                    </div>
                </div>
            </div>
            <Button type="submit" className="min-h-11" disabled={processing}>
                {processing && <Spinner />}
                Save correction
            </Button>
        </form>
    );
}

function RecordExpenseForm({
    teamSlug,
    currency,
    farms,
    categories,
    budgets,
    budgetLines,
    fundingPhases,
    investorAgreements,
    activities,
    options,
    onSuccess,
}: {
    teamSlug: string;
    currency: string;
    farms: FinanceFarm[];
    categories: ExpenseCategory[];
    budgets: Budget[];
    budgetLines: BudgetLine[];
    fundingPhases: FundingPhase[];
    investorAgreements: FinanceInvestorAgreement[];
    activities: FinanceActivity[];
    options: Props['options'];
    onSuccess: () => void;
}) {
    const [farmId, setFarmId] = useState(
        farms[0]?.id ? String(farms[0].id) : '',
    );
    const [cycleId, setCycleId] = useState('');
    const [categoryId, setCategoryId] = useState(
        categories[0]?.id ? String(categories[0].id) : '',
    );
    const [status, setStatus] = useState('approved');
    const [budgetId, setBudgetId] = useState('');
    const [budgetLineId, setBudgetLineId] = useState('');
    const [fundingPhaseId, setFundingPhaseId] = useState('');
    const [investorAgreementId, setInvestorAgreementId] = useState('');
    const [visibilityStatus, setVisibilityStatus] = useState('private');
    const [activityId, setActivityId] = useState('');
    const [incurredOn, setIncurredOn] = useState('');
    const [amount, setAmount] = useState('');
    const [vendor, setVendor] = useState('');
    const [paymentMethod, setPaymentMethod] = useState('');
    const [description, setDescription] = useState('');
    const [notes, setNotes] = useState('');
    const [receiptCaption, setReceiptCaption] = useState('');
    const [receipts, setReceipts] = useState<File[]>([]);
    const [errors, setErrors] = useState<FormErrors>({});
    const [processing, setProcessing] = useState(false);
    const [uploadPct, setUploadPct] = useState<number | null>(null);

    const selectedFarm = farms.find((farm) => String(farm.id) === farmId);
    const farmBudgets = budgets.filter(
        (budget) => String(budget.farmId) === farmId,
    );
    const selectedBudgetLines = budgetLines.filter(
        (line) => !budgetId || String(line.budgetId) === budgetId,
    );
    const farmFundingPhases = fundingPhases.filter(
        (phase) => String(phase.farmId) === farmId,
    );
    const farmInvestorAgreements = investorAgreements.filter(
        (agreement) =>
            String(agreement.farmId) === farmId &&
            (!cycleId ||
                agreement.productionCycleId === null ||
                String(agreement.productionCycleId) === cycleId),
    );
    const farmActivities = activities.filter(
        (activity) => String(activity.farmId) === farmId,
    );

    const handleSubmit = (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();
        const formData = toFormData({
            farm_id: farmId,
            production_cycle_id: cycleId,
            expense_category_id: categoryId,
            status,
            budget_id: budgetId,
            budget_line_id: budgetLineId,
            funding_phase_id: fundingPhaseId,
            investor_agreement_id: investorAgreementId,
            investor_visibility_status: visibilityStatus,
            farm_activity_id: activityId,
            incurred_on: incurredOn,
            amount,
            vendor,
            payment_method: paymentMethod,
            description,
            notes,
            receipt_caption: receiptCaption,
        });
        appendFormFiles(formData, 'receipts', receipts, true);

        router.post(routes.finance.expenses.store(teamSlug), formData, {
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

    if (farms.length === 0 || categories.length === 0) {
        return (
            <p className="text-sm text-muted-foreground">
                Create a farm and default category before recording expenses.
            </p>
        );
    }

    const receiptError =
        errors.receipts ??
        errors['receipts.0'] ??
        Object.entries(errors).find(([key]) =>
            key.startsWith('receipts.'),
        )?.[1];

    return (
        <form onSubmit={handleSubmit} className="grid gap-4 sm:grid-cols-2">
            <div className="grid gap-1.5">
                <Label htmlFor="expense-farm">Farm</Label>
                <NativeSelect
                    id="expense-farm"
                    name="farm_id"
                    value={farmId}
                    onChange={(event) => {
                        setFarmId(event.target.value);
                        setCycleId('');
                        setBudgetId('');
                        setBudgetLineId('');
                        setFundingPhaseId('');
                        setInvestorAgreementId('');
                        setActivityId('');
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
                <Label htmlFor="expense-cycle">Cycle</Label>
                <NativeSelect
                    id="expense-cycle"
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
                <Label htmlFor="expense-category">Category</Label>
                <NativeSelect
                    id="expense-category"
                    name="expense_category_id"
                    value={categoryId}
                    onChange={(event) => setCategoryId(event.target.value)}
                    required
                >
                    {categories.map((category) => (
                        <option key={category.id} value={String(category.id)}>
                            {category.name}
                        </option>
                    ))}
                </NativeSelect>
                <InputError message={errors.expense_category_id} />
            </div>
            <div className="grid gap-1.5">
                <Label htmlFor="expense-status">Status</Label>
                <NativeSelect
                    id="expense-status"
                    name="status"
                    value={status}
                    onChange={(event) => setStatus(event.target.value)}
                >
                    {options.expenseStatuses.map((option) => (
                        <option key={option.value} value={option.value}>
                            {option.label}
                        </option>
                    ))}
                </NativeSelect>
                <InputError message={errors.status} />
            </div>
            <div className="grid gap-1.5">
                <Label htmlFor="expense-budget">Budget</Label>
                <NativeSelect
                    id="expense-budget"
                    name="budget_id"
                    value={budgetId}
                    onChange={(event) => {
                        setBudgetId(event.target.value);
                        setBudgetLineId('');
                    }}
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
                <Label htmlFor="expense-budget-line">Budget line</Label>
                <NativeSelect
                    id="expense-budget-line"
                    name="budget_line_id"
                    value={budgetLineId}
                    onChange={(event) => setBudgetLineId(event.target.value)}
                >
                    <option value="">No line</option>
                    {selectedBudgetLines.map((line) => (
                        <option key={line.id} value={String(line.id)}>
                            {line.description}
                        </option>
                    ))}
                </NativeSelect>
                <InputError message={errors.budget_line_id} />
            </div>
            <div className="grid gap-1.5">
                <Label htmlFor="expense-phase">Funding phase</Label>
                <NativeSelect
                    id="expense-phase"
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
                <Label htmlFor="expense-investor-agreement">
                    Investor agreement
                </Label>
                <NativeSelect
                    id="expense-investor-agreement"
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
                <Label htmlFor="expense-investor-visibility">
                    Investor visibility
                </Label>
                <NativeSelect
                    id="expense-investor-visibility"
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
                <Label htmlFor="expense-activity">Activity</Label>
                <NativeSelect
                    id="expense-activity"
                    name="farm_activity_id"
                    value={activityId}
                    onChange={(event) => setActivityId(event.target.value)}
                >
                    <option value="">No activity</option>
                    {farmActivities.map((activity) => (
                        <option key={activity.id} value={String(activity.id)}>
                            {activity.activityDate} / {activity.activityType}
                        </option>
                    ))}
                </NativeSelect>
                <InputError message={errors.farm_activity_id} />
            </div>
            <div className="grid gap-1.5">
                <Label htmlFor="expense-date">Date</Label>
                <Input
                    id="expense-date"
                    name="incurred_on"
                    type="date"
                    value={incurredOn}
                    onChange={(event) => setIncurredOn(event.target.value)}
                    required
                />
                <InputError message={errors.incurred_on} />
            </div>
            <div className="grid gap-1.5">
                <Label htmlFor="expense-amount">Amount ({currency})</Label>
                <Input
                    id="expense-amount"
                    name="amount"
                    value={amount}
                    onChange={(event) => setAmount(event.target.value)}
                    inputMode="decimal"
                    required
                />
                <InputError message={errors.amount} />
            </div>
            <div className="grid gap-1.5">
                <Label htmlFor="expense-vendor">Vendor</Label>
                <Input
                    id="expense-vendor"
                    name="vendor"
                    value={vendor}
                    onChange={(event) => setVendor(event.target.value)}
                />
                <InputError message={errors.vendor} />
            </div>
            <div className="grid gap-1.5">
                <Label htmlFor="expense-payment-method">Payment method</Label>
                <Input
                    id="expense-payment-method"
                    name="payment_method"
                    value={paymentMethod}
                    onChange={(event) => setPaymentMethod(event.target.value)}
                />
                <InputError message={errors.payment_method} />
            </div>
            <div className="grid gap-1.5 sm:col-span-2">
                <Label htmlFor="expense-description">Description</Label>
                <Input
                    id="expense-description"
                    name="description"
                    value={description}
                    onChange={(event) => setDescription(event.target.value)}
                    required
                />
                <InputError message={errors.description} />
            </div>
            <div className="grid gap-1.5 sm:col-span-2">
                <Label htmlFor="expense-notes">Notes</Label>
                <NativeTextarea
                    id="expense-notes"
                    name="notes"
                    value={notes}
                    onChange={(event) => setNotes(event.target.value)}
                    rows={2}
                />
                <InputError message={errors.notes} />
            </div>
            <div className="grid gap-1.5 sm:col-span-2">
                <Label htmlFor="receipt-caption">Receipt caption</Label>
                <Input
                    id="receipt-caption"
                    name="receipt_caption"
                    value={receiptCaption}
                    onChange={(event) => setReceiptCaption(event.target.value)}
                />
                <InputError message={errors.receipt_caption} />
            </div>
            <div className="grid gap-1.5 sm:col-span-2">
                <Label>Receipts</Label>
                <EvidenceUploader
                    files={receipts}
                    onChange={setReceipts}
                    accept="image/*,application/pdf,.doc,.docx"
                    multiple
                    maxFiles={5}
                    label="Upload receipts"
                    hint="JPG, PNG, WEBP, PDF, DOC, or DOCX"
                    name="receipts[]"
                    error={receiptError}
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
                    Record expense
                </Button>
            </div>
        </form>
    );
}

export default function FinanceExpenses({
    permissions,
    currency,
    farms,
    categories,
    budgets,
    budgetLines,
    fundingPhases,
    investorAgreements,
    activities,
    expenses,
    expenseSearch,
    variance,
    options,
}: Props) {
    const { props: shared } = usePage();
    const currentTeamSlug = shared.currentTeam?.slug ?? '';
    const [drawerOpen, setDrawerOpen] = useState(false);
    const [formKey, setFormKey] = useState(0);
    const [editingRecord, setEditingRecord] = useState<Expense | null>(null);
    const [searchQuery, setSearchQuery] = useState(expenseSearch);
    const [farmFilter, setFarmFilter] = useState('all');
    const [categoryFilter, setCategoryFilter] = useState('all');
    const [statusFilter, setStatusFilter] = useState('all');
    const [busyActionKey, setBusyActionKey] = useState<string | null>(null);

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
                    title: 'Expenses',
                    href: routes.finance.expenses.index(currentTeamSlug),
                },
            ],
        });
    }, [currentTeamSlug]);

    const filteredExpenses = useMemo(
        () =>
            expenses.filter(
                (expense) =>
                    (farmFilter === 'all' ||
                        String(expense.farmId) === farmFilter) &&
                    (categoryFilter === 'all' ||
                        String(expense.expenseCategoryId) === categoryFilter) &&
                    (statusFilter === 'all' || expense.status === statusFilter),
            ),
        [expenses, farmFilter, categoryFilter, statusFilter],
    );

    const handleSearch = (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();

        if (!currentTeamSlug) {
            return;
        }

        const trimmed = searchQuery.trim();
        router.get(
            routes.finance.expenses.index(
                currentTeamSlug,
                trimmed ? { search: trimmed } : undefined,
            ),
            {},
            { preserveState: true, preserveScroll: true },
        );
    };

    const handleApplySuggestedCategory = (
        expenseId: number,
        categoryId: number,
    ) => {
        if (!currentTeamSlug) {
            return;
        }

        const key = `cat-${expenseId}-${categoryId}`;
        router.patch(
            routes.finance.expenses.applySuggestedCategory(
                currentTeamSlug,
                expenseId,
            ),
            { expense_category_id: categoryId },
            {
                preserveScroll: true,
                onStart: () => setBusyActionKey(key),
                onFinish: () => setBusyActionKey(null),
            },
        );
    };

    const handleReverify = (mediaId: number) => {
        if (!currentTeamSlug) {
            return;
        }

        const key = `verify-${mediaId}`;
        router.post(
            routes.finance.evidence.reverify(currentTeamSlug, mediaId),
            {},
            {
                preserveScroll: true,
                onStart: () => setBusyActionKey(key),
                onFinish: () => setBusyActionKey(null),
            },
        );
    };

    const remainingIsOver = variance.varianceMinor < 0;

    return (
        <div className="flex flex-1 flex-col gap-6 p-4 md:p-6">
            <Head title="Finance / Expenses" />

            <PageHero
                eyebrow="Farm Accounting"
                title="Expenses"
                description="Official finance spending, receipts, category variance, and activity links."
                actions={
                    permissions.canManageFinance &&
                    currentTeamSlug &&
                    farms.length > 0 &&
                    categories.length > 0 ? (
                        <Button
                            type="button"
                            className="bg-white text-[#1b4d3e] hover:bg-emerald-50"
                            onClick={() => {
                                setFormKey((prev) => prev + 1);
                                setDrawerOpen(true);
                            }}
                        >
                            <Plus className="size-4" />
                            Record expense
                        </Button>
                    ) : undefined
                }
                metrics={
                    <>
                        <div className="px-4 py-3 sm:px-6">
                            <p className="text-xs text-emerald-100/75">
                                {expenseSearch
                                    ? 'Search results'
                                    : 'Recent expenses'}
                            </p>
                            <p className="mt-0.5 text-lg font-semibold tabular-nums">
                                {expenses.length}
                            </p>
                        </div>
                        <div className="border-s border-white/15 px-4 py-3 sm:px-6">
                            <p className="text-xs text-emerald-100/75">
                                Total spent
                            </p>
                            <p className="mt-0.5 text-base font-semibold whitespace-nowrap tabular-nums sm:text-lg">
                                {formatCurrency(variance.spent, currency)}
                            </p>
                        </div>
                        <div className="col-span-2 border-t border-white/15 px-4 py-3 sm:col-span-2 sm:border-s sm:border-t-0 sm:px-6">
                            <p className="text-xs text-emerald-100/75">
                                {remainingIsOver
                                    ? 'Over budget'
                                    : 'Remaining budget'}
                            </p>
                            <p
                                className={cn(
                                    'mt-0.5 text-base font-semibold whitespace-nowrap tabular-nums sm:text-lg',
                                    remainingIsOver && 'text-rose-200',
                                )}
                            >
                                {formatCurrency(variance.variance, currency)}
                            </p>
                        </div>
                    </>
                }
            />

            {currentTeamSlug && (
                <search>
                    <form
                        onSubmit={handleSearch}
                        aria-label="Find an expense"
                        className="flex flex-wrap items-end gap-2"
                    >
                        <div className="grid min-w-52 flex-1 gap-1.5 sm:max-w-sm">
                            <Label htmlFor="expense-search">
                                Find an expense
                            </Label>
                            <Input
                                id="expense-search"
                                name="search"
                                type="search"
                                value={searchQuery}
                                onChange={(event) =>
                                    setSearchQuery(event.target.value)
                                }
                                placeholder="Description or expense ID"
                                maxLength={200}
                                className="min-h-10"
                            />
                        </div>
                        <Button
                            type="submit"
                            variant="outline"
                            className="min-h-10"
                        >
                            <Search className="size-4" />
                            Search
                        </Button>
                        {expenseSearch && (
                            <Button
                                variant="ghost"
                                className="min-h-10"
                                asChild
                            >
                                <Link
                                    href={routes.finance.expenses.index(
                                        currentTeamSlug,
                                    )}
                                    onClick={() => setSearchQuery('')}
                                >
                                    <X className="size-4" />
                                    Clear search
                                </Link>
                            </Button>
                        )}
                    </form>
                </search>
            )}

            <div className="flex flex-wrap items-center gap-2">
                <NativeSelect
                    value={farmFilter}
                    onChange={(event) => setFarmFilter(event.target.value)}
                    aria-label="Filter expenses by farm"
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
                    value={categoryFilter}
                    onChange={(event) => setCategoryFilter(event.target.value)}
                    aria-label="Filter expenses by category"
                    className="w-auto min-w-40 bg-card"
                >
                    <option value="all">All categories</option>
                    {categories.map((category) => (
                        <option key={category.id} value={String(category.id)}>
                            {category.name}
                        </option>
                    ))}
                </NativeSelect>
                <NativeSelect
                    value={statusFilter}
                    onChange={(event) => setStatusFilter(event.target.value)}
                    aria-label="Filter expenses by status"
                    className="w-auto min-w-36 bg-card"
                >
                    <option value="all">All statuses</option>
                    {options.expenseStatuses.map((option) => (
                        <option key={option.value} value={option.value}>
                            {option.label}
                        </option>
                    ))}
                </NativeSelect>
            </div>

            <section className="grid gap-6 xl:grid-cols-[minmax(0,1fr)_minmax(300px,380px)]">
                <div className="space-y-4">
                    <div className="flex items-center gap-2">
                        <ReceiptText className="size-4 text-primary" />
                        <Heading
                            variant="small"
                            title="Expense register"
                            description="Recorded expenses and receipt evidence"
                        />
                    </div>

                    {filteredExpenses.length > 0 ? (
                        <div className="space-y-3">
                            {filteredExpenses.map((expense) => (
                                <article
                                    key={expense.id}
                                    className="space-y-3 rounded-2xl border bg-card p-4 text-sm shadow-xs"
                                >
                                    <div className="flex flex-wrap items-start justify-between gap-3">
                                        <div className="min-w-0">
                                            <p className="font-semibold">
                                                {expense.expenseCategoryName}
                                            </p>
                                            <p className="text-xs text-muted-foreground">
                                                {expense.farmName}
                                                {expense.productionCycleName && (
                                                    <>
                                                        {' · '}
                                                        {
                                                            expense.productionCycleName
                                                        }
                                                    </>
                                                )}
                                                {expense.incurredOn && (
                                                    <>
                                                        {' · '}
                                                        <DateDisplay
                                                            value={
                                                                expense.incurredOn
                                                            }
                                                            className="whitespace-nowrap"
                                                        />
                                                    </>
                                                )}
                                                {expense.vendor && (
                                                    <> · {expense.vendor}</>
                                                )}
                                            </p>
                                        </div>
                                        <CurrencyDisplay
                                            amount={expense.amount}
                                            currency={expense.currency}
                                            className="rounded-full bg-secondary px-2.5 py-0.5 text-xs font-semibold text-secondary-foreground"
                                        />
                                    </div>

                                    <div className="flex flex-wrap gap-1.5">
                                        {expense.investorAgreementTitle && (
                                            <Badge>
                                                {expense.investorAgreementTitle}
                                            </Badge>
                                        )}
                                        <StatusBadge
                                            label={
                                                expense.investorVisibilityStatusLabel
                                            }
                                            tone={visibilityStatusTone(
                                                expense.investorVisibilityStatus,
                                            )}
                                        />
                                        <StatusBadge
                                            label={expense.statusLabel}
                                            tone={expenseStatusTone(
                                                expense.status,
                                            )}
                                        />
                                        {expense.budgetName && (
                                            <Badge variant="outline">
                                                {expense.budgetName}
                                            </Badge>
                                        )}
                                        {expense.fundingPhaseName && (
                                            <Badge variant="outline">
                                                {expense.fundingPhaseName}
                                            </Badge>
                                        )}
                                    </div>

                                    {expense.description && (
                                        <p>{expense.description}</p>
                                    )}

                                    {expense.notes && (
                                        <p className="text-xs text-muted-foreground">
                                            {expense.notes}
                                        </p>
                                    )}

                                    {expense.receipts &&
                                        expense.receipts.length > 0 && (
                                            <EvidenceGallery
                                                items={expense.receipts}
                                                compact
                                                dialogTitle="Expense receipts"
                                            />
                                        )}

                                    {expense.receipts?.some(
                                        (file) => file.aiVerification,
                                    ) && (
                                        <div className="space-y-2 rounded-xl border bg-muted/20 p-3">
                                            <p className="flex items-center gap-1.5 text-xs font-medium text-muted-foreground">
                                                <Sparkles className="size-3.5 text-primary" />
                                                AI receipt verification
                                            </p>
                                            <div className="space-y-2">
                                                {expense.receipts.map(
                                                    (file) => {
                                                        const verification =
                                                            file.aiVerification;

                                                        if (!verification) {
                                                            return null;
                                                        }

                                                        const applyKey = `cat-${expense.id}-${verification.suggested_category_id ?? 0}`;
                                                        const verifyKey = `verify-${file.id}`;

                                                        return (
                                                            <div
                                                                key={`verify-${file.id}`}
                                                                className="flex flex-wrap items-center gap-1.5"
                                                            >
                                                                <StatusBadge
                                                                    label={`${file.fileName}: ${verification.audit_readiness_label}${verification.audit_readiness_score !== null ? ` (${Math.round(verification.audit_readiness_score)}%)` : ''}${verification.category_mismatch && verification.suggested_category_name ? ` · Suggested: ${verification.suggested_category_name}` : ''}`}
                                                                    tone={evidenceVerificationTone(
                                                                        verification.status,
                                                                    )}
                                                                />
                                                                {permissions.canManageFinance &&
                                                                    currentTeamSlug &&
                                                                    verification.category_mismatch &&
                                                                    verification.suggested_category_id && (
                                                                        <Button
                                                                            type="button"
                                                                            size="sm"
                                                                            variant="secondary"
                                                                            className="h-6 px-2 text-xs"
                                                                            disabled={
                                                                                busyActionKey ===
                                                                                applyKey
                                                                            }
                                                                            onClick={() =>
                                                                                handleApplySuggestedCategory(
                                                                                    expense.id,
                                                                                    verification.suggested_category_id as number,
                                                                                )
                                                                            }
                                                                        >
                                                                            Apply
                                                                            category
                                                                        </Button>
                                                                    )}
                                                                {permissions.canManageFinance &&
                                                                    currentTeamSlug &&
                                                                    verification.status !==
                                                                        'verified' && (
                                                                        <Button
                                                                            type="button"
                                                                            size="sm"
                                                                            variant="outline"
                                                                            className="h-6 px-2 text-xs"
                                                                            disabled={
                                                                                busyActionKey ===
                                                                                verifyKey
                                                                            }
                                                                            onClick={() =>
                                                                                handleReverify(
                                                                                    file.id,
                                                                                )
                                                                            }
                                                                        >
                                                                            <RefreshCw className="size-3" />
                                                                            Re-verify
                                                                        </Button>
                                                                    )}
                                                            </div>
                                                        );
                                                    },
                                                )}
                                            </div>
                                        </div>
                                    )}

                                    {permissions.canManageFinance &&
                                        currentTeamSlug &&
                                        expense.canCorrect && (
                                            <Button
                                                type="button"
                                                variant="outline"
                                                size="sm"
                                                onClick={() =>
                                                    setEditingRecord(expense)
                                                }
                                            >
                                                Correct expense
                                            </Button>
                                        )}
                                </article>
                            ))}
                        </div>
                    ) : (
                        <EmptyState
                            title="No matching expenses"
                            description="Try another search or adjust the filters."
                            icon={ReceiptText}
                        />
                    )}
                </div>

                <aside className="h-fit space-y-4 rounded-2xl border bg-card p-5 shadow-xs">
                    <Heading
                        variant="small"
                        title="Category variance"
                        description="Budgeted vs. spent per category"
                    />
                    {variance.byCategory.length > 0 ? (
                        <div className="space-y-3">
                            {variance.byCategory.map((category) => {
                                const isOver = category.varianceMinor < 0;

                                return (
                                    <div
                                        key={category.categoryId}
                                        className={cn(
                                            'space-y-2 rounded-xl border p-3 text-sm',
                                            isOver &&
                                                'border-rose-300/70 bg-rose-50/40 dark:border-rose-900/60 dark:bg-rose-950/20',
                                        )}
                                    >
                                        <div className="flex items-start justify-between gap-2">
                                            <p className="flex items-center gap-1.5 font-medium">
                                                {isOver && (
                                                    <AlertTriangle className="size-3.5 shrink-0 text-rose-600 dark:text-rose-400" />
                                                )}
                                                {category.categoryName}
                                            </p>
                                            <span
                                                className={cn(
                                                    'text-xs font-medium whitespace-nowrap tabular-nums',
                                                    isOver
                                                        ? 'text-rose-700 dark:text-rose-300'
                                                        : 'text-muted-foreground',
                                                )}
                                            >
                                                <CurrencyDisplay
                                                    amount={category.variance}
                                                    currency={currency}
                                                />{' '}
                                                {isOver
                                                    ? 'over budget'
                                                    : 'left'}
                                            </span>
                                        </div>
                                        <div className="h-1.5 w-full overflow-hidden rounded-full bg-muted">
                                            <div
                                                className={cn(
                                                    'h-full rounded-full transition-all',
                                                    isOver
                                                        ? 'bg-rose-500'
                                                        : 'bg-primary',
                                                )}
                                                style={{
                                                    width: `${categoryUtilization(category)}%`,
                                                }}
                                            />
                                        </div>
                                        <p className="text-xs text-muted-foreground tabular-nums">
                                            <CurrencyDisplay
                                                amount={category.spent}
                                                currency={currency}
                                            />{' '}
                                            spent of{' '}
                                            <CurrencyDisplay
                                                amount={category.budgeted}
                                                currency={currency}
                                            />
                                        </p>
                                    </div>
                                );
                            })}
                        </div>
                    ) : (
                        <p className="text-sm text-muted-foreground">
                            No categories configured yet.
                        </p>
                    )}
                </aside>
            </section>

            <SlideOverForm
                open={Boolean(editingRecord && currentTeamSlug)}
                onOpenChange={(open) => {
                    if (!open) {
                        setEditingRecord(null);
                    }
                }}
                title="Correct expense"
                description={editingRecord?.description}
            >
                {editingRecord && currentTeamSlug && (
                    <CorrectExpenseForm
                        key={editingRecord.id}
                        teamSlug={currentTeamSlug}
                        expense={editingRecord}
                        onSuccess={() => setEditingRecord(null)}
                    />
                )}
            </SlideOverForm>

            <SlideOverForm
                open={drawerOpen}
                onOpenChange={setDrawerOpen}
                title="Record expense"
                description="Official finance totals come from expenses, not diary cost notes."
                wide
            >
                {currentTeamSlug && (
                    <RecordExpenseForm
                        key={formKey}
                        teamSlug={currentTeamSlug}
                        currency={currency}
                        farms={farms}
                        categories={categories}
                        budgets={budgets}
                        budgetLines={budgetLines}
                        fundingPhases={fundingPhases}
                        investorAgreements={investorAgreements}
                        activities={activities}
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
