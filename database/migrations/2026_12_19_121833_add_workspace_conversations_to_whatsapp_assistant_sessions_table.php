<?php

use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Schema;

return new class extends Migration
{
    public function up(): void
    {
        Schema::table('whatsapp_assistant_sessions', function (Blueprint $table): void {
            $table->json('workspace_conversations')->nullable()->after('conversation_id');
        });
    }

    public function down(): void
    {
        Schema::table('whatsapp_assistant_sessions', function (Blueprint $table): void {
            $table->dropColumn('workspace_conversations');
        });
    }
};
