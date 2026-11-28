<?php

use App\Models\FarmTask;
use App\Models\NotificationDelivery;
use Illuminate\Foundation\Inspiring;
use Illuminate\Support\Carbon;
use Illuminate\Support\Facades\Artisan;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Schedule;

Artisan::command('inspire', function () {
    $this->comment(Inspiring::quote());
})->purpose('Display an inspiring quote');

Schedule::command('farmwell:send-daily-reminders')
    ->dailyAt('07:00')
    ->when(fn () => config('notifications.daily_schedule_enabled'))
    ->withoutOverlapping();

Schedule::command('farmwell:send-task-reminders')->everyMinute()->withoutOverlapping();
Schedule::command('farmwell:dispatch-notifications')->everyMinute()->withoutOverlapping();

Schedule::command('ai:sync-model-prices')
    ->dailyAt('02:00')
    ->when(fn () => config('notifications.daily_schedule_enabled'))
    ->withoutOverlapping();

Artisan::command('ops:failed-job-watermark', function (): void {
    $latest = DB::connection(config('queue.failed.database'))
        ->table(config('queue.failed.table'))
        ->max('id');

    $this->line((string) ($latest ?? 0));
})->purpose('Print the latest terminal queue failure ID for monitoring');

Artisan::command('ops:next-queue-wake', function (): void {
    $reminder = FarmTask::query()->awaitingReminder()->min('reminder_at');
    $delivery = NotificationDelivery::query()->where('status', 'pending')->min('available_at');
    $jobs = DB::connection(config('queue.connections.database.connection'))
        ->table(config('queue.connections.database.table'))->where('queue', config('queue.connections.database.queue'));
    $available = (clone $jobs)->whereNull('reserved_at')->min('available_at');
    $reserved = $jobs->whereNotNull('reserved_at')->min('reserved_at');

    $deadlines = array_filter([
        $reminder === null ? null : Carbon::parse($reminder, 'UTC')->timestamp,
        $delivery === null ? null : Carbon::parse($delivery, 'UTC')->timestamp,
        $available,
        $reserved === null ? null : $reserved + config('queue.connections.database.retry_after'),
    ], fn ($deadline) => $deadline !== null);

    $this->line((string) ($deadlines === [] ? 0 : min($deadlines)));
})->purpose('Print the next database queue, notification delivery, or task deadline as a UTC timestamp');
