<?php

use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Schema;

return new class extends Migration
{
    public function up(): void
    {
        Schema::create('whatsapp_assistant_sessions', function (Blueprint $table): void {
            $table->id();
            $table->string('wa_id')->unique();
            $table->foreignId('user_id')->constrained()->cascadeOnDelete();
            $table->foreignId('team_id')->nullable()->constrained()->nullOnDelete();
            $table->uuid('conversation_id')->nullable();
            $table->boolean('is_active')->default(true);
            $table->timestamp('last_inbound_at')->nullable();
            $table->timestamps();

            $table->index('user_id');
        });

        Schema::create('whatsapp_inbound_events', function (Blueprint $table): void {
            $table->id();
            $table->string('wamid')->unique();
            $table->string('wa_id')->index();
            $table->string('message_type', 40);
            $table->string('status', 24)->default('queued');
            $table->text('error_message')->nullable();
            $table->timestamp('processed_at')->nullable();
            $table->timestamps();
        });

        Schema::create('whatsapp_assistant_link_codes', function (Blueprint $table): void {
            $table->id();
            $table->foreignId('user_id')->constrained()->cascadeOnDelete();
            $table->foreignId('team_id')->nullable()->constrained()->nullOnDelete();
            $table->string('code_hash', 64)->unique();
            $table->timestamp('expires_at');
            $table->timestamp('used_at')->nullable();
            $table->timestamps();

            $table->index(['user_id', 'expires_at']);
        });

        if (DB::connection()->getDriverName() === 'pgsql') {
            DB::unprepared(<<<'SQL'
                DO $policies$
                DECLARE
                    table_name text;
                    role_name text;
                BEGIN
                    IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'anon') THEN
                        RETURN;
                    END IF;

                    FOREACH table_name IN ARRAY ARRAY['whatsapp_assistant_sessions', 'whatsapp_inbound_events', 'whatsapp_assistant_link_codes'] LOOP
                        EXECUTE format('ALTER TABLE public.%I ENABLE ROW LEVEL SECURITY', table_name);
                        FOR role_name IN SELECT rolname FROM pg_roles WHERE rolname IN ('farmwell_production_app', 'farmwell_staging_app') LOOP
                            EXECUTE format('CREATE POLICY %I ON public.%I FOR ALL USING (CURRENT_USER = %L::name) WITH CHECK (CURRENT_USER = %L::name)', role_name, table_name, role_name, role_name);
                        END LOOP;
                        FOR role_name IN SELECT rolname FROM pg_roles WHERE rolname IN ('farmwell_production_backup', 'farmwell_staging_backup') LOOP
                            EXECUTE format('CREATE POLICY %I ON public.%I FOR SELECT USING (CURRENT_USER = %L::name)', role_name, table_name, role_name);
                        END LOOP;
                    END LOOP;
                END $policies$;
                SQL);
        }
    }

    public function down(): void
    {
        if (DB::connection()->getDriverName() === 'pgsql') {
            DB::unprepared(<<<'SQL'
                DO $policies$
                DECLARE
                    table_name text;
                    role_name text;
                BEGIN
                    IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'anon') THEN
                        RETURN;
                    END IF;

                    FOREACH table_name IN ARRAY ARRAY['whatsapp_assistant_sessions', 'whatsapp_inbound_events', 'whatsapp_assistant_link_codes'] LOOP
                        FOREACH role_name IN ARRAY ARRAY['farmwell_production_app', 'farmwell_staging_app', 'farmwell_production_backup', 'farmwell_staging_backup'] LOOP
                            EXECUTE format('DROP POLICY IF EXISTS %I ON public.%I', role_name, table_name);
                        END LOOP;
                        EXECUTE format('ALTER TABLE public.%I DISABLE ROW LEVEL SECURITY', table_name);
                    END LOOP;
                END $policies$;
                SQL);
        }

        Schema::dropIfExists('whatsapp_assistant_link_codes');
        Schema::dropIfExists('whatsapp_inbound_events');
        Schema::dropIfExists('whatsapp_assistant_sessions');
    }
};
