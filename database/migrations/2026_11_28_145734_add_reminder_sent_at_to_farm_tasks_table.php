<?php

use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Schema;

return new class extends Migration
{
    /**
     * Run the migrations.
     */
    public function up(): void
    {
        Schema::table('farm_tasks', function (Blueprint $table) {
            $table->timestamp('reminder_sent_at')->nullable();
            $table->index(['reminder_sent_at', 'reminder_at']);
        });

        $activatedAt = now();
        DB::table('farm_tasks')->where('reminder_at', '<=', $activatedAt)->update(['reminder_sent_at' => $activatedAt]);
    }

    /**
     * Reverse the migrations.
     */
    public function down(): void
    {
        Schema::table('farm_tasks', function (Blueprint $table) {
            $table->dropIndex(['reminder_sent_at', 'reminder_at']);
            $table->dropColumn('reminder_sent_at');
        });
    }
};
