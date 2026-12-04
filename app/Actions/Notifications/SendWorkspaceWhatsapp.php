<?php

namespace App\Actions\Notifications;

use App\Models\Team;
use App\Models\User;
use App\Models\WhatsappAssistantSession;
use App\Models\WorkspaceNotification;
use App\Services\WhatsappCloudClient;
use RuntimeException;

class SendWorkspaceWhatsapp
{
    public function __construct(
        private WhatsappCloudClient $client,
        private PresentWorkspaceNotifications $presenter,
    ) {}

    /**
     * Resolve the active WhatsApp destination and whether the 24-hour customer service window is open.
     *
     * @return array{wa_id: string, window_open: bool}|null
     */
    public static function resolveRecipient(User $user): ?array
    {
        $session = WhatsappAssistantSession::query()
            ->where('user_id', $user->id)
            ->latest('id')
            ->first();

        if ($session instanceof WhatsappAssistantSession) {
            if (! $session->is_active) {
                return null;
            }

            return [
                'wa_id' => $session->wa_id,
                'window_open' => $session->last_inbound_at !== null
                    && $session->last_inbound_at->greaterThan(now()->subHours(24)),
            ];
        }

        if (is_string($user->phone) && $user->phone !== '' && $user->phone_verified_at !== null) {
            return [
                'wa_id' => ltrim($user->phone, '+'),
                'window_open' => false,
            ];
        }

        return null;
    }

    public function handle(Team $team, User $user, WorkspaceNotification $notice, string $url): string
    {
        $recipient = self::resolveRecipient($user);

        if ($recipient === null) {
            return 'skipped';
        }

        $presented = $this->presenter->handle($team, collect([$notice]))[0];
        $title = $presented['title'];
        $summary = $presented['summary'];

        $lines = [
            '*Farmwell · '.$team->name.'*',
            '*'.$title.'*',
        ];

        if ($summary !== null) {
            $lines[] = $summary;
        }

        $lines[] = '';
        $lines[] = 'Open in Farmwell: '.$url;

        $template = trim((string) config('services.whatsapp_cloud.notification_template', ''));
        $language = trim((string) config('services.whatsapp_cloud.notification_template_language', 'en')) ?: 'en';
        $parameters = [$team->name, $title, $summary ?? 'Open Farmwell to review.', $url];

        if (! $recipient['window_open']) {
            return $this->sendViaTemplate($recipient['wa_id'], $template, $language, $parameters);
        }

        try {
            $this->client->sendText($recipient['wa_id'], implode("\n", $lines));

            return 'sent';
        } catch (RuntimeException $exception) {
            if ($exception->getCode() === 131047) {
                return $this->sendViaTemplate($recipient['wa_id'], $template, $language, $parameters);
            }

            throw $exception;
        }
    }

    /**
     * @param  list<string>  $parameters
     */
    private function sendViaTemplate(string $toWaId, string $template, string $language, array $parameters): string
    {
        if ($template === '') {
            return 'skipped';
        }

        $this->client->sendTemplate($toWaId, $template, $language, $parameters);

        return 'sent';
    }
}
