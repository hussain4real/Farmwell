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
 * @property array<int|string, string>|null $workspace_conversations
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
    'workspace_conversations',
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
     * @return array<int|string, string>
     */
    public function workspaceConversationMap(): array
    {
        $raw = $this->workspace_conversations;
        if (! is_array($raw)) {
            return [];
        }

        $map = [];
        foreach ($raw as $teamId => $conversationId) {
            if (is_string($conversationId) && $conversationId !== '') {
                $map[(string) $teamId] = $conversationId;
            }
        }

        return $map;
    }

    public function conversationIdForTeam(int $teamId): ?string
    {
        $map = $this->workspaceConversationMap();
        $saved = $map[(string) $teamId] ?? null;

        if ($saved !== null) {
            return $saved;
        }

        return $this->team_id === $teamId && is_string($this->conversation_id) && $this->conversation_id !== ''
            ? $this->conversation_id
            : null;
    }

    /**
     * @return array<string, string>
     */
    protected function casts(): array
    {
        return [
            'workspace_conversations' => 'array',
            'is_active' => 'boolean',
            'last_inbound_at' => 'datetime',
        ];
    }
}
