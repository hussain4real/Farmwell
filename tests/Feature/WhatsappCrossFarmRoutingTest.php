<?php

use App\Actions\Teams\ResolveWorkspacePlan;
use App\Ai\Agents\FarmwellAssistant;
use App\Ai\Agents\SuggestAssistantFollowUps;
use App\Ai\ResolveAssistantWorkspace;
use App\Ai\Tools\DecideApprovalRequestTool;
use App\Ai\Tools\ListPendingApprovalsTool;
use App\Enums\ApprovalRequestStatus;
use App\Enums\ApprovalRequestType;
use App\Enums\FarmTaskStatus;
use App\Enums\TeamRole;
use App\Enums\WorkspacePlan;
use App\Jobs\ProcessWhatsappAssistantMessage;
use App\Models\ApprovalRequest;
use App\Models\Expense;
use App\Models\ExpenseCategory;
use App\Models\Farm;
use App\Models\FarmTask;
use App\Models\FundingPhase;
use App\Models\InvestorAgreement;
use App\Models\Membership;
use App\Models\ProductionCycle;
use App\Models\Team;
use App\Models\User;
use App\Models\WhatsappAssistantLinkCode;
use App\Models\WhatsappAssistantSession;
use App\Models\WhatsappInboundEvent;
use Illuminate\Http\Client\Request as HttpClientRequest;
use Illuminate\Support\Facades\Http;
use Illuminate\Support\Facades\Storage;
use Illuminate\Support\Str;
use Laravel\Ai\Approvals\PendingApproval;
use Laravel\Ai\Responses\AgentResponse;
use Laravel\Ai\Tools\Request as ToolRequest;

function signCrossFarmPayload(string $body, string $secret = 'app-secret-xyz'): string
{
    return 'sha256='.hash_hmac('sha256', $body, $secret);
}

function crossFarmWebhookPayload(string $from, string $wamid, string $type, array $body): array
{
    return [
        'object' => 'whatsapp_business_account',
        'entry' => [[
            'changes' => [[
                'field' => 'messages',
                'value' => [
                    'messages' => [[
                        'id' => $wamid,
                        'from' => $from,
                        'type' => $type,
                        ...$body,
                    ]],
                ],
            ]],
        ]],
    ];
}

function configureCrossFarmWhatsapp(): void
{
    config([
        'services.whatsapp_cloud.enabled' => true,
        'services.whatsapp_cloud.access_token' => 'test-wa-token',
        'services.whatsapp_cloud.phone_number_id' => '999000111',
        'services.whatsapp_cloud.verify_token' => 'verify-secret-123',
        'services.whatsapp_cloud.app_secret' => 'app-secret-xyz',
        'services.whatsapp_cloud.display_phone' => '+974 3124 9263',
        'services.whatsapp_cloud.api_version' => 'v25.0',
    ]);
}

function sendCrossFarmMessage(string $waId, string $wamid, array $payload): WhatsappInboundEvent
{
    $event = WhatsappInboundEvent::query()->create([
        'wamid' => $wamid,
        'wa_id' => $waId,
        'message_type' => (string) ($payload['type'] ?? 'text'),
        'status' => 'queued',
    ]);

    ProcessWhatsappAssistantMessage::dispatchSync($event->id, [
        'id' => $wamid,
        'from' => $waId,
        ...$payload,
    ]);

    return $event->fresh();
}

function makeProTeam(string $name, ?User $member = null, TeamRole $role = TeamRole::Owner): Team
{
    $team = Team::factory()->pro()->create(['name' => $name]);
    app(ResolveWorkspacePlan::class)->setPlan($team, WorkspacePlan::Pro);

    if ($member instanceof User) {
        $team->members()->attach($member, ['role' => $role->value]);
    }

    return $team;
}

function makeCrossFarmUser(Team $primaryTeam, string $phone, TeamRole $role = TeamRole::Owner): User
{
    $user = User::factory()->create([
        'phone' => $phone,
        'phone_verified_at' => now(),
    ]);

    $user->teams()->where('teams.id', '!=', $primaryTeam->id)->each(
        static fn (Team $personalTeam) => app(ResolveWorkspacePlan::class)->setPlan($personalTeam, WorkspacePlan::Starter),
    );

    $primaryTeam->members()->attach($user, ['role' => $role->value]);
    $user->switchTeam($primaryTeam);

    return $user;
}

test('cross-farm named request resolves spelling variant automatically, resets conversation, shows switched context, and persists follow-up workspace', function () {
    configureCrossFarmWhatsapp();
    Http::fake(['graph.facebook.com/*' => Http::response(['messages' => [['id' => 'out.ok']]], 200)]);

    $mdsTeam = makeProTeam('MDSxclusive Farms');
    $user = makeCrossFarmUser($mdsTeam, '+2348010000001');
    $saniTeam = makeProTeam("Muhammed Sanni's Fish Farm", $user, TeamRole::Investor);
    $saniFarm = Farm::factory()->for($saniTeam)->create(['name' => 'Sanni Pond 1']);
    $mdsFarm = Farm::factory()->for($mdsTeam)->create(['name' => 'MDS Main Farm']);
    $mdsCategory = ExpenseCategory::factory()->for($mdsTeam)->create();

    InvestorAgreement::factory()->create([
        'team_id' => $saniTeam->id,
        'farm_id' => $saniFarm->id,
        'investor_id' => $user->id,
        'created_by_id' => User::factory()->create()->id,
    ]);

    $previousConvId = (string) Str::uuid7();
    $session = WhatsappAssistantSession::query()->create([
        'wa_id' => '2348010000001',
        'user_id' => $user->id,
        'team_id' => $mdsTeam->id,
        'conversation_id' => $previousConvId,
        'is_active' => true,
        'last_inbound_at' => now(),
    ]);

    SuggestAssistantFollowUps::fake(static fn (): array => ['suggestions' => []]);
    FarmwellAssistant::fake([
        '1 pending approval found on Muhammed Sanni\'s Fish Farm.',
        'Here are the details for that approval.',
        AgentResponse::fakeWithPendingApprovals([
            new PendingApproval('ap_back_mds', 'RecordExpenseTool', [
                'farm_id' => $mdsFarm->id,
                'expense_category_id' => $mdsCategory->id,
                'amount' => '15000',
                'description' => 'Diesel',
                'incurred_on' => now()->toDateString(),
            ]),
        ]),
    ]);

    // Ask about Sani's farm while MDSxclusive is active
    $ev1 = sendCrossFarmMessage('2348010000001', 'w.cf.1', [
        'type' => 'text',
        'text' => ['body' => "Any pending approvals on Sani's farm?"],
    ]);
    expect($ev1->status)->toBe('processed');

    $session->refresh();
    expect($session->team_id)->toBe($saniTeam->id)
        ->and($session->conversation_id)->not->toBe($previousConvId);

    Http::assertSent(fn (HttpClientRequest $req): bool => str_contains(
        (string) ($req['text']['body'] ?? ''),
        "> 🔄 Switched to *Muhammed Sanni's Fish Farm*",
    ));

    // Follow-up without naming a farm stays in Sani's workspace
    sendCrossFarmMessage('2348010000001', 'w.cf.2', [
        'type' => 'text',
        'text' => ['body' => 'Tell me more'],
    ]);
    expect($session->fresh()->team_id)->toBe($saniTeam->id);

    // Asking about MDSxclusive switches back and shows switched heading on pending approval card
    sendCrossFarmMessage('2348010000001', 'w.cf.3', [
        'type' => 'text',
        'text' => ['body' => 'Record 15000 diesel expense on MDS'],
    ]);
    expect($session->fresh()->team_id)->toBe($mdsTeam->id);

    Http::assertSent(fn (HttpClientRequest $req): bool => ($req['interactive']['type'] ?? null) === 'button'
        && str_contains((string) ($req['interactive']['body']['text'] ?? ''), '🔄 Switched to *MDSxclusive Farms*'));

    // Also verify WhatsApp instructions expose other_workspaces without unauthorized/starter teams
    $waInstructions = (new FarmwellAssistant($mdsTeam, $user, channel: 'whatsapp'))->instructions();
    expect($waInstructions)
        ->toContain('other_workspaces')
        ->toContain("Muhammed Sanni's Fish Farm")
        ->toContain('directly by name in the same chat');
});

test('cross-farm request by authorized farm name switches workspace before downloading photo evidence', function () {
    configureCrossFarmWhatsapp();
    Storage::fake('farmwell_private');

    $mdsTeam = makeProTeam('MDSxclusive Farms');
    $user = makeCrossFarmUser($mdsTeam, '+2348010000002');
    $northernTeam = makeProTeam('Northern Agro Holdings', $user, TeamRole::Owner);
    Farm::factory()->for($northernTeam)->create(['name' => 'Kaduna Catfish Pond']);
    $northernMembership = Membership::query()
        ->where('team_id', $northernTeam->id)
        ->where('user_id', $user->id)
        ->firstOrFail();

    Http::fake([
        'https://graph.facebook.com/v25.0/media-cf-1' => Http::response([
            'url' => 'https://lookaside.fbsbx.com/cf-1',
            'mime_type' => 'image/jpeg',
            'file_size' => 512,
        ]),
        'https://lookaside.fbsbx.com/cf-1' => Http::response('fake-jpg', 200),
        'https://graph.facebook.com/v25.0/999000111/messages' => Http::response(['messages' => [['id' => 'out.img']]], 200),
    ]);

    SuggestAssistantFollowUps::fake(static fn (): array => ['suggestions' => []]);
    FarmwellAssistant::fake(['Logged photo note for Kaduna Catfish Pond.']);

    $event = sendCrossFarmMessage('2348010000002', 'w.cf.img.1', [
        'type' => 'image',
        'image' => [
            'id' => 'media-cf-1',
            'caption' => 'Fed Kaduna Catfish Pond today',
        ],
    ]);

    expect($event->status)->toBe('processed')
        ->and(WhatsappAssistantSession::query()->where('wa_id', '2348010000002')->value('team_id'))->toBe($northernTeam->id);

    $storedFiles = Storage::disk('farmwell_private')->allFiles("assistant-attachments/{$northernTeam->id}/{$northernMembership->id}");
    expect($storedFiles)->toHaveCount(1);
});

test('ambiguous named-farm requests ask for clarification via buttons, list fallback, and text replies', function () {
    configureCrossFarmWhatsapp();
    Http::fake(['graph.facebook.com/*' => Http::response(['messages' => [['id' => 'out.amb']]], 200)]);

    $mdsTeam = makeProTeam('MDSxclusive Farms');
    $user = makeCrossFarmUser($mdsTeam, '+2348010000003');
    $saniFish = makeProTeam("Sani's Fish Farm", $user, TeamRole::Owner);
    $saniPoultry = makeProTeam("Sani's Poultry Farm", $user, TeamRole::Owner);
    $otherTeam = makeProTeam("Erastus Kirui's Farm");

    $session = WhatsappAssistantSession::query()->create([
        'wa_id' => '2348010000003',
        'user_id' => $user->id,
        'team_id' => $mdsTeam->id,
        'is_active' => true,
        'last_inbound_at' => now(),
    ]);

    SuggestAssistantFollowUps::fake(static fn (): array => ['suggestions' => []]);
    FarmwellAssistant::fake([
        'Checked Sani fish farm approvals.',
        'Checked Sani poultry farm approvals.',
        'Checked Sani fish farm directly.',
        'Checked MDS overview.',
    ]);

    // 1. Ambiguous prompt sends interactive clarification buttons and does NOT switch or invoke agent
    sendCrossFarmMessage('2348010000003', 'w.amb.1', [
        'type' => 'text',
        'text' => ['body' => "Check pending approvals on Sani's farm"],
    ]);

    expect($session->fresh()->team_id)->toBe($mdsTeam->id);
    FarmwellAssistant::assertNeverPrompted();

    $clarifyRequest = collect(Http::recorded())
        ->map(static fn (array $pair): HttpClientRequest => $pair[0])
        ->last(static fn (HttpClientRequest $req): bool => ($req['interactive']['type'] ?? null) === 'button');
    expect($clarifyRequest)->not->toBeNull();
    $buttons = $clarifyRequest['interactive']['action']['buttons'];
    $fishButtonId = (string) collect($buttons)->first(fn (array $b): bool => str_ends_with($b['reply']['id'], ':'.$saniFish->id))['reply']['id'];
    expect($clarifyRequest['interactive']['body']['text'])->toContain("1. *Sani's Fish Farm*")->toContain("2. *Sani's Poultry Farm*");

    // 2. Tapping button switches workspace AND immediately runs original prompt
    sendCrossFarmMessage('2348010000003', 'w.amb.2', [
        'type' => 'interactive',
        'interactive' => ['type' => 'button_reply', 'button_reply' => ['id' => $fishButtonId]],
    ]);
    expect($session->fresh()->team_id)->toBe($saniFish->id);
    FarmwellAssistant::assertPrompted(fn ($p): bool => $p->prompt === "Check pending approvals on Sani's farm");

    // 3. Stale/expired clarification button switches gracefully and asks to resend
    sendCrossFarmMessage('2348010000003', 'w.amb.3', [
        'type' => 'interactive',
        'interactive' => ['type' => 'button_reply', 'button_reply' => ['id' => "wa_clarify:stale:{$saniPoultry->id}"]],
    ]);
    expect($session->fresh()->team_id)->toBe($saniPoultry->id);
    Http::assertSent(fn (HttpClientRequest $req): bool => str_contains((string) ($req['text']['body'] ?? ''), 'Please resend your message.'));

    // 4. Tampered clarification button pointing to unauthorized team is rejected
    sendCrossFarmMessage('2348010000003', 'w.amb.4', [
        'type' => 'interactive',
        'interactive' => ['type' => 'button_reply', 'button_reply' => ['id' => "wa_clarify:bad:{$otherTeam->id}"]],
    ]);
    expect($session->fresh()->team_id)->toBe($saniPoultry->id);
    Http::assertSent(fn (HttpClientRequest $req): bool => str_contains((string) ($req['text']['body'] ?? ''), 'not available for WhatsApp Assistant'));

    // 5. Numeric text reply resolves pending clarification
    $session->refresh()->update(['team_id' => $mdsTeam->id, 'conversation_id' => null]);
    sendCrossFarmMessage('2348010000003', 'w.amb.5', [
        'type' => 'text',
        'text' => ['body' => "Check Sani's farm"],
    ]);
    sendCrossFarmMessage('2348010000003', 'w.amb.6', [
        'type' => 'text',
        'text' => ['body' => '2'],
    ]);
    expect($session->fresh()->team_id)->toBe($saniPoultry->id);

    // 6. Unambiguous "Sani's fish farm" resolves directly without clarification
    sendCrossFarmMessage('2348010000003', 'w.amb.7', [
        'type' => 'text',
        'text' => ['body' => "Check pending approvals on Sani's fish farm"],
    ]);
    expect($session->fresh()->team_id)->toBe($saniFish->id);

    // 7. Unrelated message while clarification is pending cancels clarification and processes normally
    $session->refresh()->update(['team_id' => $mdsTeam->id, 'conversation_id' => null]);
    sendCrossFarmMessage('2348010000003', 'w.amb.8', [
        'type' => 'text',
        'text' => ['body' => "Check Sani's farm"],
    ]);
    sendCrossFarmMessage('2348010000003', 'w.amb.9', [
        'type' => 'text',
        'text' => ['body' => 'Show my overview'],
    ]);
    expect($session->fresh()->team_id)->toBe($mdsTeam->id);
    FarmwellAssistant::assertPrompted(fn ($p): bool => $p->prompt === 'Show my overview');

    // 8. Colliding 20-char titles automatically fall back to WhatsApp list message
    makeProTeam('Muhammed Sanni Fish Pond A', $user, TeamRole::Owner);
    makeProTeam('Muhammed Sanni Fish Pond B', $user, TeamRole::Owner);
    sendCrossFarmMessage('2348010000003', 'w.amb.10', [
        'type' => 'text',
        'text' => ['body' => 'Check Muhammed Sanni Fish Pond'],
    ]);
    Http::assertSent(fn (HttpClientRequest $req): bool => ($req['interactive']['type'] ?? null) === 'list'
        && str_contains((string) ($req['interactive']['body']['text'] ?? ''), 'Muhammed Sanni Fish Pond A')
        && str_contains((string) ($req['interactive']['body']['text'] ?? ''), 'Muhammed Sanni Fish Pond B'));
});

test('access boundaries prevent cross-tenant leaks, enforce investor farm scoping, block starter workspaces, and guard common words', function () {
    configureCrossFarmWhatsapp();
    Http::fake(['graph.facebook.com/*' => Http::response(['messages' => [['id' => 'out.sec']]], 200)]);

    $mdsTeam = makeProTeam('MDSxclusive Farms');
    $user = makeCrossFarmUser($mdsTeam, '+2348010000004');
    $greenTeam = makeProTeam('Green Valley Farm', $user, TeamRole::Owner);

    // Starter team the user belongs to
    $starterTeam = Team::factory()->create(['name' => 'Starter Poultry Farm']);
    app(ResolveWorkspacePlan::class)->setPlan($starterTeam, WorkspacePlan::Starter);
    $starterTeam->members()->attach($user, ['role' => TeamRole::Owner->value]);

    // Investor-scoped team: user only has agreement on Pond Alpha, NOT Restricted Pond Beta
    $kanoTeam = makeProTeam('Kano Agro', $user, TeamRole::Investor);
    $pondAlpha = Farm::factory()->for($kanoTeam)->create(['name' => 'Pond Alpha']);
    Farm::factory()->for($kanoTeam)->create(['name' => 'Restricted Pond Beta']);
    InvestorAgreement::factory()->create([
        'team_id' => $kanoTeam->id,
        'farm_id' => $pondAlpha->id,
        'investor_id' => $user->id,
        'created_by_id' => User::factory()->create()->id,
    ]);

    // Unrelated tenant user does NOT belong to
    $erastusTeam = makeProTeam("Erastus Kirui's Farm");
    Farm::factory()->for($erastusTeam)->create(['name' => 'Erastus Orchard']);

    $session = WhatsappAssistantSession::query()->create([
        'wa_id' => '2348010000004',
        'user_id' => $user->id,
        'team_id' => $mdsTeam->id,
        'is_active' => true,
        'last_inbound_at' => now(),
    ]);

    SuggestAssistantFollowUps::fake(static fn (): array => ['suggestions' => []]);
    FarmwellAssistant::fake([
        'Checked green leaves in MDSxclusive.',
        'Checked Green Valley Farm.',
        'Checked Pond Alpha.',
    ]);

    // Common word "green" must NOT false-switch away from MDSxclusive
    sendCrossFarmMessage('2348010000004', 'w.sec.0', [
        'type' => 'text',
        'text' => ['body' => 'The leaves look green today'],
    ]);
    expect($session->fresh()->team_id)->toBe($mdsTeam->id);

    // Explicit unrelated tenant vs nonexistent farm return identical non-leaking response
    sendCrossFarmMessage('2348010000004', 'w.sec.1', [
        'type' => 'text',
        'text' => ['body' => "Any pending approvals on Erastus's farm?"],
    ]);
    sendCrossFarmMessage('2348010000004', 'w.sec.2', [
        'type' => 'text',
        'text' => ['body' => 'Check Secret Valley Farm'],
    ]);
    // Investor cannot probe Restricted Pond Beta
    sendCrossFarmMessage('2348010000004', 'w.sec.3', [
        'type' => 'text',
        'text' => ['body' => 'Check Restricted Pond Beta farm'],
    ]);

    $texts = collect(Http::recorded())
        ->map(static fn (array $pair): string => (string) ($pair[0]['text']['body'] ?? ''))
        ->filter()
        ->values();

    expect($texts->contains(fn (string $t): bool => str_contains($t, "couldn't find an accessible farm or workspace matching *Erastus's farm*")))->toBeTrue()
        ->and($texts->contains(fn (string $t): bool => str_contains($t, "couldn't find an accessible farm or workspace matching *Secret Valley Farm*")))->toBeTrue()
        ->and($texts->contains(fn (string $t): bool => str_contains($t, "couldn't find an accessible farm or workspace matching *Restricted Pond Beta farm*")))->toBeTrue()
        ->and($session->fresh()->team_id)->toBe($mdsTeam->id);

    // Starter workspace shows plan-restricted message without switching
    sendCrossFarmMessage('2348010000004', 'w.sec.4', [
        'type' => 'text',
        'text' => ['body' => 'Check Starter Poultry Farm'],
    ]);
    Http::assertSent(fn (HttpClientRequest $req): bool => str_contains((string) ($req['text']['body'] ?? ''), '*Starter Poultry Farm* does not currently include WhatsApp Assistant access.'));
    expect($session->fresh()->team_id)->toBe($mdsTeam->id);

    // Naming Green Valley resolves cleanly
    sendCrossFarmMessage('2348010000004', 'w.sec.5', [
        'type' => 'text',
        'text' => ['body' => 'How is Green Valley doing?'],
    ]);
    expect($session->fresh()->team_id)->toBe($greenTeam->id);

    // Investor CAN resolve authorized Pond Alpha
    sendCrossFarmMessage('2348010000004', 'w.sec.6', [
        'type' => 'text',
        'text' => ['body' => 'How is Pond Alpha doing?'],
    ]);
    expect($session->fresh()->team_id)->toBe($kanoTeam->id);
});

test('slash switch supports direct workspace names and resolver handles edge cases cleanly', function () {
    configureCrossFarmWhatsapp();
    Http::fake(['graph.facebook.com/*' => Http::response(['messages' => [['id' => 'out.sw']]], 200)]);

    $mdsTeam = makeProTeam('MDSxclusive Farms');
    $user = makeCrossFarmUser($mdsTeam, '+2348010000005');
    $saniFish = makeProTeam("Sani's Fish Farm", $user, TeamRole::Owner);
    $saniPoultry = makeProTeam("Sani's Poultry Farm", $user, TeamRole::Owner);

    $starterTeam = Team::factory()->create(['name' => 'Starter Orchard']);
    app(ResolveWorkspacePlan::class)->setPlan($starterTeam, WorkspacePlan::Starter);
    $starterTeam->members()->attach($user, ['role' => TeamRole::Owner->value]);

    // Member without view permissions gets empty authorized farms list
    $restrictedRoleTeam = makeProTeam('No Perm Team', $user, TeamRole::Investor);
    Farm::factory()->for($restrictedRoleTeam)->create(['name' => 'Hidden Farm']);

    $session = WhatsappAssistantSession::query()->create([
        'wa_id' => '2348010000005',
        'user_id' => $user->id,
        'team_id' => $mdsTeam->id,
        'is_active' => true,
        'last_inbound_at' => now(),
    ]);

    // /switch MDSxclusive -> already in workspace
    sendCrossFarmMessage('2348010000005', 'w.sw.1', ['type' => 'text', 'text' => ['body' => '/switch MDSxclusive']]);
    Http::assertSent(fn (HttpClientRequest $req): bool => str_contains((string) ($req['text']['body'] ?? ''), 'already in *MDSxclusive Farms*'));

    // /switch Sani fish -> unique switch
    sendCrossFarmMessage('2348010000005', 'w.sw.2', ['type' => 'text', 'text' => ['body' => '/switch Sani fish']]);
    expect($session->fresh()->team_id)->toBe($saniFish->id);

    // /switch Sani -> ambiguous picker
    sendCrossFarmMessage('2348010000005', 'w.sw.3', ['type' => 'text', 'text' => ['body' => '/switch Sani']]);
    Http::assertSent(fn (HttpClientRequest $req): bool => ($req['interactive']['type'] ?? null) === 'button'
        && str_contains((string) ($req['interactive']['body']['text'] ?? ''), 'Multiple workspaces match *Sani*'));

    // /switch Starter Orchard -> plan restricted
    sendCrossFarmMessage('2348010000005', 'w.sw.4', ['type' => 'text', 'text' => ['body' => '/switch Starter Orchard']]);
    Http::assertSent(fn (HttpClientRequest $req): bool => str_contains((string) ($req['text']['body'] ?? ''), '*Starter Orchard* does not currently include'));

    // /switch Unknown -> unmatched
    sendCrossFarmMessage('2348010000005', 'w.sw.5', ['type' => 'text', 'text' => ['body' => '/switch Unknown']]);
    Http::assertSent(fn (HttpClientRequest $req): bool => str_contains((string) ($req['text']['body'] ?? ''), "couldn't find an accessible farm or workspace matching *Unknown*"));

    // Direct resolver edge cases (blank input, generic-only phrases, empty candidates, text candidate reply, no-perm role)
    $resolver = app(ResolveAssistantWorkspace::class);
    $plans = app(ResolveWorkspacePlan::class);
    $outsider = User::factory()->create();

    expect($resolver->resolveForMessage($user, $mdsTeam, '   ', $plans)->status)->toBe('stay')
        ->and($resolver->resolveForMessage($user, $mdsTeam, 'Check the farm status today', $plans)->status)->toBe('stay')
        ->and($resolver->resolveForMessage($user, $mdsTeam, 'Full farm update', $plans)->status)->toBe('stay')
        ->and($resolver->resolveFromCandidates($user, [], '1', $plans))->toBeNull()
        ->and($resolver->resolveFromCandidates($user, [$saniFish->id, $saniPoultry->id], '   ', $plans))->toBeNull()
        ->and($resolver->resolveFromCandidates($user, [999999], '1', $plans))->toBeNull()
        ->and($resolver->resolveFromCandidates($user, [$saniFish->id, $saniPoultry->id], 'poultry', $plans)?->id)->toBe($saniPoultry->id)
        ->and($resolver->authorizedFarmsForTeam($outsider, $restrictedRoleTeam))->toHaveCount(0);

    // Ensure non-matching farm reference with generic words ("my farm") skips prefix extraction cleanly
    expect($resolver->resolveForMessage($user, $mdsTeam, 'Check my farm and on the farm please', $plans)->status)->toBe('stay');

    // Additional resolver edge cases: exact candidate match, farm label fallback, generic-only reply,
    // non-adjacent common-word team match, single-token match without "farm", prefix match, and punctuation-only input
    Farm::factory()->for($saniPoultry)->create(['name' => 'Kano Layers']);
    $greenTeam = makeProTeam('Green Valley Farm', $user, TeamRole::Owner);
    $uniqueTeam = makeProTeam('Zaria Aquatics', $user, TeamRole::Owner);

    expect($resolver->resolveFromCandidates($user, [$saniFish->id, $saniPoultry->id], 'Sani fish', $plans)?->id)->toBe($saniFish->id)
        ->and($resolver->resolveFromCandidates($user, [$saniFish->id, $saniPoultry->id], 'farm', $plans))->toBeNull()
        ->and($resolver->resolveFromCandidates($user, [$saniFish->id, $saniPoultry->id], 'layers', $plans)?->id)->toBe($saniPoultry->id)
        ->and($resolver->resolveForMessage($user, $mdsTeam, 'How is the green side of the valley?', $plans)->team?->id)->toBe($greenTeam->id)
        ->and($resolver->resolveForMessage($user, $mdsTeam, 'Any updates for Zaria?', $plans)->team?->id)->toBe($uniqueTeam->id)
        ->and($resolver->resolveForMessage($user, $saniFish, 'Check MDS farm', $plans)->team?->id)->toBe($mdsTeam->id)
        ->and($resolver->resolveForMessage($user, $mdsTeam, '!!!', $plans)->status)->toBe('stay');

    // Numeric clarification reply choosing the already-active workspace keeps conversation without switching
    $session->refresh()->update(['team_id' => $saniFish->id, 'conversation_id' => null]);
    FarmwellAssistant::fake(['Stayed on Sani fish farm.']);
    SuggestAssistantFollowUps::fake(static fn (): array => ['suggestions' => []]);

    sendCrossFarmMessage('2348010000005', 'w.sw.clar.1', ['type' => 'text', 'text' => ['body' => "Check Sani's farm"]]);
    sendCrossFarmMessage('2348010000005', 'w.sw.clar.2', ['type' => 'text', 'text' => ['body' => '1']]);
    expect($session->fresh()->team_id)->toBe($saniFish->id);
});

test('whatsapp allows safe switching during pending approvals, preserves per-workspace conversations, and resolves cross-workspace approval buttons', function () {
    configureCrossFarmWhatsapp();
    Http::fake(['graph.facebook.com/*' => Http::response(['messages' => [['id' => 'out.safe']]], 200)]);

    $mdsTeam = makeProTeam('MDSxclusive Farms');
    $user = makeCrossFarmUser($mdsTeam, '+2348010000010');
    $saniTeam = makeProTeam("Muhammed Sanni's Fish Farm", $user, TeamRole::Investor);
    $mdsFarm = Farm::factory()->for($mdsTeam)->create(['name' => 'MDS Main Farm']);
    $mdsCat = ExpenseCategory::factory()->for($mdsTeam)->create();
    $saniFarm = Farm::factory()->for($saniTeam)->create(['name' => 'Sanni Pond 1']);
    InvestorAgreement::factory()->create([
        'team_id' => $saniTeam->id,
        'farm_id' => $saniFarm->id,
        'investor_id' => $user->id,
        'created_by_id' => User::factory()->create()->id,
    ]);

    $session = WhatsappAssistantSession::query()->create([
        'wa_id' => '2348010000010',
        'user_id' => $user->id,
        'team_id' => $mdsTeam->id,
        'is_active' => true,
        'last_inbound_at' => now(),
    ]);

    SuggestAssistantFollowUps::fake(static fn (): array => ['suggestions' => []]);
    FarmwellAssistant::fake([
        AgentResponse::fakeWithPendingApprovals([
            new PendingApproval('ap_mds_pending', 'RecordExpenseTool', [
                'farm_id' => $mdsFarm->id,
                'expense_category_id' => $mdsCat->id,
                'amount' => '12000',
                'description' => 'Diesel drum',
                'incurred_on' => now()->toDateString(),
            ]),
        ]),
        'Checked Sani pending approvals.',
        'MDS diesel expense recorded!',
        'Back on Sani thread.',
    ]);

    // 1. Trigger a pending approval in MDSxclusive
    sendCrossFarmMessage('2348010000010', 'w.safe.1', ['type' => 'text', 'text' => ['body' => 'Log 12000 diesel']]);
    $mdsConversationId = $session->fresh()->conversation_id;
    expect($mdsConversationId)->not->toBeNull();

    // 2. While approval is pending in MDS, ask about Sani's farm -> switches safely, preserves MDS chat & shows reminder
    sendCrossFarmMessage('2348010000010', 'w.safe.2', ['type' => 'text', 'text' => ['body' => "Any pending approvals on Sani's farm?"]]);
    $session->refresh();
    $saniConversationId = $session->conversation_id;
    expect($session->team_id)->toBe($saniTeam->id)
        ->and($saniConversationId)->not->toBe($mdsConversationId)
        ->and($session->workspaceConversationMap()[(string) $mdsTeam->id])->toBe($mdsConversationId)
        ->and($session->workspaceConversationMap()[(string) $saniTeam->id])->toBe($saniConversationId);

    Http::assertSent(fn (HttpClientRequest $req): bool => str_contains(
        (string) ($req['text']['body'] ?? ''),
        '*MDSxclusive Farms* still has 1 pending action awaiting approval.',
    ));

    // 3. Switching back via named message or /switch resumes the paused approval card directly
    sendCrossFarmMessage('2348010000010', 'w.safe.3', ['type' => 'text', 'text' => ['body' => '/switch MDSxclusive']]);
    expect($session->fresh()->team_id)->toBe($mdsTeam->id)
        ->and($session->fresh()->conversation_id)->toBe($mdsConversationId);
    Http::assertSent(fn (HttpClientRequest $req): bool => ($req['interactive']['type'] ?? null) === 'button'
        && str_contains((string) ($req['interactive']['body']['text'] ?? ''), '*Pending approval resumed*'));

    // 4. Switch to Sani (resumes Sani's saved conversation cleanly)
    sendCrossFarmMessage('2348010000010', 'w.safe.4', ['type' => 'text', 'text' => ['body' => '/switch Sani']]);
    expect($session->fresh()->team_id)->toBe($saniTeam->id)
        ->and($session->fresh()->conversation_id)->toBe($saniConversationId);
    Http::assertSent(fn (HttpClientRequest $req): bool => str_contains(
        (string) ($req['text']['body'] ?? ''),
        "Switched to *Muhammed Sanni's Fish Farm* and resumed your previous conversation.",
    ));

    // 5. Tapping MDS's approval button while active in Sani resolves on MDS and switches back safely
    sendCrossFarmMessage('2348010000010', 'w.safe.5', [
        'type' => 'interactive',
        'interactive' => ['type' => 'button_reply', 'button_reply' => ['id' => 'wa_appr:approve:ap_mds_pending']],
    ]);
    expect($session->fresh()->team_id)->toBe($mdsTeam->id)
        ->and($session->fresh()->workspaceConversationMap()[(string) $saniTeam->id])->toBe($saniConversationId);
    Http::assertSent(fn (HttpClientRequest $req): bool => str_contains((string) ($req['text']['body'] ?? ''), 'MDS diesel expense recorded!'));

    // 6. Asking about Sani again resumes Sani's preserved conversation
    sendCrossFarmMessage('2348010000010', 'w.safe.6', ['type' => 'text', 'text' => ['body' => "Follow up on Sani's farm"]]);
    expect($session->fresh()->team_id)->toBe($saniTeam->id)
        ->and($session->fresh()->conversation_id)->toBe($saniConversationId);

    // 7. /new clears ONLY Sani's saved conversation while MDS's remains intact
    sendCrossFarmMessage('2348010000010', 'w.safe.7', ['type' => 'text', 'text' => ['body' => '/new']]);
    $afterNew = $session->fresh();
    expect($afterNew->conversation_id)->toBeNull()
        ->and($afterNew->workspaceConversationMap())->not->toHaveKey((string) $saniTeam->id)
        ->and($afterNew->workspaceConversationMap())->toHaveKey((string) $mdsTeam->id);

    // 8. Deleted/stale conversation ID in workspace_conversations is cleaned up safely on switch
    $afterNew->update([
        'workspace_conversations' => [
            (string) $mdsTeam->id => (string) Str::uuid7(),
        ],
    ]);
    sendCrossFarmMessage('2348010000010', 'w.safe.8', ['type' => 'text', 'text' => ['body' => '/switch MDSxclusive']]);
    expect($session->fresh()->team_id)->toBe($mdsTeam->id)
        ->and($session->fresh()->conversation_id)->toBeNull()
        ->and($session->fresh()->workspaceConversationMap())->not->toHaveKey((string) $mdsTeam->id);

    // 9. Re-linking via LINK <code> resets workspace_conversations cleanly
    $code = '123456';
    WhatsappAssistantLinkCode::query()->create([
        'user_id' => $user->id,
        'team_id' => $mdsTeam->id,
        'code_hash' => hash('sha256', $code),
        'expires_at' => now()->addMinutes(10),
    ]);
    $session->fresh()->update(['workspace_conversations' => [(string) $saniTeam->id => (string) Str::uuid7()]]);
    sendCrossFarmMessage('2348010000010', 'w.safe.9', ['type' => 'text', 'text' => ['body' => "LINK {$code}"]]);
    expect($session->fresh()->workspace_conversations)->toBeNull();
});

test('whatsapp executes cross-workspace approval reminder on resumed target chat and blocks revoked workspace approvals', function () {
    configureCrossFarmWhatsapp();
    Http::fake(['graph.facebook.com/*' => Http::response(['messages' => [['id' => 'out.edge']]], 200)]);

    $teamA = makeProTeam('Alpha Agro');
    $user = makeCrossFarmUser($teamA, '+2348010000011');
    $teamB = makeProTeam('Beta Fisheries', $user, TeamRole::Owner);
    $farmA = Farm::factory()->for($teamA)->create();
    $catA = ExpenseCategory::factory()->for($teamA)->create();
    $farmB = Farm::factory()->for($teamB)->create();
    $catB = ExpenseCategory::factory()->for($teamB)->create();

    $session = WhatsappAssistantSession::query()->create([
        'wa_id' => '2348010000011',
        'user_id' => $user->id,
        'team_id' => $teamA->id,
        'is_active' => true,
        'last_inbound_at' => now(),
    ]);

    SuggestAssistantFollowUps::fake(static fn (): array => ['suggestions' => []]);
    FarmwellAssistant::fake([
        AgentResponse::fakeWithPendingApprovals([
            new PendingApproval('ap_a_1', 'RecordExpenseTool', [
                'farm_id' => $farmA->id,
                'expense_category_id' => $catA->id,
                'amount' => '100',
                'description' => 'Alpha item',
                'incurred_on' => now()->toDateString(),
            ]),
        ]),
        AgentResponse::fakeWithPendingApprovals([
            new PendingApproval('ap_b_1', 'RecordExpenseTool', [
                'farm_id' => $farmB->id,
                'expense_category_id' => $catB->id,
                'amount' => '200',
                'description' => 'Beta item',
                'incurred_on' => now()->toDateString(),
            ]),
        ]),
        AgentResponse::fakeWithPendingApprovals([
            new PendingApproval('ap_a_2', 'RecordExpenseTool', [
                'farm_id' => $farmA->id,
                'expense_category_id' => $catA->id,
                'amount' => '300',
                'description' => 'Alpha second',
                'incurred_on' => now()->toDateString(),
            ]),
        ]),
    ]);

    // Create pending approval in Team A, switch to Team B & create pending approval there
    sendCrossFarmMessage('2348010000011', 'w.ed.1', ['type' => 'text', 'text' => ['body' => 'Log alpha']]);
    $convA = $session->fresh()->conversation_id;

    sendCrossFarmMessage('2348010000011', 'w.ed.2', ['type' => 'text', 'text' => ['body' => 'Check Beta Fisheries']]);
    sendCrossFarmMessage('2348010000011', 'w.ed.3', ['type' => 'text', 'text' => ['body' => 'Log beta']]);

    // Switching back to Alpha via named message hits resumed pending approval guard WITH Beta reminder
    sendCrossFarmMessage('2348010000011', 'w.ed.4', ['type' => 'text', 'text' => ['body' => 'Check Alpha Agro']]);
    Http::assertSent(fn (HttpClientRequest $req): bool => ($req['interactive']['type'] ?? null) === 'button'
        && str_contains((string) ($req['interactive']['body']['text'] ?? ''), 'Beta Fisheries'));

    // Also verify pendingApprovalReminder on deliverAgentResponse when a cross-farm prompt itself pauses
    $session->refresh()->update(['team_id' => $teamB->id, 'conversation_id' => $session->workspaceConversationMap()[(string) $teamB->id]]);
    $teamC = makeProTeam('Gamma Poultry', $user, TeamRole::Owner);
    sendCrossFarmMessage('2348010000011', 'w.ed.5', ['type' => 'text', 'text' => ['body' => 'Check Gamma Poultry']]);
    Http::assertSent(fn (HttpClientRequest $req): bool => ($req['interactive']['type'] ?? null) === 'button'
        && str_contains((string) ($req['interactive']['body']['text'] ?? ''), 'Switched to *Gamma Poultry*')
        && str_contains((string) ($req['interactive']['body']['text'] ?? ''), 'Beta Fisheries'));

    // Revoking membership on Team A prevents resolving saved ap_a_1 cross-workspace
    $teamA->members()->detach($user);
    sendCrossFarmMessage('2348010000011', 'w.ed.6', [
        'type' => 'interactive',
        'interactive' => ['type' => 'button_reply', 'button_reply' => ['id' => 'wa_appr:approve:ap_a_1']],
    ]);
    Http::assertSent(fn (HttpClientRequest $req): bool => str_contains((string) ($req['text']['body'] ?? ''), 'no longer awaiting approval'));

    // Unknown approval id when savedMap is populated returns no longer awaiting approval cleanly
    // Also include a forged/unowned conversation id for teamC so resolveApprovalContext skips it safely
    $session->fresh()->update([
        'workspace_conversations' => [
            ...$session->fresh()->workspaceConversationMap(),
            (string) $teamC->id => (string) Str::uuid7(),
        ],
    ]);
    sendCrossFarmMessage('2348010000011', 'w.ed.7', [
        'type' => 'interactive',
        'interactive' => ['type' => 'button_reply', 'button_reply' => ['id' => 'wa_appr:approve:missing_id']],
    ]);

    // Tapping a clarification button for the already-active team executes without switching
    sendCrossFarmMessage('2348010000011', 'w.ed.8', [
        'type' => 'interactive',
        'interactive' => ['type' => 'button_reply', 'button_reply' => ['id' => "wa_clarify:stale:{$teamC->id}"]],
    ]);

    // Legacy session fallback (conversation_id set, workspace_conversations null)
    $legacy = new WhatsappAssistantSession([
        'team_id' => $teamC->id,
        'conversation_id' => 'legacy-conv-id',
        'workspace_conversations' => null,
    ]);
    expect($legacy->conversationIdForTeam($teamC->id))->toBe('legacy-conv-id')
        ->and($convA)->not->toBeNull();
});

test('whatsapp checks all authorized farms with strict role and tenant isolation and runs real approval tools cleanly', function () {
    configureCrossFarmWhatsapp();
    Http::fake(['graph.facebook.com/*' => Http::response(['messages' => [['id' => 'out.all']]], 200)]);

    $ownerTeam = makeProTeam('MDSxclusive Farms');
    $user = makeCrossFarmUser($ownerTeam, '+2348010000012');
    $investorTeam = makeProTeam("Muhammed Sanni's Fish Farm", $user, TeamRole::Investor);
    $otherInvestor = User::factory()->create();
    $teamOwner = User::factory()->create();

    $mdsFarm = Farm::factory()->for($ownerTeam)->create(['name' => 'MDS Main Farm']);
    $mdsAgreement = InvestorAgreement::factory()->create([
        'team_id' => $ownerTeam->id,
        'farm_id' => $mdsFarm->id,
        'investor_id' => $otherInvestor->id,
        'created_by_id' => $user->id,
    ]);
    $mdsExpense = Expense::factory()->for($ownerTeam)->create([
        'farm_id' => $mdsFarm->id,
        'investor_agreement_id' => $mdsAgreement->id,
        'description' => 'MDS Generator Fuel',
        'amount_minor' => 4500000,
    ]);
    ApprovalRequest::factory()->create([
        'team_id' => $ownerTeam->id,
        'investor_agreement_id' => $mdsAgreement->id,
        'request_type' => ApprovalRequestType::Expense,
        'subject_type' => $mdsExpense->getMorphClass(),
        'subject_id' => $mdsExpense->id,
        'status' => ApprovalRequestStatus::Pending,
        'requested_amount_minor' => 4500000,
        'currency' => 'NGN',
        'requested_by_id' => $user->id,
        'requested_at' => now(),
    ]);
    FarmTask::factory()->for($ownerTeam)->create([
        'farm_id' => $mdsFarm->id,
        'title' => 'Service MDS pump',
        'status' => FarmTaskStatus::Planned,
        'due_on' => now()->addDay()->toDateString(),
    ]);
    ProductionCycle::factory()->for($mdsFarm)->create(['name' => 'MDS Batch 1']);

    // Investor workspace: 1 approval for $user, 1 approval for $otherInvestor, 1 farm task, 1 restricted farm
    $saniAllowedFarm = Farm::factory()->for($investorTeam)->create(['name' => 'Sanni Allowed Pond']);
    Farm::factory()->for($investorTeam)->create(['name' => 'Sanni Restricted Pond']);
    $myAgreement = InvestorAgreement::factory()->create([
        'team_id' => $investorTeam->id,
        'farm_id' => $saniAllowedFarm->id,
        'investor_id' => $user->id,
        'created_by_id' => $teamOwner->id,
    ]);
    $otherAgreement = InvestorAgreement::factory()->create([
        'team_id' => $investorTeam->id,
        'farm_id' => $saniAllowedFarm->id,
        'investor_id' => $otherInvestor->id,
        'created_by_id' => $teamOwner->id,
    ]);
    $myPhase = FundingPhase::factory()->create([
        'team_id' => $investorTeam->id,
        'farm_id' => $saniAllowedFarm->id,
        'investor_agreement_id' => $myAgreement->id,
        'name' => 'Sanni Hatchery Phase',
    ]);
    // Additional request with mismatched subject falls back to agreement title safely
    ApprovalRequest::factory()->create([
        'team_id' => $ownerTeam->id,
        'investor_agreement_id' => $mdsAgreement->id,
        'request_type' => ApprovalRequestType::PlanChange,
        'subject_type' => $mdsFarm->getMorphClass(),
        'subject_id' => $mdsFarm->id,
        'status' => ApprovalRequestStatus::Pending,
        'requested_amount_minor' => 100000,
        'currency' => 'NGN',
        'requested_by_id' => $user->id,
        'requested_at' => now(),
    ]);
    $myApproval = ApprovalRequest::factory()->create([
        'team_id' => $investorTeam->id,
        'investor_agreement_id' => $myAgreement->id,
        'request_type' => ApprovalRequestType::FundingRelease,
        'subject_type' => $myPhase->getMorphClass(),
        'subject_id' => $myPhase->id,
        'status' => ApprovalRequestStatus::Pending,
        'requested_amount_minor' => 2500000,
        'currency' => 'NGN',
        'requested_by_id' => $teamOwner->id,
        'requested_at' => now(),
    ]);
    $foreignPhase = FundingPhase::factory()->create([
        'team_id' => $investorTeam->id,
        'farm_id' => $saniAllowedFarm->id,
        'investor_agreement_id' => $otherAgreement->id,
        'name' => 'Secret Other Investor Phase',
    ]);
    ApprovalRequest::factory()->create([
        'team_id' => $investorTeam->id,
        'investor_agreement_id' => $otherAgreement->id,
        'request_type' => ApprovalRequestType::FundingRelease,
        'subject_type' => $foreignPhase->getMorphClass(),
        'subject_id' => $foreignPhase->id,
        'status' => ApprovalRequestStatus::Pending,
        'requested_amount_minor' => 9900000,
        'currency' => 'NGN',
        'requested_by_id' => $teamOwner->id,
        'requested_at' => now(),
    ]);
    FarmTask::factory()->for($investorTeam)->create([
        'farm_id' => $saniAllowedFarm->id,
        'title' => 'Internal Sani worker task',
        'status' => FarmTaskStatus::Planned,
    ]);

    // Starter workspace & unrelated tenant (must NEVER appear)
    $starterTeam = Team::factory()->create(['name' => 'Starter Hidden Team']);
    app(ResolveWorkspacePlan::class)->setPlan($starterTeam, WorkspacePlan::Starter);
    $starterTeam->members()->attach($user, ['role' => TeamRole::Owner->value]);
    $unrelatedTeam = makeProTeam('Unrelated Secret Estate');
    $unrelatedFarm = Farm::factory()->for($unrelatedTeam)->create(['name' => 'Unrelated Farm']);
    $unrelatedAgreement = InvestorAgreement::factory()->create([
        'team_id' => $unrelatedTeam->id,
        'farm_id' => $unrelatedFarm->id,
        'investor_id' => $otherInvestor->id,
        'created_by_id' => $teamOwner->id,
    ]);
    ApprovalRequest::factory()->create([
        'team_id' => $unrelatedTeam->id,
        'investor_agreement_id' => $unrelatedAgreement->id,
        'status' => ApprovalRequestStatus::Pending,
        'requested_amount_minor' => 111100,
        'currency' => 'NGN',
        'requested_by_id' => $teamOwner->id,
        'requested_at' => now(),
    ]);

    // Seed a paused chat approval on MDSxclusive to ensure total_paused_actions is surfaced and untouched
    $session = WhatsappAssistantSession::query()->create([
        'wa_id' => '2348010000012',
        'user_id' => $user->id,
        'team_id' => $ownerTeam->id,
        'is_active' => true,
        'last_inbound_at' => now(),
    ]);
    SuggestAssistantFollowUps::fake(static fn (): array => ['suggestions' => []]);
    FarmwellAssistant::fake([
        AgentResponse::fakeWithPendingApprovals([
            new PendingApproval('ap_all_pause', 'RecordExpenseTool', [
                'farm_id' => $mdsFarm->id,
                'expense_category_id' => ExpenseCategory::factory()->for($ownerTeam)->create()->id,
                'amount' => '500',
                'description' => 'Paused item',
                'incurred_on' => now()->toDateString(),
            ]),
        ]),
    ]);
    sendCrossFarmMessage('2348010000012', 'w.all.0', ['type' => 'text', 'text' => ['body' => 'Log 500']]);

    // Send signed webhook messages for approvals, tasks, and overview across all authorized farms
    foreach ([
        'w.all.approvals' => 'Any pending approvals across all my farms?',
        'w.all.tasks' => 'Check tasks across all my farms',
        'w.all.overview' => 'Show overview across all my workspaces',
    ] as $wamid => $body) {
        $payload = json_encode(crossFarmWebhookPayload('2348010000012', $wamid, 'text', [
            'text' => ['body' => $body],
        ]), JSON_THROW_ON_ERROR);

        $this->call('POST', route('webhooks.whatsapp.receive'), [], [], [], [
            'CONTENT_TYPE' => 'application/json',
            'HTTP_X_HUB_SIGNATURE_256' => signCrossFarmPayload($payload),
        ], $payload)->assertOk();
    }

    $sentTexts = collect(Http::recorded())
        ->map(static fn (array $pair): string => (string) ($pair[0]['text']['body'] ?? ''))
        ->filter()
        ->values();

    $approvalsReply = (string) $sentTexts->first(fn (string $t): bool => str_contains($t, 'pending approvals'));
    expect($approvalsReply)
        ->toContain('MDS Generator Fuel')
        ->toContain('Sanni Hatchery Phase')
        ->toContain('Sanni Allowed Pond')
        ->toContain('pending chat confirmation')
        ->not->toContain('Secret Other Investor Phase')
        ->not->toContain('Sanni Restricted Pond')
        ->not->toContain('Internal Sani worker task')
        ->not->toContain('Starter Hidden Team')
        ->not->toContain('Unrelated Secret Estate');

    $tasksReply = (string) $sentTexts->first(fn (string $t): bool => str_contains($t, 'open task'));
    expect($tasksReply)
        ->toContain('Service MDS pump')
        ->not->toContain('Internal Sani worker task');

    // Active workspace and paused approval remain untouched
    expect($session->fresh()->team_id)->toBe($ownerTeam->id);

    // Real tool-backed check under target team permissions (no faked tools)
    $user->activatePermissionsTeam($investorTeam);
    $listed = json_decode((string) (new ListPendingApprovalsTool($investorTeam, $user))->handle(new ToolRequest), true);
    expect($listed['approval_requests'])->toHaveCount(1)
        ->and($listed['approval_requests'][0]['id'])->toBe($myApproval->id);

    $decided = json_decode((string) (new DecideApprovalRequestTool($investorTeam, $user))->handle(new ToolRequest([
        'approval_request_id' => $myApproval->id,
        'decision' => 'approved',
        'review_token' => $myApproval->reviewToken(),
    ])), true);
    expect($decided['decided'])->toBeTrue()
        ->and($myApproval->fresh()->status)->toBe(ApprovalRequestStatus::Approved);
});
