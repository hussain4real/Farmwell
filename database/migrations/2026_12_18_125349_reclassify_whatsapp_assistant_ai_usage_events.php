<?php

use App\Enums\AiUsageFeature;
use Illuminate\Database\Migrations\Migration;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Schema;

return new class extends Migration
{
    public function up(): void
    {
        if (! Schema::hasTable('ai_usage_events') || ! Schema::hasTable('whatsapp_assistant_sessions')) {
            return;
        }

        $conversationIds = DB::table('whatsapp_assistant_sessions')
            ->whereNotNull('conversation_id')
            ->pluck('conversation_id')
            ->map(static fn (mixed $id): string => (string) $id)
            ->unique()
            ->values()
            ->all();

        foreach (array_chunk($conversationIds, 500) as $chunk) {
            DB::table('ai_usage_events')
                ->where('feature', AiUsageFeature::Assistant->value)
                ->whereIn('conversation_id', $chunk)
                ->update(['feature' => AiUsageFeature::WhatsappAssistant->value]);
        }
    }

    public function down(): void
    {
        if (! Schema::hasTable('ai_usage_events')) {
            return;
        }

        DB::table('ai_usage_events')
            ->where('feature', AiUsageFeature::WhatsappAssistant->value)
            ->update(['feature' => AiUsageFeature::Assistant->value]);
    }
};
