<?php

namespace App\Ai;

use App\Actions\Investors\FindInvestorCommentSubject;
use App\Actions\Notifications\NotificationAccess;
use App\Enums\InvestorAgreementStatus;
use App\Enums\TeamRole;
use App\Models\AiSummary;
use App\Models\ApprovalRequest;
use App\Models\Budget;
use App\Models\BudgetLine;
use App\Models\Commodity;
use App\Models\DistributionRecord;
use App\Models\Expense;
use App\Models\ExpenseCategory;
use App\Models\ExternalTransfer;
use App\Models\Farm;
use App\Models\FarmActivity;
use App\Models\FarmTask;
use App\Models\FundingPhase;
use App\Models\HarvestRecord;
use App\Models\HealthEvent;
use App\Models\InventoryItem;
use App\Models\InvestorAgreement;
use App\Models\ProductionCycle;
use App\Models\ProductionLog;
use App\Models\ProductionPlanChange;
use App\Models\ProductionUnit;
use App\Models\SaleRecord;
use App\Models\Team;
use App\Models\TeamInvitation;
use App\Models\User;
use App\Models\WhatsappIntake;
use App\Models\WorkspaceNotification;
use Illuminate\Database\Eloquent\Model;
use Illuminate\Database\Eloquent\ModelNotFoundException;
use Illuminate\Support\Arr;
use Illuminate\Support\Str;
use Laravel\Ai\Approvals\PendingApproval;

class ResolveApprovalRecordNames
{
    private const RecordTypes = [
        'farm' => [Farm::class, 'name', 'viewFieldWork'],
        'production_unit' => [ProductionUnit::class, 'name', 'viewFieldWork'],
        'production_cycle' => [ProductionCycle::class, 'name', 'viewFieldWork'],
        'commodity' => [Commodity::class, 'name', 'viewFieldWork'],
        'inventory_item' => [InventoryItem::class, 'name', 'viewFieldWork'],
        'farm_task' => [FarmTask::class, 'title', 'viewFieldWork'],
        'farm_activity' => [FarmActivity::class, 'activity_type', 'viewFieldWork'],
        'production_log' => [ProductionLog::class, 'log_date', 'viewFieldWork'],
        'health_event' => [HealthEvent::class, 'title', 'viewFieldWork'],
        'whatsapp_intake' => [WhatsappIntake::class, 'source_date', 'manageFarmOperations'],
        'budget' => [Budget::class, 'name', 'viewFinance'],
        'budget_line' => [BudgetLine::class, 'description', 'viewFinance'],
        'expense_category' => [ExpenseCategory::class, 'name', 'viewFinance'],
        'expense' => [Expense::class, 'description', 'viewFinance'],
        'funding_phase' => [FundingPhase::class, 'name', 'viewFinance'],
        'external_transfer' => [ExternalTransfer::class, 'reference', 'viewFinance'],
        'harvest_record' => [HarvestRecord::class, 'harvested_on', 'viewFarmOperations'],
        'investor_agreement' => [InvestorAgreement::class, 'title', 'viewInvestorAgreements'],
        'approval_request' => [ApprovalRequest::class, 'request_type', 'viewApprovalRequests'],
        'ai_summary' => [AiSummary::class, 'type', 'manageFarmOperations'],
    ];

    private const Aliases = [
        'source_unit' => 'production_unit',
        'target_unit' => 'production_unit',
        'target_cycle' => 'production_cycle',
        'primary_commodity' => 'commodity',
        'secondary_commodity' => 'commodity',
        'required_expense_category' => 'expense_category',
        'assigned_to' => 'assignee',
        'agreement' => 'investor_agreement',
    ];

    public function __construct(private FindInvestorCommentSubject $findCommentSubject) {}

    /**
     * @param  list<PendingApproval>  $approvals
     * @return array<string, array<string, list<array{id: int|string, name: string}>>>
     */
    public function handle(Team $team, User $user, array $approvals): array
    {
        $references = [];
        $ids = [];

        foreach ($approvals as $approval) {
            foreach (Arr::dot($approval->arguments) as $path => $value) {
                if (in_array($path, ['farm_id', 'expense_category_id'], true)) {
                    continue;
                }

                $kind = $this->recordType($path);
                if ($kind === null) {
                    continue;
                }

                $id = $kind === 'invitation' && is_string($value)
                    ? $value
                    : $this->recordId($value);
                $references[$approval->id][$path] = [$kind, $id];
                if ($id !== null) {
                    $ids[$kind][] = $id;
                }
            }
        }

        $records = [];
        foreach ($ids as $kind => $keys) {
            $records[$kind] = $this->records($team, $user, $kind, array_values(array_unique($keys)));
        }

        $options = [];
        foreach ($approvals as $approval) {
            $budgetId = $this->recordId($approval->arguments['budget_id'] ?? null);
            foreach ($references[$approval->id] ?? [] as $path => [$kind, $id]) {
                $record = $id === null ? null : ($records[$kind][$id] ?? null);
                if ($kind === 'subject' && is_int($id)) {
                    $record = $this->commentSubject($team, $user, $approval, $records['investor_agreement'] ?? [], $id);
                }

                if ($record instanceof BudgetLine && array_key_exists('budget_id', $approval->arguments)
                    && ($record->budget_id !== $budgetId || ! isset($records['budget'][$budgetId]))) {
                    $record = null;
                }

                $name = $record === null ? '' : $this->label($record, self::RecordTypes[$kind][1] ?? 'name');
                $options[$approval->id][$path] = $id !== null && $name !== '' ? [['id' => $id, 'name' => $name]] : [];
            }
        }

        return $options;
    }

    private function recordType(string $path): ?string
    {
        if ($path === 'invitation_code') {
            return 'invitation';
        }

        $parts = explode('.', $path);
        $field = array_pop($parts);
        if (ctype_digit($field)) {
            $field = array_pop($parts) ?? '';
        }
        if ($field === 'id' && str_starts_with($path, 'commodities.')) {
            return 'commodity';
        }
        if (! preg_match('/^([a-z_]+)_ids?$/D', $field, $match)) {
            return null;
        }

        return self::Aliases[$match[1]] ?? $match[1];
    }

    /**
     * @param  list<int|string>  $ids
     * @return array<int|string, Model>
     */
    private function records(Team $team, User $user, string $kind, array $ids): array
    {
        $peopleAbilities = match ($kind) {
            'assignee' => ['viewFieldWork'],
            'member' => ['updateMember', 'removeMember'],
            'investor' => ['manageInvestorAgreements'],
            default => [],
        };

        if ($peopleAbilities !== []) {
            return $user->canAny($peopleAbilities, $team)
                ? $team->members()->whereIn('users.id', $ids)
                    ->when($kind === 'investor', fn ($members) => $members->where('team_members.role', TeamRole::Investor->value))
                    ->get(['users.id', 'users.name'])->keyBy('id')->all()
                : [];
        }
        if ($kind === 'invitation') {
            return $user->can('cancelInvitation', $team)
                ? $team->invitations()->whereIn('code', $ids)->get(['code', 'email', 'phone'])->keyBy('code')->all()
                : [];
        }
        if ($kind === 'notification') {
            return NotificationAccess::inbox($team, $user)->whereKey($ids)->get(['id', 'kind', 'created_at'])->keyBy('id')->all();
        }
        if (! isset(self::RecordTypes[$kind])) {
            return [];
        }

        [$model, $column, $ability] = self::RecordTypes[$kind];
        $canView = $user->can($ability, $team);
        $canViewPortal = in_array($kind, ['investor_agreement', 'approval_request'], true)
            && $user->can('viewInvestorPortal', $team);
        $canManageInvestors = $kind === 'ai_summary' && $user->can('manageInvestorAgreements', $team);
        if (! $canView && ! $canViewPortal && ! $canManageInvestors) {
            return [];
        }

        $query = $model::query()->where('team_id', $team->id)->whereKey($ids);

        if ($kind === 'investor_agreement' && ! $canView) {
            $query->where('investor_id', $user->id)
                ->whereIn('status', [InvestorAgreementStatus::Active, InvestorAgreementStatus::Completed]);
        }
        if ($kind === 'approval_request') {
            $query->whereHas('investorAgreement', fn ($agreement) => $agreement->where('team_id', $team->id)
                ->when(! $canView, fn ($owned) => $owned->where('investor_id', $user->id)));
            $query->with(['investorAgreement:id,title', 'subject']);
        }
        if ($kind === 'ai_summary') {
            $query->when(! $canView, fn ($summaries) => $summaries->where('type', 'investor_progress'))
                ->when(! $canManageInvestors, fn ($summaries) => $summaries->where('type', '!=', 'investor_progress'));
        }
        if ($kind === 'harvest_record') {
            $query->with('commodity:id,name,team_id');
        }

        $columns = match ($kind) {
            'approval_request' => ['id', 'team_id', 'investor_agreement_id', 'request_type', 'subject_type', 'subject_id'],
            'production_log' => ['id', 'domain', 'log_date'],
            'farm_activity' => ['id', 'activity_type', 'activity_date'],
            'harvest_record' => ['id', 'team_id', 'commodity_id', 'harvested_on'],
            'external_transfer' => ['id', 'reference', 'direction', 'transferred_on'],
            'whatsapp_intake' => ['id', 'normalized_activity_type', 'source_date', 'created_at'],
            'ai_summary' => ['id', 'type', 'created_at'],
            'budget_line' => ['id', 'budget_id', 'description'],
            'investor_agreement' => ['id', 'investor_id', 'farm_id', 'production_cycle_id', 'title'],
            default => ['id', $column],
        };

        return $query->get($columns)->keyBy('id')->all();
    }

    /**
     * @param  array<int|string, Model>  $agreements
     */
    private function commentSubject(Team $team, User $user, PendingApproval $approval, array $agreements, int $id): ?Model
    {
        $agreementId = $this->recordId($approval->arguments['investor_agreement_id'] ?? null);
        $agreement = $agreementId === null ? null : ($agreements[$agreementId] ?? null);
        $subjectType = $approval->arguments['subject_type'] ?? null;

        if ($approval->tool !== 'PostInvestorCommentTool' || ! $agreement instanceof InvestorAgreement
            || ! is_string($subjectType)) {
            return null;
        }

        try {
            return $this->findCommentSubject->handle($team, $agreement, $user, $subjectType, $id);
        } catch (ModelNotFoundException) {
            return null;
        }
    }

    private function label(Model $record, string $column): string
    {
        $name = match (true) {
            $record instanceof ApprovalRequest => $this->approvalName($record),
            $record instanceof ProductionLog => $record->domain->label().' · '.$record->log_date->toDateString(),
            $record instanceof FarmActivity => $record->activity_type.' · '.$record->activity_date->toDateString(),
            $record instanceof HarvestRecord => $this->harvestName($record),
            $record instanceof ExternalTransfer => ($record->reference ?: $record->direction->label()).' · '.$record->transferred_on->toDateString(),
            $record instanceof SaleRecord => $record->buyer_name.' · '.$record->sold_on->toDateString(),
            $record instanceof DistributionRecord => 'Distribution · '.$record->calculated_at->toDateString(),
            $record instanceof ProductionPlanChange => $record->change_type->label().' · '.$record->created_at?->toDateString(),
            $record instanceof TeamInvitation => $record->email ?? $record->phone ?? '',
            $record instanceof WhatsappIntake => ($record->normalized_activity_type ?: 'WhatsApp intake').' · '.($record->source_date ?? $record->created_at)?->toDateString(),
            $record instanceof AiSummary => Str::headline($record->type).' summary · '.$record->created_at?->toDateString(),
            $record instanceof WorkspaceNotification => NotificationAccess::title($record->kind).' · '.$record->created_at?->toDateString(),
            $record instanceof Expense => $record->description,
            $record instanceof FundingPhase => $record->name,
            $record instanceof FarmTask => $record->title,
            default => $record->getAttribute($column),
        };

        return is_string($name) ? trim($name) : '';
    }

    private function harvestName(HarvestRecord $harvest): string
    {
        $harvest->loadMissing('commodity:id,name,team_id');
        $commodity = $harvest->commodity;
        $name = $commodity->team_id === $harvest->team_id ? $commodity->name.' harvest' : 'Harvest';

        return $name.' · '.$harvest->harvested_on->toDateString();
    }

    private function approvalName(ApprovalRequest $request): string
    {
        $request->loadMissing(['investorAgreement:id,title', 'subject']);
        $subject = $request->subject;
        $name = $request->investorAgreement?->title;
        if (($subject instanceof FundingPhase || $subject instanceof Expense || $subject instanceof ProductionPlanChange || $subject instanceof DistributionRecord)
            && $subject->team_id === $request->team_id && $subject->investor_agreement_id === $request->investor_agreement_id) {
            $name = $this->label($subject, 'name');
        }

        return $request->request_type->label().' · '.$name;
    }

    private function recordId(mixed $value): ?int
    {
        if (! is_int($value) && ! is_string($value)) {
            return null;
        }

        return filter_var($value, FILTER_VALIDATE_INT, ['options' => ['min_range' => 1]]) ?: null;
    }
}
