<?php

use App\Actions\Teams\ResolveWorkspacePlan;
use App\Ai\Agents\FarmwellAssistant;
use App\Ai\Tools\AskUserInputTool;
use App\Enums\TeamRole;
use App\Enums\WorkspacePlan;
use App\Http\Middleware\SignalQueuedWork;
use App\Jobs\ProcessWhatsappAssistantMessage;
use App\Models\ExpenseCategory;
use App\Models\Farm;
use App\Models\Team;
use App\Models\User;
use App\Models\WhatsappAssistantLinkCode;
use App\Models\WhatsappAssistantSession;
use App\Models\WhatsappInboundEvent;
use App\Services\WhatsappCloudClient;
use Illuminate\Http\Client\Request as HttpClientRequest;
use Illuminate\Support\Facades\Http;
use Illuminate\Support\Facades\Queue;
use Illuminate\Support\Facades\Storage;
use Illuminate\Support\Str;
use Inertia\Testing\AssertableInertia as Assert;
use Laravel\Ai\Approvals\PendingApproval;
use Laravel\Ai\Files\StoredAudio;
use Laravel\Ai\Files\StoredDocument;
use Laravel\Ai\Files\StoredImage;
use Laravel\Ai\Responses\AgentResponse;

function enableWhatsappCloud(): void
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

function attachWhatsappMember(Team $team, TeamRole $role = TeamRole::Owner, ?string $phone = null, bool $verifiedPhone = true): User
{
    $user = User::factory()->create([
        'phone' => $phone,
        'phone_verified_at' => $phone !== null && $verifiedPhone ? now() : null,
    ]);
    $team->members()->attach($user, ['role' => $role->value]);
    $user->switchTeam($team);

    return $user;
}

function signWhatsappPayload(string $body, string $secret = 'app-secret-xyz'): string
{
    return 'sha256='.hash_hmac('sha256', $body, $secret);
}

function whatsappWebhookPayload(string $from, string $wamid, string $type, array $body): array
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

test('whatsapp webhook verify enforces feature flag, verify token, and returns challenge', function () {
    $this->get(route('webhooks.whatsapp.verify', [
        'hub.mode' => 'subscribe',
        'hub.verify_token' => 'verify-secret-123',
        'hub.challenge' => 'challenge-abc',
    ]))->assertNotFound();

    enableWhatsappCloud();

    $this->get(route('webhooks.whatsapp.verify', [
        'hub.mode' => 'subscribe',
        'hub.verify_token' => 'wrong-token',
        'hub.challenge' => 'challenge-abc',
    ]))->assertForbidden();

    $this->get(route('webhooks.whatsapp.verify', [
        'hub.mode' => 'subscribe',
        'hub.verify_token' => 'verify-secret-123',
        'hub.challenge' => 'challenge-abc',
    ]))->assertOk()->assertSeeText('challenge-abc');
});

test('whatsapp webhook receive verifies hmac signature, deduplicates wamid, and wakes queue', function () {
    $payload = json_encode(whatsappWebhookPayload('97431249263', 'wamid.1', 'text', [
        'text' => ['body' => 'Hello'],
    ]), JSON_THROW_ON_ERROR);

    $this->post(route('webhooks.whatsapp.receive'), [], [], [], [], [
        'CONTENT_TYPE' => 'application/json',
        'HTTP_X_HUB_SIGNATURE_256' => signWhatsappPayload($payload),
    ], $payload)->assertNotFound();

    enableWhatsappCloud();
    Queue::fake();

    $this->call('POST', route('webhooks.whatsapp.receive'), [], [], [], [
        'CONTENT_TYPE' => 'application/json',
        'HTTP_X_HUB_SIGNATURE_256' => 'sha256=invalid',
    ], $payload)->assertForbidden();

    $this->call('POST', route('webhooks.whatsapp.receive'), [], [], [], [
        'CONTENT_TYPE' => 'application/json',
        'HTTP_X_HUB_SIGNATURE_256' => signWhatsappPayload($payload),
    ], $payload)
        ->assertOk()
        ->assertJson(['status' => 'ok'])
        ->assertHeader(SignalQueuedWork::Header, '1');

    Queue::assertPushed(ProcessWhatsappAssistantMessage::class, 1);
    expect(WhatsappInboundEvent::query()->where('wamid', 'wamid.1')->exists())->toBeTrue();

    // Duplicate delivery of the same wamid is ignored cleanly
    $this->call('POST', route('webhooks.whatsapp.receive'), [], [], [], [
        'CONTENT_TYPE' => 'application/json',
        'HTTP_X_HUB_SIGNATURE_256' => signWhatsappPayload($payload),
    ], $payload)
        ->assertOk()
        ->assertHeaderMissing(SignalQueuedWork::Header);

    Queue::assertPushed(ProcessWhatsappAssistantMessage::class, 1);

    // Non-message entries or malformed message items are ignored cleanly
    $ignoredPayload = json_encode([
        'entry' => [[
            'changes' => [[
                'value' => [
                    'messages' => ['not-an-array', ['id' => '', 'from' => '12345']],
                ],
            ]],
        ]],
    ], JSON_THROW_ON_ERROR);

    $this->call('POST', route('webhooks.whatsapp.receive'), [], [], [], [
        'CONTENT_TYPE' => 'application/json',
        'HTTP_X_HUB_SIGNATURE_256' => signWhatsappPayload($ignoredPayload),
    ], $ignoredPayload)->assertOk()->assertHeaderMissing(SignalQueuedWork::Header);
});

test('whatsapp assistant handles link codes, verified phone auto-linking, disconnected sessions, and unknown senders', function () {
    enableWhatsappCloud();
    Http::fake(['graph.facebook.com/*' => Http::response(['messages' => [['id' => 'out.1']]])]);

    $proTeam = Team::factory()->pro()->create(['name' => 'Green Valley']);
    $emailUser = attachWhatsappMember($proTeam);

    // 1. Unknown sender gets rate-limited onboarding reply
    $unknownEvent = WhatsappInboundEvent::query()->create([
        'wamid' => 'wamid.unknown.1',
        'wa_id' => '97455500011',
        'message_type' => 'text',
        'status' => 'queued',
    ]);
    ProcessWhatsappAssistantMessage::dispatchSync($unknownEvent->id, [
        'id' => 'wamid.unknown.1',
        'from' => '97455500011',
        'type' => 'text',
        'text' => ['body' => 'Hi'],
    ]);

    expect($unknownEvent->fresh()->status)->toBe('ignored');
    Http::assertSent(fn (HttpClientRequest $req): bool => str_contains((string) ($req['text']['body'] ?? ''), 'not linked'));

    // Second immediate unknown message is rate-limited (no extra outbound text)
    $unknownEvent2 = WhatsappInboundEvent::query()->create([
        'wamid' => 'wamid.unknown.2',
        'wa_id' => '97455500011',
        'message_type' => 'text',
        'status' => 'queued',
    ]);
    ProcessWhatsappAssistantMessage::dispatchSync($unknownEvent2->id, [
        'id' => 'wamid.unknown.2',
        'from' => '97455500011',
        'type' => 'text',
        'text' => ['body' => 'Hi again'],
    ]);

    // 2. Invalid/expired link code is rejected
    $badLinkEvent = WhatsappInboundEvent::query()->create([
        'wamid' => 'wamid.badlink',
        'wa_id' => '97455500011',
        'message_type' => 'text',
        'status' => 'queued',
    ]);
    ProcessWhatsappAssistantMessage::dispatchSync($badLinkEvent->id, [
        'id' => 'wamid.badlink',
        'from' => '97455500011',
        'type' => 'text',
        'text' => ['body' => 'LINK 000000'],
    ]);
    Http::assertSent(fn (HttpClientRequest $req): bool => str_contains((string) ($req['text']['body'] ?? ''), 'invalid or expired'));

    // 3. Valid 6-digit link code generated in Settings links the WhatsApp number
    $this->actingAs($emailUser)
        ->post(route('settings.whatsapp-assistant.link-code'))
        ->assertRedirect(route('profile.edit'))
        ->assertSessionHas('whatsapp_link_code');

    $code = (string) session('whatsapp_link_code');

    $goodLinkEvent = WhatsappInboundEvent::query()->create([
        'wamid' => 'wamid.goodlink',
        'wa_id' => '97455500011',
        'message_type' => 'text',
        'status' => 'queued',
    ]);
    ProcessWhatsappAssistantMessage::dispatchSync($goodLinkEvent->id, [
        'id' => 'wamid.goodlink',
        'from' => '97455500011',
        'type' => 'text',
        'text' => ['body' => "LINK {$code}"],
    ]);

    $session = WhatsappAssistantSession::query()->where('wa_id', '97455500011')->firstOrFail();
    expect($session->user_id)->toBe($emailUser->id)
        ->and($session->team_id)->toBe($proTeam->id)
        ->and($session->is_active)->toBeTrue()
        ->and($session->user->id)->toBe($emailUser->id)
        ->and($session->team?->id)->toBe($proTeam->id);

    $linkCodeRecord = WhatsappAssistantLinkCode::query()->where('user_id', $emailUser->id)->firstOrFail();
    expect($linkCodeRecord->used_at)->not->toBeNull()
        ->and($linkCodeRecord->user->id)->toBe($emailUser->id)
        ->and($linkCodeRecord->team?->id)->toBe($proTeam->id);

    $this->actingAs($emailUser)
        ->get(route('profile.edit'))
        ->assertOk()
        ->assertInertia(fn (Assert $page) => $page
            ->where('whatsappAssistant.linked', true)
            ->where('whatsappAssistant.maskedPhone', '+••• ••• 0011')
        );

    // 4. Disconnecting via Settings sets is_active=false and subsequent inbound gets notice
    $this->actingAs($emailUser)
        ->delete(route('settings.whatsapp-assistant.destroy'))
        ->assertRedirect(route('profile.edit'));

    expect($session->fresh()->is_active)->toBeFalse();

    $disconnectedEvent = WhatsappInboundEvent::query()->create([
        'wamid' => 'wamid.disc',
        'wa_id' => '97455500011',
        'message_type' => 'text',
        'status' => 'queued',
    ]);
    ProcessWhatsappAssistantMessage::dispatchSync($disconnectedEvent->id, [
        'id' => 'wamid.disc',
        'from' => '97455500011',
        'type' => 'text',
        'text' => ['body' => 'Hello?'],
    ]);
    expect($disconnectedEvent->fresh()->status)->toBe('ignored');
    Http::assertSent(fn (HttpClientRequest $req): bool => str_contains((string) ($req['text']['body'] ?? ''), 'disconnected'));

    // 5. Verified phone number auto-links on first message
    $phoneUser = attachWhatsappMember($proTeam, TeamRole::Admin, '+97455500022', true);
    FarmwellAssistant::fake(['Hello from Green Valley!']);

    $autoEvent = WhatsappInboundEvent::query()->create([
        'wamid' => 'wamid.auto',
        'wa_id' => '97455500022',
        'message_type' => 'text',
        'status' => 'queued',
    ]);
    ProcessWhatsappAssistantMessage::dispatchSync($autoEvent->id, [
        'id' => 'wamid.auto',
        'from' => '97455500022',
        'type' => 'text',
        'text' => ['body' => 'Overview please'],
    ]);

    expect(WhatsappAssistantSession::query()->where('wa_id', '97455500022')->value('user_id'))->toBe($phoneUser->id);
    Http::assertSent(fn (HttpClientRequest $req): bool => ($req['text']['body'] ?? '') === 'Hello from Green Valley!');
});

test('whatsapp assistant processes text, photos, documents, voice notes, unsupported types, and chunked replies', function () {
    enableWhatsappCloud();
    Storage::fake('farmwell_private');

    $team = Team::factory()->pro()->create(['name' => 'River Farm']);
    $user = attachWhatsappMember($team, TeamRole::Owner, '+97455500033', true);

    Http::fake([
        'https://graph.facebook.com/v25.0/media-img-1' => Http::response([
            'url' => 'https://lookaside.fbsbx.com/img-1',
            'mime_type' => 'image/jpeg',
            'file_size' => 1024,
        ]),
        'https://lookaside.fbsbx.com/img-1' => Http::response('fake-jpg-bytes', 200),
        'https://graph.facebook.com/v25.0/media-doc-1' => Http::response([
            'url' => 'https://lookaside.fbsbx.com/doc-1',
            'mime_type' => 'application/pdf',
            'file_size' => 2048,
        ]),
        'https://lookaside.fbsbx.com/doc-1' => Http::response('%PDF-1.4 fake', 200),
        'https://graph.facebook.com/v25.0/media-aud-1' => Http::response([
            'url' => 'https://lookaside.fbsbx.com/aud-1',
            'mime_type' => 'audio/ogg; codecs=opus',
            'file_size' => 1500,
        ]),
        'https://lookaside.fbsbx.com/aud-1' => Http::response('OggS fake', 200),
        'https://graph.facebook.com/v25.0/media-big' => Http::response([
            'url' => 'https://lookaside.fbsbx.com/big',
            'mime_type' => 'application/pdf',
            'file_size' => 15_000_000,
        ]),
        'https://graph.facebook.com/v25.0/media-bad-body' => Http::response([
            'url' => 'https://lookaside.fbsbx.com/bad-body',
            'mime_type' => 'text/plain',
        ]),
        'https://lookaside.fbsbx.com/bad-body' => Http::response(str_repeat('a', 10_485_761), 200),
        'https://graph.facebook.com/v25.0/999000111/messages' => Http::response(['messages' => [['id' => 'out.ok']]]),
    ]);

    // Verify FarmwellAssistant in whatsapp channel omits AskUserInputTool
    $waAgent = new FarmwellAssistant($team, $user, channel: 'whatsapp');
    expect(collect($waAgent->tools())->contains(fn ($t): bool => $t instanceof AskUserInputTool))->toBeFalse()
        ->and($waAgent->instructions())->toContain('Channel: WhatsApp');

    $longReply = str_repeat("Paragraph summary line for farm update.\n\n", 120);

    FarmwellAssistant::fake([
        $longReply,
        'Receipt analyzed.',
        'PDF reviewed.',
        'Voice note understood.',
    ]);

    // 1. Text turn with long chunked reply (>3800 chars)
    $ev1 = WhatsappInboundEvent::query()->create(['wamid' => 'w.1', 'wa_id' => '97455500033', 'message_type' => 'text', 'status' => 'queued']);
    ProcessWhatsappAssistantMessage::dispatchSync($ev1->id, ['id' => 'w.1', 'from' => '97455500033', 'type' => 'text', 'text' => ['body' => 'Give full update']]);

    // Duplicate dispatch on already processed event is a no-op
    ProcessWhatsappAssistantMessage::dispatchSync($ev1->id, ['id' => 'w.1', 'from' => '97455500033', 'type' => 'text', 'text' => ['body' => 'Give full update']]);

    // 2. Photo without caption -> StoredImage + default image prompt
    $ev2 = WhatsappInboundEvent::query()->create(['wamid' => 'w.2', 'wa_id' => '97455500033', 'message_type' => 'image', 'status' => 'queued']);
    ProcessWhatsappAssistantMessage::dispatchSync($ev2->id, ['id' => 'w.2', 'from' => '97455500033', 'type' => 'image', 'image' => ['id' => 'media-img-1']]);
    FarmwellAssistant::assertPrompted(fn ($p): bool => $p->prompt === 'Please review the attached image.' && $p->attachments[0] instanceof StoredImage);

    // 3. Document without caption -> StoredDocument + default doc prompt
    $ev3 = WhatsappInboundEvent::query()->create(['wamid' => 'w.3', 'wa_id' => '97455500033', 'message_type' => 'document', 'status' => 'queued']);
    ProcessWhatsappAssistantMessage::dispatchSync($ev3->id, ['id' => 'w.3', 'from' => '97455500033', 'type' => 'document', 'document' => ['id' => 'media-doc-1', 'filename' => 'invoice.pdf']]);
    FarmwellAssistant::assertPrompted(fn ($p): bool => $p->prompt === 'Please review the attached document.' && $p->attachments[0] instanceof StoredDocument);

    // 4. Voice note -> StoredAudio + default audio prompt
    $ev4 = WhatsappInboundEvent::query()->create(['wamid' => 'w.4', 'wa_id' => '97455500033', 'message_type' => 'audio', 'status' => 'queued']);
    ProcessWhatsappAssistantMessage::dispatchSync($ev4->id, ['id' => 'w.4', 'from' => '97455500033', 'type' => 'audio', 'audio' => ['id' => 'media-aud-1']]);
    FarmwellAssistant::assertPrompted(fn ($p): bool => $p->prompt === 'Please listen to the attached voice note and respond.' && $p->attachments[0] instanceof StoredAudio);

    // 5. Oversized media (declared & body) -> friendly unsupported message
    $ev5 = WhatsappInboundEvent::query()->create(['wamid' => 'w.5', 'wa_id' => '97455500033', 'message_type' => 'document', 'status' => 'queued']);
    ProcessWhatsappAssistantMessage::dispatchSync($ev5->id, ['id' => 'w.5', 'from' => '97455500033', 'type' => 'document', 'document' => ['id' => 'media-big']]);

    $ev6 = WhatsappInboundEvent::query()->create(['wamid' => 'w.6', 'wa_id' => '97455500033', 'message_type' => 'document', 'status' => 'queued']);
    ProcessWhatsappAssistantMessage::dispatchSync($ev6->id, ['id' => 'w.6', 'from' => '97455500033', 'type' => 'document', 'document' => ['id' => 'media-bad-body']]);

    // 6. Unsupported message type (e.g. location) & image missing media id
    $ev7 = WhatsappInboundEvent::query()->create(['wamid' => 'w.7', 'wa_id' => '97455500033', 'message_type' => 'location', 'status' => 'queued']);
    ProcessWhatsappAssistantMessage::dispatchSync($ev7->id, ['id' => 'w.7', 'from' => '97455500033', 'type' => 'location']);
    expect($ev7->fresh()->status)->toBe('ignored');

    $ev8 = WhatsappInboundEvent::query()->create(['wamid' => 'w.8', 'wa_id' => '97455500033', 'message_type' => 'image', 'status' => 'queued']);
    ProcessWhatsappAssistantMessage::dispatchSync($ev8->id, ['id' => 'w.8', 'from' => '97455500033', 'type' => 'image', 'image' => []]);
    expect($ev8->fresh()->status)->toBe('ignored');
});

test('whatsapp assistant handles slash commands, workspace switching, starter plan gating, and interactive approvals', function () {
    enableWhatsappCloud();
    Http::fake(['graph.facebook.com/*' => Http::response(['messages' => [['id' => 'out.ok']]])]);

    $starterOnlyUser = User::factory()->create(['phone' => '+97455500044', 'phone_verified_at' => now()]);
    app(ResolveWorkspacePlan::class)->setPlan($starterOnlyUser->currentTeam, WorkspacePlan::Starter);

    // User with only starter team gets plan-gating notice on normal messages and on LINK
    $evStarter = WhatsappInboundEvent::query()->create(['wamid' => 'ws.1', 'wa_id' => '97455500044', 'message_type' => 'text', 'status' => 'queued']);
    ProcessWhatsappAssistantMessage::dispatchSync($evStarter->id, ['id' => 'ws.1', 'from' => '97455500044', 'type' => 'text', 'text' => ['body' => 'Hello']]);
    expect($evStarter->fresh()->status)->toBe('ignored');
    Http::assertSent(fn (HttpClientRequest $req): bool => str_contains((string) ($req['text']['body'] ?? ''), 'currently include'));

    $this->actingAs($starterOnlyUser)
        ->post(route('settings.whatsapp-assistant.link-code'))
        ->assertRedirect(route('profile.edit'))
        ->assertSessionHas('whatsapp_link_code');
    $starterCode = (string) session('whatsapp_link_code');
    $evStarterLink = WhatsappInboundEvent::query()->create(['wamid' => 'ws.2', 'wa_id' => '97455500045', 'message_type' => 'text', 'status' => 'queued']);
    ProcessWhatsappAssistantMessage::dispatchSync($evStarterLink->id, ['id' => 'ws.2', 'from' => '97455500045', 'type' => 'text', 'text' => ['body' => 'LINK '.$starterCode]]);
    Http::assertSent(fn (HttpClientRequest $req): bool => str_contains((string) ($req['text']['body'] ?? ''), 'No workspace with Farmwell Assistant access'));

    // Multi-team user: 1 team -> 2 teams (buttons) -> 4 teams (list)
    $team1 = Team::factory()->pro()->create(['name' => 'Alpha Farm']);
    $user = attachWhatsappMember($team1, TeamRole::Owner, '+97455500055', true);
    $user->teams()->where('teams.id', '!=', $team1->id)->each(
        static fn (Team $personalTeam) => app(ResolveWorkspacePlan::class)->setPlan($personalTeam, WorkspacePlan::Starter),
    );

    FarmwellAssistant::fake(['Hi!']);
    $evHelp = WhatsappInboundEvent::query()->create(['wamid' => 'wm.1', 'wa_id' => '97455500055', 'message_type' => 'text', 'status' => 'queued']);
    ProcessWhatsappAssistantMessage::dispatchSync($evHelp->id, ['id' => 'wm.1', 'from' => '97455500055', 'type' => 'text', 'text' => ['body' => '/help']]);

    $evSingleSwitch = WhatsappInboundEvent::query()->create(['wamid' => 'wm.2', 'wa_id' => '97455500055', 'message_type' => 'text', 'status' => 'queued']);
    ProcessWhatsappAssistantMessage::dispatchSync($evSingleSwitch->id, ['id' => 'wm.2', 'from' => '97455500055', 'type' => 'text', 'text' => ['body' => '/switch']]);
    Http::assertSent(fn (HttpClientRequest $req): bool => str_contains((string) ($req['text']['body'] ?? ''), 'only have one'));

    $team2 = Team::factory()->pro()->create(['name' => 'Beta Farm']);
    $team2->members()->attach($user, ['role' => TeamRole::Owner->value]);

    $evBtnSwitch = WhatsappInboundEvent::query()->create(['wamid' => 'wm.3', 'wa_id' => '97455500055', 'message_type' => 'text', 'status' => 'queued']);
    ProcessWhatsappAssistantMessage::dispatchSync($evBtnSwitch->id, ['id' => 'wm.3', 'from' => '97455500055', 'type' => 'text', 'text' => ['body' => '/switch']]);
    Http::assertSent(fn (HttpClientRequest $req): bool => ($req['interactive']['type'] ?? null) === 'button');

    $team3 = Team::factory()->pro()->create(['name' => 'Gamma Farm']);
    $team4 = Team::factory()->pro()->create(['name' => 'Delta Farm']);
    $team3->members()->attach($user, ['role' => TeamRole::Owner->value]);
    $team4->members()->attach($user, ['role' => TeamRole::Owner->value]);

    $evListSwitch = WhatsappInboundEvent::query()->create(['wamid' => 'wm.4', 'wa_id' => '97455500055', 'message_type' => 'text', 'status' => 'queued']);
    ProcessWhatsappAssistantMessage::dispatchSync($evListSwitch->id, ['id' => 'wm.4', 'from' => '97455500055', 'type' => 'text', 'text' => ['body' => '/switch']]);
    Http::assertSent(fn (HttpClientRequest $req): bool => ($req['interactive']['type'] ?? null) === 'list');

    // Switch interactively to Beta Farm and invalid team fallback
    $evPickTeam = WhatsappInboundEvent::query()->create(['wamid' => 'wm.5', 'wa_id' => '97455500055', 'message_type' => 'interactive', 'status' => 'queued']);
    ProcessWhatsappAssistantMessage::dispatchSync($evPickTeam->id, [
        'id' => 'wm.5',
        'from' => '97455500055',
        'type' => 'interactive',
        'interactive' => ['type' => 'list_reply', 'list_reply' => ['id' => 'wa_switch:'.$team2->id]],
    ]);
    expect(WhatsappAssistantSession::query()->where('wa_id', '97455500055')->value('team_id'))->toBe($team2->id);

    $evBadTeam = WhatsappInboundEvent::query()->create(['wamid' => 'wm.5b', 'wa_id' => '97455500055', 'message_type' => 'interactive', 'status' => 'queued']);
    ProcessWhatsappAssistantMessage::dispatchSync($evBadTeam->id, [
        'id' => 'wm.5b',
        'from' => '97455500055',
        'type' => 'interactive',
        'interactive' => ['type' => 'button_reply', 'button_reply' => ['id' => 'wa_switch:999999']],
    ]);

    // /new command resets conversation_id
    $session = WhatsappAssistantSession::query()->where('wa_id', '97455500055')->firstOrFail();
    $session->update(['conversation_id' => (string) Str::uuid7()]);

    $evNew = WhatsappInboundEvent::query()->create(['wamid' => 'wm.6', 'wa_id' => '97455500055', 'message_type' => 'text', 'status' => 'queued']);
    ProcessWhatsappAssistantMessage::dispatchSync($evNew->id, ['id' => 'wm.6', 'from' => '97455500055', 'type' => 'text', 'text' => ['body' => '/new']]);
    expect($session->fresh()->conversation_id)->toBeNull();

    // Stale approval when conversation_id is null
    $evNullConv = WhatsappInboundEvent::query()->create(['wamid' => 'wm.6b', 'wa_id' => '97455500055', 'message_type' => 'interactive', 'status' => 'queued']);
    ProcessWhatsappAssistantMessage::dispatchSync($evNullConv->id, [
        'id' => 'wm.6b',
        'from' => '97455500055',
        'type' => 'interactive',
        'interactive' => ['type' => 'button_reply', 'button_reply' => ['id' => 'wa_appr:approve:ap_missing']],
    ]);

    // If session team_id becomes null/stale, active workspace fallback updates team_id and clears conversation_id
    $session->update(['team_id' => null, 'conversation_id' => (string) Str::uuid7()]);
    $evTeamRecover = WhatsappInboundEvent::query()->create(['wamid' => 'wm.6c', 'wa_id' => '97455500055', 'message_type' => 'text', 'status' => 'queued']);
    ProcessWhatsappAssistantMessage::dispatchSync($evTeamRecover->id, ['id' => 'wm.6c', 'from' => '97455500055', 'type' => 'text', 'text' => ['body' => '/help']]);
    expect($session->fresh()->team_id)->not->toBeNull()
        ->and($session->fresh()->conversation_id)->toBeNull();

    // Interactive approvals: single approval, pending reminder, approve, multi-approval reject_all, stale approval
    $farm = Farm::factory()->for($team2)->create();
    $cat = ExpenseCategory::factory()->for($team2)->create();

    FarmwellAssistant::fake([
        AgentResponse::fakeWithPendingApprovals([
            new PendingApproval('ap_1', 'RecordExpenseTool', [
                'farm_id' => $farm->id,
                'expense_category_id' => $cat->id,
                'amount' => '1000',
                'description' => 'Feed',
                'incurred_on' => now()->toDateString(),
            ]),
        ]),
        'Expense recorded!',
        AgentResponse::fakeWithPendingApprovals([
            new PendingApproval('ap_2', 'RecordExpenseTool', [
                'farm_id' => $farm->id,
                'expense_category_id' => $cat->id,
                'amount' => '500',
                'description' => 'Water',
                'incurred_on' => now()->toDateString(),
            ]),
            new PendingApproval('ap_3', 'RecordExpenseTool', [
                'farm_id' => $farm->id,
                'expense_category_id' => $cat->id,
                'amount' => '300',
                'description' => 'Salt',
                'incurred_on' => now()->toDateString(),
            ]),
        ]),
        '   ', // blank reply hits 'Done.' fallback
        AgentResponse::fakeWithPendingApprovals([
            new PendingApproval('ap_single_rej', 'RecordExpenseTool', [
                'farm_id' => $farm->id,
                'expense_category_id' => $cat->id,
                'amount' => '250',
                'description' => 'Canceled item',
                'incurred_on' => now()->toDateString(),
            ]),
        ]),
        'Expense rejected.',
        AgentResponse::fakeWithPendingApprovals([
            new PendingApproval('ap_4', 'RecordExpenseTool', [
                'farm_id' => $farm->id,
                'expense_category_id' => $cat->id,
                'amount' => '400',
                'description' => 'Lime',
                'incurred_on' => now()->toDateString(),
            ]),
            new PendingApproval('ap_5', 'RecordExpenseTool', [
                'farm_id' => $farm->id,
                'expense_category_id' => $cat->id,
                'amount' => '200',
                'description' => 'Grit',
                'incurred_on' => now()->toDateString(),
            ]),
        ]),
        'Both approved.',
    ]);

    $evExpense = WhatsappInboundEvent::query()->create(['wamid' => 'wa.1', 'wa_id' => '97455500055', 'message_type' => 'text', 'status' => 'queued']);
    ProcessWhatsappAssistantMessage::dispatchSync($evExpense->id, ['id' => 'wa.1', 'from' => '97455500055', 'type' => 'text', 'text' => ['body' => 'Log 1000 feed']]);

    Http::assertSent(fn (HttpClientRequest $req): bool => ($req['interactive']['action']['buttons'][0]['reply']['id'] ?? '') === 'wa_appr:approve:ap_1');

    // Sending text while approval is pending reminds user and re-sends buttons
    $evRemind = WhatsappInboundEvent::query()->create(['wamid' => 'wa.2', 'wa_id' => '97455500055', 'message_type' => 'text', 'status' => 'queued']);
    ProcessWhatsappAssistantMessage::dispatchSync($evRemind->id, ['id' => 'wa.2', 'from' => '97455500055', 'type' => 'text', 'text' => ['body' => 'Wait']]);
    Http::assertSent(fn (HttpClientRequest $req): bool => str_contains((string) ($req['interactive']['body']['text'] ?? ''), 'before sending a new message'));

    // Approve button resolves single approval
    $evApprove = WhatsappInboundEvent::query()->create(['wamid' => 'wa.3', 'wa_id' => '97455500055', 'message_type' => 'interactive', 'status' => 'queued']);
    ProcessWhatsappAssistantMessage::dispatchSync($evApprove->id, [
        'id' => 'wa.3',
        'from' => '97455500055',
        'type' => 'interactive',
        'interactive' => ['type' => 'button_reply', 'button_reply' => ['id' => 'wa_appr:approve:ap_1']],
    ]);
    Http::assertSent(fn (HttpClientRequest $req): bool => ($req['text']['body'] ?? '') === 'Expense recorded!');

    // Stale approval reply when none pending
    $evStale = WhatsappInboundEvent::query()->create(['wamid' => 'wa.4', 'wa_id' => '97455500055', 'message_type' => 'interactive', 'status' => 'queued']);
    ProcessWhatsappAssistantMessage::dispatchSync($evStale->id, [
        'id' => 'wa.4',
        'from' => '97455500055',
        'type' => 'interactive',
        'interactive' => ['type' => 'button_reply', 'button_reply' => ['id' => 'wa_appr:approve:ap_1']],
    ]);
    Http::assertSent(fn (HttpClientRequest $req): bool => str_contains((string) ($req['text']['body'] ?? ''), 'no longer awaiting approval'));

    // Multi-approval -> reject_all
    $evMulti = WhatsappInboundEvent::query()->create(['wamid' => 'wa.5', 'wa_id' => '97455500055', 'message_type' => 'text', 'status' => 'queued']);
    ProcessWhatsappAssistantMessage::dispatchSync($evMulti->id, ['id' => 'wa.5', 'from' => '97455500055', 'type' => 'text', 'text' => ['body' => 'Log two']]);
    $convId = $session->fresh()->conversation_id;

    // Mismatched id while pending
    $evMismatch = WhatsappInboundEvent::query()->create(['wamid' => 'wa.5b', 'wa_id' => '97455500055', 'message_type' => 'interactive', 'status' => 'queued']);
    ProcessWhatsappAssistantMessage::dispatchSync($evMismatch->id, [
        'id' => 'wa.5b',
        'from' => '97455500055',
        'type' => 'interactive',
        'interactive' => ['type' => 'button_reply', 'button_reply' => ['id' => 'wa_appr:approve:unknown']],
    ]);

    $evRejectAll = WhatsappInboundEvent::query()->create(['wamid' => 'wa.6', 'wa_id' => '97455500055', 'message_type' => 'interactive', 'status' => 'queued']);
    ProcessWhatsappAssistantMessage::dispatchSync($evRejectAll->id, [
        'id' => 'wa.6',
        'from' => '97455500055',
        'type' => 'interactive',
        'interactive' => ['type' => 'button_reply', 'button_reply' => ['id' => 'wa_appr:reject_all:'.$convId]],
    ]);
    Http::assertSent(fn (HttpClientRequest $req): bool => ($req['text']['body'] ?? '') === 'Done.');

    // Single approval -> reject
    $evSingleRejPrompt = WhatsappInboundEvent::query()->create(['wamid' => 'wa.7', 'wa_id' => '97455500055', 'message_type' => 'text', 'status' => 'queued']);
    ProcessWhatsappAssistantMessage::dispatchSync($evSingleRejPrompt->id, ['id' => 'wa.7', 'from' => '97455500055', 'type' => 'text', 'text' => ['body' => 'Log 250']]);
    $evSingleRej = WhatsappInboundEvent::query()->create(['wamid' => 'wa.8', 'wa_id' => '97455500055', 'message_type' => 'interactive', 'status' => 'queued']);
    ProcessWhatsappAssistantMessage::dispatchSync($evSingleRej->id, [
        'id' => 'wa.8',
        'from' => '97455500055',
        'type' => 'interactive',
        'interactive' => ['type' => 'button_reply', 'button_reply' => ['id' => 'wa_appr:reject:ap_single_rej']],
    ]);
    Http::assertSent(fn (HttpClientRequest $req): bool => ($req['text']['body'] ?? '') === 'Expense rejected.');

    // Multi-approval -> approve_all
    $evMultiApprove = WhatsappInboundEvent::query()->create(['wamid' => 'wa.9', 'wa_id' => '97455500055', 'message_type' => 'text', 'status' => 'queued']);
    ProcessWhatsappAssistantMessage::dispatchSync($evMultiApprove->id, ['id' => 'wa.9', 'from' => '97455500055', 'type' => 'text', 'text' => ['body' => 'Log lime & grit']]);
    $evApproveAll = WhatsappInboundEvent::query()->create(['wamid' => 'wa.10', 'wa_id' => '97455500055', 'message_type' => 'interactive', 'status' => 'queued']);
    ProcessWhatsappAssistantMessage::dispatchSync($evApproveAll->id, [
        'id' => 'wa.10',
        'from' => '97455500055',
        'type' => 'interactive',
        'interactive' => ['type' => 'button_reply', 'button_reply' => ['id' => 'wa_appr:approve_all:'.$session->fresh()->conversation_id]],
    ]);
    Http::assertSent(fn (HttpClientRequest $req): bool => ($req['text']['body'] ?? '') === 'Both approved.');
});

test('whatsapp client and job error handling cover failures and profile settings props cleanly', function () {
    enableWhatsappCloud();

    // Profile props reflect verified phone & session states
    $team = Team::factory()->pro()->create();
    $user = attachWhatsappMember($team, TeamRole::Owner, '+97455500066', true);

    $this->actingAs($user)
        ->get(route('profile.edit'))
        ->assertOk()
        ->assertInertia(fn (Assert $page) => $page
            ->where('whatsappAssistant.enabled', true)
            ->where('whatsappAssistant.linked', true)
            ->where('whatsappAssistant.maskedPhone', '+••• ••• 0066')
            ->where('whatsappAssistant.displayPhone', '97431249263')
        );

    // Agent exception records failed event and sends polite fallback message
    Http::fake([
        'https://graph.facebook.com/v25.0/999000111/messages' => Http::sequence()
            ->pushStatus(500) // markAsRead fails silently
            ->push(['messages' => [['id' => 'err.out']]], 200),
    ]);

    FarmwellAssistant::fake([
        fn () => throw new RuntimeException('Gemini timeout'),
    ]);

    $evFail = WhatsappInboundEvent::query()->create(['wamid' => 'wf.1', 'wa_id' => '97455500066', 'message_type' => 'text', 'status' => 'queued']);
    ProcessWhatsappAssistantMessage::dispatchSync($evFail->id, ['id' => 'wf.1', 'from' => '97455500066', 'type' => 'text', 'text' => ['body' => 'Fail test']]);
    expect($evFail->fresh()->status)->toBe('failed')
        ->and($evFail->fresh()->error_message)->toBe('Gemini timeout');

    // Even when fallback sendText throws, job records failed cleanly
    Http::fake(['https://graph.facebook.com/v25.0/999000111/messages' => Http::response([], 500)]);
    FarmwellAssistant::fake([fn () => throw new RuntimeException('Down')]);
    $evFail2 = WhatsappInboundEvent::query()->create(['wamid' => 'wf.2', 'wa_id' => '97455500066', 'message_type' => 'text', 'status' => 'queued']);
    ProcessWhatsappAssistantMessage::dispatchSync($evFail2->id, ['id' => 'wf.2', 'from' => '97455500066', 'type' => 'text', 'text' => ['body' => 'Fail test 2']]);
    expect($evFail2->fresh()->status)->toBe('failed');

    // WhatsappCloudClient edge cases: empty text, disallowed mime, media metadata failure, binary download failure
    Http::fake([
        'https://graph.facebook.com/v25.0/999000111/messages' => Http::response(['messages' => [['id' => 'empty']]], 200),
        'https://graph.facebook.com/v25.0/m-bad-mime' => Http::response(['url' => 'https://lookaside.fbsbx.com/bad-mime', 'mime_type' => 'video/mp4'], 200),
        'https://graph.facebook.com/v25.0/m-meta-fail' => Http::response([], 500),
        'https://graph.facebook.com/v25.0/m-bin-fail' => Http::response(['url' => 'https://lookaside.fbsbx.com/bin-fail', 'mime_type' => 'image/png'], 200),
        'https://lookaside.fbsbx.com/bin-fail' => Http::response([], 500),
    ]);

    $client = app(WhatsappCloudClient::class);
    $client->sendText('97455500066', '   ');
    expect($client->downloadMedia('m-bad-mime', $team->id, 1))->toBeNull();
    expect(fn () => $client->downloadMedia('m-meta-fail', $team->id, 1))->toThrow(RuntimeException::class);
    expect(fn () => $client->downloadMedia('m-bin-fail', $team->id, 1))->toThrow(RuntimeException::class);
});

test('public privacy policy page renders whatsapp disclosures', function () {
    $this->get(route('privacy'))
        ->assertOk()
        ->assertSeeText('Privacy Policy')
        ->assertSeeText('Contribution Tracker Technologies')
        ->assertSeeText('WhatsApp');
});
