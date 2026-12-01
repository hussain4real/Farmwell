<?php

namespace App\Ai;

use App\Http\Middleware\EnsurePilotPhoneAccess;
use App\Models\Team;
use App\Models\User;
use Illuminate\Auth\Access\AuthorizationException;
use Illuminate\Database\Eloquent\ModelNotFoundException;
use Illuminate\Http\JsonResponse;
use Illuminate\Http\RedirectResponse;
use Illuminate\Http\Request;
use Illuminate\Pipeline\Pipeline;
use Illuminate\Routing\Router;
use Illuminate\Support\Facades\Facade;
use Illuminate\Validation\ValidationException;
use Inertia\Support\Header;
use Symfony\Component\HttpFoundation\Response;
use Symfony\Component\HttpKernel\Exception\HttpExceptionInterface;

class RunWorkspaceToolRoute
{
    public function __construct(private Router $router) {}

    /**
     * Run an explicitly registered workspace operation using its browser controller and middleware.
     *
     * @param  array<string, mixed>  $arguments
     * @param  array<string, string>  $fixedParameters
     * @param  list<string>  $props
     * @return array<string, mixed>
     */
    public function handle(
        Team $team,
        User $user,
        string $name,
        array $arguments,
        array $fixedParameters = [],
        ?string $component = null,
        array $props = [],
    ): array {
        $outerRequest = request();
        $workspace = $outerRequest->route('current_team');

        if (! $outerRequest->user()?->is($user) || $outerRequest->attributes->has('platform_access_team')
            || ! $workspace instanceof Team || ! $team->is($workspace)
            || ! $outerRequest->hasSession() || ! $user->belongsToTeam($team)) {
            return ['error' => 'You do not have access to this workspace.'];
        }

        $route = clone $this->router->getRoutes()->getByName($name);
        $method = $route->methods()[0];
        $routeParameters = [];

        foreach ($route->parameterNames() as $parameter) {
            if (in_array($parameter, ['current_team', 'team'], true)) {
                $routeParameters[$parameter] = $team;
            } elseif (isset($fixedParameters[$parameter])) {
                $routeParameters[$parameter] = $fixedParameters[$parameter];
            } else {
                $field = $this->argumentName($parameter);
                $value = $arguments[$field] ?? null;
                $pattern = $parameter === 'invitation' ? '/^[a-zA-Z0-9_-]{1,128}$/D' : '/^[1-9][0-9]*$/D';
                if ((! is_string($value) && ! is_int($value)) || ! preg_match($pattern, (string) $value)) {
                    return ['error' => 'A valid '.$field.' is required.'];
                }

                $routeParameters[$parameter] = $value;
                unset($arguments[$field]);
            }
        }

        $uri = route($name, $routeParameters, absolute: false);
        $request = Request::create($outerRequest->getSchemeAndHttpHost().$uri, $method, $arguments, server: [
            'REMOTE_ADDR' => $outerRequest->ip(),
            'HTTP_ACCEPT' => 'application/json',
        ]);
        $request->setLaravelSession($outerRequest->session());
        $request->setUserResolver(fn () => $user);
        $request->setRouteResolver(fn () => $route);
        $route->bind($request)->setContainer(app())->setRouter($this->router);

        foreach ($routeParameters as $parameter => $value) {
            if ($value instanceof Team) {
                $route->setParameter($parameter, $value);
            }
        }

        if ($component !== null) {
            $request->attributes->set('farmwell_assistant_query', true);
            $request->headers->set(Header::INERTIA, 'true');
            $request->headers->set(Header::PARTIAL_COMPONENT, $component);
            $request->headers->set(Header::PARTIAL_ONLY, implode(',', $props));
        } else {
            $request->attributes->set('farmwell_assistant_write', true);
        }

        try {
            $this->bindRequest($request);
            $this->router->substituteBindings($route);
            $this->router->substituteImplicitBindings($route);

            // The Assistant request already ran browser transport middleware. Keep route policies and throttles.
            $middleware = array_values(array_diff($this->router->gatherRouteMiddleware($route), $this->router->resolveMiddleware(['web'])));
            $handled = false;
            $response = app(Pipeline::class)->send($request)
                ->through([EnsurePilotPhoneAccess::class, ...$middleware])
                ->then(function (Request $request) use ($route, &$handled): Response {
                    $response = Router::toResponse($request, $route->run());
                    $handled = true;

                    return $response;
                });

            if ($component !== null && $response instanceof JsonResponse && $response->isSuccessful()) {
                $page = $response->getData(true);

                if (($page['component'] ?? null) === $component && is_array($page['props'] ?? null)) {
                    return ['url' => $uri, 'data' => array_intersect_key($page['props'], array_flip($props))];
                }
            }

            if ($handled && $component === null && ($response->isSuccessful() || $response instanceof RedirectResponse)) {
                $result = ['saved' => true];
                $savedRecord = $request->attributes->get('farmwell_assistant_saved_record');
                if (is_array($savedRecord)) {
                    $result['saved_record'] = $savedRecord;
                }

                if ($name === 'teams.update') {
                    $previousSlug = $team->slug;
                    $team->refresh();
                    if ($team->slug !== $previousSlug) {
                        $result['workspace_redirect'] = route('teams.edit', ['team' => $team], absolute: false);
                    }
                }

                if ($response instanceof RedirectResponse) {
                    $target = $response->getTargetUrl();
                    $origin = $outerRequest->getSchemeAndHttpHost();
                    if (str_starts_with($target, $origin.'/')) {
                        $result['url'] = substr($target, strlen($origin));
                    }
                }

                return $result;
            }

            return ['error' => 'The operation could not be completed.'];
        } catch (ValidationException $exception) {
            return ['error' => 'Please check the form fields.', 'fields' => $exception->errors()];
        } catch (AuthorizationException|ModelNotFoundException) {
            return ['error' => 'The record is unavailable or you do not have permission.'];
        } catch (HttpExceptionInterface $exception) {
            return match ($exception->getStatusCode()) {
                403, 404 => ['error' => 'The record is unavailable or you do not have permission.'],
                429 => ['error' => 'Too many requests. Try again shortly.'],
                default => throw $exception,
            };
        } finally {
            $this->bindRequest($outerRequest);
        }
    }

    private function argumentName(string $parameter): string
    {
        return match ($parameter) {
            'invitation' => 'invitation_code',
            'line' => 'budget_line_id',
            'user' => 'member_id',
            default => $parameter.'_id',
        };
    }

    private function bindRequest(Request $request): void
    {
        app()->instance('request', $request);
        Facade::clearResolvedInstance('request');
    }
}
