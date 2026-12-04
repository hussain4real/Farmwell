<?php

namespace App\Http\Controllers;

use App\Actions\Notifications\NotificationAccess;
use App\Actions\Notifications\PresentWorkspaceNotifications;
use App\Models\Team;
use App\Models\User;
use App\Support\NotificationPreferences;
use App\Support\Toast;
use Illuminate\Http\JsonResponse;
use Illuminate\Http\RedirectResponse;
use Illuminate\Http\Request;
use Inertia\Inertia;
use Inertia\Response;

class WorkspaceNotificationController extends Controller
{
    public function __construct(private PresentWorkspaceNotifications $presenter) {}

    public function index(Request $request, Team $currentTeam): Response
    {
        $user = $request->user();
        assert($user instanceof User);

        $filter = match ($request->query('filter')) {
            'unread' => 'unread',
            'snoozed' => 'snoozed',
            'archived' => 'archived',
            default => 'all',
        };

        $category = $this->resolveCategory($request);

        $query = match ($filter) {
            'snoozed' => NotificationAccess::snoozedInbox($currentTeam, $user),
            'archived' => NotificationAccess::archivedInbox($currentTeam, $user),
            default => NotificationAccess::activeInbox($currentTeam, $user)
                ->when($filter === 'unread', fn ($builder) => $builder->whereNull('read_at')),
        };

        NotificationAccess::filterCategory($query, $category);

        $notices = $query->orderByDesc('id')->paginate(25)->withQueryString();
        $notices->setCollection(collect($this->presenter->handle($currentTeam, $notices->getCollection())));

        return Inertia::render('notifications/Index', [
            'notifications' => $notices,
            'filter' => $filter,
            'category' => $category,
            'counts' => [
                'unread' => $this->unreadCount($currentTeam, $user),
                'snoozed' => NotificationAccess::snoozedInbox($currentTeam, $user)->count(),
                'archived' => NotificationAccess::archivedInbox($currentTeam, $user)->count(),
            ],
            'pausedUntil' => $user->notificationPreferences()->toFrontendArray()['pausedUntil'],
        ]);
    }

    public function count(Request $request, Team $currentTeam): JsonResponse
    {
        $user = $request->user();
        assert($user instanceof User);

        return response()->json(['unreadCount' => $this->unreadCount($currentTeam, $user)])
            ->header('Cache-Control', 'private, no-store');
    }

    public function recent(Request $request, Team $currentTeam): JsonResponse
    {
        $user = $request->user();
        assert($user instanceof User);

        $unreadOnly = $request->query('filter') === 'unread';
        $category = $this->resolveCategory($request);

        $query = NotificationAccess::activeInbox($currentTeam, $user)
            ->when($unreadOnly, fn ($builder) => $builder->whereNull('read_at'));
        NotificationAccess::filterCategory($query, $category);

        $items = $query->orderByDesc('id')->limit(12)->get();

        return response()->json([
            'unreadCount' => $this->unreadCount($currentTeam, $user),
            'notifications' => $this->presenter->handle($currentTeam, $items),
            'pausedUntil' => $user->notificationPreferences()->toFrontendArray()['pausedUntil'],
        ])->header('Cache-Control', 'private, no-store');
    }

    public function open(Request $request, Team $currentTeam, int $notification): RedirectResponse
    {
        $user = $request->user();
        assert($user instanceof User);

        $notice = NotificationAccess::inbox($currentTeam, $user)->findOrFail($notification);

        return redirect()->to(NotificationAccess::destination($currentTeam, $notice));
    }

    public function read(Request $request, Team $currentTeam, int $notification): RedirectResponse
    {
        $user = $request->user();
        assert($user instanceof User);

        $notice = NotificationAccess::inbox($currentTeam, $user)->findOrFail($notification);
        $updates = [];

        if ($notice->read_at === null) {
            $updates['read_at'] = now();
        }

        if ($notice->snoozed_until !== null) {
            $updates['snoozed_until'] = null;
        }

        if ($updates !== []) {
            $notice->update($updates);
        }

        return redirect()->to(NotificationAccess::destination($currentTeam, $notice));
    }

    public function toggleRead(Request $request, Team $currentTeam, int $notification): JsonResponse|RedirectResponse
    {
        $user = $request->user();
        assert($user instanceof User);

        $notice = NotificationAccess::inbox($currentTeam, $user)->findOrFail($notification);
        $readAt = $notice->read_at === null ? now() : null;
        $notice->update(['read_at' => $readAt]);

        if ($request->wantsJson()) {
            return response()->json([
                'unreadCount' => $this->unreadCount($currentTeam, $user),
                'readAt' => $readAt?->toISOString(),
            ]);
        }

        return back();
    }

    public function archive(Request $request, Team $currentTeam, int $notification): JsonResponse|RedirectResponse
    {
        $user = $request->user();
        assert($user instanceof User);

        $notice = NotificationAccess::inbox($currentTeam, $user)->findOrFail($notification);
        $notice->update(['archived_at' => now(), 'snoozed_until' => null]);

        $toast = Toast::info(__('Notification archived.'))
            ->action(__('Undo'), route('notifications.unarchive', [$currentTeam, $notice]), 'post');

        return $this->respondWithToast($request, $currentTeam, $user, $toast);
    }

    public function unarchive(Request $request, Team $currentTeam, int $notification): JsonResponse|RedirectResponse
    {
        $user = $request->user();
        assert($user instanceof User);

        $notice = NotificationAccess::inbox($currentTeam, $user)->findOrFail($notification);
        $notice->update(['archived_at' => null]);

        return $this->respondWithToast($request, $currentTeam, $user, Toast::success(__('Notification restored.')));
    }

    public function snooze(Request $request, Team $currentTeam, int $notification): JsonResponse|RedirectResponse
    {
        $user = $request->user();
        assert($user instanceof User);

        $validated = $request->validate([
            'preset' => ['required', 'string', 'in:1h,3h,tomorrow,next_week'],
        ]);

        $notice = NotificationAccess::inbox($currentTeam, $user)->findOrFail($notification);
        $timezone = $user->notificationPreferences()->timezone();
        $snoozedUntil = NotificationPreferences::resolveSnoozePreset($validated['preset'], $timezone);
        $notice->update(['snoozed_until' => $snoozedUntil, 'archived_at' => null]);

        $toast = Toast::info(__('Notification snoozed.'))
            ->description(__('Will return on :time.', [
                'time' => $snoozedUntil->copy()->setTimezone($timezone)->format('M j, H:i'),
            ]))
            ->action(__('Undo'), route('notifications.unsnooze', [$currentTeam, $notice]), 'post');

        return $this->respondWithToast($request, $currentTeam, $user, $toast);
    }

    public function unsnooze(Request $request, Team $currentTeam, int $notification): JsonResponse|RedirectResponse
    {
        $user = $request->user();
        assert($user instanceof User);

        $notice = NotificationAccess::inbox($currentTeam, $user)->findOrFail($notification);
        $notice->update(['snoozed_until' => null]);

        return $this->respondWithToast($request, $currentTeam, $user, Toast::success(__('Notification moved back to inbox.')));
    }

    public function readAll(Request $request, Team $currentTeam): JsonResponse|RedirectResponse
    {
        $user = $request->user();
        assert($user instanceof User);

        NotificationAccess::activeInbox($currentTeam, $user)->whereNull('read_at')->update(['read_at' => now()]);

        return $this->respondWithToast($request, $currentTeam, $user, Toast::success(__('All notifications marked as read.')));
    }

    private function resolveCategory(Request $request): string
    {
        return match ($request->query('category')) {
            NotificationPreferences::CategoryFinance => NotificationPreferences::CategoryFinance,
            NotificationPreferences::CategoryOperations => NotificationPreferences::CategoryOperations,
            default => 'all',
        };
    }

    private function unreadCount(Team $currentTeam, User $user): int
    {
        return NotificationAccess::activeInbox($currentTeam, $user)->whereNull('read_at')->count();
    }

    private function respondWithToast(Request $request, Team $currentTeam, User $user, Toast $toast): JsonResponse|RedirectResponse
    {
        if ($request->wantsJson()) {
            return response()->json([
                'unreadCount' => $this->unreadCount($currentTeam, $user),
                'toast' => $toast->toArray(),
            ]);
        }

        $toast->flash();

        return back();
    }
}
