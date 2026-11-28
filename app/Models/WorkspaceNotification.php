<?php

namespace App\Models;

use Illuminate\Database\Eloquent\Attributes\Fillable;
use Illuminate\Database\Eloquent\Model;
use Illuminate\Support\Carbon;

/**
 * @property array<string, mixed> $context
 * @property Carbon|null $read_at
 */
#[Fillable(['team_id', 'user_id', 'kind', 'event_key', 'subject_id', 'context', 'read_at'])]
class WorkspaceNotification extends Model
{
    protected function casts(): array
    {
        return ['context' => 'array', 'read_at' => 'datetime'];
    }

    public function emailsEnabledFor(User $user): bool
    {
        $enabled = str_starts_with($this->kind, 'approval.') ? $user->finance_email_enabled : $user->operations_email_enabled;

        return filled($user->email) && $user->hasVerifiedEmail() && $enabled;
    }
}
