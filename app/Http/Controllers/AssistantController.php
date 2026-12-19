<?php

namespace App\Http\Controllers;

use App\Actions\Teams\ResolveWorkspacePlan;
use App\Ai\Agents\FarmwellAssistant;
use App\Ai\Agents\SuggestAssistantFollowUps;
use App\Ai\Classifiers\RouteAssistantTurn;
use App\Ai\PresentPendingApprovals;
use App\Ai\QueryAuthorizedWorkspaces;
use App\Ai\ResolveAssistantWorkspace;
use App\Enums\TeamRole;
use App\Http\Requests\Assistant\ResolveAssistantApprovalsRequest;
use App\Http\Requests\Assistant\SendAssistantMessageRequest;
use App\Models\Membership;
use App\Models\Team;
use App\Models\User;
use Carbon\CarbonInterface;
use Illuminate\Http\JsonResponse;
use Illuminate\Http\Request;
use Illuminate\Http\Response;
use Illuminate\Http\UploadedFile;
use Illuminate\Support\Facades\Gate;
use Illuminate\Support\Facades\Storage;
use Illuminate\Support\Str;
use Inertia\Inertia;
use Inertia\Response as InertiaResponse;
use Laravel\Ai\Approvals\Decision;
use Laravel\Ai\Approvals\Decisions;
use Laravel\Ai\Approvals\PendingApproval;
use Laravel\Ai\Exceptions\ApprovalMismatchException;
use Laravel\Ai\Files\Document;
use Laravel\Ai\Files\Image;
use Laravel\Ai\Models\Conversation;
use Laravel\Ai\Models\ConversationMessage;
use Laravel\Ai\Responses\StreamableAgentResponse;
use Laravel\Ai\Storage\DatabaseConversationStore;
use Laravel\Ai\Streaming\Events\TextDelta;
use Laravel\Ai\Streaming\Events\ToolApprovalRequest;
use Laravel\Ai\Streaming\Events\ToolCall;
use Laravel\Ai\Streaming\Events\ToolResult;
use Symfony\Component\HttpFoundation\StreamedResponse;
use Throwable;

class AssistantController extends Controller
{
    private const ATTACHMENT_DISK = 'farmwell_private';

    public function __construct(private PresentPendingApprovals $presentApprovals) {}

    public function index(
        Request $request,
        Team $currentTeam,
        ResolveWorkspacePlan $plans,
        DatabaseConversationStore $store,
        ResolveAssistantWorkspace $workspaceResolver,
    ): InertiaResponse|JsonResponse {
        $membership = $this->membershipFor($request, $currentTeam, $plans);
        $user = $request->user();
        assert($user instanceof User);

        $requestedConversation = $request->query('conversation_id');
        $requestedConversationId = is_string($requestedConversation) && $requestedConversation !== ''
            ? $requestedConversation
            : null;

        if (! $request->expectsJson() || $request->header('X-Inertia') !== null) {
            return Inertia::render('assistant/Index', [
                'initialConversationId' => $requestedConversationId,
            ]);
        }

        $conversations = Conversation::query()
            ->where('participant_type', $membership->getMorphClass())
            ->where('participant_id', $membership->getKey())
            ->latest('updated_at')
            ->limit(15)
            ->get(['id', 'title', 'updated_at']);

        $activeId = $requestedConversationId ?? $conversations->first()?->id;

        $messages = [];
        $pendingApprovals = [];
        $followUpSuggestions = [];

        if (is_string($activeId) && $activeId !== '') {
            $this->verifyOwnership($store, $activeId, $membership);

            $records = ConversationMessage::query()
                ->where('conversation_id', $activeId)
                ->orderBy('id')
                ->get(['id', 'role', 'content', 'attachments', 'steps', 'meta', 'created_at']);

            $messages = $records
                ->map(function (ConversationMessage $message) use ($currentTeam): array {
                    $inputForm = null;
                    $visibleToolCalls = [];

                    foreach ($message->tool_calls as $call) {
                        $name = $call['name'] ?? '';
                        $result = $this->toolPayload($call['result'] ?? null);

                        if ($name === 'AskUserInputTool') {
                            if (
                                ($result['ui_type'] ?? null) === 'input_form'
                                && is_array($result['fields'] ?? null)
                                && $result['fields'] !== []
                            ) {
                                $inputForm = $result;
                            }

                            continue;
                        }

                        $visibleToolCalls[] = [
                            'id' => $call['id'] ?? '',
                            'name' => $name,
                            'successful' => empty($call['failed']) && empty($call['denied']) && ! isset($result['error']),
                            'denied' => ! empty($call['denied']),
                            'answered' => PendingApproval::isAnswered($call),
                        ];
                    }

                    $rawMeta = $message->getAttribute('meta');

                    return [
                        'id' => $message->id,
                        'role' => $message->role,
                        'content' => $message->content ?? '',
                        'attachments' => $this->presentAttachments($currentTeam, $message),
                        'tool_calls' => $visibleToolCalls,
                        'input_form' => $inputForm,
                        'reaction' => $message->role === 'user' && is_array($rawMeta) && is_string($rawMeta['reaction'] ?? null) && $rawMeta['reaction'] !== ''
                            ? $rawMeta['reaction']
                            : null,
                    ];
                })
                ->all();

            $pendingApprovals = $this->presentApprovals->handle($currentTeam, $user, $store->pendingApprovalsFor($activeId));

            $latestRecord = $records->last();
            $latestPresented = $messages !== [] ? $messages[array_key_last($messages)] : null;

            $latestMeta = $latestRecord?->getAttribute('meta');

            if (
                $pendingApprovals === []
                && $latestRecord instanceof ConversationMessage
                && $latestRecord->role === 'assistant'
                && ($latestPresented['input_form'] ?? null) === null
                && is_array($latestMeta)
                && is_array($latestMeta['suggestions'] ?? null)
            ) {
                $followUpSuggestions = $this->normalizeSuggestions($latestMeta['suggestions']);
            }
        }

        return response()->json([
            'conversations' => $conversations->map(static function (Conversation $conversation): array {
                $updatedAt = $conversation->getAttribute('updated_at');

                return [
                    'id' => $conversation->getAttribute('id'),
                    'title' => $conversation->getAttribute('title'),
                    'updated_at' => $updatedAt instanceof CarbonInterface ? $updatedAt->toIso8601String() : null,
                ];
            })->all(),
            'activeConversationId' => $activeId,
            'messages' => $messages,
            'pendingApprovals' => $pendingApprovals,
            'followUpSuggestions' => $followUpSuggestions,
            'starterPrompts' => $this->starterPromptsFor($currentTeam, $user),
            'availableWorkspaces' => $workspaceResolver->availableWorkspacesFor($user, $plans),
        ]);
    }

    public function send(
        SendAssistantMessageRequest $request,
        Team $currentTeam,
        ResolveWorkspacePlan $plans,
        DatabaseConversationStore $store,
        ResolveAssistantWorkspace $workspaceResolver,
        QueryAuthorizedWorkspaces $allWorkspacesQuery,
    ): StreamedResponse|JsonResponse {
        $membership = $this->membershipFor($request, $currentTeam, $plans);
        $user = $request->user();
        assert($user instanceof User);

        $conversationId = $request->validated('conversation_id');
        if (is_string($conversationId) && $conversationId !== '') {
            $this->verifyOwnership($store, $conversationId, $membership);

            $pending = $store->pendingApprovalsFor($conversationId);
            if ($pending !== []) {
                return response()->json([
                    'message' => __('Please approve or decline the pending action before sending a new message.'),
                    'pendingApprovals' => $this->presentApprovals->handle($currentTeam, $user, $pending),
                ], 409);
            }
        } else {
            $conversationId = null;
        }

        $messageText = trim((string) $request->validated('message'));
        $targetTeam = $currentTeam;
        $targetMembership = $membership;
        $resolvedFromTeam = null;

        if (! $request->boolean('workspace_locked') && $messageText !== '') {
            $resolution = $workspaceResolver->resolveForMessage($user, $currentTeam, $messageText, $plans);

            if ($resolution->status === 'all_workspaces') {
                $summary = $allWorkspacesQuery->handle($user, $plans, $resolution->scope ?? 'overview');

                return response()->json([
                    'type' => 'workspace_notice',
                    'status' => 'all_workspaces',
                    'reference' => 'all workspaces',
                    'message' => $allWorkspacesQuery->formatForWeb($summary),
                    'active_workspace' => [
                        'id' => $currentTeam->id,
                        'name' => $currentTeam->name,
                        'slug' => $currentTeam->slug,
                    ],
                    'available_workspaces' => $workspaceResolver->availableWorkspacesFor($user, $plans),
                    'summary' => $summary,
                ]);
            }

            if ($resolution->status === 'ambiguous') {
                $reference = $resolution->reference ?? $messageText;

                return response()->json([
                    'type' => 'workspace_clarification',
                    'reference' => $reference,
                    'message' => __('Multiple workspaces match ":reference". Choose which workspace you want to check:', ['reference' => $reference]),
                    'original_prompt' => $messageText,
                    'candidates' => array_map(fn (Team $candidate): array => [
                        'id' => $candidate->id,
                        'name' => $candidate->name,
                        'slug' => $candidate->slug,
                        'role' => $user->teamRole($candidate)?->value,
                        'farms' => $workspaceResolver->authorizedFarmsForTeam($user, $candidate)->pluck('name')->values()->all(),
                    ], $resolution->candidates),
                ]);
            }

            if ($resolution->status === 'plan_restricted' && $resolution->team instanceof Team) {
                return response()->json([
                    'type' => 'workspace_notice',
                    'status' => 'plan_restricted',
                    'reference' => $resolution->team->name,
                    'message' => __(':workspace does not currently include Farmwell Assistant access.', ['workspace' => $resolution->team->name]),
                    'active_workspace' => [
                        'id' => $currentTeam->id,
                        'name' => $currentTeam->name,
                        'slug' => $currentTeam->slug,
                    ],
                    'available_workspaces' => $workspaceResolver->availableWorkspacesFor($user, $plans),
                ]);
            }

            if ($resolution->status === 'unmatched' && is_string($resolution->reference)) {
                return response()->json([
                    'type' => 'workspace_notice',
                    'status' => 'unmatched',
                    'reference' => $resolution->reference,
                    'message' => __('I could not find an accessible farm or workspace matching ":reference".', ['reference' => $resolution->reference]),
                    'active_workspace' => [
                        'id' => $currentTeam->id,
                        'name' => $currentTeam->name,
                        'slug' => $currentTeam->slug,
                    ],
                    'available_workspaces' => $workspaceResolver->availableWorkspacesFor($user, $plans),
                ]);
            }

            if ($resolution->status === 'resolved' && $resolution->team instanceof Team) {
                $targetTeam = $resolution->team;
                $targetMembership = $targetTeam->memberships()->where('user_id', $user->id)->firstOrFail();
                $user->activatePermissionsTeam($targetTeam);
                $conversationId = null;
                $resolvedFromTeam = $currentTeam;
            }
        }

        $attachments = $this->storeUploadedAttachments($request, $targetTeam, $targetMembership);

        if ($messageText === '' && $attachments !== []) {
            $messageText = 'Please review the attached file(s).';
        }

        $routing = app(RouteAssistantTurn::class)->handle(
            team: $targetTeam,
            user: $user,
            message: $messageText,
            channel: 'web',
            hasAttachments: $attachments !== [],
        );

        $assistant = (new FarmwellAssistant($targetTeam, $user, routing: $routing))
            ->continueOrStart($conversationId, as: $targetMembership);

        $stream = $assistant->stream(
            $messageText,
            attachments: $attachments,
            model: $routing->model ?? $this->assistantModel(),
        );

        return $this->streamAgent($stream, $targetTeam, $user, $routing->reaction, $resolvedFromTeam);
    }

    public function attachment(
        Request $request,
        Team $currentTeam,
        string $message,
        int $index,
        ResolveWorkspacePlan $plans,
        DatabaseConversationStore $store,
    ): StreamedResponse {
        $membership = $this->membershipFor($request, $currentTeam, $plans);

        /** @var ConversationMessage $record */
        $record = ConversationMessage::query()->findOrFail($message);
        $this->verifyOwnership($store, (string) $record->getAttribute('conversation_id'), $membership);

        $attachments = $record->attachments;
        abort_unless(is_array($attachments) && isset($attachments[$index]) && is_array($attachments[$index]), 404);

        $entry = $attachments[$index];
        $path = $entry['path'] ?? null;
        $disk = $entry['disk'] ?? self::ATTACHMENT_DISK;
        $prefix = "assistant-attachments/{$currentTeam->id}/";

        abort_unless(
            is_string($path)
            && $disk === self::ATTACHMENT_DISK
            && str_starts_with($path, $prefix)
            && Storage::disk($disk)->exists($path),
            404,
        );

        $filename = is_string($entry['name'] ?? null) && $entry['name'] !== '' ? $entry['name'] : basename($path);

        return Storage::disk($disk)->response($path, $filename, [
            'X-Content-Type-Options' => 'nosniff',
        ]);
    }

    public function suggestions(
        Request $request,
        Team $currentTeam,
        string $conversation,
        ResolveWorkspacePlan $plans,
        DatabaseConversationStore $store,
    ): JsonResponse {
        $membership = $this->membershipFor($request, $currentTeam, $plans);
        $this->verifyOwnership($store, $conversation, $membership);

        $user = $request->user();
        assert($user instanceof User);

        if ($store->pendingApprovalsFor($conversation) !== []) {
            return response()->json(['suggestions' => []]);
        }

        $recent = ConversationMessage::query()
            ->where('conversation_id', $conversation)
            ->orderByDesc('id')
            ->limit(6)
            ->get(['id', 'role', 'content', 'steps', 'meta'])
            ->reverse()
            ->values();

        $latest = $recent->last();

        if (
            ! $latest instanceof ConversationMessage
            || $latest->role !== 'assistant'
            || trim((string) $latest->content) === ''
            || $this->hasActiveInputForm($latest)
        ) {
            return response()->json(['suggestions' => []]);
        }

        $rawMeta = $latest->getAttribute('meta');
        $meta = is_array($rawMeta) ? $rawMeta : [];

        if (is_array($meta['suggestions'] ?? null)) {
            return response()->json([
                'suggestions' => $this->normalizeSuggestions($meta['suggestions']),
            ]);
        }

        $transcript = $recent
            ->map(static function (ConversationMessage $item): string {
                $role = $item->role === 'user' ? 'User' : 'Assistant';
                $content = Str::limit(trim((string) $item->content), 600);

                return "{$role}: {$content}";
            })
            ->implode("\n\n");

        try {
            $response = (new SuggestAssistantFollowUps($currentTeam, $user))->prompt(
                "Recent conversation:\n{$transcript}\n\nSuggest 2 to 3 concise next actions or follow-up questions the user can click next.",
            );

            $raw = $response['suggestions'] ?? [];
            $suggestions = is_array($raw) ? $this->normalizeSuggestions($raw) : [];

            $latest->setAttribute('meta', [
                ...$meta,
                'suggestions' => $suggestions,
            ]);
            $latest->save();

            return response()->json(['suggestions' => $suggestions]);
        } catch (Throwable $exception) {
            report($exception);

            return response()->json(['suggestions' => []]);
        }
    }

    public function resolveApprovals(
        ResolveAssistantApprovalsRequest $request,
        Team $currentTeam,
        string $conversation,
        ResolveWorkspacePlan $plans,
        DatabaseConversationStore $store,
    ): StreamedResponse {
        $membership = $this->membershipFor($request, $currentTeam, $plans);
        $this->verifyOwnership($store, $conversation, $membership);

        $user = $request->user();
        assert($user instanceof User);

        /** @var array<string, array{action: string, arguments?: array<string, mixed>, reason?: string|null}> $rawDecisions */
        $rawDecisions = $request->validated('decisions');
        $mapped = [];

        foreach ($rawDecisions as $id => $entry) {
            $mapped[$id] = match ($entry['action']) {
                'approve' => Decision::approve(),
                'edit' => Decision::edit($entry['arguments'] ?? []),
                default => Decision::reject($entry['reason'] ?? 'Declined by user.'),
            };
        }

        $stream = (new FarmwellAssistant($currentTeam, $user))
            ->continue($conversation, as: $membership)
            ->stream(Decisions::from($mapped), model: $this->assistantModel());

        return $this->streamAgent($stream, $currentTeam, $user);
    }

    public function destroy(
        Request $request,
        Team $currentTeam,
        string $conversation,
        ResolveWorkspacePlan $plans,
        DatabaseConversationStore $store,
    ): Response {
        $membership = $this->membershipFor($request, $currentTeam, $plans);
        $this->verifyOwnership($store, $conversation, $membership);

        $this->deleteConversationAttachments($currentTeam, $conversation);

        ConversationMessage::query()->where('conversation_id', $conversation)->delete();
        Conversation::query()->whereKey($conversation)->delete();

        return response()->noContent();
    }

    /**
     * @return list<Document|Image>
     */
    private function storeUploadedAttachments(Request $request, Team $team, Membership $membership): array
    {
        $rawFiles = $request->file('attachments', []);
        if (! is_array($rawFiles) || $rawFiles === []) {
            return [];
        }

        $attachments = [];
        $storedPaths = [];
        $directory = "assistant-attachments/{$team->id}/{$membership->id}";

        try {
            foreach ($rawFiles as $file) {
                assert($file instanceof UploadedFile);

                $extension = strtolower($file->getClientOriginalExtension() ?: $file->extension() ?: 'bin');
                $filename = Str::uuid7()->toString().'.'.$extension;
                $storedPath = (string) $file->storeAs($directory, $filename, self::ATTACHMENT_DISK);
                $storedPaths[] = $storedPath;
                $originalName = $file->getClientOriginalName() ?: $filename;
                $mime = (string) ($file->getMimeType() ?: $file->getClientMimeType());

                $attachments[] = str_starts_with($mime, 'image/')
                    ? Image::fromStorage($storedPath, self::ATTACHMENT_DISK)->as($originalName)
                    : Document::fromStorage($storedPath, self::ATTACHMENT_DISK)->as($originalName);
            }
        } catch (Throwable $exception) {
            Storage::disk(self::ATTACHMENT_DISK)->delete($storedPaths);

            throw $exception;
        }

        return $attachments;
    }

    /**
     * @return list<array{index: int, name: string, kind: string, url: string}>
     */
    private function presentAttachments(Team $team, ConversationMessage $message): array
    {
        $raw = $message->attachments;
        if (! is_array($raw) || $raw === []) {
            return [];
        }

        $presented = [];

        foreach ($raw as $index => $entry) {
            $type = is_array($entry) && is_string($entry['type'] ?? null) ? $entry['type'] : '';
            $path = is_array($entry) && is_string($entry['path'] ?? null) ? $entry['path'] : '';

            if (! is_int($index) || $path === '' || ! in_array($type, ['stored-image', 'stored-document'], true)) {
                continue;
            }

            $name = is_string($entry['name'] ?? null) && $entry['name'] !== '' ? $entry['name'] : basename($path);

            $presented[] = [
                'index' => $index,
                'name' => $name,
                'kind' => $type === 'stored-image' ? 'image' : 'document',
                'url' => route('assistant.attachments.show', [
                    'current_team' => $team,
                    'message' => $message->id,
                    'index' => $index,
                ]),
            ];
        }

        return $presented;
    }

    private function deleteConversationAttachments(Team $team, string $conversationId): void
    {
        $prefix = "assistant-attachments/{$team->id}/";
        $disk = Storage::disk(self::ATTACHMENT_DISK);

        $messages = ConversationMessage::query()
            ->where('conversation_id', $conversationId)
            ->get(['id', 'attachments']);

        foreach ($messages as $message) {
            foreach (is_array($message->attachments) ? $message->attachments : [] as $entry) {
                $path = is_array($entry) ? ($entry['path'] ?? null) : null;
                $entryDisk = is_array($entry) ? ($entry['disk'] ?? self::ATTACHMENT_DISK) : null;

                if (
                    is_string($path)
                    && $entryDisk === self::ATTACHMENT_DISK
                    && str_starts_with($path, $prefix)
                ) {
                    $disk->delete($path);
                }
            }
        }
    }

    private function hasActiveInputForm(ConversationMessage $message): bool
    {
        foreach ($message->tool_calls as $call) {
            $result = ($call['name'] ?? '') === 'AskUserInputTool' ? $this->toolPayload($call['result'] ?? null) : [];

            if (($result['ui_type'] ?? null) === 'input_form' && is_array($result['fields'] ?? null) && $result['fields'] !== []) {
                return true;
            }
        }

        return false;
    }

    /**
     * @param  array<mixed>  $items
     * @return list<string>
     */
    private function normalizeSuggestions(array $items): array
    {
        $normalized = [];

        foreach ($items as $item) {
            $clean = is_string($item) ? trim(preg_replace('/\s+/', ' ', $item) ?? '') : '';

            if ($clean === '' || in_array($clean, $normalized, true)) {
                continue;
            }

            $normalized[] = Str::limit($clean, 90, '');

            if (count($normalized) === 3) {
                break;
            }
        }

        return $normalized;
    }

    private function membershipFor(Request $request, Team $team, ResolveWorkspacePlan $plans): Membership
    {
        abort_if(
            $request->attributes->has('platform_access_team') || ! $plans->handle($team)->allowsAssistant(),
            403,
        );

        $user = $request->user();
        assert($user instanceof User);

        return $team->memberships()->where('user_id', $user->id)->firstOrFail();
    }

    private function verifyOwnership(DatabaseConversationStore $store, string $conversationId, Membership $membership): void
    {
        abort_unless(
            $store->conversationBelongsTo($conversationId, $membership->getMorphClass(), $membership->getKey()),
            404,
        );
    }

    private function assistantModel(): ?string
    {
        $model = config('ai.assistant_model');

        return is_string($model) && $model !== '' ? $model : null;
    }

    private function streamAgent(
        StreamableAgentResponse $stream,
        Team $team,
        User $user,
        ?string $userReaction = null,
        ?Team $resolvedFromTeam = null,
    ): StreamedResponse {
        return response()->stream(function () use ($stream, $team, $user, $userReaction, $resolvedFromTeam): void {
            ob_implicit_flush(true);
            echo ": connected\n:".str_repeat(' ', 4096)."\n\n";
            $this->flushStreamOutput();
            $hasVisibleOutput = false;

            if ($resolvedFromTeam instanceof Team) {
                $this->emitStreamChunk(json_encode([
                    'type' => 'workspace_resolved',
                    'team' => [
                        'id' => $team->id,
                        'name' => $team->name,
                        'slug' => $team->slug,
                        'role' => $user->teamRole($team)?->value,
                    ],
                    'previous_team_name' => $resolvedFromTeam->name,
                    'assistant_url' => route('assistant.index', ['current_team' => $team]),
                ], JSON_THROW_ON_ERROR | JSON_UNESCAPED_UNICODE));
            }

            if ($userReaction !== null) {
                $this->emitStreamChunk(json_encode([
                    'type' => 'user_reaction',
                    'emoji' => $userReaction,
                ], JSON_THROW_ON_ERROR | JSON_UNESCAPED_UNICODE));
            }

            try {
                foreach ($stream as $event) {
                    if (
                        ($event instanceof TextDelta && trim($event->delta) !== '')
                        || $event instanceof ToolCall
                        || $event instanceof ToolResult
                        || $event instanceof ToolApprovalRequest
                    ) {
                        $hasVisibleOutput = true;
                    }

                    $data = match (true) {
                        $event instanceof ToolApprovalRequest => json_encode([
                            ...$event->toArray(),
                            'approvals' => $this->presentApprovals->handle($team, $user, $event->pendingApprovals->values()->all()),
                        ], JSON_THROW_ON_ERROR),
                        $event instanceof ToolResult => $this->presentToolResult($event),
                        default => (string) $event,
                    };

                    $this->emitStreamChunk($data);
                }

                if (! $hasVisibleOutput) {
                    $this->emitStreamChunk(json_encode([
                        'type' => 'error',
                        'message' => __('The assistant did not return a response. Please try again.'),
                    ], JSON_THROW_ON_ERROR));
                }

                if ($stream->conversationId !== null) {
                    $this->persistUserReaction($stream->conversationId, $userReaction);

                    $this->emitStreamChunk(json_encode([
                        'type' => 'conversation',
                        'conversation_id' => $stream->conversationId,
                        'team_slug' => $team->slug,
                        'team_name' => $team->name,
                    ], JSON_THROW_ON_ERROR));
                }
            } catch (ApprovalMismatchException $exception) {
                $this->emitStreamChunk(json_encode([
                    'type' => 'approval_mismatch',
                    'message' => $exception->getMessage(),
                    'approvals' => $this->presentApprovals->handle($team, $user, $exception->pendingApprovals->values()->all()),
                ], JSON_THROW_ON_ERROR));
            } catch (Throwable $exception) {
                report($exception);

                $this->emitStreamChunk(json_encode([
                    'type' => 'error',
                    'message' => __('The assistant could not complete this request right now. Please try again.'),
                ], JSON_THROW_ON_ERROR));
            }

            $this->emitStreamChunk('[DONE]');
        }, headers: [
            'Cache-Control' => 'no-cache, no-transform',
            'Content-Type' => 'text/event-stream; charset=utf-8',
            'X-Accel-Buffering' => 'no',
        ]);
    }

    private function persistUserReaction(string $conversationId, ?string $userReaction): void
    {
        if ($userReaction === null) {
            return;
        }

        $userMessage = ConversationMessage::query()
            ->where('conversation_id', $conversationId)
            ->where('role', 'user')
            ->latest('id')
            ->first();

        if ($userMessage instanceof ConversationMessage) {
            $rawMeta = $userMessage->getAttribute('meta');
            $userMessage->setAttribute('meta', [
                ...(is_array($rawMeta) ? $rawMeta : []),
                'reaction' => $userReaction,
            ]);
            $userMessage->save();
        }
    }

    private function emitStreamChunk(string $payload): void
    {
        echo 'data: '.$payload."\n\n";
        $this->flushStreamOutput();
    }

    private function flushStreamOutput(): void
    {
        if (ob_get_level() > 0) {
            ob_flush();
        }

        flush();
    }

    private function presentToolResult(ToolResult $event): string
    {
        $result = $this->toolPayload($event->toolResult->result);
        $successful = $event->successful && ! isset($result['error']);

        return json_encode([
            ...$event->toArray(),
            'successful' => $successful,
            'workspace_changed' => $successful && ($result['saved'] ?? false) === true,
            'workspace_redirect' => $successful ? ($result['workspace_redirect'] ?? null) : null,
        ], JSON_THROW_ON_ERROR);
    }

    /** @return array<string, mixed> */
    private function toolPayload(mixed $result): array
    {
        $decoded = is_string($result) ? json_decode($result, true) : $result;

        return is_array($decoded) ? $decoded : [];
    }

    /**
     * @return list<string>
     */
    private function starterPromptsFor(Team $team, User $user): array
    {
        $gate = Gate::forUser($user);

        if ($user->teamRole($team) === TeamRole::Investor && $gate->allows('viewInvestorPortal', $team)) {
            return [
                'Summarize my investment balance and recorded funding',
                'Do I have any pending approval requests?',
            ];
        }

        if ($gate->allows('manageFinance', $team)) {
            return [
                'What is our current funding balance and recent spend?',
                'Request a funding release for this farm',
                'Record a new farm expense for today',
                'Show my budgets and help me edit a budget line',
                'What farm tasks are due this week?',
            ];
        }

        return [
            'Give me a quick overview of active cycles, stock, and open tasks',
            'Log today\'s daily production metrics',
            'What farm tasks are due this week?',
        ];
    }
}
