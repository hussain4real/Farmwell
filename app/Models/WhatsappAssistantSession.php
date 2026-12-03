<?php

namespace App\Models;

use Carbon\CarbonInterface;
use Illuminate\Database\Eloquent\Attributes\Fillable;
use Illuminate\Database\Eloquent\Model;
use Illuminate\Database\Eloquent\Relations\BelongsTo;

/**
 * @property int $id
 * @property string $wa_id
 * @property int $user_id
 * @property int|null $team_id
 * @property string|null $conversation_id
 * @property bool $is_active
 * @property CarbonInterface|null $last_inbound_at
 * @property-read User $user
 * @property-read Team|null $team
 */
#[Fillable([
    'wa_id',
    'user_id',
    'team_id',
    'conversation_id',
    'is_active',
    'last_inbound_at',
])]
class WhatsappAssistantSession extends Model
{
    /**
     * @return BelongsTo<User, $this>
     */
    public function user(): BelongsTo
    {
        return $this->belongsTo(User::class);
    }

    /**
     * @return BelongsTo<Team, $this>
     */
    public function team(): BelongsTo
    {
        return $this->belongsTo(Team::class);
    }

    /**
     * @return array<string, string>
     */
    protected function casts(): array
    {
        return [
            'is_active' => 'boolean',
            'last_inbound_at' => 'datetime',
        ];
    }
}
