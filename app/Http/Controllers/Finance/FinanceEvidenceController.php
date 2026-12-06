<?php

namespace App\Http\Controllers\Finance;

use App\Actions\Media\RenderMediaVariant;
use App\Ai\ClassificationRunner;
use App\Http\Controllers\Controller;
use App\Jobs\VerifyEvidenceMediaJob;
use App\Models\FarmActivity;
use App\Models\Team;
use Illuminate\Database\Eloquent\Model;
use Illuminate\Http\RedirectResponse;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\Gate;
use Illuminate\Validation\ValidationException;
use Inertia\Inertia;
use Spatie\MediaLibrary\MediaCollections\Models\Media;
use Symfony\Component\HttpFoundation\Response;

class FinanceEvidenceController extends Controller
{
    public function show(Request $request, Team $currentTeam, Media $media, RenderMediaVariant $renderVariant): Response
    {
        Gate::authorize('viewFinance', $currentTeam);

        $subject = $media->model;

        abort_if(! $subject instanceof Model, 404);
        abort_unless((int) $subject->getAttribute('team_id') === $currentTeam->id, 404);

        if ($request->boolean('thumb') || $request->boolean('preview')) {
            abort_unless(in_array($media->mime_type, FarmActivity::InvestorPhotoMimeTypes, true), 404);

            return $renderVariant->toResponse(
                $request,
                $media,
                $request->boolean('thumb') ? RenderMediaVariant::VariantThumb : RenderMediaVariant::VariantPreview,
            );
        }

        return $media->toResponse($request);
    }

    public function reverify(Request $request, Team $currentTeam, Media $media): RedirectResponse
    {
        Gate::authorize('manageFinance', $currentTeam);

        $subject = $media->model;

        abort_if(! $subject instanceof Model, 404);
        abort_unless((int) $subject->getAttribute('team_id') === $currentTeam->id, 404);

        if (! ClassificationRunner::isSupportedImage($media)) {
            throw ValidationException::withMessages([
                'media' => __('Only supported image evidence can be re-verified.'),
            ]);
        }

        VerifyEvidenceMediaJob::dispatch($media->id)->afterCommit();

        Inertia::flash('toast', ['type' => 'success', 'message' => __('Evidence verification queued.')]);

        return back();
    }
}
