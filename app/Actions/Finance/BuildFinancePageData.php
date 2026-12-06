<?php

namespace App\Actions\Finance;

use App\Enums\BudgetStatus;
use App\Enums\ExpenseStatus;
use App\Enums\ExternalTransferDirection;
use App\Enums\ExternalTransferStatus;
use App\Enums\FundingPhaseStatus;
use App\Enums\InvestorAgreementStatus;
use App\Enums\InvestorVisibilityStatus;
use App\Enums\TransferReconciliationStatus;
use App\Models\Budget;
use App\Models\BudgetLine;
use App\Models\Expense;
use App\Models\ExpenseCategory;
use App\Models\ExternalTransfer;
use App\Models\Farm;
use App\Models\FarmActivity;
use App\Models\FundingPhase;
use App\Models\InvestorAgreement;
use App\Models\Team;
use App\Models\User;
use App\Support\Money;
use App\Support\PlatformAccess;
use Illuminate\Database\Eloquent\Collection;
use Illuminate\Database\Eloquent\Relations\HasMany;
use Inertia\Inertia;
use Spatie\MediaLibrary\MediaCollections\Models\Media;

class BuildFinancePageData
{
    public function __construct(
        private CalculateBudgetVariance $calculateBudgetVariance,
        private CalculateCarryForwardBalance $calculateCarryForwardBalance,
        private EnsureDefaultExpenseCategories $ensureDefaultExpenseCategories,
        private ResolveTeamFinanceCurrency $resolveTeamFinanceCurrency,
    ) {
        //
    }

    /**
     * @return array<string, mixed>
     */
    public function dashboard(Team $team, User $user): array
    {
        if (! request()->attributes->get('farmwell_assistant_query') && ! PlatformAccess::activeFor($user, $team)) {
            $this->ensureDefaultExpenseCategories->handle($team);
        }

        return [
            'permissions' => $user->toTeamPermissions($team),
            'currency' => $this->resolveTeamFinanceCurrency->handle($team),
            'summary' => $this->summary($team),
            'variance' => $this->calculateBudgetVariance->handle($team),
            'carryForward' => $this->calculateCarryForwardBalance->handle($team),
            'recentExpenses' => $this->latestExpenses($team, 6)->map(fn (Expense $expense) => $this->expensePayload($expense, $team)),
            'recentTransfers' => $this->latestExternalTransfers($team, 6)->map(fn (ExternalTransfer $transfer) => $this->externalTransferPayload($transfer, $team)),
        ];
    }

    /**
     * @return array<string, mixed>
     */
    public function budgets(Team $team, User $user): array
    {
        return [
            'permissions' => fn () => $user->toTeamPermissions($team),
            'currency' => fn () => $this->resolveTeamFinanceCurrency->handle($team),
            'farmFilters' => fn () => $team->farms()->orderBy('name')->get(['id', 'name']),
            'farms' => Inertia::defer(fn () => $this->farms($team)->map(fn (Farm $farm) => $this->farmPayload($farm)), 'budget-form'),
            'categories' => Inertia::defer(function () use ($team, $user) {
                if (! request()->attributes->get('farmwell_assistant_query') && ! PlatformAccess::activeFor($user, $team)) {
                    $this->ensureDefaultExpenseCategories->handle($team);
                }

                return $this->categories($team)->map(fn (ExpenseCategory $category) => $this->categoryPayload($category));
            }, 'budget-form'),
            'budgets' => fn () => $this->budgetsQuery($team)->map(fn (Budget $budget) => $this->budgetPayload($budget)),
            'options' => $this->options(),
        ];
    }

    /**
     * @return array<string, mixed>
     */
    public function fundingPhases(Team $team, User $user): array
    {
        return [
            'permissions' => $user->toTeamPermissions($team),
            'currency' => $this->resolveTeamFinanceCurrency->handle($team),
            'farms' => $this->farms($team)->map(fn (Farm $farm) => $this->farmPayload($farm)),
            'budgets' => $this->budgetsQuery($team)->map(fn (Budget $budget) => $this->budgetSummaryPayload($budget)),
            'investorAgreements' => $this->investorAgreements($team)->map(fn (InvestorAgreement $agreement) => $this->investorAgreementPayload($agreement)),
            'fundingPhases' => $this->fundingPhasesQuery($team)->map(fn (FundingPhase $phase) => $this->fundingPhasePayload($phase)),
            'carryForward' => $this->calculateCarryForwardBalance->handle($team),
            'options' => $this->options(),
        ];
    }

    /**
     * @return array<string, mixed>
     */
    public function expenses(Team $team, User $user, string $search = ''): array
    {
        $assistantQuery = request()->attributes->getBoolean('farmwell_assistant_query');
        if (! $assistantQuery && ! PlatformAccess::activeFor($user, $team)) {
            $this->ensureDefaultExpenseCategories->handle($team);
        }

        $expensePayload = fn (Expense $expense): array => $this->expensePayload($expense, $team);

        return [
            'permissions' => $user->toTeamPermissions($team),
            'currency' => $this->resolveTeamFinanceCurrency->handle($team),
            'farms' => $this->farms($team)->map(fn (Farm $farm) => $this->farmPayload($farm)),
            'categories' => $this->categories($team)->map(fn (ExpenseCategory $category) => $this->categoryPayload($category)),
            'budgets' => $this->budgetsQuery($team)->map(fn (Budget $budget) => $this->budgetSummaryPayload($budget)),
            'budgetLines' => $this->budgetLines($team)->map(fn (BudgetLine $line) => $this->budgetLinePayload($line)),
            'fundingPhases' => $this->fundingPhasesQuery($team)->map(fn (FundingPhase $phase) => $this->fundingPhaseSummaryPayload($phase)),
            'investorAgreements' => $this->investorAgreements($team)->map(fn (InvestorAgreement $agreement) => $this->investorAgreementPayload($agreement)),
            'activities' => $this->activities($team)->map(fn (FarmActivity $activity) => $this->activityPayload($activity)),
            'expenseSearch' => $search,
            'expenses' => fn () => $assistantQuery
                ? $this->expenseRecords($team, $search)->paginate(request()->integer('limit', 10))->through($expensePayload)
                : $this->latestExpenses($team, 25, $search)->map($expensePayload),
            'variance' => $this->calculateBudgetVariance->handle($team),
            'options' => $this->options(),
        ];
    }

    /**
     * @return array<string, mixed>
     */
    public function externalTransfers(Team $team, User $user): array
    {
        $transferPayload = fn (ExternalTransfer $transfer): array => $this->externalTransferPayload($transfer, $team);

        return [
            'permissions' => $user->toTeamPermissions($team),
            'currency' => $this->resolveTeamFinanceCurrency->handle($team),
            'farms' => $this->farms($team)->map(fn (Farm $farm) => $this->farmPayload($farm)),
            'budgets' => $this->budgetsQuery($team)->map(fn (Budget $budget) => $this->budgetSummaryPayload($budget)),
            'fundingPhases' => $this->fundingPhasesQuery($team)->map(fn (FundingPhase $phase) => $this->fundingPhaseSummaryPayload($phase)),
            'expenses' => $this->latestExpenses($team, 25)->map(fn (Expense $expense) => $this->expenseSummaryPayload($expense)),
            'investorAgreements' => $this->investorAgreements($team)->map(fn (InvestorAgreement $agreement) => $this->investorAgreementPayload($agreement)),
            'externalTransfers' => fn () => request()->attributes->getBoolean('farmwell_assistant_query')
                ? $this->transferRecords($team, request()->string('search')->toString())
                    ->paginate(request()->integer('limit', 10))->through($transferPayload)
                : $this->latestExternalTransfers($team, 25)->map($transferPayload),
            'options' => $this->options(),
        ];
    }

    /**
     * @return array<string, mixed>
     */
    public function dashboardSummary(Team $team): array
    {
        return [
            ...$this->summary($team),
            'currency' => $this->resolveTeamFinanceCurrency->handle($team),
            'variance' => $this->calculateBudgetVariance->handle($team),
            'carryForward' => $this->calculateCarryForwardBalance->handle($team),
        ];
    }

    /**
     * @return array<string, mixed>
     */
    private function summary(Team $team): array
    {
        $currency = $this->resolveTeamFinanceCurrency->handle($team);
        $budgetedMinor = (int) $team->budgetLines()->where('currency', $currency)->sum('planned_amount_minor');
        $spentMinor = (int) $team->expenses()->where('currency', $currency)->whereIn('status', ExpenseStatus::spendableValues())->sum('amount_minor');
        $releasedMinor = (int) $team->fundingPhases()->where('currency', $currency)->sum('externally_released_amount_minor');
        $transfersMinor = (int) $team->externalTransfers()->where('currency', $currency)->sum('amount_minor');

        return [
            'budgets' => $team->budgets()->count(),
            'fundingPhases' => $team->fundingPhases()->count(),
            'expenses' => $team->expenses()->count(),
            'externalTransfers' => $team->externalTransfers()->count(),
            'budgetedMinor' => $budgetedMinor,
            'spentMinor' => $spentMinor,
            'releasedMinor' => $releasedMinor,
            'transfersMinor' => $transfersMinor,
            'budgeted' => Money::toDecimal($budgetedMinor),
            'spent' => Money::toDecimal($spentMinor),
            'released' => Money::toDecimal($releasedMinor),
            'transfers' => Money::toDecimal($transfersMinor),
        ];
    }

    /**
     * @return Collection<int, Farm>
     */
    private function farms(Team $team): Collection
    {
        return $team->farms()
            ->with(['productionCycles' => fn ($query) => $query->latest()])
            ->orderBy('name')
            ->get();
    }

    /**
     * @return Collection<int, ExpenseCategory>
     */
    private function categories(Team $team): Collection
    {
        return $team->expenseCategories()
            ->where('is_active', true)
            ->orderBy('sort_order')
            ->orderBy('name')
            ->get();
    }

    /**
     * @return Collection<int, Budget>
     */
    private function budgetsQuery(Team $team): Collection
    {
        return $team->budgets()
            ->withAggregate('farm as farm_name', 'name')
            ->withAggregate('productionCycle as production_cycle_name', 'name')
            ->with(['lines' => fn ($lines) => $lines->chaperone('budget')->withAggregate('expenseCategory as expense_category_name', 'name')])
            ->latest()
            ->get();
    }

    /**
     * @return Collection<int, BudgetLine>
     */
    private function budgetLines(Team $team): Collection
    {
        return $team->budgetLines()
            ->with('budget')
            ->withAggregate('expenseCategory as expense_category_name', 'name')
            ->orderBy('sort_order')
            ->latest()
            ->get();
    }

    /**
     * @return Collection<int, FundingPhase>
     */
    private function fundingPhasesQuery(Team $team): Collection
    {
        return $team->fundingPhases()
            ->with(['team', 'farm', 'productionCycle', 'budget', 'investorAgreement.investor', 'media',
                'approvalRequests' => fn ($query) => $query->where('request_type', 'funding_release')->latest('id'),
            ])
            ->withExists(['approvalRequests as funding_approval_exists' => fn ($query) => $query->where('request_type', 'funding_release')])
            ->orderBy('expected_on')
            ->latest()
            ->get();
    }

    /**
     * @return Collection<int, Expense>
     */
    private function latestExpenses(Team $team, int $limit, string $search = ''): Collection
    {
        return $this->expenseRecords($team, $search)->limit($limit)->get();
    }

    /** @return HasMany<Expense, Team> */
    private function expenseRecords(Team $team, string $search): HasMany
    {
        return $team->expenses()
            ->matchingRecord($search)
            ->with(['farm', 'productionCycle', 'expenseCategory', 'budget', 'fundingPhase', 'farmActivity', 'investorAgreement.investor', 'media'])
            ->withExists(['inventoryMovements', 'externalTransfers'])
            ->latest('incurred_on')
            ->latest()
            ->orderByDesc('id');
    }

    /**
     * @return Collection<int, ExternalTransfer>
     */
    private function latestExternalTransfers(Team $team, int $limit): Collection
    {
        return $this->transferRecords($team, '')->limit($limit)->get();
    }

    /** @return HasMany<ExternalTransfer, Team> */
    private function transferRecords(Team $team, string $search): HasMany
    {
        $pattern = '%'.$search.'%';

        return $team->externalTransfers()
            ->with(['farm', 'productionCycle', 'budget', 'fundingPhase', 'expense', 'investorAgreement.investor', 'reconciliations', 'media'])
            ->when($search !== '', fn ($transfers) => $transfers->where(fn ($records) => $records
                ->whereLike('reference', $pattern)
                ->orWhereLike('transfer_type', $pattern)
                ->orWhereLike('counterparty_name', $pattern)
                ->orWhereLike('notes', $pattern)))
            ->latest('transferred_on')
            ->latest()
            ->orderByDesc('id');
    }

    /**
     * @return Collection<int, InvestorAgreement>
     */
    private function investorAgreements(Team $team): Collection
    {
        return $team->investorAgreements()
            ->with('investor')
            ->whereIn('status', [InvestorAgreementStatus::Draft->value, InvestorAgreementStatus::Active->value])
            ->latest()
            ->get();
    }

    /**
     * @return Collection<int, FarmActivity>
     */
    private function activities(Team $team): Collection
    {
        return $team->farmActivities()
            ->with(['farm', 'productionCycle'])
            ->latest('activity_date')
            ->limit(25)
            ->get();
    }

    /**
     * @return array<string, mixed>
     */
    private function farmPayload(Farm $farm): array
    {
        return [
            'id' => $farm->id,
            'name' => $farm->name,
            'productionCycles' => $farm->productionCycles->map(fn ($cycle) => [
                'id' => $cycle->id,
                'name' => $cycle->name,
            ]),
        ];
    }

    /**
     * @return array<string, mixed>
     */
    private function categoryPayload(ExpenseCategory $category): array
    {
        return [
            'id' => $category->id,
            'name' => $category->name,
            'slug' => $category->slug,
        ];
    }

    /**
     * @return array<string, mixed>
     */
    private function budgetPayload(Budget $budget): array
    {
        return [
            ...$this->budgetSummaryPayload($budget),
            'periodStartOn' => $budget->period_start_on?->toDateString(),
            'periodEndOn' => $budget->period_end_on?->toDateString(),
            'notes' => $budget->notes,
            'lines' => $budget->lines->map(fn (BudgetLine $line) => $this->budgetLinePayload($line)),
        ];
    }

    /**
     * @return array<string, mixed>
     */
    private function budgetSummaryPayload(Budget $budget): array
    {
        return [
            'id' => $budget->id,
            'name' => $budget->name,
            'farmId' => $budget->farm_id,
            'farmName' => $budget->getAttribute('farm_name'),
            'productionCycleId' => $budget->production_cycle_id,
            'productionCycleName' => $budget->getAttribute('production_cycle_name'),
            'status' => $budget->status->value,
            'statusLabel' => $budget->status->label(),
            'currency' => $budget->currency,
        ];
    }

    /**
     * @return array<string, mixed>
     */
    private function budgetLinePayload(BudgetLine $line): array
    {
        return [
            'id' => $line->id,
            'budgetId' => $line->budget_id,
            'budgetName' => $line->budget->name,
            'expenseCategoryId' => $line->expense_category_id,
            'expenseCategoryName' => $line->getAttribute('expense_category_name'),
            'description' => $line->description,
            'plannedAmountMinor' => $line->planned_amount_minor,
            'plannedAmount' => Money::toDecimal($line->planned_amount_minor),
            'currency' => $line->currency,
        ];
    }

    /**
     * @return array<string, mixed>
     */
    private function fundingPhasePayload(FundingPhase $phase): array
    {
        return [
            ...$this->fundingPhaseSummaryPayload($phase),
            'milestone' => $phase->milestone,
            'canEditRequest' => UpdateFundingRequest::isEditable($phase, $phase->approvalRequests
                ->first(fn ($approval) => $approval->team_id === $phase->team_id && $approval->investor_agreement_id === $phase->investor_agreement_id)),
            'fundingApprovalExists' => (bool) $phase->getAttribute('funding_approval_exists'),
            'milestoneEvidence' => $phase->getMedia(FundingPhase::EvidenceCollection)->map(fn (Media $media) => $this->mediaPayload($media, $phase->team))->values(),
            'plannedAmountMinor' => $phase->planned_amount_minor,
            'requestedAmountMinor' => $phase->requested_amount_minor,
            'approvedAmountMinor' => $phase->approved_amount_minor,
            'externallyReleasedAmountMinor' => $phase->externally_released_amount_minor,
            'plannedAmount' => Money::toDecimal($phase->planned_amount_minor),
            'requestedAmount' => Money::toDecimal($phase->requested_amount_minor),
            'approvedAmount' => Money::toDecimal($phase->approved_amount_minor),
            'externallyReleasedAmount' => Money::toDecimal($phase->externally_released_amount_minor),
            'expectedOn' => $phase->expected_on?->toDateString(),
            'releasedOn' => $phase->released_on?->toDateString(),
            'notes' => $phase->notes,
        ];
    }

    /**
     * @return array<string, mixed>
     */
    private function fundingPhaseSummaryPayload(FundingPhase $phase): array
    {
        return [
            'id' => $phase->id,
            'name' => $phase->name,
            'farmId' => $phase->farm_id,
            'farmName' => $phase->farm->name,
            'productionCycleId' => $phase->production_cycle_id,
            'productionCycleName' => $phase->productionCycle?->name,
            'budgetId' => $phase->budget_id,
            'budgetName' => $phase->budget?->name,
            'investorAgreementId' => $phase->investor_agreement_id,
            'investorAgreementTitle' => $phase->investorAgreement?->title,
            'investorVisibilityStatus' => $phase->investor_visibility_status->value,
            'investorVisibilityStatusLabel' => $phase->investor_visibility_status->label(),
            'status' => $phase->status->value,
            'statusLabel' => $phase->status->label(),
            'currency' => $phase->currency,
        ];
    }

    /**
     * @return array<string, mixed>
     */
    private function expensePayload(Expense $expense, Team $team): array
    {
        return [
            ...$this->expenseSummaryPayload($expense),
            'canCorrect' => CorrectExpense::isCorrectable($expense),
            'vendor' => $expense->vendor,
            'paymentMethod' => $expense->payment_method,
            'description' => $expense->description,
            'notes' => $expense->notes,
            'incurredOn' => $expense->incurred_on->toDateString(),
            'receipts' => $expense->media->map(fn (Media $media) => $this->mediaPayload($media, $team)),
        ];
    }

    /**
     * @return array<string, mixed>
     */
    private function expenseSummaryPayload(Expense $expense): array
    {
        return [
            'id' => $expense->id,
            'farmId' => $expense->farm_id,
            'farmName' => $expense->farm->name,
            'productionCycleId' => $expense->production_cycle_id,
            'productionCycleName' => $expense->productionCycle?->name,
            'budgetId' => $expense->budget_id,
            'budgetName' => $expense->budget?->name,
            'budgetLineId' => $expense->budget_line_id,
            'fundingPhaseId' => $expense->funding_phase_id,
            'fundingPhaseName' => $expense->fundingPhase?->name,
            'investorAgreementId' => $expense->investor_agreement_id,
            'investorAgreementTitle' => $expense->investorAgreement?->title,
            'investorVisibilityStatus' => $expense->investor_visibility_status->value,
            'investorVisibilityStatusLabel' => $expense->investor_visibility_status->label(),
            'expenseCategoryId' => $expense->expense_category_id,
            'expenseCategoryName' => $expense->expenseCategory->name,
            'farmActivityId' => $expense->farm_activity_id,
            'farmActivityType' => $expense->farmActivity?->activity_type,
            'amountMinor' => $expense->amount_minor,
            'amount' => Money::toDecimal($expense->amount_minor),
            'currency' => $expense->currency,
            'status' => $expense->status->value,
            'statusLabel' => $expense->status->label(),
        ];
    }

    /**
     * @return array<string, mixed>
     */
    private function externalTransferPayload(ExternalTransfer $transfer, Team $team): array
    {
        return [
            'id' => $transfer->id,
            'farmId' => $transfer->farm_id,
            'farmName' => $transfer->farm->name,
            'productionCycleId' => $transfer->production_cycle_id,
            'productionCycleName' => $transfer->productionCycle?->name,
            'budgetId' => $transfer->budget_id,
            'budgetName' => $transfer->budget?->name,
            'fundingPhaseId' => $transfer->funding_phase_id,
            'fundingPhaseName' => $transfer->fundingPhase?->name,
            'expenseId' => $transfer->expense_id,
            'investorAgreementId' => $transfer->investor_agreement_id,
            'investorAgreementTitle' => $transfer->investorAgreement?->title,
            'investorVisibilityStatus' => $transfer->investor_visibility_status->value,
            'investorVisibilityStatusLabel' => $transfer->investor_visibility_status->label(),
            'direction' => $transfer->direction->value,
            'directionLabel' => $transfer->direction->label(),
            'transferType' => $transfer->transfer_type,
            'status' => $transfer->status->value,
            'statusLabel' => $transfer->status->label(),
            'counterpartyName' => $transfer->counterparty_name,
            'reference' => $transfer->reference,
            'amountMinor' => $transfer->amount_minor,
            'amount' => Money::toDecimal($transfer->amount_minor),
            'currency' => $transfer->currency,
            'transferredOn' => $transfer->transferred_on->toDateString(),
            'notes' => $transfer->notes,
            'proof' => $transfer->media->map(fn (Media $media) => $this->mediaPayload($media, $team)),
            'reconciliations' => $transfer->reconciliations->map(fn ($reconciliation) => [
                'id' => $reconciliation->id,
                'status' => $reconciliation->status->value,
                'statusLabel' => $reconciliation->status->label(),
                'reconciledAmountMinor' => $reconciliation->reconciled_amount_minor,
                'reconciledAmount' => Money::toDecimal($reconciliation->reconciled_amount_minor),
                'reconciledAt' => $reconciliation->reconciled_at->toISOString(),
                'notes' => $reconciliation->notes,
            ]),
        ];
    }

    /**
     * @return array<string, mixed>
     */
    private function activityPayload(FarmActivity $activity): array
    {
        return [
            'id' => $activity->id,
            'farmId' => $activity->farm_id,
            'farmName' => $activity->farm->name,
            'productionCycleId' => $activity->production_cycle_id,
            'productionCycleName' => $activity->productionCycle?->name,
            'activityType' => $activity->activity_type,
            'activityDate' => $activity->activity_date->toDateString(),
        ];
    }

    /**
     * @return array<string, mixed>
     */
    private function mediaPayload(Media $media, Team $team): array
    {
        $isPhoto = in_array($media->mime_type, FarmActivity::InvestorPhotoMimeTypes, true);

        return [
            'id' => $media->id,
            'name' => $media->name,
            'fileName' => $media->file_name,
            'mimeType' => $media->mime_type,
            'size' => $media->size,
            'caption' => $media->getCustomProperty('caption'),
            'aiVerification' => $media->getCustomProperty('ai_verification'),
            'downloadUrl' => route('finance.evidence.show', [$team, $media]),
            'thumbnailUrl' => $isPhoto ? route('finance.evidence.show', [$team, $media, 'thumb' => 1]) : null,
            'previewUrl' => $isPhoto ? route('finance.evidence.show', [$team, $media, 'preview' => 1]) : null,
        ];
    }

    /**
     * @return array<string, mixed>
     */
    private function investorAgreementPayload(InvestorAgreement $agreement): array
    {
        return [
            'id' => $agreement->id,
            'title' => $agreement->title,
            'investorName' => $agreement->investor->name,
            'farmId' => $agreement->farm_id,
            'productionCycleId' => $agreement->production_cycle_id,
            'currency' => $agreement->currency,
        ];
    }

    /**
     * @return array<string, mixed>
     */
    private function options(): array
    {
        return [
            'budgetStatuses' => BudgetStatus::options(),
            'fundingPhaseStatuses' => FundingPhaseStatus::options(),
            'expenseStatuses' => ExpenseStatus::options(),
            'externalTransferDirections' => ExternalTransferDirection::options(),
            'externalTransferStatuses' => ExternalTransferStatus::options(),
            'transferReconciliationStatuses' => TransferReconciliationStatus::options(),
            'investorVisibilityStatuses' => InvestorVisibilityStatus::options(),
        ];
    }
}
