<?php

namespace App\Http\Middleware;

use Closure;
use DateTimeInterface;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\DB;
use Symfony\Component\HttpFoundation\Response;
use Symfony\Component\HttpFoundation\StreamedResponse;

class SignalQueuedWork
{
    public const string Attribute = 'farmwell.queued_work';

    public const string Header = 'X-Farmwell-Wake-Queue';

    private const string Deadline = 'farmwell.notification_due_at';

    public static function notifyAt(DateTimeInterface $dueAt): void
    {
        $request = request();
        DB::afterCommit(fn () => $request->attributes->set(
            self::Deadline,
            min($dueAt->getTimestamp(), $request->attributes->getInt(self::Deadline, PHP_INT_MAX)),
        ));
    }

    public static function afterCommit(?string $connection = null): void
    {
        $request = request();
        DB::connection($connection)->afterCommit(fn () => $request->attributes->set(self::Attribute, true));
    }

    /**
     * Handle an incoming request.
     *
     * @param  Closure(Request): (Response)  $next
     */
    public function handle(Request $request, Closure $next): Response
    {
        $response = $next($request);

        if ($response instanceof StreamedResponse && $request->routeIs('assistant.approvals.store')) {
            $response->headers->set(self::Header, 'after-stream');
        } elseif ($request->attributes->getBoolean(self::Attribute)) {
            $response->headers->set(self::Header, '1');
        } elseif ($request->attributes->has(self::Deadline)) {
            $response->headers->set(self::Header, 'due:'.$request->attributes->getInt(self::Deadline));
        }

        return $response;
    }
}
