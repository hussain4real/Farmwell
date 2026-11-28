<?php

use Illuminate\Database\Migrations\Migration;
use Illuminate\Support\Facades\DB;

return new class extends Migration
{
    public function up(): void
    {
        if (DB::connection()->getDriverName() !== 'pgsql') {
            return;
        }

        DB::unprepared(<<<'SQL'
            DO $policies$
            DECLARE
                table_name text;
                role_name text;
            BEGIN
                IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'anon') THEN
                    RETURN;
                END IF;

                ALTER TABLE public.push_subscriptions ENABLE ROW LEVEL SECURITY;
                ALTER TABLE public.workspace_notifications ENABLE ROW LEVEL SECURITY;
                ALTER TABLE public.notification_deliveries ENABLE ROW LEVEL SECURITY;

                FOREACH table_name IN ARRAY ARRAY['push_subscriptions', 'workspace_notifications', 'notification_deliveries'] LOOP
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

    public function down(): void
    {
        if (DB::connection()->getDriverName() !== 'pgsql') {
            return;
        }

        DB::unprepared(<<<'SQL'
            DO $policies$
            DECLARE
                table_name text;
                role_name text;
            BEGIN
                IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'anon') THEN
                    RETURN;
                END IF;
                FOREACH table_name IN ARRAY ARRAY['push_subscriptions', 'workspace_notifications', 'notification_deliveries'] LOOP
                    FOREACH role_name IN ARRAY ARRAY['farmwell_production_app', 'farmwell_staging_app', 'farmwell_production_backup', 'farmwell_staging_backup'] LOOP
                        EXECUTE format('DROP POLICY IF EXISTS %I ON public.%I', role_name, table_name);
                    END LOOP;
                    EXECUTE format('ALTER TABLE public.%I DISABLE ROW LEVEL SECURITY', table_name);
                END LOOP;
            END $policies$;
            SQL);
    }
};
