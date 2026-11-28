<?php

namespace App\Http\Controllers;

use App\Actions\Notifications\NotificationAccess;
use App\Models\Team;
use App\Models\WorkspaceNotification;
use Illuminate\Http\JsonResponse;
use Illuminate\Http\RedirectResponse;
use Illuminate\Http\Request;
use Inertia\Inertia;
use Inertia\Response;

class WorkspaceNotificationController extends Controller
{
    public function index(Request $request, Team $currentTeam): Response
    {
        $unread = $request->query('filter') === 'unread';
        $notices = NotificationAccess::inbox($currentTeam, $request->user())
            ->when($unread, fn ($query) => $query->whereNull('read_at'))
            ->orderByDesc('id')->paginate(25)->withQueryString()
            ->through(fn (WorkspaceNotification $notice): array => [
                'id' => $notice->id,
                'title' => NotificationAccess::title($notice->kind).($notice->kind === 'operations.digest' ? '' : ' (#'.$notice->subject_id.')'),
                'createdAt' => $notice->created_at?->toISOString(),
                'readAt' => $notice->read_at?->toISOString(),
            ]);

        return Inertia::render('notifications/Index', ['notifications' => $notices, 'filter' => $unread ? 'unread' : 'all']);
    }

    public function count(Request $request, Team $currentTeam): JsonResponse
    {
        return response()->json(['unreadCount' => NotificationAccess::inbox($currentTeam, $request->user())->whereNull('read_at')->count()])
            ->header('Cache-Control', 'private, no-store');
    }

    public function open(Request $request, Team $currentTeam, int $notification): RedirectResponse
    {
        $notice = NotificationAccess::inbox($currentTeam, $request->user())->findOrFail($notification);

        return redirect()->to(NotificationAccess::destination($currentTeam, $notice));
    }

    public function read(Request $request, Team $currentTeam, int $notification): RedirectResponse
    {
        $notice = NotificationAccess::inbox($currentTeam, $request->user())->findOrFail($notification);
        if ($notice->read_at === null) {
            $notice->update(['read_at' => now()]);
        }

        return redirect()->to(NotificationAccess::destination($currentTeam, $notice));
    }

    public function readAll(Request $request, Team $currentTeam): RedirectResponse
    {
        NotificationAccess::inbox($currentTeam, $request->user())->whereNull('read_at')->update(['read_at' => now()]);

        return back();
    }
}
