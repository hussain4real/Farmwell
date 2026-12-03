<?php

use App\Actions\Finance\RecordExpense;
use App\Ai\Agents\FarmwellAssistant;
use App\Ai\Agents\SuggestAssistantFollowUps;
use App\Ai\RunWorkspaceToolRoute;
use App\Ai\Tools\AskUserInputTool;
use App\Ai\Tools\CorrectExpenseTool;
use App\Ai\Tools\CreateFundingPhaseTool;
use App\Ai\Tools\DecideApprovalRequestTool;
use App\Ai\Tools\GetFinanceSummaryTool;
use App\Ai\Tools\GetInvestorSummaryTool;
use App\Ai\Tools\GetWorkspaceOverviewTool;
use App\Ai\Tools\ListPendingApprovalsTool;
use App\Ai\Tools\QueryWorkspaceTool;
use App\Ai\Tools\RecordDailyLogTool;
use App\Ai\Tools\RecordExpenseTool;
use App\Ai\Tools\RecordFarmActivityTool;
use App\Ai\Tools\RecordFundingReleaseTool;
use App\Ai\Tools\ReplyToClarificationTool;
use App\Ai\Tools\UpdateAgreementFundingTool;
use App\Ai\Tools\UpdateFundingRequestTool;
use App\Ai\Tools\WorkspaceActionTool;
use App\Enums\ApprovalRequestStatus;
use App\Enums\ApprovalRequestType;
use App\Enums\FarmTaskStatus;
use App\Enums\FarmType;
use App\Enums\FundingPhaseStatus;
use App\Enums\InvestorVisibilityStatus;
use App\Enums\PlatformRole;
use App\Enums\ProductionCycleStatus;
use App\Enums\TeamRole;
use App\Http\Middleware\SignalQueuedWork;
use App\Models\AiSummary;
use App\Models\ApprovalRequest;
use App\Models\AuditEvent;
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
use App\Models\ProductionUnit;
use App\Models\ReportArtifact;
use App\Models\Team;
use App\Models\TeamInvitation;
use App\Models\TeamSetting;
use App\Models\User;
use App\Models\WhatsappIntake;
use App\Models\WorkspaceNotification;
use Illuminate\Http\UploadedFile;
use Illuminate\JsonSchema\JsonSchemaTypeFactory;
use Illuminate\Support\Collection;
use Illuminate\Support\Facades\Http;
use Illuminate\Support\Facades\RateLimiter;
use Illuminate\Support\Facades\Storage;
use Illuminate\Support\Str;
use Illuminate\Testing\TestResponse;
use Inertia\Testing\AssertableInertia as Assert;
use Laravel\Ai\Approvals\Approval;
use Laravel\Ai\Approvals\PendingApproval;
use Laravel\Ai\Contracts\Tool;
use Laravel\Ai\Exceptions\ApprovalMismatchException;
use Laravel\Ai\Files\StoredDocument;
use Laravel\Ai\Files\StoredImage;
use Laravel\Ai\Models\Conversation;
use Laravel\Ai\Models\ConversationMessage;
use Laravel\Ai\Responses\AgentResponse;
use Laravel\Ai\Responses\Data\ToolCall;
use Laravel\Ai\Tools\Request as ToolRequest;
use Laravel\Ai\Tools\ToolNameResolver;

function attachTeamMember(Team $team, TeamRole $role = TeamRole::Owner): User
{
    $user = User::factory()->create();
    $team->members()->attach($user, ['role' => $role->value]);
    $user->switchTeam($team);

    return $user;
}

/**
 * @return array<int, array<string, mixed>>
 */
function parseSsePayloads(TestResponse $response): array
{
    $body = $response->streamedContent();
    $events = [];

    foreach (preg_split("/\r?\n\r?\n/", trim($body)) ?: [] as $frame) {
        foreach (explode("\n", $frame) as $line) {
            if (! str_starts_with($line, 'data:')) {
                continue;
            }

            $raw = trim(substr($line, 5));
            if ($raw === '' || $raw === '[DONE]') {
                continue;
            }

            $decoded = json_decode($raw, true);
            if (is_array($decoded)) {
                $events[] = $decoded;
            }
        }
    }

    return $events;
}

test('assistant routes enforce workspace plan and block read-only platform admin sessions', function () {
    $starterTeam = Team::factory()->starter()->create();
    $starterOwner = attachTeamMember($starterTeam, TeamRole::Owner);

    $this->actingAs($starterOwner);
    $this->getJson(route('assistant.index', $starterTeam))->assertForbidden();
    $this->postJson(route('assistant.messages.store', $starterTeam), ['message' => 'Hello'])->assertForbidden();
    $this->postJson(route('assistant.approvals.store', [$starterTeam, Str::uuid()->toString()]), [
        'decisions' => ['call_1' => ['action' => 'approve']],
    ])->assertForbidden();
    $this->deleteJson(route('assistant.conversations.destroy', [$starterTeam, Str::uuid()->toString()]))->assertForbidden();

    $proTeam = Team::factory()->pro()->create();
    $admin = User::factory()->create(['platform_role' => PlatformRole::SuperAdmin]);

    $this->actingAs($admin);
    $this->post(route('platform.access.store'), [
        'team_id' => $proTeam->id,
        'reason' => 'Audit workspace',
    ])->assertRedirect(route('dashboard', $proTeam));

    $this->getJson(route('assistant.index', $proTeam))->assertForbidden();
    $this->postJson(route('assistant.messages.store', $proTeam), ['message' => 'Hello'])->assertForbidden();
    $this->postJson(route('assistant.approvals.store', [$proTeam, Str::uuid()->toString()]), [
        'decisions' => ['call_1' => ['action' => 'approve']],
    ])->assertForbidden();
    $this->deleteJson(route('assistant.conversations.destroy', [$proTeam, Str::uuid()->toString()]))->assertForbidden();
});

test('assistant instructions and tools adapt strictly to user role', function () {
    $team = Team::factory()->create(['name' => 'Golden Acre']);
    $owner = attachTeamMember($team, TeamRole::Owner);
    $operator = attachTeamMember($team, TeamRole::Operator);
    $investor = attachTeamMember($team, TeamRole::Investor);
    $otherInvestor = attachTeamMember($team, TeamRole::Investor);

    $farm = Farm::factory()->for($team)->create(['name' => 'Pond North', 'farm_type' => FarmType::Aquaculture]);
    $otherFarm = Farm::factory()->for($team)->create(['name' => 'Unrelated pond']);
    ExpenseCategory::factory()->for($team)->create(['name' => 'Fish Feed']);

    InvestorAgreement::factory()->create([
        'team_id' => $team->id,
        'farm_id' => $farm->id,
        'investor_id' => $investor->id,
        'title' => 'Investor Visible Agreement',
    ]);
    InvestorAgreement::factory()->create([
        'team_id' => $team->id,
        'farm_id' => $otherFarm->id,
        'investor_id' => $otherInvestor->id,
        'title' => 'Private Other Investor Agreement',
    ]);

    $ownerAssistant = new FarmwellAssistant($team, $owner);
    $ownerTools = collect($ownerAssistant->tools())->reject(fn (Tool $tool): bool => $tool instanceof WorkspaceActionTool)->map('get_class')->all();
    expect($ownerTools)->toEqualCanonicalizing([
        AskUserInputTool::class,
        QueryWorkspaceTool::class,
        GetWorkspaceOverviewTool::class,
        GetFinanceSummaryTool::class,
        GetInvestorSummaryTool::class,
        ListPendingApprovalsTool::class,
        RecordExpenseTool::class,
        CorrectExpenseTool::class,
        CreateFundingPhaseTool::class,
        RecordFundingReleaseTool::class,
        ReplyToClarificationTool::class,
        UpdateAgreementFundingTool::class,
        UpdateFundingRequestTool::class,
        RecordDailyLogTool::class,
        RecordFarmActivityTool::class,
    ]);

    $operatorAssistant = new FarmwellAssistant($team, $operator);
    expect(collect($operatorAssistant->tools())->reject(fn (Tool $tool): bool => $tool instanceof WorkspaceActionTool)->map('get_class')->all())->toEqualCanonicalizing([
        AskUserInputTool::class,
        QueryWorkspaceTool::class,
        GetWorkspaceOverviewTool::class,
        RecordDailyLogTool::class,
        RecordFarmActivityTool::class,
    ])->and($operatorAssistant->instructions())
        ->not->toContain('Investor Visible Agreement')
        ->not->toContain('Fish Feed');

    $investorAssistant = new FarmwellAssistant($team, $investor);
    $investorTools = [...$investorAssistant->tools()];
    expect(collect($investorTools)->reject(fn (Tool $tool): bool => $tool instanceof WorkspaceActionTool)->map('get_class')->all())->toEqualCanonicalizing([
        AskUserInputTool::class,
        QueryWorkspaceTool::class,
        GetInvestorSummaryTool::class,
        ListPendingApprovalsTool::class,
        DecideApprovalRequestTool::class,
    ])->and($investorAssistant->instructions())
        ->toContain('Investor Visible Agreement')
        ->not->toContain('Private Other Investor Agreement', 'Unrelated pond')
        ->not->toContain('Fish Feed');

    $toolNames = fn (FarmwellAssistant $agent): array => collect($agent->tools())->map(fn (Tool $tool): string => ToolNameResolver::resolve($tool))->all();
    expect($toolNames($ownerAssistant))->toContain('UpdateBudgetTool', 'ScheduleFarmTaskTool', 'InviteWorkspaceMemberTool')
        ->and($toolNames($operatorAssistant))->toContain('ScheduleFarmTaskTool')->not->toContain('UpdateBudgetTool', 'InviteWorkspaceMemberTool')
        ->and($toolNames($investorAssistant))->not->toContain('UpdateBudgetTool', 'ScheduleFarmTaskTool');

    $schemaFactory = new JsonSchemaTypeFactory;
    foreach ([...$ownerAssistant->tools(), ...$investorTools] as $tool) {
        expect($tool)->toBeInstanceOf(Tool::class)
            ->and($tool->description())->toBeString()->not->toBeEmpty()
            ->and($tool->schema($schemaFactory))->toBeArray();
    }

    $this->actingAs($owner)
        ->getJson(route('assistant.index', $team))
        ->assertOk()
        ->assertJsonPath('starterPrompts.0', 'What is our current funding balance and recent spend?')
        ->assertJsonPath('starterPrompts.1', 'Request a funding release for this farm');

    expect($ownerAssistant->instructions())
        ->toContain('Approve and Decline buttons')
        ->toContain('AskUserInputTool');

    $this->actingAs($operator)
        ->getJson(route('assistant.index', $team))
        ->assertOk()
        ->assertJsonPath('starterPrompts.0', 'Give me a quick overview of active cycles, stock, and open tasks');

    $this->actingAs($investor)
        ->getJson(route('assistant.index', $team))
        ->assertOk()
        ->assertJsonPath('starterPrompts.0', 'Summarize my investment balance and recorded funding');
});

test('read tools enforce authorization and return scoped workspace, finance, and investor data', function () {
    $team = Team::factory()->create();
    $owner = attachTeamMember($team, TeamRole::Owner);
    $operator = attachTeamMember($team, TeamRole::Operator);
    $investor = attachTeamMember($team, TeamRole::Investor);
    $otherInvestor = attachTeamMember($team, TeamRole::Investor);

    $farm = Farm::factory()->for($team)->create(['name' => 'Layer House', 'farm_type' => FarmType::Poultry]);
    $cycle = ProductionCycle::factory()->for($farm)->create([
        'team_id' => $team->id,
        'status' => ProductionCycleStatus::Active,
        'current_stock_count' => 1200,
        'initial_stock_count' => 1250,
    ]);
    InventoryItem::factory()->create([
        'team_id' => $team->id,
        'farm_id' => $farm->id,
        'name' => 'Starter Mash',
        'current_quantity' => 3,
        'reorder_level' => 5,
    ]);
    FarmTask::factory()->create([
        'team_id' => $team->id,
        'farm_id' => $farm->id,
        'production_cycle_id' => $cycle->id,
        'title' => 'Water line flush',
        'status' => FarmTaskStatus::Planned,
    ]);

    $category = ExpenseCategory::factory()->for($team)->create(['name' => 'Feed']);
    $agreement = InvestorAgreement::factory()->create([
        'team_id' => $team->id,
        'farm_id' => $farm->id,
        'investor_id' => $investor->id,
        'title' => 'Layer Capital Deal',
        'amount_committed_minor' => 500_000_00,
        'amount_funded_minor' => 250_000_00,
    ]);
    $otherAgreement = InvestorAgreement::factory()->create([
        'team_id' => $team->id,
        'farm_id' => $farm->id,
        'investor_id' => $otherInvestor->id,
        'title' => 'Other Investor Deal',
    ]);

    FundingPhase::factory()->create([
        'team_id' => $team->id,
        'farm_id' => $farm->id,
        'investor_agreement_id' => $agreement->id,
        'status' => FundingPhaseStatus::ReleasedExternally,
        'externally_released_amount_minor' => 250_000_00,
        'approved_amount_minor' => 250_000_00,
        'requested_amount_minor' => 250_000_00,
    ]);
    app(RecordExpense::class)->handle($team, $owner, [
        'farm_id' => $farm->id,
        'expense_category_id' => $category->id,
        'investor_agreement_id' => $agreement->id,
        'incurred_on' => now()->toDateString(),
        'description' => 'Maize delivery',
        'amount_minor' => 50_000_00,
        'investor_visibility_status' => 'approved',
    ]);
    DistributionRecord::factory()->create([
        'team_id' => $team->id,
        'farm_id' => $farm->id,
        'investor_agreement_id' => $agreement->id,
        'capital_recovered_minor' => 25_000_00,
    ]);

    ApprovalRequest::factory()->create([
        'team_id' => $team->id,
        'investor_agreement_id' => $agreement->id,
        'status' => ApprovalRequestStatus::Pending,
        'requested_amount_minor' => 100_000_00,
    ]);
    ApprovalRequest::factory()->create([
        'team_id' => $team->id,
        'investor_agreement_id' => $otherAgreement->id,
        'status' => ApprovalRequestStatus::Pending,
    ]);

    $overview = json_decode((string) (new GetWorkspaceOverviewTool($team, $operator))->handle(new ToolRequest(['farm_id' => $farm->id])), true);
    expect($overview['farms'])->toHaveCount(1)
        ->and($overview['cycles'])->toHaveCount(1)
        ->and($overview['low_stock_items'][0]['name'])->toBe('Starter Mash')
        ->and($overview['open_tasks'][0]['title'])->toBe('Water line flush');

    $deniedOverview = json_decode((string) (new GetWorkspaceOverviewTool($team, $investor))->handle(new ToolRequest), true);
    expect($deniedOverview)->toHaveKey('error');

    $finance = json_decode((string) (new GetFinanceSummaryTool($team, $owner))->handle(new ToolRequest(['farm_id' => $farm->id])), true);
    expect($finance['totals']['released'])->toBe('250000.00')
        ->and($finance['totals']['spent'])->toBe('50000.00')
        ->and($finance['totals']['balance'])->toBe('200000.00')
        ->and($finance['recent_expenses'])->toHaveCount(1)
        ->and($finance['funding_phases'])->toHaveCount(1);

    expect(json_decode((string) (new GetFinanceSummaryTool($team, $operator))->handle(new ToolRequest), true))->toHaveKey('error');

    $ownerInvestors = json_decode((string) (new GetInvestorSummaryTool($team, $owner))->handle(new ToolRequest), true);
    expect($ownerInvestors['agreements'])->toHaveCount(2);

    $scopedInvestor = json_decode((string) (new GetInvestorSummaryTool($team, $investor))->handle(new ToolRequest), true);
    expect($scopedInvestor['agreements'])->toHaveCount(1)
        ->and($scopedInvestor['agreements'][0]['title'])->toBe('Layer Capital Deal')
        ->and($scopedInvestor['agreements'][0]['capital_recovered'])->toBe('25000.00')
        ->and($scopedInvestor['agreements'][0]['balance'])->toBe('200000.00');

    expect(json_decode((string) (new GetInvestorSummaryTool($team, $operator))->handle(new ToolRequest), true))->toHaveKey('error');

    $investorApprovals = json_decode((string) (new ListPendingApprovalsTool($team, $investor))->handle(new ToolRequest), true);
    expect($investorApprovals['approval_requests'])->toHaveCount(1)
        ->and($investorApprovals['approval_requests'][0]['agreement_id'])->toBe($agreement->id);

    expect(json_decode((string) (new ListPendingApprovalsTool($team, $operator))->handle(new ToolRequest), true))->toHaveKey('error');
});

test('write tools require approval, validate authorization and inputs, write records, and log assistant audits', function () {
    $team = Team::factory()->pro()->create();
    $otherTeam = Team::factory()->pro()->create();
    $owner = attachTeamMember($team, TeamRole::Owner);
    $operator = attachTeamMember($team, TeamRole::Operator);
    $investor = attachTeamMember($team, TeamRole::Investor);

    $farm = Farm::factory()->for($team)->create(['farm_type' => FarmType::Poultry]);
    $otherFarm = Farm::factory()->for($otherTeam)->create();
    $cycle = ProductionCycle::factory()->for($farm)->create(['team_id' => $team->id]);
    $otherCycle = ProductionCycle::factory()->for($otherFarm)->create(['team_id' => $otherTeam->id]);
    $category = ExpenseCategory::factory()->for($team)->create(['name' => 'Vaccines']);
    $inventoryItem = InventoryItem::factory()->create(['team_id' => $team->id, 'farm_id' => $farm->id]);
    $otherInventoryItem = InventoryItem::factory()->create(['team_id' => $otherTeam->id, 'farm_id' => $otherFarm->id]);

    $agreement = InvestorAgreement::factory()->create([
        'team_id' => $team->id,
        'farm_id' => $farm->id,
        'investor_id' => $investor->id,
        'amount_funded_minor' => 100_000_00,
    ]);
    $otherAgreement = InvestorAgreement::factory()->create([
        'team_id' => $otherTeam->id,
        'farm_id' => $otherFarm->id,
    ]);

    // 1. RecordExpenseTool
    $expenseTool = new RecordExpenseTool($team, $owner);
    expect($expenseTool->shouldRequestApproval(new ToolRequest(['amount' => '1500.50', 'incurred_on' => '2026-11-27', 'description' => 'Vaccine'])))->toBeInstanceOf(Approval::class);
    expect(json_decode((string) (new RecordExpenseTool($team, $operator))->handle(new ToolRequest), true))->toHaveKey('error');
    expect(json_decode((string) $expenseTool->handle(new ToolRequest(['amount' => ['bad'], 'incurred_on' => '2026-02-30', 'description' => ''])), true))->toHaveKey('error');
    expect(json_decode((string) $expenseTool->handle(new ToolRequest(['farm_id' => $otherFarm->id, 'expense_category_id' => $category->id, 'amount' => '100', 'incurred_on' => '2026-11-27', 'description' => 'Test'])), true))->toHaveKey('error');
    expect(json_decode((string) $expenseTool->handle(new ToolRequest(['farm_id' => $farm->id, 'expense_category_id' => $category->id, 'production_cycle_id' => $otherCycle->id, 'amount' => '100', 'incurred_on' => '2026-11-27', 'description' => 'Test'])), true))->toHaveKey('error');
    expect(json_decode((string) $expenseTool->handle(new ToolRequest(['farm_id' => $farm->id, 'expense_category_id' => $category->id, 'investor_agreement_id' => $otherAgreement->id, 'amount' => '100', 'incurred_on' => '2026-11-27', 'description' => 'Test'])), true))->toHaveKey('error');

    $recordedExpense = json_decode((string) $expenseTool->handle(new ToolRequest([
        'farm_id' => $farm->id,
        'expense_category_id' => $category->id,
        'production_cycle_id' => $cycle->id,
        'investor_agreement_id' => $agreement->id,
        'amount' => '1500.50',
        'incurred_on' => '2026-11-27',
        'description' => 'Lasota booster',
        'vendor' => 'VetCare',
        'investor_visibility_status' => 'invalid-status',
    ])), true);
    expect($recordedExpense['recorded'])->toBeTrue()
        ->and(Expense::query()->find($recordedExpense['expense_id'])?->vendor)->toBe('VetCare');

    // 2. CreateFundingPhaseTool
    $phaseTool = new CreateFundingPhaseTool($team, $owner);
    expect($phaseTool->shouldRequestApproval(new ToolRequest(['name' => 'Phase 2', 'requested_amount' => '2000'])))->toBeInstanceOf(Approval::class);
    expect(json_decode((string) (new CreateFundingPhaseTool($team, $operator))->handle(new ToolRequest), true))->toHaveKey('error');
    expect(json_decode((string) $phaseTool->handle(new ToolRequest(['name' => '', 'requested_amount' => '-10'])), true))->toHaveKey('error');
    expect(json_decode((string) $phaseTool->handle(new ToolRequest(['farm_id' => $farm->id, 'investor_agreement_id' => $otherAgreement->id, 'name' => 'P2', 'requested_amount' => '2000'])), true))->toHaveKey('error');
    expect(json_decode((string) $phaseTool->handle(new ToolRequest(['farm_id' => $farm->id, 'investor_agreement_id' => $agreement->id, 'production_cycle_id' => $otherCycle->id, 'name' => 'P2', 'requested_amount' => '2000'])), true))->toHaveKey('error');
    expect(json_decode((string) $phaseTool->handle(new ToolRequest(['farm_id' => $farm->id, 'investor_agreement_id' => $agreement->id, 'name' => 'P2', 'requested_amount' => '2000', 'expected_on' => 12345])), true))->toHaveKey('error');

    $createdPhase = json_decode((string) $phaseTool->handle(new ToolRequest([
        'farm_id' => $farm->id,
        'investor_agreement_id' => $agreement->id,
        'production_cycle_id' => $cycle->id,
        'name' => 'Brooding Tranche',
        'requested_amount' => '25000.00',
        'expected_on' => '2026-12-01',
    ])), true);
    expect($createdPhase['created'])->toBeTrue();
    $phase = FundingPhase::query()->findOrFail($createdPhase['funding_phase_id']);
    $phaseApproval = ApprovalRequest::query()->where('subject_id', $phase->id)->firstOrFail();

    // 3. DecideApprovalRequestTool (Investor approves the funding phase request)
    $decideTool = new DecideApprovalRequestTool($team, $investor);
    expect($decideTool->shouldRequestApproval(new ToolRequest(['approval_request_id' => $phaseApproval->id, 'decision' => 'approved'])))->toBeInstanceOf(Approval::class);
    expect(json_decode((string) (new DecideApprovalRequestTool($team, $owner))->handle(new ToolRequest), true))->toHaveKey('error');
    expect(json_decode((string) $decideTool->handle(new ToolRequest(['approval_request_id' => $phaseApproval->id, 'decision' => 'invalid'])), true))->toHaveKey('error');
    expect(json_decode((string) (new DecideApprovalRequestTool($otherTeam, $investor))->handle(new ToolRequest(['approval_request_id' => $phaseApproval->id, 'decision' => 'approved'])), true))->toHaveKey('error');
    expect(json_decode((string) $decideTool->handle(new ToolRequest(['approval_request_id' => 999999, 'decision' => 'approved'])), true))->toHaveKey('error');
    expect(json_decode((string) $decideTool->handle(new ToolRequest(['approval_request_id' => $phaseApproval->id, 'decision' => 'approved', 'approved_amount' => '0'])), true))->toHaveKey('error');

    $decisionResult = json_decode((string) $decideTool->handle(new ToolRequest([
        'approval_request_id' => $phaseApproval->id,
        'decision' => 'approved',
        'approved_amount' => '25000.00',
        'comment' => 'Approved via assistant',
    ])), true);
    expect($decisionResult['decided'])->toBeTrue()
        ->and($decisionResult['status'])->toBe('approved');
    expect(json_decode((string) $decideTool->handle(new ToolRequest([
        'approval_request_id' => $phaseApproval->id,
        'decision' => 'rejected',
    ])), true))->toHaveKey('error');

    // 4. RecordFundingReleaseTool
    $releaseTool = new RecordFundingReleaseTool($team, $owner);
    expect($releaseTool->shouldRequestApproval(new ToolRequest(['funding_phase_id' => $phase->id, 'amount' => '25000.00'])))->toBeInstanceOf(Approval::class);
    expect(json_decode((string) (new RecordFundingReleaseTool($team, $operator))->handle(new ToolRequest), true))->toHaveKey('error');
    expect(json_decode((string) $releaseTool->handle(new ToolRequest(['amount' => '0', 'released_on' => 'bad'])), true))->toHaveKey('error');
    expect(json_decode((string) $releaseTool->handle(new ToolRequest(['funding_phase_id' => 999999, 'amount' => '100', 'released_on' => '2026-11-27'])), true))->toHaveKey('error');
    expect(json_decode((string) $releaseTool->handle(new ToolRequest(['funding_phase_id' => $phase->id, 'amount' => '999999.00', 'released_on' => '2026-11-27'])), true))->toHaveKey('error');

    $releaseResult = json_decode((string) $releaseTool->handle(new ToolRequest([
        'funding_phase_id' => $phase->id,
        'amount' => '25000.00',
        'released_on' => '2026-11-27',
    ])), true);
    expect($releaseResult['released'])->toBeTrue()
        ->and($agreement->fresh()->amount_funded_minor)->toBe(125_000_00);

    // 5. UpdateAgreementFundingTool
    $fundingTool = new UpdateAgreementFundingTool($team, $owner);
    expect($fundingTool->shouldRequestApproval(new ToolRequest(['investor_agreement_id' => $agreement->id, 'amount_funded' => '150000.00'])))->toBeInstanceOf(Approval::class);
    expect(json_decode((string) (new UpdateAgreementFundingTool($team, $operator))->handle(new ToolRequest), true))->toHaveKey('error');
    expect(json_decode((string) $fundingTool->handle(new ToolRequest(['investor_agreement_id' => $agreement->id, 'amount_funded' => '-5'])), true))->toHaveKey('error');
    expect(json_decode((string) $fundingTool->handle(new ToolRequest(['investor_agreement_id' => $otherAgreement->id, 'amount_funded' => '150000.00'])), true))->toHaveKey('error');

    $updatedFunding = json_decode((string) $fundingTool->handle(new ToolRequest([
        'investor_agreement_id' => $agreement->id,
        'amount_funded' => '150000.00',
    ])), true);
    expect($updatedFunding['updated'])->toBeTrue()
        ->and($agreement->fresh()->amount_funded_minor)->toBe(150_000_00);

    // 6. RecordDailyLogTool
    $dailyLogTool = new RecordDailyLogTool($team, $operator);
    expect($dailyLogTool->shouldRequestApproval(new ToolRequest(['farm_id' => $farm->id, 'log_date' => '2026-11-27'])))->toBeInstanceOf(Approval::class);
    expect(json_decode((string) (new RecordDailyLogTool($team, $investor))->handle(new ToolRequest), true))->toHaveKey('error');
    expect(json_decode((string) $dailyLogTool->handle(new ToolRequest(['log_date' => 'not-a-date'])), true))->toHaveKey('error');
    expect(json_decode((string) $dailyLogTool->handle(new ToolRequest(['farm_id' => $otherFarm->id, 'log_date' => '2026-11-27'])), true))->toHaveKey('error');
    expect(json_decode((string) $dailyLogTool->handle(new ToolRequest(['farm_id' => $farm->id, 'production_cycle_id' => $otherCycle->id, 'log_date' => '2026-11-27'])), true))->toHaveKey('error');
    expect(json_decode((string) $dailyLogTool->handle(new ToolRequest(['farm_id' => $farm->id, 'inventory_item_id' => $otherInventoryItem->id, 'log_date' => '2026-11-27'])), true))->toHaveKey('error');

    $logResult = json_decode((string) $dailyLogTool->handle(new ToolRequest([
        'farm_id' => $farm->id,
        'production_cycle_id' => $cycle->id,
        'inventory_item_id' => $inventoryItem->id,
        'log_date' => '2026-11-27',
        'feed_used_kg' => 12.5,
        'eggs_collected' => 180,
        'eggs_damaged' => 2,
        'notes' => 'Healthy morning lay',
    ])), true);
    expect($logResult['recorded'])->toBeTrue()
        ->and(ProductionLog::query()->find($logResult['production_log_id'])?->eggs_collected)->toBe(180);

    // 7. RecordFarmActivityTool
    $activityTool = new RecordFarmActivityTool($team, $operator);
    expect($activityTool->shouldRequestApproval(new ToolRequest(['activity_type' => 'Vaccination', 'activity_date' => '2026-11-27'])))->toBeInstanceOf(Approval::class);
    expect(json_decode((string) (new RecordFarmActivityTool($team, $investor))->handle(new ToolRequest), true))->toHaveKey('error');
    expect(json_decode((string) $activityTool->handle(new ToolRequest(['activity_date' => '2026-11-27', 'activity_type' => '', 'description' => ''])), true))->toHaveKey('error');
    expect(json_decode((string) $activityTool->handle(new ToolRequest(['farm_id' => $otherFarm->id, 'activity_date' => '2026-11-27', 'activity_type' => 'Feeding', 'description' => 'Done'])), true))->toHaveKey('error');
    expect(json_decode((string) $activityTool->handle(new ToolRequest(['farm_id' => $farm->id, 'production_cycle_id' => $otherCycle->id, 'activity_date' => '2026-11-27', 'activity_type' => 'Feeding', 'description' => 'Done'])), true))->toHaveKey('error');

    $activityResult = json_decode((string) $activityTool->handle(new ToolRequest([
        'farm_id' => $farm->id,
        'production_cycle_id' => $cycle->id,
        'activity_date' => '2026-11-27',
        'activity_type' => 'Vaccination',
        'description' => 'Completed drinking water dose',
        'status' => 'invalid-status',
        'investor_safe_summary' => 'Scheduled vaccination completed.',
    ])), true);
    expect($activityResult['recorded'])->toBeTrue()
        ->and(FarmActivity::query()->find($activityResult['farm_activity_id'])?->investor_safe_summary)->toBe('Scheduled vaccination completed.');

    expect(AuditEvent::query()->where('team_id', $team->id)->where('action', 'like', 'assistant.%')->pluck('action')->all())
        ->toEqualCanonicalizing([
            'assistant.expense_recorded',
            'assistant.funding_phase_requested',
            'assistant.approval_decided',
            'assistant.funding_phase_released',
            'assistant.agreement_funding_updated',
            'assistant.daily_log_recorded',
            'assistant.farm_activity_recorded',
        ]);
});

test('assistant streams messages, handles pending approvals, isolates conversations per membership, and deletes chats', function () {
    $team = Team::factory()->pro()->create();
    $otherTeam = Team::factory()->pro()->create();
    $owner = attachTeamMember($team, TeamRole::Owner);
    $otherMember = attachTeamMember($team, TeamRole::Operator);
    $outsider = attachTeamMember($otherTeam, TeamRole::Owner);
    $farm = Farm::factory()->for($team)->create(['name' => 'Naivasha Horticulture Farm']);
    $category = ExpenseCategory::factory()->for($team)->create(['name' => 'Fertilizer']);
    $foreignFarm = Farm::factory()->for($otherTeam)->create(['name' => 'Another Workspace Farm']);
    $foreignCategory = ExpenseCategory::factory()->for($otherTeam)->create(['name' => 'Another Workspace Category']);
    TeamSetting::query()->create([
        'team_id' => $team->id,
        'setting_group' => 'finance',
        'setting_key' => 'default_currency',
        'value' => ['currency' => 'KES'],
    ]);

    $pendingApproval = new PendingApproval(
        id: 'call_expense_1',
        tool: 'RecordExpenseTool',
        arguments: ['farm_id' => $farm->id, 'expense_category_id' => $category->id, 'amount' => '8500.00', 'description' => 'Fertilizer'],
        reason: 'Record expense of 8500.00: Fertilizer',
    );

    $pendingApprovalEdit = new PendingApproval(
        id: 'call_expense_2',
        tool: 'RecordExpenseTool',
        arguments: ['farm_id' => $foreignFarm->id, 'expense_category_id' => $foreignCategory->id, 'amount' => '5000.00', 'description' => 'Layer feed'],
        reason: 'Record expense of 5000.00: Layer feed',
    );
    $pendingApprovalReject = new PendingApproval(
        id: 'call_expense_3',
        tool: 'RecordExpenseTool',
        arguments: ['farm_id' => 1, 'amount' => '5000.00', 'description' => 'Layer feed'],
        reason: 'Record expense of 5000.00: Layer feed',
    );

    FarmwellAssistant::fake([
        AgentResponse::fakeWithPendingApprovals([$pendingApproval]),
        'Recorded your 5000.00 expense.',
        AgentResponse::fakeWithPendingApprovals([$pendingApprovalEdit]),
        'Edited and recorded your expense.',
        AgentResponse::fakeWithPendingApprovals([$pendingApprovalReject]),
        'Cancelled cleanly.',
        fn () => throw new ApprovalMismatchException('Approvals expired', new Collection([$pendingApproval])),
    ]);

    $this->actingAs($owner);

    $streamResponse = $this->postJson(route('assistant.messages.store', $team), [
        'message' => 'Record a 5000 feed expense',
    ])->assertOk();

    $events = parseSsePayloads($streamResponse);
    $approvalEvent = collect($events)->firstWhere('type', 'tool_approval_request');
    $conversationEvent = collect($events)->firstWhere('type', 'conversation');

    expect($approvalEvent)->not->toBeNull()
        ->and($approvalEvent['approvals'][0]['id'])->toBe('call_expense_1')
        ->and($approvalEvent['approvals'][0]['arguments'])->toBe($pendingApproval->arguments)
        ->and($approvalEvent['approvals'][0]['fieldOptions'])->toBe([
            'farm_id' => [['id' => $farm->id, 'name' => 'Naivasha Horticulture Farm']],
            'expense_category_id' => [['id' => $category->id, 'name' => 'Fertilizer']],
        ])
        ->and($approvalEvent['approvals'][0]['amountCurrency'])->toBe('KES')
        ->and($conversationEvent['conversation_id'])->toBeString();

    $conversationId = $conversationEvent['conversation_id'];

    // Blocked while an approval is pending
    $this->postJson(route('assistant.messages.store', $team), [
        'conversation_id' => $conversationId,
        'message' => 'What else?',
    ])->assertStatus(409)
        ->assertJsonPath('pendingApprovals.0.fieldOptions.farm_id.0.name', 'Naivasha Horticulture Farm');

    // History returns messages & pending approval
    $this->getJson(route('assistant.index', ['current_team' => $team, 'conversation_id' => $conversationId]))
        ->assertOk()
        ->assertJsonPath('activeConversationId', $conversationId)
        ->assertJsonPath('pendingApprovals.0.fieldOptions.expense_category_id.0.name', 'Fertilizer');

    // Cross-member in same team & outsider in other team both get 404
    $this->actingAs($otherMember)
        ->getJson(route('assistant.index', ['current_team' => $team, 'conversation_id' => $conversationId]))
        ->assertNotFound();

    $this->actingAs($outsider)
        ->postJson(route('assistant.approvals.store', [$otherTeam, $conversationId]), [
            'decisions' => ['call_expense_1' => ['action' => 'approve']],
        ])->assertNotFound();

    // Owner resolves with approve, then resets a pending approval in DB to exercise edit & reject & error streams cleanly
    $this->actingAs($owner);
    $approveStream = $this->postJson(route('assistant.approvals.store', [$team, $conversationId]), [
        'decisions' => ['call_expense_1' => ['action' => 'approve']],
    ])->assertOk()->assertHeader(SignalQueuedWork::Header, 'after-stream');
    expect(collect(parseSsePayloads($approveStream))->pluck('type')->all())->toContain('text_delta', 'conversation');

    // Queue pending approval for edit flow (with explicit assistant_model configured)
    expect(config('ai.assistant_model'))->toBe('gemini-4-hydrogen')
        ->and(config('ai.summary_model'))->toBe('gemini-4-hydrogen');
    config(['ai.assistant_model' => 'gemini-3-flash']);
    $editPending = parseSsePayloads(
        $this->postJson(route('assistant.messages.store', $team), [
            'conversation_id' => $conversationId,
            'message' => 'Edit expense test',
        ])->assertOk(),
    );
    $editApproval = collect($editPending)->firstWhere('type', 'tool_approval_request')['approvals'][0];
    expect($editApproval['id'])->toBe('call_expense_2')
        ->and($editApproval['fieldOptions'])->toBe($approvalEvent['approvals'][0]['fieldOptions']);

    $editStream = $this->postJson(route('assistant.approvals.store', [$team, $conversationId]), [
        'decisions' => ['call_expense_2' => ['action' => 'edit', 'arguments' => ['amount' => '6000.00']]],
    ])->assertOk();
    expect(collect(parseSsePayloads($editStream))->pluck('type')->all())->toContain('text_delta');

    // Queue pending approval for reject flow
    $rejectPending = parseSsePayloads(
        $this->postJson(route('assistant.messages.store', $team), [
            'conversation_id' => $conversationId,
            'message' => 'Reject expense test',
        ])->assertOk(),
    );
    expect(collect($rejectPending)->firstWhere('type', 'tool_approval_request')['approvals'][0]['id'])->toBe('call_expense_3');

    $rejectStream = $this->postJson(route('assistant.approvals.store', [$team, $conversationId]), [
        'decisions' => ['call_expense_3' => ['action' => 'reject', 'reason' => 'No longer needed']],
    ])->assertOk();
    expect(collect(parseSsePayloads($rejectStream))->pluck('type')->all())->toContain('text_delta');

    // History returns tool_calls & answered state
    $membership = $team->memberships()->where('user_id', $owner->id)->firstOrFail();
    $askInputResult = (new AskUserInputTool($team, $owner))->handle(new ToolRequest([
        'title' => 'Funding Release Details',
        'description' => 'Matched MDSxclusive Farms',
        'submit_label' => 'Prepare release',
        'fields' => [
            'not-an-array',
            ['name' => '', 'label' => 'Missing name', 'type' => 'text'],
            ['name' => 'phase_name', 'label' => 'Phase name', 'type' => 'text', 'placeholder' => 'Phase 1', 'hint' => 'Brief title'],
            ['name' => 'amount', 'label' => 'Requested amount', 'type' => 'currency'],
            ['name' => 'category', 'label' => 'Category', 'type' => 'radio', 'options' => [
                'bad-opt',
                ['value' => '', 'label' => 'Empty value'],
                ['value' => 'seed', 'label' => 'Seeds & Fertilizer', 'hint' => 'Pre-planting inputs'],
            ]],
            ['name' => 'unknown_ctrl', 'label' => 'Extra', 'type' => 'bogus', 'required' => false, 'default_value' => 'N/A'],
        ],
    ]));

    ConversationMessage::query()->create([
        'id' => Str::uuid7()->toString(),
        'conversation_id' => $conversationId,
        'participant_type' => $membership->getMorphClass(),
        'participant_id' => $membership->getKey(),
        'agent' => FarmwellAssistant::class,
        'role' => 'assistant',
        'content' => 'Fill out the details below to continue.',
        'attachments' => [],
        'steps' => [[
            'text' => 'Fill out the details below to continue.',
            'tool_calls' => [
                [
                    'id' => 'call_input_1',
                    'name' => 'AskUserInputTool',
                    'arguments' => ['title' => 'Funding Release Details'],
                    'result' => $askInputResult,
                ],
                [
                    'id' => 'call_read_1',
                    'name' => 'GetFinanceSummaryTool',
                    'arguments' => [],
                    'result' => '{"currency":"NGN"}',
                ],
            ],
            'reasoning' => '',
        ]],
        'usage' => [],
        'meta' => [],
        'status' => 'completed',
    ]);

    $history = $this->getJson(route('assistant.index', ['current_team' => $team, 'conversation_id' => $conversationId]))
        ->assertOk()
        ->json();
    expect(collect($history['messages'])->pluck('tool_calls')->flatten(1)->isNotEmpty())->toBeTrue();
    $formMessage = collect($history['messages'])->firstWhere('input_form.ui_type', 'input_form');
    expect($formMessage)->not->toBeNull()
        ->and($formMessage['input_form']['title'])->toBe('Funding Release Details')
        ->and($formMessage['input_form']['fields'])->toHaveCount(4)
        ->and($formMessage['input_form']['fields'][2]['options'][0]['hint'])->toBe('Pre-planting inputs')
        ->and($formMessage['input_form']['fields'][3]['type'])->toBe('text')
        ->and($formMessage['input_form']['fields'][3]['required'])->toBeFalse()
        ->and(collect($formMessage['tool_calls'])->pluck('name')->all())->toBe(['GetFinanceSummaryTool']);

    $mismatchStream = $this->postJson(route('assistant.messages.store', $team), [
        'message' => 'Trigger mismatch',
    ])->assertOk();
    $mismatch = collect(parseSsePayloads($mismatchStream))->firstWhere('type', 'approval_mismatch');
    expect($mismatch['message'])->toBe('Approvals expired')
        ->and($mismatch['approvals'][0]['fieldOptions'])->toBe($approvalEvent['approvals'][0]['fieldOptions']);

    FarmwellAssistant::fake([
        fn () => throw new RuntimeException('Upstream error'),
    ]);
    $errorStream = $this->postJson(route('assistant.messages.store', $team), [
        'message' => 'Trigger failure',
    ])->assertOk();
    expect(collect(parseSsePayloads($errorStream))->firstWhere('type', 'error')['message'])
        ->toContain('could not complete');

    // Destroy deletes conversation & messages
    $this->deleteJson(route('assistant.conversations.destroy', [$team, $conversationId]))
        ->assertNoContent();
    expect(Conversation::query()->find($conversationId))->toBeNull();
});

test('assistant approval cards withhold farm and finance options from an investor without those permissions', function () {
    $team = Team::factory()->create();
    $investor = attachTeamMember($team, TeamRole::Investor);
    $farm = Farm::factory()->for($team)->create();
    $category = ExpenseCategory::factory()->for($team)->create();

    FarmwellAssistant::fake([
        AgentResponse::fakeWithPendingApprovals([new PendingApproval(
            id: 'restricted_expense',
            tool: 'RecordExpenseTool',
            arguments: ['farm_id' => $farm->id, 'expense_category_id' => $category->id, 'amount' => '25.00'],
            reason: 'Review proposed expense',
        )]),
    ]);

    $events = parseSsePayloads($this->actingAs($investor)->postJson(route('assistant.messages.store', $team), [
        'message' => 'Review proposed expense',
    ])->assertOk());

    $approval = collect($events)->firstWhere('type', 'tool_approval_request')['approvals'][0];
    expect($approval['fieldOptions'])->toBe(['farm_id' => [], 'expense_category_id' => []])
        ->and($approval['amountCurrency'])->toBeNull();
});

test('impersonating a same-team member scopes conversations and allows switching and deleting their chats', function () {
    $team = Team::factory()->create();
    $admin = User::factory()->create(['platform_role' => PlatformRole::SuperAdmin]);
    $team->members()->attach($admin, ['role' => TeamRole::Investor->value]);
    $admin->switchTeam($team);

    $owner = attachTeamMember($team, TeamRole::Owner);

    FarmwellAssistant::fake([
        'Admin summary response.',
        'Owner chat one response.',
        'Owner chat two response.',
    ]);

    $this->actingAs($admin);
    $adminEvents = parseSsePayloads(
        $this->postJson(route('assistant.messages.store', $team), [
            'message' => 'Admin investment balance',
        ])->assertOk(),
    );
    $adminConversationId = collect($adminEvents)->firstWhere('type', 'conversation')['conversation_id'];

    $this->post(route('platform.impersonate.store'), [
        'user_id' => $owner->id,
        'reason' => 'Verify owner assistant history and deletion',
    ])->assertRedirect(route('dashboard', $team));

    expect(auth()->id())->toBe($owner->id);

    // Impersonated owner does not see or delete admin's same-team conversation
    $this->getJson(route('assistant.index', $team))
        ->assertOk()
        ->assertJsonPath('conversations', [])
        ->assertJsonPath('activeConversationId', null);

    $this->getJson(route('assistant.index', ['current_team' => $team, 'conversation_id' => $adminConversationId]))
        ->assertNotFound();

    $this->deleteJson(route('assistant.conversations.destroy', [$team, $adminConversationId]))
        ->assertNotFound();
    expect(Conversation::query()->find($adminConversationId))->not->toBeNull();

    // Create two conversations as impersonated owner, switch between them, and delete one
    $ownerChatOneId = collect(parseSsePayloads(
        $this->postJson(route('assistant.messages.store', $team), [
            'message' => 'First owner question',
        ])->assertOk(),
    ))->firstWhere('type', 'conversation')['conversation_id'];

    $ownerChatTwoId = collect(parseSsePayloads(
        $this->postJson(route('assistant.messages.store', $team), [
            'message' => 'Second owner question',
        ])->assertOk(),
    ))->firstWhere('type', 'conversation')['conversation_id'];

    $this->getJson(route('assistant.index', ['current_team' => $team, 'conversation_id' => $ownerChatOneId]))
        ->assertOk()
        ->assertJsonPath('activeConversationId', $ownerChatOneId)
        ->assertJsonCount(2, 'conversations');

    $deleteResponse = $this->deleteJson(route('assistant.conversations.destroy', [$team, $ownerChatOneId]))
        ->assertNoContent();
    expect($deleteResponse->getContent())->toBe('');
    expect(Conversation::query()->find($ownerChatOneId))->toBeNull()
        ->and(Conversation::query()->find($ownerChatTwoId))->not->toBeNull();

    $this->getJson(route('assistant.index', $team))
        ->assertOk()
        ->assertJsonCount(1, 'conversations')
        ->assertJsonPath('activeConversationId', $ownerChatTwoId);

    // Stopping impersonation restores admin's own conversation intact and deletable
    $this->delete(route('platform.impersonate.destroy'))
        ->assertRedirect(route('platform.index'));

    $this->getJson(route('assistant.index', $team))
        ->assertOk()
        ->assertJsonCount(1, 'conversations')
        ->assertJsonPath('activeConversationId', $adminConversationId);

    $this->deleteJson(route('assistant.conversations.destroy', [$team, $adminConversationId]))
        ->assertNoContent();
    expect(Conversation::query()->find($adminConversationId))->toBeNull();
});

test('a paused assistant turn waits for both cards and records the confirmed decisions', function (
    string $fundingChoice,
    array $planChoice,
    ApprovalRequestStatus $expectedPlanStatus,
) {
    $team = Team::factory()->pro()->create();
    $investor = attachTeamMember($team, TeamRole::Investor);
    $requester = attachTeamMember($team, TeamRole::Admin);
    $farm = Farm::factory()->for($team)->create();
    $agreement = InvestorAgreement::factory()->for($team)->for($farm)->for($investor, 'investor')->create();
    $phase = FundingPhase::factory()->for($team)->for($farm)->for($agreement)->create([
        'status' => FundingPhaseStatus::Requested,
        'requested_amount_minor' => 245_000_00,
        'approved_amount_minor' => 0,
        'externally_released_amount_minor' => 0,
    ]);
    $funding = ApprovalRequest::factory()->for($team)->for($agreement)->for($phase, 'subject')->create([
        'request_type' => ApprovalRequestType::FundingRelease,
        'status' => ApprovalRequestStatus::ClarificationRequested,
        'requested_by_id' => $requester->id,
        'requested_amount_minor' => 245_000_00,
    ]);
    $plan = ApprovalRequest::factory()->for($team)->for($agreement)->create([
        'request_type' => ApprovalRequestType::PlanChange,
        'status' => ApprovalRequestStatus::ClarificationRequested,
        'requested_by_id' => $requester->id,
    ]);

    FarmwellAssistant::fake([
        AgentResponse::fakeWithPendingApprovals([
            new PendingApproval('call_funding', 'DecideApprovalRequestTool', [
                'approval_request_id' => $funding->id,
                'decision' => 'approved',
                'approved_amount' => '245000.00',
            ], 'Submit decision for funding request'),
            new PendingApproval('call_plan', 'DecideApprovalRequestTool', [
                'approval_request_id' => $plan->id,
                'decision' => 'approved',
            ], 'Submit decision for plan change'),
        ]),
        'The selected decision has been recorded.',
    ]);

    $events = collect(parseSsePayloads($this->actingAs($investor)->postJson(
        route('assistant.messages.store', $team),
        ['message' => 'Prepare approval for both requests.'],
    )->assertOk()));
    expect(array_column($events->firstWhere('type', 'tool_approval_request')['approvals'], 'id'))
        ->toBe(['call_funding', 'call_plan']);

    $conversationId = $events->firstWhere('type', 'conversation')['conversation_id'];
    $url = route('assistant.approvals.store', [$team, $conversationId]);

    $this->postJson($url, [
        'decisions' => ['call_funding' => ['action' => 'approve']],
    ])->assertConflict()
        ->assertJsonPath('approvals.0.id', 'call_funding')
        ->assertJsonPath('approvals.1.id', 'call_plan');

    expect($funding->fresh()->status)->toBe(ApprovalRequestStatus::ClarificationRequested)
        ->and($plan->fresh()->status)->toBe(ApprovalRequestStatus::ClarificationRequested);

    $this->assertDatabaseCount('workspace_notifications', 0);
    $submitted = collect(parseSsePayloads($this->postJson($url, [
        'decisions' => [
            'call_funding' => ['action' => $fundingChoice],
            'call_plan' => $planChoice,
        ],
    ])->assertOk()));

    expect($submitted->pluck('type')->all())->not->toContain('approval_mismatch', 'error')
        ->and($funding->fresh()->status)->toBe($fundingChoice === 'approve' ? ApprovalRequestStatus::Approved : ApprovalRequestStatus::ClarificationRequested)
        ->and($phase->fresh()->approved_amount_minor)->toBe($fundingChoice === 'approve' ? 245_000_00 : 0)
        ->and($plan->fresh()->status)->toBe($expectedPlanStatus);

    $expectedIds = collect([$funding, $plan])->filter(fn ($request) => $request->fresh()->status === ApprovalRequestStatus::Approved)->pluck('id');
    $this->assertDatabaseCount('workspace_notifications', $expectedIds->count());
    expect(WorkspaceNotification::where('user_id', $requester->id)->where('kind', 'approval.approved')->pluck('subject_id')->all())
        ->toEqualCanonicalizing($expectedIds->all());
})->with([
    'approve both requests' => ['approve', ['action' => 'approve'], ApprovalRequestStatus::Approved],
    'decline both proposed actions' => ['reject', ['action' => 'reject'], ApprovalRequestStatus::ClarificationRequested],
    'approve funding and decline the other action' => [
        'approve',
        ['action' => 'reject', 'reason' => 'Declined by user.'],
        ApprovalRequestStatus::ClarificationRequested,
    ],
]);

test('assistant reads the same visible named budgets through a real SDK tool call', function () {
    $team = Team::factory()->pro()->create();
    $farm = Farm::factory()->for($team)->create(['name' => 'Naivasha Horticulture Farm']);
    $owner = attachTeamMember($team);
    Budget::factory()->for($team)->for($farm)->create(['name' => 'Seedling budget']);
    $otherTeam = Team::factory()->create();
    Budget::factory()->for($otherTeam)->for(Farm::factory()->for($otherTeam))->create(['name' => 'Other farm confidential budget']);

    FarmwellAssistant::fake([
        new ToolCall('call_budgets', 'QueryWorkspaceTool', ['resource' => 'budgets', 'section' => 'budgets']),
        'Here is your budget.',
    ]);

    $events = parseSsePayloads($this->actingAs($owner)->postJson(route('assistant.messages.store', $team), [
        'message' => 'Show me my budgets',
    ])->assertOk());

    $results = collect($events)->firstWhere('type', 'tool_result');
    expect(json_encode($results, JSON_THROW_ON_ERROR))->toContain('Seedling budget', 'Naivasha Horticulture Farm')
        ->not->toContain('Other farm confidential budget', 'permissions');
});

test('assistant schedules a task and edits a budget only after their confirmation cards are approved', function (bool $approveTask) {
    $team = Team::factory()->pro()->create();
    $owner = attachTeamMember($team);
    $assignee = attachTeamMember($team, TeamRole::Operator);
    $farm = Farm::factory()->for($team)->create();
    $budget = Budget::factory()->for($team)->for($farm)->create(['name' => 'Initial budget', 'notes' => 'Keep these notes']);

    FarmwellAssistant::fake([
        AgentResponse::fakeWithPendingApprovals([
            new PendingApproval('call_task', 'ScheduleFarmTaskTool', [
                'farm_id' => $farm->id,
                'title' => 'Inspect seedlings',
                'assigned_to_id' => $assignee->id,
                'due_on' => '2026-12-06',
                'reminder_at' => '2026-12-06T09:30:00+03:00',
            ]),
            new PendingApproval('call_budget', 'UpdateBudgetTool', [
                'budget_id' => $budget->id,
                'name' => 'Seedling budget',
                'status' => $budget->status->value,
            ]),
        ]),
        'Both choices were processed.',
    ]);

    $events = collect(parseSsePayloads($this->actingAs($owner)->postJson(route('assistant.messages.store', $team), [
        'message' => 'Schedule the field task and rename my budget.',
    ])->assertOk()));
    $cards = $events->firstWhere('type', 'tool_approval_request')['approvals'];
    expect(array_column($cards, 'id'))->toBe(['call_task', 'call_budget'])
        ->and($cards[0]['fieldOptions']['assigned_to_id'])->toBe([['id' => $assignee->id, 'name' => $assignee->name]])
        ->and($cards[1]['fieldOptions']['budget_id'])->toBe([['id' => $budget->id, 'name' => 'Initial budget']]);
    expect($budget->fresh()->name)->toBe('Initial budget');
    $this->assertDatabaseCount('farm_tasks', 0);
    $this->assertDatabaseCount('workspace_notifications', 0);

    $submitted = collect(parseSsePayloads($this->postJson(route('assistant.approvals.store', [
        $team, $events->firstWhere('type', 'conversation')['conversation_id'],
    ]), [
        'decisions' => [
            'call_task' => ['action' => $approveTask ? 'approve' : 'reject'],
            'call_budget' => ['action' => 'approve'],
        ],
    ])->assertOk()));

    expect($submitted->pluck('type')->all())->not->toContain('approval_mismatch', 'error')
        ->and($budget->fresh()->name)->toBe('Seedling budget')
        ->and($budget->fresh()->notes)->toBe('Keep these notes');
    $changes = $submitted->where('type', 'tool_result')->where('workspace_changed', true)->pluck('tool_id');
    expect($changes->all())->toEqualCanonicalizing($approveTask ? ['call_task', 'call_budget'] : ['call_budget']);

    if ($approveTask) {
        $task = FarmTask::query()->where('title', 'Inspect seedlings')->sole();
        expect($task->assigned_to_id)->toBe($assignee->id)
            ->and($task->reminder_at->utc()->format('H:i'))->toBe('06:30');
        $this->assertDatabaseHas('workspace_notifications', ['kind' => 'task.assigned', 'user_id' => $assignee->id]);
    } else {
        $this->assertDatabaseCount('farm_tasks', 0);
        $this->assertDatabaseCount('workspace_notifications', 0);
    }
})->with([true, false]);

test('assistant writes keep the web form validation and reject records outside the workspace', function () {
    $team = Team::factory()->pro()->create();
    $owner = attachTeamMember($team);
    $farm = Farm::factory()->for($team)->create();
    $otherTeam = Team::factory()->create();
    $foreignBudget = Budget::factory()->for($otherTeam)->for(Farm::factory()->for($otherTeam))->create(['name' => 'Other workspace budget']);
    $outsider = attachTeamMember($otherTeam, TeamRole::Operator);

    FarmwellAssistant::fake([
        AgentResponse::fakeWithPendingApprovals([
            new PendingApproval('call_invalid', 'ScheduleFarmTaskTool', [
                'farm_id' => $farm->id, 'title' => 'Invalid assignee', 'assigned_to_id' => $outsider->id, 'due_on' => '2026-12-06',
            ]),
            new PendingApproval('call_foreign', 'UpdateBudgetTool', [
                'budget_id' => $foreignBudget->id, 'name' => 'Should not be written', 'status' => $foreignBudget->status->value,
            ]),
        ]),
        'Those changes could not be made.',
    ]);

    $events = collect(parseSsePayloads($this->actingAs($owner)->postJson(route('assistant.messages.store', $team), [
        'message' => 'Assign the task and edit a budget.',
    ])->assertOk()));
    $submitted = collect(parseSsePayloads($this->postJson(route('assistant.approvals.store', [
        $team, $events->firstWhere('type', 'conversation')['conversation_id'],
    ]), [
        'decisions' => ['call_invalid' => ['action' => 'approve'], 'call_foreign' => ['action' => 'approve']],
    ])->assertOk()));

    expect(json_encode($submitted->where('type', 'tool_result')->values(), JSON_THROW_ON_ERROR))
        ->toContain('The assigned user must belong to this team', 'The record is unavailable or you do not have permission')
        ->and($foreignBudget->fresh()->name)->toBe('Other workspace budget');
    expect($submitted->where('type', 'tool_result')->pluck('successful')->all())->toBe([false, false])
        ->and($submitted->where('type', 'tool_result')->pluck('workspace_changed')->all())->toBe([false, false]);
    $this->assertDatabaseCount('farm_tasks', 0);
    $this->assertDatabaseCount('workspace_notifications', 0);
});

test('assistant queries reject unsupported resources, sections and missing record selections', function () {
    $team = Team::factory()->pro()->create();
    $operator = attachTeamMember($team, TeamRole::Operator);
    FarmwellAssistant::fake([
        new ToolCall('call_forbidden', 'QueryWorkspaceTool', ['resource' => 'budgets']),
        new ToolCall('call_section', 'QueryWorkspaceTool', ['resource' => 'tasks', 'section' => 'auth']),
        new ToolCall('call_without_farm', 'QueryWorkspaceTool', ['resource' => 'farm']),
        'Please choose a farm.',
    ]);

    $results = collect(parseSsePayloads($this->actingAs($operator)->postJson(route('assistant.messages.store', $team), [
        'message' => 'Look up records.',
    ])->assertOk()))->where('type', 'tool_result');

    expect(json_encode($results, JSON_THROW_ON_ERROR))->toContain(
        'You do not have access to this workspace resource.',
        'That section is unavailable for this resource.',
        'A valid farm_id is required.',
    );
});

test('assistant reads cycle PDF links, filters named records and keeps private props out of results', function () {
    $team = Team::factory()->pro()->create();
    $owner = attachTeamMember($team);
    $farm = Farm::factory()->for($team)->create();
    $cycle = ProductionCycle::factory()->for($team)->for($farm)->create();
    Budget::factory()->for($team)->for($farm)->create(['name' => 'Seeds early', 'created_at' => '2026-11-01']);
    Budget::factory()->for($team)->for($farm)->create(['name' => 'Seeds late', 'created_at' => '2026-11-15']);
    Budget::factory()->for($team)->for($farm)->create(['name' => 'Fertilizer']);
    Expense::factory()->for($team)->for($farm)->create(['description' => 'Purchased carrots']);
    Expense::factory()->for($team)->for($farm)->create(['description' => 'Purchased boots']);

    FarmwellAssistant::fake([
        new ToolCall('cycle_pdf', 'QueryWorkspaceTool', ['resource' => 'production_cycle', 'section' => 'cycle', 'farm_id' => $farm->id, 'production_cycle_id' => $cycle->id]),
        new ToolCall('budgets_search', 'QueryWorkspaceTool', ['resource' => 'budgets', 'search' => 'seeds', 'limit' => 1, 'page' => 2]),
        new ToolCall('expenses_search', 'QueryWorkspaceTool', ['resource' => 'expenses', 'section' => 'expenses', 'search' => 'carrots']),
        'Here are the matching records.',
    ]);

    $results = collect(parseSsePayloads($this->actingAs($owner)->postJson(route('assistant.messages.store', $team), [
        'message' => 'Show the cycle, budgets for seeds, and carrots expenses.',
    ])->assertOk()))->where('type', 'tool_result')->values();

    expect(json_decode($results[0]['result'], true, flags: JSON_THROW_ON_ERROR)['summary_pdf'])
        ->toBe(route('farms.production-cycles.summary-pdf', [$team, $farm, $cycle], absolute: false));
    expect(json_encode($results[1], JSON_THROW_ON_ERROR))
        ->toContain('Seeds early')
        ->not->toContain('Seeds late', 'Fertilizer');
    expect(json_encode($results[2], JSON_THROW_ON_ERROR))->toContain('Purchased carrots')->not->toContain('Purchased boots');
});

test('assistant returns report download links scoped to the visible budget', function () {
    $team = Team::factory()->pro()->create();
    $owner = attachTeamMember($team);
    $farm = Farm::factory()->for($team)->create();
    $budget = Budget::factory()->for($team)->for($farm)->create();
    $artifact = [
        'team_id' => $team->id,
        'farm_id' => $farm->id,
        'generated_by_id' => $owner->id,
        'type' => 'budget_variance',
        'period_start' => '2026-10-01',
        'period_end' => '2026-11-01',
        'filters' => ['budget_id' => $budget->id],
        'document' => '',
    ];
    $ready = ReportArtifact::create([...$artifact, 'status' => 'ready']);
    $queued = ReportArtifact::create([...$artifact, 'status' => 'queued']);

    FarmwellAssistant::fake([
        new ToolCall('exports', 'QueryWorkspaceTool', ['resource' => 'budget_exports', 'budget_id' => $budget->id]),
        new ToolCall('inbox', 'QueryWorkspaceTool', ['resource' => 'notifications']),
        'Here are the reports.',
    ]);

    $results = collect(parseSsePayloads($this->actingAs($owner)->postJson(route('assistant.messages.store', $team), [
        'message' => 'Show budget reports and my inbox.',
    ])->assertOk()))->where('type', 'tool_result')->values();

    $exports = collect(json_decode($results[0]['result'], true, flags: JSON_THROW_ON_ERROR)['data']['exports'])->keyBy('id');
    expect($exports[$ready->id]['download_url'])->toBe(route('finance.budget-exports.download', [$team, $budget, $ready->id], absolute: false))
        ->and($exports[$queued->id])->not->toHaveKey('download_url');
    expect(json_encode($results[1], JSON_THROW_ON_ERROR))->toContain('notifications');
});

test('assistant approval preserves workspace settings controls and report throttling', function () {
    $team = Team::factory()->pro()->create();
    $owner = attachTeamMember($team);
    $farm = Farm::factory()->for($team)->create();
    $budget = Budget::factory()->for($team)->for($farm)->create();
    $limitKey = md5('report-generation'.$owner->id);

    FarmwellAssistant::fake([
        AgentResponse::fakeWithPendingApprovals([
            new PendingApproval('no_digest', 'UpdateDailyFarmDigestTool', ['value' => ['enabled' => false]]),
            new PendingApproval('invalid_nested', 'UpdateInvestorTransparencyTool', ['value' => ['enabled' => true, 'plan' => 'investor_pilot']]),
            new PendingApproval('invalid_scalar', 'UpdateDailyFarmDigestTool', ['value' => 'enabled']),
            new PendingApproval('export', 'GenerateBudgetExportTool', ['budget_id' => $budget->id, 'period_start' => '2026-10-01', 'period_end' => '2026-11-01']),
        ]),
        'The digest setting was updated.',
    ]);

    $events = collect(parseSsePayloads($this->actingAs($owner)->postJson(route('assistant.messages.store', $team), [
        'message' => 'Turn off daily digests and generate a budget export.',
    ])->assertOk()));

    for ($attempt = 0; $attempt < 10; $attempt++) {
        RateLimiter::hit($limitKey);
    }

    $submitted = collect(parseSsePayloads($this->postJson(route('assistant.approvals.store', [
        $team, $events->firstWhere('type', 'conversation')['conversation_id'],
    ]), [
        'decisions' => [
            'no_digest' => ['action' => 'approve'],
            'invalid_nested' => ['action' => 'approve'],
            'invalid_scalar' => ['action' => 'approve'],
            'export' => ['action' => 'approve'],
        ],
    ])->assertOk()));

    expect(json_encode($submitted->where('type', 'tool_result')->values(), JSON_THROW_ON_ERROR))
        ->toContain('The operation contains unsupported form fields.', 'Too many requests. Try again shortly.');
    $setting = TeamSetting::query()->whereBelongsTo($team)->where('setting_key', 'daily_reminders')->sole();
    expect($setting->value['enabled'])->toBeFalse();
    $this->assertDatabaseMissing('team_settings', ['team_id' => $team->id, 'setting_key' => 'investor_mode']);
    $this->assertDatabaseCount('report_artifacts', 0);
});

test('assistant lets a manager decide a plan change and keeps funding decisions with the investor', function () {
    $team = Team::factory()->pro()->create();
    $owner = attachTeamMember($team);
    $investor = attachTeamMember($team, TeamRole::Investor);
    $farm = Farm::factory()->for($team)->create();
    $agreement = InvestorAgreement::factory()->for($team)->for($farm)->for($investor, 'investor')->create();
    $plan = ApprovalRequest::factory()->for($team)->for($agreement)->create([
        'status' => ApprovalRequestStatus::Pending, 'request_type' => ApprovalRequestType::PlanChange,
    ]);
    $funding = ApprovalRequest::factory()->for($team)->for($agreement)->create([
        'status' => ApprovalRequestStatus::Pending, 'request_type' => ApprovalRequestType::FundingRelease,
    ]);

    FarmwellAssistant::fake([
        AgentResponse::fakeWithPendingApprovals([
            new PendingApproval('review_plan', 'DecideWorkspaceApprovalTool', [
                'approval_request_id' => $plan->id, 'status' => 'approved', 'review_token' => $plan->reviewToken(),
            ]),
            new PendingApproval('review_funding', 'DecideWorkspaceApprovalTool', [
                'approval_request_id' => $funding->id, 'status' => 'approved', 'review_token' => $funding->reviewToken(),
            ]),
        ]),
        'I checked both requests.',
    ]);

    $events = collect(parseSsePayloads($this->actingAs($owner)->postJson(route('assistant.messages.store', $team), [
        'message' => 'Make the decisions available to me.',
    ])->assertOk()));
    $this->postJson(route('assistant.approvals.store', [
        $team, $events->firstWhere('type', 'conversation')['conversation_id'],
    ]), ['decisions' => ['review_plan' => ['action' => 'approve'], 'review_funding' => ['action' => 'approve']]])->assertOk()->streamedContent();

    expect($plan->fresh()->status)->toBe(ApprovalRequestStatus::Approved)
        ->and($funding->fresh()->status)->toBe(ApprovalRequestStatus::Pending);
});

test('assistant updates a budget line and a member securely and refuses to cancel a different workspace invitation', function () {
    $team = Team::factory()->pro()->create();
    $owner = attachTeamMember($team);
    $operator = attachTeamMember($team, TeamRole::Operator);
    $farm = Farm::factory()->for($team)->create();
    $budget = Budget::factory()->for($team)->for($farm)->create();
    $line = BudgetLine::factory()->for($budget)->create();
    $otherInvitation = TeamInvitation::factory()->create();

    FarmwellAssistant::fake([
        AgentResponse::fakeWithPendingApprovals([
            new PendingApproval('line', 'UpdateBudgetLineTool', [
                'budget_id' => $budget->id, 'budget_line_id' => $line->id, 'description' => 'Planting tools', 'planned_amount' => 75, 'sort_order' => 1,
            ]),
            new PendingApproval('member', 'UpdateWorkspaceMemberRoleTool', ['member_id' => $operator->id, 'role' => 'admin']),
            new PendingApproval('invitation', 'CancelWorkspaceInvitationTool', ['invitation_code' => $otherInvitation->code]),
        ]),
        'I processed the choices.',
    ]);

    $events = collect(parseSsePayloads($this->actingAs($owner)->postJson(route('assistant.messages.store', $team), [
        'message' => 'Update those records.',
    ])->assertOk()));
    $submitted = collect(parseSsePayloads($this->postJson(route('assistant.approvals.store', [
        $team, $events->firstWhere('type', 'conversation')['conversation_id'],
    ]), [
        'decisions' => ['line' => ['action' => 'approve'], 'member' => ['action' => 'approve'], 'invitation' => ['action' => 'approve']],
    ])->assertOk()));

    expect($line->fresh()->description)->toBe('Planting tools')
        ->and($line->fresh()->planned_amount_minor)->toBe(7500)
        ->and($operator->fresh()->teamRole($team))->toBe(TeamRole::Admin)
        ->and($otherInvitation->fresh())->not->toBeNull();
    expect($submitted->firstWhere('tool_id', 'invitation')['result'])->toContain('The record is unavailable or you do not have permission.');
});

test('assistant shows the saved budget and line names and preserves them when approving an amount-only change', function () {
    $team = Team::factory()->pro()->create(['name' => 'Farmwell Notification Test']);
    $owner = attachTeamMember($team);
    $farm = Farm::factory()->for($team)->create(['name' => 'Notification test plot']);
    $budget = Budget::factory()->for($team)->for($farm)->create(['name' => 'Assistant QA 1 Dec 2026']);
    $category = ExpenseCategory::factory()->for($team)->create(['name' => 'Seeds/Stock']);
    $line = BudgetLine::factory()->for($budget)->create([
        'expense_category_id' => $category->id,
        'description' => 'Synthetic seed line',
        'planned_amount_minor' => 1250,
        'sort_order' => 3,
    ]);

    FarmwellAssistant::fake([
        AgentResponse::fakeWithPendingApprovals([
            new PendingApproval('call_line', 'UpdateBudgetLineTool', [
                'budget_id' => $budget->id,
                'budget_line_id' => $line->id,
                'planned_amount' => '17.50',
            ]),
            new PendingApproval('call_task', 'ScheduleFarmTaskTool', [
                'farm_id' => $farm->id,
                'title' => 'Assistant QA Decline Marker 103',
                'due_on' => '2026-12-07',
                'investor_visible' => false,
            ]),
        ]),
        'Both choices were processed.',
    ]);

    $events = collect(parseSsePayloads($this->actingAs($owner)->postJson(route('assistant.messages.store', $team), [
        'message' => 'Please prepare two separate confirmation cards. First, change the planned amount of the existing Synthetic seed line in the draft budget Assistant QA 1 Dec 2026 to NGN 17.50, keeping the line name and Seeds/Stock category. Second, schedule an unassigned test task named Assistant QA Decline Marker 103 on Notification test plot, due on 2026-12-07, with no reminder and no investor visibility.',
    ])->assertOk()));

    $approvals = $events->firstWhere('type', 'tool_approval_request')['approvals'];
    $conversationId = $events->firstWhere('type', 'conversation')['conversation_id'];
    expect(array_column($approvals, 'id'))->toBe(['call_line', 'call_task']);
    expect($approvals[0]['fieldOptions'])->toBe([
        'budget_id' => [['id' => $budget->id, 'name' => 'Assistant QA 1 Dec 2026']],
        'budget_line_id' => [['id' => $line->id, 'name' => 'Synthetic seed line']],
    ]);
    expect($line->refresh()->planned_amount_minor)->toBe(1250);

    $this->getJson(route('assistant.index', ['current_team' => $team, 'conversation_id' => $conversationId]))
        ->assertOk()
        ->assertJsonPath('pendingApprovals.0.fieldOptions', $approvals[0]['fieldOptions']);

    $submitted = collect(parseSsePayloads($this->postJson(route('assistant.approvals.store', [
        $team, $conversationId,
    ]), [
        'decisions' => ['call_line' => ['action' => 'approve'], 'call_task' => ['action' => 'reject']],
    ])->assertOk()));

    $changes = $submitted->where('type', 'tool_result')->where('workspace_changed', true)->pluck('tool_id');
    expect($changes->all())->toBe(['call_line']);
    expect($line->refresh()->planned_amount_minor)->toBe(1750)
        ->and($line->description)->toBe('Synthetic seed line')
        ->and($line->expense_category_id)->toBe($category->id)
        ->and($line->sort_order)->toBe(3);
    $this->assertDatabaseCount('farm_tasks', 0);
});

test('assistant withholds budget confirmation names for unrelated records and users without finance access', function () {
    $team = Team::factory()->pro()->create();
    $owner = attachTeamMember($team);
    $investor = attachTeamMember($team, TeamRole::Investor);
    $budget = Budget::factory()->for($team)->create(['name' => 'Visible budget']);
    $line = BudgetLine::factory()->for($budget)->create();
    $otherBudget = Budget::factory()->for($team)->create();
    $otherLine = BudgetLine::factory()->for($otherBudget)->create();
    $foreignLine = BudgetLine::factory()->create();
    $approval = fn (string $id, mixed $budgetId, mixed $lineId): PendingApproval => new PendingApproval($id, 'UpdateBudgetLineTool', [
        'budget_id' => $budgetId, 'budget_line_id' => $lineId, 'planned_amount' => '17.50',
    ]);

    FarmwellAssistant::fake([
        AgentResponse::fakeWithPendingApprovals([
            $approval('valid', $otherBudget->id, $otherLine->id),
            $approval('mismatched', $budget->id, $otherLine->id),
            $approval('foreign', $foreignLine->budget_id, $foreignLine->id),
            $approval('invalid', true, '999999999999999999999999'),
        ]),
        AgentResponse::fakeWithPendingApprovals([$approval('restricted', $budget->id, $line->id)]),
    ]);

    $events = collect(parseSsePayloads($this->actingAs($owner)->postJson(route('assistant.messages.store', $team), [
        'message' => 'Show the budget line edits for review.',
    ])->assertOk()));
    $options = array_column($events->firstWhere('type', 'tool_approval_request')['approvals'], 'fieldOptions', 'id');
    expect($options['valid']['budget_line_id'])->toBe([['id' => $otherLine->id, 'name' => $otherLine->description]])
        ->and($options['mismatched'])->toBe(['budget_id' => [['id' => $budget->id, 'name' => 'Visible budget']], 'budget_line_id' => []])
        ->and($options['foreign'])->toBe(['budget_id' => [], 'budget_line_id' => []])
        ->and($options['invalid'])->toBe(['budget_id' => [], 'budget_line_id' => []]);

    $events = collect(parseSsePayloads($this->actingAs($investor)->postJson(route('assistant.messages.store', $team), [
        'message' => 'Show a budget line edit for review.',
    ])->assertOk()));
    expect($events->firstWhere('type', 'tool_approval_request')['approvals'][0]['fieldOptions'])->toBe(['budget_id' => [], 'budget_line_id' => []]);
});

test('a farm operator reviews a field log by named cycle and field, then approves it with an edit', function () {
    $team = Team::factory()->pro()->create();
    $operator = attachTeamMember($team, TeamRole::Operator);
    $farm = Farm::factory()->for($team)->create(['name' => 'Riverside Farm']);
    $unit = ProductionUnit::factory()->for($farm)->create(['name' => 'North Field']);
    $cycle = ProductionCycle::factory()->for($farm)->create(['name' => 'Rainy Season Peppers']);
    $log = [
        'farm_id' => $farm->id,
        'production_unit_id' => $unit->id,
        'production_cycle_id' => $cycle->id,
        'activity_type' => 'Irrigation',
        'activity_date' => '2026-12-01',
        'description' => 'Watered peppers',
    ];
    FarmwellAssistant::fake([
        AgentResponse::fakeWithPendingApprovals([
            new PendingApproval('diary', 'RecordFieldDiaryActivityTool', $log),
        ]),
        'Saved your diary entry.',
    ]);

    $events = collect(parseSsePayloads($this->actingAs($operator)->postJson(route('assistant.messages.store', $team), [
        'message' => 'Log irrigation for Rainy Season Peppers in North Field.',
    ])->assertOk()));
    $card = $events->firstWhere('type', 'tool_approval_request')['approvals'][0];
    expect($card['fieldOptions']['production_unit_id'])->toBe([['id' => $unit->id, 'name' => 'North Field']])
        ->and($card['fieldOptions']['production_cycle_id'])->toBe([['id' => $cycle->id, 'name' => 'Rainy Season Peppers']])
        ->and($card['arguments'])->toBe($log);

    $results = collect(parseSsePayloads($this->postJson(route('assistant.approvals.store', [
        $team, $events->firstWhere('type', 'conversation')['conversation_id'],
    ]), [
        'decisions' => ['diary' => ['action' => 'edit', 'arguments' => [...$log, 'description' => 'Watered peppers for 20 minutes']]],
    ])->assertOk()));
    expect($results->firstWhere('type', 'tool_result')['workspace_changed'])->toBeTrue();
    $this->assertDatabaseHas('farm_activities', [
        'team_id' => $team->id,
        'farm_id' => $farm->id,
        'production_unit_id' => $unit->id,
        'production_cycle_id' => $cycle->id,
        'recorded_by_id' => $operator->id,
        'description' => 'Watered peppers for 20 minutes',
    ]);
});

test('the model receives the saved diary text and nested budget amount after confirmation edits', function () {
    $team = Team::factory()->pro()->create();
    $owner = attachTeamMember($team);
    $farm = Farm::factory()->for($team)->create();
    $category = ExpenseCategory::factory()->for($team)->create();
    $diary = [
        'farm_id' => $farm->id, 'activity_date' => '2026-12-01',
        'activity_type' => 'Irrigation', 'description' => 'Watered peppers', 'status' => 'completed',
    ];
    $line = ['expense_category_id' => $category->id, 'description' => 'Seeds', 'planned_amount' => '10.00'];
    $budget = ['farm_id' => $farm->id, 'name' => 'Recap QA draft', 'lines' => [$line]];

    $sse = fn (array $events): string => collect($events)
        ->map(fn (array $event): string => 'data: '.json_encode($event, JSON_THROW_ON_ERROR)."\n\n")
        ->implode('');
    $calls = [
        ['id' => 'fc_diary', 'call_id' => 'call_diary', 'name' => 'RecordFieldDiaryActivityTool', 'arguments' => json_encode($diary, JSON_THROW_ON_ERROR)],
        ['id' => 'fc_budget', 'call_id' => 'call_budget', 'name' => 'CreateBudgetTool', 'arguments' => json_encode($budget, JSON_THROW_ON_ERROR)],
    ];
    $proposal = [];

    foreach ($calls as $index => $call) {
        $proposal[] = ['type' => 'response.output_item.added', 'output_index' => $index, 'item' => ['type' => 'function_call', ...$call]];
        $proposal[] = ['type' => 'response.function_call_arguments.done', 'item_id' => $call['id'], 'arguments' => $call['arguments']];
    }

    $proposal[] = ['type' => 'response.completed', 'response' => [
        'id' => 'resp_proposal', 'status' => 'completed', 'output' => [['type' => 'function_call']],
    ]];

    config([
        'ai.default' => 'openai', 'ai.providers.openai.key' => 'test-key',
        'ai.providers.openai.url' => 'https://api.openai.com/v1', 'ai.providers.openai.store' => false,
    ]);
    Http::preventStrayRequests();
    Http::fakeSequence('https://api.openai.com/v1/responses')
        ->push($sse($proposal), 200, ['Content-Type' => 'text/event-stream'])
        ->push([
            'id' => 'resp_title', 'status' => 'completed',
            'output' => [['type' => 'message', 'content' => [['type' => 'output_text', 'text' => 'Diary and Budget QA']]]],
        ])
        ->push($sse([
            ['type' => 'response.output_text.delta', 'delta' => 'The approved changes are saved.'],
            ['type' => 'response.completed', 'response' => ['id' => 'resp_recap', 'status' => 'completed', 'output' => [['type' => 'message']]]],
        ]), 200, ['Content-Type' => 'text/event-stream']);

    $events = collect(parseSsePayloads($this->actingAs($owner)->postJson(route('assistant.messages.store', $team), [
        'message' => 'Prepare an irrigation entry for Watered peppers and a draft budget with one seed line for NGN 10.00.',
    ])->assertOk()));
    expect(array_column($events->firstWhere('type', 'tool_approval_request')['approvals'], 'id'))->toBe(['fc_diary', 'fc_budget']);

    $results = collect(parseSsePayloads($this->postJson(route('assistant.approvals.store', [
        $team, $events->firstWhere('type', 'conversation')['conversation_id'],
    ]), ['decisions' => [
        'fc_diary' => ['action' => 'edit', 'arguments' => [...$diary, 'description' => 'Watered peppers for 20 minutes']],
        'fc_budget' => ['action' => 'edit', 'arguments' => [...$budget, 'lines' => [[...$line, 'planned_amount' => '12']]]],
    ]])->assertOk()));

    expect($results->where('type', 'tool_result')->pluck('workspace_changed')->all())->toBe([true, true])
        ->and($results->pluck('type')->all())->not->toContain('error');
    $this->assertDatabaseHas('farm_activities', ['team_id' => $team->id, 'description' => 'Watered peppers for 20 minutes']);
    $this->assertDatabaseHas('budget_lines', ['team_id' => $team->id, 'description' => 'Seeds', 'planned_amount_minor' => 1200]);

    Http::assertSentCount(3);
    $outputs = collect(Http::recorded()->last()[0]->data()['input'])
        ->where('type', 'function_call_output')
        ->mapWithKeys(fn (array $item): array => [$item['call_id'] => json_decode($item['output'], true, flags: JSON_THROW_ON_ERROR)]);
    expect($outputs->keys()->all())->toBe(['call_diary', 'call_budget']);
    expect($outputs['call_diary']['saved_record']['description'] ?? null)->toBe('Watered peppers for 20 minutes')
        ->and($outputs['call_budget']['saved_record']['lines'] ?? null)->toBe([['description' => 'Seeds', 'planned_amount' => '12.00']]);
});

test('a farm owner sees named finance and inventory cards and can approve or decline them independently', function () {
    $team = Team::factory()->pro()->create();
    $farmer = attachTeamMember($team);
    $investor = attachTeamMember($team, TeamRole::Investor);
    $farm = Farm::factory()->for($team)->create(['name' => 'Riverside Farm']);
    $agreement = InvestorAgreement::factory()->for($team)->for($farm)->for($investor, 'investor')->create();
    $phase = FundingPhase::factory()->for($team)->for($farm)->for($agreement)->create([
        'name' => 'Irrigation setup', 'status' => FundingPhaseStatus::Requested,
        'approved_amount_minor' => 0, 'externally_released_amount_minor' => 0,
    ]);
    $request = ApprovalRequest::factory()->for($team)->for($agreement)->create([
        'request_type' => ApprovalRequestType::FundingRelease,
        'status' => ApprovalRequestStatus::ClarificationRequested,
        'subject_type' => $phase->getMorphClass(),
        'subject_id' => $phase->id,
    ]);
    $expense = Expense::factory()->for($team)->for($farm)->create(['description' => 'Seed trays', 'amount_minor' => 3000]);
    $stock = InventoryItem::factory()->for($team)->for($farm)->create(['name' => 'Starter feed', 'current_quantity' => 20]);
    $body = 'The materials are for the north field.';

    FarmwellAssistant::fake([
        AgentResponse::fakeWithPendingApprovals([
            new PendingApproval('expense', 'CorrectExpenseTool', [
                'expense_id' => $expense->id, 'amount' => '35.00', 'reason' => 'Matched the receipt',
            ], "Save correction to expense #{$expense->id}"),
            new PendingApproval('reply', 'ReplyToClarificationTool', [
                'approval_request_id' => $request->id, 'body' => $body,
            ], "Send clarification reply on request #{$request->id}"),
            new PendingApproval('funding', 'UpdateFundingRequestTool', [
                'funding_phase_id' => $phase->id, 'requested_amount' => '56.00',
            ], "Save changes to funding phase #{$phase->id}"),
            new PendingApproval('stock', 'RecordInventoryMovementTool', [
                'inventory_item_id' => $stock->id, 'movement_type' => 'consumption', 'quantity' => 2, 'movement_date' => '2026-12-01',
            ]),
        ]),
        'The choices were processed.',
    ]);

    $events = collect(parseSsePayloads($this->actingAs($farmer)->postJson(route('assistant.messages.store', $team), [
        'message' => 'Correct Seed trays to 35, update Irrigation setup to 56 and reply to the clarification, and prepare a Starter feed movement.',
    ])->assertOk()));
    $cards = array_column($events->firstWhere('type', 'tool_approval_request')['approvals'], null, 'id');
    expect($cards['expense']['fieldOptions']['expense_id'])->toBe([['id' => $expense->id, 'name' => 'Seed trays']])
        ->and($cards['expense']['reason'])->toBe('Save correction to expense')
        ->and($cards['reply']['fieldOptions']['approval_request_id'])->toBe([['id' => $request->id, 'name' => 'Funding release · Irrigation setup']])
        ->and($cards['reply']['reason'])->toBe('Send clarification reply on request')
        ->and($cards['funding']['fieldOptions']['funding_phase_id'])->toBe([['id' => $phase->id, 'name' => 'Irrigation setup']])
        ->and($cards['stock']['fieldOptions']['inventory_item_id'])->toBe([['id' => $stock->id, 'name' => 'Starter feed']]);

    $results = collect(parseSsePayloads($this->postJson(route('assistant.approvals.store', [
        $team, $events->firstWhere('type', 'conversation')['conversation_id'],
    ]), [
        'decisions' => [
            'expense' => ['action' => 'approve'],
            'reply' => ['action' => 'approve'],
            'funding' => ['action' => 'approve'],
            'stock' => ['action' => 'reject'],
        ],
    ])->assertOk()));
    expect($results->where('type', 'tool_result')->where('successful', true)->pluck('tool_id')->all())
        ->toEqualCanonicalizing(['expense', 'reply', 'funding']);
    expect($expense->refresh()->amount_minor)->toBe(3500);
    expect($phase->refresh()->requested_amount_minor)->toBe(5600);
    expect($request->clarificationReplies()->sole()->body)->toBe($body);
    $this->assertDatabaseCount('inventory_movements', 0);
});

test('farmer confirmation cards name nested and linked records while keeping access boundaries', function () {
    $team = Team::factory()->pro()->create();
    $farmer = attachTeamMember($team);
    $investor = attachTeamMember($team, TeamRole::Investor);
    $operator = attachTeamMember($team, TeamRole::Operator);
    $farm = Farm::factory()->for($team)->create();
    $unit = ProductionUnit::factory()->for($farm)->create(['name' => 'Greenhouse']);
    $commodity = Commodity::factory()->for($team)->create(['name' => 'Peppers']);
    $category = ExpenseCategory::factory()->for($team)->create(['name' => 'Seeds']);
    $cycle = ProductionCycle::factory()->for($farm)->create(['name' => 'Winter cycle']);
    $log = ProductionLog::factory()->for($team)->for($farm)->for($cycle)->for($unit)->create(['log_date' => '2026-12-01']);
    $harvest = HarvestRecord::factory()->for($team)->for($farm)->for($commodity)->create(['harvested_on' => '2026-12-01']);
    $health = HealthEvent::factory()->for($team)->for($farm)->create(['title' => 'Booster appointment']);
    $intake = WhatsappIntake::factory()->for($farm)->create(['source_date' => '2026-12-01']);
    $transfer = ExternalTransfer::factory()->for($team)->for($farm)->create(['reference' => 'Packing advance', 'transferred_on' => '2026-12-01']);
    $task = FarmTask::factory()->for($team)->for($farm)->create(['title' => 'Inspect seedlings']);
    $activity = FarmActivity::factory()->for($team)->for($farm)->create(['activity_type' => 'Irrigation', 'activity_date' => '2026-12-01']);
    $agreement = InvestorAgreement::factory()->for($team)->for($farm)->for($investor, 'investor')->create(['title' => 'Greenhouse partnership']);
    $expense = Expense::factory()->for($team)->for($farm)->for($agreement)->create(['description' => 'Seed order']);
    $summary = AiSummary::factory()->for($team)->for($agreement)->create(['type' => 'investor_progress', 'created_at' => '2026-12-01']);
    $invitation = TeamInvitation::factory()->for($team)->create(['email' => 'grower@example.test']);
    $notices = collect([$farmer, $operator])->map(fn (User $user) => WorkspaceNotification::create([
        'team_id' => $team->id, 'user_id' => $user->id, 'kind' => 'task.assigned', 'event_key' => 'task.assigned:'.$user->id,
        'subject_id' => $task->id, 'context' => [],
    ]));
    $cards = [
        new PendingApproval('cycle', 'CreateProductionCycleTool', [
            'production_unit_ids' => [$unit->id], 'primary_commodity_id' => $commodity->id, 'commodities' => [['id' => $commodity->id, 'role' => 'primary']],
        ]),
        new PendingApproval('log', 'RemoveProductionLogTool', ['production_log_id' => $log->id]),
        new PendingApproval('budget', 'CreateBudgetTool', ['lines' => [['expense_category_id' => $category->id, 'description' => 'Seeds', 'planned_amount' => '25.00']]]),
        new PendingApproval('settings', 'UpdateInvestorApprovalSettingsTool', ['required_expense_category_ids' => [$category->id]]),
        new PendingApproval('finance', 'RecordDetailedExpenseTool', ['farm_activity_id' => $activity->id, 'investor_agreement_id' => $agreement->id]),
        new PendingApproval('harvest', 'RecordHarvestSaleTool', ['harvest_record_id' => $harvest->id]),
        new PendingApproval('health', 'UpdateHealthEventTool', ['health_event_id' => $health->id]),
        new PendingApproval('intake', 'ConvertWhatsAppIntakeTool', ['whatsapp_intake_id' => $intake->id]),
        new PendingApproval('transfer', 'ReconcileExternalTransferTool', ['external_transfer_id' => $transfer->id]),
        new PendingApproval('task', 'UpdateFarmTaskStatusTool', ['farm_task_id' => $task->id]),
        new PendingApproval('investor', 'CreateInvestorAgreementTool', ['investor_id' => $investor->id]),
        new PendingApproval('comment', 'PostInvestorCommentTool', ['investor_agreement_id' => $agreement->id, 'subject_type' => 'expense', 'subject_id' => $expense->id]),
        new PendingApproval('summary', 'ReviewFarmSummaryTool', ['ai_summary_id' => $summary->id]),
        new PendingApproval('invitation', 'CancelWorkspaceInvitationTool', ['invitation_code' => $invitation->code]),
        new PendingApproval('notice', 'MarkNotificationReadTool', ['notification_id' => $notices[0]->id]),
        new PendingApproval('other_notice', 'MarkNotificationReadTool', ['notification_id' => $notices[1]->id]),
    ];

    FarmwellAssistant::fake([AgentResponse::fakeWithPendingApprovals($cards)]);
    $events = collect(parseSsePayloads($this->actingAs($farmer)->postJson(route('assistant.messages.store', $team), [
        'message' => 'Prepare these changes for review.',
    ])->assertOk()));
    $options = array_column($events->firstWhere('type', 'tool_approval_request')['approvals'], 'fieldOptions', 'id');

    expect($options['cycle']['production_unit_ids.0'][0]['name'])->toBe('Greenhouse')
        ->and($options['cycle']['primary_commodity_id'][0]['name'])->toBe('Peppers')
        ->and($options['cycle']['commodities.0.id'][0]['name'])->toBe('Peppers')
        ->and($options['log']['production_log_id'][0]['name'])->toEndWith(' · 2026-12-01')
        ->and($options['budget']['lines.0.expense_category_id'][0]['name'])->toBe('Seeds')
        ->and($options['settings']['required_expense_category_ids.0'][0]['name'])->toBe('Seeds')
        ->and($options['finance']['farm_activity_id'][0]['name'])->toBe('Irrigation · 2026-12-01')
        ->and($options['finance']['investor_agreement_id'][0]['name'])->toBe('Greenhouse partnership')
        ->and($options['harvest']['harvest_record_id'][0]['name'])->toBe('Peppers harvest · 2026-12-01')
        ->and($options['health']['health_event_id'][0]['name'])->toBe('Booster appointment')
        ->and($options['intake']['whatsapp_intake_id'][0]['name'])->toBe('WhatsApp intake · 2026-12-01')
        ->and($options['transfer']['external_transfer_id'][0]['name'])->toBe('Packing advance · 2026-12-01')
        ->and($options['task']['farm_task_id'][0]['name'])->toBe('Inspect seedlings')
        ->and($options['investor']['investor_id'][0]['name'])->toBe($investor->name)
        ->and($options['comment']['subject_id'][0]['name'])->toBe('Seed order')
        ->and($options['summary']['ai_summary_id'][0]['name'])->toEndWith('summary · 2026-12-01')
        ->and($options['invitation']['invitation_code'])->toBe([['id' => $invitation->code, 'name' => 'grower@example.test']])
        ->and($options['notice']['notification_id'][0]['name'])->toStartWith('New farm task assigned to you')
        ->and($options['other_notice']['notification_id'])->toBe([]);
});

test('investor-visible confirmations only name the investor’s own agreements and shared comment subjects', function () {
    $team = Team::factory()->pro()->create();
    $investor = attachTeamMember($team, TeamRole::Investor);
    $otherInvestor = attachTeamMember($team, TeamRole::Investor);
    $farm = Farm::factory()->for($team)->create();
    $agreement = InvestorAgreement::factory()->for($team)->for($farm)->for($investor, 'investor')->create(['title' => 'Shared crop agreement']);
    $otherAgreement = InvestorAgreement::factory()->for($team)->for($farm)->for($otherInvestor, 'investor')->create();
    $expense = Expense::factory()->for($team)->for($farm)->for($agreement)->create([
        'description' => 'Shared seeds', 'investor_visibility_status' => InvestorVisibilityStatus::Approved,
    ]);
    $private = Expense::factory()->for($team)->for($farm)->for($agreement)->create();
    $otherRequest = ApprovalRequest::factory()->for($team)->for($otherAgreement)->create();

    FarmwellAssistant::fake([AgentResponse::fakeWithPendingApprovals([
        new PendingApproval('shared', 'PostInvestorCommentTool', ['investor_agreement_id' => $agreement->id, 'subject_type' => 'expense', 'subject_id' => $expense->id]),
        new PendingApproval('private', 'PostInvestorCommentTool', ['investor_agreement_id' => $agreement->id, 'subject_type' => 'expense', 'subject_id' => $private->id]),
        new PendingApproval('other_agreement', 'PostInvestorCommentTool', ['investor_agreement_id' => $otherAgreement->id, 'subject_type' => 'expense', 'subject_id' => $expense->id]),
        new PendingApproval('other_request', 'DecideApprovalRequestTool', ['approval_request_id' => $otherRequest->id]),
    ])]);
    $events = collect(parseSsePayloads($this->actingAs($investor)->postJson(route('assistant.messages.store', $team), [
        'message' => 'Prepare these investor actions for review.',
    ])->assertOk()));
    $options = array_column($events->firstWhere('type', 'tool_approval_request')['approvals'], 'fieldOptions', 'id');
    expect($options['shared'])->toBe([
        'investor_agreement_id' => [['id' => $agreement->id, 'name' => 'Shared crop agreement']],
        'subject_id' => [['id' => $expense->id, 'name' => 'Shared seeds']],
    ])->and($options['private']['subject_id'])->toBe([])
        ->and($options['other_agreement']['investor_agreement_id'])->toBe([])
        ->and($options['other_agreement']['subject_id'])->toBe([])
        ->and($options['other_request']['approval_request_id'])->toBe([]);
});

test('assistant queries expose summary text, safe invitation fields and approval data without UI credentials', function () {
    $team = Team::factory()->pro()->create();
    $owner = attachTeamMember($team);
    $investor = attachTeamMember($team, TeamRole::Investor);
    $farm = Farm::factory()->for($team)->create();
    $agreement = InvestorAgreement::factory()->for($team)->for($farm)->for($investor, 'investor')->create();
    ApprovalRequest::factory()->for($team)->for($agreement)->create(['status' => ApprovalRequestStatus::Pending]);
    TeamInvitation::factory()->for($team)->create(['email' => 'new-operator@example.test']);
    AiSummary::factory()->for($team)->for($agreement)->create(['generated_text' => 'Our mealworm harvest summary']);

    FarmwellAssistant::fake([
        new ToolCall('requests', 'QueryWorkspaceTool', ['resource' => 'approvals', 'section' => 'approvalRequests']),
        new ToolCall('team', 'QueryWorkspaceTool', ['resource' => 'workspace_team', 'section' => 'invitations']),
        new ToolCall('summaries', 'QueryWorkspaceTool', ['resource' => 'summaries', 'section' => 'summaries']),
        'Here are those records.',
    ]);

    $results = collect(parseSsePayloads($this->actingAs($owner)->postJson(route('assistant.messages.store', $team), [
        'message' => 'Show requests, open invitations and summaries.',
    ])->assertOk()))->where('type', 'tool_result')->values();

    expect($results[0]['result'])->toContain('approvalRequests', 'Pending')->not->toContain('reviewToken');
    expect($results[1]['result'])->toContain('new-operator@example.test')->not->toContain('phone_url');
    expect($results[2]['result'])->toContain('Our mealworm harvest summary')->not->toContain('source_snapshot', 'generated_html');
});

test('assistant workspace operations reject tools called outside the authenticated workspace request', function () {
    $team = Team::factory()->pro()->create();
    $owner = attachTeamMember($team);
    $operator = attachTeamMember($team, TeamRole::Operator);
    $this->actingAs($owner);
    $result = app(RunWorkspaceToolRoute::class)->handle($team, $owner, 'dashboard', []);

    expect($result)->toBe(['error' => 'You do not have access to this workspace.']);

    $tool = new WorkspaceActionTool($team, $operator, 'UpdateBudgetTool', 'Update a budget', 'finance.budgets.update', ['manageFinance'], []);
    expect($tool->handle(new ToolRequest))->toContain('You do not have permission for this operation.');
});

test('assistant returns statement download links for the signed-in investor only', function () {
    $team = Team::factory()->pro()->create();
    $investor = attachTeamMember($team, TeamRole::Investor);
    $otherInvestor = attachTeamMember($team, TeamRole::Investor);
    $farm = Farm::factory()->for($team)->create();
    $agreement = InvestorAgreement::factory()->for($team)->for($farm)->for($investor, 'investor')->create();
    $otherAgreement = InvestorAgreement::factory()->for($team)->for($farm)->for($otherInvestor, 'investor')->create();
    $statement = ReportArtifact::create([
        'team_id' => $team->id,
        'farm_id' => $farm->id,
        'generated_by_id' => $investor->id,
        'investor_agreement_id' => $agreement->id,
        'type' => 'investor_statement',
        'period_start' => '2026-10-01',
        'period_end' => '2026-11-01',
        'document' => '',
        'status' => 'ready',
    ]);

    FarmwellAssistant::fake([
        new ToolCall('own', 'QueryWorkspaceTool', ['resource' => 'investor_statements', 'investor_agreement_id' => $agreement->id]),
        new ToolCall('foreign', 'QueryWorkspaceTool', ['resource' => 'investor_statements', 'investor_agreement_id' => $otherAgreement->id]),
        'I found your statement.',
    ]);

    $results = collect(parseSsePayloads($this->actingAs($investor)->postJson(route('assistant.messages.store', $team), [
        'message' => 'Show these statements.',
    ])->assertOk()))->where('type', 'tool_result')->values();

    expect(json_decode($results[0]['result'], true, flags: JSON_THROW_ON_ERROR)['data']['statements'][0]['download_url'])
        ->toBe(route('investor-statements.download', [$team, $agreement, $statement->id], absolute: false));
    expect($results[1]['result'])->toContain('The record is unavailable or you do not have permission.');
});

test('assistant queries return an error if the source page no longer matches the expected component', function () {
    $team = Team::factory()->pro()->create();
    $owner = attachTeamMember($team);

    $result = null;
    FarmwellAssistant::fake(function () use ($team, $owner, &$result): string {
        $result = app(RunWorkspaceToolRoute::class)->handle($team, $owner, 'dashboard', [], component: 'UnknownPage', props: ['stats']);

        return 'I could not read that page.';
    });

    $this->actingAs($owner)->postJson(route('assistant.messages.store', $team), [
        'message' => 'Show the dashboard.',
    ])->assertOk()->streamedContent();
    expect($result)->toBe(['error' => 'The operation could not be completed.']);
});

test('assistant can read email preferences and changes only the signed-in account after approval', function () {
    $team = Team::factory()->pro()->create();
    $owner = attachTeamMember($team);
    $otherMember = attachTeamMember($team, TeamRole::Operator);
    FarmwellAssistant::fake([
        new ToolCall('preferences', 'QueryWorkspaceTool', ['resource' => 'notification_preferences']),
        new ToolCall('finance', 'QueryWorkspaceTool', ['resource' => 'finance', 'section' => 'summary']),
        new ToolCall('categories', 'QueryWorkspaceTool', ['resource' => 'budgets', 'section' => 'categories']),
        AgentResponse::fakeWithPendingApprovals([
            new PendingApproval('disable_finance', 'UpdateNotificationPreferencesTool', [
                'finance_email_enabled' => false,
                'operations_email_enabled' => true,
            ]),
        ]),
        'Finance email alerts are off.',
    ]);

    $events = collect(parseSsePayloads($this->actingAs($owner)->postJson(route('assistant.messages.store', $team), [
        'message' => 'Show my finance summary and categories and turn off finance email alerts.',
    ])->assertOk()));

    expect($events->where('type', 'tool_result')->firstWhere('tool_id', 'preferences')['result'])->toContain('"financeEmailEnabled":true')->not->toContain('deviceEndpointHash');
    expect($owner->fresh()->finance_email_enabled)->toBeTrue();
    $this->assertDatabaseMissing('expense_categories', ['team_id' => $team->id]);

    $this->postJson(route('assistant.approvals.store', [$team, $events->firstWhere('type', 'conversation')['conversation_id']]), [
        'decisions' => ['disable_finance' => ['action' => 'approve']],
    ])->assertOk()->streamedContent();
    expect($owner->fresh()->finance_email_enabled)->toBeFalse()
        ->and($owner->fresh()->operations_email_enabled)->toBeTrue()
        ->and($otherMember->fresh()->finance_email_enabled)->toBeTrue();
});

test('farmers can query each operational page with its authorized records and form choices', function () {
    $team = Team::factory()->pro()->create();
    $owner = attachTeamMember($team);
    $farm = Farm::factory()->for($team)->create(['name' => 'Central Farm']);
    $resources = [
        'dashboard' => 'stats',
        'onboarding' => 'templates',
        'farms' => 'commodities',
        'farm' => 'farm',
        'field_diary' => 'latestActivities',
        'tasks' => 'assignees',
        'whatsapp_intake' => 'pendingIntakes',
        'inventory' => 'items',
        'health' => 'events',
        'funding_phases' => 'fundingPhases',
        'external_transfers' => 'externalTransfers',
        'harvests' => 'harvestRecords',
        'investors' => 'agreements',
        'activity_exports' => 'exports',
        'harvest_exports' => 'exports',
        'sales_exports' => 'exports',
        'distribution_exports' => 'exports',
        'workspace_team' => 'members',
    ];
    $results = [];

    FarmwellAssistant::fake(function () use ($team, $owner, $farm, $resources, &$results): string {
        $query = collect((new FarmwellAssistant($team, $owner))->tools())->first(fn (Tool $tool): bool => $tool instanceof QueryWorkspaceTool);

        foreach ($resources as $resource => $section) {
            $arguments = ['resource' => $resource, 'section' => $section];
            if ($resource === 'farm') {
                $arguments['farm_id'] = $farm->id;
            }

            $results[$resource] = json_decode($query->handle(new ToolRequest($arguments)), true, flags: JSON_THROW_ON_ERROR);
        }

        return 'Farm data retrieved.';
    });

    $this->actingAs($owner)->postJson(route('assistant.messages.store', $team), [
        'message' => 'Find my farm records.',
    ])->assertOk()->streamedContent();

    foreach ($resources as $resource => $section) {
        expect($results[$resource] ?? null, $resource)->toHaveKey('data.'.$section);
    }
});

test('assistant returns the new settings URL when a confirmed rename changes the workspace slug', function () {
    $team = Team::factory()->pro()->create(['name' => 'Old Fields', 'slug' => 'old-fields']);
    $owner = attachTeamMember($team);
    FarmwellAssistant::fake([
        AgentResponse::fakeWithPendingApprovals([
            new PendingApproval('rename', 'RenameWorkspaceTool', ['name' => 'Green Fields']),
        ]),
        'The workspace has been renamed.',
    ]);

    $events = collect(parseSsePayloads($this->actingAs($owner)->postJson(route('assistant.messages.store', $team), [
        'message' => 'Rename the workspace to Green Fields.',
    ])->assertOk()));
    $this->assertDatabaseHas('teams', ['id' => $team->id, 'slug' => 'old-fields']);

    $results = collect(parseSsePayloads($this->postJson(route('assistant.approvals.store', [
        $team, $events->firstWhere('type', 'conversation')['conversation_id'],
    ]), ['decisions' => ['rename' => ['action' => 'approve']]])->assertOk()));
    $result = $results->firstWhere('type', 'tool_result');
    expect($team->fresh()->slug)->toBe('green-fields')
        ->and($result['workspace_redirect'])->toBe('/settings/teams/green-fields');
});

test('assistant paginates and searches the complete authorized source past the web list limit', function (
    string $resource, string $section, string $model, string $textField, string $dateField, string $actorField,
) {
    $team = Team::factory()->pro()->create();
    $owner = attachTeamMember($team);
    $farm = Farm::factory()->for($team)->create();
    $attributes = [
        'team_id' => $team->id,
        'farm_id' => $farm->id,
        $dateField => '2026-12-06',
        'created_at' => '2026-12-01T07:00:00Z',
        $actorField => $owner->id,
    ];

    $first = $model::factory()->create([...$attributes, $textField => 'QA matching oldest']);
    $model::factory()->count(26)->create([...$attributes, $textField => 'QA matching later']);
    $model::factory()->create([...$attributes, $textField => 'Unrelated record']);
    $otherTeam = Team::factory()->create();
    $otherFarm = Farm::factory()->for($otherTeam)->create();
    $model::factory()->create([...$attributes, 'team_id' => $otherTeam->id, 'farm_id' => $otherFarm->id, $textField => 'QA matching private']);

    FarmwellAssistant::fake([
        new ToolCall('older_page', 'QueryWorkspaceTool', [
            'resource' => $resource, 'section' => $section, 'search' => 'QA matching', 'page' => 3, 'limit' => 10,
        ]),
        'I found more matching records.',
    ]);
    $events = collect(parseSsePayloads($this->actingAs($owner)->postJson(route('assistant.messages.store', $team), [
        'message' => 'Find the older matching records.',
    ])->assertOk()));
    $result = json_decode($events->firstWhere('type', 'tool_result')['result'], true, flags: JSON_THROW_ON_ERROR);

    expect($result['pagination'][$section])->toBe(['page' => 3, 'total' => 27, 'next_page' => null])
        ->and($result['data'][$section])->toHaveCount(7)
        ->and(array_column($result['data'][$section], 'id'))->toContain($first->id)
        ->and(json_encode($result['data'], JSON_THROW_ON_ERROR))->not->toContain('QA matching private', 'Unrelated record');
})->with([
    'expenses' => ['expenses', 'expenses', Expense::class, 'description', 'incurred_on', 'recorded_by_id'],
    'transfers' => ['external_transfers', 'externalTransfers', ExternalTransfer::class, 'reference', 'transferred_on', 'recorded_by_id'],
    'open tasks' => ['tasks', 'upcomingTasks', FarmTask::class, 'title', 'due_on', 'created_by_id'],
    'diary' => ['field_diary', 'latestActivities', FarmActivity::class, 'description', 'activity_date', 'recorded_by_id'],
]);

test('assistant distinguishes a dashboard sample from all records and can fetch an exact completed task', function () {
    $team = Team::factory()->pro()->create();
    $owner = attachTeamMember($team);
    $farm = Farm::factory()->for($team)->create();
    FarmTask::factory()->for($farm)->count(7)->create(['created_by_id' => $owner->id, 'status' => FarmTaskStatus::Planned]);
    $completed = FarmTask::factory()->for($farm)->create([
        'created_by_id' => $owner->id,
        'status' => FarmTaskStatus::Completed,
        'title' => 'Completed QA task',
    ]);

    FarmwellAssistant::fake([
        new ToolCall('dashboard_tasks', 'QueryWorkspaceTool', ['resource' => 'dashboard', 'section' => 'upcomingTasks']),
        new ToolCall('exact_task', 'QueryWorkspaceTool', ['resource' => 'tasks', 'section' => 'upcomingTasks', 'task' => $completed->id]),
        'Here are the tasks.',
    ]);
    $results = collect(parseSsePayloads($this->actingAs($owner)->postJson(route('assistant.messages.store', $team), [
        'message' => 'Show the dashboard tasks and find the completed test task.',
    ])->assertOk()))->where('type', 'tool_result')->values();

    $sample = json_decode($results[0]['result'], true, flags: JSON_THROW_ON_ERROR)['pagination']['upcomingTasks'];
    $found = json_decode($results[1]['result'], true, flags: JSON_THROW_ON_ERROR)['data']['upcomingTasks'];
    expect($sample)->toBe(['page' => 1, 'total_in_snapshot' => 5, 'next_page' => null])
        ->and(array_column($found, 'title'))->toBe(['Completed QA task']);
});

test('assistant explicitly rejects search on a paginated listing without source search', function (string $resource, string $section) {
    $team = Team::factory()->pro()->create();
    $owner = attachTeamMember($team);
    $farm = Farm::factory()->for($team)->create();
    $budget = Budget::factory()->for($team)->for($farm)->create();
    FarmwellAssistant::fake([
        new ToolCall('unsupported_search', 'QueryWorkspaceTool', [
            'resource' => $resource,
            'section' => $section,
            'budget_id' => $budget->id,
            'search' => 'missing keyword',
        ]),
        'That listing can be browsed by page.',
    ]);

    $events = collect(parseSsePayloads($this->actingAs($owner)->postJson(route('assistant.messages.store', $team), [
        'message' => 'Search these records.',
    ])->assertOk()));
    $toolResult = $events->firstWhere('type', 'tool_result');
    $result = json_decode($toolResult['result'], true, flags: JSON_THROW_ON_ERROR);
    expect($toolResult['successful'])->toBeFalse()
        ->and($result)->toBe([
            'error' => 'Search is unavailable for '.$section.'. Browse its pages to find the record.',
            'section' => $section,
        ]);
})->with([
    'inbox' => ['notifications', 'notifications'],
    'budget report' => ['budget_exports', 'exports'],
]);

test('assistant investor edits preserve omitted values and apply explicit replacements', function (bool $replace) {
    $team = Team::factory()->pro()->create();
    $owner = attachTeamMember($team);
    $investor = attachTeamMember($team, TeamRole::Investor);
    $farm = Farm::factory()->for($team)->create();
    $category = ExpenseCategory::factory()->for($team)->create(['requires_investor_approval' => true]);
    $agreement = InvestorAgreement::factory()->for($team)->for($farm)->for($investor, 'investor')->create([
        'currency' => 'KES',
        'amount_committed_minor' => 250_000,
        'amount_funded_minor' => 125_000,
    ]);
    $setting = TeamSetting::query()->create([
        'team_id' => $team->id,
        'setting_group' => 'approvals',
        'setting_key' => 'investor_expense_threshold',
        'value' => ['currency' => 'KES', 'threshold_amount_minor' => 50_000],
    ]);

    FarmwellAssistant::fake([
        AgentResponse::fakeWithPendingApprovals([
            new PendingApproval('change_threshold', 'UpdateInvestorApprovalSettingsTool', [
                'threshold_amount' => '1750.00',
                ...($replace ? ['currency' => 'GHS', 'required_expense_category_ids' => []] : []),
            ]),
            new PendingApproval('rename_agreement', 'UpdateInvestorAgreementTool', [
                'investor_agreement_id' => $agreement->id,
                'title' => 'Updated QA agreement',
                'status' => $agreement->status->value,
                'amount_committed' => '2500.00',
                'capital_recovery_rule' => $agreement->capital_recovery_rule->value,
                'investor_profit_share_percentage' => 50,
                'farm_profit_share_percentage' => 50,
                ...($replace ? ['amount_funded' => '0.00'] : []),
            ]),
        ]),
        'I applied the confirmed changes.',
    ]);

    $events = collect(parseSsePayloads($this->actingAs($owner)->postJson(route('assistant.messages.store', $team), [
        'message' => 'Update these test investor settings.',
    ])->assertOk()));
    $results = collect(parseSsePayloads($this->postJson(route('assistant.approvals.store', [
        $team, $events->firstWhere('type', 'conversation')['conversation_id'],
    ]), [
        'decisions' => ['change_threshold' => ['action' => 'approve'], 'rename_agreement' => ['action' => 'approve']],
    ])->assertOk()));

    expect($results->where('type', 'tool_result')->pluck('workspace_changed')->all())->toBe([true, true])
        ->and($setting->fresh()->value)->toBe(['currency' => $replace ? 'GHS' : 'KES', 'threshold_amount_minor' => 175_000])
        ->and($category->fresh()->requires_investor_approval)->toBe(! $replace)
        ->and($agreement->fresh()->title)->toBe('Updated QA agreement')
        ->and($agreement->fresh()->amount_funded_minor)->toBe($replace ? 0 : 125_000);
})->with(['preserve omissions' => [false], 'replace supplied values' => [true]]);

test('dedicated assistant page renders for authorized workspace members and preserves conversation id', function () {
    $proTeam = Team::factory()->pro()->create();
    $owner = attachTeamMember($proTeam);
    $starterTeam = Team::factory()->starter()->create();
    $starterOwner = attachTeamMember($starterTeam);

    $conversationId = (string) Str::uuid7();

    $this->actingAs($owner)
        ->get(route('assistant.index', ['current_team' => $proTeam, 'conversation_id' => $conversationId]))
        ->assertOk()
        ->assertInertia(fn (Assert $page) => $page
            ->component('assistant/Index')
            ->where('initialConversationId', $conversationId)
        );

    $this->actingAs($starterOwner)
        ->get(route('assistant.index', $starterTeam))
        ->assertForbidden();
});

test('assistant accepts image and document attachments, enforces ownership on download, and cleans up files on delete', function () {
    Storage::fake('farmwell_private');

    $team = Team::factory()->pro()->create();
    $owner = attachTeamMember($team);
    $otherMember = attachTeamMember($team, TeamRole::Admin);

    FarmwellAssistant::fake([
        'I reviewed your receipt image and PDF invoice.',
    ]);

    $image = UploadedFile::fake()->image('receipt.jpg', 100, 100);
    $pdf = UploadedFile::fake()->create('invoice.pdf', 50, 'application/pdf');

    $response = $this->actingAs($owner)->post(route('assistant.messages.store', $team), [
        'message' => 'Please extract details from these files.',
        'attachments' => [$image, $pdf],
    ], [
        'Accept' => 'text/event-stream, application/json',
    ])->assertOk();

    $events = collect(parseSsePayloads($response));
    $conversationId = $events->firstWhere('type', 'conversation')['conversation_id'] ?? null;

    expect($conversationId)->not->toBeNull();

    FarmwellAssistant::assertPrompted(function ($prompt): bool {
        return $prompt->attachments->count() === 2
            && $prompt->attachments[0] instanceof StoredImage
            && $prompt->attachments[1] instanceof StoredDocument;
    });

    $history = $this->actingAs($owner)
        ->getJson(route('assistant.index', ['current_team' => $team, 'conversation_id' => $conversationId]))
        ->assertOk();

    $userMessage = collect($history->json('messages'))->firstWhere('role', 'user');
    expect($userMessage['attachments'])->toHaveCount(2)
        ->and($userMessage['attachments'][0]['name'])->toBe('receipt.jpg')
        ->and($userMessage['attachments'][0]['kind'])->toBe('image')
        ->and($userMessage['attachments'][1]['name'])->toBe('invoice.pdf')
        ->and($userMessage['attachments'][1]['kind'])->toBe('document');

    $this->actingAs($owner)
        ->get($userMessage['attachments'][0]['url'])
        ->assertOk()
        ->assertHeader('X-Content-Type-Options', 'nosniff');

    $this->actingAs($otherMember)
        ->get($userMessage['attachments'][0]['url'])
        ->assertNotFound();

    $storedMessage = ConversationMessage::query()
        ->where('conversation_id', $conversationId)
        ->where('role', 'user')
        ->firstOrFail();

    $storedPaths = collect($storedMessage->attachments)->pluck('path')->all();
    foreach ($storedPaths as $path) {
        Storage::disk('farmwell_private')->assertExists($path);
    }

    $this->actingAs($owner)
        ->deleteJson(route('assistant.conversations.destroy', ['current_team' => $team, 'conversation' => $conversationId]))
        ->assertNoContent();

    foreach ($storedPaths as $path) {
        Storage::disk('farmwell_private')->assertMissing($path);
    }
});

test('assistant accepts attachment-only messages and validates attachment limits and types', function () {
    Storage::fake('farmwell_private');

    $team = Team::factory()->pro()->create();
    $owner = attachTeamMember($team);

    FarmwellAssistant::fake([
        'Got the receipt photo.',
    ]);

    $this->actingAs($owner)->post(route('assistant.messages.store', $team), [
        'attachments' => [UploadedFile::fake()->image('field.png')],
    ], [
        'Accept' => 'text/event-stream, application/json',
    ])->assertOk();

    FarmwellAssistant::assertPrompted('Please review the attached file(s).');

    $this->actingAs($owner)->post(route('assistant.messages.store', $team), [
        'message' => 'Bad file',
        'attachments' => [UploadedFile::fake()->create('script.exe', 10, 'application/x-msdownload')],
    ], [
        'Accept' => 'application/json',
    ])->assertUnprocessable()->assertJsonValidationErrors(['attachments.0']);

    $this->actingAs($owner)->post(route('assistant.messages.store', $team), [
        'message' => 'Too many files',
        'attachments' => [
            UploadedFile::fake()->image('a.png'),
            UploadedFile::fake()->image('b.png'),
            UploadedFile::fake()->image('c.png'),
            UploadedFile::fake()->image('d.png'),
            UploadedFile::fake()->image('e.png'),
        ],
    ], [
        'Accept' => 'application/json',
    ])->assertUnprocessable()->assertJsonValidationErrors(['attachments']);
});

test('assistant predicts and caches follow-up chips and skips them when approvals are pending', function () {
    config(['ai.default' => 'gemini']);

    $team = Team::factory()->pro()->create();
    $owner = attachTeamMember($team);

    FarmwellAssistant::fake([
        'Your current funding balance is KES 120,000.',
    ]);

    SuggestAssistantFollowUps::fake([
        [
            'suggestions' => [
                'Record a new farm expense for today',
                'Show recent spend by category',
                'Check pending approval requests',
            ],
        ],
    ]);

    $events = collect(parseSsePayloads($this->actingAs($owner)->postJson(route('assistant.messages.store', $team), [
        'message' => 'What is our funding balance?',
    ])->assertOk()));

    $conversationId = $events->firstWhere('type', 'conversation')['conversation_id'];

    $first = $this->actingAs($owner)
        ->getJson(route('assistant.suggestions.index', ['current_team' => $team, 'conversation' => $conversationId]))
        ->assertOk();

    expect($first->json('suggestions'))->toBe([
        'Record a new farm expense for today',
        'Show recent spend by category',
        'Check pending approval requests',
    ]);

    // Repeat call uses cached meta without prompting again
    $second = $this->actingAs($owner)
        ->getJson(route('assistant.suggestions.index', ['current_team' => $team, 'conversation' => $conversationId]))
        ->assertOk();

    expect($second->json('suggestions'))->toBe($first->json('suggestions'));
    SuggestAssistantFollowUps::assertPrompted(fn ($prompt): bool => $prompt->model === 'gemini-3.1-flash-lite');

    // History endpoint also returns the cached follow-up suggestions
    $this->actingAs($owner)
        ->getJson(route('assistant.index', ['current_team' => $team, 'conversation_id' => $conversationId]))
        ->assertOk()
        ->assertJsonPath('followUpSuggestions', $first->json('suggestions'));
});

test('assistant follow-up suggestions handle pending approvals, active input forms, provider errors, and malformed entries', function () {
    $team = Team::factory()->pro()->create();
    $owner = attachTeamMember($team);

    // 1. Pending approvals -> empty suggestions
    FarmwellAssistant::fake([
        AgentResponse::fakeWithPendingApprovals([
            new PendingApproval('pending_1', 'RecordExpenseTool', [
                'farm_id' => 1,
                'amount' => '100',
            ]),
        ]),
    ]);

    $approvalEvents = collect(parseSsePayloads($this->actingAs($owner)->postJson(route('assistant.messages.store', $team), [
        'message' => 'Record an expense',
    ])->assertOk()));
    $approvalConvId = $approvalEvents->firstWhere('type', 'conversation')['conversation_id'];

    $this->actingAs($owner)
        ->getJson(route('assistant.suggestions.index', ['current_team' => $team, 'conversation' => $approvalConvId]))
        ->assertOk()
        ->assertExactJson(['suggestions' => []]);

    // 2. Active AskUserInputTool form -> empty suggestions
    FarmwellAssistant::fake([
        'Please complete the form below.',
    ]);

    $formEvents = collect(parseSsePayloads($this->actingAs($owner)->postJson(route('assistant.messages.store', $team), [
        'message' => 'Help me record a daily log',
    ])->assertOk()));
    $formConvId = $formEvents->firstWhere('type', 'conversation')['conversation_id'];

    $assistantMsg = ConversationMessage::query()
        ->where('conversation_id', $formConvId)
        ->where('role', 'assistant')
        ->firstOrFail();

    $assistantMsg->steps = [[
        'tool_calls' => [[
            'id' => 'call_form_1',
            'name' => 'AskUserInputTool',
            'result' => json_encode([
                'ui_type' => 'input_form',
                'title' => 'Daily log',
                'fields' => [['name' => 'eggs', 'label' => 'Eggs', 'type' => 'number']],
            ], JSON_THROW_ON_ERROR),
        ]],
    ]];
    $assistantMsg->save();

    $this->actingAs($owner)
        ->getJson(route('assistant.suggestions.index', ['current_team' => $team, 'conversation' => $formConvId]))
        ->assertOk()
        ->assertExactJson(['suggestions' => []]);

    // 3. Malformed attachment entries are skipped cleanly in history
    $userMsg = ConversationMessage::query()
        ->where('conversation_id', $formConvId)
        ->where('role', 'user')
        ->firstOrFail();
    $userMsg->attachments = [
        ['type' => 'remote-image', 'url' => 'https://example.com/x.png'],
    ];
    $userMsg->save();

    $this->actingAs($owner)
        ->getJson(route('assistant.index', ['current_team' => $team, 'conversation_id' => $formConvId]))
        ->assertOk()
        ->assertJsonPath('messages.0.attachments', []);

    // 4. Provider failure degrades gracefully to [] and normalization deduplicates/skips blanks
    FarmwellAssistant::fake([
        'Here is your overview.',
    ]);

    $errEvents = collect(parseSsePayloads($this->actingAs($owner)->postJson(route('assistant.messages.store', $team), [
        'message' => 'Give me an overview',
    ])->assertOk()));
    $errConvId = $errEvents->firstWhere('type', 'conversation')['conversation_id'];

    SuggestAssistantFollowUps::fake([
        fn () => throw new RuntimeException('Provider unavailable'),
    ]);

    $this->actingAs($owner)
        ->getJson(route('assistant.suggestions.index', ['current_team' => $team, 'conversation' => $errConvId]))
        ->assertOk()
        ->assertExactJson(['suggestions' => []]);

    SuggestAssistantFollowUps::fake([
        [
            'suggestions' => [
                '   ',
                'Check pending approvals',
                'Check pending approvals',
                'Show recent spend',
            ],
        ],
    ]);

    $this->actingAs($owner)
        ->getJson(route('assistant.suggestions.index', ['current_team' => $team, 'conversation' => $errConvId]))
        ->assertOk()
        ->assertExactJson([
            'suggestions' => [
                'Check pending approvals',
                'Show recent spend',
            ],
        ]);
});

test('assistant rolls back earlier stored attachments if a later upload in the batch fails', function () {
    $fakeDisk = Storage::fake('farmwell_private');
    $diskSpy = Mockery::mock($fakeDisk)->makePartial();
    $uploads = 0;
    $diskSpy->shouldReceive('putFileAs')
        ->andReturnUsing(function (...$args) use ($fakeDisk, &$uploads): false|string {
            if (++$uploads === 2) {
                throw new RuntimeException('R2 upload failed');
            }

            return $fakeDisk->putFileAs(...$args);
        });
    Storage::set('farmwell_private', $diskSpy);

    $team = Team::factory()->pro()->create();
    $owner = attachTeamMember($team);

    $this->actingAs($owner)->post(route('assistant.messages.store', $team), [
        'message' => 'Upload both',
        'attachments' => [
            UploadedFile::fake()->image('receipt-1.jpg', 50, 50),
            UploadedFile::fake()->create('receipt-2.pdf', 10, 'application/pdf'),
        ],
    ], [
        'Accept' => 'application/json',
    ])->assertStatus(500);

    expect($fakeDisk->allFiles())->toBe([]);
});
