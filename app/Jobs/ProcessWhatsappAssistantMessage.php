<?php

namespace App\Jobs;

use App\Actions\Teams\ResolveWorkspacePlan;
use App\Ai\Agents\FarmwellAssistant;
use App\Ai\Agents\SuggestAssistantFollowUps;
use App\Ai\Classifiers\RouteAssistantTurn;
use App\Ai\PresentPendingApprovals;
use App\Ai\QueryAuthorizedWorkspaces;
use App\Ai\ResolveAssistantWorkspace;
use App\Models\Membership;
use App\Models\Team;
use App\Models\User;
use App\Models\WhatsappAssistantLinkCode;
use App\Models\WhatsappAssistantSession;
use App\Models\WhatsappInboundEvent;
use App\Services\WhatsappCloudClient;
use Illuminate\Contracts\Queue\ShouldQueue;
use Illuminate\Foundation\Queue\Queueable;
use Illuminate\Support\Collection;
use Illuminate\Support\Facades\Cache;
use Illuminate\Support\Facades\RateLimiter;
use Illuminate\Support\Str;
use Laravel\Ai\Approvals\Decision;
use Laravel\Ai\Approvals\Decisions;
use Laravel\Ai\Approvals\PendingApproval;
use Laravel\Ai\Files\Audio;
use Laravel\Ai\Files\Document;
use Laravel\Ai\Files\Image;
use Laravel\Ai\Models\Conversation;
use Laravel\Ai\Responses\AgentResponse;
use Laravel\Ai\Storage\DatabaseConversationStore;
use Throwable;

class ProcessWhatsappAssistantMessage implements ShouldQueue
{
    use Queueable;

    public int $tries = 1;

    public int $timeout = 90;

    /**
     * @param  array<string, mixed>  $payload
     */
    public function __construct(
        public readonly int $eventId,
        public readonly array $payload,
    ) {}

    public function handle(
        WhatsappCloudClient $client,
        ResolveWorkspacePlan $plans,
        DatabaseConversationStore $store,
        PresentPendingApprovals $presentApprovals,
        ResolveAssistantWorkspace $workspaceResolver,
        QueryAuthorizedWorkspaces $allWorkspacesQuery,
    ): void {
        $event = WhatsappInboundEvent::query()->find($this->eventId);
        if (! $event instanceof WhatsappInboundEvent || $event->status === 'processed') {
            return;
        }

        $waId = WhatsappCloudClient::resolveSenderId($this->payload);
        $wamid = (string) ($this->payload['id'] ?? '');
        $client->markAsRead($wamid);

        try {
            $type = (string) ($this->payload['type'] ?? '');
            $text = $this->extractText($type);
            $interactiveId = $this->extractInteractiveId($type);
            $media = $this->extractMediaDescriptor($type);

            if ($text === '' && $interactiveId === null && $media === null) {
                $client->sendText(
                    $waId,
                    'I can help with text messages, receipt/field photos, PDF/CSV/TXT documents, and voice notes.',
                );
                $this->markEvent($event, 'ignored');

                return;
            }

            if ($text !== '' && preg_match('/^LINK\s+(\d{6})$/i', trim($text), $match)) {
                $this->handleLinkCommand($waId, $match[1], $client, $plans);
                $this->markEvent($event, 'processed');

                return;
            }

            $session = $this->resolveSession($waId, $client, $plans);
            if (! $session instanceof WhatsappAssistantSession) {
                $this->markEvent($event, 'ignored');

                return;
            }

            $user = $session->user;
            $team = $this->resolveActiveTeam($user, $session->team, $plans);

            if (! $team instanceof Team) {
                $client->sendText(
                    $waId,
                    'None of your active Farmwell workspaces currently include Farmwell Assistant access.',
                );
                $this->markEvent($event, 'ignored');

                return;
            }

            if ($session->team_id !== $team->id) {
                $session->team_id = $team->id;
                $session->conversation_id = null;
            }

            $session->last_inbound_at = now();
            $session->save();

            $membership = $team->memberships()->where('user_id', $user->id)->firstOrFail();

            if ($interactiveId !== null && str_starts_with($interactiveId, 'wa_switch:')) {
                $this->clearPendingClarification($session);
                $this->handleWorkspaceSwitch($session, $user, $interactiveId, $client, $plans, $store, $presentApprovals);
                $this->markEvent($event, 'processed');

                return;
            }

            if ($interactiveId !== null && str_starts_with($interactiveId, 'wa_clarify:')) {
                $this->handleClarificationReply($session, $team, $user, $interactiveId, $client, $plans, $store, $presentApprovals);
                $this->markEvent($event, 'processed');

                return;
            }

            if ($interactiveId !== null && str_starts_with($interactiveId, 'wa_appr:')) {
                $this->handleApprovalReply($session, $team, $user, $membership, $interactiveId, $client, $plans, $store, $presentApprovals);
                $this->markEvent($event, 'processed');

                return;
            }

            if ($interactiveId !== null && str_starts_with($interactiveId, 'wa_sug:')) {
                $suggestedPrompt = trim(Str::after($interactiveId, 'wa_sug:'));
                $this->handleConversationTurn(
                    $session,
                    $team,
                    $user,
                    $membership,
                    $suggestedPrompt !== '' ? $suggestedPrompt : 'Help',
                    null,
                    $wamid,
                    $client,
                    $plans,
                    $store,
                    $presentApprovals,
                    $workspaceResolver,
                    $allWorkspacesQuery,
                );
                $this->markEvent($event, 'processed');

                return;
            }

            $trimmedText = trim($text);
            $command = strtolower($trimmedText);
            if (in_array($command, ['/help', '/new'], true) || preg_match('/^\/switch(?:\s+(.+))?$/iu', $trimmedText, $switchMatch)) {
                $this->clearPendingClarification($session);
                $switchQuery = isset($switchMatch[1]) ? trim($switchMatch[1]) : null;
                $this->handleSlashCommand(
                    $switchQuery !== null ? '/switch' : $command,
                    $session,
                    $team,
                    $user,
                    $client,
                    $plans,
                    $store,
                    $presentApprovals,
                    $workspaceResolver,
                    $switchQuery,
                );
                $this->markEvent($event, 'processed');

                return;
            }

            $this->handleConversationTurn($session, $team, $user, $membership, $text, $media, $wamid, $client, $plans, $store, $presentApprovals, $workspaceResolver, $allWorkspacesQuery);
            $this->markEvent($event, 'processed');
        } catch (Throwable $exception) {
            report($exception);
            $this->markEvent($event, 'failed', $exception->getMessage());

            if ($waId !== '') {
                try {
                    $client->sendText(
                        $waId,
                        'Sorry, I could not process that message right now. Please try again in a moment.',
                    );
                } catch (Throwable) {
                    // Best-effort error notice.
                }
            }
        }
    }

    private function extractText(string $type): string
    {
        return match ($type) {
            'text' => trim((string) ($this->payload['text']['body'] ?? '')),
            'image' => trim((string) ($this->payload['image']['caption'] ?? '')),
            'document' => trim((string) ($this->payload['document']['caption'] ?? '')),
            default => '',
        };
    }

    private function extractInteractiveId(string $type): ?string
    {
        if ($type !== 'interactive') {
            return null;
        }

        $buttonId = $this->payload['interactive']['button_reply']['id'] ?? null;
        if (is_string($buttonId) && $buttonId !== '') {
            return $buttonId;
        }

        $listId = $this->payload['interactive']['list_reply']['id'] ?? null;

        return is_string($listId) && $listId !== '' ? $listId : null;
    }

    /**
     * @return array{id: string, type: string, name: string|null}|null
     */
    private function extractMediaDescriptor(string $type): ?array
    {
        if (! in_array($type, ['image', 'document', 'audio'], true)) {
            return null;
        }

        $mediaId = $this->payload[$type]['id'] ?? null;
        if (! is_string($mediaId) || $mediaId === '') {
            return null;
        }

        $filename = $this->payload[$type]['filename'] ?? null;

        return [
            'id' => $mediaId,
            'type' => $type,
            'name' => is_string($filename) && $filename !== '' ? $filename : null,
        ];
    }

    private function handleLinkCommand(
        string $waId,
        string $digits,
        WhatsappCloudClient $client,
        ResolveWorkspacePlan $plans,
    ): void {
        $linkCode = WhatsappAssistantLinkCode::query()
            ->where('code_hash', hash('sha256', $digits))
            ->whereNull('used_at')
            ->where('expires_at', '>', now())
            ->first();

        if (! $linkCode instanceof WhatsappAssistantLinkCode) {
            $client->sendText(
                $waId,
                'That link code is invalid or expired. Generate a fresh 6-digit code in Farmwell → Settings → Profile.',
            );

            return;
        }

        $linkCode->update(['used_at' => now()]);

        $user = $linkCode->user;
        $team = $this->resolveActiveTeam($user, $linkCode->team, $plans);

        WhatsappAssistantSession::query()->updateOrCreate(
            ['wa_id' => $waId],
            [
                'user_id' => $user->id,
                'team_id' => $team?->id,
                'conversation_id' => null,
                'workspace_conversations' => null,
                'is_active' => true,
                'last_inbound_at' => now(),
            ],
        );

        $workspaceNote = $team instanceof Team
            ? "Active workspace: *{$team->name}*."
            : 'No workspace with Farmwell Assistant access was found yet.';

        $client->sendText(
            $waId,
            "Your WhatsApp is now connected to Farmwell as *{$user->name}*.\n{$workspaceNote}\nSend a message, receipt photo, PDF, or voice note anytime. Commands: /switch, /new, /help.",
        );
    }

    private function resolveSession(
        string $waId,
        WhatsappCloudClient $client,
        ResolveWorkspacePlan $plans,
    ): ?WhatsappAssistantSession {
        $session = WhatsappAssistantSession::query()->where('wa_id', $waId)->first();

        if ($session instanceof WhatsappAssistantSession) {
            if (! $session->is_active) {
                $this->sendRateLimitedNotice(
                    'wa-disconnected:'.$waId,
                    $waId,
                    'WhatsApp Assistant is disconnected for this number. Reconnect it anytime in Farmwell → Settings → Profile.',
                    $client,
                );

                return null;
            }

            return $session;
        }

        $user = ctype_digit($waId)
            ? User::query()
                ->where('phone', '+'.$waId)
                ->whereNotNull('phone_verified_at')
                ->first()
            : null;

        if (! $user instanceof User) {
            $this->sendRateLimitedNotice(
                'wa-unlinked:'.$waId,
                $waId,
                'This WhatsApp number is not linked to a Farmwell account yet. Sign in to Farmwell → Settings → Profile to generate a 6-digit link code, then reply with LINK <code>.',
                $client,
            );

            return null;
        }

        $team = $this->resolveActiveTeam($user, $user->currentTeam, $plans);

        return WhatsappAssistantSession::query()->create([
            'wa_id' => $waId,
            'user_id' => $user->id,
            'team_id' => $team?->id,
            'is_active' => true,
            'last_inbound_at' => now(),
        ]);
    }

    private function sendRateLimitedNotice(string $key, string $waId, string $message, WhatsappCloudClient $client): void
    {
        if (RateLimiter::tooManyAttempts($key, 1)) {
            return;
        }

        RateLimiter::hit($key, 900);
        $client->sendText($waId, $message);
    }

    private function resolveActiveTeam(User $user, ?Team $preferred, ResolveWorkspacePlan $plans): ?Team
    {
        if ($preferred instanceof Team && $user->belongsToTeam($preferred) && $plans->handle($preferred)->allowsAssistant()) {
            return $preferred;
        }

        return $this->assistantEnabledTeams($user, $plans)->first();
    }

    /**
     * @return Collection<int, Team>
     */
    private function assistantEnabledTeams(User $user, ResolveWorkspacePlan $plans): Collection
    {
        return $user->teams()
            ->orderBy('name')
            ->get()
            ->filter(static fn (Team $team): bool => $plans->handle($team)->allowsAssistant())
            ->values();
    }

    private function handleSlashCommand(
        string $command,
        WhatsappAssistantSession $session,
        Team $team,
        User $user,
        WhatsappCloudClient $client,
        ResolveWorkspacePlan $plans,
        DatabaseConversationStore $store,
        PresentPendingApprovals $presentApprovals,
        ResolveAssistantWorkspace $workspaceResolver,
        ?string $switchQuery = null,
    ): void {
        if ($command === '/help') {
            $client->sendText(
                $session->wa_id,
                "*Farmwell Assistant on WhatsApp*\nActive workspace: *{$team->name}*\n\n• Ask about any of your farms or workspaces directly by name\n• Ask across *all my farms* for a combined check\n• Send receipt photos, PDFs, or voice notes\n• */switch* or */switch <name>* — change workspace (keeps each chat)\n• */new* — start a fresh conversation in this workspace",
            );

            return;
        }

        if ($command === '/new') {
            $map = $session->workspaceConversationMap();
            unset($map[(string) $team->id]);
            $session->update([
                'conversation_id' => null,
                'workspace_conversations' => $map !== [] ? $map : null,
            ]);
            $client->sendText($session->wa_id, "Started a fresh conversation in *{$team->name}*.");

            return;
        }

        if ($switchQuery !== null && $switchQuery !== '') {
            $resolution = $workspaceResolver->resolveExplicitSwitch($user, $team, $switchQuery, $plans);

            if ($resolution->status === 'stay') {
                $client->sendText($session->wa_id, "You are already in *{$team->name}*.");

                return;
            }

            if ($resolution->status === 'resolved' && $resolution->team instanceof Team) {
                $switchedState = $this->switchSessionTeam($session, $resolution->team, $user, $store);
                $this->notifyWorkspaceSwitched($session, $resolution->team, $user, $switchedState['resumed'], $client, $store, $presentApprovals);

                return;
            }

            if ($resolution->status === 'ambiguous') {
                $this->sendWorkspacePicker(
                    $session->wa_id,
                    $team,
                    collect($resolution->candidates),
                    $client,
                    static fn (Team $item): string => 'wa_switch:'.$item->id,
                    "Multiple workspaces match *{$switchQuery}*.\nSelect which one to switch to:",
                    header: '🔄 Switch Workspace',
                    includeNumberedList: true,
                );

                return;
            }

            if ($resolution->status === 'plan_restricted' && $resolution->team instanceof Team) {
                $client->sendText(
                    $session->wa_id,
                    "*{$resolution->team->name}* does not currently include WhatsApp Assistant access.\n\nActive workspace: *{$team->name}*.",
                );

                return;
            }

            $client->sendText($session->wa_id, $this->unmatchedWorkspaceMessage($switchQuery, $team, $user, $plans));

            return;
        }

        $teams = $this->assistantEnabledTeams($user, $plans);
        if ($teams->count() <= 1) {
            $client->sendText($session->wa_id, "You only have one assistant-enabled workspace: *{$team->name}*.");

            return;
        }

        $this->sendWorkspacePicker(
            $session->wa_id,
            $team,
            $teams,
            $client,
            static fn (Team $item): string => 'wa_switch:'.$item->id,
            "Current workspace: *{$team->name}*\nChoose a workspace to switch to:",
            header: '🔄 Switch Workspace',
            includeNumberedList: false,
        );
    }

    /**
     * @param  Collection<int, Team>  $teams
     * @param  callable(Team): string  $idBuilder
     */
    private function sendWorkspacePicker(
        string $waId,
        Team $currentTeam,
        Collection $teams,
        WhatsappCloudClient $client,
        callable $idBuilder,
        string $promptText,
        string $header,
        bool $includeNumberedList,
    ): void {
        $items = $teams->values();
        $truncatedTitles = $items
            ->map(static fn (Team $item): string => mb_strtolower(trim(Str::limit($item->name, 20, ''))))
            ->all();
        $hasUniqueButtonTitles = count($truncatedTitles) === count(array_unique($truncatedTitles));

        $body = $promptText;
        if ($includeNumberedList) {
            $lines = $items
                ->map(static fn (Team $item, int $index): string => ($index + 1).". *{$item->name}*")
                ->implode("\n");
            $body .= "\n\n{$lines}";
        }

        if ($items->count() <= 3 && $hasUniqueButtonTitles) {
            $buttons = $items
                ->map(static fn (Team $item): array => [
                    'id' => $idBuilder($item),
                    'title' => $item->name,
                ])
                ->all();

            $client->sendReplyButtons(
                $waId,
                $body,
                $buttons,
                header: $header,
                footer: 'Farmwell Assistant',
            );

            return;
        }

        $rows = $items
            ->map(static fn (Team $item): array => [
                'id' => $idBuilder($item),
                'title' => $item->name,
                'description' => $item->id === $currentTeam->id
                    ? 'Current workspace'
                    : Str::limit($item->name, 72, ''),
            ])
            ->all();

        $client->sendListMessage(
            $waId,
            $body,
            'Choose workspace',
            'Your Workspaces',
            $rows,
            header: $header,
            footer: 'Farmwell Assistant',
        );
    }

    private function unmatchedWorkspaceMessage(
        string $reference,
        Team $currentTeam,
        User $user,
        ResolveWorkspacePlan $plans,
    ): string {
        $teams = $this->assistantEnabledTeams($user, $plans);
        $message = "I couldn't find an accessible farm or workspace matching *{$reference}*.\n\nActive workspace: *{$currentTeam->name}*";

        if ($teams->count() > 1) {
            $names = $teams->pluck('name')->implode(', ');
            $message .= "\nAvailable workspaces: {$names}";
        }

        return $message;
    }

    private function handleClarificationReply(
        WhatsappAssistantSession $session,
        Team $currentTeam,
        User $user,
        string $interactiveId,
        WhatsappCloudClient $client,
        ResolveWorkspacePlan $plans,
        DatabaseConversationStore $store,
        PresentPendingApprovals $presentApprovals,
    ): void {
        $parts = explode(':', $interactiveId, 3);
        $token = $parts[1] ?? '';
        $targetTeamId = (int) ($parts[2] ?? 0);

        $targetTeam = $this->assistantEnabledTeams($user, $plans)->firstWhere('id', $targetTeamId);
        $cached = $this->pullPendingClarification($session);

        if (! $targetTeam instanceof Team) {
            $client->sendText($session->wa_id, 'That workspace is not available for WhatsApp Assistant.');

            return;
        }

        $pendingOnCurrent = is_string($session->conversation_id) && $session->conversation_id !== ''
            ? $store->pendingApprovalsFor($session->conversation_id)
            : [];

        $switched = $targetTeam->id !== $currentTeam->id;
        $pendingReminder = null;
        if ($switched) {
            $pendingReminder = $this->pendingApprovalReminder($currentTeam, $pendingOnCurrent);
            $targetMembership = $this->switchSessionTeam($session, $targetTeam, $user, $store)['membership'];
        } else {
            $targetMembership = $targetTeam->memberships()->where('user_id', $user->id)->firstOrFail();
        }

        if (
            $cached !== null
            && $cached['token'] === $token
            && in_array($targetTeam->id, $cached['candidate_team_ids'], true)
        ) {
            $this->executeConversationTurn(
                $session,
                $targetTeam,
                $user,
                $targetMembership,
                $cached['prompt'],
                $cached['media'],
                $cached['wamid'],
                $client,
                $store,
                $presentApprovals,
                $switched,
                $pendingReminder,
            );

            return;
        }

        $client->sendText($session->wa_id, "Switched to *{$targetTeam->name}*. Please resend your message.");
    }

    private function clarificationCacheKey(WhatsappAssistantSession $session): string
    {
        return 'whatsapp_assistant:clarify:'.$session->id;
    }

    /**
     * @param  array{id: string, type: string, name: string|null}|null  $media
     * @param  list<int>  $candidateTeamIds
     */
    private function storePendingClarification(
        WhatsappAssistantSession $session,
        string $token,
        string $prompt,
        ?array $media,
        string $wamid,
        array $candidateTeamIds,
    ): void {
        Cache::put($this->clarificationCacheKey($session), [
            'token' => $token,
            'prompt' => $prompt,
            'media' => $media,
            'wamid' => $wamid,
            'candidate_team_ids' => $candidateTeamIds,
        ], now()->addMinutes(15));
    }

    /**
     * @return array{token: string, prompt: string, media: array{id: string, type: string, name: string|null}|null, wamid: string, candidate_team_ids: list<int>}|null
     */
    private function pullPendingClarification(WhatsappAssistantSession $session): ?array
    {
        $cached = Cache::pull($this->clarificationCacheKey($session));

        return is_array($cached) ? $cached : null;
    }

    private function clearPendingClarification(WhatsappAssistantSession $session): void
    {
        Cache::forget($this->clarificationCacheKey($session));
    }

    private function handleWorkspaceSwitch(
        WhatsappAssistantSession $session,
        User $user,
        string $interactiveId,
        WhatsappCloudClient $client,
        ResolveWorkspacePlan $plans,
        DatabaseConversationStore $store,
        PresentPendingApprovals $presentApprovals,
    ): void {
        $targetTeamId = (int) Str::after($interactiveId, 'wa_switch:');
        $targetTeam = $this->assistantEnabledTeams($user, $plans)->firstWhere('id', $targetTeamId);

        if (! $targetTeam instanceof Team) {
            $client->sendText($session->wa_id, 'That workspace is not available for WhatsApp Assistant.');

            return;
        }

        $switchedState = $this->switchSessionTeam($session, $targetTeam, $user, $store);
        $this->notifyWorkspaceSwitched($session, $targetTeam, $user, $switchedState['resumed'], $client, $store, $presentApprovals);
    }

    /**
     * @return array{membership: Membership, resumed: bool}
     */
    private function switchSessionTeam(
        WhatsappAssistantSession $session,
        Team $targetTeam,
        User $user,
        DatabaseConversationStore $store,
    ): array {
        $map = $session->workspaceConversationMap();
        if ($session->team_id !== null && is_string($session->conversation_id) && $session->conversation_id !== '') {
            $map[(string) $session->team_id] = $session->conversation_id;
        }

        $targetMembership = $targetTeam->memberships()->where('user_id', $user->id)->firstOrFail();
        $saved = $map[(string) $targetTeam->id] ?? null;
        $restored = null;

        if ($saved !== null) {
            if ($store->conversationBelongsTo($saved, Conversation::participantType($targetMembership), Conversation::participantKey($targetMembership))) {
                $restored = $saved;
            } else {
                unset($map[(string) $targetTeam->id]);
            }
        }

        $session->update([
            'team_id' => $targetTeam->id,
            'conversation_id' => $restored,
            'workspace_conversations' => $map !== [] ? $map : null,
        ]);

        return [
            'membership' => $targetMembership,
            'resumed' => $restored !== null,
        ];
    }

    private function notifyWorkspaceSwitched(
        WhatsappAssistantSession $session,
        Team $targetTeam,
        User $user,
        bool $resumed,
        WhatsappCloudClient $client,
        DatabaseConversationStore $store,
        PresentPendingApprovals $presentApprovals,
    ): void {
        if ($resumed && is_string($session->conversation_id) && $session->conversation_id !== '') {
            $pending = $store->pendingApprovalsFor($session->conversation_id);
            if ($pending !== []) {
                $this->sendPendingApprovalButtons(
                    $session->wa_id,
                    $session->conversation_id,
                    $targetTeam,
                    $user,
                    $pending,
                    $client,
                    $presentApprovals,
                    "🔄 Switched to *{$targetTeam->name}*\n*Pending approval resumed*",
                );

                return;
            }

            $client->sendText($session->wa_id, "Switched to *{$targetTeam->name}* and resumed your previous conversation. Send */new* anytime to start fresh.");

            return;
        }

        $client->sendText($session->wa_id, "Switched to *{$targetTeam->name}* with a fresh conversation.");
    }

    /**
     * @param  list<PendingApproval>  $pendingOnCurrent
     */
    private function pendingApprovalReminder(Team $previousTeam, array $pendingOnCurrent): ?string
    {
        $count = count($pendingOnCurrent);
        if ($count === 0) {
            return null;
        }

        return "*{$previousTeam->name}* still has {$count} pending action".($count === 1 ? '' : 's').' awaiting approval.';
    }

    private function handleApprovalReply(
        WhatsappAssistantSession $session,
        Team $team,
        User $user,
        Membership $membership,
        string $interactiveId,
        WhatsappCloudClient $client,
        ResolveWorkspacePlan $plans,
        DatabaseConversationStore $store,
        PresentPendingApprovals $presentApprovals,
    ): void {
        $parts = explode(':', $interactiveId, 3);
        $action = $parts[1] ?? '';
        $target = $parts[2] ?? '';

        $targetContext = $this->resolveApprovalContext($session, $team, $user, $membership, $action, $target, $plans, $store);

        if ($targetContext === null) {
            $client->sendText($session->wa_id, 'That pending action is no longer awaiting approval.');

            return;
        }

        $ownerTeam = $targetContext['team'];
        $ownerMembership = $targetContext['membership'];
        $ownerConversationId = $targetContext['conversation_id'];
        $switchedWorkspace = $ownerTeam->id !== $team->id;

        if ($switchedWorkspace) {
            $this->switchSessionTeam($session, $ownerTeam, $user, $store);
        }

        $user->activatePermissionsTeam($ownerTeam);

        $response = (new FarmwellAssistant($ownerTeam, $user, channel: 'whatsapp', whatsappRecipientWaId: $session->wa_id))
            ->continue($ownerConversationId, as: $ownerMembership)
            ->prompt(Decisions::from($targetContext['decisions']), model: $this->assistantModel(), timeout: 65);

        $this->deliverAgentResponse($session, $ownerTeam, $user, 'Approval decision', $response, $client, $presentApprovals, $switchedWorkspace);
    }

    /**
     * @return array{team: Team, membership: Membership, conversation_id: string, decisions: array<string, Decision>}|null
     */
    private function resolveApprovalContext(
        WhatsappAssistantSession $session,
        Team $activeTeam,
        User $user,
        Membership $activeMembership,
        string $action,
        string $target,
        ResolveWorkspacePlan $plans,
        DatabaseConversationStore $store,
    ): ?array {
        $activeDecisions = is_string($session->conversation_id) && $session->conversation_id !== ''
            ? $this->matchApprovalDecisions($store->pendingApprovalsFor($session->conversation_id), $session->conversation_id, $action, $target)
            : [];

        if ($activeDecisions !== [] && is_string($session->conversation_id)) {
            return [
                'team' => $activeTeam,
                'membership' => $activeMembership,
                'conversation_id' => $session->conversation_id,
                'decisions' => $activeDecisions,
            ];
        }

        $savedMap = $session->workspaceConversationMap();
        if ($savedMap === []) {
            return null;
        }

        $enabledTeams = $this->assistantEnabledTeams($user, $plans)->keyBy('id');

        foreach ($savedMap as $teamIdKey => $convId) {
            $teamId = (int) $teamIdKey;
            if ($teamId === $activeTeam->id && $convId === $session->conversation_id) {
                continue;
            }

            $candidateTeam = $enabledTeams->get($teamId);
            if (! $candidateTeam instanceof Team) {
                continue;
            }

            $candidateMembership = $candidateTeam->memberships()->where('user_id', $user->id)->first();
            if (
                ! $candidateMembership instanceof Membership
                || ! $store->conversationBelongsTo($convId, Conversation::participantType($candidateMembership), Conversation::participantKey($candidateMembership))
            ) {
                continue;
            }

            $decisions = $this->matchApprovalDecisions($store->pendingApprovalsFor($convId), $convId, $action, $target);
            if ($decisions !== []) {
                return [
                    'team' => $candidateTeam,
                    'membership' => $candidateMembership,
                    'conversation_id' => $convId,
                    'decisions' => $decisions,
                ];
            }
        }

        return null;
    }

    /**
     * @param  list<PendingApproval>  $pending
     * @return array<string, Decision>
     */
    private function matchApprovalDecisions(array $pending, string $conversationId, string $action, string $target): array
    {
        $mapped = [];

        if (in_array($action, ['approve_all', 'reject_all'], true) && $target === $conversationId) {
            foreach ($pending as $item) {
                $mapped[$item->id] = $action === 'approve_all'
                    ? Decision::approve()
                    : Decision::reject('Declined via WhatsApp.');
            }
        } elseif (in_array($action, ['approve', 'reject'], true)) {
            foreach ($pending as $item) {
                if ($item->id === $target) {
                    $mapped[$item->id] = $action === 'approve'
                        ? Decision::approve()
                        : Decision::reject('Declined via WhatsApp.');
                }
            }
        }

        return $mapped;
    }

    /**
     * @param  array{id: string, type: string, name: string|null}|null  $media
     */
    private function handleConversationTurn(
        WhatsappAssistantSession $session,
        Team $team,
        User $user,
        Membership $membership,
        string $text,
        ?array $media,
        string $wamid,
        WhatsappCloudClient $client,
        ResolveWorkspacePlan $plans,
        DatabaseConversationStore $store,
        PresentPendingApprovals $presentApprovals,
        ResolveAssistantWorkspace $workspaceResolver,
        QueryAuthorizedWorkspaces $allWorkspacesQuery,
    ): void {
        $pendingOnCurrent = is_string($session->conversation_id) && $session->conversation_id !== ''
            ? $store->pendingApprovalsFor($session->conversation_id)
            : [];

        $pendingClarification = $this->pullPendingClarification($session);
        if ($pendingClarification !== null && $media === null && trim($text) !== '') {
            $chosenTeam = $workspaceResolver->resolveFromCandidates(
                $user,
                $pendingClarification['candidate_team_ids'],
                $text,
                $plans,
            );

            if ($chosenTeam instanceof Team) {
                $switched = $chosenTeam->id !== $team->id;
                $pendingReminder = $switched ? $this->pendingApprovalReminder($team, $pendingOnCurrent) : null;
                $targetMembership = $switched
                    ? $this->switchSessionTeam($session, $chosenTeam, $user, $store)['membership']
                    : $membership;

                $this->executeConversationTurn(
                    $session,
                    $chosenTeam,
                    $user,
                    $targetMembership,
                    $pendingClarification['prompt'],
                    $pendingClarification['media'],
                    $pendingClarification['wamid'],
                    $client,
                    $store,
                    $presentApprovals,
                    $switched,
                    $pendingReminder,
                );

                return;
            }
        }

        $resolution = $workspaceResolver->resolveForMessage($user, $team, $text, $plans);

        if ($resolution->status === 'all_workspaces') {
            $summary = $allWorkspacesQuery->handle($user, $plans, $resolution->scope ?? 'overview', $session, $store);
            $client->sendText($session->wa_id, $allWorkspacesQuery->formatForWhatsapp($summary));

            return;
        }

        if ($resolution->status === 'ambiguous') {
            $token = Str::random(12);
            $candidateIds = array_map(static fn (Team $candidate): int => $candidate->id, $resolution->candidates);
            $this->storePendingClarification($session, $token, $text, $media, $wamid, $candidateIds);

            $label = $resolution->reference ?? $text;
            $this->sendWorkspacePicker(
                $session->wa_id,
                $team,
                collect($resolution->candidates),
                $client,
                static fn (Team $item): string => "wa_clarify:{$token}:{$item->id}",
                "Multiple workspaces match *{$label}*.\nWhich one did you mean? Tap a choice or reply with its number:",
                header: '🔎 Choose Workspace',
                includeNumberedList: true,
            );

            return;
        }

        if ($resolution->status === 'plan_restricted' && $resolution->team instanceof Team) {
            $client->sendText(
                $session->wa_id,
                "*{$resolution->team->name}* does not currently include WhatsApp Assistant access.\n\nActive workspace: *{$team->name}*.",
            );

            return;
        }

        if ($resolution->status === 'unmatched' && is_string($resolution->reference)) {
            $client->sendText($session->wa_id, $this->unmatchedWorkspaceMessage($resolution->reference, $team, $user, $plans));

            return;
        }

        $switchedWorkspace = false;
        $pendingReminder = null;
        if ($resolution->status === 'resolved' && $resolution->team instanceof Team) {
            $pendingReminder = $this->pendingApprovalReminder($team, $pendingOnCurrent);
            $team = $resolution->team;
            $membership = $this->switchSessionTeam($session, $team, $user, $store)['membership'];
            $switchedWorkspace = true;
        } elseif ($pendingOnCurrent !== [] && is_string($session->conversation_id)) {
            $this->sendPendingApprovalButtons(
                $session->wa_id,
                $session->conversation_id,
                $team,
                $user,
                $pendingOnCurrent,
                $client,
                $presentApprovals,
                'Please approve or decline the pending action before sending a new message:',
            );

            return;
        }

        $this->executeConversationTurn(
            $session,
            $team,
            $user,
            $membership,
            $text,
            $media,
            $wamid,
            $client,
            $store,
            $presentApprovals,
            $switchedWorkspace,
            $pendingReminder,
        );
    }

    /**
     * @param  array{id: string, type: string, name: string|null}|null  $media
     */
    private function executeConversationTurn(
        WhatsappAssistantSession $session,
        Team $team,
        User $user,
        Membership $membership,
        string $text,
        ?array $media,
        string $wamid,
        WhatsappCloudClient $client,
        DatabaseConversationStore $store,
        PresentPendingApprovals $presentApprovals,
        bool $switchedWorkspace,
        ?string $pendingReminder = null,
    ): void {
        if ($switchedWorkspace && is_string($session->conversation_id) && $session->conversation_id !== '') {
            $pendingOnTarget = $store->pendingApprovalsFor($session->conversation_id);
            if ($pendingOnTarget !== []) {
                $heading = "🔄 Switched to *{$team->name}*\nPlease approve or decline the pending action before sending a new message:";
                if ($pendingReminder !== null) {
                    $heading .= "\n> ⏳ {$pendingReminder}";
                }

                $this->sendPendingApprovalButtons(
                    $session->wa_id,
                    $session->conversation_id,
                    $team,
                    $user,
                    $pendingOnTarget,
                    $client,
                    $presentApprovals,
                    $heading,
                );

                return;
            }
        }

        $user->activatePermissionsTeam($team);

        $attachments = [];
        if ($media !== null) {
            $stored = $client->downloadMedia($media['id'], $team->id, $membership->id, $media['name']);
            if ($stored === null) {
                $client->sendText(
                    $session->wa_id,
                    'Sorry, that file type or size is not supported. Send JPG/PNG/WebP photos, PDF/CSV/TXT documents, or voice notes under 10 MB.',
                );

                return;
            }

            $attachments[] = match ($stored['kind']) {
                'image' => Image::fromStorage($stored['path'], 'farmwell_private')->as($stored['name']),
                'audio' => Audio::fromStorage($stored['path'], 'farmwell_private')->as($stored['name']),
                'document' => Document::fromStorage($stored['path'], 'farmwell_private')->as($stored['name']),
            };

            if ($text === '') {
                $text = match ($stored['kind']) {
                    'image' => 'Please review the attached image.',
                    'audio' => 'Please listen to the attached voice note and respond.',
                    'document' => 'Please review the attached document.',
                };
            }
        }

        $routing = app(RouteAssistantTurn::class)->handle(
            team: $team,
            user: $user,
            message: $text,
            channel: 'whatsapp',
            hasAttachments: $attachments !== [],
        );

        if ($routing->reaction !== null && $wamid !== '') {
            try {
                $client->sendReaction($session->wa_id, $wamid, $routing->reaction);
            } catch (Throwable) {
                // Emoji reactions are best-effort and must not block message processing.
            }
        }

        $response = (new FarmwellAssistant($team, $user, channel: 'whatsapp', whatsappRecipientWaId: $session->wa_id, routing: $routing))
            ->continueOrStart($session->conversation_id, as: $membership)
            ->prompt($text, attachments: $attachments, model: $routing->model ?? $this->assistantModel(), timeout: 65);

        if (is_string($response->conversationId) && $response->conversationId !== '') {
            $map = $session->workspaceConversationMap();
            $map[(string) $team->id] = $response->conversationId;
            $session->update([
                'conversation_id' => $response->conversationId,
                'workspace_conversations' => $map,
            ]);
        }

        $this->deliverAgentResponse($session, $team, $user, $text, $response, $client, $presentApprovals, $switchedWorkspace, $pendingReminder);
    }

    private function deliverAgentResponse(
        WhatsappAssistantSession $session,
        Team $team,
        User $user,
        string $userPrompt,
        AgentResponse $response,
        WhatsappCloudClient $client,
        PresentPendingApprovals $presentApprovals,
        bool $switchedWorkspace = false,
        ?string $pendingReminder = null,
    ): void {
        if ($response->hasPendingApprovals() && is_string($session->conversation_id)) {
            $heading = $switchedWorkspace
                ? "🔄 Switched to *{$team->name}*\n*Approval required*"
                : '*Approval required*';
            if ($pendingReminder !== null) {
                $heading .= "\n> ⏳ {$pendingReminder}";
            }

            $this->sendPendingApprovalButtons(
                $session->wa_id,
                $session->conversation_id,
                $team,
                $user,
                $response->pendingApprovals->values()->all(),
                $client,
                $presentApprovals,
                $heading,
            );

            return;
        }

        $reply = trim($response->text) !== ''
            ? $response->text
            : 'Done.';

        $formatted = $client->formatForWhatsapp($reply);
        if ($switchedWorkspace) {
            $banner = "> 🔄 Switched to *{$team->name}*\n";
            if ($pendingReminder !== null) {
                $banner .= "> ⏳ {$pendingReminder}\n";
            }
            $formatted = $banner."\n".$formatted;
        }
        $buttons = $this->suggestFollowUpButtons($team, $user, $userPrompt, $formatted);

        if ($buttons !== []) {
            if (mb_strlen($formatted) <= 950) {
                try {
                    $client->sendReplyButtons(
                        $session->wa_id,
                        $formatted,
                        $buttons,
                        header: "🌱 {$team->name}",
                        footer: 'Farmwell Assistant · /switch to change farm',
                    );

                    return;
                } catch (Throwable $exception) {
                    report($exception);
                }
            } else {
                $client->sendText($session->wa_id, $formatted);

                try {
                    $client->sendReplyButtons(
                        $session->wa_id,
                        'Quick next steps:',
                        $buttons,
                        footer: "Farmwell Assistant · {$team->name}",
                    );
                } catch (Throwable $exception) {
                    report($exception);
                }

                return;
            }
        }

        $client->sendText($session->wa_id, $formatted);
    }

    /**
     * @return list<array{id: string, title: string}>
     */
    private function suggestFollowUpButtons(Team $team, User $user, string $userPrompt, string $assistantReply): array
    {
        try {
            $response = (new SuggestAssistantFollowUps($team, $user, channel: 'whatsapp'))->prompt(
                "User: {$userPrompt}\n\nAssistant: ".Str::limit($assistantReply, 800),
            );

            $buttons = [];
            $seen = [];

            foreach ((array) ($response['suggestions'] ?? []) as $item) {
                $clean = is_string($item) ? trim((string) preg_replace('/\s+/', ' ', $item)) : '';
                $title = trim(Str::limit($clean, 20, ''));
                $key = mb_strtolower($title);

                if ($title !== '' && ! isset($seen[$key])) {
                    $seen[$key] = true;
                    $buttons[] = [
                        'id' => 'wa_sug:'.trim(Str::limit($clean, 200, '')),
                        'title' => $title,
                    ];
                }
            }

            return array_slice($buttons, 0, 3);
        } catch (Throwable) {
            return [];
        }
    }

    /**
     * @param  list<PendingApproval>  $approvals
     */
    private function sendPendingApprovalButtons(
        string $waId,
        string $conversationId,
        Team $team,
        User $user,
        array $approvals,
        WhatsappCloudClient $client,
        PresentPendingApprovals $presentApprovals,
        string $heading = '*Approval required*',
    ): void {
        $presented = $presentApprovals->handle($team, $user, $approvals);

        $lines = array_map(static function (array $item): string {
            $label = trim((string) ($item['reason'] ?? ''));
            if ($label === '') {
                $tool = (string) ($item['tool'] ?? 'Action');
                $label = trim((string) preg_replace('/([a-z])([A-Z])/', '$1 $2', str_replace('Tool', '', $tool)));
            }

            return '• '.$label;
        }, $presented);

        $body = $heading."\n".implode("\n", $lines);

        if (count($approvals) === 1) {
            $approvalId = $approvals[0]->id;
            $client->sendReplyButtons(
                $waId,
                $body,
                [
                    ['id' => 'wa_appr:approve:'.$approvalId, 'title' => 'Approve'],
                    ['id' => 'wa_appr:reject:'.$approvalId, 'title' => 'Decline'],
                ],
                header: '⚠️ Approval Required',
                footer: "Farmwell · {$team->name}",
            );

            return;
        }

        $client->sendReplyButtons(
            $waId,
            $body,
            [
                ['id' => 'wa_appr:approve_all:'.$conversationId, 'title' => 'Approve all'],
                ['id' => 'wa_appr:reject_all:'.$conversationId, 'title' => 'Decline all'],
            ],
            header: '⚠️ Approval Required',
            footer: "Farmwell · {$team->name}",
        );
    }

    private function assistantModel(): ?string
    {
        $model = config('ai.assistant_model');

        return is_string($model) && $model !== '' ? $model : null;
    }

    private function markEvent(WhatsappInboundEvent $event, string $status, ?string $errorMessage = null): void
    {
        $event->update([
            'status' => $status,
            'error_message' => $errorMessage,
            'processed_at' => now(),
        ]);
    }
}
