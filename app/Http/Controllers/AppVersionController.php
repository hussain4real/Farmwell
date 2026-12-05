<?php

namespace App\Http\Controllers;

use App\Http\Middleware\HandleInertiaRequests;
use Illuminate\Http\JsonResponse;
use Illuminate\Http\Request;

class AppVersionController extends Controller
{
    public function __construct(public HandleInertiaRequests $inertiaRequests) {}

    /**
     * Return the active frontend asset version without HTTP caching.
     */
    public function __invoke(Request $request): JsonResponse
    {
        return response()
            ->json([
                'version' => $this->inertiaRequests->version($request),
            ])
            ->header('Cache-Control', 'no-store, no-cache, must-revalidate, max-age=0');
    }
}
