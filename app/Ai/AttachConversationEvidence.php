<?php

namespace App\Ai;

use App\Jobs\VerifyEvidenceMediaJob;
use App\Models\Membership;
use App\Models\Team;
use App\Models\User;
use Carbon\CarbonInterface;
use Illuminate\Support\Facades\Storage;
use Illuminate\Support\Str;
use Laravel\Ai\Enums\MessageStatus;
use Laravel\Ai\Models\Conversation;
use Laravel\Ai\Models\ConversationMessage;
use Laravel\Ai\Storage\DatabaseConversationStore;
use Spatie\MediaLibrary\HasMedia;

class AttachConversationEvidence
{
    private const string AttachmentDisk = 'farmwell_private';

    private const int MaxFiles = 5;

    private const int RecentMessageLimit = 10;

    /** @var list<string> */
    private const array AllowedAttachmentTypes = ['stored-image', 'stored-document'];

    /** @var list<string> */
    private const array AllowedExtensions = ['jpg', 'jpeg', 'png', 'webp', 'pdf'];

    /** @var list<string> */
    private const array EvidenceToolNames = [
        'RecordFarmActivityTool',
        'RecordExpenseTool',
        'RecordDailyLogTool',
    ];

    public function __construct(
        private DatabaseConversationStore $conversationStore,
    ) {}

    public function handle(
        Team $team,
        User $user,
        ?string $conversationId,
        HasMedia $model,
        string $collection,
        ?bool $attachEvidence = null,
        ?string $caption = null,
        string $visibility = 'private',
        ?CarbonInterface $capturedOn = null,
    ): int {
        if ($attachEvidence === false || $conversationId === null || trim($conversationId) === '') {
            return 0;
        }

        $membership = Membership::query()
            ->where('team_id', $team->id)
            ->where('user_id', $user->id)
            ->first();

        if (! $membership instanceof Membership) {
            return 0;
        }

        if (! $this->conversationStore->conversationBelongsTo(
            $conversationId,
            Conversation::participantType($membership),
            Conversation::participantKey($membership),
        )) {
            return 0;
        }

        $candidates = $this->resolveCandidateEntries($conversationId, $attachEvidence === true);
        if ($candidates === []) {
            return 0;
        }

        $prefix = "assistant-attachments/{$team->id}/{$membership->id}/";
        $disk = Storage::disk(self::AttachmentDisk);
        $attached = 0;
        $seenPaths = [];

        foreach ($candidates as $entry) {
            if ($attached >= self::MaxFiles) {
                break;
            }

            if (! is_array($entry)) {
                continue;
            }

            $type = is_string($entry['type'] ?? null) ? $entry['type'] : '';
            $path = is_string($entry['path'] ?? null) ? $entry['path'] : '';
            $entryDisk = is_string($entry['disk'] ?? null) ? $entry['disk'] : self::AttachmentDisk;
            $extension = strtolower(pathinfo($path, PATHINFO_EXTENSION));

            if (
                ! in_array($type, self::AllowedAttachmentTypes, true)
                || $entryDisk !== self::AttachmentDisk
                || $path === ''
                || str_contains($path, '..')
                || ! str_starts_with($path, $prefix)
                || ! in_array($extension, self::AllowedExtensions, true)
                || in_array($path, $seenPaths, true)
                || ! $disk->exists($path)
            ) {
                continue;
            }

            $seenPaths[] = $path;

            $rawName = is_string($entry['name'] ?? null) && trim($entry['name']) !== ''
                ? basename(trim($entry['name']))
                : basename($path);
            $stem = trim((string) preg_replace('/[^A-Za-z0-9._-]+/', '-', pathinfo($rawName, PATHINFO_FILENAME)), '.-');
            $stem = $stem !== '' ? Str::limit($stem, 80, '') : pathinfo($path, PATHINFO_FILENAME);
            $safeFileName = "{$stem}.{$extension}";

            $properties = [
                'caption' => $caption,
                'visibility' => $visibility,
                'uploaded_by_id' => $user->id,
            ];

            if ($capturedOn !== null) {
                $properties['captured_on'] = $capturedOn->toDateString();
            }

            $media = $model
                ->addMediaFromDisk($path, self::AttachmentDisk)
                ->preservingOriginal()
                ->usingName($stem)
                ->usingFileName($safeFileName)
                ->withCustomProperties($properties)
                ->toMediaCollection($collection, self::AttachmentDisk);

            if (ClassificationRunner::isSupportedImage($media)) {
                VerifyEvidenceMediaJob::dispatch($media->id)->afterCommit();
            }

            $attached++;
        }

        return $attached;
    }

    /**
     * @return list<mixed>
     */
    private function resolveCandidateEntries(string $conversationId, bool $explicitlyRequested): array
    {
        $messages = ConversationMessage::query()
            ->where('conversation_id', $conversationId)
            ->orderByDesc('id')
            ->limit(self::RecentMessageLimit)
            ->get(['id', 'role', 'status', 'attachments', 'steps']);

        /** @var list<array<mixed>> $batches */
        $batches = [];

        foreach ($messages as $message) {
            if ($message->role === 'assistant') {
                if ($message->status === MessageStatus::Paused) {
                    continue;
                }

                if ($batches !== [] || ! $explicitlyRequested || $this->hasCompletedEvidenceTool($message)) {
                    break;
                }

                continue;
            }

            if ($message->role === 'user') {
                $attachments = is_array($message->attachments) ? $message->attachments : [];
                if ($attachments !== []) {
                    $batches[] = $attachments;
                }
            }
        }

        $entries = [];

        foreach (array_reverse($batches) as $batch) {
            foreach ($batch as $item) {
                $entries[] = $item;
            }
        }

        return $entries;
    }

    private function hasCompletedEvidenceTool(ConversationMessage $message): bool
    {
        foreach ($message->tool_calls as $call) {
            if (
                is_array($call)
                && in_array($call['name'] ?? null, self::EvidenceToolNames, true)
                && ! (bool) ($call['denied'] ?? false)
                && ! (bool) ($call['failed'] ?? false)
            ) {
                return true;
            }
        }

        return false;
    }
}
