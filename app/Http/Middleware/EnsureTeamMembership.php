<?php

namespace App\Http\Middleware;

use App\Actions\Audit\RecordAuditEvent;
use App\Enums\TeamRole;
use App\Models\Team;
use App\Models\User;
use App\Support\PlatformAccess;
use Closure;
use Illuminate\Http\Request;
use Inertia\Support\Header;
use Symfony\Component\HttpFoundation\Response;

class EnsureTeamMembership
{
    public const array ReadOptimizedRoutes = ['dashboard', 'finance.budgets.index', 'field-diary.index'];

    /**
     * Handle an incoming request.
     *
     * @param  Closure(Request): (Response)  $next
     */
    public function handle(Request $request, Closure $next, ?string $minimumRole = null): Response
    {
        [$user, $team] = [$request->user(), $this->team($request)];

        abort_if(! $user || ! $team, 403);

        if (app(PlatformAccess::class)->enterRequest($request, $team, app(RecordAuditEvent::class))) {
            return $next($request);
        }
        $optimizedRead = $request->routeIs(...self::ReadOptimizedRoutes);

        if ($optimizedRead) {
            $user->loadWorkspaceMemberships();
            abort_unless($user->teamRole($team) !== null && ! $team->trashed(), 403);

            $team->loadMissing('settings');
        } else {
            abort_unless($user->belongsToTeam($team), 403);
        }

        $this->ensureTeamMemberHasRequiredRole($user, $team, $minimumRole);
        $user->activatePermissionsTeam($team);

        if ($optimizedRead && $request->hasHeader(Header::PARTIAL_COMPONENT)) {
            $user->setRelation('currentTeam', $team);
        } elseif ($request->route('current_team') && ! $request->routeIs('notifications.count') && ! $user->isCurrentTeam($team)) {
            $user->switchTeam($team);
        }

        return $next($request);
    }

    /**
     * Ensure the given user has at least the given role, if applicable.
     */
    protected function ensureTeamMemberHasRequiredRole(User $user, Team $team, ?string $minimumRole): void
    {
        if ($minimumRole === null) {
            return;
        }

        $role = $user->teamRole($team);

        $requiredRole = TeamRole::tryFrom($minimumRole);

        abort_if(
            $requiredRole === null ||
            $role === null ||
            ! $role->isAtLeast($requiredRole),
            403,
        );
    }

    /**
     * Get the team associated with the request.
     */
    protected function team(Request $request): ?Team
    {
        $team = $request->route('current_team') ?? $request->route('team');

        if (is_string($team)) {
            $team = Team::where('slug', $team)->first();
        }

        return $team;
    }
}
