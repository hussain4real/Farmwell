<?php

namespace App\Actions\Notifications;

use App\Models\PushSubscription;
use App\Models\WorkspaceNotification;
use GuzzleHttp\Client;
use Illuminate\Support\Facades\Http;
use Minishlink\WebPush\ContentEncoding;
use Minishlink\WebPush\Subscription;
use Minishlink\WebPush\WebPush;
use Psr\Log\LoggerInterface;
use RuntimeException;

class SendWorkspacePush
{
    public function handle(PushSubscription $device, WorkspaceNotification $notice, string $url): string
    {
        $transport = new WebPush([
            'VAPID' => [
                'subject' => config('notifications.vapid.subject'),
                'publicKey' => config('notifications.vapid.public_key'),
                'privateKey' => config('notifications.vapid.private_key'),
            ],
        ], client: new Client([
            'handler' => Http::createPendingRequest()->buildHandlerStack(),
            'allow_redirects' => false,
            'connect_timeout' => 5,
            'timeout' => 15,
        ]), logger: app(LoggerInterface::class));

        $report = $transport->sendOneNotification(
            new Subscription($device->endpoint, $device->public_key, $device->auth_token, ContentEncoding::aes128gcm),
            json_encode([
                'title' => NotificationAccess::title($notice->kind),
                'body' => 'Open Farmwell to review.',
                'tag' => 'farmwell-notification-'.$notice->id,
                'url' => $url,
            ], JSON_THROW_ON_ERROR),
            ['TTL' => 86400, 'topic' => 'farmwell-'.$notice->id],
        );

        if ($report->isSubscriptionExpired()) {
            PushSubscription::whereKey($device->id)
                ->where('user_id', $device->user_id)
                ->where('auth_token', $device->getRawOriginal('auth_token'))
                ->delete();

            return 'skipped';
        }

        $status = $report->getResponse()?->getStatusCode() ?? 0;
        if ($status >= 200 && $status < 300) {
            return 'sent';
        }
        if ($status === 0 || $status === 408 || $status === 429 || $status >= 500) {
            throw new RuntimeException('Temporary push delivery failure.', $status);
        }

        return 'failed';
    }
}
