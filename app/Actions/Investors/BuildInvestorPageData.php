<?php

namespace App\Actions\Investors;

use App\Actions\AiSummaries\InvestorSummaryEligibility;
use App\Actions\Finance\UpdateFundingRequest;
use App\Enums\ApprovalRequestStatus;
use App\Enums\ApprovalRequestType;
use App\Enums\ApprovalTriggerType;
use App\Enums\CapitalRecoveryRule;
use App\Enums\InvestorAgreementStatus;
use App\Enums\InvestorVisibilityStatus;
use App\Enums\TeamRole;
use App\Models\AiSummary;
use App\Models\ApprovalRequest;
use App\Models\DistributionRecord;
use App\Models\Expense;
use App\Models\ExpenseCategory;
use App\Models\ExternalTransfer;
use App\Models\Farm;
use App\Models\FarmActivity;
use App\Models\FarmTask;
use App\Models\FundingPhase;
use App\Models\HarvestRecord;
use App\Models\InvestorAgreement;
use App\Models\InvestorComment;
use App\Models\ProductionCycle;
use App\Models\ProductionPlanChange;
use App\Models\SaleRecord;
use App\Models\Team;
use App\Models\TeamInvitation;
use App\Models\User;
use App\Services\InfobipVerification;
use App\Support\Money;
use App\Support\PhoneCallingCode;
use App\Support\PilotPhone;
use App\Support\SummaryMarkdown;
use Illuminate\Database\Eloquent\Builder;
use Illuminate\Database\Eloquent\Collection;
use Illuminate\Database\Eloquent\Model;
use Illuminate\Database\Eloquent\Relations\MorphTo;
use Illuminate\Support\Carbon;
use Spatie\MediaLibrary\MediaCollections\Models\Media;

class BuildInvestorPageData
{
    public function __construct(
        private ResolveInvestorApprovalSettings $resolveInvestorApprovalSettings,
        private InvestorSummaryEligibility $investorSummaryEligibility,
        private BuildInvestorCycleSnapshot $buildInvestorCycleSnapshot,
    ) {
        //
    }

    /**
     * @return array<string, mixed>
     */
    public function investors(Team $team, User $user): array
    {
        $permissions = $user->toTeamPermissions($team);
        $investors = $this->investorUsers($team);
        $agreements = $this->agreements($team);

        $committedByCurrency = $agreements
            ->whereIn('status', [InvestorAgreementStatus::Active, InvestorAgreementStatus::Completed])
            ->groupBy('currency')
            ->map(fn (Collection $group, string $currency): array => [
                'currency' => $currency,
                'committed' => Money::toDecimal((int) $group->sum('amount_committed_minor')),
                'funded' => Money::toDecimal((int) $group->sum('amount_funded_minor')),
            ])
            ->sortKeys()
            ->values()
            ->all();

        $pendingApprovalCount = $team->approvalRequests()
            ->whereIn('status', [
                ApprovalRequestStatus::Pending->value,
                ApprovalRequestStatus::ClarificationRequested->value,
            ])
            ->count();

        return [
            'permissions' => $permissions,
            'approvalSettings' => $this->resolveInvestorApprovalSettings->handle($team),
            'investors' => $investors->map(fn (User $investor) => $this->userPayload($investor)),
            'farms' => $this->farms($team)->map(fn (Farm $farm) => $this->farmPayload($farm)),
            'categories' => $this->categories($team)->map(fn (ExpenseCategory $category) => $this->categoryPayload($category)),
            'agreements' => $agreements->map(fn (InvestorAgreement $agreement) => $this->agreementPayload($agreement, includeInternal: true, includeComments: true)),
            'summary' => [
                'investorCount' => $investors->count(),
                'activeAgreementCount' => $agreements->where('status', InvestorAgreementStatus::Active)->count(),
                'draftAgreementCount' => $agreements->where('status', InvestorAgreementStatus::Draft)->count(),
                'pendingApprovalCount' => $pendingApprovalCount,
                'questionCount' => $agreements->sum(fn (InvestorAgreement $agreement): int => $agreement->investorComments->count()),
                'committedByCurrency' => $committedByCurrency,
            ],
            'inviteContext' => [
                'availableRoles' => TeamRole::assignable(),
                'callingCode' => PhoneCallingCode::forRecipient(),
                'phoneCountries' => config('services.phone_login.pilot_host') ? PilotPhone::Countries : null,
                'phoneLoginEnabled' => InfobipVerification::enabled(),
                'pendingInvestorInvitations' => $team->invitations()
                    ->whereNull('accepted_at')
                    ->where('role', TeamRole::Investor->value)
                    ->when(! $permissions->canCreateInvitation && ! $permissions->canCancelInvitation, fn ($query) => $query->whereNull('phone'))
                    ->latest()
                    ->get()
                    ->map(fn (TeamInvitation $invitation): array => [
                        'code' => $invitation->code,
                        'email' => $invitation->email,
                        'phone' => $invitation->phone,
                        'phoneUrl' => $invitation->phone ? PilotPhone::invitationUrl($invitation) : null,
                        'createdAt' => $invitation->created_at?->toISOString(),
                    ])
                    ->values()
                    ->all(),
            ],
            'options' => $this->options(),
        ];
    }

    /**
     * @return array<string, mixed>
     */
    public function approvals(Team $team, User $user): array
    {
        $requests = $team->approvalRequests()
            ->with(['investorAgreement.investor', 'investorAgreement.farm', 'investorAgreement.team', 'requestedBy', 'decidedBy', 'subject', 'clarificationReplies.author'])
            ->latest()
            ->get();

        return [
            'permissions' => $user->toTeamPermissions($team),
            'approvalRequests' => $requests
                ->map(fn (ApprovalRequest $approvalRequest) => $this->approvalRequestPayload($approvalRequest, $user)),
            'counts' => [
                'total' => $requests->count(),
                'pending' => $requests->where('status', ApprovalRequestStatus::Pending)->count(),
                'clarificationRequested' => $requests->where('status', ApprovalRequestStatus::ClarificationRequested)->count(),
                'approved' => $requests->where('status', ApprovalRequestStatus::Approved)->count(),
                'rejected' => $requests->where('status', ApprovalRequestStatus::Rejected)->count(),
            ],
            'options' => $this->options(),
        ];
    }

    /**
     * @return array<string, mixed>
     */
    public function portal(Team $team, User $user): array
    {
        $agreements = $this->visibleAgreements($user)
            ->whereBelongsTo($team)
            ->with([
                'team',
                'investor',
                'farm',
                'productionCycle',
                'approvalRequests.investorAgreement.investor',
                'approvalRequests.investorAgreement.farm',
                'approvalRequests.clarificationReplies.author',
                'investorComments.author',
                'investorComments.subject' => fn (MorphTo $subject) => $subject->morphWith([
                    Expense::class => ['expenseCategory'],
                    DistributionRecord::class => ['saleRecord'],
                    HarvestRecord::class => ['commodity'],
                ]),
                'approvalRequests.subject' => fn (MorphTo $subject) => $subject->morphWith([
                    Expense::class => ['expenseCategory'],
                    FundingPhase::class => ['media', 'productionCycle'],
                    DistributionRecord::class => ['saleRecord'],
                    HarvestRecord::class => ['commodity'],
                ]),
            ])
            ->latest()
            ->get();

        return [
            'permissions' => $user->toTeamPermissions($team),
            'agreements' => $agreements->map(function (InvestorAgreement $agreement): array {
                $fundingPhases = $this->approvedFundingPhases($agreement);
                $expenses = $this->approvedExpenses($agreement);
                $saleRecords = $this->approvedSaleRecords($agreement);
                $distributionRecords = $this->approvedDistributionRecords($agreement);

                return [
                    ...$this->agreementPayload($agreement),
                    'summary' => $this->agreementSummary($agreement, $fundingPhases, $expenses, $saleRecords, $distributionRecords),
                    'cycleSnapshot' => $agreement->productionCycle instanceof ProductionCycle
                        ? $this->buildInvestorCycleSnapshot->handle($agreement->productionCycle)
                        : null,
                    'fundingTimeline' => $this->fundingTimeline($agreement, $fundingPhases, $expenses),
                    'expenses' => $expenses->map(fn (Expense $expense) => $this->expensePayload($expense, $agreement)),
                    'externalTransfers' => $this->approvedExternalTransfers($agreement)->map(fn (ExternalTransfer $transfer) => $this->externalTransferPayload($transfer, $agreement)),
                    'harvestRecords' => $this->approvedHarvestRecords($agreement)->map(fn (HarvestRecord $harvest) => $this->harvestPayload($harvest, $agreement)),
                    'saleRecords' => $saleRecords->map(fn (SaleRecord $sale) => $this->salePayload($sale, $agreement)),
                    'distributionRecords' => $distributionRecords->map(fn (DistributionRecord $distribution) => $this->distributionPayload($distribution)),
                    'aiSummaries' => $this->publishedAiSummaries($agreement),
                    'activities' => $this->approvedActivities($agreement)->map(fn (FarmActivity $activity) => $this->activityPayload($activity, $agreement)),
                    'tasks' => $this->approvedTasks($agreement)->map(fn (FarmTask $task) => $this->taskPayload($task)),
                    'planChanges' => $this->approvedPlanChanges($agreement)->map(fn (ProductionPlanChange $change) => $this->planChangePayload($change)),
                    'approvalRequests' => $agreement->approvalRequests
                        ->sortByDesc('created_at')
                        ->values()
                        ->map(fn (ApprovalRequest $approvalRequest) => $this->approvalRequestPayload($approvalRequest)),
                    'comments' => $agreement->investorComments
                        ->sortBy([['created_at', 'desc'], ['id', 'desc']])
                        ->values()
                        ->map(fn (InvestorComment $comment) => $this->commentPayload($comment, $agreement)),
                ];
            }),
            'options' => [
                'commentSubjectTypes' => [
                    ['value' => 'expense', 'label' => 'Expense'],
                    ['value' => 'funding_phase', 'label' => 'Funding phase'],
                    ['value' => 'activity', 'label' => 'Activity'],
                    ['value' => 'harvest', 'label' => 'Harvest'],
                    ['value' => 'sale', 'label' => 'Sale'],
                    ['value' => 'distribution', 'label' => 'Distribution'],
                ],
            ],
        ];
    }

    /**
     * @return array<string, mixed>
     */
    public function portfolio(User $user): array
    {
        $agreements = $this->visibleAgreements($user)
            ->whereHas('team.members', fn (Builder $members) => $members->whereKey($user->id))
            ->whereHas('farm', fn (Builder $farm) => $farm->whereColumn('farms.team_id', 'investor_agreements.team_id'))
            ->select('investor_agreements.*')
            ->addSelect(['latest_activity_id' => $this->sharedActivities()
                ->select('farm_activities.id')
                ->whereColumn('farm_activities.team_id', 'investor_agreements.team_id')
                ->whereColumn('farm_activities.farm_id', 'investor_agreements.farm_id')
                ->where(fn (Builder $query) => $query->whereNull('investor_agreements.production_cycle_id')
                    ->orWhereColumn('farm_activities.production_cycle_id', 'investor_agreements.production_cycle_id'))
                ->limit(1)])
            ->with([
                'team',
                'farm',
                'productionCycle',
                'approvalRequests' => fn ($query) => $query->where('status', ApprovalRequestStatus::Pending->value),
            ])
            ->latest('id')
            ->get()
            ->filter(fn (InvestorAgreement $agreement): bool => $user->can('viewInvestorPortal', $agreement->team));

        $activities = FarmActivity::query()->whereKey($agreements->pluck('latest_activity_id')->filter()->unique()->all())
            ->get(['id', 'activity_type', 'activity_date', 'investor_safe_summary'])->keyBy('id');

        $agreementIds = $agreements->pluck('id')->all();
        [$releasedByKey, $spentByKey, $recoveredByKey, $shareByKey] = $this->portfolioFinancialMaps($agreementIds);

        $totalsByCurrency = [];
        foreach ($agreements as $agreement) {
            $currency = $agreement->currency;
            $key = $agreement->id.':'.$currency;

            $totalsByCurrency[$currency] ??= [
                'committedMinor' => 0,
                'fundedMinor' => 0,
                'releasedMinor' => 0,
                'spentMinor' => 0,
                'capitalRecoveredMinor' => 0,
                'investorShareMinor' => 0,
            ];

            $totalsByCurrency[$currency]['committedMinor'] += $agreement->amount_committed_minor;
            $totalsByCurrency[$currency]['fundedMinor'] += $agreement->amount_funded_minor;
            $totalsByCurrency[$currency]['releasedMinor'] += $releasedByKey[$key] ?? 0;
            $totalsByCurrency[$currency]['spentMinor'] += $spentByKey[$key] ?? 0;
            $totalsByCurrency[$currency]['capitalRecoveredMinor'] += $recoveredByKey[$key] ?? 0;
            $totalsByCurrency[$currency]['investorShareMinor'] += $shareByKey[$key] ?? 0;
        }

        ksort($totalsByCurrency);

        $attention = $agreements->flatMap(fn (InvestorAgreement $agreement) => $agreement->approvalRequests
            ->filter(fn (ApprovalRequest $request): bool => $request->team_id === $agreement->team_id
                && in_array($request->getAttribute('farm_id'), [null, $agreement->farm_id], true))
            ->map(fn (ApprovalRequest $request): array => [
                'requestId' => $request->id,
                'agreementId' => $agreement->id,
                'agreementTitle' => $agreement->title,
                'farmName' => $agreement->farm->name,
                'teamSlug' => $agreement->team->slug,
                'label' => $request->request_type->label(),
                'amount' => Money::toDecimal($request->requested_amount_minor),
                'currency' => $request->currency,
                'requestedAt' => $request->requested_at->toISOString(),
            ])->all())->sortBy([['requestedAt', 'asc'], ['requestId', 'asc']])->values()->all();

        $farms = $agreements->sortBy('farm.name', SORT_NATURAL | SORT_FLAG_CASE)->groupBy('farm_id')
            ->map(function (Collection $group) use ($activities, $releasedByKey, $spentByKey, $recoveredByKey, $shareByKey): array {
                $first = $group->firstOrFail();

                return [
                    'id' => $first->farm_id,
                    'name' => $first->farm->name,
                    'farmType' => $first->farm->farm_type->value,
                    'farmTypeLabel' => $first->farm->farm_type->label(),
                    'teamSlug' => $first->team->slug,
                    'agreements' => $group->map(function (InvestorAgreement $agreement) use ($activities, $releasedByKey, $spentByKey, $recoveredByKey, $shareByKey): array {
                        $activity = $activities->get((int) $agreement->getAttribute('latest_activity_id'));
                        $key = $agreement->id.':'.$agreement->currency;
                        $pendingCount = $agreement->approvalRequests
                            ->filter(fn (ApprovalRequest $request): bool => $request->team_id === $agreement->team_id
                                && in_array($request->getAttribute('farm_id'), [null, $agreement->farm_id], true))
                            ->count();

                        return [
                            'id' => $agreement->id,
                            'title' => $agreement->title,
                            'status' => $agreement->status->value,
                            'statusLabel' => $agreement->status->label(),
                            'currency' => $agreement->currency,
                            'committed' => Money::toDecimal($agreement->amount_committed_minor),
                            'funded' => Money::toDecimal($agreement->amount_funded_minor),
                            'fundingPercent' => $agreement->amount_committed_minor > 0
                                ? (int) round(($agreement->amount_funded_minor / $agreement->amount_committed_minor) * 100)
                                : null,
                            'released' => Money::toDecimal($releasedByKey[$key] ?? 0),
                            'spent' => Money::toDecimal($spentByKey[$key] ?? 0),
                            'capitalRecovered' => Money::toDecimal($recoveredByKey[$key] ?? 0),
                            'investorShare' => Money::toDecimal($shareByKey[$key] ?? 0),
                            'productionCycleName' => $agreement->productionCycle?->name,
                            'cycleProgressPercent' => $agreement->productionCycle instanceof ProductionCycle
                                ? $this->buildInvestorCycleSnapshot->calculateProgressPercent($agreement->productionCycle)
                                : null,
                            'pendingDecisionCount' => $pendingCount,
                            'latestActivity' => $activity ? [
                                'title' => $this->sharedActivityTitle($activity),
                                'date' => $activity->activity_date->toDateString(),
                            ] : null,
                        ];
                    })->values()->all(),
                ];
            })->values()->all();

        $agreementTeamIds = $agreements->pluck('team_id')->unique()->all();
        $draftTeamIds = InvestorAgreement::query()
            ->where('investor_id', $user->id)
            ->where('status', InvestorAgreementStatus::Draft->value)
            ->pluck('team_id')
            ->unique()
            ->all();

        $pendingWorkspaces = $user->teams()
            ->wherePivot('role', TeamRole::Investor->value)
            ->whereNotIn('teams.id', $agreementTeamIds)
            ->withCount('farms')
            ->orderBy('teams.name')
            ->get()
            ->filter(fn (Team $team): bool => $user->can('viewInvestorPortal', $team))
            ->map(fn (Team $team): array => [
                'id' => $team->id,
                'name' => $team->name,
                'slug' => $team->slug,
                'farmsCount' => (int) $team->getAttribute('farms_count'),
                'hasDraftAgreement' => in_array($team->id, $draftTeamIds, true),
            ])
            ->values()
            ->all();

        return [
            'farms' => $farms,
            'pendingWorkspaces' => $pendingWorkspaces,
            'attention' => $attention,
            'summary' => [
                'farmCount' => count($farms),
                'agreementCount' => $agreements->count(),
                'activeAgreementCount' => $agreements->where('status', InvestorAgreementStatus::Active)->count(),
                'pendingDecisionCount' => count($attention),
                'totalsByCurrency' => collect($totalsByCurrency)->map(fn (array $totals, string $currency): array => [
                    'currency' => $currency,
                    'committed' => Money::toDecimal($totals['committedMinor']),
                    'funded' => Money::toDecimal($totals['fundedMinor']),
                    'fundingPercent' => $totals['committedMinor'] > 0
                        ? (int) round(($totals['fundedMinor'] / $totals['committedMinor']) * 100)
                        : null,
                    'released' => Money::toDecimal($totals['releasedMinor']),
                    'spent' => Money::toDecimal($totals['spentMinor']),
                    'capitalRecovered' => Money::toDecimal($totals['capitalRecoveredMinor']),
                    'investorShare' => Money::toDecimal($totals['investorShareMinor']),
                    'totalReturned' => Money::toDecimal($totals['capitalRecoveredMinor'] + $totals['investorShareMinor']),
                ])->values()->all(),
            ],
        ];
    }

    /**
     * @param  list<int>  $agreementIds
     * @return array{0: array<string, int>, 1: array<string, int>, 2: array<string, int>, 3: array<string, int>}
     */
    private function portfolioFinancialMaps(array $agreementIds): array
    {
        if ($agreementIds === []) {
            return [[], [], [], []];
        }

        $approved = InvestorVisibilityStatus::Approved->value;

        $releasedByKey = [];
        $phaseRows = FundingPhase::query()
            ->whereIn('investor_agreement_id', $agreementIds)
            ->where('investor_visibility_status', $approved)
            ->selectRaw('investor_agreement_id, currency, SUM(externally_released_amount_minor) as total')
            ->groupBy('investor_agreement_id', 'currency')
            ->get();
        foreach ($phaseRows as $row) {
            $releasedByKey[$row->investor_agreement_id.':'.$row->currency] = (int) $row->getAttribute('total');
        }

        $spentByKey = [];
        $expenseRows = Expense::query()
            ->whereIn('investor_agreement_id', $agreementIds)
            ->where('investor_visibility_status', $approved)
            ->selectRaw('investor_agreement_id, currency, SUM(amount_minor) as total')
            ->groupBy('investor_agreement_id', 'currency')
            ->get();
        foreach ($expenseRows as $row) {
            $spentByKey[$row->investor_agreement_id.':'.$row->currency] = (int) $row->getAttribute('total');
        }

        $recoveredByKey = [];
        $shareByKey = [];
        $distributionRows = DistributionRecord::query()
            ->whereIn('investor_agreement_id', $agreementIds)
            ->where('investor_visibility_status', $approved)
            ->selectRaw('investor_agreement_id, currency, SUM(capital_recovered_minor) as recovered_total, SUM(investor_share_minor) as share_total')
            ->groupBy('investor_agreement_id', 'currency')
            ->get();
        foreach ($distributionRows as $row) {
            $key = $row->investor_agreement_id.':'.$row->currency;
            $recoveredByKey[$key] = (int) $row->getAttribute('recovered_total');
            $shareByKey[$key] = (int) $row->getAttribute('share_total');
        }

        return [$releasedByKey, $spentByKey, $recoveredByKey, $shareByKey];
    }

    /**
     * @return Builder<InvestorAgreement>
     */
    private function visibleAgreements(User $user): Builder
    {
        return InvestorAgreement::query()->where('investor_id', $user->id)
            ->whereIn('status', [InvestorAgreementStatus::Active->value, InvestorAgreementStatus::Completed->value]);
    }

    /**
     * @return Collection<int, User>
     */
    private function investorUsers(Team $team): Collection
    {
        return $team->members()
            ->wherePivot('role', TeamRole::Investor->value)
            ->orderBy('name')
            ->get();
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
            ->orderBy('sort_order')
            ->orderBy('name')
            ->get();
    }

    /**
     * @return Collection<int, InvestorAgreement>
     */
    private function agreements(Team $team): Collection
    {
        return $team->investorAgreements()
            ->with([
                'team',
                'investor',
                'farm.productionCycles',
                'productionCycle',
                'media',
                'investorComments.author',
                'investorComments.subject' => fn (MorphTo $subject) => $subject->morphWith([
                    Expense::class => ['expenseCategory'],
                    DistributionRecord::class => ['saleRecord'],
                    HarvestRecord::class => ['commodity'],
                ]),
            ])
            ->withCount([
                'approvalRequests as pending_approvals_count' => fn (Builder $query) => $query->whereIn('status', [
                    ApprovalRequestStatus::Pending->value,
                    ApprovalRequestStatus::ClarificationRequested->value,
                ]),
            ])
            ->latest()
            ->get();
    }

    /**
     * @return array<string, mixed>
     */
    private function agreementPayload(InvestorAgreement $agreement, bool $includeInternal = false, bool $includeComments = false): array
    {
        $payload = [
            'id' => $agreement->id,
            'title' => $agreement->title,
            'investorId' => $agreement->investor_id,
            'investorName' => $agreement->investor->name,
            'investorEmail' => $agreement->investor->email,
            'farmId' => $agreement->farm_id,
            'farmName' => $agreement->farm->name,
            'farmType' => $agreement->farm->farm_type->value,
            'farmTypeLabel' => $agreement->farm->farm_type->label(),
            'productionCycleId' => $agreement->production_cycle_id,
            'productionCycleName' => $agreement->productionCycle?->name,
            'status' => $agreement->status->value,
            'statusLabel' => $agreement->status->label(),
            'currency' => $agreement->currency,
            'amountCommittedMinor' => $agreement->amount_committed_minor,
            'amountCommitted' => Money::toDecimal($agreement->amount_committed_minor),
            'amountFundedMinor' => $agreement->amount_funded_minor,
            'amountFunded' => Money::toDecimal($agreement->amount_funded_minor),
            'capitalRecoveryRule' => $agreement->capital_recovery_rule->value,
            'capitalRecoveryRuleLabel' => $agreement->capital_recovery_rule->label(),
            'investorProfitSharePercentage' => $agreement->investor_profit_share_percentage,
            'farmProfitSharePercentage' => $agreement->farm_profit_share_percentage,
            'fundingModel' => $agreement->funding_model,
            'roleResponsibilities' => $agreement->role_responsibilities,
            'publicNotes' => $agreement->public_notes,
            'internalNotes' => $includeInternal ? $agreement->internal_notes : null,
            'startsOn' => $agreement->starts_on?->toDateString(),
            'endsOn' => $agreement->ends_on?->toDateString(),
            'signedAt' => $agreement->signed_at?->toISOString(),
            'documents' => $agreement->getMedia(InvestorAgreement::DocumentsCollection)
                ->map(fn (Media $media) => $this->mediaPayload($media, $agreement->team))
                ->values(),
        ];

        if ($includeComments) {
            $payload['comments'] = $agreement->investorComments
                ->sortBy([['created_at', 'desc'], ['id', 'desc']])
                ->values()
                ->map(fn (InvestorComment $comment) => $this->commentPayload($comment, $agreement));
            $payload['pendingApprovalsCount'] = (int) ($agreement->getAttribute('pending_approvals_count') ?? 0);
        }

        return $payload;
    }

    /**
     * @param  Collection<int, FundingPhase>  $fundingPhases
     * @param  Collection<int, Expense>  $expenses
     * @param  Collection<int, SaleRecord>  $saleRecords
     * @param  Collection<int, DistributionRecord>  $distributionRecords
     * @return array<string, mixed>
     */
    private function agreementSummary(InvestorAgreement $agreement, Collection $fundingPhases, Collection $expenses, Collection $saleRecords, Collection $distributionRecords): array
    {
        $releasedMinor = (int) $fundingPhases->where('currency', $agreement->currency)->sum('externally_released_amount_minor');
        $spentMinor = (int) $expenses->where('currency', $agreement->currency)->sum('amount_minor');
        $saleNetMinor = (int) $saleRecords->where('currency', $agreement->currency)->sum('net_amount_minor');
        $capitalRecoveredMinor = (int) $distributionRecords->where('currency', $agreement->currency)->sum('capital_recovered_minor');
        $unrecoveredCapitalMinor = max(0, $agreement->amount_funded_minor - $capitalRecoveredMinor);
        $investorShareMinor = (int) $distributionRecords->where('currency', $agreement->currency)->sum('investor_share_minor');
        $farmShareMinor = (int) $distributionRecords->where('currency', $agreement->currency)->sum('farm_share_minor');

        return [
            'releasedMinor' => $releasedMinor,
            'spentMinor' => $spentMinor,
            'balanceMinor' => max(0, $releasedMinor - $spentMinor),
            'saleNetMinor' => $saleNetMinor,
            'capitalRecoveredMinor' => $capitalRecoveredMinor,
            'unrecoveredCapitalMinor' => $unrecoveredCapitalMinor,
            'investorShareMinor' => $investorShareMinor,
            'farmShareMinor' => $farmShareMinor,
            'released' => Money::toDecimal($releasedMinor),
            'spent' => Money::toDecimal($spentMinor),
            'balance' => Money::toDecimal(max(0, $releasedMinor - $spentMinor)),
            'saleNet' => Money::toDecimal($saleNetMinor),
            'capitalRecovered' => Money::toDecimal($capitalRecoveredMinor),
            'unrecoveredCapital' => Money::toDecimal($unrecoveredCapitalMinor),
            'investorShare' => Money::toDecimal($investorShareMinor),
            'farmShare' => Money::toDecimal($farmShareMinor),
        ];
    }

    /**
     * @return Collection<int, FundingPhase>
     */
    private function approvedFundingPhases(InvestorAgreement $agreement): Collection
    {
        return $agreement->fundingPhases()
            ->with('productionCycle')
            ->where('investor_visibility_status', InvestorVisibilityStatus::Approved->value)
            ->orderBy('expected_on')
            ->get();
    }

    /**
     * @param  Collection<int, FundingPhase>  $sharedPhases
     * @param  Collection<int, Expense>  $sharedExpenses
     * @return list<array{cycleId: int|null, cycleName: string|null, season: string|null, milestones: list<array{id: int, name: string, milestone: string|null, expectedOn: string|null, events: list<array<string, mixed>>}>}>
     */
    private function fundingTimeline(InvestorAgreement $agreement, Collection $sharedPhases, Collection $sharedExpenses): array
    {
        $phases = $sharedPhases->keyBy('id');
        $requests = [];

        foreach ($agreement->approvalRequests->sortBy('id') as $request) {
            if ($request->request_type !== ApprovalRequestType::FundingRelease || $request->team_id !== $agreement->team_id) {
                continue;
            }

            $subject = $request->subject;
            if ($subject instanceof FundingPhase && $subject->investor_agreement_id === $agreement->id
                && ($request->farm_id === null || $request->farm_id === $agreement->farm_id)) {
                $phases->put($subject->id, $subject);
                $requests[$subject->id] = $request;
            }
        }

        $expensesByPhase = $sharedExpenses->filter(fn (Expense $expense): bool => $expense->funding_phase_id !== null
            && $expense->team_id === $agreement->team_id && $expense->farm_id === $agreement->farm_id)
            ->sortBy('incurred_on')->groupBy('funding_phase_id');

        $groups = [];
        foreach ($phases->sortBy([['expected_on', 'asc'], ['id', 'asc']]) as $phase) {
            if ($phase->team_id !== $agreement->team_id || $phase->farm_id !== $agreement->farm_id) {
                continue;
            }

            $cycle = $phase->productionCycle ?? $agreement->productionCycle;
            if ($cycle !== null && ($cycle->team_id !== $agreement->team_id || $cycle->farm_id !== $agreement->farm_id)) {
                continue;
            }

            $cycleKey = $cycle?->id ?? 0;
            $groups[$cycleKey] ??= ['cycleId' => $cycle?->id, 'cycleName' => $cycle?->name, 'season' => $cycle?->season, 'milestones' => []];
            $groups[$cycleKey]['milestones'][] = [
                'id' => $phase->id,
                'name' => $phase->name,
                'milestone' => $phase->milestone,
                'expectedOn' => $phase->expected_on?->toDateString(),
                'events' => $this->fundingTimelineEvents($agreement, $phase, $requests[$phase->id] ?? null, $expensesByPhase->get($phase->id, collect())),
            ];
        }

        return array_values($groups);
    }

    /**
     * @param  iterable<Expense>  $expenses
     * @return list<array{id: string, label: string, detail: string|null, date: string|null, amount: string|null, currency: string, files: list<array<string, mixed>>}>
     */
    private function fundingTimelineEvents(InvestorAgreement $agreement, FundingPhase $phase, ?ApprovalRequest $request, iterable $expenses): array
    {
        $events = [];

        if ($request !== null) {
            $canDownloadEvidence = in_array($request->status, [ApprovalRequestStatus::Pending, ApprovalRequestStatus::Approved, ApprovalRequestStatus::ClarificationRequested], true);
            $events[] = [
                'id' => 'request', 'label' => 'Funding requested', 'detail' => null,
                'date' => $request->requested_at->toISOString(), 'amount' => Money::toDecimal($request->requested_amount_minor), 'currency' => $request->currency,
                'files' => $canDownloadEvidence ? $phase->getMedia(FundingPhase::EvidenceCollection)
                    ->map(fn (Media $media) => $this->mediaPayload($media, $agreement->team))->values()->all() : [],
            ];

            $events[] = [
                'id' => 'decision', 'label' => $request->status === ApprovalRequestStatus::Pending ? 'Awaiting investor decision' : $request->status->label(),
                'detail' => null, 'date' => $request->decided_at?->toISOString(), 'currency' => $request->currency,
                'amount' => $request->status === ApprovalRequestStatus::Approved && $request->approved_amount_minor !== null
                    ? Money::toDecimal($request->approved_amount_minor) : null,
                'files' => [],
            ];
        }

        if ($phase->investor_visibility_status === InvestorVisibilityStatus::Approved && $phase->externally_released_amount_minor > 0) {
            $events[] = [
                'id' => 'release', 'label' => 'Release recorded', 'detail' => null, 'date' => $phase->released_on?->toDateString(),
                'amount' => Money::toDecimal($phase->externally_released_amount_minor), 'currency' => $phase->currency, 'files' => [],
            ];
        }

        foreach ($expenses as $expense) {
            $events[] = [
                'id' => 'expense-'.$expense->id, 'label' => 'Expense recorded',
                'detail' => $expense->farmActivity?->investor_safe_summary ?: $expense->description,
                'date' => $expense->incurred_on->toDateString(), 'amount' => Money::toDecimal($expense->amount_minor), 'currency' => $expense->currency,
                'files' => $expense->getMedia(Expense::ReceiptsCollection)
                    ->map(fn (Media $media) => $this->mediaPayload($media, $agreement->team))->values()->all(),
            ];
        }

        return $events;
    }

    /**
     * @return Collection<int, Expense>
     */
    private function approvedExpenses(InvestorAgreement $agreement): Collection
    {
        return $agreement->expenses()
            ->with(['expenseCategory', 'farmActivity', 'media'])
            ->where('investor_visibility_status', InvestorVisibilityStatus::Approved->value)
            ->latest('incurred_on')
            ->get();
    }

    /**
     * @return Collection<int, ExternalTransfer>
     */
    private function approvedExternalTransfers(InvestorAgreement $agreement): Collection
    {
        return $agreement->externalTransfers()
            ->with('media')
            ->where('investor_visibility_status', InvestorVisibilityStatus::Approved->value)
            ->latest('transferred_on')
            ->get();
    }

    /**
     * @return Collection<int, HarvestRecord>
     */
    private function approvedHarvestRecords(InvestorAgreement $agreement): Collection
    {
        return $agreement->harvestRecords()
            ->with(['commodity', 'media'])
            ->where('investor_visibility_status', InvestorVisibilityStatus::Approved->value)
            ->latest('harvested_on')
            ->get();
    }

    /**
     * @return Collection<int, SaleRecord>
     */
    private function approvedSaleRecords(InvestorAgreement $agreement): Collection
    {
        return $agreement->saleRecords()
            ->with(['commodity', 'media', 'distributionRecord'])
            ->where(function ($query): void {
                $query->where('investor_visibility_status', InvestorVisibilityStatus::Approved->value)
                    ->orWhereHas('distributionRecord', fn ($query) => $query->where('investor_visibility_status', InvestorVisibilityStatus::Approved->value));
            })
            ->latest('sold_on')
            ->get();
    }

    /**
     * @return Collection<int, DistributionRecord>
     */
    private function approvedDistributionRecords(InvestorAgreement $agreement): Collection
    {
        return $agreement->distributionRecords()
            ->with('saleRecord')
            ->where('investor_visibility_status', InvestorVisibilityStatus::Approved->value)
            ->latest('calculated_at')
            ->get();
    }

    /**
     * @return \Illuminate\Support\Collection<int, array{id: int, text: string, html: string, publishedAt: string}>
     */
    private function publishedAiSummaries(InvestorAgreement $agreement): \Illuminate\Support\Collection
    {
        $eligibilityBySnapshot = [];

        return $this->investorSummaryEligibility->publishedFor($agreement)
            ->get()
            ->filter(function (AiSummary $summary) use ($agreement, &$eligibilityBySnapshot): bool {
                $key = serialize([$summary->generation_context, $summary->source_snapshot]);

                return $eligibilityBySnapshot[$key] ??= $this->investorSummaryEligibility->isCurrent($summary, $agreement);
            })
            ->map(fn (AiSummary $summary): array => [
                'id' => $summary->id,
                'text' => $summary->final_text ?? '',
                'html' => SummaryMarkdown::render($summary->final_text) ?? '',
                'publishedAt' => (string) Carbon::parse($summary->published_at)->toISOString(),
            ])->values();
    }

    /**
     * @return Collection<int, FarmActivity>
     */
    private function approvedActivities(InvestorAgreement $agreement): Collection
    {
        return $this->sharedActivities()
            ->where('team_id', $agreement->team_id)
            ->where('farm_id', $agreement->farm_id)
            ->when($agreement->production_cycle_id, fn ($query) => $query->where('production_cycle_id', $agreement->production_cycle_id))
            ->with('media')
            ->limit(20)
            ->get();
    }

    /**
     * @return Builder<FarmActivity>
     */
    private function sharedActivities(): Builder
    {
        return FarmActivity::query()
            ->where(fn (Builder $query) => $query->whereNotNull('investor_safe_summary')
                ->orWhereHas('media', fn (Builder $media) => $media
                    ->where('collection_name', FarmActivity::EvidenceCollection)
                    ->where('custom_properties->visibility', 'investor_visible')
                    ->whereIn('mime_type', FarmActivity::InvestorPhotoMimeTypes)))
            ->latest('activity_date')
            ->latest('id');
    }

    private function sharedActivityTitle(FarmActivity $activity): string
    {
        return $activity->investor_safe_summary === null ? 'Shared field photos' : $activity->activity_type;
    }

    /**
     * @return Collection<int, FarmTask>
     */
    private function approvedTasks(InvestorAgreement $agreement): Collection
    {
        return FarmTask::query()
            ->where('team_id', $agreement->team_id)
            ->where('farm_id', $agreement->farm_id)
            ->when($agreement->production_cycle_id, fn ($query) => $query->where('production_cycle_id', $agreement->production_cycle_id))
            ->where('investor_visible', true)
            ->latest('due_on')
            ->limit(20)
            ->get();
    }

    /**
     * @return Collection<int, ProductionPlanChange>
     */
    private function approvedPlanChanges(InvestorAgreement $agreement): Collection
    {
        return ProductionPlanChange::query()
            ->where('team_id', $agreement->team_id)
            ->where('investor_agreement_id', $agreement->id)
            ->where('investor_visibility_status', InvestorVisibilityStatus::Approved->value)
            ->latest()
            ->get();
    }

    /**
     * @return array<string, mixed>
     */
    private function approvalRequestPayload(ApprovalRequest $approvalRequest, ?User $requester = null): array
    {
        $subject = $approvalRequest->subject;

        return [
            'id' => $approvalRequest->id,
            'investorAgreementId' => $approvalRequest->investor_agreement_id,
            'agreementTitle' => $approvalRequest->investorAgreement->title,
            'farmName' => $approvalRequest->investorAgreement->farm->name,
            'investorName' => $approvalRequest->investorAgreement->investor->name,
            'requestType' => $approvalRequest->request_type->value,
            'requestTypeLabel' => $approvalRequest->request_type->label(),
            'triggerType' => $approvalRequest->trigger_type->value,
            'triggerTypeLabel' => $approvalRequest->trigger_type->label(),
            'status' => $approvalRequest->status->value,
            'statusLabel' => $approvalRequest->status->label(),
            'requestedAmount' => Money::toDecimal($approvalRequest->requested_amount_minor),
            'approvedAmount' => $approvalRequest->approved_amount_minor === null ? null : Money::toDecimal($approvalRequest->approved_amount_minor),
            'currency' => $approvalRequest->currency,
            'subjectLabel' => $this->subjectLabel($subject),
            'expenseDescription' => $subject instanceof Expense
                && $subject->team_id === $approvalRequest->team_id
                && $subject->investor_agreement_id === $approvalRequest->investor_agreement_id
                ? $subject->description : null,
            'milestone' => $subject instanceof FundingPhase && $subject->team_id === $approvalRequest->team_id
                && $subject->investor_agreement_id === $approvalRequest->investor_agreement_id ? $subject->milestone : null,
            'expectedOn' => $subject instanceof FundingPhase && $subject->team_id === $approvalRequest->team_id
                && $subject->investor_agreement_id === $approvalRequest->investor_agreement_id ? $subject->expected_on?->toDateString() : null,
            'milestoneEvidence' => $subject instanceof FundingPhase && $subject->team_id === $approvalRequest->team_id
                && $subject->investor_agreement_id === $approvalRequest->investor_agreement_id
                ? $subject->getMedia(FundingPhase::EvidenceCollection)->map(fn (Media $media) => $this->mediaPayload($media, $approvalRequest->investorAgreement->team))->values() : collect(),
            'requesterComment' => $approvalRequest->requester_comment,
            'decisionComment' => $approvalRequest->decision_comment,
            'aiRiskAssessment' => $approvalRequest->ai_risk_assessment,
            'reviewToken' => $approvalRequest->reviewToken(),
            'editableFundingPhaseId' => $requester !== null && $requester->can('manageFinance', $approvalRequest->investorAgreement->team)
                && $approvalRequest->request_type === ApprovalRequestType::FundingRelease && $subject instanceof FundingPhase
                && $subject->team_id === $approvalRequest->team_id && $subject->investor_agreement_id === $approvalRequest->investor_agreement_id
                && UpdateFundingRequest::isEditable($subject, $approvalRequest) ? $subject->id : null,
            'canReplyToClarification' => $requester !== null
                && $approvalRequest->status === ApprovalRequestStatus::ClarificationRequested
                && ReplyToClarification::canReply($requester, $approvalRequest->investorAgreement->team),
            'clarificationReplies' => $approvalRequest->clarificationReplies
                ->where('team_id', $approvalRequest->team_id)
                ->where('investor_agreement_id', $approvalRequest->investor_agreement_id)
                ->sortBy('id')
                ->values()
                ->map(fn (InvestorComment $comment) => [
                    'id' => $comment->id,
                    'authorName' => $comment->author?->name,
                    'body' => $comment->body,
                    'createdAt' => $comment->created_at?->toISOString(),
                ]),
            'requestedAt' => $approvalRequest->requested_at->toISOString(),
            'decidedAt' => $approvalRequest->decided_at?->toISOString(),
        ];
    }

    /**
     * @return array<string, mixed>
     */
    private function expensePayload(Expense $expense, InvestorAgreement $agreement): array
    {
        return [
            'id' => $expense->id,
            'incurredOn' => $expense->incurred_on->toDateString(),
            'categoryName' => $expense->expenseCategory->name,
            'description' => $expense->farmActivity?->investor_safe_summary ?: $expense->description,
            'amount' => Money::toDecimal($expense->amount_minor),
            'currency' => $expense->currency,
            'status' => $expense->status->value,
            'receipts' => $expense->getMedia(Expense::ReceiptsCollection)
                ->map(fn (Media $media) => $this->mediaPayload($media, $agreement->team))
                ->values(),
        ];
    }

    /**
     * @return array<string, mixed>
     */
    private function externalTransferPayload(ExternalTransfer $transfer, InvestorAgreement $agreement): array
    {
        return [
            'id' => $transfer->id,
            'direction' => $transfer->direction->value,
            'transferType' => $transfer->transfer_type,
            'status' => $transfer->status->value,
            'amount' => Money::toDecimal($transfer->amount_minor),
            'currency' => $transfer->currency,
            'transferredOn' => $transfer->transferred_on->toDateString(),
            'proof' => $transfer->getMedia(ExternalTransfer::ProofCollection)
                ->map(fn (Media $media) => $this->mediaPayload($media, $agreement->team))
                ->values(),
        ];
    }

    /**
     * @return array<string, mixed>
     */
    private function harvestPayload(HarvestRecord $harvest, InvestorAgreement $agreement): array
    {
        return [
            'id' => $harvest->id,
            'harvestedOn' => $harvest->harvested_on->toDateString(),
            'commodityName' => $harvest->commodity->name,
            'stage' => $harvest->stage->value,
            'stageLabel' => $harvest->stage->label(),
            'quantity' => $harvest->quantity,
            'quantityUnit' => $harvest->quantity_unit,
            'qualityNotes' => $harvest->quality_notes,
            'status' => $harvest->status->value,
            'statusLabel' => $harvest->status->label(),
            'evidence' => $harvest->getMedia(HarvestRecord::EvidenceCollection)
                ->map(fn (Media $media) => $this->mediaPayload($media, $agreement->team))
                ->values(),
        ];
    }

    /**
     * @return array<string, mixed>
     */
    private function salePayload(SaleRecord $sale, InvestorAgreement $agreement): array
    {
        return [
            'id' => $sale->id,
            'soldOn' => $sale->sold_on->toDateString(),
            'buyerName' => $sale->buyer_name,
            'commodityName' => $sale->commodity->name,
            'quantity' => $sale->quantity,
            'quantityUnit' => $sale->quantity_unit,
            'grossAmount' => Money::toDecimal($sale->gross_amount_minor),
            'deductionAmount' => Money::toDecimal($sale->deduction_amount_minor),
            'netAmount' => Money::toDecimal($sale->net_amount_minor),
            'currency' => $sale->currency,
            'paymentStatus' => $sale->payment_status->value,
            'paymentStatusLabel' => $sale->payment_status->label(),
            'evidence' => $sale->getMedia(SaleRecord::EvidenceCollection)
                ->map(fn (Media $media) => $this->mediaPayload($media, $agreement->team))
                ->values(),
        ];
    }

    /**
     * @return array<string, mixed>
     */
    private function distributionPayload(DistributionRecord $distribution): array
    {
        return [
            'id' => $distribution->id,
            'saleRecordId' => $distribution->sale_record_id,
            'buyerName' => $distribution->saleRecord->buyer_name,
            'saleNetAmount' => Money::toDecimal($distribution->sale_net_amount_minor),
            'capitalRecovered' => Money::toDecimal($distribution->capital_recovered_minor),
            'unrecoveredCapital' => Money::toDecimal($distribution->unrecovered_capital_minor),
            'netProfit' => Money::toDecimal($distribution->net_profit_minor),
            'investorShare' => Money::toDecimal($distribution->investor_share_minor),
            'farmShare' => Money::toDecimal($distribution->farm_share_minor),
            'currency' => $distribution->currency,
            'status' => $distribution->status->value,
            'statusLabel' => $distribution->status->label(),
            'calculatedAt' => $distribution->calculated_at->toISOString(),
        ];
    }

    /**
     * @return array<string, mixed>
     */
    private function activityPayload(FarmActivity $activity, InvestorAgreement $agreement): array
    {
        return [
            'id' => $activity->id,
            'activityDate' => $activity->activity_date->toDateString(),
            'activityType' => $this->sharedActivityTitle($activity),
            'summary' => $activity->investor_safe_summary,
            'status' => $activity->status->value,
            'evidence' => $activity->getMedia(FarmActivity::EvidenceCollection)
                ->filter(fn (Media $media): bool => $activity->sharesEvidenceWithInvestors($media))
                ->map(fn (Media $media): array => [
                    ...$this->mediaPayload($media, $agreement->team),
                    'thumbnailUrl' => in_array($media->mime_type, FarmActivity::InvestorPhotoMimeTypes, true)
                        ? route('investor-evidence.show', [$agreement->team, $media, 'thumb' => 1])
                        : null,
                    'previewUrl' => in_array($media->mime_type, FarmActivity::InvestorPhotoMimeTypes, true)
                        ? route('investor-evidence.show', [$agreement->team, $media, 'preview' => 1])
                        : null,
                ])
                ->values(),
            'agreementId' => $agreement->id,
        ];
    }

    /**
     * @return array<string, mixed>
     */
    private function taskPayload(FarmTask $task): array
    {
        return [
            'id' => $task->id,
            'title' => $task->title,
            'activityType' => $task->activity_type,
            'status' => $task->status->value,
            'dueOn' => $task->due_on?->toDateString(),
            'nextActivity' => $task->description,
        ];
    }

    /**
     * @return array<string, mixed>
     */
    private function planChangePayload(ProductionPlanChange $change): array
    {
        return [
            'id' => $change->id,
            'changeType' => $change->change_type->value,
            'reason' => $change->reason,
            'impact' => $change->impact,
            'summary' => $change->investor_safe_summary,
            'createdAt' => $change->created_at?->toISOString(),
        ];
    }

    /**
     * @return array<string, mixed>
     */
    private function commentPayload(InvestorComment $comment, InvestorAgreement $agreement): array
    {
        return [
            'id' => $comment->id,
            'authorId' => $comment->author_id,
            'authorName' => $comment->author->name,
            'isInvestor' => $comment->author_id === $agreement->investor_id,
            'body' => $comment->body,
            'subjectLabel' => $this->subjectLabel($comment->subject),
            'createdAt' => $comment->created_at?->toISOString(),
        ];
    }

    /**
     * @return array{id: int, name: string, email: string}
     */
    private function userPayload(User $user): array
    {
        return [
            'id' => $user->id,
            'name' => $user->name,
            'email' => $user->email,
        ];
    }

    /**
     * @return array<string, mixed>
     */
    private function farmPayload(Farm $farm): array
    {
        return [
            'id' => $farm->id,
            'name' => $farm->name,
            'farmType' => $farm->farm_type->value,
            'productionCycles' => $farm->productionCycles->map(fn ($cycle) => [
                'id' => $cycle->id,
                'name' => $cycle->name,
            ])->values(),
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
            'requiresInvestorApproval' => $category->requires_investor_approval,
        ];
    }

    /**
     * @return array<string, mixed>
     */
    private function mediaPayload(Media $media, Team $team): array
    {
        return [
            'id' => $media->id,
            'fileName' => $media->file_name,
            'name' => $media->name,
            'mimeType' => $media->mime_type,
            'size' => $media->size,
            'caption' => $media->getCustomProperty('caption'),
            'aiVerification' => $media->getCustomProperty('ai_verification'),
            'downloadUrl' => route('investor-evidence.show', [$team, $media]),
        ];
    }

    private function subjectLabel(?Model $subject): string
    {
        return match (true) {
            $subject === null => 'General agreement',
            $subject instanceof Expense => $subject->expenseCategory?->name ?? 'Expense',
            $subject instanceof FundingPhase => $subject->name,
            $subject instanceof ExternalTransfer => $subject->transfer_type,
            $subject instanceof FarmActivity => $this->sharedActivityTitle($subject),
            $subject instanceof FarmTask => $subject->title,
            $subject instanceof ProductionPlanChange => $subject->change_type->label(),
            $subject instanceof DistributionRecord => 'Distribution for '.$subject->saleRecord?->buyer_name,
            $subject instanceof SaleRecord => 'Sale to '.$subject->buyer_name,
            $subject instanceof HarvestRecord => $subject->commodity?->name.' harvest',
            $subject instanceof ApprovalRequest => $subject->request_type->label(),
            default => 'Record',
        };
    }

    /**
     * @return array<string, mixed>
     */
    private function options(): array
    {
        return [
            'agreementStatuses' => InvestorAgreementStatus::options(),
            'capitalRecoveryRules' => CapitalRecoveryRule::options(),
            'approvalRequestStatuses' => ApprovalRequestStatus::options(),
            'approvalRequestTypes' => ApprovalRequestType::options(),
            'approvalTriggerTypes' => ApprovalTriggerType::options(),
            'investorVisibilityStatuses' => InvestorVisibilityStatus::options(),
        ];
    }
}
