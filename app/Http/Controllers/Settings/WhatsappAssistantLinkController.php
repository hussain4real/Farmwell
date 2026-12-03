<?php

namespace App\Http\Controllers\Settings;

use App\Http\Controllers\Controller;
use App\Models\User;
use App\Models\WhatsappAssistantLinkCode;
use App\Models\WhatsappAssistantSession;
use Illuminate\Http\RedirectResponse;
use Illuminate\Http\Request;
use Inertia\Inertia;

class WhatsappAssistantLinkController extends Controller
{
    public function store(Request $request): RedirectResponse
    {
        abort_unless((bool) config('services.whatsapp_cloud.enabled'), 404);

        $user = $request->user();
        assert($user instanceof User);

        WhatsappAssistantLinkCode::query()
            ->where('user_id', $user->id)
            ->whereNull('used_at')
            ->delete();

        $code = str_pad((string) random_int(0, 999999), 6, '0', STR_PAD_LEFT);
        $expiresAt = now()->addMinutes(10);

        WhatsappAssistantLinkCode::query()->create([
            'user_id' => $user->id,
            'team_id' => $user->current_team_id,
            'code_hash' => hash('sha256', $code),
            'expires_at' => $expiresAt,
        ]);

        return to_route('profile.edit')->with([
            'whatsapp_link_code' => $code,
            'whatsapp_link_expires_at' => $expiresAt->toIso8601String(),
        ]);
    }

    public function destroy(Request $request): RedirectResponse
    {
        $user = $request->user();
        assert($user instanceof User);

        WhatsappAssistantSession::query()
            ->where('user_id', $user->id)
            ->update(['is_active' => false]);

        Inertia::flash('toast', ['type' => 'success', 'message' => __('WhatsApp Assistant disconnected.')]);

        return to_route('profile.edit');
    }
}
