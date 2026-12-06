<?php

namespace App\Actions\Finance;

use App\Ai\ClassificationRunner;
use App\Jobs\VerifyEvidenceMediaJob;
use App\Models\User;
use Illuminate\Http\UploadedFile;
use Spatie\MediaLibrary\HasMedia;

class AttachFinanceEvidence
{
    /**
     * Attach private finance evidence files to a media-library model.
     *
     * @param  array<int, UploadedFile>  $files
     */
    public function handle(
        HasMedia $model,
        array $files,
        string $collection,
        ?User $uploader,
        ?string $caption = null,
    ): void {
        foreach ($files as $file) {
            $media = $model
                ->addMedia($file)
                ->withCustomProperties([
                    'caption' => $caption,
                    'visibility' => 'private',
                    'uploaded_by_id' => $uploader?->id,
                ])
                ->toMediaCollection($collection, 'farmwell_private');

            if (ClassificationRunner::isSupportedImage($media)) {
                VerifyEvidenceMediaJob::dispatch($media->id)->afterCommit();
            }
        }
    }
}
