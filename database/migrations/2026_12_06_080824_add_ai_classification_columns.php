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
        Schema::table('whatsapp_intakes', function (Blueprint $table): void {
            $table->json('ai_triage')->nullable()->after('rejection_reason');
        });

        Schema::table('ai_summaries', function (Blueprint $table): void {
            $table->json('guardrail_report')->nullable()->after('generation_context');
        });

        Schema::table('approval_requests', function (Blueprint $table): void {
            $table->json('ai_risk_assessment')->nullable()->after('decision_comment');
        });

        Schema::table('health_events', function (Blueprint $table): void {
            $table->json('ai_assessment')->nullable()->after('outcome_notes');
        });
    }

    /**
     * Reverse the migrations.
     */
    public function down(): void
    {
        Schema::table('whatsapp_intakes', function (Blueprint $table): void {
            $table->dropColumn('ai_triage');
        });

        Schema::table('ai_summaries', function (Blueprint $table): void {
            $table->dropColumn('guardrail_report');
        });

        Schema::table('approval_requests', function (Blueprint $table): void {
            $table->dropColumn('ai_risk_assessment');
        });

        Schema::table('health_events', function (Blueprint $table): void {
            $table->dropColumn('ai_assessment');
        });
    }
};
