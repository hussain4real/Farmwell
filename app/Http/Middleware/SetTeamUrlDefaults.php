<?php

namespace App\Http\Middleware;

use App\Models\Team;
use App\Models\User;
use Closure;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\URL;
use Symfony\Component\HttpFoundation\Response;

class SetTeamUrlDefaults
{
    /**
     * Set the default URL parameters for team-based routes.
     *
     * @param  Closure(Request): (Response)  $next
     */
    public function handle(Request $request, Closure $next): Response
    {
        $user = $request->user();
        $routeTeam = $request->route('current_team');

        if ($user instanceof User && $routeTeam instanceof Team && $user->isCurrentTeam($routeTeam)
            && $request->routeIs(...EnsureTeamMembership::ReadOptimizedRoutes)) {
            $user->setRelation('currentTeam', $routeTeam);
        }

        if ($user instanceof User && $currentTeam = $user->currentTeam) {
            $user->activatePermissionsTeam($currentTeam);

            URL::defaults([
                'current_team' => $currentTeam->slug,
                'team' => $currentTeam->slug,
            ]);
        }

        return $next($request);
    }
}
