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

    /**
     * Resolve the sender identifier from a Meta inbound webhook message (digits-only phone or BSUID).
     *
     * @param  array<string, mixed>  $message
     */
    public static function resolveSenderId(array $message): string
    {
        $from = preg_replace('/\D+/', '', is_string($message['from'] ?? null) ? $message['from'] : '') ?? '';

        if ($from !== '') {
            return $from;
        }

        return is_string($message['from_user_id'] ?? null)
            ? trim($message['from_user_id'])
            : '';
    }

    public function sendText(string $toWaId, string $body): void
    {
        foreach ($this->splitText($body) as $chunk) {
            $this->postMessage([
                'messaging_product' => 'whatsapp',
                'recipient_type' => 'individual',
                ...$this->recipientField($toWaId),
                'type' => 'text',
                'text' => [
                    'preview_url' => false,
                    'body' => $chunk,
                ],
            ]);
        }
    }

    public function sendReaction(string $toWaId, string $messageId, string $emoji): void
    {
        if ($messageId === '' || $emoji === '') {
            return;
        }

        $this->postMessage([
            'messaging_product' => 'whatsapp',
            'recipient_type' => 'individual',
            ...$this->recipientField($toWaId),
            'type' => 'reaction',
            'reaction' => [
                'message_id' => $messageId,
                'emoji' => $emoji,
            ],
        ]);
    }

    /**
     * @param  list<array{id: string, title: string}>  $buttons
     */
    public function sendReplyButtons(
        string $toWaId,
        string $body,
        array $buttons,
        ?string $header = null,
        ?string $footer = null,
    ): void {
        $formattedButtons = array_map(
            fn (array $button): array => [
                'type' => 'reply',
                'reply' => [
                    'id' => $this->sanitizeInlineText($button['id'], 256),
                    'title' => $this->sanitizeInlineText($button['title'], 20),
                ],
            ],
            array_slice($buttons, 0, 3),
        );

        $this->postMessage([
            'messaging_product' => 'whatsapp',
            'recipient_type' => 'individual',
            ...$this->recipientField($toWaId),
            'type' => 'interactive',
            'interactive' => $this->withInteractiveChrome([
                'type' => 'button',
                'body' => ['text' => Str::limit(trim($body), 1021, '...')],
                'action' => ['buttons' => $formattedButtons],
            ], $header, $footer),
        ]);
    }

    /**
     * @param  list<array{id: string, title: string, description?: string}>  $rows
     */
    public function sendListMessage(
        string $toWaId,
        string $body,
        string $buttonLabel,
        string $sectionTitle,
        array $rows,
        ?string $header = null,
        ?string $footer = null,
    ): void {
        $formattedRows = array_map(
            function (array $row): array {
                $description = $this->sanitizeInlineText((string) ($row['description'] ?? ''), 72);

                return [
                    'id' => $this->sanitizeInlineText($row['id'], 200),
                    'title' => $this->sanitizeInlineText($row['title'], 24),
                    ...($description !== '' ? ['description' => $description] : []),
                ];
            },
            array_slice($rows, 0, 10),
        );

        $this->postMessage([
            'messaging_product' => 'whatsapp',
            'recipient_type' => 'individual',
            ...$this->recipientField($toWaId),
            'type' => 'interactive',
            'interactive' => $this->withInteractiveChrome([
                'type' => 'list',
                'body' => ['text' => Str::limit(trim($body), 1021, '...')],
                'action' => [
                    'button' => $this->sanitizeInlineText($buttonLabel, 20),
                    'sections' => [[
                        'title' => $this->sanitizeInlineText($sectionTitle, 24),
                        'rows' => $formattedRows,
                    ]],
                ],
            ], $header, $footer),
        ]);
    }

    public function uploadMedia(string $bytes, string $mimeType, string $filename): string
    {
        $token = (string) config('services.whatsapp_cloud.access_token');
        $phoneNumberId = (string) config('services.whatsapp_cloud.phone_number_id');
        $version = (string) config('services.whatsapp_cloud.api_version', 'v25.0');

        $response = Http::withToken($token)
            ->timeout(30)
            ->attach('file', $bytes, $filename, ['Content-Type' => $mimeType])
            ->post("https://graph.facebook.com/{$version}/{$phoneNumberId}/media", [
                'messaging_product' => 'whatsapp',
                'type' => $mimeType,
            ]);

        if ($response->failed()) {
            throw new RuntimeException('WhatsApp media upload failed with status '.$response->status());
        }

        $mediaId = $response->json('id');
        if (! is_string($mediaId) || $mediaId === '') {
            throw new RuntimeException('WhatsApp media upload did not return a media ID.');
        }

        return $mediaId;
    }

    public function sendDocument(string $toWaId, string $bytes, string $filename, ?string $caption = null): void
    {
        $mediaId = $this->uploadMedia($bytes, 'application/pdf', $filename);

        $document = [
            'id' => $mediaId,
            'filename' => $filename,
        ];

        if ($caption !== null && trim($caption) !== '') {
            $document['caption'] = Str::limit(trim($caption), 1021, '...');
        }

        $this->postMessage([
            'messaging_product' => 'whatsapp',
            'recipient_type' => 'individual',
            ...$this->recipientField($toWaId),
            'type' => 'document',
            'document' => $document,
        ]);
    }

    /**
     * @param  list<string>  $bodyParameters
     */
    public function sendTemplate(
        string $toWaId,
        string $templateName,
        string $languageCode = 'en',
        array $bodyParameters = [],
    ): void {
        $template = [
            'name' => $templateName,
            'language' => ['code' => $languageCode],
        ];

        if ($bodyParameters !== []) {
            $template['components'] = [[
                'type' => 'body',
                'parameters' => array_map(
                    fn (string $parameter): array => [
                        'type' => 'text',
                        'text' => $this->sanitizeInlineText($parameter, 1024),
                    ],
                    $bodyParameters,
                ),
            ]];
        }

        $this->postMessage([
            'messaging_product' => 'whatsapp',
            'recipient_type' => 'individual',
            ...$this->recipientField($toWaId),
            'type' => 'template',
            'template' => $template,
        ]);
    }

    public function formatForWhatsapp(string $text): string
    {
        $segments = preg_split('/(```[\s\S]*?```)/', $text, -1, PREG_SPLIT_DELIM_CAPTURE) ?: [$text];

        $formatted = array_map(static function (string $segment): string {
            if (str_starts_with($segment, '```') && str_ends_with($segment, '```')) {
                return str_replace('₦', 'NGN ', $segment);
            }

            $converted = (string) preg_replace('/^#{1,6}\s+(.+)$/m', '*$1*', $segment);
            $converted = (string) preg_replace('/\*\*(.+?)\*\*/', '*$1*', $converted);

            return (string) preg_replace('/`(₦[^`\n]+)`/u', '*$1*', $converted);
        }, $segments);

        return implode('', $formatted);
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
     * @param  array<string, mixed>  $interactive
     * @return array<string, mixed>
     */
    private function withInteractiveChrome(array $interactive, ?string $header, ?string $footer): array
    {
        if ($header !== null) {
            $cleanHeader = $this->sanitizeInlineText($header, 60);
            if ($cleanHeader !== '') {
                $interactive['header'] = [
                    'type' => 'text',
                    'text' => $cleanHeader,
                ];
            }
        }

        if ($footer !== null) {
            $cleanFooter = $this->sanitizeInlineText($footer, 60);
            if ($cleanFooter !== '') {
                $interactive['footer'] = [
                    'text' => $cleanFooter,
                ];
            }
        }

        return $interactive;
    }

    /**
     * @return array{to: string}|array{recipient: string}
     */
    private function recipientField(string $toWaId): array
    {
        return ctype_digit($toWaId)
            ? ['to' => $toWaId]
            : ['recipient' => $toWaId];
    }

    private function sanitizeInlineText(string $text, int $maxLength): string
    {
        $normalized = trim((string) preg_replace('/\s+/', ' ', $text));

        return trim(Str::limit($normalized, $maxLength, ''));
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
            $errorCode = $response->json('error.code');
            $errorMessage = $response->json('error.message');
            $errorDetails = $response->json('error.error_data.details');
            $parts = array_filter([
                is_string($errorMessage) && $errorMessage !== '' ? $errorMessage : null,
                is_string($errorDetails) && $errorDetails !== '' ? $errorDetails : null,
            ]);
            $suffix = $parts !== [] ? ': '.implode(' — ', $parts) : '';

            throw new RuntimeException(
                'WhatsApp Cloud API request failed with status '.$response->status().$suffix,
                is_int($errorCode) ? $errorCode : 0,
            );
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
