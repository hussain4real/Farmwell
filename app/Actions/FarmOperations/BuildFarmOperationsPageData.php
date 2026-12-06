<?php

namespace App\Actions\FarmOperations;

use App\Actions\Finance\BuildFinancePageData;
use App\Actions\Finance\ResolveTeamFinanceCurrency;
use App\Actions\Harvests\BuildHarvestPageData;
use App\Enums\CommodityRole;
use App\Enums\CropGrowthStage;
use App\Enums\EnterpriseSubtype;
use App\Enums\FarmActivityStatus;
use App\Enums\FarmTaskStatus;
use App\Enums\FarmType;
use App\Enums\HealthEventStatus;
use App\Enums\InvestorAgreementStatus;
use App\Enums\InvestorVisibilityStatus;
use App\Enums\PestPressure;
use App\Enums\ProductionCycleStatus;
use App\Enums\ProductionLogDomain;
use App\Enums\ProductionPlanChangeType;
use App\Enums\ProductionUnitType;
use App\Enums\WhatsappIntakeStatus;
use App\Models\Commodity;
use App\Models\Farm;
use App\Models\FarmActivity;
use App\Models\FarmTask;
use App\Models\InventoryItem;
use App\Models\InvestorAgreement;
use App\Models\ProductionCycle;
use App\Models\ProductionPlanChange;
use App\Models\ProductionUnit;
use App\Models\Team;
use App\Models\User;
use App\Models\WhatsappIntake;
use Illuminate\Database\Eloquent\Collection;
use Illuminate\Database\Eloquent\Relations\HasMany;
use Illuminate\Database\Eloquent\Relations\Pivot;
use Illuminate\Http\Request;
use Inertia\Inertia;
use Spatie\MediaLibrary\MediaCollections\Models\Media;

class BuildFarmOperationsPageData
{
    private const array ClosedTaskStatuses = [FarmTaskStatus::Completed, FarmTaskStatus::Cancelled];

    public function __construct(
        private BuildDailyOperationalReminders $buildDailyOperationalReminders,
        private BuildFinancePageData $financePageData,
        private BuildHarvestPageData $harvestPageData,
        private ResolveTeamFinanceCurrency $resolveTeamFinanceCurrency,
    ) {
        //
    }

    /**
     * Build the high-level farm operating dashboard payload.
     *
     * @return array<string, mixed>
     */
    public function dashboard(Team $team, User $user): array
    {
        $inventory = null;
        $loadInventory = function () use ($team, &$inventory): Collection {
            return $inventory ??= $team->inventoryItems()
                ->where('is_active', true)
                ->orderBy('name')
                ->get();
        };
        $canViewFinance = $user->can('viewFinance', $team);

        return [
            'permissions' => fn () => $user->toTeamPermissions($team),
            'stats' => fn () => $this->stats($team),
            'farmHighlights' => fn () => $this->dashboardFarmHighlights($team),
            'alerts' => Inertia::defer(fn () => $this->dashboardAlerts($team, $loadInventory()), 'dashboard-operations'),
            'quickLogInventory' => Inertia::defer(fn () => $loadInventory()->map(fn (InventoryItem $item): array => [
                'id' => $item->id,
                'farmId' => $item->farm_id,
                'name' => $item->name,
                'category' => $item->category->value,
                'unit' => $item->unit,
                'currentQuantity' => $item->current_quantity,
            ])->values(), 'dashboard-operations'),
            'quickLogOptions' => [
                'cropGrowthStages' => CropGrowthStage::options(),
                'pestPressures' => PestPressure::options(),
            ],
            'latestActivities' => Inertia::optional(fn () => $this->latestActivities($team, 4)->map(fn (FarmActivity $activity) => $this->activityPayload($activity, $team))),
            'upcomingTasks' => Inertia::optional(fn () => $this->upcomingTasks($team, 5)->map(fn (FarmTask $task) => $this->taskPayload($task))),
            'financeSummary' => $canViewFinance ? Inertia::defer(fn () => $this->financePageData->dashboardSummary($team), 'dashboard-finance') : null,
            'harvestSummary' => $canViewFinance ? Inertia::defer(fn () => $this->harvestPageData->dashboardSummary($team), 'dashboard-finance') : null,
        ];
    }

    /**
     * @return list<array<string, mixed>>
     */
    private function dashboardFarmHighlights(Team $team): array
    {
        return $team->farms()
            ->with([
                'productionUnits' => fn ($query) => $query->orderBy('name'),
                'productionCycles' => fn ($query) => $query
                    ->whereIn('status', [ProductionCycleStatus::Active->value, ProductionCycleStatus::Planned->value])
                    ->latest(),
            ])
            ->withCount(['productionUnits', 'productionCycles'])
            ->orderBy('name')
            ->limit(6)
            ->get()
            ->map(fn (Farm $farm) => [
                'id' => $farm->id,
                'name' => $farm->name,
                'farmType' => $farm->farm_type->value,
                'farmTypeLabel' => $farm->farm_type->label(),
                'domain' => ProductionLogDomain::fromFarmType($farm->farm_type)->value,
                'location' => $farm->location,
                'status' => $farm->status,
                'productionUnitsCount' => $farm->production_units_count,
                'productionCyclesCount' => $farm->production_cycles_count,
                'liveStockTotal' => (int) $farm->productionCycles->sum(fn (ProductionCycle $cycle): int => $cycle->current_stock_count ?? 0),
                'productionUnits' => $farm->productionUnits->map(fn (ProductionUnit $unit) => [
                    'id' => $unit->id,
                    'name' => $unit->name,
                ])->values()->all(),
                'activeCycles' => $farm->productionCycles->map(fn (ProductionCycle $cycle) => [
                    'id' => $cycle->id,
                    'name' => $cycle->name,
                    'status' => $cycle->status->value,
                    'statusLabel' => $cycle->status->label(),
                    'currentStockCount' => $cycle->current_stock_count,
                    'currentGrowthStage' => $cycle->current_growth_stage?->value,
                    'currentGrowthStageLabel' => $cycle->current_growth_stage?->label(),
                ])->values()->all(),
            ])->values()->all();
    }

    /**
     * @param  Collection<int, InventoryItem>  $inventory
     * @return array<string, mixed>
     */
    private function dashboardAlerts(Team $team, Collection $inventory): array
    {
        $lowStockItems = $inventory->filter(fn (InventoryItem $item): bool => $item->isLowStock())->values();

        $dueHealthCount = $team->healthEvents()
            ->where('status', HealthEventStatus::Scheduled->value)
            ->whereDate('scheduled_on', '<=', now()->addDays(7)->toDateString())
            ->count();

        $reminders = $this->buildDailyOperationalReminders->handle($team);

        return [
            'overdueTasks' => $reminders['overdueTasksCount'],
            'lowStockCount' => $lowStockItems->count(),
            'lowStockNames' => $lowStockItems->take(4)->map(fn (InventoryItem $item): array => [
                'id' => $item->id,
                'name' => $item->name,
                'currentQuantity' => $item->current_quantity,
                'unit' => $item->unit,
            ])->values(),
            'upcomingHealthCount' => min($dueHealthCount, 6),
            'activeWithdrawals' => count($reminders['activeWithdrawals']),
            'waterQualityAlertCount' => count($reminders['waterQualityAlerts']),
            'whatsappDigestText' => $reminders['hasAlerts'] ? $reminders['whatsappText'] : null,
        ];
    }

    /**
     * Build the farm operations page payload.
     *
     * @return array<string, mixed>
     */
    public function farmOperations(Team $team, User $user): array
    {
        $farms = $this->farms($team);
        $commodities = $this->commodities($team);

        return [
            'permissions' => $user->toTeamPermissions($team),
            'stats' => [
                'farms' => $farms->count(),
                'productionUnits' => $farms->sum('production_units_count'),
                'productionCycles' => $farms->sum('production_cycles_count'),
                'commodities' => $commodities->count(),
                'activities' => $team->farmActivities()->count(),
                'openTasks' => $this->openTaskCount($team),
                'pendingIntakes' => $this->pendingIntakeCount($team),
            ],
            'farms' => $farms->map(fn (Farm $farm) => $this->farmPayload($farm)),
            'commodities' => $commodities->map(fn (Commodity $commodity) => $this->commodityPayload($commodity)),
            'investorAgreements' => $this->investorAgreements($team)->map(fn (InvestorAgreement $agreement) => $this->investorAgreementPayload($agreement)),
            'latestPlanChanges' => $this->latestPlanChanges($team)->map(fn (ProductionPlanChange $planChange) => $this->planChangePayload($planChange)),
            'options' => [
                'farmTypes' => FarmType::options(),
                'enterpriseSubtypes' => EnterpriseSubtype::options(),
                'cropGrowthStages' => CropGrowthStage::options(),
                'productionUnitTypes' => ProductionUnitType::options(),
                'productionCycleStatuses' => ProductionCycleStatus::options(),
                'commodityRoles' => CommodityRole::options(),
                'planChangeTypes' => ProductionPlanChangeType::options(),
                'investorVisibilityStatuses' => InvestorVisibilityStatus::options(),
            ],
        ];
    }

    /**
     * Build the field diary page payload.
     *
     * @return array<string, mixed>
     */
    public function fieldDiary(Team $team, User $user): array
    {
        return [
            'currency' => fn () => $this->resolveTeamFinanceCurrency->handle($team),
            'permissions' => fn () => $user->toTeamPermissions($team),
            'farmFilters' => fn () => $team->farms()->orderBy('name')->get(['id', 'name']),
            'farms' => Inertia::defer(fn () => $team->farms()
                ->with([
                    'productionUnits' => fn ($units) => $units->select('id', 'farm_id', 'name')->orderBy('name'),
                    'productionCycles' => fn ($cycles) => $cycles->select('id', 'farm_id', 'name')->latest(),
                ])
                ->orderBy('name')
                ->get(['id', 'name'])
                ->map(fn (Farm $farm): array => [
                    'id' => $farm->id,
                    'name' => $farm->name,
                    'productionUnits' => $farm->productionUnits->map(fn (ProductionUnit $unit) => $unit->only(['id', 'name'])),
                    'productionCycles' => $farm->productionCycles->map(fn (ProductionCycle $cycle) => $cycle->only(['id', 'name'])),
                ]), 'field-diary-form'),
            'commodities' => Inertia::defer(fn () => $team->commodities()->orderBy('name')->get(['id', 'name'])->map(fn (Commodity $commodity) => $commodity->only(['id', 'name'])), 'field-diary-form'),
            'latestActivities' => function () use ($team) {
                $payload = fn (FarmActivity $activity): array => $this->activityPayload($activity, $team);

                if (! request()->attributes->getBoolean('farmwell_assistant_query')) {
                    return $this->latestActivities($team, 12)->map($payload);
                }

                $search = request()->string('search')->toString();
                $pattern = '%'.$search.'%';

                return $this->activityRecords($team)
                    ->when($search !== '', fn ($activities) => $activities->where(fn ($records) => $records
                        ->whereLike('activity_type', $pattern)->orWhereLike('description', $pattern)))
                    ->paginate(request()->integer('limit', 10))->through($payload);
            },
            'options' => [
                'activityStatuses' => FarmActivityStatus::options(),
                'evidenceVisibilities' => $this->evidenceVisibilityOptions(),
            ],
        ];
    }

    /**
     * Build the task calendar page payload.
     *
     * @return array<string, mixed>
     */
    public function taskCalendar(Team $team, User $user, Request $request): array
    {
        $linkedTaskId = $request->integer('task');
        $farmId = max(0, $request->integer('farm'));
        $status = $request->enum('status', FarmTaskStatus::class);
        $filter = $status?->value ?? ($request->query('status') === 'overdue' ? 'overdue' : 'open');
        $today = today()->toDateString();

        return [
            'permissions' => $user->toTeamPermissions($team),
            'farms' => fn () => $this->farms($team)->map(fn (Farm $farm) => $this->farmPayload($farm)),
            'upcomingTasks' => Inertia::optional(function () use ($team, $request, $linkedTaskId) {
                $search = $request->string('search')->toString();
                $pattern = '%'.$search.'%';

                return $this->taskRecords($team, $linkedTaskId)
                    ->when($search !== '', fn ($tasks) => $tasks->where(fn ($records) => $records
                        ->whereLike('title', $pattern)
                        ->orWhereLike('activity_type', $pattern)
                        ->orWhereLike('description', $pattern)))
                    ->paginate($request->integer('limit', 10))
                    ->through(fn (FarmTask $task): array => $this->taskPayload($task));
            }),
            'tasks' => function () use ($team, $linkedTaskId, $farmId, $status, $filter, $today) {
                $tasks = $this->taskRecords($team, status: $status)
                    ->when($farmId > 0, fn ($query) => $query->where('farm_id', $farmId))
                    ->when($filter === 'overdue', fn ($query) => $query->where('due_on', '<', $today))
                    ->simplePaginate(25)
                    ->appends([
                        'farm' => $farmId > 0 ? $farmId : null,
                        'status' => $filter !== 'open' ? $filter : null,
                    ]);

                if ($linkedTaskId > 0 && $farmId === 0 && $filter === 'open' && ! $tasks->getCollection()->contains($linkedTaskId)) {
                    $linked = $this->taskRecords($team, $linkedTaskId)->first();
                    if ($linked !== null) {
                        $tasks->getCollection()->prepend($linked);
                    }
                }

                return $tasks->through(fn (FarmTask $task): array => $this->taskPayload($task));
            },
            'filters' => ['farm' => $farmId, 'status' => $filter],
            'taskCounts' => function () use ($team, $today): array {
                $counts = $team->farmTasks()->whereNotIn('status', self::ClosedTaskStatuses)
                    ->toBase()
                    ->selectRaw('count(*) as open, count(case when due_on < ? then 1 end) as overdue, count(case when status = ? then 1 end) as delayed', [
                        $today, FarmTaskStatus::Delayed->value,
                    ])->first();

                return [
                    'open' => (int) ($counts->open ?? 0),
                    'overdue' => (int) ($counts->overdue ?? 0),
                    'delayed' => (int) ($counts->delayed ?? 0),
                ];
            },
            'today' => $today,
            'assignees' => fn () => $user->can('manageFieldWork', $team)
                ? $team->members()->orderBy('name')->get(['users.id', 'users.name'])
                    ->filter(fn (User $member): bool => $member->can('viewFieldWork', $team))
                    ->map(fn (User $member): array => ['id' => $member->id, 'name' => $member->name])
                    ->values()
                : [],
            'options' => [
                'taskStatuses' => FarmTaskStatus::options(),
            ],
        ];
    }

    /**
     * Build the WhatsApp intake review page payload.
     *
     * @return array<string, mixed>
     */
    public function whatsappIntake(Team $team, User $user): array
    {
        return [
            'permissions' => $user->toTeamPermissions($team),
            'farms' => $this->farms($team)->map(fn (Farm $farm) => $this->farmPayload($farm)),
            'commodities' => $this->commodities($team)->map(fn (Commodity $commodity) => $this->commodityPayload($commodity)),
            'pendingIntakes' => $this->pendingIntakes($team, 20)->map(fn (WhatsappIntake $intake) => $this->intakePayload($intake, $team)),
            'options' => [
                'whatsappIntakeStatuses' => WhatsappIntakeStatus::options(),
            ],
        ];
    }

    /**
     * @return array<string, int>
     */
    private function stats(Team $team): array
    {
        $counts = Team::query()->whereKey($team->id)->select('id')->withCount([
            'farms',
            'productionUnits',
            'productionCycles',
            'commodities',
            'farmActivities',
            'farmTasks as open_tasks_count' => fn ($query) => $query
                ->whereNotIn('status', [FarmTaskStatus::Completed->value, FarmTaskStatus::Cancelled->value]),
            'whatsappIntakes as pending_intakes_count' => fn ($query) => $query
                ->where('review_status', WhatsappIntakeStatus::Pending->value),
        ])->toBase()->first();

        return [
            'farms' => (int) $counts?->farms_count,
            'productionUnits' => (int) $counts?->production_units_count,
            'productionCycles' => (int) $counts?->production_cycles_count,
            'commodities' => (int) $counts?->commodities_count,
            'activities' => (int) $counts?->farm_activities_count,
            'openTasks' => (int) $counts?->open_tasks_count,
            'pendingIntakes' => (int) $counts?->pending_intakes_count,
        ];
    }

    private function openTaskCount(Team $team): int
    {
        return $team->farmTasks()
            ->whereNotIn('status', [FarmTaskStatus::Completed->value, FarmTaskStatus::Cancelled->value])
            ->count();
    }

    private function pendingIntakeCount(Team $team): int
    {
        return $team->whatsappIntakes()
            ->where('review_status', WhatsappIntakeStatus::Pending->value)
            ->count();
    }

    /**
     * @return Collection<int, Farm>
     */
    private function farms(Team $team): Collection
    {
        return $team->farms()
            ->with([
                'productionUnits' => fn ($query) => $query->orderBy('name'),
                'productionCycles' => fn ($query) => $query
                    ->with(['productionUnits', 'commodities'])
                    ->latest(),
            ])
            ->withCount(['productionUnits', 'productionCycles'])
            ->orderBy('name')
            ->get();
    }

    /**
     * @return Collection<int, Commodity>
     */
    private function commodities(Team $team): Collection
    {
        return $team->commodities()
            ->orderBy('name')
            ->get();
    }

    /**
     * @return Collection<int, ProductionPlanChange>
     */
    private function latestPlanChanges(Team $team, int $limit = 5): Collection
    {
        return ProductionPlanChange::query()
            ->where('team_id', $team->id)
            ->with(['productionCycle.farm', 'actor', 'investorAgreement'])
            ->latest()
            ->limit($limit)
            ->get();
    }

    /**
     * @return Collection<int, FarmActivity>
     */
    private function latestActivities(Team $team, int $limit): Collection
    {
        return $this->activityRecords($team)->limit($limit)->get();
    }

    /** @return HasMany<FarmActivity, Team> */
    private function activityRecords(Team $team): HasMany
    {
        return $team->farmActivities()
            ->withAggregate('farm as farm_name', 'name')
            ->withAggregate('productionUnit as production_unit_name', 'name')
            ->withAggregate('productionCycle as production_cycle_name', 'name')
            ->withAggregate('commodity as commodity_name', 'name')
            ->withAggregate('recordedBy as recorded_by_name', 'name')
            ->with('media')
            ->latest('activity_date')
            ->latest()
            ->orderByDesc('id');
    }

    /**
     * @return Collection<int, FarmTask>
     */
    private function upcomingTasks(Team $team, int $limit): Collection
    {
        return $this->taskRecords($team)->limit($limit)->get();
    }

    /** @return HasMany<FarmTask, Team> */
    private function taskRecords(Team $team, int $linkedTaskId = 0, ?FarmTaskStatus $status = null): HasMany
    {
        $tasks = $team->farmTasks()->with(['farm', 'productionUnit', 'productionCycle', 'assignedTo']);

        if ($linkedTaskId > 0) {
            return $tasks->whereKey($linkedTaskId);
        }

        return $tasks
            ->when($status !== null,
                fn ($query) => $query->where('status', $status),
                fn ($query) => $query->whereNotIn('status', self::ClosedTaskStatuses))
            ->when($status === FarmTaskStatus::Completed,
                fn ($query) => $query->orderByRaw('completed_at is null')->orderByDesc('completed_at'),
                fn ($query) => $query->orderBy('due_on'))
            ->latest()
            ->orderByDesc('id');
    }

    /**
     * @return Collection<int, WhatsappIntake>
     */
    private function pendingIntakes(Team $team, int $limit): Collection
    {
        return $team->whatsappIntakes()
            ->where('review_status', WhatsappIntakeStatus::Pending->value)
            ->with(['farm', 'productionUnit', 'productionCycle', 'commodity', 'importedBy', 'media'])
            ->latest()
            ->limit($limit)
            ->get();
    }

    /**
     * @return array<string, mixed>
     */
    private function commodityPayload(Commodity $commodity): array
    {
        return [
            'id' => $commodity->id,
            'name' => $commodity->name,
            'farmType' => $commodity->farm_type->value,
            'farmTypeLabel' => $commodity->farm_type->label(),
            'measurementUnit' => $commodity->measurement_unit,
        ];
    }

    /**
     * @return array<string, mixed>
     */
    private function planChangePayload(ProductionPlanChange $planChange): array
    {
        return [
            'id' => $planChange->id,
            'cycleId' => $planChange->production_cycle_id,
            'cycleName' => $planChange->productionCycle->name,
            'farmName' => $planChange->productionCycle->farm->name,
            'changeType' => $planChange->change_type->value,
            'changeTypeLabel' => $planChange->change_type->label(),
            'reason' => $planChange->reason,
            'impact' => $planChange->impact,
            'investorAgreementId' => $planChange->investor_agreement_id,
            'investorAgreementTitle' => $planChange->investorAgreement?->title,
            'investorVisibilityStatus' => $planChange->investor_visibility_status->value,
            'investorVisibilityStatusLabel' => $planChange->investor_visibility_status->label(),
            'recordedBy' => $planChange->actor?->name,
            'createdAt' => $planChange->created_at?->toISOString(),
        ];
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
            'farmTypeLabel' => $farm->farm_type->label(),
            'location' => $farm->location,
            'status' => $farm->status,
            'productionUnitsCount' => $farm->production_units_count,
            'productionCyclesCount' => $farm->production_cycles_count,
            'productionUnits' => $farm->productionUnits->map(fn (ProductionUnit $unit) => [
                'id' => $unit->id,
                'name' => $unit->name,
                'unitType' => $unit->unit_type->value,
                'unitTypeLabel' => $unit->unit_type->label(),
                'size' => $unit->size,
                'sizeUnit' => $unit->size_unit,
                'status' => $unit->status,
            ]),
            'productionCycles' => $farm->productionCycles->map(fn (ProductionCycle $cycle) => [
                'id' => $cycle->id,
                'name' => $cycle->name,
                'season' => $cycle->season,
                'farmType' => $cycle->farm_type->value,
                'farmTypeLabel' => $cycle->farm_type->label(),
                'enterpriseSubtype' => $cycle->enterprise_subtype?->value,
                'enterpriseSubtypeLabel' => $cycle->enterprise_subtype?->label(),
                'breedOrVariety' => $cycle->breed_or_variety,
                'currentStockCount' => $cycle->current_stock_count,
                'currentGrowthStageLabel' => $cycle->current_growth_stage?->label(),
                'productionMethod' => $cycle->production_method,
                'plannedStartOn' => $cycle->planned_start_on->toDateString(),
                'plannedEndOn' => $cycle->planned_end_on?->toDateString(),
                'expectedOutputQuantity' => $cycle->expected_output_quantity,
                'expectedOutputUnit' => $cycle->expected_output_unit,
                'status' => $cycle->status->value,
                'statusLabel' => $cycle->status->label(),
                'planVersion' => $cycle->plan_version,
                'planSummary' => $cycle->plan_summary,
                'productionUnits' => $cycle->productionUnits->map(fn (ProductionUnit $unit) => [
                    'id' => $unit->id,
                    'name' => $unit->name,
                ]),
                'commodities' => $cycle->commodities->map(fn (Commodity $commodity) => $this->cycleCommodityPayload($commodity)),
            ]),
        ];
    }

    /**
     * @return array<string, mixed>
     */
    private function cycleCommodityPayload(Commodity $commodity): array
    {
        $pivot = $commodity->getRelationValue('pivot');
        assert($pivot instanceof Pivot);

        $role = (string) $pivot->getAttribute('role');

        return [
            'id' => $commodity->id,
            'name' => $commodity->name,
            'role' => $role,
            'roleLabel' => CommodityRole::tryFrom($role)?->label() ?? ucfirst($role),
            'expectedOutputQuantity' => $pivot->getAttribute('expected_output_quantity'),
            'expectedOutputUnit' => $pivot->getAttribute('expected_output_unit'),
        ];
    }

    /**
     * @return array<string, mixed>
     */
    private function activityPayload(FarmActivity $activity, Team $team): array
    {
        return [
            'id' => $activity->id,
            'farmId' => $activity->farm_id,
            'farmName' => $activity->getAttribute('farm_name'),
            'productionUnitId' => $activity->production_unit_id,
            'productionUnitName' => $activity->getAttribute('production_unit_name'),
            'productionCycleId' => $activity->production_cycle_id,
            'productionCycleName' => $activity->getAttribute('production_cycle_name'),
            'commodityId' => $activity->commodity_id,
            'commodityName' => $activity->getAttribute('commodity_name'),
            'activityDate' => $activity->activity_date->toDateString(),
            'activityType' => $activity->activity_type,
            'description' => $activity->description,
            'inputsUsed' => $activity->inputs_used,
            'labourUsed' => $activity->labour_used,
            'cost' => $activity->cost,
            'remarks' => $activity->remarks,
            'nextActivity' => $activity->next_activity,
            'status' => $activity->status->value,
            'statusLabel' => $activity->status->label(),
            'investorSafeSummary' => $activity->investor_safe_summary,
            'recordedBy' => $activity->getAttribute('recorded_by_name'),
            'evidence' => $activity->media->map(fn (Media $media) => $this->mediaPayload($media, $team)),
        ];
    }

    /**
     * @return array<string, mixed>
     */
    private function taskPayload(FarmTask $task): array
    {
        return [
            'id' => $task->id,
            'farmId' => $task->farm_id,
            'farmName' => $task->farm->name,
            'productionUnitName' => $task->productionUnit?->name,
            'productionCycleName' => $task->productionCycle?->name,
            'assignedTo' => $task->assignedTo?->name,
            'title' => $task->title,
            'activityType' => $task->activity_type,
            'description' => $task->description,
            'plannedFor' => $task->planned_for?->toDateString(),
            'dueOn' => $task->due_on->toDateString(),
            'reminderAt' => $task->reminder_at?->toISOString(),
            'status' => $task->status->value,
            'statusLabel' => $task->status->label(),
            'statusReason' => $task->status_reason,
            'investorVisible' => $task->investor_visible,
        ];
    }

    /**
     * @return array<string, mixed>
     */
    private function intakePayload(WhatsappIntake $intake, Team $team): array
    {
        return [
            'id' => $intake->id,
            'farmId' => $intake->farm_id,
            'farmName' => $intake->farm?->name,
            'productionUnitId' => $intake->production_unit_id,
            'productionCycleId' => $intake->production_cycle_id,
            'commodityId' => $intake->commodity_id,
            'sourceMessage' => $intake->source_message,
            'sourceSender' => $intake->source_sender,
            'sourceDate' => $intake->source_date?->toDateString(),
            'normalizedActivityDate' => $intake->normalized_activity_date?->toDateString(),
            'normalizedActivityType' => $intake->normalized_activity_type,
            'normalizedDescription' => $intake->normalized_description,
            'normalizedCost' => $intake->normalized_cost,
            'normalizedNextActivity' => $intake->normalized_next_activity,
            'normalizedInvestorSafeSummary' => $intake->normalized_investor_safe_summary,
            'reviewStatus' => $intake->review_status->value,
            'reviewStatusLabel' => $intake->review_status->label(),
            'aiTriage' => $intake->ai_triage,
            'importedBy' => $intake->importedBy?->name,
            'evidence' => $intake->media->map(fn (Media $media) => $this->mediaPayload($media, $team)),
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
            'visibility' => $media->getCustomProperty('visibility', 'private'),
            'capturedOn' => $media->getCustomProperty('captured_on'),
            'aiVerification' => $media->getCustomProperty('ai_verification'),
            'downloadUrl' => route('farm-evidence.show', [$team, $media]),
            'thumbnailUrl' => $isPhoto ? route('farm-evidence.show', [$team, $media, 'thumb' => 1]) : null,
            'previewUrl' => $isPhoto ? route('farm-evidence.show', [$team, $media, 'preview' => 1]) : null,
        ];
    }

    /**
     * @return array<int, array{value: string, label: string}>
     */
    private function evidenceVisibilityOptions(): array
    {
        return [
            ['value' => 'private', 'label' => 'Private'],
            ['value' => 'investor_visible', 'label' => 'Investor visible'],
        ];
    }
}
