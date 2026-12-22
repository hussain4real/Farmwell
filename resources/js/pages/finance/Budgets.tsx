import { Head, Link, router, setLayoutProps, usePage } from '@inertiajs/react';
import {
    ChartNoAxesCombined,
    Download,
    ListPlus,
    Pencil,
    Plus,
} from 'lucide-react';
import type { FormEvent } from 'react';
import { useEffect, useMemo, useState } from 'react';
import {
    CurrencyDisplay,
    DateDisplay,
    EmptyState,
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
    budgetStatusTone,
    formatMinorCurrency,
    toFormData,
} from '@/components/finance/statusTone';
import { Button } from '@/components/ui/button';
import { Checkbox } from '@/components/ui/checkbox';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Skeleton } from '@/components/ui/skeleton';
import { Spinner } from '@/components/ui/spinner';
import { routes } from '@/routes';
import type {
    Budget,
    BudgetLine,
    ExpenseCategory,
    FinanceFarm,
    FinanceOptions,
    FinancePermissions,
} from '@/types';

type Props = {
    permissions: FinancePermissions;
    currency: string;
    farmFilters: Pick<FinanceFarm, 'id' | 'name'>[];
    farms?: FinanceFarm[];
    categories?: ExpenseCategory[];
    budgets: Budget[];
    options: Pick<FinanceOptions, 'budgetStatuses'>;
};

type FormErrors = Record<string, string>;

function plannedMinor(budget: Budget): number {
    return (
        budget.lines?.reduce((sum, line) => sum + line.plannedAmountMinor, 0) ??
        0
    );
}

function DeferredFormSkeleton() {
    return (
        <div role="status" aria-label="Loading form" className="space-y-4">
            <Skeleton className="h-9 w-full" />
            <Skeleton className="h-9 w-full" />
            <Skeleton className="h-24 w-full" />
            <p className="text-xs text-muted-foreground">
                Loading budget form options…
            </p>
        </div>
    );
}

function BudgetForm({
    teamSlug,
    currency,
    farms,
    categories,
    budgetStatuses,
    editingBudget,
    defaultFarmId,
    onSuccess,
}: {
    teamSlug: string;
    currency: string;
    farms: FinanceFarm[];
    categories: ExpenseCategory[];
    budgetStatuses: FinanceOptions['budgetStatuses'];
    editingBudget: Budget | null;
    defaultFarmId: string;
    onSuccess: () => void;
}) {
    const [farmId, setFarmId] = useState(defaultFarmId);
    const [cycleId, setCycleId] = useState('');
    const [name, setName] = useState(editingBudget?.name ?? '');
    const [status, setStatus] = useState(editingBudget?.status ?? 'draft');
    const [periodStartOn, setPeriodStartOn] = useState(
        editingBudget?.periodStartOn ?? '',
    );
    const [periodEndOn, setPeriodEndOn] = useState(
        editingBudget?.periodEndOn ?? '',
    );
    const [notes, setNotes] = useState(editingBudget?.notes ?? '');
    const [includeFirstLine, setIncludeFirstLine] = useState(false);
    const [lineCategoryId, setLineCategoryId] = useState('');
    const [lineAmount, setLineAmount] = useState('');
    const [lineDescription, setLineDescription] = useState('');
    const [errors, setErrors] = useState<FormErrors>({});
    const [processing, setProcessing] = useState(false);

    const selectedFarm = farms.find((farm) => String(farm.id) === farmId);

    const handleSubmit = (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();

        if (editingBudget) {
            router.patch(
                routes.finance.budgets.update(teamSlug, editingBudget.id),
                {
                    name,
                    status,
                    period_start_on: periodStartOn,
                    period_end_on: periodEndOn,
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

            return;
        }

        const payload = toFormData({
            farm_id: farmId,
            production_cycle_id: cycleId,
            name,
            status,
            period_start_on: periodStartOn,
            period_end_on: periodEndOn,
            notes,
        });

        if (includeFirstLine) {
            payload.append('lines[0][expense_category_id]', lineCategoryId);
            payload.append('lines[0][planned_amount]', lineAmount);
            payload.append('lines[0][description]', lineDescription);
        }

        router.post(routes.finance.budgets.store(teamSlug), payload, {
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

    if (!editingBudget && farms.length === 0) {
        return (
            <p className="text-sm text-muted-foreground">
                Create a farm before adding budgets.
            </p>
        );
    }

    return (
        <form onSubmit={handleSubmit} className="grid gap-4 sm:grid-cols-2">
            {!editingBudget && (
                <>
                    <div className="grid gap-1.5">
                        <Label htmlFor="budget-farm">Farm</Label>
                        <NativeSelect
                            id="budget-farm"
                            name="farm_id"
                            value={farmId}
                            onChange={(event) => {
                                setFarmId(event.target.value);
                                setCycleId('');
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
                        <Label htmlFor="budget-cycle">Production cycle</Label>
                        <NativeSelect
                            id="budget-cycle"
                            name="production_cycle_id"
                            value={cycleId}
                            onChange={(event) => setCycleId(event.target.value)}
                        >
                            <option value="">Farm-level</option>
                            {(selectedFarm?.productionCycles ?? []).map(
                                (cycle) => (
                                    <option
                                        key={cycle.id}
                                        value={String(cycle.id)}
                                    >
                                        {cycle.name}
                                    </option>
                                ),
                            )}
                        </NativeSelect>
                        <InputError message={errors.production_cycle_id} />
                    </div>
                </>
            )}

            <div className="grid gap-1.5">
                <Label htmlFor="budget-name">Name</Label>
                <Input
                    id="budget-name"
                    name="name"
                    value={name}
                    onChange={(event) => setName(event.target.value)}
                    maxLength={255}
                    required
                />
                <InputError message={errors.name} />
            </div>

            <div className="grid gap-1.5">
                <Label htmlFor="budget-status">Status</Label>
                <NativeSelect
                    id="budget-status"
                    name="status"
                    value={status}
                    onChange={(event) => setStatus(event.target.value)}
                >
                    {budgetStatuses.map((option) => (
                        <option key={option.value} value={option.value}>
                            {option.label}
                        </option>
                    ))}
                </NativeSelect>
                <InputError message={errors.status} />
            </div>

            <div className="grid gap-1.5">
                <Label htmlFor="budget-start">Start date</Label>
                <Input
                    id="budget-start"
                    name="period_start_on"
                    type="date"
                    value={periodStartOn}
                    onChange={(event) => setPeriodStartOn(event.target.value)}
                />
                <InputError message={errors.period_start_on} />
            </div>

            <div className="grid gap-1.5">
                <Label htmlFor="budget-end">End date</Label>
                <Input
                    id="budget-end"
                    name="period_end_on"
                    type="date"
                    value={periodEndOn}
                    onChange={(event) => setPeriodEndOn(event.target.value)}
                />
                <InputError message={errors.period_end_on} />
            </div>

            <div className="grid gap-1.5 sm:col-span-2">
                <Label htmlFor="budget-notes">Notes</Label>
                <NativeTextarea
                    id="budget-notes"
                    name="notes"
                    rows={3}
                    maxLength={4000}
                    value={notes}
                    onChange={(event) => setNotes(event.target.value)}
                />
                <InputError message={errors.notes} />
            </div>

            {!editingBudget && (
                <>
                    <div className="flex min-h-9 items-center gap-2 sm:col-span-2">
                        <Checkbox
                            id="budget-include-first-line"
                            checked={includeFirstLine}
                            onCheckedChange={(checked) =>
                                setIncludeFirstLine(checked === true)
                            }
                        />
                        <Label
                            htmlFor="budget-include-first-line"
                            className="cursor-pointer"
                        >
                            Add a first budget line
                        </Label>
                    </div>

                    {includeFirstLine && (
                        <>
                            <div className="grid gap-1.5">
                                <Label htmlFor="budget-line-category">
                                    First category
                                </Label>
                                <NativeSelect
                                    id="budget-line-category"
                                    value={lineCategoryId}
                                    onChange={(event) =>
                                        setLineCategoryId(event.target.value)
                                    }
                                >
                                    <option value="">Uncategorized</option>
                                    {categories.map((category) => (
                                        <option
                                            key={category.id}
                                            value={String(category.id)}
                                        >
                                            {category.name}
                                        </option>
                                    ))}
                                </NativeSelect>
                                <InputError
                                    message={
                                        errors['lines.0.expense_category_id']
                                    }
                                />
                            </div>
                            <div className="grid gap-1.5">
                                <Label htmlFor="budget-line-amount">
                                    Planned amount ({currency})
                                </Label>
                                <Input
                                    id="budget-line-amount"
                                    value={lineAmount}
                                    onChange={(event) =>
                                        setLineAmount(event.target.value)
                                    }
                                    inputMode="decimal"
                                    required
                                />
                                <InputError
                                    message={errors['lines.0.planned_amount']}
                                />
                            </div>
                            <div className="grid gap-1.5 sm:col-span-2">
                                <Label htmlFor="budget-line-description">
                                    Line description
                                </Label>
                                <Input
                                    id="budget-line-description"
                                    value={lineDescription}
                                    onChange={(event) =>
                                        setLineDescription(event.target.value)
                                    }
                                    maxLength={255}
                                    required
                                />
                                <InputError
                                    message={errors['lines.0.description']}
                                />
                            </div>
                        </>
                    )}
                </>
            )}

            <div className="sm:col-span-2">
                <Button
                    type="submit"
                    disabled={processing}
                    className="w-full sm:w-auto"
                >
                    {processing && <Spinner />}
                    {editingBudget ? 'Save budget' : 'Create budget'}
                </Button>
            </div>
        </form>
    );
}

function BudgetLineForm({
    teamSlug,
    budgets,
    categories,
    initialBudgetId,
    editingLine,
    onSuccess,
}: {
    teamSlug: string;
    budgets: Budget[];
    categories: ExpenseCategory[];
    initialBudgetId: string;
    editingLine: BudgetLine | null;
    onSuccess: () => void;
}) {
    const [budgetId, setBudgetId] = useState(initialBudgetId);
    const [categoryId, setCategoryId] = useState(
        editingLine?.expenseCategoryId
            ? String(editingLine.expenseCategoryId)
            : '',
    );
    const [plannedAmount, setPlannedAmount] = useState(
        editingLine?.plannedAmount ?? '',
    );
    const [description, setDescription] = useState(
        editingLine?.description ?? '',
    );
    const [errors, setErrors] = useState<FormErrors>({});
    const [processing, setProcessing] = useState(false);

    const selectedBudget = budgets.find(
        (budget) => String(budget.id) === budgetId,
    );

    const savedInactiveCategory =
        editingLine?.expenseCategoryId &&
        editingLine.expenseCategoryName &&
        !categories.some(
            (category) => category.id === editingLine.expenseCategoryId,
        )
            ? {
                  id: editingLine.expenseCategoryId,
                  name: editingLine.expenseCategoryName,
              }
            : null;

    const handleSubmit = (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();

        if (!selectedBudget) {
            return;
        }

        const payload = {
            expense_category_id: categoryId,
            planned_amount: plannedAmount,
            description,
        };

        const options = {
            preserveScroll: true,
            onStart: () => setProcessing(true),
            onError: (errs: FormErrors) => setErrors(errs),
            onSuccess: () => {
                setErrors({});
                onSuccess();
            },
            onFinish: () => setProcessing(false),
        };

        if (editingLine) {
            router.patch(
                routes.finance.budgetLines.update(
                    teamSlug,
                    selectedBudget.id,
                    editingLine.id,
                ),
                payload,
                options,
            );
        } else {
            router.post(
                routes.finance.budgetLines.store(teamSlug, selectedBudget.id),
                payload,
                options,
            );
        }
    };

    if (!selectedBudget) {
        return null;
    }

    return (
        <form onSubmit={handleSubmit} className="grid gap-4">
            {!editingLine && (
                <div className="grid gap-1.5">
                    <Label htmlFor="add-line-budget">Budget</Label>
                    <NativeSelect
                        id="add-line-budget"
                        value={budgetId}
                        onChange={(event) => setBudgetId(event.target.value)}
                    >
                        {budgets.map((budget) => (
                            <option key={budget.id} value={String(budget.id)}>
                                {budget.name}
                            </option>
                        ))}
                    </NativeSelect>
                </div>
            )}

            <div className="grid gap-1.5">
                <Label htmlFor="add-line-category">Category</Label>
                <NativeSelect
                    id="add-line-category"
                    name="expense_category_id"
                    value={categoryId}
                    onChange={(event) => setCategoryId(event.target.value)}
                >
                    <option value="">Uncategorized</option>
                    {savedInactiveCategory && (
                        <option value={String(savedInactiveCategory.id)}>
                            {savedInactiveCategory.name}
                        </option>
                    )}
                    {categories.map((category) => (
                        <option key={category.id} value={String(category.id)}>
                            {category.name}
                        </option>
                    ))}
                </NativeSelect>
                <InputError message={errors.expense_category_id} />
            </div>

            <div className="grid gap-1.5">
                <Label htmlFor="add-line-amount">
                    Amount ({selectedBudget.currency})
                </Label>
                <Input
                    id="add-line-amount"
                    name="planned_amount"
                    value={plannedAmount}
                    onChange={(event) => setPlannedAmount(event.target.value)}
                    inputMode="decimal"
                    required
                />
                <InputError message={errors.planned_amount} />
            </div>

            <div className="grid gap-1.5">
                <Label htmlFor="add-line-description">Description</Label>
                <Input
                    id="add-line-description"
                    name="description"
                    value={description}
                    onChange={(event) => setDescription(event.target.value)}
                    maxLength={255}
                    required
                />
                <InputError message={errors.description} />
            </div>

            <Button
                type="submit"
                disabled={processing}
                className="w-full sm:w-auto"
            >
                {processing && <Spinner />}
                {editingLine ? 'Save line' : 'Add line'}
            </Button>
        </form>
    );
}

export default function FinanceBudgets({
    permissions,
    currency,
    farmFilters,
    farms,
    categories,
    budgets,
    options,
}: Props) {
    const { props: shared } = usePage();
    const currentTeamSlug = shared.currentTeam?.slug ?? '';
    const [farmFilter, setFarmFilter] = useState('all');
    const [statusFilter, setStatusFilter] = useState('all');
    const [budgetDrawerOpen, setBudgetDrawerOpen] = useState(false);
    const [editingBudget, setEditingBudget] = useState<Budget | null>(null);
    const [budgetFormKey, setBudgetFormKey] = useState(0);
    const [lineDrawerOpen, setLineDrawerOpen] = useState(false);
    const [editingLine, setEditingLine] = useState<BudgetLine | null>(null);
    const [lineBudgetId, setLineBudgetId] = useState(
        budgets[0]?.id ? String(budgets[0].id) : '',
    );
    const [lineFormKey, setLineFormKey] = useState(0);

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
                    title: 'Budgets',
                    href: routes.finance.budgets.index(currentTeamSlug),
                },
            ],
        });
    }, [currentTeamSlug]);

    const filteredBudgets = useMemo(
        () =>
            budgets.filter(
                (budget) =>
                    (farmFilter === 'all' ||
                        String(budget.farmId) === farmFilter) &&
                    (statusFilter === 'all' || budget.status === statusFilter),
            ),
        [budgets, farmFilter, statusFilter],
    );

    const totalLinesCount = useMemo(
        () =>
            budgets.reduce(
                (sum, budget) => sum + (budget.lines?.length ?? 0),
                0,
            ),
        [budgets],
    );

    const totalPlannedByCurrency = useMemo(() => {
        const totals = new Map<string, number>();

        for (const budget of budgets) {
            totals.set(
                budget.currency,
                (totals.get(budget.currency) ?? 0) + plannedMinor(budget),
            );
        }

        if (totals.size === 0) {
            totals.set(currency, 0);
        }

        return Array.from(totals, ([code, minor]) => ({
            currency: code,
            display: formatMinorCurrency(minor, code),
        }));
    }, [budgets, currency]);

    const openBudgetForm = (budget: Budget | null = null) => {
        setEditingBudget(budget);
        setBudgetFormKey((prev) => prev + 1);
        setBudgetDrawerOpen(true);
    };

    const openLineForm = (
        budgetId = budgets[0]?.id ? String(budgets[0].id) : '',
        line: BudgetLine | null = null,
    ) => {
        setLineBudgetId(budgetId);
        setEditingLine(line);
        setLineFormKey((prev) => prev + 1);
        setLineDrawerOpen(true);
    };

    const activeLineBudget = budgets.find(
        (budget) => String(budget.id) === lineBudgetId,
    );

    return (
        <div className="flex flex-1 flex-col gap-6 p-4 md:p-6">
            <Head title="Finance / Budgets" />

            <PageHero
                eyebrow="Farm Accounting"
                title="Budgets"
                description="Budget headers, category lines, planned totals, and variance exports."
                actions={
                    permissions.canManageFinance && currentTeamSlug ? (
                        <>
                            {budgets.length > 0 && (
                                <Button
                                    type="button"
                                    variant="outline"
                                    className="border-white/25 bg-white/10 text-white hover:bg-white/20 hover:text-white"
                                    onClick={() => openLineForm()}
                                >
                                    <ListPlus className="size-4" />
                                    Add line
                                </Button>
                            )}
                            {farmFilters.length > 0 && (
                                <Button
                                    type="button"
                                    className="bg-white text-[#1b4d3e] hover:bg-emerald-50"
                                    onClick={() => openBudgetForm()}
                                >
                                    <Plus className="size-4" />
                                    Create budget
                                </Button>
                            )}
                        </>
                    ) : undefined
                }
                metrics={
                    <>
                        <div className="px-4 py-3 sm:px-6">
                            <p className="text-xs text-emerald-100/75">
                                Budgets
                            </p>
                            <p className="mt-0.5 text-lg font-semibold tabular-nums">
                                {budgets.length}
                            </p>
                        </div>
                        <div className="border-s border-white/15 px-4 py-3 sm:px-6">
                            <p className="text-xs text-emerald-100/75">
                                Planned lines
                            </p>
                            <p className="mt-0.5 text-lg font-semibold tabular-nums">
                                {totalLinesCount}
                            </p>
                        </div>
                        <div className="col-span-2 border-t border-white/15 px-4 py-3 sm:col-span-2 sm:border-s sm:border-t-0 sm:px-6">
                            <p className="text-xs text-emerald-100/75">
                                Total planned
                            </p>
                            {totalPlannedByCurrency.map((total) => (
                                <p
                                    key={total.currency}
                                    className="mt-0.5 text-lg font-semibold tabular-nums"
                                >
                                    {total.display}
                                </p>
                            ))}
                        </div>
                    </>
                }
            />

            <div className="flex flex-wrap items-center gap-2">
                <NativeSelect
                    value={farmFilter}
                    onChange={(event) => setFarmFilter(event.target.value)}
                    aria-label="Filter budgets by farm"
                    className="w-auto min-w-40 bg-card"
                >
                    <option value="all">All farms</option>
                    {farmFilters.map((farm) => (
                        <option key={farm.id} value={String(farm.id)}>
                            {farm.name}
                        </option>
                    ))}
                </NativeSelect>
                <NativeSelect
                    value={statusFilter}
                    onChange={(event) => setStatusFilter(event.target.value)}
                    aria-label="Filter budgets by status"
                    className="w-auto min-w-40 bg-card"
                >
                    <option value="all">All statuses</option>
                    {options.budgetStatuses.map((option) => (
                        <option key={option.value} value={option.value}>
                            {option.label}
                        </option>
                    ))}
                </NativeSelect>
            </div>

            {filteredBudgets.length > 0 ? (
                <section className="grid gap-4 xl:grid-cols-2">
                    {filteredBudgets.map((budget) => (
                        <article
                            key={budget.id}
                            className="flex flex-col justify-between gap-4 rounded-2xl border bg-card p-5 text-sm shadow-xs"
                        >
                            <div className="space-y-4">
                                <div className="flex flex-wrap items-start justify-between gap-3">
                                    <div className="min-w-0">
                                        <h2 className="text-base font-semibold">
                                            {budget.name}
                                        </h2>
                                        <p className="text-xs text-muted-foreground">
                                            {budget.farmName}
                                            {budget.productionCycleName && (
                                                <>
                                                    {' · '}
                                                    {budget.productionCycleName}
                                                </>
                                            )}
                                            {(budget.periodStartOn ||
                                                budget.periodEndOn) && (
                                                <>
                                                    {' · '}
                                                    <DateDisplay
                                                        value={
                                                            budget.periodStartOn
                                                        }
                                                    />{' '}
                                                    to{' '}
                                                    <DateDisplay
                                                        value={
                                                            budget.periodEndOn
                                                        }
                                                    />
                                                </>
                                            )}
                                        </p>
                                    </div>
                                    <div className="flex flex-wrap items-center gap-2">
                                        <StatusBadge
                                            label={formatMinorCurrency(
                                                plannedMinor(budget),
                                                budget.currency,
                                            )}
                                            tone="outline"
                                            className="tabular-nums"
                                        />
                                        <StatusBadge
                                            label={budget.statusLabel}
                                            tone={budgetStatusTone(
                                                budget.status,
                                            )}
                                        />
                                    </div>
                                </div>

                                {budget.notes && (
                                    <p className="text-xs whitespace-pre-line text-muted-foreground">
                                        {budget.notes}
                                    </p>
                                )}

                                {budget.lines && budget.lines.length > 0 ? (
                                    <div className="space-y-2">
                                        {budget.lines.map((line) => (
                                            <div
                                                key={line.id}
                                                className="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-3 gap-y-1.5 rounded-xl border bg-muted/25 p-3"
                                            >
                                                <div className="min-w-0 wrap-break-word">
                                                    <p className="font-medium">
                                                        {line.description}
                                                    </p>
                                                    <p className="text-xs text-muted-foreground">
                                                        {line.expenseCategoryName ??
                                                            'Uncategorized'}
                                                    </p>
                                                </div>
                                                <p className="text-end font-medium tabular-nums">
                                                    <CurrencyDisplay
                                                        amount={
                                                            line.plannedAmount
                                                        }
                                                        currency={line.currency}
                                                    />
                                                </p>
                                                {permissions.canManageFinance &&
                                                    currentTeamSlug && (
                                                        <Button
                                                            type="button"
                                                            variant="ghost"
                                                            size="sm"
                                                            className="col-start-2 justify-self-end"
                                                            aria-label={`Edit line: ${line.description}`}
                                                            onClick={() =>
                                                                openLineForm(
                                                                    String(
                                                                        budget.id,
                                                                    ),
                                                                    line,
                                                                )
                                                            }
                                                        >
                                                            <Pencil className="size-3.5" />
                                                            Edit line
                                                        </Button>
                                                    )}
                                            </div>
                                        ))}
                                    </div>
                                ) : (
                                    <p className="text-sm text-muted-foreground">
                                        No budget lines yet.
                                    </p>
                                )}
                            </div>

                            {permissions.canManageFinance &&
                                currentTeamSlug && (
                                    <div className="flex flex-wrap items-center gap-2 border-t pt-3">
                                        <Button
                                            type="button"
                                            variant="outline"
                                            size="sm"
                                            onClick={() =>
                                                openBudgetForm(budget)
                                            }
                                        >
                                            <Pencil className="size-4" />
                                            Edit budget
                                        </Button>
                                        <Button
                                            type="button"
                                            variant="outline"
                                            size="sm"
                                            onClick={() =>
                                                openLineForm(String(budget.id))
                                            }
                                        >
                                            <ListPlus className="size-4" />
                                            Add line
                                        </Button>
                                        <Button
                                            variant="outline"
                                            size="sm"
                                            asChild
                                        >
                                            <Link
                                                href={routes.finance.budgetExports.index(
                                                    currentTeamSlug,
                                                    budget.id,
                                                )}
                                            >
                                                <Download className="size-4" />
                                                Export XLSX
                                            </Link>
                                        </Button>
                                    </div>
                                )}
                        </article>
                    ))}
                </section>
            ) : (
                <EmptyState
                    title={
                        budgets.length > 0
                            ? 'No budgets match these filters'
                            : 'No budgets yet'
                    }
                    description={
                        budgets.length > 0
                            ? 'Choose a different farm or status.'
                            : 'Create a budget to plan and track farm spending.'
                    }
                    icon={ChartNoAxesCombined}
                />
            )}

            <SlideOverForm
                open={budgetDrawerOpen}
                onOpenChange={setBudgetDrawerOpen}
                title={editingBudget ? 'Edit budget' : 'Create budget'}
                description={
                    editingBudget
                        ? editingBudget.farmName
                        : 'Set a budget for a farm or a production cycle.'
                }
                wide
            >
                {!farms || !categories ? (
                    <DeferredFormSkeleton />
                ) : (
                    currentTeamSlug && (
                        <BudgetForm
                            key={`${budgetFormKey}-${editingBudget?.id ?? 'new'}`}
                            teamSlug={currentTeamSlug}
                            currency={currency}
                            farms={farms}
                            categories={categories}
                            budgetStatuses={options.budgetStatuses}
                            editingBudget={editingBudget}
                            defaultFarmId={String(
                                farms[0]?.id ?? farmFilters[0]?.id ?? '',
                            )}
                            onSuccess={() => setBudgetDrawerOpen(false)}
                        />
                    )
                )}
            </SlideOverForm>

            <SlideOverForm
                open={lineDrawerOpen}
                onOpenChange={setLineDrawerOpen}
                title={editingLine ? 'Edit budget line' : 'Add budget line'}
                description={
                    editingLine
                        ? activeLineBudget?.name
                        : 'Set a planned amount for a budget line.'
                }
            >
                {!categories ? (
                    <DeferredFormSkeleton />
                ) : (
                    currentTeamSlug &&
                    budgets.length > 0 && (
                        <BudgetLineForm
                            key={`${lineFormKey}-${editingLine?.id ?? 'new'}`}
                            teamSlug={currentTeamSlug}
                            budgets={budgets}
                            categories={categories}
                            initialBudgetId={
                                lineBudgetId || String(budgets[0].id)
                            }
                            editingLine={editingLine}
                            onSuccess={() => setLineDrawerOpen(false)}
                        />
                    )
                )}
            </SlideOverForm>
        </div>
    );
}
