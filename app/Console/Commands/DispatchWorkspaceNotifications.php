<?php

namespace App\Console\Commands;

use App\Jobs\DeliverWorkspaceNotification;
use App\Models\NotificationDelivery;
use Illuminate\Console\Command;

class DispatchWorkspaceNotifications extends Command
{
    protected $signature = 'farmwell:dispatch-notifications';

    protected $description = 'Queue due email and push deliveries for workspace notifications';

    public function handle(): int
    {
        NotificationDelivery::query()->where('status', 'pending')->where('available_at', '<=', now())
            ->select('id')->eachById(function (NotificationDelivery $delivery): void {
                DeliverWorkspaceNotification::dispatch($delivery->id);
            });

        return self::SUCCESS;
    }
}
