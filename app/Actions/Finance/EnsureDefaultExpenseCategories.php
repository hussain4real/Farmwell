<?php

namespace App\Actions\Finance;

use App\Models\ExpenseCategory;
use App\Models\Team;
use Illuminate\Support\Str;

class EnsureDefaultExpenseCategories
{
    /**
     * @var list<string>
     */
    public const Defaults = [
        'tools',
        'seeds/stock',
        'land preparation',
        'herbicides',
        'planting',
        'labour',
        'feeding',
        'health care',
        'fertilizers',
        'pest control',
        'harvest/output handling',
        'transport',
        'contingency',
    ];

    public function handle(Team $team): void
    {
        $slugs = array_map(Str::slug(...), self::Defaults);
        $existing = $team->expenseCategories()->whereIn('slug', $slugs)->pluck('slug')->flip();

        foreach (self::Defaults as $index => $name) {
            $slug = $slugs[$index];
            if ($existing->has($slug)) {
                continue;
            }

            ExpenseCategory::query()->firstOrCreate(
                [
                    'team_id' => $team->id,
                    'slug' => $slug,
                ],
                [
                    'name' => Str::title($name),
                    'sort_order' => $index + 1,
                    'is_active' => true,
                    'requires_investor_approval' => false,
                ],
            );
        }
    }
}
