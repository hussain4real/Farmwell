<?php

use App\Ai\Agents\FarmwellAssistant;
use App\Ai\AttachConversationEvidence;
use App\Ai\Tools\RecordDailyLogTool;
use App\Ai\Tools\RecordExpenseTool;
use App\Ai\Tools\RecordFarmActivityTool;
use App\Enums\FarmType;
use App\Enums\TeamRole;
use App\Jobs\VerifyEvidenceMediaJob;
use App\Models\AuditEvent;
use App\Models\Expense;
use App\Models\ExpenseCategory;
use App\Models\Farm;
use App\Models\FarmActivity;
use App\Models\Membership;
use App\Models\ProductionLog;
use App\Models\Team;
use App\Models\User;
use Illuminate\Http\UploadedFile;
use Illuminate\JsonSchema\JsonSchemaTypeFactory;
use Illuminate\Support\Facades\Queue;
use Illuminate\Support\Facades\Storage;
use Illuminate\Support\Str;
use Laravel\Ai\Approvals\Approval;
use Laravel\Ai\Enums\MessageStatus;
use Laravel\Ai\Models\Conversation;
use Laravel\Ai\Models\ConversationMessage;
use Laravel\Ai\Tools\Request as ToolRequest;

function createEvidenceMember(Team $team, TeamRole $role = TeamRole::Owner): array
{
    $user = User::factory()->create();
    $team->members()->attach($user, ['role' => $role->value]);
    $user->switchTeam($team);

    $membership = Membership::query()
        ->where('team_id', $team->id)
        ->where('user_id', $user->id)
        ->firstOrFail();

    return [$user, $membership];
}

function createEvidenceConversation(Membership $membership, string $title = 'Evidence chat'): Conversation
{
    return Conversation::query()->create([
        'id' => (string) Str::uuid7(),
        'participant_type' => Conversation::participantType($membership),
        'participant_id' => Conversation::participantKey($membership),
        'title' => $title,
    ]);
}

function createEvidenceMessage(
    Conversation $conversation,
    Membership $membership,
    string $role,
    string $content = '',
    array $attachments = [],
    array $steps = [],
    MessageStatus $status = MessageStatus::Completed,
): ConversationMessage {
    return ConversationMessage::query()->create([
        'id' => (string) Str::uuid7(),
        'conversation_id' => $conversation->id,
        'participant_type' => Conversation::participantType($membership),
        'participant_id' => Conversation::participantKey($membership),
        'agent' => FarmwellAssistant::class,
        'role' => $role,
        'content' => $content,
        'attachments' => $attachments,
        'steps' => $steps,
        'usage' => [],
        'meta' => [],
        'status' => $status,
    ]);
}

function storePrivateTestImage(Team $team, Membership $membership, string $filename = 'pond-feeding.jpg'): string
{
    $path = "assistant-attachments/{$team->id}/{$membership->id}/".Str::uuid7().'.jpg';
    $bytes = UploadedFile::fake()->image($filename, 100, 100)->getContent();
    Storage::disk('farmwell_private')->put($path, $bytes);

    return $path;
}

function storePrivateTestPdf(Team $team, Membership $membership): string
{
    $path = "assistant-attachments/{$team->id}/{$membership->id}/".Str::uuid7().'.pdf';
    $bytes = "%PDF-1.4\n1 0 obj<<>>endobj\ntrailer<<>>\n%%EOF\n";
    Storage::disk('farmwell_private')->put($path, $bytes);

    return $path;
}

function invokeNeedsApproval(object $tool, ToolRequest $request): Approval
{
    $method = new ReflectionMethod($tool, 'needsApproval');

    return $method->invoke($tool, $request);
}

test('record farm activity tool attaches chat image, preserves original, sets investor visibility, and dispatches verification job', function () {
    Storage::fake('farmwell_private');
    Queue::fake([VerifyEvidenceMediaJob::class]);

    $team = Team::factory()->create();
    [$user, $membership] = createEvidenceMember($team);
    $farm = Farm::factory()->create(['team_id' => $team->id, 'farm_type' => FarmType::Aquaculture]);
    $conversation = createEvidenceConversation($membership);
    $imagePath = storePrivateTestImage($team, $membership);

    createEvidenceMessage($conversation, $membership, 'user', 'Fed pond 1', [[
        'type' => 'stored-image',
        'path' => $imagePath,
        'disk' => 'farmwell_private',
        'name' => 'Pond Feeding Photo.jpg',
    ]]);
    createEvidenceMessage($conversation, $membership, 'assistant', '', [], [], MessageStatus::Paused);

    $tool = new RecordFarmActivityTool($team, $user, $conversation->id);
    $schema = $tool->schema(new JsonSchemaTypeFactory);
    expect($schema)->toHaveKeys(['attach_evidence', 'evidence_caption', 'evidence_visibility']);

    $approval = invokeNeedsApproval($tool, new ToolRequest([
        'activity_type' => 'Feeding',
        'activity_date' => '2026-12-19',
        'attach_evidence' => true,
    ]));
    expect($approval->reason)->toContain('with chat evidence');

    $plainApproval = invokeNeedsApproval($tool, new ToolRequest([
        'activity_type' => 'Feeding',
        'activity_date' => '2026-12-19',
    ]));
    expect($plainApproval->reason)->not->toContain('with chat evidence');

    $result = json_decode((string) $tool->handle(new ToolRequest([
        'farm_id' => $farm->id,
        'activity_date' => '2026-12-19',
        'activity_type' => 'Feeding',
        'description' => 'Fed Pond 1 with 2 bags of floating feed.',
        'attach_evidence' => true,
        'evidence_caption' => 'Morning feed check',
        'evidence_visibility' => 'investor_visible',
    ])), true);

    expect($result['recorded'])->toBeTrue()
        ->and($result['evidence_attached_count'])->toBe(1);

    $activity = FarmActivity::query()->findOrFail($result['farm_activity_id']);
    $media = $activity->getMedia(FarmActivity::EvidenceCollection);

    expect($media)->toHaveCount(1)
        ->and($media->first()->disk)->toBe('farmwell_private')
        ->and($media->first()->file_name)->toBe('Pond-Feeding-Photo.jpg')
        ->and($media->first()->getCustomProperty('caption'))->toBe('Morning feed check')
        ->and($media->first()->getCustomProperty('visibility'))->toBe('investor_visible')
        ->and($media->first()->getCustomProperty('captured_on'))->toBe('2026-12-19')
        ->and($media->first()->getCustomProperty('uploaded_by_id'))->toBe($user->id);

    Storage::disk('farmwell_private')->assertExists($imagePath);

    Queue::assertPushed(VerifyEvidenceMediaJob::class, fn (VerifyEvidenceMediaJob $job): bool => $job->mediaId === $media->first()->id);

    $audit = AuditEvent::query()
        ->where('team_id', $team->id)
        ->where('action', 'assistant.farm_activity_recorded')
        ->first();
    expect($audit?->metadata['evidence_attached_count'])->toBe(1);
});

test('record farm activity tool attaches immediate user photo by default as private and skips when attach_evidence is false', function () {
    Storage::fake('farmwell_private');
    Queue::fake([VerifyEvidenceMediaJob::class]);

    $team = Team::factory()->create();
    [$user, $membership] = createEvidenceMember($team);
    $farm = Farm::factory()->create(['team_id' => $team->id, 'farm_type' => FarmType::Aquaculture]);
    $conversation = createEvidenceConversation($membership);
    $imagePath = storePrivateTestImage($team, $membership);

    createEvidenceMessage($conversation, $membership, 'user', 'Fed pond 1', [[
        'type' => 'stored-image',
        'path' => $imagePath,
        'disk' => 'farmwell_private',
        'name' => 'feed.jpg',
    ]]);
    createEvidenceMessage($conversation, $membership, 'assistant', '', [], [], MessageStatus::Paused);

    $tool = new RecordFarmActivityTool($team, $user, $conversation->id);

    $omittedResult = json_decode((string) $tool->handle(new ToolRequest([
        'farm_id' => $farm->id,
        'activity_date' => '2026-12-19',
        'activity_type' => 'Feeding',
        'description' => 'Default attach.',
    ])), true);

    $activity = FarmActivity::query()->findOrFail($omittedResult['farm_activity_id']);
    expect($omittedResult['evidence_attached_count'])->toBe(1)
        ->and($activity->getFirstMedia(FarmActivity::EvidenceCollection)?->getCustomProperty('visibility'))->toBe('private');

    $disabledResult = json_decode((string) $tool->handle(new ToolRequest([
        'farm_id' => $farm->id,
        'activity_date' => '2026-12-19',
        'activity_type' => 'Scouting',
        'description' => 'No attach.',
        'attach_evidence' => false,
    ])), true);

    expect($disabledResult['evidence_attached_count'])->toBe(0);
    expect(FarmActivity::query()->findOrFail($disabledResult['farm_activity_id'])->getMedia(FarmActivity::EvidenceCollection))->toHaveCount(0);
});

test('multi-turn clarification attaches earlier photo only when explicitly requested and stops at completed evidence tools', function () {
    Storage::fake('farmwell_private');
    Queue::fake([VerifyEvidenceMediaJob::class]);

    $team = Team::factory()->create();
    [$user, $membership] = createEvidenceMember($team);
    $farm = Farm::factory()->create(['team_id' => $team->id, 'farm_type' => FarmType::Aquaculture]);

    // Clarification flow (assistant turn with no completed write tool)
    $clarificationChat = createEvidenceConversation($membership, 'Clarification chat');
    $imagePath = storePrivateTestImage($team, $membership);

    createEvidenceMessage($clarificationChat, $membership, 'user', 'Here is a pond photo', [[
        'type' => 'stored-image',
        'path' => $imagePath,
        'disk' => 'farmwell_private',
        'name' => 'clarify.jpg',
    ]]);
    createEvidenceMessage($clarificationChat, $membership, 'assistant', 'Which farm is this for?');
    createEvidenceMessage($clarificationChat, $membership, 'user', $farm->name);
    createEvidenceMessage($clarificationChat, $membership, 'assistant', '', [], [], MessageStatus::Paused);

    $tool = new RecordFarmActivityTool($team, $user, $clarificationChat->id);

    $implicitResult = json_decode((string) $tool->handle(new ToolRequest([
        'farm_id' => $farm->id,
        'activity_date' => '2026-12-19',
        'activity_type' => 'Feeding',
        'description' => 'Implicit should not cross assistant turn.',
    ])), true);
    expect($implicitResult['evidence_attached_count'])->toBe(0);

    $explicitResult = json_decode((string) $tool->handle(new ToolRequest([
        'farm_id' => $farm->id,
        'activity_date' => '2026-12-19',
        'activity_type' => 'Feeding',
        'description' => 'Explicit should walk back past clarification.',
        'attach_evidence' => true,
    ])), true);
    expect($explicitResult['evidence_attached_count'])->toBe(1);

    // Completed evidence tool boundary (must never re-attach stale photo from prior saved record)
    $longSession = createEvidenceConversation($membership, 'Long WhatsApp session');
    $oldImagePath = storePrivateTestImage($team, $membership, 'old.jpg');

    createEvidenceMessage($longSession, $membership, 'user', 'Yesterday photo', [[
        'type' => 'stored-image',
        'path' => $oldImagePath,
        'disk' => 'farmwell_private',
        'name' => 'old.jpg',
    ]]);
    createEvidenceMessage($longSession, $membership, 'assistant', 'Saved!', [], [[
        'tool_calls' => [[
            'id' => 'tc_1',
            'name' => 'RecordFarmActivityTool',
            'arguments' => [],
            'result' => '{"recorded":true}',
            'denied' => false,
            'failed' => false,
        ]],
    ]]);
    createEvidenceMessage($longSession, $membership, 'user', 'Today text only update');
    createEvidenceMessage($longSession, $membership, 'assistant', '', [], [], MessageStatus::Paused);

    $staleTool = new RecordFarmActivityTool($team, $user, $longSession->id);
    $staleResult = json_decode((string) $staleTool->handle(new ToolRequest([
        'farm_id' => $farm->id,
        'activity_date' => '2026-12-19',
        'activity_type' => 'Water Check',
        'description' => 'Text only today.',
        'attach_evidence' => true,
    ])), true);
    expect($staleResult['evidence_attached_count'])->toBe(0);
});

test('record expense tool attaches image and pdf receipts, verifies only images, and records receipt audit event', function () {
    Storage::fake('farmwell_private');
    Queue::fake([VerifyEvidenceMediaJob::class]);

    $team = Team::factory()->create();
    [$user, $membership] = createEvidenceMember($team);
    $farm = Farm::factory()->create(['team_id' => $team->id]);
    $category = ExpenseCategory::factory()->create(['team_id' => $team->id]);
    $conversation = createEvidenceConversation($membership);

    $imagePath = storePrivateTestImage($team, $membership, 'receipt.jpg');
    $pdfPath = storePrivateTestPdf($team, $membership);

    createEvidenceMessage($conversation, $membership, 'user', 'Expense receipts', [
        [
            'type' => 'stored-image',
            'path' => $imagePath,
            'disk' => 'farmwell_private',
            'name' => 'receipt.jpg',
        ],
        [
            'type' => 'stored-document',
            'path' => $pdfPath,
            'disk' => 'farmwell_private',
            'name' => 'invoice.pdf',
        ],
    ]);
    createEvidenceMessage($conversation, $membership, 'assistant', '', [], [], MessageStatus::Paused);

    $tool = new RecordExpenseTool($team, $user, $conversation->id);
    $schema = $tool->schema(new JsonSchemaTypeFactory);
    expect($schema)->toHaveKeys(['attach_evidence', 'receipt_caption']);

    $approval = invokeNeedsApproval($tool, new ToolRequest([
        'amount' => '25000.00',
        'incurred_on' => '2026-12-19',
        'description' => 'Fish feed purchase',
        'attach_evidence' => true,
    ]));
    expect($approval->reason)->toContain('(with chat receipt)');

    $result = json_decode((string) $tool->handle(new ToolRequest([
        'farm_id' => $farm->id,
        'expense_category_id' => $category->id,
        'amount' => '25000.00',
        'incurred_on' => '2026-12-19',
        'description' => 'Fish feed purchase',
        'attach_evidence' => true,
        'receipt_caption' => 'Vendor receipt',
    ])), true);

    expect($result['recorded'])->toBeTrue()
        ->and($result['evidence_attached_count'])->toBe(2);

    $expense = Expense::query()->findOrFail($result['expense_id']);
    $media = $expense->getMedia(Expense::ReceiptsCollection);

    expect($media)->toHaveCount(2)
        ->and($media->pluck('file_name')->all())->toBe(['receipt.jpg', 'invoice.pdf']);

    $imageMedia = $media->firstWhere('file_name', 'receipt.jpg');
    expect($imageMedia?->getCustomProperty('caption'))->toBe('Vendor receipt');

    Queue::assertPushedTimes(VerifyEvidenceMediaJob::class, 1);
    Queue::assertPushed(VerifyEvidenceMediaJob::class, fn (VerifyEvidenceMediaJob $job): bool => $job->mediaId === $imageMedia?->id);

    $receiptAudit = AuditEvent::query()
        ->where('team_id', $team->id)
        ->where('action', 'expense_receipt.attached')
        ->where('subject_id', $expense->id)
        ->first();
    expect($receiptAudit?->new_values['receipt_count'])->toBe(2);
});

test('record daily log tool attaches chat photo with captured_on and dispatches verification job', function () {
    Storage::fake('farmwell_private');
    Queue::fake([VerifyEvidenceMediaJob::class]);

    $team = Team::factory()->create();
    [$user, $membership] = createEvidenceMember($team);
    $farm = Farm::factory()->create(['team_id' => $team->id, 'farm_type' => FarmType::Aquaculture]);
    $conversation = createEvidenceConversation($membership);
    $imagePath = storePrivateTestImage($team, $membership, 'water-meter.jpg');

    createEvidenceMessage($conversation, $membership, 'user', 'Water check log', [[
        'type' => 'stored-image',
        'path' => $imagePath,
        'disk' => 'farmwell_private',
        'name' => 'water-meter.jpg',
    ]]);
    createEvidenceMessage($conversation, $membership, 'assistant', '', [], [], MessageStatus::Paused);

    $tool = new RecordDailyLogTool($team, $user, $conversation->id);
    $schema = $tool->schema(new JsonSchemaTypeFactory);
    expect($schema)->toHaveKeys(['attach_evidence', 'evidence_caption']);

    $approval = invokeNeedsApproval($tool, new ToolRequest([
        'farm_id' => $farm->id,
        'log_date' => '2026-12-19',
        'attach_evidence' => true,
    ]));
    expect($approval->reason)->toContain('with chat evidence');

    $result = json_decode((string) $tool->handle(new ToolRequest([
        'farm_id' => $farm->id,
        'log_date' => '2026-12-19',
        'feed_used_kg' => 12.5,
        'attach_evidence' => true,
        'evidence_caption' => 'pH meter reading',
    ])), true);

    expect($result['recorded'])->toBeTrue()
        ->and($result['evidence_attached_count'])->toBe(1);

    $log = ProductionLog::query()->findOrFail($result['production_log_id']);
    $media = $log->getMedia(ProductionLog::EvidenceCollection);

    expect($media)->toHaveCount(1)
        ->and($media->first()->getCustomProperty('caption'))->toBe('pH meter reading')
        ->and($media->first()->getCustomProperty('captured_on'))->toBe('2026-12-19');

    Queue::assertPushed(VerifyEvidenceMediaJob::class, fn (VerifyEvidenceMediaJob $job): bool => $job->mediaId === $media->first()->id);
});

test('attach conversation evidence enforces tenant isolation, validates entries, ignores unsupported files, and caps at five', function () {
    Storage::fake('farmwell_private');
    Queue::fake([VerifyEvidenceMediaJob::class]);

    $team = Team::factory()->create();
    [$user, $membership] = createEvidenceMember($team);
    $otherTeam = Team::factory()->create();
    [$otherUser, $otherMembership] = createEvidenceMember($otherTeam);
    $outsider = User::factory()->create();

    $farm = Farm::factory()->create(['team_id' => $team->id]);
    $activity = FarmActivity::factory()->create(['team_id' => $team->id, 'farm_id' => $farm->id]);
    $service = app(AttachConversationEvidence::class);

    // Null/empty conversationId
    expect($service->handle($team, $user, null, $activity, FarmActivity::EvidenceCollection, true))->toBe(0)
        ->and($service->handle($team, $user, '   ', $activity, FarmActivity::EvidenceCollection, true))->toBe(0);

    // Non-member
    $otherConversation = createEvidenceConversation($otherMembership);
    expect($service->handle($team, $outsider, $otherConversation->id, $activity, FarmActivity::EvidenceCollection, true))->toBe(0);

    // Conversation owned by a different participant
    expect($service->handle($team, $user, $otherConversation->id, $activity, FarmActivity::EvidenceCollection, true))->toBe(0);

    // Text-only conversation (no candidate attachments)
    $emptyChat = createEvidenceConversation($membership, 'Empty');
    createEvidenceMessage($emptyChat, $membership, 'user', 'Hello');
    expect($service->handle($team, $user, $emptyChat->id, $activity, FarmActivity::EvidenceCollection, true))->toBe(0);

    // Mixed invalid + valid entries + 6 valid images to verify max 5 cap
    $validPaths = [];
    for ($i = 0; $i < 6; $i++) {
        $validPaths[] = storePrivateTestImage($team, $membership, "photo-{$i}.jpg");
    }
    $crossTeamPath = storePrivateTestImage($otherTeam, $otherMembership, 'other.jpg');
    $txtPath = "assistant-attachments/{$team->id}/{$membership->id}/notes.txt";
    Storage::disk('farmwell_private')->put($txtPath, 'hello');

    $mixedChat = createEvidenceConversation($membership, 'Mixed');
    createEvidenceMessage($mixedChat, $membership, 'user', 'Batch', [
        'not-an-array',
        ['type' => 'stored-audio', 'path' => $validPaths[0], 'disk' => 'farmwell_private', 'name' => 'voice.ogg'],
        ['type' => 'stored-image', 'path' => $validPaths[0], 'disk' => 'public', 'name' => 'wrong-disk.jpg'],
        ['type' => 'stored-image', 'path' => "assistant-attachments/{$team->id}/{$membership->id}/../evil.jpg", 'disk' => 'farmwell_private', 'name' => 'evil.jpg'],
        ['type' => 'stored-image', 'path' => $crossTeamPath, 'disk' => 'farmwell_private', 'name' => 'other.jpg'],
        ['type' => 'stored-document', 'path' => $txtPath, 'disk' => 'farmwell_private', 'name' => 'notes.txt'],
        ['type' => 'stored-image', 'path' => "assistant-attachments/{$team->id}/{$membership->id}/missing.jpg", 'disk' => 'farmwell_private', 'name' => 'missing.jpg'],
        ['type' => 'stored-image', 'path' => $validPaths[0], 'disk' => 'farmwell_private', 'name' => '!!!.jpg'],
        ['type' => 'stored-image', 'path' => $validPaths[0], 'disk' => 'farmwell_private', 'name' => 'duplicate.jpg'],
        ['type' => 'stored-image', 'path' => $validPaths[1], 'disk' => 'farmwell_private'],
        ['type' => 'stored-image', 'path' => $validPaths[2], 'disk' => 'farmwell_private', 'name' => 'photo-2.jpg'],
        ['type' => 'stored-image', 'path' => $validPaths[3], 'disk' => 'farmwell_private', 'name' => 'photo-3.jpg'],
        ['type' => 'stored-image', 'path' => $validPaths[4], 'disk' => 'farmwell_private', 'name' => 'photo-4.jpg'],
        ['type' => 'stored-image', 'path' => $validPaths[5], 'disk' => 'farmwell_private', 'name' => 'photo-5.jpg'],
    ]);

    $attached = $service->handle($team, $user, $mixedChat->id, $activity, FarmActivity::EvidenceCollection, true);

    expect($attached)->toBe(5)
        ->and($activity->getMedia(FarmActivity::EvidenceCollection))->toHaveCount(5);

    $fallbackStem = pathinfo($validPaths[0], PATHINFO_FILENAME).'.jpg';
    expect($activity->getMedia(FarmActivity::EvidenceCollection)->pluck('file_name')->first())->toBe($fallbackStem);
});

test('farmwell assistant wires current conversation id into evidence-capable write tools on whatsapp and web', function () {
    $team = Team::factory()->create();
    [$user, $membership] = createEvidenceMember($team);
    $conversation = createEvidenceConversation($membership);

    $assistant = (new FarmwellAssistant($team, $user, channel: 'whatsapp', whatsappRecipientWaId: '2348012345678'))
        ->continue($conversation->id, as: $membership);

    $tools = collect($assistant->tools());

    foreach ([RecordExpenseTool::class, RecordDailyLogTool::class, RecordFarmActivityTool::class] as $toolClass) {
        $tool = $tools->first(fn (object $item): bool => $item instanceof $toolClass);
        expect($tool)->not->toBeNull();

        $property = new ReflectionProperty($tool, 'conversationId');
        expect($property->getValue($tool))->toBe($conversation->id);
    }

    expect($assistant->instructions())
        ->toContain('attach_evidence: true')
        ->toContain('RecordFarmActivityTool')
        ->toContain('RecordExpenseTool')
        ->toContain('RecordDailyLogTool');
});
