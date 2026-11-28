<?php

use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Schema;

return new class extends Migration
{
    public function up(): void
    {
        Schema::table('users', function (Blueprint $table) {
            $table->boolean('finance_email_enabled')->default(true);
            $table->boolean('operations_email_enabled')->default(true);
        });

        Schema::create('push_subscriptions', function (Blueprint $table) {
            $table->id();
            $table->foreignId('user_id')->constrained()->cascadeOnDelete();
            $table->char('endpoint_hash', 64)->unique();
            $table->text('endpoint');
            $table->text('public_key');
            $table->text('auth_token');
            $table->timestamps();
        });

        Schema::create('workspace_notifications', function (Blueprint $table) {
            $table->id();
            $table->foreignId('team_id')->constrained()->cascadeOnDelete();
            $table->foreignId('user_id')->constrained()->cascadeOnDelete();
            $table->string('kind');
            $table->string('event_key');
            $table->unsignedBigInteger('subject_id');
            $table->json('context');
            $table->timestamp('read_at')->nullable();
            $table->timestamps();
            $table->unique(['team_id', 'user_id', 'kind', 'event_key'], 'notification_event_recipient');
            $table->index(['user_id', 'team_id', 'read_at', 'id'], 'notification_inbox');
        });

        Schema::create('notification_deliveries', function (Blueprint $table) {
            $table->id();
            $table->foreignId('workspace_notification_id')->constrained()->cascadeOnDelete();
            $table->string('channel');
            $table->unsignedBigInteger('target_id');
            $table->string('status')->default('pending');
            $table->unsignedInteger('attempts')->default(0);
            $table->timestamp('available_at');
            $table->timestamps();
            $table->unique(['workspace_notification_id', 'channel', 'target_id'], 'notification_delivery_target');
            $table->index(['status', 'available_at', 'id'], 'notification_delivery_due');
        });

        if (DB::connection()->getDriverName() === 'pgsql') {
            DB::unprepared(<<<'SQL'
                REVOKE ALL ON push_subscriptions, workspace_notifications, notification_deliveries FROM PUBLIC;
                REVOKE ALL ON SEQUENCE push_subscriptions_id_seq, workspace_notifications_id_seq, notification_deliveries_id_seq FROM PUBLIC;
                DO $grants$
                DECLARE
                    role_name text;
                BEGIN
                    FOR role_name IN SELECT rolname FROM pg_roles WHERE rolname IN ('anon', 'authenticated', 'farmwell_production_backup', 'farmwell_staging_backup') LOOP
                        EXECUTE format('REVOKE ALL ON push_subscriptions, workspace_notifications, notification_deliveries FROM %I', role_name);
                        EXECUTE format('REVOKE ALL ON SEQUENCE push_subscriptions_id_seq, workspace_notifications_id_seq, notification_deliveries_id_seq FROM %I', role_name);
                        IF role_name IN ('farmwell_production_backup', 'farmwell_staging_backup') THEN
                            EXECUTE format('GRANT SELECT ON push_subscriptions, workspace_notifications, notification_deliveries TO %I', role_name);
                            EXECUTE format('GRANT SELECT ON SEQUENCE push_subscriptions_id_seq, workspace_notifications_id_seq, notification_deliveries_id_seq TO %I', role_name);
                        END IF;
                    END LOOP;
                END $grants$;
                SQL);
        }
    }

    public function down(): void
    {
        Schema::dropIfExists('notification_deliveries');
        Schema::dropIfExists('workspace_notifications');
        Schema::dropIfExists('push_subscriptions');
        Schema::table('users', function (Blueprint $table) {
            $table->dropColumn(['finance_email_enabled', 'operations_email_enabled']);
        });
    }
};
