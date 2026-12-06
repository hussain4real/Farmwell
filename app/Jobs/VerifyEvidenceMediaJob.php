<?php

namespace App\Jobs;

use App\Ai\Classifiers\VerifyEvidenceMedia;
use Illuminate\Contracts\Queue\ShouldQueue;
use Illuminate\Foundation\Queue\Queueable;
use Spatie\MediaLibrary\MediaCollections\Models\Media;

class VerifyEvidenceMediaJob implements ShouldQueue
{
    use Queueable;

    public int $tries = 1;

    public int $timeout = 30;

    public function __construct(public int $mediaId) {}

    public function handle(VerifyEvidenceMedia $verifier): void
    {
        $media = Media::query()->find($this->mediaId);
        if (! $media instanceof Media) {
            return;
        }

        $verifier->handle($media);
    }
}
