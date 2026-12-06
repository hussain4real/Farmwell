<?php

namespace App\Ai;

use App\Enums\AiUsageFeature;
use App\Listeners\RecordAiUsage;
use Illuminate\Support\Facades\Storage;
use Laravel\Ai\Classification;
use Laravel\Ai\Files\Image;
use Laravel\Ai\Files\StoredImage;
use Laravel\Ai\PendingResponses\PendingClassification;
use Laravel\Ai\Responses\ClassificationResponse;
use Spatie\MediaLibrary\MediaCollections\Models\Media;
use Throwable;

class ClassificationRunner
{
    /** @var list<string> */
    public const array SupportedImageMimeTypes = [
        'image/jpeg',
        'image/png',
        'image/gif',
        'image/webp',
        'image/heic',
        'image/heif',
        'image/bmp',
        'image/tiff',
    ];

    public function __construct(
        private RecordAiUsage $usage,
    ) {}

    public function isEnabled(): bool
    {
        return Classification::isFaked() || (bool) config('ai.classification.enabled', true);
    }

    public static function isSupportedImage(Media $media): bool
    {
        return in_array(strtolower((string) $media->mime_type), self::SupportedImageMimeTypes, true);
    }

    public static function imageAttachmentFor(Media $media): ?StoredImage
    {
        if (! self::isSupportedImage($media)) {
            return null;
        }

        $path = $media->getPathRelativeToRoot();
        if ($path === '' || ! Storage::disk($media->disk)->exists($path)) {
            return null;
        }

        return Image::fromStorage($path, $media->disk)->as($media->file_name);
    }

    /**
     * Execute a classification request with usage tracking and fail-open error handling.
     *
     * @param  array<string, mixed>  $metadata
     */
    public function run(
        PendingClassification $classification,
        AiUsageFeature $feature,
        ?int $teamId = null,
        ?int $userId = null,
        string $classifierClass = '',
        array $metadata = [],
        ?int $timeout = null,
    ): ?ClassificationResponse {
        if (! $this->isEnabled()) {
            return null;
        }

        $configuredTimeout = max(1, (int) config('ai.classification.timeout', 10));
        $effectiveTimeout = $timeout !== null ? max(1, $timeout) : $configuredTimeout;
        $configuredModel = config('ai.classification.model');
        $model = is_string($configuredModel) && trim($configuredModel) !== '' ? trim($configuredModel) : null;

        $this->usage->pushClassificationContext(
            feature: $feature,
            teamId: $teamId,
            userId: $userId,
            classifierClass: $classifierClass,
            metadata: $metadata,
        );

        try {
            return $classification
                ->timeout($effectiveTimeout)
                ->classify(model: $model);
        } catch (Throwable $exception) {
            report($exception);

            return null;
        } finally {
            $this->usage->popClassificationContext();
        }
    }
}
