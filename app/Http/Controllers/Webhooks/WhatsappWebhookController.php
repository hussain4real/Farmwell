<?php

namespace App\Http\Controllers\Webhooks;

use App\Http\Controllers\Controller;
use App\Http\Middleware\SignalQueuedWork;
use App\Jobs\ProcessWhatsappAssistantMessage;
use App\Models\WhatsappInboundEvent;
use Illuminate\Http\JsonResponse;
use Illuminate\Http\Request;
use Illuminate\Http\Response;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Log;

class WhatsappWebhookController extends Controller
{
    public function verify(Request $request): Response
    {
        abort_unless((bool) config('services.whatsapp_cloud.enabled'), 404);

        $mode = (string) $request->query('hub_mode', '');
        $verifyToken = (string) $request->query('hub_verify_token', '');
        $challenge = (string) $request->query('hub_challenge', '');
        $expectedToken = (string) config('services.whatsapp_cloud.verify_token');

        abort_unless(
            $mode === 'subscribe'
            && $expectedToken !== ''
            && hash_equals($expectedToken, $verifyToken),
            403,
        );

        return response($challenge, 200, ['Content-Type' => 'text/plain']);
    }

    public function receive(Request $request): JsonResponse
    {
        abort_unless((bool) config('services.whatsapp_cloud.enabled'), 404);

        $secret = (string) config('services.whatsapp_cloud.app_secret');
        $signature = (string) $request->header('X-Hub-Signature-256', '');
        $expectedSignature = 'sha256='.hash_hmac('sha256', $request->getContent(), $secret);

        abort_unless(
            $secret !== '' && $signature !== '' && hash_equals($expectedSignature, $signature),
            403,
        );

        $entries = $request->input('entry', []);
        $dispatched = false;

        foreach (is_array($entries) ? $entries : [] as $entry) {
            foreach (is_array($entry['changes'] ?? null) ? $entry['changes'] : [] as $change) {
                $value = is_array($change['value'] ?? null) ? $change['value'] : [];
                $messages = $value['messages'] ?? [];
                $statuses = is_array($value['statuses'] ?? null) ? $value['statuses'] : [];

                if ($messages === [] && $statuses === []) {
                    Log::warning('WhatsApp webhook received change without messages or statuses.', [
                        'field' => $change['field'] ?? null,
                        'value_keys' => array_keys($value),
                        'phone_number_id' => $value['metadata']['phone_number_id'] ?? null,
                    ]);
                }

                foreach (is_array($messages) ? $messages : [] as $message) {
                    if (! is_array($message)) {
                        continue;
                    }

                    $wamid = is_string($message['id'] ?? null) ? $message['id'] : '';
                    $waId = preg_replace('/\D+/', '', is_string($message['from'] ?? null) ? $message['from'] : '') ?? '';
                    $type = is_string($message['type'] ?? null) ? $message['type'] : 'unknown';

                    if ($wamid === '' || $waId === '') {
                        Log::warning('WhatsApp webhook skipped message without wamid or numeric sender.', [
                            'keys' => array_keys($message),
                            'type' => $type,
                            'has_id' => $wamid !== '',
                            'has_from' => $waId !== '',
                        ]);

                        continue;
                    }

                    $inserted = DB::table('whatsapp_inbound_events')->insertOrIgnore([
                        'wamid' => $wamid,
                        'wa_id' => $waId,
                        'message_type' => $type,
                        'status' => 'queued',
                        'created_at' => now(),
                        'updated_at' => now(),
                    ]);

                    if ($inserted === 1) {
                        $eventId = (int) WhatsappInboundEvent::query()->where('wamid', $wamid)->value('id');
                        ProcessWhatsappAssistantMessage::dispatch($eventId, $message);
                        $dispatched = true;
                    }
                }
            }
        }

        if ($dispatched) {
            SignalQueuedWork::afterCommit();
        }

        return response()->json(['status' => 'ok']);
    }
}
