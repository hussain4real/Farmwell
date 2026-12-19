<?php

use App\Actions\Teams\ResolveWorkspacePlan;
use App\Ai\Agents\FarmwellAssistant;
use App\Enums\ApprovalRequestStatus;
use App\Enums\ApprovalRequestType;
use App\Enums\FarmTaskStatus;
use App\Enums\TeamRole;
use App\Enums\WorkspacePlan;
use App\Models\ApprovalRequest;
use App\Models\Farm;
use App\Models\FarmTask;
use App\Models\FundingPhase;
use App\Models\InvestorAgreement;
use App\Models\Membership;
use App\Models\ProductionCycle;
use App\Models\Team;
use App\Models\User;
use Illuminate\Http\UploadedFile;
use Illuminate\Support\Facades\Storage;
use Illuminate\Testing\TestResponse;
use Laravel\Ai\Approvals\PendingApproval;
use Laravel\Ai\Models\Conversation;
use Laravel\Ai\Responses\AgentResponse;

function makeWebProTeam(string $name, ?User $member = null, TeamRole $role = TeamRole::Owner): Team
{
    $team = Team::factory()->pro()->create(['name' => $name]);
    app(ResolveWorkspacePlan::class)->setPlan($team, WorkspacePlan::Pro);

    if ($member instanceof User) {
        $team->members()->attach($member, ['role' => $role->value]);
    }

    return $team;
}

function makeWebAssistantUser(Team $primaryTeam, TeamRole $role = TeamRole::Owner): User
{
    $user = User::factory()->create();
    $user->teams()->where('teams.id', '!=', $primaryTeam->id)->each(
        static fn (Team $personalTeam) => app(ResolveWorkspacePlan::class)->setPlan($personalTeam, WorkspacePlan::Starter),
    );
    $primaryTeam->members()->attach($user, ['role' => $role->value]);
    $user->switchTeam($primaryTeam);

    return $user;
}

/**
 * @return array<int, array<string, mixed>>
 */
function parseWebSse(TestResponse $response): array
{
    $events = [];
    foreach (preg_split("/\r?\n\r?\n/", trim($response->streamedContent())) ?: [] as $frame) {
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

test('web assistant resolves named cross-farm request to authorized workspace, switches permissions, isolates storage, and emits workspace_resolved', function () {
    Storage::fake('farmwell_private');

    $testTeam = makeWebProTeam('Farmwell Notification Test');
    $user = makeWebAssistantUser($testTeam, TeamRole::Owner);
    $saniTeam = makeWebProTeam("Muhammed Sanni's Fish Farm", $user, TeamRole::Investor);
    $saniFarm = Farm::factory()->for($saniTeam)->create(['name' => 'Sanni Pond Alpha']);
    InvestorAgreement::factory()->create([
        'team_id' => $saniTeam->id,
        'farm_id' => $saniFarm->id,
        'investor_id' => $user->id,
        'created_by_id' => User::factory()->create()->id,
    ]);
    $saniMembership = Membership::query()
        ->where('team_id', $saniTeam->id)
        ->where('user_id', $user->id)
        ->firstOrFail();

    // Ensure Starter team is excluded from availableWorkspaces & other_workspaces
    $starterTeam = Team::factory()->create(['name' => 'Starter Sandbox Farm']);
    app(ResolveWorkspacePlan::class)->setPlan($starterTeam, WorkspacePlan::Starter);
    $starterTeam->members()->attach($user, ['role' => TeamRole::Owner->value]);

    // Ensure unauthorized team is excluded
    makeWebProTeam("Erastus Kirui's Farm");

    // Verify index JSON returns availableWorkspaces strictly scoped to authorized assistant-enabled teams
    $indexResponse = $this->actingAs($user)
        ->getJson(route('assistant.index', $testTeam))
        ->assertOk();

    $available = collect($indexResponse->json('availableWorkspaces'));
    expect($available->pluck('slug')->all())->toBe([
        $testTeam->slug,
        $saniTeam->slug,
    ]);
    $saniEntry = $available->firstWhere('slug', $saniTeam->slug);
    expect($saniEntry['role'])->toBe(TeamRole::Investor->value)
        ->and($saniEntry['farms'])->toBe(['Sanni Pond Alpha']);

    // Verify web FarmwellAssistant instructions include other_workspaces
    $instructions = (new FarmwellAssistant($testTeam, $user))->instructions();
    expect($instructions)
        ->toContain('other_workspaces')
        ->toContain("Muhammed Sanni's Fish Farm")
        ->not->toContain('Starter Sandbox Farm')
        ->not->toContain("Erastus Kirui's Farm");

    // Ask about Muhammad Ibrahim Sani's farm while in Farmwell Notification Test, with an uploaded photo
    FarmwellAssistant::fake([
        'No pending approvals on Muhammed Sanni\'s Fish Farm.',
    ]);

    $response = $this->actingAs($user)->post(
        route('assistant.messages.store', $testTeam),
        [
            'message' => "Are there any pending approvals on Muhammad Ibrahim Sani's farm?",
            'attachments' => [UploadedFile::fake()->image('pond.jpg', 80, 80)],
        ],
        ['Accept' => 'text/event-stream, application/json'],
    )->assertOk();

    $events = parseWebSse($response);
    $resolvedEvent = collect($events)->firstWhere('type', 'workspace_resolved');
    $conversationEvent = collect($events)->firstWhere('type', 'conversation');

    expect($resolvedEvent)->not->toBeNull()
        ->and($resolvedEvent['team']['id'])->toBe($saniTeam->id)
        ->and($resolvedEvent['team']['slug'])->toBe($saniTeam->slug)
        ->and($resolvedEvent['team']['role'])->toBe(TeamRole::Investor->value)
        ->and($resolvedEvent['previous_team_name'])->toBe('Farmwell Notification Test')
        ->and($conversationEvent['team_slug'])->toBe($saniTeam->slug)
        ->and($conversationEvent['team_name'])->toBe("Muhammed Sanni's Fish Farm");

    // Verify conversation is owned by Sani's membership, NOT Farmwell Notification Test
    $conversation = Conversation::query()->findOrFail($conversationEvent['conversation_id']);
    expect($conversation->participant_id)->toBe($saniMembership->id);

    // Verify uploaded attachment was stored under Sani's workspace directory
    expect(Storage::disk('farmwell_private')->allFiles("assistant-attachments/{$saniTeam->id}/{$saniMembership->id}"))->toHaveCount(1);
    expect(Storage::disk('farmwell_private')->allFiles("assistant-attachments/{$testTeam->id}"))->toHaveCount(0);
});

test('web assistant returns clarification card for ambiguous names and non-leaking notices for unauthorized or starter farms', function () {
    $testTeam = makeWebProTeam('Farmwell Notification Test');
    $user = makeWebAssistantUser($testTeam, TeamRole::Owner);
    $saniFish = makeWebProTeam("Sani's Fish Farm", $user, TeamRole::Owner);
    Farm::factory()->for($saniFish)->create(['name' => 'Kano Fish Pond']);
    $saniPoultry = makeWebProTeam("Sani's Poultry Farm", $user, TeamRole::Owner);
    Farm::factory()->for($saniPoultry)->create(['name' => 'Zaria Pen 1']);

    $starterTeam = Team::factory()->create(['name' => 'Starter Poultry Farm']);
    app(ResolveWorkspacePlan::class)->setPlan($starterTeam, WorkspacePlan::Starter);
    $starterTeam->members()->attach($user, ['role' => TeamRole::Owner->value]);

    // Investor-scoped team with one allowed and one forbidden farm
    $kanoTeam = makeWebProTeam('Kano Agro', $user, TeamRole::Investor);
    $allowedFarm = Farm::factory()->for($kanoTeam)->create(['name' => 'Allowed Pond A']);
    Farm::factory()->for($kanoTeam)->create(['name' => 'Restricted Pond Beta']);
    InvestorAgreement::factory()->create([
        'team_id' => $kanoTeam->id,
        'farm_id' => $allowedFarm->id,
        'investor_id' => $user->id,
        'created_by_id' => User::factory()->create()->id,
    ]);

    // Unrelated tenant
    makeWebProTeam("Erastus Kirui's Farm");

    // 1. Ambiguous prompt returns JSON clarification without invoking assistant
    $clarify = $this->actingAs($user)
        ->postJson(route('assistant.messages.store', $testTeam), [
            'message' => "Check pending approvals on Sani's farm",
        ])
        ->assertOk()
        ->assertJsonPath('type', 'workspace_clarification')
        ->assertJsonPath('reference', "Sani's farm");

    expect(collect($clarify->json('candidates'))->pluck('id')->all())
        ->toEqualCanonicalizing([$saniFish->id, $saniPoultry->id]);
    FarmwellAssistant::assertNeverPrompted();

    // 2. Re-sending with workspace_locked: true bypasses resolver and runs directly on chosen workspace
    FarmwellAssistant::fake(['Checked Sani fish farm directly.']);
    $lockedResponse = $this->actingAs($user)->postJson(
        route('assistant.messages.store', $saniFish),
        [
            'message' => "Check pending approvals on Sani's farm",
            'workspace_locked' => true,
        ],
    )->assertOk();
    $lockedEvents = parseWebSse($lockedResponse);
    expect(collect($lockedEvents)->firstWhere('type', 'workspace_resolved'))->toBeNull()
        ->and(collect($lockedEvents)->firstWhere('type', 'conversation')['team_slug'])->toBe($saniFish->slug);

    // 3. Unauthorized tenant, nonexistent farm, and investor-restricted farm return identical non-leaking structure
    foreach ([
        "Any pending approvals on Erastus's farm?" => "Erastus's farm",
        'Check Secret Valley Farm' => 'Secret Valley Farm',
        'Check Restricted Pond Beta farm' => 'Restricted Pond Beta farm',
    ] as $prompt => $expectedRef) {
        $this->actingAs($user)
            ->postJson(route('assistant.messages.store', $testTeam), ['message' => $prompt])
            ->assertOk()
            ->assertJsonPath('type', 'workspace_notice')
            ->assertJsonPath('status', 'unmatched')
            ->assertJsonPath('reference', $expectedRef)
            ->assertJsonPath('active_workspace.slug', $testTeam->slug)
            ->assertJsonMissingPath('candidates');
    }

    // 4. Starter-plan workspace returns plan_restricted notice
    $this->actingAs($user)
        ->postJson(route('assistant.messages.store', $testTeam), [
            'message' => 'Check Starter Poultry Farm',
        ])
        ->assertOk()
        ->assertJsonPath('type', 'workspace_notice')
        ->assertJsonPath('status', 'plan_restricted')
        ->assertJsonPath('reference', 'Starter Poultry Farm')
        ->assertJsonPath('active_workspace.slug', $testTeam->slug);

    // 5. Pending approval guard (409) still runs BEFORE cross-farm resolution
    FarmwellAssistant::fake([
        AgentResponse::fakeWithPendingApprovals([
            new PendingApproval('ap_guard_1', 'RecordExpenseTool', [
                'farm_id' => 1,
                'expense_category_id' => 1,
                'amount' => '100',
                'description' => 'Feed',
                'incurred_on' => now()->toDateString(),
            ]),
        ]),
    ]);
    $pauseEvents = parseWebSse($this->actingAs($user)->postJson(
        route('assistant.messages.store', $testTeam),
        ['message' => 'Log 100 feed'],
    )->assertOk());
    $pausedConversationId = collect($pauseEvents)->firstWhere('type', 'conversation')['conversation_id'];

    $this->actingAs($user)
        ->postJson(route('assistant.messages.store', $testTeam), [
            'message' => "Check Sani's fish farm",
            'conversation_id' => $pausedConversationId,
        ])
        ->assertStatus(409);
});

test('web assistant checks all authorized workspaces with strict permission isolation and restores active permissions team', function () {
    $ownerTeam = makeWebProTeam('MDSxclusive Farms');
    $user = makeWebAssistantUser($ownerTeam, TeamRole::Owner);
    $investorTeam = makeWebProTeam("Muhammed Sanni's Fish Farm", $user, TeamRole::Investor);
    $otherInvestor = User::factory()->create();
    $teamOwner = User::factory()->create();

    $mdsFarm = Farm::factory()->for($ownerTeam)->create(['name' => 'MDS Main Farm']);
    FarmTask::factory()->for($ownerTeam)->create([
        'farm_id' => $mdsFarm->id,
        'title' => 'Inspect MDS aeration',
        'status' => FarmTaskStatus::Planned,
        'due_on' => now()->addDays(2)->toDateString(),
    ]);
    ProductionCycle::factory()->for($mdsFarm)->create(['name' => 'MDS Active Cycle']);

    $saniAllowed = Farm::factory()->for($investorTeam)->create(['name' => 'Sanni Allowed Pond']);
    Farm::factory()->for($investorTeam)->create(['name' => 'Sanni Hidden Pond']);
    $myAgreement = InvestorAgreement::factory()->create([
        'team_id' => $investorTeam->id,
        'farm_id' => $saniAllowed->id,
        'investor_id' => $user->id,
        'created_by_id' => $teamOwner->id,
    ]);
    $otherAgreement = InvestorAgreement::factory()->create([
        'team_id' => $investorTeam->id,
        'farm_id' => $saniAllowed->id,
        'investor_id' => $otherInvestor->id,
        'created_by_id' => $teamOwner->id,
    ]);
    $myPhase = FundingPhase::factory()->create([
        'team_id' => $investorTeam->id,
        'farm_id' => $saniAllowed->id,
        'investor_agreement_id' => $myAgreement->id,
        'name' => 'Sanni Feed Phase',
    ]);
    ApprovalRequest::factory()->create([
        'team_id' => $investorTeam->id,
        'investor_agreement_id' => $myAgreement->id,
        'request_type' => ApprovalRequestType::FundingRelease,
        'subject_type' => $myPhase->getMorphClass(),
        'subject_id' => $myPhase->id,
        'status' => ApprovalRequestStatus::Pending,
        'requested_amount_minor' => 1500000,
        'currency' => 'NGN',
        'requested_by_id' => $teamOwner->id,
        'requested_at' => now(),
    ]);
    $foreignPhase = FundingPhase::factory()->create([
        'team_id' => $investorTeam->id,
        'farm_id' => $saniAllowed->id,
        'investor_agreement_id' => $otherAgreement->id,
        'name' => 'Private Investor Request',
    ]);
    ApprovalRequest::factory()->create([
        'team_id' => $investorTeam->id,
        'investor_agreement_id' => $otherAgreement->id,
        'request_type' => ApprovalRequestType::FundingRelease,
        'subject_type' => $foreignPhase->getMorphClass(),
        'subject_id' => $foreignPhase->id,
        'status' => ApprovalRequestStatus::Pending,
        'requested_amount_minor' => 5000000,
        'currency' => 'NGN',
        'requested_by_id' => $teamOwner->id,
        'requested_at' => now(),
    ]);
    FarmTask::factory()->for($investorTeam)->create([
        'farm_id' => $saniAllowed->id,
        'title' => 'Private Sani Task',
        'status' => FarmTaskStatus::Planned,
    ]);

    // Starter & unrelated teams excluded
    $starterTeam = Team::factory()->create(['name' => 'Starter Sandbox']);
    app(ResolveWorkspacePlan::class)->setPlan($starterTeam, WorkspacePlan::Starter);
    $starterTeam->members()->attach($user, ['role' => TeamRole::Owner->value]);
    makeWebProTeam('Unrelated Tenant Farm');

    $approvals = $this->actingAs($user)
        ->postJson(route('assistant.messages.store', $ownerTeam), [
            'message' => 'Any pending approvals across all my farms?',
        ])
        ->assertOk()
        ->assertJsonPath('type', 'workspace_notice')
        ->assertJsonPath('status', 'all_workspaces')
        ->assertJsonPath('summary.scope', 'approvals')
        ->assertJsonPath('summary.workspace_count', 2)
        ->assertJsonPath('summary.total_pending_approvals', 1);

    expect($approvals->json('message'))
        ->toContain('Sanni Feed Phase')
        ->toContain('Sanni Allowed Pond')
        ->not->toContain('Private Investor Request')
        ->not->toContain('Sanni Hidden Pond')
        ->not->toContain('Private Sani Task')
        ->not->toContain('Starter Sandbox')
        ->not->toContain('Unrelated Tenant Farm');

    $tasks = $this->actingAs($user)
        ->postJson(route('assistant.messages.store', $ownerTeam), [
            'message' => 'Check tasks across all my farms',
        ])
        ->assertOk()
        ->assertJsonPath('summary.scope', 'tasks')
        ->assertJsonPath('summary.total_open_tasks', 1);
    expect($tasks->json('message'))
        ->toContain('Inspect MDS aeration')
        ->not->toContain('Private Sani Task');

    $overview = $this->actingAs($user)
        ->postJson(route('assistant.messages.store', $ownerTeam), [
            'message' => 'Show overview across all my workspaces',
        ])
        ->assertOk()
        ->assertJsonPath('summary.scope', 'overview');
    expect($overview->json('message'))
        ->toContain('Active/planned cycles: **1**');

    expect(getPermissionsTeamId())->toBe($ownerTeam->id);
});
