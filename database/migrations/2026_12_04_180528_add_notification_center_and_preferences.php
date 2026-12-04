<?php

use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Schema;

return new class extends Migration
{
    /**
     * Run the migrations.
     */
    public function up(): void
    {
        Schema::table('workspace_notifications', function (Blueprint $table): void {
            $table->timestamp('archived_at')->nullable()->after('read_at');
            $table->timestamp('snoozed_until')->nullable()->after('archived_at');
            $table->index(['user_id', 'team_id', 'archived_at', 'snoozed_until', 'id'], 'notification_inbox_active');
        });

        Schema::table('users', function (Blueprint $table): void {
            $table->json('notification_preferences')->nullable()->after('operations_email_enabled');
            $table->timestamp('notifications_paused_until')->nullable()->after('notification_preferences');
            $table->string('notification_timezone', 64)->nullable()->after('notifications_paused_until');
        });
    }

    /**
     * Reverse the migrations.
     */
    public function down(): void
    {
        Schema::table('workspace_notifications', function (Blueprint $table): void {
            $table->dropIndex('notification_inbox_active');
            $table->dropColumn(['archived_at', 'snoozed_until']);
        });

        Schema::table('users', function (Blueprint $table): void {
            $table->dropColumn(['notification_preferences', 'notifications_paused_until', 'notification_timezone']);
        });
    }
};
