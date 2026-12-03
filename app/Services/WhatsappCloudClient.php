<?php

namespace App\Services;

use Illuminate\Support\Facades\Http;
use Illuminate\Support\Facades\Storage;
use Illuminate\Support\Str;
use RuntimeException;
use Throwable;

class WhatsappCloudClient
{
    private const int MaxMediaBytes = 10_485_760;

    private const int MaxTextChunkLength = 3_800;

    /**
     * @var array<string, array{ext: string, kind: 'image'|'document'|'audio'}>
     */
    private const array AllowedMimeMap = [
        'image/jpeg' => ['ext' => 'jpg', 'kind' => 'image'],
        'image/png' => ['ext' => 'png', 'kind' => 'image'],
        'image/webp' => ['ext' => 'webp', 'kind' => 'image'],
        'application/pdf' => ['ext' => 'pdf', 'kind' => 'document'],
        'text/csv' => ['ext' => 'csv', 'kind' => 'document'],
        'text/plain' => ['ext' => 'txt', 'kind' => 'document'],
        'audio/ogg' => ['ext' => 'ogg', 'kind' => 'audio'],
        'audio/mpeg' => ['ext' => 'mp3', 'kind' => 'audio'],
        'audio/mp4' => ['ext' => 'm4a', 'kind' => 'audio'],
        'audio/aac' => ['ext' => 'aac', 'kind' => 'audio'],
    ];

    public function sendText(string $toWaId, string $body): void
    {
        foreach ($this->splitText($body) as $chunk) {
            $this->postMessage([
                'messaging_product' => 'whatsapp',
                'recipient_type' => 'individual',
                'to' => $toWaId,
                'type' => 'text',
                'text' => [
                    'preview_url' => false,
                    'body' => $chunk,
                ],
            ]);
        }
    }

    /**
     * @param  list<array{id: string, title: string}>  $buttons
     */
    public function sendReplyButtons(string $toWaId, string $body, array $buttons): void
    {
        $formattedButtons = array_map(
            static fn (array $button): array => [
                'type' => 'reply',
                'reply' => [
                    'id' => $button['id'],
                    'title' => Str::limit($button['title'], 20, ''),
                ],
            ],
            array_slice($buttons, 0, 3),
        );

        $this->postMessage([
            'messaging_product' => 'whatsapp',
            'recipient_type' => 'individual',
            'to' => $toWaId,
            'type' => 'interactive',
            'interactive' => [
                'type' => 'button',
                'body' => ['text' => Str::limit(trim($body), 1024, '...')],
                'action' => ['buttons' => $formattedButtons],
            ],
        ]);
    }

    /**
     * @param  list<array{id: string, title: string, description?: string}>  $rows
     */
    public function sendListMessage(string $toWaId, string $body, string $buttonLabel, string $sectionTitle, array $rows): void
    {
        $formattedRows = array_map(
            static fn (array $row): array => [
                'id' => $row['id'],
                'title' => Str::limit($row['title'], 24, ''),
                ...(isset($row['description']) && $row['description'] !== '' ? ['description' => Str::limit($row['description'], 72, '')] : []),
            ],
            array_slice($rows, 0, 10),
        );

        $this->postMessage([
            'messaging_product' => 'whatsapp',
            'recipient_type' => 'individual',
            'to' => $toWaId,
            'type' => 'interactive',
            'interactive' => [
                'type' => 'list',
                'body' => ['text' => Str::limit(trim($body), 1024, '...')],
                'action' => [
                    'button' => Str::limit($buttonLabel, 20, ''),
                    'sections' => [[
                        'title' => Str::limit($sectionTitle, 24, ''),
                        'rows' => $formattedRows,
                    ]],
                ],
            ],
        ]);
    }

    public function markAsRead(string $wamid): void
    {
        try {
            $this->postMessage([
                'messaging_product' => 'whatsapp',
                'status' => 'read',
                'message_id' => $wamid,
            ]);
        } catch (Throwable) {
            // Read receipts are best-effort and must not block message processing.
        }
    }

    /**
     * @return array{path: string, mime: string, kind: 'image'|'document'|'audio', name: string}|null
     */
    public function downloadMedia(string $mediaId, int $teamId, int $membershipId, ?string $preferredName = null): ?array
    {
        $token = (string) config('services.whatsapp_cloud.access_token');
        $version = (string) config('services.whatsapp_cloud.api_version', 'v25.0');

        $metaResponse = Http::withToken($token)
            ->timeout(15)
            ->get("https://graph.facebook.com/{$version}/{$mediaId}");

        if ($metaResponse->failed()) {
            throw new RuntimeException('Failed to fetch WhatsApp media metadata.');
        }

        $url = $metaResponse->json('url');
        $rawMime = (string) $metaResponse->json('mime_type', '');
        $mime = strtolower(trim(explode(';', $rawMime)[0]));
        $declaredSize = $metaResponse->json('file_size');

        if (! is_string($url) || $url === '' || ! isset(self::AllowedMimeMap[$mime])) {
            return null;
        }

        if (is_int($declaredSize) && $declaredSize > self::MaxMediaBytes) {
            return null;
        }

        $binaryResponse = Http::withToken($token)
            ->timeout(30)
            ->get($url);

        if ($binaryResponse->failed()) {
            throw new RuntimeException('Failed to download WhatsApp media bytes.');
        }

        $bytes = $binaryResponse->body();
        if (strlen($bytes) > self::MaxMediaBytes) {
            return null;
        }

        $spec = self::AllowedMimeMap[$mime];
        $filename = Str::uuid7()->toString().'.'.$spec['ext'];
        $path = "assistant-attachments/{$teamId}/{$membershipId}/{$filename}";

        Storage::disk('farmwell_private')->put($path, $bytes);

        return [
            'path' => $path,
            'mime' => $mime,
            'kind' => $spec['kind'],
            'name' => $preferredName !== null && $preferredName !== '' ? $preferredName : $filename,
        ];
    }

    /**
     * @param  array<string, mixed>  $payload
     */
    private function postMessage(array $payload): void
    {
        $token = (string) config('services.whatsapp_cloud.access_token');
        $phoneNumberId = (string) config('services.whatsapp_cloud.phone_number_id');
        $version = (string) config('services.whatsapp_cloud.api_version', 'v25.0');

        $response = Http::withToken($token)
            ->timeout(15)
            ->post("https://graph.facebook.com/{$version}/{$phoneNumberId}/messages", $payload);

        if ($response->failed()) {
            throw new RuntimeException('WhatsApp Cloud API request failed with status '.$response->status());
        }
    }

    /**
     * @return list<string>
     */
    private function splitText(string $text): array
    {
        $remaining = trim($text);
        if ($remaining === '') {
            return [];
        }

        $chunks = [];

        while (mb_strlen($remaining) > self::MaxTextChunkLength) {
            $slice = mb_substr($remaining, 0, self::MaxTextChunkLength);
            $splitAt = max(
                (int) mb_strrpos($slice, "\n\n"),
                (int) mb_strrpos($slice, "\n"),
                (int) mb_strrpos($slice, ' '),
            );

            $cut = $splitAt > 500 ? $splitAt : self::MaxTextChunkLength;
            $chunks[] = rtrim(mb_substr($remaining, 0, $cut));
            $remaining = ltrim(mb_substr($remaining, $cut));
        }

        if ($remaining !== '') {
            $chunks[] = $remaining;
        }

        return $chunks;
    }
}
