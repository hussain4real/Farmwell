<?php

use App\Http\Middleware\EnsurePilotPhoneAccess;
use App\Http\Middleware\EnsurePlatformImpersonationValid;
use App\Http\Middleware\HandleAppearance;
use App\Http\Middleware\HandleInertiaRequests;
use App\Http\Middleware\SetTeamUrlDefaults;
use App\Http\Middleware\SignalQueuedWork;
use App\Http\Middleware\StartFarmwellSession;
use App\Models\User;
use Illuminate\Foundation\Application;
use Illuminate\Foundation\Configuration\Exceptions;
use Illuminate\Foundation\Configuration\Middleware;
use Illuminate\Http\Middleware\AddLinkHeadersForPreloadedAssets;
use Illuminate\Http\Request;
use Illuminate\Session\Middleware\StartSession;
use Illuminate\Support\Facades\Route;
use Illuminate\Support\Str;
use Illuminate\Validation\ValidationException;
use Spatie\Permission\Middleware\PermissionMiddleware;
use Spatie\Permission\Middleware\RoleMiddleware;
use Spatie\Permission\Middleware\RoleOrPermissionMiddleware;
use Symfony\Component\HttpFoundation\Response as SymfonyResponse;

return Application::configure(basePath: dirname(__DIR__))
    ->withRouting(
        web: __DIR__.'/../routes/web.php',
        commands: __DIR__.'/../routes/console.php',
        health: '/up',
        then: function (): void {
            Route::group([], base_path('routes/webhooks.php'));
        },
    )
    ->withMiddleware(function (Middleware $middleware): void {
        $middleware->trustProxies(
            headers: Request::HEADER_X_FORWARDED_FOR | Request::HEADER_X_FORWARDED_HOST | Request::HEADER_X_FORWARDED_PROTO,
        );
        $middleware->encryptCookies(except: ['appearance', 'sidebar_state']);
        $middleware->append(SignalQueuedWork::class);

        $middleware->redirectUsersTo(function (Request $request): string {
            $user = $request->user();
            abort_unless($user instanceof User, 403);

            $team = $user->currentTeam ?? $user->personalTeam();
            abort_unless($team, 403);

            $route = $user->can('viewInvestorPortal', $team) && $user->cannot('viewFieldWork', $team)
                ? 'investor-portal.index'
                : 'dashboard';

            return route($route, ['current_team' => $team]);
        });

        $middleware->web(append: [
            EnsurePilotPhoneAccess::class,
            EnsurePlatformImpersonationValid::class,
            HandleAppearance::class,
            HandleInertiaRequests::class,
            AddLinkHeadersForPreloadedAssets::class,
            SetTeamUrlDefaults::class,
        ], replace: [StartSession::class => StartFarmwellSession::class]);

        $middleware->alias([
            'permission' => PermissionMiddleware::class,
            'role' => RoleMiddleware::class,
            'role_or_permission' => RoleOrPermissionMiddleware::class,
        ]);
    })
    ->withExceptions(function (Exceptions $exceptions): void {
        $exceptions->dontFlash(['otp', 'endpoint', 'keys']);
        $exceptions->shouldRenderJsonWhen(
            fn (Request $request, Throwable $exception): bool => $request->is('api/*')
                || $request->is('webhooks/*')
                || ($request->routeIs('settings.notifications.subscribe', 'settings.notifications.unsubscribe', 'notifications.count') && $request->expectsJson())
                || ($request->routeIs('assistant.messages.store', 'assistant.approvals.store', 'assistant.suggestions.index', 'assistant.conversations.destroy') && $request->acceptsJson())
                || ($request->routeIs('assistant.index') && $request->expectsJson() && $request->header('X-Inertia') === null)
                || ($exception instanceof ValidationException && $request->routeIs('login.store') && $request->wantsJson()),
        );
        $exceptions->respond(function (SymfonyResponse $response, Throwable $exception, Request $request): SymfonyResponse {
            if ($response->getStatusCode() >= 500 && $request->headers->get('X-Farmwell-Internal-Diagnostics') === '1') {
                $message = trim((string) preg_replace(
                    ['/\s+/', '/\b(?:postgres(?:ql)?|pgsql):\/\/[^\s]+/i', '/password=\S+/i'],
                    [' ', '[redacted-db-url]', 'password=[redacted]'],
                    $exception->getMessage(),
                ));
                $response->headers->set(
                    'X-Farmwell-Error',
                    sprintf('%s at %s:%d: %s', $exception::class, basename($exception->getFile()), $exception->getLine(), Str::limit($message, 180)),
                );
            }

            return $response;
        });
    })->create();
