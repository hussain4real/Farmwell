<?php

namespace App\Jobs;

use App\Actions\Teams\ResolveWorkspacePlan;
use App\Ai\Agents\FarmwellAssistant;
use App\Ai\Agents\SuggestAssistantFollowUps;
use App\Ai\Classifiers\RouteAssistantTurn;
use App\Ai\PresentPendingApprovals;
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
use Illuminate\Support\Facades\RateLimiter;
use Illuminate\Support\Str;
use Laravel\Ai\Approvals\Decision;
use Laravel\Ai\Approvals\Decisions;
use Laravel\Ai\Approvals\PendingApproval;
use Laravel\Ai\Files\Audio;
use Laravel\Ai\Files\Document;
use Laravel\Ai\Files\Image;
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
                $this->handleWorkspaceSwitch($session, $user, $interactiveId, $client, $plans);
                $this->markEvent($event, 'processed');

                return;
            }

            if ($interactiveId !== null && str_starts_with($interactiveId, 'wa_appr:')) {
                $this->handleApprovalReply($session, $team, $user, $membership, $interactiveId, $client, $store, $presentApprovals);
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
                    $store,
                    $presentApprovals,
                );
                $this->markEvent($event, 'processed');

                return;
            }

            $command = strtolower(trim($text));
            if (in_array($command, ['/help', '/new', '/switch'], true)) {
                $this->handleSlashCommand($command, $session, $team, $user, $client, $plans);
                $this->markEvent($event, 'processed');

                return;
            }

            $this->handleConversationTurn($session, $team, $user, $membership, $text, $media, $wamid, $client, $store, $presentApprovals);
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
    ): void {
        if ($command === '/help') {
            $client->sendText(
                $session->wa_id,
                "*Farmwell Assistant on WhatsApp*\nActive workspace: *{$team->name}*\n\n• Ask about farms, tasks, stock, finance, or investors\n• Send receipt photos, PDFs, or voice notes\n• */switch* — change workspace\n• */new* — start a fresh conversation",
            );

            return;
        }

        if ($command === '/new') {
            $session->update(['conversation_id' => null]);
            $client->sendText($session->wa_id, "Started a fresh conversation in *{$team->name}*.");

            return;
        }

        $teams = $this->assistantEnabledTeams($user, $plans);
        if ($teams->count() <= 1) {
            $client->sendText($session->wa_id, "You only have one assistant-enabled workspace: *{$team->name}*.");

            return;
        }

        if ($teams->count() <= 3) {
            $buttons = $teams
                ->map(static fn (Team $item): array => [
                    'id' => 'wa_switch:'.$item->id,
                    'title' => $item->name,
                ])
                ->all();

            $client->sendReplyButtons(
                $session->wa_id,
                "Current workspace: *{$team->name}*\nChoose a workspace to switch to:",
                $buttons,
                header: '🔄 Switch Workspace',
                footer: 'Farmwell Assistant',
            );

            return;
        }

        $rows = $teams
            ->map(static fn (Team $item): array => [
                'id' => 'wa_switch:'.$item->id,
                'title' => $item->name,
                'description' => $item->id === $team->id ? 'Current workspace' : '',
            ])
            ->all();

        $client->sendListMessage(
            $session->wa_id,
            "Current workspace: *{$team->name}*\nSelect a workspace below:",
            'Choose workspace',
            'Your Workspaces',
            $rows,
            header: '🔄 Switch Workspace',
            footer: 'Farmwell Assistant',
        );
    }

    private function handleWorkspaceSwitch(
        WhatsappAssistantSession $session,
        User $user,
        string $interactiveId,
        WhatsappCloudClient $client,
        ResolveWorkspacePlan $plans,
    ): void {
        $targetTeamId = (int) Str::after($interactiveId, 'wa_switch:');
        $targetTeam = $this->assistantEnabledTeams($user, $plans)->firstWhere('id', $targetTeamId);

        if (! $targetTeam instanceof Team) {
            $client->sendText($session->wa_id, 'That workspace is not available for WhatsApp Assistant.');

            return;
        }

        $session->update([
            'team_id' => $targetTeam->id,
            'conversation_id' => null,
        ]);

        $client->sendText($session->wa_id, "Switched to *{$targetTeam->name}* with a fresh conversation.");
    }

    private function handleApprovalReply(
        WhatsappAssistantSession $session,
        Team $team,
        User $user,
        Membership $membership,
        string $interactiveId,
        WhatsappCloudClient $client,
        DatabaseConversationStore $store,
        PresentPendingApprovals $presentApprovals,
    ): void {
        $conversationId = $session->conversation_id;
        $pending = is_string($conversationId) && $conversationId !== ''
            ? $store->pendingApprovalsFor($conversationId)
            : [];

        if ($pending === [] || ! is_string($conversationId)) {
            $client->sendText($session->wa_id, 'That pending action is no longer awaiting approval.');

            return;
        }

        $parts = explode(':', $interactiveId, 3);
        $action = $parts[1] ?? '';
        $target = $parts[2] ?? '';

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

        if ($mapped === []) {
            $client->sendText($session->wa_id, 'That pending action is no longer awaiting approval.');

            return;
        }

        $response = (new FarmwellAssistant($team, $user, channel: 'whatsapp', whatsappRecipientWaId: $session->wa_id))
            ->continue($conversationId, as: $membership)
            ->prompt(Decisions::from($mapped), model: $this->assistantModel(), timeout: 65);

        $this->deliverAgentResponse($session, $team, $user, 'Approval decision', $response, $client, $presentApprovals);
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
        DatabaseConversationStore $store,
        PresentPendingApprovals $presentApprovals,
    ): void {
        if (is_string($session->conversation_id) && $session->conversation_id !== '') {
            $pending = $store->pendingApprovalsFor($session->conversation_id);
            if ($pending !== []) {
                $this->sendPendingApprovalButtons(
                    $session->wa_id,
                    $session->conversation_id,
                    $team,
                    $user,
                    $pending,
                    $client,
                    $presentApprovals,
                    'Please approve or decline the pending action before sending a new message:',
                );

                return;
            }
        }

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
            $session->update(['conversation_id' => $response->conversationId]);
        }

        $this->deliverAgentResponse($session, $team, $user, $text, $response, $client, $presentApprovals);
    }

    private function deliverAgentResponse(
        WhatsappAssistantSession $session,
        Team $team,
        User $user,
        string $userPrompt,
        AgentResponse $response,
        WhatsappCloudClient $client,
        PresentPendingApprovals $presentApprovals,
    ): void {
        if ($response->hasPendingApprovals() && is_string($session->conversation_id)) {
            $this->sendPendingApprovalButtons(
                $session->wa_id,
                $session->conversation_id,
                $team,
                $user,
                $response->pendingApprovals->values()->all(),
                $client,
                $presentApprovals,
            );

            return;
        }

        $reply = trim($response->text) !== ''
            ? $response->text
            : 'Done.';

        $formatted = $client->formatForWhatsapp($reply);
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
